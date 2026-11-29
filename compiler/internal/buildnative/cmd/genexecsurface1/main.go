package main

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"go/format"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"

	"tetra_language/compiler/internal/buildnative"
	"tetra_language/compiler/internal/format/tobj"
)

const module = "__tetra_exec_surface_v1"

// pinnedClangVersion is the host clang that produced the embedded companion
// object. It moved from 22.1.5 when the host toolchain was upgraded and the
// Surface Text privacy successor changed the companion source.
const pinnedClangVersion = "clang version 23.1.4"

var exports = map[string]buildnative.TrustedNativeSymbol{
	"__tetra_exec_surface_v1_init": {
		Name:        "__tetra_exec_surface_v1_init",
		ParamSlots:  5,
		ReturnSlots: 1,
	},
	"__tetra_exec_surface_v1_domain_open": {
		Name:        "__tetra_exec_surface_v1_domain_open",
		ParamSlots:  4,
		ReturnSlots: 1,
	},
	"__tetra_exec_surface_v1_prepare_batch": {
		Name:        "__tetra_exec_surface_v1_prepare_batch",
		ParamSlots:  4,
		ReturnSlots: 1,
	},
	"__tetra_exec_surface_v1_submit": {
		Name:        "__tetra_exec_surface_v1_submit",
		ParamSlots:  1,
		ReturnSlots: 1,
	},
	"__tetra_exec_surface_v1_join": {
		Name:        "__tetra_exec_surface_v1_join",
		ParamSlots:  3,
		ReturnSlots: 1,
	},
	"__tetra_exec_surface_v1_cancel": {
		Name:        "__tetra_exec_surface_v1_cancel",
		ParamSlots:  2,
		ReturnSlots: 1,
	},
	"__tetra_exec_surface_v1_domain_close": {
		Name:        "__tetra_exec_surface_v1_domain_close",
		ParamSlots:  1,
		ReturnSlots: 1,
	},
	"__tetra_exec_surface_v1_shutdown": {
		Name:        "__tetra_exec_surface_v1_shutdown",
		ParamSlots:  0,
		ReturnSlots: 1,
	},
	"__tetra_kernel_thread_entry_v1": {
		Name:        "__tetra_kernel_thread_entry_v1",
		ParamSlots:  0,
		ReturnSlots: 0,
	},
	"__tetra_surface_text_privacy_resolve_v1": {
		Name:        "__tetra_surface_text_privacy_resolve_v1",
		ParamSlots:  6,
		ReturnSlots: 1,
	},
	"__tetra_surface_text_privacy_context_v1": {
		Name:        "__tetra_surface_text_privacy_context_v1",
		ParamSlots:  3,
		ReturnSlots: 1,
	},
	"__tetra_surface_text_call_v1": {
		Name:        "__tetra_surface_text_call_v1",
		ParamSlots:  4,
		ReturnSlots: 1,
	},
	"__tetra_surface_text_result_abort_v1": {
		Name:        "__tetra_surface_text_result_abort_v1",
		ParamSlots:  2,
		ReturnSlots: 1,
	},
	"__tetra_surface_text_adapter_v1": {
		Name:        "__tetra_surface_text_adapter_v1",
		ParamSlots:  6,
		ReturnSlots: 1,
	},
}

var internalLinks = map[string]struct{}{
	"__tetra_exec_surface_first_child_v1": {},
	"__tetra_exec_v1_dispatch":            {},
	"__tetra_memory_worker_attach_v2":     {},
	"__tetra_memory_worker_detach_v2":     {},
	"__tetra_memory_domain_open_v2":       {},
	"__tetra_memory_domain_close_v2":      {},
	"__tetra_memory_allocate_v2":          {},
	"__tetra_memory_drop_begin_v2":        {},
	"__tetra_memory_drop_finish_v2":       {},
	"__tetra_memrt_typed_owner_bind_v1":   {},
}

