package tg

import (
	"context"
	"errors"
	"net/http"
	"path/filepath"
	"slices"
	"strings"

	"terragrunt-ls/internal/ast"
	"terragrunt-ls/internal/logger"
	"terragrunt-ls/internal/tg/store"
	"terragrunt-ls/internal/tg/valuesblock"

	"github.com/gruntwork-io/terragrunt/pkg/config"
	tgLog "github.com/gruntwork-io/terragrunt/pkg/log"
	"github.com/gruntwork-io/terragrunt/pkg/log/format"
	"github.com/gruntwork-io/terragrunt/pkg/options"
	"github.com/gruntwork-io/terragrunt/pkg/venv"
	"github.com/hashicorp/hcl/v2"
	"github.com/hashicorp/hcl/v2/gohcl"
	"github.com/hashicorp/hcl/v2/hclsyntax"
	"github.com/sirupsen/logrus"
	"github.com/zclconf/go-cty/cty"
	"go.lsp.dev/protocol"
)

const defaultMaxFoldersToCheck = 100

func newTGLogger(l logger.Logger) tgLog.Logger {
	return tgLog.New(
		tgLog.WithOutput(l.Writer()),
		tgLog.WithLevel(tgLog.FromLogrusLevel(logrus.Level(l.Level()))),
		tgLog.WithFormatter(format.NewFormatter(format.NewJSONFormatPlaceholders())),
	)
}

// restrict returns a copy of v that is limited to p, and a recorder that
// collects the denials from that copy.
func restrict(v *venv.Venv, p venv.Policy) (*venv.Venv, *denialRecorder) {
	rec := newDenialRecorder()
	p.Observe = rec.observe

	// When p grants env, venv.Restrict shares v's environment map with the
	// copy. v is reused for every parse, so each parse gets its own clone.
	r := venv.Restrict(v.WithEnvCloned(), p)
	if p.Granted.Has(venv.CapabilityHTTP) {
		return r, rec
	}

	c := *r.HTTP
	c.Transport = noRetryTransport{next: c.Transport}

	return r.WithHTTP(&c), rec
}

// newParsingContext builds a terragrunt ParsingContext for filename, whose
// contents are text, and returns a pointer to the HCL diagnostics slice that
// the parser will populate. The subjects of diagnostics in filename count bytes
// in text.
func newParsingContext(
	ctx context.Context,
	filename, text string,
) (context.Context, *config.ParsingContext, *hcl.Diagnostics, error) {
	parseDiags := &hcl.Diagnostics{}

	opts, err := options.NewTerragruntOptionsWithConfigPath(filename)
	if err != nil {
		return ctx, nil, nil, err
	}

	opts.Experiments.ExperimentMode()

	pctx := config.NewParsingContext(config.WithStrictControls(opts.StrictControls))
	pctx.Experiments = opts.Experiments
	pctx.TerragruntConfigPath = filename
	pctx.OriginalTerragruntConfigPath = filename
	pctx.WorkingDir = filepath.Dir(filename)
	pctx.DownloadDir = opts.DownloadDir
	pctx.SkipOutput = true
	pctx.MaxFoldersToCheck = defaultMaxFoldersToCheck
	pctx.Parser.DiagnosticsHandler = func(file *hcl.File, hclDiags hcl.Diagnostics) (hcl.Diagnostics, error) {
		kept := slices.DeleteFunc(slices.Clone(hclDiags), isSuppliedValuesDiag)
		if len(kept) == 0 {
			return nil, nil
		}

		*parseDiags = append(*parseDiags, rebaseDiags(file, kept, filename, text)...)

		return kept, nil
	}

	return config.WithCaches(ctx), pctx, parseDiags, nil
}

// missingRequiredValueSummary starts the summary of the diagnostic for a declared value without a default that
// nothing sets.
const missingRequiredValueSummary = "Missing required value"

// isSuppliedValuesDiag reports whether diag points into a terragrunt.values.hcl file, or reports a required value that
// nothing sets, as in a unit in a catalog.
//
// When the handler drops such a diagnostic, Terragrunt makes the value unknown and continues the parse.
func isSuppliedValuesDiag(diag *hcl.Diagnostic) bool {
	if strings.HasPrefix(diag.Summary, missingRequiredValueSummary) {
		return true
	}

	return diag.Subject != nil && DetectFileType(diag.Subject.Filename) == store.FileTypeValues
}

