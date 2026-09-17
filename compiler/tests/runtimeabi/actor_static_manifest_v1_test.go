package runtimeabi_test

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"tetra_language/compiler/internal/runtimeabi"
)

func TestActorStaticABIManifestMatchesFrozenAuthority(t *testing.T) {
	root := filepath.Join("..", "..", "..")
	path := filepath.Join(root, "docs/contracts/actors/actor-static-abi.v1.json")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var manifest struct {
		Schema    string `json:"schema"`
		Target    string `json:"target"`
		Endian    string `json:"endian"`
		Authority []struct {
			Source string `json:"source"`
			Schema string `json:"schema"`
			SHA256 string `json:"sha256"`
		} `json:"authority"`
		Layouts []runtimeabi.ActorABILayoutV1 `json:"layouts"`
	}
	decoder := json.NewDecoder(strings.NewReader(string(data)))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&manifest); err != nil {
		t.Fatal(err)
	}
	if manifest.Schema != "tetra.actor.static-abi.v1" ||
		manifest.Target != "linux-x64-sysv" || manifest.Endian != "little" {
		t.Fatal("unexpected static ABI manifest identity")
	}
	if len(manifest.Authority) != 5 || len(manifest.Layouts) != 17 {
		t.Fatal("incomplete static ABI authority/layout set")
	}
	seen := map[string]bool{}
	for _, authority := range manifest.Authority {
		if seen[authority.Schema] {
			t.Fatalf("duplicate authority %q", authority.Schema)
		}
		seen[authority.Schema] = true
		doc, err := os.ReadFile(filepath.Join(root, authority.Source))
		if err != nil {
			t.Fatal(err)
		}
		prefix := "```text\nschema=" + authority.Schema + "\n"
		if strings.Count(string(doc), prefix) != 1 {
			t.Fatalf("expected one exact canonical preimage for %s", authority.Schema)
		}
		_, body, _ := strings.Cut(string(doc), prefix)
		body, _, ok := strings.Cut(body, "```")
		if !ok {
			t.Fatalf("unterminated authority block %s", authority.Schema)
		}
		preimage := "schema=" + authority.Schema + "\n" + body
		if strings.Contains(preimage, "\r") || !strings.HasSuffix(preimage, "\n") {
			t.Fatal("canonical preimage must use LF including a final LF")
		}
		digest := sha256.Sum256([]byte(preimage))
		if hex.EncodeToString(digest[:]) != authority.SHA256 {
			t.Fatalf("static ABI authority changed: %s", authority.Source)
		}
	}
	got := runtimeabi.ActorStaticLayoutsV1()
	if !reflect.DeepEqual(got, manifest.Layouts) {
		t.Fatal("compiler layouts differ from frozen static ABI manifest")
	}
	for _, layout := range got {
		if layout.Align == 0 || layout.Align&(layout.Align-1) != 0 ||
			layout.Bytes%layout.Align != 0 {
			t.Fatalf("invalid size/alignment: %+v", layout)
		}
		var end uint32
		for _, field := range layout.Fields {
			if field.Offset != end || field.Bytes == 0 {
				t.Fatalf("overlap or implicit padding in %s: %+v", layout.Name, field)
			}
			end += field.Bytes
		}
		if end != layout.Bytes {
			t.Fatalf("fields do not cover %s", layout.Name)
		}
	}
}
