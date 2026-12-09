package runtimeobjecttrustgen

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
)

type SourceRecordV1 struct {
	Path   string
	Kind   uint16
	Bytes  uint64
	Digest [32]byte
}

type goListPackageV1 struct {
	Dir        string
	Goroot     bool
	Standard   bool
	GoFiles    []string
	CgoFiles   []string
	SFiles     []string
	EmbedFiles []string
	Module     *struct {
		Path string
		Dir  string
		Main bool
	}
}

func collectSourceRecordsV1(root, pattern string, extraPaths []string) ([]SourceRecordV1, error) {
	command := exec.Command(filepath.Join(runtime.GOROOT(), "bin", "go"),
		"list", "-deps", "-json", "-buildvcs=false", pattern)
	command.Dir = root
	output, err := command.Output()
	if err != nil {
		if exit, ok := err.(*exec.ExitError); ok {
			return nil, fmt.Errorf(
				"runtime trust generator: go list %s: %s",
				pattern,
				strings.TrimSpace(string(exit.Stderr)),
			)
		}
		return nil, fmt.Errorf("runtime trust generator: go list %s: %w", pattern, err)
	}
	packages, err := decodeGoListPackagesV1(output)
	if err != nil {
		return nil, err
	}
	paths := make(map[string]uint16)
	for _, pkg := range packages {
		if pkg.Goroot || pkg.Standard {
			continue
		}
		if pkg.Module == nil || !pkg.Module.Main {
			return nil, fmt.Errorf(
				"runtime trust generator: external module dependency in %q",
				pkg.Dir,
			)
		}
		for _, set := range []struct {
			kind  uint16
			files []string
		}{
			{1, pkg.GoFiles},
			{1, pkg.CgoFiles},
			{2, pkg.SFiles},
			{3, pkg.EmbedFiles},
		} {
			for _, name := range set.files {
				absolute := filepath.Join(pkg.Dir, name)
				relative, err := filepath.Rel(root, absolute)
				if err != nil {
					return nil, err
				}
				relative = filepath.ToSlash(relative)
				if relative == "compiler/runtime/runtimeobjecttrust/generated_linux_x64.go" ||
					relative == "compiler/runtime/runtimeobjecttrust/generated_denials.go" ||
					relative == standaloneStaticGeneratedGoV2 {
					continue
				}
				if previous, exists := paths[relative]; !exists || set.kind < previous {
					paths[relative] = set.kind
				}
			}
		}
	}
	for _, path := range extraPaths {
		path = filepath.ToSlash(filepath.Clean(path))
		if _, exists := paths[path]; !exists {
			paths[path] = sourceKindForPathV1(path)
		}
	}
	ordered := make([]string, 0, len(paths))
	for path := range paths {
		ordered = append(ordered, path)
	}
	sort.Slice(ordered, func(i, j int) bool {
		return bytes.Compare([]byte(ordered[i]), []byte(ordered[j])) < 0
	})
	if len(ordered) == 0 || len(ordered) > 4096 {
		return nil, fmt.Errorf(
			"runtime trust generator: source count %d is out of range",
			len(ordered),
		)
	}
	records := make([]SourceRecordV1, len(ordered))
	for index, path := range ordered {
		record, err := readSourceRecordV1(root, path, paths[path])
		if err != nil {
			return nil, err
		}
		records[index] = record
	}
	return records, nil
}

func decodeGoListPackagesV1(raw []byte) ([]goListPackageV1, error) {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	packages := make([]goListPackageV1, 0, 64)
	for {
		var pkg goListPackageV1
		err := decoder.Decode(&pkg)
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("runtime trust generator: decode go list: %w", err)
		}
		packages = append(packages, pkg)
	}
	if len(packages) == 0 {
		return nil, fmt.Errorf("runtime trust generator: empty go list output")
	}
	return packages, nil
}

