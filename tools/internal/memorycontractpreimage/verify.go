// Package memorycontractpreimage verifies the bounded set of frozen Memory
// contract preimages used by the current architecture documents.
//
// It validates source bytes and adjacent authority comments only. It does not
// read product JSON, create authority records, or make a release decision.
package memorycontractpreimage

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"unicode/utf8"
)

const (
	DefaultMemoryLanguagePath  = "docs/architecture/memory_language_api_v1.md"
	DefaultExecutionKernelPath = "docs/architecture/execution_kernel_memrt_binding_v1.md"

	// The documents are currently far below this bound. The bound prevents the
	// verifier from becoming an unbounded input sink when used by a CLI.
	MaxDocumentBytes   = 512 << 10
	maxAuthorityBlocks = 64
)

const authorityMarker = "<!-- TETRA-AUTHORITY-DIGEST-V1"

var expectedFullProviderSymbolNames = [...]string{
	"__tetra_memory_reserve_v1",
	"__tetra_memory_commit_v1",
	"__tetra_memory_decommit_v1",
	"__tetra_memory_release_v1",
	"__tetra_memory_trim_v1",
	"__tetra_memory_footprint_v1",
	"__tetra_memory_init_v2",
	"__tetra_memory_shutdown_v2",
	"__tetra_memory_worker_attach_v2",
	"__tetra_memory_worker_detach_v2",
	"__tetra_memory_allocate_v2",
	"__tetra_memory_drop_begin_v2",
	"__tetra_memory_drop_finish_v2",
	"__tetra_memory_domain_open_v2",
	"__tetra_memory_domain_move_v2",
	"__tetra_memory_domain_close_v2",
	"__tetra_memory_trim_v2",
	"__tetra_memory_telemetry_snapshot_v2",
}

// Leaf is the small, non-sensitive result for one in-scope authority leaf.
// The verifier never stores the full preimage in the result.
type Leaf struct {
	Document       string
	Identity       string
	EntryID        string
	PayloadSHA256  string
	ComputedSHA256 string
	Line           int
}

// Report describes the verified in-scope leaves and provider symbol count.
type Report struct {
	Leaves              []Leaf
	FullProviderSymbols int
}

// ReadBoundedDocument reads one regular file without allocating beyond the
// verifier's document bound. It rejects symlinks, directories, devices and
// files whose observed or actual bytes exceed MaxDocumentBytes.
func ReadBoundedDocument(path string) ([]byte, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("%s: non-regular file is not allowed", path)
	}
	if info.Size() > int64(MaxDocumentBytes) {
		return nil, fmt.Errorf("%s: document exceeds %d-byte bound", path, MaxDocumentBytes)
	}
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	actual, err := file.Stat()
	if err != nil {
		return nil, err
	}
	if !actual.Mode().IsRegular() {
		return nil, fmt.Errorf("%s: non-regular file is not allowed", path)
	}
	raw, err := io.ReadAll(io.LimitReader(file, int64(MaxDocumentBytes)+1))
	if err != nil {
		return nil, err
	}
	if len(raw) > MaxDocumentBytes {
		return nil, fmt.Errorf("%s: document exceeds %d-byte bound", path, MaxDocumentBytes)
	}
	return raw, nil
}

type leafSpec struct {
	identity string
	entryID  string
}

type ignoredSpec struct {
	identity string
	entryID  string
}

type documentLine struct {
	start      int
	end        int
	contentEnd int
	content    []byte
}

type fence struct {
	open  int
	close int
}

type leafRecord struct {
	Leaf
	body []byte
}

var memoryLeafSpecs = []leafSpec{
	leafSpecOf(
		"tetra.memory.language.source-api.v1",
		"fdb9b839b6449de15b53353833d98da54138217a7230a8e3b89e5b7002c6321d",
	),
	leafSpecOf(
		"tetra.memory.language.physical-abi.v1",
		"976647e0018aa05b3277340805e0229ac367b24784b667ab14fa258fe68d5fd7",
	),
	leafSpecOf(
		"tetra.call-abi.linux-x64.v3",
		"150a19de7317180a266b3f0c41871b489e024172763e4c6474a3d9e7b1f71ee2",
	),
}

