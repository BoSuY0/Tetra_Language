package main

import (
	"bufio"
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"sync"
	"time"

	"tetra_language/internal/strictjson"
)

type cacheRequest struct {
	ID       int64  `json:"ID"`
	Command  string `json:"Command"`
	ActionID []byte `json:"ActionID,omitempty"`
	OutputID []byte `json:"OutputID,omitempty"`
	BodySize int64  `json:"BodySize,omitempty"`
}

type cacheResponse struct {
	ID            int64      `json:"ID"`
	Err           string     `json:"Err,omitempty"`
	KnownCommands []string   `json:"KnownCommands,omitempty"`
	Miss          bool       `json:"Miss,omitempty"`
	OutputID      []byte     `json:"OutputID,omitempty"`
	Size          int64      `json:"Size,omitempty"`
	Time          *time.Time `json:"Time,omitempty"`
	DiskPath      string     `json:"DiskPath,omitempty"`
}

func main() {
	var dirFlag string
	var maxMiB int64
	var printDir bool
	flag.StringVar(&dirFlag, "dir", "", "cache directory (default: /dev/shm/tetra-gocache-<uid>)")
	flag.Int64Var(&maxMiB, "max-mib", -1, "max cache size in MiB (0 disables LRU trim)")
	flag.BoolVar(&printDir, "print-dir", false, "print resolved cache directory and exit")
	flag.Parse()

	dir, onShm, err := resolveCacheDir(dirFlag)
	if err != nil {
		fmt.Fprintf(os.Stderr, "tetra-gocacheprog: %v\n", err)
		os.Exit(1)
	}
	if printDir {
		fmt.Println(dir)
		return
	}
	maxBytes, err := resolveMaxBytes(maxMiB)
	if err != nil {
		fmt.Fprintf(os.Stderr, "tetra-gocacheprog: %v\n", err)
		os.Exit(1)
	}
	store, err := newCacheStore(dir, maxBytes, onShm)
	if err != nil {
		fmt.Fprintf(os.Stderr, "tetra-gocacheprog: init store: %v\n", err)
		os.Exit(1)
	}
	if err := serve(os.Stdin, os.Stdout, store); err != nil {
		fmt.Fprintf(os.Stderr, "tetra-gocacheprog: %v\n", err)
		os.Exit(1)
	}
}

func readNonEmptyLine(br *bufio.Reader) ([]byte, error) {
	for {
		line, err := br.ReadBytes('\n')
		trimmed := bytes.TrimSpace(line)
		if len(trimmed) > 0 {
			if err != nil && !errors.Is(err, io.EOF) {
				return nil, err
			}
			return trimmed, nil
		}
		if err != nil {
			return nil, err
		}
	}
}

func decodeBase64JSONString(line []byte, expectedSize int64) ([]byte, error) {
	if len(line) < 2 || line[0] != '"' || line[len(line)-1] != '"' {
		return nil, errors.New("put body is not a quoted base64 string")
	}
	encoded := line[1 : len(line)-1]
	decoded := make([]byte, base64.StdEncoding.DecodedLen(len(encoded)))
	n, err := base64.StdEncoding.Decode(decoded, encoded)
	if err != nil {
		return nil, err
	}
	decoded = decoded[:n]
	if int64(len(decoded)) != expectedSize {
		return nil, fmt.Errorf("body size mismatch: got %d want %d", len(decoded), expectedSize)
	}
	return decoded, nil
}

func serve(in io.Reader, out io.Writer, store *cacheStore) error {
	bw := bufio.NewWriterSize(out, 64*1024)
	enc := json.NewEncoder(bw)
	var writeMu sync.Mutex
	send := func(res cacheResponse) error {
		writeMu.Lock()
		defer writeMu.Unlock()
		if err := enc.Encode(&res); err != nil {
			return err
		}
		return bw.Flush()
	}

	if err := send(cacheResponse{
		ID:            0,
		KnownCommands: []string{"get", "put", "close"},
	}); err != nil {
		return err
	}

	br := bufio.NewReaderSize(in, 256*1024)
	sem := make(chan struct{}, 8)
	var wg sync.WaitGroup
	var writeErr error
	var errOnce sync.Once
	recordErr := func(err error) {
		if err != nil {
			errOnce.Do(func() { writeErr = err })
		}
	}

	for {
		line, err := readNonEmptyLine(br)
		if err != nil {
			if errors.Is(err, io.EOF) {
				wg.Wait()
				return writeErr
			}
			wg.Wait()
			return fmt.Errorf("read request: %w", err)
		}

		var req cacheRequest
		if err := strictjson.DecodeExtensible(line, &req, strictjson.DefaultLimits()); err != nil {
			wg.Wait()
			return fmt.Errorf("decode request: %w", err)
		}

		var body []byte
		if req.Command == "put" && req.BodySize > 0 {
			bodyLine, err := readNonEmptyLine(br)
			if err != nil {
				wg.Wait()
				return fmt.Errorf("read put body for id %d: %w", req.ID, err)
			}
			body, err = decodeBase64JSONString(bodyLine, req.BodySize)
			if err != nil {
				recordErr(send(cacheResponse{ID: req.ID, Err: err.Error()}))
				continue
			}
		}

		if req.Command == "close" {
			wg.Wait()
			store.maybeTrim()
			recordErr(send(cacheResponse{ID: req.ID}))
			return writeErr
		}

		sem <- struct{}{}
		wg.Add(1)
		go func(r cacheRequest, b []byte) {
			defer func() {
				<-sem
				wg.Done()
			}()
			res := handleRequest(store, r, b)
			recordErr(send(res))
		}(req, body)
	}
}

func handleRequest(store *cacheStore, req cacheRequest, body []byte) cacheResponse {
	switch req.Command {
	case "get":
		got, err := store.get(req.ActionID)
		if err != nil {
			return cacheResponse{ID: req.ID, Err: err.Error()}
		}
		if !got.hit {
			return cacheResponse{ID: req.ID, Miss: true}
		}
		t := got.modTime
		return cacheResponse{
			ID:       req.ID,
			OutputID: got.outputID,
			Size:     got.size,
			Time:     &t,
			DiskPath: got.diskPath,
		}
	case "put":
		diskPath, err := store.put(req.ActionID, req.OutputID, body)
		if err != nil {
			return cacheResponse{ID: req.ID, Err: err.Error()}
		}
		return cacheResponse{
			ID:       req.ID,
			DiskPath: diskPath,
		}
	default:
		return cacheResponse{
			ID:  req.ID,
			Err: fmt.Sprintf("unknown command %q", req.Command),
		}
	}
}
