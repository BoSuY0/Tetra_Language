package execkernel

import (
	"bytes"
	"encoding/binary"
	"testing"

	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeabi"
)

func TestActorDeadlineSourceV3ColdImageFullGeometry(t *testing.T) {
	image := actorDeadlineColdImageV3()
	if len(image) != 548864 {
		t.Fatal("deadline extent differs")
	}
	word := func(offset int) uint64 { return binary.LittleEndian.Uint64(image[offset : offset+8]) }
	if word(0) != (1<<16)|1 || word(40) != 1 || word(1160) != 1 || word(1168) != 1 ||
		word(1176) != 1<<16 {
		t.Fatal("cold full-generation controls differ")
	}
	layout := runtimeabi.ExecutionKernelLayoutDigestBytesV1()
	if !bytes.Equal(image[56:88], layout[:]) {
		t.Fatal("Kernel layout digest differs")
	}
	if binary.LittleEndian.Uint32(image[1144:1148]) != ^uint32(0) ||
		binary.LittleEndian.Uint32(image[1148:1152]) != 0x80800 {
		t.Fatal("unset FD/flags differ")
	}
	for _, offset := range []int{8, 16, 1128, 1136} {
		if word(offset) != 0 {
			t.Fatal("cold image invented FD capability")
		}
	}
	for node := 0; node < 4097; node++ {
		base := 4096 + node*128
		for offset := 0; offset < 128; offset += 8 {
			want := uint64(0)
			switch offset {
			case 0:
				want = 256
			case 8, 48:
				want = 4
			case 88:
				want = 65536
			}
			if word(base+offset) != want {
				t.Fatalf("node%d word%d=%#x want%#x", node, offset, word(base+offset), want)
			}
		}
	}
	if !bytes.Equal(image[4096+4097*128:], make([]byte, len(image)-(4096+4097*128))) {
		t.Fatal("heap/padding/tail dirty")
	}
	// Clear only fields the closed cold constructor writes, then prove every
	// remaining byte is zero. This includes both65-word bitmaps and header tail.
	for _, rangeBytes := range [][2]int{
		{0, 8},
		{40, 48},
		{56, 88},
		{1144, 1152},
		{1160, 1184},
		{4096, 4096 + 4097*128},
	} {
		clear(image[rangeBytes[0]:rangeBytes[1]])
	}
	if !bytes.Equal(image, make([]byte, len(image))) {
		t.Fatal("unowned cold payload")
	}
}

