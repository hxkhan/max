package max

import "github.com/hxkhan/max/internal/ir"

// ErrInternalCompiler is wrapped by errors that come from a bug in Max's compiler rather
// than from an invalid module, so errors.Is(err, ErrInternalCompiler) tells them apart.
// Such an error's message includes the failing pass and a stack trace; please report it.
var ErrInternalCompiler = ir.ErrInternal
