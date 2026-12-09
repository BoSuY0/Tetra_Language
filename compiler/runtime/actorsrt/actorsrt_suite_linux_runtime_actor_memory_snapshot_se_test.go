package actorsrt

import (
	"bytes"
	"encoding/binary"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"tetra_language/compiler/codegen/backend/x64"
)

func TestLinuxRuntimeActorMemorySnapshotSeparatesLiveCountFromRecordCount(t *testing.T) {
	obj, err := BuildLinuxX64([]string{"main", "worker"})
	if err != nil {
		t.Fatalf("build linux runtime: %v", err)
	}
	body, ok := symbolBody(obj, "__tetra_actor_memory_snapshot")
	if !ok {
		t.Fatalf("linux runtime missing __tetra_actor_memory_snapshot")
	}
	for label, seq := range map[string][]byte{
		"live count initialization": {0x41, 0xB9, 0x00, 0x00, 0x00, 0x00}, // mov r9d, 0
		"done actors excluded from live count": append(
			cmpEaxImm32Encoding(statusDone),
			[]byte{0x0F, 0x84}...,
		),
		"reclaimable actors excluded from live count": append(
			cmpEaxImm32Encoding(statusReclaimable),
			[]byte{0x0F, 0x84}...,
		),
		"free actors excluded from live count": append(
			cmpEaxImm32Encoding(statusFree),
			[]byte{0x0F, 0x84}...,
		),
		"live count increment":       {0x49, 0x81, 0xC1, 0x01, 0x00, 0x00, 0x00}, // add r9, 1
		"live count returned in rdx": {0x4C, 0x89, 0xCA},                         // mov rdx, r9
	} {
		if !bytes.Contains(body, seq) {
			t.Fatalf("actor memory snapshot missing %s sequence % x", label, seq)
		}
	}
}

func TestLinuxRuntimeActorStatusMapsInternalStatesToV1Enum(t *testing.T) {
	obj, err := BuildLinuxX64([]string{"main", "worker"})
	if err != nil {
		t.Fatalf("build linux runtime: %v", err)
	}
	body, ok := symbolBody(obj, "__tetra_actor_status")
	if !ok {
		t.Fatalf("linux runtime missing __tetra_actor_status")
	}
	const (
		internalStatusStarting  = 7
		internalStatusStopping  = 8
		internalStatusRunning   = 6
		actorStatusStarting     = 0
		actorStatusReady        = 1
		actorStatusRunning      = 2
		actorStatusBlocked      = 3
		actorStatusSleeping     = 4
		actorStatusWaiting      = 5
		actorStatusStopping     = 6
		actorStatusExitedNormal = 7
		actorStatusExitedError  = 8
		actorStatusCanceled     = 9
		actorStatusDead         = 11
	)
	for label, fragments := range map[string][][]byte{
		"starting maps to starting": {
			cmpEaxImm32Encoding(internalStatusStarting),
			movEaxImm32Encoding(actorStatusStarting),
		},
		"free maps to dead": {
			cmpEaxImm32Encoding(statusFree),
			movEaxImm32Encoding(actorStatusDead),
		},
		"ready maps to ready": {
			cmpEaxImm32Encoding(statusReady),
			movEaxImm32Encoding(actorStatusReady),
		},
		"running maps to running": {
			cmpEaxImm32Encoding(internalStatusRunning),
			movEaxImm32Encoding(actorStatusRunning),
		},
		"blocked maps to blocked": {
			cmpEaxImm32Encoding(statusBlocked),
			movEaxImm32Encoding(actorStatusBlocked),
		},
		"done maps by exit code": {
			cmpEaxImm32Encoding(statusDone),
			movEaxFromRdiDispEncoding(actorExitCodeOff),
			testEaxEaxEncoding(),
			movEaxImm32Encoding(actorStatusExitedNormal),
			movEaxImm32Encoding(actorStatusExitedError),
		},
		"reclaimable maps by exit code": {
			cmpEaxImm32Encoding(statusReclaimable),
			movEaxFromRdiDispEncoding(actorExitCodeOff),
			testEaxEaxEncoding(),
			movEaxImm32Encoding(actorStatusExitedNormal),
			movEaxImm32Encoding(actorStatusExitedError),
		},
		"sleeping maps to sleeping": {
			cmpEaxImm32Encoding(statusSleeping),
			movEaxImm32Encoding(actorStatusSleeping),
		},
		"waiting maps to waiting": {
			cmpEaxImm32Encoding(statusWaiting),
			movEaxImm32Encoding(actorStatusWaiting),
		},
		"stopping maps to stopping": {
			cmpEaxImm32Encoding(internalStatusStopping),
			movEaxImm32Encoding(actorStatusStopping),
		},
		"task-group canceled maps to canceled": {
			movEaxFromRdiDispEncoding(actorTaskGroupOff),
			cmpEaxImm32Encoding(taskGroupCanceled),
			movEaxImm32Encoding(actorStatusCanceled),
		},
	} {
		if !containsFragmentsInOrder(body, fragments...) {
			t.Fatalf("__tetra_actor_status missing %s mapping", label)
		}
	}
}

