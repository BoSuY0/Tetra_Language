package buildruntime

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"testing"

	"tetra_language/compiler/internal/buildruntime/execkernel"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeabi"
)

func TestActorTaskMemoryRuntimeImageResourceSourceV3AuthenticStaticRow(t *testing.T) {
	source, err := BuildActorTaskMemoryRuntimeImageResourceSourceV3()
	if err != nil {
		t.Fatal(err)
	}
	object, err := source.ObjectV3()
	if err != nil {
		t.Fatal(err)
	}
	if err := ValidateActorTaskMemoryRuntimeImageResourceSourceV3(object); err != nil {
		t.Fatal(err)
	}
	reactor, err := execkernel.BuildActorReactorFDOwnerNativeCandidateV3()
	if err != nil {
		t.Fatal(err)
	}
	wire, err := tobj.MarshalObject(reactor)
	if err != nil {
		t.Fatal(err)
	}
	digest := sha256.Sum256(wire)
	if len(object.RData) != 192 || len(object.Data) != 0 || object.BSSBytes != 0 ||
		!bytes.Equal(object.RData[80:112], digest[:]) {
		t.Fatal("row does not bind the exact authentic reactor source")
	}
	for _, field := range []struct {
		offset int
		value  uint64
	}{
		{0, 0x000033494d525441}, {8, 3}, {16, 192}, {24, uint64(NativeOriginLocationOrdinaryV3)},
		{32, uint64(actorNativeReactorObjectV3)}, {40, execkernel.ActorReactorFDLogicalBytesV3},
		{48, uint64(reactor.BSSBytes)}, {56, execkernel.ActorReactorFDZeroTailBytesV3},
		{64, uint64(reactor.BSSAlign)}, {72, 1},
	} {
		if binary.LittleEndian.Uint64(object.RData[field.offset:]) != field.value {
			t.Fatalf("source field%d differs", field.offset)
		}
	}
	if binary.LittleEndian.Uint64(object.RData[40:])+binary.LittleEndian.Uint64(object.RData[56:]) !=
		binary.LittleEndian.Uint64(object.RData[48:]) {
		t.Fatal("logical extent and owned zero tail do not compose once")
	}
	contract := NativeOriginBindingContractDigestV2()
	policy := sha256.Sum256(
		[]byte("domain=domain:process\nplacement=static\ngrade=M2\nlifetime=image\ncredit=none\n"),
	)
	if !bytes.Equal(object.RData[112:144], contract[:]) ||
		!bytes.Equal(object.RData[144:176], policy[:]) ||
		!bytes.Equal(object.RData[176:], make([]byte, 16)) {
		t.Fatal("static policy/contract/reserved source changed")
	}
	// No final address, output digest, join state or dynamic debit is a row
	// field. The physical tail belongs to the single process-image extent.
}

