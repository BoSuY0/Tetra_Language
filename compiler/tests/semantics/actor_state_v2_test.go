package compiler_test

import (
	"slices"
	"strings"
	"testing"

	compiler "tetra_language/compiler"
	"tetra_language/compiler/internal/actorsrt"
	"tetra_language/compiler/internal/callabi"
	"tetra_language/compiler/internal/releasecontract"
	"tetra_language/compiler/internal/semantics"
	"tetra_language/compiler/internal/t4iface"
	"tetra_language/compiler/internal/testkit"
)

func TestActorStateV2BuildsFrozenAggregateDescriptorRegistryAndInitializer(t *testing.T) {
	t.Parallel()
	prog, err := compiler.Parse([]byte(`
struct Pair:
    first: Int
    second: Bool

actor Worker:
    var pair: Pair = Pair(first: 7, second: true)
    func run() -> Int:
        pair = Pair(first: 9, second: false)
        return pair.first

func main() -> Int
uses actors:
    let _peer: actor = core.spawn("Worker.run")
    return 0
`))
	if err != nil {
		t.Fatal(err)
	}
	checked, err := compiler.Check(prog)
	if err != nil {
		t.Fatal(err)
	}
	if checked.ActorSendableRegistry.Schema != semantics.ActorSendableRegistrySchemaV1 ||
		checked.ActorSendableRegistry.Digest == "" ||
		checked.ActorSendableRegistry.ReleasePoolDigest == "" {
		t.Fatalf("Actor Sendable registry = %#v", checked.ActorSendableRegistry)
	}
	plirProgram, err := compiler.BuildPLIR(checked)
	if err != nil {
		t.Fatal(err)
	}
	if plirProgram.ActorSendableRegistry.Digest != checked.ActorSendableRegistry.Digest ||
		plirProgram.ActorSendableRegistry.ReleasePoolDigest !=
			plirProgram.ReleaseDescriptorPool.Digest {
		t.Fatalf("PLIR Actor Sendable registry = %#v", plirProgram.ActorSendableRegistry)
	}
	var found bool
	for _, fn := range checked.Funcs {
		if fn.Name != "Worker.run" {
			continue
		}
		found = true
		descriptor := fn.ActorStateDescriptor
		if descriptor == nil || descriptor.Bytes != 16 || descriptor.Alignment != 8 ||
			descriptor.SendableRegistryDigest != checked.ActorSendableRegistry.Digest ||
			descriptor.ReleasePoolDigest != checked.ActorSendableRegistry.ReleasePoolDigest ||
			!slices.Equal(descriptor.DropOrder, []string{"pair"}) ||
			len(descriptor.Fields) != 1 || descriptor.Fields[0].Slots != 2 {
			t.Fatalf("Actor state descriptor = %#v", descriptor)
		}
		field := fn.ActorState["pair"]
		if !slices.Equal(field.InitSlots, []int32{7, 1}) {
			t.Fatalf("Actor aggregate initializer = %#v", field)
		}
		contract, err := semantics.ProjectFunctionContractV1(fn.Name, checked.FuncSigs[fn.Name])
		if err != nil {
			t.Fatal(err)
		}
		if contract.ActorTask == nil || contract.ActorTask.StateDescriptor == nil ||
			contract.ActorTask.StateDescriptor.Digest != descriptor.Digest ||
			contract.ActorTask.StateDescriptor.SendableRegistryDigest !=
				checked.ActorSendableRegistry.Digest {
			t.Fatalf("T4 Actor state contract = %#v", contract.ActorTask)
		}
		pool, err := releasecontract.FinalizeReleaseDescriptorPoolV1(
			checked.ReleaseDescriptors,
		)
		if err != nil {
			t.Fatal(err)
		}
		runtimeDescriptor, err := actorsrt.NewActorStateRuntimeDescriptorV2(
			actorsrt.ActorStateRuntimeDescriptorInputV2{
				StateContract: *descriptor,
				Registry:      checked.ActorSendableRegistry,
				ReleasePool:   pool,
			},
		)
		if err != nil {
			t.Fatal(err)
		}
		if runtimeDescriptor.StateContract.Digest != descriptor.Digest ||
			runtimeDescriptor.StateContract.SendableRegistryDigest !=
				checked.ActorSendableRegistry.Digest ||
			runtimeDescriptor.StateContract.ReleasePoolDigest != pool.Digest ||
			len(runtimeDescriptor.DropFields) != len(descriptor.Fields) ||
			runtimeDescriptor.DropFields[0].TypeDigest != descriptor.Fields[0].TypeDigest {
			t.Fatalf("runtime Actor state descriptor = %#v", runtimeDescriptor)
		}
		requiresMemDomain := slices.Contains(contract.Effects, "mem")
		logicalCallABI := ""
		if requiresMemDomain {
			logicalCallABI, err = callabi.DeriveLogicalCallABIDigestV3(
				callabi.LogicalCallABIRequestV3{
					FunctionContractDigest: contract.Digest,
					RequiresMemDomain:      true,
				},
			)
			if err != nil {
				t.Fatal(err)
			}
		}
		block, err := t4iface.EncodeInterfaceContractBlock(
			t4iface.InterfaceFunctionContractsV1{
				Schema:                t4iface.InterfaceContractsSchemaV6,
				Module:                "actor_state_test",
				ReleaseABI:            checked.ReleaseABI,
				OwnerTokenABI:         callabi.OwnerTokenABIContractSchemaV1,
				MemoryCallABI:         callabi.MemoryCallABIContractDigestV3,
				ReleaseDescriptorPool: &pool,
				Functions: []t4iface.InterfaceFunctionContractV1{{
					Name:                 contract.Name,
					Digest:               contract.Digest,
					RequiresMemDomain:    requiresMemDomain,
					LogicalCallABIDigest: logicalCallABI,
					Contract:             contract,
				}},
			},
		)
		if err != nil {
			t.Fatal(err)
		}
		decoded, err := t4iface.DecodeInterfaceContractBlock(block)
		if err != nil {
			t.Fatal(err)
		}
		state := decoded.Functions[0].Contract.ActorTask.StateDescriptor
		if state == nil || state.Digest != descriptor.Digest ||
			state.SendableRegistryDigest != checked.ActorSendableRegistry.Digest {
			t.Fatalf("decoded T4 Actor state descriptor = %#v", state)
		}
	}
	if !found {
		t.Fatal("missing Worker.run")
	}
}

