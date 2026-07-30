package trustbootstrap

import (
	"bytes"
	"crypto/ed25519"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

type FixtureSpec struct {
	RawBytes int
	JCSBytes int
	RawSHA   string
	JCSSHA   string
}

var FrozenProjectionFixture = FixtureSpec{
	RawBytes: 2810,
	JCSBytes: 2688,
	RawSHA:   "bc9891b73157da48ad8418fed727dd1fb415aac31f74ad9b57b9f8adb9095982",
	JCSSHA:   "4e72abeee3fc06370aa4af560634a1149b92e41806b7122f22ae0ff968d9fca4",
}

var frozenContextFixture = FixtureSpec{
	RawBytes: 5622,
	JCSBytes: 5096,
	RawSHA:   "97104c07d92cec60317801b04abc48fb3b1b358ba90befc1a3cfd0944eb973f6",
	JCSSHA:   "7a3655daf50aea0ef0d5a062770272fe4bb11f3a7b734a9ab53039ff8d667dd3",
}

type PublicProjection struct {
	Schema                  string `json:"schema"`
	Magic                   string `json:"magic"`
	ProjectionVersion       uint64 `json:"projection_version"`
	ProjectionPurpose       string `json:"projection_purpose"`
	SourceBundleVersion     uint64 `json:"source_bundle_version"`
	SourceHeaderBytes       uint32 `json:"source_header_bytes"`
	SourceTotalBytes        uint32 `json:"source_total_bytes"`
	LeafDERBase64           string `json:"leaf_der_base64"`
	IntermediateDERBase64   string `json:"intermediate_der_base64"`
	SeedOffset              uint32 `json:"seed_offset"`
	SeedBytes               uint32 `json:"seed_bytes"`
	ClusterUUID             string `json:"cluster_uuid"`
	NodeID                  uint32 `json:"node_id"`
	NodeEpoch               uint64 `json:"node_epoch"`
	AuthorityEpoch          uint64 `json:"authority_epoch"`
	MembershipVersion       uint64 `json:"membership_version"`
	NotBefore               uint64 `json:"not_before"`
	NotAfter                uint64 `json:"not_after"`
	BootstrapJCSSHA256      string `json:"bootstrap_jcs_sha256"`
	AuthorityManifestSHA256 string `json:"authority_manifest_sha256"`
	LeafCertificateSHA256   string `json:"leaf_cert_sha256"`
	IntermediateCertSHA256  string `json:"intermediate_cert_sha256"`
	LeafSPKISHA256          string `json:"leaf_spki_sha256"`
	CredentialProfileSHA256 string `json:"credential_profile_sha256"`
	PublicBundleDigest      string `json:"public_bundle_digest"`
	LeafSPKIEd25519Base64   string `json:"leaf_spki_ed25519_base64"`
	FixtureCaseID           uint32 `json:"fixture_case_id"`
	FixtureVectorIDSHA256   string `json:"fixture_vector_id_sha256"`
	ProofProfile            string `json:"proof_profile"`
	ProofOfPossessionBase64 string `json:"proof_of_possession_ed25519_base64"`
	LeafDER                 []byte `json:"-"`
	IntermediateDER         []byte `json:"-"`
}

type PublicFixtureContext struct {
	ValidationTime uint64
}

type PublicFixture struct {
	PublicBundleDigest            string
	CertificateVerifyMessageBytes int
	Projection                    PublicProjection
	RootCertificateDER            []byte
	Context                       PublicFixtureContext
}

func LoadCanonicalFixtureFile(path string, spec FixtureSpec) ([]byte, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	if len(raw) != spec.RawBytes || len(raw) == 0 || raw[len(raw)-1] != '\n' ||
		bytes.Count(raw, []byte{'\n'}) == 0 || bytes.Contains(raw, []byte{'\r'}) {
		return nil, errors.New("fixture raw byte identity mismatch")
	}
	rawDigest := sha256.Sum256(raw)
	if hex.EncodeToString(rawDigest[:]) != spec.RawSHA {
		return nil, errors.New("fixture raw digest mismatch")
	}
	canonical, err := CanonicalizeJCS(raw, 16_384)
	if err != nil {
		return nil, err
	}
	canonicalDigest := sha256.Sum256(canonical)
	if len(canonical) != spec.JCSBytes || hex.EncodeToString(canonicalDigest[:]) != spec.JCSSHA {
		return nil, errors.New("fixture JCS identity mismatch")
	}
	return canonical, nil
}

func ParseCanonicalPublicProjection(raw []byte) (PublicProjection, error) {
	if len(raw) == 0 || len(raw) > 16_384 || raw[0] != '{' ||
		bytes.Contains(raw, []byte{'\n'}) || bytes.Contains(raw, []byte{'\r'}) {
		return PublicProjection{}, errors.New("public projection must be canonical JCS")
	}
	canonical, err := CanonicalizeJCS(raw, 16_384)
	if err != nil || !bytes.Equal(raw, canonical) {
		return PublicProjection{}, errors.New("public projection is not canonical JCS")
	}
	var value PublicProjection
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&value); err != nil {
		return PublicProjection{}, err
	}
	if value.Schema != "tetra.security.node-tls-credential-public-projection.v1" ||
		value.Magic != "T4TLSP01" || value.ProjectionVersion != 1 ||
		value.ProjectionPurpose != "NONPRODUCTION_CROSS_LANGUAGE_CONFORMANCE" ||
		value.SourceBundleVersion != 1 || value.SourceHeaderBytes != 320 ||
		value.SeedBytes != 32 || value.NodeID == 0 || value.NodeEpoch == 0 ||
		value.AuthorityEpoch == 0 || value.MembershipVersion == 0 ||
		value.NotBefore >= value.NotAfter || value.FixtureCaseID == 0 ||
		value.FixtureCaseID > 65535 ||
		value.CredentialProfileSHA256 != "cc8288f2d8f025a73208a0d9a36645a05b789e80c684606baf740c77655d24b0" ||
		value.ProofProfile != "TLS13_SERVER_CERTIFICATE_VERIFY_ED25519_SHA256_V1" {
		return PublicProjection{}, errors.New("public projection profile mismatch")
	}
	if _, err := ParseCanonicalUUIDv4(value.ClusterUUID); err != nil {
		return PublicProjection{}, err
	}
	value.LeafDER, err = decodeCanonicalBase64(value.LeafDERBase64, 1, 4096)
	if err != nil {
		return PublicProjection{}, err
	}
	value.IntermediateDER, err = decodeCanonicalBase64(value.IntermediateDERBase64, 1, 4096)
	if err != nil {
		return PublicProjection{}, err
	}
	for _, digest := range []string{
		value.BootstrapJCSSHA256, value.AuthorityManifestSHA256,
		value.LeafCertificateSHA256, value.IntermediateCertSHA256,
		value.LeafSPKISHA256, value.CredentialProfileSHA256,
		value.PublicBundleDigest, value.FixtureVectorIDSHA256,
	} {
		if _, err := decodeHex32(digest); err != nil {
			return PublicProjection{}, err
		}
	}
	if _, err := decodeCanonicalBase64(value.LeafSPKIEd25519Base64, 32, 32); err != nil {
		return PublicProjection{}, err
	}
	if _, err := decodeCanonicalBase64(value.ProofOfPossessionBase64, 64, 64); err != nil {
		return PublicProjection{}, err
	}
	if err := verifyProjectionProof(value, "", ""); err != nil {
		return PublicProjection{}, err
	}
	return value, nil
}

