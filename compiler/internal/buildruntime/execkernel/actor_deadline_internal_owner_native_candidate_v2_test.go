package execkernel

import (
	"bytes"
	"encoding/binary"
	"testing"

	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeabi"
)

func TestActorDeadlineInternalOwnerNativeV2RejectsMissingIdentity(t *testing.T) {
	if _, err := BuildActorDeadlineInternalOwnerNativeCandidateV2(nil); err == nil {
		t.Fatal("missing authored identity accepted")
	}
	identity, _ := actorRetainedCatalogsForTestV2(t)
	if err := ValidateActorDeadlineInternalOwnerNativeCandidateV2(nil, identity); err == nil {
		t.Fatal("missing native construction accepted")
	}
}

func TestActorDeadlineInternalOwnerNativeV2ClosedSourceAndExactOrigins(t *testing.T) {
	identity, _ := actorRetainedCatalogsForTestV2(t)
	candidate, err := BuildActorDeadlineInternalOwnerNativeCandidateV2(identity)
	if err != nil {
		t.Fatal(err)
	}
	if err := ValidateActorDeadlineInternalOwnerNativeCandidateV2(candidate, identity); err != nil {
		t.Fatal(err)
	}
	object, err := candidate.ObjectV2()
	if err != nil {
		t.Fatal(err)
	}
	if len(object.Data) != 192 || !bytes.Equal(object.Data, make([]byte, 192)) ||
		len(object.RData) != 224 ||
		object.RDataAlign != 64 {
		t.Fatal("private source or frozen identity span differs")
	}
	sites := candidate.EntrySitesV2()
	if len(sites) != 7 {
		t.Fatal("private owner entry inventory differs")
	}
	expected := []string{
		ActorDeadlineInternalOwnerCreateSymbolV2,
		ActorDeadlineInternalOwnerControlAdmitSymbolV2,
		ActorDeadlineInternalOwnerTimerAdmitSymbolV2,
		ActorDeadlineInternalOwnerVerifySymbolV2,
		ActorDeadlineInternalOwnerQuiesceSymbolV2,
		ActorDeadlineInternalOwnerRetireSymbolV2,
		ActorDeadlineInternalOwnerSourceGetSymbolV2,
	}
	for index, site := range sites {
		if site.EntrySymbol != expected[index] ||
			binary.LittleEndian.Uint64(
				object.Code[site.ExpectedContinuationImmediate:site.ExpectedContinuationImmediate+8],
			) != 0 {
			t.Fatal("private entry origin differs or was prebound")
		}
		found := 0
		for _, symbol := range object.Symbols {
			if symbol.Name == site.EntrySymbol {
				if symbol.Section != tobj.SymbolSectionCodeV1 || symbol.Offset != site.EntryOffset ||
					!symbol.HasSignature ||
					symbol.ParamSlots != 0 ||
					symbol.ReturnSlots != 1 {
					t.Fatal("private noarg ABI differs")
				}
				found++
			}
		}
		if found != 1 {
			t.Fatal("private entry symbol is absent or duplicated")
		}
		for _, call := range site.Calls {
			if binary.LittleEndian.Uint64(
				object.Code[call.ExpectedTargetImmediate:call.ExpectedTargetImmediate+8],
			) != 0 ||
				object.Code[call.CallDisplacement-1] != 0xe8 ||
				binary.LittleEndian.Uint32(object.Code[call.CallDisplacement:call.CallDisplacement+4]) != 0 {
				t.Fatal("external native getter was prebound or is not a real E8")
			}
			for _, reloc := range object.Relocs {
				if reloc.At == call.CallDisplacement {
					t.Fatal("ordinary relocation can substitute a privileged getter")
				}
			}
		}
	}
	create := sites[0]
	if create.FrameDelta != 104 || create.GetterFrameDelta != 184 || len(create.Calls) != 2 ||
		create.Calls[0].TargetSymbol != actorDeadlineOwnerWitnessGetterV2 ||
		create.Calls[1].TargetSymbol != actorDeadlineOwnerLiveGetterV2 {
		t.Fatal("actual create/getter frame chain differs")
	}
	for _, field := range []uint32{
		create.ExpectedReactorStartContinuationImmediate,
		create.ExpectedEntryChildrenContinuationImmediate,
	} {
		if field == 0 || binary.LittleEndian.Uint64(object.Code[field:field+8]) != 0 {
			t.Fatal("upstream saved E8 origin was omitted or prebound")
		}
	}
	for _, reloc := range object.Relocs {
		if reloc.Kind == tobj.RelocCallRel32 || reloc.Kind == tobj.RelocBSSDisp32 {
			t.Fatal("unowned external CALL or storage appeared")
		}
	}
	// These13 continuations are observations of actual emitted CALLs. Names
	// alone do not bind an issued role or authorize native execution.
	seen := map[string]bool{}
	for _, site := range sites {
		for _, call := range site.Calls {
			if call.TargetSymbol == actorDeadlineOwnerLiveGetterV2 {
				if call.ReturnSymbol == "" || seen[call.ReturnSymbol] {
					t.Fatal("live continuation is missing or duplicated")
				}
				seen[call.ReturnSymbol] = true
				count := 0
				for _, symbol := range object.Symbols {
					if symbol.Name == call.ReturnSymbol {
						count++
						if symbol.Section != tobj.SymbolSectionCodeV1 || symbol.Offset != call.CallDisplacement+4 {
							t.Fatal("live symbol is not the actual E8 continuation")
						}
					}
				}
				if count != 1 {
					t.Fatal("live continuation symbol differs")
				}
			}
		}
	}
	if len(seen) != 13 {
		t.Fatal("finite live source inventory differs")
	}
	for _, name := range []string{
		"create_end",
		"control_admit_begin",
		"control_admit_end",
		"timer_admit_begin",
		"timer_admit_end",
		"verify_begin",
		"verify_end",
		"quiesce_begin",
		"quiesce_end",
		"retire_begin",
		"retire_end",
		"source_get_begin",
		"source_get_end",
	} {
		if !seen["__tetra_kernel_deadline_internal_owner_live_"+name+"_return_candidate_v2"] {
			t.Fatal("finite live source omitted")
		}
	}
}

