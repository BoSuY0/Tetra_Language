package full

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"time"

	"tetra_language/internal/strictjson"
	"tetra_language/tools/internal/verify/ledger"
	"tetra_language/tools/internal/verify/proof"
)

const anchorSchema = "tetra.verify.full-anchor.v1"

type anchorBody struct {
	Schema       string                      `json:"schema"`
	Number       uint64                      `json:"number"`
	PlanDigest   string                      `json:"plan_digest"`
	Started      time.Time                   `json:"started"`
	ToolVersions map[string]string           `json:"tool_versions"`
	Receipt      ledger.Receipt              `json:"receipt"`
	Tests        map[string]proof.AnchorTest `json:"tests"`
	Legs         []legResult                 `json:"legs"`
	Maps         string                      `json:"maps"`
	MapResults   []MapResult                 `json:"map_results,omitempty"`
	ModuleCache  string                      `json:"module_cache_digest,omitempty"`
	Toolchain    string                      `json:"toolchain_digest,omitempty"`
}

type anchorFile struct {
	Body     anchorBody `json:"body"`
	Checksum string     `json:"sha256"`
}

// Anchor is the last complete cold run and its proof-engine view.
type Anchor struct {
	Proof             proof.Anchor
	GitTree           string
	Started           time.Time
	ToolVersions      map[string]string
	Receipt           ledger.Receipt
	ModuleCacheDigest string
	ToolchainDigest   string
}

func publicAnchor(body anchorBody) Anchor {
	return Anchor{Proof: proof.Anchor{ID: strconv.FormatUint(body.Number, 10),
		Image: body.Receipt.Image, Finished: true, Cold: true, Tests: body.Tests},
		GitTree: body.Receipt.GitTree, Started: body.Started, ToolVersions: body.ToolVersions,
		Receipt: body.Receipt, ModuleCacheDigest: body.ModuleCache, ToolchainDigest: body.Toolchain}
}

// LoadAnchor checks the current inventory and rejects a corrupt, mismatched,
// or incomplete newest anchor. It does not fall back to an older run.
func LoadAnchor(root, dir string) (Anchor, error) {
	var result Anchor
	root, err := findRepositoryRoot(root)
	if err != nil {
		return result, err
	}
	if dir == "" {
		dir = filepath.Join(root, ".cache/verify/anchors")
	}
	if !filepath.IsAbs(dir) {
		return result, errors.New("anchor directory must be absolute")
	}
	inventory, raw, err := loadInventory(root)
	if err != nil {
		return result, err
	}
	if err := validatePlan(inventory); err != nil {
		return result, err
	}
	body, err := latestAnchor(dir, filepath.Join(filepath.Dir(dir), "runs"), planDigest(raw))
	if err != nil {
		return result, err
	}
	if err := verifyAnchorPlan(body, inventory); err != nil {
		return result, err
	}
	return publicAnchor(body), nil
}

func checksum(value any) (string, error) {
	data, err := json.Marshal(value)
	if err != nil {
		return "", err
	}
	hash := sha256.Sum256(data)
	return hex.EncodeToString(hash[:]), nil
}

func planDigest(raw []byte) string {
	hash := sha256.Sum256(raw)
	return hex.EncodeToString(hash[:])
}

