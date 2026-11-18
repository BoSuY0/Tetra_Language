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

// The D4-P7 pure terminal plan of async_task_typed_carriers_successor_v4.md
// sections 6 and 8 for one String-view lifetime certificate. A static view has
// no lease. A parent view births one checked lease in the producer, the join
// moves it to the reader, and every end releases the selected error or view
// lease, then the retained parent, then the frame last. The plan emits no
// code, selects no runtime, and has no production caller.
const AsyncStringViewCarrierPlanSchemaV4 = "tetra.async-string-view-carrier-plan.v4"

type AsyncStringViewStepKindV4 string

const (
	AsyncStringViewStepWriteViewV4         AsyncStringViewStepKindV4 = "write_view"
	AsyncStringViewStepBirthLeaseV4        AsyncStringViewStepKindV4 = "birth_lease"
	AsyncStringViewStepWriteFailureV4      AsyncStringViewStepKindV4 = "write_failure"
	AsyncStringViewStepWriteZeroViewV4     AsyncStringViewStepKindV4 = "write_zero_view"
	AsyncStringViewStepReleaseUnselectedV4 AsyncStringViewStepKindV4 = "release_unselected_lease"
	AsyncStringViewStepCommitOutcomeV4     AsyncStringViewStepKindV4 = "commit_outcome"
	AsyncStringViewStepPreflightV4         AsyncStringViewStepKindV4 = "preflight"
	AsyncStringViewStepPreserveTaskV4      AsyncStringViewStepKindV4 = "preserve_task"
	AsyncStringViewStepClaimV4             AsyncStringViewStepKindV4 = "claim"
	AsyncStringViewStepValidateViewV4      AsyncStringViewStepKindV4 = "validate_view"
	AsyncStringViewStepReadStaticV4        AsyncStringViewStepKindV4 = "read_static_view"
	AsyncStringViewStepMoveLeaseV4         AsyncStringViewStepKindV4 = "move_lease"
	AsyncStringViewStepReadFailureV4       AsyncStringViewStepKindV4 = "read_failure"
	AsyncStringViewStepReleaseErrorV4      AsyncStringViewStepKindV4 = "release_error"
	AsyncStringViewStepClaimChildrenV4     AsyncStringViewStepKindV4 = "claim_children"
	AsyncStringViewStepEndLeaseV4          AsyncStringViewStepKindV4 = "end_lease"
	AsyncStringViewStepReleaseParentV4     AsyncStringViewStepKindV4 = "release_retained_parent"
	AsyncStringViewStepReleaseFrameV4      AsyncStringViewStepKindV4 = "release_frame"

	asyncStringViewPlanSideProducerV4 = "producer"
	asyncStringViewPlanSideConsumerV4 = "consumer"
)

type AsyncStringViewOutcomeV4 string

const (
	AsyncStringViewOutcomeSuccessV4      AsyncStringViewOutcomeV4 = "success"
	AsyncStringViewOutcomeSourceFailedV4 AsyncStringViewOutcomeV4 = "source_failed"
	AsyncStringViewOutcomeCancelledV4    AsyncStringViewOutcomeV4 = "cancelled"
)

// AsyncStringViewTeardownPathsV4 end an unobserved or abandoned view. Each
// ends a live view lease once, releases the retained parent, and releases the
// frame last.
var AsyncStringViewTeardownPathsV4 = []string{"unobserved_drop", "scope_finish", "cancel", "unwind"}

// AsyncStringViewNestedUnwindPathsV4 are the nested try-await unwinds of a
// throwing site: the selected error, or the view a later failure abandons.
var AsyncStringViewNestedUnwindPathsV4 = []string{
	"try_await_unwind_error",
	"try_await_unwind_view",
}

type AsyncStringViewPlanStepV4 struct {
	Kind     AsyncStringViewStepKindV4 `json:"kind"`
	Lease    string                    `json:"lease,omitempty"`
	Parent   string                    `json:"parent,omitempty"`
	Outcome  AsyncStringViewOutcomeV4  `json:"outcome,omitempty"`
	Births   int                       `json:"births"`
	Releases int                       `json:"releases"`
}

