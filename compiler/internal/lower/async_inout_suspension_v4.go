package lower

import (
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"strings"

	"tetra_language/compiler/internal/runtimeabi"
	"tetra_language/compiler/internal/semantics"
)

// The D4-P10 pure terminal plan of async_inout_suspension_successor_v4.md for
// one certified inout Int lease. Each path is one call: it prepares the lease,
// copies the parent scalar into the child shadow, publishes ACTIVE before the
// first suspension, and then wins exactly one terminal claim. Only a COMMITTING
// claim performs the one validated writeback; every ABORTING claim leaves the
// parent slot unchanged. The lease is CLOSED before the parent releases its
// frame, so parent_release is always the last step. It emits no code, selects
// no runtime, and has no production caller.

const (
	AsyncInoutSuspensionPlanSchemaV4 = "tetra.async-inout-suspension-plan.v4"

	AsyncInoutPlanOutcomeCommittedV4 = "COMMITTED"
	AsyncInoutPlanOutcomeAbortedV4   = "ABORTED"

	AsyncInoutPlanPathSuccessV4         = "success"
	AsyncInoutPlanPathCancelBeforeV4    = "cancel_before_write"
	AsyncInoutPlanPathCancelAfterV4     = "cancel_after_shadow_write"
	AsyncInoutPlanPathRaceCommitV4      = "race_commit_wins"
	AsyncInoutPlanPathRaceCancelV4      = "race_cancel_wins"
	AsyncInoutPlanPathParentUnwindV4    = "parent_unwind"
	AsyncInoutPlanPathUnobservedV4      = "unobserved_outcome"
	AsyncInoutPlanPathFailureBeforeV4   = "failure_before_await_"
	AsyncInoutPlanPathFailureAfterV4    = "failure_after_await_"
	AsyncInoutPlanPathStalePrefixV4     = "stale_"
	AsyncInoutPlanStepPrepareV4         = "prepare"
	AsyncInoutPlanStepCommitShadowV4    = "commit_shadow"
	AsyncInoutPlanStepExcludeCallerV4   = "exclude_caller"
	AsyncInoutPlanStepPublishV4         = "publish_suspension"
	AsyncInoutPlanStepSuspendV4         = "await_suspend"
	AsyncInoutPlanStepResumeV4          = "await_resume"
	AsyncInoutPlanStepSegmentFailV4     = "segment_fail"
	AsyncInoutPlanStepStaleV4           = "stale_detected"
	AsyncInoutPlanStepShadowWriteV4     = "shadow_write"
	AsyncInoutPlanStepCancelV4          = "cancel_request"
	AsyncInoutPlanStepParentUnwindV4    = "parent_unwind"
	AsyncInoutPlanStepClaimCommitV4     = "claim_commit"
	AsyncInoutPlanStepClaimAbortV4      = "claim_abort"
	AsyncInoutPlanStepClaimLostV4       = "claim_lost"
	AsyncInoutPlanStepValidateV4        = "validate_writeback"
	AsyncInoutPlanStepWritebackV4       = "writeback"
	AsyncInoutPlanStepPublishCommitV4   = "publish_committed"
	AsyncInoutPlanStepClearShadowV4     = "clear_shadow"
	AsyncInoutPlanStepCleanShadowV4     = "clean_shadow"
	AsyncInoutPlanStepResolveCarrierV4  = "resolve_carrier"
	AsyncInoutPlanStepPublishAbortV4    = "publish_aborted"
	AsyncInoutPlanStepCloseBeginV4      = "close_begin"
	AsyncInoutPlanStepReleaseLeavesV4   = "release_pointer_leases"
	AsyncInoutPlanStepCloseEndV4        = "close_end"
	AsyncInoutPlanStepOutcomeObservedV4 = "outcome_observed"
	AsyncInoutPlanStepOutcomeDroppedV4  = "outcome_dropped"
	AsyncInoutPlanStepParentReleaseV4   = "parent_release"

	AsyncInoutPlanActorParentV4    = "parent"
	AsyncInoutPlanActorChildV4     = "child"
	AsyncInoutPlanActorCancellerV4 = "canceller"
	AsyncInoutPlanActorRuntimeV4   = "runtime"

	// AsyncInoutPlanClaimSequenceV4 is the symbolic commit_sequence of the one
	// winning claim of a call. The runtime assigns the next nonwrapping value.
	AsyncInoutPlanClaimSequenceV4 = uint64(1)

	asyncInoutPlanErrorPrefixV4 = "async inout suspension plan v4: "
)

