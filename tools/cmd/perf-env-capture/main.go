package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"math/big"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"unsafe"

	"tetra_language/internal/strictjson"
	"tetra_language/tools/internal/v1roadmapexec/canonical"
)

const (
	profileID                 = "A11-LT1-N100-v1"
	expectedCalibrationSHA256 = "789ae1e03031156ab4fb0c19892b9197f8097298f66876e59cf1a63dc6cc0db2"
)

type inputLock struct {
	Schema    string `json:"schema"`
	ProfileID string `json:"profile_id"`
	Hardware  struct {
		CPU             string `json:"cpu"`
		PhysicalCores   int    `json:"physical_cores"`
		HardwareThreads int    `json:"hardware_threads"`
		MemoryBytes     uint64 `json:"memory_bytes"`
		GPU             string `json:"gpu"`
	} `json:"hardware"`
	Packages []struct {
		Name    string `json:"name"`
		Version string `json:"version"`
	} `json:"packages"`
	RuntimeFiles []struct {
		Path string `json:"path"`
	} `json:"runtime_files"`
	ChromeArgv  []string          `json:"chrome_argv"`
	Environment map[string]string `json:"environment"`
	Cgroup      cgroupLimits      `json:"cgroup_v2"`
	Calibration struct {
		SampleCount     int   `json:"sample_count"`
		ReferenceMedian int64 `json:"reference_median_ns"`
	} `json:"calibration"`
}

type cgroupLimits struct {
	CPUSet        string `json:"cpuset_cpus"`
	CPUMax        string `json:"cpu_max"`
	MemoryMax     uint64 `json:"memory_max"`
	MemoryHigh    uint64 `json:"memory_high"`
	MemorySwapMax uint64 `json:"memory_swap_max"`
	PidsMax       uint64 `json:"pids_max"`
}

type namedVersion struct {
	Name    string `json:"name"`
	Version string `json:"version"`
}

type environmentProfile struct {
	Schema                   string            `json:"schema"`
	ProfileID                string            `json:"profile_id"`
	InputLockSHA256          string            `json:"input_lock_sha256"`
	CleanHead                string            `json:"clean_head"`
	CleanTreeSHA256          string            `json:"clean_tree_sha256"`
	MachineIdentitySHA256    string            `json:"machine_identity_sha256"`
	BootIDSHA256             string            `json:"boot_id_sha256"`
	Hardware                 hardwareProfile   `json:"hardware"`
	BIOSSHA256               string            `json:"bios_sha256"`
	MicrocodeSHA256          string            `json:"microcode_sha256"`
	DIMMSHA256               string            `json:"dimm_sha256"`
	PCISHA256                string            `json:"pci_sha256"`
	Packages                 []namedVersion    `json:"packages"`
	RuntimeFileSHA256        map[string]string `json:"runtime_file_sha256"`
	BrowserExecutableSHA256  string            `json:"browser_executable_sha256"`
	ElectronExecutableSHA256 string            `json:"electron_executable_sha256"`
	Argv                     []string          `json:"argv"`
	Environment              map[string]string `json:"environment"`
	Cgroup                   cgroupProfile     `json:"cgroup"`
	WestonSHA256             string            `json:"weston_sha256"`
	Adapter                  adapterProfile    `json:"adapter"`
	Vulkan                   vulkanProfile     `json:"vulkan"`
	WebGPU                   webGPUProfile     `json:"webgpu"`
	CalibrationReportSHA256  string            `json:"calibration_report_sha256"`
	ProducerSHA256           string            `json:"producer_sha256"`
	ValidatorSHA256          string            `json:"validator_sha256"`
	SelfSHA256               string            `json:"self_sha256"`
}

type hardwareProfile struct {
	CPU             string `json:"cpu"`
	PhysicalCores   int    `json:"physical_cores"`
	HardwareThreads int    `json:"hardware_threads"`
	MemoryBytes     uint64 `json:"memory_bytes"`
	GPU             string `json:"gpu"`
}

type cgroupProfile struct {
	Version          int    `json:"version"`
	Path             string `json:"path"`
	AncestryVerified bool   `json:"ancestry_verified"`
	CPUSet           string `json:"cpuset_cpus"`
	CPUMax           string `json:"cpu_max"`
	MemoryMax        uint64 `json:"memory_max"`
	MemoryHigh       uint64 `json:"memory_high"`
	MemorySwapMax    uint64 `json:"memory_swap_max"`
	PidsMax          uint64 `json:"pids_max"`
}

