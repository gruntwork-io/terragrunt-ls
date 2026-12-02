// Package valuesblock reads the values block of a unit or stack configuration. The block declares each value that the
// configuration references as values.<name>.
package valuesblock

import (
	"fmt"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"terragrunt-ls/internal/tg/text"

	"github.com/agext/levenshtein"
	"github.com/gruntwork-io/terragrunt/pkg/config"
	"github.com/gruntwork-io/terragrunt/pkg/config/hclparse"
	"github.com/hashicorp/hcl/v2"
	"github.com/hashicorp/hcl/v2/hclsyntax"
	"github.com/hashicorp/hcl/v2/hclwrite"
	"github.com/zclconf/go-cty/cty"
	"github.com/zclconf/go-cty/cty/convert"
)

const (
	// Root is the name of the variable that references a declared value, and the type of the block that declares them.
	Root = config.MetadataValues

	// UndeclaredValueSummary is the summary of the diagnostic for a reference to a value that the values block does
	// not declare.
	UndeclaredValueSummary = "Undeclared value"

	valueBlock = "value"

	typeAttr        = "type"
	defaultAttr     = "default"
	nullableAttr    = "nullable"
	descriptionAttr = "description"

	// maxSuggestionDistance is the largest edit distance at which Terragrunt suggests a declared name in place of an
	// undeclared one.
	maxSuggestionDistance = 2

	// maxListedNames is the most declared names that Terragrunt lists when it suggests none.
	maxListedNames = 10
)

// Block is the values block of a file.
type Block struct {
	// Values lists the value blocks in source order, except a later block that declares a name again.
	Values []Value
	// DefRange is the header of the values block.
	DefRange hcl.Range
}

// Value is a value block, which declares one value.
type Value struct {
	// Name is the label of the block.
	Name string
	// Type is the source of the type constraint, or the empty string when the block sets none.
	Type string
	// Default is the source of the default, or the empty string when the block sets none and the value is required.
	Default string
	// Nullable is the source of the nullable setting, or the empty string when the block sets none.
	Nullable string
	// Description is the description, or the empty string when the block sets none or sets one that is not a constant
	// string.
	Description string
	// NameRange is the range of the label of the block.
	NameRange hcl.Range
}

// Find returns the first values block at the top level of file, which is the one Terragrunt reads, and false when
// file has none. It skips a value block that does not have exactly one label.
func Find(file *hcl.File) (*Block, bool) {
	body := file.Body.(*hclsyntax.Body)

	i := slices.IndexFunc(body.Blocks, func(block *hclsyntax.Block) bool { return block.Type == Root })
	if i < 0 {
		return nil, false
	}

	values := body.Blocks[i]
	b := &Block{DefRange: values.DefRange()}

	for _, block := range values.Body.Blocks {
		if block.Type != valueBlock || len(block.Labels) != 1 {
			continue
		}

		if _, ok := b.Lookup(block.Labels[0]); ok {
			continue
		}

		b.Values = append(b.Values, newValue(file.Bytes, block))
	}

	return b, true
}

// Lookup returns the declaration of the value name, and false when b does not declare it.
func (b *Block) Lookup(name string) (*Value, bool) {
	i := slices.IndexFunc(b.Values, func(v Value) bool { return v.Name == name })
	if i < 0 {
		return nil, false
	}

	return &b.Values[i], true
}

// Markdown describes v for hover and completion: its type, default and nullable setting as an HCL code fence, and its
// description after it.
func (v *Value) Markdown() string {
	var b strings.Builder

	b.WriteString(valueBlock + " " + strconv.Quote(v.Name) + " {\n")

	for _, attr := range [][2]string{{typeAttr, v.Type}, {defaultAttr, v.Default}, {nullableAttr, v.Nullable}} {
		if attr[1] != "" {
			b.WriteString(attr[0] + " = " + attr[1] + "\n")
		}
	}

	b.WriteString("}\n")

	fence := text.WrapAsHCLCodeFence(strings.TrimSpace(string(hclwrite.Format([]byte(b.String())))))
	if v.Description == "" {
		return fence
	}

	return fence + "\n\n" + v.Description
}

