package tg

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"terragrunt-ls/internal/ast"
	"terragrunt-ls/internal/docs"
	"terragrunt-ls/internal/logger"
	"terragrunt-ls/internal/lsp"
	"terragrunt-ls/internal/tg/completion"
	"terragrunt-ls/internal/tg/definition"
	"terragrunt-ls/internal/tg/hover"
	"terragrunt-ls/internal/tg/references"
	"terragrunt-ls/internal/tg/rename"
	"terragrunt-ls/internal/tg/store"
	"terragrunt-ls/internal/tg/text"
	"terragrunt-ls/internal/tg/valuesblock"
	"unicode/utf16"

	"github.com/gruntwork-io/terragrunt/pkg/config"
	"github.com/gruntwork-io/terragrunt/pkg/config/hclparse"
	"github.com/gruntwork-io/terragrunt/pkg/venv"
	"github.com/hashicorp/hcl/v2/hclsyntax"
	"github.com/hashicorp/hcl/v2/hclwrite"
	"github.com/zclconf/go-cty/cty"
	"go.lsp.dev/protocol"
	"go.lsp.dev/uri"
)

type State struct {
	// Map of file names to Terragrunt configs
	Configs map[string]*store.Store
	// Docs is the HCL reference that hover and completion show.
	Docs *docs.Docs
	// Map of file names to the files that their include blocks resolve to
	includes map[string][]string
	// The attributes and blocks that mark a file with another name as a Terragrunt configuration
	unitSchema unitSchema
	// Diagnostics for open included files from the last document update
	includedDiags []protocol.PublishDiagnosticsParams
}

func NewState(d *docs.Docs) State {
	return State{
		Configs:    map[string]*store.Store{},
		includes:   map[string][]string{},
		unitSchema: newUnitSchema(),
		Docs:       d,
	}
}

func (s *State) OpenDocument(
	ctx context.Context,
	l logger.Logger,
	v *venv.Venv,
	p venv.Policy,
	docURI uri.URI,
	text string,
) []protocol.Diagnostic {
	l.Debug(
		"Opening document",
		"uri", docURI,
		"text", text,
	)

	return s.updateState(ctx, l, v, p, docURI, text)
}

func (s *State) UpdateDocument(
	ctx context.Context,
	l logger.Logger,
	v *venv.Venv,
	p venv.Policy,
	docURI uri.URI,
	text string,
) []protocol.Diagnostic {
	l.Debug(
		"Updating document",
		"uri", docURI,
		"text", text,
	)

	return s.updateState(ctx, l, v, p, docURI, text)
}

func (s *State) updateState(
	ctx context.Context,
	l logger.Logger,
	v *venv.Venv,
	p venv.Policy,
	docURI uri.URI,
	text string,
) []protocol.Diagnostic {
	s.includedDiags = nil

	filename := docURI.FsPath()
	before := slices.Clone(s.includes[filename])
	diags := s.applyDocument(ctx, l, v, p, docURI, text)
	s.publishOpenIncludes(ctx, l, v, p, filename, before)

	return diags
}

func (s *State) IncludedDiagnostics() []protocol.PublishDiagnosticsParams {
	return s.includedDiags
}

