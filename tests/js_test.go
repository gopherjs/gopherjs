//go:build js && !wasm

package tests_test

import (
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"
	"unsafe"

	"github.com/google/go-cmp/cmp"

	"github.com/gopherjs/gopherjs/js"
)

var dummys = js.Global.Call("eval", `({
	someBool: true,
	someString: "abc\u1234",
	someInt: 42,
	someFloat: 42.123,
	someArray: [41, 42, 43],
	add: function(a, b) {
		return a + b;
	},
	mapArray: function(array, f) {
		var newArray = new Array(array.length);
		for (var i = 0; i < array.length; i++) {
			newArray[i] = f(array[i]);
		}
		return newArray;
	},
	toUnixTimestamp: function(d) {
		return d.getTime() / 1000;
	},
	testField: function(o) {
		return o.Field;
	},
	testMethod: function(o) {
		return o.Method(42);
	},
	isEqual: function(a, b) {
		return a === b;
	},
	call: function(f, a) {
		f(a);
	},
	return: function(x) {
		return x;
	},
})`)

func TestBool(t *testing.T) {
	e := true
	o := dummys.Get("someBool")
	if v := o.Bool(); v != e {
		t.Errorf("expected %#v, got %#v", e, v)
	}
	if i := o.Interface().(bool); i != e {
		t.Errorf("expected %#v, got %#v", e, i)
	}
	if dummys.Set("otherBool", e); dummys.Get("otherBool").Bool() != e {
		t.Fail()
	}
}

func TestStr(t *testing.T) {
	e := "abc\u1234"
	o := dummys.Get("someString")
	if v := o.String(); v != e {
		t.Errorf("expected %#v, got %#v", e, v)
	}
	if i := o.Interface().(string); i != e {
		t.Errorf("expected %#v, got %#v", e, i)
	}
	if dummys.Set("otherString", e); dummys.Get("otherString").String() != e {
		t.Fail()
	}
}

func TestInt(t *testing.T) {
	e := 42
	o := dummys.Get("someInt")
	if v := o.Int(); v != e {
		t.Errorf("expected %#v, got %#v", e, v)
	}
	if i := int(o.Interface().(float64)); i != e {
		t.Errorf("expected %#v, got %#v", e, i)
	}
	if dummys.Set("otherInt", e); dummys.Get("otherInt").Int() != e {
		t.Fail()
	}
}

func TestFloat(t *testing.T) {
	e := 42.123
	o := dummys.Get("someFloat")
	if v := o.Float(); v != e {
		t.Errorf("expected %#v, got %#v", e, v)
	}
	if i := o.Interface().(float64); i != e {
		t.Errorf("expected %#v, got %#v", e, i)
	}
	if dummys.Set("otherFloat", e); dummys.Get("otherFloat").Float() != e {
		t.Fail()
	}
}

func TestUndefined(t *testing.T) {
	if dummys == js.Undefined || dummys.Get("xyz") != js.Undefined {
		t.Fail()
	}
}

func TestNull(t *testing.T) {
	var null *js.Object
	dummys.Set("test", nil)
	if null != nil || dummys == nil || dummys.Get("test") != nil {
		t.Fail()
	}
}

func TestLength(t *testing.T) {
	if dummys.Get("someArray").Length() != 3 {
		t.Fail()
	}
}

func TestIndex(t *testing.T) {
	if dummys.Get("someArray").Index(1).Int() != 42 {
		t.Fail()
	}
}

func TestSetIndex(t *testing.T) {
	dummys.Get("someArray").SetIndex(2, 99)
	if dummys.Get("someArray").Index(2).Int() != 99 {
		t.Fail()
	}
}

func TestCall(t *testing.T) {
	var i int64 = 40
	if dummys.Call("add", i, 2).Int() != 42 {
		t.Fail()
	}
	if dummys.Call("add", js.Global.Call("eval", "40"), 2).Int() != 42 {
		t.Fail()
	}
}

func TestInvoke(t *testing.T) {
	var i int64 = 40
	if dummys.Get("add").Invoke(i, 2).Int() != 42 {
		t.Fail()
	}
}

func TestNew(t *testing.T) {
	if js.Global.Get("Array").New(42).Length() != 42 {
		t.Fail()
	}
}

type StructWithJsField1 struct {
	*js.Object
	Length int                  `js:"length"`
	Slice  func(int, int) []int `js:"slice"`
}

type StructWithJsField2 struct {
	object *js.Object           // to hide members from public API
	Length int                  `js:"length"`
	Slice  func(int, int) []int `js:"slice"`
}

type Wrapper1 struct {
	StructWithJsField1
	WrapperLength int `js:"length"`
}

type Wrapper2 struct {
	innerStruct   *StructWithJsField2
	WrapperLength int `js:"length"`
}

func TestReadingJsField(t *testing.T) {
	a := StructWithJsField1{Object: js.Global.Get("Array").New(42)}
	b := &StructWithJsField2{object: js.Global.Get("Array").New(42)}
	wa := Wrapper1{StructWithJsField1: a}
	wb := Wrapper2{innerStruct: b}
	if a.Length != 42 || b.Length != 42 || wa.Length != 42 || wa.WrapperLength != 42 || wb.WrapperLength != 42 {
		t.Fail()
	}
}

func TestWritingJsField(t *testing.T) {
	a := StructWithJsField1{Object: js.Global.Get("Object").New()}
	b := &StructWithJsField2{object: js.Global.Get("Object").New()}
	a.Length = 42
	b.Length = 42
	if a.Get("length").Int() != 42 || b.object.Get("length").Int() != 42 {
		t.Fail()
	}
}

