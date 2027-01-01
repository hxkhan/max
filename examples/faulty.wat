(module $Faulty
    ;; Memory & Table Definitions

    ;; 1 page = 64 KiB (65,536 bytes)
    (memory $mem 1)
    (export "memory" (memory $mem))

    ;; Table with 2 function elements
    (table $tab 2 funcref)
    (elem (i32.const 0) $tab_target_add $tab_target_void)

    ;; Function signatures used for indirect calls
    (type $sig_i32_binop (func (param i32 i32) (result i32)))
    (type $sig_void (func))

    ;; Table element 0: (i32, i32) -> i32
    (func $tab_target_add (param $a i32) (param $b i32) (result i32)
        (i32.add (local.get $a) (local.get $b))
    )

    ;; Table element 1: () -> ()
    (func $tab_target_void
        (nop)
    )

    ;; Unreachable Traps

    ;; crash_unreachable: unconditionally triggers an unreachable trap
    (func $crash_unreachable (export "crash_unreachable")
        (unreachable)
    )

    ;; crash_unreachable_branch: triggers unreachable only when should_trap != 0
    (func $crash_unreachable_branch (export "crash_unreachable_branch") (param $should_trap i32) (result i32)
        (if (local.get $should_trap)
            (then
                (unreachable)
            )
        )
        (i32.const 42)
    )

    ;; Integer Arithmetic Traps (Hardware CPU Traps)

    ;; crash_div_by_zero_s: signed division a / b (crashes when b == 0)
    (func $crash_div_by_zero_s (export "crash_div_by_zero_s") (param $a i64) (param $b i64) (result i64)
        (i64.div_s (local.get $a) (local.get $b))
    )

    ;; crash_div_by_zero_u: unsigned division a / b (crashes when b == 0)
    (func $crash_div_by_zero_u (export "crash_div_by_zero_u") (param $a i64) (param $b i64) (result i64)
        (i64.div_u (local.get $a) (local.get $b))
    )

    ;; crash_rem_by_zero_s: signed remainder a % b (crashes when b == 0)
    (func $crash_rem_by_zero_s (export "crash_rem_by_zero_s") (param $a i64) (param $b i64) (result i64)
        (i64.rem_s (local.get $a) (local.get $b))
    )

    ;; crash_rem_by_zero_u: unsigned remainder a % b (crashes when b == 0)
    (func $crash_rem_by_zero_u (export "crash_rem_by_zero_u") (param $a i64) (param $b i64) (result i64)
        (i64.rem_u (local.get $a) (local.get $b))
    )

    ;; crash_div_overflow: signed division overflow INT64_MIN / -1
    (func $crash_div_overflow (export "crash_div_overflow") (result i64)
        ;; -9223372036854775808 / -1
        (i64.div_s (i64.const -9223372036854775808) (i64.const -1))
    )

    ;; Linear Memory Out-of-Bounds Traps

    ;; crash_oob_load32: loads i32 from given byte offset in linear memory
    (func $crash_oob_load32 (export "crash_oob_load32") (param $addr i32) (result i32)
        (i32.load (local.get $addr))
    )

    ;; crash_oob_load64: loads i64 from given byte offset in linear memory
    (func $crash_oob_load64 (export "crash_oob_load64") (param $addr i32) (result i64)
        (i64.load (local.get $addr))
    )

    ;; crash_oob_store32: writes i32 to given byte offset in linear memory
    (func $crash_oob_store32 (export "crash_oob_store32") (param $addr i32) (param $val i32)
        (i32.store (local.get $addr) (local.get $val))
    )

    ;; Table & Indirect Call Traps

    ;; crash_table_oob: calls call_indirect with an out-of-bounds table index
    (func $crash_table_oob (export "crash_table_oob") (param $elem_idx i32) (result i32)
        (call_indirect (type $sig_i32_binop) (i32.const 10) (i32.const 20) (local.get $elem_idx))
    )

    ;; crash_sig_mismatch: calls element 1 ($tab_target_void) with signature (i32, i32) -> i32
    (func $crash_sig_mismatch (export "crash_sig_mismatch") (result i32)
        ;; Element 1 is () -> (), but we call it expecting (i32, i32) -> i32
        (call_indirect (type $sig_i32_binop) (i32.const 10) (i32.const 20) (i32.const 1))
    )

    ;; Multi-Level Call Stack Traps (Arithmetic Div-by-Zero)

    (func $faulty_level_4 (param $val i64) (result i64)
        ;; Division by zero at depth 4
        (i64.div_s (local.get $val) (i64.const 0))
    )

    (func $faulty_level_3 (param $val i64) (result i64)
        (call $faulty_level_4 (local.get $val))
    )

    (func $faulty_level_2 (param $val i64) (result i64)
        (call $faulty_level_3 (local.get $val))
    )

    (func $faulty_level_1 (param $val i64) (result i64)
        (call $faulty_level_2 (local.get $val))
    )

    ;; crash_deep_callstack: entry point creating 5 stack frames before crashing
    (func $crash_deep_callstack (export "crash_deep_callstack") (param $val i64) (result i64)
        (call $faulty_level_1 (local.get $val))
    )

    ;; Multi-Level Pipeline Call Stack Traps (Unreachable Trap)

    (func $pipeline_sink
        (unreachable)
    )

    (func $pipeline_commit
        (call $pipeline_sink)
    )

    (func $pipeline_process
        (call $pipeline_commit)
    )

    (func $pipeline_validate
        (call $pipeline_process)
    )

    ;; crash_pipeline_unreachable: walks through named pipeline stages before trapping
    (func $crash_pipeline_unreachable (export "crash_pipeline_unreachable")
        (call $pipeline_validate)
    )

    ;; Infinite Recursion

    ;; crash_infinite_recursion: continuously calls itself without base case
    (func $crash_infinite_recursion (export "crash_infinite_recursion") (param $depth i64) (result i64)
        (call $crash_infinite_recursion (i64.add (local.get $depth) (i64.const 1)))
    )
)
