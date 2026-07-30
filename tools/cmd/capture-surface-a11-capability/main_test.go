package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestBoundedLogWriterReportsPartialWriteAtLimit(t *testing.T) {
	path := filepath.Join(t.TempDir(), "chrome.stderr.log")
	file, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	writer := &boundedLogWriter{file: file, remaining: 4}
	if written, err := writer.Write([]byte("abc")); err != nil || written != 3 {
		t.Fatalf("first write = (%d, %v), want (3, nil)", written, err)
	}
	if written, err := writer.Write([]byte("def")); err == nil || written != 1 {
		t.Fatalf("bounded write = (%d, %v), want (1, error)", written, err)
	}
	if !writer.Exceeded() {
		t.Fatal("writer did not retain the exceeded state")
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(raw) != "abcd" {
		t.Fatalf("log = %q, want %q", raw, "abcd")
	}
}
