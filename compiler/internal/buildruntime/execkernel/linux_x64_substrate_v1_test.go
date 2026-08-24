package execkernel_test

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"
	"testing"

	"tetra_language/compiler/internal/buildruntime/execkernel"
	"tetra_language/compiler/internal/runtimeabi"
)

func TestStartupV1ClassesAreDistinctCallFreeAndFailClosed(t *testing.T) {
	plans := execkernel.StartupPlansV1()
	if len(plans) != 3 {
		t.Fatalf("startup plans = %d, want 3", len(plans))
	}
	if err := execkernel.ValidateStartupPlansV1(plans); err != nil {
		t.Fatalf("ValidateStartupPlansV1: %v", err)
	}
	seenEntry := map[string]bool{}
	seenCode := map[[32]byte]bool{}
	for _, plan := range plans {
		if seenEntry[plan.EntrySymbol] {
			t.Fatalf("shared startup entry %q", plan.EntrySymbol)
		}
		seenEntry[plan.EntrySymbol] = true
		digest := sha256.Sum256(plan.EntryCode)
		if seenCode[digest] {
			t.Fatalf("shared startup bytes for class %s", plan.Class)
		}
		seenCode[digest] = true
		if plan.FirstCallOffset < 0 || plan.FirstCallOffset+5 != len(plan.EntryCode) ||
			plan.EntryCode[plan.FirstCallOffset] != 0xe8 {
			t.Fatalf(
				"%s first call boundary = %d/%d",
				plan.Class,
				plan.FirstCallOffset,
				len(plan.EntryCode),
			)
		}
		if !plan.RequireCETSS || plan.RequireIBT || plan.AllowPassiveFallback ||
			plan.InitialStatus != 0 || plan.FinalStatus != 1 || plan.LockMask != 3 ||
			plan.DisableSHSTKErrno != execkernel.LinuxEPERM ||
			plan.EnableWRSSErrno != execkernel.LinuxEPERM {
			t.Fatalf("%s security profile drift: %#v", plan.Class, plan)
		}
		observation := execkernel.StartupObservationV1{
			InitialRSP:                 0x0000000700000000,
			EnvironmentPolicyValidated: true,
			ImagePointersAuthenticated: true,
			CPUIDMaximumLeaf:           7,
			CETSS:                      true,
			InitialStatus:              0,
			EnabledStatus:              1,
			LockedStatus:               1,
			FinalStatus:                1,
			DisableSHSTKErrno:          execkernel.LinuxEPERM,
			EnableWRSSErrno:            execkernel.LinuxEPERM,
			InitialSSP:                 0x0000000800200000,
			FinalSSP:                   0x0000000800200000,
		}
		switch plan.Class {
		case execkernel.StartupClassNativeTetraV1:
			observation.Argc = 1
			observation.AuxPageSize = 4096
			observation.AuxPHDRCount = 1
			observation.AuxPHNUMCount = 1
			observation.AuxEntryCount = 1
			observation.RequestedStackLimitBytes = runtimeabi.KernelCPUStackBytesV1
			observation.ObservedStackLimitBytes = runtimeabi.KernelCPUStackBytesV1
			observation.MainShadowContext = runtimeabi.WorkerShadowContextV1{
				WorkerGeneration:  1,
				PhysicalID:        1,
				ShadowBase:        0x0000000800000000,
				ShadowExtent:      runtimeabi.KernelCPUStackBytesV1,
				SavedSSP:          observation.InitialSSP,
				ContextGeneration: 1,
				StateFlags:        uint64(runtimeabi.WorkerShadowActiveNoTokenV1),
			}
		case execkernel.StartupClassSurfaceHostV1:
			observation.PatchedRTLDNPTLAcknowledged = true
		case execkernel.StartupClassActorBrokerV1:
			observation.Argc = 1
			observation.RequestedStackLimitBytes = 8 * 1024 * 1024
			observation.ObservedStackLimitBytes = 8 * 1024 * 1024
			observation.NoNewPrivsAcknowledged = true
			observation.BootstrapFilterAcknowledged = true
		}
		if err := execkernel.ValidateStartupObservationV1(plan, observation); err != nil {
			t.Fatalf("ValidateStartupObservationV1(%s): %v", plan.Class, err)
		}
		brokenObservation := observation
		brokenObservation.EnableWRSSErrno = 0
		if err := execkernel.ValidateStartupObservationV1(plan, brokenObservation); err == nil {
			t.Fatalf("%s accepted a missing WRSS denial", plan.Class)
		}
		brokenObservation = observation
		brokenObservation.CallCountBeforeProof = 1
		if err := execkernel.ValidateStartupObservationV1(plan, brokenObservation); err == nil {
			t.Fatalf("%s accepted an early CALL", plan.Class)
		}
	}

	broken := append([]execkernel.StartupPlanV1(nil), plans...)
	broken[1].EntryCode = append([]byte(nil), broken[0].EntryCode...)
	broken[1].FirstCallOffset = broken[0].FirstCallOffset
	if err := execkernel.ValidateStartupPlansV1(broken); err == nil ||
		!strings.Contains(err.Error(), "shared startup") {
		t.Fatalf("shared startup path accepted: %v", err)
	}
	broken = append([]execkernel.StartupPlanV1(nil), plans...)
	broken[2].AllowPassiveFallback = true
	if err := execkernel.ValidateStartupPlansV1(broken); err == nil ||
		!strings.Contains(err.Error(), "fallback") {
		t.Fatalf("passive broker fallback accepted: %v", err)
	}
	broken = append([]execkernel.StartupPlanV1(nil), plans...)
	broken[0].EntryCode = append([]byte(nil), broken[0].EntryCode...)
	broken[0].EntryCode[0] = 0xe8
	if err := execkernel.ValidateStartupPlansV1(broken); err == nil {
		t.Fatalf("early native CALL accepted")
	}
}

