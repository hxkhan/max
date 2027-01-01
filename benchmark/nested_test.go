package benchmark

import (
	"testing"

	"github.com/hxkhan/max"
)

// BenchmarkNestedCallMax measures a host function calling back into Wasm: the nested
// entry path (see vm.Env.callNested), on top of a call and a host call.
func BenchmarkNestedCallMax(b *testing.B) {
	eng, _ := max.NewEngine()
	defer eng.Close()
	var add *max.Func
	eng.NewHostModule("env").ExportFunc("host_add", []max.ValType{max.ValTypeI64, max.ValTypeI64}, []max.ValType{max.ValTypeI64},
		func(c *max.Caller, args []uint64) uint64 {
			r, err := add.Call2(args[0], args[1])
			if err != nil {
				panic(err)
			}
			return r
		})
	mod, err := eng.Compile(benchmarkWasmBytes)
	if err != nil {
		b.Fatal(err)
	}
	inst, err := mod.Instantiate()
	if err != nil {
		b.Fatal(err)
	}
	add = inst.Func("add")
	callHostAdd := inst.Func("call_host_add")
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		res, err := callHostAdd.Call2(10, 20)
		if err != nil || res != 30 {
			b.Fatalf("got %d, %v", res, err)
		}
	}
}
