package main

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"sort"
	"strings"
	"syscall"
	"unsafe"

	"tetra_language/internal/strictjson"
)

const (
	stage0Bytes  = 54643
	stage0Path   = "src/stage0"
	stage0SHA256 = "be7f5a93b78128cb5d81e258261c3103eac251b912c1d59e77425045074d2a49"
	commandRowID = "8eeabb11f7588c37ca040db8004fe23f60ab1f4d89ba19d124277ddac5aa6cdc"
	sysOpenat2   = 437
)

type options struct {
	treeFD, manifestFD, digestFD, bindingFD, receiptFD int
	relative, expectedDigest                           string
	expectedBytes                                      int
}
type openHow struct{ Flags, Mode, Resolve uint64 }

func run(args []string) error {
	flags := flag.NewFlagSet("bind-rust-stage0", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	var o options
	flags.IntVar(&o.treeFD, "source-tree-fd", -1, "")
	flags.IntVar(&o.manifestFD, "tree-manifest-fd", -1, "")
	flags.StringVar(&o.relative, "relative-path", "", "")
	flags.IntVar(&o.expectedBytes, "expected-bytes", -1, "")
	flags.IntVar(&o.digestFD, "expected-sha256-fd", -1, "")
	flags.IntVar(&o.bindingFD, "binding-fd", -1, "")
	flags.IntVar(&o.receiptFD, "receipt-fd", -1, "")
	if err := flags.Parse(args); err != nil || flags.NArg() != 0 {
		return fmt.Errorf("NATIVE_SCHEMA_MISMATCH")
	}
	if o.treeFD != 3 || o.manifestFD != 4 || o.digestFD != 5 || o.bindingFD != 6 || o.receiptFD != 7 || o.relative != stage0Path || o.expectedBytes != stage0Bytes {
		return fail(o, nil, "NATIVE_SCHEMA_MISMATCH", errors.New("descriptor profile mismatch"))
	}
	manifestBytes, err := readBoundedFD(o.manifestFD, 64<<20)
	if err != nil {
		return fail(o, manifestBytes, "NATIVE_SCHEMA_MISMATCH", err)
	}
	var manifest map[string]json.RawMessage
	decoder := strictjson.NewDecoder(manifestBytes, strictjson.DefaultLimits())
	if err := decoder.Decode(&manifest); err != nil {
		return fail(o, manifestBytes, "NATIVE_SCHEMA_MISMATCH", err)
	}
	var sourceTreeID string
	if err := strictjson.DecodeExtensible(
		manifest["source_tree_id"],
		&sourceTreeID,
		strictjson.DefaultLimits(),
	); err != nil || !isSHA256(sourceTreeID) {
		return fail(o, manifestBytes, "NATIVE_SCHEMA_MISMATCH", errors.New("source_tree_id mismatch"))
	}
	var stageRow struct {
		Path   string `json:"path"`
		Bytes  int    `json:"bytes"`
		SHA256 string `json:"sha256"`
	}
	if err := strictjson.Decode(
		manifest["stage0_row"],
		&stageRow,
		strictjson.DefaultLimits(),
	); err != nil || stageRow.Path != stage0Path || stageRow.Bytes != stage0Bytes || !isSHA256(stageRow.SHA256) {
		return fail(o, manifestBytes, "RUST_STAGE0_MISMATCH", errors.New("stage0 manifest row mismatch"))
	}
	digestBytes, err := readBoundedFD(o.digestFD, 65)
	if err != nil || len(digestBytes) != 64 || !isSHA256(string(digestBytes)) {
		return fail(o, manifestBytes, "RUST_STAGE0_MISMATCH", errors.New("expected digest encoding mismatch"))
	}
	o.expectedDigest = string(digestBytes)
	file, err := openBeneath(o.treeFD, o.relative)
	if err != nil {
		return fail(o, manifestBytes, "RUST_STAGE0_MISMATCH", err)
	}
	defer file.Close()
	content, err := io.ReadAll(io.LimitReader(file, stage0Bytes+1))
	if err != nil || len(content) != stage0Bytes {
		return fail(o, manifestBytes, "RUST_STAGE0_MISMATCH", errors.New("stage0 byte count mismatch"))
	}
	sum := sha256.Sum256(content)
	actual := hex.EncodeToString(sum[:])
	if actual != o.expectedDigest || actual != stageRow.SHA256 {
		return fail(o, manifestBytes, "RUST_STAGE0_MISMATCH", errors.New("stage0 digest mismatch"))
	}
	// The exact positive command profile is pinned to Rust 1.97.1's selected stage0.
	if actual != stage0SHA256 {
		return fail(o, manifestBytes, "RUST_STAGE0_MISMATCH", errors.New("frozen stage0 identity mismatch"))
	}
	var sourceTree any
	if err := strictjson.DecodeUseNumber(
		manifestBytes,
		&sourceTree,
		strictjson.DefaultLimits(),
	); err != nil {
		return fail(o, manifestBytes, "NATIVE_SCHEMA_MISMATCH", err)
	}
	limits := limitProfile()
	nonclaims := nonclaimSet([]string{"NO_COMPILER_BUILD", "NO_EXTERNAL_PUBLICATION"})
	body := map[string]any{
		"schema":      "https://tetra-lang.org/schemas/release/rust-stage0-binding.v1.schema.json",
		"source_tree": sourceTree, "stage0_path": stage0Path, "stage0_bytes": stage0Bytes,
		"stage0_sha256": actual, "compiler_version": "1.96.0",
		"compiler_commit":           "ac68faa20c58cbccd01ee7208bf3b6e93a7d7f96",
		"compiler_date":             "2026-05-28",
		"compiler_manifest_sha256":  "9af50610e1d82699f78a40b985c9277ae1a2c5a0bec86ae430cfe58832038285",
		"predecessor_source_id":     "SL-RUST-1_96_0",
		"predecessor_source_sha256": "b99ce16cdf0ecfc761b585ac84d131b46733465a02f8ecd0ff2de9713c62ee09",
		"required_predecessor_kind": "SOURCE_BUILT_SAME_CELL_RUST_1_96_0",
		"limits":                    limits, "nonclaims": nonclaims,
	}
	body["binding_id"] = objectID("tetra.release.rust-stage0-binding.v1", body)
	return writeNewFD(o.bindingFD, canonical(body))
}

func openBeneath(directoryFD int, relative string) (*os.File, error) {
	path := append([]byte(relative), 0)
	how := openHow{Flags: syscall.O_RDONLY | syscall.O_CLOEXEC | syscall.O_NOFOLLOW, Resolve: 0x08 | 0x04 | 0x02}
	fd, _, errno := syscall.Syscall6(sysOpenat2, uintptr(directoryFD), uintptr(unsafe.Pointer(&path[0])), uintptr(unsafe.Pointer(&how)), unsafe.Sizeof(how), 0, 0)
	if errno != 0 {
		return nil, errno
	}
	return os.NewFile(fd, "stage0"), nil
}

func readBoundedFD(fd, limit int) ([]byte, error) {
	file := os.NewFile(uintptr(fd), fmt.Sprintf("fd-%d", fd))
	if file == nil {
		return nil, errors.New("invalid descriptor")
	}
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		return nil, err
	}
	data, err := io.ReadAll(io.LimitReader(file, int64(limit)+1))
	if err != nil {
		return nil, err
	}
	if len(data) > limit {
		return nil, errors.New("descriptor byte limit exceeded")
	}
	return data, nil
}

