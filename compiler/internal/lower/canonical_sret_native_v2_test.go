package lower

import (
	"encoding/binary"
	"fmt"
	"runtime"
	"testing"

	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/ir"
)

func canonicalSRetSentinelV2(index int) uint64 {
	return 0x8123456789abcdef + uint64(index)*0x100010001
}

func TestCanonicalSRetNativeFrameOrderAlignmentAndStackPreservation(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("native SRet probe requires linux/amd64")
	}
	for _, params := range []int{0, 1, 5, 6, 12, 28} {
		for _, results := range []int{11, 12, 15, 16, 65} {
			for _, parents := range []int{0, 1, 3} {
				t.Run(fmt.Sprintf("params=%d/results=%d/parents=%d", params, results, parents),
					func(t *testing.T) {
						assertCanonicalSRetNativeV2(t, params, results, parents)
					})
			}
		}
	}
}

func assertCanonicalSRetNativeV2(t *testing.T, params, results, parents int) {
	t.Helper()
	for _, nativeCallee := range []bool{false, true} {
		main := ir.IRFunc{Name: "main", LocalSlots: results + parents, ReturnSlots: 1}
		for index := 0; index < parents; index++ {
			main.Instrs = append(main.Instrs, ir.IRInstr{Kind: ir.IRConstU64,
				ImmU64: canonicalSRetSentinelV2(100 + index)})
		}
		for index := 0; index < params; index++ {
			main.Instrs = append(main.Instrs, ir.IRInstr{Kind: ir.IRConstU64,
				ImmU64: canonicalSRetSentinelV2(index)})
		}
		main.Instrs = append(main.Instrs, ir.IRInstr{Kind: ir.IRCall, Name: "produce",
			ArgSlots: params, RetSlots: results, UsesCanonicalSRetV2: true})
		for index := results - 1; index >= 0; index-- {
			main.Instrs = append(main.Instrs, ir.IRInstr{Kind: ir.IRStoreLocal, Local: index})
		}
		for index := parents - 1; index >= 0; index-- {
			main.Instrs = append(main.Instrs,
				ir.IRInstr{Kind: ir.IRStoreLocal, Local: results + index})
		}
		main.Instrs = append(main.Instrs, ir.IRInstr{Kind: ir.IRConstI32, Imm: 1})
		for index := 0; index < results+parents; index++ {
			sentinel := index
			if index >= results {
				sentinel = 100 + index - results
			}
			main.Instrs = append(main.Instrs,
				ir.IRInstr{Kind: ir.IRLoadLocal, Local: index},
				ir.IRInstr{Kind: ir.IRConstU64, ImmU64: canonicalSRetSentinelV2(sentinel)},
				ir.IRInstr{Kind: ir.IRCmpEqI64}, ir.IRInstr{Kind: ir.IRMulI32})
		}
		main.Instrs = append(main.Instrs, ir.IRInstr{Kind: ir.IRReturn})
		funcs := []ir.IRFunc{main}
		var objects []*tobj.Object
		if nativeCallee {
			callee := ir.IRFunc{Name: "produce", ParamSlots: params, LocalSlots: params,
				ReturnSlots: results, UsesCanonicalSRetV2: true}
			for index := 0; index < results; index++ {
				instr := ir.IRInstr{Kind: ir.IRConstU64, ImmU64: canonicalSRetSentinelV2(index)}
				if index < params {
					instr = ir.IRInstr{Kind: ir.IRLoadLocal, Local: index}
				}
				callee.Instrs = append(callee.Instrs, instr)
			}
			callee.Instrs = append(callee.Instrs, ir.IRInstr{Kind: ir.IRReturn})
			funcs = append(funcs, callee)
		} else {
			objects = append(objects, canonicalSRetProducerV2(t, params, results))
		}
		assertNativeAggregateResultV1(t, funcs,
			x64.CodegenOptions{DisableMachinePaths: true}, 1, objects...)
	}
}

// This independent assembly producer enforces frame alignment and writes
// canonical slot i at offset i*8, without using the compiler's return emitter.
func canonicalSRetProducerV2(t *testing.T, params, results int) *tobj.Object {
	t.Helper()
	e := &x64.Emitter{}
	e.MovRaxRdi()
	e.Emit(0x48, 0x83, 0xe0, 0x0f) // and rax, 15
	e.TestRaxRax()
	fail := e.JnzRel32()
	for index := 0; index < results; index++ {
		var value [8]byte
		binary.LittleEndian.PutUint64(value[:], canonicalSRetSentinelV2(index))
		e.Emit(0x48, 0xb8) // movabs rax, immediate
		e.Emit(value[:]...)
		e.MovMem64RdiDispRax(int32(index * 8))
	}
	e.Ret()
	failOffset := len(e.Buf)
	e.MovEdiImm32(77)
	e.MovEaxImm32(60)
	e.Syscall()
	if err := x64.PatchRel32(e.Buf, fail, failOffset); err != nil {
		t.Fatal(err)
	}
	return &tobj.Object{Target: "linux-x64", Code: e.Buf,
		Symbols: []tobj.Symbol{{Name: "produce", HasSignature: true,
			ParamSlots: params, ReturnSlots: results}}}
}
