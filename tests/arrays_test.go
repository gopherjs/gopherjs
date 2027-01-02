package tests

import (
	"fmt"
	"reflect"
	"testing"
	"unsafe"
)

func TestArrayPointer(t *testing.T) {
	t.Run("nil", func(t *testing.T) {
		var p1 *[1]int
		if p1 != nil {
			t.Errorf("Zero-value array pointer is not equal to nil: %v", p1)
		}

		var p2 *[1]int = nil
		if p2 != nil {
			t.Errorf("Nil array pointer is not equal to nil: %v", p2)
		}

		p3 := func() *[1]int { return nil }()
		if p3 != nil {
			t.Errorf("Nil array pointer returned from function is not equal to nil: %v", p3)
		}

		if p1 != p3 || p1 != p2 || p2 != p3 {
			t.Errorf("Nil pointers are not equal to each other: %v %v %v", p1, p2, p3)
		}

		if v := reflect.ValueOf(p1); !v.IsNil() {
			t.Errorf("reflect.Value.IsNil() is false for a nil pointer: %v %v", p1, v)
		}

		type arr *[1]int
		var p4 arr = nil

		if v := reflect.ValueOf(p4); !v.IsNil() {
			t.Errorf("reflect.Value.IsNil() is false for a nil pointer: %v %v", p4, v)
		}
	})

	t.Run("convert-named-pointer", func(t *testing.T) {
		type ptr *[1]int
		var p *[1]int
		if ptr(p) != nil {
			t.Error("converting a nil array pointer to a named pointer lost nil")
		}
		var q ptr
		if (*[1]int)(q) != nil {
			t.Error("converting a nil named pointer to an array pointer lost nil")
		}

		var named ptr = p
		var unnamed *[1]int = q
		if named != nil || unnamed != nil {
			t.Error("assigning a nil array pointer lost nil")
		}

		a := [1]int{1}
		calls := 0
		next := func() *[1]int {
			calls++
			return &a
		}
		q = ptr(next())
		q[0] = 2
		if calls != 1 || a[0] != 2 || (*[1]int)(q) != &a {
			t.Errorf("conversion did not preserve the pointer: calls=%d, array=%v", calls, a)
		}
	})

	t.Run("pointer-dereference", func(t *testing.T) {
		a1 := [1]int{42}
		aPtr := &a1
		a2 := *aPtr
		if !reflect.DeepEqual(a1, a2) {
			t.Errorf("Array after pointer dereferencing is not equal to the original: %v != %v", a1, a2)
			t.Logf("Pointer: %v", aPtr)
		}
	})

	t.Run("interface-and-back", func(t *testing.T) {
		type arr *[1]int
		tests := []struct {
			name string
			a    arr
		}{{
			name: "not nil",
			a:    &[1]int{42},
		}, {
			name: "nil",
			a:    nil,
		}}
		for _, test := range tests {
			a1 := test.a
			i := any(a1)
			a2 := i.(arr)

			if a1 != a2 {
				t.Errorf("Array pointer is not equal to itself after interface conversion: %v != %v", a1, a2)
				println(a1, a2)
			}
		}
	})

	t.Run("reflect.IsNil", func(t *testing.T) {
	})
}

