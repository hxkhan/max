# Traps and interrupts

A trap is how a WebAssembly program fails: it divides by zero, reads outside its memory, or runs out of stack. In Max a trap ends the call and comes back to Go as an ordinary error. Nothing in the host process is affected.

## A trap is an error

```go
_, err := inst.Func("crash_deep_callstack").Call1(42)

var trap *max.TrapError
if errors.As(err, &trap) {
	fmt.Println(trap.Code == max.TrapCodeIntegerDivisionByZero) // true
	fmt.Println(trap.Message)                                   // integer divide by zero
	for _, frame := range trap.StackTrace {
		fmt.Println(frame.FuncName)
	}
}
```

`TrapError.Code` is one of:

| Code | Cause |
|---|---|
| `TrapCodeUnreachable` | The `unreachable` instruction, which compilers emit for aborts and failed assertions |
| `TrapCodeIntegerDivisionByZero` | Integer division or remainder by zero |
| `TrapCodeIntegerOverflow` | The one signed division that overflows: the smallest integer by -1 |
| `TrapCodeInvalidConversionToInteger` | A float converted to an integer it does not fit in, or NaN |
| `TrapCodeMemoryOutOfBounds` | A read or write outside linear memory |
| `TrapCodeTableOutOfBounds` | An indirect call through a table index that does not exist |
| `TrapCodeIndirectCallSignatureMismatch` | An indirect call to a function of another type |
| `TrapCodeStackOverflow` | Recursion deeper than the instance's stack |
| `TrapCodeInterrupted` | `Instance.Interrupt` stopped the call |

## The stack trace

Printing the error gives the message and the WebAssembly call stack, innermost first:

```text
wasm trap: integer divide by zero
WebAssembly Call Stack:
  [0] faulty_level_4 (func_idx: 14, active, frame_base: 0x220654f00d0)
  [1] faulty_level_3 (func_idx: 15, pc: 0x220654e06da, frame_base: 0x220654f00a0)
  [2] faulty_level_2 (func_idx: 16, pc: 0x220654e071a, frame_base: 0x220654f0070)
  [3] faulty_level_1 (func_idx: 17, pc: 0x220654e075a, frame_base: 0x220654f0040)
  [4] crash_deep_callstack (func_idx: 18, pc: 0x220654e079a, frame_base: 0x220654f0010)
```

Three things to know about it:

- **Names** come from the module's name section. A function with no name shows as `func$N`, where N is its index.
- **Inlined functions do not appear.** Max inlines small functions that call nothing, and a trap inside one is reported in the function it was inlined into. The trace above is from an engine with `Config.DisableInlining` set; by default the same trap shows the single frame `crash_deep_callstack`, because the whole chain was inlined.
- **Long traces are shortened when printed**: the first 30 frames and the last 10, with a line for the rest. `TrapError.StackTrace` always holds them all.

## After a trap

The instance can be called again. Its memory and globals are as the trap left them, though, which may be halfway through whatever the module was doing. Unless the module is written to survive that, `Instance.Reset` it, or use a [pool](instances.md#pools), which resets instances for you.

## Stopping a call

`Instance.Interrupt` stops the call running on an instance from any other goroutine. The call fails with `TrapCodeInterrupted`, usually within microseconds:

```go
timer := time.AfterFunc(100*time.Millisecond, inst.Interrupt)
defer timer.Stop()

_, err := inst.Func("run").Call0()
var trap *max.TrapError
if errors.As(err, &trap) && trap.Code == max.TrapCodeInterrupted {
	// it ran out of time
}
```

That is the whole of a timeout. Two details matter:

- **Stop the timer.** If no call is running, `Interrupt` stops the next one, so a timer that fires after its call has returned would cut short an unrelated call.
- **A host function is not cut short.** The call ends when the host function returns. A host function that waits should wait in `Caller.Sleep` or `Caller.Wait`, which an interrupt ends early; `time.Sleep` cannot be interrupted.

Interrupts rely on polls that compiled code makes at loop headers and function entries. An engine with `Config.DisablePreemption` leaves them out: `Interrupt` then cannot stop a call that is running, only the next one.

## Limiting the stack

Each instance has its own stack for WebAssembly frames, separate from the goroutine's. It is 1 MiB at most by default, and a call that needs more traps with `TrapCodeStackOverflow`. `InstanceConfig.MaxStackSlots` changes the limit, in slots of 16 bytes:

```go
inst, err := mod.InstantiateWithConfig(max.InstanceConfig{
	MaxStackSlots: 8192, // 128 KiB
})
```

Runaway recursion in a module therefore costs a bounded amount of memory and returns an error. It cannot overflow the Go stack.

## Trapping from a host function

A host function ends the call with `Caller.Trap`, and the error it gives is the error the `Call` that started it returns:

```go
func(c *max.Caller, args []uint64) uint64 {
	if args[0] == 0 {
		c.Trap(errors.New("handle 0 is not open"))
		return 0
	}
	// ...
}
```

## Going deeper

[Memory safety and traps](../../docs/memory_safety.md) covers how each trap is detected, and [The virtual stack](../../docs/virtual_stack.md#stack-traces) how a trace is built. [The runtime](../../docs/runtime.md#preemption) describes the polls.
