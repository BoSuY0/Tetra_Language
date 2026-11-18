package lower

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"reflect"

	"tetra_language/compiler/internal/runtimeabi"
	"tetra_language/compiler/internal/semantics"
)

// The D4-P5 pure terminal plan of task_owned_result_native_source_successor_v3.md
// ("Join and teardown") for one set-7 certificate: the owned []u8 Task result
// carrier and its retained borrow leases. It emits no code, selects no runtime,
// and has no production caller. Native execution waits for selection, caller-body
// lowering, and the memrt-domain release hooks.
const AsyncSliceU8CarrierPlanSchemaV3 = "tetra.async-slice-u8-carrier-plan.v3"

type AsyncSliceU8StepKindV3 string

const (
	AsyncSliceU8StepBirthResultV3  AsyncSliceU8StepKindV3 = "birth_result"
	AsyncSliceU8StepWriteCarrierV3 AsyncSliceU8StepKindV3 = "write_carrier"
	// AsyncSliceU8StepWriteEntryV3 is a public transport write. The 48-byte
	// entry at envelope offset 64 overlaps the candidate transfer plan, pointer
	// and length, so only the scheduler finalizer may write it, after it
	// authenticates and claims the candidate. No producer path may contain it.
	AsyncSliceU8StepWriteEntryV3        AsyncSliceU8StepKindV3 = "write_transfer_entry"
	AsyncSliceU8StepWriteZeroSpanV3     AsyncSliceU8StepKindV3 = "write_zero_span"
	AsyncSliceU8StepWriteDetailV3       AsyncSliceU8StepKindV3 = "write_detail"
	AsyncSliceU8StepReleaseUnselectedV3 AsyncSliceU8StepKindV3 = "release_unselected_success"
	AsyncSliceU8StepCommitOutcomeV3     AsyncSliceU8StepKindV3 = "commit_outcome"
	AsyncSliceU8StepPreflightV3         AsyncSliceU8StepKindV3 = "preflight"
	AsyncSliceU8StepPreserveTaskV3      AsyncSliceU8StepKindV3 = "preserve_task"
	AsyncSliceU8StepClaimV3             AsyncSliceU8StepKindV3 = "claim"
	AsyncSliceU8StepValidateV3          AsyncSliceU8StepKindV3 = "validate_candidate"
	AsyncSliceU8StepCommitMoveV3        AsyncSliceU8StepKindV3 = "commit_move"
	AsyncSliceU8StepReadScalarV3        AsyncSliceU8StepKindV3 = "read_scalar"
	AsyncSliceU8StepReadFailureV3       AsyncSliceU8StepKindV3 = "read_failure"
	AsyncSliceU8StepClaimChildrenV3     AsyncSliceU8StepKindV3 = "claim_children"
	AsyncSliceU8StepReleaseResultV3     AsyncSliceU8StepKindV3 = "release_result"
	AsyncSliceU8StepEndLeaseV3          AsyncSliceU8StepKindV3 = "end_lease"
	AsyncSliceU8StepReleaseFrameV3      AsyncSliceU8StepKindV3 = "release_frame"
	asyncSliceU8PlanSideProducerV3                             = "producer"
	asyncSliceU8PlanSideConsumerV3                             = "consumer"
)

// AsyncSliceU8TeardownPathsV3 are the consumer paths that end an unobserved
// or abandoned result: each releases an owned result exactly once.
var AsyncSliceU8TeardownPathsV3 = []string{"unobserved_drop", "scope_finish", "cancel", "unwind"}

type AsyncSliceU8PlanStepV3 struct {
	Kind     AsyncSliceU8StepKindV3           `json:"kind"`
	Lease    string                           `json:"lease,omitempty"`
	Outcome  runtimeabi.AsyncSliceU8OutcomeV3 `json:"outcome"`
	Births   int                              `json:"births"`
	Releases int                              `json:"releases"`
}

type AsyncSliceU8PlanPathV3 struct {
	Name    string                           `json:"name"`
	Side    string                           `json:"side"`
	Site    string                           `json:"site,omitempty"`
	Join    string                           `json:"join,omitempty"`
	Outcome runtimeabi.AsyncSliceU8OutcomeV3 `json:"outcome"`
	Steps   []AsyncSliceU8PlanStepV3         `json:"steps"`
}

