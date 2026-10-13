package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"runtime/debug"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"tetra_language/internal/strictjson"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"
)

const (
	authorityLineBindingSchema     = "tetra.v1.authority-line-length-bindings.v1"
	authorityLineBindingSchemaPath = "docs/contracts/release/" +
		"v1-authority-line-length-bindings.v1.schema.json"
	authorityLineBindingInstancePath = "docs/contracts/release/" +
		"v1-authority-line-length-bindings.v1.json"
	authorityLineBindingRegistryPath = "docs/contracts/release/" +
		"v1-authority-block-registry.v1.json"
	authorityLineBindingSchemaSHA256 = "d87afadcc47ab8d57ee2f61c4bf52159" +
		"bb5e1f317a97ed1d05aa3de84deea9e7"
	authorityLinePublicationLockPath = ".workflow/" +
		"tetra-v1-roadmap-ultra-rearchitecture/.authority-publication.v1.lock"
	authorityLinePublicationLockBytes     = "tetra.authority-publication-lock.v1\n"
	authorityLineNormalizationProfile     = "tetra.unicode.restricted-npss.ucd13.v1"
	authorityLineNormalizationDomain      = "TETRA-AUTHORITY-DOCUMENT-REPERTOIRE-V1"
	authorityLineNormalizationVersion     = "UCD-13.0.0"
	authorityLineNormalizationRangeSHA256 = "191bc5a3694bb6173cd3617bbfd4650a" +
		"1160299aab2f908c382b58f77dce1d5b"
	authorityLineNormalizationFramedSHA256 = "765e6a5abb625f98b3922d206246ca74" +
		"54a78ea123d00c8cc1c99a959fb3317f"
	authorityLineCanonicalRole         = "CANONICAL_PREIMAGE_ROW"
	authorityLineGraphRole             = "SECURITY_GRAPH_PROJECTION_ROW"
	authorityLineBindingRole           = "SECURITY_DEPENDENCY_BINDING_ROW"
	maxAuthorityLineMetadataBytes      = 262_144
	maxAuthorityLineInstanceBytes      = 4_194_304
	maxAuthorityLineDocumentBytes      = 8_388_608
	maxAuthorityLineDocuments          = 64
	maxAuthorityLineBindings           = 2_048
	maxAuthorityLineRegistryRows       = 256
	maxAuthorityLineCapturedBytes      = 67_108_864
	maxAuthorityLineNumber             = 8_388_608
	maxAuthorityLineVisible            = 8_388_607
	maxAuthorityLineSelectorLines      = 4
	maxAuthorityLineSelectorBytes      = 160
	maxAuthorityLineIJSONInteger       = uint64(9_007_199_254_740_991)
	maxAuthorityLineTransactionFiles   = 8_192
	maxAuthorityLineTransactionBytes   = 268_435_456
	maxAuthorityLineInventoryFiles     = maxAuthorityLineTransactionFiles
	maxAuthorityLineInventoryBytes     = maxAuthorityLineTransactionBytes
	maxAuthorityLineInventoryFile      = 67_108_864
	maxAuthorityLineStreamChunkBytes   = 65_536
	maxAuthorityLinePhysicalLineBytes  = 10_485_760
	maxAuthorityLineRetainedViolations = 262_144
	maxAuthorityLineInventoryPath      = 512
	maxAuthorityLinePathComponents     = 64
	maxAuthorityLineDirectoryRows      = 32_768
	maxAuthorityLineDirectoryEntries   = maxAuthorityLineDirectoryRows +
		maxAuthorityLineInventoryFiles
	maxAuthorityLineDirectoryPathBytes     = 16_777_216
	authorityLineTransactionManifestDomain = "TETRA-AUTHORITY-TRANSACTION-V2\x00"
	authorityLineNormalizationRanges       = 682
	authorityLineNormalizationScalars      = 143_414
	authorityLineNormalizationRangeBytes   = 5_456
	authorityLineNormalizationFramedBytes  = 5_514
	authorityLineMaxNonstarters            = 30
	authorityLineGoModPath                 = "tools/go.mod"
	authorityLineGoSumPath                 = "tools/go.sum"
	authorityLineGoModBytes                = 1_455
	authorityLineGoSumBytes                = 11_061
	authorityLineGoModSHA256               = "3c7e1ae9a830d1c5e1b9e0418ad417e1" +
		"ae8d5398d32cf8de9153b01c124ed2fe"
	authorityLineGoSumSHA256 = "8adc321847da97bf6af186cfdd2ba0ad7" +
		"9c5b4643d3940af7f20766db0bff769"
)

var (
	authorityLineTestDuringCapture      func(string)
	authorityLineTestAfterScan          func()
	authorityLineTestBetweenFinalPasses func()
	authorityLineTestAtVerdict          func()
	authorityLineReadBuildInfo          = debug.ReadBuildInfo
)

type authorityLineFileIdentity struct {
	Dev, Ino, Mode, Nlink, Size, UID, GID, MtimeSec, MtimeNsec, CtimeSec, CtimeNsec uint64
}

type authorityLineCapture struct {
	Path          string
	AncestorPaths []string
	Directories   []authorityLineDirectoryRow
	Raw           []byte
	SHA256        string
	Identity      authorityLineFileIdentity
	Role          string
}

type authorityLineInventoryRow struct {
	Path          string
	AncestorPaths []string
	Directories   []authorityLineDirectoryRow
	Identity      authorityLineFileIdentity
	SHA256        string
	Bytes         uint64
	Role          string
}

type authorityLineInventory struct {
	Rows          []authorityLineInventoryRow
	Directories   []authorityLineDirectoryRow
	Violations    []lineViolation
	ManualIgnores int
}

type authorityLineDirectoryRow struct {
	Path     string
	Identity authorityLineFileIdentity
}

type authorityLineRepositoryReader struct {
	rootFD       int
	rootIdentity authorityLineFileIdentity
}

type authorityLineLeaseStage uint8

const (
	authorityLineLeaseNone authorityLineLeaseStage = iota
	authorityLineLeaseToken
	authorityLineLeaseRoot
)

func advanceAuthorityLineLease(
	current, requested authorityLineLeaseStage,
) (authorityLineLeaseStage, error) {
	if current == authorityLineLeaseNone && requested == authorityLineLeaseToken {
		return authorityLineLeaseToken, nil
	}
	if current == authorityLineLeaseToken && requested == authorityLineLeaseRoot {
		return authorityLineLeaseRoot, nil
	}
	return current, fmt.Errorf("AUTHORITY_LOCK_ORDER_VIOLATION")
}

type authorityLineNormalizationRange struct {
	Start rune
	End   rune
}

type authorityLineNormalization struct {
	Ranges []authorityLineNormalizationRange
}

type authorityLineFileBinding struct {
	Path   string `json:"path"`
	SHA256 string `json:"sha256"`
}

type authorityLineBindingDocument struct {
	Path           string `json:"path"`
	DocumentSHA256 string `json:"document_sha256"`
	DocumentBytes  int    `json:"document_bytes"`
	LineCount      int    `json:"line_count"`
	BindingCount   int    `json:"binding_count"`
}

type authorityLineBinding struct {
	Path                   string   `json:"path"`
	DocumentSHA256         string   `json:"document_sha256"`
	AuthorityEntryIDSHA256 string   `json:"authority_entry_id_sha256"`
	SelectorLines          []string `json:"selector_lines"`
	LineNumber             int      `json:"line_number"`
	VisibleCodePoints      int      `json:"visible_code_points"`
	LineSHA256LF           string   `json:"line_sha256_lf"`
	ContentRole            string   `json:"content_role"`
}

type authorityLineBindingInstance struct {
	Schema                   string                         `json:"schema"`
	ContractVersion          int                            `json:"contract_version"`
	RegistryGeneration       int                            `json:"registry_generation"`
	AuthorityRegistryBinding authorityLineFileBinding       `json:"authority_registry_binding"`
	SchemaBinding            authorityLineFileBinding       `json:"schema_binding"`
	MaxVisibleCodePoints     int                            `json:"max_visible_code_points"`
	DocumentCount            int                            `json:"document_count"`
	BindingCount             int                            `json:"binding_count"`
	Documents                []authorityLineBindingDocument `json:"documents"`
	Bindings                 []authorityLineBinding         `json:"bindings"`
}

type authorityLineBindingProjection struct {
	Installed      bool
	RegistrySHA256 string
	SchemaSHA256   string
	InstanceSHA256 string
	Documents      []authorityLineBindingDocument
	Bindings       []authorityLineBinding
}

type authorityLineBindings struct {
	rows                  map[string]map[int]authorityLineBinding
	wholeFiles            map[string]string
	exactFixtures         *exactFixtureAuthority
	machineArtifacts      *machineArtifactAuthority
	reader                *authorityLineRepositoryReader
	lockFD                int
	lockIdentity          authorityLineFileIdentity
	lockCapture           authorityLineCapture
	rootLeaseHeld         bool
	authorityCaptures     map[string]authorityLineCapture
	inventory             authorityLineInventory
	directoryManifest     []authorityLineDirectoryRow
	initialManifestSHA256 string
}

type authorityLineTransactionLimits struct {
	Files int
	Bytes int
}

type authorityLineTransactionAccumulator struct {
	limits authorityLineTransactionLimits
	files  map[string]authorityLineFileState
	bytes  uint64
}

type authorityLineFileState struct {
	Path          string
	AncestorPaths []string
	Directories   []authorityLineDirectoryRow
	Identity      authorityLineFileIdentity
	SHA256        string
	Bytes         uint64
}

var authorityLineDefaultTransactionLimits = authorityLineTransactionLimits{
	Files: maxAuthorityLineTransactionFiles,
	Bytes: maxAuthorityLineTransactionBytes,
}

func newAuthorityLineTransactionAccumulator(
	limits authorityLineTransactionLimits,
	initial map[string]authorityLineCapture,
) (*authorityLineTransactionAccumulator, error) {
	if limits.Files < 1 || limits.Bytes < 0 {
		return nil, fmt.Errorf("authority line transaction limits are invalid")
	}
	accumulator := &authorityLineTransactionAccumulator{
		limits: limits,
		files:  make(map[string]authorityLineFileState, len(initial)),
	}
	paths := make([]string, 0, len(initial))
	for path := range initial {
		paths = append(paths, path)
	}
	sort.Strings(paths)
	for _, path := range paths {
		capture := initial[path]
		if capture.Path != path {
			return nil, fmt.Errorf(
				"authority line transaction capture path differs: %s", path,
			)
		}
		if err := accumulator.add(capture); err != nil {
			return nil, err
		}
	}
	return accumulator, nil
}

func (accumulator *authorityLineTransactionAccumulator) maximumFor(
	path string,
	perFileMaximum int,
) (int, error) {
	if accumulator == nil || perFileMaximum < 0 {
		return 0, fmt.Errorf("authority line transaction input limit is invalid")
	}
	if prior, ok := accumulator.files[path]; ok {
		if prior.Bytes > uint64(perFileMaximum) {
			return 0, fmt.Errorf(
				"authority line transaction overlap exceeds file limit: %s", path,
			)
		}
		return int(prior.Bytes), nil
	}
	if len(accumulator.files) >= accumulator.limits.Files {
		return 0, fmt.Errorf("authority line transaction file count exceeds limit")
	}
	if accumulator.bytes > uint64(accumulator.limits.Bytes) {
		return 0, fmt.Errorf("authority line transaction file bytes exceed limit")
	}
	remaining := accumulator.limits.Bytes - int(accumulator.bytes)
	if remaining < perFileMaximum {
		return remaining, nil
	}
	return perFileMaximum, nil
}

func (accumulator *authorityLineTransactionAccumulator) add(
	capture authorityLineCapture,
) error {
	return accumulator.addState(authorityLineStateFromCapture(capture))
}

func (accumulator *authorityLineTransactionAccumulator) addInventory(
	row authorityLineInventoryRow,
) error {
	return accumulator.addState(authorityLineStateFromInventory(row))
}

func (accumulator *authorityLineTransactionAccumulator) addState(
	state authorityLineFileState,
) error {
	if accumulator == nil || state.Path == "" {
		return fmt.Errorf("authority line transaction capture is invalid")
	}
	if prior, ok := accumulator.files[state.Path]; ok {
		if !authorityLineFileStateEqual(prior, state) {
			return fmt.Errorf(
				"authority line transaction file split: %s", state.Path,
			)
		}
		return nil
	}
	if len(accumulator.files) >= accumulator.limits.Files {
		return fmt.Errorf("authority line transaction file count exceeds limit")
	}
	if accumulator.bytes > uint64(accumulator.limits.Bytes) ||
		state.Bytes > uint64(accumulator.limits.Bytes)-accumulator.bytes {
		return fmt.Errorf("authority line transaction file bytes exceed limit")
	}
	accumulator.files[state.Path] = state
	accumulator.bytes += state.Bytes
	return nil
}

func authorityLineStateFromCapture(capture authorityLineCapture) authorityLineFileState {
	return authorityLineFileState{
		Path: capture.Path, AncestorPaths: capture.AncestorPaths,
		Directories: capture.Directories, Identity: capture.Identity,
		SHA256: capture.SHA256, Bytes: uint64(len(capture.Raw)),
	}
}

