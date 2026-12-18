package tg_test

import (
	"io"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/gruntwork-io/terragrunt/pkg/venv"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.lsp.dev/protocol"
	"go.lsp.dev/uri"

	"terragrunt-ls/internal/testutils"
	"terragrunt-ls/internal/tg"
)

func TestState_Definition_LocalReference_SameFile(t *testing.T) {
	t.Parallel()

	v := venv.MemVenv()

	tmpDir := testutils.WorkDir(t, v)
	tgPath := filepath.Join(tmpDir, "terragrunt.hcl")
	docURI := uri.File(tgPath)

	content := `locals {
  foo = "bar"
}

inputs = {
  v = local.foo
}
`
	_, err := testutils.CreateFile(v, tmpDir, "terragrunt.hcl", content)
	require.NoError(t, err)

	l := testutils.NewTestLogger(t)
	s := tg.NewState(testutils.NewDocs(t))
	s.OpenDocument(t.Context(), l, v, venv.Policy{}, docURI, content)

	// Cursor on `foo` in `local.foo`.
	resp := s.Definition(l, v, 1, docURI, protocol.Position{Line: 5, Character: 14})

	require.NotNil(t, resp.Result)
	assert.Equal(t, docURI, resp.Result.URI)
	assert.Equal(t, uint32(1), resp.Result.Range.Start.Line)
	assert.Equal(t, uint32(2), resp.Result.Range.Start.Character)
	assert.Equal(t, uint32(5), resp.Result.Range.End.Character)
}

func TestState_Definition_LocalReference_NotFound(t *testing.T) {
	t.Parallel()

	v := venv.MemVenv()

	tmpDir := testutils.WorkDir(t, v)
	tgPath := filepath.Join(tmpDir, "terragrunt.hcl")
	docURI := uri.File(tgPath)

	content := `inputs = {
  v = local.nonexistent
}
`
	_, err := testutils.CreateFile(v, tmpDir, "terragrunt.hcl", content)
	require.NoError(t, err)

	l := testutils.NewTestLogger(t)
	s := tg.NewState(testutils.NewDocs(t))
	s.OpenDocument(t.Context(), l, v, venv.Policy{}, docURI, content)

	// Cursor on `nonexistent` — no `locals` block defines it.
	resp := s.Definition(l, v, 1, docURI, protocol.Position{Line: 1, Character: 18})

	assert.Nil(t, resp.Result)
}

func TestState_Definition_DependencyConfigPathNotKnownString(t *testing.T) {
	t.Parallel()

	tc := []struct {
		name  string
		attrs string
	}{
		{name: "list", attrs: `config_path = ["../vpc"]`},
		{name: "bool", attrs: `config_path = true`},
		{name: "number", attrs: `config_path = 1`},
		{name: "unknown string", attrs: `config_path = "${dependency.other.outputs.path}/vpc"`},
		{
			name: "null string on a disabled dependency",
			attrs: `config_path = tostring(null)
  enabled     = false`,
		},
	}

	for _, tt := range tc {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			v := venv.MemVenv()

			tmpDir := testutils.WorkDir(t, v)
			docURI := uri.File(filepath.Join(tmpDir, "terragrunt.hcl"))

			content := `dependency "vpc" {
  ` + tt.attrs + `
}
`
			l := testutils.NewTestLogger(t)
			s := tg.NewState(testutils.NewDocs(t))
			s.OpenDocument(t.Context(), l, v, venv.Policy{}, docURI, content)

			resp := s.Definition(l, v, 1, docURI, protocol.Position{Line: 1, Character: 16})

			assert.Nil(t, resp.Result)
		})
	}
}

