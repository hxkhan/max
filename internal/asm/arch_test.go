package asm_test

import (
	"runtime"
	"testing"

	"github.com/hxkhan/max/internal/asm"
)

func TestArchString(t *testing.T) {
	tests := []struct {
		arch asm.Arch
		want string
	}{
		{asm.ArchUnknown, "unknown"},
		{asm.ArchAMD64, "amd64"},
		{asm.AMD64, "amd64"},
		{asm.ArchARM64, "arm64"},
		{asm.ARM64, "arm64"},
	}

	for _, tt := range tests {
		if got := tt.arch.String(); got != tt.want {
			t.Errorf("Arch(%d).String() = %q, want %q", tt.arch, got, tt.want)
		}
	}
}

func TestFromString(t *testing.T) {
	tests := []struct {
		input   string
		want    asm.Arch
		wantErr bool
	}{
		{"amd64", asm.AMD64, false},
		{"AMD64", asm.AMD64, false},
		{"x64", asm.AMD64, false},
		{"x86_64", asm.AMD64, false},
		{"arm64", asm.ARM64, false},
		{"ARM64", asm.ARM64, false},
		{"aarch64", asm.ARM64, false},
		{"riscv64", asm.ArchUnknown, true},
		{"", asm.ArchUnknown, true},
	}

	for _, tt := range tests {
		got, err := asm.FromString(tt.input)
		if (err != nil) != tt.wantErr {
			t.Errorf("FromString(%q) err = %v, wantErr %v", tt.input, err, tt.wantErr)
			continue
		}
		if got != tt.want {
			t.Errorf("FromString(%q) = %v, want %v", tt.input, got, tt.want)
		}
	}
}

func TestHost(t *testing.T) {
	host := asm.Host()
	if runtime.GOARCH == "amd64" && host != asm.AMD64 {
		t.Fatalf("expected host AMD64 on amd64 runtime, got %v", host)
	}
}

func TestSupported(t *testing.T) {
	if !asm.AMD64.Supported() {
		t.Errorf("expected AMD64 to be supported")
	}
	if !asm.ARM64.Supported() {
		t.Errorf("expected ARM64 to be supported")
	}
	if asm.Unknown.Supported() {
		t.Errorf("expected Unknown to not be supported")
	}
}