func TestLinuxRuntimeActorStatusRawDistinguishesInvalidAndStale(t *testing.T) {
	obj, err := BuildLinuxX64([]string{"main", "worker"})
	if err != nil {
		t.Fatalf("build linux runtime: %v", err)
	}
	body, ok := symbolBody(obj, "__tetra_actor_status_raw")
	if !ok {
		t.Fatalf("linux runtime missing __tetra_actor_status_raw")
	}
	const actorStatusDead = 11
	for label, fragments := range map[string][][]byte{
		"ok result": {
			movEdxImm32Encoding(0),
		},
		"invalid result": {
			movEaxImm32Encoding(actorStatusDead),
			movEdxImm32Encoding(0xFFFFFFFD),
		},
		"stale result": {
			movEaxImm32Encoding(actorStatusDead),
			movEdxImm32Encoding(0xFFFFFFFB),
		},
	} {
		if !containsFragmentsInOrder(body, fragments...) {
			t.Fatalf("__tetra_actor_status_raw missing %s fragments", label)
		}
	}
}

func TestLinuxRuntimeActorStopMarksStoppingAndSchedulerFinalizes(t *testing.T) {
	const internalStatusStopping = 8
	obj, err := BuildLinuxX64([]string{"main", "worker"})
	if err != nil {
		t.Fatalf("build linux runtime: %v", err)
	}
	stop, ok := symbolBody(obj, "__tetra_actor_stop")
	if !ok {
		t.Fatalf("linux runtime missing __tetra_actor_stop")
	}
	if !bytes.Contains(stop, movMem32RdiDispImm32Encoding(actorStatusOff, internalStatusStopping)) {
		t.Fatalf("__tetra_actor_stop must mark target as stopping before scheduler finalization")
	}
	entry, ok := symbolBody(obj, "__tetra_entry")
	if !ok {
		t.Fatalf("linux runtime missing __tetra_entry")
	}
	if !containsFragmentsInOrder(
		entry,
		movEaxFromRdiDispEncoding(actorStatusOff),
		cmpEaxImm32Encoding(internalStatusStopping),
		movMem32RdiDispImm32Encoding(actorStatusOff, statusDone),
	) {
		t.Fatalf("__tetra_entry must finalize stopping actors to done during scheduler scan")
	}
}

func TestLinuxRuntimeSpawnedActorsStartInStartingState(t *testing.T) {
	const internalStatusStarting = 7
	obj, err := BuildLinuxX64([]string{"main", "worker"})
	if err != nil {
		t.Fatalf("build linux runtime: %v", err)
	}
	spawn, ok := symbolBody(obj, "__tetra_actor_spawn")
	if !ok {
		t.Fatalf("linux runtime missing __tetra_actor_spawn")
	}
	if !bytes.Contains(spawn, movMem32RdiDispImm32Encoding(actorStatusOff, internalStatusStarting)) {
		t.Fatalf("__tetra_actor_spawn missing starting status initialization")
	}
	entry, ok := symbolBody(obj, "__tetra_entry")
	if !ok {
		t.Fatalf("linux runtime missing __tetra_entry")
	}
	if !containsFragmentsInOrder(
		entry,
		movEaxFromRdiDispEncoding(actorStatusOff),
		cmpEaxImm32Encoding(statusReady),
		cmpEaxImm32Encoding(internalStatusStarting),
	) {
		t.Fatalf("__tetra_entry must treat starting actors as runnable before dispatch")
	}
}

