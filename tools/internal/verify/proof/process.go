package proof

import (
	"fmt"
	"io"
	"path"
	"strings"

	"tetra_language/internal/strictjson"
)

// ProcessScan carries positive findings from the compiler's static inventory.
// Absence from this scan is not proof: it explicitly misses indirect reads.
type ProcessScan struct {
	valid       bool
	directories []string
}

func ReadProcessScan(r io.Reader) (ProcessScan, error) {
	var input struct {
		Schema  *string `json:"schema"`
		Entries *[]struct {
			Directory *string `json:"directory"`
			Class     *string `json:"class"`
		} `json:"entries"`
	}
	raw, err := io.ReadAll(r)
	if err != nil {
		return ProcessScan{}, err
	}
	if err := strictjson.DecodeExtensible(raw, &input, strictjson.UnlimitedLimits()); err != nil {
		return ProcessScan{}, err
	}
	if input.Schema == nil || *input.Schema != "tetra.test.process-behavior-scan.v1" ||
		input.Entries == nil {
		return ProcessScan{}, fmt.Errorf("invalid process scan")
	}
	scan := ProcessScan{valid: true}
	seen := map[string]bool{}
	for _, entry := range *input.Entries {
		if entry.Directory == nil || entry.Class == nil || *entry.Class != "process-behavior" {
			return ProcessScan{}, fmt.Errorf("incomplete process scan entry")
		}
		dir := *entry.Directory
		if dir == "" || dir == "." || path.IsAbs(dir) || path.Clean(dir) != dir ||
			dir == ".." || strings.HasPrefix(dir, "../") || seen[dir] {
			return ProcessScan{}, fmt.Errorf("invalid process scan directory %q", dir)
		}
		seen[dir] = true
		scan.directories = append(scan.directories, "./"+dir+"/")
	}
	return scan, nil
}

func (s ProcessScan) matches(testID string) bool {
	for _, dir := range s.directories {
		if strings.HasPrefix(testID, dir) {
			return true
		}
	}
	return false
}

// FlagsProcessBehavior is a positive finding only. False does not exclude
// indirect cache or profile reads.
func (s ProcessScan) FlagsProcessBehavior(testID string) bool {
	return s.valid && s.matches(testID)
}
