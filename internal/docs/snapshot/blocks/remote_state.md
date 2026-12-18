## Attributes

### `backend`

The [backend](https://opentofu.org/docs/language/settings/backends/configuration/#available-backends) to store state in, e.g. `s3`, `gcs`, or `azurerm`.

- **Type:** `string`
- **Required:** Yes

```hcl
# terragrunt.hcl

remote_state {
  backend = "s3"
  config = {
    bucket = "my-tofu-state"
    key    = "vpc/tofu.tfstate"
    region = "us-east-1"
  }
}
```

### `config`

The backend's configuration. Terragrunt passes it to the OpenTofu/Terraform `backend` block, except for the keys Terragrunt uses to create the backend's storage. See [Backend config keys](/reference/hcl/blocks/remote_state#backend-config-keys).

- **Type:** `map(any)`
- **Required:** Yes

```hcl
# terragrunt.hcl

remote_state {
  backend = "s3"
  config = {
    bucket       = "my-tofu-state"
    key          = "${path_relative_to_include()}/tofu.tfstate"
    region       = "us-east-1"
    encrypt      = true
    use_lockfile = true
  }
}
```

### `generate`

Writes the backend configuration to a `.tf` file, so the module needs no `backend` block of its own. `path` is the file to write, relative to the directory Terragrunt runs OpenTofu/Terraform in. `if_exists` sets what happens when the file exists: `overwrite`, `overwrite_terragrunt` to overwrite only a file Terragrunt generated and fail otherwise, `skip`, or `error`.


- **Type:** `object({path = string, if_exists = string})`
- **Required:** No

```hcl
# terragrunt.hcl

remote_state {
  backend = "s3"
  config = {
    bucket = "my-tofu-state"
    key    = "vpc/tofu.tfstate"
    region = "us-east-1"
  }

  generate = {
    path      = "backend.tf"
    if_exists = "overwrite_terragrunt"
  }
}
```

### `disable_init`

Stops Terragrunt from creating or updating the backend's storage, e.g. an S3 bucket. OpenTofu/Terraform still initializes the backend, and `generate` still writes the backend configuration. Terragrunt can create storage for the `s3`, `gcs`, and `azurerm` backends. See [Backend bootstrapping](/reference/hcl/blocks/remote_state#backend-bootstrapping).

- **Type:** `bool`
- **Required:** No
- **Default:** `false`

```hcl
# terragrunt.hcl

remote_state {
  backend = "s3"
  config = {
    bucket = "my-tofu-state"
    key    = "vpc/tofu.tfstate"
    region = "us-east-1"
  }

  disable_init = true
}
```

### `disable_dependency_optimization`

Turns off Terragrunt's optimized fetching of [`dependency`](/reference/hcl/blocks/dependency) outputs for units with this `remote_state` block.

- **Type:** `bool`
- **Required:** No
- **Default:** `false`

```hcl
# terragrunt.hcl

remote_state {
  backend = "s3"
  config = {
    bucket = "my-tofu-state"
    key    = "vpc/tofu.tfstate"
    region = "us-east-1"
  }

  disable_dependency_optimization = true
}
```

### `encryption`

State and plan encryption for OpenTofu. Its `key_provider` key names an OpenTofu [key provider](https://opentofu.org/docs/language/state/encryption/#key-providers), and the other keys configure it. See [Encrypting state](/reference/hcl/blocks/remote_state#encrypting-state).

- **Type:** `map(any)`
- **Required:** No

```hcl
# terragrunt.hcl

remote_state {
  backend = "s3"
  config = {
    bucket = "my-tofu-state"
    key    = "vpc/tofu.tfstate"
    region = "us-east-1"
  }

  encryption = {
    key_provider = "pbkdf2"
    passphrase   = get_env("PBKDF2_PASSPHRASE")
  }
}
```

