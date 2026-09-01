package controller

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestBootstrapProducerAndCaptureBindCleanSourceAndRawEvidence(t *testing.T) {
	t.Parallel()
	repo := bootstrapFixtureRepository(t)
	outside := t.TempDir()
	rawRoot := filepath.Join(outside, "raw")
	if err := os.Mkdir(rawRoot, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(rawRoot, "vm-positive.stdout"), []byte("PASS\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(rawRoot, "v1-authority-manifest.v29.json"), []byte("{}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	receiptPath := filepath.Join(rawRoot, ProvisionalReceiptFilename)
	receipt, err := ExecuteBootstrapTask(context.Background(), BootstrapTaskOptions{
		RepoRoot: repo, GitPath: "/usr/bin/git", TaskID: "WK-EXE-02",
		PrivateStage: filepath.Join(outside, "stage"), ProvisionalReceipt: receiptPath,
	})
	if err != nil {
		t.Fatal(err)
	}
	if receipt.TaskID != "WK-EXE-02" || len(receipt.Outputs) != len(WKEXE02OutputLocators()) {
		t.Fatalf("provisional receipt = %+v", receipt)
	}
	out := filepath.Join(
		repo,
		".workflow/tetra-v1-roadmap-ultra-rearchitecture/execution-kernel/wk-exe-02-controller-replay.v1.json",
	)
	envelope, err := CaptureBootstrap(context.Background(), CaptureBootstrapOptions{
		RepoRoot: repo, GitPath: "/usr/bin/git", TaskID: "WK-EXE-02", RawRoot: rawRoot,
		Out: out, Argv: []string{"capture-bootstrap", "--task", "WK-EXE-02", "--raw-root", rawRoot, "--out", filepath.ToSlash(out)},
	})
	if err != nil {
		t.Fatal(err)
	}
	if envelope.Verdict != "PASS" || !envelope.SourceWorktreeClean ||
		len(envelope.Outputs) != len(WKEXE02OutputLocators()) {
		t.Fatalf("evidence envelope = %+v", envelope)
	}
	encoded, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	var decoded EvidenceEnvelopeV1
	if err := json.Unmarshal(encoded, &decoded); err != nil {
		t.Fatal(err)
	}
	if err := ValidateEvidenceEnvelopeRoot(decoded); err != nil {
		t.Fatal(err)
	}
}

func TestBootstrapProducerLoadsFutureTaskContractFromCanonicalTaskIO(t *testing.T) {
	t.Parallel()
	repo := bootstrapFixtureRepository(t)
	addFutureBootstrapTask(t, repo)
	outside := t.TempDir()
	rawRoot := filepath.Join(outside, "raw")
	if err := os.Mkdir(rawRoot, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(rawRoot, "v1-authority-manifest.v29.json"), []byte("{}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	receipt, err := ExecuteBootstrapTask(context.Background(), BootstrapTaskOptions{
		RepoRoot: repo, GitPath: "/usr/bin/git", TaskID: "WK-EXE-03",
		PrivateStage:       filepath.Join(outside, "stage"),
		ProvisionalReceipt: filepath.Join(rawRoot, ProvisionalReceiptFilename),
	})
	if err != nil {
		t.Fatal(err)
	}
	if receipt.Schema != "tetra.v1.bootstrap-provisional-receipt.v1" {
		t.Fatalf("receipt schema = %q", receipt.Schema)
	}
	if receipt.TaskID != "WK-EXE-03" || len(receipt.Outputs) != 1 {
		t.Fatalf("future receipt = %+v", receipt)
	}
	if got := receipt.Outputs[0]; got.Locator != "tools/internal/v1roadmapexec/enginea" ||
		got.Kind != "TREE" {
		t.Fatalf("future output = %+v", got)
	}
	out := filepath.Join(
		repo,
		".workflow/tetra-v1-roadmap-ultra-rearchitecture/execution-kernel/wk-exe-03-capture.json",
	)
	envelope, err := CaptureBootstrap(context.Background(), CaptureBootstrapOptions{
		RepoRoot: repo, GitPath: "/usr/bin/git", TaskID: "WK-EXE-03", RawRoot: rawRoot,
		Out: out, Argv: []string{"capture-bootstrap", "--task", "WK-EXE-03"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if envelope.TaskID != "WK-EXE-03" || envelope.Outputs[0] != receipt.Outputs[0] {
		t.Fatalf("future envelope = %+v", envelope)
	}
}

func TestBootstrapProducerStagesCanonicalFileOutput(t *testing.T) {
	t.Parallel()
	repo := bootstrapFixtureRepository(t)
	addFutureBootstrapTask(t, repo)
	file := filepath.Join(repo, "tools", "roadmapexec", "future_test.py")
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte("print('ok')\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	manifest := bootstrapTaskIOFixture("WK-EXE-05", []bootstrapFixturePath{
		{Locator: "tools/roadmapexec/future_test.py", Kind: "file", Role: "new", Access: "write"},
	})
	writeBootstrapTaskIOFixture(t, repo, manifest)
	command(t, repo, "/usr/bin/git", "add", ".")
	command(t, repo, "/usr/bin/git", "commit", "-q", "-m", "add file task")
	receipt, err := ExecuteBootstrapTask(context.Background(), BootstrapTaskOptions{
		RepoRoot: repo, GitPath: "/usr/bin/git", TaskID: "WK-EXE-05",
		PrivateStage:       filepath.Join(t.TempDir(), "stage"),
		ProvisionalReceipt: filepath.Join(t.TempDir(), ProvisionalReceiptFilename),
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(receipt.Outputs) != 1 || receipt.Outputs[0].Kind != "FILE" ||
		receipt.Outputs[0].BytesU64 != "12" {
		t.Fatalf("file output receipt = %+v", receipt.Outputs)
	}
}

func TestBootstrapProfileBindingsUseCanonicalTaskSpecificDestinationSet(t *testing.T) {
	contract := bootstrapTaskContract{
		taskID:                "WK-EXE-04",
		resourceProfile:       "campaign",
		networkDestinationSet: "campaign-loopback-v1",
	}
	bindings := profileBindings(contract, strings.Repeat("a", 64))
	want := map[string]string{
		"campaign": digestValue("campaign"),
		"network-destination-set:campaign-loopback-v1": digestValue("campaign-loopback-v1"),
		"P44-fd-capacity-profile-v1":                   strings.Repeat("a", 64),
	}
	if len(bindings) != len(want) {
		t.Fatalf("bindings = %+v", bindings)
	}
	for _, binding := range bindings {
		if want[binding.ID] != binding.SHA256 {
			t.Fatalf("binding = %+v", binding)
		}
	}
}

func TestBootstrapContractLoadsTaskSpecificDestinationSet(t *testing.T) {
	repo := bootstrapFixtureRepository(t)
	writeBootstrapTaskIOFixture(
		t,
		repo,
		bootstrapTaskIOFixture(
			"WK-EXE-04",
			[]bootstrapFixturePath{
				{
					Locator: "tools/internal/v1roadmapexec/broker",
					Kind:    "directory",
					Role:    "new",
					Access:  "write",
				},
			},
		),
	)
	contract, err := loadBootstrapTaskContract(repo, "WK-EXE-04")
	if err != nil {
		t.Fatal(err)
	}
	if contract.resourceProfile != "campaign" ||
		contract.networkDestinationSet != "campaign-loopback-v1" {
		t.Fatalf(
			"contract profiles = %q/%q",
			contract.resourceProfile,
			contract.networkDestinationSet,
		)
	}
}

func TestBootstrapCaptureRejectsDirtySourceAndSymlinkedOutput(t *testing.T) {
	t.Parallel()
	t.Run("dirty", func(t *testing.T) {
		repo := bootstrapFixtureRepository(t)
		if err := os.WriteFile(filepath.Join(repo, "dirty.txt"), []byte("dirty"), 0o600); err != nil {
			t.Fatal(err)
		}
		out := filepath.Join(
			repo,
			".workflow/tetra-v1-roadmap-ultra-rearchitecture/execution-kernel/wk-exe-02-controller-replay.v1.json",
		)
		_, err := CaptureBootstrap(
			context.Background(),
			CaptureBootstrapOptions{
				RepoRoot: repo,
				GitPath:  "/usr/bin/git",
				TaskID:   "WK-EXE-02",
				RawRoot:  t.TempDir(),
				Out:      out,
				Argv:     []string{"capture-bootstrap"},
			},
		)
		if err == nil || !strings.Contains(err.Error(), "clean") {
			t.Fatalf("dirty capture error = %v", err)
		}
	})
	t.Run("symlink", func(t *testing.T) {
		repo := bootstrapFixtureRepository(t)
		link := filepath.Join(repo, "tools/internal/v1roadmapexec/controller/link")
		if err := os.Symlink("controller.go", link); err != nil {
			t.Fatal(err)
		}
		command(t, repo, "/usr/bin/git", "add", ".")
		command(t, repo, "/usr/bin/git", "commit", "-m", "add link")
		_, err := ExecuteBootstrapTask(
			context.Background(),
			BootstrapTaskOptions{
				RepoRoot:           repo,
				GitPath:            "/usr/bin/git",
				TaskID:             "WK-EXE-02",
				PrivateStage:       filepath.Join(t.TempDir(), "stage"),
				ProvisionalReceipt: filepath.Join(t.TempDir(), "receipt.json"),
			},
		)
		if err == nil || !strings.Contains(err.Error(), "symlink") {
			t.Fatalf("symlink producer error = %v", err)
		}
	})
}

func TestTreeV2DigestRejectsWritableHardlinksAndBindsExecutableMode(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	file := filepath.Join(root, "tool")
	if err := os.WriteFile(file, []byte("binary"), 0o644); err != nil {
		t.Fatal(err)
	}
	plain, size, err := digestTree(root)
	if err != nil || size != 6 {
		t.Fatalf("plain digest = %s/%d, %v", plain, size, err)
	}
	if err := os.Chmod(file, 0o755); err != nil {
		t.Fatal(err)
	}
	executable, _, err := digestTree(root)
	if err != nil {
		t.Fatal(err)
	}
	if executable == plain {
		t.Fatal("TREE_V2 digest did not bind executable mode class")
	}
	if err := os.Link(file, filepath.Join(root, "alias")); err != nil {
		t.Fatal(err)
	}
	if _, _, err := digestTree(root); err == nil || !strings.Contains(err.Error(), "hardlink") {
		t.Fatalf("hardlink digest error = %v", err)
	}
}

func TestTreeV2DigestMatchesIndependentFramingVector(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, "dir"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "dir", "a"), []byte("abc"), 0o644); err != nil {
		t.Fatal(err)
	}
	digest, size, err := digestTree(root)
	if err != nil {
		t.Fatal(err)
	}
	const independentlyComputed = "1bf9dc366fef1618043a6ed4d062699cda9d3e905428008a74e84fb47d462739"
	if digest != independentlyComputed || size != 3 {
		t.Fatalf("TREE_V2 = %s/%d, want %s/3", digest, size, independentlyComputed)
	}
}

func bootstrapFixtureRepository(t *testing.T) string {
	t.Helper()
	repo := t.TempDir()
	for _, locator := range WKEXE02OutputLocators() {
		path := filepath.Join(repo, filepath.FromSlash(locator), "fixture.go")
		if strings.HasSuffix(locator, "v1-roadmap-exec") {
			path = filepath.Join(repo, filepath.FromSlash(locator), "main.go")
		}
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("package fixture\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for _, path := range WKEXE02BindingPaths() {
		full := filepath.Join(repo, filepath.FromSlash(path))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(path+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	writeBootstrapTaskIOFixture(t, repo, bootstrapTaskIOFixture("WK-EXE-02", nil))
	command(t, repo, "/usr/bin/git", "init", "-q")
	command(t, repo, "/usr/bin/git", "config", "user.name", "Tetra Test")
	command(t, repo, "/usr/bin/git", "config", "user.email", "tetra@example.invalid")
	command(t, repo, "/usr/bin/git", "add", ".")
	command(t, repo, "/usr/bin/git", "commit", "-q", "-m", "fixture")
	return repo
}

type bootstrapFixturePath struct {
	Locator string `json:"locator"`
	Kind    string `json:"kind"`
	Role    string `json:"role"`
	Access  string `json:"access"`
}

func bootstrapTaskIOFixture(taskID string, extra []bootstrapFixturePath) []byte {
	captureLocator := ".workflow/tetra-v1-roadmap-ultra-rearchitecture/execution-kernel/" + strings.ToLower(
		taskID,
	) + "-capture.json"
	if taskID == "WK-EXE-02" {
		captureLocator = ".workflow/tetra-v1-roadmap-ultra-rearchitecture/execution-kernel/wk-exe-02-controller-replay.v1.json"
	} else if taskID == "WK-EXE-06" {
		captureLocator = ".workflow/tetra-v1-roadmap-ultra-rearchitecture/execution-kernel/bootstrap-trust-bundle.v2.json"
	}
	captureRole := "generated"
	if taskID == "WK-EXE-06" {
		captureRole = "capture_output"
	}
	paths := []bootstrapFixturePath{
		{Locator: captureLocator, Kind: "file", Role: captureRole, Access: "write"},
	}
	if taskID == "WK-EXE-02" {
		for _, locator := range WKEXE02OutputLocators() {
			paths = append(
				paths,
				bootstrapFixturePath{
					Locator: locator,
					Kind:    "directory",
					Role:    "new",
					Access:  "write",
				},
			)
		}
	}
	paths = append(paths, extra...)
	payload := struct {
		Schema         string `json:"schema"`
		BootstrapTasks []struct {
			TaskID                string                 `json:"task_id"`
			ResourceProfile       string                 `json:"resource_profile"`
			NetworkDestinationSet string                 `json:"network_destination_set"`
			Paths                 []bootstrapFixturePath `json:"paths"`
			Commands              []struct {
				Class string   `json:"class"`
				Argv  []string `json:"argv"`
			} `json:"commands"`
		} `json:"bootstrap_tasks"`
	}{Schema: "tetra.v1.roadmap.task-io.v29"}
	row := struct {
		TaskID                string                 `json:"task_id"`
		ResourceProfile       string                 `json:"resource_profile"`
		NetworkDestinationSet string                 `json:"network_destination_set"`
		Paths                 []bootstrapFixturePath `json:"paths"`
		Commands              []struct {
			Class string   `json:"class"`
			Argv  []string `json:"argv"`
		} `json:"commands"`
	}{TaskID: taskID, ResourceProfile: "campaign", NetworkDestinationSet: bootstrapFixtureDestinationSet(taskID), Paths: paths}
	row.Commands = append(row.Commands, struct {
		Class string   `json:"class"`
		Argv  []string `json:"argv"`
	}{Class: "capture_producer", Argv: []string{"tool", "capture-bootstrap", "--task", taskID, "--raw-root", "raw", "--out", paths[0].Locator}})
	payload.BootstrapTasks = append(payload.BootstrapTasks, row)
	encoded, _ := json.Marshal(payload)
	return append(encoded, '\n')
}

func bootstrapFixtureDestinationSet(taskID string) string {
	if taskID == "WK-EXE-04" || taskID == "WK-EXE-05" || taskID == "WK-EXE-06" {
		return "campaign-loopback-v1"
	}
	return "none"
}

func TestExecuteBootstrapTaskStagesWKEXE06MutationHarnessClosure(t *testing.T) {
	repo := bootstrapFixtureRepository(t)
	harness := filepath.Join(repo, mutationHarnessLocator)
	if err := os.MkdirAll(filepath.Dir(harness), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(harness, []byte("print('closed harness')\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	corpus := filepath.Join(repo, mutationCorpusLocator)
	if err := os.MkdirAll(filepath.Dir(corpus), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(corpus, []byte("{}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	worker := filepath.Join(repo, "tools/roadmapexec/mutation-corpus/recovery_worker.go")
	if err := os.MkdirAll(filepath.Dir(worker), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(worker, []byte("package main\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	frozen := filepath.Join(repo, "verification/frozen.json")
	if err := os.MkdirAll(filepath.Dir(frozen), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(frozen, []byte("{}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	writeBootstrapTaskIOFixture(t, repo, bootstrapTaskIOFixture("WK-EXE-06", []bootstrapFixturePath{
		{
			Locator: "verification/frozen.json",
			Kind:    "file",
			Role:    "capture_member",
			Access:  "write",
		},
		{Locator: mutationCorpusLocator, Kind: "file", Role: "generated", Access: "read"},
		{Locator: mutationHarnessLocator, Kind: "file", Role: "generated", Access: "read"},
	}))
	command(t, repo, "/usr/bin/git", "add", ".")
	command(t, repo, "/usr/bin/git", "commit", "-q", "-m", "add freeze fixture")
	stage := filepath.Join(t.TempDir(), "stage")
	receipt := filepath.Join(t.TempDir(), "receipt.json")
	if _, err := ExecuteBootstrapTask(context.Background(), BootstrapTaskOptions{RepoRoot: repo, GitPath: "/usr/bin/git", TaskID: "WK-EXE-06", PrivateStage: stage, ProvisionalReceipt: receipt}); err != nil {
		t.Fatal(err)
	}
	staged, err := os.ReadFile(filepath.Join(stage, filepath.FromSlash(mutationHarnessLocator)))
	if err != nil {
		t.Fatalf("staged mutation harness: %v", err)
	}
	if string(staged) != "print('closed harness')\n" {
		t.Fatalf("staged harness = %q", staged)
	}
	for locator, want := range map[string]string{
		mutationCorpusLocator: "{}\n",
		"tools/roadmapexec/mutation-corpus/recovery_worker.go": "package main\n",
	} {
		staged, err := os.ReadFile(filepath.Join(stage, filepath.FromSlash(locator)))
		if err != nil {
			t.Fatalf("staged %s: %v", locator, err)
		}
		if string(staged) != want {
			t.Fatalf("staged %s = %q", locator, staged)
		}
	}
}

func writeBootstrapTaskIOFixture(t *testing.T, repo string, content []byte) {
	t.Helper()
	path := filepath.Join(repo, "docs/contracts/release/v1-roadmap-task-io.v29.json")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, content, 0o644); err != nil {
		t.Fatal(err)
	}
}

func addFutureBootstrapTask(t *testing.T, repo string) {
	t.Helper()
	path := filepath.Join(repo, "tools/internal/v1roadmapexec/enginea", "engine.go")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("package enginea\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	writeBootstrapTaskIOFixture(t, repo, bootstrapTaskIOFixture("WK-EXE-03", []bootstrapFixturePath{
		{
			Locator: "tools/internal/v1roadmapexec/enginea",
			Kind:    "directory",
			Role:    "new",
			Access:  "write",
		},
	}))
	command(t, repo, "/usr/bin/git", "add", ".")
	command(t, repo, "/usr/bin/git", "commit", "-q", "-m", "add future task")
}

func command(t *testing.T, dir, name string, argv ...string) {
	t.Helper()
	cmd := exec.Command(name, argv...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GIT_CONFIG_NOSYSTEM=1", "HOME="+t.TempDir())
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%s %q: %v: %s", name, argv, err, output)
	}
}
