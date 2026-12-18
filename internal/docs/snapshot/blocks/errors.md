## Blocks

### `retry`

Runs the command again when its error matches one of `retryable_errors`. [`--no-auto-retry`](/reference/cli/commands/run#no-auto-retry) turns off retries for a run.

Labels:

- `name`: Names the rule. Terragrunt logs it with each retry.

Attributes:

- `retryable_errors` (`list(string)`, required): Regular expressions for the errors to retry. A pattern that starts with `!` keeps a matching error from being retried. See [Matching errors](/reference/hcl/blocks/errors#matching-errors).
- `max_attempts` (`number`, required): How many times to run the command in total, the first run included, e.g. `3` for up to two retries. It must be at least `1`.
- `sleep_interval_sec` (`number`, required): Seconds to wait between attempts.

```hcl
# terragrunt.hcl

errors {
  retry "transient_errors" {
    retryable_errors   = ["Error: transient"]
    max_attempts       = 5
    sleep_interval_sec = 10
  }
}
```

### `ignore`

Treats a matching error as success. Terragrunt logs a warning with `message` and carries on.

Labels:

- `name`: Names the rule.

Attributes:

- `ignorable_errors` (`list(string)`, required): Regular expressions for the errors to ignore. A pattern that starts with `!` keeps a matching error from being ignored. See [Matching errors](/reference/hcl/blocks/errors#matching-errors).
- `message` (`string`, optional): The warning Terragrunt logs when it ignores an error.
- `signals` (`map(any)`, optional): Values Terragrunt writes as JSON to `error-signals.json` in the unit's directory when it ignores an error. See [Error signals](/reference/hcl/blocks/errors#error-signals).

```hcl
# terragrunt.hcl

errors {
  ignore "known_safe_errors" {
    ignorable_errors = [
      "Error: safe-to-ignore",
      "!Error: critical",
    ]
    message = "Ignoring safe-to-ignore errors"
    signals = {
      safe_to_revert = true
    }
  }
}
```

