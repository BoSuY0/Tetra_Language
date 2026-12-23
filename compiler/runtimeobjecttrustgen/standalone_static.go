package runtimeobjecttrustgen

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"go/format"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"sort"
	"strings"

	"tetra_language/compiler/driver/version"
	"tetra_language/compiler/ir/format/tobj"
	"tetra_language/compiler/runtime/buildruntime/memrt"
	"tetra_language/compiler/runtime/buildruntime/trustedunits"
	"tetra_language/compiler/runtime/runtimeobjecttrust"
	"tetra_language/internal/strictjson"
)

const (
	standaloneStaticModulePathV2    = "golang.org/x/arch"
	standaloneStaticModuleVersionV2 = "v0.31.0"
	standaloneStaticGeneratedGoV2   = "compiler/runtime/runtimeobjecttrust/generated_linux_x64_" +
		"standalone_static.go"
	standaloneStaticSourceViewStubV2 = "package runtimeobjecttrust\n\n" +
		"var embeddedLinuxX64StandaloneStaticManifestBytesV2 []byte\n" +
		"var embeddedLinuxX64StandaloneStaticManifestDigestV2 [32]byte\n" +
		"var embeddedLinuxX64StandaloneStaticGeneratorSourceDigestV2 [32]byte\n" +
		"var embeddedLinuxX64StandaloneStaticProducerSetDigestV2 [32]byte\n" +
		"var embeddedLinuxX64StandaloneStaticDeclarationsV2 []embeddedDeclarationRecordV1\n"
	standaloneStaticGraphSHA256V2 = "03f11e625fa6d69313ced1b1db8417e28376246270f1299" +
		"04c86c59d792e1e0b"
	standaloneStaticModuleFilesSHA256V2 = "c80086e3c0a7c2b9d6ed1a11f32b50bd76aa1935354e1b5" +
		"e945475a5c83b8d1f"
	standaloneStaticHistoricalModuleFilesSHA256V2 = "a912dfcf1b65b502d574b7dc8e206ad2fcb87eff7024007" +
		"bb1c3bbfb98bf9f59"
	standaloneStaticInfoFilesSHA256V2 = "4fa6dc6c834234652900570f57373bf39d0253fb6cfaab8d7b8890" +
		"cddd614588"
	standaloneStaticListFilesSHA256V2 = "af2050882a327de5dde1c2509c2018e27d22b88fa76396b3b5f763" +
		"eb457d38dc"
	standaloneStaticZipFilesSHA256V2 = "bb21bfa2a6750fa9fd204f33d88d054d3fd8b72df018e5e943e3db" +
		"1d4c950c26"
	standaloneStaticZipHashFilesSHA256V2 = "af8b3536a219efee88b0e42fa070746b18613139a69b5d269815bb" +
		"6d1f73de33"
	standaloneStaticWorkspaceFilesSHA256V2 = "fac11faf49331cca28609d8128bd03d5d2d7bf46e0ec983df51a11" +
		"cc8a86b7c9"
	standaloneStaticDecoderFilesSHA256V2 = "938fd412959e34b5497fbd7056abf0e6c26cdec9d333ec8a4de0337b" +
		"f0fe6682"
)

// StandaloneStaticClosureV2 records the exact source and module inputs used by
// the unselected versioned trusted-unit generator. Records use repository- or
// module-relative identities; no machine-specific module-cache path is hashed.
type StandaloneStaticClosureV2 struct {
	ProducerRecords []SourceRecordV1
	LinkerRecords   []SourceRecordV1
	ModuleRecords   []SourceRecordV1
	BuildRecord     SourceRecordV1
}

// StandaloneStaticBundleV2 carries a new pinned positive manifest without
// changing the frozen V1 manifest, its denial rows, or its object constructors.
type StandaloneStaticBundleV2 struct {
	Bundle  BundleV1
	Closure StandaloneStaticClosureV2
}

type goListModuleV2 struct {
	Path    string
	Version string
	Dir     string
	GoMod   string
	Main    bool
	Replace *json.RawMessage
	Error   *json.RawMessage
}

type goListPackageV2 struct {
	Dir          string
	Goroot       bool
	Standard     bool
	Incomplete   bool
	Error        *json.RawMessage
	DepsErrors   []json.RawMessage
	GoFiles      []string
	CgoFiles     []string
	SFiles       []string
	CFiles       []string
	CXXFiles     []string
	MFiles       []string
	HFiles       []string
	FFiles       []string
	SwigFiles    []string
	SwigCXXFiles []string
	SysoFiles    []string
	EmbedFiles   []string
	Module       *goListModuleV2
}

type standaloneStaticWorkspaceV2 struct {
	root       string
	moduleDirs map[string]string
	metadata   []SourceRecordV1
	workspace  string
	cleanup    func()
}

