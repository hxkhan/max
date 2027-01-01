# Benchmarks

Measured on an Intel Core i5-13400F. Every number here comes from a benchmark in the repository or from a public benchmark suite, and the section on each says how to run it.

## The cost of a call

The [benchmark package](../../benchmark) runs the same functions as pure Go, as C through cgo, as WebAssembly on [wazero](https://wazero.io) and as WebAssembly on Max. Pinned to the P-cores.

`add(a, b)` does almost nothing, so this measures the crossing from Go into the function and back:

| `add(a, b)` | Time per call | Allocations |
|---|---:|---:|
| Go | 0.12 ns | 0 |
| **Max** | **7.5 ns** | **0** |
| wazero | 33.2 ns | 2 |
| C through cgo | 36.1 ns | 0 |

## Compiled code

`fib(20)` is plain recursion. Go calls it once, and the other 21,890 calls happen inside the module without crossing back to Go, so this measures the code the compiler produces and not the crossing:

| `fib(20)` | Time | Allocations |
|---|---:|---:|
| C through cgo | 13.96 µs | 0 |
| **Max** | **23.07 µs** | **0** |
| Go | 25.34 µs | 0 |
| wazero | 35.64 µs | 2 |

## SQLite

A larger workload is SQLite, driven by [go-sqlite-bench](https://github.com/cvilsmeier/go-sqlite-bench). The Max column is SQLite compiled to WebAssembly and run by Max, under a port of the ncruces driver. Medians of five interleaved runs, in milliseconds, on Windows, 26 December 2026:

| Benchmark | mattn | modernc | ncruces | ncruces on wazero | zombiezen | Max |
|---|---:|---:|---:|---:|---:|---:|
| simple insert, 1M rows | 1,456 | 2,015 | 1,856 | 2,928 | 1,528 | **1,228** |
| simple query, 1M rows | 970 | 670 | 526 | 864 | **253** | 296 |
| real insert | 621 | 699 | 694 | 848 | 890 | **486** |
| real query | 127 | 129 | 88 | 136 | 67 | **42** |
| complex insert | 802 | 1,304 | 1,158 | 1,704 | 1,025 | **763** |
| complex query | 1,147 | 937 | 724 | 1,112 | 433 | **387** |
| many: 1,000 rows × 1,000 queries | 926 | 665 | 505 | 885 | **209** | 241 |
| concurrent, 8 readers | 1,559 | 1,242 | 1,033 | 1,489 | **622** | 673 |

The fastest time in each row is in bold. How each driver runs SQLite:

- **mattn**: the C library, through cgo.
- **modernc**: the C library translated to Go.
- **ncruces**: SQLite's WebAssembly build translated to Go with wasm2go, the current release.
- **ncruces on wazero**: the same driver's earlier releases, which ran that WebAssembly build on wazero's compiler. Against the Max column, this is the same kind of module under a different runtime.
- **zombiezen**: modernc's SQLite behind its own API. The others are used through `database/sql`.

## Starting a module

| Module | Compile | From the cache |
|---|---:|---:|
| QuickJS (1.6 MB) | 62 ms | 2.1 ms |
| SQLite (1.4 MB) | 74 ms | 3.1 ms |

Measured in process on Linux under WSL 2, best of seven. [The module cache](../../docs/cache.md) has the details, and [images compiled ahead of time](../../docs/aot.md) covers the other way to avoid compiling at start.
