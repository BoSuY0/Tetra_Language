package linkcore

import (
	"bytes"
	"crypto/sha256"
	"golang.org/x/arch/x86/x86asm"
	"math"
	"sort"
	"strings"
	"testing"

	"tetra_language/compiler/internal/backend/x64decode"
	"tetra_language/compiler/internal/buildruntime/memrt"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeabi"
	"tetra_language/compiler/internal/runtimeobjecttrust"
)

func TestP68FinalRXStaticRejectsInteriorEndAndGapControlV3(t *testing.T) {
	for _, test := range []struct {
		name    string
		code    []byte
		extents []p68FinalRXExtentV3
		seeds   []int
		want    string
	}{
		{"interior of separately seeded UD2", []byte{0xeb, 0x01, 0x0f, 0x0b},
			[]p68FinalRXExtentV3{{0, 4}}, []int{0, 2}, "instruction interior"},
		{"direct target at Code end", []byte{0xeb, 0x00},
			[]p68FinalRXExtentV3{{0, 2}}, []int{0}, "leaves Code"},
		{"direct target in alignment gap", []byte{0xeb, 0x00, 0x00, 0xc3},
			[]p68FinalRXExtentV3{{0, 2}, {3, 4}}, []int{0}, "alignment gap"},
		{"fallthrough into alignment gap", []byte{0x90, 0x00, 0xc3},
			[]p68FinalRXExtentV3{{0, 1}, {2, 3}}, []int{0}, "falls into a gap"},
	} {
		t.Run(test.name, func(t *testing.T) {
			_, err := p68ReachableFinalCodeV3(test.code, test.extents, test.seeds, 0x400000)
			if err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("control path was not rejected as %q: %v", test.want, err)
			}
		})
	}
}

func TestP68FinalRXStaticRetainsExceptionalExitObligationsV3(t *testing.T) {
	for _, test := range []struct {
		name string
		code []byte
	}{
		{"undefined instruction", []byte{0x0f, 0x0b}},
		{"halt", []byte{0xf4}},
		{"return", []byte{0xc3}},
	} {
		t.Run(test.name, func(t *testing.T) {
			unresolved, err := p68ReachableFinalCodeV3(test.code,
				[]p68FinalRXExtentV3{{0, len(test.code)}}, []int{0}, 0x400000)
			if err != nil || unresolved != 1 {
				t.Fatalf("exceptional exit obligations = %d, error %v; want one", unresolved, err)
			}
		})
	}
}

func TestP68FinalRXStaticRejectsRelocationTargetWrapV3(t *testing.T) {
	result := &Result{RData: []byte{0, 0}, RDataRelocs: []RDataDisp32Reloc{{At: 0, TargetOff: 1}}}
	if err := p68ReplayFinalRelocationsV3(
		make([]byte, 4),
		nil,
		result,
		0,
		math.MaxUint64,
		0,
	); err == nil ||
		!strings.Contains(err.Error(), "overflows") {
		t.Fatalf("wrapped RData address was accepted: %v", err)
	}
}

func TestP68FinalRXStaticDecodesExactIslandConsumerV3(t *testing.T) {
	object, err := memrt.BuildLinuxX64IslandConsumerObject()
	if err != nil {
		t.Fatal(err)
	}
	var seeds []int
	for _, symbol := range object.Symbols {
		if symbol.Section == tobj.SymbolSectionCodeV1 {
			seeds = append(seeds, int(symbol.Offset))
		}
	}
	if _, err := p68ReachableFinalCodeV3(object.Code,
		[]p68FinalRXExtentV3{{0, len(object.Code)}}, seeds, 0); err != nil {
		t.Fatal(err)
	}
}