func TestActorDeadlineInternalOwnerNativeV2RefusalRestoresNormalStack(t *testing.T) {
	identity, _ := actorRetainedCatalogsForTestV2(t)
	candidate, err := BuildActorDeadlineInternalOwnerNativeCandidateV2(identity)
	if err != nil {
		t.Fatal(err)
	}
	object, err := candidate.ObjectV2()
	if err != nil {
		t.Fatal(err)
	}
	for index, site := range candidate.EntrySitesV2() {
		at := site.RefusalReturnOffset
		if index == 6 {
			if !bytes.Equal(object.Code[at:at+2], []byte{0x31, 0xc0}) {
				t.Fatal("getter refusal is not zero")
			}
		} else {
			if object.Code[at] != 0xb8 ||
				binary.LittleEndian.Uint32(object.Code[at+1:at+5]) != uint32(runtimeabi.ExecStatusBusyV1) {
				t.Fatal("status refusal is not BUSY")
			}
		}
		if !bytes.Equal(
			object.Code[site.NormalEpilogueOffset:site.NormalEpilogueOffset+3],
			[]byte{0x48, 0x81, 0xc4},
		) ||
			site.NormalEpilogueOffset <= at {
			t.Fatal("refusal lost normal stack epilogue")
		}
	}
}

func TestActorDeadlineInternalOwnerNativeV2ReturnedViewsCannotIssueAuthority(t *testing.T) {
	identity, _ := actorRetainedCatalogsForTestV2(t)
	candidate, err := BuildActorDeadlineInternalOwnerNativeCandidateV2(identity)
	if err != nil {
		t.Fatal(err)
	}
	object, err := candidate.ObjectV2()
	if err != nil {
		t.Fatal(err)
	}
	sites := candidate.EntrySitesV2()
	object.Code[0] ^= 1
	object.Data[0] = 5
	object.RData[0] ^= 1
	sites[0].FrameDelta = 0
	sites[0].Calls[0].TargetSymbol = "caller.getter"
	fresh, err := candidate.ObjectV2()
	if err != nil {
		t.Fatal(err)
	}
	if fresh.Code[0] == object.Code[0] || fresh.Data[0] != 0 || fresh.RData[0] == object.RData[0] ||
		candidate.EntrySitesV2()[0].FrameDelta != 104 ||
		candidate.EntrySitesV2()[0].Calls[0].TargetSymbol != actorDeadlineOwnerWitnessGetterV2 {
		t.Fatal("a returned view aliases native construction")
	}
	if err := ValidateActorDeadlineInternalOwnerNativeCandidateV2(candidate, identity); err != nil {
		t.Fatal(err)
	}
}

