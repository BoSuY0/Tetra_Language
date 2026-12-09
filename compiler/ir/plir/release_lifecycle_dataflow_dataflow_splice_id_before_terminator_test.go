package plir

import (
	"testing"
)

func dataflowSpliceIDBeforeTerminator(
	t *testing.T,
	fn Function,
	blockID string,
	id string,
) Function {
	t.Helper()
	blocks := make([]BasicBlock, 0, len(fn.Blocks))
	placed := false
	for _, block := range fn.Blocks {
		if block.ID != blockID || len(block.Ops) == 0 {
			blocks = append(blocks, block)
			continue
		}
		cut := len(block.Ops) - 1
		spliced := make([]string, 0, len(block.Ops)+1)
		spliced = append(spliced, block.Ops[:cut]...)
		spliced = append(spliced, id)
		spliced = append(spliced, block.Ops[cut:]...)
		block.Ops = spliced
		blocks = append(blocks, block)
		placed = true
	}
	if !placed {
		t.Fatalf("block %q has no operations to splice into", blockID)
	}
	fn.Blocks = blocks
	return fn
}

func dataflowSpliceOperationAfterBirth(
	t *testing.T,
	fn Function,
	kind OperationKind,
	id string,
) Function {
	t.Helper()
	birth := ""
	host := ""
	for _, op := range fn.Ops {
		if op.Kind != OpAllocIntent {
			continue
		}
		if birth != "" {
			t.Fatalf("fixture has more than one allocation")
		}
		birth = op.ID
		host = op.Block
	}
	if birth == "" || host == "" {
		t.Fatalf("fixture has no placed allocation")
	}
	blocks := make([]BasicBlock, 0, len(fn.Blocks))
	for _, block := range fn.Blocks {
		if block.ID != host {
			blocks = append(blocks, block)
			continue
		}
		spliced := make([]string, 0, len(block.Ops)+1)
		for _, opID := range block.Ops {
			spliced = append(spliced, opID)
			if opID == birth {
				spliced = append(spliced, id)
			}
		}
		block.Ops = spliced
		blocks = append(blocks, block)
	}
	fn.Blocks = blocks
	fn.Ops = append(
		append([]Operation(nil), fn.Ops...),
		Operation{ID: id, Kind: kind, Block: host},
	)
	return fn
}

func dataflowTakeHandOff(
	t *testing.T,
	fn Function,
	bindingID string,
) (Function, ReleaseUseV1, string) {
	t.Helper()
	taken := ReleaseUseV1{}
	host := ""
	ops := make([]Operation, 0, len(fn.Ops))
	for _, op := range fn.Ops {
		kept := make([]ReleaseUseV1, 0, len(op.ReleaseUses))
		for _, use := range op.ReleaseUses {
			if use.Role == ReleaseUseTransfer && use.BindingID == bindingID {
				taken = use
				host = op.Block
				continue
			}
			kept = append(kept, use)
		}
		op.ReleaseUses = kept
		ops = append(ops, op)
	}
	if host == "" {
		t.Fatal("fixture has no hand-off")
	}
	fn.Ops = ops
	return fn, taken, host
}

func dataflowCleanupOnlyAggregateElementLoad(t *testing.T, fn Function) int {
	t.Helper()
	for index, op := range fn.Ops {
		if op.Kind == OpIndexLoad && len(op.Inputs) == 2 &&
			op.Inputs[0] == "window.bytes" {
			return index
		}
	}
	t.Fatal("no element load through the struct field")
	return 0
}

const dataflowCleanupOnlyAggregateProgram = `
struct Window:
    bytes: []u8

func main() -> Int
uses alloc, mem:
    var raw: []u8 = core.make_u8(4)
    var i: Int = 0
    while i < 4:
        raw[i] = i + 9
        i = i + 1
    let window: Window = Window(bytes: raw)
    var total: Int = 0
    var j: Int = 0
    while j < 4:
        total = total + window.bytes[j]
        j = j + 1
    if total == 42:
        return 0
    return total
`

