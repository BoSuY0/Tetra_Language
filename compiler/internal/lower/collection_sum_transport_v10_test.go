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

func TestCollectionEnumSumReturnFactsV10(t *testing.T) {
	file, err := frontend.ParseFile([]byte(collectionEnumSumSourceV10), "sum-v10.tetra")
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
	f := schedule.functions["makePacket"]
	if !f.collectionOptionalExplicitV4() {
		t.Fatal("source function lost explicit v2 authority")
	}
	info := checked.Types["Packet"]
	if info == nil || info.CollectionValue == nil {
		t.Fatal("source function lost its collection element layout")
	}
	if _, err := semantics.CollectionEnumReleaseDescriptorV7(info.CollectionValue,
		f.types, f.descriptors); err != nil {
		t.Fatal(err)
	}
	if source := f.collectionImmutableInjectionV10("present"); source == nil {
		t.Fatal("immutable optional injection lost its checked source")
	}
}

func TestCollectionEnumNestedGuardMutationsV10(t *testing.T) {
	for _, mutation := range []string{
		"unchanged", "leaf_guard", "value_guard", "tag_guard", "tag_offset", "stage_guard",
	} {
		t.Run(mutation, func(t *testing.T) {
			proof, fn := collectionOptionalSourceTextIRV4(t, collectionEnumSumSourceV10)
			changed := mutation == "unchanged"
			for index := range fn.Instrs {
				instr := &fn.Instrs[index]
				if instr.CollectionEnumV7 == nil || len(instr.CollectionEnumV7.TagsV10) == 0 {
					continue
				}
				instr.CollectionEnumV7 = ir.CloneCollectionEnumV7(instr.CollectionEnumV7)
				switch mutation {
				case "leaf_guard":
					instr.CollectionEnumV7.Leaves[0].GuardsV10[1].Expected = 0
				case "value_guard":
					instr.CollectionEnumV7.ValuesV10[1].Guards = nil
				case "tag_guard":
					instr.CollectionEnumV7.TagsV10[0].Guards = nil
				case "tag_offset":
					instr.CollectionEnumV7.TagsV10[0].Offset -= 8
				case "stage_guard":
					if instr.Kind != ir.IRCollectionPutV1 {
						continue
					}
					stage := proof.collectionEnumSitesV7[index].Stage
					for i := index - len(stage); i < index; i++ {
						if fn.Instrs[i].Kind == ir.IRJmpIfZero {
							fn.Instrs[i].Kind = ir.IRJmp
							changed = true
							break
						}
					}
				default:
					continue
				}
				changed = true
				break
			}
			if !changed {
				t.Fatal("nested source guard mutation did not run")
			}
			err := proof.validateIR(fn)
			if (err == nil) != (mutation == "unchanged") ||
				mutation != "unchanged" && !strings.Contains(err.Error(), "enum collection") {
				t.Fatalf("nested source guard validator = %v", err)
			}
		})
	}
}