func TestLinuxRuntimeMarksRunningActorsAndRestoresReadyOnYield(t *testing.T) {
	const internalStatusRunning = 6
	obj, err := BuildLinuxX64([]string{"main", "worker"})
	if err != nil {
		t.Fatalf("build linux runtime: %v", err)
	}
	entry, ok := symbolBody(obj, "__tetra_entry")
	if !ok {
		t.Fatalf("linux runtime missing __tetra_entry")
	}
	if !bytes.Contains(entry, movMem32RdiDispImm32Encoding(actorStatusOff, internalStatusRunning)) {
		t.Fatalf("__tetra_entry missing running status store before actor dispatch")
	}
	yield, ok := symbolBody(obj, "__tetra_actor_yield")
	if !ok {
		t.Fatalf("linux runtime missing __tetra_actor_yield")
	}
	if !containsFragmentsInOrder(
		yield,
		movEaxFromRdiDispEncoding(actorStatusOff),
		cmpEaxImm32Encoding(internalStatusRunning),
		movMem32RdiDispImm32Encoding(actorStatusOff, statusReady),
	) {
		t.Fatalf("__tetra_actor_yield must restore only running actors to ready")
	}
}

func TestLinuxSurfaceHostIPCRuntimeDoesNotUseMemfdSurfaceOpen(t *testing.T) {
	obj, err := BuildLinuxX64WithSurfaceHostIPC([]string{"main"}, SurfaceHostIPCOptions{
		SocketPath: "/tmp/tetra-surface-host.sock",
	})
	if err != nil {
		t.Fatalf("BuildLinuxX64WithSurfaceHostIPC: %v", err)
	}
	body, ok := symbolBody(obj, "__tetra_surface_open")
	if !ok {
		t.Fatalf("surface host IPC runtime missing __tetra_surface_open")
	}
	if bytes.Contains(body, movEaxImm32Encoding(linuxSysMemfdCreate)) {
		t.Fatalf("__tetra_surface_open still uses memfd_create in host-required runtime")
	}
	if !bytes.Contains(body, movEaxImm32Encoding(linuxSysSocket)) {
		t.Fatalf("__tetra_surface_open does not attempt AF_UNIX socket creation")
	}
	if !bytes.Contains(body, movEaxImm32Encoding(linuxSysConnect)) {
		t.Fatalf("__tetra_surface_open does not connect to the Surface host socket")
	}
	if !bytes.Contains(body, []byte("/tmp/tetra-surface-host.sock")) {
		t.Fatalf("__tetra_surface_open does not embed the Surface host socket path")
	}
}

func TestLinuxSurfaceHostIPCRuntimeUsesHostProtocolForPresentAndPoll(t *testing.T) {
	obj, err := BuildLinuxX64WithSurfaceHostIPC([]string{"main"}, SurfaceHostIPCOptions{
		SocketPath: "/tmp/tetra-surface-host.sock",
	})
	if err != nil {
		t.Fatalf("BuildLinuxX64WithSurfaceHostIPC: %v", err)
	}
	for _, name := range []string{"__tetra_surface_present_rgba", "__tetra_surface_poll_event_into"} {
		body, ok := symbolBody(obj, name)
		if !ok {
			t.Fatalf("surface host IPC runtime missing %s", name)
		}
		if bytes.Contains(body, movEaxImm32Encoding(linuxSysLseek)) {
			t.Fatalf("%s still uses lseek/memfd cursor behavior in host-required runtime", name)
		}
		if !bytes.Contains(body, linuxSyscallEncoding(linuxSysSendto)) {
			t.Fatalf("%s does not send a Surface host IPC record", name)
		}
		if !bytes.Contains(body, linuxSyscallEncoding(linuxSysRecvfrom)) {
			t.Fatalf("%s does not receive a Surface host IPC record", name)
		}
		if !bytes.Contains(body, uint32LE(surfaceHostMagic)) {
			t.Fatalf("%s does not embed the Surface host protocol magic", name)
		}
	}
}

