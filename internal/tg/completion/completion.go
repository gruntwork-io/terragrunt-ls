// Package completion provides the logic for providing completions to the LSP client.
package completion

import (
	"bytes"
	"slices"
	"strconv"
	"strings"
	"terragrunt-ls/internal/ast"
	"terragrunt-ls/internal/docs"
	"terragrunt-ls/internal/logger"
	"terragrunt-ls/internal/tg/store"
	"terragrunt-ls/internal/tg/text"
	"terragrunt-ls/internal/tg/valuesblock"
	"unicode/utf16"

	"github.com/hashicorp/hcl/v2"
	"github.com/hashicorp/hcl/v2/hclsyntax"
	"go.lsp.dev/protocol"
)

// candidate is a block or attribute that completion offers, and the snippet it
// inserts.
type candidate struct {
	label   string
	snippet string
	kind    docs.Kind
}

// unitCandidates are the completions for terragrunt.hcl files.
var unitCandidates = []candidate{
	{label: "dependency", kind: docs.KindBlock, snippet: `dependency "${1}" {
	config_path = "${2}"
}`},
	{label: "inputs", kind: docs.KindAttribute, snippet: `inputs = {
	${1} = ${2}
}`},
	{label: "locals", kind: docs.KindBlock, snippet: `locals {
	${1} = ${2}
}`},
	{label: "feature", kind: docs.KindBlock, snippet: `feature "${1}" {
	default = ${2}
}`},
	{label: "terraform", kind: docs.KindBlock, snippet: `terraform {
	source = "${1}"
}`},
	{label: "remote_state", kind: docs.KindBlock, snippet: `remote_state {
	backend = "${1:s3}"
	config = {
		bucket = "${2}"
		key = "${3}"
		region = "${4}"
	}
}`},
	{label: "include", kind: docs.KindBlock, snippet: `include "${1:root}" {
	path = ${2:find_in_parent_folders("root.hcl")}
}`},
	{label: "dependencies", kind: docs.KindBlock, snippet: `dependencies {
	paths = ["${1}"]
}`},
	{label: "generate", kind: docs.KindBlock, snippet: `generate "provider" {
  path      = "${1:provider.tf}"
  if_exists = "${2:overwrite}"
  contents = <<EOF
provider "${3:aws}" {
  region = "${4:us-east-1}"
}
EOF
}`},
	{label: "engine", kind: docs.KindBlock, snippet: `engine {
  source  = "${1:github.com/gruntwork-io/terragrunt-engine-opentofu}"
  version = "${2:v0.0.16}"
}`},
	{label: "exclude", kind: docs.KindBlock, snippet: `exclude {
	if      = ${1:true}
	actions = ["${2:all}"]
}`},
	{label: "values", kind: docs.KindBlock, snippet: valuesSnippet},
	{label: "download_dir", kind: docs.KindAttribute, snippet: `download_dir = "${1}"`},
	{label: "prevent_destroy", kind: docs.KindAttribute, snippet: `prevent_destroy = ${1:true}`},
	{label: "iam_role", kind: docs.KindAttribute, snippet: `iam_role = "arn:aws:iam::${1}:role/${2}"`},
	{label: "iam_assume_role_duration", kind: docs.KindAttribute, snippet: `iam_assume_role_duration = ${1:3600}`},
	{label: "iam_assume_role_session_name", kind: docs.KindAttribute, snippet: `iam_assume_role_session_name = "${1}"`},
	{label: "iam_web_identity_token", kind: docs.KindAttribute, snippet: `iam_web_identity_token = ${1}`},
	{label: "terraform_binary", kind: docs.KindAttribute, snippet: `terraform_binary = "${1}"`},
	{
		label:   "terraform_version_constraint",
		kind:    docs.KindAttribute,
		snippet: `terraform_version_constraint = ">= ${1:0.11}"`,
	},
	{
		label:   "terragrunt_version_constraint",
		kind:    docs.KindAttribute,
		snippet: `terragrunt_version_constraint = ">= ${1:0.23}"`,
	},
}

