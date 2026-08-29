package nativebootstrapverify

import (
	"bytes"
	"errors"
	"fmt"
	"net/url"
	"path"
	"strconv"
	"strings"
)

const planReplayByteLimit = int64(1 << 30)

type replayProjection struct {
	rule                       map[string]any
	roots                      []map[string]any
	sourceID, kind             string
	project, version           string
	filename                   string
	origin, urlPath            string
	terminalHost, terminalPath string
	redirects                  []any
	debianSnapshotRedirect     bool
	sha256                     string
	expectedBytes              *uint64
	indexOrigin, indexPath     string
	vcsRepository, vcsRef      string
	tagObject, commit, tree    string
	generated                  []byte
}

func replayCandidateExpansion(rootFD int, recipe, candidate map[string]any) error {
	plan, _ := mapValue(recipe, "acquisition_plan")
	literals, _ := arrayValue(plan, "literal_rows")
	candidateRows, _ := arrayValue(candidate, "rows")
	rootByID := make(map[string]map[string]any, len(literals))
	for _, raw := range literals {
		row := raw.(map[string]any)
		rootByID[stringValue(row, "source_id")] = row
	}
	rawByID := make(map[string][]byte)
	loadRoot := func(sourceID string) ([]byte, error) {
		if raw := rawByID[sourceID]; raw != nil {
			return raw, nil
		}
		row, exists := rootByID[sourceID]
		if !exists {
			return nil, errors.New("replay root source absent")
		}
		digest := stringValue(row, "sha256")
		name := "sha256/" + digest[:2] + "/" + digest
		size := integerValue(row, "expected_size")
		if size == ^uint64(0) || size > uint64(planReplayByteLimit) {
			return nil, errors.New("replay root exceeds bounded reader")
		}
		if err := verifyRegularAt(rootFD, name, size, digest); err != nil {
			return nil, err
		}
		raw, err := readRegularAt(rootFD, name, planReplayByteLimit)
		if err != nil {
			return nil, err
		}
		rawByID[sourceID] = raw
		return raw, nil
	}
	rules, _ := arrayValue(plan, "derivation_rules")
	expected := make([]replayProjection, 0)
	for _, rawRule := range rules {
		rule := rawRule.(map[string]any)
		parameters, err := replayParameters(rule)
		if err != nil {
			return err
		}
		rootIDs, _ := arrayValue(rule, "root_source_ids")
		roots := make([]map[string]any, len(rootIDs))
		for index, rawID := range rootIDs {
			id := rawID.(string)
			roots[index] = rootByID[id]
			if _, err := loadRoot(id); err != nil {
				return err
			}
		}
		start := len(expected)
		switch stringValue(rule, "kind") {
		case "DEBIAN_SIGNED_DEPENDENCY_CLOSURE_V1":
			debianSnapshotRedirect := parameters["package_redirect_policy"] ==
				"EXACT_SNAPSHOT_FILE_SHA1_BASENAME_V1"
			all, err := loadRoot(parameters["binary_all_source_id"])
			if err != nil {
				return err
			}
			amd64, err := loadRoot(parameters["binary_amd64_source_id"])
			if err != nil {
				return err
			}
			sources, err := loadRoot(parameters["sources_source_id"])
			if err != nil {
				return err
			}
			all, err = decodeDebianIndex(all)
			if err != nil {
				return err
			}
			amd64, err = decodeDebianIndex(amd64)
			if err != nil {
				return err
			}
			sources, err = decodeDebianIndex(sources)
			if err != nil {
				return err
			}
			closure, err := deriveDebianClosure(all, amd64, sources, strings.Split(parameters["root_packages"], ","))
			if err != nil {
				return err
			}
			for _, artifact := range closure.Packages {
				size := artifact.Bytes
				indexRow := rootByID[parameters["binary_amd64_source_id"]]
				if artifact.Architecture == "all" {
					indexRow = rootByID[parameters["binary_all_source_id"]]
				}
				expected = append(expected, replayProjection{
					rule: rule, roots: roots,
					sourceID: replaySourceID("SL-DEBIAN-BINARY", artifact.Package+"-"+artifact.Version+"-"+artifact.Architecture, artifact.SHA256),
					kind:     "DEBIAN_BINARY_PACKAGE", project: artifact.Package, version: artifact.Version, filename: path.Base(artifact.Filename),
					origin: parameters["snapshot_origin"], urlPath: path.Join(parameters["snapshot_prefix"], artifact.Filename),
					terminalHost: replayHost(parameters["snapshot_origin"]), terminalPath: path.Join(parameters["snapshot_prefix"], artifact.Filename),
					debianSnapshotRedirect: debianSnapshotRedirect, sha256: artifact.SHA256, expectedBytes: &size,
					indexOrigin: stringValue(indexRow, "initial_origin"), indexPath: stringValue(indexRow, "initial_path"),
				})
			}
			for _, artifact := range closure.Sources {
				size := artifact.Bytes
				indexRow := rootByID[parameters["sources_source_id"]]
				expected = append(expected, replayProjection{
					rule: rule, roots: roots,
					sourceID: replaySourceID("SL-DEBIAN-SOURCE", artifact.Package+"-"+artifact.Version, artifact.SHA256),
					kind:     "DEBIAN_SOURCE_ARCHIVE", project: artifact.Package, version: artifact.Version, filename: path.Base(artifact.Filename),
					origin: parameters["snapshot_origin"], urlPath: path.Join(parameters["snapshot_prefix"], artifact.Filename),
					terminalHost: replayHost(parameters["snapshot_origin"]), terminalPath: path.Join(parameters["snapshot_prefix"], artifact.Filename),
					debianSnapshotRedirect: debianSnapshotRedirect, sha256: artifact.SHA256, expectedBytes: &size,
					indexOrigin: stringValue(indexRow, "initial_origin"), indexPath: stringValue(indexRow, "initial_path"),
				})
			}
		case "LIVE_BOOTSTRAP_REACHABLE_SOURCE_CLOSURE_V1":
			repositoryRow := rootByID[parameters["repository_source_id"]]
			repository, err := loadRoot(parameters["repository_source_id"])
			if err != nil {
				return err
			}
			artifacts, err := deriveLiveBootstrapClosure(repository, parameters["archive_root"], parameters["manifest_path"], parameters["steps_root"], parameters["cut_step"], parameters["mirror_origin"])
			if err != nil {
				return err
			}
			for _, artifact := range artifacts {
				parsed, _ := url.Parse(artifact.URL)
				expected = append(expected, replayProjection{
					rule: rule, roots: roots,
					sourceID: replaySourceID("SL-LIVE-BOOTSTRAP", artifact.Step, artifact.SHA256),
					kind:     "LIVE_BOOTSTRAP_SOURCE", project: artifact.Step, version: "LIVE_BOOTSTRAP_V1", filename: artifact.Filename,
					origin: parsed.Scheme + "://" + parsed.Host, urlPath: parsed.EscapedPath(), terminalHost: parsed.Hostname(), terminalPath: parsed.EscapedPath(), sha256: artifact.SHA256,
					indexOrigin: stringValue(repositoryRow, "initial_origin"),
					indexPath:   "/" + strings.TrimPrefix(parameters["manifest_path"], "/"),
				})
			}
		case "NORMALIZED_GIT_ARCHIVE_V1":
			repositoryRow := rootByID[parameters["repository_source_id"]]
			if stringValue(repositoryRow, "peeled_commit") != parameters["commit"] || stringValue(repositoryRow, "tree") != parameters["tree"] {
				return errors.New("replay normalized Git root mismatch")
			}
			repository, err := loadRoot(parameters["repository_source_id"])
			if err != nil {
				return err
			}
			commitTime, err := strconv.ParseInt(parameters["commit_time_unix"], 10, 64)
			if err != nil {
				return errors.New("replay normalized Git commit time invalid")
			}
			normalized, err := normalizeGitArchive(repository, parameters["tree"], parameters["prefix"], parameters["commit"], commitTime)
			if err != nil || digestBytes(normalized) != parameters["output_sha256"] {
				return errors.New("replay normalized Git archive mismatch")
			}
			size := uint64(len(normalized))
			expected = append(expected, replayProjection{
				rule: rule, roots: roots, sourceID: parameters["output_source_id"], kind: "NORMALIZED_GIT_ARCHIVE",
				project: parameters["project"], version: parameters["version"], filename: strings.TrimSuffix(parameters["prefix"], "/") + ".tar",
				origin: stringValue(repositoryRow, "initial_origin"), urlPath: stringValue(repositoryRow, "initial_path"),
				terminalHost: stringValue(repositoryRow, "terminal_host"), terminalPath: stringValue(repositoryRow, "terminal_path"), sha256: parameters["output_sha256"], expectedBytes: &size,
				vcsRepository: stringValue(repositoryRow, "vcs_repository"), vcsRef: parameters["commit"],
				tagObject: stringValue(repositoryRow, "tag_object"), commit: parameters["commit"], tree: parameters["tree"], generated: normalized,
			})
		default:
			return errors.New("replay derivation rule unsupported")
		}
		if uint64(len(expected)-start) > integerValue(rule, "maximum_output_rows") {
			return errors.New("replay derivation limit exceeded")
		}
	}
	if len(candidateRows) != len(literals)+len(expected) {
		return errors.New("candidate does not equal complete plan expansion")
	}
	for index, projection := range expected {
		candidateRow := candidateRows[len(literals)+index].(map[string]any)
		size := integerValue(candidateRow, "expected_size")
		if projection.expectedBytes != nil && size != *projection.expectedBytes {
			return errors.New("derived candidate size mismatch")
		}
		if size == ^uint64(0) {
			return errors.New("derived candidate size absent")
		}
		if projection.debianSnapshotRedirect {
			redirects, terminalPath, err := replayDerivedDebianSnapshotRedirect(
				projection, candidateRow,
			)
			if err != nil {
				return fmt.Errorf("derived Debian redirect %d: %w", index, err)
			}
			projection.redirects, projection.terminalPath = redirects, terminalPath
		}
		want := replaySourceRow(projection, len(literals)+index, size)
		if !bytes.Equal(mustCanonical(want), mustCanonical(candidateRow)) {
			return fmt.Errorf("derived candidate row %d differs from replay", index)
		}
		if projection.generated != nil {
			digest := projection.sha256
			objectRaw, err := readRegularAt(rootFD, "sha256/"+digest[:2]+"/"+digest, planReplayByteLimit)
			if err != nil || !bytes.Equal(objectRaw, projection.generated) {
				return errors.New("normalized Git CAS bytes differ from replay")
			}
		}
	}
	return nil
}

