package platform

import (
	"runtime"
	"testing"

	"golang.org/x/sys/cpu"

	"github.com/hxkhan/max/internal/abi"
)

// The probe agrees with x/sys/cpu on the features both report.
func TestCPUFeaturesMatchXSysCPU(t *testing.T) {
	if runtime.GOARCH != "amd64" {
		t.Skip("amd64 only")
	}
	got := CPUFeatures()
	for feat, has := range map[abi.CPUFeatures]bool{
		abi.CPUSSSE3:  cpu.X86.HasSSSE3,
		abi.CPUSSE41:  cpu.X86.HasSSE41,
		abi.CPUSSE42:  cpu.X86.HasSSE42,
		abi.CPUPOPCNT: cpu.X86.HasPOPCNT,
		abi.CPUBMI1:   cpu.X86.HasBMI1,
	} {
		if got&feat != 0 != has {
			t.Errorf("%v: probe says %v, x/sys/cpu says %v", feat, got&feat != 0, has)
		}
	}
	t.Logf("CPU features: %v", got)
}
