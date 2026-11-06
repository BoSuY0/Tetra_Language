package runtimeobjecttrustgen

import (
	"encoding/json"
	"fmt"

	"tetra_language/internal/strictjson"
)

// Keep the existing module facts. These additional fields are the public
// Go 1.26.5 cmd/go/internal/modinfo.ModulePublic metadata, not source identities.
type standaloneStaticModuleDocumentV4 struct {
	goListModuleV2
	Query      json.RawMessage `json:"Query"`
	Versions   json.RawMessage `json:"Versions"`
	Time       json.RawMessage `json:"Time"`
	Update     json.RawMessage `json:"Update"`
	Indirect   json.RawMessage `json:"Indirect"`
	GoVersion  json.RawMessage `json:"GoVersion"`
	Retracted  json.RawMessage `json:"Retracted"`
	Deprecated json.RawMessage `json:"Deprecated"`
	Sum        json.RawMessage `json:"Sum"`
	GoModSum   json.RawMessage `json:"GoModSum"`
	Origin     json.RawMessage `json:"Origin"`
	Reuse      json.RawMessage `json:"Reuse"`
}

// Close the pinned PackagePublic schema without adding unused metadata to
// goListPackageV2. Module facts retain the existing replacement/error guards.
type standaloneStaticPackageDocumentV4 struct {
	goListPackageV2
	Module             *standaloneStaticModuleDocumentV4 `json:"Module"`
	ImportPath         json.RawMessage                   `json:"ImportPath"`
	ImportComment      json.RawMessage                   `json:"ImportComment"`
	Name               json.RawMessage                   `json:"Name"`
	Doc                json.RawMessage                   `json:"Doc"`
	Target             json.RawMessage                   `json:"Target"`
	Shlib              json.RawMessage                   `json:"Shlib"`
	Root               json.RawMessage                   `json:"Root"`
	ConflictDir        json.RawMessage                   `json:"ConflictDir"`
	ForTest            json.RawMessage                   `json:"ForTest"`
	Export             json.RawMessage                   `json:"Export"`
	BuildID            json.RawMessage                   `json:"BuildID"`
	Match              json.RawMessage                   `json:"Match"`
	DepOnly            json.RawMessage                   `json:"DepOnly"`
	BinaryOnly         json.RawMessage                   `json:"BinaryOnly"`
	DefaultGODEBUG     json.RawMessage                   `json:"DefaultGODEBUG"`
	Stale              json.RawMessage                   `json:"Stale"`
	StaleReason        json.RawMessage                   `json:"StaleReason"`
	CompiledGoFiles    json.RawMessage                   `json:"CompiledGoFiles"`
	IgnoredGoFiles     json.RawMessage                   `json:"IgnoredGoFiles"`
	InvalidGoFiles     json.RawMessage                   `json:"InvalidGoFiles"`
	IgnoredOtherFiles  json.RawMessage                   `json:"IgnoredOtherFiles"`
	EmbedPatterns      json.RawMessage                   `json:"EmbedPatterns"`
	CgoCFLAGS          json.RawMessage                   `json:"CgoCFLAGS"`
	CgoCPPFLAGS        json.RawMessage                   `json:"CgoCPPFLAGS"`
	CgoCXXFLAGS        json.RawMessage                   `json:"CgoCXXFLAGS"`
	CgoFFLAGS          json.RawMessage                   `json:"CgoFFLAGS"`
	CgoLDFLAGS         json.RawMessage                   `json:"CgoLDFLAGS"`
	CgoPkgConfig       json.RawMessage                   `json:"CgoPkgConfig"`
	Imports            json.RawMessage                   `json:"Imports"`
	ImportMap          json.RawMessage                   `json:"ImportMap"`
	Deps               json.RawMessage                   `json:"Deps"`
	TestGoFiles        json.RawMessage                   `json:"TestGoFiles"`
	TestImports        json.RawMessage                   `json:"TestImports"`
	TestEmbedPatterns  json.RawMessage                   `json:"TestEmbedPatterns"`
	TestEmbedFiles     json.RawMessage                   `json:"TestEmbedFiles"`
	XTestGoFiles       json.RawMessage                   `json:"XTestGoFiles"`
	XTestImports       json.RawMessage                   `json:"XTestImports"`
	XTestEmbedPatterns json.RawMessage                   `json:"XTestEmbedPatterns"`
	XTestEmbedFiles    json.RawMessage                   `json:"XTestEmbedFiles"`
}

func decodeStandaloneStaticModuleDocumentsV4(raw []byte) ([]goListModuleV2, error) {
	wire, err := standaloneStaticStreamArrayV4(raw, 512)
	if err != nil {
		return nil, err
	}
	var documents []standaloneStaticModuleDocumentV4
	if err := strictjson.Decode(wire, &documents, strictjson.DefaultLimits()); err != nil {
		return nil, err
	}
	modules := make([]goListModuleV2, len(documents))
	for index, document := range documents {
		modules[index] = document.goListModuleV2
	}
	return modules, nil
}

func decodeStandaloneStaticPackageDocumentsV4(raw []byte) ([]goListPackageV2, error) {
	wire, err := standaloneStaticStreamArrayV4(raw, 4096)
	if err != nil {
		return nil, err
	}
	var documents []standaloneStaticPackageDocumentV4
	if err := strictjson.Decode(wire, &documents, strictjson.DefaultLimits()); err != nil {
		return nil, err
	}
	packages := make([]goListPackageV2, len(documents))
	for index, document := range documents {
		packages[index] = document.goListPackageV2
		if document.Module != nil {
			module := document.Module.goListModuleV2
			packages[index].Module = &module
		}
	}
	return packages, nil
}

func decodeRTMProjectionAuditSchemaV4(raw []byte) (string, error) {
	var schema string
	err := strictjson.Decode(raw, &schema, strictjson.DefaultLimits())
	return schema, err
}

// Frame the compiler-owned object stream without decoding values. This uses
// the same quoted-brace/escape rules as the host V4 ingress. The shared strict
// decoder checks the resulting complete document, including nested raw fields.
func standaloneStaticStreamArrayV4(raw []byte, maximum int) ([]byte, error) {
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
				return nil, fmt.Errorf("standalone static V2: non-object stream data")
			}
			count++
			if count > maximum {
				return nil, fmt.Errorf("standalone static V2: object stream count exceeded")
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
		return nil, fmt.Errorf("standalone static V2: truncated object stream")
	}
	return append(wire, ']'), nil
}
