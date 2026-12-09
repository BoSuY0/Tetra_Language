package actorsrt

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"tetra_language/compiler/codegen/backend/x64"
	"tetra_language/compiler/runtime/buildruntime"
)

func TestActorRuntimeByteCounterLayoutIsStable(t *testing.T) {
	if msgSystemKindOff != msgCountOff+4 {
		t.Fatalf(
			"msgSystemKindOff=%d, want densely packed after msgCountOff=%d",
			msgSystemKindOff,
			msgCountOff,
		)
	}
	if msgPayload0 != msgSystemKindOff+8 {
		t.Fatalf(
			"msgPayload0=%d, want u64-aligned after msgSystemKindOff=%d",
			msgPayload0,
			msgSystemKindOff,
		)
	}
	if msgSize != msgPayload0+8*msgSlotSize {
		t.Fatalf(
			"msgSize=%d, want message payload ending at %d",
			msgSize,
			msgPayload0+8*msgSlotSize,
		)
	}
	if actorSize < actorBackpressureEventsOff+8 {
		t.Fatalf(
			"actorSize=%d does not cover backpressure events offset %d",
			actorSize,
			actorBackpressureEventsOff,
		)
	}
	if actorMailboxBytesOff%8 != 0 || actorMailboxPeakBytesOff%8 != 0 ||
		actorReclaimedBytesOff%8 != 0 ||
		actorBytesCopiedOff%8 != 0 ||
		actorCopyCountOff%8 != 0 ||
		actorByteBudgetOff%8 != 0 ||
		actorOverBudgetCountOff%8 != 0 ||
		actorBackpressureEventsOff%8 != 0 {
		t.Fatalf("actor byte counter offsets must remain u64-aligned")
	}
	if schedMsgPoolAllocFailuresOff != schedMsgPoolReclaimedBytesOff+8 {
		t.Fatalf("scheduler message-pool counters must remain densely packed")
	}
}

func TestRecycleMessageNodeScrubsPayloadSlotsBeforeFreeList(t *testing.T) {
	e := &x64.Emitter{}
	emitRecycleMessageNodeInRax(e)

	for _, off := range []int32{
		msgSenderOff,
		msgValueOff,
		msgTagOff,
		msgCountOff,
		msgSystemKindOff,
	} {
		if !bytes.Contains(e.Buf, movMem32RdiDispEaxEncoding(off)) {
			t.Fatalf("recycle node missing zero store for message field offset %d", off)
		}
	}
	for slot := 0; slot < 8; slot++ {
		off := msgPayload0 + int32(slot*msgSlotSize)
		if !bytes.Contains(e.Buf, movMem64RdiDispRaxEncoding(off)) {
			t.Fatalf("recycle node missing zero store for payload slot %d offset %d", slot, off)
		}
	}
}

func TestActorRuntimeV2IdentityLayoutIsStable(t *testing.T) {
	if actorGenerationOff != actorBackpressureEventsOff+8 {
		t.Fatalf(
			"actorGenerationOff=%d, want densely packed after actorBackpressureEventsOff=%d",
			actorGenerationOff,
			actorBackpressureEventsOff,
		)
	}
	if actorSize < actorGenerationOff+4 {
		t.Fatalf("actorSize=%d does not cover generation offset %d", actorSize, actorGenerationOff)
	}
}

func TestActorRuntimeLinkLayoutIsStable(t *testing.T) {
	if actorLinkCountOff != actorStackInitRspOff+8 {
		t.Fatalf(
			"actorLinkCountOff=%d, want densely packed after actorStackInitRspOff=%d",
			actorLinkCountOff,
			actorStackInitRspOff,
		)
	}
	if actorLinkRef0Off != actorLinkCountOff+4 {
		t.Fatalf(
			"actorLinkRef0Off=%d, want densely packed after actorLinkCountOff=%d",
			actorLinkRef0Off,
			actorLinkCountOff,
		)
	}
	if actorLinkHigh0Off != actorLinkRef0Off+maxActorLinks*4 {
		t.Fatalf(
			"actorLinkHigh0Off=%d, want high lane after low refs ending at %d",
			actorLinkHigh0Off,
			actorLinkRef0Off+maxActorLinks*4,
		)
	}
	if actorSize < actorLinkHigh0Off+maxActorLinks*4 {
		t.Fatalf(
			"actorSize=%d does not cover link ref high lane ending at %d",
			actorSize,
			actorLinkHigh0Off+maxActorLinks*4,
		)
	}
}

func TestActorRuntimeRemoteGenerationLayoutIsStable(t *testing.T) {
	if schedRemoteGeneration0Off != schedActorWait0Off+maxActors*4 {
		t.Fatalf(
			"schedRemoteGeneration0Off=%d, want densely packed after schedActorWait0Off=%d",
			schedRemoteGeneration0Off,
			schedActorWait0Off,
		)
	}
	if schedNodeEpoch0Off != schedRemoteGeneration0Off+maxActors*4 {
		t.Fatalf(
			"schedNodeEpoch0Off=%d, want densely packed after remote generation table ending at %d",
			schedNodeEpoch0Off,
			schedRemoteGeneration0Off+maxActors*4,
		)
	}
	if schedMonitorNextIDOff != schedNodeEpoch0Off+maxActors*4 {
		t.Fatalf(
			"schedMonitorNextIDOff=%d, want densely packed after remote node epoch table ending at %d",
			schedMonitorNextIDOff,
			schedNodeEpoch0Off+maxActors*4,
		)
	}
}

func TestActorRuntimeTypedReceiveScratchDoesNotOverlapCounters(t *testing.T) {
	counterEnd := schedMsgPoolAllocFailuresOff + 8
	if schedRecvScratchOff < counterEnd || schedRecvScratchOff+msgSize > schedActorWakeAt0Off {
		t.Fatal("typed receive scratch overlaps scheduler fields")
	}
}

func TestActorRuntimeMonitorLayoutIsStable(t *testing.T) {
	if schedMonitorCountOff != schedMonitorNextIDOff+4 {
		t.Fatalf(
			"schedMonitorCountOff=%d, want densely packed after schedMonitorNextIDOff=%d",
			schedMonitorCountOff,
			schedMonitorNextIDOff,
		)
	}
	if schedMonitorID0Off != schedMonitorCountOff+4 {
		t.Fatalf(
			"schedMonitorID0Off=%d, want densely packed after schedMonitorCountOff=%d",
			schedMonitorID0Off,
			schedMonitorCountOff,
		)
	}
	if schedMonitorOwnerRef0Off != schedMonitorID0Off+maxActorMonitors*4 {
		t.Fatalf(
			"schedMonitorOwnerRef0Off=%d, want densely packed after monitor ids ending at %d",
			schedMonitorOwnerRef0Off,
			schedMonitorID0Off+maxActorMonitors*4,
		)
	}
	if schedMonitorTargetRef0Off != schedMonitorOwnerRef0Off+maxActorMonitors*4 {
		t.Fatalf(
			"schedMonitorTargetRef0Off=%d, want densely packed after owner refs ending at %d",
			schedMonitorTargetRef0Off,
			schedMonitorOwnerRef0Off+maxActorMonitors*4,
		)
	}
	if schedMonitorTargetHigh0Off != schedMonitorTargetRef0Off+maxActorMonitors*4 {
		t.Fatalf(
			"schedMonitorTargetHigh0Off=%d, want densely packed after target low refs ending at %d",
			schedMonitorTargetHigh0Off,
			schedMonitorTargetRef0Off+maxActorMonitors*4,
		)
	}
	if schedSystemEventBaseOff != schedMonitorTargetHigh0Off+maxActorMonitors*4 {
		t.Fatalf(
			"schedSystemEventBaseOff=%d, want after monitor target high refs ending at %d",
			schedSystemEventBaseOff,
			schedMonitorTargetHigh0Off+maxActorMonitors*4,
		)
	}
}