func TestActorDeadlineInternalOwnerNativeV2PostGetterSnapshots(t *testing.T) {
	identity, _ := actorRetainedCatalogsForTestV2(t)
	candidate, err := BuildActorDeadlineInternalOwnerNativeCandidateV2(identity)
	if err != nil {
		t.Fatal(err)
	}
	object, err := candidate.ObjectV2()
	if err != nil {
		t.Fatal(err)
	}
	for _, index := range []int{3, 4, 5, 6} {
		site := candidate.EntrySitesV2()[index]
		var end uint32
		for _, call := range site.Calls {
			if call.TargetSymbol == actorDeadlineOwnerLiveGetterV2 && call.ReturnSymbol != "" &&
				bytes.HasSuffix([]byte(call.ReturnSymbol), []byte("_end_return_candidate_v2")) {
				end = call.CallDisplacement + 4
			}
		}
		if end == 0 || site.FinalPostGetterChecksOffset <= end ||
			site.FinalSnapshotEndOffset <= site.FinalPostGetterChecksOffset ||
			site.FinalSnapshotEndOffset >= site.RefusalReturnOffset {
			t.Fatal("final snapshot is not after actual live getter")
		}
		count := 1
		if index == 4 {
			count = 2
		}
		for i := 0; i < count; i++ {
			at := site.FinalTableCensusOffsets[i]
			if at <= site.FinalPostGetterChecksOffset || at >= site.FinalSnapshotEndOffset {
				t.Fatal("final branch omitted complete table census")
			}
		}
		if object.Code[end-5] != 0xe8 {
			t.Fatal("end continuation is not a genuine E8")
		}
	}
	for _, edit := range []func(*ActorDeadlineInternalOwnerNativeCandidateV2){
		func(c *ActorDeadlineInternalOwnerNativeCandidateV2) { c.sites[3].FinalPostGetterChecksOffset++ },
		func(c *ActorDeadlineInternalOwnerNativeCandidateV2) { c.sites[4].FinalTableCensusOffsets[1]++ },
		func(c *ActorDeadlineInternalOwnerNativeCandidateV2) { c.sites[5].FinalSnapshotEndOffset++ },
	} {
		changed := *candidate
		changed.sites = candidate.EntrySitesV2()
		edit(&changed)
		if ValidateActorDeadlineInternalOwnerNativeCandidateV2(&changed, identity) == nil {
			t.Fatal("final snapshot fact mutation accepted")
		}
	}
}

func TestActorDeadlineInternalOwnerNativeV2ReplaysEveryOriginField(t *testing.T) {
	identity, _ := actorRetainedCatalogsForTestV2(t)
	candidate, err := BuildActorDeadlineInternalOwnerNativeCandidateV2(identity)
	if err != nil {
		t.Fatal(err)
	}
	mutations := []struct {
		name string
		edit func(*ActorDeadlineInternalOwnerNativeCandidateV2)
	}{
		{"entry", func(c *ActorDeadlineInternalOwnerNativeCandidateV2) { c.sites[0].EntryOffset++ }},
		{
			"saved continuation",
			func(
				c *ActorDeadlineInternalOwnerNativeCandidateV2,
			) {
				c.sites[0].ExpectedContinuationImmediate++
			},
		},
		{"upstream start", func(c *ActorDeadlineInternalOwnerNativeCandidateV2) {
			c.sites[0].ExpectedReactorStartContinuationImmediate++
		}},
		{"upstream coordinator", func(c *ActorDeadlineInternalOwnerNativeCandidateV2) {
			c.sites[0].ExpectedEntryChildrenContinuationImmediate++
		}},
		{"frame", func(c *ActorDeadlineInternalOwnerNativeCandidateV2) { c.sites[0].FrameDelta = 96 }},
		{
			"getter frame",
			func(c *ActorDeadlineInternalOwnerNativeCandidateV2) { c.sites[0].GetterFrameDelta = 88 },
		},
		{"getter target", func(c *ActorDeadlineInternalOwnerNativeCandidateV2) {
			c.sites[0].Calls[0].TargetSymbol = "caller.getter"
		}},
		{
			"getter marker",
			func(
				c *ActorDeadlineInternalOwnerNativeCandidateV2,
			) {
				c.sites[0].Calls[0].ExpectedTargetImmediate++
			},
		},
		{
			"getter E8",
			func(c *ActorDeadlineInternalOwnerNativeCandidateV2) { c.sites[0].Calls[0].CallDisplacement++ },
		},
		{"live return", func(c *ActorDeadlineInternalOwnerNativeCandidateV2) {
			c.sites[0].Calls[1].ReturnSymbol = "caller.return"
		}},
		{
			"refusal return",
			func(c *ActorDeadlineInternalOwnerNativeCandidateV2) { c.sites[0].RefusalReturnOffset++ },
		},
		{
			"epilogue",
			func(c *ActorDeadlineInternalOwnerNativeCandidateV2) { c.sites[0].NormalEpilogueOffset++ },
		},
		{"identity", func(c *ActorDeadlineInternalOwnerNativeCandidateV2) { c.identityDigest[0] ^= 1 }},
		{"wire", func(c *ActorDeadlineInternalOwnerNativeCandidateV2) { c.wire[len(c.wire)/2] ^= 1 }},
	}
	for _, mutation := range mutations {
		t.Run(mutation.name, func(t *testing.T) {
			changed := *candidate
			changed.wire = append([]byte(nil), candidate.wire...)
			changed.sites = candidate.EntrySitesV2()
			mutation.edit(&changed)
			if ValidateActorDeadlineInternalOwnerNativeCandidateV2(&changed, identity) == nil {
				t.Fatal("unreplayed native origin accepted")
			}
		})
	}
}
