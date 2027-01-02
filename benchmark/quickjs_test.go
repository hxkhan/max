package benchmark

import (
	"bytes"
	"encoding/binary"
	"errors"
	"io"
	"os"
	"testing"
	"time"

	"github.com/hxkhan/max"
	"github.com/hxkhan/max/wasi"

	"github.com/tetratelabs/wazero"
	"github.com/tetratelabs/wazero/imports/wasi_snapshot_preview1"
	"github.com/tetratelabs/wazero/sys"
	"github.com/wago-org/wago"
)

// QuickJS, a JavaScript engine compiled to WebAssembly, running one script per
// iteration: a new instance of a compiled module, a real program of 1,500 functions.

var quickjsScripts = []struct{ name, script string }{
	{"Fib32", `function fib(n){return n<2?n:fib(n-1)+fib(n-2)} print(fib(32))`},
	{"Sieve", `function sieve(n){let a=new Uint8Array(n);for(let i=2;i*i<n;i++)if(!a[i])for(let j=i*i;j<n;j+=i)a[j]=1;let c=0;for(let i=2;i<n;i++)if(!a[i])c++;return c} print(sieve(2000000))`},
	{"ArraySort", `let a=[];for(let i=0;i<50000;i++)a.push(Math.sin(i));a.sort((x,y)=>x-y);print(a[0],a[49999])`},
	{"ObjectProp", `let o={};for(let i=0;i<50000;i++)o['k'+i]=i;let s=0;for(let i=0;i<50000;i++)s+=o['k'+i];print(s)`},
	{"StringRegex", `let s='The quick brown fox jumps over the lazy dog. ';s=s.repeat(5000);let m=s.match(/(\w+)\s+/g);print(m.length)`},
	{"Float", `let x=0;for(let i=1;i<2000000;i++)x+=Math.sqrt(i)*1.5/i;print(x)`},
}

// quickjsRuntimes compile QuickJS and return a function that runs a script in a new
// instance, writing what it prints to out.
var quickjsRuntimes = []struct {
	name string
	load func(tb testing.TB, qjs []byte) func(script string, out io.Writer) error
}{
	{"Wazero", quickjsWazero},
	{"Wago", quickjsWago},
	{"Max", quickjsMax},
}

func quickjsWasm(tb testing.TB) []byte {
	qjs, err := os.ReadFile("../examples/qjs.wasm")
	if err != nil {
		tb.Fatal(err)
	}
	return qjs
}

func BenchmarkQuickJS(b *testing.B) {
	qjs := quickjsWasm(b)
	for _, rt := range quickjsRuntimes {
		b.Run(rt.name, func(b *testing.B) {
			run := rt.load(b, qjs)
			for _, s := range quickjsScripts {
				b.Run(s.name, func(b *testing.B) {
					for i := 0; i < b.N; i++ {
						if err := run(s.script, io.Discard); err != nil {
							b.Fatal(err)
						}
					}
				})
			}
		})
	}
}

// TestQuickJS checks that every runtime prints the same.
func TestQuickJS(t *testing.T) {
	qjs := quickjsWasm(t)
	want := map[string]string{}
	for _, rt := range quickjsRuntimes {
		run := rt.load(t, qjs)
		for _, s := range quickjsScripts {
			var out bytes.Buffer
			if err := run(s.script, &out); err != nil {
				t.Fatalf("%s: %s: %v", rt.name, s.name, err)
			}
			if want[s.name] == "" {
				want[s.name] = out.String()
			}
			if got := out.String(); got == "" || got != want[s.name] {
				t.Errorf("%s: %s printed %q, want %q", rt.name, s.name, got, want[s.name])
			}
		}
	}
}

func quickjsMax(tb testing.TB, qjs []byte) func(string, io.Writer) error {
	eng, err := max.NewEngine()
	if err != nil {
		tb.Fatal(err)
	}
	tb.Cleanup(func() { eng.Close() })
	if _, err := wasi.Register(eng, wasi.DefaultConfig()); err != nil {
		tb.Fatal(err)
	}
	mod, err := eng.Compile(qjs)
	if err != nil {
		tb.Fatal(err)
	}
	return func(script string, out io.Writer) error {
		wctx, err := wasi.NewContext(wasi.DefaultConfig().WithArgs("qjs", "-e", script).WithStdout(out))
		if err != nil {
			return err
		}
		defer wctx.Close()
		inst, err := mod.Instantiate()
		if err != nil {
			return err
		}
		defer inst.Close()
		inst.SetData(wctx)
		_, err = wasi.Run(inst)
		return err
	}
}

