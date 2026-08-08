package fuzz

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestFuzzNightlyRejectsInvalidFuzztimeBeforeExecution(t *testing.T) {
	dir := t.TempDir()
	binDir := filepath.Join(dir, "bin")
	if err := os.MkdirAll(binDir, 0o755); err != nil {
		t.Fatalf("create fake bin dir: %v", err)
	}

	goRan := filepath.Join(dir, "go-ran")
	fakeGo := filepath.Join(binDir, "go")
	if err := os.WriteFile(fakeGo, []byte(`#!/usr/bin/env bash
set -euo pipefail
touch "$FUZZ_NIGHTLY_FAKE_GO_RAN"
`), 0o755); err != nil {
		t.Fatalf("write fake go: %v", err)
	}

	sentinel := filepath.Join(dir, "fuzztime-injection-created")
	tests := []struct {
		name     string
		fuzztime string
	}{
		{name: "empty", fuzztime: ""},
		{name: "nonsense", fuzztime: "tomorrow"},
		{name: "bad decimal", fuzztime: "1.5.0s"},
		{name: "sub second below min", fuzztime: "999ms"},
		{name: "zero", fuzztime: "0s"},
		{name: "negative", fuzztime: "-1s"},
		{name: "control characters", fuzztime: "1s\twith\rcontrol\x01"},
		{name: "shell metacharacters", fuzztime: "1s; touch " + sentinel + " #"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := os.Remove(goRan); err != nil && !os.IsNotExist(err) {
				t.Fatalf("remove fake go marker: %v", err)
			}
			outDir := filepath.Join(dir, "out-"+strings.ReplaceAll(tt.name, " ", "-"))
			cmd := exec.Command(
				"bash",
				filepath.Join(repoRoot(t), "scripts", "dev", "fuzz-nightly.sh"),
				"--fuzztime",
				tt.fuzztime,
				"--out-dir",
				outDir,
			)
			cmd.Env = append(os.Environ(),
				"PATH="+binDir+string(os.PathListSeparator)+os.Getenv("PATH"),
				"FUZZ_NIGHTLY_FAKE_GO_RAN="+goRan,
			)
			out, err := cmd.CombinedOutput()
			if err == nil {
				t.Fatalf("expected invalid fuzztime rejection\n%s", out)
			}
			exitErr, ok := err.(*exec.ExitError)
			if !ok || exitErr.ExitCode() != 2 {
				t.Fatalf("expected invalid fuzztime exit 2, got %v\n%s", err, out)
			}
			if !strings.Contains(string(out), "invalid --fuzztime") {
				t.Fatalf("expected invalid fuzztime message, got:\n%s", out)
			}
			if _, err := os.Stat(goRan); err == nil {
				t.Fatalf("fake go ran for invalid fuzztime %q\noutput:\n%s", tt.fuzztime, out)
			} else if !os.IsNotExist(err) {
				t.Fatalf("stat fake go marker: %v", err)
			}
			if _, err := os.Stat(sentinel); err == nil {
				t.Fatalf(
					"fuzztime was evaluated by a shell and created %s\noutput:\n%s",
					sentinel,
					out,
				)
			} else if !os.IsNotExist(err) {
				t.Fatalf("stat sentinel: %v", err)
			}
		})
	}
}

func TestFuzzNightlyRejectsFuzztimeAbovePolicyBoundBeforeExecution(t *testing.T) {
	dir := t.TempDir()
	binDir := filepath.Join(dir, "bin")
	if err := os.MkdirAll(binDir, 0o755); err != nil {
		t.Fatalf("create fake bin dir: %v", err)
	}

	goRan := filepath.Join(dir, "go-ran")
	fakeGo := filepath.Join(binDir, "go")
	if err := os.WriteFile(fakeGo, []byte(`#!/usr/bin/env bash
set -euo pipefail
touch "$FUZZ_NIGHTLY_FAKE_GO_RAN"
`), 0o755); err != nil {
		t.Fatalf("write fake go: %v", err)
	}

	outDir := filepath.Join(dir, "out")
	cmd := exec.Command(
		"bash",
		filepath.Join(repoRoot(t), "scripts", "dev", "fuzz-nightly.sh"),
		"--fuzztime",
		"10m1s",
		"--out-dir",
		outDir,
	)
	cmd.Env = append(os.Environ(),
		"PATH="+binDir+string(os.PathListSeparator)+os.Getenv("PATH"),
		"FUZZ_NIGHTLY_FAKE_GO_RAN="+goRan,
	)
	out, err := cmd.CombinedOutput()
	if err == nil {
		t.Fatalf("expected out-of-policy fuzztime rejection\n%s", out)
	}
	exitErr, ok := err.(*exec.ExitError)
	if !ok || exitErr.ExitCode() != 2 {
		t.Fatalf("expected out-of-policy fuzztime exit 2, got %v\n%s", err, out)
	}
	if !strings.Contains(string(out), "invalid --fuzztime") ||
		!strings.Contains(string(out), "max 10m") {
		t.Fatalf("expected max bound message, got:\n%s", out)
	}
	if _, err := os.Stat(goRan); err == nil {
		t.Fatalf("fake go ran for out-of-policy fuzztime\noutput:\n%s", out)
	} else if !os.IsNotExist(err) {
		t.Fatalf("stat fake go marker: %v", err)
	}
}

