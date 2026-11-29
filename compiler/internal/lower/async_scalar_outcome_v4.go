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

// The D4-P4 pure terminal plan of async_task_typed_carriers_successor_v4.md
// sections 4 and 8 for one certified scalar Task. It emits no code, selects no
// runtime, and has no production caller.
const AsyncScalarOutcomePlanSchemaV4 = "tetra.async-scalar-outcome-plan.v4"

type AsyncScalarStepKindV4 string

const (
	AsyncScalarStepClaimWinnerV4     AsyncScalarStepKindV4 = "claim_winner"
	AsyncScalarStepExcludeReadersV4  AsyncScalarStepKindV4 = "exclude_readers"
	AsyncScalarStepWriteFieldV4      AsyncScalarStepKindV4 = "write_carrier_field"
	AsyncScalarStepReadFieldV4       AsyncScalarStepKindV4 = "read_carrier_field"
	AsyncScalarStepUnwindFieldV4     AsyncScalarStepKindV4 = "unwind_carrier_field"
	AsyncScalarStepWriteHeaderV4     AsyncScalarStepKindV4 = "write_candidate_header"
	AsyncScalarStepCommitOutcomeV4   AsyncScalarStepKindV4 = "commit_outcome"
	AsyncScalarStepCancelIgnoredV4   AsyncScalarStepKindV4 = "cancel_ignored"
	AsyncScalarStepCommitMoveV4      AsyncScalarStepKindV4 = "commit_carrier_move"
	AsyncScalarStepReleaseRetainedV4 AsyncScalarStepKindV4 = "release_retained_entries"
	AsyncScalarStepReleaseEnvelopeV4 AsyncScalarStepKindV4 = "release_result_envelope"
	AsyncScalarStepReleaseFrameV4    AsyncScalarStepKindV4 = "release_frame"
	asyncScalarPlanCarrierResultV4                         = "result"
	asyncScalarPlanCarrierErrorV4                          = "error"
	asyncScalarPlanSideProducerV4                          = "producer"
	asyncScalarPlanSideConsumerV4                          = "consumer"
	asyncScalarPlanReleaseNoneV4                           = "none"
)

type AsyncScalarOutcomeStepV4 struct {
	Kind    AsyncScalarStepKindV4             `json:"kind"`
	Carrier string                            `json:"carrier,omitempty"`
	Path    string                            `json:"path,omitempty"`
	Offset  uint32                            `json:"offset"`
	Role    runtimeabi.AsyncScalarFieldRoleV4 `json:"role,omitempty"`
	Outcome runtimeabi.AsyncScalarOutcomeV4   `json:"outcome"`
	Release string                            `json:"release"`
	Births  int                               `json:"births"`
}

type AsyncScalarOutcomePathV4 struct {
	Name    string                          `json:"name"`
	Side    string                          `json:"side"`
	Carrier string                          `json:"carrier,omitempty"`
	Outcome runtimeabi.AsyncScalarOutcomeV4 `json:"outcome"`
	Steps   []AsyncScalarOutcomeStepV4      `json:"steps"`
}

type AsyncScalarOutcomePlanV4 struct {
	Schema            string                     `json:"schema"`
	Status            string                     `json:"status"`
	Selection         string                     `json:"selection"`
	FunctionID        string                     `json:"function_id"`
	CertificateDigest string                     `json:"certificate_digest"`
	Paths             []AsyncScalarOutcomePathV4 `json:"paths"`
	Digest            string                     `json:"digest"`
}