func TestCallingJsField(t *testing.T) {
	a := &StructWithJsField1{Object: js.Global.Get("Array").New(100)}
	b := &StructWithJsField2{object: js.Global.Get("Array").New(100)}
	a.SetIndex(3, 123)
	b.object.SetIndex(3, 123)
	f := a.Slice
	a2 := a.Slice(2, 44)
	b2 := b.Slice(2, 44)
	c2 := f(2, 44)
	if len(a2) != 42 || len(b2) != 42 || len(c2) != 42 || a2[1] != 123 || b2[1] != 123 || c2[1] != 123 {
		t.Fail()
	}
}

func TestReflectionOnJsField(t *testing.T) {
	a := StructWithJsField1{Object: js.Global.Get("Array").New(42)}
	wa := Wrapper1{StructWithJsField1: a}
	if reflect.ValueOf(a).FieldByName("Length").Int() != 42 || reflect.ValueOf(&wa).Elem().FieldByName("WrapperLength").Int() != 42 {
		t.Fail()
	}
	reflect.ValueOf(&wa).Elem().FieldByName("WrapperLength").Set(reflect.ValueOf(10))
	if a.Length != 10 {
		t.Fail()
	}
}

func TestUnboxing(t *testing.T) {
	a := StructWithJsField1{Object: js.Global.Get("Object").New()}
	b := &StructWithJsField2{object: js.Global.Get("Object").New()}
	if !dummys.Call("isEqual", a, a.Object).Bool() || !dummys.Call("isEqual", b, b.object).Bool() {
		t.Fail()
	}
	wa := Wrapper1{StructWithJsField1: a}
	wb := Wrapper2{innerStruct: b}
	if !dummys.Call("isEqual", wa, a.Object).Bool() || !dummys.Call("isEqual", wb, b.object).Bool() {
		t.Fail()
	}
}

func TestBoxing(t *testing.T) {
	o := js.Global.Get("Object").New()
	dummys.Call("call", func(a StructWithJsField1) {
		if a.Object != o {
			t.Fail()
		}
	}, o)
	dummys.Call("call", func(a *StructWithJsField2) {
		if a.object != o {
			t.Fail()
		}
	}, o)
	dummys.Call("call", func(a Wrapper1) {
		if a.Object != o {
			t.Fail()
		}
	}, o)
	dummys.Call("call", func(a Wrapper2) {
		if a.innerStruct.object != o {
			t.Fail()
		}
	}, o)
}

func TestFunc(t *testing.T) {
	a := dummys.Call("mapArray", []int{1, 2, 3}, func(e int64) int64 { return e + 40 })
	b := dummys.Call("mapArray", []int{1, 2, 3}, func(e ...int64) int64 { return e[0] + 40 })
	if a.Index(1).Int() != 42 || b.Index(1).Int() != 42 {
		t.Fail()
	}

	add := dummys.Get("add").Interface().(func(...any) *js.Object)
	var i int64 = 40
	if add(i, 2).Int() != 42 {
		t.Fail()
	}
}

func TestDate(t *testing.T) {
	d := time.Date(2013, time.August, 27, 22, 25, 11, 0, time.UTC)
	if dummys.Call("toUnixTimestamp", d).Int() != int(d.Unix()) {
		t.Fail()
	}

	d2 := js.Global.Get("Date").New(d.UnixNano() / 1000000).Interface().(time.Time)
	if !d2.Equal(d) {
		t.Fail()
	}
}

// https://github.com/gopherjs/gopherjs/issues/287
func TestInternalizeDate(t *testing.T) {
	a := time.Unix(0, (123 * time.Millisecond).Nanoseconds())
	var b time.Time
	js.Global.Set("internalizeDate", func(t time.Time) { b = t })
	js.Global.Call("eval", "(internalizeDate(new Date(123)))")
	if a != b {
		t.Fail()
	}
}

func TestInternalizeStruct(t *testing.T) {
	type Person struct {
		Name string
		Age  int
	}
	var a, expected Person
	expected = Person{Name: "foo", Age: 952}

	js.Global.Set("return_person", func(p *Person) *Person {
		if p == nil {
			t.Fail()
			return nil
		}
		a = *p
		return p
	})

	js.Global.Call("eval", "return_person({Name: 'foo', Age: 952})")
	if diff := cmp.Diff(a, expected); diff != "" {
		t.Errorf("Mismatch (-want +got):\n%s", diff)
	}
}

func TestInternalizeStructUnexportedFields(t *testing.T) {
	type Person struct {
		Name string
		age  int
	}
	var a, expected Person
	expected = Person{Name: "foo", age: 0}
	js.Global.Set("return_person", func(p *Person) *Person {
		a = *p
		return p
	})

	js.Global.Call("eval", "return_person({Name: 'foo', age: 952})")

	// Manually check unexported fields
	if a.age != expected.age {
		t.Errorf("Mismatch in age: got %v, want %v", a.age, expected.age)
	}

	// Check exported fields using cmp.Diff
	if diff := cmp.Diff(a.Name, expected.Name); diff != "" {
		t.Errorf("Mismatch in Name (-want +got):\n%s", diff)
	}
}

func TestInternalizeStructNested(t *testing.T) {
	type FullName struct {
		FirstName string
		LastName  string
	}
	type Person struct {
		Name string
		Age  int
		F    FullName
	}
	var a, expected Person
	expected = Person{Name: "foo", Age: 952, F: FullName{FirstName: "John", LastName: "Doe"}}

	js.Global.Set("return_person", func(p *Person) *Person {
		a = *p
		return p
	})

	js.Global.Call("eval", "return_person({Name: 'foo', Age: 952, F: {FirstName: 'John', LastName: 'Doe'}})")
	if diff := cmp.Diff(a, expected); diff != "" {
		t.Errorf("Mismatch (-want +got):\n%s", diff)
	}
}

