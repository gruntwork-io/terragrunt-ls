# Contributing

Although this is a side project for the Terragrunt maintainers, you are still advised to review [Terragrunt contributing guidelines](https://terragrunt.gruntwork.io/docs/community/contributing/) before contributing to this project.

## Dependencies

To get started with development, you will want to install [mise](https://mise.jdx.dev/getting-started.html#_1-install-mise-cli), and then run the following command:

```bash
mise install
```

This will install all the necessary dependencies for the project. mise installs codespell with `pipx` or `uv`, so install one of them first. On Windows, `mise install` skips golangci-lint, Neovim, shellcheck, shfmt, markdownlint-cli2 and codespell, so run the code checks on Linux or macOS.

### Dependency updates

Dependabot opens one grouped pull request a week for each of Go modules, GitHub Actions, the VS Code extension (npm) and the Zed extension (cargo). A Terragrunt bump gets its own pull request, because it changes how the server parses files. Security updates still come one pull request per advisory.

## Building

To build the project, you can run the following command:

```bash
go build
```

This will build the project and create an executable `terragrunt-ls` in the root of the project.

## Testing

To run the tests for the project, you can run the following command:

```bash
go test ./...
```

This will run all the tests for the project.

The `Test` workflow runs `go test ./...` on Linux, macOS and Windows. The `Race Test` workflow runs `go test -race ./...` on Linux. Every other workflow, including every code check, runs on Linux only.

### Fuzzing

Packages that read client input have Go fuzz tests in `fuzz_test.go` files. `go test ./...` runs the seed inputs of each fuzz test as normal tests. The seeds include past crash inputs, so `go test ./...` fails if one of those crashes comes back.

To fuzz one test for a minute:

```bash
go test ./internal/rpc/ -run '^$' -fuzz '^FuzzSplit$' -fuzztime=60s
```

To fuzz every test in the module for 30 seconds each:

```bash
./.github/scripts/run-fuzz.sh
```

Set `FUZZ_TIME` to change the time per test, for example `FUZZ_TIME=2m`. A failing fuzz test does not stop the script. It runs the rest, then lists the failures and exits non-zero.

The `Fuzz` workflow runs the same script every day, on every push to `main`, and on demand. It keeps the generated corpus in the Actions cache between runs and starts a new corpus every week. Go replays the whole corpus before it fuzzes, and that replay counts toward `-fuzztime`, so a corpus that keeps growing would leave no time to fuzz. When a fuzz test fails, the workflow uploads the failing input as the `fuzz-failures` artifact.

To keep a failing input as a regression test, add it as an `f.Add` seed in that fuzz test. Put the seed and the fix in the same pull request, or `go test ./...` fails until the fix lands.

### End-to-end tests

The end-to-end tests in `test/e2e` open every `.hcl` file under `test/fixtures` of the Terragrunt module that `go.mod` pins, about 2,400 files, in Neovim and in Visual Studio Code with terragrunt-ls attached through this repository's plugin and extension. In each file, the editor hovers, goes to definitions, finds references, renames and completes at every identifier and string, completes after every `.`, and formats the file.

```bash
mise run test:e2e:neovim
mise run test:e2e:vscode
```

The tests check each file in two ways:

- Against its golden in `test/e2e/testdata/fixtures`, which records what the server told the user: diagnostics, and every response at every position that got one. Both editors share the goldens, so they must show the same thing.
- Against rules that hold for every file: no request fails, diagnostics arrive within 10 seconds except in the files listed in `slowToPublish`, no definition is the empty range at the cursor, every range fits the file it points into, a rename replaces the name it started from and only that name, and formatting gives what `hclwrite.Format` gives.

Bugs the tests find that are not fixed yet are listed in `knownIssues` in `test/e2e/e2e_test.go`. A listed file must still fail with its listed error, so the fix for a bug removes its entries.

When a change to the server, or a newer Terragrunt in `go.mod`, changes what users see, rewrite the goldens and review the diff:

```bash
mise run test:e2e:neovim -- -args -update
```

`-update` takes the goldens from one editor, so it fails when both tests run. Run the other editor's test afterwards to check that it agrees. Visual Studio Code runs the release that `vscode-extension/src/test/runSweep.ts` pins. Rewrite the goldens when you change it.

To run only some files, pass path prefixes, e.g. `-args -only include/,stacks/`. To split the files across machines, pass `-args -shard 1/4` through `-args -shard 4/4`. The `E2E` workflow runs Neovim in one job and Visual Studio Code in four shards.

The tests copy the fixtures into a new git repository, because `get_repo_root()` fails outside one. The editors run with a temporary home directory and no AWS settings, and the server runs with `--no-docs-fetch`, so the results don't depend on the machine or the network. Visual Studio Code runs under `xvfb-run` when it's installed. Without it, the test needs a display.

## Linting

To lint the project, you can run the following command:

```bash
golangci-lint run ./...
```

This will run the linter on the project. It also reports code that `goimports` or `golines` would reformat. To apply that formatting:

```bash
golangci-lint fmt ./...
```

## Static checks

The `Static Checks` workflow runs these mise tasks on every pull request:

```bash
mise run check:codespell
mise run check:go-fix
mise run check:go-mod-tidy
mise run check:markdownlint
mise run check:shellcheck
mise run check:shfmt
```

`check:go-fix`, `check:go-mod-tidy` and `check:shfmt` print the changes they want. Run `go fix ./...`, `go mod tidy` or `shfmt -w <file>` to apply them.

## Logging

The terragrunt-ls language server includes basic logging capabilities to help with development and debugging. The logging system is built on Go's structured logging (`slog`) package and provides multiple log levels and output formats.

### Configuration

Logging is configured using the `TG_LS_LOG` environment variable.

### Log Levels and Output Formats

#### File Logging

When `TG_LS_LOG` is set to a file path:

- **Format**: JSON structured logs
- **Level**: `TG_LS_LOG_LEVEL`, Info and above by default
- **Output**: Specified file

```bash
# Enable detailed file logging
export TG_LS_LOG=/tmp/terragrunt-ls.log
./terragrunt-ls
```

#### Console Logging

When `TG_LS_LOG` is not set:

- **Format**: Human-readable text, and JSON for the Terragrunt entries
- **Level**: `TG_LS_LOG_LEVEL`, Info and above by default
- **Output**: stderr

```bash
# Basic console logging
./terragrunt-ls
```

#### Log Levels

The log levels are the typical log levels you would expect.

- **Debug**: Detailed information for debugging.
- **Info**: General information about operations.
- **Warn**: Warning conditions that don't prevent operation.
- **Error**: Error conditions that may affect functionality.

Set the log level using the `TG_LS_LOG_LEVEL` environment variable. The level applies to file and console logging. Terragrunt writes its own log entries during a parse to the same output, at the same level. A level above Error, such as `ERROR+4`, disables all logs.

### Development Usage

For development and debugging, it's recommended to use file logging:

```bash
# Set up file logging
export TG_LS_LOG=/tmp/terragrunt-ls-debug.log

# Build and run the language server
go build && ./terragrunt-ls

# Monitor logs in real-time
tail -f /tmp/terragrunt-ls-debug.log
```

### Log Structure

The logger uses structured logging with key-value pairs for better searchability and parsing:

```go
// Example usage in code
logger.Debug("Processing completion request",
    "uri", documentURI,
    "position", position)

logger.Error("Failed to parse request",
    "error", err,
    "method", method)
```

### Integration with the Terragrunt logger

The terragrunt-ls language server integrates with Terragrunt's internal logging system when parsing Terragrunt configuration files. This ensures consistent logging behavior and allows Terragrunt's internal operations to be observed through the language server's logging infrastructure.

When parsing Terragrunt buffers (in `internal/tg/parse.go`), a Terragrunt logger is created that:

- **Shares the same output destination** as the terragrunt-ls logger.
- **Matches the log level** by converting the terragrunt-ls logger level to Terragrunt's log level.
- **Uses JSON formatting** for structured logging.

This integration means that logging for terragrunt-ls will also include Terragrunt's internal parsing and processing logs, providing a complete view of what's happening during Terragrunt configuration analysis.

## Installing

To install the project, you can run the following command:

```bash
go install
```

This will install the `terragrunt-ls` binary to your `$GOBIN`, which defaults to `$GOPATH/bin` see [GOPATH](https://go.dev/wiki/GOPATH) for more info.
