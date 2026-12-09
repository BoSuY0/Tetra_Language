package remoteclosure

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
)

const (
	OutcomeHeaderBytesV1 = 192
	OutcomeMagicV1       = "T4RSOV1\x00"
	OutcomeABIV1         = 1
)

type FailureClassV1 uint16

const (
	FailureNoneV1             FailureClassV1 = 0
	FailureCaptureV1          FailureClassV1 = 1
	FailureFramingV1          FailureClassV1 = 2
	FailureJSONSchemaV1       FailureClassV1 = 3
	FailureOpcodeContractV1   FailureClassV1 = 4
	FailureEnvironmentV1      FailureClassV1 = 5
	FailureRuleVMV1           FailureClassV1 = 6
	FailureFrontendSelectorV1 FailureClassV1 = 7
	FailureFrontendVMV1       FailureClassV1 = 8
	FailureCleanupV1          FailureClassV1 = 9
	FailureHIRReencodeV1      FailureClassV1 = 10
	FailureGraphClosureV1     FailureClassV1 = 11
	FailureReceiverJoinV1     FailureClassV1 = 12
	FailureResourceLimitV1    FailureClassV1 = 13
	FailureInternalHarnessV1  FailureClassV1 = 14
)

type OutcomeStatusV1 uint8

const (
	OutcomeAcceptV1 OutcomeStatusV1 = 1
	OutcomeRejectV1 OutcomeStatusV1 = 2
)

type OutcomeKindV1 uint16

const (
	OutcomeRuleV1     OutcomeKindV1 = 1
	OutcomeFrontendV1 OutcomeKindV1 = 2
	OutcomeGraphV1    OutcomeKindV1 = 3
	OutcomeReceiverV1 OutcomeKindV1 = 4
)

type LimitsV1 struct {
	ManifestEntries             uint64 `json:"manifest_entries"`
	CausalEdges                 uint64 `json:"causal_edges"`
	RepositoryPathBytes         uint64 `json:"repository_path_bytes"`
	OneAuthorityFileBytes       uint64 `json:"one_authority_file_bytes"`
	CapturedAuthorityBytes      uint64 `json:"captured_authority_bytes"`
	RetainedOriginalFDs         uint64 `json:"retained_original_fds"`
	SealedSnapshotFDs           uint64 `json:"sealed_snapshot_fds"`
	FixtureCount                uint64 `json:"fixture_count"`
	OneFixtureOrEnvironmentByte uint64 `json:"one_fixture_or_environment_bytes"`
	OneOutcomeBytes             uint64 `json:"one_outcome_bytes"`
	VMStepsPerFixture           uint64 `json:"vm_steps_per_fixture"`
	VMStepsFullCorpus           uint64 `json:"vm_steps_full_corpus"`
	RSSPerInterpreterBytes      uint64 `json:"rss_per_interpreter_bytes"`
	CombinedRSSBytes            uint64 `json:"combined_rss_bytes"`
	ElapsedPerInterpreterSecond uint64 `json:"elapsed_per_interpreter_seconds"`
	Network                     string `json:"network"`
}

var FrozenLimitsV1 = LimitsV1{
	ManifestEntries:             512,
	CausalEdges:                 4096,
	RepositoryPathBytes:         512,
	OneAuthorityFileBytes:       33_554_432,
	CapturedAuthorityBytes:      268_435_456,
	RetainedOriginalFDs:         512,
	SealedSnapshotFDs:           512,
	FixtureCount:                65_535,
	OneFixtureOrEnvironmentByte: 8_388_608,
	OneOutcomeBytes:             8_388_608,
	VMStepsPerFixture:           1_048_576,
	VMStepsFullCorpus:           4_294_967_296,
	RSSPerInterpreterBytes:      536_870_912,
	CombinedRSSBytes:            1_073_741_824,
	ElapsedPerInterpreterSecond: 600,
	Network:                     "FORBIDDEN",
}

type SchemaEnginePinV1 struct {
	Module          string `json:"module"`
	Version         string `json:"version"`
	OriginCommit    string `json:"origin_commit"`
	ModuleSum       string `json:"module_sum"`
	GoModSum        string `json:"go_mod_sum"`
	ModuleZipSHA256 string `json:"module_zip_sha256"`
	GoModSHA256     string `json:"go_mod_sha256"`
	Network         string `json:"network"`
}

var FrozenSchemaEnginePinV1 = SchemaEnginePinV1{
	Module:          "github.com/santhosh-tekuri/jsonschema/v6",
	Version:         "v6.0.2",
	OriginCommit:    "29cbed948d24a04700eb94436416b18a07953b71",
	ModuleSum:       "h1:KRzFb2m7YtdldCEkzs6KqmJw4nqEVZGK7IN2kJkjTuQ=",
	GoModSum:        "h1:JXeL+ps8p7/KNMjDQk3TCwPpBy0wYklyWTfbkIzdIFU=",
	ModuleZipSHA256: "fe5eb88614e560d2072d1f95708ac217b6cb047789531ad633114ec277338635",
	GoModSHA256:     "48f5e138633d4d85be9f6cd447e2db32aabd00e530a00a45985695af5e0372e5",
	Network:         "FORBIDDEN",
}