// CollectStandaloneStaticClosureV2 uses a private copied Go workspace for all
// module queries. Even Go's -mod=readonly mode can rewrite go.work.sum; no
// query receives the checked-out go.work path. This is source evidence only,
// not a runtime trust root or authorization to write a generated pin.
func CollectStandaloneStaticClosureV2(root string) (StandaloneStaticClosureV2, error) {
	root, err := filepath.Abs(root)
	if err != nil {
		return StandaloneStaticClosureV2{}, err
	}
	if _, err := currentGoDistributionDigestV1(); err != nil {
		return StandaloneStaticClosureV2{}, err
	}
	if err := standaloneStaticBuildEnvironmentV2(root); err != nil {
		return StandaloneStaticClosureV2{}, err
	}
	overlay, err := standaloneStaticOuterSourceViewV2(root)
	if err != nil {
		return StandaloneStaticClosureV2{}, err
	}
	workspace, err := prepareStandaloneStaticWorkspaceV2(root)
	if err != nil {
		return StandaloneStaticClosureV2{}, err
	}
	defer workspace.cleanup()
	modulesRaw, err := standaloneStaticGoListV2(
		root,
		workspace.workspace,
		overlay,
		"-m",
		"-json",
		"all",
	)
	if err != nil {
		return StandaloneStaticClosureV2{}, err
	}
	modules, err := decodeStandaloneStaticModulesV2(modulesRaw, workspace.moduleDirs)
	if err != nil {
		return StandaloneStaticClosureV2{}, err
	}
	if err := standaloneStaticCheckGraphV2(modules); err != nil {
		return StandaloneStaticClosureV2{}, err
	}
	moduleRecords, moduleDirs, err := standaloneStaticModuleRecordsV2(root, modules)
	if err != nil {
		return StandaloneStaticClosureV2{}, err
	}
	historical, err := standaloneStaticHistoricalModuleRecordsV2(moduleDirs)
	if err != nil {
		return StandaloneStaticClosureV2{}, err
	}
	moduleRecords = append(moduleRecords, historical...)
	cacheRecords, err := standaloneStaticModuleCacheInputRecordsV2(moduleDirs)
	if err != nil {
		return StandaloneStaticClosureV2{}, err
	}
	moduleRecords = append(moduleRecords, cacheRecords...)
	producerRaw, err := standaloneStaticGoListV2(
		root,
		workspace.workspace,
		overlay,
		"-deps",
		"-json",
		"-buildvcs=false",
		"./compiler/cmd/generate-runtime-object-trust-standalone-static-v2-internal",
	)
	if err != nil {
		return StandaloneStaticClosureV2{}, err
	}
	producer, err := standaloneStaticPackageRecordsV2(
		root,
		producerRaw,
		moduleDirs,
		[]string{
			"docs/architecture/object_contract_digest_table_v1.md",
			"docs/architecture/runtime_object_trust_manifest_v1.md",
			"docs/architecture/runtime_object_trust_generated_source_projection_successor_v3.md",
			"scripts/tools/rtm_v1_projection_v3.py",
			"scripts/dev/generate-runtime-object-trust-standalone-static-v2.sh",
		},
	)
	if err != nil {
		return StandaloneStaticClosureV2{}, err
	}
	if err := standaloneStaticCheckDecoderV2(producer); err != nil {
		return StandaloneStaticClosureV2{}, err
	}
	producer = append(producer, SourceRecordV1{
		Path: "source-view/repo/" + standaloneStaticGeneratedGoV2,
		Kind: 12, Bytes: uint64(len(standaloneStaticSourceViewStubV2)),
		Digest: sha256.Sum256([]byte(standaloneStaticSourceViewStubV2)),
	})
	producer = standaloneStaticSortedRecordsV2(producer)
	var linker []SourceRecordV1
	// These are the actual compiler library, CLI driver, and host verifier
	// source roots. The separate host shell pins the final pair hashes and is
	// audited outside this preimage to avoid a digest cycle.
	for _, sourceRoot := range []string{
		"./compiler",
		"./cli/cmd/tetra",
		"./compiler/cmd/validate-standalone-static-host-v2",
	} {
		listed, listErr := standaloneStaticGoListV2(root, workspace.workspace, overlay,
			"-deps", "-json", "-buildvcs=false", sourceRoot)
		if listErr != nil {
			return StandaloneStaticClosureV2{}, listErr
		}
		records, recordErr := standaloneStaticPackageRecordsV2(root, listed, moduleDirs, nil)
		if recordErr != nil {
			return StandaloneStaticClosureV2{}, recordErr
		}
		linker, err = standaloneStaticMergeRecordsV2(linker, records)
		if err != nil {
			return StandaloneStaticClosureV2{}, err
		}
	}
	if err := standaloneStaticCheckDecoderV2(linker); err != nil {
		return StandaloneStaticClosureV2{}, err
	}
	afterLists, err := standaloneStaticModuleCacheInputRecordsV2(moduleDirs)
	if err != nil {
		return StandaloneStaticClosureV2{}, err
	}
	if !slices.Equal(
		standaloneStaticSortedRecordsV2(append([]SourceRecordV1(nil), cacheRecords...)),
		standaloneStaticSortedRecordsV2(append([]SourceRecordV1(nil), afterLists...)),
	) {
		return StandaloneStaticClosureV2{}, fmt.Errorf(
			"standalone static V2: package discovery changed consulted module-cache metadata",
		)
	}
	if err := verifyStandaloneStaticMetadataV2(root, workspace.metadata); err != nil {
		return StandaloneStaticClosureV2{}, err
	}
	if _, err := standaloneStaticOuterSourceViewV2(root); err != nil {
		return StandaloneStaticClosureV2{}, err
	}
	build := []byte(
		"linux/amd64\ngo1.26.5-X:nodwarf5\nGOAMD64=v1\nCGO_ENABLED=0\nGOFLAGS=-p=1\nGOPROXY=" +
			"off\nsource-view=generated-linux-x64-standalone-static-v2-typed-zero\n",
	)
	closure := StandaloneStaticClosureV2{
		ProducerRecords: producer,
		LinkerRecords:   linker,
		ModuleRecords:   append(workspace.metadata, moduleRecords...),
		BuildRecord: SourceRecordV1{
			Path: "settings/linux-x64/go1.26.5-nodwarf5",
			Kind: 7, Bytes: uint64(len(build)), Digest: sha256.Sum256(build),
		},
	}
	return projectStandaloneRTMV1ClosureV3(root, closure)
}

func standaloneStaticBuildEnvironmentV2(root string) error {
	for name, allowed := range map[string][]string{
		"GOOS": {"", "linux"}, "GOARCH": {"", "amd64"},
		"GOAMD64": {"", "v1"}, "CGO_ENABLED": {"0"},
		"GOEXPERIMENT": {"nodwarf5"}, "GOFLAGS": {"-p=1"},
		"GOTOOLCHAIN": {"go1.26.5", "local"},
		"GOPROXY":     {"off"}, "GOENV": {"off"},
	} {
		value := os.Getenv(name)
		ok := false
		for _, candidate := range allowed {
			ok = ok || value == candidate
		}
		if !ok {
			return fmt.Errorf("standalone static V2: unsupported %s=%q", name, value)
		}
	}
	if value := os.Getenv("GOWORK"); value != "" && value != filepath.Join(root, "go.work") {
		if err := standaloneStaticCheckOuterWorkspaceV2(root, value); err != nil {
			return err
		}
	}
	for _, name := range []string{"TMPDIR", "GOCACHE", "GOTMPDIR"} {
		if err := standaloneStaticRequireCachePathV2(root, os.Getenv(name)); err != nil {
			return fmt.Errorf("standalone static V2: %s must be task-local: %w", name, err)
		}
	}
	return nil
}

func standaloneStaticRequireCachePathV2(root, absolute string) error {
	if !filepath.IsAbs(absolute) {
		return fmt.Errorf("cache path is not absolute")
	}
	relative, err := filepath.Rel(filepath.Join(root, ".cache"), absolute)
	if err != nil || relative == "." || relative == ".." ||
		strings.HasPrefix(relative, ".."+string(filepath.Separator)) ||
		!strings.Contains(relative, string(filepath.Separator)) {
		return fmt.Errorf("cache path leaves task-specific repository cache")
	}
	return nil
}

func standaloneStaticCheckOuterWorkspaceV2(root, work string) error {
	if err := standaloneStaticRequireCachePathV2(root, work); err != nil {
		return fmt.Errorf("standalone static V2: alternate workspace location: %w", err)
	}
	if err := standaloneStaticRejectSymlinksV2(work); err != nil {
		return err
	}
	raw, err := os.ReadFile(work)
	if err != nil {
		return err
	}
	var want strings.Builder
	want.WriteString("go 1.26.0\n\nuse (\n")
	for _, path := range []string{
		root,
		filepath.Join(root, "compiler"),
		filepath.Join(root, "cli"),
		filepath.Join(root, "tools"),
	} {
		fmt.Fprintf(&want, "\t%s\n", path)
	}
	want.WriteString(")\n")
	if string(raw) != want.String() {
		return fmt.Errorf("standalone static V2: alternate workspace changes module selection")
	}
	return nil
}

// RequireStandaloneStaticOuterWorkspaceV2 checks the runtime environment.
// Only the documented wrapper can establish this workspace and source view
// before the generator's own go run build. Direct go run is unsupported: a
// check inside main cannot authenticate how main was compiled.
func RequireStandaloneStaticOuterWorkspaceV2(root string) error {
	work := os.Getenv("GOWORK")
	if work == "" || work == filepath.Join(root, "go.work") {
		return fmt.Errorf("standalone static V2: generator requires an isolated Go workspace")
	}
	if err := standaloneStaticCheckOuterWorkspaceV2(root, work); err != nil {
		return err
	}
	_, err := standaloneStaticOuterSourceViewV2(root)
	return err
}