type AsyncStringViewPlanPathV4 struct {
	Name     string                           `json:"name"`
	Side     string                           `json:"side"`
	Site     string                           `json:"site"`
	ViewKind runtimeabi.AsyncStringViewKindV4 `json:"view_kind"`
	Lease    string                           `json:"lease,omitempty"`
	Parent   string                           `json:"parent,omitempty"`
	Throwing bool                             `json:"throwing"`
	Outcome  AsyncStringViewOutcomeV4         `json:"outcome,omitempty"`
	Steps    []AsyncStringViewPlanStepV4      `json:"steps"`
}

type AsyncStringViewCarrierPlanV4 struct {
	Schema            string                      `json:"schema"`
	Status            string                      `json:"status"`
	Selection         string                      `json:"selection"`
	FunctionID        string                      `json:"function_id"`
	CarrierContract   string                      `json:"carrier_contract"`
	CertificateDigest string                      `json:"certificate_digest"`
	Throwing          bool                        `json:"throwing"`
	Paths             []AsyncStringViewPlanPathV4 `json:"paths"`
	Digest            string                      `json:"digest"`
}

// PlanAsyncStringViewCarrierV4 derives every terminal path of one certificate.
// The caller must have validated the certificate against checked source.
func PlanAsyncStringViewCarrierV4(
	certificate semantics.AsyncStringViewLifetimeCertificateV4,
) (AsyncStringViewCarrierPlanV4, error) {
	var none AsyncStringViewCarrierPlanV4
	if certificate.Schema != semantics.AsyncStringViewLifetimeSchemaV4 ||
		certificate.Status != runtimeabi.AsyncStringViewCarrierStatusV4 ||
		certificate.Selection != runtimeabi.AsyncStringViewCarrierSelectionV4 ||
		certificate.CarrierContract != runtimeabi.AsyncStringViewCarrierContractDigestV4() ||
		certificate.Digest == "" || certificate.FunctionID == "" {
		return none, fmt.Errorf(
			"async string view plan v4: certificate is not an unselected D4-P7 certificate")
	}
	plan := AsyncStringViewCarrierPlanV4{
		Schema:            AsyncStringViewCarrierPlanSchemaV4,
		Status:            runtimeabi.AsyncStringViewCarrierStatusV4,
		Selection:         runtimeabi.AsyncStringViewCarrierSelectionV4,
		FunctionID:        certificate.FunctionID,
		CarrierContract:   certificate.CarrierContract,
		CertificateDigest: certificate.Digest,
		Throwing:          certificate.Throwing(),
	}
	for _, site := range certificate.AwaitSites {
		base, err := asyncStringViewPathBaseV4(site)
		if err != nil {
			return none, err
		}
		plan.Paths = append(plan.Paths, asyncStringViewProducerPathsV4(base)...)
		plan.Paths = append(plan.Paths, asyncStringViewConsumerPathsV4(base)...)
	}
	if len(plan.Paths) == 0 {
		return none, fmt.Errorf("async string view plan v4: certificate has no await site")
	}
	var err error
	plan.Digest, err = asyncStringViewPlanDigestV4(plan)
	if err != nil {
		return none, err
	}
	return plan, nil
}

func asyncStringViewPathBaseV4(
	site semantics.AsyncStringViewAwaitSiteV4,
) (AsyncStringViewPlanPathV4, error) {
	base := AsyncStringViewPlanPathV4{
		Site:     site.NodeID,
		ViewKind: site.ViewKind,
		Throwing: site.Error != nil,
	}
	switch site.ViewKind {
	case runtimeabi.AsyncStringViewStaticV4:
		if site.LeaseID != "" || site.LeaseBirths != 0 || site.Proof.Parent != "" {
			return base, fmt.Errorf("async string view plan v4: static site %s has a lease",
				site.NodeID)
		}
	case runtimeabi.AsyncStringViewParentRetainedV4:
		if site.LeaseID == "" || site.LeaseBirths != 1 || site.Proof.Parent == "" {
			return base, fmt.Errorf(
				"async string view plan v4: parent site %s has no single checked lease",
				site.NodeID)
		}
		base.Lease, base.Parent = site.LeaseID, site.Proof.Parent
	default:
		return base, fmt.Errorf("async string view plan v4: site %s view kind %d",
			site.NodeID, site.ViewKind)
	}
	return base, nil
}

func asyncStringViewStepV4(kind AsyncStringViewStepKindV4) AsyncStringViewPlanStepV4 {
	return AsyncStringViewPlanStepV4{Kind: kind}
}

func asyncStringViewParentedV4(base AsyncStringViewPlanPathV4) bool {
	return base.ViewKind == runtimeabi.AsyncStringViewParentRetainedV4
}