func TestLinuxSurfaceHostIPCRuntimeUsesHostProtocolForScalarEventAccessors(t *testing.T) {
	obj, err := BuildLinuxX64WithSurfaceHostIPC([]string{"main"}, SurfaceHostIPCOptions{
		SocketPath: "/tmp/tetra-surface-host.sock",
	})
	if err != nil {
		t.Fatalf("BuildLinuxX64WithSurfaceHostIPC: %v", err)
	}
	for _, name := range []string{
		"__tetra_surface_poll_event_kind",
		"__tetra_surface_poll_event_x",
		"__tetra_surface_poll_event_y",
		"__tetra_surface_poll_event_button",
	} {
		body, ok := symbolBody(obj, name)
		if !ok {
			t.Fatalf("surface host IPC runtime missing %s", name)
		}
		if !bytes.Contains(body, linuxSyscallEncoding(linuxSysSendto)) {
			t.Fatalf("%s does not send a Surface host IPC record", name)
		}
		if !bytes.Contains(body, linuxSyscallEncoding(linuxSysRecvfrom)) {
			t.Fatalf("%s does not receive a Surface host IPC record", name)
		}
		if !bytes.Contains(body, uint32LE(surfaceHostMagic)) {
			t.Fatalf("%s does not embed the Surface host protocol magic", name)
		}
	}
}

func TestLinuxSurfaceHostIPCRuntimeUsesHostProtocolForTextClipboardAndComposition(t *testing.T) {
	obj, err := BuildLinuxX64WithSurfaceHostIPC([]string{"main"}, SurfaceHostIPCOptions{
		SocketPath: "/tmp/tetra-surface-host.sock",
	})
	if err != nil {
		t.Fatalf("BuildLinuxX64WithSurfaceHostIPC: %v", err)
	}
	for _, name := range []string{
		"__tetra_surface_poll_event_text_len",
		"__tetra_surface_poll_event_text_into",
		"__tetra_surface_clipboard_write_text",
		"__tetra_surface_clipboard_read_text_into",
		"__tetra_surface_poll_composition_into",
	} {
		body, ok := symbolBody(obj, name)
		if !ok {
			t.Fatalf("surface host IPC runtime missing %s", name)
		}
		if !bytes.Contains(body, linuxSyscallEncoding(linuxSysSendto)) {
			t.Fatalf("%s does not send a Surface host IPC record", name)
		}
		if !bytes.Contains(body, linuxSyscallEncoding(linuxSysRecvfrom)) {
			t.Fatalf("%s does not receive a Surface host IPC record", name)
		}
		if !bytes.Contains(body, uint32LE(surfaceHostMagic)) {
			t.Fatalf("%s does not embed the Surface host protocol magic", name)
		}
	}
}

func TestLinuxSurfaceHostIPCBeginFrameStaysLocal(t *testing.T) {
	obj, err := BuildLinuxX64WithSurfaceHostIPC([]string{"main"}, SurfaceHostIPCOptions{
		SocketPath: "/tmp/tetra-surface-host.sock",
	})
	if err != nil {
		t.Fatalf("BuildLinuxX64WithSurfaceHostIPC: %v", err)
	}
	body, ok := symbolBody(obj, "__tetra_surface_begin_frame")
	if !ok {
		t.Fatalf("surface host IPC runtime missing __tetra_surface_begin_frame")
	}
	if bytes.Contains(body, uint32LE(surfaceHostMagic)) {
		t.Fatalf(
			"__tetra_surface_begin_frame should stay local; " +
				"host evidence is produced by open/poll/present/close",
		)
	}
	if !bytes.Contains(body, []byte{0x31, 0xC0, 0xC3}) {
		t.Fatalf("__tetra_surface_begin_frame should return local no-op success")
	}
}

