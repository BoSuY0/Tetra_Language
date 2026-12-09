package x64core

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"path"
	"strconv"
	"strings"
	"tetra_language/compiler/codegen/backend/x64"
	"tetra_language/compiler/codegen/backend/x64abi"
	"tetra_language/compiler/codegen/backend/x64obj"
)

const (
	runtimeHeapTelemetrySchemaV1 = "tetra.runtime.heap_telemetry.v1"
	runtimeHeapTelemetrySchemaV2 = "tetra.runtime.heap_telemetry.v2"
	runtimeHeapTelemetryTarget   = "linux-x64"
	runtimeHeapTelemetryMethodV1 = "tetra_linux_x64_heap_telemetry_v1"
	runtimeHeapTelemetryMethodV2 = "tetra_linux_x64_heap_telemetry_v2"

	runtimeHeapTelemetryActorSnapshotSymbol = "__tetra_actor_memory_snapshot"
	runtimeHeapTelemetryNumberWidth         = 20
	runtimeHeapTelemetryATFDCWD             = 0xffffff9c
	runtimeHeapTelemetryOpenAt              = 257
	runtimeHeapTelemetryClose               = 3
	runtimeHeapTelemetryOpenFlags           = 0x241
	runtimeHeapTelemetryOpenMode            = 0o644
)

const (
	runtimeHeapTelemetryCurrentOffset int32 = iota * 8
	runtimeHeapTelemetryPeakOffset
	runtimeHeapTelemetryTotalOffset
	runtimeHeapTelemetryCountOffset
	runtimeHeapTelemetryRequestedOffset
	runtimeHeapTelemetryReservedOffset
	runtimeHeapTelemetrySmallPathCountOffset
	runtimeHeapTelemetryDropPayloadOffset
	runtimeHeapTelemetryFreeCountOffset
	runtimeHeapTelemetryReleasedTotalOffset
	runtimeHeapTelemetryOSReleaseAttemptOffset
	runtimeHeapTelemetryOSReleaseSuccessOffset
	runtimeHeapTelemetryOSReleaseSuccessBytesOffset
	runtimeHeapTelemetryPendingReleaseBytesOffset
)

const (
	runtimeHeapTelemetryActorCountOffset = runtimeHeapTelemetryPendingReleaseBytesOffset +
		8
	runtimeHeapTelemetryActorLiveCountOffset            = runtimeHeapTelemetryActorCountOffset + 8
	runtimeHeapTelemetryActorRecord0Offset              = runtimeHeapTelemetryActorLiveCountOffset + 8
	runtimeHeapTelemetryActorRecordSize           int32 = 104
	runtimeHeapTelemetryActorMaxDomains                 = 128
	runtimeHeapTelemetryActorRecordIDOffset             = 0
	runtimeHeapTelemetryActorCurrentOffset              = 8
	runtimeHeapTelemetryActorPeakOffset                 = 16
	runtimeHeapTelemetryActorCopiedOffset               = 24
	runtimeHeapTelemetryActorByteBudgetOffset           = 32
	runtimeHeapTelemetryActorOverBudgetOffset           = 40
	runtimeHeapTelemetryActorBackpressureOffset         = 48
	runtimeHeapTelemetryActorMailboxCurrentOffset       = 56
	runtimeHeapTelemetryActorMailboxPeakOffset          = 64
	runtimeHeapTelemetryActorStackLiveOffset            = 72
	runtimeHeapTelemetryActorStackReservedOffset        = 80
	runtimeHeapTelemetryActorStackRetainedOffset        = 88
	runtimeHeapTelemetryActorStackReleasedOffset        = 96
	runtimeHeapTelemetryHeaderSize                      = runtimeHeapTelemetryActorRecord0Offset +
		runtimeHeapTelemetryActorMaxDomains*
			runtimeHeapTelemetryActorRecordSize
)

type runtimeHeapTelemetryState struct {
	dataIndex int
	layout    runtimeHeapTelemetryLayout
}

type runtimeHeapTelemetryLayout struct {
	pathOffset          int32
	zeroJSONOffset      int32
	zeroJSONLength      uint32
	pathJSONOffset      int32
	pathJSONLength      uint32
	zeroNumbers         runtimeHeapTelemetryNumberOffsets
	pathNumbers         runtimeHeapTelemetryNumberOffsets
	zeroActorJSONOffset int32
	zeroActorJSONLength uint32
	zeroActorNumbers    runtimeHeapTelemetryNumberOffsets
	zeroActorTemplate   runtimeHeapTelemetryActorTemplate
	pathActorJSONOffset int32
	pathActorJSONLength uint32
	pathActorNumbers    runtimeHeapTelemetryNumberOffsets
	pathActorTemplate   runtimeHeapTelemetryActorTemplate
	actorDomains        bool
}

type runtimeHeapTelemetryNumberOffsets struct {
	current          int32
	peak             int32
	total            int32
	count            int32
	requested        int32
	reserved         int32
	domainRequested  int32
	domainReserved   int32
	domainCurrent    int32
	domainPeak       int32
	smallPath        int32
	successfulAlloc  int32
	dropPayload      int32
	payloadLive      int32
	freeCount        int32
	releasedTotal    int32
	osAttempt        int32
	osSuccess        int32
	osSuccessBytes   int32
	actorRecordCount int32
	actorLiveCount   int32
}

func newRuntimeHeapTelemetryNumberOffsets() runtimeHeapTelemetryNumberOffsets {
	return runtimeHeapTelemetryNumberOffsets{
		smallPath:        -1,
		successfulAlloc:  -1,
		dropPayload:      -1,
		payloadLive:      -1,
		freeCount:        -1,
		releasedTotal:    -1,
		osAttempt:        -1,
		osSuccess:        -1,
		osSuccessBytes:   -1,
		actorRecordCount: -1,
		actorLiveCount:   -1,
	}
}

type runtimeHeapTelemetryActorTemplate struct {
	entryOffset  int32
	entryLength  int32
	suffixOffset int32
	suffixLength int32
	numbers      []runtimeHeapTelemetryActorNumberOffsets
}

