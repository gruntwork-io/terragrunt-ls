package docs_test

import (
	"net/url"
	"strings"
	"terragrunt-ls/internal/docs"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestParseIndex(t *testing.T) {
	t.Parallel()

	page := "# Units\n\n" +
		"## Blocks\n\n" +
		"| Name | Description |\n" +
		"| --- | --- |\n" +
		"| [`terraform`](/reference/hcl/blocks/terraform/)   | Configures the module.   |\n\n" +
		"## Functions\n\n" +
		"| [`get_platform`](/reference/hcl/functions/get_platform/) | Returns the OS, e.g. \\`linux\\`. |\n" +
		"| [`mismatched`](/reference/hcl/functions/other/) | Names a different page. |\n" +
		"| [`Upper`](/reference/hcl/functions/Upper/) | Isn't a valid name. |\n"

	items, err := docs.ParseIndex([]byte(page))
	require.NoError(t, err)

	assert.Equal(t, []docs.Item{
		{Kind: docs.KindBlock, Name: "terraform", Description: "Configures the module."},
		{Kind: docs.KindFunction, Name: "get_platform", Description: "Returns the OS, e.g. `linux`."},
	}, items)
}

func TestParseIndexEmpty(t *testing.T) {
	t.Parallel()

	_, err := docs.ParseIndex([]byte("<!doctype html><title>Not found</title>"))
	require.ErrorIs(t, err, docs.ErrEmptyIndex)
}

func TestParseListing(t *testing.T) {
	t.Parallel()

	page := "## Unit blocks\n\n" +
		"[dependency](/reference/hcl/blocks/dependency/)Reads outputs.\n\n" +
		"## Stack blocks\n\n" +
		"[unit](/reference/hcl/blocks/unit/)Defines a unit.\n\n" +
		"## Terragrunt functions\n\n" +
		"[from_slash](/reference/hcl/functions/from_slash/)Replaces slashes.\n\n" +
		"## Other\n\n" +
		"[nope](/reference/hcl/blocks/nope/)Skipped.\n"

	parsed, err := docs.ParseListing([]byte(page))
	require.NoError(t, err)
	assert.Equal(t, []docs.Item{
		{Kind: docs.KindBlock, Name: "dependency", Description: "Reads outputs."},
		{Kind: docs.KindFunction, Name: "from_slash", Description: "Replaces slashes."},
	}, parsed[docs.ConfigUnit])
	assert.Equal(t, []docs.Item{
		{Kind: docs.KindBlock, Name: "unit", Description: "Defines a unit."},
		{Kind: docs.KindFunction, Name: "from_slash", Description: "Replaces slashes."},
	}, parsed[docs.ConfigStack])

	_, err = docs.ParseListing([]byte("# Blocks\n\nNo items.\n"))
	require.ErrorIs(t, err, docs.ErrEmptyIndex)
}

func TestParseBlockMembersNested(t *testing.T) {
	t.Parallel()

	page := "## Blocks\n\n" +
		"### `value`\n\n" +
		"Declares one value.\n\n" +
		"Attributes:\n\n" +
		"- `type` (`type`, optional): The type of the value.\n\n" +
		"### `validation`\n\n" +
		"Goes inside a `value` block and rejects a value.\n\n" +
		"Attributes:\n\n" +
		"- `condition` (`bool`, required): Returns true for a valid value.\n" +
		"\n" +
		"  It can't call `get_env()`.\n"

	items, err := docs.ParseBlockMembers("values", []byte(page))
	require.NoError(t, err)
	assert.Equal(t, []docs.Item{
		{Kind: docs.KindBlock, Name: "values.value", Description: "Declares one value."},
		{Kind: docs.KindAttribute, Name: "value.type", Description: "The type of the value."},
		{Kind: docs.KindBlock, Name: "value.validation", Description: "Goes inside a `value` block and rejects a value."},
		{
			Kind:        docs.KindAttribute,
			Name:        "validation.condition",
			Description: "Returns true for a valid value.\nIt can't call `get_env()`.",
		},
	}, items)
}

func TestParseBlockMembers(t *testing.T) {
	t.Parallel()

	items, err := docs.ParseBlockMembers("dependency", []byte(testBlockPage))
	require.NoError(t, err)
	assert.Equal(t, []docs.Item{
		{
			Kind:        docs.KindAttribute,
			Name:        "dependency.config_path",
			Description: "The directory of the unit to read.\n- **Type:** `string`",
		},
		{
			Kind:        docs.KindBlock,
			Name:        "dependency.expansion",
			Description: "Repeats the block once per element.",
		},
	}, items)

	none, err := docs.ParseBlockMembers("locals", []byte("# locals\n\n## Usage\n\n```\n### `not_an_item`\n```\n"))
	require.NoError(t, err)
	assert.Empty(t, none)

	invalid, err := docs.ParseBlockMembers("Dependency", []byte(testBlockPage))
	require.NoError(t, err)
	assert.Empty(t, invalid)
}

func TestParseBlockMembersTooMany(t *testing.T) {
	t.Parallel()

	page := "## Attributes\n" + strings.Repeat("### `config_path`\n\nThe directory.\n\n", docs.MaxIndexItems+1)
	_, err := docs.ParseBlockMembers("dependency", []byte(page))
	require.ErrorIs(t, err, docs.ErrTooManyItems)
}

const testBlockPage = "# dependency\n\n" +
	"## Usage\n\n" +
	"```hcl\n### `skipped`\n```\n\n" +
	"## Attributes\n\n" +
	"### `config_path`\n\n" +
	"The directory of the unit to read.\n\n" +
	"- **Type:** `string`\n\n" +
	"```hcl\nconfig_path = \"../vpc\"\n```\n\n" +
	"## Blocks\n\n" +
	"### `expansion`\n\n" +
	"Repeats the block once per element.\n"

func TestParseIndexTooManyItems(t *testing.T) {
	t.Parallel()

	row := "| [`get_env`](/reference/hcl/functions/get_env/) | Returns an environment variable. |\n"

	_, err := docs.ParseIndex([]byte(strings.Repeat(row, docs.MaxIndexItems+1)))
	require.ErrorIs(t, err, docs.ErrTooManyItems)
}

func TestParseVariable(t *testing.T) {
	t.Parallel()

	path := docs.Variable{Name: "path", Experiment: "path-variable"}

	tc := []struct {
		err      error
		name     string
		page     string
		expected []docs.Item
	}{
		{
			name: "description and fields",
			page: "# path\n\n" +
				"> Holds the \\`absolute\\` paths.\n\n" +
				"## Usage\n\n" +
				"> A quote in the usage.\n\n" +
				"- [`path.usage`](/reference/hcl/variables/path/usage/): Not in the fields list.\n\n" +
				"## Fields\n\n" +
				"- [`path.unit`](/reference/hcl/variables/path/unit/): The unit directory.\n" +
				"- [`path.other`](/reference/hcl/variables/path/unit/): Names a different page.\n" +
				"- [`env.unit`](/reference/hcl/variables/env/unit/): Belongs to another variable.\n" +
				"- [`path.Upper`](/reference/hcl/variables/path/Upper/): Is not a valid name.\n" +
				"- [`path.read`](/reference/hcl/variables/path/read): The file that \\`read_terragrunt_config\\` reads.\n",
			expected: []docs.Item{
				{Kind: docs.KindVariable, Name: "path", Description: "Holds the `absolute` paths.", Experiment: "path-variable"},
				{Kind: docs.KindVariable, Name: "path.unit", Description: "The unit directory.", Experiment: "path-variable"},
				{
					Kind:        docs.KindVariable,
					Name:        "path.read",
					Description: "The file that `read_terragrunt_config` reads.",
					Experiment:  "path-variable",
				},
			},
		},
		{
			name: "no fields",
			page: "# path\n\n> Holds the paths.\n\n## Fields\n\n",
			err:  docs.ErrEmptyIndex,
		},
		{
			name: "no description",
			page: "# path\n\n## Fields\n\n- [`path.unit`](/reference/hcl/variables/path/unit/): The unit directory.\n",
			err:  docs.ErrEmptyIndex,
		},
		{
			name: "too many fields",
			page: "# path\n\n> Holds the paths.\n\n## Fields\n\n" +
				strings.Repeat("- [`path.unit`](/reference/hcl/variables/path/unit/): The unit directory.\n", docs.MaxIndexItems+1),
			err: docs.ErrTooManyItems,
		},
	}

	for _, tt := range tc {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			items, err := docs.ParseVariable(path, []byte(tt.page))
			if tt.err != nil {
				require.ErrorIs(t, err, tt.err)

				return
			}

			require.NoError(t, err)
			assert.Equal(t, tt.expected, items)
		})
	}
}

