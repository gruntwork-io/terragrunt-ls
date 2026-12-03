package e2e_test

import (
	"testing"

	"terragrunt-ls/internal/e2e"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNewGolden(t *testing.T) {
	t.Parallel()

	rec := e2e.Record{
		Path:      "unit/terragrunt.hcl",
		Attached:  true,
		Published: true,
		Diagnostics: []e2e.Diagnostic{
			{Range: span(4, 0, 4, 3), Severity: 1, Source: "HCL", Message: "missing /fixtures/unit/x.hcl"},
			{Range: span(0, 0, 0, 0), Severity: 3, Source: "terragrunt-ls", Message: "note"},
			{Range: span(0, 0, 0, 0), Severity: 3, Source: "terragrunt-ls", Message: "id 1891c45a-8833-aac9-72d6-b23f6ed2a3e9"},
		},
		Probes: []e2e.ProbeResult{
			{Line: 0, Character: 0},
			{
				Line:       4,
				Character:  21,
				Hover:      new("defined in /fixtures/unit/terragrunt.hcl"),
				Definition: []e2e.Location{{URI: rootURI, Range: span(0, 0, 0, 1)}},
			},
			{Line: 4, Character: 22, Completion: []string{"name"}},
			{
				Line:          5,
				Character:     0,
				PrepareRename: new(span(5, 0, 5, 4)),
				Rename:        []e2e.Edit{{URI: selfURI, Range: span(5, 0, 5, 4), NewText: e2e.RenameTo}},
			},
		},
		Formatted: new("formatted\n"),
	}

	want := e2e.Golden{
		Diagnostics: []string{
			"1:1-1:1 information [terragrunt-ls] id <uuid>",
			"1:1-1:1 information [terragrunt-ls] note",
			"5:1-5:4 error [HCL] missing <fixtures>/unit/x.hcl",
		},
		Probes: []e2e.GoldenProbe{
			{At: "5:22", Hover: "defined in <fixtures>/unit/terragrunt.hcl", Definition: []string{"root.hcl:1:1-1:2"}},
			{At: "5:23", Completion: []string{"name"}},
			{
				At: "6:1",
				Rename: &e2e.GoldenRename{
					Range: "6:1-6:5",
					Edits: []string{"unit/terragrunt.hcl:6:1-6:5 renamed"},
				},
			},
		},
		Formats: true,
	}

	assert.Equal(t, want, e2e.NewGolden("/fixtures", &rec, "source\n"))
}

func TestNewGoldenOrder(t *testing.T) {
	t.Parallel()

	rec := e2e.Record{
		Published: true,
		Diagnostics: []e2e.Diagnostic{
			{Range: span(0, 0, 0, 1), Severity: 2, Source: "HCL", Message: "same"},
			{Range: span(0, 0, 0, 1), Severity: 1, Source: "terragrunt-ls", Message: "same"},
			{Range: span(0, 0, 0, 1), Severity: 1, Source: "HCL", Message: "same"},
			{Range: span(1, 0, 1, 1), Severity: 7, Source: "HCL", Message: "unknown severity"},
		},
		Probes: []e2e.ProbeResult{{
			PrepareRename: new(span(0, 0, 0, 1)),
			Rename: []e2e.Edit{
				{URI: selfURI, Range: span(3, 0, 3, 1), NewText: e2e.RenameTo},
				{URI: rootURI, Range: span(2, 0, 2, 1), NewText: e2e.RenameTo},
				{URI: selfURI, Range: span(0, 0, 0, 1), NewText: e2e.RenameTo},
			},
		}},
	}

	want := e2e.Golden{
		Diagnostics: []string{
			"1:1-1:2 error [HCL] same",
			"1:1-1:2 error [terragrunt-ls] same",
			"1:1-1:2 warning [HCL] same",
			"2:1-2:2 severity(7) [HCL] unknown severity",
		},
		Probes: []e2e.GoldenProbe{{
			At: "1:1",
			Rename: &e2e.GoldenRename{
				Range: "1:1-1:2",
				Edits: []string{
					"root.hcl:3:1-3:2 renamed",
					"unit/terragrunt.hcl:1:1-1:2 renamed",
					"unit/terragrunt.hcl:4:1-4:2 renamed",
				},
			},
		}},
	}

	assert.Equal(t, want, e2e.NewGolden("/fixtures", &rec, ""))
}

func TestNewGoldenPaths(t *testing.T) {
	t.Parallel()

	rec := e2e.Record{
		Published: true,
		Probes: []e2e.ProbeResult{{
			Definition: []e2e.Location{
				{URI: "file:///elsewhere/root.hcl", Range: span(0, 0, 0, 1)},
				{URI: "untitled:Untitled-1", Range: span(0, 0, 0, 1)},
			},
		}},
	}

	got := e2e.NewGolden("/fixtures", &rec, "")
	require.Len(t, got.Probes, 1)
	assert.Equal(t, []string{"../elsewhere/root.hcl:1:1-1:2", "untitled:Untitled-1:1:1-1:2"}, got.Probes[0].Definition)
}

func TestNewGoldenUnformatted(t *testing.T) {
	t.Parallel()

	same := e2e.Record{Published: true, Formatted: new("x = 1\n")}
	assert.False(t, e2e.NewGolden("/fixtures", &same, "x = 1\n").Formats)

	failed := e2e.Record{Published: true}
	assert.False(t, e2e.NewGolden("/fixtures", &failed, "x = 1\n").Formats)
}