const dataflowCleanupOnlyBranchProgram = `
func main() -> Int
uses alloc, mem:
    var flag: Bool = true
    var xs: []u8 = core.make_u8(4)
    xs[0] = 7
    var total: Int = 0
    if flag:
        total = total + xs[0]
    return total - 7
`

const dataflowCleanupOnlyCallProgram = `
func total_of(xs: []u8) -> Int:
    return xs[0] + xs[1]

func main() -> Int
uses alloc, mem:
    var flag: Bool = true
    var xs: []u8 = core.make_u8(4)
    xs[0] = 7
    xs[1] = 7
    var total: Int = 0
    if flag:
        total = total_of(xs)
    return total - 14
`

const dataflowCleanupOnlyCarrierProgram = `
struct Box:
    value: []u8

func wrap(value: []u8) -> Box:
    return Box(value: value)

func main() -> Int
uses alloc, mem:
    var xs: []u8 = core.make_u8(4)
    xs[0] = 7
    let box: Box = wrap(xs)
    let maybe: Box? = box
    if let returned = maybe:
        if returned.value[0] == 7:
            return 0
        return 1
    return 99
`

const dataflowCleanupOnlyEarlyExitProgram = `
func main() -> Int
uses alloc, mem:
    var flag: Bool = false
    if flag:
        return 1
    var xs: []u8 = core.make_u8(4)
    xs[0] = 7
    return xs[0] - 7
`

const dataflowCleanupOnlyEnumProgram = `
enum Buffer:
    case bytes([]u8)
    case empty

func main() -> Int
uses alloc, mem:
    var xs: []u8 = core.make_u8(4)
    xs[0] = 7
    xs[1] = 7
    let box: Buffer = Buffer.bytes(xs)
    match box:
    case Buffer.bytes(payload):
        return payload[0] + payload[1] - 14
    case Buffer.empty:
        return 99
`

func dataflowCleanupOnlyFunction(t *testing.T, source string) Function {
	t.Helper()
	return findFunction(t, dataflowBlockLocalProgram(t, source), "main")
}

const dataflowCleanupOnlyIteratedProgram = `
func main() -> Int
uses alloc, mem:
    var xs: []u8 = core.make_u8(4)
    xs[0] = 7
    var total: Int = 0
    for v in xs:
        total = total + v
    return total - 7
`

func dataflowCleanupOnlyOptionalPayloadLoad(t *testing.T, fn Function) int {
	t.Helper()
	for index, op := range fn.Ops {
		if op.Kind == OpIndexLoad && len(op.Inputs) == 2 &&
			op.Inputs[0] == "payload" {
			return index
		}
	}
	t.Fatal("no element load through the payload binding")
	return 0
}

const dataflowCleanupOnlyOptionalProgram = `
struct Buffer:
    bytes: []u8?

func main() -> Int
uses alloc, mem:
    var raw: []u8 = core.make_u8(3)
    raw[0] = 10
    raw[1] = 11
    raw[2] = 21
    let box: Buffer = Buffer(bytes: raw)
    if let payload = box.bytes:
        let total: Int = payload[0] + payload[1] + payload[2]
        if total == 42:
            return 0
        return total
    return 99
`

func dataflowCleanupOnlyOptionalUnwrapGuard(t *testing.T, fn Function) int {
	t.Helper()
	for index, op := range fn.Ops {
		if op.Kind == OpGuard && len(op.Inputs) == 1 &&
			op.Inputs[0] == "box.bytes" {
			return index
		}
	}
	t.Fatal("no unwrap guard over the optional field")
	return 0
}

const dataflowCleanupOnlyTwoExitProgram = `
func main() -> Int
uses alloc, mem:
    var flag: Bool = true
    var xs: []u8 = core.make_u8(4)
    xs[0] = 7
    if flag:
        return xs[0] - 7
    return 1
`

func dataflowQuoted(value string) string {
	return "\"" + value + "\""
}

