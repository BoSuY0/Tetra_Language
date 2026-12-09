package main

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"time"
)

const (
	defaultMaxMiB       = 8192
	minShmFreeBytes     = 2 << 30
	minShmExistingBytes = 512 << 20
	shmHeadroomBytes    = 2 << 30
	touchThreshold      = 5 * time.Minute
	trimInterval        = 30 * time.Second
	staleTmpAge         = 10 * time.Minute
	trimTargetPercent   = 85
	defaultShmMount     = "/dev/shm"
	envCacheDir         = "TETRA_GOCACHEPROG_DIR"
	envCacheMaxMiB      = "TETRA_GOCACHEPROG_MAX_MIB"
)

type cacheStore struct {
	root      string
	objDir    string
	actDir    string
	tmpDir    string
	maxBytes  int64
	onShm     bool
	forceTrim bool
}

type getResult struct {
	hit      bool
	outputID []byte
	size     int64
	modTime  time.Time
	diskPath string
}

func resolveCacheDir(flagDir string) (string, bool, error) {
	if dir := strings.TrimSpace(flagDir); dir != "" {
		return dir, isUnderDir(dir, defaultShmMount), nil
	}
	if dir := strings.TrimSpace(os.Getenv(envCacheDir)); dir != "" {
		return dir, isUnderDir(dir, defaultShmMount), nil
	}
	shmDir := filepath.Join(defaultShmMount, fmt.Sprintf("tetra-gocache-%d", os.Getuid()))
	if shmUsable(defaultShmMount, shmDir) {
		return shmDir, true, nil
	}
	base, err := os.UserCacheDir()
	if err != nil {
		return "", false, fmt.Errorf("resolve user cache dir: %w", err)
	}
	return filepath.Join(base, "tetra-gocache"), false, nil
}

func resolveMaxBytes(flagMiB int64) (int64, error) {
	if flagMiB >= 0 {
		return flagMiB << 20, nil
	}
	if raw := strings.TrimSpace(os.Getenv(envCacheMaxMiB)); raw != "" {
		mib, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || mib < 0 {
			return 0, fmt.Errorf("invalid %s=%q", envCacheMaxMiB, raw)
		}
		return mib << 20, nil
	}
	return defaultMaxMiB << 20, nil
}

func isUnderDir(path, root string) bool {
	cleanPath := filepath.Clean(path)
	cleanRoot := filepath.Clean(root)
	return cleanPath == cleanRoot || strings.HasPrefix(cleanPath, cleanRoot+string(os.PathSeparator))
}

func shmUsable(mountDir, candidate string) bool {
	avail, ok := fsAvailableBytes(mountDir)
	if !ok {
		return false
	}
	minNeed := uint64(minShmFreeBytes)
	if _, err := os.Stat(candidate); err == nil {
		minNeed = uint64(minShmExistingBytes)
	}
	if avail < minNeed {
		return false
	}
	return os.MkdirAll(candidate, 0o700) == nil
}

func fsAvailableBytes(path string) (uint64, bool) {
	var st syscall.Statfs_t
	if err := syscall.Statfs(path, &st); err != nil {
		return 0, false
	}
	if st.Bsize <= 0 {
		return 0, false
	}
	return st.Bavail * uint64(st.Bsize), true
}

func newCacheStore(root string, maxBytes int64, onShm bool) (*cacheStore, error) {
	absRoot, err := filepath.Abs(root)
	if err != nil {
		return nil, err
	}
	s := &cacheStore{
		root:     absRoot,
		objDir:   filepath.Join(absRoot, "o"),
		actDir:   filepath.Join(absRoot, "a"),
		tmpDir:   filepath.Join(absRoot, "tmp"),
		maxBytes: maxBytes,
		onShm:    onShm,
	}
	for _, dir := range []string{s.root, s.objDir, s.actDir, s.tmpDir} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return nil, err
		}
	}
	return s, nil
}

func (s *cacheStore) actionPath(actionHex string) string {
	return filepath.Join(s.actDir, actionHex[:2], actionHex)
}

func (s *cacheStore) objectPath(outputHex string) string {
	return filepath.Join(s.objDir, outputHex[:2], outputHex)
}

func (s *cacheStore) get(actionID []byte) (getResult, error) {
	if len(actionID) == 0 {
		return getResult{}, nil
	}
	actHex := hex.EncodeToString(actionID)
	actPath := s.actionPath(actHex)
	raw, err := os.ReadFile(actPath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return getResult{}, nil
		}
		return getResult{}, err
	}
	fields := strings.Fields(string(raw))
	if len(fields) != 3 {
		return getResult{}, nil
	}
	outputHex := fields[0]
	outputID, err := hex.DecodeString(outputHex)
	if err != nil || len(outputHex) < 2 {
		return getResult{}, nil
	}
	size, err := strconv.ParseInt(fields[1], 10, 64)
	if err != nil || size < 0 {
		return getResult{}, nil
	}
	unixNano, err := strconv.ParseInt(fields[2], 10, 64)
	if err != nil {
		return getResult{}, nil
	}
	objPath := s.objectPath(outputHex)
	st, err := os.Stat(objPath)
	if err != nil || st.IsDir() || st.Size() != size {
		return getResult{}, nil
	}
	now := time.Now()
	if now.Sub(st.ModTime()) > touchThreshold {
		_ = os.Chtimes(objPath, now, now)
		_ = os.Chtimes(actPath, now, now)
	}
	return getResult{
		hit:      true,
		outputID: outputID,
		size:     size,
		modTime:  time.Unix(0, unixNano),
		diskPath: objPath,
	}, nil
}

