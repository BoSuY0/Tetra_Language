package plir

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"tetra_language/compiler/internal/releasecontract"
	"tetra_language/compiler/internal/semantics"
)

const collectionFieldProofSourceV1 = `struct Crate:
    entries: [][]u8
func fresh() -> []u8 uses alloc, mem:
    let bytes: []u8 = core.make_u8(2)
    return bytes
func supply() -> [][]u8 uses alloc, mem:
    var collection: [][]u8 = core.collection_new<[]u8>(2)
    let first: []u8 = fresh()
    collection[0] = first
    let last: []u8 = fresh()
    collection[1] = last
    return collection
func wrap() -> Crate uses alloc, mem:
    var incoming: [][]u8 = supply()
    let packed: Crate = Crate(entries: incoming)
    return packed
func main() -> Int uses alloc, mem:
    let received: Crate = wrap()
    return received.entries[1].len - 2
`

func TestCollectionFieldResultProofV1(t *testing.T) {
	checked := checkedCollectionResultProgramV1(t, collectionFieldProofSourceV1)
	prog, proof, err := buildCollectionFieldCandidateV1(checked, "main", "wrap")
	if err != nil {
		t.Fatal(err)
	}
	if proof.field != "entries" || proof.valueSlot != 0 || proof.tokenSlot != 2 ||
		proof.resultValue != "local:received" ||
		proof.layout.Stride != checked.Types["[][]u8"].CollectionElement.Stride ||
		proof.calleeToken == "" || proof.callerToken == "" {
		t.Fatalf("incomplete transfer proof: %+v", proof)
	}
	if err := verifyCollectionFieldProofV1(checked, prog, "main", "wrap", proof); err != nil {
		t.Fatal(err)
	}
	if _, err := FromCheckedProgram(checked); err == nil ||
		!strings.Contains(err.Error(), "lacks an element release contract") {
		t.Fatalf("the normal builder did not keep the aggregate route closed: %v", err)
	}
}

func TestCollectionFieldResultProofMutationsV1(t *testing.T) {
	for _, test := range []struct {
		name   string
		change func(*Program, *collectionFieldResultProofV1)
	}{
		{"path", func(_ *Program, p *collectionFieldResultProofV1) { p.field = "foreign" }},
		{"layout", func(_ *Program, p *collectionFieldResultProofV1) {
			p.layout.OwnedLeaves[0].LiveOffset++
		}},
		{"element descriptor", func(_ *Program, p *collectionFieldResultProofV1) {
			p.elementDescriptor = p.backingDescriptor
		}},
		{"callee owner", func(_ *Program, p *collectionFieldResultProofV1) {
			p.calleeBinding = p.callerBinding
		}},
		{"caller token slot", func(_ *Program, p *collectionFieldResultProofV1) {
			p.tokenSlot = p.valueSlot
		}},
		{"indirect call", func(prog *Program, _ *collectionFieldResultProofV1) {
			collectionFieldFunctionV1(prog, "main").Ops[0].CallDispatch = CallDispatchIndirect
		}},
		{"missing root", func(prog *Program, _ *collectionFieldResultProofV1) {
			collectionFieldFunctionV1(prog, "wrap").Summary.ReturnReleaseDescriptor = nil
		}},
		{"foreign root", func(prog *Program, _ *collectionFieldResultProofV1) {
			collectionFieldFunctionV1(prog, "wrap").Summary.ReturnReleaseDescriptor =
				collectionFieldFunctionV1(prog, "supply").Summary.ReturnReleaseDescriptor
		}},
		{"ambiguous root", func(prog *Program, _ *collectionFieldResultProofV1) {
			index := 0
			collectionFieldFunctionV1(prog, "wrap").
				Summary.ReturnReleaseDescriptor.TypeParamIndex = &index
		}},
		{"callee missing transfer", func(prog *Program, _ *collectionFieldResultProofV1) {
			collectionFieldFunctionV1(prog, "wrap").Ops[3].ReleaseUses = nil
		}},
		{"wrong packed field", func(prog *Program, _ *collectionFieldResultProofV1) {
			collectionFieldFunctionV1(prog, "wrap").Ops[1].Outputs[0] = "packed.other"
		}},
		{"foreign element store", func(prog *Program, _ *collectionFieldResultProofV1) {
			collectionFieldFunctionV1(prog, "supply").Ops[4].Inputs[1] = "0"
		}},
		{"moved element", func(prog *Program, _ *collectionFieldResultProofV1) {
			source := collectionFieldFunctionV1(prog, "supply")
			source.Ops[4].Kind = OpIndexLoad
		}},
		{"missing cleanup", func(prog *Program, _ *collectionFieldResultProofV1) {
			collectionFieldFunctionV1(prog, "main").CleanupPlan = nil
		}},
		{"duplicate cleanup", func(prog *Program, _ *collectionFieldResultProofV1) {
			caller := collectionFieldFunctionV1(prog, "main")
			caller.CleanupPlan = append(caller.CleanupPlan, caller.CleanupPlan[0])
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			checked := checkedCollectionResultProgramV1(t, collectionFieldProofSourceV1)
			prog, proof, err := buildCollectionFieldCandidateV1(checked, "main", "wrap")
			if err != nil {
				t.Fatal(err)
			}
			test.change(prog, &proof)
			if err := verifyCollectionFieldProofV1(checked, prog, "main", "wrap", proof); err == nil {
				t.Fatal("invalid field result handoff was verified")
			}
		})
	}
	t.Run("foreign checked layout", func(t *testing.T) {
		checked := checkedCollectionResultProgramV1(t, collectionFieldProofSourceV1)
		prog, proof, err := buildCollectionFieldCandidateV1(checked, "main", "wrap")
		if err != nil {
			t.Fatal(err)
		}
		checked.Types["[][]u8"].CollectionElement.Stride++
		err = verifyCollectionFieldProofV1(checked, prog, "main", "wrap", proof)
		if err == nil || !strings.Contains(err.Error(), "no canonical element destruction layout") {
			t.Fatalf("foreign checked layout: got %v", err)
		}
	})
}