func TestInternalizeArrayOfStructs(t *testing.T) {
	type Person struct {
		Name string
		Age  int
	}
	type ArrayOfStructs struct {
		People []Person
	}
	var a, expected ArrayOfStructs
	expected = ArrayOfStructs{People: []Person{{Name: "Alice", Age: 30}, {Name: "Bob", Age: 40}}}

	js.Global.Set("return_people_array", func(p ArrayOfStructs) ArrayOfStructs {
		a = p
		return p
	})

	js.Global.Call("eval", `return_people_array({People: [{Name: "Alice", Age: 30}, {Name: "Bob", Age: 40}]})`)
	if diff := cmp.Diff(a, expected); diff != "" {
		t.Errorf("Mismatch (-want +got):\n%s", diff)
	}
}

func TestEquality(t *testing.T) {
	if js.Global.Get("Array") != js.Global.Get("Array") || js.Global.Get("Array") == js.Global.Get("String") {
		t.Fail()
	}
	type S struct{ *js.Object }
	o1 := js.Global.Get("Object").New()
	o2 := js.Global.Get("Object").New()
	a := S{o1}
	b := S{o1}
	c := S{o2}
	if a != b || a == c {
		t.Fail()
	}
}

func TestUndefinedEquality(t *testing.T) {
	var ui any = js.Undefined
	if ui != js.Undefined {
		t.Fail()
	}
}

func TestInterfaceEquality(t *testing.T) {
	o := js.Global.Get("Object").New()
	var i any = o
	if i != o {
		t.Fail()
	}
}

func TestUndefinedInternalization(t *testing.T) {
	undefinedEqualsJsUndefined := func(i any) bool {
		return i == js.Undefined
	}
	js.Global.Set("undefinedEqualsJsUndefined", undefinedEqualsJsUndefined)
	if !js.Global.Call("eval", "(undefinedEqualsJsUndefined(undefined))").Bool() {
		t.Fail()
	}
}

func TestSameFuncWrapper(t *testing.T) {
	a := func(_ string) {} // string argument to force wrapping
	b := func(_ string) {} // string argument to force wrapping
	if !dummys.Call("isEqual", a, a).Bool() || dummys.Call("isEqual", a, b).Bool() {
		t.Fail()
	}
	if !dummys.Call("isEqual", somePackageFunction, somePackageFunction).Bool() {
		t.Fail()
	}
	if !dummys.Call("isEqual", (*T).someMethod, (*T).someMethod).Bool() {
		t.Fail()
	}
	t1 := &T{}
	t2 := &T{}
	if !dummys.Call("isEqual", t1.someMethod, t1.someMethod).Bool() || dummys.Call("isEqual", t1.someMethod, t2.someMethod).Bool() {
		t.Fail()
	}
}

func somePackageFunction(_ string) {
}

type T struct{}

func (t *T) someMethod() {
	println(42)
}

func TestError(t *testing.T) {
	defer func() {
		err := recover()
		if err == nil {
			t.Fail()
		}
		if _, ok := err.(error); !ok {
			t.Fail()
		}
		jsErr, ok := err.(*js.Error)
		if !ok || !strings.Contains(jsErr.Error(), "throwsError") {
			t.Fail()
		}
	}()
	js.Global.Get("notExisting").Call("throwsError")
}

type F struct {
	Field int
}

func (f F) NonPoint() int {
	return 10
}

func (f *F) Point() int {
	return 20
}

func TestExternalizeField(t *testing.T) {
	if dummys.Call("testField", map[string]int{"Field": 42}).Int() != 42 {
		t.Fail()
	}
	if dummys.Call("testField", F{42}).Int() != 42 {
		t.Fail()
	}
}

func TestMakeFunc(t *testing.T) {
	o := js.Global.Get("Object").New()
	for i := 3; i < 5; i++ {
		x := i
		if i == 4 {
			break
		}
		o.Set("f", js.MakeFunc(func(this *js.Object, arguments []*js.Object) any {
			if this != o {
				t.Fail()
			}
			if len(arguments) != 2 || arguments[0].Int() != 1 || arguments[1].Int() != 2 {
				t.Fail()
			}
			return x
		}))
	}
	if o.Call("f", 1, 2).Int() != 3 {
		t.Fail()
	}
}

type M struct {
	Struct  F
	Pointer *F
	Array   [1]F
	Slice   []*F
	Name    string
	f       int
}

func (m *M) Method(a any) map[string]string {
	if a.(map[string]any)["x"].(float64) != 1 || m.f != 42 {
		return nil
	}
	return map[string]string{
		"y": "z",
	}
}

func (m *M) GetF() F {
	return m.Struct
}

func (m *M) GetFPointer() *F {
	return m.Pointer
}

func (m *M) ParamMethod(v *M) string {
	return v.Name
}

func (m *M) Field() string {
	return "rubbish"
}

func (m M) NonPointField() string {
	return "sensible"
}

func TestMakeWrapper(t *testing.T) {
	m := &M{f: 42}
	if !js.Global.Call("eval", `(function(m) { return m.Method({x: 1})["y"] === "z"; })`).Invoke(js.MakeWrapper(m)).Bool() {
		t.Fail()
	}

	if js.MakeWrapper(m).Interface() != m {
		t.Fail()
	}
}