// ParseTerragruntBuffer parses text as the unit configuration at filename. The
// parse runs in a copy of v that is limited to p, with text in place of the file at filename.
//
// The returned diagnostics include an Information diagnostic for each distinct
// command or SOPS decryption that p denied. The parse replaces p.Observe to
// collect the denials, so an Observe set by the caller is never called.
func ParseTerragruntBuffer(
	ctx context.Context,
	l logger.Logger,
	v *venv.Venv,
	p venv.Policy,
	filename, text string,
) (*config.TerragruntConfig, []protocol.Diagnostic) {
	tgLogger := newTGLogger(l)
	v, denials := restrict(v, p)

	ctx, pctx, parseDiags, err := newParsingContext(ctx, filename, text)
	if err != nil {
		l.Error("Error building the Terragrunt parsing context", "error", err)

		return nil, []protocol.Diagnostic{}
	}

	cfg, err := new(config.Store).ResolveRunConfigFromBytes(
		ctx,
		tgLogger,
		v,
		pctx,
		filename,
		[]byte(text),
	)
	if err != nil {
		// Just log the error for now
		l.Error("Error parsing Terragrunt config", "error", err)
	}

	filteredDiags := filterHCLDiags(l, *parseDiags, filename, text)

	diags := slices.Concat(
		hclDiagsToLSPDiags(text, filteredDiags),
		pathDownloadDiagnostics(l, err, filename, text),
		valuesBlockInIncludeDiagnostics(l, err, filename, text),
		undeclaredValueDiagnostics(l, filename, text),
	)

	return cfg, append(diags, denials.diagnostics()...)
}

// valuesBlockInIncludeDiagnostics returns an Error diagnostic for a [config.ValuesBlockInIncludeError] in err. The
// diagnostic is at the values block when the error names filename, and at the start of the file otherwise.
func valuesBlockInIncludeDiagnostics(l logger.Logger, err error, filename, text string) []protocol.Diagnostic {
	var inInclude config.ValuesBlockInIncludeError
	if !errors.As(err, &inInclude) {
		return nil
	}

	if inInclude.ConfigPath != filename {
		return []protocol.Diagnostic{terragruntLSDiagnostic(inInclude.Error(), protocol.Range{})}
	}

	indexed, parseErr := ast.ParseHCLFile(filename, []byte(text))
	if parseErr != nil {
		l.Debug("Error indexing the buffer for the values block diagnostic", "error", parseErr)
	}

	return valuesBlockDiagnostics(indexed, inInclude)
}

// valuesBlockDiagnostics returns an Error diagnostic with the message of err at the values block of indexed, or none
// when indexed has no values block.
func valuesBlockDiagnostics(indexed *ast.IndexedAST, err error) []protocol.Diagnostic {
	block, ok := valuesblock.Find(indexed.HCLFile)
	if !ok {
		return nil
	}

	rng := ast.FromHCLRange(string(indexed.HCLFile.Bytes), block.DefRange)

	return []protocol.Diagnostic{terragruntLSDiagnostic(err.Error(), rng)}
}

// undeclaredValueDiagnostics returns an Error diagnostic for each values.<name> in the configuration text at filename
// that its values block does not declare.
func undeclaredValueDiagnostics(l logger.Logger, filename, text string) []protocol.Diagnostic {
	indexed, err := ast.ParseHCLFile(filename, []byte(text))
	if err != nil {
		l.Debug("Error indexing the buffer for the undeclared value diagnostics", "error", err)
	}

	diags, err := valuesblock.UndeclaredReads(indexed.HCLFile, filename)
	if err != nil {
		l.Error("Error finding the references to values", "error", err)
	}

	return hclDiagsToLSPDiags(text, diags)
}

// terragruntLSDiagnostic returns an Error diagnostic from terragrunt-ls with message at rng.
func terragruntLSDiagnostic(message string, rng protocol.Range) protocol.Diagnostic {
	return protocol.Diagnostic{
		Range:    rng,
		Severity: protocol.DiagnosticSeverityError,
		Source:   protocol.NewOptional("terragrunt-ls"),
		Message:  protocol.String(message),
	}
}

// pathDownloadDiagnostics returns an Error diagnostic at the local of a [config.PathDownloadInLocalsError] in err.
func pathDownloadDiagnostics(l logger.Logger, err error, filename, text string) []protocol.Diagnostic {
	var pathDownload config.PathDownloadInLocalsError
	if !errors.As(err, &pathDownload) {
		return nil
	}

	diag := protocol.Diagnostic{
		Severity: protocol.DiagnosticSeverityError,
		Source:   protocol.NewOptional("terragrunt-ls"),
		Message:  protocol.String(pathDownload.Error()),
	}

	if pathDownload.ConfigPath != filename {
		return []protocol.Diagnostic{diag}
	}

	indexed, parseErr := ast.ParseHCLFile(filename, []byte(text))
	if parseErr != nil {
		l.Debug("Error indexing the buffer for the path.download diagnostic", "error", parseErr)
	}

	if local, ok := indexed.Locals[pathDownload.Local]; ok {
		diag.Range = ast.FromHCLRange(text, local.Range())
	}

	return []protocol.Diagnostic{diag}
}

