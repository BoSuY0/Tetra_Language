package command

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io/fs"
	"slices"
	"strings"

	"tetra_language/internal/strictjson"
)

const protectedV3WireSchema = "tetra.test-all.protected-witness.v3.v1"
const protectedV3ShadowWireSchema = "tetra.test-all.protected-witness.v3.v2"
const protectedV3ShadowClockBasis = "observer-run-start-ms.v1"

type protectedV3WireIdentity struct {
	RepositoryID      uint64 `json:"repository_id"`
	RunID             uint64 `json:"run_id"`
	RunAttempt        uint64 `json:"run_attempt"`
	JobID             uint64 `json:"job_id"`
	ObserverSHA       string `json:"observer_sha"`
	CandidateSHA      string `json:"candidate_sha"`
	CandidateTree     string `json:"candidate_tree"`
	BaseSHA           string `json:"base_sha"`
	AttemptID         string `json:"attempt_id"`
	Profile           string `json:"profile"`
	Mode              string `json:"mode"`
	Target            string `json:"target"`
	PlanSHA256        string `json:"plan_sha256"`
	ContractSHA256    string `json:"contract_sha256"`
	EnvironmentSHA256 string `json:"environment_sha256"`
}

func (id protectedV3WireIdentity) protectedIdentity() protectedIdentity {
	return protectedIdentity{
		shadowIdentity: shadowIdentity{CandidateSHA: id.CandidateSHA,
			CandidateTree: id.CandidateTree, AttemptID: id.AttemptID,
			Profile: id.Profile, Mode: id.Mode},
		BaseSHA: id.BaseSHA, Target: id.Target, ObserverSHA: id.ObserverSHA,
		ContractSHA256: id.ContractSHA256, PlanSHA256: id.PlanSHA256,
		EnvironmentSHA256: id.EnvironmentSHA256, RepositoryID: id.RepositoryID,
		RunID: id.RunID, JobID: id.JobID, RunAttempt: id.RunAttempt,
	}
}

var protectedV3WireIdentityKeys = []string{
	"repository_id", "run_id", "run_attempt", "job_id", "observer_sha", "candidate_sha",
	"candidate_tree", "base_sha", "attempt_id", "profile", "mode", "target",
	"plan_sha256", "contract_sha256", "environment_sha256",
}

type protectedV3WireFact struct {
	FamilyID         string `json:"family_id"`
	ID               string `json:"id"`
	Revision         string `json:"revision_sha256"`
	InputSHA256      string `json:"input_sha256"`
	InvocationSHA256 string `json:"invocation_sha256"`
	ApplicabilitySHA string `json:"applicability_sha256"`
	Mode             string `json:"mode"`
	Target           string `json:"target"`
	Outcome          string `json:"outcome"`
	StartMS          int64  `json:"start_ms"`
	EndMS            int64  `json:"end_ms"`
	Action           string `json:"action,omitempty"`
	Exit             *int   `json:"exit_code,omitempty"`
	Artifact         string `json:"artifact,omitempty"`
	ArtifactSHA256   string `json:"artifact_sha256,omitempty"`
	ExceptionSHA256  string `json:"exception_sha256,omitempty"`
}

var protectedV3WireFactKeys = []string{
	"family_id", "id", "revision_sha256", "input_sha256", "invocation_sha256",
	"applicability_sha256", "mode", "target", "outcome", "start_ms", "end_ms",
}

type protectedV3JoinedOriginals struct {
	facts                  []bool
	retainedFailure        bool
	artifacts              map[string][]byte
	gaps                   []string
	terminalFailures       []protectedV3TerminalFailure
	standaloneNamedFailure bool
	cgoNamedObservations   *protectedCGONamedObservations
}

type protectedV3OriginalJoin func(protectedV3Expected, protectedV3Witness) (
	protectedV3JoinedOriginals, error)

