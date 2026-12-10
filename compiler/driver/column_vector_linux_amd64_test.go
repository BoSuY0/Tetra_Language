package driver

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"tetra_language/compiler/codegen/backend/x64"
	"tetra_language/compiler/opt/optlevel"
)

func TestColumnVectorUpdatePreservesSequentialFieldsAndTail(t *testing.T) {
	root := t.TempDir()
	entry := filepath.Join(root, "rows.tetra")
	writeTestFiles(t, root, map[string]string{"rows.tetra": columnVectorSource})
	for _, cpu := range []string{"baseline", "sse4.1", "native"} {
		t.Run(cpu, func(t *testing.T) {
			// The in-place loop multiplies its i32 lanes, including at baseline.
			want := []byte{0x66, 0x0f, 0xf4}
			extend := []byte{0x66, 0x41, 0x0f, 0x6e}
			if cpu != "baseline" {
				evidence, err := x64.CaptureHostIntelTargetEvidence()
				if err != nil {
					t.Skipf("native execution needs supported CPUID: %v", err)
				}
				profile, err := evidence.Profile()
				if err != nil {
					t.Fatal(err)
				}
				tier := profile.ISATier
				if cpu == "sse4.1" {
					ok, err := profile.SupportsISATier(x64.IntelISATierSSE41)
					if err != nil || !ok {
						t.Skipf("SSE4.1 is not supported by the host profile: %v", err)
					}
					tier = x64.IntelISATierSSE41
				}
				switch tier {
				case x64.IntelISATierSSE41:
					want = []byte{0x66, 0x0f, 0x38, 0x40}
					extend = []byte{0x66, 0x41, 0x0f, 0x38, 0x21}
				case x64.IntelISATierAVX2:
					want = []byte{0xc4, 0xe2}
					extend = []byte{0xc4, 0xc2, 0x7d, 0x21}
				case x64.IntelISATierAVX512F:
					want = []byte{0x62, 0xd1, 0x7e, 0x48, 0x6f}
					extend = []byte{0x62, 0xd2, 0x7d, 0x48, 0x21}
				}
			}
			path := filepath.Join(root, cpu)
			opt := BuildOptions{
				CPU: cpu, Optimization: optlevel.O3, MemoryRuntimePolicy: MemoryRuntimeV2,
			}
			if _, err := BuildFileWithStatsOpt(entry, path, "linux-x64", opt); err != nil {
				t.Fatal(err)
			}
			image, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Contains(image, want) {
				t.Errorf("%s did not emit the expected packed integer path", cpu)
			}
			if !bytes.Contains(image, extend) {
				t.Errorf("%s did not emit the compact signed load", cpu)
			}
			if output, status := runBinary(t, path); status != 0 || output != "" {
				t.Fatalf("%s update exited %d: %q", cpu, status, output)
			}
		})
	}
}
