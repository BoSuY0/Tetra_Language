package command

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

type buildReceiptOptions struct {
	Repo             string
	Source           string
	Output           string
	OutputPrefix     string
	KernelA          string
	KernelB          string
	InitramfsA       string
	InitramfsB       string
	ConfigA          string
	ConfigB          string
	ManifestA        string
	ManifestB        string
	StaticResult     staticResult
	ToolchainBinding *toolchainBinding
}

type buildReceipt struct {
	Schema        string             `json:"schema"`
	SchemaVersion int                `json:"schema_version"`
	TaskID        string             `json:"task_id"`
	ClaimScope    string             `json:"claim_scope"`
	KernelSource  buildSource        `json:"kernel_source"`
	ToolchainLock toolchainBinding   `json:"toolchain_lock"`
	Inputs        []buildObject      `json:"inputs"`
	Projections   []projectionResult `json:"projections"`
	Build         buildParameters    `json:"build"`
	Outputs       []buildObject      `json:"outputs"`
	Nonclaims     []string           `json:"nonclaims"`
}

type buildSource struct {
	SourceID      string `json:"source_id"`
	Version       string `json:"version"`
	ArchiveBytes  int64  `json:"archive_bytes"`
	ArchiveSHA256 string `json:"archive_sha256"`
}

type buildObject struct {
	Ordinal int    `json:"ordinal"`
	Path    string `json:"path"`
	Bytes   int64  `json:"bytes"`
	SHA256  string `json:"sha256"`
}

type buildParameters struct {
	NetworkPolicy  string            `json:"network_policy"`
	CleanRootCount int               `json:"clean_root_count"`
	DoubleClean    bool              `json:"double_clean"`
	Jobs           int               `json:"jobs"`
	Argv           []string          `json:"argv"`
	Environment    map[string]string `json:"environment"`
	ModuleCount    int               `json:"module_count"`
	ConfigEqual    bool              `json:"config_equal"`
	KernelEqual    bool              `json:"kernel_equal"`
	InitramfsEqual bool              `json:"initramfs_equal"`
	ManifestEqual  bool              `json:"manifest_equal"`
}

var traceBuildInputPaths = []string{
	"docs/contracts/release/trace-isolation-build.v1.schema.json",
	"docs/contracts/release/trace-isolation-hook-manifest.v1.schema.json",
	"docs/contracts/release/trace-isolation-receipt.v1.schema.json",
	tracePatchPath,
	traceFragmentPath,
	traceConfigPath,
	traceABIPath,
	traceArchPath,
	traceFixtureRoot + "/abi_layout.c",
	traceFixtureRoot + "/mutations.json",
	traceFixtureRoot + "/trace_isolation_fixture.h",
	traceFixtureRoot + "/trace_isolation_init.c",
	traceFixtureRoot + "/trace_role_fixture.S",
	"scripts/release/build-trace-isolation-kernel.sh",
	"tools/internal/repocmd/verify-trace-isolation-build/build.go",
	"tools/internal/repocmd/verify-trace-isolation-build/elf.go",
	"tools/internal/repocmd/verify-trace-isolation-build/main.go",
	"tools/internal/repocmd/verify-trace-isolation-build/receipt.go",
	"tools/internal/repocmd/verify-trace-isolation-build/verify.go",
}

