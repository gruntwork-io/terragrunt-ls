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
)

// unitWithValuesBlock is a unit that declares a required value and a value with a default.
const unitWithValuesBlock = `values {
  value "name" {
    type        = string
    description = "The name of the service."
  }

  value "tags" {
    type    = map(string)
    default = {}
  }
}

locals {
  greeting = "hello"
}

inputs = {
  name = values.name
  tags = values.tags
}
`

func TestParseTerragruntBufferValuesBlock(t *testing.T) {
	t.Parallel()

	tests := []struct {
		expectedInputs map[string]any
		name           string
		valuesFile     string
	}{
		{
			name:           "no values file",
			expectedInputs: map[string]any{"tags": map[string]any{}},
		},
		{
			name:           "values file",
			valuesFile:     "name = \"api\"\ntags = { team = \"payments\" }\n",
			expectedInputs: map[string]any{"name": "api", "tags": map[string]any{"team": "payments"}},
		},
		{
			name:           "values file without a required value",
			valuesFile:     "tags = { team = \"payments\" }\n",
			expectedInputs: map[string]any{"tags": map[string]any{"team": "payments"}},
		},
		{
			name:           "values file with an undeclared key",
			valuesFile:     "name = \"api\"\ntag = { team = \"payments\" }\n",
			expectedInputs: map[string]any{"name": "api", "tags": map[string]any{}},
		},
		{
			name:           "values file with a value of the wrong type",
			valuesFile:     "name = \"api\"\ntags = \"payments\"\n",
			expectedInputs: map[string]any{"name": "api"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			v := venv.MemVenv()
			unitDir := filepath.Join(testutils.WorkDir(t, v), "app")

			if tt.valuesFile != "" {
				_, err := testutils.CreateFile(v, unitDir, "terragrunt.values.hcl", tt.valuesFile)
				require.NoError(t, err)
			}

			cfg, diags := tg.ParseTerragruntBuffer(
				t.Context(),
				testutils.NewTestLogger(t),
				v,
				venv.Policy{},
				filepath.Join(unitDir, "terragrunt.hcl"),
				unitWithValuesBlock,
			)

			assert.Empty(t, diags)
			require.NotNil(t, cfg)
			assert.Equal(t, "hello", cfg.Locals["greeting"])

			for name, expected := range tt.expectedInputs {
				assert.Equal(t, expected, cfg.Inputs[name], name)
			}
		})
	}
}

func TestParseTerragruntBufferUndeclaredValue(t *testing.T) {
	t.Parallel()

	v := venv.MemVenv()

	_, diags := tg.ParseTerragruntBuffer(
		t.Context(),
		testutils.NewTestLogger(t),
		v,
		venv.Policy{},
		filepath.Join(testutils.WorkDir(t, v), "app", "terragrunt.hcl"),
		`values {
  value "tags" {
    default = {}
  }
}

inputs = {
  tags = merge(try(values.tgas, {}), { managed_by = "terragrunt" })
}
`,
	)

	assert.Equal(t, []protocol.Diagnostic{{
		Range: protocol.Range{
			Start: protocol.Position{Line: 7, Character: 19},
			End:   protocol.Position{Line: 7, Character: 30},
		},
		Severity: protocol.DiagnosticSeverityError,
		Source:   protocol.NewOptional("HCL"),
		Message: protocol.String(
			"Undeclared value: The values block of this unit does not declare \"tgas\", so try() always returns " +
				"its fallback.\n\nDid you mean \"tags\"?\n\nTo make a value optional, declare it with a default in " +
				"the values block, and read it without try().",
		),
	}}, diags)
}

func TestParseTerragruntBufferValueWithoutValuesBlock(t *testing.T) {
	t.Parallel()

	v := venv.MemVenv()

	_, diags := tg.ParseTerragruntBuffer(
		t.Context(),
		testutils.NewTestLogger(t),
		v,
		venv.Policy{},
		filepath.Join(testutils.WorkDir(t, v), "app", "terragrunt.hcl"),
		"inputs = {\n  name = values.name\n  tags = try(values.tags, {})\n}\n",
	)

	assert.Empty(t, diags)
}

func TestParseTerragruntBufferValuesBlockInAutoInclude(t *testing.T) {
	t.Parallel()

	v := venv.MemVenv()
	filename := filepath.Join(testutils.WorkDir(t, v), "app", "terragrunt.autoinclude.hcl")

	_, diags := tg.ParseTerragruntBuffer(
		t.Context(),
		testutils.NewTestLogger(t),
		v,
		venv.Policy{},
		filename,
		"\nvalues {\n  value \"name\" {}\n}\n",
	)

	require.Len(t, diags, 1)
	assert.Equal(t, protocol.DiagnosticSeverityError, diags[0].Severity)
	assert.Equal(t, protocol.NewOptional("terragrunt-ls"), diags[0].Source)
	assert.Equal(t, protocol.String(config.ValuesBlockInIncludeError{ConfigPath: filename}.Error()), diags[0].Message)
	assert.Equal(t, protocol.Range{
		Start: protocol.Position{Line: 1, Character: 0},
		End:   protocol.Position{Line: 1, Character: 6},
	}, diags[0].Range)
}

func TestParseTerragruntBufferValuesBlockInIncludedFile(t *testing.T) {
	t.Parallel()

	v := venv.MemVenv()
	rootDir := testutils.WorkDir(t, v)

	_, err := testutils.CreateFile(v, rootDir, "root.hcl", "values {\n  value \"name\" {}\n}\n")
	require.NoError(t, err)

	_, diags := tg.ParseTerragruntBuffer(
		t.Context(),
		testutils.NewTestLogger(t),
		v,
		venv.Policy{},
		filepath.Join(rootDir, "app", "terragrunt.hcl"),
		unitIncludingRoot,
	)

	inInclude := config.ValuesBlockInIncludeError{ConfigPath: filepath.Join(rootDir, "root.hcl")}

	require.Len(t, diags, 1)
	assert.Equal(t, protocol.DiagnosticSeverityError, diags[0].Severity)
	assert.Equal(t, protocol.NewOptional("terragrunt-ls"), diags[0].Source)
	assert.Equal(t, protocol.String(inInclude.Error()), diags[0].Message)
	assert.Equal(t, protocol.Range{}, diags[0].Range)
}

func TestParseStackBufferValuesBlock(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		read     string
		messages []protocol.String
	}{
		{
			name: "declared read",
			read: "values.environment",
		},
		{
			name: "undeclared read",
			read: "values.environmen",
			messages: []protocol.String{
				"Undeclared value: The values block of this stack does not declare \"environmen\".\n\n" +
					"Did you mean \"environment\"?\n\nFix the reference, or declare \"environmen\" in the values block.",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			v := venv.MemVenv()

			_, diags := tg.ParseStackBuffer(
				t.Context(),
				testutils.NewTestLogger(t),
				v,
				venv.Policy{},
				filepath.Join(testutils.WorkDir(t, v), "terragrunt.stack.hcl"),
				`values {
  value "environment" {
    type = string
  }
}

unit "app" {
  source = "./units/app"
  path   = "app"

  values = {
    environment = `+tt.read+`
  }
}
`,
			)

			require.Len(t, diags, len(tt.messages))

			for i, message := range tt.messages {
				assert.Equal(t, message, diags[i].Message)
			}
		})
	}
}
