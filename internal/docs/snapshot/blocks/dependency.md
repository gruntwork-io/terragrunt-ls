## Attributes

### `config_path`

The directory of the unit to read, relative to this unit's directory. A directory with a `terragrunt.stack.hcl` file reads every unit the stack generates. See [Depending on a stack](/reference/hcl/blocks/dependency#depending-on-a-stack). Setting it to a file is deprecated. See the [`dependency-config-path-file`](/reference/strict-controls/active#dependency-config-path-file) strict control.

- **Type:** `string`
- **Required:** Yes

```hcl
# terragrunt.hcl

dependency "vpc" {
  config_path = "../vpc"
}
```

### `enabled`

When `false`, Terragrunt ignores the block. The unit doesn't wait for the dependency in a run queue, and `dependency.<name>.outputs` doesn't exist.

- **Type:** `bool`
- **Required:** No
- **Default:** `true`

```hcl
# terragrunt.hcl

feature "use_cache" {
  default = false
}

dependency "cache" {
  config_path = "../cache"
  enabled     = feature.use_cache.value
}
```

### `skip_outputs`

When `true`, Terragrunt doesn't read the dependency's outputs, and `dependency.<name>.outputs` is `mock_outputs`. Without `mock_outputs`, `dependency.<name>.outputs` doesn't exist. The unit still waits for the dependency in a run queue.

- **Type:** `bool`
- **Required:** No
- **Default:** `false`

```hcl
# terragrunt.hcl

dependency "vpc" {
  config_path  = "../vpc"
  skip_outputs = true

  mock_outputs = {
    vpc_id = "vpc-mock"
  }
}
```

### `mock_outputs`

Outputs to use when the dependency has none, e.g. before its first `apply`, so this unit can run `plan`.

- **Type:** `map(any)`
- **Required:** No

```hcl
# terragrunt.hcl

dependency "vpc" {
  config_path = "../vpc"

  mock_outputs = {
    vpc_id = "vpc-mock"
  }
}
```

### `mock_outputs_allowed_terraform_commands`

The commands that can use `mock_outputs`, e.g. `["validate", "plan"]`. When it's unset, every command can. Any other command gets no mock values, so `apply` can't run with them.

- **Type:** `list(string)`
- **Required:** No

```hcl
# terragrunt.hcl

dependency "vpc" {
  config_path = "../vpc"

  mock_outputs_allowed_terraform_commands = ["validate", "plan"]
  mock_outputs = {
    vpc_id = "vpc-mock"
  }
}
```

### `mock_outputs_merge_strategy_with_state`

How `mock_outputs` fill in outputs the dependency doesn't have. `no_merge` uses the dependency's outputs as they are, and uses `mock_outputs` only when it has none. `shallow` adds a top-level output that only `mock_outputs` has. `deep_map_only` also adds the missing keys of map outputs. Lists don't merge.

- **Type:** `string`
- **Required:** No
- **Default:** `"no_merge"`

```hcl
# terragrunt.hcl

dependency "vpc" {
  config_path = "../vpc"

  mock_outputs_merge_strategy_with_state = "shallow"
  mock_outputs = {
    new_output = "mock"
  }
}
```

### `mock_outputs_merge_with_state`

Deprecated. Use `mock_outputs_merge_strategy_with_state`. `true` works like `mock_outputs_merge_strategy_with_state = "shallow"`.

- **Type:** `bool`
- **Required:** No
- **Default:** `false`

```hcl
# terragrunt.hcl

dependency "vpc" {
  config_path = "../vpc"

  mock_outputs_merge_with_state = true
  mock_outputs = {
    new_output = "mock"
  }
}
```

