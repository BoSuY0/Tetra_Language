//go:build linux

package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"

	"tetra_language/tools/internal/verify/admission"
	"tetra_language/tools/internal/verify/evidence"
	verifyexec "tetra_language/tools/internal/verify/exec"
	verifyfull "tetra_language/tools/internal/verify/full"
	"tetra_language/tools/internal/verify/ledger"
	"tetra_language/tools/internal/verify/maps"
	"tetra_language/tools/internal/verify/proof"
)

// fullProofBinder binds configured rules to the leased image and cold anchor.
type fullProofBinder struct {
	root     string
	executor verifyexec.Executor
}

type fullReplayResult struct {
	outcome *proof.VerdictOutcome
	detail  string
}

type fullReplayCall struct {
	done   chan struct{}
	result fullReplayResult
}

type fullBoundProofs struct {
	image, anchorID, anchorImage string
	anchor                       proof.Anchor
	paths                        []string
	changesComplete              bool
	named                        []string
	mu                           sync.Mutex
	evidence                     map[string]proof.TestEvidence
	passes                       map[string]evidence.Pass
	reasons                      map[string]string
	store                        *evidence.Store
	run                          string
	seen                         map[string]map[string]bool
	replay                       *shadowReplay
	replayed                     map[string]*fullReplayCall
	consult                      func(context.Context, string, evidence.Pass,
		proof.TestEvidence) (*proof.VerdictOutcome, string)
	enforce, disabled map[proof.Rule]bool
}

func (b fullProofBinder) Bind(ctx context.Context, lease verifyfull.SlotLease,
	anchor verifyfull.Anchor, tests []string, environment string) (verifyfull.BoundProofs, error) {
	if lease == nil || lease.Image().RequireFull() != nil || environment == "" ||
		anchor.Receipt.EnvironmentDigest != environment || anchor.Proof.Image != anchor.Receipt.Image {
		return nil, errors.New("full proof environment or image is not bound")
	}
	for _, id := range tests {
		if anchor.Proof.Tests[id].Status != "passed" {
			return nil, errors.New("full proof test is absent from the cold anchor")
		}
	}
	var store *evidence.Store
	passes := map[string]evidence.Pass{}
	if b.root != "" {
		var err error
		store, err = evidence.NewStore(b.root)
		if err != nil {
			return nil, err
		}
		requested := make(map[string]bool, len(tests))
		for _, id := range tests {
			requested[id] = true
		}
		if anchor.Receipt.Run != "" {
			passes, err = loadRecordedPasses(b.root, store, requested, anchor.Receipt.Run, "")
			if err != nil {
				return nil, err
			}
		}
	}
	boundEvidence, reasons := shadowEvidence(tests, passes, lease.Image(), anchor.Proof.ID)
	settings, _ := proof.ReadRuleSettings(lease.Path())
	var disabled map[proof.Rule]bool
	if b.root != "" {
		var err error
		disabled, err = (verifyfull.AuditStore{
			Dir: filepath.Join(b.root, ".cache/verify/full-audit"),
		}).Disabled()
		if err != nil {
			return nil, err
		}
	}
	_, err := proof.New(proof.Config{Named: tests, Mode: "full", LastCold: anchor.Proof,
		Evidence: boundEvidence})
	if err != nil {
		return nil, err
	}
	var paths []string
	changesComplete := false
	if b.root != "" && anchor.Receipt.Run != "" {
		oldDir, dirErr := runDir(b.root, anchor.Receipt.Run)
		if dirErr == nil {
			old, oldErr := verifyfull.ReadTreeManifest(oldDir, anchor.GitTree)
			current, currentErr := verifyfull.CaptureTreeManifest(ctx, lease.Path(), lease.Image().GitTree)
			if oldErr == nil && currentErr == nil && old.Format == current.Format {
				paths, changesComplete = changedManifestPaths(old, current), true
			}
		}
	}
	bound := &fullBoundProofs{image: lease.Image().Digest, anchorID: anchor.Proof.ID,
		anchorImage: anchor.Proof.Image, anchor: anchor.Proof, named: append([]string(nil), tests...),
		paths: paths, changesComplete: changesComplete, evidence: boundEvidence, passes: passes,
		reasons: reasons, store: store, seen: map[string]map[string]bool{},
		replayed: map[string]*fullReplayCall{}, enforce: settings.Full, disabled: disabled}
	if b.root != "" && b.executor != nil {
		bound.replay = &shadowReplay{root: b.root, imagePath: lease.Path(), class: "cold",
			image: lease.Image(), executor: b.executor, strictCost: true, useLeasedModules: true}
	}
	return bound, nil
}

