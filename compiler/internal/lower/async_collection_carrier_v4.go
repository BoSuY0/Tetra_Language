package lower

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"reflect"
	"strconv"
	"strings"

	"tetra_language/compiler/internal/runtimeabi"
	"tetra_language/compiler/internal/semantics"
)

// The D4-P6 pure terminal plan of async_task_typed_carriers_successor_v4.md
// sections 5 and 8 for one set-8 or set-9 certificate. Each await site gets
// one scenario path per terminal case; a path lists the child (producer) and
// caller (consumer) steps of that case in order. It emits no code, selects no
// runtime, and has no production caller.
const AsyncCollectionCarrierPlanSchemaV4 = "tetra.async-collection-carrier-plan.v4"

// AsyncCollectionOutcomeV4 is the candidate outcome, written last.
type AsyncCollectionOutcomeV4 uint32

const (
	AsyncCollectionOutcomeSuccessV4            AsyncCollectionOutcomeV4 = 1
	AsyncCollectionOutcomeSourceFailedV4       AsyncCollectionOutcomeV4 = 2
	AsyncCollectionOutcomeConstructionFailedV4 AsyncCollectionOutcomeV4 = 3
	AsyncCollectionOutcomeCancelledV4          AsyncCollectionOutcomeV4 = 4
)

type AsyncCollectionStepKindV4 string

const (
	AsyncCollectionStepLendV4          AsyncCollectionStepKindV4 = "lend_argument"
	AsyncCollectionStepMoveArgumentV4  AsyncCollectionStepKindV4 = "move_argument"
	AsyncCollectionStepWriteFieldV4    AsyncCollectionStepKindV4 = "write_field"
	AsyncCollectionStepDropTokenV4     AsyncCollectionStepKindV4 = "drop_token"
	AsyncCollectionStepDropViewV4      AsyncCollectionStepKindV4 = "drop_view"
	AsyncCollectionStepReleaseSourceV4 AsyncCollectionStepKindV4 = "release_source"
	AsyncCollectionStepZeroSpanV4      AsyncCollectionStepKindV4 = "write_zero_span"
	AsyncCollectionStepDetailV4        AsyncCollectionStepKindV4 = "write_detail"
	AsyncCollectionStepErrorCarrierV4  AsyncCollectionStepKindV4 = "write_error_carrier"
	AsyncCollectionStepCommitV4        AsyncCollectionStepKindV4 = "commit_outcome"
	AsyncCollectionStepPreflightV4     AsyncCollectionStepKindV4 = "preflight"
	AsyncCollectionStepClaimV4         AsyncCollectionStepKindV4 = "claim"
	AsyncCollectionStepValidateV4      AsyncCollectionStepKindV4 = "validate_candidate"
	AsyncCollectionStepCommitMoveV4    AsyncCollectionStepKindV4 = "commit_move"
	AsyncCollectionStepReadFailureV4   AsyncCollectionStepKindV4 = "read_failure"
	AsyncCollectionStepTakeErrorV4     AsyncCollectionStepKindV4 = "take_error_carrier"
	AsyncCollectionStepClaimChildrenV4 AsyncCollectionStepKindV4 = "claim_children"
	AsyncCollectionStepReleaseResultV4 AsyncCollectionStepKindV4 = "release_result"
	AsyncCollectionStepEndLeaseV4      AsyncCollectionStepKindV4 = "end_lease"
	AsyncCollectionStepReleaseFrameV4  AsyncCollectionStepKindV4 = "release_frame"

	AsyncCollectionSideChildV4  = "child"
	AsyncCollectionSideCallerV4 = "caller"
)

// AsyncCollectionPlanPathNamesV4 are the scenario paths of one await site, in
// order; source_failed exists only when the await target throws.
var AsyncCollectionPlanPathNamesV4 = []string{
	"success", "source_failed", "construction_failed", "cancelled_before_candidate",
	"cancelled_after_candidate", "unobserved_drop", "unwind",
}

