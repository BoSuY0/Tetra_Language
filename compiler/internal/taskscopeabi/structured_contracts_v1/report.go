package structuredcontractsv1

import (
	"bytes"
	"os"
	"path/filepath"
	"sort"
)

// ReportSchemaV1 names the structured-contracts report format.
const ReportSchemaV1 = "tetra.actor.structured-contracts-report.v1"

// BlockReportV1 is one canonical authority block and its digest binding.
type BlockReportV1 struct {
	Selector       string `json:"selector"`
	SHA256         string `json:"sha256"`
	PinnedSHA256   string `json:"pinned_sha256"`
	ActiveSHA256   string `json:"active_sha256,omitempty"`
	Rows           int    `json:"rows"`
	PreimageBytes  int    `json:"preimage_bytes"`
	DigestVerified bool   `json:"digest_verified"`
}

// AuthorityReportV1 is one authority document read by the regenerator.
type AuthorityReportV1 struct {
	Path   string          `json:"path"`
	SHA256 string          `json:"sha256"`
	Bytes  int             `json:"bytes"`
	Blocks []BlockReportV1 `json:"blocks,omitempty"`
}

// ArtifactReportV1 is one generated artifact bound by the regenerator.
type ArtifactReportV1 struct {
	Path   string `json:"path"`
	SHA256 string `json:"sha256"`
	Bytes  int    `json:"bytes"`
	Check  string `json:"check"`
}

// RecordReportV1 is one selected record extent.
type RecordReportV1 struct {
	Name         string `json:"name"`
	PhysicalName string `json:"physical_name"`
	SizeBytes    uint64 `json:"size_bytes"`
	AlignBytes   uint64 `json:"align_bytes"`
	Count        uint64 `json:"count"`
	TotalBytes   uint64 `json:"total_bytes"`
	Fields       int    `json:"fields"`
}

// SelectedReportV1 holds the selected scalar values.
type SelectedReportV1 struct {
	Owners                 uint64 `json:"owners"`
	ScopesPerOwner         uint64 `json:"scopes_per_owner"`
	ScopeRows              uint64 `json:"scope_rows"`
	Depth                  uint64 `json:"depth"`
	StructuredMappingBytes uint64 `json:"structured_mapping_bytes"`
	KernelBindingRows      uint64 `json:"kernel_binding_rows"`
	ReactorRows            uint64 `json:"reactor_rows"`
	BlockingRows           uint64 `json:"blocking_rows"`
	KernelBindingBytes     uint64 `json:"kernel_binding_bytes"`
	KernelDeadlineBytes    uint64 `json:"kernel_deadline_bytes"`
	DeadlineCandidates     uint64 `json:"deadline_candidates"`
	CompleteFixedBytes     uint64 `json:"complete_fixed_bytes"`
	DynamicStateBytes      uint64 `json:"dynamic_state_bytes"`
	TaskBitsPerOwner       uint64 `json:"task_bits_per_owner"`
	ObjectKind             uint64 `json:"object_kind"`
	RequirementBit         uint64 `json:"requirement_bit"`
}

// DeadlineReportV1 is the KernelDeadlineServiceV1 extent ledger.
type DeadlineReportV1 struct {
	Bytes       uint64 `json:"bytes"`
	HeaderBytes uint64 `json:"header_bytes"`
	NodeOffset  uint64 `json:"owner_node_offset"`
	NodeBytes   uint64 `json:"owner_node_bytes"`
	OwnerCount  uint64 `json:"owner_count"`
	HeapOffset  uint64 `json:"heap_offset"`
	HeapBytes   uint64 `json:"heap_bytes"`
	TailOffset  uint64 `json:"tail_offset"`
	TailBytes   uint64 `json:"tail_bytes"`
}

// ReportV1 is the --structured-contracts report.
type ReportV1 struct {
	Schema               string                  `json:"schema"`
	Task                 string                  `json:"task"`
	Target               string                  `json:"target"`
	Generator            string                  `json:"generator"`
	Authorities          []AuthorityReportV1     `json:"authorities"`
	Artifacts            []ArtifactReportV1      `json:"artifacts"`
	Selected             SelectedReportV1        `json:"selected"`
	Records              []RecordReportV1        `json:"records"`
	Regions              []regionJSONV1          `json:"structured_mapping_regions"`
	Deadline             DeadlineReportV1        `json:"kernel_deadline_service"`
	Equations            []EquationV1            `json:"equations"`
	RejectedAlternatives []RejectedAlternativeV1 `json:"rejected_alternatives"`
	CompiledRuntime      any                     `json:"compiled_runtime,omitempty"`
	Nonclaims            []string                `json:"nonclaims"`
}

func authorityOfV1(path string, raw []byte, blocks ...BlockReportV1) AuthorityReportV1 {
	return AuthorityReportV1{Path: path, SHA256: SHA256HexV1(raw), Bytes: len(raw),
		Blocks: blocks}
}

func blockOfV1(selector string, raw []byte, pinned, active string) BlockReportV1 {
	return BlockReportV1{Selector: selector, SHA256: SHA256HexV1(raw), PinnedSHA256: pinned,
		ActiveSHA256: active, Rows: len(splitRowsV1(raw)), PreimageBytes: len(raw),
		DigestVerified: SHA256HexV1(raw) == pinned}
}

