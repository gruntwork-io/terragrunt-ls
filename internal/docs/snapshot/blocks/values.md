## Blocks

### `value`

Declares one value. Declaring the same name twice is an error.

Labels:

- `name`: The name the unit or stack reads the value by, as `values.<name>`. It has to be a valid identifier.

Attributes:

- `type` (`type`, optional, default `any`): The type of the value, written as for an [OpenTofu variable](https://opentofu.org/docs/language/values/variables/#type-constraints), e.g. `map(string)` or `object({ size = optional(number, 1) })`. Write the type without quotes, since `"string"` is an error.
- `default` (`any`, optional): The value to use when nothing sets it, or when it is set to `null` and `nullable` is `false`. Without a default, the value is required. A `null` default needs `nullable = true`. The default has to be a constant, so it can't read `local`, `values`, or `dependency`, or call a function.
- `description` (`string`, optional): Describes the value for readers of the config.
- `nullable` (`bool`, optional, default `false`): When `true`, a `null` value stays `null`. Otherwise Terragrunt replaces `null` with the `default`, and reports an error for a value without one.

```hcl
# terragrunt.hcl

values {
  value "tags" {
    type        = map(string)
    default     = {}
    description = "Tags to add to every resource."
  }
}
```

### `validation`

Goes inside a `value` block and rejects a value that fails its `condition`. A `value` block can have more than one, and the value has to pass each. The `default` has to pass them too.

Attributes:

- `condition` (`bool`, required): Returns `true` for a valid value. It has to read the value as `values.<name>`, and can't read another value, `local`, or `dependency`.

  It can call the [OpenTofu built-in functions](/reference/hcl/functions/#opentofuterraform-built-in-functions) except these:

  - [`abspath()`](https://opentofu.org/docs/language/functions/abspath/)
  - [`file()`](https://opentofu.org/docs/language/functions/file/)
  - [`filebase64()`](https://opentofu.org/docs/language/functions/filebase64/)
  - [`filebase64sha256()`](https://opentofu.org/docs/language/functions/filebase64sha256/)
  - [`filebase64sha512()`](https://opentofu.org/docs/language/functions/filebase64sha512/)
  - [`fileexists()`](https://opentofu.org/docs/language/functions/fileexists/)
  - [`filemd5()`](https://opentofu.org/docs/language/functions/filemd5/)
  - [`fileset()`](https://opentofu.org/docs/language/functions/fileset/)
  - [`filesha1()`](https://opentofu.org/docs/language/functions/filesha1/)
  - [`filesha256()`](https://opentofu.org/docs/language/functions/filesha256/)
  - [`filesha512()`](https://opentofu.org/docs/language/functions/filesha512/)
  - [`pathexpand()`](https://opentofu.org/docs/language/functions/pathexpand/)
  - [`templatefile()`](https://opentofu.org/docs/language/functions/templatefile/)

  It can't call Terragrunt functions, such as `get_env()`.
- `error_message` (`string`, required): The message Terragrunt reports when `condition` returns `false`. It can read the value and call functions the same way `condition` can. If it reads a sensitive value, e.g. one from `sensitive()`, Terragrunt reports that the value failed without showing the message.

```hcl
# terragrunt.hcl

values {
  value "name" {
    type = string

    validation {
      condition     = can(regex("^[a-z-]+$", values.name))
      error_message = "The name must be lowercase letters and dashes, not \"${values.name}\"."
    }
  }
}
```