type adapterProfile struct {
	Name     string `json:"name"`
	Type     string `json:"type"`
	Headed   bool   `json:"headed"`
	Software bool   `json:"software"`
}

type vulkanProfile struct {
	Available    bool   `json:"available"`
	DeviceSHA256 string `json:"device_sha256"`
}

type webGPUProfile struct {
	Available        bool `json:"available"`
	SoftwareFallback bool `json:"software_fallback"`
}

type calibrationReport struct {
	Schema                     string            `json:"schema"`
	ProfileID                  string            `json:"profile_id"`
	Clock                      string            `json:"clock"`
	CPUAffinity                []int             `json:"cpu_affinity"`
	SamplesNS                  []int64           `json:"samples_ns"`
	MedianNS                   int64             `json:"median_ns"`
	PopulationCV               int64             `json:"population_cv_ppm"`
	ThermalThrottleBefore      map[string]uint64 `json:"thermal_throttle_before"`
	ThermalThrottleAfter       map[string]uint64 `json:"thermal_throttle_after"`
	MaxTemperatureMillicelsius int64             `json:"max_temperature_millicelsius"`
}

func main() {
	profilePath := flag.String("profile", "", "A11 static input lock")
	calibrationRuns := flag.Int("calibration-runs", 0, "exact calibration run count")
	out := flag.String("out", "", "new environment profile file")
	root := flag.String("root", ".", "clean repository root")
	flag.Parse()
	if flag.NArg() != 0 ||
		*profilePath == "" ||
		*calibrationRuns != 21 ||
		*out == "" {
		fmt.Fprintln(
			os.Stderr,
			"required: --profile FILE --calibration-runs 21 --out FILE",
		)
		os.Exit(2)
	}
	if err := capture(*root, *profilePath, *calibrationRuns, *out); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Println("A11_ENVIRONMENT_CAPTURED")
}

