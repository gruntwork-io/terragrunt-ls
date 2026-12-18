package tg_test

import (
	"path/filepath"
	"testing"

	"terragrunt-ls/internal/testutils"
	"terragrunt-ls/internal/tg"

	"github.com/gruntwork-io/terragrunt/pkg/config"
	"github.com/gruntwork-io/terragrunt/pkg/venv"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.lsp.dev/protocol"
	"go.lsp.dev/uri"
)

// stackWithValuesBlock is a stack that declares a value and passes it to a unit.
const stackWithValuesBlock = `values {
  value "environment" {
    type    = string
    default = "dev"
  }
}

unit "app" {
  source = "./units/app"
  path   = "app"

  values = {
    environment = values.environment
  }
}
`

func TestState_ValuesBlock_Hover(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		filename string
		document string
		expected string
		position protocol.Position
	}{
		{
			name:     "unit value root",
			filename: "terragrunt.hcl",
			document: unitWithValuesBlock,
			position: protocol.Position{Line: 17, Character: 9},
			expected: "```hcl\nvalue \"name\" {\n  type = string\n}\n```\n\nThe name of the service.",
		},
		{
			name:     "unit value name",
			filename: "terragrunt.hcl",
			document: unitWithValuesBlock,
			position: protocol.Position{Line: 18, Character: 17},
			expected: "```hcl\nvalue \"tags\" {\n  type    = map(string)\n  default = {}\n}\n```",
		},
		{
			name:     "stack value",
			filename: "terragrunt.stack.hcl",
			document: stackWithValuesBlock,
			position: protocol.Position{Line: 12, Character: 26},
			expected: "```hcl\nvalue \"environment\" {\n  type    = string\n  default = \"dev\"\n}\n```",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			v := venv.MemVenv()
			docURI := uri.File(filepath.Join(testutils.WorkDir(t, v), "app", tt.filename))
			state := tg.NewState(testutils.NewDocs(t))
			l := testutils.NewTestLogger(t)

			diags := state.OpenDocument(t.Context(), l, v, venv.Policy{}, docURI, tt.document)
			require.Empty(t, diags)

			hover := state.Hover(t.Context(), l, 1, docURI, tt.position)
			require.NotNil(t, hover.Result)
			assert.Equal(t, tt.expected, hover.Result.Contents.Value)
		})
	}
}

func TestState_ValuesBlock_HoverUndeclared(t *testing.T) {
	t.Parallel()

	v := venv.MemVenv()
	docURI := uri.File(filepath.Join(testutils.WorkDir(t, v), "app", "terragrunt.hcl"))
	state := tg.NewState(testutils.NewDocs(t))
	l := testutils.NewTestLogger(t)

	state.OpenDocument(t.Context(), l, v, venv.Policy{}, docURI, "inputs = {\n  name = values.name\n}\n")

	hover := state.Hover(t.Context(), l, 1, docURI, protocol.Position{Line: 1, Character: 17})
	assert.Nil(t, hover.Result)
}

func TestState_ValuesBlock_Definition(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		filename string
		document string
		position protocol.Position
		expected protocol.Range
	}{
		{
			name:     "unit",
			filename: "terragrunt.hcl",
			document: unitWithValuesBlock,
			position: protocol.Position{Line: 18, Character: 17},
			expected: protocol.Range{
				Start: protocol.Position{Line: 6, Character: 8},
				End:   protocol.Position{Line: 6, Character: 14},
			},
		},
		{
			name:     "stack",
			filename: "terragrunt.stack.hcl",
			document: stackWithValuesBlock,
			position: protocol.Position{Line: 12, Character: 26},
			expected: protocol.Range{
				Start: protocol.Position{Line: 1, Character: 8},
				End:   protocol.Position{Line: 1, Character: 21},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			v := venv.MemVenv()
			docURI := uri.File(filepath.Join(testutils.WorkDir(t, v), "app", tt.filename))
			state := tg.NewState(testutils.NewDocs(t))
			l := testutils.NewTestLogger(t)

			state.OpenDocument(t.Context(), l, v, venv.Policy{}, docURI, tt.document)

			definition := state.Definition(l, v, 1, docURI, tt.position)
			assert.Equal(t, &protocol.Location{URI: docURI, Range: tt.expected}, definition.Result)
		})
	}
}