func TestActorRuntimeSystemMessageQueueLayoutIsStable(t *testing.T) {
	if systemEventNextOff != 0 ||
		systemEventKindOff != 8 ||
		systemEventFlagsOff != 12 ||
		systemEventSubjectOff != 16 ||
		systemEventMonitorRefOff != 24 ||
		systemEventNodeIDOff != 32 ||
		systemEventNodeEpochOff != 40 ||
		systemEventReasonKindOff != 48 ||
		systemEventReasonCodeOff != 52 ||
		systemEventDedupKeyOff != 56 ||
		systemEventSize != 64 {
		t.Fatalf("system event layout drifted")
	}
	if systemEventSize == msgSize {
		t.Fatalf("system events must not share the ordinary user message node layout")
	}
	if actorSystemMailboxHeadOff != actorLinkHigh0Off+maxActorLinks*4+4 {
		t.Fatalf(
			"actorSystemMailboxHeadOff=%d, want u64-aligned after link high lane ending at %d",
			actorSystemMailboxHeadOff,
			actorLinkHigh0Off+maxActorLinks*4,
		)
	}
	if actorSystemMailboxHeadOff%8 != 0 {
		t.Fatalf("actorSystemMailboxHeadOff=%d must be u64-aligned", actorSystemMailboxHeadOff)
	}
	if actorSystemMailboxTailOff != actorSystemMailboxHeadOff+8 {
		t.Fatalf("actorSystemMailboxTailOff=%d, want after head", actorSystemMailboxTailOff)
	}
	if actorSystemMailboxCountOff != actorSystemMailboxTailOff+8 {
		t.Fatalf("actorSystemMailboxCountOff=%d, want after tail", actorSystemMailboxCountOff)
	}
	if actorSystemMailboxReservedCreditsOff != actorSystemMailboxCountOff+4 {
		t.Fatalf(
			"actorSystemMailboxReservedCreditsOff=%d, want after system count",
			actorSystemMailboxReservedCreditsOff,
		)
	}
	if actorSystemMailboxBytesOff != actorSystemMailboxReservedCreditsOff+4 {
		t.Fatalf("actorSystemMailboxBytesOff=%d, want u64-aligned after reserved credits", actorSystemMailboxBytesOff)
	}
	if actorSystemMailboxPeakBytesOff != actorSystemMailboxBytesOff+8 ||
		actorSystemMailboxReclaimedBytesOff != actorSystemMailboxPeakBytesOff+8 ||
		actorSystemMailboxOverflowAttemptsOff != actorSystemMailboxReclaimedBytesOff+8 {
		t.Fatalf("system mailbox byte counters must remain densely packed")
	}
	if actorSystemRecvScratch0Off != actorSystemMailboxOverflowAttemptsOff+8 {
		t.Fatalf("actorSystemRecvScratch0Off=%d, want after overflow attempts", actorSystemRecvScratch0Off)
	}
	if actorSystemRecvScratchCountOff != actorSystemRecvScratch0Off+7*8 {
		t.Fatalf("actorSystemRecvScratchCountOff=%d, want after seven raw slots", actorSystemRecvScratchCountOff)
	}
	if actorSystemRecvScratchStatusOff != actorSystemRecvScratchCountOff+4 {
		t.Fatalf("actorSystemRecvScratchStatusOff=%d, want after scratch count", actorSystemRecvScratchStatusOff)
	}
	if actorWaitKindOff != actorSystemRecvScratchStatusOff+4 {
		t.Fatalf("actorWaitKindOff=%d, want after system recv status", actorWaitKindOff)
	}
	if actorTerminalReasonKindOff != actorWaitKindOff+4 ||
		actorTerminalReasonCodeOff != actorTerminalReasonKindOff+4 {
		t.Fatalf("terminal reason fields must remain densely packed after wait kind")
	}
	if actorSize < actorTerminalReasonCodeOff+4 {
		t.Fatalf("actorSize=%d does not cover terminal reason code offset %d", actorSize, actorTerminalReasonCodeOff)
	}
	if schedSystemEventBaseOff != schedMonitorTargetHigh0Off+maxActorMonitors*4 {
		t.Fatalf(
			"schedSystemEventBaseOff=%d, want after monitor target high refs ending at %d",
			schedSystemEventBaseOff,
			schedMonitorTargetHigh0Off+maxActorMonitors*4,
		)
	}
	if schedSystemEventBumpOff != schedSystemEventBaseOff+8 ||
		schedSystemEventEndOff != schedSystemEventBumpOff+8 ||
		schedSystemEventFreeOff != schedSystemEventEndOff+8 ||
		schedSystemEventCapacityBytesOff != schedSystemEventFreeOff+8 ||
		schedSystemEventLiveBytesOff != schedSystemEventCapacityBytesOff+8 ||
		schedSystemEventPeakBytesOff != schedSystemEventLiveBytesOff+8 ||
		schedSystemEventReclaimedBytesOff != schedSystemEventPeakBytesOff+8 ||
		schedSystemEventAllocFailuresOff != schedSystemEventReclaimedBytesOff+8 ||
		schedSystemEventReservedCreditsOff != schedSystemEventAllocFailuresOff+8 {
		t.Fatalf("scheduler system-event pool fields must remain densely packed")
	}
	if schedRuntimeClosingOff != schedSystemEventReservedCreditsOff+8 {
		t.Fatalf("schedRuntimeClosingOff=%d, want after system-event reserved credits", schedRuntimeClosingOff)
	}
	if schedShadowTokenOff != schedRuntimeClosingOff+8 ||
		schedSize != schedShadowTokenOff+8 {
		t.Fatalf(
			"scheduler shadow token/size = %d/%d, want %d/%d",
			schedShadowTokenOff,
			schedSize,
			schedRuntimeClosingOff+8,
			schedRuntimeClosingOff+16,
		)
	}
	if actorShadowStackBaseOff%8 != 0 || actorShadowTokenOff != actorShadowStackBaseOff+8 ||
		actorSize < actorShadowTokenOff+8 {
		t.Fatalf(
			"Actor shadow stack base/token layout = %d/%d in size %d",
			actorShadowStackBaseOff,
			actorShadowTokenOff,
			actorSize,
		)
	}
}

func TestActorSystemLayoutReportCapturesRuntimeOwnedSystemLane(t *testing.T) {
	report := ActorSystemLayoutReport()
	if report.Schema != "tetra.actor.system_layout.v1" {
		t.Fatalf("schema = %q, want tetra.actor.system_layout.v1", report.Schema)
	}
	if report.Target != "linux-x64" || report.Runtime != "builtin-actor-runtime-v2" {
		t.Fatalf("target/runtime = %s/%s, want linux-x64/builtin-actor-runtime-v2", report.Target, report.Runtime)
	}
	if report.Actor.Size != actorSize || report.Actor.Alignment != 64 {
		t.Fatalf("actor size/alignment = %d/%d, want %d/64", report.Actor.Size, report.Actor.Alignment, actorSize)
	}
	for _, field := range []string{
		"system_mailbox_head",
		"system_mailbox_tail",
		"system_mailbox_count",
		"system_recv_scratch",
		"wait_kind",
	} {
		if !layoutReportHasField(report.Actor.Fields, field) {
			t.Fatalf("actor layout report missing field %s", field)
		}
	}
	for _, field := range []string{
		"system_event_base",
		"system_event_live_bytes",
		"system_event_reserved_credits",
		"runtime_closing",
	} {
		if !layoutReportHasField(report.Scheduler.Fields, field) {
			t.Fatalf("scheduler layout report missing field %s", field)
		}
	}
	if report.SystemEvent.Size != systemEventSize {
		t.Fatalf("system event size = %d, want %d", report.SystemEvent.Size, systemEventSize)
	}
	if !layoutReportHasField(report.SystemEvent.Fields, "node_epoch") {
		t.Fatalf("system event layout report missing node_epoch")
	}
	if !layoutReportHasOpaqueRawType(report.RawTypes, "actor.node", 2) {
		t.Fatalf("layout report missing two-slot actor.node raw type")
	}
	if !layoutReportHasOpaqueRawType(report.RawTypes, "actor.system_recv_raw", 8) {
		t.Fatalf("layout report missing eight-slot actor.system_recv_raw type")
	}
	for _, invariant := range []string{
		"actor_system_mailbox_within_actor",
		"scheduler_system_event_pool_fields_ordered",
		"system_event_layout_separate_from_user_message",
	} {
		if !layoutReportHasPassingInvariant(report.Invariants, invariant) {
			t.Fatalf("layout report missing passing invariant %s", invariant)
		}
	}
}

func layoutReportHasField(fields []LayoutField, name string) bool {
	for _, field := range fields {
		if field.Name == name {
			return true
		}
	}
	return false
}

func layoutReportHasOpaqueRawType(types []RawTypeLayout, name string, slots int) bool {
	for _, typ := range types {
		if typ.Name == name && typ.Slots == slots && typ.RuntimeOwned && !typ.UserConstructible {
			return true
		}
	}
	return false
}

func layoutReportHasPassingInvariant(invariants []LayoutInvariant, name string) bool {
	for _, invariant := range invariants {
		if invariant.Name == name && invariant.Pass {
			return true
		}
	}
	return false
}

func TestLinuxRuntimeUserAndSystemMailboxWakeKindsAreSeparated(t *testing.T) {
	obj, err := BuildLinuxX64([]string{"main", "worker"})
	if err != nil {
		t.Fatalf("build linux runtime: %v", err)
	}

	userWaitKindStore := movMem32RdiDispImm32Encoding(actorWaitKindOff, actorWaitKindUser)
	for _, name := range []string{
		"__tetra_actor_recv",
		"__tetra_actor_recv_msg",
		"__tetra_actor_recv_until",
		"__tetra_actor_recv_msg_until",
		"__tetra_actor_recv_begin",
	} {
		body, ok := symbolBody(obj, name)
		if !ok {
			t.Fatalf("linux runtime missing %s", name)
		}
		if !bytes.Contains(body, userWaitKindStore) {
			t.Fatalf("%s blocks on ordinary mailbox without actorWaitKindUser", name)
		}
	}

	userWakeFragments := [][]byte{
		movEaxFromRdiDispEncoding(actorStatusOff),
		cmpEaxImm32Encoding(statusBlocked),
		movEaxFromRdiDispEncoding(actorWaitKindOff),
		cmpEaxImm32Encoding(actorWaitKindUser),
		movMem32RdiDispImm32Encoding(actorStatusOff, statusReady),
		movMem32RdiDispImm32Encoding(actorWaitKindOff, actorWaitKindNone),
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
		if !containsFragmentsInOrder(body, userWakeFragments...) {
			t.Fatalf("%s can wake a blocked actor without proving actorWaitKindUser", name)
		}
	}

	systemEnqueue, ok := symbolBody(obj, "__tetra_actor_exit")
	if !ok {
		t.Fatalf("linux runtime missing __tetra_actor_exit")
	}
	systemWakeFragments := [][]byte{
		movEaxFromRdiDispEncoding(actorStatusOff),
		cmpEaxImm32Encoding(statusBlocked),
		movEaxFromRdiDispEncoding(actorWaitKindOff),
		cmpEaxImm32Encoding(actorWaitKindSystem),
		movMem32RdiDispImm32Encoding(actorStatusOff, statusReady),
		movMem32RdiDispImm32Encoding(actorWaitKindOff, actorWaitKindNone),
	}
	if !containsFragmentsInOrder(systemEnqueue, systemWakeFragments...) {
		t.Fatalf("system enqueue path does not prove actorWaitKindSystem before waking")
	}
}

