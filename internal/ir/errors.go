package ir

import (
	"errors"
	"fmt"
	"runtime/debug"
)

// ErrInternal is wrapped by every *InternalError, so errors.Is(err, ErrInternal)
// recognizes a compiler bug however the error was wrapped on the way up.
var ErrInternal = errors.New("internal compiler error")

// InternalError reports a compiler bug: a panic in a compilation pass that is not a
// validation failure of the module being compiled. It is returned rather than
// re-panicked so that one bad function does not crash an embedder, but it must not be
// mistaken for an invalid module.
type InternalError struct {
	Pass  string // the pass that panicked, e.g. "irgen" or "amd64 backend"
	Value any    // the recovered panic value
	Stack []byte // the panicking goroutine's stack
}

func (e *InternalError) Error() string {
	return fmt.Sprintf("internal compiler error in %s: %v (please report)\n%s", e.Pass, e.Value, e.Stack)
}

func (e *InternalError) Unwrap() error { return ErrInternal }

// RecoverInternal, deferred directly by a pass, turns a panic into an *InternalError
// stored in *err.
func RecoverInternal(pass string, err *error) {
	if r := recover(); r != nil {
		*err = &InternalError{Pass: pass, Value: r, Stack: debug.Stack()}
	}
}