func TestActorStateV2BuildsEnumAndOptionalState(t *testing.T) {
	t.Parallel()
	prog, err := compiler.Parse([]byte(`
enum Mode:
    case idle
    case level(Int)

actor Worker:
    var mode: Mode = Mode.level(3)
    var maybe: Int? = none
    func run() -> Int:
        return 0

func main() -> Int
uses actors:
    let _peer: actor = core.spawn("Worker.run")
    return 0
`))
	if err != nil {
		t.Fatal(err)
	}
	checked, err := compiler.Check(prog)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := compiler.BuildPLIR(checked); err != nil {
		t.Fatal(err)
	}
	if _, err := compiler.Lower(checked); err != nil {
		t.Fatal(err)
	}

	var run *semantics.CheckedFunc
	for index := range checked.Funcs {
		if checked.Funcs[index].Name == "Worker.run" {
			run = &checked.Funcs[index]
			break
		}
	}
	if run == nil {
		t.Fatal("missing Worker.run")
	}
	if !slices.Equal(run.ActorState["mode"].InitSlots, []int32{1, 3}) ||
		!slices.Equal(run.ActorState["maybe"].InitSlots, []int32{0, 0}) {
		t.Fatalf("Actor composite initializers = %#v", run.ActorState)
	}
	if run.ActorStateDescriptor == nil || run.ActorStateDescriptor.Slots != 4 ||
		run.ActorStateDescriptor.Bytes != 32 {
		t.Fatalf("Actor composite descriptor = %#v", run.ActorStateDescriptor)
	}
	kinds := make(map[string]string, len(checked.ActorSendableRegistry.Types))
	for _, descriptor := range checked.ActorSendableRegistry.Types {
		kinds[descriptor.TypeName] = descriptor.Kind
	}
	if kinds["Mode"] != semantics.ActorSendableKindEnumV1 ||
		kinds["i32?"] != semantics.ActorSendableKindOptionalV1 ||
		kinds["i32"] != semantics.ActorSendableKindScalarV1 {
		t.Fatalf("Actor Sendable kinds = %#v", kinds)
	}
}

func TestActorStateV2RejectsForbiddenAndUnboundedShapesWithCanonicalPath(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name   string
		source string
		path   string
	}{
		{name: "pointer", path: "$.raw", source: `
actor Worker:
    var raw: ptr = 0
    func run() -> Int:
        return 0

func main() -> Int:
    return 0
`},
		{name: "legacy Actor reference", path: "$.peer", source: `
actor Worker:
    var peer: actor = 0
    func run() -> Int:
        return 0

func main() -> Int:
    return 0
`},
		{name: "typed Actor reference", path: "$.peer", source: `
enum Message:
    case ping

actor Worker:
    var peer: ActorRef<Message> = 0
    func run() -> Int:
        return 0

func main() -> Int:
    return 0
`},
		{name: "Task", path: "$.pending", source: `
enum TaskError:
    case failed

actor Worker:
    var pending: Task<TaskError> = 0
    func run() -> Int:
        return 0

func main() -> Int:
    return 0
`},
		{name: "capability", path: "$.memory", source: `
actor Worker:
    var memory: cap.mem = 0
    func run() -> Int:
        return 0

func main() -> Int:
    return 0
`},
		{name: "closure", path: "$.callback", source: `
actor Worker:
    var callback: fn() -> Int = one
    func run() -> Int:
        return 0

func one() -> Int:
    return 1

func main() -> Int:
    return 0
`},
		{name: "opaque", path: "$.instant", source: `
actor Worker:
    var instant: Instant = 0
    func run() -> Int:
        return 0

func main() -> Int:
    return 0
`},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			testkit.RequireCheckErrorContains(
				t,
				test.source,
				"E_ACTOR_SENDABLE_V1 at "+test.path,
			)
		})
	}

	program, err := compiler.Parse([]byte(`
struct Loop:
    next: Loop

actor Worker:
    var root: Loop = Loop(root: 0)
    func run() -> Int:
        return 0

func main() -> Int:
    return 0
`))
	if err == nil {
		_, err = compiler.Check(program)
	}
	if err == nil || (!strings.Contains(err.Error(), "recursive") &&
		!strings.Contains(err.Error(), "Loop")) {
		t.Fatalf("recursive Actor state parse diagnostic = %v", err)
	}
}
