package memory_test

import (
	"fmt"
	"runtime"
	"strings"
	"testing"

	"tetra_language/compiler/internal/lower"
	"tetra_language/compiler/internal/memorypipeline"
	"tetra_language/compiler/internal/plir"
	"tetra_language/compiler/internal/releasecontract"
	"tetra_language/compiler/internal/semantics"
)

const throwingHeapStructCatchSourceV4 = `enum Err:
    case failed
struct Box:
    value: []u8
func fill() -> []u8 uses alloc, mem:
    return core.make_u8(2)
func work(flag: Bool) -> Box throws Err uses alloc, mem:
    let b: Box = Box(value: fill())
    if flag:
        throw Err.failed
    return b
func step(flag: Bool) -> Int uses alloc, mem:
    let b: Box = catch work(flag):
    case Err.failed:
        Box(value: fill())
    return b.value.len - 2
`

const throwingHeapFieldReplacementSourceV4 = `enum Err:
    case failed
struct Box:
    value: []u8
func fill() -> []u8 uses alloc, mem:
    return core.make_u8(2)
func make(flag: Bool) -> []u8 throws Err uses alloc, mem:
    if flag:
        throw Err.failed
    return fill()
func run(flag: Bool) -> Int throws Err uses alloc, mem:
    var b: Box = Box(value: fill())
    b.value = try make(flag)
    return b.value.len - 2
`

