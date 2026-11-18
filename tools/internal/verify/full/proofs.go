package full

import (
	"bytes"
	"context"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"tetra_language/tools/internal/goshard"
	verifyexec "tetra_language/tools/internal/verify/exec"
	"tetra_language/tools/internal/verify/ledger"
	"tetra_language/tools/internal/verify/liveonly"
	"tetra_language/tools/internal/verify/proof"
)

type legProofs struct {
	packages []goshard.DiscoveredPackage
	omitted  map[string]ledger.Result
	shadow   BoundProofs
}

var simplePackagePattern = regexp.MustCompile(`^\./[A-Za-z0-9_./-]+$`)

// Recognize only commands whose environment and selection can be reproduced
// by the audit without interpreting arbitrary shell syntax.
func proofPatterns(leg inventoryLeg) []string {
	if leg.Kind == "sharded" {
		return leg.Patterns
	}
	if leg.Kind != "go" || len(leg.CommandLines) != 1 {
		return nil
	}
	fields := strings.Fields(leg.CommandLines[0])
	if len(fields) < 4 || fields[0] != "go" || fields[1] != "test" {
		return nil
	}
	var patterns []string
	jsonOutput, fresh, selected := false, false, false
	for i := 2; i < len(fields); i++ {
		arg := fields[i]
		switch {
		case arg == "-json":
			jsonOutput = true
		case arg == "-count=1":
			fresh = true
		case strings.HasPrefix(arg, "-timeout="):
			if _, err := time.ParseDuration(strings.TrimPrefix(arg, "-timeout=")); err != nil {
				return nil
			}
		case simplePackagePattern.MatchString(arg):
			patterns = append(patterns, arg)
		case arg == "-run" && i+1 < len(fields) && fields[i+1] == "<deferred-pattern>" &&
			len(leg.Cases) != 0 && !selected:
			selected = true
			i++
		default:
			return nil
		}
	}
	if !jsonOutput || !fresh || (len(leg.Cases) != 0) != selected {
		return nil
	}
	if selected {
		if len(patterns) != 1 || patterns[0] != "./compiler/tests/memory" {
			return nil
		}
		for _, id := range leg.Cases {
			if !strings.HasPrefix(id, "./compiler/tests/memory/Test") || topLevelID(id) == "" {
				return nil
			}
		}
	}
	return patterns
}

// The cgo leg remains fresh because this runner does not attest the C
// toolchain. Still discover its tests in the environment used by that leg.
func cgoDiscoveryPatterns(leg inventoryLeg) []string {
	if leg.ID != "merge.cgo-refusals" || leg.Kind != "go" || len(leg.Cases) == 0 {
		return nil
	}
	command := strings.ReplaceAll(strings.Join(leg.CommandLines, "\n"), "\\\n", " ")
	fields := strings.Fields(command)
	if len(fields) < 8 || fields[0] != "CGO_ENABLED=1" || fields[1] != "go" || fields[2] != "test" {
		return nil
	}
	var patterns []string
	jsonOutput, fresh, selected := false, false, false
	for i := 3; i < len(fields); i++ {
		switch arg := fields[i]; {
		case arg == "-json":
			jsonOutput = true
		case arg == "-count=1":
			fresh = true
		case strings.HasPrefix(arg, "-timeout="):
			if _, err := time.ParseDuration(strings.TrimPrefix(arg, "-timeout=")); err != nil {
				return nil
			}
		case simplePackagePattern.MatchString(arg):
			patterns = append(patterns, arg)
		case arg == "-run" && i+1 < len(fields) && fields[i+1] == "<cgo-pattern>" && !selected:
			selected = true
			i++
		default:
			return nil
		}
	}
	if !jsonOutput || !fresh || !selected {
		return nil
	}
	return patterns
}

func cgoDiscoveryEnvironment(env []string) []string {
	result := make([]string, 0, len(env)+1)
	for _, value := range env {
		if !strings.HasPrefix(value, "CGO_ENABLED=") {
			result = append(result, value)
		}
	}
	return append(result, "CGO_ENABLED=1")
}

