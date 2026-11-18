//go:build linux

package full

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"tetra_language/tools/internal/verify/admission"
	"tetra_language/tools/internal/verify/proof"
	"tetra_language/tools/internal/verify/slot"
)

type seededAuditImage struct{}

func (seededAuditImage) Prepare(_ context.Context, root string) error {
	if err := os.WriteFile(filepath.Join(root, "go.mod"),
		[]byte("module parity.test/format\n\ngo 1.25.0\n"), 0o600); err != nil {
		return err
	}
	file, err := os.OpenFile(filepath.Join(root, "macho/macho_test.go"), os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		return err
	}
	_, err = file.WriteString("\nfunc TestAuditSeededMismatch(t *testing.T) { t.Fatal(\"seeded\") }\n")
	return errors.Join(err, file.Close())
}

func TestRealAuditMismatchDisablesRule(t *testing.T) {
	if os.Getenv("TETRA_ADMISSION_INTEGRATION") != "1" {
		t.Skip("set TETRA_ADMISSION_INTEGRATION=1 for user-systemd scope tests")
	}
	executor, err := admission.New(admission.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if executor.Limitation() != "" {
		t.Skip(executor.Limitation())
	}
	t.Setenv("GOWORK", "off")
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, "sample"), 0o700); err != nil {
		t.Fatal(err)
	}
	for path, data := range map[string]string{
		"go.mod": "module example.test/audit\n\ngo 1.25.0\n",
		"sample/fail_test.go": "package sample\nimport \"testing\"\n" +
			"func TestWrongProof(t *testing.T) { t.Fatal(\"seeded mismatch\") }\n",
	} {
		if err := os.WriteFile(filepath.Join(root, path), []byte(data), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	store := AuditStore{Dir: filepath.Join(root, "audit")}
	if err := store.RegisterUse("earlier", []proof.Rule{proof.ExactRepeat}); err != nil {
		t.Fatal(err)
	}
	sample, err := RunAudit(context.Background(), AuditOptions{RunID: "current", AnchorID: "anchor",
		ImageDir: root, Budget: 20 * time.Second, Store: store, Executor: executor,
		Candidates: []AuditCandidate{{TestID: "./sample/TestWrongProof",
			Rule: string(proof.ExactRepeat)}}})
	if err == nil || !strings.Contains(err.Error(), "audit mismatch") || len(sample.Tests) != 1 {
		t.Fatalf("sample=%+v err=%v", sample, err)
	}
	for _, id := range []string{"earlier", "current"} {
		affected, err := store.Affected(id)
		if err != nil || len(affected) != 1 || affected[0] != proof.ExactRepeat {
			t.Fatalf("id=%s affected=%v err=%v", id, affected, err)
		}
	}
}

func TestAuditMismatchOnSealedImage(t *testing.T) {
	source := os.Getenv("TETRA_PARITY_SOURCE")
	if source == "" || os.Getenv("TETRA_ADMISSION_INTEGRATION") != "1" {
		t.Skip("set TETRA_PARITY_SOURCE and TETRA_ADMISSION_INTEGRATION=1")
	}
	if !filepath.IsAbs(source) {
		t.Fatal("audit source must be absolute")
	}
	executor, err := admission.New(admission.Config{})
	if err != nil || executor.Limitation() != "" {
		t.Fatalf("cgroup executor unavailable: %v", err)
	}
	t.Setenv("GOWORK", "off")
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	parent := t.TempDir()
	imageDir := filepath.Join(parent, "image")
	manifest := slot.Manifest{Schema: "tetra.verify.slot-manifest.v1"}
	image, captureErr := slot.Capture(ctx, source, imageDir, manifest, seededAuditImage{}, slot.Full)
	if image.Created {
		id, idErr := slot.Identity(context.Background(), imageDir)
		if idErr != nil {
			t.Fatalf("slot identity unavailable; image retained: %v", idErr)
		}
		t.Cleanup(func() {
			current, err := slot.Identity(context.Background(), imageDir)
			if err != nil || current != id {
				t.Errorf("slot ownership changed; image retained: %v", err)
				return
			}
			if err := slot.Cleanup(context.Background(), imageDir, nil); err != nil {
				t.Errorf("slot cleanup: %v", err)
			}
		})
	}
	if captureErr != nil {
		t.Fatal(captureErr)
	}
	if err := image.RequireFull(); err != nil {
		t.Fatal(err)
	}
	store := AuditStore{Dir: filepath.Join(parent, "audit")}
	if err := store.RegisterUse("earlier", []proof.Rule{proof.ExactRepeat}); err != nil {
		t.Fatal(err)
	}
	sample, err := RunAudit(ctx, AuditOptions{RunID: "current", AnchorID: "fixture-anchor",
		ImageDir: imageDir, Budget: 20 * time.Second, Store: store, Executor: executor,
		Candidates: []AuditCandidate{{TestID: "./macho/TestAuditSeededMismatch",
			Rule: string(proof.ExactRepeat)}}})
	if err == nil || !strings.Contains(err.Error(), "audit mismatch") || len(sample.Tests) != 1 {
		t.Fatalf("sample=%+v err=%v", sample, err)
	}
	for _, id := range []string{"earlier", "current"} {
		affected, err := store.Affected(id)
		if err != nil || len(affected) != 1 || affected[0] != proof.ExactRepeat {
			t.Fatalf("id=%s affected=%v err=%v", id, affected, err)
		}
	}
	t.Logf("sealed image=%s audit seed=%d", image.Digest, sample.Seed)
}
