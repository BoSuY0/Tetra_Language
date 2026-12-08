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
	"unicode/utf8"
)

const (
	exactFixtureSchemaID   = "tetra.v1.line-length-exact-fixtures.v5"
	exactFixtureSchemaPath = "docs/contracts/release/" +
		"v1-line-length-exact-fixtures.v5.schema.json"
	exactFixtureInstancePath = "docs/contracts/release/" +
		"v1-line-length-exact-fixtures.v5.json"
	exactFixtureSchemaSHA256 = "66489de9e530d33c1255ce6c3112caa61" +
		"b6e75f1e797caf4daf51fa6485ac322"
	exactFixtureInstanceSHA256 = "338463ba91636ca7af9f087da4d7075" +
		"f3ebb8bb7f74f2e8b4244cb0f70ecf213"
	exactFixtureSchemaMaxBytes   = 65_536
	exactFixtureInstanceMaxBytes = 131_072
	exactFixtureMaxRows          = 96
	exactFixtureExpectedRows     = 95
	exactFixtureMaxPathBytes     = 256
	exactFixtureMaxComponents    = 32
	exactFixtureMaxComponent     = 128
	exactFixtureMaxConsumers     = 4
	exactFixtureMaxLine          = 8_388_608
	exactFixtureMaxVisible       = 8_388_607
)

var (
	exactFixtureSHA256Pattern     = regexp.MustCompile(`^[0-9a-f]{64}$`)
	exactFixtureComponentPattern  = regexp.MustCompile(`^[A-Za-z0-9_.-]+$`)
	exactFixtureGoSelectorPattern = regexp.MustCompile(
		`^func Test[A-Za-z0-9_]+\($`,
	)
	exactFixtureTetraModulePattern = regexp.MustCompile(
		`^module [A-Za-z0-9_.]+$`,
	)
	exactFixtureAuthoritySelectorPattern = regexp.MustCompile(
		`^// generation3CompilerPayloadManifestSHA256=[0-9a-f]{64}$`,
	)
	exactFixtureAuthorityProjectionPaths = []string{
		"docs/architecture/broker_allocator_v2.md",
		"docs/architecture/broker_launch_manager_adoption_v1.md",
		"docs/architecture/broker_worker_stack_geometry_v1.md",
		"docs/architecture/linux_x64_control_flow_security_profile_v1.md",
	}
)

type exactFixtureFileBinding struct {
	PathComponents []string `json:"path_components"`
	SHA256         string   `json:"sha256"`
}

type exactFixtureConsumer struct {
	Kind              string   `json:"kind"`
	PackageComponents []string `json:"package_components"`
	SelectorSource    string   `json:"selector_source"`
}

type exactFixtureJSONRow struct {
	FileSHA256        string                 `json:"file_sha256"`
	LineNumber        int                    `json:"line_number_u64"`
	LineSHA256        string                 `json:"line_sha256"`
	LineSHA256LF      string                 `json:"line_sha256_lf"`
	PathComponents    []string               `json:"path_components"`
	Reason            string                 `json:"reason"`
	Consumers         []exactFixtureConsumer `json:"verification_consumers"`
	VisibleCodePoints int                    `json:"visible_code_points_u64"`
}

type exactFixtureReasonCounts struct {
	AuthorityDigestSelector int `json:"AUTHORITY_DIGEST_SELECTOR"`
	AuthorityProjectionABI  int `json:"AUTHORITY_PROJECTION_ABI"`
	GoTestSelector          int `json:"GO_TEST_SELECTOR"`
	LexerLongToken          int `json:"LEXER_LONG_TOKEN_FIXTURE"`
	TetraModuleDeclaration  int `json:"TETRA_MODULE_DECLARATION_ABI"`
}

