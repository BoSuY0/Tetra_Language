package linkcore

import (
	"bytes"
	"encoding/binary"
	"strings"
	"testing"

	"tetra_language/compiler/internal/actorprogram"
	"tetra_language/compiler/internal/buildruntime/actorprogramrt"
	"tetra_language/compiler/internal/buildruntime/memrt"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeabi"
)

const taskSourcePermitDeniedV3 = "P68 permit: closed source, role Code, scheduler, " +
	"startup, leaf and edge origin is absent"

func taskSourceFatalObjectForTestV3(t *testing.T) *tobj.Object {
	t.Helper()
	fatal, err := actorprogramrt.BuildFatalV2(0x400000, 0x500000)
	if err != nil {
		t.Fatal(err)
	}
	messageAt := actorprogramrt.FatalMessageLEADisplacementOffsetV2
	clear(fatal.Code[messageAt : messageAt+4])
	abi, err := actorprogram.DispatchRoleCallABIDigestV3(
		actorprogram.DispatchRoleFatalV3,
	)
	if err != nil {
		t.Fatal(err)
	}
	profile, err := tobj.NewObjectRequirementProfileV1(
		"linux-x64",
		tobj.ObjectRequirementActorEntryABIV1,
	)
	if err != nil {
		t.Fatal(err)
	}
	return &tobj.Object{
		Target:          "linux-x64",
		Module:          "__tetra_task_source_fatal_v3_test",
		CompilerVersion: "tetra-task-source-fatal-v3-test",
		Code:            fatal.Code,
		RData:           fatal.Message,
		RDataAlign:      16,
		Symbols: []tobj.Symbol{{
			Name: taskSourceFatalSymbolV3, Section: tobj.SymbolSectionCodeV1,
			HasSignature: true, HasContractDigest: true, ContractDigest: abi,
			HasCallABIDigest: true, CallABIDigest: abi,
		}},
		Relocs: []tobj.Reloc{{
			Kind: tobj.RelocRDataDisp32,
			At:   actorprogramrt.FatalMessageLEADisplacementOffsetV2,
		}},
		RequirementProfile:    &profile,
		EmittedISARequirement: tobj.EmittedISARequirementPortable,
	}
}

type taskSourceFinalFixtureV3 struct {
	p68       p68NOBITSFinalFixtureV3
	origin    *TaskSourceLeafOriginV3
	fatal     *tobj.Object
	full      *tobj.Object
	final     P68NOBITSFinalV3
	placement p68ObjectPlacementV3
}

func newTaskSourceFinalFixtureV3(t *testing.T) taskSourceFinalFixtureV3 {
	t.Helper()
	origin, _ := mustTaskSourceLeafOriginV3(t, 3)
	fatal := taskSourceFatalObjectForTestV3(t)
	p68 := newP68NOBITSFinalFixtureV3(t, origin.ObjectV3(), fatal)
	final, err := p68.placeV3()
	if err != nil {
		t.Fatal(err)
	}
	full, err := memrt.BuildLinuxX64V2FullObject()
	if err != nil {
		t.Fatal(err)
	}
	placement, err := p68.ordinary.p68OriginLedgerV3.placementForV3(origin.ObjectV3())
	if err != nil {
		t.Fatal(err)
	}
	return taskSourceFinalFixtureV3{
		p68: p68, origin: origin, fatal: fatal, full: full,
		final: final, placement: placement,
	}
}

func (fixture *taskSourceFinalFixtureV3) placeV3(
	t *testing.T,
) *TaskSourceLeafFinalV3 {
	t.Helper()
	bindings, err := PlaceTaskSourceLeavesFinalV3(
		fixture.p68.ordinary,
		&fixture.p68.linked,
		fixture.final,
		[]*TaskSourceLeafOriginV3{fixture.origin},
		TaskSourceLeafTargetsV3{
			FullMemory: fixture.full,
			Fatal:      fixture.fatal,
		},
	)
	if err != nil {
		t.Fatal(err)
	}
	if len(bindings) != 1 {
		t.Fatalf("source final binding count = %d", len(bindings))
	}
	return bindings[0]
}

func (fixture *taskSourceFinalFixtureV3) sourceAtV3(local uint32) int {
	return fixture.placement.codeBase + int(local)
}