// standaloneStaticOuterSourceViewV2 proves that every outer and inner Go
// command sees the same inert generated-file replacement. The task-local
// absolute paths are checked, but only the canonical source-view identity and
// stub bytes enter the semantic producer record.
func standaloneStaticOuterSourceViewV2(root string) (string, error) {
	work := os.Getenv("GOWORK")
	if filepath.Base(work) != "go.work" || filepath.Base(filepath.Dir(work)) != "workspace" {
		return "", fmt.Errorf("standalone static V2: source view requires the exact task workspace")
	}
	if err := standaloneStaticCheckOuterWorkspaceV2(root, work); err != nil {
		return "", err
	}
	task := filepath.Dir(filepath.Dir(work))
	overlay := filepath.Join(task, "source-view", "overlay.json")
	stub := filepath.Join(task, "source-view", "inert_generated.go")
	for _, path := range []string{overlay, stub} {
		if err := standaloneStaticRequireCachePathV2(root, path); err != nil {
			return "", fmt.Errorf("standalone static V2: source-view path: %w", err)
		}
	}
	stubRecord, err := standaloneStaticReadAbsoluteV2(stub,
		"source-view/repo/"+standaloneStaticGeneratedGoV2, 12)
	if err != nil {
		return "", err
	}
	if stubRecord.Bytes != uint64(len(standaloneStaticSourceViewStubV2)) ||
		stubRecord.Digest != sha256.Sum256([]byte(standaloneStaticSourceViewStubV2)) {
		return "", fmt.Errorf("standalone static V2: inert generated source bytes changed")
	}
	if _, err := standaloneStaticReadAbsoluteV2(overlay, "source-view/overlay.json", 12); err != nil {
		return "", err
	}
	actual, err := os.ReadFile(overlay)
	if err != nil {
		return "", err
	}
	want, err := json.Marshal(struct {
		Replace map[string]string `json:"Replace"`
	}{Replace: map[string]string{filepath.Join(root, standaloneStaticGeneratedGoV2): stub}})
	if err != nil {
		return "", err
	}
	want = append(want, '\n')
	if !bytes.Equal(actual, want) {
		return "", fmt.Errorf(
			"standalone static V2: source view must replace only the exact generated Go path",
		)
	}
	return overlay, nil
}

func prepareStandaloneStaticWorkspaceV2(root string) (standaloneStaticWorkspaceV2, error) {
	paths := []string{
		"go.work",
		"go.work.sum",
		"go.mod",
		"go.sum",
		"compiler/go.mod",
		"compiler/go.sum",
		"cli/go.mod",
		"cli/go.sum",
		"tools/go.mod",
		"tools/go.sum",
	}
	metadata := make([]SourceRecordV1, 0, len(paths))
	for _, relative := range paths {
		record, err := standaloneStaticReadFileV2(root, relative, "repo/"+relative, 5, true)
		if err != nil {
			return standaloneStaticWorkspaceV2{}, err
		}
		metadata = append(metadata, record)
	}
	if err := standaloneStaticRequireRecordPinV2(
		metadata,
		10,
		standaloneStaticWorkspaceFilesSHA256V2,
	); err != nil {
		return standaloneStaticWorkspaceV2{}, fmt.Errorf(
			"standalone static V2: workspace metadata: %w",
			err,
		)
	}
	wantWork := "go 1.26.0\n\ntoolchain go1.26.12\n\n" +
		"use (\n\t.\n\t./compiler\n\t./cli\n\t./tools\n)\n"
	raw, err := os.ReadFile(filepath.Join(root, "go.work"))
	if err != nil || string(raw) != wantWork {
		return standaloneStaticWorkspaceV2{}, fmt.Errorf(
			"standalone static V2: workspace module selection changed",
		)
	}
	dirs := map[string]string{
		"tetra_language":          root,
		"tetra_language/compiler": filepath.Join(root, "compiler"),
		"tetra_language/cli":      filepath.Join(root, "cli"),
		"tetra_language/tools":    filepath.Join(root, "tools"),
	}
	temp, err := os.MkdirTemp("", "rtm-standalone-static-v2-*")
	if err != nil {
		return standaloneStaticWorkspaceV2{}, err
	}
	cleanup := func() { _ = os.RemoveAll(temp) }
	var out strings.Builder
	out.WriteString("go 1.26.0\n\nuse (\n")
	for _, path := range []string{
		root,
		filepath.Join(root, "compiler"),
		filepath.Join(root, "cli"),
		filepath.Join(root, "tools"),
	} {
		fmt.Fprintf(&out, "\t%s\n", path)
	}
	out.WriteString(")\n")
	work := filepath.Join(temp, "go.work")
	if err := os.WriteFile(work, []byte(out.String()), 0o600); err != nil {
		cleanup()
		return standaloneStaticWorkspaceV2{}, err
	}
	sum, err := os.ReadFile(filepath.Join(root, "go.work.sum"))
	if err != nil {
		cleanup()
		return standaloneStaticWorkspaceV2{}, err
	}
	if err := os.WriteFile(filepath.Join(temp, "go.work.sum"), sum, 0o600); err != nil {
		cleanup()
		return standaloneStaticWorkspaceV2{}, err
	}
	return standaloneStaticWorkspaceV2{
		root:       root,
		moduleDirs: dirs,
		metadata:   metadata,
		workspace:  work,
		cleanup:    cleanup,
	}, nil
}

func standaloneStaticGoListV2(root, workspace, overlay string, args ...string) ([]byte, error) {
	tool := filepath.Join(runtime.GOROOT(), "bin", "go")
	command := exec.Command(
		tool,
		append([]string{"list", "-mod=readonly", "-overlay=" + overlay}, args...)...)
	command.Dir = root
	command.Env = append(standaloneStaticFilteredEnvV2(),
		"GOWORK="+workspace, "GOTOOLCHAIN=local", "GOOS=linux", "GOARCH=amd64",
		"GOAMD64=v1", "CGO_ENABLED=0", "GOEXPERIMENT=nodwarf5", "GOFLAGS=-p=1",
		"GOPROXY=off", "GOSUMDB=off", "GOENV=off")
	output, err := command.Output()
	if err != nil {
		var exit *exec.ExitError
		if errors.As(err, &exit) {
			return nil, fmt.Errorf(
				"standalone static V2: go list: %s",
				strings.TrimSpace(string(exit.Stderr)),
			)
		}
		return nil, fmt.Errorf("standalone static V2: go list: %w", err)
	}
	return output, nil
}

func standaloneStaticFilteredEnvV2() []string {
	var filtered []string
	for _, name := range []string{"GOCACHE", "GOTMPDIR", "GOMODCACHE", "GOPATH", "TMPDIR"} {
		if value := os.Getenv(name); value != "" {
			filtered = append(filtered, name+"="+value)
		}
	}
	return filtered
}

func decodeStandaloneStaticModulesV2(
	raw []byte,
	expected map[string]string,
) ([]goListModuleV2, error) {
	decoded, err := decodeStandaloneStaticModuleDocumentsV4(raw)
	if err != nil {
		return nil, fmt.Errorf("standalone static V2: decode module graph: %w", err)
	}
	modules := make([]goListModuleV2, 0, 192)
	seen := make(map[string]bool)
	main := make(map[string]bool)
	for _, module := range decoded {
		if module.Path == "" || module.GoMod == "" || module.Replace != nil || module.Error != nil {
			return nil, fmt.Errorf("standalone static V2: replacement or malformed module graph entry")
		}
		if seen[module.Path] {
			return nil, fmt.Errorf("standalone static V2: duplicate module %s", module.Path)
		}
		seen[module.Path] = true
		if module.Main {
			want, ok := expected[module.Path]
			if !ok || module.Version != "" || module.Dir != want ||
				module.GoMod != filepath.Join(want, "go.mod") {
				return nil, fmt.Errorf("standalone static V2: unexpected main module %s", module.Path)
			}
			main[module.Path] = true
		} else if module.Version == "" {
			return nil, fmt.Errorf("standalone static V2: unversioned external module %s", module.Path)
		}
		modules = append(modules, module)
	}
	if len(modules) == 0 || len(modules) > 512 || len(main) != len(expected) {
		return nil, fmt.Errorf("standalone static V2: incomplete module graph")
	}
	return modules, nil
}

