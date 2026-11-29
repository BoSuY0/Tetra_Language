package proof

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"

	"tetra_language/internal/strictjson"
	"tetra_language/tools/internal/verify"
	"tetra_language/tools/internal/verify/maps"
)

type Rule string

const (
	ExactRepeat Rule = "N1 exact repeat"
	Unreached   Rule = "N2 changed code not reached"
	EqualOutput Rule = "N3 equal output"
)

var rules = []Rule{ExactRepeat, Unreached, EqualOutput}

// RuleSettings is read from the sealed image, never from the live checkout.
type RuleSettings struct {
	Run  map[Rule]bool
	Full map[Rule]bool
}

// ActiveRuleNames gives receipts a deterministic list of enabled, non-disabled rules.
func ActiveRuleNames(enforce, disabled map[Rule]bool) []string {
	var result []string
	for _, rule := range rules {
		if enforce[rule] && !disabled[rule] {
			result = append(result, string(rule))
		}
	}
	return result
}

// ReadRuleSettings fails closed: an absent or invalid file enables no rules.
func ReadRuleSettings(image string) (RuleSettings, string) {
	settings := RuleSettings{Run: map[Rule]bool{}, Full: map[Rule]bool{}}
	path := filepath.Join(image, "scripts/ci/verify-rules.json")
	info, statErr := os.Lstat(path)
	if errors.Is(statErr, os.ErrNotExist) {
		return settings, ""
	}
	if statErr != nil || !info.Mode().IsRegular() || info.Size() > 64*1024 {
		return settings, "invalid verify rules; all rules remain in shadow: " +
			"file is not regular or is oversized"
	}
	resolved, err := filepath.EvalSymlinks(path)
	if err != nil || resolved != path {
		return settings, "invalid verify rules; all rules remain in shadow: symbolic path"
	}
	file, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		return settings, ""
	}
	if err != nil {
		return settings, "verify rules unavailable: " + err.Error()
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, 64*1024+1))
	if err == nil && len(data) > 64*1024 {
		err = errors.New("oversized content")
	}
	if err == nil {
		err = uniqueRuleFields(data)
	}
	var raw struct {
		Schema string   `json:"schema"`
		Run    []string `json:"run"`
		Full   []string `json:"full"`
	}
	if err == nil {
		err = strictjson.Decode(data, &raw, strictjson.UnlimitedLimits())
	}
	if err == nil && raw.Schema != "tetra.verify.rules.v1" {
		err = errors.New("unknown schema")
	}
	names := map[string]Rule{"N1": ExactRepeat, "N2": Unreached, "N3": EqualOutput}
	if err == nil {
		for _, name := range raw.Run {
			rule, known := names[name]
			if !known || settings.Run[rule] {
				err = fmt.Errorf("unknown or duplicate run rule %q", name)
				break
			}
			settings.Run[rule] = true
		}
	}
	if err == nil {
		for _, name := range raw.Full {
			if name != "N3" || settings.Full[EqualOutput] {
				err = fmt.Errorf("unknown or duplicate full rule %q", name)
				break
			}
			settings.Full[EqualOutput] = true
		}
	}
	if err != nil {
		return RuleSettings{Run: map[Rule]bool{}, Full: map[Rule]bool{}},
			"invalid verify rules; all rules remain in shadow: " + err.Error()
	}
	return settings, ""
}

func uniqueRuleFields(data []byte) error {
	var fields map[string]json.RawMessage
	if err := strictjson.DecodeExtensible(data, &fields, strictjson.UnlimitedLimits()); err != nil {
		return err
	}
	if fields == nil {
		return errors.New("rules must be an object")
	}
	for _, key := range []string{"run", "full"} {
		if bytes.Equal(bytes.TrimSpace(fields[key]), []byte("null")) {
			return fmt.Errorf("%s rules must be a list", key)
		}
	}
	return nil
}

