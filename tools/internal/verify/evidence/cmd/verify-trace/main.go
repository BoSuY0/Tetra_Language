// verify-trace is a dedicated ptrace parent for one already-built test binary.
package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"tetra_language/tools/internal/verify/evidence"
	"tetra_language/tools/internal/verify/maps"
)

func main() {
	options := make(map[string]string)
	plain := true
	modeSet := false
	index := 1
	for index < len(os.Args) && os.Args[index] != "--" {
		if (os.Args[index] == "-plain" || os.Args[index] == "-seccomp") && !modeSet {
			plain = os.Args[index] == "-plain"
			modeSet = true
			index++
			continue
		}
		if index+1 >= len(os.Args) || (os.Args[index] != "-report" &&
			os.Args[index] != "-stdout" && os.Args[index] != "-stderr") ||
			options[os.Args[index]] != "" || !filepath.IsAbs(os.Args[index+1]) {
			fail("invalid trace options")
		}
		options[os.Args[index]] = os.Args[index+1]
		index += 2
	}
	if options["-report"] == "" || index+1 >= len(os.Args) {
		fail("usage: verify-trace -report FILE [-plain|-seccomp] [-stdout FILE] [-stderr FILE] -- " +
			"BINARY [ARGS...]")
	}
	stdout, stdoutFile, err := capture(os.Stdout, options["-stdout"])
	if err != nil {
		fail(err.Error())
	}
	stderr, stderrFile, err := capture(os.Stderr, options["-stderr"])
	if err != nil {
		fail(err.Error())
	}
	imageRoot := os.Getenv("TETRA_VERIFY_OBSERVE_ROOT")
	_ = os.Unsetenv("TETRA_VERIFY_OBSERVE_ROOT")
	environment := make(map[string]string)
	for _, assignment := range os.Environ() {
		name, value, ok := strings.Cut(assignment, "=")
		if ok {
			environment[name] = value
		}
	}
	excluded := maps.EnvironmentExcludedRoots(environment, runtime.GOROOT())
	for _, root := range append([]string(nil), excluded...) {
		if resolved, err := filepath.EvalSymlinks(root); err == nil && resolved != root {
			excluded = append(excluded, resolved)
		}
	}
	report, traceErr := evidence.TraceWithOptions(os.Args[index+1:], stdout, stderr,
		evidence.TraceOptions{Plain: plain, ImageRoot: imageRoot, ExcludedRoots: excluded})
	for _, file := range []*os.File{stdoutFile, stderrFile} {
		if file != nil {
			if err := file.Sync(); err != nil && traceErr == nil {
				traceErr = err
			}
			if err := file.Close(); err != nil && traceErr == nil {
				traceErr = err
			}
		}
	}
	if traceErr != nil {
		report.Complete = false
		report.Reason = traceErr.Error()
	}
	if err := writeReport(options["-report"], report); err != nil {
		fmt.Fprintln(os.Stderr, "verify-trace:", err)
		os.Exit(125)
	}
	if traceErr != nil {
		fmt.Fprintln(os.Stderr, "verify-trace:", traceErr)
		os.Exit(125)
	}
	os.Exit(report.ExitCode)
}

func capture(dst io.Writer, path string) (io.Writer, *os.File, error) {
	if path == "" {
		return dst, nil, nil
	}
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return nil, nil, err
	}
	return io.MultiWriter(dst, file), file, nil
}

func fail(message string) {
	fmt.Fprintln(os.Stderr, "verify-trace:", message)
	os.Exit(125)
}

func writeReport(path string, report evidence.TraceReport) error {
	f, err := os.CreateTemp(filepath.Dir(path), ".trace-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if err = json.NewEncoder(f).Encode(report); err == nil {
		err = f.Sync()
	}
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	return os.Link(f.Name(), path)
}
