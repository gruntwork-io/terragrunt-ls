package e2e

import (
	"fmt"
	"slices"
	"strings"
	"unicode/utf16"

	"github.com/hashicorp/hcl/v2/hclwrite"
	"go.lsp.dev/uri"
)

// Check returns an error for each way that rec, the record of file, breaks a
// rule every file follows, whatever its golden says. Each error wraps a
// sentinel such as [ErrRequest].
func Check(
	file *FilePlan,
	rec *Record,
	fileURI, content string,
	readURI func(uri string) (string, error),
) []error {
	c := checker{fileURI: fileURI, content: content, readURI: readURI}

	for _, e := range rec.Errors {
		c.fail(ErrRequest, "%s", e)
	}

	if !rec.Published {
		c.errs = append(c.errs, ErrNotPublished)
	}

	if file.LexError != "" && !slices.ContainsFunc(rec.Diagnostics, func(d Diagnostic) bool {
		return d.Severity == SeverityError
	}) {
		c.fail(ErrLexUnreported, "%s", file.LexError)
	}

	for _, d := range rec.Diagnostics {
		c.inBounds("diagnostic", Location{URI: fileURI, Range: d.Range})
	}

	for i := range rec.Probes {
		c.probe(&rec.Probes[i])
	}

	if rec.Formatted != nil {
		if want := string(hclwrite.Format([]byte(content))); *rec.Formatted != want {
			c.fail(ErrFormat, "%s", firstDifference(*rec.Formatted, want))
		}
	}

	return c.errs
}

// firstDifference describes the first line where got and want differ.
func firstDifference(got, want string) string {
	gotLines := strings.SplitAfter(got, "\n")
	wantLines := strings.SplitAfter(want, "\n")

	for i := range max(len(gotLines), len(wantLines)) {
		var g, w string
		if i < len(gotLines) {
			g = gotLines[i]
		}

		if i < len(wantLines) {
			w = wantLines[i]
		}

		if g != w {
			return fmt.Sprintf("line %d is %q, want %q", i+1, g, w)
		}
	}

	return "same lines"
}

// checker collects the errors that [Check] returns for one record.
type checker struct {
	readURI func(uri string) (string, error)
	fileURI string
	content string
	errs    []error
}

// fail records an error that wraps sentinel, followed by format and args as
// [fmt.Sprintf] writes them.
func (c *checker) fail(sentinel error, format string, args ...any) {
	c.errs = append(c.errs, fmt.Errorf("%w: "+format, append([]any{sentinel}, args...)...))
}

// probe checks the responses at one probe: hovers have text, no definition is
// the empty range at the cursor, locations fit the files they point into, and
// renames replace the accepted name and only it.
func (c *checker) probe(p *ProbeResult) {
	at := formatPosition(p.Position)
	filePath := uri.URI(c.fileURI).FsPath()

	if p.Hover != nil && strings.TrimSpace(*p.Hover) == "" {
		c.fail(ErrEmptyHover, "at %s", at)
	}

	for _, l := range p.Definition {
		if l.Range == (Range{Start: p.Position, End: p.Position}) && uri.URI(l.URI).FsPath() == filePath {
			c.fail(ErrDefinitionAtCursor, "at %s", at)
		}

		c.inBounds("definition at "+at, l)
	}

	for _, l := range p.References {
		c.inBounds("reference at "+at, l)
	}

	if p.PrepareRename == nil {
		return
	}

	name, ok := textAt(c.content, *p.PrepareRename)
	if !ok {
		c.fail(ErrOutOfRange, "prepareRename at %s: %s", at, formatRange(*p.PrepareRename))

		return
	}

	for _, e := range p.Rename {
		doc, ok := c.read(e.URI)
		if !ok {
			continue
		}

		old, ok := textAt(doc, e.Range)

		switch {
		case !ok:
			c.fail(ErrOutOfRange, "rename at %s: %s", at, formatRange(e.Range))
		case old != name || e.NewText != RenameTo:
			c.fail(ErrRename, "at %s: %q to %q, want %q to %q", at, old, e.NewText, name, RenameTo)
		}
	}

	// A rename that failed has no edits, and its error is already in the record.
	if len(p.Rename) > 0 && !slices.ContainsFunc(p.Rename, func(e Edit) bool {
		return e.Range == *p.PrepareRename && uri.URI(e.URI).FsPath() == filePath
	}) {
		c.fail(ErrRename, "at %s: no edit renames %s", at, formatRange(*p.PrepareRename))
	}
}

// inBounds records an error when l does not fit the file it points into.
func (c *checker) inBounds(what string, l Location) {
	doc, ok := c.read(l.URI)
	if !ok {
		return
	}

	if _, ok := textAt(doc, l.Range); !ok {
		c.fail(ErrOutOfRange, "%s: %s:%s", what, l.URI, formatRange(l.Range))
	}
}

// read returns the content of the file at u, recording an error when it cannot be read.
func (c *checker) read(u string) (string, bool) {
	if u == c.fileURI {
		return c.content, true
	}

	doc, err := c.readURI(u)
	if err != nil {
		c.fail(ErrNotFile, "%s: %v", u, err)

		return "", false
	}

	return doc, true
}

// textAt returns the text of doc in r, or false when r does not fit doc.
func textAt(doc string, r Range) (string, bool) {
	start, ok := offset(doc, r.Start)
	if !ok {
		return "", false
	}

	end, ok := offset(doc, r.End)
	if !ok || end < start {
		return "", false
	}

	return doc[start:end], true
}

// offset returns the byte offset in doc of p, or false when p is not in doc.
// A character offset may point at the end of its line but not into a line
// break or into the middle of a UTF-16 surrogate pair.
func offset(doc string, p Position) (int, bool) {
	start := 0

	for range p.Line {
		i := strings.IndexByte(doc[start:], '\n')
		if i < 0 {
			return 0, false
		}

		start += i + 1
	}

	line := doc[start:]
	if i := strings.IndexByte(line, '\n'); i >= 0 {
		line = line[:i]
	}

	line = strings.TrimSuffix(line, "\r")

	var units uint32

	for i, r := range line {
		if units == p.Character {
			return start + i, true
		}

		units += uint32(utf16.RuneLen(r))
		if units > p.Character {
			return 0, false
		}
	}

	if units == p.Character {
		return start + len(line), true
	}

	return 0, false
}
