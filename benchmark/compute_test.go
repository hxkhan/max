package benchmark

import (
	"github.com/hxkhan/max/benchmark/cgo"
	"testing"
)

// Pure Go Reference Implementations

func addGo(a, b int) int {
	return a + b
}

func clampGo(v, low, high int64) int64 {
	if v < low {
		return low
	}
	if v > high {
		return high
	}
	return v
}

func fibGo(n int) int {
	if n < 2 {
		return n
	}
	return fibGo(n-1) + fibGo(n-2)
}

func sumGo(n int64) int64 {
	var total int64
	for i := int64(1); i <= n; i++ {
		total += i
	}
	return total
}

func collatzGo(n int64) int64 {
	var steps int64
	for n > 1 {
		if n%2 == 0 {
			n = n / 2
		} else {
			n = 3*n + 1
		}
		steps++
	}
	return steps
}

func gcdGo(a, b int64) int64 {
	ua := uint64(a)
	ub := uint64(b)
	for ub != 0 {
		t := ub
		ub = ua % ub
		ua = t
	}
	return int64(ua)
}

func hashMixGo(x uint64) uint64 {
	h := (x ^ (x >> 30)) * 0xbf58476d1ce4e5b9
	h = (h ^ (h >> 27)) * 0x94d049bb133111eb
	return h ^ (h >> 31)
}

func isPrimeGo(n int64) int64 {
	if n <= 1 {
		return 0
	}
	if n <= 3 {
		return 1
	}
	if n%2 == 0 || n%3 == 0 {
		return 0
	}
	d := int64(5)
	for d*d <= n {
		if n%d == 0 || n%(d+2) == 0 {
			return 0
		}
		d += 6
	}
	return 1
}

func powGo(base, exp int64) int64 {
	result := int64(1)
	for exp > 0 {
		if exp&1 != 0 {
			result *= base
		}
		base *= base
		exp >>= 1
	}
	return result
}

// Benchmark: Add(40, 2)

const (
	addA        = 40
	addB        = 2
	addExpected = 42
)

func BenchmarkAddGo(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		res := addGo(addA, addB)
		if res != addExpected {
			b.Fatalf("unexpected: %d", res)
		}
	}
}

func BenchmarkAddCGo(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		res := cgo.Add(addA, addB)
		if res != addExpected {
			b.Fatalf("unexpected: %d", res)
		}
	}
}

func BenchmarkAddWazero(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		res, err := wazeroAdd.Call(ctx, uint64(addA), uint64(addB))
		if err != nil {
			b.Fatal(err)
		}
		if res[0] != uint64(addExpected) {
			b.Fatalf("unexpected: %d", res[0])
		}
	}
}

func BenchmarkAddWago(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		res, err := wagoAdd.Invoke(uint64(addA), uint64(addB))
		if err != nil {
			b.Fatal(err)
		}
		if res[0] != uint64(addExpected) {
			b.Fatalf("unexpected: %d", res[0])
		}
	}
}

func BenchmarkAddMax(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		res, err := maxAdd.Call2(uint64(addA), uint64(addB))
		if err != nil {
			b.Fatal(err)
		}
		if res != uint64(addExpected) {
			b.Fatalf("unexpected: %d", res)
		}
	}
}

// Benchmark: HostCall(10, 20)

const (
	hostAddA        = int64(10)
	hostAddB        = int64(20)
	hostAddExpected = int64(30)
)

func BenchmarkHostCallGo(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		res := HostAdd(hostAddA, hostAddB)
		if res != hostAddExpected {
			b.Fatalf("unexpected: %d", res)
		}
	}
}

func BenchmarkHostCallWazero(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		res, err := wazeroCallHostAdd.Call(ctx, uint64(hostAddA), uint64(hostAddB))
		if err != nil {
			b.Fatal(err)
		}
		if int64(res[0]) != hostAddExpected {
			b.Fatalf("unexpected: %d", res[0])
		}
	}
}

