// Package nativebootstrapverify implements the source-disjoint V13 two-site verifier.
package nativebootstrapverify

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"sort"
	"strconv"
	"strings"
	"syscall"

	contract "tetra_language/tools/internal/nativebootstrapcontract"
	"tetra_language/tools/internal/v1roadmapexec/canonical"
)

const (
	decisionID              = "TD-010F-A8-PRODUCT-CAPSULE-V14"
	v16DecisionID           = "TD-010F-A8-PRODUCT-CAPSULE-V16"
	v18DecisionID           = "TD-010F-A8-PRODUCT-CAPSULE-V18"
	v20DecisionID           = "TD-010F-A8-PRODUCT-CAPSULE-V20"
	v21DecisionID           = "TD-010F-A8-PRODUCT-CAPSULE-V21"
	v22DecisionID           = "TD-010F-A8-PRODUCT-CAPSULE-V22"
	v23DecisionID           = "TD-010F-A8-PRODUCT-CAPSULE-V23"
	v24DecisionID           = "TD-010F-A8-PRODUCT-CAPSULE-V24"
	v25DecisionID           = "TD-010F-A8-PRODUCT-CAPSULE-V25"
	v26DecisionID           = "TD-010F-A8-PRODUCT-CAPSULE-V26"
	v27DecisionID           = "TD-010F-A8-PRODUCT-CAPSULE-V27"
	v28DecisionID           = "TD-010F-A8-PRODUCT-CAPSULE-V28"
	v29DecisionID           = "TD-010F-A8-PRODUCT-CAPSULE-V29"
	v30DecisionID           = "TD-010F-A8-PRODUCT-CAPSULE-V30"
	v31DecisionID           = "TD-010F-A8-PRODUCT-CAPSULE-V31"
	v32DecisionID           = "TD-010F-A8-PRODUCT-CAPSULE-V32"
	v33DecisionID           = "TD-010F-A8-PRODUCT-CAPSULE-V33"
	v34DecisionID           = "TD-010F-A8-PRODUCT-CAPSULE-V34"
	v35DecisionID           = "TD-010F-A8-PRODUCT-CAPSULE-V35"
	v36DecisionID           = "TD-010F-A8-PRODUCT-CAPSULE-V36"
	v37DecisionID           = "TD-010F-A8-PRODUCT-CAPSULE-V37"
	v38DecisionID           = "TD-010F-A8-PRODUCT-CAPSULE-V38"
	v39DecisionID           = "TD-010F-A8-PRODUCT-CAPSULE-V39"
	v40DecisionID           = "TD-010F-A8-PRODUCT-CAPSULE-V40"
	v41DecisionID           = "TD-010F-A8-PRODUCT-CAPSULE-V41"
	v42DecisionID           = "TD-010F-A8-PRODUCT-CAPSULE-V42"
	v43DecisionID           = "TD-010F-A8-PRODUCT-CAPSULE-V43"
	v44DecisionID           = "TD-010F-A8-PRODUCT-CAPSULE-V44"
	v45DecisionID           = "TD-010F-A8-PRODUCT-CAPSULE-V45"
	v46DecisionID           = "TD-010F-A8-PRODUCT-CAPSULE-V46"
	v47DecisionID           = "TD-010F-A8-PRODUCT-CAPSULE-V47"
	v48DecisionID           = "TD-010F-A8-PRODUCT-CAPSULE-V48"
	v49DecisionID           = "TD-010F-A8-PRODUCT-CAPSULE-V49"
	v50DecisionID           = "TD-010F-A8-PRODUCT-CAPSULE-V50"
	v51DecisionID           = "TD-010F-A8-PRODUCT-CAPSULE-V51"
	v52DecisionID           = "TD-010F-A8-PRODUCT-CAPSULE-V52"
	v53DecisionID           = "TD-010F-A8-PRODUCT-CAPSULE-V53"
	v54DecisionID           = "TD-010F-A8-PRODUCT-CAPSULE-V54"
	v55DecisionID           = "TD-010F-A8-PRODUCT-CAPSULE-V55"
	v56DecisionID           = "TD-010F-A8-PRODUCT-CAPSULE-V56"
	v57DecisionID           = "TD-010F-A8-PRODUCT-CAPSULE-V57"
	v58DecisionID           = "TD-010F-A8-PRODUCT-CAPSULE-V58"
	v59DecisionID           = "TD-010F-A8-PRODUCT-CAPSULE-V59"
	v60DecisionID           = "TD-010F-A8-PRODUCT-CAPSULE-V60"
	v61DecisionID           = "TD-010F-A8-PRODUCT-CAPSULE-V61"
	activeDecisionID        = "TD-010F-A8-PRODUCT-CAPSULE-V62"
	dynamicPEP740MaxBytes   = uint64(16 << 20)
	markupSafePEP740CoreSHA = "9a5673890f36887ec0f26e7d3875fcdd7f53e96519ab1f0f9556cd7d3f8e911b"
	packagingPEP740CoreSHA  = "bba2287b34d7d9b4f5adce5bb0d8179d53a0d50d9abf17f57f76d82e1eede212"
	maxContractBytes        = 256 << 20
)

type Inputs struct {
	IntelReceipt []byte
	AMDReceipt   []byte
	Recipe       []byte
	IntelCASFD   int
	AMDCASFD     int
}

type Outputs struct {
	SourceLock           []byte
	AuthenticationMatrix []byte
	TrustedRoot          []byte
	Receipt              []byte
}

type receiptModel struct {
	value        map[string]any
	canonical    []byte
	receiptID    string
	site         string
	recipe       map[string]any
	candidate    map[string]any
	candidateRaw []byte
	sourceRows   []any
	transport    []any
	digestSet    map[string]any
	casBinding   map[string]any
	responseID   string
}

type recipeAuthority struct {
	decisionID, planDecisionID                  string
	recipeDomain, registryDomain, verifierRowID string
	executableVersion                           uint8
	active                                      bool
}

func Verify(inputs Inputs) (Outputs, error) {
	return verify(inputs, false)
}

func VerifyActive(inputs Inputs) (Outputs, error) {
	return verify(inputs, true)
}

func verify(inputs Inputs, requireActive bool) (Outputs, error) {
	if inputs.IntelCASFD < 0 || inputs.AMDCASFD < 0 {
		return Outputs{}, classified("CAPTURE_CAS_MISMATCH", errors.New("CAS descriptor absent"))
	}
	recipe, recipeRaw, authority, err := validateRecipe(inputs.Recipe)
	if err != nil {
		return Outputs{}, err
	}
	if requireActive && !authority.active {
		return Outputs{}, classified(
			"NATIVE_SCHEMA_MISMATCH",
			errors.New("active V62 recipe successor required"),
		)
	}
	intel, err := validateReceipt(
		inputs.IntelReceipt, "HOST_I", recipe, recipeRaw, authority,
	)
	if err != nil {
		return Outputs{}, err
	}
	amd, err := validateReceipt(
		inputs.AMDReceipt, "HOST_A", recipe, recipeRaw, authority,
	)
	if err != nil {
		return Outputs{}, err
	}
	if intel.receiptID == amd.receiptID || intel.responseID == amd.responseID ||
		stringValue(intel.casBinding, "object_id") == stringValue(amd.casBinding, "object_id") ||
		bytes.Equal(mustCanonical(intel.transport), mustCanonical(amd.transport)) {
		return Outputs{}, classified("CAPTURE_TRANSPORT_NOT_DISJOINT", errors.New("site transport identities alias"))
	}
	if !bytes.Equal(intel.candidateRaw, amd.candidateRaw) {
		return Outputs{}, classified("CAPTURE_PLAN_EXPANSION_MISMATCH", errors.New("site candidates disagree"))
	}
	intelDigestEvidence, err := verifyCAS(inputs.IntelCASFD, intel)
	if err != nil {
		return Outputs{}, err
	}
	amdDigestEvidence, err := verifyCAS(inputs.AMDCASFD, amd)
	if err != nil {
		return Outputs{}, err
	}
	if !bytes.Equal(intelDigestEvidence, amdDigestEvidence) {
		return Outputs{}, classified("CAPTURE_PLAN_EXPANSION_MISMATCH", errors.New("site digest evidence disagrees"))
	}
	if err := replayCandidateExpansion(inputs.IntelCASFD, recipe, intel.candidate); err != nil {
		return Outputs{}, classified("CAPTURE_PLAN_EXPANSION_MISMATCH", fmt.Errorf("Intel plan replay: %w", err))
	}
	if err := replayCandidateExpansion(inputs.AMDCASFD, recipe, amd.candidate); err != nil {
		return Outputs{}, classified("CAPTURE_PLAN_EXPANSION_MISMATCH", fmt.Errorf("AMD plan replay: %w", err))
	}
	lock, rows, err := authenticateCandidate(intel.candidate)
	if err != nil {
		return Outputs{}, err
	}
	matrix := buildAuthenticationMatrix(rows)
	trustedRoot, err := buildTrustedRoot(rows, authority.decisionID)
	if err != nil {
		return Outputs{}, err
	}
	lockRaw := mustCanonical(lock)
	matrixRaw := mustCanonical(matrix)
	rootRaw := mustCanonical(trustedRoot)
	receipt := map[string]any{
		"schema":                       "tetra.release.native-bootstrap-capture-verification-receipt.v1",
		"decision_id":                  authority.decisionID,
		"result":                       "PASS",
		"intel_receipt_id":             intel.receiptID,
		"amd_receipt_id":               amd.receiptID,
		"recipe_id":                    stringValue(recipe, "recipe_id"),
		"source_lock_id":               stringValue(lock, "lock_id"),
		"source_lock_sha256":           digestBytes(lockRaw),
		"authentication_matrix_sha256": digestBytes(matrixRaw),
		"trusted_root_sha256":          digestBytes(rootRaw),
		"source_row_count":             len(rows),
		"nonclaims":                    []any{"NO_COMPILER_BUILD", "NO_EXTERNAL_PUBLICATION", "NO_HOST_QUALIFICATION", "NO_PRODUCT_QUALIFICATION"},
	}
	receipt["receipt_id"] = objectID("tetra.release.native-bootstrap-capture-verification-receipt.v1", receipt, "receipt_id")
	return Outputs{
		SourceLock: lockRaw, AuthenticationMatrix: matrixRaw,
		TrustedRoot: rootRaw, Receipt: mustCanonical(receipt),
	}, nil
}