var executionLeafSpecs = []leafSpec{
	leafSpecOf(
		"tetra.memrt.status-abi.v2",
		"e4cc860934fc05cd465cf7a36f73fb2e423359f45eb302ef2f988cd3a9fbb290",
	),
	leafSpecOf(
		"tetra.memrt.lifecycle-binding.v1",
		"9b00e7d1c0820c371eb136864a841786e29e2f09fb68eeef72d01090fcaefd18",
	),
	leafSpecOf(
		"tetra.runtime.memory.v4",
		"a395d27df563709ddf8716c14f630b89cdb9b9a044139e4c7e40ac8bfc867a53",
	),
	leafSpecOf(
		"tetra.memory-report.v2",
		"f93f47c597851851fdfccb7249e1284133a8c1d3e4046981adb6073c12626171",
	),
	leafSpecOf(
		"tetra.memrt.ordered-provider-symbol-registry.v1",
		"27355aaf7addf7df46d4d55c05dda6efad6ab0c6d409910140de0e15108547e2",
	),
	leafSpecOf(
		"tetra.memrt.full-provider-contract.v3",
		"1745fbbf1bc58535a23b411ebbedc85e6e0a9ffe39ce7b80ce9108acea5fa948",
	),
	leafSpecOf(
		"tetra.memory.domain-binding.v1",
		"8aa2eb2a6adb0c5c13bf456b0d14f73c5660bff7aeb09f8809ef0ae6da23584f",
	),
	leafSpecOf(
		"tetra.memrt.worker-tls-control.v1",
		"fa2e08774597ffc1d2b3af7697b2a6158d3c1a5314ed96f35edce2bb60ad4b48",
	),
	leafSpecOf(
		"tetra.memrt.remote-route-layout.v1",
		"f8007ed848859d809e00cb31128388aace7dafed22b1e3edababe1448eff8fcc",
	),
	leafSpecOf(
		"tetra.memrt.typed-owner-directory-layout.v2",
		"894f2c4674965d3f28e485dd9bbb7071b49e9f1e5754c33d94ca1fc1eea02b70",
	),
	leafSpecOf(
		"tetra.memory.domain-owner-layout.v1",
		"bb4d8db5b0e4bb1293c857178eb0a29e72fbea5fbbbfb5291113f247b153946d",
	),
	leafSpecOf(
		"tetra.memrt.allocator-authority-layout.v1",
		"a87d35b021f24087ce6513ba667a78df2cb96d89a3baf48bd2a443713df358b9",
	),
	leafSpecOf(
		"tetra.memrt.process-root-layout.v2",
		"6b4c7e075ec09d5a1e66be086587ae7562c14684b9aa6f8a94636b95f87f3189",
	),
	leafSpecOf(
		"tetra.memrt.kernel-extension.symbol-contract.v1",
		"9125bb1af816ae793f5c087d89d911372167171e597c0c7ec56b249b81cde0cd",
	),
	leafSpecOf(
		"tetra.memrt.typed-owner-bind.symbol-contract.v1",
		"47e30abea7dbe4a74a7d959cef9c1af1fbfdc2faaf57c99000ec24665b974891",
	),
	leafSpecOf(
		"tetra.memrt.kernel-extension.provider-contract.v1",
		"647bb1e86eb40a8d16b0f887283adb415adc2ab08874fb303161b8bb5639f599",
	),
	leafSpecOf(
		"tetra.memrt.kernel-extension.physical-abi.v1",
		"0113135c911dc3c4f9e6d5ee781b8480bea1896a23c580c68714c06354f51fa5",
	),
	leafSpecOf(
		"tetra.memrt.typed-owner-bind.physical-abi.v1",
		"3630160b68bdc8f971601edaad85d18d829aee40b14309d1391945e70168d094",
	),
}

// These three tagged projections are deliberately outside this verifier's
// Memory contract inventory. Their authority comments remain structurally
// checked, but their security-specific identity is not a Memory prerequisite.
var ignoredExecutionLeafSpecs = []ignoredSpec{
	ignoredSpecOf(
		"tetra.security.memrt-binding.v1",
		"945d56811a2ae752e121d7ce91fea480fa23e0e3c0f8dfe96a348dadb07c9a63",
	),
	ignoredSpecOf(
		"tetra.security.kernel-memrt-combined.v1",
		"41fe5c7d3758e8d305583c05d63dcf01cae998decf28ebbd96ee262ebc4a4ecf",
	),
	ignoredSpecOf(
		"tetra.security.control-seal-evidence.v1",
		"9ab435a554bf04aa3bd6f0b160e28c9facc54fa360f13345e4b71d72990cfbd0",
	),
}

