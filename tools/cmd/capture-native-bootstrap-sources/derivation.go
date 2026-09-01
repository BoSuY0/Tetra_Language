package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"path"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/xi2/xz"
	"tetra_language/tools/internal/v1roadmapexec/canonical"
)

func deriveSelectedAuthenticationRow(source sourceModel, object map[string]any, response []byte) ([]byte, error) {
	canonicalResponse, err := canonical.CanonicalizeBounded(response, 16<<20)
	if err != nil {
		return nil, errors.New("selected-row API response is not strict JSON")
	}
	root, err := decodeObject(canonicalResponse)
	if err != nil {
		return nil, err
	}
	var selected map[string]any
	switch stringValue(object, "kind") {
	case "PYPI_SELECTED_ROW_V1":
		selected, err = derivePyPIReleaseFileRow(source, root)
	case "GITHUB_RELEASE_ASSET_ROW_V1":
		selected, err = deriveGitHubReleaseAssetRow(source, root)
	default:
		return nil, errors.New("selected-row kind unsupported")
	}
	if err != nil {
		return nil, err
	}
	raw, err := json.Marshal(selected)
	if err != nil {
		return nil, err
	}
	row, err := canonical.Canonicalize(raw)
	if err != nil {
		return nil, err
	}
	expectedBytes, bytesOK := uintValue(object, "bytes", 1, 16<<20)
	if !bytesOK || uint64(len(row)) != expectedBytes || digestBytes(row) != stringValue(object, "sha256") {
		return nil, errors.New("selected-row identity mismatch")
	}
	return row, nil
}

func derivePyPIReleaseFileRow(source sourceModel, response map[string]any) (map[string]any, error) {
	info, infoOK := response["info"].(map[string]any)
	urls, urlsOK := response["urls"].([]any)
	project, version, filename := stringValue(source.value, "project"), stringValue(source.value, "version"), stringValue(source.value, "filename")
	if !infoOK || !urlsOK || stringValue(info, "name") != project || stringValue(info, "version") != version {
		return nil, errors.New("PyPI project or version mismatch")
	}
	var match map[string]any
	for _, value := range urls {
		candidate, ok := value.(map[string]any)
		if !ok || stringValue(candidate, "packagetype") != "sdist" || stringValue(candidate, "filename") != filename {
			continue
		}
		if match != nil {
			return nil, errors.New("PyPI selected row ambiguous")
		}
		match = candidate
	}
	if match == nil {
		return nil, errors.New("PyPI selected row absent")
	}
	digests, ok := match["digests"].(map[string]any)
	size, sizeOK := uintValue(match, "size", 1, 9007199254740991)
	yanked, yankedOK := match["yanked"].(bool)
	hasSignature, signatureOK := match["has_sig"].(bool)
	if !ok || !sizeOK || !yankedOK || yanked || !signatureOK ||
		(source.expectedBytes != 0 && size != source.expectedBytes) ||
		(source.expectedSHA256 != "" && stringValue(digests, "sha256") != source.expectedSHA256) {
		return nil, errors.New("PyPI selected row content mismatch")
	}
	return map[string]any{
		"schema": "PyPIReleaseFileRowV1", "project": project, "version": version,
		"filename": filename, "packagetype": "sdist", "python_version": stringValue(match, "python_version"),
		"requires_python": match["requires_python"], "size": json.Number(strconv.FormatUint(size, 10)),
		"sha256": stringValue(digests, "sha256"), "blake2b_256": stringValue(digests, "blake2b_256"),
		"upload_time_iso_8601": stringValue(match, "upload_time_iso_8601"), "url": stringValue(match, "url"),
		"yanked": yanked, "has_sig": hasSignature,
	}, nil
}

func deriveGitHubReleaseAssetRow(source sourceModel, response map[string]any) (map[string]any, error) {
	if source.sourceID != "SL-LLVM-22_1_8" || stringValue(response, "tag_name") != "llvmorg-22.1.8" ||
		mustUint(response, "id") != 340179026 || response["immutable"] != false || response["draft"] != false || response["prerelease"] != false {
		return nil, errors.New("GitHub release identity mismatch")
	}
	assets, ok := response["assets"].([]any)
	if !ok {
		return nil, errors.New("GitHub release assets absent")
	}
	var match map[string]any
	for _, value := range assets {
		candidate, candidateOK := value.(map[string]any)
		if !candidateOK || stringValue(candidate, "name") != "llvm-project-22.1.8.src.tar.xz" || mustUint(candidate, "id") != 449271625 {
			continue
		}
		if match != nil {
			return nil, errors.New("GitHub release asset ambiguous")
		}
		match = candidate
	}
	if match == nil || stringValue(match, "node_id") != "RA_kwDOBITxeM4ax1dJ" ||
		stringValue(match, "digest") != "sha256:922f1817a0df7b1489272d18134ee0087a8b068828f87ac63b9861b1a9965888" ||
		mustUint(match, "size") != 167061596 {
		return nil, errors.New("GitHub release asset identity mismatch")
	}
	return map[string]any{
		"schema": "GitHubReleaseAssetRowV1", "repository": "llvm/llvm-project", "release_id": json.Number("340179026"),
		"tag_name": "llvmorg-22.1.8", "release_immutable": false, "draft": false, "prerelease": false,
		"asset_id": json.Number("449271625"), "node_id": stringValue(match, "node_id"), "name": stringValue(match, "name"),
		"content_type": stringValue(match, "content_type"), "state": stringValue(match, "state"),
		"size": json.Number("167061596"), "digest": stringValue(match, "digest"), "created_at": stringValue(match, "created_at"),
		"updated_at": stringValue(match, "updated_at"), "browser_download_url": stringValue(match, "browser_download_url"),
	}, nil
}