// AsyncInoutPlanStaleKindsV4 are the resume identities a stale resume detects.
var AsyncInoutPlanStaleKindsV4 = []string{"lease", "parent", "child", "slot", "task"}

// AsyncInoutPlanChildFrameStoresV4 is everything the child frame stores for the
// inout slot: the lease identity and the shadow Int, never parent authority.
var AsyncInoutPlanChildFrameStoresV4 = []string{"lease_handle", "lease_generation", "shadow_Int"}

// AsyncInoutSuspensionPlanStepV4 is one ordered step. From and To are lease
// states; both equal the current state for a step that changes no state.
// SlotFlags is the shadow slot flag byte after the step.
type AsyncInoutSuspensionPlanStepV4 struct {
	Kind          string `json:"kind"`
	Actor         string `json:"actor"`
	From          uint32 `json:"from"`
	To            uint32 `json:"to"`
	Sequence      uint64 `json:"sequence,omitempty"`
	Await         int    `json:"await,omitempty"`
	SlotFlags     uint8  `json:"slot_flags"`
	SlotDigest    string `json:"slot_digest,omitempty"`
	CarrierDigest string `json:"carrier_digest,omitempty"`
	Bytes         uint32 `json:"bytes,omitempty"`
	Count         int    `json:"count,omitempty"`
	Detail        string `json:"detail,omitempty"`
}

// AsyncInoutSuspensionPlanPathV4 is one terminal case of one call.
type AsyncInoutSuspensionPlanPathV4 struct {
	Name    string                           `json:"name"`
	Outcome string                           `json:"outcome"`
	Steps   []AsyncInoutSuspensionPlanStepV4 `json:"steps"`
}

// AsyncInoutSuspensionPlanV4 is the full unselected terminal plan.
type AsyncInoutSuspensionPlanV4 struct {
	Schema            string                           `json:"schema"`
	Status            string                           `json:"status"`
	Selection         string                           `json:"selection"`
	CertificateDigest string                           `json:"certificate_digest"`
	FunctionID        string                           `json:"function_id"`
	SourceSlotDigest  string                           `json:"source_slot_digest"`
	CarrierDigest     string                           `json:"carrier_digest"`
	ValueBytes        uint32                           `json:"value_bytes"`
	FrameSlotBytes    int                              `json:"frame_slot_bytes"`
	Awaits            int                              `json:"awaits"`
	PointerLeaves     int                              `json:"pointer_leaves"`
	ChildFrameStores  []string                         `json:"child_frame_stores"`
	Paths             []AsyncInoutSuspensionPlanPathV4 `json:"paths"`
	Digest            string                           `json:"digest"`
}

// PlanAsyncInoutSuspensionV4 builds the terminal plan of one certificate.
func PlanAsyncInoutSuspensionV4(
	certificate semantics.AsyncInoutSuspensionCertificateV4,
) (AsyncInoutSuspensionPlanV4, error) {
	if err := semantics.VerifyAsyncInoutSuspensionCertificateIntegrityV4(certificate); err != nil {
		return AsyncInoutSuspensionPlanV4{}, asyncInoutPlanErrorV4("certificate: " + err.Error())
	}
	plan := AsyncInoutSuspensionPlanV4{
		Schema:            AsyncInoutSuspensionPlanSchemaV4,
		Status:            runtimeabi.AsyncInoutLeaseStatusV4,
		Selection:         runtimeabi.AsyncInoutLeaseSelectionV4,
		CertificateDigest: certificate.Digest,
		FunctionID:        certificate.Call.FunctionID,
		SourceSlotDigest:  certificate.Slot.SourceSlotDigest,
		CarrierDigest:     certificate.Carrier.TypedCarrierDigest,
		ValueBytes:        certificate.Slot.ValueBytes,
		FrameSlotBytes:    certificate.Shadow.FrameSlotBytes,
		Awaits:            len(certificate.Call.Awaits),
		PointerLeaves:     len(certificate.Carrier.PointerLeaves),
		ChildFrameStores:  append([]string(nil), AsyncInoutPlanChildFrameStoresV4...),
	}
	for _, name := range AsyncInoutPlanPathNamesV4(plan.Awaits) {
		path, err := asyncInoutPlanPathV4(plan, name)
		if err != nil {
			return AsyncInoutSuspensionPlanV4{}, err
		}
		plan.Paths = append(plan.Paths, path)
	}
	digest, err := asyncInoutPlanDigestV4(plan)
	if err != nil {
		return AsyncInoutSuspensionPlanV4{}, err
	}
	plan.Digest = digest
	return plan, nil
}