type AsyncSliceU8CarrierPlanV3 struct {
	Schema            string                   `json:"schema"`
	Status            string                   `json:"status"`
	Selection         string                   `json:"selection"`
	FunctionID        string                   `json:"function_id"`
	CarrierContract   string                   `json:"carrier_contract"`
	CertificateDigest string                   `json:"certificate_digest"`
	Throwing          bool                     `json:"throwing"`
	Paths             []AsyncSliceU8PlanPathV3 `json:"paths"`
	Digest            string                   `json:"digest"`
}

// PlanAsyncSliceU8CarrierV3 derives every terminal path of one certificate.
// The caller must have validated the certificate against checked source.
func PlanAsyncSliceU8CarrierV3(
	certificate semantics.AsyncBorrowLeaseCertificateV3,
) (AsyncSliceU8CarrierPlanV3, error) {
	layout, err := runtimeabi.NewAsyncSliceU8CarrierLayoutV3()
	if err != nil {
		return AsyncSliceU8CarrierPlanV3{}, err
	}
	if certificate.Schema != semantics.AsyncBorrowLeaseCertificateSchemaV3 ||
		certificate.Status != runtimeabi.AsyncSliceU8CarrierStatusV3 ||
		certificate.Selection != runtimeabi.AsyncSliceU8CarrierSelectionV3 ||
		certificate.CarrierContract != layout.Digest ||
		certificate.Digest == "" || certificate.FunctionID == "" {
		return AsyncSliceU8CarrierPlanV3{}, fmt.Errorf(
			"async slice u8 plan v3: certificate is not an unselected set-7 certificate")
	}
	plan := AsyncSliceU8CarrierPlanV3{
		Schema:            AsyncSliceU8CarrierPlanSchemaV3,
		Status:            runtimeabi.AsyncSliceU8CarrierStatusV3,
		Selection:         runtimeabi.AsyncSliceU8CarrierSelectionV3,
		FunctionID:        certificate.FunctionID,
		CarrierContract:   layout.Digest,
		CertificateDigest: certificate.Digest,
		Throwing:          certificate.Throwing(),
	}
	if certificate.Result == semantics.AsyncBorrowLeaseResultOwnedU8V3 {
		plan.Paths = append(plan.Paths, asyncSliceU8ProducerPathsV3(certificate.Throwing())...)
	}
	for _, site := range certificate.AwaitSites {
		if site.Join != semantics.AsyncBorrowLeaseJoinMoveV3 && len(site.LeaseIDs) == 0 {
			continue
		}
		plan.Paths = append(plan.Paths, asyncSliceU8ConsumerPathsV3(site)...)
	}
	if len(plan.Paths) == 0 {
		return AsyncSliceU8CarrierPlanV3{}, fmt.Errorf(
			"async slice u8 plan v3: certificate has no set-7 carrier path")
	}
	plan.Digest, err = asyncSliceU8PlanDigestV3(plan)
	if err != nil {
		return AsyncSliceU8CarrierPlanV3{}, err
	}
	return plan, nil
}

func asyncSliceU8StepV3(kind AsyncSliceU8StepKindV3) AsyncSliceU8PlanStepV3 {
	return AsyncSliceU8PlanStepV3{Kind: kind}
}

func asyncSliceU8CommitV3(outcome runtimeabi.AsyncSliceU8OutcomeV3) AsyncSliceU8PlanStepV3 {
	return AsyncSliceU8PlanStepV3{Kind: AsyncSliceU8StepCommitOutcomeV3, Outcome: outcome}
}

