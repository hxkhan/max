package irgen

import (
	"fmt"
	"runtime/debug"

	"github.com/hxkhan/max/internal/ir"
)

// invalidModule is the panic value for a validation failure found while generating a
// function (a type mismatch, a stack underflow). generate turns it into an ordinary
// error; any other panic is a compiler bug and becomes an *ir.InternalError.
type invalidModule string

// recoverGenerate, deferred by generate, converts a panic into *err.
func recoverGenerate(err *error) {
	r := recover()
	if r == nil {
		return
	}
	if msg, ok := r.(invalidModule); ok {
		*err = fmt.Errorf("irgen: %s", string(msg))
		return
	}
	*err = &ir.InternalError{Pass: "irgen", Value: r, Stack: debug.Stack()}
}
