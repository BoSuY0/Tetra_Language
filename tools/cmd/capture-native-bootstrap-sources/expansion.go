package main

import (
	"context"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"path"
	"strconv"
	"strings"
)

type derivedDescriptor struct {
	rule                       map[string]any
	rootSources                []sourceModel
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

func gitDerivationRule(rules []map[string]any, sourceID string) (map[string]any, error) {
	for _, rule := range rules {
		if stringValue(rule, "kind") != "NORMALIZED_GIT_ARCHIVE_V1" {
			continue
		}
		parameters, err := derivationParameterMap(rule)
		if err != nil {
			return nil, err
		}
		if parameters["repository_source_id"] == sourceID {
			return rule, nil
		}
	}
	return nil, errors.New("normalized Git derivation rule absent")
}

func derivePlanDescriptors(recipe recipeModel, staged []stagedObject, byDigest map[string]int) ([]derivedDescriptor, error) {
	rootByID := make(map[string]sourceModel, len(recipe.sources))
	rawByID := make(map[string][]byte, len(recipe.sources))
	for _, source := range recipe.sources {
		rootByID[source.sourceID] = source
	}
	loadRoot := func(sourceID string) error {
		if rawByID[sourceID] != nil {
			return nil
		}
		source, ok := rootByID[sourceID]
		if !ok {
			return errors.New("derivation root source not declared")
		}
		index, ok := byDigest[source.expectedSHA256]
		if !ok {
			return errors.New("derivation root absent from capture")
		}
		raw, err := readStage(staged[index].file, int64(aggregateByteLimit))
		if err != nil {
			return err
		}
		rawByID[sourceID] = raw
		return nil
	}
	result := make([]derivedDescriptor, 0)
	seenSourceIDs := make(map[string]struct{}, len(recipe.sources))
	for _, source := range recipe.sources {
		seenSourceIDs[source.sourceID] = struct{}{}
	}
	for _, rule := range recipe.rules {
		parameters, err := derivationParameterMap(rule)
		if err != nil {
			return nil, err
		}
		rootIDs := mustStringArray(rule, "root_source_ids")
		roots := make([]sourceModel, len(rootIDs))
		for index, rootID := range rootIDs {
			root, exists := rootByID[rootID]
			if !exists {
				return nil, errors.New("derivation root source not declared")
			}
			if err := loadRoot(rootID); err != nil {
				return nil, err
			}
			roots[index] = root
		}
		start := len(result)
		switch stringValue(rule, "kind") {
		case "DEBIAN_SIGNED_DEPENDENCY_CLOSURE_V1":
			debianSnapshotRedirect := parameters["package_redirect_policy"] ==
				"EXACT_SNAPSHOT_FILE_SHA1_BASENAME_V1"
			binaryAll, err := decodeDebianIndex(rawByID[parameters["binary_all_source_id"]])
			if err != nil {
				return nil, err
			}
			binaryAMD64, err := decodeDebianIndex(rawByID[parameters["binary_amd64_source_id"]])
			if err != nil {
				return nil, err
			}
			sources, err := decodeDebianIndex(rawByID[parameters["sources_source_id"]])
			if err != nil {
				return nil, err
			}
			closure, err := deriveDebianClosure(binaryAll, binaryAMD64, sources, strings.Split(parameters["root_packages"], ","))
			if err != nil {
				return nil, err
			}
			for _, artifact := range closure.Packages {
				size := artifact.Bytes
				indexRoot := rootByID[parameters["binary_amd64_source_id"]]
				if artifact.Architecture == "all" {
					indexRoot = rootByID[parameters["binary_all_source_id"]]
				}
				result = append(result, derivedDescriptor{
					rule: rule, rootSources: roots,
					sourceID: derivedSourceID("SL-DEBIAN-BINARY", artifact.Package+"-"+artifact.Version+"-"+artifact.Architecture, artifact.SHA256),
					kind:     "DEBIAN_BINARY_PACKAGE", project: artifact.Package, version: artifact.Version, filename: path.Base(artifact.Filename),
					origin: parameters["snapshot_origin"], urlPath: path.Join(parameters["snapshot_prefix"], artifact.Filename),
					terminalHost: hostFromOrigin(parameters["snapshot_origin"]), terminalPath: path.Join(parameters["snapshot_prefix"], artifact.Filename),
					debianSnapshotRedirect: debianSnapshotRedirect, sha256: artifact.SHA256, expectedBytes: &size,
					indexOrigin: indexRoot.origin, indexPath: indexRoot.path,
				})
			}
			for _, artifact := range closure.Sources {
				size := artifact.Bytes
				indexRoot := rootByID[parameters["sources_source_id"]]
				result = append(result, derivedDescriptor{
					rule: rule, rootSources: roots,
					sourceID: derivedSourceID("SL-DEBIAN-SOURCE", artifact.Package+"-"+artifact.Version, artifact.SHA256),
					kind:     "DEBIAN_SOURCE_ARCHIVE", project: artifact.Package, version: artifact.Version, filename: path.Base(artifact.Filename),
					origin: parameters["snapshot_origin"], urlPath: path.Join(parameters["snapshot_prefix"], artifact.Filename),
					terminalHost: hostFromOrigin(parameters["snapshot_origin"]), terminalPath: path.Join(parameters["snapshot_prefix"], artifact.Filename),
					debianSnapshotRedirect: debianSnapshotRedirect, sha256: artifact.SHA256, expectedBytes: &size,
					indexOrigin: indexRoot.origin, indexPath: indexRoot.path,
				})
			}
		case "LIVE_BOOTSTRAP_REACHABLE_SOURCE_CLOSURE_V1":
			repositoryRoot := rootByID[parameters["repository_source_id"]]
			artifacts, err := deriveLiveBootstrapClosure(rawByID[repositoryRoot.sourceID], parameters["archive_root"], parameters["manifest_path"], parameters["steps_root"], parameters["cut_step"], parameters["mirror_origin"])
			if err != nil {
				return nil, err
			}
			for _, artifact := range artifacts {
				parsed, _ := url.Parse(artifact.URL)
				result = append(result, derivedDescriptor{
					rule: rule, rootSources: roots,
					sourceID: derivedSourceID("SL-LIVE-BOOTSTRAP", artifact.Step, artifact.SHA256),
					kind:     "LIVE_BOOTSTRAP_SOURCE", project: artifact.Step, version: "LIVE_BOOTSTRAP_V1", filename: artifact.Filename,
					origin: parsed.Scheme + "://" + parsed.Host, urlPath: parsed.EscapedPath(), terminalHost: parsed.Hostname(), terminalPath: parsed.EscapedPath(), sha256: artifact.SHA256,
					indexOrigin: repositoryRoot.origin, indexPath: "/" + strings.TrimPrefix(parameters["manifest_path"], "/"),
				})
			}
		case "NORMALIZED_GIT_ARCHIVE_V1":
			root := rootByID[parameters["repository_source_id"]]
			if stringValue(root.value, "peeled_commit") != parameters["commit"] || stringValue(root.value, "tree") != parameters["tree"] {
				return nil, errors.New("normalized Git root commit or tree mismatch")
			}
			commitTime, err := strconv.ParseInt(parameters["commit_time_unix"], 10, 64)
			if err != nil {
				return nil, errors.New("normalized Git commit time invalid")
			}
			normalized, err := normalizeGitArchive(rawByID[root.sourceID], parameters["tree"], parameters["prefix"], parameters["commit"], commitTime)
			if err != nil || digestBytes(normalized) != parameters["output_sha256"] {
				return nil, errors.New("normalized Git archive digest mismatch")
			}
			size := uint64(len(normalized))
			result = append(result, derivedDescriptor{
				rule: rule, rootSources: roots,
				sourceID: parameters["output_source_id"], kind: "NORMALIZED_GIT_ARCHIVE",
				project: parameters["project"], version: parameters["version"], filename: strings.TrimSuffix(parameters["prefix"], "/") + ".tar",
				origin: root.origin, urlPath: root.path, terminalHost: root.terminalHost, terminalPath: root.terminalPath,
				sha256: parameters["output_sha256"], expectedBytes: &size,
				vcsRepository: stringValue(root.value, "vcs_repository"), vcsRef: parameters["commit"],
				tagObject: stringValue(root.value, "tag_object"), commit: parameters["commit"], tree: parameters["tree"], generated: normalized,
			})
		default:
			return nil, errors.New("derivation rule kind unsupported")
		}
		maximum, _ := uintValue(rule, "maximum_output_rows", 1, 4294967295)
		if uint64(len(result)-start) > maximum {
			return nil, errors.New("derivation rule output-row limit exceeded")
		}
	}
	for _, descriptor := range result {
		if descriptor.sourceID == "" {
			return nil, errors.New("derived source ID absent")
		}
		if _, duplicate := seenSourceIDs[descriptor.sourceID]; duplicate {
			return nil, fmt.Errorf("derived source ID duplicate: %s", descriptor.sourceID)
		}
		seenSourceIDs[descriptor.sourceID] = struct{}{}
	}
	return result, nil
}

func derivedSourceRow(descriptor derivedDescriptor, ordinal int, size uint64) map[string]any {
	if descriptor.terminalPath == "" {
		descriptor.terminalPath = descriptor.urlPath
	}
	authentication := make([]any, len(descriptor.rootSources))
	for index, root := range descriptor.rootSources {
		object := map[string]any{
			"ordinal": json.Number(strconv.Itoa(index)), "object_id": root.sourceID, "kind": "DERIVATION_ROOT", "origin": root.origin, "path": root.path,
			"bytes": json.Number(strconv.FormatUint(root.expectedBytes, 10)), "sha256": root.expectedSHA256, "authority_role": "AUTHENTICATED_DERIVATION_ROOT",
			"signer_fingerprint": "SOURCE_ROW:" + stringValue(root.value, "row_id"), "verification_profile": stringValue(descriptor.rule, "kind"),
		}
		object["row_id"] = objectID("tetra.release.authentication-object.v1", object, "row_id")
		authentication[index] = object
	}
	directConsumers := mustAnyArray(descriptor.rule, "direct_consumers")
	descendants := mustAnyArray(descriptor.rule, "invalidation_descendants")
	row := map[string]any{
		"ordinal": json.Number(strconv.Itoa(ordinal)), "source_id": descriptor.sourceID, "kind": descriptor.kind, "project": descriptor.project, "version": descriptor.version,
		"filename": descriptor.filename, "initial_origin": descriptor.origin, "initial_path": descriptor.urlPath,
		"redirect_count": json.Number(strconv.Itoa(len(descriptor.redirects))), "redirects": append([]any(nil), descriptor.redirects...),
		"terminal_host": descriptor.terminalHost, "terminal_path": descriptor.terminalPath, "expected_size": json.Number(strconv.FormatUint(size, 10)), "sha256": descriptor.sha256,
		"authentication_mode": "AUTHENTICATED_DERIVATION_V1", "authentication_object_count": json.Number(strconv.Itoa(len(authentication))), "authentication_objects": authentication,
		"index_origin": descriptor.indexOrigin, "index_path": descriptor.indexPath, "selected_row_size": json.Number(strconv.FormatUint(size, 10)), "selected_row_sha256": descriptor.sha256,
		"vcs_repository": descriptor.vcsRepository, "vcs_ref": descriptor.vcsRef,
		"tag_object": descriptor.tagObject, "peeled_commit": descriptor.commit, "tree": descriptor.tree,
		"verification_level": "AUDIT_BYTES_VERIFIED", "direct_consumer_count": json.Number(strconv.Itoa(len(directConsumers))), "direct_consumers": directConsumers,
		"invalidation_descendant_count": json.Number(strconv.Itoa(len(descendants))), "invalidation_descendants": descendants,
	}
	if descriptor.indexOrigin == "" {
		row["selected_row_size"], row["selected_row_sha256"] = nil, nil
	}
	row["row_id"] = objectID("tetra.release.native-bootstrap-source-row.v2", row, "row_id")
	return row
}

func materializeDerivedSources(ctx context.Context, rootFD int, roots *x509.CertPool, recipe *recipeModel, staged []stagedObject, observations []map[string]any, byDigest map[string]int, aggregate uint64) ([]stagedObject, []map[string]any, uint64, error) {
	descriptors, err := derivePlanDescriptors(*recipe, staged, byDigest)
	if err != nil {
		return staged, observations, aggregate, classifiedError{"CAPTURE_PLAN_EXPANSION_MISMATCH", err}
	}
	for _, descriptor := range descriptors {
		var stage stagedObject
		var rows []map[string]any
		if descriptor.debianSnapshotRedirect {
			var downloaded stagedObject
			downloaded, rows, descriptor.redirects, descriptor.terminalPath, err = downloadDerivedDebianSnapshotExpected(
				ctx, rootFD, roots, recipe.decisionID, descriptor.sourceID,
				descriptor.origin, descriptor.urlPath, *descriptor.expectedBytes, descriptor.sha256,
			)
			if err != nil {
				return staged, observations, aggregate, classifyCaptureError(
					sourceModel{sourceID: descriptor.sourceID, authenticationMode: "AUTHENTICATED_DERIVATION_V1"}, nil, err,
				)
			}
			stage, staged, aggregate, err = reconcileDerivedDebianStage(
				staged, byDigest, aggregate, downloaded,
			)
			if err != nil {
				return staged, observations, aggregate, err
			}
		} else if existing, exists := byDigest[descriptor.sha256]; exists {
			stage = staged[existing]
			if descriptor.expectedBytes != nil && stage.bytes != *descriptor.expectedBytes {
				return staged, observations, aggregate, classifiedError{"SOURCE_ARTIFACT_SIZE_MISMATCH", errors.New("derived duplicate size mismatch")}
			}
		} else {
			switch {
			case descriptor.generated != nil:
				stage, err = stageBytes(rootFD, descriptor.generated, descriptor.sourceID, descriptor.sourceID, "SOURCE_ARCHIVE")
			case descriptor.expectedBytes != nil:
				stage, rows, err = downloadExpected(
					ctx, rootFD, roots, recipe.decisionID, descriptor.sourceID, descriptor.sourceID, "SOURCE_ARCHIVE",
					descriptor.origin, descriptor.urlPath, descriptor.terminalHost, descriptor.terminalPath,
					false, *descriptor.expectedBytes, descriptor.sha256, []any{},
				)
			default:
				stage, rows, err = downloadDigestBounded(
					ctx, rootFD, roots, descriptor.sourceID, descriptor.origin,
					descriptor.urlPath, descriptor.terminalHost, descriptor.sha256,
				)
			}
			if err != nil {
				return staged, observations, aggregate, classifyCaptureError(
					sourceModel{sourceID: descriptor.sourceID, authenticationMode: "AUTHENTICATED_DERIVATION_V1"}, nil, err,
				)
			}
			if aggregate > aggregateByteLimit-stage.bytes {
				_ = stage.file.Close()
				return staged, observations, aggregate, classifiedError{"SOURCE_ARTIFACT_SIZE_MISMATCH", errors.New("aggregate capture limit")}
			}
			aggregate += stage.bytes
			byDigest[descriptor.sha256] = len(staged)
			staged = append(staged, stage)
		}
		for _, row := range rows {
			row["ordinal"], row["attempt"] = len(observations), len(observations)
			row["row_id"] = objectID("tetra.release.transport-observation-row.v1", row, "row_id")
			observations = append(observations, row)
		}
		row := derivedSourceRow(descriptor, len(recipe.sources), stage.bytes)
		source, parseErr := parseSource(row, len(recipe.sources))
		if parseErr != nil {
			return staged, observations, aggregate, classifiedError{"CAPTURE_PLAN_EXPANSION_MISMATCH", parseErr}
		}
		if err := verifyAuthentication(source, staged, byDigest, nil); err != nil {
			return staged, observations, aggregate, classifiedError{"CAPTURE_AUTHENTICATION_MISMATCH", err}
		}
		recipe.sources = append(recipe.sources, source)
	}
	return staged, observations, aggregate, nil
}

func reconcileDerivedDebianStage(
	staged []stagedObject, byDigest map[string]int, aggregate uint64,
	downloaded stagedObject,
) (stagedObject, []stagedObject, uint64, error) {
	closeDownloaded := func() {
		if downloaded.file != nil {
			_ = downloaded.file.Close()
		}
	}
	if existing, exists := byDigest[downloaded.sha256]; exists {
		if existing < 0 || existing >= len(staged) {
			closeDownloaded()
			return stagedObject{}, staged, aggregate, classifiedError{
				"CAPTURE_PLAN_EXPANSION_MISMATCH", errors.New("derived Debian content stage index mismatch"),
			}
		}
		current := staged[existing]
		if current.sha256 != downloaded.sha256 || current.bytes != downloaded.bytes {
			closeDownloaded()
			return stagedObject{}, staged, aggregate, classifiedError{
				"SOURCE_ARTIFACT_SIZE_MISMATCH", errors.New("derived Debian aliased content mismatch"),
			}
		}
		closeDownloaded()
		return current, staged, aggregate, nil
	}
	if downloaded.bytes > aggregateByteLimit || aggregate > aggregateByteLimit-downloaded.bytes {
		closeDownloaded()
		return stagedObject{}, staged, aggregate, classifiedError{
			"SOURCE_ARTIFACT_SIZE_MISMATCH", errors.New("aggregate capture limit"),
		}
	}
	byDigest[downloaded.sha256] = len(staged)
	return downloaded, append(staged, downloaded), aggregate + downloaded.bytes, nil
}

func derivationParameterMap(rule map[string]any) (map[string]string, error) {
	values, ok := arrayValue(rule, "parameters")
	if !ok {
		return nil, errors.New("derivation parameters absent")
	}
	result := make(map[string]string, len(values))
	for _, raw := range values {
		text, ok := raw.(string)
		key, value, cut := strings.Cut(text, "=")
		if !ok || !cut || key == "" || value == "" || result[key] != "" {
			return nil, errors.New("derivation parameter grammar")
		}
		result[key] = value
	}
	return result, nil
}

func derivedSourceID(prefix, label, digest string) string {
	var cleaned strings.Builder
	lastDash := false
	for _, character := range strings.ToUpper(label) {
		if character >= 'A' && character <= 'Z' || character >= '0' && character <= '9' {
			cleaned.WriteRune(character)
			lastDash = false
		} else if cleaned.Len() != 0 && !lastDash {
			cleaned.WriteByte('-')
			lastDash = true
		}
		if cleaned.Len() >= 40 {
			break
		}
	}
	return prefix + "-" + strings.Trim(cleaned.String(), "-") + "-" + digest[:16]
}

func hostFromOrigin(origin string) string {
	parsed, _ := url.Parse(origin)
	return parsed.Hostname()
}

func mustStringArray(value map[string]any, key string) []string {
	raw, _ := arrayValue(value, key)
	result := make([]string, len(raw))
	for index := range raw {
		result[index], _ = raw[index].(string)
	}
	return result
}

func mustAnyArray(value map[string]any, key string) []any {
	raw, _ := arrayValue(value, key)
	return append([]any(nil), raw...)
}