func (b *fullBoundProofs) Image() string       { return b.image }
func (b *fullBoundProofs) AnchorID() string    { return b.anchorID }
func (b *fullBoundProofs) AnchorImage() string { return b.anchorImage }
func (b *fullBoundProofs) Changes() ([]string, bool) {
	return append([]string(nil), b.paths...), b.changesComplete
}
func (b *fullBoundProofs) Native(id string) (bool, bool) {
	pass, ok := b.passes[id]
	if !ok {
		return false, false
	}
	return nativeFromObservation(pass)
}

func changedManifestPaths(old, current verifyfull.TreeManifest) []string {
	before := make(map[string]verifyfull.TreeEntry, len(old.Entries))
	for _, entry := range old.Entries {
		before[string(entry.Path)] = entry
	}
	var changed []string
	for _, entry := range current.Entries {
		path := string(entry.Path)
		previous, found := before[path]
		if !found || previous.Mode != entry.Mode || previous.OID != entry.OID {
			changed = append(changed, path)
		}
		delete(before, path)
	}
	for path := range before {
		changed = append(changed, path)
	}
	sort.Strings(changed)
	return changed
}

func (b *fullBoundProofs) BeginShadow(run string) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	if run == "" || b.run != "" || b.store == nil {
		return errors.New("full shadow run or evidence store is unavailable")
	}
	b.run = run
	if b.replay != nil {
		dir, err := runDir(b.replay.root, run)
		if err != nil {
			return err
		}
		log, err := ledger.Open(filepath.Join(dir, "ledger.jsonl"))
		if err != nil {
			return err
		}
		b.replay.run, b.replay.log = run, log
	}
	return nil
}