func TestStartupV1SelectedELFClosureRequiresExactSHSTK(t *testing.T) {
	exact, err := execkernel.GNUPropertyNoteV1(2)
	if err != nil {
		t.Fatalf("GNUPropertyNoteV1(2): %v", err)
	}
	superset, err := execkernel.GNUPropertyNoteV1(3)
	if err != nil {
		t.Fatalf("GNUPropertyNoteV1(3): %v", err)
	}
	inputs := []execkernel.SelectedELFInputV1{
		{
			ID:                "tetra-code",
			Class:             execkernel.SelectedELFCodeExactV1,
			ExecutableSection: true,
			PropertyNotes:     [][]byte{exact},
		},
		{
			ID:                "strict-glibc",
			Class:             execkernel.SelectedELFCodeCETSupersetV1,
			ExecutableSection: true,
			PropertyNotes:     [][]byte{superset},
		},
		{ID: "constants", Class: execkernel.SelectedELFDataOnlyV1},
	}
	if err := execkernel.ValidateSelectedELFClosureV1(inputs, exact); err != nil {
		t.Fatalf("ValidateSelectedELFClosureV1: %v", err)
	}
	for name, mutate := range map[string]func([]execkernel.SelectedELFInputV1, []byte) ([]execkernel.SelectedELFInputV1, []byte){
		"missing-property": func(rows []execkernel.SelectedELFInputV1, final []byte) ([]execkernel.SelectedELFInputV1, []byte) {
			rows[0].PropertyNotes = nil
			return rows, final
		},
		"duplicate-property": func(rows []execkernel.SelectedELFInputV1, final []byte) ([]execkernel.SelectedELFInputV1, []byte) {
			rows[0].PropertyNotes = [][]byte{exact, exact}
			return rows, final
		},
		"code-as-data": func(rows []execkernel.SelectedELFInputV1, final []byte) ([]execkernel.SelectedELFInputV1, []byte) {
			rows[2].ExecutableSection = true
			return rows, final
		},
		"ifunc-as-data": func(rows []execkernel.SelectedELFInputV1, final []byte) ([]execkernel.SelectedELFInputV1, []byte) {
			rows[2].HasIFUNC = true
			return rows, final
		},
		"forced-final-note": func(rows []execkernel.SelectedELFInputV1, final []byte) ([]execkernel.SelectedELFInputV1, []byte) {
			return rows, superset
		},
	} {
		t.Run(name, func(t *testing.T) {
			rows := cloneSelectedInputs(inputs)
			rows, final := mutate(rows, append([]byte(nil), exact...))
			if err := execkernel.ValidateSelectedELFClosureV1(rows, final); err == nil {
				t.Fatalf("mutation %s accepted", name)
			}
		})
	}
}

