package main

import (
	"crypto/sha256"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"tetra_language/tools/cmd/validate-performance-campaign/campaignv1"
)

var calibrationSink [32]byte
var memorySink byte

func main() {
	profilePath := flag.String(
		"profile",
		"docs/release/v1_0/perf-profile-linux-x64.v1.json",
		"immutable Linux-x64 performance profile",
	)
	phase := flag.String("phase", "", "calibration phase: pre or post")
	out := flag.String("out", "", "new raw calibration JSON")
	flag.Parse()
	if flag.NArg() != 0 || (*phase != "pre" && *phase != "post") || strings.TrimSpace(*out) == "" {
		fmt.Fprintln(os.Stderr, "required: --phase pre|post --out FILE")
		os.Exit(2)
	}
	profile, profileRaw, err := campaignv1.LoadProfile(*profilePath)
	if err != nil {
		fail(err)
	}
	artifact, err := captureCalibration(profile, campaignv1.ExactSHA256(profileRaw), *phase)
	if err != nil {
		fail(err)
	}
	raw, err := campaignv1.MarshalCanonical(artifact)
	if err != nil {
		fail(err)
	}
	if err := writeExclusive(*out, raw); err != nil {
		fail(err)
	}
}

func captureCalibration(
	profile campaignv1.Profile,
	profileSHA string,
	phase string,
) (campaignv1.CalibrationArtifact, error) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		return campaignv1.CalibrationArtifact{},
			fmt.Errorf("performance calibration requires linux/amd64")
	}
	environment, cgroupRoot, err := captureEnvironment(profile)
	if err != nil {
		return campaignv1.CalibrationArtifact{}, err
	}
	if err := campaignv1.ValidateEnvironmentForProfile(profile, environment); err != nil {
		return campaignv1.CalibrationArtifact{}, err
	}
	beforeThermal, err := thermalThrottleCount(environment.CPUSet)
	if err != nil {
		return campaignv1.CalibrationArtifact{}, err
	}
	beforeThrottle, err := cgroupThrottledUSec(cgroupRoot)
	if err != nil {
		return campaignv1.CalibrationArtifact{}, err
	}
	if err := pinCurrentThread(environment.CPUSet[0]); err != nil {
		return campaignv1.CalibrationArtifact{}, err
	}
	policy := profile.Calibration
	cpuSamples, memorySamples, err := runCalibrationWorkloads(
		policy.SampleCount,
		policy.CPUWorkBytes,
		policy.CPUWorkSHA256Rounds,
		policy.MemoryWorkBytes,
		policy.MemoryWorkPageStride,
	)
	if err != nil {
		return campaignv1.CalibrationArtifact{}, err
	}
	afterThermal, err := thermalThrottleCount(environment.CPUSet)
	if err != nil {
		return campaignv1.CalibrationArtifact{}, err
	}
	afterThrottle, err := cgroupThrottledUSec(cgroupRoot)
	if err != nil {
		return campaignv1.CalibrationArtifact{}, err
	}
	if afterThermal < beforeThermal || afterThrottle < beforeThrottle {
		return campaignv1.CalibrationArtifact{},
			fmt.Errorf("calibration throttle counters moved backwards")
	}
	return campaignv1.CalibrationArtifact{
		Schema: "tetra.performance.calibration.v1", ProfileSHA256: profileSHA,
		Environment: environment,
		Observation: campaignv1.CalibrationObservation{
			Phase: phase, CPUSamplesNS: cpuSamples, MemorySamplesNS: memorySamples,
			ThermalThrottleCount: afterThermal - beforeThermal,
			CgroupThrottledUSec:  afterThrottle - beforeThrottle,
		},
	}, nil
}