func TestLinuxRuntimeSystemReceiveReturnsCanceledOnTaskGroupCancellation(t *testing.T) {
	obj, err := BuildLinuxX64([]string{"main", "worker"})
	if err != nil {
		t.Fatalf("build linux runtime: %v", err)
	}
	body, ok := symbolBody(obj, "__tetra_actor_recv_system_begin")
	if !ok {
		t.Fatalf("linux runtime missing __tetra_actor_recv_system_begin")
	}
	canceledFragments := [][]byte{
		cmpEaxImm32Encoding(taskGroupCanceled),
		movMem32RdiDispImm32Encoding(actorSystemRecvScratchStatusOff, actorSystemRecvStatusCanceled),
		movMem32RdiDispImm32Encoding(actorSystemRecvScratchCountOff, 0),
		movMem32RdiDispImm32Encoding(actorWaitKindOff, actorWaitKindNone),
		movEaxImm32Encoding(actorSystemRecvStatusCanceled),
	}
	if !containsFragmentsInOrder(body, canceledFragments...) {
		t.Fatalf("__tetra_actor_recv_system_begin missing canceled result path")
	}
}

func TestLinuxRuntimeSystemReceiveReturnsRuntimeClosedOnSchedulerShutdown(t *testing.T) {
	source := readActorsRTCoreSource(t)
	entrySource := functionSource(t, source, "emitEntry")
	for _, snippet := range []string{
		"schedRuntimeClosingOff",
		"emitMarkRuntimeClosingAndWakeSystemWaiters",
	} {
		if !strings.Contains(entrySource, snippet) {
			t.Fatalf("emitEntry missing scheduler runtime-close snippet %q", snippet)
		}
	}
	recvSystemSource := functionSource(t, source, "emitRecvSystemBegin")
	for _, snippet := range []string{
		"schedRuntimeClosingOff",
		"actorSystemRecvStatusRuntimeClosed",
	} {
		if !strings.Contains(recvSystemSource, snippet) {
			t.Fatalf("emitRecvSystemBegin missing runtime_closed snippet %q", snippet)
		}
	}

	obj, err := BuildLinuxX64([]string{"main", "worker"})
	if err != nil {
		t.Fatalf("build linux runtime: %v", err)
	}
	body, ok := symbolBody(obj, "__tetra_actor_recv_system_begin")
	if !ok {
		t.Fatalf("linux runtime missing __tetra_actor_recv_system_begin")
	}
	runtimeClosedFragments := [][]byte{
		movMem32RdiDispImm32Encoding(actorSystemRecvScratchStatusOff, actorSystemRecvStatusRuntimeClosed),
		movMem32RdiDispImm32Encoding(actorSystemRecvScratchCountOff, 0),
		movMem32RdiDispImm32Encoding(actorWaitKindOff, actorWaitKindNone),
		movEaxImm32Encoding(actorSystemRecvStatusRuntimeClosed),
	}
	if !containsFragmentsInOrder(body, runtimeClosedFragments...) {
		t.Fatalf("__tetra_actor_recv_system_begin missing runtime_closed result path")
	}
}

func TestLinuxRuntimeSystemEventReservationCreditsAreAccounted(t *testing.T) {
	obj, err := BuildLinuxX64([]string{"main", "worker"})
	if err != nil {
		t.Fatalf("build linux runtime: %v", err)
	}

	monitor, ok := symbolBody(obj, "__tetra_actor_monitor")
	if !ok {
		t.Fatalf("linux runtime missing __tetra_actor_monitor")
	}
	demonitor, ok := symbolBody(obj, "__tetra_actor_demonitor")
	if !ok {
		t.Fatalf("linux runtime missing __tetra_actor_demonitor")
	}
	link, ok := symbolBody(obj, "__tetra_actor_link")
	if !ok {
		t.Fatalf("linux runtime missing __tetra_actor_link")
	}
	unlink, ok := symbolBody(obj, "__tetra_actor_unlink")
	if !ok {
		t.Fatalf("linux runtime missing __tetra_actor_unlink")
	}
	recvSystem, ok := symbolBody(obj, "__tetra_actor_recv_system_begin")
	if !ok {
		t.Fatalf("linux runtime missing __tetra_actor_recv_system_begin")
	}

	maxCredits := int32(systemEventPoolSize / systemEventSize)
	for label, body := range map[string][]byte{
		"__tetra_actor_monitor": monitor,
		"__tetra_actor_link":    link,
	} {
		if !containsFragmentsInOrder(
			body,
			movRaxFromRdiDispEncoding(schedSystemEventReservedCreditsOff),
			cmpRaxImm32Encoding(maxCredits),
			addRaxImm32Encoding(1),
			movMem64RdiDispRaxEncoding(schedSystemEventReservedCreditsOff),
		) {
			t.Fatalf("%s missing bounded scheduler system-event credit reservation", label)
		}
		if !containsFragmentsInOrder(
			body,
			movEaxFromRdiDispEncoding(actorSystemMailboxReservedCreditsOff),
			addEaxImm32Encoding(1),
			movMem32RdiDispEaxEncoding(actorSystemMailboxReservedCreditsOff),
		) {
			t.Fatalf("%s missing actor system mailbox reserved-credit increment", label)
		}
	}

	for label, body := range map[string][]byte{
		"__tetra_actor_demonitor":         demonitor,
		"__tetra_actor_unlink":            unlink,
		"__tetra_actor_recv_system_begin": recvSystem,
	} {
		if !containsFragmentsInOrder(
			body,
			movEaxFromRdiDispEncoding(actorSystemMailboxReservedCreditsOff),
			addEaxImm32Encoding(-1),
			movMem32RdiDispEaxEncoding(actorSystemMailboxReservedCreditsOff),
		) {
			t.Fatalf("%s missing actor system mailbox reserved-credit release", label)
		}
		if !containsFragmentsInOrder(
			body,
			movRaxFromRdiDispEncoding(schedSystemEventReservedCreditsOff),
			addRaxImm32Encoding(-1),
			movMem64RdiDispRaxEncoding(schedSystemEventReservedCreditsOff),
		) {
			t.Fatalf("%s missing scheduler system-event reserved-credit release", label)
		}
	}
	if !containsFragmentsInOrder(
		recvSystem,
		movRaxFromRdiDispEncoding(actorSystemMailboxBytesOff),
		addRaxImm32Encoding(-systemEventSize),
		movMem64RdiDispRaxEncoding(actorSystemMailboxBytesOff),
	) {
		t.Fatalf("__tetra_actor_recv_system_begin missing system mailbox byte return on consume")
	}
}

func TestLinuxRuntimeMonitorDownUsesUnforgeableSystemMessageLane(t *testing.T) {
	obj, err := BuildLinuxX64([]string{"main", "worker"})
	if err != nil {
		t.Fatalf("build linux runtime: %v", err)
	}

	exit, ok := symbolBody(obj, "__tetra_actor_exit")
	if !ok {
		t.Fatalf("linux runtime missing __tetra_actor_exit")
	}

	for label, seq := range map[string][]byte{
		"monitor table count scan":     movEaxFromRdiDispEncoding(schedMonitorCountOff),
		"monitor target ref table":     addRaxImm32Encoding(schedMonitorTargetRef0Off),
		"monitor owner ref table":      addRaxImm32Encoding(schedMonitorOwnerRef0Off),
		"monitor id table":             addRaxImm32Encoding(schedMonitorID0Off),
		"system DOWN kind store":       movMem32RdiDispImm32Encoding(systemEventKindOff, actorSystemKindDown),
		"system queue tail load":       movRaxFromRdiDispEncoding(actorSystemMailboxTailOff),
		"system queue head store":      movMem64RdiDispRaxEncoding(actorSystemMailboxHeadOff),
		"system queue tail store":      movMem64RdiDispRaxEncoding(actorSystemMailboxTailOff),
		"monitor count decrement":      addEaxImm32Encoding(-1),
		"monitor count write-back":     movMem32RdiDispEaxEncoding(schedMonitorCountOff),
		"monitor entry compaction":     movMem32RaxPtrEcxEncoding(),
		"blocked monitor owner wakeup": movMem32RdiDispImm32Encoding(actorStatusOff, statusReady),
	} {
		if !bytes.Contains(exit, seq) {
			t.Fatalf("__tetra_actor_exit missing %s sequence % x", label, seq)
		}
	}

	userKindStore := movMem32RdiDispImm32Encoding(msgSystemKindOff, actorSystemKindUser)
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
		if !bytes.Contains(body, userKindStore) {
			t.Fatalf("%s does not reset msg.system_kind to actorSystemKindUser", name)
		}
		if bytes.Contains(body, movMem32RdiDispImm32Encoding(msgSystemKindOff, actorSystemKindDown)) {
			t.Fatalf("%s can forge actorSystemKindDown on the ordinary user message path", name)
		}
	}
}