func authorityLineStateFromInventory(row authorityLineInventoryRow) authorityLineFileState {
	return authorityLineFileState{
		Path: row.Path, AncestorPaths: row.AncestorPaths,
		Directories: row.Directories, Identity: row.Identity,
		SHA256: row.SHA256, Bytes: row.Bytes,
	}
}

func authorityLineFileStateEqual(left, right authorityLineFileState) bool {
	return left.Path == right.Path && left.SHA256 == right.SHA256 &&
		left.Bytes == right.Bytes && left.Identity == right.Identity &&
		reflect.DeepEqual(left.AncestorPaths, right.AncestorPaths) &&
		reflect.DeepEqual(left.Directories, right.Directories)
}

type authorityRegistryLineEntry struct {
	AuthorityClass string   `json:"authority_class"`
	EntryIDSHA256  string   `json:"entry_id_sha256"`
	FenceInfo      string   `json:"fence_info"`
	Lifecycle      string   `json:"lifecycle"`
	Path           string   `json:"path"`
	SelectorLines  []string `json:"selector_lines"`
}

type authorityRegistryLineProjection struct {
	RegistryGeneration string                       `json:"registry_generation"`
	Entries            []authorityRegistryLineEntry `json:"entries"`
}

func loadAuthorityLineBindings(cwd string, cfg lineConfig) (
	loaded *authorityLineBindings,
	err error,
) {
	reader, err := newAuthorityLineRepositoryReader(cwd)
	if err != nil {
		return nil, fmt.Errorf("authority line retained root: %w", err)
	}
	lockCapture, lockFD, err := reader.acquirePublicationLock()
	if err != nil {
		reader.close()
		return nil, err
	}
	loaded = &authorityLineBindings{
		reader: reader, lockFD: lockFD, lockIdentity: lockCapture.Identity,
		lockCapture: lockCapture, rootLeaseHeld: true,
		authorityCaptures: map[string]authorityLineCapture{},
	}
	committed := false
	defer func() {
		if !committed {
			loaded.Close()
		}
	}()
	if err := loaded.addAuthorityCapture(lockCapture); err != nil {
		return nil, err
	}

	schemaCapture, err := reader.capture(
		authorityLineBindingSchemaPath, maxAuthorityLineMetadataBytes,
	)
	if err != nil {
		return nil, fmt.Errorf("authority line schema: %w", err)
	}
	schemaRaw := schemaCapture.Raw
	profile, err := validateAuthorityLineSchema(schemaRaw)
	if err != nil {
		return nil, err
	}
	if err := loaded.addAuthorityCapture(schemaCapture); err != nil {
		return nil, err
	}
	sourceLocks := []struct {
		path   string
		bytes  int
		digest string
	}{
		{authorityLineGoModPath, authorityLineGoModBytes, authorityLineGoModSHA256},
		{authorityLineGoSumPath, authorityLineGoSumBytes, authorityLineGoSumSHA256},
	}
	for _, sourceLock := range sourceLocks {
		capture, captureErr := reader.captureRole(
			sourceLock.path, sourceLock.bytes, "SOURCE_LOCK",
		)
		if captureErr != nil || len(capture.Raw) != sourceLock.bytes ||
			capture.SHA256 != sourceLock.digest {
			return nil, fmt.Errorf(
				"AUTHORITY_SOURCE_LOCK_MISMATCH: %s", sourceLock.path,
			)
		}
		if err := loaded.addAuthorityCapture(capture); err != nil {
			return nil, err
		}
	}
	instanceCapture, err := reader.capture(
		authorityLineBindingInstancePath, maxAuthorityLineInstanceBytes,
	)
	if err != nil {
		return nil, fmt.Errorf("authority line binding instance: %w", err)
	}
	instanceRaw := instanceCapture.Raw
	if err := loaded.addAuthorityCapture(instanceCapture); err != nil {
		return nil, err
	}
	var instance authorityLineBindingInstance
	if err := strictjson.Decode(
		instanceRaw, &instance, authorityLineJSONLimits(),
	); err != nil {
		return nil, fmt.Errorf("authority line binding instance: %w", err)
	}
	canonical, err := marshalAuthorityLineJCS(instance)
	if err != nil || !bytes.Equal(canonical, instanceRaw) {
		return nil, fmt.Errorf("authority line binding instance is not canonical JCS")
	}
	if err := validateAuthorityLineInstance(instance, cfg.Max); err != nil {
		return nil, err
	}
	registryCapture, err := reader.capture(
		authorityLineBindingRegistryPath, maxAuthorityLineMetadataBytes,
	)
	if err != nil {
		return nil, fmt.Errorf("authority line registry: %w", err)
	}
	registryRaw := registryCapture.Raw
	if err := loaded.addAuthorityCapture(registryCapture); err != nil {
		return nil, err
	}
	if err := validateAuthorityLineJCS(
		registryRaw, maxAuthorityLineMetadataBytes,
	); err != nil {
		return nil, fmt.Errorf("authority line registry: %w", err)
	}
	registryDigest := sha256Hex(registryRaw)
	schemaDigest := sha256Hex(schemaRaw)
	instanceDigest := sha256Hex(instanceRaw)
	if instance.AuthorityRegistryBinding.Path != authorityLineBindingRegistryPath ||
		instance.AuthorityRegistryBinding.SHA256 != registryDigest ||
		instance.SchemaBinding.Path != authorityLineBindingSchemaPath ||
		instance.SchemaBinding.SHA256 != schemaDigest {
		return nil, fmt.Errorf("authority line file binding differs from live bytes")
	}
	projection := compiledAuthorityLineBindingProjection
	if !projection.Installed || projection.RegistrySHA256 != registryDigest ||
		projection.SchemaSHA256 != schemaDigest ||
		projection.InstanceSHA256 != instanceDigest ||
		!reflect.DeepEqual(projection.Documents, instance.Documents) ||
		!reflect.DeepEqual(projection.Bindings, instance.Bindings) {
		return nil, fmt.Errorf("authority line generated projection differs")
	}
	registryEntries, err := loadAuthorityLineRegistryEntries(registryRaw)
	if err != nil {
		return nil, err
	}
	expectedDocuments, expectedBindings, documentBytes, captures, err :=
		reconstructAuthorityLineBindingsCaptured(
			reader, profile, registryEntries, cfg.Max,
		)
	if err != nil {
		return nil, err
	}
	for path, capture := range captures {
		if capture.Path != path {
			return nil, fmt.Errorf(
				"authority line replay capture path differs: %s", path,
			)
		}
		if err := loaded.addAuthorityCapture(capture); err != nil {
			return nil, err
		}
	}
	if !reflect.DeepEqual(expectedDocuments, instance.Documents) ||
		!reflect.DeepEqual(expectedBindings, instance.Bindings) {
		return nil, fmt.Errorf("authority line instance differs from raw document replay")
	}
	exactSchemaCapture, err := reader.capture(
		exactFixtureSchemaPath,
		exactFixtureSchemaMaxBytes,
	)
	if err != nil {
		return nil, fmt.Errorf("exact fixture schema: %w", err)
	}
	if err := loaded.addAuthorityCapture(exactSchemaCapture); err != nil {
		return nil, err
	}
	exactInstanceCapture, err := reader.capture(
		exactFixtureInstancePath,
		exactFixtureInstanceMaxBytes,
	)
	if err != nil {
		return nil, fmt.Errorf("exact fixture registry: %w", err)
	}
	if err := loaded.addAuthorityCapture(exactInstanceCapture); err != nil {
		return nil, err
	}
	loaded.exactFixtures, err = decodeExactFixtureAuthorityMetadata(
		exactSchemaCapture.Raw,
		exactInstanceCapture.Raw,
	)
	if err != nil {
		return nil, err
	}
	machineSchemaCapture, err := reader.capture(
		machineArtifactSchemaPath,
		machineArtifactMaxSchemaBytes,
	)
	if err != nil {
		return nil, fmt.Errorf("machine-artifact schema: %w", err)
	}
	if err := loaded.addAuthorityCapture(machineSchemaCapture); err != nil {
		return nil, err
	}
	machineInstanceCapture, err := reader.capture(
		machineArtifactInstancePath,
		machineArtifactMaxInstanceBytes,
	)
	if err != nil {
		return nil, fmt.Errorf("machine-artifact registry: %w", err)
	}
	if err := loaded.addAuthorityCapture(machineInstanceCapture); err != nil {
		return nil, err
	}
	loaded.machineArtifacts, err = decodeMachineArtifactAuthorityMetadata(
		machineSchemaCapture.Raw,
		machineInstanceCapture.Raw,
	)
	if err != nil {
		return nil, err
	}
	loaded.rows = map[string]map[int]authorityLineBinding{}
	loaded.wholeFiles = map[string]string{
		authorityLineBindingSchemaPath:   schemaDigest,
		authorityLineBindingInstancePath: instanceDigest,
		authorityLineBindingRegistryPath: registryDigest,
		exactFixtureSchemaPath:           exactSchemaCapture.SHA256,
		exactFixtureInstancePath:         exactInstanceCapture.SHA256,
		machineArtifactSchemaPath:        machineSchemaCapture.SHA256,
		machineArtifactInstancePath:      machineInstanceCapture.SHA256,
	}
	for _, document := range instance.Documents {
		raw := documentBytes[document.Path]
		if err := validateAuthorityLineDocument(profile, document, raw); err != nil {
			return nil, err
		}
		loaded.rows[document.Path] = map[int]authorityLineBinding{}
	}
	for _, binding := range instance.Bindings {
		entry, ok := registryEntries[binding.AuthorityEntryIDSHA256]
		if !ok || entry.Path != binding.Path ||
			!reflect.DeepEqual(entry.SelectorLines, binding.SelectorLines) ||
			roleForAuthorityClass(entry.AuthorityClass) != binding.ContentRole {
			return nil, fmt.Errorf("authority line registry join differs: %s:%d",
				binding.Path, binding.LineNumber)
		}
		raw := documentBytes[binding.Path]
		if binding.DocumentSHA256 != sha256Hex(raw) {
			return nil, fmt.Errorf("authority line binding document digest differs: %s:%d",
				binding.Path, binding.LineNumber)
		}
		if err := validateAuthorityLineRow(binding, raw, cfg.Max); err != nil {
			return nil, err
		}
		rows, documentExists := loaded.rows[binding.Path]
		if !documentExists {
			return nil, fmt.Errorf("authority line binding lacks document row: %s",
				binding.Path)
		}
		if _, duplicate := rows[binding.LineNumber]; duplicate {
			return nil, fmt.Errorf("authority line duplicate binding: %s:%d",
				binding.Path, binding.LineNumber)
		}
		rows[binding.LineNumber] = binding
	}
	for _, document := range instance.Documents {
		if len(loaded.rows[document.Path]) != document.BindingCount {
			return nil, fmt.Errorf("authority line document binding count differs: %s",
				document.Path)
		}
	}
	cfg.Authority = loaded
	loaded.inventory, err = reader.snapshot(cfg, loaded.authorityCaptures)
	if err != nil {
		return nil, fmt.Errorf("authority line initial inventory: %w", err)
	}
	if err := loaded.verifyInitialAuthorityInventory(); err != nil {
		return nil, err
	}
	loaded.directoryManifest, err = authorityLineBuildDirectoryManifest(
		loaded.authorityCaptures, loaded.inventory,
	)
	if err != nil {
		return nil, err
	}
	loaded.initialManifestSHA256, err = authorityLineTransactionManifestSHA256(
		loaded.reader.rootIdentity,
		loaded.authorityCaptures,
		loaded.inventory,
	)
	if err != nil {
		return nil, err
	}
	committed = true
	return loaded, nil
}

func (bindings *authorityLineBindings) addAuthorityCapture(
	capture authorityLineCapture,
) error {
	accumulator, err := newAuthorityLineTransactionAccumulator(
		authorityLineDefaultTransactionLimits,
		bindings.authorityCaptures,
	)
	if err != nil {
		return err
	}
	if err := accumulator.add(capture); err != nil {
		return err
	}
	if prior, ok := bindings.authorityCaptures[capture.Path]; ok &&
		!authorityLineCaptureEqual(prior, capture) {
		return fmt.Errorf(
			"authority line authority capture role split: %s", capture.Path,
		)
	}
	bindings.authorityCaptures[capture.Path] = capture
	return nil
}

func authorityLineJSONLimits() strictjson.Limits {
	limits := strictjson.DefaultLimits()
	limits.MaxInputBytes = maxAuthorityLineInstanceBytes
	limits.MaxDepth = 16
	limits.MaxArrayItems = maxAuthorityLineBindings
	limits.MaxObjectKeys = 64
	limits.MaxValues = maxAuthorityLineBindings * 16
	limits.MaxStringBytes = 8_192
	return limits
}

type authorityLineNormalizationSource struct {
	Bytes  int    `json:"bytes"`
	SHA256 string `json:"sha256"`
	URL    string `json:"url"`
}