// asyncStringViewProducerPathsV4 writes the outcome last on every path. Only a
// parent success births the view lease; a cancelled parent Task ends its
// unselected lease once before it publishes the cancellation.
func asyncStringViewProducerPathsV4(base AsyncStringViewPlanPathV4) []AsyncStringViewPlanPathV4 {
	parented := asyncStringViewParentedV4(base)
	path := func(
		name string,
		outcome AsyncStringViewOutcomeV4,
		steps ...AsyncStringViewPlanStepV4,
	) AsyncStringViewPlanPathV4 {
		out := base
		out.Name, out.Side, out.Outcome = name, asyncStringViewPlanSideProducerV4, outcome
		out.Steps = append(steps, AsyncStringViewPlanStepV4{
			Kind:    AsyncStringViewStepCommitOutcomeV4,
			Outcome: outcome,
		})
		return out
	}
	success := []AsyncStringViewPlanStepV4{asyncStringViewStepV4(AsyncStringViewStepWriteViewV4)}
	cancelled := []AsyncStringViewPlanStepV4{}
	if parented {
		success = append(success, AsyncStringViewPlanStepV4{
			Kind:   AsyncStringViewStepBirthLeaseV4,
			Lease:  base.Lease,
			Parent: base.Parent,
			Births: 1,
		})
		cancelled = append(cancelled, AsyncStringViewPlanStepV4{
			Kind:     AsyncStringViewStepReleaseUnselectedV4,
			Lease:    base.Lease,
			Releases: 1,
		})
	}
	cancelled = append(cancelled, asyncStringViewStepV4(AsyncStringViewStepWriteZeroViewV4))
	paths := []AsyncStringViewPlanPathV4{
		path("success", AsyncStringViewOutcomeSuccessV4, success...),
	}
	if base.Throwing {
		paths = append(paths, path("source_failed", AsyncStringViewOutcomeSourceFailedV4,
			asyncStringViewStepV4(AsyncStringViewStepWriteZeroViewV4),
			asyncStringViewStepV4(AsyncStringViewStepWriteFailureV4),
		))
	}
	return append(paths, path("cancelled", AsyncStringViewOutcomeCancelledV4, cancelled...))
}

// asyncStringViewConsumerPathsV4 covers join, nested try-await unwind, and
// teardown at one await site, in the section-8 release order.
func asyncStringViewConsumerPathsV4(base AsyncStringViewPlanPathV4) []AsyncStringViewPlanPathV4 {
	parented := asyncStringViewParentedV4(base)
	path := func(
		name string,
		outcome AsyncStringViewOutcomeV4,
		steps ...AsyncStringViewPlanStepV4,
	) AsyncStringViewPlanPathV4 {
		out := base
		out.Name, out.Side, out.Outcome = name, asyncStringViewPlanSideConsumerV4, outcome
		out.Steps = steps
		return out
	}
	join := func() []AsyncStringViewPlanStepV4 {
		return []AsyncStringViewPlanStepV4{
			asyncStringViewStepV4(AsyncStringViewStepPreflightV4),
			asyncStringViewStepV4(AsyncStringViewStepClaimV4),
			asyncStringViewStepV4(AsyncStringViewStepValidateViewV4),
		}
	}
	read := func() []AsyncStringViewPlanStepV4 {
		if !parented {
			return []AsyncStringViewPlanStepV4{
				asyncStringViewStepV4(AsyncStringViewStepReadStaticV4)}
		}
		return []AsyncStringViewPlanStepV4{{
			Kind:  AsyncStringViewStepMoveLeaseV4,
			Lease: base.Lease,
		}}
	}
	// release ends the selected error or view lease, then the retained
	// parent, then the frame when the frame ends here.
	release := func(selected AsyncStringViewStepKindV4, frame bool) []AsyncStringViewPlanStepV4 {
		var steps []AsyncStringViewPlanStepV4
		switch {
		case selected == AsyncStringViewStepReleaseErrorV4:
			steps = append(steps, AsyncStringViewPlanStepV4{Kind: selected, Releases: 1})
		case parented:
			steps = append(steps, AsyncStringViewPlanStepV4{
				Kind:     AsyncStringViewStepEndLeaseV4,
				Lease:    base.Lease,
				Releases: 1,
			})
		}
		if parented {
			steps = append(steps, AsyncStringViewPlanStepV4{
				Kind:   AsyncStringViewStepReleaseParentV4,
				Parent: base.Parent,
			})
		}
		if frame {
			steps = append(steps, asyncStringViewStepV4(AsyncStringViewStepReleaseFrameV4))
		}
		return steps
	}
	concat := func(parts ...[]AsyncStringViewPlanStepV4) []AsyncStringViewPlanStepV4 {
		var out []AsyncStringViewPlanStepV4
		for _, part := range parts {
			out = append(out, part...)
		}
		return out
	}
	paths := []AsyncStringViewPlanPathV4{
		path("join_success", AsyncStringViewOutcomeSuccessV4,
			concat(join(), read(), release(AsyncStringViewStepEndLeaseV4, false))...),
		path("join_busy", "",
			asyncStringViewStepV4(AsyncStringViewStepPreflightV4),
			asyncStringViewStepV4(AsyncStringViewStepPreserveTaskV4)),
	}
	if base.Throwing {
		failure := []AsyncStringViewPlanStepV4{
			asyncStringViewStepV4(AsyncStringViewStepReadFailureV4)}
		paths = append(paths,
			path("try_await_unwind_error", AsyncStringViewOutcomeSourceFailedV4,
				concat(join(), failure, release(AsyncStringViewStepReleaseErrorV4, true))...),
			path("try_await_unwind_view", AsyncStringViewOutcomeSuccessV4,
				concat(join(), read(), release(AsyncStringViewStepEndLeaseV4, true))...),
		)
	}
	for _, name := range AsyncStringViewTeardownPathsV4 {
		paths = append(paths, path(name, "", concat(
			[]AsyncStringViewPlanStepV4{
				asyncStringViewStepV4(AsyncStringViewStepClaimChildrenV4)},
			release(AsyncStringViewStepEndLeaseV4, true))...))
	}
	return paths
}

