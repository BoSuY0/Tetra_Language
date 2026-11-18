//go:build linux

package admission

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
)

type budgetAlert struct {
	metric scopeMetric
	err    error
}

// watchBudget accounts the entire cgroup, including detached descendants. It
// remains active after the original process exits while descendants remain.
func (e *Executor) watchBudget(ctx context.Context, unit string, budget float64,
	alerts chan<- budgetAlert, cancelWait context.CancelFunc,
) {
	dir := filepath.Join(e.cgroupBase, unit)
	tick := time.NewTicker(20 * time.Millisecond)
	defer tick.Stop()
	for {
		metric, err := readScopeCPU(dir)
		if scopeRemoved(dir, err) {
			return
		}
		if err != nil || float64(metric.CPUUsec)/1e6 > budget {
			if err == nil {
				readScopeMemory(dir, &metric)
			}
			alerts <- budgetAlert{metric: metric, err: err}
			cancelWait()
			return
		}
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
}

// scopeRemoved reports that a read failed because the cgroup has been or is
// being removed. Only an empty cgroup can be removed, so nothing further can
// be charged to it; the file of a dying cgroup answers ENODEV while its
// directory may still be visible.
func scopeRemoved(dir string, err error) bool {
	if errors.Is(err, syscall.ENODEV) {
		return true
	}
	if !errors.Is(err, os.ErrNotExist) {
		return false
	}
	_, dirErr := os.Stat(dir)
	return errors.Is(dirErr, os.ErrNotExist)
}

func readScopeCPU(dir string) (scopeMetric, error) {
	var metric scopeMetric
	values, err := readStat(filepath.Join(dir, "cpu.stat"))
	if err != nil {
		return metric, err
	}
	value, ok := values["usage_usec"]
	if !ok || value > uint64(^uint64(0)>>1) {
		return metric, errors.New("cgroup CPU usage is missing or invalid")
	}
	metric.CPUUsec = int64(value)
	return metric, nil
}

func readScopeMemory(dir string, metric *scopeMetric) {
	if data, err := os.ReadFile(filepath.Join(dir, "memory.peak")); err == nil {
		metric.MemoryPeakBytes, _ = strconv.ParseInt(strings.TrimSpace(string(data)), 10, 64)
	}
	values, err := readStat(filepath.Join(dir, "memory.stat"))
	if err != nil {
		return
	}
	in, inOK := values["pswpin"]
	out, outOK := values["pswpout"]
	if inOK && outOK {
		metric.SwapAccounted = true
		metric.SwapInPages, metric.SwapOutPages = in, out
	}
}

func readStat(path string) (map[string]uint64, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	result := make(map[string]uint64)
	for _, line := range strings.Split(strings.TrimSpace(string(data)), "\n") {
		fields := strings.Fields(line)
		if len(fields) != 2 {
			return nil, fmt.Errorf("invalid cgroup statistic in %s", path)
		}
		value, err := strconv.ParseUint(fields[1], 10, 64)
		if err != nil {
			return nil, fmt.Errorf("invalid cgroup statistic in %s: %w", path, err)
		}
		result[fields[0]] = value
	}
	return result, nil
}
