package fromallocplan

import (
	"testing"

	"tetra_language/compiler/internal/allocplan"
	"tetra_language/compiler/internal/runtimeabi"
)

func TestDeltaProjectsOnlyAuthenticatedDomainBudgets(t *testing.T) {
	process := runtimeabi.DefaultProcessMemoryDomain(0, 0)
	task := runtimeabi.TaskMemoryDomain(
		"task:worker",
		"domain:process",
		"task",
		int64(runtimeabi.MemoryTaskBudgetBytesV2),
	)
	island := runtimeabi.IslandMemoryDomain("island:unknown-cap", "island", 16, 16)
	plan := &allocplan.Plan{Functions: []allocplan.FunctionPlan{{
		Name: "main",
		Allocations: []allocplan.Allocation{
			allocationDomainFixture("process", &process),
			allocationDomainFixture("task", &task),
			allocationDomainFixture("island", &island),
		},
	}}}
	delta, err := Delta(nil, plan)
	if err != nil {
		t.Fatalf("Delta: %v", err)
	}
	if len(delta.Add) != 3 {
		t.Fatalf("facts = %d, want 3", len(delta.Add))
	}
	byValue := map[string]Fact{}
	for _, fact := range delta.Add {
		byValue[fact.ValueID] = fact
	}
	processFact := byValue["process"]
	if processFact.DomainID != "domain:process" ||
		processFact.DomainKind != DomainProcess ||
		processFact.DomainOwnerID != "current" ||
		processFact.BudgetMode != "unlimited" ||
		processFact.BudgetBytes == nil || *processFact.BudgetBytes != 0 {
		t.Fatalf("process fact = %+v, want exact unlimited process budget", processFact)
	}
	taskFact := byValue["task"]
	if taskFact.DomainID != "domain:task:worker" ||
		taskFact.DomainKind != DomainTask ||
		taskFact.DomainOwnerID != "worker" ||
		taskFact.BudgetMode != "finite" ||
		taskFact.BudgetBytes == nil ||
		*taskFact.BudgetBytes != runtimeabi.MemoryTaskBudgetBytesV2 {
		t.Fatalf("task fact = %+v, want exact finite task budget", taskFact)
	}
	islandFact := byValue["island"]
	if islandFact.DomainID != "" || islandFact.BudgetMode != "" ||
		islandFact.BudgetBytes != nil {
		t.Fatalf("unauthenticated Island fact = %+v, want no budget claim", islandFact)
	}
}

func allocationDomainFixture(
	valueID string,
	domain *runtimeabi.MemoryDomain,
) allocplan.Allocation {
	return allocplan.Allocation{
		ID:                     "alloc-" + valueID,
		SiteID:                 "site:" + valueID,
		ValueID:                valueID,
		Source:                 "test.tetra:1:1",
		ElementType:            "u8",
		RawPointerBoundsStatus: "bounds_proven",
		PlannedStorage:         allocplan.StorageHeap,
		ActualLoweringStorage:  allocplan.StorageHeap,
		Domain:                 domain,
	}
}