func TestClone3V1ExactEncodingAndClassGeometry(t *testing.T) {
	start, err := runtimeabi.NewKernelThreadStartV1(
		runtimeabi.KernelThreadClassCPUV1,
		7,
		11,
		0x0000000200000000,
		23,
		0x0000000300000000,
		0x0000000400000000,
	)
	if err != nil {
		t.Fatalf("NewKernelThreadStartV1: %v", err)
	}
	args, err := execkernel.NewLinuxX64CloneArgsV1(
		start,
		0x0000000500000000,
		0x0000000500000008,
		0x0000000600000000,
	)
	if err != nil {
		t.Fatalf("NewLinuxX64CloneArgsV1: %v", err)
	}
	if args.Flags != execkernel.LinuxX64CloneFlagsV1 ||
		args.Stack != start.NormalStackBase || args.StackSize != 2*1024*1024 ||
		args.TLS == 0 || args.PIDFD != 0 || args.ExitSignal != 0 ||
		args.SetTID != 0 || args.SetTIDSize != 0 || args.Cgroup != 0 {
		t.Fatalf("clone args = %#v", args)
	}
	wire := execkernel.EncodeLinuxX64CloneArgsV1(args)
	if len(wire) != execkernel.LinuxX64CloneArgsBytesV1 {
		t.Fatalf("clone args bytes = %d", len(wire))
	}
	decoded, err := execkernel.DecodeLinuxX64CloneArgsV1(wire[:])
	if err != nil || decoded != args {
		t.Fatalf("clone args round trip = %#v, %v", decoded, err)
	}
	if err := execkernel.ValidateLinuxX64CloneArgsV1(decoded, start); err != nil {
		t.Fatalf("ValidateLinuxX64CloneArgsV1: %v", err)
	}
	if err := execkernel.ValidateLinuxX64CloneAdmissionV1(decoded, start, true); err == nil {
		t.Fatalf("post-READY clone3 accepted")
	}
	auxStart, err := runtimeabi.NewKernelThreadStartV1(
		runtimeabi.KernelThreadClassReactorV1,
		runtimeabi.WorkerShadowReactorRowV1,
		12,
		0x0000000200000000,
		24,
		0,
		0x0000000700000000,
	)
	if err != nil {
		t.Fatalf("auxiliary NewKernelThreadStartV1: %v", err)
	}
	if _, err := execkernel.NewLinuxX64CloneArgsV1(
		auxStart,
		0x0000000500000010,
		0x0000000500000018,
		0x0000000600000000,
	); err == nil {
		t.Fatalf("auxiliary clone3 accepted inherited TLS")
	}

	for name, mutate := range map[string]func(*execkernel.LinuxX64CloneArgsV1){
		"old-clone-flags": func(value *execkernel.LinuxX64CloneArgsV1) { value.Flags &^= 0x00800000 },
		"stack-top":       func(value *execkernel.LinuxX64CloneArgsV1) { value.Stack += value.StackSize },
		"zero-size":       func(value *execkernel.LinuxX64CloneArgsV1) { value.StackSize = 0 },
		"class-swap":      func(value *execkernel.LinuxX64CloneArgsV1) { value.StackSize = 256 * 1024 },
		"pidfd":           func(value *execkernel.LinuxX64CloneArgsV1) { value.PIDFD = 1 },
		"set-tid":         func(value *execkernel.LinuxX64CloneArgsV1) { value.SetTID = 1 },
	} {
		t.Run(name, func(t *testing.T) {
			broken := args
			mutate(&broken)
			if err := execkernel.ValidateLinuxX64CloneArgsV1(broken, start); err == nil {
				t.Fatalf("clone mutation %s accepted: %#v", name, broken)
			}
		})
	}
}

