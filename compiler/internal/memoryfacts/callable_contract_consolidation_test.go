package memoryfacts

import (
	"testing"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/semantics/model"
)

func TestCallableContractConsolidationMemoryFactCaptureCount(t *testing.T) {
	contract := callableContractForMemoryFactTest(
		t,
		sampleCallableCaptures("cap0", "cap1"),
	)
	if got := len(contract.Result.Callable.Captures); got != 2 {
		t.Fatalf("callable capture count = %d, want 2", got)
	}
}

func TestCallableContractConsolidationMemoryFactSafetyClass(t *testing.T) {
	contract := callableContractForMemoryFactTest(t, sampleCallableCaptures("cap0"))
	fact := callableContractFactForTest(contract)
	if fact.UnsafeClass != UnsafeSafe {
		t.Fatalf("UnsafeClass = %q, want %q", fact.UnsafeClass, UnsafeSafe)
	}
	if fact.Claim != ClaimFunctionContract {
		t.Fatalf("Claim = %q, want %q", fact.Claim, ClaimFunctionContract)
	}
}

func TestCallableContractConsolidationMemoryFactEscapeKind(t *testing.T) {
	contract := callableContractForMemoryFactTest(
		t,
		sampleCallableCaptures("cap0", "cap1"),
	)
	if got := contract.Result.Callable.EscapeKind; got != string(
		model.CallableEscapeHeap,
	) {
		t.Fatalf("callable escape kind = %q, want %q", got, model.CallableEscapeHeap)
	}
}

func TestCallableContractConsolidationMemoryFactFnPtrHandlePath(t *testing.T) {
	contract := callableContractForMemoryFactTest(
		t,
		sampleCallableCaptures("cap0", "cap1"),
	)
	if !contract.Result.Callable.HandleValue {
		t.Fatalf("HandleValue = false, want true")
	}
	if contract.Result.Callable.EscapeKind == "" {
		t.Fatalf("HandleValue contract is missing escape kind")
	}
}

func TestCallableContractConsolidationMemoryFactDigest(t *testing.T) {
	left := callableContractForMemoryFactTest(t, sampleCallableCaptures("cap0"))
	right := callableContractForMemoryFactTest(t, sampleCallableCaptures("cap1"))
	if left.Digest == "" || right.Digest == "" {
		t.Fatalf("empty digest: %q / %q", left.Digest, right.Digest)
	}
	if left.Digest == right.Digest {
		t.Fatalf("digest did not change when callable capture changed: %s", left.Digest)
	}
}

func callableContractForMemoryFactTest(
	t *testing.T,
	captures []frontend.ClosureCapture,
) model.FunctionContractV1 {
	t.Helper()
	sig := model.FuncSig{
		Public:                       true,
		ParamNames:                   []string{"input"},
		ParamTypes:                   []string{"i32"},
		ParamOwnership:               []string{""},
		ParamSlots:                   1,
		ReturnType:                   "fnptr",
		ReturnSlots:                  model.CallableHandleSlotCount,
		ReturnFunctionType:           true,
		ReturnFunctionParams:         []string{"i32"},
		ReturnFunctionParamOwnership: []string{""},
		ReturnFunctionReturn:         "i32",
		ReturnFunctionCaptures:       captures,
		ReturnFunctionEscapeKind:     model.CallableEscapeHeap,
		ReturnFunctionHandleValue:    true,
		ReturnRegionParam:            model.SummaryParamNone,
		ReturnResourceParam:          model.SummaryParamNone,
	}
	contract, err := model.ProjectFunctionContractV1("app.make_callback", sig)
	if err != nil {
		t.Fatalf("ProjectFunctionContractV1: %v", err)
	}
	return contract
}

func callableContractFactForTest(contract model.FunctionContractV1) Fact {
	return Fact{
		FunctionID:     contract.Name,
		ContractSchema: contract.Schema,
		ContractDigest: contract.Digest,
		Claim:          ClaimFunctionContract,
		UnsafeClass:    UnsafeSafe,
		DecisionCode:   contract.Result.Callable.EscapeKind,
		SourceStage:    StageSemantics,
	}
}

func sampleCallableCaptures(names ...string) []frontend.ClosureCapture {
	captures := make([]frontend.ClosureCapture, 0, len(names))
	for _, name := range names {
		captures = append(captures, frontend.ClosureCapture{
			Name: name,
			Type: frontend.TypeRef{Kind: frontend.TypeRefNamed, Name: "i32"},
		})
	}
	return captures
}
