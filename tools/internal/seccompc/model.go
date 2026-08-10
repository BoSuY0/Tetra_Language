// Package seccompc implements the deterministic symbolic classic-BPF policy
// compiler frozen by ADR-SECCOMP-COMPILER-V2 and its active W2/R2 cap successors.
package seccompc

import (
	"encoding/json"
	"fmt"
)

const (
	TemplateSchema        = "tetra.seccomp.policy-template.v3"
	ResolvedPolicySchema  = "tetra.seccomp.resolved-policy.v3"
	Encoder               = "tetra.seccomp.symbolic-cbpf.v2"
	Target                = "linux-x64"
	DefaultAction         = "KILL_PROCESS"
	ObjectABI             = uint16(2)
	ObjectHeaderBytes     = uint32(256)
	ObjectByteLimit       = uint32(65_536)
	TemplateByteLimit     = 524_288
	ResolvedByteLimit     = 2_097_152
	MaximumCallsites      = 256
	MaximumRules          = 512
	MaximumSources        = 256
	MaximumTupleRows      = 2_048
	MaximumSetValues      = 64
	MaximumTotalSetValues = 8_192
	ProgramCount          = 32
	CallsiteOrdinalBase   = uint16(0x8000)

	AuditArchX8664 = uint32(0xc000003e)
	X32SyscallBit  = uint32(0x40000000)

	SeccompRetKillProcess = uint32(0x80000000)
	SeccompRetAllow       = uint32(0x7fff0000)
	SeccompRetErrnoEPERM  = uint32(0x00050001)

	OpLoadAbsoluteWord = uint16(0x20)
	OpJumpEqual        = uint16(0x15)
	OpJumpGreater      = uint16(0x25)
	OpJumpGreaterEqual = uint16(0x35)
	OpJumpAlways       = uint16(0x05)
	OpReturn           = uint16(0x06)
)

var ObjectMagic = [8]byte{'T', 'S', 'C', 'B', 'P', 'F', '2', 0}

// Template is the closed SeccompPolicyTemplateV3 model. Numeric syscall and
// scalar values remain fixed-width lowercase hexadecimal strings so that no
// host integer conversion can change their identity.
type Template struct {
	Schema          string      `json:"schema"`
	ABI             uint32      `json:"abi"`
	Target          string      `json:"target"`
	LinuxUAPISHA256 string      `json:"linux_uapi_sha256"`
	Encoder         string      `json:"encoder"`
	DefaultAction   string      `json:"default_action"`
	Variants        VariantList `json:"variants"`
	Callsites       []Callsite  `json:"callsites"`
	Sources         []Source    `json:"sources"`
	Rules           []Rule      `json:"rules"`
	Programs        []Program   `json:"programs"`
}

// VariantList prevents encoding/json from treating []uint8 as base64 bytes.
// The policy ABI requires an explicit JSON integer array.
type VariantList []uint8

func (values VariantList) MarshalJSON() ([]byte, error) {
	result := make([]uint16, len(values))
	for index, value := range values {
		result[index] = uint16(value)
	}
	return json.Marshal(result)
}

type Callsite struct {
	ID             string `json:"id"`
	Role           string `json:"role"`
	Symbol         string `json:"symbol"`
	Section        string `json:"section"`
	SyscallNR      string `json:"syscall_nr"`
	SyscallOffset  string `json:"syscall_offset"`
	ExpectedOpcode string `json:"expected_opcode"`
	PostIPDelta    uint32 `json:"post_ip_delta"`
}

type Source struct {
	ID                   string        `json:"id"`
	Producer             string        `json:"producer"`
	Fields               []SourceField `json:"fields"`
	Role                 string        `json:"role"`
	CardinalityByVariant []uint16      `json:"cardinality_by_variant"`
}

type SourceField struct {
	ID    string `json:"id"`
	Width uint8  `json:"width"`
}