func filterHCLDiags(l logger.Logger, diags hcl.Diagnostics, filename, text string) hcl.Diagnostics {
	filtered := hcl.Diagnostics{}
	seen := map[diagKey]struct{}{}
	locals := declaredLocals(l, filename, text)

	for _, diag := range diags {
		if diag.Subject == nil {
			filtered = append(filtered, diag)

			continue
		}

		if diag.Subject.Filename != filename {
			continue
		}

		l.Debug(
			"Checking to see diag can be filtered.",
			"diag", diag,
			"filename", filename,
		)

		key := diagKey{severity: diag.Severity, summary: diag.Summary, detail: diag.Detail, subject: *diag.Subject}
		if _, ok := seen[key]; ok {
			l.Debug(
				"Filtering repeated diag",
				"diag", diag,
				"filename", filename,
			)

			continue
		}

		seen[key] = struct{}{}

		if isMissingOutputDiag(diag) {
			l.Debug(
				"Filtering output missing diag",
				"diag", diag,
				"filename", filename,
			)

			continue
		}

		if isParentFileNotFoundDiag(diag) {
			l.Debug(
				"Filtering parent file not found diag",
				"diag", diag,
				"filename", filename,
			)

			continue
		}

		if isUnknownValueDiag(diag) {
			l.Debug(
				"Filtering unknown value diag",
				"diag", diag,
				"filename", filename,
			)

			continue
		}

		if isUnresolvableAttributeDiag(diag, text, locals) {
			l.Debug(
				"Filtering unresolvable attribute diag",
				"diag", diag,
				"filename", filename,
			)

			continue
		}

		if isSharedPathDiag(diag) {
			l.Debug(
				"Filtering shared path field diag",
				"diag", diag,
				"filename", filename,
			)

			continue
		}

		filtered = append(filtered, diag)
	}

	return filtered
}

// declaredLocals returns the locals that text, the file at filename, declares.
func declaredLocals(l logger.Logger, filename, text string) ast.Scope {
	indexed, err := ast.ParseHCLFile(filename, []byte(text))
	if err != nil {
		l.Debug("Error indexing the buffer for its locals", "error", err)
	}

	return indexed.Locals
}

// diagKey holds the fields that make two diagnostics the same.
type diagKey struct {
	summary  string
	detail   string
	subject  hcl.Range
	severity hcl.DiagnosticSeverity
}

const (
	// UnsupportedAttributeSummary is the summary for an unsupported attribute diagnostic.
	UnsupportedAttributeSummary = "Unsupported attribute"

	// OutputsMissingDetail is the detail for a missing outputs attribute diagnostic.
	OutputsMissingDetail = "This object does not have an attribute named \"outputs\"."
)

func isMissingOutputDiag(diag *hcl.Diagnostic) bool {
	if diag.Summary != UnsupportedAttributeSummary {
		return false
	}

	if filepath.Base(diag.Subject.Filename) == "terragrunt.hcl" {
		return false
	}

	return diag.Detail == OutputsMissingDetail
}

// sharedPathFields are the path fields that Terragrunt sets only when another file includes or reads the file.
var sharedPathFields = []string{"include", "read", "stack"}

func isSharedPathDiag(diag *hcl.Diagnostic) bool {
	if diag.Expression == nil || shadowsPath(diag.EvalContext) {
		return false
	}

	fileType := DetectFileType(diag.Subject.Filename)
	if fileType != store.FileTypeShared && fileType != store.FileTypeUnknown {
		return false
	}

	switch diag.Summary {
	case UnsupportedAttributeSummary, invalidIndexSummary:
		traversal, diags := hcl.AbsTraversalForExpr(diag.Expression)

		return !diags.HasErrors() && readsSharedPathField(traversal)
	case ErrorInFunctionCallSummary:
		call, ok := diag.Expression.(*hclsyntax.FunctionCallExpr)

		return ok && call.Name == "try" && slices.ContainsFunc(call.Variables(), readsSharedPathField)
	default:
		return false
	}
}

// shadowsPath reports whether an expression in the chain of scope declares a path variable of its own.
func shadowsPath(scope *hcl.EvalContext) bool {
	declarations := 0

	for ; scope != nil; scope = scope.Parent() {
		if _, ok := scope.Variables[config.MetadataPath]; ok {
			declarations++
		}
	}

	return declarations > 1
}