func leafSpecOf(identity, entryID string) leafSpec {
	return leafSpec{identity: identity, entryID: entryID}
}

func ignoredSpecOf(identity, entryID string) ignoredSpec {
	return ignoredSpec{identity: identity, entryID: entryID}
}

// VerifyDocuments validates the two authoritative architecture documents.
// It is pure with respect to its byte inputs.
func VerifyDocuments(memoryLanguage, executionKernel []byte) (Report, error) {
	report, _, err := verifyDocumentsWithRecords(memoryLanguage, executionKernel)
	return report, err
}

func verifyDocumentsWithRecords(
	memoryLanguage,
	executionKernel []byte,
) (Report, []leafRecord, error) {
	memoryRecords, err := verifyDocument(
		DefaultMemoryLanguagePath,
		memoryLanguage,
		memoryLeafSpecs,
		nil,
	)
	if err != nil {
		return Report{}, nil, err
	}
	executionRecords, err := verifyDocument(
		DefaultExecutionKernelPath,
		executionKernel,
		executionLeafSpecs,
		ignoredExecutionLeafSpecs,
	)
	if err != nil {
		return Report{}, nil, err
	}
	records := append(memoryRecords, executionRecords...)
	providerSymbols, err := verifyFullProviderComposition(records)
	if err != nil {
		return Report{}, nil, err
	}
	report := Report{FullProviderSymbols: providerSymbols, Leaves: make([]Leaf, 0, len(records))}
	for _, record := range records {
		report.Leaves = append(report.Leaves, record.Leaf)
	}
	return report, records, nil
}

func verifyDocument(
	label string,
	raw []byte,
	specs []leafSpec,
	ignored []ignoredSpec,
) ([]leafRecord, error) {
	if len(raw) == 0 {
		return nil, fmt.Errorf("%s: empty document", label)
	}
	if len(raw) > MaxDocumentBytes {
		return nil, fmt.Errorf("%s: document exceeds %d-byte bound", label, MaxDocumentBytes)
	}
	if !utf8.Valid(raw) {
		return nil, fmt.Errorf("%s: document is not valid UTF-8", label)
	}
	if bytes.Contains(raw, []byte{'\r'}) {
		return nil, fmt.Errorf("%s: CR byte is forbidden", label)
	}
	lines, err := splitLines(raw)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", label, err)
	}
	fences, err := collectTextFences(lines)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", label, err)
	}
	expected := make(map[string]leafSpec, len(specs))
	for _, spec := range specs {
		if _, exists := expected[spec.identity]; exists {
			return nil, fmt.Errorf("%s: verifier inventory duplicates %q", label, spec.identity)
		}
		if err := validateDigestText(spec.entryID, "inventory entry_id"); err != nil {
			return nil, fmt.Errorf("%s: %w", label, err)
		}
		expected[spec.identity] = spec
	}
	ignoredByIdentity := make(map[string]ignoredSpec, len(ignored))
	for _, spec := range ignored {
		ignoredByIdentity[spec.identity] = spec
	}
	seen := make(map[string]bool, len(specs)+len(ignored))
	records := make([]leafRecord, 0, len(specs))
	inScopeOrdinal := 0
	authorityCount := 0
	for index, line := range lines {
		if string(line.content) != authorityMarker {
			continue
		}
		authorityCount++
		if authorityCount > maxAuthorityBlocks {
			return nil, fmt.Errorf("%s:%d: authority block limit exceeded", label, index+1)
		}
		record, err := parseAuthorityRecord(label, raw, lines, fences, index)
		if err != nil {
			return nil, err
		}
		if seen[record.Identity] {
			return nil, fmt.Errorf("%s:%d: duplicate authority identity %q", label, index+1, record.Identity)
		}
		seen[record.Identity] = true
		if ignoredSpec, ok := ignoredByIdentity[record.Identity]; ok {
			if record.EntryID != ignoredSpec.entryID {
				return nil, fmt.Errorf(
					"%s:%d: stale entry_id for ignored identity %q",
					label,
					index+1,
					record.Identity,
				)
			}
			continue
		}
		spec, ok := expected[record.Identity]
		if !ok {
			return nil, fmt.Errorf(
				"%s:%d: unexpected authority identity %q",
				label,
				index+1,
				record.Identity,
			)
		}
		if inScopeOrdinal >= len(specs) || specs[inScopeOrdinal].identity != spec.identity {
			return nil, fmt.Errorf(
				"%s:%d: authority identity order differs at %q",
				label,
				index+1,
				record.Identity,
			)
		}
		if record.EntryID != spec.entryID {
			return nil, fmt.Errorf("%s:%d: stale entry_id for %q", label, index+1, record.Identity)
		}
		inScopeOrdinal++
		record.Document = label
		record.Line = index + 1
		record.Leaf.Document = label
		record.Leaf.Line = index + 1
		record.Leaf.Identity = record.Identity
		record.Leaf.EntryID = record.EntryID
		record.Leaf.PayloadSHA256 = record.PayloadSHA256
		record.Leaf.ComputedSHA256 = record.ComputedSHA256
		records = append(records, record)
	}
	if authorityCount == 0 {
		return nil, fmt.Errorf("%s: no authority blocks found", label)
	}
	if inScopeOrdinal != len(specs) {
		missing := specs[inScopeOrdinal].identity
		return nil, fmt.Errorf("%s: missing authority identity %q", label, missing)
	}
	for identity := range ignoredByIdentity {
		if !seen[identity] {
			return nil, fmt.Errorf("%s: missing ignored authority identity %q", label, identity)
		}
	}
	return records, nil
}