// AsyncCollectionPlanStepV4 is one step. Resource names the token or lease the
// step moves or releases: "lease:<arg>", "token:<arg>", or "token:result".
type AsyncCollectionPlanStepV4 struct {
	Side     string                    `json:"side"`
	Kind     AsyncCollectionStepKindV4 `json:"kind"`
	Resource string                    `json:"resource,omitempty"`
	Field    string                    `json:"field,omitempty"`
	Guard    string                    `json:"guard,omitempty"`
	Outcome  AsyncCollectionOutcomeV4  `json:"outcome,omitempty"`
	Births   int                       `json:"births"`
	Moves    int                       `json:"moves"`
	Releases int                       `json:"releases"`
}

type AsyncCollectionPlanPathV4 struct {
	Name    string                      `json:"name"`
	Outcome AsyncCollectionOutcomeV4    `json:"outcome,omitempty"`
	Steps   []AsyncCollectionPlanStepV4 `json:"steps"`
}

// AsyncCollectionPlanSiteV4 is one await site. ResultResource is the one
// resource the result carrier holds: the moved argument token the certificate
// proves the target returns unchanged (moves are not births), a child-owned
// token of a fresh result, or the parent lease of a borrowed []bool view.
// Every other consumed token is a source the child releases. ErrorCarrier is
// the checked E type and digest that source_failed writes.
type AsyncCollectionPlanSiteV4 struct {
	NodeID         string                                  `json:"node_id"`
	Target         string                                  `json:"target"`
	ResultKind     runtimeabi.AsyncCollectionCarrierKindV4 `json:"result_kind"`
	ResultResource string                                  `json:"result_resource"`
	Leases         []string                                `json:"leases,omitempty"`
	Tokens         []string                                `json:"tokens,omitempty"`
	Throwing       bool                                    `json:"throwing"`
	ErrorCarrier   string                                  `json:"error_carrier,omitempty"`
	Paths          []AsyncCollectionPlanPathV4             `json:"paths"`
}

type AsyncCollectionCarrierPlanV4 struct {
	Schema            string                      `json:"schema"`
	Status            string                      `json:"status"`
	Selection         string                      `json:"selection"`
	FunctionID        string                      `json:"function_id"`
	CarrierContract   string                      `json:"carrier_contract"`
	CertificateDigest string                      `json:"certificate_digest"`
	Sites             []AsyncCollectionPlanSiteV4 `json:"sites"`
	Digest            string                      `json:"digest"`
}

// PlanAsyncCollectionCarrierV4 derives every terminal path of one certificate.
// The caller must have validated the certificate against checked source.
func PlanAsyncCollectionCarrierV4(
	certificate semantics.AsyncCollectionCarrierCertificateV4,
) (AsyncCollectionCarrierPlanV4, error) {
	contract := runtimeabi.AsyncCollectionCarrierContractDigestV4()
	if certificate.Schema != semantics.AsyncCollectionCertificateSchemaV4 ||
		certificate.Status != runtimeabi.AsyncCollectionCarrierStatusV4 ||
		certificate.Selection != runtimeabi.AsyncCollectionCarrierSelectionV4 ||
		certificate.CarrierContract != contract || certificate.Births != 0 ||
		certificate.Digest == "" || certificate.FunctionID == "" ||
		len(certificate.AwaitSites) == 0 {
		return AsyncCollectionCarrierPlanV4{}, fmt.Errorf(
			"async collection plan v4: certificate is not an unselected P6 certificate")
	}
	plan := AsyncCollectionCarrierPlanV4{
		Schema:            AsyncCollectionCarrierPlanSchemaV4,
		Status:            runtimeabi.AsyncCollectionCarrierStatusV4,
		Selection:         runtimeabi.AsyncCollectionCarrierSelectionV4,
		FunctionID:        certificate.FunctionID,
		CarrierContract:   contract,
		CertificateDigest: certificate.Digest,
	}
	for _, site := range certificate.AwaitSites {
		planned, err := asyncCollectionPlanSiteV4(site)
		if err != nil {
			return AsyncCollectionCarrierPlanV4{}, err
		}
		plan.Sites = append(plan.Sites, planned)
	}
	digest, err := asyncCollectionPlanDigestV4(plan)
	if err != nil {
		return AsyncCollectionCarrierPlanV4{}, err
	}
	plan.Digest = digest
	return plan, nil
}