func TestLinuxSurfaceHostIPCPresentReturnsOneOnSuccess(t *testing.T) {
	obj, err := BuildLinuxX64WithSurfaceHostIPC([]string{"main"}, SurfaceHostIPCOptions{
		SocketPath: "/tmp/tetra-surface-host.sock",
	})
	if err != nil {
		t.Fatalf("BuildLinuxX64WithSurfaceHostIPC: %v", err)
	}
	body, ok := symbolBody(obj, "__tetra_surface_present_rgba")
	if !ok {
		t.Fatalf("surface host IPC runtime missing __tetra_surface_present_rgba")
	}
	successEpilogue := append(movEaxImm32Encoding(1), 0xC9, 0xC3)
	failureEpilogue := []byte{0x31, 0xC0, 0xC9, 0xC3}
	successAt := bytes.Index(body, successEpilogue)
	failureAt := bytes.LastIndex(body, failureEpilogue)
	if successAt < 0 {
		t.Fatalf("__tetra_surface_present_rgba missing success return 1 epilogue")
	}
	if failureAt < 0 {
		t.Fatalf("__tetra_surface_present_rgba missing failure return 0 epilogue")
	}
	if successAt > failureAt {
		t.Fatalf(
			"__tetra_surface_present_rgba returns 0 on success and 1 on failure; "+
				"success epilogue at %d, failure epilogue at %d",
			successAt,
			failureAt,
		)
	}
}

func TestLinuxSurfaceHostIPCPresentSendsWholeRecordsInChunks(t *testing.T) {
	obj, err := BuildLinuxX64WithSurfaceHostIPC([]string{"main"}, SurfaceHostIPCOptions{
		SocketPath: "/tmp/tetra-surface-host.sock",
	})
	if err != nil {
		t.Fatalf("BuildLinuxX64WithSurfaceHostIPC: %v", err)
	}
	body, ok := symbolBody(obj, "__tetra_surface_present_rgba")
	if !ok {
		t.Fatalf("surface host IPC runtime missing __tetra_surface_present_rgba")
	}
	if !bytes.Contains(body, linuxSyscallEncoding(linuxSysSendto)) ||
		!bytes.Contains(body, []byte{0x48, 0x39, 0xd0}) {
		t.Fatal("Surface present must compare each record's send result with the record length")
	}
	if !bytes.Contains(body, []byte{0x48, 0x01, 0xC6}) ||
		!bytes.Contains(body, []byte{0x48, 0x29, 0xC2}) {
		t.Fatal("Surface present must advance after each complete record")
	}
}

func TestLinuxRuntimeAccountsMailboxBytesOnSendAndReceive(t *testing.T) {
	obj, err := BuildLinuxX64([]string{"main", "worker"})
	if err != nil {
		t.Fatalf("build linux runtime: %v", err)
	}

	for _, name := range []string{
		"__tetra_actor_send",
		"__tetra_actor_send_msg",
		"__tetra_actor_send_begin",
		"__tetra_actor_net_pump",
	} {
		body, ok := symbolBody(obj, name)
		if !ok {
			t.Fatalf("linux runtime missing %s", name)
		}
		for _, off := range []int32{
			actorMailboxBytesOff,
			actorMailboxPeakBytesOff,
			actorBytesCopiedOff,
			actorCopyCountOff,
			schedMsgPoolLiveBytesOff,
		} {
			if !bytes.Contains(body, movMem64RdiDispRaxEncoding(off)) {
				t.Fatalf("%s missing enqueue accounting for offset %d", name, off)
			}
		}
	}

	for _, name := range []string{
		"__tetra_actor_recv",
		"__tetra_actor_recv_msg",
		"__tetra_actor_recv_begin",
		"__tetra_actor_exit",
	} {
		body, ok := symbolBody(obj, name)
		if !ok {
			t.Fatalf("linux runtime missing %s", name)
		}
		for _, off := range []int32{
			actorMailboxBytesOff,
			actorReclaimedBytesOff,
			schedMsgPoolLiveBytesOff,
			schedMsgPoolReclaimedBytesOff,
		} {
			if !bytes.Contains(body, movMem64RdiDispRaxEncoding(off)) {
				t.Fatalf("%s missing receive/reclaim accounting for offset %d", name, off)
			}
		}
	}
}

