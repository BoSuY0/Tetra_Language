package trustbootstrap

import (
	"bytes"
	"crypto/ed25519"
	"crypto/sha256"
	"crypto/x509"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"unicode/utf16"

	"tetra_language/internal/strictjson"
)

const (
	ClusterBootstrapMaximumBytes = 16_384
	PrivacyBootstrapMaximumBytes = 4_096
)

var (
	clusterPriorDomain     = []byte("tetra.actor.cluster-trust-bootstrap.v1/prior\x00")
	clusterSuccessorDomain = []byte("tetra.actor.cluster-trust-bootstrap.v1/successor\x00")
	privacyPriorDomain     = []byte("tetra.privacy.trust-bootstrap.v1/prior\x00")
	privacySuccessorDomain = []byte("tetra.privacy.trust-bootstrap.v1/successor\x00")
)

type clusterBootstrap struct {
	Schema                        string `json:"schema"`
	ClusterUUID                   string `json:"cluster_uuid"`
	BootstrapEpoch                uint64 `json:"bootstrap_epoch"`
	ValidFrom                     uint64 `json:"valid_from"`
	ValidUntil                    uint64 `json:"valid_until"`
	PreviousJCSSHA256             string `json:"previous_jcs_sha256"`
	AuthorityRootKeyID            string `json:"authority_root_key_id"`
	AuthorityRootEd25519PublicKey string `json:"authority_root_ed25519_public_key"`
	TLSRootCertificateDERBase64   string `json:"tls_root_cert_der_base64"`
	TLSRootCertificateSHA256      string `json:"tls_root_cert_sha256"`
	TLSRootSubjectPublicKeySHA256 string `json:"tls_root_spki_sha256"`
}

type ParsedBootstrap struct {
	Epoch       uint64
	JCSSHA256   [32]byte
	PreviousJCS [32]byte
	KeyID       [32]byte
	DomainUUID  [16]byte
	PublicKey   ed25519.PublicKey
}

type privacyBootstrap struct {
	Schema                      string `json:"schema"`
	PrivacyDomainUUID           string `json:"privacy_domain_uuid"`
	BootstrapEpoch              uint64 `json:"bootstrap_epoch"`
	ValidFrom                   uint64 `json:"valid_from"`
	ValidUntil                  uint64 `json:"valid_until"`
	PreviousJCSSHA256           string `json:"previous_jcs_sha256"`
	PrivacyRootKeyID            string `json:"privacy_root_key_id"`
	PrivacyRootEd25519PublicKey string `json:"privacy_root_ed25519_public_key"`
}

type KeyDomain struct {
	Name   string
	Public []byte
	KeyID  [32]byte
}