// BuildReportV1 regenerates every contract from the authorities under root,
// requires the on-disk artifacts to match exactly, and returns the report.
// Any disagreement refuses with a stable diagnostic.
func BuildReportV1(root string) (ReportV1, error) {
	input, err := LoadInputsV1(root)
	if err != nil {
		return ReportV1{}, err
	}
	artifacts, err := RegenerateV1(input)
	if err != nil {
		return ReportV1{}, err
	}
	report := ReportV1{
		Schema: ReportSchemaV1, Task: "V1-066A", Target: "linux-x64",
		Generator: "compiler/internal/taskscopeabi/structured_contracts_v1",
	}
	b, p := artifacts.Blocks, artifacts.Pins
	report.Authorities = []AuthorityReportV1{
		authorityOfV1(ActorLanguagePathV1, input.ActorLanguage,
			blockOfV1(SelectorActorSourceV1, b.ActorSource, p.ActorSource, ""),
			blockOfV1(SelectorActorPhysicalV1, b.ActorPhysical, p.ActorPhysical, "")),
		authorityOfV1(StructuredScopePathV1, input.StructuredScope,
			blockOfV1(SelectorStructuredV1, b.Structured, p.StructuredAuthored,
				p.StructuredActive),
			blockOfV1(SelectorTransferV1, b.Transfer, p.Transfer, "")),
		authorityOfV1(ExecutionKernelPathV1, input.ExecutionKernel,
			blockOfV1(SelectorKernelV1, b.Kernel, p.KernelAuthored, p.KernelActive)),
		authorityOfV1(ObjectContractPathV1, input.ObjectContract,
			blockOfV1(SelectorObjectV1, b.Object, p.Object, "")),
		authorityOfV1(DigestSuccessorPathV1, input.DigestSuccessor),
	}
	outputs := artifacts.JSONArtifactPathsV1()
	paths := make([]string, 0, len(outputs))
	for path := range outputs {
		paths = append(paths, path)
	}
	sort.Strings(paths)
	for _, path := range paths {
		disk, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(path)))
		if err != nil {
			return ReportV1{}, rejectV1("INPUT_UNREADABLE", "%s: %v", path, err)
		}
		if !bytes.Equal(disk, outputs[path]) {
			return ReportV1{}, rejectV1("ARTIFACT_DRIFT",
				"%s: %d disk bytes (sha256 %s) differ from %d regenerated bytes (sha256 %s)",
				path, len(disk), SHA256HexV1(disk), len(outputs[path]),
				SHA256HexV1(outputs[path]))
		}
		report.Artifacts = append(report.Artifacts, ArtifactReportV1{
			Path: path, SHA256: SHA256HexV1(disk), Bytes: len(disk), Check: "regenerated_exact",
		})
	}
	for _, goArtifact := range []struct {
		path  string
		check func([]byte, ArtifactsV1) error
	}{
		{ScopeLayoutGoPathV1, CheckScopeLayoutGoV1},
		{IOBindingGoPathV1, CheckIOBindingGoV1},
	} {
		source, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(goArtifact.path)))
		if err != nil {
			return ReportV1{}, rejectV1("INPUT_UNREADABLE", "%s: %v", goArtifact.path, err)
		}
		if err := goArtifact.check(source, artifacts); err != nil {
			return ReportV1{}, err
		}
		report.Artifacts = append(report.Artifacts, ArtifactReportV1{
			Path: goArtifact.path, SHA256: SHA256HexV1(source), Bytes: len(source),
			Check: "go_ast_bound",
		})
	}
	fillDerivedReportV1(&report, artifacts.Derived)
	return report, nil
}

func fillDerivedReportV1(report *ReportV1, d DerivedV1) {
	report.Selected = SelectedReportV1{
		Owners: d.Owners, ScopesPerOwner: d.ScopesPerOwner, ScopeRows: d.ScopeRows,
		Depth: d.Depth, StructuredMappingBytes: d.MappingBytes,
		KernelBindingRows: d.Binding.Count, ReactorRows: d.ReactorRows,
		BlockingRows: d.BlockingRows, KernelBindingBytes: d.BindingMappingBytes,
		KernelDeadlineBytes: d.Deadline.Bytes, DeadlineCandidates: d.Deadline.Candidates,
		CompleteFixedBytes: d.CompleteFixedBytes, DynamicStateBytes: d.DynamicStateBytes,
		TaskBitsPerOwner: d.TaskBitsPerOwner, ObjectKind: d.ObjectKind,
		RequirementBit: d.RequirementBit,
	}
	for _, record := range append(append([]RecordV1(nil), d.Records...), d.Binding) {
		report.Records = append(report.Records, RecordReportV1{
			Name: record.GoName, PhysicalName: record.Name, SizeBytes: record.Size,
			AlignBytes: record.Align, Count: record.Count, TotalBytes: record.Size * record.Count,
			Fields: len(record.Fields),
		})
	}
	for _, region := range d.Regions {
		report.Regions = append(report.Regions, regionJSONV1{
			region.Bytes, region.Count, region.Name, region.Offset, region.Stride,
		})
	}
	s := d.Deadline
	report.Deadline = DeadlineReportV1{
		Bytes: s.Bytes, HeaderBytes: s.HeaderBytes, NodeOffset: s.NodeOffset,
		NodeBytes: s.NodeBytes, OwnerCount: s.OwnerCount, HeapOffset: s.HeapOffset,
		HeapBytes: s.HeapBytes, TailOffset: s.TailOffset, TailBytes: s.TailBytes,
	}
	report.Equations = d.EquationsV1
	report.RejectedAlternatives = d.RejectedAlternatives
	report.Nonclaims = []string{
		"no native structured-scope runtime, Kernel binding or deadline service is claimed",
		"object kind 26 and requirement bit 14 are bound as object-contract authority " +
			"rows only; no object-format successor is claimed",
		"no generated artifact was regenerated or rewritten by this report",
	}
}
