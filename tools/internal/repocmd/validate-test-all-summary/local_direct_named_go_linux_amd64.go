package command

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"

	"golang.org/x/sys/unix"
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
	archived := len(args) > 0 && args[0] == "--archive=swo439"
	if archived {
		args = args[1:]
	}
	command := "read-local-direct-named-go"
	if archived {
		command += " --archive=swo439"
	}
	usage := "usage: validate-test-all-summary " + command + " --owner-root ABS_DIR " +
		"--expected-scope ABS_FILE --scope-sha256 SHA256 --receipt-bytes N --receipt-sha256 SHA256"
	opts := map[string]string{
		"--owner-root": "", "--expected-scope": "", "--scope-sha256": "", "--receipt-bytes": "",
		"--receipt-sha256": "",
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
	ownerPath, scopePath, scopeSHA := opts["--owner-root"], opts["--expected-scope"],
		opts["--scope-sha256"]
	length, err := strconv.ParseInt(opts["--receipt-bytes"], 10, 64)
	pin := directNamedGoPin{SHA256: opts["--receipt-sha256"], Bytes: length}
	if err != nil || length <= 0 || !pin.valid(directNamedGoReceiptLimit) ||
		strconv.FormatInt(length, 10) != opts["--receipt-bytes"] || !protectedSHA256(scopeSHA) ||
		!validProtectedOwnerPath(ownerPath) || !validProtectedOwnerPath(scopePath) ||
		protectedOwnerContains(ownerPath, scopePath) {
		fmt.Fprintln(diagnostic, usage)
		return 2
	}

	if archived {
		return readLocalArchivedWorkflow(ownerPath, scopePath, scopeSHA, pin, out, diagnostic)
	}
	expected, ok := readLocalDirectNamedGoScope(scopePath, scopeSHA)
	if !ok {
		fmt.Fprintln(diagnostic,
			"direct named Go original unavailable: independent scope is absent or invalid")
		return 2
	}
	owner, err := openLocalDirectNamedGoDir(unix.AT_FDCWD, ownerPath, true)
	if err != nil {
		fmt.Fprintln(diagnostic,
			"direct named Go original unavailable: owner root is not a private directory")
		return 2
	}
	defer unix.Close(owner)
	root, err := openLocalDirectNamedGoDir(owner, directNamedGoDirectory, true)
	if err != nil {
		fmt.Fprintln(diagnostic, "direct named Go original unavailable: fixed directory is not private")
		return 2
	}
	defer unix.Close(root)
	got, err := readDirectNamedGoPinned(expected, pin, func(name string, limit int64) ([]byte, error) {
		return readLocalDirectNamedGoLeaf(root, name, limit)
	})
	if err != nil {
		fmt.Fprintln(diagnostic,
			"direct named Go original unavailable: receipt, scope or stream pins do not match")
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
		Schema: "tetra.verify.local-direct-named-go-readback.v1", Scope: "local-bytes-only",
		Status:   "bytes_verified",
		ScopeSHA: scopeSHA, Receipt: pin, Stdout: receipt.Stdout, Stderr: receipt.Stderr,
		Wait: receipt.Wait,
	}
	if event := receipt.Terminal; event != nil {
		report.Named = &localDirectNamedGoSpan{
			Action: event.Action, Package: event.Package, Test: event.Test, Offset: event.Offset,
			Pin: event.Pin,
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
	root, err := openLocalDirectNamedGoDir(unix.AT_FDCWD, filepath.Dir(path), false)
	if err != nil {
		return scope, false
	}
	defer unix.Close(root)
	const limit = 32 << 10
	raw, err := readLocalDirectNamedGoLeaf(root, filepath.Base(path), limit)
	if err != nil || providerWitnessDigest(raw) != sha {
		return scope, false
	}
	limits := strictjson.Limits{MaxInputBytes: limit, MaxDepth: 3, MaxArrayItems: 8,
		MaxObjectKeys: 12, MaxValues: 40, MaxStringBytes: 4096}
	if strictjson.Decode(raw, &scope, limits) != nil || !scope.valid() ||
		!protectedOwnerExactConfig(raw, scope) {
		return directNamedGoScope{}, false
	}
	return scope, true
}

func openLocalDirectNamedGoDir(parent int, path string, store bool) (int, error) {
	fd, err := unix.Openat2(parent, path, &unix.OpenHow{
		Flags:   unix.O_RDONLY | unix.O_DIRECTORY | unix.O_NOFOLLOW | unix.O_CLOEXEC,
		Resolve: unix.RESOLVE_NO_SYMLINKS,
	})
	if err != nil {
		return -1, err
	}
	var st unix.Stat_t
	if unix.Fstat(fd, &st) != nil || st.Mode&unix.S_IFMT != unix.S_IFDIR ||
		st.Uid != uint32(os.Geteuid()) || st.Mode&0o077 != 0 || (store && st.Mode&0o777 != 0o700) {
		unix.Close(fd)
		return -1, errors.New("direct named Go directory is not a private owner directory")
	}
	return fd, nil
}

func readLocalDirectNamedGoLeaf(dir int, name string, limit int64) ([]byte, error) {
	return readLocalDirectNamedGoLeafWithSeal(dir, name, limit, false)
}

func readLocalDirectNamedGoSealedLeaf(dir int, name string, limit int64) ([]byte, error) {
	return readLocalDirectNamedGoLeafWithSeal(dir, name, limit, true)
}

func readLocalDirectNamedGoLeafWithSeal(dir int, name string, limit int64, sealed bool) ([]byte,
	error) {
	if !retainedOriginalFilename(name) {
		return nil, errors.New("invalid direct named Go leaf")
	}
	fd, err := unix.Openat(dir, name, unix.O_RDONLY|unix.O_NOFOLLOW|unix.O_NONBLOCK|unix.O_CLOEXEC, 0)
	if err != nil {
		return nil, err
	}
	f := os.NewFile(uintptr(fd), name)
	defer f.Close()
	var st unix.Stat_t
	if unix.Fstat(fd, &st) != nil || (sealed && st.Mode&0o7777 != 0o400) || st.Mode&unix.S_IFMT !=
		unix.S_IFREG ||
		st.Uid != uint32(os.Geteuid()) || st.Mode&0o077 != 0 || st.Nlink != 1 || st.Size < 0 ||
		st.Size > limit {
		return nil, errors.New("direct named Go leaf is not a bounded, private, single-link owner file")
	}
	raw, err := io.ReadAll(io.LimitReader(f, st.Size+1))
	if err != nil || int64(len(raw)) != st.Size {
		return nil, errors.New("direct named Go leaf changed size or could not be read")
	}
	return raw, nil
}