func selectedProofPackages(leg inventoryLeg,
	packages []goshard.DiscoveredPackage,
) []goshard.DiscoveredPackage {
	if len(leg.Cases) == 0 {
		return packages
	}
	selected := map[string]bool{}
	for _, id := range leg.Cases {
		selected[topLevelID(id)] = true
	}
	for i := range packages {
		var tests []string
		for _, name := range packages[i].Tests {
			id, _ := canonicalTest(packages[i].ImportPath, name)
			if selected[id] {
				tests = append(tests, name)
			}
		}
		packages[i].Tests = tests
	}
	return packages
}

// A Go overlay can make go list report source paths whose contents differ from
// the files inspected for omissions. Permit only the inventory's safe flag.
func proofFlagsClear(ctx context.Context, executor verifyexec.Executor, run, image string,
	env []string,
) (bool, error) {
	var stdout, stderr bytes.Buffer
	deadline, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	outcome, err := executor.Run(deadline, verifyexec.Job{RunKey: run, Name: "go proof flags",
		Class: "cold", Dir: image, Env: env, Argv: []string{"go", "env", "GOFLAGS"},
		CompilerWeight: 1, MemoryMiB: 256, CPUBudgetSeconds: 60, Stdout: &stdout, Stderr: &stderr})
	if err != nil || deadline.Err() != nil || outcome.ExitCode != 0 || outcome.CPUBudgetExceeded {
		return false, fmt.Errorf("could not inspect Go proof flags: %v %v", err, deadline.Err())
	}
	for _, flag := range strings.Fields(stdout.String()) {
		if flag != "-p=1" && flag != "-p=2" && flag != "-p=3" && flag != "-p=4" {
			return false, nil
		}
	}
	return true, nil
}

