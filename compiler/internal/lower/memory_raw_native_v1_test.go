package lower

import (
	"fmt"
	"runtime"
	"testing"

	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/buildruntime/memrt"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/runtimeabi"
)

// These are native instruction probes, not source ownership/CFG acceptance.
type rawNativeProbeV1 struct {
	fn    ir.IRFunc
	label int
}

func (p *rawNativeProbeV1) emit(xs ...ir.IRInstr) {
	p.fn.Instrs = append(p.fn.Instrs, xs...)
}
func (p *rawNativeProbeV1) word(v uint64) {
	p.emit(ir.IRInstr{Kind: ir.IRConstU64, ImmU64: v})
}
func (p *rawNativeProbeV1) load(local int) {
	p.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: local})
}
func (p *rawNativeProbeV1) store(local int) {
	p.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: local})
}
func (p *rawNativeProbeV1) call(name string, args, results int) {
	p.emit(ir.IRInstr{Kind: ir.IRCall, Name: name, ArgSlots: args, RetSlots: results})
}
func (p *rawNativeProbeV1) equal(want uint64) {
	p.word(want)
	p.emit(ir.IRInstr{Kind: ir.IRCmpEqI64})
	p.word(0)
	p.emit(ir.IRInstr{Kind: ir.IRCmpEqI64}, ir.IRInstr{Kind: ir.IRJmpIfZero, Label: p.label})
	p.word(101)
	p.emit(ir.IRInstr{Kind: ir.IRReturn}, ir.IRInstr{Kind: ir.IRLabel, Label: p.label})
	p.label++
}
func (p *rawNativeProbeV1) save(base, count int) {
	for i := count - 1; i >= 0; i-- {
		p.store(base + i)
	}
}
func (p *rawNativeProbeV1) owner(base int) {
	for i := 0; i < 5; i++ {
		p.load(base + i)
	}
}
func (p *rawNativeProbeV1) result() ir.IRFunc {
	p.word(1)
	p.emit(ir.IRInstr{Kind: ir.IRReturn})
	return p.fn
}

func TestRawMemoryNativeRealProviderLifecycle(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("native raw memory requires linux/amd64")
	}
	provider, err := memrt.BuildLinuxX64V2FullObject()
	if err != nil {
		t.Fatal(err)
	}
	for _, size := range []uint64{1, 17, 4097, 65536} {
		for _, free := range []bool{false, true} {
			for _, optimized := range []bool{false, true} {
				t.Run(fmt.Sprintf("bytes%d/free%t/opt%t", size, free, optimized), func(t *testing.T) {
					p := rawNativeProbeV1{fn: ir.IRFunc{Name: "main", LocalSlots: 19, ReturnSlots: 1}}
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
					p.word(2)
					p.store(9)
					cycle := p.label
					p.label += 2
					p.emit(ir.IRInstr{Kind: ir.IRLabel, Label: cycle})
					// An unrelated live stack word exercises odd-depth call alignment.
					p.word(0x87654321ABCDEF01)
					p.word(size)
					p.word(16)
					p.load(10)
					p.load(11)
					p.emit(ir.IRInstr{Kind: ir.IRCapMem}, ir.IRInstr{Kind: ir.IRRawAllocateV1})
					p.save(0, 8)
					p.equal(0x87654321ABCDEF01)
					for _, local := range []int{5, 6, 7} {
						p.load(local)
						p.equal(0)
					}
					for _, pair := range [][2]int{{3, 10}, {4, 11}} {
						p.load(pair[0])
						p.load(pair[1])
						p.emit(ir.IRInstr{Kind: ir.IRCmpEqI64})
						p.equal(1)
					}
					// Check and dirty every usable byte, including allocator rounding.
					p.load(0)
					p.load(2)
					p.word(0)
					p.word(0xA5)
					p.call("raw_probe_bytes", 4, 1)
					p.equal(0)
					for _, denied := range []uint64{0, 0x100000C11} {
						p.owner(0)
						p.word(denied)
						p.emit(ir.IRInstr{Kind: ir.IRRawFreeV1})
						p.save(13, 6)
						p.load(13)
						p.equal(1<<32 | 1)
						for i := 0; i < 5; i++ {
							p.load(i)
							p.load(14 + i)
							p.emit(ir.IRInstr{Kind: ir.IRCmpEqI64})
							p.equal(1)
						}
					}
					p.word(0xFEDCBA9876543210)
					p.owner(14)
					if free {
						p.emit(ir.IRInstr{Kind: ir.IRCapMem}, ir.IRInstr{Kind: ir.IRRawFreeV1})
						for i := 0; i < 6; i++ {
							// Save first: check branches require the same stack shape.
							p.store(13 + i)
						}
					} else {
						p.emit(ir.IRInstr{Kind: ir.IRRawDropV1})
					}
					p.equal(0xFEDCBA9876543210)
					if free {
						for i := 13; i < 19; i++ {
							p.load(i)
							p.equal(0)
						}
					}
					// Repeat after dirtying and releasing the full extent. A reused
					// span/cache allocation must publish zeroed usable bytes again.
					p.load(9)
					p.word(1)
					p.emit(ir.IRInstr{Kind: ir.IRSubI32})
					p.store(9)
					p.load(9)
					p.emit(ir.IRInstr{Kind: ir.IRJmpIfZero, Label: cycle + 1},
						ir.IRInstr{Kind: ir.IRJmp, Label: cycle}, ir.IRInstr{Kind: ir.IRLabel, Label: cycle + 1})
					p.load(8)
					p.word(1)
					p.call(runtimeabi.MemoryRuntimeWorkerDetachV2Symbol, 2, 1)
					p.equal(0)
					p.call(runtimeabi.MemoryRuntimeV2ExitCoordinatorSymbol, 0, 1)
					p.equal(0)
					assertNativeAggregateResultV1(t, []ir.IRFunc{p.result()},
						x64.CodegenOptions{ReleaseOptimize: optimized}, 1, provider, rawNativeInspectV1(t))
				})
			}
		}
	}
}