func validateRecipe(
	raw []byte,
) (map[string]any, []byte, recipeAuthority, error) {
	value, canonicalRaw, err := decodeCanonicalObject(raw)
	if err != nil {
		return nil, nil, recipeAuthority{}, classified("NATIVE_SCHEMA_MISMATCH", err)
	}
	if err := requireKeys(value, strings.Fields("schema decision_id generation command_registry acquisition_plan patch_set deterministic_environment phase_c phase_p rust_chain go_chain command_row_count command_rows test_row_count test_rows lane_row_count lane_rows limits nonclaims recipe_id")); err != nil {
		return nil, nil, recipeAuthority{}, classified("NATIVE_SCHEMA_MISMATCH", err)
	}
	var authority recipeAuthority
	switch stringValue(value, "schema") {
	case "https://tetra-lang.org/schemas/release/native-bootstrap-recipe.v48.schema.json":
		authority = recipeAuthority{
			decisionID: activeDecisionID, planDecisionID: activeDecisionID,
			recipeDomain:      "tetra.release.native-bootstrap-recipe.v48",
			registryDomain:    "tetra.release.native-command-source-registry.v47",
			verifierRowID:     "3dc7230fada60b576d0f33ccddf8467236d03f280dbed2841fa78869cb43d7c8",
			executableVersion: 48, active: true,
		}
	case "https://tetra-lang.org/schemas/release/native-bootstrap-recipe.v47.schema.json":
		authority = recipeAuthority{
			decisionID: v61DecisionID, planDecisionID: v61DecisionID,
			recipeDomain:      "tetra.release.native-bootstrap-recipe.v47",
			registryDomain:    "tetra.release.native-command-source-registry.v46",
			verifierRowID:     "8169de688e21bf1ceffca8a890ca391f50059cf3a6f8b716e8056c6178175074",
			executableVersion: 47,
		}
	case "https://tetra-lang.org/schemas/release/native-bootstrap-recipe.v46.schema.json":
		authority = recipeAuthority{
			decisionID: v60DecisionID, planDecisionID: v60DecisionID,
			recipeDomain:      "tetra.release.native-bootstrap-recipe.v46",
			registryDomain:    "tetra.release.native-command-source-registry.v45",
			verifierRowID:     "b6db6c6a60edad6f369f01d4d7c449148b2385f8ab5c7281b7e518189c666f11",
			executableVersion: 46,
		}
	case "https://tetra-lang.org/schemas/release/native-bootstrap-recipe.v45.schema.json":
		authority = recipeAuthority{
			decisionID: v59DecisionID, planDecisionID: v59DecisionID,
			recipeDomain:      "tetra.release.native-bootstrap-recipe.v45",
			registryDomain:    "tetra.release.native-command-source-registry.v44",
			verifierRowID:     "15668bd336cf5f77a804e15176d687ebb75ba9ace37b20e1c13c0515ffcd9d26",
			executableVersion: 45,
		}
	case "https://tetra-lang.org/schemas/release/native-bootstrap-recipe.v44.schema.json":
		authority = recipeAuthority{
			decisionID: v58DecisionID, planDecisionID: v58DecisionID,
			recipeDomain:      "tetra.release.native-bootstrap-recipe.v44",
			registryDomain:    "tetra.release.native-command-source-registry.v43",
			verifierRowID:     "3c9f7722738c105cf8a9514dfec0b7f46a6ef4b1cacb61c3c90cfdab07bf95fa",
			executableVersion: 44,
		}
	case "https://tetra-lang.org/schemas/release/native-bootstrap-recipe.v43.schema.json":
		authority = recipeAuthority{
			decisionID: v57DecisionID, planDecisionID: v57DecisionID,
			recipeDomain:      "tetra.release.native-bootstrap-recipe.v43",
			registryDomain:    "tetra.release.native-command-source-registry.v42",
			verifierRowID:     "b85a73b85cb4fb96aa212c81a72a53a3c537a67d40393b6d038c24dbc1e1fc95",
			executableVersion: 43,
		}
	case "https://tetra-lang.org/schemas/release/native-bootstrap-recipe.v42.schema.json":
		authority = recipeAuthority{
			decisionID: v56DecisionID, planDecisionID: v56DecisionID,
			recipeDomain:      "tetra.release.native-bootstrap-recipe.v42",
			registryDomain:    "tetra.release.native-command-source-registry.v41",
			verifierRowID:     "5f78a32e75d859c57aab9f77d53d21c8ce9a1ffdfa6633f2947e4fdd00f4490d",
			executableVersion: 42,
		}
	case "https://tetra-lang.org/schemas/release/native-bootstrap-recipe.v41.schema.json":
		authority = recipeAuthority{
			decisionID: v55DecisionID, planDecisionID: v55DecisionID,
			recipeDomain:      "tetra.release.native-bootstrap-recipe.v41",
			registryDomain:    "tetra.release.native-command-source-registry.v40",
			verifierRowID:     "c7c00a6acefaf0f1422debf43598b5292705cecc93c49a8aeacd5c2225e0d54c",
			executableVersion: 41,
		}
	case "https://tetra-lang.org/schemas/release/native-bootstrap-recipe.v40.schema.json":
		authority = recipeAuthority{
			decisionID: v54DecisionID, planDecisionID: v54DecisionID,
			recipeDomain:      "tetra.release.native-bootstrap-recipe.v40",
			registryDomain:    "tetra.release.native-command-source-registry.v39",
			verifierRowID:     "da302ad791c15e6186a019596ac64c4a833867aaaeaf50d0665ca28088eeb7be",
			executableVersion: 40,
		}
	case "https://tetra-lang.org/schemas/release/native-bootstrap-recipe.v39.schema.json":
		authority = recipeAuthority{
			decisionID: v53DecisionID, planDecisionID: v53DecisionID,
			recipeDomain:      "tetra.release.native-bootstrap-recipe.v39",
			registryDomain:    "tetra.release.native-command-source-registry.v38",
			verifierRowID:     "0e5cba6f59b9d9681e607bdc721950f8a5e7759e553e94bfbbe927e47ec34fa2",
			executableVersion: 39,
		}
	case "https://tetra-lang.org/schemas/release/native-bootstrap-recipe.v38.schema.json":
		authority = recipeAuthority{
			decisionID: v52DecisionID, planDecisionID: v52DecisionID,
			recipeDomain:      "tetra.release.native-bootstrap-recipe.v38",
			registryDomain:    "tetra.release.native-command-source-registry.v37",
			verifierRowID:     "d6d4e8e5b7e42e4324da1dbd0e1eae8d971bcbac3a0a7e93d2ff5eea48fb05f5",
			executableVersion: 38,
		}
	case "https://tetra-lang.org/schemas/release/native-bootstrap-recipe.v37.schema.json":
		authority = recipeAuthority{
			decisionID: v51DecisionID, planDecisionID: v51DecisionID,
			recipeDomain:      "tetra.release.native-bootstrap-recipe.v37",
			registryDomain:    "tetra.release.native-command-source-registry.v36",
			verifierRowID:     "0553b69c65d9c3189d385697c444d91a980c9b90d79bc5b870aeb6ed2d62ff6d",
			executableVersion: 37,
		}
	case "https://tetra-lang.org/schemas/release/native-bootstrap-recipe.v36.schema.json":
		authority = recipeAuthority{
			decisionID: v50DecisionID, planDecisionID: v50DecisionID,
			recipeDomain:      "tetra.release.native-bootstrap-recipe.v36",
			registryDomain:    "tetra.release.native-command-source-registry.v35",
			verifierRowID:     "45b8e00b813ced15f4baf912f774e172ce4783aabd0d23e99117ea83f1480760",
			executableVersion: 36,
		}
	case "https://tetra-lang.org/schemas/release/native-bootstrap-recipe.v35.schema.json":
		authority = recipeAuthority{
			decisionID: v49DecisionID, planDecisionID: v49DecisionID,
			recipeDomain:      "tetra.release.native-bootstrap-recipe.v35",
			registryDomain:    "tetra.release.native-command-source-registry.v34",
			verifierRowID:     "c643e85455ff20de29e710e1c173f5f0096e68aac910121da8e43a35ac965f31",
			executableVersion: 35,
		}
	case "https://tetra-lang.org/schemas/release/native-bootstrap-recipe.v34.schema.json":
		authority = recipeAuthority{
			decisionID: v48DecisionID, planDecisionID: v48DecisionID,
			recipeDomain:      "tetra.release.native-bootstrap-recipe.v34",
			registryDomain:    "tetra.release.native-command-source-registry.v33",
			verifierRowID:     "512d682029656065f3c7cab7ee7081355ea8afe372752d308e3cfa853cdd9994",
			executableVersion: 34,
		}
	case "https://tetra-lang.org/schemas/release/native-bootstrap-recipe.v33.schema.json":
		authority = recipeAuthority{
			decisionID: v47DecisionID, planDecisionID: v47DecisionID,
			recipeDomain:      "tetra.release.native-bootstrap-recipe.v33",
			registryDomain:    "tetra.release.native-command-source-registry.v32",
			verifierRowID:     "96b0705d36a016f0a5d1a1114fa71a65d620ef0b09fcbfd39048fa54aba2ff6f",
			executableVersion: 33,
		}
	case "https://tetra-lang.org/schemas/release/native-bootstrap-recipe.v32.schema.json":
		authority = recipeAuthority{
			decisionID: v46DecisionID, planDecisionID: v46DecisionID,
			recipeDomain:      "tetra.release.native-bootstrap-recipe.v32",
			registryDomain:    "tetra.release.native-command-source-registry.v31",
			verifierRowID:     "ebbf088e725882d7f5dc423a48f97fdf598c64ef7977b427ad2804cb9da1972a",
			executableVersion: 32,
		}
	case "https://tetra-lang.org/schemas/release/native-bootstrap-recipe.v31.schema.json":
		authority = recipeAuthority{
			decisionID: v45DecisionID, planDecisionID: v45DecisionID,
			recipeDomain:      "tetra.release.native-bootstrap-recipe.v31",
			registryDomain:    "tetra.release.native-command-source-registry.v30",
			verifierRowID:     "f778fa82d6a389b5ed736a98e9a39ddeca70e2d7c015d014dbe86224560752e7",
			executableVersion: 31,
		}
	case "https://tetra-lang.org/schemas/release/native-bootstrap-recipe.v30.schema.json":
		authority = recipeAuthority{
			decisionID: v44DecisionID, planDecisionID: v44DecisionID,
			recipeDomain:      "tetra.release.native-bootstrap-recipe.v30",
			registryDomain:    "tetra.release.native-command-source-registry.v29",
			verifierRowID:     "fa4c6ec4ed51669a0a81f5be724b4133a472272cc7a18aaed02d8b59b95e8dfa",
			executableVersion: 30,
		}
	case "https://tetra-lang.org/schemas/release/native-bootstrap-recipe.v29.schema.json":
		authority = recipeAuthority{
			decisionID: v43DecisionID, planDecisionID: v43DecisionID,
			recipeDomain:      "tetra.release.native-bootstrap-recipe.v29",
			registryDomain:    "tetra.release.native-command-source-registry.v28",
			verifierRowID:     "5c91d99b69a3ba8a8c0d4d898c4f244ab4c4657bb7a482453a254762901ee9cb",
			executableVersion: 29,
		}
	case "https://tetra-lang.org/schemas/release/native-bootstrap-recipe.v28.schema.json":
		authority = recipeAuthority{
			decisionID: v42DecisionID, planDecisionID: v42DecisionID,
			recipeDomain:      "tetra.release.native-bootstrap-recipe.v28",
			registryDomain:    "tetra.release.native-command-source-registry.v27",
			verifierRowID:     "914a7b392658a400ad1a49e435b9fecdf61582f6a608bf2aa0118d282a48eb67",
			executableVersion: 28,
		}
	case "https://tetra-lang.org/schemas/release/native-bootstrap-recipe.v27.schema.json":
		authority = recipeAuthority{
			decisionID: v41DecisionID, planDecisionID: v41DecisionID,
			recipeDomain:      "tetra.release.native-bootstrap-recipe.v27",
			registryDomain:    "tetra.release.native-command-source-registry.v26",
			verifierRowID:     "f2a2d82e3b52537cd38d4975d67ddf254845b2fd8ca15722f38ec37fe5d875b7",
			executableVersion: 27,
		}
	case "https://tetra-lang.org/schemas/release/native-bootstrap-recipe.v26.schema.json":
		authority = recipeAuthority{
			decisionID: v40DecisionID, planDecisionID: v40DecisionID,
			recipeDomain:      "tetra.release.native-bootstrap-recipe.v26",
			registryDomain:    "tetra.release.native-command-source-registry.v25",
			verifierRowID:     "07543f6e34521ff05269b9e6eafe005afa373a7114013cadbc1c5664c3456c0e",
			executableVersion: 26,
		}
	case "https://tetra-lang.org/schemas/release/native-bootstrap-recipe.v25.schema.json":
		authority = recipeAuthority{
			decisionID: v39DecisionID, planDecisionID: v39DecisionID,
			recipeDomain:      "tetra.release.native-bootstrap-recipe.v25",
			registryDomain:    "tetra.release.native-command-source-registry.v24",
			verifierRowID:     "f4eaa52fa16af50ef6a9e5e8394ce3de5c4b9a4d4e3200be3bd14eff26167854",
			executableVersion: 25,
		}
	case "https://tetra-lang.org/schemas/release/native-bootstrap-recipe.v24.schema.json":
		authority = recipeAuthority{
			decisionID: v38DecisionID, planDecisionID: v38DecisionID,
			recipeDomain:      "tetra.release.native-bootstrap-recipe.v24",
			registryDomain:    "tetra.release.native-command-source-registry.v23",
			verifierRowID:     "825fb01059f070c6486b849d1e07ff1f0192728caa2953983aa44a2f87ed0fa3",
			executableVersion: 24,
		}
	case "https://tetra-lang.org/schemas/release/native-bootstrap-recipe.v23.schema.json":
		authority = recipeAuthority{
			decisionID: v37DecisionID, planDecisionID: v37DecisionID,
			recipeDomain:      "tetra.release.native-bootstrap-recipe.v23",
			registryDomain:    "tetra.release.native-command-source-registry.v22",
			verifierRowID:     "92d590f101f538b10dca324ab1dedeb676ced0dc9d8aff0c6915e0908c2565ee",
			executableVersion: 23,
		}
	case "https://tetra-lang.org/schemas/release/native-bootstrap-recipe.v22.schema.json":
		authority = recipeAuthority{
			decisionID: v36DecisionID, planDecisionID: v36DecisionID,
			recipeDomain:      "tetra.release.native-bootstrap-recipe.v22",
			registryDomain:    "tetra.release.native-command-source-registry.v21",
			verifierRowID:     "6abe9911bd008bee82ac452d1db4b81f4128810e98ef5d71a26dc097e1d60d20",
			executableVersion: 22,
		}
	case "https://tetra-lang.org/schemas/release/native-bootstrap-recipe.v21.schema.json":
		authority = recipeAuthority{
			decisionID: v35DecisionID, planDecisionID: v35DecisionID,
			recipeDomain:      "tetra.release.native-bootstrap-recipe.v21",
			registryDomain:    "tetra.release.native-command-source-registry.v20",
			verifierRowID:     "c82e5e877908221eb02cc7d451289b9556e9b5a0cbc0701932c4dbb0c0ebaaed",
			executableVersion: 21,
		}
	case "https://tetra-lang.org/schemas/release/native-bootstrap-recipe.v20.schema.json":
		authority = recipeAuthority{
			decisionID: v34DecisionID, planDecisionID: v34DecisionID,
			recipeDomain:      "tetra.release.native-bootstrap-recipe.v20",
			registryDomain:    "tetra.release.native-command-source-registry.v19",
			verifierRowID:     "0662ac3755379029d0a115097365ce10b80ccd1ab892491d3f6721bd08427f19",
			executableVersion: 20,
		}
	case "https://tetra-lang.org/schemas/release/native-bootstrap-recipe.v19.schema.json":
		authority = recipeAuthority{
			decisionID: v33DecisionID, planDecisionID: v33DecisionID,
			recipeDomain:      "tetra.release.native-bootstrap-recipe.v19",
			registryDomain:    "tetra.release.native-command-source-registry.v18",
			verifierRowID:     "0c472cb687118af08403c76289269d286ed5d74f2cc5519d5eeb4914997e6902",
			executableVersion: 19,
		}
	case "https://tetra-lang.org/schemas/release/native-bootstrap-recipe.v18.schema.json":
		authority = recipeAuthority{
			decisionID: v32DecisionID, planDecisionID: v32DecisionID,
			recipeDomain:      "tetra.release.native-bootstrap-recipe.v18",
			registryDomain:    "tetra.release.native-command-source-registry.v17",
			verifierRowID:     "63287cee062368ca78659d1a2385ff24f0bd1a872a9efe4713a20435109673e0",
			executableVersion: 18,
		}
	case "https://tetra-lang.org/schemas/release/native-bootstrap-recipe.v17.schema.json":
		authority = recipeAuthority{
			decisionID: v31DecisionID, planDecisionID: v31DecisionID,
			recipeDomain:      "tetra.release.native-bootstrap-recipe.v17",
			registryDomain:    "tetra.release.native-command-source-registry.v16",
			verifierRowID:     "d4d4e91a9840b8690f3e89fc813c185286ffc6e05102045f58ffa1be86186808",
			executableVersion: 17,
		}
	case "https://tetra-lang.org/schemas/release/native-bootstrap-recipe.v16.schema.json":
		authority = recipeAuthority{
			decisionID: v30DecisionID, planDecisionID: v30DecisionID,
			recipeDomain:      "tetra.release.native-bootstrap-recipe.v16",
			registryDomain:    "tetra.release.native-command-source-registry.v15",
			verifierRowID:     "517764b49149d38d305069b79f7796d5f5c81e5c7f1dc5fafb980f2c447dc9a1",
			executableVersion: 16,
		}
	case "https://tetra-lang.org/schemas/release/native-bootstrap-recipe.v15.schema.json":
		authority = recipeAuthority{
			decisionID: v29DecisionID, planDecisionID: v29DecisionID,
			recipeDomain:      "tetra.release.native-bootstrap-recipe.v15",
			registryDomain:    "tetra.release.native-command-source-registry.v14",
			verifierRowID:     "08ff0fe59d769055757c2bf3d412c5924ef3a8a825f18b6424bc84c352a6e037",
			executableVersion: 15,
		}
	case "https://tetra-lang.org/schemas/release/native-bootstrap-recipe.v14.schema.json":
		authority = recipeAuthority{
			decisionID: v28DecisionID, planDecisionID: v28DecisionID,
			recipeDomain:      "tetra.release.native-bootstrap-recipe.v14",
			registryDomain:    "tetra.release.native-command-source-registry.v13",
			verifierRowID:     "e578f69a19a81f9b08926aea30e2efb9df669ab2cdeb9d92d51409ca5c163792",
			executableVersion: 14,
		}
	case "https://tetra-lang.org/schemas/release/native-bootstrap-recipe.v13.schema.json":
		authority = recipeAuthority{
			decisionID: v27DecisionID, planDecisionID: v27DecisionID,
			recipeDomain:      "tetra.release.native-bootstrap-recipe.v13",
			registryDomain:    "tetra.release.native-command-source-registry.v12",
			verifierRowID:     "cd1820b7dafa88e8bc30584ff51498a0db03c75935742d36e89b1fc4c6ad9856",
			executableVersion: 13,
		}
	case "https://tetra-lang.org/schemas/release/native-bootstrap-recipe.v12.schema.json":
		authority = recipeAuthority{
			decisionID: v26DecisionID, planDecisionID: v26DecisionID,
			recipeDomain:      "tetra.release.native-bootstrap-recipe.v12",
			registryDomain:    "tetra.release.native-command-source-registry.v11",
			verifierRowID:     "9955414f16d88f081c150cadc490b650eebe11412ec297f9d7613a6b293217f0",
			executableVersion: 12,
		}
	case "https://tetra-lang.org/schemas/release/native-bootstrap-recipe.v11.schema.json":
		authority = recipeAuthority{
			decisionID: v25DecisionID, planDecisionID: v25DecisionID,
			recipeDomain:      "tetra.release.native-bootstrap-recipe.v11",
			registryDomain:    "tetra.release.native-command-source-registry.v10",
			verifierRowID:     "3e1f7268b3f7da17517672e0b6d24416d7fc0837c97397816617c92513b88916",
			executableVersion: 11,
		}
	case "https://tetra-lang.org/schemas/release/native-bootstrap-recipe.v10.schema.json":
		authority = recipeAuthority{
			decisionID: v24DecisionID, planDecisionID: v24DecisionID,
			recipeDomain:      "tetra.release.native-bootstrap-recipe.v10",
			registryDomain:    "tetra.release.native-command-source-registry.v9",
			verifierRowID:     "c67f6a3272f0a1347da59383c6dd5025d02db874c58f0c25c12d7883ececa6dc",
			executableVersion: 10,
		}
	case "https://tetra-lang.org/schemas/release/native-bootstrap-recipe.v9.schema.json":
		authority = recipeAuthority{
			decisionID: v23DecisionID, planDecisionID: v23DecisionID,
			recipeDomain:      "tetra.release.native-bootstrap-recipe.v9",
			registryDomain:    "tetra.release.native-command-source-registry.v8",
			verifierRowID:     "2b219d39b443bc292bbf72241a7da045dcae9c1239ff469d1507d4902c660210",
			executableVersion: 9,
		}
	case "https://tetra-lang.org/schemas/release/native-bootstrap-recipe.v8.schema.json":
		authority = recipeAuthority{
			decisionID: v22DecisionID, planDecisionID: v22DecisionID,
			recipeDomain:      "tetra.release.native-bootstrap-recipe.v8",
			registryDomain:    "tetra.release.native-command-source-registry.v7",
			verifierRowID:     "13ed5125b850a5c7ada816ec50b11769f556299891f81dc5bd712ae3ccce8860",
			executableVersion: 8,
		}
	case "https://tetra-lang.org/schemas/release/native-bootstrap-recipe.v7.schema.json":
		authority = recipeAuthority{
			decisionID: v21DecisionID, planDecisionID: v21DecisionID,
			recipeDomain:      "tetra.release.native-bootstrap-recipe.v7",
			registryDomain:    "tetra.release.native-command-source-registry.v6",
			verifierRowID:     "e60fdd8e73c1d81bd9fd4064721fc3988bbd8d92f1599d383048812283003b7e",
			executableVersion: 7,
		}
	case "https://tetra-lang.org/schemas/release/native-bootstrap-recipe.v6.schema.json":
		authority = recipeAuthority{
			decisionID: v20DecisionID, planDecisionID: v20DecisionID,
			recipeDomain:      "tetra.release.native-bootstrap-recipe.v6",
			registryDomain:    "tetra.release.native-command-source-registry.v5",
			verifierRowID:     "f34d9170bf7956b53a3d47821aae7b54deaca66ecf7bfb3cf8f96b0ce07aa72c",
			executableVersion: 6,
		}
	case "https://tetra-lang.org/schemas/release/native-bootstrap-recipe.v5.schema.json":
		authority = recipeAuthority{
			decisionID: v18DecisionID, planDecisionID: v18DecisionID,
			recipeDomain:      "tetra.release.native-bootstrap-recipe.v5",
			registryDomain:    "tetra.release.native-command-source-registry.v4",
			verifierRowID:     "a264857c44644fc91477a4f786724154e6d499bbce0b52bef8537bb18fa8f5a2",
			executableVersion: 5,
		}
	case "https://tetra-lang.org/schemas/release/native-bootstrap-recipe.v4.schema.json":
		authority = recipeAuthority{
			decisionID: v16DecisionID, planDecisionID: decisionID,
			recipeDomain:      "tetra.release.native-bootstrap-recipe.v4",
			registryDomain:    "tetra.release.native-command-source-registry.v3",
			verifierRowID:     "c2fe88fb9519372493eab7679b8c58e35a421ba8d16da2450ca7e3d149ca6de7",
			executableVersion: 4,
		}
	case "https://tetra-lang.org/schemas/release/native-bootstrap-recipe.v3.schema.json":
		authority = recipeAuthority{
			decisionID: decisionID, planDecisionID: decisionID,
			recipeDomain:   "tetra.release.native-bootstrap-recipe.v3",
			registryDomain: "tetra.release.native-command-source-registry.v1",
		}
	default:
		return nil, nil, recipeAuthority{}, classified(
			"NATIVE_SCHEMA_MISMATCH", errors.New("recipe schema mismatch"),
		)
	}
	if stringValue(value, "decision_id") != authority.decisionID ||
		objectID(authority.recipeDomain, value, "recipe_id") != stringValue(value, "recipe_id") {
		return nil, nil, recipeAuthority{}, classified("NATIVE_SCHEMA_MISMATCH", errors.New("recipe identity mismatch"))
	}
	registry, ok := mapValue(value, "command_registry")
	if !ok || stringValue(registry, "decision_id") != authority.decisionID ||
		objectID(authority.registryDomain, registry, "registry_id") != stringValue(registry, "registry_id") {
		return nil, nil, recipeAuthority{}, classified("NATIVE_SCHEMA_MISMATCH", errors.New("command registry identity mismatch"))
	}
	registryRows, ok := arrayValue(registry, "rows")
	if !ok || integerValue(registry, "row_count") != 15 || len(registryRows) != 15 {
		return nil, nil, recipeAuthority{}, classified("NATIVE_SCHEMA_MISMATCH", errors.New("command registry row closure mismatch"))
	}
	verifierRow, ok := registryRows[14].(map[string]any)
	if !ok || integerValue(verifierRow, "ordinal") != 14 || stringValue(verifierRow, "executable_id") != "verify-native-bootstrap-capture" ||
		objectID("tetra.release.native-command-source-row.v1", verifierRow, "row_id") != stringValue(verifierRow, "row_id") ||
		(authority.verifierRowID != "" && stringValue(verifierRow, "row_id") != authority.verifierRowID) {
		return nil, nil, recipeAuthority{}, classified("NATIVE_SCHEMA_MISMATCH", errors.New("pair verifier registry row mismatch"))
	}
	plan, ok := mapValue(value, "acquisition_plan")
	if !ok {
		return nil, nil, recipeAuthority{}, classified("CAPTURE_PLAN_EXPANSION_MISMATCH", errors.New("acquisition plan absent"))
	}
	if err := validatePlan(plan, authority.planDecisionID); err != nil {
		return nil, nil, recipeAuthority{}, classified("CAPTURE_PLAN_EXPANSION_MISMATCH", fmt.Errorf("acquisition plan invalid: %w", err))
	}
	if authority.executableVersion != 0 {
		var executableErr error
		switch authority.executableVersion {
		case 48:
			executableErr = contract.ValidateExecutableRecipeV48(value, projectedSourceLock(plan))
		case 47:
			executableErr = contract.ValidateExecutableRecipeV47(value, projectedSourceLock(plan))
		case 46:
			executableErr = contract.ValidateExecutableRecipeV46(value, projectedSourceLock(plan))
		case 45:
			executableErr = contract.ValidateExecutableRecipeV45(value, projectedSourceLock(plan))
		case 44:
			executableErr = contract.ValidateExecutableRecipeV44(value, projectedSourceLock(plan))
		case 43:
			executableErr = contract.ValidateExecutableRecipeV43(value, projectedSourceLock(plan))
		case 42:
			executableErr = contract.ValidateExecutableRecipeV42(value, projectedSourceLock(plan))
		case 41:
			executableErr = contract.ValidateExecutableRecipeV41(value, projectedSourceLock(plan))
		case 40:
			executableErr = contract.ValidateExecutableRecipeV40(value, projectedSourceLock(plan))
		case 39:
			executableErr = contract.ValidateExecutableRecipeV39(value, projectedSourceLock(plan))
		case 38:
			executableErr = contract.ValidateExecutableRecipeV38(value, projectedSourceLock(plan))
		case 37:
			executableErr = contract.ValidateExecutableRecipeV37(value, projectedSourceLock(plan))
		case 36:
			executableErr = contract.ValidateExecutableRecipeV36(value, projectedSourceLock(plan))
		case 35:
			executableErr = contract.ValidateExecutableRecipeV35(value, projectedSourceLock(plan))
		case 34:
			executableErr = contract.ValidateExecutableRecipeV34(value, projectedSourceLock(plan))
		case 33:
			executableErr = contract.ValidateExecutableRecipeV33(value, projectedSourceLock(plan))
		case 32:
			executableErr = contract.ValidateExecutableRecipeV32(value, projectedSourceLock(plan))
		case 31:
			executableErr = contract.ValidateExecutableRecipeV31(value, projectedSourceLock(plan))
		case 30:
			executableErr = contract.ValidateExecutableRecipeV30(value, projectedSourceLock(plan))
		case 29:
			executableErr = contract.ValidateExecutableRecipeV29(value, projectedSourceLock(plan))
		case 28:
			executableErr = contract.ValidateExecutableRecipeV28(value, projectedSourceLock(plan))
		case 27:
			executableErr = contract.ValidateExecutableRecipeV27(value, projectedSourceLock(plan))
		case 26:
			executableErr = contract.ValidateExecutableRecipeV26(value, projectedSourceLock(plan))
		case 25:
			executableErr = contract.ValidateExecutableRecipeV25(value, projectedSourceLock(plan))
		case 24:
			executableErr = contract.ValidateExecutableRecipeV24(value, projectedSourceLock(plan))
		case 23:
			executableErr = contract.ValidateExecutableRecipeV23(value, projectedSourceLock(plan))
		case 22:
			executableErr = contract.ValidateExecutableRecipeV22(value, projectedSourceLock(plan))
		case 21:
			executableErr = contract.ValidateExecutableRecipeV21(value, projectedSourceLock(plan))
		case 20:
			executableErr = contract.ValidateExecutableRecipeV20(value, projectedSourceLock(plan))
		case 19:
			executableErr = contract.ValidateExecutableRecipeV19(value, projectedSourceLock(plan))
		case 18:
			executableErr = contract.ValidateExecutableRecipeV18(value, projectedSourceLock(plan))
		case 17:
			executableErr = contract.ValidateExecutableRecipeV17(value, projectedSourceLock(plan))
		case 16:
			executableErr = contract.ValidateExecutableRecipeV16(value, projectedSourceLock(plan))
		case 15:
			executableErr = contract.ValidateExecutableRecipeV15(value, projectedSourceLock(plan))
		case 14:
			executableErr = contract.ValidateExecutableRecipeV14(value, projectedSourceLock(plan))
		case 13:
			executableErr = contract.ValidateExecutableRecipeV13(value, projectedSourceLock(plan))
		case 12:
			executableErr = contract.ValidateExecutableRecipeV12(value, projectedSourceLock(plan))
		case 11:
			executableErr = contract.ValidateExecutableRecipeV11(value, projectedSourceLock(plan))
		case 10:
			executableErr = contract.ValidateExecutableRecipeV10(value, projectedSourceLock(plan))
		case 9:
			executableErr = contract.ValidateExecutableRecipeV9(value, projectedSourceLock(plan))
		case 8:
			executableErr = contract.ValidateExecutableRecipeV8(value, projectedSourceLock(plan))
		case 7:
			executableErr = contract.ValidateExecutableRecipeV7(value, projectedSourceLock(plan))
		case 6:
			executableErr = contract.ValidateExecutableRecipeV6(value, projectedSourceLock(plan))
		case 5:
			executableErr = contract.ValidateExecutableRecipeV5(value, projectedSourceLock(plan))
		default:
			executableErr = contract.ValidateExecutableRecipeV4(value, projectedSourceLock(plan))
		}
		if executableErr != nil {
			return nil, nil, recipeAuthority{}, classified(
				"NATIVE_SCHEMA_MISMATCH",
				fmt.Errorf("executable recipe closure: %w", executableErr),
			)
		}
	}
	return value, canonicalRaw, authority, nil
}

