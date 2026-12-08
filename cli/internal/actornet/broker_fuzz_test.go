package actornet

import (
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"strings"
	"testing"

	"tetra_language/compiler/actorwire"
)

func FuzzBrokerCertificateNodeID(f *testing.F) {
	f.Add("tetra-node-1", false)
	f.Add("TETRA-NODE-127", false)
	f.Add("localhost", false)
	f.Add("tetra-node-1", true)

	f.Fuzz(func(t *testing.T, name string, ca bool) {
		cert := &x509.Certificate{DNSNames: []string{name}, IsCA: ca}
		id, err := clientNodeID(cert)
		if err == nil && (ca || id == 0 || id > actorwire.MaxNodeID ||
			strings.ToLower(name) != fmt.Sprintf("tetra-node-%d", id)) {
			t.Fatalf("accepted certificate without the canonical node identity: %d", id)
		}
		broker := BrokerTLS{}
		state := tls.ConnectionState{PeerCertificates: []*x509.Certificate{cert}}
		if id, _, err := broker.verifyPeer(state); err == nil || id != 0 {
			t.Fatalf("accepted an unverified peer: node %d", id)
		}
	})
}