// The length and capacity of an array are constants, unless the argument contains
// a function call or a channel receive, or its type is a type parameter. In those
// cases the argument has to be evaluated, exactly once.
func TestArrayLenOfEvaluatedArgument(t *testing.T) {
	type named [3]int
	type namedPtr *named

	calls := 0
	array := func() [3]int { calls++; return [3]int{} }
	pointer := func() *[3]int { calls++; return &[3]int{} }
	nilPointer := func() *[3]int { calls++; return nil }
	pointerToNamed := func() *named { calls++; return &named{} }
	namedPointer := func() namedPtr { calls++; return &named{} }
	index := func() int { calls++; return 0 }
	blocking := func() [3]int {
		calls++
		ch := make(chan [3]int)
		go func() { ch <- [3]int{} }()
		return <-ch
	}
	arrays := make([][3]int, 1)

	tests := []struct {
		name string
		len  func() int
		cap  func() int
	}{{
		name: "array",
		len:  func() int { return len(array()) },
		cap:  func() int { return cap(array()) },
	}, {
		name: "dereferenced pointer",
		len:  func() int { return len(*pointer()) },
		cap:  func() int { return cap(*pointer()) },
	}, {
		name: "pointer",
		len:  func() int { return len(pointer()) },
		cap:  func() int { return cap(pointer()) },
	}, {
		name: "nil pointer",
		len:  func() int { return len(nilPointer()) },
		cap:  func() int { return cap(nilPointer()) },
	}, {
		name: "pointer to a named array",
		len:  func() int { return len(pointerToNamed()) },
		cap:  func() int { return cap(pointerToNamed()) },
	}, {
		name: "named pointer",
		len:  func() int { return len(namedPointer()) },
		cap:  func() int { return cap(namedPointer()) },
	}, {
		name: "slice element",
		len:  func() int { return len(arrays[index()]) },
		cap:  func() int { return cap(arrays[index()]) },
	}, {
		name: "blocking call",
		len:  func() int { return len(blocking()) },
		cap:  func() int { return cap(blocking()) },
	}}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			calls = 0
			if got := test.len(); got != 3 {
				t.Errorf("Got: len() = %d. Want: 3.", got)
			}
			if calls != 1 {
				t.Errorf("Got: len() evaluated its argument %d times. Want: once.", calls)
			}

			calls = 0
			if got := test.cap(); got != 3 {
				t.Errorf("Got: cap() = %d. Want: 3.", got)
			}
			if calls != 1 {
				t.Errorf("Got: cap() evaluated its argument %d times. Want: once.", calls)
			}
		})
	}

	t.Run("channel receive", func(t *testing.T) {
		ch := make(chan [3]int, 2)
		ch <- [3]int{}
		ch <- [3]int{}
		if l, c := len(<-ch), cap(<-ch); l != 3 || c != 3 {
			t.Errorf("Got: len() = %d, cap() = %d. Want: 3, 3.", l, c)
		}
		if len(ch) != 0 {
			t.Errorf("Got: %d arrays left in the channel. Want: none.", len(ch))
		}
	})
}

func lenAndCap[T [2]int | [3]int | *[2]int | *[3]int | []int](x T) [2]int {
	return [2]int{len(x), cap(x)}
}

func TestArrayLenOfTypeParameter(t *testing.T) {
	tests := []struct {
		name string
		got  [2]int
		want [2]int
	}{
		{name: "[2]int", got: lenAndCap([2]int{}), want: [2]int{2, 2}},
		{name: "[3]int", got: lenAndCap([3]int{}), want: [2]int{3, 3}},
		{name: "*[2]int", got: lenAndCap(&[2]int{}), want: [2]int{2, 2}},
		{name: "nil *[3]int", got: lenAndCap((*[3]int)(nil)), want: [2]int{3, 3}},
		{name: "[]int", got: lenAndCap(make([]int, 2, 5)), want: [2]int{2, 5}},
	}
	for _, test := range tests {
		if test.got != test.want {
			t.Errorf("Got: len() and cap() of %s are %v. Want: %v.", test.name, test.got, test.want)
		}
	}
}

func TestReflectArraySize(t *testing.T) {
	want := unsafe.Sizeof(int(0)) * 8
	if got := reflect.TypeOf([8]int{}).Size(); got != want {
		t.Errorf("array type size gave %v, want %v", got, want)
	}
}

func TestRangeArrayValues(t *testing.T) {
	type pair [2]int
	var last int

	a := pair{1, 2}
	for _, last = range a {
		a[1] = 3
	}
	if last != 2 {
		t.Errorf("range over array: got %d, want 2", last)
	}

	a = pair{1, 2}
	for _, last = range &a {
		a[1] = 3
	}
	if last != 3 {
		t.Errorf("range over pointer to array: got %d, want 3", last)
	}

	a = pair{1, 2}
	for _, last = range a[:] {
		a[1] = 4
	}
	if last != 4 {
		t.Errorf("range over slice: got %d, want 4", last)
	}
}

