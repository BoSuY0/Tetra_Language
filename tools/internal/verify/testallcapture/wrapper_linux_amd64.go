//go:build linux && amd64

package testallcapture

import (
	"errors"
	"fmt"
	"os"
	"path"
	"regexp"
	"strings"

	"tetra_language/internal/strictjson"
	"tetra_language/tools/internal/verify/answer"
	"tetra_language/tools/internal/verify/testallplan"
)

const primaryName = "shadow-capture/primary-failure.json"

var wrapperName = regexp.MustCompile(`^shadow-capture/(?:0[1-9]|[1-9][0-9])-terminal\.json$`)

type terminalIdentity struct {
	testallplan.Identity
	PlanSHA256 string `json:"plan_sha256"`
	Step       string `json:"step"`
	ExitCode   *int   `json:"exit_code"`
}

type wrapperTerminal struct {
	terminalIdentity
	Schema          string       `json:"schema"`
	Kind            string       `json:"kind"`
	ResultMode      string       `json:"result_mode"`
	Disposition     string       `json:"disposition"`
	Log             evidenceRef  `json:"log"`
	Smoke           *evidenceRef `json:"smoke,omitempty"`
	Target          string       `json:"target,omitempty"`
	ExpectedRuntime *bool        `json:"expected_runtime,omitempty"`
}

type evidenceRef struct {
	Status string `json:"status"`
	Reason string `json:"reason,omitempty"`
	Path   string `json:"path,omitempty"`
	SHA256 string `json:"sha256,omitempty"`
}

type observation struct {
	step     string
	exitCode int
	terminal original
	log      original
	smoke    original
}

func (s *Sink) RecordOriginal(report *os.Root, name string) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.directory == nil {
		return false, os.ErrClosed
	}
	primary := name == primaryName
	if report == nil || (!primary && !wrapperName.MatchString(name)) {
		return false, errors.New("not a test-all wrapper original name")
	}
	info, err := report.Lstat("shadow-capture")
	if err != nil {
		return false, err
	}
	if !info.IsDir() {
		return false, errors.New("capture report is not a directory")
	}
	raw, err := readOriginal(report, name)
	if err != nil {
		return false, err
	}
	var terminal wrapperTerminal
	if primary {
		err = strictjson.Decode(raw, &terminal.terminalIdentity, strictjson.DefaultLimits())
	} else {
		err = strictjson.Decode(raw, &terminal, strictjson.DefaultLimits())
	}
	if err != nil {
		return false, fmt.Errorf("decode wrapper original: %w", err)
	}
	obligation := s.expected[terminal.Step]
	if terminal.Identity != s.binding.Identity || terminal.PlanSHA256 != s.binding.PlanSHA256 ||
		obligation.ID == "" || terminal.ExitCode == nil || *terminal.ExitCode < 0 ||
		*terminal.ExitCode > 255 {
		return false, errors.New("terminal does not match the attempt or a planned step")
	}
	next := observation{step: terminal.Step, exitCode: *terminal.ExitCode,
		terminal: retained(name, digest(raw))}
	var logBytes, smokeBytes []byte
	if primary {
		if next.exitCode == 0 || obligation.Disposition != testallplan.Required {
			return false, errors.New("primary failure is not a required nonzero terminal")
		}
	} else {
		if !matchesWrapper(name, terminal, obligation) {
			return false, errors.New("terminal fields do not match the wrapper obligation")
		}
		next.log, logBytes = readEvidence(report, terminal.Log)
		if terminal.Smoke != nil {
			next.smoke, smokeBytes = readEvidence(report, *terminal.Smoke)
			if next.smoke.StoredAs != "" &&
				!matchesSmoke(smokeBytes, obligation.Target, *terminal.ExpectedRuntime) {
				next.smoke.StoredAs = ""
				next.smoke.Missing = "smoke-report-mismatch"
			}
		}
	}
	previous := s.wrappers[next.step]
	if primary {
		previous = s.primary
	}
	conflict := func(steps ...string) error {
		if s.final == nil {
			for _, step := range steps {
				s.conflicts[step] = true
			}
		}
		return fmt.Errorf("%w: %s", ErrConflict, name)
	}
	badEvidence := next.log.Missing == "digest-mismatch" ||
		next.smoke.Missing == "digest-mismatch" || next.smoke.Missing == "smoke-report-mismatch"
	if previous.step != "" {
		if next.terminal != previous.terminal || badEvidence {
			return false, conflict(next.step, previous.step)
		}
		err := errors.Join(
			s.restoreAvailable(&previous.terminal, next.terminal, raw),
			s.restoreAvailable(&previous.log, next.log, logBytes),
			s.restoreAvailable(&previous.smoke, next.smoke, smokeBytes),
		)
		if s.final == nil {
			if primary {
				s.primary = previous
			} else {
				s.wrappers[next.step] = previous
			}
			if errors.Is(err, ErrConflict) {
				s.conflicts[next.step] = true
			}
		}
		return false, err
	}
	if s.final != nil {
		return false, ErrSealed
	}
	if !primary {
		for _, earlier := range s.wrappers {
			if earlier.terminal.Name == name || (next.log.Name != "" && earlier.log.Name == next.log.Name) {
				return false, conflict(next.step, earlier.step)
			}
		}
	}
	if primary {
		s.primary = next
	} else {
		s.wrappers[next.step] = next
	}
	var captureErr error
	for _, item := range []struct {
		ref original
		raw []byte
	}{{next.terminal, raw}, {next.log, logBytes}, {next.smoke, smokeBytes}} {
		if item.ref.StoredAs != "" {
			if err := s.install(item.ref.StoredAs, item.raw); err != nil {
				captureErr = errors.Join(captureErr, err)
			}
		}
	}
	if wrapper, ok := s.wrappers[s.primary.step]; ok && wrapper.exitCode != s.primary.exitCode {
		captureErr = errors.Join(captureErr, conflict(wrapper.step))
	}
	if badEvidence {
		captureErr = errors.Join(captureErr, conflict(next.step))
	}
	if errors.Is(captureErr, ErrConflict) {
		s.conflicts[next.step] = true
	}
	return true, captureErr
}