func standaloneStaticCheckGraphV2(modules []goListModuleV2) error {
	if len(modules) != 169 {
		return fmt.Errorf("standalone static V2: pinned module graph count changed")
	}
	ordered := append([]goListModuleV2(nil), modules...)
	sort.Slice(ordered, func(i, j int) bool {
		return bytes.Compare([]byte(ordered[i].Path), []byte(ordered[j].Path)) < 0
	})
	var preimage []byte
	for _, module := range ordered {
		preimage = append(preimage, module.Path...)
		preimage = append(preimage, 0)
		preimage = append(preimage, module.Version...)
		preimage = append(preimage, 0)
		if module.Main {
			preimage = append(preimage, '1')
		} else {
			preimage = append(preimage, '0')
		}
		preimage = append(preimage, '\n')
	}
	if fmt.Sprintf("%x", sha256.Sum256(preimage)) != standaloneStaticGraphSHA256V2 {
		return fmt.Errorf("standalone static V2: pinned module graph changed")
	}
	return nil
}

func standaloneStaticModuleRecordsV2(
	root string,
	modules []goListModuleV2,
) ([]SourceRecordV1, map[string]goListModuleV2, error) {
	var records []SourceRecordV1
	byPath := make(map[string]goListModuleV2, len(modules))
	var cacheRoot string
	for _, module := range modules {
		byPath[module.Path] = module
		if module.Main {
			continue
		}
		escaped, err := standaloneStaticEscapeModuleV2(module.Path)
		if err != nil {
			return nil, nil, err
		}
		suffix := filepath.Join("cache", "download", escaped, "@v", module.Version+".mod")
		if !strings.HasSuffix(module.GoMod, suffix) {
			return nil, nil, fmt.Errorf(
				"standalone static V2: module metadata path mismatch for %s",
				module.Path,
			)
		}
		candidate := strings.TrimSuffix(module.GoMod, suffix)
		candidate = strings.TrimSuffix(candidate, string(filepath.Separator))
		if cacheRoot == "" {
			cacheRoot = candidate
		} else if candidate != cacheRoot {
			return nil, nil, fmt.Errorf("standalone static V2: module cache origin changed")
		}
		if module.Path == standaloneStaticModulePathV2 {
			if module.Version != standaloneStaticModuleVersionV2 ||
				module.Dir != filepath.Join(cacheRoot, escaped+"@"+module.Version) {
				return nil, nil, fmt.Errorf("standalone static V2: x/arch source identity changed")
			}
		}
		id := "module/" + module.Path + "@" + module.Version + "/go.mod"
		record, err := standaloneStaticReadAbsoluteV2(module.GoMod, id, 5)
		if err != nil {
			return nil, nil, err
		}
		records = append(records, record)
	}
	xarch, ok := byPath[standaloneStaticModulePathV2]
	if !ok || xarch.Version != standaloneStaticModuleVersionV2 || cacheRoot == "" {
		return nil, nil, fmt.Errorf("standalone static V2: pinned x/arch module is absent")
	}
	if err := standaloneStaticCheckModuleSumV2(root); err != nil {
		return nil, nil, err
	}
	records = standaloneStaticSortedRecordsV2(records)
	if err := standaloneStaticRequireRecordPinV2(
		records,
		165,
		standaloneStaticModuleFilesSHA256V2,
	); err != nil {
		return nil, nil, fmt.Errorf("standalone static V2: external module metadata: %w", err)
	}
	return records, byPath, nil
}

// MVS reads these older go.mod versions while resolving the selected 169-row
// graph. They are source inputs even though their versions do not survive in
// `go list -m all`. A fresh isolated offline preflight must materialize exactly
// these 22 files in addition to the 165 selected external go.mod files.
var standaloneStaticHistoricalModuleGoModsV2 = []string{
	"module/github.com/Microsoft/go-winio@v0.5.2/go.mod",
	"module/github.com/davecgh/go-spew@v1.1.0/go.mod",
	"module/github.com/go-logr/logr@v1.2.0/go.mod",
	"module/github.com/kr/pretty@v0.1.0/go.mod",
	"module/github.com/kr/text@v0.1.0/go.mod",
	"module/github.com/sirupsen/logrus@v1.7.0/go.mod",
	"module/github.com/stretchr/testify@v1.2.2/go.mod",
	"module/github.com/stretchr/testify@v1.4.0/go.mod",
	"module/golang.org/x/crypto@v0.0.0-20220622213112-05595931fe9d/go.mod",
	"module/golang.org/x/net@v0.0.0-20211112202133-69e39bad7dc2/go.mod",
	"module/golang.org/x/sys@v0.0.0-20191026070338-33540a1f6037/go.mod",
	"module/golang.org/x/sys@v0.0.0-20201119102817-f84b799fce68/go.mod",
	"module/golang.org/x/sys@v0.0.0-20210124154548-22da62e12c0c/go.mod",
	"module/golang.org/x/sys@v0.0.0-20210423082822-04245dca01da/go.mod",
	"module/golang.org/x/sys@v0.0.0-20210615035016-665e8c7367d1/go.mod",
	"module/golang.org/x/sys@v0.0.0-20220715151400-c0bba94af5f8/go.mod",
	"module/golang.org/x/term@v0.0.0-20201126162022-7de9c90e9dd1/go.mod",
	"module/golang.org/x/text@v0.3.6/go.mod",
	"module/golang.org/x/tools@v0.0.0-20180917221912-90fa682c2a6e/go.mod",
	"module/gopkg.in/check.v1@v0.0.0-20161208181325-20d25e280405/go.mod",
	"module/gopkg.in/check.v1@v1.0.0-20190902080502-41f04d3bba15/go.mod",
	"module/gopkg.in/yaml.v2@v2.2.2/go.mod",
}

func standaloneStaticHistoricalModuleRecordsV2(
	modules map[string]goListModuleV2,
) ([]SourceRecordV1, error) {
	xarch, ok := modules[standaloneStaticModulePathV2]
	if !ok || xarch.Version != standaloneStaticModuleVersionV2 {
		return nil, fmt.Errorf("standalone static V2: module cache root has no pinned decoder")
	}
	suffix := filepath.Join("cache", "download", "golang.org", "x", "arch", "@v", "v0.31.0.mod")
	if !strings.HasSuffix(xarch.GoMod, suffix) {
		return nil, fmt.Errorf("standalone static V2: decoder module metadata path changed")
	}
	cacheRoot := strings.TrimSuffix(
		strings.TrimSuffix(xarch.GoMod, suffix),
		string(filepath.Separator),
	)
	records := make([]SourceRecordV1, 0, len(standaloneStaticHistoricalModuleGoModsV2))
	for _, id := range standaloneStaticHistoricalModuleGoModsV2 {
		identity := strings.TrimSuffix(strings.TrimPrefix(id, "module/"), "/go.mod")
		at := strings.LastIndexByte(identity, '@')
		if at <= 0 || at == len(identity)-1 || "module/"+identity+"/go.mod" != id {
			return nil, fmt.Errorf("standalone static V2: malformed historical module identity")
		}
		path, version := identity[:at], identity[at+1:]
		if selected, ok := modules[path]; ok && selected.Version == version {
			return nil, fmt.Errorf("standalone static V2: historical module is selected")
		}
		escaped, err := standaloneStaticEscapeModuleV2(path)
		if err != nil {
			return nil, err
		}
		absolute := filepath.Join(
			cacheRoot,
			"cache",
			"download",
			filepath.FromSlash(escaped),
			"@v",
			version+".mod",
		)
		record, err := standaloneStaticReadAbsoluteV2(absolute, id, 5)
		if err != nil {
			return nil, err
		}
		records = append(records, record)
	}
	records = standaloneStaticSortedRecordsV2(records)
	if err := standaloneStaticRequireRecordPinV2(
		records,
		22,
		standaloneStaticHistoricalModuleFilesSHA256V2,
	); err != nil {
		return nil, fmt.Errorf("standalone static V2: historical graph metadata: %w", err)
	}
	return records, nil
}

