package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"

	"tetra_language/internal/strictjson"
	"tetra_language/tools/internal/v1roadmapexec/canonical"
)

const (
	decisionID        = "TD-010F-A8-PRODUCT-CAPSULE-V10"
	commandRowID      = "df2ea8638ae717c71855fadcaf5a9ed7b4ade584e15fb8f5ba8f7d106282be18"
	closureSchema     = "https://tetra-lang.org/schemas/release/rust-vendored-closure.v1.schema.json"
	failureSchema     = "https://tetra-lang.org/schemas/release/failure-receipt.v1.schema.json"
	limitSchema       = "https://tetra-lang.org/schemas/release/limit-profile.v1.schema.json"
	nonclaimSchema    = "https://tetra-lang.org/schemas/release/nonclaim-set.v1.schema.json"
	treeSchema        = "https://tetra-lang.org/schemas/release/rust-extracted-tree.v1.schema.json"
	sourceBindingKind = "VENDORED_LOCAL"
	expectedSourceID  = "SL-RUST-1_97_1"
	expectedRoot      = "rustc-1.97.1-src"
	expectedProfile   = "RUST_1_97_1_SOURCE_V2"
	archiveSHA256     = "0ed06fdaffd4722a7702e0b4eebfafc897ab8f513e8e1b247cdd7e5c6df6ded2"
	closureProfile    = "RUST_1_97_1_VENDOR_CLOSURE_V1"
	manifestMax       = 256 << 20
	closureMax        = 256 << 20
	diagnosticMax     = 65536
	regularFileMax    = 64 << 20
	oPath             = 0x200000
)

type options struct {
	rootFD, manifestFD, closureFD, receiptFD int
	cargoLock, vendorRoot                    string
}

type closureCounts struct {
	packages, buildScripts, checksums, patches, forbiddenLookups int
}

var exactCounts = closureCounts{packages: 1975, buildScripts: 312, checksums: 118053, patches: 0, forbiddenLookups: 5}

type manifestEntry struct {
	path, kind, sha256 string
	mode               uint32
	bytes              int64
}

type treeManifest struct {
	sourceID, sourceTreeID string
	rows                   map[string]manifestEntry
}

type treeRowJSON struct {
	Ordinal       int     `json:"ordinal"`
	Path          string  `json:"path"`
	Type          string  `json:"type"`
	Mode          uint32  `json:"mode"`
	Bytes         int64   `json:"bytes"`
	SHA256        *string `json:"sha256"`
	LinkTarget    *string `json:"link_target"`
	HardlinkGroup *uint32 `json:"hardlink_group"`
	RowID         string  `json:"row_id"`
}

type treeManifestJSON struct {
	Schema             string         `json:"schema"`
	SourceRow          map[string]any `json:"source_row"`
	ArchiveBinding     map[string]any `json:"archive_binding"`
	RootName           string         `json:"root_name"`
	ArchiveProfile     string         `json:"archive_profile"`
	EntryCount         int            `json:"entry_count"`
	DirectoryCount     int            `json:"directory_count"`
	RegularCount       int            `json:"regular_count"`
	SymlinkCount       int            `json:"symlink_count"`
	HardlinkGroupCount int            `json:"hardlink_group_count"`
	ExpandedBytes      int64          `json:"expanded_bytes"`
	Rows               []treeRowJSON  `json:"rows"`
	OrderedRowsSHA256  string         `json:"ordered_rows_sha256"`
	SourceTreeID       string         `json:"source_tree_id"`
	Stage0Row          treeRowJSON    `json:"stage0_row"`
	Limits             map[string]any `json:"limits"`
	Nonclaims          map[string]any `json:"nonclaims"`
}

type lockPackage struct {
	name, version    string
	source, checksum string
	dependencies     []string
}

type packageCandidate struct {
	directory, name, version string
	source                   map[string]any
	sourceRaw                []byte
	checksumDoc              checksumDocument
}

type checksumDocument struct {
	Files   map[string]string `json:"files"`
	Package *string           `json:"package"`
}