func TestMakeFullWrapperType(t *testing.T) {
	m := &M{f: 42}
	f := func(m *M) {
		if m.f != 42 {
			t.Fail()
		}
	}

	js.Global.Call("eval", `(function(f, m) { f(m); })`).Invoke(f, js.MakeFullWrapper(m))
	want := "github.com/gopherjs/gopherjs/tests_test.*M"
	if got := js.MakeFullWrapper(m).Get("$type").String(); got != want {
		t.Errorf("wanted type string %q; got %q", want, got)
	}
}

func TestMakeFullWrapperGettersAndSetters(t *testing.T) {
	f := &F{Field: 50}
	m := &M{
		Name:    "Gopher",
		Struct:  F{Field: 42},
		Pointer: f,
		Array:   [1]F{{Field: 42}},
		Slice:   []*F{f},
	}

	const globalVar = "TestMakeFullWrapper_w1"

	eval := func(s string, v ...any) *js.Object {
		return js.Global.Call("eval", s).Invoke(v...)
	}
	call := func(s string, v ...any) *js.Object {
		return eval(fmt.Sprintf(`(function(g) { return g["%v"]%v; })`, globalVar, s), js.Global).Invoke(v...)
	}
	get := func(s string) *js.Object {
		return eval(fmt.Sprintf(`(function(g) { return g["%v"]%v; })`, globalVar, s), js.Global)
	}
	set := func(s string, v any) {
		eval(fmt.Sprintf(`(function(g, v) { g["%v"]%v = v; })`, globalVar, s), js.Global, v)
	}

	w1 := js.MakeFullWrapper(m)
	{
		w2 := js.MakeFullWrapper(m)

		// we expect that MakeFullWrapper produces a different value each time
		if eval(`(function(o, p) { return o === p; })`, w1, w2).Bool() {
			t.Fatalf("w1 equalled w2 when we didn't expect it to")
		}
	}

	set("", w1)

	{
		prop := ".Name"
		want := m.Name
		if got := get(prop).String(); got != want {
			t.Fatalf("wanted w1%v to be %v; got %v", prop, want, got)
		}
		newVal := "JS"
		set(prop, newVal)
		if got := m.Name; got != newVal {
			t.Fatalf("wanted m%v to be %v; got %v", prop, newVal, got)
		}
	}
	{
		prop := ".Struct.Field"
		want := m.Struct.Field
		if got := get(prop).Int(); got != want {
			t.Fatalf("wanted w1%v to be %v; got %v", prop, want, got)
		}
		newVal := 40
		set(prop, newVal)
		if got := m.Struct.Field; got == newVal {
			t.Fatalf("wanted m%v not to be %v; but was", prop, newVal)
		}
	}
	{
		prop := ".Pointer.Field"
		want := m.Pointer.Field
		if got := get(prop).Int(); got != want {
			t.Fatalf("wanted w1%v to be %v; got %v", prop, want, got)
		}
		newVal := 40
		set(prop, newVal)
		if got := m.Pointer.Field; got != newVal {
			t.Fatalf("wanted m%v to be %v; got %v", prop, newVal, got)
		}
	}
	{
		prop := ".Array[0].Field"
		want := m.Array[0].Field
		if got := get(prop).Int(); got != want {
			t.Fatalf("wanted w1%v to be %v; got %v", prop, want, got)
		}
		newVal := 40
		set(prop, newVal)
		if got := m.Array[0].Field; got == newVal {
			t.Fatalf("wanted m%v not to be %v; but was", prop, newVal)
		}
	}
	{
		prop := ".Slice[0].Field"
		want := m.Slice[0].Field
		if got := get(prop).Int(); got != want {
			t.Fatalf("wanted w1%v to be %v; got %v", prop, want, got)
		}
		newVal := 40
		set(prop, newVal)
		if got := m.Slice[0].Field; got != newVal {
			t.Fatalf("wanted m%v to be %v; got %v", prop, newVal, got)
		}
	}
	{
		prop := ".GetF().Field"
		want := m.Struct.Field
		if got := get(prop).Int(); got != want {
			t.Fatalf("wanted w1%v to be %v; got %v", prop, want, got)
		}
		newVal := 105
		set(prop, newVal)
		if got := m.Struct.Field; got == newVal {
			t.Fatalf("wanted m%v not to be %v; but was", prop, newVal)
		}
	}
	{
		method := ".ParamMethod"
		want := method
		m.Name = want
		if got := call(method, get("")).String(); got != want {
			t.Fatalf("wanted w1%v() to be %v; got %v", method, want, got)
		}
	}
}

func TestCallWithNull(t *testing.T) {
	c := make(chan int, 1)
	js.Global.Set("test", func() {
		c <- 42
	})
	js.Global.Get("test").Call("call", nil)
	if <-c != 42 {
		t.Fail()
	}
}

func TestReflection(t *testing.T) {
	o := js.Global.Call("eval", "({ answer: 42 })")
	if reflect.ValueOf(o).Interface().(*js.Object) != o {
		t.Fail()
	}

	type S struct {
		Field *js.Object
	}
	s := S{o}

	v := reflect.ValueOf(&s).Elem()
	if v.Field(0).Interface().(*js.Object).Get("answer").Int() != 42 {
		t.Fail()
	}
	if v.Field(0).MethodByName("Get").Call([]reflect.Value{reflect.ValueOf("answer")})[0].Interface().(*js.Object).Int() != 42 {
		t.Fail()
	}
	v.Field(0).Set(reflect.ValueOf(js.Global.Call("eval", "({ answer: 100 })")))
	if s.Field.Get("answer").Int() != 100 {
		t.Fail()
	}

	if fmt.Sprintf("%+v", s) != "{Field:[object Object]}" {
		t.Fail()
	}
}

