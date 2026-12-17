package assert

import (
	"errors"
	"testing"
)

type fakeT struct{ failed bool }

func (f *fakeT) Helper()               {}
func (f *fakeT) Errorf(string, ...any) { f.failed = true }

// TestChecks runs each check once where it should pass and once where it should fail, so a check
// that always passes can't hide a broken test.
func TestChecks(t *testing.T) {
	var nilMap map[string]int
	cases := []struct {
		name       string
		pass, fail func(T) bool
	}{
		{"Equal", func(t T) bool { return Equal(t, []string{"a"}, []string{"a"}) }, func(t T) bool { return Equal(t, int32(1), 1) }},
		{"Equal bytes", func(t T) bool { return Equal(t, []byte("x"), []byte("x")) }, func(t T) bool { return Equal(t, []byte("x"), []byte("y")) }},
		{"Nil", func(t T) bool { return Nil(t, nilMap) }, func(t T) bool { return Nil(t, 0) }},
		{"NotNil", func(t T) bool { return NotNil(t, &fakeT{}) }, func(t T) bool { return NotNil(t, nilMap) }},
		{"True", func(t T) bool { return True(t, true) }, func(t T) bool { return True(t, false) }},
		{"False", func(t T) bool { return False(t, false) }, func(t T) bool { return False(t, true) }},
		{"NoError", func(t T) bool { return NoError(t, nil) }, func(t T) bool { return NoError(t, errors.New("x")) }},
		{"Error", func(t T) bool { return Error(t, errors.New("x")) }, func(t T) bool { return Error(t, nil) }},
		{"Empty", func(t T) bool { return Empty(t, map[string]any{}) }, func(t T) bool { return Empty(t, "x") }},
		{"Len", func(t T) bool { return Len(t, []int{1, 2}, 2) }, func(t T) bool { return Len(t, "abc", 2) }},
		{"Contains string", func(t T) bool { return Contains(t, "hello", "ell") }, func(t T) bool { return Contains(t, "hello", "xyz") }},
		{"Contains slice", func(t T) bool { return Contains(t, []string{"a", "b"}, "b") }, func(t T) bool { return Contains(t, []string{"a"}, "b") }},
		{"Contains map", func(t T) bool { return Contains(t, map[string]int{"k": 1}, "k") }, func(t T) bool { return Contains(t, map[string]int{}, "k") }},
		{"NotContains", func(t T) bool { return NotContains(t, "hello", "xyz") }, func(t T) bool { return NotContains(t, "hello", "ell") }},
		{"LessOrEqual", func(t T) bool { return LessOrEqual(t, 2, 2) }, func(t T) bool { return LessOrEqual(t, 3, 2) }},
	}
	for _, c := range cases {
		p := &fakeT{}
		if !c.pass(p) || p.failed {
			t.Errorf("%s: failed on a passing input", c.name)
		}
		f := &fakeT{}
		if c.fail(f) || !f.failed {
			t.Errorf("%s: passed on a failing input", c.name)
		}
	}
}