// AsyncInoutPlanPathNamesV4 lists every terminal case of a call with the given
// number of suspension points.
func AsyncInoutPlanPathNamesV4(awaits int) []string {
	names := []string{AsyncInoutPlanPathSuccessV4}
	for ordinal := 1; ordinal <= awaits; ordinal++ {
		names = append(names, fmt.Sprintf("%s%d", AsyncInoutPlanPathFailureBeforeV4, ordinal),
			fmt.Sprintf("%s%d", AsyncInoutPlanPathFailureAfterV4, ordinal))
	}
	names = append(names, AsyncInoutPlanPathCancelBeforeV4, AsyncInoutPlanPathCancelAfterV4,
		AsyncInoutPlanPathRaceCommitV4, AsyncInoutPlanPathRaceCancelV4,
		AsyncInoutPlanPathParentUnwindV4, AsyncInoutPlanPathUnobservedV4)
	for _, kind := range AsyncInoutPlanStaleKindsV4 {
		names = append(names, AsyncInoutPlanPathStalePrefixV4+kind)
	}
	return names
}

// asyncInoutPlanBuilderV4 appends steps and tracks the lease state, the
// shadow flags, and the claimed sequence.
type asyncInoutPlanBuilderV4 struct {
	plan     AsyncInoutSuspensionPlanV4
	steps    []AsyncInoutSuspensionPlanStepV4
	state    uint32
	flags    uint8
	sequence uint64
}

func (b *asyncInoutPlanBuilderV4) add(
	kind, actor string,
	to uint32,
) *AsyncInoutSuspensionPlanStepV4 {
	switch kind {
	case AsyncInoutPlanStepCommitShadowV4:
		b.flags = runtimeabi.AsyncInoutSlotFlagInitializedV4
	case AsyncInoutPlanStepShadowWriteV4:
		b.flags |= runtimeabi.AsyncInoutSlotFlagDirtyV4
	case AsyncInoutPlanStepClearShadowV4, AsyncInoutPlanStepCleanShadowV4:
		b.flags = 0
	case AsyncInoutPlanStepClaimCommitV4, AsyncInoutPlanStepClaimAbortV4:
		b.sequence = AsyncInoutPlanClaimSequenceV4
	}
	b.steps = append(b.steps, AsyncInoutSuspensionPlanStepV4{Kind: kind, Actor: actor,
		From: b.state, To: to, Sequence: b.sequence, SlotFlags: b.flags})
	b.state = to
	return &b.steps[len(b.steps)-1]
}

func (b *asyncInoutPlanBuilderV4) stay(kind, actor string) *AsyncInoutSuspensionPlanStepV4 {
	return b.add(kind, actor, b.state)
}

func (b *asyncInoutPlanBuilderV4) prefix() {
	b.add(AsyncInoutPlanStepPrepareV4, AsyncInoutPlanActorParentV4,
		runtimeabi.AsyncInoutLeaseStatePreparedV4)
	shadow := b.add(AsyncInoutPlanStepCommitShadowV4, AsyncInoutPlanActorParentV4,
		runtimeabi.AsyncInoutLeaseStateActiveV4)
	shadow.SlotDigest, shadow.Bytes = b.plan.SourceSlotDigest, uint32(b.plan.FrameSlotBytes)
	b.stay(AsyncInoutPlanStepExcludeCallerV4, AsyncInoutPlanActorParentV4)
	b.stay(AsyncInoutPlanStepPublishV4, AsyncInoutPlanActorParentV4)
}

func (b *asyncInoutPlanBuilderV4) suspend(ordinal int) {
	b.stay(AsyncInoutPlanStepSuspendV4, AsyncInoutPlanActorChildV4).Await = ordinal
}

func (b *asyncInoutPlanBuilderV4) resume(ordinal int) {
	b.stay(AsyncInoutPlanStepResumeV4, AsyncInoutPlanActorChildV4).Await = ordinal
}

func (b *asyncInoutPlanBuilderV4) awaits(through int) {
	for ordinal := 1; ordinal <= through; ordinal++ {
		b.suspend(ordinal)
		b.resume(ordinal)
	}
}

