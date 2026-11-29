package plir

import (
	"strings"
	"testing"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/module"
	"tetra_language/compiler/internal/semantics"
)

const runtimeCallbackTransferSourceV12 = `
struct Box:
    data: []u8

func consume_box(box: consume Box) -> Int:
    return box.data.len

func invoke(callback: fn(consume Box) -> Int, box: consume Box) -> Int:
    return callback(box)

func main() -> Int:
    return 0
`

func runtimeCallbackTransferProgramV12(t *testing.T) *Program {
	t.Helper()
	file, err := frontend.ParseFile(
		[]byte(runtimeCallbackTransferSourceV12),
		"runtime-callback-transfer-v12.tetra",
	)
	if err != nil {
		t.Fatal(err)
	}
	checked, err := semantics.CheckWorldOpt(&module.World{
		EntryModule: file.Module,
		Files:       []*frontend.FileAST{file},
		ByModule:    map[string]*frontend.FileAST{file.Module: file},
	}, semantics.CheckOptions{
		RequireMain:                 true,
		CanonicalAggregateReleaseV1: true,
		ExplicitMemoryRuntimeV2:     true,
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

func runtimeCallbackTransferOperationV12(
	t *testing.T,
	program *Program,
) (*Function, *Operation) {
	t.Helper()
	for functionIndex := range program.Funcs {
		fn := &program.Funcs[functionIndex]
		if fn.Name != "invoke" {
			continue
		}
		for operationIndex := range fn.Ops {
			op := &fn.Ops[operationIndex]
			if op.RuntimeCallbackTransferV12 != nil {
				return fn, op
			}
		}
	}
	t.Fatal("invoke has no runtime callback transfer proof")
	return nil, nil
}

func TestRuntimeCallbackTransferV12MaterializesExactConsume(t *testing.T) {
	program := runtimeCallbackTransferProgramV12(t)
	fn, op := runtimeCallbackTransferOperationV12(t, program)
	proof := op.RuntimeCallbackTransferV12
	if op.CallDispatch != CallDispatchIndirect || len(op.ReleaseUses) != 1 ||
		op.ReleaseUses[0].Role != ReleaseUseConsume ||
		op.ReleaseUses[0].BindingID != proof.BindingID ||
		len(op.Inputs) != 2 || proof.CallableName != "callback" ||
		proof.SourceName != "box" || proof.SourceType != "Box" ||
		proof.LeafPath != "data" || proof.LeafType != "[]u8" ||
		proof.ProofDigest == "" {
		t.Fatalf("runtime callback operation = %+v", *op)
	}
	if fn.ReleaseUnsupported != nil || fn.Summary == nil ||
		fn.Summary.ReleaseLifecycleUnsupported != "" {
		t.Fatalf("invoke retained release quarantine: %+v", fn.ReleaseUnsupported)
	}
	if err := VerifyProgram(program); err != nil {
		t.Fatal(err)
	}
}

func TestRuntimeCallbackTransferV12RejectsMutations(t *testing.T) {
	for _, row := range []struct {
		name   string
		mutate func(*Function, *Operation)
	}{
		{
			name: "default policy",
			mutate: func(fn *Function, _ *Operation) {
				fn.ExplicitMemoryRuntimeV2 = false
			},
		},
		{
			name: "direct dispatch",
			mutate: func(_ *Function, op *Operation) {
				op.CallDispatch = CallDispatchDirect
			},
		},
		{
			name: "missing consume",
			mutate: func(_ *Function, op *Operation) {
				op.ReleaseUses = nil
			},
		},
		{
			name: "changed callable contract",
			mutate: func(_ *Function, op *Operation) {
				op.RuntimeCallbackTransferV12.CallableContractDigest += ":changed"
				digest, err := runtimeCallbackTransferProofDigestV12(
					*op.RuntimeCallbackTransferV12,
				)
				if err != nil {
					panic(err)
				}
				op.RuntimeCallbackTransferV12.ProofDigest = digest
			},
		},
		{
			name: "changed source leaf",
			mutate: func(_ *Function, op *Operation) {
				op.RuntimeCallbackTransferV12.LeafPath = "other"
				digest, err := runtimeCallbackTransferProofDigestV12(
					*op.RuntimeCallbackTransferV12,
				)
				if err != nil {
					panic(err)
				}
				op.RuntimeCallbackTransferV12.ProofDigest = digest
			},
		},
	} {
		t.Run(row.name, func(t *testing.T) {
			program := runtimeCallbackTransferProgramV12(t)
			fn, op := runtimeCallbackTransferOperationV12(t, program)
			row.mutate(fn, op)
			err := VerifyProgram(program)
			if err == nil || !strings.Contains(err.Error(), "runtime callback transfer") {
				t.Fatalf("VerifyProgram error = %v, want runtime callback rejection", err)
			}
		})
	}
}