func main() {
	if err := run(os.Args[1:]); err != nil {
		_, _ = fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(args []string) error {
	var o options
	flags := flag.NewFlagSet("derive-rust-vendored-closure", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	flags.IntVar(&o.rootFD, "source-tree-fd", -1, "")
	flags.IntVar(&o.manifestFD, "tree-manifest-fd", -1, "")
	flags.StringVar(&o.cargoLock, "cargo-lock-path", "", "")
	flags.StringVar(&o.vendorRoot, "vendor-root", "", "")
	flags.IntVar(&o.closureFD, "closure-fd", -1, "")
	flags.IntVar(&o.receiptFD, "receipt-fd", -1, "")
	if err := flags.Parse(args); err != nil || flags.NArg() != 0 {
		return errors.New("invalid command arguments")
	}
	if o.rootFD != 3 || o.manifestFD != 4 || o.closureFD != 5 || o.receiptFD != 6 || o.cargoLock != "Cargo.lock" || o.vendorRoot != "vendor" {
		return errors.New("command authority mismatch")
	}
	if err := requireDirectoryFD(o.rootFD); err != nil {
		return err
	}
	if err := requireReadableFD(o.manifestFD); err != nil {
		return err
	}
	if err := requireNewFD(o.closureFD); err != nil {
		return err
	}
	if err := requireNewFD(o.receiptFD); err != nil {
		return err
	}
	manifestRaw, err := readFD(o.manifestFD, manifestMax)
	if err != nil {
		return emitFailure(o, manifestRaw, nil, err)
	}
	manifest, err := parseTreeManifest(manifestRaw)
	if err != nil {
		return emitFailure(o, manifestRaw, nil, err)
	}
	lockRaw, err := readRegularRelative(o.rootFD, o.cargoLock, manifest.rows[o.cargoLock])
	if err != nil {
		return emitFailure(o, manifestRaw, nil, err)
	}
	closure, err := buildVendoredClosure(o.rootFD, manifest, lockRaw, o.vendorRoot, exactCounts)
	if err != nil {
		return emitFailure(o, manifestRaw, lockRaw, err)
	}
	if len(closure) > closureMax {
		return emitFailure(o, manifestRaw, lockRaw, errors.New("closure byte limit exceeded"))
	}
	return writeNewFD(o.closureFD, closure)
}

func parseTreeManifest(raw []byte) (treeManifest, error) {
	limits := strictjson.DefaultLimits()
	limits.MaxInputBytes = manifestMax
	limits.MaxArrayItems = 400000
	limits.MaxObjectKeys = 400000
	limits.MaxValues = 5000000
	limits.MaxStringBytes = 1 << 20
	var value treeManifestJSON
	if err := strictjson.Decode(raw, &value, limits); err != nil {
		return treeManifest{}, fmt.Errorf("tree manifest: %w", err)
	}
	canonicalRaw, err := canonical.CanonicalizeBounded(raw, manifestMax)
	if err != nil || !bytes.Equal(raw, canonicalRaw) {
		return treeManifest{}, errors.New("tree manifest is not canonical JSON")
	}
	if value.Schema != treeSchema || value.RootName != expectedRoot || value.ArchiveProfile != expectedProfile ||
		value.EntryCount != 323914 || value.DirectoryCount != 42427 || value.RegularCount != 281339 ||
		value.SymlinkCount != 148 || value.HardlinkGroupCount != 0 || value.ExpandedBytes != 3487143731 || len(value.Rows) != value.EntryCount {
		return treeManifest{}, errors.New("tree manifest exact profile mismatch")
	}
	sourceID, _ := value.SourceRow["source_id"].(string)
	archiveDigest, _ := value.ArchiveBinding["sha256"].(string)
	if sourceID != expectedSourceID || archiveDigest != archiveSHA256 || !isSHA(value.SourceTreeID) {
		return treeManifest{}, errors.New("tree manifest source authority mismatch")
	}
	bodyRaw, err := removeCanonicalStringField(raw, "source_tree_id", value.SourceTreeID)
	if err != nil || framedHash("tetra.release.rust-extracted-tree.v1", bodyRaw) != value.SourceTreeID {
		return treeManifest{}, errors.New("tree manifest identity mismatch")
	}
	rows := make(map[string]manifestEntry, len(value.Rows))
	counts := map[string]int{}
	for ordinal, row := range value.Rows {
		if row.Ordinal != ordinal || !validRelative(row.Path, true) || row.Mode > 0o7777 || !isSHA(row.RowID) {
			return treeManifest{}, fmt.Errorf("invalid tree row %d", ordinal)
		}
		body := map[string]any{"ordinal": row.Ordinal, "path": row.Path, "type": row.Type, "mode": row.Mode,
			"bytes": row.Bytes, "sha256": row.SHA256, "link_target": row.LinkTarget, "hardlink_group": row.HardlinkGroup}
		if objectID("tetra.release.rust-tree-entry-row.v1", body, "row_id") != row.RowID {
			return treeManifest{}, fmt.Errorf("tree row identity mismatch: %s", row.Path)
		}
		if _, duplicate := rows[row.Path]; duplicate {
			return treeManifest{}, fmt.Errorf("duplicate tree path: %s", row.Path)
		}
		entry := manifestEntry{path: row.Path, kind: row.Type, mode: row.Mode, bytes: row.Bytes}
		switch row.Type {
		case "DIRECTORY":
			if row.Bytes != 0 || row.SHA256 != nil || row.LinkTarget != nil || row.HardlinkGroup != nil {
				return treeManifest{}, fmt.Errorf("invalid directory row: %s", row.Path)
			}
		case "REGULAR":
			if row.Bytes < 0 || row.SHA256 == nil || !isSHA(*row.SHA256) || row.LinkTarget != nil || row.HardlinkGroup != nil {
				return treeManifest{}, fmt.Errorf("invalid regular row: %s", row.Path)
			}
			entry.sha256 = *row.SHA256
		case "SYMLINK":
			if row.Bytes != 0 || row.SHA256 != nil || row.LinkTarget == nil || row.HardlinkGroup != nil {
				return treeManifest{}, fmt.Errorf("invalid symlink row: %s", row.Path)
			}
		default:
			return treeManifest{}, fmt.Errorf("unsupported tree row type: %s", row.Type)
		}
		rows[row.Path] = entry
		counts[row.Type]++
	}
	if counts["DIRECTORY"] != value.DirectoryCount || counts["REGULAR"] != value.RegularCount || counts["SYMLINK"] != value.SymlinkCount {
		return treeManifest{}, errors.New("tree manifest row counters mismatch")
	}
	return treeManifest{sourceID: sourceID, sourceTreeID: value.SourceTreeID, rows: rows}, nil
}

func buildVendoredClosure(rootFD int, manifest treeManifest, lockRaw []byte, vendorRoot string, expected closureCounts) ([]byte, error) {
	if manifest.sourceID != expectedSourceID || !validRelative(vendorRoot, false) {
		return nil, errors.New("vendor source authority mismatch")
	}
	if err := validateVendorTree(rootFD, manifest, vendorRoot); err != nil {
		return nil, err
	}
	lock, err := parseCargoLock(lockRaw)
	if err != nil {
		return nil, err
	}
	lockDigest := digestHex(lockRaw)
	directories := packageDirectories(manifest, vendorRoot)
	if len(directories) != expected.packages {
		return nil, fmt.Errorf("package count %d", len(directories))
	}
	candidates := make([]packageCandidate, 0, len(directories))
	for _, directory := range directories {
		checksumPath := directory + "/.cargo-checksum.json"
		checksumEntry, ok := manifest.rows[checksumPath]
		if !ok || checksumEntry.kind != "REGULAR" {
			return nil, fmt.Errorf("checksum document absent: %s", directory)
		}
		checksumRaw, err := readRegularRelative(rootFD, checksumPath, checksumEntry)
		if err != nil {
			return nil, err
		}
		document, err := parseChecksumDocument(checksumRaw)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", checksumPath, err)
		}
		cargoPath := directory + "/Cargo.toml"
		cargoEntry, ok := manifest.rows[cargoPath]
		if !ok || cargoEntry.kind != "REGULAR" {
			return nil, fmt.Errorf("Cargo.toml absent: %s", directory)
		}
		cargoRaw, err := readRegularRelative(rootFD, cargoPath, cargoEntry)
		if err != nil {
			return nil, err
		}
		name, version, err := parseCargoToml(cargoRaw)
		if err != nil || path.Base(directory) != name+"-"+version {
			return nil, fmt.Errorf("package directory identity mismatch: %s", directory)
		}
		source := map[string]any{"path": checksumPath, "kind": sourceBindingKind, "mode": checksumEntry.mode,
			"bytes": checksumEntry.bytes, "sha256": checksumEntry.sha256}
		source["binding_id"] = objectID("tetra.release.source-file-binding.v1", source, "binding_id")
		sourceRaw, err := canonicalValue(source, 1<<20)
		if err != nil {
			return nil, err
		}
		candidates = append(candidates, packageCandidate{directory: directory, name: name, version: version,
			source: source, sourceRaw: sourceRaw, checksumDoc: document})
	}
	sort.Slice(candidates, func(i, j int) bool {
		left, right := candidates[i], candidates[j]
		if left.name != right.name {
			return left.name < right.name
		}
		if left.version != right.version {
			return left.version < right.version
		}
		return bytes.Compare(left.sourceRaw, right.sourceRaw) < 0
	})
	packages := make([]any, 0, len(candidates))
	checksums := make([]any, 0, expected.checksums)
	buildScripts := make([]any, 0, expected.buildScripts)
	regularByPackage := make(map[string][]string, len(candidates))
	vendorPrefix := vendorRoot + "/"
	for current, entry := range manifest.rows {
		if entry.kind != "REGULAR" || !strings.HasPrefix(current, vendorPrefix) {
			continue
		}
		remainder := strings.TrimPrefix(current, vendorPrefix)
		separator := strings.IndexByte(remainder, '/')
		if separator <= 0 {
			continue
		}
		packageDirectory := vendorPrefix + remainder[:separator]
		regularByPackage[packageDirectory] = append(regularByPackage[packageDirectory], current)
	}
	seenPackage := map[string]struct{}{}
	for packageOrdinal, candidate := range candidates {
		identity := candidate.name + "\x00" + candidate.version
		if _, duplicate := seenPackage[identity]; duplicate {
			return nil, fmt.Errorf("duplicate vendor package: %s %s", candidate.name, candidate.version)
		}
		seenPackage[identity] = struct{}{}
		paths := make([]string, 0, len(candidate.checksumDoc.Files))
		for relative := range candidate.checksumDoc.Files {
			paths = append(paths, relative)
		}
		sort.Strings(paths)
		packageChecksumRows := make([]any, 0, len(paths))
		listed := map[string]struct{}{}
		for _, relative := range paths {
			if relative == ".cargo-checksum.json" || !validRelative(relative, false) || !norm.NFC.IsNormalString(relative) {
				return nil, fmt.Errorf("invalid checksum path: %s", relative)
			}
			cargoChecksum := candidate.checksumDoc.Files[relative]
			if !isSHA(cargoChecksum) {
				return nil, fmt.Errorf("invalid cargo checksum: %s", relative)
			}
			fullPath := candidate.directory + "/" + relative
			entry, ok := manifest.rows[fullPath]
			if !ok || entry.kind != "REGULAR" || entry.sha256 != cargoChecksum {
				return nil, fmt.Errorf("checksum/tree mismatch: %s", fullPath)
			}
			raw, err := readRegularRelative(rootFD, fullPath, entry)
			if err != nil || digestHex(raw) != cargoChecksum {
				return nil, fmt.Errorf("checksum/file mismatch: %s", fullPath)
			}
			row := map[string]any{"ordinal": len(checksums), "package_ordinal": packageOrdinal, "path": relative,
				"bytes": entry.bytes, "sha256": entry.sha256, "cargo_checksum": cargoChecksum}
			row["row_id"] = objectID("tetra.release.rust-vendor-checksum-row.v1", row, "row_id")
			checksums = append(checksums, row)
			packageChecksumRows = append(packageChecksumRows, row)
			listed[fullPath] = struct{}{}
			if path.Base(relative) == "build.rs" {
				build := map[string]any{"ordinal": len(buildScripts), "package_ordinal": packageOrdinal, "path": relative,
					"bytes": entry.bytes, "sha256": entry.sha256, "declared_inputs": []string{},
					"declared_outputs": []string{}, "command_row_id": commandRowID}
				build["row_id"] = objectID("tetra.release.rust-build-script-row.v1", build, "row_id")
				buildScripts = append(buildScripts, build)
			}
		}
		for _, current := range regularByPackage[candidate.directory] {
			if current == candidate.directory+"/.cargo-checksum.json" {
				continue
			}
			if _, ok := listed[current]; !ok {
				return nil, fmt.Errorf("unlisted vendor file: %s", current)
			}
		}
		packageChecksum := ""
		if candidate.checksumDoc.Package != nil {
			packageChecksum = *candidate.checksumDoc.Package
		}
		dependencies, err := selectedDependencies(lock[identity], packageChecksum)
		if err != nil {
			return nil, fmt.Errorf("Cargo.lock selection for %s %s: %w", candidate.name, candidate.version, err)
		}
		directoryID, err := orderedDigest("tetra.release.rust-vendor-directory-manifest.v1", packageChecksumRows, closureMax)
		if err != nil {
			return nil, err
		}
		pkg := map[string]any{"ordinal": packageOrdinal, "name": candidate.name, "version": candidate.version,
			"source": candidate.source, "cargo_lock_sha256": lockDigest, "directory_manifest_id": directoryID,
			"feature_count": 0, "features": []string{}, "dependency_count": len(dependencies), "dependencies": dependencies}
		pkg["row_id"] = objectID("tetra.release.rust-vendor-package-row.v1", pkg, "row_id")
		packages = append(packages, pkg)
	}
	if len(checksums) != expected.checksums || len(buildScripts) != expected.buildScripts || expected.patches != 0 || expected.forbiddenLookups != 5 {
		return nil, fmt.Errorf("closure counters %d/%d", len(checksums), len(buildScripts))
	}
	forbidden := forbiddenLookupRows()
	limits := limitProfile()
	nonclaims := nonclaimSet([]string{"NO_BUILD_SCRIPT_EXECUTION", "NO_COMPILER_BUILD", "NO_EXTERNAL_PUBLICATION", "NO_FEATURE_SELECTION_CLAIM", "NO_FORBIDDEN_LOOKUP_ATTEMPT_EVIDENCE", "NO_G0_BINDING", "NO_PATCH_AUTHORITY"})
	body := map[string]any{"schema": closureSchema, "source_id": manifest.sourceID, "vendor_root": vendorRoot,
		"package_count": len(packages), "packages": packages, "build_script_count": len(buildScripts), "build_scripts": buildScripts,
		"checksum_count": len(checksums), "checksums": checksums, "patch_count": 0, "patches": []any{},
		"forbidden_lookup_count": len(forbidden), "forbidden_lookups": forbidden, "limits": limits, "nonclaims": nonclaims}
	body["closure_id"] = objectID("tetra.release.rust-vendored-closure.v1", body, "closure_id")
	return canonicalValue(body, closureMax)
}

func packageDirectories(manifest treeManifest, vendorRoot string) []string {
	prefix := vendorRoot + "/"
	result := []string{}
	for current, entry := range manifest.rows {
		if entry.kind == "DIRECTORY" && strings.HasPrefix(current, prefix) && !strings.Contains(strings.TrimPrefix(current, prefix), "/") {
			result = append(result, current)
		}
	}
	sort.Strings(result)
	return result
}

func parseChecksumDocument(raw []byte) (checksumDocument, error) {
	limits := strictjson.DefaultLimits()
	limits.MaxInputBytes = regularFileMax
	limits.MaxObjectKeys = 200000
	limits.MaxValues = 300000
	limits.MaxStringBytes = 4096
	var value checksumDocument
	if err := strictjson.Decode(raw, &value, limits); err != nil {
		return checksumDocument{}, err
	}
	canonicalRaw, err := canonical.CanonicalizeBounded(raw, regularFileMax)
	if err != nil || !bytes.Equal(raw, canonicalRaw) || value.Files == nil || (value.Package != nil && !isSHA(*value.Package)) {
		return checksumDocument{}, errors.New("checksum document is not exact canonical JSON")
	}
	return value, nil
}

func parseCargoToml(raw []byte) (string, string, error) {
	if len(raw) == 0 || len(raw) > regularFileMax || !utf8.Valid(raw) {
		return "", "", errors.New("Cargo.toml byte profile mismatch")
	}
	section, name, version := "", "", ""
	for _, original := range strings.Split(string(raw), "\n") {
		line := strings.TrimSpace(stripTomlComment(original))
		if line == "" {
			continue
		}
		if strings.HasPrefix(line, "[") && strings.HasSuffix(line, "]") {
			section = strings.TrimSpace(line[1 : len(line)-1])
			continue
		}
		if section != "package" {
			continue
		}
		key, literal, ok := strings.Cut(line, "=")
		if !ok {
			// Normalized Cargo manifests use multiline arrays in [package].
			// Their continuation rows are not assignments and carry no identity.
			continue
		}
		key = strings.TrimSpace(key)
		if key != "name" && key != "version" {
			continue
		}
		value, err := parseTomlString(strings.TrimSpace(literal))
		if err != nil {
			return "", "", err
		}
		if key == "name" {
			if name != "" {
				return "", "", errors.New("duplicate package name")
			}
			name = value
		}
		if key == "version" {
			if version != "" {
				return "", "", errors.New("duplicate package version")
			}
			version = value
		}
	}
	if name == "" || version == "" || strings.ContainsAny(name+version, "/\x00") {
		return "", "", errors.New("Cargo.toml package identity absent")
	}
	return name, version, nil
}

func parseCargoLock(raw []byte) (map[string][]lockPackage, error) {
	if len(raw) == 0 || len(raw) > regularFileMax || !utf8.Valid(raw) {
		return nil, errors.New("Cargo.lock byte profile mismatch")
	}
	lines := strings.Split(string(raw), "\n")
	versionOK := false
	result := map[string][]lockPackage{}
	var current *lockPackage
	flush := func() error {
		if current == nil {
			return nil
		}
		if current.name == "" || current.version == "" {
			return errors.New("incomplete Cargo.lock package")
		}
		sort.Strings(current.dependencies)
		for i := 1; i < len(current.dependencies); i++ {
			if current.dependencies[i] == current.dependencies[i-1] {
				return errors.New("duplicate Cargo.lock dependency")
			}
		}
		key := current.name + "\x00" + current.version
		for _, existing := range result[key] {
			if existing.source == current.source && existing.checksum == current.checksum {
				return fmt.Errorf("duplicate Cargo.lock package row: %s %s", current.name, current.version)
			}
		}
		result[key] = append(result[key], *current)
		current = nil
		return nil
	}
	for index := 0; index < len(lines); index++ {
		line := strings.TrimSpace(stripTomlComment(lines[index]))
		if line == "" {
			continue
		}
		if line == "[[package]]" {
			if err := flush(); err != nil {
				return nil, err
			}
			current = &lockPackage{dependencies: []string{}}
			continue
		}
		if strings.HasPrefix(line, "[") {
			if err := flush(); err != nil {
				return nil, err
			}
			continue
		}
		key, literal, ok := strings.Cut(line, "=")
		if !ok {
			return nil, fmt.Errorf("malformed Cargo.lock line %d", index+1)
		}
		key, literal = strings.TrimSpace(key), strings.TrimSpace(literal)
		if current == nil {
			if key == "version" && literal == "4" {
				versionOK = true
			}
			continue
		}
		switch key {
		case "name", "version":
			value, err := parseTomlString(literal)
			if err != nil {
				return nil, err
			}
			if key == "name" {
				if current.name != "" {
					return nil, errors.New("duplicate Cargo.lock package name")
				}
				current.name = value
			} else {
				if current.version != "" {
					return nil, errors.New("duplicate Cargo.lock package version")
				}
				current.version = value
			}
		case "dependencies":
			array := literal
			for !strings.Contains(array, "]") {
				index++
				if index >= len(lines) {
					return nil, errors.New("unterminated Cargo.lock dependencies")
				}
				array += "\n" + strings.TrimSpace(stripTomlComment(lines[index]))
			}
			values, err := parseTomlStringArray(array)
			if err != nil {
				return nil, err
			}
			current.dependencies = values
		case "source", "checksum":
			value, err := parseTomlString(literal)
			if err != nil {
				return nil, err
			}
			if key == "source" {
				if current.source != "" {
					return nil, errors.New("duplicate Cargo.lock package source")
				}
				current.source = value
			} else {
				if current.checksum != "" {
					return nil, errors.New("duplicate Cargo.lock package checksum")
				}
				current.checksum = value
			}
		}
	}
	if err := flush(); err != nil {
		return nil, err
	}
	if !versionOK {
		return nil, errors.New("Cargo.lock version 4 required")
	}
	return result, nil
}

func selectedDependencies(rows []lockPackage, packageChecksum string) ([]string, error) {
	var selected *lockPackage
	for index := range rows {
		row := &rows[index]
		if row.checksum != packageChecksum || !strings.HasPrefix(row.source, "registry+") {
			continue
		}
		if selected != nil {
			return nil, errors.New("multiple registry rows match package checksum")
		}
		selected = row
	}
	if selected == nil {
		return []string{}, nil
	}
	return append([]string(nil), selected.dependencies...), nil
}

func stripTomlComment(line string) string {
	inString, escaped := false, false
	for index, current := range line {
		if escaped {
			escaped = false
			continue
		}
		if inString && current == '\\' {
			escaped = true
			continue
		}
		if current == '"' {
			inString = !inString
			continue
		}
		if current == '#' && !inString {
			return line[:index]
		}
	}
	return line
}

func parseTomlString(literal string) (string, error) {
	if len(literal) < 2 || literal[0] != '"' || literal[len(literal)-1] != '"' {
		return "", errors.New("basic TOML string required")
	}
	value, err := strconv.Unquote(literal)
	if err != nil || !utf8.ValidString(value) {
		return "", errors.New("invalid TOML string")
	}
	return value, nil
}

func parseTomlStringArray(literal string) ([]string, error) {
	literal = strings.TrimSpace(literal)
	if len(literal) < 2 || literal[0] != '[' || literal[len(literal)-1] != ']' {
		return nil, errors.New("invalid TOML string array")
	}
	body := literal[1 : len(literal)-1]
	values := []string{}
	for index := 0; ; {
		for index < len(body) && (body[index] == ' ' || body[index] == '\t' || body[index] == '\r' || body[index] == '\n' || body[index] == ',') {
			index++
		}
		if index == len(body) {
			break
		}
		if body[index] != '"' {
			return nil, errors.New("non-string TOML array member")
		}
		start, escaped := index, false
		index++
		for index < len(body) {
			if escaped {
				escaped = false
				index++
				continue
			}
			if body[index] == '\\' {
				escaped = true
				index++
				continue
			}
			if body[index] == '"' {
				index++
				break
			}
			index++
		}
		if index > len(body) || body[index-1] != '"' {
			return nil, errors.New("unterminated TOML array string")
		}
		value, err := parseTomlString(body[start:index])
		if err != nil {
			return nil, err
		}
		values = append(values, value)
		for index < len(body) && (body[index] == ' ' || body[index] == '\t' || body[index] == '\r' || body[index] == '\n') {
			index++
		}
		if index < len(body) && body[index] != ',' {
			return nil, errors.New("missing TOML array comma")
		}
	}
	return values, nil
}

func validateVendorTree(rootFD int, manifest treeManifest, vendorRoot string) error {
	vendorEntry, ok := manifest.rows[vendorRoot]
	if !ok || vendorEntry.kind != "DIRECTORY" {
		return errors.New("vendor root absent from manifest")
	}
	fd, err := openDirectoryRelative(rootFD, vendorRoot)
	if err != nil {
		return err
	}
	seen := map[string]struct{}{vendorRoot: {}}
	if err := walkDirectory(fd, vendorRoot, manifest, seen); err != nil {
		return err
	}
	prefix := vendorRoot + "/"
	for current := range manifest.rows {
		if current == vendorRoot || strings.HasPrefix(current, prefix) {
			if _, ok := seen[current]; !ok {
				return fmt.Errorf("manifest vendor row absent from tree: %s", current)
			}
		}
	}
	return nil
}

func walkDirectory(fd int, prefix string, manifest treeManifest, seen map[string]struct{}) error {
	file := os.NewFile(uintptr(fd), prefix)
	defer file.Close()
	entries, err := file.ReadDir(-1)
	if err != nil {
		return err
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].Name() < entries[j].Name() })
	for _, directoryEntry := range entries {
		name := directoryEntry.Name()
		if name == "." || name == ".." || strings.Contains(name, "/") || !utf8.ValidString(name) || !norm.NFC.IsNormalString(name) {
			return errors.New("invalid vendor directory entry")
		}
		current := prefix + "/" + name
		expected, ok := manifest.rows[current]
		if !ok {
			return fmt.Errorf("tree entry absent from manifest: %s", current)
		}
		child, err := syscall.Openat(int(file.Fd()), name, oPath|syscall.O_NOFOLLOW|syscall.O_CLOEXEC, 0)
		if err != nil {
			return err
		}
		var stat syscall.Stat_t
		err = syscall.Fstat(child, &stat)
		_ = syscall.Close(child)
		if err != nil {
			return err
		}
		kind := stat.Mode & syscall.S_IFMT
		if kind == syscall.S_IFLNK {
			return fmt.Errorf("vendor symlink forbidden: %s", current)
		}
		if uint32(stat.Mode)&0o7777 != expected.mode {
			return fmt.Errorf("vendor mode mismatch: %s", current)
		}
		seen[current] = struct{}{}
		switch kind {
		case syscall.S_IFDIR:
			if expected.kind != "DIRECTORY" {
				return fmt.Errorf("vendor type mismatch: %s", current)
			}
			childDir, err := syscall.Openat(int(file.Fd()), name, syscall.O_RDONLY|syscall.O_DIRECTORY|syscall.O_NOFOLLOW|syscall.O_CLOEXEC, 0)
			if err != nil {
				return err
			}
			var opened syscall.Stat_t
			if err := syscall.Fstat(childDir, &opened); err != nil {
				_ = syscall.Close(childDir)
				return err
			}
			if opened.Dev != stat.Dev || opened.Ino != stat.Ino {
				_ = syscall.Close(childDir)
				return fmt.Errorf("vendor directory inode drift: %s", current)
			}
			if err := walkDirectory(childDir, current, manifest, seen); err != nil {
				return err
			}
		case syscall.S_IFREG:
			if expected.kind != "REGULAR" || stat.Size != expected.bytes {
				return fmt.Errorf("vendor file metadata mismatch: %s", current)
			}
		default:
			return fmt.Errorf("nonregular vendor entry: %s", current)
		}
	}
	return nil
}

