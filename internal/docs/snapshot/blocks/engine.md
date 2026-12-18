## Attributes

### `source`

Where to get the engine, e.g. a GitHub repository, an HTTP(S) URL to a release archive, or a local absolute path.

- **Type:** `string`
- **Required:** Yes

```hcl
# terragrunt.hcl

engine {
  source  = "github.com/gruntwork-io/terragrunt-engine-opentofu"
  version = "v0.2.0"
}
```

### `version`

The release of a GitHub `source` to download. Without it, Terragrunt downloads the latest release.

- **Type:** `string`
- **Required:** No

```hcl
# terragrunt.hcl

engine {
  source  = "github.com/gruntwork-io/terragrunt-engine-opentofu"
  version = "v0.2.0"
}
```

### `type`

The engine type. `rpc` is the only type.

- **Type:** `string`
- **Required:** No
- **Default:** `"rpc"`

```hcl
# terragrunt.hcl

engine {
  source = "github.com/gruntwork-io/terragrunt-engine-opentofu"
  type   = "rpc"
}
```

### `meta`

Settings for the engine, e.g. a tool version or connection details. Each engine defines the keys it reads.

- **Type:** `map(any)`
- **Required:** No

```hcl
# terragrunt.hcl

engine {
  source = "github.com/gruntwork-io/terragrunt-engine-opentofu"

  meta = {
    key_1 = ["value1", "value2"]
    key_2 = "1.6.0"
  }
}
```