func BenchmarkHostCallWago(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		res, err := wagoCallHostAdd.Invoke(uint64(hostAddA), uint64(hostAddB))
		if err != nil {
			b.Fatal(err)
		}
		if int64(res[0]) != hostAddExpected {
			b.Fatalf("unexpected: %d", res[0])
		}
	}
}

func BenchmarkHostCallMax(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		res, err := maxCallHostAdd.Call2(uint64(hostAddA), uint64(hostAddB))
		if err != nil {
			b.Fatal(err)
		}
		if int64(res) != hostAddExpected {
			b.Fatalf("unexpected: %d", res)
		}
	}
}

// Benchmark: Clamp(150, 0, 100) - Multi-Argument Handle (Call3)

const (
	clampVal      = int64(150)
	clampLow      = int64(0)
	clampHigh     = int64(100)
	clampExpected = int64(100)
)

func BenchmarkClampGo(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		res := clampGo(clampVal, clampLow, clampHigh)
		if res != clampExpected {
			b.Fatalf("unexpected: %d", res)
		}
	}
}

func BenchmarkClampWazero(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		res, err := wazeroClamp.Call(ctx, uint64(clampVal), uint64(clampLow), uint64(clampHigh))
		if err != nil {
			b.Fatal(err)
		}
		if int64(res[0]) != clampExpected {
			b.Fatalf("unexpected: %d", res[0])
		}
	}
}

func BenchmarkClampWago(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		res, err := wagoClamp.Invoke(uint64(clampVal), uint64(clampLow), uint64(clampHigh))
		if err != nil {
			b.Fatal(err)
		}
		if int64(res[0]) != clampExpected {
			b.Fatalf("unexpected: %d", res[0])
		}
	}
}

func BenchmarkClampMax(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		res, err := maxClamp.Call3(uint64(clampVal), uint64(clampLow), uint64(clampHigh))
		if err != nil {
			b.Fatal(err)
		}
		if int64(res) != clampExpected {
			b.Fatalf("unexpected: %d", res)
		}
	}
}

// Benchmark: Fib(20) - Recursive Function Calls

const (
	fibN        = 20
	fibExpected = 6765
)

func BenchmarkFib20Go(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		res := fibGo(fibN)
		if res != fibExpected {
			b.Fatalf("unexpected: %d", res)
		}
	}
}

func BenchmarkFib20CGo(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		res := cgo.Fib(fibN)
		if res != fibExpected {
			b.Fatalf("unexpected: %d", res)
		}
	}
}

func BenchmarkFib20Wazero(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		res, err := wazeroFib.Call(ctx, uint64(fibN))
		if err != nil {
			b.Fatal(err)
		}
		if res[0] != uint64(fibExpected) {
			b.Fatalf("unexpected: %d", res[0])
		}
	}
}

func BenchmarkFib20Wago(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		res, err := wagoFib.Invoke(uint64(fibN))
		if err != nil {
			b.Fatal(err)
		}
		if res[0] != uint64(fibExpected) {
			b.Fatalf("unexpected: %d", res[0])
		}
	}
}

func BenchmarkFib20Max(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		res, err := maxFib.Call1(uint64(fibN))
		if err != nil {
			b.Fatal(err)
		}
		if res != uint64(fibExpected) {
			b.Fatalf("unexpected: %d", res)
		}
	}
}

// Benchmark: Sum(1000) - Tight Loop

const (
	sumN        = int64(1000)
	sumExpected = int64(500500)
)

func BenchmarkSum1000Go(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		res := sumGo(sumN)
		if res != sumExpected {
			b.Fatalf("unexpected: %d", res)
		}
	}
}

func BenchmarkSum1000CGo(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		res := cgo.Sum(sumN)
		if res != sumExpected {
			b.Fatalf("unexpected: %d", res)
		}
	}
}