func TestLinuxRuntimeAccountsMessagePoolFailuresWithoutMailboxCounters(t *testing.T) {
	obj, err := BuildLinuxX64([]string{"main", "worker"})
	if err != nil {
		t.Fatalf("build linux runtime: %v", err)
	}

	for _, name := range []string{
		"__tetra_actor_send",
		"__tetra_actor_send_msg",
		"__tetra_actor_send_begin",
		"__tetra_actor_net_pump",
	} {
		body, ok := symbolBody(obj, name)
		if !ok {
			t.Fatalf("linux runtime missing %s", name)
		}
		if !bytes.Contains(body, movMem64RdiDispRaxEncoding(schedMsgPoolAllocFailuresOff)) {
			t.Fatalf("%s missing message-pool allocation failure counter", name)
		}
	}
}

func TestLinuxRuntimeBackpressurePathsAccountBudgetCounters(t *testing.T) {
	obj, err := BuildLinuxX64([]string{"main", "worker"})
	if err != nil {
		t.Fatalf("build linux runtime: %v", err)
	}

	for _, name := range []string{
		"__tetra_actor_send",
		"__tetra_actor_send_msg",
		"__tetra_actor_send_begin",
	} {
		body, ok := symbolBody(obj, name)
		if !ok {
			t.Fatalf("linux runtime missing %s", name)
		}
		for _, off := range []int32{actorOverBudgetCountOff, actorBackpressureEventsOff} {
			if !bytes.Contains(body, movMem64RdiDispRaxEncoding(off)) {
				t.Fatalf("%s missing backpressure budget counter write for offset %d", name, off)
			}
		}
	}
}

func TestLinuxRuntimeSendFailurePathsDoNotEmitMailboxAccounting(t *testing.T) {
	raw, err := os.ReadFile(
		filepath.Join(
			repoRootFromActorsRTTest(t),
			"compiler",
			"internal",
			"actorsrt",
			"actorsrt_core.go",
		),
	)
	if err != nil {
		t.Fatalf("read actorsrt_core.go: %v", err)
	}
	source := string(raw)
	for _, name := range []string{"emitSend", "emitSendMsg", "emitSendBegin"} {
		body := functionSource(t, source, name)
		accountAt := strings.Index(body, "emitAccountMailboxEnqueueInRdi(e)")
		if accountAt < 0 {
			t.Fatalf("%s missing successful enqueue accounting call", name)
		}
		for _, marker := range []string{
			"overflowTo := len(e.Buf)",
			"fullTo := len(e.Buf)",
			"invalidTo := len(e.Buf)",
			"doneTo := len(e.Buf)",
		} {
			markerAt := strings.Index(body, marker)
			if markerAt < 0 {
				t.Fatalf("%s missing failure marker %q", name, marker)
			}
			if markerAt < accountAt {
				t.Fatalf(
					"%s failure marker %q appears before successful enqueue accounting",
					name,
					marker,
				)
			}
			if strings.Contains(body[markerAt:], "emitAccountMailboxEnqueueInRdi(e)") {
				t.Fatalf(
					"%s failure marker %q must not flow through mailbox accounting",
					name,
					marker,
				)
			}
		}
	}
}

func functionSource(t *testing.T, source string, name string) string {
	t.Helper()
	start := strings.Index(source, "func "+name+"(")
	if start < 0 {
		t.Fatalf("missing function %s", name)
	}
	open := strings.Index(source[start:], "{")
	if open < 0 {
		t.Fatalf("missing function body for %s", name)
	}
	open += start
	depth := 0
	for i := open; i < len(source); i++ {
		switch source[i] {
		case '{':
			depth++
		case '}':
			depth--
			if depth == 0 {
				return source[open+1 : i]
			}
		}
	}
	t.Fatalf("unterminated function body for %s", name)
	return ""
}

