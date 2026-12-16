package command

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"tetra_language/internal/toon"
)

func TestValidateEcoLockAcceptsDependencyGraph(t *testing.T) {
	lock := `{
  "schema": "tetra.eco.lock.v1",
  "manifest_schema": "tetra.capsule.v1",
  "permissions_model": "tetra.eco.permissions.v1",
  "capsules": [
    {
      "id": "tetra://app",
      "name": "App",
      "version": "0.1.0",
      "path": "/tmp/project/Tetra.capsule",
      "targets": ["linux-x64"],
      "permissions": ["io"],
      "dependencies": [{"id": "tetra://core", "version": "0.1.0"}]
    },
    {
      "id": "tetra://core",
      "name": "Core",
      "version": "0.1.0",
      "path": "/tmp/Core.capsule",
      "targets": ["linux-x64"],
      "permissions": ["io"]
    }
  ]
}`
	out, err := runEcoLockValidator(t, lock)
	if err != nil {
		t.Fatalf("validator failed: %v\n%s", err, out)
	}
}

func TestValidateEcoLockAcceptsTOON(t *testing.T) {
	toonRaw, err := toon.ConvertJSONToTOON(
		[]byte(validLockReport()),
		toon.DefaultEncoderOptions(),
	)
	if err != nil {
		t.Fatalf("json->toon: %v", err)
	}
	if err := validateEcoLockFormat(toonRaw, "toon"); err != nil {
		t.Fatalf("validateEcoLockFormat TOON: %v\n%s", err, toonRaw)
	}
}

func TestValidateEcoLockAcceptsCapsulePolicy(t *testing.T) {
	lock := `{
  "schema": "tetra.eco.lock.v1",
  "manifest_schema": "tetra.capsule.v1",
  "permissions_model": "tetra.eco.permissions.v1",
  "capsules": [
    {
      "id": "tetra://demo",
      "name": "Demo",
      "version": "0.1.0",
      "path": "Capsule.t4",
      "targets": ["linux-x64"],
      "permissions": ["ui"],
      "policy": {
        "unsafe": "deny",
        "reproducible": "required"
      }
    }
  ]
}`
	out, err := runEcoLockValidator(t, lock)
	if err != nil {
		t.Fatalf("validator failed: %v\n%s", err, out)
	}
}

func TestValidateEcoLockAcceptsArtifacts(t *testing.T) {
	lock := ("{\n  \"schema\": \"tetra.eco.lock.v1\",\n  \"manifest_schema\"" +
		": \"tetra.capsule.v1\",\n  \"permissions_model\": \"tetra.eco." +
		"permissions.v1\",\n  \"capsules\": [\n    {\n      \"id\": \"t" +
		"etra://demo\",\n      \"name\": \"Demo\",\n      \"version\": " +
		"\"0.1.0\",\n      \"path\": \"Capsule.t4\",\n      \"targets\"" +
		": [\"linux-x64\"],\n      \"artifacts\": [\n        {\"kind\":" +
		" \"interface\", \"path\": \"interfaces/math/core.t4i\", \"modu" +
		"le\": \"math.core\", \"public_api_hash\": \"sha256:bbbbbbbbbbb" +
		"bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb\", \"sha" +
		"256\": \"sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa" +
		"aaaaaaaaaaaaaaaaaa\"},\n        {\"kind\": \"object\", \"targe" +
		"t\": \"linux-x64\", \"path\": \"artifacts/math-core.tobj\", \"" +
		"module\": \"math.core\", \"public_api_hash\": \"sha256:bbbbbbb" +
		"bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb\"}," +
		"\n        {\"kind\": \"seed\", \"path\": \"seeds/tetra-core.t4" +
		"s\"}\n      ]\n    }\n  ]\n}")
	out, err := runEcoLockValidator(t, lock)
	if err != nil {
		t.Fatalf("validator failed: %v\n%s", err, out)
	}
}

func TestValidateEcoLockRejectsInvalidArtifactPath(t *testing.T) {
	lock := `{
  "capsules": [
    {
      "id": "tetra://demo",
      "name": "Demo",
      "version": "0.1.0",
      "path": "Capsule.t4",
      "targets": ["linux-x64"],
      "artifacts": [{"kind": "interface", "path": "../outside.t4i"}]
    }
  ]
}`
	out, err := runEcoLockValidator(t, lock)
	if err == nil {
		t.Fatalf("expected validator failure\n%s", out)
	}
	if !strings.Contains(string(out), "artifact path must stay inside capsule root") {
		t.Fatalf("unexpected output:\n%s", out)
	}
}