// stackCandidates are the completions for terragrunt.stack.hcl files.
var stackCandidates = []candidate{
	{label: "unit", kind: docs.KindBlock, snippet: `unit "${1}" {
	source = "${2}"
	path   = "${3}"
}`},
	{label: "stack", kind: docs.KindBlock, snippet: `stack "${1}" {
	source = "${2}"
	path   = "${3}"
}`},
	{label: "locals", kind: docs.KindBlock, snippet: `locals {
	${1} = ${2}
}`},
	{label: "values", kind: docs.KindBlock, snippet: valuesSnippet},
}

const generateBlock = "generate"

// valuesSnippet inserts a values block that declares one value.
const valuesSnippet = `values {
	value "${1}" {
		type = ${2:string}
	}
}`

// commandsFields are the fields of the commands variable, which has the same value in each file type.
var commandsFields = []string{
	"commands.accept_input",
	"commands.accept_locking",
	"commands.accept_parallelism",
	"commands.accept_vars",
}

// variableFields are the variable fields that completion offers in each file type.
var variableFields = map[store.FileType][]string{
	store.FileTypeUnit:  slices.Concat(commandsFields, []string{"path.download", "path.unit"}),
	store.FileTypeStack: slices.Concat(commandsFields, []string{"path.stack"}),
	store.FileTypeShared: slices.Concat(
		commandsFields,
		[]string{"path.download", "path.include", "path.read", "path.stack", "path.unit"},
	),
}

// localsExcludedFields are the variable fields that Terragrunt rejects in locals.
var localsExcludedFields = []string{"path.download"}

// GetCompletions returns the blocks and attributes valid in the document that
// start with the word under the cursor, or the variable fields before the cursor, each with its description from d.
// After `values.`, it returns one `values.<name>` for each value that the values block of the document declares,
// documented with the declaration.
func GetCompletions(
	l logger.Logger,
	d *docs.Docs,
	s *store.Store,
	position protocol.Position,
) []protocol.CompletionItem {
	prefix, prefixRange := text.GetCursorWordPrefix(s.Document, position)
	if strings.HasPrefix(prefix, valuesblock.Root+".") {
		return valueCompletions(l, s, prefix, prefixRange)
	}

	if variable, ok := readsVariable(prefix); ok {
		return fieldCompletions(l, d, s, variable, prefix, prefixRange)
	}

	word := text.GetCursorWord(s.Document, position)

	var candidates []candidate

	switch s.FileType {
	case store.FileTypeUnit, store.FileTypeShared:
		candidates = unitCandidates
	case store.FileTypeStack:
		candidates = stackCandidates
	case store.FileTypeValues, store.FileTypeUnknown:
		return []protocol.CompletionItem{}
	}

	cfg, _ := s.FileType.DocsConfig()

	if block, offer, inBlock := blockContext(s, position); inBlock {
		if !offer || block == nil {
			return []protocol.CompletionItem{}
		}

		hclBlock := block.Node.(*hclsyntax.Block)
		cfg = schemaConfig(cfg, block)

		if hclBlock.Type == "autoinclude" {
			return catalogCompletions(d, cfg, hclBlock, s.Document, autoincludeCatalog(cfg), prefix, position)
		}

		return memberCompletions(
			d,
			cfg,
			block,
			s.Document,
			prefix,
			identifierRange(s.Document, position),
			position,
		)
	}

	completions := []protocol.CompletionItem{}

	for _, c := range candidates {
		if !strings.HasPrefix(c.label, word) {
			continue
		}

		completions = append(completions, completionItem(d, cfg, c, position))
	}

	return completions
}

func completionItem(d *docs.Docs, cfg docs.Config, c candidate, position protocol.Position) protocol.CompletionItem {
	kind := protocol.CompletionItemKindField
	if c.kind == docs.KindBlock {
		kind = protocol.CompletionItemKindClass
	}

	item := protocol.CompletionItem{
		Label:            c.label,
		Kind:             kind,
		InsertTextFormat: protocol.InsertTextFormatSnippet,
		TextEdit: &protocol.TextEdit{
			Range: protocol.Range{
				Start: protocol.Position{Line: position.Line, Character: 0},
				End:   protocol.Position{Line: position.Line, Character: position.Character},
			},
			NewText: c.snippet,
		},
	}

	if blurb, ok := d.Blurb(cfg, c.kind, c.label); ok {
		item.Documentation = &protocol.MarkupContent{Kind: protocol.MarkupKindMarkdown, Value: blurb}
	}

	return item
}

