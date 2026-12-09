package surfacetext

import (
	"fmt"
	"math"
	"sync"
	"sync/atomic"
)

const (
	TextProcessGovernorBytesV1 uintptr = 64
	TextDomainGovernorBytesV1  uintptr = 128
	TextDomainCountV1                  = 14
	TextChargeClassCountV1             = 8

	TextProcessCapBytesV1 uint64 = 134_217_728
	TextDomainCapBytesV1  uint64 = 100_663_296
)

type TextStatusV1 uint32

const (
	TextStatusOKV1 TextStatusV1 = iota
	TextStatusInvalidV1
	TextStatusInvalidStateV1
	TextStatusStaleGenerationV1
	TextStatusProcessLimitV1
	TextStatusEventOverflowV1
	TextStatusCanceledV1
	TextStatusDeadlineV1
	TextStatusPrivacyDeniedV1
	TextStatusHostDeadV1
	TextStatusOSErrorV1
	TextStatusABIMismatchV1
	TextStatusCorruptV1
	TextStatusUnsupportedV1
	TextStatusBusyV1
)

func (status TextStatusV1) String() string {
	switch status {
	case TextStatusOKV1:
		return "OK"
	case TextStatusInvalidV1:
		return "INVALID"
	case TextStatusInvalidStateV1:
		return "INVALID_STATE"
	case TextStatusStaleGenerationV1:
		return "STALE_GENERATION"
	case TextStatusProcessLimitV1:
		return "PROCESS_LIMIT"
	case TextStatusEventOverflowV1:
		return "EVENT_OVERFLOW"
	case TextStatusCanceledV1:
		return "CANCELED"
	case TextStatusDeadlineV1:
		return "DEADLINE"
	case TextStatusPrivacyDeniedV1:
		return "PRIVACY_DENIED"
	case TextStatusHostDeadV1:
		return "HOST_DEAD"
	case TextStatusOSErrorV1:
		return "OS_ERROR"
	case TextStatusABIMismatchV1:
		return "ABI_MISMATCH"
	case TextStatusCorruptV1:
		return "CORRUPT"
	case TextStatusUnsupportedV1:
		return "UNSUPPORTED"
	case TextStatusBusyV1:
		return "BUSY"
	default:
		return fmt.Sprintf("TextStatusV1(%d)", uint32(status))
	}
}

type TextChargeClassV1 uint32

const (
	TextChargeLiveTextV1 TextChargeClassV1 = iota + 1
	TextChargeRopeControlV1
	TextChargeHistoryV1
	TextChargeCompositionIMEV1
	TextChargeLayoutV1
	TextChargeA11yV1
	TextChargeClipboardHostCopyV1
	TextChargeTransactionScratchV1
)

var textChargeClassCapsV1 = [TextChargeClassCountV1]uint64{
	16_777_216,
	100_663_296,
	16_777_216,
	100_663_296,
	33_554_432,
	4_194_304,
	16_777_216,
	8_388_608,
}

func (class TextChargeClassV1) String() string {
	switch class {
	case TextChargeLiveTextV1:
		return "LIVE_TEXT"
	case TextChargeRopeControlV1:
		return "ROPE_CONTROL"
	case TextChargeHistoryV1:
		return "HISTORY"
	case TextChargeCompositionIMEV1:
		return "COMPOSITION_IME"
	case TextChargeLayoutV1:
		return "LAYOUT"
	case TextChargeA11yV1:
		return "A11Y"
	case TextChargeClipboardHostCopyV1:
		return "CLIPBOARD_HOST_COPY"
	case TextChargeTransactionScratchV1:
		return "TRANSACTION_SCRATCH"
	default:
		return fmt.Sprintf("TextChargeClassV1(%d)", uint32(class))
	}
}

func TextChargeClassCapBytesV1(class TextChargeClassV1) uint64 {
	if class < TextChargeLiveTextV1 || class > TextChargeTransactionScratchV1 {
		return 0
	}
	return textChargeClassCapsV1[class-1]
}

type TextChargeVectorV1 [TextChargeClassCountV1]uint64

func (vector TextChargeVectorV1) TotalV1() uint64 {
	var total uint64
	for _, value := range vector {
		if value > math.MaxUint64-total {
			return math.MaxUint64
		}
		total += value
	}
	return total
}

func (vector TextChargeVectorV1) zeroV1() bool {
	for _, value := range vector {
		if value != 0 {
			return false
		}
	}
	return true
}