func runCalibrationWorkloads(
	count int,
	cpuBytes uint64,
	cpuRounds int,
	memoryBytes uint64,
	memoryStride uint64,
) ([]uint64, []uint64, error) {
	if count <= 0 || cpuBytes == 0 || cpuRounds <= 0 || memoryBytes == 0 ||
		memoryStride == 0 || memoryBytes%memoryStride != 0 ||
		cpuBytes > uint64(^uint(0)>>1) || memoryBytes > uint64(^uint(0)>>1) {
		return nil, nil, fmt.Errorf("invalid calibration workload dimensions")
	}
	cpuBuffer := make([]byte, int(cpuBytes))
	for index := range cpuBuffer {
		cpuBuffer[index] = byte((index*131 + 17) & 255)
	}
	memoryBuffer := make([]byte, int(memoryBytes))
	memorySink = touchMemoryPages(memoryBuffer, memoryStride, 0)
	cpuSamples := make([]uint64, 0, count)
	memorySamples := make([]uint64, 0, count)
	for sample := 0; sample < count; sample++ {
		start := time.Now()
		var seed [32]byte
		for round := 0; round < cpuRounds; round++ {
			index := round % len(cpuBuffer)
			original := cpuBuffer[index]
			cpuBuffer[index] ^= seed[round%len(seed)] ^ byte(round+1)
			seed = sha256.Sum256(cpuBuffer)
			cpuBuffer[index] = original
		}
		calibrationSink = seed
		elapsed := time.Since(start)
		if elapsed <= 0 {
			return nil, nil, fmt.Errorf("CPU calibration clock did not advance")
		}
		cpuSamples = append(cpuSamples, uint64(elapsed.Nanoseconds()))

		start = time.Now()
		memorySink = touchMemoryPages(memoryBuffer, memoryStride, uint64(sample+1))
		elapsed = time.Since(start)
		if elapsed <= 0 {
			return nil, nil, fmt.Errorf("memory calibration clock did not advance")
		}
		memorySamples = append(memorySamples, uint64(elapsed.Nanoseconds()))
	}
	runtime.KeepAlive(cpuBuffer)
	runtime.KeepAlive(memoryBuffer)
	return cpuSamples, memorySamples, nil
}

func touchMemoryPages(buffer []byte, stride uint64, seed uint64) byte {
	var checksum byte
	for index := uint64(0); index < uint64(len(buffer)); index += stride {
		value := byte((seed+index/stride)%255) + 1
		buffer[index] = value
		checksum ^= value
	}
	return checksum
}

func captureEnvironment(
	profile campaignv1.Profile,
) (campaignv1.EnvironmentObservation, string, error) {
	cgroupPath, cgroupRoot, err := currentCgroupV2()
	if err != nil {
		return campaignv1.EnvironmentObservation{}, "", err
	}
	cpusetRaw, err := os.ReadFile(filepath.Join(cgroupRoot, "cpuset.cpus.effective"))
	if err != nil {
		return campaignv1.EnvironmentObservation{}, "", err
	}
	cpus, err := parseCPUSet(strings.TrimSpace(string(cpusetRaw)))
	if err != nil {
		return campaignv1.EnvironmentObservation{}, "", err
	}
	if len(cpus) != profile.Environment.PhysicalCores {
		return campaignv1.EnvironmentObservation{}, "", fmt.Errorf(
			"calibration cpuset has %d CPUs, want %d",
			len(cpus),
			profile.Environment.PhysicalCores,
		)
	}
	if err := requireCPUIsolation(cgroupRoot, cpus); err != nil {
		return campaignv1.EnvironmentObservation{}, "", err
	}
	coreIDs := make([]string, 0, len(cpus))
	numaNodes := map[string]bool{}
	governor := ""
	for _, cpu := range cpus {
		base := fmt.Sprintf("/sys/devices/system/cpu/cpu%d", cpu)
		packageRaw, err := os.ReadFile(filepath.Join(base, "topology", "physical_package_id"))
		if err != nil {
			return campaignv1.EnvironmentObservation{}, "", err
		}
		coreRaw, err := os.ReadFile(filepath.Join(base, "topology", "core_id"))
		if err != nil {
			return campaignv1.EnvironmentObservation{}, "", err
		}
		packageID := strings.TrimSpace(string(packageRaw))
		coreID := strings.TrimSpace(string(coreRaw))
		coreIDs = append(coreIDs, packageID+":"+coreID)
		nodes, _ := filepath.Glob(filepath.Join(base, "node[0-9]*"))
		if len(nodes) != 1 {
			return campaignv1.EnvironmentObservation{}, "", fmt.Errorf(
				"CPU %d does not map to exactly one NUMA node",
				cpu,
			)
		}
		numaNodes[filepath.Base(nodes[0])] = true
		governorRaw, err := os.ReadFile(filepath.Join(base, "cpufreq", "scaling_governor"))
		if err != nil {
			return campaignv1.EnvironmentObservation{}, "", err
		}
		currentGovernor := strings.TrimSpace(string(governorRaw))
		if governor == "" {
			governor = currentGovernor
		}
		if currentGovernor != governor {
			return campaignv1.EnvironmentObservation{}, "", fmt.Errorf("calibration CPU governors differ")
		}
	}
	uniqueCores := map[string]bool{}
	for _, id := range coreIDs {
		uniqueCores[id] = true
	}
	swapRaw, err := os.ReadFile(filepath.Join(cgroupRoot, "memory.swap.max"))
	if err != nil {
		return campaignv1.EnvironmentObservation{}, "", err
	}
	swapMax, err := strconv.ParseUint(strings.TrimSpace(string(swapRaw)), 10, 64)
	if err != nil {
		return campaignv1.EnvironmentObservation{}, "", fmt.Errorf(
			"memory.swap.max must be a finite integer: %w",
			err,
		)
	}
	if _, err := thermalThrottleCount(cpus); err != nil {
		return campaignv1.EnvironmentObservation{}, "", err
	}
	turbo, err := turboState()
	if err != nil {
		return campaignv1.EnvironmentObservation{}, "", err
	}
	return campaignv1.EnvironmentObservation{
		CgroupPath: cgroupPath, CPUIsolation: profile.Environment.CPUIsolation,
		CPUSet: cpus, PhysicalCoreIDs: coreIDs,
		NUMANodes: len(numaNodes), SMTSiblingsExcluded: len(uniqueCores) == len(cpus),
		Governor: governor, Turbo: turbo, SwapMaxBytes: swapMax,
		ThermalThrottleCount: 0, ProcessAccounting: campaignv1.ProcessAccountingWholeCgroupV2,
	}, cgroupRoot, nil
}

