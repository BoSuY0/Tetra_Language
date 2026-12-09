package command

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
)

func main() {
	var source string
	var patch string
	var repo string
	var manifestOut string
	var lock string
	var elfProperty string
	var expectedRole uint
	var buildReceiptOut string
	var buildOutputPrefix string
	var kernelA string
	var kernelB string
	var initramfsA string
	var initramfsB string
	var configA string
	var configB string
	var manifestA string
	var manifestB string
	var staticOnly bool
	var requireLock bool

	flag.StringVar(&source, "source", "", "exact Linux 6.18.38 .tar.xz archive")
	flag.StringVar(&patch, "patch", "", "trace-isolation patch")
	flag.StringVar(&repo, "repo", "", "repository root (auto-detected when empty)")
	flag.StringVar(&manifestOut, "manifest-out", "", "write the generated hook manifest")
	flag.StringVar(&lock, "lock", "", "ToolchainLockV2 path")
	flag.StringVar(&elfProperty, "elf-property", "", "validate one exact TETRA ELF property")
	flag.UintVar(&expectedRole, "expected-role", 0, "expected closed TETRA image role")
	flag.StringVar(
		&buildReceiptOut,
		"build-receipt-out",
		"",
		"write the deterministic build receipt",
	)
	flag.StringVar(
		&buildOutputPrefix,
		"build-output-prefix",
		"",
		"public build output prefix recorded in the receipt",
	)
	flag.StringVar(&kernelA, "kernel-a", "", "first clean-root bzImage")
	flag.StringVar(&kernelB, "kernel-b", "", "second clean-root bzImage")
	flag.StringVar(&initramfsA, "initramfs-a", "", "first clean-root initramfs")
	flag.StringVar(&initramfsB, "initramfs-b", "", "second clean-root initramfs")
	flag.StringVar(&configA, "config-a", "", "first clean-root generated config")
	flag.StringVar(&configB, "config-b", "", "second clean-root generated config")
	flag.StringVar(&manifestA, "hook-manifest-a", "", "first independently generated hook manifest")
	flag.StringVar(
		&manifestB,
		"hook-manifest-b",
		"",
		"second independently generated hook manifest",
	)
	flag.BoolVar(&staticOnly, "static-only", false, "run the static source/config/ABI closure")
	flag.BoolVar(
		&requireLock,
		"require-lock",
		false,
		"require and validate the LINUX_TRACE_KERNEL_NATIVE lock-v2 row",
	)
	flag.Parse()

	if elfProperty != "" {
		if staticOnly || source != "" || expectedRole < 1 || expectedRole > 6 || flag.NArg() != 0 {
			fatalf("--elf-property requires only --expected-role=1..6")
		}
		note, err := readExactTetraELFProperty(elfProperty)
		if err != nil {
			fatalf("read TETRA ELF property: %v", err)
		}
		if err := validateTetraELFProperty(note, uint32(expectedRole)); err != nil {
			fatalf("validate TETRA ELF property: %v", err)
		}
		fmt.Fprintln(os.Stdout, "TETRA_TRACE_ELF_PROPERTY_VALID")
		return
	}
	if !staticOnly {
		fatalf("--static-only is required; runtime or boot claims are outside this verifier")
	}
	if source == "" {
		fatalf("--source is required")
	}
	if repo == "" {
		var err error
		repo, err = findRepositoryRoot()
		if err != nil {
			fatalf("locate repository: %v", err)
		}
	}
	repo, err := filepath.Abs(repo)
	if err != nil {
		fatalf("resolve repository: %v", err)
	}
	if patch == "" {
		patch = filepath.Join(repo, filepath.FromSlash(tracePatchPath))
	} else if !filepath.IsAbs(patch) {
		patch = filepath.Join(repo, patch)
	}
	if lock == "" {
		lock = filepath.Join(repo, filepath.FromSlash(toolchainLockPath))
	} else if !filepath.IsAbs(lock) {
		lock = filepath.Join(repo, lock)
	}

	result, manifest, err := verifyStaticClosure(staticOptions{
		Repo:        repo,
		Source:      source,
		Patch:       patch,
		Lock:        lock,
		RequireLock: requireLock,
	})
	if err != nil {
		fatalf("trace-isolation static verification failed: %v", err)
	}
	if manifestOut != "" {
		if !filepath.IsAbs(manifestOut) {
			manifestOut = filepath.Join(repo, manifestOut)
		}
		if err := writeJSONFile(manifestOut, manifest); err != nil {
			fatalf("write hook manifest: %v", err)
		}
	}
	if buildReceiptOut != "" {
		if manifestA == "" {
			manifestA = manifestOut
		}
		receiptOptions := buildReceiptOptions{
			Repo:             repo,
			Source:           source,
			Output:           buildReceiptOut,
			OutputPrefix:     buildOutputPrefix,
			KernelA:          kernelA,
			KernelB:          kernelB,
			InitramfsA:       initramfsA,
			InitramfsB:       initramfsB,
			ConfigA:          configA,
			ConfigB:          configB,
			ManifestA:        manifestA,
			ManifestB:        manifestB,
			StaticResult:     result,
			ToolchainBinding: result.ToolchainLock,
		}
		if err := writeBuildReceipt(receiptOptions); err != nil {
			fatalf("write trace-isolation build receipt: %v", err)
		}
	}

	encoded, err := json.Marshal(result)
	if err != nil {
		fatalf("encode result: %v", err)
	}
	if _, err := fmt.Fprintf(os.Stdout, "%s\n", encoded); err != nil {
		fatalf("write result: %v", err)
	}
}

func fatalf(format string, arguments ...any) {
	fmt.Fprintf(os.Stderr, format+"\n", arguments...)
	os.Exit(1)
}

// Main runs this tool with the selected command arguments.
func Main() { main() }