func TestTaskSourceLeafFinalV3BindsExactFinalTargets(t *testing.T) {
	t.Parallel()
	fixture := newTaskSourceFinalFixtureV3(t)
	locatorAt := fixture.sourceAtV3(fixture.origin.locator.At)
	if binary.LittleEndian.Uint32(fixture.p68.linked.Code[locatorAt:locatorAt+4]) != 0 {
		t.Fatal("source locator was patched before final binding")
	}
	binding := fixture.placeV3(t)
	if err := binding.VerifyFinalV3(); err != nil {
		t.Fatal(err)
	}
	if binding.ObjectV3() != fixture.origin.ObjectV3() ||
		binding.EntrySymbolV3() != fixture.origin.EntrySymbolV3() ||
		binding.LocatorCodeOffsetV3() != locatorAt {
		t.Fatal("final binding lost exact source identity or placement")
	}
	target, ok := p68DecodeRIPDisp32V3(
		fixture.p68.linked.Code,
		fixture.final.codeVAddr,
		locatorAt,
	)
	if !ok || target != fixture.final.LocatorVAddrV3() {
		t.Fatalf("locator target = %#x, want %#x", target, fixture.final.LocatorVAddrV3())
	}
	before := bytes.Clone(fixture.p68.linked.Code)
	if _, err := PlaceTaskSourceLeavesFinalV3(
		fixture.p68.ordinary,
		&fixture.p68.linked,
		fixture.final,
		[]*TaskSourceLeafOriginV3{fixture.origin},
		TaskSourceLeafTargetsV3{FullMemory: fixture.full, Fatal: fixture.fatal},
	); err == nil || !bytes.Equal(before, fixture.p68.linked.Code) {
		t.Fatalf("second source placement did not fail without mutation: %v", err)
	}
	permit, err := prepareTaskAuthorityPermitV3(p68PermitInputV2{
		image: fixture.p68.ordinary, finalImage: &fixture.p68.linked,
		taskSources: []*TaskSourceLeafFinalV3{binding},
	})
	if permit != nil || err == nil || err.Error() != taskSourcePermitDeniedV3 {
		t.Fatalf("source-only image escaped the A/B denial: permit=%v error=%v", permit, err)
	}
}

