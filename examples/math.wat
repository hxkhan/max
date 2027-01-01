(module $Math
    ;; Basic Integer Arithmetic (i64)

    ;; add(a, b) -> a + b
    (func $add (export "add") (param $a i64) (param $b i64) (result i64)
        (i64.add (local.get $a) (local.get $b))
    )

    ;; sub(a, b) -> a - b
    (func $sub (export "sub") (param $a i64) (param $b i64) (result i64)
        (i64.sub (local.get $a) (local.get $b))
    )

    ;; mul(a, b) -> a * b
    (func $mul (export "mul") (param $a i64) (param $b i64) (result i64)
        (i64.mul (local.get $a) (local.get $b))
    )

    ;; div_s(a, b) -> signed a / b
    (func $div_s (export "div_s") (param $a i64) (param $b i64) (result i64)
        (i64.div_s (local.get $a) (local.get $b))
    )

    ;; div_u(a, b) -> unsigned a / b
    (func $div_u (export "div_u") (param $a i64) (param $b i64) (result i64)
        (i64.div_u (local.get $a) (local.get $b))
    )

    ;; rem_s(a, b) -> signed a % b
    (func $rem_s (export "rem_s") (param $a i64) (param $b i64) (result i64)
        (i64.rem_s (local.get $a) (local.get $b))
    )

    ;; rem_u(a, b) -> unsigned a % b
    (func $rem_u (export "rem_u") (param $a i64) (param $b i64) (result i64)
        (i64.rem_u (local.get $a) (local.get $b))
    )

    ;; Comparisons & Extremes (i64)

    ;; abs(a) -> absolute value of a
    (func $abs (export "abs") (param $a i64) (result i64)
        (if (result i64) (i64.lt_s (local.get $a) (i64.const 0))
            (then (i64.sub (i64.const 0) (local.get $a)))
            (else (local.get $a))
        )
    )

    ;; min(a, b) -> smaller of a and b (signed)
    (func $min (export "min") (param $a i64) (param $b i64) (result i64)
        (if (result i64) (i64.lt_s (local.get $a) (local.get $b))
            (then (local.get $a))
            (else (local.get $b))
        )
    )

    ;; max(a, b) -> larger of a and b (signed)
    (func $max (export "max") (param $a i64) (param $b i64) (result i64)
        (if (result i64) (i64.gt_s (local.get $a) (local.get $b))
            (then (local.get $a))
            (else (local.get $b))
        )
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

    ;; Number Theory & Math Algorithms (i64)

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
        (local.get $a)
    )

    ;; lcm(a, b) -> least common multiple
    (func $lcm (export "lcm") (param $a i64) (param $b i64) (result i64)
        (if (result i64) (i32.or (i64.eqz (local.get $a)) (i64.eqz (local.get $b)))
            (then (i64.const 0))
            (else
                (i64.div_u
                    (i64.mul (local.get $a) (local.get $b))
                    (call $gcd (local.get $a) (local.get $b))
                )
            )
        )
    )

    ;; pow(base, exp) -> base^exp (integer exponentiation by squaring)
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
        (local.get $result)
    )

    ;; factorial(n) -> n!
    (func $factorial (export "factorial") (param $n i64) (result i64)
        (local $result i64)
        (local.set $result (i64.const 1))
        (block $done
            (loop $loop
                (br_if $done (i64.le_s (local.get $n) (i64.const 1)))
                (local.set $result (i64.mul (local.get $result) (local.get $n)))
                (local.set $n (i64.sub (local.get $n) (i64.const 1)))
                (br $loop)
            )
        )
        (local.get $result)
    )

    ;; is_prime(n) -> 1 if prime, 0 if not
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

    ;; fib(n) -> nth Fibonacci number (recursive)
    (func $fib (export "fib") (param $n i64) (result i64)
        (if (result i64) (i64.lt_s (local.get $n) (i64.const 2))
            (then (local.get $n))
            (else
                (i64.add
                    (call $fib (i64.sub (local.get $n) (i64.const 1)))
                    (call $fib (i64.sub (local.get $n) (i64.const 2)))
                )
            )
        )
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
        (local.get $total)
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
        (local.get $steps)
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
        (i64.xor (local.get $h) (i64.shr_u (local.get $h) (i64.const 31)))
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

    ;; fabs(x) -> |x|
    (func $fabs (export "fabs") (param $x f64) (result f64)
        (f64.abs (local.get $x))
    )

    ;; fmin(a, b) -> min(a, b)
    (func $fmin (export "fmin") (param $a f64) (param $b f64) (result f64)
        (f64.min (local.get $a) (local.get $b))
    )

    ;; fmax(a, b) -> max(a, b)
    (func $fmax (export "fmax") (param $a f64) (param $b f64) (result f64)
        (f64.max (local.get $a) (local.get $b))
    )
)