func TestActorDeadlineSourceV3UnboundAndNonAdmitting(t *testing.T) {
	identity, bindings := actorRetainedCatalogsForTestV2(t)
	candidate, err := BuildActorDeadlineSourceNativeCandidateV3(identity, bindings)
	if err != nil {
		t.Fatal(err)
	}
	if err := ValidateActorDeadlineSourceNativeCandidateV3(candidate, identity, bindings); err != nil {
		t.Fatal(err)
	}
	object, err := candidate.ObjectV3()
	if err != nil {
		t.Fatal(err)
	}
	if len(object.Data) != 192 || !bytes.Equal(object.Data, make([]byte, 192)) ||
		object.RDataAlign != 4096 || !bytes.Equal(object.RData, actorDeadlineColdImageV3()) {
		t.Fatal("source/cold image differs")
	}
	for _, site := range candidate.EntrySitesV3() {
		if binary.LittleEndian.Uint64(
			object.Code[site.ExpectedContinuationImmediate:site.ExpectedContinuationImmediate+8],
		) != 0 {
			t.Fatal("source continuation prebound")
		}
		facts := site.AttachedMainFacts
		if facts.RetainedFrameDelta != 128 ||
			facts.InstructionOffset <= site.ExpectedContinuationImmediate ||
			facts.FirstFSReadOffset <= facts.RawFSSyscallOffset ||
			facts.CodeEndOffset <= facts.FinalBindingStateLoadOffset ||
			binary.LittleEndian.Uint32(
				object.Code[facts.FrameDisplacementOffset:facts.FrameDisplacementOffset+4],
			) != 128 {
			t.Fatal("actual attached-main frame/FS guard differs")
		}
	}
	for _, reloc := range object.Relocs {
		if reloc.Kind == tobj.RelocCallRel32 {
			t.Fatal("arbitrary external function relocation")
		}
	}
	create := candidate.EntrySitesV3()[0]
	if object.Code[create.MemoryCreateCallDisplacement-1] != 0xe8 ||
		binary.LittleEndian.Uint32(
			object.Code[create.MemoryCreateCallDisplacement:create.MemoryCreateCallDisplacement+4],
		) != 0 ||
		binary.LittleEndian.Uint64(
			object.Code[create.ExpectedMemoryCreateImmediate:create.ExpectedMemoryCreateImmediate+8],
		) != 0 {
		t.Fatal("Memory create gate differs")
	}
	finalize := candidate.EntrySitesV3()[2]
	for _, edge := range [][2]uint32{
		{finalize.ExpectedFDVerifyImmediate, finalize.FDVerifyCallDisplacement},
		{finalize.ExpectedFDVerifyRecheckImmediate, finalize.FDVerifyRecheckCallDisplacement},
		{finalize.ExpectedFDCapabilityGetterImmediate, finalize.FDCapabilityGetterCallDisplacement},
		{finalize.ExpectedFDRegistrationGetterImmediate, finalize.FDRegistrationGetterCallDisplacement},
		{finalize.ExpectedMemoryMarkImmediate, finalize.MemoryMarkCallDisplacement},
	} {
		if object.Code[edge[1]-1] != 0xe8 ||
			binary.LittleEndian.Uint32(object.Code[edge[1]:edge[1]+4]) != 0 ||
			binary.LittleEndian.Uint64(object.Code[edge[0]:edge[0]+8]) != 0 {
			t.Fatal("FD/mark origin prebound or not real E8")
		}
	}
	markReturnCount := 0
	for _, symbol := range object.Symbols {
		if symbol.Name == ActorDeadlineMemoryMarkReturnSymbolV3 {
			markReturnCount++
			if symbol.Section != tobj.SymbolSectionCodeV1 ||
				symbol.Offset != finalize.MemoryMarkCallDisplacement+4 {
				t.Fatal("mark return is not actual E8 continuation")
			}
		}
	}
	if markReturnCount != 1 {
		t.Fatal("actual mark return missing or duplicate")
	}
	if finalize.FDVerifyRecheckCallDisplacement <= finalize.FDRegistrationGetterCallDisplacement ||
		finalize.MemoryMarkCallDisplacement <= finalize.FDVerifyRecheckCallDisplacement {
		t.Fatal("native FD recheck does not precede Memory mark")
	}
	object.RData[0] ^= 1
	fresh, err := candidate.ObjectV3()
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Equal(object.RData, fresh.RData) {
		t.Fatal("RData aliases retained constructor")
	}
}

func TestActorDeadlineSourceV3RejectsConstructionMutation(t *testing.T) {
	identity, bindings := actorRetainedCatalogsForTestV2(t)
	candidate, err := BuildActorDeadlineSourceNativeCandidateV3(identity, bindings)
	if err != nil {
		t.Fatal(err)
	}
	changed := *candidate
	changed.wire = append([]byte(nil), candidate.wire...)
	changed.wire[len(changed.wire)/2] ^= 1
	if ValidateActorDeadlineSourceNativeCandidateV3(&changed, identity, bindings) == nil {
		t.Fatal("changed source/image accepted")
	}
	changed = *candidate
	changed.sites[0].MemoryCreateCallDisplacement++
	if ValidateActorDeadlineSourceNativeCandidateV3(&changed, identity, bindings) == nil {
		t.Fatal("changed Memory call origin accepted")
	}
	changed = *candidate
	changed.sites[2].InternalFDControlImmediate[0]++
	if ValidateActorDeadlineSourceNativeCandidateV3(&changed, identity, bindings) == nil {
		t.Fatal("changed internal capability reference guard accepted")
	}
	changed = *candidate
	changed.sites[0].AttachedMainFacts.RetainedFrameDelta++
	if ValidateActorDeadlineSourceNativeCandidateV3(&changed, identity, bindings) == nil {
		t.Fatal("changed attached frame source accepted")
	}
	if _, err := BuildActorDeadlineSourceNativeCandidateV3(nil, bindings); err == nil {
		t.Fatal("missing identity accepted")
	}
}

