package validation

import (
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/plir"
)

// ValidateBoundsForBuild checks the same proofs as the report path without
// retaining report rows. If bind is set, it records the validated IDs and
// authorizes exact store sites. A failed check leaves the program unchanged.
func ValidateBoundsForBuild(
	program *ir.IRProgram, proofs *plir.Program, bind bool, protected map[string]bool,
) error {
	var wanted map[string]bool
	want := func(name string) {
		if wanted == nil {
			wanted = make(map[string]bool)
		}
		wanted[name] = true
	}
	if err := walkBoundsChecks(program, func(name string, _ int, _ *ir.IRInstr) error {
		want(name)
		return nil
	}, nil); err != nil {
		return err
	}
	if err := verifyPLIRBounds(proofs, len(wanted) != 0); err != nil {
		return err
	}
	if proofs == nil {
		return nil
	}
	type candidate struct {
		name string
		site int
		in   *ir.IRInstr
	}
	var candidates []candidate
	if bind {
		for _, fn := range program.Funcs {
			if protected[fn.Name] {
				continue
			}
			for site := range fn.Instrs {
				in := &fn.Instrs[site]
				if !in.BoundsProven && in.ProofID != "" && isIndexStore(in.Kind) {
					want(fn.Name)
					candidates = append(candidates, candidate{fn.Name, site, in})
				}
			}
		}
	}
	if len(wanted) == 0 {
		return nil
	}
	guards, terms, uses := collectPLIRProofEvidence(proofs, wanted)
	type binding struct {
		in    *ir.IRInstr
		id    string
		store bool
	}
	var binds []binding
	if err := walkBoundsChecks(program, func(name string, site int, in *ir.IRInstr) error {
		check := removedCheckAt(name, site, in)
		if _, err := validateBoundsUse(&check, guards[name], terms[name], uses[name]); err != nil {
			return err
		}
		if bind && !protected[name] && in.ProofID != check.ProofID {
			binds = append(binds, binding{in, check.ProofID, in.BoundsProven})
		}
		return nil
	}, nil); err != nil {
		return err
	}
	for _, c := range candidates {
		check := removedCheckAt(c.name, c.site, c.in)
		if check.Source != "" {
			if _, err := validateBoundsUse(&check, guards[c.name], terms[c.name], uses[c.name]); err == nil {
				binds = append(binds, binding{c.in, check.ProofID, true})
			}
		}
	}
	for _, b := range binds {
		b.in.ProofID, b.in.BoundsProven = b.id, b.store
	}
	return nil
}

func isIndexStore(kind ir.IRInstrKind) bool {
	return kind == ir.IRIndexStoreI32 || kind == ir.IRIndexStoreU8 || kind == ir.IRIndexStoreU16
}