func canonicalLoopOwnerProbeV1(
	typeName string,
	beforeProduce []Operation,
	betweenProduceAndDrop []Operation,
	afterDrop []Operation,
	headerExtras []Operation,
) Function {
	const ownerValue = "alloc_intent:a"
	produce := Operation{
		ID:      "op_produce",
		Kind:    OpAllocIntent,
		Outputs: []string{ownerValue},
		ReleaseUses: []ReleaseUseV1{{
			Role:      ReleaseUseProduce,
			BindingID: "binding:probe:owner",
		}},
	}
	drop := Operation{
		ID:     "op_drop",
		Kind:   OpRelease,
		Inputs: []string{"a"},
		ReleaseUses: []ReleaseUseV1{{
			Role:      ReleaseUseDrop,
			BindingID: "binding:probe:owner",
		}},
	}
	bodyOps := make([]Operation, 0, 8)
	bodyOps = append(bodyOps, beforeProduce...)
	bodyOps = append(bodyOps, produce)
	bodyOps = append(bodyOps, betweenProduceAndDrop...)
	bodyOps = append(bodyOps, drop)
	bodyOps = append(bodyOps, afterDrop...)

	headerOps := make([]Operation, 0, 2)
	headerOps = append(headerOps, Operation{
		ID:     "op_guard",
		Kind:   OpGuard,
		Inputs: []string{"index < 4"},
	})
	headerOps = append(headerOps, headerExtras...)

	groups := []struct {
		block string
		ops   []Operation
	}{
		{block: "entry", ops: []Operation{{
			ID:      "op_entry",
			Kind:    OpAssign,
			Inputs:  []string{"0"},
			Outputs: []string{"index"},
		}}},
		{block: "header", ops: headerOps},
		{block: "body", ops: bodyOps},
		{block: "after", ops: []Operation{{
			ID:     "op_return",
			Kind:   OpReturn,
			Inputs: []string{"index - 4"},
		}}},
	}
	ops := make([]Operation, 0, 16)
	blockOps := map[string][]string{}
	for _, group := range groups {
		for _, op := range group.ops {
			op.Block = group.block
			blockOps[group.block] = append(blockOps[group.block], op.ID)
			ops = append(ops, op)
		}
	}
	return Function{
		Name: "probe",
		Blocks: []BasicBlock{
			{
				ID:    "entry",
				Kind:  "entry",
				Entry: true,
				Succs: []string{"header"},
				Ops:   blockOps["entry"],
			},
			{
				ID:    "header",
				Kind:  "while_header",
				Preds: []string{"entry", "body"},
				Succs: []string{"body", "after"},
				Ops:   blockOps["header"],
			},
			{
				ID:    "body",
				Kind:  "while_body",
				Preds: []string{"header"},
				Succs: []string{"header"},
				Ops:   blockOps["body"],
			},
			{
				ID:    "after",
				Kind:  "while_after",
				Preds: []string{"header"},
				Ops:   blockOps["after"],
			},
		},
		Ops:    ops,
		Values: []Value{{ID: ownerValue, Kind: ValueAllocIntent}},
		ReleaseBindings: []ReleaseBindingV1{{
			ID:       "binding:probe:owner",
			ValueID:  ownerValue,
			BirthID:  "op_produce:output:0",
			TypeName: typeName,
		}},
	}
}

func canonicalLoopProbeOpV1(
	id string,
	kind OperationKind,
	inputs []string,
	outputs []string,
) Operation {
	return Operation{ID: id, Kind: kind, Inputs: inputs, Outputs: outputs}
}

// The other end of the aggregate escape. A frame adopts a struct a callee
// allocated, then hands the whole struct to a frame that consumes it, and the
// claim has to travel with it exactly once.
//
// Both halves had to learn the same thing: the claim is not on the struct, it
// is on the one owned field inside it. The caller bound `box.bytes`, so that
// is the value it hands over; the callee is given `box`, so that is where it
// has to look for what it now owes. A frame that got either half wrong would
// leak the allocation or free it twice, and the lane has no third answer.

// aggregateConsumeSinkProgramV1 is probe i1 of the twenty-seventh slice, which
// builds and exits zero on both lanes.
const aggregateConsumeSinkProgramV1 = `
struct Box:
    bytes: []u8

func make_box() -> Box
uses alloc, mem:
    var raw: []u8 = core.make_u8(2)
    raw[0] = 42
    return Box(bytes: raw)

func sink(box: consume Box) -> Int
uses mem:
    return box.bytes[0]

func main() -> Int
uses alloc, mem:
    var box: Box = make_box()
    return sink(box) - 42
`