func readSourceRecordV1(root, relative string, kind uint16) (SourceRecordV1, error) {
	if err := validateRepositoryPathV1(relative); err != nil {
		return SourceRecordV1{}, err
	}
	absolute := filepath.Join(root, filepath.FromSlash(relative))
	if err := rejectSymlinkComponentsV1(root, absolute); err != nil {
		return SourceRecordV1{}, err
	}
	before, err := os.Stat(absolute)
	if err != nil {
		return SourceRecordV1{}, fmt.Errorf("runtime trust generator: stat %q: %w", relative, err)
	}
	if !before.Mode().IsRegular() {
		return SourceRecordV1{}, fmt.Errorf(
			"runtime trust generator: source %q is not regular",
			relative,
		)
	}
	raw, err := os.ReadFile(absolute)
	if err != nil {
		return SourceRecordV1{}, fmt.Errorf("runtime trust generator: read %q: %w", relative, err)
	}
	after, err := os.Stat(absolute)
	if err != nil || before.Size() != after.Size() || !before.ModTime().Equal(after.ModTime()) {
		return SourceRecordV1{}, fmt.Errorf(
			"runtime trust generator: source %q changed while hashing",
			relative,
		)
	}
	return SourceRecordV1{
		Path: relative, Kind: kind, Bytes: uint64(len(raw)), Digest: sha256.Sum256(raw),
	}, nil
}

func sourceKindForPathV1(path string) uint16 {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".go":
		return 1
	case ".s", ".asm":
		return 2
	default:
		return 4
	}
}

func validateRepositoryPathV1(path string) error {
	if len(path) == 0 || len(path) > 240 || !strings.Contains(path, "/") ||
		strings.HasPrefix(
			path,
			"/",
		) || strings.Contains(path, "\\") || strings.ContainsRune(path, 0) {
		return fmt.Errorf("runtime trust generator: invalid repository path %q", path)
	}
	for _, component := range strings.Split(path, "/") {
		if component == "" || component == "." || component == ".." {
			return fmt.Errorf("runtime trust generator: invalid repository path %q", path)
		}
	}
	return nil
}

func rejectSymlinkComponentsV1(root, absolute string) error {
	relative, err := filepath.Rel(root, absolute)
	if err != nil || strings.HasPrefix(relative, ".."+string(filepath.Separator)) ||
		relative == ".." {
		return fmt.Errorf("runtime trust generator: source escapes repository")
	}
	current := root
	for _, component := range strings.Split(relative, string(filepath.Separator)) {
		current = filepath.Join(current, component)
		info, err := os.Lstat(current)
		if err != nil {
			return err
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("runtime trust generator: symlink source component %q", current)
		}
	}
	return nil
}

func encodeSourceRecordsV1(records []SourceRecordV1) ([]byte, error) {
	preimage := make([]byte, 0, len(records)*80)
	for _, record := range records {
		if len(record.Path) > 0xffff {
			return nil, fmt.Errorf("runtime trust generator: source path is too long")
		}
		preimage = binary.LittleEndian.AppendUint16(preimage, uint16(len(record.Path)))
		preimage = binary.LittleEndian.AppendUint16(preimage, record.Kind)
		preimage = binary.LittleEndian.AppendUint64(preimage, record.Bytes)
		preimage = append(preimage, record.Path...)
		preimage = append(preimage, record.Digest[:]...)
	}
	return preimage, nil
}

func producerSetDigestV1(
	target uint32,
	generatorVersion uint32,
	compilerVersion string,
	records []SourceRecordV1,
) ([32]byte, [32]byte, error) {
	encoded, err := encodeSourceRecordsV1(records)
	if err != nil {
		return [32]byte{}, [32]byte{}, err
	}
	preimage := make([]byte, 0, len(encoded)+256)
	preimage = append(preimage, "tetra.runtime-object.producer-set.v1\n"...)
	preimage = binary.LittleEndian.AppendUint32(preimage, target)
	preimage = binary.LittleEndian.AppendUint32(preimage, generatorVersion)
	if len(compilerVersion) == 0 || len(compilerVersion) > 127 {
		return [32]byte{}, [32]byte{}, fmt.Errorf(
			"runtime trust generator: invalid compiler version",
		)
	}
	preimage = binary.LittleEndian.AppendUint16(preimage, uint16(len(compilerVersion)))
	preimage = append(preimage, compilerVersion...)
	preimage = binary.LittleEndian.AppendUint32(preimage, uint32(len(records)))
	preimage = append(preimage, encoded...)
	if len(preimage) > 32<<20 {
		return [32]byte{}, [32]byte{}, fmt.Errorf(
			"runtime trust generator: producer preimage exceeds 32 MiB",
		)
	}
	setDigest := sha256.Sum256(preimage)
	sourceDigest := sha256.Sum256(encoded)
	return setDigest, sourceDigest, nil
}