func validatePlan(plan map[string]any, expectedDecision string) error {
	if err := requireKeys(plan, strings.Fields("schema decision_id generation literal_row_count literal_rows ordered_literal_rows_sha256 derivation_rule_count derivation_rules ordered_derivation_rules_sha256 limits nonclaims plan_id")); err != nil {
		return err
	}
	if stringValue(plan, "schema") != "https://tetra-lang.org/schemas/release/native-bootstrap-acquisition-plan.v1.schema.json" ||
		stringValue(plan, "decision_id") != expectedDecision ||
		objectID("tetra.release.native-bootstrap-acquisition-plan.v1", plan, "plan_id") != stringValue(plan, "plan_id") {
		return errors.New("plan identity mismatch")
	}
	literals, ok := arrayValue(plan, "literal_rows")
	if !ok || integerValue(plan, "literal_row_count") != uint64(len(literals)) || len(literals) == 0 ||
		stringValue(plan, "ordered_literal_rows_sha256") != orderedDigest("tetra.release.native-bootstrap-acquisition-plan.v1.ordered-literal-rows", literals) {
		return errors.New("literal rows mismatch")
	}
	for index, raw := range literals {
		row, ok := raw.(map[string]any)
		if !ok || integerValue(row, "ordinal") != uint64(index) || validateSourceRow(row, "AUDIT_BYTES_VERIFIED") != nil {
			return errors.New("literal row invalid")
		}
	}
	rules, ok := arrayValue(plan, "derivation_rules")
	expected := []string{"DEBIAN_SIGNED_DEPENDENCY_CLOSURE_V1", "LIVE_BOOTSTRAP_REACHABLE_SOURCE_CLOSURE_V1", "NORMALIZED_GIT_ARCHIVE_V1"}
	if !ok || integerValue(plan, "derivation_rule_count") != 3 || len(rules) != 3 ||
		stringValue(plan, "ordered_derivation_rules_sha256") != orderedDigest("tetra.release.native-bootstrap-acquisition-plan.v1.ordered-derivation-rules", rules) {
		return errors.New("derivation rule closure mismatch")
	}
	for index, raw := range rules {
		rule, ok := raw.(map[string]any)
		if !ok || requireKeys(rule, strings.Fields("ordinal kind root_source_id_count root_source_ids parameter_count parameters maximum_output_rows direct_consumer_count direct_consumers invalidation_descendant_count invalidation_descendants row_id")) != nil ||
			integerValue(rule, "ordinal") != uint64(index) || stringValue(rule, "kind") != expected[index] ||
			objectID("tetra.release.source-derivation-rule.v1", rule, "row_id") != stringValue(rule, "row_id") {
			return errors.New("derivation rule identity mismatch")
		}
		if err := validateDerivationRule(rule, literals, expectedDecision); err != nil {
			return err
		}
	}
	return nil
}