type exactFixtureInstance struct {
	ContractVersion      int                      `json:"contract_version_u64"`
	FixtureCount         int                      `json:"fixture_count_u64"`
	Fixtures             []exactFixtureJSONRow    `json:"fixtures"`
	Generation           int                      `json:"generation_u64"`
	MaxVisibleCodePoints int                      `json:"max_visible_code_points_u64"`
	ReasonCounts         exactFixtureReasonCounts `json:"reason_counts"`
	Schema               string                   `json:"schema"`
	SchemaBinding        exactFixtureFileBinding  `json:"schema_binding"`
}

type exactFixtureRow struct {
	Path              string
	FileSHA256        string
	LineNumber        int
	VisibleCodePoints int
	LineSHA256        string
	LineSHA256LF      string
	Reason            string
	Consumers         []exactFixtureConsumer
}

type exactFixtureAuthority struct {
	rows       []exactFixtureRow
	byPathLine map[string]exactFixtureRow
	reasons    map[string]int
}

func exactFixtureReadBounded(path string, maximum int) ([]byte, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("exact fixture input is not a regular file: %s", path)
	}
	if info.Size() < 0 || info.Size() > int64(maximum) {
		return nil, fmt.Errorf("exact fixture input exceeds byte limit: %s", path)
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
		return nil, fmt.Errorf("exact fixture input exceeds byte limit: %s", path)
	}
	return raw, nil
}

func exactFixtureDigest(raw []byte) string {
	digest := sha256.Sum256(raw)
	return hex.EncodeToString(digest[:])
}