// asyncSliceU8ProducerPathsV3 writes the outcome last on every path. The
// running Task writes only immutable candidate bytes: never a transfer entry
// or another public transport field. Only the success path gives birth to an
// owner; a cancelled Task drops its unselected success once before it
// publishes the nonsuccess outcome.
func asyncSliceU8ProducerPathsV3(throwing bool) []AsyncSliceU8PlanPathV3 {
	path := func(
		name string,
		outcome runtimeabi.AsyncSliceU8OutcomeV3,
		steps ...AsyncSliceU8PlanStepV3,
	) AsyncSliceU8PlanPathV3 {
		return AsyncSliceU8PlanPathV3{
			Name:    name,
			Side:    asyncSliceU8PlanSideProducerV3,
			Outcome: outcome,
			Steps:   append(steps, asyncSliceU8CommitV3(outcome)),
		}
	}
	birth := asyncSliceU8StepV3(AsyncSliceU8StepBirthResultV3)
	birth.Births = 1
	release := asyncSliceU8StepV3(AsyncSliceU8StepReleaseUnselectedV3)
	release.Releases = 1
	paths := []AsyncSliceU8PlanPathV3{path("success", runtimeabi.AsyncSliceU8OutcomeSuccessV3,
		birth,
		asyncSliceU8StepV3(AsyncSliceU8StepWriteCarrierV3),
	)}
	if throwing {
		paths = append(paths, path("source_failed", runtimeabi.AsyncSliceU8OutcomeSourceFailedV3,
			asyncSliceU8StepV3(AsyncSliceU8StepWriteZeroSpanV3),
			asyncSliceU8StepV3(AsyncSliceU8StepWriteDetailV3),
		))
	}
	return append(paths,
		path("construction_failed", runtimeabi.AsyncSliceU8OutcomeConstructionFailedV3,
			asyncSliceU8StepV3(AsyncSliceU8StepWriteZeroSpanV3),
			asyncSliceU8StepV3(AsyncSliceU8StepWriteDetailV3),
		),
		path("cancelled", runtimeabi.AsyncSliceU8OutcomeCancelledV3,
			release,
			asyncSliceU8StepV3(AsyncSliceU8StepWriteZeroSpanV3),
			asyncSliceU8StepV3(AsyncSliceU8StepWriteDetailV3),
		),
	)
}

// asyncSliceU8ConsumerPathsV3 covers join and teardown at one await site. A
// moved result is never released; an unobserved owned result is released
// exactly once; every lease of the site ends before its frame is released.
func asyncSliceU8ConsumerPathsV3(
	site semantics.AsyncBorrowLeaseAwaitSiteV3,
) []AsyncSliceU8PlanPathV3 {
	owned := site.Join == semantics.AsyncBorrowLeaseJoinMoveV3
	endLeases := func() []AsyncSliceU8PlanStepV3 {
		steps := make([]AsyncSliceU8PlanStepV3, 0, len(site.LeaseIDs))
		for _, lease := range site.LeaseIDs {
			step := asyncSliceU8StepV3(AsyncSliceU8StepEndLeaseV3)
			step.Lease = lease
			steps = append(steps, step)
		}
		return steps
	}
	path := func(
		name string,
		outcome runtimeabi.AsyncSliceU8OutcomeV3,
		steps []AsyncSliceU8PlanStepV3,
	) AsyncSliceU8PlanPathV3 {
		return AsyncSliceU8PlanPathV3{
			Name:    name,
			Side:    asyncSliceU8PlanSideConsumerV3,
			Site:    site.NodeID,
			Join:    site.Join,
			Outcome: outcome,
			Steps:   steps,
		}
	}
	read := asyncSliceU8StepV3(AsyncSliceU8StepReadScalarV3)
	if owned {
		read = asyncSliceU8StepV3(AsyncSliceU8StepCommitMoveV3)
	}
	success := []AsyncSliceU8PlanStepV3{
		asyncSliceU8StepV3(AsyncSliceU8StepPreflightV3),
		asyncSliceU8StepV3(AsyncSliceU8StepClaimV3),
		asyncSliceU8StepV3(AsyncSliceU8StepValidateV3),
		read,
	}
	failed := []AsyncSliceU8PlanStepV3{
		asyncSliceU8StepV3(AsyncSliceU8StepPreflightV3),
		asyncSliceU8StepV3(AsyncSliceU8StepClaimV3),
		asyncSliceU8StepV3(AsyncSliceU8StepValidateV3),
		asyncSliceU8StepV3(AsyncSliceU8StepReadFailureV3),
	}
	paths := []AsyncSliceU8PlanPathV3{
		path("join_success", runtimeabi.AsyncSliceU8OutcomeSuccessV3,
			append(success, endLeases()...)),
		path("join_busy", 0, []AsyncSliceU8PlanStepV3{
			asyncSliceU8StepV3(AsyncSliceU8StepPreflightV3),
			asyncSliceU8StepV3(AsyncSliceU8StepPreserveTaskV3),
		}),
		path("join_failed", 0, append(failed, endLeases()...)),
	}
	for _, name := range AsyncSliceU8TeardownPathsV3 {
		steps := []AsyncSliceU8PlanStepV3{asyncSliceU8StepV3(AsyncSliceU8StepClaimChildrenV3)}
		if owned {
			release := asyncSliceU8StepV3(AsyncSliceU8StepReleaseResultV3)
			release.Releases = 1
			steps = append(steps, release)
		}
		steps = append(steps, endLeases()...)
		steps = append(steps, asyncSliceU8StepV3(AsyncSliceU8StepReleaseFrameV3))
		paths = append(paths, path(name, 0, steps))
	}
	return paths
}