func asyncCollectionPlanSiteV4(
	site semantics.AsyncCollectionAwaitSiteV4,
) (AsyncCollectionPlanSiteV4, error) {
	if err := runtimeabi.ValidateAsyncCollectionCarrierLayoutV4(site.Result); err != nil {
		return AsyncCollectionPlanSiteV4{}, err
	}
	out := AsyncCollectionPlanSiteV4{
		NodeID:     site.NodeID,
		Target:     site.Target,
		ResultKind: site.Result.Kind,
		Throwing:   site.Error != nil,
	}
	if site.Error != nil {
		if site.Error.TypeName == "" || site.Error.Digest == "" {
			return AsyncCollectionPlanSiteV4{}, fmt.Errorf(
				"async collection plan v4: await %s error carrier is incomplete", site.NodeID)
		}
		out.ErrorCarrier = site.Error.TypeName + "@" + site.Error.Digest
	}
	source := ""
	for _, argument := range site.Arguments {
		name := strconv.Itoa(argument.Index)
		resource := ""
		switch argument.Transfer {
		case semantics.AsyncCollectionTransferLeaseV4:
			resource = "lease:" + name
			out.Leases = append(out.Leases, resource)
		case semantics.AsyncCollectionTransferMoveV4:
			resource = "token:" + name
			out.Tokens = append(out.Tokens, resource)
		case semantics.AsyncCollectionTransferCopyV4:
		default:
			return AsyncCollectionPlanSiteV4{}, fmt.Errorf(
				"async collection plan v4: argument %d transfer %q", argument.Index,
				argument.Transfer)
		}
		if site.ResultSource == semantics.AsyncCollectionResultArgumentPrefixV4+name {
			source = resource
		}
	}
	borrowed := site.Result.ViewLeaves != 0
	switch {
	case borrowed && site.ResultTransfer == semantics.AsyncCollectionTransferLeaseV4 &&
		strings.HasPrefix(source, "lease:"):
		// Join moves the same lease; the last holder ends it once.
		out.ResultResource = source
	case !borrowed && site.ResultTransfer == semantics.AsyncCollectionTransferMoveV4 &&
		strings.HasPrefix(source, "token:"):
		// The proved pass-through token moves through the child.
		out.ResultResource = source
	case !borrowed && site.ResultTransfer == semantics.AsyncCollectionTransferMoveV4 &&
		site.ResultSource == semantics.AsyncCollectionResultFreshV4:
		// A fresh result is a child-owned token; every consumed token is a source.
		out.ResultResource = "token:result"
	default:
		return AsyncCollectionPlanSiteV4{}, fmt.Errorf(
			"async collection plan v4: await %s result source %q is not proved", site.NodeID,
			site.ResultSource)
	}
	for _, name := range AsyncCollectionPlanPathNamesV4 {
		if name == "source_failed" && !out.Throwing {
			continue
		}
		out.Paths = append(out.Paths, asyncCollectionPlanPathV4(out, site.Result, name))
	}
	return out, nil
}

func asyncCollectionStepV4(
	side string,
	kind AsyncCollectionStepKindV4,
	resource string,
) AsyncCollectionPlanStepV4 {
	return AsyncCollectionPlanStepV4{Side: side, Kind: kind, Resource: resource}
}