func (s *State) applyDocument(
	ctx context.Context,
	l logger.Logger,
	v *venv.Venv,
	p venv.Policy,
	docURI uri.URI,
	text string,
) []protocol.Diagnostic {
	filename := docURI.FsPath()

	// Keep the partial AST on errors, since the Terragrunt parser just below reports the same errors as diagnostics.
	indexedAST, err := ast.ParseHCLFile(filename, []byte(text))
	if err != nil {
		l.Debug(
			"Indexed AST with errors",
			"uri", docURI,
			"error", err,
		)
	}

	included := s.isIncluded(filename)

	fileType := DetectFileType(filename)
	if fileType == store.FileTypeUnknown && (included || s.unitSchema.accepts(indexedAST)) {
		fileType = store.FileTypeShared
	}

	st := &store.Store{
		AST:      indexedAST,
		CfgAsCty: cty.NilVal,
		Document: text,
		FileType: fileType,
	}

	var diags []protocol.Diagnostic

	switch fileType {
	case store.FileTypeUnit, store.FileTypeShared:
		cfg, unitDiags, parseErr := parseTerragruntBuffer(ctx, l, v, p, filename, text)
		if parseErr != nil {
			l.Error("Error parsing Terragrunt config", "error", parseErr)
		}

		l.Debug(
			"Config",
			"uri", docURI,
			"config", cfg,
		)

		cfgAsCty := cty.NilVal

		if cfg != nil {
			if converted, convErr := config.TerragruntConfigAsCty(cfg); convErr == nil {
				cfgAsCty = converted
			}
		}

		s.recordIncludes(ctx, l, v, p, filename, indexedAST, cfg, parseErr)

		st.Cfg = cfg
		st.CfgAsCty = cfgAsCty
		diags = unitDiags

		if included && !valuesBlockReported(parseErr, filename) {
			inInclude := config.ValuesBlockInIncludeError{ConfigPath: filename}
			diags = append(diags, valuesBlockDiagnostics(indexedAST, inInclude)...)
		}

	case store.FileTypeStack:
		stackCfg, stackDiags := ParseStackBuffer(ctx, l, v, p, filename, text)

		l.Debug(
			"Stack Config",
			"uri", docURI,
			"config", stackCfg,
		)

		st.StackCfg = stackCfg
		diags = stackDiags

	case store.FileTypeValues:
		// Values files are generated; only store the document for formatting.
		diags = []protocol.Diagnostic{}

	case store.FileTypeUnknown:
		diags = []protocol.Diagnostic{}
	}

	s.Configs[filename] = st

	return diags
}

func (s *State) Hover(
	ctx context.Context,
	l logger.Logger,
	id int,
	docURI uri.URI,
	position protocol.Position,
) lsp.HoverResponse {
	st, ok := s.Configs[docURI.FsPath()]
	if !ok {
		return newEmptyHoverResponse(id)
	}

	l.Debug(
		"Hovering over character",
		"uri", docURI,
		"position", position,
		"fileType", st.FileType,
	)

	if value, ok := localHover(l, st, position); ok {
		return newHoverResponse(id, value)
	}

	if value, ok := valueHover(st, position); ok {
		return newHoverResponse(id, value)
	}

	if value, ok := s.docsHover(ctx, st, position); ok {
		return newHoverResponse(id, value)
	}

	return newEmptyHoverResponse(id)
}

// localHover returns the value of the local under the cursor, as an HCL code
// fence.
func localHover(l logger.Logger, st *store.Store, position protocol.Position) (string, bool) {
	if st.FileType != store.FileTypeUnit && st.FileType != store.FileTypeShared {
		return "", false
	}

	l.Debug(
		"Config",
		"config", st.Cfg,
	)

	word, context := hover.GetHoverTargetWithContext(l, st, position)

	l.Debug(
		"Hovering with context",
		"word", word,
		"context", context,
	)

	if word == "" || context != hover.HoverContextLocal || st.Cfg == nil {
		return "", false
	}

	if _, ok := st.Cfg.Locals[word]; !ok {
		return "", false
	}

	if st.CfgAsCty.IsNull() {
		return "", false
	}

	locals := st.CfgAsCty.GetAttr("locals")
	localVal := locals.GetAttr(word)

	f := hclwrite.NewEmptyFile()
	rootBody := f.Body()
	rootBody.SetAttributeValue(word, localVal)

	return text.WrapAsHCLCodeFence(strings.TrimSpace(string(f.Bytes()))), true
}

