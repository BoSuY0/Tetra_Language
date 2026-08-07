package freeze

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"syscall"

	"tetra_language/tools/internal/v1roadmapexec/canonical"
	"tetra_language/tools/internal/v1roadmapexec/runner"
)

const (
	ledgerSchema        = "tetra.v1.roadmap-bootstrap-source-digest-ledger.v1"
	capsuleSchema       = "tetra.v1.tool-capsule.v1"
	reportSchema        = "tetra.v1.roadmap-bootstrap-verification-report.v2"
	producerSchema      = "tetra.v1.tool-capsule-producer-receipt.v1"
	ledgerRootDomain    = "tetra-bootstrap-source-digest-ledger-v1\x00"
	reportRootDomain    = "tetra-bootstrap-verification-report-v2\x00"
	producerRootDomain  = "tetra-tool-capsule-producer-receipt-v1\x00"
	dependencySetDomain = "tetra-tool-capsule-dependency-set-v1\x00"
)

type SourceDigestRowV1 struct {
	Path       string `json:"path"`
	Kind       string `json:"kind"`
	DigestRule string `json:"digest_rule"`
	BytesU64   string `json:"bytes_u64"`
	SHA256     string `json:"sha256"`
}

type SourceDigestLedgerV1 struct {
	Schema                  string              `json:"schema"`
	SourceCommit            string              `json:"source_commit"`
	AuthorityManifestSHA256 string              `json:"authority_manifest_sha256"`
	OrderedEntryCount       int                 `json:"ordered_entry_count"`
	Entries                 []SourceDigestRowV1 `json:"entries"`
	LedgerRootSHA256        string              `json:"ledger_root_sha256"`
}

type CapsuleObjectV1 struct {
	ObjectID   string `json:"object_id"`
	ObjectKind string `json:"object_kind"`
	Path       string `json:"path"`
	BytesU64   string `json:"bytes_u64"`
	SHA256     string `json:"sha256"`
}

type ToolCapsuleV1 struct {
	Schema                     string                       `json:"schema"`
	Target                     string                       `json:"target"`
	TreeSHA256                 string                       `json:"tree_sha256"`
	Objects                    []CapsuleObjectV1            `json:"objects"`
	Executables                []runner.ExecutableBindingV1 `json:"executables"`
	DynamicDependencySetSHA256 string                       `json:"dynamic_dependency_set_sha256"`
	CABundleSHA256             string                       `json:"ca_bundle_sha256"`
	ProducerReceiptSHA256      string                       `json:"producer_receipt_sha256"`
}

type EngineVerdictV1 struct {
	EngineID           string `json:"engine_id"`
	ExecutableSHA256   string `json:"executable_sha256"`
	SourceTreeSHA256   string `json:"source_tree_sha256"`
	Verdict            string `json:"verdict"`
	AcceptedClaimCount int    `json:"accepted_claim_count"`
	RejectedClaimCount int    `json:"rejected_claim_count"`
	VectorRootSHA256   string `json:"vector_root_sha256"`
}

type VerificationReportV2 struct {
	Schema                        string          `json:"schema"`
	ProofProfileSHA256            string          `json:"proof_profile_sha256"`
	MutationCorpusSHA256          string          `json:"mutation_corpus_sha256"`
	SourceDigestLedgerSHA256      string          `json:"source_digest_ledger_sha256"`
	ToolCapsuleSHA256             string          `json:"tool_capsule_sha256"`
	EngineA                       EngineVerdictV1 `json:"engine_a"`
	EngineB                       EngineVerdictV1 `json:"engine_b"`
	EngineDivergenceCount         int             `json:"engine_divergence_count"`
	ExceptionCheckpointCount      int             `json:"exception_checkpoint_count"`
	PrecommitDeathCheckpointCount int             `json:"precommit_death_checkpoint_count"`
	PostPointerDeathCaseCount     int             `json:"post_pointer_death_case_count"`
	SourceWriteCount              int             `json:"source_write_count"`
	SurvivingProcessCount         int             `json:"surviving_process_count"`
	SurvivingDescriptorCount      int             `json:"surviving_descriptor_count"`
	SurvivingReservationCount     int             `json:"surviving_reservation_count"`
	ReportRootSHA256              string          `json:"report_root_sha256"`
}