type debianPackageArtifact struct {
	Package, Version, Architecture, Filename, SHA256, Source string
	Bytes                                                    uint64
}

type debianSourceArtifact struct {
	Package, Version, Filename, SHA256 string
	Bytes                              uint64
}

type debianClosure struct {
	Packages []debianPackageArtifact
	Sources  []debianSourceArtifact
}

func decodeDebianIndex(raw []byte) ([]byte, error) {
	reader, err := xz.NewReader(bytes.NewReader(raw), 1<<30)
	if err != nil {
		return nil, errors.New("Debian index is not the frozen XZ transport")
	}
	decoded, err := io.ReadAll(io.LimitReader(reader, 1<<30+1))
	if err != nil || len(decoded) > 1<<30 {
		return nil, errors.New("Debian index expansion exceeds limit")
	}
	return decoded, nil
}

type liveBootstrapArtifact struct {
	Step, URL, Filename, SHA256 string
}

type debianBinaryRow struct {
	fields   map[string]string
	artifact debianPackageArtifact
	pre      []debianDependency
	depends  []debianDependency
	provides []debianProvide
}

type debianDependency struct {
	alternatives []debianAlternative
}

type debianAlternative struct {
	name, operator, version string
}

type debianProvide struct {
	name, version string
}

func deriveDebianClosure(binaryAll, binaryAMD64, sources []byte, roots []string) (debianClosure, error) {
	allRows, err := parseDebianBinaryIndex(binaryAll)
	if err != nil {
		return debianClosure{}, fmt.Errorf("binary-all index: %w", err)
	}
	amd64Rows, err := parseDebianBinaryIndex(binaryAMD64)
	if err != nil {
		return debianClosure{}, fmt.Errorf("binary-amd64 index: %w", err)
	}
	rows := append(allRows, amd64Rows...)
	byName := make(map[string][]debianBinaryRow)
	providers := make(map[string][]debianBinaryRow)
	for _, row := range rows {
		byName[row.artifact.Package] = append(byName[row.artifact.Package], row)
		for _, provided := range row.provides {
			copy := row
			copy.fields = cloneStringMap(row.fields)
			copy.fields["provided-version"] = provided.version
			providers[provided.name] = append(providers[provided.name], copy)
		}
	}
	rootNames := append([]string(nil), roots...)
	sort.Strings(rootNames)
	queue := make([]debianAlternative, len(rootNames))
	for index, name := range rootNames {
		if !validDebianName(name) {
			return debianClosure{}, errors.New("root package name invalid")
		}
		queue[index] = debianAlternative{name: name}
	}
	selected := make(map[string]debianBinaryRow)
	ordered := make([]debianBinaryRow, 0)
	for len(queue) != 0 {
		want := queue[0]
		queue = queue[1:]
		row, ok := selectDebianCandidate(want, byName, providers)
		if !ok {
			return debianClosure{}, fmt.Errorf("unsatisfied dependency: %s", want.name)
		}
		if existing, present := selected[row.artifact.Package]; present {
			if existing.artifact.Version != row.artifact.Version {
				return debianClosure{}, fmt.Errorf("conflicting selected version for %s", row.artifact.Package)
			}
			continue
		}
		selected[row.artifact.Package] = row
		ordered = append(ordered, row)
		for _, group := range [][]debianDependency{row.pre, row.depends} {
			group = append([]debianDependency(nil), group...)
			sort.SliceStable(group, func(left, right int) bool {
				return group[left].alternatives[0].name < group[right].alternatives[0].name
			})
			for _, dependency := range group {
				var chosen *debianAlternative
				for alternativeIndex := range dependency.alternatives {
					alternative := dependency.alternatives[alternativeIndex]
					if _, available := selectDebianCandidate(alternative, byName, providers); available {
						chosen = &alternative
						break
					}
				}
				if chosen == nil {
					return debianClosure{}, fmt.Errorf("dependency alternatives unsatisfied for %s", row.artifact.Package)
				}
				queue = append(queue, *chosen)
			}
		}
	}
	result := debianClosure{Packages: make([]debianPackageArtifact, len(ordered))}
	sourceNames := make(map[string]string)
	for index, row := range ordered {
		result.Packages[index] = row.artifact
		name, version := debianSourceIdentity(row.artifact)
		sourceNames[name] = version
	}
	sourceRows, err := parseDebianSourceIndex(sources)
	if err != nil {
		return debianClosure{}, fmt.Errorf("sources index: %w", err)
	}
	for sourceName, wantedVersion := range sourceNames {
		matches := sourceRows[sourceName]
		if wantedVersion == "" && len(matches) == 0 {
			continue
		}
		var selectedVersion string
		for _, artifact := range matches {
			if wantedVersion != "" && artifact.Version != wantedVersion {
				continue
			}
			if selectedVersion == "" || debianVersionCompare(artifact.Version, selectedVersion) > 0 {
				selectedVersion = artifact.Version
			}
		}
		for _, artifact := range matches {
			if artifact.Version == selectedVersion {
				result.Sources = append(result.Sources, artifact)
			}
		}
	}
	sort.Slice(result.Sources, func(left, right int) bool {
		if result.Sources[left].Package != result.Sources[right].Package {
			return result.Sources[left].Package < result.Sources[right].Package
		}
		return result.Sources[left].Filename < result.Sources[right].Filename
	})
	return result, nil
}

