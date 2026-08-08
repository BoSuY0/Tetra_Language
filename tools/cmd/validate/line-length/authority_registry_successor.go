package main

import "regexp"

const (
	authorityRegistryPath = "docs/contracts/release/" +
		"v1-authority-block-registry.v1.json"
	authorityRegistrySHA = "9eb15407bbe0c70426ea4adcb6943a8a" +
		"210204f6fa2e7e72115b14540fe07622"
	authorityRegistrySchemaPath = "docs/contracts/release/" +
		"v1-authority-block-registry.v1.schema.json"
	authorityRegistrySchemaSHA = "c1e7df7135da1c75cfcd0bade7ae8b49" +
		"7c58ba4d799393e3ff5016220f607cda"
	authorityRegistryArchivePath = "docs/contracts/release/archive/" +
		"v1-authority-block-registry.v1.generation-2.jcs"
	authorityRegistryArchiveSHA = "a890fbb56e4b486d5374df76957af988" +
		"26b0965c64dc9c15a3600a796e52a3e3"
	roadmapLocalOutputCatalogPath = "docs/contracts/release/" +
		"v1-roadmap-local-output-catalog.v1.json"
	roadmapLocalOutputCatalogSHA = "2102f520d315fc6524548ed4d5b533785" +
		"d322b853bde129dd60579273d469951"
	roadmapJSONResolutionPath = "docs/contracts/release/" +
		"v1-roadmap-json-resolution.v1.json"
	roadmapJSONResolutionSHA = "c268e4e522eb19682d2afca665898181" +
		"0e3c101c99c21ef687c8389840b2b9ea"
	roadmapPublicationEffectsPath = "docs/contracts/release/" +
		"v1-roadmap-publication-effects.v1.json"
	roadmapPublicationEffectsSHA = "264545d197a477780f9e25609d9ad6cd" +
		"cb10c8b5d187996ff48064bc62256335"

	trustAuthorityPath = "docs/architecture/trust_bootstrap_v1.md"

	trustProfileMarker = "schema=tetra.actor.node-tls-credential-profile.v1"
	trustProfileOldSHA = "63da7d45f0c0552f8851868fe6ae09615" +
		"b96d5fc1e579b4036f21e2d286f0bbd"
	trustProfileSHA = "cc8288f2d8f025a73208a0d9a36645a0" +
		"5b789e80c684606baf740c77655d24b0"

	trustPublicMarker = "schema=tetra.security.trust-bootstrap-public.v1"
	trustPublicSHA    = "9609c59e0a66f7174440b6860128a62c" +
		"196ef1ca08711616b69f9c79e3e2cb36"

	trustRuntimeMarker = "schema=tetra.security.actor-credential-runtime.v1"
	trustRuntimeSHA    = "b426a7582f2aebbfe0c98fcdd937e452e" +
		"962fbe4e86bd4f2eafa67d3b52d25c4"
)

func init() {
	urlPattern = regexp.MustCompile(
		`^(?:[ \t]*(?:(?:[-*+]|[0-9]+[.)])[ \t]+)?` +
			`(?:(?:see|source|url|link):?[ \t]+)?` +
			`<?https?://[^\s<>{}\[\]"']+>?[ \t]*|` +
			`[ \t]*\|[^{}\[\]"]*https?://[^{}\[\]"]*\|[ \t]*)$`,
	)

	replaced := 0
	for index := range canonicalBlockExceptions {
		exception := &canonicalBlockExceptions[index]
		if exception.Path != trustAuthorityPath ||
			exception.Marker != trustProfileMarker {
			continue
		}
		if exception.SHA256 != trustProfileOldSHA {
			panic("unexpected predecessor trust-profile line exception")
		}
		exception.SHA256 = trustProfileSHA
		replaced++
	}
	if replaced != 1 {
		panic("trust-profile predecessor line exception cardinality")
	}

	appendCanonicalExceptionOnce(canonicalBlockException{
		Path: trustAuthorityPath, Marker: trustPublicMarker,
		SHA256: trustPublicSHA,
	})
	appendCanonicalExceptionOnce(canonicalBlockException{
		Path: trustAuthorityPath, Marker: trustRuntimeMarker,
		SHA256: trustRuntimeSHA,
	})
	appendFileExceptionOnce(digestBoundFileException{
		Path: authorityRegistryPath, SHA256: authorityRegistrySHA,
	})
	appendFileExceptionOnce(digestBoundFileException{
		Path:   authorityRegistrySchemaPath,
		SHA256: authorityRegistrySchemaSHA,
	})
	appendFileExceptionOnce(digestBoundFileException{
		Path:   authorityRegistryArchivePath,
		SHA256: authorityRegistryArchiveSHA,
	})
	appendFileExceptionOnce(digestBoundFileException{
		Path:   roadmapLocalOutputCatalogPath,
		SHA256: roadmapLocalOutputCatalogSHA,
	})
	appendFileExceptionOnce(digestBoundFileException{
		Path:   roadmapJSONResolutionPath,
		SHA256: roadmapJSONResolutionSHA,
	})
	appendFileExceptionOnce(digestBoundFileException{
		Path:   roadmapPublicationEffectsPath,
		SHA256: roadmapPublicationEffectsSHA,
	})
}

func appendCanonicalExceptionOnce(candidate canonicalBlockException) {
	for _, exception := range canonicalBlockExceptions {
		if exception.Path == candidate.Path && exception.Marker == candidate.Marker {
			panic("duplicate canonical authority line exception")
		}
	}
	canonicalBlockExceptions = append(canonicalBlockExceptions, candidate)
}

func appendFileExceptionOnce(candidate digestBoundFileException) {
	for _, exception := range digestBoundFileExceptions {
		if exception.Path == candidate.Path {
			panic("duplicate digest-bound file line exception")
		}
	}
	digestBoundFileExceptions = append(digestBoundFileExceptions, candidate)
}
