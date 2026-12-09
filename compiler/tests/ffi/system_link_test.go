package compiler_test

import (
	"debug/elf"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"tetra_language/compiler"
	"tetra_language/compiler/tests/testkit"
)

func TestSystemLinkerCallsCAndReadsExternalData(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("Linux AMD64 system compiler required")
	}
	cc, err := exec.LookPath("cc")
	if err != nil {
		t.Skip("system C compiler unavailable")
	}
	work := t.TempDir()
	fixtures := testkit.RepoPath(t, "compiler", "testdata", "ffi")
	object := filepath.Join(work, "probe.o")
	archive := filepath.Join(work, "libprobe.a")
	compile := exec.CommandContext(t.Context(), cc, "-fPIC", "-c",
		filepath.Join(fixtures, "system_link.c"), "-o", object)
	compile.Env = append(compile.Environ(), "TMPDIR="+work)
	if result, err := compile.CombinedOutput(); err != nil {
		t.Fatalf("build C input: %v\n%s", err, result)
	}
	if ar, err := exec.LookPath("ar"); err == nil {
		cmd := exec.CommandContext(t.Context(), ar, "rcs", archive, object)
		if result, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("archive C input: %v\n%s", err, result)
		}
	}
	for _, c := range []struct {
		tool string
		opt  compiler.BuildOptions
	}{
		{"cc", compiler.BuildOptions{NativeLinkObjects: []string{object}}},
		{"ld.lld", compiler.BuildOptions{Linker: "lld",
			Libraries: []string{"probe"}, LibraryPaths: []string{work}}},
		{"ld", compiler.BuildOptions{Linker: "ld", NoStdlib: true,
			NativeLinkObjects: []string{object},
			LinkerScript:      filepath.Join(fixtures, "native_section.ld")}},
	} {
		t.Run(c.tool, func(t *testing.T) {
			if _, err := exec.LookPath(c.tool); err != nil {
				t.Skip(err)
			}
			opt := c.opt
			if len(opt.Libraries) != 0 {
				if _, err := os.Stat(archive); os.IsNotExist(err) {
					t.Skip("system archiver unavailable")
				}
			}
			opt.Jobs = 1
			out := filepath.Join(work, c.tool+".exe")
			stats, err := compiler.BuildFileWithStatsOpt(filepath.Join(fixtures, "system_link.tetra"),
				out, "linux-x64", opt)
			if err != nil {
				t.Fatal(err)
			}
			if stats.NativeArtifactISARequirement != "opaque" {
				t.Fatal("system-linked code must not receive a Tetra artifact attestation")
			}
			if result, err := exec.CommandContext(t.Context(), out).CombinedOutput(); err != nil {
				t.Fatalf("run %s result: %v\n%s", c.tool, err, result)
			}
			if opt.LinkerScript != "" {
				image, err := elf.Open(out)
				if err != nil {
					t.Fatal(err)
				}
				defer image.Close()
				if image.Section(".probe") == nil {
					t.Fatal("linker script did not add the probe section")
				}
			}
		})
	}
}

func TestSystemLinkRejectsTrustedRuntimeOptions(t *testing.T) {
	input := testkit.RepoPath(t, "examples", "cli", "ffi", "c_boundary.tetra")
	output := filepath.Join(t.TempDir(), "must-not-write")
	tests := []struct {
		opt  compiler.BuildOptions
		want string
	}{
		{compiler.BuildOptions{Linker: "cc", RuntimeObjectPath: "private.tobj"}, "authenticated"},
		{compiler.BuildOptions{Linker: "internal", Libraries: []string{"m"}}, "system linker"},
		{compiler.BuildOptions{Libraries: []string{"-Wl,@"}}, "invalid library name"},
	}
	for _, test := range tests {
		_, err := compiler.BuildFileWithStatsOpt(input, output, "linux-x64", test.opt)
		if err == nil || !strings.Contains(err.Error(), test.want) {
			t.Fatalf("got %v, want %q", err, test.want)
		}
		if _, err := os.Stat(output); !os.IsNotExist(err) {
			t.Fatalf("rejected build must not create its output: %v", err)
		}
	}
}

func TestSystemLinkReleaseCacheKeepsReachableExports(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("Linux AMD64 system compiler required")
	}
	if _, err := exec.LookPath("cc"); err != nil {
		t.Skip("system C compiler unavailable")
	}
	root := t.TempDir()
	testkit.WriteFiles(t, root, map[string]string{
		"shared.t4": `module shared
extern "C":
    func getpid() -> c_int
pub func first() -> Int
uses link:
    unsafe:
        let pid = getpid()
        if pid > 0:
            return 11
    return 1
pub func second() -> Int
uses link:
    unsafe:
        let pid = getpid()
        if pid > 0:
            return 22
    return 2
`,
		"first.t4": `module first
import shared
func main() -> Int
uses link:
    return shared.first()
`,
		"second.t4": `module second
import shared
func main() -> Int
uses link:
    return shared.second()
`,
	})
	options := compiler.BuildOptions{Jobs: 1, Linker: "cc", ReleaseOptimize: true}
	for _, fixture := range []struct {
		name     string
		code     int
		cacheHit bool
	}{{"first", 11, false}, {"second", 22, false}, {"second", 22, true}} {
		input := filepath.Join(root, fixture.name+".t4")
		output := filepath.Join(root, fixture.name+".exe")
		stats, err := compiler.BuildFileWithStatsOpt(input, output, "linux-x64", options)
		if err != nil {
			t.Fatalf("build %s: %v", fixture.name, err)
		}
		if slices.Contains(stats.CacheHits, "shared") != fixture.cacheHit {
			t.Fatalf("build %s with shared cache hit %v: %v", fixture.name,
				fixture.cacheHit, stats.CacheHits)
		}
		log, err := exec.CommandContext(t.Context(), output).CombinedOutput()
		var exit *exec.ExitError
		if !errors.As(err, &exit) || exit.ExitCode() != fixture.code {
			t.Fatalf("run %s: %v, want exit %d\n%s", fixture.name, err, fixture.code, log)
		}
	}
}