var OpcodeFieldsV1 = []string{
	"code", "name", "immediate", "immediate_id", "min_children",
	"max_children", "child_rule", "result_rule", "operand_rule",
	"effect_floor", "effect_rule", "ownership", "ownership_rule", "remote",
}

type MutationV1 struct {
	Operator     string          `json:"operator"`
	JSONPointer  string          `json:"json_pointer"`
	BeforeSHA256 string          `json:"before_sha256"`
	Operand      json.RawMessage `json:"operand"`
}

type FixtureV1 struct {
	FixtureID            string          `json:"fixture_id"`
	FixtureKind          string          `json:"fixture_kind"`
	ProgramCategory      string          `json:"program_category"`
	ProgramID            uint16          `json:"program_id"`
	ProgramRef           string          `json:"program_ref"`
	Polarity             string          `json:"polarity"`
	BaseEnvironment      json.RawMessage `json:"base_environment"`
	BaseEnvironmentSHA   string          `json:"base_environment_sha256"`
	FaultAxis            string          `json:"fault_axis"`
	Mutation             MutationV1      `json:"mutation"`
	ExpectedFailureClass FailureClassV1  `json:"expected_failure_class"`
	CoverageObligations  []string        `json:"coverage_obligations"`
}

type FixtureDocumentV1 struct {
	Schema                   string            `json:"schema"`
	SchemaVersion            uint16            `json:"schema_version"`
	TargetID                 string            `json:"target_id"`
	SchemaEngine             SchemaEnginePinV1 `json:"schema_engine"`
	SourceContracts          map[string]string `json:"source_contracts"`
	OpcodeFields             []string          `json:"opcode_fields"`
	FailureClasses           map[string]uint16 `json:"failure_classes"`
	Limits                   LimitsV1          `json:"limits"`
	FrontendSelectorContract json.RawMessage   `json:"frontend_selector_contract"`
	BaseEnvironment          json.RawMessage   `json:"base_environment"`
	Fixtures                 []FixtureV1       `json:"fixtures"`
}

type OutcomeV1 struct {
	Status             OutcomeStatusV1
	Ownership          uint8
	FailureClass       FailureClassV1
	Kind               OutcomeKindV1
	ProgramID          uint16
	InstructionOrdinal uint16
	EffectBits         uint32
	ResultTypeDigest   [32]byte
	FixtureDigest      [32]byte
	EnvironmentDigest  [32]byte
	CleanupRowCount    uint32
	EmittedRowCount    uint32
	Body               []byte
}

func (o OutcomeV1) MarshalBinary() ([]byte, error) {
	if err := o.Validate(); err != nil {
		return nil, err
	}
	bodyBytes := uint64(len(o.Body))
	total, ok := checkedAddU64(OutcomeHeaderBytesV1, bodyBytes)
	if !ok || total > FrozenLimitsV1.OneOutcomeBytes {
		return nil, fmt.Errorf("P74_RESOURCE_LIMIT: outcome bytes")
	}
	result := make([]byte, total)
	copy(result[0:8], []byte(OutcomeMagicV1))
	binary.BigEndian.PutUint16(result[8:10], OutcomeABIV1)
	binary.BigEndian.PutUint16(result[10:12], OutcomeHeaderBytesV1)
	result[12] = byte(o.Status)
	result[13] = o.Ownership
	binary.BigEndian.PutUint16(result[14:16], uint16(o.FailureClass))
	binary.BigEndian.PutUint16(result[16:18], uint16(o.Kind))
	binary.BigEndian.PutUint16(result[18:20], o.ProgramID)
	binary.BigEndian.PutUint16(result[20:22], o.InstructionOrdinal)
	binary.BigEndian.PutUint32(result[24:28], o.EffectBits)
	copy(result[32:64], o.ResultTypeDigest[:])
	copy(result[64:96], o.FixtureDigest[:])
	copy(result[96:128], o.EnvironmentDigest[:])
	binary.BigEndian.PutUint32(result[128:132], o.CleanupRowCount)
	binary.BigEndian.PutUint32(result[132:136], o.EmittedRowCount)
	binary.BigEndian.PutUint64(result[136:144], bodyBytes)
	if o.Status == OutcomeAcceptV1 {
		digest := sha256.Sum256(o.Body)
		copy(result[144:176], digest[:])
	}
	copy(result[OutcomeHeaderBytesV1:], o.Body)
	return result, nil
}

