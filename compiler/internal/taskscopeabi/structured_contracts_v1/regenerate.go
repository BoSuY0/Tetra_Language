// Package structuredcontractsv1 is the independent V1-066A regenerator.
//
// It re-derives every TD-005-SS scope, membership, completion, Kernel binding
// and descriptor-index row from the authority documents. It shares no code
// with compiler/internal/taskscopeabi/generate.go: record layouts, sizes,
// offsets, region extents and descriptor ranges come from the authority rows
// and a closed type grammar, never from a hand-copied record table. The JSON
// byte format (sorted keys, no HTML escaping, no trailing newline) is the
// published contract that both generators must reproduce exactly.
package structuredcontractsv1

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Authority document paths, relative to the repository root.
const (
	ActorLanguagePathV1   = "docs/architecture/actor_language_api_v1.md"
	StructuredScopePathV1 = "docs/architecture/actor_structured_scope_v1.md"
	ExecutionKernelPathV1 = "docs/architecture/execution_kernel_v1.md"
	ObjectContractPathV1  = "docs/architecture/object_contract_digest_table_v1.md"
	DigestSuccessorPathV1 = "docs/architecture/" +
		"shared_runtime_digest_cascade_authority_successor_v1.md"
)

// Canonical block selectors.
const (
	SelectorActorSourceV1   = "schema=tetra.actor.language.source-api.v1"
	SelectorActorPhysicalV1 = "schema=tetra.actor.language.physical-abi.v1"
	SelectorStructuredV1    = "schema=tetra.actor.structured-scope.physical-abi.v1"
	SelectorTransferV1      = "schema=tetra.actor.task-result-transfer-plan.v1"
	SelectorKernelV1        = "tetra.exec.layout.v1"
	SelectorObjectV1        = "schema=tetra.tobj.object-contract-registry-schema.v1"
)

// InputsV1 holds the raw authority documents.
type InputsV1 struct {
	ActorLanguage   []byte
	StructuredScope []byte
	ExecutionKernel []byte
	ObjectContract  []byte
	DigestSuccessor []byte
}

// PinsV1 holds the digests the regenerator binds.
type PinsV1 struct {
	ActorSource        string
	ActorPhysical      string
	StructuredAuthored string
	StructuredActive   string
	Transfer           string
	KernelAuthored     string
	KernelActive       string
	Object             string
	RuntimeSourceAPI   string
}

// DefaultPinsV1 returns the frozen V1-066A digests.
func DefaultPinsV1() PinsV1 {
	return PinsV1{
		ActorSource: "fef7f0078340c658d53312ce1fbc96fe" +
			"48bfb09e9e1fc390f6ca85d04cf41301",
		ActorPhysical: "e070852f92905ade5bfc98712c18fa64" +
			"1eec2ebafd4d55c34d3255726428eb24",
		StructuredAuthored: "3a887690bf41c20123d46afec8f1dfdf" +
			"10dc9885705dbbe63a28d6233d077c7d",
		StructuredActive: "09bf882f9b35f6001fa138e33b21ab97" +
			"54c8fd8f11ce827e20e6d47ade253736",
		Transfer: "95c141978ce84dbd869dcfd70cbd4a3e" +
			"d28e6786d759e7e4e8890b832ebd0b20",
		KernelAuthored: "1ef6d8dda30c488d5e88339bba826836" +
			"8f541f5add95f67d6d86d71f503cd9f0",
		KernelActive: "6353d7d351ad72e2d3c3311867f9fa66" +
			"576feb880d777c402aa116b155a91aa2",
		Object: "c846939b1700003f0730eeb9baf1a4db" +
			"15ebaefa5050eaba4da3519523a26997",
		RuntimeSourceAPI: "0fd516062ea487887cfbf2e5482d90b2" +
			"7158c43478272b373cc4b391edb09bb9",
	}
}

// LoadInputsV1 reads the authority documents under root.
func LoadInputsV1(root string) (InputsV1, error) {
	var input InputsV1
	targets := []struct {
		path string
		dst  *[]byte
	}{
		{ActorLanguagePathV1, &input.ActorLanguage},
		{StructuredScopePathV1, &input.StructuredScope},
		{ExecutionKernelPathV1, &input.ExecutionKernel},
		{ObjectContractPathV1, &input.ObjectContract},
		{DigestSuccessorPathV1, &input.DigestSuccessor},
	}
	for _, target := range targets {
		raw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(target.path)))
		if err != nil {
			return InputsV1{}, rejectV1("INPUT_UNREADABLE", "%s: %v", target.path, err)
		}
		*target.dst = raw
	}
	return input, nil
}