func (b *asyncInoutPlanBuilderV4) shadowWrite() {
	b.stay(AsyncInoutPlanStepShadowWriteV4, AsyncInoutPlanActorChildV4).Bytes = b.plan.ValueBytes
}

func (b *asyncInoutPlanBuilderV4) closeTail(observed bool) {
	b.add(AsyncInoutPlanStepCloseBeginV4, AsyncInoutPlanActorRuntimeV4,
		runtimeabi.AsyncInoutLeaseStateClosingV4)
	b.stay(AsyncInoutPlanStepReleaseLeavesV4, AsyncInoutPlanActorRuntimeV4).Count =
		b.plan.PointerLeaves
	b.add(AsyncInoutPlanStepCloseEndV4, AsyncInoutPlanActorRuntimeV4,
		runtimeabi.AsyncInoutLeaseStateClosedV4)
	outcome := AsyncInoutPlanStepOutcomeObservedV4
	if !observed {
		outcome = AsyncInoutPlanStepOutcomeDroppedV4
	}
	b.stay(outcome, AsyncInoutPlanActorParentV4).CarrierDigest = b.plan.CarrierDigest
	b.stay(AsyncInoutPlanStepParentReleaseV4, AsyncInoutPlanActorParentV4)
}

func (b *asyncInoutPlanBuilderV4) commitClaim() {
	b.add(AsyncInoutPlanStepClaimCommitV4, AsyncInoutPlanActorChildV4,
		runtimeabi.AsyncInoutLeaseStateCommittingV4)
}

func (b *asyncInoutPlanBuilderV4) commitTail(observed bool) {
	validate := b.stay(AsyncInoutPlanStepValidateV4, AsyncInoutPlanActorChildV4)
	validate.SlotDigest = b.plan.SourceSlotDigest
	writeback := b.stay(AsyncInoutPlanStepWritebackV4, AsyncInoutPlanActorChildV4)
	writeback.SlotDigest, writeback.Bytes = b.plan.SourceSlotDigest, b.plan.ValueBytes
	b.add(AsyncInoutPlanStepPublishCommitV4, AsyncInoutPlanActorChildV4,
		runtimeabi.AsyncInoutLeaseStateCommittedV4)
	b.stay(AsyncInoutPlanStepClearShadowV4, AsyncInoutPlanActorChildV4)
	b.closeTail(observed)
}

func (b *asyncInoutPlanBuilderV4) abortClaim(actor string) {
	b.add(AsyncInoutPlanStepClaimAbortV4, actor, runtimeabi.AsyncInoutLeaseStateAbortingV4)
}

func (b *asyncInoutPlanBuilderV4) abortTail(observed bool) {
	b.stay(AsyncInoutPlanStepCleanShadowV4, AsyncInoutPlanActorRuntimeV4)
	b.stay(AsyncInoutPlanStepResolveCarrierV4, AsyncInoutPlanActorRuntimeV4).CarrierDigest =
		b.plan.CarrierDigest
	b.add(AsyncInoutPlanStepPublishAbortV4, AsyncInoutPlanActorRuntimeV4,
		runtimeabi.AsyncInoutLeaseStateAbortedV4)
	b.closeTail(observed)
}

