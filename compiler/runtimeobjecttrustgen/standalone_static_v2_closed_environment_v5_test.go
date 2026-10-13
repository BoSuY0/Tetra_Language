package runtimeobjecttrustgen

import (
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func standaloneStaticFixtureDirectoryV5(t *testing.T, root string) string {
	t.Helper()
	parent := os.Getenv("TMPDIR")
	if standaloneStaticRequireCachePathV2(root, parent) != nil {
		parent = filepath.Join(root, ".cache")
	}
	if err := os.MkdirAll(parent, 0700); err != nil {
		t.Fatal(err)
	}
	directory, err := os.MkdirTemp(parent, "rtm-v2-work-test-*")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		// Go extracts module directories read-only. Only this private fixture
		// gets write permission for removal; WalkDir does not follow symlinks.
		err := filepath.WalkDir(directory, func(path string, entry fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if entry.IsDir() {
				return os.Chmod(path, 0700)
			}
			return nil
		})
		if err != nil {
			t.Errorf("prepare private generator fixture cleanup: %v", err)
			return
		}
		if err := os.RemoveAll(directory); err != nil {
			t.Errorf("remove private generator fixture: %v", err)
		}
	})
	return directory
}

func standaloneStaticClosedEnvironmentV5(t *testing.T, directory string) {
	t.Helper()
	for name, value := range map[string]string{
		"GOOS": "linux", "GOARCH": "amd64", "GOAMD64": "v1", "CGO_ENABLED": "0",
		"GOEXPERIMENT": "nodwarf5", "GOFLAGS": "-p=1", "GOTOOLCHAIN": "local",
		"GOPROXY": "off", "GOENV": "off", "GOSUMDB": "off", "GOTELEMETRY": "off",
	} {
		t.Setenv(name, value)
	}
	for name, relative := range map[string]string{
		"GOCACHE": "gocache", "GOTMPDIR": "gotmp", "TMPDIR": "tmp",
		"GOMODCACHE": "gomodcache", "GOPATH": "gopath",
	} {
		path := filepath.Join(directory, relative)
		if err := os.MkdirAll(path, 0700); err != nil {
			t.Fatal(err)
		}
		t.Setenv(name, path)
	}
}

func standaloneStaticFixtureEnvV5(overrides map[string]string) []string {
	var result []string
	for _, value := range os.Environ() {
		name, _, _ := strings.Cut(value, "=")
		if _, replaced := overrides[name]; !replaced {
			result = append(result, value)
		}
	}
	for name, value := range overrides {
		result = append(result, name+"="+value)
	}
	return result
}

func standaloneStaticFixtureSeedV5(t *testing.T) string {
	t.Helper()
	seed := os.Getenv("TETRA_STANDALONE_STATIC_V2_SEED_CACHE")
	if seed == "" {
		command := exec.Command(filepath.Join(runtime.GOROOT(), "bin", "go"), "env", "GOMODCACHE")
		command.Env = standaloneStaticFixtureEnvV5(map[string]string{
			"GOENV": "off", "GOFLAGS": "-p=1", "GOWORK": "off",
			"GOTOOLCHAIN": "local", "GOEXPERIMENT": "nodwarf5", "CGO_ENABLED": "0",
		})
		output, err := command.CombinedOutput()
		if err != nil {
			t.Fatalf("locate pinned local generator seed: %v: %s", err, output)
		}
		seed = strings.TrimSpace(string(output))
	}
	info, err := os.Stat(filepath.Join(seed, "cache", "download"))
	if !filepath.IsAbs(seed) || err != nil || !info.IsDir() {
		t.Fatalf("generator fixture requires a local module seed: %q: %v", seed, err)
	}
	return seed
}

func standaloneStaticPrefillFixtureV5(t *testing.T, root, work, overlay, seed string) {
	t.Helper()
	for _, args := range [][]string{
		{"list", "-mod=readonly", "-overlay=" + overlay, "-m", "all"},
		{"list", "-mod=readonly", "-overlay=" + overlay, "-deps", "-buildvcs=false",
			"./compiler/cmd/generate-runtime-object-trust-standalone-static-v2-internal", "./compiler"},
	} {
		command := exec.Command(filepath.Join(runtime.GOROOT(), "bin", "go"), args...)
		command.Dir = root
		command.Env = standaloneStaticFixtureEnvV5(map[string]string{
			"GOWORK": work, "GO111MODULE": "on", "GOPROXY": "file://" + seed + "/cache/download",
			"GONOPROXY": "none", "GONOSUMDB": "none", "GOPRIVATE": "none",
		})
		if output, err := command.CombinedOutput(); err != nil {
			t.Fatalf("offline generator fixture preflight: %v: %s", err, output)
		}
	}
}

func TestStandaloneStaticV2ClosedFixtureEstablishesRequiredEnvironmentV5(t *testing.T) {
	for _, test := range []struct {
		name, flags, proxy, goenv string
	}{
		{"canonical-gate", "-buildvcs=false", "", ""},
		{"foreign-selection", "-tags=forged", "https://unapproved.invalid", "off"},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Setenv("GOFLAGS", test.flags)
			t.Setenv("GOPROXY", test.proxy)
			t.Setenv("GOENV", test.goenv)
			root := repositoryRootForGeneratorTest(t)
			directory := standaloneStaticSourceViewTestV2(t, root)
			if err := RequireStandaloneStaticOuterWorkspaceV2(root); err != nil {
				t.Fatalf("fixture did not establish the closed generator environment: %v", err)
			}
			for _, name := range []string{"GOCACHE", "GOTMPDIR", "TMPDIR", "GOMODCACHE", "GOPATH"} {
				if !strings.HasPrefix(os.Getenv(name), directory+string(filepath.Separator)) {
					t.Fatalf("fixture left %s outside its private directory", name)
				}
			}
			for _, setting := range []struct{ name, value string }{
				{"GOFLAGS", "-tags=forged"}, {"GOPROXY", "https://unapproved.invalid"},
				{"GOENV", ""},
			} {
				t.Run(setting.name, func(t *testing.T) {
					t.Setenv(setting.name, setting.value)
					want := "standalone static V2: unsupported " + setting.name + "=\"" +
						setting.value + "\""
					if err := standaloneStaticBuildEnvironmentV2(root); err == nil || err.Error() != want {
						t.Fatalf("production environment refusal = %v, want %q", err, want)
					}
				})
			}
		})
	}
}
