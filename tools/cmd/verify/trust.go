package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"golang.org/x/mod/modfile"

	verifyexec "tetra_language/tools/internal/verify/exec"
	"tetra_language/tools/internal/verify/ledger"
	"tetra_language/tools/internal/verify/selector"
	"tetra_language/tools/internal/verify/trust"
)

func printTrustPlan(w io.Writer, plan trust.Plan) int {
	for _, section := range []struct {
		name  string
		items []string
	}{
		{"changed inputs", plan.ChangedInputs},
		{"affected outputs", plan.AffectedOutputs},
		{"possibly affected outputs", plan.PossiblyAffectedOutputs},
		{"unverified", plan.Unverified},
	} {
		if _, err := fmt.Fprintln(w, section.name+":"); err != nil {
			return 2
		}
		if len(section.items) == 0 {
			if _, err := fmt.Fprintln(w, "  none observed"); err != nil {
				return 2
			}
		}
		for _, item := range section.items {
			if _, err := fmt.Fprintln(w, " ", item); err != nil {
				return 2
			}
		}
	}
	_, err := fmt.Fprintf(w, "lock: %s\nfixed point: %s\n", plan.Lock, plan.FixedPoint)
	if err != nil {
		return 2
	}
	return 0
}

// pinnedGo resolves the selected toolchain and puts it first for the derivation
// and the tests, so the trust cache binds the same executable that runs.
func pinnedGo(ctx context.Context) (string, error) {
	cmd := exec.CommandContext(ctx, "go", "env", "GOROOT")
	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("resolve pinned Go toolchain: %w", err)
	}
	root := strings.TrimSpace(string(out))
	if !filepath.IsAbs(root) {
		return "", fmt.Errorf("Go toolchain root is not absolute: %s", root)
	}
	goBinary, err := filepath.EvalSymlinks(filepath.Join(root, "bin", "go"))
	if err != nil {
		return "", fmt.Errorf("resolve pinned Go binary: %w", err)
	}
	path := filepath.Dir(goBinary) + string(os.PathListSeparator) + os.Getenv("PATH")
	if err := os.Setenv("PATH", path); err != nil {
		return "", err
	}
	return goBinary, nil
}

type slotTrust struct {
	root, goBinary string
	log            *ledger.Writer
	executor       verifyexec.Executor
	class, runKey  string
	quickTests     []selector.Test
}

// Review only frontend and validator packages. Other packages can read trust
// files or invoke the compiler without importing the trust package.
func quickTrustPackages(tests []selector.Test) []string {
	var packages []string
	seen := map[string]bool{}
	for _, test := range tests {
		pkg := test.Package
		if pkg != "./compiler/internal/frontend" && !strings.HasPrefix(pkg, "./tools/validators/") {
			return nil
		}
		if !seen[pkg] {
			packages = append(packages, pkg)
			seen[pkg] = true
		}
	}
	return packages
}

// unrelatedQuickTrust checks the production and test imports in the slot we
// will execute. Go may update go.work.sum, so use a private work file.
func (h slotTrust) unrelatedQuickTrust(ctx context.Context, root, cache, tmp string) bool {
	packages := quickTrustPackages(h.quickTests)
	if len(packages) == 0 {
		return false
	}
	file := filepath.Join(root, "go.work")
	raw, err := os.ReadFile(file)
	if err != nil {
		return false
	}
	work, err := modfile.ParseWork(file, raw, nil)
	if err != nil || len(work.Replace) != 0 {
		return false
	}
	var use []*modfile.Use
	for _, entry := range work.Use {
		if !filepath.IsLocal(entry.Path) {
			return false
		}
		use = append(use, &modfile.Use{
			Path: filepath.Join(root, entry.Path), ModulePath: entry.ModulePath,
		})
	}
	work.SetUse(use)
	metadata, err := os.MkdirTemp(tmp, "trust-imports-")
	if err != nil {
		return false
	}
	defer os.RemoveAll(metadata)
	workPath := filepath.Join(metadata, "go.work")
	if err := os.WriteFile(workPath, modfile.Format(work.Syntax), 0o600); err != nil {
		return false
	}
	if sums, err := os.ReadFile(file + ".sum"); err == nil {
		if err := os.WriteFile(workPath+".sum", sums, 0o600); err != nil {
			return false
		}
	} else if !os.IsNotExist(err) {
		return false
	}
	args := []string{"list", "-mod=readonly", "-deps", "-test", "-f={{.ImportPath}}"}
	args = append(args, packages...)
	cmd := exec.CommandContext(ctx, h.goBinary, args...)
	cmd.Dir = root
	cmd.Env = append(runEnvironment(os.Environ()),
		"GOENV=off", "GOFLAGS=", "GOWORK="+workPath, "GOTOOLCHAIN=local", "GOPROXY=off", "GOSUMDB=off",
		"GOOS=linux", "GOARCH=amd64", "GOAMD64=v1", "CGO_ENABLED=0", "GOEXPERIMENT=nodwarf5",
		"GOCACHE="+cache, "GOTMPDIR="+tmp,
	)
	listed, err := cmd.Output()
	if err != nil {
		return false
	}
	seen := map[string]bool{}
	for _, id := range strings.Fields(string(listed)) {
		if id == "os/exec" ||
			strings.HasPrefix(id, "tetra_language/compiler/internal/runtimeobjecttrust") {
			return false
		}
		seen[id] = true
	}
	for _, pkg := range packages {
		if !seen["tetra_language/"+strings.TrimPrefix(pkg, "./")] {
			return false
		}
	}
	return true
}