// asyncCollectionPlanPathV4 builds one scenario per section 8:
//   - cancel before the candidate cleans up and publishes nothing;
//   - cancel after the candidate drops the carrier in reverse guarded order,
//     then publishes cancelled;
//   - a public success or source_failed is never relabeled;
//   - after join only the caller cleans up;
//   - unwind releases sidecars in reverse leaf order, then retained entries,
//     then the frame.
func asyncCollectionPlanPathV4(
	site AsyncCollectionPlanSiteV4,
	layout runtimeabi.AsyncCollectionCarrierLayoutV4,
	name string,
) AsyncCollectionPlanPathV4 {
	child, caller := AsyncCollectionSideChildV4, AsyncCollectionSideCallerV4
	borrowed := layout.ViewLeaves != 0
	steps := []AsyncCollectionPlanStepV4{}
	for _, lease := range site.Leases {
		steps = append(steps, asyncCollectionStepV4(caller, AsyncCollectionStepLendV4, lease))
	}
	for _, token := range site.Tokens {
		move := asyncCollectionStepV4(caller, AsyncCollectionStepMoveArgumentV4, token)
		move.Moves = 1
		steps = append(steps, move)
	}
	writes := func() {
		for _, field := range layout.Fields {
			step := asyncCollectionStepV4(child, AsyncCollectionStepWriteFieldV4, "")
			step.Field, step.Guard = field.Path, asyncCollectionGuardV4(field)
			if field.Role == runtimeabi.AsyncCollectionFieldTokenV4 ||
				field.Role == runtimeabi.AsyncCollectionFieldViewProofV4 {
				step.Resource = site.ResultResource
			}
			steps = append(steps, step)
		}
	}
	commit := func(outcome AsyncCollectionOutcomeV4) {
		step := asyncCollectionStepV4(child, AsyncCollectionStepCommitV4, "")
		step.Outcome = outcome
		steps = append(steps, step)
	}
	// releaseSources releases, on the child, every consumed token the result
	// does not carry; all reports whether the result token is released too.
	releaseSources := func(all bool) {
		for _, token := range site.Tokens {
			if token == site.ResultResource && !all {
				continue
			}
			release := asyncCollectionStepV4(child, AsyncCollectionStepReleaseSourceV4, token)
			release.Releases = 1
			steps = append(steps, release)
		}
	}
	// failure: the child is the final owner of every consumed source token. A
	// source_failed candidate carries the checked E carrier with zero detail;
	// construction failure has a zero span and the checked status detail.
	failure := func(outcome AsyncCollectionOutcomeV4) {
		releaseSources(true)
		if outcome == AsyncCollectionOutcomeSourceFailedV4 {
			step := asyncCollectionStepV4(child, AsyncCollectionStepErrorCarrierV4, "")
			step.Field = site.ErrorCarrier
			steps = append(steps, step)
		} else {
			steps = append(steps,
				asyncCollectionStepV4(child, AsyncCollectionStepZeroSpanV4, ""),
				asyncCollectionStepV4(child, AsyncCollectionStepDetailV4, ""))
		}
		commit(outcome)
	}
	endLeases := func(skip string) {
		for _, lease := range site.Leases {
			if lease == skip {
				continue
			}
			end := asyncCollectionStepV4(caller, AsyncCollectionStepEndLeaseV4, lease)
			end.Releases = 1
			steps = append(steps, end)
		}
	}
	join := func() {
		steps = append(steps,
			asyncCollectionStepV4(caller, AsyncCollectionStepPreflightV4, ""),
			asyncCollectionStepV4(caller, AsyncCollectionStepClaimV4, ""),
			asyncCollectionStepV4(caller, AsyncCollectionStepValidateV4, ""))
	}
	// releaseResult ends the one result resource in reverse leaf order. A
	// borrowed result is the parent lease; an owned result is its token.
	releaseResult := func() {
		kind := AsyncCollectionStepReleaseResultV4
		if borrowed {
			kind = AsyncCollectionStepEndLeaseV4
		}
		for index := len(layout.Fields) - 1; index >= 0; index-- {
			field := layout.Fields[index]
			if field.Role != runtimeabi.AsyncCollectionFieldTokenV4 &&
				field.Role != runtimeabi.AsyncCollectionFieldViewProofV4 {
				continue
			}
			release := asyncCollectionStepV4(caller, kind, site.ResultResource)
			release.Field, release.Guard = field.Path, asyncCollectionGuardV4(field)
			release.Releases = 1
			steps = append(steps, release)
		}
	}
	resultLease := ""
	if borrowed {
		resultLease = site.ResultResource
	}
	path := AsyncCollectionPlanPathV4{Name: name}
	switch name {
	case "success":
		writes()
		releaseSources(false)
		commit(AsyncCollectionOutcomeSuccessV4)
		join()
		move := asyncCollectionStepV4(caller, AsyncCollectionStepCommitMoveV4,
			site.ResultResource)
		move.Moves = 1
		steps = append(steps, move)
		endLeases(resultLease)
		releaseResult()
		path.Outcome = AsyncCollectionOutcomeSuccessV4
	case "source_failed", "construction_failed":
		path.Outcome = AsyncCollectionOutcomeSourceFailedV4
		if name == "construction_failed" {
			path.Outcome = AsyncCollectionOutcomeConstructionFailedV4
		}
		failure(path.Outcome)
		join()
		read := asyncCollectionStepV4(caller, AsyncCollectionStepReadFailureV4, "")
		if name == "source_failed" {
			// try await moves the exact E carrier to the catch or propagation path.
			read = asyncCollectionStepV4(caller, AsyncCollectionStepTakeErrorV4, "")
			read.Field = site.ErrorCarrier
		}
		steps = append(steps, read)
		endLeases("")
	case "cancelled_before_candidate":
		for _, token := range site.Tokens {
			release := asyncCollectionStepV4(child, AsyncCollectionStepReleaseSourceV4, token)
			release.Releases = 1
			steps = append(steps, release)
		}
		steps = append(steps,
			asyncCollectionStepV4(caller, AsyncCollectionStepClaimChildrenV4, ""))
		endLeases("")
		steps = append(steps,
			asyncCollectionStepV4(caller, AsyncCollectionStepReleaseFrameV4, ""))
	case "cancelled_after_candidate":
		writes()
		for index := len(layout.Fields) - 1; index >= 0; index-- {
			field := layout.Fields[index]
			drop := AsyncCollectionPlanStepV4{}
			switch field.Role {
			case runtimeabi.AsyncCollectionFieldTokenV4:
				drop = asyncCollectionStepV4(child, AsyncCollectionStepDropTokenV4,
					site.ResultResource)
				drop.Releases = 1
			case runtimeabi.AsyncCollectionFieldViewProofV4:
				// A view never ends the parent lease; the caller does.
				drop = asyncCollectionStepV4(child, AsyncCollectionStepDropViewV4,
					site.ResultResource)
			default:
				continue
			}
			drop.Field, drop.Guard = field.Path, asyncCollectionGuardV4(field)
			steps = append(steps, drop)
		}
		releaseSources(false)
		steps = append(steps, asyncCollectionStepV4(child, AsyncCollectionStepZeroSpanV4, ""))
		commit(AsyncCollectionOutcomeCancelledV4)
		join()
		steps = append(steps, asyncCollectionStepV4(caller, AsyncCollectionStepReadFailureV4, ""))
		endLeases("")
		path.Outcome = AsyncCollectionOutcomeCancelledV4
	case "unobserved_drop", "unwind":
		writes()
		releaseSources(false)
		commit(AsyncCollectionOutcomeSuccessV4)
		steps = append(steps,
			asyncCollectionStepV4(caller, AsyncCollectionStepClaimChildrenV4, ""))
		releaseResult()
		endLeases(resultLease)
		steps = append(steps,
			asyncCollectionStepV4(caller, AsyncCollectionStepReleaseFrameV4, ""))
		path.Outcome = AsyncCollectionOutcomeSuccessV4
	}
	path.Steps = steps
	return path
}

