package lower

import (
	"strings"
	"testing"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/memorypipeline"
	"tetra_language/compiler/internal/module"
	"tetra_language/compiler/internal/semantics"
)

const aliasedAggregateReturnLowerSourceV12 = `
module main

struct SharedBuffer:
    storage: []u8
    empty_view: []u8

func pack(storage: []u8) -> SharedBuffer:
    return SharedBuffer(storage: storage, empty_view: storage.prefix(0))

func main() -> Int
uses alloc, mem:
    let storage: []u8 = core.make_u8(16)
    let packed: SharedBuffer = pack(storage)
    return packed.storage.len + packed.empty_view.len - 16
`

const nestedAliasedAggregateReturnLowerSourceV12 = `
module main

struct Cache:
    words: []i32
    pixels: []u8

struct Surface:
    pixels: []u8
    words: []i32
    scratch: []u8
    clips: []i32
    cache: Cache

func pack(pixels: []u8, scratch: []u8, clips: []i32) -> Surface:
    let disabled: Cache = Cache(words: clips.prefix(0), pixels: scratch.prefix(0))
    return Surface(
        pixels: pixels,
        words: clips.prefix(0),
        scratch: scratch,
        clips: clips,
        cache: disabled,
    )

func main() -> Int
uses alloc, mem:
    let pixels: []u8 = core.make_u8(16)
    let scratch: []u8 = core.make_u8(8)
    let clips: []i32 = core.make_i32(4)
    let surface: Surface = pack(pixels, scratch, clips)
    return surface.pixels.len + surface.scratch.len + surface.clips.len - 28
`

func lowerAliasedAggregateReturnV12(
	t *testing.T,
	source string,
) (*memorypipeline.State, *ProgramResult, error) {
	t.Helper()
	file, err := frontend.ParseFile([]byte(source), "aliased_aggregate_return_v12.tetra")
	if err != nil {
		t.Fatal(err)
	}
	checked, err := semantics.CheckWorldOpt(&module.World{
		EntryModule: file.Module,
		Files:       []*frontend.FileAST{file},
		ByModule:    map[string]*frontend.FileAST{file.Module: file},
	}, semantics.CheckOptions{
		RequireMain:                 true,
		CanonicalAggregateReleaseV1: true,
		ExplicitMemoryRuntimeV2:     true,
	})
	if err != nil {
		return nil, nil, err
	}
	state, err := memorypipeline.Build(
		checked,
		memorypipeline.Options{Target: "linux-x64"},
	)
	if err != nil {
		return nil, nil, err
	}
	result, err := LowerPlannedProgram(checked, state.Plan, Options{
		Target:                   "linux-x64",
		CanonicalReleaseLowering: true,
		PhysicalOwnerTokenABI:    true,
	})
	return state, result, err
}

