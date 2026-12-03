package tg_test

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/gruntwork-io/terragrunt/pkg/venv"

	"github.com/gruntwork-io/terragrunt/pkg/config"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.lsp.dev/protocol"
	"go.lsp.dev/uri"

	"terragrunt-ls/internal/lsp"
	"terragrunt-ls/internal/rpc"
	"terragrunt-ls/internal/testutils"
	"terragrunt-ls/internal/tg"
)

func TestNewState(t *testing.T) {
	t.Parallel()

	state := tg.NewState(testutils.NewDocs(t))

	assert.NotNil(t, state.Configs)
}

func TestState_OpenDocument(t *testing.T) {
	t.Parallel()

	v := venv.MemVenv()

	tmpDir := testutils.WorkDir(t, v)

	_, err := testutils.CreateFile(v, tmpDir, "root.hcl", "")
	require.NoError(t, err)

	// Paths derived from a document URI have a lowercase drive letter on Windows.
	rootPath := uri.File(filepath.Join(tmpDir, "root.hcl")).FsPath()

	// rootURI := uri.File(rootPath)

	unitDir := filepath.Join(tmpDir, "foo")

	err = v.FS.MkdirAll(unitDir, 0755)
	require.NoError(t, err)

	// Create the URI for the unit file
	unitURI := uri.File(filepath.Join(unitDir, "terragrunt.hcl"))
	unitPath := unitURI.FsPath()

	tc := []struct {
		expectedLocals         map[string]any
		expectedFieldsMetadata map[string]map[string]any
		expectedIncludes       config.IncludeConfigsMap
		name                   string
		document               string
		expectedDeps           config.Dependencies
	}{
		{
			name:             "empty document",
			document:         "",
			expectedIncludes: config.IncludeConfigsMap{},
		},
		{
			name: "simple locals",
			document: `locals {
	foo = "bar"
}`,
			expectedLocals: map[string]any{
				"foo": "bar",
			},
			expectedIncludes: config.IncludeConfigsMap{},
			expectedFieldsMetadata: map[string]map[string]any{
				"locals-foo": {
					"found_in_file": unitPath,
				},
			},
		},
		{
			name: "multiple locals",
			document: `locals {
	foo = "bar"
	baz = "qux"
}`,
			expectedLocals: map[string]any{
				"baz": "qux",
				"foo": "bar",
			},
			expectedIncludes: config.IncludeConfigsMap{},
			expectedFieldsMetadata: map[string]map[string]any{
				"locals-baz": {
					"found_in_file": unitPath,
				},
				"locals-foo": {
					"found_in_file": unitPath,
				},
			},
		},
		{
			name: "root include",
			document: `include "root" {
	path = find_in_parent_folders("root.hcl")
}`,
			expectedIncludes: config.IncludeConfigsMap{
				"root": {
					Name: "root",
					Path: rootPath,
				},
			},
			expectedDeps: config.Dependencies{},
		},
	}

	for _, tt := range tc {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			state := tg.NewState(testutils.NewDocs(t))

			l := testutils.NewTestLogger(t)

			diags := state.OpenDocument(t.Context(), l, v, venv.Policy{}, unitURI, tt.document)
			require.Empty(t, diags)

			assert.Len(t, state.Configs, 1)

			cfg := state.Configs[unitURI.FsPath()].Cfg
			require.NotNil(t, cfg)
			assert.Equal(t, tt.expectedLocals, cfg.Locals)
			assert.Equal(t, tt.expectedIncludes, cfg.ProcessedIncludes)
			assert.Equal(t, tt.expectedFieldsMetadata, cfg.FieldsMetadata)
			assert.Empty(t, cfg.GenerateConfigs)

			if tt.expectedDeps != nil {
				assert.Equal(t, tt.expectedDeps, cfg.TerragruntDependencies)
			}
		})
	}
}

