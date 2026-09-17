package lower

import (
	"fmt"
	"runtime"
	"testing"

	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/buildruntime/memrt"
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/runtimeabi"
)

func TestRawScalarAccessV1NativeProviderBytes(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("native raw memory requires linux/amd64")
	}
	provider, err := memrt.BuildLinuxX64V2FullObject()
	if err != nil {
		t.Fatal(err)
	}
	for _, size := range []uint64{19, 8193} {
		p := rawNativeProbeV1{fn: ir.IRFunc{Name: "main", LocalSlots: 12, ReturnSlots: 1}}
		p.emit(ir.IRInstr{Kind: ir.IRMemoryV2Init})
		p.equal(0)
		p.emit(ir.IRInstr{Kind: ir.IRMemoryV2ProcessBinding})
		p.store(11)
		p.store(10)
		p.word(1)
		p.load(10)
		p.word(0)
		p.word(0)
		p.word(1)
		p.call(runtimeabi.MemoryRuntimeWorkerAttachV2Symbol, 5, 2)
		p.store(8)
		p.equal(0)
		p.word(size)
		p.word(8)
		p.load(10)
		p.load(11)
		p.emit(ir.IRInstr{Kind: ir.IRCapMem}, ir.IRInstr{Kind: ir.IRRawAllocateV1})
		p.save(0, 8)
		for _, local := range []int{5, 6, 7} {
			p.load(local)
			p.equal(0)
		}
		access := func(kind ir.IRInstrKind, value, want uint64) {
			p.word(0x87654321ABCDEF01)
			p.load(0)
			p.load(2)
			p.load(0)
			if kind == ir.IRRawStoreI32V1 || kind == ir.IRRawStoreU8V1 {
				p.word(value)
			}
			p.emit(ir.IRInstr{Kind: ir.IRCapMem}, ir.IRInstr{Kind: kind})
			p.store(9)
			p.equal(0x87654321ABCDEF01)
			p.load(9)
			p.equal(want)
		}
		access(ir.IRRawLoadI32V1, 0, 0)
		access(ir.IRRawLoadU8V1, 0, 0)
		access(ir.IRRawStoreI32V1, 0xFEDCBA9881234567, 0x81234567)
		access(ir.IRRawLoadI32V1, 0, 0x81234567)
		access(ir.IRRawLoadU8V1, 0, 0x67)
		access(ir.IRRawStoreU8V1, 0xFEDCBA988765435A, 0x5A)
		access(ir.IRRawLoadU8V1, 0, 0x5A)
		access(ir.IRRawLoadI32V1, 0, 0x8123455A)
		p.owner(0)
		p.emit(ir.IRInstr{Kind: ir.IRRawDropV1})
		p.load(8)
		p.word(1)
		p.call(runtimeabi.MemoryRuntimeWorkerDetachV2Symbol, 2, 1)
		p.equal(0)
		p.call(runtimeabi.MemoryRuntimeV2ExitCoordinatorSymbol, 0, 1)
		p.equal(0)
		fn := p.result()
		for _, optimized := range []bool{false, true} {
			t.Run(fmt.Sprintf("bytes%d/opt%t", size, optimized), func(t *testing.T) {
				assertNativeAggregateResultV1(t, []ir.IRFunc{fn},
					x64.CodegenOptions{ReleaseOptimize: optimized}, 1, provider)
			})
		}
	}
}

func TestRawScalarAccessV1NativeGuardBeforeDereference(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("native raw memory requires linux/amd64")
	}
	for _, kind := range []ir.IRInstrKind{
		ir.IRRawLoadI32V1, ir.IRRawStoreI32V1, ir.IRRawLoadU8V1, ir.IRRawStoreU8V1,
	} {
		for _, invalid := range []string{
			"cap-zero", "cap-high-bits", "base-zero", "different-base", "pointer-high-bits",
			"extent-zero", "extent-too-small", "address-wrap",
		} {
			byteAccess := kind == ir.IRRawLoadU8V1 || kind == ir.IRRawStoreU8V1
			if byteAccess && invalid == "address-wrap" {
				continue // A one-byte access cannot wrap a nonzero base.
			}
			base, usable, address, capability := uint64(7), uint64(4), uint64(7), uint64(0xC11)
			switch invalid {
			case "cap-zero":
				capability = 0
			case "cap-high-bits":
				capability |= 1 << 32
			case "base-zero":
				base, address = 0, 0
			case "different-base":
				address++
			case "pointer-high-bits":
				address |= 1 << 32
			case "extent-zero":
				usable = 0
			case "extent-too-small":
				usable = 3
				if byteAccess {
					usable = 0
				}
			case "address-wrap":
				base, address = ^uint64(0)-1, ^uint64(0)-1
			}
			p := rawNativeProbeV1{fn: ir.IRFunc{Name: "main", ReturnSlots: 1}}
			p.word(base)
			p.word(usable)
			p.word(address)
			if kind == ir.IRRawStoreI32V1 || kind == ir.IRRawStoreU8V1 {
				p.word(0xA5)
			}
			p.word(capability)
			p.emit(ir.IRInstr{Kind: kind}, ir.IRInstr{Kind: ir.IRReturn})
			for _, optimized := range []bool{false, true} {
				t.Run(fmt.Sprintf("kind%d/%s/opt%t", kind, invalid, optimized), func(t *testing.T) {
					assertNativeAggregateResultV1(t, []ir.IRFunc{p.fn},
						x64.CodegenOptions{ReleaseOptimize: optimized}, 70)
				})
			}
		}
	}
}

func TestRawScalarAccessV1CannotBypassSourceLoanProof(t *testing.T) {
	result := lowerRawAllocationSourceV1(t)
	fn := findIRFuncByName(t, result.Program.Funcs, "exercise")
	f := result.releaseVerifier.function(fn.Name)
	for _, kind := range []ir.IRInstrKind{
		ir.IRRawLoadI32V1, ir.IRRawStoreI32V1, ir.IRRawLoadU8V1, ir.IRRawStoreU8V1,
	} {
		candidate := cloneIRFunc(fn)
		instr := ir.IRInstr{Kind: kind}
		candidate.Instrs = append(candidate.Instrs, instr)
		if !instr.HasReleaseAuthorityV1() || f.validateIR(candidate) == nil {
			t.Fatalf("unplanned raw scalar instruction %d bypassed source authority", kind)
		}
	}
}