func (s *cacheStore) put(actionID, outputID, body []byte) (string, error) {
	if len(actionID) == 0 {
		return "", errors.New("empty action ID")
	}
	if len(outputID) == 0 {
		sum := sha256.Sum256(body)
		outputID = sum[:]
	}
	actHex := hex.EncodeToString(actionID)
	outHex := hex.EncodeToString(outputID)
	objPath := s.objectPath(outHex)
	now := time.Now()

	if st, err := os.Stat(objPath); err == nil && !st.IsDir() && st.Size() == int64(len(body)) {
		if now.Sub(st.ModTime()) > touchThreshold {
			_ = os.Chtimes(objPath, now, now)
		}
	} else {
		if err := s.writeAtomic(objPath, body); err != nil {
			return "", err
		}
	}

	actLine := fmt.Sprintf("%s %d %d\n", outHex, len(body), now.UnixNano())
	if err := s.writeAtomic(s.actionPath(actHex), []byte(actLine)); err != nil {
		return "", err
	}
	return objPath, nil
}

func (s *cacheStore) writeAtomic(dst string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(dst), 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(s.tmpDir, "tmp-*")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpPath)
		}
	}()
	if len(data) > 0 {
		if _, err := tmp.Write(data); err != nil {
			_ = tmp.Close()
			return err
		}
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpPath, dst); err != nil {
		return err
	}
	cleanup = false
	return nil
}

type objEntry struct {
	path    string
	size    int64
	modTime time.Time
}

func (s *cacheStore) maybeTrim() {
	effectiveMax := s.effectiveMaxBytes()
	if effectiveMax <= 0 {
		return
	}
	stampPath := filepath.Join(s.root, ".trim.stamp")
	if !s.forceTrim {
		if st, err := os.Stat(stampPath); err == nil && time.Since(st.ModTime()) < trimInterval {
			return
		}
	}
	_ = os.WriteFile(stampPath, []byte("1\n"), 0o600)
	s.cleanStaleTmp()

	entries, total := s.scanObjects()
	if total <= effectiveMax {
		return
	}
	sort.Slice(entries, func(i, j int) bool {
		return entries[i].modTime.Before(entries[j].modTime)
	})
	target := effectiveMax * trimTargetPercent / 100
	removed := false
	for _, entry := range entries {
		if total <= target {
			break
		}
		if os.Remove(entry.path) == nil {
			total -= entry.size
			removed = true
		}
	}
	if removed {
		s.sweepDanglingActions()
	}
}

func (s *cacheStore) effectiveMaxBytes() int64 {
	limit := s.maxBytes
	if !s.onShm || limit <= 0 {
		return limit
	}
	avail, ok := fsAvailableBytes(s.root)
	if !ok {
		return limit
	}
	if avail >= uint64(shmHeadroomBytes) {
		return limit
	}
	_, used := s.scanObjects()
	deficit := int64(uint64(shmHeadroomBytes) - avail)
	reduced := used - deficit
	if reduced < 256<<20 {
		reduced = 256 << 20
	}
	if reduced < limit {
		return reduced
	}
	return limit
}

func (s *cacheStore) scanObjects() ([]objEntry, int64) {
	var entries []objEntry
	var total int64
	_ = filepath.WalkDir(s.objDir, func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		info, infoErr := d.Info()
		if infoErr != nil {
			return nil
		}
		size := info.Size()
		total += size
		entries = append(entries, objEntry{
			path:    path,
			size:    size,
			modTime: info.ModTime(),
		})
		return nil
	})
	return entries, total
}

func (s *cacheStore) sweepDanglingActions() {
	_ = filepath.WalkDir(s.actDir, func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		raw, readErr := os.ReadFile(path)
		if readErr != nil {
			return nil
		}
		fields := strings.Fields(string(raw))
		if len(fields) != 3 || len(fields[0]) < 2 {
			_ = os.Remove(path)
			return nil
		}
		if _, statErr := os.Stat(s.objectPath(fields[0])); errors.Is(statErr, os.ErrNotExist) {
			_ = os.Remove(path)
		}
		return nil
	})
}

func (s *cacheStore) cleanStaleTmp() {
	items, err := os.ReadDir(s.tmpDir)
	if err != nil {
		return
	}
	cutoff := time.Now().Add(-staleTmpAge)
	for _, item := range items {
		info, infoErr := item.Info()
		if infoErr != nil {
			continue
		}
		if info.ModTime().Before(cutoff) {
			_ = os.Remove(filepath.Join(s.tmpDir, item.Name()))
		}
	}
}