func writeBuildReceipt(options buildReceiptOptions) error {
	if options.ToolchainBinding == nil {
		return errors.New("a verified ToolchainLockV2 binding is required")
	}
	required := map[string]string{
		"output":          options.Output,
		"output prefix":   options.OutputPrefix,
		"kernel A":        options.KernelA,
		"kernel B":        options.KernelB,
		"initramfs A":     options.InitramfsA,
		"initramfs B":     options.InitramfsB,
		"config A":        options.ConfigA,
		"config B":        options.ConfigB,
		"hook manifest A": options.ManifestA,
		"hook manifest B": options.ManifestB,
	}
	for label, value := range required {
		if value == "" {
			return fmt.Errorf("%s path is required", label)
		}
	}
	if err := requireEqualFiles("generated config", options.ConfigA, options.ConfigB); err != nil {
		return err
	}
	if err := requireEqualFiles("kernel image", options.KernelA, options.KernelB); err != nil {
		return err
	}
	if err := requireEqualFiles("initramfs", options.InitramfsA, options.InitramfsB); err != nil {
		return err
	}
	if err := requireEqualFiles("hook manifest", options.ManifestA, options.ManifestB); err != nil {
		return err
	}
	if err := requireEqualFiles("declared full config", options.ConfigA,
		filepath.Join(options.Repo, filepath.FromSlash(traceConfigPath))); err != nil {
		return err
	}

	_, sourceBytes, err := digestFile(options.Source)
	if err != nil {
		return err
	}
	inputs := make([]buildObject, 0, len(traceBuildInputPaths))
	for ordinal, relative := range traceBuildInputPaths {
		object, err := buildObjectForPath(ordinal, relative,
			filepath.Join(options.Repo, filepath.FromSlash(relative)))
		if err != nil {
			return fmt.Errorf("build input %s: %w", relative, err)
		}
		inputs = append(inputs, object)
	}
	outputs := make([]buildObject, 0, 4)
	for ordinal, item := range []struct {
		label string
		path  string
	}{
		{traceConfigPath, options.ConfigA},
		{"reports/v1_0/security/trace-isolation-hook-manifest.v1.json", options.ManifestA},
		{"reports/v1_0/security/bzImage-tetra-trace-v1", options.KernelA},
		{"reports/v1_0/security/trace-isolation-initramfs.v1.cpio", options.InitramfsA},
	} {
		object, err := buildObjectForPath(ordinal, item.label, item.path)
		if err != nil {
			return fmt.Errorf("build output %s: %w", item.label, err)
		}
		outputs = append(outputs, object)
	}
	receipt := buildReceipt{
		Schema:        "tetra.security.trace-isolation-build.v1",
		SchemaVersion: 1,
		TaskID:        "V1-041T",
		ClaimScope:    "STATIC_BUILD_CONSISTENCY_ONLY",
		KernelSource: buildSource{
			SourceID:      "SL-LINUX-6_18_38",
			Version:       "6.18.38",
			ArchiveBytes:  sourceBytes,
			ArchiveSHA256: linuxSourceSHA256,
		},
		ToolchainLock: *options.ToolchainBinding,
		Inputs:        inputs,
		Projections:   append([]projectionResult(nil), options.StaticResult.Projections...),
		Build: buildParameters{
			NetworkPolicy:  "DENY",
			CleanRootCount: 2,
			DoubleClean:    true,
			Jobs:           16,
			Argv: []string{
				"bash", "scripts/release/build-trace-isolation-kernel.sh",
				"--network", "deny", "--double-clean", "--source", options.Source,
				"--out", options.OutputPrefix,
			},
			Environment: map[string]string{
				"KBUILD_BUILD_HOST":      "tetra",
				"KBUILD_BUILD_TIMESTAMP": "1970-01-01 00:00:00 +0000",
				"KBUILD_BUILD_USER":      "tetra",
				"KBUILD_BUILD_VERSION":   "1",
				"LC_ALL":                 "C",
				"SOURCE_DATE_EPOCH":      "0",
				"TZ":                     "UTC",
			},
			ModuleCount:    0,
			ConfigEqual:    true,
			KernelEqual:    true,
			InitramfsEqual: true,
			ManifestEqual:  true,
		},
		Outputs: outputs,
		Nonclaims: []string{
			"NO_BOOT_OR_RUNTIME_ISOLATION_CLAIM",
			"NO_HARDWARE_QUALIFICATION_CLAIM",
		},
	}
	return writeJSONFile(options.Output, receipt)
}

func buildObjectForPath(ordinal int, label, path string) (buildObject, error) {
	digest, size, err := digestFile(path)
	if err != nil {
		return buildObject{}, err
	}
	return buildObject{Ordinal: ordinal, Path: label, Bytes: size, SHA256: digest}, nil
}

func requireEqualFiles(subject, left, right string) error {
	leftRaw, err := os.ReadFile(left)
	if err != nil {
		return fmt.Errorf("read first %s: %w", subject, err)
	}
	rightRaw, err := os.ReadFile(right)
	if err != nil {
		return fmt.Errorf("read second %s: %w", subject, err)
	}
	if len(leftRaw) == 0 || !bytes.Equal(leftRaw, rightRaw) {
		return fmt.Errorf("%s outputs are not nonempty and byte-identical", subject)
	}
	return nil
}