// PlanAsyncScalarOutcomeV4 derives every terminal path of a certified Task.
func PlanAsyncScalarOutcomeV4(
	certificate semantics.AsyncScalarOutcomeCertificateV4,
) (AsyncScalarOutcomePlanV4, error) {
	if _, err := certificate.CandidateContract(); err != nil {
		return AsyncScalarOutcomePlanV4{}, fmt.Errorf("async scalar plan v4: %w", err)
	}
	if certificate.Digest == "" || certificate.FunctionID == "" ||
		certificate.Status != runtimeabi.AsyncScalarOutcomeStatusV4 ||
		certificate.Selection != runtimeabi.AsyncScalarOutcomeSelectionV4 {
		return AsyncScalarOutcomePlanV4{}, fmt.Errorf(
			"async scalar plan v4: certificate is incomplete or selected",
		)
	}
	result := certificate.Result
	paths := []AsyncScalarOutcomePathV4{
		asyncScalarProducerPathV4("success", asyncScalarPlanCarrierResultV4, &result,
			runtimeabi.AsyncScalarOutcomeSuccessV4, false),
	}
	if certificate.Error != nil {
		failure := *certificate.Error
		paths = append(paths, asyncScalarProducerPathV4("source_failed",
			asyncScalarPlanCarrierErrorV4, &failure,
			runtimeabi.AsyncScalarOutcomeSourceFailedV4, false))
	}
	paths = append(paths,
		asyncScalarProducerPathV4("construction_failed", asyncScalarPlanCarrierResultV4,
			&result, runtimeabi.AsyncScalarOutcomeConstructionFailedV4, true),
		asyncScalarProducerPathV4("cancel_before_publication", "", nil,
			runtimeabi.AsyncScalarOutcomeCancelledV4, false),
		asyncScalarCancelAfterCommitPathV4("cancel_after_success_commit",
			asyncScalarPlanCarrierResultV4, result, runtimeabi.AsyncScalarOutcomeSuccessV4),
	)
	if certificate.Error != nil {
		paths = append(paths, asyncScalarCancelAfterCommitPathV4(
			"cancel_after_failure_commit", asyncScalarPlanCarrierErrorV4,
			*certificate.Error, runtimeabi.AsyncScalarOutcomeSourceFailedV4))
	}
	paths = append(paths, asyncScalarConsumerPathV4("join_success",
		asyncScalarPlanCarrierResultV4, &result, runtimeabi.AsyncScalarOutcomeSuccessV4))
	if certificate.Error != nil {
		failure := *certificate.Error
		paths = append(paths, asyncScalarConsumerPathV4("join_failed",
			asyncScalarPlanCarrierErrorV4, &failure,
			runtimeabi.AsyncScalarOutcomeSourceFailedV4))
	}
	paths = append(paths,
		asyncScalarConsumerPathV4("join_cancelled", "", nil,
			runtimeabi.AsyncScalarOutcomeCancelledV4),
		asyncScalarConsumerPathV4("unobserved", "", nil, 0),
	)
	plan := AsyncScalarOutcomePlanV4{
		Schema:            AsyncScalarOutcomePlanSchemaV4,
		Status:            runtimeabi.AsyncScalarOutcomeStatusV4,
		Selection:         runtimeabi.AsyncScalarOutcomeSelectionV4,
		FunctionID:        certificate.FunctionID,
		CertificateDigest: certificate.Digest,
		Paths:             paths,
	}
	digest, err := asyncScalarOutcomePlanDigestV4(plan)
	if err != nil {
		return AsyncScalarOutcomePlanV4{}, err
	}
	plan.Digest = digest
	return plan, nil
}

func asyncScalarStepV4(kind AsyncScalarStepKindV4) AsyncScalarOutcomeStepV4 {
	return AsyncScalarOutcomeStepV4{Kind: kind, Release: asyncScalarPlanReleaseNoneV4}
}

func asyncScalarFieldStepsV4(
	kind AsyncScalarStepKindV4,
	carrier string,
	layout runtimeabi.AsyncScalarCarrierLayoutV4,
	reverse bool,
) []AsyncScalarOutcomeStepV4 {
	steps := make([]AsyncScalarOutcomeStepV4, 0, len(layout.Fields))
	for index := range layout.Fields {
		field := layout.Fields[index]
		if reverse {
			field = layout.Fields[len(layout.Fields)-1-index]
		}
		step := asyncScalarStepV4(kind)
		step.Carrier = carrier
		step.Path = field.Path
		step.Offset = field.Offset
		step.Role = field.Role
		steps = append(steps, step)
	}
	return steps
}

