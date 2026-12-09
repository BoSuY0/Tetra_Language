package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestServeGetPutDeduplicateAndEmptyBody(t *testing.T) {
	store, err := newCacheStore(t.TempDir(), 64<<20, false)
	if err != nil {
		t.Fatalf("newCacheStore: %v", err)
	}

	act1 := sha256.Sum256([]byte("action-1"))
	act2 := sha256.Sum256([]byte("action-2"))
	actEmpty := sha256.Sum256([]byte("action-empty"))
	payload := []byte("compiled go archive payload")
	outPayload := sha256.Sum256(payload)
	outEmpty := sha256.Sum256(nil)

	var in bytes.Buffer
	enc := json.NewEncoder(&in)
	writeReq := func(r cacheRequest, body []byte) {
		t.Helper()
		if err := enc.Encode(&r); err != nil {
			t.Fatal(err)
		}
		in.WriteByte('\n')
		if r.Command == "put" && r.BodySize > 0 {
			in.WriteByte('"')
			in.WriteString(base64.StdEncoding.EncodeToString(body))
			in.WriteString("\"\n")
		}
	}

	writeReq(cacheRequest{ID: 1, Command: "get", ActionID: act1[:]}, nil)
	var out bytes.Buffer
	if err := serve(&in, &out, store); err != nil {
		t.Fatalf("serve initial get: %v", err)
	}
	if get := decodeAllResponses(t, out.Bytes())[1]; !get.Miss {
		t.Fatalf("initial get must miss, got %+v", get)
	}
	// The protocol permits concurrent requests. Wait for the miss before
	// sending a put for the same action.
	in.Reset()
	out.Reset()
	writeReq(cacheRequest{
		ID: 2, Command: "put", ActionID: act1[:],
		OutputID: outPayload[:], BodySize: int64(len(payload)),
	}, payload)
	// Second action with identical output bytes must deduplicate to same DiskPath.
	writeReq(cacheRequest{
		ID: 3, Command: "put", ActionID: act2[:],
		OutputID: outPayload[:], BodySize: int64(len(payload)),
	}, payload)
	// Zero-byte put sends no body line.
	writeReq(cacheRequest{
		ID: 4, Command: "put", ActionID: actEmpty[:],
		OutputID: outEmpty[:], BodySize: 0,
	}, nil)
	writeReq(cacheRequest{ID: 5, Command: "close"}, nil)

	if err := serve(&in, &out, store); err != nil {
		t.Fatalf("serve: %v", err)
	}

	responses := decodeAllResponses(t, out.Bytes())
	hello, ok := responses[0]
	if !ok || len(hello.KnownCommands) != 3 {
		t.Fatalf("unexpected hello response: %+v", hello)
	}
	if responses[2].Err != "" || responses[2].DiskPath == "" {
		t.Fatalf("put 2 failed: %+v", responses[2])
	}
	if responses[3].DiskPath != responses[2].DiskPath {
		t.Fatalf("expected dedup DiskPath %q, got %q",
			responses[2].DiskPath, responses[3].DiskPath)
	}
	if responses[4].Err != "" || responses[4].DiskPath == "" {
		t.Fatalf("empty put 4 failed: %+v", responses[4])
	}
	if st, err := os.Stat(responses[4].DiskPath); err != nil || st.Size() != 0 {
		t.Fatalf("empty object stat: %v, size=%d", err, st.Size())
	}

	// Second session verifies persistent hit + readable content.
	var in2, out2 bytes.Buffer
	enc2 := json.NewEncoder(&in2)
	_ = enc2.Encode(cacheRequest{ID: 10, Command: "get", ActionID: act2[:]})
	_ = enc2.Encode(cacheRequest{ID: 11, Command: "close"})
	if err := serve(&in2, &out2, store); err != nil {
		t.Fatalf("serve session 2: %v", err)
	}
	res2 := decodeAllResponses(t, out2.Bytes())[10]
	if res2.Miss || res2.Err != "" || !bytes.Equal(res2.OutputID, outPayload[:]) {
		t.Fatalf("expected cache hit on act2, got %+v", res2)
	}
	raw, err := os.ReadFile(res2.DiskPath)
	if err != nil || !bytes.Equal(raw, payload) {
		t.Fatalf("cached body mismatch: %v, %q", err, raw)
	}
}

func TestCacheStoreLRUTrimEvictsOldestAndSweepsActions(t *testing.T) {
	store, err := newCacheStore(t.TempDir(), 128, false)
	if err != nil {
		t.Fatalf("newCacheStore: %v", err)
	}
	store.forceTrim = true

	oldAct := sha256.Sum256([]byte("old-act"))
	newAct := sha256.Sum256([]byte("new-act"))
	oldBody := bytes.Repeat([]byte("a"), 90)
	newBody := bytes.Repeat([]byte("b"), 90)
	oldOut := sha256.Sum256(oldBody)
	newOut := sha256.Sum256(newBody)

	oldPath, err := store.put(oldAct[:], oldOut[:], oldBody)
	if err != nil {
		t.Fatal(err)
	}
	past := time.Now().Add(-2 * time.Hour)
	if err := os.Chtimes(oldPath, past, past); err != nil {
		t.Fatal(err)
	}
	if _, err := store.put(newAct[:], newOut[:], newBody); err != nil {
		t.Fatal(err)
	}

	store.maybeTrim()

	oldRes, err := store.get(oldAct[:])
	if err != nil || oldRes.hit {
		t.Fatalf("expected oldest object evicted, got %+v err=%v", oldRes, err)
	}
	newRes, err := store.get(newAct[:])
	if err != nil || !newRes.hit {
		t.Fatalf("expected newest object retained, got %+v err=%v", newRes, err)
	}
	if _, err := os.Stat(filepath.Join(store.actDir)); err != nil {
		t.Fatalf("actDir missing: %v", err)
	}
}

func decodeAllResponses(t *testing.T, data []byte) map[int64]cacheResponse {
	t.Helper()
	dec := json.NewDecoder(bytes.NewReader(data))
	out := make(map[int64]cacheResponse)
	for {
		var r cacheResponse
		if err := dec.Decode(&r); err != nil {
			break
		}
		out[r.ID] = r
	}
	return out
}
