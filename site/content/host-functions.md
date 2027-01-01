# Host functions in Go

A module's imports are functions it expects its host to supply. In Max a host function is an ordinary Go function: the module calls it directly, and it can read and write the calling instance's memory.

## Where imports come from

A module's imports come from host modules, or from the exports of an instance registered with `engine.RegisterInstance`. Either must be registered before the module is instantiated.

## A host module

A host function receives a `*max.Caller`, which reads and writes the calling instance's memory:

```go
engine.NewHostModule("env").
	ExportFunc("log", []max.ValType{max.ValTypeI32, max.ValTypeI32}, nil,
		func(c *max.Caller, args []uint64) uint64 {
			s, _ := c.ReadString(uint32(args[0]), uint32(args[1]))
			fmt.Println(s)
			return 0
		})
```

The two slices give the function's parameter and result types as the module declares them. Arguments arrive as `uint64`, as they do in a call from Go into a module; see [Values](getting-started.md#values).

## Several results

A host function with several results is exported with `ExportFuncN`, and writes them to the slice it is given:

```go
engine.NewHostModule("env").
	ExportFuncN("divmod", []max.ValType{max.ValTypeI64, max.ValTypeI64}, []max.ValType{max.ValTypeI64, max.ValTypeI64},
		func(c *max.Caller, args, results []uint64) {
			results[0], results[1] = args[0]/args[1], args[0]%args[1]
		})
```

## Going deeper

[The runtime](../../docs/runtime.md) describes what happens at a host call: how control leaves compiled code, what a host function may do, and how a host function calls back into the module.