type CapsuleBuildV1 struct {
	ExecutableID      string `json:"executable_id"`
	Package           string `json:"package"`
	SourceTreeSHA256  string `json:"source_tree_sha256"`
	BuildRecipeSHA256 string `json:"build_recipe_sha256"`
	BuildASHA256      string `json:"build_a_sha256"`
	BuildBSHA256      string `json:"build_b_sha256"`
}

type CapsuleProducerReceiptV1 struct {
	Schema                       string           `json:"schema"`
	SourceCommit                 string           `json:"source_commit"`
	SourceDigestLedgerSHA256     string           `json:"source_digest_ledger_sha256"`
	RetrospectiveRawRootSHA256   string           `json:"retrospective_raw_root_sha256"`
	RetrospectiveEngineASHA256   string           `json:"retrospective_engine_a_sha256"`
	RetrospectiveEngineBSHA256   string           `json:"retrospective_engine_b_sha256"`
	RetrospectiveProofSealSHA256 string           `json:"retrospective_proof_seal_sha256"`
	Builds                       []CapsuleBuildV1 `json:"builds"`
	ReceiptRootSHA256            string           `json:"receipt_root_sha256"`
}

type rawEngineIdentity struct {
	RoleID            string `json:"role_id"`
	SourceTreeSHA256  string `json:"source_tree_sha256"`
	BuildRecipeSHA256 string `json:"build_recipe_sha256"`
	ExecutableSHA256  string `json:"executable_sha256"`
	ProcessIdentity   string `json:"process_identity"`
}

type rawEngineVerdict struct {
	Schema               string            `json:"schema"`
	TaskID               string            `json:"task_id"`
	EngineIdentity       rawEngineIdentity `json:"engine_identity"`
	RawCaptureRootSHA256 string            `json:"raw_capture_root_sha256"`
	VectorSHA256         string            `json:"vector_sha256"`
	AcceptedClaimCount   int               `json:"accepted_claim_count"`
	RejectedClaimCount   int               `json:"rejected_claim_count"`
	Verdict              string            `json:"verdict"`
	VerdictRootSHA256    string            `json:"verdict_root_sha256"`
}

func finalizeLedger(value SourceDigestLedgerV1) (SourceDigestLedgerV1, error) {
	value.LedgerRootSHA256 = strings.Repeat("0", 64)
	root, err := rootedCanonical(ledgerRootDomain, value)
	if err != nil {
		return SourceDigestLedgerV1{}, err
	}
	value.LedgerRootSHA256 = root
	return value, nil
}

func finalizeReport(value VerificationReportV2) (VerificationReportV2, error) {
	value.ReportRootSHA256 = strings.Repeat("0", 64)
	root, err := rootedCanonical(reportRootDomain, value)
	if err != nil {
		return VerificationReportV2{}, err
	}
	value.ReportRootSHA256 = root
	return value, nil
}

func finalizeProducerReceipt(value CapsuleProducerReceiptV1) (CapsuleProducerReceiptV1, error) {
	value.ReceiptRootSHA256 = strings.Repeat("0", 64)
	root, err := rootedCanonical(producerRootDomain, value)
	if err != nil {
		return CapsuleProducerReceiptV1{}, err
	}
	value.ReceiptRootSHA256 = root
	return value, nil
}

func rootedCanonical(domain string, value any) (string, error) {
	encoded, err := json.Marshal(value)
	if err != nil {
		return "", err
	}
	jcs, err := canonical.Canonicalize(encoded)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(append([]byte(domain), jcs...))
	return hex.EncodeToString(sum[:]), nil
}

func canonicalBytes(value any) ([]byte, error) {
	encoded, err := json.Marshal(value)
	if err != nil {
		return nil, err
	}
	jcs, err := canonical.Canonicalize(encoded)
	if err != nil {
		return nil, err
	}
	return append(jcs, '\n'), nil
}

