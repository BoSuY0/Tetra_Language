package command

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"path/filepath"
	"strings"

	"golang.org/x/sys/unix"
	"tetra_language/internal/strictjson"
)

type archivedWorkflowSubject struct {
	Commit string `json:"commit"`
	Tree   string `json:"tree"`
}

type archivedWorkflowScope struct {
	Argv         [10]string              `json:"argv"`
	Cwd          string                  `json:"cwd"`
	Env          map[string]string       `json:"environment"`
	Inputs       directNamedGoPin        `json:"inputs"`
	Package      string                  `json:"package"`
	Role         string                  `json:"role"`
	SelectedTool directNamedGoPin        `json:"selected_tool"`
	StorageLimit string                  `json:"storage_limit"`
	Subject      archivedWorkflowSubject `json:"subject"`
	Test         string                  `json:"test"`
}

type archivedWorkflowEvent struct {
	Action  string           `json:"Action"`
	Package string           `json:"Package"`
	Test    string           `json:"Test"`
	Raw     []byte           `json:"line_base64"`
	Pin     directNamedGoPin `json:"line_pin"`
	Offset  int64            `json:"stdout_offset"`
}

type archivedWorkflowReceipt struct {
	Terminal       archivedWorkflowEvent `json:"named_stdout_terminal"`
	NotSWO411      bool                  `json:"not_swo411"`
	Wait           directNamedGoPin      `json:"observed_wait"`
	PrePostMatched bool                  `json:"pre_post_inputs_match"`
	Schema         string                `json:"schema"`
	Scope          directNamedGoPin      `json:"scope"`
	Stderr         directNamedGoPin      `json:"stderr"`
	Stdout         directNamedGoPin      `json:"stdout"`
}

type archivedWorkflowWait struct {
	ExitCode       int             `json:"exit_code"`
	NormalExit     bool            `json:"normal_exit"`
	Signal         json.RawMessage `json:"signal"`
	Started        bool            `json:"started"`
	StderrComplete bool            `json:"stderr_complete"`
	StdoutComplete bool            `json:"stdout_complete"`
}

func (s archivedWorkflowScope) valid() bool {
	const goRoot = "/home/tetra/go/pkg/mod/golang.org/toolchain@v0.0.1-go1.26.5.linux-amd64"
	const test = "TestContainerBuilderSatisfiesWorkspaceGoVersion"
	const toolSHA = "8da5fd321795754b994c64e3eb8a5a14ff47bd285559a7e876f3c79abafc67f9"
	proxy, ok := strings.CutPrefix(s.Env["GOPROXY"], "file://")
	pathLabel := func(p string) bool {
		return validProtectedOwnerPath(p) && !strings.ContainsFunc(p, func(r rune) bool {
			return r <= 32 || r > 126 || strings.ContainsRune(`\%,|#?:`, r)
		})
	}
	if !ok || !pathLabel(proxy) || !pathLabel(s.Cwd) || filepath.Base(s.Cwd) != "projection" {
		return false
	}
	parent := filepath.Dir(s.Cwd)
	wantEnv := map[string]string{
		"CGO_ENABLED": "0", "GO111MODULE": "on", "GOAMD64": "v1", "GOARCH": "amd64", "GOOS": "linux",
		"GOEXPERIMENT": "nodwarf5", "GOENV": "off", "GOFLAGS": "", "GOINSECURE": "", "GOPRIVATE": "",
		"GONOPROXY": "none", "GONOSUMDB": "none", "GOSUMDB": "off", "GOPACKAGESDRIVER": "off",
		"GOTELEMETRY": "off", "GOTOOLCHAIN": "local", "GOVCS": "*:off", "GOPROXY": "file://" + proxy,
		"GOROOT": goRoot, "PATH": goRoot + "/bin", "GOWORK": s.Cwd + "/go.work",
		"GOCACHE": parent + "/gocache", "GOTMPDIR": parent + "/gotmp", "TMPDIR": parent + "/gotmp",
		"GOMODCACHE": parent + "/gomodcache", "GOPATH": parent + "/gopath", "HOME": parent + "/home",
		"LC_ALL": "C", "TZ": "UTC",
	}
	return s.Role == "local-advisory-named-go-with-candidate-file-proxy" &&
		s.StorageLimit ==
			"SWO-411 .valid requires GOPROXY=off and fixed eight argv strings; "+
				"this file-only proxy and explicit buildvcs/readonly profile do not "+
				"fit unchanged" &&
		s.Subject == (archivedWorkflowSubject{Commit: "4400c33a45eafd29275450533b23bda0db74fcc5",
			Tree: "04980a7065af518ee1fa1a8cda8b26266ce8949b"}) &&
		s.SelectedTool == (directNamedGoPin{SHA256: toolSHA, Bytes: 15434568}) &&
		s.Inputs.Bytes > 0 && s.Inputs.valid(1<<20) &&
		s.Package == "tetra_language/tools/scriptstest/workflows" && s.Test == test &&
		s.Argv == [10]string{goRoot + "/bin/go", "test", "-json", "-count=1", "-p=1",
			"-mod=readonly", "-buildvcs=false", "-run", "^" + test + "$", "./tools/scriptstest/workflows"} &&
		maps.Equal(s.Env, wantEnv)
}

