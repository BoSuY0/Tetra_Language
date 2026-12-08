package actornet

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"fmt"
	"math/big"
	"net"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"tetra_language/compiler/actorwire"
)

type actorTestPKI struct {
	broker  *BrokerTLS
	roots   *x509.CertPool
	clients map[uint16]tls.Certificate
	crl     []byte
}

var getActorTestPKI = sync.OnceValues(buildActorTestPKI)

func buildActorTestPKI() (*actorTestPKI, error) {
	now := time.Now()
	ca, err := issueActorTestCert(&x509.Certificate{
		SerialNumber:          big.NewInt(1),
		Subject:               pkix.Name{CommonName: "actor broker test CA"},
		NotBefore:             now.Add(-time.Hour),
		NotAfter:              now.Add(time.Hour),
		KeyUsage:              x509.KeyUsageCertSign | x509.KeyUsageCRLSign,
		BasicConstraintsValid: true,
		IsCA:                  true,
	}, tls.Certificate{})
	if err != nil {
		return nil, err
	}
	server, err := issueActorTestCert(&x509.Certificate{
		SerialNumber: big.NewInt(2),
		NotBefore:    now.Add(-time.Hour),
		NotAfter:     now.Add(time.Hour),
		KeyUsage:     x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		IPAddresses:  []net.IP{net.ParseIP("127.0.0.1")},
	}, ca)
	if err != nil {
		return nil, err
	}
	clients := make(map[uint16]tls.Certificate)
	for _, id := range []uint16{1, 2, 3, 7} {
		tmpl := &x509.Certificate{
			SerialNumber: big.NewInt(int64(id) + 10),
			NotBefore:    now.Add(-time.Hour),
			NotAfter:     now.Add(time.Hour),
			KeyUsage:     x509.KeyUsageDigitalSignature,
			ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth},
		}
		if id == 2 {
			tmpl.Subject.CommonName = "tetra-node-2"
		} else {
			tmpl.URIs = []*url.URL{{Scheme: "urn", Opaque: fmt.Sprintf("tetra:actor-node:%d", id)}}
		}
		clients[id], err = issueActorTestCert(tmpl, ca)
		if err != nil {
			return nil, err
		}
	}
	crl, err := x509.CreateRevocationList(rand.Reader, &x509.RevocationList{
		Number:     big.NewInt(1),
		ThisUpdate: now.Add(-time.Minute),
		NextUpdate: now.Add(time.Hour),
		RevokedCertificateEntries: []x509.RevocationListEntry{{
			SerialNumber:   clients[3].Leaf.SerialNumber,
			RevocationTime: now.Add(-time.Minute),
		}},
	}, ca.Leaf, ca.PrivateKey.(ed25519.PrivateKey))
	if err != nil {
		return nil, err
	}
	roots := x509.NewCertPool()
	roots.AddCert(ca.Leaf)
	broker, err := newBrokerTLS(server, roots, crl)
	if err != nil {
		return nil, err
	}
	return &actorTestPKI{broker: broker, roots: roots, clients: clients, crl: crl}, nil
}

func issueActorTestCert(tmpl *x509.Certificate, issuer tls.Certificate) (tls.Certificate, error) {
	pub, key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return tls.Certificate{}, err
	}
	if issuer.Leaf == nil {
		issuer.Leaf, issuer.PrivateKey = tmpl, key
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, issuer.Leaf, pub, issuer.PrivateKey)
	if err != nil {
		return tls.Certificate{}, err
	}
	leaf, err := x509.ParseCertificate(der)
	if err != nil {
		return tls.Certificate{}, err
	}
	return tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key, Leaf: leaf}, nil
}

func mustActorTestPKI(t *testing.T) *actorTestPKI {
	t.Helper()
	pki, err := getActorTestPKI()
	if err != nil {
		t.Fatal(err)
	}
	return pki
}

func (pki *actorTestPKI) clientTLS(nodeID uint16) *tls.Config {
	config := &tls.Config{RootCAs: pki.roots, MinVersion: tls.VersionTLS13}
	if cert, ok := pki.clients[nodeID]; ok {
		config.Certificates = []tls.Certificate{cert}
	}
	return config
}

func TestNodeTLSRegistersNewMembershipEpoch(t *testing.T) {
	pki := mustActorTestPKI(t)
	broker, stop := startTestBroker(t, Config{Addr: "127.0.0.1:0"})
	defer stop()
	node, err := newNodeTLS(pki.clients[2], pki.roots, pki.crl, "127.0.0.1")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	first, welcome, err := node.dial(ctx, broker.Addr())
	if err != nil {
		t.Fatal(err)
	}
	if welcome.Payload[0] != 1 {
		t.Errorf("first authenticated epoch = %d, want 1", welcome.Payload[0])
	}
	_ = first.Close()
	ticker := time.NewTicker(5 * time.Millisecond)
	defer ticker.Stop()
	for len(broker.Members()) != 0 {
		select {
		case <-ticker.C:
		case <-ctx.Done():
			t.Fatal("closed actor session remained registered")
		}
	}
	second, welcome, err := node.dial(ctx, broker.Addr())
	if err != nil {
		t.Fatal(err)
	}
	defer second.Close()
	members := broker.Members()
	if welcome.Payload[0] != 2 || len(members) != 1 || members[0] != (Member{NodeID: 2, Epoch: 2}) {
		t.Fatalf("resumed welcome: %#v, membership: %#v", welcome, members)
	}
}

