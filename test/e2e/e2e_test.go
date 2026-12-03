//go:build e2e

// Package e2e_test opens every .hcl fixture in the Terragrunt module that go.mod
// pins in real editors with terragrunt-ls attached, and checks what the user
// would see against goldens in testdata/fixtures and against [e2e.Check].
//
// Run it with go test -tags e2e ./test/e2e. Flags, after -args:
//
//	-update        rewrite the goldens from this run
//	-shard k/n     run only shard k of n, counting from 1
//	-only a/,b/    run only the files whose path starts with one of these prefixes
package e2e_test

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"terragrunt-ls/internal/e2e"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.lsp.dev/uri"
)

var (
	update = flag.Bool("update", false, "rewrite the goldens from this run")
	shard  = flag.String("shard", "1/1", "run only shard k of n, counting from 1, written k/n")
	only   = flag.String("only", "", "run only the files whose path starts with one of these comma-separated prefixes")
)

// publishBudget is how long the server may take to publish diagnostics for a file.
const publishBudget = 10 * time.Second

// errSlowPublish is a file whose diagnostics took longer than publishBudget to arrive.
var errSlowPublish = errors.New("diagnostics published late")

// slowToPublish are fixtures whose diagnostics may arrive after publishBudget.
// They call AWS functions, and their diagnostics take 16 to 24 seconds to
// arrive although the server is denied http. The time varies from run to run,
// so they are not known issues that must keep failing.
var slowToPublish = map[string]struct{}{
	"auth-provider-cmd/remote-state/terragrunt.hcl": {},
	"get-aws-caller-identity/terragrunt.hcl":        {},
	"read-config/iam_role_in_file/terragrunt.hcl":   {},
}

// knownIssues are server bugs that the sweep finds, by fixture path, with the
// error each one causes. A listed fixture must still fail with only that error,
// so fixing a bug fails the test until its entries go.
var knownIssues = map[string]error{
	// Go to definition on a dependency's config_path returns the dependency's
	// directory, which editors cannot open as a location.
	"include-expose/with-dependency-reference-input/child/terragrunt.hcl": e2e.ErrNotFile,
	"include-multiple/expose/child/terragrunt.hcl":                        e2e.ErrNotFile,
	"multiinclude-dependency/depa.hcl":                                    e2e.ErrNotFile,
	"multiinclude-dependency/depb.hcl":                                    e2e.ErrNotFile,
	"multiinclude-dependency/depc.hcl":                                    e2e.ErrNotFile,
	"read-config/iam_roles_multiple_modules/terragrunt.hcl":               e2e.ErrNotFile,
	"regressions/exclude-dependency/amazing-app/k8s/terragrunt.hcl":       e2e.ErrNotFile,
	"regressions/exclude-dependency/testapp/k8s/terragrunt.hcl":           e2e.ErrNotFile,

	// Go to definition on a dependency whose config_path is not a string stops the server.
	"regressions/not-existing-dependency/invalid-path/terragrunt.hcl": e2e.ErrRequest,
}

// updating is set once an editor's test has claimed the goldens for -update.
// Two editors that both wrote them would leave whichever finished last.
var updating atomic.Bool

func TestE2ENeovim(t *testing.T) {
	t.Parallel()
	claimGoldens(t)

	run := setUp(t)
	server := filepath.Join(t.TempDir(), "terragrunt-ls")
	goOutput(t, "build", "-o", server, filepath.Join("..", ".."))

	plugin, err := filepath.Abs(filepath.Join("..", ".."))
	require.NoError(t, err)

	run.records(t, ".", "nvim", "--headless", "--clean", "-l", filepath.Join("neovim", "sweep.lua"),
		server, plugin, run.planPath, run.recordsPath)
	run.verify(t)
}

func TestE2EVSCode(t *testing.T) {
	t.Parallel()
	claimGoldens(t)

	run := setUp(t)
	extension, err := filepath.Abs(filepath.Join("..", "..", "vscode-extension"))
	require.NoError(t, err)

	// The extension starts the server it bundles in out/, which npm run pretest
	// builds along with the sweep.
	pretest := exec.CommandContext(t.Context(), "npm", "run", "pretest")
	pretest.Dir = extension
	out, err := pretest.CombinedOutput()
	require.NoError(t, err, "%s", out)

	// VS Code needs a display. Where xvfb-run is installed, as on CI runners, it
	// gives VS Code a virtual one, so no window opens.
	name, args := "node", []string{filepath.Join("out", "test", "runSweep.js"), run.root, run.planPath, run.recordsPath}
	if xvfb, err := exec.LookPath("xvfb-run"); err == nil {
		name, args = xvfb, append([]string{"-a", name}, args...)
	}

	// runSweep.js downloads VS Code into .vscode-test in the directory it runs in,
	// which the extension's .gitignore covers.
	run.records(t, extension, name, args...)
	run.verify(t)
}

