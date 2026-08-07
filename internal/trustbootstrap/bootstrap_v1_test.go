package trustbootstrap

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestClusterEpochOneBootstrapFromFrozenContext(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join(
		repositoryRoot(t),
		"docs/contracts/security/node-tls-credential-public-vector-context.v1.json",
	))
	if err != nil {
		t.Fatal(err)
	}
	var context struct {
		Bootstrap json.RawMessage `json:"cluster_trust_bootstrap"`
		Signature string          `json:"cluster_trust_bootstrap_successor_signature_ed25519_base64"`
	}
	if err := json.Unmarshal(raw, &context); err != nil {
		t.Fatal(err)
	}
	jcs, err := CanonicalizeJCS(context.Bootstrap, ClusterBootstrapMaximumBytes)
	if err != nil {
		t.Fatal(err)
	}
	signature, err := base64.StdEncoding.Strict().DecodeString(context.Signature)
	if err != nil {
		t.Fatal(err)
	}
	envelope := make([]byte, 8+len(jcs)+len(signature))
	binary.BigEndian.PutUint32(envelope[0:4], uint32(len(jcs)))
	binary.BigEndian.PutUint16(envelope[4:6], 0)
	binary.BigEndian.PutUint16(envelope[6:8], uint16(len(signature)))
	copy(envelope[8:], jcs)
	copy(envelope[8+len(jcs):], signature)
	parsed, err := ParseClusterBootstrapEnvelope(envelope, nil, 0, [32]byte{})
	if err != nil {
		t.Fatal(err)
	}
	if parsed.Epoch != 1 || parsed.JCSSHA256 != sha256.Sum256(jcs) {
		t.Fatal("epoch-one bootstrap identity mismatch")
	}
	envelope[len(envelope)-1] ^= 1
	if _, err := ParseClusterBootstrapEnvelope(envelope, nil, 0, [32]byte{}); err == nil {
		t.Fatal("mutated successor signature was accepted")
	}
}

func TestKeyDomainsRejectEqualMaterial(t *testing.T) {
	var same [32]byte
	same[0] = 1
	if err := ValidateDistinctKeyDomains([]KeyDomain{
		{Name: "cluster-offline", Public: same[:], KeyID: sha256.Sum256([]byte("a"))},
		{Name: "privacy-offline", Public: same[:], KeyID: sha256.Sum256([]byte("b"))},
	}); err == nil {
		t.Fatal("equal cross-domain public material was accepted")
	}
}
