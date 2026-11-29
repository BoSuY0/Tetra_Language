package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

type externalWorker struct{ path, digest, builder string }

func checkExternalWorker(worker externalWorker) (string, string, string, error) {
	if !filepath.IsAbs(worker.path) || filepath.Clean(worker.path) != worker.path ||
		!insideWorkspaceCache(worker.path) || !validDigest(worker.digest) ||
		!validDigest(worker.builder) {
		return "", "", "", fmt.Errorf("runner-built worker binding is incomplete")
	}
	resolved, err := filepath.EvalSymlinks(worker.path)
	if err != nil || resolved != worker.path {
		return "", "", "", fmt.Errorf("runner-built worker path is unavailable or symbolic")
	}
	identity, err := digestFile(worker.path)
	if err != nil || identity != worker.digest {
		return "", "", "", fmt.Errorf("runner-built worker digest differs")
	}
	goIdentity, err := digestFile(filepath.Join(runtime.GOROOT(), "bin", "go"))
	if err != nil || goIdentity != worker.builder {
		return "", "", "", fmt.Errorf("runner Go builder digest differs")
	}
	return worker.path, identity, goIdentity, nil
}

// The worker is built from the sealed image, not from the invoking executable.
// The caller must hold the compiler admission slots around this whole command.
func buildReplayWorker(imageRoot, workRoot string) (string, string, string, error) {
	if runtime.Version() != "go1.26.5-X:nodwarf5" || runtime.GOOS != "linux" ||
		runtime.GOARCH != "amd64" {
		return "", "", "", fmt.Errorf("worker builder runtime is not supported")
	}
	values := map[string]string{}
	for _, name := range []string{"GOCACHE", "GOTMPDIR", "GOMODCACHE"} {
		path := os.Getenv(name)
		if !filepath.IsAbs(path) {
			return "", "", "", fmt.Errorf("%s must be an absolute workspace cache directory", name)
		}
		resolved, err := filepath.EvalSymlinks(path)
		if err != nil || !insideWorkspaceCache(resolved) {
			return "", "", "", fmt.Errorf("%s must be an existing workspace cache directory", name)
		}
		info, err := os.Stat(resolved)
		if err != nil || !info.IsDir() {
			return "", "", "", fmt.Errorf("%s must be an existing directory", name)
		}
		if _, sealed := relativeWithin(imageRoot, resolved); sealed {
			return "", "", "", fmt.Errorf("%s must be outside the sealed image", name)
		}
		values[name] = resolved
	}
	if values["GOCACHE"] == values["GOTMPDIR"] {
		return "", "", "", fmt.Errorf("GOCACHE and GOTMPDIR must be separate directories")
	}
	goBinary := filepath.Join(runtime.GOROOT(), "bin", "go")
	goIdentity, err := digestFile(goBinary)
	if err != nil || !validDigest(goIdentity) {
		return "", "", "", fmt.Errorf("pinned Go builder is unavailable")
	}
	worker := filepath.Join(workRoot, "compiler-worker")
	values["GOWORK"] = filepath.Join(imageRoot, "go.work")
	values["GOTOOLCHAIN"] = "local"
	values["GOEXPERIMENT"] = "nodwarf5"
	values["CGO_ENABLED"] = "0"
	values["GOOS"], values["GOARCH"], values["GOAMD64"] = "linux", "amd64", "v1"
	values["GOPROXY"], values["GOSUMDB"] = "off", "off"
	values["GOFLAGS"], values["GOENV"], values["GOTELEMETRY"] = "-buildvcs=false", "off", "off"
	values["GOROOT"] = runtime.GOROOT()
	cmd := exec.Command(goBinary, "build", "-p=1", "-mod=readonly", "-o", worker,
		"./compiler/cmd/test-build-replay")
	cmd.Dir = imageRoot
	cmd.Env = workerBuildEnvironment(os.Environ(), values)
	output, err := cmd.CombinedOutput()
	if err != nil {
		return "", "", "", fmt.Errorf("build worker from sealed image: %w: %s", err,
			strings.TrimSpace(string(output)))
	}
	identity, err := digestFile(worker)
	if err != nil || !validDigest(identity) {
		return "", "", "", fmt.Errorf("built compiler identity unavailable")
	}
	if after, err := digestFile(goBinary); err != nil || after != goIdentity {
		return "", "", "", fmt.Errorf("Go builder changed during worker build")
	}
	return worker, identity, goIdentity, nil
}

func workerBuildEnvironment(environment []string, values map[string]string) []string {
	out := make([]string, 0, len(environment)+len(values))
	for _, item := range environment {
		name, _, _ := strings.Cut(item, "=")
		_, overridden := values[name]
		if !overridden && (name == "PATH" || name == "HOME" || name == "TMPDIR") {
			out = append(out, item)
		}
	}
	for name, value := range values {
		out = append(out, name+"="+value)
	}
	return out
}