// readsVariable returns the variable whose field prefix reads.
func readsVariable(prefix string) (docs.Variable, bool) {
	name, _, ok := strings.Cut(prefix, ".")
	if !ok {
		return docs.Variable{}, false
	}

	return docs.LookupVariable(name)
}

// skippedTokens are the tokens that HCL skips between a dot and the name after it.
var skippedTokens = []hclsyntax.TokenType{hclsyntax.TokenNewline, hclsyntax.TokenComment}

// rootAt returns the identifier token of tokens that starts at offset and follows no dot.
func rootAt(tokens hclsyntax.Tokens, offset int) (hclsyntax.Token, bool) {
	i := slices.IndexFunc(tokens, func(token hclsyntax.Token) bool {
		return token.Type == hclsyntax.TokenIdent && token.Range.Start.Byte == offset
	})
	if i < 0 {
		return hclsyntax.Token{}, false
	}

	before := i - 1
	for before >= 0 && slices.Contains(skippedTokens, tokens[before].Type) {
		before--
	}

	if before >= 0 && tokens[before].Type == hclsyntax.TokenDot {
		return hclsyntax.Token{}, false
	}

	return tokens[i], true
}

// identifierRest returns the text from offset to the end of the identifier token of tokens that holds offset.
func identifierRest(tokens hclsyntax.Tokens, document string, offset int) string {
	for _, token := range tokens {
		if token.Type == hclsyntax.TokenIdent && token.Range.Start.Byte <= offset && offset < token.Range.End.Byte {
			return document[offset:token.Range.End.Byte]
		}
	}

	return ""
}

// inLocals reports whether pos is in a locals block of indexed.
func inLocals(indexed *ast.IndexedAST, pos protocol.Position) bool {
	if indexed == nil {
		return false
	}

	for n := indexed.FindNodeAt(pos); n != nil; n = n.Parent {
		if ast.IsLocalsBlock(n) {
			return true
		}
	}

	return false
}

// placeholder is an identifier character that completes a reference that ends at the cursor.
const placeholder = "_"

// reference is a reference to a variable that ends at the cursor.
type reference struct {
	// completed is the document with the reference completed by [placeholder].
	completed *ast.IndexedAST
	// rng is the range of the reference, from its root to the end of the identifier under the cursor.
	rng protocol.Range
	// root is the start of the root of the reference.
	root protocol.Position
}

// referenceAt returns the reference to the variable name that prefix, at prefixRange, starts in document. It returns
// false when prefix follows a dot, is in a string or a comment, or reads a for expression's variable.
func referenceAt(
	l logger.Logger,
	document, name, prefix string,
	prefixRange protocol.Range,
) (reference, bool) {
	offset := text.GetCursorOffset(document, prefixRange.End)

	tokens, diags := hclsyntax.LexConfig([]byte(document), "", hcl.InitialPos)
	if diags.HasErrors() {
		l.Debug("Lexing the document for completion", "error", diags.Error())
	}

	root, ok := rootAt(tokens, offset-len(prefix))
	if !ok {
		return reference{}, false
	}

	completed, err := ast.ParseHCLFile("", []byte(document[:offset]+placeholder+document[offset:]))
	if err != nil {
		l.Debug("Parsing the document for completion", "error", err)
	}

	rootPos := ast.FromHCLPos(document, root.Range.Start)
	if declaredByFor(completed, name, rootPos, offset) {
		return reference{}, false
	}

	rng := prefixRange
	rng.End.Character += uint32(len(utf16.Encode([]rune(identifierRest(tokens, document, offset)))))

	return reference{completed: completed, rng: rng, root: rootPos}, true
}