func asyncScalarProducerPathV4(
	name string,
	carrier string,
	layout *runtimeabi.AsyncScalarCarrierLayoutV4,
	outcome runtimeabi.AsyncScalarOutcomeV4,
	unwind bool,
) AsyncScalarOutcomePathV4 {
	steps := []AsyncScalarOutcomeStepV4{
		asyncScalarStepV4(AsyncScalarStepClaimWinnerV4),
		asyncScalarStepV4(AsyncScalarStepExcludeReadersV4),
	}
	if layout != nil {
		steps = append(steps, asyncScalarFieldStepsV4(AsyncScalarStepWriteFieldV4, carrier,
			*layout, false)...)
		if unwind {
			steps = append(steps, asyncScalarFieldStepsV4(AsyncScalarStepUnwindFieldV4,
				carrier, *layout, true)...)
		}
	}
	header := asyncScalarStepV4(AsyncScalarStepWriteHeaderV4)
	header.Outcome = outcome
	commit := asyncScalarStepV4(AsyncScalarStepCommitOutcomeV4)
	commit.Outcome = outcome
	steps = append(steps, header, commit,
		asyncScalarStepV4(AsyncScalarStepReleaseRetainedV4),
		asyncScalarStepV4(AsyncScalarStepReleaseFrameV4))
	pathCarrier := carrier
	if unwind {
		pathCarrier = ""
	}
	return AsyncScalarOutcomePathV4{
		Name:    name,
		Side:    asyncScalarPlanSideProducerV4,
		Carrier: pathCarrier,
		Outcome: outcome,
		Steps:   steps,
	}
}

func asyncScalarCancelAfterCommitPathV4(
	name string,
	carrier string,
	layout runtimeabi.AsyncScalarCarrierLayoutV4,
	outcome runtimeabi.AsyncScalarOutcomeV4,
) AsyncScalarOutcomePathV4 {
	path := asyncScalarProducerPathV4(name, carrier, &layout, outcome, false)
	tail := path.Steps[len(path.Steps)-2:]
	ignored := asyncScalarStepV4(AsyncScalarStepCancelIgnoredV4)
	ignored.Outcome = outcome
	steps := append([]AsyncScalarOutcomeStepV4{}, path.Steps[:len(path.Steps)-2]...)
	path.Steps = append(append(steps, ignored), tail...)
	return path
}

func asyncScalarConsumerPathV4(
	name string,
	carrier string,
	layout *runtimeabi.AsyncScalarCarrierLayoutV4,
	outcome runtimeabi.AsyncScalarOutcomeV4,
) AsyncScalarOutcomePathV4 {
	claim := asyncScalarStepV4(AsyncScalarStepClaimWinnerV4)
	claim.Outcome = outcome
	steps := []AsyncScalarOutcomeStepV4{claim, asyncScalarStepV4(AsyncScalarStepExcludeReadersV4)}
	if layout != nil {
		steps = append(steps, asyncScalarFieldStepsV4(AsyncScalarStepReadFieldV4, carrier,
			*layout, false)...)
		move := asyncScalarStepV4(AsyncScalarStepCommitMoveV4)
		move.Carrier = carrier
		move.Outcome = outcome
		steps = append(steps, move)
	}
	steps = append(steps, asyncScalarStepV4(AsyncScalarStepReleaseRetainedV4),
		asyncScalarStepV4(AsyncScalarStepReleaseEnvelopeV4))
	return AsyncScalarOutcomePathV4{
		Name:    name,
		Side:    asyncScalarPlanSideConsumerV4,
		Carrier: carrier,
		Outcome: outcome,
		Steps:   steps,
	}
}

