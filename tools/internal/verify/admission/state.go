//go:build linux

package admission

import (
	"bufio"
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"syscall"

	"tetra_language/internal/strictjson"
)

type ticket struct {
	Sequence uint64 `json:"sequence"`
	ID       string `json:"id"`
	Class    string `json:"class"`
	PID      int    `json:"pid"`
	Start    string `json:"process_start"`
	Path     string `json:"-"`
}

type scope struct {
	path   string
	weight int
}

var scopeName = regexp.MustCompile(`^tetraverify-[imc]-w([0-4])-[0-9a-f]{32}\.scope$`)
var errCgroupDying = errors.New("cgroup is being removed")

func lockState(dir string) (*os.File, error) {
	f, err := os.OpenFile(filepath.Join(dir, "admission.lock"), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}
	for {
		err = syscall.Flock(int(f.Fd()), syscall.LOCK_EX)
		if err != syscall.EINTR {
			break
		}
	}
	if err != nil {
		f.Close()
		return nil, err
	}
	return f, nil
}

func randomID() (string, error) {
	var raw [16]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return "", err
	}
	return hex.EncodeToString(raw[:]), nil
}

func (e *Executor) enqueue(class string) (ticket, error) {
	var t ticket
	lock, err := lockState(e.cfg.StateDir)
	if err != nil {
		return t, err
	}
	defer lock.Close()
	seqPath := filepath.Join(e.cfg.StateDir, "sequence")
	data, err := os.ReadFile(seqPath)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return t, err
	}
	if err == nil {
		if len(data) == 0 {
			return t, errors.New("admission sequence is empty")
		}
		t.Sequence, err = strconv.ParseUint(strings.TrimSpace(string(data)), 10, 64)
		if err != nil {
			return t, fmt.Errorf("admission sequence: %w", err)
		}
	}
	if t.Sequence == ^uint64(0) {
		return t, errors.New("admission sequence exhausted")
	}
	t.Sequence++
	if err = writeAtomic(seqPath, []byte(strconv.FormatUint(t.Sequence, 10)+"\n")); err != nil {
		return t, err
	}
	t.ID, err = randomID()
	if err != nil {
		return t, err
	}
	t.Class, t.PID = class, os.Getpid()
	t.Start, err = processStart(t.PID)
	if err != nil {
		return t, err
	}
	t.Path = filepath.Join(e.cfg.StateDir, "tickets",
		fmt.Sprintf("%020d-%s.ticket", t.Sequence, t.ID))
	raw, err := json.Marshal(t)
	if err != nil {
		return t, err
	}
	if err = writeAtomic(t.Path, raw); err != nil {
		return t, err
	}
	return t, nil
}

func (e *Executor) removeTicket(path string) error {
	lock, err := lockState(e.cfg.StateDir)
	if err != nil {
		return err
	}
	defer lock.Close()
	return removeTicket(path)
}