func projectedSourceLock(plan map[string]any) map[string]any {
	literals, _ := arrayValue(plan, "literal_rows")
	rules, _ := arrayValue(plan, "derivation_rules")
	rows := make([]any, 0, len(literals)+len(rules))
	seen := make(map[string]struct{}, len(literals)+len(rules))
	for _, raw := range literals {
		row, _ := raw.(map[string]any)
		sourceID, digest := stringValue(row, "source_id"), stringValue(row, "sha256")
		rows = append(rows, map[string]any{
			"source_id": sourceID,
			"sha256":    digest,
		})
		seen[sourceID] = struct{}{}
	}
	for _, raw := range rules {
		rule, _ := raw.(map[string]any)
		parameters, _ := arrayValue(rule, "parameters")
		values := make(map[string]string, len(parameters))
		for _, parameterRaw := range parameters {
			parameter, _ := parameterRaw.(string)
			key, value, found := strings.Cut(parameter, "=")
			if found {
				values[key] = value
			}
		}
		sourceID, digest := values["output_source_id"], values["output_sha256"]
		if sourceID == "" || digest == "" {
			continue
		}
		if _, duplicate := seen[sourceID]; duplicate {
			continue
		}
		rows = append(rows, map[string]any{
			"source_id": sourceID,
			"sha256":    digest,
		})
		seen[sourceID] = struct{}{}
	}
	return map[string]any{"rows": rows}
}