func parseAuthorityRecord(
	label string,
	raw []byte,
	lines []documentLine,
	fences map[int]fence,
	marker int,
) (leafRecord, error) {
	if marker+3 >= len(lines) || !bytes.HasPrefix(lines[marker+1].content, []byte("entry_id=")) {
		return leafRecord{}, fmt.Errorf("%s:%d: malformed authority header", label, marker+1)
	}
	entryID := string(lines[marker+1].content[len("entry_id="):])
	if err := validateDigestText(entryID, "entry_id"); err != nil {
		return leafRecord{}, fmt.Errorf("%s:%d: %w", label, marker+2, err)
	}
	payloadLine := string(lines[marker+2].content)
	if !strings.HasPrefix(payloadLine, "payload_sha256=") {
		return leafRecord{}, fmt.Errorf("%s:%d: malformed payload digest line", label, marker+3)
	}
	payloadSHA256 := strings.TrimPrefix(payloadLine, "payload_sha256=")
	if err := validateDigestText(payloadSHA256, "payload_sha256"); err != nil {
		return leafRecord{}, fmt.Errorf("%s:%d: %w", label, marker+3, err)
	}
	if string(lines[marker+3].content) != "-->" {
		return leafRecord{}, fmt.Errorf("%s:%d: malformed authority terminator", label, marker+4)
	}
	closeIndex := marker - 1
	if closeIndex >= 0 &&
		bytes.HasPrefix(lines[closeIndex].content, []byte("<!-- END ")) &&
		bytes.HasSuffix(lines[closeIndex].content, []byte(" -->")) {
		closeIndex--
	}
	f, ok := fences[closeIndex]
	if !ok {
		return leafRecord{}, fmt.Errorf(
			"%s:%d: authority digest is not adjacent to a text fence",
			label,
			marker+1,
		)
	}
	body := raw[lines[f.open].end:lines[f.close].start]
	identity, err := identityForBody(body)
	if err != nil {
		return leafRecord{}, fmt.Errorf("%s:%d: %w", label, marker+1, err)
	}
	computed := fmt.Sprintf("%x", sha256.Sum256(body))
	if computed != payloadSHA256 {
		return leafRecord{}, fmt.Errorf("%s:%d: stale payload_sha256 for %q", label, marker+1, identity)
	}
	record := leafRecord{
		Leaf: Leaf{
			Identity:       identity,
			EntryID:        entryID,
			PayloadSHA256:  payloadSHA256,
			ComputedSHA256: computed,
			Line:           marker + 1,
		},
		body: append([]byte(nil), body...),
	}
	return record, nil
}