// standaloneStaticModuleCacheInputRecordsV2 binds the other download-cache
// inputs read by MVS and package resolution. The ZIP is source material; the
// info, version lists, and ZIP hash are graph metadata. Lock files only
// coordinate cache access and never carry source authority.
func standaloneStaticModuleCacheInputRecordsV2(
	modules map[string]goListModuleV2,
) ([]SourceRecordV1, error) {
	xarch, ok := modules[standaloneStaticModulePathV2]
	if !ok || xarch.Version != standaloneStaticModuleVersionV2 {
		return nil, fmt.Errorf("standalone static V2: pinned decoder module is absent")
	}
	suffix := filepath.Join("cache", "download", "golang.org", "x", "arch", "@v", "v0.31.0.mod")
	if !strings.HasSuffix(xarch.GoMod, suffix) {
		return nil, fmt.Errorf("standalone static V2: decoder metadata path changed")
	}
	cacheRoot := strings.TrimSuffix(
		strings.TrimSuffix(xarch.GoMod, suffix),
		string(filepath.Separator),
	)
	download := filepath.Join(cacheRoot, "cache", "download")
	var infos, lists, zips, ziphashes []SourceRecordV1
	for _, module := range modules {
		if module.Main {
			continue
		}
		escaped, err := standaloneStaticEscapeModuleV2(module.Path)
		if err != nil {
			return nil, err
		}
		for _, item := range []struct {
			name string
			kind uint16
			dest *[]SourceRecordV1
		}{
			{module.Version + ".info", 8, &infos},
			{"list", 9, &lists},
		} {
			relative := filepath.ToSlash(filepath.Join(escaped, "@v", item.name))
			record, err := standaloneStaticReadAbsoluteV2(
				filepath.Join(download, filepath.FromSlash(relative)),
				"module-cache/"+relative,
				item.kind,
			)
			if err != nil {
				return nil, err
			}
			*item.dest = append(*item.dest, record)
		}
	}
	for _, item := range []struct {
		name string
		kind uint16
		dest *[]SourceRecordV1
	}{
		{"v0.31.0.zip", 10, &zips},
		{"v0.31.0.ziphash", 11, &ziphashes},
	} {
		relative := "golang.org/x/arch/@v/" + item.name
		record, err := standaloneStaticReadAbsoluteV2(
			filepath.Join(download, filepath.FromSlash(relative)),
			"module-cache/"+relative,
			item.kind,
		)
		if err != nil {
			return nil, err
		}
		*item.dest = append(*item.dest, record)
	}
	for _, item := range []struct {
		records []SourceRecordV1
		count   int
		pin     string
	}{
		{infos, 165, standaloneStaticInfoFilesSHA256V2},
		{lists, 165, standaloneStaticListFilesSHA256V2},
		{zips, 1, standaloneStaticZipFilesSHA256V2},
		{ziphashes, 1, standaloneStaticZipHashFilesSHA256V2},
	} {
		if err := standaloneStaticRequireRecordPinV2(item.records, item.count, item.pin); err != nil {
			return nil, fmt.Errorf("standalone static V2: downloaded module input: %w", err)
		}
	}
	return append(append(append(infos, lists...), zips...), ziphashes...), nil
}

// VerifyStandaloneStaticModuleCacheV2 binds the complete offline module
// metadata set materialized for the actual generator invocation. The wrapper
// starts with an empty task-local cache, so an extra historical MVS go.mod
// cannot be hidden by the selected-module graph pin.
func VerifyStandaloneStaticModuleCacheV2(root string, closure StandaloneStaticClosureV2) error {
	cache := os.Getenv("GOMODCACHE")
	if err := standaloneStaticRequireCachePathV2(root, cache); err != nil {
		return fmt.Errorf("standalone static V2: isolated module cache: %w", err)
	}
	if err := standaloneStaticRejectSymlinksV2(cache); err != nil {
		return err
	}
	var records []SourceRecordV1
	for _, record := range closure.ModuleRecords {
		if strings.HasPrefix(record.Path, "module/") || strings.HasPrefix(record.Path, "module-cache/") {
			records = append(records, record)
		}
	}
	if len(records) != 519 {
		return fmt.Errorf("standalone static V2: module metadata inventory is incomplete")
	}
	return standaloneStaticCheckModuleCacheRecordsV2(cache, records)
}

func standaloneStaticCheckModuleCacheRecordsV2(cache string, records []SourceRecordV1) error {
	root := filepath.Join(cache, "cache", "download")
	expected := make(map[string]SourceRecordV1, len(records))
	for _, record := range records {
		var path string
		if strings.HasPrefix(record.Path, "module/") && strings.HasSuffix(record.Path, "/go.mod") &&
			record.Kind == 5 {
			identity := strings.TrimSuffix(strings.TrimPrefix(record.Path, "module/"), "/go.mod")
			at := strings.LastIndexByte(identity, '@')
			if at <= 0 || at == len(identity)-1 {
				return fmt.Errorf("standalone static V2: malformed cached module identity")
			}
			escaped, err := standaloneStaticEscapeModuleV2(identity[:at])
			if err != nil {
				return err
			}
			path = filepath.Join(root, filepath.FromSlash(escaped), "@v", identity[at+1:]+".mod")
		} else if strings.HasPrefix(record.Path, "module-cache/") && record.Kind >= 8 &&
			record.Kind <= 11 {
			relative := strings.TrimPrefix(record.Path, "module-cache/")
			if relative == "" || filepath.IsAbs(relative) ||
				filepath.ToSlash(filepath.Clean(relative)) != relative ||
				strings.Contains(relative, "\\") ||
				strings.HasPrefix(relative, "../") {
				return fmt.Errorf("standalone static V2: malformed cached module input")
			}
			valid := record.Kind == 8 && strings.HasSuffix(relative, ".info") ||
				record.Kind == 9 && strings.HasSuffix(relative, "/@v/list") ||
				record.Kind == 10 && relative == "golang.org/x/arch/@v/v0.31.0.zip" ||
				record.Kind == 11 && relative == "golang.org/x/arch/@v/v0.31.0.ziphash"
			if !valid {
				return fmt.Errorf("standalone static V2: malformed cached module input kind")
			}
			path = filepath.Join(root, filepath.FromSlash(relative))
		} else {
			return fmt.Errorf("standalone static V2: malformed cached module record")
		}
		if _, exists := expected[path]; exists {
			return fmt.Errorf("standalone static V2: duplicate cached module identity")
		}
		expected[path] = record
	}
	seen := make(map[string]bool, len(expected))
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.Type()&os.ModeSymlink != 0 {
			return fmt.Errorf("standalone static V2: module cache contains a symlink")
		}
		if entry.IsDir() {
			return nil
		}
		if path == filepath.Join(root, "golang.org", "x", "arch", "@v", "v0.31.0.lock") {
			if !entry.Type().IsRegular() {
				return fmt.Errorf("standalone static V2: nonregular cache lock")
			}
			return nil
		}
		record, ok := expected[path]
		if !ok || seen[path] {
			return fmt.Errorf("standalone static V2: unexpected cached module metadata %s", path)
		}
		current, err := standaloneStaticReadAbsoluteV2(path, record.Path, record.Kind)
		if err != nil || current != record {
			return fmt.Errorf("standalone static V2: cached module bytes changed: %s: %v", record.Path, err)
		}
		seen[path] = true
		return nil
	})
	if err != nil {
		return err
	}
	if len(seen) != len(expected) {
		return fmt.Errorf("standalone static V2: cached module metadata is missing")
	}
	return nil
}