func TestState_ValuesBlock_Completion(t *testing.T) {
	t.Parallel()

	v := venv.MemVenv()
	docURI := uri.File(filepath.Join(testutils.WorkDir(t, v), "app", "terragrunt.hcl"))
	state := tg.NewState(testutils.NewDocs(t))
	l := testutils.NewTestLogger(t)

	state.OpenDocument(t.Context(), l, v, venv.Policy{}, docURI, `inputs = {
  tags = values.t
}

values {
  value "name" {}

  value "tags" {
    type = map(string)
  }

  value "team" {}
}
`)

	completion := state.TextDocumentCompletion(l, 1, docURI, protocol.Position{Line: 1, Character: 17})

	edit := protocol.Range{
		Start: protocol.Position{Line: 1, Character: 9},
		End:   protocol.Position{Line: 1, Character: 17},
	}

	assert.Equal(t, []protocol.CompletionItem{
		{
			Label:            "values.tags",
			Kind:             protocol.CompletionItemKindVariable,
			Detail:           protocol.NewOptional("map(string)"),
			InsertTextFormat: protocol.InsertTextFormatPlainText,
			TextEdit:         &protocol.TextEdit{Range: edit, NewText: "values.tags"},
			Documentation: &protocol.MarkupContent{
				Kind:  protocol.MarkupKindMarkdown,
				Value: "```hcl\nvalue \"tags\" {\n  type = map(string)\n}\n```",
			},
		},
		{
			Label:            "values.team",
			Kind:             protocol.CompletionItemKindVariable,
			InsertTextFormat: protocol.InsertTextFormatPlainText,
			TextEdit:         &protocol.TextEdit{Range: edit, NewText: "values.team"},
			Documentation: &protocol.MarkupContent{
				Kind:  protocol.MarkupKindMarkdown,
				Value: "```hcl\nvalue \"team\" {\n}\n```",
			},
		},
	}, completion.Result)
}

func TestState_ValuesBlock_IncludedFile(t *testing.T) {
	t.Parallel()

	v := venv.MemVenv()
	rootDir := testutils.WorkDir(t, v)
	rootURI := uri.File(filepath.Join(rootDir, "root.hcl"))
	rootDocument := "values {\n  value \"name\" {}\n}\n"

	_, err := testutils.CreateFile(v, rootDir, "root.hcl", "")
	require.NoError(t, err)

	state := tg.NewState(testutils.NewDocs(t))
	l := testutils.NewTestLogger(t)

	state.OpenDocument(
		t.Context(),
		l,
		v,
		venv.Policy{},
		uri.File(filepath.Join(rootDir, "app", "terragrunt.hcl")),
		unitIncludingRoot,
	)

	diags := state.OpenDocument(t.Context(), l, v, venv.Policy{}, rootURI, rootDocument)

	assert.Equal(t, []protocol.Diagnostic{{
		Range: protocol.Range{
			Start: protocol.Position{Line: 0, Character: 0},
			End:   protocol.Position{Line: 0, Character: 6},
		},
		Severity: protocol.DiagnosticSeverityError,
		Source:   protocol.NewOptional("terragrunt-ls"),
		Message:  protocol.String(config.ValuesBlockInIncludeError{ConfigPath: rootURI.FsPath()}.Error()),
	}}, diags)
}

func TestState_ValuesBlock_IncludedFileOnDisk(t *testing.T) {
	t.Parallel()

	v := venv.MemVenv()
	rootDir := testutils.WorkDir(t, v)
	rootURI := uri.File(filepath.Join(rootDir, "root.hcl"))
	rootDocument := "values {\n  value \"name\" {}\n}\n"

	_, err := testutils.CreateFile(v, rootDir, "root.hcl", rootDocument)
	require.NoError(t, err)

	state := tg.NewState(testutils.NewDocs(t))
	l := testutils.NewTestLogger(t)

	state.OpenDocument(
		t.Context(),
		l,
		v,
		venv.Policy{},
		uri.File(filepath.Join(rootDir, "app", "terragrunt.hcl")),
		unitIncludingRoot,
	)

	diags := state.OpenDocument(t.Context(), l, v, venv.Policy{}, rootURI, rootDocument)

	assert.Equal(t, []protocol.Diagnostic{{
		Range: protocol.Range{
			Start: protocol.Position{Line: 0, Character: 0},
			End:   protocol.Position{Line: 0, Character: 6},
		},
		Severity: protocol.DiagnosticSeverityError,
		Source:   protocol.NewOptional("terragrunt-ls"),
		Message:  protocol.String(config.ValuesBlockInIncludeError{ConfigPath: rootURI.FsPath()}.Error()),
	}}, diags)
}

