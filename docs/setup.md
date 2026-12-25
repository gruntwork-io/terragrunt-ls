# Setup

## Setting up build dependencies

To bootstrap your development environment, the most convenient method is to [install mise](https://mise.jdx.dev/installing-mise.html).

After installing `mise`, you can run the following command to install all necessary build dependencies for this project:

```bash
mise install
```

Alternatively, you can install the relevant dependencies manually by reading the [mise.toml](../mise.toml) file, and installing the dependencies listed there.

## Building the Language Server

To setup the language server in your editor, first install `terragrunt-ls` by running the following at the root of this repository:

```bash
go install
```

(In the future, this will be available as a precompiled binary for download)

Then follow the instructions below for your editor:

## Visual Studio Code

To install the Visual Studio Code extension, you can manually compile the extension locally, then install it from the `.vsix` file.

1. Navigate to the `vscode-extension` directory:

   ```bash
   cd vscode-extension
   ```

2. Ensure you have vsce (Visual Studio Code Extension CLI) & the typescript compiler installed. If you don't have it, you can install it globally using npm:

   ```bash
   npm install -g @vscode/vsce
   npm install -g typescript
   ```

3. Install local javascript packages

   ```bash
   npm install
   ```

4. Run the following command to package the extension:

   ```bash
   vsce package
   ```

5. This will create a `.vsix` file in the `vscode-extension` directory (e.g. `terragrunt-ls-0.0.1.vsix`). You can install this file directly as a Visual Studio Code extension, like so:

   ```bash
    code --install-extension terragrunt-ls-0.0.1.vsix
    ```

Installation from the Visual Studio Extensions Marketplace coming soon!

### Allowing capabilities in Visual Studio Code

To grant the capabilities described in [Allowing capabilities](#allowing-capabilities), set `terragrunt-ls.allow` and `terragrunt-ls.allowCmds` in your user settings:

```json
{
  "terragrunt-ls.allow": ["exec"],
  "terragrunt-ls.allowCmds": ["jq **"]
}
```

Visual Studio Code ignores both settings in a workspace's `.vscode/settings.json`, so a repository that you open cannot grant capabilities to itself.

## Neovim

Neovim 0.11 or later can run `terragrunt-ls` without a plugin. Install it with [Mason](https://github.com/mason-org/mason.nvim):

```vim
:MasonInstall terragrunt-ls
```

[nvim-lspconfig](https://github.com/neovim/nvim-lspconfig) provides the `terragrunt_ls` configuration, which attaches the server to `hcl` buffers. [mason-lspconfig.nvim](https://github.com/mason-org/mason-lspconfig.nvim) enables it once the package is installed. Without mason-lspconfig.nvim, enable it yourself:

```lua
vim.lsp.enable 'terragrunt_ls'
```

To see language server logs, set `TG_LS_LOG` to the path you want:

```lua
vim.lsp.config('terragrunt_ls', {
  cmd_env = { TG_LS_LOG = vim.fn.expand '/tmp/terragrunt-ls.log' },
})
```

### Using the Neovim plugin

To run a `terragrunt-ls` that you built from this repository, install the Neovim plugin by adding the following to your editor. The plugin needs Neovim 0.10 or later.

```lua
-- ~/.config/nvim/lua/custom/plugins/terragrunt-ls.lua

return {
  {
    "gruntwork-io/terragrunt-ls",
    -- To use a local version of the Neovim plugin, you can use something like following:
    -- dir = vim.fn.expand '~/repos/src/github.com/gruntwork-io/terragrunt-ls',
    ft = 'hcl',
    config = function()
      require('terragrunt-ls').setup {
        cmd_env = {
          -- If you want to see language server logs,
          -- set this to the path you want.
          -- TG_LS_LOG = vim.fn.expand '/tmp/terragrunt-ls.log',
        },
      }
    end,
  },
}
```

### Allowing capabilities in Neovim

To grant the capabilities described in [Allowing capabilities](#allowing-capabilities), add the flags to `cmd`:

```lua
vim.lsp.config('terragrunt_ls', {
  cmd = { 'terragrunt-ls', '--allow=exec', '--allow-cmd', 'jq **' },
})
```

With the Neovim plugin, pass the same `cmd` to `terragrunt_ls.setup`.

## Zed

For now, clone this repo and point to the `zed-extension` directory when [installing dev extension](https://zed.dev/docs/extensions/developing-extensions#developing-an-extension-locally)

Installing from extension page coming soon!

### Allowing capabilities in Zed

To grant the capabilities described in [Allowing capabilities](#allowing-capabilities), add the flags to the language server's binary arguments in your user settings:

```json
{
  "lsp": {
    "terragrunt": {
      "binary": {
        "arguments": ["--allow=exec", "--allow-cmd", "jq **"]
      }
    }
  }
}
```

Zed also reads `lsp` settings from a project's `.zed/settings.json` once you trust that project, so a trusted project can set these flags.

## Allowing capabilities

`terragrunt-ls` parses your configuration as you edit it. By default, the parse does not run commands, make network requests, decrypt SOPS files, read environment variables, or write to the disk. When `terragrunt-ls` denies a command or a SOPS decryption, it reports an information diagnostic that names the flag you need.

The `--allow` flag grants a capability: `exec`, `http`, `sops`, `env`, or `fs-rw`. To grant several, repeat the flag or separate the values with commas:

```bash
terragrunt-ls --allow=exec,env --allow-cmd 'jq **'
```

`terragrunt-ls` exits with an error if `--allow` names an unknown capability, if an `--allow-cmd` pattern is invalid, or if `--allow-cmd` is used without `--allow=exec`.

To set these flags in your editor, see the section for [Visual Studio Code](#allowing-capabilities-in-visual-studio-code), [Neovim](#allowing-capabilities-in-neovim), or [Zed](#allowing-capabilities-in-zed).

Granting a capability does not confine the filesystem. A function such as `file()` reads any file that `terragrunt-ls` can read, with or without these flags.

### The `exec` capability

`exec` lets the parse start processes.

Without it, no process starts. `run_cmd()` returns empty output, and a command that Terragrunt runs on its own, such as `tofu` to read the outputs of a dependency, fails. A dependency that sets `mock_outputs` uses them.

With it, Terragrunt can run its own commands. `tofu` and `terraform` also need [`fs-rw`](#the-fs-rw-capability). A command that your configuration names, such as the one `run_cmd()` calls, also needs an `--allow-cmd` pattern that matches it:

```bash
# Let run_cmd() run jq with any arguments
terragrunt-ls --allow=exec --allow-cmd 'jq **'

# Let run_cmd() run only this one command line
terragrunt-ls --allow=exec --allow-cmd 'git rev-parse --show-toplevel'
```

The first word of a pattern is the program. Each word after it matches one argument, and `**` matches any number of arguments. Repeat `--allow-cmd` for more patterns. A `run_cmd()` that no pattern matches returns empty output.

A process that `exec` lets start is not restricted. It can read files, use the network, and see the environment that it is given.

### The `http` capability

`http` lets the parse make the network requests that Terragrunt makes itself. Without it, those requests fail.

### The `sops` capability

`sops` lets `sops_decrypt_file()` decrypt files. Without it, the function fails.

### The `env` capability

`env` lets the parse read the environment variables of `terragrunt-ls`, which are usually the ones your editor started it with. Without it, the parse sees an empty environment, so `get_env()` returns its default value or fails when it has none.

```bash
# Let get_env() read the environment variables of terragrunt-ls
terragrunt-ls --allow=env
```

### The `fs-rw` capability

`fs-rw` lets Terragrunt write to the disk while it parses. Without it, Terragrunt writes to memory, and those writes do not reach the disk. A process cannot read them, so a `tofu` or `terraform` that Terragrunt runs on its own fails. A process that `exec` lets start can still write to the disk.

```bash
# Let Terragrunt run tofu and terraform
terragrunt-ls --allow=exec,fs-rw
```

## Experiments

`terragrunt-ls` turns on every [Terragrunt experiment](https://docs.terragrunt.com/reference/experiments/active/) when it parses your configuration. The editor accepts experimental syntax, such as the [`path`](https://docs.terragrunt.com/reference/hcl/variables/path/) and [`commands`](https://docs.terragrunt.com/reference/hcl/variables/commands/) variables, without a flag.

A Terragrunt CLI before v1.3.0 accepts that syntax only with the experiment flag, such as `--experiment path-variable` or `--experiment outputs-block`. Terragrunt v1.3.0 completes these experiments, among others: `path-variable`, `commands-variable`, `outputs-block`, `variables-block`, `values-block` and `slash-fns`. Hover and completion mark these items as experimental before v1.3.0: the `path` and `commands` variables and their fields, and the `outputs`, `values` and `variables` blocks. Hover also marks the `to_slash` and `from_slash` functions, when the fetched docs index lists them.

## Docs

Hover and completion show the reference docs of Terragrunt's blocks, attributes, functions, and variables. `terragrunt-ls` has a one-line description of each compiled in. In the background, it fetches the latest list from [docs.terragrunt.com](https://docs.terragrunt.com/reference/hcl/), and the full docs of an item the first time you hover over it. It caches what it fetches in the `terragrunt-ls/docs` directory of your user cache directory, e.g. `~/.cache/terragrunt-ls/docs` on Linux. Once a copy is an hour old, it asks the docs site whether the page changed, and downloads it again only if it did.

To stop `terragrunt-ls` from fetching docs, pass `--no-docs-fetch`. It then shows the descriptions compiled into it, and any docs it cached before.

```bash
terragrunt-ls --no-docs-fetch
```

In Visual Studio Code, turn off `terragrunt-ls.fetchDocs` in your user settings:

```json
{
  "terragrunt-ls.fetchDocs": false
}
```