// ValidateAsyncStringViewCarrierPlanV4 checks every path invariant and then the
// exact rebuild from the certificate.
func ValidateAsyncStringViewCarrierPlanV4(
	certificate semantics.AsyncStringViewLifetimeCertificateV4,
	plan AsyncStringViewCarrierPlanV4,
) error {
	if plan.Schema != AsyncStringViewCarrierPlanSchemaV4 ||
		plan.Status != runtimeabi.AsyncStringViewCarrierStatusV4 ||
		plan.Selection != runtimeabi.AsyncStringViewCarrierSelectionV4 {
		return fmt.Errorf("async string view plan v4: schema, status, or selection mismatch")
	}
	digest, err := asyncStringViewPlanDigestV4(plan)
	if err != nil {
		return err
	}
	if plan.Digest != digest {
		return fmt.Errorf("async string view plan v4: plan digest mismatch")
	}
	for _, path := range plan.Paths {
		if err := asyncStringViewValidatePathV4(path); err != nil {
			return fmt.Errorf("async string view plan v4: %s %s %s: %w",
				path.Side, path.Site, path.Name, err)
		}
	}
	rebuilt, err := PlanAsyncStringViewCarrierV4(certificate)
	if err != nil {
		return err
	}
	if !reflect.DeepEqual(plan, rebuilt) {
		return fmt.Errorf("async string view plan v4: plan does not match the certificate")
	}
	return nil
}

// asyncStringViewProducerStepV4 lists the only steps a running Task may take.
var asyncStringViewProducerStepV4 = map[AsyncStringViewStepKindV4]bool{
	AsyncStringViewStepWriteViewV4:         true,
	AsyncStringViewStepBirthLeaseV4:        true,
	AsyncStringViewStepWriteFailureV4:      true,
	AsyncStringViewStepWriteZeroViewV4:     true,
	AsyncStringViewStepReleaseUnselectedV4: true,
	AsyncStringViewStepCommitOutcomeV4:     true,
}