func TestState_ValuesBlock_OpenIncludedFileFirst(t *testing.T) {
	t.Parallel()

	v := venv.MemVenv()
	rootDir := testutils.WorkDir(t, v)
	rootURI := uri.File(filepath.Join(rootDir, "root.hcl"))
	rootDocument := "values {\n  value \"name\" {}\n}\n"

	_, err := testutils.CreateFile(v, rootDir, "root.hcl", rootDocument)
	require.NoError(t, err)

	state := tg.NewState(testutils.NewDocs(t))
	l := testutils.NewTestLogger(t)

	diags := state.OpenDocument(t.Context(), l, v, venv.Policy{}, rootURI, rootDocument)
	assert.Empty(t, diags)

	state.OpenDocument(
		t.Context(),
		l,
		v,
		venv.Policy{},
		uri.File(filepath.Join(rootDir, "app", "terragrunt.hcl")),
		unitIncludingRoot,
	)

	assert.Equal(t, []protocol.PublishDiagnosticsParams{{
		URI: rootURI,
		Diagnostics: []protocol.Diagnostic{{
			Range: protocol.Range{
				Start: protocol.Position{Line: 0, Character: 0},
				End:   protocol.Position{Line: 0, Character: 6},
			},
			Severity: protocol.DiagnosticSeverityError,
			Source:   protocol.NewOptional("terragrunt-ls"),
			Message:  protocol.String(config.ValuesBlockInIncludeError{ConfigPath: rootURI.FsPath()}.Error()),
		}},
	}}, state.IncludedDiagnostics())
}

func TestState_ValuesBlock_AutoIncludeOpenFirst(t *testing.T) {
	t.Parallel()

	v := venv.MemVenv()
	rootDir := testutils.WorkDir(t, v)
	appDir := filepath.Join(rootDir, "app")
	autoURI := uri.File(filepath.Join(appDir, "terragrunt.autoinclude.hcl"))
	autoDocument := "values {\n  value \"name\" {}\n}\n"

	_, err := testutils.CreateFile(v, appDir, "terragrunt.autoinclude.hcl", autoDocument)
	require.NoError(t, err)

	state := tg.NewState(testutils.NewDocs(t))
	l := testutils.NewTestLogger(t)

	diags := state.OpenDocument(t.Context(), l, v, venv.Policy{}, autoURI, autoDocument)
	require.Len(t, diags, 1)

	state.OpenDocument(
		t.Context(),
		l,
		v,
		venv.Policy{},
		uri.File(filepath.Join(appDir, "terragrunt.hcl")),
		"terraform {\n  source = \".\"\n}\n",
	)

	assert.Equal(t, []protocol.PublishDiagnosticsParams{{
		URI: autoURI,
		Diagnostics: []protocol.Diagnostic{{
			Range: protocol.Range{
				Start: protocol.Position{Line: 0, Character: 0},
				End:   protocol.Position{Line: 0, Character: 6},
			},
			Severity: protocol.DiagnosticSeverityError,
			Source:   protocol.NewOptional("terragrunt-ls"),
			Message:  protocol.String(config.ValuesBlockInIncludeError{ConfigPath: autoURI.FsPath()}.Error()),
		}},
	}}, state.IncludedDiagnostics())
}

func TestState_ValuesBlock_TwoIncludedFiles(t *testing.T) {
	t.Parallel()

	v := venv.MemVenv()
	rootDir := testutils.WorkDir(t, v)
	rootDocument := "values {\n  value \"name\" {}\n}\n"
	rootURI := uri.File(filepath.Join(rootDir, "root.hcl"))
	envURI := uri.File(filepath.Join(rootDir, "env.hcl"))
	unitURI := uri.File(filepath.Join(rootDir, "app", "terragrunt.hcl"))
	unit := `include "root" {
  path = find_in_parent_folders("root.hcl")
}

include "env" {
  path = find_in_parent_folders("env.hcl")
}
`

	_, err := testutils.CreateFile(v, rootDir, "root.hcl", rootDocument)
	require.NoError(t, err)

	_, err = testutils.CreateFile(v, rootDir, "env.hcl", rootDocument)
	require.NoError(t, err)

	state := tg.NewState(testutils.NewDocs(t))
	l := testutils.NewTestLogger(t)

	state.OpenDocument(t.Context(), l, v, venv.Policy{}, unitURI, unit)

	assert.Equal(t, []protocol.Diagnostic{valuesIncludeDiagnostic(rootURI.FsPath())}, state.OpenDocument(
		t.Context(), l, v, venv.Policy{}, rootURI, rootDocument,
	))
	assert.Equal(t, []protocol.Diagnostic{valuesIncludeDiagnostic(envURI.FsPath())}, state.OpenDocument(
		t.Context(), l, v, venv.Policy{}, envURI, rootDocument,
	))

	state.UpdateDocument(t.Context(), l, v, venv.Policy{}, unitURI, unit)

	assert.ElementsMatch(t, []protocol.PublishDiagnosticsParams{
		{URI: rootURI, Diagnostics: []protocol.Diagnostic{valuesIncludeDiagnostic(rootURI.FsPath())}},
		{URI: envURI, Diagnostics: []protocol.Diagnostic{valuesIncludeDiagnostic(envURI.FsPath())}},
	}, state.IncludedDiagnostics())
}

