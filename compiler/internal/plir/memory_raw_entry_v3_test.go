package plir

import (
	"strings"
	"testing"

	"tetra_language/compiler/internal/releasecontract"
)

const rawOwnerEntrySourceV3 = `
func worker(v: consume raw.Allocation, a: consume raw.Allocator, m: cap.mem) -> Int uses mem:
    unsafe:
        let result = core.free_raw(v, m)
        drop(result)
    return 0
func main() -> Int:
    return 0
`

func TestRawOwnerEntryV3AuthenticatesInitialOwners(t *testing.T) {
	program, index := rawTryProgramV1(t, rawOwnerEntrySourceV3)
	fn := program.Funcs[index]
	if len(fn.ReleaseBindings) != 3 || len(fn.CleanupPlan) != 1 ||
		fn.CleanupPlan[0].OwnerPath != "a" || ReleaseLifecycleIsStraightLineV1(fn) {
		t.Fatal("incoming raw owners lack their closed entry lifecycle")
	}
}

func TestRawOwnerEntryV3RejectsForgedInitialAuthority(t *testing.T) {
	for _, mutation := range []string{"no-summary", "no-contract", "signature-owner",
		"signature-root", "signature-name", "missing-binding", "extra-entry", "entry-name",
		"entry-birth", "entry-type", "entry-digest", "missing-cleanup", "read-after-free"} {
		t.Run(mutation, func(t *testing.T) {
			program, index := rawTryProgramV1(t, rawOwnerEntrySourceV3)
			fn := &program.Funcs[index]
			entry := -1
			for i, binding := range fn.ReleaseBindings {
				if binding.ValueID == "param:v" {
					entry = i
				}
			}
			if entry < 0 {
				t.Fatal("missing allocation parameter")
			}
			switch mutation {
			case "no-summary":
				fn.Summary = nil
			case "no-contract":
				fn.Summary.SemanticContract = nil
			case "signature-owner":
				fn.Summary.ParamOwnership[0] = "borrow"
			case "signature-root":
				fn.Summary.ParamReleaseDescriptors[0] = nil
			case "signature-name":
				fn.Summary.ParamNames[0] = "other"
			case "missing-binding":
				fn.ReleaseBindings = append(
					fn.ReleaseBindings[:entry], fn.ReleaseBindings[entry+1:]...,
				)
			case "extra-entry":
				binding := fn.ReleaseBindings[entry]
				binding.ID = "binding:worker:extra"
				binding.ValueID, binding.BirthID = "param:x", "entry:param:x"
				fn.ReleaseBindings = append(fn.ReleaseBindings, binding)
			case "entry-name":
				fn.ReleaseBindings[entry].ValueID = "param:other"
			case "entry-birth":
				fn.ReleaseBindings[entry].BirthID = "entry:param:a"
			case "entry-type":
				fn.ReleaseBindings[entry].TypeName = "raw.Allocator"
			case "entry-digest":
				fn.ReleaseBindings[entry].Digest = "forged"
			case "missing-cleanup":
				fn.CleanupPlan = nil
			case "read-after-free":
				for i := range fn.Ops {
					if fn.Ops[i].Kind == OpReturn {
						fn.Ops[i].Inputs = []string{"v"}
					}
				}
			}
			// Rebind the outer digests so the entry and lifetime proof, rather
			// than stale metadata alone, must reject the changed record.
			if mutation != "entry-digest" {
				for i := range fn.ReleaseBindings {
					digest, err := releasecontract.ReleaseBindingDigestV1(fn.ReleaseBindings[i])
					if err != nil {
						t.Fatal(err)
					}
					fn.ReleaseBindings[i].Digest = digest
				}
			}
			var err error
			fn.CleanupDigest, err = CleanupPlanDigest(fn.CleanupPlan)
			if err != nil {
				t.Fatal(err)
			}
			if verifyCanonicalRawTryReleaseV1(*fn, program.ReleaseDescriptorPool) == nil {
				t.Fatal("forged entry authority passed the independent lifecycle proof")
			}
			if err := VerifyProgram(program); err == nil {
				t.Fatal("forged entry authority passed program verification")
			}
		})
	}
}

func TestRawOwnerEntryV3NestedMatchRetiresIncomingAllocation(t *testing.T) {
	source := strings.Replace(rawMatchSourceV1,
		"func worker() -> Int throws raw.AllocateError uses capability, mem:",
		"func worker(allocation: consume raw.Allocation, allocator: consume raw.Allocator, "+
			"mem: cap.mem) -> Int uses mem:", 1)
	start := strings.Index(source, "        let mem =")
	end := strings.Index(source, "        let result =")
	source = source[:start] + source[end:]
	program, index := rawTryProgramV1(t, source)
	fn := program.Funcs[index]
	for _, action := range fn.CleanupPlan {
		if action.OwnerPath != "allocator" {
			t.Fatalf("branch cleanup repeats a consumed entry owner: %+v", action)
		}
	}
	if len(fn.CleanupPlan) != 3 {
		t.Fatalf("each terminal must retire the allocator: %d", len(fn.CleanupPlan))
	}
}

func TestRawOwnerEntryV3CannotEraseEntryLifecycle(t *testing.T) {
	program, index := rawTryProgramV1(t, rawOwnerEntrySourceV3)
	fn := &program.Funcs[index]
	fn.ReleaseBindings, fn.CleanupPlan = nil, nil
	for i := range fn.Ops {
		fn.Ops[i].ReleaseUses = nil
	}
	var err error
	fn.CleanupDigest, err = CleanupPlanDigest(nil)
	if err != nil {
		t.Fatal(err)
	}
	if !hasRawTryMetadataV1(*fn) || ReleaseLifecycleIsStraightLineV1(*fn) {
		t.Fatal("erasing entry bindings selected a weaker proof")
	}
	if err := VerifyProgram(program); err == nil {
		t.Fatal("program accepted missing incoming authority")
	}
}
