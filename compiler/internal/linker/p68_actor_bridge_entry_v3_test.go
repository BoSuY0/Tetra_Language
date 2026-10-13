package linker

import (
	"bytes"
	"encoding/binary"
	"testing"

	"tetra_language/compiler/internal/buildruntime/memrt"
	"tetra_language/compiler/internal/buildruntime/trustedunits"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/linker/linkcore"
	"tetra_language/compiler/internal/runtimeobjecttrust"
)

func p68ActorBridgeEntryFixtureV3(
	t *testing.T,
) (*linkcore.Result, *tobj.Object, *tobj.Object, *tobj.Object, runtimeTrustActorBridgeEntryStubV2) {
	t.Helper()
	provider, err := memrt.BuildLinuxX64V2FullObject()
	if err != nil {
		t.Fatal(err)
	}
	maintenance, err := memrt.BuildLinuxX64ActorMaintenanceObject(false)
	if err != nil {
		t.Fatal(err)
	}
	bridge, err := trustedunits.BuildActorRuntimeEntryBridgeObjectV2()
	if err != nil {
		t.Fatal(err)
	}
	root, err := trustedunits.BuildActorRuntimeRootBootstrapObjectV2()
	if err != nil {
		t.Fatal(err)
	}
	actor, err := trustedunits.BuildActorTaskOwnerBootstrapObjectV2()
	if err != nil {
		t.Fatal(err)
	}
	profile, err := tobj.NewObjectRequirementProfileV1(
		"linux-x64", tobj.ObjectRequirementKernelMemrtV1|tobj.ObjectRequirementOwnerActorTaskV1,
	)
	if err != nil {
		t.Fatal(err)
	}
	main := &tobj.Object{
		Target: "linux-x64", Module: "p68-actor-entry-probe",
		RequirementProfile: &profile, Code: []byte{0x31, 0xc0, 0xc3},
		Symbols: []tobj.Symbol{{
			Name: "main", Section: tobj.SymbolSectionCodeV1,
			HasSignature: true, ReturnSlots: 1,
		}},
	}
	plan, err := linkcore.PrepareRuntimeTrustPlanV1(
		runtimeobjecttrust.ProfileKernelCombined, provider,
	)
	if err != nil {
		t.Fatal(err)
	}
	stub, err := emitKernelMemrtRuntimeTrustEntryStubSysVUnixX64ActorBridgeV2(
		60, 0, defaultKernelMemrtEntryConfigV1(),
	)
	if err != nil {
		t.Fatal(err)
	}
	ordinary, err := linkcore.LinkX64ObjectsWithRuntimeTrustPlanV1(
		plan, []*tobj.Object{main, provider, maintenance, bridge, root, actor},
		"main", stub.V1.code, stub.V1.mainCallAt, 0, 0,
	)
	if err != nil {
		t.Fatal(err)
	}
	return ordinary, bridge, root, actor, stub
}

func TestP68ActorBridgeEntryCandidateV3BindsActualOrdinaryCall(t *testing.T) {
	result, bridge, root, actor, stub := p68ActorBridgeEntryFixtureV3(t)
	original := append([]byte(nil), result.Text...)
	candidate, err := buildP68ActorBridgeEntryCandidateV3(
		result, "main", 0, defaultKernelMemrtEntryConfigV1(), bridge, root, actor,
	)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(result.Text, original) {
		t.Fatal("candidate changed the retained ordinary Result")
	}
	if candidate.bridgeCallAt != stub.ActorBridgeCallAt ||
		candidate.bridgeTarget != result.Symbols[trustedunits.ActorRuntimeEntryBridgeSymbolV2] ||
		p68EntryRel32TargetV3(candidate.code, candidate.bridgeCallAt) != int64(candidate.bridgeTarget) {
		t.Fatal("candidate CALL missed the retained bridge")
	}
	if candidate.code[stub.AdmissionDenyAt-1] != 0xe9 {
		t.Fatal("candidate removed unconditional admission denial")
	}
	fatalAt := stub.AdmissionDenyAt + 4 + int(int32(binary.LittleEndian.Uint32(
		candidate.code[stub.AdmissionDenyAt:stub.AdmissionDenyAt+4],
	)))
	if fatalAt < stub.V1.workerAttachAt || fatalAt+5 > len(candidate.code) ||
		!bytes.Equal(candidate.code[fatalAt:fatalAt+5], []byte{0xbf, 70, 0, 0, 0}) {
		t.Fatal("candidate denial missed the fatal exit")
	}
	clone := candidate.codeCopyV3()
	clone[candidate.bridgeCallAt] ^= 1
	if bytes.Equal(clone, candidate.code) || !bytes.Equal(result.Text, original) {
		t.Fatal("candidate Code copy aliases retained state")
	}
}