// TextProcessGovernorV1 is the exact process-lifetime 64-byte logical record.
// TextBytes is the only mutable atomic counter in the Text governor.
type TextProcessGovernorV1 struct {
	TextBytes    atomic.Uint64
	CapBytes     uint64
	DomainCount  uint32
	ClassCount   uint32
	ReservedZero [40]byte
}

// TextDomainGovernorV1 is the exact coordinator-private 128-byte logical row.
// Its counters are serialized by the corresponding private coordinator lock.
type TextDomainGovernorV1 struct {
	Ordinal       uint32
	ReservedZero0 uint32
	DomainBytes   uint64
	ClassBytes    [TextChargeClassCountV1]uint64
	CapBytes      uint64
	ReservedZero1 [40]byte
}

type textDomainGovernorStateV1 struct {
	mu           sync.Mutex
	admission    bool
	reservations map[uint64]TextChargeVectorV1
}

type TextGovernorV1 struct {
	Process TextProcessGovernorV1
	Domains [TextDomainCountV1]TextDomainGovernorV1

	states      [TextDomainCountV1]textDomainGovernorStateV1
	idMu        sync.Mutex
	nextID      uint64
	processDead bool
	traceMu     sync.Mutex
	trace       []TextGovernorTraceEventV1
}

type TextReservationV1 struct {
	ID      uint64
	Ordinal uint32
	Vector  TextChargeVectorV1
}

type TextGovernorTraceKindV1 uint32

const (
	TextGovernorProcessCASV1 TextGovernorTraceKindV1 = iota + 1
	TextGovernorStoreLiveTextV1
	TextGovernorStoreRopeControlV1
	TextGovernorStoreHistoryV1
	TextGovernorStoreCompositionIMEV1
	TextGovernorStoreLayoutV1
	TextGovernorStoreA11yV1
	TextGovernorStoreClipboardHostCopyV1
	TextGovernorStoreTransactionScratchV1
	TextGovernorStoreDomainTotalV1
	TextGovernorReleaseDomainTotalV1
	TextGovernorReleaseTransactionScratchV1
	TextGovernorReleaseClipboardHostCopyV1
	TextGovernorReleaseA11yV1
	TextGovernorReleaseLayoutV1
	TextGovernorReleaseCompositionIMEV1
	TextGovernorReleaseHistoryV1
	TextGovernorReleaseRopeControlV1
	TextGovernorReleaseLiveTextV1
	TextGovernorProcessCASSubtractV1
)

func (kind TextGovernorTraceKindV1) String() string {
	names := [...]string{
		"", "PROCESS_CAS", "STORE_LIVE_TEXT", "STORE_ROPE_CONTROL", "STORE_HISTORY",
		"STORE_COMPOSITION_IME", "STORE_LAYOUT", "STORE_A11Y",
		"STORE_CLIPBOARD_HOST_COPY", "STORE_TRANSACTION_SCRATCH", "STORE_DOMAIN_TOTAL",
		"RELEASE_DOMAIN_TOTAL", "RELEASE_TRANSACTION_SCRATCH",
		"RELEASE_CLIPBOARD_HOST_COPY", "RELEASE_A11Y", "RELEASE_LAYOUT",
		"RELEASE_COMPOSITION_IME", "RELEASE_HISTORY", "RELEASE_ROPE_CONTROL",
		"RELEASE_LIVE_TEXT", "PROCESS_CAS_SUBTRACT",
	}
	if int(kind) < len(names) {
		return names[kind]
	}
	return fmt.Sprintf("TextGovernorTraceKindV1(%d)", uint32(kind))
}

type TextGovernorTraceEventV1 struct {
	Kind    TextGovernorTraceKindV1
	Ordinal uint32
	Bytes   uint64
}

type TextDomainGovernorSnapshotV1 struct {
	Ordinal     uint32
	DomainBytes uint64
	ClassBytes  [TextChargeClassCountV1]uint64
	CapBytes    uint64
	Admission   bool
}

type TextGovernorSnapshotV1 struct {
	ProcessBytes uint64
	ProcessCap   uint64
	Domains      [TextDomainCountV1]TextDomainGovernorSnapshotV1
}

func NewTextGovernorV1() *TextGovernorV1 {
	governor := &TextGovernorV1{}
	governor.Process.CapBytes = TextProcessCapBytesV1
	governor.Process.DomainCount = TextDomainCountV1
	governor.Process.ClassCount = TextChargeClassCountV1
	for ordinal := range governor.Domains {
		governor.Domains[ordinal].Ordinal = uint32(ordinal)
		governor.Domains[ordinal].CapBytes = TextDomainCapBytesV1
		governor.states[ordinal].admission = true
		governor.states[ordinal].reservations = make(map[uint64]TextChargeVectorV1)
	}
	return governor
}

