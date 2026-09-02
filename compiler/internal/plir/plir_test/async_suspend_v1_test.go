package plir_test

import (
	"strings"
	"testing"

	. "tetra_language/compiler/internal/plir"
)

func TestAsyncSuspendPointBindsCallerAndAwaitedCallABIIdentities(t *testing.T) {
	checked := checkedProgram(t, `
async func worker(value: Int) -> Int
uses mem:
    return value

async func caller(value: Int) -> Int
uses mem:
    return await worker(value)

func main() -> Int:
    return 0
`)
	prog, err := FromCheckedProgram(checked)
	if err != nil {
		t.Fatalf("FromCheckedProgram: %v", err)
	}
	caller := findFunction(t, prog, "caller")
	var await *Operation
	for index := range caller.Ops {
		if caller.Ops[index].Kind == OpCall && caller.Ops[index].CallTarget == "worker" {
			await = &caller.Ops[index]
			break
		}
	}
	if await == nil || await.AsyncSuspendPoint == nil {
		t.Fatalf("missing PLIR async suspend point: %#v", caller.Ops)
	}
	point := await.AsyncSuspendPoint
	if point.Schema != AsyncSuspendPointSchemaV1 || point.FrameStoresMemoryBinding ||
		!point.ResumeReacquiresMemoryBinding ||
		point.MemoryProviderDigest == "" ||
		point.CallerLogicalCallABIDigest != caller.Summary.LogicalCallABIDigest ||
		point.AwaitedLogicalCallABIDigest != await.LogicalCallABIDigest {
		t.Fatalf("PLIR async suspend point = %#v", point)
	}
	if err := VerifyProgram(prog); err != nil {
		t.Fatalf("VerifyProgram: %v", err)
	}

	point.FrameStoresMemoryBinding = true
	if err := VerifyProgram(prog); err == nil || !strings.Contains(err.Error(), "async suspend") {
		t.Fatalf("forgeable PLIR async frame verifier error = %v", err)
	}
}