func TestState_ValuesBlock_TwoIncludedFilesOpenFirst(t *testing.T) {
	t.Parallel()

	v := venv.MemVenv()
	rootDir := testutils.WorkDir(t, v)
	rootDocument := "values {\n  value \"name\" {}\n}\n"
	rootURI := uri.File(filepath.Join(rootDir, "root.hcl"))
	envURI := uri.File(filepath.Join(rootDir, "env.hcl"))
	unit := `include "root" {
  path = find_in_parent_folders("root.hcl")
}

include "env" {
  path = find_in_parent_folders("env.hcl")
}
`

	_, err := testutils.CreateFile(v, rootDir, "root.hcl", rootDocument)
	require.NoError(t, err)

	_, err = testutils.CreateFile(v, rootDir, "env.hcl", rootDocument)
	require.NoError(t, err)

	state := tg.NewState(testutils.NewDocs(t))
	l := testutils.NewTestLogger(t)

	assert.Empty(t, state.OpenDocument(t.Context(), l, v, venv.Policy{}, rootURI, rootDocument))
	assert.Empty(t, state.OpenDocument(t.Context(), l, v, venv.Policy{}, envURI, rootDocument))

	state.OpenDocument(
		t.Context(),
		l,
		v,
		venv.Policy{},
		uri.File(filepath.Join(rootDir, "app", "terragrunt.hcl")),
		unit,
	)

	assert.ElementsMatch(t, []protocol.PublishDiagnosticsParams{
		{URI: rootURI, Diagnostics: []protocol.Diagnostic{valuesIncludeDiagnostic(rootURI.FsPath())}},
		{URI: envURI, Diagnostics: []protocol.Diagnostic{valuesIncludeDiagnostic(envURI.FsPath())}},
	}, state.IncludedDiagnostics())
}

func TestState_ValuesBlock_ComputedIncludePath(t *testing.T) {
	t.Parallel()

	v := venv.MemVenv()
	rootDir := testutils.WorkDir(t, v)
	rootDocument := "values {\n  value \"name\" {}\n}\n"
	rootURI := uri.File(filepath.Join(rootDir, "root.hcl"))
	envURI := uri.File(filepath.Join(rootDir, "env.hcl"))
	unit := `include "root" {
  path = find_in_parent_folders("root.hcl")
}

include "env" {
  path = "${get_terragrunt_dir()}/../env.hcl"
}
`

	_, err := testutils.CreateFile(v, rootDir, "root.hcl", rootDocument)
	require.NoError(t, err)

	_, err = testutils.CreateFile(v, rootDir, "env.hcl", rootDocument)
	require.NoError(t, err)

	state := tg.NewState(testutils.NewDocs(t))
	l := testutils.NewTestLogger(t)

	state.OpenDocument(
		t.Context(),
		l,
		v,
		venv.Policy{},
		uri.File(filepath.Join(rootDir, "app", "terragrunt.hcl")),
		unit,
	)

	assert.Equal(t, []protocol.Diagnostic{valuesIncludeDiagnostic(rootURI.FsPath())}, state.OpenDocument(
		t.Context(), l, v, venv.Policy{}, rootURI, rootDocument,
	))
	assert.Equal(t, []protocol.Diagnostic{valuesIncludeDiagnostic(envURI.FsPath())}, state.OpenDocument(
		t.Context(), l, v, venv.Policy{}, envURI, rootDocument,
	))
}