func standaloneStaticCheckModuleSumV2(root string) error {
	raw, err := os.ReadFile(filepath.Join(root, "compiler", "go.sum"))
	if err != nil {
		return err
	}
	want := "golang.org/x/arch v0.31.0 h1:22MlEb14/O/EPCYHFxsDdv5TuLD5dMjT5e2QeJw4ULk=\n" +
		"golang.org/x/arch v0.31.0/go.mod h1:KcJSod3cqT2dKcjBxqTyGfbumNikqU9p5tHJinPJnuY=\n"
	if string(raw) != want {
		return fmt.Errorf("standalone static V2: pinned x/arch checksums changed")
	}
	return nil
}

func standaloneStaticEscapeModuleV2(path string) (string, error) {
	if path == "" || strings.HasPrefix(path, "/") || strings.Contains(path, "\\") {
		return "", fmt.Errorf("standalone static V2: malformed module path")
	}
	var escaped strings.Builder
	for _, char := range path {
		if char >= 'A' && char <= 'Z' {
			escaped.WriteByte('!')
			escaped.WriteByte(byte(char + ('a' - 'A')))
		} else if char == '/' || char == '.' || char == '-' || char == '_' ||
			char >= 'a' && char <= 'z' || char >= '0' && char <= '9' {
			escaped.WriteRune(char)
		} else {
			return "", fmt.Errorf("standalone static V2: malformed module path")
		}
	}
	for _, component := range strings.Split(path, "/") {
		if component == "" || component == "." || component == ".." {
			return "", fmt.Errorf("standalone static V2: malformed module path")
		}
	}
	return escaped.String(), nil
}

func standaloneStaticPackageRecordsV2(
	root string,
	raw []byte,
	modules map[string]goListModuleV2,
	extras []string,
) ([]SourceRecordV1, error) {
	packages, err := decodeStandaloneStaticPackageDocumentsV4(raw)
	if err != nil {
		return nil, fmt.Errorf("standalone static V2: decode package: %w", err)
	}
	byID := make(map[string]SourceRecordV1)
	count := 0
	for _, pkg := range packages {
		count++
		if pkg.Incomplete || pkg.Error != nil || len(pkg.DepsErrors) != 0 {
			return nil, fmt.Errorf("standalone static V2: package dependency is incomplete")
		}
		if pkg.Goroot || pkg.Standard {
			continue
		}
		if pkg.Module == nil {
			return nil, fmt.Errorf("standalone static V2: package module origin is absent")
		}
		module, ok := modules[pkg.Module.Path]
		if !ok || pkg.Module.Version != module.Version || pkg.Module.Dir != module.Dir ||
			pkg.Module.GoMod != module.GoMod ||
			pkg.Module.Main != module.Main || pkg.Module.Replace != nil {
			return nil, fmt.Errorf("standalone static V2: package module origin changed")
		}
		if !module.Main &&
			(module.Path != standaloneStaticModulePathV2 ||
				module.Version != standaloneStaticModuleVersionV2) {
			return nil, fmt.Errorf("standalone static V2: unexpected external source module %s", module.Path)
		}
		sets := []struct {
			kind  uint16
			files []string
		}{
			{1, pkg.GoFiles}, {1, pkg.CgoFiles}, {2, pkg.SFiles},
			{2, pkg.CFiles}, {2, pkg.CXXFiles}, {2, pkg.MFiles},
			{2, pkg.HFiles}, {2, pkg.FFiles}, {2, pkg.SwigFiles},
			{2, pkg.SwigCXXFiles}, {2, pkg.SysoFiles}, {3, pkg.EmbedFiles},
		}
		for _, set := range sets {
			for _, name := range set.files {
				if name == "" || filepath.IsAbs(name) || filepath.Clean(name) != name ||
					strings.Contains(name, "\\") || name == ".." ||
					strings.HasPrefix(name, ".."+string(filepath.Separator)) {
					return nil, fmt.Errorf("standalone static V2: invalid package source name")
				}
				absolute := filepath.Join(pkg.Dir, name)
				relative, err := filepath.Rel(module.Dir, absolute)
				if err != nil || relative == ".." ||
					strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
					return nil, fmt.Errorf("standalone static V2: package file leaves module")
				}
				relative = filepath.ToSlash(relative)
				var id string
				if module.Main {
					repoRelative, err := filepath.Rel(root, absolute)
					if err != nil || repoRelative == ".." ||
						strings.HasPrefix(repoRelative, ".."+string(filepath.Separator)) {
						return nil, fmt.Errorf("standalone static V2: package file leaves repository")
					}
					id = "repo/" + filepath.ToSlash(repoRelative)
					if filepath.ToSlash(repoRelative) == standaloneStaticGeneratedGoV2 {
						continue // Avoid generated-artifact self-reference.
					}
				} else {
					id = "module/" + module.Path + "@" + module.Version + "/" + relative
				}
				kind := set.kind
				// Go lists embedded headers in both HFiles and EmbedFiles. Read
				// both and require identical bytes under the embed identity.
				if kind == 2 && slices.Contains(pkg.HFiles, name) &&
					slices.Contains(pkg.EmbedFiles, name) {
					kind = 3
				}
				record, err := standaloneStaticReadAbsoluteV2(absolute, id, kind)
				if err != nil {
					return nil, err
				}
				if previous, exists := byID[id]; exists && previous != record {
					return nil, fmt.Errorf("standalone static V2: duplicate source identity %s", id)
				}
				byID[id] = record
			}
		}
	}
	if count == 0 || count > 4096 {
		return nil, fmt.Errorf("standalone static V2: package inventory is empty or excessive")
	}
	for _, relative := range extras {
		record, err := standaloneStaticReadFileV2(root, relative, "repo/"+relative, 4, false)
		if err != nil {
			return nil, err
		}
		if _, exists := byID[record.Path]; exists {
			return nil, fmt.Errorf("standalone static V2: duplicate extra source")
		}
		byID[record.Path] = record
	}
	records := make([]SourceRecordV1, 0, len(byID))
	for _, record := range byID {
		records = append(records, record)
	}
	if len(records) == 0 || len(records) > 4096 {
		return nil, fmt.Errorf("standalone static V2: source inventory is empty or excessive")
	}
	return standaloneStaticSortedRecordsV2(records), nil
}

func standaloneStaticReadFileV2(
	root, relative, id string,
	kind uint16,
	optional bool,
) (SourceRecordV1, error) {
	if filepath.IsAbs(relative) || strings.Contains(relative, "\\") ||
		relative == ".." || strings.HasPrefix(relative, "../") {
		return SourceRecordV1{}, fmt.Errorf("standalone static V2: invalid repository source path")
	}
	absolute := filepath.Join(root, filepath.FromSlash(relative))
	record, err := standaloneStaticReadAbsoluteV2(absolute, id, kind)
	if optional && errors.Is(err, os.ErrNotExist) {
		return SourceRecordV1{Path: id, Kind: kind}, nil
	}
	return record, err
}