func splitLines(raw []byte) ([]documentLine, error) {
	if !bytes.HasSuffix(raw, []byte{'\n'}) {
		return nil, fmt.Errorf("final LF is required")
	}
	lines := make([]documentLine, 0, bytes.Count(raw, []byte{'\n'}))
	start := 0
	for start < len(raw) {
		rel := bytes.IndexByte(raw[start:], '\n')
		if rel < 0 {
			return nil, fmt.Errorf("unterminated line")
		}
		end := start + rel + 1
		lines = append(lines, documentLine{
			start:      start,
			end:        end,
			contentEnd: end - 1,
			content:    raw[start : end-1],
		})
		start = end
	}
	return lines, nil
}

func collectTextFences(lines []documentLine) (map[int]fence, error) {
	fences := make(map[int]fence)
	open := -1
	for index, line := range lines {
		switch string(line.content) {
		case "```text":
			if open >= 0 {
				return nil, fmt.Errorf("nested text fence at line %d", index+1)
			}
			open = index
		case "```":
			if open >= 0 {
				fences[index] = fence{open: open, close: index}
				open = -1
			}
		}
	}
	if open >= 0 {
		return nil, fmt.Errorf("unterminated text fence at line %d", open+1)
	}
	return fences, nil
}

func identityForBody(body []byte) (string, error) {
	if len(body) == 0 || !bytes.HasSuffix(body, []byte{'\n'}) {
		return "", fmt.Errorf("fenced preimage must end with LF")
	}
	lineEnd := bytes.IndexByte(body, '\n')
	if lineEnd <= 0 {
		return "", fmt.Errorf("fenced preimage has no identity line")
	}
	first := string(body[:lineEnd])
	if strings.HasPrefix(first, "schema=") {
		identity := strings.TrimPrefix(first, "schema=")
		if identity == "" || strings.ContainsAny(identity, "\t\r\n ") {
			return "", fmt.Errorf("invalid schema identity %q", identity)
		}
		return identity, nil
	}
	if first == "" || strings.ContainsAny(first, "\t\r\n") {
		return "", fmt.Errorf("invalid preimage identity %q", first)
	}
	return first, nil
}

func validateDigestText(value, label string) error {
	if len(value) != sha256.Size*2 || value != strings.ToLower(value) {
		return fmt.Errorf("%s must be lowercase 64-hex", label)
	}
	if _, err := hex.DecodeString(value); err != nil {
		return fmt.Errorf("%s must be lowercase 64-hex: %w", label, err)
	}
	return nil
}

