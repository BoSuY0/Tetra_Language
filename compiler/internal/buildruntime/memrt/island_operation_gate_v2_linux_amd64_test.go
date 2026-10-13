//go:build linux && amd64

package memrt

import (
	"fmt"
	"testing"

	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeabi"
)

func TestLinuxX64IslandOperationGatePrimitives(t *testing.T) {
	for _, operation := range []string{"acquire", "release", "promote"} {
		for _, before := range []uint64{
			0, 1, 2, 65534, 65535, 65536, 1<<63 - 1, 1 << 63, 1<<63 | 1, ^uint64(0),
		} {
			t.Run(fmt.Sprintf("%s-%x", operation, before), func(t *testing.T) {
				f := newIslandOperationFixtureForTest(t)
				f.operations = islandOperationGateObjectForTest(operation)
				fatal, after, status := false, before, runtimeabi.MemoryRuntimeV2StatusOK
				switch operation {
				case "acquire":
					switch {
					case before >= 1<<63:
						status = runtimeabi.MemoryRuntimeV2StatusBusy
					case before > 65535:
						fatal = true
					case before == 65535:
						status = runtimeabi.MemoryRuntimeV2StatusResourceExhausted
					default:
						after++
					}
				case "release", "promote":
					if before == 0 || before > 65535 {
						fatal = true
					} else if operation == "promote" && before == 1 {
						after = 1 << 63
					} else {
						after--
						if operation == "promote" {
							status = runtimeabi.MemoryRuntimeV2StatusBusy
						}
					}
				}
				f.run(func(e *x64.Emitter, relocs *[]tobj.Reloc, done *[]int) {
					f.open(e, relocs, done, 0, 64, false)
					emitIslandDomainRowAddressForTest(e, 0)
					e.MovRaxImm64(before)
					e.MovMem64RdiDispRax(80)
					call := func() {
						emitIslandDomainRowAddressForTest(e, 0)
						emitRuntimeCallForTest(e, relocs, "island.gate.test")
					}
					if fatal {
						islandOperationFatalChildForTest(e, relocs, done, call)
					} else {
						call()
						emitLifecycleStatusCheckForTest(e, status, 89, done)
					}
					islandOperationRowCheckForTest(e, done, 0, 80, after)
					emitIslandDomainRowAddressForTest(e, 0)
					e.XorEaxEax()
					e.MovMem64RdiDispRax(80)
					f.close(e, relocs, done, 0, false)
				})
			})
		}
	}
}

// Only this test wrapper accepts a row address and returns gate status. The
// production operation resolves an opaque capability and always fails fatal.
func islandOperationGateObjectForTest(operation string) *tobj.Object {
	e := &x64.Emitter{}
	e.PushRbp()
	e.MovRbpRsp()
	e.SubRspImm32(16)
	e.MovMem64RbpDispRdi(-8)
	body := e.JmpRel32()
	corruptAt := len(e.Buf)
	emitIslandOperationFatalV2(e, "island_internal_invalid")
	failAt := len(e.Buf)
	e.Leave()
	e.Ret()
	patchMemoryRuntimeJump(e, body, len(e.Buf))
	g := islandOperationGateEmitterV2{e: e, row: -8, pinned: -16, failAt: failAt, corruptAt: corruptAt}
	switch operation {
	case "acquire":
		g.acquire()
	case "release":
		g.release()
	case "promote":
		g.promote()
	}
	emitDomainFail(e, failAt, runtimeabi.MemoryRuntimeV2StatusOK)
	return &tobj.Object{Target: "linux-x64", Module: "island.gate.test", Code: e.Buf,
		Symbols: []tobj.Symbol{{Name: "island.gate.test", Section: tobj.SymbolSectionCodeV1,
			HasSignature: true, ParamSlots: 1, ReturnSlots: 1}}}
}