func removeTicket(path string) error {
	err := os.Remove(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}

// tickets is called with the admission lock held.
func (e *Executor) tickets() ([]ticket, error) {
	dir := filepath.Join(e.cfg.StateDir, "tickets")
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var result []ticket
	for _, entry := range entries {
		if !strings.HasSuffix(entry.Name(), ".ticket") {
			continue
		}
		path := filepath.Join(dir, entry.Name())
		raw, err := os.ReadFile(path)
		if err != nil {
			return nil, err
		}
		var t ticket
		err = strictjson.DecodeExtensible(raw, &t, strictjson.UnlimitedLimits())
		if err != nil || t.PID <= 0 || t.Start == "" ||
			len(t.ID) != 32 || t.Sequence == 0 || classRank(t.Class) == 3 ||
			entry.Name() != fmt.Sprintf("%020d-%s.ticket", t.Sequence, t.ID) {
			return nil, fmt.Errorf("invalid admission ticket: %s", entry.Name())
		}
		start, err := processStart(t.PID)
		if errors.Is(err, os.ErrNotExist) || (err == nil && start != t.Start) {
			if err := removeTicket(path); err != nil {
				return nil, err
			}
			continue
		}
		if err != nil {
			return nil, err
		}
		t.Path = path
		result = append(result, t)
	}
	sort.Slice(result, func(i, j int) bool {
		a, b := classRank(result[i].Class), classRank(result[j].Class)
		if a != b {
			return a < b
		}
		return result[i].Sequence < result[j].Sequence
	})
	return result, nil
}

func classRank(class string) int {
	switch class {
	case "interactive":
		return 0
	case "merge":
		return 1
	case "cold":
		return 2
	default:
		return 3
	}
}

func processStart(pid int) (string, error) {
	raw, err := os.ReadFile(fmt.Sprintf("/proc/%d/stat", pid))
	if err != nil {
		return "", err
	}
	end := bytes.LastIndexByte(raw, ')')
	if end < 0 {
		return "", errors.New("invalid process stat")
	}
	fields := strings.Fields(string(raw[end+1:]))
	if len(fields) < 20 {
		return "", errors.New("short process stat")
	}
	if fields[0] == "Z" {
		return "", os.ErrNotExist
	}
	return fields[19], nil
}

// scopes is called with the admission lock held.
func (e *Executor) scopes() ([]scope, int, error) {
	entries, err := os.ReadDir(e.cgroupBase)
	if errors.Is(err, os.ErrNotExist) {
		return nil, 0, nil
	}
	if err != nil {
		return nil, 0, err
	}
	var live []scope
	total := 0
	for _, entry := range entries {
		if !entry.IsDir() || !strings.HasPrefix(entry.Name(), "tetraverify-") ||
			!strings.HasSuffix(entry.Name(), ".scope") {
			continue
		}
		match := scopeName.FindStringSubmatch(entry.Name())
		if match == nil {
			return nil, 0, fmt.Errorf("unrecognized verify scope %s", entry.Name())
		}
		path := filepath.Join(e.cgroupBase, entry.Name())
		populated, err := populated(path)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if errors.Is(err, errCgroupDying) {
			weight, _ := strconv.Atoi(match[1])
			total += weight
			live = append(live, scope{path: path, weight: weight})
			continue
		}
		if err != nil {
			return nil, 0, err
		}
		if populated {
			weight, _ := strconv.Atoi(match[1])
			total += weight
			live = append(live, scope{path: path, weight: weight})
		}
	}
	return live, total, nil
}

func populated(path string) (bool, error) {
	raw, err := os.ReadFile(filepath.Join(path, "cgroup.events"))
	if err != nil {
		if cgroupGone(path, err) {
			return false, os.ErrNotExist
		}
		if errors.Is(err, syscall.ENODEV) {
			return false, fmt.Errorf("%w: %v", errCgroupDying, err)
		}
		if errors.Is(err, os.ErrNotExist) {
			return false, fmt.Errorf("cgroup events unavailable while scope exists: %v", err)
		}
		return false, err
	}
	for _, line := range strings.Split(string(raw), "\n") {
		switch line {
		case "populated 0":
			return false, nil
		case "populated 1":
			return true, nil
		}
	}
	return false, fmt.Errorf("invalid cgroup.events in %s", path)
}

func cgroupGone(path string, readErr error) bool {
	if !errors.Is(readErr, syscall.ENODEV) && !errors.Is(readErr, os.ErrNotExist) {
		return false
	}
	_, err := os.Lstat(path)
	return errors.Is(err, os.ErrNotExist)
}

func availableMemory() (uint64, error) {
	f, err := os.Open("/proc/meminfo")
	if err != nil {
		return 0, err
	}
	defer f.Close()
	s := bufio.NewScanner(f)
	for s.Scan() {
		fields := strings.Fields(s.Text())
		if len(fields) >= 2 && fields[0] == "MemAvailable:" {
			n, err := strconv.ParseUint(fields[1], 10, 64)
			return n * 1024, err
		}
	}
	if err := s.Err(); err != nil {
		return 0, err
	}
	return 0, errors.New("MemAvailable is missing")
}

// A ten-second average above ten percent indicates sustained machine-wide
// memory stalls. Unknown pressure fails closed instead of granting capacity.
func highMemoryPressure() (bool, error) {
	value, err := memoryPressureAvg10()
	return value >= 10, err
}

func memoryPressureAvg10() (float64, error) {
	raw, err := os.ReadFile("/proc/pressure/memory")
	if err != nil {
		return 0, err
	}
	for _, line := range strings.Split(string(raw), "\n") {
		fields := strings.Fields(line)
		if len(fields) == 0 || fields[0] != "some" {
			continue
		}
		for _, field := range fields[1:] {
			if strings.HasPrefix(field, "avg10=") {
				value, err := strconv.ParseFloat(strings.TrimPrefix(field, "avg10="), 64)
				if err != nil || math.IsNaN(value) || math.IsInf(value, 0) || value < 0 || value > 100 {
					return 0, errors.New("invalid memory pressure average")
				}
				return value, nil
			}
		}
	}
	return 0, errors.New("memory pressure average is missing")
}

// learnedPeakCap limits what job history can demand of a later job. memory.peak
// counts page cache the kernel reclaims on demand and the record only ever grows,
// so one large run would otherwise price every later job out of the machine. A
// job that knows it is large declares MemoryMiB; the pressure check stops real
// exhaustion.
const learnedPeakCap = 8 << 30

// requiredMemory is the free memory a job needs before it starts. With no verify
// job running, an estimate from history cannot be waited out, because nothing of
// ours will finish and release memory. So idle drops the estimate and keeps only
// the weight floor and what the job declared.
func (e *Executor) requiredMemory(class string, weight, memoryMiB int, idle bool) (uint64, error) {
	peaks := map[string]uint64{}
	raw, err := os.ReadFile(filepath.Join(e.cfg.StateDir, "peaks.json"))
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return 0, err
	}
	if err == nil {
		err = strictjson.DecodeExtensible(raw, &peaks, strictjson.UnlimitedLimits())
		if err != nil || peaks == nil {
			return 0, errors.New("invalid admission peaks")
		}
	}
	required := uint64(weight) * 2 << 30
	if declared := uint64(memoryMiB) << 20; declared > required {
		required = declared
	}
	// A job without a slot is admitted on its declared memory alone; history of
	// its class describes compiler jobs, not this job.
	if idle || weight == 0 {
		return required, nil
	}
	learned := uint64(learnedPeakCap)
	if memoryMiB != 0 && peaks[class] < learned {
		learned = peaks[class]
	}
	if learned > required {
		required = learned
	}
	return required, nil
}