func TestState_ValuesBlock_PathUnitInclude(t *testing.T) {
	t.Parallel()

	v := venv.MemVenv()
	rootDir := testutils.WorkDir(t, v)
	rootDocument := "values {\n  value \"name\" {}\n}\n"
	rootURI := uri.File(filepath.Join(rootDir, "root.hcl"))
	envURI := uri.File(filepath.Join(rootDir, "env.hcl"))
	unit := `include "root" {
  path = find_in_parent_folders("root.hcl")
}

include "env" {
  path = "${path.unit}/../env.hcl"
}
`

	_, err := testutils.CreateFile(v, rootDir, "root.hcl", rootDocument)
	require.NoError(t, err)

	_, err = testutils.CreateFile(v, rootDir, "env.hcl", rootDocument)
	require.NoError(t, err)

	state := tg.NewState(testutils.NewDocs(t))
	l := testutils.NewTestLogger(t)

	state.OpenDocument(
		t.Context(),
		l,
		v,
		venv.Policy{},
		uri.File(filepath.Join(rootDir, "app", "terragrunt.hcl")),
		unit,
	)

	assert.Equal(t, []protocol.Diagnostic{valuesIncludeDiagnostic(rootURI.FsPath())}, state.OpenDocument(
		t.Context(), l, v, venv.Policy{}, rootURI, rootDocument,
	))
	assert.Equal(t, []protocol.Diagnostic{valuesIncludeDiagnostic(envURI.FsPath())}, state.OpenDocument(
		t.Context(), l, v, venv.Policy{}, envURI, rootDocument,
	))
}

func TestState_ValuesBlock_IncludePathRunCmdDenied(t *testing.T) {
	t.Parallel()

	v := venv.MemVenv()
	rootDir := testutils.WorkDir(t, v)
	rootDocument := "values {\n  value \"name\" {}\n}\n"
	rootURI := uri.File(filepath.Join(rootDir, "root.hcl"))
	marker := filepath.Join(rootDir, "ran")
	unit := `include "env" {
  path = run_cmd("--", "touch", "` + filepath.ToSlash(marker) + `")
}

include "root" {
  path = find_in_parent_folders("root.hcl")
}
`

	_, err := testutils.CreateFile(v, rootDir, "root.hcl", rootDocument)
	require.NoError(t, err)

	state := tg.NewState(testutils.NewDocs(t))

	state.OpenDocument(
		t.Context(),
		testutils.NewTestLogger(t),
		v,
		venv.Policy{},
		uri.File(filepath.Join(rootDir, "app", "terragrunt.hcl")),
		unit,
	)

	_, statErr := v.FS.Stat(marker)
	require.Error(t, statErr)

	assert.Equal(t, []protocol.Diagnostic{valuesIncludeDiagnostic(rootURI.FsPath())}, state.OpenDocument(
		t.Context(),
		testutils.NewTestLogger(t),
		v,
		venv.Policy{},
		rootURI,
		rootDocument,
	))
}

func TestState_ValuesBlock_IncludedUnitFile(t *testing.T) {
	t.Parallel()

	v := venv.MemVenv()
	rootDir := testutils.WorkDir(t, v)
	parentURI := uri.File(filepath.Join(rootDir, "terragrunt.hcl"))
	parentDocument := "values {\n  value \"name\" {}\n}\n"

	_, err := testutils.CreateFile(v, rootDir, "terragrunt.hcl", parentDocument)
	require.NoError(t, err)

	state := tg.NewState(testutils.NewDocs(t))
	l := testutils.NewTestLogger(t)

	state.OpenDocument(
		t.Context(),
		l,
		v,
		venv.Policy{},
		uri.File(filepath.Join(rootDir, "app", "terragrunt.hcl")),
		"include \"parent\" {\n  path = \"../terragrunt.hcl\"\n}\n",
	)

	assert.Equal(t, []protocol.Diagnostic{valuesIncludeDiagnostic(parentURI.FsPath())}, state.OpenDocument(
		t.Context(), l, v, venv.Policy{}, parentURI, parentDocument,
	))
}

func TestState_ValuesBlock_FileThatIsNotIncluded(t *testing.T) {
	t.Parallel()

	v := venv.MemVenv()
	docURI := uri.File(filepath.Join(testutils.WorkDir(t, v), "common.hcl"))
	state := tg.NewState(testutils.NewDocs(t))

	diags := state.OpenDocument(
		t.Context(),
		testutils.NewTestLogger(t),
		v,
		venv.Policy{},
		docURI,
		"values {\n  value \"name\" {\n    default = \"api\"\n  }\n}\n\ninputs = {\n  name = values.name\n}\n",
	)

	assert.Empty(t, diags)
}

func valuesIncludeDiagnostic(path string) protocol.Diagnostic {
	return protocol.Diagnostic{
		Range: protocol.Range{
			Start: protocol.Position{Line: 0, Character: 0},
			End:   protocol.Position{Line: 0, Character: 6},
		},
		Severity: protocol.DiagnosticSeverityError,
		Source:   protocol.NewOptional("terragrunt-ls"),
		Message:  protocol.String(config.ValuesBlockInIncludeError{ConfigPath: path}.Error()),
	}
}
