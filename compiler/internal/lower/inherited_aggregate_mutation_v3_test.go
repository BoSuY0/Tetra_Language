package lower

import (
	"reflect"
	"strings"
	"testing"

	"tetra_language/compiler/internal/ir"
)

func TestInheritedAggregateV3RejectsChangedTransport(t *testing.T) {
	for _, source := range []string{aggregateInoutSourceV1, aggregateWideInoutSourceV2(3)} {
		for _, mutation := range []string{"domain", "authority", "header", "input-marker",
			"missing-input", "duplicate-input", "call-args", "call-results", "call-sret", "callee",
			"writeback", "entry-binding", "entry-digest", "entry-params", "entry-results"} {
			t.Run(mutation, func(t *testing.T) {
				result := inheritedAggregatePipelineV3(t, source)
				target := "exercise"
				if strings.HasPrefix(mutation, "entry-") {
					target = "move"
				}
				var fn *ir.IRFunc
				for index := range result.Program.Funcs {
					if result.Program.Funcs[index].Name == target {
						fn = &result.Program.Funcs[index]
					}
				}
				if fn == nil {
					t.Fatal("missing target")
				}
				changed := false
				switch mutation {
				case "entry-binding":
					fn.UsesInheritedMemoryBindingV3, changed = false, true
				case "entry-digest":
					fn.CallABIDigest, changed = "sha256:"+strings.Repeat("0", 64), true
				case "entry-params":
					fn.ParamSlots--
					changed = true
				case "entry-results":
					fn.ReturnSlots--
					changed = true
				}
				for index := 0; index < len(fn.Instrs) && !changed; index++ {
					instr := &fn.Instrs[index]
					input := strings.HasPrefix(instr.ReleaseInstallSource, "inherited-call-input:")
					switch {
					case input && (mutation == "domain" && instr.Local == 0 ||
						mutation == "authority" && instr.Local == 1 ||
						mutation == "header" && instr.Local >= 2):
						instr.Local++
						changed = true
					case input && mutation == "input-marker":
						instr.ReleaseInstallSource, changed = "", true
					case input && mutation == "missing-input":
						fn.Instrs = append(fn.Instrs[:index], fn.Instrs[index+1:]...)
						changed = true
					case input && mutation == "duplicate-input":
						copy := append([]ir.IRInstr(nil), fn.Instrs[:index]...)
						copy = append(copy, *instr)
						fn.Instrs, changed = append(copy, fn.Instrs[index:]...), true
					case mutation == "writeback" && instr.Kind == ir.IRStoreLocal &&
						strings.HasPrefix(instr.ReleaseInstallSource, "inout-call:"):
						instr.Local++
						changed = true
					case instr.Kind == ir.IRCall && instr.Name == "move":
						switch mutation {
						case "call-args":
							instr.ArgSlots--
						case "call-results":
							instr.RetSlots--
						case "call-sret":
							instr.UsesCanonicalSRetV2 = !instr.UsesCanonicalSRetV2
						case "callee":
							instr.Name = "forged"
						default:
							continue
						}
						changed = true
					}
				}
				if !changed {
					t.Fatal("mutation did not change its target")
				}
				if result.releaseVerifier.function(target).validateIR(*fn) == nil {
					t.Fatal("independent lifecycle verifier accepted changed V3 transport")
				}
				if result.VerifyCanonicalReleaseV1() == nil {
					t.Fatal("final verifier accepted changed V3 transport")
				}
			})
		}
	}
}

func TestInheritedAggregateV3IncrementalRebuildsProof(t *testing.T) {
	source := strings.ReplaceAll(aggregateInoutSourceV1, ") -> Int:", ") -> Int uses mem:")
	prior := inheritedAggregatePipelineV3(t, source)
	checked, state := aggregateLocalSourceInputV1(t, source)
	options := Options{Target: "linux-x64", CanonicalReleaseLowering: true,
		PhysicalOwnerTokenABI: true, InheritedMemoryCallABIV3: true}
	reused, err := LowerPlannedProgramIncrementalFunctions(
		checked, state.Plan, options, prior, map[string]bool{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(prior.Program.Funcs, reused.Program.Funcs) {
		t.Fatal("unchanged incremental lowering changed V3 IR")
	}
	if err := reused.VerifyCanonicalReleaseV1(); err != nil {
		t.Fatal(err)
	}
	for fi := range prior.Program.Funcs {
		for ii := range prior.Program.Funcs[fi].Instrs {
			instr := &prior.Program.Funcs[fi].Instrs[ii]
			if strings.HasPrefix(instr.ReleaseInstallSource, "inherited-call-input:") {
				instr.Local++
				checked, state = aggregateLocalSourceInputV1(t, source)
				_, err = LowerPlannedProgramIncrementalFunctions(
					checked, state.Plan, options, prior, map[string]bool{}, nil)
				if err == nil {
					t.Fatal("incremental lowering reused changed ownership arguments")
				}
				return
			}
		}
	}
	t.Fatal("missing inherited call input")
}
