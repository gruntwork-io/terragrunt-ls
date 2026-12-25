## Attributes

### `path`

The configuration file to include, often found with [`find_in_parent_folders`](/reference/hcl/functions/find_in_parent_folders). A relative path resolves against the directory of the file that declares the `include`.

- **Type:** `string`
- **Required:** Yes

```hcl
# terragrunt.hcl

include "root" {
  path = find_in_parent_folders("root.hcl")
}
```

### `expose`

Makes the included file's configuration readable as `include.<name>`, e.g. `include.root.locals.region` or `include.root.inputs`. It's not accepted in a `terragrunt.stack.hcl` file.

- **Type:** `bool`
- **Required:** No
- **Default:** `false`

```hcl
# terragrunt.hcl

include "root" {
  path   = find_in_parent_folders("root.hcl")
  expose = true
}

inputs = {
  region = include.root.locals.region
}
```

### `merge_strategy`

How to merge the included file into this one, `shallow`, `deep`, or `no_merge`. `no_merge` merges nothing, so with `expose = true` the unit only reads the file's values. See [Merge strategies](/reference/hcl/blocks/include#merge-strategies). It's not accepted in a `terragrunt.stack.hcl` file.

- **Type:** `string`
- **Required:** No
- **Default:** `"shallow"`

```hcl
# terragrunt.hcl

include "root" {
  path           = find_in_parent_folders("root.hcl")
  merge_strategy = "deep"
}
```

