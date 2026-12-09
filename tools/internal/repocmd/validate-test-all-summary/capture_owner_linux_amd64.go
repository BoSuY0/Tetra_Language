//go:build linux && amd64

package command

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"syscall"

	"tetra_language/internal/strictjson"
	"tetra_language/tools/internal/verify/testallcapture"
	"tetra_language/tools/internal/verify/testallplan"
)

func runOwnerCaptureSeal(args []string, out, diagnostic io.Writer) int {
	flags := flag.NewFlagSet("capture-test-all seal-originals", flag.ContinueOnError)
	flags.SetOutput(diagnostic)
	flags.Usage = func() {
		fmt.Fprintln(diagnostic,
			"Seal wrapper originals only after the owner has taken custody and "+
				"all spool writers have stopped.")
		flags.PrintDefaults()
	}
	var reportDir, ownerDir, planPath string
	var includeGo, includeNativeABI, combined, combinedCGO bool
	binding := testallcapture.Binding{Identity: testallplan.Identity{Mode: "full",
		Profile: testallplan.FullProfile}}
	flags.StringVar(&reportDir, "closed-report", "",
		"Absolute path to the owner's private, closed capture report")
	flags.StringVar(&ownerDir, "owner-root", "",
		"Absolute path to a separate private mode-0700 output root")
	flags.StringVar(&planPath, "plan", "", "Absolute path to the independently retained exact v3 plan")
	flags.StringVar(&binding.PlanSHA256, "plan-sha256", "", "Independent SHA-256 pin for the raw plan")
	flags.StringVar(&binding.ContractSHA256, "contract-sha256", "", "Independent contract SHA-256 pin")
	flags.StringVar(&binding.CandidateSHA, "candidate-sha", "", "Independent candidate commit pin")
	flags.StringVar(&binding.CandidateTree, "candidate-tree", "", "Independent candidate tree pin")
	flags.StringVar(&binding.AttemptID, "attempt-id", "", "Independent attempt ID pin")
	flags.StringVar(&binding.Target, "target", "", "Independent target pin")
	flags.BoolVar(&includeGo, "canonical-go-originals", false,
		"Seal v2 with supported named canonical Go originals")
	flags.BoolVar(&includeNativeABI, "native-x64-abi-originals", false,
		"Seal v3 with the one planned local x64 ABI original")
	flags.BoolVar(&combined, "combined-go-native-originals", false,
		"Seal v4 with same-attempt Go, x64 ABI and native validation originals")
	flags.BoolVar(&combinedCGO, "combined-go-native-cgo-originals", false,
		"Seal v5 with Go and native originals plus optional cgo transport "+
			"(may be incomplete; no compiler or child verdict)")
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if flags.NArg() != 0 || (includeGo && includeNativeABI) || (combined && (includeGo ||
		includeNativeABI)) ||
		(combinedCGO && (includeGo || includeNativeABI || combined)) ||
		reportDir == "" || ownerDir == "" || planPath == "" ||
		binding.PlanSHA256 == "" || binding.ContractSHA256 == "" || binding.CandidateSHA == "" ||
		binding.CandidateTree == "" || binding.AttemptID == "" || binding.Target == "" {
		flags.Usage()
		return 2
	}
	var hash string
	var err error
	if combinedCGO {
		hash, err = sealOwnerCaptureWithCGO(reportDir, ownerDir, planPath, binding, diagnostic)
	} else {
		hash, err = sealOwnerCapture(reportDir, ownerDir, planPath, binding, includeGo,
			includeNativeABI, combined, diagnostic)
	}
	if err != nil {
		fmt.Fprintln(diagnostic, "test-all original seal unavailable:", err)
		return 2
	}
	if _, err := fmt.Fprintln(out, hash); err != nil {
		return 2
	}
	return 0
}

func sealOwnerCapture(reportDir, ownerDir, planPath string, binding testallcapture.Binding,
	includeGo, includeNativeABI, combined bool, diagnostic io.Writer,
) (string, error) {
	return sealOwnerCaptureVersion(reportDir, ownerDir, planPath, binding,
		includeGo, includeNativeABI, combined, false, diagnostic)
}

func sealOwnerCaptureWithCGO(reportDir, ownerDir, planPath string, binding testallcapture.Binding,
	diagnostic io.Writer,
) (string, error) {
	return sealOwnerCaptureVersion(reportDir, ownerDir, planPath, binding, false, false, true, true,
		diagnostic)
}

