## Attributes

### `default`

The flag's value when no `--feature` flag or `TG_FEATURE` environment variable sets it. It's an expression, so it can call a function, e.g. `run_cmd` to ask an external feature flag service.

- **Type:** `any`
- **Required:** Yes

```hcl
# terragrunt.hcl

feature "s3_version" {
  default = "v1.0.0"
}

terraform {
  source = "git::git@github.com:acme/infrastructure-modules.git//storage/s3?ref=${feature.s3_version.value}"
}
```