func (governor *TextGovernorV1) ReserveV1(
	ordinal uint32,
	delta TextChargeVectorV1,
) (TextReservationV1, TextStatusV1) {
	if governor == nil || ordinal >= TextDomainCountV1 || delta.zeroV1() {
		return TextReservationV1{}, TextStatusInvalidV1
	}
	governor.idMu.Lock()
	processDead := governor.processDead
	governor.idMu.Unlock()
	if processDead {
		state := &governor.states[ordinal]
		state.mu.Lock()
		state.admission = false
		state.mu.Unlock()
		return TextReservationV1{}, TextStatusCorruptV1
	}
	total, ok := checkedTextChargeTotalV1(delta)
	if !ok {
		return TextReservationV1{}, TextStatusProcessLimitV1
	}
	state := &governor.states[ordinal]
	state.mu.Lock()
	defer state.mu.Unlock()
	if !state.admission {
		return TextReservationV1{}, TextStatusCorruptV1
	}
	domain := &governor.Domains[ordinal]
	for index, value := range delta {
		current := domain.ClassBytes[index]
		if value > math.MaxUint64-current || current+value > textChargeClassCapsV1[index] {
			return TextReservationV1{}, TextStatusProcessLimitV1
		}
	}
	if total > math.MaxUint64-domain.DomainBytes ||
		domain.DomainBytes+total > TextDomainCapBytesV1 {
		return TextReservationV1{}, TextStatusProcessLimitV1
	}
	for {
		current := governor.Process.TextBytes.Load()
		if total > math.MaxUint64-current || current+total > TextProcessCapBytesV1 {
			return TextReservationV1{}, TextStatusProcessLimitV1
		}
		if governor.Process.TextBytes.CompareAndSwap(current, current+total) {
			break
		}
	}
	governor.appendTraceV1(TextGovernorProcessCASV1, ordinal, total)
	for index, value := range delta {
		domain.ClassBytes[index] += value
		governor.appendTraceV1(
			TextGovernorTraceKindV1(uint32(TextGovernorStoreLiveTextV1)+uint32(index)),
			ordinal,
			value,
		)
	}
	domain.DomainBytes += total
	governor.appendTraceV1(TextGovernorStoreDomainTotalV1, ordinal, total)
	governor.idMu.Lock()
	if governor.processDead || governor.nextID == math.MaxUint64 {
		governor.processDead = true
		governor.idMu.Unlock()
		state.admission = false
		governor.rollbackCountersLockedV1(ordinal, delta, total)
		return TextReservationV1{}, TextStatusCorruptV1
	}
	governor.nextID++
	id := governor.nextID
	governor.idMu.Unlock()
	state.reservations[id] = delta
	return TextReservationV1{ID: id, Ordinal: ordinal, Vector: delta}, TextStatusOKV1
}

func checkedTextChargeTotalV1(delta TextChargeVectorV1) (uint64, bool) {
	var total uint64
	for _, value := range delta {
		if value > math.MaxUint64-total {
			return 0, false
		}
		total += value
	}
	return total, total != 0
}

func (governor *TextGovernorV1) ReleaseV1(reservation TextReservationV1) TextStatusV1 {
	if governor == nil || reservation.Ordinal >= TextDomainCountV1 || reservation.ID == 0 {
		return TextStatusInvalidV1
	}
	state := &governor.states[reservation.Ordinal]
	state.mu.Lock()
	defer state.mu.Unlock()
	want, ok := state.reservations[reservation.ID]
	if !ok || want != reservation.Vector || want.zeroV1() {
		state.admission = false
		return TextStatusCorruptV1
	}
	if !governor.releaseCountersLockedV1(reservation.Ordinal, want) {
		state.admission = false
		return TextStatusCorruptV1
	}
	delete(state.reservations, reservation.ID)
	return TextStatusOKV1
}