// PrepareShadow rechecks the recorded observations on the leased image. It
// does not run a test and never promotes unknown evidence to a proof.
func (b *fullBoundProofs) PrepareShadow(ctx context.Context, env []string) error {
	if b.replay == nil || b.replay.log == nil {
		return nil
	}
	r := b.replay
	r.env = append([]string(nil), env...)
	tmp, hasTmp := recordingEnvironmentValue(env, "TMPDIR")
	goTmp, hasGoTmp := recordingEnvironmentValue(env, "GOTMPDIR")
	r.executor = coldMapExecutor{inner: r.executor, tmp: tmp, hasTmp: hasTmp,
		goTmp: goTmp, hasGoTmp: hasGoTmp}
	file, err := os.Open(filepath.Join(r.imagePath, "scripts/ci/test-exec-inputs.json"))
	if err != nil {
		return nil
	}
	manifest, err := maps.ReadScriptManifest(file)
	_ = file.Close()
	if err != nil {
		return nil
	}
	classifiers := map[string]*proof.TypedProcessClassifier{}
	classErrors := map[string]error{}
	closures := map[string]closureRecord{}
	var workerListing []byte
	var workerErr error
	workerListed := false
	for _, id := range b.named {
		if err := ctx.Err(); err != nil {
			return err
		}
		pass, ok := b.passes[id]
		if !ok || !proof.InputsEligible(pass.Inputs, proof.EqualOutput) {
			continue
		}
		if !compatibleInputFingerprint(pass) {
			b.reasons[id] = "directory-lookup fingerprint predates version 2; record again"
			continue
		}
		x := b.evidence[id]
		x.Native, x.NativeKnown = nativeFromObservation(pass)
		test := pass.Binding.Test
		classifier := classifiers[test.Package]
		if classifier == nil && classErrors[test.Package] == nil {
			listing, listErr := listClosure(ctx, r.executor, r.run, r.imagePath, "cold", env,
				"-export", "-test", test.Package)
			if errors.Is(listErr, admission.ErrScopeUncertain) {
				return listErr
			}
			if listErr == nil {
				classifier, listErr = proof.NewTypedProcessClassifier(r.imagePath, listing)
			}
			if listErr == nil {
				if !workerListed {
					workerListing, workerErr = listClosure(ctx, r.executor, r.run, r.imagePath,
						"cold", env, "./compiler/cmd/test-build-replay")
					workerListed = true
				}
				if errors.Is(workerErr, admission.ErrScopeUncertain) {
					return workerErr
				}
				if workerErr == nil {
					closure, closureErr := closureDigest(r.imagePath, test.Package, listing, workerListing)
					if closureErr == nil {
						closures[test.Package] = closure
					}
				}
				classifiers[test.Package] = classifier
			} else {
				classErrors[test.Package] = listErr
			}
		}
		if classifier == nil {
			b.evidence[id] = x
			b.reasons[id] = fmt.Sprintf("classification unavailable: %v", classErrors[test.Package])
			continue
		}
		classification := classifier.Classify(id)
		if !classification.Complete {
			b.evidence[id] = x
			b.reasons[id] = "classification: " + classification.Reason
			continue
		}
		x.Class, x.ClassificationKnown = classification.Class, true
		x.Deterministic = classification.Class != "always"
		x.ProcessBehavior, x.ProcessClassKnown = classification.ProcessBehavior, true
		x.ProcessScanImage = b.image
		x.RecorderEnvironmentObserved =
			strings.Contains(string(pass.Observation.TestLog), "\ngetenv TETRA_TEST_ENTRY_LEDGER\n") ||
				strings.Contains(string(pass.Observation.TestLog), "\ngetenv TETRA_TEST_ENTRY_TEST\n")
		if previous, closureErr := loadRecordedClosure(r.root, pass); closureErr == nil {
			current := closures[test.Package]
			x.Previous.NonCompiler, x.Current.NonCompiler = previous.NonCompiler, current.NonCompiler
			x.Previous.CompilerNonGo, x.Current.CompilerNonGo = previous.CompilerNonGo, current.CompilerNonGo
		}
		values, envErr := currentRecordingEnvironmentFrom(env, r.imagePath, test)
		if envErr == nil {
			ordered := make([]string, 0, len(values))
			for name, value := range values {
				ordered = append(ordered, name+"="+value)
			}
			sort.Strings(ordered)
			encoded, _ := json.Marshal(ordered)
			x.Current.Environment = evidence.Digest(encoded)
			x.Current.BuildConfiguration = evidence.Digest(fullRecordConfiguration())
			x.Current.Inputs, envErr = maps.CaptureInputs(r.imagePath, values, manifest, pass.Observation)
		}
		if envErr != nil {
			b.reasons[id] = "current input recheck: " + envErr.Error()
		} else {
			b.reasons[id] = "baseline " + pass.RunID
		}
		if pass.Inputs.CompleteExceptDetached {
			b.reasons[id] += "; partial: free-run syscalls and CLONE_UNTRACED are unobserved"
		}
		b.evidence[id] = x
	}
	return nil
}

