package remoteclosure

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"syscall"
	"time"
)

type GoAuthoritySummaryV1 struct {
	Schema              string            `json:"schema"`
	SchemaVersion       uint16            `json:"schema_version"`
	TargetID            string            `json:"target_id"`
	Interpreter         string            `json:"interpreter"`
	ProcessID           int               `json:"process_id"`
	SourceDigests       map[string]string `json:"source_digests"`
	OutcomeCount        int               `json:"outcome_count"`
	PositiveCount       int               `json:"positive_count"`
	SingleFaultCount    int               `json:"single_fault_count"`
	OutcomeStreamBytes  uint64            `json:"outcome_stream_bytes"`
	OutcomeStreamSHA256 string            `json:"outcome_stream_sha256"`
	ElapsedMilliseconds int64             `json:"elapsed_milliseconds"`
	MaxRSSBytes         uint64            `json:"max_rss_bytes"`
	Network             string            `json:"network"`
	Status              string            `json:"status"`
}

func RunGoAuthorityV1(rootPath string) ([]byte, GoAuthoritySummaryV1, error) {
	snapshot, err := CaptureAuthoritySetV1(rootPath, AuthorityPathsV1)
	if err != nil {
		return nil, GoAuthoritySummaryV1{}, err
	}
	defer snapshot.Close()
	return runGoSnapshotV1(snapshot, true)
}

func RunGoInheritedInterpreterV1(
	set InheritedFDSetV1,
) ([]byte, GoAuthoritySummaryV1, error) {
	snapshot, err := OpenInheritedSnapshotV1(set)
	if err != nil {
		return nil, GoAuthoritySummaryV1{}, err
	}
	defer snapshot.Close()
	return runGoSnapshotV1(snapshot, false)
}

func runGoSnapshotV1(
	snapshot *SnapshotV1,
	verifyGeneration bool,
) ([]byte, GoAuthoritySummaryV1, error) {
	started := time.Now()
	document, err := VerifyFixtureContractV1(snapshot)
	if err != nil {
		return nil, GoAuthoritySummaryV1{}, err
	}
	interpreter, err := NewInterpreterV1(snapshot, document)
	if err != nil {
		return nil, GoAuthoritySummaryV1{}, err
	}
	stream, outcomes, err := interpreter.Run()
	if err != nil {
		return nil, GoAuthoritySummaryV1{}, err
	}
	if verifyGeneration {
		if err := snapshot.VerifyGeneration(); err != nil {
			return nil, GoAuthoritySummaryV1{}, err
		}
	}
	elapsed := time.Since(started)
	if elapsed > time.Duration(FrozenLimitsV1.ElapsedPerInterpreterSecond)*time.Second {
		return nil, GoAuthoritySummaryV1{}, errors.New("P74_RESOURCE_LIMIT: interpreter elapsed time")
	}
	maxRSS, err := maxRSSBytesV1()
	if err != nil || maxRSS > FrozenLimitsV1.RSSPerInterpreterBytes {
		return nil, GoAuthoritySummaryV1{}, errors.New("P74_RESOURCE_LIMIT: interpreter RSS")
	}
	positive, negative := 0, 0
	for _, fixture := range document.Fixtures {
		if fixture.Polarity == "POSITIVE" {
			positive++
		} else {
			negative++
		}
	}
	sourceDigests := make(map[string]string, len(snapshot.order))
	for _, relative := range snapshot.order {
		digest, ok := snapshot.Digest(relative)
		if !ok {
			return nil, GoAuthoritySummaryV1{}, errors.New("P74_CAPTURE: source digest unavailable")
		}
		sourceDigests[relative] = hex.EncodeToString(digest[:])
	}
	streamDigest := sha256.Sum256(stream)
	summary := GoAuthoritySummaryV1{
		Schema: "tetra.actor.remote-go-authority.v1", SchemaVersion: 1,
		TargetID: "linux-x64", Interpreter: "go-product-independent-v1",
		ProcessID: os.Getpid(), SourceDigests: sourceDigests,
		OutcomeCount: len(outcomes), PositiveCount: positive, SingleFaultCount: negative,
		OutcomeStreamBytes:  uint64(len(stream)),
		OutcomeStreamSHA256: hex.EncodeToString(streamDigest[:]),
		ElapsedMilliseconds: elapsed.Milliseconds(), MaxRSSBytes: maxRSS,
		Network: "FORBIDDEN", Status: "PASS",
	}
	return stream, summary, nil
}

func WriteGoAuthorityResultV1(
	outDir string,
	stream []byte,
	summary GoAuthoritySummaryV1,
) error {
	if outDir == "" {
		return errors.New("P74_FRAMING: output directory is empty")
	}
	if err := os.Mkdir(outDir, 0o755); err != nil {
		return fmt.Errorf("P74_FRAMING: create output directory: %w", err)
	}
	committed := false
	defer func() {
		if !committed {
			_ = os.RemoveAll(outDir)
		}
	}()
	fail := func(err error) error {
		return fmt.Errorf("P74_FRAMING: write result: %w", err)
	}
	streamPath := filepath.Join(outDir, "outcomes.t4rsov1")
	if err := writeExclusiveFileV1(streamPath, stream); err != nil {
		return fail(err)
	}
	summaryRaw, err := json.MarshalIndent(summary, "", "  ")
	if err != nil {
		return fail(err)
	}
	summaryRaw = append(summaryRaw, '\n')
	if err := writeExclusiveFileV1(filepath.Join(outDir, "summary.json"), summaryRaw); err != nil {
		return fail(err)
	}
	committed = true
	return nil
}

func writeExclusiveFileV1(path string, raw []byte) error {
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL|syscall.O_CLOEXEC, 0o644)
	if err != nil {
		return err
	}
	ok := false
	defer func() {
		file.Close()
		if !ok {
			os.Remove(path)
		}
	}()
	written, err := file.Write(raw)
	if err != nil || written != len(raw) {
		return errors.New("short result write")
	}
	if err := file.Sync(); err != nil {
		return err
	}
	if err := file.Close(); err != nil {
		return err
	}
	ok = true
	return nil
}

func maxRSSBytesV1() (uint64, error) {
	var usage syscall.Rusage
	if err := syscall.Getrusage(syscall.RUSAGE_SELF, &usage); err != nil {
		return 0, err
	}
	if usage.Maxrss < 0 {
		return 0, errors.New("negative max RSS")
	}
	if runtime.GOOS == "linux" {
		result, ok := checkedMulU64(uint64(usage.Maxrss), 1024)
		if !ok {
			return 0, errors.New("max RSS overflow")
		}
		return result, nil
	}
	return uint64(usage.Maxrss), nil
}

func SortedSourcePathsV1(summary GoAuthoritySummaryV1) []string {
	result := make([]string, 0, len(summary.SourceDigests))
	for relative := range summary.SourceDigests {
		result = append(result, relative)
	}
	sort.Strings(result)
	return result
}