func sealOwnerCaptureVersion(reportDir, ownerDir, planPath string, binding testallcapture.Binding,
	includeGo, includeNativeABI, combined, cgo bool, diagnostic io.Writer,
) (string, error) {
	for _, name := range []string{reportDir, ownerDir, planPath} {
		if !filepath.IsAbs(name) || filepath.Clean(name) != name {
			return "", errors.New("report, output and plan paths must be clean absolute paths")
		}
	}
	reportDir, err := filepath.EvalSymlinks(reportDir)
	if err != nil {
		return "", err
	}
	ownerDir, err = filepath.EvalSymlinks(ownerDir)
	if err != nil {
		return "", err
	}
	if strings.HasPrefix(ownerDir+"/", reportDir+"/") || strings.HasPrefix(reportDir+"/", ownerDir+
		"/") {
		return "", errors.New("closed report and output must be separate roots")
	}
	report, err := os.OpenRoot(reportDir)
	if err != nil {
		return "", err
	}
	defer report.Close()
	info, err := report.Stat(".")
	if err != nil {
		return "", err
	}
	if stat, ok := info.Sys().(*syscall.Stat_t); !ok || stat.Uid != uint32(os.Geteuid()) ||
		!info.IsDir() || info.Mode().Perm()&0o077 != 0 {
		return "", errors.New("closed report must be a private directory owned by the caller")
	}
	owner, err := os.OpenRoot(ownerDir)
	if err != nil {
		return "", err
	}
	defer owner.Close()
	ownerInfo, err := owner.Stat(".")
	if err != nil {
		return "", err
	}
	if os.SameFile(info, ownerInfo) {
		return "", errors.New("closed report and output must be separate roots")
	}
	var raw bytes.Buffer
	var plan testallplan.NestedPlan
	sum, err := readShadowFile(planPath, &raw)
	if err != nil || sum != binding.PlanSHA256 ||
		strictjson.Decode(raw.Bytes(), &plan, strictjson.DefaultLimits()) != nil {
		return "", errors.New("the independent plan file does not match its raw SHA-256 pin")
	}
	if err := checkOwnerSpoolPlan(report, plan, sum); err != nil {
		return "", err
	}
	create := testallcapture.Create
	if includeGo {
		create = testallcapture.CreateWithCanonicalGo
	}
	if includeNativeABI {
		create = testallcapture.CreateWithNativeX64ABI
	}
	if combined {
		create = testallcapture.CreateWithCombinedOriginals
	}
	if cgo {
		create = testallcapture.CreateWithCGOOriginals
	}
	sink, err := create(owner, binding, raw.Bytes())
	if err != nil {
		return "", err
	}
	defer sink.Close()
	record := func(name string) {
		_, err := sink.RecordOriginal(report, name)
		switch {
		case err == nil, errors.Is(err, os.ErrNotExist):
		case errors.Is(err, testallcapture.ErrConflict):
			fmt.Fprintln(diagnostic, name+": conflict")
		default:
			fmt.Fprintln(diagnostic, name+": unavailable")
		}
	}
	record(captureDir + "/primary-failure.json")
	for ordinal := range plan.RequiredSteps {
		record(fmt.Sprintf("%s/%02d-terminal.json", captureDir, ordinal+1))
	}
	if includeGo || combined {
		if err := retainOwnerCanonicalGo(report, plan, sum, sink); err != nil {
			fmt.Fprintln(diagnostic, "canonical Go originals: unavailable:", err)
		}
	}
	if includeNativeABI || combined {
		if err := sink.RecordNativeX64ABI(report, nativeReportOutcome); err != nil {
			fmt.Fprintln(diagnostic, "native x64 ABI originals:", err)
		}
	}
	if combined {
		if err := retainOwnerNativeValidation(report, plan, sum, sink); err != nil {
			fmt.Fprintln(diagnostic, "native suites-only originals:", err)
		}
	}
	if cgo {
		if err := retainOwnerCGOOriginals(report, plan, sum, sink); err != nil {
			fmt.Fprintln(diagnostic, "cgo originals: unavailable:", err)
		}
	}
	return sink.Seal()
}

func checkOwnerSpoolPlan(report *os.Root, plan testallplan.NestedPlan, pin string) error {
	if info, err := report.Lstat(captureDir); err != nil || !info.IsDir() {
		return errors.New("closed report has no capture spool")
	}
	raw, err := readOwnerCaptureInput(report, captureDir+"/plan.json")
	var state captureState
	if err != nil || strictjson.Decode(raw, &state, strictjson.DefaultLimits()) != nil ||
		state.PlanSHA != pin || state.Nested == nil {
		return errors.New("capture plan state is unavailable or does not match the independent plan")
	}
	got, err := json.Marshal(testallplan.NestedPlan{Plan: state.Plan, NestedInventory: *state.Nested})
	want, wantErr := json.Marshal(plan)
	if err != nil || wantErr != nil || !bytes.Equal(got, want) {
		return errors.New("capture plan state does not match the independent plan")
	}
	return nil
}

func readOwnerCaptureInput(report *os.Root, name string) ([]byte, error) {
	limit := int64(strictjson.DefaultLimits().MaxInputBytes)
	info, err := report.Lstat(name)
	if err != nil || !info.Mode().IsRegular() || info.Size() > limit {
		return nil, errors.New("closed report has no bounded capture file")
	}
	file, err := report.Open(name)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	opened, err := file.Stat()
	if err != nil || !os.SameFile(info, opened) {
		return nil, errors.New("capture input changed before read")
	}
	raw, err := io.ReadAll(io.LimitReader(file, limit+1))
	if err != nil || int64(len(raw)) != info.Size() {
		return nil, errors.New("capture input changed during read")
	}
	return raw, nil
}