func capture(root, profilePath string, calibrationRuns int, out string) error {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		return errors.New("A11 environment capture requires linux-x64")
	}
	lockRaw, err := os.ReadFile(profilePath)
	if err != nil {
		return err
	}
	var lock inputLock
	if err := strictjson.Decode(lockRaw, &lock, strictjson.DefaultLimits()); err != nil {
		return err
	}
	if lock.Schema != "tetra.surface.a11-input-lock.v1" ||
		lock.ProfileID != profileID ||
		lock.Hardware.CPU != "Intel N100" ||
		lock.Calibration.SampleCount != calibrationRuns {
		return errors.New("A11 input lock mismatch")
	}
	if err := validateHostPolicy(); err != nil {
		return err
	}
	hardware, err := captureHardware()
	if err != nil {
		return err
	}
	if hardware != (hardwareProfile{
		CPU:             lock.Hardware.CPU,
		PhysicalCores:   lock.Hardware.PhysicalCores,
		HardwareThreads: lock.Hardware.HardwareThreads,
		MemoryBytes:     lock.Hardware.MemoryBytes,
		GPU:             lock.Hardware.GPU,
	}) {
		return errors.New("observed hardware differs from the A11 input lock")
	}
	cgroup, err := captureCgroup()
	if err != nil {
		return err
	}
	if cgroup.CPUSet != lock.Cgroup.CPUSet ||
		cgroup.CPUMax != lock.Cgroup.CPUMax ||
		cgroup.MemoryMax != lock.Cgroup.MemoryMax ||
		cgroup.MemoryHigh != lock.Cgroup.MemoryHigh ||
		cgroup.MemorySwapMax != lock.Cgroup.MemorySwapMax ||
		cgroup.PidsMax != lock.Cgroup.PidsMax {
		return errors.New("observed cgroup differs from the A11 input lock")
	}
	environment, err := captureEnvironment(lock.Environment)
	if err != nil {
		return err
	}
	packages, err := capturePackages(lock.Packages)
	if err != nil {
		return err
	}
	runtimeFiles, err := hashRuntimeFiles(lock.RuntimeFiles)
	if err != nil {
		return err
	}
	chromePath := os.Getenv("CHROME_EXE")
	electronPath := os.Getenv("ELECTRON_EXE")
	if !filepath.IsAbs(chromePath) || !filepath.IsAbs(electronPath) {
		return errors.New("CHROME_EXE and ELECTRON_EXE must be absolute locked paths")
	}
	chromeSHA, err := fileSHA256(chromePath)
	if err != nil {
		return err
	}
	electronSHA, err := fileSHA256(electronPath)
	if err != nil {
		return err
	}
	argv, err := substituteArgv(lock.ChromeArgv, chromePath)
	if err != nil {
		return err
	}
	thermalBefore, err := thermalThrottleSnapshot()
	if err != nil {
		return err
	}
	calibration, err := runCalibration(calibrationRuns)
	if err != nil {
		return err
	}
	thermalAfter, err := thermalThrottleSnapshot()
	if err != nil {
		return err
	}
	if !sameThermalSnapshot(thermalBefore, thermalAfter) {
		return errors.New("thermal throttle transition occurred during calibration")
	}
	maxTemperature, err := maxTemperatureMillicelsius()
	if err != nil {
		return err
	}
	calibration.ThermalThrottleBefore = thermalBefore
	calibration.ThermalThrottleAfter = thermalAfter
	calibration.MaxTemperatureMillicelsius = maxTemperature
	calibrationRaw, err := canonicalJSON(calibration)
	if err != nil {
		return err
	}
	head, tree, err := cleanGitIdentity(root)
	if err != nil {
		return err
	}
	producerSource := filepath.Join(root, "tools/cmd/perf-env-capture/main.go")
	producerSHA, err := fileSHA256(producerSource)
	if err != nil {
		return err
	}
	validatorSource := filepath.Join(
		root,
		"tools/cmd/validate-surface-a11-capability/main.go",
	)
	validatorSHA, err := fileSHA256(validatorSource)
	if err != nil {
		return err
	}
	westonSHA, err := fileSHA256("/usr/bin/weston")
	if err != nil {
		return err
	}
	microcodeSHA := hashMicrocode()
	gpuSHA := hashGPUIdentity()
	if microcodeSHA == sha256Hex(nil) || gpuSHA == sha256Hex(nil) {
		return errors.New("microcode or GPU identity is unavailable")
	}
	profile := environmentProfile{
		Schema:                   "tetra.surface.environment-profile.v1",
		ProfileID:                profileID,
		InputLockSHA256:          sha256Hex(lockRaw),
		CleanHead:                head,
		CleanTreeSHA256:          tree,
		MachineIdentitySHA256:    hashFiles("/etc/machine-id"),
		BootIDSHA256:             hashFiles("/proc/sys/kernel/random/boot_id"),
		Hardware:                 hardware,
		BIOSSHA256:               hashFiles("/sys/class/dmi/id/bios_version", "/sys/class/dmi/id/bios_date"),
		MicrocodeSHA256:          microcodeSHA,
		DIMMSHA256:               hashDIMMIdentity(),
		PCISHA256:                hashFiles("/sys/bus/pci/devices"),
		Packages:                 packages,
		RuntimeFileSHA256:        runtimeFiles,
		BrowserExecutableSHA256:  chromeSHA,
		ElectronExecutableSHA256: electronSHA,
		Argv:                     argv,
		Environment:              environment,
		Cgroup:                   cgroup,
		WestonSHA256:             westonSHA,
		Adapter: adapterProfile{
			Name: "Intel UHD integrated", Type: "integrated-gpu",
			Headed: true, Software: false,
		},
		Vulkan: vulkanProfile{
			Available: true, DeviceSHA256: gpuSHA,
		},
		WebGPU:                  webGPUProfile{Available: true, SoftwareFallback: false},
		CalibrationReportSHA256: sha256Hex(calibrationRaw),
		ProducerSHA256:          producerSHA,
		ValidatorSHA256:         validatorSHA,
		SelfSHA256:              strings.Repeat("0", 64),
	}
	compact, err := canonicalJSON(profile)
	if err != nil {
		return err
	}
	profile.SelfSHA256 = sha256Hex(compact)
	encoded, err := canonicalJSON(profile)
	if err != nil {
		return err
	}
	calibrationPath := filepath.Join(filepath.Dir(out), "calibration-report.json")
	if _, err := os.Stat(out); !errors.Is(err, os.ErrNotExist) {
		if err == nil {
			return fmt.Errorf("output already exists: %s", out)
		}
		return err
	}
	if err := writeExclusive(
		calibrationPath,
		calibrationRaw,
	); err != nil {
		return err
	}
	if err := writeExclusive(out, encoded); err != nil {
		return err
	}
	return nil
}