func TestJSObjectPointerConversion(t *testing.T) {
	type ref *js.Object
	obj := js.Global.Get("Object").New()
	obj.Set("n", 7)

	var r ref = obj
	var assigned *js.Object = r
	for name, got := range map[string]*js.Object{
		"conversion": (*js.Object)(ref(obj)),
		"assignment": assigned,
		"literal":    []*js.Object{[]ref{obj}[0]}[0],
	} {
		if got != obj {
			t.Errorf("%s changed object identity", name)
		}
		if n := got.Get("n").Int(); n != 7 {
			t.Errorf("%s: got n = %d, want 7", name, n)
		}
	}

	var zero ref
	if (*js.Object)(zero) != nil || ref((*js.Object)(nil)) != nil {
		t.Error("conversion changed nil")
	}
	if (*js.Object)(ref(js.Undefined)) != js.Undefined {
		t.Error("conversion changed undefined")
	}
}

func TestJSObjectPointerInterface(t *testing.T) {
	type ref *js.Object
	obj := js.Global.Get("Object").New()

	t.Run("should keep its defined type when stored in an interface", func(t *testing.T) {
		var i interface{} = ref(obj)

		if _, ok := i.(ref); !ok {
			t.Error("type assertion to ref failed")
		}
		switch i.(type) {
		case ref:
		default:
			t.Error("type switch did not match ref")
		}
		if i != interface{}(ref(obj)) {
			t.Error("not equal to the same ref in another interface")
		}
	})

	t.Run("should preserve the value when unboxed", func(t *testing.T) {
		for _, want := range []*js.Object{obj, nil, js.Undefined} {
			var i interface{} = ref(want)
			if got, ok := i.(ref); !ok || (*js.Object)(got) != want {
				t.Error("type assertion changed the value")
			}
			switch got := i.(type) {
			case ref:
				if (*js.Object)(got) != want {
					t.Error("type switch changed the value")
				}
			default:
				t.Error("type switch did not match ref")
			}
			if i == interface{}(want) {
				t.Error("ref and *js.Object should have different dynamic types")
			}
		}
	})

	t.Run("should retain the type through reflection", func(t *testing.T) {
		var i interface{} = ref(obj)
		if got, ok := reflect.ValueOf(i).Interface().(ref); !ok || (*js.Object)(got) != obj {
			t.Error("reflect round trip changed the type or value")
		}
	})
}

func TestNil(t *testing.T) {
	type S struct{ X int }
	var s *S
	if !dummys.Call("isEqual", s, nil).Bool() {
		t.Fail()
	}

	type T struct{ Field *S }
	if dummys.Call("testField", T{}) != nil {
		t.Fail()
	}
}

func TestNewArrayBuffer(t *testing.T) {
	b := []byte("abcd")
	a := js.NewArrayBuffer(b[1:3])
	if a.Get("byteLength").Int() != 2 {
		t.Fail()
	}
}

func TestExternalize(t *testing.T) {
	fn := js.Global.Call("eval", "(function(x) { return JSON.stringify(x); })")

	tests := []struct {
		name  string
		input any
		want  string
	}{
		{
			name:  "bool",
			input: true,
			want:  "true",
		},
		{
			name:  "nil map",
			input: func() map[string]string { return nil }(),
			want:  "null",
		},
		{
			name:  "empty map",
			input: map[string]string{},
			want:  "{}",
		},
		{
			name:  "nil slice",
			input: func() []string { return nil }(),
			want:  "null",
		},
		{
			name:  "empty slice",
			input: []string{},
			want:  "[]",
		},
		{
			name:  "empty struct",
			input: struct{}{},
			want:  "{}",
		},
		{
			name:  "nil pointer",
			input: func() *int { return nil }(),
			want:  "null",
		},
		{
			name:  "nil func",
			input: func() func() { return nil }(),
			want:  "null",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := fn.Invoke(tt.input).String()
			if result != tt.want {
				t.Errorf("Unexpected result %q != %q", result, tt.want)
			}
		})
	}
}

func TestInternalizeSlice(t *testing.T) {
	tests := []struct {
		name string
		init []int
		want string
	}{
		{
			name: `nil slice`,
			init: []int(nil),
			want: `[]int(nil)`,
		},
		{
			name: `empty slice`,
			init: []int{},
			want: `[]int{}`,
		},
		{
			name: `non-empty slice`,
			init: []int{42, 53, 64},
			want: `[]int{42, 53, 64}`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := struct {
				*js.Object
				V []int `js:"V"` // V is externalized
			}{Object: js.Global.Get("Object").New()}
			b.V = tt.init

			result := fmt.Sprintf(`%#v`, b.V) // internalize b.V
			if result != tt.want {
				t.Errorf(`Unexpected result %q != %q`, result, tt.want)
			}
		})
	}
}

func TestInternalizeExternalizeNull(t *testing.T) {
	type S struct {
		*js.Object
	}
	r := js.Global.Call("eval", "(function(f) { return f(null); })").Invoke(func(s S) S {
		if s.Object != nil {
			t.Fail()
		}
		return s
	})
	if r != nil {
		t.Fail()
	}
}

func TestInternalizeExternalizeUndefined(t *testing.T) {
	type S struct {
		*js.Object
	}
	r := js.Global.Call("eval", "(function(f) { return f(undefined); })").Invoke(func(s S) S {
		if s.Object != js.Undefined {
			t.Fail()
		}
		return s
	})
	if r != js.Undefined {
		t.Fail()
	}
}

