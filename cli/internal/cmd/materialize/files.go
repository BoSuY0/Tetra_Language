package materialize

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"tetra_language/compiler/ir/tsir"
)

func CacheRoot() (string, error) {
	cache, err := os.UserCacheDir()
	if err != nil {
		return "", err
	}
	return filepath.Abs(filepath.Join(cache, "tetra"))
}

func Open(path string) (*tsir.Bundle, []byte, error) {
	raw, err := readFile(path, tsir.MaxBundleSize, false)
	if err != nil {
		return nil, nil, err
	}
	b, err := tsir.Open(bytes.NewReader(raw))
	if err != nil {
		return nil, nil, err
	}
	return b, raw, nil
}

func readFile(path string, limit int, private bool) ([]byte, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || info.Size() > int64(limit) ||
		private && info.Mode().Perm()&0o077 != 0 {
		return nil, fmt.Errorf("Todex: invalid file type, size, or permissions for %q", path)
	}
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	opened, err := file.Stat()
	if err != nil || !os.SameFile(info, opened) {
		return nil, fmt.Errorf("Todex: file changed while opening %q", path)
	}
	raw, err := io.ReadAll(io.LimitReader(file, int64(limit)+1))
	if len(raw) > limit {
		return nil, fmt.Errorf("Todex: file exceeds size limit: %q", path)
	}
	return raw, err
}

func seedPath() (string, error) {
	root, err := CacheRoot()
	if err != nil {
		return "", err
	}
	return filepath.Join(root, "todex-signing.seed"), nil
}

func readKey(path string) (ed25519.PrivateKey, error) {
	seed, err := readFile(path, ed25519.SeedSize, true)
	if err != nil {
		return nil, err
	}
	if len(seed) != ed25519.SeedSize {
		return nil, fmt.Errorf("Todex: signing key must contain a raw 32-byte Ed25519 seed")
	}
	return ed25519.NewKeyFromSeed(seed), nil
}

func LocalSigner() ([sha256.Size]byte, error) {
	path, err := seedPath()
	if err != nil {
		return [sha256.Size]byte{}, err
	}
	key, err := readKey(path)
	if err != nil {
		return [sha256.Size]byte{}, err
	}
	return sha256.Sum256(key.Public().(ed25519.PublicKey)), nil
}

// SigningKey creates a local development identity only when no key was supplied.
func SigningKey(explicit string) (ed25519.PrivateKey, error) {
	if explicit != "" {
		return readKey(explicit)
	}
	path, err := seedPath()
	if err != nil {
		return nil, err
	}
	key, err := readKey(path)
	if !os.IsNotExist(err) {
		return key, err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, err
	}
	_, fresh, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return nil, err
	}
	temp, err := stageFile(path, fresh.Seed(), 0o600)
	if err != nil {
		return nil, err
	}
	defer os.Remove(temp)
	// Link does not replace a key created by another concurrent build.
	if err := os.Link(temp, path); err != nil && !os.IsExist(err) {
		return nil, err
	}
	return readKey(path)
}

func AtomicWrite(path string, raw []byte, perm os.FileMode) error {
	temp, err := stageFile(path, raw, perm)
	if err != nil {
		return err
	}
	defer os.Remove(temp)
	return os.Rename(temp, path)
}

func stageFile(path string, raw []byte, perm os.FileMode) (string, error) {
	f, err := os.CreateTemp(filepath.Dir(path), ".todex-write-")
	if err != nil {
		return "", err
	}
	name := f.Name()
	if err = f.Chmod(perm); err == nil {
		_, err = f.Write(raw)
	}
	if err == nil {
		err = f.Sync()
	}
	closeErr := f.Close()
	if err == nil {
		err = closeErr
	}
	if err != nil {
		os.Remove(name)
		return "", err
	}
	return name, nil
}

func DistinctOutput(input, output string) error {
	a, err := filepath.Abs(input)
	if err != nil {
		return err
	}
	b, err := filepath.Abs(output)
	if err != nil {
		return err
	}
	if a != b {
		ai, ae := os.Stat(a)
		bi, be := os.Stat(b)
		if ae != nil || be != nil || !os.SameFile(ai, bi) {
			return nil
		}
	}
	return fmt.Errorf("Todex: output must differ from input %q", input)
}