// The caller's half. The claim it adopted under the field path is spent by the
// call, and the verifier reads a `consume` use only on an operation that names
// the value among its inputs -- so the field has to travel beside the
// aggregate the call was written with.
func checkPriorAggregateConsumeSinkCallerHandsOverTheFieldClaim(t *testing.T) {
	fn := cleanupFindFunction(
		t,
		cleanupPlanProgram(t, aggregateConsumeSinkProgramV1),
		"main",
	)
	adopted := valueID(ValueLocal, "box.bytes")
	binding, ok := escapeBindingForValue(fn, adopted)
	if !ok {
		t.Fatalf("caller adopts no claim: %#v", fn.ReleaseBindings)
	}
	for _, op := range fn.Ops {
		for _, use := range op.ReleaseUses {
			if use.BindingID != binding.ID ||
				use.Role != ReleaseUseConsume {
				continue
			}
			if op.Kind != OpCall {
				t.Fatalf("consume sits on %s, a %v", op.ID, op.Kind)
			}
			if !escapeOpHasInput(op, adopted) {
				t.Fatalf("hand-off on %s does not carry %q: %v",
					op.ID, adopted, op.Inputs)
			}
			return
		}
	}
	t.Fatalf("caller never hands over %q: %#v", adopted, fn.ReleaseBindings)
}

// Two claimants on one allocation is a double free. The frame that handed the
// struct over must keep nothing for it, which is what retiring the binding at
// the call means: the caller's own exit releases nothing.
func checkPriorAggregateConsumeSinkCallerKeepsNothingAfterTheHandOff(t *testing.T) {
	fn := cleanupFindFunction(
		t,
		cleanupPlanProgram(t, aggregateConsumeSinkProgramV1),
		"main",
	)
	// The frame did hold a claim -- an empty plan on a frame that never had
	// one would prove nothing.
	if len(fn.ReleaseBindings) != 1 {
		t.Fatalf("caller bindings = %#v, want exactly the adopted claim",
			fn.ReleaseBindings)
	}
	for _, action := range fn.CleanupPlan {
		if action.OwnerPath == "box.bytes" || action.OwnerPath == "box" {
			t.Fatalf("caller still releases %q after handing it over: %#v",
				action.OwnerPath, fn.CleanupPlan)
		}
	}
}

// The callee's half. The parameter is a struct, and a struct is not an owned
// allocation slice -- so a binding left on the parameter itself has no
// storage the release lowering can free. The binding has to sit on the field,
// and the frame's exits have to retire it under that same name or the
// allocation the caller gave away is never freed by anyone.
func checkPriorAggregateConsumeSinkCalleeBindsAndReleasesTheField(t *testing.T) {
	fn := cleanupFindFunction(
		t,
		cleanupPlanProgram(t, aggregateConsumeSinkProgramV1),
		"sink",
	)
	field := valueID(ValueParam, "box.bytes")
	binding, ok := escapeBindingForValue(fn, field)
	if !ok {
		t.Fatalf("sink binds no claim on the field: %#v", fn.ReleaseBindings)
	}
	if binding.TypeName != "[]u8" {
		t.Fatalf("binding type = %q, want the field's slice type",
			binding.TypeName)
	}
	if want := "entry:param:box.bytes"; binding.BirthID != want {
		t.Fatalf("birth = %q, want %q", binding.BirthID, want)
	}
	for _, action := range fn.CleanupPlan {
		if action.OwnerPath == "box.bytes" {
			return
		}
	}
	t.Fatalf("sink never releases the field it was handed: %#v",
		fn.CleanupPlan)
}

// An allocation born in a frame, packed into a struct and returned inside it
// is the one transfer neither half of the release machinery could describe.
// The producer's plan released it at the very return that carried it out --
// `exprPath` answers with one path and a struct literal has none, so the
// transfer path reached `emitCleanupEdge` empty -- and the caller adopted
// nothing, because a call result was only ever bound whole.
//
// These tests pin both halves against the same program. The producer must
// keep no release for what it hands back and must say so at its exit; the
// caller must take the claim under the field it landed in and carry it to
// its own exit. Either half alone is a defect with a measured signature: a
// segmentation fault without the first, MEMRT2011 without the second.