type authorityLineNormalizationSources struct {
	DerivedAge            authorityLineNormalizationSource `json:"derived_age"`
	DerivedCoreProperties authorityLineNormalizationSource `json:"derived_core_properties"`
	NormalizationTest     authorityLineNormalizationSource `json:"normalization_test"`
	UnicodeData           authorityLineNormalizationSource `json:"unicode_data"`
}

type authorityLineGoNormalizer struct {
	GoModSum        string                        `json:"go_mod_sum"`
	InfoBytes       int                           `json:"info_bytes"`
	InfoSHA256      string                        `json:"info_sha256"`
	MinimumTable    string                        `json:"minimum_table_version"`
	ModBytes        int                           `json:"mod_bytes"`
	ModSHA256       string                        `json:"mod_sha256"`
	Module          string                        `json:"module"`
	ModuleSum       string                        `json:"module_sum"`
	Origin          string                        `json:"origin"`
	SourceLocks     []authorityLineSourceLockFile `json:"source_lock_files"`
	SourceLockPaths []string                      `json:"source_lock_paths"`
	VCSCommit       string                        `json:"vcs_commit"`
	VCSOrigin       string                        `json:"vcs_origin"`
	VCSRef          string                        `json:"vcs_ref"`
	VCSTime         string                        `json:"vcs_time"`
	Version         string                        `json:"version"`
	ZipBytes        int                           `json:"zip_bytes"`
	ZipSHA256       string                        `json:"zip_sha256"`
}

type authorityLineSourceLockFile struct {
	Bytes  int    `json:"bytes"`
	Path   string `json:"path"`
	SHA256 string `json:"sha256"`
}

type authorityLineNormalizationSchema struct {
	AllowedCategories   []string                          `json:"allowed_general_category_prefixes"`
	AllowedLF           []int                             `json:"allowed_line_framing_code_points"`
	AllowedSpace        []int                             `json:"allowed_space_code_points"`
	ExcludedProperty    string                            `json:"excluded_derived_property"`
	ExcludedRangeCount  int                               `json:"excluded_range_count"`
	ExcludedRanges      [][]int                           `json:"excluded_ranges"`
	ExcludedScalarCount int                               `json:"excluded_scalar_count"`
	FramedBytes         int                               `json:"framed_bytes"`
	FramedDomain        string                            `json:"framed_domain"`
	FramedSHA256        string                            `json:"framed_sha256"`
	FramedVersion       string                            `json:"framed_version"`
	GoNormalizer        authorityLineGoNormalizer         `json:"go_normalizer"`
	MaxNonstarters      int                               `json:"max_consecutive_nonstarters"`
	NormalizationForm   string                            `json:"normalization_form"`
	ProfileID           string                            `json:"profile_id"`
	RangeBytes          int                               `json:"range_bytes"`
	RangeCount          int                               `json:"range_count"`
	RangeEncoding       string                            `json:"range_encoding"`
	RangeSHA256         string                            `json:"range_sha256"`
	RangesBase64        string                            `json:"ranges_u32be_base64"`
	ScalarCount         int                               `json:"scalar_count"`
	Sources             authorityLineNormalizationSources `json:"source_files"`
	DecompositionForm   string                            `json:"stream_safe_decomposition_form"`
	UnicodeVersion      string                            `json:"unicode_version"`
}

func validateAuthorityLineSchema(raw []byte) (*authorityLineNormalization, error) {
	if len(raw) == 0 || len(raw) > maxAuthorityLineMetadataBytes ||
		sha256Hex(raw) != authorityLineBindingSchemaSHA256 {
		return nil, fmt.Errorf("authority line schema digest differs")
	}
	if err := validateAuthorityLineJCS(raw, maxAuthorityLineMetadataBytes); err != nil {
		return nil, fmt.Errorf("authority line schema: %w", err)
	}
	var value map[string]json.RawMessage
	if err := json.Unmarshal(raw, &value); err != nil {
		return nil, err
	}
	var id, draft, kind string
	var additional bool
	if json.Unmarshal(value["$id"], &id) != nil ||
		json.Unmarshal(value["$schema"], &draft) != nil ||
		json.Unmarshal(value["additionalProperties"], &additional) != nil ||
		json.Unmarshal(value["type"], &kind) != nil ||
		id != authorityLineBindingSchema+".schema.json" ||
		draft != "https://json-schema.org/draft/2020-12/schema" || additional ||
		kind != "object" {
		return nil, fmt.Errorf("authority line schema semantics differ")
	}
	profileRaw, ok := value["x-tetra-normalization-profile"]
	if !ok {
		return nil, fmt.Errorf("authority line normalization profile is absent")
	}
	return parseAuthorityLineNormalization(profileRaw)
}

func parseAuthorityLineNormalization(raw json.RawMessage) (
	*authorityLineNormalization,
	error,
) {
	wantKeys := []string{
		"allowed_general_category_prefixes", "allowed_line_framing_code_points",
		"allowed_space_code_points", "excluded_derived_property",
		"excluded_range_count", "excluded_ranges", "excluded_scalar_count",
		"framed_bytes",
		"framed_domain", "framed_sha256", "framed_version", "go_normalizer",
		"max_consecutive_nonstarters", "normalization_form", "profile_id",
		"range_bytes", "range_count", "range_encoding", "range_sha256",
		"ranges_u32be_base64", "scalar_count", "source_files",
		"stream_safe_decomposition_form", "unicode_version",
	}
	if !authorityLineExactKeys(raw, wantKeys) {
		return nil, fmt.Errorf("authority line normalization profile is not closed")
	}
	var profileObject map[string]json.RawMessage
	if json.Unmarshal(raw, &profileObject) != nil ||
		!authorityLineExactKeys(profileObject["go_normalizer"], []string{
			"go_mod_sum", "info_bytes", "info_sha256", "minimum_table_version",
			"mod_bytes", "mod_sha256", "module", "module_sum", "origin",
			"source_lock_files", "source_lock_paths", "vcs_commit", "vcs_origin",
			"vcs_ref", "vcs_time",
			"version", "zip_bytes", "zip_sha256",
		}) || !authorityLineExactKeys(profileObject["source_files"], []string{
		"derived_age", "derived_core_properties", "normalization_test", "unicode_data",
	}) {
		return nil, fmt.Errorf("authority line normalization provenance is not closed")
	}
	var sourceObject map[string]json.RawMessage
	if json.Unmarshal(profileObject["source_files"], &sourceObject) != nil {
		return nil, fmt.Errorf("authority line normalization sources decode failed")
	}
	for _, name := range []string{
		"derived_age", "derived_core_properties", "normalization_test", "unicode_data",
	} {
		if !authorityLineExactKeys(sourceObject[name], []string{"bytes", "sha256", "url"}) {
			return nil, fmt.Errorf("authority line normalization source is not closed: %s", name)
		}
	}
	var schema authorityLineNormalizationSchema
	if err := json.Unmarshal(raw, &schema); err != nil {
		return nil, fmt.Errorf("authority line normalization profile decode: %w", err)
	}
	if !reflect.DeepEqual(schema.AllowedCategories, []string{"L", "M", "N", "P", "S"}) ||
		!reflect.DeepEqual(schema.AllowedLF, []int{10}) ||
		!reflect.DeepEqual(schema.AllowedSpace, []int{32}) ||
		schema.ExcludedProperty != "Default_Ignorable_Code_Point" ||
		schema.ExcludedRangeCount != 8 || schema.ExcludedScalarCount != 266 ||
		!reflect.DeepEqual(schema.ExcludedRanges, [][]int{
			{847, 847}, {4_447, 4_448}, {6_068, 6_069}, {6_155, 6_157},
			{12_644, 12_644}, {65_024, 65_039}, {65_440, 65_440},
			{917_760, 917_999},
		}) ||
		schema.FramedBytes != authorityLineNormalizationFramedBytes ||
		schema.FramedDomain != authorityLineNormalizationDomain ||
		schema.FramedSHA256 != authorityLineNormalizationFramedSHA256 ||
		schema.FramedVersion != authorityLineNormalizationVersion ||
		schema.MaxNonstarters != authorityLineMaxNonstarters ||
		schema.NormalizationForm != "NFC" ||
		schema.ProfileID != authorityLineNormalizationProfile ||
		schema.RangeBytes != authorityLineNormalizationRangeBytes ||
		schema.RangeCount != authorityLineNormalizationRanges ||
		schema.RangeEncoding != "CONCAT_U32BE_START_INCLUSIVE_U32BE_END_INCLUSIVE" ||
		schema.RangeSHA256 != authorityLineNormalizationRangeSHA256 ||
		schema.ScalarCount != authorityLineNormalizationScalars ||
		schema.DecompositionForm != "NFKD" || schema.UnicodeVersion != "13.0.0" {
		return nil, fmt.Errorf("authority line normalization constants differ")
	}
	if err := validateAuthorityLineGoNormalizer(schema.GoNormalizer); err != nil {
		return nil, err
	}
	if err := validateAuthorityLineNormalizationSources(schema.Sources); err != nil {
		return nil, err
	}
	rawRanges, err := base64.StdEncoding.Strict().DecodeString(schema.RangesBase64)
	if err != nil || base64.StdEncoding.EncodeToString(rawRanges) != schema.RangesBase64 ||
		len(rawRanges) != authorityLineNormalizationRangeBytes ||
		sha256Hex(rawRanges) != authorityLineNormalizationRangeSHA256 {
		return nil, fmt.Errorf("authority line normalization range bytes differ")
	}
	ranges := make([]authorityLineNormalizationRange, 0, schema.RangeCount)
	scalarCount := 0
	for offset := 0; offset < len(rawRanges); offset += 8 {
		start := binary.BigEndian.Uint32(rawRanges[offset : offset+4])
		end := binary.BigEndian.Uint32(rawRanges[offset+4 : offset+8])
		if start > end || end > utf8.MaxRune ||
			(start <= 0xdfff && end >= 0xd800) ||
			(len(ranges) > 0 && start <= uint32(ranges[len(ranges)-1].End)+1) {
			return nil, fmt.Errorf("authority line normalization range is invalid")
		}
		ranges = append(ranges, authorityLineNormalizationRange{
			Start: rune(start), End: rune(end),
		})
		scalarCount += int(end-start) + 1
	}
	if len(ranges) != schema.RangeCount || scalarCount != schema.ScalarCount {
		return nil, fmt.Errorf("authority line normalization cardinality differs")
	}
	framed := make([]byte, 0, authorityLineNormalizationFramedBytes)
	framed = append(framed, authorityLineNormalizationDomain...)
	framed = append(framed, 0)
	framed = append(framed, authorityLineNormalizationVersion...)
	framed = append(framed, 0)
	var cardinality [8]byte
	binary.BigEndian.PutUint32(cardinality[:4], uint32(len(ranges)))
	binary.BigEndian.PutUint32(cardinality[4:], uint32(scalarCount))
	framed = append(framed, cardinality[:]...)
	framed = append(framed, rawRanges...)
	if len(framed) != authorityLineNormalizationFramedBytes ||
		sha256Hex(framed) != authorityLineNormalizationFramedSHA256 {
		return nil, fmt.Errorf("authority line normalization framed digest differs")
	}
	return &authorityLineNormalization{Ranges: ranges}, nil
}

func authorityLineExactKeys(raw json.RawMessage, keys []string) bool {
	var value map[string]json.RawMessage
	if json.Unmarshal(raw, &value) != nil || len(value) != len(keys) {
		return false
	}
	for _, key := range keys {
		if _, ok := value[key]; !ok {
			return false
		}
	}
	return true
}

func validateAuthorityLineGoNormalizer(value authorityLineGoNormalizer) error {
	expectedSourceLocks := []authorityLineSourceLockFile{
		{
			Bytes: authorityLineGoModBytes, Path: authorityLineGoModPath,
			SHA256: authorityLineGoModSHA256,
		},
		{
			Bytes: authorityLineGoSumBytes, Path: authorityLineGoSumPath,
			SHA256: authorityLineGoSumSHA256,
		},
	}
	if value.GoModSum != "h1:hpnzDAfGV753zIKo+wk3u1bVKCGPbrnF7+7LBF/UHVY=" ||
		value.InfoBytes != 191 ||
		value.InfoSHA256 != "fc11b65b2ba549dd6031a1ae6b39c2f22885800167138fdb8b83c6ae65e2c384" ||
		value.MinimumTable != "13.0.0" || value.Module != "golang.org/x/text" ||
		value.ModBytes != 190 ||
		value.ModSHA256 != "e69fb09b14637cab6245a1253c22d80121b79d9fe3ddd19b558629e15baadaf3" ||
		value.ModuleSum != "h1:Ub2Z6/xjgF1WrYQz2nuITOEegKFtiIy+rieRJ5lHZKs=" ||
		value.Origin != "https://proxy.golang.org/golang.org/x/text/@v/v0.40.0.zip" ||
		!reflect.DeepEqual(value.SourceLocks, expectedSourceLocks) ||
		!reflect.DeepEqual(value.SourceLockPaths, []string{"tools/go.mod", "tools/go.sum"}) ||
		value.VCSCommit != "724af9c35838492dcaacc1ac51a8a0187c994c54" ||
		value.VCSOrigin != "https://go.googlesource.com/text" ||
		value.VCSRef != "refs/tags/v0.40.0" || value.VCSTime != "2026-07-08T15:41:08Z" ||
		value.Version != "v0.40.0" || value.ZipBytes != 7_015_236 ||
		value.ZipSHA256 != "07757384728d0f52dd85c1f3f163405e6396b2b0fb7eb7d6b610f2a711d69ee3" ||
		(norm.Version != "13.0.0" && norm.Version != "15.0.0") {
		return fmt.Errorf("authority line Go normalizer provenance differs")
	}
	if err := validateAuthorityLineBuildInfo(); err != nil {
		return err
	}
	return nil
}