func requiresDebianInReleaseRedirect(decision string) bool {
	switch decision {
	case activeDecisionID, v61DecisionID, v60DecisionID, v59DecisionID, v58DecisionID, v57DecisionID, v56DecisionID, v55DecisionID, v54DecisionID, v53DecisionID, v52DecisionID, v51DecisionID, v50DecisionID, v49DecisionID, v48DecisionID, v47DecisionID, v46DecisionID, v45DecisionID, v44DecisionID, v43DecisionID, v42DecisionID, v41DecisionID, v40DecisionID, v39DecisionID, v38DecisionID, v37DecisionID, v36DecisionID, v35DecisionID, v34DecisionID, v33DecisionID, v32DecisionID, v31DecisionID, v30DecisionID, v29DecisionID,
		v28DecisionID, v27DecisionID, v26DecisionID, v25DecisionID,
		v24DecisionID, v23DecisionID, v22DecisionID, v21DecisionID,
		v20DecisionID, v18DecisionID:
		return true
	default:
		return false
	}
}

func requiresLiveBootstrapArchiveRoot(decision string) bool {
	return decision == activeDecisionID || decision == v61DecisionID || decision == v60DecisionID || decision == v59DecisionID
}

func requiresDebianPackageRedirect(decision string) bool {
	return decision == activeDecisionID || decision == v61DecisionID || decision == v60DecisionID
}

func validateDerivationRule(rule map[string]any, literals []any, expectedDecision string) error {
	roots, rootsOK := arrayValue(rule, "root_source_ids")
	parameters, parametersOK := arrayValue(rule, "parameters")
	if !rootsOK || len(roots) == 0 || integerValue(rule, "root_source_id_count") != uint64(len(roots)) ||
		!parametersOK || len(parameters) == 0 || integerValue(rule, "parameter_count") != uint64(len(parameters)) ||
		integerValue(rule, "maximum_output_rows") == ^uint64(0) || integerValue(rule, "maximum_output_rows") == 0 {
		return errors.New("derivation rule cardinality mismatch")
	}
	literalIDs := make(map[string]struct{}, len(literals))
	for _, raw := range literals {
		literalIDs[stringValue(raw.(map[string]any), "source_id")] = struct{}{}
	}
	rootIDs := make(map[string]struct{}, len(roots))
	for _, raw := range roots {
		id, ok := raw.(string)
		if !ok {
			return errors.New("derivation root ID invalid")
		}
		if _, declared := literalIDs[id]; !declared {
			return errors.New("derivation root not literal")
		}
		if _, duplicate := rootIDs[id]; duplicate {
			return errors.New("derivation root duplicate")
		}
		rootIDs[id] = struct{}{}
	}
	values := make(map[string]string, len(parameters))
	for _, raw := range parameters {
		text, ok := raw.(string)
		key, value, cut := strings.Cut(text, "=")
		if !ok || !cut || key == "" || value == "" || values[key] != "" {
			return errors.New("derivation parameter grammar")
		}
		values[key] = value
	}
	required := map[string][]string{
		"DEBIAN_SIGNED_DEPENDENCY_CLOSURE_V1":        {"binary_all_source_id", "binary_amd64_source_id", "sources_source_id", "snapshot_origin", "snapshot_prefix", "root_packages"},
		"LIVE_BOOTSTRAP_REACHABLE_SOURCE_CLOSURE_V1": {"repository_source_id", "manifest_path", "steps_root", "cut_step", "mirror_origin", "mirror_policy"},
		"NORMALIZED_GIT_ARCHIVE_V1":                  {"repository_source_id", "tag_ref", "tag_object", "tag_target", "commit", "commit_time_unix", "tree", "prefix", "output_source_id", "output_sha256", "project", "version"},
	}[stringValue(rule, "kind")]
	if stringValue(rule, "kind") == "LIVE_BOOTSTRAP_REACHABLE_SOURCE_CLOSURE_V1" && requiresLiveBootstrapArchiveRoot(expectedDecision) {
		required = append(required, "archive_root")
	}
	if stringValue(rule, "kind") == "DEBIAN_SIGNED_DEPENDENCY_CLOSURE_V1" &&
		requiresDebianInReleaseRedirect(expectedDecision) {
		required = append(required, "inrelease_redirect_status", "inrelease_terminal_path")
	}
	if stringValue(rule, "kind") == "DEBIAN_SIGNED_DEPENDENCY_CLOSURE_V1" &&
		requiresDebianPackageRedirect(expectedDecision) {
		required = append(required, "package_redirect_policy")
	}
	if len(values) != len(required) {
		return errors.New("derivation parameter closure mismatch")
	}
	for _, key := range required {
		if values[key] == "" {
			return errors.New("derivation parameter omitted")
		}
	}
	for _, key := range []string{"binary_all_source_id", "binary_amd64_source_id", "sources_source_id", "repository_source_id"} {
		if values[key] != "" {
			if _, declared := rootIDs[values[key]]; !declared {
				return errors.New("derivation parameter root mismatch")
			}
		}
	}
	switch stringValue(rule, "kind") {
	case "DEBIAN_SIGNED_DEPENDENCY_CLOSURE_V1":
		if values["snapshot_origin"] != "https://snapshot.debian.org" || !strings.HasPrefix(values["snapshot_prefix"], "/archive/debian/") {
			return errors.New("Debian snapshot authority mismatch")
		}
		inReleaseTerminal := "/file/736a99b8b096598d48c438eb356bd074fecfbf23/" +
			"InRelease"
		if requiresDebianInReleaseRedirect(expectedDecision) &&
			(values["inrelease_redirect_status"] != "302" ||
				values["inrelease_terminal_path"] != inReleaseTerminal) {
			return errors.New("Debian InRelease redirect authority mismatch")
		}
		if requiresDebianPackageRedirect(expectedDecision) &&
			values["package_redirect_policy"] != "EXACT_SNAPSHOT_FILE_SHA1_BASENAME_V1" {
			return errors.New("Debian package redirect authority mismatch")
		}
	case "LIVE_BOOTSTRAP_REACHABLE_SOURCE_CLOSURE_V1":
		if values["mirror_policy"] != "EXACT_HTTPS_CONTENT_MIRROR_V1" || values["mirror_origin"] != "https://live-bootstrap.stikonas.eu" {
			return errors.New("live-bootstrap mirror authority mismatch")
		}
		if requiresLiveBootstrapArchiveRoot(expectedDecision) && values["archive_root"] != liveBootstrapArchiveRoot {
			return errors.New("live-bootstrap archive root authority mismatch")
		}
	case "NORMALIZED_GIT_ARCHIVE_V1":
		commitTime, err := strconv.ParseInt(values["commit_time_unix"], 10, 64)
		if err != nil || commitTime <= 0 || !strings.HasPrefix(values["tag_ref"], "refs/tags/") ||
			!isHexWidth(values["tag_object"], 40) || !isHexWidth(values["tag_target"], 40) ||
			!isHexWidth(values["commit"], 40) || !isHexWidth(values["tree"], 40) ||
			!isSHA256(values["output_sha256"]) || !strings.HasSuffix(values["prefix"], "/") {
			return errors.New("normalized Git archive parameters invalid")
		}
	}
	return nil
}