func TestState_UpdateDocument(t *testing.T) {
	t.Parallel()

	tc := []struct {
		expected        map[string]any
		expectedUpdated map[string]any
		name            string
		document        string
		updated         string
	}{
		{
			name:     "empty document",
			document: "",
		},
		{
			name: "simple locals",
			document: `locals {
	foo = "bar"
}`,
			expected: map[string]any{
				"foo": "bar",
			},
			updated: `locals {
	foo = "baz"
}`,
			expectedUpdated: map[string]any{
				"foo": "baz",
			},
		},
		{
			name: "multiple locals",
			document: `locals {
	foo = "bar"
	baz = "qux"
}`,
			expected: map[string]any{
				"foo": "bar",
				"baz": "qux",
			},
			updated: `locals {
	foo = "baz"
	baz = "qux"
}`,
			expectedUpdated: map[string]any{
				"foo": "baz",
				"baz": "qux",
			},
		},
	}

	for _, tt := range tc {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			state := tg.NewState(testutils.NewDocs(t))

			l := testutils.NewTestLogger(t)
			v := venv.MemVenv()

			diags := state.OpenDocument(
				t.Context(),
				l,
				v,
				venv.Policy{},
				"file:///foo/terragrunt.hcl",
				tt.document,
			)
			assert.Empty(t, diags)

			require.Len(t, state.Configs, 1)

			// State keys documents by file name, which has backslashes on Windows.
			filename := filepath.FromSlash("/foo/terragrunt.hcl")

			if len(tt.expected) != 0 {
				assert.Equal(t, tt.expected, state.Configs[filename].Cfg.Locals)
			}

			diags = state.UpdateDocument(
				t.Context(),
				l,
				v,
				venv.Policy{},
				"file:///foo/terragrunt.hcl",
				tt.updated,
			)
			assert.Empty(t, diags)

			assert.Len(t, state.Configs, 1)

			if len(tt.expectedUpdated) != 0 {
				assert.Equal(t, tt.expectedUpdated, state.Configs[filename].Cfg.Locals)
			}
		})
	}
}

func TestState_Hover(t *testing.T) {
	t.Parallel()

	tc := []struct {
		expected lsp.HoverResponse
		name     string
		document string
		position protocol.Position
	}{
		{
			name: "simple locals",
			document: `locals {
	foo = "bar"
	bar = local.foo
}`,
			position: protocol.Position{
				Line:      2,
				Character: 15,
			},
			expected: lsp.HoverResponse{
				Response: lsp.Response{
					RPC: "2.0",
					ID:  new(1),
				},
				Result: &lsp.HoverResult{
					Contents: protocol.MarkupContent{
						Kind:  protocol.MarkupKindMarkdown,
						Value: "```hcl\nfoo = \"bar\"\n```",
					},
				},
			},
		},
		{
			name: "interpolated locals",
			document: `locals {
	foo = "bar"
	baz = "${local.foo}-baz"
	qux = local.baz
}`,
			position: protocol.Position{
				Line:      3,
				Character: 15,
			},
			expected: lsp.HoverResponse{
				Response: lsp.Response{
					RPC: "2.0",
					ID:  new(1),
				},
				Result: &lsp.HoverResult{
					Contents: protocol.MarkupContent{
						Kind:  protocol.MarkupKindMarkdown,
						Value: "```hcl\nbaz = \"bar-baz\"\n```",
					},
				},
			},
		},
	}

	for _, tt := range tc {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			state := tg.NewState(testutils.NewDocs(t))

			l := testutils.NewTestLogger(t)
			v := venv.MemVenv()

			diags := state.OpenDocument(
				t.Context(),
				l,
				v,
				venv.Policy{},
				"file:///foo/terragrunt.hcl",
				tt.document,
			)
			assert.Empty(t, diags)

			require.Len(t, state.Configs, 1)

			hover := state.Hover(t.Context(), l, 1, "file:///foo/terragrunt.hcl", tt.position)
			assert.Equal(t, tt.expected, hover)
		})
	}
}

