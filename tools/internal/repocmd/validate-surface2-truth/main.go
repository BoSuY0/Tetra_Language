package command

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"tetra_language/tools/validators/surface2truth"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout io.Writer, stderr io.Writer) int {
	flags := flag.NewFlagSet("validate-surface2-truth", flag.ContinueOnError)
	flags.SetOutput(stderr)
	root := flags.String("root", ".", "repository root to scan")
	outPath := flags.String("out", "", "optional path for the JSON truth-reset report")
	requirePromotable := flags.Bool(
		"require-promotable",
		false,
		"fail unless the report selects an explicitly trusted Surface 2 producer",
	)
	approvedBundle := flags.String(
		"approved-bundle",
		"",
		"repository-relative immutable Surface 2 approved golden bundle",
	)
	if err := flags.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return 0
		}
		return 2
	}
	if flags.NArg() != 0 {
		fmt.Fprintln(stderr, "validate-surface2-truth does not accept positional arguments")
		return 2
	}

	report, err := surface2truth.ScanRepository(*root)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	if strings.TrimSpace(*approvedBundle) != "" {
		if report.WorktreeDirty {
			fmt.Fprintln(stderr, "Surface 2 approved-bundle selection rejects a dirty worktree")
			return 1
		}
		if err := surface2truth.SelectApprovedBundle(*root, &report, *approvedBundle); err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
	}
	if err := surface2truth.Validate(report); err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	if *requirePromotable {
		if err := surface2truth.RequirePromotable(*root, report); err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
	}
	raw, err := json.MarshalIndent(report, "", "  ")
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	raw = append(raw, '\n')
	if strings.TrimSpace(*outPath) == "" {
		if _, err := stdout.Write(raw); err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
	} else if err := writeAtomic(*outPath, raw); err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}

	return 0
}

func writeAtomic(path string, raw []byte) (err error) {
	path = filepath.Clean(path)
	directory := filepath.Dir(path)
	if err := os.MkdirAll(directory, 0o755); err != nil {
		return fmt.Errorf("create report directory: %w", err)
	}
	temporary, err := os.CreateTemp(directory, ".surface2-truth-*.tmp")
	if err != nil {
		return fmt.Errorf("create temporary report: %w", err)
	}
	temporaryPath := temporary.Name()
	defer func() {
		_ = temporary.Close()
		if err != nil {
			_ = os.Remove(temporaryPath)
		}
	}()
	if err = temporary.Chmod(0o644); err != nil {
		return fmt.Errorf("set report permissions: %w", err)
	}
	if _, err = temporary.Write(raw); err != nil {
		return fmt.Errorf("write temporary report: %w", err)
	}
	if err = temporary.Sync(); err != nil {
		return fmt.Errorf("sync temporary report: %w", err)
	}
	if err = temporary.Close(); err != nil {
		return fmt.Errorf("close temporary report: %w", err)
	}
	if err = os.Rename(temporaryPath, path); err != nil {
		return fmt.Errorf("replace report: %w", err)
	}
	return nil
}

// Main runs this tool with the selected command arguments.
func Main() { main() }
