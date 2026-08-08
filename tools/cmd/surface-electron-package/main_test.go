package main

import (
	"archive/zip"
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestPackageCLIWritesAtomicElectronTree(t *testing.T) {
	root := t.TempDir()
	archivePath := filepath.Join(root, "electron.zip")
	file, err := os.Create(archivePath)
	if err != nil {
		t.Fatal(err)
	}
	archive := zip.NewWriter(file)
	for name, contents := range map[string]string{"electron": "runtime", "LICENSE": "license", "version": "42.1.0", "icudtl.dat": "icu", "resources/default_app.asar": "default"} {
		header := &zip.FileHeader{Name: name, Method: zip.Store}
		if name == "electron" {
			header.SetMode(0o755)
		} else {
			header.SetMode(0o644)
		}
		entry, err := archive.CreateHeader(header)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := entry.Write([]byte(contents)); err != nil {
			t.Fatal(err)
		}
	}
	if err := archive.Close(); err != nil {
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
	appRoot := filepath.Join(root, "app")
	if err := os.Mkdir(appRoot, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"main.js", "index.html", "styles.css", "package.json"} {
		if err := os.WriteFile(filepath.Join(appRoot, name), []byte(name), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	font := filepath.Join(root, "font.ttf")
	if err := os.WriteFile(font, []byte("font"), 0o600); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(root, "package")
	var stdout, stderr bytes.Buffer
	code := run([]string{"--archive", archivePath, "--app-root", appRoot, "--font", font, "--out", out}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("package code=%d stdout=%q stderr=%q", code, stdout.String(), stderr.String())
	}
	if _, err := os.Stat(filepath.Join(out, "electron")); err != nil {
		t.Fatal(err)
	}
}
