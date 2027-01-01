;; Multi-value, for integration/multi_value_test.go.
;; Build: wat2wasm --enable-tail-call multi_value.wat -o multi_value.wasm
(module
  (type $pair (func (param i64) (result i64 i64)))
  (import "env" "host" (func $host (param i64 i64) (result i64)))
  (import "env" "back" (func $back (param i64) (result i64)))
  (table 2 funcref)
  (elem (i32.const 0) $divmod1 $mixed)
  (memory 1)

  ;; Results of every type; the vector comes back in the frame.
  (func $mixed (export "mixed") (param i32 i64 f32 f64) (result f64 i32 v128 f32 i64)
    (f64.mul (local.get 3) (f64.const 2))
    (i32.add (local.get 0) (i32.const 1))
    (i64x2.splat (local.get 1))
    (f32.neg (local.get 2))
    (i64.sub (local.get 1) (i64.const 1)))

  ;; More results than parameters and locals: the result slots lie above them all.
  (func (export "five") (result i32 i32 i32 i32 i32)
    (i32.const 1) (i32.const 2) (i32.const 3) (i32.const 4) (i32.const 5))

  ;; The results are the parameters in another order, which the result slots hold.
  (func $rot (export "rot") (param i64 i64 i64) (result i64 i64 i64)
    (local.get 1) (local.get 2) (local.get 0))
  (func (export "rot3") (param i64 i64 i64) (result i64 i64 i64)
    (call $rot (call $rot (call $rot (local.get 0) (local.get 1) (local.get 2)))))

  ;; Ten parameters, four on the stack, and three results.
  (func $wide (param i64 i64 i64 i64 i64 i64 i64 i64 i64 i64) (result i64 i64 i64)
    (i64.add (local.get 0) (local.get 9))
    (i64.add (local.get 6) (local.get 7))
    (i64.sub (local.get 8) (local.get 5)))
  (func (export "wide") (param i64) (result i64)
    (call $wide (local.get 0) (i64.const 1) (i64.const 2) (i64.const 3) (i64.const 4)
      (i64.const 5) (i64.const 60) (i64.const 700) (i64.const 8000) (i64.const 90000))
    (i64.mul) (i64.xor))

  ;; divmod, directly, through the table, and kept across other calls.
  (func $divmod (param i64 i64) (result i64 i64)
    (i64.div_u (local.get 0) (local.get 1)) (i64.rem_u (local.get 0) (local.get 1)))
  (func $divmod1 (type $pair) (call $divmod (local.get 0) (i64.const 7)))
  (func (export "digits") (param i64) (result i64)
    (local $q i64) (local $r i64) (local $acc i64)
    (local.set $q (local.get 0))
    (loop $l
      (call_indirect (type $pair) (local.get $q) (i32.const 0))
      (local.set $r) (local.set $q)
      (local.set $acc (i64.add (i64.mul (local.get $acc) (i64.const 10)) (local.get $r)))
      (br_if $l (i64.ne (local.get $q) (i64.const 0))))
    (local.get $acc))
  (func (export "across") (param i64) (result i64)
    (call $divmod (local.get 0) (i64.const 10))
    (call $divmod (i64.const 99) (i64.const 8))
    (call $host)
    (i64.add) (i64.add))

  ;; A loop with parameters: fib by a pair carried on the stack.
  (func (export "fib") (param i32) (result i64)
    (i64.const 0) (i64.const 1)
    (loop $l (param i64 i64) (result i64 i64)
      (if (param i64 i64) (result i64 i64) (local.get 0)
        (then
          (local.set 0 (i32.sub (local.get 0) (i32.const 1)))
          (call $step)
          (br $l))))
    (drop))
  (func $step (param i64 i64) (result i64 i64)
    (local.get 1) (i64.add (local.get 0) (local.get 1)))

  ;; A block whose branch swaps the values it carries.
  (func (export "swap") (param i64 i64 i32) (result i64)
    (local.get 0) (local.get 1)
    (block $b (param i64 i64) (result i64 i64)
      (local.set 1) (local.set 0)
      (local.get 1) (local.get 0)
      (br_if $b (local.get 2))
      (local.set 0) (local.set 1)
      (local.get 1) (local.get 0))
    (i64.sub))

  ;; br_table to blocks with one result and with a function type.
  (func (export "table") (param i32) (result i64)
    (block $outer (result i64)
      (block $inner (result i64)
        (i64.const 5)
        (br_table $inner $outer $inner (local.get 0)))
      (i64.const 100) (i64.add)))

  ;; A tail call of a function with several results is a call and a return.
  (func (export "tail") (param i64) (result i64 i64)
    (return_call $divmod (local.get 0) (i64.const 3)))
  (func (export "tailsame") (param i64 i64) (result i64 i64)
    (return_call $divmod (local.get 1) (local.get 0)))

  ;; The host calls "rot" back while this call is suspended.
  (func (export "reenter") (param i64) (result i64 i64)
    (call $divmod (call $back (local.get 0)) (i64.const 1000)))
)