func readActorsRTCoreSource(t *testing.T) string {
	t.Helper()
	raw, err := os.ReadFile(
		filepath.Join(
			repoRootFromActorsRTTest(t),
			"compiler",
			"internal",
			"actorsrt",
			"actorsrt_core.go",
		),
	)
	if err != nil {
		t.Fatalf("read actorsrt_core.go: %v", err)
	}
	return string(raw)
}

func movMem64RdiDispRaxEncoding(off int32) []byte {
	var out [7]byte
	out[0] = 0x48
	out[1] = 0x89
	out[2] = 0x87
	binary.LittleEndian.PutUint32(out[3:], uint32(off))
	return out[:]
}

func movMem32RdiDispImm32Encoding(off int32, imm int32) []byte {
	e := &x64.Emitter{}
	e.MovMem32RdiDispImm32(off, imm)
	return append([]byte(nil), e.Buf...)
}

func containsFragmentsInOrder(body []byte, fragments ...[]byte) bool {
	cursor := 0
	for _, fragment := range fragments {
		idx := bytes.Index(body[cursor:], fragment)
		if idx < 0 {
			return false
		}
		cursor += idx + len(fragment)
	}
	return true
}

func movMem32RdiDispEaxEncoding(off int32) []byte {
	e := &x64.Emitter{}
	e.MovMem32RdiDispEax(off)
	return append([]byte(nil), e.Buf...)
}

func movMem32RaxPtrEcxEncoding() []byte {
	e := &x64.Emitter{}
	e.MovMem32RaxPtrEcx()
	return append([]byte(nil), e.Buf...)
}

func movRaxFromR8DispEncoding(off int32) []byte {
	var out [7]byte
	out[0] = 0x49
	out[1] = 0x8B
	out[2] = 0x80
	binary.LittleEndian.PutUint32(out[3:], uint32(off))
	return out[:]
}

func movMem64RdxDispRaxEncoding(off int32) []byte {
	if off == 0 {
		return []byte{0x48, 0x89, 0x02}
	}
	var out [7]byte
	out[0] = 0x48
	out[1] = 0x89
	out[2] = 0x82
	binary.LittleEndian.PutUint32(out[3:], uint32(off))
	return out[:]
}

func movRaxFromRdiDispEncoding(off int32) []byte {
	var out [7]byte
	out[0] = 0x48
	out[1] = 0x8B
	out[2] = 0x87
	binary.LittleEndian.PutUint32(out[3:], uint32(off))
	return out[:]
}

func movEcxFromRdiDispEncoding(off int32) []byte {
	e := &x64.Emitter{}
	e.MovEcxFromRdiDisp(off)
	return append([]byte(nil), e.Buf...)
}

func movEaxFromRdiDispEncoding(off int32) []byte {
	e := &x64.Emitter{}
	e.MovEaxFromRdiDisp(off)
	return append([]byte(nil), e.Buf...)
}

func movEaxFromRspDispEncoding(disp byte) []byte {
	e := &x64.Emitter{}
	e.MovEaxFromRspDisp(int32(disp))
	return append([]byte(nil), e.Buf...)
}

func movEaxRspDispEncoding(disp byte) []byte {
	return []byte{0x8B, 0x44, 0x24, disp}
}

func movEaxEsiEncoding() []byte {
	e := &x64.Emitter{}
	e.MovEaxEsi()
	return append([]byte(nil), e.Buf...)
}

func movEcxEaxEncoding() []byte {
	e := &x64.Emitter{}
	e.MovEcxEax()
	return append([]byte(nil), e.Buf...)
}

func movzxEaxWordRspDispEncoding(disp byte) []byte {
	return []byte{0x0F, 0xB7, 0x44, 0x24, disp}
}

