package runtimeabi

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"
)

func TestMemrtWorkerTLSControlV1Golden(t *testing.T) {
	contractPath := filepath.Join(
		"..", "..", "..", "docs", "contracts", "memory",
		"memrt-worker-tls-control.v1.json",
	)
	raw, err := os.ReadFile(contractPath)
	if err != nil {
		t.Fatal(err)
	}
	if len(raw) != MemrtWorkerTLSControlProjectionBytesV1 {
		t.Fatalf("projection bytes = %d", len(raw))
	}
	projectionDigest := sha256.Sum256(raw)
	if hex.EncodeToString(projectionDigest[:]) !=
		MemrtWorkerTLSControlProjectionSHA256V1 {
		t.Fatalf("projection digest = %x", projectionDigest)
	}
	if !ValidateMemrtWorkerTLSControlProjectionV1(raw) {
		t.Fatal("versioned JSON differs from generated projection")
	}
	copyBytes := MemrtWorkerTLSControlProjectionV1Bytes()
	if !reflect.DeepEqual(copyBytes, raw) {
		t.Fatal("projection byte copy differs")
	}
	copyBytes[0] ^= 1
	if ValidateMemrtWorkerTLSControlProjectionV1(copyBytes) {
		t.Fatal("mutated projection accepted")
	}

	var root map[string]json.RawMessage
	if err := json.Unmarshal(raw, &root); err != nil {
		t.Fatal(err)
	}
	wantKeys := []string{
		"arena", "authority", "canonical_leaf", "control", "decision_id",
		"generation", "kernel_visibility", "legal_transitions", "memory_order",
		"owner", "schema", "schema_version", "states", "target",
		"task_domain_schema_id", "terminal_state", "transition_rules",
	}
	gotKeys := make([]string, 0, len(root))
	for key := range root {
		gotKeys = append(gotKeys, key)
	}
	sort.Strings(gotKeys)
	if !reflect.DeepEqual(gotKeys, wantKeys) {
		t.Fatalf("top-level keys = %v", gotKeys)
	}

	var leaf struct {
		Bytes       int      `json:"bytes"`
		SHA256      string   `json:"sha256"`
		SourceLines []string `json:"source_lines"`
	}
	if err := json.Unmarshal(root["canonical_leaf"], &leaf); err != nil {
		t.Fatal(err)
	}
	reconstructed := []byte(strings.Join(leaf.SourceLines, "\n") + "\n")
	leafDigest := sha256.Sum256(reconstructed)
	if len(reconstructed) != 2117 || leaf.Bytes != 2117 {
		t.Fatalf("leaf bytes = %d/%d", len(reconstructed), leaf.Bytes)
	}
	if got := hex.EncodeToString(leafDigest[:]); got != leaf.SHA256 ||
		got != MemrtWorkerTLSControlLeafSHA256V1 {
		t.Fatalf("leaf digest = %s/%s", got, leaf.SHA256)
	}
	leafText := string(reconstructed)
	for _, required := range []string{
		"after_route_admission_close",
		"no_slot_access_after_DETACHED_publication",
		"route_CLOSING_to_REVOKED",
		"helper_then_thread_exit_parent_join_binding_retirement",
	} {
		if !strings.Contains(leafText, required) {
			t.Fatalf("leaf lacks %q", required)
		}
	}
	for _, forbidden := range []string{
		"after_route_revocation",
		"no_slot_access_after_root_teardown",
		"TD-004-TLS",
	} {
		if strings.Contains(leafText, forbidden) {
			t.Fatalf("leaf retains %q", forbidden)
		}
	}
}

func TestMemrtWorkerTLSControlV1EncodeDecode(t *testing.T) {
	for ordinal := uint32(0); ordinal < MemrtTLSSlotCountV1; ordinal++ {
		generation, ok := MemrtTLSGenerationForSlotOrdinalV1(ordinal)
		if !ok || uint32(generation) != ordinal+1 {
			t.Fatalf("ordinal %d -> %d/%v", ordinal, generation, ok)
		}
		for _, state := range []MemrtTLSStateV1{
			MemrtTLSStatePreparedV1,
			MemrtTLSStateActiveV1,
			MemrtTLSStateDetachedV1,
		} {
			word, ok := EncodeMemrtTLSControlV1(state, generation)
			if !ok {
				t.Fatalf("encode state=%d generation=%d", state, generation)
			}
			decodedState, decodedGeneration, ok := DecodeMemrtTLSControlV1(word)
			if !ok || decodedState != state || decodedGeneration != generation {
				t.Fatalf("decode state=%d generation=%d", state, generation)
			}
		}
	}
	if _, ok := MemrtTLSGenerationForSlotOrdinalV1(MemrtTLSSlotCountV1); ok {
		t.Fatal("one-past ordinal accepted")
	}
	empty, ok := EncodeMemrtTLSControlV1(MemrtTLSStateEmptyV1, 0)
	if !ok || empty != 0 {
		t.Fatal("EMPTY(0) rejected")
	}
}

