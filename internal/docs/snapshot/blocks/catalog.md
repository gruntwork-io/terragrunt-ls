## Attributes

### `urls`

URLs of module catalogs. Each is a local path or a remote URL, e.g. a GitHub repository. Relative paths resolve against the configuration file.

- **Type:** `list(string)`
- **Required:** Yes

```hcl
# root.hcl

catalog {
  urls = [
    "/Users/acme/modules",
    "github.com/acme/infrastructure-modules",
  ]
}
```

### `default_template`

Path to the [Boilerplate](https://github.com/gruntwork-io/boilerplate) template to scaffold with when a module has no `.boilerplate` directory of its own.

- **Type:** `string`
- **Required:** No

```hcl
# root.hcl

catalog {
  urls             = ["github.com/acme/infrastructure-modules"]
  default_template = "/Users/acme/templates/default"
}
```

### `no_shell`

Disables shell commands in Boilerplate templates during scaffolding. The `--no-shell` flag overrides it.

- **Type:** `bool`
- **Required:** No
- **Default:** `false`

```hcl
# root.hcl

catalog {
  urls     = ["github.com/acme/infrastructure-modules"]
  no_shell = true
}
```

### `no_hooks`

Disables hooks in Boilerplate templates during scaffolding. The `--no-hooks` flag overrides it.

- **Type:** `bool`
- **Required:** No
- **Default:** `false`

```hcl
# root.hcl

catalog {
  urls     = ["github.com/acme/infrastructure-modules"]
  no_hooks = true
}
```

