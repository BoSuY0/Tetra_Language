package explain

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"syscall"

	"tetra_language/internal/strictjson"
	"tetra_language/tools/internal/verify/ledger"
)

const missSchema = "tetra.verify.miss.v1"

type Miss struct {
	Schema       string   `json:"schema"`
	Run          string   `json:"run"`
	Image        string   `json:"image"`
	Test         string   `json:"test"`
	ChangedFiles []string `json:"changed_files"`
}

// Learn records failures from an explicitly identified full check. The caller
// supplies that check's validated receipt, agent list and changed files.
func Learn(path string, full bool, r ledger.Receipt, named, changed []string) ([]Miss, error) {
	if !full || r.Status != "failed" || r.Run == "" || r.Image == "" {
		return nil, fmt.Errorf("a failed full-check receipt with an image is required")
	}
	files := append([]string(nil), changed...)
	sort.Strings(files)
	for i, file := range files {
		if file == "" || filepath.IsAbs(file) || filepath.Clean(file) != file ||
			file == "." || file == ".." || strings.HasPrefix(file, "../") {
			return nil, fmt.Errorf("invalid changed file %q", file)
		}
		if i > 0 && files[i-1] == file {
			return nil, fmt.Errorf("duplicate changed file %q", file)
		}
	}
	if len(files) == 0 {
		return nil, fmt.Errorf("changed files are unknown")
	}
	var misses []Miss
	for _, result := range r.Results {
		if result.Status != "failed" || result.ID == "" || namedTest(result.ID, named) {
			continue
		}
		misses = append(misses, Miss{Schema: missSchema, Run: r.Run, Image: r.Image,
			Test: result.ID, ChangedFiles: files})
	}
	if len(misses) == 0 {
		return nil, nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, err
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX); err != nil {
		return nil, err
	}
	defer syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
	existing, err := readMisses(f)
	if err != nil {
		return nil, err
	}
	byKey := make(map[string]Miss, len(existing))
	for _, item := range existing {
		byKey[item.Run+"\x00"+item.Test] = item
	}
	var written []Miss
	for _, miss := range misses {
		key := miss.Run + "\x00" + miss.Test
		if old, ok := byKey[key]; ok {
			if old.Image != miss.Image || !slices.Equal(old.ChangedFiles, miss.ChangedFiles) {
				return nil, fmt.Errorf("conflicting miss record for %s in %s", miss.Test, miss.Run)
			}
			continue
		}
		written = append(written, miss)
		byKey[key] = miss
	}
	for _, miss := range written {
		b, err := json.Marshal(miss)
		if err != nil {
			return nil, err
		}
		if _, err := f.Write(append(b, '\n')); err != nil {
			return nil, err
		}
	}
	return written, f.Sync()
}

func namedTest(id string, named []string) bool {
	for _, name := range named {
		if name != "" && (name == id || strings.HasPrefix(id, name+"/") ||
			strings.HasPrefix(name, id+"/")) {
			return true
		}
	}
	return false
}

func ReadMisses(path string) ([]Miss, error) {
	f, err := os.Open(path)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer f.Close()
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_SH); err != nil {
		return nil, err
	}
	defer syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
	return readMisses(f)
}

func readMisses(f *os.File) ([]Miss, error) {
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return nil, err
	}
	var misses []Miss
	reader := bufio.NewReader(f)
	for {
		line, err := reader.ReadBytes('\n')
		if err == io.EOF && len(line) == 0 {
			return misses, nil
		}
		if err != nil {
			return nil, fmt.Errorf("truncated miss record: %w", err)
		}
		if len(line) > 1<<20 {
			return nil, fmt.Errorf("miss record is too large")
		}
		var miss Miss
		if err := strictjson.DecodeExtensible(line, &miss, strictjson.UnlimitedLimits()); err != nil {
			return nil, fmt.Errorf("invalid miss record: %w", err)
		}
		if miss.Schema != missSchema || miss.Run == "" || miss.Image == "" || miss.Test == "" {
			return nil, fmt.Errorf("incomplete miss record")
		}
		misses = append(misses, miss)
	}
}
