//go:build linux

// Package trust plans and prepares derived runtime-object trust.
package trust

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"syscall"

	"tetra_language/internal/strictjson"
)

const v1Inventory = "docs/contracts/runtime/runtime-object-trust-manifest.v1.json"
const v2Inventory = "docs/contracts/runtime/runtime-object-trust-manifest.standalone-static.v2.json"

var outputs = []string{
	"compiler/internal/runtimeobjecttrust/generated_linux_x64_v1.go",
	"compiler/internal/runtimeobjecttrust/generated_denials_v1.go",
	"compiler/internal/runtimeobjecttrust/generated_linux_x64_standalone_static_v2.go",
	v1Inventory,
	v2Inventory,
}

// Plan is a read-only observation. Unknown inputs and the fixed point are not
// treated as matching; a plan never authorizes a full or release receipt.
type Plan struct {
	ChangedInputs           []string `json:"changed_inputs"`
	AffectedOutputs         []string `json:"affected_outputs"`
	PossiblyAffectedOutputs []string `json:"possibly_affected_outputs"`
	Unverified              []string `json:"unverified"`
	Lock                    string   `json:"lock"`
	FixedPoint              string   `json:"fixed_point"`
}

type inventory struct {
	Schema string  `json:"schema"`
	Inputs []input `json:"inputs"`
}

type input struct {
	Path   string `json:"path"`
	Class  string `json:"class"`
	Kind   int    `json:"kind"`
	Bytes  uint64 `json:"bytes"`
	SHA256 string `json:"sha256"`
}

// Inspect compares the recorded repository inputs against the live files. It
// does not generate stamps and reports the parts it cannot prove.
func Inspect(root, lockPath string) (Plan, error) {
	var plan Plan
	if !filepath.IsAbs(root) || !filepath.IsAbs(lockPath) {
		return plan, errors.New("trust plan requires absolute paths")
	}
	root, err := filepath.EvalSymlinks(root)
	if err != nil {
		return plan, err
	}
	v1, err := readInventory(root, v1Inventory, "tetra.runtime-object-trust-manifest.inventory.v1")
	if err != nil {
		return plan, err
	}
	v2, err := readInventory(root, v2Inventory,
		"tetra.runtime-object-trust-manifest.standalone-static.v2")
	if err != nil {
		return plan, err
	}
	buffer := make([]byte, 32*1024)
	changed := map[string]bool{}
	previous := ""
	for _, record := range v1.Inputs {
		if record.Class != "Existing" || record.Path <= previous || !validDigest(record.SHA256) {
			return plan, errors.New("invalid V1 trust inventory input")
		}
		previous = record.Path
		match, err := matches(root, record.Path, record.SHA256, false, 0, false, buffer)
		if err != nil {
			return plan, err
		}
		if !match {
			changed[record.Path] = true
		}
	}
	previous = ""
	projected := 0
	for _, record := range v2.Inputs {
		if record.Path <= previous || !validDigest(record.SHA256) {
			return plan, errors.New("invalid V2 trust inventory input")
		}
		previous = record.Path
		if record.Class != "Repository" {
			continue
		}
		if !strings.HasPrefix(record.Path, "repo/") {
			return plan, errors.New("invalid V2 repository input")
		}
		rel := strings.TrimPrefix(record.Path, "repo/")
		if record.Kind == 14 {
			projected++
			continue
		}
		if record.Kind < 1 || record.Kind > 6 {
			return plan, errors.New("unknown V2 repository input kind")
		}
		optional := record.Kind == 5 && record.Bytes == 0 &&
			record.SHA256 == "sha256:"+strings.Repeat("0", 64)
		match, err := matches(root, rel, record.SHA256, true, record.Bytes, optional, buffer)
		if err != nil {
			return plan, err
		}
		if !match {
			changed[rel] = true
		}
	}
	if projected != 2 {
		return plan, errors.New("V2 projection input count changed")
	}
	for path := range changed {
		plan.ChangedInputs = append(plan.ChangedInputs, path)
	}
	sort.Strings(plan.ChangedInputs)
	if len(changed) != 0 {
		plan.AffectedOutputs = append(plan.AffectedOutputs, outputs...)
	} else {
		plan.PossiblyAffectedOutputs = append(plan.PossiblyAffectedOutputs, outputs...)
	}
	plan.Unverified = []string{"projected V1 source bindings", "module and toolchain inputs",
		"generator source discovery and directory listings"}
	plan.FixedPoint = "not checked; regenerate and compare in a disposable slot"
	plan.Lock, err = lockStatus(lockPath)
	return plan, err
}

func readInventory(root, path, schema string) (inventory, error) {
	var value inventory
	raw, err := os.ReadFile(filepath.Join(root, path))
	if err != nil {
		return value, err
	}
	if err := strictjson.DecodeExtensible(raw, &value, strictjson.UnlimitedLimits()); err != nil ||
		value.Schema != schema ||
		len(value.Inputs) == 0 || len(value.Inputs) > 8192 {
		return value, fmt.Errorf("invalid trust inventory %s", path)
	}
	return value, nil
}

func validDigest(digest string) bool {
	if !strings.HasPrefix(digest, "sha256:") || len(digest) != 71 ||
		digest != strings.ToLower(digest) {
		return false
	}
	_, err := hex.DecodeString(digest[7:])
	return err == nil
}

func matches(
	root, rel, expected string, sizeKnown bool, size uint64, optional bool, buffer []byte,
) (bool, error) {
	if rel == "" || filepath.IsAbs(rel) || filepath.Clean(rel) != rel || rel == ".." ||
		strings.HasPrefix(rel, "../") || strings.Contains(rel, "\\") {
		return false, fmt.Errorf("unsafe trust input %q", rel)
	}
	path, err := filepath.EvalSymlinks(filepath.Join(root, rel))
	if errors.Is(err, os.ErrNotExist) {
		return optional, nil
	}
	if err != nil {
		return false, err
	}
	inside, err := filepath.Rel(root, path)
	if err != nil || inside == ".." || strings.HasPrefix(inside, "../") {
		return false, fmt.Errorf("trust input escapes root: %s", rel)
	}
	f, err := os.Open(path)
	if err != nil {
		return false, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() {
		return false, fmt.Errorf("trust input is not a regular file: %s", rel)
	}
	if sizeKnown && uint64(info.Size()) != size {
		return false, nil
	}
	hash := sha256.New()
	// Expose only Read so the copy reuses the buffer instead of calling File.WriteTo.
	if _, err := io.CopyBuffer(hash, struct{ io.Reader }{f}, buffer); err != nil {
		return false, err
	}
	return "sha256:"+hex.EncodeToString(hash.Sum(nil)) == expected, nil
}

func lockStatus(path string) (string, error) {
	f, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		return "not present; current holder unknown", nil
	}
	if err != nil {
		return "", err
	}
	defer f.Close()
	err = syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
	if err == syscall.EWOULDBLOCK || err == syscall.EAGAIN {
		return "held; progress is not available", nil
	}
	if err != nil {
		return "", err
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_UN); err != nil {
		return "", err
	}
	return "available at check time", nil
}
