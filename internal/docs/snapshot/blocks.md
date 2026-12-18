# Blocks

> Learn about Terragrunt HCL configuration blocks

Terragrunt HCL configuration uses [configuration blocks](https://github.com/hashicorp/hcl/blob/main/hclsyntax/spec.md#blocks) when there's a structural configuration that needs to be defined for Terragrunt.

Think of configuration blocks as a way to control different systems used by Terragrunt, whereas [attributes](/reference/hcl/attributes) are used to define values for those systems.

## Unit blocks

[catalog](/reference/hcl/blocks/catalog/)Configures the module catalogs that the catalog and scaffold commands read.

[dependencies](/reference/hcl/blocks/dependencies/)Lists the units that run before this one in a run queue, without reading their outputs.

[dependency](/reference/hcl/blocks/dependency/)Reads another unit's outputs, and runs that unit first in a run queue.

[errors](/reference/hcl/blocks/errors/)Retries or ignores errors from OpenTofu/Terraform commands and source downloads that match patterns you set.

[exclude](/reference/hcl/blocks/exclude/)Leaves the unit out of a run queue when a condition is true, for the commands you list.

[expansion](/reference/hcl/blocks/expansion/)Generates one instance of a dependency, unit, or stack block per element of a collection.

[feature](/reference/hcl/blocks/feature/)Declares a feature flag that the configuration reads as feature..value, with a default the --feature flag can override.

[generate](/reference/hcl/blocks/generate/)Writes a file into the directory where Terragrunt runs OpenTofu/Terraform, e.g. a provider configuration shared by many units.

[include](/reference/hcl/blocks/include/)Merges another Terragrunt configuration file into this one, e.g. a root.hcl that every unit shares.

[locals](/reference/hcl/blocks/locals/)Names values that the rest of the file reads as local..

[remote_state](/reference/hcl/blocks/remote_state/)Configures the OpenTofu/Terraform backend that stores a unit's state.

[terraform](/reference/hcl/blocks/terraform/)Configures where Terragrunt gets the OpenTofu/Terraform module and how it runs tofu or terraform.

[engine](/reference/hcl/blocks/engine/)Runs the unit's OpenTofu/Terraform commands through an IaC engine plugin.

[outputs](/reference/hcl/blocks/outputs/)Declares a unit's outputs and the mock values its dependents read before the unit is applied.

[values](/reference/hcl/blocks/values/)Declares the values a unit or stack accepts, each with an optional type, default, description, and \`nullable\` setting.

[variables](/reference/hcl/blocks/variables/)Sets OpenTofu/Terraform variables like the inputs attribute, and chooses how Terragrunt passes them.

## Stack blocks

[autoinclude](/reference/hcl/blocks/autoinclude/)Adds dependencies and other configuration to a unit or stack when Terragrunt generates it.

[expansion](/reference/hcl/blocks/expansion/)Generates one instance of a dependency, unit, or stack block per element of a collection.

[include](/reference/hcl/blocks/include/)Merges another Terragrunt configuration file into this one, e.g. a root.hcl that every unit shares.

[locals](/reference/hcl/blocks/locals/)Names values that the rest of the file reads as local..

[stack](/reference/hcl/blocks/stack/)Defines a nested stack that Terragrunt generates from a stack file.

[unit](/reference/hcl/blocks/unit/)Defines a unit that Terragrunt generates from a stack file.

[values](/reference/hcl/blocks/values/)Declares the values a unit or stack accepts, each with an optional type, default, description, and \`nullable\` setting.