type runtimeHeapTelemetryActorNumberOffsets struct {
	current            int32
	peak               int32
	bytesCopied        int32
	mailboxCurrent     int32
	mailboxPeak        int32
	stackLive          int32
	stackReserved      int32
	stackRetained      int32
	stackReleased      int32
	byteBudget         int32
	overBudgetCount    int32
	backpressureEvents int32
}

type runtimeHeapTelemetryNumberField struct {
	counterOffset int32
	fieldOffset   int32
}

type runtimeHeapTelemetryFlushFunc func() error

func (f runtimeHeapTelemetryFlushFunc) emit() error {
	if f == nil {
		return nil
	}
	return f()
}

func buildRuntimeHeapTelemetryBlob(
	opt x64.CodegenOptions,
) ([]byte, runtimeHeapTelemetryLayout, error) {
	program := strings.TrimSpace(opt.RuntimeHeapTelemetryProgram)
	if program == "" {
		return nil, runtimeHeapTelemetryLayout{}, fmt.Errorf(
			"runtime heap telemetry program is required",
		)
	}
	dir := strings.TrimSpace(opt.RuntimeHeapTelemetryDir)
	if dir == "" {
		return nil, runtimeHeapTelemetryLayout{}, fmt.Errorf(
			"runtime heap telemetry dir is required",
		)
	}
	sidecarPath := path.Join(strings.ReplaceAll(dir, "\\", "/"), program+".heap.json")

	zeroJSON, zeroNumbers := runtimeHeapTelemetryJSON(
		program,
		false,
		opt.RuntimeHeapTelemetryV2,
	)
	pathJSON, pathNumbers := runtimeHeapTelemetryJSON(
		program,
		true,
		opt.RuntimeHeapTelemetryV2,
	)

	blob := make([]byte, 0, 64+len(sidecarPath)+1+len(zeroJSON)+len(pathJSON))
	blob = append(blob, make([]byte, int(runtimeHeapTelemetryHeaderSize))...)
	layout := runtimeHeapTelemetryLayout{
		pathOffset: int32(len(blob)),
	}
	blob = append(blob, []byte(sidecarPath)...)
	blob = append(blob, 0)

	layout.zeroJSONOffset = int32(len(blob))
	layout.zeroJSONLength = uint32(len(zeroJSON))
	layout.zeroNumbers = zeroNumbers
	blob = append(blob, zeroJSON...)

	layout.pathJSONOffset = int32(len(blob))
	layout.pathJSONLength = uint32(len(pathJSON))
	layout.pathNumbers = pathNumbers
	blob = append(blob, pathJSON...)

	if opt.RuntimeHeapTelemetryActorDomains {
		zeroActorJSON, zeroActorNumbers, zeroActorTemplate := runtimeHeapTelemetryActorJSON(
			program,
			false,
			opt.RuntimeHeapTelemetryV2,
		)
		pathActorJSON, pathActorNumbers, pathActorTemplate := runtimeHeapTelemetryActorJSON(
			program,
			true,
			opt.RuntimeHeapTelemetryV2,
		)

		layout.zeroActorJSONOffset = int32(len(blob))
		layout.zeroActorJSONLength = uint32(len(zeroActorJSON))
		layout.zeroActorNumbers = zeroActorNumbers
		layout.zeroActorTemplate = zeroActorTemplate
		blob = append(blob, zeroActorJSON...)

		layout.pathActorJSONOffset = int32(len(blob))
		layout.pathActorJSONLength = uint32(len(pathActorJSON))
		layout.pathActorNumbers = pathActorNumbers
		layout.pathActorTemplate = pathActorTemplate
		blob = append(blob, pathActorJSON...)
		layout.actorDomains = true
	}

	return blob, layout, nil
}

func runtimeHeapTelemetryJSON(
	program string,
	includePaths bool,
	v2 bool,
) ([]byte, runtimeHeapTelemetryNumberOffsets) {
	var b bytes.Buffer
	numbers := newRuntimeHeapTelemetryNumberOffsets()
	placeholder := strings.Repeat(" ", runtimeHeapTelemetryNumberWidth)

	writeString := func(name string, value string, comma bool) {
		fmt.Fprintf(&b, "  %s: %s", strconv.Quote(name), strconv.Quote(value))
		if comma {
			b.WriteByte(',')
		}
		b.WriteByte('\n')
	}
	writeNumber := func(name string, comma bool) int32 {
		fmt.Fprintf(&b, "  %s: ", strconv.Quote(name))
		off := int32(b.Len())
		b.WriteString(placeholder)
		if comma {
			b.WriteByte(',')
		}
		b.WriteByte('\n')
		return off
	}
	writeIndentedNumber := func(indent string, name string, comma bool) int32 {
		fmt.Fprintf(&b, "%s%s: ", indent, strconv.Quote(name))
		off := int32(b.Len())
		b.WriteString(placeholder)
		if comma {
			b.WriteByte(',')
		}
		b.WriteByte('\n')
		return off
	}

	b.WriteString("{\n")
	schema := runtimeHeapTelemetrySchemaV1
	method := runtimeHeapTelemetryMethodV1
	if v2 {
		schema = runtimeHeapTelemetrySchemaV2
		method = runtimeHeapTelemetryMethodV2
	}
	writeString("schema", schema, true)
	writeString("target", runtimeHeapTelemetryTarget, true)
	writeString("method", method, true)
	writeString("program", program, true)
	numbers.current = writeNumber("heap_current_bytes", true)
	numbers.peak = writeNumber("heap_peak_bytes", true)
	numbers.total = writeNumber("heap_total_alloc_bytes", true)
	numbers.count = writeNumber("heap_allocation_count", true)
	numbers.requested = writeNumber("bytes_requested", true)
	numbers.reserved = writeNumber("bytes_reserved", true)
	if v2 {
		writeString("allocator_mode", "owned_alloc_bytes_linux_mmap_v0", true)
		writeString("allocator_state_scope", "process", true)
		numbers.successfulAlloc = writeNumber("successful_alloc_payload_bytes", true)
		numbers.dropPayload = writeNumber("successful_drop_payload_bytes", true)
		b.WriteString("  \"payload_transfer_current_delta_bytes\": 0,\n")
		numbers.payloadLive = writeNumber("payload_live_current_bytes", true)
		numbers.freeCount = writeNumber("free_count", true)
		b.WriteString("  \"reuse_count\": 0,\n")
		numbers.releasedTotal = writeNumber("released_total_bytes", true)
		numbers.osAttempt = writeNumber("os_release_attempt_count", true)
		numbers.osSuccess = writeNumber("os_release_success_count", true)
		numbers.osSuccessBytes = writeNumber("os_release_success_bytes", true)
		b.WriteString("  \"metric_sources\": {\n")
		b.WriteString("    \"payload_live_current_bytes\": \"runtime_measured\",\n")
		b.WriteString("    \"released_total_bytes\": \"runtime_measured\",\n")
		b.WriteString("    \"successful_alloc_payload_bytes\": \"runtime_measured\",\n")
		b.WriteString("    \"successful_drop_payload_bytes\": \"runtime_measured\",\n")
		b.WriteString("    \"os_release_attempt_count\": \"runtime_measured\",\n")
		b.WriteString("    \"os_release_success_count\": \"runtime_measured\",\n")
		b.WriteString("    \"os_release_success_bytes\": \"runtime_measured\"\n")
		b.WriteString("  },\n")
	}
	b.WriteString("  \"exit_status\": 0,\n")
	if includePaths {
		b.WriteString("  \"allocation_paths\": {\n")
		pathName := "small_heap_make_slice"
		if v2 {
			pathName = "owned_alloc_bytes_linux_mmap"
		}
		numbers.smallPath = writeIndentedNumber("    ", pathName, false)
		b.WriteString("  },\n")
	}
	b.WriteString("  \"domain_bytes\": [\n")
	b.WriteString("    {\n")
	b.WriteString("      \"domain_id\": \"process\",\n")
	b.WriteString("      \"kind\": \"process\",\n")
	numbers.domainRequested = writeIndentedNumber("      ", "requested_bytes", true)
	numbers.domainReserved = writeIndentedNumber("      ", "reserved_bytes", true)
	numbers.domainCurrent = writeIndentedNumber("      ", "current_bytes", true)
	numbers.domainPeak = writeIndentedNumber("      ", "peak_bytes", false)
	b.WriteString("    }\n")
	b.WriteString("  ],\n")
	if v2 {
		b.WriteString(
			("  \"notes\": [\"owned alloc drop telemetry counts runtime payl" +
				"oad bytes and successful linux munmap syscall arguments\"]\n"),
		)
	} else {
		b.WriteString(
			("  \"notes\": [\"bytes_reserved is 0 because this sidecar count" +
				"s Tetra heap allocation requests, not OS mmap reservations\"]" +
				"\n"),
		)
	}
	b.WriteString("}\n")
	return b.Bytes(), numbers
}

