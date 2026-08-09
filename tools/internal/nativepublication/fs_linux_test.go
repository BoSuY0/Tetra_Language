//go:build linux && amd64

package nativepublication

import (
	"errors"
	"os"
	"syscall"
	"testing"
)

func TestUnnamedInstallIsNoReplaceAndByteExact(t *testing.T) {
	rootPath := t.TempDir()
	root, err := os.Open(rootPath)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	if err := ProbeUnnamedInstall(int(root.Fd())); err != nil {
		t.Fatal(err)
	}
	raw := []byte(`{"value":"first"}`)
	result, err := InstallImmutable(int(root.Fd()), "object.v2.json", raw, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	if result != InstallCreated {
		t.Fatalf("first install result: %s", result)
	}
	result, err = InstallImmutable(int(root.Fd()), "object.v2.json", raw, 0o600)
	if err != nil || result != InstallEqual {
		t.Fatalf("equal replay result=%s err=%v", result, err)
	}
	if _, err := InstallImmutable(
		int(root.Fd()), "object.v2.json", []byte(`{"value":"different"}`), 0o600,
	); !errors.Is(err, ErrImmutableConflict) {
		t.Fatalf("unequal conflict: %v", err)
	}
	entries, err := os.ReadDir(rootPath)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Name() != "object.v2.json" {
		t.Fatalf("named temporary residue: %v", entries)
	}
}

func TestOpenLayoutCreatesOnlyOwnedDescriptorRoots(t *testing.T) {
	base := t.TempDir()
	publicationPath := base + "/publication"
	stagingPath := base + "/staging"
	if err := os.Mkdir(publicationPath, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(stagingPath, 0o700); err != nil {
		t.Fatal(err)
	}
	publication, err := os.Open(publicationPath)
	if err != nil {
		t.Fatal(err)
	}
	defer publication.Close()
	staging, err := os.Open(stagingPath)
	if err != nil {
		t.Fatal(err)
	}
	defer staging.Close()
	layout, err := OpenLayout(int(publication.Fd()), int(staging.Fd()))
	if err != nil {
		t.Fatal(err)
	}
	defer layout.Close()
	for _, fd := range []int{
		layout.PublicationMetaFD, layout.AttemptIndexFD, layout.ReceiptsFD,
		layout.StagingMetaFD, layout.AttemptsFD, layout.ArchiveFD,
	} {
		var stat syscall.Stat_t
		if err := syscall.Fstat(fd, &stat); err != nil || stat.Mode&syscall.S_IFMT != syscall.S_IFDIR {
			t.Fatalf("layout fd %d is not a directory: %v", fd, err)
		}
	}
}
