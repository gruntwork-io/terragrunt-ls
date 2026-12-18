# Attributes

> Learn about terragrunt hcl attributes

Terragrunt HCL configuration uses [attributes](https://github.com/hashicorp/hcl/blob/main/hclsyntax/spec.md#attribute-definitions) when there are values that need to be defined for Terragrunt as a whole.

Think of attributes as the values used for Terragrunt configuration, such as the inputs to pass an orchestrated OpenTofu/Terraform binary, or the download directory to use.

## Unit attributes

[download_dir](/reference/hcl/attributes/download_dir/)Overrides the directory Terragrunt downloads OpenTofu/Terraform modules into.

[iam_assume_role_duration](/reference/hcl/attributes/iam_assume_role_duration/)Sets the STS session duration, in seconds, for the IAM role Terragrunt assumes.

[iam_assume_role_session_name](/reference/hcl/attributes/iam_assume_role_session_name/)Sets the STS session name for the IAM role Terragrunt assumes.

[iam_role](/reference/hcl/attributes/iam_role/)Sets the IAM role Terragrunt assumes before invoking OpenTofu/Terraform.

[iam_web_identity_token](/reference/hcl/attributes/iam_web_identity_token/)Sets the web identity token, or the path to it, for assuming iam_role with AssumeRoleWithWebIdentity.

[inputs](/reference/hcl/attributes/inputs/)Sets the input variables Terragrunt passes to OpenTofu/Terraform.

[prevent_destroy](/reference/hcl/attributes/prevent_destroy/)Stops the destroy and run --all destroy commands from destroying a unit's resources.

[terraform_binary](/reference/hcl/attributes/terraform_binary/)Overrides the OpenTofu/Terraform binary Terragrunt calls.

[terraform_version_constraint](/reference/hcl/attributes/terraform_version_constraint/)Sets the OpenTofu/Terraform versions a unit accepts.

[terragrunt_version_constraint](/reference/hcl/attributes/terragrunt_version_constraint/)Specifies which versions of the Terragrunt CLI can be used with your configuration.