func TestCollectionFieldResultProofRefusesUnclosedSourceV1(t *testing.T) {
	for _, test := range []struct{ name, from, to, want string }{
		{
			"additional live owner",
			"    return packed",
			"    let surplus: []u8 = fresh()\n    return packed",
			"only live owner",
		},
		{
			"uninitialized element",
			"core.collection_new<[]u8>(2)",
			"core.collection_new<[]u8>(3)",
			"backing length or element layout is not exact",
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			source := strings.Replace(collectionFieldProofSourceV1, test.from, test.to, 1)
			checked := checkedCollectionResultProgramV1(t, source)
			_, _, err := buildCollectionFieldCandidateV1(checked, "main", "wrap")
			if err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("got %v, want %q", err, test.want)
			}
		})
	}
}

func buildCollectionFieldCandidateV1(
	checked *semantics.CheckedProgram, caller, callee string,
) (*Program, collectionFieldResultProofV1, error) {
	fail := func(err error) (*Program, collectionFieldResultProofV1, error) {
		return nil, collectionFieldResultProofV1{}, err
	}
	sig, found := checked.FuncSigs[callee]
	if !found || !collectionFieldLocalSignatureV1(sig) || sig.ReturnReleaseDescriptor != nil {
		return fail(fmt.Errorf("collection field result: expected a local owned candidate"))
	}
	contract, err := semantics.DeriveCollectionFieldResultContractV1(sig.ReturnType, checked.Types)
	if err != nil {
		return fail(err)
	}
	staged := *checked
	staged.FuncSigs = maps.Clone(checked.FuncSigs)
	sig.ReturnReleaseDescriptor = contract.ResultRelease.Root
	staged.FuncSigs[callee] = sig
	staged.ReleaseDescriptors = slices.Clone(checked.ReleaseDescriptors)
	descriptors := releaseDescriptorsInPool(releasecontract.ReleaseDescriptorPoolV1{
		Descriptors: checked.ReleaseDescriptors,
	})
	for _, descriptor := range contract.ResultRelease.Pool.Descriptors {
		if descriptor.ID == contract.ResultRelease.Root.DescriptorID &&
			descriptors[descriptor.ID].ID == "" {
			staged.ReleaseDescriptors = append(staged.ReleaseDescriptors, descriptor)
		}
	}
	prog, err := FromCheckedProgram(&staged)
	if err != nil {
		return fail(err)
	}
	proof, err := deriveCollectionFieldProofV1(checked, prog, caller, callee)
	if err != nil {
		return fail(err)
	}
	return prog, proof, nil
}