func validateReceipt(
	raw []byte, expectedSite string, recipe map[string]any, recipeRaw []byte,
	authority recipeAuthority,
) (receiptModel, error) {
	value, canonicalRaw, err := decodeCanonicalObject(raw)
	if err != nil {
		return receiptModel{}, classified("NATIVE_SCHEMA_MISMATCH", err)
	}
	if err := requireKeys(value, strings.Fields("schema decision_id site generation recipe command_registry source_row_count source_rows transport_row_count transport_rows response_set_id cas_root candidate_source_lock rust_signature source_digest_set result failure limits nonclaims receipt_id")); err != nil {
		return receiptModel{}, classified("NATIVE_SCHEMA_MISMATCH", err)
	}
	if stringValue(value, "schema") != "https://tetra-lang.org/schemas/release/capture-receipt.v2.schema.json" ||
		stringValue(value, "decision_id") != authority.decisionID || stringValue(value, "site") != expectedSite ||
		stringValue(value, "result") != "PASS" || value["failure"] != nil {
		return receiptModel{}, classified("CAPTURE_SITE_IDENTITY_MISMATCH", errors.New("site receipt authority mismatch"))
	}
	if objectID("tetra.release.capture-receipt.v2", value, "receipt_id") != stringValue(value, "receipt_id") {
		return receiptModel{}, classified("NATIVE_SCHEMA_MISMATCH", errors.New("receipt identity mismatch"))
	}
	receiptRecipe, ok := mapValue(value, "recipe")
	if !ok || !bytes.Equal(mustCanonical(receiptRecipe), recipeRaw) ||
		!bytes.Equal(mustCanonical(value["command_registry"]), mustCanonical(recipe["command_registry"])) {
		return receiptModel{}, classified("CAPTURE_PLAN_EXPANSION_MISMATCH", errors.New("receipt recipe mismatch"))
	}
	candidate, ok := mapValue(value, "candidate_source_lock")
	if !ok {
		return receiptModel{}, classified("CAPTURE_PLAN_EXPANSION_MISMATCH", errors.New("candidate absent"))
	}
	candidateRows, err := validateCandidate(candidate, recipe, authority.decisionID)
	if err != nil {
		return receiptModel{}, err
	}
	sourceRows, ok := arrayValue(value, "source_rows")
	if !ok || integerValue(value, "source_row_count") != uint64(len(sourceRows)) || len(sourceRows) != len(candidateRows) {
		return receiptModel{}, classified("CAPTURE_PLAN_EXPANSION_MISMATCH", errors.New("capture row cardinality mismatch"))
	}
	for index, rawRow := range sourceRows {
		capture, ok := rawRow.(map[string]any)
		if !ok || requireKeys(capture, strings.Fields("ordinal source_lock_row object_binding authentication_result extraction_manifest verification_level row_id")) != nil ||
			objectID("tetra.release.capture-source-row.v1", capture, "row_id") != stringValue(capture, "row_id") ||
			integerValue(capture, "ordinal") != uint64(index) || stringValue(capture, "authentication_result") != "PASS" ||
			stringValue(capture, "verification_level") != "AUDIT_BYTES_VERIFIED" ||
			!bytes.Equal(mustCanonical(capture["source_lock_row"]), mustCanonical(candidateRows[index])) {
			return receiptModel{}, classified("CAPTURE_AUTHENTICATION_MISMATCH", errors.New("capture source row mismatch"))
		}
		binding, ok := mapValue(capture, "object_binding")
		if !ok || validateBinding(binding) != nil || stringValue(binding, "sha256") != stringValue(candidateRows[index], "sha256") ||
			integerValue(binding, "bytes") != integerValue(candidateRows[index], "expected_size") {
			return receiptModel{}, classified("CAPTURE_AUTHENTICATION_MISMATCH", errors.New("source binding mismatch"))
		}
	}
	transport, ok := arrayValue(value, "transport_rows")
	if !ok || integerValue(value, "transport_row_count") != uint64(len(transport)) || len(transport) == 0 {
		return receiptModel{}, classified("CAPTURE_TRANSPORT_NOT_DISJOINT", errors.New("transport row cardinality mismatch"))
	}
	for _, rawRow := range transport {
		row, ok := rawRow.(map[string]any)
		if !ok || requireKeys(row, strings.Fields("ordinal source_id attempt dns_name cname_count cnames answer_count answers selected_address peer_address tls_version tls_peer_spki_sha256 http_status redirect_ordinal received_bytes received_sha256 row_id")) != nil ||
			objectID("tetra.release.transport-observation-row.v1", row, "row_id") != stringValue(row, "row_id") {
			return receiptModel{}, classified("CAPTURE_TRANSPORT_NOT_DISJOINT", errors.New("transport row identity mismatch"))
		}
	}
	digestSet, ok := mapValue(value, "source_digest_set")
	if !ok || validateDigestSet(digestSet) != nil {
		return receiptModel{}, classified("CAPTURE_AUTHENTICATION_MISMATCH", errors.New("source digest set invalid"))
	}
	casBinding, ok := mapValue(value, "cas_root")
	if !ok || validateBinding(casBinding) != nil || stringValue(casBinding, "object_kind") != "SOURCE_CAS" || stringValue(casBinding, "path") != "source-cas.v1.json" {
		return receiptModel{}, classified("CAPTURE_CAS_MISMATCH", errors.New("CAS binding invalid"))
	}
	signature, ok := mapValue(value, "rust_signature")
	if !ok || validateAuthenticationObject(signature) != nil ||
		!bytes.Equal(mustCanonical(signature), mustCanonical(digestSet["rust_signature"])) ||
		!bytes.Equal(mustCanonical(signature), mustCanonical(casBinding["rust_signature"])) ||
		!isSHA256(stringValue(value, "response_set_id")) {
		return receiptModel{}, classified("CAPTURE_AUTHENTICATION_MISMATCH", errors.New("receipt authentication closure mismatch"))
	}
	return receiptModel{
		value: value, canonical: canonicalRaw, receiptID: stringValue(value, "receipt_id"), site: expectedSite,
		recipe: receiptRecipe, candidate: candidate, candidateRaw: mustCanonical(candidate), sourceRows: sourceRows,
		transport: transport, digestSet: digestSet, casBinding: casBinding, responseID: stringValue(value, "response_set_id"),
	}, nil
}

func validateCandidate(
	candidate map[string]any, recipe map[string]any, expectedDecision string,
) ([]map[string]any, error) {
	if err := requireKeys(candidate, strings.Fields("schema schema_version decision_id generation row_count rows ordered_rows_sha256 historical_row_count historical_rows historical_rows_sha256 limits nonclaims lock_id")); err != nil {
		return nil, classified("NATIVE_SCHEMA_MISMATCH", err)
	}
	if stringValue(candidate, "schema") != "https://tetra-lang.org/schemas/release/native-bootstrap-source-lock.v2.schema.json" ||
		integerValue(candidate, "schema_version") != 2 || stringValue(candidate, "decision_id") != expectedDecision || integerValue(candidate, "generation") != integerValue(recipe, "generation") ||
		objectID("tetra.release.native-bootstrap-source-lock.v2", candidate, "lock_id") != stringValue(candidate, "lock_id") {
		return nil, classified("CAPTURE_PLAN_EXPANSION_MISMATCH", errors.New("candidate identity mismatch"))
	}
	rawRows, ok := arrayValue(candidate, "rows")
	if !ok || len(rawRows) == 0 || integerValue(candidate, "row_count") != uint64(len(rawRows)) ||
		stringValue(candidate, "ordered_rows_sha256") != orderedDigest("tetra.release.native-bootstrap-source-lock.v2.ordered-rows", rawRows) {
		return nil, classified("CAPTURE_PLAN_EXPANSION_MISMATCH", errors.New("candidate row closure mismatch"))
	}
	rows := make([]map[string]any, len(rawRows))
	seen := map[string]struct{}{}
	for index, raw := range rawRows {
		row, ok := raw.(map[string]any)
		if !ok || integerValue(row, "ordinal") != uint64(index) || validateSourceRow(row, "AUDIT_BYTES_VERIFIED") != nil {
			return nil, classified("CAPTURE_PLAN_EXPANSION_MISMATCH", errors.New("candidate row invalid"))
		}
		id := stringValue(row, "source_id")
		if _, duplicate := seen[id]; duplicate {
			return nil, classified("CAPTURE_PLAN_EXPANSION_MISMATCH", errors.New("candidate source duplicate"))
		}
		seen[id] = struct{}{}
		rows[index] = row
	}
	historical, ok := arrayValue(candidate, "historical_rows")
	if !ok || integerValue(candidate, "historical_row_count") != uint64(len(historical)) ||
		stringValue(candidate, "historical_rows_sha256") != orderedDigest("tetra.release.native-bootstrap-source-lock.v2.historical-rows", historical) {
		return nil, classified("CAPTURE_PLAN_EXPANSION_MISMATCH", errors.New("candidate historical closure mismatch"))
	}
	for _, raw := range historical {
		row, ok := raw.(map[string]any)
		if !ok || validateSourceRow(row, "AUDIT_BYTES_VERIFIED") != nil {
			return nil, classified("CAPTURE_PLAN_EXPANSION_MISMATCH", errors.New("candidate historical row invalid"))
		}
	}
	plan, _ := mapValue(recipe, "acquisition_plan")
	literals, _ := arrayValue(plan, "literal_rows")
	if len(rows) < len(literals) {
		return nil, classified("CAPTURE_PLAN_EXPANSION_MISMATCH", errors.New("literal prefix omitted"))
	}
	for index := range literals {
		if !bytes.Equal(mustCanonical(rows[index]), mustCanonical(literals[index])) {
			return nil, classified("CAPTURE_PLAN_EXPANSION_MISMATCH", errors.New("literal prefix changed"))
		}
	}
	rules, _ := arrayValue(plan, "derivation_rules")
	maximumRows := len(literals)
	for _, raw := range rules {
		maximumRows += int(integerValue(raw.(map[string]any), "maximum_output_rows"))
	}
	if len(rows) > maximumRows {
		return nil, classified("CAPTURE_PLAN_EXPANSION_MISMATCH", errors.New("derived row limit exceeded"))
	}
	return rows, nil
}

func validateSourceRow(row map[string]any, level string) error {
	if requireKeys(row, strings.Fields("ordinal source_id kind project version filename initial_origin initial_path redirect_count redirects terminal_host terminal_path expected_size sha256 authentication_mode authentication_object_count authentication_objects index_origin index_path selected_row_size selected_row_sha256 vcs_repository vcs_ref tag_object peeled_commit tree verification_level direct_consumer_count direct_consumers invalidation_descendant_count invalidation_descendants row_id")) != nil ||
		objectID("tetra.release.native-bootstrap-source-row.v2", row, "row_id") != stringValue(row, "row_id") ||
		stringValue(row, "verification_level") != level || stringValue(row, "source_id") == "" ||
		!isSHA256(stringValue(row, "sha256")) {
		return errors.New("source row identity mismatch")
	}
	objects, ok := arrayValue(row, "authentication_objects")
	if !ok || len(objects) == 0 || integerValue(row, "authentication_object_count") != uint64(len(objects)) {
		return errors.New("authentication object closure mismatch")
	}
	for _, raw := range objects {
		object, ok := raw.(map[string]any)
		if !ok || validateAuthenticationObject(object) != nil {
			return errors.New("authentication object identity mismatch")
		}
	}
	return nil
}

func validateDigestSet(value map[string]any) error {
	if requireKeys(value, strings.Fields("schema decision_id rust_signature row_count rows ordered_rows_sha256 set_id")) != nil {
		return errors.New("digest set shape mismatch")
	}
	rows, ok := arrayValue(value, "rows")
	if !ok || integerValue(value, "row_count") != uint64(len(rows)) ||
		stringValue(value, "ordered_rows_sha256") != orderedDigest("tetra.release.source-digest-set.v1.ordered-rows", rows) ||
		objectID("tetra.release.source-digest-set.v1", value, "set_id") != stringValue(value, "set_id") {
		return errors.New("digest set identity mismatch")
	}
	signature, ok := mapValue(value, "rust_signature")
	if !ok || validateAuthenticationObject(signature) != nil {
		return errors.New("digest set signature mismatch")
	}
	for index, raw := range rows {
		row, ok := raw.(map[string]any)
		if !ok || requireKeys(row, strings.Fields("ordinal role path bytes sha256 object_id row_id")) != nil || integerValue(row, "ordinal") != uint64(index) ||
			objectID("tetra.release.source-digest-row.v1", row, "row_id") != stringValue(row, "row_id") {
			return errors.New("digest row identity mismatch")
		}
	}
	return nil
}