func parseDebianBinaryIndex(raw []byte) ([]debianBinaryRow, error) {
	paragraphs, err := parseDebianParagraphs(raw)
	if err != nil {
		return nil, err
	}
	result := make([]debianBinaryRow, 0, len(paragraphs))
	for _, fields := range paragraphs {
		name, version := fields["Package"], fields["Version"]
		size, sizeErr := strconv.ParseUint(fields["Size"], 10, 64)
		if !validDebianName(name) || version == "" || fields["Filename"] == "" || sizeErr != nil || !isSHA256(fields["SHA256"]) {
			return nil, errors.New("binary package identity invalid")
		}
		pre, err := parseDebianDependencies(fields["Pre-Depends"])
		if err != nil {
			return nil, err
		}
		depends, err := parseDebianDependencies(fields["Depends"])
		if err != nil {
			return nil, err
		}
		provides, err := parseDebianProvides(fields["Provides"])
		if err != nil {
			return nil, err
		}
		result = append(result, debianBinaryRow{fields: fields, pre: pre, depends: depends, provides: provides, artifact: debianPackageArtifact{
			Package: name, Version: version, Architecture: fields["Architecture"], Filename: fields["Filename"], Bytes: size,
			SHA256: fields["SHA256"], Source: fields["Source"],
		}})
	}
	return result, nil
}

func parseDebianSourceIndex(raw []byte) (map[string][]debianSourceArtifact, error) {
	paragraphs, err := parseDebianParagraphs(raw)
	if err != nil {
		return nil, err
	}
	result := make(map[string][]debianSourceArtifact)
	for _, fields := range paragraphs {
		name, version, directory := fields["Package"], fields["Version"], fields["Directory"]
		if !validDebianName(name) || version == "" || directory == "" {
			return nil, errors.New("source package identity invalid")
		}
		lines := strings.Split(strings.TrimSpace(fields["Checksums-Sha256"]), "\n")
		if len(lines) == 1 && lines[0] == "" {
			return nil, errors.New("source SHA256 closure absent")
		}
		for _, line := range lines {
			parts := strings.Fields(line)
			if len(parts) != 3 || !isSHA256(parts[0]) {
				return nil, errors.New("source artifact identity invalid")
			}
			size, err := strconv.ParseUint(parts[1], 10, 64)
			if err != nil || path.Base(parts[2]) != parts[2] {
				return nil, errors.New("source artifact size or name invalid")
			}
			result[name] = append(result[name], debianSourceArtifact{Package: name, Version: version, Filename: path.Join(directory, parts[2]), Bytes: size, SHA256: parts[0]})
		}
	}
	return result, nil
}

func parseDebianParagraphs(raw []byte) ([]map[string]string, error) {
	if len(raw) == 0 || bytes.IndexByte(raw, 0) >= 0 || !utf8Valid(raw) {
		return nil, errors.New("index encoding invalid")
	}
	raw = bytes.ReplaceAll(raw, []byte("\r\n"), []byte("\n"))
	blocks := strings.Split(strings.TrimSpace(string(raw)), "\n\n")
	result := make([]map[string]string, 0, len(blocks))
	for _, block := range blocks {
		fields := make(map[string]string)
		last := ""
		for _, line := range strings.Split(block, "\n") {
			if strings.HasPrefix(line, " ") || strings.HasPrefix(line, "\t") {
				if last == "" {
					return nil, errors.New("orphan continuation")
				}
				fields[last] += "\n" + strings.TrimSpace(line)
				continue
			}
			key, value, ok := strings.Cut(line, ":")
			if !ok || key == "" || fields[key] != "" {
				return nil, errors.New("index field invalid")
			}
			last = key
			fields[key] = strings.TrimSpace(value)
		}
		result = append(result, fields)
	}
	return result, nil
}

func parseDebianDependencies(raw string) ([]debianDependency, error) {
	if strings.TrimSpace(raw) == "" {
		return nil, nil
	}
	groups, err := splitOutsideParentheses(raw, ',')
	if err != nil {
		return nil, err
	}
	result := make([]debianDependency, 0, len(groups))
	for _, group := range groups {
		alternatives, err := splitOutsideParentheses(group, '|')
		if err != nil {
			return nil, err
		}
		dependency := debianDependency{}
		for _, text := range alternatives {
			alternative, err := parseDebianAlternative(text)
			if err != nil {
				return nil, fmt.Errorf("dependency alternative %q: %w", strings.TrimSpace(text), err)
			}
			dependency.alternatives = append(dependency.alternatives, alternative)
		}
		result = append(result, dependency)
	}
	return result, nil
}

