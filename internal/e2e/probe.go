// Package e2e builds the inputs for end-to-end runs of terragrunt-ls in real
// editors and turns what the editors report into goldens and invariant checks.
//
// A run gives an editor driver a [Plan]: every file to open and the positions to
// query in each. The driver writes one [Record] per file, which [NewGolden]
// normalizes for comparison with a committed golden and [Check] tests against
// rules every response must follow.
package e2e

import (
	"bytes"
	"cmp"
	"slices"
	"unicode/utf8"

	"terragrunt-ls/internal/ast"

	"github.com/hashicorp/hcl/v2"
	"github.com/hashicorp/hcl/v2/hclsyntax"
	"go.lsp.dev/protocol"
)

// Op is a request that a driver sends at a probe position.
type Op string

const (
	// OpHover requests textDocument/hover.
	OpHover Op = "hover"
	// OpDefinition requests textDocument/definition.
	OpDefinition Op = "definition"
	// OpReferences requests textDocument/references, including the declaration.
	OpReferences Op = "references"
	// OpRename requests textDocument/prepareRename, then textDocument/rename to
	// [RenameTo] when the position can be renamed.
	OpRename Op = "rename"
	// OpCompletion requests textDocument/completion.
	OpCompletion Op = "completion"
)

// RenameTo is the new name that drivers pass to textDocument/rename.
const RenameTo = "renamed"

// symbolOps are the requests sent at the start of every identifier and string.
var symbolOps = []Op{OpHover, OpDefinition, OpReferences, OpRename}

// Plan is the files that a driver opens, in order, and the probes to run in each.
type Plan struct {
	Root  string     `json:"root"`
	Files []FilePlan `json:"files"`
}

// FilePlan is one file to open and the probes to run in it.
type FilePlan struct {
	// Path is the file's slash-separated path relative to the plan's root.
	Path string `json:"path"`
	// LexError is why HCL cannot lex the file, or empty. Drivers ignore it.
	LexError string `json:"lexError,omitempty"`
	// Probes are the positions to query, from [Probes].
	Probes []Probe `json:"probes"`
}

// Probe is a position in a file and the requests to send there.
type Probe struct {
	TriggerCharacter string `json:"triggerCharacter,omitempty"`
	Ops              []Op   `json:"ops"`
	Position
}

// Probes returns the positions in src to query, in document order:
//
//   - The start of every identifier and every quoted string, where a user
//     hovers, goes to a definition, finds references or renames.
//   - Just after every ".", where typing the dot triggers completion.
//   - One character into every identifier that starts a line, where a user
//     has begun typing an attribute or block name and invokes completion.
//
// Probes reads tokens, so a file that does not parse still gets probes, and
// their number is bounded by the length of src.
//
// Returns the lexer's diagnostics as an error, along with the probes, when src
// has characters that HCL does not allow.
func Probes(filename string, src []byte) ([]Probe, error) {
	tokens, diags := hclsyntax.LexConfig(src, filename, hcl.InitialPos)
	doc := string(src)

	byPos := map[protocol.Position]*Probe{}
	add := func(pos protocol.Position, trigger string, ops ...Op) {
		p, ok := byPos[pos]
		if !ok {
			p = &Probe{Line: pos.Line, Character: pos.Character}
			byPos[pos] = p
		}

		for _, op := range ops {
			if !slices.Contains(p.Ops, op) {
				p.Ops = append(p.Ops, op)
			}
		}

		if trigger != "" {
			p.TriggerCharacter = trigger
		}
	}

	lineStart := true

	for i := range tokens {
		tok := &tokens[i]
		startsLine := lineStart
		lineStart = endsLine(tok)

		if tok.Type == hclsyntax.TokenDot {
			add(ast.FromHCLPos(doc, tok.Range.End), ".", OpCompletion)

			continue
		}

		if tok.Type != hclsyntax.TokenIdent && tok.Type != hclsyntax.TokenQuotedLit {
			continue
		}

		add(ast.FromHCLPos(doc, tok.Range.Start), "", symbolOps...)

		if tok.Type == hclsyntax.TokenIdent && startsLine {
			add(ast.FromHCLPos(doc, afterFirstRune(tok)), "", OpCompletion)
		}
	}

	probes := make([]Probe, 0, len(byPos))
	for _, p := range byPos {
		probes = append(probes, *p)
	}

	slices.SortFunc(probes, func(a, b Probe) int {
		return cmp.Or(cmp.Compare(a.Line, b.Line), cmp.Compare(a.Character, b.Character))
	})

	if diags.HasErrors() {
		return probes, diags
	}

	return probes, nil
}

// endsLine reports whether tok is the last token on its line. The lexer folds
// the newline after a line comment into the comment token.
func endsLine(tok *hclsyntax.Token) bool {
	return tok.Type == hclsyntax.TokenNewline ||
		tok.Type == hclsyntax.TokenComment && bytes.HasSuffix(tok.Bytes, []byte("\n"))
}

// afterFirstRune returns the position after the first character of tok.
func afterFirstRune(tok *hclsyntax.Token) hcl.Pos {
	_, size := utf8.DecodeRune(tok.Bytes)

	return hcl.Pos{
		Line:   tok.Range.Start.Line,
		Column: tok.Range.Start.Column + 1,
		Byte:   tok.Range.Start.Byte + size,
	}
}
