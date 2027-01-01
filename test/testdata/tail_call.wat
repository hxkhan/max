;; Tail calls (return_call, return_call_indirect), for integration/tail_call_test.go.
;; Build: wat2wasm --enable-tail-call tail_call.wat -o tail_call.wasm
(module
  (type $ii (func (param i64 i64) (result i64)))
  (type $v  (func (result i32)))
  (import "env" "host" (func $host (param i64 i64) (result i64)))
  (import "A" "t" (table $t 3 funcref))
  (memory 1)
  (global $g (mut i64) (i64.const 0))

  ;; sum(n, acc): a self tail recursion; a frame per level would exhaust the stack.
  (func $sum (export "sum") (type $ii)
    (if (result i64) (i64.eqz (local.get 0))
      (then (local.get 1))
      (else (return_call $sum (i64.sub (local.get 0) (i64.const 1)) (i64.add (local.get 1) (local.get 0))))))

  ;; even/odd: a mutual tail recursion between functions with frames of different sizes.
  (func $even (export "even") (param i64) (result i32)
    (if (result i32) (i64.eqz (local.get 0))
      (then (i32.const 1))
      (else (return_call $odd (i64.sub (local.get 0) (i64.const 1))))))
  (func $odd (param i64) (result i32)
    (local i64 i64 i64 i64 f64)
    (local.set 1 (i64.mul (local.get 0) (i64.const 3)))
    (local.set 5 (f64.convert_i64_s (local.get 1)))
    (if (result i32) (i64.eqz (local.get 0))
      (then (i32.const 0))
      (else (return_call $even (i64.sub (local.get 0) (i64.const 1))))))

  ;; wide: ten parameters, four of them passed on the stack, rotated at every level so
  ;; that each stack argument is read from another's slot.
  (func $wide (export "wide") (param i64 i32 f64 i64 f32 i32 i64 f64 i32 i64) (result i64)
    (if (result i64) (i64.eqz (local.get 0))
      (then
        (i64.add (i64.add (i64.add (local.get 3) (local.get 6)) (local.get 9))
          (i64.add (i64.extend_i32_u (i32.add (local.get 1) (i32.add (local.get 5) (local.get 8))))
            (i64.trunc_f64_s (f64.add (f64.add (local.get 2) (local.get 7)) (f64.promote_f32 (local.get 4)))))))
      (else
        (return_call $wide
          (i64.sub (local.get 0) (i64.const 1))
          (local.get 8) (local.get 7) (local.get 9) (local.get 4) (local.get 1)
          (local.get 3) (local.get 2) (local.get 5) (i64.add (local.get 6) (i64.const 1))))))

  ;; grow: few parameters tail-calling many, and back.
  (func $narrow (export "narrow") (param i64 i64) (result i64)
    (if (result i64) (i64.eqz (local.get 0))
      (then (local.get 1))
      (else (return_call $many (local.get 0) (i64.const 1) (i64.const 2) (i64.const 3) (i64.const 4)
              (i64.const 5) (i64.const 6) (i64.const 7) (local.get 1)))))
  (func $many (param i64 i64 i64 i64 i64 i64 i64 i64 i64) (result i64)
    (return_call $narrow (i64.sub (local.get 0) (i64.const 1))
      (i64.add (local.get 8) (i64.add (local.get 7) (i64.add (local.get 6) (local.get 1))))))

  ;; saved: values kept across an ordinary call, so that callee-saved registers are in
  ;; use and must be restored before the tail call; the caller checks its own survive.
  (func $leaf (param i64) (result i64) (i64.mul (local.get 0) (i64.const 7)))
  (func $saved (export "saved") (param i64 i64) (result i64)
    (local i64 i64 i64)
    (local.set 2 (i64.add (local.get 0) (i64.const 11)))
    (local.set 3 (i64.xor (local.get 1) (i64.const 0x55)))
    (local.set 4 (call $leaf (local.get 2)))
    (local.set 4 (i64.add (local.get 4) (call $leaf (local.get 3))))
    (if (result i64) (i64.eqz (local.get 0))
      (then (i64.add (local.get 4) (i64.add (local.get 2) (local.get 3))))
      (else (return_call $saved (i64.sub (local.get 0) (i64.const 1)) (i64.add (local.get 1) (local.get 4))))))
  (func (export "outer") (param i64) (result i64)
    (local i64 i64 i64)
    (local.set 1 (i64.const 1000003))
    (local.set 2 (i64.const 77))
    (local.set 3 (call $saved (local.get 0) (i64.const 5)))
    (local.set 3 (i64.add (local.get 3) (call $saved (i64.const 2) (local.get 1))))
    (i64.add (i64.mul (local.get 1) (local.get 2)) (local.get 3)))

  ;; early: a tail call on one path and a plain return on another.
  (func (export "early") (param i64 i64) (result i64)
    (local i64)
    (if (i64.lt_s (local.get 0) (i64.const 0)) (then (return (i64.const -1))))
    (local.set 2 (call $leaf (local.get 1)))
    (if (i64.gt_s (local.get 0) (i64.const 100)) (then (return_call $sum (local.get 0) (local.get 2))))
    (i64.add (local.get 2) (local.get 0)))

  ;; Results of every kind.
  (func $f32id (param f32) (result f32) (f32.mul (local.get 0) (f32.const 2)))
  (func (export "tf32") (param f32) (result f32) (return_call $f32id (f32.add (local.get 0) (f32.const 1))))
  (func $f64id (param f64) (result f64) (f64.mul (local.get 0) (f64.const 2)))
  (func (export "tf64") (param f64) (result f64) (return_call $f64id (f64.add (local.get 0) (f64.const 1))))
  (func $store (param i32 i64) (i64.store (local.get 0) (local.get 1)) (global.set $g (local.get 1)))
  (func (export "tvoid") (param i64) (return_call $store (i32.const 16) (local.get 0)))
  (func (export "g") (result i64) (i64.add (global.get $g) (i64.load (i32.const 16))))

  ;; A host function: an ordinary call and a return.
  (func (export "thost") (param i64 i64) (result i64) (return_call $host (local.get 1) (local.get 0)))

  ;; Through the imported table: its three entries belong to another instance (see
  ;; tableOwner), whose global they read.
  (func (export "ti0") (result i32) (return_call_indirect (type $v) (i32.const 0)))
  (func (export "ti1") (param i32) (result i32) (return_call_indirect (param i32) (result i32) (local.get 0) (i32.const 1)))
  (func (export "tibad") (result i32) (return_call_indirect (type $v) (i32.const 1)))
  (func (export "tioob") (result i32) (return_call_indirect (type $v) (i32.const 9)))
)