func runtimeHeapTelemetryActorJSON(
	program string,
	includePaths bool,
	v2 bool,
) ([]byte, runtimeHeapTelemetryNumberOffsets, runtimeHeapTelemetryActorTemplate) {
	var b bytes.Buffer
	numbers := newRuntimeHeapTelemetryNumberOffsets()
	actorNumbers := make(
		[]runtimeHeapTelemetryActorNumberOffsets,
		runtimeHeapTelemetryActorMaxDomains,
	)
	placeholder := strings.Repeat(" ", runtimeHeapTelemetryNumberWidth)

	writeString := func(name string, value string, comma bool) {
		fmt.Fprintf(&b, "  %s: %s", strconv.Quote(name), strconv.Quote(value))
		if comma {
			b.WriteByte(',')
		}
		b.WriteByte('\n')
	}
	writeNumber := func(name string, comma bool) int32 {
		fmt.Fprintf(&b, "  %s: ", strconv.Quote(name))
		off := int32(b.Len())
		b.WriteString(placeholder)
		if comma {
			b.WriteByte(',')
		}
		b.WriteByte('\n')
		return off
	}
	writeIndentedNumber := func(indent string, name string, comma bool) int32 {
		fmt.Fprintf(&b, "%s%s: ", indent, strconv.Quote(name))
		off := int32(b.Len())
		b.WriteString(placeholder)
		if comma {
			b.WriteByte(',')
		}
		b.WriteByte('\n')
		return off
	}

	b.WriteString("{\n")
	schema := runtimeHeapTelemetrySchemaV1
	method := runtimeHeapTelemetryMethodV1
	if v2 {
		schema = runtimeHeapTelemetrySchemaV2
		method = runtimeHeapTelemetryMethodV2
	}
	writeString("schema", schema, true)
	writeString("target", runtimeHeapTelemetryTarget, true)
	writeString("method", method, true)
	writeString("program", program, true)
	numbers.current = writeNumber("heap_current_bytes", true)
	numbers.peak = writeNumber("heap_peak_bytes", true)
	numbers.total = writeNumber("heap_total_alloc_bytes", true)
	numbers.count = writeNumber("heap_allocation_count", true)
	numbers.requested = writeNumber("bytes_requested", true)
	numbers.reserved = writeNumber("bytes_reserved", true)
	if v2 {
		writeString("allocator_mode", "owned_alloc_bytes_linux_mmap_v0", true)
		writeString("allocator_state_scope", "process", true)
		numbers.successfulAlloc = writeNumber("successful_alloc_payload_bytes", true)
		numbers.dropPayload = writeNumber("successful_drop_payload_bytes", true)
		b.WriteString("  \"payload_transfer_current_delta_bytes\": 0,\n")
		numbers.payloadLive = writeNumber("payload_live_current_bytes", true)
		numbers.freeCount = writeNumber("free_count", true)
		b.WriteString("  \"reuse_count\": 0,\n")
		numbers.releasedTotal = writeNumber("released_total_bytes", true)
		numbers.osAttempt = writeNumber("os_release_attempt_count", true)
		numbers.osSuccess = writeNumber("os_release_success_count", true)
		numbers.osSuccessBytes = writeNumber("os_release_success_bytes", true)
		b.WriteString("  \"metric_sources\": {\n")
		b.WriteString("    \"payload_live_current_bytes\": \"runtime_measured\",\n")
		b.WriteString("    \"released_total_bytes\": \"runtime_measured\",\n")
		b.WriteString("    \"successful_alloc_payload_bytes\": \"runtime_measured\",\n")
		b.WriteString("    \"successful_drop_payload_bytes\": \"runtime_measured\",\n")
		b.WriteString("    \"os_release_attempt_count\": \"runtime_measured\",\n")
		b.WriteString("    \"os_release_success_count\": \"runtime_measured\",\n")
		b.WriteString("    \"os_release_success_bytes\": \"runtime_measured\"\n")
		b.WriteString("  },\n")
	}
	b.WriteString("  \"exit_status\": 0,\n")
	numbers.actorRecordCount = writeNumber("actor_snapshot_record_count", true)
	numbers.actorLiveCount = writeNumber("actor_live_count", true)
	if includePaths {
		b.WriteString("  \"allocation_paths\": {\n")
		pathName := "small_heap_make_slice"
		if v2 {
			pathName = "owned_alloc_bytes_linux_mmap"
		}
		numbers.smallPath = writeIndentedNumber("    ", pathName, false)
		b.WriteString("  },\n")
	}
	b.WriteString("  \"domain_bytes\": [\n")
	b.WriteString("    {\n")
	b.WriteString("      \"domain_id\": \"process\",\n")
	b.WriteString("      \"kind\": \"process\",\n")
	numbers.domainRequested = writeIndentedNumber("      ", "requested_bytes", true)
	numbers.domainReserved = writeIndentedNumber("      ", "reserved_bytes", true)
	numbers.domainCurrent = writeIndentedNumber("      ", "current_bytes", true)
	numbers.domainPeak = writeIndentedNumber("      ", "peak_bytes", false)
	b.WriteString("    }")

	template := runtimeHeapTelemetryActorTemplate{
		entryOffset: int32(b.Len()),
		numbers:     actorNumbers,
	}
	for i := 0; i < runtimeHeapTelemetryActorMaxDomains; i++ {
		entryStart := b.Len()
		b.WriteString(",\n")
		b.WriteString("    {\n")
		fmt.Fprintf(
			&b,
			"      \"domain_id\": %s,\n",
			strconv.Quote(fmt.Sprintf("domain:actor:%03d", i)),
		)
		b.WriteString("      \"kind\": \"actor\",\n")
		actorNumbers[i].current = writeIndentedNumber("      ", "current_bytes", true)
		actorNumbers[i].peak = writeIndentedNumber("      ", "peak_bytes", true)
		actorNumbers[i].bytesCopied = writeIndentedNumber(
			"      ",
			"bytes_copied",
			true,
		)
		actorNumbers[i].mailboxCurrent = writeIndentedNumber(
			"      ",
			"mailbox_current_bytes",
			true,
		)
		actorNumbers[i].mailboxPeak = writeIndentedNumber(
			"      ",
			"mailbox_peak_bytes",
			true,
		)
		actorNumbers[i].stackLive = writeIndentedNumber(
			"      ",
			"stack_live_bytes",
			true,
		)
		actorNumbers[i].stackReserved = writeIndentedNumber(
			"      ",
			"stack_reserved_bytes",
			true,
		)
		actorNumbers[i].stackRetained = writeIndentedNumber(
			"      ",
			"stack_retained_bytes",
			true,
		)
		actorNumbers[i].stackReleased = writeIndentedNumber(
			"      ",
			"stack_released_bytes",
			true,
		)
		actorNumbers[i].byteBudget = writeIndentedNumber("      ", "byte_budget", true)
		actorNumbers[i].overBudgetCount = writeIndentedNumber(
			"      ",
			"over_budget_count",
			true,
		)
		actorNumbers[i].backpressureEvents = writeIndentedNumber(
			"      ",
			"backpressure_events",
			false,
		)
		b.WriteString("    }")
		if i == 0 {
			template.entryLength = int32(b.Len() - entryStart)
		}
	}

	template.suffixOffset = int32(b.Len())
	b.WriteString("\n  ],\n")
	if v2 {
		b.WriteString(
			("  \"notes\": [\"owned alloc drop telemetry counts runtime payl" +
				"oad bytes and successful linux munmap syscall arguments\"]\n"),
		)
	} else {
		b.WriteString(
			("  \"notes\": [\"bytes_reserved is 0 because this sidecar count" +
				"s Tetra heap allocation requests, not OS mmap reservations\"]" +
				"\n"),
		)
	}
	b.WriteString("}\n")
	template.suffixLength = int32(b.Len()) - template.suffixOffset
	template.numbers = actorNumbers
	return b.Bytes(), numbers, template
}

