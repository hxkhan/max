;; State that Instance.Reset must restore: module globals after an imported one, one
;; initialized from it, a data segment at an offset read from it, and a table filled by
;; an element segment and called through call_indirect.
;; Build: wat2wasm testdata/reset_state.wat -o testdata/reset_state.wasm
(module
  (import "env" "base" (global $base i32))
  (global $g (mut i32) (i32.const 7))
  (global $h i32 (global.get $base))
  (memory 1)
  (data (global.get $base) "HI")
  (type $t (func (result i32)))
  (table 2 funcref)
  (elem (i32.const 1) $seven)
  (func $seven (type $t) (i32.const 7))
  (func (export "g") (result i32) (global.get $g))
  (func (export "set_g") (param i32) (global.set $g (local.get 0)))
  (func (export "h") (result i32) (global.get $h))
  (func (export "byte") (param i32) (result i32) (i32.load8_u (local.get 0)))
  (func (export "poke") (param i32 i32) (i32.store8 (local.get 0) (local.get 1)))
  (func (export "indirect") (result i32) (call_indirect (type $t) (i32.const 1))))