func (e *Executor) trySlots(weight int) ([]*os.File, error) {
	var files []*os.File
	for i := 1; i <= 4 && len(files) < weight; i++ {
		f, err := os.OpenFile(filepath.Join(e.cfg.LegacyDir, fmt.Sprintf("slot%d", i)),
			os.O_CREATE|os.O_RDWR, 0o600)
		if err != nil {
			closeFiles(files)
			return nil, err
		}
		err = syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
		if err == nil {
			files = append(files, f)
		} else {
			f.Close()
			if err != syscall.EAGAIN && err != syscall.EWOULDBLOCK {
				closeFiles(files)
				return nil, err
			}
		}
	}
	if len(files) < weight {
		closeFiles(files)
		return nil, nil
	}
	return files, nil
}

func closeFiles(files []*os.File) {
	for _, f := range files {
		f.Close()
	}
}

func installKeeper(dir string) (string, error) {
	digest := sha256.Sum256(keeperSource)
	path := filepath.Join(dir, "keeper-"+hex.EncodeToString(digest[:])+".py")
	old, err := os.ReadFile(path)
	if err == nil && bytes.Equal(old, keeperSource) {
		return path, nil
	}
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return "", err
	}
	if err := writeAtomic(path, keeperSource); err != nil {
		return "", err
	}
	return path, nil
}

func writeAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	f, err := os.CreateTemp(dir, ".verify-")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if _, err = f.Write(data); err == nil {
		err = f.Sync()
	}
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	if err := os.Rename(f.Name(), path); err != nil {
		return err
	}
	d, err := os.Open(dir)
	if err != nil {
		return err
	}
	defer d.Close()
	return d.Sync()
}