func TestTaskSourceLeafFinalV3RejectsPrePlacementMutation(t *testing.T) {
	t.Parallel()
	for _, test := range []struct {
		name   string
		mutate func(*taskSourceFinalFixtureV3)
	}{
		{"source Code", func(f *taskSourceFinalFixtureV3) {
			f.origin.object.Code[0] ^= 1
		}},
		{"source RData", func(f *taskSourceFinalFixtureV3) {
			f.origin.object.RData[len(f.origin.object.RData)-1] ^= 1
		}},
		{"source relocation", func(f *taskSourceFinalFixtureV3) {
			f.origin.object.Relocs[0].At++
		}},
		{"source pointer", func(f *taskSourceFinalFixtureV3) {
			wire, err := tobj.MarshalObject(f.origin.object)
			if err != nil {
				t.Fatal(err)
			}
			copy, err := tobj.ParseObject(wire)
			if err != nil {
				t.Fatal(err)
			}
			f.origin.object = copy
		}},
		{"origin edge", func(f *taskSourceFinalFixtureV3) { f.origin.edges[0].At++ }},
		{"origin locator", func(f *taskSourceFinalFixtureV3) { f.origin.locator.At++ }},
		{"row placement", func(f *taskSourceFinalFixtureV3) {
			for index := range f.p68.ordinary.RDataRelocs {
				if f.p68.ordinary.RDataRelocs[index].At == f.sourceAtV3(3) {
					f.p68.ordinary.RDataRelocs[index].TargetOff++
					return
				}
			}
			t.Fatal("source row relocation is absent")
		}},
		{"deferred allocate", func(f *taskSourceFinalFixtureV3) {
			for index := range f.p68.ordinary.runtimeTrustOrdinary.deferredCalls {
				at := f.sourceAtV3(f.origin.edges[0].At)
				if f.p68.ordinary.runtimeTrustOrdinary.deferredCalls[index].At == at {
					f.p68.ordinary.runtimeTrustOrdinary.deferredCalls[index].Name = "foreign"
					return
				}
			}
			t.Fatal("source allocate edge is absent")
		}},
		{"injected allocate CallABI", func(f *taskSourceFinalFixtureV3) {
			const name = runtimeabi.MemoryRuntimeAllocateV2Symbol
			symbol := f.p68.ordinary.runtimeTrustOrdinary.providerSymbols[name]
			symbol.CallABIDigest[0] ^= 1
			f.p68.ordinary.runtimeTrustOrdinary.providerSymbols[name] = symbol
			for index := range f.p68.ordinary.runtimeTrustOrdinary.plan.provider.symbols {
				planned := &f.p68.ordinary.runtimeTrustOrdinary.plan.provider.symbols[index]
				if planned.Name == name {
					*planned = symbol
					return
				}
			}
			t.Fatal("injected allocate symbol is absent")
		}},
		{"extra RData relocation", func(f *taskSourceFinalFixtureV3) {
			f.p68.ordinary.RDataRelocs = append(
				f.p68.ordinary.RDataRelocs,
				RDataDisp32Reloc{At: f.sourceAtV3(0)},
			)
		}},
		{"extra data-function displacement", func(f *taskSourceFinalFixtureV3) {
			f.p68.ordinary.DataFuncDispRelocs = append(
				f.p68.ordinary.DataFuncDispRelocs,
				DataFuncDisp32Reloc{At: f.sourceAtV3(0)},
			)
		}},
		{"extra data-function absolute", func(f *taskSourceFinalFixtureV3) {
			f.p68.ordinary.DataFuncAbsRelocs = append(
				f.p68.ordinary.DataFuncAbsRelocs,
				DataFuncAbs64Reloc{At: f.sourceAtV3(0)},
			)
		}},
		{"overlapping data-function absolute", func(f *taskSourceFinalFixtureV3) {
			f.p68.ordinary.DataFuncAbsRelocs = append(
				f.p68.ordinary.DataFuncAbsRelocs,
				DataFuncAbs64Reloc{At: f.placement.codeBase - 3},
			)
		}},
		{"extra data-data absolute", func(f *taskSourceFinalFixtureV3) {
			f.p68.ordinary.DataDataAbsRelocs = append(
				f.p68.ordinary.DataDataAbsRelocs,
				DataDataAbs64Reloc{At: f.sourceAtV3(0)},
			)
		}},
		{"final row", func(f *taskSourceFinalFixtureV3) {
			f.p68.linked.Code[f.sourceAtV3(3)] ^= 1
		}},
		{"final allocate", func(f *taskSourceFinalFixtureV3) {
			for _, edge := range f.origin.edges {
				if edge.Target == runtimeabi.MemoryRuntimeAllocateV2Symbol {
					f.p68.linked.Code[f.sourceAtV3(edge.At)] ^= 1
					return
				}
			}
			t.Fatal("source allocate edge is absent")
		}},
		{"final fatal", func(f *taskSourceFinalFixtureV3) {
			for _, edge := range f.origin.edges {
				if edge.Target == taskSourceFatalSymbolV3 {
					f.p68.linked.Code[f.sourceAtV3(edge.At)] ^= 1
					return
				}
			}
			t.Fatal("source fatal edge is absent")
		}},
		{"final locator", func(f *taskSourceFinalFixtureV3) {
			f.p68.linked.Code[f.sourceAtV3(f.origin.locator.At)] = 1
		}},
		{"fatal Code", func(f *taskSourceFinalFixtureV3) { f.fatal.Code[0] ^= 1 }},
		{"full Memory", func(f *taskSourceFinalFixtureV3) { f.full.Code[0] ^= 1 }},
		{"final placement", func(f *taskSourceFinalFixtureV3) { f.final.locatorVAddr++ }},
	} {
		t.Run(test.name, func(t *testing.T) {
			fixture := newTaskSourceFinalFixtureV3(t)
			locatorAt := fixture.sourceAtV3(fixture.origin.locator.At)
			test.mutate(&fixture)
			before := bytes.Clone(fixture.p68.linked.Code)
			bindings, err := PlaceTaskSourceLeavesFinalV3(
				fixture.p68.ordinary,
				&fixture.p68.linked,
				fixture.final,
				[]*TaskSourceLeafOriginV3{fixture.origin},
				TaskSourceLeafTargetsV3{
					FullMemory: fixture.full,
					Fatal:      fixture.fatal,
				},
			)
			if err == nil || bindings != nil {
				t.Fatal("mutated source final image was accepted")
			}
			if !bytes.Equal(before, fixture.p68.linked.Code) {
				t.Fatal("rejected source final image changed Code")
			}
			if test.name != "source pointer" && locatorAt >= 0 &&
				locatorAt <= len(fixture.p68.linked.Code)-4 &&
				test.name != "final locator" &&
				binary.LittleEndian.Uint32(
					fixture.p68.linked.Code[locatorAt:locatorAt+4],
				) != 0 {
				t.Fatal("rejected source final image patched the locator")
			}
		})
	}

	fixture := newTaskSourceFinalFixtureV3(t)
	for _, origins := range [][]*TaskSourceLeafOriginV3{
		nil,
		{fixture.origin, fixture.origin},
	} {
		if bindings, err := PlaceTaskSourceLeavesFinalV3(
			fixture.p68.ordinary,
			&fixture.p68.linked,
			fixture.final,
			origins,
			TaskSourceLeafTargetsV3{FullMemory: fixture.full, Fatal: fixture.fatal},
		); err == nil || bindings != nil {
			t.Fatal("missing or duplicate single-row source batch was accepted")
		}
	}
}