// ReleasePartV1 releases a terminal subset and returns the authenticated
// remainder. It preserves the reservation identity, so a stale pre-release
// value cannot release the same credit twice.
func (governor *TextGovernorV1) ReleasePartV1(
	reservation TextReservationV1,
	delta TextChargeVectorV1,
) (TextReservationV1, TextStatusV1) {
	if governor == nil || reservation.Ordinal >= TextDomainCountV1 ||
		reservation.ID == 0 || delta.zeroV1() {
		return TextReservationV1{}, TextStatusInvalidV1
	}
	state := &governor.states[reservation.Ordinal]
	state.mu.Lock()
	defer state.mu.Unlock()
	want, ok := state.reservations[reservation.ID]
	if !ok || want != reservation.Vector {
		state.admission = false
		return TextReservationV1{}, TextStatusCorruptV1
	}
	remaining := want
	for index, value := range delta {
		if value > remaining[index] {
			state.admission = false
			return TextReservationV1{}, TextStatusCorruptV1
		}
		remaining[index] -= value
	}
	if !governor.releaseCountersLockedV1(reservation.Ordinal, delta) {
		state.admission = false
		return TextReservationV1{}, TextStatusCorruptV1
	}
	if remaining.zeroV1() {
		delete(state.reservations, reservation.ID)
		return TextReservationV1{}, TextStatusOKV1
	}
	state.reservations[reservation.ID] = remaining
	return TextReservationV1{
		ID: reservation.ID, Ordinal: reservation.Ordinal, Vector: remaining,
	}, TextStatusOKV1
}

func (governor *TextGovernorV1) releaseCountersLockedV1(
	ordinal uint32,
	delta TextChargeVectorV1,
) bool {
	total, ok := checkedTextChargeTotalV1(delta)
	if !ok {
		return false
	}
	domain := &governor.Domains[ordinal]
	if domain.DomainBytes < total {
		return false
	}
	for index, value := range delta {
		if domain.ClassBytes[index] < value {
			return false
		}
	}
	domain.DomainBytes -= total
	governor.appendTraceV1(TextGovernorReleaseDomainTotalV1, ordinal, total)
	for index := len(delta) - 1; index >= 0; index-- {
		value := delta[index]
		domain.ClassBytes[index] -= value
		governor.appendTraceV1(
			TextGovernorTraceKindV1(uint32(TextGovernorReleaseTransactionScratchV1)+
				uint32(len(delta)-1-index)),
			ordinal,
			value,
		)
	}
	for {
		current := governor.Process.TextBytes.Load()
		if current < total {
			return false
		}
		if governor.Process.TextBytes.CompareAndSwap(current, current-total) {
			break
		}
	}
	governor.appendTraceV1(TextGovernorProcessCASSubtractV1, ordinal, total)
	return true
}

func (governor *TextGovernorV1) rollbackCountersLockedV1(
	ordinal uint32,
	delta TextChargeVectorV1,
	total uint64,
) {
	domain := &governor.Domains[ordinal]
	for index := len(delta) - 1; index >= 0; index-- {
		domain.ClassBytes[index] -= delta[index]
	}
	domain.DomainBytes -= total
	for {
		current := governor.Process.TextBytes.Load()
		if current < total || governor.Process.TextBytes.CompareAndSwap(current, current-total) {
			return
		}
	}
}

func (governor *TextGovernorV1) CloseDomainAdmissionV1(ordinal uint32) TextStatusV1 {
	if governor == nil || ordinal >= TextDomainCountV1 {
		return TextStatusInvalidV1
	}
	state := &governor.states[ordinal]
	state.mu.Lock()
	defer state.mu.Unlock()
	state.admission = false
	return TextStatusOKV1
}

func (governor *TextGovernorV1) SnapshotV1() TextGovernorSnapshotV1 {
	if governor == nil {
		return TextGovernorSnapshotV1{}
	}
	snapshot := TextGovernorSnapshotV1{
		ProcessBytes: governor.Process.TextBytes.Load(),
		ProcessCap:   governor.Process.CapBytes,
	}
	for ordinal := range governor.Domains {
		state := &governor.states[ordinal]
		state.mu.Lock()
		domain := governor.Domains[ordinal]
		snapshot.Domains[ordinal] = TextDomainGovernorSnapshotV1{
			Ordinal: domain.Ordinal, DomainBytes: domain.DomainBytes,
			ClassBytes: domain.ClassBytes, CapBytes: domain.CapBytes,
			Admission: state.admission,
		}
		state.mu.Unlock()
	}
	return snapshot
}

func (governor *TextGovernorV1) appendTraceV1(
	kind TextGovernorTraceKindV1,
	ordinal uint32,
	bytes uint64,
) {
	governor.traceMu.Lock()
	governor.trace = append(governor.trace, TextGovernorTraceEventV1{
		Kind: kind, Ordinal: ordinal, Bytes: bytes,
	})
	governor.traceMu.Unlock()
}

func (governor *TextGovernorV1) TraceV1() []TextGovernorTraceEventV1 {
	if governor == nil {
		return nil
	}
	governor.traceMu.Lock()
	defer governor.traceMu.Unlock()
	return append([]TextGovernorTraceEventV1(nil), governor.trace...)
}
