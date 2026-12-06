package actornet

import (
	"bytes"
	"crypto/tls"
	"crypto/x509"
	"encoding/asn1"
	"encoding/pem"
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"tetra_language/compiler/actorwire"
)

type BrokerTLS struct {
	config *tls.Config
	crls   map[string][]*x509.RevocationList
}

func LoadBrokerTLS(certPath, keyPath, caPath, crlPath string) (*BrokerTLS, error) {
	if certPath == "" || keyPath == "" || caPath == "" || crlPath == "" {
		return nil, errors.New("actor broker needs --tls-cert, --tls-key, --client-ca and --client-crl")
	}
	cert, err := tls.LoadX509KeyPair(certPath, keyPath)
	if err != nil {
		return nil, fmt.Errorf("load actor broker certificate: %w", err)
	}
	caPEM, err := os.ReadFile(caPath)
	if err != nil {
		return nil, fmt.Errorf("read actor client CA bundle: %w", err)
	}
	roots := x509.NewCertPool()
	if !roots.AppendCertsFromPEM(caPEM) {
		return nil, errors.New("actor client CA bundle has no PEM certificates")
	}
	crlBytes, err := os.ReadFile(crlPath)
	if err != nil {
		return nil, fmt.Errorf("read actor client revocation lists: %w", err)
	}
	return newBrokerTLS(cert, roots, crlBytes)
}

func newBrokerTLS(cert tls.Certificate, roots *x509.CertPool, crlBytes []byte) (*BrokerTLS, error) {
	if len(cert.Certificate) == 0 || cert.PrivateKey == nil || roots == nil {
		return nil, errors.New("actor broker mTLS requires a server key pair and client CA bundle")
	}
	crls, err := parseClientCRLs(crlBytes)
	if err != nil {
		return nil, err
	}
	return &BrokerTLS{
		config: &tls.Config{
			Certificates:           []tls.Certificate{cert},
			ClientAuth:             tls.RequireAndVerifyClientCert,
			ClientCAs:              roots.Clone(),
			MinVersion:             tls.VersionTLS13,
			MaxVersion:             tls.VersionTLS13,
			SessionTicketsDisabled: true,
		},
		crls: crls,
	}, nil
}

func parseClientCRLs(raw []byte) (map[string][]*x509.RevocationList, error) {
	lists := make(map[string][]*x509.RevocationList)
	add := func(der []byte) error {
		list, err := x509.ParseRevocationList(der)
		if err != nil {
			return fmt.Errorf("parse actor client CRL: %w", err)
		}
		if list.Number == nil || list.Number.Sign() < 0 || !list.NextUpdate.After(list.ThisUpdate) {
			return errors.New("actor client CRL must have a number and validity interval")
		}
		for _, ext := range list.Extensions {
			// Delta and distribution-point CRLs do not cover the whole issuer.
			if ext.Critical || ext.Id.String() == "2.5.29.27" || ext.Id.String() == "2.5.29.28" {
				return errors.New("actor client CRL must be a complete, direct CRL")
			}
		}
		for _, revoked := range list.RevokedCertificateEntries {
			for _, ext := range revoked.Extensions {
				if ext.Critical || ext.Id.String() == "2.5.29.29" {
					return errors.New("actor client CRL has an unsupported entry extension")
				}
			}
		}
		issuer := string(list.RawIssuer)
		lists[issuer] = append(lists[issuer], list)
		return nil
	}

	if !bytes.HasPrefix(bytes.TrimSpace(raw), []byte("-----BEGIN ")) {
		if err := add(raw); err != nil {
			return nil, err
		}
		return lists, nil
	}
	for len(bytes.TrimSpace(raw)) != 0 {
		block, rest := pem.Decode(raw)
		if block == nil || block.Type != "X509 CRL" || len(block.Headers) != 0 {
			return nil, errors.New("actor client CRL bundle must contain X509 CRL PEM blocks")
		}
		if err := add(block.Bytes); err != nil {
			return nil, err
		}
		raw = rest
	}
	return lists, nil
}

var subjectAltNameOID = asn1.ObjectIdentifier{2, 5, 29, 17}

