package main

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tetra_language/tools/internal/v1roadmapexec/canonical"
)

func TestValidateTextSemanticInputLockAcceptsFrozenAuthority(t *testing.T) {
	raw := canonicalExpectedTextLock(t)
	if err := validateTextSemanticInputLock(raw); err != nil {
		t.Fatalf("validateTextSemanticInputLock: %v", err)
	}
}

func TestRepositoryTextSemanticInputLockMatchesFrozenAuthority(t *testing.T) {
	root := filepath.Clean(filepath.Join("..", "..", ".."))
	raw, err := os.ReadFile(
		filepath.Join(
			root,
			"docs",
			"contracts",
			"surface",
			"text-semantic-input-lock.v1.json",
		),
	)
	if err != nil {
		t.Fatalf("read repository lock: %v", err)
	}
	if err := validateTextSemanticInputLock(raw); err != nil {
		t.Fatalf("repository lock: %v", err)
	}
	if !bytes.Equal(raw, canonicalExpectedTextLock(t)) {
		t.Fatal("repository lock differs from the frozen TD-007-T authority")
	}
}

func TestValidateTextSemanticInputLockRejectsDuplicateNoncanonicalAndUnknown(t *testing.T) {
	raw := canonicalExpectedTextLock(t)
	duplicate := bytes.Replace(raw, []byte(`"schema":`), []byte(`"schema":"duplicate","schema":`), 1)
	unknown := bytes.Replace(raw, []byte(`{"authority":`), []byte(`{"authority":`), 1)
	unknown = bytes.Replace(
		unknown,
		[]byte(`,"decision_id":`),
		[]byte(`,"compatibility_fallback":true,"decision_id":`),
		1,
	)
	for name, candidate := range map[string][]byte{
		"duplicate":    duplicate,
		"noncanonical": append([]byte("\n"), raw...),
		"unknown":      unknown,
	} {
		t.Run(name, func(t *testing.T) {
			if err := validateTextSemanticInputLock(candidate); err == nil {
				t.Fatal("invalid lock accepted")
			}
		})
	}
}

func TestValidateTextSemanticInputLockRejectsSemanticIdentityMutations(t *testing.T) {
	mutations := map[string]func(map[string]any){
		"unicode-version": func(lock map[string]any) {
			lock["unicode"].(map[string]any)["version"] = "16.0.0"
		},
		"unicode-row-order": func(lock map[string]any) {
			files := lock["unicode"].(map[string]any)["files"].([]any)
			files[0], files[1] = files[1], files[0]
		},
		"font-digest": func(lock map[string]any) {
			lock["font"].(map[string]any)["runtime_font"].(map[string]any)["sha256"] =
				strings.Repeat("0", 64)
		},
		"opentype-page": func(lock map[string]any) {
			lock["opentype"].(map[string]any)["pages"].([]any)[0].(map[string]any)["bytes"] =
				json.Number("1")
		},
		"oracle-role": func(lock map[string]any) {
			lock["offline_oracles"].([]any)[0].(map[string]any)["role"] = "RUNTIME_FALLBACK"
		},
		"oracle-redirect": func(lock map[string]any) {
			lock["offline_oracles"].([]any)[0].(map[string]any)["redirect_count"] = json.Number("0")
		},
		"wayland-protocol": func(lock map[string]any) {
			lock["platform_protocols"].(map[string]any)["wayland"].(map[string]any)["sha256"] =
				strings.Repeat("1", 64)
		},
		"editcontext-revision": func(lock map[string]any) {
			lock["platform_protocols"].(map[string]any)["web"].(map[string]any)["revision"] =
				strings.Repeat("2", 40)
		},
	}
	for name, mutate := range mutations {
		t.Run(name, func(t *testing.T) {
			value := decodeTextTestObject(t, canonicalExpectedTextLock(t))
			mutate(value)
			value["lock_id"] = textTestFramedID(t, value)
			if err := validateTextSemanticInputLock(textTestCanonical(t, value)); err == nil {
				t.Fatal("semantic drift accepted after claim-aware rehash")
			}
		})
	}
}

func TestValidateTextSemanticInputLockRejectsShortDigestWithoutRehash(t *testing.T) {
	value := decodeTextTestObject(t, canonicalExpectedTextLock(t))
	value["authority"].(map[string]any)["sha256"] = strings.Repeat("a", 40)
	if err := validateTextSemanticInputLock(textTestCanonical(t, value)); err == nil {
		t.Fatal("short digest accepted")
	}
}

func canonicalExpectedTextLock(t *testing.T) []byte {
	t.Helper()
	value := expectedTextSemanticInputLock()
	raw, err := canonicalTextSemanticInputLock(value)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func decodeTextTestObject(t *testing.T, raw []byte) map[string]any {
	t.Helper()
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	var value map[string]any
	if err := decoder.Decode(&value); err != nil {
		t.Fatal(err)
	}
	return value
}

func textTestCanonical(t *testing.T, value any) []byte {
	t.Helper()
	raw, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	result, err := canonical.Canonicalize(raw)
	if err != nil {
		t.Fatal(err)
	}
	return result
}

func textTestFramedID(t *testing.T, value map[string]any) string {
	t.Helper()
	body := make(map[string]any, len(value))
	for key, item := range value {
		if key != "lock_id" {
			body[key] = item
		}
	}
	payload := textTestCanonical(t, body)
	domain := "tetra.surface.text-semantic-input-lock.v1"
	frame := make([]byte, 0, len(domain)+9+len(payload))
	frame = append(frame, domain...)
	frame = append(frame, 0)
	var width [8]byte
	binary.BigEndian.PutUint64(width[:], uint64(len(payload)))
	frame = append(frame, width[:]...)
	frame = append(frame, payload...)
	return textSHA256Hex(frame)
}
