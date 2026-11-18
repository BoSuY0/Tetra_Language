package plir

import (
	"fmt"
	"sort"
	"strings"
	"testing"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/module"
	"tetra_language/compiler/internal/releasecontract"
	"tetra_language/compiler/internal/semantics"
)

const collectionEnumInnerCaseSubstitutionSourceV12 = `enum Inner:
    case first([]u8)
    case second([]u8)
enum Packet:
    case nested(Inner)
    case empty
func main() -> Int uses alloc, mem:
    var packets: []Packet = core.collection_new<Packet>(2)
    let inner: Inner = Inner.first(core.make_u8(8))
    let packet: Packet = Packet.nested(inner)
    packets[0] = packet
    return 0
`

const collectionEnumGuardChainMutationsSourceV12 = `enum Inner:
    case first([]u8, []u8)
    case second([]u8, []u8)
enum Middle:
    case deep(Inner)
    case shallow([]u8, []u8)
enum Packet:
    case nested(Middle)
    case alternate(Middle)
func main() -> Int uses alloc, mem:
    var packets: []Packet = core.collection_new<Packet>(2)
    let inner: Inner = Inner.first(core.make_u8(8), core.make_u8(16))
    let middle: Middle = Middle.deep(inner)
    let packet: Packet = Packet.nested(middle)
    packets[0] = packet
    return 0
`