func LoadPublicFixture(root string) (PublicFixture, error) {
	security := filepath.Join(root, "docs/contracts/security")
	projectionJCS, err := LoadCanonicalFixtureFile(
		filepath.Join(security, "node-tls-credential-public-vector.v1.json"),
		FrozenProjectionFixture,
	)
	if err != nil {
		return PublicFixture{}, err
	}
	projection, err := ParseCanonicalPublicProjection(projectionJCS)
	if err != nil {
		return PublicFixture{}, err
	}
	contextJCS, err := LoadCanonicalFixtureFile(
		filepath.Join(security, "node-tls-credential-public-vector-context.v1.json"),
		frozenContextFixture,
	)
	if err != nil {
		return PublicFixture{}, err
	}
	var context struct {
		Schema                                  string          `json:"schema"`
		ContextVersion                          uint64          `json:"context_version"`
		FixtureCaseID                           uint32          `json:"fixture_case_id"`
		ValidationTime                          uint64          `json:"validation_time"`
		ProjectionPath                          string          `json:"projection_path"`
		ProjectionRawSHA                        string          `json:"projection_raw_sha256"`
		ProjectionJCSBytes                      int             `json:"projection_jcs_bytes"`
		ProjectionJCSSHA                        string          `json:"projection_jcs_sha256"`
		CredentialProfileSHA                    string          `json:"credential_profile_sha256"`
		ClusterTrustBootstrap                   json.RawMessage `json:"cluster_trust_bootstrap"`
		ClusterTrustBootstrapJCSBytes           uint64          `json:"cluster_trust_bootstrap_jcs_bytes"`
		ClusterTrustBootstrapJCSSHA             string          `json:"cluster_trust_bootstrap_jcs_sha256"`
		ClusterTrustBootstrapSuccessorSignature string          `json:"cluster_trust_bootstrap_successor_signature_ed25519_base64"`
		ClusterTrustBootstrapEnvelopeBytes      uint64          `json:"cluster_trust_bootstrap_envelope_bytes"`
		ClusterTrustBootstrapEnvelopeSHA        string          `json:"cluster_trust_bootstrap_envelope_sha256"`
		ClusterAuthorityManifest                json.RawMessage `json:"cluster_authority_manifest"`
		ClusterAuthorityManifestJCSBytes        uint64          `json:"cluster_authority_manifest_jcs_bytes"`
		ClusterAuthorityManifestJCSSHA          string          `json:"cluster_authority_manifest_jcs_sha256"`
		ClusterAuthorityManifestSignature       string          `json:"cluster_authority_manifest_signature_ed25519_base64"`
		MembershipSnapshot                      json.RawMessage `json:"membership_snapshot"`
		MembershipSnapshotJCSBytes              uint64          `json:"membership_snapshot_jcs_bytes"`
		MembershipSnapshotJCSSHA                string          `json:"membership_snapshot_jcs_sha256"`
		MembershipSnapshotSignature             string          `json:"membership_snapshot_signature_ed25519_base64"`
		CertificateVerify                       struct {
			TLSCipherSuite      uint16 `json:"tls_cipher_suite"`
			SignatureScheme     uint16 `json:"signature_scheme"`
			Role                string `json:"role"`
			ContextASCII        string `json:"context_ascii"`
			PrefixSpaceBytes    int    `json:"prefix_space_bytes"`
			SeparatorByte       int    `json:"separator_byte"`
			TranscriptHashBytes int    `json:"transcript_hash_bytes"`
			TranscriptHashSHA   string `json:"pop_transcript_hash_sha256"`
			MessageBytes        int    `json:"message_bytes"`
			MessageSHA          string `json:"message_sha256"`
			SignatureBytes      int    `json:"signature_bytes"`
		} `json:"certificate_verify"`
		PublicBundleLayout json.RawMessage `json:"public_bundle_layout"`
	}
	decoder := json.NewDecoder(bytes.NewReader(contextJCS))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&context); err != nil {
		return PublicFixture{}, err
	}
	if context.Schema != "tetra.security.node-tls-credential-public-vector-context.v1" ||
		context.ContextVersion != 1 || context.FixtureCaseID != projection.FixtureCaseID ||
		context.ProjectionRawSHA != FrozenProjectionFixture.RawSHA ||
		context.ProjectionJCSBytes != FrozenProjectionFixture.JCSBytes ||
		context.ProjectionJCSSHA != FrozenProjectionFixture.JCSSHA ||
		context.CredentialProfileSHA != projection.CredentialProfileSHA256 ||
		context.CertificateVerify.TLSCipherSuite != 0x1301 ||
		context.CertificateVerify.SignatureScheme != 0x0807 ||
		context.CertificateVerify.Role != "server" ||
		context.CertificateVerify.ContextASCII != "TLS 1.3, server CertificateVerify" ||
		context.CertificateVerify.PrefixSpaceBytes != 64 ||
		context.CertificateVerify.SeparatorByte != 0 ||
		context.CertificateVerify.TranscriptHashBytes != 32 ||
		context.CertificateVerify.MessageBytes != 130 ||
		context.CertificateVerify.SignatureBytes != 64 {
		return PublicFixture{}, errors.New("fixture context profile mismatch")
	}
	var bootstrap clusterBootstrap
	bootstrapDecoder := json.NewDecoder(bytes.NewReader(context.ClusterTrustBootstrap))
	bootstrapDecoder.DisallowUnknownFields()
	if err := bootstrapDecoder.Decode(&bootstrap); err != nil {
		return PublicFixture{}, err
	}
	rootDER, err := decodeCanonicalBase64(bootstrap.TLSRootCertificateDERBase64, 1, 4096)
	if err != nil {
		return PublicFixture{}, err
	}
	bootstrapJCS, err := CanonicalizeJCS(context.ClusterTrustBootstrap, ClusterBootstrapMaximumBytes)
	if err != nil {
		return PublicFixture{}, err
	}
	bootstrapDigest := sha256.Sum256(bootstrapJCS)
	bootstrapSignature, err := decodeCanonicalBase64(
		context.ClusterTrustBootstrapSuccessorSignature, 64, 64,
	)
	if err != nil || uint64(len(bootstrapJCS)) != context.ClusterTrustBootstrapJCSBytes ||
		hex.EncodeToString(bootstrapDigest[:]) != context.ClusterTrustBootstrapJCSSHA ||
		context.ClusterTrustBootstrapJCSSHA != projection.BootstrapJCSSHA256 {
		return PublicFixture{}, errors.New("fixture bootstrap binding mismatch")
	}
	bootstrapEnvelope := make([]byte, 8+len(bootstrapJCS)+len(bootstrapSignature))
	binary.BigEndian.PutUint32(bootstrapEnvelope[0:4], uint32(len(bootstrapJCS)))
	binary.BigEndian.PutUint16(bootstrapEnvelope[4:6], 0)
	binary.BigEndian.PutUint16(bootstrapEnvelope[6:8], uint16(len(bootstrapSignature)))
	copy(bootstrapEnvelope[8:], bootstrapJCS)
	copy(bootstrapEnvelope[8+len(bootstrapJCS):], bootstrapSignature)
	envelopeDigest := sha256.Sum256(bootstrapEnvelope)
	if uint64(len(bootstrapEnvelope)) != context.ClusterTrustBootstrapEnvelopeBytes ||
		hex.EncodeToString(envelopeDigest[:]) != context.ClusterTrustBootstrapEnvelopeSHA {
		return PublicFixture{}, errors.New("fixture bootstrap envelope binding mismatch")
	}
	parsedBootstrap, err := ParseClusterBootstrapEnvelope(bootstrapEnvelope, nil, 0, [32]byte{})
	if err != nil {
		return PublicFixture{}, err
	}
	authorityJCS, err := CanonicalizeJCS(context.ClusterAuthorityManifest, 1<<20)
	if err != nil {
		return PublicFixture{}, err
	}
	authorityDigest := sha256.Sum256(authorityJCS)
	if uint64(len(authorityJCS)) != context.ClusterAuthorityManifestJCSBytes ||
		hex.EncodeToString(authorityDigest[:]) != context.ClusterAuthorityManifestJCSSHA ||
		context.ClusterAuthorityManifestJCSSHA != projection.AuthorityManifestSHA256 {
		return PublicFixture{}, errors.New("fixture authority manifest binding mismatch")
	}
	var authority struct {
		Schema                    string `json:"schema"`
		ClusterUUID               string `json:"cluster_uuid"`
		BootstrapEpoch            uint64 `json:"bootstrap_epoch"`
		BootstrapJCSSHA256        string `json:"bootstrap_jcs_sha256"`
		AuthorityEpoch            uint64 `json:"authority_epoch"`
		ValidFrom                 uint64 `json:"valid_from"`
		ValidUntil                uint64 `json:"valid_until"`
		PreviousDigest            string `json:"previous_digest"`
		TLSRootCertSHA256         string `json:"tls_root_cert_sha256"`
		TLSRootSPKISHA256         string `json:"tls_root_spki_sha256"`
		TLSIntermediateSPKISHA256 string `json:"tls_intermediate_spki_sha256"`
		MembershipKeyID           string `json:"membership_key_id"`
		MembershipPublicKey       string `json:"membership_ed25519_public_key"`
		RevocationKeyID           string `json:"revocation_key_id"`
		RevocationPublicKey       string `json:"revocation_ed25519_public_key"`
	}
	authorityDecoder := json.NewDecoder(bytes.NewReader(authorityJCS))
	authorityDecoder.DisallowUnknownFields()
	if err := authorityDecoder.Decode(&authority); err != nil {
		return PublicFixture{}, err
	}
	if authority.Schema != "tetra.actor.cluster-authority.v1" ||
		authority.ClusterUUID != projection.ClusterUUID ||
		authority.BootstrapEpoch != parsedBootstrap.Epoch ||
		authority.BootstrapJCSSHA256 != projection.BootstrapJCSSHA256 ||
		authority.AuthorityEpoch != projection.AuthorityEpoch ||
		authority.TLSRootCertSHA256 != bootstrap.TLSRootCertificateSHA256 ||
		authority.TLSRootSPKISHA256 != bootstrap.TLSRootSubjectPublicKeySHA256 {
		return PublicFixture{}, errors.New("fixture authority manifest profile mismatch")
	}
	authoritySignature, err := decodeCanonicalBase64(
		context.ClusterAuthorityManifestSignature, 64, 64,
	)
	if err != nil || !verifyDigestSignature(
		parsedBootstrap.PublicKey, "tetra.actor.cluster-authority.v1\x00",
		authorityDigest, authoritySignature,
	) {
		return PublicFixture{}, errors.New("fixture authority manifest signature mismatch")
	}
	intermediate, err := x509.ParseCertificate(projection.IntermediateDER)
	if err != nil {
		return PublicFixture{}, err
	}
	intermediateSPKI := sha256.Sum256(intermediate.RawSubjectPublicKeyInfo)
	if hex.EncodeToString(intermediateSPKI[:]) != authority.TLSIntermediateSPKISHA256 {
		return PublicFixture{}, errors.New("fixture intermediate SPKI binding mismatch")
	}
	membershipJCS, err := CanonicalizeJCS(context.MembershipSnapshot, 1<<20)
	if err != nil {
		return PublicFixture{}, err
	}
	membershipDigest := sha256.Sum256(membershipJCS)
	if uint64(len(membershipJCS)) != context.MembershipSnapshotJCSBytes ||
		hex.EncodeToString(membershipDigest[:]) != context.MembershipSnapshotJCSSHA {
		return PublicFixture{}, errors.New("fixture membership snapshot binding mismatch")
	}
	membershipPublic, err := hex.DecodeString(authority.MembershipPublicKey)
	membershipSignature, signatureErr := decodeCanonicalBase64(
		context.MembershipSnapshotSignature, 64, 64,
	)
	if err != nil || signatureErr != nil || len(membershipPublic) != ed25519.PublicKeySize ||
		!verifyDigestSignature(
			ed25519.PublicKey(membershipPublic), "tetra.actor.membership.v1\x00",
			membershipDigest, membershipSignature,
		) {
		return PublicFixture{}, errors.New("fixture membership signature mismatch")
	}
	if err := validateFixtureMembership(context.MembershipSnapshot, projection); err != nil {
		return PublicFixture{}, err
	}
	if err := verifyProjectionProof(projection, context.CertificateVerify.TranscriptHashSHA, context.CertificateVerify.MessageSHA); err != nil {
		return PublicFixture{}, err
	}
	digest, err := RecomputePublicBundleDigest(projection)
	if err != nil || digest != projection.PublicBundleDigest {
		return PublicFixture{}, errors.New("public bundle digest mismatch")
	}
	return PublicFixture{
		PublicBundleDigest:            projection.PublicBundleDigest,
		CertificateVerifyMessageBytes: context.CertificateVerify.MessageBytes,
		Projection:                    projection,
		RootCertificateDER:            rootDER,
		Context:                       PublicFixtureContext{ValidationTime: context.ValidationTime},
	}, nil
}