func TestBrokerMonitorRouteRequiresLivePeerEpoch(t *testing.T) {
	pki := mustActorTestPKI(t)
	broker, stop := startTestBroker(t, Config{Addr: "127.0.0.1:0"})
	defer stop()
	ctx, cancel := context.WithTimeout(t.Context(), 4*time.Second)
	defer cancel()
	dial := func(id uint16) *nodeSession {
		t.Helper()
		node, err := newNodeTLS(pki.clients[id], pki.roots, pki.crl, "127.0.0.1")
		if err != nil {
			t.Fatal(err)
		}
		session, _, err := node.dial(ctx, broker.Addr())
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = session.Close() })
		return session
	}
	source, subject := dial(1), dial(2)
	if up := readTestFrame(t, source); up.Type != actorwire.FrameMemberUp ||
		up.SourceNodeID != 2 || len(up.Payload) != 1 || up.Payload[0] != subject.epoch {
		t.Fatalf("subject membership = %+v", up)
	}
	if up := readTestFrame(t, subject); up.Type != actorwire.FrameMemberUp || up.SourceNodeID != 1 {
		t.Fatalf("owner membership = %+v", up)
	}
	watch := actorwire.Frame{
		Type: actorwire.FrameMonitorCreate, SourceNodeID: 1, DestNodeID: 2,
		SequenceID: 19, ActorID: 3, Status: subject.epoch<<16 | 9,
	}
	writeTestFrame(t, source, watch)
	routed := watch
	routed.Status = source.epoch<<16 | 9
	assertFrame(t, readTestFrame(t, subject), routed)
	down := actorwire.Frame{
		Type: actorwire.FrameMonitorDown, SourceNodeID: 2, DestNodeID: 1,
		SequenceID: 19, ActorID: 3, Status: source.epoch<<16 | 9, Payload: []int32{-123456},
	}
	writeTestFrame(t, subject, down)
	down.Status = subject.epoch<<16 | 9
	assertFrame(t, readTestFrame(t, source), down)

	_ = subject.Close()
	if left := readTestFrame(t, source); left.Type != actorwire.FrameMemberDown ||
		left.SourceNodeID != 2 {
		t.Fatalf("subject departure = %+v", left)
	}
	replacement := dial(2)
	if up := readTestFrame(t, source); up.Type != actorwire.FrameMemberUp ||
		replacement.epoch <= subject.epoch {
		t.Fatalf("replacement membership = %+v, epoch %d", up, replacement.epoch)
	}
	writeTestFrame(t, source, watch)
	assertFrame(t, readTestFrame(t, source), actorwire.Frame{
		Type: actorwire.FrameNodeDown, SourceNodeID: 2, DestNodeID: 1,
		SequenceID: 19, ActorID: 3, Tag: int32(actorwire.FrameMonitorCreate),
		Status: actorwire.StatusNodeUnavailable,
	})
	if report := broker.Report(); report.RoutedFrames != 2 || report.DroppedFrames != 1 {
		t.Fatalf("monitor route totals = routed %d, dropped %d",
			report.RoutedFrames, report.DroppedFrames)
	}
}

func TestBrokerRequiresMutualTLS(t *testing.T) {
	if broker, err := NewBroker(Config{}); err == nil {
		_ = broker.Close()
		t.Fatal("broker started without TLS configuration")
	}
	pki := mustActorTestPKI(t)
	tests := []struct {
		name   string
		config *tls.Config
		status string
	}{
		{"plaintext", nil, "first record does not look like a TLS handshake"},
		{"no client certificate", pki.clientTLS(0), "client didn't provide a certificate"},
		{"revoked client certificate", pki.clientTLS(3), "revoked actor client certificate"},
		{"TLS 1.2", pki.clientTLS(1), "unsupported versions"},
	}
	tests[3].config.MinVersion = tls.VersionTLS12
	tests[3].config.MaxVersion = tls.VersionTLS12
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			broker, stop := startTestBroker(t, Config{})
			defer stop()
			if test.config == nil {
				conn, err := net.DialTimeout("tcp", broker.Addr(), time.Second)
				if err != nil {
					t.Fatal(err)
				}
				defer conn.Close()
				if _, err := conn.Write([]byte("plaintext")); err != nil {
					t.Fatal(err)
				}
			} else {
				conn, err := tls.DialWithDialer(
					&net.Dialer{Timeout: time.Second}, "tcp", broker.Addr(), test.config,
				)
				if err == nil {
					defer conn.Close()
				}
			}
			waitForBrokerReport(t, broker, func(report Report) bool {
				return strings.Contains(report.LastError, test.status) && report.ConnectedNodes == 0
			})
		})
	}
}

func TestBrokerBindsRegistrationToCertificate(t *testing.T) {
	broker, stop := startTestBroker(t, Config{})
	defer stop()
	conn := dialTestNode(t, broker.Addr(), 1)
	defer conn.Close()
	writeTestFrame(t, conn, actorwire.Frame{
		Type: actorwire.FrameHello, SourceNodeID: 2, DestNodeID: 2,
	})
	got := readTestFrame(t, conn)
	if got.Type != actorwire.FrameError || got.Status != actorwire.StatusDecodeError {
		t.Fatalf("registration response = %+v, want identity rejection", got)
	}
	if report := broker.Report(); report.ConnectedNodes != 0 || report.RoutedFrames != 0 {
		t.Fatalf("mismatched node reached routing: %+v", report)
	}
}
