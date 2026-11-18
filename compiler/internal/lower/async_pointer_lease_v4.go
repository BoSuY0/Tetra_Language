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

// The D4-P9 pure terminal plan of async_pointer_borrow_successor_v4.md
// section "Prepare, resume, and terminal protocol" for one certified pointer
// lease. Each path lists the lease, claim, resume, access, close, and parent
// release steps of one terminal case in order. The lease is ACTIVE before the
// suspension is published, so every path except the race loser wins one claim
// and closes the lease before the parent releases the allocation. Cancellation
// before candidate publication and parent unwind have no outer carrier to clean;
// the other paths commit one child candidate first. It emits no code, selects
// no runtime, and has no production caller.

const (
	AsyncPointerLeasePlanSchemaV4 = "tetra.async-pointer-lease-plan.v4"

	AsyncPointerLeasePathSuccessV4        = "success_transfer"
	AsyncPointerLeasePathFailureV4        = "source_failure"
	AsyncPointerLeasePathCancelBeforeV4   = "cancel_before_candidate"
	AsyncPointerLeasePathCancelAfterV4    = "cancel_after_candidate"
	AsyncPointerLeasePathParentUnwindV4   = "parent_unwind"
	AsyncPointerLeasePathUnobservedV4     = "unobserved_result"
	AsyncPointerLeasePathStaleResumeV4    = "stale_resume"
	AsyncPointerLeasePathRaceLoserV4      = "race_loser"
	AsyncPointerLeaseStepPrepareV4        = "prepare"
	AsyncPointerLeaseStepCommitV4         = "commit_active"
	AsyncPointerLeaseStepSuspendV4        = "publish_suspension"
	AsyncPointerLeaseStepCandidateV4      = "commit_candidate"
	AsyncPointerLeaseStepClaimV4          = "win_claim"
	AsyncPointerLeaseStepLoseClaimV4      = "lose_claim"
	AsyncPointerLeaseStepRefuseStaleV4    = "refuse_stale_before_user_code"
	AsyncPointerLeaseStepExcludeReadersV4 = "exclude_readers"
	AsyncPointerLeaseStepCleanCarrierV4   = "clean_outer_carrier"
	AsyncPointerLeaseStepAdoptReaderV4    = "adopt_sole_reader"
	AsyncPointerLeaseStepTransferV4       = "transfer_same_lease"
	AsyncPointerLeaseStepReacquirePairV4  = "reacquire_task_pair"
	AsyncPointerLeaseStepMaterializeCapV4 = "materialize_resume_cap"
	AsyncPointerLeaseStepAccessV4         = "user_access"
	AsyncPointerLeaseStepPublishFailureV4 = "publish_failure_without_pointer"
	AsyncPointerLeaseStepCloseBeginV4     = "close_begin"
	AsyncPointerLeaseStepCloseEndV4       = "close_end"
	AsyncPointerLeaseStepParentReleaseV4  = "parent_release"
	AsyncPointerLeaseActorParentV4        = "parent"
	AsyncPointerLeaseActorChildV4         = "child"
	AsyncPointerLeaseActorRuntimeV4       = "runtime"
	AsyncPointerLeaseActorContinuationV4  = "continuation"
	asyncPointerLeasePlanErrorPrefixV4    = "async pointer lease plan v4: "
)

// AsyncPointerLeasePlanStepV4 is one ordered step. From and To are lease
// states; both equal the current state for a step that changes no state.
type AsyncPointerLeasePlanStepV4 struct {
	Kind        string `json:"kind"`
	Actor       string `json:"actor"`
	From        uint32 `json:"from"`
	To          uint32 `json:"to"`
	AccessStart uint64 `json:"access_start,omitempty"`
	Width       uint64 `json:"width,omitempty"`
	Write       bool   `json:"write,omitempty"`
}

// AsyncPointerLeasePlanPathV4 is one terminal case.
type AsyncPointerLeasePlanPathV4 struct {
	Name  string                        `json:"name"`
	Steps []AsyncPointerLeasePlanStepV4 `json:"steps"`
}

