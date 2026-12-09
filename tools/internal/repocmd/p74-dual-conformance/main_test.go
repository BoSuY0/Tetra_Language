package command

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"testing"
)

func acceptedOutcome() []byte {
	raw := make([]byte, 192)
	copy(raw[:8], []byte("T4RSOV1\x00"))
	binary.BigEndian.PutUint16(raw[8:10], 1)
	binary.BigEndian.PutUint16(raw[10:12], 192)
	raw[12] = 1
	binary.BigEndian.PutUint16(raw[16:18], 1)
	raw[32] = 1
	raw[64] = 1
	raw[96] = 1
	digest := sha256.Sum256(nil)
	copy(raw[144:176], digest[:])
	return raw
}

func TestValidateStreamExactOutcome(t *testing.T) {
	raw := acceptedOutcome()
	count, err := validateStream(raw)
	if err != nil || count != 1 {
		t.Fatalf("validateStream = %d, %v", count, err)
	}
}

func TestValidateStreamRejectsEveryFramingBoundary(t *testing.T) {
	baseline := acceptedOutcome()
	mutations := map[string]func([]byte) []byte{
		"truncated": func(raw []byte) []byte { return raw[:191] },
		"magic":     func(raw []byte) []byte { raw[0] ^= 1; return raw },
		"reserved":  func(raw []byte) []byte { raw[176] = 1; return raw },
		"body count": func(raw []byte) []byte {
			binary.BigEndian.PutUint64(raw[136:144], 1)
			return raw
		},
		"body digest": func(raw []byte) []byte { raw[144] ^= 1; return raw },
	}
	for name, mutate := range mutations {
		t.Run(name, func(t *testing.T) {
			if _, err := validateStream(mutate(bytes.Clone(baseline))); err == nil {
				t.Fatal("mutation accepted")
			}
		})
	}
}

func TestCompareResultsRejectsUnequalBytesBeforeSummaries(t *testing.T) {
	left := acceptedOutcome()
	right := bytes.Clone(left)
	right[64] ^= 1
	if err := compareResults(left, right, interpreterSummary{}, interpreterSummary{}); err == nil {
		t.Fatal("unequal streams accepted")
	}
}

func TestEqualDigestMapsIsSetExact(t *testing.T) {
	if !equalDigestMaps(map[string]string{"a": "1"}, map[string]string{"a": "1"}) {
		t.Fatal("equal maps rejected")
	}
	if equalDigestMaps(map[string]string{"a": "1"}, map[string]string{"a": "2"}) {
		t.Fatal("unequal maps accepted")
	}
}