func TestSummarize(t *testing.T) {
	t.Parallel()

	pageURL, err := url.Parse("https://docs.example.com/reference/hcl/functions/run_cmd/")
	require.NoError(t, err)

	tc := []struct {
		name     string
		page     string
		expected string
	}{
		{
			name: "function",
			page: "# run_cmd\n\n" +
				"> Runs a command and returns its stdout.\n\n" +
				"**Returns:** `string`\n\n" +
				"## Usage\n\n" +
				"```hcl\nrun_cmd(...args: string) --> string\n```\n\n" +
				"`run_cmd` runs a command, unless you pass [`--terragrunt-quiet`](#options).\n" +
				"A non-zero exit is an error.\n\n" +
				"It runs without a shell.\n\n" +
				"terragrunt.hcl\n\n" +
				"```hcl\nlocals {}\n```\n\n" +
				"### Options\n\n" +
				"| Option | Effect |\n| --- | --- |\n| `--terragrunt-quiet` | Doesn't print. |\n\n" +
				"## Parameters\n\n" +
				"| Name | Type | Required | Description |\n" +
				"| --- | --- | --- | --- |\n" +
				"| `args` | `string` | Yes | The command, then its arguments. |\n" +
				"| `pipe` | `string` | No | A value with a \\| in it. |\n\n" +
				"## Examples\n\n" +
				"```hcl\nlocals { commit = run_cmd(\"git\") }\n```\n",
			expected: "Runs a command and returns its stdout.\n\n" +
				"```hcl\nrun_cmd(...args: string) --> string\n```\n\n" +
				"`run_cmd` runs a command, unless you pass " +
				"[`--terragrunt-quiet`](https://docs.example.com/reference/hcl/functions/run_cmd/#options).\n" +
				"A non-zero exit is an error.\n\n" +
				"**Parameters:**\n" +
				"- `args` (`string`): The command, then its arguments.\n" +
				"- `pipe` (`string`, optional): A value with a | in it.",
		},
		{
			name: "attribute",
			page: "# inputs\n\n" +
				"> Sets the input variables.\n\n" +
				"**Type:** `map(any)`\n\n" +
				"## Usage\n\n" +
				"The `inputs` attribute sets a module's variables.\n\n" +
				"* live\n  * app\n\n" +
				"## Examples\n\n" +
				"```hcl\ninputs = {}\n```\n",
			expected: "Sets the input variables.\n\n" +
				"**Type:** `map(any)`\n\n" +
				"The `inputs` attribute sets a module's variables.",
		},
		{
			name: "block",
			page: "# terraform\n\n" +
				"> Configures the module.\n\n" +
				"## Usage\n\n" +
				"It skips files unless [`include_in_copy`](/reference/hcl/blocks/terraform#include_in_copy) names them.\n\n" +
				"```hcl\n## Not a heading\nterraform {}\n```\n\n" +
				"### Module sources\n\n" +
				"A `tfr://` source pulls from a registry.\n\n" +
				"## Attributes\n\n" +
				"### `source`\n\n" +
				"```hcl\n### `not_an_attribute`\n```\n\n" +
				"### `include_in_copy`\n\n" +
				"## Blocks\n\n" +
				"### `before_hook`\n",
			expected: "Configures the module.\n\n" +
				"It skips files unless " +
				"[`include_in_copy`](https://docs.example.com/reference/hcl/blocks/terraform#include_in_copy) " +
				"names them.\n\n" +
				"**Attributes:** `source`, `include_in_copy`\n\n" +
				"**Blocks:** `before_hook`",
		},
		{
			name:     "function without parameters",
			page:     "# get_platform\n\n> Returns the OS.\n\n## Usage\n\n```hcl\nget_platform() --> string\n```\n",
			expected: "Returns the OS.\n\n```hcl\nget_platform() --> string\n```",
		},
		{
			name: "variable",
			page: "# path\n\n" +
				"> Holds the absolute paths.\n\n" +
				"## Usage\n\n" +
				"Each field is one location.\n\n" +
				"## Fields\n\n" +
				"- [`path.stack`](/reference/hcl/variables/path/stack/): The stack directory.\n" +
				"- [`path.unit`](/reference/hcl/variables/path/unit/): The unit directory.\n",
			expected: "Holds the absolute paths.\n\n" +
				"Each field is one location.\n\n" +
				"**Fields:** `path.stack`, `path.unit`",
		},
		{
			name: "variable field",
			page: "# path.unit\n\n" +
				"> The directory of the unit.\n\n" +
				"**Type:** `string`\\\n" +
				"**Defined in:** `unit`\n\n" +
				"A field of the [`path`](/reference/hcl/variables/path/) variable.\n\n" +
				"## Usage\n\n" +
				"Experimental\n\n" +
				"`path.unit` needs the [`path-variable`](/reference/experiments/active#path-variable) experiment.\n\n" +
				"`path.unit` is defined in a unit.\n\n" +
				"## Examples\n\n" +
				"```hcl\nlocals {}\n```\n",
			expected: "The directory of the unit.\n\n" +
				"**Type:** `string`\n\n" +
				"**Defined in:** `unit`\n\n" +
				"A field of the [`path`](https://docs.example.com/reference/hcl/variables/path/) variable.\n\n" +
				"`path.unit` needs the " +
				"[`path-variable`](https://docs.example.com/reference/experiments/active#path-variable) experiment.",
		},
		{
			name:     "unclosed code block",
			page:     "# x\n\n> Does x.\n\n## Usage\n\n```hcl\nx {\n",
			expected: "Does x.",
		},
	}

	for _, tt := range tc {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.expected, docs.Summarize([]byte(tt.page), pageURL))
		})
	}
}