type workspaceMetadataDiagnostic struct {
	mu      sync.Mutex
	tail    string
	matched bool
}

func (d *workspaceMetadataDiagnostic) Write(p []byte) (int, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.tail += string(p)
	if strings.Contains(d.tail, "workspace metadata: source record content changed") {
		d.matched = true
	}
	if len(d.tail) > 4096 {
		d.tail = d.tail[len(d.tail)-4096:]
	}
	return len(p), nil
}

func (d *workspaceMetadataDiagnostic) annotate(err error) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	if err == nil || !d.matched {
		return err
	}
	return fmt.Errorf("%w; workspace metadata files go.work and go.work.sum may have changed: "+
		"a command such as go list -m all rewrites go.work.sum; compare it with the committed file", err)
}

func (h slotTrust) Prepare(ctx context.Context, path string) error {
	name := filepath.Base(path)
	if name != "1" && name != "2" && name != "3" && name != "4" {
		return fmt.Errorf("invalid trust slot: %s", path)
	}
	base := filepath.Join(h.root, ".cache/verify/trust")
	cache, tmp := filepath.Join(base, "gocache"), filepath.Join(base, name, "gotmp")
	for _, dir := range []string{cache, tmp} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return err
		}
	}
	if h.unrelatedQuickTrust(ctx, path, cache, tmp) {
		if h.log != nil {
			_ = h.log.Append(ledger.Event{Time: time.Now(), Kind: "derived_trust",
				Detail: "not required by the named package and test imports"})
		}
		return nil
	}
	var inputEvents []string
	var diagnostic workspaceMetadataDiagnostic
	d := trust.Deriver{LiveRoot: h.root,
		HeavyPath: filepath.Join(h.root, ".cache/memory-w3-20261011/bin/heavy"),
		GoBinary:  h.goBinary, GoCache: cache, GoTmp: tmp,
		Output:   io.MultiWriter(os.Stderr, &diagnostic),
		Executor: h.executor, Class: h.class, RunKey: h.runKey,
		OnInput: func(name, digest string, elapsed time.Duration) {
			inputEvents = append(inputEvents, fmt.Sprintf("%s:%s:%.3f",
				name, digest, elapsed.Seconds()))
		},
		OnResult: func(report trust.Derivation) {
			if h.log == nil {
				return
			}
			_ = h.log.Append(ledger.Event{Time: time.Now(), Kind: "trust_inputs",
				Detail: strings.Join(inputEvents, " ")})
			_ = h.log.Append(ledger.Event{Time: time.Now(), Kind: "derived_trust",
				Seconds: report.TotalTime.Seconds(), Detail: fmt.Sprintf(
					"cache_hit=%t cache_disabled=%q lookup_s=%.3f generation_s=%.3f "+
						"fixed_point_s=%.3f generation_reason=%q fixed_point_skipped=%q "+
						"steps_s=%v queue_s=%v fixed_point_steps_s=%v outputs=%s", report.CacheHit,
					report.CacheDisabled, report.CacheLookupTime.Seconds(),
					report.GenerateTime.Seconds(), report.FixedPointTime.Seconds(),
					report.GenerationReason, report.FixedPointSkipped,
					stepSeconds(report.GenerateSteps), stepSeconds(report.GenerateQueue),
					stepSeconds(report.FixedPointSteps),
					report.OutputsDigest)})
		}}
	if len(h.quickTests) != 0 {
		if prepared, err := d.PrepareObserved(ctx, path); prepared || err != nil {
			return diagnostic.annotate(err)
		}
	}
	return diagnostic.annotate(d.Prepare(ctx, path))
}

func stepSeconds(steps []time.Duration) []float64 {
	values := make([]float64, len(steps))
	for i, step := range steps {
		values[i] = step.Seconds()
	}
	return values
}
