package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"tetra_language/internal/strictjson"
)

const (
	machineArtifactSchemaID   = "tetra.v1.line-length-machine-artifacts.v3"
	machineArtifactSchemaPath = "docs/contracts/release/" +
		"v1-line-length-machine-artifacts.v3.schema.json"
	machineArtifactInstancePath = "docs/contracts/release/" +
		"v1-line-length-machine-artifacts.v3.json"
	machineArtifactSchemaSHA256 = "57708c03ecd34c13e887d8506e967ff3" +
		"65b9f2c3651319ebd2c7bb14ce265e40"
	machineArtifactInstanceSHA256 = "0e6a3ce10bebb75db0283f09c168c3cc" +
		"00cc5abca3358c3ee78ce1ce0043b38a"
	machineArtifactMasterPath = "docs/plans/" +
		"2026-07-13-tetra-v1-release-state-master-roadmap.md"
	machineArtifactMaxSchemaBytes   = 65_536
	machineArtifactMaxInstanceBytes = 131_072
	machineArtifactExpectedRows     = 39
	machineArtifactMaxRows          = 64
	machineArtifactMaxFileBytes     = 67_108_864
	machineArtifactMaxPathBytes     = 512
	machineArtifactMaxComponents    = 64
	machineArtifactMaxComponent     = 128
	machineArtifactMaxVerifiers     = 4
)

var (
	machineArtifactSHA256Pattern    = regexp.MustCompile(`^[0-9a-f]{64}$`)
	machineArtifactComponentPattern = regexp.MustCompile(`^[A-Za-z0-9_.-]+$`)
	machineArtifactIDPattern        = regexp.MustCompile(`^[A-Za-z0-9._:/-]+$`)
	machineArtifactVerifierIDs      = map[string]bool{
		"AUTHORITY_MANIFEST_REPLAY":          true,
		"MATERIALIZATION_V3_SCHEMA_TEST":     true,
		"MEMORY_CORE_V2_VALIDATOR_TEST":      true,
		"MEMRT_TLS_CONTROL_GO_TEST":          true,
		"REMOTE_SEMANTIC_CONTRACT_VALIDATOR": true,
		"ROADMAP_RENDERER_CHECK":             true,
		"ROADMAP_SCHEMA_STORE_REPLAY":        true,
		"STRICT_JSON_CONTRACT_CHECK":         true,
		"STRICT_JSON_SCHEMA_CHECK":           true,
		"SURFACE_TEXT_EVIDENCE_VERIFY_DOCS":  true,
		"V1_ROADMAP_VALIDATOR":               true,
	}
)

type machineArtifactBinding struct {
	PathComponents []string `json:"path_components"`
	SHA256         string   `json:"sha256"`
}

type machineArtifactJSONRow struct {
	Bytes              uint64   `json:"bytes_u64"`
	ContentContractID  string   `json:"content_contract_id"`
	FileSHA256         string   `json:"file_sha256"`
	PathComponents     []string `json:"path_components"`
	ProducerID         string   `json:"producer_id"`
	RefreshPolicy      string   `json:"refresh_policy"`
	Role               string   `json:"role"`
	VerifierCommandIDs []string `json:"verifier_command_ids"`
}

type machineArtifactRoleCounts struct {
	HistoricalImmutable      int `json:"HISTORICAL_IMMUTABLE"`
	RendererOutput           int `json:"RENDERER_OUTPUT"`
	VersionedMachineContract int `json:"VERSIONED_MACHINE_CONTRACT"`
}

type machineArtifactInstance struct {
	ArtifactCount         int                       `json:"artifact_count_u64"`
	Artifacts             []machineArtifactJSONRow  `json:"artifacts"`
	ContractVersion       int                       `json:"contract_version_u64"`
	Generation            int                       `json:"generation_u64"`
	RoleCounts            machineArtifactRoleCounts `json:"role_counts"`
	Schema                string                    `json:"schema"`
	SchemaBinding         machineArtifactBinding    `json:"schema_binding"`
	SelectedRootSemantics string                    `json:"selected_root_semantics"`
}

type machineArtifactRow struct {
	Path               string
	FileSHA256         string
	Bytes              uint64
	Role               string
	ProducerID         string
	VerifierCommandIDs []string
	ContentContractID  string
	RefreshPolicy      string
}

type machineArtifactSnapshotRow struct {
	Path   string
	SHA256 string
	Bytes  uint64
}

type machineArtifactAuthority struct {
	rows   []machineArtifactRow
	byPath map[string]machineArtifactRow
	roles  map[string]int
}