// valueHover returns the declaration of the value that the `values.<name>` under the cursor names, in Markdown.
func valueHover(st *store.Store, position protocol.Position) (string, bool) {
	name, ok := hover.GetValueTarget(st.AST, position)
	if !ok {
		return "", false
	}

	value, ok := lookupValue(st, name)
	if !ok {
		return "", false
	}

	return value.Markdown(), true
}

// lookupValue returns the declaration of the value name in the values block of st.
func lookupValue(st *store.Store, name string) (*valuesblock.Value, bool) {
	block, ok := valuesblock.Find(st.AST.HCLFile)
	if !ok {
		return nil, false
	}

	return block.Lookup(name)
}

// docsHover returns the reference docs of the block, attribute, or function
// under the cursor, as Markdown.
func (s *State) docsHover(ctx context.Context, st *store.Store, position protocol.Position) (string, bool) {
	cfg, ok := st.FileType.DocsConfig()
	if !ok {
		return "", false
	}

	kind, name, ok := hover.GetDocsTarget(st, position)
	if !ok {
		return "", false
	}

	return s.Docs.Hover(ctx, cfg, kind, name)
}

func newHoverResponse(id int, value string) lsp.HoverResponse {
	return lsp.HoverResponse{
		RPC: lsp.RPCVersion,
		ID:  &id,
		Result: &lsp.HoverResult{
			Contents: protocol.MarkupContent{
				Kind:  protocol.MarkupKindMarkdown,
				Value: value,
			},
		},
	}
}

func newEmptyHoverResponse(id int) lsp.HoverResponse {
	return lsp.HoverResponse{
		RPC: lsp.RPCVersion,
		ID:  &id,
	}
}

func (s *State) Definition(
	l logger.Logger,
	v *venv.Venv,
	id int,
	docURI uri.URI,
	position protocol.Position,
) lsp.DefinitionResponse {
	st, ok := s.Configs[docURI.FsPath()]
	if !ok {
		return newEmptyDefinitionResponse(id)
	}

	l.Debug(
		"Definition requested",
		"uri", docURI,
		"position", position,
		"fileType", st.FileType,
	)

	if st.AST == nil {
		return newEmptyDefinitionResponse(id)
	}

	if st.FileType == store.FileTypeStack {
		return s.definitionStack(l, v, id, st, docURI, position)
	}

	if st.FileType == store.FileTypeValues {
		return newEmptyDefinitionResponse(id)
	}

	return s.definitionUnit(l, v, id, st, docURI, position)
}

// findLocalDefinition locates the `<name> = ...` declaration in the current
// file's locals block. Returns the location of the bare identifier.
func (s *State) findLocalDefinition(
	l logger.Logger,
	st *store.Store,
	docURI uri.URI,
	position protocol.Position,
	name string,
) (protocol.Location, bool) {
	target := rename.GetRenameTarget(l, st, position)
	if target.Context != rename.RenameContextLocal || target.Name != name {
		return protocol.Location{}, false
	}

	for _, occ := range rename.FindAllOccurrences(target, docURI.FsPath(), st) {
		if !occ.IsDefinition {
			continue
		}

		return protocol.Location{
			URI:   uri.File(occ.File),
			Range: occ.Range,
		}, true
	}

	return protocol.Location{}, false
}

func newEmptyDefinitionResponse(id int) lsp.DefinitionResponse {
	return lsp.DefinitionResponse{
		RPC: lsp.RPCVersion,
		ID:  &id,
	}
}

func (s *State) TextDocumentCompletion(
	l logger.Logger,
	id int,
	docURI uri.URI,
	position protocol.Position,
) lsp.CompletionResponse {
	st, ok := s.Configs[docURI.FsPath()]
	if !ok {
		return lsp.CompletionResponse{
			RPC: lsp.RPCVersion, ID: &id,
			Result: []protocol.CompletionItem{},
		}
	}

	items := completion.GetCompletions(l, s.Docs, st, position)

	response := lsp.CompletionResponse{
		RPC:    "2.0",
		ID:     &id,
		Result: items,
	}

	return response
}

