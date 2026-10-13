package ir

import "testing"

func TestGuardedConsumePhysicalTransportV2(t *testing.T) {
	fn := IRFunc{Name: "caller", LocalSlots: 50}
	for local := 10; local < 15; local++ {
		fn.Instrs = append(fn.Instrs, IRInstr{Kind: IRConstI32, Imm: 0})
	}
	for local := 14; local >= 10; local-- {
		fn.Instrs = append(fn.Instrs, IRInstr{Kind: IRStoreLocal, Local: local})
	}
	for local := 10; local < 15; local++ {
		fn.Instrs = append(fn.Instrs, IRInstr{Kind: IRLoadLocal, Local: local})
	}
	for local := 34; local >= 30; local-- {
		fn.Instrs = append(fn.Instrs, IRInstr{Kind: IRStoreLocal, Local: local})
	}
	for local := 30; local < 35; local++ {
		fn.Instrs = append(fn.Instrs, IRInstr{Kind: IRLoadLocal, Local: local})
	}
	for local := 44; local >= 40; local-- {
		fn.Instrs = append(fn.Instrs, IRInstr{Kind: IRStoreLocal, Local: local})
	}
	fn.Instrs = append(fn.Instrs,
		IRInstr{Kind: IRLoadLocal, Local: 0},
		IRInstr{Kind: IRLoadLocal, Local: 1},
	)
	for local := 40; local < 45; local++ {
		fn.Instrs = append(fn.Instrs, IRInstr{Kind: IRLoadLocal, Local: local})
	}
	fn.Instrs = append(fn.Instrs, IRInstr{Kind: IRLoadLocal, Local: 20})
	witness := IRGuardedConsumeTransportV2{
		CallIndex: len(fn.Instrs), ParamIndex: 0,
		SourceRootName: "value", SourceRootType: "Inner?",
		SourceRootLocal: 10, SourceLoadIndex: 10,
		RootSlots: 5, ArgRootSlot: 2, RootDescriptor: "checked-root",
		Tokens: []IRGuardedConsumeTokenV2{{
			Slot: 7, SourceLocal: 20, BindingID: "checked-heap",
		}},
	}
	fn.Instrs = append(fn.Instrs, IRInstr{
		Kind: IRCall, ArgSlots: 8, RequiresMemDomain: true,
		MemoryDomainLocal: 0, AllocatorAuthorityLocal: 1,
		HasGuardedConsumeTransportV2: true,
		GuardedConsumeTransportV2:    witness,
	})
	if !VerifyGuardedConsumeTransportV2(fn, witness.CallIndex, witness) {
		t.Fatal("one root through two spills, hidden pair and heap token was refused")
	}
	for _, mutation := range []struct {
		name   string
		change func(*IRFunc)
	}{
		{"missing-root-initialization", func(fn *IRFunc) { fn.Instrs[5].Local = 15 }},
		{"wrong-root-load", func(fn *IRFunc) { fn.Instrs[10].Local = 11 }},
		{"wrong-discriminator-reload", func(fn *IRFunc) { fn.Instrs[32].Local = 45 }},
		{"wrong-payload-reload", func(fn *IRFunc) { fn.Instrs[33].Local = 45 }},
		{"hidden-domain-swap", func(fn *IRFunc) { fn.Instrs[30].Local = 2 }},
		{"wrong-token", func(fn *IRFunc) { fn.Instrs[37].Local = 21 }},
		{"root-clobber", func(fn *IRFunc) { fn.Instrs[16].Local = 10 }},
		{"spill-substitution", func(fn *IRFunc) { fn.Instrs[21].Local = 35 }},
	} {
		t.Run(mutation.name, func(t *testing.T) {
			bad := fn
			bad.Instrs = append([]IRInstr(nil), fn.Instrs...)
			mutation.change(&bad)
			if VerifyGuardedConsumeTransportV2(bad, witness.CallIndex, witness) {
				t.Fatal("changed physical transport retained root authority")
			}
		})
	}
}
