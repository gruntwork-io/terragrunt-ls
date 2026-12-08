package hover_test

import (
	"terragrunt-ls/internal/ast"
	"terragrunt-ls/internal/testutils"
	"terragrunt-ls/internal/tg/hover"
	"terragrunt-ls/internal/tg/store"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.lsp.dev/protocol"
)

func TestGetHoverTargetWithContext(t *testing.T) {
	t.Parallel()

	tc := []struct {
		name            string
		document        string
		expectedTarget  string
		expectedContext string
		position        protocol.Position
	}{
		{
			name:            "empty document",
			position:        protocol.Position{Line: 0, Character: 0},
			expectedContext: hover.HoverContextNull,
		},
		{
			name:            "local variable",
			document:        "a = local.var",
			position:        protocol.Position{Line: 0, Character: 4},
			expectedTarget:  "var",
			expectedContext: hover.HoverContextLocal,
		},
		{
			name:            "end of a local variable",
			document:        "a = local.var",
			position:        protocol.Position{Line: 0, Character: 13},
			expectedTarget:  "var",
			expectedContext: hover.HoverContextLocal,
		},
		{
			name:            "hyphenated local",
			document:        "a = local.a-b",
			position:        protocol.Position{Line: 0, Character: 10},
			expectedTarget:  "a-b",
			expectedContext: hover.HoverContextLocal,
		},
		{
			name:            "local after a subtraction",
			document:        "a = 10-local.n",
			position:        protocol.Position{Line: 0, Character: 13},
			expectedTarget:  "n",
			expectedContext: hover.HoverContextLocal,
		},
		{
			name:            "number before a subtraction",
			document:        "a = 10-local.n",
			position:        protocol.Position{Line: 0, Character: 4},
			expectedContext: hover.HoverContextNull,
		},
		{
			name:            "attribute of a local",
			document:        "a = local.common.region",
			position:        protocol.Position{Line: 0, Character: 18},
			expectedTarget:  "common",
			expectedContext: hover.HoverContextLocal,
		},
		{
			name:            "index of a local",
			document:        "a = local.list[0]",
			position:        protocol.Position{Line: 0, Character: 15},
			expectedTarget:  "list",
			expectedContext: hover.HoverContextLocal,
		},
		{
			name:            "local in a template",
			document:        `a = "${local.common.region}"`,
			position:        protocol.Position{Line: 0, Character: 14},
			expectedTarget:  "common",
			expectedContext: hover.HoverContextLocal,
		},
		{
			name:            "past the end of a local variable",
			document:        "a = local.var + 1",
			position:        protocol.Position{Line: 0, Character: 14},
			expectedContext: hover.HoverContextNull,
		},
		{
			name:            "local in a comment",
			document:        "# see local.var",
			position:        protocol.Position{Line: 0, Character: 12},
			expectedContext: hover.HoverContextNull,
		},
		{
			name:            "local in a string literal",
			document:        `a = "local.var"`,
			position:        protocol.Position{Line: 0, Character: 11},
			expectedContext: hover.HoverContextNull,
		},
		{
			name:            "local root alone",
			document:        "a = local",
			position:        protocol.Position{Line: 0, Character: 6},
			expectedContext: hover.HoverContextNull,
		},
		{
			name:            "other root",
			document:        "a = dependency.vpc.outputs",
			position:        protocol.Position{Line: 0, Character: 16},
			expectedContext: hover.HoverContextNull,
		},
		{
			name:            "attribute name",
			document:        "a = local.var",
			position:        protocol.Position{Line: 0, Character: 0},
			expectedContext: hover.HoverContextNull,
		},
	}

	for _, tt := range tc {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			indexed, err := ast.ParseHCLFile("terragrunt.hcl", []byte(tt.document))
			require.NoError(t, err)

			st := &store.Store{AST: indexed, Document: tt.document, FileType: store.FileTypeUnit}

			target, context := hover.GetHoverTargetWithContext(testutils.NewTestLogger(t), st, tt.position)

			assert.Equal(t, tt.expectedTarget, target)
			assert.Equal(t, tt.expectedContext, context)
		})
	}
}
