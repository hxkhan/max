package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"runtime"

	_ "github.com/hxkhan/max/internal/compiler/amd64" // Register AMD64 compiler backend
	_ "github.com/hxkhan/max/internal/compiler/arm64" // Register ARM64 compiler backend
)

const version = "0.1.0"

func main() {
	err := run(os.Args[1:], os.Stdout, os.Stderr)
	// A program that exited with a status gives max its status, and is not an error of
	// max's to report.
	var status exitStatus
	if errors.As(err, &status) {
		os.Exit(int(status))
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}
}

func run(args []string, stdout, stderr io.Writer) error {
	if len(args) == 0 {
		printUsage(stdout)
		return nil
	}

	cmd := args[0]
	subArgs := args[1:]

	switch cmd {
	case "info":
		return runInfo(subArgs, stdout, stderr)
	case "ir":
		return runIR(subArgs, stdout, stderr)
	case "asm":
		return runAsm(subArgs, stdout, stderr)
	case "stats":
		return runStats(subArgs, stdout, stderr)
	case "bench":
		return runBench(subArgs, stdout, stderr)
	case "run":
		return runExec(subArgs, stdout, stderr)
	case "compile":
		return runCompile(subArgs, stdout, stderr)
	case "version", "-v", "--version":
		fmt.Fprintf(stdout, "max version %s (%s/%s)\n", version, runtime.GOOS, runtime.GOARCH)
		return nil
	case "help", "-h", "--help":
		if len(subArgs) > 0 {
			switch subArgs[0] {
			case "run":
				printRunHelp(stdout)
				return nil
			case "bench":
				printBenchHelp(stdout)
				return nil
			case "asm":
				printAsmHelp(stdout)
				return nil
			case "ir":
				printIRHelp(stdout)
				return nil
			case "info":
				printInfoHelp(stdout)
				return nil
			case "stats":
				printStatsHelp(stdout)
				return nil
			case "compile":
				printCompileHelp(stdout)
				return nil
			default:
				fmt.Fprintf(stderr, "unknown help topic %q\n\n", subArgs[0])
			}
		}
		printUsage(stdout)
		return nil
	default:
		printUsage(stderr)
		return fmt.Errorf("unknown command %q", cmd)
	}
}
