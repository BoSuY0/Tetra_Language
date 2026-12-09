package plir

import (
	"testing"
	"tetra_language/compiler/frontend/module"
	"tetra_language/compiler/frontend/syntax"
	"tetra_language/compiler/ir/releasecontract"
	"tetra_language/compiler/sema/semantics"
)

const collectionEnumGuardedBirthV12 = `enum Inner:
    case bytes([]u8)
    case empty
enum Packet:
    case nested(Inner)
    case empty
func main() -> Int uses alloc, mem:
    var packets: []Packet = core.collection_new<Packet>(2)
    let inner: Inner = Inner.bytes(core.make_u8(8))
    let packet: Packet = Packet.nested(inner)
    packets[0] = packet
    return 0
`

func collectionEnumGuardedProgramV12(t *testing.T) *Program {
	t.Helper()
	file, err := frontend.ParseFile(
		[]byte(collectionEnumGuardedBirthV12), "collection-enum-guarded-v12.tetra",
	)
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

func TestCollectionEnumGuardedBirthMutationsV12(t *testing.T) {
	for _, mutation := range []string{
		"unchanged", "missing_active", "wrong_active", "duplicate_active", "missing_payload",
	} {
		t.Run(mutation, func(t *testing.T) {
			program := collectionEnumGuardedProgramV12(t)
			changed := mutation == "unchanged"
			for fi := range program.Funcs {
				for oi := range program.Funcs[fi].Ops {
					op := &program.Funcs[fi].Ops[oi]
					if op.CollectionEnumBirthV8 == nil ||
						op.CollectionEnumBirthV8.ActiveLeavesV12 == nil {
						continue
					}
					switch mutation {
					case "missing_active":
						empty := []string{}
						op.CollectionEnumBirthV8.ActiveLeavesV12 = &empty
					case "wrong_active":
						wrong := []string{"nested.0.missing"}
						op.CollectionEnumBirthV8.ActiveLeavesV12 = &wrong
					case "duplicate_active":
						path := (*op.CollectionEnumBirthV8.ActiveLeavesV12)[0]
						duplicate := []string{path, path}
						op.CollectionEnumBirthV8.ActiveLeavesV12 = &duplicate
					case "missing_payload":
						op.CollectionEnumBirthV8.Payloads = nil
					default:
						continue
					}
					changed = true
					break
				}
			}
			if !changed {
				t.Fatal("nested guarded birth mutation did not run")
			}
			err := VerifyProgram(program)
			if (err == nil) != (mutation == "unchanged") {
				t.Fatalf("verifier = %v", err)
			}
		})
	}
}

func TestCollectionEnumBirthProofV7(t *testing.T) {
	for _, mutation := range []string{
		"unchanged", "case_tag", "missing_transfer", "descriptor_guard",
	} {
		t.Run(mutation, func(t *testing.T) {
			source := `enum Packet:
    case bytes([]u8)
    case empty
func fill() -> []u8 uses alloc, mem:
    return core.make_u8(8)
func main() -> Int uses alloc, mem:
    var xs: []Packet = core.collection_new<Packet>(2)
    let first: Packet = Packet.bytes(fill())
    xs[0] = first
    let empty: Packet = Packet.empty
    xs[1] = empty
    return 0
`
			file, err := frontend.ParseFile([]byte(source), "enum-birth.tetra")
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
			program, err := FromCheckedProgram(checked)
			if err != nil {
				t.Fatal(err)
			}
			var fn Function
			for _, candidate := range program.Funcs {
				if candidate.Name == "main" {
					fn = candidate
				}
			}
			descriptors := releaseDescriptorsInPool(program.ReleaseDescriptorPool)
			changed := mutation == "unchanged"
			for i := range fn.Ops {
				op := &fn.Ops[i]
				if !CollectionEnumBirthV7(*op) || len(op.ReleaseUses) != 2 {
					continue
				}
				switch mutation {
				case "case_tag":
					op.Note = collectionEnumBirthNoteV7 + "1"
				case "missing_transfer":
					op.ReleaseUses = op.ReleaseUses[1:]
				case "descriptor_guard":
					id := op.ReleaseUses[1].DescriptorID
					value := descriptors[id]
					value.Children = append([]releasecontract.ReleaseChildV1(nil), value.Children...)
					value.Children[0].Guards = append([]releasecontract.ReleaseGuardV1(nil),
						value.Children[0].Guards...)
					wrong := int32(1)
					value.Children[0].Guards[0].ExpectedOrdinal = &wrong
					descriptors[id] = value
				}
				changed = true
				break
			}
			if !changed {
				t.Fatal("enum birth mutation did not run")
			}
			err = verifyCollectionEnumBirthSitesV7(fn, descriptors)
			if (err == nil) != (mutation == "unchanged") {
				t.Fatalf("enum birth proof = %v", err)
			}
		})
	}
}
