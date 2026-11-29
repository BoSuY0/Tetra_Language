package plir

import (
	"strings"
	"testing"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/module"
	"tetra_language/compiler/internal/semantics"
)

// transferredHeaderLengthSourceV13 is R1 mixed_family_loops_05: `inner` moves
// into `outer[0]`, a throw edge releases `outer`, and the return reads only
// `inner.len`.
const transferredHeaderLengthSourceV13 = `enum Fault:
    case failed
enum Packet:
    case bytes([]u8)
    case empty
func work(i: Int) -> Int throws Fault uses alloc, mem:
    var outer: [][]Packet = core.collection_new<[]Packet>(1)
    var inner: []Packet = core.collection_new<Packet>(1)
    inner[0] = Packet.bytes(core.make_u8(4096))
    outer[0] = inner
    if i % 3 == 0:
        throw Fault.failed
    return outer.len + inner.len - 2
func main() -> Int uses alloc, mem:
    return catch work(1):
    case Fault.failed:
        0
`

func transferredHeaderLengthProgramV13(t *testing.T) *Program {
	t.Helper()
	file, err := frontend.ParseFile(
		[]byte(transferredHeaderLengthSourceV13), "transferred-header-length-v13.tetra",
	)
	if err != nil {
		t.Fatal(err)
	}
	checked, err := semantics.CheckWorldOpt(&module.World{
		EntryModule: file.Module,
		Files:       []*frontend.FileAST{file},
		ByModule:    map[string]*frontend.FileAST{file.Module: file},
	}, semantics.CheckOptions{
		RequireMain: true, CanonicalAggregateReleaseV1: true, ExplicitMemoryRuntimeV2: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	program, err := FromCheckedProgram(checked)
	if err != nil {
		t.Fatal(err)
	}
	return program
}

func transferredHeaderLengthWorkV13(t *testing.T, program *Program) *Function {
	t.Helper()
	for index := range program.Funcs {
		if program.Funcs[index].Name == "work" {
			return &program.Funcs[index]
		}
	}
	t.Fatal("work function is missing")
	return nil
}

func TestReleaseTransferredHeaderLengthVerifiesV13(t *testing.T) {
	if err := VerifyProgram(transferredHeaderLengthProgramV13(t)); err != nil {
		t.Fatalf("verifier = %v, want admitted", err)
	}
}

// TestReleaseTransferredHeaderLengthNearMissesV13 checks the admission helper
// on the moved `inner` group at the return. Every mutation breaks one premise:
// the read is the scalar header length, the moved group has no cleanup, the
// sink is born earlier, never moves, takes no other store or call, and is
// released only after a terminal.
func TestReleaseTransferredHeaderLengthNearMissesV13(t *testing.T) {
	for _, row := range []struct {
		name   string
		state  releaseStateV1
		mutate func(fn *Function, ret *Operation)
	}{
		{name: "unchanged", state: releaseReleasedV1},
		{name: "owner_live", state: releaseLiveV1},
		{name: "payload_read", state: releaseReleasedV1, mutate: func(_ *Function, ret *Operation) {
			ret.Inputs = []string{"outer.len + inner[0] - 2"}
		}},
		{name: "other_field_read", state: releaseReleasedV1,
			mutate: func(_ *Function, ret *Operation) {
				ret.Inputs = []string{"outer.len + inner.ptr - 2"}
			}},
		{name: "second_store", state: releaseReleasedV1, mutate: func(fn *Function, _ *Operation) {
			fn.Ops = append(fn.Ops, Operation{
				ID: "op99", Kind: OpIndexStore, Inputs: []string{"outer", "0", "local:other"},
			})
		}},
		{name: "sink_call", state: releaseReleasedV1, mutate: func(fn *Function, _ *Operation) {
			fn.Ops = append(fn.Ops, Operation{
				ID: "op99", Kind: OpCall, Inputs: []string{"local:outer"},
			})
		}},
		{name: "sink_moved", state: releaseReleasedV1, mutate: func(fn *Function, _ *Operation) {
			fn.Ops = append(fn.Ops, Operation{
				ID: "op99", Kind: OpAssign, Inputs: []string{"alloc_intent:outer"},
				ReleaseUses: []ReleaseUseV1{{
					Role: ReleaseUseTransfer, BindingID: transferredHeaderSinkIDV13(fn),
				}},
			})
		}},
		{name: "sink_cleanup_before_terminal", state: releaseReleasedV1,
			mutate: func(fn *Function, _ *Operation) {
				for index := range fn.CleanupPlan {
					if fn.CleanupPlan[index].ReleaseBindingID == transferredHeaderSinkIDV13(fn) {
						fn.CleanupPlan[index].AfterOp = "op6"
					}
				}
			}},
		{name: "moved_group_cleanup", state: releaseReleasedV1,
			mutate: func(fn *Function, _ *Operation) {
				fn.CleanupPlan = append(fn.CleanupPlan, CleanupAction{
					ReleaseBindingID: transferredHeaderMovedIDV13(fn), AfterOp: "op8",
				})
			}},
	} {
		t.Run(row.name, func(t *testing.T) {
			fn := transferredHeaderLengthWorkV13(t, transferredHeaderLengthProgramV13(t))
			var ret *Operation
			for index := range fn.Ops {
				if fn.Ops[index].Kind == OpReturn {
					ret = &fn.Ops[index]
				}
			}
			if ret == nil || len(ret.Inputs) != 1 || !strings.Contains(ret.Inputs[0], "inner.len") {
				t.Fatalf("return does not read inner.len: %+v", ret)
			}
			if row.mutate != nil {
				row.mutate(fn, ret)
			}
			read := *ret
			var moved ReleaseBindingV1
			for _, binding := range fn.ReleaseBindings {
				if binding.ValueID == "alloc_intent:inner" {
					moved = binding
				}
			}
			if moved.ID == "" {
				t.Fatal("moved inner binding is missing")
			}
			group := releaseDataflowBindingGroupV1(*fn, moved)
			aliases := releaseDataflowReadAliasesV1(*fn, group)
			got := releaseDataflowTransferredHeaderLengthV13(*fn, group, aliases, read, row.state)
			if got != (row.name == "unchanged") {
				t.Fatalf("admitted = %t", got)
			}
		})
	}
}

func transferredHeaderSinkIDV13(fn *Function) string {
	return transferredHeaderBindingIDV13(fn, "alloc_intent:outer")
}

func transferredHeaderMovedIDV13(fn *Function) string {
	return transferredHeaderBindingIDV13(fn, "alloc_intent:inner")
}

func transferredHeaderBindingIDV13(fn *Function, value string) string {
	for _, binding := range fn.ReleaseBindings {
		if binding.ValueID == value {
			return binding.ID
		}
	}
	return ""
}

// TestReleaseTransferredHeaderLengthPayloadReadRefusedV13 keeps the whole
// verifier refusal for a non-length read of the moved header.
func TestReleaseTransferredHeaderLengthPayloadReadRefusedV13(t *testing.T) {
	program := transferredHeaderLengthProgramV13(t)
	fn := transferredHeaderLengthWorkV13(t, program)
	for index := range fn.Ops {
		if fn.Ops[index].Kind == OpReturn {
			fn.Ops[index].Inputs = []string{"outer.len + inner[0] - 2"}
		}
	}
	err := VerifyProgram(program)
	if err == nil || !strings.Contains(err.Error(), "is used after release") {
		t.Fatalf("verifier = %v, want used after release", err)
	}
}
