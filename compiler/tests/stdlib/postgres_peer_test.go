package stdlib_test

import (
	"bytes"
	"crypto/tls"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"strings"
	"testing"
	"time"
)

// Exercise the same TLS, SCRAM and extended-query exchange on hosts without PostgreSQL.
func startPostgresWirePeer(t *testing.T, certificate tls.Certificate, password []byte) int {
	t.Helper()
	listener := localListener(t)
	deadline := time.Now().Add(20 * time.Second)
	if err := listener.SetDeadline(deadline); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	secret := bytes.Clone(password)
	go func() {
		defer clear(secret)
		done <- runPostgresWirePeer(listener, deadline, certificate, secret)
	}()
	t.Cleanup(func() {
		_ = listener.Close()
		if err := <-done; err != nil && !t.Failed() {
			t.Errorf("PostgreSQL wire peer: %v", err)
		}
	})
	return listener.Addr().(*net.TCPAddr).Port
}

func runPostgresWirePeer(
	listener net.Listener, deadline time.Time, certificate tls.Certificate, password []byte,
) error {
	raw, err := listener.Accept()
	if err != nil {
		return err
	}
	defer raw.Close()
	if err := raw.SetDeadline(deadline); err != nil {
		return err
	}
	if err := sslRequest(raw); err != nil {
		return err
	}
	if _, err := io.WriteString(raw, "S"); err != nil {
		return err
	}
	conn := tls.Server(raw, &tls.Config{
		Certificates: []tls.Certificate{certificate}, MinVersion: tls.VersionTLS13,
	})
	if err := authenticateSCRAM(conn, "", password); err != nil {
		return err
	}
	for i := range 3 {
		if err := serveRepeat(conn); err != nil {
			return fmt.Errorf("query %d: %w", i+1, err)
		}
		if err := serveDiscard(conn); err != nil {
			return fmt.Errorf("reset %d: %w", i+1, err)
		}
	}
	return nil
}

func boundTexts(part []byte) ([]byte, byte, error) {
	// Unnamed portal and statement, no format vector, exactly two text parameters.
	prefix := []byte{0, 0, 0, 0, 0, 2}
	if len(part) < len(prefix) || !bytes.HasPrefix(part, prefix) {
		return nil, 0, errors.New("expected a Bind with two text parameters")
	}
	part = part[len(prefix):]
	if len(part) < 4 {
		return nil, 0, errors.New("missing first parameter length")
	}
	nameSize := binary.BigEndian.Uint32(part)
	part = part[4:]
	if nameSize > 128 || len(part) < int(nameSize)+7 {
		return nil, 0, errors.New("invalid bound name length")
	}
	name := part[:nameSize]
	rest := part[nameSize:]
	if len(rest) != 7 || binary.BigEndian.Uint32(rest) != 1 || rest[5] != 0 || rest[6] != 0 {
		return nil, 0, errors.New("expected one repeat digit and text result format")
	}
	if rest[4] < '1' || rest[4] > '4' {
		return nil, 0, errors.New("repeat count is out of range")
	}
	return name, rest[4] - '0', nil
}

func pgFrame(dst []byte, kind byte, payload []byte) []byte {
	dst = append(dst, kind)
	dst = binary.BigEndian.AppendUint32(dst, uint32(len(payload)+4))
	return append(dst, payload...)
}

func readExtended(conn net.Conn, sql string) ([]byte, error) {
	parse, err := readPgBody(conn, 'P')
	if err != nil {
		return nil, err
	}
	if string(parse) != "\x00"+sql+"\x00\x00\x00" {
		return nil, errors.New("the query must keep SQL separate from its parameters")
	}
	bind, err := readPgBody(conn, 'B')
	if err != nil {
		return nil, err
	}
	for _, step := range []struct {
		kind byte
		data string
	}{{'D', "P\x00"}, {'E', "\x00\x00\x00\x00\x00"}, {'S', ""}} {
		packet, err := readPgBody(conn, step.kind)
		if err != nil {
			return nil, err
		}
		if string(packet) != step.data {
			return nil, fmt.Errorf("unexpected %q frame payload", step.kind)
		}
	}
	return bind, nil
}

func commandFrames() []byte {
	return pgFrame(pgFrame(nil, '1', nil), '2', nil)
}

func readyFrames(response []byte, tag string) []byte {
	response = pgFrame(response, 'C', []byte(tag+"\x00"))
	return pgFrame(response, 'Z', []byte{'I'})
}

func serveDiscard(conn net.Conn) error {
	bind, err := readExtended(conn, "DISCARD ALL")
	if err != nil {
		return err
	}
	if !bytes.Equal(bind, make([]byte, 8)) {
		return errors.New("expected a session reset with no parameters")
	}
	response := pgFrame(commandFrames(), 'n', nil)
	_, err = conn.Write(readyFrames(response, "DISCARD ALL"))
	return err
}

func serveRepeat(conn net.Conn) error {
	bind, err := readExtended(conn, "SELECT repeat($1::text, $2::integer)")
	if err != nil {
		return err
	}
	name, copies, err := boundTexts(bind)
	if err != nil {
		return err
	}
	description := append([]byte{0, 1}, "repeat\x00"...)
	description = binary.BigEndian.AppendUint32(description, 0)          // Table OID.
	description = binary.BigEndian.AppendUint16(description, 0)          // Column index.
	description = binary.BigEndian.AppendUint32(description, 25)         // Text type OID.
	description = binary.BigEndian.AppendUint16(description, 0xffff)     // Variable size.
	description = binary.BigEndian.AppendUint32(description, 0xffffffff) // Modifier.
	description = binary.BigEndian.AppendUint16(description, 0)          // Text format.
	result := strings.Repeat(string(name), int(copies))
	row := binary.BigEndian.AppendUint32([]byte{0, 1}, uint32(len(result)))
	row = append(row, result...)
	response := pgFrame(commandFrames(), 'T', description)
	response = pgFrame(response, 'D', row)
	_, err = conn.Write(readyFrames(response, "SELECT 1"))
	return err
}