// declaredByFor reports whether a for expression of indexed declares name for the reference from pos to offset.
func declaredByFor(indexed *ast.IndexedAST, name string, pos protocol.Position, offset int) bool {
	for n := indexed.FindNodeAt(pos); n != nil; n = n.Parent {
		expr, ok := n.Node.(*hclsyntax.ForExpr)
		if ok && (expr.KeyVar == name || expr.ValVar == name) && !expr.CollExpr.Range().ContainsOffset(offset) {
			return true
		}
	}

	return false
}

// valueCompletions returns the `values.<name>` that start with prefix, one for each value that the values block of s
// declares. prefixRange is the range of prefix.
func valueCompletions(
	l logger.Logger,
	s *store.Store,
	prefix string,
	prefixRange protocol.Range,
) []protocol.CompletionItem {
	completions := []protocol.CompletionItem{}

	if s.FileType == store.FileTypeValues || s.FileType == store.FileTypeUnknown {
		return completions
	}

	ref, ok := referenceAt(l, s.Document, valuesblock.Root, prefix, prefixRange)
	if !ok {
		return completions
	}

	block, ok := valuesblock.Find(ref.completed.HCLFile)
	if !ok {
		return completions
	}

	for i := range block.Values {
		value := &block.Values[i]

		label := valuesblock.Root + "." + value.Name
		if !strings.HasPrefix(label, prefix) {
			continue
		}

		item := protocol.CompletionItem{
			Label:            label,
			Kind:             protocol.CompletionItemKindVariable,
			InsertTextFormat: protocol.InsertTextFormatPlainText,
			TextEdit:         &protocol.TextEdit{Range: ref.rng, NewText: label},
			Documentation:    &protocol.MarkupContent{Kind: protocol.MarkupKindMarkdown, Value: value.Markdown()},
		}

		if value.Type != "" {
			item.Detail = protocol.NewOptional(value.Type)
		}

		completions = append(completions, item)
	}

	return completions
}

// fieldCompletions returns the fields of variable valid in s that start with prefix, the text of prefixRange.
func fieldCompletions(
	l logger.Logger,
	d *docs.Docs,
	s *store.Store,
	variable docs.Variable,
	prefix string,
	prefixRange protocol.Range,
) []protocol.CompletionItem {
	completions := []protocol.CompletionItem{}

	ref, ok := referenceAt(l, s.Document, variable.Name, prefix, prefixRange)
	if !ok {
		return completions
	}

	cfg, _ := s.FileType.DocsConfig()
	locals := inLocals(s.AST, ref.root)

	for _, field := range variableFields[s.FileType] {
		if !strings.HasPrefix(field, prefix) || locals && slices.Contains(localsExcludedFields, field) {
			continue
		}

		item := protocol.CompletionItem{
			Label:            field,
			Kind:             protocol.CompletionItemKindVariable,
			InsertTextFormat: protocol.InsertTextFormatPlainText,
			TextEdit:         &protocol.TextEdit{Range: ref.rng, NewText: field},
		}

		if variable.Experiment != "" {
			item.Detail = protocol.NewOptional("Experimental")
		}

		if blurb, ok := d.Blurb(cfg, docs.KindVariable, field); ok {
			item.Documentation = &protocol.MarkupContent{Kind: protocol.MarkupKindMarkdown, Value: blurb}
		}

		completions = append(completions, item)
	}

	return completions
}

