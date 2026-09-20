package lower

import (
	"strings"
	"testing"
	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/semantics"
)

// memoryRuntimeV2LowerOptions mirrors what `tetra build --memory-runtime-v2
// -target linux-x64` hands the lowerer (see lowerOptionsForBuild in
// compiler/compiler_reports.go): canonical release lowering on, the physical
// owner token ABI on, and the legacy stack/region lowerings off.
func memoryRuntimeV2LowerOptions() Options {
	return Options{
		Target:                            "linux-x64",
		CanonicalReleaseLowering:          true,
		AllowIsolatedLegacyIslandLowering: true,
		PhysicalOwnerTokenABI:             true,
	}
}

const ownedSliceDropStraightLineSource = `
func main() -> Int
uses alloc, mem:
    var buf: []u8 = core.make_u8(256)
    drop(buf)
    return 0
`

const ownedSliceDropInLoopSource = `
func main() -> Int
uses alloc, mem:
    var i: Int = 0
    while i < 2:
        var buf: []u8 = core.make_u8(256)
        drop(buf)
        i = i + 1
    return 0
`

const islandDropSource = `
func make_island() -> island
uses alloc, islands, mem:
    unsafe:
        return core.island_new(64)

func main() -> Int
uses alloc, islands, mem:
    let isl: island = make_island()
    drop(isl)
    return 0
`

const islandDropClearingSliceOwnerSource = `
func main() -> Int
uses alloc, islands, mem:
    unsafe:
        let isl: island = core.island_new(64)
        var bytes: []u8 = core.island_make_u8(isl, 2)
        bytes[0] = 1
        drop(isl)
    return 0
`

// wantOwnedAllocationDropDiagnostic is the exact diagnostic body (everything
// after the position prefix) that an explicit drop of an owned allocation must
// produce when no canonical release plan is available.
const wantOwnedAllocationDropDiagnostic = ": drop of owned allocation 'buf' requires " +
	"canonical release lowering; rebuild with --memory-runtime-v2 (linux-x64)"

// TestLowerOwnedAllocationDropWithoutCanonicalReleaseReportsHonestDiagnostic
// pins the diagnostic for the one case the lowerer genuinely cannot lower: an
// explicit drop of an owned heap allocation outside canonical release
// lowering. Before this diagnostic existed the island finalizer path claimed
// it could not resolve "runtime island owner storage", naming island machinery
// for a target that is not an island.
func TestLowerOwnedAllocationDropWithoutCanonicalReleaseReportsHonestDiagnostic(
	t *testing.T,
) {
	for _, tc := range []struct {
		name    string
		source  string
		opt     Options
		wantPos string
	}{
		{
			name:    "straight line default path",
			source:  ownedSliceDropStraightLineSource,
			opt:     Options{},
			wantPos: "line 5:5",
		},
		{
			name:   "straight line stack allocation lowering",
			source: ownedSliceDropStraightLineSource,
			opt: Options{
				StackAllocationLowering:    true,
				FunctionTempRegionLowering: true,
			},
			wantPos: "line 5:5",
		},
		{
			name:    "straight line legacy owned alloc drop lowering",
			source:  ownedSliceDropStraightLineSource,
			opt:     Options{OwnedAllocDropLowering: true},
			wantPos: "line 5:5",
		},
		{
			name:    "inside while loop default path",
			source:  ownedSliceDropInLoopSource,
			opt:     Options{},
			wantPos: "line 7:9",
		},
		{
			name:   "inside while loop stack allocation lowering",
			source: ownedSliceDropInLoopSource,
			opt: Options{
				StackAllocationLowering:    true,
				FunctionTempRegionLowering: true,
			},
			wantPos: "line 7:9",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			checked := checkCallableProgram(t, tc.source)
			_, err := lowerTestProgramWithOptions(checked, tc.opt)
			if err == nil {
				t.Fatal("lowering an owned allocation drop unexpectedly succeeded")
			}
			want := tc.wantPos + wantOwnedAllocationDropDiagnostic
			if err.Error() != want {
				t.Fatalf("diagnostic = %q, want %q", err.Error(), want)
			}
			if strings.Contains(err.Error(), "island") {
				t.Fatalf(
					"owned allocation diagnostic still mentions islands: %q",
					err.Error(),
				)
			}
		})
	}
}