func (s *State) TextDocumentFormatting(l logger.Logger, id int, docURI uri.URI) lsp.FormatResponse {
	st, ok := s.Configs[docURI.FsPath()]
	if !ok {
		return lsp.FormatResponse{
			RPC: lsp.RPCVersion, ID: &id,
			Result: []protocol.TextEdit{},
		}
	}

	l.Debug(
		"Formatting requested",
		"uri", docURI,
	)

	formatted := hclwrite.Format([]byte(st.Document))

	return lsp.FormatResponse{
		RPC: lsp.RPCVersion,
		ID:  &id,
		Result: []protocol.TextEdit{
			{
				Range: protocol.Range{
					Start: protocol.Position{
						Line:      0,
						Character: 0,
					},
					End: getEndOfDocument(st.Document),
				},
				NewText: string(formatted),
			},
		},
	}
}

func (s *State) PrepareRename(
	l logger.Logger,
	id int,
	docURI uri.URI,
	position protocol.Position,
) lsp.PrepareRenameResponse {
	empty := lsp.PrepareRenameResponse{
		RPC: lsp.RPCVersion, ID: &id,
		Result: nil,
	}

	st, ok := s.Configs[docURI.FsPath()]
	if !ok || !canRename(st) {
		return empty
	}

	target := rename.GetRenameTarget(l, st, position)
	if target.Context == rename.RenameContextNull {
		return empty
	}

	return lsp.PrepareRenameResponse{
		RPC: lsp.RPCVersion, ID: &id,
		Result: &lsp.PrepareRenameResult{
			Range:       target.IdentRange,
			Placeholder: target.Name,
		},
	}
}

func (s *State) TextDocumentRename(
	l logger.Logger,
	id int,
	docURI uri.URI,
	position protocol.Position,
	newName string,
) lsp.RenameResponse {
	empty := lsp.RenameResponse{
		RPC: lsp.RPCVersion, ID: &id,
		Result: nil,
	}

	st, ok := s.Configs[docURI.FsPath()]
	if !ok || !canRename(st) {
		return empty
	}

	if !rename.IsValidIdentifier(newName) {
		l.Debug(
			"Rejecting invalid identifier",
			"newName", newName,
		)

		return empty
	}

	target := rename.GetRenameTarget(l, st, position)
	if target.Context == rename.RenameContextNull {
		return empty
	}

	occurrences := rename.FindAllOccurrences(target, docURI.FsPath(), st)
	if len(occurrences) == 0 {
		return empty
	}

	changes := map[uri.URI][]protocol.TextEdit{}

	for _, occ := range occurrences {
		fileURI := uri.File(occ.File)
		changes[fileURI] = append(changes[fileURI], protocol.TextEdit{
			Range:   occ.Range,
			NewText: newName,
		})
	}

	return lsp.RenameResponse{
		RPC: lsp.RPCVersion, ID: &id,
		Result: &protocol.WorkspaceEdit{
			Changes: changes,
		},
	}
}

// canRename reports whether rename can run against this store. It accepts any
// HCL config or auxiliary file (e.g., common.hcl) but not stack/values files,
// whose syntax does not have the renameable `local`/`include`/`dependency` constructs.
func canRename(st *store.Store) bool {
	if st.AST == nil {
		return false
	}

	return st.FileType == store.FileTypeUnit ||
		st.FileType == store.FileTypeShared ||
		st.FileType == store.FileTypeUnknown
}

// isIncluded reports whether an include block of a parsed file resolves to filename.
func (s *State) isIncluded(filename string) bool {
	for _, paths := range s.includes {
		if slices.Contains(paths, filename) {
			return true
		}
	}

	return false
}