func openDirectoryRelative(rootFD int, relative string) (int, error) {
	if !validRelative(relative, false) {
		return -1, errors.New("invalid directory path")
	}
	current, err := syscall.Dup(rootFD)
	if err != nil {
		return -1, err
	}
	for _, component := range strings.Split(relative, "/") {
		next, openErr := syscall.Openat(current, component, syscall.O_RDONLY|syscall.O_DIRECTORY|syscall.O_NOFOLLOW|syscall.O_CLOEXEC, 0)
		_ = syscall.Close(current)
		if openErr != nil {
			return -1, openErr
		}
		current = next
	}
	return current, nil
}

func readRegularRelative(rootFD int, relative string, expected manifestEntry) ([]byte, error) {
	if expected.kind != "REGULAR" || !validRelative(relative, false) {
		return nil, fmt.Errorf("invalid regular path: %s", relative)
	}
	components := strings.Split(relative, "/")
	current, err := syscall.Dup(rootFD)
	if err != nil {
		return nil, err
	}
	for _, component := range components[:len(components)-1] {
		next, openErr := syscall.Openat(current, component, syscall.O_RDONLY|syscall.O_DIRECTORY|syscall.O_NOFOLLOW|syscall.O_CLOEXEC, 0)
		_ = syscall.Close(current)
		if openErr != nil {
			return nil, openErr
		}
		current = next
	}
	fd, err := syscall.Openat(current, components[len(components)-1], syscall.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_CLOEXEC, 0)
	_ = syscall.Close(current)
	if err != nil {
		return nil, err
	}
	file := os.NewFile(uintptr(fd), relative)
	defer file.Close()
	stat, err := file.Stat()
	if err != nil || !stat.Mode().IsRegular() || stat.Size() != expected.bytes || uint32(stat.Mode().Perm()) != expected.mode&0o777 {
		return nil, fmt.Errorf("regular metadata mismatch: %s", relative)
	}
	if expected.bytes > regularFileMax {
		return nil, fmt.Errorf("regular file too large: %s", relative)
	}
	raw, err := io.ReadAll(io.LimitReader(file, regularFileMax+1))
	if err != nil || int64(len(raw)) != expected.bytes || digestHex(raw) != expected.sha256 {
		return nil, fmt.Errorf("regular digest mismatch: %s", relative)
	}
	return raw, nil
}