func parseDebianAlternative(raw string) (debianAlternative, error) {
	raw = strings.TrimSpace(raw)
	if index := strings.Index(raw, "["); index >= 0 {
		raw = strings.TrimSpace(raw[:index])
	}
	namePart := raw
	constraint := ""
	if open := strings.Index(raw, "("); open >= 0 {
		if !strings.HasSuffix(raw, ")") {
			return debianAlternative{}, errors.New("dependency constraint invalid")
		}
		namePart, constraint = strings.TrimSpace(raw[:open]), strings.TrimSpace(raw[open+1:len(raw)-1])
	}
	if base, qualifier, found := strings.Cut(namePart, ":"); found {
		if !validDebianArchitecture(qualifier) {
			return debianAlternative{}, errors.New("dependency architecture qualifier invalid")
		}
		namePart = base
	}
	if !validDebianName(namePart) {
		return debianAlternative{}, errors.New("dependency name invalid")
	}
	result := debianAlternative{name: namePart}
	if constraint != "" {
		parts := strings.Fields(constraint)
		if len(parts) != 2 || !map[string]bool{"<<": true, "<=": true, "=": true, ">=": true, ">>": true}[parts[0]] {
			return debianAlternative{}, errors.New("dependency version constraint invalid")
		}
		result.operator, result.version = parts[0], parts[1]
	}
	return result, nil
}

func parseDebianProvides(raw string) ([]debianProvide, error) {
	if strings.TrimSpace(raw) == "" {
		return nil, nil
	}
	parts, err := splitOutsideParentheses(raw, ',')
	if err != nil {
		return nil, err
	}
	result := make([]debianProvide, 0, len(parts))
	for _, part := range parts {
		alternative, err := parseDebianAlternative(part)
		if err != nil || (alternative.operator != "" && alternative.operator != "=") {
			return nil, errors.New("provided package identity invalid")
		}
		result = append(result, debianProvide{name: alternative.name, version: alternative.version})
	}
	return result, nil
}

func selectDebianCandidate(want debianAlternative, byName, providers map[string][]debianBinaryRow) (debianBinaryRow, bool) {
	candidates := make([]debianBinaryRow, 0)
	for _, row := range byName[want.name] {
		if debianConstraintSatisfied(row.artifact.Version, want.operator, want.version) {
			row.fields = cloneStringMap(row.fields)
			row.fields["selection-version"] = row.artifact.Version
			candidates = append(candidates, row)
		}
	}
	for _, row := range providers[want.name] {
		version := row.fields["provided-version"]
		if want.operator == "" || (version != "" && debianConstraintSatisfied(version, want.operator, want.version)) {
			row.fields = cloneStringMap(row.fields)
			row.fields["selection-version"] = version
			candidates = append(candidates, row)
		}
	}
	if len(candidates) == 0 {
		return debianBinaryRow{}, false
	}
	sort.SliceStable(candidates, func(left, right int) bool {
		comparison := debianVersionCompare(candidates[left].fields["selection-version"], candidates[right].fields["selection-version"])
		if comparison != 0 {
			return comparison > 0
		}
		return candidates[left].artifact.Package < candidates[right].artifact.Package
	})
	return candidates[0], true
}

func debianSourceIdentity(artifact debianPackageArtifact) (string, string) {
	if artifact.Source == "" {
		return artifact.Package, artifact.Version
	}
	text := strings.TrimSpace(artifact.Source)
	if open := strings.LastIndex(text, " ("); open >= 0 && strings.HasSuffix(text, ")") {
		return text[:open], text[open+2 : len(text)-1]
	}
	return text, ""
}

const liveBootstrapArchiveRoot = "live-bootstrap-9a268c4c39cae952b268bc86da342be2175f03d4"

