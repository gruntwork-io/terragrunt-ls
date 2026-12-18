## Attributes

### `if`

Whether to exclude the unit. It's an expression, e.g. a [feature flag](/reference/hcl/blocks/feature), but it can't read `dependency` outputs, because Terragrunt evaluates it while building the run queue, before any dependency has run.

- **Type:** `bool`
- **Required:** Yes

```hcl
# terragrunt.hcl

feature "skip_unit" {
  default = false
}

exclude {
  if      = feature.skip_unit.value
  actions = ["all"]
}
```

### `actions`

The OpenTofu/Terraform commands to exclude the unit from, e.g. `plan` or `apply`. `all` matches every command, and `all_except_output` matches every command except `output`, so other units can still read this unit's outputs through `dependency` blocks.

- **Type:** `list(string)`
- **Required:** Yes

```hcl
# terragrunt.hcl

exclude {
  if      = true
  actions = ["all_except_output"]
}
```

### `no_run`

Also stops a single-unit command, e.g. `terragrunt run -- plan`, when `if` is `true` and `actions` matches the command. Without it, `exclude` only affects a run queue, e.g. `run --all`.

- **Type:** `bool`
- **Required:** No
- **Default:** `false`

```hcl
# terragrunt.hcl

exclude {
  if      = true
  no_run  = true
  actions = ["plan"]
}
```

### `exclude_dependencies`

Also leaves out the units this unit depends on.

- **Type:** `bool`
- **Required:** No
- **Default:** `false`

```hcl
# terragrunt.hcl

feature "is_dev_environment" {
  default = false
}

exclude {
  if                   = feature.is_dev_environment.value
  actions              = ["all"]
  exclude_dependencies = true
}
```

