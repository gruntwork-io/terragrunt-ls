package hover_test

import (
	"terragrunt-ls/internal/ast"
	"terragrunt-ls/internal/docs"
	"terragrunt-ls/internal/tg/hover"
	"terragrunt-ls/internal/tg/store"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.lsp.dev/protocol"
)

func TestGetDocsTarget(t *testing.T) {
	t.Parallel()

	const document = `terraform {
  source = "../modules/vpc"
}

inputs = {
  tag = get_env("TAG", "latest")
}

locals {
  inputs = "not the attribute"
}

remote_state {
  generate = {}
}

generate = {}
`

	tc := []struct {
		name     string
		kind     docs.Kind
		target   string
		position protocol.Position
		found    bool
	}{
		{
			name:     "block type",
			position: protocol.Position{Line: 0, Character: 3},
			kind:     docs.KindBlock,
			target:   "terraform",
			found:    true,
		},
		{name: "block brace", position: protocol.Position{Line: 0, Character: 10}},
		{
			name:     "attribute in a block",
			position: protocol.Position{Line: 1, Character: 4},
			kind:     docs.KindAttribute,
			target:   "terraform.source",
			found:    true,
		},
		{
			name:     "top-level attribute",
			position: protocol.Position{Line: 4, Character: 0},
			kind:     docs.KindAttribute,
			target:   "inputs",
			found:    true,
		},
		{
			name:     "function name",
			position: protocol.Position{Line: 5, Character: 10},
			kind:     docs.KindFunction,
			target:   "get_env",
			found:    true,
		},
		{name: "function argument", position: protocol.Position{Line: 5, Character: 18}},
		{
			name:     "local named like an attribute",
			position: protocol.Position{Line: 9, Character: 3},
			kind:     docs.KindAttribute,
			target:   "locals.inputs",
			found:    true,
		},
		{
			name:     "attribute named generate",
			position: protocol.Position{Line: 13, Character: 4},
			kind:     docs.KindAttribute,
			target:   "remote_state.generate",
			found:    true,
		},
		{
			name:     "top-level generate attribute",
			position: protocol.Position{Line: 16, Character: 0},
			kind:     docs.KindBlock,
			target:   "generate",
			found:    true,
		},
	}

	indexed, err := ast.ParseHCLFile("terragrunt.hcl", []byte(document))
	require.NoError(t, err)

	st := &store.Store{AST: indexed, Document: document, FileType: store.FileTypeUnit}

	for _, tt := range tc {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			kind, target, found := hover.GetDocsTarget(st, tt.position)
			assert.Equal(t, tt.found, found)
			assert.Equal(t, tt.kind, kind)
			assert.Equal(t, tt.target, target)
		})
	}
}

func TestGetDocsTargetWithoutAST(t *testing.T) {
	t.Parallel()

	_, _, found := hover.GetDocsTarget(&store.Store{}, protocol.Position{})
	assert.False(t, found)
}

func TestGetDocsTargetVariable(t *testing.T) {
	t.Parallel()

	const document = `locals {
  unit_dir = path.unit
  file     = "${path.include}/x"
  same     = local.path
  dirs     = [for path in path.read : path]
  whole    = path
}

unit "vpc" {
  path = "vpc"
  values = { vars = commands.accept_vars }
}
`

	tc := []struct {
		name     string
		target   string
		kind     docs.Kind
		position protocol.Position
		found    bool
	}{
		{name: "variable", position: protocol.Position{Line: 1, Character: 14}, target: "path", found: true},
		{name: "field", position: protocol.Position{Line: 1, Character: 19}, target: "path.unit", found: true},
		{
			name:     "field in a template",
			position: protocol.Position{Line: 2, Character: 23},
			target:   "path.include",
			found:    true,
		},
		{name: "attribute of a local", position: protocol.Position{Line: 3, Character: 20}},
		{name: "for collection", position: protocol.Position{Line: 4, Character: 32}, target: "path.read", found: true},
		{name: "for value", position: protocol.Position{Line: 4, Character: 39}},
		{name: "variable alone", position: protocol.Position{Line: 5, Character: 14}, target: "path", found: true},
		{
			name:     "attribute named path",
			position: protocol.Position{Line: 9, Character: 3},
			kind:     docs.KindAttribute,
			target:   "unit.path",
			found:    true,
		},
		{name: "commands variable", position: protocol.Position{Line: 10, Character: 22}, target: "commands", found: true},
		{
			name:     "commands field",
			position: protocol.Position{Line: 10, Character: 33},
			target:   "commands.accept_vars",
			found:    true,
		},
	}

	indexed, err := ast.ParseHCLFile("terragrunt.stack.hcl", []byte(document))
	require.NoError(t, err)

	st := &store.Store{AST: indexed, Document: document, FileType: store.FileTypeStack}

	for _, tt := range tc {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			kind, target, found := hover.GetDocsTarget(st, tt.position)
			require.Equal(t, tt.found, found)
			assert.Equal(t, tt.target, target)

			if tt.found {
				wantKind := tt.kind
				if wantKind == "" {
					wantKind = docs.KindVariable
				}

				assert.Equal(t, wantKind, kind)
			}
		})
	}
}

func TestGetDocsTargetNestedBlock(t *testing.T) {
	t.Parallel()

	const document = `terraform {
  extra_arguments "plugin" {
    arguments = []
  }
}
`

	indexed, err := ast.ParseHCLFile("terragrunt.hcl", []byte(document))
	require.NoError(t, err)

	st := &store.Store{AST: indexed, Document: document, FileType: store.FileTypeUnit}

	kind, target, found := hover.GetDocsTarget(st, protocol.Position{Line: 1, Character: 4})
	require.True(t, found)
	assert.Equal(t, docs.KindBlock, kind)
	assert.Equal(t, "terraform.extra_arguments", target)
}
