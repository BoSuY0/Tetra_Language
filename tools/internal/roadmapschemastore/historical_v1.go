package roadmapschemastore

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"strings"
	"sync"
)

const (
	historicalSchema   = "tetra.v1.roadmap.historical-schema-store.v5"
	historicalMode     = "HISTORICAL_V1"
	casPrefix          = "docs/contracts/release/archive/roadmap-schema-v1/objects/sha256"
	archiveByteLimit   = uint64(234881024)
	captureReceiptPath = "docs/contracts/release/archive/" +
		"v1-roadmap-historical-capture-receipt.v4.json"
	failedReceiptPath = "docs/contracts/release/archive/" +
		"v1-roadmap-historical-capture-receipt.v3.json"
	failedManifestPath = "docs/contracts/release/archive/" +
		"v1-roadmap-historical-schema-store.v4.json"
	casLockPath = casPrefix + "/.historical-capture-create.v1.lock"
)

var historicalControllerSources = [...]struct {
	role string
	path string
}{
	{"ENTRYPOINT", "scripts/release/v1_0/build-roadmap-schema-closure-v5.py"},
	{"SCHEMA_STORE_HELPER", "scripts/release/v1_0/roadmap_schema_stores_v2.py"},
}

var historicalTemplateInputs = [...]struct {
	role string
	path string
	mode os.FileMode
}{
	{
		"PREDECESSOR_RECEIPT_SCHEMA",
		"docs/contracts/release/archive/" +
			"v1-roadmap-historical-capture-receipt.v3.schema.json",
		0644,
	},
	{"PREDECESSOR_RECEIPT", failedReceiptPath, 0444},
	{
		"PREDECESSOR_MANIFEST_SCHEMA",
		"docs/contracts/release/archive/" +
			"v1-roadmap-historical-schema-store.v4.schema.json",
		0644,
	},
	{"PREDECESSOR_MANIFEST", failedManifestPath, 0444},
}

var historicalMemberPaths = [...]string{
	"docs/contracts/release/v1-roadmap-execution-kernel.v1.schema.json",
	"docs/contracts/release/v1-roadmap-execution-receipts.v1.schema.json",
	"docs/contracts/release/v1-roadmap-json-resolution.v1.schema.json",
	"docs/contracts/release/v1-roadmap-output-content-registry.v1.schema.json",
	"docs/contracts/release/v1-roadmap-proof-cases.v1.schema.json",
	"docs/contracts/release/v1-roadmap-proof-registry.v1.schema.json",
}

const historicalFixturePath = "docs/contracts/release/v1-roadmap-json-resolution.v1.json"

// HistoricalMemberV1 is the immutable archived schema-member ABI.
type HistoricalMemberV1 struct {
	Ordinal                 uint64 `json:"ordinal"`
	OriginalPath            string `json:"original_path"`
	SchemaID                string `json:"schema_id"`
	RootSchemaIdentity      string `json:"root_schema_identity"`
	SourceObservationID     string `json:"source_observation_id"`
	ArchiveObjectID         string `json:"archive_object_id"`
	ArchiveObjectPath       string `json:"archive_object_path"`
	PayloadBytesU64         uint64 `json:"payload_bytes_u64"`
	PayloadSHA256           string `json:"payload_sha256"`
	CaptureReceiptID        string `json:"capture_receipt_id"`
	ResolvedRefSetID        string `json:"resolved_ref_set_id"`
	RetainedDefinitionSetID string `json:"retained_definition_set_id"`
	AdvancedDefinitionSetID string `json:"advanced_definition_set_id"`
	MemberID                string `json:"member_id"`
}

// HistoricalFixtureV1 is the one immutable JSON-resolution-v1 fixture row.
type HistoricalFixtureV1 struct {
	Ordinal             uint64 `json:"ordinal"`
	OriginalPath        string `json:"original_path"`
	SchemaIdentity      string `json:"schema_identity"`
	SourceObservationID string `json:"source_observation_id"`
	ArchiveObjectID     string `json:"archive_object_id"`
	ArchiveObjectPath   string `json:"archive_object_path"`
	PayloadBytesU64     uint64 `json:"payload_bytes_u64"`
	PayloadSHA256       string `json:"payload_sha256"`
	CaptureReceiptID    string `json:"capture_receipt_id"`
	SemanticID          string `json:"semantic_id"`
	FixtureID           string `json:"fixture_id"`
}

type historicalManifest struct {
	Schema                  string                `json:"schema"`
	Mode                    string                `json:"mode"`
	Generation              uint64                `json:"generation"`
	MemberCount             uint64                `json:"member_count"`
	Members                 []HistoricalMemberV1  `json:"members"`
	FixtureCount            uint64                `json:"fixture_count"`
	Fixtures                []HistoricalFixtureV1 `json:"fixtures"`
	AbsenceCount            uint64                `json:"absence_count"`
	AbsenceRows             []any                 `json:"absence_rows"`
	ArchiveRootID           string                `json:"archive_root_id"`
	SourceManifestID        string                `json:"source_manifest_id"`
	ArchiveObjectSetID      string                `json:"archive_object_set_id"`
	MemberSetID             string                `json:"member_set_id"`
	FixtureSetID            string                `json:"fixture_set_id"`
	AbsenceSetID            string                `json:"absence_set_id"`
	CaptureReceiptID        string                `json:"capture_receipt_id"`
	CaptureReceiptRawSHA256 string                `json:"capture_receipt_raw_sha256"`
	CaptureReceiptSchema    string                `json:"capture_receipt_schema"`
	FailedReceiptSHA256     string                `json:"failed_candidate_receipt_sha256"`
	FailedManifestSHA256    string                `json:"failed_candidate_manifest_sha256"`
	ControllerSourceSetID   string                `json:"controller_source_set_id"`
	TemplateInputSetID      string                `json:"template_input_set_id"`
	ProducerInputSetID      string                `json:"producer_input_set_id"`
	CaptureResultSetID      string                `json:"capture_result_set_id"`
	EntrypointAuthoritySHA  string                `json:"entrypoint_authority_sha256"`
	Nonclaims               []string              `json:"nonclaims"`
	StoreID                 string                `json:"store_id"`
}

