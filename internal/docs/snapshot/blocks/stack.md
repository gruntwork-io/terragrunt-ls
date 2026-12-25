## Attributes

### `source`

Where to fetch the stack's `terragrunt.stack.hcl` file from, in the same syntax as the `source` attribute of the [`terraform`](/reference/hcl/blocks/terraform/) block. The [`--source-map`](/reference/cli/commands/run#source-map) flag can replace it.

- **Type:** `string`
- **Required:** Yes

```hcl
# terragrunt.stack.hcl

stack "web" {
  source = "git::https://github.com/acme/stacks.git//web?ref=v1.0.0"
  path   = "web"
}
```

### `path`

The directory to generate the stack in, relative to the parent stack's `.terragrunt-stack` directory. Each stack in a stack file needs its own path. Terragrunt rejects an absolute path and a path that leaves the stack directory.

- **Type:** `string`
- **Required:** Yes

```hcl
# terragrunt.stack.hcl

stack "dev" {
  source = "../catalog/stacks/environment"
  path   = "environments/dev"
}
```

### `values`

Values to write to a `terragrunt.values.hcl` file next to the generated `terragrunt.stack.hcl` file. The nested stack file reads each one as `values.<name>`. A `terragrunt.values.hcl` file in the stack's source supplies the values when the block sets none, and `values` replaces it otherwise.

- **Type:** `map(any)`
- **Required:** No

```hcl
# terragrunt.stack.hcl

stack "dev" {
  source = "../catalog/stacks/environment"
  path   = "dev"

  values = {
    environment = "development"
    cidr        = "10.0.0.0/16"
  }
}
```

### `enabled`

When `false`, Terragrunt skips the stack during stack generation and leaves it out of [`terragrunt stack output`](/reference/cli/commands/stack/output). Changing it leaves the stack's address and path unchanged. See [`enabled` vs `expansion`](/reference/hcl/blocks/expansion#enabled-vs-expansion).

- **Type:** `bool`
- **Required:** No
- **Default:** `true`

```hcl
# terragrunt.stack.hcl

locals {
  deploy_staging = false
}

stack "staging" {
  source = "../catalog/stacks/environment"
  path   = "staging"

  enabled = local.deploy_staging
}
```

### `no_dot_terragrunt_stack`

Resolves `path` against the parent stack file's directory, so the stack is generated outside `.terragrunt-stack`. Use it to move existing units into a stack file without moving their directories or their state. See [Where the stack is generated](/reference/hcl/blocks/stack#where-the-stack-is-generated).

- **Type:** `bool`
- **Required:** No
- **Default:** `false`

```hcl
# terragrunt.stack.hcl

stack "prod" {
  source = "../catalog/stacks/environment"
  path   = "prod"

  no_dot_terragrunt_stack = true
}
```

### `no_validation`

Skips the check that the generated directory has a `terragrunt.stack.hcl` file at its root. Terragrunt also skips it for a stack with `no_dot_terragrunt_stack` set. The [`--no-stack-validate`](/reference/cli/commands/stack/generate) flag skips it for every unit and stack.

- **Type:** `bool`
- **Required:** No
- **Default:** `false`

```hcl
# terragrunt.stack.hcl

stack "legacy" {
  source = "../catalog/stacks/legacy"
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
# stacks/platform/terragrunt.stack.hcl

stack "service" {
  source = "../..//stacks/service"
  path   = "service"

  update_source_with_cas = true
}
```

### `mutable`

Makes the files Terragrunt copies from its content-addressable store into the stack's directory writable. Terragrunt writes them read-only by default, so an edit can't reach the shared store.

- **Type:** `bool`
- **Required:** No
- **Default:** `false`

```hcl
# terragrunt.stack.hcl

stack "service" {
  source = "git::https://github.com/acme/stacks.git//app?ref=v1.0.0"
  path   = "service"

  mutable = true
}
```

