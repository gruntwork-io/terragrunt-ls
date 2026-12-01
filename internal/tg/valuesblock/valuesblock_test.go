package valuesblock_test

import (
	"strings"
	"testing"

	"terragrunt-ls/internal/tg/valuesblock"

	"github.com/gruntwork-io/terragrunt/pkg/config"
	"github.com/hashicorp/hcl/v2"
	"github.com/hashicorp/hcl/v2/hclsyntax"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const unitPath = "/work/app/terragrunt.hcl"

func TestFind(t *testing.T) {
	t.Parallel()

	file := parse(t, `values {
  value "name" {
    type        = string
    description = "The name of the service."
  }

  value "tags" {
    type    = map(string)
    default = {
      team = "platform"
    }
    nullable = true
  }

  value "name" {
    type = number
  }

  value {
  }
}

values {
  value "ignored" {}
}
`)

	block, ok := valuesblock.Find(file)
	require.True(t, ok)

	assert.Equal(t, 1, block.DefRange.Start.Line)
	assert.Equal(t, []valuesblock.Value{
		{
			Name:        "name",
			Type:        "string",
			Description: "The name of the service.",
			NameRange:   labelRange(2, 9, 15),
		},
		{
			Name:      "tags",
			Type:      "map(string)",
			Default:   "{\n      team = \"platform\"\n    }",
			Nullable:  "true",
			NameRange: labelRange(7, 9, 15),
		},
	}, stripByteOffsets(block.Values))

	_, ok = block.Lookup("ignored")
	assert.False(t, ok)
}

func TestFindWithoutValuesBlock(t *testing.T) {
	t.Parallel()

	_, ok := valuesblock.Find(parse(t, "locals {\n  values = 1\n}\n\nvalue \"name\" {}\n"))
	assert.False(t, ok)
}

func TestValueMarkdown(t *testing.T) {
	t.Parallel()

	tc := []struct {
		name     string
		document string
		expected string
	}{
		{
			name: "every attribute",
			document: `values {
  value "tags" {
    description = "Tags to add to every resource."
    nullable = true
    default = {
          team = "platform"
        }
    type = map(string)
  }
}
`,
			expected: "```hcl\nvalue \"tags\" {\n  type = map(string)\n  default = {\n    team = \"platform\"\n  }\n" +
				"  nullable = true\n}\n```\n\nTags to add to every resource.",
		},
		{
			name:     "no attributes",
			document: "values {\n  value \"name\" {}\n}\n",
			expected: "```hcl\nvalue \"name\" {\n}\n```",
		},
		{
			name:     "description that is not a constant",
			document: "values {\n  value \"name\" {\n    description = local.text\n  }\n}\n",
			expected: "```hcl\nvalue \"name\" {\n}\n```",
		},
	}

	for _, tt := range tc {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			block, ok := valuesblock.Find(parse(t, tt.document))
			require.True(t, ok)
			require.Len(t, block.Values, 1)

			assert.Equal(t, tt.expected, block.Values[0].Markdown())
		})
	}
}

func TestUndeclaredReads(t *testing.T) {
	t.Parallel()

	const declarations = `values {
  value "name" {
    type    = string
    default = values.ignored
  }

  value "tags" {
    type    = map(string)
    default = {}
  }
}
`

	tc := []struct {
		name     string
		filename string
		document string
		expected []string
	}{
		{
			name:     "declared reads",
			filename: unitPath,
			document: declarations + "inputs = {\n  name = values.name\n  tags = values[\"tags\"]\n}\n",
		},
		{
			name:     "unguarded read",
			filename: unitPath,
			document: declarations + "inputs = {\n  name = values.nam\n}\n",
			expected: []string{
				"The values block of this unit does not declare \"nam\".\n\nDid you mean \"name\"?\n\n" +
					"Fix the reference, or declare \"nam\" in the values block.",
			},
		},
		{
			name:     "read in try",
			filename: unitPath,
			document: declarations + "inputs = {\n  tags = try(values.tgas, {})\n}\n",
			expected: []string{
				"The values block of this unit does not declare \"tgas\", so try() always returns its fallback." +
					"\n\nDid you mean \"tags\"?\n\nTo make a value optional, declare it with a default in the values " +
					"block, and read it without try().",
			},
		},
		{
			name:     "read in can in a stack",
			filename: "/work/live/terragrunt.stack.hcl",
			document: declarations + "locals {\n  set = can(values.region)\n}\n",
			expected: []string{
				"The values block of this stack does not declare \"region\", so can() always returns false." +
					"\n\nDeclared values: name, tags.\n\nTo make a value optional, declare it with a default in the " +
					"values block, and read it without can().",
			},
		},
		{
			name:     "empty values block",
			filename: unitPath,
			document: "values {\n}\n\ninputs = {\n  name = values.name\n}\n",
			expected: []string{
				"The values block of this unit does not declare \"name\".\n\nThe values block declares no values." +
					"\n\nFix the reference, or declare \"name\" in the values block.",
			},
		},
		{
			name:     "no values block",
			filename: unitPath,
			document: "inputs = {\n  name = values.name\n}\n",
		},
	}

	for _, tt := range tc {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			diags, err := valuesblock.UndeclaredReads(parse(t, tt.document), tt.filename)
			require.NoError(t, err)

			var details []string

			for _, diag := range diags {
				assert.Equal(t, hcl.DiagError, diag.Severity)
				assert.Equal(t, valuesblock.UndeclaredValueSummary, diag.Summary)
				details = append(details, diag.Detail)
			}

			assert.Equal(t, tt.expected, details)
		})
	}
}

func TestUndeclaredReadsListsTenNames(t *testing.T) {
	t.Parallel()

	var document strings.Builder

	document.WriteString("values {\n")

	for name := range strings.FieldsSeq("a1 b2 c3 d4 e5 f6 g7 h8 i9 j10 k11 l12") {
		document.WriteString("  value \"" + name + "\" {}\n")
	}

	document.WriteString("}\n\ninputs = {\n  x = values.zzzzzz\n}\n")

	diags, err := valuesblock.UndeclaredReads(parse(t, document.String()), unitPath)
	require.NoError(t, err)
	require.Len(t, diags, 1)

	assert.Contains(t, diags[0].Detail, "Declared values: a1, b2, c3, d4, e5, f6, g7, h8, i9, j10, and 2 more.")
}

func TestUndeclaredReadsNestedTooDeep(t *testing.T) {
	t.Parallel()

	const depth = 40

	document := "values {\n}\n" + strings.Repeat("a {\n", depth) + strings.Repeat("}\n", depth)

	_, err := valuesblock.UndeclaredReads(parse(t, document), unitPath)

	var nesting config.BlockNestingExceededError
	require.ErrorAs(t, err, &nesting)
}

func parse(t *testing.T, document string) *hcl.File {
	t.Helper()

	file, diags := hclsyntax.ParseConfig([]byte(document), unitPath, hcl.InitialPos)
	require.False(t, diags.HasErrors(), diags.Error())

	return file
}

// labelRange returns the range of a label on line from column start to column end.
func labelRange(line, start, end int) hcl.Range {
	return hcl.Range{
		Filename: unitPath,
		Start:    hcl.Pos{Line: line, Column: start},
		End:      hcl.Pos{Line: line, Column: end},
	}
}

// stripByteOffsets returns values with the byte offsets of their name ranges zeroed, so tests can spell ranges in lines
// and columns.
func stripByteOffsets(values []valuesblock.Value) []valuesblock.Value {
	for i := range values {
		values[i].NameRange.Start.Byte = 0
		values[i].NameRange.End.Byte = 0
	}

	return values
}
