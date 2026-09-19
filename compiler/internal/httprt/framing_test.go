package httprt

import (
	"errors"
	"strconv"
	"testing"
)

func TestHTTPParsersRejectAmbiguousFraming(t *testing.T) {
	cases := []struct {
		name, headers string
		want          error
	}{
		{"conflicting-lengths", "Content-Length: 0\r\nContent-Length: 5", ErrMalformedHeader},
		{"identical-lengths", "Content-Length: 5\r\nContent-Length: 5", ErrMalformedHeader},
		{"mixed-case", "Content-Length: 0\r\ncontent-length: 5", ErrMalformedHeader},
		{"empty-length", "Content-Length:", ErrMalformedHeader},
		{"signed-length", "Content-Length: +5", ErrMalformedHeader},
		{"length-list", "Content-Length: 0, 5", ErrMalformedHeader},
		{"overflow", "Content-Length: 25000000000000000000", ErrMalformedHeader},
		{"length-and-te", "Content-Length: 0\r\nTransfer-Encoding: identity", ErrMalformedHeader},
		{"te-and-length", "Transfer-Encoding: identity\r\nContent-Length: 0", ErrMalformedHeader},
		{"duplicate-te", "Transfer-Encoding: identity\r\nTransfer-Encoding: identity",
			ErrMalformedHeader},
		{"hidden-chunked", "Transfer-Encoding: identity\r\nTransfer-Encoding: chunked",
			ErrMalformedHeader},
		{"empty-te", "Transfer-Encoding:", ErrUnsupportedTransferEncoding},
		{"chunked", "Transfer-Encoding: chunked", ErrUnsupportedTransferEncoding},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			raw := []byte("POST / HTTP/1.1\r\nHost: local\r\n" + tc.headers + "\r\n\r\nHELLO")
			_, consumed, err := ParseRequest(raw, Limits{})
			if !errors.Is(err, tc.want) || consumed != 0 {
				t.Fatalf("ordinary parser: consumed=%d err=%v, want %v", consumed, err, tc.want)
			}
			_, consumed, _, err = ParseRequestView(raw, Limits{}, make([]HeaderView, 0, 8))
			if !errors.Is(err, tc.want) || consumed != 0 {
				t.Fatalf("view parser: consumed=%d err=%v, want %v", consumed, err, tc.want)
			}
		})
	}
}

func TestHTTPParsersKeepValidFramingAndPipelinedBoundaries(t *testing.T) {
	for _, header := range []string{"Content-Length: 5", "content-length: 005"} {
		raw := []byte("POST / HTTP/1.1\r\n" + header + "\r\n\r\nHELLOGET / HTTP/1.1\r\n\r\n")
		want := len(raw) - len("GET / HTTP/1.1\r\n\r\n")
		req, n, err := ParseRequest(raw, Limits{})
		if err != nil || n != want || string(req.Body) != "HELLO" {
			t.Fatalf("ordinary parser: consumed=%d body=%q err=%v", n, req.Body, err)
		}
		view, n, _, err := ParseRequestView(raw, Limits{}, make([]HeaderView, 0, 8))
		if err != nil || n != want || string(view.Body) != "HELLO" {
			t.Fatalf("view parser: consumed=%d body=%q err=%v", n, view.Body, err)
		}
	}
}

func TestHTTPParsersDoNotOverflowBodyEnd(t *testing.T) {
	maxInt := int(^uint(0) >> 1)
	raw := []byte("POST / HTTP/1.1\r\nContent-Length: " + strconv.Itoa(maxInt) + "\r\n\r\n")
	limits := Limits{MaxBodyBytes: maxInt}
	if _, _, err := ParseRequest(raw, limits); !errors.Is(err, ErrIncomplete) {
		t.Fatalf("ordinary parser: %v", err)
	}
	if _, _, _, err := ParseRequestView(raw, limits, nil); !errors.Is(err, ErrIncomplete) {
		t.Fatalf("view parser: %v", err)
	}
}
