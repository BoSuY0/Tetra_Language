package stdlib_test

import (
	"bytes"
	"crypto/ed25519"
	"fmt"
	"testing"
)

func TestNativeEd25519(t *testing.T) {
	program := buildCryptoFixture(t, "ed25519.tetra")
	t.Run("RFC8032", func(t *testing.T) {
		seed := decodeHex(t, "9d61b19deffd5a60ba844af492ec2cc44449c5697b326919703bac031cae7f60")
		public := decodeHex(t, "d75a980182b10ab7d54bfed3c964073a0ee172f3daa62325af021a68f707511a")
		signature := decodeHex(t,
			"e5564300c360ac729086e2cc806e828a84877f1eb8e5d974d873e06522490155"+
				"5fb8821590a33bacc61e39701cf9b46bd25bf5f0595bbe24655141438e7a100b")
		frame := append([]byte{'s'}, seed...)
		out, stderr := run(t, program, 0, string(frame))
		if stderr != "" || !bytes.Equal([]byte(out), append(public, signature...)) {
			t.Fatal("public key or signature differs from RFC 8032")
		}
		checkEdVerification(t, program, public, signature, nil, 0)
	})
	for _, size := range []int{1, 47, 48, 63, 64, 65, 1024, 2049} {
		t.Run(fmt.Sprintf("Message%d", size), func(t *testing.T) {
			// Preserve the frame boundaries around the SHA-512 prefix and padding.
			seed := pattern(32, 23, size)
			message := pattern(size, 19, 6)
			key := ed25519.NewKeyFromSeed(seed)
			public := key.Public().(ed25519.PublicKey)
			signature := ed25519.Sign(key, message)
			frame := append(append([]byte{'s'}, seed...), message...)
			out, stderr := run(t, program, 0, string(frame))
			if stderr != "" || !bytes.Equal([]byte(out), append(public, signature...)) {
				t.Fatal("native key or signature differs from the independent reference")
			}
			checkEdVerification(t, program, public, signature, message, 0)
		})
	}

	t.Run("RejectInvalidSignatures", func(t *testing.T) {
		key := ed25519.NewKeyFromSeed(pattern(32, 3, 7))
		public := key.Public().(ed25519.PublicKey)
		msg := []byte("verify only this message")
		signature := ed25519.Sign(key, msg)
		checkEdVerification(t, program, public, signature, []byte("changed message"), 10)
		invalid := bytes.Clone(signature)
		invalid[0] ^= 1
		checkEdVerification(t, program, public, invalid, msg, 10)
		order := decodeHex(t, "edd3f55c1a631258d69cf7a2def9de1400000000000000000000000000000010")
		copy(invalid, signature)
		copy(invalid[32:], order)
		checkEdVerification(t, program, public, invalid, msg, 10)
		identity := make([]byte, 32)
		identity[0] = 1
		forged := make([]byte, 64)
		forged[0] = 1
		checkEdVerification(t, program, identity, forged, msg, 10)
		noncanonical := decodeHex(t,
			"edffffffffffffffffffffffffffffffffffffffffffffffffffffffffffff7f")
		checkEdVerification(t, program, noncanonical, signature, msg, 10)
		copy(invalid, signature)
		copy(invalid, noncanonical)
		checkEdVerification(t, program, public, invalid, msg, 10)
	})
}

func checkEdVerification(t *testing.T, path string, pub, sig, msg []byte, status int) {
	t.Helper()
	frame := make([]byte, 0, 1+len(pub)+len(sig)+len(msg))
	frame = append(frame, 'v')
	frame = append(frame, pub...)
	frame = append(frame, sig...)
	frame = append(frame, msg...)
	stdout, stderr := run(t, path, status, string(frame))
	if stdout != "" || stderr != "" {
		t.Fatal("signature verification wrote output")
	}
}