func TestNilPrototypeNotModifiedByPointer(t *testing.T) {
	const growth = 3

	s1 := []int(nil)
	p1 := &s1
	*p1 = make([]int, 0, growth)
	if c := cap(s1); c != growth {
		t.Errorf(`expected capacity of nil to increase to %d, got %d`, growth, c)
		println("s1:", s1)
	}

	s2 := []int(nil)
	if c := cap(s2); c != 0 {
		t.Errorf(`the capacity of nil must always be zero, it was %d`, c)
		println("s1:", s1)
		println("s2:", s2)
	}
}

func TestNilPrototypeNotModifiedByReflectGrow(t *testing.T) {
	const growth = 3

	s1 := []int(nil)
	v1 := reflect.ValueOf(&s1).Elem()
	v1.Grow(growth)
	if c := cap(s1); c != growth {
		t.Errorf(`expected capacity of nil to increase to %d, got %d`, growth, c)
		println("s1:", s1)
	}

	s2 := []int(nil)
	if c := cap(s2); c != 0 {
		t.Errorf(`the capacity of nil must always be zero, it was %d`, c)
		println("s1:", s1)
		println("s2:", s2)
	}
}

func TestConversionFromSliceToArray(t *testing.T) {
	t.Run(`nil byte slice to zero byte array`, func(t *testing.T) {
		s := []byte(nil)
		_ = [0]byte(s) // should not have runtime panic
	})

	t.Run(`empty byte slice to zero byte array`, func(t *testing.T) {
		s := []byte{}
		_ = [0]byte(s) // should not have runtime panic
	})

	t.Run(`3 byte slice to 3 byte array`, func(t *testing.T) {
		s := []byte{12, 34, 56}
		a := [3]byte(s)
		if s[0] != a[0] || s[1] != a[1] || s[2] != a[2] {
			t.Errorf("slice and array are not equal after conversion:\n\tslice: %#v\n\tarray: %#v", s, a)
		}
	})

	t.Run(`4 byte slice to 4 byte array`, func(t *testing.T) {
		s := []byte{12, 34, 56, 78}
		a := [4]byte(s)
		if s[0] != a[0] || s[1] != a[1] || s[2] != a[2] || s[3] != a[3] {
			t.Errorf("slice and array are not equal after conversion:\n\tslice: %#v\n\tarray: %#v", s, a)
		}
	})

	t.Run(`5 byte slice to 5 byte array`, func(t *testing.T) {
		s := []byte{12, 34, 56, 78, 90}
		a := [5]byte(s)
		if s[0] != a[0] || s[1] != a[1] || s[2] != a[2] || s[3] != a[3] || s[4] != a[4] {
			t.Errorf("slice and array are not equal after conversion:\n\tslice: %#v\n\tarray: %#v", s, a)
		}
	})

	t.Run(`larger 5 byte slice to smaller 4 byte array`, func(t *testing.T) {
		s := []byte{12, 34, 56, 78, 90}
		a := [4]byte(s)
		if s[0] != a[0] || s[1] != a[1] || s[2] != a[2] || s[3] != a[3] {
			t.Errorf("slice and array are not equal after conversion:\n\tslice: %#v\n\tarray: %#v", s, a)
		}
	})

	t.Run(`larger 4 byte slice to smaller zero byte array`, func(t *testing.T) {
		s := []byte{12, 34, 56, 78}
		_ = [0]byte(s) // should not have runtime panic
	})

	t.Run(`smaller 3 byte slice to larger 4 byte array`, func(t *testing.T) {
		defer func() {
			if r := recover(); r != nil {
				err := fmt.Sprintf(`%v`, r)
				exp := `runtime error: cannot convert slice with length 3 to array or pointer to array with length 4`
				if err != exp {
					t.Error(`unexpected panic message:`, r)
					t.Log("\texpected:", exp)
				}
			}
		}()

		s := []byte{12, 34, 56}
		a := [4]byte(s)
		t.Errorf("expected a runtime panic:\n\tslice: %#v\n\tarray: %#v", s, a)
	})

	t.Run(`nil byte slice to 5 byte array`, func(t *testing.T) {
		defer func() {
			if r := recover(); r != nil {
				err := fmt.Sprintf(`%v`, r)
				exp := `runtime error: cannot convert slice with length 0 to array or pointer to array with length 5`
				if err != exp {
					t.Error(`unexpected panic message:`, r)
					t.Log("\texpected:", exp)
				}
			}
		}()

		s := []byte(nil)
		a := [5]byte(s)
		t.Errorf("expected a runtime panic:\n\tslice: %#v\n\tarray: %#v", s, a)
	})

	type Cat struct {
		name string
		age  int
	}
	cats := []Cat{
		{name: "Tom", age: 3},
		{name: "Jonesy", age: 5},
		{name: "Sylvester", age: 7},
		{name: "Rita", age: 2},
	}

	t.Run(`4 Cat slice to 4 Cat array`, func(t *testing.T) {
		s := cats
		a := [4]Cat(s)
		if s[0] != a[0] || s[1] != a[1] || s[2] != a[2] || s[3] != a[3] {
			t.Errorf("slice and array are not equal after conversion:\n\tslice: %#v\n\tarray: %#v", s, a)
		}
	})

	t.Run(`4 *Cat slice to 4 *Cat array`, func(t *testing.T) {
		s := []*Cat{&cats[0], &cats[1], &cats[2], &cats[3]}
		a := [4]*Cat(s)
		if s[0] != a[0] || s[1] != a[1] || s[2] != a[2] || s[3] != a[3] {
			t.Errorf("slice and array are not equal after conversion:\n\tslice: %#v\n\tarray: %#v", s, a)
		}
	})
}