func TestLinuxRuntimeTrapExitUsesUnforgeableSystemMessageLane(t *testing.T) {
	obj, err := BuildLinuxX64([]string{"main", "worker"})
	if err != nil {
		t.Fatalf("build linux runtime: %v", err)
	}

	exit, ok := symbolBody(obj, "__tetra_actor_exit")
	if !ok {
		t.Fatalf("linux runtime missing __tetra_actor_exit")
	}

	for label, seq := range map[string][]byte{
		"linked trap-exit check":     movEaxFromRdiDispEncoding(actorTrapExitOff),
		"system EXIT kind store":     movMem32RdiDispImm32Encoding(systemEventKindOff, actorSystemKindExit),
		"system queue tail load":     movRaxFromRdiDispEncoding(actorSystemMailboxTailOff),
		"system queue head store":    movMem64RdiDispRaxEncoding(actorSystemMailboxHeadOff),
		"system queue tail store":    movMem64RdiDispRaxEncoding(actorSystemMailboxTailOff),
		"blocked linked actor wake":  movMem32RdiDispImm32Encoding(actorStatusOff, statusReady),
		"normal linked actor killed": movMem32RdiDispImm32Encoding(actorStatusOff, statusDone),
	} {
		if !bytes.Contains(exit, seq) {
			t.Fatalf("__tetra_actor_exit missing %s sequence % x", label, seq)
		}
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
		if bytes.Contains(body, movMem32RdiDispImm32Encoding(msgSystemKindOff, actorSystemKindExit)) {
			t.Fatalf("%s can forge actorSystemKindExit on the ordinary user message path", name)
		}
	}
}

func TestLinuxRuntimeNodeDownNotifiesRemoteMonitorOwners(t *testing.T) {
	obj, err := BuildLinuxX64([]string{"main", "worker"})
	if err != nil {
		t.Fatalf("build linux runtime: %v", err)
	}

	netPump, ok := symbolBody(obj, "__tetra_actor_net_pump")
	if !ok {
		t.Fatalf("linux runtime missing __tetra_actor_net_pump")
	}

	for label, seq := range map[string][]byte{
		"node_down frame branch":      cmpEaxImm32Encoding(actorWireFrameNodeDown),
		"monitor count scan":          movEaxFromRdiDispEncoding(schedMonitorCountOff),
		"monitor target high table":   addRaxImm32Encoding(schedMonitorTargetHigh0Off),
		"remote target high mask":     andEaxImm32Encoding(actorRefRemoteHighMask),
		"remote target high base":     cmpEaxImm32Encoding(actorRefRemoteHighBase),
		"monitor target low table":    addRaxImm32Encoding(schedMonitorTargetRef0Off),
		"monitor owner table":         addRaxImm32Encoding(schedMonitorOwnerRef0Off),
		"monitor id table":            addRaxImm32Encoding(schedMonitorID0Off),
		"system NODE_DOWN kind store": movMem32RdiDispImm32Encoding(systemEventKindOff, actorSystemKindNodeDown),
		"system queue tail load":      movRaxFromRdiDispEncoding(actorSystemMailboxTailOff),
		"system queue head store":     movMem64RdiDispRaxEncoding(actorSystemMailboxHeadOff),
		"system queue tail store":     movMem64RdiDispRaxEncoding(actorSystemMailboxTailOff),
		"monitor entry compaction":    movMem32RaxPtrEcxEncoding(),
		"blocked owner wakeup":        movMem32RdiDispImm32Encoding(actorStatusOff, statusReady),
	} {
		if !bytes.Contains(netPump, seq) {
			t.Fatalf("__tetra_actor_net_pump missing remote monitor node_down %s sequence % x", label, seq)
		}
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
		if bytes.Contains(body, movMem32RdiDispImm32Encoding(msgSystemKindOff, actorSystemKindNodeDown)) {
			t.Fatalf("%s can forge actorSystemKindNodeDown on the ordinary user message path", name)
		}
	}
}

func TestLinuxRuntimeNodeDownPropagatesRemoteLinkEntries(t *testing.T) {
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
	netPumpSource := functionSource(t, string(raw), "emitActorNetPump")
	if !strings.Contains(netPumpSource, "emitDeliverRemoteLinkedNodeDownFromRspFrame(e)") {
		t.Fatalf("__tetra_actor_net_pump does not route node_down frames through remote link propagation")
	}

	obj, err := BuildLinuxX64([]string{"main", "worker"})
	if err != nil {
		t.Fatalf("build linux runtime: %v", err)
	}

	netPump, ok := symbolBody(obj, "__tetra_actor_net_pump")
	if !ok {
		t.Fatalf("linux runtime missing __tetra_actor_net_pump")
	}

	for label, seq := range map[string][]byte{
		"node_down frame branch":          cmpEaxImm32Encoding(actorWireFrameNodeDown),
		"remote link count scan":          movEaxFromRdiDispEncoding(actorLinkCountOff),
		"remote link low lane scan":       addRaxImm32Encoding(actorLinkRef0Off),
		"remote link high lane scan":      addRaxImm32Encoding(actorLinkHigh0Off),
		"remote link high mask":           andEaxImm32Encoding(actorRefRemoteHighMask),
		"remote link high base":           cmpEaxImm32Encoding(actorRefRemoteHighBase),
		"remote linked trap-exit check":   movEaxFromRdiDispEncoding(actorTrapExitOff),
		"remote linked EXIT kind store":   movMem32RdiDispImm32Encoding(systemEventKindOff, actorSystemKindExit),
		"remote linked node_down reason":  movMem32RdiDispImm32Encoding(systemEventReasonKindOff, 5),
		"remote linked non-trap terminal": movMem32RdiDispImm32Encoding(actorStatusOff, statusDone),
		"remote link removal write-back":  movMem32RdiDispEaxEncoding(actorLinkCountOff),
	} {
		if !bytes.Contains(netPump, seq) {
			t.Fatalf("__tetra_actor_net_pump missing remote link node_down %s sequence % x", label, seq)
		}
	}
}

func TestLinuxRuntimeActorMonitorUsesSchedulerMonitorTable(t *testing.T) {
	obj, err := BuildLinuxX64([]string{"main", "worker"})
	if err != nil {
		t.Fatalf("build linux runtime: %v", err)
	}

	entry, ok := symbolBody(obj, "__tetra_entry")
	if !ok {
		t.Fatalf("linux runtime missing __tetra_entry")
	}
	monitor, ok := symbolBody(obj, "__tetra_actor_monitor")
	if !ok {
		t.Fatalf("linux runtime missing __tetra_actor_monitor")
	}
	demonitor, ok := symbolBody(obj, "__tetra_actor_demonitor")
	if !ok {
		t.Fatalf("linux runtime missing __tetra_actor_demonitor")
	}

	for label, seq := range map[string][]byte{
		"monitor next id init": movMem32RdiDispImm32Encoding(schedMonitorNextIDOff, 1),
		"monitor count init":   movMem32RdiDispImm32Encoding(schedMonitorCountOff, 0),
	} {
		if !bytes.Contains(entry, seq) {
			t.Fatalf("__tetra_entry missing %s sequence % x", label, seq)
		}
	}

	for label, seq := range map[string][]byte{
		"monitor count load":       movEaxFromRdiDispEncoding(schedMonitorCountOff),
		"monitor next id load":     movEaxFromRdiDispEncoding(schedMonitorNextIDOff),
		"monitor next id write":    movMem32RdiDispEaxEncoding(schedMonitorNextIDOff),
		"monitor id table base":    addRaxImm32Encoding(schedMonitorID0Off),
		"monitor owner table base": addRaxImm32Encoding(schedMonitorOwnerRef0Off),
		"monitor target table base": addRaxImm32Encoding(
			schedMonitorTargetRef0Off,
		),
		"monitor target high table base": addRaxImm32Encoding(
			schedMonitorTargetHigh0Off,
		),
		"monitor table store":      movMem32RaxPtrEcxEncoding(),
		"monitor count write-back": movMem32RdiDispEaxEncoding(schedMonitorCountOff),
		"monitor local/remote split": append(
			movEaxEsiEncoding(),
			cmpEaxImm32Encoding(actorRefLocalHighSlot)...,
		),
		"remote monitor high mask":        andEaxImm32Encoding(actorRefRemoteHighMask),
		"remote monitor high base":        cmpEaxImm32Encoding(actorRefRemoteHighBase),
		"remote monitor node epoch table": remoteNodeEpochPtrFromEaxToRdiEncoding(),
		"remote monitor generation table": remoteGenerationPtrFromEaxToRdiEncoding(),
	} {
		if !bytes.Contains(monitor, seq) {
			t.Fatalf("__tetra_actor_monitor missing %s sequence % x", label, seq)
		}
	}

	for label, seq := range map[string][]byte{
		"monitor count load":       movEaxFromRdiDispEncoding(schedMonitorCountOff),
		"monitor id table base":    addRaxImm32Encoding(schedMonitorID0Off),
		"monitor owner table base": addRaxImm32Encoding(schedMonitorOwnerRef0Off),
		"monitor target table base": addRaxImm32Encoding(
			schedMonitorTargetRef0Off,
		),
		"monitor target high table base": addRaxImm32Encoding(
			schedMonitorTargetHigh0Off,
		),
		"monitor table store":      movMem32RaxPtrEcxEncoding(),
		"monitor count decrement":  addEaxImm32Encoding(-1),
		"monitor count write-back": movMem32RdiDispEaxEncoding(schedMonitorCountOff),
	} {
		if !bytes.Contains(demonitor, seq) {
			t.Fatalf("__tetra_actor_demonitor missing %s sequence % x", label, seq)
		}
	}
}