func quickjsWazero(tb testing.TB, qjs []byte) func(string, io.Writer) error {
	rt := wazero.NewRuntimeWithConfig(ctx, wazero.NewRuntimeConfigCompiler())
	tb.Cleanup(func() { rt.Close(ctx) })
	wasi_snapshot_preview1.MustInstantiate(ctx, rt)
	mod, err := rt.CompileModule(ctx, qjs)
	if err != nil {
		tb.Fatal(err)
	}
	return func(script string, out io.Writer) error {
		inst, err := rt.InstantiateModule(ctx, mod, wazero.NewModuleConfig().WithName("").
			WithArgs("qjs", "-e", script).WithStdout(out).WithSysNanotime().WithSysWalltime())
		if inst != nil {
			defer inst.Close(ctx)
		}
		if exit := (*sys.ExitError)(nil); errors.As(err, &exit) && exit.ExitCode() == 0 {
			return nil
		}
		return err
	}
}

// Wago's WASI is a module of its own, so the few calls these scripts make are here.
func quickjsWago(tb testing.TB, qjs []byte) func(string, io.Writer) error {
	rt := wago.NewRuntime()
	tb.Cleanup(func() { rt.Close() })
	mod, err := rt.Compile(qjs)
	if err != nil {
		tb.Fatal(err)
	}
	var args string // each ends in a zero byte
	var stdout io.Writer
	imports := wago.NewImports()
	for _, imp := range mod.Imports() {
		imports.HostFunc(imp.Module, imp.Name, func(caller wago.Caller, call wago.HostCall) {
			if imp.Name == "proc_exit" {
				panic(wago.HostExit{Code: call.I32(0)})
			}
			arg := func(i int) uint32 { return uint32(call.I32(i)) }
			call.SetI32(0, wasiCall(imp.Name, caller.Memory(), arg, args, stdout))
		}).Params(imp.Params...).Results(imp.Results...)
	}
	return func(script string, out io.Writer) error {
		args, stdout = "qjs\x00-e\x00"+script+"\x00", out
		inst, err := rt.Instantiate(ctx, mod, wago.WithImports(imports))
		if err != nil {
			return err
		}
		defer inst.Close()
		_, err = inst.Invoke("_start")
		if exit := (*wago.ExitError)(nil); errors.As(err, &exit) && exit.Code == 0 {
			return nil
		}
		return err
	}
}

// wasiCall is WASI for a program with arguments and a standard output, and no files.
func wasiCall(name string, mem []byte, arg func(int) uint32, args string, stdout io.Writer) int32 {
	const badf, nosys = 8, 52
	le := binary.LittleEndian
	switch name {
	case "args_sizes_get":
		le.PutUint32(mem[arg(0):], uint32(bytes.Count([]byte(args), []byte{0})))
		le.PutUint32(mem[arg(1):], uint32(len(args)))
	case "args_get":
		argv, buf := arg(0), arg(1)
		copy(mem[buf:], args)
		start := uint32(0)
		for i := range len(args) {
			if args[i] == 0 {
				le.PutUint32(mem[argv:], buf+start)
				argv, start = argv+4, uint32(i)+1
			}
		}
	case "environ_sizes_get":
		le.PutUint32(mem[arg(0):], 0)
		le.PutUint32(mem[arg(1):], 0)
	case "environ_get":
	case "clock_time_get":
		le.PutUint64(mem[arg(2):], uint64(time.Now().UnixNano()))
	case "fd_fdstat_get":
		if arg(0) > 2 {
			return badf
		}
		clear(mem[arg(1):][:24])
		mem[arg(1)] = 2                    // a character device
		le.PutUint64(mem[arg(1)+8:], 1<<6) // fd_write
	case "fd_prestat_get":
		return badf
	case "fd_write":
		n := uint32(0)
		for iov := mem[arg(1):][:8*arg(2)]; len(iov) > 0; iov = iov[8:] {
			p, l := le.Uint32(iov), le.Uint32(iov[4:])
			stdout.Write(mem[p:][:l])
			n += l
		}
		le.PutUint32(mem[arg(3):], n)
	default:
		return nosys
	}
	return 0
}