// readsSharedPathField reports whether traversal reads a field of sharedPathFields and nothing in that field.
func readsSharedPathField(traversal hcl.Traversal) bool {
	steps := traversal.SimpleSplit().Rel
	if traversal.RootName() != config.MetadataPath || len(steps) != 1 {
		return false
	}

	switch step := steps[0].(type) {
	case hcl.TraverseAttr:
		return slices.Contains(sharedPathFields, step.Name)
	case hcl.TraverseIndex:
		return step.Key.Type() == cty.String && slices.Contains(sharedPathFields, step.Key.AsString())
	default:
		return false
	}
}

const (
	// invalidIndexSummary is the summary for an index that an object does not have.
	invalidIndexSummary = "Invalid index"
)

const (
	// ErrorInFunctionCallSummary is the summary for an error in a function call diagnostic.
	ErrorInFunctionCallSummary = "Error in function call"

	// ParentFileNotFoundErrorDetailPartial is the partial detail for a parent file not found diagnostic.
	ParentFileNotFoundErrorDetailPartial = `Call to function "find_in_parent_folders" failed: ParentFileNotFoundError`
)

func isParentFileNotFoundDiag(diag *hcl.Diagnostic) bool {
	if diag.Summary != ErrorInFunctionCallSummary {
		return false
	}

	return strings.HasPrefix(diag.Detail, ParentFileNotFoundErrorDetailPartial)
}

const (
	// unsuitableValueSummary is the summary for a value that an attribute cannot hold.
	unsuitableValueSummary = "Unsuitable value type"

	// unknownValueDetail is the detail for an attribute whose expression gave no value.
	unknownValueDetail = "Unsuitable value: value must be known"
)

// isUnknownValueDiag reports whether diag reports a value that is not known where Terragrunt needs one.
//
// A value is unknown because the parse leaves it unknown, such as a dependency's outputs or a value that a stack
// supplies, or because of another error, which has a diagnostic of its own where it happens. Either way there is
// nothing to fix where this diagnostic points.
func isUnknownValueDiag(diag *hcl.Diagnostic) bool {
	return diag.Summary == unsuitableValueSummary && diag.Detail == unknownValueDetail
}

const (
	// UnknownVariableSummary is the summary for an unknown variable diagnostic.
	UnknownVariableSummary = "Unknown variable"

	// ValuesUnknownVariableDetail is the detail for a missing "values" variable diagnostic.
	ValuesUnknownVariableDetail = `There is no variable named "values".`
)

// isUnresolvableAttributeDiag reports whether diag is an "Unknown variable" or "Unsupported attribute" error for an
// object that the parse cannot fill in: values, which terragrunt.values.hcl sets at run time, or a local that locals
// declares, which is missing because its own value has an error.
//
// A local that locals does not declare is a mistake, and its error stays.
func isUnresolvableAttributeDiag(diag *hcl.Diagnostic, text string, locals ast.Scope) bool {
	if diag.Summary == UnknownVariableSummary && diag.Detail == ValuesUnknownVariableDetail {
		return true
	}

	if diag.Summary != UnsupportedAttributeSummary {
		return false
	}

	// The subject is the attribute step, such as .name in local.name.
	before := text[:diag.Subject.Start.Byte]
	if strings.HasSuffix(before, config.MetadataValues) {
		return true
	}

	name := strings.TrimPrefix(text[diag.Subject.Start.Byte:diag.Subject.End.Byte], ".")
	_, declared := locals[name]

	return strings.HasSuffix(before, config.MetadataLocal) && declared
}

// hclDiagsToLSPDiags converts hclDiags, whose subjects are in text, to LSP diagnostics.
func hclDiagsToLSPDiags(text string, hclDiags hcl.Diagnostics) []protocol.Diagnostic {
	diags := make([]protocol.Diagnostic, 0, len(hclDiags))

	for _, diag := range hclDiags {
		var diagRange protocol.Range

		if diag.Subject != nil {
			diagRange = ast.FromHCLRange(text, *diag.Subject)
		}

		diags = append(diags, protocol.Diagnostic{
			Range:    diagRange,
			Severity: protocol.DiagnosticSeverity(diag.Severity),
			Source:   protocol.NewOptional("HCL"),
			Message:  protocol.String(diag.Summary + ": " + diag.Detail),
		})
	}

	return diags
}

