package driver

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tetra_language/compiler/codegen/backend/x64"
	"tetra_language/compiler/opt/optlevel"
)

func TestBuildPublicCPUTier(t *testing.T) {
	root := t.TempDir()
	entry := filepath.Join(root, "main.tetra")
	writeTestFiles(t, root, map[string]string{
		"main.tetra": "func main() -> Int:\n    return 42\n",
	})
	for _, test := range []struct{ cpu, target, message string }{
		{"unknown", "linux-x64", "unknown CPU tier"},
		{"avx2", "linux-arm64", "requires a Linux x64 executable"},
	} {
		path := filepath.Join(root, test.cpu)
		_, err := BuildFileWithStatsOpt(entry, path, test.target, BuildOptions{CPU: test.cpu})
		if err == nil || !strings.Contains(err.Error(), test.message) {
			t.Fatalf("%s on %s: want %q, got %v", test.cpu, test.target, test.message, err)
		}
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Fatalf("rejected CPU tier published an executable: %v", err)
		}
	}
	evidence, err := x64.CaptureHostIntelTargetEvidence()
	if err != nil {
		t.Skipf("no supported Intel host: %v", err)
	}
	profile, err := evidence.Profile()
	if err != nil {
		t.Fatal(err)
	}
	expected, err := x64.IntelTargetFeatureCacheDiscriminatorForISATier(profile.ISATier)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(root, "native")
	stats, err := BuildFileWithStatsOpt(entry, path, "linux-x64", BuildOptions{CPU: "native"})
	if err != nil {
		t.Fatal(err)
	}
	if stats.CodegenCacheVariant != expected || stats.IntelArtifactCompatibilityReceiptPath == "" {
		t.Fatalf("native build did not bind the current CPU tier: %q", stats.CodegenCacheVariant)
	}
	if output, status := runBinary(t, path); status != 42 || output != "" {
		t.Fatalf("native build exited %d: %s", status, output)
	}
}

func TestNativeCPUReductionHandlesVectorGroupsAndScalarTail(t *testing.T) {
	evidence, err := x64.CaptureHostIntelTargetEvidence()
	if err != nil {
		t.Skipf("no supported Intel host: %v", err)
	}
	profile, err := evidence.Profile()
	if err != nil {
		t.Fatal(err)
	}
	var multiply []byte
	switch profile.ISATier {
	case x64.IntelISATierAVX2:
		multiply = []byte{0xc4, 0xc2, 0x7d, 0x40, 0x04, 0x88}
	case x64.IntelISATierAVX512F:
		multiply = []byte{0x62, 0xd2, 0x7d, 0x48, 0x40, 0x04, 0x88}
	default:
		t.Skipf("wide vector execution requires AVX2, detected %s", profile.ISATier)
	}
	root := t.TempDir()
	writeTestFiles(t, root, map[string]string{"reduction.tetra": `module reduction

func dot(samples: []i32, weights: []i32) -> Int
uses mem:
    var total: Int = 0
    var i: Int = 0
    while i < samples.len:
        total = total + samples[i] * weights[i]
        i = i + 1
    return total

func main() -> Int
uses alloc, mem:
    var samples = core.make_i32(19)
    var weights = core.make_i32(19)
    samples[0] = 5
    samples[1] = 0 - 2
    samples[18] = 3
    weights[0] = 8
    weights[1] = 5
    weights[18] = 4
    return dot(samples, weights)
`})
	path := filepath.Join(root, "native")
	opt := BuildOptions{CPU: "native", Optimization: optlevel.O3}
	_, err = BuildFileWithStatsOpt(filepath.Join(root, "reduction.tetra"), path, "linux-x64", opt)
	if err != nil {
		t.Fatal(err)
	}
	image, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(image, multiply) {
		t.Errorf("ordinary dot product did not emit %s multiply", profile.ISATier)
	}
	if output, status := runBinary(t, path); status != 42 || output != "" {
		t.Fatalf("native dot product exited %d: %s", status, output)
	}
}