func deriveLiveBootstrapClosure(repository []byte, archiveRoot, manifestPath, stepsRoot, cutStep, mirrorOrigin string) ([]liveBootstrapArtifact, error) {
	mirror, err := url.Parse(mirrorOrigin)
	if err != nil || mirror.Scheme != "https" || mirror.Host == "" || mirror.User != nil || mirror.Path != "" || mirror.RawQuery != "" || mirror.Fragment != "" {
		return nil, errors.New("live-bootstrap mirror origin invalid")
	}
	files, err := readArchiveFiles(repository)
	if err != nil {
		return nil, err
	}
	files, err = stripArchiveRoot(files, archiveRoot)
	if err != nil {
		return nil, err
	}
	manifest, ok := files[manifestPath]
	if !ok {
		return nil, errors.New("live-bootstrap manifest absent")
	}
	steps := make([]string, 0)
	foundCut := false
	for _, rawLine := range strings.Split(string(manifest.raw), "\n") {
		line := strings.TrimSpace(strings.SplitN(rawLine, "#", 2)[0])
		if line == "" {
			continue
		}
		key, value, ok := strings.Cut(line, ":")
		key, value = strings.TrimSpace(key), strings.TrimSpace(value)
		if !ok || value == "" || !map[string]bool{"build": true, "define": true, "improve": true, "jump": true, "uninstall": true}[key] {
			return nil, errors.New("live-bootstrap manifest directive invalid")
		}
		if key != "build" {
			continue
		}
		step := strings.Fields(value)[0]
		if !validLiveBootstrapStep(step) {
			return nil, errors.New("live-bootstrap build step invalid")
		}
		steps = append(steps, step)
		if step == cutStep {
			foundCut = true
			break
		}
	}
	if !foundCut {
		return nil, errors.New("live-bootstrap cut step absent")
	}
	result := make([]liveBootstrapArtifact, 0)
	seen := make(map[string]struct{})
	for _, step := range steps {
		entry, exists := files[path.Join(stepsRoot, step, "sources")]
		if !exists {
			continue
		}
		order := make([]string, 0)
		filenames := make(map[string]string)
		for _, rawLine := range strings.Split(string(entry.raw), "\n") {
			line := strings.TrimSpace(strings.SplitN(rawLine, "#", 2)[0])
			if line == "" {
				continue
			}
			parts := strings.Fields(line)
			var sourceURL, digest, filename string
			switch parts[0] {
			case "f":
				if len(parts) != 3 && len(parts) != 4 {
					return nil, errors.New("live-bootstrap file source directive invalid")
				}
				sourceURL, digest = parts[1], parts[2]
				if len(parts) == 4 {
					filename = parts[3]
				}
			case "g":
				if len(parts) != 4 && len(parts) != 5 {
					return nil, errors.New("live-bootstrap Git source directive invalid")
				}
				repositoryURL, reference, found := strings.Cut(parts[1], "~")
				if !found || reference == "" || !validHTTPSURL(repositoryURL) {
					return nil, errors.New("live-bootstrap Git source identity invalid")
				}
				sourceURL, digest = parts[2], parts[3]
				if len(parts) == 5 {
					filename = parts[4]
				}
			default:
				return nil, errors.New("live-bootstrap source directive invalid")
			}
			if !isSHA256(digest) {
				return nil, errors.New("live-bootstrap source digest invalid")
			}
			if sourceURL != "_" && !validHTTPSourceURL(sourceURL) {
				return nil, errors.New("live-bootstrap source URL invalid")
			}
			if filename == "" {
				if sourceURL == "_" {
					return nil, errors.New("live-bootstrap generated Git source filename absent")
				}
				parsed, _ := url.Parse(sourceURL)
				filename = path.Base(parsed.Path)
			}
			if path.Base(filename) != filename || filename == "." || filename == ".." {
				return nil, errors.New("live-bootstrap source filename invalid")
			}
			if previous, present := filenames[digest]; present && previous != filename {
				return nil, errors.New("live-bootstrap digest has conflicting filenames")
			} else if !present {
				order = append(order, digest)
			}
			filenames[digest] = filename
		}
		for _, digest := range order {
			if _, duplicate := seen[digest]; duplicate {
				continue
			}
			filename := filenames[digest]
			result = append(result, liveBootstrapArtifact{Step: step, URL: mirrorOrigin + "/" + filename, Filename: filename, SHA256: digest})
			seen[digest] = struct{}{}
		}
	}
	return result, nil
}

func stripArchiveRoot(files map[string]archiveFile, archiveRoot string) (map[string]archiveFile, error) {
	if archiveRoot == "" {
		return files, nil
	}
	if path.Clean(archiveRoot) != archiveRoot || archiveRoot == "." || path.IsAbs(archiveRoot) ||
		strings.HasPrefix(archiveRoot, "../") || strings.ContainsRune(archiveRoot, 0) {
		return nil, errors.New("live-bootstrap archive root invalid")
	}
	prefix := archiveRoot + "/"
	stripped := make(map[string]archiveFile, len(files))
	for name, file := range files {
		if !strings.HasPrefix(name, prefix) {
			return nil, errors.New("live-bootstrap archive member outside bound root")
		}
		relative := strings.TrimPrefix(name, prefix)
		if relative == "" || path.Clean(relative) != relative || path.IsAbs(relative) || strings.HasPrefix(relative, "../") {
			return nil, errors.New("live-bootstrap archive member root stripping invalid")
		}
		if _, duplicate := stripped[relative]; duplicate {
			return nil, errors.New("live-bootstrap archive member root stripping collision")
		}
		stripped[relative] = file
	}
	if len(stripped) == 0 {
		return nil, errors.New("live-bootstrap archive root is empty")
	}
	return stripped, nil
}

func validHTTPSourceURL(value string) bool {
	parsed, err := url.Parse(value)
	return err == nil && (parsed.Scheme == "http" || parsed.Scheme == "https") && parsed.Host != "" && parsed.User == nil && parsed.Path != "" && parsed.RawQuery == "" && parsed.Fragment == ""
}

func validHTTPSURL(value string) bool {
	parsed, err := url.Parse(value)
	return err == nil && parsed.Scheme == "https" && parsed.Host != "" && parsed.User == nil && parsed.RawQuery == "" && parsed.Fragment == ""
}

func validLiveBootstrapStep(value string) bool {
	if value == "" || value == "." || value == ".." {
		return false
	}
	for _, character := range []byte(value) {
		if character >= 'A' && character <= 'Z' || character >= 'a' && character <= 'z' ||
			character >= '0' && character <= '9' || character == '-' || character == '_' || character == '.' || character == '+' {
			continue
		}
		return false
	}
	return true
}

type archiveFile struct {
	raw      []byte
	mode     int64
	typeflag byte
}

