package compiler_test

import "testing"

func TestSurfaceTextFontPacksUseBoundedTransactionalLazyState(t *testing.T) {
	t.Parallel()
	src := `module app.main
import lib.core.text as text

func main() -> Int
uses alloc, mem:
    var words: []i32 = core.make_i32(text.font_pack_entry_stride() * 2)
    var table: text.FontPackTable = text.font_pack_table(words)
    if text.font_pack_declare(table, text.font_pack_common(), 101, 201, 383668) != text.font_pack_result_ok():
        return 1
    if text.font_pack_declare(table, text.font_pack_arabic(), 102, 202, 214888) != text.font_pack_result_ok():
        return 2
    if text.font_pack_declare(table, text.font_pack_arabic(), 9, 9, 9) != text.font_pack_result_duplicate():
        return 3
    if text.font_pack_declare(table, text.font_pack_emoji(), 103, 203, 10) != text.font_pack_result_capacity():
        return 4

    let base_ticket: text.FontPackTicket = text.font_pack_begin_load(table, text.font_pack_common())
    if !base_ticket.valid || text.font_pack_state(table, text.font_pack_common()) != text.font_pack_state_loading():
        return 5
    if text.font_pack_commit_load(table, base_ticket, 11, 101, 201, 383668) != text.font_pack_result_ok():
        return 6
    if text.font_pack_handle(table, text.font_pack_common()) != 11 || text.font_pack_state(table, text.font_pack_common()) != text.font_pack_state_ready():
        return 7

    let first_arabic: text.FontPackTicket = text.font_pack_begin_load(table, text.font_pack_arabic())
    let second_arabic: text.FontPackTicket = text.font_pack_begin_load(table, text.font_pack_arabic())
    if text.font_pack_commit_load(table, first_arabic, 21, 102, 202, 214888) != text.font_pack_result_stale():
        return 8
    if text.font_pack_commit_load(table, second_arabic, 22, 999, 202, 214888) != text.font_pack_result_hash_mismatch():
        return 9
    if text.font_pack_handle(table, text.font_pack_arabic()) != 0 || text.font_pack_state(table, text.font_pack_arabic()) != text.font_pack_state_missing():
        return 10

    let third_arabic: text.FontPackTicket = text.font_pack_begin_load(table, text.font_pack_arabic())
    if text.font_pack_commit_load(table, third_arabic, 22, 102, 202, 214888) != text.font_pack_result_ok():
        return 11
    let reload: text.FontPackTicket = text.font_pack_begin_load(table, text.font_pack_arabic())
    if text.font_pack_fail_load(table, reload, 77) != text.font_pack_result_ok():
        return 12
    if text.font_pack_handle(table, text.font_pack_arabic()) != 22 || text.font_pack_state(table, text.font_pack_arabic()) != text.font_pack_state_ready() || text.font_pack_diagnostic(table, text.font_pack_arabic()) != 77:
        return 13

    var handles: []i32 = core.make_i32(2)
    if text.font_pack_append_ready_handle(table, text.font_pack_common(), handles, 0) != text.font_pack_result_ok() || text.font_pack_append_ready_handle(table, text.font_pack_arabic(), handles, 1) != text.font_pack_result_ok():
        return 14
    let chain: text.FontFallbackChain = text.font_fallback_chain_with_pack_state(handles, 2, text.font_pack_arabic(), text.font_pack_state(table, text.font_pack_arabic()) == text.font_pack_state_ready())
    if !text.font_fallback_chain_valid(chain) || !chain.required_pack_ready || handles[0] != 11 || handles[1] != 22:
        return 15
    return 42
`
	stdout, exitCode := buildAndRunSurfaceScene(t, src)
	if stdout != "" || exitCode != 42 {
		t.Fatalf("font pack transactional state mismatch: stdout=%q exit=%d", stdout, exitCode)
	}
}