func standaloneStaticReadAbsoluteV2(absolute, id string, kind uint16) (SourceRecordV1, error) {
	if len(id) == 0 || len(id) > 0xffff || !filepath.IsAbs(absolute) {
		return SourceRecordV1{}, fmt.Errorf("standalone static V2: invalid source identity")
	}
	if err := standaloneStaticRejectSymlinksV2(absolute); err != nil {
		return SourceRecordV1{}, err
	}
	before, err := os.Stat(absolute)
	if err != nil {
		return SourceRecordV1{}, err
	}
	if !before.Mode().IsRegular() {
		return SourceRecordV1{}, fmt.Errorf("standalone static V2: nonregular source %s", id)
	}
	raw, err := os.ReadFile(absolute)
	if err != nil {
		return SourceRecordV1{}, err
	}
	after, err := os.Stat(absolute)
	if err != nil || before.Size() != after.Size() || !before.ModTime().Equal(after.ModTime()) {
		return SourceRecordV1{}, fmt.Errorf("standalone static V2: source changed during read %s", id)
	}
	return SourceRecordV1{
		Path:   id,
		Kind:   kind,
		Bytes:  uint64(len(raw)),
		Digest: sha256.Sum256(raw),
	}, nil
}

func standaloneStaticRejectSymlinksV2(absolute string) error {
	current := string(filepath.Separator)
	for _, component := range strings.Split(
		strings.TrimPrefix(filepath.Clean(absolute), current),
		current,
	) {
		current = filepath.Join(current, component)
		info, err := os.Lstat(current)
		if err != nil {
			return err
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("standalone static V2: symlink source component %s", current)
		}
	}
	return nil
}

func standaloneStaticSortedRecordsV2(records []SourceRecordV1) []SourceRecordV1 {
	sort.Slice(records, func(i, j int) bool {
		return bytes.Compare([]byte(records[i].Path), []byte(records[j].Path)) < 0
	})
	return records
}

func standaloneStaticRequireRecordPinV2(records []SourceRecordV1, count int, want string) error {
	if len(records) != count {
		return fmt.Errorf("source record count changed: got %d, want %d", len(records), count)
	}
	ordered := standaloneStaticSortedRecordsV2(append([]SourceRecordV1(nil), records...))
	encoded, err := encodeSourceRecordsV1(ordered)
	if err != nil {
		return err
	}
	if fmt.Sprintf("%x", sha256.Sum256(encoded)) != want {
		return fmt.Errorf("source record content changed")
	}
	return nil
}

func standaloneStaticCheckDecoderV2(records []SourceRecordV1) error {
	const prefix = "module/golang.org/x/arch@v0.31.0/x86/x86asm/"
	var decoder []SourceRecordV1
	for _, record := range records {
		if strings.HasPrefix(record.Path, prefix) {
			decoder = append(decoder, record)
		}
	}
	if err := standaloneStaticRequireRecordPinV2(
		decoder,
		8,
		standaloneStaticDecoderFilesSHA256V2,
	); err != nil {
		return fmt.Errorf("standalone static V2: x/arch decoder source: %w", err)
	}
	return nil
}

func verifyStandaloneStaticMetadataV2(root string, metadata []SourceRecordV1) error {
	for _, recorded := range metadata {
		relative := strings.TrimPrefix(recorded.Path, "repo/")
		if relative == recorded.Path {
			return fmt.Errorf("standalone static V2: malformed metadata identity")
		}
		current, err := standaloneStaticReadFileV2(root, relative, recorded.Path, recorded.Kind, true)
		if err != nil || current != recorded {
			return fmt.Errorf("standalone static V2: repository metadata changed during probe: %s", relative)
		}
	}
	return nil
}

// BuildStandaloneStaticBundleV2 produces a candidate RTM-V1-schema bundle.
// It does not install a trust root; only a later audited generated pin can do
// that. The V1 generator, V1 units, and non-Linux denials are never modified.
func BuildStandaloneStaticBundleV2(root string) (StandaloneStaticBundleV2, error) {
	closure, err := CollectStandaloneStaticClosureV2(root)
	if err != nil {
		return StandaloneStaticBundleV2{}, err
	}
	producerRecords, err := standaloneStaticMergeRecordsV2(
		closure.ProducerRecords,
		closure.ModuleRecords,
		[]SourceRecordV1{closure.BuildRecord},
	)
	if err != nil {
		return StandaloneStaticBundleV2{}, err
	}
	linkerRecords, err := standaloneStaticMergeRecordsV2(
		closure.LinkerRecords,
		closure.ModuleRecords,
		[]SourceRecordV1{closure.BuildRecord},
	)
	if err != nil {
		return StandaloneStaticBundleV2{}, err
	}
	producerDigest, generatorDigest, err := standaloneStaticProducerDigestV2(producerRecords)
	if err != nil {
		return StandaloneStaticBundleV2{}, err
	}
	linkerDigest, err := standaloneStaticLinkerDigestV2(linkerRecords)
	if err != nil {
		return StandaloneStaticBundleV2{}, err
	}
	goDigest, err := currentGoDistributionDigestV1()
	if err != nil {
		return StandaloneStaticBundleV2{}, err
	}
	registryDigest, err := tobj.ParseContractDigest(
		"sha256:" + tobj.ObjectContractRegistrySchemaDigestV1,
	)
	if err != nil {
		return StandaloneStaticBundleV2{}, err
	}
	provider, err := memrt.BuildLinuxX64V2FullObject()
	if err != nil {
		return StandaloneStaticBundleV2{}, err
	}
	units, err := trustedunits.BuildRuntimeTrustedUnitsStandaloneStaticV2(provider)
	if err != nil {
		return StandaloneStaticBundleV2{}, err
	}
	bundle := BundleV1{
		Units:           units,
		ProducerRecords: producerRecords,
		LinkerRecords:   linkerRecords,
		ProducerSetDigests: map[runtimeobjecttrust.TargetIDV1][32]byte{
			runtimeobjecttrust.TargetLinuxX64: producerDigest,
		},
		GeneratorSourceDigest: generatorDigest,
		LinkerSourceDigest:    linkerDigest,
		GoDistributionDigest:  goDigest,
		RegistrySchemaDigest:  registryDigest,
	}
	manifest, declarations, declarationBytes, err := buildLinuxManifestV1(bundle, units)
	if err != nil {
		return StandaloneStaticBundleV2{}, err
	}
	manifestBytes, err := runtimeobjecttrust.MarshalManifestV1(manifest)
	if err != nil {
		return StandaloneStaticBundleV2{}, err
	}
	if _, err := runtimeobjecttrust.ParseManifestV1(manifestBytes); err != nil {
		return StandaloneStaticBundleV2{}, err
	}
	bundle.LinuxManifest = manifest
	bundle.LinuxManifestBytes = manifestBytes
	bundle.Declarations = declarations
	bundle.DeclarationBytes = declarationBytes
	return StandaloneStaticBundleV2{Bundle: bundle, Closure: closure}, nil
}

