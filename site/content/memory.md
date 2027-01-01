# Memory and values

A module's linear memory is a block of bytes that both the module and its host can read and write. This page covers reaching it from Go, and the value types beyond the four numbers.

## The memory of an instance

`Instance.Memory` returns the instance's memory, or nil if the module has none. Its accessors are little-endian, as WebAssembly is, and check every offset against the memory's size:

```go
mem := inst.Memory()

err := mem.WriteUint32(16, 0x12345678)
v, err := mem.ReadUint32(16)

err = mem.WriteString(64, "hello")
s, err := mem.ReadString(64, 5)
```

There are `Read` and `Write` methods for `Uint8`, `Uint16`, `Uint32`, `Uint64`, `Float32`, `Float64`, strings and byte slices. An offset past the end returns an error that wraps `max.ErrOutOfBounds`; nothing panics.

A host function reaches the same memory through its `*max.Caller`, which has the same methods (see [Host functions in Go](host-functions.md)).

## Copies and views

`Read` copies bytes out of the memory. `View` returns a slice of the memory itself, which costs nothing and lets the host write in place:

```go
view, err := mem.View(64, 5)
view[0] = 'j' // the module now reads "jello" at offset 64
```

`Clamp` is `View` for a length that is only an upper bound, such as a C string whose length the host does not know yet: it returns the bytes up to the end of the memory instead of an error.

A view is valid until the memory grows or the instance is closed. Growing can move the memory, and a closed instance's memory is released, so take a new view after either instead of keeping one.

## Size and growth

Memory is sized in pages of 64 KiB:

```go
mem.Size()      // pages now
mem.DataSize()  // bytes now
mem.Min()       // pages the module declared
mem.Max()       // the most it may grow to, 0 for no declared limit

before, err := mem.Grow(1) // one more page; returns the size before
```

A module grows its own memory with the `memory.grow` instruction, which its allocator calls when it runs out. A memory never grows past the maximum the module declares, so that maximum is the cap on what an instance can use.

## Passing strings and buffers

WebAssembly functions take numbers, so a string crosses as an offset and a length. To pass one in, the bytes have to be in the module's memory first, at an address the module's own allocator handed out. The usual pattern is to call the module's exported allocator, write there, and pass the address:

```go
ptr, err := inst.Func("malloc").Call1(uint64(len(s)))
err = inst.Memory().WriteString(uint32(ptr), s)
_, err = inst.Func("greet").Call2(ptr, uint64(len(s)))
_, err = inst.Func("free").Call1(ptr)
```

The names `malloc` and `free` depend on the module: they are whatever its toolchain exports. Writing to an address the allocator did not give you overwrites the module's own data.

## Sharing a memory

`max.NewMemory(min, max)` makes a memory the host owns. Exported from a host module, several instances can import it and see each other's writes:

```go
mem := max.NewMemory(1, 16) // 1 page now, at most 16
engine.NewHostModule("env").ExportMemory("memory", mem)
```

## Other value types

Arguments and results cross as `uint64`; [Getting started](getting-started.md#values) lists the conversions for `i32`, `i64`, `f32` and `f64`. The rest:

- **Vectors (`v128`)** do not fit in 64 bits. `Func.SetArgV128` sets a vector argument before `Func.CallRaw`, `Func.CallV128` returns a vector result as `[16]byte`, and `Func.ResultV128(i)` reads one of several.
- **Several results.** `Func.CallMulti` returns them all as a slice. Without the slice, the call returns the first and `Func.Result(i)` reads result `i`, for `i` of 1 or more, until the next call on the instance.
- **References** (`funcref`, `externref`) are 64-bit values in which zero is the null reference. An `externref` is whatever value the host passed in; the module can store it and hand it back, but not look inside it.

## Globals

`Instance.Global` and `Instance.SetGlobal` read and write an exported global by name:

```go
v, ok := inst.Global("counter")
ok = inst.SetGlobal("counter", v+1)
```

## Going deeper

[Memory safety and traps](../../docs/memory_safety.md) describes how a module is kept inside its memory, and [Guard pages](../../docs/guard_pages.md) how most of the checks are made free.