// AsyncPointerLeasePlanV4 is the full unselected terminal plan.
type AsyncPointerLeasePlanV4 struct {
	Schema               string                        `json:"schema"`
	Status               string                        `json:"status"`
	Selection            string                        `json:"selection"`
	CertificateDigest    string                        `json:"certificate_digest"`
	FunctionID           string                        `json:"function_id"`
	CarrierKind          string                        `json:"carrier_kind"`
	OffsetBytes          uint64                        `json:"offset_bytes"`
	LimitOffsetExclusive uint64                        `json:"limit_offset_exclusive"`
	AccessFlags          uint32                        `json:"access_flags"`
	Paths                []AsyncPointerLeasePlanPathV4 `json:"paths"`
	Digest               string                        `json:"digest"`
}

// PlanAsyncPointerLeaseV4 builds the terminal plan of one certificate.
func PlanAsyncPointerLeaseV4(
	certificate semantics.AsyncPointerLeaseCertificateV4,
) (AsyncPointerLeasePlanV4, error) {
	if err := asyncPointerLeasePlanCertificateV4(certificate); err != nil {
		return AsyncPointerLeasePlanV4{}, err
	}
	plan := AsyncPointerLeasePlanV4{
		Schema:               AsyncPointerLeasePlanSchemaV4,
		Status:               runtimeabi.AsyncPointerLeaseStatusV4,
		Selection:            runtimeabi.AsyncPointerLeaseSelectionV4,
		CertificateDigest:    certificate.Digest,
		FunctionID:           certificate.FunctionID,
		CarrierKind:          certificate.Carrier.Kind,
		OffsetBytes:          certificate.OffsetBytes,
		LimitOffsetExclusive: certificate.LimitOffsetExclusive,
		AccessFlags:          certificate.AccessFlags,
	}
	names := []string{AsyncPointerLeasePathSuccessV4}
	if certificate.TargetThrows {
		names = append(names, AsyncPointerLeasePathFailureV4)
	}
	names = append(names, AsyncPointerLeasePathCancelBeforeV4, AsyncPointerLeasePathCancelAfterV4,
		AsyncPointerLeasePathParentUnwindV4, AsyncPointerLeasePathUnobservedV4,
		AsyncPointerLeasePathStaleResumeV4, AsyncPointerLeasePathRaceLoserV4)
	for _, name := range names {
		plan.Paths = append(plan.Paths, asyncPointerLeasePlanPathV4(certificate, name))
	}
	digest, err := asyncPointerLeasePlanDigestV4(plan)
	if err != nil {
		return AsyncPointerLeasePlanV4{}, err
	}
	plan.Digest = digest
	return plan, nil
}

func asyncPointerLeasePlanCertificateV4(
	certificate semantics.AsyncPointerLeaseCertificateV4,
) error {
	switch {
	case certificate.Schema != semantics.AsyncPointerLeaseCertificateSchemaV4:
		return asyncPointerLeasePlanErrorV4("certificate schema differs")
	case certificate.Status != runtimeabi.AsyncPointerLeaseStatusV4 ||
		certificate.Selection != runtimeabi.AsyncPointerLeaseSelectionV4:
		return asyncPointerLeasePlanErrorV4("certificate is not an unselected contract")
	case !strings.HasPrefix(certificate.Digest, "sha256:"):
		return asyncPointerLeasePlanErrorV4("certificate digest is missing")
	}
	// A forged certificate with a stale digest must not plan: recompute it.
	if err := semantics.VerifyAsyncPointerLeaseCertificateIntegrityV4(certificate); err != nil {
		return asyncPointerLeasePlanErrorV4("certificate: " + err.Error())
	}
	switch {
	case certificate.OffsetBytes >= certificate.LimitOffsetExclusive:
		return asyncPointerLeasePlanErrorV4("certificate bounds are empty")
	case certificate.ResumePair != semantics.AsyncPointerLeaseResumePairV4 ||
		certificate.ReleasePlan != semantics.AsyncPointerLeaseReleasePlanV4:
		return asyncPointerLeasePlanErrorV4("certificate resume or release rule differs")
	}
	if err := runtimeabi.ValidateAsyncPointerCarrierLayoutV4(certificate.Carrier); err != nil {
		return err
	}
	return nil
}

