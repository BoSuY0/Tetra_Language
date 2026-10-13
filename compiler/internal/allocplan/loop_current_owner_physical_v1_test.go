package allocplan

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/releasecontract"
)

func loopCurrentOwnerUntrustedPhysicalRowForTestV1(t *testing.T) (*Plan, ir.IRFunc) {
	t.Helper()
	source := loopCurrentOwnerPlanRowForTestV1(t)
	fn := ir.IRFunc{Name: source.Source.FunctionID}
	wire, err := json.Marshal(fn)
	if err != nil {
		t.Fatal(err)
	}
	digest, err := LoopCurrentOwnerIRFuncDigestV1(fn)
	if err != nil {
		t.Fatal(err)
	}
	physical, err := FinalizeLoopCurrentOwnerPhysicalV1(LoopCurrentOwnerPhysicalV1{
		Schema:           LoopCurrentOwnerPhysicalSchemaV1,
		SourcePlanDigest: source.Digest, ReleaseABI: "test-only-release-abi",
		Module: source.Source.Module, Function: source.Source.FunctionID,
		WhileSource:        source.Source.WhileSource,
		PreOptIRFuncDigest: digest, PreOptIRFuncWire: wire,
		Root:    LoopCurrentOwnerSlotTripleV1{Present: 1, Capability: 2, Tag: 3},
		Scratch: LoopCurrentOwnerSlotTripleV1{Present: 4, Capability: 5, Tag: 6},
	})
	if err != nil {
		t.Fatal(err)
	}
	return &Plan{
		ReleaseABI:                 "test-only-release-abi",
		LoopCurrentOwnerPhisV1:     []LoopCurrentOwnerPhiPlanV1{source},
		LoopCurrentOwnerPhysicalV1: []LoopCurrentOwnerPhysicalV1{physical},
	}, fn
}

func TestLoopCurrentOwnerPhysicalV1DescriptiveRowCannotAdmitIR(t *testing.T) {
	plan, fn := loopCurrentOwnerUntrustedPhysicalRowForTestV1(t)
	if err := VerifyLoopCurrentOwnerPhysicalRowsV1(plan); err != nil {
		t.Fatalf("well-formed descriptive row: %v", err)
	}
	if err := VerifyLoopCurrentOwnerPhysicalIRV1(plan,
		&ir.IRProgram{Funcs: []ir.IRFunc{fn}}); err == nil ||
		!strings.Contains(err.Error(), "unsupported function ABI") {
		t.Fatalf("matching row and full wire admitted unproved IR: %v", err)
	}
	clone := ClonePlan(plan)
	clone.LoopCurrentOwnerPhysicalV1[0].PreOptIRFuncWire[0] ^= 1
	if plan.LoopCurrentOwnerPhysicalV1[0].PreOptIRFuncWire[0] ==
		clone.LoopCurrentOwnerPhysicalV1[0].PreOptIRFuncWire[0] {
		t.Fatal("Plan clone aliases retained physical function wire")
	}
	if err := VerifyLoopCurrentOwnerPhysicalRowsV1(clone); err == nil {
		t.Fatal("changed physical function wire passed row replay")
	}
}

func TestLoopCurrentOwnerPhysicalV1NoRowWireAndVerifier(t *testing.T) {
	plan := &Plan{}
	wire, err := json.Marshal(plan)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(wire), "loop_current_owner_physical_v1") {
		t.Fatalf("no-row Plan added physical field: %s", wire)
	}
	if ClonePlan(plan).LoopCurrentOwnerPhysicalV1 != nil {
		t.Fatal("nil no-row Plan became non-nil")
	}
	if err := VerifyLoopCurrentOwnerPhysicalIRV1(plan, &ir.IRProgram{}); err != nil {
		t.Fatalf("no-row physical verifier changed ordinary behavior: %v", err)
	}
}

