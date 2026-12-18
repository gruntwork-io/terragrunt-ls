## Attributes

### `source`

Where to fetch the unit's configuration from, in the same syntax as the `source` attribute of the [`terraform`](/reference/hcl/blocks/terraform/) block. The [`--source-map`](/reference/cli/commands/run#source-map) flag can replace it.

- **Type:** `string`
- **Required:** Yes

```hcl
# terragrunt.stack.hcl

unit "vpc" {
  source = "git::https://github.com/acme/units.git//vpc?ref=v1.0.0"
  path   = "vpc"
}
```

### `path`

The directory to generate the unit in, relative to the stack's `.terragrunt-stack` directory. Each unit in a stack file needs its own path. Terragrunt rejects an absolute path and a path that leaves the stack directory.

- **Type:** `string`
- **Required:** Yes

```hcl
# terragrunt.stack.hcl

unit "vpc" {
  source = "../catalog/units/vpc"
  path   = "networking/vpc"
}
```

### `values`

Values to write to a `terragrunt.values.hcl` file next to the unit's `terragrunt.hcl` file. The unit reads each one as `values.<name>`. A `terragrunt.values.hcl` file in the unit's source supplies the values when the block sets none, and `values` replaces it otherwise.

- **Type:** `map(any)`
- **Required:** No

```hcl
# terragrunt.stack.hcl

unit "vpc" {
  source = "../catalog/units/vpc"
  path   = "vpc"

  values = {
    vpc_name = "main"
    cidr     = "10.0.0.0/16"
  }
}
```

### `enabled`

When `false`, Terragrunt skips the unit during stack generation and leaves it out of [`terragrunt stack output`](/reference/cli/commands/stack/output). Changing it leaves the unit's address and path unchanged. See [`enabled` vs `expansion`](/reference/hcl/blocks/expansion#enabled-vs-expansion).

- **Type:** `bool`
- **Required:** No
- **Default:** `true`

```hcl
# terragrunt.stack.hcl

locals {
  deploy_canary = false
}

unit "canary" {
  source = "../catalog/units/app"
  path   = "canary"

  enabled = local.deploy_canary
}
```

### `no_dot_terragrunt_stack`

Resolves `path` against the stack file's directory, so the unit is generated outside `.terragrunt-stack`. Use it to move existing units into a stack file without moving their directories or their state. See [Where the unit is generated](/reference/hcl/blocks/unit#where-the-unit-is-generated).

- **Type:** `bool`
- **Required:** No
- **Default:** `false`

```hcl
# terragrunt.stack.hcl

unit "rds" {
  source = "../catalog/units/rds"
  path   = "rds"

  no_dot_terragrunt_stack = true
}
```

### `no_validation`

Skips the check that the generated directory has a `terragrunt.hcl` file at its root. Terragrunt also skips it for a unit with `no_dot_terragrunt_stack` set. The [`--no-stack-validate`](/reference/cli/commands/stack/generate) flag skips it for every unit and stack.

- **Type:** `bool`
- **Required:** No
- **Default:** `false`

```hcl
# terragrunt.stack.hcl

unit "legacy" {
  source = "../catalog/units/legacy"
  path   = "legacy"

  no_validation = true
}
```

### `update_source_with_cas`

Lets a catalog's stack file give `source` as a path relative to the catalog. Terragrunt rewrites it to a reference into its content-addressable store. See [CAS integration](/features/stacks/explicit#cas-integration).

- **Type:** `bool`
- **Required:** No
- **Default:** `false`

```hcl
# stacks/service/terragrunt.stack.hcl

unit "service" {
  source = "../..//units/service"
  path   = "service"

  update_source_with_cas = true
}
```

### `mutable`

Makes the files Terragrunt copies from its content-addressable store into the unit's directory writable. Terragrunt writes them read-only by default, so an edit can't reach the shared store.

- **Type:** `bool`
- **Required:** No
- **Default:** `false`

```hcl
# terragrunt.stack.hcl

unit "service" {
  source = "git::https://github.com/acme/units.git//service?ref=v1.0.0"
  path   = "service"

  mutable = true
}
```

