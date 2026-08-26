package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
)

type options struct {
	SourceRoot string
	OutputRoot string
	Cargo      string
	Network    string
	Jobs       int
}

type sourceRow struct {
	Ordinal int    `json:"ordinal"`
	Path    string `json:"path"`
	Bytes   int64  `json:"bytes"`
	SHA256  string `json:"sha256"`
}

type buildReceipt struct {
	Schema         string      `json:"schema"`
	TaskID         string      `json:"task_id"`
	ClaimScope     string      `json:"claim_scope"`
	NetworkPolicy  string      `json:"network_policy"`
	Jobs           int         `json:"jobs"`
	SourceCount    int         `json:"source_count"`
	Sources        []sourceRow `json:"sources"`
	SourceTreeRoot string      `json:"source_tree_root"`
	Status         string      `json:"status"`
	Promotable     bool        `json:"promotable"`
	Authority      string      `json:"authority"`
}

func run(args []string) error {
	o, err := parseOptions(args)
	if err != nil {
		return err
	}
	rows, root, err := sourceClosure(o.SourceRoot)
	if err != nil {
		return err
	}
	if err := os.Mkdir(o.OutputRoot, 0o700); err != nil {
		return fmt.Errorf("create native output root: %w", err)
	}
	target := filepath.Join(o.OutputRoot, "target")
	cargoHome := filepath.Join(o.OutputRoot, "cargo-home")
	if err := os.Mkdir(cargoHome, 0o700); err != nil {
		return err
	}
	command := exec.Command(
		o.Cargo,
		"test",
		"--manifest-path",
		filepath.Join(o.SourceRoot, "Cargo.toml"),
		"--offline",
		"--locked",
		"--tests",
		"--target-dir",
		target,
	)
	command.Env = []string{
		"CARGO_HOME=" + cargoHome,
		"CARGO_NET_OFFLINE=true",
		"LC_ALL=C",
		"RUST_BACKTRACE=0",
		"SOURCE_DATE_EPOCH=0",
		"TZ=UTC",
	}
	command.Stdout = os.Stdout
	command.Stderr = os.Stderr
	if err := command.Run(); err != nil {
		return fmt.Errorf("locked offline Cargo build failed: %w", err)
	}
	receipt := buildReceipt{
		Schema:         "tetra.actors.actor-broker-native-build.v1",
		TaskID:         "V1-069C",
		ClaimScope:     "SUBSTRATE_REHEARSAL_ONLY",
		NetworkPolicy:  "NO_SOCKET",
		Jobs:           1,
		SourceCount:    len(rows),
		Sources:        rows,
		SourceTreeRoot: root,
		Status:         "PASS",
		Promotable:     false,
		Authority:      "NONAUTHORITY_FOR_V1_104",
	}
	raw, err := json.MarshalIndent(receipt, "", "  ")
	if err != nil {
		return err
	}
	raw = append(raw, '\n')
	return os.WriteFile(filepath.Join(o.OutputRoot, "native-build.json"), raw, 0o600)
}

func parseOptions(args []string) (options, error) {
	flags := flag.NewFlagSet("build-actor-broker-native", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	var o options
	flags.StringVar(&o.SourceRoot, "source-root", "", "")
	flags.StringVar(&o.OutputRoot, "out", "", "")
	flags.StringVar(&o.Cargo, "cargo", "", "")
	flags.StringVar(&o.Network, "network", "", "")
	flags.IntVar(&o.Jobs, "jobs", 0, "")
	if err := flags.Parse(args); err != nil || flags.NArg() != 0 {
		return o, errors.New("invalid build-actor-broker-native argument grammar")
	}
	if !filepath.IsAbs(o.SourceRoot) || !filepath.IsAbs(o.OutputRoot) ||
		!filepath.IsAbs(o.Cargo) || o.Network != "deny" || o.Jobs != 1 {
		return o, errors.New("native build requires absolute roots, deny, and one job")
	}
	return o, nil
}

func sourceClosure(root string) ([]sourceRow, string, error) {
	var paths []string
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if path == root {
			return nil
		}
		if entry.Type()&os.ModeSymlink != 0 {
			return errors.New("actor broker source closure contains a symlink")
		}
		if entry.IsDir() && (entry.Name() == "target" || entry.Name() == ".git") {
			return filepath.SkipDir
		}
		if entry.Type().IsRegular() {
			relative, err := filepath.Rel(root, path)
			if err != nil {
				return err
			}
			paths = append(paths, filepath.ToSlash(relative))
		}
		return nil
	})
	if err != nil {
		return nil, "", err
	}
	sort.Strings(paths)
	rows := make([]sourceRow, 0, len(paths))
	hash := sha256.New()
	for ordinal, relative := range paths {
		raw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(relative)))
		if err != nil {
			return nil, "", err
		}
		digest := sha256.Sum256(raw)
		encoded := hex.EncodeToString(digest[:])
		rows = append(rows, sourceRow{
			Ordinal: ordinal,
			Path:    relative,
			Bytes:   int64(len(raw)),
			SHA256:  encoded,
		})
		fmt.Fprintf(hash, "%d:%s:%d:%s\n", ordinal, relative, len(raw), encoded)
	}
	if len(rows) == 0 || !containsSource(paths, "Cargo.toml") ||
		!containsSource(paths, "Cargo.lock") {
		return nil, "", errors.New("actor broker source closure is incomplete")
	}
	return rows, hex.EncodeToString(hash.Sum(nil)), nil
}

func containsSource(paths []string, target string) bool {
	for _, path := range paths {
		if strings.EqualFold(path, target) {
			return true
		}
	}
	return false
}

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