func exactFixtureCanonicalJSON(raw []byte) ([]byte, error) {
	if err := strictjson.Validate(raw, strictjson.Limits{
		MaxInputBytes: exactFixtureInstanceMaxBytes,
		MaxDepth:      16, MaxArrayItems: 1_024, MaxObjectKeys: 4_096,
		MaxValues: 16_384, MaxStringBytes: 512,
	}); err != nil {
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

func loadExactFixtureAuthority(root string) (*exactFixtureAuthority, error) {
	schemaRaw, err := exactFixtureReadBounded(
		filepath.Join(root, filepath.FromSlash(exactFixtureSchemaPath)),
		exactFixtureSchemaMaxBytes,
	)
	if err != nil {
		return nil, fmt.Errorf("read exact fixture schema: %w", err)
	}
	if exactFixtureDigest(schemaRaw) != exactFixtureSchemaSHA256 {
		return nil, fmt.Errorf("exact fixture schema digest mismatch")
	}
	raw, err := exactFixtureReadBounded(
		filepath.Join(root, filepath.FromSlash(exactFixtureInstancePath)),
		exactFixtureInstanceMaxBytes,
	)
	if err != nil {
		return nil, fmt.Errorf("read exact fixture registry: %w", err)
	}
	return decodeExactFixtureAuthorityCore(
		schemaRaw,
		raw,
		func(path string) ([]byte, error) {
			return exactFixtureReadBounded(
				filepath.Join(root, filepath.FromSlash(path)),
				maxAuthorityLineInventoryFile,
			)
		},
	)
}

func decodeExactFixtureAuthority(
	root string,
	raw []byte,
) (*exactFixtureAuthority, error) {
	schemaRaw, err := exactFixtureReadBounded(
		filepath.Join(root, filepath.FromSlash(exactFixtureSchemaPath)),
		exactFixtureSchemaMaxBytes,
	)
	if err != nil {
		return nil, fmt.Errorf("read exact fixture schema: %w", err)
	}
	return decodeExactFixtureAuthorityCore(
		schemaRaw,
		raw,
		func(path string) ([]byte, error) {
			return exactFixtureReadBounded(
				filepath.Join(root, filepath.FromSlash(path)),
				maxAuthorityLineInventoryFile,
			)
		},
	)
}

func decodeExactFixtureAuthorityMetadata(
	schemaRaw []byte,
	raw []byte,
) (*exactFixtureAuthority, error) {
	return decodeExactFixtureAuthorityCore(schemaRaw, raw, nil)
}

func decodeExactFixtureAuthorityCore(
	schemaRaw []byte,
	raw []byte,
	readSource func(string) ([]byte, error),
) (*exactFixtureAuthority, error) {
	if len(schemaRaw) > exactFixtureSchemaMaxBytes ||
		exactFixtureDigest(schemaRaw) != exactFixtureSchemaSHA256 {
		return nil, fmt.Errorf("exact fixture schema digest mismatch")
	}
	if exactFixtureDigest(raw) != exactFixtureInstanceSHA256 {
		return nil, fmt.Errorf("exact fixture registry digest mismatch")
	}
	canonical, err := exactFixtureCanonicalJSON(raw)
	if err != nil {
		return nil, fmt.Errorf("strict exact fixture JSON: %w", err)
	}
	if !bytes.Equal(raw, canonical) {
		return nil, fmt.Errorf("exact fixture registry is not canonical JCS")
	}
	var instance exactFixtureInstance
	if err := strictjson.Decode(raw, &instance, strictjson.Limits{
		MaxInputBytes: exactFixtureInstanceMaxBytes,
		MaxDepth:      16, MaxArrayItems: 1_024, MaxObjectKeys: 4_096,
		MaxValues: 16_384, MaxStringBytes: 512,
	}); err != nil {
		return nil, fmt.Errorf("decode exact fixture registry: %w", err)
	}
	if instance.Schema != exactFixtureSchemaID || instance.ContractVersion != 5 ||
		instance.Generation != 1 || instance.MaxVisibleCodePoints != 100 {
		return nil, fmt.Errorf("exact fixture registry header mismatch")
	}
	if instance.FixtureCount != exactFixtureExpectedRows ||
		len(instance.Fixtures) != exactFixtureExpectedRows ||
		len(instance.Fixtures) > exactFixtureMaxRows {
		return nil, fmt.Errorf("exact fixture registry row count mismatch")
	}
	schemaPath, err := exactFixtureJoinPath(instance.SchemaBinding.PathComponents)
	if err != nil || schemaPath != exactFixtureSchemaPath ||
		instance.SchemaBinding.SHA256 != exactFixtureSchemaSHA256 {
		return nil, fmt.Errorf("exact fixture schema binding mismatch")
	}
	authority := &exactFixtureAuthority{
		rows:       make([]exactFixtureRow, 0, len(instance.Fixtures)),
		byPathLine: make(map[string]exactFixtureRow, len(instance.Fixtures)),
		reasons:    make(map[string]int, 3),
	}
	previous := ""
	for index, current := range instance.Fixtures {
		validated, err := exactFixtureValidateRow(readSource, current)
		if err != nil {
			return nil, fmt.Errorf("exact fixture row %d: %w", index, err)
		}
		key := exactFixtureKey(validated.Path, validated.LineNumber)
		if key <= previous {
			return nil, fmt.Errorf("exact fixture rows are duplicate or unsorted")
		}
		previous = key
		authority.rows = append(authority.rows, validated)
		authority.byPathLine[key] = validated
		authority.reasons[validated.Reason]++
	}
	if authority.reasons["AUTHORITY_DIGEST_SELECTOR"] != 1 ||
		authority.reasons["AUTHORITY_PROJECTION_ABI"] != 20 ||
		authority.reasons["GO_TEST_SELECTOR"] != 40 ||
		authority.reasons["LEXER_LONG_TOKEN_FIXTURE"] != 1 ||
		authority.reasons["TETRA_MODULE_DECLARATION_ABI"] != 33 ||
		instance.ReasonCounts.AuthorityDigestSelector != 1 ||
		instance.ReasonCounts.AuthorityProjectionABI != 20 ||
		instance.ReasonCounts.GoTestSelector != 40 ||
		instance.ReasonCounts.LexerLongToken != 1 ||
		instance.ReasonCounts.TetraModuleDeclaration != 33 {
		return nil, fmt.Errorf("exact fixture reason counts mismatch")
	}
	return authority, nil
}

func exactFixtureJoinPath(components []string) (string, error) {
	if len(components) < 1 || len(components) > exactFixtureMaxComponents {
		return "", fmt.Errorf("exact fixture path component count is invalid")
	}
	for _, component := range components {
		if len(component) == 0 || len(component) > exactFixtureMaxComponent ||
			component == "." || component == ".." ||
			!exactFixtureComponentPattern.MatchString(component) {
			return "", fmt.Errorf("exact fixture path component is invalid")
		}
	}
	path := strings.Join(components, "/")
	if len(path) > exactFixtureMaxPathBytes {
		return "", fmt.Errorf("exact fixture path exceeds byte limit")
	}
	return path, nil
}

func exactFixtureValidateRow(
	readSource func(string) ([]byte, error),
	current exactFixtureJSONRow,
) (exactFixtureRow, error) {
	if len(current.PathComponents) < 2 {
		return exactFixtureRow{}, fmt.Errorf("exact fixture path is not repository-relative")
	}
	path, err := exactFixtureJoinPath(current.PathComponents)
	if err != nil {
		return exactFixtureRow{}, err
	}
	if !exactFixtureSHA256Pattern.MatchString(current.FileSHA256) ||
		!exactFixtureSHA256Pattern.MatchString(current.LineSHA256) ||
		!exactFixtureSHA256Pattern.MatchString(current.LineSHA256LF) {
		return exactFixtureRow{}, fmt.Errorf("exact fixture digest is invalid")
	}
	if current.LineNumber < 1 || current.LineNumber > exactFixtureMaxLine ||
		current.VisibleCodePoints <= 100 ||
		current.VisibleCodePoints > exactFixtureMaxVisible {
		return exactFixtureRow{}, fmt.Errorf("exact fixture line bounds are invalid")
	}
	if len(current.Consumers) < 1 || len(current.Consumers) > exactFixtureMaxConsumers {
		return exactFixtureRow{}, fmt.Errorf("exact fixture consumer count is invalid")
	}
	if err := exactFixtureValidateReasonMetadata(path, current); err != nil {
		return exactFixtureRow{}, err
	}
	validated := exactFixtureRow{
		Path: path, FileSHA256: current.FileSHA256,
		LineNumber:        current.LineNumber,
		VisibleCodePoints: current.VisibleCodePoints,
		LineSHA256:        current.LineSHA256, LineSHA256LF: current.LineSHA256LF,
		Reason: current.Reason, Consumers: current.Consumers,
	}
	if readSource == nil {
		return validated, nil
	}
	raw, err := readSource(path)
	if err != nil {
		return exactFixtureRow{}, fmt.Errorf("read bound source: %w", err)
	}
	if exactFixtureDigest(raw) != current.FileSHA256 {
		return exactFixtureRow{}, fmt.Errorf("bound source file digest mismatch")
	}
	lines := bytes.Split(raw, []byte{'\n'})
	if current.LineNumber > len(lines) {
		return exactFixtureRow{}, fmt.Errorf("bound source line is absent")
	}
	line := bytes.TrimSuffix(lines[current.LineNumber-1], []byte{'\r'})
	if !utf8.Valid(line) || utf8.RuneCount(line) != current.VisibleCodePoints ||
		exactFixtureDigest(line) != current.LineSHA256 ||
		exactFixtureDigest(append(append([]byte{}, line...), '\n')) !=
			current.LineSHA256LF {
		return exactFixtureRow{}, fmt.Errorf("bound source line projection mismatch")
	}
	if err := exactFixtureValidateSource(path, line, current); err != nil {
		return exactFixtureRow{}, err
	}
	return validated, nil
}

func exactFixtureValidateReasonMetadata(
	path string,
	current exactFixtureJSONRow,
) error {
	consumer := current.Consumers[0]
	if len(current.Consumers) != 1 ||
		consumer.SelectorSource != "BOUND_SOURCE_LINE" {
		return fmt.Errorf("exact fixture consumer binding is invalid")
	}
	packagePath, err := exactFixtureJoinPath(consumer.PackageComponents)
	if err != nil {
		return fmt.Errorf("exact fixture consumer package is invalid")
	}
	switch current.Reason {
	case "AUTHORITY_DIGEST_SELECTOR":
		if path != "tools/scriptstest/release_v10/authority_block_registry_test.go" ||
			consumer.Kind != "GO_PACKAGE_TEST" ||
			packagePath != "tools/scriptstest/release_v10" {
			return fmt.Errorf("authority digest-selector fixture metadata is invalid")
		}
	case "AUTHORITY_PROJECTION_ABI":
		if !exactFixtureAuthorityProjectionPath(path) ||
			consumer.Kind != "ARCHITECTURE_AUTHORITY_REPLAY" ||
			packagePath != "docs/architecture" {
			return fmt.Errorf("authority projection fixture metadata is invalid")
		}
	case "GO_TEST_SELECTOR":
		if !strings.HasSuffix(path, "_test.go") ||
			consumer.Kind != "GO_PACKAGE_TEST" ||
			packagePath != filepath.ToSlash(filepath.Dir(path)) {
			return fmt.Errorf("Go test-selector fixture metadata is invalid")
		}
	case "TETRA_MODULE_DECLARATION_ABI":
		if !strings.HasPrefix(path, "examples/") || !strings.HasSuffix(path, ".tetra") ||
			consumer.Kind != "TETRA_COMPILER_FIXTURE" ||
			packagePath != filepath.ToSlash(filepath.Dir(path)) {
			return fmt.Errorf("Tetra module fixture metadata is invalid")
		}
	case "LEXER_LONG_TOKEN_FIXTURE":
		if path != "compiler/internal/frontend/testdata/lexer/crashers/long_line.tetra" ||
			current.LineNumber != 2 || current.VisibleCodePoints != 256 ||
			consumer.Kind != "GO_PACKAGE_TEST" || packagePath != "compiler/internal/frontend" {
			return fmt.Errorf("lexer long-token fixture metadata is invalid")
		}
	default:
		return fmt.Errorf("exact fixture reason is invalid")
	}
	return nil
}

func exactFixtureValidateSource(
	path string,
	line []byte,
	current exactFixtureJSONRow,
) error {
	switch current.Reason {
	case "AUTHORITY_DIGEST_SELECTOR":
		if !exactFixtureAuthoritySelectorPattern.Match(line) {
			return fmt.Errorf("authority digest-selector fixture syntax is invalid")
		}
	case "AUTHORITY_PROJECTION_ABI":
		if bytes.ContainsAny(line, " \t") || !bytes.ContainsRune(line, '=') {
			return fmt.Errorf("authority projection fixture syntax is invalid")
		}
	case "GO_TEST_SELECTOR":
		if !exactFixtureGoSelectorPattern.Match(line) {
			return fmt.Errorf("Go test-selector fixture syntax is invalid")
		}
	case "TETRA_MODULE_DECLARATION_ABI":
		expected := "module " + strings.TrimSuffix(
			strings.ReplaceAll(path, "/", "."),
			".tetra",
		)
		if !exactFixtureTetraModulePattern.Match(line) || string(line) != expected {
			return fmt.Errorf("Tetra module fixture syntax is invalid")
		}
	case "LEXER_LONG_TOKEN_FIXTURE":
		if !bytes.Equal(line, bytes.Repeat([]byte{'a'}, 256)) {
			return fmt.Errorf("lexer long-token fixture syntax is invalid")
		}
	default:
		return fmt.Errorf("exact fixture reason is invalid")
	}
	return nil
}

func exactFixtureAuthorityProjectionPath(path string) bool {
	for _, permitted := range exactFixtureAuthorityProjectionPaths {
		if path == permitted {
			return true
		}
	}
	return false
}

func exactFixtureKey(path string, line int) string {
	return fmt.Sprintf("%s\x00%08d", path, line)
}

func (authority *exactFixtureAuthority) Count() int {
	if authority == nil {
		return 0
	}
	return len(authority.rows)
}

func (authority *exactFixtureAuthority) ReasonCount(reason string) int {
	if authority == nil {
		return 0
	}
	return authority.reasons[reason]
}

func (authority *exactFixtureAuthority) Rows() []exactFixtureRow {
	if authority == nil {
		return nil
	}
	return append([]exactFixtureRow(nil), authority.rows...)
}

func (authority *exactFixtureAuthority) Allows(
	violation lineViolation,
	fileSHA256 string,
) bool {
	if authority == nil || violation.Max != 100 {
		return false
	}
	row, ok := authority.byPathLine[exactFixtureKey(violation.Path, violation.Line)]
	return ok && row.FileSHA256 == fileSHA256 &&
		row.VisibleCodePoints == violation.Length &&
		"sha256:"+row.LineSHA256 == violation.LineHash
}

func (authority *exactFixtureAuthority) OwnsLine(path string, line int) bool {
	if authority == nil {
		return false
	}
	_, ok := authority.byPathLine[exactFixtureKey(path, line)]
	return ok
}

func (authority *exactFixtureAuthority) FilterSnapshot(
	violations []lineViolation,
	fileSHA256 map[string]string,
	roots []string,
) ([]lineViolation, error) {
	if authority == nil || len(authority.rows) != exactFixtureExpectedRows {
		return nil, fmt.Errorf("exact fixture authority is incomplete")
	}
	required := make(map[string]struct{}, exactFixtureExpectedRows)
	for _, row := range authority.rows {
		if exactFixturePathSelected(row.Path, roots) {
			required[exactFixtureKey(row.Path, row.LineNumber)] = struct{}{}
		}
	}
	consumed := make(map[string]struct{}, len(required))
	remaining := make([]lineViolation, 0, len(violations))
	for _, violation := range violations {
		key := exactFixtureKey(violation.Path, violation.Line)
		if _, selected := required[key]; !selected {
			remaining = append(remaining, violation)
			continue
		}
		if _, duplicate := consumed[key]; duplicate {
			return nil, fmt.Errorf("exact fixture row consumed more than once: %s", key)
		}
		digest, ok := fileSHA256[violation.Path]
		if !ok || !authority.Allows(violation, digest) {
			return nil, fmt.Errorf("exact fixture violation projection mismatch: %s", key)
		}
		consumed[key] = struct{}{}
	}
	if len(consumed) != len(required) {
		missing := make([]string, 0, len(required)-len(consumed))
		for key := range required {
			if _, ok := consumed[key]; !ok {
				missing = append(missing, key)
			}
		}
		sort.Strings(missing)
		firstObserved := "none"
		if len(violations) > 0 {
			firstObserved = exactFixtureKey(
				violations[0].Path,
				violations[0].Line,
			)
		}
		return nil, fmt.Errorf(
			"exact fixture consumption count = %d, want %d; "+
				"observed = %d; first observed = %s; first missing = %s",
			len(consumed),
			len(required),
			len(violations),
			firstObserved,
			missing[0],
		)
	}
	return remaining, nil
}

func exactFixturePathSelected(path string, roots []string) bool {
	for _, root := range roots {
		if root == "." || path == root || strings.HasPrefix(path, root+"/") {
			return true
		}
	}
	return false
}

func (authority *exactFixtureAuthority) VerifyRepository(root string) error {
	if authority == nil || len(authority.rows) != exactFixtureExpectedRows {
		return fmt.Errorf("exact fixture authority is incomplete")
	}
	rows := append([]exactFixtureRow(nil), authority.rows...)
	sort.Slice(rows, func(i, j int) bool {
		return exactFixtureKey(rows[i].Path, rows[i].LineNumber) <
			exactFixtureKey(rows[j].Path, rows[j].LineNumber)
	})
	for _, row := range rows {
		raw, err := exactFixtureReadBounded(
			filepath.Join(root, filepath.FromSlash(row.Path)),
			maxAuthorityLineInventoryFile,
		)
		if err != nil || exactFixtureDigest(raw) != row.FileSHA256 {
			return fmt.Errorf("exact fixture source verification failed: %s", row.Path)
		}
	}
	return nil
}
