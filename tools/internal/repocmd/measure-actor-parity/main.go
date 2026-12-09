package command

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"tetra_language/internal/strictjson"
)

const (
	fixtureSchema    = "tetra.benchmarks.actor-parity.v1"
	fixtureProfileID = "P20_ACTOR_PARITY_FIXTURE_V1"
	fixtureScope     = "FIXTURE_EQUIVALENCE_ONLY"
	manifestBegin    = "ACTOR_PARITY_V1_BEGIN"
	manifestEnd      = "ACTOR_PARITY_V1_END"
	parameterDomain  = "tetra.actor-parity.parameters.v1\x00"
	protocolDomain   = "tetra.actor-parity.protocol.v1\x00"
	outputPrefix     = "TETRA_ACTOR_PARITY_V1"
)

var requiredLanguageIDs = []string{"c", "rust", "tetra"}
var requiredWorkloadIDs = []string{"compute", "local_actor", "tls_loopback"}

type fixtureProfileDocument struct {
	Schema                 string            `json:"schema"`
	ProfileID              string            `json:"profile_id"`
	ClaimScope             string            `json:"claim_scope"`
	SourceManifestProtocol string            `json:"source_manifest_protocol"`
	Languages              []languageFixture `json:"languages"`
	Socket                 parameterBinding  `json:"socket"`
	Workloads              []workloadFixture `json:"workloads"`
	OutputProtocol         outputProtocol    `json:"output_protocol"`
	NonClaims              []string          `json:"non_claims"`
}

type fixtureProfile = fixtureProfileDocument

type languageFixture struct {
	ID           string           `json:"id"`
	Source       string           `json:"source"`
	SourceSHA256 string           `json:"source_sha256"`
	Compiler     parameterBinding `json:"compiler"`
	Library      parameterBinding `json:"library"`
}

type parameterBinding struct {
	ID         string         `json:"id"`
	Parameters []parameterRow `json:"parameters"`
	SHA256     string         `json:"sha256"`
}

type parameterRow struct {
	Key   string `json:"key"`
	Value string `json:"value"`
}

type workloadFixture struct {
	ID               string           `json:"id"`
	AlgorithmID      string           `json:"algorithm_id"`
	InputSHA256      string           `json:"input_sha256"`
	Parameters       []parameterRow   `json:"parameters"`
	ParametersSHA256 string           `json:"parameters_sha256"`
	ProtocolSHA256   string           `json:"protocol_sha256"`
	Output           normalizedOutput `json:"output"`
}

type normalizedOutput struct {
	ChecksumValue    uint64 `json:"checksum_value"`
	ChecksumSHA256   string `json:"checksum_sha256"`
	TranscriptValue  uint64 `json:"transcript_value"`
	TranscriptSHA256 string `json:"transcript_sha256"`
	EventCount       uint64 `json:"event_count"`
}

type outputProtocol struct {
	Prefix        string   `json:"prefix"`
	Encoding      string   `json:"encoding"`
	LineEnding    string   `json:"line_ending"`
	FieldOrder    []string `json:"field_order"`
	WorkloadOrder []string `json:"workload_order"`
}

type sourceManifest struct {
	WorkloadID       string
	AlgorithmID      string
	InputSHA256      string
	ProtocolSHA256   string
	ChecksumSHA256   string
	TranscriptSHA256 string
	EventCount       uint64
}

type measuredRun struct {
	Language         string `json:"language"`
	ChecksumSHA256   string `json:"checksum_sha256"`
	TranscriptSHA256 string `json:"transcript_sha256"`
	EventCount       uint64 `json:"event_count"`
	ElapsedNS        uint64 `json:"elapsed_ns"`
}

type pairedBlock struct {
	Order []string      `json:"order"`
	Runs  []measuredRun `json:"runs"`
}

type sourceReceipt struct {
	Language string `json:"language"`
	Path     string `json:"path"`
	SHA256   string `json:"sha256"`
}

type verificationReceipt struct {
	Schema        string          `json:"schema"`
	ProfileID     string          `json:"profile_id"`
	ProfileSHA256 string          `json:"profile_sha256"`
	Sources       []sourceReceipt `json:"sources"`
	Outputs       []string        `json:"normalized_outputs"`
	NonClaims     []string        `json:"non_claims"`
}

