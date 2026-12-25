package tg_test

import (
	"path/filepath"
	"testing"

	"terragrunt-ls/internal/testutils"
	"terragrunt-ls/internal/tg"

	"github.com/gruntwork-io/terragrunt/pkg/venv"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// unknownOutput is what an input reads for a dependency output that no mock value sets.
const unknownOutput = ""

const readsVPCOutputs = `
inputs = {
  id    = dependency.vpc.outputs.id
  other = dependency.vpc.outputs.other
}
`

const vpcMockValues = `outputs {
  output "id" {
    mock_value = "vpc-id"
  }

  output "other" {
    mock_value = "vpc-other"
  }
}
`

const includesDependency = `include "dependency" {
  path = find_in_parent_folders("dependency.hcl")
}
`

const includesDependencyDeep = `include "dependency" {
  path           = find_in_parent_folders("dependency.hcl")
  merge_strategy = "deep"
}
`

const includesOutputs = `include "outputs" {
  path = find_in_parent_folders("outputs.hcl")
}
`

const includesOutputsDeep = `include "outputs" {
  path           = find_in_parent_folders("outputs.hcl")
  merge_strategy = "deep"
}
`

func TestParseTerragruntBufferMockOutputPrecedence(t *testing.T) {
	t.Parallel()

	tests := []struct {
		inputs           map[string]any
		name             string
		unit             string
		unitInclude      string
		dependent        string
		dependentInclude string
	}{
		{
			name:      "mock_value",
			unit:      vpcMockValues,
			dependent: `dependency "vpc" { config_path = "../vpc" }` + readsVPCOutputs,
			inputs:    map[string]any{"id": "vpc-id", "other": "vpc-other"},
		},
		{
			name: "output without mock_value",
			unit: `outputs {
  output "id" {}

  output "other" {
    mock_value = "vpc-other"
  }
}
`,
			dependent: `dependency "vpc" { config_path = "../vpc" }` + readsVPCOutputs,
			inputs:    map[string]any{"id": unknownOutput, "other": "vpc-other"},
		},
		{
			name: "mock_outputs without outputs block",
			dependent: `dependency "vpc" {
  config_path  = "../vpc"
  mock_outputs = { id = "app-id", other = "app-other" }
}
` + readsVPCOutputs,
			inputs: map[string]any{"id": "app-id", "other": "app-other"},
		},
		{
			name: "mock_outputs overrides mock_value one key at a time",
			unit: vpcMockValues,
			dependent: `dependency "vpc" {
  config_path  = "../vpc"
  mock_outputs = { id = "app-id" }
}
` + readsVPCOutputs,
			inputs: map[string]any{"id": "app-id", "other": "vpc-other"},
		},
		{
			name: "mock_outputs sets output without mock_value",
			unit: `outputs {
  output "id" {}

  output "other" {
    mock_value = "vpc-other"
  }
}
`,
			dependent: `dependency "vpc" {
  config_path  = "../vpc"
  mock_outputs = { id = "app-id" }
}
` + readsVPCOutputs,
			inputs: map[string]any{"id": "app-id", "other": "vpc-other"},
		},
		{
			name: "outputs mock_strategy without the command",
			unit: `outputs {
  mock_strategy {
    allowed_commands = ["validate"]
  }

  output "id" {
    mock_value = "vpc-id"
  }

  output "other" {
    mock_value = "vpc-other"
  }
}
`,
			dependent: `dependency "vpc" { config_path = "../vpc" }` + readsVPCOutputs,
			inputs:    map[string]any{"id": unknownOutput, "other": unknownOutput},
		},
		{
			name: "outputs mock_strategy with empty allowed_commands",
			unit: `outputs {
  mock_strategy {
    allowed_commands = []
  }

  output "id" {
    mock_value = "vpc-id"
  }

  output "other" {
    mock_value = "vpc-other"
  }
}
`,
			dependent: `dependency "vpc" { config_path = "../vpc" }` + readsVPCOutputs,
			inputs:    map[string]any{"id": "vpc-id", "other": "vpc-other"},
		},
		{
			name: "output mock_strategy limits only its output",
			unit: `outputs {
  output "id" {
    mock_value = "vpc-id"

    mock_strategy {
      allowed_commands = ["validate"]
    }
  }

  output "other" {
    mock_value = "vpc-other"
  }
}
`,
			dependent: `dependency "vpc" { config_path = "../vpc" }` + readsVPCOutputs,
			inputs:    map[string]any{"id": unknownOutput, "other": "vpc-other"},
		},
		{
			name: "output mock_strategy overrides outputs mock_strategy",
			unit: `outputs {
  mock_strategy {
    allowed_commands = ["validate"]
  }

  output "id" {
    mock_value = "vpc-id"

    mock_strategy {
      allowed_commands = []
    }
  }

  output "other" {
    mock_value = "vpc-other"
  }
}
`,
			dependent: `dependency "vpc" { config_path = "../vpc" }` + readsVPCOutputs,
			inputs:    map[string]any{"id": "vpc-id", "other": unknownOutput},
		},
		{
			name: "mock_outputs key follows the mock_strategy of its output",
			unit: `outputs {
  output "id" {
    mock_value = "vpc-id"

    mock_strategy {
      allowed_commands = ["validate"]
    }
  }

  output "other" {
    mock_value = "vpc-other"
  }
}
`,
			dependent: `dependency "vpc" {
  config_path  = "../vpc"
  mock_outputs = { id = "app-id" }
}
` + readsVPCOutputs,
			inputs: map[string]any{"id": unknownOutput, "other": "vpc-other"},
		},
		{
			name: "mock_outputs key for undeclared output follows outputs mock_strategy",
			unit: `outputs {
  mock_strategy {
    allowed_commands = ["validate"]
  }

  output "id" {
    mock_value = "vpc-id"

    mock_strategy {
      allowed_commands = []
    }
  }
}
`,
			dependent: `dependency "vpc" {
  config_path  = "../vpc"
  mock_outputs = { other = "app-other" }
}
` + readsVPCOutputs,
			inputs: map[string]any{"id": "vpc-id", "other": unknownOutput},
		},
		{
			name: "dependency allowed commands override outputs mock_strategy",
			unit: `outputs {
  mock_strategy {
    allowed_commands = ["validate"]
  }

  output "id" {
    mock_value = "vpc-id"
  }

  output "other" {
    mock_value = "vpc-other"
  }
}
`,
			dependent: `dependency "vpc" {
  config_path                             = "../vpc"
  mock_outputs_allowed_terraform_commands = []
}
` + readsVPCOutputs,
			inputs: map[string]any{"id": "vpc-id", "other": "vpc-other"},
		},
		{
			name: "dependency allowed commands override output mock_strategy",
			unit: `outputs {
  output "id" {
    mock_value = "vpc-id"

    mock_strategy {
      allowed_commands = []
    }
  }

  output "other" {
    mock_value = "vpc-other"
  }
}
`,
			dependent: `dependency "vpc" {
  config_path                             = "../vpc"
  mock_outputs_allowed_terraform_commands = ["validate"]
}
` + readsVPCOutputs,
			inputs: map[string]any{"id": unknownOutput, "other": unknownOutput},
		},
		{
			name: "dependency allowed commands limit mock_outputs without outputs block",
			dependent: `dependency "vpc" {
  config_path                             = "../vpc"
  mock_outputs                            = { id = "app-id", other = "app-other" }
  mock_outputs_allowed_terraform_commands = ["validate"]
}
` + readsVPCOutputs,
			inputs: map[string]any{"id": unknownOutput, "other": unknownOutput},
		},
		{
			name: "merge strategies keep mock values without state",
			unit: `outputs {
  mock_strategy {
    merge_with_state = "shallow"
  }

  output "id" {
    mock_value = "vpc-id"

    mock_strategy {
      merge_with_state = "deep_map_only"
    }
  }

  output "other" {
    mock_value = "vpc-other"
  }
}
`,
			dependent: `dependency "vpc" {
  config_path                            = "../vpc"
  mock_outputs_merge_strategy_with_state = "no_merge"
}
` + readsVPCOutputs,
			inputs: map[string]any{"id": "vpc-id", "other": "vpc-other"},
		},
		{
			name: "included mock_outputs",
			unit: vpcMockValues,
			dependentInclude: `dependency "vpc" {
  config_path  = "../vpc"
  mock_outputs = { id = "included-id" }
}
`,
			dependent: includesDependency + readsVPCOutputs,
			inputs:    map[string]any{"id": "included-id", "other": "vpc-other"},
		},
		{
			name: "shallow include replaces included mock_outputs",
			unit: vpcMockValues,
			dependentInclude: `dependency "vpc" {
  config_path  = "../vpc"
  mock_outputs = { id = "included-id", other = "included-other" }
}
`,
			dependent: includesDependency + `
dependency "vpc" {
  config_path  = "../vpc"
  mock_outputs = { id = "app-id" }
}
` + readsVPCOutputs,
			inputs: map[string]any{"id": "app-id", "other": "vpc-other"},
		},
		{
			name: "deep include merges mock_outputs by key",
			unit: vpcMockValues,
			dependentInclude: `dependency "vpc" {
  config_path  = "../vpc"
  mock_outputs = { id = "included-id", other = "included-other" }
}
`,
			dependent: includesDependencyDeep + `
dependency "vpc" {
  config_path  = "../vpc"
  mock_outputs = { id = "app-id" }
}
` + readsVPCOutputs,
			inputs: map[string]any{"id": "app-id", "other": "included-other"},
		},
		{
			name: "included allowed commands",
			unit: vpcMockValues,
			dependentInclude: `dependency "vpc" {
  config_path                             = "../vpc"
  mock_outputs_allowed_terraform_commands = ["validate"]
}
`,
			dependent: includesDependency + readsVPCOutputs,
			inputs:    map[string]any{"id": unknownOutput, "other": unknownOutput},
		},
		{
			name: "shallow include replaces included allowed commands",
			unit: vpcMockValues,
			dependentInclude: `dependency "vpc" {
  config_path                             = "../vpc"
  mock_outputs_allowed_terraform_commands = ["validate"]
}
`,
			dependent: includesDependency + `
dependency "vpc" {
  config_path = "../vpc"
}
` + readsVPCOutputs,
			inputs: map[string]any{"id": "vpc-id", "other": "vpc-other"},
		},
		{
			name: "deep include appends allowed commands",
			unit: vpcMockValues,
			dependentInclude: `dependency "vpc" {
  config_path                             = "../vpc"
  mock_outputs_allowed_terraform_commands = ["validate"]
}
`,
			dependent: includesDependencyDeep + `
dependency "vpc" {
  config_path                             = "../vpc"
  mock_outputs_allowed_terraform_commands = []
}
` + readsVPCOutputs,
			inputs: map[string]any{"id": unknownOutput, "other": unknownOutput},
		},
		{
			name: "deep include merge strategy keeps mock values without state",
			unit: vpcMockValues,
			dependentInclude: `dependency "vpc" {
  config_path                            = "../vpc"
  mock_outputs_merge_strategy_with_state = "shallow"
}
`,
			dependent: includesDependencyDeep + `
dependency "vpc" {
  config_path                            = "../vpc"
  mock_outputs_merge_strategy_with_state = "no_merge"
}
` + readsVPCOutputs,
			inputs: map[string]any{"id": "vpc-id", "other": "vpc-other"},
		},
		{
			name: "included outputs block",
			unitInclude: `outputs {
  output "id" {
    mock_value = "included-id"
  }

  output "other" {
    mock_value = "included-other"
  }
}
`,
			unit:      includesOutputs,
			dependent: `dependency "vpc" { config_path = "../vpc" }` + readsVPCOutputs,
			inputs:    map[string]any{"id": "included-id", "other": "included-other"},
		},
		{
			name: "shallow include replaces included outputs block",
			unitInclude: `outputs {
  mock_strategy {
    allowed_commands = ["validate"]
  }

  output "id" {
    mock_value = "included-id"
  }

  output "other" {
    mock_value = "included-other"
  }
}
`,
			unit:      includesOutputs + "\n" + vpcMockValues,
			dependent: `dependency "vpc" { config_path = "../vpc" }` + readsVPCOutputs,
			inputs:    map[string]any{"id": "vpc-id", "other": "vpc-other"},
		},
		{
			name: "deep include merges outputs by name",
			unitInclude: `outputs {
  output "id" {
    mock_value = "included-id"
  }

  output "other" {
    mock_value = "included-other"
  }
}
`,
			unit: includesOutputsDeep + `
outputs {
  output "id" {
    mock_value = "vpc-id"
  }
}
`,
			dependent: `dependency "vpc" { config_path = "../vpc" }` + readsVPCOutputs,
			inputs:    map[string]any{"id": "vpc-id", "other": "included-other"},
		},
		{
			name: "deep include replaces included output with its mock_strategy",
			unitInclude: `outputs {
  output "id" {
    mock_value = "included-id"

    mock_strategy {
      allowed_commands = ["validate"]
    }
  }

  output "other" {
    mock_value = "included-other"
  }
}
`,
			unit: includesOutputsDeep + `
outputs {
  output "id" {
    mock_value = "vpc-id"
  }
}
`,
			dependent: `dependency "vpc" { config_path = "../vpc" }` + readsVPCOutputs,
			inputs:    map[string]any{"id": "vpc-id", "other": "included-other"},
		},
		{
			name: "deep include keeps included outputs mock_strategy",
			unitInclude: `outputs {
  mock_strategy {
    allowed_commands = ["validate"]
  }
}
`,
			unit:      includesOutputsDeep + "\n" + vpcMockValues,
			dependent: `dependency "vpc" { config_path = "../vpc" }` + readsVPCOutputs,
			inputs:    map[string]any{"id": unknownOutput, "other": unknownOutput},
		},
		{
			name: "deep include overrides included outputs mock_strategy",
			unitInclude: `outputs {
  mock_strategy {
    allowed_commands = ["validate"]
  }
}
`,
			unit: includesOutputsDeep + `
outputs {
  mock_strategy {
    allowed_commands = []
  }

  output "id" {
    mock_value = "vpc-id"
  }

  output "other" {
    mock_value = "vpc-other"
  }
}
`,
			dependent: `dependency "vpc" { config_path = "../vpc" }` + readsVPCOutputs,
			inputs:    map[string]any{"id": "vpc-id", "other": "vpc-other"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			v := venv.MemVenv()
			rootDir := testutils.WorkDir(t, v)

			if tt.dependentInclude != "" {
				_, err := testutils.CreateFile(v, rootDir, "dependency.hcl", tt.dependentInclude)
				require.NoError(t, err)
			}

			if tt.unitInclude != "" {
				_, err := testutils.CreateFile(v, rootDir, "outputs.hcl", tt.unitInclude)
				require.NoError(t, err)
			}

			_, err := testutils.CreateFile(v, filepath.Join(rootDir, "vpc"), "terragrunt.hcl", tt.unit)
			require.NoError(t, err)

			cfg, diags := tg.ParseTerragruntBuffer(
				t.Context(),
				testutils.NewTestLogger(t),
				v,
				venv.Policy{},
				filepath.Join(rootDir, "app", "terragrunt.hcl"),
				tt.dependent,
			)

			assert.Empty(t, diags)
			require.NotNil(t, cfg)
			assert.Equal(t, tt.inputs, cfg.Inputs)
		})
	}
}
