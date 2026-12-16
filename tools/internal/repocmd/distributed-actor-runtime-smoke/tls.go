package command

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"fmt"
	"math/big"
	"net"
	"os"
	"path/filepath"
	"time"
)

type smokeCA struct {
	cert   *x509.Certificate
	key    ed25519.PrivateKey
	roots  *x509.CertPool
	serial int64
}

func (r *smokeRunner) credential(name string) string {
	return filepath.Join(r.workDir, name)
}

func (r *smokeRunner) initTLS() error {
	pub, key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return err
	}
	now := time.Now()
	ca := &x509.Certificate{
		SerialNumber: big.NewInt(1),
		Subject:      pkix.Name{CommonName: "Actor smoke CA"},
		NotBefore:    now.Add(-time.Minute), NotAfter: now.Add(time.Hour),
		IsCA: true, BasicConstraintsValid: true,
		KeyUsage: x509.KeyUsageCertSign | x509.KeyUsageCRLSign,
	}
	raw, err := x509.CreateCertificate(rand.Reader, ca, ca, pub, key)
	if err != nil {
		return err
	}
	ca, err = x509.ParseCertificate(raw)
	if err != nil {
		return err
	}
	r.ca = smokeCA{ca, key, x509.NewCertPool(), 1}
	r.ca.roots.AddCert(ca)
	crl, err := x509.CreateRevocationList(rand.Reader, &x509.RevocationList{
		Number: big.NewInt(1), ThisUpdate: ca.NotBefore, NextUpdate: ca.NotAfter,
	}, ca, key)
	if err != nil {
		return err
	}
	if err := os.WriteFile(r.credential("crl"), crl, 0600); err != nil {
		return err
	}
	if err := r.writePEM("ca", "CERTIFICATE", raw); err != nil {
		return err
	}
	for id, name := range []string{"broker", "node"} {
		pair, err := r.ca.issue(uint16(id))
		if err != nil {
			return err
		}
		key, err := x509.MarshalPKCS8PrivateKey(pair.PrivateKey)
		if err != nil {
			return err
		}
		if err := r.writePEM(name+".key", "PRIVATE KEY", key); err != nil {
			return err
		}
		if err := r.writePEM(name+".crt", "CERTIFICATE", pair.Certificate[0]); err != nil {
			return err
		}
	}
	return nil
}

func (r *smokeRunner) writePEM(name, kind string, raw []byte) error {
	data := pem.EncodeToMemory(&pem.Block{Type: kind, Bytes: raw})
	return os.WriteFile(r.credential(name), data, 0600)
}

func (ca *smokeCA) issue(id uint16) (tls.Certificate, error) {
	pub, key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return tls.Certificate{}, err
	}
	ca.serial++
	leaf := &x509.Certificate{
		SerialNumber: big.NewInt(ca.serial),
		NotBefore:    ca.cert.NotBefore, NotAfter: ca.cert.NotAfter,
		KeyUsage: x509.KeyUsageDigitalSignature,
	}
	if id == 0 {
		leaf.IPAddresses = []net.IP{net.IPv4(127, 0, 0, 1)}
		leaf.ExtKeyUsage = []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}
	} else {
		leaf.DNSNames = []string{fmt.Sprintf("tetra-node-%d", id)}
		leaf.ExtKeyUsage = []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth}
	}
	raw, err := x509.CreateCertificate(rand.Reader, leaf, ca.cert, pub, ca.key)
	if err != nil {
		return tls.Certificate{}, err
	}
	return tls.Certificate{Certificate: [][]byte{raw}, PrivateKey: key}, nil
}

func (r *smokeRunner) dialPeer(id uint16) (net.Conn, error) {
	pair, err := r.ca.issue(id)
	if err != nil {
		return nil, err
	}
	dialer := &net.Dialer{Timeout: 2 * time.Second}
	return tls.DialWithDialer(dialer, "tcp", r.broker.addr, &tls.Config{
		RootCAs: r.ca.roots, Certificates: []tls.Certificate{pair},
		MinVersion: tls.VersionTLS13,
	})
}