func currentCgroupV2() (string, string, error) {
	if _, err := os.Stat("/sys/fs/cgroup/cgroup.controllers"); err != nil {
		return "", "", fmt.Errorf("unified cgroup v2 hierarchy is unavailable")
	}
	raw, err := os.ReadFile("/proc/self/cgroup")
	if err != nil {
		return "", "", err
	}
	var path string
	for _, line := range strings.Split(strings.TrimSpace(string(raw)), "\n") {
		if strings.HasPrefix(line, "0::/") {
			path = strings.TrimPrefix(line, "0::")
			break
		}
	}
	if path == "" || !strings.HasPrefix(path, "/") {
		return "", "", fmt.Errorf("current process has no cgroup v2 path")
	}
	clean := filepath.Clean(path)
	root := filepath.Join("/sys/fs/cgroup", clean)
	rel, err := filepath.Rel("/sys/fs/cgroup", root)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", "", fmt.Errorf("current cgroup path escapes the unified hierarchy")
	}
	return path, root, nil
}

func parseCPUSet(value string) ([]uint32, error) {
	if strings.TrimSpace(value) == "" {
		return nil, fmt.Errorf("empty cpuset")
	}
	seen := map[uint32]bool{}
	for _, item := range strings.Split(value, ",") {
		firstText, lastText, rangeFound := strings.Cut(strings.TrimSpace(item), "-")
		first, err := strconv.ParseUint(firstText, 10, 32)
		if err != nil {
			return nil, fmt.Errorf("invalid cpuset item %q", item)
		}
		last := first
		if rangeFound {
			last, err = strconv.ParseUint(lastText, 10, 32)
			if err != nil || last < first {
				return nil, fmt.Errorf("invalid cpuset range %q", item)
			}
		}
		for current := first; current <= last; current++ {
			seen[uint32(current)] = true
		}
	}
	result := make([]uint32, 0, len(seen))
	for cpu := range seen {
		result = append(result, cpu)
	}
	sort.Slice(result, func(left, right int) bool { return result[left] < result[right] })
	return result, nil
}