func CanonicalizeJCS(raw []byte, maximum int) ([]byte, error) {
	if len(raw) == 0 || len(raw) > maximum || bytes.Contains(raw, []byte{'\r'}) ||
		bytes.HasPrefix(raw, []byte{0xef, 0xbb, 0xbf}) {
		return nil, errors.New("JCS input violates byte bounds")
	}
	limits := strictjson.DefaultLimits()
	limits.MaxInputBytes = maximum
	if err := strictjson.Validate(raw, limits); err != nil {
		return nil, err
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	var value any
	if err := decoder.Decode(&value); err != nil {
		return nil, err
	}
	var output bytes.Buffer
	if err := writeCanonicalJSON(&output, value); err != nil {
		return nil, err
	}
	if output.Len() > maximum {
		return nil, errors.New("canonical JSON exceeds byte bound")
	}
	return output.Bytes(), nil
}

func writeCanonicalJSON(output *bytes.Buffer, value any) error {
	switch current := value.(type) {
	case nil:
		output.WriteString("null")
	case bool:
		if current {
			output.WriteString("true")
		} else {
			output.WriteString("false")
		}
	case string:
		encoded, _ := json.Marshal(current)
		output.Write(encoded)
	case json.Number:
		text := current.String()
		if bytes.ContainsAny([]byte(text), ".eE") {
			return errors.New("floating-point JSON numbers are forbidden")
		}
		number, err := strconv.ParseUint(text, 10, 53)
		if err != nil || strconv.FormatUint(number, 10) != text {
			return errors.New("JSON integer is not canonical interoperable u53")
		}
		output.WriteString(text)
	case []any:
		output.WriteByte('[')
		for index, item := range current {
			if index != 0 {
				output.WriteByte(',')
			}
			if err := writeCanonicalJSON(output, item); err != nil {
				return err
			}
		}
		output.WriteByte(']')
	case map[string]any:
		keys := make([]string, 0, len(current))
		for key := range current {
			keys = append(keys, key)
		}
		sort.Slice(keys, func(left, right int) bool {
			return utf16Less(keys[left], keys[right])
		})
		output.WriteByte('{')
		for index, key := range keys {
			if index != 0 {
				output.WriteByte(',')
			}
			encoded, _ := json.Marshal(key)
			output.Write(encoded)
			output.WriteByte(':')
			if err := writeCanonicalJSON(output, current[key]); err != nil {
				return err
			}
		}
		output.WriteByte('}')
	default:
		return fmt.Errorf("unsupported JSON value %T", value)
	}
	return nil
}

func utf16Less(left, right string) bool {
	a := utf16.Encode([]rune(left))
	b := utf16.Encode([]rune(right))
	for index := 0; index < len(a) && index < len(b); index++ {
		if a[index] != b[index] {
			return a[index] < b[index]
		}
	}
	return len(a) < len(b)
}

func ParseClusterBootstrapEnvelope(
	envelope []byte,
	acceptedPrior ed25519.PublicKey,
	acceptedEpoch uint64,
	acceptedDigest [32]byte,
) (ParsedBootstrap, error) {
	if len(envelope) < 8 {
		return ParsedBootstrap{}, errors.New("bootstrap envelope truncated")
	}
	jcsBytes := int(readU32(envelope[0:4]))
	priorBytes := int(readU16(envelope[4:6]))
	successorBytes := int(readU16(envelope[6:8]))
	if jcsBytes < 1 || jcsBytes > ClusterBootstrapMaximumBytes ||
		successorBytes != ed25519.SignatureSize ||
		(priorBytes != 0 && priorBytes != ed25519.SignatureSize) ||
		len(envelope) != 8+jcsBytes+priorBytes+successorBytes {
		return ParsedBootstrap{}, errors.New("bootstrap envelope layout mismatch")
	}
	jcs := envelope[8 : 8+jcsBytes]
	canonical, err := CanonicalizeJCS(jcs, ClusterBootstrapMaximumBytes)
	if err != nil || !bytes.Equal(jcs, canonical) {
		return ParsedBootstrap{}, errors.New("bootstrap document is not canonical JCS")
	}
	var document clusterBootstrap
	decoder := json.NewDecoder(bytes.NewReader(jcs))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&document); err != nil {
		return ParsedBootstrap{}, err
	}
	if document.Schema != "tetra.actor.cluster-trust-bootstrap.v1" ||
		document.BootstrapEpoch == 0 || document.ValidFrom >= document.ValidUntil ||
		document.ValidUntil-document.ValidFrom > 10*366*24*60*60 {
		return ParsedBootstrap{}, errors.New("bootstrap document profile mismatch")
	}
	domainUUID, err := ParseCanonicalUUIDv4(document.ClusterUUID)
	if err != nil {
		return ParsedBootstrap{}, err
	}
	previous, err := decodeHex32(document.PreviousJCSSHA256)
	if err != nil {
		return ParsedBootstrap{}, err
	}
	publicRaw, err := hex.DecodeString(document.AuthorityRootEd25519PublicKey)
	if err != nil || len(publicRaw) != ed25519.PublicKeySize ||
		hex.EncodeToString(publicRaw) != document.AuthorityRootEd25519PublicKey {
		return ParsedBootstrap{}, errors.New("authority public key is not canonical")
	}
	keyID := sha256.Sum256(append(append(
		[]byte("tetra.key-id.cluster-offline-authority-root.v1"), 0), publicRaw...))
	if hex.EncodeToString(keyID[:]) != document.AuthorityRootKeyID {
		return ParsedBootstrap{}, errors.New("authority key ID mismatch")
	}
	if err := validateClusterTLSRoot(document, ed25519.PublicKey(publicRaw)); err != nil {
		return ParsedBootstrap{}, err
	}
	digest := sha256.Sum256(jcs)
	signingInput := append(append([]byte(nil), clusterSuccessorDomain...), digest[:]...)
	successorAt := 8 + jcsBytes + priorBytes
	if !ed25519.Verify(ed25519.PublicKey(publicRaw), signingInput, envelope[successorAt:]) {
		return ParsedBootstrap{}, errors.New("successor possession signature mismatch")
	}
	if document.BootstrapEpoch == 1 {
		if priorBytes != 0 || acceptedEpoch != 0 || previous != ([32]byte{}) {
			return ParsedBootstrap{}, errors.New("epoch-one bootstrap transition mismatch")
		}
	} else {
		if priorBytes != ed25519.SignatureSize || len(acceptedPrior) != ed25519.PublicKeySize ||
			acceptedEpoch+1 != document.BootstrapEpoch || acceptedDigest != previous {
			return ParsedBootstrap{}, errors.New("bootstrap rotation floor mismatch")
		}
		priorInput := append(append([]byte(nil), clusterPriorDomain...), digest[:]...)
		priorAt := 8 + jcsBytes
		if !ed25519.Verify(acceptedPrior, priorInput, envelope[priorAt:priorAt+priorBytes]) {
			return ParsedBootstrap{}, errors.New("prior signature mismatch")
		}
	}
	return ParsedBootstrap{
		Epoch:       document.BootstrapEpoch,
		JCSSHA256:   digest,
		PreviousJCS: previous,
		KeyID:       keyID,
		DomainUUID:  domainUUID,
		PublicKey:   append(ed25519.PublicKey(nil), publicRaw...),
	}, nil
}

