package main

import (
	"encoding/json"
	"fmt"

	"tetra_language/internal/strictjson"
)

// Keep the existing inventory projection. The other known manifest fields
// remain opaque here; the pinned-pair replay verifies their exact contents.
type inventoryDocumentV4 struct {
	inventoryRootV2
	Declarations      json.RawMessage `json:"declarations"`
	Entries           json.RawMessage `json:"entries"`
	Generator         json.RawMessage `json:"generator"`
	GoDistribution    json.RawMessage `json:"go_distribution_sha256"`
	LinkerSource      json.RawMessage `json:"linker_source_sha256"`
	ManifestBytes     json.RawMessage `json:"manifest_bytes"`
	ManifestSHA256    json.RawMessage `json:"manifest_sha256"`
	ProducerSetSHA256 json.RawMessage `json:"producer_set_sha256"`
	SiteCount         json.RawMessage `json:"site_count"`
	TargetID          json.RawMessage `json:"target_id"`
	ToolchainContract json.RawMessage `json:"toolchain_contract_sha256"`
}

// These are the additional public go list fields of the pinned Go 1.26.5
// toolchain (cmd/go/internal/load.PackagePublic). Do not add them to the
// package identity: directory and build-cache metadata differ in snapshots.
type cliPackageDocumentV4 struct {
	packageIdentityV2
	Module             *cliModuleDocumentV4 `json:"Module"`
	Dir                json.RawMessage      `json:"Dir"`
	ImportComment      json.RawMessage      `json:"ImportComment"`
	Doc                json.RawMessage      `json:"Doc"`
	Target             json.RawMessage      `json:"Target"`
	Shlib              json.RawMessage      `json:"Shlib"`
	Root               json.RawMessage      `json:"Root"`
	ConflictDir        json.RawMessage      `json:"ConflictDir"`
	ForTest            json.RawMessage      `json:"ForTest"`
	Export             json.RawMessage      `json:"Export"`
	BuildID            json.RawMessage      `json:"BuildID"`
	Match              json.RawMessage      `json:"Match"`
	Goroot             json.RawMessage      `json:"Goroot"`
	DepOnly            json.RawMessage      `json:"DepOnly"`
	BinaryOnly         json.RawMessage      `json:"BinaryOnly"`
	DefaultGODEBUG     json.RawMessage      `json:"DefaultGODEBUG"`
	Stale              json.RawMessage      `json:"Stale"`
	StaleReason        json.RawMessage      `json:"StaleReason"`
	CompiledGoFiles    json.RawMessage      `json:"CompiledGoFiles"`
	IgnoredGoFiles     json.RawMessage      `json:"IgnoredGoFiles"`
	InvalidGoFiles     json.RawMessage      `json:"InvalidGoFiles"`
	IgnoredOtherFiles  json.RawMessage      `json:"IgnoredOtherFiles"`
	EmbedPatterns      json.RawMessage      `json:"EmbedPatterns"`
	CgoCFLAGS          json.RawMessage      `json:"CgoCFLAGS"`
	CgoCPPFLAGS        json.RawMessage      `json:"CgoCPPFLAGS"`
	CgoCXXFLAGS        json.RawMessage      `json:"CgoCXXFLAGS"`
	CgoFFLAGS          json.RawMessage      `json:"CgoFFLAGS"`
	CgoLDFLAGS         json.RawMessage      `json:"CgoLDFLAGS"`
	CgoPkgConfig       json.RawMessage      `json:"CgoPkgConfig"`
	ImportMap          json.RawMessage      `json:"ImportMap"`
	TestGoFiles        json.RawMessage      `json:"TestGoFiles"`
	TestImports        json.RawMessage      `json:"TestImports"`
	TestEmbedPatterns  json.RawMessage      `json:"TestEmbedPatterns"`
	TestEmbedFiles     json.RawMessage      `json:"TestEmbedFiles"`
	XTestGoFiles       json.RawMessage      `json:"XTestGoFiles"`
	XTestImports       json.RawMessage      `json:"XTestImports"`
	XTestEmbedPatterns json.RawMessage      `json:"XTestEmbedPatterns"`
	XTestEmbedFiles    json.RawMessage      `json:"XTestEmbedFiles"`
}

