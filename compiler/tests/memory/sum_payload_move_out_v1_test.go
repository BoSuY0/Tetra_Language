package memory_test

import (
	"fmt"
	"runtime"
	"strings"
	"testing"
	"tetra_language/compiler"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/lower"
	"tetra_language/compiler/internal/memorypipeline"
	"tetra_language/compiler/internal/plir"
	"tetra_language/compiler/internal/releasecontract"
	"tetra_language/compiler/internal/semantics"
	"tetra_language/compiler/internal/semantics/model"
)

// A match or if-let over an enum or optional this frame owns may move or drop
// the owned payload a binder names. The binder and the payload are one
// allocation: a drop or move through the binder retires that payload on the
// arm's path, and the payloads the arm leaves behind are still released by
// the scrutinee's own cleanup. Each program below runs its arm 1500 times
// with fresh 1 MiB payloads under a 1.6 GB address-space cap, so a payload
// that was neither moved nor released would exhaust the cap; the control
// shows that 1500 MiB held at once does exhaust it.
const sumPayloadMoveOutPreludeV1 = `enum Packet:
    case bytes([]u8)
    case empty
enum Pair:
    case two([]u8, []u8)
    case none_
struct Box:
    bytes: []u8
enum Held:
    case boxed(Box)
    case nothing
func fill() -> []u8 uses alloc, mem:
    return core.make_u8(1048576)
func sink(xs: consume []u8) -> Int uses mem:
    return xs.len - 1048576
`

const sumPayloadMoveOutLoopV1 = `func main() -> Int uses alloc, mem:
    var i: Int = 0
    var bad: Int = 0
    while i < 1500:
        bad = bad + step()
        i = i + 1
    return bad
`

// sumPayloadMoveOutCapKiBV1 is the address-space cap every heap shape runs
// under: below the 1500 MiB a leaked payload per iteration would hold.
const sumPayloadMoveOutCapKiBV1 = 1600000

var sumPayloadMoveOutHeapShapesV1 = []struct{ name, step string }{
	{"L01_match_payload_drop", `func step() -> Int uses alloc, mem:
    let p: Packet = Packet.bytes(fill())
    match p:
    case Packet.bytes(x):
        drop(x)
        return 0
    case Packet.empty:
        return 1
`},
	{"L03_iflet_move_to_consume", `func step() -> Int uses alloc, mem:
    let o: []u8? = fill()
    if let y = o:
        return sink(y)
    return 1
`},
	// The arm moves one payload out; the other is still the scrutinee's and
	// is released by its cleanup on the arm's return.
	{"L30_enum_two_payloads_partial_move", `func step() -> Int uses alloc, mem:
    let p: Pair = Pair.two(fill(), fill())
    match p:
    case Pair.two(a, b):
        return sink(a)
    case Pair.none_:
        return 1
`},
	{"two_payloads_drop_and_move", `func step() -> Int uses alloc, mem:
    let p: Pair = Pair.two(fill(), fill())
    match p:
    case Pair.two(a, b):
        drop(b)
        return sink(a)
    case Pair.none_:
        return 1
`},
	{"read_then_drop", `func step() -> Int uses alloc, mem:
    let p: Packet = Packet.bytes(fill())
    match p:
    case Packet.bytes(x):
        let n: Int = x.len
        drop(x)
        return n - 1048576
    case Packet.empty:
        return 1
`},
	{"optional_match_move", `func step() -> Int uses alloc, mem:
    let o: []u8? = fill()
    match o:
    case some(y):
        return sink(y)
    case none:
        return 1
`},
	{"iflet_else_drop", `func step() -> Int uses alloc, mem:
    let o: []u8? = fill()
    if let y = o:
        drop(y)
        return 0
    else:
        return 1
`},
	{"struct_payload_field_move", `func step() -> Int uses alloc, mem:
    let h: Held = Held.boxed(Box(bytes: fill()))
    match h:
    case Held.boxed(b):
        return sink(b.bytes)
    case Held.nothing:
        return 1
`},
	{"nested_matches", `func step() -> Int uses alloc, mem:
    let p: Packet = Packet.bytes(fill())
    let q: Packet = Packet.bytes(fill())
    match p:
    case Packet.bytes(x):
        match q:
        case Packet.bytes(y):
            drop(y)
            return sink(x)
        case Packet.empty:
            return sink(x) + 1
    case Packet.empty:
        return 1
`},
	// A called sum holds one guarded claim for its active case; a drop
	// through the binder releases that case's payloads.
	{"called_enum_drop", `func choose(which: Int) -> Packet uses alloc, mem:
    if which == 7:
        return Packet.empty
    return Packet.bytes(fill())
func step() -> Int uses alloc, mem:
    let r: Packet = choose(1)
    match r:
    case Packet.bytes(x):
        drop(x)
        return 0
    case Packet.empty:
        return 1
`},
	{"called_enum_two_payloads_drop", `func choose(which: Int) -> Pair uses alloc, mem:
    if which == 7:
        return Pair.none_
    return Pair.two(fill(), fill())
func step() -> Int uses alloc, mem:
    let p: Pair = choose(1)
    match p:
    case Pair.two(a, b):
        drop(a)
        return 0
    case Pair.none_:
        return 1
`},
	// A returned binder hands the payload to the caller, which releases it.
	{"match_return_move", `func get() -> []u8 uses alloc, mem:
    let p: Packet = Packet.bytes(fill())
    match p:
    case Packet.bytes(x):
        return x
    case Packet.empty:
        return core.make_u8(1048576)
func step() -> Int uses alloc, mem:
    let x: []u8 = get()
    return sink(x)
`},
	{"L02_consumed_param_payload_return", `func take(p: consume Packet) -> []u8 uses alloc, mem:
    match p:
    case Packet.bytes(x):
        return x
    case Packet.empty:
        return core.make_u8(0)
func step() -> Int uses alloc, mem:
    let p: Packet = Packet.bytes(fill())
    let x: []u8 = take(p)
    return x.len - 1048576
`},
	{"iflet_return_move", `func get() -> []u8 uses alloc, mem:
    let o: []u8? = fill()
    if let y = o:
        return y
    return core.make_u8(1048576)
func step() -> Int uses alloc, mem:
    let x: []u8 = get()
    return sink(x)
`},
}

