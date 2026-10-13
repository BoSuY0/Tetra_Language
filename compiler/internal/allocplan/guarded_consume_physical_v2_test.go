package allocplan

import (
	"testing"

	"tetra_language/compiler/internal/ir"
)

func TestGuardedConsumePhysicalV2SourceAndDigestLink(t *testing.T) {
	source, err := finalizeGuardedConsumeSourceV2(GuardedConsumeSourceV2{
		Schema:       GuardedConsumeSourceSchemaV2,
		CallerModule: "main", Caller: "absent", OperationID: "call-one",
		CallSource: "fixture:4:3", CallTarget: "take", ParamIndex: 0,
		SourceRootName: "value", SourceRootType: "Inner?",
		SourceValueID: "local:value", RootDescriptor: "root-descriptor",
		CalleeContractDigest: "callee-digest",
	})
	if err != nil {
		t.Fatal(err)
	}
	row, err := FinalizeGuardedConsumePhysicalV2(GuardedConsumePhysicalV2{
		Schema:       GuardedConsumePhysicalSchemaV2,
		SourceDigest: source.Digest,
		CallerModule: source.CallerModule, Caller: source.Caller,
		CallSource: source.CallSource, CallTarget: source.CallTarget,
		ParamIndex: source.ParamIndex,
		Transport: ir.IRGuardedConsumeTransportV2{
			CallIndex: 4, ParamIndex: 0,
			SourceRootName: "value", SourceRootType: "Inner?",
			SourceRootLocal: 3, SourceLoadIndex: 2,
			RootSlots: 2, ArgRootSlot: 1, RootDescriptor: "root-descriptor",
			Tokens: []ir.IRGuardedConsumeTokenV2{{Slot: 4, SourceLocal: 9,
				BindingID: "heap-binding"}},
		},
		RootScalarKinds:        []ir.IRScalarKindV1{ir.IRScalarI64V1, ir.IRScalarI32V1},
		TokenSourceScalarKinds: []ir.IRScalarKindV1{ir.IRScalarI64V1},
		SourceValueBaseLocal:   1,
	})
	if err != nil {
		t.Fatal(err)
	}
	plan := &Plan{GuardedConsumeSourcesV2: []GuardedConsumeSourceV2{source},
		GuardedConsumePhysicalV2: []GuardedConsumePhysicalV2{row}}
	if err := VerifyGuardedConsumePhysicalRowsV2(plan); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name   string
		change func(*Plan)
	}{
		{"missing", func(p *Plan) { p.GuardedConsumePhysicalV2 = nil }},
		{"extra", func(p *Plan) {
			p.GuardedConsumePhysicalV2 = append(p.GuardedConsumePhysicalV2,
				CloneGuardedConsumePhysicalV2(p.GuardedConsumePhysicalV2[0]))
		}},
		{"wrong-source", func(p *Plan) { p.GuardedConsumePhysicalV2[0].SourceDigest = "other" }},
		{"changed-base", func(p *Plan) { p.GuardedConsumePhysicalV2[0].Transport.SourceRootLocal++ }},
		{
			"changed-token",
			func(p *Plan) { p.GuardedConsumePhysicalV2[0].Transport.Tokens[0].SourceLocal++ },
		},
		{
			"changed-layout",
			func(p *Plan) { p.GuardedConsumePhysicalV2[0].RootScalarKinds[0] = ir.IRScalarU32V1 },
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			bad := ClonePlan(plan)
			tc.change(bad)
			if err := VerifyGuardedConsumePhysicalRowsV2(bad); err == nil {
				t.Fatal("altered physical row retained checked source authority")
			}
		})
	}
	copyPlan := ClonePlan(plan)
	copyPlan.GuardedConsumePhysicalV2[0].Transport.Tokens[0].SourceLocal++
	if plan.GuardedConsumePhysicalV2[0].Transport.Tokens[0].SourceLocal ==
		copyPlan.GuardedConsumePhysicalV2[0].Transport.Tokens[0].SourceLocal {
		t.Fatal("Plan clone aliases retained owner-token lane")
	}
}