func TestValidateEcoLockRejectsGraphHashMismatch(t *testing.T) {
	lock := `{
  "schema": "tetra.eco.lock.v1",
  "manifest_schema": "tetra.capsule.v1",
  "permissions_model": "tetra.eco.permissions.v1",
  "graph_sha256": "sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
  "capsules": [
    {
      "id": "tetra://app",
      "name": "App",
      "version": "0.1.0",
      "path": "/tmp/project/Tetra.capsule",
      "targets": ["linux-x64"],
      "permissions": ["io"]
    }
  ]
}`
	out, err := runEcoLockValidator(t, lock)
	if err == nil {
		t.Fatalf("expected validator failure\n%s", out)
	}
	if !strings.Contains(string(out), "graph_sha256 mismatch") {
		t.Fatalf("unexpected output:\n%s", out)
	}
}

func TestValidateEcoLockRejectsUnsupportedPermissionsModel(t *testing.T) {
	lock := ("{\n  \"permissions_model\": \"tetra.eco.permissions.v2\",\n  " +
		"\"capsules\": [\n    {\"id\": \"tetra://app\", \"name\": \"App" +
		"\", \"version\": \"0.1.0\", \"path\": \"/tmp/app.capsule\", \"" +
		"targets\": [\"linux-x64\"]}\n  ]\n}")
	out, err := runEcoLockValidator(t, lock)
	if err == nil {
		t.Fatalf("expected validator failure\n%s", out)
	}
	if !strings.Contains(string(out), "unsupported permissions model") {
		t.Fatalf("unexpected output:\n%s", out)
	}
}

func TestValidateEcoLockRejectsMissingDependency(t *testing.T) {
	lock := `{
  "capsules": [
    {
      "id": "tetra://app",
      "name": "App",
      "version": "0.1.0",
      "path": "/tmp/project/Tetra.capsule",
      "targets": ["linux-x64"],
      "dependencies": [{"id": "tetra://missing", "version": "0.1.0"}]
    }
  ]
}`
	out, err := runEcoLockValidator(t, lock)
	if err == nil {
		t.Fatalf("expected validator failure\n%s", out)
	}
	if !strings.Contains(string(out), "unknown dependency tetra://missing") {
		t.Fatalf("unexpected output:\n%s", out)
	}
}

func TestValidateEcoLockRejectsDuplicateCapsuleID(t *testing.T) {
	lock := ("{\n  \"capsules\": [\n    {\"id\": \"tetra://dup\", \"name\": " +
		"\"One\", \"version\": \"0.1.0\", \"path\": \"/tmp/one.capsule" +
		"\", \"targets\": [\"linux-x64\"]},\n    {\"id\": \"tetra://dup" +
		"\", \"name\": \"Two\", \"version\": \"0.1.0\", \"path\": \"/tm" +
		"p/two.capsule\", \"targets\": [\"linux-x64\"]}\n  ]\n}")
	out, err := runEcoLockValidator(t, lock)
	if err == nil {
		t.Fatalf("expected validator failure\n%s", out)
	}
	if !strings.Contains(string(out), "duplicate capsule id tetra://dup") {
		t.Fatalf("unexpected output:\n%s", out)
	}
}

func TestValidateEcoLockRejectsNullCapsules(t *testing.T) {
	out, err := runEcoLockValidator(t, `{"capsules":null}`)
	if err == nil {
		t.Fatalf("expected validator failure\n%s", out)
	}
	if !strings.Contains(string(out), "capsules must be an array") {
		t.Fatalf("unexpected output:\n%s", out)
	}
}

func TestValidateEcoLockRejectsUnsupportedTarget(t *testing.T) {
	lock := ("{\n  \"capsules\": [\n    {\"id\": \"tetra://app\", \"name\": " +
		"\"App\", \"version\": \"0.1.0\", \"path\": \"/tmp/app.capsule" +
		"\", \"targets\": [\"plan9-x64\"]}\n  ]\n}")
	out, err := runEcoLockValidator(t, lock)
	if err == nil {
		t.Fatalf("expected validator failure\n%s", out)
	}
	if !strings.Contains(string(out), "unsupported target plan9-x64") {
		t.Fatalf("unexpected output:\n%s", out)
	}
}

func TestValidateEcoLockRejectsDuplicateTarget(t *testing.T) {
	lock := ("{\n  \"capsules\": [\n    {\"id\": \"tetra://app\", \"name\": " +
		"\"App\", \"version\": \"0.1.0\", \"path\": \"/tmp/app.capsule" +
		"\", \"targets\": [\"linux-x64\", \"linux-x64\"]}\n  ]\n}")
	out, err := runEcoLockValidator(t, lock)
	if err == nil {
		t.Fatalf("expected validator failure\n%s", out)
	}
	if !strings.Contains(string(out), "duplicate target linux-x64") {
		t.Fatalf("unexpected output:\n%s", out)
	}
}