func asyncInoutPlanPathV4(
	plan AsyncInoutSuspensionPlanV4,
	name string,
) (AsyncInoutSuspensionPlanPathV4, error) {
	b := asyncInoutPlanBuilderV4{plan: plan}
	b.prefix()
	outcome := AsyncInoutPlanOutcomeAbortedV4
	ordinal := 0
	switch {
	case name == AsyncInoutPlanPathSuccessV4 || name == AsyncInoutPlanPathUnobservedV4:
		b.awaits(plan.Awaits)
		b.shadowWrite()
		b.commitClaim()
		b.commitTail(name == AsyncInoutPlanPathSuccessV4)
		outcome = AsyncInoutPlanOutcomeCommittedV4
	case asyncInoutPlanOrdinalV4(name, AsyncInoutPlanPathFailureBeforeV4, plan.Awaits, &ordinal):
		b.awaits(ordinal - 1)
		b.stay(AsyncInoutPlanStepSegmentFailV4, AsyncInoutPlanActorChildV4).Await = ordinal
		b.abortClaim(AsyncInoutPlanActorChildV4)
		b.abortTail(true)
	case asyncInoutPlanOrdinalV4(name, AsyncInoutPlanPathFailureAfterV4, plan.Awaits, &ordinal):
		b.awaits(ordinal)
		b.stay(AsyncInoutPlanStepSegmentFailV4, AsyncInoutPlanActorChildV4).Await = ordinal
		b.abortClaim(AsyncInoutPlanActorChildV4)
		b.abortTail(true)
	case name == AsyncInoutPlanPathCancelBeforeV4:
		b.suspend(1)
		b.stay(AsyncInoutPlanStepCancelV4, AsyncInoutPlanActorCancellerV4)
		b.abortClaim(AsyncInoutPlanActorCancellerV4)
		b.abortTail(true)
	case name == AsyncInoutPlanPathCancelAfterV4:
		b.awaits(plan.Awaits)
		b.shadowWrite()
		b.stay(AsyncInoutPlanStepCancelV4, AsyncInoutPlanActorCancellerV4)
		b.abortClaim(AsyncInoutPlanActorCancellerV4)
		b.abortTail(true)
	case name == AsyncInoutPlanPathRaceCommitV4:
		b.awaits(plan.Awaits)
		b.shadowWrite()
		b.stay(AsyncInoutPlanStepCancelV4, AsyncInoutPlanActorCancellerV4)
		b.commitClaim()
		b.stay(AsyncInoutPlanStepClaimLostV4, AsyncInoutPlanActorCancellerV4)
		b.commitTail(true)
		outcome = AsyncInoutPlanOutcomeCommittedV4
	case name == AsyncInoutPlanPathRaceCancelV4:
		b.awaits(plan.Awaits)
		b.shadowWrite()
		b.stay(AsyncInoutPlanStepCancelV4, AsyncInoutPlanActorCancellerV4)
		b.abortClaim(AsyncInoutPlanActorCancellerV4)
		b.stay(AsyncInoutPlanStepClaimLostV4, AsyncInoutPlanActorChildV4)
		b.abortTail(true)
	case name == AsyncInoutPlanPathParentUnwindV4:
		b.suspend(1)
		b.stay(AsyncInoutPlanStepParentUnwindV4, AsyncInoutPlanActorParentV4)
		b.stay(AsyncInoutPlanStepCancelV4, AsyncInoutPlanActorParentV4)
		b.abortClaim(AsyncInoutPlanActorParentV4)
		b.abortTail(false)
	case strings.HasPrefix(name, AsyncInoutPlanPathStalePrefixV4) &&
		asyncInoutPlanContainsV4(AsyncInoutPlanStaleKindsV4,
			strings.TrimPrefix(name, AsyncInoutPlanPathStalePrefixV4)):
		b.suspend(1)
		stale := b.stay(AsyncInoutPlanStepStaleV4, AsyncInoutPlanActorRuntimeV4)
		stale.Await, stale.Detail = 1, strings.TrimPrefix(name, AsyncInoutPlanPathStalePrefixV4)
		b.abortClaim(AsyncInoutPlanActorRuntimeV4)
		b.abortTail(true)
	default:
		return AsyncInoutSuspensionPlanPathV4{}, asyncInoutPlanErrorV4("unknown path " + name)
	}
	return AsyncInoutSuspensionPlanPathV4{Name: name, Outcome: outcome, Steps: b.steps}, nil
}

func asyncInoutPlanOrdinalV4(name, prefix string, awaits int, ordinal *int) bool {
	if !strings.HasPrefix(name, prefix) {
		return false
	}
	value := 0
	if _, err := fmt.Sscanf(strings.TrimPrefix(name, prefix), "%d", &value); err != nil ||
		value < 1 || value > awaits || fmt.Sprintf("%s%d", prefix, value) != name {
		return false
	}
	*ordinal = value
	return true
}

func asyncInoutPlanContainsV4(items []string, item string) bool {
	for _, candidate := range items {
		if candidate == item {
			return true
		}
	}
	return false
}

