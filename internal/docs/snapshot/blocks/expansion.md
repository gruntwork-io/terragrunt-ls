## Attributes

### `for_each`

A set, map, or object to iterate over. Each element produces one instance, and the block body reads the element as `each.key` and `each.value`. Set either `for_each` or `count`, not both.

- **Type:** `any`
- **Required:** No

```hcl
# terragrunt.stack.hcl

unit "app" {
  expansion {
    for_each = toset(["web", "api"])
  }

  source = "../units/app"
  path   = "app/${each.key}"
}
```

### `count`

The number of instances to produce, a whole number of zero or more. The block body reads the instance's zero-based position as `count.index`. Set either `for_each` or `count`, not both.

- **Type:** `number`
- **Required:** No

```hcl
# terragrunt.hcl

dependency "shard" {
  expansion {
    count = 2
  }

  config_path = "../shard-${count.index}"
}
```