func (b *fullBoundProofs) Decide(ctx context.Context, leg, test string,
) (proof.Decision, string, error) {
	if leg == "" {
		return proof.Decision{}, "", errors.New("full proof leg is empty")
	}
	b.mu.Lock()
	facts := b.evidence[test]
	var call *fullReplayCall
	start := false
	if !b.disabled[proof.EqualOutput] && (b.replay != nil || b.consult != nil) && b.run != "" {
		call = b.replayed[test]
		if call == nil {
			call = &fullReplayCall{done: make(chan struct{})}
			b.replayed[test] = call
			start = true
		}
	}
	b.mu.Unlock()
	if start {
		if facts.Native && (!b.changesComplete || sensitiveFullPaths(b.paths)) {
			call.result.detail = "replay not consulted: native test after a sensitive or unknown edit"
		} else if b.consult != nil {
			call.result.outcome, call.result.detail = b.consult(ctx, test, b.passes[test], facts)
		} else {
			call.result.outcome, call.result.detail =
				b.replay.consult(ctx, test, b.passes[test], facts)
		}
		close(call.done)
	} else if call != nil {
		select {
		case <-call.done:
		case <-ctx.Done():
			return proof.Decision{}, "", ctx.Err()
		}
	}
	if call != nil && call.result.outcome != nil && call.result.outcome.Candidate {
		facts.Replay = call.result.outcome.Replay
	}
	engine, err := proof.New(proof.Config{Named: []string{test}, Mode: "full", LastCold: b.anchor,
		Evidence: map[string]proof.TestEvidence{test: facts}, ChangedPaths: b.paths,
		ChangesComplete: b.changesComplete, Enforce: b.enforce, Disabled: b.disabled})
	if err != nil {
		return proof.Decision{}, "", err
	}
	if _, err := engine.Skip(ctx, test); err != nil {
		return proof.Decision{}, "", err
	}
	var decisions []proof.Decision
	var equal proof.Decision
	for _, decision := range engine.Decisions() {
		if decision.Test != test {
			continue
		}
		if reason := b.reasons[test]; reason != "" {
			decision.Detail += "; " + reason
		}
		if decision.Rule == proof.EqualOutput {
			detail := ""
			if call != nil {
				detail = call.result.detail
			}
			if detail == "" {
				detail = "replay execution inputs are unavailable"
			}
			decision.Detail += "; " + detail
		}
		decisions = append(decisions, decision)
		if decision.Test == test && decision.Rule == proof.EqualOutput {
			equal = decision
		}
	}
	if equal.Rule == "" {
		if !b.disabled[proof.EqualOutput] {
			return proof.Decision{}, "", errors.New("full proof decision is missing")
		}
		equal = proof.Decision{Test: test, Rule: proof.EqualOutput,
			Detail: "rule disabled by audit"}
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.run != "" && !equal.Enforced && len(decisions) != 0 {
		if b.seen[leg] == nil {
			b.seen[leg] = map[string]bool{}
		}
		if !b.seen[leg][test] {
			key := b.run + "-" + shortDigest(leg)
			if err := b.store.WriteShadow(evidence.Shadow{Schema: "tetra.verify.shadow.v1",
				RunID: key, TestID: test, PreviousOutput: b.passes[test].OutputDigest,
				Decisions: decisions}); err != nil {
				return proof.Decision{}, "", err
			}
			b.seen[leg][test] = true
		}
	}
	return equal, b.anchorID, nil
}

func sensitiveFullPaths(paths []string) bool {
	for _, path := range paths {
		path = strings.ToLower(strings.ReplaceAll(path, "\\", "/"))
		if strings.Contains(path, "runtime") || strings.Contains(path, "link") ||
			strings.Contains(path, "testkit") || strings.Contains(path, "memrt") {
			return true
		}
	}
	return false
}

func (b *fullBoundProofs) FinishShadow(results map[string][]ledger.Result) (
	[]verifyfull.ShadowLegDecision, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.run == "" || b.store == nil {
		return nil, errors.New("full shadow run was not started")
	}
	if b.replay != nil && b.replay.log != nil {
		defer b.replay.log.Close()
	}
	var legs []string
	for leg := range b.seen {
		legs = append(legs, leg)
	}
	sort.Strings(legs)
	var output []verifyfull.ShadowLegDecision
	for _, leg := range legs {
		byID := map[string]ledger.Result{}
		for _, result := range results[leg] {
			byID[result.ID] = result
		}
		var ids []string
		for id := range b.seen[leg] {
			ids = append(ids, id)
		}
		sort.Strings(ids)
		for _, id := range ids {
			result := byID[id]
			if result.Status == "skipped" && result.Proof != "" {
				continue
			}
			fresh := evidence.FreshResult{Completed: result.Status == "passed" || result.Status == "failed",
				Passed: result.Status == "passed", Seconds: result.Seconds}
			key := b.run + "-" + shortDigest(leg)
			if _, err := b.store.CompareShadow(key, id, fresh); err != nil {
				return nil, err
			}
			comparison, err := b.store.ReadComparison(key, id)
			if err != nil {
				return nil, err
			}
			output = append(output, verifyfull.ShadowLegDecision{Leg: leg, Test: id,
				Decisions: comparison.Decisions})
		}
	}
	return output, nil
}