// Preserve the four identity fields while closing the pinned go list module
// schema, including every replacement module. Other module metadata stays
// outside the snapshot-independent identity.
type cliModuleDocumentV4 struct {
	moduleIdentityV2
	Replace    *cliModuleDocumentV4 `json:"Replace"`
	Query      json.RawMessage      `json:"Query"`
	Versions   json.RawMessage      `json:"Versions"`
	Time       json.RawMessage      `json:"Time"`
	Update     json.RawMessage      `json:"Update"`
	Indirect   json.RawMessage      `json:"Indirect"`
	Dir        json.RawMessage      `json:"Dir"`
	GoMod      json.RawMessage      `json:"GoMod"`
	GoVersion  json.RawMessage      `json:"GoVersion"`
	Retracted  json.RawMessage      `json:"Retracted"`
	Deprecated json.RawMessage      `json:"Deprecated"`
	Error      json.RawMessage      `json:"Error"`
	Sum        json.RawMessage      `json:"Sum"`
	GoModSum   json.RawMessage      `json:"GoModSum"`
	Origin     json.RawMessage      `json:"Origin"`
	Reuse      json.RawMessage      `json:"Reuse"`
}

func (document *cliModuleDocumentV4) identityV2() *moduleIdentityV2 {
	if document == nil {
		return nil
	}
	identity := document.moduleIdentityV2
	identity.Replace = document.Replace.identityV2()
	return &identity
}

func decodeCLIPlanDocumentsV4(raw []byte) ([]packageIdentityV2, error) {
	wire, err := cliPlanStreamArrayV4(raw)
	if err != nil {
		return nil, err
	}
	var documents []cliPackageDocumentV4
	if err := strictjson.Decode(wire, &documents, strictjson.DefaultLimits()); err != nil {
		return nil, err
	}
	packages := make([]packageIdentityV2, len(documents))
	for index, document := range documents {
		packages[index] = document.packageIdentityV2
		packages[index].Module = document.Module.identityV2()
	}
	return packages, nil
}

// go list emits a stream of objects. Frame it as one array without decoding
// any values. The shared decoder then checks the complete input, including
// duplicate keys, unknown fields and trailing data. Only JSON whitespace is
// accepted between objects; quoted braces do not terminate an object.
func cliPlanStreamArrayV4(raw []byte) ([]byte, error) {
	if len(raw) > strictjson.DefaultLimits().MaxInputBytes {
		return nil, fmt.Errorf("strict JSON input limit exceeded")
	}
	wire := make([]byte, 1, len(raw)+2)
	wire[0] = '['
	depth, count := 0, 0
	quoted, escaped := false, false
	for _, current := range raw {
		if depth == 0 && current != ' ' && current != '\t' &&
			current != '\r' && current != '\n' {
			if current != '{' {
				return nil, fmt.Errorf("CLI graph contains non-object trailing data")
			}
			count++
			if count > 4096 {
				return nil, fmt.Errorf("CLI graph has too many packages")
			}
			if count > 1 {
				wire = append(wire, ',')
			}
		}
		wire = append(wire, current)
		if quoted {
			if escaped {
				escaped = false
			} else if current == '\\' {
				escaped = true
			} else if current == '"' {
				quoted = false
			}
			continue
		}
		switch current {
		case '"':
			quoted = true
		case '{':
			depth++
		case '}':
			depth--
		}
	}
	if depth != 0 || quoted {
		return nil, fmt.Errorf("CLI graph contains a truncated object")
	}
	return append(wire, ']'), nil
}