func TestRawMemoryNativeAllocationErrors(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("native raw memory requires linux/amd64")
	}
	type probe struct {
		bytes, align, provider, tag, detail uint64
		fatal                               bool
	}
	probes := []probe{
		{0, 16, 99, 0, 0, false}, {1 << 31, 16, 99, 0, 0, false},
		{^uint64(0), 16, 99, 0, 0, false}, {1, 0, 99, 0, 0, false},
		{1, 3, 99, 0, 0, false}, {1, 32, 99, 0, 0, false},
		{1, 1 << 32, 99, 0, 0, false},
		{17, 16, uint64(runtimeabi.MemoryRuntimeV2StatusResourceExhausted), 1, 0, false},
		{17, 16, uint64(runtimeabi.MemoryRuntimeV2StatusBudgetExceeded), 1, 0, false},
	}
	for _, detail := range []uint32{1, 12, 1<<31 - 1, 0, 1 << 31} {
		probes = append(probes, probe{17, 16,
			runtimeabi.PackMemoryRuntimeV2Status(runtimeabi.MemoryRuntimeV2StatusOSError, detail),
			2, uint64(detail), detail == 0 || detail > 1<<31-1})
	}
	for _, status := range []uint64{1, 2, 3, 6, 10, 13, 99, 1<<32 | 4} {
		probes = append(probes, probe{17, 16, status, 0, 0, true})
	}
	for index, tc := range probes {
		for _, optimized := range []bool{false, true} {
			t.Run(fmt.Sprintf("case%d/opt%t", index, optimized), func(t *testing.T) {
				provider := rawNativeProbeV1{fn: ir.IRFunc{
					Name: runtimeabi.MemoryRuntimeAllocateV2Symbol, ParamSlots: 5, LocalSlots: 5, ReturnSlots: 1,
				}}
				// The emitter must pass the full explicit allocator pair, not TLS.
				for local, want := range []uint64{17, 16, 0x1234567800000001, 0x8765432100000002} {
					provider.load(local)
					provider.equal(want)
				}
				for offset := uint64(0); offset < 40; offset += 8 {
					provider.load(4)
					provider.word(offset)
					provider.call("raw_probe_word", 2, 1)
					provider.equal(0)
				}
				provider.word(tc.provider)
				provider.emit(ir.IRInstr{Kind: ir.IRReturn})
				p := rawNativeProbeV1{fn: ir.IRFunc{Name: "main", LocalSlots: 8, ReturnSlots: 1}}
				for _, word := range []uint64{
					tc.bytes, tc.align, 0x1234567800000001, 0x8765432100000002, 0xC11,
				} {
					p.word(word)
				}
				p.emit(ir.IRInstr{Kind: ir.IRRawAllocateV1})
				p.save(0, 8)
				for i, want := range []uint64{0, 0, 0, 0, 0, tc.tag, tc.detail, 1} {
					p.load(i)
					p.equal(want)
				}
				wantExit := 1
				if tc.fatal {
					wantExit = 70
				}
				assertNativeAggregateResultV1(t, []ir.IRFunc{p.result(), provider.fn},
					x64.CodegenOptions{ReleaseOptimize: optimized}, wantExit, rawNativeInspectV1(t))
			})
		}
	}
}

func TestRawMemoryNativeAllocateRequiresExactCapability(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("native raw memory requires linux/amd64")
	}
	for _, capability := range []uint64{0, 0xC10, 0x100000C11} {
		for _, optimized := range []bool{false, true} {
			p := rawNativeProbeV1{fn: ir.IRFunc{Name: "main", LocalSlots: 8, ReturnSlots: 1}}
			for _, word := range []uint64{1, 16, 1, 2, capability} {
				p.word(word)
			}
			p.emit(ir.IRInstr{Kind: ir.IRRawAllocateV1})
			p.save(0, 8)
			// If a bad capability reaches the provider, this recoverable status
			// would incorrectly resume the caller with exit 1 instead of 70.
			provider := ir.IRFunc{Name: runtimeabi.MemoryRuntimeAllocateV2Symbol,
				ParamSlots: 5, LocalSlots: 5, ReturnSlots: 1,
				Instrs: []ir.IRInstr{{Kind: ir.IRConstU64,
					ImmU64: uint64(runtimeabi.MemoryRuntimeV2StatusResourceExhausted)}, {Kind: ir.IRReturn}}}
			assertNativeAggregateResultV1(t, []ir.IRFunc{p.result(), provider},
				x64.CodegenOptions{ReleaseOptimize: optimized}, 70)
		}
	}
}