// latestAnchor never falls back from a corrupt newest anchor to an older one.
func latestAnchor(dir, runDir, expectedPlan string) (anchorBody, error) {
	var body anchorBody
	entries, err := os.ReadDir(dir)
	if err != nil {
		return body, err
	}
	var newest uint64
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".json") {
			continue
		}
		stem := strings.TrimSuffix(entry.Name(), ".json")
		n, parseErr := strconv.ParseUint(stem, 10, 64)
		if parseErr == nil && n > newest && strconv.FormatUint(n, 10) == stem {
			newest = n
		}
	}
	if newest == 0 {
		return body, errors.New("no cold anchor")
	}
	var stored anchorFile
	path := filepath.Join(dir, fmt.Sprintf("%d.json", newest))
	limits := strictjson.Limits{MaxInputBytes: 128 << 20}
	if err := strictjson.DecodeFile(path, &stored, limits); err != nil {
		return body, fmt.Errorf("invalid cold anchor: %w", err)
	}
	actual, err := checksum(stored.Body)
	if err != nil || actual != stored.Checksum || stored.Body.Number != newest ||
		stored.Body.Schema != anchorSchema || stored.Body.PlanDigest != expectedPlan ||
		stored.Body.Started.IsZero() || stored.Body.Started != stored.Body.Receipt.Started ||
		stored.Body.Receipt.Ended.IsZero() || stored.Body.Receipt.Ended.Before(stored.Body.Started) ||
		stored.Body.Receipt.Run == "" || stored.Body.Receipt.EnvironmentDigest == "" ||
		stored.Body.ToolVersions["go"] == "" ||
		stored.Body.ToolVersions["bash"] == "" || stored.Body.ToolVersions["git"] == "" ||
		len(stored.Body.Tests) == 0 || len(stored.Body.Legs) == 0 || stored.Body.Maps == "" {
		return body, errors.New("cold anchor identity or checksum does not match")
	}
	if err := validateStoredReceipt(runDir, stored.Body.Receipt); err != nil {
		return body, fmt.Errorf("invalid cold anchor receipt: %w", err)
	}
	// An approved skip is in the receipt and the anchor, but it is never a fresh pass: it and its
	// top-level test are "skipped" here, and only "passed" anchor tests are proof sources.
	seen := make(map[string]bool, len(stored.Body.Tests))
	skipTop := map[string]bool{}
	for _, result := range stored.Body.Receipt.Results {
		if result.Status == "approved-skip" {
			skipTop[topLevelID(result.ID)] = true
		}
	}
	for _, result := range stored.Body.Receipt.Results {
		test, ok := stored.Body.Tests[result.ID]
		want := "passed"
		if result.Status == "approved-skip" || skipTop[result.ID] {
			want = "skipped"
		}
		if !ok || seen[result.ID] || result.Proof != "" || test.Proof != "" ||
			(result.Status != "passed" && result.Status != "approved-skip") ||
			(result.Status == "approved-skip" && result.Detail == "") || test.Status != want {
			return body, fmt.Errorf("cold anchor has no fresh passing result for %s", result.ID)
		}
		seen[result.ID] = true
	}
	for id, test := range stored.Body.Tests {
		if (test.Status != "passed" && test.Status != "skipped") || test.Proof != "" || !seen[id] {
			return body, fmt.Errorf("cold anchor test inventory is invalid for %s", id)
		}
	}
	if len(stored.Body.MapResults) != 0 {
		results := make(map[string]ledger.Result, len(stored.Body.Receipt.Results))
		for _, result := range stored.Body.Receipt.Results {
			results[result.ID] = result
		}
		tests, err := freshTopLevel(results)
		if err != nil {
			return body, err
		}
		live := make(map[string]bool)
		for _, leg := range stored.Body.Legs {
			if leg.Kind == "live" {
				for _, result := range leg.Tests {
					live[topLevelID(result.ID)] = true
				}
			}
		}
		var mapTests []string
		for _, id := range tests {
			if !live[id] {
				mapTests = append(mapTests, id)
			}
		}
		tests = mapTests
		maps, err := normalizeMaps(tests, stored.Body.MapResults)
		if err != nil || !reflect.DeepEqual(maps, stored.Body.MapResults) ||
			stored.Body.Maps != mapSummary(maps) {
			return body, errors.New("cold anchor map report is invalid")
		}
	}
	return stored.Body, nil
}

func validateStoredReceipt(runDir string, expected ledger.Receipt) error {
	return validateMatchingReceipt(runDir, expected, false)
}