func requireCPUIsolation(cgroupRoot string, selected []uint32) error {
	kernelIsolated, err := readOptionalCPUSet("/sys/devices/system/cpu/isolated")
	if err != nil {
		return err
	}
	partition := ""
	partitionRaw, err := os.ReadFile(filepath.Join(cgroupRoot, "cpuset.cpus.partition"))
	if err == nil {
		partition = strings.TrimSpace(string(partitionRaw))
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	exclusive, err := readOptionalCPUSet(
		filepath.Join(cgroupRoot, "cpuset.cpus.exclusive.effective"),
	)
	if err != nil {
		return err
	}
	if !hasCPUIsolation(selected, kernelIsolated, partition, exclusive) {
		return fmt.Errorf("selected performance CPUs are not isolated")
	}
	return nil
}

func readOptionalCPUSet(path string) ([]uint32, error) {
	raw, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	value := strings.TrimSpace(string(raw))
	if value == "" {
		return nil, nil
	}
	return parseCPUSet(value)
}

func hasCPUIsolation(
	selected []uint32,
	kernelIsolated []uint32,
	partition string,
	exclusive []uint32,
) bool {
	return cpuSetContains(kernelIsolated, selected) ||
		(partition == "isolated" && cpuSetContains(exclusive, selected))
}

func cpuSetContains(available, required []uint32) bool {
	if len(required) == 0 {
		return false
	}
	present := make(map[uint32]bool, len(available))
	for _, cpu := range available {
		present[cpu] = true
	}
	for _, cpu := range required {
		if !present[cpu] {
			return false
		}
	}
	return true
}

func thermalThrottleCount(cpus []uint32) (uint64, error) {
	var total uint64
	count := 0
	for _, cpu := range cpus {
		pattern := fmt.Sprintf(
			"/sys/devices/system/cpu/cpu%d/thermal_throttle/*_throttle_count",
			cpu,
		)
		paths, err := filepath.Glob(pattern)
		if err != nil {
			return 0, err
		}
		for _, path := range paths {
			raw, err := os.ReadFile(path)
			if err != nil {
				return 0, err
			}
			value, err := strconv.ParseUint(strings.TrimSpace(string(raw)), 10, 64)
			if err != nil || ^uint64(0)-total < value {
				return 0, fmt.Errorf("invalid thermal throttle counter %s", path)
			}
			total += value
			count++
		}
	}
	if count == 0 {
		return 0, fmt.Errorf("thermal throttle counters are unavailable")
	}
	return total, nil
}

func cgroupThrottledUSec(root string) (uint64, error) {
	raw, err := os.ReadFile(filepath.Join(root, "cpu.stat"))
	if err != nil {
		return 0, err
	}
	for _, line := range strings.Split(string(raw), "\n") {
		fields := strings.Fields(line)
		if len(fields) == 2 && fields[0] == "throttled_usec" {
			return strconv.ParseUint(fields[1], 10, 64)
		}
	}
	return 0, fmt.Errorf("cgroup cpu.stat lacks throttled_usec")
}

func turboState() (string, error) {
	if raw, err := os.ReadFile("/sys/devices/system/cpu/intel_pstate/no_turbo"); err == nil {
		if strings.TrimSpace(string(raw)) == "1" {
			return "disabled", nil
		}
		return "enabled", nil
	}
	if raw, err := os.ReadFile("/sys/devices/system/cpu/cpufreq/boost"); err == nil {
		if strings.TrimSpace(string(raw)) == "0" {
			return "disabled", nil
		}
		return "enabled", nil
	}
	return "", fmt.Errorf("CPU turbo state is unavailable")
}

func pinCurrentThread(cpu uint32) error {
	runtime.LockOSThread()
	bytesNeeded := int(cpu/8) + 1
	mask := make([]byte, bytesNeeded)
	mask[cpu/8] = 1 << (cpu % 8)
	_, _, errno := syscall.RawSyscall(
		syscall.SYS_SCHED_SETAFFINITY,
		0,
		uintptr(len(mask)),
		uintptr(unsafe.Pointer(&mask[0])),
	)
	if errno != 0 {
		runtime.UnlockOSThread()
		return errno
	}
	return nil
}

func writeExclusive(path string, raw []byte) error {
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	defer file.Close()
	if _, err := file.Write(raw); err != nil {
		return err
	}
	return file.Sync()
}

func fail(err error) {
	if errors.Is(err, os.ErrExist) {
		fmt.Fprintln(os.Stderr, "calibration output already exists")
	} else {
		fmt.Fprintln(os.Stderr, err)
	}
	os.Exit(1)
}
