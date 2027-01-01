;; Reference types across instances, for integration/ref_types_test.go: this module
;; hands out references to its functions and owns the shared table.
;; Build: wat2wasm ref_types_a.wat -o ref_types_a.wasm
(module
  (type $ii (func (param i64) (result i64)))
  (table $shared (export "shared") 2 8 funcref)
  (global $g (mut i64) (i64.const 100))
  (elem declare func $add $twice)
  (func $add (type $ii) (i64.add (local.get 0) (global.get $g)))
  (func $twice (type $ii) (i64.mul (local.get 0) (i64.const 2)))
  (func (export "set_g") (param i64) (global.set $g (local.get 0)))
  (func (export "ref_add") (result funcref) (ref.func $add))
  (func (export "ref_twice") (result funcref) (ref.func $twice))
  (func (export "call_shared") (param i32 i64) (result i64)
    (call_indirect $shared (type $ii) (local.get 1) (local.get 0)))
  (func (export "shared_size") (result i32) (table.size $shared))
)