func TestLinuxRuntimeActorLinkUsesBidirectionalLinkTable(t *testing.T) {
	obj, err := BuildLinuxX64([]string{"main", "worker"})
	if err != nil {
		t.Fatalf("build linux runtime: %v", err)
	}

	entry, ok := symbolBody(obj, "__tetra_entry")
	if !ok {
		t.Fatalf("linux runtime missing __tetra_entry")
	}
	spawn, ok := symbolBody(obj, "__tetra_actor_spawn")
	if !ok {
		t.Fatalf("linux runtime missing __tetra_actor_spawn")
	}
	link, ok := symbolBody(obj, "__tetra_actor_link")
	if !ok {
		t.Fatalf("linux runtime missing __tetra_actor_link")
	}
	exit, ok := symbolBody(obj, "__tetra_actor_exit")
	if !ok {
		t.Fatalf("linux runtime missing __tetra_actor_exit")
	}

	linkCountInit := movMem32RdiDispImm32Encoding(actorLinkCountOff, 0)
	for name, body := range map[string][]byte{
		"__tetra_entry":       entry,
		"__tetra_actor_spawn": spawn,
	} {
		if !bytes.Contains(body, linkCountInit) {
			t.Fatalf("%s missing actor link count initialization at offset %d", name, actorLinkCountOff)
		}
	}

	for label, seq := range map[string][]byte{
		"link count load":              movEaxFromRdiDispEncoding(actorLinkCountOff),
		"link ref low table base":      addRaxImm32Encoding(actorLinkRef0Off),
		"link ref high table base":     addRaxImm32Encoding(actorLinkHigh0Off),
		"link ref table store":         movMem32RaxPtrEcxEncoding(),
		"link count increment":         addEaxImm32Encoding(1),
		"link count write-back":        movMem32RdiDispEaxEncoding(actorLinkCountOff),
		"local link high-slot compare": cmpEaxImm32Encoding(actorRefLocalHighSlot),
		"remote link high mask":        andEaxImm32Encoding(actorRefRemoteHighMask),
		"remote link high base":        cmpEaxImm32Encoding(actorRefRemoteHighBase),
		"remote link node epoch table": remoteNodeEpochPtrFromEaxToRdiEncoding(),
		"remote link generation table": remoteGenerationPtrFromEaxToRdiEncoding(),
	} {
		if !bytes.Contains(link, seq) {
			t.Fatalf("__tetra_actor_link missing %s sequence % x", label, seq)
		}
	}

	for label, seq := range map[string][]byte{
		"abnormal exit link count scan": movEaxFromRdiDispEncoding(actorLinkCountOff),
		"linked ref high lane scan":     movEaxFromRdiDispEncoding(actorLinkHigh0Off),
		"linked ref local high guard":   cmpEaxImm32Encoding(actorRefLocalHighSlot),
		"linked ref generation load":    movEaxFromRdiDispEncoding(actorGenerationOff),
		"linked trap-exit check":        movEaxFromRdiDispEncoding(actorTrapExitOff),
		"linked exit code propagation":  movMem32RdiDispEaxEncoding(actorExitCodeOff),
		"linked status done":            movMem32RdiDispImm32Encoding(actorStatusOff, statusDone),
	} {
		if !bytes.Contains(exit, seq) {
			t.Fatalf("__tetra_actor_exit missing %s sequence % x", label, seq)
		}
	}
}

func TestLinuxRuntimeActorUnlinkRemovesBidirectionalLinkTable(t *testing.T) {
	obj, err := BuildLinuxX64([]string{"main", "worker"})
	if err != nil {
		t.Fatalf("build linux runtime: %v", err)
	}

	unlink, ok := symbolBody(obj, "__tetra_actor_unlink")
	if !ok {
		t.Fatalf("linux runtime missing __tetra_actor_unlink")
	}

	for label, seq := range map[string][]byte{
		"link count load":                movEaxFromRdiDispEncoding(actorLinkCountOff),
		"link ref low table base":        addRaxImm32Encoding(actorLinkRef0Off),
		"link ref high table base":       addRaxImm32Encoding(actorLinkHigh0Off),
		"link ref table store":           movMem32RaxPtrEcxEncoding(),
		"link count decrement":           addEaxImm32Encoding(-1),
		"link count write-back":          movMem32RdiDispEaxEncoding(actorLinkCountOff),
		"local unlink high-slot compare": cmpEaxImm32Encoding(actorRefLocalHighSlot),
		"remote unlink high mask":        andEaxImm32Encoding(actorRefRemoteHighMask),
		"remote unlink high base":        cmpEaxImm32Encoding(actorRefRemoteHighBase),
		"remote unlink node epoch table": remoteNodeEpochPtrFromEaxToRdiEncoding(),
		"remote unlink generation table": remoteGenerationPtrFromEaxToRdiEncoding(),
	} {
		if !bytes.Contains(unlink, seq) {
			t.Fatalf("__tetra_actor_unlink missing %s sequence % x", label, seq)
		}
	}
}

func TestLinuxRuntimeConstructsV2LocalActorRefs(t *testing.T) {
	obj, err := BuildLinuxX64([]string{"main", "worker"})
	if err != nil {
		t.Fatalf("build linux runtime: %v", err)
	}

	entry, ok := symbolBody(obj, "__tetra_entry")
	if !ok {
		t.Fatalf("linux runtime missing __tetra_entry")
	}
	spawn, ok := symbolBody(obj, "__tetra_actor_spawn")
	if !ok {
		t.Fatalf("linux runtime missing __tetra_actor_spawn")
	}
	self, ok := symbolBody(obj, "__tetra_actor_self")
	if !ok {
		t.Fatalf("linux runtime missing __tetra_actor_self")
	}
	sender, ok := symbolBody(obj, "__tetra_actor_sender")
	if !ok {
		t.Fatalf("linux runtime missing __tetra_actor_sender")
	}

	generationInit := movMem32RdiDispImm32Encoding(actorGenerationOff, actorGenerationInitial)
	for name, body := range map[string][]byte{
		"__tetra_entry":       entry,
		"__tetra_actor_spawn": spawn,
	} {
		if !bytes.Contains(body, generationInit) {
			t.Fatalf("%s missing actor generation initialization at offset %d", name, actorGenerationOff)
		}
	}

	localHigh := movEdxImm32Encoding(actorRefLocalHighSlot)
	generationLoad := movEcxFromRdiDispEncoding(actorGenerationOff)
	slotShift := []byte{0xC1, 0xE0, 0x10}
	slotGenerationJoin := []byte{0x09, 0xC8}
	for name, body := range map[string][]byte{
		"__tetra_actor_spawn":  spawn,
		"__tetra_actor_self":   self,
		"__tetra_actor_sender": sender,
	} {
		if !bytes.Contains(body, generationLoad) {
			t.Fatalf("%s does not load actor generation from offset %d", name, actorGenerationOff)
		}
		if !bytes.Contains(body, slotShift) {
			t.Fatalf("%s does not shift actor slot into the v2 ref low word", name)
		}
		if !bytes.Contains(body, slotGenerationJoin) {
			t.Fatalf("%s does not combine actor slot and generation in the v2 ref low word", name)
		}
		if !bytes.Contains(body, localHigh) {
			t.Fatalf("%s does not return the v2 local actor-ref high slot", name)
		}
	}
}