func TestThrowingHeapStructTransportProofV4(t *testing.T) {
	t.Parallel()
	for _, test := range []struct{ name, source, function string }{
		{"catch_join", throwingHeapStructCatchSourceV4, "step"},
		{"scratch_then_commit", throwingHeapFieldReplacementSourceV4, "run"},
	} {
		t.Run(test.name, func(t *testing.T) {
			checked, err := checkBorrowReturnSourceV2(test.source, true)
			if err != nil {
				t.Fatal(err)
			}
			program, err := plir.FromCheckedProgram(checked)
			if err != nil {
				t.Fatal(err)
			}
			if err := plir.VerifyProgram(program); err != nil {
				t.Fatal(err)
			}
			found := false
			for _, fn := range program.Funcs {
				if fn.Name == test.function {
					found = true
					if fn.ReleaseUnsupported != nil || len(fn.ReleaseBindings) < 2 {
						t.Fatalf("transport births=%d, quarantine=%+v",
							len(fn.ReleaseBindings), fn.ReleaseUnsupported)
					}
				}
			}
			if !found {
				t.Fatal("transport function was not checked")
			}
			state, err := memorypipeline.Build(checked, memorypipeline.Options{Target: "linux-x64"})
			if err != nil {
				t.Fatal(err)
			}
			if _, err := lower.LowerWithPlan(checked, state.Plan, lower.Options{
				Target: "linux-x64", CanonicalReleaseLowering: true, PhysicalOwnerTokenABI: true,
			}); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestThrowingHeapStructTransportRejectsForgedEdgesV4(t *testing.T) {
	t.Parallel()
	for _, test := range []struct {
		name, source, function string
		mutate                 func(*plir.Function) bool
	}{
		{"caught_call_no_unwind", throwingHeapStructCatchSourceV4, "step",
			func(fn *plir.Function) bool {
				for i := range fn.Ops {
					if fn.Ops[i].Kind == plir.OpCall && fn.Ops[i].CallTarget == "work" {
						fn.Ops[i].CallNoUnwind = true
						return true
					}
				}
				return false
			}},
		{"missing_catch_success_birth", throwingHeapStructCatchSourceV4, "step",
			func(fn *plir.Function) bool {
				for i := range fn.Ops {
					if fn.Ops[i].Kind == plir.OpHeapStructCatchResultV4 {
						fn.Ops[i].ReleaseUses = nil
						return true
					}
				}
				return false
			}},
		{"missing_catch_join_cleanup", throwingHeapStructCatchSourceV4, "step",
			func(fn *plir.Function) bool {
				if len(fn.CleanupPlan) == 0 {
					return false
				}
				fn.CleanupPlan = nil
				fn.CleanupDigest = ""
				return true
			}},
		{"missing_old_field_error_cleanup", throwingHeapFieldReplacementSourceV4, "run",
			func(fn *plir.Function) bool {
				for i, action := range fn.CleanupPlan {
					if strings.HasPrefix(action.Source, "try_error@") && action.OwnerPath == "b.value" {
						fn.CleanupPlan = append(fn.CleanupPlan[:i:i], fn.CleanupPlan[i+1:]...)
						fn.CleanupDigest, _ = plir.CleanupPlanDigest(fn.CleanupPlan)
						return true
					}
				}
				return false
			}},
		{"old_field_released_before_try", throwingHeapFieldReplacementSourceV4, "run",
			func(fn *plir.Function) bool {
				call, drop := -1, -1
				for i, op := range fn.Ops {
					if op.Kind == plir.OpCall && op.CallTarget == "make" {
						call = i
					}
					if op.Kind == plir.OpRelease && len(op.ReleaseUses) == 1 {
						drop = i
					}
				}
				if call < 0 || drop < 0 {
					return false
				}
				oldBlock := fn.Ops[drop].Block
				fn.Ops[drop].Block = fn.Ops[call].Block
				for i := range fn.Blocks {
					block := &fn.Blocks[i]
					if block.ID == oldBlock {
						for j, id := range block.Ops {
							if id == fn.Ops[drop].ID {
								block.Ops = append(block.Ops[:j:j], block.Ops[j+1:]...)
								break
							}
						}
					}
					if block.ID == fn.Ops[call].Block {
						for j, id := range block.Ops {
							if id == fn.Ops[call].ID {
								before := append([]string(nil), block.Ops[:j]...)
								before = append(before, fn.Ops[drop].ID)
								block.Ops = append(before, block.Ops[j:]...)
								break
							}
						}
					}
				}
				return true
			}},
	} {
		t.Run(test.name, func(t *testing.T) {
			checked, err := checkBorrowReturnSourceV2(test.source, true)
			if err != nil {
				t.Fatal(err)
			}
			program, err := plir.FromCheckedProgram(checked)
			if err != nil {
				t.Fatal(err)
			}
			if err := plir.VerifyProgram(program); err != nil {
				t.Fatal(err)
			}
			mutated := false
			for i := range program.Funcs {
				if program.Funcs[i].Name == test.function {
					mutated = test.mutate(&program.Funcs[i])
				}
			}
			if !mutated {
				t.Fatal("the requested edge mutation did not run")
			}
			if err := plir.VerifyProgram(program); err == nil {
				t.Fatal("forged throwing transport passed verification")
			}
		})
	}
}

func throwingSingleHeapSumSourceV3(optional bool, flag string) string {
	typeDecl := "enum Packet:\n    case bytes([]u8)\n    case empty\n"
	resultType, result := "Packet", "Packet.bytes(fill())"
	reader := "    let p: Packet = try mk(flag)\n    match p:\n    case Packet.bytes(x):\n" +
		"        return x.len + x[0] + x[1048575] - 1048592\n" +
		"    case Packet.empty:\n        return 1\n"
	if optional {
		typeDecl, resultType, result = "", "[]u8?", "fill()"
		reader = "    let o: []u8? = try mk(flag)\n    if let x = o:\n" +
			"        return x.len + x[0] + x[1048575] - 1048592\n    return 1\n"
	}
	return fmt.Sprintf(`enum Err:
    case failed
%sfunc fill() -> []u8 uses alloc, mem:
    var bytes: []u8 = core.make_u8(1048576)
    bytes[0] = 7
    bytes[1048575] = 9
    return bytes
func mk(flag: Bool) -> %s throws Err uses alloc, mem:
    if flag:
        throw Err.failed
    return %s
func run(flag: Bool) -> Int throws Err uses alloc, mem:
%sfunc step(flag: Bool) -> Int uses alloc, mem:
    return catch run(flag):
    case Err.failed:
        0
func main() -> Int uses alloc, mem:
    var i: Int = 0
    var bad: Int = 0
    while i < 1000:
        bad = bad + step(%s)
        i = i + 1
    return bad
`, typeDecl, resultType, result, reader, flag)
}

func TestThrowingSingleHeapSumProofV3(t *testing.T) {
	t.Parallel()
	for _, test := range []struct {
		name     string
		optional bool
	}{
		{"enum", false}, {"optional", true},
	} {
		t.Run(test.name, func(t *testing.T) {
			source, _, _ := strings.Cut(
				throwingSingleHeapSumSourceV3(test.optional, "false"), "\nfunc main()",
			)
			checked, err := checkBorrowReturnSourceV2(source, true)
			if err != nil {
				t.Fatal(err)
			}
			if !semantics.ThrowingSingleHeapSumProducerV3(checked.FuncSigs["mk"], checked.Types) {
				t.Fatalf("producer lacks checked authority: %+v", checked.FuncSigs["mk"])
			}
			program, err := plir.FromCheckedProgram(checked)
			if err != nil {
				t.Fatal(err)
			}
			if err := plir.VerifyProgram(program); err != nil {
				t.Fatal(err)
			}
			births := 0
			for _, fn := range program.Funcs {
				if fn.Name != "run" {
					continue
				}
				for _, op := range fn.Ops {
					if op.Kind == plir.OpCall && op.CallTarget == "mk" {
						if len(op.ReleaseUses) != 1 || op.ReleaseUses[0].Role != plir.ReleaseUseProduce {
							t.Fatal("try call lacks exactly one whole-root birth")
						}
						births++
					}
				}
			}
			if births != 1 {
				t.Fatalf("try births = %d, want 1", births)
			}
			state, err := memorypipeline.Build(checked, memorypipeline.Options{Target: "linux-x64"})
			if err != nil {
				t.Fatal(err)
			}
			if _, err := lower.LowerWithPlan(checked, state.Plan, lower.Options{
				Target: "linux-x64", CanonicalReleaseLowering: true, PhysicalOwnerTokenABI: true,
			}); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestThrowingSingleHeapSumRunsV3(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	for _, test := range []struct {
		name, flag string
		optional   bool
		inactive   bool
	}{
		{"enum_success", "false", false, false},
		{"enum_one_in_three_throws", "i % 3 == 0", false, false},
		{"enum_all_throw", "true", false, false},
		{"enum_empty", "i % 3 == 0", false, true},
		{"optional_success", "false", true, false},
		{"optional_one_in_three_throws", "i % 3 == 0", true, false},
		{"optional_all_throw", "true", true, false},
		{"optional_none", "i % 3 == 0", true, true},
	} {
		t.Run(test.name, func(t *testing.T) {
			source := throwingSingleHeapSumSourceV3(test.optional, test.flag)
			if test.inactive {
				if test.optional {
					source = strings.Replace(source, "    return fill()\n", "    return none\n", 1)
				} else {
					source = strings.Replace(
						source, "    return Packet.bytes(fill())\n", "    return Packet.empty\n", 1,
					)
				}
				source = strings.Replace(source, "return 1\n", "return 0\n", 1)
			}
			binary, err := buildBlockLocalSource(t, test.name, source)
			if err != nil {
				t.Fatal(err)
			}
			if err := runUnderAddressSpaceCapV1(binary, 1600000); err != nil {
				t.Fatalf("1000 iterations: %v", err)
			}
		})
	}
}

func TestThrowingSingleHeapSumRefusalsV3(t *testing.T) {
	t.Parallel()
	for _, optional := range []bool{false, true} {
		name := "enum"
		if optional {
			name = "optional"
		}
		source, _, _ := strings.Cut(throwingSingleHeapSumSourceV3(optional, "false"), "\nfunc main()")
		checked, err := checkBorrowReturnSourceV2(source, true)
		if err != nil {
			t.Fatal(err)
		}
		for _, test := range []struct {
			name   string
			mutate func(*semantics.FuncSig)
		}{
			{"borrowed_result", func(s *semantics.FuncSig) { s.ReturnOwnership = "borrow" }},
			{"external_result", func(s *semantics.FuncSig) { s.ReleaseContractLocal = false }},
			{"asynchronous_result", func(s *semantics.FuncSig) { s.Async = true }},
			{"unsupported_result", func(s *semantics.FuncSig) {
				s.ReleaseLifecycleUnsupported = "unsupported"
			}},
			{"forged_descriptor", func(s *semantics.FuncSig) {
				ref := *s.ReturnReleaseDescriptor
				ref.DescriptorID += "wrong"
				s.ReturnReleaseDescriptor = &ref
			}},
			{"owned_error", func(s *semantics.FuncSig) {
				s.ThrowReleaseDescriptor = &releasecontract.ReleaseDescriptorRefV1{
					Kind: releasecontract.DescriptorRefConcrete, DescriptorID: "owned-error",
				}
			}},
			{"owner_input", func(s *semantics.FuncSig) { s.ParamTypes = []string{"[]u8"} }},
		} {
			t.Run(name+"/"+test.name, func(t *testing.T) {
				sig := checked.FuncSigs["mk"]
				test.mutate(&sig)
				if semantics.ThrowingSingleHeapSumProducerV3(sig, checked.Types) {
					t.Fatal("unsupported signature gained result authority")
				}
			})
		}
		for _, test := range []struct {
			name string
			use  bool
		}{
			{"failure_reads_success", false}, {"failure_releases_success", true},
		} {
			t.Run(name+"/"+test.name, func(t *testing.T) {
				program, err := plir.FromCheckedProgram(checked)
				if err != nil {
					t.Fatal(err)
				}
				changed := false
				for fi := range program.Funcs {
					fn := &program.Funcs[fi]
					if fn.Name != "run" {
						continue
					}
					birth := plir.Operation{}
					for _, op := range fn.Ops {
						if op.Kind == plir.OpCall && op.CallTarget == "mk" {
							birth = op
						}
					}
					for _, block := range fn.Blocks {
						if block.Kind != "try_error" {
							continue
						}
						for oi := range fn.Ops {
							op := &fn.Ops[oi]
							if op.Block != block.ID || op.Kind != plir.OpThrow {
								continue
							}
							if test.use {
								use := birth.ReleaseUses[0]
								use.Role = plir.ReleaseUseDrop
								op.ReleaseUses = append(op.ReleaseUses, use)
							} else {
								op.Inputs = append(op.Inputs, strings.TrimPrefix(birth.Outputs[0], "local:"))
							}
							changed = true
						}
					}
				}
				if !changed {
					t.Fatal("no failure edge was mutated")
				}
				if err := plir.VerifyProgram(program); err == nil {
					t.Fatal("failure edge gained a success-only owner")
				}
			})
		}
	}
}

const throwingHeapConsumeSourceV3 = `enum Err:
    case failed
func fill() -> []u8 uses alloc, mem:
    return core.make_u8(1048576)
func eat(xs: consume []u8, flag: Bool) -> Int throws Err uses mem:
    if flag:
        throw Err.failed
    return xs.len - 1048576
func run(flag: Bool) -> Int throws Err uses alloc, mem:
    let xs: []u8 = fill()
    let n: Int = try eat(xs, flag)
    return n
func step(flag: Bool) -> Int uses alloc, mem:
    return catch run(flag):
    case Err.failed:
        0
func main() -> Int uses alloc, mem:
    var i: Int = 0
    var bad: Int = 0
    while i < 3000:
        bad = bad + step(i % 3 == 0)
        i = i + 1
    return bad
`

func TestThrowingHeapConsumeRunsV3(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	for _, test := range []struct{ name, flag string }{
		{"one_in_three_throws", "i % 3 == 0"},
		{"all_success", "false"},
		{"all_throw", "true"},
	} {
		t.Run(test.name, func(t *testing.T) {
			source := strings.Replace(
				throwingHeapConsumeSourceV3, "step(i % 3 == 0)", "step("+test.flag+")", 1,
			)
			binary, err := buildBlockLocalSource(t, test.name, source)
			if err != nil {
				t.Fatalf("build: %v", err)
			}
			if err := runUnderAddressSpaceCapV1(binary, 1600000); err != nil {
				t.Fatalf("3000 iterations under the address-space cap: %v", err)
			}
		})
	}
}

func TestThrowingHeapConsumePLIRProofV3(t *testing.T) {
	t.Parallel()
	source, _, _ := strings.Cut(throwingHeapConsumeSourceV3, "\nfunc main()")
	checked, err := checkBorrowReturnSourceV2(source, true)
	if err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		name   string
		mutate bool
	}{
		{"exact_local_birth", false},
		{"missing_direct_source_proof", true},
	} {
		t.Run(test.name, func(t *testing.T) {
			program, err := plir.FromCheckedProgram(checked)
			if err != nil {
				t.Fatal(err)
			}
			marked := 0
			for fi := range program.Funcs {
				for oi := range program.Funcs[fi].Ops {
					op := &program.Funcs[fi].Ops[oi]
					if op.ThrowingHeapConsumeDirectV3 {
						marked++
						if test.mutate {
							op.ThrowingHeapConsumeDirectV3 = false
						}
					}
				}
			}
			if marked != 1 {
				t.Fatalf("direct-source calls = %d, want 1", marked)
			}
			err = plir.VerifyProgram(program)
			if !test.mutate && err != nil {
				t.Fatal(err)
			}
			if test.mutate && (err == nil || !strings.Contains(
				err.Error(), "try call consumes unsupported release owner",
			)) {
				t.Fatalf("missing proof error = %v, want consumed-owner refusal", err)
			}
		})
	}
}

func TestThrowingHeapConsumeDefaultAndUseAfterMoveV3(t *testing.T) {
	t.Parallel()
	for _, test := range []struct {
		name, source, want string
		defaultLane        bool
	}{
		{"default_selects_v2", throwingHeapConsumeSourceV3, "", true},
		{"use_after_consume", strings.Replace(throwingHeapConsumeSourceV3,
			"    return n\n", "    return n + xs.len\n", 1),
			"owned allocation 'xs' is used after release", false},
	} {
		t.Run(test.name, func(t *testing.T) {
			var err error
			if test.defaultLane {
				var binaryPath string
				binaryPath, err = buildDefaultLaneSourceV1(t, test.name, test.source)
				if err != nil {
					t.Fatalf("selected V2 default build: %v", err)
				}
				if err := runUnderAddressSpaceCapV1(binaryPath, 1600000); err != nil {
					t.Fatalf("selected V2 default native result: %v", err)
				}
				return
			} else {
				_, err = buildBlockLocalSource(t, test.name, test.source)
			}
			if err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("build error = %v, want %q", err, test.want)
			}
		})
	}
}
