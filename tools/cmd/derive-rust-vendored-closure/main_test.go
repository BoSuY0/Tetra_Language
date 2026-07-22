package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestCommandFailureLeavesClosureEmpty(t *testing.T) {
	root, err := os.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	manifest := writeTestFD(t, []byte(`{}`))
	closure := writeTestFD(t, nil)
	receipt := writeTestFD(t, nil)
	command := exec.Command(os.Args[0], "-test.run=TestVendoredClosureHelper", "--",
		"--source-tree-fd=3", "--tree-manifest-fd=4", "--cargo-lock-path=Cargo.lock",
		"--vendor-root=vendor", "--closure-fd=5", "--receipt-fd=6")
	command.Env = append(os.Environ(), "TETRA_VENDOR_CLOSURE_HELPER=1")
	command.ExtraFiles = []*os.File{root, manifest, closure, receipt}
	if output, err := command.CombinedOutput(); err == nil {
		t.Fatalf("invalid manifest accepted: %s", output)
	}
	if raw := readTestFD(t, closure); len(raw) != 0 {
		t.Fatalf("failure published %d closure bytes", len(raw))
	}
	var failure map[string]any
	if err := json.Unmarshal(readTestFD(t, receipt), &failure); err != nil {
		t.Fatal(err)
	}
	if failure["decision_id"] != decisionID || failure["command_row_id"] != commandRowID ||
		failure["failure_class"] != "RUST_VENDOR_CLOSURE_MISMATCH" || failure["publication_state"] != "NO_PUBLICATION" {
		t.Fatalf("unexpected failure receipt: %#v", failure)
	}
	if failure["receipt_id"] != objectID("tetra.release.failure-receipt.v1", failure, "receipt_id") {
		t.Fatal("failure receipt identity mismatch")
	}
}

func TestVendoredClosureHelper(t *testing.T) {
	if os.Getenv("TETRA_VENDOR_CLOSURE_HELPER") != "1" {
		return
	}
	separator := 0
	for separator < len(os.Args) && os.Args[separator] != "--" {
		separator++
	}
	if separator == len(os.Args) {
		os.Exit(2)
	}
	if err := run(os.Args[separator+1:]); err != nil {
		os.Exit(1)
	}
	os.Exit(0)
}

func TestBuildVendoredClosureExactFixture(t *testing.T) {
	root, manifest := vendorFixture(t, false)
	rootFD, err := os.Open(root)
	if err != nil {
		t.Fatal(err)
	}
	defer rootFD.Close()
	lock := []byte("version = 4\n\n[[package]]\nname = \"demo\"\nversion = \"1.2.3\"\n" +
		"source = \"registry+https://example.invalid\"\nchecksum = \"" + strings.Repeat("a", 64) +
		"\"\ndependencies = [\n \"dep 1.0.0\",\n]\n")
	raw, err := buildVendoredClosure(int(rootFD.Fd()), manifest, lock, "vendor", closureCounts{
		packages: 1, buildScripts: 1, checksums: 3, patches: 0, forbiddenLookups: 5,
	})
	if err != nil {
		t.Fatal(err)
	}
	var closure map[string]any
	if err := json.Unmarshal(raw, &closure); err != nil {
		t.Fatal(err)
	}
	if closure["package_count"] != float64(1) || closure["build_script_count"] != float64(1) || closure["checksum_count"] != float64(3) {
		t.Fatalf("unexpected counters: %#v", closure)
	}
	packages := closure["packages"].([]any)
	pkg := packages[0].(map[string]any)
	if pkg["name"] != "demo" || pkg["version"] != "1.2.3" || pkg["dependency_count"] != float64(1) {
		t.Fatalf("unexpected package: %#v", pkg)
	}
	if got := pkg["dependencies"].([]any)[0]; got != "dep 1.0.0" {
		t.Fatalf("dependency = %v", got)
	}
	build := closure["build_scripts"].([]any)[0].(map[string]any)
	if build["path"] != "build.rs" || len(build["declared_inputs"].([]any)) != 0 || len(build["declared_outputs"].([]any)) != 0 {
		t.Fatalf("unexpected build row: %#v", build)
	}
	for index, row := range closure["checksums"].([]any) {
		value := row.(map[string]any)
		if value["ordinal"] != float64(index) || value["sha256"] != value["cargo_checksum"] {
			t.Fatalf("checksum row %d: %#v", index, value)
		}
	}
	lookups := closure["forbidden_lookups"].([]any)
	wantTokens := []string{".cargo/config.toml", "CARGO_HOME", "git+", "https://", "registry+"}
	for index, token := range wantTokens {
		if lookups[index].(map[string]any)["token"] != token {
			t.Fatalf("lookup %d = %#v", index, lookups[index])
		}
	}
	if closure["closure_id"] != objectID("tetra.release.rust-vendored-closure.v1", closure, "closure_id") {
		t.Fatal("closure identity mismatch")
	}
}

