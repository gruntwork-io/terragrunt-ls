package tg_test

import (
	"path/filepath"
	"testing"

	"github.com/gruntwork-io/terragrunt/pkg/venv"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.lsp.dev/protocol"
	"go.lsp.dev/uri"

	"terragrunt-ls/internal/testutils"
	"terragrunt-ls/internal/tg"
)

// TestState_OpenDocument_UnknownValue_ReportsOnlyItsCause pins that a value Terragrunt needs but cannot know gets no
// diagnostic of its own: the error that made it unknown has one, such as a local that the file does not declare, and a
// value the parse leaves unknown has none.
func TestState_OpenDocument_UnknownValue_ReportsOnlyItsCause(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		filename string
		content  string
		messages []string
	}{
		{
			name:     "function that fails in a stack",
			filename: "terragrunt.stack.hcl",
			content: `stack "dev" {
	source = "${get_repo_root()}/stacks/dev"
	path   = "dev"
}
`,
			messages: []string{
				`Error in function call: Call to function "get_repo_root" failed: go_repo_root: no enclosing git repository.`,
			},
		},
		{
			name:     "local that the unit does not declare",
			filename: "terragrunt.hcl",
			content: `locals {
  a = "x"
}

terraform {
  source = local.typo
}
`,
			messages: []string{`Unsupported attribute: This object does not have an attribute named "typo".`},
		},
		{
			name:     "local that the stack does not declare",
			filename: "terragrunt.stack.hcl",
			content: `locals {
  a = "x"
}

unit "u" {
  source = local.typo
  path   = "u"
}
`,
			messages: []string{`Unsupported attribute: This object does not have an attribute named "typo".`},
		},
		{
			name:     "local in inputs that the unit does not declare",
			filename: "terragrunt.hcl",
			content: `inputs = {
  x = local.typo
}
`,
			messages: []string{`Unsupported attribute: This object does not have an attribute named "typo".`},
		},
		{
			name:     "local whose value is unknown",
			filename: "terragrunt.hcl",
			content: `locals {
  name = values.name
}

terraform {
  source = local.name
}
`,
		},
		{
			name:     "dependency outputs in a hook",
			filename: "terragrunt.hcl",
			content: `terraform {
  before_hook "use_dep" {
    commands = ["plan"]
    execute  = ["echo", dependency.app.outputs.id]
  }
}

dependency "app" {
  config_path  = "../app"
  mock_outputs = { id = "m" }
  mock_outputs_allowed_terraform_commands = ["validate"]
}
`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			v := venv.MemVenv()
			docURI := uri.File(filepath.Join(testutils.WorkDir(t, v), "unit", tt.filename))

			s := tg.NewState(testutils.NewDocs(t))
			diags := s.OpenDocument(t.Context(), testutils.NewTestLogger(t), v, venv.Policy{}, docURI, tt.content)

			require.Len(t, diags, len(tt.messages))

			for i, message := range tt.messages {
				assert.Equal(t, protocol.String(message), diags[i].Message)
			}
		})
	}
}
