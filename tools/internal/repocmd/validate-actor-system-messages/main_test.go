package command

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestValidateActorSystemMessagesAcceptsRepositoryState(t *testing.T) {
	if err := validateActorSystemMessages(repoRoot(t)); err != nil {
		t.Fatalf("validateActorSystemMessages: %v", err)
	}
}

func TestValidateActorSystemMessagesReportDirRejectsMissingReport(t *testing.T) {
	err := validateActorSystemMessagesReportDir(
		t.TempDir(),
		strings.Repeat("a", 40),
		false,
	)
	if err == nil {
		t.Fatalf("expected missing report rejection")
	}
	if !strings.Contains(err.Error(), "actor-system-messages-linux-x64.json") {
		t.Fatalf("error = %v, want actor-system-messages-linux-x64.json", err)
	}
}

func TestValidateActorSystemMessagesRejectsOldSharedSystemKindStore(t *testing.T) {
	const forbidden = "msgSystemKindOff, actorSystemKindDown"
	for _, file := range []string{"actorsrt_core.go", "linux_x64_emit_send.go"} {
		t.Run(file, func(t *testing.T) {
			root := t.TempDir()
			copyActorSystemMessageValidatorInputs(t, root)
			path := filepath.Join(root, "compiler", "runtime", "actorsrt", file)
			raw, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			raw = append(raw, "\nfunc forged() { store("+forbidden+") }\n"...)
			if err := os.WriteFile(path, raw, 0o600); err != nil {
				t.Fatal(err)
			}
			err = validateActorSystemMessages(root)
			if err == nil || !strings.Contains(err.Error(), "forbidden snippet present") ||
				!strings.Contains(err.Error(), forbidden) {
				t.Fatalf("expected forbidden old system kind store rejection, got %v", err)
			}
		})
	}
}

func TestValidateActorSystemMessagesRequiresRecvTypedSystemMessageNegative(
	t *testing.T,
) {
	root := t.TempDir()
	copyActorSystemMessageValidatorInputs(t, root)
	semanticsPath := filepath.Join(
		root,
		filepath.FromSlash("compiler/sema/semantics/array_mvp_test.go"),
	)
	raw, err := os.ReadFile(semanticsPath)
	if err != nil {
		t.Fatal(err)
	}
	text := strings.ReplaceAll(
		string(raw),
		"TestLibCoreActorsSystemMessageCannotUseOrdinaryTypedReceive",
		"",
	)
	text = strings.ReplaceAll(text, "core.recv_typed<actors.SystemMessage>()", "")
	if err := os.WriteFile(semanticsPath, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	err = validateActorSystemMessages(root)
	if err == nil {
		t.Fatalf("expected missing ordinary typed receive negative coverage rejection")
	}
	if !strings.Contains(
		err.Error(),
		"TestLibCoreActorsSystemMessageCannotUseOrdinaryTypedReceive",
	) {
		t.Fatalf("error = %v", err)
	}
}

func TestValidateActorSystemMessagesRequiresLibCoreActorsLifecycleSurface(
	t *testing.T,
) {
	root := t.TempDir()
	copyActorSystemMessageValidatorInputs(t, root)
	libPath := filepath.Join(root, filepath.FromSlash("lib/core/actors/actors.tetra"))
	raw, err := os.ReadFile(libPath)
	if err != nil {
		t.Fatal(err)
	}
	text := strings.ReplaceAll(string(raw), "pub enum ActorStatus:", "")
	text = strings.ReplaceAll(
		text,
		"pub func status(target: actor) -> StatusResult",
		"",
	)
	if err := os.WriteFile(libPath, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	err = validateActorSystemMessages(root)
	if err == nil {
		t.Fatalf("expected missing lib.core.actors lifecycle API rejection")
	}
	if !strings.Contains(err.Error(), "pub enum ActorStatus:") ||
		!strings.Contains(
			err.Error(),
			"pub func status(target: actor) -> StatusResult",
		) {
		t.Fatalf("error = %v", err)
	}
}

func TestValidateActorSystemMessagesRequiresGeneratedRelationDigest(t *testing.T) {
	root := t.TempDir()
	copyActorSystemMessageValidatorInputs(t, root)
	path := filepath.Join(
		root,
		filepath.FromSlash("docs/contracts/actors/system-message-schema.v1.json"),
	)
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	text := strings.ReplaceAll(
		string(raw),
		"2f6799bd477f351a531f97122f9869141313a87db690dd0ed9e73e201cf7aee4",
		strings.Repeat("0", 64),
	)
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	err = validateActorSystemMessages(root)
	if err == nil || !strings.Contains(err.Error(), "active_physical_abi_sha256") {
		t.Fatalf("expected stale relation digest rejection, got %v", err)
	}
}

func repoRoot(t *testing.T) string {
	t.Helper()
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	root, err := filepath.Abs(filepath.Join(wd, "..", "..", "..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	return root
}

func copyActorSystemMessageValidatorInputs(t *testing.T, root string) {
	t.Helper()
	sourceRoot := repoRoot(t)
	for _, check := range actorSystemChecks() {
		rel := check.path
		source := filepath.Join(sourceRoot, filepath.FromSlash(rel))
		raw, err := os.ReadFile(source)
		if err != nil {
			t.Fatalf("read %s: %v", rel, err)
		}
		dest := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(dest, raw, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := validateActorSystemMessages(root); err != nil {
		t.Fatalf("unchanged copy rejected before mutation: %v", err)
	}
}
