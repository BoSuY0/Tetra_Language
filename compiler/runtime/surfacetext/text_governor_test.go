package surfacetext

import (
	"reflect"
	"sync"
	"testing"
	"unsafe"
)

func TestTextGovernorPhysicalRecordsMatchFrozenABI(t *testing.T) {
	if got := unsafe.Sizeof(TextProcessGovernorV1{}); got != TextProcessGovernorBytesV1 {
		t.Fatalf("TextProcessGovernorV1 bytes = %d, want %d", got, TextProcessGovernorBytesV1)
	}
	if got := unsafe.Sizeof(TextDomainGovernorV1{}); got != TextDomainGovernorBytesV1 {
		t.Fatalf("TextDomainGovernorV1 bytes = %d, want %d", got, TextDomainGovernorBytesV1)
	}
	governor := NewTextGovernorV1()
	snapshot := governor.SnapshotV1()
	if snapshot.ProcessBytes != 0 || snapshot.ProcessCap != TextProcessCapBytesV1 {
		t.Fatalf("initial process snapshot = %+v", snapshot)
	}
	for ordinal, domain := range snapshot.Domains {
		if domain.Ordinal != uint32(ordinal) || domain.DomainBytes != 0 ||
			domain.CapBytes != TextDomainCapBytesV1 {
			t.Fatalf("initial domain %d = %+v", ordinal, domain)
		}
	}
}

func TestTextGovernorUsesOnlyProcessTextBytesAtomic(t *testing.T) {
	typeOfGovernor := reflect.TypeOf(TextGovernorV1{})
	for index := 0; index < typeOfGovernor.NumField(); index++ {
		field := typeOfGovernor.Field(index)
		if field.Type.PkgPath() == "sync/atomic" {
			t.Fatalf(
				"coordinator-private atomic field %s violates the one-process-atomic contract",
				field.Name,
			)
		}
	}
}

func TestTextGovernorEveryClassExactBoundaryAndPlusOne(t *testing.T) {
	for class := TextChargeClassV1(1); class <= TextChargeTransactionScratchV1; class++ {
		t.Run(class.String(), func(t *testing.T) {
			governor := NewTextGovernorV1()
			var exact TextChargeVectorV1
			exact[class-1] = TextChargeClassCapBytesV1(class)
			reservation, status := governor.ReserveV1(0, exact)
			if status != TextStatusOKV1 {
				t.Fatalf("exact cap reserve status = %s", status)
			}
			var one TextChargeVectorV1
			one[class-1] = 1
			if _, status = governor.ReserveV1(0, one); status != TextStatusProcessLimitV1 {
				t.Fatalf("cap plus one status = %s", status)
			}
			if status = governor.ReleaseV1(reservation); status != TextStatusOKV1 {
				t.Fatalf("release status = %s", status)
			}
		})
	}
}

func TestTextGovernorDomainAndProcessBoundaries(t *testing.T) {
	governor := NewTextGovernorV1()
	var domainExact TextChargeVectorV1
	domainExact[TextChargeRopeControlV1-1] = TextDomainCapBytesV1
	reservation, status := governor.ReserveV1(0, domainExact)
	if status != TextStatusOKV1 {
		t.Fatalf("domain exact cap status = %s", status)
	}
	var one TextChargeVectorV1
	one[TextChargeRopeControlV1-1] = 1
	if _, status = governor.ReserveV1(0, one); status != TextStatusProcessLimitV1 {
		t.Fatalf("domain cap plus one status = %s", status)
	}
	if status = governor.ReleaseV1(reservation); status != TextStatusOKV1 {
		t.Fatalf("domain exact release = %s", status)
	}

	var first TextChargeVectorV1
	first[TextChargeRopeControlV1-1] = TextDomainCapBytesV1
	firstReservation, status := governor.ReserveV1(0, first)
	if status != TextStatusOKV1 {
		t.Fatalf("first process reserve = %s", status)
	}
	var remainder TextChargeVectorV1
	remainder[TextChargeRopeControlV1-1] = TextProcessCapBytesV1 - TextDomainCapBytesV1
	secondReservation, status := governor.ReserveV1(1, remainder)
	if status != TextStatusOKV1 {
		t.Fatalf("process exact cap reserve = %s", status)
	}
	if _, status = governor.ReserveV1(2, one); status != TextStatusProcessLimitV1 {
		t.Fatalf("process cap plus one status = %s", status)
	}
	if status = governor.ReleaseV1(secondReservation); status != TextStatusOKV1 {
		t.Fatalf("second release = %s", status)
	}
	if status = governor.ReleaseV1(firstReservation); status != TextStatusOKV1 {
		t.Fatalf("first release = %s", status)
	}
}