// Scalar is a closed tagged union. LITERAL has only Kind and Value. SOURCE
// has only Kind, SourceID, RowOrdinal and FieldOrdinal.
type Scalar struct {
	Kind         string `json:"kind"`
	Value        string `json:"value,omitempty"`
	SourceID     string `json:"source_id,omitempty"`
	RowOrdinal   uint16 `json:"row_ordinal,omitempty"`
	FieldOrdinal uint16 `json:"field_ordinal,omitempty"`
}

type Rule struct {
	ID         string     `json:"id"`
	Role       string     `json:"role"`
	SyscallNR  string     `json:"syscall_nr"`
	CallsiteID string     `json:"callsite_id"`
	Tuples     []Tuple    `json:"tuples"`
	Relations  []Relation `json:"relations"`
}

type Tuple struct {
	ID       string      `json:"id"`
	Variants VariantList `json:"variants"`
	Args     []Domain    `json:"args"`
}

type Domain struct {
	Kind   string   `json:"kind"`
	Value  Scalar   `json:"value,omitempty"`
	Lo     Scalar   `json:"lo,omitempty"`
	Hi     Scalar   `json:"hi,omitempty"`
	Values []Scalar `json:"values,omitempty"`
}

type Relation struct {
	Kind   string `json:"kind"`
	PtrArg uint8  `json:"ptr_arg"`
	LenArg uint8  `json:"len_arg"`
	Base   Scalar `json:"base"`
	Length Scalar `json:"length"`
}

type Program struct {
	Variant uint8           `json:"variant"`
	Kind    string          `json:"kind"`
	Profile string          `json:"profile"`
	Members []ProgramMember `json:"members"`
}

type ProgramMember struct {
	RuleID string `json:"rule_id"`
	Action string `json:"action"`
}

type Instruction struct {
	Code uint16
	JT   uint8
	JF   uint8
	K    uint32
}

type Relocation struct {
	InstructionIndex    uint32
	SourceOrdinal       uint16
	RowOrdinal          uint16
	FieldOrdinal        uint16
	Part                uint8
	Width               uint8
	ExpectedPlaceholder uint32
}

type ObjectHeader struct {
	Kind                         uint8
	Variant                      uint8
	TotalBytes                   uint32
	InstructionCount             uint32
	TestNodeCount                uint32
	RelocationCount              uint32
	InstructionOffset            uint32
	RelocationOffset             uint32
	StageInstructionCap          uint32
	TerminalCount                uint32
	SchemaSHA256                 [32]byte
	PolicyTemplateSHA256         [32]byte
	LinuxUAPISHA256              [32]byte
	SemanticIRSHA256             [32]byte
	PlaceholderInstructionSHA256 [32]byte
	RelocationTableSHA256        [32]byte
}

type ProgramObject struct {
	Header       ObjectHeader
	Instructions []Instruction
	Relocations  []Relocation
	Bytes        []byte
}

type ProgramArtifact struct {
	Name             string
	Kind             string
	Variant          uint8
	Profile          string
	TerminalCount    uint8
	SemanticIRSHA256 [32]byte
	ObjectSHA256     [32]byte
	Object           []byte
}

type Bundle struct {
	CanonicalTemplate []byte
	TemplateSHA256    [32]byte
	SchemaSHA256      [32]byte
	LinuxUAPISHA256   [32]byte
	Programs          []ProgramArtifact
	ProjectionSHA256  [32]byte
}

type CompileOptions struct {
	// SchemaSHA256 is the exact schema-file digest. It is mandatory; callers
	// may not substitute a domain constant or compatibility digest.
	SchemaSHA256 [32]byte
}

type ResolutionValues struct {
	// Callsites and Sources use the canonical template order. Source rows and
	// fields must have the exact selected-variant cardinality and width.
	Callsites []uint64
	Sources   [][][]uint64
}

type SeccompData struct {
	NR   uint32
	Arch uint32
	IP   uint64
	Args [6]uint64
}