func (p protectedV3Expected) reconcileVersionedGitHubV3(
	ctx context.Context, policy githubWitnessPolicy, verifier githubWitnessVerifier,
	subject, bundle []byte, artifacts map[string][]byte,
	validate func(protectedV3Key, protectedV3Fact, []byte) error,
) (protectedV3Report, error) {
	return p.reconcileVersionedGitHubV3WithOriginals(ctx, policy, verifier, subject, bundle,
		artifacts, nil, validate)
}

func (p protectedV3Expected) reconcileVersionedGitHubV3WithOriginals(
	ctx context.Context, policy githubWitnessPolicy, verifier githubWitnessVerifier,
	subject, bundle []byte, artifacts map[string][]byte, originals protectedV3OriginalJoin,
	validate func(protectedV3Key, protectedV3Fact, []byte) error,
) (protectedV3Report, error) {
	clock := &protectedV3VerifiedClock{githubWitnessVerifier: verifier}
	if verifier != nil {
		verifier = clock
	}
	var refused []string
	var originalErr error
	var terminalFailures []protectedV3TerminalFailure
	var standaloneNamedFailure *protectedV3Fact
	var cgoNamedObservations *protectedCGONamedObservations
	if originals != nil {
		artifacts = make(map[string][]byte)
	}
	report, err := p.reconcileGitHubV3(ctx, policy, verifier, subject, bundle,
		func(raw []byte) (protectedV3Witness, error) {
			var witness protectedV3Witness
			var err error
			witness, refused, err = p.decodeProtectedV3Wire(raw, clock.at)
			if err == nil && originals != nil {
				joined, joinErr := originals(p, witness)
				if joinErr != nil {
					originalErr = joinErr
					return protectedV3Witness{}, joinErr
				}
				if len(joined.facts) != len(witness.Facts) {
					return protectedV3Witness{}, fmt.Errorf(
						"original evidence does not account for every witness fact")
				}
				facts := witness.Facts[:0]
				for i, f := range witness.Facts {
					if joined.facts[i] {
						facts = append(facts, f)
					}
				}
				witness.Facts = facts
				if joined.standaloneNamedFailure {
					standaloneNamedFailure = witness.RetainedFailure
				}
				if !joined.retainedFailure {
					witness.RetainedFailure = nil
				}
				for name, original := range joined.artifacts {
					artifacts[name] = original
				}
				terminalFailures = joined.terminalFailures
				cgoNamedObservations = joined.cgoNamedObservations
				refused = append(refused, joined.gaps...)
			}
			return witness, err
		}, artifacts, validate)
	if err != nil && originalErr != nil {
		return report, originalErr
	}
	if err == nil && report.Bound {
		report.cgoNamedObservations = cgoNamedObservations
	}
	if f := standaloneNamedFailure; report.Bound && f != nil {
		if unit, ok := p.units[f.Key]; ok && p.classifyV3(unit, *f, clock.at, artifacts, validate) ==
			"failed" {
			report.StandaloneNamedFailures = []protectedV3Key{f.Key}
			report.Complete = false
			report.Status = "failed"
		} else {
			refused = append(refused, "unqualified standalone named failure")
		}
	}
	if report.Bound && len(terminalFailures) != 0 {
		report.TerminalFailures = terminalFailures
		report.Complete = false
		report.Status = "failed"
	}
	if report.Bound && len(refused) != 0 {
		report.Gaps = append(report.Gaps, refused...)
		report.Complete = false
		if report.Status != "failed" {
			report.Status = "incomplete"
		}
	}
	return report, err
}