// ValidateAsyncScalarOutcomePlanV4 checks every terminal invariant first and
// then requires the exact rebuild from the certificate.
func ValidateAsyncScalarOutcomePlanV4(
	certificate semantics.AsyncScalarOutcomeCertificateV4,
	plan AsyncScalarOutcomePlanV4,
) error {
	if plan.Schema != AsyncScalarOutcomePlanSchemaV4 ||
		plan.Status != runtimeabi.AsyncScalarOutcomeStatusV4 ||
		plan.Selection != runtimeabi.AsyncScalarOutcomeSelectionV4 {
		return fmt.Errorf("async scalar plan v4: schema, status, or selection mismatch")
	}
	digest, err := asyncScalarOutcomePlanDigestV4(plan)
	if err != nil {
		return err
	}
	if plan.Digest != digest {
		return fmt.Errorf("async scalar plan v4: plan digest mismatch")
	}
	if plan.FunctionID != certificate.FunctionID ||
		plan.CertificateDigest != certificate.Digest {
		return fmt.Errorf("async scalar plan v4: plan is not bound to the certificate")
	}
	layouts := map[string]*runtimeabi.AsyncScalarCarrierLayoutV4{
		asyncScalarPlanCarrierResultV4: &certificate.Result,
		asyncScalarPlanCarrierErrorV4:  certificate.Error,
	}
	seen := map[string]bool{}
	for _, path := range plan.Paths {
		if seen[path.Name] {
			return fmt.Errorf("async scalar plan v4: duplicate path %q", path.Name)
		}
		seen[path.Name] = true
		if err := asyncScalarValidatePathV4(path, layouts); err != nil {
			return fmt.Errorf("async scalar plan v4: path %q: %w", path.Name, err)
		}
	}
	if seen["source_failed"] != certificate.Throwing() ||
		seen["join_failed"] != certificate.Throwing() ||
		seen["cancel_after_failure_commit"] != certificate.Throwing() {
		return fmt.Errorf("async scalar plan v4: failure paths do not match throws")
	}
	rebuilt, err := PlanAsyncScalarOutcomeV4(certificate)
	if err != nil {
		return err
	}
	if !reflect.DeepEqual(plan, rebuilt) {
		return fmt.Errorf("async scalar plan v4: plan does not match the certificate")
	}
	return nil
}

func asyncScalarValidatePathV4(
	path AsyncScalarOutcomePathV4,
	layouts map[string]*runtimeabi.AsyncScalarCarrierLayoutV4,
) error {
	steps := path.Steps
	if len(steps) < 4 || steps[0].Kind != AsyncScalarStepClaimWinnerV4 ||
		steps[1].Kind != AsyncScalarStepExcludeReadersV4 {
		return fmt.Errorf("one claim winner must exclude readers first")
	}
	finalRelease := AsyncScalarStepReleaseFrameV4
	if path.Side == asyncScalarPlanSideConsumerV4 {
		finalRelease = AsyncScalarStepReleaseEnvelopeV4
	} else if path.Side != asyncScalarPlanSideProducerV4 {
		return fmt.Errorf("unknown side %q", path.Side)
	}
	if steps[len(steps)-1].Kind != finalRelease {
		return fmt.Errorf("%s must be the last step", finalRelease)
	}
	var writes, unwinds, reads []AsyncScalarOutcomeStepV4
	commits, claims, headers := 0, 0, 0
	committed, released := false, false
	for index, step := range steps {
		if step.Births != 0 || step.Release != asyncScalarPlanReleaseNoneV4 {
			return fmt.Errorf("step %d births or releases a scalar resource", index)
		}
		switch step.Kind {
		case AsyncScalarStepReleaseRetainedV4, AsyncScalarStepReleaseEnvelopeV4,
			AsyncScalarStepReleaseFrameV4:
			last := index == len(steps)-1
			if step.Kind == AsyncScalarStepReleaseRetainedV4 && last ||
				step.Kind != AsyncScalarStepReleaseRetainedV4 &&
					(step.Kind != finalRelease || !last) {
				return fmt.Errorf("release order is wrong at step %d", index)
			}
			released = true
			continue
		}
		if released {
			return fmt.Errorf("step %d runs after a release", index)
		}
		if step.Carrier != "" && step.Carrier != path.Carrier &&
			!(path.Carrier == "" && step.Kind == AsyncScalarStepUnwindFieldV4) &&
			!(path.Carrier == "" && step.Kind == AsyncScalarStepWriteFieldV4) {
			return fmt.Errorf("step %d touches the %s carrier", index, step.Carrier)
		}
		switch step.Kind {
		case AsyncScalarStepClaimWinnerV4:
			claims++
		case AsyncScalarStepExcludeReadersV4:
		case AsyncScalarStepWriteFieldV4:
			if headers != 0 || len(unwinds) != 0 {
				return fmt.Errorf("carrier write after header or unwind")
			}
			writes = append(writes, step)
		case AsyncScalarStepUnwindFieldV4:
			unwinds = append(unwinds, step)
		case AsyncScalarStepReadFieldV4:
			reads = append(reads, step)
		case AsyncScalarStepWriteHeaderV4:
			headers++
			if step.Outcome != path.Outcome {
				return fmt.Errorf("header outcome %d, want %d", step.Outcome, path.Outcome)
			}
		case AsyncScalarStepCommitOutcomeV4:
			commits++
			if committed || headers != 1 || step.Outcome != path.Outcome {
				return fmt.Errorf("outcome commit is relabelled or precedes the header")
			}
			committed = true
		case AsyncScalarStepCancelIgnoredV4:
			if !committed || step.Outcome != path.Outcome {
				return fmt.Errorf("cancel after publication must keep the outcome")
			}
		case AsyncScalarStepCommitMoveV4:
			if step.Carrier == "" || step.Outcome != path.Outcome {
				return fmt.Errorf("carrier move without its carrier")
			}
		default:
			return fmt.Errorf("unknown step %q", step.Kind)
		}
	}
	if claims != 1 {
		return fmt.Errorf("%d claim winners, want 1", claims)
	}
	if path.Side == asyncScalarPlanSideProducerV4 && commits != 1 {
		return fmt.Errorf("%d outcome commits, want 1", commits)
	}
	if path.Side == asyncScalarPlanSideConsumerV4 &&
		(commits != 0 || headers != 0 || len(writes) != 0 || len(unwinds) != 0) {
		return fmt.Errorf("a consumer path writes the candidate")
	}
	present, _, err := asyncScalarPresenceV4(path)
	if err != nil {
		return err
	}
	switch {
	case path.Side == asyncScalarPlanSideConsumerV4:
		return asyncScalarFieldsMatchV4(reads, path.Carrier, layouts, present)
	case path.Outcome == runtimeabi.AsyncScalarOutcomeConstructionFailedV4:
		if path.Carrier != "" || len(writes) != len(unwinds) {
			return fmt.Errorf("construction failure does not unwind every write")
		}
		for index := range writes {
			mirror := unwinds[len(unwinds)-1-index]
			if mirror.Path != writes[index].Path || mirror.Offset != writes[index].Offset ||
				mirror.Carrier != writes[index].Carrier {
				return fmt.Errorf("unwind is not the reverse of construction")
			}
		}
		if len(writes) == 0 {
			return nil
		}
		return asyncScalarFieldsMatchV4(writes, writes[0].Carrier, layouts, true)
	default:
		if len(unwinds) != 0 || len(reads) != 0 {
			return fmt.Errorf("a committed producer path unwinds or reads")
		}
		return asyncScalarFieldsMatchV4(writes, path.Carrier, layouts, present)
	}
}