func TestState_HoverLocalTraversal(t *testing.T) {
	t.Parallel()

	const (
		hyphenated = `locals {
	a   = "short"
	a-b = "dashed"
	c   = local.a-b
}`
		subtraction = `locals {
	n = 1
	m = 10-local.n
}`
		attribute = `locals {
	common = { region = "us-east-1" }
	region = local.common.region
}`
		template = `locals {
	common = { region = "us-east-1" }
	region = "${local.common.region}"
}`
		dashed = "```hcl\na-b = \"dashed\"\n```"
		common = "```hcl\ncommon = {\n  region = \"us-east-1\"\n}\n```"
	)

	tc := []struct {
		name     string
		document string
		value    string
		position protocol.Position
	}{
		{
			name:     "hyphenated local",
			document: hyphenated,
			position: protocol.Position{Line: 3, Character: 13},
			value:    dashed,
		},
		{
			name:     "hyphenated local after the hyphen",
			document: hyphenated,
			position: protocol.Position{Line: 3, Character: 15},
			value:    dashed,
		},
		{
			name:     "end of a hyphenated local",
			document: hyphenated,
			position: protocol.Position{Line: 3, Character: 16},
			value:    dashed,
		},
		{
			name:     "local after a subtraction",
			document: subtraction,
			position: protocol.Position{Line: 2, Character: 14},
			value:    "```hcl\nn = 1\n```",
		},
		{
			name:     "root of a local with an attribute",
			document: attribute,
			position: protocol.Position{Line: 2, Character: 10},
			value:    common,
		},
		{
			name:     "local with an attribute",
			document: attribute,
			position: protocol.Position{Line: 2, Character: 18},
			value:    common,
		},
		{
			name:     "attribute of a local",
			document: attribute,
			position: protocol.Position{Line: 2, Character: 25},
			value:    common,
		},
		{
			name:     "local with an attribute in a template",
			document: template,
			position: protocol.Position{Line: 2, Character: 20},
			value:    common,
		},
		{
			name:     "attribute of a local in a template",
			document: template,
			position: protocol.Position{Line: 2, Character: 28},
			value:    common,
		},
	}

	for _, tt := range tc {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			state := tg.NewState(testutils.NewDocs(t))

			l := testutils.NewTestLogger(t)
			v := venv.MemVenv()

			diags := state.OpenDocument(
				t.Context(),
				l,
				v,
				venv.Policy{},
				"file:///foo/terragrunt.hcl",
				tt.document,
			)
			assert.Empty(t, diags)

			require.Len(t, state.Configs, 1)

			hover := state.Hover(t.Context(), l, 1, "file:///foo/terragrunt.hcl", tt.position)
			require.NotNil(t, hover.Result)
			assert.Equal(t, tt.value, hover.Result.Contents.Value)
		})
	}
}

// TestState_Hover_Encoding pins that a hover with nothing to show is sent as a null result.
func TestState_Hover_Encoding(t *testing.T) {
	t.Parallel()

	const document = `locals {
	foo = "bar"
	bar = local.foo
}

`

	tc := []struct {
		name     string
		document string
		docURI   uri.URI
		expected string
		position protocol.Position
	}{
		{
			name:     "block brace",
			document: document,
			docURI:   "file:///foo/terragrunt.hcl",
			position: protocol.Position{Line: 0, Character: 7},
			expected: `{"id": 1, "jsonrpc": "2.0", "result": null}`,
		},
		{
			name:     "attribute name",
			document: document,
			docURI:   "file:///foo/terragrunt.hcl",
			position: protocol.Position{Line: 1, Character: 2},
			expected: `{"id": 1, "jsonrpc": "2.0", "result": null}`,
		},
		{
			name:     "blank line",
			document: document,
			docURI:   "file:///foo/terragrunt.hcl",
			position: protocol.Position{Line: 4, Character: 0},
			expected: `{"id": 1, "jsonrpc": "2.0", "result": null}`,
		},
		{
			name: "undefined local",
			document: `locals {
	foo = local.missing
}`,
			docURI:   "file:///foo/terragrunt.hcl",
			position: protocol.Position{Line: 1, Character: 15},
			expected: `{"id": 1, "jsonrpc": "2.0", "result": null}`,
		},
		{
			name:     "unopened document",
			document: document,
			docURI:   "file:///other/terragrunt.hcl",
			position: protocol.Position{Line: 0, Character: 0},
			expected: `{"id": 1, "jsonrpc": "2.0", "result": null}`,
		},
		{
			name:     "defined local",
			document: document,
			docURI:   "file:///foo/terragrunt.hcl",
			position: protocol.Position{Line: 2, Character: 15},
			expected: `{
				"id": 1,
				"jsonrpc": "2.0",
				"result": {"contents": {"kind": "markdown", "value": "` + "```hcl\\nfoo = \\\"bar\\\"\\n```" + `"}}
			}`,
		},
	}

	for _, tt := range tc {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			state := tg.NewState(testutils.NewDocs(t))

			l := testutils.NewTestLogger(t)

			state.OpenDocument(t.Context(), l, venv.MemVenv(), venv.Policy{}, "file:///foo/terragrunt.hcl", tt.document)

			hover := state.Hover(t.Context(), l, 1, tt.docURI, tt.position)

			_, body, err := rpc.DecodeMessage([]byte(rpc.EncodeMessage(hover)))
			require.NoError(t, err)

			assert.JSONEq(t, tt.expected, string(body))
		})
	}
}