func TestState_Definition_DependencyConfigPath(t *testing.T) {
	t.Parallel()

	tc := []struct {
		configPath func(unitDir, vpcDir, jsonDir string) string
		want       func(unitDir, vpcDir, jsonDir string) string
		name       string
	}{
		{
			name:       "relative directory",
			configPath: func(_, _, _ string) string { return `"../vpc"` },
			want: func(_, vpcDir, _ string) string {
				return filepath.Join(vpcDir, "terragrunt.hcl")
			},
		},
		{
			name:       "relative directory with a parent segment",
			configPath: func(_, _, _ string) string { return `"../vpc/../vpc"` },
			want: func(_, vpcDir, _ string) string {
				return filepath.Join(vpcDir, "terragrunt.hcl")
			},
		},
		{
			name:       "absolute directory with a parent segment",
			configPath: func(_, _, _ string) string { return `"${get_terragrunt_dir()}/../vpc"` },
			want: func(_, vpcDir, _ string) string {
				return filepath.Join(vpcDir, "terragrunt.hcl")
			},
		},
		{
			name: "absolute directory",
			configPath: func(_, vpcDir, _ string) string {
				return strconv.Quote(filepath.ToSlash(vpcDir))
			},
			want: func(_, vpcDir, _ string) string {
				return filepath.Join(vpcDir, "terragrunt.hcl")
			},
		},
		{
			name: "absolute directory of this unit",
			configPath: func(unitDir, _, _ string) string {
				return strconv.Quote(filepath.ToSlash(unitDir))
			},
			want: func(unitDir, _, _ string) string {
				return filepath.Join(unitDir, "terragrunt.hcl")
			},
		},
		{
			name: "absolute config file",
			configPath: func(_, vpcDir, _ string) string {
				return strconv.Quote(filepath.ToSlash(filepath.Join(vpcDir, "terragrunt.hcl")))
			},
			want: func(_, vpcDir, _ string) string {
				return filepath.Join(vpcDir, "terragrunt.hcl")
			},
		},
		{
			name:       "absolute config file with a parent segment",
			configPath: func(_, _, _ string) string { return `"${get_terragrunt_dir()}/../vpc/terragrunt.hcl"` },
			want: func(_, vpcDir, _ string) string {
				return filepath.Join(vpcDir, "terragrunt.hcl")
			},
		},
		{
			name:       "relative config file",
			configPath: func(_, _, _ string) string { return `"../vpc/terragrunt.hcl"` },
			want: func(_, vpcDir, _ string) string {
				return filepath.Join(vpcDir, "terragrunt.hcl")
			},
		},
		{
			name: "json config directory",
			configPath: func(_, _, jsonDir string) string {
				return strconv.Quote(filepath.ToSlash(jsonDir))
			},
			want: func(_, _, jsonDir string) string {
				return filepath.Join(jsonDir, "terragrunt.hcl.json")
			},
		},
		{
			name:       "relative json config file",
			configPath: func(_, _, _ string) string { return `"../json/terragrunt.hcl.json"` },
			want: func(_, _, jsonDir string) string {
				return filepath.Join(jsonDir, "terragrunt.hcl.json")
			},
		},
		{
			name:       "current directory",
			configPath: func(_, _, _ string) string { return `"."` },
			want: func(unitDir, _, _ string) string {
				return filepath.Join(unitDir, "terragrunt.hcl")
			},
		},
		{
			name:       "current directory with a slash",
			configPath: func(_, _, _ string) string { return `"./"` },
			want: func(unitDir, _, _ string) string {
				return filepath.Join(unitDir, "terragrunt.hcl")
			},
		},
		{
			name:       "empty path",
			configPath: func(_, _, _ string) string { return `""` },
			want:       func(_, _, _ string) string { return "" },
		},
		{
			name:       "parent directory without a config file",
			configPath: func(_, _, _ string) string { return `".."` },
			want:       func(_, _, _ string) string { return "" },
		},
		{
			name:       "missing directory",
			configPath: func(_, _, _ string) string { return `"../missing"` },
			want:       func(_, _, _ string) string { return "" },
		},
		{
			name: "stack directory",
			configPath: func(unitDir, _, _ string) string {
				return strconv.Quote(filepath.ToSlash(filepath.Join(filepath.Dir(unitDir), "stack")))
			},
			want: func(unitDir, _, _ string) string {
				return filepath.Join(filepath.Dir(unitDir), "stack", "terragrunt.stack.hcl")
			},
		},
		{
			name: "directory with a unit file and a stack file",
			configPath: func(unitDir, _, _ string) string {
				return strconv.Quote(filepath.ToSlash(filepath.Join(filepath.Dir(unitDir), "both")))
			},
			want: func(unitDir, _, _ string) string {
				return filepath.Join(filepath.Dir(unitDir), "both", "terragrunt.stack.hcl")
			},
		},
		{
			name:       "directory named as a config file",
			configPath: func(_, _, _ string) string { return `"../named"` },
			want:       func(_, _, _ string) string { return "" },
		},
		{
			name:       "stack path that is a directory",
			configPath: func(_, _, _ string) string { return `"../stackdir"` },
			want:       func(_, _, _ string) string { return "" },
		},
		{
			name:       "unit file path that is a directory",
			configPath: func(_, _, _ string) string { return `"../unitdir/terragrunt.hcl"` },
			want: func(unitDir, _, _ string) string {
				return filepath.Join(filepath.Dir(unitDir), "unitdir", "terragrunt.hcl", "terragrunt.hcl")
			},
		},
		{
			name: "missing absolute directory",
			configPath: func(unitDir, _, _ string) string {
				return strconv.Quote(filepath.ToSlash(filepath.Join(filepath.Dir(unitDir), "missing")))
			},
			want: func(_, _, _ string) string { return "" },
		},
	}

	for _, tt := range tc {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			v := venv.MemVenv()
			tmpDir := testutils.WorkDir(t, v)
			unitDir := filepath.Join(tmpDir, "foo")
			vpcDir := filepath.Join(tmpDir, "vpc")
			jsonDir := filepath.Join(tmpDir, "json")

			_, err := testutils.CreateFile(v, vpcDir, "terragrunt.hcl", "")
			require.NoError(t, err)

			_, err = testutils.CreateFile(v, jsonDir, "terragrunt.hcl.json", "{}")
			require.NoError(t, err)

			stackDir := filepath.Join(tmpDir, "stack")
			_, err = testutils.CreateFile(v, stackDir, "terragrunt.stack.hcl", "")
			require.NoError(t, err)

			bothDir := filepath.Join(tmpDir, "both")
			_, err = testutils.CreateFile(v, bothDir, "terragrunt.hcl", "")
			require.NoError(t, err)
			_, err = testutils.CreateFile(v, bothDir, "terragrunt.stack.hcl", "")
			require.NoError(t, err)

			require.NoError(t, v.FS.MkdirAll(filepath.Join(tmpDir, "named", "terragrunt.hcl"), 0o755))

			stackDirPath := filepath.Join(tmpDir, "stackdir")
			_, err = testutils.CreateFile(v, stackDirPath, "terragrunt.hcl.json", "{}")
			require.NoError(t, err)
			require.NoError(t, v.FS.MkdirAll(filepath.Join(stackDirPath, "terragrunt.stack.hcl"), 0o755))

			unitFileDir := filepath.Join(tmpDir, "unitdir", "terragrunt.hcl")
			_, err = testutils.CreateFile(v, unitFileDir, "terragrunt.hcl", "")
			require.NoError(t, err)
			_, err = testutils.CreateFile(v, unitFileDir, "terragrunt.stack.hcl", "")
			require.NoError(t, err)

			loc := dependencyDefinition(t, v, unitDir, tt.configPath(unitDir, vpcDir, jsonDir))

			wantPath := tt.want(unitDir, vpcDir, jsonDir)
			if wantPath == "" {
				assert.Nil(t, loc)

				return
			}

			require.NotNil(t, loc)
			assert.Equal(t, uri.File(wantPath), loc.URI)
			assert.Equal(t, protocol.Range{}, loc.Range)
		})
	}
}