func BenchmarkSum1000Wazero(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		res, err := wazeroSum.Call(ctx, uint64(sumN))
		if err != nil {
			b.Fatal(err)
		}
		if int64(res[0]) != sumExpected {
			b.Fatalf("unexpected: %d", res[0])
		}
	}
}

func BenchmarkSum1000Wago(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		res, err := wagoSum.Invoke(uint64(sumN))
		if err != nil {
			b.Fatal(err)
		}
		if int64(res[0]) != sumExpected {
			b.Fatalf("unexpected: %d", res[0])
		}
	}
}

func BenchmarkSum1000Max(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		res, err := maxSum.Call1(uint64(sumN))
		if err != nil {
			b.Fatal(err)
		}
		if int64(res) != sumExpected {
			b.Fatalf("unexpected: %d", res)
		}
	}
}

// Benchmark: Collatz(837799) - Dynamic Loop Branching

const (
	collatzInput    = int64(837799)
	collatzExpected = int64(524)
)

func BenchmarkCollatzGo(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		res := collatzGo(collatzInput)
		if res != collatzExpected {
			b.Fatalf("unexpected: %d", res)
		}
	}
}

func BenchmarkCollatzCGo(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		res := cgo.Collatz(collatzInput)
		if res != collatzExpected {
			b.Fatalf("unexpected: %d", res)
		}
	}
}

func BenchmarkCollatzWazero(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		res, err := wazeroCollatz.Call(ctx, uint64(collatzInput))
		if err != nil {
			b.Fatal(err)
		}
		if int64(res[0]) != collatzExpected {
			b.Fatalf("unexpected: %d", res[0])
		}
	}
}

func BenchmarkCollatzWago(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		res, err := wagoCollatz.Invoke(uint64(collatzInput))
		if err != nil {
			b.Fatal(err)
		}
		if int64(res[0]) != collatzExpected {
			b.Fatalf("unexpected: %d", res[0])
		}
	}
}

func BenchmarkCollatzMax(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		res, err := maxCollatz.Call1(uint64(collatzInput))
		if err != nil {
			b.Fatal(err)
		}
		if int64(res) != collatzExpected {
			b.Fatalf("unexpected: %d", res)
		}
	}
}

// Benchmark: Gcd(1234567890, 987654321) - Modulo Loop

const (
	gcdA        = int64(1234567890)
	gcdB        = int64(987654321)
	gcdExpected = int64(9)
)

func BenchmarkGcdGo(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		res := gcdGo(gcdA, gcdB)
		if res != gcdExpected {
			b.Fatalf("unexpected: %d", res)
		}
	}
}

func BenchmarkGcdCGo(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		res := cgo.Gcd(gcdA, gcdB)
		if res != gcdExpected {
			b.Fatalf("unexpected: %d", res)
		}
	}
}

func BenchmarkGcdWazero(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		res, err := wazeroGcd.Call(ctx, uint64(gcdA), uint64(gcdB))
		if err != nil {
			b.Fatal(err)
		}
		if int64(res[0]) != gcdExpected {
			b.Fatalf("unexpected: %d", res[0])
		}
	}
}

func BenchmarkGcdWago(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		res, err := wagoGcd.Invoke(uint64(gcdA), uint64(gcdB))
		if err != nil {
			b.Fatal(err)
		}
		if int64(res[0]) != gcdExpected {
			b.Fatalf("unexpected: %d", res[0])
		}
	}
}

func BenchmarkGcdMax(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		res, err := maxGcd.Call2(uint64(gcdA), uint64(gcdB))
		if err != nil {
			b.Fatal(err)
		}
		if int64(res) != gcdExpected {
			b.Fatalf("unexpected: %d", res)
		}
	}
}

// Benchmark: HashMix(0x123456789abcdef0) - Straight-Line Shifts and XORs

const (
	hashMixInput    = uint64(0x123456789abcdef0)
	hashMixExpected = uint64(0x9629f58e8ec5b906)
)

