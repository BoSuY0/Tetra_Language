package actorremoteabi

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func repositoryRootV1(t *testing.T) string {
	t.Helper()
	root, err := filepath.Abs(filepath.Join("..", "..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	return root
}

func TestExecutableClosureCurrentManifest(t *testing.T) {
	manifest, receipt, err := ReadAndValidateExecutableClosureV1(repositoryRootV1(t))
	if err != nil {
		t.Fatal(err)
	}
	if len(manifest.Entries) < 20 || len(manifest.Edges) < 20 || receipt == ([32]byte{}) {
		t.Fatalf("manifest closure is incomplete: entries=%d edges=%d receipt=%x",
			len(manifest.Entries), len(manifest.Edges), receipt)
	}
}

func TestExecutableClosureRejectsGraphMutations(t *testing.T) {
	root := repositoryRootV1(t)
	raw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(CausalManifestPathV1)))
	if err != nil {
		t.Fatal(err)
	}
	reader := func(relative string) ([]byte, error) {
		return os.ReadFile(filepath.Join(root, filepath.FromSlash(relative)))
	}
	var baseline map[string]any
	if err := json.Unmarshal(raw, &baseline); err != nil {
		t.Fatal(err)
	}
	mutations := map[string]func(map[string]any){
		"missing entry": func(value map[string]any) {
			value["entries"] = value["entries"].([]any)[1:]
		},
		"duplicate entry": func(value map[string]any) {
			rows := value["entries"].([]any)
			value["entries"] = append(rows, rows[len(rows)-1])
		},
		"self edge": func(value map[string]any) {
			edge := value["edges"].([]any)[0].(map[string]any)
			edge["to"] = edge["from"]
		},
		"missing endpoint": func(value map[string]any) {
			value["edges"].([]any)[0].(map[string]any)["to"] = "MISSING"
		},
		"unknown relation": func(value map[string]any) {
			value["edges"].([]any)[0].(map[string]any)["relation"] = "ALLOW"
		},
	}
	for name, mutate := range mutations {
		t.Run(name, func(t *testing.T) {
			candidate := cloneJSONV1(t, baseline)
			mutate(candidate)
			encoded, err := json.Marshal(candidate)
			if err != nil {
				t.Fatal(err)
			}
			encoded = append(encoded, '\n')
			if _, err := ValidateExecutableClosureV1(encoded, reader); err == nil {
				t.Fatal("graph mutation accepted")
			}
		})
	}
}

func TestExecutableClosureRejectsContentAndFramingMutations(t *testing.T) {
	root := repositoryRootV1(t)
	raw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(CausalManifestPathV1)))
	if err != nil {
		t.Fatal(err)
	}
	reader := func(relative string) ([]byte, error) {
		return os.ReadFile(filepath.Join(root, filepath.FromSlash(relative)))
	}
	for name, candidate := range map[string][]byte{
		"missing LF": raw[:len(raw)-1],
		"CRLF":       bytes.ReplaceAll(raw, []byte{'\n'}, []byte{'\r', '\n'}),
		"BOM":        append([]byte{0xef, 0xbb, 0xbf}, raw...),
		"trailing":   append(bytes.Clone(raw), []byte("{}\n")...),
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := ValidateExecutableClosureV1(candidate, reader); err == nil {
				t.Fatal("framing mutation accepted")
			}
		})
	}
	duplicate := strings.Replace(string(raw), `"schema":`, `"schema":"duplicate","schema":`, 1)
	if _, err := ValidateExecutableClosureV1([]byte(duplicate), reader); err == nil {
		t.Fatal("duplicate key accepted")
	}
}

func TestExecutableClosureGenerationReceiptIsOrderBound(t *testing.T) {
	entries := []CausalEntryV1{
		{EntryID: "A", RawSHA256: strings.Repeat("1", 64), SelectedSHA256: strings.Repeat("2", 64)},
		{EntryID: "B", RawSHA256: strings.Repeat("3", 64), SelectedSHA256: strings.Repeat("4", 64)},
	}
	left, err := GenerationReceiptV1([]byte("manifest\n"), entries)
	if err != nil {
		t.Fatal(err)
	}
	entries[0], entries[1] = entries[1], entries[0]
	right, err := GenerationReceiptV1([]byte("manifest\n"), entries)
	if err != nil {
		t.Fatal(err)
	}
	if left == right || left == ([32]byte{}) || right == ([32]byte{}) {
		t.Fatal("generation receipt is not order-bound")
	}
}

func TestExecutableClosureBindingRootBindsEveryParent(t *testing.T) {
	var parents [6][32]byte
	for index := range parents {
		parents[index] = sha256.Sum256([]byte{byte(index + 1)})
	}
	baseline := EncodeBindingRootV1(
		parents[0], parents[1], parents[2], parents[3], parents[4], parents[5],
	)
	if baseline == ([32]byte{}) {
		t.Fatal("binding root is zero")
	}
	for index := range parents {
		candidate := parents
		candidate[index][0] ^= 1
		changed := EncodeBindingRootV1(
			candidate[0], candidate[1], candidate[2],
			candidate[3], candidate[4], candidate[5],
		)
		if changed == baseline {
			t.Fatalf("parent %d is not bound", index)
		}
	}
}

func cloneJSONV1(t *testing.T, input map[string]any) map[string]any {
	t.Helper()
	raw, err := json.Marshal(input)
	if err != nil {
		t.Fatal(err)
	}
	var result map[string]any
	if err := json.Unmarshal(raw, &result); err != nil {
		t.Fatal(err)
	}
	if reflect.ValueOf(result).IsNil() {
		t.Fatal("clone is nil")
	}
	return result
}
