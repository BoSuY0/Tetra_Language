//go:build linux && amd64

package memrt

import (
	"context"
	"encoding/binary"
	"fmt"
	"os/exec"
	"testing"
	"time"

	"tetra_language/compiler/internal/actorprogram"
	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/buildruntime/actorprogramrt"
	"tetra_language/compiler/internal/buildruntime/trustedunits"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeabi"
)

const p68FixtureFrameV2 = 2048
const p68RootLocalV2 = 0
const p68ActorBaseLocalV2 = 8
const p68DomainLocalV2 = 16
const p68AuthorityLocalV2 = 24
const p68KernelLocalV2 = 32
const p68WorkerLocalV2 = 40
const p68TicketArenaLocalV2 = 48
const p68TLSLocalV2 = 56
const p68BindingLocalV2 = 64
const p68LocatorLocalV2 = 72
const p68SlotLocalV2 = 80
const p68TicketLocalV2 = 88
const p68RegistrySymbolV2 = "test_p68_program_registry_v2"

func TestLinuxX64P68ValidatorUsesRealMemoryQueryV2(t *testing.T) {
	full, err := BuildLinuxX64V2FullObject()
	if err != nil {
		t.Fatal(err)
	}
	maintenance, err := BuildLinuxX64ActorMaintenanceObject(false)
	if err != nil {
		t.Fatal(err)
	}
	root := maintenanceExactRootProbeForTest(t, full)
	query := actorBindingQueryFixtureV1(t, root)
	for _, kind := range []actorprogram.EntryKindV1{1, 2} {
		for _, ordinal := range []uint32{0, 4095} {
			for _, attack := range []string{"none", "process_pair", "closed_pair"} {
				t.Run(fmt.Sprintf("kind%d_slot%d_%s", kind, ordinal, attack), func(t *testing.T) {
					rdata := p68FixtureRDataV2(t, kind)
					main := actorTypedOwnerBindMainForTest(t, root, nil,
						func(e *x64.Emitter, relocs *[]tobj.Reloc, done *[]int) {
							task := kind == actorprogram.EntryKindTaskV1
							emitActorDomainRowForTest(e, task, ordinal, true, false)
							emitActorDomainOpenForTest(e, relocs, task, ordinal)
							emitLifecycleStatusCheckForTest(e,
								runtimeabi.MemoryRuntimeV2StatusOK, 90, done)
							emitActorDomainSavePairForTest(e)
							if attack == "closed_pair" {
								emitActorDomainCloseForTest(e, relocs, task, ordinal)
								emitLifecycleStatusCheckForTest(e,
									runtimeabi.MemoryRuntimeV2StatusOK, 91, done)
							}
							emitP68RealQueryExerciseV2(e, relocs, done, ordinal, rdata, attack)
							// Fixture terminal publication is explicit. This is not the
							// production Actor scheduler or its shutdown proof.
							emitActorDomainUnlockedForTest(e, done)
							emitActorDomainRowForTest(e, task, ordinal, true, true)
							emitActorDomainCloseForTest(e, relocs, task, ordinal)
							emitLifecycleStatusCheckForTest(e,
								runtimeabi.MemoryRuntimeV2StatusOK, 92, done)
							emitActorDomainPairForTest(e, ordinal, true, done)
							emitTestMovRegRsp(e, testRegRdi, 88)
							e.MovEsiImm32(uint32(runtimeabi.MemoryWorkerDetachCurrentV2))
							emitRuntimeCallForTest(e, relocs, runtimeabi.MemoryRuntimeWorkerDetachV2Symbol)
							emitLifecycleStatusCheckForTest(e,
								runtimeabi.MemoryRuntimeV2StatusOK, 93, done)
						})
					p68AppendFixtureCodeV2(t, main, kind, rdata)
					path := linkMemoryRuntimeObjectsForTest(t, "p68-real-query",
						main, full, maintenance, query)
					want := 0
					if attack != "none" {
						want = 70
					}
					runP68QueryExecutableV2(t, path, want)
				})
			}
		}
	}
}

func runP68QueryExecutableV2(t *testing.T, path string, want int) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	output, err := exec.CommandContext(ctx, path).CombinedOutput()
	status := 0
	if err != nil {
		if exit, ok := err.(*exec.ExitError); ok {
			status = exit.ExitCode()
		} else {
			t.Fatal(err)
		}
	}
	wantOutput := ""
	if want == 70 {
		wantOutput = "tetra: actor/task dispatch corruption\n"
	}
	if ctx.Err() != nil || status != want || string(output) != wantOutput {
		t.Fatalf("real query exit=%d want=%d timeout=%v output=%q", status, want, ctx.Err(), output)
	}
}