// aggregateEscapeProgramV1 is probe e1 of the twenty-fifth slice, which
// builds and exits zero on both lanes.
const aggregateEscapeProgramV1 = `
struct Box:
    bytes: []u8

func make_box() -> Box
uses alloc, mem:
    var raw: []u8 = core.make_u8(2)
    raw[0] = 42
    return Box(bytes: raw)

func main() -> Int
uses alloc, mem:
    var box: Box = make_box()
    return box.bytes[0] - 42
`

func checkPriorAggregateEscapeProducerKeepsNoReleaseForWhatItHandsBack(t *testing.T) {
	fn := cleanupFindFunction(
		t,
		cleanupPlanProgram(t, aggregateEscapeProgramV1),
		"make_box",
	)
	// The frame does hold a claim -- an empty plan on a frame that never
	// had one would prove nothing -- and the plan retires all of it.
	if len(fn.ReleaseBindings) != 1 {
		t.Fatalf("producer bindings = %#v, want exactly the allocation",
			fn.ReleaseBindings)
	}
	if len(fn.CleanupPlan) != 0 {
		t.Fatalf("producer releases what it returns: %#v", fn.CleanupPlan)
	}
}

// Two claimants on one allocation is a double free, so a call that only
// passes an allocation through must not mint a second claim on the way out.
// The caller keeps the one it was already holding, under the name it
// allocated into, and the aggregate it gets back carries nothing of its own.
func checkPriorAggregateEscapePassThroughCallMintsNoSecondClaim(t *testing.T) {
	fn := cleanupFindFunction(t, cleanupPlanProgram(t, `
struct Box:
    bytes: []u8

func wrap(xs: []u8) -> Box
uses mem:
    return Box(bytes: xs)

func main() -> Int
uses alloc, mem:
    var raw: []u8 = core.make_u8(2)
    raw[0] = 42
    let box: Box = wrap(raw)
    return box.bytes[0] - 42
`), "main")
	if len(fn.ReleaseBindings) != 1 {
		t.Fatalf("caller bindings = %#v, want exactly the allocation",
			fn.ReleaseBindings)
	}
	if got := fn.ReleaseBindings[0].ValueID; got != valueID(ValueAllocIntent, "raw") {
		t.Fatalf("claim sits on %q, want the allocation it made", got)
	}
	for _, op := range fn.Ops {
		if op.Kind == OpCall && len(op.Outputs) > 1 {
			t.Fatalf("pass-through call %s adopts %v", op.ID, op.Outputs)
		}
	}
}

// A binding born in a frame needs a terminal use, and the exit that carries
// the allocation out is where the producer's ends. `transfer` is only a valid
// role on an operation that carries the bound value among its inputs, so the
// exit has to name the value as well as the use.
func checkPriorAggregateEscapeExitTransfersTheBindingItCarries(t *testing.T) {
	fn := cleanupFindFunction(
		t,
		cleanupPlanProgram(t, aggregateEscapeProgramV1),
		"make_box",
	)
	binding, ok := escapeBindingForValue(fn, valueID(ValueLocal, "raw"))
	if !ok {
		binding, ok = escapeBindingForValue(fn, valueID(ValueAllocIntent, "raw"))
	}
	if !ok {
		t.Fatalf("no release binding for the allocation: %#v",
			fn.ReleaseBindings)
	}
	for _, op := range fn.Ops {
		for _, use := range op.ReleaseUses {
			if use.BindingID != binding.ID ||
				use.Role != ReleaseUseTransfer {
				continue
			}
			if !escapeOpHasInput(op, binding.ValueID) {
				t.Fatalf("transfer on %s does not carry %q: %v",
					op.ID, binding.ValueID, op.Inputs)
			}
			return
		}
	}
	t.Fatalf("no transfer use for %q at any exit", binding.ID)
}