func readArchiveFiles(raw []byte) (map[string]archiveFile, error) {
	reader, err := archiveReader(raw)
	if err != nil {
		return nil, err
	}
	tarReader := tar.NewReader(reader)
	result := make(map[string]archiveFile)
	var total uint64
	for count := 0; ; count++ {
		header, err := tarReader.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil || count >= 1_000_000 {
			return nil, errors.New("archive header invalid")
		}
		name := path.Clean(header.Name)
		if name == "." || strings.HasPrefix(name, "../") || path.IsAbs(name) || strings.ContainsRune(name, 0) {
			return nil, errors.New("archive path invalid")
		}
		switch header.Typeflag {
		case tar.TypeDir:
			continue
		case tar.TypeXGlobalHeader, tar.TypeXHeader:
			continue
		case tar.TypeReg, tar.TypeRegA:
			if header.Size < 0 || uint64(header.Size) > aggregateByteLimit || total > aggregateByteLimit-uint64(header.Size) {
				return nil, errors.New("archive size limit")
			}
			body, err := io.ReadAll(io.LimitReader(tarReader, header.Size+1))
			if err != nil || int64(len(body)) != header.Size {
				return nil, errors.New("archive member truncated")
			}
			total += uint64(len(body))
			if _, duplicate := result[name]; duplicate {
				return nil, errors.New("archive path duplicate")
			}
			result[name] = archiveFile{raw: body, mode: header.Mode, typeflag: tar.TypeReg}
		case tar.TypeSymlink:
			if header.Linkname == "" || strings.ContainsRune(header.Linkname, 0) {
				return nil, errors.New("archive symlink invalid")
			}
			result[name] = archiveFile{raw: []byte(header.Linkname), mode: 0o777, typeflag: tar.TypeSymlink}
		default:
			return nil, fmt.Errorf("archive member type forbidden: %d", header.Typeflag)
		}
	}
	if len(result) == 0 {
		return nil, errors.New("archive is empty")
	}
	return result, nil
}

func archiveReader(raw []byte) (io.Reader, error) {
	switch {
	case len(raw) >= 2 && raw[0] == 0x1f && raw[1] == 0x8b:
		return gzip.NewReader(bytes.NewReader(raw))
	case len(raw) >= 6 && bytes.Equal(raw[:6], []byte{0xfd, '7', 'z', 'X', 'Z', 0x00}):
		return xz.NewReader(bytes.NewReader(raw), 1<<30)
	default:
		return bytes.NewReader(raw), nil
	}
}

func gitTreeSHA1(repository []byte) (string, error) {
	files, err := readArchiveFiles(repository)
	if err != nil {
		return "", err
	}
	root := &gitTreeNode{children: make(map[string]*gitTreeNode)}
	for name, file := range files {
		parts := strings.Split(name, "/")
		node := root
		for _, part := range parts[:len(parts)-1] {
			child := node.children[part]
			if child == nil {
				child = &gitTreeNode{children: make(map[string]*gitTreeNode)}
				node.children[part] = child
			}
			if child.file != nil {
				return "", errors.New("Git tree path collision")
			}
			node = child
		}
		leaf := parts[len(parts)-1]
		if node.children[leaf] != nil {
			return "", errors.New("Git tree path duplicate")
		}
		copy := file
		node.children[leaf] = &gitTreeNode{file: &copy}
	}
	digest, err := hashGitTree(root)
	if err != nil {
		return "", err
	}
	return hex.EncodeToString(digest), nil
}

type gitTreeNode struct {
	children map[string]*gitTreeNode
	file     *archiveFile
}

func hashGitTree(node *gitTreeNode) ([]byte, error) {
	keys := make([]string, 0, len(node.children))
	for key := range node.children {
		keys = append(keys, key)
	}
	sort.Slice(keys, func(left, right int) bool {
		leftName, rightName := keys[left], keys[right]
		if node.children[leftName].file == nil {
			leftName += "/"
		}
		if node.children[rightName].file == nil {
			rightName += "/"
		}
		return leftName < rightName
	})
	var body bytes.Buffer
	for _, name := range keys {
		child := node.children[name]
		mode := "40000"
		var digest []byte
		if child.file == nil {
			var err error
			digest, err = hashGitTree(child)
			if err != nil {
				return nil, err
			}
		} else {
			mode = "100644"
			if child.file.typeflag == tar.TypeSymlink {
				mode = "120000"
			} else if child.file.mode&0o111 != 0 {
				mode = "100755"
			}
			digest = gitObjectSHA1("blob", child.file.raw)
		}
		body.WriteString(mode)
		body.WriteByte(' ')
		body.WriteString(name)
		body.WriteByte(0)
		body.Write(digest)
	}
	return gitObjectSHA1("tree", body.Bytes()), nil
}

func gitObjectSHA1(kind string, body []byte) []byte {
	hasher := sha1.New()
	_, _ = fmt.Fprintf(hasher, "%s %d%c", kind, len(body), byte(0))
	_, _ = hasher.Write(body)
	return hasher.Sum(nil)
}