func asyncPointerLeasePlanPathV4(
	certificate semantics.AsyncPointerLeaseCertificateV4,
	name string,
) AsyncPointerLeasePlanPathV4 {
	const (
		empty       = runtimeabi.AsyncPointerLeaseStateEmptyV4
		prepared    = runtimeabi.AsyncPointerLeaseStatePreparedV4
		active      = runtimeabi.AsyncPointerLeaseStateActiveV4
		transferred = runtimeabi.AsyncPointerLeaseStateTransferredV4
		closing     = runtimeabi.AsyncPointerLeaseStateClosingV4
		closed      = runtimeabi.AsyncPointerLeaseStateClosedV4
	)
	step := func(kind, actor string, from, to uint32) AsyncPointerLeasePlanStepV4 {
		return AsyncPointerLeasePlanStepV4{Kind: kind, Actor: actor, From: from, To: to}
	}
	open := []AsyncPointerLeasePlanStepV4{
		step(AsyncPointerLeaseStepPrepareV4, AsyncPointerLeaseActorParentV4, empty, prepared),
		step(AsyncPointerLeaseStepCommitV4, AsyncPointerLeaseActorParentV4, prepared, active),
		step(AsyncPointerLeaseStepSuspendV4, AsyncPointerLeaseActorParentV4, active, active),
	}
	closeFrom := func(from uint32, actor string) []AsyncPointerLeasePlanStepV4 {
		return []AsyncPointerLeasePlanStepV4{
			step(AsyncPointerLeaseStepCloseBeginV4, actor, from, closing),
			step(AsyncPointerLeaseStepCloseEndV4, actor, closing, closed),
		}
	}
	candidate := step(AsyncPointerLeaseStepCandidateV4, AsyncPointerLeaseActorChildV4, active,
		active)
	// cancel wins the one claim on the ACTIVE lease, excludes every reader,
	// cleans the outer carrier only when a candidate was committed, and closes.
	cancel := func(actor string, carrier bool) []AsyncPointerLeasePlanStepV4 {
		steps := []AsyncPointerLeasePlanStepV4{
			step(AsyncPointerLeaseStepClaimV4, actor, active, active),
			step(AsyncPointerLeaseStepExcludeReadersV4, actor, active, active),
		}
		if carrier {
			steps = append(steps,
				step(AsyncPointerLeaseStepCleanCarrierV4, actor, active, active))
		}
		return append(steps, closeFrom(active, actor)...)
	}
	release := step(AsyncPointerLeaseStepParentReleaseV4, AsyncPointerLeaseActorParentV4,
		closed, closed)
	path := AsyncPointerLeasePlanPathV4{Name: name}
	switch name {
	case AsyncPointerLeasePathSuccessV4:
		path.Steps = append(path.Steps, open...)
		path.Steps = append(path.Steps, candidate,
			step(AsyncPointerLeaseStepClaimV4, AsyncPointerLeaseActorChildV4, active, active),
			step(AsyncPointerLeaseStepAdoptReaderV4, AsyncPointerLeaseActorContinuationV4,
				active, active),
			step(AsyncPointerLeaseStepTransferV4, AsyncPointerLeaseActorChildV4, active,
				transferred),
			step(AsyncPointerLeaseStepReacquirePairV4, AsyncPointerLeaseActorRuntimeV4,
				transferred, transferred),
			step(AsyncPointerLeaseStepMaterializeCapV4, AsyncPointerLeaseActorRuntimeV4,
				transferred, transferred),
		)
		for _, use := range certificate.Uses {
			if use.Kind != semantics.AsyncPointerLeaseUseReadV4 &&
				use.Kind != semantics.AsyncPointerLeaseUseWriteV4 {
				continue
			}
			access := step(AsyncPointerLeaseStepAccessV4, AsyncPointerLeaseActorContinuationV4,
				transferred, transferred)
			access.AccessStart, access.Width = use.AccessStart, use.Width
			access.Write = use.Kind == semantics.AsyncPointerLeaseUseWriteV4
			path.Steps = append(path.Steps, access)
		}
		path.Steps = append(path.Steps,
			closeFrom(transferred, AsyncPointerLeaseActorContinuationV4)...)
		path.Steps = append(path.Steps, release)
	case AsyncPointerLeasePathFailureV4:
		path.Steps = append(path.Steps, open...)
		path.Steps = append(path.Steps, candidate)
		path.Steps = append(path.Steps, cancel(AsyncPointerLeaseActorChildV4, true)...)
		path.Steps = append(path.Steps,
			step(AsyncPointerLeaseStepReacquirePairV4, AsyncPointerLeaseActorRuntimeV4,
				closed, closed),
			step(AsyncPointerLeaseStepPublishFailureV4, AsyncPointerLeaseActorRuntimeV4,
				closed, closed),
			release,
		)
	case AsyncPointerLeasePathCancelBeforeV4:
		path.Steps = append(path.Steps, open...)
		path.Steps = append(path.Steps, cancel(AsyncPointerLeaseActorRuntimeV4, false)...)
		path.Steps = append(path.Steps, release)
	case AsyncPointerLeasePathCancelAfterV4:
		path.Steps = append(path.Steps, open...)
		path.Steps = append(path.Steps, candidate)
		path.Steps = append(path.Steps, cancel(AsyncPointerLeaseActorRuntimeV4, true)...)
		path.Steps = append(path.Steps, release)
	case AsyncPointerLeasePathParentUnwindV4:
		path.Steps = append(path.Steps, open...)
		path.Steps = append(path.Steps, cancel(AsyncPointerLeaseActorParentV4, false)...)
		path.Steps = append(path.Steps, release)
	case AsyncPointerLeasePathUnobservedV4:
		path.Steps = append(path.Steps, open...)
		path.Steps = append(path.Steps, candidate)
		path.Steps = append(path.Steps, cancel(AsyncPointerLeaseActorChildV4, true)...)
		path.Steps = append(path.Steps, release)
	case AsyncPointerLeasePathStaleResumeV4:
		path.Steps = append(path.Steps, open...)
		path.Steps = append(path.Steps, candidate,
			step(AsyncPointerLeaseStepRefuseStaleV4, AsyncPointerLeaseActorRuntimeV4,
				active, active))
		path.Steps = append(path.Steps, cancel(AsyncPointerLeaseActorRuntimeV4, true)...)
		path.Steps = append(path.Steps, release)
	case AsyncPointerLeasePathRaceLoserV4:
		path.Steps = []AsyncPointerLeasePlanStepV4{
			step(AsyncPointerLeaseStepLoseClaimV4, AsyncPointerLeaseActorRuntimeV4, active,
				active),
		}
	}
	return path
}