func TestDereference(t *testing.T) {
	s := *dummys
	p := &s
	if p != dummys {
		t.Fail()
	}
}

func TestSurrogatePairs(t *testing.T) {
	js.Global.Set("str", "\U0001F600")
	str := js.Global.Get("str")
	if str.Get("length").Int() != 2 || str.Call("charCodeAt", 0).Int() != 55357 || str.Call("charCodeAt", 1).Int() != 56832 {
		t.Fail()
	}
	if str.String() != "\U0001F600" {
		t.Fail()
	}
}

func TestUint8Array(t *testing.T) {
	uint8Array := js.Global.Get("Uint8Array")
	if dummys.Call("return", []byte{}).Get("constructor") != uint8Array {
		t.Errorf("Empty byte array is not externalized as a Uint8Array")
	}
	if dummys.Call("return", []byte{0x01}).Get("constructor") != uint8Array {
		t.Errorf("Non-empty byte array is not externalized as a Uint8Array")
	}
}

func TestTypeSwitchJSObject(t *testing.T) {
	obj := js.Global.Get("Object").New()
	obj.Set("foo", "bar")

	want := "bar"

	if got := obj.Get("foo").String(); got != want {
		t.Errorf("Direct access to *js.Object field gave %q, want %q", got, want)
	}

	var x any = obj

	switch x := x.(type) {
	case *js.Object:
		if got := x.Get("foo").String(); got != want {
			t.Errorf("Value passed through interface and type switch gave %q, want %q", got, want)
		}
	}

	if y, ok := x.(*js.Object); ok {
		if got := y.Get("foo").String(); got != want {
			t.Errorf("Value passed through interface and type assert gave %q, want %q", got, want)
		}
	}
}

func TestStructWithNonIdentifierJSTag(t *testing.T) {
	type S struct {
		*js.Object
		Name string `js:"@&\"'<>//my name"`
	}
	s := S{Object: js.Global.Get("Object").New()}

	// externalise a value via field
	s.Name = "Paul"

	// internalise via field
	got := s.Name
	if want := "Paul"; got != want {
		t.Errorf("value via field with non-identifier js tag gave %q, want %q", got, want)
	}

	// verify we can do a Get with the struct tag
	got = s.Get("@&\"'<>//my name").String()
	if want := "Paul"; got != want {
		t.Errorf("value via js.Object.Get gave %q, want %q", got, want)
	}
}

func TestSliceData(t *testing.T) {
	t.Run(`nil slice`, func(t *testing.T) {
		s0 := []int(nil)
		sd0 := unsafe.SliceData(s0)
		if sd0 != nil {
			t.Error(`slice data for nil slice was not nil`)
		}
		sx0 := unsafe.Slice(sd0, 0)
		if sx0 != nil {
			t.Error(`expected nil slice data to create a nil slice`)
		}
	})

	t.Run(`empty slice`, func(t *testing.T) {
		s1 := []int{}
		sd1 := unsafe.SliceData(s1)
		if sd1 == nil {
			t.Error(`slice data for empty slice was nil`)
		}
		sx1 := unsafe.Slice(sd1, 0)
		if sx1 == nil {
			t.Error(`expected an empty slice data to create an empty slice, not a nil slice`)
		}
		if got := len(sx1); got != 0 {
			t.Errorf(`expected the empty slice to have a length of zero but got %d`, got)
		}
	})

	t.Run(`variable offset`, func(t *testing.T) {
		s2 := []int{1, 2, 3}
		for off := range s2 {
			s2b := s2[off:]
			sd2 := unsafe.SliceData(s2b)
			if sd2 == nil {
				t.Errorf(`slice data for non-empty slice offset to %d was nil`, off)
			}
			ln := len(s2) - off
			sx2 := unsafe.Slice(sd2, ln)
			if got := len(sx2); ln != got {
				t.Errorf(`expected slice offset to %d to have a length of %d but got %d`, off, ln, got)
			}
			for i, got := range sx2 {
				if want := s2b[i]; want != got {
					t.Errorf(`expected slice offset to %d and set to length %d to have %d at index %d but got %d`, off, ln, want, i, got)
				}
			}
		}
	})

	t.Run(`variable length`, func(t *testing.T) {
		s3 := []int{4, 5, 6}
		sd3 := unsafe.SliceData(s3)
		if sd3 == nil {
			t.Error(`slice data for non-empty slice was nil`)
		}
		for ln := range s3 {
			sx3 := unsafe.Slice(sd3, ln)
			if got := len(sx3); got != ln {
				t.Errorf(`expected [s3] slice set to length %d to have a length of 1 but got %d`, ln, got)
			}
			for i, got := range sx3 {
				if want := s3[i]; want != got {
					t.Errorf(`expected [s3] slice set to length %d to have %d at index %d but got %d`, ln, want, i, got)
				}
			}
		}
	})
}

