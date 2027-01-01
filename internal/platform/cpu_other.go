//go:build !amd64

package platform

import "github.com/hxkhan/max/internal/abi"

// CPUFeatures returns the instruction set extensions this CPU has, of those compiled
// code can use (see abi.CPUFeatures): none, off amd64.
func CPUFeatures() abi.CPUFeatures { return 0 }