func TestActorTaskMemoryRuntimeImageResourceSourceV3ExactGetterClosure(t *testing.T) {
	source, err := BuildActorTaskMemoryRuntimeImageResourceSourceV3()
	if err != nil {
		t.Fatal(err)
	}
	object, err := source.ObjectV3()
	if err != nil {
		t.Fatal(err)
	}
	sites, err := source.EntrySitesV3()
	if err != nil {
		t.Fatal(err)
	}
	if len(sites) != 1 || sites[0].EntryOffset != 0 || len(object.Symbols) != 2 ||
		object.Symbols[0].Name != ActorRuntimeImageResourceGetterSymbolV3 ||
		object.Symbols[0].ParamSlots != 0 || object.Symbols[0].ReturnSlots != 1 ||
		object.Symbols[1].Name != ActorRuntimeImageResourceRecordSymbolV3 ||
		object.Symbols[1].Section != tobj.SymbolSectionRDataV1 || object.Symbols[1].Offset != 0 {
		t.Fatal("getter noarg ABI or owned read-only record differs")
	}
	site := sites[0]
	if _, _, err := actorNativeTemplateV3(
		object.Code,
		site.ExpectedContinuationImmediateOffset,
		NativeOriginPatchMovAbs64V3,
	); err != nil {
		t.Fatal(err)
	}
	if binary.LittleEndian.Uint64(object.Code[site.ExpectedContinuationImmediateOffset:]) != 0 {
		t.Fatal("unbound getter can claim a caller")
	}
	var ownEntry, ownRecord int
	for _, relocation := range object.Relocs {
		if relocation.At == site.OwnEntryLEADisplacementOffset &&
			relocation.Kind == tobj.RelocFuncAddrDisp32 &&
			relocation.Name == ActorRuntimeImageResourceGetterSymbolV3 &&
			relocation.Addend == 0 {
			ownEntry++
		}
		if relocation.At == site.RecordAddressLEADisplacementOffset &&
			relocation.Kind == tobj.RelocRDataDisp32 &&
			relocation.Name == ActorRuntimeImageResourceRecordSymbolV3 &&
			relocation.Addend == 0 {
			ownRecord++
		}
	}
	if len(object.Relocs) != 2 || ownEntry != 1 || ownRecord != 1 {
		t.Fatal("getter returns caller data or an external RData target")
	}
	if site.OwnEntryLEADisplacementOffset >= site.RecordAddressLEADisplacementOffset {
		t.Fatal("record is reached before actual incoming E8 target check")
	}
	// Descriptive sites and detached bytes are not setters or permits.
	sites[0].ExpectedContinuationImmediateOffset++
	again, err := source.EntrySitesV3()
	if err != nil {
		t.Fatal(err)
	}
	if again[0] != site {
		t.Fatal("detached source facts retained an alias")
	}
	object.RData[0] ^= 1
	if err := source.VerifyV3(); err != nil {
		t.Fatal(err)
	}
	if ValidateActorTaskMemoryRuntimeImageResourceSourceV3(object) == nil {
		t.Fatal("detached changed row validated")
	}
}

func TestActorTaskMemoryRuntimeImageResourceSourceV3RejectSubstitution(t *testing.T) {
	source, err := BuildActorTaskMemoryRuntimeImageResourceSourceV3()
	if err != nil {
		t.Fatal(err)
	}
	object, err := source.ObjectV3()
	if err != nil {
		t.Fatal(err)
	}
	wire, err := tobj.MarshalObject(object)
	if err != nil {
		t.Fatal(err)
	}
	for _, mutation := range []struct {
		name string
		edit func(*tobj.Object)
	}{
		{"caller-gate", func(o *tobj.Object) { o.Code[2] = 1 }},
		{"getter-code", func(o *tobj.Object) { o.Code[len(o.Code)-1] ^= 1 }},
		{"source-sha", func(o *tobj.Object) { o.RData[80] ^= 1 }},
		{"physical-as-logical", func(o *tobj.Object) { copy(o.RData[40:48], o.RData[48:56]) }},
		{"tail-double-count", func(o *tobj.Object) {
			binary.LittleEndian.PutUint64(
				o.RData[48:],
				uint64(execkernel.ActorReactorFDPhysicalBytesV3)+execkernel.ActorReactorFDZeroTailBytesV3,
			)
		}},
		{"heap-policy", func(o *tobj.Object) { o.RData[144] ^= 1 }},
		{"reserved", func(o *tobj.Object) { o.RData[191] = 1 }},
		{"external-record", func(o *tobj.Object) { o.Relocs[1].Name = "__caller_supplied_record" }},
		{"rw-record", func(o *tobj.Object) {
			o.Data = append([]byte(nil), o.RData...)
			o.RData = nil
			o.Symbols[1].Section = tobj.SymbolSectionDataV1
		}},
		{
			"ordinary-index",
			func(o *tobj.Object) {
				binary.LittleEndian.PutUint64(
					o.RData[32:],
					uint64(actorNativeTerminalObjectV3),
				)
			},
		},
	} {
		t.Run(mutation.name, func(t *testing.T) {
			changed, err := tobj.ParseObject(wire)
			if err != nil {
				t.Fatal(err)
			}
			mutation.edit(changed)
			if ValidateActorTaskMemoryRuntimeImageResourceSourceV3(changed) == nil {
				t.Fatal("substituted static source accepted")
			}
		})
	}
	changed := &ActorTaskMemoryRuntimeImageResourceSourceV3{
		wire: append([]byte(nil), source.wire...),
		site: source.site,
	}
	changed.site.RecordAddressLEADisplacementOffset++
	if changed.VerifyV3() == nil {
		t.Fatal("changed replay-owned source site accepted")
	}
	if (*ActorTaskMemoryRuntimeImageResourceSourceV3)(nil).VerifyV3() == nil {
		t.Fatal("missing source accepted")
	}
	// These tests execute compiler constructors only. No fixture is native
	// join, final BSS placement, static accounting closure or reclaim evidence.
}