func TestClone3V1FirstChildProofPrecedesTheOnlyCall(t *testing.T) {
	for _, class := range []runtimeabi.KernelThreadClassV1{
		runtimeabi.KernelThreadClassCPUV1,
		runtimeabi.KernelThreadClassReactorV1,
		runtimeabi.KernelThreadClassBlockingV1,
	} {
		plan, err := execkernel.BuildLinuxX64FirstChildV1(class)
		if err != nil {
			t.Fatalf("BuildLinuxX64FirstChildV1(%d): %v", class, err)
		}
		if err := execkernel.ValidateLinuxX64FirstChildV1(plan); err != nil {
			t.Fatalf("ValidateLinuxX64FirstChildV1(%d): %v", class, err)
		}
		rowIndex := uint32(9)
		physicalID := uint64(9)
		workerLocal := uint64(0x0000000500000000)
		if class == runtimeabi.KernelThreadClassReactorV1 {
			rowIndex = runtimeabi.WorkerShadowReactorRowV1
			physicalID = 0
			workerLocal = 0
		} else if class == runtimeabi.KernelThreadClassBlockingV1 {
			rowIndex = runtimeabi.WorkerShadowFirstBlockingRowV1
			physicalID = 0
			workerLocal = 0
		}
		mappingBase := uint64(0x0000000200000000)
		stackBase := uint64(0x0000000300000000)
		start, err := runtimeabi.NewKernelThreadStartV1(
			class, rowIndex, 7, mappingBase, 11, workerLocal, stackBase,
		)
		if err != nil {
			t.Fatalf("NewKernelThreadStartV1(%d): %v", class, err)
		}
		stackSize, err := runtimeabi.KernelThreadStackSizeV1(class)
		if err != nil {
			t.Fatalf("KernelThreadStackSizeV1(%d): %v", class, err)
		}
		shadowBase := uint64(0x0000000400000000)
		entrySSP := shadowBase + stackSize
		observation := execkernel.LinuxX64FirstChildObservationV1{
			EntryRSP:          stackBase + stackSize,
			EntrySSP:          entrySSP,
			Status:            1,
			DisableSHSTKErrno: execkernel.LinuxEPERM,
			EnableWRSSErrno:   execkernel.LinuxEPERM,
			WorkerLocalPtr:    workerLocal,
			ShadowContext: runtimeabi.WorkerShadowContextV1{
				WorkerGeneration:  7,
				PhysicalID:        physicalID,
				ShadowBase:        shadowBase,
				ShadowExtent:      stackSize,
				SavedSSP:          entrySSP,
				ContextGeneration: 11,
				StateFlags:        uint64(runtimeabi.WorkerShadowActiveNoTokenV1),
			},
		}
		if err := execkernel.ValidateLinuxX64FirstChildObservationV1(
			plan, start, mappingBase, observation,
		); err != nil {
			t.Fatalf("ValidateLinuxX64FirstChildObservationV1(%d): %v", class, err)
		}
		for name, mutate := range map[string]func(*execkernel.LinuxX64FirstChildObservationV1){
			"wrong-rsp":      func(value *execkernel.LinuxX64FirstChildObservationV1) { value.EntryRSP -= 16 },
			"wrong-extent":   func(value *execkernel.LinuxX64FirstChildObservationV1) { value.ShadowContext.ShadowExtent /= 8 },
			"overlap":        func(value *execkernel.LinuxX64FirstChildObservationV1) { value.EntrySSP = stackBase + stackSize },
			"status":         func(value *execkernel.LinuxX64FirstChildObservationV1) { value.Status = 3 },
			"mutation-probe": func(value *execkernel.LinuxX64FirstChildObservationV1) { value.EnableWRSSErrno = 0 },
			"early-call":     func(value *execkernel.LinuxX64FirstChildObservationV1) { value.CallCountBeforeProof = 1 },
			"early-ready":    func(value *execkernel.LinuxX64FirstChildObservationV1) { value.ReadyPublishedBeforeCall = true },
		} {
			t.Run(fmt.Sprintf("class-%d/%s", class, name), func(t *testing.T) {
				brokenObservation := observation
				mutate(&brokenObservation)
				if err := execkernel.ValidateLinuxX64FirstChildObservationV1(
					plan, start, mappingBase, brokenObservation,
				); err == nil {
					t.Fatalf("first-child mutation %s accepted", name)
				}
			})
		}
		if plan.RDSSPOffset >= plan.PublishOffset || plan.PublishOffset >= plan.FirstCallOffset ||
			plan.FirstCallOffset+5 != len(plan.Code) {
			t.Fatalf("first-child order = %#v", plan)
		}
		if class != runtimeabi.KernelThreadClassCPUV1 &&
			!bytes.Equal(plan.Code[:3], []byte{0x4d, 0x31, 0xff}) {
			t.Fatalf("auxiliary class %d does not clear r15 first: %x", class, plan.Code[:3])
		}
		broken := plan
		broken.Code = append([]byte(nil), plan.Code...)
		broken.Code[plan.RDSSPOffset] ^= 1
		if err := execkernel.ValidateLinuxX64FirstChildV1(broken); err == nil {
			t.Fatalf("mutated RDSSP accepted")
		}
		broken = plan
		broken.Code = append([]byte(nil), plan.Code...)
		broken.Code[plan.RDSSPOffset] = 0xe8
		if err := execkernel.ValidateLinuxX64FirstChildV1(broken); err == nil {
			t.Fatalf("early first-child CALL accepted")
		}
	}
}

