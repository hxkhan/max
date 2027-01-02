# Benchmarks

Measured on an Intel Core i5-13400F. Every number here comes from a benchmark in the repository or from a public benchmark suite, and the section on each says how to run it.

## Other runtimes

The [benchmark package](../../benchmark) runs the same work on Max and on two other WebAssembly compilers written in Go, [wazero](https://wazero.io) (v1.12.0) and [wago](https://wago.sh) (v0.1.0-beta.20), and the small functions also as Go and as C through cgo. The tables show medians of at least five interleaved runs on 1 January 2027, with the processes pinned to 12 logical CPUs, and the fastest of the three runtimes in bold.

The tables are from Linux, under WSL 2, because that is where wago is at its best: it has a second, optimizing compiler there, which vectorizes simple array loops, and on Windows its code for most of these programs is slower. [Windows](#windows) has those numbers.

### The cost of a call

`add(a, b)` does almost nothing, so this measures the crossing from Go into the function and back. Each runtime is called in the fastest way it offers:

| `add(a, b)` | Time per call | Allocations |
|---|---:|---:|
| Go | 0.15 ns | 0 |
| **Max** | **7.5 ns** | **0** |
| wago, in a session | 10.0 ns | 0 |
| wazero, `CallWithStack` | 15.0 ns | 0 |
| C through cgo | 25.4 ns | 0 |

The ordinary call takes 35.0 ns and two allocations on wazero, and 66.3 ns on wago, or about 160 ns when the module imports a function.

### Compiled code

Go calls each of these functions once and the work happens inside the module, so this measures the code each compiler produces:

| | Go | C through cgo | wazero | wago | Max |
|---|---:|---:|---:|---:|---:|
| `fib(20)`, recursive | 29.6 µs | 10.2 µs | 37.0 µs | **19.3 µs** | 19.4 µs |
| Collatz steps, a loop | 438 ns | 260 ns | 2,552 ns | 657 ns | **463 ns** |
| primality test by trial division | 26.1 µs | | **26.2 µs** | 26.3 µs | 26.7 µs |
| sum 1,000 integers in memory | 254 ns | 262 ns | 741 ns | **227 ns** | 359 ns |
| fill 1,000 integers, in a loop | 256 ns | 151 ns | 731 ns | **200 ns** | 320 ns |
| copy 1,000 integers, in a loop | 34 ns | 197 ns | 1,166 ns | **201 ns** | 405 ns |
| copy them with `memory.copy` | | | 72 ns | 196 ns | **41 ns** |
| fill them with `memory.fill` | | | 95 ns | 184 ns | **26 ns** |

The module imports a function, so about 160 ns of each of wago's times is the call. Its array loops are therefore further ahead than the table shows, and more so on longer arrays. The differences in `fib(20)` and in the primality test are smaller than the variation between runs. Go copies with its own `copy`.

### A real program

QuickJS is a JavaScript engine of about 1,500 functions, compiled to WebAssembly. Each run starts a new instance and executes one script:

| Script | wazero | wago | Max |
|---|---:|---:|---:|
| `fib(32)` in JavaScript | 483 ms | 318 ms | **236 ms** |
| sieve of 2,000,000 numbers | 552 ms | 335 ms | **287 ms** |
| sort 50,000 numbers | 64.4 ms | 44.6 ms | **31.3 ms** |
| 50,000 object properties | 45.5 ms | 24.7 ms | **19.4 ms** |
| match a regular expression | 40.1 ms | 19.3 ms | **14.6 ms** |
| 2,000,000 square roots | 318 ms | 181 ms | **119 ms** |

### Windows

The same on the same machine, pinned to its P-cores:

| | wazero | wago | Max |
|---|---:|---:|---:|
| one call of `add(a, b)`, as above | 14.3 ns | 10.0 ns | **7.1 ns** |
| `fib(20)`, recursive | 37.4 µs | 40.0 µs | **19.3 µs** |
| Collatz steps | 2,575 ns | 766 ns | **454 ns** |
| primality test | 26.3 µs | 26.3 µs | **26.1 µs** |
| sum 1,000 integers in memory | 731 ns | 690 ns | **361 ns** |
| fill 1,000 integers, in a loop | 712 ns | 689 ns | **315 ns** |
| copy 1,000 integers, in a loop | 1,190 ns | 866 ns | **407 ns** |
| QuickJS: `fib(32)` in JavaScript | 478 ms | 343 ms | **234 ms** |
| QuickJS: sieve of 2,000,000 numbers | 543 ms | 400 ms | **278 ms** |
| QuickJS: sort 50,000 numbers | 61.7 ms | 46.8 ms | **31.3 ms** |
| QuickJS: 50,000 object properties | 45.2 ms | 28.8 ms | **20.1 ms** |
| QuickJS: match a regular expression | 37.9 ms | 24.4 ms | **14.5 ms** |
| QuickJS: 2,000,000 square roots | 324 ms | 212 ms | **123 ms** |

### Running them

```bash
cd benchmark
go test -run '^$' -bench . -benchmem     # needs a C compiler for the cgo rows
go test -run '^$' -bench QuickJS
```

On a processor with two kinds of cores, pin the run to the fast ones (`taskset` on Linux, `start /affinity` on Windows), or the times of one benchmark can double from run to run.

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
