package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"

	"tetra_language/compiler/internal/runtimeobjecttrustvalidate"
)

const inventoryPathV1 = "docs/contracts/runtime/runtime-object-trust-manifest.v1.json"

type commandConfigV1 struct {
	InventoryPath string
	BinaryPath    string
	Target        string
	Profile       string
	EvidencePath  string
}

func main() {
	if err := runV1(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func runV1(arguments []string) error {
	config, err := parseArgumentsV1(arguments)
	if err != nil {
		return err
	}
	root, err := os.Getwd()
	if err != nil {
		return err
	}
	if _, err := os.Stat(filepath.Join(root, "go.mod")); err != nil {
		return fmt.Errorf("runtime trust validator: repository root required: %w", err)
	}
	// A failed current run may not leave a stale passing artifact.
	if err := os.Remove(filepath.Join(root, filepath.FromSlash(config.EvidencePath))); err != nil &&
		!os.IsNotExist(err) {
		return fmt.Errorf("runtime trust validator: remove stale evidence: %w", err)
	}
	inventory, err := readBoundedRegularV1(
		filepath.Join(root, filepath.FromSlash(config.InventoryPath)),
		32<<20,
	)
	if err != nil {
		return err
	}
	binaryBytes, err := readBoundedRegularV1(config.BinaryPath, 256<<20)
	if err != nil {
		return err
	}
	commit, dirty, err := gitIdentityV1(root)
	if err != nil {
		return err
	}
	sourceDigest, sourceInputs, err := validatorSourceIdentityV1(root)
	if err != nil {
		return err
	}
	evidence, err := runtimeobjecttrustvalidate.ValidateV1(
		runtimeobjecttrustvalidate.InputV1{
			InventoryBytes:        inventory,
			BinaryBytes:           binaryBytes,
			Profile:               config.Profile,
			Commit:                commit,
			Dirty:                 dirty,
			RepositoryRoot:        root,
			InventoryPath:         config.InventoryPath,
			BinaryLabel:           config.Profile + "-linked-binary",
			ValidatorSourceDigest: sourceDigest,
			ValidatorCommand:      canonicalValidatorCommandV1(config.Profile),
			ValidatorInputs:       sourceInputs,
		},
	)
	if err != nil {
		return err
	}
	return writeAtomicV1(
		filepath.Join(root, filepath.FromSlash(config.EvidencePath)),
		evidence,
	)
}

func parseArgumentsV1(arguments []string) (commandConfigV1, error) {
	var config commandConfigV1
	flags := flag.NewFlagSet("validate-runtime-object-trust-manifest", flag.ContinueOnError)
	flags.SetOutput(new(bytes.Buffer))
	flags.StringVar(&config.InventoryPath, "inventory", "", "generated inventory")
	flags.StringVar(&config.BinaryPath, "binary", "", "linked ELF binary")
	flags.StringVar(&config.Target, "target", "", "target")
	flags.StringVar(&config.Profile, "profile", "", "runtime profile")
	flags.StringVar(&config.EvidencePath, "evidence", "", "evidence output")
	if err := flags.Parse(arguments); err != nil {
		return config, fmt.Errorf("runtime trust validator: arguments: %w", err)
	}
	if flags.NArg() != 0 || config.InventoryPath != inventoryPathV1 ||
		config.BinaryPath == "" || config.Target != "linux-x64" {
		return config, fmt.Errorf(
			"runtime trust validator: arguments do not match an exact v1 mode",
		)
	}
	wantEvidence := ""
	switch config.Profile {
	case "standalone":
		wantEvidence = "docs/contracts/runtime/rtm-link-standalone-v1.json"
	case "kernel-combined":
		wantEvidence = "docs/contracts/runtime/rtm-link-combined-v1.json"
	default:
		return config, fmt.Errorf("runtime trust validator: unknown profile %q", config.Profile)
	}
	if filepath.ToSlash(filepath.Clean(config.InventoryPath)) != config.InventoryPath ||
		filepath.ToSlash(filepath.Clean(config.EvidencePath)) != wantEvidence {
		return config, fmt.Errorf(
			"runtime trust validator: arguments do not match an exact v1 mode",
		)
	}
	config.EvidencePath = wantEvidence
	return config, nil
}

func readBoundedRegularV1(path string, maximum int64) ([]byte, error) {
	info, err := os.Stat(path)
	if err != nil {
		return nil, fmt.Errorf("runtime trust validator: stat %q: %w", path, err)
	}
	if !info.Mode().IsRegular() || info.Size() < 1 || info.Size() > maximum {
		return nil, fmt.Errorf("runtime trust validator: invalid regular-file extent for %q", path)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("runtime trust validator: read %q: %w", path, err)
	}
	if int64(len(raw)) != info.Size() {
		return nil, fmt.Errorf("runtime trust validator: %q changed while reading", path)
	}
	return raw, nil
}

func gitIdentityV1(root string) (string, bool, error) {
	commitCommand := exec.Command("git", "rev-parse", "HEAD")
	commitCommand.Dir = root
	commitRaw, err := commitCommand.Output()
	if err != nil {
		return "", false, fmt.Errorf("runtime trust validator: git commit: %w", err)
	}
	commit := strings.TrimSpace(string(commitRaw))
	if len(commit) != 40 {
		return "", false, fmt.Errorf("runtime trust validator: invalid git commit identity")
	}
	statusCommand := exec.Command("git", "status", "--porcelain=v1", "--untracked-files=all")
	statusCommand.Dir = root
	statusRaw, err := statusCommand.Output()
	if err != nil {
		return "", false, fmt.Errorf("runtime trust validator: git status: %w", err)
	}
	return commit, len(statusRaw) != 0, nil
}

func validatorSourceIdentityV1(
	root string,
) ([32]byte, []runtimeobjecttrustvalidate.EvidenceInputV1, error) {
	paths := []string{
		"compiler/cmd/validate-runtime-object-trust-manifest-internal/main.go",
		"tools/cmd/validate-runtime-object-trust-manifest/main.go",
	}
	entries, err := os.ReadDir(filepath.Join(root, "compiler/internal/runtimeobjecttrustvalidate"))
	if err != nil {
		return [32]byte{}, nil, err
	}
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".go") ||
			strings.HasSuffix(entry.Name(), "_test.go") {
			continue
		}
		paths = append(paths, "compiler/internal/runtimeobjecttrustvalidate/"+entry.Name())
	}
	sort.Slice(paths, func(i, j int) bool {
		return bytes.Compare([]byte(paths[i]), []byte(paths[j])) < 0
	})
	hash := sha256.New()
	hash.Write([]byte("tetra.runtime-object.validator-source.v1\n"))
	inputs := make([]runtimeobjecttrustvalidate.EvidenceInputV1, len(paths))
	for index, path := range paths {
		raw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(path)))
		if err != nil {
			return [32]byte{}, nil, err
		}
		digest := sha256.Sum256(raw)
		if len(path) > 0xffff {
			return [32]byte{}, nil, fmt.Errorf("runtime trust validator: source path too long")
		}
		var size [8]byte
		binary.LittleEndian.PutUint64(size[:], uint64(len(raw)))
		hash.Write([]byte{byte(len(path)), byte(len(path) >> 8)})
		hash.Write([]byte(path))
		hash.Write(size[:])
		hash.Write(digest[:])
		inputs[index] = runtimeobjecttrustvalidate.EvidenceInputV1{
			Path: path, Class: "Existing", SHA256: "sha256:" + hex.EncodeToString(digest[:]),
		}
	}
	var digest [32]byte
	copy(digest[:], hash.Sum(nil))
	return digest, inputs, nil
}