func TestFuzzNightlyRejectsStaleNonEmptyOutDir(t *testing.T) {
	dir := t.TempDir()
	binDir := filepath.Join(dir, "bin")
	if err := os.MkdirAll(binDir, 0o755); err != nil {
		t.Fatalf("create fake bin dir: %v", err)
	}
	fakeGo := filepath.Join(binDir, "go")
	if err := os.WriteFile(fakeGo, []byte(`#!/usr/bin/env bash
set -euo pipefail
printf 'fake go should not run for stale out-dir\n' >&2
`), 0o755); err != nil {
		t.Fatalf("write fake go: %v", err)
	}

	tests := []struct {
		name   string
		outDir string
		work   string
	}{
		{
			name:   "existing non-empty out-dir",
			outDir: filepath.Join(dir, "stale-out"),
			work:   dir,
		},
		{
			name:   "symlink out-dir to non-empty target",
			outDir: filepath.Join(dir, "stale-link"),
			work:   dir,
		},
		{
			name:   "dash-prefixed out-dir",
			outDir: "-stale-out",
			work:   filepath.Join(dir, "dash-work"),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := os.MkdirAll(tt.work, 0o755); err != nil {
				t.Fatalf("create work dir: %v", err)
			}
			switch tt.name {
			case "symlink out-dir to non-empty target":
				targetDir := filepath.Join(dir, "stale-target")
				if err := os.MkdirAll(targetDir, 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(
					filepath.Join(targetDir, "summary.json"),
					[]byte("{}\n"),
					0o644,
				); err != nil {
					t.Fatal(err)
				}
				if err := os.Symlink(targetDir, tt.outDir); err != nil {
					t.Fatalf("create out-dir symlink: %v", err)
				}
			default:
				staleDir := tt.outDir
				if !filepath.IsAbs(staleDir) {
					staleDir = filepath.Join(tt.work, staleDir)
				}
				if err := os.MkdirAll(staleDir, 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(
					filepath.Join(staleDir, "summary.json"),
					[]byte("{}\n"),
					0o644,
				); err != nil {
					t.Fatal(err)
				}
			}

			cmd := exec.Command(
				"bash",
				filepath.Join(repoRoot(t), "scripts", "dev", "fuzz-nightly.sh"),
				"--short",
				"--out-dir",
				tt.outDir,
			)
			cmd.Dir = tt.work
			cmd.Env = append(
				os.Environ(),
				"PATH="+binDir+string(os.PathListSeparator)+os.Getenv("PATH"),
			)
			out, err := cmd.CombinedOutput()
			if err == nil {
				t.Fatalf("expected stale out-dir rejection\n%s", out)
			}
			exitErr, ok := err.(*exec.ExitError)
			if !ok || exitErr.ExitCode() != 2 {
				t.Fatalf("expected stale out-dir exit 2, got %v\n%s", err, out)
			}
			if !strings.Contains(string(out), "refusing to reuse non-empty out-dir: "+tt.outDir) {
				t.Fatalf("unexpected stale out-dir output:\n%s", out)
			}
			if strings.Contains(string(out), "find:") {
				t.Fatalf("dash-prefixed out-dir should not be parsed as a find option:\n%s", out)
			}
			assertOutputAvoidsRawPathUtilityErrors(t, out)
		})
	}
}

func TestFuzzNightlyAcceptsDashPrefixedFreshOutDir(t *testing.T) {
	dir := t.TempDir()
	binDir := filepath.Join(dir, "bin")
	if err := os.MkdirAll(binDir, 0o755); err != nil {
		t.Fatalf("create fake bin dir: %v", err)
	}
	goRan := filepath.Join(dir, "go-ran")
	fakeGo := filepath.Join(binDir, "go")
	if err := os.WriteFile(fakeGo, []byte(`#!/usr/bin/env bash
set -euo pipefail
printf 'fake go %s\n' "$*" >&2
printf 'ran\n' >>"`+goRan+`"
`), 0o755); err != nil {
		t.Fatalf("write fake go: %v", err)
	}

	work := filepath.Join(dir, "work")
	if err := os.MkdirAll(work, 0o755); err != nil {
		t.Fatalf("create work dir: %v", err)
	}
	outDir := "-fresh-out"
	cmd := exec.Command(
		"bash",
		filepath.Join(repoRoot(t), "scripts", "dev", "fuzz-nightly.sh"),
		"--short",
		"--out-dir",
		outDir,
	)
	cmd.Dir = work
	cmd.Env = append(os.Environ(), "PATH="+binDir+string(os.PathListSeparator)+os.Getenv("PATH"))
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("fuzz nightly should accept dash-prefixed fresh out-dir: %v\n%s", err, out)
	}
	if strings.Contains(string(out), "invalid option") || strings.Contains(string(out), "find:") {
		t.Fatalf("dash-prefixed out-dir should not be parsed as a command option:\n%s", out)
	}
	if _, err := os.Stat(filepath.Join(work, outDir, "summary.json")); err != nil {
		t.Fatalf("expected summary.json in dash-prefixed out-dir: %v\noutput:\n%s", err, out)
	}
	if _, err := os.Stat(goRan); err != nil {
		t.Fatalf("expected fake go to run for fresh out-dir: %v\noutput:\n%s", err, out)
	}
}