func (p protectedV3Expected) decodeProtectedV3Wire(
	raw []byte, verifiedAtMS int64,
) (protectedV3Witness, []string, error) {
	empty := protectedV3Witness{}
	limits := strictjson.Limits{MaxInputBytes: 8 << 20, MaxDepth: 8,
		MaxArrayItems: 16_000, MaxObjectKeys: 24, MaxValues: 400_000, MaxStringBytes: 2048}
	var fields map[string]json.RawMessage
	required, schema := []string{"schema", "identity", "terminals"}, protectedV3WireSchema
	optional := []string{"run_start_ms", "retained_failure"}
	if p.projection.Kind != "" {
		required = append(required, "projection")
		optional = append(optional, "clock_basis")
		schema = protectedV3ShadowWireSchema
	}
	if strictjson.Decode(raw, &fields, limits) != nil ||
		!protectedV3WireKeys(fields, required, optional...) {
		return empty, nil, fmt.Errorf("invalid or unbounded protected v3 witness envelope")
	}
	var observedSchema string
	if strictjson.Decode(fields["schema"], &observedSchema, limits) != nil ||
		observedSchema != schema {
		return empty, nil, fmt.Errorf("unsupported protected v3 witness schema")
	}
	var observed protectedV3WireIdentity
	if !decodeProtectedV3Object(fields["identity"], &observed, protectedV3WireIdentityKeys) {
		return empty, nil, fmt.Errorf("invalid protected v3 witness identity")
	}
	actual := observed.protectedIdentity()
	if actual != p.gate.identity {
		return empty, nil, fmt.Errorf("protected v3 witness does not bind the expected run and pins")
	}
	if p.projection.Kind != "" {
		required := []string{"kind"}
		if p.projection.HeadSHA != "" {
			required = append(required, "head_sha")
		}
		if p.projection.MergeSHA != "" {
			required = append(required, "merge_sha")
		}
		var observed protectedV3Projection
		if !decodeProtectedV3Object(fields["projection"], &observed, required) ||
			observed != p.projection {
			return empty, nil, fmt.Errorf("authenticated Git projection does not match the planned run")
		}
	}
	result := protectedV3Witness{Identity: actual}
	if rawBasis, present := fields["clock_basis"]; present {
		var basis string
		if strictjson.Decode(rawBasis, &basis, limits) == nil && basis == protectedV3ShadowClockBasis {
			result.clockBasis = basis
		}
	}
	if wire, present := fields["run_start_ms"]; present {
		if strictjson.Decode(wire, &result.RunStartMS, limits) != nil ||
			result.RunStartMS < p.gate.startMS || result.RunStartMS > verifiedAtMS {
			return empty, nil, fmt.Errorf("invalid authenticated v3 run start")
		}
	}
	var rows []json.RawMessage
	if strictjson.Decode(fields["terminals"], &rows, limits) != nil || rows == nil {
		return empty, nil, fmt.Errorf("protected v3 terminal list is required")
	}
	seen := make(map[protectedV3Key]bool, len(rows))
	duplicates := make(map[protectedV3Key]bool)
	bad, duplicate := false, false
	for _, wire := range rows {
		fact, valid := p.decodeProtectedV3Fact(wire, result.RunStartMS, verifiedAtMS)
		if _, known := p.units[fact.Key]; known {
			if seen[fact.Key] {
				duplicates[fact.Key], duplicate = true, true
			}
			seen[fact.Key] = true
		}
		if !valid {
			bad = true
			continue
		}
		result.Facts = append(result.Facts, fact)
	}
	var refused []string
	if duplicate {
		result.Facts = slices.DeleteFunc(result.Facts, func(f protectedV3Fact) bool {
			return duplicates[f.Key]
		})
		refused = append(refused, "duplicate protected v3 terminal keys were refused")
	}
	if bad {
		refused = append(refused, "unknown or invalid protected v3 terminals were refused")
	}
	if wire, present := fields["retained_failure"]; present {
		fact, valid := p.decodeProtectedV3Fact(wire, result.RunStartMS, verifiedAtMS)
		if !valid || fact.Outcome != "failed" {
			refused = append(refused, "invalid protected v3 retained failure was refused")
		} else {
			result.RetainedFailure = &fact
		}
	}
	return result, refused, nil
}