// ValidateAsyncSliceU8CarrierPlanV3 checks every path invariant and then the
// exact rebuild from the certificate.
func ValidateAsyncSliceU8CarrierPlanV3(
	certificate semantics.AsyncBorrowLeaseCertificateV3,
	plan AsyncSliceU8CarrierPlanV3,
) error {
	if plan.Schema != AsyncSliceU8CarrierPlanSchemaV3 ||
		plan.Status != runtimeabi.AsyncSliceU8CarrierStatusV3 ||
		plan.Selection != runtimeabi.AsyncSliceU8CarrierSelectionV3 {
		return fmt.Errorf("async slice u8 plan v3: schema, status, or selection mismatch")
	}
	digest, err := asyncSliceU8PlanDigestV3(plan)
	if err != nil {
		return err
	}
	if plan.Digest != digest {
		return fmt.Errorf("async slice u8 plan v3: plan digest mismatch")
	}
	for _, path := range plan.Paths {
		if err := asyncSliceU8ValidatePathV3(plan, path); err != nil {
			return fmt.Errorf("async slice u8 plan v3: %s %s %s: %w",
				path.Side, path.Site, path.Name, err)
		}
	}
	rebuilt, err := PlanAsyncSliceU8CarrierV3(certificate)
	if err != nil {
		return err
	}
	if !reflect.DeepEqual(plan, rebuilt) {
		return fmt.Errorf("async slice u8 plan v3: plan does not match the certificate")
	}
	return nil
}