type (
	point struct{ name string }
	table [3]*point
)

func (t *table) getPointName(i int) string {
	return t[i-1].name
}

func (t *table) getNextTable() *table {
	tables := unsafe.Slice(t, 2)
	return &tables[1]
}

// TestTableArrayAccess is checking that an `$indexPtr` for an array in the slice/array,
// gotten from `tables[0]` being used as receiver `*table`, can then be indexed correctly
// with `t[i-1]`. To index correctly the `$indexPtr` that points to an array needs to
// decorate the array with $get/$set/$target/$index, so that unsafe.Slice still works
// but so do the indexer on the `$indexPtr`.
func TestTableArrayAccess(t *testing.T) {
	tables := &[4]table{}
	tables[0] = table{
		&point{name: `zero`},
		&point{name: `one`},
		&point{name: `two`},
	}
	tables[1] = table{
		&point{name: `three`},
		&point{name: `four`},
		&point{name: `five`},
	}

	if want, got := `zero`, tables[0].getPointName(1); got != want {
		t.Errorf("first point's name was unexpected:\n\twant: %q\n\tgot:  %q", want, got)
	}

	nextTable := tables[0].getNextTable()
	if want, got := `four`, nextTable.getPointName(2); got != want {
		t.Errorf("first point's name was unexpected:\n\twant: %q\n\tgot:  %q", want, got)
	}
}

// https://github.com/gopherjs/gopherjs/issues/773
func TestReflectChanOfArrays(t *testing.T) {
	want := [2]string{"Hello", "World"}
	ch := make(chan [2]string, 2)
	rch := reflect.ValueOf(ch)

	a := want
	v := reflect.ValueOf(&a).Elem()
	rch.Send(v)
	reflect.Select([]reflect.SelectCase{{Dir: reflect.SelectSend, Chan: rch, Send: v}})
	a[0] = "Goodbye" // Must not change the values already sent.

	if got, ok := rch.Recv(); !ok || got.Interface() != want {
		t.Errorf("Recv() gave %v, %t, want %v, true", got, ok, want)
	}
	_, got, ok := reflect.Select([]reflect.SelectCase{{Dir: reflect.SelectRecv, Chan: rch}})
	if !ok || got.Interface() != want {
		t.Errorf("Select() gave %v, %t, want %v, true", got, ok, want)
	}

	if reflect.ValueOf((chan [2]string)(nil)).TrySend(v) {
		t.Error("TrySend() on a nil channel gave true, want false")
	}
}