func normalizeGitArchive(repository []byte, expectedTree, prefix, commit string, commitTime int64) ([]byte, error) {
	if !isHexWidth(expectedTree, 40) || !isHexWidth(commit, 40) || commitTime <= 0 ||
		(prefix != "" && (!strings.HasSuffix(prefix, "/") || path.Clean(prefix) != strings.TrimSuffix(prefix, "/"))) {
		return nil, errors.New("normalized Git archive parameters invalid")
	}
	actualTree, err := gitTreeSHA1(repository)
	if err != nil || actualTree != expectedTree {
		return nil, errors.New("normalized Git archive tree mismatch")
	}
	files, err := readArchiveFiles(repository)
	if err != nil {
		return nil, err
	}
	var output bytes.Buffer
	archiveTime := time.Unix(commitTime, 0)
	if err := writeGitPAXGlobalHeader(&output, commit, commitTime); err != nil {
		return nil, err
	}
	writer := tar.NewWriter(&output)
	writeHeader := func(name string, file archiveFile, directory bool) error {
		mode := int64(0o664)
		if file.mode&0o111 != 0 {
			mode = 0o775
		}
		header := &tar.Header{
			Name: prefix + name, Mode: mode, Size: int64(len(file.raw)), ModTime: archiveTime,
			Uid: 0, Gid: 0, Uname: "root", Gname: "root", Typeflag: tar.TypeReg, Format: tar.FormatPAX,
		}
		if directory {
			header.Name, header.Mode, header.Size, header.Typeflag = prefix+name, 0o775, 0, tar.TypeDir
		}
		if file.typeflag == tar.TypeSymlink {
			header.Typeflag, header.Linkname, header.Size, header.Mode = tar.TypeSymlink, string(file.raw), 0, 0o777
		}
		if err := writer.WriteHeader(header); err != nil {
			return err
		}
		if header.Typeflag == tar.TypeReg {
			if _, err := writer.Write(file.raw); err != nil {
				return err
			}
		}
		return nil
	}
	if prefix != "" {
		if err := writeHeader("", archiveFile{}, true); err != nil {
			return nil, err
		}
	}
	keys := gitArchiveOrder(files)
	for _, name := range keys {
		if strings.HasSuffix(name, "/") {
			if err := writeHeader(name, archiveFile{}, true); err != nil {
				return nil, err
			}
			continue
		}
		if err := writeHeader(name, files[name], false); err != nil {
			return nil, err
		}
	}
	if err := writer.Close(); err != nil {
		return nil, err
	}
	if remainder := output.Len() % 10240; remainder != 0 {
		output.Write(make([]byte, 10240-remainder))
	}
	raw := output.Bytes()
	patchGitTarChecksums(raw[1024:])
	return raw, nil
}

func patchGitTarChecksums(raw []byte) {
	for offset := 0; offset+512 <= len(raw); {
		header := raw[offset : offset+512]
		if bytes.Equal(header, make([]byte, 512)) {
			return
		}
		sizeText := strings.TrimLeft(string(bytes.Trim(header[124:136], "\x00 ")), "0")
		size := int64(0)
		if sizeText != "" {
			size, _ = strconv.ParseInt(sizeText, 8, 64)
		}
		for index := 148; index < 156; index++ {
			header[index] = ' '
		}
		checksum := int64(0)
		for _, value := range header {
			checksum += int64(value)
		}
		putTarOctal(header[148:156], checksum)
		offset += 512 + int((size+511)/512)*512
	}
}

func writeGitPAXGlobalHeader(writer io.Writer, commit string, commitTime int64) error {
	record := " comment=" + commit + "\n"
	for width := 1; ; width++ {
		candidate := strconv.Itoa(width+len(record)) + record
		if len(candidate) == width+len(record) {
			record = candidate
			break
		}
	}
	block := make([]byte, 512)
	copy(block[0:100], "pax_global_header")
	putTarOctal(block[100:108], 0o666)
	putTarOctal(block[108:116], 0)
	putTarOctal(block[116:124], 0)
	putTarOctal(block[124:136], int64(len(record)))
	putTarOctal(block[136:148], commitTime)
	for index := 148; index < 156; index++ {
		block[index] = ' '
	}
	block[156] = tar.TypeXGlobalHeader
	copy(block[257:263], "ustar\x00")
	copy(block[263:265], "00")
	copy(block[265:297], "root")
	copy(block[297:329], "root")
	putTarOctal(block[329:337], 0)
	putTarOctal(block[337:345], 0)
	checksum := int64(0)
	for _, value := range block {
		checksum += int64(value)
	}
	putTarOctal(block[148:156], checksum)
	if _, err := writer.Write(block); err != nil {
		return err
	}
	body := make([]byte, 512)
	copy(body, record)
	_, err := writer.Write(body)
	return err
}

func putTarOctal(field []byte, value int64) {
	text := strconv.FormatInt(value, 8)
	for index := range field {
		field[index] = '0'
	}
	copy(field[len(field)-1-len(text):len(field)-1], text)
	field[len(field)-1] = 0
}

type gitArchiveOrderNode struct {
	files map[string]struct{}
	dirs  map[string]*gitArchiveOrderNode
}

func gitArchiveOrder(files map[string]archiveFile) []string {
	root := &gitArchiveOrderNode{files: map[string]struct{}{}, dirs: map[string]*gitArchiveOrderNode{}}
	for name := range files {
		parts := strings.Split(name, "/")
		node := root
		for _, part := range parts[:len(parts)-1] {
			if node.dirs[part] == nil {
				node.dirs[part] = &gitArchiveOrderNode{files: map[string]struct{}{}, dirs: map[string]*gitArchiveOrderNode{}}
			}
			node = node.dirs[part]
		}
		node.files[parts[len(parts)-1]] = struct{}{}
	}
	result := make([]string, 0, len(files))
	var visit func(*gitArchiveOrderNode, string)
	visit = func(node *gitArchiveOrderNode, prefix string) {
		names := make([]string, 0, len(node.files)+len(node.dirs))
		for name := range node.files {
			names = append(names, name)
		}
		for name := range node.dirs {
			names = append(names, name+"/")
		}
		sort.Strings(names)
		for _, name := range names {
			full := prefix + name
			result = append(result, full)
			if strings.HasSuffix(name, "/") {
				visit(node.dirs[strings.TrimSuffix(name, "/")], full)
			}
		}
	}
	visit(root, "")
	return result
}

