package lower

import (
	"testing"
	"tetra_language/compiler/ir/model"
	"tetra_language/compiler/sema/semantics"
)

func TestLowerSurfaceHostBuiltinsCallRuntimeABI(t *testing.T) {
	checked := checkCallableProgram(t, (("\nfunc main() -> Int\nuses surface, al" +
		"loc, mem:\n    let handl") +
		"e: Int = core.surface_open(\"demo\", 10, 10)\n    let event: I" +
		"nt = core.surface_poll_event_kind(handle)\n    let event_x: In" +
		"t = core.surface_poll_event_x(handle)\n    let event_y: Int = " +
		"core.surface_poll_event_y(handle)\n    let event_button: Int =" +
		" core.surface_poll_event_button(handle)\n    let event_slots: " +
		"[]i32 = core.make_i32(5)\n    let event_copied: Int = core.sur" +
		"face_poll_event_into(handle, event_slots)\n    let event_text_" +
		"len: Int = core.surface_poll_event_text_len(handle)\n    let t" +
		"ext: []u8 = core.make_u8(4)\n    let event_text_copied: Int = " +
		"core.surface_poll_event_text_into(handle, text)\n    let clipb" +
		"oard_write: Int = core.surface_clipboard_write_text(handle, te" +
		"xt)\n    let clipboard_read: Int = core.surface_clipboard_read" +
		"_text_into(handle, text)\n    let composition_slots: []i32 = c" +
		"ore.make_i32(4)\n    let composition_copied: Int = core.surfac" +
		"e_poll_composition_into(handle, composition_slots)\n    let _:" +
		" Int = core.surface_begin_frame(handle)\n    let pixels: []u8 " +
		"= core.make_u8(4)\n    let presented: Int = core.surface_prese" +
		"nt_rgba(handle, pixels, 1, 1, 4)\n    let redraw: Int = core.s" +
		"urface_request_redraw(handle)\n    let closed: Int = core.surf" +
		"ace_close(handle)\n    return handle + event + event_x + event" +
		"_y + event_button + event_copied + event_text_len + event_text" +
		"_copied + clipboard_write + clipboard_read + composition_copie" +
		"d + presented + redraw + closed + core.surface_now_ms()\n"))

	prog, err := lowerTestProgram(checked)
	if err != nil {
		t.Fatalf("Lower: %v", err)
	}
	mainFn := findIRFuncByName(t, prog.Funcs, "main")

	for _, tc := range []struct {
		name string
		args int
		rets int
	}{
		{name: "__tetra_surface_open", args: 4, rets: 1},
		{name: "__tetra_surface_poll_event_kind", args: 1, rets: 1},
		{name: "__tetra_surface_poll_event_x", args: 1, rets: 1},
		{name: "__tetra_surface_poll_event_y", args: 1, rets: 1},
		{name: "__tetra_surface_poll_event_button", args: 1, rets: 1},
		{name: "__tetra_surface_poll_event_into", args: 3, rets: 1},
		{name: "__tetra_surface_poll_event_text_len", args: 1, rets: 1},
		{name: "__tetra_surface_poll_event_text_into", args: 3, rets: 1},
		{name: "__tetra_surface_clipboard_write_text", args: 3, rets: 1},
		{name: "__tetra_surface_clipboard_read_text_into", args: 3, rets: 1},
		{name: "__tetra_surface_poll_composition_into", args: 3, rets: 1},
		{name: "__tetra_surface_begin_frame", args: 1, rets: 1},
		{name: "__tetra_surface_present_rgba", args: 6, rets: 1},
		{name: "__tetra_surface_request_redraw", args: 1, rets: 1},
		{name: "__tetra_surface_close", args: 1, rets: 1},
		{name: "__tetra_surface_now_ms", args: 0, rets: 1},
	} {
		if countSurfaceRuntimeCall(mainFn.Instrs, tc.name, tc.args, tc.rets) != 1 {
			t.Fatalf(
				"main missing one %s(%d)->%d call: %#v",
				tc.name,
				tc.args,
				tc.rets,
				mainFn.Instrs,
			)
		}
	}
}