func matchesWrapper(name string, terminal wrapperTerminal, want testallplan.Obligation) bool {
	if terminal.Schema != "tetra.test-all.capture-terminal.v1" ||
		terminal.Disposition != want.Disposition || terminal.ResultMode != want.ResultMode {
		return false
	}
	if !terminal.Log.valid() || (terminal.Log.Status == "bound" &&
		(path.Dir(terminal.Log.Path) != "logs" || path.Clean(terminal.Log.Path) != terminal.Log.Path ||
			!strings.HasPrefix(path.Base(terminal.Log.Path), path.Base(name)[:2]+"-") ||
			len(path.Base(terminal.Log.Path)) < 4)) {
		return false
	}
	if want.Artifact != "" {
		return terminal.Kind == "smoke-terminal" && terminal.Target == want.Target &&
			terminal.ExpectedRuntime != nil && *terminal.ExpectedRuntime == (want.ResultMode ==
			testallplan.ResultRun) &&
			terminal.Smoke != nil && terminal.Smoke.valid() &&
			(terminal.Smoke.Status != "bound" || terminal.Smoke.Path == want.Artifact)
	}
	kind := "terminal"
	switch want.ID {
	case "repo test script":
		kind = "go-suite-terminal"
	case answer.TestAllAuditStep:
		kind = "audit-terminal"
	}
	return terminal.Kind == kind && terminal.Target == "" && terminal.ExpectedRuntime == nil &&
		terminal.Smoke == nil
}

func (ref evidenceRef) valid() bool {
	switch ref.Status {
	case "bound":
		return ref.Reason == "" && ref.Path != "" && digestPattern.MatchString(ref.SHA256)
	case "unavailable":
		return ref.Reason != "" && ref.Path == "" && ref.SHA256 == ""
	}
	return false
}

func retained(name, sha string) original {
	return original{Name: name, SHA256: sha, StoredAs: "sha256-" + sha}
}

func readEvidence(report *os.Root, ref evidenceRef) (original, []byte) {
	if ref.Status == "unavailable" {
		return original{Missing: "producer-reported-unavailable"}, nil
	}
	result := original{Name: ref.Path, SHA256: ref.SHA256}
	if path.Dir(ref.Path) == "logs" {
		info, err := report.Lstat("logs")
		if err != nil || !info.IsDir() {
			result.Missing = evidenceReadReason(err)
			return result, nil
		}
	}
	raw, err := readOriginal(report, ref.Path)
	if err != nil {
		result.Missing = evidenceReadReason(err)
		return result, nil
	}
	if digest(raw) != ref.SHA256 {
		result.Missing = "digest-mismatch"
		return result, nil
	}
	return retained(ref.Path, ref.SHA256), raw
}

func evidenceReadReason(err error) string {
	if errors.Is(err, os.ErrNotExist) {
		return "original-not-delivered"
	}
	return "original-unreadable"
}

func matchesSmoke(raw []byte, target string, runtime bool) bool {
	var report struct {
		Target string `json:"target"`
		Host   string `json:"host"`
		Cases  []struct {
			Ran *bool `json:"ran"`
		} `json:"cases"`
	}
	if strictjson.DecodeExtensible(raw, &report, strictjson.DefaultLimits()) != nil ||
		report.Target != target || (runtime && report.Host != target) || len(report.Cases) == 0 {
		return false
	}
	for _, smoke := range report.Cases {
		if smoke.Ran == nil || (!runtime && *smoke.Ran) {
			return false
		}
	}
	return true
}