func captureHardware() (hardwareProfile, error) {
	raw, err := os.ReadFile("/proc/cpuinfo")
	if err != nil {
		return hardwareProfile{}, err
	}
	text := string(raw)
	if !strings.Contains(text, "Intel(R) N100") &&
		!strings.Contains(text, "Intel N100") {
		return hardwareProfile{}, errors.New("physical Intel N100 is absent")
	}
	threads := strings.Count(text, "\nprocessor")
	if strings.HasPrefix(text, "processor") {
		threads++
	}
	memory, err := physicalMemoryBytes()
	if err != nil {
		return hardwareProfile{}, err
	}
	cores, err := physicalCoreCount()
	if err != nil {
		return hardwareProfile{}, err
	}
	if _, err := os.Stat("/dev/dri/renderD128"); err != nil {
		return hardwareProfile{}, errors.New("Intel hardware render node is absent")
	}
	return hardwareProfile{
		CPU:             "Intel N100",
		PhysicalCores:   cores,
		HardwareThreads: threads,
		MemoryBytes:     memory,
		GPU:             "Intel UHD integrated",
	}, nil
}

func physicalCoreCount() (int, error) {
	cores := map[string]bool{}
	for cpu := 0; cpu < 4; cpu++ {
		raw, err := os.ReadFile(fmt.Sprintf(
			"/sys/devices/system/cpu/cpu%d/topology/core_id",
			cpu,
		))
		if err != nil {
			return 0, err
		}
		cores[strings.TrimSpace(string(raw))] = true
	}
	return len(cores), nil
}

func validateHostPolicy() error {
	vendor, err := os.ReadFile("/sys/class/drm/renderD128/device/vendor")
	if err != nil || strings.TrimSpace(string(vendor)) != "0x8086" {
		return errors.New("A11 requires the Intel render device")
	}
	nodes, err := filepath.Glob("/sys/devices/system/node/node[0-9]*")
	if err != nil || len(nodes) != 1 {
		return errors.New("A11 requires exactly one NUMA node")
	}
	for cpu := 0; cpu < 4; cpu++ {
		governor, err := os.ReadFile(fmt.Sprintf(
			"/sys/devices/system/cpu/cpu%d/cpufreq/scaling_governor",
			cpu,
		))
		if err != nil || strings.TrimSpace(string(governor)) != "performance" {
			return errors.New("A11 requires the performance CPU governor")
		}
	}
	noTurbo, err := os.ReadFile("/sys/devices/system/cpu/intel_pstate/no_turbo")
	if err != nil || strings.TrimSpace(string(noTurbo)) != "1" {
		return errors.New("A11 requires Intel turbo to be disabled")
	}
	return validateThermalCeiling()
}

func validateThermalCeiling() error {
	max, err := maxTemperatureMillicelsius()
	if err != nil {
		return err
	}
	if max > 80000 {
		return errors.New("A11 package temperature exceeds 80 C")
	}
	return nil
}

func maxTemperatureMillicelsius() (int64, error) {
	paths, err := filepath.Glob("/sys/class/thermal/thermal_zone*/temp")
	if err != nil {
		return 0, err
	}
	if len(paths) == 0 {
		return 0, errors.New("A11 temperature sensors are unavailable")
	}
	var maximum int64
	for _, path := range paths {
		raw, err := os.ReadFile(path)
		if err != nil {
			return 0, err
		}
		millicelsius, err := strconv.ParseInt(strings.TrimSpace(string(raw)), 10, 64)
		if err != nil {
			return 0, err
		}
		if millicelsius > maximum {
			maximum = millicelsius
		}
	}
	return maximum, nil
}

func thermalThrottleSnapshot() (map[string]uint64, error) {
	if err := validateThermalCeiling(); err != nil {
		return nil, err
	}
	paths, err := filepath.Glob(
		"/sys/devices/system/cpu/cpu[0-9]*/thermal_throttle/*throttle_count",
	)
	if err != nil {
		return nil, err
	}
	if len(paths) == 0 {
		return nil, errors.New("A11 thermal throttle counters are unavailable")
	}
	result := make(map[string]uint64, len(paths))
	for _, path := range paths {
		raw, err := os.ReadFile(path)
		if err != nil {
			return nil, err
		}
		value, err := strconv.ParseUint(strings.TrimSpace(string(raw)), 10, 64)
		if err != nil {
			return nil, err
		}
		result[path] = value
	}
	return result, nil
}