func movEaxImm32Encoding(value uint32) []byte {
	var out [5]byte
	out[0] = 0xB8
	binary.LittleEndian.PutUint32(out[1:], value)
	return out[:]
}

func addEaxImm32Encoding(value int32) []byte {
	e := &x64.Emitter{}
	e.AddEaxImm32(value)
	return append([]byte(nil), e.Buf...)
}

func addRaxImm32Encoding(value int32) []byte {
	e := &x64.Emitter{}
	e.AddRaxImm32(value)
	return append([]byte(nil), e.Buf...)
}

func addRdiImm32Encoding(value int32) []byte {
	e := &x64.Emitter{}
	e.AddRdiImm32(value)
	return append([]byte(nil), e.Buf...)
}

func linuxSyscallEncoding(number uint32) []byte {
	return append(movEaxImm32Encoding(number), 0x0f, 0x05)
}

func movEaxR12dEncoding() []byte {
	e := &x64.Emitter{}
	e.MovEaxR12d()
	return append([]byte(nil), e.Buf...)
}

func movEaxR13dEncoding() []byte {
	e := &x64.Emitter{}
	e.MovEaxR13d()
	return append([]byte(nil), e.Buf...)
}

func movEcxR13dEncoding() []byte {
	e := &x64.Emitter{}
	e.MovEcxR13d()
	return append([]byte(nil), e.Buf...)
}

func cmpEaxImm32Encoding(value uint32) []byte {
	e := &x64.Emitter{}
	e.CmpEaxImm32(int32(value))
	return append([]byte(nil), e.Buf...)
}

func cmpRaxImm32Encoding(value int32) []byte {
	e := &x64.Emitter{}
	e.CmpRaxImm32(value)
	return append([]byte(nil), e.Buf...)
}

func andEaxImm32Encoding(value uint32) []byte {
	var out [5]byte
	out[0] = 0x25
	binary.LittleEndian.PutUint32(out[1:], value)
	return out[:]
}

func orEaxImm32Encoding(value uint32) []byte {
	var out [5]byte
	out[0] = 0x0D
	binary.LittleEndian.PutUint32(out[1:], value)
	return out[:]
}

func orEdxImm32Encoding(value uint32) []byte {
	var out [6]byte
	out[0] = 0x81
	out[1] = 0xCA
	binary.LittleEndian.PutUint32(out[2:], value)
	return out[:]
}

func orEdxEaxEncoding() []byte {
	return []byte{0x09, 0xC2}
}

func orEaxEcxEncoding() []byte {
	return []byte{0x09, 0xC8}
}

func cmpEaxEdxEncoding() []byte {
	e := &x64.Emitter{}
	e.CmpEaxEdx()
	return append([]byte(nil), e.Buf...)
}

func testEaxEaxEncoding() []byte {
	e := &x64.Emitter{}
	e.TestEaxEax()
	return append([]byte(nil), e.Buf...)
}

func movEdxImm32Encoding(value uint32) []byte {
	e := &x64.Emitter{}
	e.MovEdxImm32(value)
	return append([]byte(nil), e.Buf...)
}

func remoteGenerationPtrFromEaxToRdiEncoding() []byte {
	e := &x64.Emitter{}
	e.MovEcxEax()
	e.MovRbxRcx()
	e.ShlRbxImm8(2)
	e.MovRaxR15()
	e.AddRaxImm32(schedRemoteGeneration0Off)
	e.AddRaxRbx()
	e.MovRdiRax()
	return append([]byte(nil), e.Buf...)
}

func remoteNodeEpochPtrFromEaxToRdiEncoding() []byte {
	e := &x64.Emitter{}
	e.MovEcxEax()
	e.MovRbxRcx()
	e.ShlRbxImm8(2)
	e.MovRaxR15()
	e.AddRaxImm32(schedNodeEpoch0Off)
	e.AddRaxRbx()
	e.MovRdiRax()
	return append([]byte(nil), e.Buf...)
}

func uint32LE(value uint32) []byte {
	var out [4]byte
	binary.LittleEndian.PutUint32(out[:], value)
	return out[:]
}