func forbiddenLookupRows() []any {
	values := [][3]string{{"USER_CONFIG", ".cargo/config.toml", "ENOENT"}, {"AMBIENT_CARGO_HOME", "CARGO_HOME", "ENOENT"}, {"GIT_SOURCE", "git+", "EACCES"}, {"NETWORK_URL", "https://", "EACCES"}, {"CRATES_REGISTRY", "registry+", "EACCES"}}
	rows := make([]any, len(values))
	for index, value := range values {
		row := map[string]any{"ordinal": index, "lookup_kind": value[0], "token": value[1], "expected_errno": value[2]}
		row["row_id"] = objectID("tetra.release.forbidden-lookup-row.v1", row, "row_id")
		rows[index] = row
	}
	return rows
}

func limitProfile() map[string]any {
	body := map[string]any{"schema": limitSchema, "profile_kind": closureProfile, "cpu_max": 1, "wall_seconds": 7200,
		"rss_bytes": 2147483648, "fd_max": 7, "pids_max": 1, "output_bytes": closureMax,
		"log_bytes": diagnosticMax, "instruction_cap": 0, "jobs": 1, "swap_bytes": 0}
	body["limits_id"] = objectID("tetra.release.limit-profile.v1", body, "limits_id")
	return body
}

func nonclaimSet(claims []string) map[string]any {
	sort.Strings(claims)
	rows := make([]any, len(claims))
	for index := range claims {
		rows[index] = claims[index]
	}
	digest, _ := orderedDigest("tetra.release.nonclaim-set.v1.ordered-rows", rows, 1<<20)
	body := map[string]any{"schema": nonclaimSchema, "claim_count": len(claims), "claims": claims, "ordered_claims_sha256": digest}
	body["nonclaim_set_id"] = objectID("tetra.release.nonclaim-set.v1", body, "nonclaim_set_id")
	return body
}