var sumConsumeNestedDescriptorShapesV3 = []struct{ name, declarations, root, value string }{
	{"existing_optional_enum", "enum Inner:\n    case empty\n    case held(island)\n",
		"Inner?", "Inner.held(core.island_new(1500000000))"},
	{"nested_enum", "enum Inner:\n    case empty\n    case held(island)\n" +
		"enum Outer:\n    case wrap(Inner)\n    case nothing\n",
		"Outer", "Outer.wrap(Inner.held(core.island_new(1500000000)))"},
	{"four_guards", "enum Leaf:\n    case unused0\n    case held(island)\n    case unused2\n" +
		"enum Envelope:\n    case missing\n    case wrap(Leaf?)\n",
		"Envelope?", "Envelope.wrap(Leaf.held(core.island_new(1500000000)))"},
}

func independentHeapSumSourceV3(owners int, returned bool) string {
	payloads := strings.TrimSuffix(strings.Repeat("[]u8, ", owners), ", ")
	values := strings.TrimSuffix(strings.Repeat("fill(), ", owners), ", ")
	var source strings.Builder
	fmt.Fprintf(&source,
		"enum Multi:\n    case left(%s)\n    case right(%s)\n    case empty\n",
		payloads, payloads,
	)
	source.WriteString(`func fill() -> []u8 uses alloc, mem:
    var bytes: []u8 = core.make_u8(1048576)
    bytes[0] = 7
    bytes[1048575] = 9
    return bytes
func sink(bytes: consume []u8) -> Int uses mem:
    return bytes.len + bytes[0] + bytes[1048575] - 1048592
func choose(which: Int) -> Multi uses alloc, mem:
    if which == 0:
`)
	fmt.Fprintf(&source,
		"        return Multi.left(%s)\n    if which == 1:\n"+
			"        return Multi.right(%s)\n    return Multi.empty\n",
		values, values,
	)
	result := "Int"
	if returned {
		result = "[]u8"
	}
	fmt.Fprintf(&source,
		"func extract(which: Int) -> %s uses alloc, mem:\n"+
			"    let p: Multi = choose(which)\n    match p:\n",
		result,
	)
	for arm, variant := range []string{"left", "right"} {
		var names []string
		for index := 0; index < owners; index++ {
			names = append(names, fmt.Sprintf("owner%d", index))
		}
		fmt.Fprintf(&source, "    case Multi.%s(%s):\n", variant, strings.Join(names, ", "))
		moved := arm * (owners - 1)
		if returned {
			fmt.Fprintf(&source, "        return owner%d\n", moved)
			continue
		}
		fmt.Fprintf(&source, "        let result%d: Int = sink(owner%d)\n", arm, moved)
		for index := 0; index < owners; index++ {
			if index != moved {
				fmt.Fprintf(&source, "        drop(owner%d)\n", index)
			}
		}
		fmt.Fprintf(&source, "        return result%d\n", arm)
	}
	source.WriteString("    case Multi.empty:\n")
	if returned {
		source.WriteString("        return fill()\nfunc step(which: Int) -> Int uses alloc, mem:\n" +
			"    let bytes: []u8 = extract(which)\n" +
			"    return bytes.len + bytes[0] + bytes[1048575] - 1048592\n")
	} else {
		source.WriteString("        return 0\nfunc step(which: Int) -> Int uses alloc, mem:\n" +
			"    return extract(which)\n")
	}
	return source.String()
}

