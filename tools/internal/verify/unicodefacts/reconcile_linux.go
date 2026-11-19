package unicodefacts

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"syscall"

	"tetra_language/internal/strictjson"
)

type receipt struct {
	Schema       string `json:"schema"`
	Attempt      string `json:"attempt"`
	Scope        string `json:"scope"`
	Target       string `json:"target"`
	Subject      string `json:"subject"`
	CaseID       string `json:"case_id"`
	Control      string `json:"control,omitempty"`
	Mode         string `json:"mode"`
	FixturePath  string `json:"fixture_path"`
	Fixture      Digest `json:"fixture"`
	Checker      Digest `json:"checker"`
	Frame        Digest `json:"frame"`
	FrameBytes   []byte `json:"frame_bytes"`
	ProcessState string `json:"process_state"`
	ExitCode     *int   `json:"exit_code,omitempty"`
	Interrupted  bool   `json:"interrupted"`
	Status       string `json:"status,omitempty"`
	StdoutSize   int    `json:"stdout_size"`
	StderrSize   int    `json:"stderr_size"`
}

var receiptLimits = strictjson.Limits{
	MaxInputBytes: maxReceipt, MaxDepth: 3, MaxArrayItems: 1,
	MaxObjectKeys: 24, MaxValues: 48, MaxStringBytes: maxReceipt,
}

// Reconcile compares an explicit set of local records. Bindings must come from the caller's
// independent custody, not from the candidate receipts or the directory being reconciled.
func Reconcile(dir string, scope Scope, expected []Expectation, bound []Binding) ([]Result, error) {
	if !scope.valid() || len(expected) == 0 || len(expected) > maxCases || len(bound) > maxCases {
		return nil, fmt.Errorf("invalid Unicode reconciliation scope or case count")
	}
	known := make(map[Case]bool, len(expected))
	for _, e := range expected {
		if !e.valid(scope) || known[e.Case] {
			return nil, fmt.Errorf("invalid or duplicate expected Unicode case")
		}
		known[e.Case] = true
	}
	pins := make(map[Case]Binding, len(bound))
	duplicate := make(map[Case]bool)
	for _, b := range bound {
		if !known[b.Case] {
			return nil, fmt.Errorf("Unicode receipt binding has no expected case")
		}
		if _, ok := pins[b.Case]; ok {
			duplicate[b.Case] = true
		}
		pins[b.Case] = b
	}
	if !filepath.IsAbs(dir) || filepath.Clean(dir) != dir {
		return nil, fmt.Errorf("Unicode receipts require an absolute private directory")
	}
	info, err := os.Lstat(dir)
	if err != nil {
		return nil, err
	}
	root, err := openPrivate(info, func() (*os.Root, error) { return os.OpenRoot(dir) })
	if err != nil {
		return nil, err
	}
	defer root.Close()

	results := make([]Result, 0, len(expected))
	for _, e := range expected {
		result := Result{Case: e.Case, Outcome: Incomplete}
		b, ok := pins[e.Case]
		switch {
		case !ok:
			result.Reason = "receipt binding is missing"
		case duplicate[e.Case]:
			result.Reason = "receipt binding is duplicated"
		case b.Scope != scope || !b.Receipt.valid(1, maxReceipt):
			result.Reason = "receipt binding differs from expected scope"
		default:
			result = reconcileCase(root, scope, e, b.Receipt)
		}
		results = append(results, result)
	}
	return results, nil
}

func openPrivate(info os.FileInfo, open func() (*os.Root, error)) (*os.Root, error) {
	if !info.IsDir() || info.Mode().Perm()&0o077 != 0 {
		return nil, fmt.Errorf("Unicode receipts require a private directory")
	}
	root, err := open()
	if err != nil {
		return nil, err
	}
	actual, err := root.Stat(".")
	if err != nil || !os.SameFile(info, actual) || actual.Mode().Perm()&0o077 != 0 {
		_ = root.Close()
		return nil, fmt.Errorf("Unicode receipt directory changed")
	}
	return root, nil
}

func reconcileCase(root *os.Root, scope Scope, e Expectation, pin Digest) Result {
	result := Result{Case: e.Case, Outcome: Incomplete}
	raw, err := readReceipt(root, scope, e.Case, pin)
	if err != nil {
		result.Reason = "local receipt is missing, unsafe, or differs from its binding"
		return result
	}
	var r receipt
	if strictjson.Decode(raw, &r, receiptLimits) != nil {
		result.Reason = "invalid Unicode receipt encoding"
		return result
	}
	canonical, err := json.Marshal(r)
	if err != nil || !bytes.Equal(raw, append(canonical, '\n')) {
		result.Reason = "receipt is not the exact SWO-75 encoding"
		return result
	}
	if r.Schema != ReceiptSchema || r.Attempt != scope.Attempt || r.Scope != scope.Kind ||
		r.Target != scope.Target || r.Subject != e.Case.Subject || r.CaseID != e.Case.ID ||
		r.Control != e.Case.Control || r.Mode != e.Mode {
		result.Reason = "receipt case, context or mode differs"
		return result
	}
	if r.FixturePath != e.FixturePath || r.Fixture != e.Fixture || r.Checker != e.Checker ||
		r.Frame != e.Frame || r.FrameBytes == nil || digest(r.FrameBytes) != e.Frame ||
		!e.positiveFrame(scope, r.FrameBytes) {
		result.Reason = "receipt frame or input identity differs"
		return result
	}
	terminal, ok := parseStatus(r.Status)
	if !ok || r.ProcessState != "exited" || r.Interrupted ||
		r.ExitCode == nil || *r.ExitCode != terminal.Exit || r.StdoutSize != len(r.Status) ||
		r.StderrSize != 0 {
		result.Reason = "receipt has no consistent native protocol terminal"
		return result
	}
	result.Terminal = &terminal
	if r.Status == e.Status {
		result.Outcome = LocalMatch
	} else {
		result.Outcome = LocalMismatch
		result.Reason = "native status differs from the independently expected status"
	}
	return result
}

func readReceipt(root *os.Root, scope Scope, c Case, pin Digest) ([]byte, error) {
	dir := scope.Attempt + "." + c.Subject
	info, err := root.Lstat(dir)
	if err != nil {
		return nil, err
	}
	subject, err := openPrivate(info, func() (*os.Root, error) { return root.OpenRoot(dir) })
	if err != nil {
		return nil, err
	}
	defer subject.Close()

	name := digest([]byte(c.ID+"\x00"+c.Control)).SHA256 + ".json"
	file, err := subject.OpenFile(name, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	info, err = file.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Mode().Perm() != 0o400 ||
		info.Size() != pin.Size {
		return nil, fmt.Errorf("unsafe or incorrectly sized Unicode receipt")
	}
	raw, err := io.ReadAll(io.LimitReader(file, pin.Size+1))
	if err != nil {
		return nil, err
	}
	if digest(raw) != pin {
		return nil, fmt.Errorf("Unicode receipt differs from its binding")
	}
	return raw, nil
}

func digest(raw []byte) Digest {
	sum := sha256.Sum256(raw)
	return Digest{Size: int64(len(raw)), SHA256: hex.EncodeToString(sum[:])}
}