func TestState_Definition(t *testing.T) {
	t.Parallel()

	v := venv.MemVenv()

	tmpDir := testutils.WorkDir(t, v)

	_, err := testutils.CreateFile(v, tmpDir, "root.hcl", "")
	require.NoError(t, err)

	rootURI := uri.File(filepath.Join(tmpDir, "root.hcl"))

	// Create a vpc directory
	vpcDir := filepath.Join(tmpDir, "vpc")
	err = v.FS.MkdirAll(vpcDir, 0755)
	require.NoError(t, err)

	// Create a terragrunt.hcl file in the vpc directory
	_, err = testutils.CreateFile(v, vpcDir, "terragrunt.hcl", "")
	require.NoError(t, err)

	vpcURI := uri.File(filepath.Join(vpcDir, "terragrunt.hcl"))

	unitDir := filepath.Join(tmpDir, "foo")

	err = v.FS.MkdirAll(unitDir, 0755)
	require.NoError(t, err)

	// Create the URI for the unit file
	unitPath := filepath.Join(unitDir, "terragrunt.hcl")

	unitURI := uri.File(unitPath)

	tc := []struct {
		name     string
		document string
		expected lsp.DefinitionResponse
		position protocol.Position
	}{
		{
			name: "nothing to jump to",
			document: `locals {
	foo = "bar"
	bar = local.foo
}`,
			position: protocol.Position{
				Line:      0,
				Character: 0,
			},
			expected: lsp.DefinitionResponse{
				Response: lsp.Response{
					RPC: "2.0",
					ID:  new(1),
				},
				Result: protocol.Location{
					URI: unitURI,
					Range: protocol.Range{
						Start: protocol.Position{
							Line:      0,
							Character: 0,
						},
						End: protocol.Position{
							Line:      0,
							Character: 0,
						},
					},
				},
			},
		},
		{
			name: "go to root include",
			document: `include "root" {
	path = find_in_parent_folders("root.hcl")
}`,
			position: protocol.Position{
				Line:      1,
				Character: 8,
			},
			expected: lsp.DefinitionResponse{
				Response: lsp.Response{
					RPC: "2.0",
					ID:  new(1),
				},
				Result: protocol.Location{
					URI: rootURI,
					Range: protocol.Range{
						Start: protocol.Position{
							Line:      0,
							Character: 0,
						},
						End: protocol.Position{
							Line:      0,
							Character: 0,
						},
					},
				},
			},
		},
		{
			name: "go to relative include",
			document: `include "root" {
	path = "../root.hcl"
}`,
			position: protocol.Position{
				Line:      1,
				Character: 8,
			},
			expected: lsp.DefinitionResponse{
				Response: lsp.Response{
					RPC: "2.0",
					ID:  new(1),
				},
				Result: protocol.Location{
					URI: rootURI,
					Range: protocol.Range{
						Start: protocol.Position{
							Line:      0,
							Character: 0,
						},
						End: protocol.Position{
							Line:      0,
							Character: 0,
						},
					},
				},
			},
		},
		{
			name: "go to dependency",
			document: `dependency "vpc" {
    config_path = "../vpc"
}`,
			position: protocol.Position{
				Line:      1,
				Character: 18,
			},
			expected: lsp.DefinitionResponse{
				Response: lsp.Response{
					RPC: "2.0",
					ID:  new(1),
				},
				Result: protocol.Location{
					URI: vpcURI,
					Range: protocol.Range{
						Start: protocol.Position{
							Line:      0,
							Character: 0,
						},
						End: protocol.Position{
							Line:      0,
							Character: 0,
						},
					},
				},
			},
		},
	}

	for _, tt := range tc {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			state := tg.NewState(testutils.NewDocs(t))

			l := testutils.NewTestLogger(t)

			diags := state.OpenDocument(t.Context(), l, v, venv.Policy{}, unitURI, tt.document)
			assert.Empty(t, diags)

			require.Len(t, state.Configs, 1)

			definition := state.Definition(l, v, 1, unitURI, tt.position)
			assert.Equal(t, tt.expected, definition)
		})
	}
}