func emitFailure(o options, manifestRaw, lockRaw []byte, cause error) error {
	if o.receiptFD != 6 {
		return cause
	}
	diagnostic := []byte(fmt.Sprintf("{\"failure\":\"RUST_VENDOR_CLOSURE_MISMATCH\",\"message\":%q}", cause.Error()))
	canonicalDiagnostic, err := canonical.CanonicalizeBounded(diagnostic, diagnosticMax)
	if err != nil || len(canonicalDiagnostic) > diagnosticMax {
		canonicalDiagnostic = []byte(`{"failure":"RUST_VENDOR_CLOSURE_MISMATCH","message":"diagnostic truncated"}`)
	}
	diagnosticSum := sha256.Sum256(canonicalDiagnostic)
	input := sha256.New()
	writeFramed(input, manifestRaw)
	writeFramed(input, lockRaw)
	executable, _ := os.ReadFile("/proc/self/exe")
	producerSum := sha256.Sum256(executable)
	body := map[string]any{"schema": failureSchema, "decision_id": decisionID, "producer": "derive-rust-vendored-closure",
		"producer_sha256": hex.EncodeToString(producerSum[:]), "command_row_id": commandRowID,
		"attempt_id": hex.EncodeToString(diagnosticSum[:]), "failure_class": "RUST_VENDOR_CLOSURE_MISMATCH", "exit_status": 1,
		"input_set_id": hex.EncodeToString(input.Sum(nil)), "diagnostic_bytes": len(canonicalDiagnostic),
		"diagnostic_sha256": hex.EncodeToString(diagnosticSum[:]), "publication_state": "NO_PUBLICATION",
		"limits": limitProfile(), "nonclaims": nonclaimSet([]string{"NO_ACCEPTING_ARTIFACT", "NO_EXTERNAL_PUBLICATION"})}
	body["receipt_id"] = objectID("tetra.release.failure-receipt.v1", body, "receipt_id")
	raw, err := canonicalValue(body, 1<<20)
	if err != nil {
		return err
	}
	if writeErr := writeNewFD(o.receiptFD, raw); writeErr != nil {
		return writeErr
	}
	return cause
}