func debianConstraintSatisfied(actual, operator, wanted string) bool {
	if operator == "" {
		return true
	}
	comparison := debianVersionCompare(actual, wanted)
	switch operator {
	case "<<":
		return comparison < 0
	case "<=":
		return comparison <= 0
	case "=":
		return comparison == 0
	case ">=":
		return comparison >= 0
	case ">>":
		return comparison > 0
	default:
		return false
	}
}

func debianVersionCompare(left, right string) int {
	leftEpoch, leftUpstream, leftRevision := splitDebianVersion(left)
	rightEpoch, rightUpstream, rightRevision := splitDebianVersion(right)
	if leftEpoch < rightEpoch {
		return -1
	}
	if leftEpoch > rightEpoch {
		return 1
	}
	if result := compareDebianPart(leftUpstream, rightUpstream); result != 0 {
		return result
	}
	return compareDebianPart(leftRevision, rightRevision)
}

func splitDebianVersion(value string) (uint64, string, string) {
	epoch := uint64(0)
	if colon := strings.IndexByte(value, ':'); colon >= 0 {
		epoch, _ = strconv.ParseUint(value[:colon], 10, 64)
		value = value[colon+1:]
	}
	upstream, revision := value, "0"
	if dash := strings.LastIndexByte(value, '-'); dash >= 0 {
		upstream, revision = value[:dash], value[dash+1:]
	}
	return epoch, upstream, revision
}

func compareDebianPart(left, right string) int {
	for len(left) != 0 || len(right) != 0 {
		for (len(left) != 0 && (left[0] < '0' || left[0] > '9')) || (len(right) != 0 && (right[0] < '0' || right[0] > '9')) {
			leftOrder, rightOrder := debianCharacterOrder(left), debianCharacterOrder(right)
			if leftOrder < rightOrder {
				return -1
			}
			if leftOrder > rightOrder {
				return 1
			}
			if len(left) != 0 {
				left = left[1:]
			}
			if len(right) != 0 {
				right = right[1:]
			}
		}
		leftDigits, leftRest := takeDigits(left)
		rightDigits, rightRest := takeDigits(right)
		leftDigits = strings.TrimLeft(leftDigits, "0")
		rightDigits = strings.TrimLeft(rightDigits, "0")
		if len(leftDigits) < len(rightDigits) {
			return -1
		}
		if len(leftDigits) > len(rightDigits) {
			return 1
		}
		if leftDigits < rightDigits {
			return -1
		}
		if leftDigits > rightDigits {
			return 1
		}
		left, right = leftRest, rightRest
	}
	return 0
}

func debianCharacterOrder(value string) int {
	if value == "" {
		return 0
	}
	character := value[0]
	if character == '~' {
		return -1
	}
	if character >= 'A' && character <= 'Z' || character >= 'a' && character <= 'z' {
		return int(character)
	}
	if character >= '0' && character <= '9' {
		return 0
	}
	return int(character) + 256
}

func takeDigits(value string) (string, string) {
	index := 0
	for index < len(value) && value[index] >= '0' && value[index] <= '9' {
		index++
	}
	return value[:index], value[index:]
}

func splitOutsideParentheses(value string, delimiter byte) ([]string, error) {
	depth, start := 0, 0
	result := make([]string, 0)
	for index := 0; index < len(value); index++ {
		switch value[index] {
		case '(':
			depth++
		case ')':
			depth--
			if depth < 0 {
				return nil, errors.New("unbalanced parentheses")
			}
		default:
			if value[index] == delimiter && depth == 0 {
				result = append(result, strings.TrimSpace(value[start:index]))
				start = index + 1
			}
		}
	}
	if depth != 0 {
		return nil, errors.New("unbalanced parentheses")
	}
	result = append(result, strings.TrimSpace(value[start:]))
	for _, item := range result {
		if item == "" {
			return nil, errors.New("empty list item")
		}
	}
	return result, nil
}

func validDebianName(value string) bool {
	if value == "" {
		return false
	}
	for index, character := range []byte(value) {
		if character >= 'a' && character <= 'z' || character >= '0' && character <= '9' || (index > 0 && (character == '+' || character == '-' || character == '.')) {
			continue
		}
		return false
	}
	return true
}

func validDebianArchitecture(value string) bool {
	if value == "" {
		return false
	}
	for _, character := range []byte(value) {
		if character >= 'a' && character <= 'z' || character >= '0' && character <= '9' || character == '-' {
			continue
		}
		return false
	}
	return true
}

func cloneStringMap(value map[string]string) map[string]string {
	result := make(map[string]string, len(value)+1)
	for key, item := range value {
		result[key] = item
	}
	return result
}

func utf8Valid(value []byte) bool {
	return strings.ToValidUTF8(string(value), "\ufffd") == string(value)
}
