;; Tail calls through a module's own table, for integration/tail_call_test.go.
;; Build: wat2wasm --enable-tail-call tail_call_table.wat -o tail_call_table.wasm
(module
  (type $step (func (param i64 i64 i32) (result i64)))
  (type $wide (func (param i64 i64 i64 i64 i64 i64 i64 i64 i32) (result i64)))
  (table 6 funcref)
  (elem (i32.const 0) $down $up $wdown $wup)

  ;; down/up: a mutual tail recursion through the table; the last argument is the index
  ;; of the other one.
  (func $down (type $step)
    (if (result i64) (i64.eqz (local.get 0))
      (then (local.get 1))
      (else (return_call_indirect (type $step)
        (i64.sub (local.get 0) (i64.const 1)) (i64.add (local.get 1) (i64.const 3))
        (i32.sub (i32.const 1) (local.get 2)) (local.get 2)))))
  (func $up (type $step)
    (local i64 i64 i64)
    (local.set 3 (i64.mul (local.get 1) (i64.const 1)))
    (if (result i64) (i64.eqz (local.get 0))
      (then (local.get 3))
      (else (return_call_indirect (type $step)
        (i64.sub (local.get 0) (i64.const 1)) (i64.sub (local.get 3) (i64.const 1))
        (i32.sub (i32.const 1) (local.get 2)) (local.get 2)))))
  (func (export "run") (param i64) (result i64)
    (return_call_indirect (type $step) (local.get 0) (i64.const 0) (i32.const 1) (i32.const 0)))

  ;; The same with arguments on the stack.
  (func $wdown (type $wide)
    (if (result i64) (i64.eqz (local.get 0))
      (then (i64.add (local.get 6) (local.get 7)))
      (else (return_call_indirect (type $wide)
        (i64.sub (local.get 0) (i64.const 1)) (local.get 1) (local.get 2) (local.get 3) (local.get 4) (local.get 5)
        (local.get 7) (i64.add (local.get 6) (i64.const 1))
        (i32.sub (i32.const 5) (local.get 8)) (local.get 8)))))
  (func $wup (type $wide)
    (return_call_indirect (type $wide)
      (local.get 0) (local.get 1) (local.get 2) (local.get 3) (local.get 4) (local.get 5)
      (i64.add (local.get 6) (local.get 1)) (local.get 7)
      (i32.sub (i32.const 5) (local.get 8)) (local.get 8)))
  (func (export "wrun") (param i64) (result i64)
    (return_call_indirect (type $wide) (local.get 0) (i64.const 10) (i64.const 0) (i64.const 0) (i64.const 0) (i64.const 0)
      (i64.const 100) (i64.const 200) (i32.const 3) (i32.const 2)))

  (func (export "null") (param i64) (result i64)
    (return_call_indirect (type $step) (local.get 0) (i64.const 0) (i32.const 0) (i32.const 5)))
  (func (export "mismatch") (param i64) (result i64)
    (return_call_indirect (type $step) (local.get 0) (i64.const 0) (i32.const 0) (i32.const 2)))
)