func TestValidateEcoLockRejectsDuplicateDependency(t *testing.T) {
	lock := ("{\n  \"capsules\": [\n    {\n      \"id\": \"tetra://app\",\n " +
		"     \"name\": \"App\",\n      \"version\": \"0.1.0\",\n      " +
		"\"path\": \"/tmp/app.capsule\",\n      \"targets\": [\"linux-x" +
		"64\"],\n      \"dependencies\": [\n        {\"id\": \"tetra://" +
		"core\", \"version\": \"0.1.0\"},\n        {\"id\": \"tetra://c" +
		"ore\", \"version\": \"0.1.0\"}\n      ]\n    },\n    {\"id\": " +
		"\"tetra://core\", \"name\": \"Core\", \"version\": \"0.1.0\", " +
		"\"path\": \"/tmp/core.capsule\", \"targets\": [\"linux-x64\"]}" +
		"\n  ]\n}")
	out, err := runEcoLockValidator(t, lock)
	if err == nil {
		t.Fatalf("expected validator failure\n%s", out)
	}
	if !strings.Contains(string(out), "duplicate dependency tetra://core") {
		t.Fatalf("unexpected output:\n%s", out)
	}
}

func TestValidateEcoLockRejectsSelfDependency(t *testing.T) {
	lock := `{
  "capsules": [
    {
      "id": "tetra://app",
      "name": "App",
      "version": "0.1.0",
      "path": "/tmp/app.capsule",
      "targets": ["linux-x64"],
      "dependencies": [{"id": "tetra://app", "version": "0.1.0"}]
    }
  ]
}`
	out, err := runEcoLockValidator(t, lock)
	if err == nil {
		t.Fatalf("expected validator failure\n%s", out)
	}
	if !strings.Contains(string(out), "cannot depend on itself") {
		t.Fatalf("unexpected output:\n%s", out)
	}
}

func TestValidateEcoLockRejectsUnknownTopLevelField(t *testing.T) {
	lock := ("{\n  \"capsules\": [\n    {\"id\": \"tetra://app\", \"name\": " +
		"\"App\", \"version\": \"0.1.0\", \"path\": \"/tmp/app.capsule" +
		"\", \"targets\": [\"linux-x64\"]}\n  ],\n  \"unexpected\": tru" +
		"e\n}")
	out, err := runEcoLockValidator(t, lock)
	if err == nil {
		t.Fatalf("expected validator failure\n%s", out)
	}
	if !strings.Contains(string(out), "unknown field") {
		t.Fatalf("unexpected output:\n%s", out)
	}
}

func TestValidateEcoLockRejectsDependencyPermissionEscalation(t *testing.T) {
	lock := `{
  "capsules": [
    {
      "id": "tetra://app",
      "name": "App",
      "version": "0.1.0",
      "path": "/tmp/app.capsule",
      "targets": ["linux-x64"],
      "dependencies": [{"id": "tetra://core", "version": "0.1.0"}]
    },
    {
      "id": "tetra://core",
      "name": "Core",
      "version": "0.1.0",
      "path": "/tmp/core.capsule",
      "targets": ["linux-x64"],
      "effects": ["io"]
    }
  ]
}`
	out, err := runEcoLockValidator(t, lock)
	if err == nil {
		t.Fatalf("expected validator failure\n%s", out)
	}
	if !strings.Contains(string(out), "missing required effect io") {
		t.Fatalf("unexpected output:\n%s", out)
	}
}

func runEcoLockValidator(t *testing.T, lock string) ([]byte, error) {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "tetra.lock.json")
	if err := os.WriteFile(path, []byte(lock), 0o644); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("go", "run", "tetra_language/tools/cmd/repo",
		"validate-eco-lock", "--lock", path)
	cmd.Dir = "."
	return cmd.CombinedOutput()
}

func validLockReport() string {
	return `{
  "schema": "tetra.eco.lock.v1",
  "manifest_schema": "tetra.capsule.v1",
  "permissions_model": "tetra.eco.permissions.v1",
  "capsules": [
    {
      "id": "tetra://demo",
      "name": "Demo",
      "version": "0.1.0",
      "path": "Capsule.t4",
      "targets": ["linux-x64"],
      "permissions": ["io"]
    }
  ]
}`
}