// TestLowerOwnedAllocationDropLowersUnderMemoryRuntimeV2 is the other half of
// the contract: the diagnostic above must only stand in for a build that truly
// cannot lower the drop, so the canonical release path has to keep lowering
// the very same programs.
func TestLowerOwnedAllocationDropLowersUnderMemoryRuntimeV2(t *testing.T) {
	for _, tc := range []struct {
		name   string
		source string
	}{
		{name: "straight line", source: ownedSliceDropStraightLineSource},
		{name: "inside while loop", source: ownedSliceDropInLoopSource},
	} {
		t.Run(tc.name, func(t *testing.T) {
			checked := checkCallableProgram(t, tc.source)
			prog, err := lowerTestProgramWithOptions(
				checked,
				memoryRuntimeV2LowerOptions(),
			)
			if err != nil {
				t.Fatalf("Lower: %v", err)
			}
			fn := requireCallableFunc(t, prog, "main")
			if got := countInstrKind(fn, ir.IRReleaseAllocation); got != 1 {
				t.Fatalf(
					"canonical allocation releases = %d, want 1: %#v",
					got,
					fn.Instrs,
				)
			}
			if got := countInstrKind(fn, ir.IRDropOwned); got != 1 {
				t.Fatalf("owned drops = %d, want 1: %#v", got, fn.Instrs)
			}
			if got := countInstrKind(fn, ir.IRIslandFree); got != 0 {
				t.Fatalf(
					"owned allocation drop emitted %d island frees: %#v",
					got,
					fn.Instrs,
				)
			}
		})
	}
}

// TestLowerOwnedAllocationDropDiagnosticLeavesIslandDropsUnchanged guards the
// blast radius: narrowing the island finalizer path must not disturb a drop
// whose target really is an island, on any lowering configuration.
func TestLowerOwnedAllocationDropDiagnosticLeavesIslandDropsUnchanged(
	t *testing.T,
) {
	for _, tc := range []struct {
		name            string
		source          string
		opt             Options
		wantIslandFrees int
	}{
		{
			name:            "aliased island default path",
			source:          islandDropSource,
			opt:             Options{},
			wantIslandFrees: 1,
		},
		{
			name:   "aliased island stack allocation lowering",
			source: islandDropSource,
			opt: Options{
				StackAllocationLowering:    true,
				FunctionTempRegionLowering: true,
			},
			wantIslandFrees: 1,
		},
		{
			name:            "island owning a slice local default path",
			source:          islandDropClearingSliceOwnerSource,
			opt:             Options{},
			wantIslandFrees: 1,
		},
		{
			name:   "island owning a slice local stack allocation lowering",
			source: islandDropClearingSliceOwnerSource,
			opt: Options{
				StackAllocationLowering:    true,
				FunctionTempRegionLowering: true,
			},
			wantIslandFrees: 1,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			checked := checkCallableProgram(t, tc.source)
			prog, err := lowerTestProgramWithOptions(checked, tc.opt)
			if err != nil {
				t.Fatalf("Lower: %v", err)
			}
			fn := requireCallableFunc(t, prog, "main")
			if got := countInstrKind(fn, ir.IRIslandFree); got != tc.wantIslandFrees {
				t.Fatalf(
					"island frees = %d, want %d: %#v",
					got,
					tc.wantIslandFrees,
					fn.Instrs,
				)
			}
		})
	}
}

// dropTargetClassifierFixture builds the smallest lowerer that
// classifyDropTargetStorage reads from: the checked local table and the
// checked type table.
func dropTargetClassifierFixture() *lowerer {
	return &lowerer{
		locals: map[string]semantics.LocalInfo{
			"isl":   {Base: 0, SlotCount: 1, TypeName: "island"},
			"buf":   {Base: 1, SlotCount: 2, TypeName: "[]u8"},
			"count": {Base: 3, SlotCount: 1, TypeName: "i32"},
			"box":   {Base: 4, SlotCount: 2, TypeName: "Box"},
			"orphan": {
				Base:      6,
				SlotCount: 1,
				TypeName:  "does.not.exist",
			},
		},
		types: map[string]*semantics.TypeInfo{
			"island": {Kind: semantics.TypeIsland, SlotCount: 1},
			"[]u8":   {Kind: semantics.TypeSlice, SlotCount: 2, ElemType: "u8"},
			"u8":     {Kind: semantics.TypeU8, SlotCount: 1},
			"i32":    {Kind: semantics.TypeI32, SlotCount: 1},
			"Box": {
				Kind:      semantics.TypeStruct,
				SlotCount: 2,
				Fields: []semantics.FieldInfo{
					{Name: "bytes", Offset: 0, TypeName: "[]u8"},
				},
				FieldMap: map[string]semantics.FieldInfo{
					"bytes": {Name: "bytes", Offset: 0, TypeName: "[]u8"},
				},
			},
		},
		islandSliceLocals:      map[string]string{},
		islandSliceOwnerTokens: map[string]int{},
	}
}