// ValidateAsyncInoutSuspensionPlanV4 checks the certificate, the plan header,
// its digest, every path, and the exact replay.
func ValidateAsyncInoutSuspensionPlanV4(
	certificate semantics.AsyncInoutSuspensionCertificateV4,
	plan AsyncInoutSuspensionPlanV4,
) error {
	if err := semantics.VerifyAsyncInoutSuspensionCertificateIntegrityV4(certificate); err != nil {
		return asyncInoutPlanErrorV4("certificate: " + err.Error())
	}
	switch {
	case plan.Schema != AsyncInoutSuspensionPlanSchemaV4:
		return asyncInoutPlanErrorV4("schema differs")
	case plan.Status != runtimeabi.AsyncInoutLeaseStatusV4 ||
		plan.Selection != runtimeabi.AsyncInoutLeaseSelectionV4:
		return asyncInoutPlanErrorV4("plan is not an unselected contract")
	case plan.CertificateDigest != certificate.Digest:
		return asyncInoutPlanErrorV4("certificate digest differs")
	case plan.SourceSlotDigest != certificate.Slot.SourceSlotDigest:
		return asyncInoutPlanErrorV4("source slot digest differs")
	case plan.CarrierDigest != certificate.Carrier.TypedCarrierDigest:
		return asyncInoutPlanErrorV4("typed carrier digest differs")
	}
	if err := asyncInoutPlanChildFrameV4(plan.ChildFrameStores); err != nil {
		return err
	}
	digest, err := asyncInoutPlanDigestV4(plan)
	if err != nil {
		return err
	}
	if digest != plan.Digest {
		return asyncInoutPlanErrorV4("plan digest differs")
	}
	seen := map[string]bool{}
	for _, path := range plan.Paths {
		if seen[path.Name] {
			return asyncInoutPlanErrorV4("path " + path.Name + " repeats")
		}
		seen[path.Name] = true
		if err := asyncInoutPlanValidatePathV4(plan, path); err != nil {
			return fmt.Errorf("%spath %s: %w", asyncInoutPlanErrorPrefixV4, path.Name, err)
		}
	}
	rebuilt, err := PlanAsyncInoutSuspensionV4(certificate)
	if err != nil {
		return err
	}
	if !reflect.DeepEqual(rebuilt, plan) {
		return asyncInoutPlanErrorV4("plan differs from exact replay")
	}
	return nil
}

func asyncInoutPlanChildFrameV4(stores []string) error {
	for _, store := range stores {
		if asyncInoutPlanContainsV4(semantics.AsyncInoutSuspensionChildFrameForbiddenV4, store) {
			return asyncInoutPlanErrorV4("child frame stores forbidden " + store)
		}
	}
	if !reflect.DeepEqual(stores, AsyncInoutPlanChildFrameStoresV4) {
		return asyncInoutPlanErrorV4("child frame stores differ from lease identity and shadow")
	}
	return nil
}

// asyncInoutPlanCauseV4 reports whether a step forces the abort claim.
func asyncInoutPlanCauseV4(kind string) bool {
	switch kind {
	case AsyncInoutPlanStepSegmentFailV4, AsyncInoutPlanStepStaleV4,
		AsyncInoutPlanStepParentUnwindV4:
		return true
	}
	return false
}

