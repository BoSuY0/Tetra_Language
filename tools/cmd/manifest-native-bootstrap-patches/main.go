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
)

const (
	decisionID        = "TD-010F-A8-PRODUCT-CAPSULE-V3"
	patchRelativeRoot = "tools/native-bootstrap/patches/rust"
	commandRowID      = "9b7d543817c2431bf857f8b6d3d05394d25568717361c4ed75f016cb2437d309"
	schemaPrefix      = "https://tetra-lang.org/schemas/release/"
	sysOpenat2        = 437
	maxPatchBytes     = 1 << 20
)

var patchNames = []string{
	"0001-hermetic-vendor-only.patch",
	"0002-reproducible-bootstrap-paths.patch",
	"0003-causal-stage0-only.patch",
}

var semanticContracts = []string{
	"reject every dist, Cargo, Git, LLVM, and network acquisition and accept only the sealed vendored closure",
	"remap every source and build path, sort object and archive generation, and remove wall clock, hostname, random, locale, and host-path influence",
	"remove binary-stage0 acquisition and accept only sealed compiler and Cargo fds from the immediately preceding source-built stage",
}

var positiveTests = [][]string{
	{"PATCH1_APPLIES_RUST_1_97_1", "PATCH1_REJECTS_NETWORK_AND_NONVENDOR"},
	{"PATCH2_APPLIES_AFTER_PATCH1", "PATCH2_BINDS_REPRODUCIBLE_ENVIRONMENT"},
	{"PATCH3_APPLIES_AFTER_PATCH2", "PATCH3_REQUIRES_PREDECESSOR_FDS"},
}

var negativeTests = [][]string{
	{"PATCH1_REJECTS_DOWNLOAD_VARIABLE", "PATCH1_REJECTS_MISSING_VENDOR_FD"},
	{"PATCH2_REJECTS_HOST_PATH_OR_TIME_DRIFT", "PATCH2_REJECTS_PARALLEL_BUILD"},
	{"PATCH3_REJECTS_BINARY_STAGE0_PATH", "PATCH3_REJECTS_MISSING_OR_NONREGULAR_FD"},
}

type options struct {
	repositoryFD, outputFD, receiptFD, expectedCount int
	decisionID, patchRoot                            string
}

type openHow struct {
	Flags, Mode, Resolve uint64
}

func run(args []string) error {
	o, err := parseOptions(args)
	if err != nil {
		return emitFailure(o, "NATIVE_SCHEMA_MISMATCH", err)
	}
	if err := requireNewFD(o.outputFD); err != nil {
		return emitFailure(o, "NATIVE_SCHEMA_MISMATCH", err)
	}
	rows, err := readPatchRows(o.repositoryFD)
	if err != nil {
		return emitFailure(o, "RUST_PATCH_SET_MISMATCH", err)
	}
	body := map[string]any{
		"schema":              schemaPrefix + "native-patch-set.v1.schema.json",
		"decision_id":         decisionID,
		"patch_count":         len(rows),
		"patches":             rows,
		"ordered_rows_sha256": orderedDigest("tetra.release.native-patch-set.v1.ordered-rows", rows),
		"limits":              limitProfile("STATIC_ARCHITECTURE_V1", 268435456),
		"nonclaims": nonclaimSet([]string{
			"NO_SOURCE_CAPTURE", "NO_COMPILER_BUILD", "NO_BYTE_EQUALITY",
			"NO_HOST_QUALIFICATION", "NO_PRODUCT_QUALIFICATION",
			"NO_EXTERNAL_PUBLICATION", "NO_G0_BINDING",
		}),
	}
	body["patch_set_id"] = objectID("tetra.release.native-patch-set.v1", body)
	return writeNewFD(o.outputFD, canonical(body))
}

func parseOptions(args []string) (options, error) {
	flags := flag.NewFlagSet("manifest-native-bootstrap-patches", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	var o options
	flags.IntVar(&o.repositoryFD, "repository-root-fd", -1, "")
	flags.StringVar(&o.decisionID, "decision-id", "", "")
	flags.StringVar(&o.patchRoot, "patch-root", "", "")
	flags.IntVar(&o.outputFD, "output-fd", -1, "")
	flags.IntVar(&o.receiptFD, "receipt-fd", -1, "")
	flags.IntVar(&o.expectedCount, "expected-count", -1, "")
	if err := flags.Parse(args); err != nil || flags.NArg() != 0 {
		return o, errors.New("invalid argument grammar")
	}
	if o.repositoryFD != 3 || o.outputFD != 4 || o.receiptFD != 5 ||
		o.decisionID != decisionID || o.patchRoot != patchRelativeRoot || o.expectedCount != len(patchNames) {
		return o, errors.New("descriptor or authority profile mismatch")
	}
	return o, nil
}

func readPatchRows(rootFD int) ([]any, error) {
	directory, err := openBeneath(rootFD, patchRelativeRoot, syscall.O_RDONLY|syscall.O_DIRECTORY)
	if err != nil {
		return nil, err
	}
	entries, err := directory.ReadDir(-1)
	if closeErr := directory.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return nil, err
	}
	if len(entries) != len(patchNames) {
		return nil, fmt.Errorf("patch directory cardinality is %d", len(entries))
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].Name() < entries[j].Name() })
	for index, entry := range entries {
		if entry.Name() != patchNames[index] || !entry.Type().IsRegular() {
			return nil, fmt.Errorf("patch directory entry %d is not admitted", index)
		}
	}
	rows := make([]any, 0, len(patchNames))
	for ordinal, name := range patchNames {
		relative := patchRelativeRoot + "/" + name
		file, err := openBeneath(rootFD, relative, syscall.O_RDONLY)
		if err != nil {
			return nil, err
		}
		raw, readErr := io.ReadAll(io.LimitReader(file, maxPatchBytes+1))
		closeErr := file.Close()
		if readErr != nil {
			return nil, readErr
		}
		if closeErr != nil {
			return nil, closeErr
		}
		if len(raw) == 0 || len(raw) > maxPatchBytes {
			return nil, errors.New("patch byte limit mismatch")
		}
		positive := append([]string(nil), positiveTests[ordinal]...)
		negative := append([]string(nil), negativeTests[ordinal]...)
		sort.Strings(positive)
		sort.Strings(negative)
		row := map[string]any{
			"ordinal": ordinal, "path": relative, "target_stage": "RUST_BOOTSTRAP",
			"bytes": len(raw), "sha256": sha256Hex(raw),
			"semantic_contract":   semanticContracts[ordinal],
			"positive_test_count": len(positive), "positive_tests": positive,
			"negative_test_count": len(negative), "negative_tests": negative,
		}
		row["row_id"] = objectID("tetra.release.native-patch-row.v1", row)
		rows = append(rows, row)
	}
	return rows, nil
}

