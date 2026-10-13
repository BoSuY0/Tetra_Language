package lower

import (
	"testing"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/memorypipeline"
	"tetra_language/compiler/internal/module"
	"tetra_language/compiler/internal/releasecontract"
	"tetra_language/compiler/internal/semantics"
)

const collectionOptionalSourceV4 = `func fill() -> []u8 uses alloc, mem:
    return core.make_u8(1048576)
func main() -> Int uses alloc, mem:
    var xs: []([]u8?) = core.collection_new<[]u8?>(32768)
    let some: []u8? = fill()
    xs[0] = some
    if let view = xs[0]:
        if view.len != 1048576:
            return 1
    else:
        return 2
    let taken: []u8? = xs[0]
    xs[0] = taken
    let empty: []u8? = none
    xs[0] = empty
    let absent: []u8? = xs[0]
    xs[0] = absent
    return 0
`

func collectionOptionalSourceIRV4(t *testing.T) (*canonicalReleaseFunction, ir.IRFunc) {
	return collectionOptionalSourceTextIRV4(t, collectionOptionalSourceV4)
}

func collectionOptionalSourceTextIRV4(
	t *testing.T, source string,
) (*canonicalReleaseFunction, ir.IRFunc) {
	t.Helper()
	file, err := frontend.ParseFile([]byte(source), "collection-optional.tetra")
	if err != nil {
		t.Fatal(err)
	}
	checked, err := semantics.CheckWorldOpt(&module.World{
		EntryModule: file.Module, Files: []*frontend.FileAST{file},
		ByModule: map[string]*frontend.FileAST{file.Module: file},
	}, semantics.CheckOptions{
		RequireMain: true, CanonicalAggregateReleaseV1: true, ExplicitMemoryRuntimeV2: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	state, err := memorypipeline.Build(checked, memorypipeline.Options{Target: "linux-x64"})
	if err != nil {
		t.Fatal(err)
	}
	schedule, err := buildCanonicalReleaseProgram(checked, state.PLIR, state.Plan)
	if err != nil {
		t.Fatal(err)
	}
	result, err := lowerWithVerifiedPlan(checked, state.Plan, Options{
		Target: "linux-x64", CanonicalReleaseLowering: true, PhysicalOwnerTokenABI: true,
	}, schedule)
	if err != nil {
		t.Fatal(err)
	}
	for _, fn := range result.Program.Funcs {
		if fn.Name == "main" {
			return schedule.functions[fn.Name], fn
		}
	}
	t.Fatal("guarded collection main was not lowered")
	return nil, ir.IRFunc{}
}

func TestCollectionOptionalSourceBirthsV4(t *testing.T) {
	proof, fn := collectionOptionalSourceTextIRV4(t, `func fill() -> []u8 uses alloc, mem:
    return core.make_u8(1048576)
func main() -> Int uses alloc, mem:
    var xs: []([]u8?) = core.collection_new<[]u8?>(2)
    let some: []u8? = fill()
    xs[0] = some
    let empty: []u8? = none
    xs[1] = empty
    return xs.len - 2
`)
	if err := proof.validateIR(fn); err != nil {
		t.Fatal(err)
	}
}

func TestCollectionOptionalSourceReadV4(t *testing.T) {
	proof, fn := collectionOptionalSourceTextIRV4(t, `func fill() -> []u8 uses alloc, mem:
    return core.make_u8(1048576)
func main() -> Int uses alloc, mem:
    var xs: []([]u8?) = core.collection_new<[]u8?>(2)
    let some: []u8? = fill()
    xs[0] = some
    if let view = xs[0]:
        if view.len != 1048576:
            return 1
    else:
        return 2
    let empty: []u8? = none
    xs[0] = empty
    if let unexpected = xs[0]:
        return 3
    return 0
`)
	if err := proof.validateIR(fn); err != nil {
		t.Fatal(err)
	}
}

func TestCollectionOptionalSourceGuardV4(t *testing.T) {
	for _, mutation := range []string{
		"unchanged", "make_tag", "read_tag", "take_tag", "put_tag", "drop_tag",
		"missing_read_guard", "take_token", "put_token", "put_source_tag", "put_branch",
		"shifted_read_guard", "release_descriptor_guard",
	} {
		t.Run(mutation, func(t *testing.T) {
			proof, fn := collectionOptionalSourceIRV4(t)
			if err := proof.validateIR(fn); err != nil {
				t.Fatal(err)
			}
			kind := map[string]ir.IRInstrKind{
				"make_tag": ir.IRCollectionMakeV1, "read_tag": ir.IRCollectionLoadV1,
				"take_tag": ir.IRCollectionTakeV1, "put_tag": ir.IRCollectionPutV1,
				"drop_tag": ir.IRDropOwned, "missing_read_guard": ir.IRCollectionLoadV1,
				"take_token": ir.IRCollectionTakeV1, "put_token": ir.IRCollectionPutV1,
				"put_source_tag": ir.IRCollectionPutV1, "put_branch": ir.IRCollectionPutV1,
				"shifted_read_guard":       ir.IRCollectionLoadV1,
				"release_descriptor_guard": ir.IRCollectionPutV1,
			}[mutation]
			changed := mutation == "unchanged"
			for index := range fn.Instrs {
				instr := &fn.Instrs[index]
				if instr.Kind != kind || instr.CollectionOptionalV4 == nil {
					continue
				}
				copy := *instr.CollectionOptionalV4
				instr.CollectionOptionalV4 = &copy
				switch mutation {
				case "missing_read_guard":
					instr.CollectionOptionalV4 = nil
				case "take_token", "put_token":
					instr.CollectionTokenLocals = append([]int(nil), instr.CollectionTokenLocals...)
					instr.CollectionTokenLocals[0]++
				case "put_source_tag":
					fn.Instrs[index-9].Local++
				case "put_branch":
					fn.Instrs[index-6].Kind = ir.IRJmp
				case "shifted_read_guard":
					copy.ValueBytes, copy.TagOffset, copy.FilledOffset, copy.Stride = 32, 24, 32, 56
					copy.Leaves = append([]ir.CollectionOptionalLeafV4(nil), copy.Leaves...)
					copy.Leaves[0].TagOffset = 24
					copy.Leaves[0].TokenOffset, copy.Leaves[0].LiveOffset = 40, 48
					instr.ArgSlots, instr.CollectionStride = 4, 56
					instr.CollectionSlotOffsets = []uint32{0, 8, 16, 24}
					instr.CollectionTokenOffsets, instr.CollectionLiveOffsets = []uint32{40}, []uint32{48}
					if err := ir.ValidateCollectionOptionalInstructionV4(*instr); err != nil {
						t.Fatalf("shifted guard must remain physically valid: %v", err)
					}
				case "release_descriptor_guard":
					binding := proof.bindings[instr.ReleaseTransferPlan.BindingID]
					descriptor := proof.descriptors[binding.binding.DescriptorID]
					descriptor.Children = append([]releasecontract.ReleaseChildV1(nil),
						descriptor.Children...)
					if len(descriptor.Children) != 1 || len(descriptor.Children[0].Guards) != 1 {
						t.Fatal("source optional needs one guarded leaf")
					}
					descriptor.Children[0].Guards = append([]releasecontract.ReleaseGuardV1(nil),
						descriptor.Children[0].Guards...)
					wrong := int32(0)
					descriptor.Children[0].Guards[0].ExpectedOrdinal = &wrong
					proof.descriptors[binding.binding.DescriptorID] = descriptor
				default:
					copy.TagOffset = 0
				}
				changed = true
				break
			}
			if !changed {
				t.Fatalf("mutation %s did not exercise a guarded instruction", mutation)
			}
			err := proof.validateIR(fn)
			if (err == nil) != (mutation == "unchanged") {
				t.Fatalf("source-backed guard validation: %v", err)
			}
		})
	}
}