// ValidateAsyncPointerLeasePlanV4 checks every terminal rule and then requires
// the exact replay from the certificate.
func ValidateAsyncPointerLeasePlanV4(
	certificate semantics.AsyncPointerLeaseCertificateV4,
	plan AsyncPointerLeasePlanV4,
) error {
	if err := asyncPointerLeasePlanCertificateV4(certificate); err != nil {
		return err
	}
	switch {
	case plan.Schema != AsyncPointerLeasePlanSchemaV4:
		return asyncPointerLeasePlanErrorV4("schema differs")
	case plan.Status != runtimeabi.AsyncPointerLeaseStatusV4 ||
		plan.Selection != runtimeabi.AsyncPointerLeaseSelectionV4:
		return asyncPointerLeasePlanErrorV4("plan is not an unselected contract")
	case plan.CertificateDigest != certificate.Digest:
		return asyncPointerLeasePlanErrorV4("certificate digest differs")
	}
	digest, err := asyncPointerLeasePlanDigestV4(plan)
	if err != nil {
		return err
	}
	if digest != plan.Digest {
		return asyncPointerLeasePlanErrorV4("plan digest differs")
	}
	seen := map[string]bool{}
	for _, path := range plan.Paths {
		if seen[path.Name] {
			return asyncPointerLeasePlanErrorV4("path " + path.Name + " repeats")
		}
		seen[path.Name] = true
		if err := asyncPointerLeaseValidatePathV4(plan, path); err != nil {
			return fmt.Errorf("%spath %s: %w", asyncPointerLeasePlanErrorPrefixV4, path.Name, err)
		}
	}
	rebuilt, err := PlanAsyncPointerLeaseV4(certificate)
	if err != nil {
		return err
	}
	if !reflect.DeepEqual(rebuilt, plan) {
		return asyncPointerLeasePlanErrorV4("plan differs from exact replay")
	}
	return nil
}

