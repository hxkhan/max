package main

import (
	"flag"
	"fmt"
	"runtime"
	"strings"
)

// flagsFirst moves the flags in args before the other arguments, so that a flag can
// follow the file or function it applies to: the flag package stops at the first
// argument that is not a flag. A flag that takes a value takes the next argument, as
// the flag package has it, and everything after "--" is left as it is: those are the
// arguments of the program being run. The result has "--" before the first argument
// that is not a flag, so none of them is read as one.
func flagsFirst(fs *flag.FlagSet, args []string) []string {
	var flags, rest []string
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if arg == "--" {
			rest = append(rest, args[i+1:]...)
			break
		}
		if !isFlag(arg) {
			rest = append(rest, arg)
			continue
		}
		flags = append(flags, arg)
		name := strings.TrimLeft(arg, "-")
		if strings.Contains(name, "=") {
			continue
		}
		if f := fs.Lookup(name); f != nil && !isBoolFlag(f) && i+1 < len(args) {
			i++
			flags = append(flags, args[i])
		}
	}
	return append(append(flags, "--"), rest...)
}

func isBoolFlag(f *flag.Flag) bool {
	b, ok := f.Value.(interface{ IsBoolFlag() bool })
	return ok && b.IsBoolFlag()
}

// exitStatus is the error of a program that ran and exited with a status other than
// zero: the max command exits with the same status.
type exitStatus int

func (e exitStatus) Error() string { return fmt.Sprintf("process exited with status %d", int(e)) }

// parseDirMount splits the value of -dir into the guest's path and the host's:
// "guest:host", or a host directory alone, which the guest sees as ".". On Windows a
// drive letter and its colon are part of a path, not a separator: "C:\\data" is a host
// directory, and "/data:C:\\data" mounts it at /data.
func parseDirMount(value string) (guest, host string) {
	return splitDirMount(value, runtime.GOOS == "windows")
}

func splitDirMount(value string, drives bool) (guest, host string) {
	i := strings.IndexByte(value, ':')
	if i < 0 || (drives && isDrive(value, i)) {
		return ".", value
	}
	return value[:i], value[i+1:]
}

// isDrive reports whether the colon at value[colon] follows a drive letter that starts
// value and a path separator, or the end, follows it.
func isDrive(value string, colon int) bool {
	if colon != 1 {
		return false
	}
	c := value[0] | 0x20
	if c < 'a' || c > 'z' {
		return false
	}
	return len(value) == 2 || value[2] == '\\' || value[2] == '/'
}