// BlocksV1 holds the extracted canonical preimages.
type BlocksV1 struct {
	ActorSource   []byte
	ActorPhysical []byte
	Structured    []byte
	Transfer      []byte
	Kernel        []byte
	Object        []byte
}

// ArtifactsV1 holds the regenerated JSON contracts and the derived model.
type ArtifactsV1 struct {
	CompletionBitmap []byte
	DescriptorIndex  []byte
	IOBinding        []byte
	Membership       []byte
	ResultTransfer   []byte
	ScopeLayout      []byte
	SourceAPI        []byte
	Blocks           BlocksV1
	Derived          DerivedV1
	Pins             PinsV1
}

// JSONArtifactPathsV1 maps each regenerated JSON artifact to its repository path.
func (a ArtifactsV1) JSONArtifactPathsV1() map[string][]byte {
	return map[string][]byte{
		"docs/contracts/actors/task-scope-layout.v1.json":                   a.ScopeLayout,
		"docs/contracts/actors/task-scope-membership-layout.v1.json":        a.Membership,
		"docs/contracts/actors/task-scope-completion-bitmap-layout.v1.json": a.CompletionBitmap,
		"docs/contracts/actors/task-scope-io-binding-layout.v1.json":        a.IOBinding,
		"docs/contracts/actors/task-scope-kernel-descriptor-index.v1.json":  a.DescriptorIndex,
		"docs/contracts/actors/task-scope-source-api.v1.json":               a.SourceAPI,
		"docs/contracts/actors/task-result-transfer-plan.v1.json":           a.ResultTransfer,
	}
}

// Generated Go artifact paths.
const (
	ScopeLayoutGoPathV1 = "compiler/internal/actorsrt/task_scope_layout_v1.go"
	IOBindingGoPathV1   = "compiler/internal/actorsrt/task_scope_io_binding_v1.go"
)

// ExtractBlockV1 returns the canonical preimage selected by selector.
func ExtractBlockV1(document []byte, selector string) ([]byte, error) {
	if len(document) == 0 {
		return nil, rejectV1("AUTHORITY_FORMAT", "empty authority for %q", selector)
	}
	if bytes.HasPrefix(document, []byte("\xef\xbb\xbf")) || bytes.ContainsRune(document, '\r') {
		return nil, rejectV1("AUTHORITY_FORMAT", "BOM or CR in authority for %q", selector)
	}
	fence := "```text\n"
	open := fence + selector + "\n"
	if strings.Count(string(document), open) != 1 {
		return nil, rejectV1("AUTHORITY_FORMAT", "selector %q is absent or duplicated", selector)
	}
	text := string(document)
	start := strings.Index(text, open) + len(fence)
	closeMarker := "```\n<!-- TETRA-AUTHORITY-DIGEST-V1\n"
	length := strings.Index(text[start:], closeMarker)
	if length <= 0 || text[start+length-1] != '\n' {
		return nil, rejectV1("AUTHORITY_FORMAT", "selector %q has no digest close", selector)
	}
	return []byte(text[start : start+length]), nil
}