func (o runtimeHeapTelemetryNumberOffsets) fields() []runtimeHeapTelemetryNumberField {
	fields := []runtimeHeapTelemetryNumberField{
		{counterOffset: runtimeHeapTelemetryCurrentOffset, fieldOffset: o.current},
		{counterOffset: runtimeHeapTelemetryPeakOffset, fieldOffset: o.peak},
		{counterOffset: runtimeHeapTelemetryTotalOffset, fieldOffset: o.total},
		{counterOffset: runtimeHeapTelemetryCountOffset, fieldOffset: o.count},
		{counterOffset: runtimeHeapTelemetryRequestedOffset, fieldOffset: o.requested},
		{counterOffset: runtimeHeapTelemetryReservedOffset, fieldOffset: o.reserved},
		{
			counterOffset: runtimeHeapTelemetryRequestedOffset,
			fieldOffset:   o.domainRequested,
		},
		{
			counterOffset: runtimeHeapTelemetryReservedOffset,
			fieldOffset:   o.domainReserved,
		},
		{
			counterOffset: runtimeHeapTelemetryCurrentOffset,
			fieldOffset:   o.domainCurrent,
		},
		{counterOffset: runtimeHeapTelemetryPeakOffset, fieldOffset: o.domainPeak},
	}
	if o.smallPath >= 0 {
		fields = append(fields, runtimeHeapTelemetryNumberField{
			counterOffset: runtimeHeapTelemetrySmallPathCountOffset,
			fieldOffset:   o.smallPath,
		})
	}
	if o.successfulAlloc >= 0 {
		fields = append(fields, runtimeHeapTelemetryNumberField{
			counterOffset: runtimeHeapTelemetryTotalOffset,
			fieldOffset:   o.successfulAlloc,
		})
	}
	if o.dropPayload >= 0 {
		fields = append(fields, runtimeHeapTelemetryNumberField{
			counterOffset: runtimeHeapTelemetryDropPayloadOffset,
			fieldOffset:   o.dropPayload,
		})
	}
	if o.payloadLive >= 0 {
		fields = append(fields, runtimeHeapTelemetryNumberField{
			counterOffset: runtimeHeapTelemetryCurrentOffset,
			fieldOffset:   o.payloadLive,
		})
	}
	if o.freeCount >= 0 {
		fields = append(fields, runtimeHeapTelemetryNumberField{
			counterOffset: runtimeHeapTelemetryFreeCountOffset,
			fieldOffset:   o.freeCount,
		})
	}
	if o.releasedTotal >= 0 {
		fields = append(fields, runtimeHeapTelemetryNumberField{
			counterOffset: runtimeHeapTelemetryReleasedTotalOffset,
			fieldOffset:   o.releasedTotal,
		})
	}
	if o.osAttempt >= 0 {
		fields = append(fields, runtimeHeapTelemetryNumberField{
			counterOffset: runtimeHeapTelemetryOSReleaseAttemptOffset,
			fieldOffset:   o.osAttempt,
		})
	}
	if o.osSuccess >= 0 {
		fields = append(fields, runtimeHeapTelemetryNumberField{
			counterOffset: runtimeHeapTelemetryOSReleaseSuccessOffset,
			fieldOffset:   o.osSuccess,
		})
	}
	if o.osSuccessBytes >= 0 {
		fields = append(fields, runtimeHeapTelemetryNumberField{
			counterOffset: runtimeHeapTelemetryOSReleaseSuccessBytesOffset,
			fieldOffset:   o.osSuccessBytes,
		})
	}
	if o.actorRecordCount >= 0 {
		fields = append(fields, runtimeHeapTelemetryNumberField{
			counterOffset: runtimeHeapTelemetryActorCountOffset,
			fieldOffset:   o.actorRecordCount,
		})
	}
	if o.actorLiveCount >= 0 {
		fields = append(fields, runtimeHeapTelemetryNumberField{
			counterOffset: runtimeHeapTelemetryActorLiveCountOffset,
			fieldOffset:   o.actorLiveCount,
		})
	}
	return fields
}