func planProofs(ctx context.Context, opts Options, executor verifyexec.Executor, run string,
	lease SlotLease, anchor anchorBody, inventory tierInventory, env []string,
	store AuditStore,
) (map[string]legProofs, []AuditCandidate, error) {
	plans := map[string]legProofs{}
	ids := map[string]bool{}
	for _, leg := range inventory.Legs {
		patterns := proofPatterns(leg)
		cgo := false
		discoveryEnv := env
		if len(patterns) == 0 {
			patterns = cgoDiscoveryPatterns(leg)
			cgo = len(patterns) != 0
			if cgo {
				discoveryEnv = cgoDiscoveryEnvironment(env)
			}
		}
		if leg.Class == "separate" || len(patterns) == 0 {
			continue
		}
		deadline, cancel := context.WithTimeout(ctx, time.Duration(leg.WallSeconds*float64(time.Second)))
		bounded := &boundedExecutor{executor: executor, budget: leg.CPUSeconds}
		packages, err := goshard.Discover(deadline, goshard.Options{Root: lease.Path(), Env: discoveryEnv,
			Executor: bounded, Class: "cold", RunKey: run}, patterns)
		deadlineErr := deadline.Err()
		cancel()
		if err != nil {
			if cgo && bounded.err == nil && deadlineErr == nil && ctx.Err() == nil {
				continue
			}
			return nil, nil, fmt.Errorf("discover %s: %w", leg.ID, err)
		}
		if !cgo {
			packages = selectedProofPackages(leg, packages)
		}
		plans[leg.ID] = legProofs{packages: packages, omitted: map[string]ledger.Result{}}
		if cgo {
			continue
		}
		for _, pkg := range packages {
			for _, name := range pkg.Tests {
				id, err := canonicalTest(pkg.ImportPath, name)
				if err != nil {
					return nil, nil, err
				}
				if test, ok := anchor.Tests[id]; ok && test.Status == "passed" &&
					!isLiveOnly(inventory.LiveOnly, id) {
					ids[id] = true
				}
			}
		}
	}
	named := make([]string, 0, len(ids))
	for id := range ids {
		named = append(named, id)
	}
	sort.Strings(named)
	environment, err := DigestEnvironment(env)
	if err != nil {
		return nil, nil, err
	}
	bound, err := opts.Proofs.Bind(ctx, lease, publicAnchor(anchor), named, environment)
	if err != nil {
		return nil, nil, fmt.Errorf("bind proofs: %w", err)
	}
	anchorID := publicAnchor(anchor).Proof.ID
	if bound == nil || bound.Image() != lease.Image().Digest || bound.AnchorID() != anchorID ||
		bound.AnchorImage() != anchor.Receipt.Image {
		return nil, nil, fmt.Errorf("proof binding does not match the leased image and cold anchor")
	}
	_, shadows := bound.(interface{ BeginShadow(string) error })
	if shadows {
		if err := bound.(interface{ BeginShadow(string) error }).BeginShadow(run); err != nil {
			return nil, nil, fmt.Errorf("start full shadow decisions: %w", err)
		}
		if preparer, ok := bound.(interface {
			PrepareShadow(context.Context, []string) error
		}); ok {
			if err := preparer.PrepareShadow(ctx, env); err != nil {
				return nil, nil, fmt.Errorf("prepare full shadow decisions: %w", err)
			}
		}
		for id, plan := range plans {
			plan.shadow = bound
			plans[id] = plan
		}
	}
	disabled, err := store.Disabled()
	if err != nil {
		return nil, nil, err
	}
	paths, complete := bound.Changes()
	sensitive := !complete || sensitivePaths(paths)
	type shadowKey struct{ leg, test string }
	type shadowDecision struct {
		decision proof.Decision
		anchor   string
		err      error
	}
	shadowDecisions := map[shadowKey]shadowDecision{}
	if shadows {
		var tasks []shadowKey
		for _, leg := range inventory.Legs {
			plan, ok := plans[leg.ID]
			if !ok || len(cgoDiscoveryPatterns(leg)) != 0 {
				continue
			}
			covered := map[string]bool{}
			for _, coldLeg := range anchor.Legs {
				if coldLeg.ID == leg.ID {
					for _, test := range coldLeg.Tests {
						covered[test.ID] = test.Status == "passed" && test.Proof == ""
					}
				}
			}
			for _, pkg := range plan.packages {
				if leg.Kind == "sharded" {
					changed, err := goshard.AuditEnvironmentChanged(lease.Path(), leg.ShardConfig,
						pkg.ImportPath)
					if err != nil {
						return nil, nil, err
					}
					if changed {
						continue
					}
				}
				for _, name := range pkg.Tests {
					id, _ := canonicalTest(pkg.ImportPath, name)
					if covered[id] && ids[id] {
						tasks = append(tasks, shadowKey{leg: leg.ID, test: id})
					}
				}
			}
		}
		results := make([]shadowDecision, len(tasks))
		jobs := make(chan int)
		var workers sync.WaitGroup
		for i := 0; i < min(4, len(tasks)); i++ {
			workers.Add(1)
			go func() {
				defer workers.Done()
				for index := range jobs {
					task := tasks[index]
					results[index].decision, results[index].anchor, results[index].err =
						bound.Decide(ctx, task.leg, task.test)
				}
			}()
		}
		for i := range tasks {
			jobs <- i
		}
		close(jobs)
		workers.Wait()
		for i, task := range tasks {
			if results[i].err != nil {
				return nil, nil, fmt.Errorf("shadow decision for %s: %w", task.test, results[i].err)
			}
			shadowDecisions[task] = results[i]
		}
	}
	for _, leg := range inventory.Legs {
		plan, ok := plans[leg.ID]
		if !ok || len(cgoDiscoveryPatterns(leg)) != 0 {
			continue
		}
		covered := map[string]bool{}
		for _, coldLeg := range anchor.Legs {
			if coldLeg.ID == leg.ID {
				for _, test := range coldLeg.Tests {
					covered[test.ID] = test.Status == "passed" && test.Proof == ""
				}
			}
		}
		for _, pkg := range plan.packages {
			if leg.Kind == "sharded" {
				changed, err := goshard.AuditEnvironmentChanged(lease.Path(), leg.ShardConfig,
					pkg.ImportPath)
				if err != nil {
					return nil, nil, err
				}
				if changed {
					continue
				}
			}
			for _, name := range pkg.Tests {
				id, _ := canonicalTest(pkg.ImportPath, name)
				if !covered[id] || !ids[id] {
					continue
				}
				var decision proof.Decision
				var decisionAnchor string
				if shadows {
					result := shadowDecisions[shadowKey{leg: leg.ID, test: id}]
					decision, decisionAnchor = result.decision, result.anchor
				}
				native, known := bound.Native(id)
				if !known || (native && sensitive) {
					continue
				}
				if !shadows {
					decision, decisionAnchor, err = bound.Decide(ctx, leg.ID, id)
					if err != nil {
						return nil, nil, fmt.Errorf("proof decision for %s: %w", id, err)
					}
				}
				if decision.Test != id || decisionAnchor != anchorID || !decision.WouldSkip ||
					!decision.Enforced || decision.Rule != proof.EqualOutput || disabled[decision.Rule] {
					continue
				}
				plan.omitted[id] = ledger.Result{ID: id, Status: "skipped",
					Proof:  string(decision.Rule) + " since cold run " + anchorID,
					Detail: "leg " + leg.ID}
			}
		}
		if leg.Kind == "go" {
			removeSkipCollisions(&plan)
		}
		plans[leg.ID] = plan
	}
	candidates := map[string]AuditCandidate{}
	for _, plan := range plans {
		for id := range plan.omitted {
			candidates[id] = AuditCandidate{TestID: id, Rule: string(proof.EqualOutput)}
		}
	}
	var audit []AuditCandidate
	for _, id := range named {
		if candidate, ok := candidates[id]; ok {
			audit = append(audit, candidate)
		}
	}
	return plans, audit, nil
}