type ImageEvidence struct {
	Image              string
	Sealed             bool
	BoundToImage       bool
	Binary             string
	Environment        string
	BuildConfiguration string
	NonCompiler        string
	CompilerNonGo      string
	Inputs             maps.InputSet
	Sources            maps.Sources
}

type PreviousPass struct {
	TestID       string
	RunID        string
	Fresh        bool
	Passed       bool
	OutputDigest string
	ImageEvidence
}

type TestEvidence struct {
	Previous                    PreviousPass
	Current                     ImageEvidence
	Reachability                maps.Reachability
	Replay                      ReplayReport
	Kind                        string // "go" or "non-go"
	Class                       string // "ordinary", "rss", "soak", or "always"
	ClassificationKnown         bool
	Deterministic               bool
	Native                      bool
	NativeKnown                 bool
	RecorderEnvironmentObserved bool
	ProcessBehavior             bool
	ProcessClassKnown           bool
	ProcessScan                 ProcessScan
	ProcessScanImage            string
}

type AnchorTest struct {
	Status string
	Proof  string
}

type Anchor struct {
	ID       string
	Image    string
	Finished bool
	Cold     bool
	Tests    map[string]AnchorTest
}

type Config struct {
	Named           []string
	Evidence        map[string]TestEvidence
	Mode            string // "run", "full", "cold", or "release"
	LastCold        Anchor
	ChangedPaths    []string
	ChangesComplete bool
	AlwaysRun       []string
	Disabled        map[Rule]bool
	Enforce         map[Rule]bool // Omitted rules remain in shadow mode.
}

type Decision struct {
	Test       string `json:"test"`
	Rule       Rule   `json:"rule"`
	WouldSkip  bool   `json:"would_skip"`
	Enforced   bool   `json:"enforced"`
	Observed   bool   `json:"observed"`
	Difference bool   `json:"difference"`
	Detail     string `json:"detail,omitempty"`
}

type Engine struct {
	config    Config
	named     map[string]bool
	mu        sync.Mutex
	decisions map[string]map[Rule]Decision
}

var _ verify.Narrower = (*Engine)(nil)

// New constructs a shadow-by-default Narrower. The caller must bind every
// attestation to its sealed image and enumerate only the user's named tests.
func New(config Config) (*Engine, error) {
	if config.Mode != "run" && config.Mode != "full" && config.Mode != "cold" &&
		config.Mode != "release" {
		return nil, fmt.Errorf("unknown verification mode")
	}
	if config.Mode == "full" && (config.LastCold.ID == "" || config.LastCold.Image == "" ||
		!config.LastCold.Cold || !config.LastCold.Finished || config.LastCold.Tests == nil) {
		return nil, fmt.Errorf("no usable cold anchor; request verify full --cold")
	}
	named := make(map[string]bool, len(config.Named))
	for _, test := range config.Named {
		if !maps.CanonicalTestID(test) || named[test] {
			return nil, fmt.Errorf("invalid or duplicate named test: %s", test)
		}
		named[test] = true
	}
	return &Engine{config: config, named: named, decisions: make(map[string]map[Rule]Decision)}, nil
}

// Skip implements verify.Narrower. Shadow candidates always return an empty proof.
func (e *Engine) Skip(ctx context.Context, testID string) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if !e.named[testID] {
		return "", fmt.Errorf("test was not named: %s", testID)
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if _, exists := e.decisions[testID]; !exists {
		e.decisions[testID] = make(map[Rule]Decision)
		for _, rule := range rules {
			if e.config.Disabled[rule] {
				continue
			}
			ok, detail := e.candidate(testID, rule)
			e.decisions[testID][rule] = Decision{Test: testID, Rule: rule,
				WouldSkip: ok, Enforced: ok && e.config.Enforce[rule], Detail: detail}
		}
	}
	for _, rule := range rules {
		decision := e.decisions[testID][rule]
		if decision.Enforced {
			if e.config.Mode == "full" {
				return string(rule) + " since cold run " + e.config.LastCold.ID, nil
			}
			return string(rule), nil
		}
	}
	return "", nil
}

