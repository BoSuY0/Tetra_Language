package stdlib_test

import (
	"bytes"
	"context"
	"crypto/hkdf"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/sha512"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"tetra_language/compiler"
	"tetra_language/compiler/tests/testkit"
)

func TestNativeCryptoDigests(t *testing.T) {
	path := buildCryptoFixture(t, "crypto_digests.tetra")
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, path)
	got, err := cmd.Output()
	if err != nil {
		t.Fatalf("native digest fixture: %v", err)
	}
	checkCryptoDigests(t, got)
}

func buildCryptoFixture(t *testing.T, file string) string {
	t.Helper()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("the native crypto fixture uses the Linux x86-64 ABI")
	}
	entry := testkit.RepoPath(t, "examples", "cli", "stdlib", file)
	path := filepath.Join(t.TempDir(), "crypto")
	opt := compiler.BuildOptions{Jobs: 1, ReleaseOptimize: true}
	if _, err := compiler.BuildFileWithStatsOpt(entry, path, "linux-x64", opt); err != nil {
		t.Fatal(err)
	}
	return path
}

func checkCryptoDigests(t *testing.T, got []byte) {
	t.Helper()
	check := func(name string, want []byte) {
		t.Helper()
		if len(got) < len(want) {
			t.Fatalf("%s: missing %d bytes", name, len(want)-len(got))
		}
		if !bytes.Equal(got[:len(want)], want) {
			t.Fatalf("%s: output differs from the reference", name)
		}
		got = got[len(want):]
	}
	input := make([]byte, 1024)
	for i := range input {
		input[i] = byte(i)
	}
	for _, n := range []int{0, 1, 111, 112, 127, 128, 129, 255, 256, 1024} {
		digest := sha512.Sum512(input[:n])
		check("SHA-512", digest[:])
	}
	for _, n := range []int{1024, 128} {
		digest := sha512.Sum512(input[:n])
		check("SHA-512 with split input", digest[:])
	}
	for _, vector := range []struct {
		key  []byte
		text string
	}{
		{bytes.Repeat([]byte{0x0b}, 20), "Hi There"},
		{bytes.Repeat([]byte{0xaa}, 131), "Test Using Larger Than Block-Size Key - Hash Key First"},
	} {
		mac := hmac.New(sha512.New, vector.key)
		_, _ = mac.Write([]byte(vector.text))
		check("HMAC-SHA-512", mac.Sum(nil))
	}
	secret := bytes.Repeat([]byte{0x0b}, 22)
	salt := input[:13]
	info := string(input[0xf0:0xfa])
	key, err := hkdf.Extract(sha256.New, secret, salt)
	if err != nil {
		t.Fatal(err)
	}
	check("HKDF extract", key)
	for _, vector := range []struct {
		salt []byte
		info string
		len  int
	}{{salt, info, 42}, {nil, "", 42}, {salt, info, 255 * sha256.Size}} {
		derived, err := hkdf.Key(sha256.New, secret, vector.salt, vector.info, vector.len)
		if err != nil {
			t.Fatal(err)
		}
		check("HKDF expand", derived)
	}
	if len(got) != 0 {
		t.Fatalf("fixture has %d unexpected output bytes", len(got))
	}
}