func canonicalValue(value any, limit int) ([]byte, error) {
	raw, err := json.Marshal(value)
	if err != nil {
		return nil, err
	}
	return canonical.CanonicalizeBounded(raw, limit)
}

func objectID(domain string, value map[string]any, idKey string) string {
	body := make(map[string]any, len(value))
	for key, item := range value {
		if key != idKey {
			body[key] = item
		}
	}
	raw, err := canonicalValue(body, closureMax)
	if err != nil {
		panic(err)
	}
	return framedHash(domain, raw)
}

func orderedDigest(domain string, rows []any, limit int) (string, error) {
	raw, err := canonicalValue(rows, limit)
	if err != nil {
		return "", err
	}
	return framedHash(domain, raw), nil
}

func framedHash(domain string, payload []byte) string {
	hash := sha256.New()
	_, _ = hash.Write([]byte(domain))
	_, _ = hash.Write([]byte{0})
	var length [8]byte
	binary.BigEndian.PutUint64(length[:], uint64(len(payload)))
	_, _ = hash.Write(length[:])
	_, _ = hash.Write(payload)
	return hex.EncodeToString(hash.Sum(nil))
}

func writeFramed(writer io.Writer, payload []byte) {
	var length [8]byte
	binary.BigEndian.PutUint64(length[:], uint64(len(payload)))
	_, _ = writer.Write(length[:])
	_, _ = writer.Write(payload)
}

