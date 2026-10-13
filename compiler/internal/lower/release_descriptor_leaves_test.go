package lower

import (
	"reflect"
	"strings"
	"testing"

	"tetra_language/compiler/internal/allocplan"
	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/plir"
	"tetra_language/compiler/internal/releasecontract"
	"tetra_language/compiler/internal/releasederive"
	"tetra_language/compiler/internal/semantics"
)

func TestEmitCanonicalReleaseLeafGuardsUsesExactStateBits(t *testing.T) {
	l := &lowerer{localSlots: 8}
	leaf := canonicalReleaseLeaf{
		path: "payload",
		guards: []canonicalReleaseLeafGuard{
			{stateLocal: 4, bitIndex: 7},
			{stateLocal: 5, bitIndex: 63},
		},
	}
	if err := l.emitCanonicalReleaseLeafGuards(
		leaf,
		9,
		frontend.Position{},
	); err != nil {
		t.Fatalf("emitCanonicalReleaseLeafGuards: %v", err)
	}
	want := []ir.IRInstr{
		{Kind: ir.IRLoadLocal, Local: 4},
		{Kind: ir.IRTestBitI64, Imm: 7},
		{Kind: ir.IRJmpIfZero, Label: 9},
		{Kind: ir.IRLoadLocal, Local: 5},
		{Kind: ir.IRTestBitI64, Imm: 63},
		{Kind: ir.IRJmpIfZero, Label: 9},
	}
	if !reflect.DeepEqual(l.instrs, want) {
		t.Fatalf("guard instructions = %#v, want %#v", l.instrs, want)
	}
}

func TestEmitCanonicalReleaseLeafGuardsUsesRuntimeDiscriminantsV1(t *testing.T) {
	for _, test := range []struct {
		name  string
		guard canonicalReleaseLeafGuard
		want  []ir.IRInstr
	}{
		{
			name: "enum tag",
			guard: canonicalReleaseLeafGuard{
				kind:       releasecontract.ReleaseGuardEnumTagEq,
				valueLocal: 4, expectedOrdinal: 2,
			},
			want: []ir.IRInstr{
				{Kind: ir.IRLoadLocal, Local: 4},
				{Kind: ir.IRConstI32, Imm: 2},
				{Kind: ir.IRCmpEqI32},
				{Kind: ir.IRJmpIfZero, Label: 9},
			},
		},
		{
			name: "optional presence",
			guard: canonicalReleaseLeafGuard{
				kind:       releasecontract.ReleaseGuardOptionalPresent,
				valueLocal: 5,
			},
			want: []ir.IRInstr{
				{Kind: ir.IRLoadLocal, Local: 5},
				{Kind: ir.IRJmpIfZero, Label: 9},
			},
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			l := &lowerer{localSlots: 8}
			leaf := canonicalReleaseLeaf{path: "payload", guards: []canonicalReleaseLeafGuard{
				test.guard,
			}}
			if err := l.emitCanonicalReleaseLeafGuards(
				leaf, 9, frontend.Position{},
			); err != nil {
				t.Fatalf("emitCanonicalReleaseLeafGuards: %v", err)
			}
			if !reflect.DeepEqual(l.instrs, test.want) {
				t.Fatalf("guard instructions = %#v, want %#v", l.instrs, test.want)
			}
		})
	}
}