func TestLinuxRuntimeSpawnReusesReclaimableSlotsWithIncrementedGeneration(t *testing.T) {
	obj, err := BuildLinuxX64([]string{"main", "worker"})
	if err != nil {
		t.Fatalf("build linux runtime: %v", err)
	}
	body, ok := symbolBody(obj, "__tetra_actor_spawn")
	if !ok {
		t.Fatalf("linux runtime missing __tetra_actor_spawn")
	}
	if !containsFragmentsInOrder(
		body,
		movEaxFromRdiDispEncoding(actorStatusOff),
		cmpEaxImm32Encoding(statusReclaimable),
		movEaxFromRdiDispEncoding(actorGenerationOff),
		cmpEaxImm32Encoding(actorGenerationMax),
	) {
		t.Fatalf("__tetra_actor_spawn must gate slot reuse on reclaimable status before generation bump")
	}
	if !bytes.Contains(body, movEdxImm32Encoding(actorRefLocalHighSlot)) {
		t.Fatalf("__tetra_actor_spawn missing reused slot local high ref return")
	}
	generationBump := append([]byte{}, movEaxFromRdiDispEncoding(actorGenerationOff)...)
	generationBump = append(generationBump, addEaxImm32Encoding(1)...)
	generationBump = append(generationBump, movMem32RdiDispEaxEncoding(actorGenerationOff)...)
	if !bytes.Contains(body, generationBump) {
		t.Fatalf("__tetra_actor_spawn missing contiguous generation bump sequence % x", generationBump)
	}
}

func TestLinuxRuntimeSpawnReusedReclaimableSlotsReinitializeReleasedStacks(t *testing.T) {
	if actorStackInitRspOff%8 != 0 {
		t.Fatalf("actorStackInitRspOff=%d must be u64-aligned", actorStackInitRspOff)
	}
	if actorSize < actorStackInitRspOff+8 {
		t.Fatalf("actorSize=%d does not cover stack init rsp offset %d", actorSize, actorStackInitRspOff)
	}
	obj, err := BuildLinuxX64([]string{"main", "worker"})
	if err != nil {
		t.Fatalf("build linux runtime: %v", err)
	}
	entry, ok := symbolBody(obj, "__tetra_entry")
	if !ok {
		t.Fatalf("linux runtime missing __tetra_entry")
	}
	spawn, ok := symbolBody(obj, "__tetra_actor_spawn")
	if !ok {
		t.Fatalf("linux runtime missing __tetra_actor_spawn")
	}
	storeInitRsp := movMem64RdiDispRaxEncoding(actorStackInitRspOff)
	if !bytes.Contains(entry, storeInitRsp) {
		t.Fatalf("__tetra_entry missing actor0 stored initial stack rsp at offset %d", actorStackInitRspOff)
	}
	if !bytes.Contains(spawn, storeInitRsp) {
		t.Fatalf("__tetra_actor_spawn missing new-slot stored initial stack rsp at offset %d", actorStackInitRspOff)
	}
	releasedStackCheck := append([]byte{}, movRaxFromRdiDispEncoding(actorStackInitRspOff)...)
	releasedStackCheck = append(releasedStackCheck, []byte{0x48, 0x85, 0xC0}...)
	if !bytes.Contains(spawn, releasedStackCheck) {
		t.Fatalf(
			"__tetra_actor_spawn missing reused-slot released stack check sequence % x",
			releasedStackCheck,
		)
	}
	if got := bytes.Count(spawn, movEaxImm32Encoding(9)); got < 2 {
		t.Fatalf("__tetra_actor_spawn mmap syscall count = %d, want new-slot and released-reuse stack allocation", got)
	}
}

func TestLinuxRuntimeSendEntrypointsDecodeV2LocalActorRefs(t *testing.T) {
	obj, err := BuildLinuxX64([]string{"main", "worker"})
	if err != nil {
		t.Fatalf("build linux runtime: %v", err)
	}

	wantSequences := map[string][]byte{
		"local high-slot validation": movEaxEsiEncoding(),
		"local high-slot compare":    cmpEaxImm32Encoding(actorRefLocalHighSlot),
		"slot extraction":            []byte{0xC1, 0xE8, 0x10},
		"slot bounds check":          {0x41, 0x3b, 0x47, schedCountOff},
		"generation mask":            andEaxImm32Encoding(0xFFFF),
		"generation load":            movEaxFromRdiDispEncoding(actorGenerationOff),
		"generation compare":         cmpEaxEdxEncoding(),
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
		for label, want := range wantSequences {
			if !bytes.Contains(body, want) {
				t.Fatalf("%s missing v2 actor-ref %s sequence % x", name, label, want)
			}
		}
	}
}

func TestLinuxRuntimeSendEntrypointsRejectStoppingActors(t *testing.T) {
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
		if !containsFragmentsInOrder(
			body,
			movEaxFromRdiDispEncoding(actorStatusOff),
			cmpEaxImm32Encoding(statusDone),
			cmpEaxImm32Encoding(statusReclaimable),
			cmpEaxImm32Encoding(statusStopping),
			movEaxImm32Encoding(0xFFFFFFFC),
		) {
			t.Fatalf("%s must reject reclaimable/stopping actors with the checked done-actor send failure", name)
		}
	}
}

func TestLinuxRuntimeSendEntrypointsRejectCanceledGroupActors(t *testing.T) {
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
		if !containsFragmentsInOrder(
			body,
			movEaxFromRdiDispEncoding(actorTaskGroupOff),
			cmpEaxImm32Encoding(taskGroupCanceled),
			movEaxImm32Encoding(0xFFFFFFFC),
		) {
			t.Fatalf("%s must reject canceled task-group actors with the checked done-actor send failure", name)
		}
	}
}

func TestLinuxRuntimeTaskGroupCloseTreatsReclaimableActorsAsDone(t *testing.T) {
	obj, err := BuildLinuxX64([]string{"main", "worker"})
	if err != nil {
		t.Fatalf("build linux runtime: %v", err)
	}
	body, ok := symbolBody(obj, "__tetra_task_group_close")
	if !ok {
		t.Fatalf("linux runtime missing __tetra_task_group_close")
	}
	if !containsFragmentsInOrder(
		body,
		movEaxFromRdiDispEncoding(actorStatusOff),
		cmpEaxImm32Encoding(statusDone),
		cmpEaxImm32Encoding(statusReclaimable),
	) {
		t.Fatalf("__tetra_task_group_close must treat reclaimable group actors as terminal")
	}
}

func TestLinuxRuntimeSpawnRemoteConstructsV2RemoteActorRefs(t *testing.T) {
	obj, err := BuildLinuxX64([]string{"main", "worker"})
	if err != nil {
		t.Fatalf("build linux runtime: %v", err)
	}
	body, ok := symbolBody(obj, "__tetra_actor_spawn_remote")
	if !ok {
		t.Fatalf("linux runtime missing __tetra_actor_spawn_remote")
	}

	want := map[string][]byte{
		"low-slot generation join": orEaxEcxEncoding(),
		"high-slot node shift":     []byte{0xC1, 0xE2, 0x10},
		"high-slot remote version": orEdxImm32Encoding(actorRefRemoteHighBase),
		"failure high-slot clear":  []byte{0x31, 0xD2},
	}
	for label, seq := range want {
		if !bytes.Contains(body, seq) {
			t.Fatalf("__tetra_actor_spawn_remote missing v2 remote ref %s sequence % x", label, seq)
		}
	}
}

func TestLinuxRuntimeRemoteRefsUseSchedulerRemoteGenerationState(t *testing.T) {
	obj, err := BuildLinuxX64([]string{"main", "worker"})
	if err != nil {
		t.Fatalf("build linux runtime: %v", err)
	}

	spawnRemote, ok := symbolBody(obj, "__tetra_actor_spawn_remote")
	if !ok {
		t.Fatalf("linux runtime missing __tetra_actor_spawn_remote")
	}
	for label, seq := range map[string][]byte{
		"remote generation table pointer": remoteGenerationPtrFromEaxToRdiEncoding(),
		"remote generation ack load":      movEaxRspDispEncoding(actorWireOffsetValue + 8),
		"remote generation table store":   movMem32RdiDispEaxEncoding(0),
		"remote generation ref register":  movEcxEaxEncoding(),
		"low-slot generation join":        orEaxEcxEncoding(),
	} {
		if !bytes.Contains(spawnRemote, seq) {
			t.Fatalf("__tetra_actor_spawn_remote missing %s sequence % x", label, seq)
		}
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
		for label, seq := range map[string][]byte{
			"remote generation table pointer": remoteGenerationPtrFromEaxToRdiEncoding(),
			"remote generation table load":    movEaxFromRdiDispEncoding(0),
			"remote generation compare":       cmpEaxEdxEncoding(),
		} {
			if !bytes.Contains(body, seq) {
				t.Fatalf("%s missing %s sequence % x", name, label, seq)
			}
		}
	}
}