func verifyFullProviderComposition(records []leafRecord) (int, error) {
	byIdentity := make(map[string]leafRecord, len(records))
	for _, record := range records {
		byIdentity[record.Identity] = record
	}
	full, ok := byIdentity["tetra.memrt.full-provider-contract.v3"]
	if !ok {
		return 0, fmt.Errorf("full-provider composition: full-provider leaf is missing")
	}
	registry, ok := byIdentity["tetra.memrt.ordered-provider-symbol-registry.v1"]
	if !ok {
		return 0, fmt.Errorf("full-provider composition: symbol registry leaf is missing")
	}
	status, ok := byIdentity["tetra.memrt.status-abi.v2"]
	if !ok {
		return 0, fmt.Errorf("full-provider composition: status leaf is missing")
	}
	lifecycle, ok := byIdentity["tetra.memrt.lifecycle-binding.v1"]
	if !ok {
		return 0, fmt.Errorf("full-provider composition: lifecycle leaf is missing")
	}
	statusDigest, statusErr := requiredField(
		full.body,
		"status_abi_sha256",
		'=',
	)
	if statusErr != nil || statusDigest != status.PayloadSHA256 {
		if statusErr != nil {
			return 0, fmt.Errorf("full-provider composition: %w", statusErr)
		}
		return 0, fmt.Errorf("full-provider composition: status_abi_sha256 does not match status leaf")
	}
	lifecycleDigest, lifecycleErr := requiredField(
		full.body,
		"lifecycle_binding_sha256",
		'=',
	)
	if lifecycleErr != nil || lifecycleDigest != lifecycle.PayloadSHA256 {
		if lifecycleErr != nil {
			return 0, fmt.Errorf("full-provider composition: %w", lifecycleErr)
		}
		return 0, fmt.Errorf(
			"full-provider composition: lifecycle_binding_sha256 does not " +
				"match lifecycle leaf",
		)
	}
	allocator, ok := byIdentity["tetra.memrt.allocator-authority-layout.v1"]
	if !ok {
		return 0, fmt.Errorf("full-provider composition: allocator-authority leaf is missing")
	}
	allocatorDigest, allocatorErr := requiredField(
		allocator.body,
		"memory_runtime_full_provider_sha256",
		'|',
	)
	if allocatorErr != nil || allocatorDigest != full.PayloadSHA256 {
		if allocatorErr != nil {
			return 0, fmt.Errorf("full-provider composition: %w", allocatorErr)
		}
		return 0, fmt.Errorf(
			"full-provider composition: allocator-authority full-provider " +
				"reference does not match",
		)
	}
	fullSymbols, err := parseFullProviderSymbols(full.body)
	if err != nil {
		return 0, fmt.Errorf("full-provider composition: %w", err)
	}
	if err := requireDecimalField(full.body, "symbol_count", 18); err != nil {
		return 0, fmt.Errorf("full-provider composition: %w", err)
	}
	registrySymbols, err := parseRegistrySymbols(registry.body, lifecycle.PayloadSHA256)
	if err != nil {
		return 0, fmt.Errorf("full-provider composition: %w", err)
	}
	if len(fullSymbols) != 18 || len(registrySymbols) != 18 {
		return 0, fmt.Errorf(
			"full-provider composition: expected 18 symbols, got full=%d registry=%d",
			len(fullSymbols),
			len(registrySymbols),
		)
	}
	for index := range fullSymbols {
		if fullSymbols[index].name != expectedFullProviderSymbolNames[index] ||
			registrySymbols[index].name != expectedFullProviderSymbolNames[index] {
			return 0, fmt.Errorf(
				"full-provider composition: symbol %d is not the fixed provider symbol %q",
				index+1,
				expectedFullProviderSymbolNames[index],
			)
		}
		if fullSymbols[index] != registrySymbols[index] {
			return 0, fmt.Errorf(
				"full-provider composition: symbol %d differs from ordered registry",
				index+1,
			)
		}
	}
	return len(fullSymbols), nil
}

type providerSymbol struct {
	name   string
	digest string
}

func requiredField(body []byte, key string, separator byte) (string, error) {
	var value string
	found := 0
	for _, line := range strings.Split(string(body), "\n") {
		prefix := key + string(separator)
		if !strings.HasPrefix(line, prefix) {
			continue
		}
		found++
		value = strings.TrimPrefix(line, prefix)
	}
	if found != 1 {
		return "", fmt.Errorf("field %q must occur exactly once", key)
	}
	if err := validateDigestText(value, key); err != nil {
		return "", err
	}
	return value, nil
}

func parseFullProviderSymbols(body []byte) ([]providerSymbol, error) {
	var symbols []providerSymbol
	seen := make(map[string]bool)
	for _, line := range strings.Split(string(body), "\n") {
		if !strings.HasPrefix(line, "symbol=") {
			continue
		}
		value := strings.TrimPrefix(line, "symbol=")
		marker := strings.LastIndex(value, "|sha256:")
		if marker <= 0 {
			return nil, fmt.Errorf("malformed full-provider symbol line")
		}
		name := value[:marker]
		digest := value[marker+len("|sha256:"):]
		if seen[name] {
			return nil, fmt.Errorf("duplicate full-provider symbol %q", name)
		}
		if err := validateDigestText(digest, "provider symbol digest"); err != nil {
			return nil, err
		}
		seen[name] = true
		symbols = append(symbols, providerSymbol{name: name, digest: digest})
	}
	return symbols, nil
}