func emitRuntimeHeapTelemetryRecordAllocation(
	e *x64.Emitter,
	leaPatches *[]x64obj.LeaPatch,
	state *runtimeHeapTelemetryState,
) error {
	if state == nil {
		return nil
	}
	if leaPatches == nil {
		return fmt.Errorf("runtime heap telemetry: missing data patches")
	}
	e.PushRax()
	e.PushRdi()
	e.PushRdx()
	e.PushR8()
	e.PushRsi()

	emitRuntimeHeapTelemetryLoadBase(e, leaPatches, state)
	e.MovRdiRdx()

	e.MovRaxFromRdiDisp(runtimeHeapTelemetryCurrentOffset)
	e.AddRaxRsi()
	e.MovMem64RdiDispRax(runtimeHeapTelemetryCurrentOffset)
	e.MovRdxFromRdiDisp(runtimeHeapTelemetryPeakOffset)
	e.CmpRdxRax()
	keepPeakAt := e.JaeRel32()
	e.MovMem64RdiDispRax(runtimeHeapTelemetryPeakOffset)
	keepPeakOff := len(e.Buf)
	if err := x64.PatchRel32(e.Buf, keepPeakAt, keepPeakOff); err != nil {
		return err
	}

	e.MovRaxFromRdiDisp(runtimeHeapTelemetryTotalOffset)
	e.AddRaxRsi()
	e.MovMem64RdiDispRax(runtimeHeapTelemetryTotalOffset)
	e.MovRaxFromRdiDisp(runtimeHeapTelemetryRequestedOffset)
	e.AddRaxRsi()
	e.MovMem64RdiDispRax(runtimeHeapTelemetryRequestedOffset)
	e.MovRaxFromRdiDisp(runtimeHeapTelemetryCountOffset)
	e.AddRaxImm32(1)
	e.MovMem64RdiDispRax(runtimeHeapTelemetryCountOffset)
	e.MovRaxFromRdiDisp(runtimeHeapTelemetrySmallPathCountOffset)
	e.AddRaxImm32(1)
	e.MovMem64RdiDispRax(runtimeHeapTelemetrySmallPathCountOffset)

	e.PopRsi()
	e.PopR8()
	e.PopRdx()
	e.PopRdi()
	e.PopRax()
	return nil
}

func emitRuntimeHeapTelemetryRecordAllocBytesAllocation(
	e *x64.Emitter,
	leaPatches *[]x64obj.LeaPatch,
	state *runtimeHeapTelemetryState,
) error {
	if state == nil {
		return nil
	}
	e.PushRax()
	e.PushRdi()
	e.MovRaxFromRspDisp(16)
	e.MovEdxFromRaxDisp(-8)
	e.MovRsiRdx()
	e.MovR8Rdx()
	e.AddR8Imm32(8)
	e.PopRdi()
	e.PopRax()
	if err := emitRuntimeHeapTelemetryRecordAllocation(e, leaPatches, state); err != nil {
		return err
	}
	return emitRuntimeHeapTelemetryAddCounter(
		e,
		leaPatches,
		state,
		runtimeHeapTelemetryReservedOffset,
		runtimeHeapTelemetryPendingValueR8,
	)
}

type runtimeHeapTelemetryPendingValue int

const (
	runtimeHeapTelemetryPendingValueOne runtimeHeapTelemetryPendingValue = iota
	runtimeHeapTelemetryPendingValueR8
)