func replaySourceRow(projection replayProjection, ordinal int, size uint64) map[string]any {
	if projection.terminalPath == "" {
		projection.terminalPath = projection.urlPath
	}
	authentication := make([]any, len(projection.roots))
	for index, root := range projection.roots {
		object := map[string]any{
			"ordinal": index, "object_id": stringValue(root, "source_id"), "kind": "DERIVATION_ROOT",
			"origin": stringValue(root, "initial_origin"), "path": stringValue(root, "initial_path"),
			"bytes": integerValue(root, "expected_size"), "sha256": stringValue(root, "sha256"),
			"authority_role":       "AUTHENTICATED_DERIVATION_ROOT",
			"signer_fingerprint":   "SOURCE_ROW:" + stringValue(root, "row_id"),
			"verification_profile": stringValue(projection.rule, "kind"),
		}
		object["row_id"] = objectID("tetra.release.authentication-object.v1", object, "row_id")
		authentication[index] = object
	}
	direct, _ := arrayValue(projection.rule, "direct_consumers")
	descendants, _ := arrayValue(projection.rule, "invalidation_descendants")
	row := map[string]any{
		"ordinal": ordinal, "source_id": projection.sourceID, "kind": projection.kind,
		"project": projection.project, "version": projection.version, "filename": projection.filename,
		"initial_origin": projection.origin, "initial_path": projection.urlPath,
		"redirect_count": len(projection.redirects), "redirects": append([]any(nil), projection.redirects...), "terminal_host": projection.terminalHost,
		"terminal_path": projection.terminalPath, "expected_size": size, "sha256": projection.sha256,
		"authentication_mode":         "AUTHENTICATED_DERIVATION_V1",
		"authentication_object_count": len(authentication), "authentication_objects": authentication,
		"index_origin": projection.indexOrigin, "index_path": projection.indexPath,
		"selected_row_size": size, "selected_row_sha256": projection.sha256,
		"vcs_repository": projection.vcsRepository, "vcs_ref": projection.vcsRef,
		"tag_object": projection.tagObject, "peeled_commit": projection.commit, "tree": projection.tree,
		"verification_level":    "AUDIT_BYTES_VERIFIED",
		"direct_consumer_count": len(direct), "direct_consumers": append([]any(nil), direct...),
		"invalidation_descendant_count": len(descendants), "invalidation_descendants": append([]any(nil), descendants...),
	}
	if projection.indexOrigin == "" {
		row["selected_row_size"], row["selected_row_sha256"] = nil, nil
	}
	row["row_id"] = objectID("tetra.release.native-bootstrap-source-row.v2", row, "row_id")
	return row
}

