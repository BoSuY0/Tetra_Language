package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"tetra_language/tools/internal/dynamicbootstrap"
)

type repeatedPaths []string

func (paths *repeatedPaths) String() string {
	return fmt.Sprintf("%v", []string(*paths))
}

func (paths *repeatedPaths) Set(value string) error {
	*paths = append(*paths, value)
	return nil
}

func execute(args []string, now time.Time, allowFixtures bool) error {
	flags := flag.NewFlagSet("select-dynamic-bootstrap-host-pair", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	var observations repeatedPaths
	var registryPath string
	var capabilityPath string
	var outputPath string
	flags.Var(&observations, "host-observation", "runtime host observation; required exactly twice")
	flags.StringVar(&registryPath, "backend-registry", "", "versioned VMM backend registry")
	flags.StringVar(&capabilityPath, "capability-receipt", "", "V2 host-pair capability receipt")
	flags.StringVar(&outputPath, "out", "", "create-once selection output")
	if err := flags.Parse(args); err != nil {
		return fmt.Errorf("ARGUMENT_INVALID: %w", err)
	}
	if flags.NArg() != 0 {
		return fmt.Errorf("UNEXPECTED_POSITIONAL_ARGUMENT")
	}
	if len(observations) != 2 {
		return fmt.Errorf("EXACTLY_TWO_HOST_OBSERVATIONS_REQUIRED")
	}
	if registryPath == "" || capabilityPath == "" || outputPath == "" {
		return fmt.Errorf("REQUIRED_ARGUMENT_MISSING")
	}
	repositoryRoot, err := findRepositoryRoot(registryPath)
	if err != nil {
		return err
	}
	profile, err := dynamicbootstrap.LoadProfile(
		filepath.Join(repositoryRoot, "docs/release/v1_0/dynamic-heterogeneous-bootstrap-host-profile.v2.json"),
	)
	if err != nil {
		return fmt.Errorf("HOST_PROFILE_INVALID: %w", err)
	}
	registry, err := dynamicbootstrap.LoadRegistry(registryPath, repositoryRoot)
	if err != nil {
		return err
	}
	documents := make([]dynamicbootstrap.ObservationDocument, 2)
	for index, path := range observations {
		raw, err := readRegular(path)
		if err != nil {
			return err
		}
		documents[index], err = dynamicbootstrap.DecodeObservation(raw, allowFixtures)
		if err != nil {
			return err
		}
	}
	capabilityRaw, err := readRegular(capabilityPath)
	if err != nil {
		return err
	}
	capability, err := dynamicbootstrap.DecodeCapability(
		capabilityRaw, now.UTC(), allowFixtures,
	)
	if err != nil {
		return err
	}
	selection, err := dynamicbootstrap.SelectPair(
		documents, registry, profile, capability,
	)
	if err != nil {
		return err
	}
	payload := append(append([]byte(nil), selection.Canonical...), '\n')
	if err := writeNoReplace(outputPath, payload); err != nil {
		return err
	}
	return nil
}

func findRepositoryRoot(path string) (string, error) {
	absolute, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	for current := filepath.Dir(absolute); ; current = filepath.Dir(current) {
		if info, err := os.Lstat(filepath.Join(current, "go.mod")); err == nil && info.Mode().IsRegular() {
			return current, nil
		}
		parent := filepath.Dir(current)
		if parent == current {
			return "", fmt.Errorf("REPOSITORY_ROOT_NOT_FOUND")
		}
	}
}

func readRegular(path string) ([]byte, error) {
	file, err := openRegular(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	raw, err := io.ReadAll(io.LimitReader(file, (64<<20)+1))
	if err != nil {
		return nil, err
	}
	if len(raw) > 64<<20 {
		return nil, fmt.Errorf("CONTRACT_SIZE_LIMIT_EXCEEDED")
	}
	return raw, nil
}

func openRegular(path string) (*os.File, error) {
	absolute, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	for current := absolute; ; current = filepath.Dir(current) {
		info, err := os.Lstat(current)
		if err != nil {
			return nil, err
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return nil, fmt.Errorf("SYMLINK_PATH_REJECTED: %s", current)
		}
		parent := filepath.Dir(current)
		if parent == current {
			break
		}
	}
	info, err := os.Lstat(absolute)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("REGULAR_FILE_REQUIRED: %s", absolute)
	}
	return os.Open(absolute)
}

func writeNoReplace(path string, payload []byte) error {
	absolute, err := filepath.Abs(path)
	if err != nil {
		return err
	}
	parent := filepath.Dir(absolute)
	for current := parent; ; current = filepath.Dir(current) {
		info, err := os.Lstat(current)
		if err != nil {
			return err
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("SYMLINK_PATH_REJECTED: %s", current)
		}
		if current == parent && !info.IsDir() {
			return fmt.Errorf("OUTPUT_DIRECTORY_INVALID")
		}
		next := filepath.Dir(current)
		if next == current {
			break
		}
	}
	temporary, err := os.CreateTemp(parent, ".dynamic-bootstrap-selection-*.tmp")
	if err != nil {
		return err
	}
	temporaryPath := temporary.Name()
	defer os.Remove(temporaryPath)
	if err := temporary.Chmod(0o600); err != nil {
		temporary.Close()
		return err
	}
	if _, err := temporary.Write(payload); err != nil {
		temporary.Close()
		return err
	}
	if err := temporary.Sync(); err != nil {
		temporary.Close()
		return err
	}
	if err := temporary.Close(); err != nil {
		return err
	}
	if err := os.Link(temporaryPath, absolute); err != nil {
		return fmt.Errorf("OUTPUT_NO_REPLACE_FAILED: %w", err)
	}
	directory, err := os.Open(parent)
	if err != nil {
		return err
	}
	defer directory.Close()
	return directory.Sync()
}

func main() {
	if err := execute(os.Args[1:], time.Now().UTC(), false); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
}
