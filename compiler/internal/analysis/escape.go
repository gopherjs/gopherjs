package analysis

import (
	"go/ast"
	"go/token"
	"go/types"

	"github.com/gopherjs/gopherjs/compiler/astutil"
)

func EscapingObjects(n ast.Node, info *types.Info) []*types.Var {
	v := escapeAnalysis{
		info:         info,
		escaping:     make(map[*types.Var]bool),
		topScope:     info.Scopes[n],
		bottomScopes: make(map[*types.Scope]bool),
	}
	ast.Walk(&v, n)
	return v.ordered
}

type escapeAnalysis struct {
	info         *types.Info
	escaping     map[*types.Var]bool
	ordered      []*types.Var
	topScope     *types.Scope
	bottomScopes map[*types.Scope]bool
}

func (v *escapeAnalysis) Visit(node ast.Node) (w ast.Visitor) {
	// huge overapproximation
	switch n := node.(type) {
	case *ast.UnaryExpr:
		if n.Op == token.AND {
			if _, ok := astutil.RemoveParens(n.X).(*ast.Ident); ok {
				return &escapingObjectCollector{v}
			}
		}
	case *ast.SelectorExpr:
		if implicitAddrOf(n, v.info) != nil {
			return &escapingObjectCollector{v}
		}
	case *ast.FuncLit:
		v.bottomScopes[v.info.Scopes[n.Type]] = true
		return &escapingObjectCollector{v}
	case *ast.ForStmt:
		v.bottomScopes[v.info.Scopes[n.Body]] = true
	case *ast.RangeStmt:
		v.bottomScopes[v.info.Scopes[n.Body]] = true
	}
	return v
}

type escapingObjectCollector struct {
	analysis *escapeAnalysis
}

func (v *escapingObjectCollector) Visit(node ast.Node) (w ast.Visitor) {
	if id, ok := node.(*ast.Ident); ok {
		if obj, ok := v.analysis.info.Uses[id].(*types.Var); ok {
			for s := obj.Parent(); s != nil; s = s.Parent() {
				if s == v.analysis.topScope {
					if !v.analysis.escaping[obj] {
						v.analysis.escaping[obj] = true
						v.analysis.ordered = append(v.analysis.ordered, obj)
					}
					break
				}
				if v.analysis.bottomScopes[s] {
					break
				}
			}
		}
	}
	return v
}

// implicitAddrOf returns the variable whose address is taken by selecting a
// method with a pointer receiver, or nil if there is no such variable.
//
// For an addressable variable x, both the call x.M() and the method value x.M
// are shorthand for (&x).M. Structs and arrays are ignored, because the compiler
// uses their JS objects as pointers directly. That includes methods promoted
// from an embedded field, which take the address of the field instead of x.
func implicitAddrOf(e *ast.SelectorExpr, info *types.Info) *types.Var {
	sel := info.Selections[e]
	if sel == nil || sel.Kind() != types.MethodVal {
		return nil
	}
	recv := sel.Obj().Type().(*types.Signature).Recv()
	if _, ok := recv.Type().(*types.Pointer); !ok {
		return nil
	}
	switch sel.Recv().Underlying().(type) {
	case *types.Pointer, *types.Struct, *types.Array:
		return nil
	}
	if id, ok := astutil.RemoveParens(e.X).(*ast.Ident); ok {
		return info.Uses[id].(*types.Var)
	}
	return nil
}
