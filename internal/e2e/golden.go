package e2e

import (
	"cmp"
	"fmt"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"go.lsp.dev/uri"
)

// RootPlaceholder replaces the plan's root in golden text, so a golden does not
// depend on where a run copied the fixtures.
const RootPlaceholder = "<fixtures>"

// UUIDPlaceholder replaces UUIDs in golden text. Fixtures call uuid(), which
// gives a new one on every parse.
const UUIDPlaceholder = "<uuid>"

// Golden is what the server told the user about a file, without the parts of a
// [Record] that depend on the editor or the machine. Positions in a golden
// count from one, as editors display them, with columns in UTF-16 code units.
type Golden struct {
	// Diagnostics are written as "range severity [source] message".
	Diagnostics []string `json:"diagnostics,omitempty"`
	// Probes lists only the probes that got a response.
	Probes []GoldenProbe `json:"probes,omitempty"`
	// Formats reports whether formatting changes the file.
	Formats bool `json:"formats"`
}

// GoldenProbe is the responses at one probe position.
type GoldenProbe struct {
	// Rename is set when the position can be renamed.
	Rename *GoldenRename `json:"rename,omitempty"`
	// At is the probe position, written as "line:column".
	At string `json:"at"`
	// Hover is the hover text, with the plan's root and UUIDs replaced by
	// placeholders.
	Hover string `json:"hover,omitempty"`
	// Definition lists the definitions, each written as "path:range" with the
	// path relative to the plan's root.
	Definition []string `json:"definition,omitempty"`
	// References lists the references, the declaration included, written as
	// Definition is.
	References []string `json:"references,omitempty"`
	// Completion lists the labels of the completion items, sorted.
	Completion []string `json:"completion,omitempty"`
}

// GoldenRename is the range that textDocument/prepareRename accepted and the
// edits that renaming it to [RenameTo] makes.
type GoldenRename struct {
	// Range is the accepted range.
	Range string `json:"range"`
	// Edits are written as "path:range newText", with the path relative to the
	// plan's root.
	Edits []string `json:"edits,omitempty"`
}

// NewGolden returns the golden for rec, whose file has the content src and
// whose plan has the root directory root.
func NewGolden(root string, rec *Record, src string) Golden {
	n := normalizer{root: root}

	g := Golden{
		Formats: rec.Formatted != nil && *rec.Formatted != src,
	}

	// The server publishes diagnostics in no fixed order, and editors list them by
	// position. Sorting after normalizing keeps UUIDs from changing the order.
	diags := make([]Diagnostic, 0, len(rec.Diagnostics))
	for _, d := range rec.Diagnostics {
		d.Message = n.text(d.Message)
		diags = append(diags, d)
	}

	slices.SortFunc(diags, func(a, b Diagnostic) int {
		return cmp.Or(
			compareRanges(a.Range, b.Range),
			cmp.Compare(a.Message, b.Message),
			cmp.Compare(a.Severity, b.Severity),
			cmp.Compare(a.Source, b.Source),
		)
	})

	for _, d := range diags {
		g.Diagnostics = append(g.Diagnostics, fmt.Sprintf("%s %s [%s] %s",
			formatRange(d.Range), severityName(d.Severity), d.Source, d.Message))
	}

	for i := range rec.Probes {
		p := &rec.Probes[i]
		gp := GoldenProbe{
			At:         formatPosition(p.Position),
			Definition: n.locations(p.Definition),
			References: n.locations(p.References),
			// Editors order completion items by how well they match what was typed.
			Completion: sorted(p.Completion),
		}

		if p.Hover != nil {
			gp.Hover = n.text(*p.Hover)
		}

		if p.PrepareRename != nil {
			gp.Rename = &GoldenRename{Range: formatRange(*p.PrepareRename), Edits: n.edits(p.Rename)}
		}

		if gp.Rename == nil && gp.Hover == "" && len(gp.Definition) == 0 &&
			len(gp.References) == 0 && len(gp.Completion) == 0 {
			continue
		}

		g.Probes = append(g.Probes, gp)
	}

	return g
}

var uuidPattern = regexp.MustCompile(`\b[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}\b`)

// normalizer rewrites what the server reports so it does not depend on the
// plan's root or on the UUIDs that uuid() generates.
type normalizer struct {
	root string
}

// text replaces every mention of the root in s with [RootPlaceholder], and
// every UUID with [UUIDPlaceholder].
func (n normalizer) text(s string) string {
	return uuidPattern.ReplaceAllString(strings.ReplaceAll(s, n.root, RootPlaceholder), UUIDPlaceholder)
}

// path returns the slash-separated path of the file at u relative to the root.
// A URI that is not a file URI comes back unchanged.
func (n normalizer) path(u string) string {
	if !strings.HasPrefix(u, "file://") {
		return u
	}

	rel, err := filepath.Rel(n.root, uri.URI(u).FsPath())
	if err != nil {
		return u
	}

	return filepath.ToSlash(rel)
}

// locations writes each location as "path:range", in the order the server gave.
func (n normalizer) locations(locs []Location) []string {
	out := make([]string, 0, len(locs))
	for _, l := range locs {
		out = append(out, n.path(l.URI)+":"+formatRange(l.Range))
	}

	if len(out) == 0 {
		return nil
	}

	return out
}

// edits writes each edit as "path:range newText", sorted by path and then by
// range. The server keys a rename's edits by file, and the editors list those
// files in no fixed order.
func (n normalizer) edits(edits []Edit) []string {
	type edit struct {
		path string
		Edit
	}

	sortable := make([]edit, 0, len(edits))
	for _, e := range edits {
		sortable = append(sortable, edit{path: n.path(e.URI), Edit: e})
	}

	slices.SortFunc(sortable, func(a, b edit) int {
		return cmp.Or(cmp.Compare(a.path, b.path), compareRanges(a.Range, b.Range), cmp.Compare(a.NewText, b.NewText))
	})

	out := make([]string, 0, len(sortable))
	for _, e := range sortable {
		out = append(out, e.path+":"+formatRange(e.Range)+" "+e.NewText)
	}

	if len(out) == 0 {
		return nil
	}

	return out
}

// sorted returns a sorted copy of s, or nil when s is empty.
func sorted(s []string) []string {
	if len(s) == 0 {
		return nil
	}

	s = slices.Clone(s)
	slices.Sort(s)

	return s
}

// compareRanges orders ranges by start and then by end.
func compareRanges(a, b Range) int {
	return cmp.Or(
		cmp.Compare(a.Start.Line, b.Start.Line),
		cmp.Compare(a.Start.Character, b.Start.Character),
		cmp.Compare(a.End.Line, b.End.Line),
		cmp.Compare(a.End.Character, b.End.Character),
	)
}

// formatPosition writes p as "line:column", counting both from one.
func formatPosition(p Position) string {
	return fmt.Sprintf("%d:%d", p.Line+1, p.Character+1)
}

// formatRange writes r as "start-end", each as [formatPosition] writes it.
func formatRange(r Range) string {
	return formatPosition(r.Start) + "-" + formatPosition(r.End)
}

// severityNames are the LSP diagnostic severities, from 1 for an error to 4 for a hint.
var severityNames = []string{"", "error", "warning", "information", "hint"}

// severityName returns the name of an LSP diagnostic severity, or the number
// itself for one that LSP does not define.
func severityName(severity int) string {
	if severity < 1 || severity >= len(severityNames) {
		return fmt.Sprintf("severity(%d)", severity)
	}

	return severityNames[severity]
}