func blockContext(s *store.Store, position protocol.Position) (block *ast.IndexedNode, offer, inBlock bool) {
	node := nodeCovering(s.AST, s.Document, position)
	if node == nil {
		return nil, false, false
	}

	offset := ast.ByteOffset(s.Document, position)

	if inComment(s.Document, offset) {
		parent := ast.FindFirstParentMatch(node, ast.IsBlock)
		if parent == nil {
			return nil, false, false
		}

		return parent, false, true
	}

	for n := node; n != nil; n = n.Parent {
		if attr, ok := n.Node.(*hclsyntax.Attribute); ok && !onAttributeName(attr, offset) {
			parent := ast.FindFirstParentMatch(n.Parent, ast.IsBlock)
			if parent == nil {
				return nil, false, false
			}

			return parent, false, true
		}

		blockNode, ok := n.Node.(*hclsyntax.Block)
		if !ok {
			continue
		}

		if blockNode.TypeRange.ContainsOffset(offset) || offset == blockNode.TypeRange.End.Byte {
			parent := ast.FindFirstParentMatch(n.Parent, ast.IsBlock)
			if parent == nil {
				return nil, false, false
			}

			return parent, true, true
		}

		for _, label := range blockNode.LabelRanges {
			if label.ContainsOffset(offset) {
				return nil, false, true
			}
		}

		if offset < blockNode.OpenBraceRange.End.Byte {
			return nil, false, true
		}

		if blockClosed(s.Document, blockNode) && offset >= blockNode.CloseBraceRange.End.Byte {
			continue
		}

		return n, true, true
	}

	return nil, false, false
}

func schemaConfig(cfg docs.Config, block *ast.IndexedNode) docs.Config {
	for p := block.Parent; p != nil; p = p.Parent {
		node, ok := p.Node.(*hclsyntax.Block)
		if ok && node.Type == "unit" {
			return docs.ConfigUnit
		}
	}

	return cfg
}

func inComment(document string, offset int) bool {
	tokens, diags := hclsyntax.LexConfig([]byte(document), "", hcl.InitialPos)
	if diags.HasErrors() && len(tokens) == 0 {
		return false
	}

	for _, token := range tokens {
		if token.Type != hclsyntax.TokenComment {
			continue
		}

		if token.Range.Start.Byte <= offset && offset < token.Range.End.Byte {
			return true
		}

		if offset == token.Range.End.Byte && openLineComment(token.Bytes) {
			return true
		}
	}

	return false
}

func onAttributeName(attr *hclsyntax.Attribute, offset int) bool {
	return attr.NameRange.ContainsOffset(offset) || offset == attr.NameRange.End.Byte
}

func nodeCovering(indexed *ast.IndexedAST, document string, position protocol.Position) *ast.IndexedNode {
	if indexed == nil {
		return nil
	}

	offset := ast.ByteOffset(document, position)
	line := int(position.Line) + 1
	lastLine := strings.Count(document, "\n") + 1

	if line > lastLine {
		line = lastLine
	}

	var start *ast.IndexedNode

	for l := line; l >= 1 && start == nil; l-- {
		for _, node := range indexed.Index[l] {
			if node.Range().Start.Byte <= offset {
				start = node
			}
		}
	}

	for node := start; node != nil; node = node.Parent {
		if covers(node, document, offset) {
			return node
		}
	}

	return nil
}

func covers(node *ast.IndexedNode, document string, offset int) bool {
	rng := node.Range()
	if rng.Start.Byte <= offset && offset < rng.End.Byte {
		return true
	}

	if _, isBlock := node.Node.(*hclsyntax.Block); !isBlock {
		return offset == rng.End.Byte
	}

	if offset != rng.End.Byte || rng.End.Byte == 0 || rng.End.Byte > len(document) {
		return false
	}

	return document[rng.End.Byte-1] != '}'
}

func identifierRange(document string, position protocol.Position) protocol.Range {
	offset := ast.ByteOffset(document, position)
	tokens, diags := hclsyntax.LexConfig([]byte(document), "", hcl.InitialPos)

	if diags.HasErrors() && len(tokens) == 0 {
		return wordRange(document, position)
	}

	for _, token := range tokens {
		if token.Type != hclsyntax.TokenIdent {
			continue
		}

		if token.Range.Start.Byte <= offset && offset <= token.Range.End.Byte {
			return protocol.Range{
				Start: ast.FromHCLPos(document, token.Range.Start),
				End:   ast.FromHCLPos(document, token.Range.End),
			}
		}
	}

	return wordRange(document, position)
}