func TestActorDeadlineSourceV3ConditionalPublicationAndNormalRefusal(t *testing.T) {
	identity, bindings := actorRetainedCatalogsForTestV2(t)
	candidate, err := BuildActorDeadlineSourceNativeCandidateV3(identity, bindings)
	if err != nil {
		t.Fatal(err)
	}
	object, err := candidate.ObjectV3()
	if err != nil {
		t.Fatal(err)
	}
	for index, site := range candidate.EntrySitesV3() {
		from, to := uint64(1), uint64(2)
		if index == 2 {
			from, to = 2, 3
		}
		if site.PublicationFrom != from || site.PublicationTo != to ||
			binary.LittleEndian.Uint64(
				object.Code[site.PublicationExpectedImmediate:site.PublicationExpectedImmediate+8],
			) != from ||
			binary.LittleEndian.Uint64(
				object.Code[site.PublicationValueImmediate:site.PublicationValueImmediate+8],
			) != to ||
			!bytes.Equal(
				object.Code[site.PublicationCASOffset:site.PublicationCASOffset+5],
				[]byte{0xf0, 0x49, 0x0f, 0xb1, 0x0b},
			) {
			t.Fatal("source phase is not conditional full CAS")
		}
		branch := site.PublicationCASOffset + 5
		if !bytes.Equal(object.Code[branch:branch+2], []byte{0x0f, 0x85}) ||
			int64(
				branch+6,
			)+int64(
				int32(binary.LittleEndian.Uint32(object.Code[branch+2:branch+6])),
			) != int64(
				site.RefusalReturnOffset,
			) {
			t.Fatal("publication conflict does not retain/refuse")
		}
		if object.Code[site.RefusalReturnOffset] != 0xb8 ||
			binary.LittleEndian.Uint32(
				object.Code[site.RefusalReturnOffset+1:site.RefusalReturnOffset+5],
			) != uint32(
				runtimeabi.ExecStatusInvalidStateV1,
			) ||
			!bytes.Equal(
				object.Code[site.NormalEpilogueOffset:site.NormalEpilogueOffset+4],
				[]byte{0x48, 0x83, 0xc4, 32},
			) {
			t.Fatal("partial refusal loses normal stack or status")
		}
	}
	for _, edit := range []func(*ActorDeadlineSourceNativeCandidateV3){
		func(c *ActorDeadlineSourceNativeCandidateV3) { c.sites[0].PublicationFrom++ },
		func(c *ActorDeadlineSourceNativeCandidateV3) { c.sites[1].PublicationCASOffset++ },
		func(c *ActorDeadlineSourceNativeCandidateV3) { c.sites[2].PublicationValueImmediate++ },
	} {
		changed := *candidate
		edit(&changed)
		if ValidateActorDeadlineSourceNativeCandidateV3(&changed, identity, bindings) == nil {
			t.Fatal("unreplayed publication accepted")
		}
	}
}

func TestActorDeadlineSourceV3RealProducerRefcountAgreement(t *testing.T) {
	identity, bindings := actorRetainedCatalogsForTestV2(t)
	candidate, err := BuildActorDeadlineSourceNativeCandidateV3(identity, bindings)
	if err != nil {
		t.Fatal(err)
	}
	consumer, err := candidate.ObjectV3()
	if err != nil {
		t.Fatal(err)
	}
	producer, err := BuildActorReactorFDOwnerNativeCandidateV3()
	if err != nil {
		t.Fatal(err)
	}
	sites, err := ActorReactorFDOwnerNativeCandidateSitesV3()
	if err != nil {
		t.Fatal(err)
	}
	row := candidate.EntrySitesV3()[2]
	for slot, publication := range []int{
		sites.ControlCapabilityOpenPublicationImmediateAt,
		sites.TimerCapabilityOpenPublicationImmediateAt,
	} {
		produced := binary.LittleEndian.Uint64(producer.Code[publication : publication+8])
		required := binary.LittleEndian.Uint64(
			consumer.Code[row.InternalFDControlImmediate[slot] : row.InternalFDControlImmediate[slot]+8],
		)
		if produced != 0x100000002 || required != produced {
			t.Fatal("actual private producer/consumer capOPEN references differ")
		}
		cmp := row.InternalFDControlCompareOffset[slot]
		if !bytes.Equal(consumer.Code[cmp:cmp+3], []byte{0x48, 0x39, 0xd0}) {
			t.Fatal("consumer lost full-word reference compare")
		}
		branch := row.InternalFDControlRefusalDisplacement[slot]
		if !bytes.Equal(consumer.Code[branch-2:branch], []byte{0x0f, 0x85}) ||
			int64(
				branch+4,
			)+int64(
				int32(binary.LittleEndian.Uint32(consumer.Code[branch:branch+4])),
			) != int64(
				row.RefusalReturnOffset,
			) {
			t.Fatal("unequal full control does not refuse")
		}
		// refs1 changes bits8..31. A full-width CMP followed directly by JNE
		// rejects this mutation. Registrations do not issue capability refs.
		if produced|0x100 == required {
			t.Fatal("refs1 mutation equals refs0 consumer")
		}
	}
}