func clientNodeID(cert *x509.Certificate) (uint16, error) {
	if cert.IsCA {
		return 0, errors.New("actor node certificate must be an end entity")
	}
	const dnsPrefix, uriPrefix = "tetra-node-", "urn:tetra:actor-node:"
	var nodeID uint16
	add := func(name, prefix string) error {
		suffix, ok := strings.CutPrefix(name, prefix)
		if !ok {
			return nil
		}
		id, err := strconv.ParseUint(suffix, 10, 16)
		if err != nil || id == 0 || id > actorwire.MaxNodeID || strconv.FormatUint(id, 10) != suffix {
			return errors.New("invalid actor node identity in client certificate")
		}
		if nodeID != 0 && nodeID != uint16(id) {
			return errors.New("conflicting actor node identities in client certificate")
		}
		nodeID = uint16(id)
		return nil
	}

	hasSAN := false
	for _, ext := range cert.Extensions {
		hasSAN = hasSAN || ext.Id.Equal(subjectAltNameOID)
	}
	for _, name := range cert.DNSNames {
		if err := add(strings.ToLower(name), dnsPrefix); err != nil {
			return 0, err
		}
	}
	for _, uri := range cert.URIs {
		if err := add(uri.String(), uriPrefix); err != nil {
			return 0, err
		}
	}
	if !hasSAN {
		if err := add(cert.Subject.CommonName, dnsPrefix); err != nil {
			return 0, err
		}
	}
	if nodeID == 0 {
		return 0, errors.New("client certificate does not identify an actor node")
	}
	return nodeID, nil
}

func (auth *BrokerTLS) verifyPeer(state tls.ConnectionState) (uint16, time.Time, error) {
	if len(state.PeerCertificates) == 0 {
		return 0, time.Time{}, errors.New("missing actor node certificate")
	}
	node, err := clientNodeID(state.PeerCertificates[0])
	if err != nil {
		return 0, time.Time{}, err
	}
	now := time.Now()
	err = errors.New("missing actor node certificate chain with a separate issuer")
	for _, chain := range state.VerifiedChains {
		if len(chain) < 2 {
			continue
		}
		var expires time.Time
		expires, err = auth.checkChainCRLs(chain, now)
		if err == nil {
			return node, expires, nil
		}
	}
	return 0, time.Time{}, err
}

func (auth *BrokerTLS) checkChainCRLs(chain []*x509.Certificate, now time.Time) (time.Time, error) {
	return checkPeerChainCRLs(auth.crls, chain, now, "actor client")
}

func checkPeerChainCRLs(
	crls map[string][]*x509.RevocationList, chain []*x509.Certificate, now time.Time, peer string,
) (time.Time, error) {
	expires := chain[len(chain)-1].NotAfter
	for i, cert := range chain[:len(chain)-1] {
		issuer := chain[i+1]
		var latest *x509.RevocationList
		for _, list := range crls[string(issuer.RawSubject)] {
			if !bytes.Equal(list.AuthorityKeyId, issuer.SubjectKeyId) ||
				list.CheckSignatureFrom(issuer) != nil {
				continue
			}
			if latest == nil || list.Number.Cmp(latest.Number) > 0 {
				latest = list
			} else if list.Number.Cmp(latest.Number) == 0 && !bytes.Equal(list.Raw, latest.Raw) {
				return time.Time{}, fmt.Errorf("conflicting CRLs for %s certificate issuer", peer)
			}
		}
		if latest == nil || now.Before(latest.ThisUpdate) || !now.Before(latest.NextUpdate) {
			return time.Time{}, fmt.Errorf("%s certificate issuer has no current signed CRL", peer)
		}
		for _, revoked := range latest.RevokedCertificateEntries {
			if cert.SerialNumber.Cmp(revoked.SerialNumber) == 0 {
				return time.Time{}, fmt.Errorf("revoked %s certificate", peer)
			}
		}
		if cert.NotAfter.Before(expires) {
			expires = cert.NotAfter
		}
		if latest.NextUpdate.Before(expires) {
			expires = latest.NextUpdate
		}
	}
	return expires, nil
}