func asyncCollectionGuardV4(field runtimeabi.AsyncCollectionCarrierFieldV4) string {
	if field.Guard == "" {
		return ""
	}
	return field.Guard + "==" + strconv.FormatUint(uint64(field.GuardValue), 10)
}

// ValidateAsyncCollectionCarrierPlanV4 checks every path invariant and then
// the exact rebuild from the certificate.
func ValidateAsyncCollectionCarrierPlanV4(
	certificate semantics.AsyncCollectionCarrierCertificateV4,
	plan AsyncCollectionCarrierPlanV4,
) error {
	if plan.Schema != AsyncCollectionCarrierPlanSchemaV4 ||
		plan.Status != runtimeabi.AsyncCollectionCarrierStatusV4 ||
		plan.Selection != runtimeabi.AsyncCollectionCarrierSelectionV4 {
		return fmt.Errorf("async collection plan v4: schema, status, or selection mismatch")
	}
	digest, err := asyncCollectionPlanDigestV4(plan)
	if err != nil {
		return err
	}
	if plan.Digest != digest {
		return fmt.Errorf("async collection plan v4: plan digest mismatch")
	}
	for _, site := range plan.Sites {
		for _, path := range site.Paths {
			if err := asyncCollectionValidatePathV4(site, path); err != nil {
				return fmt.Errorf("async collection plan v4: %s %s: %w",
					site.NodeID, path.Name, err)
			}
		}
	}
	rebuilt, err := PlanAsyncCollectionCarrierV4(certificate)
	if err != nil {
		return err
	}
	if !reflect.DeepEqual(plan, rebuilt) {
		return fmt.Errorf("async collection plan v4: plan does not match the certificate")
	}
	return nil
}

