## Attributes

### `source`

Where to fetch the OpenTofu/Terraform module from. It takes the same syntax as an OpenTofu/Terraform [module source](https://opentofu.org/docs/language/modules/sources/), e.g. a local path or a Git URL with a `ref`, plus `tfr://` registry sources and `oci://` sources. Terragrunt downloads the whole repository, the part before `//`, so relative paths between modules in it keep working. See [Module sources](/reference/hcl/blocks/terraform#module-sources).

- **Type:** `string`
- **Required:** No

```hcl
# terragrunt.hcl

terraform {
  source = "git::https://github.com/acme/modules.git//vpc?ref=v1.0.0"
}
```

### `version`

A version constraint for a `tfr://` source, in the same syntax as the `version` argument of an OpenTofu/Terraform `module` block. Terragrunt downloads the highest published version that satisfies it. See [Version constraints](/reference/hcl/blocks/terraform#version-constraints).

- **Type:** `string`
- **Required:** No

```hcl
# terragrunt.hcl

terraform {
  source  = "tfr://registry.opentofu.org/terraform-aws-modules/vpc/aws"
  version = "~> 3.3"
}
```

### `include_in_copy`

Glob patterns for files to copy into the OpenTofu/Terraform working directory that Terragrunt would otherwise skip, e.g. hidden files such as `.python-version`. Patterns are relative to the source directory. With the [`symlinks`](/reference/experiments/active#symlinks) experiment, a pattern can name a symlinked directory, and Terragrunt copies the link target's contents. It skips a link that points back at a directory it's already copying, or at a parent of one, and logs a warning.

- **Type:** `list(string)`
- **Required:** No

```hcl
# terragrunt.hcl

terraform {
  source = "../modules/networking/vpc"

  include_in_copy = [
    ".security_group_rules.json",
    "*.yaml",
  ]
}
```

### `exclude_from_copy`

Glob patterns for files in the unit's directory that Terragrunt skips when it copies them into the OpenTofu/Terraform working directory. A file that matches both this and `include_in_copy` is skipped. To keep files from the module `source` out of the working directory, use a [`before_hook`](/reference/hcl/blocks/terraform#before_hook).

- **Type:** `list(string)`
- **Required:** No

```hcl
# terragrunt.hcl

terraform {
  source = "../modules/networking/vpc"

  exclude_from_copy = ["*.md"]
}
```

### `copy_terraform_lock_file`

Copies the `.terraform.lock.hcl` file from the OpenTofu/Terraform working directory back to the unit's directory. Set it to `false` to keep the lock file out of the unit's directory, e.g. when you don't commit it. See [Lock files](/features/units/lock-files).

- **Type:** `bool`
- **Required:** No
- **Default:** `true`

```hcl
# terragrunt.hcl

terraform {
  source = "../modules/networking/vpc"

  copy_terraform_lock_file = false
}
```

### `no_dot_terragrunt_cache`

Runs OpenTofu/Terraform in the unit's directory instead of a copy in `.terragrunt-cache`. Files a run creates stay in the unit's directory. Setting it with `source` or `--source` is an error.

- **Type:** `bool`
- **Required:** No
- **Default:** `false`

```hcl
# terragrunt.hcl

terraform {
  no_dot_terragrunt_cache = true
}
```

### `update_source_with_cas`

Lets a catalog's `terragrunt.hcl` give `source` as a path relative to the catalog. Terragrunt rewrites it to a reference into its content-addressable store. See [CAS integration](/features/stacks/explicit#cas-integration).

- **Type:** `bool`
- **Required:** No
- **Default:** `false`

```hcl
# units/service/terragrunt.hcl

terraform {
  source = "../..//modules/service"

  update_source_with_cas = true
}
```

### `mutable`

Makes the files Terragrunt copies from its [content-addressable store](/features/caching/cas) into `.terragrunt-cache` writable. Terragrunt writes them read-only by default, so an edit can't reach the shared store. It has no effect when Terragrunt fetches the source without the store, which already writes a separate, writable copy.

- **Type:** `bool`
- **Required:** No
- **Default:** `false`

```hcl
# terragrunt.hcl

terraform {
  source = "git::https://github.com/acme/modules.git//vpc?ref=v1.0.0"

  mutable = true
}
```

## Blocks

### `extra_arguments`

Passes extra CLI arguments, variable files, or environment variables to `tofu`/`terraform` for the commands you list. See [Extra arguments](/features/units/extra-arguments).

Labels:

- `name`: Names the set of arguments.

Attributes:

- `commands` (`list(string)`, required): The `tofu`/`terraform` commands to pass the arguments to, e.g. `["apply", "plan"]`.
- `arguments` (`list(string)`, optional): CLI arguments to pass.
- `env_vars` (`map(string)`, optional): Environment variables to set when Terragrunt calls `tofu`/`terraform`.
- `required_var_files` (`list(string)`, optional): Paths to `.tfvars` files, each passed as `-var-file=<path>`.
- `optional_var_files` (`list(string)`, optional): Like `required_var_files`, but Terragrunt skips a file that doesn't exist.

```hcl
# terragrunt.hcl

terraform {
  extra_arguments "retry_lock" {
    commands  = get_terraform_commands_that_need_locking()
    arguments = ["-lock-timeout=20m"]
  }

  extra_arguments "common_vars" {
    commands           = ["apply", "plan", "import", "refresh"]
    required_var_files = ["${get_parent_terragrunt_dir()}/common.tfvars"]
  }
}
```

### `before_hook`

Runs a command before `tofu`/`terraform` runs one of the commands you list. Hooks run in the order you declare them. See [Hooks](/features/units/hooks).

Labels:

- `name`: Names the hook in Terragrunt's log output.

Attributes:

- `commands` (`list(string)`, required): The `tofu`/`terraform` commands to run the hook before. It also takes the [hook commands](/reference/hcl/blocks/terraform#hook-commands) `init-from-module` and `init`.
- `execute` (`list(string)`, required): The command to run and its arguments, e.g. `["echo", "Foo"]` runs `echo Foo`.
- `working_dir` (`string`, optional): The directory to run the command in. Defaults to the directory Terragrunt runs OpenTofu/Terraform in, or the unit's directory for an `init-from-module` hook.
- `run_on_error` (`bool`, optional, default `false`): Runs the hook even when an earlier hook failed.
- `suppress_stdout` (`bool`, optional, default `false`): Hides the command's standard output, e.g. when a script parses OpenTofu/Terraform's output.
- `if` (`bool`, optional, default `true`): Skips the hook when `false`.

```hcl
# terragrunt.hcl

terraform {
  before_hook "fmt" {
    commands = ["apply", "plan"]
    execute  = ["tofu", "fmt", "-check"]
  }
}
```

### `after_hook`

Runs a command after `tofu`/`terraform` runs one of the commands you list. Hooks run in the order you declare them. See [Hooks](/features/units/hooks).

Labels:

- `name`: Names the hook in Terragrunt's log output.

Attributes:

- `commands` (`list(string)`, required): The `tofu`/`terraform` commands to run the hook after. It also takes the [hook commands](/reference/hcl/blocks/terraform#hook-commands) `terragrunt-read-config`, `init-from-module`, and `init`.
- `execute` (`list(string)`, required): The command to run and its arguments, e.g. `["echo", "Foo"]` runs `echo Foo`.
- `working_dir` (`string`, optional): The directory to run the command in. Defaults to the directory Terragrunt runs OpenTofu/Terraform in, or the unit's directory for a `terragrunt-read-config` or `init-from-module` hook.
- `run_on_error` (`bool`, optional, default `false`): Runs the hook even when an earlier hook or the `tofu`/`terraform` command failed.
- `suppress_stdout` (`bool`, optional, default `false`): Hides the command's standard output, e.g. when a script parses OpenTofu/Terraform's output.
- `if` (`bool`, optional, default `true`): Skips the hook when `false`.

```hcl
# terragrunt.hcl

terraform {
  after_hook "notify" {
    commands     = ["apply"]
    execute      = ["./scripts/notify.sh"]
    run_on_error = true
  }
}
```

### `error_hook`

Runs a command when `tofu`/`terraform` fails with an error that matches one of `on_errors`. Error hooks run after the before and after hooks.

Labels:

- `name`: Names the hook in Terragrunt's log output.

Attributes:

- `commands` (`list(string)`, required): The `tofu`/`terraform` commands whose errors trigger the hook. Use `init-from-module` to catch errors while Terragrunt downloads `source`.
- `execute` (`list(string)`, required): The command to run and its arguments.
- `on_errors` (`list(string)`, required): Regular expressions matched against the error message, e.g. `[".*"]` for any error.
- `working_dir` (`string`, optional): The directory to run the command in. Defaults to the directory Terragrunt runs OpenTofu/Terraform in.
- `suppress_stdout` (`bool`, optional, default `false`): Hides the command's standard output.

```hcl
# terragrunt.hcl

terraform {
  error_hook "download_failed" {
    commands  = ["init-from-module"]
    execute   = ["echo", "Source download failed"]
    on_errors = [".*"]
  }
}
```