func emitRuntimeHeapTelemetryRecordReleaseAttempt(
	e *x64.Emitter,
	leaPatches *[]x64obj.LeaPatch,
	state *runtimeHeapTelemetryState,
) error {
	if state == nil {
		return nil
	}
	if leaPatches == nil {
		return fmt.Errorf("runtime heap telemetry: missing data patches")
	}
	e.PushRax()
	e.PushRdi()
	e.PushRdx()
	e.PushRsi()
	e.PushR8()

	e.MovRaxFromRspDisp(40)
	e.MovEdxFromRaxDisp(-8)
	e.MovRsiRdx()
	e.MovR8Rdx()
	e.AddR8Imm32(8)

	emitRuntimeHeapTelemetryLoadBase(e, leaPatches, state)
	e.MovRdiRdx()
	e.MovRaxFromRdiDisp(runtimeHeapTelemetryCurrentOffset)
	e.MovRdiRsi()
	e.SubRaxRdi()
	e.MovRdiRdx()
	e.MovMem64RdiDispRax(runtimeHeapTelemetryCurrentOffset)

	if err := emitRuntimeHeapTelemetryAddCounterWithBase(
		e,
		runtimeHeapTelemetryDropPayloadOffset,
		runtimeHeapTelemetryPendingValueRsi,
	); err != nil {
		return err
	}
	if err := emitRuntimeHeapTelemetryAddCounterWithBase(
		e,
		runtimeHeapTelemetryFreeCountOffset,
		runtimeHeapTelemetryPendingValueOne,
	); err != nil {
		return err
	}
	if err := emitRuntimeHeapTelemetryAddCounterWithBase(
		e,
		runtimeHeapTelemetryOSReleaseAttemptOffset,
		runtimeHeapTelemetryPendingValueOne,
	); err != nil {
		return err
	}
	e.MovMem64RdiDispR8(runtimeHeapTelemetryPendingReleaseBytesOffset)

	e.PopR8()
	e.PopRsi()
	e.PopRdx()
	e.PopRdi()
	e.PopRax()
	return nil
}

const runtimeHeapTelemetryPendingValueRsi runtimeHeapTelemetryPendingValue = 2

func emitRuntimeHeapTelemetryRecordReleaseSuccess(
	e *x64.Emitter,
	leaPatches *[]x64obj.LeaPatch,
	state *runtimeHeapTelemetryState,
) error {
	if state == nil {
		return nil
	}
	if leaPatches == nil {
		return fmt.Errorf("runtime heap telemetry: missing data patches")
	}
	e.TestRaxRax()
	skipAt := e.JnzRel32()
	e.PushRax()
	e.PushRdi()
	e.PushRdx()
	e.PushR8()

	emitRuntimeHeapTelemetryLoadBase(e, leaPatches, state)
	e.MovRdiRdx()
	e.MovR8FromRdiDisp(runtimeHeapTelemetryPendingReleaseBytesOffset)
	if err := emitRuntimeHeapTelemetryAddCounterWithBase(
		e,
		runtimeHeapTelemetryReleasedTotalOffset,
		runtimeHeapTelemetryPendingValueR8,
	); err != nil {
		return err
	}
	if err := emitRuntimeHeapTelemetryAddCounterWithBase(
		e,
		runtimeHeapTelemetryOSReleaseSuccessOffset,
		runtimeHeapTelemetryPendingValueOne,
	); err != nil {
		return err
	}
	if err := emitRuntimeHeapTelemetryAddCounterWithBase(
		e,
		runtimeHeapTelemetryOSReleaseSuccessBytesOffset,
		runtimeHeapTelemetryPendingValueR8,
	); err != nil {
		return err
	}

	e.PopR8()
	e.PopRdx()
	e.PopRdi()
	e.PopRax()
	skipOff := len(e.Buf)
	return x64.PatchRel32(e.Buf, skipAt, skipOff)
}

func emitRuntimeHeapTelemetryAddCounter(
	e *x64.Emitter,
	leaPatches *[]x64obj.LeaPatch,
	state *runtimeHeapTelemetryState,
	counterOffset int32,
	value runtimeHeapTelemetryPendingValue,
) error {
	if leaPatches == nil {
		return fmt.Errorf("runtime heap telemetry: missing data patches")
	}
	emitRuntimeHeapTelemetryLoadBase(e, leaPatches, state)
	e.MovRdiRdx()
	return emitRuntimeHeapTelemetryAddCounterWithBase(e, counterOffset, value)
}

func emitRuntimeHeapTelemetryAddCounterWithBase(
	e *x64.Emitter,
	counterOffset int32,
	value runtimeHeapTelemetryPendingValue,
) error {
	e.MovRaxFromRdiDisp(counterOffset)
	switch value {
	case runtimeHeapTelemetryPendingValueOne:
		e.AddRaxImm32(1)
	case runtimeHeapTelemetryPendingValueR8:
		e.MovRdxR8()
		e.AddRaxRdx()
	case runtimeHeapTelemetryPendingValueRsi:
		e.AddRaxRsi()
	default:
		return fmt.Errorf("runtime heap telemetry: unsupported pending value %d", value)
	}
	e.MovMem64RdiDispRax(counterOffset)
	return nil
}

