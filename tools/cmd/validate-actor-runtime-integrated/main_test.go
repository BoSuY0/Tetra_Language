package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const fixtureIntegratedDigest = "38ea284a797e1d724fdf0979aeef7248" +
	"d69eee5df0d8c2b1a7c5de5a88b93510"

func TestRepositoryKind32ProjectionsAreExact(t *testing.T) {
	root, err := filepath.Abs("../../..")
	if err != nil {
		t.Fatal(err)
	}
	kind, digest, err := validateKind32Projections(root)
	if err != nil {
		t.Fatalf("validate repository kind-32 projections: %v", err)
	}
	if kind != 32 || digest != fixtureIntegratedDigest {
		t.Fatalf("kind = %d digest = %s, want kind 32 digest %s", kind, digest, fixtureIntegratedDigest)
	}
}

func TestValidateRuntimeIntegrationAcceptsExactProviderComposition(t *testing.T) {
	root, parents := writeRuntimeIntegrationFixture(t)

	verdict, err := validateRuntimeIntegration(root, parents)
	if err != nil {
		t.Fatalf("validate exact composition: %v", err)
	}
	if verdict.Verdict != "PASS" || verdict.ObjectKind != 32 || verdict.ObjectCount != 1 {
		t.Fatalf("verdict = %+v, want one passing kind-32 object", verdict)
	}
	if verdict.ProviderOwner != "V1-068" || len(verdict.Parents) != 3 {
		t.Fatalf("verdict = %+v, want V1-068 and three exact parents", verdict)
	}
	if verdict.Kind32SHA256 != fixtureIntegratedDigest ||
		len(verdict.CompositionSHA256) != sha256.Size*2 {
		t.Fatalf("verdict = %+v, want recomputed kind-32 and composition digests", verdict)
	}
	if verdict.TargetNoteMaterialized {
		t.Fatal("V1-068 must not materialize ActorProgramTargetNoteV2")
	}
}

