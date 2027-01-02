package tests

import (
	"bytes"
	"encoding/gob"
	"reflect"
	"testing"
	"time"
)

func testReflectNamedType[T comparable, P any](t *testing.T, want T, plain P, set func(reflect.Value, P), get func(reflect.Value) P) {
	t.Helper()
	var got T
	v := reflect.ValueOf(&got).Elem()
	set(v, plain)
	if any(got) != any(want) {
		t.Errorf("Setter stored %T(%v), want %T(%v)", got, got, want, want)
	}
	if got := get(v); any(got) != any(plain) {
		t.Errorf("Getter returned %T(%v), want %T(%v)", got, got, plain, plain)
	}

	m := map[T]bool{}
	reflect.ValueOf(m).SetMapIndex(reflect.ValueOf(plain).Convert(v.Type()), reflect.ValueOf(true))
	for key := range m {
		if any(key) != any(want) {
			t.Errorf("Convert made a map key %T(%v), want %T(%v)", key, key, want, want)
		}
	}
}

func TestReflectNamedTypes(t *testing.T) {
	type (
		u64  uint64
		c64  complex64
		c128 complex128
	)
	testReflectNamedType(t, time.Duration(-1<<63), -1<<63, reflect.Value.SetInt, reflect.Value.Int)
	testReflectNamedType(t, u64(1<<64-1), 1<<64-1, reflect.Value.SetUint, reflect.Value.Uint)
	testReflectNamedType(t, c64(1+2i), 1+2i, reflect.Value.SetComplex, reflect.Value.Complex)
	testReflectNamedType(t, c128(1+2i), 1+2i, reflect.Value.SetComplex, reflect.Value.Complex)
}

func TestGobNamedInt64(t *testing.T) {
	type message struct{ Delay time.Duration }
	var buf bytes.Buffer
	if err := gob.NewEncoder(&buf).Encode(message{3 * time.Second}); err != nil {
		t.Fatal(err)
	}
	var got message
	if err := gob.NewDecoder(&buf).Decode(&got); err != nil {
		t.Fatal(err)
	}
	if s := got.Delay.String(); s != "3s" {
		t.Errorf("Got %s, want 3s", s)
	}
}
