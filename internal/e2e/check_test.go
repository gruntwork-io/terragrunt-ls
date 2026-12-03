package e2e_test

import (
	"errors"
	"io/fs"
	"testing"

	"terragrunt-ls/internal/e2e"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	selfURI = "file:///fixtures/unit/terragrunt.hcl"
	rootURI = "file:///fixtures/root.hcl"
	dirURI  = "file:///fixtures/vpc"
	// src is formatted as hclwrite formats it.
	src = "locals {\n  name = \"x\"\n}\n\ninputs = { a = local.name }\n"
)

func TestCheckPasses(t *testing.T) {
	t.Parallel()

	assert.Empty(t, e2e.Check(&e2e.FilePlan{}, new(goodRecord()), selfURI, src, readFixture))
}

func TestCheckFails(t *testing.T) {
	t.Parallel()

	tests := []struct {
		breakIt func(*e2e.Record)
		want    error
		name    string
	}{
		{
			name:    "failed request",
			breakIt: func(r *e2e.Record) { r.Errors = []string{"textDocument/hover at 0:0: timeout"} },
			want:    e2e.ErrRequest,
		},
		{
			name:    "no diagnostics published",
			breakIt: func(r *e2e.Record) { r.Published = false },
			want:    e2e.ErrNotPublished,
		},
		{
			name: "diagnostic past the end of its line",
			breakIt: func(r *e2e.Record) {
				r.Diagnostics = []e2e.Diagnostic{{Range: span(0, 0, 0, 9), Severity: 1}}
			},
			want: e2e.ErrOutOfRange,
		},
		{
			name: "definition past the end of the target",
			breakIt: func(r *e2e.Record) {
				r.Probes[0].Definition = []e2e.Location{{URI: rootURI, Range: span(5, 0, 5, 0)}}
			},
			want: e2e.ErrOutOfRange,
		},
		{
			name: "definition at the cursor",
			breakIt: func(r *e2e.Record) {
				r.Probes[0].Definition = []e2e.Location{{URI: selfURI, Range: span(4, 21, 4, 21)}}
			},
			want: e2e.ErrDefinitionAtCursor,
		},
		{
			name: "definition of a directory",
			breakIt: func(r *e2e.Record) {
				r.Probes[0].Definition = []e2e.Location{{URI: dirURI, Range: span(0, 0, 0, 0)}}
			},
			want: e2e.ErrNotFile,
		},
		{
			name:    "empty hover",
			breakIt: func(r *e2e.Record) { r.Probes[0].Hover = new(" \n") },
			want:    e2e.ErrEmptyHover,
		},
		{
			name:    "rename edit that misses the name",
			breakIt: func(r *e2e.Record) { r.Probes[0].Rename[0].Range = span(4, 15, 4, 19) },
			want:    e2e.ErrRename,
		},
		{
			name:    "rename to another name",
			breakIt: func(r *e2e.Record) { r.Probes[0].Rename[0].NewText = "other" },
			want:    e2e.ErrRename,
		},
		{
			name:    "rename that leaves the accepted name",
			breakIt: func(r *e2e.Record) { r.Probes[0].Rename = r.Probes[0].Rename[:1] },
			want:    e2e.ErrRename,
		},
		{
			name:    "prepareRename past the end of its line",
			breakIt: func(r *e2e.Record) { r.Probes[0].PrepareRename = new(span(4, 21, 4, 40)) },
			want:    e2e.ErrOutOfRange,
		},
		{
			name:    "formatting that hclwrite would not make",
			breakIt: func(r *e2e.Record) { r.Formatted = new("locals {\nname = \"x\"\n}\n") },
			want:    e2e.ErrFormat,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			rec := goodRecord()
			tt.breakIt(&rec)

			errs := e2e.Check(&e2e.FilePlan{}, &rec, selfURI, src, readFixture)
			require.Len(t, errs, 1)
			require.ErrorIs(t, errs[0], tt.want)
		})
	}
}

