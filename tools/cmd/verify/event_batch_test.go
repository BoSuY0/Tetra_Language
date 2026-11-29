package main

import (
	"bufio"
	"bytes"
	"io"
	"os"
	"path/filepath"
	"testing"

	"tetra_language/tools/internal/verify/answer"
)

func TestReadyEventBatchDoesNotWaitForTheNextRecord(t *testing.T) {
	for _, tc := range []struct {
		data, want string
		eof        bool
		advance    int
	}{
		{"fail\nhalf", "fail\n", false, 5},
		{"a\nb\n", "a\nb\n", false, 4},
		{"half", "", false, 0},
		{"last", "last\n", true, 4},
		{"", "", true, 0},
	} {
		n, token, err := readyEventBatch([]byte(tc.data), tc.eof)
		if err != nil || n != tc.advance || string(token) != tc.want {
			t.Fatalf("split %q: n=%d token=%q err=%v", tc.data, n, token, err)
		}
	}
}

func TestBatchWriteErrorPreventsLiveFailure(t *testing.T) {
	path := filepath.Join(t.TempDir(), "events")
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	stream := resultStream{f: f, digest: answer.NewStream(path, func(answer.Failure) {
		t.Error("announced a failure from a failed write")
	})}
	stream.write([]byte("{\"Action\":\"fail\",\"Package\":\"example\"}\n"))
	if stream.firstErr == nil {
		t.Fatal("lost write error")
	}
}

// Measures durable logging, not the test bodies. Use a disk-backed TMPDIR.
func BenchmarkDurableResultStream(b *testing.B) {
	data := bytes.Repeat([]byte(`{"Action":"output","Package":"example","Output":"PASS\n"}`+"\n"), 512)
	for _, batch := range []bool{false, true} {
		name := "per-event"
		if batch {
			name = "available-batch"
		}
		b.Run(name, func(b *testing.B) {
			path := filepath.Join(b.TempDir(), "results.jsonl")
			f, err := os.Create(path)
			if err != nil {
				b.Fatal(err)
			}
			defer f.Close()
			b.ResetTimer()
			for range b.N {
				stream := resultStream{f: f, digest: answer.NewStream(path, nil)}
				scanner := bufio.NewScanner(bytes.NewReader(data))
				scanner.Buffer(make([]byte, 32<<10), 4<<20)
				if batch {
					scanner.Split(readyEventBatch)
				}
				for scanner.Scan() {
					token := scanner.Bytes()
					if !batch {
						token = append(bytes.Clone(token), '\n')
					}
					stream.write(token)
				}
				if scanner.Err() != nil || stream.firstErr != nil {
					b.Fatal(scanner.Err(), stream.firstErr)
				}
			}
			b.StopTimer()
			if size, err := f.Seek(0, io.SeekEnd); err != nil || size != int64(b.N)*int64(len(data)) {
				b.Fatalf("incomplete stream: %d bytes, %v", size, err)
			}
		})
	}
}