func validateAuthorityLineBuildInfo() error {
	info, ok := authorityLineReadBuildInfo()
	if !ok || info == nil {
		return fmt.Errorf("AUTHORITY_SOURCE_LOCK_MISMATCH: Go build information absent")
	}
	matched := 0
	for _, dependency := range info.Deps {
		if dependency == nil || dependency.Path != "golang.org/x/text" {
			continue
		}
		matched++
		if dependency.Version != "v0.40.0" ||
			dependency.Sum != "h1:Ub2Z6/xjgF1WrYQz2nuITOEegKFtiIy+rieRJ5lHZKs=" ||
			dependency.Replace != nil {
			return fmt.Errorf(
				"AUTHORITY_SOURCE_LOCK_MISMATCH: x/text build identity differs",
			)
		}
	}
	if matched != 1 {
		return fmt.Errorf(
			"AUTHORITY_SOURCE_LOCK_MISMATCH: x/text dependency count differs",
		)
	}
	return nil
}

func validateAuthorityLineNormalizationSources(
	value authorityLineNormalizationSources,
) error {
	expected := map[string]struct {
		got    authorityLineNormalizationSource
		bytes  int
		digest string
	}{
		"DerivedAge": {value.DerivedAge, 122_399,
			"e779a443d3aa2a3166a15becaa2b737c922480e32c0453d5956093633555078f"},
		"DerivedCoreProperties": {value.DerivedCoreProperties, 1_010_458,
			"a5d45f59b39deaab3c72ce8c1a2e212a5e086dff11b1f9d5bb0e352642e82248"},
		"NormalizationTest": {value.NormalizationTest, 2_571_216,
			"d60ee55dd9169444652e48d337109cc814ecc59a9d3122eedddf7de388f2e01d"},
		"UnicodeData": {value.UnicodeData, 1_851_767,
			"bdbffbbfc8ad4d3a6d01b5891510458f3d36f7170422af4ea2bed3211a73e8bb"},
	}
	for name, row := range expected {
		wantURL := "https://www.unicode.org/Public/13.0.0/ucd/" + name + ".txt"
		if row.got.Bytes != row.bytes || row.got.SHA256 != row.digest ||
			row.got.URL != wantURL {
			return fmt.Errorf("authority line Unicode source identity differs: %s", name)
		}
	}
	return nil
}

func validateAuthorityLineInstance(instance authorityLineBindingInstance, maximum int) error {
	if instance.Schema != authorityLineBindingSchema || instance.ContractVersion != 1 ||
		instance.RegistryGeneration != 4 || instance.MaxVisibleCodePoints != 100 ||
		maximum != instance.MaxVisibleCodePoints {
		return fmt.Errorf("authority line instance constants differ")
	}
	if !safeAuthorityLinePath(instance.AuthorityRegistryBinding.Path) ||
		!isLowerSHA256(instance.AuthorityRegistryBinding.SHA256) ||
		!safeAuthorityLinePath(instance.SchemaBinding.Path) ||
		!isLowerSHA256(instance.SchemaBinding.SHA256) {
		return fmt.Errorf("authority line instance file binding is invalid")
	}
	if instance.DocumentCount != len(instance.Documents) ||
		instance.BindingCount != len(instance.Bindings) ||
		len(instance.Documents) < 1 || len(instance.Bindings) < 1 ||
		len(instance.Documents) > maxAuthorityLineDocuments ||
		len(instance.Bindings) > maxAuthorityLineBindings {
		return fmt.Errorf("authority line instance cardinality differs")
	}
	priorPath := ""
	documentBindingTotal := 0
	capturedBytes := uint64(0)
	for _, document := range instance.Documents {
		if !safeAuthorityLinePath(document.Path) || document.Path <= priorPath ||
			document.BindingCount < 1 || document.DocumentBytes < 1 ||
			document.BindingCount > maxAuthorityLineBindings ||
			document.DocumentBytes > maxAuthorityLineDocumentBytes ||
			document.LineCount < 1 || document.LineCount > maxAuthorityLineNumber ||
			!isLowerSHA256(document.DocumentSHA256) {
			return fmt.Errorf("authority line document row is invalid: %s", document.Path)
		}
		capturedBytes += uint64(document.DocumentBytes)
		if capturedBytes > maxAuthorityLineCapturedBytes {
			return fmt.Errorf("authority line aggregate document bytes exceed limit")
		}
		documentBindingTotal += document.BindingCount
		priorPath = document.Path
	}
	if documentBindingTotal != instance.BindingCount {
		return fmt.Errorf("authority line document binding total differs")
	}
	priorPath = ""
	priorLine := 0
	for _, binding := range instance.Bindings {
		if !safeAuthorityLinePath(binding.Path) ||
			!isLowerSHA256(binding.DocumentSHA256) ||
			!isLowerSHA256(binding.AuthorityEntryIDSHA256) ||
			!isLowerSHA256(binding.LineSHA256LF) ||
			binding.LineNumber < 1 || binding.LineNumber > maxAuthorityLineNumber ||
			binding.VisibleCodePoints <= maximum ||
			binding.VisibleCodePoints > maxAuthorityLineVisible ||
			!validAuthorityLineSelectors(binding.SelectorLines) ||
			!validAuthorityLineRole(binding.ContentRole) {
			return fmt.Errorf("authority line binding row is invalid: %s:%d",
				binding.Path, binding.LineNumber)
		}
		if binding.Path < priorPath ||
			(binding.Path == priorPath && binding.LineNumber <= priorLine) {
			return fmt.Errorf("authority line binding order differs")
		}
		if binding.Path != priorPath {
			priorLine = 0
		}
		priorPath, priorLine = binding.Path, binding.LineNumber
	}
	return nil
}

func loadAuthorityLineRegistryEntries(
	raw []byte,
) (map[string]authorityRegistryLineEntry, error) {
	var registry authorityRegistryLineProjection
	if err := json.Unmarshal(raw, &registry); err != nil {
		return nil, fmt.Errorf("authority line registry decode: %w", err)
	}
	if registry.RegistryGeneration != "4" {
		return nil, fmt.Errorf("authority line registry is not generation 4")
	}
	if len(registry.Entries) > maxAuthorityLineRegistryRows {
		return nil, fmt.Errorf("authority line registry entry limit exceeded")
	}
	result := map[string]authorityRegistryLineEntry{}
	memberships := map[string]bool{}
	for _, entry := range registry.Entries {
		if entry.Lifecycle != "LIVE_REQUIRED" {
			continue
		}
		if !safeAuthorityLinePath(entry.Path) || entry.FenceInfo != "text" ||
			roleForAuthorityClass(entry.AuthorityClass) == "" ||
			!validAuthorityLineSelectors(entry.SelectorLines) {
			return nil, fmt.Errorf("authority line registry entry is invalid")
		}
		if deriveAuthorityLineEntryID(entry.Path, entry.SelectorLines) !=
			entry.EntryIDSHA256 {
			return nil, fmt.Errorf("authority line entry ID differs: %s", entry.Path)
		}
		if _, duplicate := result[entry.EntryIDSHA256]; duplicate {
			return nil, fmt.Errorf("authority line duplicate entry ID")
		}
		membership := entry.Path + "\x00" + strings.Join(entry.SelectorLines, "\x00")
		if memberships[membership] {
			return nil, fmt.Errorf("authority line duplicate registry membership")
		}
		memberships[membership] = true
		result[entry.EntryIDSHA256] = entry
	}
	if len(result) == 0 {
		return nil, fmt.Errorf("authority line registry has no live entries")
	}
	return result, nil
}

func deriveAuthorityLineEntryID(path string, selectors []string) string {
	preimage := bytes.NewBufferString("TETRA_AUTHORITY_BLOCK_ENTRY_V1\x00")
	_ = binary.Write(preimage, binary.BigEndian, uint32(len(path)))
	preimage.WriteString(path)
	_ = binary.Write(preimage, binary.BigEndian, uint32(len(selectors)))
	for _, selector := range selectors {
		_ = binary.Write(preimage, binary.BigEndian, uint32(len(selector)))
		preimage.WriteString(selector)
	}
	return sha256Hex(preimage.Bytes())
}

func reconstructAuthorityLineBindings(
	cwd string,
	entries map[string]authorityRegistryLineEntry,
	maximum int,
) ([]authorityLineBindingDocument, []authorityLineBinding, map[string][]byte, error) {
	byPath := map[string][]authorityRegistryLineEntry{}
	for _, entry := range entries {
		byPath[entry.Path] = append(byPath[entry.Path], entry)
	}
	paths := make([]string, 0, len(byPath))
	for path := range byPath {
		paths = append(paths, path)
	}
	sort.Strings(paths)
	if len(paths) > maxAuthorityLineDocuments {
		return nil, nil, nil, fmt.Errorf("authority line document limit exceeded")
	}
	documents := make([]authorityLineBindingDocument, 0, len(paths))
	bindings := make([]authorityLineBinding, 0)
	documentBytes := make(map[string][]byte, len(paths))
	capturedBytes := 0
	for _, path := range paths {
		raw, err := readAuthorityLineRegular(
			cwd, path, maxAuthorityLineDocumentBytes,
		)
		if err != nil {
			return nil, nil, nil, fmt.Errorf("authority line document %s: %w", path, err)
		}
		if len(raw) > maxAuthorityLineCapturedBytes-capturedBytes {
			return nil, nil, nil, fmt.Errorf(
				"authority line aggregate document bytes exceed limit",
			)
		}
		capturedBytes += len(raw)
		document, rows, err := scanAuthorityLineRawDocument(
			path, raw, byPath[path], maximum,
		)
		if err != nil {
			return nil, nil, nil, err
		}
		documentBytes[path] = raw
		if document != nil {
			if len(rows) > maxAuthorityLineBindings-len(bindings) {
				return nil, nil, nil, fmt.Errorf("authority line binding limit exceeded")
			}
			documents = append(documents, *document)
			bindings = append(bindings, rows...)
		}
	}
	if len(documents) == 0 || len(bindings) == 0 ||
		len(documents) > maxAuthorityLineDocuments ||
		len(bindings) > maxAuthorityLineBindings {
		return nil, nil, nil, fmt.Errorf("authority line replay cardinality is invalid")
	}
	return documents, bindings, documentBytes, nil
}

func reconstructAuthorityLineBindingsCaptured(
	reader *authorityLineRepositoryReader,
	profile *authorityLineNormalization,
	entries map[string]authorityRegistryLineEntry,
	maximum int,
) (
	[]authorityLineBindingDocument,
	[]authorityLineBinding,
	map[string][]byte,
	map[string]authorityLineCapture,
	error,
) {
	byPath := map[string][]authorityRegistryLineEntry{}
	for _, entry := range entries {
		byPath[entry.Path] = append(byPath[entry.Path], entry)
	}
	paths := make([]string, 0, len(byPath))
	for path := range byPath {
		paths = append(paths, path)
	}
	sort.Strings(paths)
	if len(paths) > maxAuthorityLineDocuments {
		return nil, nil, nil, nil, fmt.Errorf("authority line document limit exceeded")
	}
	documents := make([]authorityLineBindingDocument, 0, len(paths))
	bindings := make([]authorityLineBinding, 0)
	documentBytes := make(map[string][]byte, len(paths))
	captures := make(map[string]authorityLineCapture, len(paths))
	capturedBytes := 0
	for _, path := range paths {
		capture, err := reader.capture(path, maxAuthorityLineDocumentBytes)
		if err != nil {
			return nil, nil, nil, nil, fmt.Errorf(
				"authority line document %s: %w", path, err,
			)
		}
		if len(capture.Raw) > maxAuthorityLineCapturedBytes-capturedBytes {
			return nil, nil, nil, nil, fmt.Errorf(
				"authority line aggregate document bytes exceed limit",
			)
		}
		capturedBytes += len(capture.Raw)
		document, rows, err := scanAuthorityLineRawDocumentProfile(
			path, capture.Raw, byPath[path], maximum, profile,
		)
		if err != nil {
			return nil, nil, nil, nil, err
		}
		documentBytes[path] = capture.Raw
		captures[path] = capture
		if document != nil {
			if len(rows) > maxAuthorityLineBindings-len(bindings) {
				return nil, nil, nil, nil, fmt.Errorf(
					"authority line binding limit exceeded",
				)
			}
			documents = append(documents, *document)
			bindings = append(bindings, rows...)
		}
	}
	if len(documents) == 0 || len(bindings) == 0 ||
		len(documents) > maxAuthorityLineDocuments ||
		len(bindings) > maxAuthorityLineBindings {
		return nil, nil, nil, nil, fmt.Errorf(
			"authority line replay cardinality is invalid",
		)
	}
	return documents, bindings, documentBytes, captures, nil
}