func wordRange(document string, position protocol.Position) protocol.Range {
	prefix, rng := text.GetCursorWordPrefix(document, position)
	rest := strings.TrimPrefix(text.GetCursorWord(document, position), prefix)
	rng.End.Character += uint32(len(utf16.Encode([]rune(rest))))

	return rng
}

func memberCompletions(
	d *docs.Docs,
	cfg docs.Config,
	block *ast.IndexedNode,
	document, prefix string,
	editRange protocol.Range,
	position protocol.Position,
) []protocol.CompletionItem {
	completions := []protocol.CompletionItem{}
	hclBlock := block.Node.(*hclsyntax.Block)
	offset := ast.ByteOffset(document, position)
	current, existing := currentAttribute(hclBlock, document, offset)
	editingType := blockTypeAt(hclBlock, offset)
	declared := map[string]struct{}{}

	if hclBlock.Body != nil {
		for name := range hclBlock.Body.Attributes {
			declared[name] = struct{}{}
		}
	}

	for _, item := range d.BlockMembers(cfg, hclBlock.Type) {
		_, label, ok := strings.Cut(item.Name, ".")
		if !ok || !strings.HasPrefix(label, prefix) {
			continue
		}

		if _, ok := declared[label]; ok && label != current {
			continue
		}

		if other, ok := exclusiveAttr[label]; ok {
			if _, has := declared[other]; has {
				continue
			}
		}

		if existing && item.Kind != docs.KindAttribute {
			continue
		}

		if editingType != "" && item.Kind != docs.KindBlock {
			continue
		}

		closed := blockClosed(document, hclBlock)
		sameLine := closed && hclBlock.TypeRange.Start.Line == hclBlock.CloseBraceRange.Start.Line

		if sameLine && len(declared) > 0 && !existing && editingType == "" && item.Kind == docs.KindAttribute {
			continue
		}

		if item.Kind == docs.KindBlock && sameLine {
			continue
		}

		openLine := uint32(hclBlock.OpenBraceRange.Start.Line - 1)

		if item.Kind == docs.KindBlock && position.Line == openLine {
			continue
		}

		if item.Kind == docs.KindBlock && closed && position.Line == uint32(hclBlock.CloseBraceRange.Start.Line-1) {
			continue
		}

		if item.Kind == docs.KindBlock && editingType != "" {
			hasLabel := labeledBlock(childBlock(hclBlock, editingType))
			if hasLabel != blockNeedsLabel(label) {
				continue
			}
		}

		if item.Kind == docs.KindBlock && singletonBlock(label) && label != editingType && hasBlock(hclBlock, label) {
			continue
		}

		kind := protocol.CompletionItemKindField
		snippet := label + " = ${1}"
		format := protocol.InsertTextFormatSnippet

		if item.Kind == docs.KindBlock {
			kind = protocol.CompletionItemKindClass
			snippet = label + " {\n\t${1}\n}"

			if blockNeedsLabel(label) {
				snippet = label + " \"${1}\" {\n\t${2}\n}"
			}
		}

		if existing || editingType != "" {
			format = protocol.InsertTextFormatPlainText
			snippet = label
		}

		needsBreak := !existing && editingType == "" && item.Kind == docs.KindAttribute

		if needsBreak && attributeNeedsBreak(hclBlock, document, position) {
			snippet = "\n\t" + snippet

			if onCloseLine(hclBlock, position) {
				snippet += "\n"
			}
		}

		if !existing && editingType == "" && afterNestedClose(document, offset) && !strings.HasPrefix(snippet, "\n") {
			snippet = "\n" + snippet
		}

		completion := protocol.CompletionItem{
			Label:            label,
			Kind:             kind,
			InsertTextFormat: format,
			TextEdit:         &protocol.TextEdit{Range: editRange, NewText: snippet},
		}

		completion.Documentation = &protocol.MarkupContent{
			Kind:  protocol.MarkupKindMarkdown,
			Value: d.ItemBlurb(item),
		}

		completions = append(completions, completion)
	}

	return completions
}

var exclusiveAttr = map[string]string{
	"count":    "for_each",
	"for_each": "count",
}

