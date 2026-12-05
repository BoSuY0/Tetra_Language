package validation

import (
	"fmt"
	"reflect"
	"testing"

	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/plir"
)

// collectPLIRProofEvidenceReference is the gathering CheckBoundsProofsWithPLIR
// did before it read only the functions a removed check names: every function
// of the program contributes and whole operations are kept by ID.
func collectPLIRProofEvidenceReference(proofProg *plir.Program) (
	map[string]map[string]bool,
	map[string]map[string]plir.ProofTerm,
	map[string]map[string][]plirProofUseEvidence,
) {
	guards := map[string]map[string]bool{}
	terms := map[string]map[string]plir.ProofTerm{}
	ops := map[string]map[string]plir.Operation{}
	uses := map[string]map[string][]plirProofUseEvidence{}
	for _, fn := range proofProg.Funcs {
		if guards[fn.Name] == nil {
			guards[fn.Name] = map[string]bool{}
		}
		if terms[fn.Name] == nil {
			terms[fn.Name] = map[string]plir.ProofTerm{}
		}
		if ops[fn.Name] == nil {
			ops[fn.Name] = map[string]plir.Operation{}
		}
		if uses[fn.Name] == nil {
			uses[fn.Name] = map[string][]plirProofUseEvidence{}
		}
		for _, guard := range fn.ProofGuards {
			guards[fn.Name][guard.ID] = true
		}
		for _, op := range fn.Ops {
			ops[fn.Name][op.ID] = op
		}
		for _, term := range fn.ProofTerms {
			terms[fn.Name][term.ID] = term
		}
		for _, use := range fn.ProofUses {
			if use.UseKind == "bounds_check" {
				evidence := plirProofUseEvidence{ProofID: use.ProofID, OpID: use.OpID}
				if use.OpID != "" {
					op := ops[fn.Name][use.OpID]
					evidence.OpKind = op.Kind
					evidence.OpNote = op.Note
					evidence.Source = proofUseSite(use.Source, op.Source)
				}
				uses[fn.Name][use.ProofID] = append(
					uses[fn.Name][use.ProofID],
					evidence,
				)
			}
		}
	}
	return guards, terms, uses
}

