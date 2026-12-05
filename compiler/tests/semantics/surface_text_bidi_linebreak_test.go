package compiler_test

import "testing"

func TestSurfaceTextBidiAndLineBreakUseCallerOwnedWorkspaces(t *testing.T) {
	t.Parallel()
	src := `module app.main
import lib.core.text as text

func main() -> Int
uses alloc, mem:
    var storage: []u8 = core.make_u8(128)
    var buf: text.TextBuffer = text.buffer_init(storage)
    var cursor: text.TextCursor = text.caret_start(buf)
    let inserted: text.TextEditResult = text.insert_string(buf, cursor, "abc אבג")
    if !inserted.ok:
        return 1

    var bidi_scalars: []i32 = core.make_i32(66)
    var bidi_visual: []i32 = core.make_i32(64)
    var bidi_scratch: []i32 = core.make_i32(512)
    var bidi: text.BidiWorkspace = text.bidi_workspace(bidi_scalars, bidi_visual, bidi_scratch)
    let resolved: text.BidiResult = text.bidi_resolve(buf, 0, bidi)
    if resolved.error != text.error_none() || resolved.scalar_count != 7 || resolved.paragraph_level != 0 || text.bidi_visual_count(bidi, resolved.scalar_count) != 7:
        return 2
    if bidi.visual[0] != 0 || bidi.visual[6] != 0 || bidi.visual[8] != 1 || bidi.visual[12] != 1:
        return 3
    if bidi.visual[1] != 0 || bidi.visual[7] != 3 || bidi.visual[9] != 6 || bidi.visual[11] != 5 || bidi.visual[13] != 4:
        return 4
    if bidi.scalars[9] != 4 || bidi.scalars[15] != 10:
        return 5

    let cleared: text.TextEditResult = text.buffer_clear(buf)
    cursor = text.caret_start(buf)
    let line_inserted: text.TextEditResult = text.insert_string(buf, cursor, "Привіт Surface")
    if !cleared.ok || !line_inserted.ok:
        return 6
    var line_scalars: []i32 = core.make_i32(66)
    var line_classes: []i32 = core.make_i32(32)
    var line_breaks: []i32 = core.make_i32(33)
    var line: text.LineBreakWorkspace = text.line_break_workspace(line_scalars, line_classes, line_breaks)
    let broken: text.LineBreakResult = text.line_break_resolve(buf, line)
    if !broken.ok || broken.scalar_count != 14:
        return 7
    if line.scalars[15] != 13 || line.breaks[7] != text.line_break_allowed():
        return 8
    if line.breaks[0] != text.line_break_prohibited() || line.breaks[14] != text.line_break_mandatory():
        return 9
    if !text.bidi_workspace_supported() || !text.default_line_break_supported() || !text.full_bidi_supported() || !text.full_line_break_supported():
        return 10
    return 42
`

	stdout, exitCode := buildAndRunSurfaceText(t, src)
	if stdout != "" || exitCode != 42 {
		t.Fatalf("bidi/line-break runtime mismatch: stdout=%q exit=%d", stdout, exitCode)
	}
}

func TestSurfaceTextBidiAndLineBreakRejectInsufficientCapacity(t *testing.T) {
	t.Parallel()
	src := `module app.main
import lib.core.text as text

func main() -> Int
uses alloc, mem:
    var storage: []u8 = core.make_u8(32)
    var buf: text.TextBuffer = text.buffer_init(storage)
    var cursor: text.TextCursor = text.caret_start(buf)
    let inserted: text.TextEditResult = text.insert_string(buf, cursor, "abcdef")
    var tiny: []i32 = core.make_i32(2)
    var scratch: []i32 = core.make_i32(256)
    var bidi: text.BidiWorkspace = text.bidi_workspace(tiny, tiny, scratch)
    let bidi_result: text.BidiResult = text.bidi_resolve(buf, 0, bidi)
    var line: text.LineBreakWorkspace = text.line_break_workspace(tiny, tiny, tiny)
    let line_result: text.LineBreakResult = text.line_break_resolve(buf, line)
    if !inserted.ok || bidi_result.error == text.error_none() || line_result.ok:
        return 1
    if bidi_result.error != text.error_capacity() || line_result.error != text.error_capacity():
        return 2
    return 42
`

	stdout, exitCode := buildAndRunSurfaceText(t, src)
	if stdout != "" || exitCode != 42 {
		t.Fatalf("bidi/line-break capacity mismatch: stdout=%q exit=%d", stdout, exitCode)
	}
}
