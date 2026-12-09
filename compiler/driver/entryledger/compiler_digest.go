package entryledger

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"runtime"
	"sync"
)

var compilerIdentity struct {
	sync.Once
	digest string
	err    error
}

// CompilerDigest identifies the executable containing the running compiler.
// On Linux the procfs link names the running inode even if its path was replaced.
// If that identity is unavailable, a process-unique key prevents cross-process reuse.
func CompilerDigest() (string, error) {
	compilerIdentity.Do(func() {
		if runtime.GOOS == "linux" {
			compilerIdentity.digest, compilerIdentity.err = digestFile("/proc/self/exe")
			if compilerIdentity.err == nil {
				return
			}
		}
		var nonce [32]byte
		if _, err := rand.Read(nonce[:]); err != nil {
			compilerIdentity.err = fmt.Errorf("create private compiler cache identity: %w", err)
			return
		}
		compilerIdentity.digest = "process-" + hex.EncodeToString(nonce[:])
		compilerIdentity.err = nil
	})
	return compilerIdentity.digest, compilerIdentity.err
}

func digestFile(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", fmt.Errorf("open compiler executable: %w", err)
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", fmt.Errorf("hash compiler executable: %w", err)
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}
