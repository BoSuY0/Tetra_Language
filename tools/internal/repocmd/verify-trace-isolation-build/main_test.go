package command

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"tetra_language/tools/internal/releasefixture"
)

func TestTraceIsolationBuildELFPropertyRejectsEveryByteMutation(t *testing.T) {
	property := validTraceProperty(1)
	if err := validateTetraELFProperty(property, 1); err != nil {
		t.Fatalf("valid property: %v", err)
	}
	for offset := range property {
		mutated := append([]byte(nil), property...)
		mutated[offset] ^= 1
		if err := validateTetraELFProperty(mutated, 1); err == nil {
			t.Errorf("byte mutation at offset %d was accepted", offset)
		}
	}
	for _, role := range []uint32{0, 7} {
		mutated := validTraceProperty(1)
		binary.LittleEndian.PutUint32(mutated[68:72], role)
		if err := validateTetraELFProperty(mutated, 1); err == nil {
			t.Errorf("out-of-set role %d was accepted", role)
		}
	}
}

func TestTraceIsolationBuildELFPropertyParser(t *testing.T) {
	repo, err := findRepositoryRoot()
	if err != nil {
		t.Fatal(err)
	}
	cc, err := exec.LookPath("cc")
	if err != nil {
		t.Fatalf("required C compiler: %v", err)
	}
	fixture := filepath.Join(repo, filepath.FromSlash(traceFixtureRoot), "trace_role_fixture.S")
	output := filepath.Join(t.TempDir(), "role-4")
	command := exec.Command(cc,
		"-nostdlib", "-static-pie", "-fPIE", "-Wl,--build-id=none,-e,_start",
		"-DTETRA_TRACE_ROLE=4", fixture, "-o", output,
	)
	command.Dir = repo
	command.Env = append(os.Environ(), deterministicEnvironment()...)
	if raw, err := command.CombinedOutput(); err != nil {
		t.Fatalf("compile fixture: %v: %s", err, raw)
	}
	property, err := readExactTetraELFProperty(output)
	if err != nil {
		t.Fatalf("read exact property: %v", err)
	}
	if err := validateTetraELFProperty(property, 4); err != nil {
		t.Fatalf("validate exact property: %v", err)
	}
}