func TestVendoredClosureRejectsMutatedAndUnlistedFiles(t *testing.T) {
	for _, unlisted := range []bool{false, true} {
		t.Run(map[bool]string{false: "digest", true: "unlisted"}[unlisted], func(t *testing.T) {
			root, manifest := vendorFixture(t, unlisted)
			if !unlisted {
				if err := os.WriteFile(filepath.Join(root, "vendor/demo-1.2.3/src/lib.rs"), []byte("mutated\n"), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			rootFD, err := os.Open(root)
			if err != nil {
				t.Fatal(err)
			}
			defer rootFD.Close()
			_, err = buildVendoredClosure(int(rootFD.Fd()), manifest, []byte("version = 4\n"), "vendor", closureCounts{
				packages: 1, buildScripts: 1, checksums: 3, patches: 0, forbiddenLookups: 5,
			})
			if err == nil {
				t.Fatal("invalid vendor tree accepted")
			}
		})
	}
}

func TestVendoredClosureRejectsNoncanonicalChecksumAndSymlink(t *testing.T) {
	t.Run("noncanonical", func(t *testing.T) {
		root, manifest := vendorFixture(t, false)
		path := filepath.Join(root, "vendor/demo-1.2.3/.cargo-checksum.json")
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		pretty := []byte(strings.ReplaceAll(string(raw), ",", ", "))
		if err := os.WriteFile(path, pretty, 0o644); err != nil {
			t.Fatal(err)
		}
		entry := manifest.rows["vendor/demo-1.2.3/.cargo-checksum.json"]
		entry.bytes = int64(len(pretty))
		entry.sha256 = sha256Hex(pretty)
		manifest.rows["vendor/demo-1.2.3/.cargo-checksum.json"] = entry
		rootFD, _ := os.Open(root)
		defer rootFD.Close()
		if _, err := buildVendoredClosure(int(rootFD.Fd()), manifest, []byte("version = 4\n"), "vendor", closureCounts{packages: 1, buildScripts: 1, checksums: 3, forbiddenLookups: 5}); err == nil {
			t.Fatal("noncanonical checksum document accepted")
		}
	})
	t.Run("symlink", func(t *testing.T) {
		root, manifest := vendorFixture(t, false)
		link := filepath.Join(root, "vendor/demo-1.2.3/link")
		if err := os.Symlink("src/lib.rs", link); err != nil {
			t.Fatal(err)
		}
		manifest.rows["vendor/demo-1.2.3/link"] = manifestEntry{path: "vendor/demo-1.2.3/link", kind: "SYMLINK", mode: 0o777}
		rootFD, _ := os.Open(root)
		defer rootFD.Close()
		if _, err := buildVendoredClosure(int(rootFD.Fd()), manifest, []byte("version = 4\n"), "vendor", closureCounts{packages: 1, buildScripts: 1, checksums: 3, forbiddenLookups: 5}); err == nil {
			t.Fatal("vendor symlink accepted")
		}
	})
}

func TestParseCargoLockRejectsDuplicatePackageIdentity(t *testing.T) {
	raw := []byte("version = 4\n[[package]]\nname=\"a\"\nversion=\"1.0.0\"\n[[package]]\nname=\"a\"\nversion=\"1.0.0\"\n")
	if _, err := parseCargoLock(raw); err == nil {
		t.Fatal("duplicate package identity accepted")
	}
}

func TestCargoLockSelectsRegistryRowByPackageChecksum(t *testing.T) {
	raw := []byte("version = 4\n[[package]]\nname=\"rustc_tools_util\"\nversion=\"0.4.2\"\n" +
		"[[package]]\nname=\"rustc_tools_util\"\nversion=\"0.4.2\"\nsource=\"registry+https://example.invalid\"\n" +
		"checksum=\"" + strings.Repeat("a", 64) + "\"\ndependencies=[\"registry-dependency\"]\n")
	rows, err := parseCargoLock(raw)
	if err != nil {
		t.Fatal(err)
	}
	dependencies, err := selectedDependencies(rows["rustc_tools_util\x000.4.2"], strings.Repeat("a", 64))
	if err != nil {
		t.Fatal(err)
	}
	if len(dependencies) != 1 || dependencies[0] != "registry-dependency" {
		t.Fatalf("selected dependencies = %#v", dependencies)
	}
}

func TestCargoTomlIdentityIgnoresMultilinePackageFields(t *testing.T) {
	raw := []byte("[package]\nexclude = [\n \"/benches/*\",\n \"/fixtures/*\",\n]\nname = \"addr2line\"\nversion = \"0.21.0\"\n")
	name, version, err := parseCargoToml(raw)
	if err != nil {
		t.Fatal(err)
	}
	if name != "addr2line" || version != "0.21.0" {
		t.Fatalf("identity = %s %s", name, version)
	}
}

func TestChecksumDocumentAllowsOneCanonicalLocalNullPackage(t *testing.T) {
	raw := []byte(`{"files":{"src/lib.rs":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"},"package":null}`)
	value, err := parseChecksumDocument(raw)
	if err != nil {
		t.Fatal(err)
	}
	if value.Package != nil {
		t.Fatalf("package = %#v", value.Package)
	}
	dependencies, err := selectedDependencies(nil, "")
	if err != nil || len(dependencies) != 0 {
		t.Fatalf("dependencies = %#v, err = %v", dependencies, err)
	}
}

func vendorFixture(t *testing.T, unlisted bool) (string, treeManifest) {
	t.Helper()
	root := t.TempDir()
	packageRoot := filepath.Join(root, "vendor/demo-1.2.3")
	if err := os.MkdirAll(filepath.Join(packageRoot, "src"), 0o755); err != nil {
		t.Fatal(err)
	}
	files := map[string][]byte{
		"Cargo.toml": []byte("[package]\nname = \"demo\"\nversion = \"1.2.3\"\n"),
		"build.rs":   []byte("fn main() {}\n"),
		"src/lib.rs": []byte("pub fn demo() {}\n"),
	}
	checksums := map[string]string{}
	for path, raw := range files {
		if err := os.WriteFile(filepath.Join(packageRoot, path), raw, 0o644); err != nil {
			t.Fatal(err)
		}
		checksums[path] = sha256Hex(raw)
	}
	if unlisted {
		raw := []byte("not listed\n")
		files["extra.txt"] = raw
		if err := os.WriteFile(filepath.Join(packageRoot, "extra.txt"), raw, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	checksumRaw, err := json.Marshal(map[string]any{"files": checksums, "package": strings.Repeat("a", 64)})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(packageRoot, ".cargo-checksum.json"), checksumRaw, 0o644); err != nil {
		t.Fatal(err)
	}
	manifest := treeManifest{sourceID: "SL-RUST-1_97_1", rows: map[string]manifestEntry{}}
	for _, path := range []string{"vendor", "vendor/demo-1.2.3", "vendor/demo-1.2.3/src"} {
		manifest.rows[path] = manifestEntry{path: path, kind: "DIRECTORY", mode: 0o755}
	}
	files[".cargo-checksum.json"] = checksumRaw
	for path, raw := range files {
		full := "vendor/demo-1.2.3/" + path
		manifest.rows[full] = manifestEntry{path: full, kind: "REGULAR", mode: 0o644, bytes: int64(len(raw)), sha256: sha256Hex(raw)}
	}
	return root, manifest
}

func sha256Hex(raw []byte) string {
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

func writeTestFD(t *testing.T, raw []byte) *os.File {
	t.Helper()
	file, err := os.CreateTemp(t.TempDir(), "vendor-closure-fd-*")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := file.Write(raw); err != nil {
		t.Fatal(err)
	}
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		t.Fatal(err)
	}
	return file
}

func readTestFD(t *testing.T, file *os.File) []byte {
	t.Helper()
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		t.Fatal(err)
	}
	raw, err := io.ReadAll(file)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}