func writeNewFD(fd int, data []byte) error {
	file := os.NewFile(uintptr(fd), fmt.Sprintf("fd-%d", fd))
	if file == nil {
		return errors.New("invalid output descriptor")
	}
	info, err := file.Stat()
	if err != nil {
		return err
	}
	if info.Size() != 0 {
		return errors.New("output descriptor is not new")
	}
	if _, err := file.Write(data); err != nil {
		return err
	}
	return file.Sync()
}

func canonical(value any) []byte {
	data, err := json.Marshal(value)
	if err != nil {
		panic(err)
	}
	return data
}
func objectID(domain string, body map[string]any) string {
	payload := canonical(body)
	framed := make([]byte, 0, len(domain)+9+len(payload))
	framed = append(framed, domain...)
	framed = append(framed, 0)
	length := make([]byte, 8)
	binary.BigEndian.PutUint64(length, uint64(len(payload)))
	framed = append(framed, length...)
	framed = append(framed, payload...)
	sum := sha256.Sum256(framed)
	return hex.EncodeToString(sum[:])
}
func isSHA256(value string) bool {
	if len(value) != 64 {
		return false
	}
	_, err := hex.DecodeString(value)
	return err == nil && strings.ToLower(value) == value
}

func limitProfile() map[string]any {
	body := map[string]any{"schema": "https://tetra-lang.org/schemas/release/limit-profile.v1.schema.json", "profile_kind": "STAGE0_BIND_V1", "cpu_max": 1, "wall_seconds": 60, "rss_bytes": 268435456, "fd_max": 8, "pids_max": 1, "output_bytes": 1048576, "log_bytes": 65536, "instruction_cap": 0, "jobs": 1, "swap_bytes": 0}
	body["limits_id"] = objectID("tetra.release.limit-profile.v1", body)
	return body
}
func nonclaimSet(claims []string) map[string]any {
	sort.Strings(claims)
	arrayBytes := canonical(claims)
	preimage := append([]byte("tetra.release.nonclaim-set.v1.ordered-rows\x00"), make([]byte, 8)...)
	binary.BigEndian.PutUint64(preimage[len("tetra.release.nonclaim-set.v1.ordered-rows")+1:], uint64(len(arrayBytes)))
	preimage = append(preimage, arrayBytes...)
	sum := sha256.Sum256(preimage)
	body := map[string]any{"schema": "https://tetra-lang.org/schemas/release/nonclaim-set.v1.schema.json", "claim_count": len(claims), "claims": claims, "ordered_claims_sha256": hex.EncodeToString(sum[:])}
	body["nonclaim_set_id"] = objectID("tetra.release.nonclaim-set.v1", body)
	return body
}
func fail(o options, input []byte, class string, cause error) error {
	if o.receiptFD != 7 {
		return fmt.Errorf("%s: %w", class, cause)
	}
	diagnostic := canonical(map[string]any{"failure": class, "message": cause.Error()})
	diagnosticSum := sha256.Sum256(diagnostic)
	inputSum := sha256.Sum256(input)
	executable, _ := os.ReadFile("/proc/self/exe")
	producerSum := sha256.Sum256(executable)
	limits := limitProfile()
	nonclaims := nonclaimSet([]string{"NO_ACCEPTING_ARTIFACT", "NO_EXTERNAL_PUBLICATION"})
	body := map[string]any{"schema": "https://tetra-lang.org/schemas/release/failure-receipt.v1.schema.json", "decision_id": "TD-010F-A8-PRODUCT-CAPSULE-V10", "producer": "bind-rust-stage0", "producer_sha256": hex.EncodeToString(producerSum[:]), "command_row_id": commandRowID, "attempt_id": hex.EncodeToString(diagnosticSum[:]), "failure_class": class, "exit_status": 1, "input_set_id": hex.EncodeToString(inputSum[:]), "diagnostic_bytes": len(diagnostic), "diagnostic_sha256": hex.EncodeToString(diagnosticSum[:]), "publication_state": "NO_PUBLICATION", "limits": limits, "nonclaims": nonclaims}
	body["receipt_id"] = objectID("tetra.release.failure-receipt.v1", body)
	_ = writeNewFD(o.receiptFD, canonical(body))
	return fmt.Errorf("%s: %w", class, cause)
}

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