// DetectFileType returns the FileType for the given filename based on its base name.
func DetectFileType(filename string) store.FileType {
	base := filepath.Base(filename)

	switch base {
	case "terragrunt.hcl":
		return store.FileTypeUnit
	case "terragrunt.stack.hcl":
		return store.FileTypeStack
	case "terragrunt.autoinclude.hcl":
		return store.FileTypeShared
	case "terragrunt.values.hcl":
		return store.FileTypeValues
	default:
		return store.FileTypeUnknown
	}
}

// ParseStackBuffer parses a terragrunt.stack.hcl file and returns the stack
// config and diagnostics. It limits v to p and reports denials in the same way
// as [ParseTerragruntBuffer].
func ParseStackBuffer(
	ctx context.Context,
	l logger.Logger,
	v *venv.Venv,
	p venv.Policy,
	filename, text string,
) (*config.StackConfig, []protocol.Diagnostic) {
	tgLogger := newTGLogger(l)
	v, denials := restrict(v, p)

	ctx, pctx, parseDiags, err := newParsingContext(ctx, filename, text)
	if err != nil {
		l.Error("Error building the Terragrunt parsing context", "error", err)

		return nil, []protocol.Diagnostic{}
	}

	cfg, err := config.ReadStackConfigString(ctx, tgLogger, v, new(config.Store), pctx, filename, text)
	if err != nil {
		// Just log the error for now
		l.Error("Error parsing stack config", "error", err)
	}

	filteredDiags := filterHCLDiags(l, *parseDiags, filename, text)

	diags := slices.Concat(
		hclDiagsToLSPDiags(text, filteredDiags),
		valuesBlockInIncludeDiagnostics(l, err, filename, text),
		undeclaredValueDiagnostics(l, filename, text),
	)

	return cfg, append(diags, denials.diagnostics()...)
}

// unitSchema holds the names of the attributes and blocks that Terragrunt accepts at the top level of a unit
// configuration.
type unitSchema struct {
	attributes map[string]struct{}
	blocks     map[string]struct{}
}

func newUnitSchema() unitSchema {
	implied, _ := gohcl.ImpliedBodySchema(&config.TerragruntConfigFile{})

	schema := unitSchema{
		attributes: make(map[string]struct{}, len(implied.Attributes)),
		blocks:     make(map[string]struct{}, len(implied.Blocks)),
	}

	for _, attr := range implied.Attributes {
		schema.attributes[attr.Name] = struct{}{}
	}

	for _, block := range implied.Blocks {
		schema.blocks[block.Type] = struct{}{}
	}

	return schema
}

// accepts reports whether every top-level attribute and block of file is one that a unit configuration can hold. A
// file with none is accepted.
func (u unitSchema) accepts(file *ast.IndexedAST) bool {
	body, ok := file.HCLFile.Body.(*hclsyntax.Body)
	if !ok {
		return false
	}

	for name := range body.Attributes {
		if _, ok := u.attributes[name]; !ok {
			return false
		}
	}

	for _, block := range body.Blocks {
		if _, ok := u.blocks[block.Type]; !ok {
			return false
		}
	}

	return true
}

// rebaseDiags returns diags with each subject in filename moved from file onto
// text. Terragrunt labels a bare include block and reparses the result before
// decoding, so the subjects of decode diagnostics count bytes in that rewritten
// source rather than in text.
func rebaseDiags(file *hcl.File, diags hcl.Diagnostics, filename, text string) hcl.Diagnostics {
	src := string(file.Bytes)
	rebased := make(hcl.Diagnostics, 0, len(diags))

	for _, diag := range diags {
		if diag.Subject == nil || diag.Subject.Filename != filename {
			rebased = append(rebased, diag)

			continue
		}

		// Terragrunt keeps using diag, and its subject can point into the
		// parsed AST, so the rebased subject goes on a copy.
		d := *diag
		d.Subject = new(ast.RebaseHCLRange(src, text, *diag.Subject))
		rebased = append(rebased, &d)
	}

	return rebased
}

// noRetryTransport sends each request through next and marks each error of next as one the AWS SDK does not retry.
type noRetryTransport struct {
	next http.RoundTripper
}

func (t noRetryTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	resp, err := t.next.RoundTrip(req)
	if err != nil {
		return nil, noRetryError{err: err}
	}

	return resp, nil
}

// noRetryError is a request error that the AWS SDK does not retry.
type noRetryError struct {
	err error
}

func (e noRetryError) Error() string {
	return e.err.Error()
}

func (e noRetryError) Unwrap() error {
	return e.err
}

// RetryableError tells the AWS SDK not to retry the request.
func (noRetryError) RetryableError() bool {
	return false
}
