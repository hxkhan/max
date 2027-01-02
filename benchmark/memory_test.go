package benchmark

import (
	"github.com/hxkhan/max/benchmark/cgo"
	"testing"
)

// Pure Go Memory Reference Implementations

func memSumGo(buf []uint32, n int) int64 {
	var total int64
	for i := 0; i < n; i++ {
		total += int64(buf[i])
	}
	return total
}

func memFillGo(buf []uint32, n int, val uint32) {
	for i := 0; i < n; i++ {
		buf[i] = val
	}
}

func memCopyGo(dst, src []uint32, n int) {
	copy(dst[:n], src[:n])
}

// Benchmark: MemSum(0, 1000) - Linear Memory Sequential Reads

const (
	memSrcOffset = uint64(0)
	memDstOffset = uint64(memArrayLen * 4)
	memFillVal   = uint32(42)
	memFillByte  = uint32(42)
	memByteCount = uint64(memArrayLen * 4)
)

func BenchmarkMemSumGo(b *testing.B) {
	b.ReportAllocs()
	initMemBuffers()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = memSumGo(goMemBuf, memArrayLen)
	}
}

func BenchmarkMemSumCGo(b *testing.B) {
	b.ReportAllocs()
	initMemBuffers()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = cgo.MemSum(&cgoMemBuf[0], int32(memArrayLen))
	}
}

func BenchmarkMemSumWazero(b *testing.B) {
	b.ReportAllocs()
	initMemBuffers()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, err := wazeroMemSum.Call(ctx, memSrcOffset, memArrayLen)
		if err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkMemSumWago(b *testing.B) {
	b.ReportAllocs()
	initMemBuffers()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, err := wagoMemSum.Invoke(memSrcOffset, memArrayLen)
		if err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkMemSumMax(b *testing.B) {
	b.ReportAllocs()
	initMemBuffers()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, err := maxMemSum.Call2(memSrcOffset, memArrayLen)
		if err != nil {
			b.Fatal(err)
		}
	}
}

// Benchmark: MemFill(0, 1000, 42) - Linear Memory Sequential Writes

func BenchmarkMemFillGo(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		memFillGo(goMemBuf, memArrayLen, memFillVal)
	}
}

func BenchmarkMemFillCGo(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		cgo.MemFill(&cgoMemBuf[0], int32(memArrayLen), memFillVal)
	}
}

func BenchmarkMemFillWazero(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_, err := wazeroMemFill.Call(ctx, memSrcOffset, memArrayLen, uint64(memFillVal))
		if err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkMemFillWago(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_, err := wagoMemFill.Invoke(memSrcOffset, memArrayLen, uint64(memFillVal))
		if err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkMemFillMax(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_, err := maxMemFill.Call3(memSrcOffset, memArrayLen, uint64(memFillVal))
		if err != nil {
			b.Fatal(err)
		}
	}
}

// Benchmark: MemCopy(0, 4000, 1000) - Loop Load and Store

func BenchmarkMemCopyGo(b *testing.B) {
	b.ReportAllocs()
	src := goMemBuf[:memArrayLen]
	dst := goMemBuf[memArrayLen : memArrayLen*2]
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		memCopyGo(dst, src, memArrayLen)
	}
}

func BenchmarkMemCopyCGo(b *testing.B) {
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		cgo.MemCopy(&cgoMemBuf[0], &cgoMemBuf[memArrayLen], int32(memArrayLen))
	}
}

func BenchmarkMemCopyWazero(b *testing.B) {
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, err := wazeroMemCopy.Call(ctx, memSrcOffset, memDstOffset, memArrayLen)
		if err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkMemCopyWago(b *testing.B) {
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, err := wagoMemCopy.Invoke(memSrcOffset, memDstOffset, memArrayLen)
		if err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkMemCopyMax(b *testing.B) {
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, err := maxMemCopy.Call3(memSrcOffset, memDstOffset, memArrayLen)
		if err != nil {
			b.Fatal(err)
		}
	}
}

// Benchmark: Bulk Memory Operations (memory.copy & memory.fill)

func BenchmarkBulkMemCopyWazero(b *testing.B) {
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, err := wazeroBulkMemCopy.Call(ctx, memSrcOffset, memDstOffset, memByteCount)
		if err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkBulkMemCopyWago(b *testing.B) {
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, err := wagoBulkMemCopy.Invoke(memSrcOffset, memDstOffset, memByteCount)
		if err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkBulkMemCopyMax(b *testing.B) {
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, err := maxBulkMemCopy.Call3(memSrcOffset, memDstOffset, memByteCount)
		if err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkBulkMemFillWazero(b *testing.B) {
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, err := wazeroBulkMemFill.Call(ctx, memSrcOffset, uint64(memFillByte), memByteCount)
		if err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkBulkMemFillWago(b *testing.B) {
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, err := wagoBulkMemFill.Invoke(memSrcOffset, uint64(memFillByte), memByteCount)
		if err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkBulkMemFillMax(b *testing.B) {
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, err := maxBulkMemFill.Call3(memSrcOffset, uint64(memFillByte), memByteCount)
		if err != nil {
			b.Fatal(err)
		}
	}
}