type historicalCaptureReceipt struct {
	Schema                       string   `json:"schema"`
	CandidateGeneration          uint64   `json:"candidate_generation"`
	PredecessorReceiptID         string   `json:"predecessor_capture_receipt_id"`
	PredecessorReceiptRawSHA256  string   `json:"predecessor_capture_receipt_raw_sha256"`
	FailedManifestRawSHA256      string   `json:"failed_candidate_manifest_raw_sha256"`
	ControllerIdentityID         string   `json:"controller_identity_id"`
	InitialControllerSourceSetID string   `json:"initial_controller_source_set_id"`
	FinalControllerSourceSetID   string   `json:"final_controller_source_set_id"`
	TemplateInputSetID           string   `json:"template_input_set_id"`
	ProducerInputSetID           string   `json:"producer_input_set_id"`
	CaptureResultSetID           string   `json:"capture_result_set_id"`
	EntrypointAuthoritySHA       string   `json:"entrypoint_authority_sha256"`
	CaptureContextID             string   `json:"capture_context_id"`
	ArchiveRootID                string   `json:"archive_root_id"`
	InitialSourceSetID           string   `json:"initial_source_set_id"`
	FinalSourceSetID             string   `json:"final_source_set_id"`
	ArchiveObjectSetID           string   `json:"archive_object_set_id"`
	MemberCount                  uint64   `json:"member_count"`
	FixtureCount                 uint64   `json:"fixture_count"`
	AbsenceCount                 uint64   `json:"absence_count"`
	ObjectCount                  uint64   `json:"object_count"`
	PayloadBytesU64              uint64   `json:"payload_bytes_u64"`
	SourceModeProfileID          string   `json:"source_mode_profile_id"`
	SharedLeaseSetID             string   `json:"shared_lease_set_id"`
	CASLockAnchorID              string   `json:"cas_lock_anchor_id"`
	DurabilitySteps              []string `json:"durability_steps"`
	Result                       string   `json:"result"`
	Nonclaims                    []string `json:"nonclaims"`
	CaptureReceiptID             string   `json:"capture_receipt_id"`
}

// HistoricalV1 intentionally has no promotion, seal, install, or conversion API.
type HistoricalV1 struct {
	root     *os.File
	manifest historicalManifest
	mu       sync.RWMutex
}

// HistoricalV1Authority is the external authority-publication boundary for
// active v5 manifest bytes and its external entrypoint/controller authority.
type HistoricalV1Authority struct {
	ManifestSHA256        string
	StoreID               string
	ControllerSourceSetID string
	EntrypointSHA256      string
}

// HistoricalV1ReplayResult is the closed, permanently non-promotable PASS ABI.
type HistoricalV1ReplayResult struct {
	Schema              string `json:"schema"`
	HistoricalStoreID   string `json:"historical_store_id"`
	ArchiveObjectID     string `json:"archive_object_id"`
	OriginalPath        string `json:"original_path"`
	InstanceSHA256      string `json:"instance_sha256"`
	AggregateSchemaID   string `json:"aggregate_schema_id"`
	ReplayResult        string `json:"replay_result"`
	DiagnosticSetSHA256 string `json:"diagnostic_set_sha256"`
	PromotionEligible   bool   `json:"promotion_eligible"`
	SealEligible        bool   `json:"seal_eligible"`
	ResultID            string `json:"result_id"`
}

// StoreID returns the independently reconstructed historical store identity.
func (store *HistoricalV1) StoreID() string { return store.manifest.StoreID }

// Close releases the root descriptor owned by the typed store.
func (store *HistoricalV1) Close() error {
	if store == nil {
		return nil
	}
	store.mu.Lock()
	defer store.mu.Unlock()
	if store.root == nil {
		return nil
	}
	err := store.root.Close()
	store.root = nil
	return err
}

// Resolve reads only the immutable CAS object named by one historical member.
func (store *HistoricalV1) Resolve(schemaID string) ([]byte, error) {
	store.mu.RLock()
	defer store.mu.RUnlock()
	for _, member := range store.manifest.Members {
		if member.SchemaID == schemaID {
			return verifiedCAS(
				store.root, member.ArchiveObjectPath,
				member.PayloadBytesU64, member.PayloadSHA256,
			)
		}
	}
	return nil, fmt.Errorf("historical schema identity is absent: %s", schemaID)
}

// ValidateFixture returns the one immutable v1 semantic fixture after rehashing it.
func (store *HistoricalV1) ValidateFixture() ([]byte, error) {
	store.mu.RLock()
	defer store.mu.RUnlock()
	if len(store.manifest.Fixtures) != 1 {
		return nil, errors.New("historical fixture cardinality mismatch")
	}
	fixture := store.manifest.Fixtures[0]
	return verifiedCAS(
		store.root, fixture.ArchiveObjectPath,
		fixture.PayloadBytesU64, fixture.PayloadSHA256,
	)
}

// Replay validates one CAS member and returns only a non-promotable PASS receipt.
func (store *HistoricalV1) Replay(schemaID string) (HistoricalV1ReplayResult, error) {
	store.mu.RLock()
	defer store.mu.RUnlock()
	for _, member := range store.manifest.Members {
		if member.SchemaID != schemaID {
			continue
		}
		if _, err := verifiedCAS(
			store.root, member.ArchiveObjectPath,
			member.PayloadBytesU64, member.PayloadSHA256,
		); err != nil {
			return HistoricalV1ReplayResult{}, err
		}
		result := HistoricalV1ReplayResult{
			Schema:              "tetra.v1.roadmap.historical-replay-result.v1",
			HistoricalStoreID:   store.manifest.StoreID,
			ArchiveObjectID:     member.ArchiveObjectID,
			OriginalPath:        member.OriginalPath,
			InstanceSHA256:      member.PayloadSHA256,
			AggregateSchemaID:   member.SchemaID,
			ReplayResult:        "PASS",
			DiagnosticSetSHA256: emptyDiagnosticSetID(),
			PromotionEligible:   false,
			SealEligible:        false,
		}
		preimage := objectValuePairs(
			"schema", result.Schema,
			"historical_store_id", result.HistoricalStoreID,
			"archive_object_id", result.ArchiveObjectID,
			"original_path", result.OriginalPath,
			"instance_sha256", result.InstanceSHA256,
			"aggregate_schema_id", result.AggregateSchemaID,
			"replay_result", result.ReplayResult,
			"diagnostic_set_sha256", result.DiagnosticSetSHA256,
			"promotion_eligible", result.PromotionEligible,
			"seal_eligible", result.SealEligible,
		)
		var err error
		result.ResultID, err = objectID(
			"tetra.v1.roadmap.historical-replay-result.v1", preimage,
		)
		if err != nil {
			return HistoricalV1ReplayResult{}, err
		}
		return result, nil
	}
	return HistoricalV1ReplayResult{}, fmt.Errorf(
		"historical schema identity is absent: %s", schemaID,
	)
}

func emptyDiagnosticSetID() string {
	hash := sha256.New()
	hash.Write([]byte("tetra.v1.roadmap.diagnostic-set.v1"))
	hash.Write([]byte{0})
	var count [4]byte
	binary.BigEndian.PutUint32(count[:], 0)
	hash.Write(count[:])
	return hex.EncodeToString(hash.Sum(nil))
}

