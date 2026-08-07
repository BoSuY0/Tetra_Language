package runner

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestConfinementPlanRejectsAmbientAuthorityAndBuildsSortedEnvironment(t *testing.T) {
	t.Parallel()
	executable := filepath.Join(t.TempDir(), "tool")
	if err := os.WriteFile(executable, []byte("bound-tool"), 0o500); err != nil {
		t.Fatal(err)
	}
	digest, err := DigestRegularExecutable(executable)
	if err != nil {
		t.Fatal(err)
	}
	cacheBase, err := os.UserCacheDir()
	if err != nil {
		t.Fatal(err)
	}
	spec := Spec{
		ExecutablePath: executable, Binding: testExecutableBinding(digest), Argv: []string{"tool", "--check"},
		CacheRoot: filepath.Join(cacheBase, "tetra-language", "runner-test", t.Name()), SourceDateEpoch: 1,
		ExtraEnv:         map[string]string{"TETRA_TASK_ID": "V1-001"},
		PerProcessNOFILE: 512, PIDs: 256,
	}
	plan, err := BuildPlan(spec)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(strings.Join(plan.Environment, "\n"), "GIT_CONFIG_GLOBAL=/dev/null") {
		t.Fatalf("environment lacks hermetic Git binding: %v", plan.Environment)
	}
	joined := strings.Join(plan.Environment, "\n")
	if !strings.Contains(joined, "XDG_CACHE_HOME=/task-cache/xdg") || !strings.Contains(joined, "GOCACHE=/task-cache/go-build") || strings.Contains(joined, spec.CacheRoot) {
		t.Fatalf("candidate environment exposes host cache path: %v", plan.Environment)
	}
	for i := 1; i < len(plan.Environment); i++ {
		if plan.Environment[i-1] >= plan.Environment[i] {
			t.Fatalf("environment is not strictly sorted: %q >= %q", plan.Environment[i-1], plan.Environment[i])
		}
	}
	spec.ExtraEnv = map[string]string{"LD_PRELOAD": "/evil.so"}
	if _, err := BuildPlan(spec); ErrorCode(err) != "ENV_UNDECLARED" {
		t.Fatalf("loader override error = %v", err)
	}
	spec.ExtraEnv = map[string]string{"PATH": "/ambient"}
	if _, err := BuildPlan(spec); ErrorCode(err) != "RESERVED_ENV_OVERRIDE" {
		t.Fatalf("PATH override error = %v", err)
	}
}

func TestConfinementPlanRejectsSymlinkDigestAndTmpfsCache(t *testing.T) {
	t.Parallel()
	directory := t.TempDir()
	executable := filepath.Join(directory, "tool")
	if err := os.WriteFile(executable, []byte("bound-tool"), 0o500); err != nil {
		t.Fatal(err)
	}
	digest, _ := DigestRegularExecutable(executable)
	base := Spec{ExecutablePath: executable, Binding: testExecutableBinding(digest), Argv: []string{"tool"}, CacheRoot: filepath.Join(directory, "cache"), SourceDateEpoch: 1, PerProcessNOFILE: 512, PIDs: 256}
	badDigest := base
	badDigest.Binding.ObjectSHA256 = strings.Repeat("0", 64)
	if _, err := BuildPlan(badDigest); ErrorCode(err) != "EXECUTABLE_BINDING_MISMATCH" {
		t.Fatalf("digest mismatch error = %v", err)
	}
	link := filepath.Join(directory, "link")
	if err := os.Symlink(executable, link); err != nil {
		t.Fatal(err)
	}
	badLink := base
	badLink.ExecutablePath = link
	if _, err := BuildPlan(badLink); ErrorCode(err) != "EXECUTABLE_BINDING_MISMATCH" {
		t.Fatalf("symlink error = %v", err)
	}
	badCache := base
	badCache.CacheRoot = "/tmp/tetra-cache"
	if _, err := BuildPlan(badCache); ErrorCode(err) != "CACHE_ROOT_INVALID" {
		t.Fatalf("tmpfs cache error = %v", err)
	}
}

func TestConfinementPlanRequiresClosedExecutableBindingV1(t *testing.T) {
	t.Parallel()
	directory := t.TempDir()
	executable := filepath.Join(directory, "tool")
	if err := os.WriteFile(executable, []byte("bound-tool"), 0o500); err != nil {
		t.Fatal(err)
	}
	digest, err := DigestRegularExecutable(executable)
	if err != nil {
		t.Fatal(err)
	}
	cacheBase, err := os.UserCacheDir()
	if err != nil {
		t.Fatal(err)
	}
	base := Spec{
		ExecutablePath: executable, Binding: testExecutableBinding(digest), Argv: []string{"tool"},
		CacheRoot: filepath.Join(cacheBase, "tetra-language", "runner-test", t.Name()), SourceDateEpoch: 1, PerProcessNOFILE: 512, PIDs: 256,
	}
	if _, err := BuildPlan(base); err != nil {
		t.Fatalf("closed binding rejected: %v", err)
	}
	for name, mutate := range map[string]func(*ExecutableBindingV1){
		"bare binding":                func(binding *ExecutableBindingV1) { *binding = ExecutableBindingV1{} },
		"wrong target":                func(binding *ExecutableBindingV1) { binding.TargetArch = "arm64" },
		"unsorted dependency closure": func(binding *ExecutableBindingV1) { binding.DependencyObjectIDs = []string{"z", "a"} },
		"dynamic without loader":      func(binding *ExecutableBindingV1) { binding.Format = "ELF_DYNAMIC" },
	} {
		t.Run(name, func(t *testing.T) {
			candidate := base
			mutate(&candidate.Binding)
			if _, err := BuildPlan(candidate); ErrorCode(err) != "EXECUTABLE_BINDING_MISMATCH" {
				t.Fatalf("binding error = %v", err)
			}
		})
	}
}

func testExecutableBinding(objectSHA256 string) ExecutableBindingV1 {
	return ExecutableBindingV1{
		ExecutableID: "test-tool", TargetOS: "linux", TargetArch: "x86_64",
		ObjectSHA256: objectSHA256, SourceTreeSHA256: strings.Repeat("1", 64),
		BuildRecipeSHA256: strings.Repeat("2", 64), Format: "ELF_STATIC",
		DependencyObjectIDs: []string{}, SubprocessExecutableIDs: []string{}, ConfigurationObjectIDs: []string{},
		CABundleObjectID: "ca-bundle", CapsuleTreeSHA256: strings.Repeat("3", 64), ProducerReceiptSHA256: strings.Repeat("4", 64),
	}
}
