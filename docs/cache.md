# The module cache

An engine with a cache directory keeps the image of every module it compiles there, and loads a module from there when it is compiled again: by the same engine, by another, or by another process months later. Compiling the module is then replaced by reading a file and placing its code.

```go
dir, err := os.UserCacheDir()
if err != nil { ... }
engine, err := max.NewEngineWithConfig(max.Config{CacheDir: filepath.Join(dir, "myapp", "max")})
```

`Compile`, `CompileNamed`, `CompileFile` and the `Instantiate` functions all go through it. The `max` command has it as `max run -cache <dir>`, and the environment variable `MAX_CACHE_DIR` gives a directory to every engine in the process whose `Config` names none. The variable is read once, when the process starts.

| Module | Compile | From the cache | Entry |
|---|---|---|---|
| QuickJS (1.6 MB) | 62 ms | 2.1 ms | 2.5 MB |
| SQLite (1.4 MB) | 74 ms | 3.1 ms | 3.5 MB |

Times measured in process on a 12-core i5-13400F, Linux under WSL 2, best of seven. The sizes are those of `examples/qjs.wasm` and `examples/sqlite.wasm` and of their entries.

As a whole process on Windows, `max run examples/qjs.wasm -- -e "console.log(1)"` takes 79 ms without the cache and 15 ms with it (best of 15, interleaved). Wasmer 5.0.4, which caches its own compiled modules, takes 32 ms for the same.

## What an entry is

An entry is the module's encoded image, the same bytes `max compile` writes ([aot.md](aot.md)), in a file named by its key: the key's 64 hexadecimal digits and the extension `.maximg`. The key is a SHA-256 of everything that decides the image:

- the module's bytes and the name it is compiled under. For `CompileFile` the name is the path exactly as it was passed, so the same file reached by another path gets an entry of its own;
- the engine's configuration: every optimization switch, and whether it compiles for guard pages;
- every `MAX_` environment variable but `MAX_CACHE_DIR`, since several change the generated code;
- the architecture, the image format's version and the ABI (`abi.Hash`);
- the compiler itself: `imagebuild.SourceHash`, a hash of the sources of every package that decides what a module compiles to.

So an entry is used only by the same compiler with the same configuration for the same module. One directory can serve several programs, configurations and versions of Max at once, and upgrading Max needs no cleanup: the new version does not find the old entries and compiles again.

There is no index and no lock: the directory is the cache. A file under an entry's name is either a complete image or it is ignored:

- **Writes are atomic.** An entry is written to a temporary file in the same directory (`tmp-` and a random suffix) and renamed into place, so a reader, in this process or another, sees the whole entry or none. Processes that compile the same module at the same time write the same bytes, and one of them wins.
- **Reads are checked.** The image's header carries its length and a CRC-32C of everything else. A truncated, damaged or foreign file fails to decode, counts as a miss and as an error, and is replaced by the compile that follows.
- **Failures cost a compile and nothing else.** A full disk, a read-only directory or a file another process holds open leaves the cache as it was. `Engine.CacheStats` returns a `CacheStats` with three counters: `Hits`, modules loaded from the cache; `Misses`, modules compiled because the cache did not have them; and `Errors`, entries that could not be used or written.

Only a directory that cannot be created is an error, from `NewEngine`: that is a misconfiguration, not a cache that happens to be cold.

## Size

The cache grows by one entry for every distinct module, configuration and version of Max that uses it, each a little larger than the module itself. `Config.CacheMaxBytes` limits what the entries take up: 1 GiB if it is zero, and nothing if it is negative.

When a new entry takes the cache past the limit, the entries used longest ago are removed until the rest fit in nine tenths of it. The entry just stored always stays. An entry's modification time is when it was last used: loading one that was last used over an hour ago sets it to now. Temporary files more than an hour old, left by a process that died while writing, are removed whenever an engine lists the directory to check the limit (see below). A cache without a limit is never listed, so there they stay until someone deletes them.

Trimming looks only at the cache's own files, and the limit counts only them, so the directory should hold nothing else. Listing a directory is slow, so an engine lists it at its first store and then only when what it has stored since may have passed the limit; a cache shared by many processes can therefore exceed its limit for a while.

Deleting the directory, or any file in it, is always safe, also while programs are using it.

## Trust

An entry is native code. A process that loads one runs whatever the file contains, with its own privileges: the WebAssembly sandbox holds only for code Max itself compiled, and the checksum guards against damage, not against an attacker. The directory must be writable only by users who are trusted to run code as the program does. The engine creates it with mode 0700, and its entries with 0600; a directory that already exists keeps the permissions it has. Do not point it at a shared temporary directory.

## What it does not cover

- **Engines for another architecture** (`NewEngineForArch`) and **`CompileImage`**: they produce images for the caller to keep.
- **Engines with `GenerateDisasm`**: an image carries no disassembly.
- **Instantiation.** Only compiling is replaced. Making an instance costs what it did.