func TestShadowV1FixedMappingAndClosedTransitions(t *testing.T) {
	if execkernel.WorkerShadowMappingBytesV1 != runtimeabi.WorkerShadowMappingBytesV1 ||
		execkernel.WorkerShadowRowCountV1 != runtimeabi.WorkerShadowRowCountV1 {
		t.Fatalf("execkernel/runtimeabi shadow constants disagree")
	}
	for _, transition := range []struct {
		from runtimeabi.WorkerShadowStateV1
		to   runtimeabi.WorkerShadowStateV1
	}{
		{runtimeabi.WorkerShadowFreeV1, runtimeabi.WorkerShadowPreparingV1},
		{runtimeabi.WorkerShadowPreparingV1, runtimeabi.WorkerShadowActiveNoTokenV1},
		{runtimeabi.WorkerShadowActiveNoTokenV1, runtimeabi.WorkerShadowTokenReadyV1},
		{runtimeabi.WorkerShadowTokenReadyV1, runtimeabi.WorkerShadowActiveNoTokenV1},
		{runtimeabi.WorkerShadowActiveNoTokenV1, runtimeabi.WorkerShadowClosingV1},
		{runtimeabi.WorkerShadowClosingV1, runtimeabi.WorkerShadowClosedV1},
	} {
		if !runtimeabi.ValidWorkerShadowTransitionV1(transition.from, transition.to) {
			t.Fatalf("legal transition %d -> %d rejected", transition.from, transition.to)
		}
	}
	if runtimeabi.ValidWorkerShadowTransitionV1(
		runtimeabi.WorkerShadowFreeV1,
		runtimeabi.WorkerShadowActiveNoTokenV1,
	) ||
		runtimeabi.ValidWorkerShadowTransitionV1(
			runtimeabi.WorkerShadowClosedV1,
			runtimeabi.WorkerShadowFreeV1,
		) {
		t.Fatalf("illegal WorkerShadow transition accepted")
	}
}

func TestSeccompV1ConsumesTheAuthenticatedDisjointV2Roles(t *testing.T) {
	plan := execkernel.LinuxX64SeccompSubstrateV1{
		CompilerProjectionSHA256:    execkernel.SeccompCompilerProjectionSHA256V1,
		Encoder:                     "tetra.seccomp.symbolic-cbpf.v2",
		ObjectCount:                 32,
		BootstrapInherited:          true,
		CommonTSYNCBeforeRoles:      true,
		CoordinatorRoleLast:         true,
		DenyPostReadyMutation:       true,
		RoleProgramsDisjoint:        true,
		RelocationsImmediateOnly:    true,
		UnauthenticatedMunmapDenied: true,
		Roles: []execkernel.SeccompRoleProgramV1{
			{
				Role:                          "candidate",
				Variant:                       "C5",
				ProgramSHA256:                 strings.Repeat("a", 64),
				CorrectSameNumberContinuation: true,
			},
			{
				Role:                          "worker",
				Variant:                       "C6",
				ProgramSHA256:                 strings.Repeat("b", 64),
				CorrectSameNumberContinuation: true,
			},
			{
				Role:                          "controller",
				Variant:                       "C7",
				ProgramSHA256:                 strings.Repeat("c", 64),
				CorrectSameNumberContinuation: true,
			},
		},
	}
	if err := execkernel.ValidateLinuxX64SeccompSubstrateV1(plan); err != nil {
		t.Fatalf("ValidateLinuxX64SeccompSubstrateV1: %v", err)
	}
	for name, mutate := range map[string]func(*execkernel.LinuxX64SeccompSubstrateV1){
		"historical-count": func(value *execkernel.LinuxX64SeccompSubstrateV1) { value.ObjectCount = 20 },
		"role-union":       func(value *execkernel.LinuxX64SeccompSubstrateV1) { value.Roles[1].Variant = "C5|C6|C7" },
		"early-kill": func(value *execkernel.LinuxX64SeccompSubstrateV1) {
			value.Roles[2].CorrectSameNumberContinuation = false
		},
		"late-tsync": func(value *execkernel.LinuxX64SeccompSubstrateV1) { value.CommonTSYNCBeforeRoles = false },
		"mutable":    func(value *execkernel.LinuxX64SeccompSubstrateV1) { value.DenyPostReadyMutation = false },
	} {
		t.Run(name, func(t *testing.T) {
			broken := plan
			broken.Roles = append([]execkernel.SeccompRoleProgramV1(nil), plan.Roles...)
			mutate(&broken)
			if err := execkernel.ValidateLinuxX64SeccompSubstrateV1(broken); err == nil {
				t.Fatalf("seccomp mutation %s accepted", name)
			}
		})
	}
	if _, err := hex.DecodeString(plan.Roles[0].ProgramSHA256); err != nil {
		t.Fatalf("test digest is malformed: %v", err)
	}
}

func cloneSelectedInputs(rows []execkernel.SelectedELFInputV1) []execkernel.SelectedELFInputV1 {
	out := append([]execkernel.SelectedELFInputV1(nil), rows...)
	for index := range out {
		out[index].PropertyNotes = append([][]byte(nil), rows[index].PropertyNotes...)
	}
	return out
}