func sensitivePaths(paths []string) bool {
	for _, path := range paths {
		path = strings.ToLower(strings.ReplaceAll(path, "\\", "/"))
		if strings.Contains(path, "memrt") || strings.Contains(path, "memory_runtime") ||
			strings.Contains(path, "runtime") || strings.Contains(path, "link") ||
			strings.Contains(path, "testkit") {
			return true
		}
	}
	return false
}

// One go test command has a single skip expression for all packages. Keep a
// name fresh everywhere unless every remaining occurrence is proven.
func removeSkipCollisions(plan *legProofs) {
	blocked := map[string]bool{}
	for _, pkg := range plan.packages {
		all := len(pkg.Tests) > 0
		for _, name := range pkg.Tests {
			id, _ := canonicalTest(pkg.ImportPath, name)
			_, ok := plan.omitted[id]
			all = all && ok
		}
		if all {
			continue
		}
		for _, name := range pkg.Tests {
			id, _ := canonicalTest(pkg.ImportPath, name)
			if _, ok := plan.omitted[id]; !ok {
				blocked[name] = true
			}
		}
	}
	for _, pkg := range plan.packages {
		all := len(pkg.Tests) > 0
		for _, name := range pkg.Tests {
			id, _ := canonicalTest(pkg.ImportPath, name)
			_, ok := plan.omitted[id]
			all = all && ok
		}
		if all {
			continue
		}
		for _, name := range pkg.Tests {
			if blocked[name] {
				id, _ := canonicalTest(pkg.ImportPath, name)
				delete(plan.omitted, id)
			}
		}
	}
}

func goProofCommand(leg inventoryLeg, plan legProofs) (string, []string, error) {
	patterns := proofPatterns(leg)
	if len(patterns) == 0 {
		return "", nil, fmt.Errorf("Go command cannot safely accept proof omissions")
	}
	var packages, omittedPackages []string
	skips := map[string]bool{}
	for _, pkg := range plan.packages {
		all := len(pkg.Tests) > 0
		for _, name := range pkg.Tests {
			id, _ := canonicalTest(pkg.ImportPath, name)
			_, omitted := plan.omitted[id]
			all = all && omitted
		}
		if all {
			omittedPackages = append(omittedPackages, pkg.ImportPath)
			continue
		}
		packages = append(packages, pkg.ImportPath)
		for _, name := range pkg.Tests {
			id, _ := canonicalTest(pkg.ImportPath, name)
			if _, omitted := plan.omitted[id]; omitted {
				skips[name] = true
			}
		}
	}
	if len(packages) == 0 {
		return "", omittedPackages, nil
	}
	fields := strings.Fields(leg.CommandLines[0])
	var args []string
	inserted := false
	for _, arg := range fields {
		if simplePackagePattern.MatchString(arg) {
			if !inserted {
				args = append(args, packages...)
				inserted = true
			}
			continue
		}
		if arg == "<deferred-pattern>" {
			arg = tokenValues("/safe", leg)["deferred-pattern"]
			if arg == "" {
				return "", nil, fmt.Errorf("deferred Go selection is incomplete")
			}
		}
		args = append(args, arg)
	}
	if len(skips) != 0 {
		names := make([]string, 0, len(skips))
		for name := range skips {
			names = append(names, regexp.QuoteMeta(name))
		}
		sort.Strings(names)
		args = append(args, "-skip=^("+strings.Join(names, "|")+")$")
	}
	for i, arg := range args {
		args[i] = "'" + strings.ReplaceAll(arg, "'", "'\\''") + "'"
	}
	return strings.Join(args, " "), omittedPackages, nil
}