// UndeclaredReads returns an error diagnostic for each values.<name> in file that the values block of file does not
// declare, in the form `terragrunt hcl validate` reports. filename is the path of file. It returns none when file has
// no values block.
//
// Returns [config.BlockNestingExceededError] when the blocks of file nest too deep.
func UndeclaredReads(file *hcl.File, filename string) (hcl.Diagnostics, error) {
	block, ok := Find(file)
	if !ok {
		return nil, nil
	}

	refs, err := config.ValueReferences(&hclparse.File{File: file, ConfigPath: filename})
	if err != nil {
		return nil, err
	}

	kind := "unit"
	if filepath.Base(filename) == config.DefaultStackFile {
		kind = "stack"
	}

	var diags hcl.Diagnostics

	for _, ref := range refs {
		if _, ok := block.Lookup(ref.Name); ok {
			continue
		}

		diags = append(diags, &hcl.Diagnostic{
			Severity: hcl.DiagError,
			Summary:  UndeclaredValueSummary,
			Detail:   block.undeclaredDetail(kind, &ref),
			Subject:  ref.Range.Ptr(),
		})
	}

	return diags, nil
}

// newValue reads block, a value block of the file whose source is src.
func newValue(src []byte, block *hclsyntax.Block) Value {
	v := Value{Name: block.Labels[0], NameRange: block.LabelRanges[0]}
	attrs := block.Body.Attributes

	for name, field := range map[string]*string{typeAttr: &v.Type, defaultAttr: &v.Default, nullableAttr: &v.Nullable} {
		if attr, ok := attrs[name]; ok {
			*field = string(attr.Expr.Range().SliceBytes(src))
		}
	}

	if attr, ok := attrs[descriptionAttr]; ok {
		v.Description = constantString(attr.Expr)
	}

	return v
}

// constantString returns the string that expr evaluates to without variables or functions, or the empty string when
// it does not evaluate to one.
func constantString(expr hclsyntax.Expression) string {
	val, diags := expr.Value(nil)
	if diags.HasErrors() {
		return ""
	}

	str, err := convert.Convert(val, cty.String)
	if err != nil || !str.IsKnown() || str.IsNull() {
		return ""
	}

	return str.AsString()
}

// undeclaredDetail returns the detail that `terragrunt hcl validate` reports when b does not declare the value that ref
// names. kind is "unit" or "stack".
func (b *Block) undeclaredDetail(kind string, ref *config.ValueReference) string {
	if ref.Guard == config.GuardNone {
		return fmt.Sprintf("The values block of this %s does not declare %q.", kind, ref.Name) + b.hint(ref.Name) +
			fmt.Sprintf("\n\nFix the reference, or declare %q in the values block.", ref.Name)
	}

	result := "returns its fallback"
	if ref.Guard == config.GuardCan {
		result = "returns false"
	}

	return fmt.Sprintf(
		"The values block of this %s does not declare %q, so %s() always %s.",
		kind,
		ref.Name,
		ref.Guard,
		result,
	) + b.hint(ref.Name) + fmt.Sprintf(
		"\n\nTo make a value optional, declare it with a default in the values block, and read it without %s().",
		ref.Guard,
	)
}

// hint returns a paragraph, after a blank line, that suggests the declared name closest to name, or lists the first
// declared names in sorted order when none is within [maxSuggestionDistance] edits.
func (b *Block) hint(name string) string {
	names := make([]string, 0, len(b.Values))
	for i := range b.Values {
		names = append(names, b.Values[i].Name)
	}

	slices.Sort(names)

	best := ""
	bestDistance := maxSuggestionDistance + 1

	for _, declared := range names {
		if distance := levenshtein.Distance(name, declared, nil); distance < bestDistance {
			best = declared
			bestDistance = distance
		}
	}

	if best != "" {
		return fmt.Sprintf("\n\nDid you mean %q?", best)
	}

	if len(names) == 0 {
		return "\n\nThe values block declares no values."
	}

	if len(names) > maxListedNames {
		return fmt.Sprintf(
			"\n\nDeclared values: %s, and %d more.",
			strings.Join(names[:maxListedNames], ", "),
			len(names)-maxListedNames,
		)
	}

	return "\n\nDeclared values: " + strings.Join(names, ", ") + "."
}
