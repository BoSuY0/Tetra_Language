package main

import (
	"bytes"
	"path/filepath"
	"testing"
)

func TestImmutableAuthorityPlanExceptionsBindExactRepositoryBytes(t *testing.T) {
	expected := map[string]string{
		v110AuthorityPlanPath: v110AuthorityPlanSHA,
		v111AuthorityPlanPath: v111AuthorityPlanSHA,
		v112AuthorityPlanPath: v112AuthorityPlanSHA,
	}
	for path, digest := range expected {
		matches := 0
		for _, exception := range digestBoundFileExceptions {
			if exception.Path != path {
				continue
			}
			matches++
			if exception.SHA256 != digest {
				t.Fatalf("%s digest = %s, want %s", path, exception.SHA256, digest)
			}
		}
		if matches != 1 {
			t.Fatalf("%s registrations = %d, want 1", path, matches)
		}
		raw := readRepositoryFile(t, path)
		dir := t.TempDir()
		writeBytes(t, dir, path, raw)
		bound, err := digestBoundWholeFile(
			filepath.Join(dir, filepath.FromSlash(path)), path,
		)
		if err != nil || !bound {
			t.Fatalf("%s did not bind exact repository bytes: %v", path, err)
		}
	}
}

func TestImmutableAuthorityPlanExceptionsRejectDigestDrift(t *testing.T) {
	for _, path := range []string{
		v110AuthorityPlanPath,
		v111AuthorityPlanPath,
		v112AuthorityPlanPath,
	} {
		raw := readRepositoryFile(t, path)
		mutated := bytes.Clone(raw)
		mutated[len(mutated)-1] ^= 1
		dir := t.TempDir()
		writeBytes(t, dir, path, mutated)
		bound, err := digestBoundWholeFile(
			filepath.Join(dir, filepath.FromSlash(path)), path,
		)
		if err != nil {
			t.Fatal(err)
		}
		if bound {
			t.Fatalf("%s digest drift retained line exception", path)
		}
	}
}