func TestP68FinalRXStaticRetainsCurrentProviderOverlapFixtureV3(t *testing.T) {
	source := runtimeTrustProviderFixtureV1(t)
	wire, marshalErr := tobj.MarshalObject(source)
	if marshalErr != nil {
		t.Fatal(marshalErr)
	}
	t.Logf("canonical full provider wire digest=%x", sha256.Sum256(wire))
	plan, err := PrepareRuntimeTrustPlanV1(runtimeobjecttrust.ProfileStandalone, source)
	if err != nil {
		t.Fatal(err)
	}
	defer plan.AbortV1()
	provider := plan.provider
	const sourceTrimAt = 216491
	const providerEntryAt = 265520
	if provider == nil || len(source.Code) != 261389 || len(provider.Code) != 265630 {
		t.Fatal("canonical provider Code geometry changed")
	}
	entryCount := 0
	for _, symbol := range provider.symbols {
		if symbol.Name == "__rtm_memrt_provider_entry_v1" {
			if symbol.Section != tobj.SymbolSectionCodeV1 || symbol.Offset != providerEntryAt {
				t.Fatalf("canonical provider entry changed: %+v", symbol)
			}
			entryCount++
		}
		if symbol.Name == "__rtm_memrt_provider_entry_v1" || symbol.Name == "__rtm_memory_init_v2" ||
			symbol.Name == "__tetra_memory_trim_v2" ||
			symbol.Name == "__tetra_memory_trim_v1" {
			t.Logf("provider entry symbol: %s at %d", symbol.Name, symbol.Offset)
		}
		if symbol.Section == tobj.SymbolSectionCodeV1 && symbol.Offset >= sourceTrimAt-33 &&
			symbol.Offset <= sourceTrimAt+17 {
			t.Logf("nearby provider symbol: %s at %d", symbol.Name, symbol.Offset)
		}
	}
	if entryCount != 1 {
		t.Fatalf("canonical provider entry count=%d, want one", entryCount)
	}
	t.Logf(
		"canonical provider call@89=%x target-neighborhood=%x",
		provider.Code[89:99],
		provider.Code[sourceTrimAt-9:sourceTrimAt+8],
	)
	if len(source.Code) > 99 {
		t.Logf("original full provider Code@89=%x", source.Code[89:99])
	}
	for _, reloc := range source.Relocs {
		if reloc.At >= 85 && reloc.At <= 100 {
			t.Logf("original full provider reloc@%d kind=%d name=%s", reloc.At, reloc.Kind, reloc.Name)
		}
	}
	var nearest []tobj.Symbol
	for _, symbol := range source.Symbols {
		if symbol.Section == tobj.SymbolSectionCodeV1 {
			nearest = append(nearest, symbol)
		}
	}
	sort.Slice(nearest, func(i, j int) bool { return nearest[i].Offset < nearest[j].Offset })
	for _, offset := range []uint32{89, sourceTrimAt - 403, sourceTrimAt - 3, sourceTrimAt} {
		at := sort.Search(len(nearest), func(i int) bool { return nearest[i].Offset > offset })
		if at > 0 {
			t.Logf(
				"source offset %d previous symbol=%s@%d",
				offset,
				nearest[at-1].Name,
				nearest[at-1].Offset,
			)
		}
		if at < len(nearest) {
			t.Logf("source offset %d next symbol=%s@%d", offset, nearest[at].Name, nearest[at].Offset)
		}
	}
	for _, start := range []int{
		sourceTrimAt - 403, sourceTrimAt - 25, sourceTrimAt - 3, sourceTrimAt,
	} {
		at := start
		for n := 0; n < 5 && at < len(source.Code); n++ {
			inst, err := x86asm.Decode(source.Code[at:], 64)
			if err != nil || inst.Len < 1 {
				t.Logf("decode @%d error=%v", at, err)
				break
			}
			t.Logf(
				"source instruction @%d bytes=%x op=%s args=%v",
				at,
				source.Code[at:at+inst.Len],
				inst.Op,
				inst.Args,
			)
			at += inst.Len
		}
	}
	gateAt := make([]int, 0)
	gateNewByOld := make(map[int]int)
	for _, contract := range runtimeabi.MemoryRuntimeV2SymbolContracts() {
		for _, symbol := range source.Symbols {
			if symbol.Name == contract.Name && symbol.Section == tobj.SymbolSectionCodeV1 {
				gateAt = append(gateAt, int(symbol.Offset))
				for _, transformed := range provider.symbols {
					if transformed.Name == symbol.Name {
						gateNewByOld[int(symbol.Offset)] = int(transformed.Offset)
					}
				}
			}
		}
	}
	sort.Ints(gateAt)
	lastNew := gateNewByOld[gateAt[len(gateAt)-1]]
	tailAt := bytes.LastIndex(
		provider.Code[lastNew:providerEntryAt],
		source.Code[len(source.Code)-16:],
	)
	if tailAt < 0 {
		t.Fatal("source Code tail is absent from trusted provider")
	}
	if lastNew+tailAt != 265502 {
		t.Fatalf("source Code tail position changed: %d", lastNew+tailAt)
	}
	lastShift := lastNew + tailAt - (len(source.Code) - 16)
	if lastShift != 4129 {
		t.Fatalf("source Code tail shift changed: %d", lastShift)
	}
	gateShift := func(sourceAt int, target bool) int {
		if target {
			if transformed, ok := gateNewByOld[sourceAt]; ok {
				return transformed
			}
		}
		index := sort.Search(len(gateAt), func(i int) bool { return gateAt[i] > sourceAt })
		if index == len(gateAt) {
			return sourceAt + lastShift
		}
		return sourceAt + gateNewByOld[gateAt[index]] - gateAt[index]
	}
	relocFields := make(map[int]bool)
	for _, reloc := range source.Relocs {
		relocFields[int(reloc.At)] = true
	}
	work := make([]int, 0, len(nearest))
	for _, symbol := range nearest {
		work = append(work, int(symbol.Offset))
	}
	seen := make(map[int]bool)
	fields, relocated, changed, outOfCode := 0, 0, 0, 0
	for len(work) != 0 {
		at := work[len(work)-1]
		work = work[:len(work)-1]
		if at < 0 || at >= len(source.Code) || seen[at] {
			continue
		}
		seen[at] = true
		inst, err := x86asm.Decode(source.Code[at:], 64)
		if err != nil || inst.Len < 1 || inst.Len > 15 {
			t.Fatalf("source instruction @%d: %v", at, err)
		}
		facts, err := x64decode.Decode(source.Code[at:])
		if err != nil || facts.Len != inst.Len || facts.Name != inst.Op.String() {
			t.Fatalf("registered decoder disagrees at source instruction @%d: %v", at, err)
		}
		if p68IsUnsupportedControlV3(facts.Op) {
			t.Fatalf("canonical provider has unsupported exceptional control at %d: %s", at, inst.Op)
		}
		next := at + inst.Len
		if inst.PCRel != 0 {
			fields++
			field := at + inst.PCRelOff
			if relocFields[field] {
				relocated++
			} else {
				var target int64
				valid := false
				for _, arg := range inst.Args {
					switch value := arg.(type) {
					case x86asm.Rel:
						target, valid = int64(next)+int64(value), true
					case x86asm.Mem:
						if value.Base == x86asm.RIP {
							target, valid = int64(next)+value.Disp, true
						}
					}
				}
				if !valid {
					t.Fatalf("unclassified PC-relative field @%d op=%s", at, inst.Op)
				}
				if target < 0 || target >= int64(len(source.Code)) {
					outOfCode++
				} else {
					newAt := gateShift(at, false)
					newTarget := gateShift(int(target), true)
					newInst, decodeErr := x86asm.Decode(provider.Code[newAt:], 64)
					if decodeErr != nil || newInst.Len != inst.Len || newInst.Op != inst.Op {
						t.Fatalf("transformed instruction @%d differs: %v", newAt, decodeErr)
					}
					actualTarget := int64(-1)
					for _, arg := range newInst.Args {
						switch value := arg.(type) {
						case x86asm.Rel:
							actualTarget = int64(newAt+newInst.Len) + int64(value)
						case x86asm.Mem:
							if value.Base == x86asm.RIP {
								actualTarget = int64(newAt+newInst.Len) + value.Disp
							}
						}
					}
					if actualTarget != int64(newTarget) {
						changed++
						if at != 89 || field != 90 || inst.Op != x86asm.CALL ||
							target != sourceTrimAt || newAt != 89 ||
							actualTarget != sourceTrimAt ||
							newTarget != 219968 {
							t.Fatalf(
								"unexpected raw PC-relative mismatch at %d: actual=%d expected=%d",
								at,
								actualTarget,
								newTarget,
							)
						}
					}
				}
			}
		}
		follow := true
		if p68IsDirectControlV3(facts.Op) {
			if rel, ok := inst.Args[0].(x86asm.Rel); ok {
				work = append(work, next+int(rel))
			} else if inst.Op != x86asm.CALL && inst.Op != x86asm.JMP {
				t.Fatalf("unclassified control @%d", at)
			}
			follow = inst.Op != x86asm.JMP
		} else if inst.Op == x86asm.RET || inst.Op == x86asm.UD2 || inst.Op == x86asm.HLT {
			follow = false
		}
		if follow && next < len(source.Code) {
			work = append(work, next)
		}
	}
	if len(seen) != 50051 || fields != 7967 || relocated != 926 || changed != 1 || outOfCode != 0 {
		t.Fatalf(
			"source PC-relative inventory changed: instruction=%d fields=%d relocated=%d raw-changed=%d "+
				"out-of-Code=%d",
			len(seen),
			fields,
			relocated,
			changed,
			outOfCode,
		)
	}
	t.Logf("source relocation count=%d", len(source.Relocs))
}