func (o OutcomeV1) Validate() error {
	if o.Kind < OutcomeRuleV1 || o.Kind > OutcomeReceiverV1 {
		return fmt.Errorf("P74_FRAMING: invalid outcome kind %d", o.Kind)
	}
	if isZeroDigest(o.FixtureDigest) || isZeroDigest(o.EnvironmentDigest) {
		return errors.New("P74_FRAMING: zero fixture or environment digest")
	}
	switch o.Status {
	case OutcomeAcceptV1:
		if o.FailureClass != FailureNoneV1 || o.InstructionOrdinal != 0 {
			return errors.New("P74_FRAMING: accept failure tuple is nonzero")
		}
		if isZeroDigest(o.ResultTypeDigest) {
			return errors.New("P74_FRAMING: accept result digest is zero")
		}
	case OutcomeRejectV1:
		if o.FailureClass == FailureNoneV1 || o.FailureClass >= FailureInternalHarnessV1 {
			return errors.New("P74_FRAMING: reject failure class is not semantic")
		}
		if o.Ownership != 0 || o.EffectBits != 0 || !isZeroDigest(o.ResultTypeDigest) ||
			o.CleanupRowCount != 0 || o.EmittedRowCount != 0 || len(o.Body) != 0 {
			return errors.New("P74_FRAMING: reject payload is nonzero")
		}
	default:
		return fmt.Errorf("P74_FRAMING: invalid outcome status %d", o.Status)
	}
	return nil
}

func DecodeOutcomeStreamV1(raw []byte) ([]OutcomeV1, error) {
	var outcomes []OutcomeV1
	for len(raw) != 0 {
		if len(raw) < OutcomeHeaderBytesV1 {
			return nil, errors.New("P74_FRAMING: truncated outcome header")
		}
		if !bytes.Equal(raw[0:8], []byte(OutcomeMagicV1)) ||
			binary.BigEndian.Uint16(raw[8:10]) != OutcomeABIV1 ||
			binary.BigEndian.Uint16(raw[10:12]) != OutcomeHeaderBytesV1 {
			return nil, errors.New("P74_FRAMING: outcome preamble mismatch")
		}
		if !allZero(raw[22:24]) || !allZero(raw[28:32]) || !allZero(raw[176:192]) {
			return nil, errors.New("P74_FRAMING: outcome reserved bytes are nonzero")
		}
		bodyBytes := binary.BigEndian.Uint64(raw[136:144])
		total, ok := checkedAddU64(OutcomeHeaderBytesV1, bodyBytes)
		if !ok || total > uint64(len(raw)) || total > FrozenLimitsV1.OneOutcomeBytes {
			return nil, errors.New("P74_FRAMING: outcome body extent mismatch")
		}
		body := append([]byte(nil), raw[OutcomeHeaderBytesV1:total]...)
		outcome := OutcomeV1{
			Status:             OutcomeStatusV1(raw[12]),
			Ownership:          raw[13],
			FailureClass:       FailureClassV1(binary.BigEndian.Uint16(raw[14:16])),
			Kind:               OutcomeKindV1(binary.BigEndian.Uint16(raw[16:18])),
			ProgramID:          binary.BigEndian.Uint16(raw[18:20]),
			InstructionOrdinal: binary.BigEndian.Uint16(raw[20:22]),
			EffectBits:         binary.BigEndian.Uint32(raw[24:28]),
			CleanupRowCount:    binary.BigEndian.Uint32(raw[128:132]),
			EmittedRowCount:    binary.BigEndian.Uint32(raw[132:136]),
			Body:               body,
		}
		copy(outcome.ResultTypeDigest[:], raw[32:64])
		copy(outcome.FixtureDigest[:], raw[64:96])
		copy(outcome.EnvironmentDigest[:], raw[96:128])
		if outcome.Status == OutcomeAcceptV1 {
			digest := sha256.Sum256(body)
			if !bytes.Equal(raw[144:176], digest[:]) {
				return nil, errors.New("P74_FRAMING: outcome body digest mismatch")
			}
		} else if !allZero(raw[144:176]) {
			return nil, errors.New("P74_FRAMING: reject body digest is nonzero")
		}
		if err := outcome.Validate(); err != nil {
			return nil, err
		}
		outcomes = append(outcomes, outcome)
		raw = raw[total:]
	}
	return outcomes, nil
}

func ParseDigestV1(value string) ([32]byte, error) {
	var result [32]byte
	decoded, err := hex.DecodeString(value)
	if err != nil || len(decoded) != len(result) || value != hex.EncodeToString(decoded) {
		return result, errors.New("P74_FRAMING: digest is not lowercase sha256")
	}
	copy(result[:], decoded)
	return result, nil
}

func checkedAddU64(left, right uint64) (uint64, bool) {
	result := left + right
	return result, result >= left
}

func checkedMulU64(left, right uint64) (uint64, bool) {
	if left == 0 || right == 0 {
		return 0, true
	}
	result := left * right
	return result, result/left == right
}

func isZeroDigest(value [32]byte) bool {
	return allZero(value[:])
}

func allZero(value []byte) bool {
	for _, item := range value {
		if item != 0 {
			return false
		}
	}
	return true
}
