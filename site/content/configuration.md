# Configuration and platforms

Max works with no configuration: `max.NewEngine()` compiles with every optimization on and the fastest memory protection the platform has. This page lists what can be changed, and what each platform supports.

## The engine

`max.NewEngineWithConfig` takes a `max.Config`. Start from `max.DefaultConfig()` and change what you need:

```go
cfg := max.DefaultConfig()
cfg.CacheDir = "/var/cache/myapp/wasm"

engine, err := max.NewEngineWithConfig(cfg)
```

The fields a program is likely to set:

| Field | Effect |
|---|---|
| `CacheDir` | Keeps compiled modules in this directory, so later compiles of the same module load in milliseconds. See [The module cache](../../docs/cache.md) |
| `CacheMaxBytes` | The most the cache may hold before the oldest entries are removed. Zero is 1 GiB; negative is no limit |
| `DisableGuardPages` | Checks every memory access with a comparison, and leaves the process's fault handling alone. See [below](#guard-pages) |
| `DisablePreemption` | Leaves out the polls that let Go's garbage collector and `Instance.Interrupt` stop a running call. Only for code known to return quickly |
| `GenerateDisasm` | Keeps what `max asm` needs to print the machine code. Slower compiles |

The other `Disable...` fields each turn off one compiler optimization. They exist for debugging the compiler, and [the command reference](../../docs/cli.md#compiler-diagnostic-flags) lists them. `max.NoOptConfig()` sets all of them; note that it also turns off guard pages and preemption.

## An instance

`Module.InstantiateWithConfig` takes a `max.InstanceConfig`:

| Field | Effect |
|---|---|
| `MaxStackSlots` | The most stack a call may use, in slots of 16 bytes. The default is 65,536 slots, 1 MiB. Deeper recursion traps |
| `InitialStackSlots` | The stack an instance starts with where the stack grows on demand. The default is 4,096 slots, 64 KiB |
| `Data` | A Go value attached to the instance, for host functions to read with `Caller.Data` |

How much memory a module may use is not configured here: it is the maximum the module's own memory declares.

## Environment variables

Three variables change every engine in a process, without a change to the program:

| Variable | Effect |
|---|---|
| `MAX_CACHE_DIR=<dir>` | Sets `CacheDir` for engines that do not set one |
| `MAX_GUARD_PAGES=0` | Turns guard pages off |
| `MAX_DISABLE=<names>` | Turns compiler switches on by name, such as `MAX_DISABLE=no-inline,no-sib` |

[Testing](../../docs/testing.md#running-everything-under-a-configuration) lists the ones that exist for the test suites.

## Platforms

| | amd64 | arm64 |
|---|:---:|:---:|
| Linux | ✓ | ✓ |
| macOS | ✓ | ✓ |
| Windows | ✓ | ✓ |
| FreeBSD, OpenBSD, NetBSD | untested | |

All six ticked combinations run the full test suites in CI on every push. Max's packages build on every 64-bit platform, so a program that imports Max still builds elsewhere; there `max.NewEngine` returns an error that wraps `max.ErrUnsupportedPlatform`, and `rt.CheckPlatform()` reports the same without making an engine.

There is no interpreter to fall back on. A program that must run on other platforms needs its own fallback.

## Guard pages

On the six tested platforms Max protects memory with guard pages: each memory sits in a reservation of 4 GiB of address space plus a 32 MiB guard region, most accesses carry no bounds check, and an access outside the memory faults and becomes an ordinary out-of-bounds trap. It is the faster of the two ways, and the default. `rt.GuardPagesAvailable()` reports whether the process can use it.

What it asks of the host process:

- **Address space, not memory.** Each instance with a memory reserves about 4 GiB of addresses. Only the pages the module uses are backed by memory. A process with thousands of live instances can run into a limit on address space (`ulimit -v`, or a container's) long before it runs out of memory.
- **A fault handler.** Max installs a handler for the faults its own code raises, and passes every other fault on to the Go runtime. A process in which other code must own that handling can set `DisableGuardPages`.
- **On Windows, a larger goroutine stack.** Windows delivers a fault on the stack of the code that faulted, so a goroutine that calls into a module has its stack grown until 32 KiB of it is free.

With guard pages off, every access is checked by a comparison instead. Modules run the same and trap the same, and code that reads and writes memory a lot runs slower. `max bench` with and without `-no-guard-pages` measures the difference for a given function.

## Going deeper

[Guard pages](../../docs/guard_pages.md) has the layout of a reservation and the handler for each system, and [The arm64 backend](../../docs/arm64.md) what differs on arm64.