// Captured once by the sole runner from the genuine unmodified predecessor
// constructor. This fixed full-wire comparison is a regression input only;
// neither emitter reads it or derives native authority from these bytes.
func TestActorTaskMemoryRuntimeImageResourceSourceV3CapturedPredecessorWire(t *testing.T) {
	const expectedHex = "544f424a0a09006c696e75782d7836342e005f5f74657472615f6163746f725f72756e74696" +
		"d655f696d6167655f7265736f757263655f736f757263655f7633" +
		"0000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000" +
		"0000000000000000000000000000000000" +
		"2c0074657472612d6163746f722d72756e74696d652d696d6167652d7265736f757263652d736f757263652d763300" +
		"0000000000000000000000000000000000" +
		"1d000000000000007fea0300000000000100000000000000c2b351cfd1e87f5bea6dfa312671d0a5b6fc09e0ac438d" +
		"f5d51d204ba5cde87e0200000000000000" +
		"8211f85401d37de51375a81e1bfcd9b936f566b25660af352f804f1e8e2345210300000000000000591668f1d210e2" +
		"17c10f75cf769453a8b49746b8eceb10d1" +
		"7fc1d10831dcd4aa0400000000000000adf9b83af6b75c1a95b54953e240f183afe16aef8f4c1f88d99a442f495b36" +
		"340500000000000000ff8383db607e7469" +
		"528706d73eff60f491ed13ad5f8a55cae3f9cdbb10ecb8670600000000000000a3528d2dd68563f9976dc4e3c297a1" +
		"fda5a92e360363bf220c5e1ba337877064" +
		"07000000000000007388830e6fa9f9604bf27fcd935db87bb25f2e93cbc1f536717709b7d8a05c6108000000000000" +
		"006d939bb4dc0bd3e41fd4c0c9b8c28c21" +
		"fa6d564f93f9c0f427c7d78750a9d3df09000000000000002dc4ba34e8a91e8ee9bd3776a72e08577696ee5cee88ed" +
		"25447a65a57ec044d80a00000000000000" +
		"c0f3f64bee3187b08918adfec21ffc12f3c069e8dbfcb96850a06fff6f53b2730b00000000000000e4c96c549e46bb" +
		"f59a11aa6b1dc043b6975c836cbea7608a" +
		"a1bb320958c762600c0000000000000091baf082ea2cf652bf8bb26c8254469ea360f6afdddbe0498a1bfec2f1ff6a" +
		"b00d00000000000000ff1955e100fcdfec" +
		"afe53c6154d6aa0cddadf400c2cc32ab6056c5d2beea49270e000000000000002dc4ba34e8a91e8ee9bd3776a72e08" +
		"577696ee5cee88ed25447a65a57ec044d8" +
		"0f000000000000002dc4ba34e8a91e8ee9bd3776a72e08577696ee5cee88ed25447a65a57ec044d810000000000000" +
		"002dc4ba34e8a91e8ee9bd3776a72e0857" +
		"7696ee5cee88ed25447a65a57ec044d81200000000000000b4cb3583d3293f9aea64528901734c39b9130dc00f06fd" +
		"96a6054890a20b0e391300000000000000" +
		"ee98f479344bd81bc262eb922dd7354928886ce7d8455b467988d2dcc7e4b2d71400000000000000c846939b170000" +
		"3f0730eeb9baf1a4db15ebaefa5050eaba" +
		"4da3519523a2699715000000000000004a150112d20a9d47111971435bf459eeabd15cd6b55a39ce29f805e28e0fd7" +
		"271600000000000000605110d7ae26d417" +
		"87b439bdd8df62e41d66cc9df482970a61139d20758fecfa19000000000000009dccbce10806628db20111380ab7e4" +
		"25e67cdfa80c9df67c9b357195cbafbe06" +
		"1a00000000000000202fe4dbeafe1daa895b06502d60461673892ed1df6229a06533e330dbd5eb891b000000000000" +
		"00aaa5757729f33dcdf1d33a88e735364d" +
		"91da88e4239d9e0564fd629b393cf9931c00000000000000560b491822f05ba21e95e2b4b3d142c78ebb3f3002a9af" +
		"ce23a6c9522e3256411d00000000000000" +
		"e7ec2eff0b026dd4d81875eac09aab6d8eaa255c4317735bff545f34bce1b2731e000000000000007820822f8fc8a9" +
		"478617b625b6b292ff94d96d47e839d449" +
		"c1b51db089c7ee661f000000000000006fd4c6b2483d0f02353291bdf6b1b8a7795224cafac97590a417fbebcc6416" +
		"b4200000000000000038ea284a797e1d72" +
		"4fdf0979aeef7248d69eee5df0d8c2b1a7c5de5a88b935105000000049bb00000000000000004d85db0f843a000000" +
		"488b8424000000004c39d80f8529000000" +
		"8078fbe80f851f000000486348fc4801c1488d15000000004839d10f8508000000488d0500000000c331c0c3c00000" +
		"004154524d493300000300000000000000" +
		"c00000000000000002000000000000000b000000000000000088800000000000009080000000000000080000000000" +
		"0000100000000000000100000000000000" +
		"595a19967cef2816d50c30e30b541813920ba4c69e008696869e5fd1e32fe6d26ae06ffe9e5656df432392d5a29339" +
		"49d89bfc3214b4f95a4eacdfbefeb5f2f5" +
		"3515d5754c7dcdcc06eac81ee48b67de23857c98c1d8da6776133dc7277d1a55000000000000000000000000000000" +
		"0000000000000000000000000000000000" +
		"0200000029005f5f72746d5f6163746f725f72756e74696d655f696d6167655f7265736f757263655f6765745f7633" +
		"010000000001000000000100000000002c" +
		"005f5f72746d5f6163746f725f72756e74696d655f696d6167655f7265736f757263655f7265636f72645f76330200" +
		"0000000000000000000000000000020000" +
		"00043800000029005f5f72746d5f6163746f725f72756e74696d655f696d6167655f7265736f757263655f6765745f" +
		"76330000000007480000002c005f5f7274" +
		"6d5f6163746f725f72756e74696d655f696d6167655f7265736f757263655f7265636f72645f763300000000"
	want, err := hex.DecodeString(expectedHex)
	if err != nil {
		t.Fatal(err)
	}
	wantDigest := sha256.Sum256(want)
	if len(want) != 1900 ||
		hex.EncodeToString(
			wantDigest[:],
		) != "dedb2b632ff22aed0dd291fe79a9548ddb562978d2a25641c2c66f7b0cc80ed9" {
		t.Fatal("captured comparison bytes or hash changed")
	}
	source, err := BuildActorTaskMemoryRuntimeImageResourceSourceV3()
	if err != nil {
		t.Fatal(err)
	}
	object, err := source.ObjectV3()
	if err != nil {
		t.Fatal(err)
	}
	got, err := tobj.MarshalObject(object)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want) {
		t.Fatal("complete legacy wire changed after private resource factoring")
	}
	digest := sha256.Sum256(got)
	if hex.EncodeToString(
		digest[:],
	) != "dedb2b632ff22aed0dd291fe79a9548ddb562978d2a25641c2c66f7b0cc80ed9" {
		t.Fatal("captured full predecessor wire digest changed")
	}
}

