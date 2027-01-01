package cgo

/*
#include <stdint.h>

int64_t add(int64_t a, int64_t b)
{
    return a + b;
}

int64_t fib(int64_t n)
{
    if (n < 2) {
        return n;
    }
    return fib(n - 1) + fib(n - 2);
}

int64_t sum(int64_t n)
{
    int64_t total = 0;
    for (int64_t i = 1; i <= n; i++) {
        total += i;
    }
    return total;
}

int64_t collatz(int64_t n)
{
    int64_t steps = 0;
    while (n > 1) {
        if ((uint64_t)n % 2 == 0) {
            n = (int64_t)((uint64_t)n / 2);
        } else {
            n = 3 * n + 1;
        }
        steps++;
    }
    return steps;
}

int64_t gcd(int64_t a, int64_t b)
{
    uint64_t ua = (uint64_t)a;
    uint64_t ub = (uint64_t)b;
    while (ub != 0) {
        uint64_t t = ub;
        ub = ua % ub;
        ua = t;
    }
    return (int64_t)ua;
}

int64_t hash_mix(int64_t x)
{
    uint64_t h = (uint64_t)x;
    h = (h ^ (h >> 30)) * 0xbf58476d1ce4e5b9ULL;
    h = (h ^ (h >> 27)) * 0x94d049bb133111ebULL;
    return (int64_t)(h ^ (h >> 31));
}

int64_t mem_sum(const int32_t *ptr, int32_t len)
{
    int64_t total = 0;
    for (int32_t i = 0; i < len; i++) {
        total += ptr[i];
    }
    return total;
}

void mem_fill(int32_t *ptr, int32_t len, int32_t val)
{
    for (int32_t i = 0; i < len; i++) {
        ptr[i] = val;
    }
}

void mem_copy(const int32_t *src, int32_t *dst, int32_t len)
{
    for (int32_t i = 0; i < len; i++) {
        dst[i] = src[i];
    }
}
*/
import "C"
import "unsafe"

func Add(a, b int) int {
	return int(C.add(C.int64_t(a), C.int64_t(b)))
}

func Fib(n int) int {
	return int(C.fib(C.int64_t(n)))
}

func Sum(n int64) int64 {
	return int64(C.sum(C.int64_t(n)))
}

func Collatz(n int64) int64 {
	return int64(C.collatz(C.int64_t(n)))
}

func Gcd(a, b int64) int64 {
	return int64(C.gcd(C.int64_t(a), C.int64_t(b)))
}

func HashMix(x uint64) uint64 {
	return uint64(C.hash_mix(C.int64_t(x)))
}

func MemSum(ptr *uint32, len int32) int64 {
	return int64(C.mem_sum((*C.int32_t)(unsafe.Pointer(ptr)), C.int32_t(len)))
}

func MemFill(ptr *uint32, len int32, val uint32) {
	C.mem_fill((*C.int32_t)(unsafe.Pointer(ptr)), C.int32_t(len), C.int32_t(val))
}

func MemCopy(src, dst *uint32, len int32) {
	C.mem_copy((*C.int32_t)(unsafe.Pointer(src)), (*C.int32_t)(unsafe.Pointer(dst)), C.int32_t(len))
}
