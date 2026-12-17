// Package require runs package assert's checks and stops the test when one fails.
package require

import (
	"cmp"

	"github.com/panyam/protokit/mcp/internal/assert"
)

// T is the part of *testing.T the checks use.
type T interface {
	assert.T
	FailNow()
}

func stop(t T, ok bool) {
	t.Helper()
	if !ok {
		t.FailNow()
	}
}

// Equal stops the test unless got deep-equals want.
func Equal(t T, want, got any, msg ...any) { t.Helper(); stop(t, assert.Equal(t, want, got, msg...)) }

// Len stops the test unless v has length n.
func Len(t T, v any, n int, msg ...any) { t.Helper(); stop(t, assert.Len(t, v, n, msg...)) }

// NoError stops the test when err is not nil.
func NoError(t T, err error, msg ...any) { t.Helper(); stop(t, assert.NoError(t, err, msg...)) }

// Error stops the test when err is nil.
func Error(t T, err error, msg ...any) { t.Helper(); stop(t, assert.Error(t, err, msg...)) }

// True stops the test when v is false.
func True(t T, v bool, msg ...any) { t.Helper(); stop(t, assert.True(t, v, msg...)) }

// False stops the test when v is true.
func False(t T, v bool, msg ...any) { t.Helper(); stop(t, assert.False(t, v, msg...)) }

// NotNil stops the test when v is nil.
func NotNil(t T, v any, msg ...any) { t.Helper(); stop(t, assert.NotNil(t, v, msg...)) }

// Contains stops the test unless s holds elem.
func Contains(t T, s, elem any, msg ...any) { t.Helper(); stop(t, assert.Contains(t, s, elem, msg...)) }

// LessOrEqual stops the test unless a <= b.
func LessOrEqual[N cmp.Ordered](t T, a, b N, msg ...any) {
	t.Helper()
	stop(t, assert.LessOrEqual(t, a, b, msg...))
}