type authorityLineFence struct {
	first int
	last  int
}

func scanAuthorityLineRawDocument(
	path string,
	raw []byte,
	entries []authorityRegistryLineEntry,
	maximum int,
) (*authorityLineBindingDocument, []authorityLineBinding, error) {
	return scanAuthorityLineRawDocumentProfile(path, raw, entries, maximum, nil)
}

func scanAuthorityLineRawDocumentProfile(
	path string,
	raw []byte,
	entries []authorityRegistryLineEntry,
	maximum int,
	profile *authorityLineNormalization,
) (*authorityLineBindingDocument, []authorityLineBinding, error) {
	if bytes.HasPrefix(raw, []byte{0xef, 0xbb, 0xbf}) ||
		bytes.Contains(raw, []byte("\r")) || !bytes.HasSuffix(raw, []byte("\n")) ||
		!utf8.Valid(raw) {
		return nil, nil, fmt.Errorf("authority line document framing differs: %s", path)
	}
	if profile == nil {
		if !norm.NFC.IsNormal(raw) {
			return nil, nil, fmt.Errorf("authority line document is not NFC: %s", path)
		}
	} else if err := profile.validateDocument(raw, path); err != nil {
		return nil, nil, err
	}
	lines := bytes.SplitAfter(raw, []byte("\n"))
	lines = lines[:len(lines)-1]
	fences := make([]authorityLineFence, 0)
	opener := -1
	for index, line := range lines {
		switch {
		case opener < 0 && bytes.Equal(line, []byte("```text\n")):
			opener = index
		case opener >= 0 && bytes.Equal(line, []byte("```\n")):
			fences = append(fences, authorityLineFence{first: opener + 1, last: index})
			opener = -1
		case opener >= 0 && (bytes.HasPrefix(line, []byte("```")) ||
			bytes.HasPrefix(line, []byte("~~~"))):
			return nil, nil, fmt.Errorf("authority line nested fence: %s:%d", path, index+1)
		}
	}
	if opener >= 0 {
		return nil, nil, fmt.Errorf("authority line unterminated fence: %s", path)
	}
	owners := map[int]authorityRegistryLineEntry{}
	for _, entry := range entries {
		matches := make([]authorityLineFence, 0, 1)
		for _, fence := range fences {
			for offset := fence.first; offset+len(entry.SelectorLines) <= fence.last; offset++ {
				matched := true
				for selectorIndex, selector := range entry.SelectorLines {
					if !bytes.Equal(lines[offset+selectorIndex], []byte(selector+"\n")) {
						matched = false
						break
					}
				}
				if matched {
					matches = append(matches, fence)
				}
			}
		}
		if len(matches) != 1 {
			return nil, nil, fmt.Errorf("authority line selector cardinality differs: %s", path)
		}
		for index := matches[0].first; index < matches[0].last; index++ {
			if prior, exists := owners[index]; exists &&
				prior.EntryIDSHA256 != entry.EntryIDSHA256 {
				return nil, nil, fmt.Errorf("authority line selector ownership overlaps: %s:%d",
					path, index+1)
			}
			owners[index] = entry
		}
	}
	documentDigest := sha256Hex(raw)
	bindings := make([]authorityLineBinding, 0)
	for index, framed := range lines {
		line := bytes.TrimSuffix(framed, []byte("\n"))
		visible := utf8.RuneCount(line)
		if visible <= maximum {
			continue
		}
		owner, exists := owners[index]
		if !exists {
			return nil, nil, fmt.Errorf("authority line is unbound: %s:%d", path, index+1)
		}
		if len(bindings) >= maxAuthorityLineBindings {
			return nil, nil, fmt.Errorf("authority line binding limit exceeded: %s", path)
		}
		bindings = append(bindings, authorityLineBinding{
			Path: path, DocumentSHA256: documentDigest,
			AuthorityEntryIDSHA256: owner.EntryIDSHA256,
			SelectorLines:          append([]string(nil), owner.SelectorLines...),
			LineNumber:             index + 1, VisibleCodePoints: visible,
			LineSHA256LF: sha256Hex(framed),
			ContentRole:  roleForAuthorityClass(owner.AuthorityClass),
		})
	}
	if len(bindings) == 0 {
		return nil, nil, nil
	}
	document := authorityLineBindingDocument{
		Path: path, DocumentSHA256: documentDigest, DocumentBytes: len(raw),
		LineCount: len(lines), BindingCount: len(bindings),
	}
	return &document, bindings, nil
}

func validateAuthorityLineDocument(
	profile *authorityLineNormalization,
	document authorityLineBindingDocument,
	raw []byte,
) error {
	if len(raw) != document.DocumentBytes || sha256Hex(raw) != document.DocumentSHA256 ||
		bytes.HasPrefix(raw, []byte{0xef, 0xbb, 0xbf}) || bytes.Contains(raw, []byte("\r")) ||
		!bytes.HasSuffix(raw, []byte("\n")) || !utf8.Valid(raw) ||
		bytes.Count(raw, []byte("\n")) != document.LineCount {
		return fmt.Errorf("authority line document framing differs: %s", document.Path)
	}
	if err := profile.validateDocument(raw, document.Path); err != nil {
		return err
	}
	return nil
}

func (profile *authorityLineNormalization) contains(character rune) bool {
	if profile == nil {
		return false
	}
	index := sort.Search(len(profile.Ranges), func(index int) bool {
		return profile.Ranges[index].End >= character
	})
	return index < len(profile.Ranges) && profile.Ranges[index].Start <= character
}

func (profile *authorityLineNormalization) validateDocument(raw []byte, path string) error {
	if profile == nil || !utf8.Valid(raw) {
		return fmt.Errorf("authority line normalization profile is unavailable: %s", path)
	}
	nonstarters := 0
	for _, character := range string(raw) {
		if character == '\n' {
			nonstarters = 0
			continue
		}
		if !profile.contains(character) {
			return fmt.Errorf(
				"authority line scalar is outside restricted NPSS: %s", path,
			)
		}
		for _, decomposed := range norm.NFKD.String(string(character)) {
			if norm.NFKD.PropertiesString(string(decomposed)).CCC() == 0 {
				nonstarters = 0
			} else {
				nonstarters++
				if nonstarters > authorityLineMaxNonstarters {
					return fmt.Errorf("authority line document is not stream-safe: %s", path)
				}
			}
		}
	}
	if !norm.NFC.IsNormal(raw) {
		return fmt.Errorf("authority line document is not NFC: %s", path)
	}
	return nil
}

func validateAuthorityLineRow(
	binding authorityLineBinding,
	raw []byte,
	maximum int,
) error {
	lines := bytes.SplitAfter(raw, []byte("\n"))
	if len(lines) > 0 && len(lines[len(lines)-1]) == 0 {
		lines = lines[:len(lines)-1]
	}
	if binding.LineNumber > len(lines) {
		return fmt.Errorf("authority line number is outside document: %s:%d",
			binding.Path, binding.LineNumber)
	}
	framed := lines[binding.LineNumber-1]
	line := bytes.TrimSuffix(framed, []byte("\n"))
	if utf8.RuneCount(line) != binding.VisibleCodePoints ||
		binding.VisibleCodePoints <= maximum || sha256Hex(framed) != binding.LineSHA256LF {
		return fmt.Errorf("authority line bytes differ: %s:%d",
			binding.Path, binding.LineNumber)
	}
	if !lineInsideAuthorityFence(lines, binding.LineNumber-1, binding.SelectorLines) {
		return fmt.Errorf("authority line is outside selected payload: %s:%d",
			binding.Path, binding.LineNumber)
	}
	return nil
}

func lineInsideAuthorityFence(lines [][]byte, target int, selectors []string) bool {
	matches := 0
	inside := false
	first := 0
	for index, line := range lines {
		if !inside && bytes.Equal(line, []byte("```text\n")) {
			inside, first = true, index+1
			continue
		}
		if inside && bytes.Equal(line, []byte("```\n")) {
			last := index
			for offset := first; offset+len(selectors) <= last; offset++ {
				matched := true
				for selectorIndex, selector := range selectors {
					if !bytes.Equal(
						lines[offset+selectorIndex], []byte(selector+"\n"),
					) {
						matched = false
						break
					}
				}
				if matched && target >= first && target < last {
					matches++
				}
			}
			inside = false
		}
	}
	return matches == 1
}

func (bindings *authorityLineBindings) allows(
	path string,
	lineNumber int,
	framed []byte,
	visible int,
) bool {
	if bindings == nil {
		return false
	}
	binding, ok := bindings.rows[path][lineNumber]
	return ok && binding.VisibleCodePoints == visible &&
		binding.LineSHA256LF == sha256Hex(framed)
}

func (bindings *authorityLineBindings) allowsLine(
	path string,
	lineNumber int,
	line []byte,
	visible int,
) bool {
	if bindings == nil {
		return false
	}
	binding, ok := bindings.rows[path][lineNumber]
	if !ok || binding.VisibleCodePoints != visible {
		return false
	}
	hash := sha256.New()
	_, _ = hash.Write(line)
	_, _ = hash.Write([]byte{'\n'})
	return binding.LineSHA256LF == hex.EncodeToString(hash.Sum(nil))
}

func (bindings *authorityLineBindings) wholeFile(path string, raw []byte) bool {
	return bindings.wholeFileDigest(path, sha256Hex(raw))
}

func (bindings *authorityLineBindings) hasWholeFileCandidate(path string) bool {
	if bindings == nil {
		return false
	}
	if _, ok := bindings.wholeFiles[path]; ok {
		return true
	}
	if filepath.Ext(path) != ".json" && filepath.Ext(path) != ".jcs" {
		return false
	}
	for _, exception := range digestBoundFileExceptions {
		if exception.Path == path {
			return true
		}
	}
	return false
}

func (bindings *authorityLineBindings) wholeFileDigest(path, actual string) bool {
	digest, ok := bindings.wholeFiles[path]
	if ok {
		return digest == actual
	}
	if filepath.Ext(path) != ".json" && filepath.Ext(path) != ".jcs" {
		return false
	}
	for _, exception := range digestBoundFileExceptions {
		if exception.Path == path {
			return exception.SHA256 == actual
		}
	}
	return false
}

func roleForAuthorityClass(class string) string {
	switch class {
	case "CANONICAL_PREIMAGE":
		return authorityLineCanonicalRole
	case "SECURITY_GRAPH_PROJECTION":
		return authorityLineGraphRole
	case "SECURITY_DEPENDENCY_BINDING":
		return authorityLineBindingRole
	default:
		return ""
	}
}

func validAuthorityLineRole(role string) bool {
	return role == authorityLineCanonicalRole || role == authorityLineGraphRole ||
		role == authorityLineBindingRole
}

func validAuthorityLineSelectors(selectors []string) bool {
	if len(selectors) < 1 || len(selectors) > maxAuthorityLineSelectorLines {
		return false
	}
	seen := map[string]bool{}
	for _, selector := range selectors {
		if selector == "" || len(selector) > maxAuthorityLineSelectorBytes ||
			seen[selector] {
			return false
		}
		seen[selector] = true
		for _, character := range selector {
			if character < 0x20 || character > 0x7e {
				return false
			}
		}
	}
	return true
}

func safeAuthorityLinePath(path string) bool {
	if path == "" || len(path) > 256 || strings.HasPrefix(path, "/") ||
		strings.Contains(path, "\\") {
		return false
	}
	for _, part := range strings.Split(path, "/") {
		if part == "" || part == "." || part == ".." {
			return false
		}
	}
	for _, character := range path {
		if character < 0x20 || character > 0x7e {
			return false
		}
	}
	return true
}

func readAuthorityLineRegular(cwd, relative string, maximum int) ([]byte, error) {
	reader, err := newAuthorityLineRepositoryReader(cwd)
	if err != nil {
		return nil, err
	}
	defer reader.close()
	capture, err := reader.capture(relative, maximum)
	if err != nil {
		return nil, err
	}
	return capture.Raw, nil
}

func newAuthorityLineRepositoryReader(cwd string) (
	*authorityLineRepositoryReader,
	error,
) {
	root, err := filepath.EvalSymlinks(cwd)
	if err != nil {
		return nil, err
	}
	root, err = filepath.Abs(root)
	if err != nil {
		return nil, err
	}
	fd, err := syscall.Open(
		root,
		syscall.O_RDONLY|syscall.O_CLOEXEC|syscall.O_NOFOLLOW|
			syscall.O_NONBLOCK|syscall.O_DIRECTORY,
		0,
	)
	if err != nil {
		return nil, err
	}
	var metadata syscall.Stat_t
	if err := syscall.Fstat(fd, &metadata); err != nil {
		syscall.Close(fd)
		return nil, err
	}
	if metadata.Mode&syscall.S_IFMT != syscall.S_IFDIR {
		syscall.Close(fd)
		return nil, fmt.Errorf("authority line retained root is not a directory")
	}
	identity, err := authorityLineIdentity(metadata)
	if err != nil {
		syscall.Close(fd)
		return nil, err
	}
	return &authorityLineRepositoryReader{rootFD: fd, rootIdentity: identity}, nil
}

