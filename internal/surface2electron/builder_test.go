package surface2electron

import (
	"archive/zip"
	"os"
	"path/filepath"
	"testing"
)

func TestBuildPackageExtractsRuntimeAndBindsExactAppFontTree(t *testing.T) {
	root := t.TempDir()
	archive := filepath.Join(root, "electron.zip")
	writeElectronArchiveFixture(t, archive)
	appRoot := filepath.Join(root, "app")
	if err := os.Mkdir(appRoot, 0o755); err != nil {
		t.Fatal(err)
	}
	for name, contents := range map[string]string{
		"main.js":      "main",
		"index.html":   "html",
		"styles.css":   "css",
		"package.json": "package",
	} {
		if err := os.WriteFile(filepath.Join(appRoot, name), []byte(contents), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	font := filepath.Join(root, "NotoSans-UI.ttf")
	if err := os.WriteFile(font, []byte("pinned-font"), 0o600); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(root, "package")
	result, err := BuildPackage(PackageSpec{Archive: archive, AppRoot: appRoot, Font: font, OutputDir: out})
	if err != nil {
		t.Fatal(err)
	}
	if result.Executable != filepath.Join(out, "electron") || result.AppRoot != filepath.Join(out, "resources", "app") || result.FileCount != 10 || result.Bytes == 0 {
		t.Fatalf("package result = %#v", result)
	}
	for path, want := range map[string]string{
		filepath.Join(out, "electron"):                            "runtime",
		filepath.Join(out, "resources", "app", "main.js"):         "main",
		filepath.Join(out, "resources", "app", "styles.css"):      "css",
		filepath.Join(out, "resources", "app", "NotoSans-UI.ttf"): "pinned-font",
	} {
		raw, err := os.ReadFile(path)
		if err != nil || string(raw) != want {
			t.Fatalf("%s = %q, %v", path, raw, err)
		}
	}
	if info, err := os.Stat(result.Executable); err != nil || info.Mode()&0o111 == 0 {
		t.Fatalf("runtime executable mode = %v, %v", info, err)
	}
	if _, err := BuildPackage(PackageSpec{Archive: archive, AppRoot: appRoot, Font: font, OutputDir: out}); err == nil {
		t.Fatal("existing package output was overwritten")
	}
}

func writeElectronArchiveFixture(t *testing.T, path string) {
	t.Helper()
	file, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	archive := zip.NewWriter(file)
	for name, contents := range map[string]string{
		"electron":                   "runtime",
		"LICENSE":                    "license",
		"version":                    "42.1.0",
		"icudtl.dat":                 "icu",
		"resources/default_app.asar": "default",
	} {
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
}

func TestBuildPackageRejectsArchiveTraversalBeforeOutput(t *testing.T) {
	root := t.TempDir()
	archivePath := filepath.Join(root, "bad.zip")
	file, err := os.Create(archivePath)
	if err != nil {
		t.Fatal(err)
	}
	archive := zip.NewWriter(file)
	entry, err := archive.Create("../escape")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := entry.Write([]byte("escape")); err != nil {
		t.Fatal(err)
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
	font := filepath.Join(root, "font")
	if err := os.WriteFile(font, []byte("font"), 0o600); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(root, "package")
	if _, err := BuildPackage(PackageSpec{Archive: archivePath, AppRoot: appRoot, Font: font, OutputDir: out}); err == nil {
		t.Fatal("archive traversal was accepted")
	}
	if _, err := os.Lstat(filepath.Join(root, "escape")); !os.IsNotExist(err) {
		t.Fatalf("archive traversal escaped output: %v", err)
	}
	if _, err := os.Lstat(out); !os.IsNotExist(err) {
		t.Fatalf("rejected archive published output: %v", err)
	}
}