func asyncPointerLeaseValidatePathV4(
	plan AsyncPointerLeasePlanV4,
	path AsyncPointerLeasePlanPathV4,
) error {
	if len(path.Steps) == 0 {
		return errors.New("path has no step")
	}
	if path.Name == AsyncPointerLeasePathRaceLoserV4 {
		if len(path.Steps) != 1 || path.Steps[0].Kind != AsyncPointerLeaseStepLoseClaimV4 ||
			path.Steps[0].From != path.Steps[0].To {
			return errors.New("the race loser can only observe its lost claim")
		}
		return nil
	}
	const (
		active = runtimeabi.AsyncPointerLeaseStateActiveV4
		closed = runtimeabi.AsyncPointerLeaseStateClosedV4
	)
	state := path.Steps[0].From
	if path.Steps[0].Kind != AsyncPointerLeaseStepPrepareV4 ||
		state != runtimeabi.AsyncPointerLeaseStateEmptyV4 {
		return errors.New("path does not prepare the lease from an empty slot")
	}
	counts := map[string]int{}
	pairReacquired, capability := false, false
	for index, step := range path.Steps {
		if step.From != state {
			return fmt.Errorf("step %d %s starts from state %d, want %d", index, step.Kind,
				step.From, state)
		}
		if step.From != step.To {
			err := runtimeabi.ValidateAsyncPointerLeaseTransitionV4(step.From, step.To)
			if err != nil {
				return err
			}
		}
		counts[step.Kind]++
		switch step.Kind {
		case AsyncPointerLeaseStepPrepareV4, AsyncPointerLeaseStepCommitV4,
			AsyncPointerLeaseStepSuspendV4, AsyncPointerLeaseStepAdoptReaderV4,
			AsyncPointerLeaseStepCloseEndV4:
		case AsyncPointerLeaseStepRefuseStaleV4:
			// The stale token refuses on the ACTIVE lease before any claim. The one
			// claim and close that follow use the current nonwrapping lease
			// generation, which a stale token can never name (pointer draft lines
			// 97-99 and 186).
			if step.From != active || counts[AsyncPointerLeaseStepClaimV4] != 0 ||
				counts[AsyncPointerLeaseStepRefuseStaleV4] != 1 {
				return errors.New("the stale resume refuses outside an unclaimed active lease")
			}
		case AsyncPointerLeaseStepCandidateV4:
			if step.From != active || counts[AsyncPointerLeaseStepClaimV4] != 0 {
				return errors.New("the candidate commits outside an unclaimed active lease")
			}
		case AsyncPointerLeaseStepClaimV4:
			if step.From != active {
				return errors.New("the claim is won outside an active lease")
			}
		case AsyncPointerLeaseStepExcludeReadersV4:
			if counts[AsyncPointerLeaseStepClaimV4] != 1 {
				return errors.New("readers are excluded before one claim")
			}
		case AsyncPointerLeaseStepCleanCarrierV4:
			if counts[AsyncPointerLeaseStepCandidateV4] != 1 ||
				counts[AsyncPointerLeaseStepExcludeReadersV4] != 1 {
				return errors.New("the outer carrier is cleaned without a candidate or " +
					"before reader exclusion")
			}
		case AsyncPointerLeaseStepCloseBeginV4:
			if counts[AsyncPointerLeaseStepClaimV4] != 1 {
				return errors.New("the lease closes before one claim")
			}
			if step.From == active && counts[AsyncPointerLeaseStepExcludeReadersV4] != 1 {
				return errors.New("an active lease closes before reader exclusion")
			}
		case AsyncPointerLeaseStepTransferV4:
			if counts[AsyncPointerLeaseStepAdoptReaderV4] != 1 ||
				counts[AsyncPointerLeaseStepClaimV4] != 1 {
				return errors.New("transfer is published before one claim and one sole reader")
			}
		case AsyncPointerLeaseStepReacquirePairV4:
			pairReacquired = true
		case AsyncPointerLeaseStepMaterializeCapV4:
			if !pairReacquired {
				return errors.New("resume cap.mem is materialized before the Task pair")
			}
			capability = true
		case AsyncPointerLeaseStepAccessV4:
			if !pairReacquired || !capability {
				return errors.New("user access runs before the exact Task pair and resume cap")
			}
			if step.From != runtimeabi.AsyncPointerLeaseStateTransferredV4 {
				return errors.New("user access runs without the transferred lease")
			}
			// Width <= limit first, so limit-Width cannot wrap.
			if step.Width == 0 || step.Width > plan.LimitOffsetExclusive ||
				step.AccessStart < plan.OffsetBytes ||
				step.AccessStart > plan.LimitOffsetExclusive-step.Width {
				return errors.New("user access is outside the leased bounds")
			}
			flag := runtimeabi.AsyncPointerLeaseFlagReadV4
			if step.Write {
				flag = runtimeabi.AsyncPointerLeaseFlagWriteV4
			}
			if plan.AccessFlags&flag == 0 {
				return errors.New("user access kind is not in the lease flags")
			}
		case AsyncPointerLeaseStepPublishFailureV4:
			if counts[AsyncPointerLeaseStepTransferV4] != 0 {
				return errors.New("failure publishes a success pointer leaf")
			}
		case AsyncPointerLeaseStepParentReleaseV4:
			if index != len(path.Steps)-1 {
				return errors.New("parent release is not the last step")
			}
			if state != closed {
				return errors.New("parent releases the allocation before the lease closed")
			}
		default:
			return fmt.Errorf("step kind %q is outside the plan", step.Kind)
		}
		state = step.To
	}
	switch {
	case counts[AsyncPointerLeaseStepParentReleaseV4] != 1:
		return errors.New("parent release does not occur exactly once")
	case counts[AsyncPointerLeaseStepCloseEndV4] != 1:
		return errors.New("the lease does not close exactly once")
	case state != closed:
		return errors.New("path does not end closed")
	case counts[AsyncPointerLeaseStepTransferV4] > 1:
		return errors.New("the same lease transfers twice")
	case counts[AsyncPointerLeaseStepClaimV4] != 1:
		return errors.New("the path does not have exactly one claimant")
	case counts[AsyncPointerLeaseStepCandidateV4] > 1:
		return errors.New("the child commits more than one candidate")
	case counts[AsyncPointerLeaseStepTransferV4] == 1 &&
		counts[AsyncPointerLeaseStepAdoptReaderV4] != 1:
		return errors.New("transfer has no sole adopting reader")
	case counts[AsyncPointerLeaseStepCloseBeginV4] != counts[AsyncPointerLeaseStepCloseEndV4]:
		return errors.New("close begin and end differ")
	}
	committed := counts[AsyncPointerLeaseStepCandidateV4] == 1
	switch path.Name {
	case AsyncPointerLeasePathCancelBeforeV4, AsyncPointerLeasePathParentUnwindV4:
		if committed || counts[AsyncPointerLeaseStepCleanCarrierV4] != 0 {
			return errors.New("the path runs after a candidate commit")
		}
	default:
		if !committed {
			return errors.New("the path commits no candidate")
		}
	}
	return nil
}

func asyncPointerLeasePlanDigestV4(plan AsyncPointerLeasePlanV4) (string, error) {
	plan.Digest = ""
	raw, err := json.Marshal(plan)
	if err != nil {
		return "", asyncPointerLeasePlanErrorV4("digest: " + err.Error())
	}
	return runtimeabi.AsyncPointerLeaseDigestTextV4(string(raw)), nil
}

func asyncPointerLeasePlanErrorV4(message string) error {
	return errors.New(asyncPointerLeasePlanErrorPrefixV4 + message)
}