func writeCanonicalNew(path string, value any, mode fs.FileMode) error {
	data, err := canonicalBytes(value)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode)
	if err != nil {
		return err
	}
	_, writeErr := file.Write(data)
	syncErr := file.Sync()
	closeErr := file.Close()
	return errors.Join(writeErr, syncErr, closeErr)
}

func digestRegularFile(path string) (string, uint64, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return "", 0, err
	}
	if !info.Mode().IsRegular() || info.Size() < 0 {
		return "", 0, fmt.Errorf("not a regular file: %s", path)
	}
	file, err := os.Open(path)
	if err != nil {
		return "", 0, err
	}
	hash := sha256.New()
	_, copyErr := io.Copy(hash, file)
	closeErr := file.Close()
	if err := errors.Join(copyErr, closeErr); err != nil {
		return "", 0, err
	}
	return hex.EncodeToString(hash.Sum(nil)), uint64(info.Size()), nil
}

type treeRecord struct {
	path      string
	kind      byte
	modeClass byte
	size      uint64
	content   [32]byte
	linkCount uint32
	hardlinks [32]byte
}

func digestTreeV2(root string) (string, uint64, error) {
	rootInfo, err := os.Lstat(root)
	if err != nil || !rootInfo.IsDir() || rootInfo.Mode()&os.ModeSymlink != 0 {
		return "", 0, fmt.Errorf("tree root is not a real directory: %s", root)
	}
	rootStat, ok := rootInfo.Sys().(*syscall.Stat_t)
	if !ok {
		return "", 0, errors.New("tree root lacks Unix identity")
	}
	var total uint64
	var records []treeRecord
	err = filepath.WalkDir(root, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if filepath.Clean(path) == filepath.Clean(root) {
			return nil
		}
		relative, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		relative = filepath.ToSlash(relative)
		if relative == "" || strings.HasPrefix(relative, "../") || strings.ContainsRune(relative, 0) {
			return errors.New("invalid canonical tree path")
		}
		info, err := os.Lstat(path)
		if err != nil {
			return err
		}
		stat, ok := info.Sys().(*syscall.Stat_t)
		if !ok || stat.Dev != rootStat.Dev || info.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("nonlocal or symlinked tree entry: %s", path)
		}
		record := treeRecord{path: relative}
		switch {
		case info.IsDir():
			record.kind = 0
		case info.Mode().IsRegular():
			record.kind = 1
			if info.Mode().Perm()&0o111 != 0 {
				record.modeClass = 1
			}
			if stat.Nlink != 1 || info.Size() < 0 {
				return fmt.Errorf("hardlinked or invalid file: %s", path)
			}
			record.linkCount = 1
			record.size = uint64(info.Size())
			total += record.size
			digest, _, err := digestRegularFile(path)
			if err != nil {
				return err
			}
			decoded, _ := hex.DecodeString(digest)
			copy(record.content[:], decoded)
		default:
			return fmt.Errorf("non-regular tree entry: %s", path)
		}
		records = append(records, record)
		return nil
	})
	if err != nil {
		return "", 0, err
	}
	sort.Slice(records, func(i, j int) bool { return records[i].path < records[j].path })
	hash := sha256.New()
	hash.Write([]byte("tetra-path-tree-v2\x00"))
	writeU32(hash, uint32(len(records)))
	for _, record := range records {
		encoded := encodeTreeRecord(record)
		writeU32(hash, uint32(len(encoded)))
		hash.Write(encoded)
	}
	return hex.EncodeToString(hash.Sum(nil)), total, nil
}

func encodeTreeRecord(record treeRecord) []byte {
	result := []byte{record.kind}
	result = appendU32(result, uint32(len(record.path)))
	result = append(result, record.path...)
	result = append(result, record.modeClass)
	for shift := 56; shift >= 0; shift -= 8 {
		result = append(result, byte(record.size>>shift))
	}
	result = append(result, record.content[:]...)
	result = appendU32(result, record.linkCount)
	result = append(result, record.hardlinks[:]...)
	return result
}