func asyncScalarPresenceV4(path AsyncScalarOutcomePathV4) (bool, bool, error) {
	if path.Outcome == 0 {
		return false, false, nil
	}
	result, failure, err := runtimeabi.AsyncScalarOutcomeCarrierPresenceV4(path.Outcome)
	if err != nil {
		return false, false, err
	}
	return result || failure, failure, nil
}

func asyncScalarFieldsMatchV4(
	steps []AsyncScalarOutcomeStepV4,
	carrier string,
	layouts map[string]*runtimeabi.AsyncScalarCarrierLayoutV4,
	present bool,
) error {
	if !present {
		if len(steps) != 0 || carrier != "" {
			return fmt.Errorf("an outcome without a carrier touches carrier fields")
		}
		return nil
	}
	layout := layouts[carrier]
	if layout == nil {
		return fmt.Errorf("carrier %q is absent", carrier)
	}
	if len(steps) != len(layout.Fields) {
		return fmt.Errorf("carrier %q has %d field steps, want %d", carrier, len(steps),
			len(layout.Fields))
	}
	for index, field := range layout.Fields {
		step := steps[index]
		if step.Carrier != carrier || step.Path != field.Path || step.Offset != field.Offset ||
			step.Role != field.Role {
			return fmt.Errorf("carrier %q field %d does not match the layout", carrier, index)
		}
	}
	return nil
}

func asyncScalarOutcomePlanDigestV4(plan AsyncScalarOutcomePlanV4) (string, error) {
	plan.Digest = ""
	raw, err := json.Marshal(plan)
	if err != nil {
		return "", fmt.Errorf("async scalar plan v4: encode plan: %w", err)
	}
	sum := sha256.Sum256(raw)
	return "async-scalar-plan:sha256:" + hex.EncodeToString(sum[:]), nil
}