func TestCheckLexError(t *testing.T) {
	t.Parallel()

	file := &e2e.FilePlan{LexError: "Invalid character"}

	// goodRecord's only diagnostic is a warning.
	rec := goodRecord()
	errs := e2e.Check(file, &rec, selfURI, src, readFixture)
	require.Len(t, errs, 1)
	require.ErrorIs(t, errs[0], e2e.ErrLexUnreported)

	rec.Diagnostics[0].Severity = 1
	assert.Empty(t, e2e.Check(file, &rec, selfURI, src, readFixture))
}

func TestCheckCountsUTF16(t *testing.T) {
	t.Parallel()

	doc := "x = \"😀\"\n"
	rec := e2e.Record{
		Published: true,
		// The emoji is two UTF-16 code units, so the closing quote is at 7 and the line ends at 8.
		Diagnostics: []e2e.Diagnostic{{Range: span(0, 7, 0, 8)}},
	}
	assert.Empty(t, e2e.Check(&e2e.FilePlan{}, &rec, selfURI, doc, readFixture))

	// 6 falls between the two code units of the emoji.
	rec.Diagnostics = []e2e.Diagnostic{{Range: span(0, 6, 0, 8)}}
	errs := e2e.Check(&e2e.FilePlan{}, &rec, selfURI, doc, readFixture)
	require.Len(t, errs, 1)
	require.ErrorIs(t, errs[0], e2e.ErrOutOfRange)
}

func TestCheckCRLF(t *testing.T) {
	t.Parallel()

	doc := "x = 1\r\ny = 2\r\n"
	rec := e2e.Record{
		Published:   true,
		Diagnostics: []e2e.Diagnostic{{Range: span(0, 0, 1, 5)}},
	}
	assert.Empty(t, e2e.Check(&e2e.FilePlan{}, &rec, selfURI, doc, readFixture))

	// The line ends before its carriage return.
	rec.Diagnostics = []e2e.Diagnostic{{Range: span(0, 0, 0, 6)}}
	errs := e2e.Check(&e2e.FilePlan{}, &rec, selfURI, doc, readFixture)
	require.Len(t, errs, 1)
	require.ErrorIs(t, errs[0], e2e.ErrOutOfRange)
}

// goodRecord returns a record for src that passes every check: the probe at
// local.name hovers, goes to the definition and renames both occurrences.
func goodRecord() e2e.Record {
	return e2e.Record{
		Path:      "unit/terragrunt.hcl",
		Attached:  true,
		Published: true,
		Diagnostics: []e2e.Diagnostic{
			{Range: span(4, 15, 4, 25), Severity: 2, Source: "HCL", Message: "m"},
		},
		Probes: []e2e.ProbeResult{{
			Line: 4, Character: 21,
			Hover:         new("name = \"x\""),
			Definition:    []e2e.Location{{URI: selfURI, Range: span(1, 2, 1, 6)}, {URI: rootURI, Range: span(0, 0, 0, 0)}},
			References:    []e2e.Location{{URI: selfURI, Range: span(4, 21, 4, 25)}},
			PrepareRename: new(span(4, 21, 4, 25)),
			Rename: []e2e.Edit{
				{URI: selfURI, Range: span(1, 2, 1, 6), NewText: e2e.RenameTo},
				{URI: selfURI, Range: span(4, 21, 4, 25), NewText: e2e.RenameTo},
			},
		}},
		Formatted: new(src),
	}
}

func readFixture(u string) (string, error) {
	switch u {
	case rootURI:
		return "x = 1\n", nil
	case dirURI:
		return "", errors.New("is a directory")
	}

	return "", fs.ErrNotExist
}

func span(startLine, startChar, endLine, endChar uint32) e2e.Range {
	return e2e.Range{
		Start: e2e.Position{Line: startLine, Character: startChar},
		End:   e2e.Position{Line: endLine, Character: endChar},
	}
}