var asyncCollectionStepSidesV4 = map[AsyncCollectionStepKindV4]string{
	AsyncCollectionStepLendV4:          AsyncCollectionSideCallerV4,
	AsyncCollectionStepMoveArgumentV4:  AsyncCollectionSideCallerV4,
	AsyncCollectionStepWriteFieldV4:    AsyncCollectionSideChildV4,
	AsyncCollectionStepDropTokenV4:     AsyncCollectionSideChildV4,
	AsyncCollectionStepDropViewV4:      AsyncCollectionSideChildV4,
	AsyncCollectionStepReleaseSourceV4: AsyncCollectionSideChildV4,
	AsyncCollectionStepZeroSpanV4:      AsyncCollectionSideChildV4,
	AsyncCollectionStepDetailV4:        AsyncCollectionSideChildV4,
	AsyncCollectionStepErrorCarrierV4:  AsyncCollectionSideChildV4,
	AsyncCollectionStepCommitV4:        AsyncCollectionSideChildV4,
	AsyncCollectionStepPreflightV4:     AsyncCollectionSideCallerV4,
	AsyncCollectionStepClaimV4:         AsyncCollectionSideCallerV4,
	AsyncCollectionStepValidateV4:      AsyncCollectionSideCallerV4,
	AsyncCollectionStepCommitMoveV4:    AsyncCollectionSideCallerV4,
	AsyncCollectionStepReadFailureV4:   AsyncCollectionSideCallerV4,
	AsyncCollectionStepTakeErrorV4:     AsyncCollectionSideCallerV4,
	AsyncCollectionStepClaimChildrenV4: AsyncCollectionSideCallerV4,
	AsyncCollectionStepReleaseResultV4: AsyncCollectionSideCallerV4,
	AsyncCollectionStepEndLeaseV4:      AsyncCollectionSideCallerV4,
	AsyncCollectionStepReleaseFrameV4:  AsyncCollectionSideCallerV4,
}