func ParsePrivacyBootstrapEnvelope(
	envelope []byte,
	acceptedPrior ed25519.PublicKey,
	acceptedEpoch uint64,
	acceptedDigest [32]byte,
) (ParsedBootstrap, error) {
	jcs, priorSignature, successorSignature, err := splitBootstrapEnvelope(
		envelope, PrivacyBootstrapMaximumBytes,
	)
	if err != nil {
		return ParsedBootstrap{}, err
	}
	var document privacyBootstrap
	decoder := json.NewDecoder(bytes.NewReader(jcs))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&document); err != nil {
		return ParsedBootstrap{}, err
	}
	if document.Schema != "tetra.privacy.trust-bootstrap.v1" ||
		document.BootstrapEpoch == 0 || document.ValidFrom >= document.ValidUntil ||
		document.ValidUntil-document.ValidFrom > 10*366*24*60*60 {
		return ParsedBootstrap{}, errors.New("privacy bootstrap document profile mismatch")
	}
	domainUUID, err := ParseCanonicalUUIDv4(document.PrivacyDomainUUID)
	if err != nil {
		return ParsedBootstrap{}, err
	}
	previous, err := decodeHex32(document.PreviousJCSSHA256)
	if err != nil {
		return ParsedBootstrap{}, err
	}
	publicRaw, err := hex.DecodeString(document.PrivacyRootEd25519PublicKey)
	if err != nil || len(publicRaw) != ed25519.PublicKeySize ||
		hex.EncodeToString(publicRaw) != document.PrivacyRootEd25519PublicKey {
		return ParsedBootstrap{}, errors.New("privacy root public key is not canonical")
	}
	keyID := sha256.Sum256(append(append(
		[]byte("tetra.key-id.privacy-offline-root.v1"), 0), publicRaw...))
	if hex.EncodeToString(keyID[:]) != document.PrivacyRootKeyID {
		return ParsedBootstrap{}, errors.New("privacy root key ID mismatch")
	}
	digest := sha256.Sum256(jcs)
	successorInput := append(append([]byte(nil), privacySuccessorDomain...), digest[:]...)
	if !ed25519.Verify(ed25519.PublicKey(publicRaw), successorInput, successorSignature) {
		return ParsedBootstrap{}, errors.New("privacy successor signature mismatch")
	}
	if document.BootstrapEpoch == 1 {
		if len(priorSignature) != 0 || acceptedEpoch != 0 || previous != ([32]byte{}) {
			return ParsedBootstrap{}, errors.New("privacy epoch-one transition mismatch")
		}
	} else {
		if len(priorSignature) != ed25519.SignatureSize ||
			len(acceptedPrior) != ed25519.PublicKeySize ||
			acceptedEpoch+1 != document.BootstrapEpoch || acceptedDigest != previous {
			return ParsedBootstrap{}, errors.New("privacy rotation floor mismatch")
		}
		priorInput := append(append([]byte(nil), privacyPriorDomain...), digest[:]...)
		if !ed25519.Verify(acceptedPrior, priorInput, priorSignature) {
			return ParsedBootstrap{}, errors.New("privacy prior signature mismatch")
		}
	}
	return ParsedBootstrap{
		Epoch: document.BootstrapEpoch, JCSSHA256: digest, PreviousJCS: previous,
		KeyID: keyID, DomainUUID: domainUUID,
		PublicKey: append(ed25519.PublicKey(nil), publicRaw...),
	}, nil
}