// ProvenWithoutReplay reports whether an enforced rule other than equal output would skip the
// test. A caller uses it to avoid paying for a replay that no decision needs.
func (e *Engine) ProvenWithoutReplay(testID string) bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	for _, rule := range rules {
		if rule == EqualOutput || e.config.Disabled[rule] || !e.config.Enforce[rule] {
			continue
		}
		if ok, _ := e.candidate(testID, rule); ok {
			return true
		}
	}
	return false
}

func (e *Engine) candidate(id string, rule Rule) (bool, string) {
	if e.config.Mode == "cold" || e.config.Mode == "release" {
		return false, "cold and release runs are fresh"
	}
	x, ok := e.config.Evidence[id]
	if !ok || !x.ClassificationKnown || (x.Kind != "go" && x.Kind != "non-go") ||
		(x.Class != "ordinary" && x.Class != "rss" && x.Class != "soak" && x.Class != "always") {
		return false, "test classification is unknown"
	}
	if !x.NativeKnown {
		return false, "native execution classification is unknown"
	}
	if x.Class == "always" || alwaysRun(id, e.config.AlwaysRun) {
		return false, "always-run test"
	}
	if (x.Class == "rss" || x.Class == "soak" || isRSSOrSoak(id)) && rule != EqualOutput {
		return false, "RSS and soak tests require equal output"
	}
	if rule != EqualOutput && !x.Deterministic {
		return false, "test determinism is unknown"
	}
	old, now := x.Previous, x.Current
	if !old.Fresh || !old.Passed || old.TestID != id || old.RunID == "" ||
		old.Image == "" || now.Image == "" || !old.Sealed || !now.Sealed ||
		!old.BoundToImage || !now.BoundToImage {
		return false, "no fresh passing baseline"
	}
	if e.config.Mode == "full" {
		if rule != EqualOutput {
			return false, "whole-list proofs require compiler replay"
		}
		if x.Kind != "go" {
			return false, "non-Go legs run fresh"
		}
		anchor, present := e.config.LastCold.Tests[id]
		if !present || anchor.Status != "passed" || anchor.Proof != "" ||
			old.RunID != e.config.LastCold.ID || old.Image != e.config.LastCold.Image {
			return false, "test has no fresh pass in the last cold anchor"
		}
		if x.Native && (!e.config.ChangesComplete || sensitiveChange(e.config.ChangedPaths)) {
			return false, "native test must run after a runtime, linker, or testkit edit"
		}
	}
	if !InputsEligible(old.Inputs, rule) {
		return false, "baseline input map is incomplete"
	}
	if !InputsEligible(now.Inputs, rule) {
		return false, "current input recheck is incomplete"
	}
	if old.Inputs.Digest != now.Inputs.Digest {
		return false, "recorded inputs changed"
	}
	switch rule {
	case ExactRepeat:
		if old.NonCompiler == "" || old.NonCompiler != now.NonCompiler {
			return false, "test or verifier source context changed or is unknown"
		}
		if strings.HasPrefix(id, "./compiler/internal/entryledger/") {
			return false, "entry ledger tests manipulate recorder-only environment variables"
		}
		if x.RecorderEnvironmentObserved {
			return false, "test observes recorder-only environment variables"
		}
		if old.Binary == "" || now.Binary == "" {
			return false, "test binary is unknown"
		}
		if old.Binary != now.Binary {
			return false, "test binary changed"
		}
		if old.Environment == "" || now.Environment == "" {
			return false, "test environment is unknown"
		}
		if old.Environment != now.Environment {
			return false, "test environment changed"
		}
		if old.BuildConfiguration == "" || now.BuildConfiguration == "" {
			return false, "test build configuration is unknown"
		}
		if old.BuildConfiguration != now.BuildConfiguration {
			return false, "test build configuration changed"
		}
	case Unreached:
		if !sameBuildContext(old.ImageEvidence, now) || old.CompilerNonGo == "" ||
			old.CompilerNonGo != now.CompilerNonGo {
			return false, "build context or non-compiler packages changed"
		}
		if x.Reachability.TestID != id || x.Reachability.Image != old.Image {
			return false, "coverage is not bound to this test and baseline image"
		}
		changed, err := maps.ChangedFunctions(old.Sources, now.Sources)
		if err != nil || !maps.Unreached(old.Sources, x.Reachability, changed) {
			return false, "source change or reachability is unknown or reached"
		}
	case EqualOutput:
		if !sameBuildContext(old.ImageEvidence, now) || !x.ProcessClassKnown || x.ProcessBehavior ||
			x.ProcessScanImage != now.Image || !strings.HasPrefix(id, "./") || !x.Replay.equal(id) {
			return false, "replay, environment, package, or process evidence is incomplete"
		}
	default:
		return false, "unknown proof rule"
	}
	return true, ""
}