func emitRuntimeHeapTelemetryFlush(
	e *x64.Emitter,
	abi x64abi.ABI,
	leaPatches *[]x64obj.LeaPatch,
	callPatches *[]x64obj.CallPatch,
	state *runtimeHeapTelemetryState,
) error {
	if state == nil {
		return nil
	}
	if leaPatches == nil {
		return fmt.Errorf("runtime heap telemetry: missing data patches")
	}
	sysv, ok := abi.(*x64abi.SysVUnix)
	if !ok || sysv.SysExit != 60 || sysv.SysWrite != 1 {
		return fmt.Errorf("runtime heap telemetry requires linux-x64 SysV ABI")
	}

	e.PushRax()
	if state.layout.actorDomains {
		if err := emitRuntimeHeapTelemetryCaptureActors(e, leaPatches, callPatches, state); err != nil {
			return err
		}
		if err := emitRuntimeHeapTelemetryFillTemplate(
			e,
			leaPatches,
			state,
			state.layout.zeroActorJSONOffset,
			state.layout.zeroActorNumbers,
		); err != nil {
			return err
		}
		if err := emitRuntimeHeapTelemetryFillActorTemplate(
			e,
			leaPatches,
			state,
			state.layout.zeroActorJSONOffset,
			state.layout.zeroActorTemplate,
		); err != nil {
			return err
		}
		if err := emitRuntimeHeapTelemetryFillTemplate(
			e,
			leaPatches,
			state,
			state.layout.pathActorJSONOffset,
			state.layout.pathActorNumbers,
		); err != nil {
			return err
		}
		if err := emitRuntimeHeapTelemetryFillActorTemplate(
			e,
			leaPatches,
			state,
			state.layout.pathActorJSONOffset,
			state.layout.pathActorTemplate,
		); err != nil {
			return err
		}
	} else {
		if err := emitRuntimeHeapTelemetryFillTemplate(
			e,
			leaPatches,
			state,
			state.layout.zeroJSONOffset,
			state.layout.zeroNumbers,
		); err != nil {
			return err
		}
		if err := emitRuntimeHeapTelemetryFillTemplate(
			e,
			leaPatches,
			state,
			state.layout.pathJSONOffset,
			state.layout.pathNumbers,
		); err != nil {
			return err
		}
	}

	emitRuntimeHeapTelemetryLoadBase(e, leaPatches, state)
	e.MovRdiRdx()
	e.MovRaxFromRdiDisp(runtimeHeapTelemetryCountOffset)
	e.TestRaxRax()
	useZeroAt := e.JzRel32()

	emitRuntimeHeapTelemetryLoadBase(e, leaPatches, state)
	if state.layout.actorDomains {
		e.AddRdxImm32(state.layout.pathActorJSONOffset)
	} else {
		e.AddRdxImm32(state.layout.pathJSONOffset)
	}
	e.MovR8Rdx()
	if state.layout.actorDomains {
		emitRuntimeHeapTelemetryActorJSONLength(
			e,
			leaPatches,
			state,
			state.layout.pathActorTemplate,
		)
	} else {
		e.MovR9dImm32(state.layout.pathJSONLength)
	}
	selectedAt := e.JmpRel32()

	zeroOff := len(e.Buf)
	emitRuntimeHeapTelemetryLoadBase(e, leaPatches, state)
	if state.layout.actorDomains {
		e.AddRdxImm32(state.layout.zeroActorJSONOffset)
	} else {
		e.AddRdxImm32(state.layout.zeroJSONOffset)
	}
	e.MovR8Rdx()
	if state.layout.actorDomains {
		emitRuntimeHeapTelemetryActorJSONLength(
			e,
			leaPatches,
			state,
			state.layout.zeroActorTemplate,
		)
	} else {
		e.MovR9dImm32(state.layout.zeroJSONLength)
	}

	selectedOff := len(e.Buf)
	if err := x64.PatchRel32(e.Buf, useZeroAt, zeroOff); err != nil {
		return err
	}
	if err := x64.PatchRel32(e.Buf, selectedAt, selectedOff); err != nil {
		return err
	}

	emitRuntimeHeapTelemetryLoadBase(e, leaPatches, state)
	e.AddRdxImm32(state.layout.pathOffset)
	e.MovRsiRdx()
	e.MovEdiImm32(runtimeHeapTelemetryATFDCWD)
	e.MovEdxImm32(runtimeHeapTelemetryOpenFlags)
	e.MovR10dImm32(runtimeHeapTelemetryOpenMode)
	e.MovEaxImm32(runtimeHeapTelemetryOpenAt)
	e.Syscall()
	e.CmpRaxImm32(-4095)
	openFailedAt := e.JaeRel32()

	e.PushRax()
	e.MovRdiRax()
	e.MovRsiR8()
	e.MovRdxR9()
	e.MovEaxImm32(sysv.SysWrite)
	e.Syscall()
	e.PopRdi()
	e.MovEaxImm32(runtimeHeapTelemetryClose)
	e.Syscall()

	doneOff := len(e.Buf)
	if err := x64.PatchRel32(e.Buf, openFailedAt, doneOff); err != nil {
		return err
	}
	e.PopRax()
	return nil
}

func emitRuntimeHeapTelemetryFillTemplate(
	e *x64.Emitter,
	leaPatches *[]x64obj.LeaPatch,
	state *runtimeHeapTelemetryState,
	jsonOffset int32,
	numbers runtimeHeapTelemetryNumberOffsets,
) error {
	for _, field := range numbers.fields() {
		emitRuntimeHeapTelemetryLoadBase(e, leaPatches, state)
		e.MovRdiRdx()
		e.MovRaxFromRdiDisp(field.counterOffset)
		e.AddRdiImm32(jsonOffset + field.fieldOffset)
		if err := emitRuntimeHeapTelemetryWriteDecimal(e); err != nil {
			return err
		}
	}
	return nil
}

func emitRuntimeHeapTelemetryCaptureActors(
	e *x64.Emitter,
	leaPatches *[]x64obj.LeaPatch,
	callPatches *[]x64obj.CallPatch,
	state *runtimeHeapTelemetryState,
) error {
	if callPatches == nil {
		return fmt.Errorf("runtime heap telemetry: missing call patches")
	}
	emitRuntimeHeapTelemetryLoadBase(e, leaPatches, state)
	e.MovRdiRdx()
	e.AddRdiImm32(runtimeHeapTelemetryActorRecord0Offset)
	at := e.CallRel32()
	*callPatches = append(
		*callPatches,
		x64obj.CallPatch{At: at, Name: runtimeHeapTelemetryActorSnapshotSymbol},
	)

	e.PushRdx()
	emitRuntimeHeapTelemetryLoadBase(e, leaPatches, state)
	e.MovRdiRdx()
	e.MovMem64RdiDispRax(runtimeHeapTelemetryActorCountOffset)
	e.PopRdx()
	e.MovMem64RdiDispRdx(runtimeHeapTelemetryActorLiveCountOffset)
	return nil
}