func verifiedCAS(
	root *os.File,
	relative string,
	expectedBytes uint64,
	expectedSHA string,
) ([]byte, error) {
	raw, _, err := verifiedCASIdentity(root, relative, expectedBytes, expectedSHA)
	return raw, err
}

func verifiedCASIdentity(
	root *os.File,
	relative string,
	expectedBytes uint64,
	expectedSHA string,
) ([]byte, fileIdentity, error) {
	if !validSHA(expectedSHA) {
		return nil, fileIdentity{}, errors.New("historical payload digest is malformed")
	}
	wantPath := casPrefix + "/" + expectedSHA[:2] + "/" + expectedSHA[2:] + ".blob"
	if relative != wantPath {
		return nil, fileIdentity{}, fmt.Errorf("historical CAS path mismatch: %s", relative)
	}
	raw, identity, err := readRegularAtIdentity(root, relative, 0444)
	if err != nil {
		return nil, fileIdentity{}, err
	}
	if uint64(len(raw)) != expectedBytes || shaHex(raw) != expectedSHA {
		return nil, fileIdentity{}, errors.New("historical CAS payload mismatch")
	}
	return raw, identity, nil
}

func framedSetID(domain string, rows []any) (string, error) {
	hash := sha256.New()
	hash.Write([]byte(domain))
	hash.Write([]byte{0})
	if len(rows) > int(^uint32(0)) {
		return "", errors.New("historical set cardinality exceeds U32")
	}
	var framed [4]byte
	binary.BigEndian.PutUint32(framed[:], uint32(len(rows)))
	hash.Write(framed[:])
	for _, row := range rows {
		payload, err := jcs(row)
		if err != nil {
			return "", err
		}
		if len(payload) > int(^uint32(0)) {
			return "", errors.New("historical set row exceeds U32")
		}
		binary.BigEndian.PutUint32(framed[:], uint32(len(payload)))
		hash.Write(framed[:])
		hash.Write(payload)
	}
	return hex.EncodeToString(hash.Sum(nil)), nil
}

func historicalArchiveObjectID(
	role string,
	originalPath string,
	payloadBytes uint64,
	payloadSHA string,
) (string, error) {
	digest, err := hex.DecodeString(payloadSHA)
	if err != nil || len(digest) != sha256.Size {
		return "", errors.New("historical payload digest is malformed")
	}
	if len(role) > int(^uint32(0)) || len(originalPath) > int(^uint32(0)) {
		return "", errors.New("historical archive object string exceeds U32")
	}
	hash := sha256.New()
	hash.Write([]byte("tetra.roadmap.historical-archive-object.v1"))
	hash.Write([]byte{0})
	var u32 [4]byte
	binary.BigEndian.PutUint32(u32[:], uint32(len(role)))
	hash.Write(u32[:])
	hash.Write([]byte(role))
	binary.BigEndian.PutUint32(u32[:], uint32(len(originalPath)))
	hash.Write(u32[:])
	hash.Write([]byte(originalPath))
	var u64 [8]byte
	binary.BigEndian.PutUint64(u64[:], payloadBytes)
	hash.Write(u64[:])
	hash.Write(digest)
	return hex.EncodeToString(hash.Sum(nil)), nil
}

func identityObject(identity fileIdentity) jsonObject {
	return objectValuePairs(
		"device_u64", identity.device,
		"inode_u64", identity.inode,
		"mode_u32", identity.mode,
	)
}

func casObjectAnchorID(relative string, identity fileIdentity) (string, error) {
	return objectID(
		"tetra.roadmap.historical-cas-object-anchor.v1",
		objectValuePairs(
			"path", relative,
			"device_u64", identity.device,
			"inode_u64", identity.inode,
			"mode_u32", identity.mode,
		),
	)
}

func rowWithoutID(value jsonObject, identity string) jsonObject {
	return rootWithout(value, identity)
}

var historicalRootKeys = []string{
	"schema", "mode", "generation", "member_count", "members",
	"fixture_count", "fixtures", "absence_count", "absence_rows",
	"archive_root_id", "source_manifest_id", "archive_object_set_id",
	"member_set_id", "fixture_set_id", "absence_set_id", "capture_receipt_id",
	"capture_receipt_raw_sha256", "capture_receipt_schema",
	"failed_candidate_receipt_sha256", "failed_candidate_manifest_sha256",
	"controller_source_set_id", "template_input_set_id", "producer_input_set_id",
	"capture_result_set_id", "entrypoint_authority_sha256", "nonclaims", "store_id",
}

var captureReceiptKeys = []string{
	"schema", "candidate_generation", "predecessor_capture_receipt_id",
	"predecessor_capture_receipt_raw_sha256",
	"failed_candidate_manifest_raw_sha256", "controller_identity_id",
	"initial_controller_source_set_id", "final_controller_source_set_id",
	"template_input_set_id", "producer_input_set_id", "capture_result_set_id",
	"entrypoint_authority_sha256", "capture_context_id",
	"archive_root_id", "initial_source_set_id", "final_source_set_id",
	"archive_object_set_id", "member_count", "fixture_count",
	"absence_count", "object_count", "payload_bytes_u64",
	"source_mode_profile_id", "shared_lease_set_id", "cas_lock_anchor_id",
	"durability_steps",
	"result", "nonclaims", "capture_receipt_id",
}

var historicalMemberKeys = []string{
	"ordinal", "original_path", "schema_id", "root_schema_identity",
	"source_observation_id", "archive_object_id", "archive_object_path",
	"payload_bytes_u64", "payload_sha256", "capture_receipt_id",
	"resolved_ref_set_id", "retained_definition_set_id",
	"advanced_definition_set_id", "member_id",
}

var historicalFixtureKeys = []string{
	"ordinal", "original_path", "schema_identity", "source_observation_id",
	"archive_object_id", "archive_object_path", "payload_bytes_u64",
	"payload_sha256", "capture_receipt_id", "semantic_id", "fixture_id",
}

func verifyHistoricalManifestShape(root jsonObject) error {
	members, err := arrayObjects(root, "members")
	if err != nil || len(members) != len(historicalMemberPaths) {
		return errors.New("historical members shape mismatch")
	}
	for index, member := range members {
		if !equalStrings(member.keys, historicalMemberKeys) {
			return fmt.Errorf("historical member key/order mismatch at ordinal %d", index+1)
		}
	}
	fixtures, err := arrayObjects(root, "fixtures")
	if err != nil || len(fixtures) != 1 ||
		!equalStrings(fixtures[0].keys, historicalFixtureKeys) {
		return errors.New("historical fixture key/order mismatch")
	}
	return nil
}