func authorityLineIdentity(
	metadata syscall.Stat_t,
) (authorityLineFileIdentity, error) {
	if metadata.Size < 0 || metadata.Mtim.Sec < 0 || metadata.Ctim.Sec < 0 ||
		metadata.Mtim.Nsec < 0 || metadata.Mtim.Nsec > 999_999_999 ||
		metadata.Ctim.Nsec < 0 || metadata.Ctim.Nsec > 999_999_999 {
		return authorityLineFileIdentity{}, fmt.Errorf(
			"AUTHORITY_TIME_DOMAIN_UNREPRESENTABLE",
		)
	}
	return authorityLineFileIdentity{
		Dev: uint64(metadata.Dev), Ino: metadata.Ino, Mode: uint64(metadata.Mode),
		Nlink: uint64(metadata.Nlink), Size: uint64(metadata.Size),
		UID: uint64(metadata.Uid), GID: uint64(metadata.Gid),
		MtimeSec: uint64(metadata.Mtim.Sec), MtimeNsec: uint64(metadata.Mtim.Nsec),
		CtimeSec: uint64(metadata.Ctim.Sec), CtimeNsec: uint64(metadata.Ctim.Nsec),
	}, nil
}

func (reader *authorityLineRepositoryReader) close() {
	if reader != nil && reader.rootFD >= 0 {
		_ = syscall.Close(reader.rootFD)
		reader.rootFD = -1
	}
}

func (reader *authorityLineRepositoryReader) checkRoot() error {
	if reader == nil || reader.rootFD < 0 {
		return fmt.Errorf("authority line retained root is closed")
	}
	var metadata syscall.Stat_t
	if syscall.Fstat(reader.rootFD, &metadata) != nil {
		return fmt.Errorf("authority line retained root identity changed")
	}
	identity, err := authorityLineIdentity(metadata)
	if err != nil || identity != reader.rootIdentity {
		return fmt.Errorf("authority line retained root identity changed")
	}
	return nil
}

func safeAuthorityInventoryPath(path string) bool {
	if path == "." {
		return true
	}
	if path == "" || len(path) > maxAuthorityLineInventoryPath ||
		strings.HasPrefix(path, "/") || strings.Contains(path, "\\") {
		return false
	}
	parts := strings.Split(path, "/")
	if len(parts) > maxAuthorityLinePathComponents {
		return false
	}
	for _, part := range parts {
		if part == "" || part == "." || part == ".." {
			return false
		}
	}
	for _, character := range path {
		if character < 0x20 || character > 0x7e {
			return false
		}
	}
	return true
}

func (reader *authorityLineRepositoryReader) openChain(
	relative string,
	directory bool,
) ([]int, []authorityLineFileIdentity, error) {
	if !safeAuthorityInventoryPath(relative) || relative == "." {
		return nil, nil, fmt.Errorf("unsafe authority line input path: %q", relative)
	}
	components := strings.Split(relative, "/")
	fds := make([]int, 0, len(components))
	identities := make([]authorityLineFileIdentity, 0, len(components))
	parent := reader.rootFD
	closeAll := func() {
		for index := len(fds) - 1; index >= 0; index-- {
			_ = syscall.Close(fds[index])
		}
	}
	for index, component := range components {
		last := index == len(components)-1
		flags := syscall.O_RDONLY | syscall.O_CLOEXEC | syscall.O_NOFOLLOW |
			syscall.O_NONBLOCK
		if !last || directory {
			flags |= syscall.O_DIRECTORY
		}
		fd, err := syscall.Openat(parent, component, flags, 0)
		if err != nil {
			closeAll()
			return nil, nil, fmt.Errorf(
				"authority line descriptor-relative open/symlink failed: %s: %w",
				relative, err,
			)
		}
		fds = append(fds, fd)
		var metadata syscall.Stat_t
		if err := syscall.Fstat(fd, &metadata); err != nil {
			closeAll()
			return nil, nil, err
		}
		identity, identityErr := authorityLineIdentity(metadata)
		if identityErr != nil {
			closeAll()
			return nil, nil, identityErr
		}
		identities = append(identities, identity)
		if identity.Dev != reader.rootIdentity.Dev {
			closeAll()
			return nil, nil, fmt.Errorf("authority line input crosses filesystem: %s", relative)
		}
		kind := metadata.Mode & syscall.S_IFMT
		if (!last || directory) && kind != syscall.S_IFDIR {
			closeAll()
			return nil, nil, fmt.Errorf("authority line input ancestor is not a directory: %s", relative)
		}
		if last && !directory && (kind != syscall.S_IFREG || metadata.Nlink != 1) {
			closeAll()
			return nil, nil, fmt.Errorf("authority line input is not single-link regular: %s", relative)
		}
		parent = fd
	}
	return fds, identities, nil
}

func authorityLineCloseDescriptors(fds []int) {
	for index := len(fds) - 1; index >= 0; index-- {
		_ = syscall.Close(fds[index])
	}
}

func authorityLineDirectoryRows(
	relative string,
	identities []authorityLineFileIdentity,
	includeLeaf bool,
) []authorityLineDirectoryRow {
	components := strings.Split(relative, "/")
	limit := len(components) - 1
	if includeLeaf {
		limit = len(components)
	}
	rows := make([]authorityLineDirectoryRow, 0, limit)
	for index := 0; index < limit; index++ {
		rows = append(rows, authorityLineDirectoryRow{
			Path:     strings.Join(components[:index+1], "/"),
			Identity: identities[index],
		})
	}
	return rows
}

func (reader *authorityLineRepositoryReader) capture(
	relative string,
	maximum int,
) (authorityLineCapture, error) {
	return reader.captureRole(relative, maximum, "SOURCE")
}

func (reader *authorityLineRepositoryReader) captureRole(
	relative string,
	maximum int,
	role string,
) (authorityLineCapture, error) {
	if maximum < 0 {
		return authorityLineCapture{}, fmt.Errorf("authority line input limit is invalid")
	}
	fds, identities, err := reader.openChain(relative, false)
	if err != nil {
		return authorityLineCapture{}, err
	}
	defer authorityLineCloseDescriptors(fds)
	leaf := fds[len(fds)-1]
	opened := identities[len(identities)-1]
	if opened.Size > uint64(maximum) {
		return authorityLineCapture{}, fmt.Errorf("authority line input size exceeds limit: %s", relative)
	}
	raw := make([]byte, 0, int(opened.Size))
	buffer := make([]byte, 65_536)
	for len(raw) <= maximum {
		remaining := maximum + 1 - len(raw)
		if remaining < len(buffer) {
			buffer = buffer[:remaining]
		}
		count, readErr := syscall.Read(leaf, buffer)
		if count > 0 {
			raw = append(raw, buffer[:count]...)
		}
		if readErr != nil {
			return authorityLineCapture{}, readErr
		}
		if count == 0 {
			break
		}
	}
	var after syscall.Stat_t
	var afterIdentity authorityLineFileIdentity
	var identityErr error
	if syscall.Fstat(leaf, &after) != nil {
		identityErr = fmt.Errorf("authority line input fstat failed")
	} else {
		afterIdentity, identityErr = authorityLineIdentity(after)
	}
	if identityErr != nil || afterIdentity != opened || len(raw) > maximum ||
		uint64(len(raw)) != opened.Size {
		return authorityLineCapture{}, fmt.Errorf(
			"authority line input changed during capture: %s", relative,
		)
	}
	if authorityLineTestDuringCapture != nil {
		authorityLineTestDuringCapture(relative)
	}
	secondFDs, secondIdentities, err := reader.openChain(relative, false)
	if err != nil {
		return authorityLineCapture{}, err
	}
	authorityLineCloseDescriptors(secondFDs)
	if !reflect.DeepEqual(identities, secondIdentities) {
		return authorityLineCapture{}, fmt.Errorf(
			"authority line input path identity substitution: %s", relative,
		)
	}
	if err := reader.checkRoot(); err != nil {
		return authorityLineCapture{}, err
	}
	directories := authorityLineDirectoryRows(relative, identities, false)
	ancestorPaths := make([]string, len(directories))
	for index := range directories {
		ancestorPaths[index] = directories[index].Path
	}
	return authorityLineCapture{
		Path: relative, AncestorPaths: ancestorPaths, Directories: directories,
		Raw: raw, SHA256: sha256Hex(raw), Identity: opened, Role: role,
	}, nil
}

func (reader *authorityLineRepositoryReader) captureInventory(
	relative string,
	maximum int,
	cfg lineConfig,
) (authorityLineInventoryRow, []lineViolation, int, error) {
	if maximum < 0 || cfg.Authority == nil {
		return authorityLineInventoryRow{}, nil, 0,
			fmt.Errorf("authority line inventory limit or scanner is invalid")
	}
	fds, identities, err := reader.openChain(relative, false)
	if err != nil {
		return authorityLineInventoryRow{}, nil, 0, err
	}
	defer authorityLineCloseDescriptors(fds)
	leaf := fds[len(fds)-1]
	opened := identities[len(identities)-1]
	if opened.Size > uint64(maximum) {
		return authorityLineInventoryRow{}, nil, 0, fmt.Errorf(
			"authority line input size exceeds limit: %s", relative,
		)
	}

	digest := sha256.New()
	scanner := newAuthorityLineStreamScanner(relative, cfg)
	buffer := make([]byte, maxAuthorityLineStreamChunkBytes)
	var total uint64
	for {
		count, readErr := syscall.Read(leaf, buffer)
		if count > 0 {
			if uint64(count) > uint64(maximum)-total {
				return authorityLineInventoryRow{}, nil, 0, fmt.Errorf(
					"authority line input changed during capture: %s", relative,
				)
			}
			total += uint64(count)
			_, _ = digest.Write(buffer[:count])
			if err := scanner.write(buffer[:count]); err != nil {
				return authorityLineInventoryRow{}, nil, 0, err
			}
		}
		if readErr != nil {
			return authorityLineInventoryRow{}, nil, 0, readErr
		}
		if count == 0 {
			break
		}
	}

	var after syscall.Stat_t
	var afterIdentity authorityLineFileIdentity
	var identityErr error
	if syscall.Fstat(leaf, &after) != nil {
		identityErr = fmt.Errorf("authority line input fstat failed")
	} else {
		afterIdentity, identityErr = authorityLineIdentity(after)
	}
	if identityErr != nil || afterIdentity != opened || total != opened.Size {
		return authorityLineInventoryRow{}, nil, 0, fmt.Errorf(
			"authority line input changed during capture: %s", relative,
		)
	}
	digestHex := hex.EncodeToString(digest.Sum(nil))
	violations, manualIgnores, err := scanner.finish(digestHex)
	if err != nil {
		return authorityLineInventoryRow{}, nil, 0, err
	}
	if authorityLineTestDuringCapture != nil {
		authorityLineTestDuringCapture(relative)
	}
	secondFDs, secondIdentities, err := reader.openChain(relative, false)
	if err != nil {
		return authorityLineInventoryRow{}, nil, 0, err
	}
	authorityLineCloseDescriptors(secondFDs)
	if !reflect.DeepEqual(identities, secondIdentities) {
		return authorityLineInventoryRow{}, nil, 0, fmt.Errorf(
			"authority line input path identity substitution: %s", relative,
		)
	}
	if err := reader.checkRoot(); err != nil {
		return authorityLineInventoryRow{}, nil, 0, err
	}
	directories := authorityLineDirectoryRows(relative, identities, false)
	ancestorPaths := make([]string, len(directories))
	for index := range directories {
		ancestorPaths[index] = directories[index].Path
	}
	return authorityLineInventoryRow{
		Path: relative, AncestorPaths: ancestorPaths, Directories: directories,
		Identity: opened, SHA256: digestHex, Bytes: total, Role: "MAINTAINED_FILE",
	}, violations, manualIgnores, nil
}

