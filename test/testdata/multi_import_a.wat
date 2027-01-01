;; Functions with several results, exported for multi_import_b to import and to reach
;; through a shared table (integration/multi_import_test.go).
;; Build: wat2wasm multi_import_a.wat -o multi_import_a.wasm
(module
  (type $pair (func (param i64 i64) (result i64 i64)))
  (table (export "tab") 2 funcref)
  (elem (i32.const 0) $swap)
  (func $swap (export "swap") (type $pair) (local.get 1) (local.get 0))
  (func (export "mixed") (param i32 f64) (result f64 i32 i64 f32)
    (f64.add (local.get 1) (f64.const 0.5))
    (i32.add (local.get 0) (i32.const 1))
    (i64.extend_i32_u (local.get 0))
    (f32.demote_f64 (local.get 1)))
  (func (export "nine") (param i32) (result i32 i32 i32 i32 i32 i32 i32 i32 i32)
    (local.get 0) (i32.add (local.get 0) (i32.const 1)) (i32.add (local.get 0) (i32.const 2))
    (i32.add (local.get 0) (i32.const 3)) (i32.add (local.get 0) (i32.const 4)) (i32.add (local.get 0) (i32.const 5))
    (i32.add (local.get 0) (i32.const 6)) (i32.add (local.get 0) (i32.const 7)) (i32.add (local.get 0) (i32.const 8)))
  (func (export "trap") (param i64 i64) (result i64 i64) unreachable)
)
