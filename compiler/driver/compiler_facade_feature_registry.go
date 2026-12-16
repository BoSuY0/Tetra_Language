package driver

import (
	_ "embed"
	"strings"

	"tetra_language/compiler/driver/entryledger"
	"tetra_language/internal/strictjson"
)

// The bootstrap and the self-hosted CLI read the same versioned catalog.
// Long prose fields are split into fragments without changing whitespace.
//
//go:embed feature_catalog.json
var featureCatalog []byte

// FeatureRegistry returns a fresh copy of the release-truth metadata.
// Do not promote a feature until its release gates have passed.
func FeatureRegistry() []FeatureInfo {
	entryledger.Unrecordable("FeatureRegistry", "entry replay is not implemented")
	var entries []struct {
		FeatureInfo
		Scope     []string `json:"scope"`
		Stability []string `json:"stability"`
	}
	if err := strictjson.Decode(featureCatalog, &entries, strictjson.DefaultLimits()); err != nil {
		panic(err)
	}
	out := make([]FeatureInfo, len(entries))
	for i, entry := range entries {
		out[i] = entry.FeatureInfo
		out[i].Scope = strings.Join(entry.Scope, "")
		out[i].Stability = strings.Join(entry.Stability, "")
	}
	return out
}