func (p protectedV3Expected) decodeProtectedV3Fact(
	raw []byte, runStartMS, verifiedAtMS int64,
) (protectedV3Fact, bool) {
	var fields map[string]json.RawMessage
	limits := strictjson.DefaultLimits()
	if strictjson.Decode(raw, &fields, limits) != nil {
		return protectedV3Fact{}, false
	}
	var key protectedV3Key
	if strictjson.Decode(fields["family_id"], &key.FamilyID, limits) != nil ||
		strictjson.Decode(fields["id"], &key.ID, limits) != nil {
		return protectedV3Fact{}, false
	}
	unbound := protectedV3Fact{Key: key}
	var row protectedV3WireFact
	if !protectedV3WireKeys(fields, protectedV3WireFactKeys,
		"exit_code", "action", "artifact", "artifact_sha256", "exception_sha256") ||
		strictjson.DecodeExtensible(raw, &row, limits) != nil {
		return unbound, false
	}
	unit, known := p.units[key]
	if !known || !completeV3Unit(unit) || row.Revision != unit.Revision ||
		row.InputSHA256 != unit.InputSHA256 || row.InvocationSHA256 != unit.InvocationSHA256 ||
		row.ApplicabilitySHA != unit.ApplicabilitySHA256 || row.Mode != unit.Mode ||
		row.Target != unit.Target || row.StartMS < max(p.gate.startMS, runStartMS) ||
		row.EndMS < row.StartMS || row.EndMS > min(verifiedAtMS, p.gate.cutoffMS) {
		return unbound, false
	}
	hasArtifact := fields["artifact"] != nil
	hasDigest := fields["artifact_sha256"] != nil
	hasAction, hasExit := fields["action"] != nil, fields["exit_code"] != nil
	hasException := fields["exception_sha256"] != nil
	if hasArtifact != hasDigest || hasArtifact &&
		(!fs.ValidPath(row.Artifact) || row.Artifact == "." || strings.Contains(row.Artifact, "\\") ||
			!protectedSHA256(row.ArtifactSHA256) || (unit.Artifact != "" && row.Artifact != unit.Artifact)) {
		return unbound, false
	}
	switch row.Outcome {
	case "exception":
		if !hasException || unit.ExceptionSHA256 == "" || row.ExceptionSHA256 != unit.ExceptionSHA256 ||
			hasAction || hasExit || !hasArtifact {
			return unbound, false
		}
	case "passed", "failed":
		if hasException {
			return unbound, false
		}
		switch unit.Terminal {
		case "named":
			if hasExit || !hasAction || !hasArtifact ||
				row.Action != strings.TrimSuffix(row.Outcome, "ed") {
				return unbound, false
			}
		case "process":
			if !hasExit || hasAction || row.Exit == nil || *row.Exit < 0 || *row.Exit > 255 ||
				*row.Exit == 126 || *row.Exit == 127 || (*row.Exit == 0 && !hasArtifact) ||
				(row.Outcome == "passed" && *row.Exit != 0) {
				return unbound, false
			}
		default:
			return unbound, false
		}
	default:
		return unbound, false
	}
	return protectedV3Fact{
		Key: key, Revision: row.Revision, InputSHA256: row.InputSHA256,
		InvocationSHA256: row.InvocationSHA256, ApplicabilitySHA256: row.ApplicabilitySHA,
		Mode: row.Mode, Target: row.Target, Outcome: row.Outcome, Action: row.Action,
		Artifact: row.Artifact, ArtifactSHA256: row.ArtifactSHA256, ExceptionSHA256: row.ExceptionSHA256,
		Exit: row.Exit, StartMS: row.StartMS, EndMS: row.EndMS,
	}, true
}

func decodeProtectedV3Object(raw []byte, dst any, required []string) bool {
	var fields map[string]json.RawMessage
	limits := strictjson.DefaultLimits()
	return strictjson.Decode(raw, &fields, limits) == nil &&
		protectedV3WireKeys(fields, required) && strictjson.Decode(raw, dst, limits) == nil
}

func protectedV3WireKeys(
	fields map[string]json.RawMessage, required []string, optional ...string,
) bool {
	for _, name := range required {
		if fields[name] == nil {
			return false
		}
	}
	for name, raw := range fields {
		if bytes.Equal(bytes.TrimSpace(raw), []byte("null")) ||
			(!slices.Contains(required, name) && !slices.Contains(optional, name)) {
			return false
		}
	}
	return true
}