func TestEmitCanonicalReleaseCleanupExpandsRootInLeafOrder(t *testing.T) {
	release := allocplan.ReleasePlanV1{
		ID:           "release:root",
		Role:         plir.ReleaseUseDrop,
		BindingID:    "binding:root",
		DescriptorID: "descriptor:root",
	}
	releaseFn := &canonicalReleaseFunction{
		name: "dispose",
		bindings: map[string]canonicalReleaseBinding{
			"binding:root": {
				binding:   releasecontract.ReleaseBindingV1{ID: "binding:root"},
				composite: true,
				leaves: []canonicalReleaseLeaf{
					{
						path:         "second",
						descriptorID: "descriptor:leaf",
						local:        2,
						tokenLocal:   7,
						guards: []canonicalReleaseLeafGuard{{
							stateLocal: 6,
							bitIndex:   1,
						}},
					},
					{
						path:         "first",
						descriptorID: "descriptor:leaf",
						local:        0,
						tokenLocal:   5,
						guards: []canonicalReleaseLeafGuard{{
							stateLocal: 6,
							bitIndex:   0,
						}},
					},
				},
			},
		},
		cleanupBySource: map[string][]allocplan.ReleasePlanV1{
			"return": {release},
		},
		expected: map[string]allocplan.ReleasePlanV1{release.ID: release},
	}
	l := &lowerer{
		canonicalRelease: releaseFn,
		localSlots:       8,
		budgetFailLabel:  -1,
		privacyFailLabel: -1,
	}
	if err := l.emitCanonicalReleaseCleanup("return", frontend.Position{}); err != nil {
		t.Fatalf("emitCanonicalReleaseCleanup: %v", err)
	}
	dropLocals := []int{}
	tokenLocals := []int{}
	for index, instr := range l.instrs {
		if instr.Kind != ir.IRDropOwned {
			continue
		}
		if index == 0 || l.instrs[index-1].Kind != ir.IRLoadLocal {
			t.Fatalf("drop %d lacks exact leaf load: %#v", index, l.instrs)
		}
		dropLocals = append(dropLocals, l.instrs[index-1].Local)
		tokenLocals = append(tokenLocals, instr.OwnerTokenLocal)
		if index+1 >= len(l.instrs) ||
			l.instrs[index+1].Kind != ir.IRReleaseAllocation ||
			l.instrs[index+1].OwnerTokenLocal != instr.OwnerTokenLocal {
			t.Fatalf("drop %d lacks exact release pair: %#v", index, l.instrs)
		}
	}
	if !reflect.DeepEqual(dropLocals, []int{2, 0}) ||
		!reflect.DeepEqual(tokenLocals, []int{7, 5}) {
		t.Fatalf("leaf expansion locals=%v tokens=%v", dropLocals, tokenLocals)
	}
	valid := ir.IRFunc{
		Name:       "dispose",
		LocalSlots: 8,
		Instrs:     l.instrs,
	}
	if err := releaseFn.validateIR(valid); err != nil {
		t.Fatalf("validate composite cleanup IR: %v", err)
	}
	tampered := valid
	tampered.Instrs = append([]ir.IRInstr(nil), valid.Instrs...)
	for index := range tampered.Instrs {
		if tampered.Instrs[index].Kind == ir.IRDropOwned {
			tampered.Instrs[index].ReleaseLeafDescriptor = "descriptor:forged"
			break
		}
	}
	if err := releaseFn.validateIR(tampered); err == nil ||
		!strings.Contains(err.Error(), "composite leaf mismatch") {
		t.Fatalf("tampered composite leaf validation error = %v", err)
	}
}

func TestCompositeConsumeUsesTheExactRuntimeArmLeafV1(t *testing.T) {
	bindingID := "binding:root"
	rootDescriptor := "descriptor:root"
	leafDescriptor := "descriptor:leaf"
	leafPath := "not_sent.0"
	binding := canonicalReleaseBinding{
		binding: releasecontract.ReleaseBindingV1{
			ID: bindingID, ValueID: "local:r", DescriptorID: rootDescriptor,
			Tokens: []releasecontract.ReleaseTokenBindingV1{
				{LeafPath: "indeterminate.0", TokenValueID: "token:other"},
				{LeafPath: leafPath, TokenValueID: "token:selected"},
			},
		},
		localName: "r",
		composite: true,
		leaves: []canonicalReleaseLeaf{
			{path: "indeterminate.0", descriptorID: leafDescriptor, tokenLocal: 6},
			{path: leafPath, descriptorID: leafDescriptor, tokenLocal: 7},
		},
	}
	proof := "release_leaf@op1@" + leafPath
	if got, ok := canonicalCompositeConsumeLeafV1(
		plir.Operation{Kind: plir.OpCall, Inputs: []string{proof}},
		binding,
		map[string]string{proof: "r"},
		map[string]string{proof: leafPath},
	); !ok || got != leafPath {
		t.Fatalf("composite consume leaf = %q, %v", got, ok)
	}

	release := allocplan.ReleasePlanV1{
		ID:               "release:consume",
		ActionID:         "op1",
		ActionSource:     "source",
		Role:             plir.ReleaseUseConsume,
		BindingID:        bindingID,
		DescriptorID:     rootDescriptor,
		DescriptorAction: releasecontract.ReleaseActionV1{Kind: releasecontract.ReleaseActionChildren},
	}
	ref := releasePlanIRRef(release)
	releaseFn := &canonicalReleaseFunction{
		name:              "consume_arm",
		bindings:          map[string]canonicalReleaseBinding{bindingID: binding},
		expected:          map[string]allocplan.ReleasePlanV1{release.ID: release},
		consumeLeafByPlan: map[string]string{release.ID: leafPath},
	}
	valid := ir.IRFunc{Name: "consume_arm", Instrs: []ir.IRInstr{{
		Kind:                   ir.IRCall,
		ReleaseConsumePlan:     ref,
		ConsumeOwnerTokenLocal: 7,
		HasConsumeOwnerToken:   true,
		ReleaseLeafPath:        leafPath,
		ReleaseLeafDescriptor:  leafDescriptor,
	}}}
	if err := releaseFn.validateIR(valid); err != nil {
		t.Fatalf("validate exact composite consume: %v", err)
	}
	for _, test := range []struct {
		name   string
		mutate func(*ir.IRInstr)
	}{
		{"path", func(instr *ir.IRInstr) { instr.ReleaseLeafPath = "indeterminate.0" }},
		{"descriptor", func(instr *ir.IRInstr) {
			instr.ReleaseLeafDescriptor = "descriptor:forged"
		}},
		{"token", func(instr *ir.IRInstr) { instr.ConsumeOwnerTokenLocal = 6 }},
	} {
		t.Run(test.name, func(t *testing.T) {
			tampered := valid
			tampered.Instrs = append([]ir.IRInstr(nil), valid.Instrs...)
			test.mutate(&tampered.Instrs[0])
			if err := releaseFn.validateIR(tampered); err == nil ||
				!strings.Contains(err.Error(), "call consume token mismatch") {
				t.Fatalf("tampered composite consume error = %v", err)
			}
		})
	}
}