func TestActorTaskMemoryRuntimeProcessImageResourceSourceV4AuthenticRecord(t *testing.T) {
	source, err := BuildActorTaskMemoryRuntimeProcessImageResourceSourceV4()
	if err != nil {
		t.Fatal(err)
	}
	object, err := source.ObjectV4()
	if err != nil {
		t.Fatal(err)
	}
	if err := ValidateActorTaskMemoryRuntimeProcessImageResourceSourceV4(object); err != nil {
		t.Fatal(err)
	}
	reactor, err := execkernel.BuildActorReactorFDOwnerProcessImageNativeCandidateV4()
	if err != nil {
		t.Fatal(err)
	}
	if err := execkernel.ValidateActorReactorFDOwnerProcessImageNativeCandidateV4(
		reactor,
	); err != nil {
		t.Fatal(err)
	}
	wire, err := tobj.MarshalObject(reactor)
	if err != nil {
		t.Fatal(err)
	}
	sourceDigest := sha256.Sum256(wire)
	if object.Module != "__tetra_actor_runtime_process_image_resource_source_v4" ||
		object.CompilerVersion != "tetra-actor-runtime-process-image-resource-source-v4" ||
		len(object.RData) != 192 ||
		object.RDataAlign != 64 ||
		len(object.Data) != 0 ||
		object.BSSBytes != 0 ||
		!bytes.Equal(object.RData[80:112], sourceDigest[:]) {
		t.Fatal("new record does not bind the real ProcessImage reactor and own read-only source")
	}
	want := [10]uint64{0x000034494d525441, 4, 192, 2, 11, 8423424, 8425472, 2048, 4096, 1}
	for index, value := range want {
		if binary.LittleEndian.Uint64(object.RData[index*8:]) != value {
			t.Fatal("fixed new record field changed")
		}
	}
	contract := runtimeabi.RuntimeProcessImageResourceNativeOriginDigestV2()
	policy := runtimeabi.RuntimeProcessImageResourcePolicyDigestV2()
	if !bytes.Equal(object.RData[112:144], contract[:]) ||
		!bytes.Equal(object.RData[144:176], policy[:]) ||
		!bytes.Equal(object.RData[176:], make([]byte, 16)) {
		t.Fatal("approved process-image policy, native contract or reserved tail differs")
	}
	legacy, err := execkernel.BuildActorReactorFDOwnerNativeCandidateV3()
	if err != nil {
		t.Fatal(err)
	}
	legacyWire, err := tobj.MarshalObject(legacy)
	if err != nil {
		t.Fatal(err)
	}
	if sha256.Sum256(legacyWire) == sourceDigest {
		t.Fatal("new row silently uses the legacy reactor wire")
	}
	// Actual source SHA and physical geometry grant no lifetime, NoEscape,
	// resource report, writer exclusion, getter binding or reclaim permission.
}

