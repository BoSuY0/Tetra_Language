package main

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"testing"
)

func identity(role, digit string) RoleIdentityV1 {
	return RoleIdentityV1{RoleID: role, SourceTreeSHA256: strings.Repeat(digit, 64), BuildRecipeSHA256: strings.Repeat(byteString(digit)[0:1], 64), ExecutableSHA256: strings.Repeat(byteString(digit)[0:1], 64), ProcessIdentity: role + ":pid"}
}

func byteString(value string) string { return value }

func emptyVectorRoot() string {
	digest := sha256.Sum256([]byte("tetra-bootstrap-claim-vector-v1\x00[]"))
	return hex.EncodeToString(digest[:])
}

func TestSealAcceptsAgreementWithoutEvaluatingClaims(t *testing.T) {
	a := EngineVerdictV1{Schema: engineVerdictSchema, TaskID: "WK-EXE-03", EngineIdentity: identity("engine-a", "1"), RawCaptureRootSHA256: strings.Repeat("a", 64), ClaimVectorHex: "5b5d", VectorSHA256: emptyVectorRoot(), FailureCodeSet: []string{"X"}, InvalidationKeys: []string{"source"}, Verdict: "PASS"}
	b := a
	b.EngineIdentity = identity("engine-b", "2")
	capture := identity("capture", "3")
	sealIdentity := identity("seal", "4")
	if _, err := verifyAgreement("WK-EXE-03", capture, a, b, sealIdentity); err != nil {
		t.Fatal(err)
	}
}

func TestSealRejectsDivergenceAndProvenanceAlias(t *testing.T) {
	base := EngineVerdictV1{Schema: engineVerdictSchema, TaskID: "WK-EXE-03", EngineIdentity: identity("engine-a", "1"), RawCaptureRootSHA256: strings.Repeat("a", 64), ClaimVectorHex: "5b5d", VectorSHA256: emptyVectorRoot(), FailureCodeSet: []string{"X"}, InvalidationKeys: []string{"source"}, Verdict: "PASS"}
	diverged := base
	diverged.EngineIdentity = identity("engine-b", "2")
	diverged.ClaimVectorHex = "00"
	if _, err := verifyAgreement("WK-EXE-03", identity("capture", "3"), base, diverged, identity("seal", "4")); err == nil {
		t.Fatal("vector divergence accepted")
	}
	alias := base
	alias.EngineIdentity.RoleID = "engine-b"
	if _, err := verifyAgreement("WK-EXE-03", identity("capture", "3"), base, alias, identity("seal", "4")); err == nil {
		t.Fatal("provenance alias accepted")
	}
}