func TestState_TextDocumentCompletion(t *testing.T) {
	t.Parallel()

	tc := []struct {
		name              string
		initial           string
		document          string
		expected          lsp.CompletionResponse
		position          protocol.Position
		expectDiagnostics bool
	}{
		{
			name:     "complete dep",
			document: "dep",
			position: protocol.Position{
				Line:      0,
				Character: 3,
			},
			expectDiagnostics: true,
			expected: lsp.CompletionResponse{
				Response: lsp.Response{
					RPC: "2.0",
					ID:  new(1),
				},
				Result: []protocol.CompletionItem{
					{
						Label: "dependency",
						Documentation: &protocol.MarkupContent{
							Kind:  protocol.MarkupKindMarkdown,
							Value: testutils.DocsBlurb("Reads the outputs of another unit.", "blocks/dependency"),
						},
						Kind:             protocol.CompletionItemKindClass,
						InsertTextFormat: protocol.InsertTextFormatSnippet,
						TextEdit: &protocol.TextEdit{
							Range: protocol.Range{
								Start: protocol.Position{Line: 0, Character: 0},
								End:   protocol.Position{Line: 0, Character: 3},
							},
							NewText: `dependency "${1}" {
	config_path = "${2}"
}`,
						},
					},
					{
						Label: "dependencies",
						Documentation: &protocol.MarkupContent{
							Kind:  protocol.MarkupKindMarkdown,
							Value: testutils.DocsBlurb("Lists the units to run before this one.", "blocks/dependencies"),
						},
						Kind:             protocol.CompletionItemKindClass,
						InsertTextFormat: protocol.InsertTextFormatSnippet,
						TextEdit: &protocol.TextEdit{
							Range: protocol.Range{
								Start: protocol.Position{Line: 0, Character: 0},
								End:   protocol.Position{Line: 0, Character: 3},
							},
							NewText: `dependencies {
	paths = ["${1}"]
}`,
						},
					},
				},
			},
		},
	}

	for _, tt := range tc {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			state := tg.NewState(testutils.NewDocs(t))
			l := testutils.NewTestLogger(t)
			v := venv.MemVenv()

			diags := state.OpenDocument(
				t.Context(),
				l,
				v,
				venv.Policy{},
				"file:///terragrunt.hcl",
				tt.document,
			)
			if tt.expectDiagnostics {
				require.NotEmpty(t, diags)
			} else {
				require.Empty(t, diags)
			}

			completion := state.TextDocumentCompletion(l, 1, "file:///terragrunt.hcl", tt.position)
			assert.Equal(t, tt.expected, completion)
		})
	}
}

func TestState_TextDocumentCompletion_StackFile(t *testing.T) {
	t.Parallel()

	v := venv.MemVenv()

	tmpDir := testutils.WorkDir(t, v)
	stackPath := filepath.Join(tmpDir, "terragrunt.stack.hcl")
	stackURI := uri.File(stackPath)

	state := tg.NewState(testutils.NewDocs(t))
	l := testutils.NewTestLogger(t)

	// "uni" is incomplete HCL, so the stack parser will produce diagnostics — that's expected.
	diags := state.OpenDocument(t.Context(), l, v, venv.Policy{}, stackURI, "uni")
	require.NotEmpty(t, diags)

	completion := state.TextDocumentCompletion(l, 1, stackURI, protocol.Position{Line: 0, Character: 3})

	require.Len(t, completion.Result, 1)
	assert.Equal(t, "unit", completion.Result[0].Label)
}

