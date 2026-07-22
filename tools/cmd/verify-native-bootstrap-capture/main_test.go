package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestParseOptionsRequiresExactV11FDProfile(t *testing.T) {
	options, err := parseOptions([]string{
		"--intel-receipt-fd=3", "--amd-receipt-fd=4", "--recipe-fd=5",
		"--intel-cas-root-fd=6", "--amd-cas-root-fd=7", "--source-lock-fd=8",
		"--authentication-matrix-fd=9", "--trusted-root-fd=10", "--receipt-fd=11",
	})
	if err != nil {
		t.Fatal(err)
	}
	if options.intelReceiptFD != 3 || options.receiptFD != 11 {
		t.Fatalf("unexpected options: %#v", options)
	}
	if _, err := parseOptions([]string{"--source-lock=/tmp/lock.json"}); err == nil {
		t.Fatal("legacy path profile accepted")
	}
}

func TestDescriptorAccessModesFailClosed(t *testing.T) {
	directory := t.TempDir()
	readDirectory, err := os.Open(directory)
	if err != nil {
		t.Fatal(err)
	}
	defer readDirectory.Close()
	if err := requireDirectory(int(readDirectory.Fd())); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(directory, "output")
	readWrite, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR|os.O_EXCL, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	if err := requireEmptyRegular(int(readWrite.Fd())); err == nil {
		t.Fatal("read-write output descriptor accepted")
	}
	_ = readWrite.Close()
	writeOnly, err := os.OpenFile(path, os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer writeOnly.Close()
	if err := requireEmptyRegular(int(writeOnly.Fd())); err != nil {
		t.Fatal(err)
	}
}
