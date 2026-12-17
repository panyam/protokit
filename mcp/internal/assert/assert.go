// Package assert holds the few testify-style checks the mcp tests use, so the module needs no
// test dependency beyond the standard library. Each check reports with t.Errorf and returns
// whether it passed. Package require wraps the same checks with t.FailNow.
package assert

import (
	"bytes"
	"cmp"
	"fmt"
	"reflect"
	"strings"
)

// T is the part of *testing.T the checks use.
type T interface {
	Helper()
	Errorf(format string, args ...any)
}

func fail(t T, msg string, extra []any) bool {
	t.Helper()
	if len(extra) > 0 {
		if f, ok := extra[0].(string); ok {
			msg += ": " + fmt.Sprintf(f, extra[1:]...)
		} else {
			msg += ": " + fmt.Sprint(extra...)
		}
	}
	t.Errorf("%s", msg)
	return false
}

// ObjectsAreEqual compares with reflect.DeepEqual, and byte slices by content.
func ObjectsAreEqual(want, got any) bool {
	if wb, ok := want.([]byte); ok {
		gb, ok := got.([]byte)
		return ok && bytes.Equal(wb, gb)
	}
	return reflect.DeepEqual(want, got)
}

// Equal checks that got deep-equals want. Values of different types are unequal.
func Equal(t T, want, got any, msg ...any) bool {
	t.Helper()
	if !ObjectsAreEqual(want, got) {
		return fail(t, fmt.Sprintf("not equal:\nwant: %#v\ngot:  %#v", want, got), msg)
	}
	return true
}

// isNil reports nil, or a nil pointer, map, slice, chan, func or interface.
func isNil(v any) bool {
	if v == nil {
		return true
	}
	rv := reflect.ValueOf(v)
	switch rv.Kind() {
	case reflect.Pointer, reflect.Map, reflect.Slice, reflect.Chan, reflect.Func, reflect.Interface, reflect.UnsafePointer:
		return rv.IsNil()
	}
	return false
}

// Nil checks that v is nil.
func Nil(t T, v any, msg ...any) bool {
	t.Helper()
	if !isNil(v) {
		return fail(t, fmt.Sprintf("expected nil, got %#v", v), msg)
	}
	return true
}

// NotNil checks that v is not nil.
func NotNil(t T, v any, msg ...any) bool {
	t.Helper()
	if isNil(v) {
		return fail(t, "expected a value, got nil", msg)
	}
	return true
}

// True checks that v is true.
func True(t T, v bool, msg ...any) bool {
	t.Helper()
	if !v {
		return fail(t, "expected true", msg)
	}
	return true
}

// False checks that v is false.
func False(t T, v bool, msg ...any) bool {
	t.Helper()
	if v {
		return fail(t, "expected false", msg)
	}
	return true
}

// NoError checks that err is nil.
func NoError(t T, err error, msg ...any) bool {
	t.Helper()
	if err != nil {
		return fail(t, fmt.Sprintf("unexpected error: %v", err), msg)
	}
	return true
}

// Error checks that err is not nil.
func Error(t T, err error, msg ...any) bool {
	t.Helper()
	if err == nil {
		return fail(t, "expected an error, got nil", msg)
	}
	return true
}

// Empty checks that v is the zero value or has length zero.
func Empty(t T, v any, msg ...any) bool {
	t.Helper()
	if !isEmpty(v) {
		return fail(t, fmt.Sprintf("expected empty, got %#v", v), msg)
	}
	return true
}

func isEmpty(v any) bool {
	if isNil(v) {
		return true
	}
	rv := reflect.ValueOf(v)
	switch rv.Kind() {
	case reflect.Array, reflect.Map, reflect.Slice, reflect.String, reflect.Chan:
		return rv.Len() == 0
	case reflect.Pointer:
		return isEmpty(rv.Elem().Interface())
	}
	return rv.IsZero()
}

// Len checks that v, an array, slice, map, string or chan, has length n.
func Len(t T, v any, n int, msg ...any) bool {
	t.Helper()
	rv := reflect.ValueOf(v)
	switch rv.Kind() {
	case reflect.Array, reflect.Map, reflect.Slice, reflect.String, reflect.Chan:
		if rv.Len() != n {
			return fail(t, fmt.Sprintf("expected length %d, got %d: %#v", n, rv.Len(), v), msg)
		}
		return true
	}
	return fail(t, fmt.Sprintf("Len on a %T, which has no length", v), msg)
}

// contains reports whether s holds elem: a substring of a string, an element of a slice or
// array, or a key of a map. ok is false when s is none of those.
func contains(s, elem any) (found, ok bool) {
	rv := reflect.ValueOf(s)
	switch rv.Kind() {
	case reflect.String:
		e, isStr := elem.(string)
		return isStr && strings.Contains(rv.String(), e), isStr
	case reflect.Slice, reflect.Array:
		for i := 0; i < rv.Len(); i++ {
			if ObjectsAreEqual(rv.Index(i).Interface(), elem) {
				return true, true
			}
		}
		return false, true
	case reflect.Map:
		for _, k := range rv.MapKeys() {
			if ObjectsAreEqual(k.Interface(), elem) {
				return true, true
			}
		}
		return false, true
	}
	return false, false
}

// Contains checks that s holds elem. See contains for what holding means.
func Contains(t T, s, elem any, msg ...any) bool {
	t.Helper()
	found, ok := contains(s, elem)
	if !ok {
		return fail(t, fmt.Sprintf("Contains on a %T", s), msg)
	}
	if !found {
		return fail(t, fmt.Sprintf("%#v does not contain %#v", s, elem), msg)
	}
	return true
}

// NotContains checks that s does not hold elem.
func NotContains(t T, s, elem any, msg ...any) bool {
	t.Helper()
	found, ok := contains(s, elem)
	if !ok {
		return fail(t, fmt.Sprintf("NotContains on a %T", s), msg)
	}
	if found {
		return fail(t, fmt.Sprintf("%#v contains %#v", s, elem), msg)
	}
	return true
}

// LessOrEqual checks that a <= b.
func LessOrEqual[N cmp.Ordered](t T, a, b N, msg ...any) bool {
	t.Helper()
	if a > b {
		return fail(t, fmt.Sprintf("expected %v <= %v", a, b), msg)
	}
	return true
}