func collectionEnumGuardChainProgramV12(t *testing.T, source string) *Program {
	t.Helper()
	file, err := frontend.ParseFile([]byte(source), "collection-enum-guard-chain-v12.tetra")
	if err != nil {
		t.Fatal(err)
	}
	checked, err := semantics.CheckWorldOpt(&module.World{
		EntryModule: file.Module,
		Files:       []*frontend.FileAST{file},
		ByModule:    map[string]*frontend.FileAST{file.Module: file},
	}, semantics.CheckOptions{
		RequireMain: true, CanonicalAggregateReleaseV1: true, ExplicitMemoryRuntimeV2: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	program, err := FromCheckedProgram(checked)
	if err != nil {
		t.Fatal(err)
	}
	return program
}

func mutateCollectionEnumGuardChainV12(
	t *testing.T,
	program *Program,
	replacements map[string]string,
	rootOrdinal int,
) (string, string, string) {
	t.Helper()
	for functionIndex := range program.Funcs {
		fn := &program.Funcs[functionIndex]
		if fn.Name != "main" {
			continue
		}
		bindings := map[string]int{}
		for bindingIndex := range fn.ReleaseBindings {
			bindings[fn.ReleaseBindings[bindingIndex].ID] = bindingIndex
		}
		for operationIndex := range fn.Ops {
			op := &fn.Ops[operationIndex]
			if op.CollectionEnumBirthV8 == nil ||
				op.CollectionEnumBirthV8.ActiveLeavesV12 == nil ||
				len(op.Outputs) != 1 || op.Outputs[0] != "packet" {
				continue
			}
			if rootOrdinal >= 0 {
				op.Note = fmt.Sprintf("%s%d", collectionEnumBirthNoteV7, rootOrdinal)
			}
			firstSource, firstTarget := "", ""
			for payloadIndex := range op.CollectionEnumBirthV8.Payloads {
				payload := &op.CollectionEnumBirthV8.Payloads[payloadIndex]
				target, changed := replacements[payload.LeafPath]
				if !changed {
					continue
				}
				if firstSource == "" {
					firstSource, firstTarget = payload.LeafPath, target
				}
				payload.LeafPath = target
			}
			if firstSource == "" {
				t.Fatal("nested enum guard-chain mutation did not match a payload")
			}
			active := make([]string, len(op.CollectionEnumBirthV8.Payloads))
			for index, payload := range op.CollectionEnumBirthV8.Payloads {
				active[index] = payload.LeafPath
			}
			sort.Strings(active)
			op.CollectionEnumBirthV8.ActiveLeavesV12 = &active

			rootIndex := -1
			for _, use := range op.ReleaseUses {
				if use.Role == ReleaseUseProduce {
					rootIndex = bindings[use.BindingID]
				}
			}
			if rootIndex < 0 {
				t.Fatal("nested enum root release binding is absent")
			}
			root := fn.ReleaseBindings[rootIndex]
			for tokenIndex := range root.Tokens {
				root.Tokens[tokenIndex].Allocation = releasecontract.ReleaseAllocationRefV1{
					Kind: releasecontract.ReleaseAllocationInherited,
				}
			}
			for _, payload := range op.CollectionEnumBirthV8.Payloads {
				sourceIndex, found := bindings[payload.BindingID]
				if !found || len(fn.ReleaseBindings[sourceIndex].Tokens) != 1 {
					t.Fatal("nested enum transfer binding is absent")
				}
				bound := false
				for tokenIndex := range root.Tokens {
					if strings.ReplaceAll(
						root.Tokens[tokenIndex].LeafPath,
						"/",
						".",
					) == payload.LeafPath {
						root.Tokens[tokenIndex].Allocation =
							fn.ReleaseBindings[sourceIndex].Tokens[0].Allocation
						bound = true
						break
					}
				}
				if !bound {
					t.Fatalf("nested enum root has no token for %q", payload.LeafPath)
				}
			}
			final, err := releasecontract.FinalizeReleaseBindingV1(
				root,
				program.ReleaseDescriptorPool,
			)
			if err != nil {
				t.Fatal(err)
			}
			fn.ReleaseBindings[rootIndex] = final
			return op.ID, firstSource, firstTarget
		}
	}
	t.Fatal("nested collection enum birth is absent")
	return "", "", ""
}

func requireCollectionEnumGuardChainRefusalV12(
	t *testing.T,
	program *Program,
	opID string,
	sourcePath string,
	targetPath string,
) {
	t.Helper()
	want := fmt.Sprintf(
		"plir verifier: main operation %s nested enum birth payload path %q "+
			"differs from source-bound path %q",
		opID,
		targetPath,
		sourcePath,
	)
	err := VerifyProgram(program)
	if err == nil || err.Error() != want {
		t.Fatalf("verifier = %v, want %q", err, want)
	}
}

func TestCollectionEnumInnerCaseSubstitutionRefusedV12(t *testing.T) {
	program := collectionEnumGuardChainProgramV12(
		t,
		collectionEnumInnerCaseSubstitutionSourceV12,
	)
	opID, sourcePath, targetPath := mutateCollectionEnumGuardChainV12(
		t,
		program,
		map[string]string{
			"nested.0.first.0": "nested.0.second.0",
		},
		-1,
	)
	requireCollectionEnumGuardChainRefusalV12(
		t,
		program,
		opID,
		sourcePath,
		targetPath,
	)
}

func TestCollectionEnumGuardChainMutationsRefusedV12(t *testing.T) {
	for _, row := range []struct {
		name         string
		replacements map[string]string
		rootOrdinal  int
	}{
		{
			name: "different_outer_case",
			replacements: map[string]string{
				"nested.0.deep.0.first.0": "alternate.0.deep.0.first.0",
				"nested.0.deep.0.first.1": "alternate.0.deep.0.first.1",
			},
			rootOrdinal: 1,
		},
		{
			name: "different_nesting_depth",
			replacements: map[string]string{
				"nested.0.deep.0.first.0": "nested.0.shallow.0",
				"nested.0.deep.0.first.1": "nested.0.shallow.1",
			},
			rootOrdinal: -1,
		},
		{
			name: "reordered_payload_index",
			replacements: map[string]string{
				"nested.0.deep.0.first.0": "nested.0.deep.0.first.1",
				"nested.0.deep.0.first.1": "nested.0.deep.0.first.0",
			},
			rootOrdinal: -1,
		},
	} {
		t.Run(row.name, func(t *testing.T) {
			program := collectionEnumGuardChainProgramV12(
				t,
				collectionEnumGuardChainMutationsSourceV12,
			)
			opID, sourcePath, targetPath := mutateCollectionEnumGuardChainV12(
				t,
				program,
				row.replacements,
				row.rootOrdinal,
			)
			requireCollectionEnumGuardChainRefusalV12(
				t,
				program,
				opID,
				sourcePath,
				targetPath,
			)
		})
	}
}