func p68AppendFixtureCodeV2(
	t *testing.T, object *tobj.Object, kind actorprogram.EntryKindV1, rdata []byte,
) {
	t.Helper()
	object.RData, object.RDataAlign = rdata, 4096
	// NOBITS is addressed by its dedicated same-object relocation, not an
	// ordinary Data symbol. This fixture owns exactly one aligned locator page.
	object.BSSBytes, object.BSSAlign = 4096, 4096
	object.Symbols = append(object.Symbols,
		tobj.Symbol{Name: p68RDataSymbolV2, Section: tobj.SymbolSectionRDataV1},
	)
	appendFunction := func(name string, code []byte, params, results int) uint32 {
		for len(object.Code)%16 != 0 {
			object.Code = append(object.Code, 0x90)
		}
		at := uint32(len(object.Code))
		object.Symbols = append(object.Symbols, tobj.Symbol{
			Name: name, Section: tobj.SymbolSectionCodeV1, Offset: at,
			HasSignature: true, ParamSlots: params, ReturnSlots: results,
		})
		object.Code = append(object.Code, code...)
		return at
	}
	sha, err := trustedunits.BuildOwnedSHA256CodeV1()
	if err != nil {
		t.Fatal(err)
	}
	appendFunction(p68SHA256SymbolV2, sha, 3, 1)
	registry, err := actorprogramrt.BuildProgramRegistryCheckV2()
	if err != nil {
		t.Fatal(err)
	}
	appendFunction(p68RegistrySymbolV2, registry, 1, 1)
	fatal, err := actorprogramrt.BuildFatalV2(0x100000, 0x200000)
	if err != nil {
		t.Fatal(err)
	}
	binary.LittleEndian.PutUint32(fatal.Code[14:18], 0)
	fatalAt := appendFunction(p68FatalSymbolV2, fatal.Code, 0, 0)
	object.Relocs = append(object.Relocs, tobj.Reloc{
		Kind: tobj.RelocRDataDisp32, At: fatalAt + 14, Name: p68RDataSymbolV2,
		Addend: p68MessageOffsetV2,
	})
	body, err := actorprogramrt.BuildValidatorV2(kind)
	if err != nil {
		t.Fatal(err)
	}
	bodyAt := appendFunction(p68ValidatorSymbolV2, body.Code, 0, 1)
	object.Relocs = append(object.Relocs,
		tobj.Reloc{Kind: tobj.RelocBSSDisp32, At: bodyAt + body.LocatorRel32},
		tobj.Reloc{Kind: tobj.RelocCallRel32, At: bodyAt + body.QueryRel32,
			Name: runtimeabi.MemoryRuntimeActorBindingQuerySymbolV1},
		tobj.Reloc{Kind: tobj.RelocCallRel32, At: bodyAt + body.FatalRel32,
			Name: p68FatalSymbolV2},
	)
}

func emitP68RealQueryExerciseV2(
	e *x64.Emitter, relocs *[]tobj.Reloc, outerDone *[]int,
	ordinal uint32, rdata []byte, attack string,
) {
	e.SubRspImm32(p68FixtureFrameV2)
	var done []int
	emitP68SaveRegV2(e, p68RootLocalV2, testRegR15)
	emitP68SaveRegV2(e, p68ActorBaseLocalV2, testRegR13)
	e.MovRaxFromRspDisp(p68FixtureFrameV2 + 96)
	e.MovMem64RspDispRax(p68DomainLocalV2)
	e.MovRaxFromRspDisp(p68FixtureFrameV2 + 104)
	e.MovMem64RspDispRax(p68AuthorityLocalV2)
	emitActorDomainRowAddressForTest(e, ordinal)
	emitP68SaveRegV2(e, p68SlotLocalV2, testRegRdi)
	emitP68FixtureWorkerV2(e, relocs, &done)
	emitP68FixtureActivationV2(e, ordinal, rdata, attack, &done)
	emitP68FixtureLocatorV2(e, relocs, &done)
	emitTestMovRegRsp(e, testRegR15, p68WorkerLocalV2)
	emitP68CheckActualQueryStatusV2(e, relocs, &done, ordinal, rdata, attack)
	emitRuntimeCallForTest(e, relocs, p68ValidatorSymbolV2)
	emitP68RequireValueV2(e, 0x1000, 140, &done)
	emitTestMovRegReg(e, testRegRax, testRegR10)
	emitP68RequireSavedV2(e, p68SlotLocalV2, 141, &done)
	emitP68AddressV2(e, relocs, p68RDataSymbolV2, 128, testRegRdx)
	emitTestMovRegReg(e, testRegRax, 11)
	emitP68RequireRdxV2(e, 142, &done)
	emitTestMovRegRsp(e, testRegRdi, p68SlotLocalV2)
	e.MovRaxFromRdiDisp(264)
	emitP68RequireValueV2(e, 1, 143, &done)
	e.MovRaxFromRdiDisp(464)
	emitP68RequireSavedV2(e, p68DomainLocalV2, 144, &done)
	e.MovRaxFromRdiDisp(472)
	emitP68RequireSavedV2(e, p68AuthorityLocalV2, 145, &done)
	e.XorEaxEax()
	finish := len(e.Buf)
	for _, at := range done {
		patchMemoryRuntimeJump(e, at, finish)
	}
	// Restore the existing fixture's root register and save TLS for real detach.
	emitTestMovRegRsp(e, testRegR15, p68RootLocalV2)
	emitTestMovRegReg(e, testRegRdx, testRegRax)
	e.MovRaxFromRspDisp(p68TLSLocalV2)
	e.MovMem64RspDispRax(p68FixtureFrameV2 + 88)
	emitTestMovRegReg(e, testRegRax, testRegRdx)
	e.AddRspImm32(p68FixtureFrameV2)
	e.TestRaxRax()
	ok := e.JzRel32()
	*outerDone = append(*outerDone, e.JmpRel32())
	patchMemoryRuntimeJump(e, ok, len(e.Buf))
}