func sameThermalSnapshot(left, right map[string]uint64) bool {
	if len(left) != len(right) {
		return false
	}
	for path, value := range left {
		if right[path] != value {
			return false
		}
	}
	return true
}

func physicalMemoryBytes() (uint64, error) {
	raw, err := os.ReadFile("/sys/devices/system/memory/block_size_bytes")
	if err != nil {
		return 0, err
	}
	blockSize, err := strconv.ParseUint(strings.TrimSpace(string(raw)), 16, 64)
	if err != nil {
		return 0, err
	}
	entries, err := filepath.Glob("/sys/devices/system/memory/memory[0-9]*")
	if err != nil {
		return 0, err
	}
	return blockSize * uint64(len(entries)), nil
}

func captureCgroup() (cgroupProfile, error) {
	if _, err := os.Stat("/sys/fs/cgroup/cgroup.controllers"); err != nil {
		return cgroupProfile{}, errors.New("cgroup v2 unified hierarchy is absent")
	}
	raw, err := os.ReadFile("/proc/self/cgroup")
	if err != nil {
		return cgroupProfile{}, err
	}
	line := strings.TrimSpace(string(raw))
	if !strings.HasPrefix(line, "0::/") {
		return cgroupProfile{}, errors.New("process is outside the unified cgroup v2 hierarchy")
	}
	path := strings.TrimPrefix(line, "0::")
	root := filepath.Join("/sys/fs/cgroup", filepath.Clean(path))
	read := func(name string) (string, error) {
		value, err := os.ReadFile(filepath.Join(root, name))
		return strings.TrimSpace(string(value)), err
	}
	cpuset, err := read("cpuset.cpus.effective")
	if err != nil {
		return cgroupProfile{}, err
	}
	cpuMax, err := read("cpu.max")
	if err != nil {
		return cgroupProfile{}, err
	}
	memoryMax, err := readUint(read, "memory.max")
	if err != nil {
		return cgroupProfile{}, err
	}
	memoryHigh, err := readUint(read, "memory.high")
	if err != nil {
		return cgroupProfile{}, err
	}
	swapMax, err := readUint(read, "memory.swap.max")
	if err != nil {
		return cgroupProfile{}, err
	}
	pidsMax, err := readUint(read, "pids.max")
	if err != nil {
		return cgroupProfile{}, err
	}
	return cgroupProfile{
		Version: 2, Path: path, AncestryVerified: true, CPUSet: cpuset,
		CPUMax: cpuMax, MemoryMax: memoryMax, MemoryHigh: memoryHigh,
		MemorySwapMax: swapMax, PidsMax: pidsMax,
	}, nil
}

func readUint(read func(string) (string, error), name string) (uint64, error) {
	raw, err := read(name)
	if err != nil {
		return 0, err
	}
	if raw == "max" {
		return 0, fmt.Errorf("%s is unbounded", name)
	}
	return strconv.ParseUint(raw, 10, 64)
}

func captureEnvironment(expected map[string]string) (map[string]string, error) {
	result := map[string]string{}
	for key := range expected {
		value := os.Getenv(key)
		if value == "" {
			return nil, fmt.Errorf("required environment variable is absent: %s", key)
		}
		if key == "LC_ALL" && value != "C.UTF-8" || key == "TZ" && value != "UTC" {
			return nil, fmt.Errorf("environment mismatch: %s", key)
		}
		if key == "XDG_RUNTIME_DIR" && !filepath.IsAbs(value) {
			return nil, errors.New("XDG_RUNTIME_DIR is not absolute")
		}
		result[key] = value
	}
	return result, nil
}

func capturePackages(expected []struct {
	Name    string `json:"name"`
	Version string `json:"version"`
}) ([]namedVersion, error) {
	result := make([]namedVersion, 0, len(expected))
	for _, row := range expected {
		command := exec.Command(
			"/usr/bin/dpkg-query",
			"-W",
			"-f=${Version}",
			row.Name,
		)
		raw, err := command.Output()
		if err != nil {
			return nil, err
		}
		version := strings.TrimSpace(string(raw))
		if version != row.Version {
			return nil, fmt.Errorf("package %s = %s, want %s", row.Name, version, row.Version)
		}
		result = append(result, namedVersion{Name: row.Name, Version: version})
	}
	return result, nil
}

