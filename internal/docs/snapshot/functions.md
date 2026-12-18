# Functions

> Learn about the built-in functions available in Terragrunt.

Terragrunt allows you to use built-in functions anywhere in `terragrunt.hcl`, just like OpenTofu/Terraform!

## OpenTofu/Terraform built-in functions

All [OpenTofu built-in functions](https://opentofu.org/docs/language/functions/) through OpenTofu 1.13 are supported in Terragrunt config files:

```hcl title="terragrunt.hcl"
terraform {
  source = "../modules/${basename(get_terragrunt_dir())}"
}

inputs = {
  name        = trimspace("   my-app     ")
  environment = join("-", ["prod", "eu"])
  state_path  = format("%s/tofu.tfstate", path_relative_to_include())
}
```

Note: Any `file*` functions (`file`, `fileexists`, `filebase64`, etc.) are relative to the directory containing the `terragrunt.hcl` file they're used in.

Given the following structure:

* terragrunt

  * common.tfvars

  * assets

    * mysql

      * assets.txt

  * terragrunt.hcl

Then `assets.txt` could be read with the following function call:

```hcl
file("assets/mysql/assets.txt")
```

**Note:**

These functions are `internal` to the OpenTofu codebase, so Terragrunt keeps its own copy of their implementations and follows OpenTofu releases.

Terragrunt provides functions of its own for problems specific to Terragrunt, e.g. executing arbitrary shell commands with [run_cmd](/reference/hcl/functions/run_cmd) in whatever language you like.

If there is a specific function you would like to see supported directly in Terragrunt, please [open an issue](https://github.com/gruntwork-io/terragrunt/issues) requesting it. Make sure to include the use case you have in mind so we can understand the problem you are trying to solve, and why existing Terragrunt functions are not sufficient.

## Terragrunt functions

[constraint_check](/reference/hcl/functions/constraint_check/)Returns whether a version satisfies a version constraint.

[find_in_parent_folders](/reference/hcl/functions/find_in_parent_folders/)Returns the absolute path of the nearest file or directory with a given name in a folder above the configuration.

[get_aws_account_alias](/reference/hcl/functions/get_aws_account_alias/)Returns the alias of the AWS account that Terragrunt's credentials belong to.

[get_aws_account_id](/reference/hcl/functions/get_aws_account_id/)Returns the ID of the AWS account that Terragrunt's credentials belong to.

[get_aws_caller_identity_arn](/reference/hcl/functions/get_aws_caller_identity_arn/)Returns the ARN of the AWS identity behind Terragrunt's credentials.

[get_aws_caller_identity_user_id](/reference/hcl/functions/get_aws_caller_identity_user_id/)Returns the unique ID of the AWS identity behind Terragrunt's credentials.

[get_default_retryable_errors](/reference/hcl/functions/get_default_retryable_errors/)Returns Terragrunt's built-in patterns for transient OpenTofu/Terraform errors.

[get_env](/reference/hcl/functions/get_env/)Returns the value of an environment variable.

[get_original_terragrunt_dir](/reference/hcl/functions/get_original_terragrunt_dir/)Returns the absolute path of the directory of the unit or stack file that Terragrunt is parsing.

[get_parent_terragrunt_dir](/reference/hcl/functions/get_parent_terragrunt_dir/)Returns the absolute path of an included file's directory.

[get_path_from_repo_root](/reference/hcl/functions/get_path_from_repo_root/)Returns the path from the root of the Git repository to the unit's directory.

[get_path_to_repo_root](/reference/hcl/functions/get_path_to_repo_root/)Returns the relative path from the unit's directory to the root of the Git repository, e.g. \`../..\`.

[get_platform](/reference/hcl/functions/get_platform/)Returns the operating system Terragrunt runs on, e.g. \`linux\`.

[get_repo_root](/reference/hcl/functions/get_repo_root/)Returns the absolute path of the root of the Git repository.

[get_terraform_cli_args](/reference/hcl/functions/get_terraform_cli_args/)Returns the OpenTofu/Terraform command Terragrunt is running and its arguments.

[get_terraform_command](/reference/hcl/functions/get_terraform_command/)Returns the OpenTofu/Terraform command Terragrunt is running, e.g. \`plan\`.

[get_terraform_commands_that_need_input](/reference/hcl/functions/get_terraform_commands_that_need_input/)Returns the OpenTofu/Terraform commands that accept \`-input\`.

[get_terraform_commands_that_need_locking](/reference/hcl/functions/get_terraform_commands_that_need_locking/)Returns the OpenTofu/Terraform commands that accept \`-lock-timeout\`.

[get_terraform_commands_that_need_parallelism](/reference/hcl/functions/get_terraform_commands_that_need_parallelism/)Returns the OpenTofu/Terraform commands that accept \`-parallelism\`.

[get_terraform_commands_that_need_vars](/reference/hcl/functions/get_terraform_commands_that_need_vars/)Returns the OpenTofu/Terraform commands that accept \`-var\` and \`-var-file\`.

[get_terragrunt_dir](/reference/hcl/functions/get_terragrunt_dir/)Returns the absolute path of the directory of the unit or stack file.

[get_terragrunt_source_cli_flag](/reference/hcl/functions/get_terragrunt_source_cli_flag/)Returns the value of the \`--source\` flag, or an empty string when it is not set.

[get_working_dir](/reference/hcl/functions/get_working_dir/)Returns the absolute path of the directory where Terragrunt runs OpenTofu/Terraform for the unit.

[mark_as_read](/reference/hcl/functions/mark_as_read/)Records a file as read by the unit and returns the path unchanged.

[mark_glob_as_read](/reference/hcl/functions/mark_glob_as_read/)Records every file that matches a glob as read by the unit and returns their absolute paths.

[path_relative_from_include](/reference/hcl/functions/path_relative_from_include/)Returns the path from the unit's directory to an included file's directory.

[path_relative_to_include](/reference/hcl/functions/path_relative_to_include/)Returns the path from an included file's directory to the unit's directory.

[read_terragrunt_config](/reference/hcl/functions/read_terragrunt_config/)Parses a Terragrunt configuration file and returns its blocks and attributes.

[read_tfvars_file](/reference/hcl/functions/read_tfvars_file/)Returns the variables in a \`.tfvars\` or \`.tfvars.json\` file, encoded as JSON.

[run_cmd](/reference/hcl/functions/run_cmd/)Runs a command and returns its stdout.

[sops_decrypt_file](/reference/hcl/functions/sops_decrypt_file/)Returns the decrypted content of a file encrypted with SOPS.

[base64gzip_compat](/reference/hcl/functions/base64gzip_compat/)Returns the value \`base64gzip\` returned in Terragrunt v1.1.3 and earlier.

[deep_merge](/reference/hcl/functions/deep_merge/)Merges maps and objects, including nested ones, into one object.

[from_slash](/reference/hcl/functions/from_slash/)Replaces each forward slash with the path separator of the operating system.

[to_slash](/reference/hcl/functions/to_slash/)Replaces each path separator of the operating system with a forward slash.
