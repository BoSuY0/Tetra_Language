package trustbootstrap

import (
	"bytes"
	"crypto/ed25519"
	"crypto/sha256"
	"crypto/x509"
	"encoding/asn1"
	"encoding/hex"
	"errors"
	"fmt"
	"math/big"
	"net/url"
	"strconv"
	"time"
)

var (
	oidBasicConstraints = asn1.ObjectIdentifier{2, 5, 29, 19}
	oidKeyUsage         = asn1.ObjectIdentifier{2, 5, 29, 15}
	oidExtendedKeyUsage = asn1.ObjectIdentifier{2, 5, 29, 37}
	oidSubjectAltName   = asn1.ObjectIdentifier{2, 5, 29, 17}
	oidSubjectKeyID     = asn1.ObjectIdentifier{2, 5, 29, 14}
	oidAuthorityKeyID   = asn1.ObjectIdentifier{2, 5, 29, 35}
)

func DeriveSerial(domain string, publicInput []byte) []byte {
	digest := sha256.Sum256(append([]byte(domain), publicInput...))
	result := append([]byte(nil), digest[:16]...)
	result[0] = (result[0] & 0x7f) | 0x01
	return result
}

func ValidateFrozenCertificateChain(
	rootDER, intermediateDER, leafDER []byte,
	clusterUUID string,
	nodeID uint32,
	validationUnix uint64,
) error {
	if nodeID == 0 {
		return errors.New("node ID is zero")
	}
	if _, err := ParseCanonicalUUIDv4(clusterUUID); err != nil {
		return err
	}
	root, err := x509.ParseCertificate(rootDER)
	if err != nil {
		return err
	}
	intermediate, err := x509.ParseCertificate(intermediateDER)
	if err != nil {
		return err
	}
	leaf, err := x509.ParseCertificate(leafDER)
	if err != nil {
		return err
	}
	if err := validateCertificateProfile(root, "root"); err != nil {
		return err
	}
	if err := validateCertificateProfile(intermediate, "intermediate"); err != nil {
		return err
	}
	if err := validateCertificateProfile(leaf, "leaf"); err != nil {
		return err
	}
	if !bytes.Equal(root.RawIssuer, root.RawSubject) ||
		!bytes.Equal(intermediate.RawIssuer, root.RawSubject) ||
		!bytes.Equal(leaf.RawIssuer, intermediate.RawSubject) ||
		len(leaf.RawSubject) != 2 || leaf.RawSubject[0] != 0x30 || leaf.RawSubject[1] != 0 {
		return errors.New("certificate name chain mismatch")
	}
	if root.Subject.CommonName != "Tetra Actor TLS Root v1" ||
		len(root.Subject.Names) != 1 ||
		intermediate.Subject.CommonName != "Tetra Actor TLS Intermediate v1" ||
		len(intermediate.Subject.Names) != 1 ||
		len(leaf.Subject.Names) != 0 {
		return errors.New("certificate subject profile mismatch")
	}
	if !bytes.Equal(root.AuthorityKeyId, root.SubjectKeyId) ||
		!bytes.Equal(intermediate.AuthorityKeyId, root.SubjectKeyId) ||
		!bytes.Equal(leaf.AuthorityKeyId, intermediate.SubjectKeyId) {
		return errors.New("certificate authority key identifier mismatch")
	}
	if err := root.CheckSignatureFrom(root); err != nil {
		return err
	}
	if err := intermediate.CheckSignatureFrom(root); err != nil {
		return err
	}
	if err := leaf.CheckSignatureFrom(intermediate); err != nil {
		return err
	}
	roots := x509.NewCertPool()
	roots.AddCert(root)
	intermediates := x509.NewCertPool()
	intermediates.AddCert(intermediate)
	if _, err := leaf.Verify(x509.VerifyOptions{
		Roots: roots, Intermediates: intermediates,
		CurrentTime: time.Unix(int64(validationUnix), 0),
		KeyUsages:   []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth, x509.ExtKeyUsageClientAuth},
	}); err != nil {
		return err
	}
	expectedURI := "spiffe://tetra/cluster/" + clusterUUID + "/node/" + strconv.FormatUint(uint64(nodeID), 10)
	if len(leaf.URIs) != 1 || leaf.URIs[0].String() != expectedURI ||
		len(leaf.DNSNames) != 0 || len(leaf.IPAddresses) != 0 || len(leaf.EmailAddresses) != 0 {
		return errors.New("leaf SAN profile mismatch")
	}
	if _, err := url.ParseRequestURI(expectedURI); err != nil {
		return err
	}
	if root.NotAfter.Sub(root.NotBefore) > 10*366*24*time.Hour ||
		intermediate.NotAfter.Sub(intermediate.NotBefore) > 30*24*time.Hour ||
		leaf.NotAfter.Sub(leaf.NotBefore) > 24*time.Hour ||
		root.NotBefore.After(intermediate.NotBefore) || root.NotAfter.Before(intermediate.NotAfter) ||
		intermediate.NotBefore.After(leaf.NotBefore) || intermediate.NotAfter.Before(leaf.NotAfter) {
		return errors.New("certificate lifetime profile mismatch")
	}
	return nil
}

