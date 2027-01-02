package analysis

import (
	"go/ast"
	"go/token"
	"go/types"
)

// MayModify returns true if the function body may modify the struct or array
// variable obj in place, or may keep a reference to it. Changes to data that a
// copy of obj would share, such as the elements of a slice field, don't count.
//
// Like EscapingObjects it overapproximates.
func MayModify(body *ast.BlockStmt, obj types.Object, info *types.Info) bool {
	result := false
	check := func(exprs ...ast.Expr) {
		for _, expr := range exprs {
			result = result || rootObject(expr, info) == obj
		}
	}

	ast.Inspect(body, func(node ast.Node) bool {
		switch n := node.(type) {
		case *ast.AssignStmt:
			check(n.Lhs...)
		case *ast.IncDecStmt:
			check(n.X)
		case *ast.RangeStmt:
			check(n.Key, n.Value)
		case *ast.UnaryExpr:
			if n.Op == token.AND {
				check(n.X)
			}
		case *ast.SliceExpr:
			if !sharesElements(info.TypeOf(n.X)) {
				check(n.X) // Slicing an array takes its address.
			}
		case *ast.SelectorExpr:
			// x.M() is a shorthand for (&x).M() if M has a pointer receiver.
			if sel := info.Selections[n]; sel != nil && sel.Kind() == types.MethodVal {
				_, ptrMethod := sel.Obj().Type().(*types.Signature).Recv().Type().(*types.Pointer)
				if ptrMethod && !isPointer(sel.Recv()) {
					check(n.X)
				}
			}
		case *ast.FuncLit:
			ast.Inspect(n.Body, func(node ast.Node) bool {
				if id, ok := node.(*ast.Ident); ok && info.Uses[id] == obj {
					result = true
				}
				return !result
			})
		}
		return !result
	})
	return result
}

// rootObject returns the variable that holds the value expr refers to, or nil if
// the value is reached through a pointer, slice or map. For example, it returns
// x for x.field[1] if field is an array, but nil if field is a slice.
func rootObject(expr ast.Expr, info *types.Info) types.Object {
	for {
		switch e := expr.(type) {
		case *ast.Ident:
			return info.Uses[e]
		case *ast.ParenExpr:
			expr = e.X
		case *ast.IndexExpr:
			if sharesElements(info.TypeOf(e.X)) {
				return nil
			}
			expr = e.X
		case *ast.SelectorExpr:
			if sel := info.Selections[e]; sel == nil || sel.Indirect() {
				return nil
			}
			expr = e.X
		default:
			return nil
		}
	}
}

// sharesElements returns true if a copy of a value of the given type refers to
// the same elements as the original.
func sharesElements(t types.Type) bool {
	switch t.Underlying().(type) {
	case *types.Slice, *types.Map, *types.Pointer, *types.Basic:
		return true
	}
	return false
}

func isPointer(t types.Type) bool {
	_, ok := t.Underlying().(*types.Pointer)
	return ok
}