func arrayObjects(root jsonObject, key string) ([]jsonObject, error) {
	raw, ok := root.values[key].([]any)
	if !ok {
		return nil, fmt.Errorf("%s is not an array", key)
	}
	result := make([]jsonObject, 0, len(raw))
	for _, value := range raw {
		object, ok := value.(jsonObject)
		if !ok {
			return nil, fmt.Errorf("%s row is not an object", key)
		}
		result = append(result, object)
	}
	return result, nil
}

func verifyHistoricalRowIDs(root jsonObject, manifest historicalManifest) error {
	memberRows, err := arrayObjects(root, "members")
	if err != nil {
		return err
	}
	fixtureRows, err := arrayObjects(root, "fixtures")
	if err != nil {
		return err
	}
	memberSetRows := make([]any, 0, len(memberRows))
	for index, row := range memberRows {
		want, err := objectID(
			"tetra.roadmap.historical-member.v1",
			rowWithoutID(row, "member_id"),
		)
		if err != nil || want != manifest.Members[index].MemberID {
			return fmt.Errorf("historical member_id mismatch at ordinal %d", index)
		}
		memberSetRows = append(memberSetRows, row)
	}
	fixtureSetRows := make([]any, 0, len(fixtureRows))
	for index, row := range fixtureRows {
		want, err := objectID(
			"tetra.roadmap.historical-fixture.v1",
			rowWithoutID(row, "fixture_id"),
		)
		if err != nil || want != manifest.Fixtures[index].FixtureID {
			return fmt.Errorf("historical fixture_id mismatch at ordinal %d", index)
		}
		fixtureSetRows = append(fixtureSetRows, row)
	}
	wantMembers, err := framedSetID(
		"tetra.roadmap.historical-member-set.v1", memberSetRows,
	)
	if err != nil || wantMembers != manifest.MemberSetID {
		return errors.New("historical member_set_id mismatch")
	}
	wantFixtures, err := framedSetID(
		"tetra.roadmap.historical-fixture-set.v1", fixtureSetRows,
	)
	if err != nil || wantFixtures != manifest.FixtureSetID {
		return errors.New("historical fixture_set_id mismatch")
	}
	wantAbsence, err := framedSetID(
		"tetra.roadmap.historical-absence-set.v1", []any{},
	)
	if err != nil || wantAbsence != manifest.AbsenceSetID {
		return errors.New("historical absence_set_id mismatch")
	}
	return nil
}

func historicalControllerBindings(root *os.File) (string, string, error) {
	rows := make([]any, 0, len(historicalControllerSources))
	var entrypointDigest string
	for index, source := range historicalControllerSources {
		raw, _, err := readRegularAtIdentity(root, source.path, 0644)
		if err != nil {
			return "", "", err
		}
		if len(raw) == 0 || len(raw) > 8<<20 {
			return "", "", fmt.Errorf(
				"historical controller source size outside bound: %s", source.path,
			)
		}
		digest := shaHex(raw)
		if index == 0 {
			entrypointDigest = digest
		}
		rows = append(rows, objectValuePairs(
			"schema", "tetra.roadmap.historical-capture-controller-source.v1",
			"ordinal", uint64(index+1),
			"role", source.role,
			"path", source.path,
			"mode_u32", uint64(0644),
			"bytes_u64", uint64(len(raw)),
			"sha256", digest,
		))
	}
	sourceSetID, err := framedSetID(
		"tetra.roadmap.historical-capture-controller-source-set.v1", rows,
	)
	if err != nil {
		return "", "", err
	}
	controllerIdentityID, err := objectID(
		"tetra.roadmap.historical-capture-controller-identity.v4",
		objectValuePairs(
			"entrypoint_path", historicalControllerSources[0].path,
			"entrypoint_sha256", entrypointDigest,
			"controller_source_set_id", sourceSetID,
		),
	)
	if err != nil {
		return "", "", err
	}
	return sourceSetID, controllerIdentityID, nil
}

func historicalTemplateBinding(root *os.File) (string, error) {
	rows := make([]any, 0, len(historicalTemplateInputs))
	for index, input := range historicalTemplateInputs {
		raw, _, err := readRegularAtIdentity(root, input.path, input.mode)
		if err != nil {
			return "", err
		}
		digest := shaHex(raw)
		parsed, err := parseStrictJSON(raw)
		if err != nil {
			return "", err
		}
		object, ok := parsed.(jsonObject)
		if !ok {
			return "", fmt.Errorf("historical template is not an object: %s", input.path)
		}
		logicalKey := "$id"
		if input.role == "PREDECESSOR_RECEIPT" {
			logicalKey = "capture_receipt_id"
		} else if input.role == "PREDECESSOR_MANIFEST" {
			logicalKey = "store_id"
		}
		logicalID, ok := object.values[logicalKey].(string)
		if !ok || logicalID == "" {
			return "", fmt.Errorf("historical template logical identity missing: %s", input.path)
		}
		rows = append(rows, objectValuePairs(
			"schema", "tetra.roadmap.historical-capture-template-input.v1",
			"ordinal", uint64(index+1), "role", input.role,
			"path", input.path, "mode_u32", uint64(input.mode),
			"bytes_u64", uint64(len(raw)), "sha256", digest,
			"logical_id", logicalID,
		))
	}
	return framedSetID(
		"tetra.roadmap.historical-capture-template-input-set.v1", rows,
	)
}

