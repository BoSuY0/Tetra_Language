package stdlib_test

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"tetra_language/compiler"
	"tetra_language/compiler/internal/testkit"
)

func TestNativeChaCha20Poly1305(t *testing.T) {
	path := buildAEADFixture(t)
	t.Run("RFC8439", func(t *testing.T) {
		// RFC 8439 section 2.8.2.
		key := pattern(32, 1, 0x80)
		nonce := decodeHex(t, "070000004041424344454647")
		aad := decodeHex(t, "50515253c0c1c2c3c4c5c6c7")
		msg := decodeHex(t, "4c616469657320616e642047656e746c"+
			"656d656e206f662074686520636c617373206f66202739393a20496620492063"+
			"6f756c64206f6666657220796f75206f6e6c79206f6e652074697020666f7220"+
			"746865206675747572652c2073756e73637265656e20776f756c642062652069742e")
		want := decodeHex(t, "d31a8d34648e60db7b86afbc53ef7ec2"+
			"a4aded51296e08fea9e2b5a736ee62d63dbea45e8ca9671282fafb69da92728b"+
			"1a71de0a9e060b2905d6a5b67ecd3b3692ddbd7f2d778b8c9803aee328091b58"+
			"fab324e4fad675945585808b4831d7bc3ff4def08e4b7a9de576d26586cec64b6116"+
			"1ae10b594f09e26a7e902ecbd0600691")
		if got := sealNative(t, path, 'c', key, nonce, aad, msg); !bytes.Equal(got, want) {
			t.Fatalf("ciphertext and tag differ from RFC 8439")
		}
	})

	// Additional ciphertext-and-tag digests checked with OpenSSL via Python cryptography.
	for _, vector := range []struct {
		aad, msg int
		digest   string
	}{
		{0, 0, "77bc38e8d77d3103f1825e612495d4e5a43990919fa020c5fa02eebc79325e05"},
		{0, 1, "2a199e29759793ad736dc416948a782fd99a20c0cddde3bdcca9a5457fd9197c"},
		{16, 16, "bb52b286449cdbc98229a175fd75b21726bf00d1df1a047f6e13669a86dc6268"},
		{1, 17, "c045e5d9b8284e77ff2eb6ac82d467014f59e19328470407b68499242b476be4"},
		{15, 64, "90592b01a6e960f5f1a42b707f40c86aa40ea6c7952f2393ce23b0b27a1cf94f"},
		{33, 65, "f71ee2c1923ccf9b261ce617997ee999295408f5efe7c7ce96c41e1ff6633df7"},
		{257, 256, "eb271a30bcec9d68f76239c1063bfbe79a7ad936f2ae57913ee604aeed184a25"},
		{256, 2049, "a0b75b83b57bf529bd460cca2710a262019793461f5870a8c703924c028d890f"},
	} {
		name := fmt.Sprintf("AAD%d_Message%d", vector.aad, vector.msg)
		t.Run(name, func(t *testing.T) {
			sealed := sealNative(t, path, 'c', pattern(32, 9, 3), pattern(12, 17, 7),
				pattern(vector.aad, 13, 5), pattern(vector.msg, 29, 19))
			sum := sha256.Sum256(sealed)
			if hex.EncodeToString(sum[:]) != vector.digest {
				t.Fatal("ciphertext and tag differ from the independent reference")
			}
		})
	}
}

func TestNativeAES256GCM(t *testing.T) {
	path := buildAEADFixture(t)
	t.Run("ZeroKeyAndBlock", func(t *testing.T) {
		want := decodeHex(t, "cea7403d4d606b6e074ec5d3baf39d18d0d1c8a799996bf0265b98b5d48ab919")
		zero := sealNative(t, path, 'a', make([]byte, 32), make([]byte, 12), nil, make([]byte, 16))
		if !bytes.Equal(zero, want) {
			t.Fatal("AES-256-GCM all-zero vector did not match")
		}
	})
	for _, sizes := range [][2]int{{0, 0}, {0, 1}, {16, 16}, {1, 17}, {15, 64}, {33, 65},
		{257, 256}, {256, 2049}} {
		name := fmt.Sprintf("AAD%d_Message%d", sizes[0], sizes[1])
		t.Run(name, func(t *testing.T) {
			key, nonce := pattern(32, 9, 3), pattern(12, 17, 7)
			aad, msg := pattern(sizes[0], 13, 5), pattern(sizes[1], 29, 19)
			block, err := aes.NewCipher(key)
			if err != nil {
				t.Fatal(err)
			}
			gcm, err := cipher.NewGCM(block)
			if err != nil {
				t.Fatal(err)
			}
			want := gcm.Seal(nil, nonce, msg, aad)
			if got := sealNative(t, path, 'a', key, nonce, aad, msg); !bytes.Equal(got, want) {
				t.Fatal("AES-256-GCM ciphertext and tag differ from the reference")
			}
		})
	}
}

func buildAEADFixture(t *testing.T) string {
	t.Helper()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("the native crypto fixture uses the Linux x86-64 ABI")
	}
	entry := testkit.RepoPath(t, "examples", "stdlib", "authenticated_encryption.tetra")
	path := filepath.Join(t.TempDir(), "aead")
	opt := compiler.BuildOptions{Jobs: 1, ReleaseOptimize: true}
	if _, err := compiler.BuildFileWithStatsOpt(entry, path, "linux-x64", opt); err != nil {
		t.Fatal(err)
	}
	return path
}

func pattern(length, scale, bias int) []byte {
	data := make([]byte, length)
	for i := range data {
		data[i] = byte(i*scale + bias)
	}
	return data
}

func decodeHex(t *testing.T, text string) []byte {
	t.Helper()
	decoded, err := hex.DecodeString(text)
	if err != nil {
		t.Fatal(err)
	}
	return decoded
}

func sealNative(t *testing.T, path string, mode byte, key, nonce, aad, message []byte) []byte {
	t.Helper()
	frame := make([]byte, 0, 49+len(aad)+len(message))
	frame = append(frame, key...)
	frame = append(frame, nonce...)
	frame = binary.BigEndian.AppendUint16(frame, uint16(len(aad)))
	frame = binary.BigEndian.AppendUint16(frame, uint16(len(message)))
	frame = append(frame, mode)
	frame = append(frame, aad...)
	frame = append(frame, message...)
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, path)
	cmd.Stdin = bytes.NewReader(frame)
	got, err := cmd.Output()
	if err != nil {
		t.Fatalf("native authenticated encryption fixture: %v", err)
	}
	if len(got) != len(message)+16 {
		t.Fatalf("sealed result has %d bytes, want %d", len(got), len(message)+16)
	}
	return got
}