func validateCertificateProfile(certificate *x509.Certificate, role string) error {
	if certificate.Version != 3 || certificate.SignatureAlgorithm != x509.PureEd25519 ||
		certificate.PublicKeyAlgorithm != x509.Ed25519 ||
		len(certificate.Signature) != ed25519.SignatureSize ||
		certificate.SerialNumber.Sign() <= 0 || len(certificate.SerialNumber.Bytes()) != 16 ||
		certificate.SerialNumber.Cmp(new(big.Int).SetBytes(certificate.SerialNumber.Bytes())) != 0 {
		return fmt.Errorf("%s certificate algorithm/profile mismatch", role)
	}
	var expected []asn1.ObjectIdentifier
	switch role {
	case "root", "intermediate":
		expected = []asn1.ObjectIdentifier{
			oidBasicConstraints, oidKeyUsage, oidSubjectKeyID, oidAuthorityKeyID,
		}
		pathLength := 1
		if role == "intermediate" {
			pathLength = 0
		}
		if !certificate.IsCA || !certificate.BasicConstraintsValid ||
			certificate.MaxPathLen != pathLength ||
			certificate.KeyUsage != x509.KeyUsageCertSign|x509.KeyUsageCRLSign ||
			len(certificate.ExtKeyUsage) != 0 || len(certificate.URIs) != 0 {
			return fmt.Errorf("%s CA constraints mismatch", role)
		}
	case "leaf":
		expected = []asn1.ObjectIdentifier{
			oidBasicConstraints, oidKeyUsage, oidExtendedKeyUsage,
			oidSubjectAltName, oidSubjectKeyID, oidAuthorityKeyID,
		}
		if certificate.IsCA || !certificate.BasicConstraintsValid ||
			certificate.KeyUsage != x509.KeyUsageDigitalSignature ||
			len(certificate.ExtKeyUsage) != 2 ||
			certificate.ExtKeyUsage[0] != x509.ExtKeyUsageServerAuth ||
			certificate.ExtKeyUsage[1] != x509.ExtKeyUsageClientAuth {
			return errors.New("leaf constraints mismatch")
		}
	default:
		return errors.New("unknown certificate role")
	}
	if len(certificate.Extensions) != len(expected) {
		return fmt.Errorf("%s extension count mismatch", role)
	}
	for index, extension := range certificate.Extensions {
		if !extension.Id.Equal(expected[index]) {
			return fmt.Errorf("%s extension order mismatch", role)
		}
		shouldCritical := index < 2
		if role == "leaf" {
			shouldCritical = index < 4
		}
		if extension.Critical != shouldCritical {
			return fmt.Errorf("%s extension criticality mismatch", role)
		}
	}
	spkiDigest := sha256.Sum256(certificate.RawSubjectPublicKeyInfo)
	if !bytes.Equal(certificate.SubjectKeyId, spkiDigest[:]) {
		return fmt.Errorf("%s subject key identifier mismatch", role)
	}
	return nil
}

func certificateDigest(certificate []byte) string {
	digest := sha256.Sum256(certificate)
	return hex.EncodeToString(digest[:])
}