// asyncCollectionValidatePathV4 enforces the section-8 invariants on one path:
// no births, outcome written once and last on the child side, no child step
// after the caller claims, every existing resource released exactly once, at
// most one token or lease move back to the caller, the unwind order, and the
// section-3 failure spans: source_failed writes and takes the exact checked E
// carrier with zero detail, and only construction failure writes a zero span
// with a status detail.
func asyncCollectionValidatePathV4(
	site AsyncCollectionPlanSiteV4,
	path AsyncCollectionPlanPathV4,
) error {
	known := map[string]bool{site.ResultResource: true}
	for _, resource := range append(append([]string{}, site.Leases...), site.Tokens...) {
		known[resource] = true
	}
	releases := map[string]int{}
	exists := map[string]bool{}
	commits, joinMoves := 0, 0
	var outcome AsyncCollectionOutcomeV4
	callerStarted, claimed, framed := false, false, false
	lastResult, firstLeaseEnd := -1, -1
	kinds := map[AsyncCollectionStepKindV4]int{}
	for position, step := range path.Steps {
		kinds[step.Kind]++
		side, ok := asyncCollectionStepSidesV4[step.Kind]
		if !ok || side != step.Side {
			return fmt.Errorf("step %d %s is not a %s step", position, step.Kind, step.Side)
		}
		if step.Births != 0 {
			return fmt.Errorf("step %d %s births an allocation", position, step.Kind)
		}
		if step.Resource != "" && !known[step.Resource] {
			return fmt.Errorf("step %d names unknown resource %q", position, step.Resource)
		}
		if framed {
			return fmt.Errorf("step %d %s follows release_frame", position, step.Kind)
		}
		if step.Side == AsyncCollectionSideChildV4 && claimed {
			return fmt.Errorf("child step %d %s follows the caller claim", position, step.Kind)
		}
		if step.Side == AsyncCollectionSideChildV4 && commits != 0 {
			return fmt.Errorf("child step %d %s follows commit_outcome", position, step.Kind)
		}
		if step.Side == AsyncCollectionSideCallerV4 && step.Kind != AsyncCollectionStepLendV4 &&
			step.Kind != AsyncCollectionStepMoveArgumentV4 {
			callerStarted = true
		} else if step.Side == AsyncCollectionSideCallerV4 && callerStarted {
			return fmt.Errorf("step %d %s follows the caller join", position, step.Kind)
		}
		if step.Outcome != 0 && step.Kind != AsyncCollectionStepCommitV4 {
			return fmt.Errorf("step %d %s carries an outcome", position, step.Kind)
		}
		wantMoves := 0
		if step.Kind == AsyncCollectionStepMoveArgumentV4 ||
			step.Kind == AsyncCollectionStepCommitMoveV4 {
			wantMoves = 1
		}
		if step.Moves != wantMoves {
			return fmt.Errorf("step %d %s moves %d", position, step.Kind, step.Moves)
		}
		wantReleases := 0
		switch step.Kind {
		case AsyncCollectionStepDropTokenV4, AsyncCollectionStepReleaseSourceV4,
			AsyncCollectionStepReleaseResultV4, AsyncCollectionStepEndLeaseV4:
			wantReleases = 1
		}
		if step.Releases != wantReleases {
			return fmt.Errorf("step %d %s releases %d", position, step.Kind, step.Releases)
		}
		if wantReleases != 0 || wantMoves != 0 || step.Kind == AsyncCollectionStepLendV4 ||
			step.Kind == AsyncCollectionStepDropViewV4 {
			if step.Resource == "" {
				return fmt.Errorf("step %d %s names no resource", position, step.Kind)
			}
		}
		switch step.Kind {
		case AsyncCollectionStepLendV4, AsyncCollectionStepMoveArgumentV4:
			exists[step.Resource] = true
		case AsyncCollectionStepWriteFieldV4:
			if step.Resource != "" {
				if step.Resource != site.ResultResource {
					return fmt.Errorf("step %d writes a foreign resource", position)
				}
				exists[step.Resource] = true
			}
		case AsyncCollectionStepCommitV4:
			commits++
			outcome = step.Outcome
		case AsyncCollectionStepClaimV4, AsyncCollectionStepClaimChildrenV4:
			claimed = true
		case AsyncCollectionStepCommitMoveV4:
			if step.Resource != site.ResultResource || outcome != AsyncCollectionOutcomeSuccessV4 {
				return fmt.Errorf("step %d moves a non-success result", position)
			}
			joinMoves++
		case AsyncCollectionStepReleaseResultV4:
			if step.Resource != site.ResultResource {
				return fmt.Errorf("step %d releases a foreign result", position)
			}
			lastResult = position
		case AsyncCollectionStepEndLeaseV4:
			if step.Resource == site.ResultResource {
				lastResult = position
			} else if firstLeaseEnd < 0 {
				firstLeaseEnd = position
			}
		case AsyncCollectionStepReleaseFrameV4:
			framed = true
		case AsyncCollectionStepDropTokenV4, AsyncCollectionStepDropViewV4:
			if step.Resource != site.ResultResource {
				return fmt.Errorf("step %d drops a foreign resource", position)
			}
		case AsyncCollectionStepErrorCarrierV4, AsyncCollectionStepTakeErrorV4:
			if site.ErrorCarrier == "" || step.Field != site.ErrorCarrier {
				return fmt.Errorf("step %d %s names error carrier %q", position, step.Kind,
					step.Field)
			}
		}
		if step.Releases != 0 {
			if !exists[step.Resource] {
				return fmt.Errorf("step %d releases %s before it exists", position,
					step.Resource)
			}
			releases[step.Resource]++
		}
	}
	for resource := range exists {
		if releases[resource] != 1 {
			return fmt.Errorf("%s is released %d times", resource, releases[resource])
		}
	}
	for resource := range releases {
		if !exists[resource] {
			return fmt.Errorf("%s is released but never exists", resource)
		}
	}
	if path.Name == "cancelled_before_candidate" {
		if commits != 0 || path.Outcome != 0 {
			return fmt.Errorf("cancel before the candidate publishes an outcome")
		}
	} else if commits != 1 || outcome != path.Outcome {
		return fmt.Errorf("outcome %d committed %d times, path says %d", outcome, commits,
			path.Outcome)
	}
	if joinMoves > 1 || (path.Name == "success") != (joinMoves == 1) {
		return fmt.Errorf("path moves %d result resources to the caller", joinMoves)
	}
	if err := asyncCollectionValidateFailureSpanV4(path, kinds); err != nil {
		return err
	}
	if path.Name == "unwind" || path.Name == "unobserved_drop" {
		if lastResult < 0 || !framed || (firstLeaseEnd >= 0 && firstLeaseEnd < lastResult) {
			return fmt.Errorf("unwind order is not sidecars, retained entries, frame")
		}
	}
	return nil
}