func dependencyDefinition(t *testing.T, v *venv.Venv, unitDir, configPath string) *protocol.Location {
	t.Helper()

	content := "dependency \"vpc\" {\n    config_path = " + configPath + "\n}\n"
	docURI := uri.File(filepath.Join(unitDir, "terragrunt.hcl"))

	_, err := testutils.CreateFile(v, unitDir, "terragrunt.hcl", content)
	require.NoError(t, err)

	l := testutils.NewTestLogger(t)
	s := tg.NewState(testutils.NewDocs(t))
	s.OpenDocument(t.Context(), l, v, venv.Policy{}, docURI, content)

	resp := s.Definition(l, v, 1, docURI, protocol.Position{Line: 1, Character: 18})

	return resp.Result
}

func TestState_Definition_DependencyConfigPathCleansMissingParent(t *testing.T) {
	t.Parallel()

	v := venv.OSVenv().WithWriter(io.Discard).WithErrWriter(io.Discard)
	tmpDir := t.TempDir()
	unitDir := filepath.Join(tmpDir, "foo")
	vpcDir := filepath.Join(tmpDir, "vpc")

	_, err := testutils.CreateFile(v, vpcDir, "terragrunt.hcl", "")
	require.NoError(t, err)

	raw := filepath.ToSlash(tmpDir) + "/missing/../vpc"
	loc := dependencyDefinition(t, v, unitDir, strconv.Quote(raw))

	require.NotNil(t, loc)
	assert.Equal(t, uri.File(filepath.Join(vpcDir, "terragrunt.hcl")), loc.URI)
}