func TestValidateRuntimeIntegrationRejectsParentByteDrift(t *testing.T) {
	root, parents := writeRuntimeIntegrationFixture(t)
	path := filepath.Join(root, dispatchPlanLocator)
	if err := os.WriteFile(path, []byte("patched\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	_, err := validateRuntimeIntegration(root, parents)
	assertIntegrationErrorContains(t, err, "digest mismatch")
}

func TestValidateRuntimeIntegrationRejectsChangedParentIdentity(t *testing.T) {
	root, parents := writeRuntimeIntegrationFixture(t)
	rewriteReportTaskID(t, parents[0].ReportPath, "V1-068")

	_, err := validateRuntimeIntegration(root, parents)
	assertIntegrationErrorContains(t, err, "task_id")
}

func TestValidateRuntimeIntegrationRejectsExtraProvider(t *testing.T) {
	root, parents := writeRuntimeIntegrationFixture(t)
	parents = append(parents, parents[0])

	_, err := validateRuntimeIntegration(root, parents)
	assertIntegrationErrorContains(t, err, "exactly three")
}

func TestValidateRuntimeIntegrationRejectsPrematureTargetNote(t *testing.T) {
	root, parents := writeRuntimeIntegrationFixture(t)
	appendReportOutput(
		t,
		parents[0].ReportPath,
		"compiler/internal/actorprogram/actor_program_target_note_v2.bin",
		[]byte("premature"),
		root,
	)

	_, err := validateRuntimeIntegration(root, parents)
	assertIntegrationErrorContains(t, err, "target note")
}

func TestValidateRuntimeIntegrationRejectsKind32ProjectionDrift(t *testing.T) {
	root, parents := writeRuntimeIntegrationFixture(t)
	path := filepath.Join(root, runtimeAllocatorLocator)
	writeFixtureFile(
		t,
		path,
		"package runtimeabi\n\nconst MemoryRuntimeActorOwnerContractDigestV1Hex = \""+
			strings.Repeat("0", 64)+"\"\n",
	)

	_, err := validateRuntimeIntegration(root, parents)
	assertIntegrationErrorContains(t, err, "kind-32 digest mismatch")
}

func TestValidateRuntimeIntegrationRejectsDuplicateReportKey(t *testing.T) {
	root, parents := writeRuntimeIntegrationFixture(t)
	path := parents[0].ReportPath
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	duplicate := []byte(strings.Replace(
		string(raw),
		`"task_id":"V1-068P"`,
		`"task_id":"V1-068P","task_id":"V1-068P"`,
		1,
	))
	if err := os.WriteFile(path, duplicate, 0o600); err != nil {
		t.Fatal(err)
	}

	_, err = validateRuntimeIntegration(root, parents)
	assertIntegrationErrorContains(t, err, "strict JSON duplicate key")
}

func writeRuntimeIntegrationFixture(t *testing.T) (string, []integrationParentSpec) {
	t.Helper()
	root := t.TempDir()
	writeFixtureFile(
		t,
		filepath.Join(root, actorRuntimeOwnerLocator),
		"package actorsrt\n\nconst ActorRuntimeIntegratedDigestHexV1 = \""+
			fixtureIntegratedDigest[:32]+"\" +\n\t\""+fixtureIntegratedDigest[32:]+"\"\n",
	)
	writeFixtureFile(
		t,
		filepath.Join(root, runtimeAllocatorLocator),
		"package runtimeabi\n\nconst MemoryRuntimeActorOwnerContractDigestV1Hex = \""+
			fixtureIntegratedDigest+"\"\n",
	)
	writeFixtureFile(
		t,
		filepath.Join(root, objectDigestLocator),
		"package tobj\n\nconst ObjectContractActorRuntimeIntegratedV1 = 32\n\n"+
			"var objectContractDigestHexV1 = map[int]string{\n"+
			"\tObjectContractActorRuntimeIntegratedV1: \""+fixtureIntegratedDigest+"\",\n}\n",
	)
	writeFixtureFile(
		t,
		filepath.Join(root, objectKindLocator),
		"package tobj\n\nconst ObjectContractActorRuntimeIntegratedV1 uint32 = 32\n",
	)

	outputs := map[string][]byte{
		dispatchPlanLocator:       []byte("dispatch-plan-v2\n"),
		supervisorRegistryLocator: []byte("supervisor-registry\n"),
		supervisorDispatchLocator: []byte("supervisor-dispatch\n"),
		supervisorContractLocator: []byte("supervisor-contract\n"),
		wireGeneratedLocator:      []byte("wire-generated\n"),
		wireSchemaContractLocator: []byte("wire-schema\n"),
	}
	for locator, content := range outputs {
		writeFixtureFile(t, filepath.Join(root, locator), string(content))
	}

	parents := defaultIntegrationParents(root)
	for _, parent := range parents {
		rows := make([]fixtureOutput, 0, len(parent.RequiredOutputs))
		for _, locator := range parent.RequiredOutputs {
			content := outputs[locator]
			digest := sha256.Sum256(content)
			rows = append(rows, fixtureOutput{
				BytesU64: len(content),
				Kind:     "FILE",
				Locator:  locator,
				SHA256:   hex.EncodeToString(digest[:]),
			})
		}
		writeFixtureReport(t, parent.ReportPath, parent.TaskID, rows)
	}
	return root, parents
}

type fixtureOutput struct {
	BytesU64 int    `json:"bytes_u64"`
	Kind     string `json:"kind"`
	Locator  string `json:"locator"`
	SHA256   string `json:"sha256"`
}

type fixtureReport struct {
	EnvelopeRootSHA256    string          `json:"envelope_root_sha256"`
	Outputs               []fixtureOutput `json:"outputs"`
	ProducerIdentity      string          `json:"producer_identity"`
	RunID                 string          `json:"run_id"`
	Schema                string          `json:"schema"`
	ScopedInputRootSHA256 string          `json:"scoped_input_root_sha256"`
	SourceCommit          string          `json:"source_commit"`
	SourceTreeSHA256      string          `json:"source_tree_sha256"`
	SourceWorktreeClean   bool            `json:"source_worktree_clean"`
	TaskID                string          `json:"task_id"`
	Verdict               string          `json:"verdict"`
}

func writeFixtureReport(
	t *testing.T,
	path string,
	taskID string,
	outputs []fixtureOutput,
) {
	t.Helper()
	raw, err := json.Marshal(fixtureReport{
		EnvelopeRootSHA256:    strings.Repeat("1", 64),
		Outputs:               outputs,
		ProducerIdentity:      taskID + "/producer",
		RunID:                 strings.ToLower(taskID) + "-fixture",
		Schema:                evidenceEnvelopeSchema,
		ScopedInputRootSHA256: strings.Repeat("2", 64),
		SourceCommit:          strings.Repeat("3", 40),
		SourceTreeSHA256:      strings.Repeat("4", 64),
		SourceWorktreeClean:   true,
		TaskID:                taskID,
		Verdict:               "PASS",
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, append(raw, '\n'), 0o600); err != nil {
		t.Fatal(err)
	}
}

func rewriteReportTaskID(t *testing.T, path, taskID string) {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var report fixtureReport
	if err := json.Unmarshal(raw, &report); err != nil {
		t.Fatal(err)
	}
	report.TaskID = taskID
	writeFixtureReport(t, path, report.TaskID, report.Outputs)
}

func appendReportOutput(t *testing.T, path, locator string, content []byte, root string) {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var report fixtureReport
	if err := json.Unmarshal(raw, &report); err != nil {
		t.Fatal(err)
	}
	digest := sha256.Sum256(content)
	report.Outputs = append(report.Outputs, fixtureOutput{
		BytesU64: len(content),
		Kind:     "FILE",
		Locator:  locator,
		SHA256:   hex.EncodeToString(digest[:]),
	})
	writeFixtureFile(t, filepath.Join(root, locator), string(content))
	writeFixtureReport(t, path, report.TaskID, report.Outputs)
}

func writeFixtureFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func assertIntegrationErrorContains(t *testing.T, err error, want string) {
	t.Helper()
	if err == nil || !strings.Contains(err.Error(), want) {
		t.Fatalf("error = %v, want text %q", err, want)
	}
}