func verifyDigestSignature(
	public ed25519.PublicKey,
	domain string,
	digest [32]byte,
	signature []byte,
) bool {
	message := append([]byte(domain), digest[:]...)
	return ed25519.Verify(public, message, signature)
}

func validateFixtureMembership(raw json.RawMessage, projection PublicProjection) error {
	var membership struct {
		Schema         string `json:"schema"`
		ClusterUUID    string `json:"cluster_uuid"`
		Version        uint64 `json:"version"`
		ValidFrom      uint64 `json:"valid_from"`
		ValidUntil     uint64 `json:"valid_until"`
		AuthorityEpoch uint64 `json:"authority_epoch"`
		KeyID          string `json:"key_id"`
		Members        []struct {
			NodeID           uint32 `json:"node_id"`
			NodeEpoch        uint64 `json:"node_epoch"`
			SPIFFEURI        string `json:"spiffe_uri"`
			LeafSPKISHA256   string `json:"leaf_spki_sha256"`
			CapabilityDigest string `json:"capability_digest"`
			Status           string `json:"status"`
		} `json:"members"`
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&membership); err != nil {
		return err
	}
	expectedURI := fmt.Sprintf(
		"spiffe://tetra/cluster/%s/node/%d", projection.ClusterUUID, projection.NodeID,
	)
	if membership.Schema != "tetra.actor.membership.v1" ||
		membership.ClusterUUID != projection.ClusterUUID ||
		membership.Version != projection.MembershipVersion ||
		membership.AuthorityEpoch != projection.AuthorityEpoch ||
		len(membership.Members) != 1 ||
		membership.Members[0].NodeID != projection.NodeID ||
		membership.Members[0].NodeEpoch != projection.NodeEpoch ||
		membership.Members[0].SPIFFEURI != expectedURI ||
		membership.Members[0].LeafSPKISHA256 != projection.LeafSPKISHA256 ||
		membership.Members[0].Status != "ACTIVE" {
		return errors.New("fixture membership row mismatch")
	}
	return nil
}

