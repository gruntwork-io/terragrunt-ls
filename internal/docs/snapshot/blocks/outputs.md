## Blocks

### `mock_strategy`

Controls which commands may use the mock values and how they merge with state. In the `outputs` block, it applies to every output. In an `output` block, it applies to that output, and each attribute it sets overrides the same attribute of the `outputs` block.

Attributes:

- `allowed_commands` (`list(string)`, optional): The OpenTofu/Terraform commands that may use the mock values, e.g. `validate` and `plan`. When it is unset or empty, every command may use them. It works like `mock_outputs_allowed_terraform_commands` on a [`dependency`](/reference/hcl/blocks/dependency) block.
- `merge_with_state` (`string`, optional, default `no_merge`): How Terragrunt merges the outputs in the unit's state with the mock values. One of `no_merge`, `shallow`, or `deep_map_only`. It works like `mock_outputs_merge_strategy_with_state` on a `dependency` block.

```hcl
# vpc/terragrunt.hcl

outputs {
  mock_strategy {
    allowed_commands = ["validate", "plan"]
    merge_with_state = "shallow"
  }

  output "vpc_id" {
    mock_value = "vpc-mock-id"
  }
}
```

### `output`

Declares one output of the unit. Declaring the same name twice is an error.

Labels:

- `name`: The name of the output, as the unit's OpenTofu/Terraform module declares it.

Attributes:

- `mock_value` (`any`, optional): The value dependents read until the unit has a real one. It can use `local` values and functions. It cannot read a `dependency` output, because dependents read this block without resolving the unit's own dependencies. A dependency with `skip_outputs = true` reads the mock value too, for a command that may use the mock values.

```hcl
# vpc/terragrunt.hcl

outputs {
  output "vpc_id" {
    mock_value = "vpc-mock-id"
  }

  output "subnet_ids" {
    mock_value = ["subnet-mock-1", "subnet-mock-2"]
  }
}
```

