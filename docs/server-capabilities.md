# Server Capabilities

These are the server capabilities of the Terragrunt Language Server, as defined in the [LSP spec](https://microsoft.github.io/language-server-protocol/specifications/lsp/3.17/specification/#serverCapabilities).

## TextDocumentSync

The server supports full text document sync.

Every time a document is opened or changed, the server will receive an event with the full document.

When loading a document, the server will use Terragrunt's configuration parsing to parse the HCL file, and then provide the same diagnostics that Terragrunt would provide.

The parse turns on every Terragrunt experiment. See [Experiments](./setup.md#experiments).

Terragrunt sets `path.include`, `path.read` and `path.stack` only when another file includes or reads the file. In a file other than `terragrunt.hcl` and `terragrunt.stack.hcl`, such as a `root.hcl`, these fields are not errors, and neither is a `try` call that uses them.

If a configuration has a [`values`](https://docs.terragrunt.com/reference/hcl/blocks/values/) block, the server reports each `values.<name>` that the block does not declare, the same check that `terragrunt hcl validate` runs. Wrapping the reference in `try` or `can` does not hide it. Without a `values` block, Terragrunt does not check values, so the server doesn't either.

A required value that nothing sets is not an error. A unit or stack in a catalog has no `terragrunt.values.hcl`, so the server cannot tell whether anything sets the value.

The server does not report Terragrunt's `Unsuitable value: value must be known` error. A value is unknown either because the server cannot compute it, such as a dependency's outputs or a value that a stack supplies, or because of another error, which has a diagnostic of its own where it happens. A local that the file does not declare is such an error.

Terragrunt rejects a `values` block in an included file. The server reports one in `terragrunt.autoinclude.hcl` as an error. It reports one in another included file, such as a `root.hcl`, once a unit that includes the file is open in the editor.

## HoverProvider

The server provides hover information.

When a Language Server client hovers over a token, the server will provide information about that token.

Hovering over a local variable shows its evaluated value. Hovering over the name of a Terragrunt function, or of a block or attribute at the top level of the file, shows its docs from the [Terragrunt docs](https://docs.terragrunt.com/reference/hcl/). See [Docs](./setup.md#docs) for where those come from.

Hovering over the `path` or `commands` variable, or one of its fields, such as `path.unit` or `commands.accept_vars`, shows its docs and a note that a Terragrunt CLI before v1.3.0 reads the variable only with its experiment. Hovering over the `outputs`, `values` or `variables` block shows the same note for its experiment. So does the `to_slash` or `from_slash` function, when the fetched docs index lists it.

Hovering over `values.<name>` shows the `value` block that declares it, with its type, default and `nullable` setting, followed by its description.

## DefinitionProvider

The server provides the ability to go to definitions.

When a Language Server client requests to go to a definition, the server will provide the location of the definition.

At the moment, the only definition target that is supported is includes. When requesting to go to the definition of an include, the server will provide the location of the included file.

Going to the definition of `values.<name>` jumps to the label of the `value` block that declares it.

When there is no definition, the server answers `null`, and the editor reports that there is none.

## CompletionProvider

The server provides completion suggestions.

When a Language Server client requests completions for a token, the server will provide a list of suggestions.

At the moment, the server completes the names of attributes and blocks, the fields of the `path` and `commands` variables, and `values.<name>`. When requesting completions for an attribute or block name, the server will provide a list of suggestions based on the current context, each with its description from the Terragrunt docs. The suggestions for the `outputs`, `values` and `variables` blocks have the detail `Experimental before v1.3.0`, and their documentation names the experiment flag.

After `path.`, the server suggests the fields of the `path` variable that the file can read:

- `path.unit` and `path.download` in `terragrunt.hcl`.
- `path.stack` in `terragrunt.stack.hcl`.
- All fields in a file that a unit can include, such as a `root.hcl`.
- No fields in `terragrunt.values.hcl`, or in an `.hcl` file that is not a Terragrunt configuration.

Terragrunt rejects `path.download` in `locals`, so the server does not suggest it in a `locals` block. The server suggests no fields in a string, a heredoc or a comment. Each suggestion has the detail `Experimental before v1.3.0`. A `.` starts a completion request.

After `commands.`, the server suggests the 4 fields of the `commands` variable, such as `commands.accept_vars`, in the same files and places as the fields of `path`. Each field has the same value in every file, so the server suggests all of them, also in a `locals` block. Each suggestion has the detail `Experimental before v1.3.0`.

After `values.`, the server suggests each value that the file's `values` block declares, with the declaration as its documentation. In a file without a `values` block, it suggests nothing.

## FormatProvider

The server provides the ability to format Terragrunt configuration files.

When a Language Server client requests formatting, the server will format the document and return the formatted document to the client.
