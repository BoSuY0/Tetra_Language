package memory_test

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"tetra_language/compiler/internal/backend/linux_x64"
	"tetra_language/compiler/internal/buildapi"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/lower"
	"tetra_language/compiler/internal/memorypipeline"
	"tetra_language/compiler/internal/module"
	"tetra_language/compiler/internal/plir"
	"tetra_language/compiler/internal/runtimeabi"
	"tetra_language/compiler/internal/semantics"
)

const sendTypedOwnedPreludeV2 = `enum Msg:
    case bytes([]u8)
    case empty
`

func TestSendTypedOwnedConsumeAtCheckV2(t *testing.T) {
	t.Parallel()
	for _, test := range []struct {
		name, body, want string
	}{
		{"second_send", `    let xs: []u8 = core.make_u8(2)
    let msg: Msg = Msg.bytes(xs)
    let first: Int = core.send_typed(core.self(), msg)
    let second: Int = core.send_typed(core.self(), msg)
    return first + second
`, "cannot use consumed value 'msg'"},
		{"source_read_after_send", `    let xs: []u8 = core.make_u8(2)
    let sent: Int = core.send_typed(core.self(), Msg.bytes(xs))
    return xs[0]
`, "cannot use consumed value 'xs'"},
		{"borrowed_alias_after_named_send", `    let xs: []u8 = core.make_u8(2)
    let view: []u8 = xs.borrow()
    let msg: Msg = Msg.bytes(xs)
    let sent: Int = core.send_typed(core.self(), msg)
    return view[0]
`, "cannot use consumed value 'view'"},
		{"source_second_send", `    let xs: []u8 = core.make_u8(2)
    let first: Int = core.send_typed(core.self(), Msg.bytes(xs))
    let second: Int = core.send_typed(core.self(), Msg.bytes(xs))
    return first + second
`, "cannot use consumed value 'xs'"},
		{"failure_still_consumes", `    let xs: []u8 = core.make_u8(2)
    let sent: Int = core.send_typed(core.self(), Msg.bytes(xs))
    if sent < 0:
        return xs[0]
    return 0
`, "cannot use consumed value 'xs'"},
		{"drop_after_send", `    let xs: []u8 = core.make_u8(2)
    let msg: Msg = Msg.bytes(xs)
    let sent: Int = core.send_typed(core.self(), msg)
    drop(msg)
    return sent
`, "consumed value 'msg'"},
		{"copy_keeps_source", `    var xs: []u8 = core.make_u8(2)
    let sent: Int = core.send_typed(core.self(), Msg.bytes(__method.copy(xs.borrow())))
    return xs[0]
`, ""},
		{"owned_named_enum", `    let xs: []u8 = core.make_u8(2)
    let msg: Msg = Msg.bytes(xs)
    return core.send_typed(core.self(), msg)
`, ""},
		{"borrowed_payload", `    let xs: []u8 = core.make_u8(2)
    return core.send_typed(core.self(), Msg.bytes(xs.borrow()))
`, "cannot send borrowed view across actor boundary"},
	} {
		t.Run(test.name, func(t *testing.T) {
			source := sendTypedOwnedPreludeV2 + "func main() -> Int uses actors, alloc, mem:\n" + test.body
			_, err := checkSendTypedOwnedSourceV2(source, true, true)
			if test.want == "" && err == nil {
				return
			}
			if err == nil || test.want == "" || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("check = %v, want %q", err, test.want)
			}
		})
	}
}

func TestSendTypedOwnedReceiveBirthAtCheckV2(t *testing.T) {
	t.Parallel()
	for _, test := range []struct {
		name, body, want string
	}{
		{"owned_birth", `    let msg: Msg = core.recv_typed<Msg>()
    return 0
`, ""},
		{"owned_birth_drop", `    let msg: Msg = core.recv_typed<Msg>()
    drop(msg)
    return 0
`, ""},
		{"second_drop_of_owned_birth", `    let msg: Msg = core.recv_typed<Msg>()
    drop(msg)
    drop(msg)
    return 0
`, "cannot use consumed value 'msg.$case0.payload0'"},
		{"received_owner_send_retires_binding", `    let msg: Msg = core.recv_typed<Msg>()
    let sent: Int = core.send_typed(core.self(), msg)
    drop(msg)
    return sent
`, "consumed value 'msg'"},
	} {
		t.Run(test.name, func(t *testing.T) {
			source := sendTypedOwnedPreludeV2 + "func main() -> Int uses actors, mem:\n" + test.body
			_, err := checkSendTypedOwnedSourceV2(source, true, true)
			if test.want == "" && err == nil {
				return
			}
			if err == nil || test.want == "" || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("check = %v, want %q", err, test.want)
			}
		})
	}
}