func historicalSourceBindings(
	root *os.File,
	manifest historicalManifest,
) ([]any, string, error) {
	rows := make([]any, 0, 7)
	for index, member := range manifest.Members {
		raw, identity, err := readRegularAtIdentity(root, member.OriginalPath, 0644)
		if err != nil {
			return nil, "", err
		}
		anchorID, err := objectID(
			"tetra.roadmap.historical-source-anchor.v1",
			objectValuePairs(
				"path", member.OriginalPath,
				"device_u64", identity.device,
				"inode_u64", identity.inode,
				"mode_u32", identity.mode,
			),
		)
		if err != nil {
			return nil, "", err
		}
		row := objectValuePairs(
			"ordinal", uint64(index+1), "role", "MEMBER",
			"original_path", member.OriginalPath,
			"schema_identity", member.SchemaID,
			"source_anchor_id", anchorID, "source_mode_u32", uint64(0644),
			"payload_bytes_u64", uint64(len(raw)), "payload_sha256", shaHex(raw),
		)
		observationID, err := objectID(
			"tetra.roadmap.historical-source-observation.v1", row,
		)
		if err != nil || observationID != member.SourceObservationID {
			return nil, "", fmt.Errorf(
				"historical live source mismatch at ordinal %d", index+1,
			)
		}
		row.keys = append(row.keys, "observation_id")
		row.values["observation_id"] = observationID
		rows = append(rows, row)
	}
	fixture := manifest.Fixtures[0]
	raw, identity, err := readRegularAtIdentity(root, fixture.OriginalPath, 0644)
	if err != nil {
		return nil, "", err
	}
	anchorID, err := objectID(
		"tetra.roadmap.historical-source-anchor.v1",
		objectValuePairs(
			"path", fixture.OriginalPath, "device_u64", identity.device,
			"inode_u64", identity.inode, "mode_u32", identity.mode,
		),
	)
	if err != nil {
		return nil, "", err
	}
	fixtureRow := objectValuePairs(
		"ordinal", uint64(7), "role", "FIXTURE",
		"original_path", fixture.OriginalPath,
		"schema_identity", fixture.SchemaIdentity,
		"source_anchor_id", anchorID, "source_mode_u32", uint64(0644),
		"payload_bytes_u64", uint64(len(raw)), "payload_sha256", shaHex(raw),
	)
	observationID, err := objectID(
		"tetra.roadmap.historical-source-observation.v1", fixtureRow,
	)
	if err != nil || observationID != fixture.SourceObservationID {
		return nil, "", errors.New("historical live fixture source mismatch")
	}
	fixtureRow.keys = append(fixtureRow.keys, "observation_id")
	fixtureRow.values["observation_id"] = observationID
	rows = append(rows, fixtureRow)
	setID, err := framedSetID("tetra.roadmap.historical-v1-source-set.v1", rows)
	if err != nil || setID != manifest.SourceManifestID {
		return nil, "", errors.New("historical live source set mismatch")
	}
	return rows, setID, nil
}

func sameJCS(left, right any) bool {
	leftRaw, leftErr := jcs(left)
	rightRaw, rightErr := jcs(right)
	return leftErr == nil && rightErr == nil && string(leftRaw) == string(rightRaw)
}

// NewHistoricalV1 constructs only the immutable generation-1 replay store.
func NewHistoricalV1(
	root *os.File,
	manifestBytes []byte,
	authority HistoricalV1Authority,
) (*HistoricalV1, error) {
	return newHistoricalV1(root, manifestBytes, authority, nil)
}

