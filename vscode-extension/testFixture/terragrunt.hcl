locals {
  greeting = "hello"
}

inputs = {
  greeting = local.greeting
  unit_dir = path.unit
  name     = values.name
}

values {
  value "name" {
    type        = string
    description = "The name of the service."
  }
}