func main() {
	root := flag.String("root", ".", "repository root")
	profilePath := flag.String("profile", "", "actor parity fixture profile")
	verifyOnly := flag.Bool("verify-only", false, "validate without writing output")
	out := flag.String("out", "", "fixture verification receipt")
	flag.Parse()
	if flag.NArg() != 0 || *profilePath == "" || (*verifyOnly == (*out != "")) {
		fmt.Fprintln(os.Stderr, "required: --profile FILE and exactly one of --verify-only or --out FILE")
		os.Exit(2)
	}
	if err := run(*root, *profilePath, *verifyOnly, *out); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(root, profilePath string, verifyOnly bool, out string) error {
	root, err := filepath.Abs(root)
	if err != nil {
		return err
	}
	profilePath, err = absoluteFrom(root, profilePath)
	if err != nil {
		return err
	}
	profile, err := loadFixtureProfile(root, profilePath)
	if err != nil {
		return err
	}
	if err := validateFixtureProfile(root, profile); err != nil {
		return err
	}
	if verifyOnly {
		return nil
	}
	return writeVerificationReceipt(root, profilePath, out, profile)
}

func loadFixtureProfile(root, path string) (fixtureProfile, error) {
	absolute, err := absoluteFrom(root, path)
	if err != nil {
		return fixtureProfile{}, err
	}
	if !inside(root, absolute) {
		return fixtureProfile{}, errors.New("fixture profile must be inside the repository")
	}
	raw, err := os.ReadFile(absolute)
	if err != nil {
		return fixtureProfile{}, err
	}
	var profile fixtureProfile
	if err := strictjson.Decode(raw, &profile, strictjson.DefaultLimits()); err != nil {
		return fixtureProfile{}, fmt.Errorf("fixture profile JSON: %w", err)
	}
	return profile, nil
}

func validateFixtureProfile(root string, profile fixtureProfile) error {
	if profile.Schema != fixtureSchema || profile.ProfileID != fixtureProfileID ||
		profile.ClaimScope != fixtureScope ||
		profile.SourceManifestProtocol != "ACTOR_PARITY_V1_COMMENT_BLOCKS" {
		return errors.New("fixture profile identity mismatch")
	}
	if err := validateOutputProtocol(profile.OutputProtocol); err != nil {
		return err
	}
	if err := validateParameterBinding(profile.Socket); err != nil {
		return fmt.Errorf("socket %w", err)
	}
	if err := validateSocketBinding(profile.Socket); err != nil {
		return err
	}
	if len(profile.Workloads) != len(requiredWorkloadIDs) {
		return errors.New("fixture workload set is incomplete")
	}
	for index := range profile.Workloads {
		if profile.Workloads[index].ID != requiredWorkloadIDs[index] {
			return errors.New("fixture workload order mismatch")
		}
		if err := validateWorkload(profile.Workloads[index]); err != nil {
			return fmt.Errorf("workload %s: %w", profile.Workloads[index].ID, err)
		}
		if err := validateWorkloadSemantics(profile.Workloads[index]); err != nil {
			return fmt.Errorf("workload %s: %w", profile.Workloads[index].ID, err)
		}
	}
	if len(profile.Languages) != len(requiredLanguageIDs) {
		return errors.New("fixture language set is incomplete")
	}
	for index := range profile.Languages {
		language := profile.Languages[index]
		if language.ID != requiredLanguageIDs[index] {
			return errors.New("fixture language order mismatch")
		}
		if err := validateLanguage(root, language, profile.Workloads); err != nil {
			return fmt.Errorf("language %s: %w", language.ID, err)
		}
	}
	if !equalStrings(profile.NonClaims, []string{
		"Fixture equivalence is not a performance verdict.",
		"The Actor fixture is a capacity and ordering model, not a live Actor runtime claim.",
		"The TLS fixture is a transcript model, not a live TLS implementation claim.",
		"No general C, Rust, or Tetra performance claim is made.",
	}) {
		return errors.New("fixture non-claim set mismatch")
	}
	return nil
}

func validateOutputProtocol(protocol outputProtocol) error {
	if protocol.Prefix != outputPrefix || protocol.Encoding != "UTF-8" ||
		protocol.LineEnding != "LF" ||
		!equalStrings(protocol.FieldOrder, []string{
			"workload", "checksum_sha256", "transcript_sha256", "events",
		}) || !equalStrings(protocol.WorkloadOrder, requiredWorkloadIDs) {
		return errors.New("normalized output protocol mismatch")
	}
	return nil
}

func validateWorkload(workload workloadFixture) error {
	if workload.AlgorithmID == "" || !validSHA256(workload.InputSHA256) ||
		!validSHA256(workload.ProtocolSHA256) {
		return errors.New("identity or digest is invalid")
	}
	binding := parameterBinding{
		ID: workload.ID, Parameters: workload.Parameters, SHA256: workload.ParametersSHA256,
	}
	if err := validateParameterBinding(binding); err != nil {
		return err
	}
	protocol := protocolDomain + workload.ID + "\x00" + workload.AlgorithmID +
		"\x00" + workload.ParametersSHA256
	if sha256Text(protocol) != workload.ProtocolSHA256 {
		return errors.New("protocol digest mismatch")
	}
	if sha256Text(strconv.FormatUint(workload.Output.ChecksumValue, 10)) !=
		workload.Output.ChecksumSHA256 ||
		sha256Text(strconv.FormatUint(workload.Output.TranscriptValue, 10)) !=
			workload.Output.TranscriptSHA256 {
		return errors.New("normalized output digest mismatch")
	}
	if err := validateWorkloadEventCount(workload); err != nil {
		return err
	}
	return nil
}

func validateWorkloadSemantics(workload workloadFixture) error {
	wantAlgorithm := map[string]string{
		"compute":      "BOUNDED_MODULAR_DIGEST_CHAIN_V1",
		"local_actor":  "BOUNDED_ACTOR_PING_PONG_MODEL_V1",
		"tls_loopback": "TLS13_MTLS_LOOPBACK_TRANSCRIPT_MODEL_V1",
	}[workload.ID]
	wantParameters := map[string]map[string]string{
		"compute": {
			"block_bytes": "64", "blocks": "4096",
			"digest":          "SHA256_OF_DECIMAL_RESULT_V1",
			"input_generator": "I37_PLUS_116_MOD_256_V1",
		},
		"local_actor": {
			"checksum_scope": "FULL_RUN_INCLUDING_WARMUP_V1", "endpoint_count": "2",
			"mailbox_capacity": "256", "measured_round_trips": "1000000",
			"ordering": "PING_PONG_SEQUENCE_V1", "payload_bytes": "64",
			"warmup_round_trips": "100000",
		},
		"tls_loopback": {
			"alpn": "tetra-actor-parity/1", "cipher_suite": "TLS_AES_128_GCM_SHA256",
			"client_auth": "REQUIRED", "connections": "4096", "payload_bytes": "32",
			"records_per_connection": "256", "server_auth": "REQUIRED",
			"session_resumption": "DISABLED", "tls_version": "1.3",
		},
	}[workload.ID]
	if workload.AlgorithmID != wantAlgorithm ||
		!equalStringMap(parameterMap(workload.Parameters), wantParameters) {
		return errors.New("semantic parameters do not match the frozen fixture")
	}
	return nil
}

func validateWorkloadEventCount(workload workloadFixture) error {
	parameters := parameterMap(workload.Parameters)
	var expected uint64
	var err error
	switch workload.ID {
	case "compute":
		expected, err = parsePositive(parameters["blocks"])
	case "local_actor":
		expected, err = parsePositive(parameters["measured_round_trips"])
	case "tls_loopback":
		connections, parseErr := parsePositive(parameters["connections"])
		if parseErr != nil {
			return parseErr
		}
		records, parseErr := parsePositive(parameters["records_per_connection"])
		if parseErr != nil || records > ^uint64(0)/connections {
			return errors.New("TLS event count parameters are invalid")
		}
		expected = connections * records
	default:
		return errors.New("unknown workload")
	}
	if err != nil || expected != workload.Output.EventCount {
		return errors.New("workload event count mismatch")
	}
	return nil
}

func validateLanguage(
	root string,
	language languageFixture,
	workloads []workloadFixture,
) error {
	if err := validateParameterBinding(language.Compiler); err != nil {
		return fmt.Errorf("compiler %w", err)
	}
	if err := validateParameterBinding(language.Library); err != nil {
		return fmt.Errorf("library %w", err)
	}
	if err := validateSemanticModelLibrary(language.Library); err != nil {
		return err
	}
	expectedPath := map[string]string{
		"c":     "benchmarks/actor_parity/c/actor_parity.c",
		"rust":  "benchmarks/actor_parity/rust/src/main.rs",
		"tetra": "benchmarks/actor_parity/tetra/main.tetra",
	}[language.ID]
	if language.Source != expectedPath || !validSHA256(language.SourceSHA256) {
		return errors.New("source binding mismatch")
	}
	path, err := absoluteFrom(root, language.Source)
	if err != nil || !inside(root, path) {
		return errors.New("source path escapes the repository")
	}
	info, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() || info.Mode()&os.ModeSymlink != 0 {
		return errors.New("source is not a regular non-symlink file")
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if sha256Bytes(raw) != language.SourceSHA256 {
		return errors.New("source digest mismatch")
	}
	if err := rejectLocalBenchmarkTier1Reuse(raw); err != nil {
		return err
	}
	manifests, err := parseSourceManifests(raw)
	if err != nil {
		return err
	}
	if len(manifests) != len(workloads) {
		return errors.New("source manifest workload count mismatch")
	}
	for index := range workloads {
		if !manifestMatches(manifests[index], workloads[index]) {
			return fmt.Errorf("source manifest mismatch for %s", workloads[index].ID)
		}
	}
	return nil
}

func validateSemanticModelLibrary(binding parameterBinding) error {
	want := map[string]string{
		"actor":  "BOUNDED_ACTOR_PING_PONG_MODEL_V1",
		"digest": "SHA256_OF_DECIMAL_RESULT_V1",
		"tls":    "TLS13_MTLS_LOOPBACK_TRANSCRIPT_MODEL_V1",
		"usage":  "TEST_ONLY_NO_RUNTIME_LIBRARY_CLAIM",
	}
	if binding.ID != "ACTOR_PARITY_SEMANTIC_MODEL_LIBRARY_V1" ||
		!equalStringMap(parameterMap(binding.Parameters), want) {
		return errors.New("fixture library binding makes an unsupported runtime claim")
	}
	return nil
}

func validateParameterBinding(binding parameterBinding) error {
	if binding.ID == "" || len(binding.Parameters) == 0 || !validSHA256(binding.SHA256) {
		return errors.New("parameter binding identity is invalid")
	}
	previous := ""
	for _, row := range binding.Parameters {
		if row.Key == "" || row.Value == "" || row.Key <= previous ||
			strings.ContainsAny(row.Key+row.Value, "\x00\r\n") {
			return errors.New("parameter rows are not nonempty, unique, and sorted")
		}
		previous = row.Key
	}
	if parameterBindingDigest(binding.ID, binding.Parameters) != binding.SHA256 {
		return errors.New("parameter digest mismatch")
	}
	return nil
}

func validateSocketBinding(binding parameterBinding) error {
	want := map[string]string{
		"address": "::1", "backlog": "256", "family": "AF_INET6",
		"nodelay": "true", "protocol": "IPPROTO_TCP", "read_timeout_ms": "5000",
		"reuse_address": "false", "socket_type": "SOCK_STREAM",
		"write_timeout_ms": "5000",
	}
	if binding.ID != "LOOPBACK_SOCKET_V1" ||
		!equalStringMap(parameterMap(binding.Parameters), want) {
		return errors.New("socket parameter contract mismatch")
	}
	return nil
}

func parseSourceManifests(raw []byte) ([]sourceManifest, error) {
	scanner := bufio.NewScanner(bytes.NewReader(raw))
	scanner.Buffer(make([]byte, 4096), 1<<20)
	var manifests []sourceManifest
	fields := map[string]string(nil)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		line = strings.TrimSpace(strings.TrimPrefix(line, "//"))
		switch line {
		case manifestBegin:
			if fields != nil {
				return nil, errors.New("nested source manifest")
			}
			fields = map[string]string{}
		case manifestEnd:
			if fields == nil {
				return nil, errors.New("source manifest end without begin")
			}
			manifest, err := decodeSourceManifest(fields)
			if err != nil {
				return nil, err
			}
			manifests = append(manifests, manifest)
			fields = nil
		default:
			if fields == nil {
				continue
			}
			key, value, ok := strings.Cut(line, "=")
			if !ok || key == "" || value == "" || fields[key] != "" {
				return nil, errors.New("source manifest field is malformed or duplicated")
			}
			fields[key] = value
		}
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}
	if fields != nil {
		return nil, errors.New("unterminated source manifest")
	}
	return manifests, nil
}

func decodeSourceManifest(fields map[string]string) (sourceManifest, error) {
	wantKeys := []string{
		"algorithm_id", "checksum_sha256", "event_count", "input_sha256",
		"protocol_sha256", "transcript_sha256", "workload_id",
	}
	keys := make([]string, 0, len(fields))
	for key := range fields {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	if !equalStrings(keys, wantKeys) {
		return sourceManifest{}, errors.New("source manifest field set mismatch")
	}
	events, err := parsePositive(fields["event_count"])
	if err != nil {
		return sourceManifest{}, err
	}
	return sourceManifest{
		WorkloadID: fields["workload_id"], AlgorithmID: fields["algorithm_id"],
		InputSHA256: fields["input_sha256"], ProtocolSHA256: fields["protocol_sha256"],
		ChecksumSHA256:   fields["checksum_sha256"],
		TranscriptSHA256: fields["transcript_sha256"], EventCount: events,
	}, nil
}

func manifestMatches(manifest sourceManifest, workload workloadFixture) bool {
	return manifest.WorkloadID == workload.ID &&
		manifest.AlgorithmID == workload.AlgorithmID &&
		manifest.InputSHA256 == workload.InputSHA256 &&
		manifest.ProtocolSHA256 == workload.ProtocolSHA256 &&
		manifest.ChecksumSHA256 == workload.Output.ChecksumSHA256 &&
		manifest.TranscriptSHA256 == workload.Output.TranscriptSHA256 &&
		manifest.EventCount == workload.Output.EventCount
}

func rejectLocalBenchmarkTier1Reuse(raw []byte) error {
	text := string(raw)
	for _, pattern := range []string{
		"i < 400000", "0..400000", "i % 7", "i % 2 == 0) ? 41 : 42",
	} {
		if strings.Contains(text, pattern) {
			return errors.New("local-benchmark-tier1 arithmetic loop reuse detected")
		}
	}
	return nil
}

func validatePairedBlock(block pairedBlock) error {
	if len(block.Order) != len(requiredLanguageIDs) ||
		len(block.Runs) != len(requiredLanguageIDs) {
		return errors.New("paired block must contain all three languages")
	}
	seen := map[string]bool{}
	var checksum, transcript string
	var events uint64
	for index, language := range block.Order {
		if !contains(requiredLanguageIDs, language) || seen[language] ||
			block.Runs[index].Language != language {
			return errors.New("paired block order mismatch")
		}
		seen[language] = true
		run := block.Runs[index]
		if !validSHA256(run.ChecksumSHA256) || !validSHA256(run.TranscriptSHA256) ||
			run.EventCount == 0 || run.ElapsedNS == 0 {
			return errors.New("paired block run is incomplete")
		}
		if index == 0 {
			checksum, transcript, events =
				run.ChecksumSHA256, run.TranscriptSHA256, run.EventCount
		} else if run.ChecksumSHA256 != checksum || run.TranscriptSHA256 != transcript ||
			run.EventCount != events {
			return errors.New("paired block semantic parity mismatch")
		}
	}
	return nil
}

func nearestRank(values []uint64, numerator, denominator uint64) (uint64, error) {
	if len(values) == 0 || numerator == 0 || denominator == 0 ||
		numerator > denominator || uint64(len(values)) > ^uint64(0)/numerator {
		return 0, errors.New("nearest-rank input is invalid")
	}
	ordered := append([]uint64(nil), values...)
	sort.Slice(ordered, func(i, j int) bool { return ordered[i] < ordered[j] })
	rank := (uint64(len(ordered))*numerator + denominator - 1) / denominator
	return ordered[rank-1], nil
}

func writeVerificationReceipt(
	root, profilePath, out string,
	profile fixtureProfile,
) error {
	profileRaw, err := os.ReadFile(profilePath)
	if err != nil {
		return err
	}
	receipt := verificationReceipt{
		Schema:    "tetra.benchmarks.actor-parity.fixture-verification.v1",
		ProfileID: profile.ProfileID, ProfileSHA256: sha256Bytes(profileRaw),
		NonClaims: append([]string(nil), profile.NonClaims...),
	}
	for _, language := range profile.Languages {
		receipt.Sources = append(receipt.Sources, sourceReceipt{
			Language: language.ID, Path: language.Source, SHA256: language.SourceSHA256,
		})
	}
	for _, workload := range profile.Workloads {
		receipt.Outputs = append(receipt.Outputs, normalizedLine(workload))
	}
	raw, err := json.MarshalIndent(receipt, "", "  ")
	if err != nil {
		return err
	}
	raw = append(raw, '\n')
	out, err = absoluteFrom(root, out)
	if err != nil {
		return err
	}
	return writeExclusive(out, raw)
}

func normalizedLine(workload workloadFixture) string {
	return fmt.Sprintf(
		"%s workload=%s checksum_sha256=%s transcript_sha256=%s events=%d",
		outputPrefix, workload.ID, workload.Output.ChecksumSHA256,
		workload.Output.TranscriptSHA256, workload.Output.EventCount,
	)
}

func parameterBindingDigest(id string, rows []parameterRow) string {
	hash := sha256.New()
	_, _ = io.WriteString(hash, parameterDomain)
	_, _ = io.WriteString(hash, id)
	_, _ = hash.Write([]byte{0})
	for _, row := range rows {
		_, _ = io.WriteString(hash, row.Key)
		_, _ = hash.Write([]byte{0})
		_, _ = io.WriteString(hash, row.Value)
		_, _ = hash.Write([]byte{0})
	}
	return hex.EncodeToString(hash.Sum(nil))
}

func parameterMap(rows []parameterRow) map[string]string {
	result := make(map[string]string, len(rows))
	for _, row := range rows {
		result[row.Key] = row.Value
	}
	return result
}

func parsePositive(value string) (uint64, error) {
	parsed, err := strconv.ParseUint(value, 10, 64)
	if err != nil || parsed == 0 {
		return 0, errors.New("positive integer parameter is invalid")
	}
	return parsed, nil
}

func sha256Text(value string) string {
	return sha256Bytes([]byte(value))
}

func sha256Bytes(value []byte) string {
	digest := sha256.Sum256(value)
	return hex.EncodeToString(digest[:])
}

func validSHA256(value string) bool {
	decoded, err := hex.DecodeString(value)
	return err == nil && len(decoded) == sha256.Size && value == strings.ToLower(value)
}

func equalStrings(left, right []string) bool {
	if len(left) != len(right) {
		return false
	}
	for index := range left {
		if left[index] != right[index] {
			return false
		}
	}
	return true
}

func equalStringMap(left, right map[string]string) bool {
	if len(left) != len(right) {
		return false
	}
	for key, value := range left {
		if right[key] != value {
			return false
		}
	}
	return true
}

func contains(values []string, value string) bool {
	for _, candidate := range values {
		if candidate == value {
			return true
		}
	}
	return false
}

func absoluteFrom(root, path string) (string, error) {
	if !filepath.IsAbs(path) {
		path = filepath.Join(root, path)
	}
	return filepath.Abs(path)
}

func inside(root, path string) bool {
	relative, err := filepath.Rel(root, path)
	return err == nil && relative != ".." &&
		!strings.HasPrefix(relative, ".."+string(filepath.Separator)) &&
		!filepath.IsAbs(relative)
}

func writeExclusive(path string, raw []byte) error {
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	defer file.Close()
	if _, err := file.Write(raw); err != nil {
		return err
	}
	return file.Sync()
}

// Main runs this tool with the selected command arguments.
func Main() { main() }
