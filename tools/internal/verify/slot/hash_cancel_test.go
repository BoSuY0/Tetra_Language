package slot

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"io"
	"testing"
)

func TestHashFileContentsHonorsCancellationAndIOErrors(t *testing.T) {
	readErr := errors.New("read failed")
	closeErr := errors.New("close failed")
	for _, tc := range []struct {
		name                           string
		cancelAt, wantBytes            int
		terminalErr, closeErr, wantErr error
	}{
		{"EOF with data", -1, 8, io.EOF, nil, nil},
		{"canceled before first read", 0, 0, io.EOF, nil, context.Canceled},
		{"canceled between reads", 4, 4, io.EOF, nil, context.Canceled},
		{"canceled with EOF", 8, 8, io.EOF, nil, context.Canceled},
		{"read error before close and cancellation", 8, 8, readErr, closeErr, readErr},
		{"close error before cancellation", 4, 4, io.EOF, closeErr, closeErr},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			if tc.cancelAt == 0 {
				cancel()
			}
			const input = "abcdefgh"
			var offset, closes int
			file := hashFixtureFile{
				read: func(p []byte) (int, error) {
					n := copy(p, input[offset:])
					offset += n
					if offset == tc.cancelAt {
						cancel()
					}
					if offset == len(input) {
						return n, tc.terminalErr
					}
					return n, nil
				},
				close: func() error { closes++; return tc.closeErr },
			}
			digest, err := hashFileContents(ctx, file, make([]byte, 4))
			if !errors.Is(err, tc.wantErr) || offset != tc.wantBytes || closes != 1 {
				t.Fatalf("error = %v, read %d bytes, closed %d times", err, offset, closes)
			}
			if tc.wantErr != nil {
				if digest != nil {
					t.Fatalf("failed read returned digest %x", digest)
				}
				return
			}
			want := sha256.Sum256([]byte(input))
			if !bytes.Equal(digest, want[:]) {
				t.Fatalf("digest = %x, want %x", digest, want)
			}
		})
	}
}

type hashFixtureFile struct {
	read  func([]byte) (int, error)
	close func() error
}

func (f hashFixtureFile) Read(p []byte) (int, error) { return f.read(p) }
func (f hashFixtureFile) Close() error               { return f.close() }
