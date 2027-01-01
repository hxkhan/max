# Instances and pools

An instance is a running copy of a module: its own memory, globals, tables and stack. This page covers how instances relate to goroutines, and how to reuse them.

## What may run concurrently

| Object | Use from several goroutines |
|---|---|
| `max.Engine` | Safe. Compiling and registering host modules are synchronized |
| `max.Module` | Safe. A module is immutable, and can be instantiated from any number of goroutines at once |
| `max.Instance` | One call at a time. Different instances run in parallel without locks |

So the rule for a server is one compiled module and an instance per request, or per worker. Instances are cheap next to compiling: making one allocates its memory and stack and runs no compiler.

`Instance.Interrupt` is the exception to "one call at a time": it is meant to be called from another goroutine (see [Traps and interrupts](traps.md#stopping-a-call)).

## Pools

An `InstancePool` keeps instances of one module for reuse. `Run` lends one for the length of a function, then resets it and takes it back:

```go
pool := mod.NewPool()

err := pool.Run(func(inst *max.Instance) error {
	sum, err := inst.Func("add").Call2(15, 27)
	// ...
	return err
})
```

`Get` and `Put` do the same by hand, for when the instance has to outlive one function:

```go
inst, err := pool.Get()
if err != nil {
	return err
}
defer pool.Put(inst)
```

A pool is safe for concurrent use. An instance that comes back is reset before the next borrower sees it: its memory, globals and tables are as they were when it was first made, so no request sees another's data. A pool is empty until instances are returned to it; `Get` makes a new one when it has none.

`mod.NewPoolWithConfig` makes a pool whose instances have a given `InstanceConfig`, such as a smaller stack.

## Resetting by hand

`Instance.Reset` puts one instance back in its initial state without a pool. It is what `Put` calls.

## Per-instance data

`Instance.SetData` attaches any Go value to an instance, and host functions read it with `Caller.Data`. It is how a host function finds the request, connection or session its caller belongs to, without a global map:

```go
inst.SetData(session)

// in a host function:
session := c.Data().(*Session)
```

`InstanceConfig.Data` sets it when the instance is made.

## Linking modules together

An instance's exports can satisfy another module's imports. Register the instance under the name the other module imports from, then instantiate the other:

```go
lib, err := engine.InstantiateFile("lib.wasm")
engine.RegisterInstance("lib", lib)

app, err := engine.InstantiateFile("app.wasm") // imports from "lib"
```

The two share whatever is imported: a function call goes straight from one to the other, and an imported memory, table or global is the same object in both.

## Inspecting a module

`Module.Imports` and `Module.Exports` list what a module needs and offers, with names, kinds and types, before anything is instantiated:

```go
for _, imp := range mod.Imports() {
	fmt.Println(imp.Module, imp.Name, imp.Kind)
}
```

## Closing

`Close` an instance when it is done, a module when no more instances will be made from it, and an engine last. Compiled code and large memories live outside the Go heap, so closing is what gives them back promptly.

## Going deeper

[The runtime](../../docs/runtime.md) describes what an instance is made of, and [Architecture](../../docs/architecture.md#concurrency-and-thread-isolation) how code and state are kept apart.
