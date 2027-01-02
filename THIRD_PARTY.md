# Third-party software

Max's own code has two dependencies, `golang.org/x/sys` and `golang.org/x/arch`
(BSD 3-Clause, the Go Authors). The test and benchmark modules also use
[wazero](https://github.com/tetratelabs/wazero) (Apache-2.0) as the reference Max is
compared with, and the benchmarks also [wago](https://github.com/wago-org/wago)
(MPL-2.0). None of these is copied into this repository.

The repository does contain three WebAssembly programs built from other projects.
They are used by the examples, tests and benchmarks, and are not part of the `max`
packages a program imports.

## QuickJS-ng

`examples/qjs.wasm` is the `qjs` interpreter of
[QuickJS-ng](https://github.com/quickjs-ng/quickjs), built with wasi-sdk.

```
The MIT License (MIT)

Copyright (c) 2017-2026 Fabrice Bellard
Copyright (c) 2017-2024 Charlie Gordon
Copyright (c) 2023-2026 Ben Noordhuis
Copyright (c) 2023-2026 Saúl Ibarra Corretgé

Permission is hereby granted, free of charge, to any person obtaining a copy
of this software and associated documentation files (the "Software"), to deal
in the Software without restriction, including without limitation the rights
to use, copy, modify, merge, publish, distribute, sublicense, and/or sell
copies of the Software, and to permit persons to whom the Software is
furnished to do so, subject to the following conditions:

The above copyright notice and this permission notice shall be included in
all copies or substantial portions of the Software.

THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL
THE AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM,
OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN
THE SOFTWARE.
```

## SQLite and go-sqlite3

`examples/sqlite.wasm` and `test/testdata/speedtest1.wasm` are SQLite 3.51.3 and its
`speedtest1` program, as built by
[ncruces/go-sqlite3](https://github.com/ncruces/go-sqlite3), with that project's C
wrapper functions.

[SQLite](https://sqlite.org/copyright.html) is in the public domain. go-sqlite3:

```
MIT License

Copyright (c) 2023 Nuno Cruces

Permission is hereby granted, free of charge, to any person obtaining a copy
of this software and associated documentation files (the "Software"), to deal
in the Software without restriction, including without limitation the rights
to use, copy, modify, merge, publish, distribute, sublicense, and/or sell
copies of the Software, and to permit persons to whom the Software is
furnished to do so, subject to the following conditions:

The above copyright notice and this permission notice shall be included in
all copies or substantial portions of the Software.

THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL
THE AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM,
OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN
THE SOFTWARE.
```

## wasi-libc

The three programs are linked with [wasi-libc](https://github.com/WebAssembly/wasi-libc),
the C library of wasi-sdk, which is under the Apache License 2.0 with LLVM exceptions
and, for the parts it takes from musl and other libraries, the MIT and BSD licences
listed in its `LICENSE` file.

## Test suites

The WebAssembly specification tests and the WASI tests are not in this repository:
`go generate ./test/spectest` and `go generate ./test/wasitest`, run from the
repository root, fetch them.
