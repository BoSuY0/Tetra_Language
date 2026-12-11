package cmd

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"tetra_language/cli/internal/cmd/eco"
	"tetra_language/compiler"
	"tetra_language/internal/outputformat"
)

// ---- eco.go ----

const (
	ecoPermissionsModelV1    = "tetra.eco.permissions.v1"
	ecoLockSchemaV1          = "tetra.eco.lock.v1"
	ecoSeedSchemaV1          = "tetra.eco.seed.v1"
	ecoNeedMapSchemaV1       = "tetra.eco.needmap.v1"
	ecoTrustSnapshotSchemaV1 = "tetra.eco.trust-snapshot.v1"
	ecoMaterializerSchemaV1  = "tetra.eco.materialization.v1"
	ecoPublishSchemaV1       = "tetra.eco.publish.v1"
	ecoPublishSchemaV1Beta   = "tetra.eco.publish.v1beta"
	ecoMirrorSchemaV1        = "tetra.eco.mirror.v1"
	ecoPackageSchemaV1       = "tetra.eco.package.v1"
	ecoPackageMetadataPath   = "tetra.package.json"
)

func (cli cliInvocation) runEco(args []string, stdout, stderr io.Writer) int {
	if len(args) > 0 {
		switch args[0] {
		case "commit", "branch", "diff", "merge", "log", "push", "pull", "mirror":
			if err := cli.historyCommand(args[0], args[1:], stdout); err != nil {
				fmt.Fprintln(stderr, "eco:", err)
				return 1
			}
			return 0
		}
	}
	return ecopm.Run(args, stdout, stderr, map[string]ecopm.Handler{
		"verify":      runEcoVerify,
		"artifacts":   cli.runEcoArtifacts,
		"pack":        runEcoPack,
		"unpack":      runEcoUnpack,
		"vault":       runEcoVault,
		"seed":        runEcoSeed,
		"needmap":     runEcoNeedMap,
		"trust":       runEcoTrust,
		"materialize": runEcoMaterialize,
		"publish":     cli.runProjectPublish,
		"login":       cli.runRegistryLogin,
		"download":    runEcoDownload,
		"tetrahub":    runEcoTetraHub,
	})
}

func runEcoVerify(args []string, stdout io.Writer, stderr io.Writer) int {
	fs := flag.NewFlagSet("eco verify", flag.ContinueOnError)
	fs.SetOutput(stderr)
	target := fs.String("target", "", "validate capsule target compatibility")
	lockPath := fs.String("lock", "", "write dependency lock/provenance JSON")
	lockFormat := fs.String(
		"lock-format",
		outputformat.JSON,
		"lock output format: json, toon, or both",
	)
	if err := fs.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return 0
		}
		return 2
	}
	manifests, err := parseCapsuleGraphArgs(fs.Args())
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	if err := validateCapsuleGraph(manifests, *target); err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	if *lockPath != "" {
		if _, err := writeEcoLockFormatted(*lockPath, *lockFormat, manifests); err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
	}
	if len(manifests) == 1 {
		manifest := manifests[0]
		fmt.Fprintf(
			stdout,
			"Capsule OK: %s %s (%s)\n",
			manifest.Name,
			manifest.Version,
			manifest.ID,
		)
		return 0
	}
	fmt.Fprintf(stdout, "Capsule graph OK: %d capsules\n", len(manifests))
	return 0
}

func writeJSONFile(path string, v interface{}) error {
	raw, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	raw = append(raw, '\n')
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, raw, 0o644)
}

func writeEcoStructuredFile(
	path string,
	format string,
	v interface{},
) ([]string, error) {
	return outputformat.WriteStructuredFiles(path, format, v)
}

func decodeEcoStructured(raw []byte, format string, out interface{}) error {
	return outputformat.DecodeStructured(raw, format, out)
}

func decodeEcoStructuredStrict(raw []byte, format string, out interface{}) error {
	return outputformat.DecodeStructuredStrict(raw, format, out)
}

func defaultCapsulePath() string {
	return defaultCLI().defaultPath(compiler.CapsuleFileName, compiler.LegacyCapsuleFileName)
}

func findCapsulePath(dir string) (string, error) {
	for _, name := range []string{compiler.CapsuleFileName, compiler.LegacyCapsuleFileName} {
		path := filepath.Join(dir, name)
		if _, err := os.Stat(path); err == nil {
			return path, nil
		} else if !os.IsNotExist(err) {
			return "", err
		}
	}
	return "", fmt.Errorf(
		"missing %s (or legacy %s)",
		compiler.CapsuleFileName,
		compiler.LegacyCapsuleFileName,
	)
}

func dedupeStrings(values []string) []string {
	if len(values) <= 1 {
		return values
	}
	seen := map[string]struct{}{}
	out := make([]string, 0, len(values))
	for _, value := range values {
		if _, ok := seen[value]; ok {
			continue
		}
		seen[value] = struct{}{}
		out = append(out, value)
	}
	return out
}

func appendUniqueString(values []string, value string) []string {
	if containsString(values, value) {
		return values
	}
	return append(values, value)
}

func containsString(values []string, value string) bool {
	for _, candidate := range values {
		if candidate == value {
			return true
		}
	}
	return false
}

func sortedStrings(values []string) []string {
	out := append([]string(nil), values...)
	sort.Strings(out)
	return out
}