func sourceClosureDigestV1(records []SourceRecordV1) ([32]byte, error) {
	encoded, err := encodeSourceRecordsV1(records)
	if err != nil {
		return [32]byte{}, err
	}
	preimage := append([]byte("tetra.runtime-object.linker-source-closure.v1\n"), encoded...)
	return sha256.Sum256(preimage), nil
}

func toolchainContractDigestV1(
	target uint32,
	compilerVersion string,
	architectureDigest [32]byte,
	registryDigest [32]byte,
	producerDigest [32]byte,
	linkerDigest [32]byte,
	goDistributionDigest [32]byte,
) ([32]byte, error) {
	if len(compilerVersion) == 0 || len(compilerVersion) > 127 {
		return [32]byte{}, fmt.Errorf("runtime trust generator: invalid compiler version")
	}
	preimage := make([]byte, 0, 256)
	preimage = append(preimage, "tetra.runtime-object.toolchain-contract.v1\n"...)
	preimage = binary.LittleEndian.AppendUint32(preimage, target)
	preimage = binary.LittleEndian.AppendUint32(preimage, 1)
	preimage = binary.LittleEndian.AppendUint16(preimage, uint16(len(compilerVersion)))
	preimage = append(preimage, compilerVersion...)
	for _, digest := range [][32]byte{
		architectureDigest,
		registryDigest,
		producerDigest,
		linkerDigest,
		goDistributionDigest,
	} {
		if digest == ([32]byte{}) {
			return [32]byte{}, fmt.Errorf("runtime trust generator: zero toolchain component")
		}
		preimage = append(preimage, digest[:]...)
	}
	preimage = binary.LittleEndian.AppendUint32(preimage, 0) // fixed empty release build-tag set
	return sha256.Sum256(preimage), nil
}

const (
	pinnedGoDistributionVersionV1 = "go1.26.5-X:nodwarf5"
	pinnedGoDistributionGOOSV1    = "linux"
	pinnedGoDistributionGOARCHV1  = "amd64"
	pinnedGoDistributionFileV1    = "go1.26.5.linux-amd64.tar.gz"
	pinnedGoDistributionSHA256V1  = "5c2c3b16caefa1d968a94c1daca04a7ca301a496d9b086e17ad77bb81393f053"
)

func pinnedGoDistributionArchiveDigestV1(version, goos, goarch string) ([32]byte, error) {
	if version != pinnedGoDistributionVersionV1 ||
		goos != pinnedGoDistributionGOOSV1 || goarch != pinnedGoDistributionGOARCHV1 {
		return [32]byte{}, fmt.Errorf(
			"runtime trust generator: unpinned Go distribution %q %s/%s; require %q %s/%s (%s)",
			version, goos, goarch,
			pinnedGoDistributionVersionV1,
			pinnedGoDistributionGOOSV1,
			pinnedGoDistributionGOARCHV1,
			pinnedGoDistributionFileV1,
		)
	}
	raw, err := hex.DecodeString(pinnedGoDistributionSHA256V1)
	if err != nil || len(raw) != sha256.Size {
		return [32]byte{}, fmt.Errorf(
			"runtime trust generator: invalid compiled Go distribution archive digest",
		)
	}
	return [32]byte(raw), nil
}

func currentGoDistributionDigestV1() ([32]byte, error) {
	return pinnedGoDistributionArchiveDigestV1(runtime.Version(), runtime.GOOS, runtime.GOARCH)
}
