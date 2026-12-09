package trustedunits

import (
	"encoding/binary"
	"fmt"
	"strconv"
	"strings"
	"testing"
	"tetra_language/compiler/runtime/runtimeabi"
)

func actorLifecycleWitnessProbeELFV3(t *testing.T, mutation string, wantLive bool) []byte {
	t.Helper()
	coldLive := strings.HasPrefix(mutation, "cold-live:")
	coldSite := 1
	if coldLive {
		parts := strings.SplitN(strings.TrimPrefix(mutation, "cold-live:"), ":", 2)
		if len(parts) != 2 {
			t.Fatal("cold fixture selector absent")
		}
		var err error
		coldSite, err = strconv.Atoi(parts[0])
		if err != nil || coldSite < 1 || coldSite > 13 {
			t.Fatal("cold fixture site outside fixed inventory")
		}
		mutation = parts[1]
	}
	deadline := strings.HasPrefix(mutation, "deadline-")
	if deadline {
		mutation = strings.TrimPrefix(mutation, "deadline-")
	}
	attachedBind := strings.HasPrefix(mutation, "attached-bind-")
	if attachedBind {
		mutation = strings.TrimPrefix(mutation, "attached-bind-")
	}
	attached := (coldLive || deadline || attachedBind || mutation == "capture-attached-main") &&
		mutation != "preattach"
	const codeAddress = uint64(0x401000)
	const dataAddress = uint64(0x600000)
	const authorityAddress = dataAddress + 0x1000
	candidate, err := BuildActorLifecycleWitnessNativeCandidateV3()
	if err != nil {
		t.Fatal(err)
	}
	unit, err := candidate.SourceUnitV3()
	if err != nil {
		t.Fatal(err)
	}
	const kernelOffset = 0x4000
	tlsOffset := (kernelOffset + runtimeabi.KernelRuntimeGlobalBytesV1 + 4095) &^ 4095
	dataBytes := 0x4000
	if attached {
		dataBytes = tlsOffset + 4096
	}
	cloneOuterOffset, captureOffset := tlsOffset+4096, tlsOffset+8192
	if coldLive {
		dataBytes = captureOffset + 4096
	}
	data := make([]byte, dataBytes)
	kernelAddress, tlsAddress := dataAddress+kernelOffset, dataAddress+uint64(tlsOffset)
	bindingOffset := kernelOffset + runtimeabi.KernelRuntimeGlobalWorkerBindingArenaOffsetV1
	localOffset := kernelOffset + runtimeabi.KernelRuntimeGlobalWorkerLocalArenaOffsetV1
	bindingAddress, localAddress := dataAddress+uint64(bindingOffset), dataAddress+uint64(localOffset)
	cloneOffset := cloneOuterOffset + 192
	cloneAddress, captureAddress := dataAddress+uint64(cloneOffset), dataAddress+uint64(captureOffset)
	copy(data, unit.Object.Data)
	put64 := func(offset int, value uint64) { binary.LittleEndian.PutUint64(data[offset:], value) }
	put64(0, 2)
	put64(8, runtimeTrustedMemrtControlActiveV1)
	put64(16, 1)
	binary.LittleEndian.PutUint32(data[28:], RuntimeTrustedProfileKernelCombinedV1)
	put64(32, 1)
	put64(48, 0x0000000100000001)
	put64(56, 0x12345678)
	put64(0x1000, runtimeTrustedMemrtControlActiveV1)
	put64(0x1000+32, 1)
	put64(0x1000+40, 1)
	data[512] = 1
	if attached {
		put32 := func(at int, value uint32) { binary.LittleEndian.PutUint32(data[at:], value) }
		put64(kernelOffset+144, 15)
		for _, field := range []struct {
			at    int
			value uint32
		}{
			{bindingOffset, 1}, {bindingOffset + 4, 192}, {bindingOffset + 8, 4}, {bindingOffset + 12, 1},
			{localOffset + 76, 1}, {localOffset + 80, 192},
		} {
			put32(field.at, field.value)
		}
		for _, field := range []struct {
			at    int
			value uint64
		}{
			{bindingOffset + 24, 1}, {bindingOffset + 32, 1}, {
				bindingOffset + 40,
				tlsAddress,
			}, {bindingOffset + 48, 0x12340001},
			{bindingOffset + 56, localAddress}, {
				bindingOffset + 64,
				0x0000000100000001,
			}, {bindingOffset + 176, 0x100000009},
			{localOffset, localAddress}, {localOffset + 8, kernelAddress}, {
				localOffset + 16,
				bindingAddress,
			}, {localOffset + 24, 1},
			{localOffset + 56, 0x12340001}, {localOffset + 88, 0x0000000100000001},
			{tlsOffset, tlsAddress}, {tlsOffset + 8, 0x12340001}, {tlsOffset + 16, 1}, {
				tlsOffset + 24,
				0x0000000100000001,
			},
			{tlsOffset + 32, localAddress}, {tlsOffset + 368, 0x100000009},
		} {
			put64(field.at, field.value)
		}
		for _, field := range []struct {
			name  string
			at    int
			value uint64
			width int
		}{
			{"tls-self", tlsOffset, tlsAddress + 8, 8}, {"tls-id", tlsOffset + 16, 2, 8},
			{
				"tls-domain",
				tlsOffset + 24,
				0x0000000100000002,
				8,
			}, {"tls-local", tlsOffset + 32, localAddress + 64, 8},
			{"tls-allocator", tlsOffset + 8, 0, 8}, {"tls-route", tlsOffset + 368, 0, 8},
			{"opaque-memory-control", tlsOffset + 56, ^uint64(0), 8}, {"kernel-state", kernelOffset, 2, 4},
			{"binding-schema", bindingOffset, 2, 4}, {"binding-bytes", bindingOffset + 4, 128, 4},
			{"binding-state", bindingOffset + 8, 3, 4}, {"binding-kind", bindingOffset + 12, 2, 4},
			{"binding-id", bindingOffset + 24, 2, 8}, {
				"binding-kernel-upper",
				bindingOffset + 32,
				1 | (1 << 32),
				8,
			},
			{"binding-tls", bindingOffset + 40, tlsAddress + 512, 8}, {
				"binding-local",
				bindingOffset + 56,
				localAddress + 64,
				8,
			},
			{
				"binding-domain",
				bindingOffset + 64,
				0x0000000100000002,
				8,
			}, {"binding-allocator", bindingOffset + 48, 0x12340002, 8},
			{
				"binding-route",
				bindingOffset + 176,
				0x10000000a,
				8,
			}, {"local-self", localOffset, localAddress + 64, 8},
			{"local-global", localOffset + 8, kernelAddress + 64, 8}, {
				"local-binding",
				localOffset + 16,
				bindingAddress + 64,
				8,
			},
			{"local-id", localOffset + 24, 2, 8}, {"local-schema", localOffset + 76, 2, 4}, {
				"local-bytes",
				localOffset + 80,
				128,
				4,
			},
			{
				"local-domain",
				localOffset + 88,
				0x0000000100000002,
				8,
			}, {"local-allocator", localOffset + 56, 0x12340002, 8},
		} {
			if mutation == field.name {
				if field.width == 4 {
					put32(field.at, uint32(field.value))
				} else {
					put64(field.at, field.value)
				}
			}
		}
	}
	if coldLive {
		const shadow = uint64(0x100000000)
		const runtimeGeneration = uint64(0x0000030000000009)
		put64(kernelOffset+48, shadow)
		put64(kernelOffset+56, 8192)
		put64(kernelOffset+64, 1)
		put64(bindingOffset+72, 1)
		for i := captureOffset + 128; i < captureOffset+896; i++ {
			data[i] = 0xa5
		}
		for _, field := range []struct {
			at    int
			value uint64
		}{
			{captureOffset, 2}, {captureOffset + 8, 1}, {captureOffset + 16, kernelAddress},
			{
				captureOffset + 24,
				bindingAddress,
			}, {captureOffset + 32, localAddress}, {captureOffset + 40, dataAddress},
			{
				captureOffset + 48,
				runtimeTrustedMemrtControlActiveV1,
			}, {captureOffset + 56, 1}, {captureOffset + 64, 1},
			{
				captureOffset + 72,
				runtimeGeneration,
			}, {captureOffset + 80, 0x100000001}, {captureOffset + 88, 0x12345678},
			{captureOffset + 96, shadow}, {captureOffset + 104, 1}, {captureOffset + 112, 1},
			{cloneOuterOffset, 1}, {cloneOuterOffset + 8, runtimeGeneration},
			{
				cloneOuterOffset + 16,
				actorLifecycleDeadlineLiveActivationV3,
			}, {cloneOuterOffset + 24, actorLifecycleDeadlineLiveContextV3},
			{cloneOuterOffset + 32, shadow + 4096}, {cloneOuterOffset + 128, 2},
			{
				cloneOuterOffset + 136,
				actorLifecycleDeadlineLiveActivationV3,
			}, {cloneOuterOffset + 144, actorLifecycleDeadlineLiveContextV3},
			{
				cloneOuterOffset + 152,
				runtimeGeneration,
			}, {cloneOuterOffset + 160, captureAddress}, {cloneOuterOffset + 168, shadow + 4096},
		} {
			put64(field.at, field.value)
		}
		if coldSite != 1 {
			put64(cloneOffset, 3)
			put64(cloneOffset+48, 2)
			put64(cloneOffset+160, uint64(64)<<32|1)
			put64(cloneOffset+168, uint64(64)<<32|2)
			put64(cloneOffset+176, actorLifecycleDeadlineLiveActivationV3)
			put64(cloneOffset+184, shadow+4096)
			put64(cloneOffset+192, actorLifecycleDeadlineLiveContextV3)
			if coldSite >= 10 {
				put64(cloneOuterOffset, 6)
				put64(cloneOffset, 5)
				put64(cloneOffset+56, 2)
				put64(cloneOuterOffset+896, 2)
				put64(cloneOuterOffset+904, runtimeGeneration)
				put64(cloneOuterOffset+912, actorLifecycleDeadlineLiveActivationV3)
				put64(cloneOuterOffset+920, actorLifecycleDeadlineLiveContextV3)
			} else if coldSite >= 8 {
				put64(cloneOuterOffset, 5)
			} else if coldSite >= 6 {
				put64(cloneOuterOffset, 2)
			}
		}
		if mutation == "clone-virgin-poison" {
			for i := cloneOffset; i < cloneOffset+512; i++ {
				data[i] = 0xa5
			}
		}
		if mutation == "current-root-upper" {
			put64(16, 0x100000009)
			put64(0x1000+40, 0x100000009)
			put64(captureOffset+56, 0x100000009)
		}
		for _, field := range []struct {
			name  string
			at    int
			value uint64
		}{
			{"capture-phase-bound", captureOffset, 4}, {
				"capture-authority",
				captureOffset + 48,
				runtimeTrustedMemrtControlActiveV1 ^ (1 << 32),
			},
			{"capture-root", captureOffset + 56, 1 | (1 << 32)}, {
				"capture-witness",
				captureOffset + 40,
				dataAddress + 64,
			},
			{"capture-main-local", captureOffset + 32, localAddress + 64}, {
				"runtime-generation-upper",
				captureOffset + 72,
				runtimeGeneration ^ (1 << 32),
			},
			{
				"issuer-activation-upper",
				cloneOuterOffset + 136,
				actorLifecycleDeadlineLiveActivationV3 ^ (1 << 32),
			},
			{
				"issuer-context-upper",
				cloneOuterOffset + 144,
				actorLifecycleDeadlineLiveContextV3 ^ (1 << 32),
			},
			{
				"issuer-capture",
				cloneOuterOffset + 160,
				captureAddress + 64,
			}, {"issuer-row", cloneOuterOffset + 168, shadow + 8192},
			{
				"issuer-publication",
				cloneOuterOffset + 128,
				1,
			}, {"clone-armed", cloneOffset, 2}, {"clone-joined", cloneOffset, 5},
			{"clone-running", cloneOffset, 3}, {
				"clone-proof",
				cloneOffset + 48,
				1,
			}, {"clone-exit", cloneOffset + 56, 2},
			{
				"thread-activation-upper",
				cloneOffset + 176,
				actorLifecycleDeadlineLiveActivationV3 ^ (1 << 32),
			},
			{"thread-context-upper", cloneOffset + 192, actorLifecycleDeadlineLiveContextV3 ^ (1 << 32)},
			{"thread-row", cloneOffset + 184, shadow + 8192}, {"thread-tls", cloneOffset + 200, tlsAddress},
			{"drain-generation-upper", cloneOuterOffset + 904, runtimeGeneration ^ (1 << 32)},
			{"source-claiming", cloneOuterOffset, 1}, {"source-reader", cloneOuterOffset, 4},
		} {
			if mutation == field.name {
				put64(field.at, field.value)
			}
		}
	}
	e := runtimeTrustedGateEmitterV1{labels: make(map[string]int)}
	x := runtimeTrustedSHA256X64EmitterV1{gate: &e}
	x.groupImm32(true, 4, runtimeTrustedX64RSPV1, ^uint32(63))
	x.sub64Imm32(runtimeTrustedX64RSPV1, 1152)
	x.mov64(runtimeTrustedX64R12V1, runtimeTrustedX64RSPV1)
	x.xor32(runtimeTrustedX64R15V1, runtimeTrustedX64R15V1)
	appendRuntimeTrustedMov64ImmV1(x, runtimeTrustedX64R13V1, dataAddress)
	x.mov32Imm(runtimeTrustedX64RAXV1, 39)
	e.code = append(e.code, 0x0f, 0x05)
	x.store64(runtimeTrustedX64R12V1, 48, runtimeTrustedX64RAXV1)
	x.store32(runtimeTrustedX64R13V1, 24, runtimeTrustedX64RAXV1)
	x.store32(runtimeTrustedX64R13V1, 0x1000+28, runtimeTrustedX64RAXV1)
	if coldLive {
		// Actual PID feeds the fixture identity. A distinct invented clone TID
		// below is byte-test input only, never a genuine clone/join receipt.
		x.mov64(runtimeTrustedX64RDXV1, runtimeTrustedX64RAXV1)
		x.rex(true, 0, 0, runtimeTrustedX64RDXV1)
		e.code = append(e.code, 0xc1, 0xe2, 32)
		x.rex(true, runtimeTrustedX64RDXV1, 0, runtimeTrustedX64RAXV1)
		e.code = append(e.code, 0x09, 0xd0)
		x.store64(runtimeTrustedX64R13V1, captureOffset+120, runtimeTrustedX64RAXV1)
		x.store64(runtimeTrustedX64R13V1, cloneOuterOffset+176, runtimeTrustedX64RAXV1)
		if mutation == "issuer-pid" {
			x.add64Imm32(runtimeTrustedX64RAXV1, 1)
			x.store64(runtimeTrustedX64R13V1, cloneOuterOffset+176, runtimeTrustedX64RAXV1)
		}
		if coldSite != 1 {
			x.load32(runtimeTrustedX64RAXV1, runtimeTrustedX64R13V1, 24)
			if mutation != "clone-main-tid" {
				x.add64Imm32(runtimeTrustedX64RAXV1, 1)
			}
			x.store64(runtimeTrustedX64R13V1, cloneOffset+8, runtimeTrustedX64RAXV1)
			for _, at := range []int{16, 24, 28} {
				x.store32(runtimeTrustedX64R13V1, cloneOffset+at, runtimeTrustedX64RAXV1)
			}
			if coldSite < 10 || mutation == "joined-child-tid" {
				x.store32(runtimeTrustedX64R13V1, cloneOffset+20, runtimeTrustedX64RAXV1)
			}
			if mutation == "joined-bound-tid" {
				x.add64Imm32(runtimeTrustedX64RAXV1, 1)
				x.store32(runtimeTrustedX64R13V1, cloneOffset+24, runtimeTrustedX64RAXV1)
			}
		}
	}
	if mutation == "main-tid" {
		x.add32Imm32(runtimeTrustedX64RAXV1, 1)
		x.store32(runtimeTrustedX64R13V1, 24, runtimeTrustedX64RAXV1)
	}
	if mutation == "frame-pid" {
		x.add64Imm32(runtimeTrustedX64RAXV1, 1)
		x.store64(runtimeTrustedX64R12V1, 48, runtimeTrustedX64RAXV1)
	}
	x.store64(runtimeTrustedX64R13V1, 40, runtimeTrustedX64R12V1)
	if coldLive {
		appendRuntimeTrustedMov64ImmV1(x, runtimeTrustedX64RAXV1, 1)
		x.store64(runtimeTrustedX64R13V1, 40, runtimeTrustedX64RAXV1)
	}
	if mutation == "retained-frame" {
		x.lea64(runtimeTrustedX64RAXV1, runtimeTrustedX64R12V1, 64)
		x.store64(runtimeTrustedX64R13V1, 40, runtimeTrustedX64RAXV1)
	}
	appendRuntimeTrustedMov64ImmV1(x, runtimeTrustedX64RAXV1, 0x0000000100000001)
	x.store64(runtimeTrustedX64R12V1, 0, runtimeTrustedX64RAXV1)
	appendRuntimeTrustedMov64ImmV1(x, runtimeTrustedX64RAXV1, 0x12345678)
	x.store64(runtimeTrustedX64R12V1, 8, runtimeTrustedX64RAXV1)
	if attached {
		// These TLS and Kernel rows are injected guard fixtures. Setting actual
		// FS here does not invoke Memory attach or prove its private ACTIVE state.
		for _, field := range []struct {
			at    int
			value uint64
		}{
			{40, tlsAddress}, {
				128,
				bindingAddress,
			}, {136, localAddress}, {144, kernelAddress}, {568, kernelAddress},
		} {
			value := field.value
			switch {
			case field.at == 40 && mutation == "frame-tls":
				value += 512
			case field.at == 568 && mutation == "frame-global":
				value += 64
			case field.at == 128 && mutation == "bootstrap-binding":
				value += 64
			case field.at == 136 && mutation == "bootstrap-local":
				value += 64
			case field.at == 144 && mutation == "bootstrap-global":
				value += 64
			}
			appendRuntimeTrustedMov64ImmV1(x, runtimeTrustedX64RAXV1, value)
			x.store64(runtimeTrustedX64R12V1, field.at, runtimeTrustedX64RAXV1)
		}
		appendRuntimeTrustedMov64ImmV1(x, runtimeTrustedX64R15V1, localAddress)
		if mutation == "r15-zero" {
			x.xor32(runtimeTrustedX64R15V1, runtimeTrustedX64R15V1)
		}
		if mutation == "r15-wrong" {
			x.add64Imm32(runtimeTrustedX64R15V1, 64)
		}
		x.mov32Imm(runtimeTrustedX64RAXV1, 158)
		x.mov32Imm(runtimeTrustedX64RDIV1, 0x1002) // Isolated fixture ARCH_SET_FS.
		fsAddress := tlsAddress
		if mutation == "fs-zero" {
			fsAddress = 0
		}
		appendRuntimeTrustedMov64ImmV1(x, runtimeTrustedX64RSIV1, fsAddress)
		e.code = append(e.code, 0x0f, 0x05)
		appendRuntimeTrustedTest64V1(x, runtimeTrustedX64RAXV1)
		e.jne("probe_failure")
	}
	enter := strings.HasPrefix(mutation, "enter-")
	if !enter {
		e.jmp("after_entry_edge")
	}
	x.mov32Imm(runtimeTrustedX64RDIV1, 1)
	x.mov64(runtimeTrustedX64RSIV1, runtimeTrustedX64R12V1)
	e.call("unit_entry")
	entryReturn := len(e.code)
	e.label("after_entry_edge")
	useBind := mutation == "bind-live" || mutation == "bind-unbound"
	if coldLive {
		// No retained frame authority enters the cold live accessor.
		appendRuntimeTrustedMov64ImmV1(x, runtimeTrustedX64R12V1, 1)
		e.call(fmt.Sprintf("cold_live_call_%02d", coldSite))
	} else if deadline {
		e.call("deadline_coordinator")
	} else if attachedBind {
		e.call("kernel_attached_bind")
	} else if useBind {
		e.call("kernel_bind")
	} else {
		e.call("kernel_capture")
	}
	if wantLive {
		appendRuntimeTrustedMov64ImmV1(x, runtimeTrustedX64RDXV1, dataAddress)
		appendRuntimeTrustedCmp64V1(x, runtimeTrustedX64RAXV1, runtimeTrustedX64RDXV1)
		e.jne("probe_failure")
	} else {
		appendRuntimeTrustedTest64V1(x, runtimeTrustedX64RAXV1)
		e.jne("probe_failure")
	}
	x.mov32Imm(runtimeTrustedX64RAXV1, 1)
	x.mov32Imm(runtimeTrustedX64RDIV1, 1)
	appendRuntimeTrustedMov64ImmV1(x, runtimeTrustedX64RSIV1, dataAddress+512)
	x.mov32Imm(runtimeTrustedX64RDXV1, 1)
	e.code = append(e.code, 0x0f, 0x05)
	x.mov32Imm(runtimeTrustedX64RAXV1, 231)
	x.xor32(runtimeTrustedX64RDIV1, runtimeTrustedX64RDIV1)
	e.code = append(e.code, 0x0f, 0x05, 0x0f, 0x0b)
	var captureReturn, bindReturn int
	for _, kind := range []string{"capture", "bind"} {
		e.label("kernel_" + kind)
		actorLifecycleWitnessSaveV3(x)
		scratch := 32
		if mutation == "caller-frame-delta" {
			scratch = 24
		}
		x.sub64Imm32(runtimeTrustedX64RSPV1, scratch)
		x.lea64(runtimeTrustedX64R12V1, runtimeTrustedX64RSPV1, 48+scratch)
		if mutation == "caller-r12" {
			x.add64Imm32(runtimeTrustedX64R12V1, 64)
		}
		if mutation == "wrong-e8-target" {
			e.call("foreign_getter_edge")
		} else {
			e.call("unit_getter")
		}
		if kind == "capture" {
			captureReturn = len(e.code)
		} else {
			bindReturn = len(e.code)
		}
		x.add64Imm32(runtimeTrustedX64RSPV1, scratch)
		actorLifecycleWitnessRestoreReturnV3(x)
	}
	var attachedBindReturn int
	var coldReturns [actorLifecycleDeadlineLiveContinuationCountV3]int
	if coldLive {
		for site := 1; site <= 13; site++ {
			e.label(fmt.Sprintf("cold_live_call_%02d", site))
			if mutation == "wrong-e8-target" && site == coldSite {
				e.call("foreign_cold_getter_edge")
			} else {
				e.call("unit_cold_getter")
			}
			coldReturns[site-1] = len(e.code)
			e.code = append(e.code, 0xc3)
		}
		e.label("foreign_cold_getter_edge")
		e.jmp("unit_cold_getter")
	}
	if attachedBind {
		e.label("kernel_attached_bind")
		actorLifecycleWitnessSaveV3(x)
		scratch := 32
		if mutation == "caller-frame-delta" {
			scratch = 24
		}
		x.sub64Imm32(runtimeTrustedX64RSPV1, scratch)
		// R12 is preserved from the independent actual retained entry frame.
		if mutation == "caller-r12" {
			x.add64Imm32(runtimeTrustedX64R12V1, 64)
		}
		if mutation == "wrong-e8-target" {
			e.call("foreign_attached_getter_edge")
		} else {
			e.call("unit_attached_getter")
		}
		attachedBindReturn = len(e.code)
		x.add64Imm32(runtimeTrustedX64RSPV1, scratch)
		actorLifecycleWitnessRestoreReturnV3(x)
		e.label("foreign_attached_getter_edge")
		e.jmp("unit_attached_getter")
	}

	var deadlineReturn int
	if deadline {
		e.label("deadline_coordinator")
		actorLifecycleWitnessSaveV3(x)
		if mutation == "parent-frame-delta" {
			x.sub64Imm32(runtimeTrustedX64RSPV1, 8)
		}
		e.call("deadline_start")
		if mutation == "parent-frame-delta" {
			x.add64Imm32(runtimeTrustedX64RSPV1, 8)
		}
		actorLifecycleWitnessRestoreReturnV3(x)
		e.label("deadline_start")
		actorLifecycleWitnessSaveV3(x)
		e.call("deadline_owner")
		actorLifecycleWitnessRestoreReturnV3(x)
		e.label("deadline_owner")
		actorLifecycleWitnessSaveV3(x)
		ownerScratch := 32
		if mutation == "caller-frame-delta" {
			ownerScratch = 24
		}
		x.sub64Imm32(runtimeTrustedX64RSPV1, ownerScratch)
		// Preserve the actual retained R12 from _start, independently of the
		// nested stack depth. The getter derives RSP+184 and compares it.
		if mutation == "caller-r12" {
			x.add64Imm32(runtimeTrustedX64R12V1, 64)
		}
		if mutation == "wrong-e8-target" {
			e.call("foreign_deadline_getter_edge")
		} else {
			e.call("unit_deadline_getter")
		}
		deadlineReturn = len(e.code)
		x.add64Imm32(runtimeTrustedX64RSPV1, ownerScratch)
		actorLifecycleWitnessRestoreReturnV3(x)
		e.label("foreign_deadline_getter_edge")
		e.jmp("unit_deadline_getter")
	}
	e.label("foreign_getter_edge")
	e.jmp("unit_getter")
	e.label("probe_failure")
	x.mov32Imm(runtimeTrustedX64RAXV1, 231)
	x.mov32Imm(runtimeTrustedX64RDIV1, 113)
	e.code = append(e.code, 0x0f, 0x05, 0x0f, 0x0b)
	for len(e.code)%16 != 0 {
		e.code = append(e.code, 0x90)
	}
	unitOffset := len(e.code)
	e.label("unit_entry")
	e.labels["unit_getter"] = unitOffset + int(candidate.getterOffset)
	e.labels["unit_attached_getter"] = unitOffset + int(candidate.attachedBindGetterOffset)
	e.labels["unit_deadline_getter"] = unitOffset + int(candidate.deadlineGetterOffset)
	e.labels["unit_cold_getter"] = unitOffset + int(candidate.deadlineLiveGetterOffset)
	e.code = append(e.code, unit.Object.Code...)
	if err := e.patch(); err != nil {
		t.Fatal(err)
	}
	patch := func(at int, target uint64) {
		delta := int64(target) - int64(codeAddress+uint64(at+4))
		if at < 0 || at+4 > len(e.code) || delta < -1<<31 || delta > 1<<31-1 {
			t.Fatal("native witness probe rel32 out of range")
		}
		binary.LittleEndian.PutUint32(e.code[at:], uint32(int32(delta)))
	}
	for _, relocation := range unit.Object.Relocs {
		switch relocation.Name {
		case ActorLifecycleWitnessDataSymbolV3:
			patch(unitOffset+int(relocation.At), dataAddress)
		case actorLifecycleWitnessDiagnosticSymbolV3:
			patch(unitOffset+int(relocation.At), dataAddress+128)
		case "__rtm_memrt_provider_entry_v1":
			patch(unitOffset+int(relocation.At), codeAddress+uint64(e.labels["probe_failure"]))
		default:
			t.Fatalf("unexpected isolated probe ordinary target %s", relocation.Name)
		}
	}
	for _, site := range unit.Sites {
		target := uint64(0)
		switch site.TargetKind {
		case 1:
			target = dataAddress + 0x2000 + site.TargetOffset
		case 3:
			target = authorityAddress + site.TargetOffset
		case 4:
			target = dataAddress + 0x3000 + site.TargetOffset
		case 7:
			target = codeAddress + uint64(e.labels["probe_failure"])
		default:
			t.Fatalf("unexpected isolated probe privileged target %d", site.TargetKind)
		}
		patch(unitOffset+int(site.PatchOffset), target)
	}
	entryAddress := codeAddress + uint64(entryReturn)
	put64(64, entryAddress)
	binary.LittleEndian.PutUint64(e.code[unitOffset+int(candidate.enterImmediate):], entryAddress)
	binary.LittleEndian.PutUint64(
		e.code[unitOffset+int(candidate.captureImmediate):],
		codeAddress+uint64(captureReturn),
	)
	binary.LittleEndian.PutUint64(
		e.code[unitOffset+int(candidate.bindImmediate):],
		codeAddress+uint64(bindReturn),
	)
	if coldLive {
		// These are isolated fixture bindings. A real plan derives its13 rows
		// from the complete authenticated owner object and Code origins.
		binary.LittleEndian.PutUint64(e.code[unitOffset+int(candidate.bindImmediate):], 0)
		for i, row := range candidate.deadlineLiveContinuations {
			binary.LittleEndian.PutUint64(
				e.code[unitOffset+int(row.ImmediateOffset):],
				codeAddress+uint64(coldReturns[i]),
			)
		}
		binary.LittleEndian.PutUint64(
			e.code[unitOffset+int(candidate.attachedGlobalImmediate):],
			kernelAddress,
		)
		binary.LittleEndian.PutUint64(
			e.code[unitOffset+int(candidate.deadlineLiveCloneImmediate):],
			cloneAddress,
		)
		binary.LittleEndian.PutUint64(
			e.code[unitOffset+int(candidate.deadlineLiveCaptureImmediate):],
			captureAddress,
		)
		clearGate := func(at uint32) { binary.LittleEndian.PutUint64(e.code[unitOffset+int(at):], 0) }
		for i, row := range candidate.deadlineLiveContinuations {
			if mutation == fmt.Sprintf("unbound-%d", i+1) || mutation == "all-unbound" {
				clearGate(row.ImmediateOffset)
			}
		}
		for _, gate := range []struct {
			name string
			at   uint32
		}{
			{"global-unbound", candidate.attachedGlobalImmediate}, {
				"clone-unbound",
				candidate.deadlineLiveCloneImmediate,
			},
			{
				"capture-unbound",
				candidate.deadlineLiveCaptureImmediate,
			}, {"entry-unbound", candidate.enterImmediate},
		} {
			if mutation == gate.name || mutation == "all-unbound" {
				clearGate(gate.at)
			}
		}
		if mutation == "wrong-caller" {
			binary.LittleEndian.PutUint64(
				e.code[unitOffset+int(candidate.deadlineLiveContinuations[coldSite-1].ImmediateOffset):],
				codeAddress+uint64(coldReturns[coldSite-1])+1,
			)
		}
		if mutation == "duplicate-origin" {
			binary.LittleEndian.PutUint64(
				e.code[unitOffset+int(candidate.deadlineLiveContinuations[1].ImmediateOffset):],
				codeAddress+uint64(coldReturns[coldSite-1]),
			)
		}
		if mutation == "clone-underflow" {
			binary.LittleEndian.PutUint64(e.code[unitOffset+int(candidate.deadlineLiveCloneImmediate):], 64)
		}
		if mutation == "clone-alias-witness" {
			binary.LittleEndian.PutUint64(
				e.code[unitOffset+int(candidate.deadlineLiveCloneImmediate):],
				dataAddress+192,
			)
		}
		if mutation == "capture-alias-clone" {
			binary.LittleEndian.PutUint64(
				e.code[unitOffset+int(candidate.deadlineLiveCaptureImmediate):],
				cloneAddress,
			)
		}
	}
	if deadline || attachedBind {
		originAt, originReturn := candidate.attachedBindImmediate, attachedBindReturn
		if deadline {
			originAt, originReturn = candidate.deadlineImmediate, deadlineReturn
		}
		binary.LittleEndian.PutUint64(e.code[unitOffset+int(originAt):], codeAddress+uint64(originReturn))
		binary.LittleEndian.PutUint64(
			e.code[unitOffset+int(candidate.attachedGlobalImmediate):],
			kernelAddress,
		)
		if mutation == "unbound" || mutation == "all-unbound" || mutation == "only-global-bound" {
			binary.LittleEndian.PutUint64(e.code[unitOffset+int(originAt):], 0)
		}
		if mutation == "global-unbound" || mutation == "all-unbound" || mutation == "only-origin-bound" {
			binary.LittleEndian.PutUint64(e.code[unitOffset+int(candidate.attachedGlobalImmediate):], 0)
		}
		if mutation == "global-wrong" {
			binary.LittleEndian.PutUint64(
				e.code[unitOffset+int(candidate.attachedGlobalImmediate):],
				kernelAddress+64,
			)
		}
		if mutation == "existing-getters-unbound" || mutation == "all-unbound" {
			binary.LittleEndian.PutUint64(e.code[unitOffset+int(candidate.captureImmediate):], 0)
			binary.LittleEndian.PutUint64(e.code[unitOffset+int(candidate.bindImmediate):], 0)
		}
		if mutation == "entry-unbound" {
			binary.LittleEndian.PutUint64(e.code[unitOffset+int(candidate.enterImmediate):], 0)
		}
		if mutation == "wrong-caller" {
			binary.LittleEndian.PutUint64(
				e.code[unitOffset+int(originAt):],
				codeAddress+uint64(originReturn)+1,
			)
		}
	}
	switch mutation {
	case "publication":
		put64(0, 1)
	case "authority-claiming":
		put64(0x1000, runtimeTrustedMemrtControlClaimingV1)
	case "authority-quiescing":
		put64(0x1000, runtimeTrustedMemrtControlQuiescingV1)
	case "control-full-generation":
		put64(8, runtimeTrustedMemrtControlActiveV1^(1<<48))
	case "root-generation":
		put64(16, 2)
	case "root-generation-upper":
		put64(16, 1|(1<<32))
	case "profile":
		binary.LittleEndian.PutUint32(data[28:], 1)
	case "kernel-handle":
		put64(32, 2)
	case "process-domain":
		put64(48, 0x0000000100000002)
	case "process-authority":
		put64(56, 0x12345679)
	case "entry-continuation":
		put64(64, entryAddress+1)
	case "reserved-first":
		put64(72, 1)
	case "reserved-last":
		put64(120, 1)
	case "capture-unbound":
		binary.LittleEndian.PutUint64(e.code[unitOffset+int(candidate.captureImmediate):], 0)
	case "bind-unbound":
		binary.LittleEndian.PutUint64(e.code[unitOffset+int(candidate.bindImmediate):], 0)
	case "all-unbound":
		binary.LittleEndian.PutUint64(e.code[unitOffset+int(candidate.captureImmediate):], 0)
		binary.LittleEndian.PutUint64(e.code[unitOffset+int(candidate.bindImmediate):], 0)
	case "wrong-caller":
		binary.LittleEndian.PutUint64(
			e.code[unitOffset+int(candidate.captureImmediate):],
			codeAddress+uint64(captureReturn)+1,
		)
	case "enter-unbound":
		binary.LittleEndian.PutUint64(e.code[unitOffset+int(candidate.enterImmediate):], 0)
	}
	const codeFileOffset = 0x1000
	dataFileOffset := (codeFileOffset + len(e.code) + 0xfff) &^ 0xfff
	image := make([]byte, dataFileOffset+len(data))
	copy(image[codeFileOffset:], e.code)
	copy(image[dataFileOffset:], data)
	copy(image[:16], []byte{0x7f, 'E', 'L', 'F', 2, 1, 1})
	binary.LittleEndian.PutUint16(image[16:], 2)
	binary.LittleEndian.PutUint16(image[18:], 62)
	binary.LittleEndian.PutUint32(image[20:], 1)
	binary.LittleEndian.PutUint64(image[24:], codeAddress)
	binary.LittleEndian.PutUint64(image[32:], 64)
	binary.LittleEndian.PutUint16(image[52:], 64)
	binary.LittleEndian.PutUint16(image[54:], 56)
	binary.LittleEndian.PutUint16(image[56:], 2)
	for index, segment := range []struct {
		offset, address, size uint64
		flags                 uint32
	}{{0, codeAddress - codeFileOffset, uint64(codeFileOffset + len(e.code)), 5},
		{uint64(dataFileOffset), dataAddress, uint64(len(data)), 6}} {
		program := image[64+56*index:]
		binary.LittleEndian.PutUint32(program[0:], 1)
		binary.LittleEndian.PutUint32(program[4:], segment.flags)
		binary.LittleEndian.PutUint64(program[8:], segment.offset)
		binary.LittleEndian.PutUint64(program[16:], segment.address)
		binary.LittleEndian.PutUint64(program[24:], segment.address)
		binary.LittleEndian.PutUint64(program[32:], segment.size)
		binary.LittleEndian.PutUint64(program[40:], segment.size)
		binary.LittleEndian.PutUint64(program[48:], 4096)
	}
	if len(e.code) >= int(dataAddress-codeAddress) {
		t.Fatal(fmt.Errorf("native witness probe Code overlaps Data"))
	}
	return image
}