func TestLinuxRuntimeSpawnRemoteUsesSpawnAckSlotAndGeneration(t *testing.T) {
	obj, err := BuildLinuxX64([]string{"main", "worker"})
	if err != nil {
		t.Fatalf("build linux runtime: %v", err)
	}

	body, ok := symbolBody(obj, "__tetra_actor_spawn_remote")
	if !ok {
		t.Fatalf("linux runtime missing __tetra_actor_spawn_remote")
	}

	ackTypeCheck := append([]byte{}, movzxEaxWordRspDispEncoding(actorWireOffsetType)...)
	ackTypeCheck = append(ackTypeCheck, cmpEaxImm32Encoding(4)...)
	if !bytes.Contains(body, ackTypeCheck) {
		t.Fatalf("__tetra_actor_spawn_remote missing SpawnAck type check sequence % x", ackTypeCheck)
	}

	ackStatusCheck := append([]byte{}, movEaxRspDispEncoding(actorWireOffsetStatus)...)
	ackStatusCheck = append(ackStatusCheck, testEaxEaxEncoding()...)
	if !bytes.Contains(body, ackStatusCheck) {
		t.Fatalf("__tetra_actor_spawn_remote missing SpawnAck status check sequence % x", ackStatusCheck)
	}

	ackSlotLoad := movzxEaxWordRspDispEncoding(actorWireOffsetActor)
	if !bytes.Contains(body, ackSlotLoad) {
		t.Fatalf("__tetra_actor_spawn_remote missing SpawnAck actor slot load sequence % x", ackSlotLoad)
	}
	ackGenerationLoad := append([]byte{}, movEaxRspDispEncoding(actorWireOffsetValue+8)...)
	ackGenerationLoad = append(ackGenerationLoad, andEaxImm32Encoding(0xFFFF)...)
	ackGenerationLoad = append(ackGenerationLoad, testEaxEaxEncoding()...)
	if !bytes.Contains(body, ackGenerationLoad) {
		t.Fatalf(
			"__tetra_actor_spawn_remote missing SpawnAck generation validation sequence % x",
			ackGenerationLoad,
		)
	}
	ackNodeEpochLoad := append([]byte{}, movEaxRspDispEncoding(actorWireOffsetValue+4+8)...)
	ackNodeEpochLoad = append(ackNodeEpochLoad, andEaxImm32Encoding(0xFFFF)...)
	ackNodeEpochLoad = append(ackNodeEpochLoad, testEaxEaxEncoding()...)
	if !bytes.Contains(body, ackNodeEpochLoad) {
		t.Fatalf(
			"__tetra_actor_spawn_remote missing SpawnAck node epoch validation sequence % x",
			ackNodeEpochLoad,
		)
	}
	if bytes.Contains(body, movMem32RdiDispImm32Encoding(0, actorGenerationInitial)) {
		t.Fatalf("__tetra_actor_spawn_remote still stores synthetic generation %d", actorGenerationInitial)
	}
}

func TestLinuxRuntimeRemoteRefsUseSchedulerNodeEpochTable(t *testing.T) {
	obj, err := BuildLinuxX64([]string{"main", "worker"})
	if err != nil {
		t.Fatalf("build linux runtime: %v", err)
	}

	nodeConnect, ok := symbolBody(obj, "__tetra_actor_node_connect")
	if !ok {
		t.Fatalf("linux runtime missing __tetra_actor_node_connect")
	}
	ackEpochValidation := append([]byte{}, movEaxRspDispEncoding(0x20+actorWireOffsetValue)...)
	ackEpochValidation = append(ackEpochValidation, andEaxImm32Encoding(0xFFFF)...)
	ackEpochValidation = append(ackEpochValidation, testEaxEaxEncoding()...)
	if !bytes.Contains(nodeConnect, ackEpochValidation) {
		t.Fatalf(
			"__tetra_actor_node_connect missing HelloAck node epoch validation sequence % x",
			ackEpochValidation,
		)
	}
	if !bytes.Contains(nodeConnect, remoteNodeEpochPtrFromEaxToRdiEncoding()) {
		t.Fatalf(
			"__tetra_actor_node_connect missing scheduler node epoch table pointer sequence % x",
			remoteNodeEpochPtrFromEaxToRdiEncoding(),
		)
	}
	if !bytes.Contains(nodeConnect, movMem32RdiDispEaxEncoding(0)) {
		t.Fatalf("__tetra_actor_node_connect missing acknowledged node epoch table store")
	}
	if bytes.Contains(nodeConnect, movMem32RdiDispImm32Encoding(0, actorNodeEpochInitial)) {
		t.Fatalf("__tetra_actor_node_connect still stores synthetic node epoch %d", actorNodeEpochInitial)
	}

	epochLoad := append([]byte{}, remoteNodeEpochPtrFromEaxToRdiEncoding()...)
	epochLoad = append(epochLoad, movEaxFromRdiDispEncoding(0)...)
	spawnRemote, ok := symbolBody(obj, "__tetra_actor_spawn_remote")
	if !ok {
		t.Fatalf("linux runtime missing __tetra_actor_spawn_remote")
	}
	if !bytes.Contains(spawnRemote, epochLoad) {
		t.Fatalf("__tetra_actor_spawn_remote missing scheduler node epoch table load sequence % x", epochLoad)
	}
	if !bytes.Contains(spawnRemote, orEdxEaxEncoding()) {
		t.Fatalf("__tetra_actor_spawn_remote missing remote high-slot epoch join sequence % x", orEdxEaxEncoding())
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
		if !bytes.Contains(body, epochLoad) {
			t.Fatalf("%s missing scheduler node epoch table load sequence % x", name, epochLoad)
		}
	}
}

func TestLinuxRuntimeSendEntrypointsDecodeV2RemoteActorRefs(t *testing.T) {
	obj, err := BuildLinuxX64([]string{"main", "worker"})
	if err != nil {
		t.Fatalf("build linux runtime: %v", err)
	}

	want := map[string][]byte{
		"remote high-slot mask":    andEaxImm32Encoding(0xF8000000),
		"remote high-slot compare": cmpEaxImm32Encoding(actorRefRemoteHighBase),
		"remote epoch mask":        andEaxImm32Encoding(0xFFFF),
		"remote node mask":         andEaxImm32Encoding(0x07FF),
		"legacy wire node mask":    andEaxImm32Encoding(0x07FF0000),
		"legacy remote bit":        orEaxImm32Encoding(0x80000000),
		"legacy handle join":       []byte{0x09, 0xD0},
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
		for label, seq := range want {
			if !bytes.Contains(body, seq) {
				t.Fatalf("%s missing v2 remote actor-ref %s sequence % x", name, label, seq)
			}
		}
	}
}

func TestLinuxRuntimeNetPumpChecksActorWireVersion(t *testing.T) {
	obj, err := BuildLinuxX64([]string{"main", "worker"})
	if err != nil {
		t.Fatalf("build linux runtime: %v", err)
	}
	body, ok := symbolBody(obj, "__tetra_actor_net_pump")
	if !ok {
		t.Fatalf("linux runtime missing __tetra_actor_net_pump")
	}

	want := append([]byte{}, movzxEaxWordRspDispEncoding(actorWireOffsetVer)...)
	want = append(want, cmpEaxImm32Encoding(actorWireVersion)...)
	if !bytes.Contains(body, want) {
		t.Fatalf("__tetra_actor_net_pump missing wire version guard sequence % x", want)
	}
}

func TestLinuxRuntimeActorWaitParksUntilTargetDone(t *testing.T) {
	obj, err := BuildLinuxX64([]string{"main", "worker"})
	if err != nil {
		t.Fatalf("build linux runtime: %v", err)
	}
	body, ok := symbolBody(obj, "__tetra_actor_wait")
	if !ok {
		t.Fatalf("linux runtime missing __tetra_actor_wait")
	}

	want := map[string][]byte{
		"target done check":          cmpEaxImm32Encoding(statusDone),
		"wait target storage":        addRdiImm32Encoding(actorWaitTargetOff),
		"park target slot from r12":  movEaxR12dEncoding(),
		"current actor waiting park": movMem32RdiDispImm32Encoding(actorStatusOff, statusWaiting),
		"yield call":                 []byte{0xE8},
	}
	for label, seq := range want {
		if !bytes.Contains(body, seq) {
			t.Fatalf("__tetra_actor_wait missing blocking wait %s sequence % x", label, seq)
		}
	}
}

func TestLinuxRuntimeActorWaitUntilUsesDeadlineTimeout(t *testing.T) {
	obj, err := BuildLinuxX64([]string{"main", "worker"})
	if err != nil {
		t.Fatalf("build linux runtime: %v", err)
	}
	body, ok := symbolBody(obj, "__tetra_actor_wait_until")
	if !ok {
		t.Fatalf("linux runtime missing __tetra_actor_wait_until")
	}

	want := map[string][]byte{
		"scheduler time load":      movEaxFromRdiDispEncoding(schedTimeMsOff),
		"deadline compare operand": movEcxR13dEncoding(),
		"deadline wake-at storage": movEaxR13dEncoding(),
		"current actor waiting park": movMem32RdiDispImm32Encoding(
			actorStatusOff,
			statusWaiting,
		),
		"yield call": []byte{0xE8},
	}
	for label, seq := range want {
		if !bytes.Contains(body, seq) {
			t.Fatalf("__tetra_actor_wait_until missing timeout %s sequence % x", label, seq)
		}
	}
}