func replayDerivedDebianSnapshotRedirect(
	projection replayProjection, candidate map[string]any,
) ([]any, string, error) {
	redirects, ok := arrayValue(candidate, "redirects")
	if !ok || integerValue(candidate, "redirect_count") != 1 || len(redirects) != 1 ||
		stringValue(candidate, "terminal_host") != "snapshot.debian.org" {
		return nil, "", errors.New("redirect closure mismatch")
	}
	redirect, ok := redirects[0].(map[string]any)
	if !ok || integerValue(redirect, "ordinal") != 0 || integerValue(redirect, "status") != 302 ||
		stringValue(redirect, "source_host") != "snapshot.debian.org" ||
		stringValue(redirect, "destination_host") != "snapshot.debian.org" ||
		objectID("tetra.release.source-redirect-row.v1", redirect, "row_id") != stringValue(redirect, "row_id") {
		return nil, "", errors.New("redirect identity mismatch")
	}
	terminalPath := stringValue(redirect, "destination_path")
	if terminalPath == "" || stringValue(candidate, "terminal_path") != terminalPath {
		return nil, "", errors.New("terminal path mismatch")
	}
	decoded, err := url.PathUnescape(terminalPath)
	if err != nil {
		return nil, "", errors.New("redirect path encoding invalid")
	}
	parts := strings.Split(strings.TrimPrefix(decoded, "/"), "/")
	if len(parts) != 3 || parts[0] != "file" || !isHexWidth(parts[1], 40) ||
		parts[1] != strings.ToLower(parts[1]) || parts[2] != path.Base(projection.urlPath) ||
		!strings.HasPrefix(terminalPath, "/file/"+parts[1]+"/") ||
		strings.Contains(strings.TrimPrefix(terminalPath, "/file/"+parts[1]+"/"), "/") {
		return nil, "", errors.New("snapshot file path profile mismatch")
	}
	return redirects, terminalPath, nil
}

func replayParameters(rule map[string]any) (map[string]string, error) {
	raw, ok := arrayValue(rule, "parameters")
	if !ok {
		return nil, errors.New("replay parameters absent")
	}
	result := make(map[string]string, len(raw))
	for _, value := range raw {
		text := value.(string)
		key, item, ok := strings.Cut(text, "=")
		if !ok || result[key] != "" {
			return nil, errors.New("replay parameter invalid")
		}
		result[key] = item
	}
	return result, nil
}

func replaySourceID(prefix, label, digest string) string {
	var result strings.Builder
	lastDash := false
	for _, character := range strings.ToUpper(label) {
		if character >= 'A' && character <= 'Z' || character >= '0' && character <= '9' {
			result.WriteRune(character)
			lastDash = false
		} else if result.Len() != 0 && !lastDash {
			result.WriteByte('-')
			lastDash = true
		}
		if result.Len() >= 40 {
			break
		}
	}
	return prefix + "-" + strings.Trim(result.String(), "-") + "-" + digest[:16]
}

func replayHost(origin string) string {
	parsed, _ := url.Parse(origin)
	return parsed.Hostname()
}
