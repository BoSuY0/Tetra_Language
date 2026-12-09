package command

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestValidateHeapBlockersRejectsMissingBlocker(t *testing.T) {
	path := filepath.Join(t.TempDir(), "heap-blockers.json")
	raw := ("{\n  \"schema_version\":\"tetra.ram-blockers.v1\",\n  \"kind\"" +
		":\"heap\",\n  \"git_head\":\"e2c19b8ee276158f8eb2c54cf61e11bd8" +
		"4952893\",\n  \"target\":\"linux-x64\",\n  \"generated_by\":\"" +
		"test\",\n  \"rows\":[{\"site_id\":\"site\",\"function\":\"main" +
		"\",\"intent\":\"heap_fallback\",\"placement\":\"heap_unbounded" +
		"\",\"blockers\":[],\"contract_grade\":\"M5\"}],\n  \"non_claim" +
		"s\":[\"no Memory 100% claim\"]\n}")
	if err := os.WriteFile(path, []byte(raw), 0o644); err != nil {
		t.Fatal(err)
	}
	err := validateHeapBlockers(path)
	if err == nil || !strings.Contains(err.Error(), "blockers") {
		t.Fatalf("validateHeapBlockers error = %v, want blockers rejection", err)
	}
}