func emitRuntimeHeapTelemetryFillActorTemplate(
	e *x64.Emitter,
	leaPatches *[]x64obj.LeaPatch,
	state *runtimeHeapTelemetryState,
	jsonOffset int32,
	template runtimeHeapTelemetryActorTemplate,
) error {
	for i, numbers := range template.numbers {
		recordOffset := runtimeHeapTelemetryActorRecord0Offset + int32(
			i,
		)*runtimeHeapTelemetryActorRecordSize
		fields := []runtimeHeapTelemetryNumberField{
			{
				counterOffset: recordOffset + runtimeHeapTelemetryActorCurrentOffset,
				fieldOffset:   numbers.current,
			},
			{
				counterOffset: recordOffset + runtimeHeapTelemetryActorPeakOffset,
				fieldOffset:   numbers.peak,
			},
			{
				counterOffset: recordOffset + runtimeHeapTelemetryActorCopiedOffset,
				fieldOffset:   numbers.bytesCopied,
			},
			{
				counterOffset: recordOffset + runtimeHeapTelemetryActorMailboxCurrentOffset,
				fieldOffset:   numbers.mailboxCurrent,
			},
			{
				counterOffset: recordOffset + runtimeHeapTelemetryActorMailboxPeakOffset,
				fieldOffset:   numbers.mailboxPeak,
			},
			{
				counterOffset: recordOffset + runtimeHeapTelemetryActorStackLiveOffset,
				fieldOffset:   numbers.stackLive,
			},
			{
				counterOffset: recordOffset + runtimeHeapTelemetryActorStackReservedOffset,
				fieldOffset:   numbers.stackReserved,
			},
			{
				counterOffset: recordOffset + runtimeHeapTelemetryActorStackRetainedOffset,
				fieldOffset:   numbers.stackRetained,
			},
			{
				counterOffset: recordOffset + runtimeHeapTelemetryActorStackReleasedOffset,
				fieldOffset:   numbers.stackReleased,
			},
			{
				counterOffset: recordOffset + runtimeHeapTelemetryActorByteBudgetOffset,
				fieldOffset:   numbers.byteBudget,
			},
			{
				counterOffset: recordOffset + runtimeHeapTelemetryActorOverBudgetOffset,
				fieldOffset:   numbers.overBudgetCount,
			},
			{
				counterOffset: recordOffset + runtimeHeapTelemetryActorBackpressureOffset,
				fieldOffset:   numbers.backpressureEvents,
			},
		}
		for _, field := range fields {
			emitRuntimeHeapTelemetryLoadBase(e, leaPatches, state)
			e.MovRdiRdx()
			e.MovRaxFromRdiDisp(field.counterOffset)
			e.AddRdiImm32(jsonOffset + field.fieldOffset)
			if err := emitRuntimeHeapTelemetryWriteDecimal(e); err != nil {
				return err
			}
		}
	}
	return emitRuntimeHeapTelemetryMoveActorSuffix(
		e,
		leaPatches,
		state,
		jsonOffset,
		template,
	)
}

func emitRuntimeHeapTelemetryMoveActorSuffix(
	e *x64.Emitter,
	leaPatches *[]x64obj.LeaPatch,
	state *runtimeHeapTelemetryState,
	jsonOffset int32,
	template runtimeHeapTelemetryActorTemplate,
) error {
	emitRuntimeHeapTelemetryLoadBase(e, leaPatches, state)
	e.MovRdiRdx()
	e.MovRaxFromRdiDisp(runtimeHeapTelemetryActorCountOffset)
	emitImulRaxImm32(e, template.entryLength)
	e.MovRdiRdx()
	e.AddRdiImm32(jsonOffset + template.entryOffset)
	emitAddRdiRax(e)
	e.MovRsiRdx()
	e.AddRsiImm32(jsonOffset + template.suffixOffset)

	e.XorEcxEcx()
	loopOff := len(e.Buf)
	e.CmpRcxImm32(template.suffixLength)
	doneAt := e.JaeRel32()
	e.MovzxEaxBytePtrRsiRcx()
	e.MovMem8RdiRcxPtrAl()
	e.AddEcxImm8(1)
	againAt := e.JmpRel32()
	if err := x64.PatchRel32(e.Buf, againAt, loopOff); err != nil {
		return err
	}
	doneOff := len(e.Buf)
	return x64.PatchRel32(e.Buf, doneAt, doneOff)
}

func emitRuntimeHeapTelemetryActorJSONLength(
	e *x64.Emitter,
	leaPatches *[]x64obj.LeaPatch,
	state *runtimeHeapTelemetryState,
	template runtimeHeapTelemetryActorTemplate,
) {
	emitRuntimeHeapTelemetryLoadBase(e, leaPatches, state)
	e.MovRdiRdx()
	e.MovRaxFromRdiDisp(runtimeHeapTelemetryActorCountOffset)
	emitImulRaxImm32(e, template.entryLength)
	e.AddRaxImm32(template.entryOffset + template.suffixLength)
	e.MovR9Rax()
}

func emitImulRaxImm32(e *x64.Emitter, imm int32) {
	e.Emit(0x48, 0x69, 0xC0)
	var buf [4]byte
	binary.LittleEndian.PutUint32(buf[:], uint32(imm))
	e.Emit(buf[:]...)
}

func emitAddRdiRax(e *x64.Emitter) {
	e.Emit(0x48, 0x01, 0xC7)
}

func emitRuntimeHeapTelemetryLoadBase(
	e *x64.Emitter,
	leaPatches *[]x64obj.LeaPatch,
	state *runtimeHeapTelemetryState,
) {
	leaPos := e.LeaRdxRipDisp()
	*leaPatches = append(
		*leaPatches,
		x64obj.LeaPatch{At: leaPos, DataIndex: state.dataIndex, Mutable: true},
	)
}

func emitRuntimeHeapTelemetryWriteDecimal(e *x64.Emitter) error {
	e.MovEcxImm32(runtimeHeapTelemetryNumberWidth)
	fillOff := len(e.Buf)
	e.MovMem8RdiRcxMinus1Imm8(' ')
	e.DecEcx()
	e.TestEcxEcx()
	fillAgainAt := e.JnzRel32()
	if err := x64.PatchRel32(e.Buf, fillAgainAt, fillOff); err != nil {
		return err
	}

	e.MovEcxImm32(runtimeHeapTelemetryNumberWidth)
	e.MovR9dImm32(10)
	e.TestRaxRax()
	nonZeroAt := e.JnzRel32()
	e.MovEdxImm32('0')
	e.MovMem8RdiDispDl(runtimeHeapTelemetryNumberWidth - 1)
	doneAt := e.JmpRel32()

	loopOff := len(e.Buf)
	if err := x64.PatchRel32(e.Buf, nonZeroAt, loopOff); err != nil {
		return err
	}
	e.XorEdxEdx()
	e.DivR9()
	e.AddDlImm8('0')
	e.DecEcx()
	e.MovMem8RdiRcxDl()
	e.TestRaxRax()
	loopAgainAt := e.JnzRel32()
	if err := x64.PatchRel32(e.Buf, loopAgainAt, loopOff); err != nil {
		return err
	}

	doneOff := len(e.Buf)
	return x64.PatchRel32(e.Buf, doneAt, doneOff)
}