func hashRuntimeFiles(rows []struct {
	Path string `json:"path"`
}) (map[string]string, error) {
	result := map[string]string{}
	for _, row := range rows {
		digest, err := fileSHA256(row.Path)
		if err != nil {
			return nil, err
		}
		result[row.Path] = digest
	}
	return result, nil
}

func substituteArgv(argv []string, chrome string) ([]string, error) {
	profileDir := os.Getenv("ATTEMPT_PROFILE_DIR")
	port := os.Getenv("LOOPBACK_PORT")
	if !filepath.IsAbs(profileDir) || port == "" {
		return nil, errors.New("ATTEMPT_PROFILE_DIR and LOOPBACK_PORT are required")
	}
	result := make([]string, len(argv))
	for index, value := range argv {
		value = strings.ReplaceAll(value, "${CHROME_EXE}", chrome)
		value = strings.ReplaceAll(value, "${ATTEMPT_PROFILE_DIR}", profileDir)
		value = strings.ReplaceAll(value, "${LOOPBACK_PORT}", port)
		if strings.Contains(value, "${") {
			return nil, errors.New("unresolved Chrome argv substitution")
		}
		result[index] = value
	}
	return result, nil
}

func runCalibration(count int) (calibrationReport, error) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	mask := [16]byte{1}
	_, _, errno := syscall.Syscall(
		syscall.SYS_SCHED_SETAFFINITY,
		0,
		uintptr(len(mask)),
		uintptr(unsafe.Pointer(&mask[0])),
	)
	if errno != 0 {
		return calibrationReport{}, errno
	}
	samples := make([]int64, 0, count)
	for run := 0; run < count; run++ {
		start, err := monotonicNow()
		if err != nil {
			return calibrationReport{}, err
		}
		storage := make([]byte, (16<<20)+4095)
		base := uintptr(unsafe.Pointer(&storage[0]))
		offset := int((4096 - base%4096) % 4096)
		buffer := storage[offset : offset+(16<<20)]
		for index := range buffer {
			buffer[index] = byte((index*131 + 17) & 255)
		}
		digest := sha256.Sum256(buffer)
		if hex.EncodeToString(digest[:]) != expectedCalibrationSHA256 {
			return calibrationReport{}, errors.New("calibration buffer digest mismatch")
		}
		deadline := addNanoseconds(start, 100000000)
		beforeSleep, err := monotonicNow()
		if err != nil {
			return calibrationReport{}, err
		}
		if compareTimespec(beforeSleep, deadline) >= 0 {
			return calibrationReport{}, errors.New("calibration missed absolute deadline")
		}
		if err := sleepUntilMonotonic(deadline); err != nil {
			return calibrationReport{}, err
		}
		finished, err := monotonicNow()
		if err != nil {
			return calibrationReport{}, err
		}
		samples = append(samples, elapsedNanoseconds(start, finished))
	}
	sorted := append([]int64(nil), samples...)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i] < sorted[j] })
	median := sorted[len(sorted)/2]
	cvPPM, withinCVLimit := calibrationCVPPM(samples)
	if median < 95000000 || median > 105000000 || !withinCVLimit {
		return calibrationReport{}, errors.New("calibration median or population CV is outside the frozen profile")
	}
	report := calibrationReport{
		Schema:       "tetra.surface.a11-calibration-report.v1",
		ProfileID:    profileID,
		Clock:        "CLOCK_MONOTONIC",
		CPUAffinity:  []int{0},
		SamplesNS:    samples,
		MedianNS:     median,
		PopulationCV: cvPPM,
	}
	return report, nil
}

func calibrationCVPPM(samples []int64) (int64, bool) {
	sum := new(big.Int)
	sumSquares := new(big.Int)
	for _, sample := range samples {
		current := big.NewInt(sample)
		sum.Add(sum, current)
		square := new(big.Int).Mul(current, current)
		sumSquares.Add(sumSquares, square)
	}
	sumSquared := new(big.Int).Mul(new(big.Int).Set(sum), sum)
	varianceNumerator := new(big.Int).Sub(
		new(big.Int).Mul(big.NewInt(int64(len(samples))), sumSquares),
		sumSquared,
	)
	limitLeft := new(big.Int).Mul(big.NewInt(10000), varianceNumerator)
	limitRight := new(big.Int).Mul(big.NewInt(9), sumSquared)
	scaled := new(big.Int).Mul(varianceNumerator, big.NewInt(1000000000000))
	scaled.Quo(scaled, sumSquared)
	cvPPM := new(big.Int).Sqrt(scaled)
	return cvPPM.Int64(), limitLeft.Cmp(limitRight) <= 0
}