// plirProofEvidenceProgramForTest holds what makes the gathering order
// matter: two functions of one name with a repeated operation ID, a repeated
// term ID and a repeated guard ID, and a guard and a term that only the
// earlier one holds; a proof use that names an operation of the
// earlier function of its name, one that names a later operation of its own
// function, one that names no operation and one that names an operation that
// does not exist; uses that are not bounds checks; and functions with nothing
// in them.
func plirProofEvidenceProgramForTest() *plir.Program {
	return &plir.Program{Funcs: []plir.Function{
		{
			Name:        "first",
			ProofGuards: []plir.ProofGuard{{ID: "g1"}, {ID: "g2"}},
			Ops: []plir.Operation{
				{ID: "op1", Kind: plir.OpAssign, Note: "first op1"},
				{ID: "op2", Kind: plir.OpRelease, Note: "first op2"},
			},
			ProofTerms: []plir.ProofTerm{
				{ID: "g1", Operation: "load_i32"},
				{ID: "g2", Operation: "store_i32"},
			},
			ProofUses: []plir.ProofUse{
				{ProofID: "g1", OpID: "op1", UseKind: "bounds_check"},
				{ProofID: "g1", OpID: "op2", UseKind: "bounds_check"},
				{ProofID: "g2", UseKind: "bounds_check"},
				{ProofID: "g2", OpID: "op1", UseKind: "other"},
				{ProofID: "g1", OpID: "missing", UseKind: "bounds_check"},
			},
		},
		{Name: "bare"},
		{
			Name:        "twice",
			ProofGuards: []plir.ProofGuard{{ID: "g1"}, {ID: "g0"}},
			Ops: []plir.Operation{
				{ID: "op1", Kind: plir.OpAssign, Note: "twice early op1"},
				{ID: "early", Kind: plir.OpRelease, Note: "twice early only"},
			},
			ProofTerms: []plir.ProofTerm{
				{ID: "g1", Operation: "load_i32", Range: "early"},
				{ID: "g0", Operation: "load_u8", Range: "early only"},
			},
			ProofUses: []plir.ProofUse{
				{ProofID: "g1", OpID: "op1", UseKind: "bounds_check"},
				{ProofID: "g1", OpID: "late", UseKind: "bounds_check"},
			},
		},
		{
			Name:        "middle",
			ProofGuards: []plir.ProofGuard{{ID: "m1"}},
			Ops: []plir.Operation{
				{ID: "op1", Kind: plir.OpAssign, Note: "middle op1"},
				{ID: "op1", Kind: plir.OpRelease, Note: "middle op1 again"},
				{ID: "", Kind: plir.OpAssign, Note: "middle unnamed"},
			},
			ProofTerms: []plir.ProofTerm{{ID: "m1"}, {ID: "m1", Operation: "load_u8"}},
			ProofUses: []plir.ProofUse{
				{ProofID: "m1", OpID: "op1", UseKind: "bounds_check"},
				{ProofID: "", OpID: "", UseKind: "bounds_check"},
				{ProofID: "m1", OpID: "op1", UseKind: ""},
			},
		},
		{
			Name:        "twice",
			ProofGuards: []plir.ProofGuard{{ID: "g1"}, {ID: "g9"}},
			Ops: []plir.Operation{
				{ID: "op1", Kind: plir.OpRelease, Note: "twice late op1"},
				{ID: "late", Kind: plir.OpAssign, Note: "twice late only"},
			},
			ProofTerms: []plir.ProofTerm{{ID: "g1", Operation: "store_i32", Range: "late"}},
			ProofUses: []plir.ProofUse{
				{ProofID: "g1", OpID: "op1", UseKind: "bounds_check"},
				{ProofID: "g9", OpID: "early", UseKind: "bounds_check"},
				{ProofID: "g9", OpID: "late", UseKind: "bounds_check"},
			},
		},
		{
			Name:        "",
			ProofGuards: []plir.ProofGuard{{ID: "unnamed"}},
			Ops:         []plir.Operation{{ID: "op1", Kind: plir.OpAssign, Note: "unnamed op1"}},
			ProofUses: []plir.ProofUse{
				{ProofID: "unnamed", OpID: "op1", UseKind: "bounds_check"},
			},
		},
		{
			Name:        "last",
			ProofGuards: []plir.ProofGuard{{ID: "z"}},
			Ops:         []plir.Operation{{ID: "op1", Kind: plir.OpRelease, Note: "last op1"}},
			ProofTerms:  []plir.ProofTerm{{ID: "z", Operation: "load_i32"}},
			ProofUses:   []plir.ProofUse{{ProofID: "z", OpID: "op1", UseKind: "bounds_check"}},
		},
	}}
}