// SHA256HexV1 returns the lowercase hexadecimal SHA-256 of raw.
func SHA256HexV1(raw []byte) string {
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

func splitRowsV1(block []byte) []string {
	text := strings.TrimSuffix(string(block), "\n")
	if text == "" {
		return nil
	}
	return strings.Split(text, "\n")
}

func extractBlocksV1(input InputsV1) (BlocksV1, error) {
	var blocks BlocksV1
	targets := []struct {
		doc      []byte
		selector string
		dst      *[]byte
	}{
		{input.ActorLanguage, SelectorActorSourceV1, &blocks.ActorSource},
		{input.ActorLanguage, SelectorActorPhysicalV1, &blocks.ActorPhysical},
		{input.StructuredScope, SelectorStructuredV1, &blocks.Structured},
		{input.StructuredScope, SelectorTransferV1, &blocks.Transfer},
		{input.ExecutionKernel, SelectorKernelV1, &blocks.Kernel},
		{input.ObjectContract, SelectorObjectV1, &blocks.Object},
	}
	for _, target := range targets {
		raw, err := ExtractBlockV1(target.doc, target.selector)
		if err != nil {
			return BlocksV1{}, err
		}
		*target.dst = raw
	}
	return blocks, nil
}

// RegenerateV1 re-derives every JSON artifact under the frozen pins.
func RegenerateV1(input InputsV1) (ArtifactsV1, error) {
	return RegenerateWithPinsV1(input, DefaultPinsV1())
}

// RegenerateWithPinsV1 re-derives every JSON artifact under pins. Semantic
// rules run before the digest pins, so a re-pinned mutation still fails.
func RegenerateWithPinsV1(input InputsV1, pins PinsV1) (ArtifactsV1, error) {
	blocks, err := extractBlocksV1(input)
	if err != nil {
		return ArtifactsV1{}, err
	}
	derived, err := deriveV1(blocks, pins)
	if err != nil {
		return ArtifactsV1{}, err
	}
	if err := verifyPinsV1(input, blocks, pins); err != nil {
		return ArtifactsV1{}, err
	}
	artifacts, err := renderV1(blocks, derived, pins)
	if err != nil {
		return ArtifactsV1{}, err
	}
	artifacts.Blocks = blocks
	artifacts.Derived = derived
	artifacts.Pins = pins
	return artifacts, nil
}

// RepinV1 is a test hook: it recomputes every authored block digest from
// input and rewrites the successor rows to match, so only the semantic rules
// can reject the input.
func RepinV1(input InputsV1) (InputsV1, PinsV1, error) {
	blocks, err := extractBlocksV1(input)
	if err != nil {
		return InputsV1{}, PinsV1{}, err
	}
	pins := DefaultPinsV1()
	frozen := DefaultPinsV1()
	pins.ActorSource = SHA256HexV1(blocks.ActorSource)
	pins.ActorPhysical = SHA256HexV1(blocks.ActorPhysical)
	pins.StructuredAuthored = SHA256HexV1(blocks.Structured)
	pins.Transfer = SHA256HexV1(blocks.Transfer)
	pins.KernelAuthored = SHA256HexV1(blocks.Kernel)
	pins.Object = SHA256HexV1(blocks.Object)
	successor := string(input.DigestSuccessor)
	successor = strings.Replace(successor,
		"| Structured scope | `"+frozen.StructuredAuthored+"`",
		"| Structured scope | `"+pins.StructuredAuthored+"`", 1)
	successor = strings.Replace(successor,
		"| Kernel layout | `"+frozen.KernelAuthored+"`",
		"| Kernel layout | `"+pins.KernelAuthored+"`", 1)
	input.DigestSuccessor = []byte(successor)
	return input, pins, nil
}

func verifyPinsV1(input InputsV1, blocks BlocksV1, pins PinsV1) error {
	checks := []struct {
		label string
		raw   []byte
		want  string
	}{
		{"Actor source", blocks.ActorSource, pins.ActorSource},
		{"Actor physical", blocks.ActorPhysical, pins.ActorPhysical},
		{"structured scope", blocks.Structured, pins.StructuredAuthored},
		{"result transfer", blocks.Transfer, pins.Transfer},
		{"Kernel layout", blocks.Kernel, pins.KernelAuthored},
		{"object table", blocks.Object, pins.Object},
	}
	for _, check := range checks {
		if got := SHA256HexV1(check.raw); got != check.want {
			return rejectV1("DIGEST_DRIFT", "%s block SHA-256 %s, pinned %s",
				check.label, got, check.want)
		}
	}
	rows := []string{
		"| Structured scope | `" + pins.StructuredAuthored + "` | `" +
			pins.StructuredActive + "` |",
		"| Kernel layout | `" + pins.KernelAuthored + "` | `" + pins.KernelActive + "` |",
	}
	for _, row := range rows {
		if count := strings.Count(string(input.DigestSuccessor), row); count != 1 {
			return rejectV1("DIGEST_SUCCESSOR", "successor row %q count %d", row, count)
		}
	}
	return nil
}

func canonicalV1(value any) ([]byte, error) {
	var buffer bytes.Buffer
	encoder := json.NewEncoder(&buffer)
	encoder.SetEscapeHTML(false)
	if err := encoder.Encode(value); err != nil {
		return nil, err
	}
	return bytes.TrimRight(buffer.Bytes(), "\n"), nil
}

// RejectionV1 is a stable diagnostic: Code never changes for one rule.
type RejectionV1 struct {
	Code   string
	Detail string
}

func (r *RejectionV1) Error() string {
	return "structured-contracts-v1: REJECT " + r.Code + ": " + r.Detail
}

func rejectV1(code, format string, args ...any) error {
	return &RejectionV1{Code: code, Detail: fmt.Sprintf(format, args...)}
}

// RejectionCodeV1 returns the stable code of err, or "" when err is not a
// rejection.
func RejectionCodeV1(err error) string {
	if rejection, ok := err.(*RejectionV1); ok {
		return rejection.Code
	}
	return ""
}
