package compiler

import (
	"go/types"

	"github.com/gopherjs/gopherjs/compiler/internal/typeparams"
	"github.com/gopherjs/gopherjs/compiler/typesutil"
)

type contextualAnonType struct {
	typ       types.Type
	name      *types.TypeName
	instances []typeparams.Instance
}

type localAnonType struct {
	instance typeparams.Instance
	params   *types.TypeParamList
}

type localAnonTypes struct {
	types []localAnonType
}

// localTypeInstances returns the instances of local types declared inside
// generic functions that appear in an anonymous composite type.
func (fc *funcContext) localTypeInstances(ty types.Type) []typeparams.Instance {
	if fc.typeResolver == nil {
		return nil
	}
	cached, ok := fc.pkgCtx.anonLocalTypes.At(ty).(*localAnonTypes)
	if !ok {
		cached = &localAnonTypes{types: collectLocalAnonTypes(ty)}
		fc.pkgCtx.anonLocalTypes.Set(ty, cached)
	}
	if len(cached.types) == 0 {
		return nil
	}
	instances := make([]typeparams.Instance, len(cached.types))
	for i, local := range cached.types {
		inst := local.instance
		inst.TNest = make(typesutil.TypeList, local.params.Len())
		for j := 0; j < local.params.Len(); j++ {
			inst.TNest[j] = fc.typeResolver.Substitute(local.params.At(j))
		}
		instances[i] = inst
	}
	return instances
}

func collectLocalAnonTypes(ty types.Type) []localAnonType {
	var instances []localAnonType
	seen := make(map[types.Type]bool)
	var visit func(types.Type)
	tuple := func(t *types.Tuple) {
		for i := 0; i < t.Len(); i++ {
			visit(t.At(i).Type())
		}
	}
	visit = func(t types.Type) {
		if t == nil || seen[t] {
			return
		}
		seen[t] = true
		switch t := t.(type) {
		case *types.Named:
			args := make(typesutil.TypeList, 0, t.TypeArgs().Len())
			for i := 0; i < t.TypeArgs().Len(); i++ {
				args = append(args, t.TypeArgs().At(i))
				visit(t.TypeArgs().At(i))
			}
			if fn := typeparams.FindNestingFunc(t.Obj()); fn != nil && fn.Scope().Contains(t.Obj().Pos()) {
				tp := typeparams.SignatureTypeParams(fn.Type().(*types.Signature))
				if tp.Len() > 0 {
					instances = append(instances, localAnonType{
						instance: typeparams.Instance{Object: t.Obj(), TArgs: args},
						params:   tp,
					})
				}
			}
		case *types.Array:
			visit(t.Elem())
		case *types.Pointer:
			visit(t.Elem())
		case *types.Slice:
			visit(t.Elem())
		case *types.Chan:
			visit(t.Elem())
		case *types.Map:
			visit(t.Key())
			visit(t.Elem())
		case *types.Struct:
			for i := 0; i < t.NumFields(); i++ {
				visit(t.Field(i).Type())
			}
		case *types.Signature:
			tuple(t.Params())
			tuple(t.Results())
		case *types.Interface:
			for i := 0; i < t.NumMethods(); i++ {
				visit(t.Method(i).Type())
			}
		}
	}
	visit(ty)
	return instances
}

func sameInstances(a, b []typeparams.Instance) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i].Object != b[i].Object || !a[i].TArgs.Equal(b[i].TArgs) || !a[i].TNest.Equal(b[i].TNest) {
			return false
		}
	}
	return true
}
