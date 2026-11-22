package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"syscall"

	"tetra_language/internal/strictjson"
)

type localDirectNamedGoSpan struct {
	Action  string           `json:"action"`
	Package string           `json:"package"`
	Test    string           `json:"test"`
	Offset  int64            `json:"stdout_offset"`
	Pin     directNamedGoPin `json:"line_pin"`
}

func runLocalDirectNamedGo(args []string, out, diagnostic io.Writer) int {
	const usage = "usage: validate-test-all-summary read-local-direct-named-go --owner-root ABS_DIR " +
		"--expected-scope ABS_FILE --scope-sha256 SHA256 --receipt-bytes N --receipt-sha256 SHA256"
	opts := map[string]string{
		"--owner-root": "", "--expected-scope": "", "--scope-sha256": "", "--receipt-bytes": "", "--receipt-sha256": "",
	}
	if len(args) != 2*len(opts) {
		fmt.Fprintln(diagnostic, usage)
		return 2
	}
	for i := 0; i < len(args); i += 2 {
		previous, known := opts[args[i]]
		if !known || previous != "" || args[i+1] == "" || len(args[i+1]) > 4096 {
			fmt.Fprintln(diagnostic, usage)
			return 2
		}
		opts[args[i]] = args[i+1]
	}
	ownerPath, scopePath, scopeSHA := opts["--owner-root"], opts["--expected-scope"], opts["--scope-sha256"]
	length, err := strconv.ParseInt(opts["--receipt-bytes"], 10, 64)
	pin := directNamedGoPin{SHA256: opts["--receipt-sha256"], Bytes: length}
	if err != nil || length <= 0 || !pin.valid(directNamedGoReceiptLimit) ||
		strconv.FormatInt(length, 10) != opts["--receipt-bytes"] || !protectedSHA256(scopeSHA) ||
		!validProtectedOwnerPath(ownerPath) || !validProtectedOwnerPath(scopePath) ||
		protectedOwnerContains(ownerPath, scopePath) {
		fmt.Fprintln(diagnostic, usage)
		return 2
	}

	expected, ok := readLocalDirectNamedGoScope(scopePath, scopeSHA)
	if !ok {
		fmt.Fprintln(diagnostic, "direct named Go original unavailable: independent scope is absent or invalid")
		return 2
	}
	owner, err := openProtectedOwnerRoot(ownerPath)
	if err != nil {
		fmt.Fprintln(diagnostic, "direct named Go original unavailable: owner root is not a private directory")
		return 2
	}
	defer owner.Close()
	if !localDirectNamedGoFixedLeaves(owner) {
		fmt.Fprintln(diagnostic, "direct named Go original unavailable: fixed leaves are absent or aliased")
		return 2
	}
	got, err := readDirectNamedGoOriginal(owner, expected, pin)
	if err != nil {
		fmt.Fprintln(diagnostic, "direct named Go original unavailable: receipt, scope or stream pins do not match")
		return 2
	}
	receipt := got.Receipt
	report := struct {
		Schema   string                  `json:"schema"`
		Scope    string                  `json:"scope"`
		Status   string                  `json:"status"`
		ScopeSHA string                  `json:"expected_scope_sha256"`
		Receipt  directNamedGoPin        `json:"receipt"`
		Stdout   directNamedGoPin        `json:"stdout"`
		Stderr   directNamedGoPin        `json:"stderr"`
		Wait     directNamedGoWait       `json:"recorded_go_parent_wait"`
		Named    *localDirectNamedGoSpan `json:"named_stdout_terminal,omitempty"`
	}{
		Schema: "tetra.verify.local-direct-named-go-readback.v1", Scope: "local-bytes-only", Status: "bytes_verified",
		ScopeSHA: scopeSHA, Receipt: pin, Stdout: receipt.Stdout, Stderr: receipt.Stderr, Wait: receipt.Wait,
	}
	if event := receipt.Terminal; event != nil {
		report.Named = &localDirectNamedGoSpan{
			Action: event.Action, Package: event.Package, Test: event.Test, Offset: event.Offset, Pin: event.Pin,
		}
	}
	if json.NewEncoder(out).Encode(report) != nil {
		fmt.Fprintln(diagnostic, "direct named Go storage result could not be written")
		return 2
	}
	return 0
}

func readLocalDirectNamedGoScope(path, sha string) (directNamedGoScope, bool) {
	var scope directNamedGoScope
	dir := filepath.Dir(path)
	resolved, err := filepath.EvalSymlinks(dir)
	if err != nil || resolved != dir {
		return scope, false
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return scope, false
	}
	defer root.Close()
	name := filepath.Base(path)
	if !localDirectNamedGoSingleLink(root, name) {
		return scope, false
	}
	const limit = 32 << 10
	raw, err := readBoundedRetainedOriginal(root, name, limit)
	if err != nil || providerWitnessDigest(raw) != sha {
		return scope, false
	}
	limits := strictjson.Limits{MaxInputBytes: limit, MaxDepth: 3, MaxArrayItems: 8,
		MaxObjectKeys: 12, MaxValues: 40, MaxStringBytes: 4096}
	if strictjson.Decode(raw, &scope, limits) != nil || !scope.valid() || !protectedOwnerExactConfig(raw, scope) {
		return directNamedGoScope{}, false
	}
	return scope, true
}

func localDirectNamedGoFixedLeaves(owner *os.Root) bool {
	root, err := openNestedDir(owner, directNamedGoDirectory)
	if err != nil {
		return false
	}
	defer root.Close()
	return privateRetainedDirectory(root) &&
		localDirectNamedGoSingleLink(root, directNamedGoReceiptName) &&
		localDirectNamedGoSingleLink(root, directNamedGoStdoutName) &&
		localDirectNamedGoSingleLink(root, directNamedGoStderrName)
}

func localDirectNamedGoSingleLink(root *os.Root, name string) bool {
	info, err := root.Lstat(name)
	if err != nil || !info.Mode().IsRegular() {
		return false
	}
	stat, ok := info.Sys().(*syscall.Stat_t)
	return ok && stat.Nlink == 1
}
