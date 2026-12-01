package hover_test

import (
	"testing"

	"terragrunt-ls/internal/ast"
	"terragrunt-ls/internal/tg/hover"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.lsp.dev/protocol"
)

func TestGetValueTarget(t *testing.T) {
	t.Parallel()

	const document = `inputs = {
  name   = values.name
  tags   = "${values.tags}-x"
  region = try(values.region.name, "us-east-1")
  same   = local.values
  keys   = [for values in local.list : values.key]
  whole  = values
  index  = values["name"]
}
`

	tc := []struct {
		name     string
		target   string
		position protocol.Position
		found    bool
	}{
		{name: "root", position: protocol.Position{Line: 1, Character: 13}, target: "name", found: true},
		{name: "name", position: protocol.Position{Line: 1, Character: 20}, target: "name", found: true},
		{name: "after the name", position: protocol.Position{Line: 1, Character: 22}},
		{name: "template", position: protocol.Position{Line: 2, Character: 22}, target: "tags", found: true},
		{name: "nested attribute", position: protocol.Position{Line: 3, Character: 23}, target: "region", found: true},
		{name: "after the value name", position: protocol.Position{Line: 3, Character: 30}},
		{name: "attribute of a local", position: protocol.Position{Line: 4, Character: 18}},
		{name: "for variable", position: protocol.Position{Line: 5, Character: 46}},
		{name: "values alone", position: protocol.Position{Line: 6, Character: 13}},
		{name: "index", position: protocol.Position{Line: 7, Character: 13}},
	}

	indexed, err := ast.ParseHCLFile("terragrunt.hcl", []byte(document))
	require.NoError(t, err)

	for _, tt := range tc {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			target, found := hover.GetValueTarget(indexed, tt.position)
			require.Equal(t, tt.found, found)
			assert.Equal(t, tt.target, target)
		})
	}
}