func TestSendTypedOwnedUnsupportedPayloadAtCheckV2(t *testing.T) {
	t.Parallel()
	for _, test := range []struct {
		name, source, want string
	}{
		{"struct_owner_consumed", `struct Box:
    value: []u8
enum Msg:
    case box(Box)
func main() -> Int uses actors, alloc, mem:
    let box: Box = Box(value: core.make_u8(2))
    let sent: Int = core.send_typed(core.self(), Msg.box(box))
    return box.value[0]
`, "consumed value"},
		{"struct_owner", `struct Box:
    value: []u8
enum Msg:
    case box(Box)
func main() -> Int uses actors, alloc, mem:
    let box: Box = Box(value: core.make_u8(2))
    return core.send_typed(core.self(), Msg.box(box))
`, ""},
		{"partial_named_payload_refused", `enum Msg:
    case pair([]u8, []u8)
func main() -> Int uses actors, alloc, mem:
    let xs: []u8 = core.make_u8(2)
    let ys: []u8 = core.make_u8(2)
    let msg: Msg = Msg.pair(xs, ys.borrow())
    return core.send_typed(core.self(), msg)
`, "no exact owned source claim"},
		{"collection_field_guard_kept", `struct Bag:
    items: [][]u8
enum Msg:
    case bag(Bag)
func main() -> Int uses actors, alloc, mem:
    let bag: Bag = Bag(items: core.collection_new<[]u8>(1))
    return core.send_typed(core.self(), Msg.bag(bag))
`, "collection"},
		{"nonroot_island_payload", `enum Msg:
    case owner(island)
func main() -> Int uses actors, alloc, mem, islands:
    unsafe:
        let owner: island = core.island_new(8192)
        return core.send_typed(core.self(), Msg.owner(owner))
`, "cannot prove process-root ownership for Island payload"},
	} {
		t.Run(test.name, func(t *testing.T) {
			_, err := checkSendTypedOwnedSourceV2(test.source, true, true)
			if test.want == "" && err == nil {
				return
			}
			if err == nil || test.want == "" || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("check = %v, want %q", err, test.want)
			}
		})
	}
}