func TestTraceIsolationBuildProjectionMutationRejects(t *testing.T) {
	repo, err := findRepositoryRoot()
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(repo, filepath.FromSlash(traceArchPath))
	document, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, spec := range projectionSpecs {
		projection, err := extractProjection(document, spec.Name)
		if err != nil {
			t.Fatalf("extract %s: %v", spec.Name, err)
		}
		begin := []byte("<!-- BEGIN " + spec.Name + " -->\n```text\n")
		start := bytes.Index(document, begin) + len(begin)
		if start < len(begin) || len(projection) == 0 {
			t.Fatalf("locate %s", spec.Name)
		}
		mutated := append([]byte(nil), document...)
		mutated[start] ^= 1
		mutatedPath := filepath.Join(t.TempDir(), strings.ToLower(spec.Name)+".md")
		if err := os.WriteFile(mutatedPath, mutated, 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := verifyProjections(mutatedPath); err == nil {
			t.Errorf("one-byte mutation of %s was accepted", spec.Name)
		}
	}
}

func TestTraceIsolationBuildMutationCorpusIsClosed(t *testing.T) {
	repo, err := findRepositoryRoot()
	if err != nil {
		t.Fatal(err)
	}
	count, err := verifyMutationCorpus(repo)
	if err != nil {
		t.Fatalf("valid corpus: %v", err)
	}
	if count != 45 {
		t.Fatalf("case count %d, want 45", count)
	}

	source := filepath.Join(repo, filepath.FromSlash(traceFixtureRoot), "mutations.json")
	raw, err := os.ReadFile(source)
	if err != nil {
		t.Fatal(err)
	}
	mutated := bytes.Replace(raw, []byte(`"case_count": 45`), []byte(`"case_count": 44`), 1)
	root := t.TempDir()
	destination := filepath.Join(root, filepath.FromSlash(traceFixtureRoot), "mutations.json")
	if err := os.MkdirAll(filepath.Dir(destination), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(destination, mutated, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := verifyMutationCorpus(root); err == nil {
		t.Fatal("corpus cardinality mutation was accepted")
	}
}

func TestTraceIsolationBuildReceiptRejectsEveryByteMutation(t *testing.T) {
	expected := traceReceiptExpectations{
		ImageRole:      4,
		StarttimeTicks: 0x0102030405060708,
		ExecGeneration: 9,
	}
	digestTargets := []*[32]byte{
		&expected.AuthenticatedAttempt,
		&expected.BuildInputDigest,
		&expected.ExecutableClosureDigest,
		&expected.ELFPropertyDigest,
		&expected.ProcessIdentityDigest,
		&expected.KernelTranscriptDigest,
		&expected.BootNegativeSetDigest,
		&expected.ParentReceiptDigest,
		&expected.ChildLaunchPlanDigest,
		&expected.SeccompLineageDigest,
	}
	for index, target := range digestTargets {
		*target = sha256.Sum256([]byte{byte(index + 1)})
	}
	receipt := validTraceReceipt(expected)
	if _, err := validateTraceIsolationReceipt(receipt, expected); err != nil {
		t.Fatalf("valid receipt: %v", err)
	}
	for offset := range receipt {
		mutated := append([]byte(nil), receipt...)
		mutated[offset] ^= 1
		if _, err := validateTraceIsolationReceipt(mutated, expected); err == nil {
			t.Errorf("receipt byte mutation at offset %d was accepted", offset)
		}
	}
}

func TestTraceIsolationBuildConfigAndPatchMutationsReject(t *testing.T) {
	repo, err := findRepositoryRoot()
	if err != nil {
		t.Fatal(err)
	}
	config, err := os.ReadFile(filepath.Join(repo, filepath.FromSlash(traceConfigPath)))
	if err != nil {
		t.Fatal(err)
	}
	if err := verifyConfigPolicy(config); err != nil {
		t.Fatalf("valid config: %v", err)
	}
	for _, mutation := range [][]byte{
		bytes.Replace(config, []byte("CONFIG_PROC_FS=y"), []byte("# CONFIG_PROC_FS is not set"), 1),
		append(append([]byte(nil), config...), []byte("CONFIG_BPF_EVENTS=y\n")...),
	} {
		if err := verifyConfigPolicy(mutation); err == nil {
			t.Error("config policy mutation was accepted")
		}
	}
	patchPath := filepath.Join(repo, filepath.FromSlash(tracePatchPath))
	patch, err := os.ReadFile(patchPath)
	if err != nil {
		t.Fatal(err)
	}
	mutatedPatch := bytes.ReplaceAll(
		patch,
		[]byte("TETRA_TRACE_HOOK_H26"),
		[]byte("TETRA_TRACE_HOOK_X26"),
	)
	mutationPath := filepath.Join(t.TempDir(), "trace.patch")
	if err := os.WriteFile(mutationPath, mutatedPatch, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := verifyPatchText(mutationPath); err == nil {
		t.Fatal("missing-hook patch mutation was accepted")
	}
}

func TestTraceIsolationBuildScriptRejectsNonDeniedNetwork(t *testing.T) {
	repo, err := findRepositoryRoot()
	if err != nil {
		t.Fatal(err)
	}
	script := filepath.Join(repo, "scripts/release/build-trace-isolation-kernel.sh")
	command := exec.Command("bash", script,
		"--network", "allow", "--double-clean", "--source", "missing", "--out", "missing")
	if err := command.Run(); err == nil {
		t.Fatal("non-denied network policy was accepted")
	}
}

func traceReceiptRoot(t *testing.T) string {
	t.Helper()
	repo, err := findRepositoryRoot()
	if err != nil {
		t.Fatal(err)
	}
	root := releasefixture.Root(t, "control", "roadmap")
	for _, path := range traceBuildInputPaths {
		if !strings.HasPrefix(path, "docs/contracts/release/") {
			releasefixture.Copy(t, repo, root, path)
		}
	}
	return root
}

func TestTraceIsolationBuildSchemasUseExactP74Profile(t *testing.T) {
	repo := traceReceiptRoot(t)
	engine := filepath.Join(repo, "scripts/release/v1_0/p74_exact_draft202012_v1.py")
	schemas := []string{
		"docs/contracts/release/trace-isolation-build.v1.schema.json",
		"docs/contracts/release/trace-isolation-hook-manifest.v1.schema.json",
		"docs/contracts/release/trace-isolation-receipt.v1.schema.json",
	}
	arguments := []string{
		"-c",
		`import importlib.util, json, pathlib, sys
spec = importlib.util.spec_from_file_location("p74_exact", sys.argv[1])
module = importlib.util.module_from_spec(spec)
spec.loader.exec_module(module)
for path in sys.argv[2:]:
    schema = json.loads(pathlib.Path(path).read_text(encoding="utf-8"))
    module._Engine(schema).compile_schema(schema)`,
		engine,
	}
	for _, relative := range schemas {
		arguments = append(arguments, filepath.Join(repo, filepath.FromSlash(relative)))
	}
	command := exec.Command("python3", arguments...)
	if raw, err := command.CombinedOutput(); err != nil {
		t.Fatalf("compile schemas with exact P74 profile: %v: %s", err, raw)
	}
}

func TestTraceIsolationBuildReceiptMatchesSchema(t *testing.T) {
	repo := traceReceiptRoot(t)
	root := t.TempDir()
	write := func(name, contents string) string {
		t.Helper()
		path := filepath.Join(root, name)
		if err := os.WriteFile(path, []byte(contents), 0o600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	source := write("linux-6.18.38.tar.xz", "pinned source fixture")
	kernel := write("bzImage", "kernel image")
	initramfs := write("initramfs.cpio", "initramfs")
	manifest := write("hook-manifest.json", "{}\n")
	config := filepath.Join(repo, filepath.FromSlash(traceConfigPath))
	output := filepath.Join(root, "trace-isolation-build.json")
	binding := toolchainBinding{
		Path:      toolchainLockPath,
		SHA256:    strings.Repeat("1", 64),
		LockID:    strings.Repeat("2", 64),
		LaneKind:  "LINUX_TRACE_KERNEL_NATIVE",
		LaneRowID: strings.Repeat("3", 64),
	}
	if err := writeBuildReceipt(buildReceiptOptions{
		Repo:             repo,
		Source:           source,
		Output:           output,
		OutputPrefix:     "reports/v1_0/security/trace-isolation-build",
		KernelA:          kernel,
		KernelB:          kernel,
		InitramfsA:       initramfs,
		InitramfsB:       initramfs,
		ConfigA:          config,
		ConfigB:          config,
		ManifestA:        manifest,
		ManifestB:        manifest,
		StaticResult:     staticResult{Projections: append([]projectionResult(nil), projectionSpecs...)},
		ToolchainBinding: &binding,
	}); err != nil {
		t.Fatalf("write build receipt: %v", err)
	}
	raw, err := os.ReadFile(output)
	if err != nil {
		t.Fatal(err)
	}
	var receipt buildReceipt
	if err := json.Unmarshal(raw, &receipt); err != nil {
		t.Fatalf("decode build receipt: %v", err)
	}
	if receipt.KernelSource.ArchiveBytes != int64(len("pinned source fixture")) {
		t.Fatalf("source byte count %d", receipt.KernelSource.ArchiveBytes)
	}
	if len(receipt.Inputs) != 19 || len(receipt.Inputs) != len(traceBuildInputPaths) {
		t.Fatalf("build input count %d, want exact 19-file closure", len(receipt.Inputs))
	}
	for ordinal, expected := range traceBuildInputPaths {
		if receipt.Inputs[ordinal].Ordinal != ordinal || receipt.Inputs[ordinal].Path != expected {
			t.Fatalf(
				"build input %d is %+v, want path %s",
				ordinal,
				receipt.Inputs[ordinal],
				expected,
			)
		}
	}
	engine := filepath.Join(repo, "scripts/release/v1_0/p74_exact_draft202012_v1.py")
	schema := filepath.Join(repo, "docs/contracts/release/trace-isolation-build.v1.schema.json")
	command := exec.Command("python3", "-c", `import importlib.util, json, pathlib, sys
spec = importlib.util.spec_from_file_location("p74_exact", sys.argv[1])
module = importlib.util.module_from_spec(spec)
spec.loader.exec_module(module)
schema = json.loads(pathlib.Path(sys.argv[2]).read_text(encoding="utf-8"))
instance = json.loads(pathlib.Path(sys.argv[3]).read_text(encoding="utf-8"))
module.validate_schema_and_instance(schema, instance)`, engine, schema, output)
	if raw, err := command.CombinedOutput(); err != nil {
		t.Fatalf("validate build receipt with exact P74 engine: %v: %s", err, raw)
	}
}

func validTraceProperty(role uint32) []byte {
	property := make([]byte, tetraTraceELFNoteBytes)
	binary.LittleEndian.PutUint32(property[0:4], 6)
	binary.LittleEndian.PutUint32(property[4:8], tetraTraceELFDescriptorSize)
	binary.LittleEndian.PutUint32(property[8:12], tetraTraceELFNoteType)
	copy(property[12:20], []byte{'T', 'E', 'T', 'R', 'A', 0, 0, 0})
	binary.LittleEndian.PutUint32(property[20:24], 1)
	binary.LittleEndian.PutUint32(property[24:28], tetraTraceELFDescriptorSize)
	binary.LittleEndian.PutUint64(property[28:36], 7)
	copy(property[36:68], tetraTraceSemanticDigest)
	binary.LittleEndian.PutUint32(property[68:72], role)
	binary.LittleEndian.PutUint32(property[72:76], 1)
	return property
}

func validTraceReceipt(expected traceReceiptExpectations) []byte {
	receipt := make([]byte, traceIsolationReceiptBytes)
	copy(receipt[0:16], traceIsolationReceiptMagic)
	binary.LittleEndian.PutUint32(receipt[16:20], traceIsolationReceiptBytes)
	binary.LittleEndian.PutUint32(receipt[20:24], 1)
	binary.LittleEndian.PutUint32(receipt[24:28], expected.ImageRole)
	binary.LittleEndian.PutUint32(receipt[28:32], 31)
	for _, item := range []struct {
		offset int
		value  *[32]byte
	}{
		{32, &expected.AuthenticatedAttempt},
		{64, &expected.BuildInputDigest},
		{96, &expected.ExecutableClosureDigest},
		{128, &expected.ELFPropertyDigest},
		{160, &expected.ProcessIdentityDigest},
		{192, &expected.KernelTranscriptDigest},
		{224, &expected.BootNegativeSetDigest},
		{256, &expected.ParentReceiptDigest},
		{288, &expected.ChildLaunchPlanDigest},
		{320, &expected.SeccompLineageDigest},
	} {
		copy(receipt[item.offset:item.offset+32], item.value[:])
	}
	binary.LittleEndian.PutUint64(receipt[384:392], expected.StarttimeTicks)
	binary.LittleEndian.PutUint64(receipt[392:400], expected.ExecGeneration)
	binary.LittleEndian.PutUint32(receipt[400:404], 1)
	binary.LittleEndian.PutUint32(receipt[412:416], 1)
	selfHash := sha256.New()
	selfHash.Write([]byte("tetra.trace-isolation.receipt.v1\x00"))
	selfHash.Write(receipt)
	copy(receipt[352:384], selfHash.Sum(nil))
	return receipt
}