// includePaths returns the files that the include blocks of cfg resolve to. filename is the file that cfg was parsed
// from.
func includePaths(filename string, cfg *config.TerragruntConfig) []string {
	paths := make([]string, 0, len(cfg.ProcessedIncludes))

	for _, include := range cfg.ProcessedIncludes {
		path := include.Path
		if !filepath.IsAbs(path) {
			path = filepath.Join(filepath.Dir(filename), path)
		}

		// Document paths come from a URI, which lowercases the drive letter on Windows.
		paths = append(paths, uri.File(path).FsPath())
	}

	return paths
}

func (s *State) recordIncludes(
	ctx context.Context,
	l logger.Logger,
	v *venv.Venv,
	p venv.Policy,
	filename string,
	indexed *ast.IndexedAST,
	cfg *config.TerragruntConfig,
	err error,
) {
	var paths []string
	if cfg != nil {
		paths = includePaths(filename, cfg)
	}

	if hasValuesIncludeErr(err) {
		for _, path := range includePathsFromSource(ctx, l, v, p, filename, indexed) {
			paths = addIncludePath(paths, filename, path)
		}

		paths = addIncludePath(paths, filename, siblingAutoInclude(l, v, filename))
	}

	paths = addIncludePath(paths, filename, includedValuesPath(filename, err))

	if cfg != nil || len(paths) > 0 {
		s.includes[filename] = paths
	}
}

// addIncludePath appends path when it names a file other than filename and paths does not already contain it.
func addIncludePath(paths []string, filename, path string) []string {
	if path == "" {
		return paths
	}

	path = filepath.Clean(uri.File(path).FsPath())
	if path == filepath.Clean(filename) || slices.Contains(paths, path) {
		return paths
	}

	return append(paths, path)
}

// includePathsFromSource returns the files the include blocks of indexed name.
func includePathsFromSource(
	ctx context.Context,
	l logger.Logger,
	v *venv.Venv,
	p venv.Policy,
	filename string,
	indexed *ast.IndexedAST,
) []string {
	if indexed == nil || indexed.HCLFile == nil {
		return nil
	}

	body, ok := indexed.HCLFile.Body.(*hclsyntax.Body)
	if !ok {
		return nil
	}

	parseCtx, pctx, diags, err := newParsingContext(ctx, filename, string(indexed.HCLFile.Bytes))
	if err != nil {
		l.Debug("Include paths were not evaluated", "error", err)

		return nil
	}

	if diags.HasErrors() {
		l.Debug("Include path parse reported diagnostics", "count", len(*diags))
	}

	limited, _ := restrict(v, p)
	store := new(config.Store)
	tgLogger := newTGLogger(l)

	file, err := pctx.NewParser(tgLogger, limited).ParseFromBytes(indexed.HCLFile.Bytes, filename)
	if err != nil {
		l.Debug("Include paths were not evaluated", "error", err)

		return nil
	}

	pathValue, pathErr := config.PathVariable(parseCtx, tgLogger, limited, store, pctx, file, nil)
	if pathErr != nil {
		l.Debug("Include paths were not evaluated", "error", pathErr)

		return nil
	}

	if pathValue != nil {
		pctx.Path = pathValue
	}

	evalCtx, err := config.CreateTerragruntEvalContext(
		parseCtx,
		tgLogger,
		limited,
		store,
		pctx,
		filename,
		hclparse.AnyFunctionCalls(),
		nil,
	)
	if err != nil {
		l.Debug("Include paths were not evaluated", "error", err)

		return nil
	}

	var paths []string

	for _, block := range body.Blocks {
		if block.Type != "include" {
			continue
		}

		attr, found := block.Body.Attributes["path"]
		if !found {
			continue
		}

		value, diags := attr.Expr.Value(evalCtx)
		if diags.HasErrors() || !value.Type().Equals(cty.String) || !value.IsWhollyKnown() {
			continue
		}

		path := value.AsString()
		if !filepath.IsAbs(path) {
			path = filepath.Join(filepath.Dir(filename), path)
		}

		paths = addIncludePath(paths, filename, uri.File(path).FsPath())
	}

	return paths
}

