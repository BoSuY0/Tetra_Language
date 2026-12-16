package rsstelemetry

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

// Linux reports status and smaps_rollup memory in KiB.
func kibFields(raw []byte) map[string]uint64 {
	values := make(map[string]uint64)
	for _, line := range strings.Split(string(raw), "\n") {
		fields := strings.Fields(line)
		if len(fields) != 3 || fields[2] != "kB" {
			continue
		}
		if n, err := strconv.ParseUint(fields[1], 10, 54); err == nil {
			values[strings.TrimSuffix(fields[0], ":")] = n * 1024
		}
	}
	return values
}

// RecordExit measures the post-exec image, even for programs shorter than a timer tick.
func RecordExit(sample *Sample, status, rollup []byte) error {
	fields := kibFields(status)
	current, peak := fields["VmRSS"], fields["VmHWM"]
	if current == 0 || peak < current {
		return fmt.Errorf("invalid exit memory: VmRSS=%d VmHWM=%d", current, peak)
	}
	sample.RSSCurrentBytes = current
	sample.RSSPeakBytes = peak
	sample.RSSPeakSource = PeakSourceVmHWM
	sample.SampleCount = 1
	sample.Samples = []RSSSample{{
		Phase: "exit", UnixNano: time.Now().UnixNano(), RSSBytes: current,
	}}
	m := kibFields(rollup)
	for _, key := range []string{
		"Private_Clean", "Private_Dirty", "Shared_Clean", "Shared_Dirty", "Pss",
	} {
		if _, ok := m[key]; !ok {
			sample.Notes = append(sample.Notes, "no complete smaps_rollup at exit")
			return nil
		}
	}
	sample.ExitMemory = &ExitMemory{
		PrivateBytes:      m["Private_Clean"] + m["Private_Dirty"],
		SharedBytes:       m["Shared_Clean"] + m["Shared_Dirty"],
		ProportionalBytes: m["Pss"],
	}
	return nil
}