func TestTaskSourceLeafFinalV3RejectsPostRetentionMutation(t *testing.T) {
	t.Parallel()
	for _, test := range []struct {
		name   string
		mutate func(*taskSourceFinalFixtureV3, *TaskSourceLeafFinalV3)
	}{
		{"linked Code", func(f *taskSourceFinalFixtureV3, _ *TaskSourceLeafFinalV3) {
			f.p68.linked.Code[f.placement.codeBase] ^= 1
		}},
		{"linked RData", func(f *taskSourceFinalFixtureV3, _ *TaskSourceLeafFinalV3) {
			f.p68.linked.RData[f.placement.rdataBase] ^= 1
		}},
		{"linked metadata", func(f *taskSourceFinalFixtureV3, _ *TaskSourceLeafFinalV3) {
			f.p68.linked.ManifestDigest[0] ^= 1
		}},
		{"ordinary result", func(f *taskSourceFinalFixtureV3, _ *TaskSourceLeafFinalV3) {
			f.p68.ordinary.EntryOffset++
		}},
		{"ordinary private deferred edge", func(
			f *taskSourceFinalFixtureV3,
			_ *TaskSourceLeafFinalV3,
		) {
			f.p68.ordinary.runtimeTrustOrdinary.deferredCalls = append(
				f.p68.ordinary.runtimeTrustOrdinary.deferredCalls,
				runtimeTrustDeferredCallV1{
					At: len(f.p68.ordinary.Text) + 1, Name: "foreign",
				},
			)
		}},
		{"source object", func(f *taskSourceFinalFixtureV3, _ *TaskSourceLeafFinalV3) {
			f.origin.object.Code[0] ^= 1
		}},
		{"full Memory", func(f *taskSourceFinalFixtureV3, _ *TaskSourceLeafFinalV3) {
			f.full.Code[0] ^= 1
		}},
		{"fatal object", func(f *taskSourceFinalFixtureV3, _ *TaskSourceLeafFinalV3) {
			f.fatal.Code[0] ^= 1
		}},
		{"binding placement", func(_ *taskSourceFinalFixtureV3, b *TaskSourceLeafFinalV3) {
			b.placement.locatorAt++
		}},
		{"binding digest", func(_ *taskSourceFinalFixtureV3, b *TaskSourceLeafFinalV3) {
			b.digests.linked[0] ^= 1
		}},
		{"binding source", func(_ *taskSourceFinalFixtureV3, b *TaskSourceLeafFinalV3) {
			b.source = b.fatal
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			fixture := newTaskSourceFinalFixtureV3(t)
			binding := fixture.placeV3(t)
			test.mutate(&fixture, binding)
			if err := binding.VerifyFinalV3(); err == nil {
				t.Fatal("post-retention source or image mutation was accepted")
			}
		})
	}
}

func TestTaskSourceLeafFinalV3RollsBackLocatorAfterLateFailure(t *testing.T) {
	fixture := newTaskSourceFinalFixtureV3(t)
	locatorAt := fixture.sourceAtV3(fixture.origin.locator.At)
	before := bytes.Clone(fixture.p68.linked.Code)
	fixture.p68.ordinary.objectBSSBases[nil] = 0
	bindings, err := PlaceTaskSourceLeavesFinalV3(
		fixture.p68.ordinary,
		&fixture.p68.linked,
		fixture.final,
		[]*TaskSourceLeafOriginV3{fixture.origin},
		TaskSourceLeafTargetsV3{FullMemory: fixture.full, Fatal: fixture.fatal},
	)
	if err == nil || bindings != nil {
		t.Fatal("invalid private result state was accepted after locator patch")
	}
	if !bytes.Equal(before, fixture.p68.linked.Code) ||
		binary.LittleEndian.Uint32(
			fixture.p68.linked.Code[locatorAt:locatorAt+4],
		) != 0 {
		t.Fatal("late source-final failure did not restore the locator field")
	}
}

