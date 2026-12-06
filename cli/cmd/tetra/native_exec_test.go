package main

import (
	"bytes"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

func TestExecProgramRetriesTransientTextFileBusy(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("Linux executable writer exclusion")
	}
	path := filepath.Join(t.TempDir(), "program")
	if err := os.WriteFile(path, []byte("#!/bin/sh\nexit 42\n"), 0700); err != nil {
		t.Fatal(err)
	}
	writer, err := os.OpenFile(path, os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	closed := make(chan error, 1)
	time.AfterFunc(25*time.Millisecond, func() { closed <- writer.Close() })
	var stdout, stderr bytes.Buffer
	got := execProgram(path, &stdout, &stderr)
	if err := <-closed; err != nil {
		t.Fatal(err)
	}
	if got != 42 || stderr.Len() != 0 {
		t.Fatalf("exit = %d, stderr = %q; want the program's exit code 42", got, stderr.String())
	}
}
