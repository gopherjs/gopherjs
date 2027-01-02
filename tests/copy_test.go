package tests

import (
	"reflect"
	"testing"
)

type S struct {
	x int
}

func (a S) test(b S) {
	a.x = 0
	b.x = 0
}

type A [1]int

func (a A) test(b A) {
	a[0] = 0
	b[0] = 0
}

func TestCopyOnCall(t *testing.T) {
	{
		a := S{1}
		b := S{2}

		a.test(b)
		func() {
			defer a.test(b)
		}()

		if a.x != 1 {
			t.Error("a.x != 1")
		}
		if b.x != 2 {
			t.Error("b.x != 2")
		}
	}
	{
		a := A{1}
		b := A{2}

		a.test(b)
		func() {
			defer a.test(b)
		}()

		if a[0] != 1 {
			t.Error("a[0] != 1")
		}
		if b[0] != 2 {
			t.Error("b[0] != 2")
		}
	}
}

func TestSwap(t *testing.T) {
	{
		a := S{1}
		b := S{2}
		a, b = b, a
		if a.x != 2 || b.x != 1 {
			t.Fail()
		}
	}
	{
		a := A{1}
		b := A{2}
		a, b = b, a
		if a[0] != 2 || b[0] != 1 {
			t.Fail()
		}
	}
}

func TestComposite(t *testing.T) {
	{
		a := S{1}
		s := []S{a}
		s[0].x = 0
		if a.x != 1 {
			t.Fail()
		}
	}
	{
		a := A{1}
		s := []A{a}
		s[0][0] = 0
		if a[0] != 1 {
			t.Fail()
		}
	}
}

func TestAppend(t *testing.T) {
	{
		s := append(make([]S, 3), S{}) // cap(s) == 6
		s = s[:6]
		if s[5].x != 0 {
			t.Fail()
		}
	}

	{
		a := S{1}
		b := []S{{2}}
		s := append([]S{}, b...)
		s[0].x = 0
		if a.x != 1 || b[0].x != 2 {
			t.Fail()
		}
	}
}

type I interface {
	M() int
}

type T S

func (t T) M() int {
	return t.x
}

func TestExplicitConversion(t *testing.T) {
	coolGuy := S{x: 42}
	var i I
	i = T(coolGuy)
	if i.M() != 42 {
		t.Fail()
	}
}

func TestCopyStructByReflect(t *testing.T) {
	// https://github.com/gopherjs/gopherjs/issues/1156
	type Info struct {
		name string
	}
	a := []Info{{"A"}, {"B"}, {"C"}}
	v := reflect.ValueOf(a)
	i := v.Index(0).Interface()
	a[0] = Info{"X"}
	if got := i.(Info).name; got != "A" {
		t.Fatalf(`bad copy struct got %q, want "A"`, got)
	}
}

type incrementer interface {
	increment() int
}

type structCounter struct{ n int }

func (c structCounter) increment() int {
	c.n++
	return c.n
}

type arrayCounter [1]int

func (c arrayCounter) increment() int {
	c[0]++
	return c[0]
}

type embeddedCounter struct{ structCounter }

// https://github.com/gopherjs/gopherjs/issues/661
func TestCopyOnConversionToInterface(t *testing.T) {
	s := S{1}
	a := A{1}
	returned := func() (any, any) { return s, a }

	var s1, a1 any = s, a
	s2, a2 := any(s), any(a)
	s3, a3 := returned()
	elems := []any{s, a}
	m := map[any]any{s: a}
	c := make(chan any, 2)
	c <- s
	c <- a
	variadic := func(args ...any) []any { return args }(s, a)

	s.x = 2
	a[0] = 2

	for i, got := range []any{s1, s2, s3, elems[0], variadic[0], <-c} {
		if got != any(S{1}) {
			t.Errorf("struct %d: got %v, want {1}", i, got)
		}
	}
	for i, got := range []any{a1, a2, a3, elems[1], variadic[1], <-c, m[S{1}]} {
		if got != any(A{1}) {
			t.Errorf("array %d: got %v, want [1]", i, got)
		}
	}
}

func TestCopyReceiverOnInterfaceCall(t *testing.T) {
	s := structCounter{1}
	a := arrayCounter{1}
	e := embeddedCounter{s}

	for _, c := range []incrementer{s, a, e, &s, &a, &e} {
		methodValue := c.increment
		calls := map[string]func() int{
			"call":              func() int { return c.increment() },
			"method value":      methodValue,
			"method expression": func() int { return incrementer.increment(c) },
		}
		for name, call := range calls {
			for i := 0; i < 2; i++ {
				if got := call(); got != 2 {
					t.Errorf("%T: %s %d: got %d, want 2", c, name, i, got)
				}
			}
		}
	}
	if s.n != 1 || a[0] != 1 || e.n != 1 {
		t.Errorf("got %v, %v and %v, want {1}, [1] and {{1}}", s, a, e)
	}
}

func TestCopyReceiverOnMethodExpression(t *testing.T) {
	s := structCounter{1}
	structCounter.increment(s)
	(*structCounter).increment(&s)
	if s.n != 1 {
		t.Errorf("got %v, want {1}", s)
	}
}

func TestMethodValueKeepsReceiver(t *testing.T) {
	s := structCounter{1}
	f := s.increment
	func() {
		defer func(want int) {
			if got := f(); got != want {
				t.Errorf("got %d, want %d", got, want)
			}
		}(2)
		defer s.increment()
		s.n = 5
	}()
}