func TestTaskAuthorityPermitV3RetainsFinalSourceIdentity(t *testing.T) {
	fixture := newTaskSourceFinalFixtureV3(t)
	binding := fixture.placeV3(t)
	input := p68PermitInputV2{
		image: fixture.p68.ordinary, finalImage: &fixture.p68.linked,
		taskSources: []*TaskSourceLeafFinalV3{binding},
	}
	retained := retainP68PermitInputV2(input)
	input.taskSources[0] = nil
	if retained.taskSources[0] != binding {
		t.Fatal("retained permit input exposed its source slice")
	}
	changed := retained.p68PermitInputV2
	changed.finalImage = &RuntimeTrustLinkOutputV1{}
	if p68SameInputPointersV2(retained.p68PermitInputV2, changed) {
		t.Fatal("replacement final image kept the same permit identity")
	}
	changed = retained.p68PermitInputV2
	changed.taskSources = []*TaskSourceLeafFinalV3{nil}
	if p68SameInputPointersV2(retained.p68PermitInputV2, changed) {
		t.Fatal("replacement source binding kept the same permit identity")
	}
}

func TestTaskAuthorityPermitV3KeepsExactIncompleteDenial(t *testing.T) {
	t.Parallel()
	for _, input := range []p68PermitInputV2{
		{},
		{image: &Result{}, finalImage: &RuntimeTrustLinkOutputV1{}},
		{
			image: &Result{}, finalImage: &RuntimeTrustLinkOutputV1{},
			taskSources: []*TaskSourceLeafFinalV3{nil},
		},
	} {
		permit, err := prepareTaskAuthorityPermitV3(input)
		if permit != nil || err == nil || err.Error() != taskSourcePermitDeniedV3 {
			t.Fatalf("incomplete source denial changed: permit=%v error=%v", permit, err)
		}
	}
	fixture := newTaskSourceFinalFixtureV3(t)
	binding := fixture.placeV3(t)
	fixture.p68.linked.Code[fixture.placement.codeBase] ^= 1
	permit, err := prepareTaskAuthorityPermitV3(p68PermitInputV2{
		image: fixture.p68.ordinary, finalImage: &fixture.p68.linked,
		taskSources: []*TaskSourceLeafFinalV3{binding},
	})
	if permit != nil || err == nil ||
		strings.Contains(err.Error(), "scheduler, startup") {
		t.Fatalf("mutated complete source set collapsed to incomplete denial: %v", err)
	}

	fixture = newTaskSourceFinalFixtureV3(t)
	binding = fixture.placeV3(t)
	fullWire, err := tobj.MarshalObject(fixture.full)
	if err != nil {
		t.Fatal(err)
	}
	fullCopy, err := tobj.ParseObject(fullWire)
	if err != nil {
		t.Fatal(err)
	}
	permit, err = prepareTaskAuthorityPermitV3(p68PermitInputV2{
		image: fixture.p68.ordinary, finalImage: &fixture.p68.linked,
		fullMemory: fullCopy, leaves: []*tobj.Object{binding.source},
		taskSources: []*TaskSourceLeafFinalV3{binding},
	})
	if permit != nil || err == nil || strings.Contains(err.Error(), "scheduler, startup") {
		t.Fatalf("substituted full Memory identity was accepted: %v", err)
	}

	sourceWire, err := tobj.MarshalObject(binding.source)
	if err != nil {
		t.Fatal(err)
	}
	sourceCopy, err := tobj.ParseObject(sourceWire)
	if err != nil {
		t.Fatal(err)
	}
	permit, err = prepareTaskAuthorityPermitV3(p68PermitInputV2{
		image: fixture.p68.ordinary, finalImage: &fixture.p68.linked,
		fullMemory: fixture.full, leaves: []*tobj.Object{sourceCopy},
		taskSources: []*TaskSourceLeafFinalV3{binding},
	})
	if permit != nil || err == nil || strings.Contains(err.Error(), "scheduler, startup") {
		t.Fatalf("substituted source object identity was accepted: %v", err)
	}
}
