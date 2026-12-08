package hover_test

import (
	"terragrunt-ls/internal/ast"
	"terragrunt-ls/internal/testutils"
	"terragrunt-ls/internal/tg/hover"
	"terragrunt-ls/internal/tg/store"
	"testing"

	"github.com/stretchr/testify/require"
	"go.lsp.dev/protocol"
)

// FuzzGetHoverTargetWithContext tests that hover reports a local only with a name from the document, and no name
// otherwise.
func FuzzGetHoverTargetWithContext(f *testing.F) {
	f.Add("locals {\n  foo = local.bar\n}", uint32(1), uint32(14))
	f.Add("locals {\n  foo = local.bar.baz\n}", uint32(1), uint32(14))
	f.Add("locals {\n  a-b = 1\n  c   = local.a-b\n}", uint32(2), uint32(16))
	// Regression: a line past the end of the document panicked.
	f.Add("0", uint32(1), uint32(22))

	f.Fuzz(func(t *testing.T, document string, line, character uint32) {
		indexed, err := ast.ParseHCLFile("/work/terragrunt.hcl", []byte(document))
		require.NotNil(t, indexed, "parse error: %v", err)

		position := protocol.Position{Line: line, Character: character}
		st := &store.Store{AST: indexed, Document: document, FileType: store.FileTypeUnit}

		target, hoverContext := hover.GetHoverTargetWithContext(testutils.NewTestLogger(t), st, position)

		if hoverContext == hover.HoverContextLocal {
			require.NotEmpty(t, target)
			require.Contains(t, document, target)

			return
		}

		require.Equal(t, hover.HoverContextNull, hoverContext)
		require.Empty(t, target)
	})
}