func TestP68ActorBridgeEntryCandidateV3RejectsSubstitution(t *testing.T) {
	for _, test := range []struct {
		name   string
		mutate func(*linkcore.Result, *tobj.Object, *tobj.Object, runtimeTrustActorBridgeEntryStubV2)
	}{
		{
			"ordinary entry byte",
			func(result *linkcore.Result, _, _ *tobj.Object, _ runtimeTrustActorBridgeEntryStubV2) {
				result.Text[0] ^= 1
			},
		},
		{
			"main target",
			func(result *linkcore.Result, _, _ *tobj.Object, stub runtimeTrustActorBridgeEntryStubV2) {
				result.Text[stub.V1.mainCallAt] ^= 1
			},
		},
		{
			"bridge prepatch",
			func(result *linkcore.Result, _, _ *tobj.Object, stub runtimeTrustActorBridgeEntryStubV2) {
				result.Text[stub.ActorBridgeCallAt] = 1
			},
		},
		{
			"fatal guard",
			func(result *linkcore.Result, _, _ *tobj.Object, stub runtimeTrustActorBridgeEntryStubV2) {
				result.Text[stub.AdmissionDenyAt-1] = 0x90
			},
		},
		{
			"bridge source",
			func(_ *linkcore.Result, bridge, _ *tobj.Object, _ runtimeTrustActorBridgeEntryStubV2) {
				bridge.Code[0] ^= 1
			},
		},
		{
			"final bridge Code",
			func(result *linkcore.Result, _, _ *tobj.Object, _ runtimeTrustActorBridgeEntryStubV2) {
				result.Text[result.Symbols[trustedunits.ActorRuntimeEntryBridgeSymbolV2]] ^= 1
			},
		},
		{
			"bridge data",
			func(result *linkcore.Result, _, _ *tobj.Object, _ runtimeTrustActorBridgeEntryStubV2) {
				result.Data[result.DataSymbols[trustedunits.ActorRuntimeEntrySourceSymbolV2]] = 1
			},
		},
		{
			"extra bridge import",
			func(result *linkcore.Result, _, _ *tobj.Object, _ runtimeTrustActorBridgeEntryStubV2) {
				result.ImportCalls = append(result.ImportCalls, linkcore.ImportCallRel32Reloc{
					At: result.Symbols[trustedunits.ActorRuntimeEntryBridgeSymbolV2], Name: "foreign",
				})
			},
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			result, bridge, root, actor, stub := p68ActorBridgeEntryFixtureV3(t)
			test.mutate(result, bridge, root, stub)
			if _, err := buildP68ActorBridgeEntryCandidateV3(
				result, "main", 0, defaultKernelMemrtEntryConfigV1(), bridge, root, actor,
			); err == nil {
				t.Fatal("changed entry or retained bridge source was accepted")
			}
		})
	}
	result, _, root, actor, _ := p68ActorBridgeEntryFixtureV3(t)
	unretained, err := trustedunits.BuildActorRuntimeEntryBridgeObjectV2()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := buildP68ActorBridgeEntryCandidateV3(
		result, "main", 0, defaultKernelMemrtEntryConfigV1(), unretained, root, actor,
	); err == nil {
		t.Fatal("identical unretained bridge was accepted")
	}
}