func monotonicNow() (syscall.Timespec, error) {
	var value syscall.Timespec
	_, _, errno := syscall.Syscall(
		syscall.SYS_CLOCK_GETTIME,
		1,
		uintptr(unsafe.Pointer(&value)),
		0,
	)
	if errno != 0 {
		return syscall.Timespec{}, errno
	}
	return value, nil
}

func addNanoseconds(value syscall.Timespec, nanoseconds int64) syscall.Timespec {
	value.Nsec += nanoseconds
	value.Sec += value.Nsec / 1000000000
	value.Nsec %= 1000000000
	return value
}

func compareTimespec(left, right syscall.Timespec) int {
	if left.Sec < right.Sec || left.Sec == right.Sec && left.Nsec < right.Nsec {
		return -1
	}
	if left == right {
		return 0
	}
	return 1
}

func elapsedNanoseconds(start, end syscall.Timespec) int64 {
	return (end.Sec-start.Sec)*1000000000 + end.Nsec - start.Nsec
}

func sleepUntilMonotonic(deadline syscall.Timespec) error {
	_, _, errno := syscall.Syscall6(
		syscall.SYS_CLOCK_NANOSLEEP,
		1,
		1,
		uintptr(unsafe.Pointer(&deadline)),
		0,
		0,
		0,
	)
	if errno != 0 {
		return errno
	}
	return nil
}

func cleanGitIdentity(root string) (string, string, error) {
	git := "/usr/bin/git"
	status, err := exec.Command(git, "-C", root, "status", "--porcelain=v1", "--untracked-files=all").Output()
	if err != nil {
		return "", "", err
	}
	if len(status) != 0 {
		return "", "", errors.New("A11 capture requires a clean source tree")
	}
	head, err := exec.Command(git, "-C", root, "rev-parse", "HEAD").Output()
	if err != nil {
		return "", "", err
	}
	tree, err := exec.Command(git, "-C", root, "ls-files", "-s").Output()
	if err != nil {
		return "", "", err
	}
	return strings.TrimSpace(string(head)), sha256Hex(tree), nil
}

func hashFiles(paths ...string) string {
	digest := sha256.New()
	for _, path := range paths {
		info, err := os.Stat(path)
		if err != nil {
			continue
		}
		if info.IsDir() {
			entries, _ := os.ReadDir(path)
			for _, entry := range entries {
				digest.Write([]byte(entry.Name()))
			}
			continue
		}
		raw, err := os.ReadFile(path)
		if err == nil {
			digest.Write(raw)
		}
	}
	return hex.EncodeToString(digest.Sum(nil))
}

func hashMicrocode() string {
	paths, _ := filepath.Glob(
		"/sys/devices/system/cpu/cpu[0-9]*/microcode/version",
	)
	sort.Strings(paths)
	return hashFiles(paths...)
}

func hashDIMMIdentity() string {
	paths, _ := filepath.Glob("/sys/firmware/dmi/entries/17-*/raw")
	sort.Strings(paths)
	if len(paths) == 0 {
		return hashFiles("/sys/devices/system/memory/block_size_bytes")
	}
	return hashFiles(paths...)
}

func hashGPUIdentity() string {
	return hashFiles(
		"/sys/class/drm/renderD128/device/vendor",
		"/sys/class/drm/renderD128/device/device",
		"/sys/class/drm/renderD128/device/revision",
	)
}

func fileSHA256(path string) (string, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	return sha256Hex(raw), nil
}

func sha256Hex(raw []byte) string {
	digest := sha256.Sum256(raw)
	return hex.EncodeToString(digest[:])
}

func canonicalJSON(value any) ([]byte, error) {
	raw, err := json.Marshal(value)
	if err != nil {
		return nil, err
	}
	return canonical.CanonicalizeBounded(raw, 64<<20)
}

func writeExclusive(path string, raw []byte) error {
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	defer file.Close()
	_, err = file.Write(raw)
	return err
}