func appendU32(target []byte, value uint32) []byte {
	return append(target, byte(value>>24), byte(value>>16), byte(value>>8), byte(value))
}

func writeU32(writer io.Writer, value uint32) {
	_, _ = writer.Write(appendU32(nil, value))
}

func digestPath(path string) (SourceDigestRowV1, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return SourceDigestRowV1{}, err
	}
	if info.IsDir() && info.Mode()&os.ModeSymlink == 0 {
		digest, size, err := digestTreeV2(path)
		return SourceDigestRowV1{Kind: "TREE", DigestRule: "TREE_V2", BytesU64: strconv.FormatUint(size, 10), SHA256: digest}, err
	}
	digest, size, err := digestRegularFile(path)
	return SourceDigestRowV1{Kind: "FILE", DigestRule: "SHA256_BYTES", BytesU64: strconv.FormatUint(size, 10), SHA256: digest}, err
}

func dynamicDependencyDigest(objects []CapsuleObjectV1) string {
	rows := make([]CapsuleObjectV1, 0, len(objects))
	for _, object := range objects {
		if object.ObjectKind == "LOADER" || object.ObjectKind == "SHARED_LIBRARY" || object.ObjectKind == "INTERPRETER" || object.ObjectKind == "MODULE_CACHE" {
			rows = append(rows, object)
		}
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i].ObjectID < rows[j].ObjectID })
	hash := sha256.New()
	hash.Write([]byte(dependencySetDomain))
	for _, row := range rows {
		hash.Write([]byte(row.ObjectID))
		hash.Write([]byte{0})
		decoded, _ := hex.DecodeString(row.SHA256)
		hash.Write(decoded)
	}
	return hex.EncodeToString(hash.Sum(nil))
}

func validateToolCapsule(value ToolCapsuleV1) error {
	if value.Schema != capsuleSchema || value.Target != "linux-x64" || len(value.Objects) == 0 || len(value.Executables) < 8 {
		return errors.New("TOOL_CAPSULE_IDENTITY_MISMATCH")
	}
	objects := make(map[string]CapsuleObjectV1, len(value.Objects))
	for _, object := range value.Objects {
		if object.ObjectID == "" || object.Path == "" || object.SHA256 == strings.Repeat("0", 64) {
			return errors.New("TOOL_CAPSULE_OBJECT_INVALID")
		}
		if _, exists := objects[object.ObjectID]; exists {
			return errors.New("TOOL_CAPSULE_OBJECT_DUPLICATE")
		}
		objects[object.ObjectID] = object
	}
	for _, binding := range value.Executables {
		if binding.DependencyObjectIDs == nil || binding.SubprocessExecutableIDs == nil || binding.ConfigurationObjectIDs == nil {
			return errors.New("TOOL_CAPSULE_CLOSURE_NULL")
		}
		object, ok := objects[binding.ExecutableID]
		if !ok || object.SHA256 != binding.ObjectSHA256 || binding.CapsuleTreeSHA256 != value.TreeSHA256 || binding.ProducerReceiptSHA256 != value.ProducerReceiptSHA256 {
			return errors.New("TOOL_CAPSULE_EXECUTABLE_BINDING_MISMATCH")
		}
		for _, id := range append(append(append([]string{}, binding.DependencyObjectIDs...), binding.ConfigurationObjectIDs...), binding.SubprocessExecutableIDs...) {
			if _, ok := objects[id]; !ok {
				return errors.New("TOOL_CAPSULE_CLOSURE_MISSING")
			}
		}
		if _, ok := objects[binding.CABundleObjectID]; !ok {
			return errors.New("TOOL_CAPSULE_CA_MISSING")
		}
		if binding.InterpreterOrLoaderID != nil {
			if _, ok := objects[*binding.InterpreterOrLoaderID]; !ok {
				return errors.New("TOOL_CAPSULE_LOADER_MISSING")
			}
		}
	}
	if dynamicDependencyDigest(value.Objects) != value.DynamicDependencySetSHA256 {
		return errors.New("TOOL_CAPSULE_DEPENDENCY_SET_MISMATCH")
	}
	return nil
}