func TestLowerSurfaceHostV2BuiltinsCallVersionedRuntimeABI(t *testing.T) {
	checked := checkCallableProgram(t, `
func main() -> Int
uses surface, alloc, mem:
    var spec: []i32 = core.make_i32(8)
    var handle_out: []i32 = core.make_i32(1)
    let created: Int = core.surface_host_v2_window_create(spec, handle_out)
    let handle: Int = 1
    var events: []i32 = core.make_i32(64)
    var event_required: []i32 = core.make_i32(1)
    let waited: Int = core.surface_host_v2_wait_events(events, event_required, 1000)
    var frame_out: []i32 = core.make_i32(4)
    let acquired: Int = core.surface_host_v2_acquire_frame(handle, 4096, frame_out)
    let cancelled: Int = core.surface_host_v2_cancel_frame(handle, 1)
    var metadata: []i32 = core.make_i32(16)
    var bytes: []u8 = core.make_u8(4)
    var resource_out: []i32 = core.make_i32(1)
    let uploaded: Int = core.surface_host_v2_resource_upload(handle, metadata, bytes, resource_out)
    let released: Int = core.surface_host_v2_resource_release(handle, 2)
    let presented: Int = core.surface_host_v2_present_damage(handle, bytes)
    let cursor: Int = core.surface_host_v2_set_cursor(handle, 3)
    var required: []i32 = core.make_i32(1)
    let clipboard: Int = core.surface_host_v2_clipboard(handle, 1, bytes, required)
    var key: []u8 = core.make_u8(8)
    let settings: Int = core.surface_host_v2_settings(handle, 1, key, bytes, required)
    let ime: Int = core.surface_host_v2_ime(handle, 1, metadata, bytes)
    let accessibility: Int = core.surface_host_v2_accessibility(handle, 7, bytes)
    let metrics: Int = core.surface_host_v2_metrics(handle, 0, metadata)
    let destroyed: Int = core.surface_host_v2_window_destroy(handle)
    return core.surface_host_v2_abi_version() + created + waited + acquired + cancelled + uploaded + released + presented + cursor + clipboard + settings + ime + accessibility + metrics + destroyed
`)

	prog, err := lowerTestProgram(checked)
	if err != nil {
		t.Fatalf("Lower: %v", err)
	}
	mainFn := findIRFuncByName(t, prog.Funcs, "main")
	want := []struct {
		name string
		args int
	}{
		{"__tetra_surface_host_v2_abi_version", 0},
		{"__tetra_surface_host_v2_window_create", 3},
		{"__tetra_surface_host_v2_window_destroy", 1},
		{"__tetra_surface_host_v2_wait_events", 4},
		{"__tetra_surface_host_v2_acquire_frame", 4},
		{"__tetra_surface_host_v2_cancel_frame", 2},
		{"__tetra_surface_host_v2_resource_upload", 6},
		{"__tetra_surface_host_v2_resource_release", 2},
		{"__tetra_surface_host_v2_present_damage", 3},
		{"__tetra_surface_host_v2_set_cursor", 2},
		{"__tetra_surface_host_v2_clipboard", 5},
		{"__tetra_surface_host_v2_settings", 7},
		{"__tetra_surface_host_v2_ime", 6},
		{"__tetra_surface_host_v2_accessibility", 4},
		{"__tetra_surface_host_v2_metrics", 4},
	}
	for _, tc := range want {
		if countSurfaceRuntimeCall(mainFn.Instrs, tc.name, tc.args, 1) != 1 {
			t.Fatalf("main missing one %s(%d)->1 call", tc.name, tc.args)
		}
	}
}

