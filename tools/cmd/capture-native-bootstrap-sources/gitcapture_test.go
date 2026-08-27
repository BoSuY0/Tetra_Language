package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"net/http"
	"testing"
)

type readErrorCloser struct {
	err    error
	closed bool
}

func (reader *readErrorCloser) Read([]byte) (int, error) { return 0, reader.err }

func (reader *readErrorCloser) Close() error {
	reader.closed = true
	return nil
}

func TestGitObservedBodyCloseDrainsResponse(t *testing.T) {
	payload := []byte("001e# service=git-upload-pack\n0000")
	transport := &gitObservationTransport{sourceID: "source"}
	body := &gitObservedBody{
		ReadCloser: io.NopCloser(bytes.NewReader(payload)),
		owner:      transport,
		identity:   &connectionIdentity{},
		transport:  &http.Transport{},
		status:     http.StatusOK,
		hasher:     sha256.New(),
	}
	prefix := make([]byte, 8)
	if _, err := io.ReadFull(body, prefix); err != nil {
		t.Fatalf("read prefix: %v", err)
	}

	if err := body.Close(); err != nil {
		t.Fatalf("close partially read body: %v", err)
	}
	rows := transport.observations()
	if len(rows) != 1 {
		t.Fatalf("observation count = %d, want 1", len(rows))
	}
	if got := rows[0]["received_bytes"]; got != uint64(len(payload)) {
		t.Fatalf("received_bytes = %v, want %d", got, len(payload))
	}
	expectedDigest := sha256.Sum256(payload)
	if got := rows[0]["received_sha256"]; got != hex.EncodeToString(expectedDigest[:]) {
		t.Fatalf("received_sha256 = %v, want %s", got, hex.EncodeToString(expectedDigest[:]))
	}
}

func TestGitObservedBodyCloseRejectsOversizedResponse(t *testing.T) {
	body := &gitObservedBody{
		ReadCloser: io.NopCloser(bytes.NewReader([]byte("x"))),
		owner:      &gitObservationTransport{sourceID: "source"},
		identity:   &connectionIdentity{},
		transport:  &http.Transport{},
		status:     http.StatusOK,
		hasher:     sha256.New(),
		bytes:      aggregateByteLimit,
	}

	err := body.Close()
	if err == nil || err.Error() != "Git smart-HTTP response body exceeds byte limit" {
		t.Fatalf("close oversized body error = %v", err)
	}
}

func TestGitObservedBodyCloseRejectsDrainReadError(t *testing.T) {
	sentinel := errors.New("read failed")
	reader := &readErrorCloser{err: sentinel}
	body := &gitObservedBody{
		ReadCloser: reader,
		owner:      &gitObservationTransport{sourceID: "source"},
		identity:   &connectionIdentity{},
		transport:  &http.Transport{},
		status:     http.StatusOK,
		hasher:     sha256.New(),
	}

	if err := body.Close(); !errors.Is(err, sentinel) {
		t.Fatalf("close body read error = %v, want %v", err, sentinel)
	}
	if !reader.closed {
		t.Fatal("body was not closed after drain read error")
	}
}
