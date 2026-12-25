## Attributes

### `inputs`

A map of variable names to values, written the same way as the [`inputs`](/reference/hcl/attributes/inputs) attribute.

- **Type:** `map(any)`
- **Required:** Yes

```hcl
# terragrunt.hcl

variables {
  inputs = {
    vpc_id  = dependency.vpc.outputs.vpc_id
    subnets = local.subnets
  }
}
```

### `kind`

How Terragrunt passes the inputs. `env` sets `TF_VAR_` environment variables, as the `inputs` attribute does. `tfvar` writes a `terragrunt.auto.tfvars` file, and `json` writes a `terragrunt.auto.tfvars.json` file, in the directory where OpenTofu/Terraform runs.

- **Type:** `string`
- **Required:** No
- **Default:** `"env"`

```hcl
# terragrunt.hcl

variables {
  kind = "tfvar"

  inputs = {
    vpc_id = dependency.vpc.outputs.vpc_id
  }
}
```

### `nullable`

When `true`, a `null` value sets its variable to `null`. Otherwise Terragrunt drops `null` values, so the variable keeps its default.

- **Type:** `bool`
- **Required:** No
- **Default:** `false`

```hcl
# terragrunt.hcl

variables {
  nullable = true

  inputs = {
    instance_type = null
  }
}
```

### `validate`

When `true`, the run stops before OpenTofu/Terraform starts if the module doesn't declare every variable the block sets.

- **Type:** `bool`
- **Required:** No
- **Default:** `false`

```hcl
# terragrunt.hcl

variables {
  kind     = "tfvar"
  validate = true

  inputs = {
    vpc_id = dependency.vpc.outputs.vpc_id
  }
}
```