func openBeneath(directoryFD int, relative string, flags int) (*os.File, error) {
	if relative == "" || strings.HasPrefix(relative, "/") || strings.Contains(relative, "..") || strings.IndexByte(relative, 0) >= 0 {
		return nil, errors.New("unsafe relative path")
	}
	path := append([]byte(relative), 0)
	how := openHow{
		Flags:   uint64(flags | syscall.O_CLOEXEC | syscall.O_NOFOLLOW),
		Resolve: 0x08 | 0x04 | 0x02,
	}
	fd, _, errno := syscall.Syscall6(sysOpenat2, uintptr(directoryFD), uintptr(unsafe.Pointer(&path[0])), uintptr(unsafe.Pointer(&how)), unsafe.Sizeof(how), 0, 0)
	if errno != 0 {
		return nil, errno
	}
	return os.NewFile(fd, relative), nil
}

func requireNewFD(fd int) error {
	file := os.NewFile(uintptr(fd), fmt.Sprintf("fd-%d", fd))
	if file == nil {
		return errors.New("invalid output descriptor")
	}
	info, err := file.Stat()
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() || info.Size() != 0 {
		return errors.New("output descriptor is not a new regular file")
	}
	return nil
}

func writeNewFD(fd int, data []byte) error {
	if err := requireNewFD(fd); err != nil {
		return err
	}
	file := os.NewFile(uintptr(fd), fmt.Sprintf("fd-%d", fd))
	if _, err := file.Write(data); err != nil {
		return err
	}
	return file.Sync()
}

func emitFailure(o options, class string, cause error) error {
	if o.receiptFD != 5 {
		return fmt.Errorf("%s: %w", class, cause)
	}
	diagnostic := canonical(map[string]any{"failure": class, "message": cause.Error()})
	producer, _ := os.ReadFile("/proc/self/exe")
	body := map[string]any{
		"schema": schemaPrefix + "failure-receipt.v1.schema.json", "decision_id": decisionID,
		"producer": "manifest-native-bootstrap-patches", "producer_sha256": sha256Hex(producer),
		"command_row_id": commandRowID, "attempt_id": sha256Hex(diagnostic),
		"failure_class": class, "exit_status": 1, "input_set_id": sha256Hex(nil),
		"diagnostic_bytes": len(diagnostic), "diagnostic_sha256": sha256Hex(diagnostic),
		"publication_state": "NO_PUBLICATION",
		"limits":            limitProfile("PATCH_MANIFEST_FAILURE_V1", 1048576),
		"nonclaims":         nonclaimSet([]string{"NO_ACCEPTING_ARTIFACT", "NO_EXTERNAL_PUBLICATION"}),
	}
	body["receipt_id"] = objectID("tetra.release.failure-receipt.v1", body)
	_ = writeNewFD(o.receiptFD, canonical(body))
	return fmt.Errorf("%s: %w", class, cause)
}

func canonical(value any) []byte {
	raw, err := json.Marshal(value)
	if err != nil {
		panic(err)
	}
	return raw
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
	return sha256Hex(framed)
}

func orderedDigest(domain string, value any) string {
	payload := canonical(value)
	framed := append([]byte(domain+"\x00"), make([]byte, 8)...)
	binary.BigEndian.PutUint64(framed[len(domain)+1:], uint64(len(payload)))
	framed = append(framed, payload...)
	return sha256Hex(framed)
}

func sha256Hex(raw []byte) string {
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

func limitProfile(kind string, output int) map[string]any {
	body := map[string]any{
		"schema": schemaPrefix + "limit-profile.v1.schema.json", "profile_kind": kind,
		"cpu_max": 1, "wall_seconds": 7200, "rss_bytes": 2147483648,
		"fd_max": 64, "pids_max": 16, "output_bytes": output,
		"log_bytes": 65536, "instruction_cap": 0, "jobs": 1,
		"swap_bytes": 0,
	}
	body["limits_id"] = objectID("tetra.release.limit-profile.v1", body)
	return body
}

func nonclaimSet(claims []string) map[string]any {
	claims = append([]string(nil), claims...)
	sort.Strings(claims)
	body := map[string]any{
		"schema":      schemaPrefix + "nonclaim-set.v1.schema.json",
		"claim_count": len(claims), "claims": claims,
		"ordered_claims_sha256": orderedDigest("tetra.release.nonclaim-set.v1.ordered-rows", claims),
	}
	body["nonclaim_set_id"] = objectID("tetra.release.nonclaim-set.v1", body)
	return body
}

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