func TestState_TextDocumentCompletion_ValuesFile(t *testing.T) {
	t.Parallel()

	v := venv.MemVenv()

	tmpDir := testutils.WorkDir(t, v)
	valuesPath := filepath.Join(tmpDir, "terragrunt.values.hcl")
	valuesURI := uri.File(valuesPath)

	state := tg.NewState(testutils.NewDocs(t))
	l := testutils.NewTestLogger(t)

	diags := state.OpenDocument(t.Context(), l, v, venv.Policy{}, valuesURI, "loc")
	assert.Empty(t, diags)

	completion := state.TextDocumentCompletion(l, 1, valuesURI, protocol.Position{Line: 0, Character: 3})

	assert.Empty(t, completion.Result)
}

func TestState_OpenDocument_StackFile(t *testing.T) {
	t.Parallel()

	v := venv.MemVenv()

	tmpDir := testutils.WorkDir(t, v)
	stackPath := filepath.Join(tmpDir, "terragrunt.stack.hcl")
	stackURI := uri.File(stackPath)

	state := tg.NewState(testutils.NewDocs(t))
	l := testutils.NewTestLogger(t)

	diags := state.OpenDocument(t.Context(), l, v, venv.Policy{}, stackURI, `unit "vpc" {
	source = "./units/vpc"
	path   = "vpc"
}`)
	assert.Empty(t, diags)

	require.Len(t, state.Configs, 1)

	st := state.Configs[stackURI.FsPath()]
	assert.NotNil(t, st.StackCfg)
	assert.Nil(t, st.Cfg)
	assert.Len(t, st.StackCfg.Units, 1)
	assert.Equal(t, "vpc", st.StackCfg.Units[0].Name)
}

func TestState_OpenDocument_ValuesFile(t *testing.T) {
	t.Parallel()

	v := venv.MemVenv()

	tmpDir := testutils.WorkDir(t, v)
	valuesPath := filepath.Join(tmpDir, "terragrunt.values.hcl")
	valuesURI := uri.File(valuesPath)

	state := tg.NewState(testutils.NewDocs(t))
	l := testutils.NewTestLogger(t)

	diags := state.OpenDocument(t.Context(), l, v, venv.Policy{}, valuesURI, `some_var = "hello"`)
	assert.Empty(t, diags)

	require.Len(t, state.Configs, 1)

	st := state.Configs[valuesURI.FsPath()]
	assert.Nil(t, st.Cfg)
	assert.Nil(t, st.StackCfg)
}

func TestState_Hover_StackFile(t *testing.T) {
	t.Parallel()

	v := venv.MemVenv()

	tmpDir := testutils.WorkDir(t, v)
	stackPath := filepath.Join(tmpDir, "terragrunt.stack.hcl")
	stackURI := uri.File(stackPath)

	state := tg.NewState(testutils.NewDocs(t))
	l := testutils.NewTestLogger(t)

	_ = state.OpenDocument(t.Context(), l, v, venv.Policy{}, stackURI, `unit "vpc" {
	source = "./units/vpc"
	path   = "vpc"
}`)

	hover := state.Hover(t.Context(), l, 1, stackURI, protocol.Position{Line: 0, Character: 0})
	require.NotNil(t, hover.Result)
	assert.Equal(
		t,
		testutils.DocsBlurb("Defines a unit.", "blocks/unit"),
		hover.Result.Contents.Value,
	)
}

func TestState_Hover_ValuesFile(t *testing.T) {
	t.Parallel()

	v := venv.MemVenv()

	tmpDir := testutils.WorkDir(t, v)
	valuesPath := filepath.Join(tmpDir, "terragrunt.values.hcl")
	valuesURI := uri.File(valuesPath)

	state := tg.NewState(testutils.NewDocs(t))
	l := testutils.NewTestLogger(t)

	_ = state.OpenDocument(t.Context(), l, v, venv.Policy{}, valuesURI, `some_var = "hello"`)

	hover := state.Hover(t.Context(), l, 1, valuesURI, protocol.Position{Line: 0, Character: 0})
	assert.Nil(t, hover.Result)
}