func isDynamicPEP740AuthenticationObject(source, object map[string]any) bool {
	if stringValue(source, "authentication_mode") != "PEP_740_DSSE_REKOR_FULCIO_CT_STABLE_CORE_V1" {
		return false
	}
	if stringValue(object, "kind") != "PEP_740_PROVENANCE_DYNAMIC_INCLUSION_PROOF" ||
		stringValue(object, "origin") != "https://pypi.org" ||
		integerValue(object, "bytes") != dynamicPEP740MaxBytes ||
		stringValue(object, "verification_profile") != "PEP_740_DSSE_REKOR_FULCIO_CT_STABLE_CORE_V1" {
		return false
	}
	switch stringValue(source, "source_id") {
	case "SL-MARKUPSAFE-3_0_3":
		return integerValue(source, "expected_size") == 80313 &&
			stringValue(source, "sha256") == "722695808f4b6457b320fdc131280796bdceb04ab50fe1795cd540799ebe1698" &&
			stringValue(object, "object_id") == "AUTH-MARKUPSAFE-3_0_3-PROVENANCE" &&
			stringValue(object, "path") == "/integrity/MarkupSafe/3.0.3/markupsafe-3.0.3.tar.gz/provenance" &&
			stringValue(object, "sha256") == markupSafePEP740CoreSHA
	case "SL-PACKAGING-26_2":
		return integerValue(source, "expected_size") == 228134 &&
			stringValue(source, "sha256") == "ff452ff5a3e828ce110190feff1178bb1f2ea2281fa2075aadb987c2fb221661" &&
			stringValue(object, "object_id") == "AUTH-PACKAGING-26_2-PROVENANCE" &&
			stringValue(object, "path") == "/integrity/packaging/26.2/packaging-26.2.tar.gz/provenance" &&
			stringValue(object, "sha256") == packagingPEP740CoreSHA
	default:
		return false
	}
}

func receiptDynamicPEP740AuthorityCount(receipt receiptModel) int {
	count := 0
	for _, raw := range receipt.sourceRows {
		capture := raw.(map[string]any)
		source := capture["source_lock_row"].(map[string]any)
		objects, _ := arrayValue(source, "authentication_objects")
		for _, rawObject := range objects {
			if isDynamicPEP740AuthenticationObject(source, rawObject.(map[string]any)) {
				count++
			}
		}
	}
	return count
}

func pep740StableCoreSHA256(raw []byte) (string, error) {
	canonicalRaw, err := canonical.CanonicalizeBounded(raw, int(dynamicPEP740MaxBytes))
	if err != nil {
		return "", errors.New("PEP 740 stable core envelope invalid")
	}
	decoder := json.NewDecoder(bytes.NewReader(canonicalRaw))
	decoder.UseNumber()
	var root map[string]any
	if err := decoder.Decode(&root); err != nil {
		return "", errors.New("PEP 740 stable core envelope invalid")
	}
	bundles, ok := arrayValue(root, "attestation_bundles")
	if !ok || len(bundles) != 1 {
		return "", errors.New("PEP 740 stable core bundle cardinality")
	}
	bundle, ok := bundles[0].(map[string]any)
	if !ok {
		return "", errors.New("PEP 740 stable core bundle invalid")
	}
	attestations, ok := arrayValue(bundle, "attestations")
	if !ok || len(attestations) != 1 {
		return "", errors.New("PEP 740 stable core attestation cardinality")
	}
	attestation, ok := attestations[0].(map[string]any)
	if !ok {
		return "", errors.New("PEP 740 stable core attestation invalid")
	}
	verification, ok := mapValue(attestation, "verification_material")
	if !ok {
		return "", errors.New("PEP 740 stable core verification material absent")
	}
	entries, ok := arrayValue(verification, "transparency_entries")
	if !ok || len(entries) != 1 {
		return "", errors.New("PEP 740 stable core transparency cardinality")
	}
	entry, ok := entries[0].(map[string]any)
	if !ok {
		return "", errors.New("PEP 740 stable core transparency entry invalid")
	}
	if _, ok := entry["inclusionProof"]; !ok {
		return "", errors.New("PEP 740 stable core inclusion proof absent")
	}
	delete(entry, "inclusionProof")
	return digestBytes(mustCanonical(root)), nil
}

func normalizedDigestEvidence(value map[string]any, dynamicBindings map[string]map[string]any) ([]byte, error) {
	if len(dynamicBindings) == 0 {
		return mustCanonical(value), nil
	}
	normalized := cloneMap(value)
	rows, ok := arrayValue(normalized, "rows")
	if !ok {
		return nil, errors.New("digest set rows absent")
	}
	for core, binding := range dynamicBindings {
		dynamicPath := stringValue(binding, "path")
		found := 0
		for _, raw := range rows {
			row := raw.(map[string]any)
			if stringValue(row, "path") != dynamicPath {
				continue
			}
			found++
			row["path"] = "sha256/" + core[:2] + "/" + core
			row["bytes"] = dynamicPEP740MaxBytes
			row["sha256"] = core
			row["object_id"] = core
		}
		if found != 1 {
			return nil, errors.New("dynamic PEP 740 digest row cardinality mismatch")
		}
	}
	sort.Slice(rows, func(left, right int) bool {
		leftRow := rows[left].(map[string]any)
		rightRow := rows[right].(map[string]any)
		leftKey := stringValue(leftRow, "sha256") + "\x00" + stringValue(leftRow, "path")
		rightKey := stringValue(rightRow, "sha256") + "\x00" + stringValue(rightRow, "path")
		return leftKey < rightKey
	})
	for index, raw := range rows {
		row := raw.(map[string]any)
		row["ordinal"] = index
		row["row_id"] = objectID("tetra.release.source-digest-row.v1", row, "row_id")
	}
	normalized["ordered_rows_sha256"] = orderedDigest("tetra.release.source-digest-set.v1.ordered-rows", rows)
	normalized["set_id"] = objectID("tetra.release.source-digest-set.v1", normalized, "set_id")
	return mustCanonical(normalized), nil
}

func verifyCAS(rootFD int, receipt receiptModel) ([]byte, error) {
	manifestRaw, err := readRegularAt(rootFD, "source-cas.v1.json", maxContractBytes)
	if err != nil || len(manifestRaw) != int(integerValue(receipt.casBinding, "bytes")) || digestBytes(manifestRaw) != stringValue(receipt.casBinding, "sha256") {
		return nil, classified("CAPTURE_CAS_MISMATCH", fmt.Errorf("CAS manifest binding mismatch: %w", err))
	}
	manifest, canonicalRaw, err := decodeCanonicalObject(manifestRaw)
	if err != nil || requireKeys(manifest, strings.Fields("schema site object_count objects ordered_objects_sha256 limits nonclaims cas_id")) != nil || !bytes.Equal(manifestRaw, canonicalRaw) || stringValue(manifest, "site") != receipt.site ||
		objectID("tetra.release.source-cas.v1", manifest, "cas_id") != stringValue(manifest, "cas_id") ||
		stringValue(manifest, "cas_id") != stringValue(receipt.casBinding, "object_id") {
		return nil, classified("CAPTURE_CAS_MISMATCH", errors.New("CAS manifest identity mismatch"))
	}
	objects, ok := arrayValue(manifest, "objects")
	if !ok || integerValue(manifest, "object_count") != uint64(len(objects)) ||
		stringValue(manifest, "ordered_objects_sha256") != orderedDigest("tetra.release.source-cas.v1.ordered-rows", objects) {
		return nil, classified("CAPTURE_CAS_MISMATCH", errors.New("CAS object closure mismatch"))
	}
	byPath := map[string]map[string]any{}
	byDigest := map[string]map[string]any{}
	dynamicBindings := map[string]map[string]any{}
	previousKey := ""
	for _, raw := range objects {
		binding, ok := raw.(map[string]any)
		if !ok || validateBinding(binding) != nil {
			return nil, classified("CAPTURE_CAS_MISMATCH", errors.New("CAS object binding invalid"))
		}
		name := stringValue(binding, "path")
		key := stringValue(binding, "sha256") + "\x00" + name
		if previousKey != "" && key <= previousKey {
			return nil, classified("CAPTURE_CAS_MISMATCH", errors.New("CAS object order mismatch"))
		}
		previousKey = key
		if _, duplicate := byPath[name]; duplicate {
			return nil, classified("CAPTURE_CAS_MISMATCH", errors.New("CAS object path duplicate"))
		}
		if err := verifyRegularAt(rootFD, name, integerValue(binding, "bytes"), stringValue(binding, "sha256")); err != nil {
			return nil, classified("CAPTURE_CAS_MISMATCH", fmt.Errorf("CAS object mismatch: %s", name))
		}
		if stringValue(binding, "object_kind") == "PEP_740_PROVENANCE_DYNAMIC_INCLUSION_PROOF" {
			if integerValue(binding, "bytes") == 0 || integerValue(binding, "bytes") > dynamicPEP740MaxBytes {
				return nil, classified("CAPTURE_AUTHENTICATION_MISMATCH", errors.New("dynamic PEP 740 CAS object outside bound"))
			}
			raw, readErr := readRegularAt(rootFD, name, int64(dynamicPEP740MaxBytes))
			stableCore, coreErr := pep740StableCoreSHA256(raw)
			if readErr != nil || coreErr != nil {
				return nil, classified("CAPTURE_AUTHENTICATION_MISMATCH", errors.New("dynamic PEP 740 CAS object invalid"))
			}
			if _, duplicate := dynamicBindings[stableCore]; duplicate {
				return nil, classified("CAPTURE_AUTHENTICATION_MISMATCH", errors.New("dynamic PEP 740 stable core duplicate"))
			}
			dynamicBindings[stableCore] = binding
		}
		byPath[name] = binding
		byDigest[stringValue(binding, "sha256")] = binding
	}
	usedDynamicCores := map[string]struct{}{}
	for _, raw := range receipt.sourceRows {
		capture := raw.(map[string]any)
		binding := capture["object_binding"].(map[string]any)
		if existing, ok := byPath[stringValue(binding, "path")]; !ok || !bytes.Equal(mustCanonical(existing), mustCanonical(binding)) {
			return nil, classified("CAPTURE_CAS_MISMATCH", errors.New("capture row absent from CAS"))
		}
		row := capture["source_lock_row"].(map[string]any)
		authenticationObjects, _ := arrayValue(row, "authentication_objects")
		for _, rawObject := range authenticationObjects {
			object := rawObject.(map[string]any)
			if isDynamicPEP740AuthenticationObject(row, object) {
				stableCore := stringValue(object, "sha256")
				dynamicBinding, exists := dynamicBindings[stableCore]
				if !exists || integerValue(dynamicBinding, "bytes") == 0 ||
					integerValue(dynamicBinding, "bytes") > integerValue(object, "bytes") {
					return nil, classified("CAPTURE_AUTHENTICATION_MISMATCH", errors.New("bounded PEP 740 object absent from CAS"))
				}
				usedDynamicCores[stableCore] = struct{}{}
				continue
			}
			casObject, exists := byDigest[stringValue(object, "sha256")]
			if !exists || integerValue(casObject, "bytes") != integerValue(object, "bytes") {
				return nil, classified("CAPTURE_AUTHENTICATION_MISMATCH", errors.New("authentication object absent from CAS"))
			}
		}
	}
	if len(dynamicBindings) != len(usedDynamicCores) || receiptDynamicPEP740AuthorityCount(receipt) != len(dynamicBindings) {
		return nil, classified("CAPTURE_AUTHENTICATION_MISMATCH", errors.New("dynamic PEP 740 CAS object authority mismatch"))
	}
	digestRows, _ := arrayValue(receipt.digestSet, "rows")
	if len(digestRows) != len(objects) {
		return nil, classified("CAPTURE_CAS_MISMATCH", errors.New("digest set and CAS cardinality mismatch"))
	}
	for index, raw := range digestRows {
		row := raw.(map[string]any)
		binding := objects[index].(map[string]any)
		if stringValue(row, "path") != stringValue(binding, "path") ||
			stringValue(row, "sha256") != stringValue(binding, "sha256") ||
			integerValue(row, "bytes") != integerValue(binding, "bytes") ||
			stringValue(row, "object_id") != stringValue(binding, "object_id") {
			return nil, classified("CAPTURE_CAS_MISMATCH", errors.New("digest set and CAS order mismatch"))
		}
	}
	return normalizedDigestEvidence(receipt.digestSet, dynamicBindings)
}