func (s *Sink) restoreAvailable(previous *original, incoming original, raw []byte) error {
	checked := s.checkStored(*previous)
	if checked.Missing == "stored-digest-mismatch" {
		return fmt.Errorf("%w: %s", ErrConflict, previous.Name)
	}
	if s.final != nil || incoming.StoredAs == "" || checked.StoredAs != "" ||
		checked.Missing == "stored-original-unreadable" {
		return nil
	}
	if err := s.install(incoming.StoredAs, raw); err != nil {
		return err
	}
	*previous = incoming
	return nil
}

func (s *Sink) checkStored(ref original) original {
	if ref.StoredAs == "" {
		return ref
	}
	raw, err := readOriginal(s.root, ref.StoredAs)
	switch {
	case errors.Is(err, os.ErrNotExist):
		ref.Missing = "stored-original-missing"
	case err != nil:
		ref.Missing = "stored-original-unreadable"
	case digest(raw) != ref.SHA256:
		ref.Missing = "stored-digest-mismatch"
	default:
		return ref
	}
	ref.StoredAs = ""
	return ref
}

func (s *Sink) index() finalIndex {
	index := finalIndex{Schema: "tetra.test-all.original-index.v1", Binding: s.binding,
		PlanFile:      planName,
		InventoryGaps: s.plan.NestedInventory.Unresolved,
		PrimaryFailure: indexedUnit{Terminal: original{Name: primaryName,
			Missing: "primary-failure-not-delivered"}}}
	if s.goBundle != nil {
		index.Schema = "tetra.test-all.original-index.v2"
		index.CanonicalGo = &canonicalGoOriginals{
			Observation: s.checkStored(s.goBundle.Observation),
			Stream:      s.checkStored(s.goBundle.Stream),
		}
	}
	if s.nativeABI != nil {
		index.Schema = "tetra.test-all.original-index.v3"
	}
	if s.nativeValidation != nil {
		index.Schema = "tetra.test-all.original-index.v4"
		index.NativeValidation = s.nativeValidationIndex()
		index.InventoryGaps = append(append([]string(nil), index.InventoryGaps...),
			s.unsupportedFamilies...)
	}
	if s.cgoOriginals != nil {
		index.Schema = "tetra.test-all.original-index.v5"
		index.CGOOriginals = s.cgoOriginalsIndex()
	}
	for _, step := range s.plan.RequiredSteps {
		want := s.expected[step]
		row := indexedUnit{
			unit: unit{ID: step, Target: want.Target, ResultMode: want.ResultMode,
				Disposition: want.Disposition},
			Terminal: original{Missing: "wrapper-terminal-not-delivered"}, Conflict: s.conflicts[step],
		}
		if row.Target == "" {
			row.Target = s.binding.Target
		}
		if got, ok := s.wrappers[step]; ok {
			row.ExitCode, row.Terminal = &got.exitCode, s.checkStored(got.terminal)
			log := s.checkStored(got.log)
			row.Log = &log
			if want.Artifact != "" {
				smoke := s.checkStored(got.smoke)
				row.Smoke = &smoke
			}
		}
		if row.Terminal.Missing == "stored-digest-mismatch" ||
			(row.Log != nil && row.Log.Missing == "stored-digest-mismatch") ||
			(row.Smoke != nil && row.Smoke.Missing == "stored-digest-mismatch") {
			row.Conflict = true
		}
		if s.primary.step == step {
			ref := s.checkStored(s.primary.terminal)
			index.PrimaryFailure = indexedUnit{unit: row.unit, ExitCode: &s.primary.exitCode,
				Terminal: ref, Conflict: row.Conflict || ref.Missing == "stored-digest-mismatch"}
		}
		index.Units = append(index.Units, row)
	}
	for _, family := range s.plan.NestedInventory.Families {
		for _, child := range family.Required {
			row := indexedUnit{
				unit: unit{Family: family.ID, ID: child.ID, Target: child.Target,
					ResultMode: child.ResultMode, Disposition: testallplan.Required},
				Terminal: original{Missing: "nested-original-not-supported"},
			}
			if s.goBundle != nil && family.ID == testallplan.GoRosterFamily && child.ResultMode ==
				testallplan.ResultRun {
				row.Terminal.Missing = "canonical-go-named-terminal-unavailable"
				if leaf, ok := s.goLeaves[child.ID]; ok {
					row.Action, row.Terminal = leaf.action, s.checkStored(leaf.terminal)
					row.Conflict = row.Terminal.Missing == "stored-digest-mismatch"
				}
			}
			if s.nativeABI != nil && family.ID == nativeABIFamily && child.ID == nativeABIID {
				native := *s.nativeABI
				native.originals.Report = s.checkStored(native.originals.Report)
				row.ExitCode, row.Terminal = native.exit, s.checkStored(native.terminal)
				row.NativeABI = &native.originals
				row.Conflict = native.conflict || row.Terminal.Missing == "stored-digest-mismatch" ||
					native.originals.Report.Missing == "stored-digest-mismatch"
			}
			index.Units = append(index.Units, row)
		}
		if len(family.Pending) != 0 {
			index.InventoryGaps = append(index.InventoryGaps, "pending coverage in "+family.ID)
		}
	}
	return index
}