// sweep is one editor's run over a plan.
type sweep struct {
	root        string
	planPath    string
	recordsPath string
	plan        e2e.Plan
	env         []string
}

// setUp copies the fixtures into a git repository in a temporary directory and
// writes the plan for this shard.
func setUp(t *testing.T) *sweep {
	t.Helper()

	dir, err := filepath.EvalSymlinks(t.TempDir())
	require.NoError(t, err)

	s := &sweep{
		root:        filepath.Join(dir, "fixtures"),
		planPath:    filepath.Join(dir, "plan.json"),
		recordsPath: filepath.Join(dir, "records.jsonl"),
		env:         isolatedEnv(t, dir),
	}

	// go list -m reports no directory for a module that is not in the module
	// cache yet, as on a fresh CI runner.
	var module struct {
		Dir string `json:"Dir"`
	}
	require.NoError(t, json.Unmarshal(
		[]byte(goOutput(t, "mod", "download", "-json", "github.com/gruntwork-io/terragrunt")), &module))
	require.NoError(t, os.CopyFS(s.root, os.DirFS(filepath.Join(module.Dir, "test", "fixtures"))))

	// Users keep their configuration in a git repository, and get_repo_root
	// fails outside one. Terragrunt's own tests make a repository of the fixture
	// they run, so a path that a fixture builds from get_repo_root may not exist
	// under this one.
	gitInit := exec.CommandContext(t.Context(), "git", "init", "--quiet", s.root)
	gitInit.Env = s.env
	out, err := gitInit.CombinedOutput()
	require.NoError(t, err, "%s", out)

	k, n := parseShard(t, *shard)
	s.plan, err = e2e.NewPlan(os.DirFS(s.root), s.root, k, n)
	require.NoError(t, err)

	if prefixes := strings.FieldsFunc(*only, func(r rune) bool { return r == ',' }); len(prefixes) > 0 {
		s.plan.Files = slices.DeleteFunc(s.plan.Files, func(f e2e.FilePlan) bool {
			return !slices.ContainsFunc(prefixes, func(p string) bool { return strings.HasPrefix(f.Path, p) })
		})
	}

	require.NotEmpty(t, s.plan.Files, "no fixtures in shard %s with prefixes %q", *shard, *only)

	b, err := json.Marshal(s.plan)
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(s.planPath, b, 0o600))

	return s
}

// records runs the driver in dir, which writes a record for each file of the plan.
func (s *sweep) records(t *testing.T, dir, name string, args ...string) {
	t.Helper()

	// Stopping the editor a minute before go test's -timeout fails the test with
	// the editor's output. The timeout itself would panic without it.
	ctx := t.Context()
	if deadline, ok := t.Deadline(); ok {
		var cancel context.CancelFunc

		ctx, cancel = context.WithDeadline(ctx, deadline.Add(-time.Minute))
		defer cancel()
	}

	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Dir = dir
	cmd.Env = s.env
	// A killed editor's own children can keep its output open.
	cmd.WaitDelay = 10 * time.Second
	out, err := cmd.CombinedOutput()
	require.NoError(t, err, "%s", out)
}

// verify checks every record against its golden and [e2e.Check].
func (s *sweep) verify(t *testing.T) {
	t.Helper()

	records := readRecords(t, s.recordsPath)
	require.Len(t, records, len(s.plan.Files), "the driver stopped before the end of the plan")

	for i := range records {
		rec, file := &records[i], &s.plan.Files[i]
		require.Equal(t, file.Path, rec.Path)

		t.Run(rec.Path, func(t *testing.T) {
			t.Parallel()

			require.True(t, rec.Attached, "the editor did not attach terragrunt-ls")

			fsPath := filepath.Join(s.root, filepath.FromSlash(rec.Path))
			src, err := os.ReadFile(fsPath)
			require.NoError(t, err)

			errs := e2e.Check(file, rec, string(uri.File(fsPath)), string(src), readURI)

			if _, slow := slowToPublish[rec.Path]; !slow && rec.PublishMillis > publishBudget.Milliseconds() {
				errs = append(errs, fmt.Errorf("%w: after %dms", errSlowPublish, rec.PublishMillis))
			}

			checkKnownIssues(t, rec.Path, errs)
			compareGolden(t, rec.Path, e2e.NewGolden(s.root, rec, string(src)))
		})
	}

	if *update && *shard == "1/1" && *only == "" {
		removeStaleGoldens(t, s.plan)
	}
}

// checkKnownIssues requires no errs for a path that knownIssues does not list,
// and only its listed error for one that it does.
func checkKnownIssues(t *testing.T, p string, errs []error) {
	t.Helper()

	known, ok := knownIssues[p]
	if !ok {
		assert.Empty(t, errs)

		return
	}

	require.NotEmpty(t, errs, "the known issue %q no longer happens: remove %s from knownIssues", known, p)

	for _, err := range errs {
		assert.ErrorIs(t, err, known)
	}
}

