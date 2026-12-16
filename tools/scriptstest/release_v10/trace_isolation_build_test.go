package release_v10

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tetra_language/tools/internal/releasefixture"
)

var traceIsolationImplementationFiles = []string{
	"docs/contracts/release/trace-isolation-build.v1.schema.json",
	"docs/contracts/release/trace-isolation-hook-manifest.v1.schema.json",
	"docs/contracts/release/trace-isolation-receipt.v1.schema.json",
	"runtime/kernel/linux_x64/configs/linux-6.18.38-tetra-v1.config",
	"runtime/kernel/linux_x64/configs/linux-6.18.38-tetra-v1.fragment",
	"runtime/kernel/linux_x64/include/tetra_trace_isolation_v1.h",
	"runtime/kernel/linux_x64/patches/linux-6.18.38-tetra-trace-isolation.patch",
	"scripts/release/build-trace-isolation-kernel.sh",
	"tools/internal/repocmd/verify-trace-isolation-build/main.go",
	"tools/scriptstest/release_v10/testdata/trace_isolation/mutations.json",
}

func traceInputPath(t *testing.T, relative string) string {
	t.Helper()
	root := repoRoot(t)
	if strings.HasPrefix(relative, "docs/contracts/release/") {
		root = releasefixture.Root(t, "control")
	}
	return filepath.Join(root, filepath.FromSlash(relative))
}

func readTraceIsolationFile(t *testing.T, relative string) []byte {
	t.Helper()
	raw, err := os.ReadFile(traceInputPath(t, relative))
	if err != nil {
		t.Fatalf("read %s: %v", relative, err)
	}
	return raw
}

func TestTraceIsolationBuildOwnedOutputsExist(t *testing.T) {
	for _, relative := range traceIsolationImplementationFiles {
		info, err := os.Stat(traceInputPath(t, relative))
		if err != nil {
			t.Errorf("owned output %s: %v", relative, err)
			continue
		}
		if !info.Mode().IsRegular() || info.Size() == 0 {
			t.Errorf("owned output %s must be a nonempty regular file", relative)
		}
	}
}

func TestTraceIsolationBuildNormativeBindings(t *testing.T) {
	checks := map[string][]string{
		"runtime/kernel/linux_x64/include/tetra_trace_isolation_v1.h": {
			"TETRA_TRACE_ELF_NOTE_BYTES 84",
			"TETRA_TRACE_ISOLATION_RECEIPT_BYTES 512",
			"TETRA_TRACE_EXEC_GENERATION_OFFSET 392",
		},
		"runtime/kernel/linux_x64/configs/linux-6.18.38-tetra-v1.fragment": {
			"CONFIG_SECURITY_TETRA_TRACE_ISOLATION=y",
			"# CONFIG_BPF_SYSCALL is not set",
			"# CONFIG_PERF_EVENTS is not set",
			"# CONFIG_USER_NS is not set",
		},
		"runtime/kernel/linux_x64/patches/linux-6.18.38-tetra-trace-isolation.patch": {
			"MMF_TETRA_TRACE_ISOLATED",
			"MMF_TETRA_TRACE_REVOKED",
			"FMODE_TETRA_TRACE_SELF_MEM",
			"tetra_trace_exec_generation",
			"TETRA_TRACE_HOOK_H26",
		},
		"scripts/release/build-trace-isolation-kernel.sh": {
			"--network",
			"--double-clean",
			"ac26e508abd56e9f8b89872b6e10c49fc823bcc70d8068a5d8504c1a7c4ff045",
			"cmp",
		},
	}
	for relative, required := range checks {
		text := string(readTraceIsolationFile(t, relative))
		for _, token := range required {
			if !strings.Contains(text, token) {
				t.Errorf("%s lacks normative token %q", relative, token)
			}
		}
	}
}

func TestTraceIsolationBuildSchemasAreClosedDraft202012(t *testing.T) {
	for _, relative := range traceIsolationImplementationFiles[:3] {
		var schema map[string]any
		if err := json.Unmarshal(readTraceIsolationFile(t, relative), &schema); err != nil {
			t.Fatalf("decode %s: %v", relative, err)
		}
		if schema["$schema"] != "https://json-schema.org/draft/2020-12/schema" {
			t.Errorf("%s has wrong schema dialect", relative)
		}
		if schema["additionalProperties"] != false {
			t.Errorf("%s must reject unknown top-level properties", relative)
		}
	}
}

func TestTraceIsolationBuildNoCompatibilityFallback(t *testing.T) {
	for _, relative := range traceIsolationImplementationFiles {
		text := strings.ToLower(string(readTraceIsolationFile(t, relative)))
		for _, forbidden := range []string{
			"compatibility fallback",
			"best effort",
			"skip verification",
			"allow stale",
		} {
			if strings.Contains(text, forbidden) {
				t.Errorf("%s contains forbidden fallback %q", relative, forbidden)
			}
		}
	}
}
