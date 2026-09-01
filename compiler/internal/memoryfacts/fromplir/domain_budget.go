package fromplir

import (
	"strings"

	"tetra_language/compiler/internal/runtimeabi"
)

func applyTypedDomainIdentity(fact *Fact, kind DomainKind, ownerID string) {
	if fact == nil || strings.TrimSpace(ownerID) == "" {
		return
	}
	typedOwnerID := typedDomainOwnerID(kind, ownerID)
	var domain runtimeabi.MemoryDomain
	var budget uint64
	switch kind {
	case DomainTask:
		budget = runtimeabi.MemoryTaskBudgetBytesV2
		domain = runtimeabi.TaskMemoryDomain(
			typedOwnerID,
			"domain:process",
			"task",
			int64(budget),
		)
	case DomainActor:
		budget = runtimeabi.MemoryActorBudgetBytesV2
		domain = runtimeabi.ActorMemoryDomain(
			typedOwnerID,
			"domain:process",
			"actor",
			int64(budget),
		)
	case DomainRequest:
		budget = runtimeabi.MemoryRequestBudgetBytesV2
		domain = runtimeabi.RequestMemoryDomain(
			typedOwnerID,
			"domain:process",
			"request",
			int64(budget),
		)
	default:
		return
	}
	fact.DomainKind = kind
	fact.DomainID = domain.DomainID
	fact.DomainOwnerID = domain.OwnerID
	fact.BudgetMode = "finite"
	fact.BudgetBytes = domainBudgetPointer(budget)
}

func typedDomainOwnerID(kind DomainKind, ownerID string) string {
	ownerID = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(ownerID), "domain:"))
	prefix := string(kind) + ":"
	if strings.HasPrefix(ownerID, prefix) {
		return ownerID
	}
	return prefix + ownerID
}

func domainBudgetPointer(value uint64) *uint64 {
	return &value
}