func readLocalArchivedWorkflow(ownerPath, scopePath, scopeSHA string,
	receiptPin directNamedGoPin, out, diagnostic io.Writer) int {
	const scopeLimit = 16 << 10
	const waitLimit = 1024
	const moduleDiagnostic = "go: downloading golang.org/x/mod v0.37.0\n"
	unavailable := func(detail string) int {
		fmt.Fprintln(diagnostic, "archived SWO-439 Go observation unavailable:", detail)
		return 2
	}
	decode := func(raw []byte, into any, limit int) bool {
		limits := strictjson.Limits{MaxInputBytes: limit, MaxDepth: 4, MaxArrayItems: 10,
			MaxObjectKeys: 32, MaxValues: 96, MaxStringBytes: 32 << 10}
		return strictjson.Decode(raw, into, limits) == nil && protectedOwnerExactConfig(raw, into)
	}
	scopeDir, err := openLocalDirectNamedGoDir(unix.AT_FDCWD, filepath.Dir(scopePath), false)
	if err != nil {
		return unavailable("independent scope directory is invalid")
	}
	defer unix.Close(scopeDir)
	rawScope, err := readLocalDirectNamedGoSealedLeaf(scopeDir, filepath.Base(scopePath), scopeLimit)
	var scope archivedWorkflowScope
	if err != nil || providerWitnessDigest(rawScope) != scopeSHA || !decode(rawScope, &scope,
		scopeLimit) || !scope.valid() {
		return unavailable("independent scope or recorded profile is invalid")
	}
	scopePin := directNamedGoBytes(rawScope)
	owner, err := openLocalDirectNamedGoDir(unix.AT_FDCWD, ownerPath, true)
	if err != nil {
		return unavailable("owner directory is invalid")
	}
	defer unix.Close(owner)
	read := func(name string, pin directNamedGoPin) ([]byte, bool) {
		raw, err := readLocalDirectNamedGoSealedLeaf(owner, name, pin.Bytes)
		return raw, err == nil && directNamedGoBytes(raw) == pin
	}
	retainedScope, ok := read("scope.json", scopePin)
	if !ok || !bytes.Equal(retainedScope, rawScope) {
		return unavailable("retained scope does not match the independent scope")
	}
	rawReceipt, ok := read("receipt.json", receiptPin)
	var receipt archivedWorkflowReceipt
	if !ok || !decode(rawReceipt, &receipt, directNamedGoReceiptLimit) ||
		receipt.Schema != "local-swo439-observation.v1" || !receipt.NotSWO411 ||
		!receipt.PrePostMatched ||
		receipt.Scope != scopePin || receipt.Wait.Bytes <= 0 || !receipt.Wait.valid(waitLimit) ||
		receipt.Stdout.Bytes <= 0 || !receipt.Stdout.valid(directNamedGoStreamLimit) ||
		receipt.Stderr != directNamedGoBytes([]byte(moduleDiagnostic)) {
		return unavailable("retained receipt does not match the scope or archive contract")
	}
	rawWait, ok := read("observed-wait.json", receipt.Wait)
	var wait archivedWorkflowWait
	if !ok || !decode(rawWait, &wait, waitLimit) || string(wait.Signal) != "null" ||
		!wait.Started || !wait.NormalExit || !wait.StdoutComplete || !wait.StderrComplete ||
		wait.ExitCode < 0 || wait.ExitCode > 255 {
		return unavailable("separately recorded complete normal wait is invalid")
	}
	stdout, outOK := read("stdout", receipt.Stdout)
	_, errOK := read("stderr", receipt.Stderr)
	if !outOK || !errOK {
		return unavailable("original split streams do not match")
	}
	named := directNamedGoEventFor(stdout, scope.Package, scope.Test)
	event := receipt.Terminal
	if named == nil || named.Action != event.Action || named.Package != event.Package ||
		named.Test != event.Test ||
		named.Offset != event.Offset || named.Pin != event.Pin || !bytes.Equal(named.Raw, event.Raw) {
		return unavailable("unique exact named terminal is unavailable")
	}
	report := map[string]any{
		"schema": "tetra.verify.local-swo439-go-readback.v1", "status": "bytes_verified",
		"scope": "previously-recorded-local-only", "recorded_subject": scope.Subject,
		"recorded_inputs": scope.Inputs,
		"expected_scope":  scopePin, "receipt": receiptPin, "stdout": receipt.Stdout,
		"stderr":   receipt.Stderr,
		"wait_pin": receipt.Wait, "recorded_go_parent_wait": wait,
		"named_stdout_terminal": localDirectNamedGoSpan{
			Action: named.Action, Package: named.Package, Test: named.Test, Offset: named.Offset,
			Pin: named.Pin,
		},
	}
	if json.NewEncoder(out).Encode(report) != nil {
		return unavailable("readback record could not be written")
	}
	return 0
}
