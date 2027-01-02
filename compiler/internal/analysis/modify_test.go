package analysis

import (
	"go/ast"
	"testing"

	"github.com/gopherjs/gopherjs/internal/srctesting"
)

func TestMayModify(t *testing.T) {
	const decls = `package test

		type inner struct {
			array [2]int
			slice []int
		}

		func (i *inner) ptrMethod() {}
		func (i inner) method()     {}

		type outer struct {
			inner
			field inner
			ptr   *inner
			items map[string]int
			n     int
		}

		func use(...any) {}
		`

	tests := []struct {
		body string
		want bool
	}{
		{body: `x.n = 1`, want: true},
		{body: `x = outer{}`, want: true},
		{body: `(x.field).array[0]++`, want: true},
		{body: `_, x.n = 1, 2`, want: true},
		{body: `for x.n = range x.slice {}`, want: true},
		{body: `use(&x)`, want: true},
		{body: `use(&x.field.array[1])`, want: true},
		{body: `use(x.array[:])`, want: true},
		{body: `x.ptrMethod()`, want: true},
		{body: `f := x.field.ptrMethod; f()`, want: true},
		{body: `func() { x.n++ }()`, want: true},
		{body: `defer func() { use(x.n) }()`, want: true},

		{body: ``, want: false},
		{body: `use(x, x.n, x.array[0])`, want: false},
		{body: `y := x; y.n = 1`, want: false},
		{body: `x.slice[0] = 1`, want: false},
		{body: `x.items["a"]++`, want: false},
		{body: `x.ptr.array[0] = 1`, want: false},
		{body: `use(x.slice[:], x.ptr.array[:])`, want: false},
		{body: `x.method()`, want: false},
		{body: `x.ptr.ptrMethod()`, want: false},
		{body: `{ x := x; x.n = 1 }`, want: false},
	}

	for _, test := range tests {
		t.Run(test.body, func(t *testing.T) {
			f := srctesting.New(t)
			file := f.Parse("test.go", decls+"func (x outer) test() { "+test.body+" }")
			info, _ := f.Check("pkg/test", file)

			fun := file.Decls[len(file.Decls)-1].(*ast.FuncDecl)
			recv := info.Defs[fun.Recv.List[0].Names[0]]
			if got := MayModify(fun.Body, recv, info); got != test.want {
				t.Errorf("Got: MayModify() = %t. Want: %t.", got, test.want)
			}
		})
	}
}