func emitP68CheckActualQueryStatusV2(
	e *x64.Emitter, relocs *[]tobj.Reloc, done *[]int,
	ordinal uint32, rdata []byte, attack string,
) {
	// This separate fixture probe proves the real lookup's expected outcome
	// with R15 already holding WorkerLocal. The validator itself still has one
	// query site. Neither call grants a production private-query permit.
	emitTestMovRegRsp(e, testRegR9, p68SlotLocalV2)
	emitTestMovRegReg(e, testRegRdi, testRegR9)
	e.MovRaxFromRdiDisp(472)
	e.MovRsiRax()
	e.MovRaxFromRdiDisp(464)
	e.MovRdiRax()
	kind := runtimeabi.MemoryDomainOwnerActorV2
	if binary.LittleEndian.Uint16(rdata[128+6:128+8]) == 2 {
		kind = runtimeabi.MemoryDomainOwnerTaskV2
	}
	emitTestMovRegImm64(e, testRegRdx, uint64(kind))
	emitTestMovRegImm64(e, testRegRcx, uint64(ordinal)+1)
	emitTestMovRegImm64(e, testRegR8, actorDomainGenerationForTest)
	e.SubRspImm32(16)
	e.MovRaxImm64(actorBindGenerationForTest)
	e.MovMem64RspDispRax(0)
	emitRuntimeCallForTest(e, relocs, runtimeabi.MemoryRuntimeActorBindingQuerySymbolV1)
	e.AddRspImm32(16)
	want := runtimeabi.MemoryRuntimeV2StatusOK
	if attack == "process_pair" {
		want = runtimeabi.MemoryRuntimeV2StatusStaleHandle
	} else if attack == "closed_pair" {
		// The fixture restores the old pair after close. Row authentication
		// succeeds, then the real domain resolver reports the closed record.
		want = runtimeabi.MemoryRuntimeV2StatusDomainClosed
	}
	emitLifecycleStatusCheckForTest(e, want, 139, done)
}

func emitP68SaveRegV2(e *x64.Emitter, offset int32, reg byte) {
	emitTestMovRegReg(e, testRegRax, reg)
	e.MovMem64RspDispRax(offset)
}

func emitP68AddressV2(
	e *x64.Emitter, relocs *[]tobj.Reloc, name string, offset uint32, reg byte,
) {
	at := e.LeaRaxRipDisp()
	kind := tobj.RelocRDataDisp32
	if name == p68LocatorSymbolV2 {
		kind, name = tobj.RelocBSSDisp32, ""
	}
	*relocs = append(*relocs, tobj.Reloc{
		Kind: kind, At: uint32(at), Name: name, Addend: offset,
	})
	emitTestMovRegReg(e, reg, testRegRax)
}

func emitP68RequireRdxV2(e *x64.Emitter, failure uint32, done *[]int) {
	e.Emit(0x48, 0x39, 0xd0)
	ok := e.JzRel32()
	emitLifecycleFailureForTest(e, failure, done)
	patchMemoryRuntimeJump(e, ok, len(e.Buf))
}

func emitP68RequireValueV2(e *x64.Emitter, value uint64, failure uint32, done *[]int) {
	emitTestMovRegImm64(e, testRegRdx, value)
	emitP68RequireRdxV2(e, failure, done)
}

func emitP68RequireSavedV2(e *x64.Emitter, offset int32, failure uint32, done *[]int) {
	e.MovRdxFromRspDisp(offset)
	emitP68RequireRdxV2(e, failure, done)
}