func blockTypeAt(block *hclsyntax.Block, offset int) string {
	if block.Body == nil {
		return ""
	}

	for _, child := range block.Body.Blocks {
		if child.TypeRange.ContainsOffset(offset) || offset == child.TypeRange.End.Byte {
			return child.Type
		}
	}

	return ""
}

func hasBlock(block *hclsyntax.Block, name string) bool {
	if block.Body == nil {
		return false
	}

	for _, child := range block.Body.Blocks {
		if child.Type == name {
			return true
		}
	}

	return false
}

func singletonBlock(name string) bool {
	return name == "expansion" || name == "mock_strategy" || name == "autoinclude"
}

func onceBlock(name string) bool {
	switch name {
	case "catalog", "dependencies", "engine", "errors", "exclude", "outputs", "remote_state", "terraform":
		return true
	default:
		return singletonBlock(name)
	}
}

func blockClosed(document string, block *hclsyntax.Block) bool {
	start := block.CloseBraceRange.Start.Byte
	end := block.CloseBraceRange.End.Byte

	if start < 0 || end <= start || end > len(document) {
		return false
	}

	return document[start:end] == "}"
}

func braceLine(block *hclsyntax.Block, document string, position protocol.Position) bool {
	if position.Line == uint32(block.OpenBraceRange.Start.Line-1) {
		return true
	}

	if !blockClosed(document, block) {
		return false
	}

	return position.Line == uint32(block.CloseBraceRange.Start.Line-1)
}

func attributeNeedsBreak(block *hclsyntax.Block, document string, position protocol.Position) bool {
	if !blockClosed(document, block) {
		return false
	}

	if block.OpenBraceRange.Start.Line == block.CloseBraceRange.Start.Line {
		return false
	}

	return braceLine(block, document, position)
}

func openLineComment(raw []byte) bool {
	if bytes.Contains(raw, []byte("\n")) {
		return false
	}

	return bytes.HasPrefix(raw, []byte("//")) || bytes.HasPrefix(raw, []byte("#"))
}

func childBlock(block *hclsyntax.Block, name string) *hclsyntax.Block {
	if block.Body == nil {
		return nil
	}

	for _, child := range block.Body.Blocks {
		if child.Type == name {
			return child
		}
	}

	return nil
}

func labeledBlock(block *hclsyntax.Block) bool {
	return block != nil && len(block.LabelRanges) > 0
}

func catalogCompletions(
	d *docs.Docs,
	cfg docs.Config,
	block *hclsyntax.Block,
	document string,
	list []candidate,
	prefix string,
	position protocol.Position,
) []protocol.CompletionItem {
	completions := []protocol.CompletionItem{}
	edit := identifierRange(document, position)
	offset := ast.ByteOffset(document, position)
	current, existing := currentAttribute(block, document, offset)
	editingType := blockTypeAt(block, offset)
	declared := map[string]struct{}{}
	blocks := map[string]struct{}{}

	if block.Body != nil {
		for name := range block.Body.Attributes {
			declared[name] = struct{}{}
		}

		for _, child := range block.Body.Blocks {
			blocks[child.Type] = struct{}{}
		}
	}

	for _, candidate := range list {
		if !strings.HasPrefix(candidate.label, prefix) {
			continue
		}

		if _, ok := declared[candidate.label]; ok && candidate.label != current {
			continue
		}

		closed := blockClosed(document, block)
		sameLine := closed && block.OpenBraceRange.Start.Line == block.CloseBraceRange.Start.Line

		if sameLine && len(declared) > 0 && !existing && editingType == "" && candidate.kind == docs.KindAttribute {
			continue
		}

		if existing && candidate.kind != docs.KindAttribute && !blockAttributeForm(candidate.label) {
			continue
		}

		if editingType != "" && candidate.kind != docs.KindBlock {
			continue
		}

		if editingType != "" && labeledBlock(childBlock(block, editingType)) != blockNeedsLabel(candidate.label) {
			continue
		}

		if candidate.kind == docs.KindBlock && onceBlock(candidate.label) && candidate.label != editingType {
			if _, ok := blocks[candidate.label]; ok {
				continue
			}
		}

		item := completionItem(d, cfg, candidate, position)
		textEdit := item.TextEdit.(*protocol.TextEdit)
		textEdit.Range = edit

		if existing || editingType != "" {
			item.InsertTextFormat = protocol.InsertTextFormatPlainText
			textEdit.NewText = candidate.label

			completions = append(completions, item)

			continue
		}

		text := candidate.snippet

		if candidate.label == generateBlock {
			text = strings.Replace(text, `"provider"`, `"${5:`+freeGenerateLabel(block)+`}"`, 1)
		}

		onBrace := candidate.kind == docs.KindBlock && braceLine(block, document, position)

		if onBrace {
			text = "\n\t" + text + "\n"
		}

		if !onBrace && afterNestedClose(document, offset) {
			text = "\n" + text
		}

		if candidate.kind == docs.KindAttribute && attributeNeedsBreak(block, document, position) {
			text = "\n\t" + text

			if onCloseLine(block, position) {
				text += "\n"
			}
		}

		textEdit.NewText = text

		completions = append(completions, item)
	}

	return completions
}