func verifyProjectionProof(projection PublicProjection, transcriptHex, messageHex string) error {
	vectorID, _ := decodeHex32(projection.FixtureVectorIDSHA256)
	publicDigest, _ := decodeHex32(projection.PublicBundleDigest)
	spkiDigest, _ := decodeHex32(projection.LeafSPKISHA256)
	vectorHash := sha256.New()
	vectorHash.Write([]byte("tetra.node-tls-credential-public-vector-id.v1\x00"))
	vectorHash.Write([]byte{byte(projection.FixtureCaseID >> 24), byte(projection.FixtureCaseID >> 16), byte(projection.FixtureCaseID >> 8), byte(projection.FixtureCaseID)})
	vectorHash.Write(publicDigest[:])
	vectorHash.Write(spkiDigest[:])
	profile, _ := decodeHex32(projection.CredentialProfileSHA256)
	vectorHash.Write(profile[:])
	if !bytes.Equal(vectorHash.Sum(nil), vectorID[:]) {
		return errors.New("fixture vector ID mismatch")
	}
	transcript := sha256.New()
	transcript.Write([]byte("tetra.node-tls-credential-public-projection-pop.v1\x00"))
	transcript.Write(vectorID[:])
	transcript.Write(publicDigest[:])
	transcript.Write(spkiDigest[:])
	transcriptRaw := transcript.Sum(nil)
	if transcriptHex != "" && hex.EncodeToString(transcriptRaw) != transcriptHex {
		return errors.New("proof transcript mismatch")
	}
	message := append(bytes.Repeat([]byte{' '}, 64), []byte("TLS 1.3, server CertificateVerify")...)
	message = append(message, 0)
	message = append(message, transcriptRaw...)
	messageDigest := sha256.Sum256(message)
	if len(message) != 130 || (messageHex != "" && hex.EncodeToString(messageDigest[:]) != messageHex) {
		return errors.New("CertificateVerify message mismatch")
	}
	public, _ := decodeCanonicalBase64(projection.LeafSPKIEd25519Base64, 32, 32)
	signature, _ := decodeCanonicalBase64(projection.ProofOfPossessionBase64, 64, 64)
	if !ed25519.Verify(ed25519.PublicKey(public), message, signature) {
		return errors.New("proof of possession mismatch")
	}
	return nil
}

func decodeCanonicalBase64(value string, minimum, maximum int) ([]byte, error) {
	raw, err := base64.StdEncoding.Strict().DecodeString(value)
	if err != nil || len(raw) < minimum || len(raw) > maximum ||
		base64.StdEncoding.EncodeToString(raw) != value {
		return nil, fmt.Errorf("noncanonical base64")
	}
	return raw, nil
}