func BenchmarkHashMixGo(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		res := hashMixGo(hashMixInput)
		if res != hashMixExpected {
			b.Fatalf("unexpected: %x, want: %x", res, hashMixExpected)
		}
	}
}

func BenchmarkHashMixCGo(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		res := cgo.HashMix(hashMixInput)
		if res != hashMixExpected {
			b.Fatalf("unexpected: %x, want: %x", res, hashMixExpected)
		}
	}
}

func BenchmarkHashMixWazero(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		res, err := wazeroHashMix.Call(ctx, hashMixInput)
		if err != nil {
			b.Fatal(err)
		}
		if res[0] != hashMixExpected {
			b.Fatalf("unexpected: %x, want: %x", res[0], hashMixExpected)
		}
	}
}

func BenchmarkHashMixWago(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		res, err := wagoHashMix.Invoke(hashMixInput)
		if err != nil {
			b.Fatal(err)
		}
		if res[0] != hashMixExpected {
			b.Fatalf("unexpected: %x, want: %x", res[0], hashMixExpected)
		}
	}
}

func BenchmarkHashMixMax(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		res, err := maxHashMix.Call1(hashMixInput)
		if err != nil {
			b.Fatal(err)
		}
		if res != hashMixExpected {
			b.Fatalf("unexpected: %x, want: %x", res, hashMixExpected)
		}
	}
}

// Benchmark: IsPrime(1000000007) - Prime Sieve Loops & Branch Prediction

const (
	isPrimeN        = int64(1000000007)
	isPrimeExpected = int64(1)
)

func BenchmarkIsPrimeGo(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		res := isPrimeGo(isPrimeN)
		if res != isPrimeExpected {
			b.Fatalf("unexpected: %d", res)
		}
	}
}

func BenchmarkIsPrimeWazero(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		res, err := wazeroIsPrime.Call(ctx, uint64(isPrimeN))
		if err != nil {
			b.Fatal(err)
		}
		if int64(res[0]) != isPrimeExpected {
			b.Fatalf("unexpected: %d", res[0])
		}
	}
}

func BenchmarkIsPrimeWago(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		res, err := wagoIsPrime.Invoke(uint64(isPrimeN))
		if err != nil {
			b.Fatal(err)
		}
		if int64(res[0]) != isPrimeExpected {
			b.Fatalf("unexpected: %d", res[0])
		}
	}
}

func BenchmarkIsPrimeMax(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		res, err := maxIsPrime.Call1(uint64(isPrimeN))
		if err != nil {
			b.Fatal(err)
		}
		if int64(res) != isPrimeExpected {
			b.Fatalf("unexpected: %d", res)
		}
	}
}

// Benchmark: Pow(3, 35) - Exponentiation by Squaring

const (
	powBase     = int64(3)
	powExp      = int64(35)
	powExpected = int64(50031545098999707)
)

func BenchmarkPowGo(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		res := powGo(powBase, powExp)
		if res != powExpected {
			b.Fatalf("unexpected: %d, want: %d", res, powExpected)
		}
	}
}

func BenchmarkPowWazero(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		res, err := wazeroPow.Call(ctx, uint64(powBase), uint64(powExp))
		if err != nil {
			b.Fatal(err)
		}
		if int64(res[0]) != powExpected {
			b.Fatalf("unexpected: %d, want: %d", res[0], powExpected)
		}
	}
}

func BenchmarkPowWago(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		res, err := wagoPow.Invoke(uint64(powBase), uint64(powExp))
		if err != nil {
			b.Fatal(err)
		}
		if int64(res[0]) != powExpected {
			b.Fatalf("unexpected: %d, want: %d", res[0], powExpected)
		}
	}
}

func BenchmarkPowMax(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		res, err := maxPow.Call2(uint64(powBase), uint64(powExp))
		if err != nil {
			b.Fatal(err)
		}
		if int64(res) != powExpected {
			b.Fatalf("unexpected: %d, want: %d", res, powExpected)
		}
	}
}