func TestResolveCanonicalStructReleaseLeavesUsesDropOrderAndOffsets(t *testing.T) {
	result := pairReleaseDescriptors(t)
	binding := pairReleaseBinding(result.Root.DescriptorID)
	descriptors := map[string]releasecontract.ReleaseDescriptorV1{}
	for _, descriptor := range result.Pool.Descriptors {
		descriptors[descriptor.ID] = descriptor
	}
	leaves, err := resolveCanonicalStructReleaseLeaves(
		binding,
		20,
		pairReleaseTypes(),
		descriptors,
		map[string]int{"token.first": 30, "token.second": 31},
		map[string]int{"drop-state:param:0:0": 32},
	)
	if err != nil {
		t.Fatalf("resolveCanonicalStructReleaseLeaves: %v", err)
	}
	if len(leaves) != 2 {
		t.Fatalf("release leaves = %#v", leaves)
	}
	if leaves[0].path != "second" || leaves[0].local != 22 ||
		leaves[0].tokenLocal != 31 || len(leaves[0].guards) != 1 ||
		leaves[0].guards[0].stateLocal != 32 ||
		leaves[0].guards[0].bitIndex != 1 {
		t.Fatalf("second release leaf = %#v", leaves[0])
	}
	if leaves[1].path != "first" || leaves[1].local != 20 ||
		leaves[1].tokenLocal != 30 || len(leaves[1].guards) != 1 ||
		leaves[1].guards[0].stateLocal != 32 ||
		leaves[1].guards[0].bitIndex != 0 {
		t.Fatalf("first release leaf = %#v", leaves[1])
	}
}

func TestResolveCanonicalStructReleaseLeavesRejectsMissingAuthority(t *testing.T) {
	result := pairReleaseDescriptors(t)
	descriptors := map[string]releasecontract.ReleaseDescriptorV1{}
	for _, descriptor := range result.Pool.Descriptors {
		descriptors[descriptor.ID] = descriptor
	}
	_, err := resolveCanonicalStructReleaseLeaves(
		pairReleaseBinding(result.Root.DescriptorID),
		20,
		pairReleaseTypes(),
		descriptors,
		map[string]int{"token.first": 30},
		map[string]int{"drop-state:param:0:0": 32},
	)
	if err == nil || !strings.Contains(err.Error(), "token.second") {
		t.Fatalf("missing leaf authority error = %v", err)
	}
}

