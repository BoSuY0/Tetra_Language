package surface2buildmanifest

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestElectronManifestUsesDedicatedTrustedProducerContract(t *testing.T) {
	dir := t.TempDir()
	entry := filepath.Join(dir, "main.js")
	electron := filepath.Join(dir, "electron")
	producer := filepath.Join(dir, "tetra-electron-producer")
	for path, contents := range map[string]string{
		entry:    "require('electron')\n",
		electron: "real-electron-runtime",
		producer: "trusted-producer",
	} {
		mode := os.FileMode(0o600)
		if path != entry {
			mode = 0o700
		}
		if err := os.WriteFile(path, []byte(contents), mode); err != nil {
			t.Fatal(err)
		}
	}
	entrySHA, err := fileSHA256(entry)
	if err != nil {
		t.Fatal(err)
	}
	units := []SourceUnit{{Module: "electron-app/main.js", SHA256: entrySHA}}
	closureSHA, err := SourceClosureSHA256(units)
	if err != nil {
		t.Fatal(err)
	}
	manifest, err := CreateElectron(entry, electron, "42.1.0", Provenance{
		CompilerVersion:     ElectronProducerVersionV1,
		CompilerPath:        producer,
		SourceClosureSHA256: closureSHA,
		SourceUnits:         units,
		VCS:                 VCSIdentity{Kind: "none"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := ValidateElectron(manifest); err != nil {
		t.Fatal(err)
	}
	if manifest.Target != ElectronLinuxX64Target || manifest.CompilerVersion != ElectronProducerVersionV1+" electron/42.1.0" || !manifest.ReleaseOptimize {
		t.Fatalf("Electron manifest identity = %#v", manifest)
	}

	generic := manifest
	generic.CompilerVersion = "test-compiler"
	if err := Validate(generic); err != nil {
		t.Fatalf("generic schema unexpectedly rejected diagnostic fixture: %v", err)
	}
	if err := ValidateElectron(generic); err == nil || !strings.Contains(err.Error(), "producer") {
		t.Fatalf("generic manifest entered Electron evidence: %v", err)
	}

	wrongSource := manifest
	wrongSource.SourceUnits = []SourceUnit{{Module: "main.js", SHA256: entrySHA}}
	wrongSource.SourceClosureSHA256, _ = SourceClosureSHA256(wrongSource.SourceUnits)
	if err := ValidateElectron(wrongSource); err == nil || !strings.Contains(err.Error(), "source") {
		t.Fatalf("unscoped Electron source closure was accepted: %v", err)
	}
}

func TestCollectElectronSourceUnitsBindsBoundedRegularAppTree(t *testing.T) {
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, "ui"), 0o755); err != nil {
		t.Fatal(err)
	}
	for name, contents := range map[string]string{
		"main.js":        "main-v1",
		"package.json":   `{"main":"main.js"}`,
		"ui/renderer.js": "render-v1",
	} {
		if err := os.WriteFile(filepath.Join(root, filepath.FromSlash(name)), []byte(contents), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	units, closureSHA, err := CollectElectronSourceUnits(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(units) != 3 || units[0].Module != "electron-app/main.js" || units[1].Module != "electron-app/package.json" || units[2].Module != "electron-app/ui/renderer.js" || !validSHA256(closureSHA) {
		t.Fatalf("Electron source closure = %#v sha=%q", units, closureSHA)
	}
	if err := os.WriteFile(filepath.Join(root, "ui", "renderer.js"), []byte("render-v2"), 0o600); err != nil {
		t.Fatal(err)
	}
	_, changedSHA, err := CollectElectronSourceUnits(root)
	if err != nil {
		t.Fatal(err)
	}
	if changedSHA == closureSHA {
		t.Fatal("Electron source mutation did not change closure identity")
	}
	if err := os.Symlink("main.js", filepath.Join(root, "alias.js")); err != nil {
		t.Fatal(err)
	}
	if _, _, err := CollectElectronSourceUnits(root); err == nil || !strings.Contains(err.Error(), "symlink") {
		t.Fatalf("symlinked Electron app input was accepted: %v", err)
	}
}