// siblingAutoInclude returns the terragrunt.autoinclude.hcl file beside filename when that file exists.
func siblingAutoInclude(l logger.Logger, v *venv.Venv, filename string) string {
	path := filepath.Join(filepath.Dir(filename), "terragrunt.autoinclude.hcl")

	if _, err := v.FS.Stat(path); err != nil {
		if !os.IsNotExist(err) {
			l.Debug("Autoinclude file was not read", "error", err)
		}

		return ""
	}

	return uri.File(path).FsPath()
}

func hasValuesIncludeErr(err error) bool {
	var inInclude config.ValuesBlockInIncludeError

	return errors.As(err, &inInclude)
}

func valuesBlockReported(err error, filename string) bool {
	var inInclude config.ValuesBlockInIncludeError
	if !errors.As(err, &inInclude) {
		return false
	}

	return uri.File(inInclude.ConfigPath).FsPath() == filename
}

func includedValuesPath(filename string, err error) string {
	var inInclude config.ValuesBlockInIncludeError
	if !errors.As(err, &inInclude) {
		return ""
	}

	path := uri.File(inInclude.ConfigPath).FsPath()
	if path == "" || path == filename {
		return ""
	}

	return path
}

func (s *State) publishOpenIncludes(
	ctx context.Context,
	l logger.Logger,
	v *venv.Venv,
	p venv.Policy,
	filename string,
	before []string,
) {
	seen := map[string]struct{}{}

	for _, path := range append(slices.Clone(before), s.includes[filename]...) {
		if path == "" || path == filename {
			continue
		}

		if _, ok := seen[path]; ok {
			continue
		}

		seen[path] = struct{}{}

		st, open := s.Configs[path]
		if !open {
			continue
		}

		s.includedDiags = append(s.includedDiags, protocol.PublishDiagnosticsParams{
			URI:         uri.File(path),
			Diagnostics: s.applyDocument(ctx, l, v, p, uri.File(path), st.Document),
		})
	}
}

func (s *State) TextDocumentReferences(
	l logger.Logger,
	id int,
	docURI uri.URI,
	position protocol.Position,
	includeDeclaration bool,
) lsp.ReferencesResponse {
	empty := lsp.ReferencesResponse{
		RPC: lsp.RPCVersion, ID: &id,
		Result: nil,
	}

	st, ok := s.Configs[docURI.FsPath()]
	if !ok || !canRename(st) {
		return empty
	}

	locations := references.GetReferences(l, st, position, docURI.FsPath(), includeDeclaration)
	if len(locations) == 0 {
		return empty
	}

	return lsp.ReferencesResponse{
		RPC: lsp.RPCVersion, ID: &id,
		Result: locations,
	}
}

// getEndOfDocument returns the position just past the last character of doc.
func getEndOfDocument(doc string) protocol.Position {
	lines := strings.Split(doc, "\n")

	units := 0
	for _, r := range lines[len(lines)-1] {
		units += utf16.RuneLen(r)
	}

	return protocol.Position{
		Line:      uint32(len(lines) - 1),
		Character: uint32(units),
	}
}

// definitionUnit answers go-to-definition in a unit or unknown Terragrunt file.
func (s *State) definitionUnit(
	l logger.Logger,
	v *venv.Venv,
	id int,
	st *store.Store,
	docURI uri.URI,
	position protocol.Position,
) lsp.DefinitionResponse {
	target, context := definition.GetDefinitionTargetWithContext(l, st, position)
	if target == "" {
		return newEmptyDefinitionResponse(id)
	}

	var (
		loc protocol.Location
		ok  bool
	)

	switch context {
	case definition.DefinitionContextLocal:
		loc, ok = s.findLocalDefinition(l, st, docURI, position, target)
	case definition.DefinitionContextInclude:
		loc, ok = includeLocation(st.Cfg, docURI, target)
	case definition.DefinitionContextDependency:
		loc, ok = dependencyLocation(l, v, st.Cfg, docURI, target)
	case definition.DefinitionContextValue:
		loc, ok = valueLocation(st, docURI, target)
	}

	if !ok {
		l.Debug("No definition found", "target", target, "context", context)
		return newEmptyDefinitionResponse(id)
	}

	l.Debug("Definition discovered", "target", target, "context", context, "location", loc)

	return newDefinitionResponse(id, loc)
}

