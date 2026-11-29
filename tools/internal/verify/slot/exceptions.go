package slot

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
)

type ExceptionState struct {
	Exists bool   `json:"exists"`
	Mode   uint32 `json:"mode,omitempty"`
	Digest string `json:"digest,omitempty"`
}

type exceptionInput struct {
	state ExceptionState
	data  []byte
}

func readExceptions(root string, names []string) (map[string]exceptionInput, error) {
	result := make(map[string]exceptionInput, len(names))
	for _, name := range names {
		path := filepath.Join(root, name)
		before, err := os.Lstat(path)
		if os.IsNotExist(err) {
			result[name] = exceptionInput{}
			continue
		}
		if err != nil {
			return nil, err
		}
		if !before.Mode().IsRegular() || before.Size() > 16<<20 {
			return nil, fmt.Errorf("exception %s must be a regular file no larger than 16 MiB", name)
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return nil, err
		}
		after, err := os.Lstat(path)
		if err != nil || !os.SameFile(before, after) || before.Mode() != after.Mode() ||
			before.Size() != after.Size() || !before.ModTime().Equal(after.ModTime()) {
			return nil, fmt.Errorf("exception %s changed while being read", name)
		}
		sum := sha256.Sum256(data)
		mode := before.Mode() & (fs.ModePerm | fs.ModeSetuid | fs.ModeSetgid | fs.ModeSticky)
		result[name] = exceptionInput{data: data, state: ExceptionState{
			Exists: true, Mode: uint32(mode), Digest: "sha256:" + hex.EncodeToString(sum[:]),
		}}
	}
	return result, nil
}

func exceptionStates(inputs map[string]exceptionInput) map[string]ExceptionState {
	states := make(map[string]ExceptionState, len(inputs))
	for path, input := range inputs {
		states[path] = input.state
	}
	return states
}

func imageDigest(base string, inputs map[string]exceptionInput) string {
	value, _ := json.Marshal(struct {
		Base       string                    `json:"base"`
		Exceptions map[string]ExceptionState `json:"exceptions"`
	}{base, exceptionStates(inputs)})
	sum := sha256.Sum256(value)
	return "sha256:" + hex.EncodeToString(sum[:])
}

// CheckExceptions detects changes since capture, including removal and mode changes.
func CheckExceptions(root string, expected map[string]ExceptionState) error {
	names := make([]string, 0, len(expected))
	for name := range expected {
		names = append(names, name)
	}
	sort.Strings(names)
	actual, err := readExceptions(root, names)
	if err != nil {
		return err
	}
	for _, name := range names {
		if actual[name].state != expected[name] {
			return fmt.Errorf("writable input exception changed: %s", name)
		}
	}
	return nil
}