func ParseAnchoredClusterBootstrap(
	envelope []byte,
	state AnchorState,
) (ParsedBootstrap, error) {
	if state.Kind != AnchorCluster {
		return ParsedBootstrap{}, errors.New("cluster anchor kind mismatch")
	}
	jcs, _, successor, err := splitBootstrapEnvelope(envelope, ClusterBootstrapMaximumBytes)
	if err != nil {
		return ParsedBootstrap{}, err
	}
	var document clusterBootstrap
	decoder := json.NewDecoder(bytes.NewReader(jcs))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&document); err != nil {
		return ParsedBootstrap{}, err
	}
	result, err := validateAnchoredPublicRoot(
		jcs, successor, state, document.Schema,
		"tetra.actor.cluster-trust-bootstrap.v1",
		document.ClusterUUID, document.BootstrapEpoch,
		document.PreviousJCSSHA256,
		document.AuthorityRootKeyID,
		document.AuthorityRootEd25519PublicKey,
		"tetra.key-id.cluster-offline-authority-root.v1",
		clusterSuccessorDomain,
	)
	if err != nil {
		return ParsedBootstrap{}, err
	}
	if err := validateClusterTLSRoot(document, result.PublicKey); err != nil {
		return ParsedBootstrap{}, err
	}
	return result, nil
}

func ParseAnchoredPrivacyBootstrap(
	envelope []byte,
	state AnchorState,
) (ParsedBootstrap, error) {
	if state.Kind != AnchorPrivacy {
		return ParsedBootstrap{}, errors.New("privacy anchor kind mismatch")
	}
	jcs, _, successor, err := splitBootstrapEnvelope(envelope, PrivacyBootstrapMaximumBytes)
	if err != nil {
		return ParsedBootstrap{}, err
	}
	var document privacyBootstrap
	decoder := json.NewDecoder(bytes.NewReader(jcs))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&document); err != nil {
		return ParsedBootstrap{}, err
	}
	return validateAnchoredPublicRoot(
		jcs, successor, state, document.Schema,
		"tetra.privacy.trust-bootstrap.v1",
		document.PrivacyDomainUUID, document.BootstrapEpoch,
		document.PreviousJCSSHA256,
		document.PrivacyRootKeyID,
		document.PrivacyRootEd25519PublicKey,
		"tetra.key-id.privacy-offline-root.v1",
		privacySuccessorDomain,
	)
}

func validateAnchoredPublicRoot(
	jcs, successor []byte,
	state AnchorState,
	schema, expectedSchema, uuid string,
	epoch uint64,
	previousHex, keyIDHex, publicHex, keyDomain string,
	successorDomain []byte,
) (ParsedBootstrap, error) {
	digest := sha256.Sum256(jcs)
	previous, err := decodeHex32(previousHex)
	if err != nil {
		return ParsedBootstrap{}, err
	}
	if schema != expectedSchema || epoch != state.BootstrapEpoch ||
		digest != state.BootstrapJCSSHA256 || previous != state.PreviousJCSSHA256 {
		return ParsedBootstrap{}, errors.New("bootstrap differs from persistent anchor")
	}
	domainUUID, err := ParseCanonicalUUIDv4(uuid)
	if err != nil {
		return ParsedBootstrap{}, err
	}
	publicRaw, err := hex.DecodeString(publicHex)
	if err != nil || len(publicRaw) != ed25519.PublicKeySize ||
		hex.EncodeToString(publicRaw) != publicHex {
		return ParsedBootstrap{}, errors.New("anchored root public key is not canonical")
	}
	keyID := sha256.Sum256(append(append([]byte(keyDomain), 0), publicRaw...))
	if hex.EncodeToString(keyID[:]) != keyIDHex {
		return ParsedBootstrap{}, errors.New("anchored root key ID mismatch")
	}
	signingInput := append(append([]byte(nil), successorDomain...), digest[:]...)
	if !ed25519.Verify(ed25519.PublicKey(publicRaw), signingInput, successor) {
		return ParsedBootstrap{}, errors.New("anchored successor possession signature mismatch")
	}
	return ParsedBootstrap{
		Epoch: epoch, JCSSHA256: digest, PreviousJCS: previous,
		KeyID: keyID, DomainUUID: domainUUID,
		PublicKey: append(ed25519.PublicKey(nil), publicRaw...),
	}, nil
}