func authenticateCandidate(candidate map[string]any) (map[string]any, []map[string]any, error) {
	result := cloneMap(candidate)
	rawRows, _ := arrayValue(result, "rows")
	rows := make([]map[string]any, len(rawRows))
	for index, raw := range rawRows {
		row := cloneMap(raw.(map[string]any))
		row["verification_level"] = "V1_000A_AUTHENTICATED"
		row["row_id"] = objectID("tetra.release.native-bootstrap-source-row.v2", row, "row_id")
		rawRows[index] = row
		rows[index] = row
	}
	historical, _ := arrayValue(result, "historical_rows")
	for index, raw := range historical {
		row := cloneMap(raw.(map[string]any))
		row["verification_level"] = "V1_000A_AUTHENTICATED"
		row["row_id"] = objectID("tetra.release.native-bootstrap-source-row.v2", row, "row_id")
		historical[index] = row
	}
	result["rows"] = rawRows
	result["ordered_rows_sha256"] = orderedDigest("tetra.release.native-bootstrap-source-lock.v2.ordered-rows", rawRows)
	result["historical_rows"] = historical
	result["historical_rows_sha256"] = orderedDigest("tetra.release.native-bootstrap-source-lock.v2.historical-rows", historical)
	result["lock_id"] = objectID("tetra.release.native-bootstrap-source-lock.v2", result, "lock_id")
	return result, rows, nil
}

func buildAuthenticationMatrix(rows []map[string]any) map[string]any {
	matrixRows := make([]any, len(rows))
	for index, row := range rows {
		objects, _ := arrayValue(row, "authentication_objects")
		digests := make([]any, len(objects))
		for objectIndex, raw := range objects {
			digests[objectIndex] = stringValue(raw.(map[string]any), "sha256")
		}
		matrixRows[index] = map[string]any{
			"source_id": stringValue(row, "source_id"), "mode": stringValue(row, "authentication_mode"),
			"object_sha256": digests, "verdict": "PASS",
		}
	}
	return map[string]any{"schema": "tetra.release.source-authentication-matrix.v1", "rows": matrixRows}
}

func buildTrustedRoot(
	rows []map[string]any, expectedDecision string,
) (map[string]any, error) {
	byID := map[string]map[string]any{}
	for _, row := range rows {
		objects, _ := arrayValue(row, "authentication_objects")
		for _, raw := range objects {
			object := raw.(map[string]any)
			profile := stringValue(object, "verification_profile")
			if strings.Contains(profile, "SIGSTORE") || strings.Contains(profile, "FULCIO") || strings.Contains(profile, "REKOR") || strings.Contains(profile, "CT") {
				byID[stringValue(object, "row_id")] = object
			}
		}
	}
	ids := make([]string, 0, len(byID))
	for id := range byID {
		ids = append(ids, id)
	}
	if len(ids) == 0 {
		return nil, classified("CAPTURE_AUTHENTICATION_MISMATCH", errors.New("pinned Sigstore trust object absent"))
	}
	sort.Strings(ids)
	objects := make([]any, len(ids))
	for index, id := range ids {
		objects[index] = byID[id]
	}
	value := map[string]any{
		"schema": "tetra.release.sigstore-trusted-root.v1", "decision_id": expectedDecision,
		"object_count": len(objects), "objects": objects,
		"ordered_objects_sha256": orderedDigest("tetra.release.sigstore-trusted-root.v1.ordered-rows", objects),
	}
	value["root_id"] = objectID("tetra.release.sigstore-trusted-root.v1", value, "root_id")
	return value, nil
}

func validateBinding(value map[string]any) error {
	if requireKeys(value, strings.Fields("object_kind schema object_id path bytes sha256 rust_signature binding_id")) != nil ||
		objectID("tetra.release.object-binding.v1", value, "binding_id") != stringValue(value, "binding_id") ||
		!isSHA256(stringValue(value, "object_id")) || !isSHA256(stringValue(value, "sha256")) ||
		integerValue(value, "bytes") == ^uint64(0) || !validRelativePath(stringValue(value, "path")) {
		return errors.New("object binding identity mismatch")
	}
	signature, ok := mapValue(value, "rust_signature")
	if !ok || validateAuthenticationObject(signature) != nil {
		return errors.New("object binding signature mismatch")
	}
	return nil
}

func validateAuthenticationObject(value map[string]any) error {
	if requireKeys(value, strings.Fields("ordinal object_id kind origin path bytes sha256 authority_role signer_fingerprint verification_profile row_id")) != nil ||
		objectID("tetra.release.authentication-object.v1", value, "row_id") != stringValue(value, "row_id") ||
		!isSHA256(stringValue(value, "sha256")) || integerValue(value, "bytes") == ^uint64(0) {
		return errors.New("authentication object identity mismatch")
	}
	return nil
}

func verifyRegularAt(rootFD int, name string, expectedBytes uint64, expectedSHA256 string) error {
	file, err := openRegularAt(rootFD, name)
	if err != nil {
		return err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() < 0 || uint64(info.Size()) != expectedBytes {
		return errors.New("CAS object size mismatch")
	}
	hasher := sha256.New()
	written, err := io.Copy(hasher, file)
	if err != nil || written != info.Size() || hex.EncodeToString(hasher.Sum(nil)) != expectedSHA256 {
		return errors.New("CAS object digest mismatch")
	}
	return nil
}

func readRegularAt(rootFD int, name string, limit int64) ([]byte, error) {
	file, err := openRegularAt(rootFD, name)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() < 0 || info.Size() > limit {
		return nil, errors.New("CAS object identity invalid")
	}
	return io.ReadAll(io.LimitReader(file, limit+1))
}

func openRegularAt(rootFD int, name string) (*os.File, error) {
	if !validRelativePath(name) {
		return nil, errors.New("relative path invalid")
	}
	parts := strings.Split(name, "/")
	current, err := syscall.Dup(rootFD)
	if err != nil {
		return nil, err
	}
	for index, part := range parts {
		flags := syscall.O_RDONLY | syscall.O_NOFOLLOW | syscall.O_CLOEXEC
		if index < len(parts)-1 {
			flags |= syscall.O_DIRECTORY
		}
		next, openErr := syscall.Openat(current, part, flags, 0)
		_ = syscall.Close(current)
		if openErr != nil {
			return nil, openErr
		}
		current = next
	}
	file := os.NewFile(uintptr(current), "cas-object")
	if file == nil {
		_ = syscall.Close(current)
		return nil, errors.New("CAS file unavailable")
	}
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() {
		_ = file.Close()
		return nil, errors.New("CAS object identity invalid")
	}
	return file, nil
}

func decodeCanonicalObject(raw []byte) (map[string]any, []byte, error) {
	if len(raw) == 0 || len(raw) > maxContractBytes {
		return nil, nil, errors.New("contract size invalid")
	}
	canonicalRaw, err := canonical.CanonicalizeBounded(raw, maxContractBytes)
	if err != nil || !bytes.Equal(canonicalRaw, raw) {
		return nil, nil, errors.New("contract is not canonical JSON")
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	var value map[string]any
	if err := decoder.Decode(&value); err != nil {
		return nil, nil, err
	}
	if err := decoder.Decode(new(any)); !errors.Is(err, io.EOF) {
		return nil, nil, errors.New("contract trailing data")
	}
	return value, canonicalRaw, nil
}

func objectID(domain string, value map[string]any, key string) string {
	body := make(map[string]any, len(value)-1)
	for name, item := range value {
		if name != key {
			body[name] = item
		}
	}
	payload := mustCanonical(body)
	hasher := sha256.New()
	_, _ = io.WriteString(hasher, domain)
	_, _ = hasher.Write([]byte{0})
	var size [8]byte
	binary.BigEndian.PutUint64(size[:], uint64(len(payload)))
	_, _ = hasher.Write(size[:])
	_, _ = hasher.Write(payload)
	return hex.EncodeToString(hasher.Sum(nil))
}

func orderedDigest(domain string, value any) string {
	payload := mustCanonical(value)
	hasher := sha256.New()
	_, _ = io.WriteString(hasher, domain)
	_, _ = hasher.Write([]byte{0})
	var size [8]byte
	binary.BigEndian.PutUint64(size[:], uint64(len(payload)))
	_, _ = hasher.Write(size[:])
	_, _ = hasher.Write(payload)
	return hex.EncodeToString(hasher.Sum(nil))
}

func mustCanonical(value any) []byte {
	raw, err := json.Marshal(value)
	if err != nil {
		panic(err)
	}
	canonicalRaw, err := canonical.CanonicalizeBounded(raw, maxContractBytes)
	if err != nil {
		panic(err)
	}
	return canonicalRaw
}

func digestBytes(value []byte) string {
	sum := sha256.Sum256(value)
	return hex.EncodeToString(sum[:])
}

func requireKeys(value map[string]any, expected []string) error {
	if len(value) != len(expected) {
		return errors.New("object field count mismatch")
	}
	for _, key := range expected {
		if _, ok := value[key]; !ok {
			return fmt.Errorf("required field absent: %s", key)
		}
	}
	return nil
}

func stringValue(value map[string]any, key string) string {
	text, _ := value[key].(string)
	return text
}

func integerValue(value map[string]any, key string) uint64 {
	switch number := value[key].(type) {
	case json.Number:
		parsed, _ := number.Int64()
		if parsed >= 0 {
			return uint64(parsed)
		}
	case float64:
		if number >= 0 && number == float64(uint64(number)) {
			return uint64(number)
		}
	case int:
		if number >= 0 {
			return uint64(number)
		}
	}
	return ^uint64(0)
}

func mapValue(value map[string]any, key string) (map[string]any, bool) {
	item, ok := value[key].(map[string]any)
	return item, ok
}

func arrayValue(value map[string]any, key string) ([]any, bool) {
	item, ok := value[key].([]any)
	return item, ok
}

func isSHA256(value string) bool {
	decoded, err := hex.DecodeString(value)
	return err == nil && len(decoded) == sha256.Size && strings.ToLower(value) == value
}

func isHexWidth(value string, width int) bool {
	if len(value) != width {
		return false
	}
	for _, character := range []byte(value) {
		if (character < '0' || character > '9') && (character < 'a' || character > 'f') {
			return false
		}
	}
	return true
}

func validRelativePath(value string) bool {
	if value == "" || path.IsAbs(value) || path.Clean(value) != value || strings.ContainsRune(value, 0) {
		return false
	}
	for _, component := range strings.Split(value, "/") {
		if component == "" || component == "." || component == ".." {
			return false
		}
	}
	return true
}

func cloneMap(value map[string]any) map[string]any {
	var clone map[string]any
	if err := json.Unmarshal(mustCanonical(value), &clone); err != nil {
		panic(err)
	}
	return clone
}

func classified(class string, cause error) error {
	return fmt.Errorf("%s: %w", class, cause)
}
