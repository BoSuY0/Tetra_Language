package main

import (
	"bytes"
	"crypto/sha256"
	"os"
	"path/filepath"
	"testing"

	"tetra_language/compiler/runtimeobjecttrustgen"
)

func TestSourceProjectionV3PreservesAllOtherSourceBytes(t *testing.T) {
	root, err := filepath.Abs("../../..")
	if err != nil {
		t.Fatal(err)
	}
	for _, source := range []string{"generated_linux_x64_v1.go", "generated_denials_v1.go"} {
		t.Run(source, func(t *testing.T) {
			identity := "repo/compiler/internal/runtimeobjecttrust/" + source
			raw, err := os.ReadFile(filepath.Join(root, identity[5:]))
			if err != nil {
				t.Fatal(err)
			}
			projected, err := runtimeobjecttrustgen.ProjectRTMV1GeneratedSourceV3(identity, raw)
			if err != nil {
				t.Fatal(err)
			}
			path := filepath.Join(t.TempDir(), source)
			if err := os.WriteFile(path, raw, 0600); err != nil {
				t.Fatal(err)
			}
			record := sourceInputV2{Path: identity,
				Kind: runtimeobjecttrustgen.RTMV1ProjectionKindV3, Bytes: uint64(len(raw))}
			got, count, err := readSourceSHAFileV3(record, path)
			if err != nil || count != int64(len(raw)) || got != sha256.Sum256(projected) {
				t.Fatalf("unchanged projection: count=%d err=%v", count, err)
			}
			mutated := bytes.Clone(raw)
			mutated[3] ^= 1
			if err := os.WriteFile(path, mutated, 0600); err != nil {
				t.Fatal(err)
			}
			changed, _, err := readSourceSHAFileV3(record, path)
			if err == nil && changed == got {
				t.Fatal("unmasked one-byte substitution retained the accepted source digest")
			}
			record.Kind = 1
			if _, _, err := readSourceSHAFileV3(record, path); err == nil {
				t.Fatal("generated projection identity accepted the raw source kind")
			}
			record.Path = "repo/compiler/internal/runtimeobjecttrust/unlisted_generated.go"
			record.Kind = runtimeobjecttrustgen.RTMV1ProjectionKindV3
			if _, _, err := readSourceSHAFileV3(record, path); err == nil {
				t.Fatal("unlisted source accepted the projection kind")
			}
		})
	}
}

func TestSourceProjectionV3KeepsOrdinarySourceDigest(t *testing.T) {
	const contents = "ordinary source\n"
	path := filepath.Join(t.TempDir(), "ordinary.go")
	if err := os.WriteFile(path, []byte(contents), 0600); err != nil {
		t.Fatal(err)
	}
	record := sourceInputV2{Path: "repo/ordinary.go", Kind: 1}
	got, count, err := readSourceSHAFileV3(record, path)
	if err != nil || count != int64(len(contents)) || got != sha256.Sum256([]byte(contents)) {
		t.Fatalf("ordinary whole-file digest changed: count=%d err=%v", count, err)
	}
}

func TestSourceProjectionV3RetainsRegularFileAndByteCountGuards(t *testing.T) {
	root, err := filepath.Abs("../../..")
	if err != nil {
		t.Fatal(err)
	}
	const identity = "repo/compiler/internal/runtimeobjecttrust/generated_denials_v1.go"
	raw, err := os.ReadFile(filepath.Join(root, identity[5:]))
	if err != nil {
		t.Fatal(err)
	}
	for _, fixture := range []string{"symlink", "directory", "wrong-byte-count"} {
		t.Run(fixture, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "generated.go")
			record := sourceInputV2{Path: identity,
				Kind: runtimeobjecttrustgen.RTMV1ProjectionKindV3, Bytes: uint64(len(raw))}
			if err := os.WriteFile(path, raw, 0600); err != nil {
				t.Fatal(err)
			}
			if _, _, err := readSourceSHAFileV3(record, path); err != nil {
				t.Fatalf("unchanged fixture refused before mutation: %v", err)
			}
			switch fixture {
			case "symlink":
				target := path + ".target"
				if err := os.WriteFile(target, raw, 0600); err != nil {
					t.Fatal(err)
				}
				if err := os.Remove(path); err != nil {
					t.Fatal(err)
				}
				if err := os.Symlink(target, path); err != nil {
					t.Fatal(err)
				}
			case "directory":
				if err := os.Remove(path); err != nil {
					t.Fatal(err)
				}
				if err := os.Mkdir(path, 0700); err != nil {
					t.Fatal(err)
				}
			case "wrong-byte-count":
				record.Bytes++
			}
			if _, _, err := readSourceSHAFileV3(record, path); err == nil {
				t.Fatal("the projection reader accepted a refused source shape")
			}
		})
	}
}
