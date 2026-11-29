package semantics

import (
	"strings"
	"testing"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/module"
)

const enumFieldPreludeV13 = `enum Packet:
    case bytes([]u8)
    case empty
struct Outer:
    packet: Packet
    marks: []i32
`

const enumFieldMainV13 = `func main() -> Int:
    return 0
`

func checkEnumFieldTransferV13(t *testing.T, src string, explicit bool) *CheckedProgram {
	t.Helper()
	file, err := frontend.ParseFile([]byte(src), "enum_field_v13.tetra")
	if err != nil {
		t.Fatal(err)
	}
	checked, err := CheckWorldOpt(&module.World{
		EntryModule: file.Module, Files: []*frontend.FileAST{file},
		ByModule: map[string]*frontend.FileAST{file.Module: file},
	}, CheckOptions{RequireMain: true, CanonicalAggregateReleaseV1: true,
		ExplicitMemoryRuntimeV2: explicit})
	if err != nil {
		t.Fatal(err)
	}
	return checked
}

func checkedFuncV13(t *testing.T, checked *CheckedProgram, name string) CheckedFunc {
	t.Helper()
	for _, fn := range checked.Funcs {
		if fn.Name == name {
			return fn
		}
	}
	t.Fatalf("missing checked function %q", name)
	return CheckedFunc{}
}

func TestEnumInoutAggregateTransferV13InoutWritebackProof(t *testing.T) {
	src := enumFieldPreludeV13 + `func replace(value: inout Packet) -> Int uses alloc, mem:
    value = Packet.bytes(core.make_u8(32))
    return 0
func step(i: Int) -> Int uses alloc, mem:
    var value: Packet = Packet.bytes(core.make_u8(64))
    return replace(value)
` + enumFieldMainV13
	checked := checkEnumFieldTransferV13(t, src, true)
	if !InoutGuardedEnumWritebackV13(checked, "replace", 0) {
		t.Fatal("replace was not proved as a v13 inout writeback callee")
	}
	index, proved := CheckedInoutGuardedEnumWritebackV13(
		checkedFuncV13(t, checked, "replace"), checked.FuncSigs, checked.Types,
	)
	if !proved || index != 0 {
		t.Fatalf("checked writeback = %d, %v", index, proved)
	}
	ref := checked.FuncSigs["replace"].ParamReleaseDescriptors
	if len(ref) != 1 || ref[0] == nil || ref[0].DescriptorID == "" {
		t.Fatalf("inout enum parameter has no release root: %v", ref)
	}
	if !EnumFieldTransferCallerV13(checked, "step") {
		t.Fatal("step was not proved as a v13 caller")
	}
	if !GuardedOwnedSliceEnumV13("Packet", checked.Types) ||
		GuardedOwnedSliceEnumV13("Outer", checked.Types) {
		t.Fatal("guarded enum classification is wrong")
	}
}

func TestEnumInoutAggregateTransferV13InoutWritebackRefusals(t *testing.T) {
	cases := map[string]string{
		// The empty case leaves the caller's lent leaf without an owner.
		"empty case": `func replace(value: inout Packet) -> Int uses alloc, mem:
    value = Packet.empty
    value = Packet.bytes(core.make_u8(32))
    return 0
`,
		// A replacement read from another owner is not a fresh birth.
		"aliased payload": `func replace(value: inout Packet, other: []u8) -> Int uses alloc, mem:
    value = Packet.bytes(other)
    return 0
`,
		// Control flow keeps the aggregate-transfer quarantine.
		"branch": `func replace(value: inout Packet, flag: Bool) -> Int uses alloc, mem:
    if flag:
        value = Packet.bytes(core.make_u8(32))
    return 0
`,
	}
	for name, body := range cases {
		t.Run(name, func(t *testing.T) {
			src := enumFieldPreludeV13 + body + enumFieldMainV13
			file, err := frontend.ParseFile([]byte(src), "enum_field_v13.tetra")
			if err != nil {
				t.Fatal(err)
			}
			checked, err := CheckWorldOpt(&module.World{
				EntryModule: file.Module, Files: []*frontend.FileAST{file},
				ByModule: map[string]*frontend.FileAST{file.Module: file},
			}, CheckOptions{RequireMain: true, CanonicalAggregateReleaseV1: true,
				ExplicitMemoryRuntimeV2: true})
			if err != nil {
				// A checker refusal is as good as a missing proof.
				return
			}
			if InoutGuardedEnumWritebackV13(checked, "replace", 0) {
				t.Fatal("refused shape was proved as a v13 inout writeback callee")
			}
		})
	}
}