func main() {
	version, err := exec.Command("clang", "--version").CombinedOutput()
	fail(err)
	first := strings.SplitN(strings.TrimSpace(string(version)), "\n", 2)[0]
	if first != pinnedClangVersion {
		fail(fmt.Errorf("clang version = %q, want %s", first, pinnedClangVersion))
	}
	root, err := filepath.Abs("../../..")
	fail(err)
	cacheRoot := filepath.Join(root, ".cache")
	fail(os.MkdirAll(cacheRoot, 0o755))
	temporary, err := os.MkdirTemp(cacheRoot, "tetra-exec-surface-v1-")
	fail(err)
	defer os.RemoveAll(temporary)
	sourcePath := filepath.Join(
		root,
		"compiler/internal/buildruntime/execkernel/native/surface_companion_linux_x64.c",
	)
	assemblyPath := filepath.Join(temporary, "surface-compiled.s")
	compiledPath := filepath.Join(temporary, "surface-compiled.o")
	objectPath := filepath.Join(temporary, "surface.o")
	compileArgs := []string{
		"-std=c11", "-Oz", "-ffreestanding", "-fno-builtin", "-fno-stack-protector",
		"-fno-asynchronous-unwind-tables", "-fno-unwind-tables", "-fno-ident",
		"-fvisibility=hidden", "-mno-red-zone", "-mllvm", "-stress-regalloc=11",
		"-S", sourcePath, "-o", assemblyPath,
	}
	compile := exec.Command("clang", compileArgs...)
	compile.Env = append(os.Environ(), "LC_ALL=C", "SOURCE_DATE_EPOCH=0")
	output, err := compile.CombinedOutput()
	if err != nil {
		fail(fmt.Errorf("compile execution-kernel Surface companion: %w\n%s", err, output))
	}
	assembly, err := os.ReadFile(assemblyPath)
	fail(err)
	fail(validateExecutionKernelSurfaceAssemblyV1(assembly))
	assemble := exec.Command("clang", "-c", "-x", "assembler", assemblyPath, "-o", compiledPath)
	assemble.Env = append(os.Environ(), "LC_ALL=C", "SOURCE_DATE_EPOCH=0")
	output, err = assemble.CombinedOutput()
	if err != nil {
		fail(fmt.Errorf("assemble execution-kernel Surface companion: %w\n%s", err, output))
	}
	linkArgs := []string{
		"-r", "-T", filepath.Join(root, "compiler/internal/buildnative/native/surface_v2_text_"+
			"linux_x64.ld"),
		"--gc-sections",
	}
	exportNames := make([]string, 0, len(exports))
	for name := range exports {
		exportNames = append(exportNames, name)
	}
	sort.Strings(exportNames)
	for _, name := range exportNames {
		linkArgs = append(linkArgs, "--undefined="+name)
	}
	linkArgs = append(linkArgs, compiledPath, "-o", objectPath)
	link := exec.Command("ld", linkArgs...)
	link.Env = append(os.Environ(), "LC_ALL=C", "SOURCE_DATE_EPOCH=0")
	output, err = link.CombinedOutput()
	if err != nil {
		fail(fmt.Errorf("partial-link execution-kernel Surface companion: %w\n%s", err, output))
	}
	raw, err := os.ReadFile(objectPath)
	fail(err)
	allowed := make(map[string]struct{}, len(exports))
	for name := range exports {
		allowed[name] = struct{}{}
	}
	object, err := buildnative.ReadCompilerOwnedELFObjectWithInternalLinksV1(
		raw,
		"execution-kernel-surface-v1-linux-x64",
		"persistent-workers",
		exports,
		allowed,
		internalLinks,
	)
	fail(err)
	object.Module = module
	profile, err := tobj.NewObjectRequirementProfileV1(
		"linux-x64",
		tobj.ObjectRequirementRuntimeHandle2V1|
			tobj.ObjectRequirementOwnerSurfaceRenderV1|
			tobj.ObjectRequirementOwnerSurfaceTextV1,
	)
	fail(err)
	object.RequirementProfile = &profile
	wire, err := tobj.MarshalObject(object)
	fail(err)
	source, err := os.ReadFile(sourcePath)
	fail(err)
	var generated bytes.Buffer
	fmt.Fprintln(&generated, "// Code generated by genexecsurface1; DO NOT EDIT.")
	fmt.Fprintln(&generated, "package execkernel")
	fmt.Fprintln(&generated)
	sourceDigest, err := renderDigestConstV1(
		"executionKernelSurfaceV1SourceSHA256",
		fmt.Sprintf("%x", sha256.Sum256(source)),
	)
	fail(err)
	generated.WriteString(sourceDigest)
	wireDigest, err := renderDigestConstV1(
		"executionKernelSurfaceV1TOBJSHA256",
		fmt.Sprintf("%x", sha256.Sum256(wire)),
	)
	fail(err)
	generated.WriteString(wireDigest)
	fmt.Fprintln(&generated)
	fmt.Fprintln(&generated, "var embeddedExecutionKernelSurfaceV1TOBJ = []byte{")
	for index, value := range wire {
		if index%12 == 0 {
			fmt.Fprint(&generated, "\t")
		}
		fmt.Fprintf(&generated, "0x%02x,", value)
		if index%12 == 11 || index == len(wire)-1 {
			fmt.Fprintln(&generated)
		} else {
			fmt.Fprint(&generated, " ")
		}
	}
	fmt.Fprintln(&generated, "}")
	formatted, err := format.Source(generated.Bytes())
	fail(err)
	outputPath := filepath.Join(
		root,
		"compiler/internal/buildruntime/execkernel/surface_companion_linux_x64_generated.go",
	)
	fail(os.WriteFile(outputPath, formatted, 0o644))
}

func renderDigestConstV1(name, digest string) (string, error) {
	if len(digest) != sha256.Size*2 {
		return "", fmt.Errorf("digest %q has %d hex characters", name, len(digest))
	}
	return fmt.Sprintf("const %s = %q +\n\t%q\n", name, digest[:44], digest[44:]), nil
}

func validateExecutionKernelSurfaceAssemblyV1(assembly []byte) error {
	workerIdentityReads := 0
	for lineNumber, rawLine := range bytes.Split(assembly, []byte{'\n'}) {
		line := string(rawLine)
		if !strings.Contains(line, "%r15") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) != 3 || fields[0] != "movq" || fields[1] != "%r15," ||
			!strings.HasPrefix(fields[2], "%r") || fields[2] == "%r15" {
			return fmt.Errorf(
				"EXECSURFACEGEN1001 r15 is not reserved at assembly line %d: %q",
				lineNumber+1,
				strings.TrimSpace(line),
			)
		}
		workerIdentityReads++
	}
	if workerIdentityReads != 1 {
		return fmt.Errorf(
			"EXECSURFACEGEN1002 WorkerLocal r15 read count = %d, want 1",
			workerIdentityReads,
		)
	}
	return nil
}

func fail(err error) {
	if err == nil {
		return
	}
	fmt.Fprintln(os.Stderr, err)
	os.Exit(1)
}
