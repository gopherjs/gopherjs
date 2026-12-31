package tests

import (
	"reflect"
	"testing"
)

func anonymousLocalTypes[T any](t *testing.T) (reflect.Type, reflect.Type) {
	type pair [2]int
	var m [2]pair
	m[1][0] = 1
	if m[1][0] != 1 || m[0][0] != 0 {
		t.Errorf("unexpected nested array: %v", m)
	}

	type s struct{ v int }
	var a [2]s
	a[0].v = 1
	if a[0].v != 1 || a[1].v != 0 {
		t.Errorf("unexpected array of structs: %v", a)
	}

	type arr [2]int
	var v arr
	q := &v
	q[1] = 1
	if v[1] != 1 || q[1] != 1 {
		t.Errorf("unexpected value through pointer: %v", v)
	}

	if p := new(pair); p[0] != 0 {
		t.Errorf("unexpected new array: %v", p)
	}

	// Closures inside the generic function must see the same instance.
	closure := func() any { return m }
	if reflect.TypeOf(closure()) != reflect.TypeOf(m) {
		t.Error("closure produced a different array type")
	}
	return reflect.TypeOf(m), reflect.TypeOf(q)
}

func TestAnonymousTypesWithLocalTypesInGenericFunctions(t *testing.T) {
	a1, p1 := anonymousLocalTypes[int](t)
	a2, p2 := anonymousLocalTypes[int](t)
	a3, p3 := anonymousLocalTypes[string](t)
	if a1 != a2 || p1 != p2 {
		t.Errorf("same instantiation produced different types: %v, %v and %v, %v", a1, p1, a2, p2)
	}
	if a1 == a3 || p1 == p3 {
		t.Errorf("different instantiations produced the same types: %v, %v and %v, %v", a1, p1, a3, p3)
	}
	if a1.Elem() == a3.Elem() || p1.Elem() == p3.Elem() {
		t.Error("different instantiations produced the same element types")
	}
}