func TestLinuxRuntimeActorWaitResultMapsDoneToPublicLifecycleStatus(t *testing.T) {
	obj, err := BuildLinuxX64([]string{"main", "worker"})
	if err != nil {
		t.Fatalf("build linux runtime: %v", err)
	}
	for _, name := range []string{"__tetra_actor_wait", "__tetra_actor_wait_until"} {
		body, ok := symbolBody(obj, name)
		if !ok {
			t.Fatalf("linux runtime missing %s", name)
		}
		if !containsFragmentsInOrder(
			body,
			movEaxFromRdiDispEncoding(actorExitCodeOff),
			testEaxEaxEncoding(),
			movEdxImm32Encoding(actorLifecycleStatusExitedNormal),
			movEdxImm32Encoding(actorLifecycleStatusExitedError),
		) {
			t.Fatalf("%s must map done wait results to public exited lifecycle statuses", name)
		}
	}
}

func TestLinuxRuntimeActorWaitMarksDoneActorReclaimable(t *testing.T) {
	obj, err := BuildLinuxX64([]string{"main", "worker"})
	if err != nil {
		t.Fatalf("build linux runtime: %v", err)
	}
	for _, name := range []string{"__tetra_actor_wait", "__tetra_actor_wait_until"} {
		body, ok := symbolBody(obj, name)
		if !ok {
			t.Fatalf("linux runtime missing %s", name)
		}
		if !containsFragmentsInOrder(
			body,
			cmpEaxImm32Encoding(statusDone),
			movMem32RdiDispImm32Encoding(actorStatusOff, statusReclaimable),
			movEaxFromRdiDispEncoding(actorExitCodeOff),
			movEdxImm32Encoding(actorLifecycleStatusExitedNormal),
			movEdxImm32Encoding(actorLifecycleStatusExitedError),
		) {
			t.Fatalf("%s must mark done actors reclaimable before returning wait result", name)
		}
	}
}

func TestLinuxRuntimeActorWaitInvalidAndStaleResultsUsePublicDeadStatus(t *testing.T) {
	obj, err := BuildLinuxX64([]string{"main", "worker"})
	if err != nil {
		t.Fatalf("build linux runtime: %v", err)
	}
	for _, name := range []string{"__tetra_actor_wait", "__tetra_actor_wait_until"} {
		body, ok := symbolBody(obj, name)
		if !ok {
			t.Fatalf("linux runtime missing %s", name)
		}
		for label, reason := range map[string]uint32{
			"invalid": 0xFFFFFFFD,
			"stale":   0xFFFFFFFB,
		} {
			if !containsFragmentsInOrder(
				body,
				movEaxImm32Encoding(reason),
				movEdxImm32Encoding(actorLifecycleStatusDead),
			) {
				t.Fatalf("%s must return public dead status for %s wait refs", name, label)
			}
		}
	}
}

func TestLinuxRuntimeInitializesActorByteCounters(t *testing.T) {
	obj, err := BuildLinuxX64([]string{"main", "worker"})
	if err != nil {
		t.Fatalf("build linux runtime: %v", err)
	}

	entry, ok := symbolBody(obj, "__tetra_entry")
	if !ok {
		t.Fatalf("linux runtime missing __tetra_entry")
	}
	spawn, ok := symbolBody(obj, "__tetra_actor_spawn")
	if !ok {
		t.Fatalf("linux runtime missing __tetra_actor_spawn")
	}

	for _, body := range [][]byte{entry, spawn} {
		for _, off := range []int32{
			actorMailboxBytesOff,
			actorMailboxPeakBytesOff,
			actorReclaimedBytesOff,
			actorBytesCopiedOff,
			actorCopyCountOff,
			actorOverBudgetCountOff,
			actorBackpressureEventsOff,
		} {
			if !bytes.Contains(body, movMem64RdiDispRaxEncoding(off)) {
				t.Fatalf("runtime initializer missing zeroed actor counter offset %d", off)
			}
		}
		if !bytes.Contains(body, movMem64RdiDispRaxEncoding(actorByteBudgetOff)) {
			t.Fatalf("runtime initializer missing actor byte budget offset %d", actorByteBudgetOff)
		}
	}
	for _, off := range []int32{
		schedMsgPoolCapacityBytesOff,
		schedMsgPoolLiveBytesOff,
		schedMsgPoolReclaimedBytesOff,
		schedMsgPoolAllocFailuresOff,
	} {
		if !bytes.Contains(entry, movMem64RdiDispRaxEncoding(off)) {
			t.Fatalf("__tetra_entry missing scheduler message-pool counter offset %d", off)
		}
	}
}

func TestLinuxRuntimeObjectExportsActorMemoryTelemetrySnapshot(t *testing.T) {
	obj, err := BuildLinuxX64([]string{"main", "worker"})
	if err != nil {
		t.Fatalf("build linux runtime: %v", err)
	}
	buildruntime.AnnotateRuntimeObjectSignatures(obj)
	if err := buildruntime.ValidateActorTelemetryRuntimeObject(obj); err != nil {
		t.Fatalf("ValidateActorTelemetryRuntimeObject: %v", err)
	}
	for _, sym := range obj.Symbols {
		if sym.Name != "__tetra_actor_memory_snapshot" {
			continue
		}
		if !sym.HasSignature || sym.ParamSlots != 1 || sym.ReturnSlots != 1 {
			t.Fatalf(
				"actor memory snapshot signature = has:%v params:%d returns:%d, want 1 -> 1",
				sym.HasSignature,
				sym.ParamSlots,
				sym.ReturnSlots,
			)
		}
		return
	}
	t.Fatalf("linux runtime missing __tetra_actor_memory_snapshot")
}

func TestLinuxRuntimeObjectExportsActorLifecycleSymbols(t *testing.T) {
	obj, err := BuildLinuxX64([]string{"main", "worker"})
	if err != nil {
		t.Fatalf("build linux runtime: %v", err)
	}
	buildruntime.AnnotateRuntimeObjectSignatures(obj)
	if err := buildruntime.ValidateActorLifecycleRuntimeObject(obj); err != nil {
		t.Fatalf("ValidateActorLifecycleRuntimeObject: %v", err)
	}
}

func TestLinuxRuntimeObjectExportsActorSystemReceiveSymbols(t *testing.T) {
	obj, err := BuildLinuxX64([]string{"main", "worker"})
	if err != nil {
		t.Fatalf("build linux runtime: %v", err)
	}
	for _, name := range []string{
		"__tetra_actor_recv_system_begin",
		"__tetra_actor_recv_system_slot",
		"__tetra_actor_recv_system_count",
	} {
		if _, ok := symbolBody(obj, name); !ok {
			t.Fatalf("linux runtime missing %s", name)
		}
	}
}

func TestLinuxRuntimeActorMemorySnapshotExposesBudgetBackpressureFields(t *testing.T) {
	obj, err := BuildLinuxX64([]string{"main", "worker"})
	if err != nil {
		t.Fatalf("build linux runtime: %v", err)
	}
	body, ok := symbolBody(obj, "__tetra_actor_memory_snapshot")
	if !ok {
		t.Fatalf("linux runtime missing __tetra_actor_memory_snapshot")
	}
	for _, off := range []int32{
		actorMailboxBytesOff,
		actorMailboxPeakBytesOff,
		actorBytesCopiedOff,
		actorByteBudgetOff,
		actorOverBudgetCountOff,
		actorBackpressureEventsOff,
	} {
		if !bytes.Contains(body, movRaxFromR8DispEncoding(off)) {
			t.Fatalf("actor memory snapshot missing load for actor offset %d", off)
		}
	}
}

func TestLinuxRuntimeActorMemorySnapshotRecordsStackDomainFields(t *testing.T) {
	obj, err := BuildLinuxX64([]string{"main", "worker"})
	if err != nil {
		t.Fatalf("build linux runtime: %v", err)
	}
	body, ok := symbolBody(obj, "__tetra_actor_memory_snapshot")
	if !ok {
		t.Fatalf("linux runtime missing __tetra_actor_memory_snapshot")
	}
	if !bytes.Contains(body, []byte{0x48, 0x6B, 0xD1, 104}) {
		t.Fatalf("actor memory snapshot record stride missing stack-aware 104-byte record")
	}
	for label, seq := range map[string][]byte{
		"status load":       movEaxFromRdiDispEncoding(actorStatusOff),
		"done-status check": cmpEaxImm32Encoding(statusDone),
		"stack-size charge": addRaxImm32Encoding(stackSize),
	} {
		if !bytes.Contains(body, seq) {
			t.Fatalf("actor memory snapshot missing %s sequence % x", label, seq)
		}
	}
	for label, off := range map[string]int32{
		"mailbox_current_bytes": 56,
		"mailbox_peak_bytes":    64,
		"stack_live_bytes":      72,
		"stack_reserved_bytes":  80,
		"stack_retained_bytes":  88,
		"stack_released_bytes":  96,
	} {
		if !bytes.Contains(body, movMem64RdxDispRaxEncoding(off)) {
			t.Fatalf("actor memory snapshot missing store for %s at record offset %d", label, off)
		}
	}
}

func TestActorStackCoversTrustedNativeCallMinimum(t *testing.T) {
	const trustedNativeStackMinimum = 128 * 1024
	if stackSize < trustedNativeStackMinimum {
		t.Fatalf("actor stack = %d bytes, want at least %d for trusted native calls", stackSize, trustedNativeStackMinimum)
	}
	if stackSize%4096 != 0 {
		t.Fatalf("actor stack = %d bytes, want page-aligned reservation", stackSize)
	}
}