func asyncInoutPlanValidatePathV4(
	plan AsyncInoutSuspensionPlanV4,
	path AsyncInoutSuspensionPlanPathV4,
) error {
	steps := path.Steps
	if len(steps) == 0 {
		return errors.New("path has no step")
	}
	claims, writebacks, releases, outcomes, leafReleases := 0, 0, 0, 0, 0
	for _, step := range steps {
		switch step.Kind {
		case AsyncInoutPlanStepClaimCommitV4, AsyncInoutPlanStepClaimAbortV4:
			claims++
		case AsyncInoutPlanStepWritebackV4:
			writebacks++
		case AsyncInoutPlanStepParentReleaseV4:
			releases++
		case AsyncInoutPlanStepOutcomeObservedV4, AsyncInoutPlanStepOutcomeDroppedV4:
			outcomes++
		case AsyncInoutPlanStepReleaseLeavesV4:
			leafReleases++
		}
	}
	last := steps[len(steps)-1]
	switch {
	case claims != 1:
		return fmt.Errorf("%d terminal claims, want exactly one commit or abort", claims)
	case releases != 1 || last.Kind != AsyncInoutPlanStepParentReleaseV4:
		return errors.New("parent release is not the one last step")
	case last.From != runtimeabi.AsyncInoutLeaseStateClosedV4 ||
		last.To != runtimeabi.AsyncInoutLeaseStateClosedV4:
		return errors.New("parent released before the lease is CLOSED")
	case outcomes != 1 || leafReleases != 1:
		return errors.New("outcome or pointer lease release is not exactly once")
	case writebacks > 1:
		return errors.New("writeback repeats")
	}

	state, flags, sequence := runtimeabi.AsyncInoutLeaseStateEmptyV4, uint8(0), uint64(0)
	claim, cause, cancel, validated, lost := "", "", false, false, false
	nextSuspend, resumed := 1, 0
	for index, step := range steps {
		where := fmt.Sprintf("step %d %s", index, step.Kind)
		if step.From != state {
			return fmt.Errorf("%s starts in state %d, want %d", where, step.From, state)
		}
		if step.From != step.To {
			if err := runtimeabi.ValidateAsyncInoutLeaseTransitionV4(step.From,
				step.To); err != nil {
				return fmt.Errorf("%s: %w", where, err)
			}
		}
		switch step.Kind {
		case AsyncInoutPlanStepCommitShadowV4:
			flags = runtimeabi.AsyncInoutSlotFlagInitializedV4
		case AsyncInoutPlanStepShadowWriteV4:
			flags |= runtimeabi.AsyncInoutSlotFlagDirtyV4
		case AsyncInoutPlanStepClearShadowV4, AsyncInoutPlanStepCleanShadowV4:
			flags = 0
		}
		if step.SlotFlags != flags {
			return fmt.Errorf("%s slot flags %d, want %d", where, step.SlotFlags, flags)
		}
		isClaim := step.Kind == AsyncInoutPlanStepClaimCommitV4 ||
			step.Kind == AsyncInoutPlanStepClaimAbortV4
		if isClaim {
			sequence = AsyncInoutPlanClaimSequenceV4
		}
		if step.Sequence != sequence {
			return fmt.Errorf("%s sequence %d, want %d", where, step.Sequence, sequence)
		}
		switch step.Kind {
		case AsyncInoutPlanStepPrepareV4:
			if index != 0 || step.To != runtimeabi.AsyncInoutLeaseStatePreparedV4 {
				return fmt.Errorf("%s is not the first edge to PREPARED", where)
			}
		case AsyncInoutPlanStepCommitShadowV4:
			if step.To != runtimeabi.AsyncInoutLeaseStateActiveV4 ||
				step.SlotDigest != plan.SourceSlotDigest ||
				int(step.Bytes) != plan.FrameSlotBytes {
				return fmt.Errorf("%s does not copy into the bound %d-byte slot", where,
					plan.FrameSlotBytes)
			}
		case AsyncInoutPlanStepExcludeCallerV4, AsyncInoutPlanStepPublishV4:
			if state != runtimeabi.AsyncInoutLeaseStateActiveV4 {
				return fmt.Errorf("%s before the lease is ACTIVE", where)
			}
		case AsyncInoutPlanStepSuspendV4:
			if step.Await != nextSuspend || resumed != nextSuspend-1 || claim != "" ||
				step.Await > plan.Awaits {
				return fmt.Errorf("%s ordinal %d out of order", where, step.Await)
			}
			nextSuspend++
		case AsyncInoutPlanStepResumeV4:
			if step.Await != resumed+1 || step.Await != nextSuspend-1 || claim != "" {
				return fmt.Errorf("%s ordinal %d out of order", where, step.Await)
			}
			resumed++
		case AsyncInoutPlanStepShadowWriteV4:
			if resumed != plan.Awaits || claim != "" || step.Bytes != plan.ValueBytes ||
				state != runtimeabi.AsyncInoutLeaseStateActiveV4 {
				return fmt.Errorf("%s is not one full write after the last resume", where)
			}
		case AsyncInoutPlanStepSegmentFailV4, AsyncInoutPlanStepStaleV4,
			AsyncInoutPlanStepParentUnwindV4:
			if claim != "" {
				return fmt.Errorf("%s after the terminal claim", where)
			}
			cause = step.Kind
		case AsyncInoutPlanStepCancelV4:
			if claim != "" {
				return fmt.Errorf("%s after the terminal claim", where)
			}
			cancel = true
		case AsyncInoutPlanStepClaimCommitV4:
			if step.From != runtimeabi.AsyncInoutLeaseStateActiveV4 ||
				flags != runtimeabi.AsyncInoutSlotFlagInitializedV4|
					runtimeabi.AsyncInoutSlotFlagDirtyV4 {
				return fmt.Errorf("%s without an initialized DIRTY shadow", where)
			}
			// A failed, stale, or unwound call never commits its shadow.
			if asyncInoutPlanCauseV4(cause) {
				return fmt.Errorf("%s after %s: failure never writes back", where, cause)
			}
			claim = step.Kind
		case AsyncInoutPlanStepClaimAbortV4:
			if step.From != runtimeabi.AsyncInoutLeaseStateActiveV4 {
				return fmt.Errorf("%s not from ACTIVE", where)
			}
			if cause == "" && !cancel {
				return fmt.Errorf("%s without a failure, cancel, stale, or unwind cause", where)
			}
			claim = step.Kind
		case AsyncInoutPlanStepClaimLostV4:
			if claim == "" || lost || !cancel {
				return fmt.Errorf("%s without a racing winner", where)
			}
			lost = true
		case AsyncInoutPlanStepValidateV4:
			if claim != AsyncInoutPlanStepClaimCommitV4 ||
				state != runtimeabi.AsyncInoutLeaseStateCommittingV4 ||
				step.SlotDigest != plan.SourceSlotDigest {
				return fmt.Errorf("%s outside the bound COMMITTING slot", where)
			}
			validated = true
		case AsyncInoutPlanStepWritebackV4:
			switch {
			case claim != AsyncInoutPlanStepClaimCommitV4:
				return fmt.Errorf("%s without a commit claim", where)
			case !validated || state != runtimeabi.AsyncInoutLeaseStateCommittingV4:
				return fmt.Errorf("%s before validation in COMMITTING", where)
			case step.SlotDigest != plan.SourceSlotDigest:
				return fmt.Errorf("%s from a sibling slot", where)
			case step.Bytes != plan.ValueBytes:
				return fmt.Errorf("%s stores %d bytes, want the whole %d-byte value", where,
					step.Bytes, plan.ValueBytes)
			}
		case AsyncInoutPlanStepPublishCommitV4:
			if writebacks != 1 || step.To != runtimeabi.AsyncInoutLeaseStateCommittedV4 {
				return fmt.Errorf("%s without the one writeback", where)
			}
		case AsyncInoutPlanStepResolveCarrierV4, AsyncInoutPlanStepOutcomeObservedV4,
			AsyncInoutPlanStepOutcomeDroppedV4:
			if step.CarrierDigest != plan.CarrierDigest {
				return fmt.Errorf("%s through a wrong typed carrier", where)
			}
			if step.Kind != AsyncInoutPlanStepResolveCarrierV4 &&
				state != runtimeabi.AsyncInoutLeaseStateClosedV4 {
				return fmt.Errorf("%s before the lease is CLOSED", where)
			}
		case AsyncInoutPlanStepReleaseLeavesV4:
			if state != runtimeabi.AsyncInoutLeaseStateClosingV4 ||
				step.Count != plan.PointerLeaves {
				return fmt.Errorf("%s releases %d of %d pointer leases outside CLOSING", where,
					step.Count, plan.PointerLeaves)
			}
		case AsyncInoutPlanStepCleanShadowV4, AsyncInoutPlanStepClearShadowV4,
			AsyncInoutPlanStepPublishAbortV4, AsyncInoutPlanStepCloseBeginV4,
			AsyncInoutPlanStepCloseEndV4, AsyncInoutPlanStepParentReleaseV4:
		default:
			return fmt.Errorf("%s is an unknown step", where)
		}
		state = step.To
	}
	wantWriteback := 0
	outcome := AsyncInoutPlanOutcomeAbortedV4
	if claim == AsyncInoutPlanStepClaimCommitV4 {
		wantWriteback, outcome = 1, AsyncInoutPlanOutcomeCommittedV4
	}
	switch {
	case writebacks != wantWriteback:
		return fmt.Errorf("%d writebacks for claim %s", writebacks, claim)
	case path.Outcome != outcome:
		return fmt.Errorf("outcome %s, want %s", path.Outcome, outcome)
	case cancel && claim == AsyncInoutPlanStepClaimCommitV4 && !lost:
		return errors.New("a cancel request neither won nor lost its claim")
	}
	return nil
}

func asyncInoutPlanDigestV4(plan AsyncInoutSuspensionPlanV4) (string, error) {
	plan.Digest = ""
	raw, err := json.Marshal(plan)
	if err != nil {
		return "", fmt.Errorf("%sdigest: %w", asyncInoutPlanErrorPrefixV4, err)
	}
	return runtimeabi.AsyncInoutLeaseDigestTextV4("plan", string(raw)), nil
}

func asyncInoutPlanErrorV4(message string) error {
	return errors.New(asyncInoutPlanErrorPrefixV4 + message)
}
