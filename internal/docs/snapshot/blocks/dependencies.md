## Attributes

### `paths`

Paths to the units this unit depends on. Relative paths resolve against the unit's directory, even in a file the unit includes. A path to a stack directory adds every unit the stack generates. See [Depending on a stack](/reference/hcl/blocks/dependency#depending-on-a-stack).

- **Type:** `list(string)`
- **Required:** Yes

```hcl
# terragrunt.hcl

dependencies {
  paths = ["../vpc", "../rds"]
}
```

