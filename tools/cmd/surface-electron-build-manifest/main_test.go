package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"tetra_language/internal/surface2buildmanifest"
)

func TestProducerWritesCanonicalElectronManifestForRealFiles(t *testing.T) {
	root := t.TempDir()
	appRoot := filepath.Join(root, "app")
	if err := os.Mkdir(appRoot, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(appRoot, "main.js"), []byte("require('electron')\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	electron := filepath.Join(root, "electron")
	producer := filepath.Join(root, "producer")
	if err := os.WriteFile(electron, []byte("electron-runtime"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(producer, []byte("producer-runtime"), 0o700); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(root, "build-manifest.json")
	var stdout, stderr bytes.Buffer
	if code := run([]string{"--app-root", appRoot, "--electron", electron, "--electron-version", "42.1.0", "--out", out}, producer, &stdout, &stderr); code != 0 {
		t.Fatalf("producer code=%d stdout=%q stderr=%q", code, stdout.String(), stderr.String())
	}
	verified, err := surface2buildmanifest.ReadAndVerifyElectron(out, electron)
	if err != nil {
		t.Fatal(err)
	}
	if verified.Target != surface2buildmanifest.ElectronLinuxX64Target || len(verified.SourceUnits) != 1 || verified.SourceUnits[0].Module != "electron-app/main.js" {
		t.Fatalf("verified Electron manifest = %#v", verified.Manifest)
	}
}

func TestProducerRejectsIncompleteOrSymlinkedAppClosure(t *testing.T) {
	root := t.TempDir()
	appRoot := filepath.Join(root, "app")
	if err := os.Mkdir(appRoot, 0o755); err != nil {
		t.Fatal(err)
	}
	electron := filepath.Join(root, "electron")
	producer := filepath.Join(root, "producer")
	for _, path := range []string{electron, producer} {
		if err := os.WriteFile(path, []byte("binary"), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	var stdout, stderr bytes.Buffer
	if code := run([]string{"--app-root", appRoot, "--electron", electron, "--electron-version", "42.1.0", "--out", filepath.Join(root, "manifest.json")}, producer, &stdout, &stderr); code == 0 || !strings.Contains(stderr.String(), "source") {
		t.Fatalf("missing main.js code=%d stderr=%q", code, stderr.String())
	}
}

func TestProducerRejectsOutputInsideHashedAppRoot(t *testing.T) {
	root := t.TempDir()
	appRoot := filepath.Join(root, "app")
	if err := os.Mkdir(appRoot, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(appRoot, "main.js"), []byte("main"), 0o600); err != nil {
		t.Fatal(err)
	}
	electron := filepath.Join(root, "electron")
	producer := filepath.Join(root, "producer")
	for _, path := range []string{electron, producer} {
		if err := os.WriteFile(path, []byte("binary"), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	var stdout, stderr bytes.Buffer
	inside := filepath.Join(appRoot, "build-manifest.json")
	if code := run([]string{"--app-root", appRoot, "--electron", electron, "--electron-version", "42.1.0", "--out", inside}, producer, &stdout, &stderr); code == 0 || !strings.Contains(stderr.String(), "outside") {
		t.Fatalf("self-including output code=%d stderr=%q", code, stderr.String())
	}
}