func TestIndependentHeapSumResultClaimsV3(t *testing.T) {
	t.Parallel()
	for _, test := range []struct {
		name     string
		owners   int
		returned bool
	}{
		{"two_move_and_drop", 2, false},
		{"three_move_and_drop", 3, false},
		{"two_return_and_cleanup", 2, true},
		{"three_return_and_cleanup", 3, true},
	} {
		t.Run(test.name, func(t *testing.T) {
			checked, err := checkBorrowReturnSourceV2(
				independentHeapSumSourceV3(test.owners, test.returned), true,
			)
			if err != nil {
				t.Fatal(err)
			}
			for _, fn := range checked.Funcs {
				if fn.Name != "extract" {
					continue
				}
				if len(fn.SumPayloadMatchMovesV3) != 2 {
					t.Fatalf("owned arm facts = %d, want 2", len(fn.SumPayloadMatchMovesV3))
				}
				for _, fact := range fn.SumPayloadMatchMovesV3 {
					if fact.WholeRootClaim || !fact.PartiallyConsumed ||
						fact.ActiveLeafCount != test.owners || len(fact.BinderLeaves) != test.owners {
						t.Fatalf("arm lacks independent leaf authority: %+v", fact)
					}
				}
			}
			program, err := plir.FromCheckedProgram(checked)
			if err != nil {
				t.Fatal(err)
			}
			if err := plir.VerifyProgram(program); err != nil {
				t.Fatal(err)
			}
			claims := map[string]bool{}
			tokens := map[string]bool{}
			for _, fn := range program.Funcs {
				if fn.Name != "extract" {
					continue
				}
				for _, binding := range fn.ReleaseBindings {
					if !strings.HasPrefix(binding.ValueID, "local:p.") {
						continue
					}
					if claims[binding.ID] || len(binding.Tokens) != 1 || binding.Tokens[0].LeafPath != "" ||
						tokens[binding.Tokens[0].TokenValueID] {
						t.Fatal("sum leaves share a binding or an allocation token")
					}
					claims[binding.ID] = true
					tokens[binding.Tokens[0].TokenValueID] = true
				}
			}
			if len(claims) != 2*test.owners {
				t.Fatalf("independent possible claims = %d, want %d", len(claims), 2*test.owners)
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

func TestIndependentHeapSumResultRunsV3(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	for _, test := range []struct {
		name     string
		owners   int
		returned bool
	}{
		{"two_move_and_drop", 2, false},
		{"three_move_and_drop", 3, false},
		{"two_return_and_cleanup", 2, true},
		{"three_return_and_cleanup", 3, true},
	} {
		t.Run(test.name, func(t *testing.T) {
			source := independentHeapSumSourceV3(
				test.owners, test.returned,
			) + `func main() -> Int uses alloc, mem:
    var i: Int = 0
    var bad: Int = 0
    while i < 1500:
        bad = bad + step(i % 3)
        i = i + 1
    return bad
`
			binary, err := buildBlockLocalSource(t, test.name, source)
			if err != nil {
				t.Fatal(err)
			}
			if err := runUnderAddressSpaceCapV1(binary, sumPayloadMoveOutCapKiBV1); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestIndependentHeapSumResultRefusalsV3(t *testing.T) {
	t.Parallel()
	source := independentHeapSumSourceV3(2, false)
	for _, test := range []struct{ name, source, want string }{
		{"leaf_read_after_move", strings.Replace(source, "        return result0\n",
			"        return result0 + owner0.len\n", 1), "cannot use consumed value 'owner0.len'"},
		{"sibling_read_after_drop", strings.Replace(source, "        return result0\n",
			"        return result0 + owner1.len\n", 1), "cannot use consumed value 'owner1.len'"},
		{"leaf_move_twice", strings.Replace(source, "        return result0\n",
			"        return result0 + sink(owner0)\n", 1),
			"owned allocation 'owner0' is used after release"},
	} {
		t.Run(test.name, func(t *testing.T) {
			_, err := checkBorrowReturnSourceV2(test.source, true)
			if err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("check error = %v, want %q", err, test.want)
			}
		})
	}
	checked, err := checkBorrowReturnSourceV2(source, true)
	if err != nil {
		t.Fatal(err)
	}
	for _, mutation := range []string{"duplicate_leaf_consume", "wrong_leaf_descriptor"} {
		t.Run(mutation, func(t *testing.T) {
			program, err := plir.FromCheckedProgram(checked)
			if err != nil {
				t.Fatal(err)
			}
			mutated := false
			for fi := range program.Funcs {
				fn := &program.Funcs[fi]
				if fn.Name != "extract" {
					continue
				}
				for oi := range fn.Ops {
					op := &fn.Ops[oi]
					if mutated || op.Kind != plir.OpCall || op.CallTarget != "sink" || len(op.ReleaseUses) != 1 {
						continue
					}
					if mutation == "duplicate_leaf_consume" {
						op.ReleaseUses = append(op.ReleaseUses, op.ReleaseUses[0])
					} else {
						op.ReleaseUses[0].DescriptorID += "-forged"
					}
					mutated = true
				}
			}
			if !mutated || plir.VerifyProgram(program) == nil {
				t.Fatal("invalid independent leaf terminal was accepted")
			}
		})
	}
}

func sumConsumeNestedDescriptorSourceV3(declarations, root, value string) string {
	return declarations + "func take(value: consume " + root + ") -> Int:\n    return 0\n" +
		"func step() -> Int\nuses alloc, islands, mem:\n    unsafe:\n" +
		"        let value: " + root + " = " + value + "\n        return take(value)\n"
}

func TestSumConsumeNestedDescriptorPathsV3(t *testing.T) {
	t.Parallel()
	for _, test := range sumConsumeNestedDescriptorShapesV3 {
		t.Run(test.name, func(t *testing.T) {
			source := sumConsumeNestedDescriptorSourceV3(test.declarations, test.root, test.value)
			checked, err := checkBorrowReturnSourceV2(source, true)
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
			var islandDescriptor string
			for _, descriptor := range program.ReleaseDescriptorPool.Descriptors {
				if descriptor.Layout.Kind == releasecontract.ReleaseLayoutIsland &&
					descriptor.Action.Kind == releasecontract.ReleaseActionIsland {
					islandDescriptor = descriptor.ID
				}
			}
			if islandDescriptor == "" {
				t.Fatal("missing Island leaf descriptor")
			}
			consumes := 0
			for fi := range program.Funcs {
				fn := &program.Funcs[fi]
				if fn.Name != "step" {
					continue
				}
				for oi := range fn.Ops {
					op := &fn.Ops[oi]
					if op.Kind != plir.OpCall || op.CallTarget != "take" {
						continue
					}
					for ui := range op.ReleaseUses {
						use := &op.ReleaseUses[ui]
						if use.Role == plir.ReleaseUseConsume {
							consumes++
							if use.DescriptorID != islandDescriptor {
								t.Fatalf("consume descriptor = %q, want exact Island leaf %q",
									use.DescriptorID, islandDescriptor)
							}
							use.DescriptorID += "-forged"
						}
					}
				}
			}
			if consumes != 1 {
				t.Fatalf("leaf consumes = %d, want 1", consumes)
			}
			if err := plir.VerifyProgram(program); err == nil {
				t.Fatal("forged consumed leaf descriptor was accepted")
			}
		})
	}
}

func TestSumConsumeOptionalEnumRunsV3(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	test := sumConsumeNestedDescriptorShapesV3[0]
	source := sumConsumeNestedDescriptorSourceV3(test.declarations, test.root, test.value) +
		"func main() -> Int\nuses alloc, islands, mem:\n    var index: Int = 0\n" +
		"    while index < 6:\n        if step() != 0:\n            return 1\n" +
		"        index = index + 1\n    return 0\n"
	binary, err := buildBlockLocalSource(t, test.name, source)
	if err != nil {
		t.Fatal(err)
	}
	if err := runUnderAddressSpaceCapV1(binary, sumPayloadMoveOutCapKiBV1); err != nil {
		t.Fatalf("six sequential 1.5 GB Island births under the cap: %v", err)
	}
}

const consumedOptionalPayloadSourceV3 = `func fill() -> []u8 uses alloc, mem:
    var bytes: []u8 = core.make_u8(1048576)
    bytes[0] = 7
    bytes[1048575] = 9
    return bytes
func sink(xs: consume []u8) -> Int uses mem:
    return xs.len + xs[0] + xs[1048575] - 1048592
func inspect(o: borrow []u8?) -> Int:
    if let x = o:
        return 1
    return 0
func take(o: consume []u8?) -> Int uses mem:
    if let y = o:
        return sink(y)
    else:
        return inspect(o)
func step(flag: Bool) -> Int uses alloc, mem:
    if flag:
        let o: []u8? = fill()
        return take(o)
    let empty: []u8? = none
    return take(empty)
`

func TestConsumedOptionalPayloadProofV3(t *testing.T) {
	t.Parallel()
	checked, err := checkBorrowReturnSourceV2(consumedOptionalPayloadSourceV3, true)
	if err != nil {
		t.Fatal(err)
	}
	var original semantics.CheckedFunc
	for _, fn := range checked.Funcs {
		if fn.Name == "take" {
			original = fn
		}
	}
	proof, proved := semantics.CheckedSingleOptionalPayloadConsumeV3(
		original, checked.FuncSigs, checked.Types,
	)
	if !proved {
		t.Fatalf("checked consumed optional source lacks its proof: %+v", original.SumPayloadIfLetMovesV3)
	}
	program, err := plir.FromCheckedProgram(checked)
	if err != nil {
		t.Fatal(err)
	}
	if err := plir.VerifyProgram(program); err != nil {
		t.Fatal(err)
	}
	state, err := memorypipeline.Build(checked, memorypipeline.Options{Target: "linux-x64"})
	if err != nil {
		t.Fatal(err)
	}
	lowered, err := lower.LowerWithPlan(checked, state.Plan, lower.Options{
		Target: "linux-x64", CanonicalReleaseLowering: true, PhysicalOwnerTokenABI: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	physicalCalls := 0
	for _, fn := range lowered.Funcs {
		if fn.Name != "take" {
			continue
		}
		if len(fn.OwnedParams) != 1 || !fn.OwnedParams[0].HasOwnerToken {
			t.Fatal("consumed optional lacks one authenticated physical entry token")
		}
		token := fn.OwnedParams[0].OwnerTokenLocal
		for index, instr := range fn.Instrs {
			if instr.Kind != ir.IRCall || instr.Name != "sink" {
				continue
			}
			physicalCalls++
			if index == 0 || !instr.HasConsumeOwnerToken || instr.ConsumeOwnerTokenLocal != token ||
				fn.Instrs[index-1].Kind != ir.IRLoadLocal || fn.Instrs[index-1].Local != token ||
				instr.ReleaseLeafPath != "value" || instr.ReleaseLeafDescriptor != proof.LeafDescriptor {
				t.Fatal("optional payload call does not carry its exact entry leaf token")
			}
		}
	}
	if physicalCalls != 1 {
		t.Fatalf("physical payload consumes = %d, want 1", physicalCalls)
	}
	for _, test := range []string{
		"default_lane", "missing_fact", "wrong_leaf", "multiple_active_leaves",
	} {
		t.Run(test, func(t *testing.T) {
			fn := original
			fact := *original.SumPayloadIfLetMovesV3[proof.Branch]
			fact.BinderLeaves = map[string]string{proof.Binder: proof.Root + ".value"}
			fn.SumPayloadIfLetMovesV3 = map[*frontend.IfLetStmt]*model.OwnedSumPayloadArmV3{
				proof.Branch: &fact,
			}
			switch test {
			case "default_lane":
				fn.ExplicitMemoryRuntimeV2 = false
			case "missing_fact":
				fn.SumPayloadIfLetMovesV3 = nil
			case "wrong_leaf":
				fact.BinderLeaves[proof.Binder] = proof.Root + ".forged"
			case "multiple_active_leaves":
				fact.ActiveLeafCount = 2
			}
			if _, accepted := semantics.CheckedSingleOptionalPayloadConsumeV3(
				fn, checked.FuncSigs, checked.Types,
			); accepted {
				t.Fatal("invalid optional consume source acquired entry authority")
			}
		})
	}
}

func TestConsumedOptionalPayloadRunsV3(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	for _, test := range []struct{ name, flag string }{
		{"present_and_absent", "i % 2 == 0"},
		{"all_present", "true"},
		{"all_absent", "false"},
	} {
		t.Run(test.name, func(t *testing.T) {
			source := consumedOptionalPayloadSourceV3 + "func main() -> Int uses alloc, mem:\n" +
				"    var i: Int = 0\n    var bad: Int = 0\n    while i < 4000:\n" +
				"        bad = bad + step(" + test.flag + ")\n        i = i + 1\n    return bad\n"
			binary, err := buildBlockLocalSource(t, test.name, source)
			if err != nil {
				t.Fatal(err)
			}
			if err := runUnderAddressSpaceCapV1(binary, sumPayloadMoveOutCapKiBV1); err != nil {
				t.Fatalf("4000 present/absent optional consumes under the cap: %v", err)
			}
		})
	}
}

func TestSumPayloadMoveOutRunsNativelyV1(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	t.Run("control_holds_1500_MiB", func(t *testing.T) {
		binaryPath, err := buildBlockLocalSource(t, "hold", sumPayloadMoveOutPreludeV1+`
func hold(n: Int) -> Int uses alloc, mem:
    let p: Packet = Packet.bytes(fill())
    var r: Int = 0
    if n > 0:
        r = hold(n - 1)
    match p:
    case Packet.bytes(x):
        drop(x)
        return r
    case Packet.empty:
        return 1
func main() -> Int uses alloc, mem:
    return hold(1500)
`)
		if err != nil {
			t.Fatalf("build: %v", err)
		}
		if err := runUnderAddressSpaceCapV1(binaryPath, sumPayloadMoveOutCapKiBV1); err == nil {
			t.Fatal("1500 MiB held at once fit under the 1.6 GB cap, " +
				"so the cap cannot expose a leak")
		}
		if err := runUnderAddressSpaceCapV1(binaryPath, 4000000); err != nil {
			t.Fatalf("the control failed under a 4 GB cap too, "+
				"so its failure proves nothing: %v", err)
		}
	})
	for _, test := range sumPayloadMoveOutHeapShapesV1 {
		t.Run(test.name, func(t *testing.T) {
			source := sumPayloadMoveOutPreludeV1 + test.step + sumPayloadMoveOutLoopV1
			binaryPath, err := buildBlockLocalSource(t, test.name, source)
			if err != nil {
				t.Fatalf("build: %v", err)
			}
			if err := runUnderAddressSpaceCapV1(binaryPath, sumPayloadMoveOutCapKiBV1); err != nil {
				t.Fatalf("1500 iterations of 1 MiB under a 1.6 GB cap: %v", err)
			}
		})
	}
	// The exit status is the program's own check: off by one in every one of
	// the 1500 iterations sums to 1500, which a shell sees as 1500 mod 256.
	t.Run("checksum_is_live", func(t *testing.T) {
		source := strings.Replace(sumPayloadMoveOutPreludeV1,
			"return xs.len - 1048576", "return xs.len - 1048575", 1)
		source += sumPayloadMoveOutHeapShapesV1[1].step + sumPayloadMoveOutLoopV1
		binaryPath, err := buildBlockLocalSource(t, "checksum", source)
		if err != nil {
			t.Fatalf("build: %v", err)
		}
		if code := aggregateExitCodeV1(binaryPath); code != 1500%256 {
			t.Fatalf("wrong-checksum run exit = %d, want %d", code, 1500%256)
		}
	})
}

// e04: one drop of a constructor-born payload, outside any loop.
func TestSumPayloadDropOfMatchedPayloadRunsV1(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	binaryPath, err := buildBlockLocalSource(t, "e04", `enum Packet:
    case bytes([]u8)
    case empty

func main() -> Int uses alloc, mem:
    let p: Packet = Packet.bytes(make_u8(2))
    match p:
    case Packet.bytes(x):
        drop(x)
        return 0
    case Packet.empty:
        return 1
`)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	if code := aggregateExitCodeV1(binaryPath); code != 0 {
		t.Fatalf("exit = %d, want 0", code)
	}
}

// I16: an Island payload moved out of an enum and dropped through its binder.
// Release mode keeps six 1.5 GB islands in sequence under the live-charge
// budget, which a leaked island would exceed.
func TestSumPayloadIslandMoveOutAndDropV2(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	const source = `enum Inner:
    case empty
    case held(island)
func step() -> Int
uses alloc, islands, mem:
    unsafe:
        let value: Inner = Inner.held(core.island_new(1500000000))
        match value:
        case Inner.held(owner):
            drop(owner)
            return 0
        case Inner.empty:
            return 1
func main() -> Int
uses alloc, islands, mem:
    var index: Int = 0
    while index < 6:
        if step() != 0:
            return 1
        index = index + 1
    return 0
`
	for _, debug := range []bool{false, true} {
		for _, optimize := range []bool{false, true} {
			t.Run(fmt.Sprintf("debug_%t/optimize_%t", debug, optimize),
				func(t *testing.T) {
					runNestedConsumedParamNativeV2(t, source, debug, optimize)
				})
		}
	}
}

// A moved payload is gone: reading or moving it again, or releasing the
// scrutinee that no longer owns it, is refused at its source position. A
// binder of a borrowed scrutinee names an allocation this frame does not own.
func TestSumPayloadMoveOutRefusalsV1(t *testing.T) {
	t.Parallel()
	const prelude = `enum Packet:
    case bytes([]u8)
    case empty
enum Pair:
    case two([]u8, []u8)
    case none_
func sink(xs: consume []u8) -> Int uses mem:
    return xs.len - 16
`
	for _, test := range []struct{ name, body, want string }{
		{"wildcard_payload_binding_keeps_parser_refusal", `func take(p: consume Pair) -> Int uses mem:
    match p:
    case Pair.two(a, _):
        return sink(a)
    case Pair.none_:
        return 0
func main() -> Int uses alloc, mem:
    let p: Pair = Pair.two(core.make_u8(16), core.make_u8(16))
    return take(p)
`, "enum payload pattern binding must be a named identifier"},
		{"consumed_two_leaf_root_return_refused", `func take(p: consume Pair) -> []u8 uses alloc, mem:
    match p:
    case Pair.two(a, b):
        return a
    case Pair.none_:
        return core.make_u8(0)
func main() -> Int uses alloc, mem:
    let p: Pair = Pair.two(core.make_u8(16), core.make_u8(16))
    let x: []u8 = take(p)
    return x.len - 16
`, "owned sum payload move requires independent leaf claims for 'p'"},
		{"index_after_drop", `func main() -> Int uses alloc, mem:
    let p: Packet = Packet.bytes(core.make_u8(16))
    match p:
    case Packet.bytes(x):
        drop(x)
        return x[0]
    case Packet.empty:
        return 1
`, "owned allocation 'x' is used after release"},
		{"move_after_drop", `func main() -> Int uses alloc, mem:
    let p: Packet = Packet.bytes(core.make_u8(16))
    match p:
    case Packet.bytes(x):
        drop(x)
        return sink(x)
    case Packet.empty:
        return 1
`, "owned allocation 'x' is used after release"},
		{"iflet_index_after_move", `func main() -> Int uses alloc, mem:
    let o: []u8? = core.make_u8(16)
    if let y = o:
        let n: Int = sink(y)
        return n + y[0]
    return 1
`, "owned allocation 'y' is used after release"},
		{"drop_twice", `func main() -> Int uses alloc, mem:
    let p: Packet = Packet.bytes(core.make_u8(16))
    match p:
    case Packet.bytes(x):
        drop(x)
        drop(x)
        return 0
    case Packet.empty:
        return 1
`, "owned allocation 'x' is released twice"},
		{"drop_in_loop", `func main() -> Int uses alloc, mem:
    let p: Packet = Packet.bytes(core.make_u8(16))
    var i: Int = 0
    while i < 2:
        match p:
        case Packet.bytes(x):
            drop(x)
        case Packet.empty:
            i = i + 1
        i = i + 1
    return 0
`, "owned allocation 'x' is released twice"},
		{"scrutinee_dropped_after_move", `func main() -> Int uses alloc, mem:
    let p: Pair = Pair.two(core.make_u8(4), core.make_u8(4))
    match p:
    case Pair.two(a, b):
        drop(a)
        drop(p)
        return 0
    case Pair.none_:
        return 1
`, "cannot use consumed value 'p.$case0.payload0'"},
		{"rematch_after_arm_move", `func main() -> Int uses alloc, mem:
    let p: Packet = Packet.bytes(core.make_u8(16))
    var k: Int = 0
    match p:
    case Packet.bytes(x):
        drop(x)
    case Packet.empty:
        k = 1
    match p:
    case Packet.bytes(y):
        return y.len
    case Packet.empty:
        return 1
`, "may have been consumed after ownership join"},
		{"arm_move_falls_through", `func main() -> Int uses alloc, mem:
    let p: Packet = Packet.bytes(core.make_u8(16))
    var k: Int = 0
    match p:
    case Packet.bytes(x):
        drop(x)
    case Packet.empty:
        k = 1
    return k
`, "is not released on every path"},
		{"called_same_payload_read_after_drop", `func choose(which: Int) -> Pair uses alloc, mem:
    if which == 7:
        return Pair.none_
    return Pair.two(core.make_u8(4), core.make_u8(4))
func main() -> Int uses alloc, mem:
    let p: Pair = choose(1)
    match p:
    case Pair.two(a, b):
        drop(a)
        return a.len - 4
    case Pair.none_:
        return 1
`, "cannot use consumed value 'a.len'"},
		{"borrowed_scrutinee_drop", `func look(p: Packet) -> Int uses alloc, mem:
    match p:
    case Packet.bytes(x):
        drop(x)
        return 0
    case Packet.empty:
        return 1
func main() -> Int uses alloc, mem:
    let p: Packet = Packet.bytes(core.make_u8(16))
    return look(p)
`, "drop requires owned allocation authority, got '[]u8'"},
		{"borrowed_scrutinee_move", `func look(p: Packet) -> Int uses alloc, mem:
    match p:
    case Packet.bytes(x):
        return sink(x)
    case Packet.empty:
        return 1
func main() -> Int uses alloc, mem:
    let p: Packet = Packet.bytes(core.make_u8(16))
    return look(p)
`, "consume parameter of 'sink' requires owned allocation authority for 'x'"},
		{"borrowed_optional_iflet_drop", `func look(o: []u8?) -> Int uses alloc, mem:
    if let y = o:
        drop(y)
        return 0
    return 1
func main() -> Int uses alloc, mem:
    let o: []u8? = core.make_u8(16)
    return look(o)
`, "drop requires owned allocation authority, got '[]u8'"},
	} {
		t.Run(test.name, func(t *testing.T) {
			_, err := buildBlockLocalSource(t, test.name, prelude+test.body)
			if err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("build error = %v, want %q", err, test.want)
			}
			for _, internal := range []string{"plir verifier:", "lacks semantic quarantine"} {
				if strings.Contains(err.Error(), internal) {
					t.Fatalf("refusal reached an internal compiler error: %v", err)
				}
			}
		})
	}
}

// The legacy lane has no sum release lifecycle: its binders keep refusing
// the move or drop with the wording they always had.
func TestSumPayloadMoveOutStaysRefusedOnLegacyLaneV1(t *testing.T) {
	t.Parallel()
	for _, test := range sumPayloadMoveOutHeapShapesV1[:3] {
		want := map[string]string{
			"L01_match_payload_drop":             "drop requires owned allocation authority, got '[]u8'",
			"L03_iflet_move_to_consume":          "requires owned allocation authority for 'y'",
			"L30_enum_two_payloads_partial_move": "requires owned allocation authority for 'a'",
		}[test.name]
		t.Run(test.name, func(t *testing.T) {
			source := sumPayloadMoveOutPreludeV1 + test.step + sumPayloadMoveOutLoopV1
			_, err := buildConditionalConsumeJoinSourceV1(t, test.name, source,
				compiler.BuildOptions{Jobs: 1, MemoryRuntimePolicy: compiler.MemoryRuntimeLegacy})
			if err == nil || !strings.Contains(err.Error(), want) {
				t.Fatalf("legacy-lane build error = %v, want %q", err, want)
			}
		})
	}
}