func asyncSliceU8ValidatePathV3(plan AsyncSliceU8CarrierPlanV3, path AsyncSliceU8PlanPathV3) error {
	births, releases, commits := 0, 0, 0
	index := map[AsyncSliceU8StepKindV3][]int{}
	ended := map[string]int{}
	for position, step := range path.Steps {
		births += step.Births
		releases += step.Releases
		index[step.Kind] = append(index[step.Kind], position)
		if step.Kind == AsyncSliceU8StepCommitOutcomeV3 {
			commits++
		}
		if step.Kind == AsyncSliceU8StepEndLeaseV3 {
			ended[step.Lease]++
		} else if step.Lease != "" {
			return fmt.Errorf("step %s names a lease", step.Kind)
		}
		wantBirth := step.Kind == AsyncSliceU8StepBirthResultV3
		wantRelease := step.Kind == AsyncSliceU8StepReleaseResultV3 ||
			step.Kind == AsyncSliceU8StepReleaseUnselectedV3
		if (step.Births != 0) != wantBirth || step.Births > 1 ||
			(step.Releases != 0) != wantRelease || step.Releases > 1 {
			return fmt.Errorf("step %s has births=%d releases=%d", step.Kind, step.Births,
				step.Releases)
		}
	}
	for lease, count := range ended {
		if count != 1 {
			return fmt.Errorf("lease %s ends %d times", lease, count)
		}
	}
	last := len(path.Steps) - 1
	if path.Side == asyncSliceU8PlanSideProducerV3 {
		if last < 0 || commits != 1 || path.Steps[last].Kind != AsyncSliceU8StepCommitOutcomeV3 ||
			path.Steps[last].Outcome != path.Outcome || len(ended) != 0 {
			return fmt.Errorf("producer outcome is not written exactly once and last")
		}
		for _, step := range path.Steps {
			if !asyncSliceU8CandidateStepV3[step.Kind] {
				return fmt.Errorf("producer step %s is not a candidate write", step.Kind)
			}
		}
		switch path.Outcome {
		case runtimeabi.AsyncSliceU8OutcomeSuccessV3:
			if births != 1 || releases != 0 || index[AsyncSliceU8StepBirthResultV3][0] != 0 {
				return fmt.Errorf("success births=%d releases=%d", births, releases)
			}
		case runtimeabi.AsyncSliceU8OutcomeSourceFailedV3:
			if !plan.Throwing {
				return fmt.Errorf("source_failed on a nonthrowing Task")
			}
			fallthrough
		case runtimeabi.AsyncSliceU8OutcomeConstructionFailedV3:
			if births != 0 || releases != 0 {
				return fmt.Errorf("failure births=%d releases=%d", births, releases)
			}
		case runtimeabi.AsyncSliceU8OutcomeCancelledV3:
			drops := index[AsyncSliceU8StepReleaseUnselectedV3]
			if births != 0 || releases != 1 || len(drops) != 1 || drops[0] != 0 {
				return fmt.Errorf("cancel does not drop the unselected success once first")
			}
		default:
			return fmt.Errorf("unknown producer outcome %d", path.Outcome)
		}
		return nil
	}
	if path.Side != asyncSliceU8PlanSideConsumerV3 || path.Site == "" || commits != 0 ||
		births != 0 {
		return fmt.Errorf("consumer path births=%d commits=%d", births, commits)
	}
	owned := path.Join == semantics.AsyncBorrowLeaseJoinMoveV3
	moves := len(index[AsyncSliceU8StepCommitMoveV3])
	before := func(first, second AsyncSliceU8StepKindV3) bool {
		a, b := index[first], index[second]
		return len(a) == 1 && len(b) == 1 && a[0] < b[0]
	}
	switch path.Name {
	case "join_success":
		if releases != 0 || !before(AsyncSliceU8StepPreflightV3, AsyncSliceU8StepClaimV3) ||
			(owned && moves != 1) || (!owned && moves != 0) {
			return fmt.Errorf("join moves=%d releases=%d", moves, releases)
		}
	case "join_busy":
		if releases != 0 || len(index[AsyncSliceU8StepClaimV3]) != 0 || len(ended) != 0 ||
			!before(AsyncSliceU8StepPreflightV3, AsyncSliceU8StepPreserveTaskV3) {
			return fmt.Errorf("busy join does not preserve the Task")
		}
	case "join_failed":
		if releases != 0 || moves != 0 ||
			!before(AsyncSliceU8StepPreflightV3, AsyncSliceU8StepClaimV3) {
			return fmt.Errorf("failed join moves=%d releases=%d", moves, releases)
		}
	default:
		frame := index[AsyncSliceU8StepReleaseFrameV3]
		if !asyncSliceU8TeardownV3(path.Name) || len(frame) != 1 || frame[0] != last ||
			moves != 0 || (owned && releases != 1) || (!owned && releases != 0) {
			return fmt.Errorf("teardown moves=%d releases=%d", moves, releases)
		}
	}
	return nil
}

// asyncSliceU8CandidateStepV3 lists the only steps a running Task may take:
// candidate writes, the owner birth, and the unselected-success drop.
var asyncSliceU8CandidateStepV3 = map[AsyncSliceU8StepKindV3]bool{
	AsyncSliceU8StepBirthResultV3:       true,
	AsyncSliceU8StepWriteCarrierV3:      true,
	AsyncSliceU8StepWriteZeroSpanV3:     true,
	AsyncSliceU8StepWriteDetailV3:       true,
	AsyncSliceU8StepReleaseUnselectedV3: true,
	AsyncSliceU8StepCommitOutcomeV3:     true,
}

func asyncSliceU8TeardownV3(name string) bool {
	for _, teardown := range AsyncSliceU8TeardownPathsV3 {
		if name == teardown {
			return true
		}
	}
	return false
}

func asyncSliceU8PlanDigestV3(plan AsyncSliceU8CarrierPlanV3) (string, error) {
	plan.Digest = ""
	raw, err := json.Marshal(plan)
	if err != nil {
		return "", fmt.Errorf("async slice u8 plan v3: encode plan: %w", err)
	}
	sum := sha256.Sum256(raw)
	return "async-slice-u8-plan:sha256:" + hex.EncodeToString(sum[:]), nil
}