func TestEnumInoutAggregateTransferV13ConsumeProof(t *testing.T) {
	src := enumFieldPreludeV13 + `func measure(value: consume Outer) -> Int:
    return value.marks.len
func step(i: Int) -> Int uses alloc, mem:
    let packet: Packet = Packet.bytes(core.make_u8(32))
    let value: Outer = Outer(packet: packet, marks: core.make_i32(4))
    return measure(value) - 4
` + enumFieldMainV13
	checked := checkEnumFieldTransferV13(t, src, true)
	measure := checkedFuncV13(t, checked, "measure")
	index, proved := GuardedStructConsumeCalleeV13(
		measure, checked.FuncSigs["measure"], checked.Types,
	)
	if !proved || index != 0 {
		t.Fatalf("measure consume proof = %d, %v", index, proved)
	}
	if !EnumFieldTransferCallerV13(checked, "step") {
		t.Fatal("step was not proved as a v13 caller")
	}
}

// A closed match on the consumed enum field whose arms each return a scalar
// read is the v15 match form of the consume proof; it lifts the quarantine.
func TestEnumInoutAggregateTransferV13ConsumeMatchProof(t *testing.T) {
	src := enumFieldPreludeV13 + `func measure(value: consume Outer) -> Int:
    match value.packet:
    case Packet.bytes(data):
        return data.len + value.marks.len
    case Packet.empty:
        return value.marks.len
func step(i: Int) -> Int uses alloc, mem:
    let packet: Packet = Packet.bytes(core.make_u8(32))
    let value: Outer = Outer(packet: packet, marks: core.make_i32(4))
    return measure(value) - 36
` + enumFieldMainV13
	checked := checkEnumFieldTransferV13(t, src, true)
	measure := checkedFuncV13(t, checked, "measure")
	if index, proved := GuardedStructConsumeCalleeV13(
		measure, checked.FuncSigs["measure"], checked.Types,
	); !proved || index != 0 {
		t.Fatalf("match consume proof = %d, %v", index, proved)
	}
	if !EnumFieldTransferCallerV13(checked, "step") {
		t.Fatal("caller of the match consume callee was not proved")
	}
	if got := checked.FuncSigs["measure"].ReleaseLifecycleUnsupported; got != "" {
		t.Fatalf("measure kept a quarantine: %q", got)
	}
}

// An arm that holds its binder in a let view, or indexes it, is not one
// scalar return; the match consume keeps the aggregate-transfer quarantine.
func TestEnumInoutAggregateTransferV13ConsumeMatchKeepsRefusal(t *testing.T) {
	for name, arm := range map[string]string{
		"let_view": `        let held: []u8 = data
        return held.len + value.marks.len
`,
		"index": `        return data[0] + value.marks.len
`,
	} {
		t.Run(name, func(t *testing.T) {
			src := enumFieldPreludeV13 + `func measure(value: consume Outer) -> Int:
    match value.packet:
    case Packet.bytes(data):
` + arm + `    case Packet.empty:
        return value.marks.len
func step(i: Int) -> Int uses alloc, mem:
    let packet: Packet = Packet.bytes(core.make_u8(32))
    let value: Outer = Outer(packet: packet, marks: core.make_i32(4))
    return measure(value) - 36
` + enumFieldMainV13
			checked := checkEnumFieldTransferV13(t, src, true)
			measure := checkedFuncV13(t, checked, "measure")
			if _, proved := GuardedStructConsumeCalleeV13(
				measure, checked.FuncSigs["measure"], checked.Types,
			); proved {
				t.Fatal("match consume callee was proved")
			}
			if EnumFieldTransferCallerV13(checked, "step") {
				t.Fatal("caller of an unproved callee was proved")
			}
			if !strings.Contains(checked.FuncSigs["measure"].ReleaseLifecycleUnsupported,
				"aggregate transfer") {
				t.Fatalf("measure lost its quarantine: %q",
					checked.FuncSigs["measure"].ReleaseLifecycleUnsupported)
			}
		})
	}
}

// The proofs are explicit-v2 facts only; the auto route keeps its behavior.
func TestEnumInoutAggregateTransferV13RequiresExplicitV2(t *testing.T) {
	src := enumFieldPreludeV13 + `func measure(value: consume Outer) -> Int:
    return value.marks.len
func step(i: Int) -> Int uses alloc, mem:
    let packet: Packet = Packet.bytes(core.make_u8(32))
    let value: Outer = Outer(packet: packet, marks: core.make_i32(4))
    return measure(value) - 4
` + enumFieldMainV13
	checked := checkEnumFieldTransferV13(t, src, false)
	measure := checkedFuncV13(t, checked, "measure")
	if _, proved := GuardedStructConsumeCalleeV13(
		measure, checked.FuncSigs["measure"], checked.Types,
	); proved {
		t.Fatal("consume proof held without explicit v2")
	}
	if EnumFieldTransferCallerV13(checked, "step") {
		t.Fatal("caller proof held without explicit v2")
	}
}