// InputsEligible permits detached observations only for the replay-based rule.
func InputsEligible(inputs maps.InputSet, rule Rule) bool {
	if inputs.Digest == "" || (inputs.Complete && inputs.CompleteExceptDetached) {
		return false
	}
	return inputs.Complete || (rule == EqualOutput && inputs.CompleteExceptDetached)
}

func sameBuildContext(old, now ImageEvidence) bool {
	return old.Environment != "" && old.Environment == now.Environment &&
		old.BuildConfiguration != "" && old.BuildConfiguration == now.BuildConfiguration &&
		old.NonCompiler != "" && old.NonCompiler == now.NonCompiler
}

var fixedAlwaysRun = []string{
	"./compiler/tests/memory/TestSoakSlotCPUOrderV15",
}

// Name matches add conservative refusals; they do not replace classification.
var alwaysNameParts = []string{
	"time", "clock", "order", "deadline", "race", "parallel", "random", "noise", "flaky",
}

func alwaysRun(id string, extra []string) bool {
	for _, list := range [][]string{fixedAlwaysRun, extra} {
		for _, name := range list {
			if name != "" && (id == name || strings.HasPrefix(id, name+"/")) {
				return true
			}
		}
	}
	if start := strings.Index(id, "/Test"); start >= 0 {
		name := strings.ToLower(id[start:])
		for _, part := range alwaysNameParts {
			if strings.Contains(name, part) {
				return true
			}
		}
	}
	return false
}

func isRSSOrSoak(id string) bool {
	name := strings.ToLower(id)
	return strings.Contains(name, "rss") || strings.Contains(name, "soak")
}

func sensitiveChange(paths []string) bool {
	for _, path := range paths {
		p := strings.ToLower(strings.ReplaceAll(path, "\\", "/"))
		if strings.Contains(p, "memrt") || strings.Contains(p, "memory_runtime") ||
			strings.Contains(p, "runtime") || strings.Contains(p, "link") ||
			strings.Contains(p, "testkit") {
			return true
		}
	}
	return false
}

// Observe compares a shadow candidate with its fresh test result. Output digests
// are diagnostic only because test output can contain timings.
func (e *Engine) Observe(testID string, passed bool, outputDigest string) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	decisions, ok := e.decisions[testID]
	if !ok {
		return fmt.Errorf("test was not evaluated: %s", testID)
	}
	for rule, decision := range decisions {
		if !decision.WouldSkip || decision.Enforced {
			continue
		}
		decision.Observed = true
		decision.Difference = decision.Difference || !passed
		decisions[rule] = decision
	}
	return nil
}

func (e *Engine) Decisions() []Decision {
	e.mu.Lock()
	defer e.mu.Unlock()
	var out []Decision
	for _, decisions := range e.decisions {
		for _, decision := range decisions {
			out = append(out, decision)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Test == out[j].Test {
			return out[i].Rule < out[j].Rule
		}
		return out[i].Test < out[j].Test
	})
	return out
}