func isLiveOnly(entries []liveonly.Entry, id string) bool {
	for _, entry := range entries {
		if entry.Package+"/"+entry.Test == id {
			return true
		}
	}
	return false
}

// Split proof omissions by package so a live-only name never hides a namesake elsewhere.
func goProofCommandWithLive(leg inventoryLeg, plan legProofs) (string, []string, error) {
	if _, err := splitColdSuite(leg); err != nil {
		return "", nil, err
	}
	timeout := "120m"
	if leg.ID == "merge.go" {
		timeout = "45m"
	}
	livePackages := map[string]bool{}
	for _, entry := range leg.LiveOnly {
		livePackages[entry.Package] = false
	}
	var commands, omittedPackages []string
	for _, pkg := range plan.packages {
		if !strings.HasPrefix(pkg.ImportPath, "tetra_language/") {
			return "", nil, fmt.Errorf("unexpected package %q", pkg.ImportPath)
		}
		name := "./" + strings.TrimPrefix(pkg.ImportPath, "tetra_language/")
		if !simplePackagePattern.MatchString(name) || strings.Contains(name, "..") {
			return "", nil, fmt.Errorf("unsafe package %q", name)
		}
		if _, ok := livePackages[name]; ok {
			livePackages[name] = true
		}
		allProof := len(pkg.Tests) != 0
		var excluded []string
		for _, test := range pkg.Tests {
			id := name + "/" + test
			_, omitted := plan.omitted[id]
			allProof = allProof && omitted
			if omitted || isLiveOnly(leg.LiveOnly, id) {
				excluded = append(excluded, regexp.QuoteMeta(test))
			}
		}
		if allProof {
			omittedPackages = append(omittedPackages, pkg.ImportPath)
			continue
		}
		command := "go test -json " + shellLiteral(pkg.ImportPath) +
			" -count=1 -timeout=" + timeout
		if len(excluded) != 0 {
			sort.Strings(excluded)
			command += " -skip " + shellLiteral("^("+strings.Join(excluded, "|")+")$")
		}
		commands = append(commands, command+" || status=1")
	}
	for pkg, found := range livePackages {
		if !found {
			return "", nil, fmt.Errorf("live-only package not discovered: %s", pkg)
		}
	}
	if len(commands) == 0 {
		return "", omittedPackages, nil
	}
	return "status=0\n" + strings.Join(commands, "\n") + "\nexit \"$status\"\n",
		omittedPackages, nil
}

func omittedResults(plan legProofs) []ledger.Result {
	ids := make([]string, 0, len(plan.omitted))
	for id := range plan.omitted {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	results := make([]ledger.Result, 0, len(ids))
	for _, id := range ids {
		results = append(results, plan.omitted[id])
	}
	return results
}

// Match result IDs against the actual package inventory. Guessing from the
// first path segment beginning with Test can mistake a directory for a test.
func proofTestIndex(plans map[string]legProofs) map[string]bool {
	index := map[string]bool{}
	for _, plan := range plans {
		for _, pkg := range plan.packages {
			for _, name := range pkg.Tests {
				id, err := canonicalTest(pkg.ImportPath, name)
				if err == nil {
					index[id] = true
				}
			}
		}
	}
	return index
}

func indexedTopLevel(id string, index map[string]bool) (string, error) {
	var match string
	for part := id; ; {
		if index[part] {
			if match != "" && match != part {
				return "", fmt.Errorf("ambiguous top-level test for %s", id)
			}
			match = part
		}
		cut := strings.LastIndexByte(part, '/')
		if cut <= 1 {
			break
		}
		part = part[:cut]
	}
	if match == "" {
		return "", fmt.Errorf("test is missing from Go discovery: %s", id)
	}
	return match, nil
}