func canonicalValidatorCommandV1(profile string) string {
	binding := "${TETRA_STANDALONE_OUTPUT}"
	evidence := "docs/contracts/runtime/rtm-link-standalone-v1.json"
	if profile == "kernel-combined" {
		binding = "${TETRA_COMBINED_OUTPUT}"
		evidence = "docs/contracts/runtime/rtm-link-combined-v1.json"
	}
	return "go run ./tools/cmd/validate-runtime-object-trust-manifest --inventory " +
		inventoryPathV1 + " --binary " + binding + " --target linux-x64 --profile " +
		profile + " --evidence " + evidence
}

func writeAtomicV1(path string, raw []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	temporary, err := os.CreateTemp(filepath.Dir(path), ".rtm-evidence-v1-*")
	if err != nil {
		return err
	}
	temporaryPath := temporary.Name()
	remove := true
	defer func() {
		if remove {
			_ = os.Remove(temporaryPath)
		}
	}()
	if err := temporary.Chmod(0o644); err != nil {
		_ = temporary.Close()
		return err
	}
	if _, err := temporary.Write(raw); err != nil {
		_ = temporary.Close()
		return err
	}
	if err := temporary.Sync(); err != nil {
		_ = temporary.Close()
		return err
	}
	if err := temporary.Close(); err != nil {
		return err
	}
	if err := os.Rename(temporaryPath, path); err != nil {
		return err
	}
	remove = false
	return nil
}