func autoincludeCatalog(cfg docs.Config) []candidate {
	if cfg == docs.ConfigStack {
		return []candidate{
			{label: "unit", kind: docs.KindBlock, snippet: stackCandidates[0].snippet},
			{label: "stack", kind: docs.KindBlock, snippet: stackCandidates[1].snippet},
		}
	}

	var out []candidate

	seen := map[string]struct{}{}

	for _, candidate := range unitCandidates {
		if candidate.label == "locals" || candidate.label == "values" {
			continue
		}

		out = append(out, candidate)
		seen[candidate.label] = struct{}{}
	}

	for _, label := range []string{"catalog", "errors", "outputs", "variables"} {
		if _, ok := seen[label]; ok {
			continue
		}

		out = append(out, candidate{
			label:   label,
			kind:    docs.KindBlock,
			snippet: label + " {\n\t${1}\n}",
		})
	}

	return out
}

func currentAttribute(block *hclsyntax.Block, document string, offset int) (string, bool) {
	if block.Body == nil {
		return "", false
	}

	for name, attr := range block.Body.Attributes {
		if !onAttributeName(attr, offset) {
			continue
		}

		start := attr.NameRange.End.Byte
		end := attr.Range().End.Byte

		if start > end || end > len(document) {
			return name, false
		}

		return name, strings.Contains(document[start:end], "=")
	}

	return "", false
}

func blockNeedsLabel(name string) bool {
	switch name {
	case "after_hook", "before_hook", "dependency", "error_hook", "extra_arguments", "feature":
		return true
	case generateBlock, "ignore", "include", "output", "retry", "stack", "unit", "value":
		return true
	default:
		return false
	}
}

func blockAttributeForm(name string) bool {
	return name == "remote_state" || name == generateBlock
}

func onCloseLine(block *hclsyntax.Block, position protocol.Position) bool {
	if block.CloseBraceRange.Start.Line <= 0 {
		return false
	}

	return position.Line == uint32(block.CloseBraceRange.Start.Line-1)
}

func afterNestedClose(document string, offset int) bool {
	if offset <= 0 || offset > len(document) {
		return false
	}

	i := offset - 1

	for i >= 0 && (document[i] == ' ' || document[i] == '\t') {
		i--
	}

	return i >= 0 && document[i] == '}'
}

func freeGenerateLabel(block *hclsyntax.Block) string {
	used := map[string]struct{}{}

	if block.Body != nil {
		for _, child := range block.Body.Blocks {
			if child.Type != generateBlock || len(child.Labels) == 0 {
				continue
			}

			used[child.Labels[0]] = struct{}{}
		}
	}

	for _, label := range []string{"providers", "provider", "backend"} {
		if _, ok := used[label]; !ok {
			return label
		}
	}

	for n := 2; n <= 100; n++ {
		label := "providers" + strconv.Itoa(n)
		if _, ok := used[label]; !ok {
			return label
		}
	}

	return "providers101"
}
