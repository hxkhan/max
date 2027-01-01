package abi_test

import (
	"testing"
	"unsafe"

	"github.com/hxkhan/max/internal/abi"
)

func TestEnvHeaderOffsets(t *testing.T) {
	var h abi.EnvHeader

	tests := []struct {
		name     string
		got      int32
		expected int32
		actual   uintptr
	}{
		{"MemBase", abi.OffsetMemBase, 0, unsafe.Offsetof(h.MemBase)},
		{"StackBase", abi.OffsetStackBase, 8, unsafe.Offsetof(h.StackBase)},
		{"MemLen", abi.OffsetMemLen, 16, unsafe.Offsetof(h.MemLen)},
		{"Globals", abi.OffsetGlobals, 24, unsafe.Offsetof(h.GlobalsPtr)},
		{"Table", abi.OffsetTable, 32, unsafe.Offsetof(h.TablePtr)},
		{"TableLen", abi.OffsetTableLen, 40, unsafe.Offsetof(h.TableLen)},
		{"Tmp", abi.OffsetTmp, 48, unsafe.Offsetof(h.Tmp)},
		{"ActiveFunc", abi.OffsetActiveFunc, 56, unsafe.Offsetof(h.ActiveFunc)},
		{"TrapCode", abi.OffsetTrapCode, 64, unsafe.Offsetof(h.TrapCode)},
		{"ExitPC", abi.OffsetExitPC, 72, unsafe.Offsetof(h.ExitPC)},
		{"StackLimit", abi.OffsetStackLimit, 80, unsafe.Offsetof(h.StackLimit)},
		{"ResumePC", abi.OffsetResumePC, 88, unsafe.Offsetof(h.ResumePC)},
		{"HostFuncID", abi.OffsetHostFuncID, 96, unsafe.Offsetof(h.HostFuncID)},
		{"HostNumArgs", abi.OffsetHostNumArgs, 100, unsafe.Offsetof(h.HostNumArgs)},
		{"HostArgsPtr", abi.OffsetHostArgsPtr, 104, unsafe.Offsetof(h.HostArgsPtr)},
		{"SavedR12", abi.OffsetSavedR12, 112, unsafe.Offsetof(h.SavedR12)},
		{"SavedR13", abi.OffsetSavedR13, 120, unsafe.Offsetof(h.SavedR13)},
		{"SavedR15", abi.OffsetSavedR15, 128, unsafe.Offsetof(h.SavedR15)},
		{"SavedRBP", abi.OffsetSavedRBP, 136, unsafe.Offsetof(h.SavedRBP)},
		{"FaultPC", abi.OffsetFaultPC, 544, unsafe.Offsetof(h.FaultPC)},
		{"GuardLo", abi.OffsetGuardLo, 144, unsafe.Offsetof(h.GuardLo)},
		{"GuardHi", abi.OffsetGuardHi, 152, unsafe.Offsetof(h.GuardHi)},
		{"StackGuardLo", abi.OffsetStackGuardLo, 160, unsafe.Offsetof(h.StackGuardLo)},
		{"StackGuardHi", abi.OffsetStackGuardHi, 168, unsafe.Offsetof(h.StackGuardHi)},
		{"ForeignEntry", abi.OffsetForeignEntry, 176, unsafe.Offsetof(h.ForeignEntry)},
		{"G", abi.OffsetG, 184, unsafe.Offsetof(h.G)},
		{"PreemptSavePC", abi.OffsetPreemptSavePC, 192, unsafe.Offsetof(h.PreemptSavePC)},
		{"PreemptResume", abi.OffsetPreemptResume, 200, unsafe.Offsetof(h.PreemptResume)},
		{"PreemptGPRs", abi.OffsetPreemptGPRs, 208, unsafe.Offsetof(h.PreemptGPRs)},
		{"PreemptXMMs", abi.OffsetPreemptXMMs, 288, unsafe.Offsetof(h.PreemptXMMs)},
		{"PreemptExtra", abi.OffsetPreemptExtra, 560, unsafe.Offsetof(h.PreemptExtra)},
	}

	for _, tt := range tests {
		if tt.got != tt.expected {
			t.Errorf("%s constant mismatch: got %d, want %d", tt.name, tt.got, tt.expected)
		}
		if int32(tt.actual) != tt.expected {
			t.Errorf("%s struct layout mismatch: actual %d, want %d", tt.name, tt.actual, tt.expected)
		}
	}

	if sz := unsafe.Sizeof(h); sz != 656 {
		t.Errorf("EnvHeader size mismatch: got %d, want 656", sz)
	}
}

func TestVirtualStackConstants(t *testing.T) {
	if abi.SlotSize != 16 {
		t.Errorf("SlotSize = %d, want 16", abi.SlotSize)
	}
	if abi.ReturnAddrOff != -16 {
		t.Errorf("ReturnAddrOff = %d, want -16", abi.ReturnAddrOff)
	}
	if abi.CallerMetaOff != -8 {
		t.Errorf("CallerMetaOff = %d, want -8", abi.CallerMetaOff)
	}
}

func TestTrapCodeStrings(t *testing.T) {
	tests := []struct {
		code abi.TrapCode
		want string
	}{
		{abi.TrapCodeNone, "trap(0x0)"},
		{abi.TrapCodeUnreachable, "unreachable instruction executed"},
		{abi.TrapCodeMemoryOutOfBounds, "out of bounds memory access"},
		{abi.TrapCodeMemoryGrow, "grow memory"},
		{abi.TrapCodeMemoryCopy, "memory copy"},
		{abi.TrapCodeMemoryFill, "memory fill"},
		{abi.TrapCodeMemoryInit, "memory init"},
		{abi.TrapCodeDataDrop, "data drop"},
	}

	for _, tt := range tests {
		if got := tt.code.String(); got != tt.want {
			t.Errorf("TrapCode(%d).String() = %q, want %q", tt.code, got, tt.want)
		}
	}
}
