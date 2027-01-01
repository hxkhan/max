(module $benchmark
    (import "env" "host_add" (func $host_add (param i64 i64) (result i64)))

    (memory (export "memory") 1)

    ;; Integer Arithmetic & Logic

    ;; add(a, b) -> a + b
    (func $add (export "add") (param $a i64) (param $b i64) (result i64)
        (i64.add (local.get $a) (local.get $b))
    )

    ;; call_host_add(a, b) -> host_add(a, b)
    (func $call_host_add (export "call_host_add") (param $a i64) (param $b i64) (result i64)
        (call $host_add (local.get $a) (local.get $b))
    )

    ;; clamp(val, low, high) -> val clamped to [low, high]
    (func $clamp (export "clamp") (param $v i64) (param $low i64) (param $high i64) (result i64)
        (if (result i64) (i64.lt_s (local.get $v) (local.get $low))
            (then (local.get $low))
            (else
                (if (result i64) (i64.gt_s (local.get $v) (local.get $high))
                    (then (local.get $high))
                    (else (local.get $v))
                )
            )
        )
    )

    ;; Algorithms & Loops

    ;; fib(n) -> nth Fibonacci number (recursive)
    (func $fib (export "fib") (param $n i64) (result i64)
        (if (i64.lt_s (local.get $n) (i64.const 2)) (then
            (return (local.get $n))
        ))
        (return (i64.add
            (call $fib (i64.sub (local.get $n) (i64.const 1)))
            (call $fib (i64.sub (local.get $n) (i64.const 2)))
        ))
    )

    ;; sum(n) -> sum of integers from 1 to n (iterative loop)
    (func $sum (export "sum") (param $n i64) (result i64)
        (local $i i64)
        (local $total i64)
        (local.set $i (i64.const 1))
        (local.set $total (i64.const 0))
        (block $break
            (loop $top
                (br_if $break (i64.gt_s (local.get $i) (local.get $n)))
                (local.set $total (i64.add (local.get $total) (local.get $i)))
                (local.set $i (i64.add (local.get $i) (i64.const 1)))
                (br $top)
            )
        )
        (return (local.get $total))
    )

    ;; collatz(n) -> step count to reach 1 in Collatz 3n+1 sequence
    (func $collatz (export "collatz") (param $n i64) (result i64)
        (local $steps i64)
        (local.set $steps (i64.const 0))
        (block $break
            (loop $top
                (br_if $break (i64.le_s (local.get $n) (i64.const 1)))
                (if (i64.eqz (i64.rem_u (local.get $n) (i64.const 2)))
                    (then
                        (local.set $n (i64.div_u (local.get $n) (i64.const 2)))
                    )
                    (else
                        (local.set $n (i64.add (i64.mul (local.get $n) (i64.const 3)) (i64.const 1)))
                    )
                )
                (local.set $steps (i64.add (local.get $steps) (i64.const 1)))
                (br $top)
            )
        )
        (return (local.get $steps))
    )

    ;; gcd(a, b) -> greatest common divisor (Euclidean algorithm)
    (func $gcd (export "gcd") (param $a i64) (param $b i64) (result i64)
        (local $t i64)
        (block $break
            (loop $top
                (br_if $break (i64.eqz (local.get $b)))
                (local.set $t (local.get $b))
                (local.set $b (i64.rem_u (local.get $a) (local.get $b)))
                (local.set $a (local.get $t))
                (br $top)
            )
        )
        (return (local.get $a))
    )

    ;; hash_mix(x) -> SplitMix64 pseudo-random hash mixing function
    (func $hash_mix (export "hash_mix") (param $x i64) (result i64)
        (local $h i64)
        (local.set $h (i64.mul
            (i64.xor (local.get $x) (i64.shr_u (local.get $x) (i64.const 30)))
            (i64.const 0xbf58476d1ce4e5b9)
        ))
        (local.set $h (i64.mul
            (i64.xor (local.get $h) (i64.shr_u (local.get $h) (i64.const 27)))
            (i64.const 0x94d049bb133111eb)
        ))
        (return (i64.xor (local.get $h) (i64.shr_u (local.get $h) (i64.const 31))))
    )

    ;; is_prime(n) -> 1 if prime, 0 if composite
    (func $is_prime (export "is_prime") (param $n i64) (result i64)
        (local $d i64)
        (if (i64.le_s (local.get $n) (i64.const 1))
            (then (return (i64.const 0)))
        )
        (if (i64.le_s (local.get $n) (i64.const 3))
            (then (return (i64.const 1)))
        )
        (if (i32.or
                (i64.eqz (i64.rem_u (local.get $n) (i64.const 2)))
                (i64.eqz (i64.rem_u (local.get $n) (i64.const 3)))
            )
            (then (return (i64.const 0)))
        )
        (local.set $d (i64.const 5))
        (block $done
            (loop $loop
                (br_if $done (i64.gt_s (i64.mul (local.get $d) (local.get $d)) (local.get $n)))
                (if (i32.or
                        (i64.eqz (i64.rem_u (local.get $n) (local.get $d)))
                        (i64.eqz (i64.rem_u (local.get $n) (i64.add (local.get $d) (i64.const 2))))
                    )
                    (then (return (i64.const 0)))
                )
                (local.set $d (i64.add (local.get $d) (i64.const 6)))
                (br $loop)
            )
        )
        (return (i64.const 1))
    )

    ;; pow(base, exp) -> base^exp
    (func $pow (export "pow") (param $base i64) (param $exp i64) (result i64)
        (local $result i64)
        (local.set $result (i64.const 1))
        (block $done
            (loop $loop
                (br_if $done (i64.le_s (local.get $exp) (i64.const 0)))
                (if (i32.wrap_i64 (i64.and (local.get $exp) (i64.const 1)))
                    (then
                        (local.set $result (i64.mul (local.get $result) (local.get $base)))
                    )
                )
                (local.set $base (i64.mul (local.get $base) (local.get $base)))
                (local.set $exp (i64.shr_u (local.get $exp) (i64.const 1)))
                (br $loop)
            )
        )
        (return (local.get $result))
    )

    ;; Linear Memory Operations

    ;; mem_sum(ptr, len) -> sums len i32s from ptr
    (func $mem_sum (export "mem_sum") (param $ptr i32) (param $len i32) (result i64)
        (local $i i32)
        (local $total i64)
        (local.set $i (i32.const 0))
        (local.set $total (i64.const 0))
        (block $break
            (loop $top
                (br_if $break (i32.ge_u (local.get $i) (local.get $len)))
                (local.set $total (i64.add
                    (local.get $total)
                    (i64.extend_i32_u
                        (i32.load (i32.add (local.get $ptr) (i32.shl (local.get $i) (i32.const 2))))
                    )
                ))
                (local.set $i (i32.add (local.get $i) (i32.const 1)))
                (br $top)
            )
        )
        (return (local.get $total))
    )

    ;; mem_fill(ptr, len, val) -> fills len i32s at ptr with val
    (func $mem_fill (export "mem_fill") (param $ptr i32) (param $len i32) (param $val i32)
        (local $i i32)
        (local.set $i (i32.const 0))
        (block $break
            (loop $top
                (br_if $break (i32.ge_u (local.get $i) (local.get $len)))
                (i32.store
                    (i32.add (local.get $ptr) (i32.shl (local.get $i) (i32.const 2)))
                    (local.get $val)
                )
                (local.set $i (i32.add (local.get $i) (i32.const 1)))
                (br $top)
            )
        )
    )

    ;; mem_copy(src, dst, len) -> copies len i32s from src to dst
    (func $mem_copy (export "mem_copy") (param $src i32) (param $dst i32) (param $len i32)
        (local $i i32)
        (local.set $i (i32.const 0))
        (block $break
            (loop $top
                (br_if $break (i32.ge_u (local.get $i) (local.get $len)))
                (i32.store
                    (i32.add (local.get $dst) (i32.shl (local.get $i) (i32.const 2)))
                    (i32.load (i32.add (local.get $src) (i32.shl (local.get $i) (i32.const 2))))
                )
                (local.set $i (i32.add (local.get $i) (i32.const 1)))
                (br $top)
            )
        )
    )

    ;; bulk_mem_fill(dst, val, byteCount) -> memory.fill
    (func $bulk_mem_fill (export "bulk_mem_fill") (param $dst i32) (param $val i32) (param $byteCount i32)
        (memory.fill (local.get $dst) (local.get $val) (local.get $byteCount))
    )

    ;; bulk_mem_copy(src, dst, byteCount) -> memory.copy
    (func $bulk_mem_copy (export "bulk_mem_copy") (param $src i32) (param $dst i32) (param $byteCount i32)
        (memory.copy (local.get $dst) (local.get $src) (local.get $byteCount))
    )

    ;; Floating Point Arithmetic (f64)

    ;; fadd(a, b) -> a + b
    (func $fadd (export "fadd") (param $a f64) (param $b f64) (result f64)
        (f64.add (local.get $a) (local.get $b))
    )

    ;; fsub(a, b) -> a - b
    (func $fsub (export "fsub") (param $a f64) (param $b f64) (result f64)
        (f64.sub (local.get $a) (local.get $b))
    )

    ;; fmul(a, b) -> a * b
    (func $fmul (export "fmul") (param $a f64) (param $b f64) (result f64)
        (f64.mul (local.get $a) (local.get $b))
    )

    ;; fdiv(a, b) -> a / b
    (func $fdiv (export "fdiv") (param $a f64) (param $b f64) (result f64)
        (f64.div (local.get $a) (local.get $b))
    )

    ;; fsqrt(x) -> sqrt(x)
    (func $fsqrt (export "fsqrt") (param $x f64) (result f64)
        (f64.sqrt (local.get $x))
    )
)