func TestResolveCanonicalStructReleaseLeavesKeepsGuardScope(t *testing.T) {
	result := pairReleaseDescriptors(t)
	descriptors := map[string]releasecontract.ReleaseDescriptorV1{}
	root := releasecontract.ReleaseDescriptorV1{}
	for _, descriptor := range result.Pool.Descriptors {
		if descriptor.ID == result.Root.DescriptorID {
			root = descriptor
			continue
		}
		descriptors[descriptor.ID] = descriptor
	}
	root.Guards = []releasecontract.ReleaseGuardV1{{
		ID:        "root.initialized",
		Kind:      releasecontract.ReleaseGuardDropFlagSet,
		ValuePath: "",
		FlagID:    "root.flag",
	}}
	for index := range root.Children {
		root.Children[index].Guards = nil
	}
	var err error
	root, err = releasecontract.FinalizeReleaseDescriptorV1(root)
	if err != nil {
		t.Fatalf("finalize root-scoped descriptor: %v", err)
	}
	descriptors[root.ID] = root
	binding := pairReleaseBinding(root.ID)
	binding.DropFlags = []releasecontract.ReleaseDropFlagBindingV1{{
		ValuePath:    "",
		FlagID:       "root.flag",
		Mode:         releasecontract.ReleaseDropFlagBitset,
		StateValueID: "drop-state:param:0:0",
	}}
	leaves, err := resolveCanonicalStructReleaseLeaves(
		binding,
		20,
		pairReleaseTypes(),
		descriptors,
		map[string]int{"token.first": 30, "token.second": 31},
		map[string]int{"drop-state:param:0:0": 32},
	)
	if err != nil {
		t.Fatalf("resolve root-scoped guard: %v", err)
	}
	if len(leaves) != 2 || len(leaves[0].guards) != 1 ||
		len(leaves[1].guards) != 1 ||
		leaves[0].guards[0].stateLocal != 32 ||
		leaves[1].guards[0].stateLocal != 32 {
		t.Fatalf("root-scoped release leaves = %#v", leaves)
	}
}

func pairReleaseDescriptors(t *testing.T) releasederive.ResultV1 {
	t.Helper()
	guard := func(path string) releasecontract.ReleaseGuardV1 {
		return releasecontract.ReleaseGuardV1{
			ID:        path + ".initialized",
			Kind:      releasecontract.ReleaseGuardDropFlagSet,
			ValuePath: path,
			FlagID:    path + ".flag",
		}
	}
	result, err := releasederive.DeriveReleaseDescriptorV1(
		releasederive.OwnershipTree{
			Kind:             releasederive.NodeStruct,
			ShapeKey:         "Pair.v1",
			EarlyReleaseSafe: true,
			Children: []releasederive.OwnershipChild{
				{
					Path: "first",
					Tree: releasederive.OwnershipTree{
						Kind:             releasederive.NodeOwnedAllocation,
						ShapeKey:         "[]u8.v1",
						EarlyReleaseSafe: true,
					},
					Guards: []releasecontract.ReleaseGuardV1{guard("first")},
				},
				{
					Path: "second",
					Tree: releasederive.OwnershipTree{
						Kind:             releasederive.NodeOwnedAllocation,
						ShapeKey:         "[]u8.v1",
						EarlyReleaseSafe: true,
					},
					Guards: []releasecontract.ReleaseGuardV1{guard("second")},
				},
			},
		},
	)
	if err != nil {
		t.Fatalf("derive Pair release descriptor: %v", err)
	}
	return result
}

func pairReleaseBinding(descriptorID string) releasecontract.ReleaseBindingV1 {
	return releasecontract.ReleaseBindingV1{
		ID:           "binding:dispose:param:0",
		TypeName:     "Pair",
		DescriptorID: descriptorID,
		Tokens: []releasecontract.ReleaseTokenBindingV1{
			{LeafPath: "second", TokenValueID: "token.second"},
			{LeafPath: "first", TokenValueID: "token.first"},
		},
		DropFlags: []releasecontract.ReleaseDropFlagBindingV1{
			{
				ValuePath:    "first",
				FlagID:       "first.flag",
				Mode:         releasecontract.ReleaseDropFlagBitset,
				StateValueID: "drop-state:param:0:0",
			},
			{
				ValuePath:    "second",
				FlagID:       "second.flag",
				Mode:         releasecontract.ReleaseDropFlagBitset,
				StateValueID: "drop-state:param:0:0",
				BitIndex:     1,
			},
		},
	}
}

func pairReleaseTypes() map[string]*semantics.TypeInfo {
	return map[string]*semantics.TypeInfo{
		"Pair": {
			Name:      "Pair",
			Kind:      semantics.TypeStruct,
			SlotCount: 4,
			Fields: []semantics.FieldInfo{
				{Name: "first", TypeName: "[]u8", Offset: 0, SlotCount: 2},
				{Name: "second", TypeName: "[]u8", Offset: 2, SlotCount: 2},
			},
		},
	}
}