func TestSliceDataFromPointer(t *testing.T) {
	t.Run(`nil slice`, func(t *testing.T) {
		sd0 := (*int)(nil)
		sx0 := unsafe.Slice(sd0, 0)
		if sx0 != nil {
			t.Error(`expected nil slice data to create a nil slice`)
		}
	})

	t.Run(`empty slice`, func(t *testing.T) {
		s1 := []int{}
		sd1 := &s1
		sx1 := unsafe.Slice(sd1, 0)
		if sx1 == nil {
			t.Error(`expected an empty slice data to create an empty slice, not a nil slice`)
		}
		if got := len(sx1); got != 0 {
			t.Errorf(`expected the empty slice to have a length of zero but got %d`, got)
		}
	})

	t.Run(`variable offset`, func(t *testing.T) {
		s2 := []int{1, 2, 3}
		for off := range s2 {
			ln := len(s2) - off
			sd2 := &s2[off]
			sx2 := unsafe.Slice(sd2, ln)
			if got := len(sx2); got != ln {
				t.Errorf(`expected [s2] slice offset by %d and set to length %d to have a length of 1 but got %d`, off, ln, got)
			}
			for i, got := range sx2 {
				if want := s2[i+off]; want != got {
					t.Errorf(`expected [s2] slice offset by %d and set to length %d to have %d at index %d but got %d`, off, ln, want, i, got)
				}
			}
		}
	})

	t.Run(`variable length`, func(t *testing.T) {
		s3 := []int{4, 5, 6}
		sd3 := &s3[0]
		for ln := range s3 {
			sx3 := unsafe.Slice(sd3, ln)
			if got := len(sx3); got != ln {
				t.Errorf(`expected [s3] slice set to length %d to have a length of 1 but got %d`, ln, got)
			}
			for i, got := range sx3 {
				if want := s3[i]; want != got {
					t.Errorf(`expected [s3] slice set to length %d to have %d at index %d but got %d`, ln, want, i, got)
				}
			}
		}
	})
}

// TODO(grantnelson-wf): When calling into `unsafe.Slice` the type checker does
// not understand that `[]T` or `~[]T` is slice. This is a known issue,
// https://github.com/golang/go/issues/64406 in go1.21. The type checker was
// fixed in go1.22. Until then the following will only work if gopherjs was
// built with a go version above go1.21. Once on go1.22, this test can be restored.
/*
func TestSliceDataWithDifferentTypes(t *testing.T) {
	checkSliceDataRoundTrip(t, []bool(nil))
	checkSliceDataRoundTrip(t, []bool{})
	checkSliceDataRoundTrip(t, []bool{false})
	checkSliceDataRoundTrip(t, []bool{false, true, true, false})

	checkSliceDataRoundTrip(t, []int(nil))
	checkSliceDataRoundTrip(t, []int{})
	checkSliceDataRoundTrip(t, []int{1})
	checkSliceDataRoundTrip(t, []int{1, 2, 3, 4})

	checkSliceDataRoundTrip(t, []uint64(nil))
	checkSliceDataRoundTrip(t, []uint64{})
	checkSliceDataRoundTrip(t, []uint64{11})
	checkSliceDataRoundTrip(t, []uint64{11, 12, 13, 14})

	checkSliceDataRoundTrip(t, []string(nil))
	checkSliceDataRoundTrip(t, []string{})
	checkSliceDataRoundTrip(t, []string{``})
	checkSliceDataRoundTrip(t, []string{`cat`, `dog`, `ardvark`})

	type librarian struct{ says string }
	checkSliceDataRoundTrip(t, []librarian(nil))
	checkSliceDataRoundTrip(t, []librarian{})
	checkSliceDataRoundTrip(t, []librarian{{says: `ook`}})

	checkSliceDataRoundTrip(t, []*librarian(nil))
	checkSliceDataRoundTrip(t, []*librarian{})
	checkSliceDataRoundTrip(t, []*librarian{{says: `ook`}})
}

func checkSliceDataRoundTrip[T comparable, S ~[]T](t *testing.T, s S) {
	name := fmt.Sprintf("%T(nil)", s)
	if s != nil {
		name = fmt.Sprintf("%T[len=%d]", s, len(s))
	}

	t.Run(`data `+name, func(t *testing.T) {
		p := unsafe.SliceData(s)
		s2 := unsafe.Slice(p, len(s))
		if want, got := fmt.Sprintf("%#v", s), fmt.Sprintf("%#v", s2); got != want {
			t.Errorf(`wanted slice from sliceData syntax to be %q but got %q`, want, got)
		}
		for i, want := range s {
			if got := s2[i]; got != want {
				t.Errorf(`wanted element in slice from sliceData at index %d to be %v but got %v`, i, want, got)
			}
		}
	})

	if len(s) > 0 {
		t.Run(`ptr `+name, func(t *testing.T) {
			p := &s[0]
			s2 := unsafe.Slice(p, len(s))
			if want, got := fmt.Sprintf("%#v", s), fmt.Sprintf("%#v", s2); got != want {
				t.Errorf(`wanted slice from sliceData syntax to be %q but got %q`, want, got)
			}
			for i, want := range s {
				if got := s2[i]; got != want {
					t.Errorf(`wanted element in slice from sliceData at index %d to be %v but got %v`, i, want, got)
				}
			}
		})
	}
}
*/

func TestSliceDataEdgeCases(t *testing.T) {
	catch := func(h func()) (r string) {
		defer func() { r = fmt.Sprint(recover()) }()
		h()
		return
	}

	t.Run(`nil with length`, func(t *testing.T) {
		got := catch(func() {
			p := (*int)(nil)
			_ = unsafe.Slice(p, 4)
		})
		if want := `runtime error: unsafe.Slice: ptr is nil and len is not zero`; want != got {
			t.Errorf(`expected panic to be %q but got %q`, want, got)
		}
	})

	t.Run(`length is negative`, func(t *testing.T) {
		got := catch(func() {
			len := func() int { return -1 }()
			s := []int{7, 5, 3}
			_ = unsafe.Slice(&s[0], len)
		})
		if want := `runtime error: unsafe.Slice: len out of range`; want != got {
			t.Errorf(`expected panic to be %q but got %q`, want, got)
		}
	})

	// Go allows grabing extra memory but that is unsafe and not something we
	// can support with TypedArrays so instead it should panic for GropherJS.
	t.Run(`length too big`, func(t *testing.T) {
		got := catch(func() {
			len := func() int { return 8 }()
			s := []int{13, 11, 7}
			_ = unsafe.Slice(&s[0], len)
		})
		if want := `runtime error: unsafe.Slice: len out of range`; want != got {
			t.Errorf(`expected panic to be %q but got %q`, want, got)
		}
	})

	t.Run(`cast pointer`, func(t *testing.T) {
		type customPtr *int
		s := []int{22, 33, 55}
		p := customPtr(unsafe.SliceData(s))
		s2 := unsafe.Slice(p, len(s))
		if want, got := fmt.Sprintf("%#v", s), fmt.Sprintf("%#v", s2); got != want {
			t.Errorf(`wanted slice from sliceData syntax to be %q but got %q`, want, got)
		}
		for i, want := range s {
			if got := s2[i]; got != want {
				t.Errorf(`wanted element in slice from sliceData at index %d to be %v but got %v`, i, want, got)
			}
		}
	})
}