// asyncCollectionValidateFailureSpanV4 checks which failure span each path
// writes and how the caller reads it.
func asyncCollectionValidateFailureSpanV4(
	path AsyncCollectionPlanPathV4,
	kinds map[AsyncCollectionStepKindV4]int,
) error {
	want := map[AsyncCollectionStepKindV4]int{}
	switch path.Name {
	case "source_failed":
		want[AsyncCollectionStepErrorCarrierV4] = 1
		want[AsyncCollectionStepTakeErrorV4] = 1
	case "construction_failed":
		want[AsyncCollectionStepZeroSpanV4] = 1
		want[AsyncCollectionStepDetailV4] = 1
		want[AsyncCollectionStepReadFailureV4] = 1
	case "cancelled_after_candidate":
		want[AsyncCollectionStepZeroSpanV4] = 1
		want[AsyncCollectionStepReadFailureV4] = 1
	}
	for _, kind := range []AsyncCollectionStepKindV4{
		AsyncCollectionStepErrorCarrierV4, AsyncCollectionStepTakeErrorV4,
		AsyncCollectionStepZeroSpanV4, AsyncCollectionStepDetailV4,
		AsyncCollectionStepReadFailureV4,
	} {
		if kinds[kind] != want[kind] {
			return fmt.Errorf("%s path has %d %s steps, want %d", path.Name, kinds[kind],
				kind, want[kind])
		}
	}
	return nil
}

func asyncCollectionPlanDigestV4(plan AsyncCollectionCarrierPlanV4) (string, error) {
	plan.Digest = ""
	raw, err := json.Marshal(plan)
	if err != nil {
		return "", fmt.Errorf("async collection plan v4: encode plan: %w", err)
	}
	sum := sha256.Sum256(raw)
	return "async-collection-plan:sha256:" + hex.EncodeToString(sum[:]), nil
}