func removeCanonicalStringField(raw []byte, key, value string) ([]byte, error) {
	needle := []byte(",\"" + key + "\":\"" + value + "\"")
	if bytes.Count(raw, needle) != 1 {
		return nil, errors.New("canonical field occurrence mismatch")
	}
	return bytes.Replace(raw, needle, nil, 1), nil
}

func validRelative(value string, allowDot bool) bool {
	if value == "." {
		return allowDot
	}
	if value == "" || len(value) > 4096 || !utf8.ValidString(value) || strings.HasPrefix(value, "/") || strings.ContainsRune(value, 0) || path.Clean(value) != value {
		return false
	}
	for _, component := range strings.Split(value, "/") {
		if component == "" || component == "." || component == ".." {
			return false
		}
	}
	return true
}

func isSHA(value string) bool {
	if len(value) != 64 {
		return false
	}
	for _, current := range value {
		if current < '0' || current > '9' {
			if current < 'a' || current > 'f' {
				return false
			}
		}
	}
	return true
}

func digestHex(raw []byte) string { sum := sha256.Sum256(raw); return hex.EncodeToString(sum[:]) }

func readFD(fd, limit int) ([]byte, error) {
	duplicate, err := syscall.Dup(fd)
	if err != nil {
		return nil, err
	}
	file := os.NewFile(uintptr(duplicate), "fd-input")
	defer file.Close()
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		return nil, err
	}
	raw, err := io.ReadAll(io.LimitReader(file, int64(limit)+1))
	if err != nil {
		return nil, err
	}
	if len(raw) > limit {
		return nil, errors.New("input byte limit exceeded")
	}
	return raw, nil
}

