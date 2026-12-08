// Package hover provides the logic for determining the target of a hover.
package hover

import (
	"terragrunt-ls/internal/ast"
	"terragrunt-ls/internal/docs"
	"terragrunt-ls/internal/logger"
	"terragrunt-ls/internal/tg/store"
	"terragrunt-ls/internal/tg/valuesblock"

	"github.com/hashicorp/hcl/v2"
	"github.com/hashicorp/hcl/v2/hclsyntax"
	"go.lsp.dev/protocol"
)

const (
	// HoverContextLocal is the context for a local hover.
	// This means that a hover is happening on top of a local variable.
	HoverContextLocal = "local"

	// HoverContextNull is the context for a null hover.
	// This means that a hover is happening on top of nothing useful.
	HoverContextNull = "null"
)

// GetHoverTargetWithContext returns the name of the local that the `local.<name>` traversal under the cursor reads,
// with [HoverContextLocal]. A cursor just past the end of the traversal is on it. A cursor on a step after the name,
// such as `.region` in `local.common.region`, gets the same local.
//
// Returns an empty name with [HoverContextNull] when the cursor is on no such traversal.
//
// Panics when st has no AST. The state parses one for every document it opens, keeping a partial AST on errors.
func GetHoverTargetWithContext(l logger.Logger, st *store.Store, position protocol.Position) (string, string) {
	offset := ast.ByteOffset(st.Document, position)

	for _, n := range st.AST.Index[int(position.Line)+1] {
		expr, ok := n.Node.(*hclsyntax.ScopeTraversalExpr)
		if !ok || offset < expr.SrcRange.Start.Byte || offset > expr.SrcRange.End.Byte {
			continue
		}

		if name, ok := localName(expr.Traversal); ok {
			l.Debug(
				"Found local variable",
				"line", position.Line,
				"character", position.Character,
				"local", name,
			)

			return name, HoverContextLocal
		}
	}

	l.Debug(
		"No local variable found",
		"line", position.Line,
		"character", position.Character,
	)

	return "", HoverContextNull
}

// GetDocsTarget returns the kind and name of the HCL reference item under the
// cursor: the name of a function call, a variable or its field, or the type of a top-level block or the
// name of a top-level attribute.
func GetDocsTarget(st *store.Store, position protocol.Position) (docs.Kind, string, bool) {
	if st.AST == nil {
		return "", "", false
	}

	offset := ast.ByteOffset(st.Document, position)

	for n := st.AST.FindNodeAt(position); n != nil; n = n.Parent {
		switch node := n.Node.(type) {
		case *hclsyntax.FunctionCallExpr:
			if node.NameRange.ContainsOffset(offset) {
				return docs.KindFunction, node.Name, true
			}
		case *hclsyntax.Block:
			if node.TypeRange.ContainsOffset(offset) && isTopLevel(n) {
				return docs.KindBlock, node.Type, true
			}
		case *hclsyntax.Attribute:
			if node.NameRange.ContainsOffset(offset) && isTopLevel(n) {
				return docs.KindAttribute, node.Name, true
			}
		case *hclsyntax.ScopeTraversalExpr:
			if name, ok := variableTarget(n, node.Traversal, offset); ok {
				return docs.KindVariable, name, true
			}
		}
	}

	return "", "", false
}

// GetValueTarget returns the name in the `values.<name>` reference under the cursor in indexed, and false when the
// cursor is not on one.
func GetValueTarget(indexed *ast.IndexedAST, position protocol.Position) (string, bool) {
	n := indexed.FindNodeAt(position)
	if n == nil {
		return "", false
	}

	offset := ast.ByteOffset(string(indexed.HCLFile.Bytes), position)

	expr, ok := n.Node.(*hclsyntax.ScopeTraversalExpr)
	if !ok || expr.Traversal.RootName() != valuesblock.Root || declaredByFor(n, valuesblock.Root, offset) {
		return "", false
	}

	const nameStep = 1

	if len(expr.Traversal) <= nameStep {
		return "", false
	}

	name, ok := expr.Traversal[nameStep].(hcl.TraverseAttr)
	if !ok || !hcl.RangeBetween(expr.Traversal[0].SourceRange(), name.SrcRange).ContainsOffset(offset) {
		return "", false
	}

	return name.Name, true
}

// variableTarget returns the variable, or the variable field, that traversal reads at offset.
func variableTarget(n *ast.IndexedNode, traversal hcl.Traversal, offset int) (string, bool) {
	name := traversal.RootName()
	if _, ok := docs.LookupVariable(name); !ok || declaredByFor(n, name, offset) {
		return "", false
	}

	if traversal[0].SourceRange().ContainsOffset(offset) {
		return name, true
	}

	const fieldStep = 1

	if len(traversal) <= fieldStep {
		return "", false
	}

	field, ok := traversal[fieldStep].(hcl.TraverseAttr)
	if !ok || !field.SrcRange.ContainsOffset(offset) {
		return "", false
	}

	return name + "." + field.Name, true
}

// localName returns the name of the local that traversal reads.
func localName(traversal hcl.Traversal) (string, bool) {
	if traversal.RootName() != "local" || len(traversal) < ast.MinReferenceTraversalLen {
		return "", false
	}

	attr, ok := traversal[1].(hcl.TraverseAttr)

	return attr.Name, ok
}

// declaredByFor reports whether a for expression around n declares name for the expressions at offset.
func declaredByFor(n *ast.IndexedNode, name string, offset int) bool {
	for p := n.Parent; p != nil; p = p.Parent {
		expr, ok := p.Node.(*hclsyntax.ForExpr)
		if ok && (expr.KeyVar == name || expr.ValVar == name) && !expr.CollExpr.Range().ContainsOffset(offset) {
			return true
		}
	}

	return false
}

// isTopLevel reports whether a block or attribute is in the file's body rather
// than in a block. Its parent is the body's list of attributes or blocks, whose
// parent is the body, and the file's body has no parent.
func isTopLevel(n *ast.IndexedNode) bool {
	return n.Parent != nil && n.Parent.Parent != nil && n.Parent.Parent.Parent == nil
}