func (reader *authorityLineRepositoryReader) acquirePublicationLock() (
	authorityLineCapture,
	int,
	error,
) {
	leaseStage := authorityLineLeaseNone
	capture, err := reader.captureRole(
		authorityLinePublicationLockPath, len(authorityLinePublicationLockBytes),
		"LEASE_TOKEN",
	)
	if err != nil || !bytes.Equal(capture.Raw, []byte(authorityLinePublicationLockBytes)) {
		if err == nil {
			err = fmt.Errorf("publication lock bytes differ")
		}
		return authorityLineCapture{}, -1, fmt.Errorf(
			"authority line publication lock: %w", err,
		)
	}
	fds, identities, err := reader.openChain(authorityLinePublicationLockPath, false)
	if err != nil {
		return authorityLineCapture{}, -1, err
	}
	leaf := fds[len(fds)-1]
	for index := len(fds) - 2; index >= 0; index-- {
		_ = syscall.Close(fds[index])
	}
	if identities[len(identities)-1] != capture.Identity {
		_ = syscall.Close(leaf)
		return authorityLineCapture{}, -1, fmt.Errorf(
			"authority line publication lock identity changed",
		)
	}
	if leaseStage, err = advanceAuthorityLineLease(
		leaseStage, authorityLineLeaseToken,
	); err != nil {
		_ = syscall.Close(leaf)
		return authorityLineCapture{}, -1, err
	}
	if err := syscall.Flock(leaf, syscall.LOCK_SH|syscall.LOCK_NB); err != nil {
		_ = syscall.Close(leaf)
		return authorityLineCapture{}, -1, fmt.Errorf("AUTHORITY_BUSY")
	}
	if leaseStage, err = advanceAuthorityLineLease(
		leaseStage, authorityLineLeaseRoot,
	); err != nil {
		_ = syscall.Flock(leaf, syscall.LOCK_UN)
		_ = syscall.Close(leaf)
		return authorityLineCapture{}, -1, err
	}
	if err := syscall.Flock(reader.rootFD, syscall.LOCK_SH|syscall.LOCK_NB); err != nil {
		_ = syscall.Flock(leaf, syscall.LOCK_UN)
		_ = syscall.Close(leaf)
		if errors.Is(err, syscall.EWOULDBLOCK) || errors.Is(err, syscall.EAGAIN) {
			return authorityLineCapture{}, -1, fmt.Errorf("AUTHORITY_BUSY")
		}
		return authorityLineCapture{}, -1, fmt.Errorf(
			"AUTHORITY_ROOT_LEASE_UNSUPPORTED: %w", err,
		)
	}
	current, err := reader.captureRole(
		authorityLinePublicationLockPath, len(authorityLinePublicationLockBytes),
		"LEASE_TOKEN",
	)
	if err != nil || !authorityLineCaptureEqual(capture, current) {
		_ = syscall.Flock(reader.rootFD, syscall.LOCK_UN)
		_ = syscall.Flock(leaf, syscall.LOCK_UN)
		_ = syscall.Close(leaf)
		return authorityLineCapture{}, -1, fmt.Errorf(
			"AUTHORITY_LOCK_NAMESPACE_CHANGED",
		)
	}
	return capture, leaf, nil
}

type authorityLineDirectoryEntry struct {
	name string
	mode os.FileMode
}

type authorityLineDirectoryAccumulator struct {
	rows      map[string]authorityLineFileIdentity
	pathBytes int
}

func newAuthorityLineDirectoryAccumulator() *authorityLineDirectoryAccumulator {
	return &authorityLineDirectoryAccumulator{
		rows: map[string]authorityLineFileIdentity{},
	}
}

func (manifest *authorityLineDirectoryAccumulator) add(
	row authorityLineDirectoryRow,
) error {
	if prior, ok := manifest.rows[row.Path]; ok {
		if prior != row.Identity {
			return fmt.Errorf("authority line directory identity split: %s", row.Path)
		}
		return nil
	}
	if len(manifest.rows) >= maxAuthorityLineDirectoryRows {
		return fmt.Errorf("authority line directory count exceeds limit")
	}
	if manifest.pathBytes+len(row.Path) > maxAuthorityLineDirectoryPathBytes {
		return fmt.Errorf("authority line directory path bytes exceed limit")
	}
	manifest.rows[row.Path] = row.Identity
	manifest.pathBytes += len(row.Path)
	return nil
}

func (manifest *authorityLineDirectoryAccumulator) addAll(
	rows []authorityLineDirectoryRow,
) error {
	for _, row := range rows {
		if err := manifest.add(row); err != nil {
			return err
		}
	}
	return nil
}

func (manifest *authorityLineDirectoryAccumulator) sortedRows() []authorityLineDirectoryRow {
	paths := make([]string, 0, len(manifest.rows))
	for path := range manifest.rows {
		paths = append(paths, path)
	}
	sort.Strings(paths)
	rows := make([]authorityLineDirectoryRow, 0, len(paths))
	for _, path := range paths {
		rows = append(rows, authorityLineDirectoryRow{
			Path: path, Identity: manifest.rows[path],
		})
	}
	return rows
}

func (reader *authorityLineRepositoryReader) readDirectory(
	relative string,
) ([]authorityLineDirectoryEntry, []authorityLineDirectoryRow, error) {
	var fd int
	var directoryRows []authorityLineDirectoryRow
	if relative == "." {
		duplicate, err := syscall.Openat(
			reader.rootFD,
			".",
			syscall.O_RDONLY|syscall.O_DIRECTORY|syscall.O_CLOEXEC|syscall.O_NOFOLLOW,
			0,
		)
		if err != nil {
			return nil, nil, err
		}
		fd = duplicate
	} else {
		fds, identities, err := reader.openChain(relative, true)
		if err != nil {
			return nil, nil, err
		}
		directoryRows = authorityLineDirectoryRows(relative, identities, true)
		fd = fds[len(fds)-1]
		for index := len(fds) - 2; index >= 0; index-- {
			_ = syscall.Close(fds[index])
		}
	}
	file := os.NewFile(uintptr(fd), relative)
	if file == nil {
		_ = syscall.Close(fd)
		return nil, nil, fmt.Errorf("authority line directory descriptor is invalid")
	}
	result := make([]authorityLineDirectoryEntry, 0, 256)
	for {
		entries, readErr := file.ReadDir(256)
		for _, entry := range entries {
			if len(result) >= maxAuthorityLineDirectoryEntries {
				_ = file.Close()
				return nil, nil, fmt.Errorf(
					"authority line directory entry count exceeds limit",
				)
			}
			result = append(result, authorityLineDirectoryEntry{
				name: entry.Name(), mode: entry.Type(),
			})
		}
		if errors.Is(readErr, io.EOF) {
			break
		}
		if readErr != nil {
			_ = file.Close()
			return nil, nil, readErr
		}
	}
	if err := file.Close(); err != nil {
		return nil, nil, err
	}
	sort.Slice(result, func(i, j int) bool { return result[i].name < result[j].name })
	return result, directoryRows, nil
}

func (reader *authorityLineRepositoryReader) snapshot(
	cfg lineConfig,
	authorityCaptures map[string]authorityLineCapture,
) (authorityLineInventory, error) {
	var inventory authorityLineInventory
	directories := newAuthorityLineDirectoryAccumulator()
	transaction, err := newAuthorityLineTransactionAccumulator(
		authorityLineDefaultTransactionLimits,
		authorityCaptures,
	)
	if err != nil {
		return authorityLineInventory{}, err
	}
	seen := map[string]bool{}
	var walk func(string) error
	walk = func(directory string) error {
		entries, directoryRows, err := reader.readDirectory(directory)
		if err != nil {
			return err
		}
		if err := directories.addAll(directoryRows); err != nil {
			return err
		}
		for _, entry := range entries {
			relative := entry.name
			if directory != "." {
				relative = directory + "/" + entry.name
			}
			if !safeAuthorityInventoryPath(relative) {
				return fmt.Errorf("authority line inventory path is unsafe: %q", relative)
			}
			if entry.mode&os.ModeSymlink != 0 {
				return fmt.Errorf("authority line inventory contains symlink: %s", relative)
			}
			isDirectory := entry.mode.IsDir()
			if entry.mode == 0 {
				fds, _, directoryErr := reader.openChain(relative, true)
				if directoryErr == nil {
					authorityLineCloseDescriptors(fds)
					isDirectory = true
				} else if !errors.Is(directoryErr, syscall.ENOTDIR) {
					return directoryErr
				}
			}
			if isDirectory {
				if shouldSkipDir(relative, entry.name, cfg) {
					continue
				}
				if err := walk(relative); err != nil {
					return err
				}
				continue
			}
			if shouldSkipPath(relative, cfg) || !isMaintainedFile(relative, cfg) {
				continue
			}
			if seen[relative] {
				return fmt.Errorf("authority line inventory path is duplicated: %s", relative)
			}
			maximum, budgetErr := transaction.maximumFor(
				relative,
				maxAuthorityLineInventoryFile,
			)
			if budgetErr != nil {
				return budgetErr
			}
			row, violations, manualIgnores, err := reader.captureInventory(
				relative, maximum, cfg,
			)
			if err != nil {
				if maximum < maxAuthorityLineInventoryFile {
					return fmt.Errorf(
						"authority line transaction file bytes exceed limit: %w",
						err,
					)
				}
				return err
			}
			if err := transaction.addInventory(row); err != nil {
				return err
			}
			if err := directories.addAll(row.Directories); err != nil {
				return err
			}
			if len(violations) > maxAuthorityLineRetainedViolations-
				len(inventory.Violations) {
				return fmt.Errorf(
					"authority line violation count exceeds limit: count>%d limit=%d",
					len(inventory.Violations)+len(violations),
					maxAuthorityLineRetainedViolations,
				)
			}
			if manualIgnores > maxAuthorityLineRetainedViolations-
				inventory.ManualIgnores {
				return fmt.Errorf("authority line manual ignore count exceeds limit")
			}
			seen[relative] = true
			inventory.Rows = append(inventory.Rows, row)
			inventory.Violations = append(inventory.Violations, violations...)
			inventory.ManualIgnores += manualIgnores
		}
		return nil
	}
	for _, root := range cfg.Roots {
		if !safeAuthorityInventoryPath(root) {
			return authorityLineInventory{}, fmt.Errorf(
				"authority line scan root is unsafe: %q", root,
			)
		}
		if err := walk(root); err != nil {
			return authorityLineInventory{}, err
		}
	}
	sort.Slice(inventory.Rows, func(i, j int) bool {
		return inventory.Rows[i].Path < inventory.Rows[j].Path
	})
	inventory.Directories = directories.sortedRows()
	if cfg.Authority == nil || cfg.Authority.exactFixtures == nil {
		return authorityLineInventory{}, fmt.Errorf(
			"exact fixture authority is not configured",
		)
	}
	fileDigests := make(map[string]string, len(inventory.Rows))
	for _, row := range inventory.Rows {
		fileDigests[row.Path] = row.SHA256
	}
	inventory.Violations, err = cfg.Authority.exactFixtures.FilterSnapshot(
		inventory.Violations,
		fileDigests,
		cfg.Roots,
	)
	if err != nil {
		return authorityLineInventory{}, err
	}
	if cfg.Authority.machineArtifacts == nil {
		return authorityLineInventory{}, fmt.Errorf(
			"machine-artifact authority is not configured",
		)
	}
	machineSnapshot := make([]machineArtifactSnapshotRow, 0)
	for _, row := range inventory.Rows {
		if cfg.Authority.machineArtifacts.IsRegisteredPath(row.Path) {
			machineSnapshot = append(machineSnapshot, machineArtifactSnapshotRow{
				Path: row.Path, SHA256: row.SHA256, Bytes: row.Bytes,
			})
		}
	}
	if err := cfg.Authority.machineArtifacts.VerifySnapshot(
		cfg.Roots,
		machineSnapshot,
	); err != nil {
		return authorityLineInventory{}, err
	}
	machineFiltered := inventory.Violations[:0]
	for _, violation := range inventory.Violations {
		if !cfg.Authority.machineArtifacts.IsRegisteredPath(violation.Path) {
			machineFiltered = append(machineFiltered, violation)
		}
	}
	inventory.Violations = machineFiltered
	return inventory, nil
}

func authorityLineCaptureEqual(left, right authorityLineCapture) bool {
	return authorityLineCaptureStateEqual(left, right) && left.Role == right.Role
}

func authorityLineCaptureStateEqual(left, right authorityLineCapture) bool {
	return authorityLineFileStateEqual(
		authorityLineStateFromCapture(left),
		authorityLineStateFromCapture(right),
	) &&
		bytes.Equal(left.Raw, right.Raw)
}

func authorityLineInventoryRowEqual(
	left, right authorityLineInventoryRow,
) bool {
	return left.Role == right.Role && authorityLineFileStateEqual(
		authorityLineStateFromInventory(left),
		authorityLineStateFromInventory(right),
	)
}

func authorityLineInventoryEqual(left, right authorityLineInventory) bool {
	if len(left.Rows) != len(right.Rows) ||
		!reflect.DeepEqual(left.Directories, right.Directories) {
		return false
	}
	for index := range left.Rows {
		if !authorityLineInventoryRowEqual(left.Rows[index], right.Rows[index]) {
			return false
		}
	}
	return true
}

func authorityLineBuildDirectoryManifest(
	captures map[string]authorityLineCapture,
	inventory authorityLineInventory,
) ([]authorityLineDirectoryRow, error) {
	manifest := newAuthorityLineDirectoryAccumulator()
	paths := make([]string, 0, len(captures))
	for path := range captures {
		paths = append(paths, path)
	}
	sort.Strings(paths)
	for _, path := range paths {
		if err := manifest.addAll(captures[path].Directories); err != nil {
			return nil, err
		}
	}
	if err := manifest.addAll(inventory.Directories); err != nil {
		return nil, err
	}
	return manifest.sortedRows(), nil
}

