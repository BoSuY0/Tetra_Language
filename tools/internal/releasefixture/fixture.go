// Package releasefixture reads frozen test inputs removed during the v1 migration.
package releasefixture

import (
	"archive/zip"
	"bytes"
	_ "embed"
	"io/fs"
	"testing"
)

// These are unmodified docs/contracts/release files from 711bae935.
// Preserve their original bytes: the contracts authenticate content hashes.
//
//go:embed testdata/contracts.zip
var contracts []byte

func Read(name string) ([]byte, error) {
	archive, err := zip.NewReader(bytes.NewReader(contracts), int64(len(contracts)))
	if err != nil {
		return nil, err
	}
	return fs.ReadFile(archive, name)
}

func MustRead(t testing.TB, name string) []byte {
	t.Helper()
	raw, err := Read(name)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}