func machineArtifactReadBounded(path string, maximum int) ([]byte, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || info.Size() < 0 || info.Size() > int64(maximum) {
		return nil, fmt.Errorf("machine-artifact metadata input identity differs: %s", path)
	}
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	raw, err := io.ReadAll(io.LimitReader(file, int64(maximum)+1))
	if err != nil {
		return nil, err
	}
	if len(raw) > maximum {
		return nil, fmt.Errorf("machine-artifact metadata input exceeds byte limit: %s", path)
	}
	return raw, nil
}

func machineArtifactDigest(raw []byte) string {
	digest := sha256.Sum256(raw)
	return hex.EncodeToString(digest[:])
}

func machineArtifactCanonicalJSON(raw []byte) ([]byte, error) {
	limits := strictjson.Limits{
		MaxInputBytes: machineArtifactMaxInstanceBytes,
		MaxDepth:      16, MaxArrayItems: 1_024, MaxObjectKeys: 4_096,
		MaxValues: 16_384, MaxStringBytes: 512,
	}
	if err := strictjson.Validate(raw, limits); err != nil {
		return nil, err
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	var value any
	if err := decoder.Decode(&value); err != nil {
		return nil, err
	}
	return json.Marshal(value)
}

func loadMachineArtifactAuthority(root string) (*machineArtifactAuthority, error) {
	schemaRaw, err := machineArtifactReadBounded(
		filepath.Join(root, filepath.FromSlash(machineArtifactSchemaPath)),
		machineArtifactMaxSchemaBytes,
	)
	if err != nil {
		return nil, fmt.Errorf("read machine-artifact schema: %w", err)
	}
	instanceRaw, err := machineArtifactReadBounded(
		filepath.Join(root, filepath.FromSlash(machineArtifactInstancePath)),
		machineArtifactMaxInstanceBytes,
	)
	if err != nil {
		return nil, fmt.Errorf("read machine-artifact instance: %w", err)
	}
	return decodeMachineArtifactAuthorityMetadata(schemaRaw, instanceRaw)
}

func decodeMachineArtifactAuthorityMetadata(
	schemaRaw []byte,
	instanceRaw []byte,
) (*machineArtifactAuthority, error) {
	if len(schemaRaw) > machineArtifactMaxSchemaBytes ||
		machineArtifactDigest(schemaRaw) != machineArtifactSchemaSHA256 {
		return nil, fmt.Errorf("machine-artifact schema digest mismatch")
	}
	if len(instanceRaw) > machineArtifactMaxInstanceBytes ||
		machineArtifactDigest(instanceRaw) != machineArtifactInstanceSHA256 {
		return nil, fmt.Errorf("machine-artifact instance digest mismatch")
	}
	canonical, err := machineArtifactCanonicalJSON(instanceRaw)
	if err != nil || !bytes.Equal(canonical, instanceRaw) {
		return nil, fmt.Errorf("machine-artifact instance is not canonical JCS")
	}
	var instance machineArtifactInstance
	if err := strictjson.Decode(instanceRaw, &instance, strictjson.Limits{
		MaxInputBytes: machineArtifactMaxInstanceBytes,
		MaxDepth:      16, MaxArrayItems: 1_024, MaxObjectKeys: 4_096,
		MaxValues: 16_384, MaxStringBytes: 512,
	}); err != nil {
		return nil, fmt.Errorf("decode machine-artifact instance: %w", err)
	}
	if instance.Schema != machineArtifactSchemaID || instance.ContractVersion != 3 ||
		instance.Generation != 3 ||
		instance.SelectedRootSemantics != "REGISTRY_DERIVED_REQUIRED_SET_V3" {
		return nil, fmt.Errorf("machine-artifact instance header mismatch")
	}
	if instance.ArtifactCount != machineArtifactExpectedRows ||
		len(instance.Artifacts) != machineArtifactExpectedRows ||
		len(instance.Artifacts) > machineArtifactMaxRows {
		return nil, fmt.Errorf("machine-artifact row count mismatch")
	}
	schemaPath, err := machineArtifactJoinPath(instance.SchemaBinding.PathComponents)
	if err != nil || schemaPath != machineArtifactSchemaPath ||
		instance.SchemaBinding.SHA256 != machineArtifactSchemaSHA256 {
		return nil, fmt.Errorf("machine-artifact schema binding mismatch")
	}
	authority := &machineArtifactAuthority{
		rows:   make([]machineArtifactRow, 0, len(instance.Artifacts)),
		byPath: make(map[string]machineArtifactRow, len(instance.Artifacts)),
		roles:  make(map[string]int, 3),
	}
	previous := ""
	for index, rawRow := range instance.Artifacts {
		row, rowErr := machineArtifactValidateRow(rawRow)
		if rowErr != nil {
			return nil, fmt.Errorf("machine-artifact row %d: %w", index, rowErr)
		}
		if row.Path <= previous {
			return nil, fmt.Errorf("machine-artifact rows are duplicate or unsorted")
		}
		previous = row.Path
		authority.rows = append(authority.rows, row)
		authority.byPath[row.Path] = row
		authority.roles[row.Role]++
	}
	if authority.roles["HISTORICAL_IMMUTABLE"] != 7 ||
		authority.roles["RENDERER_OUTPUT"] != 12 ||
		authority.roles["VERSIONED_MACHINE_CONTRACT"] != 20 ||
		instance.RoleCounts.HistoricalImmutable != 7 ||
		instance.RoleCounts.RendererOutput != 12 ||
		instance.RoleCounts.VersionedMachineContract != 20 {
		return nil, fmt.Errorf("machine-artifact role counts mismatch")
	}
	return authority, nil
}

func machineArtifactJoinPath(components []string) (string, error) {
	if len(components) < 2 || len(components) > machineArtifactMaxComponents {
		return "", fmt.Errorf("machine-artifact path component count is invalid")
	}
	for _, component := range components {
		if len(component) < 1 || len(component) > machineArtifactMaxComponent ||
			component == "." || component == ".." ||
			!machineArtifactComponentPattern.MatchString(component) {
			return "", fmt.Errorf("machine-artifact path component is invalid")
		}
	}
	path := strings.Join(components, "/")
	if len(path) > machineArtifactMaxPathBytes {
		return "", fmt.Errorf("machine-artifact path exceeds byte limit")
	}
	return path, nil
}

func machineArtifactValidateRow(raw machineArtifactJSONRow) (machineArtifactRow, error) {
	path, err := machineArtifactJoinPath(raw.PathComponents)
	if err != nil {
		return machineArtifactRow{}, err
	}
	if !(strings.HasSuffix(path, ".json") || path == machineArtifactMasterPath) ||
		!machineArtifactSHA256Pattern.MatchString(raw.FileSHA256) ||
		raw.Bytes < 1 || raw.Bytes > machineArtifactMaxFileBytes {
		return machineArtifactRow{}, fmt.Errorf("machine-artifact identity is invalid")
	}
	if len(raw.ProducerID) < 1 || len(raw.ProducerID) > 128 ||
		!machineArtifactIDPattern.MatchString(raw.ProducerID) ||
		len(raw.ContentContractID) < 1 || len(raw.ContentContractID) > 256 ||
		!machineArtifactIDPattern.MatchString(raw.ContentContractID) {
		return machineArtifactRow{}, fmt.Errorf("machine-artifact contract identity is invalid")
	}
	if len(raw.VerifierCommandIDs) < 1 ||
		len(raw.VerifierCommandIDs) > machineArtifactMaxVerifiers {
		return machineArtifactRow{}, fmt.Errorf("machine-artifact verifier count is invalid")
	}
	previousVerifier := ""
	for _, verifier := range raw.VerifierCommandIDs {
		if !machineArtifactVerifierIDs[verifier] || verifier <= previousVerifier {
			return machineArtifactRow{}, fmt.Errorf("machine-artifact verifier set is invalid")
		}
		previousVerifier = verifier
	}
	switch raw.Role {
	case "RENDERER_OUTPUT":
		if !strings.HasPrefix(raw.ProducerID, "renderer-p47") ||
			raw.RefreshPolicy != "POST_G4_REGENERATE_AND_REPIN_ONCE" {
			return machineArtifactRow{}, fmt.Errorf("renderer-output refresh binding is invalid")
		}
	case "HISTORICAL_IMMUTABLE":
		if !strings.HasPrefix(path, "docs/contracts/release/archive/") ||
			raw.RefreshPolicy != "CREATE_VERSIONED_SUCCESSOR_ON_CHANGE" {
			return machineArtifactRow{}, fmt.Errorf("historical artifact binding is invalid")
		}
	case "VERSIONED_MACHINE_CONTRACT":
		if strings.HasPrefix(path, "docs/contracts/release/archive/") ||
			path == machineArtifactMasterPath ||
			raw.RefreshPolicy != "CREATE_VERSIONED_SUCCESSOR_ON_CHANGE" {
			return machineArtifactRow{}, fmt.Errorf("versioned machine contract binding is invalid")
		}
	default:
		return machineArtifactRow{}, fmt.Errorf("machine-artifact role is invalid")
	}
	return machineArtifactRow{
		Path: path, FileSHA256: raw.FileSHA256, Bytes: raw.Bytes,
		Role: raw.Role, ProducerID: raw.ProducerID,
		VerifierCommandIDs: append([]string(nil), raw.VerifierCommandIDs...),
		ContentContractID:  raw.ContentContractID,
		RefreshPolicy:      raw.RefreshPolicy,
	}, nil
}

func (authority *machineArtifactAuthority) Count() int {
	if authority == nil {
		return 0
	}
	return len(authority.rows)
}

func (authority *machineArtifactAuthority) RoleCount(role string) int {
	if authority == nil {
		return 0
	}
	return authority.roles[role]
}

func (authority *machineArtifactAuthority) RoleCounts() map[string]int {
	result := map[string]int{}
	if authority != nil {
		for role, count := range authority.roles {
			result[role] = count
		}
	}
	return result
}

func (authority *machineArtifactAuthority) Rows() []machineArtifactRow {
	if authority == nil {
		return nil
	}
	return append([]machineArtifactRow(nil), authority.rows...)
}

func (authority *machineArtifactAuthority) IsRegisteredPath(path string) bool {
	if authority == nil {
		return false
	}
	_, ok := authority.byPath[path]
	return ok
}

func (authority *machineArtifactAuthority) Allows(
	path string,
	digest string,
	bytes uint64,
) bool {
	if authority == nil {
		return false
	}
	row, ok := authority.byPath[path]
	return ok && row.FileSHA256 == digest && row.Bytes == bytes
}

func machineArtifactSafeRoot(root string) bool {
	if root == "." {
		return true
	}
	if root == "" || strings.HasPrefix(root, "/") || strings.Contains(root, "\\") {
		return false
	}
	parts := strings.Split(root, "/")
	if len(parts) > machineArtifactMaxComponents {
		return false
	}
	for _, part := range parts {
		if part == "" || part == "." || part == ".." ||
			!machineArtifactComponentPattern.MatchString(part) {
			return false
		}
	}
	return len(root) <= machineArtifactMaxPathBytes
}

func machineArtifactWithinRoots(path string, roots []string) bool {
	for _, root := range roots {
		if root == "." || path == root || strings.HasPrefix(path, root+"/") {
			return true
		}
	}
	return false
}

func (authority *machineArtifactAuthority) VerifySnapshot(
	selectedRoots []string,
	observed []machineArtifactSnapshotRow,
) error {
	if authority == nil || len(authority.rows) != machineArtifactExpectedRows {
		return fmt.Errorf("machine-artifact authority is incomplete")
	}
	if len(selectedRoots) > 16 || len(observed) > machineArtifactMaxRows {
		return fmt.Errorf("machine-artifact snapshot bounds exceeded")
	}
	seenRoots := map[string]bool{}
	for _, root := range selectedRoots {
		if !machineArtifactSafeRoot(root) || seenRoots[root] {
			return fmt.Errorf("machine-artifact selected root is invalid: %q", root)
		}
		seenRoots[root] = true
	}
	expected := map[string]machineArtifactRow{}
	for _, row := range authority.rows {
		if machineArtifactWithinRoots(row.Path, selectedRoots) {
			expected[row.Path] = row
		}
	}
	seen := map[string]bool{}
	for _, current := range observed {
		if seen[current.Path] {
			return fmt.Errorf("machine-artifact snapshot path is duplicated: %s", current.Path)
		}
		seen[current.Path] = true
		if _, ok := expected[current.Path]; !ok {
			return fmt.Errorf("machine-artifact snapshot contains extra path: %s", current.Path)
		}
		if !authority.Allows(current.Path, current.SHA256, current.Bytes) {
			return fmt.Errorf("machine-artifact snapshot metadata differs: %s", current.Path)
		}
	}
	if len(seen) != len(expected) {
		return fmt.Errorf(
			"machine-artifact snapshot rows = %d, want %d",
			len(seen),
			len(expected),
		)
	}
	return nil
}

func (authority *machineArtifactAuthority) VerifyCurrentFiles(root string) error {
	if authority == nil || len(authority.rows) != machineArtifactExpectedRows {
		return fmt.Errorf("machine-artifact authority is incomplete")
	}
	rows := append([]machineArtifactRow(nil), authority.rows...)
	sort.Slice(rows, func(i, j int) bool { return rows[i].Path < rows[j].Path })
	for _, row := range rows {
		path := filepath.Join(root, filepath.FromSlash(row.Path))
		info, err := os.Lstat(path)
		if err != nil || !info.Mode().IsRegular() || uint64(info.Size()) != row.Bytes {
			return fmt.Errorf("machine-artifact current file identity differs: %s", row.Path)
		}
		file, err := os.Open(path)
		if err != nil {
			return err
		}
		digest := sha256.New()
		written, copyErr := io.Copy(digest, io.LimitReader(file, machineArtifactMaxFileBytes+1))
		closeErr := file.Close()
		if copyErr != nil || closeErr != nil || written != int64(row.Bytes) ||
			hex.EncodeToString(digest.Sum(nil)) != row.FileSHA256 {
			return fmt.Errorf("machine-artifact current file digest differs: %s", row.Path)
		}
	}
	return nil
}