func TestMemrtWorkerTLSControlV1TransitionMatrix(t *testing.T) {
	words := map[MemrtTLSStateV1]MemrtTLSControlWordV1{}
	for _, state := range []MemrtTLSStateV1{
		MemrtTLSStateEmptyV1,
		MemrtTLSStatePreparedV1,
		MemrtTLSStateActiveV1,
		MemrtTLSStateDetachedV1,
	} {
		generation := MemrtTLSGenerationV1(1)
		if state == MemrtTLSStateEmptyV1 {
			generation = 0
		}
		word, ok := EncodeMemrtTLSControlV1(state, generation)
		if !ok {
			t.Fatal("matrix setup")
		}
		words[state] = word
	}
	want := map[[2]MemrtTLSStateV1]bool{
		{MemrtTLSStateEmptyV1, MemrtTLSStatePreparedV1}:    true,
		{MemrtTLSStatePreparedV1, MemrtTLSStateActiveV1}:   true,
		{MemrtTLSStatePreparedV1, MemrtTLSStateDetachedV1}: true,
		{MemrtTLSStateActiveV1, MemrtTLSStateDetachedV1}:   true,
	}
	for fromState, fromWord := range words {
		for toState, toWord := range words {
			got := ValidMemrtTLSControlTransitionV1(fromWord, toWord)
			if got != want[[2]MemrtTLSStateV1{fromState, toState}] {
				t.Fatalf("transition %d -> %d = %v", fromState, toState, got)
			}
		}
	}
	if got := MemrtTLSControlTransitionsV1(); len(got) != 4 {
		t.Fatalf("transition rows = %d", len(got))
	}
}

func TestMemrtWorkerTLSControlV1ReservedAndGenerationBounds(t *testing.T) {
	for _, word := range []MemrtTLSControlWordV1{
		0x0000000000000004,
		MemrtTLSControlWordV1(1) << MemrtTLSControlGenerationShiftV1,
		(MemrtTLSControlWordV1(MemrtTLSSlotCountV1+1) <<
			MemrtTLSControlGenerationShiftV1) | MemrtTLSControlWordV1(MemrtTLSStateActiveV1),
	} {
		if _, _, ok := DecodeMemrtTLSControlV1(word); ok {
			t.Fatalf("invalid word accepted: %#x", word)
		}
	}
	if _, ok := EncodeMemrtTLSControlV1(MemrtTLSStateEmptyV1, 1); ok {
		t.Fatal("EMPTY(nonzero) accepted")
	}
	if _, ok := EncodeMemrtTLSControlV1(MemrtTLSStatePreparedV1, 0); ok {
		t.Fatal("PREPARED(0) accepted")
	}
	from, _ := EncodeMemrtTLSControlV1(MemrtTLSStateActiveV1, 1)
	to, _ := EncodeMemrtTLSControlV1(MemrtTLSStateDetachedV1, 2)
	if ValidMemrtTLSControlTransitionV1(from, to) {
		t.Fatal("generation substitution accepted")
	}
	if !strings.Contains(memrtWorkerTLSControlProjectionV1,
		"no_slot_access_after_detached_publication\":true") {
		t.Fatal("post-DETACHED access prohibition missing")
	}
}

