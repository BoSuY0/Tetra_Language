//go:build linux && amd64

package command

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"tetra_language/internal/strictjson"
	"tetra_language/tools/internal/verify/testallplan"
)

func runLocalGoCGOV5(args []string, out, diagnostic io.Writer) int {
	const usage = "usage: validate-test-all-summary read-local-go-cgo-v5 --sink ABS_DIR " +
		"--index-sha256 SHA256 --plan-sha256 SHA256 --attempt ID --candidate SHA --tree SHA " +
		"--contract-sha256 SHA256 --profile PROFILE --mode MODE --target TARGET " +
		"--go-test ID --go-line-sha256 SHA256 --go-line-bytes N --cgo-stdout-sha256 SHA256"
	if len(args) == 1 && (args[0] == "--help" || args[0] == "-h") {
		fmt.Fprintln(out, usage)
		fmt.Fprintln(out,
			"Compares independently supplied labels and local bytes only. No "+
				"authenticated origin or test verdict.")
		return 0
	}
	names := []string{"sink", "index-sha256", "plan-sha256", "attempt", "candidate", "tree",
		"contract-sha256", "profile", "mode", "target", "go-test", "go-line-sha256", "go-line-bytes",
		"cgo-stdout-sha256"}
	flags := flag.NewFlagSet("read-local-go-cgo-v5", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	options := make(map[string]string, len(names))
	for _, name := range names {
		flags.Func(name, "", func(value string) error {
			if options[name] != "" || value == "" || len(value) > 4096 {
				return errors.New("expected one bounded option value")
			}
			options[name] = value
			return nil
		})
	}
	if flags.Parse(args) != nil || flags.NArg() != 0 || len(options) != len(names) {
		fmt.Fprintln(diagnostic, usage)
		return 2
	}
	binding := retainedIndexBinding{
		Identity: testallplan.Identity{CandidateSHA: options["candidate"], CandidateTree: options["tree"],
			AttemptID: options["attempt"], Profile: options["profile"], Mode: options["mode"]},
		PlanSHA256: options["plan-sha256"], ContractSHA256: options["contract-sha256"],
		Target: options["target"],
	}
	indexPin, goID, goPin, cgoPin := options["index-sha256"], options["go-test"],
		options["go-line-sha256"], options["cgo-stdout-sha256"]
	goSize, sizeErr := strconv.Atoi(options["go-line-bytes"])
	sink := options["sink"]
	if !filepath.IsAbs(sink) || filepath.Clean(sink) != sink ||
		!shadowAttemptID.MatchString(binding.AttemptID) ||
		!gitObjectID.MatchString(binding.CandidateSHA) || !gitObjectID.MatchString(
		binding.CandidateTree) ||
		len(binding.CandidateSHA) != len(binding.CandidateTree) ||
		!protectedSHA256(binding.PlanSHA256) || !protectedSHA256(binding.ContractSHA256) ||
		binding.Profile != testallplan.FullProfile || binding.Mode != "full" || binding.Target !=
		testallplan.FullPlatform ||
		!protectedSHA256(indexPin) || !protectedSHA256(goPin) || !protectedSHA256(cgoPin) ||
		!strings.HasPrefix(goID, "./") || len(goID) > 1024 ||
		sizeErr != nil || goSize < 1 || goSize > retainedOriginalLimit {
		fmt.Fprintln(diagnostic,
			"unsupported local v5 scope or invalid independent pins; protected conclusion: INCOMPLETE")
		return 2
	}
	report := map[string]any{
		"schema": "tetra.test-all.local-go-cgo-readback.v1",
		"scope":  "local-bytes-only", "status": "unavailable", "protected_conclusion": "INCOMPLETE",
		"scope_labels_authenticated": false, "go_terminal": "unavailable",
		"cgo_observation":       "unavailable",
		"cgo_children_credited": 0, "leaf_exit": "unavailable", "other_originals": "unsupported",
	}
	code := readLocalGoCGOV5(sink, indexPin, binding, goID, goPin, goSize, cgoPin, report)
	if json.NewEncoder(out).Encode(report) != nil {
		fmt.Fprintln(diagnostic,
			"local v5 readback report could not be written; protected conclusion: INCOMPLETE")
		return 2
	}
	return code
}

func readLocalGoCGOV5(sink, indexPin string, binding retainedIndexBinding,
	goID, goPin string, goSize int, cgoPin string, report map[string]any,
) int {
	owner, err := os.OpenRoot(sink)
	if err != nil {
		return 2
	}
	defer owner.Close()
	if !privateRetainedDirectory(owner) {
		return 2
	}
	root, err := openNestedDir(owner, binding.AttemptID)
	if err != nil {
		return 2
	}
	defer root.Close()
	if !privateRetainedDirectory(root) {
		return 2
	}
	indexBytes, err := readRetainedOriginal(root, retainedIndexName)
	var index retainedIndexV1
	if err != nil || providerWitnessDigest(indexBytes) != indexPin ||
		!decodeRetainedOriginal(indexBytes, &index) || index.Schema != retainedIndexV5Schema ||
		!index.validOriginalSections() || index.retainedIndexBinding != binding || index.PlanFile !=
		"plan.json" {
		return 2
	}
	planBytes, err := readRetainedOriginal(root, "plan.json")
	limits := strictjson.DefaultLimits()
	var plan testallplan.NestedPlan
	if err != nil || providerWitnessDigest(planBytes) != binding.PlanSHA256 ||
		strictjson.Decode(planBytes, &plan, limits) != nil || plan.Schema != testallplan.SchemaV3 ||
		plan.Identity != binding.Identity || plan.ContractSHA256 != binding.ContractSHA256 ||
		plan.Platform != binding.Target {
		return 2
	}
	report["index_sha256"], report["plan_sha256"] = indexPin, binding.PlanSHA256
	report["matched_scope_labels"] = struct {
		testallplan.Identity
		ContractSHA256 string `json:"contract_sha256"`
		Target         string `json:"target"`
	}{binding.Identity, binding.ContractSHA256, binding.Target}
	read := func(ref retainedOriginalRef, limit int64) ([]byte, bool) {
		if !ref.valid() || ref.Missing != "" {
			return nil, false
		}
		raw, err := readBoundedRetainedOriginal(root, ref.StoredAs, limit)
		return raw, err == nil && providerWitnessDigest(raw) == ref.SHA256
	}
	var row retainedIndexUnit
	var matches int
	for _, unit := range index.Units {
		if unit.Family == canonicalGoFamily && unit.ID == goID {
			row = unit
			matches++
		}
	}
	goMatched := false
	if matches == 1 && validRetainedNamedGo(row) && row.Action != "" && !row.Conflict &&
		row.Target == binding.Target && row.ResultMode == testallplan.ResultRun &&
		row.Disposition == testallplan.Required && row.NativeABI == nil && row.Terminal.SHA256 == goPin {
		obs, obsOK := read(index.CanonicalGo.Observation, int64(limits.MaxInputBytes))
		stream, streamOK := read(index.CanonicalGo.Stream, int64(limits.MaxInputBytes))
		if obsOK && streamOK {
			mapped, replayErr := replayRetainedGo(plan, binding.PlanSHA256, obs, stream)
			if line := mapped[goID]; replayErr == nil && len(line) == goSize {
				var event struct{ Action string }
				if strictjson.DecodeExtensible(line, &event, limits) == nil &&
					event.Action == row.Action {
					original, ok := read(row.Terminal, int64(goSize))
					goMatched = ok && bytes.Equal(line, original)
				}
			}
		}
	}
	if goMatched {
		report["go_terminal"] = map[string]any{"status": "exact_local_bytes", "test_id": goID,
			"sha256": goPin, "bytes": goSize}
	}
	cgo := *index.CGOOriginals
	var joined protectedV3JoinedOriginals
	if cgo.Stdout.SHA256 == cgoPin {
		joinRetainedCGO(plan, binding, cgo, read, &joined)
	}
	if group := joined.cgoNamedObservations; group != nil {
		observed := 0
		for _, row := range group.Rows {
			if row.Status == cgoNamedObserved {
				observed++
			}
		}
		report["cgo_observation"] = map[string]any{"status": "exact_local_group_bytes",
			"stdout_sha256": cgoPin,
			"stdout_bytes":  cgo.StdoutSize, "named_pairs_observed": observed,
			"named_pairs_unavailable": len(group.Rows) - observed}
		if goMatched && observed == len(group.Rows) {
			report["status"] = "local_bytes_matched"
			return 0
		}
	}
	return 2
}