func TestTextGovernorCASRaceConservesProcessAndDomainTotals(t *testing.T) {
	governor := NewTextGovernorV1()
	const goroutines = 64
	var delta TextChargeVectorV1
	delta[TextChargeLiveTextV1-1] = 4096
	reservations := make(chan TextReservationV1, goroutines)
	statuses := make(chan TextStatusV1, goroutines)
	var wait sync.WaitGroup
	for index := 0; index < goroutines; index++ {
		wait.Add(1)
		go func(ordinal uint32) {
			defer wait.Done()
			reservation, status := governor.ReserveV1(ordinal%TextDomainCountV1, delta)
			if status == TextStatusOKV1 {
				reservations <- reservation
			}
			statuses <- status
		}(uint32(index))
	}
	wait.Wait()
	close(reservations)
	close(statuses)
	for status := range statuses {
		if status != TextStatusOKV1 {
			t.Fatalf("concurrent reserve status = %s", status)
		}
	}
	snapshot := governor.SnapshotV1()
	want := uint64(goroutines) * delta.TotalV1()
	if snapshot.ProcessBytes != want {
		t.Fatalf("process bytes = %d, want %d", snapshot.ProcessBytes, want)
	}
	var domainSum uint64
	for _, domain := range snapshot.Domains {
		domainSum += domain.DomainBytes
	}
	if domainSum != snapshot.ProcessBytes {
		t.Fatalf("domain sum = %d, process = %d", domainSum, snapshot.ProcessBytes)
	}
	for reservation := range reservations {
		if status := governor.ReleaseV1(reservation); status != TextStatusOKV1 {
			t.Fatalf("concurrent release status = %s", status)
		}
	}
	if got := governor.SnapshotV1().ProcessBytes; got != 0 {
		t.Fatalf("process bytes after release = %d", got)
	}
}

func TestTextGovernorUnderflowAndDoubleReleaseFailStop(t *testing.T) {
	governor := NewTextGovernorV1()
	var delta TextChargeVectorV1
	delta[TextChargeHistoryV1-1] = 256
	reservation, status := governor.ReserveV1(3, delta)
	if status != TextStatusOKV1 {
		t.Fatalf("reserve = %s", status)
	}
	if status = governor.ReleaseV1(reservation); status != TextStatusOKV1 {
		t.Fatalf("release = %s", status)
	}
	if status = governor.ReleaseV1(reservation); status != TextStatusCorruptV1 {
		t.Fatalf("double release = %s", status)
	}
	if _, status = governor.ReserveV1(3, delta); status != TextStatusCorruptV1 {
		t.Fatalf("closed domain reserve = %s", status)
	}
}

func TestTextGovernorReservationTraceUsesFrozenLinearizationOrder(t *testing.T) {
	governor := NewTextGovernorV1()
	var delta TextChargeVectorV1
	for index := range delta {
		delta[index] = uint64(index + 1)
	}
	reservation, status := governor.ReserveV1(4, delta)
	if status != TextStatusOKV1 {
		t.Fatalf("reserve = %s", status)
	}
	wantReserve := []TextGovernorTraceKindV1{
		TextGovernorProcessCASV1,
		TextGovernorStoreLiveTextV1,
		TextGovernorStoreRopeControlV1,
		TextGovernorStoreHistoryV1,
		TextGovernorStoreCompositionIMEV1,
		TextGovernorStoreLayoutV1,
		TextGovernorStoreA11yV1,
		TextGovernorStoreClipboardHostCopyV1,
		TextGovernorStoreTransactionScratchV1,
		TextGovernorStoreDomainTotalV1,
	}
	trace := governor.TraceV1()
	if len(trace) != len(wantReserve) {
		t.Fatalf("reserve trace length = %d, want %d: %+v", len(trace), len(wantReserve), trace)
	}
	for index, want := range wantReserve {
		if trace[index].Kind != want {
			t.Fatalf("reserve trace[%d] = %s, want %s", index, trace[index].Kind, want)
		}
	}
	if status = governor.ReleaseV1(reservation); status != TextStatusOKV1 {
		t.Fatalf("release = %s", status)
	}
	trace = governor.TraceV1()[len(wantReserve):]
	if len(trace) != len(wantReserve) || trace[len(trace)-1].Kind != TextGovernorProcessCASSubtractV1 {
		t.Fatalf("release trace = %+v", trace)
	}
}

func TestTextGovernorReservationIDExhaustionRollsBackAndClosesAdmission(t *testing.T) {
	governor := NewTextGovernorV1()
	governor.nextID = ^uint64(0)
	var delta TextChargeVectorV1
	delta[TextChargeLiveTextV1-1] = 64
	if _, status := governor.ReserveV1(0, delta); status != TextStatusCorruptV1 {
		t.Fatalf("exhausted reservation ID status = %s", status)
	}
	snapshot := governor.SnapshotV1()
	if snapshot.ProcessBytes != 0 || snapshot.Domains[0].DomainBytes != 0 ||
		snapshot.Domains[0].Admission {
		t.Fatalf("exhaustion rollback snapshot = %+v", snapshot)
	}
	if _, status := governor.ReserveV1(1, delta); status != TextStatusCorruptV1 {
		t.Fatalf("reserve after process reservation exhaustion = %s", status)
	}
	snapshot = governor.SnapshotV1()
	if snapshot.ProcessBytes != 0 || snapshot.Domains[1].DomainBytes != 0 ||
		snapshot.Domains[1].Admission {
		t.Fatalf("process-dead domain snapshot = %+v", snapshot.Domains[1])
	}
}