func newHistoricalV1(
	root *os.File,
	manifestBytes []byte,
	authority HistoricalV1Authority,
	afterRetain func(*os.File),
) (*HistoricalV1, error) {
	if root == nil {
		return nil, errors.New("historical root descriptor is nil")
	}
	retainedRoot, err := retainRoot(root, "historical-v1")
	if err != nil {
		return nil, err
	}
	rootTransferred := false
	defer func() {
		if !rootTransferred {
			_ = retainedRoot.Close()
		}
	}()
	root = retainedRoot
	if afterRetain != nil {
		afterRetain(retainedRoot)
	}
	if !validSHA(authority.ManifestSHA256) || !validSHA(authority.StoreID) ||
		!validSHA(authority.ControllerSourceSetID) ||
		!validSHA(authority.EntrypointSHA256) ||
		shaHex(manifestBytes) != authority.ManifestSHA256 {
		return nil, errors.New("historical authority manifest binding mismatch")
	}
	var manifest historicalManifest
	parsedRoot, err := decodeClosed(manifestBytes, &manifest, historicalRootKeys)
	if err != nil {
		return nil, err
	}
	if err := verifyHistoricalManifestShape(parsedRoot); err != nil {
		return nil, err
	}
	if manifest.Schema != historicalSchema || manifest.Mode != historicalMode ||
		manifest.Generation != 1 || manifest.MemberCount != 6 ||
		len(manifest.Members) != 6 || manifest.FixtureCount != 1 ||
		len(manifest.Fixtures) != 1 || manifest.AbsenceCount != 0 ||
		len(manifest.AbsenceRows) != 0 {
		return nil, errors.New("historical mode/generation/count mismatch")
	}
	for index, original := range historicalMemberPaths {
		member := manifest.Members[index]
		if member.Ordinal != uint64(index+1) || member.OriginalPath != original {
			return nil, errors.New("historical member path/order mismatch")
		}
		if strings.HasSuffix(member.SchemaID, ".v2") ||
			member.RootSchemaIdentity != member.SchemaID {
			return nil, errors.New("historical manifest contains v2 aggregate identity")
		}
	}
	fixture := manifest.Fixtures[0]
	if fixture.Ordinal != 1 || fixture.OriginalPath != historicalFixturePath ||
		fixture.SchemaIdentity != "tetra.v1.roadmap.json-resolution.v1" {
		return nil, errors.New("historical fixture identity mismatch")
	}
	var documents [][]byte
	casIdentities := make([]fileIdentity, 0, 7)
	for index := range historicalMemberPaths {
		member := manifest.Members[index]
		raw, identity, err := verifiedCASIdentity(
			root, member.ArchiveObjectPath,
			member.PayloadBytesU64, member.PayloadSHA256,
		)
		if err != nil {
			return nil, err
		}
		documents = append(documents, raw)
		casIdentities = append(casIdentities, identity)
		parsed, err := parseStrictJSON(raw)
		if err != nil {
			return nil, err
		}
		document, ok := parsed.(jsonObject)
		if !ok {
			return nil, errors.New("historical schema root is not an object")
		}
		schemaID, ok := document.values["$id"].(string)
		if !ok || schemaID != member.SchemaID || schemaID != member.RootSchemaIdentity ||
			strings.HasSuffix(schemaID, ".v2") {
			return nil, errors.New("historical member schema identity mismatch")
		}
		resolved, retained, advanced, err := closureIDs(document, "v1")
		if err != nil {
			return nil, err
		}
		if resolved != member.ResolvedRefSetID ||
			retained != member.RetainedDefinitionSetID ||
			advanced != member.AdvancedDefinitionSetID {
			return nil, fmt.Errorf(
				"historical member closure mismatch at ordinal %d: got %s/%s/%s want %s/%s/%s",
				index+1, member.ResolvedRefSetID,
				member.RetainedDefinitionSetID, member.AdvancedDefinitionSetID,
				resolved, retained, advanced,
			)
		}
	}
	fixtureRaw, fixtureIdentity, err := verifiedCASIdentity(
		root, fixture.ArchiveObjectPath,
		fixture.PayloadBytesU64, fixture.PayloadSHA256,
	)
	if err != nil {
		return nil, err
	}
	casIdentities = append(casIdentities, fixtureIdentity)
	fixtureParsed, err := parseStrictJSON(fixtureRaw)
	if err != nil {
		return nil, err
	}
	wantSemantic, err := objectID(
		"tetra.roadmap.historical-json-resolution-fixture.v1", fixtureParsed,
	)
	if err != nil || fixture.SemanticID != wantSemantic {
		return nil, errors.New("historical fixture semantic_id mismatch")
	}
	if err := requireTopology(documents, [4]int64{136, 295, 142, 301}); err != nil {
		return nil, err
	}
	if err := verifyHistoricalRowIDs(parsedRoot, manifest); err != nil {
		return nil, err
	}
	initialSourceRows, sourceSetID, err := historicalSourceBindings(root, manifest)
	if err != nil || sourceSetID != manifest.SourceManifestID {
		return nil, errors.New("historical source set identity is malformed")
	}
	objectRows := make([]any, 0, 7)
	payloadBytes := uint64(0)
	for index, member := range manifest.Members {
		identity := casIdentities[index]
		anchorID, err := casObjectAnchorID(member.ArchiveObjectPath, identity)
		if err != nil {
			return nil, err
		}
		row := objectValuePairs(
			"schema", "tetra.roadmap.historical-archive-object.v1",
			"ordinal", uint64(index+1),
			"role", "SCHEMA_MEMBER",
			"original_path", member.OriginalPath,
			"source_observation_id", member.SourceObservationID,
			"payload_bytes_u64", member.PayloadBytesU64,
			"payload_sha256", member.PayloadSHA256,
			"cas_path", member.ArchiveObjectPath,
			"cas_mode_u32", uint64(0444),
			"cas_anchor_id", anchorID,
		)
		wantObject, err := historicalArchiveObjectID(
			"SCHEMA_MEMBER", member.OriginalPath,
			member.PayloadBytesU64, member.PayloadSHA256,
		)
		if err != nil || wantObject != member.ArchiveObjectID {
			return nil, fmt.Errorf("historical archive object mismatch at ordinal %d", index+1)
		}
		row.keys = append(row.keys, "object_id")
		row.values["object_id"] = wantObject
		if member.CaptureReceiptID != manifest.CaptureReceiptID ||
			!validSHA(member.SourceObservationID) {
			return nil, fmt.Errorf("historical member binding mismatch at ordinal %d", index+1)
		}
		objectRows = append(objectRows, row)
		payloadBytes += member.PayloadBytesU64
	}
	identity := casIdentities[6]
	fixtureAnchorID, err := casObjectAnchorID(fixture.ArchiveObjectPath, identity)
	if err != nil {
		return nil, err
	}
	fixtureObject := objectValuePairs(
		"schema", "tetra.roadmap.historical-archive-object.v1",
		"ordinal", uint64(7),
		"role", "JSON_RESOLUTION_FIXTURE",
		"original_path", fixture.OriginalPath,
		"source_observation_id", fixture.SourceObservationID,
		"payload_bytes_u64", fixture.PayloadBytesU64,
		"payload_sha256", fixture.PayloadSHA256,
		"cas_path", fixture.ArchiveObjectPath,
		"cas_mode_u32", uint64(0444),
		"cas_anchor_id", fixtureAnchorID,
	)
	wantFixtureObject, err := historicalArchiveObjectID(
		"JSON_RESOLUTION_FIXTURE", fixture.OriginalPath,
		fixture.PayloadBytesU64, fixture.PayloadSHA256,
	)
	if err != nil || wantFixtureObject != fixture.ArchiveObjectID ||
		fixture.CaptureReceiptID != manifest.CaptureReceiptID ||
		!validSHA(fixture.SourceObservationID) {
		return nil, errors.New("historical fixture archive binding mismatch")
	}
	fixtureObject.keys = append(fixtureObject.keys, "object_id")
	fixtureObject.values["object_id"] = wantFixtureObject
	objectRows = append(objectRows, fixtureObject)
	payloadBytes += fixture.PayloadBytesU64
	wantObjectSet, err := framedSetID(
		"tetra.roadmap.historical-archive-object-set.v1", objectRows,
	)
	if err != nil || wantObjectSet != manifest.ArchiveObjectSetID {
		return nil, fmt.Errorf(
			"historical archive_object_set_id mismatch: got %s want %s",
			manifest.ArchiveObjectSetID, wantObjectSet,
		)
	}
	casRootIdentity, err := directoryIdentityAt(root, casPrefix)
	if err != nil {
		return nil, err
	}
	casLockRaw, casLockIdentity, err := readRegularAtIdentity(root, casLockPath, 0600)
	if err != nil {
		return nil, err
	}
	if string(casLockRaw) != "tetra.roadmap.historical-capture-create-lock.v1\n" {
		return nil, errors.New("historical CAS lock payload mismatch")
	}
	rootAnchor := objectValuePairs(
		"path", casPrefix,
		"device_u64", casRootIdentity.device,
		"inode_u64", casRootIdentity.inode,
		"mode_u32", casRootIdentity.mode,
	)
	rootAnchorID, err := objectID(
		"tetra.roadmap.historical-archive-root-anchor.v1", rootAnchor,
	)
	if err != nil {
		return nil, err
	}
	casLockDigest := shaHex(casLockRaw)
	casLockAnchor := objectValuePairs(
		"path", casLockPath,
		"payload_sha256", casLockDigest,
		"identity", identityObject(casLockIdentity),
	)
	casLockAnchorID, err := objectID(
		"tetra.roadmap.historical-cas-lock-anchor.v1", casLockAnchor,
	)
	if err != nil {
		return nil, err
	}
	archiveRoot := objectValuePairs(
		"schema", "tetra.roadmap.historical-archive-root.v1",
		"root_anchor_id", rootAnchorID,
		"layout", "SHA256_SPLIT_2_62_V1",
		"object_prefix", casPrefix+"/",
		"object_mode_u32", uint64(0444),
		"cas_lock_anchor_id", casLockAnchorID,
		"cas_lock_payload_sha256", casLockDigest,
		"member_count", uint64(6),
		"fixture_count", uint64(1),
		"absence_count", uint64(0),
		"object_count_max", uint64(7),
		"object_bytes_total_max", archiveByteLimit,
		"nonclaims", []any{
			"NO_MUTABLE_DIRECTORY_HASH_AUTHORITY",
			"NO_CURRENT_STORE_CONVERSION",
			"NO_RELEASE_PROMOTION",
		},
	)
	wantArchiveRoot, err := objectID(
		"tetra.roadmap.historical-archive-root.v1", archiveRoot,
	)
	if err != nil || wantArchiveRoot != manifest.ArchiveRootID {
		return nil, errors.New("historical archive_root_id mismatch")
	}
	captureRaw, err := readRegularAt(root, captureReceiptPath, 0444)
	if err != nil {
		return nil, err
	}
	var receipt historicalCaptureReceipt
	capturePayload, err := decodeClosed(captureRaw, &receipt, captureReceiptKeys)
	if err != nil {
		return nil, err
	}
	if receipt.Schema != "tetra.roadmap.historical-capture-receipt.v4" ||
		receipt.CandidateGeneration != 4 ||
		receipt.MemberCount != 6 || receipt.FixtureCount != 1 ||
		receipt.AbsenceCount != 0 || receipt.ObjectCount != 7 ||
		receipt.PayloadBytesU64 != payloadBytes || receipt.Result != "PASS" ||
		!equalStrings(receipt.DurabilitySteps, []string{
			"EXECUTABLE_INPUT_CAPTURE", "TEMPLATE_INPUT_CAPTURE", "SOURCE_CAPTURE",
			"OBJECTS_DURABLE", "SOURCE_RECAPTURE_EQUAL", "INPUT_RECAPTURE_EQUAL",
			"RECEIPT_DURABLE", "MANIFEST_DURABLE",
		}) || !equalStrings(receipt.Nonclaims, []string{
		"PREDECESSOR_V3_RECEIPT_IS_NON_AUTHORITATIVE",
		"PREDECESSOR_V4_MANIFEST_IS_NON_AUTHORITATIVE",
		"NO_LOCAL_IMPORT_BEFORE_INPUT_VERIFICATION",
		"NO_NAMED_STAGE",
		"NO_CURRENT_STORE_CONVERSION",
		"NO_RELEASE_PROMOTION",
	}) {
		return nil, errors.New("historical capture receipt invariant mismatch")
	}
	modeProfileID, err := objectID(
		"tetra.roadmap.historical-source-mode-profile.v1",
		objectValuePairs(
			"required_mode_u32", uint64(0644),
			"source_count", uint64(7),
		),
	)
	if err != nil || receipt.SourceModeProfileID != modeProfileID {
		return nil, errors.New("historical source mode profile mismatch")
	}
	controllerSourceSetID, controllerIdentityID, err := historicalControllerBindings(root)
	if err != nil {
		return nil, err
	}
	if receipt.InitialControllerSourceSetID != controllerSourceSetID ||
		receipt.FinalControllerSourceSetID != controllerSourceSetID ||
		receipt.ControllerIdentityID != controllerIdentityID ||
		manifest.ControllerSourceSetID != controllerSourceSetID {
		return nil, errors.New("historical controller source binding mismatch")
	}
	if controllerSourceSetID != authority.ControllerSourceSetID {
		return nil, errors.New("historical authority controller binding mismatch")
	}
	templateInputSetID, err := historicalTemplateBinding(root)
	if err != nil || receipt.TemplateInputSetID != templateInputSetID ||
		manifest.TemplateInputSetID != templateInputSetID {
		return nil, errors.New("historical template input binding mismatch")
	}
	entrypointRaw, err := readRegularAt(root, historicalControllerSources[0].path, 0644)
	if err != nil || receipt.EntrypointAuthoritySHA != authority.EntrypointSHA256 ||
		manifest.EntrypointAuthoritySHA != authority.EntrypointSHA256 ||
		shaHex(entrypointRaw) != authority.EntrypointSHA256 {
		return nil, errors.New("historical entrypoint authority binding mismatch")
	}
	wantReceipt, err := objectID(
		"tetra.roadmap.historical-capture-receipt.v4",
		rootWithout(capturePayload, "capture_receipt_id"),
	)
	if err != nil || wantReceipt != receipt.CaptureReceiptID ||
		wantReceipt != manifest.CaptureReceiptID {
		return nil, errors.New("historical capture_receipt_id mismatch")
	}
	if shaHex(captureRaw) != manifest.CaptureReceiptRawSHA256 {
		return nil, errors.New("historical capture receipt raw digest mismatch")
	}
	if receipt.ArchiveRootID != wantArchiveRoot ||
		receipt.InitialSourceSetID != manifest.SourceManifestID ||
		receipt.FinalSourceSetID != manifest.SourceManifestID ||
		receipt.ArchiveObjectSetID != wantObjectSet ||
		receipt.CASLockAnchorID != casLockAnchorID {
		return nil, errors.New("historical capture receipt binding mismatch")
	}
	wantNonclaims := []string{
		"NO_MUTABLE_CANONICAL_REPLAY",
		"PREDECESSOR_V4_MANIFEST_IS_NON_AUTHORITATIVE",
		"NO_LOCAL_IMPORT_BEFORE_INPUT_VERIFICATION",
		"NO_NAMED_STAGE",
		"NO_CURRENT_STORE_CONVERSION",
		"NO_RELEASE_PROMOTION",
	}
	if !equalStrings(manifest.Nonclaims, wantNonclaims) {
		return nil, errors.New("historical nonclaims mismatch")
	}
	failedReceiptSHA := manifest.FailedReceiptSHA256
	failedManifestSHA := manifest.FailedManifestSHA256
	if !validSHA(failedReceiptSHA) || !validSHA(failedManifestSHA) {
		return nil, errors.New("historical failed-candidate digest is malformed")
	}
	failedReceiptRaw, err := readRegularAt(root, failedReceiptPath, 0444)
	if err != nil {
		return nil, err
	}
	failedManifestRaw, err := readRegularAt(root, failedManifestPath, 0444)
	if err != nil {
		return nil, err
	}
	failedReceiptParsed, err := parseStrictJSON(failedReceiptRaw)
	if err != nil {
		return nil, err
	}
	failedReceiptObject, ok := failedReceiptParsed.(jsonObject)
	if !ok {
		return nil, errors.New("failed receipt candidate is not an object")
	}
	failedReceiptID, ok := failedReceiptObject.values["capture_receipt_id"].(string)
	failedSharedLeaseSetID, sharedOK := failedReceiptObject.values["shared_lease_set_id"].(string)
	failedManifestParsed, err := parseStrictJSON(failedManifestRaw)
	if err != nil {
		return nil, err
	}
	failedManifestObject, manifestOK := failedManifestParsed.(jsonObject)
	if !manifestOK || failedManifestObject.values["schema"] !=
		"tetra.v1.roadmap.historical-schema-store.v4" {
		return nil, errors.New("failed manifest candidate is not the v4 object")
	}
	failedManifestStoreID, storeOK := failedManifestObject.values["store_id"].(string)
	failedArchiveRootID, archiveRootOK :=
		failedManifestObject.values["archive_root_id"].(string)
	failedSourceManifestID, sourceManifestOK :=
		failedManifestObject.values["source_manifest_id"].(string)
	failedArchiveObjectSetID, archiveObjectSetOK :=
		failedManifestObject.values["archive_object_set_id"].(string)
	failedMemberSetID, memberSetOK :=
		failedManifestObject.values["member_set_id"].(string)
	failedFixtureSetID, fixtureSetOK :=
		failedManifestObject.values["fixture_set_id"].(string)
	failedAbsenceSetID, absenceSetOK :=
		failedManifestObject.values["absence_set_id"].(string)
	if !ok || !sharedOK || receipt.PredecessorReceiptID != failedReceiptID ||
		!storeOK || !validSHA(failedManifestStoreID) ||
		!archiveRootOK || failedArchiveRootID != wantArchiveRoot ||
		!sourceManifestOK || failedSourceManifestID != manifest.SourceManifestID ||
		!archiveObjectSetOK || failedArchiveObjectSetID != wantObjectSet ||
		!memberSetOK || !fixtureSetOK || !absenceSetOK ||
		failedAbsenceSetID != manifest.AbsenceSetID ||
		shaHex(failedReceiptRaw) != failedReceiptSHA ||
		shaHex(failedManifestRaw) != failedManifestSHA ||
		receipt.PredecessorReceiptRawSHA256 != failedReceiptSHA ||
		receipt.FailedManifestRawSHA256 != failedManifestSHA ||
		receipt.SharedLeaseSetID != failedSharedLeaseSetID ||
		manifest.CaptureReceiptSchema != receipt.Schema {
		return nil, errors.New("historical failed-candidate binding mismatch")
	}
	captureResultSetID, err := objectID(
		"tetra.roadmap.historical-capture-result-set.v1",
		objectValuePairs(
			"archive_root_id", failedArchiveRootID,
			"source_manifest_id", failedSourceManifestID,
			"archive_object_set_id", failedArchiveObjectSetID,
			"member_set_id", failedMemberSetID,
			"fixture_set_id", failedFixtureSetID,
			"absence_set_id", failedAbsenceSetID,
			"member_count", uint64(6),
			"fixture_count", uint64(1),
			"absence_count", uint64(0),
			"object_count", uint64(7),
			"payload_bytes_u64", payloadBytes,
		),
	)
	if err != nil || receipt.CaptureResultSetID != captureResultSetID ||
		manifest.CaptureResultSetID != captureResultSetID {
		return nil, fmt.Errorf(
			"historical capture result set mismatch: reconstructed %s receipt %s manifest %s: %v",
			captureResultSetID, receipt.CaptureResultSetID, manifest.CaptureResultSetID, err,
		)
	}
	producerInputSetID, err := objectID(
		"tetra.roadmap.historical-capture-producer-input-set.v1",
		objectValuePairs(
			"entrypoint_authority_sha256", authority.EntrypointSHA256,
			"controller_source_set_id", controllerSourceSetID,
			"controller_identity_id", controllerIdentityID,
			"template_input_set_id", templateInputSetID,
			"predecessor_capture_receipt_id", receipt.PredecessorReceiptID,
			"predecessor_manifest_store_id", failedManifestStoreID,
			"historical_source_set_id", manifest.SourceManifestID,
			"archive_object_set_id", wantObjectSet,
			"shared_lease_set_id", receipt.SharedLeaseSetID,
			"cas_lock_anchor_id", casLockAnchorID,
		),
	)
	if err != nil || receipt.ProducerInputSetID != producerInputSetID ||
		manifest.ProducerInputSetID != producerInputSetID {
		return nil, fmt.Errorf(
			"historical producer input set mismatch: reconstructed %s receipt %s manifest %s: %v",
			producerInputSetID, receipt.ProducerInputSetID, manifest.ProducerInputSetID, err,
		)
	}
	wantContextID, err := objectID(
		"tetra.roadmap.historical-capture-context.v4",
		objectValuePairs(
			"producer_input_set_id", producerInputSetID,
			"capture_result_set_id", captureResultSetID,
			"archive_root_id", wantArchiveRoot,
			"shared_lease_set_id", receipt.SharedLeaseSetID,
			"cas_lock_anchor_id", casLockAnchorID,
		),
	)
	if err != nil || receipt.CaptureContextID != wantContextID {
		return nil, errors.New("historical capture context mismatch")
	}
	for _, value := range []string{
		receipt.ControllerIdentityID, receipt.CaptureContextID,
		receipt.SharedLeaseSetID, receipt.PredecessorReceiptID,
		receipt.PredecessorReceiptRawSHA256, receipt.FailedManifestRawSHA256,
		controllerSourceSetID, templateInputSetID, producerInputSetID,
		captureResultSetID, authority.EntrypointSHA256,
	} {
		if !validSHA(value) {
			return nil, errors.New("historical capture receipt identity is malformed")
		}
	}
	wantStore, err := objectID(
		"tetra.v1.roadmap.historical-schema-store.v5",
		rootWithout(parsedRoot, "store_id"),
	)
	if err != nil || wantStore != manifest.StoreID {
		return nil, errors.New("historical store_id mismatch")
	}
	if manifest.StoreID != authority.StoreID {
		return nil, errors.New("historical authority store binding mismatch")
	}
	finalControllerSetID, finalControllerIdentityID, err := historicalControllerBindings(root)
	if err != nil || finalControllerSetID != controllerSourceSetID ||
		finalControllerIdentityID != controllerIdentityID {
		return nil, errors.New("historical controller recapture mismatch")
	}
	finalTemplateSetID, err := historicalTemplateBinding(root)
	if err != nil || finalTemplateSetID != templateInputSetID {
		return nil, errors.New("historical template recapture mismatch")
	}
	finalSourceRows, finalSourceSetID, err := historicalSourceBindings(root, manifest)
	if err != nil || finalSourceSetID != sourceSetID ||
		!sameJCS(initialSourceRows, finalSourceRows) {
		return nil, errors.New("historical source recapture mismatch")
	}
	for index, member := range manifest.Members {
		_, finalIdentity, err := verifiedCASIdentity(
			root, member.ArchiveObjectPath,
			member.PayloadBytesU64, member.PayloadSHA256,
		)
		if err != nil || finalIdentity != casIdentities[index] {
			return nil, fmt.Errorf("historical CAS recapture mismatch at ordinal %d", index+1)
		}
	}
	_, finalFixtureIdentity, err := verifiedCASIdentity(
		root, fixture.ArchiveObjectPath,
		fixture.PayloadBytesU64, fixture.PayloadSHA256,
	)
	if err != nil || finalFixtureIdentity != casIdentities[6] {
		return nil, errors.New("historical fixture CAS recapture mismatch")
	}
	rootTransferred = true
	return &HistoricalV1{root: retainedRoot, manifest: manifest}, nil
}