func TestMemrtWorkerTLSControlV1PureAPI(t *testing.T) {
	type encoder func(
		MemrtTLSStateV1,
		MemrtTLSGenerationV1,
	) (MemrtTLSControlWordV1, bool)
	type decoder func(
		MemrtTLSControlWordV1,
	) (MemrtTLSStateV1, MemrtTLSGenerationV1, bool)

	var _ func(uint32) (MemrtTLSGenerationV1, bool) = MemrtTLSGenerationForSlotOrdinalV1
	var _ encoder = EncodeMemrtTLSControlV1
	var _ decoder = DecodeMemrtTLSControlV1
	var _ func(MemrtTLSControlWordV1, MemrtTLSControlWordV1) bool = ValidMemrtTLSControlTransitionV1
	var _ func() [4]MemrtTLSControlTransitionV1 = MemrtTLSControlTransitionsV1
	var _ func() []byte = MemrtWorkerTLSControlProjectionV1Bytes
	var _ func([]byte) bool = ValidateMemrtWorkerTLSControlProjectionV1

	raw, err := os.ReadFile("memrt_worker_tls_control_v1.go")
	if err != nil {
		t.Fatal(err)
	}
	text := string(raw)
	if !strings.HasPrefix(text,
		"// Code generated by Tetra V1-023A from "+
			"TD-003B-MEMRT-WORKER-TLS-CONTROL-V1; DO NOT EDIT.\n") {
		t.Fatal("generated provenance header drift")
	}
	for _, forbidden := range []string{
		"TD-004-TLS", "sync/atomic", "unsafe", "CompareAndSwap", "Swap(",
	} {
		if strings.Contains(text, forbidden) {
			t.Fatalf("generated source contains %q", forbidden)
		}
	}
	file, err := parser.ParseFile(token.NewFileSet(), "projection.go", raw, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(file.Imports) != 0 {
		t.Fatalf("imports = %d", len(file.Imports))
	}
	exported := make([]string, 0, 33)
	for _, declaration := range file.Decls {
		if function, ok := declaration.(*ast.FuncDecl); ok && ast.IsExported(function.Name.Name) {
			exported = append(exported, function.Name.Name)
		}
		if value, ok := declaration.(*ast.GenDecl); ok {
			for _, specification := range value.Specs {
				switch node := specification.(type) {
				case *ast.TypeSpec:
					if ast.IsExported(node.Name.Name) {
						exported = append(exported, node.Name.Name)
					}
				case *ast.ValueSpec:
					for _, name := range node.Names {
						if value.Tok != token.VAR && ast.IsExported(name.Name) {
							exported = append(exported, name.Name)
						}
					}
				}
			}
		}
		if value, ok := declaration.(*ast.GenDecl); ok && value.Tok == token.VAR {
			for _, specification := range value.Specs {
				for _, name := range specification.(*ast.ValueSpec).Names {
					if ast.IsExported(name.Name) {
						t.Fatalf("exported variable %s", name.Name)
					}
				}
			}
		}
		ast.Inspect(declaration, func(node ast.Node) bool {
			if _, ok := node.(*ast.StarExpr); ok {
				t.Fatal("pointer type in generated API")
			}
			return true
		})
	}
	wantExported := []string{
		"DecodeMemrtTLSControlV1",
		"EncodeMemrtTLSControlV1",
		"MemrtTLSArenaBytesV1",
		"MemrtTLSControlAlignV1",
		"MemrtTLSControlGenerationMaskV1",
		"MemrtTLSControlGenerationShiftV1",
		"MemrtTLSControlOffsetV1",
		"MemrtTLSControlReservedMaskV1",
		"MemrtTLSControlStateMaskV1",
		"MemrtTLSControlTransitionV1",
		"MemrtTLSControlTransitionsV1",
		"MemrtTLSControlWordBytesV1",
		"MemrtTLSControlWordV1",
		"MemrtTLSGenerationForSlotOrdinalV1",
		"MemrtTLSGenerationModeV1",
		"MemrtTLSGenerationPreserveV1",
		"MemrtTLSGenerationV1",
		"MemrtTLSGenerationZeroToAllocatedV1",
		"MemrtTLSSlotAlignV1",
		"MemrtTLSSlotBytesV1",
		"MemrtTLSSlotCountV1",
		"MemrtTLSStateActiveV1",
		"MemrtTLSStateDetachedV1",
		"MemrtTLSStateEmptyV1",
		"MemrtTLSStatePreparedV1",
		"MemrtTLSStateV1",
		"MemrtWorkerTLSControlLeafSHA256V1",
		"MemrtWorkerTLSControlProjectionBytesV1",
		"MemrtWorkerTLSControlProjectionSHA256V1",
		"MemrtWorkerTLSControlProjectionV1Bytes",
		"MemrtWorkerTLSControlSchemaV1",
		"ValidMemrtTLSControlTransitionV1",
		"ValidateMemrtWorkerTLSControlProjectionV1",
	}
	sort.Strings(exported)
	if !reflect.DeepEqual(exported, wantExported) {
		t.Fatalf("exported API = %v", exported)
	}
}