func TestAliasedAggregateReturnLowerV12AdmitsEmptyPrefixView(t *testing.T) {
	for _, test := range []struct {
		name   string
		source string
	}{
		{name: "direct", source: aliasedAggregateReturnLowerSourceV12},
		{
			name: "nonempty-prefix",
			source: strings.Replace(
				aliasedAggregateReturnLowerSourceV12,
				"empty_view: storage.prefix(0)",
				"empty_view: storage.prefix(3)",
				1,
			),
		},
		{
			name: "shared-immutable-direct-alias",
			source: strings.Replace(
				aliasedAggregateReturnLowerSourceV12,
				"empty_view: storage.prefix(0)",
				"empty_view: storage",
				1,
			),
		},
		{
			name: "shared-mutable-direct-alias",
			source: strings.Replace(
				aliasedAggregateReturnLowerSourceV12,
				"    return SharedBuffer(storage: storage, "+
					"empty_view: storage.prefix(0))",
				"    var alias: []u8 = storage\n"+
					"    return SharedBuffer(storage: storage, empty_view: alias)",
				1,
			),
		},
		{
			name: "mutable-reassignment-before-frozen-alias",
			source: strings.Replace(
				aliasedAggregateReturnLowerSourceV12,
				"    return SharedBuffer(storage: storage, "+
					"empty_view: storage.prefix(0))",
				"    var alias: []u8 = storage.prefix(0)\n"+
					"    alias = storage.prefix(3)\n"+
					"    let frozen: []u8 = alias\n"+
					"    return SharedBuffer(storage: storage, empty_view: frozen)",
				1,
			),
		},
		{name: "nested-immutable-carrier", source: nestedAliasedAggregateReturnLowerSourceV12},
	} {
		t.Run(test.name, func(t *testing.T) {
			state, result, err := lowerAliasedAggregateReturnV12(t, test.source)
			if err != nil {
				t.Fatal(err)
			}
			if err := VerifyProgram(result.Program); err != nil {
				t.Fatal(err)
			}
			if err := state.ApplyLowering(result.Program, result.Evidence); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestAliasedAggregateReturnLowerV12KeepsPreciseRefusals(t *testing.T) {
	for _, test := range []struct {
		name, old, replacement, want string
	}{
		{
			name: "mutation-after-frozen-alias",
			old: "    return SharedBuffer(storage: storage, " +
				"empty_view: storage.prefix(0))",
			replacement: "    var carrier: []u8 = storage\n" +
				"    let alias: []u8 = carrier\n" +
				"    carrier = storage.prefix(0)\n" +
				"    return SharedBuffer(storage: storage, empty_view: alias)",
			want: "changes after alias leaf",
		},
		{
			name: "control-flow-mutation-before-alias",
			old: "    return SharedBuffer(storage: storage, " +
				"empty_view: storage.prefix(0))",
			replacement: "    var carrier: []u8 = storage\n" +
				"    if storage.len > 0:\n" +
				"        carrier = storage.prefix(1)\n" +
				"    let alias: []u8 = carrier\n" +
				"    return SharedBuffer(storage: storage, empty_view: alias)",
			want: "has an unproved mutation before alias leaf",
		},
		{
			name: "dynamic-prefix",
			old: "    return SharedBuffer(storage: storage, " +
				"empty_view: storage.prefix(0))",
			replacement: "    let count: Int = 1\n" +
				"    return SharedBuffer(storage: storage, " +
				"empty_view: storage.prefix(count))",
			want: "must use a literal prefix length",
		},
		{
			name:        "unproved-suffix-view",
			old:         "empty_view: storage.prefix(0)",
			replacement: "empty_view: storage.suffix(0)",
			want:        "must be a direct owner or literal prefix view",
		},
		{
			name: "no-direct-owner",
			old:  "storage: storage, empty_view: storage.prefix(0)",
			replacement: "storage: storage.prefix(0), " +
				"empty_view: storage.prefix(0)",
			want: "has no direct owner leaf",
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			source := strings.Replace(
				aliasedAggregateReturnLowerSourceV12,
				test.old,
				test.replacement,
				1,
			)
			_, _, err := lowerAliasedAggregateReturnV12(t, source)
			if err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("lowering error = %v, want %q", err, test.want)
			}
		})
	}
}

func TestAliasedAggregateReturnTokenCopyV12AuthenticatesLastWriteChain(t *testing.T) {
	load := func(local int) ir.IRInstr {
		return ir.IRInstr{Kind: ir.IRLoadLocal, Local: local}
	}
	store := func(local int) ir.IRInstr {
		return ir.IRInstr{Kind: ir.IRStoreLocal, Local: local}
	}
	for _, test := range []struct {
		name         string
		instrs       []ir.IRInstr
		local, owner int
		want         bool
	}{
		{name: "same-local", local: 3, owner: 3, want: true},
		{
			name: "direct-copy", instrs: []ir.IRInstr{load(3), store(4)},
			local: 4, owner: 3, want: true,
		},
		{
			name:   "copy-chain",
			instrs: []ir.IRInstr{load(3), store(4), load(4), store(5)},
			local:  5, owner: 3, want: true,
		},
		{name: "missing-write", local: 4, owner: 3},
		{
			name: "wrong-source", instrs: []ir.IRInstr{load(2), store(4)},
			local: 4, owner: 3,
		},
		{
			name:   "non-copy-write",
			instrs: []ir.IRInstr{load(3), {Kind: ir.IRConstI32}, store(4)},
			local:  4, owner: 3,
		},
		{
			name: "last-write-wins",
			instrs: []ir.IRInstr{
				load(3), store(4), load(2), store(4),
			},
			local: 4, owner: 3,
		},
		{
			name: "cycle",
			instrs: []ir.IRInstr{
				load(5), store(4), load(4), store(5),
			},
			local: 5, owner: 3,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			l := &lowerer{instrs: test.instrs}
			if got := l.aliasedAggregateReturnTokenCopyV12(test.local, test.owner); got != test.want {
				t.Fatalf("token copy = %t, want %t", got, test.want)
			}
		})
	}
}