// definitionStack answers go-to-definition in a terragrunt.stack.hcl file.
func (s *State) definitionStack(
	l logger.Logger,
	v *venv.Venv,
	id int,
	st *store.Store,
	docURI uri.URI,
	position protocol.Position,
) lsp.DefinitionResponse {
	name, context := definition.GetDefinitionTargetWithContext(l, st, position)
	if context == definition.DefinitionContextValue {
		loc, ok := valueLocation(st, docURI, name)
		if !ok {
			return newEmptyDefinitionResponse(id)
		}

		return newDefinitionResponse(id, loc)
	}

	target := definition.StackDefinitionTarget(l, v.FS, st, position, filepath.Dir(docURI.FsPath()))
	if target == "" {
		return newEmptyDefinitionResponse(id)
	}

	l.Debug("Stack definition discovered", "target", target)

	return newDefinitionResponse(id, protocol.Location{URI: uri.File(target)})
}

// valueLocation returns the location of the label of the value block that declares name in the values block of st.
func valueLocation(st *store.Store, docURI uri.URI, name string) (protocol.Location, bool) {
	value, ok := lookupValue(st, name)
	if !ok {
		return protocol.Location{}, false
	}

	return protocol.Location{URI: docURI, Range: ast.FromHCLRange(st.Document, value.NameRange)}, true
}

// includeLocation returns the start of the file that the include block named name points
// at. cfg is nil when the document failed to parse, which yields no location.
func includeLocation(cfg *config.TerragruntConfig, docURI uri.URI, name string) (protocol.Location, bool) {
	if cfg == nil {
		return protocol.Location{}, false
	}

	for _, include := range cfg.ProcessedIncludes {
		if include.Name != name {
			continue
		}

		path := include.Path
		if !filepath.IsAbs(path) {
			path = filepath.Join(filepath.Dir(docURI.FsPath()), path)
		}

		return protocol.Location{URI: uri.File(path)}, true
	}

	return protocol.Location{}, false
}

// dependencyLocation returns the start of the config that the dependency block named name
// points at, when config_path evaluated to a known string and that config exists. cfg is nil
// when the document failed to parse, which yields no location.
func dependencyLocation(
	l logger.Logger,
	v *venv.Venv,
	cfg *config.TerragruntConfig,
	docURI uri.URI,
	name string,
) (protocol.Location, bool) {
	if cfg == nil {
		return protocol.Location{}, false
	}

	idx := slices.IndexFunc(cfg.TerragruntDependencies, func(dep config.Dependency) bool {
		return dep.Name == name
	})
	if idx < 0 {
		return protocol.Location{}, false
	}

	configPath := cfg.TerragruntDependencies[idx].ConfigPath
	if configPath.IsNull() || !configPath.IsWhollyKnown() || !configPath.Type().Equals(cty.String) {
		return protocol.Location{}, false
	}

	path := configPath.AsString()
	if !filepath.IsAbs(path) {
		path = filepath.Join(filepath.Dir(docURI.FsPath()), path, "terragrunt.hcl")
	}

	if _, err := v.FS.Stat(path); err != nil {
		l.Warn("Dependency does not exist", "dependency", name, "error", err)
		return protocol.Location{}, false
	}

	return protocol.Location{URI: uri.File(path)}, true
}

// newDefinitionResponse answers a definition request with loc.
func newDefinitionResponse(id int, loc protocol.Location) lsp.DefinitionResponse {
	return lsp.DefinitionResponse{
		RPC:    lsp.RPCVersion,
		ID:     &id,
		Result: &loc,
	}
}
