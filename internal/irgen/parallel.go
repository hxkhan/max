package irgen

import (
	"runtime"
	"sync"
	"sync/atomic"

	"github.com/hxkhan/max/internal/ir"
)

// minParallelFuncs is the number of functions from which parallelFuncs uses more than
// one goroutine, and the least each extra goroutine is given.
const minParallelFuncs = 8

// parallelFuncs calls f(i) for each i in [0, n) on up to GOMAXPROCS goroutines and
// returns the error of the lowest i that failed, as a serial loop stopping at the first
// failure would. A panic in f is returned as an internal error of pass.
func parallelFuncs(n int, pass string, f func(i int) error) error {
	errs := make([]error, n)
	call := func(i int) {
		defer ir.RecoverInternal(pass, &errs[i])
		errs[i] = f(i)
	}
	if workers := min(runtime.GOMAXPROCS(0), n/minParallelFuncs); workers < 2 {
		for i := range n {
			if call(i); errs[i] != nil {
				return errs[i]
			}
		}
		return nil
	} else {
		var next atomic.Int64
		run := func() {
			for i := int(next.Add(1) - 1); i < n; i = int(next.Add(1) - 1) {
				call(i)
			}
		}
		var wg sync.WaitGroup
		for range workers - 1 {
			wg.Add(1)
			go func() {
				defer wg.Done()
				run()
			}()
		}
		run()
		wg.Wait()
	}
	for _, err := range errs {
		if err != nil {
			return err
		}
	}
	return nil
}