func TestLiteralIslandLoopPhysicalRowV2(t *testing.T) {
	for _, bare := range []bool{false, true} {
		for _, count := range []int{1, 2} {
			t.Run(fmt.Sprintf("bare_%t/sites_%d", bare, count), func(t *testing.T) {
				plan, _ := literalIslandLoopPlanFixtureV2(t, bare, count)
				source := plan.LoopCurrentOwnerPhisV1[0]
				fn := ir.IRFunc{Name: source.Source.FunctionID, ExplicitMemoryRuntimeV2: true}
				wire, err := json.Marshal(fn)
				if err != nil {
					t.Fatal(err)
				}
				digest, err := LoopCurrentOwnerIRFuncDigestV1(fn)
				if err != nil {
					t.Fatal(err)
				}
				extension := &LiteralIslandLoopPhysicalV2{RootBase: 2, InitialSize: 4,
					ScratchBases: make([]int, count), SizeLocals: make([]int, count),
					DropLabels: make([]int, count), Sites: make([]LiteralIslandLoopReleaseSiteV2, count)}
				row, err := FinalizeLoopCurrentOwnerPhysicalV1(LoopCurrentOwnerPhysicalV1{
					LiteralV2: extension, Schema: LoopCurrentOwnerPhysicalSchemaV1,
					SourcePlanDigest: source.Digest, ReleaseABI: releasecontract.ReleaseABIV1,
					Module: source.Source.Module, Function: fn.Name, WhileSource: source.Source.WhileSource,
					PreOptIRFuncDigest: digest, PreOptIRFuncWire: wire, IndexLocal: 3, LimitLocal: -1,
				})
				if err != nil {
					t.Fatal(err)
				}
				plan.ReleaseABI = releasecontract.ReleaseABIV1
				duplicate := append([]byte(nil), wire[:len(wire)-1]...)
				duplicate = append(duplicate, ',')
				duplicate = append(duplicate, wire[1:]...)
				for _, test := range []struct {
					name string
					wire []byte
				}{
					{"unknown-field", []byte(`{"unexpected":true,` + string(wire[1:]))},
					{"duplicate-fields", duplicate},
					{"trailing-document", append(append([]byte(nil), wire...), '{', '}')},
				} {
					t.Run("strict-wire/"+test.name, func(t *testing.T) {
						copy := CloneLoopCurrentOwnerPhysicalV1(row)
						copy.PreOptIRFuncWire = test.wire
						_, err := FinalizeLoopCurrentOwnerPhysicalV1(copy)
						if err == nil || !strings.Contains(err.Error(), "invalid function wire") {
							t.Fatalf("strict function ingress accepted bad wire: %v", err)
						}
					})
				}
				plan.LoopCurrentOwnerPhysicalV1 = []LoopCurrentOwnerPhysicalV1{row}
				if err := VerifyLoopCurrentOwnerPhysicalRowsV1(plan); err != nil {
					t.Fatal(err)
				}
				if err :=
					VerifyLoopCurrentOwnerPhysicalIRV1(plan, &ir.IRProgram{Funcs: []ir.IRFunc{fn}}); err == nil {
					t.Fatal("descriptive literal row admitted unproved IR")
				}
				for _, test := range []struct {
					name   string
					change func(*LoopCurrentOwnerPhysicalV1)
				}{
					{"mixed-legacy-root", func(r *LoopCurrentOwnerPhysicalV1) { r.Root.Capability = 2 }},
					{"parameter-limit", func(r *LoopCurrentOwnerPhysicalV1) { r.LimitLocal = 2 }},
					{"missing-site", func(r *LoopCurrentOwnerPhysicalV1) { r.LiteralV2.Sites = nil }},
					{"missing-size-local", func(r *LoopCurrentOwnerPhysicalV1) { r.LiteralV2.SizeLocals = nil }},
					{"changed-wire", func(r *LoopCurrentOwnerPhysicalV1) { r.PreOptIRFuncWire[0] ^= 1 }},
				} {
					t.Run(test.name, func(t *testing.T) {
						copy := CloneLoopCurrentOwnerPhysicalV1(row)
						test.change(&copy)
						if _, err := FinalizeLoopCurrentOwnerPhysicalV1(copy); err == nil {
							t.Fatal("physical row mutation admitted")
						}
					})
				}
				copy := CloneLoopCurrentOwnerPhysicalV1(row)
				copy.LiteralV2.ScratchBases[0]++
				copy.LiteralV2.SizeLocals[0]++
				copy.LiteralV2.DropLabels[0]++
				copy.LiteralV2.Sites[0].Old.BindingID = "foreign"
				if row.LiteralV2.ScratchBases[0] == copy.LiteralV2.ScratchBases[0] ||
					row.LiteralV2.SizeLocals[0] == copy.LiteralV2.SizeLocals[0] ||
					row.LiteralV2.DropLabels[0] == copy.LiteralV2.DropLabels[0] ||
					row.LiteralV2.Sites[0].Old.BindingID == copy.LiteralV2.Sites[0].Old.BindingID {
					t.Fatal("literal physical clone aliases its source")
				}
			})
		}
	}
}