func parseRegistrySymbols(body []byte, lifecycleDigest string) ([]providerSymbol, error) {
	var symbols []providerSymbol
	seen := make(map[string]bool)
	for _, line := range strings.Split(string(body), "\n") {
		if !strings.HasPrefix(line, "symbol|") {
			continue
		}
		fields := strings.SplitN(line, "|", 6)
		if len(fields) != 6 ||
			fields[0] != "symbol" ||
			fields[4] == "" {
			return nil, fmt.Errorf("malformed ordered-registry symbol line")
		}
		rowOrdinal := len(symbols)
		expectedSchema := "tetra.memrt.symbol-contract.v1"
		if rowOrdinal >= 6 {
			expectedSchema = "tetra.memrt.symbol-contract.v2"
		}
		if fields[1] != expectedSchema || fields[2] != "linux-x64" || fields[3] != "__memrt" {
			return nil, fmt.Errorf(
				"ordered-registry symbol %q has unexpected fixed leading fields",
				fields[4],
			)
		}
		value := fields[5]
		marker := strings.LastIndex(value, "|sha256:")
		if marker <= 0 {
			return nil, fmt.Errorf("ordered-registry symbol %q has no trailing digest", fields[4])
		}
		name := fields[4]
		contractFields := strings.SplitN(value[:marker], "|", 3)
		if len(contractFields) != 3 {
			return nil, fmt.Errorf("ordered-registry symbol %q has malformed contract fields", name)
		}
		paramSlots, err := parseNonNegativeDecimal(contractFields[0])
		if err != nil {
			return nil, fmt.Errorf("ordered-registry symbol %q has invalid parameter slots", name)
		}
		returnSlots, err := parseNonNegativeDecimal(contractFields[1])
		if err != nil {
			return nil, fmt.Errorf("ordered-registry symbol %q has invalid return slots", name)
		}
		semantics := contractFields[2]
		if semantics == "" {
			return nil, fmt.Errorf("ordered-registry symbol %q has empty semantics", name)
		}
		if fields[1] == "tetra.memrt.symbol-contract.v2" {
			const lifecyclePrefix = "lifecycle=sha256:"
			if !strings.HasPrefix(semantics, lifecyclePrefix) {
				return nil, fmt.Errorf(
					"ordered-registry v2 symbol %q has no lifecycle digest",
					name,
				)
			}
			lifecycleValue := strings.TrimPrefix(semantics, lifecyclePrefix)
			if separator := strings.IndexByte(lifecycleValue, ';'); separator >= 0 {
				lifecycleValue = lifecycleValue[:separator]
			}
			if err := validateDigestText(lifecycleValue, "lifecycle digest"); err != nil {
				return nil, err
			}
			if lifecycleValue != lifecycleDigest {
				return nil, fmt.Errorf(
					"ordered-registry v2 symbol %q has stale lifecycle digest",
					name,
				)
			}
		}
		digest := value[marker+len("|sha256:"):]
		if seen[name] {
			return nil, fmt.Errorf("duplicate ordered-registry symbol %q", name)
		}
		if err := validateDigestText(digest, "provider symbol digest"); err != nil {
			return nil, err
		}
		expectedDigest := symbolContractDigest(
			fields[1],
			fields[2],
			fields[3],
			name,
			paramSlots,
			returnSlots,
			semantics,
		)
		if digest != expectedDigest {
			return nil, fmt.Errorf("ordered-registry symbol %q has stale contract digest", name)
		}
		seen[name] = true
		symbols = append(symbols, providerSymbol{name: name, digest: digest})
	}
	return symbols, nil
}

func symbolContractDigest(
	schema, target, module, name string,
	paramSlots, returnSlots int,
	semantics string,
) string {
	canonical := strings.Join([]string{
		"schema=" + schema,
		"target=" + target,
		"module=" + module,
		"name=" + name,
		"param_slots=" + strconv.Itoa(paramSlots),
		"return_slots=" + strconv.Itoa(returnSlots),
		"semantics=" + semantics,
		"",
	}, "\n")
	sum := sha256.Sum256([]byte(canonical))
	return hex.EncodeToString(sum[:])
}

func requireDecimalField(body []byte, key string, want int) error {
	prefix := key + "="
	value := ""
	found := 0
	for _, line := range strings.Split(string(body), "\n") {
		if !strings.HasPrefix(line, prefix) {
			continue
		}
		found++
		value = strings.TrimPrefix(line, prefix)
	}
	if found != 1 {
		return fmt.Errorf("field %q must occur exactly once", key)
	}
	parsed, err := parseNonNegativeDecimal(value)
	if err != nil || parsed != want {
		return fmt.Errorf("field %q must equal %d", key, want)
	}
	return nil
}

func parseNonNegativeDecimal(value string) (int, error) {
	if value == "" || (len(value) > 1 && value[0] == '0') {
		return 0, fmt.Errorf("non-canonical decimal")
	}
	for _, char := range value {
		if char < '0' || char > '9' {
			return 0, fmt.Errorf("non-decimal value")
		}
	}
	return strconv.Atoi(value)
}