func TestRawMemoryNativeDropProtocol(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("native raw memory requires linux/amd64")
	}
	for _, phase := range []string{"success", "begin-failure", "finish-failure"} {
		for _, free := range []bool{false, true} {
			for _, optimized := range []bool{false, true} {
				t.Run(fmt.Sprintf("%s/free%t/opt%t", phase, free, optimized), func(t *testing.T) {
					const usable = 8193
					const token, domain, authority = 0xFEDCBA9876543210, 0x1234567887654321, 0x7654321012345678
					var funcs []ir.IRFunc
					for index, symbol := range []string{
						runtimeabi.MemoryRuntimeDropBeginV2Symbol, runtimeabi.MemoryRuntimeDropFinishV2Symbol,
					} {
						p := rawNativeProbeV1{fn: ir.IRFunc{
							Name: symbol, ParamSlots: 4, LocalSlots: 4, ReturnSlots: 1,
						}}
						for i, word := range []uint64{token, domain, authority} {
							p.load(1 + i)
							p.equal(word)
						}
						p.load(0)
						p.word(usable)
						fill := uint64(0xA5)
						if index == 1 {
							fill = 0
						}
						p.word(fill)
						p.word(fill)
						p.call("raw_probe_bytes", 4, 1)
						p.equal(0)
						status := uint64(0)
						if phase == "begin-failure" && index == 0 || phase == "finish-failure" && index == 1 {
							status = 1
						}
						p.word(status)
						p.emit(ir.IRInstr{Kind: ir.IRReturn})
						funcs = append(funcs, p.fn)
					}
					p := rawNativeProbeV1{fn: ir.IRFunc{Name: "main", LocalSlots: 6, ReturnSlots: 1}}
					p.word(usable)
					p.emit(ir.IRInstr{Kind: ir.IRAllocBytes})
					p.store(0)
					p.load(0)
					p.word(usable)
					p.word(0)
					p.word(0xA5)
					p.call("raw_probe_bytes", 4, 1)
					p.equal(0)
					p.load(0)
					for _, word := range []uint64{token, usable, domain, authority} {
						p.word(word)
					}
					if free {
						p.emit(ir.IRInstr{Kind: ir.IRCapMem}, ir.IRInstr{Kind: ir.IRRawFreeV1})
						p.save(0, 6)
						for i := 0; i < 6; i++ {
							p.load(i)
							p.equal(0)
						}
					} else {
						p.emit(ir.IRInstr{Kind: ir.IRRawDropV1})
					}
					wantExit := 1
					if phase != "success" {
						wantExit = 70
					}
					assertNativeAggregateResultV1(t, append(funcs, p.result()),
						x64.CodegenOptions{ReleaseOptimize: optimized}, wantExit, rawNativeInspectV1(t))
				})
			}
		}
	}
}

// Inspect raw provider memory without the legacy allocation-header checks in
// source pointer-access instructions. Those instructions are not raw lowering.
func rawNativeInspectV1(t *testing.T) *tobj.Object {
	t.Helper()
	e := &x64.Emitter{}
	obj := &tobj.Object{Target: "linux-x64", Module: "raw-native-inspection"}
	obj.Symbols = append(obj.Symbols, tobj.Symbol{
		Name: "raw_probe_word", HasSignature: true, ParamSlots: 2, ReturnSlots: 1,
	})
	e.MovRaxRdi()
	e.Emit(0x48, 0x01, 0xF0) // add rax,rsi
	e.Emit(0x48, 0x8B, 0x00) // mov rax,[rax]
	e.Ret()
	obj.Symbols = append(obj.Symbols, tobj.Symbol{
		Name: "raw_probe_bytes", Offset: uint32(len(e.Buf)),
		HasSignature: true, ParamSlots: 4, ReturnSlots: 1,
	})
	e.MovRaxRsi()
	e.TestRaxRax()
	empty := e.JzRel32()
	loop := len(e.Buf)
	e.Emit(0x0F, 0xB6, 0x07) // movzx eax,byte [rdi]
	e.Emit(0x38, 0xD0)       // cmp al,dl (expected)
	bad := e.JnzRel32()
	e.Emit(0x88, 0x0F)       // mov [rdi],cl (fill)
	e.Emit(0x48, 0xFF, 0xC7) // inc rdi
	e.Emit(0x48, 0xFF, 0xCE) // dec rsi
	again := e.JnzRel32()
	ok := len(e.Buf)
	e.XorEaxEax()
	e.Ret()
	failed := len(e.Buf)
	e.MovEaxImm32(1)
	e.Ret()
	for jump, target := range map[int]int{empty: ok, bad: failed, again: loop} {
		if err := x64.PatchRel32(e.Buf, jump, target); err != nil {
			t.Fatal(err)
		}
	}
	obj.Code = e.Buf
	return obj
}