func TestSnapshotFS(t *testing.T) {
	t.Parallel()

	snapshot := docs.SnapshotFS()

	for _, cfg := range docs.Configs {
		t.Run(string(cfg), func(t *testing.T) {
			t.Parallel()

			body, err := snapshot.Open(string(cfg) + ".md")
			require.NoError(t, err)
			require.NoError(t, body.Close())
		})
	}

	for _, v := range docs.Variables {
		t.Run(v.Name, func(t *testing.T) {
			t.Parallel()

			body, err := snapshot.Open("variables/" + v.Name + ".md")
			require.NoError(t, err)
			require.NoError(t, body.Close())
		})
	}

	base, err := url.Parse(docs.DefaultBaseURL)
	require.NoError(t, err)

	d, err := docs.New(&docs.Options{Snapshot: snapshot, BaseURL: base})
	require.NoError(t, err)

	names := []string{
		"commands",
		"commands.accept_input",
		"commands.accept_locking",
		"commands.accept_parallelism",
		"commands.accept_vars",
		"path",
		"path.download",
		"path.include",
		"path.read",
		"path.stack",
		"path.unit",
	}

	for _, name := range names {
		_, ok := d.Lookup(docs.ConfigUnit, docs.KindVariable, name)
		assert.True(t, ok, name)
	}

	_, ok := d.Lookup(docs.ConfigUnit, docs.KindAttribute, "dependency.config_path")
	assert.True(t, ok)

	for _, name := range []string{"from_slash", "to_slash"} {
		_, ok := d.Lookup(docs.ConfigUnit, docs.KindFunction, name)
		assert.True(t, ok, name)

		_, ok = d.Lookup(docs.ConfigStack, docs.KindFunction, name)
		assert.True(t, ok, name)
	}
}