func requireDirectoryFD(fd int) error {
	var stat syscall.Stat_t
	if err := syscall.Fstat(fd, &stat); err != nil {
		return err
	}
	if stat.Mode&syscall.S_IFMT != syscall.S_IFDIR {
		return errors.New("source tree fd is not a directory")
	}
	return nil
}

func requireReadableFD(fd int) error {
	var stat syscall.Stat_t
	if err := syscall.Fstat(fd, &stat); err != nil {
		return err
	}
	if stat.Mode&syscall.S_IFMT != syscall.S_IFREG {
		return errors.New("manifest fd is not regular")
	}
	return nil
}

func requireNewFD(fd int) error {
	var stat syscall.Stat_t
	if err := syscall.Fstat(fd, &stat); err != nil {
		return err
	}
	if stat.Mode&syscall.S_IFMT != syscall.S_IFREG || stat.Size != 0 {
		return errors.New("output descriptor is not new")
	}
	return nil
}

func writeNewFD(fd int, raw []byte) error {
	if err := requireNewFD(fd); err != nil {
		return err
	}
	duplicate, err := syscall.Dup(fd)
	if err != nil {
		return err
	}
	file := os.NewFile(uintptr(duplicate), "fd-output")
	defer file.Close()
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		return err
	}
	for len(raw) > 0 {
		count, err := file.Write(raw)
		if err != nil {
			return err
		}
		if count == 0 {
			return io.ErrShortWrite
		}
		raw = raw[count:]
	}
	return file.Sync()
}