func TestLowerSurfacePersistentKernelBuiltinsCallClosedProviderABI(t *testing.T) {
	checked := checkCallableProgram(t, `
func main() -> Int
uses mem, surface:
    let zero_pointer: ptr = 0
    let opened: Int = core.exec_v1_domain_open(1, zero_pointer, 80, zero_pointer)
    let prepared: Int = core.exec_v1_prepare_batch(zero_pointer, zero_pointer, 96, zero_pointer)
    let submitted: Int = core.exec_v1_submit(zero_pointer)
    let joined: Int = core.exec_v1_join(zero_pointer, zero_pointer, zero_pointer)
    let canceled: Int = core.exec_v1_cancel(zero_pointer, 1)
    let closed: Int = core.exec_v1_domain_close(zero_pointer)
    return opened + prepared + submitted + joined + canceled + closed
`)

	prog, err := lowerTestProgram(checked)
	if err != nil {
		t.Fatalf("Lower: %v", err)
	}
	mainFn := findIRFuncByName(t, prog.Funcs, "main")
	for _, call := range []struct {
		name string
		args int
	}{
		{"__tetra_exec_v1_domain_open", 4},
		{"__tetra_exec_v1_prepare_batch", 4},
		{"__tetra_exec_v1_submit", 1},
		{"__tetra_exec_v1_join", 3},
		{"__tetra_exec_v1_cancel", 2},
		{"__tetra_exec_v1_domain_close", 1},
	} {
		if countSurfaceRuntimeCall(mainFn.Instrs, call.name, call.args, 1) != 1 {
			t.Fatalf("main missing one %s(%d)->1 call", call.name, call.args)
		}
	}
}

func TestLowerSlicePointerRawAccessCarriesExactSliceBounds(t *testing.T) {
	checked := checkCallableProgram(t, `
func store_word(bytes: inout []u8, offset: Int, memory: cap.mem) -> Int
uses mem:
    unsafe:
        return core.store_i32(core.ptr_add(bytes.ptr, offset, memory), 42, memory)
    return 0

func main() -> Int
uses alloc, capability, mem:
    var bytes: []u8 = core.make_u8(8)
    unsafe:
        let memory: cap.mem = core.cap_mem()
        return store_word(bytes, 4, memory)
    return 0
`)

	prog, err := lowerTestProgramWithOptions(checked, Options{Target: "linux-x64"})
	if err != nil {
		t.Fatalf("Lower: %v", err)
	}
	storeFn := findIRFuncByName(t, prog.Funcs, "store_word")
	var boundedAccess *ir.IRInstr
	for index := range storeFn.Instrs {
		instr := &storeFn.Instrs[index]
		if instr.Kind == ir.IRMemWriteI32Offset {
			boundedAccess = instr
			break
		}
	}
	if boundedAccess == nil {
		t.Fatalf("store_word missing offset raw write: %#v", storeFn.Instrs)
	}
	if !boundedAccess.HasMemoryRawBounds {
		t.Fatalf("slice-pointer raw write lacks exact slice bounds: %#v", *boundedAccess)
	}
	var producerFound bool
	for _, instr := range storeFn.Instrs {
		if instr.Kind == ir.IRMemWriteI32Offset {
			break
		}
		if instr.Kind == ir.IRMemorySliceU8BorrowV1 &&
			instr.HasMemoryRawBounds &&
			instr.MemoryRawBaseLocal == boundedAccess.MemoryRawBaseLocal &&
			instr.MemoryRawUsableLocal == boundedAccess.MemoryRawUsableLocal {
			producerFound = true
			break
		}
	}
	if !producerFound {
		t.Fatalf(
			"slice-pointer raw write lacks a preceding exact-bounds producer: %#v",
			storeFn.Instrs,
		)
	}
}

func TestLowerMemoryDomainFollowsDeclaredEffects(t *testing.T) {
	if !functionRequiresMemoryDomain(semantics.FuncSig{Effects: []string{"mem"}}) {
		t.Fatal("a memory effect must get the checked memory domain")
	}
	if functionRequiresMemoryDomain(semantics.FuncSig{Effects: []string{"link"}}) {
		t.Fatal("an ordinary foreign call does not get a hidden memory domain")
	}
}

func countSurfaceRuntimeCall(instrs []ir.IRInstr, name string, args int, rets int) int {
	count := 0
	for _, instr := range instrs {
		if instr.Kind == ir.IRCall && instr.Name == name && instr.ArgSlots == args &&
			instr.RetSlots == rets {
			count++
		}
	}
	return count
}