// Gathering only the wanted functions gives, for each wanted name, the maps
// the whole-program gathering gave, and nothing for the other names.
func TestCollectPLIRProofEvidenceMatchesTheWholeProgramGathering(t *testing.T) {
	program := plirProofEvidenceProgramForTest()
	wantGuards, wantTerms, wantUses := collectPLIRProofEvidenceReference(program)
	names := []string{"first", "bare", "twice", "middle", "", "last", "absent"}

	// What the program was built to show, read from the reference.
	if got := wantUses["twice"]["g9"]; len(got) != 2 ||
		got[0].OpNote != "twice early only" || got[1].OpNote != "twice late only" {
		t.Fatalf("reference uses of twice/g9 = %+v", got)
	}
	if got := wantUses["twice"]["g1"]; len(got) != 3 || got[0].OpNote != "twice early op1" ||
		got[1].OpNote != "" || got[1].OpKind != "" || got[2].OpNote != "twice late op1" {
		t.Fatalf("reference uses of twice/g1 = %+v", got)
	}
	if got := wantUses["middle"]["m1"]; len(got) != 1 || got[0].OpNote != "middle op1 again" ||
		got[0].OpKind != plir.OpRelease {
		t.Fatalf("reference uses of middle/m1 = %+v", got)
	}
	if got := wantUses["middle"][""]; len(got) != 1 || got[0].OpNote != "" {
		t.Fatalf("reference uses of middle with no proof ID = %+v", got)
	}
	if got := wantUses["first"]["g1"]; len(got) != 3 || got[2].OpID != "missing" ||
		got[2].OpNote != "" || got[2].OpKind != "" {
		t.Fatalf("reference uses of first/g1 = %+v", got)
	}
	if wantTerms["twice"]["g1"].Range != "late" ||
		wantTerms["middle"]["m1"].Operation != "load_u8" {
		t.Fatalf("reference terms = %+v", wantTerms)
	}
	if !wantGuards["twice"]["g0"] || !wantGuards["twice"]["g9"] ||
		wantTerms["twice"]["g0"].Range != "early only" {
		t.Fatalf("reference guards and terms of twice = %+v, %+v",
			wantGuards["twice"], wantTerms["twice"])
	}

	for mask := 0; mask < 1<<len(names); mask++ {
		wanted := map[string]bool{}
		for bit, name := range names {
			if mask&(1<<bit) != 0 {
				wanted[name] = true
			}
		}
		guards, terms, uses := collectPLIRProofEvidence(program, wanted)
		entries := 0
		for _, name := range names {
			label := fmt.Sprintf("wanted %v, function %q", wanted, name)
			if !wanted[name] || name == "absent" {
				_, hasGuards := guards[name]
				_, hasTerms := terms[name]
				_, hasUses := uses[name]
				if hasGuards || hasTerms || hasUses {
					t.Fatalf("%s: an entry exists for a name that is not gathered", label)
				}
				continue
			}
			entries++
			if guards[name] == nil || terms[name] == nil || uses[name] == nil {
				t.Fatalf("%s: a map is missing", label)
			}
			if !reflect.DeepEqual(guards[name], wantGuards[name]) {
				t.Fatalf("%s: guards = %v, the whole-program gathering gives %v",
					label, guards[name], wantGuards[name])
			}
			if !reflect.DeepEqual(terms[name], wantTerms[name]) {
				t.Fatalf("%s: terms = %v, the whole-program gathering gives %v",
					label, terms[name], wantTerms[name])
			}
			if !reflect.DeepEqual(uses[name], wantUses[name]) {
				t.Fatalf("%s: uses = %+v, the whole-program gathering gives %+v",
					label, uses[name], wantUses[name])
			}
		}
		if len(guards) != entries || len(terms) != entries || len(uses) != entries {
			t.Fatalf("wanted %v: %d, %d and %d entries, want %d each",
				wanted, len(guards), len(terms), len(uses), entries)
		}
	}

	// The gathering reads the program and leaves it as it was.
	if !reflect.DeepEqual(program, plirProofEvidenceProgramForTest()) {
		t.Fatal("the gathering changed the program")
	}

	// A program with no functions has nothing to gather.
	for _, empty := range []*plir.Program{{}, {Funcs: []plir.Function{}}} {
		guards, terms, uses := collectPLIRProofEvidence(empty, map[string]bool{"first": true})
		if guards == nil || terms == nil || uses == nil ||
			len(guards) != 0 || len(terms) != 0 || len(uses) != 0 {
			t.Fatalf("an empty program gathered %v, %v, %v", guards, terms, uses)
		}
	}
}

// With no removed bounds check there is nothing to look up, and the PLIR
// program is still verified first: a program that fails verification is
// refused with the verifier's message.
func TestCheckBoundsProofsWithPLIRVerifiesBeforeTheEmptyReport(t *testing.T) {
	prog := &ir.IRProgram{Funcs: []ir.IRFunc{{
		Name:   "main",
		Instrs: []ir.IRInstr{{Kind: ir.IRIndexLoadI32}},
	}}}
	report, err := CheckBoundsProofsWithPLIR(prog, &plir.Program{})
	wantErr := plir.VerifyProgram(&plir.Program{})
	if wantErr == nil {
		t.Fatal("an empty PLIR program passes verification; pick another refused program")
	}
	if err == nil ||
		err.Error() != "proof checker: PLIR proof verification failed: "+wantErr.Error() {
		t.Fatalf("error = %v, want the verifier's refusal %v", err, wantErr)
	}
	if len(report.RemovedChecks) != 0 || report.LeftChecks != 1 {
		t.Fatalf("report = %+v, want no removed and one left check", report)
	}
}