// compareGolden requires g to match the golden of the fixture at p, or writes
// it there with -update.
func compareGolden(t *testing.T, p string, g e2e.Golden) {
	t.Helper()

	var buf bytes.Buffer

	enc := json.NewEncoder(&buf)
	// HTML escaping writes the <fixtures> placeholder as \u003cfixtures\u003e.
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	require.NoError(t, enc.Encode(g))

	got := buf.Bytes()
	file := goldenPath(p)

	if *update {
		require.NoError(t, os.MkdirAll(filepath.Dir(file), 0o755))
		require.NoError(t, os.WriteFile(file, got, 0o644))

		return
	}

	want, err := os.ReadFile(file)
	require.NoError(t, err, "no golden: run with -args -update")
	assert.Equal(t, string(want), string(got))
}

// removeStaleGoldens deletes the goldens of fixtures that are not in plan.
func removeStaleGoldens(t *testing.T, plan e2e.Plan) {
	t.Helper()

	keep := make(map[string]struct{}, len(plan.Files))
	for _, f := range plan.Files {
		keep[goldenPath(f.Path)] = struct{}{}
	}

	dir := goldenPath("")
	require.NoError(t, filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}

		if _, ok := keep[p]; ok {
			return nil
		}

		return os.Remove(p)
	}))
}

// goldenPath returns the golden file of the fixture at p, or the goldens'
// directory when p is empty.
func goldenPath(p string) string {
	if p == "" {
		return filepath.Join("testdata", "fixtures")
	}

	return filepath.Join("testdata", "fixtures", filepath.FromSlash(p)+".json")
}

// readRecords reads the records that a driver wrote to p, one per line.
func readRecords(t *testing.T, p string) []e2e.Record {
	t.Helper()

	f, err := os.Open(p)
	require.NoError(t, err)

	defer func() {
		require.NoError(t, f.Close())
	}()

	var records []e2e.Record

	scanner := bufio.NewScanner(f)
	scanner.Buffer(nil, 64<<20)

	for scanner.Scan() {
		var rec e2e.Record
		require.NoError(t, json.Unmarshal(scanner.Bytes(), &rec))

		records = append(records, rec)
	}

	require.NoError(t, scanner.Err())

	return records
}

// readURI returns the content of the file at the file URI u.
func readURI(u string) (string, error) {
	b, err := os.ReadFile(uri.URI(u).FsPath())

	return string(b), err
}

// isolatedEnv returns the environment for an editor: a fresh home under dir and
// no AWS settings, so no fixture finds credentials or config from the machine.
func isolatedEnv(t *testing.T, dir string) []string {
	t.Helper()

	home := filepath.Join(dir, "home")
	require.NoError(t, os.MkdirAll(home, 0o755))

	env := []string{
		"HOME=" + home,
		"XDG_CONFIG_HOME=" + filepath.Join(home, ".config"),
		"XDG_DATA_HOME=" + filepath.Join(home, ".local", "share"),
		"XDG_STATE_HOME=" + filepath.Join(home, ".local", "state"),
		"XDG_CACHE_HOME=" + filepath.Join(home, ".cache"),
	}

	for _, kv := range os.Environ() {
		name, _, _ := strings.Cut(kv, "=")
		switch name {
		case "PATH", "DISPLAY", "WAYLAND_DISPLAY", "XAUTHORITY", "XDG_RUNTIME_DIR", "TMPDIR", "SYSTEMROOT", "LANG",
			"VSCODE_VERSION":
			env = append(env, kv)
		}
	}

	return env
}

// goOutput runs go with args and returns its trimmed standard output.
func goOutput(t *testing.T, args ...string) string {
	t.Helper()

	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Minute)
	defer cancel()

	out, err := exec.CommandContext(ctx, "go", args...).Output()
	require.NoError(t, err, "go %s", strings.Join(args, " "))

	return strings.TrimSpace(string(out))
}

// parseShard returns k and n from a -shard value written k/n. [e2e.NewPlan]
// checks that k is between 1 and n.
func parseShard(t *testing.T, s string) (int, int) {
	t.Helper()

	ks, ns, ok := strings.Cut(s, "/")
	require.True(t, ok, "-shard %q: want k/n", s)

	k, err := strconv.Atoi(ks)
	require.NoError(t, err, "-shard %q", s)

	n, err := strconv.Atoi(ns)
	require.NoError(t, err, "-shard %q", s)

	return k, n
}

// claimGoldens fails t when -update is set and another editor's test has
// already claimed the goldens.
func claimGoldens(t *testing.T) {
	t.Helper()

	if *update {
		require.True(t, updating.CompareAndSwap(false, true),
			"-update rewrites the goldens from one editor: add -run TestE2ENeovim or -run TestE2EVSCode")
	}
}
