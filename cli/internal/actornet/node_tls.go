package actornet

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"net"
	"os"
	"time"

	"tetra_language/compiler/actorwire"
)

type NodeTLS struct {
	id     uint16
	config *tls.Config
	crls   map[string][]*x509.RevocationList
}

type nodeSession struct {
	net.Conn
	expires time.Time
	epoch   int32
}

func LoadNodeTLS(certPath, keyPath, caPath, crlPath, serverName string) (*NodeTLS, error) {
	if certPath == "" || keyPath == "" || caPath == "" || crlPath == "" || serverName == "" {
		return nil, errors.New("actor node needs a key pair, broker CA, broker CRL, and server name")
	}
	cert, err := tls.LoadX509KeyPair(certPath, keyPath)
	if err != nil {
		return nil, fmt.Errorf("load actor node certificate: %w", err)
	}
	ca, err := os.ReadFile(caPath)
	if err != nil {
		return nil, fmt.Errorf("read actor broker CA: %w", err)
	}
	roots := x509.NewCertPool()
	if !roots.AppendCertsFromPEM(ca) {
		return nil, errors.New("actor broker CA bundle has no PEM certificates")
	}
	crls, err := os.ReadFile(crlPath)
	if err != nil {
		return nil, fmt.Errorf("read actor broker CRL: %w", err)
	}
	return newNodeTLS(cert, roots, crls, serverName)
}

func newNodeTLS(
	cert tls.Certificate, roots *x509.CertPool, crlBytes []byte, serverName string,
) (*NodeTLS, error) {
	if len(cert.Certificate) == 0 || cert.PrivateKey == nil || roots == nil || serverName == "" {
		return nil, errors.New("incomplete actor node TLS credentials")
	}
	leaf, err := x509.ParseCertificate(cert.Certificate[0])
	if err != nil {
		return nil, fmt.Errorf("parse actor node certificate: %w", err)
	}
	id, err := clientNodeID(leaf)
	if err != nil {
		return nil, err
	}
	crls, err := parseClientCRLs(crlBytes)
	if err != nil {
		return nil, err
	}
	return &NodeTLS{id: id, crls: crls, config: &tls.Config{
		Certificates: []tls.Certificate{cert},
		RootCAs:      roots.Clone(),
		ServerName:   serverName,
		MinVersion:   tls.VersionTLS13,
		MaxVersion:   tls.VersionTLS13,
	}}, nil
}

// dial registers exactly the identity from the node certificate.
func (node *NodeTLS) dial(
	ctx context.Context, address string,
) (*nodeSession, actorwire.Frame, error) {
	var empty actorwire.Frame
	var expires time.Time
	config := node.config.Clone()
	config.VerifyConnection = func(state tls.ConnectionState) error {
		err := errors.New("missing actor broker certificate chain with a separate issuer")
		now := time.Now()
		for _, chain := range state.VerifiedChains {
			if len(chain) < 2 {
				continue
			}
			expires, err = checkPeerChainCRLs(node.crls, chain, now, "actor broker")
			if err == nil {
				return nil
			}
		}
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	dialer := tls.Dialer{Config: config}
	conn, err := dialer.DialContext(ctx, "tcp", address)
	if err != nil {
		return nil, empty, err
	}
	ok := false
	defer func() {
		if !ok {
			_ = conn.Close()
		}
	}()
	deadline, _ := ctx.Deadline()
	if expires.Before(deadline) {
		deadline = expires
	}
	if err := conn.SetDeadline(deadline); err != nil {
		return nil, empty, err
	}
	// Wake registration if the caller stops before the handshake deadline.
	stop := context.AfterFunc(ctx, func() { _ = conn.Close() })
	defer stop()
	hello := actorwire.Frame{
		Type: actorwire.FrameHello, SourceNodeID: node.id, DestNodeID: node.id, SequenceID: 1,
		Tag: actorwire.RelayHelloTag,
	}
	if err := writeFrame(conn, hello); err != nil {
		return nil, empty, err
	}
	ack, err := readFrame(conn)
	if err != nil {
		return nil, empty, err
	}
	if ack.Type != actorwire.FrameHelloAck || ack.Status != actorwire.StatusOK ||
		ack.SourceNodeID != node.id || ack.DestNodeID != node.id || ack.SequenceID != hello.SequenceID ||
		len(ack.Payload) != 1 || ack.Payload[0] < 1 || ack.Payload[0] > 65535 {
		return nil, empty, errors.New("invalid actor broker registration")
	}
	if !stop() {
		return nil, empty, ctx.Err()
	}
	if err := conn.SetDeadline(expires); err != nil {
		return nil, empty, err
	}
	ok = true
	return &nodeSession{Conn: conn, expires: expires, epoch: ack.Payload[0]}, ack, nil
}