// The caller's half. A call returning an aggregate grows a second output
// standing for the field the allocation landed in, and the binding born on
// it is what the caller's own exit retires. Without it the frame holds no
// claim at all and the program leaks whatever the callee handed over.
func checkPriorAggregateEscapeCallerAdoptsTheFieldClaim(t *testing.T) {
	fn := cleanupFindFunction(
		t,
		cleanupPlanProgram(t, aggregateEscapeProgramV1),
		"main",
	)
	adopted := valueID(ValueLocal, "box.bytes")
	binding, ok := escapeBindingForValue(fn, adopted)
	if !ok {
		t.Fatalf("caller adopts no claim: %#v", fn.ReleaseBindings)
	}
	var call Operation
	for _, op := range fn.Ops {
		if op.Kind == OpCall && escapeOpHasOutput(op, adopted) {
			call = op
		}
	}
	if call.ID == "" {
		t.Fatalf("no call produces %q", adopted)
	}
	if len(call.Outputs) != 2 || call.Outputs[1] != adopted {
		t.Fatalf("call outputs = %v, want the result and %q",
			call.Outputs, adopted)
	}
	// The birth has to name the ordinal the value actually sits at, which
	// is what the verifier reads to tell a real birth from a claim the
	// frame invented for itself.
	want := call.ID + ":output:1"
	if binding.BirthID != want {
		t.Fatalf("birth = %q, want %q", binding.BirthID, want)
	}
	found := false
	for _, action := range fn.CleanupPlan {
		if action.OwnerPath == adoptedOwnerPathV1 {
			found = true
		}
	}
	if !found {
		t.Fatalf("caller never releases %q: %#v",
			adoptedOwnerPathV1, fn.CleanupPlan)
	}
}

// adoptedOwnerPathV1 is the field path the claim is adopted under: the local
// the call result was bound to, then the owned field of the aggregate.
const adoptedOwnerPathV1 = "box.bytes"

func escapeBindingForValue(
	fn Function,
	valueID string,
) (ReleaseBindingV1, bool) {
	for _, binding := range fn.ReleaseBindings {
		if binding.ValueID == valueID {
			return binding, true
		}
	}
	return ReleaseBindingV1{}, false
}

// escapeOpHasInput asks the question the verifier asks: an operation names
// a value either by its identifier or by the path it was written with.
func escapeOpHasInput(op Operation, bindingValue string) bool {
	for _, input := range op.Inputs {
		if releaseOperationValueMatches(bindingValue, input) {
			return true
		}
	}
	return false
}

func escapeOpHasOutput(op Operation, valueID string) bool {
	for _, output := range op.Outputs {
		if output == valueID {
			return true
		}
	}
	return false
}

func TestAggregatePLIRRegressionShapesV1(t *testing.T) {
	for _, test := range []struct {
		name string
		run  func(*testing.T)
	}{
		{
			name: "AggregateConsumeSinkCallerHandsOverTheFieldClaim",
			run:  checkPriorAggregateConsumeSinkCallerHandsOverTheFieldClaim,
		},
		{
			name: "AggregateConsumeSinkCallerKeepsNothingAfterTheHandOff",
			run:  checkPriorAggregateConsumeSinkCallerKeepsNothingAfterTheHandOff,
		},
		{
			name: "AggregateConsumeSinkCalleeBindsAndReleasesTheField",
			run:  checkPriorAggregateConsumeSinkCalleeBindsAndReleasesTheField,
		},
		{
			name: "AggregateEscapeProducerKeepsNoReleaseForWhatItHandsBack",
			run:  checkPriorAggregateEscapeProducerKeepsNoReleaseForWhatItHandsBack,
		},
		{
			name: "AggregateEscapePassThroughCallMintsNoSecondClaim",
			run:  checkPriorAggregateEscapePassThroughCallMintsNoSecondClaim,
		},
		{
			name: "AggregateEscapeExitTransfersTheBindingItCarries",
			run:  checkPriorAggregateEscapeExitTransfersTheBindingItCarries,
		},
		{
			name: "AggregateEscapeCallerAdoptsTheFieldClaim",
			run:  checkPriorAggregateEscapeCallerAdoptsTheFieldClaim,
		},
	} {
		t.Run(test.name, test.run)
	}
}
