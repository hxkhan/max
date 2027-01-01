package asm

import (
	"fmt"
	"runtime"
	"strings"
)

// Arch represents a target CPU instruction set architecture (ISA).
type Arch uint8

const (
	ArchUnknown Arch = iota
	ArchAMD64
	ArchARM64
)

// Convenience aliases:
const (
	Unknown = ArchUnknown
	AMD64   = ArchAMD64
	ARM64   = ArchARM64
)

// String returns the canonical architecture identifier (e.g. "amd64", "arm64").
func (a Arch) String() string {
	switch a {
	case ArchAMD64:
		return "amd64"
	case ArchARM64:
		return "arm64"
	default:
		return "unknown"
	}
}

// Host returns the architecture of the running host machine.
func Host() Arch {
	a, _ := FromString(runtime.GOARCH)
	return a
}

// FromString normalizes and parses string aliases ("amd64", "x64", "x86_64", "arm64", "aarch64") into an Arch.
func FromString(s string) (Arch, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "amd64", "x64", "x86_64":
		return ArchAMD64, nil
	case "arm64", "aarch64":
		return ArchARM64, nil
	default:
		return ArchUnknown, fmt.Errorf("unsupported or unknown architecture: %q", s)
	}
}

// Supported returns true if Max currently implements a backend for this architecture.
func (a Arch) Supported() bool {
	return a == ArchAMD64 || a == ArchARM64
}