// TestClassifyDropTargetStorageSeparatesIslandsFromOwnedAllocations pins the
// one decision both halves of the fix are built on. It must come from the
// checked local and type tables, never from the target's name.
func TestClassifyDropTargetStorageSeparatesIslandsFromOwnedAllocations(
	t *testing.T,
) {
	l := dropTargetClassifierFixture()
	for _, tc := range []struct {
		name string
		path string
		want dropTargetStorageKindV1
	}{
		{name: "island owner", path: "isl", want: dropTargetStorageIslandV1},
		{
			name: "owned slice allocation",
			path: "buf",
			want: dropTargetStorageOwnedAllocationV1,
		},
		{
			name: "owned slice reached through a struct field",
			path: "box.bytes",
			want: dropTargetStorageOwnedAllocationV1,
		},
		{name: "scalar", path: "count", want: dropTargetStorageOtherV1},
		{name: "struct", path: "box", want: dropTargetStorageOtherV1},
		{
			name: "unknown local",
			path: "nope",
			want: dropTargetStorageUnresolvedV1,
		},
		{
			name: "local with an unknown type",
			path: "orphan",
			want: dropTargetStorageUnresolvedV1,
		},
		{
			name: "unknown field of a known struct",
			path: "box.missing",
			want: dropTargetStorageUnresolvedV1,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := l.classifyDropTargetStorage(tc.path); got != tc.want {
				t.Fatalf(
					"classifyDropTargetStorage(%q) = %d, want %d",
					tc.path,
					got,
					tc.want,
				)
			}
		})
	}
}

// TestEmitClearIslandSliceLocalsForFreeExprKeepsIslandInconsistencyLoud is the
// guard rail on part B of the fix. Excusing a provably owned allocation from
// island owner-token bookkeeping must not also silence the case the error was
// written for: an island whose runtime owner storage cannot be resolved is a
// real internal inconsistency and has to stay loud. Every other target shape
// keeps the error too, so that no owner can slip through to an island free.
func TestEmitClearIslandSliceLocalsForFreeExprKeepsIslandInconsistencyLoud(
	t *testing.T,
) {
	pos := frontend.Position{File: "probe.tetra", Line: 9, Col: 5}
	for _, tc := range []struct {
		name    string
		path    string
		wantErr string
	}{
		{
			name: "unresolvable target stays loud",
			path: "nope",
			wantErr: "probe.tetra:9:5: cannot resolve runtime island owner" +
				" storage for 'nope'",
		},
		{
			name:    "owned allocation target is not this helper's business",
			path:    "buf",
			wantErr: "",
		},
		{
			name: "aggregate target keeps today's error",
			path: "box",
			wantErr: "probe.tetra:9:5: cannot resolve runtime island owner" +
				" storage for 'box'",
		},
		{
			name: "scalar target keeps today's error",
			path: "count",
			wantErr: "probe.tetra:9:5: cannot resolve runtime island owner" +
				" storage for 'count'",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			l := dropTargetClassifierFixture()
			// Owner-token bookkeeping is active: this is the state in which
			// the pre-existing error could fire.
			l.trackIslandSliceOwners = true
			l.islandSliceOwnerTokens["someslice"] = 7
			err := l.emitClearIslandSliceLocalsForFreeExpr(
				&frontend.IdentExpr{Name: tc.path, At: pos},
				pos,
			)
			switch {
			case tc.wantErr == "" && err != nil:
				t.Fatalf("unexpected error: %v", err)
			case tc.wantErr != "" && err == nil:
				t.Fatalf("expected error %q, got none", tc.wantErr)
			case tc.wantErr != "" && err.Error() != tc.wantErr:
				t.Fatalf("error = %q, want %q", err.Error(), tc.wantErr)
			}
		})
	}
}