func TestState_Definition_StackFile(t *testing.T) {
	t.Parallel()

	v := venv.MemVenv()

	tmpDir := testutils.WorkDir(t, v)
	stackPath := filepath.Join(tmpDir, "terragrunt.stack.hcl")
	stackURI := uri.File(stackPath)

	state := tg.NewState(testutils.NewDocs(t))
	l := testutils.NewTestLogger(t)

	_ = state.OpenDocument(t.Context(), l, v, venv.Policy{}, stackURI, `unit "vpc" {
	source = "./units/vpc"
	path   = "vpc"
}`)

	pos := protocol.Position{Line: 0, Character: 0}
	def := state.Definition(l, v, 1, stackURI, pos)
	assert.Equal(t, stackURI, def.Result.URI)
	assert.Equal(t, pos, def.Result.Range.Start)
}

func TestState_TextDocumentFormatting(t *testing.T) {
	t.Parallel()

	tc := []struct {
		name     string
		document string
		expected string
	}{
		{
			name:     "empty document",
			document: "",
			expected: "",
		},
		{
			name: "unformatted locals",
			document: `locals{
foo="bar"
bar=   "baz"
}`,
			expected: `locals {
  foo = "bar"
  bar = "baz"
}`,
		},
		{
			name: "already formatted locals",
			document: `locals {
  foo = "bar"
  bar = "baz"
}`,
			expected: `locals {
  foo = "bar"
  bar = "baz"
}`,
		},
	}

	for _, tt := range tc {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			state := tg.NewState(testutils.NewDocs(t))
			l := testutils.NewTestLogger(t)
			v := venv.MemVenv()

			// First open the document to populate the state
			diags := state.OpenDocument(
				t.Context(),
				l,
				v,
				venv.Policy{},
				"file:///terragrunt.hcl",
				tt.document,
			)
			require.Empty(t, diags)

			// Request formatting
			response := state.TextDocumentFormatting(l, 1, "file:///terragrunt.hcl")

			// Verify the formatting result
			require.Len(t, response.Result, 1)
			assert.Equal(t, tt.expected, response.Result[0].NewText)

			assert.Equal(t, uint32(0), response.Result[0].Range.Start.Line)
			assert.Equal(t, uint32(0), response.Result[0].Range.Start.Character)

			lines := strings.Split(tt.document, "\n")
			assert.Equal(t, uint32(len(lines)-1), response.Result[0].Range.End.Line)
			assert.Equal(t, uint32(len(lines[len(lines)-1])), response.Result[0].Range.End.Character)
		})
	}
}

func TestState_PathVariable(t *testing.T) {
	t.Parallel()

	v := venv.MemVenv()
	unitDir := filepath.Join(testutils.WorkDir(t, v), "app")
	unitURI := uri.File(filepath.Join(unitDir, "terragrunt.hcl"))

	state := tg.NewState(testutils.NewDocs(t))
	l := testutils.NewTestLogger(t)

	diags := state.OpenDocument(t.Context(), l, v, venv.Policy{}, unitURI, `locals {
  unit_dir = path.unit
}

inputs = {
  dir = local.unit_dir
}
`)
	assert.Empty(t, diags)

	localHover := state.Hover(t.Context(), l, 1, unitURI, protocol.Position{Line: 5, Character: 16})
	require.NotNil(t, localHover.Result)
	assert.Equal(
		t,
		"```hcl\nunit_dir = \""+strings.ReplaceAll(unitDir, `\`, `\\`)+"\"\n```",
		localHover.Result.Contents.Value,
	)

	fieldHover := state.Hover(t.Context(), l, 1, unitURI, protocol.Position{Line: 1, Character: 19})
	require.NotNil(t, fieldHover.Result)
	assert.Equal(
		t,
		testutils.DocsExperimentBlurb("The directory of the unit.", "variables/path/unit", "path-variable"),
		fieldHover.Result.Contents.Value,
	)

	state.UpdateDocument(t.Context(), l, v, venv.Policy{}, unitURI, "inputs = {\n  unit_dir = path.\n}\n")

	completion := state.TextDocumentCompletion(l, 1, unitURI, protocol.Position{Line: 1, Character: 18})

	labels := make([]string, 0, len(completion.Result))
	for _, item := range completion.Result {
		labels = append(labels, item.Label)
	}

	assert.Equal(t, []string{"path.download", "path.unit"}, labels)
}