type ResolvedPolicy struct {
	Schema         string             `json:"schema"`
	ABI            uint32             `json:"abi"`
	Target         string             `json:"target"`
	TemplateSHA256 string             `json:"template_sha256"`
	Variant        uint8              `json:"variant"`
	Role           string             `json:"role"`
	ELFSetSHA256   string             `json:"elf_set_sha256"`
	Callsites      []ResolvedCallsite `json:"callsites"`
	Sources        []ResolvedSource   `json:"sources"`
	Programs       []ResolvedProgram  `json:"programs"`
}

type ResolvedCallsite struct {
	ID        string `json:"id"`
	ELFSHA256 string `json:"elf_sha256"`
	LoadBias  string `json:"load_bias"`
	PostIP    string `json:"post_ip"`
	Opcode    string `json:"opcode"`
}

type ResolvedSource struct {
	ID   string     `json:"id"`
	Rows [][]string `json:"rows"`
}

type ResolvedProgram struct {
	Kind             string `json:"kind"`
	Profile          string `json:"profile"`
	SemanticIRSHA256 string `json:"semantic_ir_sha256"`
	ObjectSHA256     string `json:"object_sha256"`
}

type CallsiteManifest struct {
	Schema                   string         `json:"schema"`
	ABI                      uint32         `json:"abi"`
	Target                   string         `json:"target"`
	CompilerProjectionSHA256 string         `json:"compiler_projection_sha256"`
	Roles                    []ManifestRole `json:"roles"`
}

type ManifestRole struct {
	Role                     string             `json:"role"`
	Variant                  uint8              `json:"variant"`
	SelectedProgram          string             `json:"selected_program"`
	ELFOwner                 ManifestELFOwner   `json:"elf_owner"`
	Callsites                []ManifestCallsite `json:"callsites"`
	Sources                  []ResolvedSource   `json:"sources"`
	MessageTupleCount        uint16             `json:"message_tuple_count"`
	NonMessagePlan           []string           `json:"non_message_plan"`
	ForbiddenAliasOperations []string           `json:"forbidden_alias_operations"`
}

type ManifestELFOwner struct {
	Path         string `json:"path"`
	SHA256       string `json:"sha256"`
	LoadBias     string `json:"load_bias"`
	ELFSetSHA256 string `json:"elf_set_sha256"`
}

type ManifestCallsite struct {
	ID            string `json:"id"`
	Symbol        string `json:"symbol"`
	Section       string `json:"section"`
	SyscallOffset string `json:"syscall_offset"`
}

func expectedPrograms() []Program {
	programs := make([]Program, 0, ProgramCount)
	for variant := uint8(1); variant <= 7; variant++ {
		for _, kind := range []string{"B0", "C1", "W2", "R2"} {
			profile := "NORMAL_TWO_TERMINAL"
			if (variant == 5 && kind == "W2") ||
				(variant == 6 && kind == "R2") ||
				(variant == 7 && kind == "W2") {
				profile = "UNUSED_KILL_ONLY"
			}
			programs = append(programs, Program{Variant: variant, Kind: kind, Profile: profile})
		}
	}
	for _, kind := range []string{"H0", "H1", "H2", "H3"} {
		profile := "NORMAL_TWO_TERMINAL"
		if kind == "H3" {
			profile = "HOST_H3_THREE_TERMINAL"
		}
		programs = append(programs, Program{Variant: 0, Kind: kind, Profile: profile})
	}
	return programs
}

func ProgramName(variant uint8, kind string) string {
	if variant == 0 {
		return kind
	}
	return fmt.Sprintf("C%d_%s", variant, kind)
}

func stageKind(kind string) (uint8, uint32, error) {
	switch kind {
	case "B0":
		return 0, 3072, nil
	case "C1":
		return 1, 2048, nil
	case "W2":
		return 2, 2048, nil
	case "R2":
		return 3, 2048, nil
	case "H0":
		return 4, 4096, nil
	case "H1":
		return 5, 4096, nil
	case "H2":
		return 6, 4096, nil
	case "H3":
		return 7, 4096, nil
	default:
		return 0, 0, fmt.Errorf("unknown program kind %q", kind)
	}
}
