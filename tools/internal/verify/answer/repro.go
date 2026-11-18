package answer

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"

	"tetra_language/internal/strictjson"
	"tetra_language/tools/internal/verify/compose"
	"tetra_language/tools/internal/verify/ledger"
	"tetra_language/tools/internal/verify/slot"
)

type Reproduction struct {
	Run                 string `json:"run"`
	Test                string `json:"test"`
	Image               string `json:"image"`
	Status              string `json:"status"`
	Original            string `json:"original_log"`
	OriginalPath        string `json:"original_path,omitempty"`
	ExecutionPath       string `json:"execution_path"`
	OriginalPathMatched bool   `json:"original_path_matched"`
}

// ReproRunner runs exactly one named test on the supplied sealed image. It must
// use the shared admission guard and preserve its own log.
type ReproRunner func(context.Context, string, string, []string) (string, error)

// Repro refuses a missing retained image or a different recorded environment.
// The caller supplies the original environment; it is never persisted here.
// A changed or unknown execution path is reported and can change behavior.
func Repro(ctx context.Context, runDir, imagePath, test string, env []string,
	m slot.Manifest, run ReproRunner) (Reproduction, error) {
	var result Reproduction
	release, err := compose.Pin(imagePath)
	if err != nil {
		return result, err
	}
	defer release()
	return ReproPinned(ctx, runDir, imagePath, test, env, m, run)
}

// ReproPinned requires the caller to hold the core runner's exclusive slot
// lease. This permits reproduction at the original path without a lease gap.
func ReproPinned(ctx context.Context, runDir, imagePath, test string, env []string,
	m slot.Manifest, run ReproRunner) (Reproduction, error) {
	var result Reproduction
	r, err := ledger.ReadReceipt(runDir)
	if err != nil {
		return result, err
	}
	failed := false
	for _, item := range r.Results {
		failed = failed || (item.ID == test && item.Status == "failed")
	}
	if !failed || test == "" || run == nil {
		return result, fmt.Errorf("a recorded failing test and runner are required")
	}
	if r.EnvironmentDigest == "" || environmentDigest(env) != r.EnvironmentDigest {
		return result, fmt.Errorf("original recorded environment is unavailable or changed")
	}
	if err := compose.VerifyImage(ctx, imagePath, r, m); err != nil {
		return result, fmt.Errorf("failure image unavailable: %w", err)
	}
	originalPath, err := originalExecutionPath(filepath.Join(runDir, "ledger.jsonl"))
	if err != nil {
		return result, err
	}
	result = Reproduction{Run: r.Run, Test: test, Image: r.Image,
		Original: filepath.Join(runDir, "results.jsonl"), OriginalPath: originalPath,
		ExecutionPath: imagePath, OriginalPathMatched: originalPath != "" &&
			filepath.Clean(imagePath) == filepath.Clean(originalPath)}
	result.Status, err = run(ctx, imagePath, test, append([]string(nil), env...))
	if err != nil {
		return result, err
	}
	if result.Status != "passed" && result.Status != "failed" {
		return result, fmt.Errorf("reproduction is incomplete: %s", result.Status)
	}
	if err := slot.CheckExceptions(imagePath, r.Exceptions); err != nil {
		return result, err
	}
	return result, nil
}

func originalExecutionPath(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 4096), 1<<20)
	var captured, executed string
	for scanner.Scan() {
		var event ledger.Event
		if err := strictjson.DecodeExtensible(scanner.Bytes(), &event,
			strictjson.UnlimitedLimits()); err != nil {
			return "", err
		}
		if event.Kind == "capture_start" {
			if captured == "" {
				captured = event.Detail
			}
		} else if event.Kind == "execution_path" {
			executed = event.Detail
		}
	}
	if err := scanner.Err(); err != nil {
		return "", err
	}
	if executed != "" {
		return executed, nil
	}
	return captured, nil
}

// EnvironmentDigest uses the core runner's ordered JSON environment identity.
func EnvironmentDigest(env []string) string { return environmentDigest(env) }

func environmentDigest(env []string) string {
	ordered := append([]string(nil), env...)
	sort.Strings(ordered)
	raw, _ := json.Marshal(ordered)
	sum := sha256.Sum256(raw)
	return "sha256:" + hex.EncodeToString(sum[:])
}