func asyncStringViewValidatePathV4(path AsyncStringViewPlanPathV4) error {
	parented := path.ViewKind == runtimeabi.AsyncStringViewParentRetainedV4
	if !parented && path.ViewKind != runtimeabi.AsyncStringViewStaticV4 {
		return fmt.Errorf("view kind %d", path.ViewKind)
	}
	if path.Site == "" || parented != (path.Lease != "") || parented != (path.Parent != "") {
		return fmt.Errorf("path lease %q parent %q do not match the view kind",
			path.Lease, path.Parent)
	}
	births, releases, commits := 0, 0, 0
	index := map[AsyncStringViewStepKindV4][]int{}
	for position, step := range path.Steps {
		births += step.Births
		releases += step.Releases
		index[step.Kind] = append(index[step.Kind], position)
		if step.Kind == AsyncStringViewStepCommitOutcomeV4 {
			commits++
			if step.Outcome != path.Outcome {
				return fmt.Errorf("commit outcome %q differs from path outcome", step.Outcome)
			}
		} else if step.Outcome != "" {
			return fmt.Errorf("step %s names an outcome", step.Kind)
		}
		wantLease := step.Kind == AsyncStringViewStepBirthLeaseV4 ||
			step.Kind == AsyncStringViewStepReleaseUnselectedV4 ||
			step.Kind == AsyncStringViewStepMoveLeaseV4 ||
			step.Kind == AsyncStringViewStepEndLeaseV4
		if (step.Lease != "") != wantLease || (wantLease && step.Lease != path.Lease) {
			return fmt.Errorf("step %s lease %q", step.Kind, step.Lease)
		}
		wantParent := step.Kind == AsyncStringViewStepBirthLeaseV4 ||
			step.Kind == AsyncStringViewStepReleaseParentV4
		if (step.Parent != "") != wantParent || (wantParent && step.Parent != path.Parent) {
			return fmt.Errorf("step %s parent %q", step.Kind, step.Parent)
		}
		if !parented && (wantLease || wantParent) {
			return fmt.Errorf("static view step %s names a lease or parent", step.Kind)
		}
		wantBirth := step.Kind == AsyncStringViewStepBirthLeaseV4
		wantRelease := step.Kind == AsyncStringViewStepReleaseUnselectedV4 ||
			step.Kind == AsyncStringViewStepEndLeaseV4 ||
			step.Kind == AsyncStringViewStepReleaseErrorV4
		if step.Births != asyncStringViewOneV4(wantBirth) ||
			step.Releases != asyncStringViewOneV4(wantRelease) {
			return fmt.Errorf("step %s births=%d releases=%d", step.Kind, step.Births,
				step.Releases)
		}
	}
	count := func(kind AsyncStringViewStepKindV4) int { return len(index[kind]) }
	first := func(kind AsyncStringViewStepKindV4) int {
		if len(index[kind]) != 1 {
			return -1
		}
		return index[kind][0]
	}
	last := len(path.Steps) - 1
	if path.Side == asyncStringViewPlanSideProducerV4 {
		if last < 0 || commits != 1 || first(AsyncStringViewStepCommitOutcomeV4) != last {
			return fmt.Errorf("producer outcome is not written exactly once and last")
		}
		for _, step := range path.Steps {
			if !asyncStringViewProducerStepV4[step.Kind] {
				return fmt.Errorf("producer step %s is not a candidate write", step.Kind)
			}
		}
		switch path.Outcome {
		case AsyncStringViewOutcomeSuccessV4:
			if births != asyncStringViewOneV4(parented) || releases != 0 ||
				first(AsyncStringViewStepWriteViewV4) != 0 {
				return fmt.Errorf("success births=%d releases=%d", births, releases)
			}
		case AsyncStringViewOutcomeSourceFailedV4:
			if !path.Throwing || births != 0 || releases != 0 ||
				count(AsyncStringViewStepWriteFailureV4) != 1 {
				return fmt.Errorf("source failure births=%d releases=%d", births, releases)
			}
		case AsyncStringViewOutcomeCancelledV4:
			if births != 0 || releases != asyncStringViewOneV4(parented) ||
				(parented && first(AsyncStringViewStepReleaseUnselectedV4) != 0) {
				return fmt.Errorf("cancel does not end the unselected lease once first")
			}
		default:
			return fmt.Errorf("unknown producer outcome %q", path.Outcome)
		}
		return nil
	}
	if path.Side != asyncStringViewPlanSideConsumerV4 || commits != 0 || births != 0 {
		return fmt.Errorf("consumer path births=%d commits=%d", births, commits)
	}
	if count(AsyncStringViewStepEndLeaseV4) > 1 ||
		count(AsyncStringViewStepMoveLeaseV4) > 1 ||
		count(AsyncStringViewStepReleaseErrorV4) > 1 ||
		count(AsyncStringViewStepReleaseParentV4) > 1 {
		return fmt.Errorf("a lease, error, or parent is released twice")
	}
	frame := first(AsyncStringViewStepReleaseFrameV4)
	parent := first(AsyncStringViewStepReleaseParentV4)
	selected := first(AsyncStringViewStepEndLeaseV4)
	if failure := first(AsyncStringViewStepReleaseErrorV4); failure >= 0 {
		if selected >= 0 {
			return fmt.Errorf("both the error and the view lease are selected")
		}
		selected = failure
	}
	ordered := func(frameEnds bool) error {
		if parented && (parent < 0 || (selected >= 0 && selected > parent)) {
			return fmt.Errorf("retained parent is released before the selected lease or error")
		}
		if !parented && parent >= 0 {
			return fmt.Errorf("static view releases a retained parent")
		}
		if frameEnds && (frame != last || count(AsyncStringViewStepReleaseFrameV4) != 1) {
			return fmt.Errorf("frame is not released exactly once and last")
		}
		if !frameEnds && count(AsyncStringViewStepReleaseFrameV4) != 0 {
			return fmt.Errorf("join releases the frame")
		}
		return nil
	}
	join := func() bool {
		return first(AsyncStringViewStepPreflightV4) == 0 &&
			first(AsyncStringViewStepClaimV4) == 1 &&
			first(AsyncStringViewStepValidateViewV4) == 2
	}
	readsView := func() error {
		move := first(AsyncStringViewStepMoveLeaseV4)
		static := first(AsyncStringViewStepReadStaticV4)
		if parented && (move != 3 || static >= 0 || selected < move ||
			count(AsyncStringViewStepEndLeaseV4) != 1) {
			return fmt.Errorf("parent join does not move then end its one lease")
		}
		if !parented && (static != 3 || move >= 0 || releases != 0) {
			return fmt.Errorf("static join does not read without a lease")
		}
		return nil
	}
	switch path.Name {
	case "join_success":
		if path.Outcome != AsyncStringViewOutcomeSuccessV4 || !join() {
			return fmt.Errorf("join is not preflight, claim, validate")
		}
		if err := readsView(); err != nil {
			return err
		}
		return ordered(false)
	case "join_busy":
		if path.Outcome != "" || len(path.Steps) != 2 ||
			first(AsyncStringViewStepPreflightV4) != 0 ||
			first(AsyncStringViewStepPreserveTaskV4) != 1 {
			return fmt.Errorf("busy join does not preserve the Task")
		}
		return nil
	case "try_await_unwind_error":
		if !path.Throwing || path.Outcome != AsyncStringViewOutcomeSourceFailedV4 || !join() ||
			first(AsyncStringViewStepReadFailureV4) != 3 ||
			count(AsyncStringViewStepReleaseErrorV4) != 1 ||
			count(AsyncStringViewStepMoveLeaseV4) != 0 ||
			count(AsyncStringViewStepEndLeaseV4) != 0 {
			return fmt.Errorf("error unwind does not read and release the selected error")
		}
		return ordered(true)
	case "try_await_unwind_view":
		if !path.Throwing || path.Outcome != AsyncStringViewOutcomeSuccessV4 || !join() {
			return fmt.Errorf("view unwind is not a claimed successful join")
		}
		if err := readsView(); err != nil {
			return err
		}
		return ordered(true)
	}
	if !asyncStringViewTeardownV4(path.Name) || path.Outcome != "" ||
		first(AsyncStringViewStepClaimChildrenV4) != 0 ||
		count(AsyncStringViewStepMoveLeaseV4) != 0 ||
		count(AsyncStringViewStepReleaseErrorV4) != 0 ||
		releases != asyncStringViewOneV4(parented) {
		return fmt.Errorf("teardown releases=%d", releases)
	}
	return ordered(true)
}

func asyncStringViewOneV4(value bool) int {
	if value {
		return 1
	}
	return 0
}

func asyncStringViewTeardownV4(name string) bool {
	for _, teardown := range AsyncStringViewTeardownPathsV4 {
		if name == teardown {
			return true
		}
	}
	return false
}

func asyncStringViewPlanDigestV4(plan AsyncStringViewCarrierPlanV4) (string, error) {
	plan.Digest = ""
	raw, err := json.Marshal(plan)
	if err != nil {
		return "", fmt.Errorf("async string view plan v4: encode plan: %w", err)
	}
	sum := sha256.Sum256(raw)
	return "async-string-view-plan:sha256:" + hex.EncodeToString(sum[:]), nil
}
