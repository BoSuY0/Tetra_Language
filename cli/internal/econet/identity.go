package econet

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"math/big"
	"os"
	"path/filepath"
	"time"
)

// One trust domain per generation. The CA key never leaves the supervisor.
func identities(dir string, nodes []string) (*tls.Config, error) {
	pub, key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return nil, err
	}
	start := time.Now().Add(-time.Minute)
	end := start.Add(2 * time.Hour)
	root := &x509.Certificate{
		SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "Tetra local mesh"},
		NotBefore: start, NotAfter: end, IsCA: true, BasicConstraintsValid: true,
		KeyUsage: x509.KeyUsageCertSign | x509.KeyUsageCRLSign,
	}
	raw, err := x509.CreateCertificate(rand.Reader, root, root, pub, key)
	if err != nil {
		return nil, err
	}
	ca, err := x509.ParseCertificate(raw)
	if err != nil {
		return nil, err
	}
	crl, err := x509.CreateRevocationList(rand.Reader, &x509.RevocationList{
		Number: big.NewInt(1), ThisUpdate: start, NextUpdate: end,
	}, ca, key)
	if err != nil {
		return nil, err
	}
	client := &tls.Config{MinVersion: tls.VersionTLS13, RootCAs: x509.NewCertPool()}
	client.RootCAs.AddCert(ca)
	for i, name := range append([]string{"control"}, nodes...) {
		pub, priv, err := ed25519.GenerateKey(rand.Reader)
		if err != nil {
			return nil, err
		}
		leaf := &x509.Certificate{
			SerialNumber: big.NewInt(int64(i + 2)), DNSNames: []string{name + ".mesh"},
			NotBefore: start, NotAfter: end, KeyUsage: x509.KeyUsageDigitalSignature,
			ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth, x509.ExtKeyUsageServerAuth},
		}
		cert, err := x509.CreateCertificate(rand.Reader, leaf, ca, pub, key)
		if err != nil {
			return nil, err
		}
		if i == 0 {
			client.Certificates = []tls.Certificate{{Certificate: [][]byte{cert}, PrivateKey: priv}}
			continue
		}
		path := filepath.Join(dir, name)
		if err := os.Mkdir(path, 0700); err != nil {
			return nil, err
		}
		pk, err := x509.MarshalPKCS8PrivateKey(priv)
		if err != nil {
			return nil, err
		}
		for file, block := range map[string]*pem.Block{
			"node.pem": {Type: "CERTIFICATE", Bytes: cert},
			"node.key": {Type: "PRIVATE KEY", Bytes: pk},
			"ca.pem":   {Type: "CERTIFICATE", Bytes: raw},
			"crl.pem":  {Type: "X509 CRL", Bytes: crl},
		} {
			if err := os.WriteFile(filepath.Join(path, file), pem.EncodeToMemory(block), 0600); err != nil {
				return nil, err
			}
		}
	}
	return client, nil
}
