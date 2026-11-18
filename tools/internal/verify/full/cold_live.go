package full

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	verifyexec "tetra_language/tools/internal/verify/exec"
	"tetra_language/tools/internal/verify/ledger"
	"tetra_language/tools/internal/verify/liveonly"
)

func shellLiteral(value string) string {
	return "'" + strings.ReplaceAll(value, "'", "'\\''") + "'"
}

func runLiveOnly(ctx context.Context, executor verifyexec.Executor, run, liveRoot, image,
	scratch, runPath string, env []string, entries []liveonly.Entry,
	leg inventoryLeg,
) (result legResult, tests []ledger.Result, returnErr error) {
	result = legResult{ID: leg.ID, Kind: "live", Status: "incomplete"}
	if err := liveonly.Validate(entries); err != nil || len(entries) == 0 {
		return result, nil, fmt.Errorf("invalid live-only plan: %v", err)
	}
	pkg := entries[0].Package
	var cases []string
	for _, entry := range entries {
		if entry.Package != pkg {
			return result, nil, fmt.Errorf("live-only plan contains more than one package")
		}
		cases = append(cases, entry.Package+"/"+entry.Test)
	}
	want := fmt.Sprintf("go test -json %s -run <live-pattern> -count=1 -timeout=120m", pkg)
	if leg.ID != "cold.live-only" || leg.Kind != "live" ||
		strings.Join(leg.CommandLines, " ") != want {
		return result, nil, fmt.Errorf("live-only command differs from the named test plan")
	}
	imageInputs, err := liveonly.Capture(ctx, image, entries)
	if err != nil {
		return result, nil, fmt.Errorf("capture image live-only inputs: %w", err)
	}
	before, err := liveonly.Capture(ctx, liveRoot, entries)
	if err != nil {
		return result, nil, fmt.Errorf("capture live-only inputs before test: %w", err)
	}
	differences, err := liveonly.Differences(imageInputs, before, before)
	if err != nil || len(differences) != 0 {
		result.Detail = "live inputs differ from image before test: " + strings.Join(differences, ", ")
		return result, nil, err
	}
	liveTemp, err := os.MkdirTemp(runPath, "live-tmp-")
	if err != nil {
		return result, nil, fmt.Errorf("create live-only temporary directory: %w", err)
	}
	defer func() {
		if err := os.RemoveAll(liveTemp); err != nil {
			result.Status = "incomplete"
			result.Detail = "live-only temporary directory cleanup failed: " + err.Error()
			returnErr = errors.Join(returnErr, err)
		}
	}()
	liveEnv := make([]string, 0, len(env)+1)
	for _, entry := range env {
		if !strings.HasPrefix(entry, "GOTMPDIR=") {
			liveEnv = append(liveEnv, entry)
		}
	}
	liveEnv = append(liveEnv, "GOTMPDIR="+liveTemp)
	leg.LiveOnly = entries
	command, err := shellTokens(strings.Join(leg.CommandLines, "\n"), tokenValues(scratch, leg))
	if err != nil {
		return result, nil, err
	}
	leg.Kind, leg.Cases, leg.CommandLines, leg.LiveOnly = "go", cases, []string{command}, nil
	result, tests, runErr := runLeg(ctx, executor, run, liveRoot, scratch, runPath, liveEnv, leg)
	result.Kind = "live"
	result.Environment = []string{"GOTMPDIR=" + liveTemp}
	after, captureErr := liveonly.Capture(ctx, liveRoot, entries)
	if captureErr != nil {
		result.Status = "incomplete"
		result.Detail = "cannot capture live-only inputs after test: " + captureErr.Error()
		return result, tests, runErr
	}
	differences, diffErr := liveonly.Differences(imageInputs, before, after)
	if diffErr != nil || len(differences) != 0 {
		result.Status = "incomplete"
		result.Detail = "live inputs differ from image: " + strings.Join(differences, ", ")
		return result, tests, errors.Join(runErr, diffErr)
	}
	return result, tests, runErr
}

func checkCombinedLiveTimeout(runPath, unsharded, live, pkg string) error {
	read := func(name string) (map[string]float64, error) {
		file, err := os.Open(filepath.Join(runPath, name))
		if err != nil {
			return nil, err
		}
		durations, parseErr := mergePackageDurations(file)
		return durations, errors.Join(parseErr, file.Close())
	}
	first, err := read(unsharded)
	if err != nil {
		return err
	}
	second, err := read(live)
	if err != nil {
		return err
	}
	importPath := "tetra_language/" + strings.TrimPrefix(pkg, "./")
	a, okFirst := first[importPath]
	b, okSecond := second[importPath]
	if !okFirst || !okSecond {
		return fmt.Errorf("package %s has no split duration", importPath)
	}
	if a+b >= 45*60 {
		return fmt.Errorf("package %s exceeded 45 minutes across split runs: %.3f seconds",
			importPath, a+b)
	}
	return nil
}

// splitColdSuite excludes only named tests in their own packages. It runs the
// unaffected packages together, then each affected package with Go's -skip.
func splitColdSuite(leg inventoryLeg) (string, error) {
	if err := liveonly.Validate(leg.LiveOnly); err != nil {
		return "", err
	}
	timeout := "120m"
	if leg.ID == "merge.go" {
		timeout = "45m"
	} else if leg.ID != "cold.unsharded" {
		return "", fmt.Errorf("live-only exclusion requires a canonical suite")
	}
	command := "go test -json ./compiler/... ./cli/... ./tools/... -count=1 -timeout=" + timeout
	if strings.Join(leg.CommandLines, " ") != command || len(leg.LiveOnly) == 0 {
		return "", fmt.Errorf("live-only exclusion requires a canonical suite")
	}
	byPackage := map[string][]string{}
	for _, entry := range leg.LiveOnly {
		byPackage[entry.Package] = append(byPackage[entry.Package], entry.Test)
	}
	packages := make([]string, 0, len(byPackage))
	for pkg := range byPackage {
		packages = append(packages, pkg)
	}
	sort.Strings(packages)
	var script strings.Builder
	script.WriteString("listed=$(go list ./compiler/... ./cli/... ./tools/...)\n")
	script.WriteString("packages=()\nfound=0\nwhile IFS= read -r pkg; do\n  case \"$pkg\" in\n    ")
	for index, pkg := range packages {
		if index != 0 {
			script.WriteByte('|')
		}
		script.WriteString(shellLiteral("tetra_language/" + strings.TrimPrefix(pkg, "./")))
	}
	script.WriteString(") found=$((found + 1)) ;;\n    *) packages+=(\"$pkg\") ;;\n")
	script.WriteString("  esac\ndone <<< \"$listed\"\n")
	fmt.Fprintf(&script, "(( found == %d && ${#packages[@]} > 0 )) || exit 4\n", len(packages))
	script.WriteString("status=0\n")
	fmt.Fprintf(&script, "go test -json \"${packages[@]}\" -count=1 -timeout=%s || status=1\n",
		timeout)
	for _, pkg := range packages {
		names := byPackage[pkg]
		sort.Strings(names)
		for index, name := range names {
			names[index] = regexp.QuoteMeta(name)
		}
		pattern := "^(" + strings.Join(names, "|") + ")$"
		fmt.Fprintf(&script, "go test -json %s -skip %s -count=1 -timeout=%s || status=1\n",
			shellLiteral(pkg), shellLiteral(pattern), timeout)
	}
	script.WriteString("exit \"$status\"\n")
	return script.String(), nil
}