func validateClusterTLSRoot(document clusterBootstrap, authorityPublic ed25519.PublicKey) error {
	rootDER, err := decodeCanonicalBase64(document.TLSRootCertificateDERBase64, 1, 4096)
	if err != nil {
		return err
	}
	rootDigest := sha256.Sum256(rootDER)
	if hex.EncodeToString(rootDigest[:]) != document.TLSRootCertificateSHA256 {
		return errors.New("TLS root certificate digest mismatch")
	}
	root, err := x509.ParseCertificate(rootDER)
	if err != nil {
		return err
	}
	if err := validateCertificateProfile(root, "root"); err != nil {
		return err
	}
	if err := root.CheckSignatureFrom(root); err != nil {
		return err
	}
	spkiDigest := sha256.Sum256(root.RawSubjectPublicKeyInfo)
	if hex.EncodeToString(spkiDigest[:]) != document.TLSRootSubjectPublicKeySHA256 {
		return errors.New("TLS root SPKI digest mismatch")
	}
	tlsPublic, ok := root.PublicKey.(ed25519.PublicKey)
	if !ok || bytes.Equal(tlsPublic, authorityPublic) {
		return errors.New("TLS root is not distinct Ed25519 key material")
	}
	return nil
}

func splitBootstrapEnvelope(envelope []byte, maximum int) ([]byte, []byte, []byte, error) {
	if len(envelope) < 8 {
		return nil, nil, nil, errors.New("bootstrap envelope truncated")
	}
	jcsBytes := int(readU32(envelope[0:4]))
	priorBytes := int(readU16(envelope[4:6]))
	successorBytes := int(readU16(envelope[6:8]))
	if jcsBytes < 1 || jcsBytes > maximum || successorBytes != ed25519.SignatureSize ||
		(priorBytes != 0 && priorBytes != ed25519.SignatureSize) ||
		len(envelope) != 8+jcsBytes+priorBytes+successorBytes {
		return nil, nil, nil, errors.New("bootstrap envelope layout mismatch")
	}
	jcs := envelope[8 : 8+jcsBytes]
	canonical, err := CanonicalizeJCS(jcs, maximum)
	if err != nil || !bytes.Equal(jcs, canonical) {
		return nil, nil, nil, errors.New("bootstrap document is not canonical JCS")
	}
	priorAt := 8 + jcsBytes
	return jcs, envelope[priorAt : priorAt+priorBytes], envelope[priorAt+priorBytes:], nil
}

func ValidateDistinctKeyDomains(domains []KeyDomain) error {
	seenNames := make(map[string]struct{}, len(domains))
	seenMaterial := make(map[string]string, len(domains))
	seenIDs := make(map[[32]byte]string, len(domains))
	for _, domain := range domains {
		if domain.Name == "" || len(domain.Public) == 0 {
			return errors.New("key domain is incomplete")
		}
		if _, found := seenNames[domain.Name]; found {
			return errors.New("duplicate key domain")
		}
		if prior, found := seenMaterial[string(domain.Public)]; found {
			return fmt.Errorf("key material reused by %s and %s", prior, domain.Name)
		}
		if prior, found := seenIDs[domain.KeyID]; found {
			return fmt.Errorf("key ID reused by %s and %s", prior, domain.Name)
		}
		seenNames[domain.Name] = struct{}{}
		seenMaterial[string(domain.Public)] = domain.Name
		seenIDs[domain.KeyID] = domain.Name
	}
	return nil
}

func readU16(raw []byte) uint16 { return uint16(raw[0])<<8 | uint16(raw[1]) }
func readU32(raw []byte) uint32 {
	return uint32(raw[0])<<24 | uint32(raw[1])<<16 | uint32(raw[2])<<8 | uint32(raw[3])
}

func decodeHex32(value string) ([32]byte, error) {
	var result [32]byte
	raw, err := hex.DecodeString(value)
	if err != nil || len(raw) != len(result) || hex.EncodeToString(raw) != value {
		return result, errors.New("expected canonical lowercase SHA-256")
	}
	copy(result[:], raw)
	return result, nil
}