func authorityLineManifestWriteString(buffer *bytes.Buffer, value string) error {
	if len(value) > int(^uint32(0)) || !safeAuthorityInventoryPath(value) {
		return fmt.Errorf("authority line transaction manifest string is unsafe")
	}
	if err := binary.Write(buffer, binary.BigEndian, uint32(len(value))); err != nil {
		return err
	}
	_, err := buffer.WriteString(value)
	return err
}

func authorityLineManifestWriteIdentity(
	buffer *bytes.Buffer,
	identity authorityLineFileIdentity,
) error {
	values := [...]uint64{
		identity.Dev, identity.Ino, identity.Mode, identity.Nlink, identity.Size,
		identity.UID, identity.GID, identity.MtimeSec, identity.MtimeNsec,
		identity.CtimeSec, identity.CtimeNsec,
	}
	for _, value := range values {
		if err := binary.Write(buffer, binary.BigEndian, value); err != nil {
			return err
		}
	}
	return nil
}

func authorityLineTransactionManifestSHA256(
	root authorityLineFileIdentity,
	captures map[string]authorityLineCapture,
	inventory authorityLineInventory,
) (string, error) {
	transaction, err := newAuthorityLineTransactionAccumulator(
		authorityLineDefaultTransactionLimits,
		captures,
	)
	if err != nil {
		return "", err
	}
	for _, row := range inventory.Rows {
		if err := transaction.addInventory(row); err != nil {
			return "", err
		}
	}
	directories, err := authorityLineBuildDirectoryManifest(captures, inventory)
	if err != nil {
		return "", err
	}
	type manifestFile struct {
		state authorityLineFileState
		role  string
	}
	files := make(map[string]manifestFile, len(inventory.Rows)+len(captures))
	for _, row := range inventory.Rows {
		files[row.Path] = manifestFile{
			state: authorityLineStateFromInventory(row), role: "INVENTORY",
		}
	}
	for path, capture := range captures {
		state := authorityLineStateFromCapture(capture)
		if prior, ok := files[path]; ok &&
			!authorityLineFileStateEqual(prior.state, state) {
			return "", fmt.Errorf(
				"authority line transaction manifest file split: %s", path,
			)
		}
		files[path] = manifestFile{state: state, role: capture.Role}
	}
	paths := make([]string, 0, len(files))
	for path := range files {
		paths = append(paths, path)
	}
	sort.Strings(paths)
	buffer := bytes.NewBufferString(authorityLineTransactionManifestDomain)
	if err := authorityLineManifestWriteIdentity(buffer, root); err != nil {
		return "", err
	}
	if err := binary.Write(buffer, binary.BigEndian, uint32(len(directories))); err != nil {
		return "", err
	}
	directorySet := make(map[string]struct{}, len(directories))
	for _, row := range directories {
		directorySet[row.Path] = struct{}{}
		if err := authorityLineManifestWriteString(buffer, row.Path); err != nil {
			return "", err
		}
		if err := authorityLineManifestWriteIdentity(buffer, row.Identity); err != nil {
			return "", err
		}
	}
	if err := binary.Write(buffer, binary.BigEndian, uint32(len(paths))); err != nil {
		return "", err
	}
	for _, path := range paths {
		file := files[path]
		state := file.state
		if err := authorityLineManifestWriteString(buffer, path); err != nil {
			return "", err
		}
		if err := authorityLineManifestWriteString(buffer, file.role); err != nil {
			return "", err
		}
		if err := binary.Write(
			buffer, binary.BigEndian, uint32(len(state.AncestorPaths)),
		); err != nil {
			return "", err
		}
		for _, ancestor := range state.AncestorPaths {
			if _, ok := directorySet[ancestor]; !ok {
				return "", fmt.Errorf(
					"authority line transaction manifest lacks ancestor: %s:%s",
					path, ancestor,
				)
			}
			if err := authorityLineManifestWriteString(buffer, ancestor); err != nil {
				return "", err
			}
		}
		if err := authorityLineManifestWriteIdentity(buffer, state.Identity); err != nil {
			return "", err
		}
		if err := binary.Write(buffer, binary.BigEndian, state.Bytes); err != nil {
			return "", err
		}
		digest, err := hex.DecodeString(state.SHA256)
		if err != nil || len(digest) != sha256.Size {
			return "", fmt.Errorf(
				"authority line transaction manifest digest is invalid: %s", path,
			)
		}
		if _, err := buffer.Write(digest); err != nil {
			return "", err
		}
	}
	return sha256Hex(buffer.Bytes()), nil
}

func (bindings *authorityLineBindings) verifyLockAndRoot() error {
	if bindings == nil || bindings.reader == nil || bindings.lockFD < 0 ||
		!bindings.rootLeaseHeld {
		return fmt.Errorf("authority line transaction is closed")
	}
	if err := bindings.reader.checkRoot(); err != nil {
		return err
	}
	var metadata syscall.Stat_t
	if syscall.Fstat(bindings.lockFD, &metadata) != nil {
		return fmt.Errorf("authority line publication lock identity changed")
	}
	identity, identityErr := authorityLineIdentity(metadata)
	if identityErr != nil || identity != bindings.lockIdentity || metadata.Nlink != 1 {
		return fmt.Errorf("authority line publication lock identity changed")
	}
	raw := make([]byte, len(authorityLinePublicationLockBytes))
	count, err := syscall.Pread(bindings.lockFD, raw, 0)
	if err != nil || count != len(raw) ||
		!bytes.Equal(raw, []byte(authorityLinePublicationLockBytes)) {
		return fmt.Errorf("authority line publication lock bytes changed")
	}
	current, err := bindings.reader.captureRole(
		authorityLinePublicationLockPath,
		len(authorityLinePublicationLockBytes),
		"LEASE_TOKEN",
	)
	if err != nil || !authorityLineCaptureEqual(bindings.lockCapture, current) {
		return fmt.Errorf("AUTHORITY_LOCK_NAMESPACE_CHANGED")
	}
	return nil
}

func (bindings *authorityLineBindings) verifyAuthorityCurrent() error {
	if err := bindings.verifyLockAndRoot(); err != nil {
		return err
	}
	paths := make([]string, 0, len(bindings.authorityCaptures))
	for path := range bindings.authorityCaptures {
		paths = append(paths, path)
	}
	sort.Strings(paths)
	for _, path := range paths {
		initial := bindings.authorityCaptures[path]
		current, err := bindings.reader.captureRole(
			path, len(initial.Raw), initial.Role,
		)
		if err != nil || !authorityLineCaptureEqual(initial, current) {
			return fmt.Errorf("authority line authority capture changed: %s", path)
		}
	}
	return bindings.verifyLockAndRoot()
}

func (bindings *authorityLineBindings) verifyInitialAuthorityInventory() error {
	rows := make(map[string]authorityLineInventoryRow, len(bindings.inventory.Rows))
	for _, row := range bindings.inventory.Rows {
		rows[row.Path] = row
	}
	for path, initial := range bindings.authorityCaptures {
		if current, ok := rows[path]; ok &&
			!authorityLineFileStateEqual(
				authorityLineStateFromCapture(initial),
				authorityLineStateFromInventory(current),
			) {
			return fmt.Errorf("authority line initial inventory differs: %s", path)
		}
	}
	return bindings.verifyAuthorityCurrent()
}

func (bindings *authorityLineBindings) verifyFinal(cfg lineConfig) error {
	for pass := 0; pass < 2; pass++ {
		if err := bindings.verifyInventoryPass(cfg, fmt.Sprintf("final pass %d", pass+1)); err != nil {
			return err
		}
		if pass == 0 && authorityLineTestBetweenFinalPasses != nil {
			authorityLineTestBetweenFinalPasses()
		}
	}
	return nil
}

func (bindings *authorityLineBindings) verifyVerdict(cfg lineConfig) error {
	if err := bindings.verifyInventoryPass(cfg, "verdict"); err != nil {
		return err
	}
	if authorityLineTestAtVerdict != nil {
		authorityLineTestAtVerdict()
	}
	return bindings.verifyLockAndRoot()
}

func (bindings *authorityLineBindings) verifyInventoryPass(
	cfg lineConfig,
	label string,
) error {
	current, err := bindings.reader.snapshot(cfg, bindings.authorityCaptures)
	if err != nil {
		return fmt.Errorf("authority line %s inventory: %w", label, err)
	}
	if !authorityLineInventoryEqual(bindings.inventory, current) {
		return fmt.Errorf("authority line %s inventory differs", label)
	}
	if err := bindings.verifyAuthorityCurrent(); err != nil {
		return err
	}
	manifest, err := authorityLineBuildDirectoryManifest(
		bindings.authorityCaptures, current,
	)
	if err != nil || !reflect.DeepEqual(bindings.directoryManifest, manifest) {
		return fmt.Errorf("authority line %s directory manifest differs", label)
	}
	digest, err := authorityLineTransactionManifestSHA256(
		bindings.reader.rootIdentity,
		bindings.authorityCaptures,
		current,
	)
	if err != nil || digest != bindings.initialManifestSHA256 {
		return fmt.Errorf("authority line %s transaction manifest differs", label)
	}
	return bindings.verifyLockAndRoot()
}

func (bindings *authorityLineBindings) Close() {
	if bindings == nil {
		return
	}
	if bindings.lockFD >= 0 {
		if bindings.rootLeaseHeld && bindings.reader != nil {
			_ = syscall.Flock(bindings.reader.rootFD, syscall.LOCK_UN)
			bindings.rootLeaseHeld = false
		}
		_ = syscall.Flock(bindings.lockFD, syscall.LOCK_UN)
		_ = syscall.Close(bindings.lockFD)
		bindings.lockFD = -1
	}
	if bindings.reader != nil {
		bindings.reader.close()
		bindings.reader = nil
	}
}

func isLowerSHA256(value string) bool {
	if len(value) != 64 {
		return false
	}
	_, err := hex.DecodeString(value)
	return err == nil && strings.ToLower(value) == value
}

func sha256Hex(raw []byte) string {
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

func validateAuthorityLineJCS(raw []byte, maximum int) error {
	if len(raw) == 0 || len(raw) > maximum || bytes.HasSuffix(raw, []byte("\n")) ||
		bytes.Contains(raw, []byte("\r")) {
		return fmt.Errorf("JCS framing differs")
	}
	var value any
	if err := strictjson.DecodeExtensible(raw, &value, authorityLineJSONLimits()); err != nil {
		return err
	}
	canonical, err := marshalAuthorityLineJCS(value)
	if err != nil || !bytes.Equal(canonical, raw) {
		return fmt.Errorf("JCS canonical bytes differ")
	}
	return nil
}

func marshalAuthorityLineJCS(value any) ([]byte, error) {
	raw, err := json.Marshal(value)
	if err != nil {
		return nil, err
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	var generic any
	if err := decoder.Decode(&generic); err != nil {
		return nil, err
	}
	var output bytes.Buffer
	if err := writeAuthorityLineJCS(&output, generic); err != nil {
		return nil, err
	}
	return output.Bytes(), nil
}

func writeAuthorityLineJCS(output *bytes.Buffer, value any) error {
	switch typed := value.(type) {
	case nil:
		return fmt.Errorf("authority line JCS forbids null")
	case bool:
		if typed {
			output.WriteString("true")
		} else {
			output.WriteString("false")
		}
	case string:
		if err := writeAuthorityLineJCSString(output, typed); err != nil {
			return err
		}
	case json.Number:
		text := typed.String()
		if strings.ContainsAny(text, ".eE-") {
			return fmt.Errorf("authority line JCS accepts nonnegative integers only")
		}
		value, err := strconv.ParseUint(text, 10, 64)
		if err != nil || value > maxAuthorityLineIJSONInteger {
			return fmt.Errorf("authority line JCS integer is outside I-JSON")
		}
		output.WriteString(text)
	case []any:
		output.WriteByte('[')
		for index, item := range typed {
			if index > 0 {
				output.WriteByte(',')
			}
			if err := writeAuthorityLineJCS(output, item); err != nil {
				return err
			}
		}
		output.WriteByte(']')
	case map[string]any:
		keys := make([]string, 0, len(typed))
		for key := range typed {
			for _, character := range key {
				if character < 0x20 || character > 0x7e {
					return fmt.Errorf("authority line JCS object key is not printable ASCII")
				}
			}
			keys = append(keys, key)
		}
		sort.Strings(keys)
		output.WriteByte('{')
		for index, key := range keys {
			if index > 0 {
				output.WriteByte(',')
			}
			if err := writeAuthorityLineJCSString(output, key); err != nil {
				return err
			}
			output.WriteByte(':')
			if err := writeAuthorityLineJCS(output, typed[key]); err != nil {
				return err
			}
		}
		output.WriteByte('}')
	default:
		return fmt.Errorf("authority line JCS unsupported value %T", value)
	}
	return nil
}

func writeAuthorityLineJCSString(output *bytes.Buffer, value string) error {
	output.WriteByte('"')
	for _, character := range value {
		if character < 0x20 || character > 0x7e {
			return fmt.Errorf("authority line JCS string is not printable ASCII")
		}
		switch character {
		case '"', '\\':
			output.WriteByte('\\')
			output.WriteRune(character)
		default:
			output.WriteRune(character)
		}
	}
	output.WriteByte('"')
	return nil
}