func TestActorTaskMemoryRuntimeProcessImageResourceSourceV4ExactGetterClosure(t *testing.T) {
	source, err := BuildActorTaskMemoryRuntimeProcessImageResourceSourceV4()
	if err != nil {
		t.Fatal(err)
	}
	object, err := source.ObjectV4()
	if err != nil {
		t.Fatal(err)
	}
	sites, err := source.EntrySitesV4()
	if err != nil {
		t.Fatal(err)
	}
	if len(sites) != 1 ||
		sites[0].EntryOffset != 0 ||
		len(object.Symbols) != 2 ||
		len(object.Relocs) != 2 ||
		object.Symbols[0].Name != ActorRuntimeProcessImageResourceGetterSymbolV4 ||
		object.Symbols[0].ParamSlots != 0 ||
		object.Symbols[0].ReturnSlots != 1 ||
		object.Symbols[1].Name != ActorRuntimeProcessImageResourceRecordSymbolV4 ||
		object.Symbols[1].Section != tobj.SymbolSectionRDataV1 ||
		object.Symbols[1].Offset != 0 {
		t.Fatal("new getter or actual owned record identity differs")
	}
	site := sites[0]
	if _, _, err := actorNativeTemplateV3(
		object.Code,
		site.ExpectedContinuationImmediateOffset,
		NativeOriginPatchMovAbs64V3,
	); err != nil {
		t.Fatal(err)
	}
	if binary.LittleEndian.Uint64(object.Code[site.ExpectedContinuationImmediateOffset:]) != 0 ||
		site.OwnEntryLEADisplacementOffset >= site.RecordAddressLEADisplacementOffset {
		t.Fatal("new unbound caller gate or E8-before-record ordering changed")
	}
	var ownEntry, ownRecord int
	for _, relocation := range object.Relocs {
		if relocation.At == site.OwnEntryLEADisplacementOffset &&
			relocation.Kind == tobj.RelocFuncAddrDisp32 &&
			relocation.Name == ActorRuntimeProcessImageResourceGetterSymbolV4 &&
			relocation.Addend == 0 {
			ownEntry++
		}
		if relocation.At == site.RecordAddressLEADisplacementOffset &&
			relocation.Kind == tobj.RelocRDataDisp32 &&
			relocation.Name == ActorRuntimeProcessImageResourceRecordSymbolV4 &&
			relocation.Addend == 0 {
			ownRecord++
		}
	}
	if ownEntry != 1 || ownRecord != 1 {
		t.Fatal("new getter resolves an external or mutable record")
	}
	sites[0].ExpectedContinuationImmediateOffset++
	again, err := source.EntrySitesV4()
	if err != nil {
		t.Fatal(err)
	}
	if again[0] != site {
		t.Fatal("new detached site facts retained aliases")
	}
	object.RData[0] ^= 1
	if err := source.VerifyV4(); err != nil {
		t.Fatal(err)
	}
	if ValidateActorTaskMemoryRuntimeProcessImageResourceSourceV4(object) == nil {
		t.Fatal("changed detached row accepted")
	}
}