func TestSendTypedOwnedCompilerPipelineV2(t *testing.T) {
	t.Parallel()
	for _, test := range []struct{ name, prelude, body string }{
		{"named_send", sendTypedOwnedPreludeV2, `    let xs: []u8 = core.make_u8(2)
    let msg: Msg = Msg.bytes(xs)
    return core.send_typed(core.self(), msg)
`},
		{"inline_send", sendTypedOwnedPreludeV2,
			`    return core.send_typed(core.self(), Msg.bytes(core.make_u8(2)))
`},
		{"boxed_send", `struct Box:
    value: []u8
enum Msg:
    case box(Box)
`, `    let box: Box = Box(value: core.make_u8(2))
    return core.send_typed(core.self(), Msg.box(box))
`},
		{"receive_drop", sendTypedOwnedPreludeV2, `    let msg: Msg = core.recv_typed<Msg>()
    drop(msg)
    return 0
`},
		{"receive_relay", sendTypedOwnedPreludeV2, `    let msg: Msg = core.recv_typed<Msg>()
    return core.send_typed(core.self(), msg)
`},
	} {
		t.Run(test.name, func(t *testing.T) {
			checked, err := checkSendTypedOwnedSourceV2(test.prelude+
				"func main() -> Int uses actors, alloc, mem:\n"+test.body, true, true)
			if err != nil {
				t.Fatal(err)
			}
			for _, fn := range checked.Funcs {
				for _, fact := range fn.SendTypedOwnedV2 {
					if !fn.ExplicitMemoryRuntimeV2 || fact.DescriptorID == "" || fact.PayloadOwner == "" {
						t.Fatal("typed mailbox fact lost its explicit selection, descriptor, or exact storage")
					}
				}
			}
			state, err := memorypipeline.Build(checked, memorypipeline.Options{Target: "linux-x64"})
			if err != nil {
				if program, buildErr := plir.FromCheckedProgram(checked); buildErr == nil {
					data, _ := json.Marshal(program.Funcs)
					t.Logf("typed mailbox PLIR: %s", data)
				}
				t.Fatal(err)
			}
			result, err := lower.LowerPlannedProgram(checked, state.Plan, lower.Options{
				Target: "linux-x64", CanonicalReleaseLowering: true, PhysicalOwnerTokenABI: true,
			})
			if err != nil {
				t.Fatal(err)
			}
			if err := state.ApplyLowering(result.Program, result.Evidence); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestSendTypedOwnedExplicitSelectionAtCheckV2(t *testing.T) {
	t.Parallel()
	const source = `enum Msg:
    case bytes([]u8)
func main() -> Int uses actors, alloc, mem:
    let xs: []u8 = core.make_u8(2)
    let msg: Msg = Msg.bytes(xs)
    let first: Int = core.send_typed(core.self(), msg)
    let second: Int = core.send_typed(core.self(), msg)
    return first + second
`
	for _, lane := range []struct {
		name                string
		canonical, explicit bool
	}{
		{"default", false, false},
		{"auto_route", true, false},
		{"explicit_v2", true, true},
	} {
		t.Run(lane.name, func(t *testing.T) {
			_, err := checkSendTypedOwnedSourceV2(source, lane.canonical, lane.explicit)
			if lane.explicit {
				if err == nil || !strings.Contains(err.Error(), "cannot use consumed value 'msg'") {
					t.Fatalf("explicit selection check = %v, want terminal consume", err)
				}
			} else if err != nil {
				t.Fatalf("predecessor lane changed: %v", err)
			}
		})
	}
}

func TestSendTypedOwnedAdmissionGuardV2(t *testing.T) {
	t.Parallel()
	for _, test := range []struct{ name, body, want string }{
		{"owner_free_variant", "    return core.send_typed(core.self(), Msg.empty)\n",
			"no exact owned source claim"},
		{"discarded_receive", "    let _ = core.recv_typed<Msg>()\n    return 0\n",
			"direct named let binding"},
		{"unnamed_receive", "    core.recv_typed<Msg>()\n    return 0\n", "direct named let binding"},
	} {
		t.Run(test.name, func(t *testing.T) {
			_, err := checkSendTypedOwnedSourceV2(sendTypedOwnedPreludeV2+
				"func main() -> Int uses actors, mem:\n"+test.body, true, true)
			if err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("check = %v, want %q", err, test.want)
			}
		})
	}
}

func TestSendTypedOwnedNativeRuntimeSelectionV2(t *testing.T) {
	t.Parallel()
	const body = "func main() -> Int uses actors, alloc, mem:\n" +
		"    let xs: []u8 = core.make_u8(2)\n" +
		"    let msg: Msg = Msg.bytes(xs)\n" +
		"    return core.send_typed(core.self(), msg)\n"
	for _, test := range []struct {
		name, target, path string
		explicit           bool
		emit               buildapi.EmitMode
		runtime, want      buildapi.RuntimeMode
		refuse             bool
	}{
		{"default_auto", "linux-x64", "", false, buildapi.EmitExe,
			buildapi.RuntimeAuto, buildapi.RuntimeAuto, false},
		{"v2_auto", "linux-x64", "", true, buildapi.EmitExe,
			buildapi.RuntimeAuto, buildapi.RuntimeBuiltin, false},
		{"v2_builtin", "linux-x64", "", true, buildapi.EmitExe,
			buildapi.RuntimeBuiltin, buildapi.RuntimeBuiltin, false},
		{"v2_selfhost", "linux-x64", "", true, buildapi.EmitExe,
			buildapi.RuntimeSelfHost, buildapi.RuntimeSelfHost, true},
		{"v2_custom", "linux-x64", "custom.tobj", true, buildapi.EmitExe,
			buildapi.RuntimeAuto, buildapi.RuntimeAuto, true},
		{"v2_object", "linux-x64", "", true, buildapi.EmitObject,
			buildapi.RuntimeAuto, buildapi.RuntimeAuto, false},
		{"v2_other_target", "darwin-arm64", "", true, buildapi.EmitExe,
			buildapi.RuntimeAuto, buildapi.RuntimeAuto, true},
	} {
		t.Run(test.name, func(t *testing.T) {
			checked, err := checkSendTypedOwnedSourceV2(
				sendTypedOwnedPreludeV2+body, test.explicit, test.explicit,
			)
			if err != nil {
				t.Fatal(err)
			}
			options, err := lower.SelectSendTypedOwnedActorRuntimeV2(
				checked, test.target, buildapi.BuildOptions{
					Emit: test.emit, Runtime: test.runtime, RuntimeObjectPath: test.path,
					MemoryRuntimeV2: test.explicit,
				},
			)
			if (err != nil) != test.refuse || options.Runtime != test.want {
				t.Fatalf("selection runtime=%v error=%v, want %v/refuse=%v",
					options.Runtime, err, test.want, test.refuse)
			}
		})
	}
}

func TestSendTypedOwnedMailboxNeedV2(t *testing.T) {
	t.Parallel()
	for _, test := range []struct {
		name, body          string
		canonical, explicit bool
		need                bool
	}{
		{"default_send", "    let xs: []u8 = core.make_u8(2)\n" +
			"    let msg: Msg = Msg.bytes(xs)\n" +
			"    return core.send_typed(core.self(), msg)\n", false, false, false},
		{"auto_send", "    let xs: []u8 = core.make_u8(2)\n" +
			"    let msg: Msg = Msg.bytes(xs)\n" +
			"    return core.send_typed(core.self(), msg)\n", true, false, false},
		{"explicit_send", "    let xs: []u8 = core.make_u8(2)\n" +
			"    return core.send_typed(core.self(), Msg.bytes(xs))\n", true, true, true},
		{"receive_only", "    let msg: Msg = core.recv_typed<Msg>()\n" +
			"    drop(msg)\n    return 0\n", true, true, true},
		{"explicit_without_mailbox", "    return 0\n", true, true, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			checked, err := checkSendTypedOwnedSourceV2(sendTypedOwnedPreludeV2+
				"func main() -> Int uses actors, alloc, mem:\n"+test.body, test.canonical, test.explicit)
			if err != nil {
				t.Fatal(err)
			}
			if got := lower.CheckedSendTypedOwnedMailboxNeedV2(checked); got != test.need {
				t.Fatalf("checked mailbox need=%v, want %v", got, test.need)
			}
			for _, option := range []struct {
				name            string
				memory, surface bool
				refuse          bool
			}{
				{"memory_route", true, false, false},
				{"missing_provider", false, false, test.need},
				{"surface_factory", true, true, test.need},
			} {
				t.Run(option.name, func(t *testing.T) {
					selected, err := lower.SelectSendTypedOwnedActorRuntimeV2(checked, "linux-x64",
						buildapi.BuildOptions{Emit: buildapi.EmitExe, Runtime: buildapi.RuntimeAuto,
							MemoryRuntimeV2: option.memory, SurfaceHostRequired: option.surface})
					if (err != nil) != option.refuse {
						t.Fatalf("selection error=%v, refuse=%v", err, option.refuse)
					}
					if !test.need && selected.Runtime != buildapi.RuntimeAuto {
						t.Fatal("owner-free or automatic route changed its Actor factory")
					}
				})
			}
		})
	}
}

func TestSendTypedOwnedPLIRMutationRefusedV2(t *testing.T) {
	t.Parallel()
	const source = "func main() -> Int uses actors, alloc, mem:\n" +
		"    return core.send_typed(core.self(), Msg.bytes(core.make_u8(2)))\n"
	for _, test := range []struct {
		name   string
		mutate func(*plir.Operation)
	}{
		{"selection", func(op *plir.Operation) { op.SendTypedOwnedV2.ExplicitV2 = false }},
		{"descriptor", func(op *plir.Operation) { op.SendTypedOwnedV2.Fact.DescriptorID = "unknown" }},
		{"payload_type", func(op *plir.Operation) { op.SendTypedOwnedV2.Fact.TypeName = "Other" }},
		{"payload_owner", func(op *plir.Operation) { op.SendTypedOwnedV2.Fact.PayloadOwner = "other" }},
		{"call_target", func(op *plir.Operation) { op.CallTarget = "core.recv_typed" }},
		{"consume_removed", func(op *plir.Operation) { op.ReleaseUses = nil }},
		{"consume_role", func(op *plir.Operation) { op.ReleaseUses[0].Role = plir.ReleaseUseProduce }},
	} {
		t.Run(test.name, func(t *testing.T) {
			checked, err := checkSendTypedOwnedSourceV2(sendTypedOwnedPreludeV2+source, true, true)
			if err != nil {
				t.Fatal(err)
			}
			state, err := memorypipeline.Build(checked, memorypipeline.Options{Target: "linux-x64"})
			if err != nil {
				t.Fatal(err)
			}
			mutated := false
			for i := range state.PLIR.Funcs {
				for j := range state.PLIR.Funcs[i].Ops {
					op := &state.PLIR.Funcs[i].Ops[j]
					if op.SendTypedOwnedV2 != nil {
						test.mutate(op)
						mutated = true
					}
				}
			}
			if !mutated || plir.VerifyProgram(state.PLIR) == nil {
				t.Fatal("typed mailbox proof mutation was absent or accepted")
			}
		})
	}
}

func TestSendTypedOwnedRootBindingAdapterV2(t *testing.T) {
	t.Parallel()
	const body = "func main() -> Int uses actors, alloc, mem:\n" +
		"    let xs: []u8 = core.make_u8(2)\n" +
		"    let msg: Msg = Msg.bytes(xs)\n" +
		"    return core.send_typed(core.self(), msg)\n"
	for _, test := range []struct {
		name, target               string
		explicit, memory, refuse   bool
		runtime                    buildapi.RuntimeMode
		duplicate, codegen, attest bool
	}{
		{"default", "linux-x64", false, false, false, buildapi.RuntimeAuto, false, false, false},
		{"root_accessor", "linux-x64", true, true, false, buildapi.RuntimeBuiltin, false, false, false},
		{"other_target", "darwin-arm64", true, true, true, buildapi.RuntimeBuiltin, false, false, false},
		{"missing_memory_selection", "linux-x64", true, false, true,
			buildapi.RuntimeBuiltin, false, false, false},
		{"wrong_runtime", "linux-x64", true, true, true, buildapi.RuntimeAuto, false, false, false},
		{"duplicate_accessor", "linux-x64", true, true, true,
			buildapi.RuntimeBuiltin, true, false, false},
		{"codegen_error", "linux-x64", true, true, true, buildapi.RuntimeBuiltin, false, true, false},
		{"attestation_error", "linux-x64", true, true, true, buildapi.RuntimeBuiltin, false, false, true},
	} {
		t.Run(test.name, func(t *testing.T) {
			checked, err := checkSendTypedOwnedSourceV2(
				sendTypedOwnedPreludeV2+body, test.explicit, test.explicit,
			)
			if err != nil {
				t.Fatal(err)
			}
			var objects []*tobj.Object
			if test.duplicate {
				objects = []*tobj.Object{{Symbols: []tobj.Symbol{
					{Name: runtimeabi.MemoryRuntimeV2ProcessBindingSymbol},
				}}}
			}
			generated, attested := false, false
			result, err := lower.AppendSendTypedOwnedRootBindingV2(
				checked, test.target, buildapi.BuildOptions{
					Emit: buildapi.EmitExe, Runtime: test.runtime, MemoryRuntimeV2: test.memory,
				}, objects, func(funcs []ir.IRFunc, _ [][]byte) (*tobj.Object, error) {
					generated = true
					if test.codegen {
						return nil, errors.New("test codegen failure")
					}
					if len(funcs) != 1 || funcs[0].Name != runtimeabi.MemoryRuntimeV2ProcessBindingSymbol ||
						funcs[0].ReturnSlots != 2 || funcs[0].Instrs[0].Kind != ir.IRMemoryV2Init {
						t.Fatal("root adapter lost its frozen init re-entry and two-slot binding")
					}
					return linux_x64.CodegenObjectLinuxX64(funcs)
				}, func(object *tobj.Object) error {
					attested = true
					if object.Target != "linux-x64" || object.Module != "__send_typed_owned_root_binding_v2" {
						t.Fatal("root adapter lost its exact generated object identity")
					}
					if test.attest {
						return errors.New("test attestation failure")
					}
					return nil
				})
			if (err != nil) != test.refuse {
				t.Fatalf("root adapter error=%v, want refuse=%v", err, test.refuse)
			}
			if !test.explicit && (generated || attested || len(result) != 0) {
				t.Fatal("default lane generated a root adapter")
			}
			if test.explicit && !test.refuse && (!generated || !attested || len(result) != 1) {
				t.Fatal("owned root adapter bypassed generation or attestation")
			}
		})
	}
}

func TestSendTypedScalarPredecessorAtCheckV2(t *testing.T) {
	t.Parallel()
	const source = `enum Msg:
    case number(Int)
func main() -> Int uses actors:
    let sent: Int = core.send_typed(core.self(), Msg.number(42))
    let msg: Msg = core.recv_typed<Msg>()
    return sent
`
	for _, explicit := range []bool{false, true} {
		if _, err := checkSendTypedOwnedSourceV2(source, explicit, explicit); err != nil {
			t.Fatalf("scalar predecessor check (explicit=%v): %v", explicit, err)
		}
	}
}

func checkSendTypedOwnedSourceV2(
	source string, canonical, explicit bool,
) (*semantics.CheckedProgram, error) {
	file, err := frontend.ParseFile([]byte(source), "send-typed-owned-v2.tetra")
	if err != nil {
		return nil, err
	}
	world := &module.World{EntryModule: file.Module, Files: []*frontend.FileAST{file},
		ByModule: map[string]*frontend.FileAST{file.Module: file}}
	return semantics.CheckWorldOpt(world, semantics.CheckOptions{
		RequireMain: true, CanonicalAggregateReleaseV1: canonical, ExplicitMemoryRuntimeV2: explicit,
	})
}