func TestStringData(t *testing.T) {
	t.Run(`empty string`, func(t *testing.T) {
		str := ``
		p := unsafe.StringData(str)
		s2 := unsafe.Slice(p, 0)
		if got := len(s2); got != 0 {
			t.Errorf(`expected the empty slice to have a length of zero but got %d`, got)
		}
	})

	const quote = `I have a lot of growing up to do. I realized that the other day inside my fort.`
	t.Run(`variable offset`, func(t *testing.T) {
		for off := 0; off < len(quote); off += 7 {
			sub := quote[off:]
			p := unsafe.StringData(sub)
			s2 := unsafe.String(p, len(sub))
			if s2 != sub {
				t.Errorf(`expected the string offset by %d with length %d to be %q but it was %q`, off, len(sub), sub, s2)
			}
		}
	})

	t.Run(`variable length`, func(t *testing.T) {
		for ln := 1; ln < len(quote); ln += 7 {
			sub := quote[:ln]
			p := unsafe.StringData(sub)
			s2 := unsafe.String(p, len(sub))
			if s2 != sub {
				t.Errorf(`expected the string with length %d to be %q but it was %q`, len(sub), sub, s2)
			}
		}
	})

	t.Run(`cast byte pointer`, func(t *testing.T) {
		type stringptr *byte
		p := stringptr(unsafe.StringData(quote))
		s2 := unsafe.String(p, len(quote))
		if s2 != quote {
			t.Errorf(`expected the string to be %q but it was %q`, quote, s2)
		}
		type data struct{ ptr any }
		d := data{ptr: p}
		s3 := unsafe.String(d.ptr.(stringptr), len(quote))
		if s3 != quote {
			t.Errorf(`expected the string to be %q but it was %q`, quote, s3)
		}
	})

	t.Run(`non-int length`, func(t *testing.T) {
		p := unsafe.StringData(quote)
		var length int64 = int64(len(quote))
		s2 := unsafe.String(p, length)
		if s2 != quote {
			t.Errorf(`expected the string to be %q but it was %q`, quote, s2)
		}
	})
}

func TestPointerToSliceIndex64(t *testing.T) {
	// This test repeated an issue when using an int64 index in an pointer to a
	// slice or array element causing the element to be resolved to the zero value
	// of the structure. Since int64 and uint64 are stored as an object with a
	// high/low value, we should use `%f` when creating the pattern for the
	// expression to ensure they are flattened into a num.
	// This does mean we are limited to 53 bit JS indices which is fine since
	// JS's Array will error with a RangeError if the length goes over 32 bits.
	// See https://developer.mozilla.org/en-US/docs/Web/JavaScript/Reference/Global_Objects/Array/length
	type symbol struct {
		name  string
		value int
		size  int
	}
	arr := [4]symbol{
		{name: `a12b`, value: 8, size: 8},
		{name: `a10`, value: 42, size: 64},
		{name: `b4`, value: 3, size: 16},
	}
	slc := arr[:]

	want := `&{a10 42 64}` // Must not be the zero value of the struct
	check := func(p *symbol) {
		if got := fmt.Sprintf(`%v`, p); got != want {
			t.Errorf(`expected the pointer to the struct to be %s but it was %s`, want, got)
		}
	}

	t.Run("Int64Array", func(t *testing.T) {
		var index int64 = 1
		check(&arr[index])
	})
	t.Run("Uint64Array", func(t *testing.T) {
		var index uint64 = 1
		check(&arr[index])
	})
	t.Run("Int64Slice", func(t *testing.T) {
		var index int64 = 1
		check(&slc[index])
	})
	t.Run("Uint64Slice", func(t *testing.T) {
		var index uint64 = 1
		check(&slc[index])
	})
}

func TestNowMonotonic(t *testing.T) {
	date := js.Global.Get("Date")
	origNow := date.Get("now")
	defer date.Set("now", origNow)

	t0 := time.Now()
	// Step the wall clock one hour back, as an NTP correction could.
	date.Set("now", js.Global.Call("eval", `(function(orig) { return function() { return orig.call(Date) - 3600000; }; })`).Invoke(origNow))
	t1 := time.Now()

	if d := t1.Sub(t0); d < 0 || d > time.Second {
		t.Errorf("t1.Sub(t0) = %v, want a small non-negative duration unaffected by the wall clock step", d)
	}
	if d := t1.Round(0).Sub(t0.Round(0)); d > -59*time.Minute {
		t.Errorf("wall clock difference = %v, want about -1h", d)
	}
	if d := time.Since(t0); d < 0 || d > time.Second {
		t.Errorf("time.Since(t0) = %v, want a small non-negative duration", d)
	}
}