func validateMatchingReceipt(runDir string, expected ledger.Receipt, exact bool) error {
	if !filepath.IsAbs(runDir) || expected.Run == "" || expected.Run == "." || expected.Run == ".." ||
		filepath.Base(expected.Run) != expected.Run {
		return errors.New("invalid full receipt path")
	}
	actual, err := ledger.ReadReceipt(filepath.Join(runDir, expected.Run))
	if err != nil {
		return err
	}
	if !reflect.DeepEqual(actual, expected) {
		return errors.New("durable receipt differs from the full result")
	}
	if exact {
		if actual.FullCheckEligible || actual.CheckClass != "cold-exact" || actual.Status != "passed" {
			return errors.New("invalid completed exact cold receipt")
		}
		return actual.RequireFullImage()
	}
	return actual.RequireFullCheck()
}

func verifyAnchorPlan(anchor anchorBody, inventory tierInventory) error {
	var expected []string
	mapID := ""
	for _, leg := range inventory.Legs {
		if leg.Class != "separate" && leg.Kind != "maps" {
			expected = append(expected, leg.ID)
		} else if leg.Class != "separate" && leg.Kind == "maps" {
			mapID = leg.ID
		}
	}
	covered := make(map[string]string)
	index := 0
	mapSeen := false
	for _, leg := range anchor.Legs {
		if leg.Kind == "maps" {
			if leg.ID != mapID || mapSeen || leg.Status != "passed" || leg.ExitCode != 0 ||
				len(leg.Tests) != 0 {
				return fmt.Errorf("cold anchor maps leg %s did not finish", leg.ID)
			}
			mapSeen = true
			continue
		}
		if index >= len(expected) || leg.ID != expected[index] ||
			leg.Status != "passed" || leg.ExitCode != 0 {
			return fmt.Errorf("cold anchor leg %s did not pass", leg.ID)
		}
		index++
		for _, test := range leg.Tests {
			if (test.Status != "passed" && test.Status != "approved-skip") || test.Proof != "" ||
				(test.Status == "approved-skip" && test.Detail == "") {
				return fmt.Errorf("cold anchor test %s was not a fresh pass", test.ID)
			}
			if test.Status == "approved-skip" {
				covered[test.ID] = "skipped"
			} else if covered[test.ID] == "" {
				covered[test.ID] = "passed"
			}
		}
	}
	if index != len(expected) {
		return errors.New("cold anchor does not cover every leg")
	}
	if len(covered) != len(anchor.Tests) {
		return errors.New("cold anchor per-leg tests do not match its test inventory")
	}
	for id, status := range covered {
		if status == "skipped" {
			if top := topLevelID(id); covered[top] != "" {
				covered[top] = "skipped"
			}
		}
	}
	for id, test := range anchor.Tests {
		if covered[id] != test.Status || test.Proof != "" {
			return fmt.Errorf("cold anchor test %s does not match its recorded legs", id)
		}
	}
	return nil
}

func nextAnchorNumber(dir string) (uint64, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return 0, err
	}
	var max uint64
	for _, entry := range entries {
		stem := strings.TrimSuffix(entry.Name(), ".json")
		if stem == entry.Name() {
			continue
		}
		n, err := strconv.ParseUint(stem, 10, 64)
		if err == nil && n > max && strconv.FormatUint(n, 10) == stem {
			max = n
		}
	}
	if max == ^uint64(0) {
		return 0, errors.New("cold anchor sequence exhausted")
	}
	return max + 1, nil
}

func writeAnchor(dir, runDir string, body anchorBody) error {
	if err := validateStoredReceipt(runDir, body.Receipt); err != nil {
		return err
	}
	sum, err := checksum(body)
	if err != nil {
		return err
	}
	data, err := json.MarshalIndent(anchorFile{Body: body, Checksum: sum}, "", "  ")
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".anchor-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err = tmp.Write(append(data, '\n')); err == nil {
		err = tmp.Sync()
	}
	if closeErr := tmp.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	// Link publishes atomically and refuses to overwrite an existing sequence.
	target := filepath.Join(dir, fmt.Sprintf("%d.json", body.Number))
	if err = os.Link(tmp.Name(), target); err != nil {
		return err
	}
	directory, err := os.Open(dir)
	if err != nil {
		_ = os.Remove(target)
		return err
	}
	defer directory.Close()
	if err := directory.Sync(); err != nil {
		_ = os.Remove(target)
		_ = directory.Sync()
		return err
	}
	return nil
}
