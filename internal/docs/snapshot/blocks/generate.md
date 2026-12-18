## Attributes

### `path`

The file to write. A relative path resolves against the directory where Terragrunt runs OpenTofu/Terraform.

- **Type:** `string`
- **Required:** Yes

```hcl
# terragrunt.hcl

generate "provider" {
  path      = "provider.tf"
  if_exists = "overwrite_terragrunt"
  contents  = <<EOF
provider "aws" {
  region = "us-east-1"
}
EOF
}
```

### `if_exists`

What to do when a file exists at `path`. `overwrite` replaces it, `overwrite_terragrunt` replaces it only if Terragrunt generated it and fails otherwise, `skip` leaves it as it is, and `error` fails.

- **Type:** `string`
- **Required:** Yes

```hcl
# terragrunt.hcl

generate "provider" {
  path      = "provider.tf"
  if_exists = "skip"
  contents  = file("provider.tf.tpl")
}
```

### `contents`

The contents of the file.

- **Type:** `string`
- **Required:** Yes

```hcl
# terragrunt.hcl

generate "versions" {
  path      = "versions.tf"
  if_exists = "overwrite_terragrunt"
  contents  = <<EOF
terraform {
  required_version = ">= 1.8"
}
EOF
}
```

### `disable`

Turns off the block, so Terragrunt doesn't write the file. `if_disabled` sets what happens to a file already at `path`.

- **Type:** `bool`
- **Required:** No
- **Default:** `false`

```hcl
# terragrunt.hcl

generate "provider" {
  path      = "provider.tf"
  if_exists = "overwrite_terragrunt"
  disable   = get_env("SKIP_PROVIDER", "false") == "true"
  contents  = file("provider.tf.tpl")
}
```

### `if_disabled`

What to do with a file at `path` when `disable` is `true`. `remove` deletes it, `remove_terragrunt` deletes it only if Terragrunt generated it and fails otherwise, and `skip` leaves it.

- **Type:** `string`
- **Required:** No
- **Default:** `"skip"`

```hcl
# terragrunt.hcl

generate "provider" {
  path        = "provider.tf"
  if_exists   = "overwrite_terragrunt"
  disable     = true
  if_disabled = "remove_terragrunt"
  contents    = ""
}
```

### `comment_prefix`

The comment syntax for the signature line Terragrunt writes at the top of the file, which `overwrite_terragrunt` and `remove_terragrunt` look for. Set it for a file type that doesn't use `#` comments.

- **Type:** `string`
- **Required:** No
- **Default:** `"# "`

```hcl
# terragrunt.hcl

generate "config" {
  path           = "config.js"
  if_exists      = "overwrite_terragrunt"
  comment_prefix = "// "
  contents       = "module.exports = {};"
}
```

### `disable_signature`

Leaves out the signature line, e.g. for a file format with no comment syntax. Without the signature, `overwrite_terragrunt` and `remove_terragrunt` can't tell that Terragrunt generated the file.

- **Type:** `bool`
- **Required:** No
- **Default:** `false`

```hcl
# terragrunt.hcl

generate "settings" {
  path              = "settings.json"
  if_exists         = "overwrite"
  disable_signature = true
  contents          = jsonencode({ region = "us-east-1" })
}
```

### `hcl_fmt`

Whether to format the file as HCL. When unset, Terragrunt formats files ending in `.tf`, `.tofu`, or `.hcl`. `true` formats the file whatever its name, and `false` writes the contents unchanged.

- **Type:** `bool`
- **Required:** No

```hcl
# terragrunt.hcl

generate "provider" {
  path      = "provider.tf"
  if_exists = "overwrite_terragrunt"
  hcl_fmt   = false
  contents  = file("provider.tf.tpl")
}
```

### `mutable`

Writes an ordinary writable file. Otherwise Terragrunt stores the contents in the [content-addressable store (CAS)](/features/caching/cas), and the file at `path` is a read-only link to the stored copy, shared by every unit that generates the same contents. Set it when something edits the file in place, e.g. a hook. With `--no-cas`, Terragrunt writes ordinary files and `mutable` has no effect.

- **Type:** `bool`
- **Required:** No
- **Default:** `false`

```hcl
# terragrunt.hcl

generate "provider" {
  path      = "provider.tf"
  if_exists = "overwrite_terragrunt"
  mutable   = true
  contents  = file("provider.tf.tpl")
}
```