func TestActorTaskMemoryRuntimeProcessImageResourceSourceV4RejectsLegacyAndSubstitution(
	t *testing.T,
) {
	source, err := BuildActorTaskMemoryRuntimeProcessImageResourceSourceV4()
	if err != nil {
		t.Fatal(err)
	}
	object, err := source.ObjectV4()
	if err != nil {
		t.Fatal(err)
	}
	wire, err := tobj.MarshalObject(object)
	if err != nil {
		t.Fatal(err)
	}
	legacy, err := BuildActorTaskMemoryRuntimeImageResourceSourceV3()
	if err != nil {
		t.Fatal(err)
	}
	legacyObject, err := legacy.ObjectV3()
	if err != nil {
		t.Fatal(err)
	}
	if ValidateActorTaskMemoryRuntimeImageResourceSourceV3(object) == nil ||
		ValidateActorTaskMemoryRuntimeProcessImageResourceSourceV4(legacyObject) == nil {
		t.Fatal("new/legacy constructor wire validators alias")
	}
	for _, mutation := range []struct {
		name string
		edit func(*tobj.Object)
	}{
		{"old-version", func(o *tobj.Object) { binary.LittleEndian.PutUint64(o.RData[8:], 3) }},
		{
			"old-magic",
			func(o *tobj.Object) { binary.LittleEndian.PutUint64(o.RData[0:], 0x000033494d525441) },
		},
		{"old-policy", func(o *tobj.Object) { copy(o.RData[144:176], legacyObject.RData[144:176]) }},
		{"old-source", func(o *tobj.Object) { copy(o.RData[80:112], legacyObject.RData[80:112]) }},
		{"caller-gate", func(o *tobj.Object) { o.Code[2] = 1 }},
		{"reserved", func(o *tobj.Object) { o.RData[191] = 1 }},
		{"external-record", func(o *tobj.Object) { o.Relocs[1].Name = "__caller_supplied_record" }},
		{"rw-record", func(o *tobj.Object) {
			o.Data = append([]byte(nil), o.RData...)
			o.RData = nil
			o.Symbols[1].Section = tobj.SymbolSectionDataV1
		}},
		{
			"tail-double-count",
			func(o *tobj.Object) { binary.LittleEndian.PutUint64(o.RData[48:], 8425472+2048) },
		},
		{"record-alignment", func(o *tobj.Object) { o.RDataAlign = 8 }},
	} {
		t.Run(mutation.name, func(t *testing.T) {
			changed, err := tobj.ParseObject(wire)
			if err != nil {
				t.Fatal(err)
			}
			mutation.edit(changed)
			if ValidateActorTaskMemoryRuntimeProcessImageResourceSourceV4(changed) == nil {
				t.Fatal("substituted process-image resource source accepted")
			}
		})
	}
	changed := &ActorTaskMemoryRuntimeProcessImageResourceSourceV4{
		wire: append([]byte(nil), source.wire...),
		site: source.site,
	}
	changed.site.RecordAddressLEADisplacementOffset++
	if changed.VerifyV4() == nil ||
		(*ActorTaskMemoryRuntimeProcessImageResourceSourceV4)(nil).VerifyV4() == nil {
		t.Fatal("changed or missing opaque new source accepted")
	}
	if _, _, err := buildActorTaskMemoryRuntimeImageResourceVariantV3(
		actorRuntimeImageResourceVariantV3(0),
	); err == nil {
		t.Fatal("unknown private variant accepted")
	}
}