func TestFuzzNightlyRejectsUnsafeOutDirBeforeExecution(t *testing.T) {
	dir := t.TempDir()
	binDir := filepath.Join(dir, "bin")
	if err := os.MkdirAll(binDir, 0o755); err != nil {
		t.Fatalf("create fake bin dir: %v", err)
	}
	goRan := filepath.Join(dir, "go-ran")
	fakeGo := filepath.Join(binDir, "go")
	if err := os.WriteFile(fakeGo, []byte(`#!/usr/bin/env bash
set -euo pipefail
printf 'fake go should not run for unsafe out-dir\n' >&2
printf 'ran\n' >>"`+goRan+`"
`), 0o755); err != nil {
		t.Fatalf("write fake go: %v", err)
	}

	tests := []struct {
		name        string
		outDir      string
		setup       func(t *testing.T, work string, outDir string)
		wantMessage string
	}{
		{
			name:   "existing file",
			outDir: filepath.Join(dir, "out-file"),
			setup: func(t *testing.T, work string, outDir string) {
				t.Helper()
				if err := os.WriteFile(outDir, []byte("not a directory\n"), 0o644); err != nil {
					t.Fatalf("write out-dir file: %v", err)
				}
			},
			wantMessage: "refusing to use non-directory out-dir:",
		},
		{
			name:   "symlink to empty directory",
			outDir: filepath.Join(dir, "out-link"),
			setup: func(t *testing.T, work string, outDir string) {
				t.Helper()
				targetDir := filepath.Join(dir, "empty-target")
				if err := os.MkdirAll(targetDir, 0o755); err != nil {
					t.Fatalf("create symlink target: %v", err)
				}
				if err := os.Symlink(targetDir, outDir); err != nil {
					t.Fatalf("create out-dir symlink: %v", err)
				}
			},
			wantMessage: "refusing to use symlink out-dir:",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			work := filepath.Join(dir, "work-"+strings.ReplaceAll(tt.name, " ", "-"))
			if err := os.MkdirAll(work, 0o755); err != nil {
				t.Fatalf("create work dir: %v", err)
			}
			tt.setup(t, work, tt.outDir)

			cmd := exec.Command(
				"bash",
				filepath.Join(repoRoot(t), "scripts", "dev", "fuzz-nightly.sh"),
				"--short",
				"--out-dir",
				tt.outDir,
			)
			cmd.Dir = work
			cmd.Env = append(
				os.Environ(),
				"PATH="+binDir+string(os.PathListSeparator)+os.Getenv("PATH"),
			)
			out, err := cmd.CombinedOutput()
			if err == nil {
				t.Fatalf("expected unsafe out-dir rejection\n%s", out)
			}
			exitErr, ok := err.(*exec.ExitError)
			if !ok || exitErr.ExitCode() != 2 {
				t.Fatalf("expected unsafe out-dir exit 2, got %v\n%s", err, out)
			}
			if !strings.Contains(string(out), tt.wantMessage) ||
				!strings.Contains(string(out), tt.outDir) {
				t.Fatalf("unexpected unsafe out-dir output:\n%s", out)
			}
			assertOutputAvoidsRawPathUtilityErrors(t, out)
			if _, err := os.Stat(goRan); err == nil {
				t.Fatalf("fake go ran for unsafe out-dir\noutput:\n%s", out)
			} else if !os.IsNotExist(err) {
				t.Fatalf("stat fake go marker: %v", err)
			}
		})
	}
}