func standaloneStaticMergeRecordsV2(sets ...[]SourceRecordV1) ([]SourceRecordV1, error) {
	byPath := make(map[string]SourceRecordV1)
	for _, set := range sets {
		for _, record := range set {
			if previous, exists := byPath[record.Path]; exists && previous != record {
				return nil, fmt.Errorf("standalone static V2: inconsistent source identity %s", record.Path)
			}
			byPath[record.Path] = record
		}
	}
	if len(byPath) == 0 || len(byPath) > 8192 {
		return nil, fmt.Errorf("standalone static V2: source closure extent is invalid")
	}
	records := make([]SourceRecordV1, 0, len(byPath))
	for _, record := range byPath {
		records = append(records, record)
	}
	return standaloneStaticSortedRecordsV2(records), nil
}

func standaloneStaticProducerDigestV2(records []SourceRecordV1) ([32]byte, [32]byte, error) {
	encoded, err := encodeSourceRecordsV1(records)
	if err != nil {
		return [32]byte{}, [32]byte{}, err
	}
	if len(encoded) > 32<<20 || len(version.CompilerVersion) == 0 ||
		len(version.CompilerVersion) > 127 {
		return [32]byte{}, [32]byte{}, fmt.Errorf(
			"standalone static V2: producer source preimage is invalid",
		)
	}
	preimage := append([]byte("tetra.runtime-object.standalone-static.producer-set.v2\n"),
		binary.LittleEndian.AppendUint32(nil, uint32(runtimeobjecttrust.TargetLinuxX64))...)
	preimage = binary.LittleEndian.AppendUint32(preimage, 2)
	preimage = binary.LittleEndian.AppendUint16(preimage, uint16(len(version.CompilerVersion)))
	preimage = append(preimage, version.CompilerVersion...)
	preimage = binary.LittleEndian.AppendUint32(preimage, uint32(len(records)))
	preimage = append(preimage, encoded...)
	return sha256.Sum256(preimage), sha256.Sum256(encoded), nil
}

func standaloneStaticLinkerDigestV2(records []SourceRecordV1) ([32]byte, error) {
	encoded, err := encodeSourceRecordsV1(records)
	if err != nil {
		return [32]byte{}, err
	}
	if len(encoded) > 32<<20 {
		return [32]byte{}, fmt.Errorf("standalone static V2: linker source preimage is excessive")
	}
	return sha256.Sum256(
		append([]byte("tetra.runtime-object.standalone-static.linker-source.v2\n"), encoded...),
	), nil
}

// RenderLinuxStandaloneStaticGoV2 emits only the new positive compiled root.
// It never rewrites the V1 Linux or denial generated files.
func RenderLinuxStandaloneStaticGoV2(candidate StandaloneStaticBundleV2) ([]byte, error) {
	bundle := candidate.Bundle
	if len(bundle.LinuxManifestBytes) == 0 || len(bundle.DeclarationBytes) != 4 ||
		len(bundle.LinuxManifest.Entries) != 4 || bundle.LinuxManifest.Entries[0].GeneratorVersion != 2 {
		return nil, fmt.Errorf("standalone static V2: incomplete generated bundle")
	}
	var out bytes.Buffer
	out.WriteString(
		"// Code generated by generate-runtime-object-trust-standalone-static-v2; DO NOT EDIT.\n",
	)
	out.WriteString("package runtimeobjecttrust\n\n")
	writeByteSliceV1(
		&out,
		"embeddedLinuxX64StandaloneStaticManifestBytesV2",
		bundle.LinuxManifestBytes,
	)
	writeDigestV1(
		&out,
		"embeddedLinuxX64StandaloneStaticManifestDigestV2",
		sha256.Sum256(bundle.LinuxManifestBytes),
	)
	writeDigestV1(
		&out,
		"embeddedLinuxX64StandaloneStaticGeneratorSourceDigestV2",
		bundle.GeneratorSourceDigest,
	)
	writeDigestV1(
		&out,
		"embeddedLinuxX64StandaloneStaticProducerSetDigestV2",
		bundle.LinuxManifest.ProducerSetDigest,
	)
	out.WriteString(
		"var embeddedLinuxX64StandaloneStaticDeclarationsV2 = []embeddedDeclarationRecordV1{\n",
	)
	for index, raw := range bundle.DeclarationBytes {
		fmt.Fprintf(&out, "{EntryIndex: %d, Bytes: []byte{\n", index)
		writeByteValuesV1(&out, raw)
		out.WriteString("}, Digest: [32]byte{\n")
		value := sha256.Sum256(raw)
		writeByteValuesV1(&out, value[:])
		out.WriteString("}},\n")
	}
	out.WriteString("}\n")
	formatted, err := format.Source(out.Bytes())
	if err != nil {
		return nil, fmt.Errorf("standalone static V2: format generated Go: %w", err)
	}
	return formatted, nil
}

// RenderStandaloneStaticInventoryV2 renders the exact generated manifest and
// source-input inventory. Its command is fixed and does not name a V1 output.
func RenderStandaloneStaticInventoryV2(candidate StandaloneStaticBundleV2) ([]byte, error) {
	bundle := candidate.Bundle
	if len(bundle.LinuxManifestBytes) == 0 || len(bundle.LinuxManifest.Entries) != 4 ||
		len(bundle.Declarations) != 4 || len(bundle.Units) != 4 {
		return nil, fmt.Errorf("standalone static V2: incomplete inventory bundle")
	}
	records, err := standaloneStaticMergeRecordsV2(bundle.ProducerRecords, bundle.LinkerRecords)
	if err != nil {
		return nil, err
	}
	inputs := make([]any, len(records))
	for index, record := range records {
		class := "Repository"
		if strings.HasPrefix(record.Path, "module/") || strings.HasPrefix(record.Path, "module-cache/") {
			class = "Module"
		} else if strings.HasPrefix(record.Path, "source-view/") {
			class = "SourceView"
		} else if strings.HasPrefix(record.Path, "settings/") {
			class = "BuildSettings"
		}
		inputs[index] = map[string]any{
			"bytes": record.Bytes, "class": class, "kind": record.Kind,
			"path": record.Path, "sha256": prefixedDigestV1(record.Digest),
		}
	}
	entries := make([]any, 4)
	declarations := make([]any, 4)
	for index, entry := range bundle.LinuxManifest.Entries {
		entries[index] = inventoryEntryV1(entry)
		declarations[index] = inventoryDeclarationV1(index, bundle, entry)
	}
	inventory := map[string]any{
		"schema": "tetra.runtime-object-trust-manifest.standalone-static.v2",
		"target": "linux-x64", "target_id": 1,
		"generator": map[string]any{
			"name": "generate-runtime-object-trust-standalone-static-v2",
			"command": "/usr/bin/bash " +
				"scripts/dev/generate-runtime-object-trust-standalone-static-v2.sh",
			"producer_set_sha256": prefixedDigestV1(bundle.LinuxManifest.ProducerSetDigest),
			"source_sha256":       prefixedDigestV1(bundle.GeneratorSourceDigest),
		},
		"manifest_bytes":            len(bundle.LinuxManifestBytes),
		"manifest_sha256":           prefixedDigestV1(sha256.Sum256(bundle.LinuxManifestBytes)),
		"producer_set_sha256":       prefixedDigestV1(bundle.LinuxManifest.ProducerSetDigest),
		"toolchain_contract_sha256": prefixedDigestV1(bundle.LinuxManifest.ToolchainContractDigest),
		"linker_source_sha256":      prefixedDigestV1(bundle.LinkerSourceDigest),
		"go_distribution_sha256":    prefixedDigestV1(bundle.GoDistributionDigest),
		"site_count":                len(bundle.LinuxManifest.Sites),
		"entries":                   entries, "declarations": declarations, "inputs": inputs,
	}
	raw, err := json.Marshal(inventory)
	if err != nil {
		return nil, err
	}
	return strictjson.Canonicalize(raw)
}
