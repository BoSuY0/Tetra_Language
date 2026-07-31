package main

import (
	"bufio"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"tetra_language/internal/strictjson"
	"tetra_language/tools/internal/v1roadmapexec/canonical"
)

const (
	capabilityID = "CAP-A11-N100-HEADED-V1"
	profileID    = "A11-LT1-N100-v1"
)

type receipt struct {
	Schema               string         `json:"schema"`
	CapabilityID         string         `json:"capability_id"`
	LeaseID              string         `json:"lease_id"`
	AttemptID            string         `json:"attempt_id"`
	Profile              string         `json:"profile"`
	IssuedAt             string         `json:"issued_at"`
	ExpiresAt            string         `json:"expires_at"`
	SingleAttempt        bool           `json:"single_attempt"`
	CredentialNames      []string       `json:"credential_names"`
	AuthorizationClasses []string       `json:"authorization_classes"`
	ReceiptSHA256        string         `json:"receipt_sha256"`
	Fixture              bool           `json:"fixture"`
	Binding              map[string]any `json:"binding"`
}

type capturePlan struct {
	Schema                             string `json:"schema"`
	CapabilityID                       string `json:"capability_id"`
	LeaseID                            string `json:"lease_id"`
	AttemptID                          string `json:"attempt_id"`
	ProfileID                          string `json:"profile_id"`
	CalibrationRuns                    int    `json:"calibration_runs"`
	BlankRuns                          int    `json:"blank_runs"`
	Headed                             bool   `json:"headed"`
	EnvironmentProfile                 string `json:"environment_profile"`
	CalibrationReport                  string `json:"calibration_report"`
	BlankBaselines                     string `json:"blank_baselines"`
	ExternalCapabilityEvidenceEligible bool   `json:"external_capability_evidence_eligible"`
}

type staticProfile struct {
	Schema    string `json:"schema"`
	ProfileID string `json:"profile_id"`
	Browser   struct {
		Version string `json:"version"`
	} `json:"browser"`
	ChromeArgv []string `json:"chrome_argv"`
	Cgroup     struct {
		CPUSet        string `json:"cpuset_cpus"`
		CPUMax        string `json:"cpu_max"`
		MemoryMax     uint64 `json:"memory_max"`
		MemoryHigh    uint64 `json:"memory_high"`
		MemorySwapMax uint64 `json:"memory_swap_max"`
		PidsMax       uint64 `json:"pids_max"`
	} `json:"cgroup_v2"`
}

type blankAttempt struct {
	Attempt               int      `json:"attempt"`
	ChromeProduct         string   `json:"chrome_product"`
	GPUVendor             string   `json:"gpu_vendor"`
	GPUDevice             string   `json:"gpu_device"`
	GPUDriver             string   `json:"gpu_driver"`
	VulkanStatus          string   `json:"vulkan_status"`
	WebGPUStatus          string   `json:"webgpu_status"`
	SoftwareRendering     bool     `json:"software_rendering"`
	CgroupPath            string   `json:"cgroup_path"`
	ProcessCount          int      `json:"process_count"`
	MemorySamplesBytes    []uint64 `json:"memory_samples_bytes"`
	SteadyMemoryBytes     uint64   `json:"steady_memory_bytes"`
	PeakMemoryBytes       uint64   `json:"peak_memory_bytes"`
	AncestryVerified      bool     `json:"ancestry_verified"`
	UnexpectedReplacement bool     `json:"unexpected_replacement"`
	StderrBytes           int64    `json:"stderr_bytes"`
	StderrSHA256          string   `json:"stderr_sha256"`
}

type blankBaselineReport struct {
	Schema                             string         `json:"schema"`
	ProfileID                          string         `json:"profile_id"`
	LeaseID                            string         `json:"lease_id"`
	AttemptID                          string         `json:"attempt_id"`
	WarmupSeconds                      int            `json:"warmup_seconds"`
	SampleIntervalSeconds              int            `json:"sample_interval_seconds"`
	SamplesPerAttempt                  int            `json:"samples_per_attempt"`
	Attempts                           []blankAttempt `json:"attempts"`
	SteadyP95Bytes                     uint64         `json:"steady_p95_bytes"`
	PeakP95Bytes                       uint64         `json:"peak_p95_bytes"`
	SteadyLimitBytes                   uint64         `json:"steady_limit_bytes"`
	PeakLimitBytes                     uint64         `json:"peak_limit_bytes"`
	CapturedAt                         string         `json:"captured_at"`
	ExternalCapabilityEvidenceEligible bool           `json:"external_capability_evidence_eligible"`
	SelfSHA256                         string         `json:"self_sha256"`
}

type chromeGPUIdentity struct {
	Vendor   string
	Device   string
	Driver   string
	Vulkan   string
	WebGPU   string
	Software bool
}

type boundedLogWriter struct {
	mu        sync.Mutex
	file      *os.File
	remaining int64
	exceeded  bool
}

func (writer *boundedLogWriter) Write(value []byte) (int, error) {
	writer.mu.Lock()
	defer writer.mu.Unlock()
	allowed := len(value)
	if int64(allowed) > writer.remaining {
		allowed = int(writer.remaining)
	}
	written, err := writer.file.Write(value[:allowed])
	writer.remaining -= int64(written)
	if err != nil {
		return written, err
	}
	if written != len(value) {
		writer.exceeded = true
		return written, errors.New("Chrome stderr exceeded 16 MiB")
	}
	return written, nil
}

func (writer *boundedLogWriter) Exceeded() bool {
	writer.mu.Lock()
	defer writer.mu.Unlock()
	return writer.exceeded
}

func main() {
	profile := flag.String("profile", "", "A11 static input lock")
	calibrationRuns := flag.Int("calibration-runs", 0, "calibration run count")
	blankRuns := flag.Int("blank-runs", 0, "blank-browser pair count")
	headed := flag.Bool("headed", false, "require a headed hardware GPU")
	lease := flag.String("lease", "", "external capability receipt")
	out := flag.String("out", "", "new capture directory")
	flag.Parse()
	if flag.NArg() != 0 ||
		*profile == "" ||
		*calibrationRuns != 21 ||
		*blankRuns != 30 ||
		!*headed ||
		*lease == "" ||
		*out == "" {
		fmt.Fprintln(
			os.Stderr,
			"required: --profile FILE --calibration-runs 21 --blank-runs 30 --headed --lease FILE --out DIR",
		)
		os.Exit(2)
	}
	frozenProfile, err := verifyStaticProfile(*profile)
	if err != nil {
		fail(err)
	}
	raw, err := os.ReadFile(*lease)
	if err != nil {
		fail(err)
	}
	var capability receipt
	if err := strictjson.DecodeUseNumber(
		raw,
		&capability,
		strictjson.DefaultLimits(),
	); err != nil {
		fail(err)
	}
	if err := validateReceipt(capability, time.Now().UTC()); err != nil {
		fail(err)
	}
	if err := validateLocalHost(); err != nil {
		fail(err)
	}
	if err := os.Mkdir(*out, 0o700); err != nil {
		fail(err)
	}
	if err := writeExclusive(
		filepath.Join(*out, "capability-receipt.json"),
		raw,
	); err != nil {
		fail(err)
	}
	blankReport, err := captureBlankBaselines(
		frozenProfile,
		capability,
		*blankRuns,
		*out,
	)
	if err != nil {
		fail(err)
	}
	blankRaw, err := canonicalJSON(blankReport)
	if err != nil {
		fail(err)
	}
	if err := writeExclusive(
		filepath.Join(*out, "blank-baselines.json"),
		blankRaw,
	); err != nil {
		fail(err)
	}
	plan := capturePlan{
		Schema:                             "tetra.surface.a11-capability-capture-plan.v1",
		CapabilityID:                       capabilityID,
		LeaseID:                            capability.LeaseID,
		AttemptID:                          capability.AttemptID,
		ProfileID:                          profileID,
		CalibrationRuns:                    *calibrationRuns,
		BlankRuns:                          *blankRuns,
		Headed:                             true,
		EnvironmentProfile:                 "environment-profile.json",
		CalibrationReport:                  "calibration-report.json",
		BlankBaselines:                     "blank-baselines.json",
		ExternalCapabilityEvidenceEligible: false,
	}
	encoded, err := json.MarshalIndent(plan, "", "  ")
	if err != nil {
		fail(err)
	}
	if err := writeExclusive(
		filepath.Join(*out, "capture-plan.json"),
		append(encoded, '\n'),
	); err != nil {
		fail(err)
	}
	fmt.Println("A11_CAPABILITY_CAPTURE_READY")
}

func verifyStaticProfile(path string) (staticProfile, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return staticProfile{}, err
	}
	if err := strictjson.Validate(raw, strictjson.DefaultLimits()); err != nil {
		return staticProfile{}, err
	}
	var profile staticProfile
	if err := strictjson.DecodeExtensible(raw, &profile, strictjson.DefaultLimits()); err != nil {
		return staticProfile{}, err
	}
	if profile.Schema != "tetra.surface.a11-input-lock.v1" ||
		profile.ProfileID != profileID ||
		profile.Browser.Version != "148.0.7778.97" ||
		len(profile.ChromeArgv) != 23 ||
		profile.Cgroup.CPUSet != "0-3" ||
		profile.Cgroup.CPUMax != "max 100000" ||
		profile.Cgroup.MemoryMax != 4294967296 ||
		profile.Cgroup.MemoryHigh != 4294967296 ||
		profile.Cgroup.MemorySwapMax != 0 ||
		profile.Cgroup.PidsMax != 512 {
		return staticProfile{}, errors.New("A11 static profile mismatch")
	}
	return profile, nil
}

func validateReceipt(value receipt, now time.Time) error {
	if value.Schema != "tetra.external-capability-receipt.v1" ||
		value.CapabilityID != capabilityID ||
		value.Profile != profileID ||
		value.LeaseID == "" ||
		value.AttemptID == "" ||
		!value.SingleAttempt ||
		value.Fixture ||
		len(value.CredentialNames) != 1 ||
		value.CredentialNames[0] != "TETRA_A11_CAPABILITY_LEASE" ||
		len(value.AuthorizationClasses) != 1 ||
		value.AuthorizationClasses[0] != "external-compute-lease" ||
		len(value.Binding) == 0 {
		return errors.New("external A11 receipt identity mismatch")
	}
	issued, err := time.Parse(time.RFC3339, value.IssuedAt)
	if err != nil {
		return err
	}
	expires, err := time.Parse(time.RFC3339, value.ExpiresAt)
	if err != nil {
		return err
	}
	if now.Before(issued) ||
		!now.Before(expires) ||
		!expires.After(issued) {
		return errors.New("external A11 receipt is not currently valid")
	}
	want := value.ReceiptSHA256
	value.ReceiptSHA256 = ""
	encoded, err := json.Marshal(value)
	if err != nil {
		return err
	}
	digest := sha256.Sum256(append(
		[]byte("tetra.external-capability-receipt.v1\x00"),
		encoded...,
	))
	if want != hex.EncodeToString(digest[:]) {
		return errors.New("external A11 receipt digest mismatch")
	}
	return nil
}

func captureBlankBaselines(
	profile staticProfile,
	capability receipt,
	count int,
	out string,
) (blankBaselineReport, error) {
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return blankBaselineReport{}, err
	}
	server := &http.Server{
		Handler: http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
			if request.URL.Path != "/index.html" {
				http.NotFound(writer, request)
				return
			}
			writer.Header().Set("Content-Type", "text/html; charset=utf-8")
			writer.Header().Set("Cache-Control", "no-store")
			_, _ = io.WriteString(writer, "<!doctype html><meta charset=utf-8><title>A11 blank</title>")
		}),
		ReadHeaderTimeout: 5 * time.Second,
	}
	go func() {
		_ = server.Serve(listener)
	}()
	defer server.Close()
	port := listener.Addr().(*net.TCPAddr).Port

	attempts := make([]blankAttempt, 0, count)
	for attempt := 1; attempt <= count; attempt++ {
		value, err := captureBlankAttempt(profile, attempt, port, out)
		if err != nil {
			return blankBaselineReport{}, fmt.Errorf(
				"blank Chromium attempt %d failed without replacement: %w",
				attempt,
				err,
			)
		}
		attempts = append(attempts, value)
	}
	steady := make([]uint64, len(attempts))
	peak := make([]uint64, len(attempts))
	for index, attempt := range attempts {
		steady[index] = attempt.SteadyMemoryBytes
		peak[index] = attempt.PeakMemoryBytes
	}
	report := blankBaselineReport{
		Schema:                             "tetra.surface.a11-blank-baselines.v1",
		ProfileID:                          profileID,
		LeaseID:                            capability.LeaseID,
		AttemptID:                          capability.AttemptID,
		WarmupSeconds:                      10,
		SampleIntervalSeconds:              1,
		SamplesPerAttempt:                  600,
		Attempts:                           attempts,
		SteadyP95Bytes:                     nearestRank(steady, 95, 100),
		PeakP95Bytes:                       nearestRank(peak, 95, 100),
		SteadyLimitBytes:                   728 * 1024 * 1024,
		PeakLimitBytes:                     960 * 1024 * 1024,
		CapturedAt:                         time.Now().UTC().Format(time.RFC3339),
		ExternalCapabilityEvidenceEligible: false,
		SelfSHA256:                         strings.Repeat("0", 64),
	}
	compact, err := canonicalJSON(report)
	if err != nil {
		return blankBaselineReport{}, err
	}
	report.SelfSHA256 = sha256Hex(compact)
	return report, nil
}

func captureBlankAttempt(
	profile staticProfile,
	attempt int,
	port int,
	out string,
) (_ blankAttempt, returnErr error) {
	chrome := os.Getenv("CHROME_EXE")
	if !filepath.IsAbs(chrome) {
		return blankAttempt{}, errors.New("CHROME_EXE must be an absolute locked path")
	}
	versionRaw, err := exec.Command(chrome, "--version").Output()
	if err != nil {
		return blankAttempt{}, err
	}
	if !strings.Contains(string(versionRaw), profile.Browser.Version) {
		return blankAttempt{}, errors.New("Chrome version differs from the frozen profile")
	}
	profileDir := filepath.Join(out, fmt.Sprintf(".blank-profile-%02d", attempt))
	if err := os.Mkdir(profileDir, 0o700); err != nil {
		return blankAttempt{}, err
	}
	defer func() {
		if err := os.RemoveAll(profileDir); returnErr == nil && err != nil {
			returnErr = err
		}
	}()
	argv, err := materializeChromeArgv(profile.ChromeArgv, chrome, profileDir, port)
	if err != nil {
		return blankAttempt{}, err
	}
	groupPath, groupFile, err := createAttemptCgroup(profile, attempt)
	if err != nil {
		return blankAttempt{}, err
	}
	defer func() {
		_ = os.WriteFile(filepath.Join(groupPath, "cgroup.kill"), []byte("1"), 0o600)
		_ = waitCgroupEmpty(groupPath, 10*time.Second)
		if err := groupFile.Close(); returnErr == nil && err != nil {
			returnErr = err
		}
		if err := os.Remove(groupPath); returnErr == nil && err != nil {
			returnErr = err
		}
	}()

	toChildRead, toChildWrite, err := os.Pipe()
	if err != nil {
		return blankAttempt{}, err
	}
	defer toChildWrite.Close()
	fromChildRead, fromChildWrite, err := os.Pipe()
	if err != nil {
		toChildRead.Close()
		return blankAttempt{}, err
	}
	defer fromChildRead.Close()
	logPath := filepath.Join(out, fmt.Sprintf("blank-%02d.stderr", attempt))
	logFile, err := os.OpenFile(logPath, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		toChildRead.Close()
		fromChildWrite.Close()
		return blankAttempt{}, err
	}
	defer logFile.Close()

	command := exec.Command(argv[0], argv[1:]...)
	command.ExtraFiles = []*os.File{toChildRead, fromChildWrite}
	logWriter := &boundedLogWriter{file: logFile, remaining: 16 << 20}
	command.Stdout = logWriter
	command.Stderr = logWriter
	command.SysProcAttr = &syscall.SysProcAttr{
		Setpgid:     true,
		Pdeathsig:   syscall.SIGKILL,
		UseCgroupFD: true,
		CgroupFD:    int(groupFile.Fd()),
	}
	if err := command.Start(); err != nil {
		toChildRead.Close()
		fromChildWrite.Close()
		return blankAttempt{}, err
	}
	toChildRead.Close()
	fromChildWrite.Close()
	exited := make(chan struct{})
	var processError error
	go func() {
		processError = command.Wait()
		close(exited)
	}()
	defer func() {
		_ = os.WriteFile(filepath.Join(groupPath, "cgroup.kill"), []byte("1"), 0o600)
		select {
		case <-exited:
		case <-time.After(10 * time.Second):
			returnErr = errors.Join(returnErr, errors.New("Chrome did not exit after cgroup.kill"))
		}
	}()

	product, gpu, err := chromeIdentity(
		toChildWrite,
		fromChildRead,
		exited,
		func() error { return processError },
	)
	if err != nil {
		return blankAttempt{}, err
	}
	if product != "Chrome/"+profile.Browser.Version {
		return blankAttempt{}, fmt.Errorf("Chrome DevTools product = %q", product)
	}
	gpuIdentityText := strings.ToLower(
		gpu.Vendor + " " + gpu.Device + " " + gpu.Driver,
	)
	if !strings.Contains(gpuIdentityText, "intel") ||
		gpu.Software ||
		!strings.Contains(strings.ToLower(gpu.Vulkan), "enabled") ||
		!strings.Contains(strings.ToLower(gpu.WebGPU), "enabled") ||
		strings.Contains(gpuIdentityText, "swiftshader") ||
		strings.Contains(gpuIdentityText, "llvmpipe") {
		return blankAttempt{}, errors.New("Chrome reported a non-Intel or software GPU")
	}
	time.Sleep(10 * time.Second)
	samples := make([]uint64, 0, 600)
	for sample := 0; sample < 600; sample++ {
		select {
		case <-exited:
			return blankAttempt{}, fmt.Errorf(
				"Chrome exited during blank capture: %w",
				processError,
			)
		default:
		}
		value, err := readCgroupUint(groupPath, "memory.current")
		if err != nil {
			return blankAttempt{}, err
		}
		samples = append(samples, value)
		if sample != 599 {
			time.Sleep(time.Second)
		}
	}
	processCount, err := verifyCgroupAncestry(command.Process.Pid, groupPath)
	if err != nil {
		return blankAttempt{}, err
	}
	peak, err := readCgroupUint(groupPath, "memory.peak")
	if err != nil {
		return blankAttempt{}, err
	}
	if err := os.WriteFile(
		filepath.Join(groupPath, "cgroup.kill"),
		[]byte("1"),
		0o600,
	); err != nil {
		return blankAttempt{}, err
	}
	select {
	case <-exited:
	case <-time.After(10 * time.Second):
		return blankAttempt{}, errors.New("Chrome did not exit after cgroup.kill")
	}
	if logWriter.Exceeded() {
		return blankAttempt{}, errors.New("Chrome stderr exceeded 16 MiB")
	}
	if err := logFile.Sync(); err != nil {
		return blankAttempt{}, err
	}
	logRaw, err := os.ReadFile(logPath)
	if err != nil {
		return blankAttempt{}, err
	}
	return blankAttempt{
		Attempt:               attempt,
		ChromeProduct:         product,
		GPUVendor:             gpu.Vendor,
		GPUDevice:             gpu.Device,
		GPUDriver:             gpu.Driver,
		VulkanStatus:          gpu.Vulkan,
		WebGPUStatus:          gpu.WebGPU,
		SoftwareRendering:     gpu.Software,
		CgroupPath:            strings.TrimPrefix(groupPath, "/sys/fs/cgroup"),
		ProcessCount:          processCount,
		MemorySamplesBytes:    samples,
		SteadyMemoryBytes:     nearestRank(samples, 50, 100),
		PeakMemoryBytes:       peak,
		AncestryVerified:      true,
		UnexpectedReplacement: false,
		StderrBytes:           int64(len(logRaw)),
		StderrSHA256:          sha256Hex(logRaw),
	}, nil
}

func materializeChromeArgv(
	frozen []string,
	chrome string,
	profileDir string,
	port int,
) ([]string, error) {
	result := make([]string, len(frozen))
	for index, value := range frozen {
		value = strings.ReplaceAll(value, "${CHROME_EXE}", chrome)
		value = strings.ReplaceAll(value, "${ATTEMPT_PROFILE_DIR}", profileDir)
		value = strings.ReplaceAll(value, "${LOOPBACK_PORT}", strconv.Itoa(port))
		if strings.Contains(value, "${") {
			return nil, errors.New("unresolved Chrome argv substitution")
		}
		result[index] = value
	}
	if len(result) != 23 ||
		result[0] != chrome ||
		!strings.Contains(strings.Join(result, "\x00"), "--remote-debugging-pipe") {
		return nil, errors.New("materialized Chrome argv mismatch")
	}
	return result, nil
}

func chromeIdentity(
	command *os.File,
	response *os.File,
	exited <-chan struct{},
	processError func() error,
) (string, chromeGPUIdentity, error) {
	reader := bufio.NewReader(response)
	type result struct {
		Product string `json:"product"`
	}
	var versionMessage struct {
		ID     int    `json:"id"`
		Result result `json:"result"`
		Error  any    `json:"error"`
	}
	if err := devtoolsRequest(
		command,
		reader,
		exited,
		processError,
		1,
		[]byte(`{"id":1,"method":"Browser.getVersion"}`),
		&versionMessage,
	); err != nil {
		return "", chromeGPUIdentity{}, err
	}
	if versionMessage.ID != 1 ||
		versionMessage.Error != nil ||
		versionMessage.Result.Product == "" {
		return "", chromeGPUIdentity{}, errors.New("invalid Browser.getVersion response")
	}
	var systemInfo struct {
		ID     int `json:"id"`
		Result struct {
			GPU struct {
				Devices []struct {
					VendorString  string `json:"vendorString"`
					DeviceString  string `json:"deviceString"`
					DriverVendor  string `json:"driverVendor"`
					DriverVersion string `json:"driverVersion"`
				} `json:"devices"`
				AuxAttributes map[string]any    `json:"auxAttributes"`
				FeatureStatus map[string]string `json:"featureStatus"`
			} `json:"gpu"`
		} `json:"result"`
		Error any `json:"error"`
	}
	if err := devtoolsRequest(
		command,
		reader,
		exited,
		processError,
		2,
		[]byte(`{"id":2,"method":"SystemInfo.getInfo"}`),
		&systemInfo,
	); err != nil {
		return "", chromeGPUIdentity{}, err
	}
	if systemInfo.ID != 2 ||
		systemInfo.Error != nil ||
		len(systemInfo.Result.GPU.Devices) != 1 {
		return "", chromeGPUIdentity{}, errors.New("invalid SystemInfo.getInfo response")
	}
	device := systemInfo.Result.GPU.Devices[0]
	auxiliary, err := json.Marshal(systemInfo.Result.GPU.AuxAttributes)
	if err != nil {
		return "", chromeGPUIdentity{}, err
	}
	identityText := strings.ToLower(
		device.VendorString + " " +
			device.DeviceString + " " +
			device.DriverVendor + " " +
			device.DriverVersion + " " +
			string(auxiliary),
	)
	software := strings.Contains(identityText, "swiftshader") ||
		strings.Contains(identityText, "llvmpipe") ||
		strings.Contains(identityText, "software")
	return versionMessage.Result.Product, chromeGPUIdentity{
		Vendor: device.VendorString,
		Device: device.DeviceString,
		Driver: strings.TrimSpace(
			device.DriverVendor + " " + device.DriverVersion,
		),
		Vulkan:   systemInfo.Result.GPU.FeatureStatus["vulkan"],
		WebGPU:   systemInfo.Result.GPU.FeatureStatus["webgpu"],
		Software: software,
	}, nil
}

func devtoolsRequest(
	command *os.File,
	response *bufio.Reader,
	exited <-chan struct{},
	processError func() error,
	expectedID int,
	request []byte,
	output any,
) error {
	request = append(append([]byte(nil), request...), 0)
	if _, err := command.Write(request); err != nil {
		return err
	}
	messages := make(chan []byte, 1)
	failures := make(chan error, 1)
	go func() {
		for {
			raw, err := response.ReadBytes(0)
			if err != nil {
				failures <- err
				return
			}
			raw = raw[:len(raw)-1]
			var header struct {
				ID int `json:"id"`
			}
			if err := strictjson.DecodeExtensible(
				raw,
				&header,
				strictjson.DefaultLimits(),
			); err != nil {
				failures <- err
				return
			}
			if header.ID == expectedID {
				messages <- raw
				return
			}
		}
	}()
	select {
	case raw := <-messages:
		return strictjson.DecodeExtensible(raw, output, strictjson.DefaultLimits())
	case err := <-failures:
		return err
	case <-exited:
		return fmt.Errorf(
			"Chrome exited before DevTools readiness: %v",
			processError(),
		)
	case <-time.After(30 * time.Second):
		return errors.New("Chrome DevTools readiness timeout")
	}
}

func createAttemptCgroup(
	profile staticProfile,
	attempt int,
) (string, *os.File, error) {
	raw, err := os.ReadFile("/proc/self/cgroup")
	if err != nil {
		return "", nil, err
	}
	line := strings.TrimSpace(string(raw))
	if !strings.HasPrefix(line, "0::/") {
		return "", nil, errors.New("capture process is outside cgroup v2")
	}
	currentRelative := filepath.Clean(strings.TrimPrefix(line, "0::"))
	current := filepath.Join("/sys/fs/cgroup", currentRelative)
	parent := filepath.Dir(current)
	if parent == current || parent == "/sys/fs" {
		return "", nil, errors.New("A11 lease did not provide a delegated cgroup parent")
	}
	availableRaw, err := os.ReadFile(filepath.Join(parent, "cgroup.controllers"))
	if err != nil {
		return "", nil, err
	}
	available := wordSet(string(availableRaw))
	for _, controller := range []string{"cpu", "cpuset", "memory", "pids"} {
		if !available[controller] {
			return "", nil, fmt.Errorf("cgroup controller unavailable: %s", controller)
		}
	}
	subtreeRaw, err := os.ReadFile(filepath.Join(parent, "cgroup.subtree_control"))
	if err != nil {
		return "", nil, err
	}
	subtree := wordSet(string(subtreeRaw))
	for _, controller := range []string{"cpu", "cpuset", "memory", "pids"} {
		if !subtree[controller] {
			return "", nil, fmt.Errorf(
				"delegated cgroup controller is disabled: %s",
				controller,
			)
		}
	}
	path := filepath.Join(
		parent,
		fmt.Sprintf("a11-blank-%d-%02d", os.Getpid(), attempt),
	)
	if err := os.Mkdir(path, 0o700); err != nil {
		return "", nil, err
	}
	cleanup := func(cause error) (string, *os.File, error) {
		_ = os.Remove(path)
		return "", nil, cause
	}
	if mems, err := os.ReadFile(filepath.Join(parent, "cpuset.mems.effective")); err != nil {
		return cleanup(err)
	} else if err := os.WriteFile(
		filepath.Join(path, "cpuset.mems"),
		[]byte(strings.TrimSpace(string(mems))),
		0o600,
	); err != nil {
		return cleanup(err)
	}
	settings := map[string]string{
		"cpuset.cpus":     profile.Cgroup.CPUSet,
		"cpu.max":         profile.Cgroup.CPUMax,
		"memory.max":      strconv.FormatUint(profile.Cgroup.MemoryMax, 10),
		"memory.high":     strconv.FormatUint(profile.Cgroup.MemoryHigh, 10),
		"memory.swap.max": strconv.FormatUint(profile.Cgroup.MemorySwapMax, 10),
		"pids.max":        strconv.FormatUint(profile.Cgroup.PidsMax, 10),
	}
	for name, value := range settings {
		if err := os.WriteFile(filepath.Join(path, name), []byte(value), 0o600); err != nil {
			return cleanup(err)
		}
	}
	file, err := os.Open(path)
	if err != nil {
		return cleanup(err)
	}
	return path, file, nil
}

func wordSet(value string) map[string]bool {
	result := map[string]bool{}
	for _, word := range strings.Fields(value) {
		result[word] = true
	}
	return result
}

func readCgroupUint(path, name string) (uint64, error) {
	raw, err := os.ReadFile(filepath.Join(path, name))
	if err != nil {
		return 0, err
	}
	return strconv.ParseUint(strings.TrimSpace(string(raw)), 10, 64)
}

func waitCgroupEmpty(path string, timeout time.Duration) error {
	deadline := time.Now().Add(timeout)
	for {
		raw, err := os.ReadFile(filepath.Join(path, "cgroup.events"))
		if err != nil {
			return err
		}
		if strings.Contains(string(raw), "populated 0") {
			return nil
		}
		if time.Now().After(deadline) {
			return errors.New("attempt cgroup remained populated")
		}
		time.Sleep(50 * time.Millisecond)
	}
}

func verifyCgroupAncestry(rootPID int, path string) (int, error) {
	raw, err := os.ReadFile(filepath.Join(path, "cgroup.procs"))
	if err != nil {
		return 0, err
	}
	members := map[int]bool{}
	for _, field := range strings.Fields(string(raw)) {
		pid, err := strconv.Atoi(field)
		if err != nil {
			return 0, err
		}
		members[pid] = true
	}
	if !members[rootPID] {
		return 0, errors.New("Chrome root process escaped its attempt cgroup")
	}
	entries, err := filepath.Glob("/proc/[0-9]*/stat")
	if err != nil {
		return 0, err
	}
	children := map[int][]int{}
	for _, entry := range entries {
		pid, err := strconv.Atoi(filepath.Base(filepath.Dir(entry)))
		if err != nil {
			continue
		}
		stat, err := os.ReadFile(entry)
		if err != nil {
			continue
		}
		closeName := strings.LastIndex(string(stat), ") ")
		if closeName < 0 {
			continue
		}
		fields := strings.Fields(string(stat[closeName+2:]))
		if len(fields) < 2 {
			continue
		}
		parent, err := strconv.Atoi(fields[1])
		if err == nil {
			children[parent] = append(children[parent], pid)
		}
	}
	queue := []int{rootPID}
	seen := map[int]bool{}
	for len(queue) != 0 {
		pid := queue[0]
		queue = queue[1:]
		if seen[pid] {
			continue
		}
		seen[pid] = true
		if !members[pid] {
			return 0, fmt.Errorf("Chrome descendant %d escaped its attempt cgroup", pid)
		}
		queue = append(queue, children[pid]...)
	}
	for pid := range members {
		if !seen[pid] {
			return 0, fmt.Errorf("non-Chrome process %d entered the attempt cgroup", pid)
		}
	}
	return len(members), nil
}

func nearestRank(values []uint64, numerator, denominator int) uint64 {
	sorted := append([]uint64(nil), values...)
	sort.Slice(sorted, func(left, right int) bool { return sorted[left] < sorted[right] })
	rank := (len(sorted)*numerator + denominator - 1) / denominator
	return sorted[rank-1]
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

func validateLocalHost() error {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		return errors.New("A11 capability requires linux-x64")
	}
	raw, err := os.ReadFile("/proc/cpuinfo")
	if err != nil {
		return err
	}
	text := string(raw)
	if !strings.Contains(text, "Intel(R) N100") &&
		!strings.Contains(text, "Intel N100") {
		return errors.New("A11 capability requires the physical Intel N100")
	}
	if countProcessors(text) != 4 {
		return errors.New("A11 capability requires four hardware threads")
	}
	if _, err := os.Stat("/sys/fs/cgroup/cgroup.controllers"); err != nil {
		return errors.New("A11 capability requires cgroup v2")
	}
	if _, err := os.Stat("/dev/dri/renderD128"); err != nil {
		return errors.New("A11 capability requires the Intel hardware render node")
	}
	vendor, err := os.ReadFile("/sys/class/drm/renderD128/device/vendor")
	if err != nil || strings.TrimSpace(string(vendor)) != "0x8086" {
		return errors.New("A11 capability requires the Intel GPU vendor")
	}
	nodes, err := filepath.Glob("/sys/devices/system/node/node[0-9]*")
	if err != nil || len(nodes) != 1 {
		return errors.New("A11 capability requires one NUMA node")
	}
	for cpu := 0; cpu < 4; cpu++ {
		governor, err := os.ReadFile(fmt.Sprintf(
			"/sys/devices/system/cpu/cpu%d/cpufreq/scaling_governor",
			cpu,
		))
		if err != nil || strings.TrimSpace(string(governor)) != "performance" {
			return errors.New("A11 capability requires the performance CPU governor")
		}
	}
	noTurbo, err := os.ReadFile("/sys/devices/system/cpu/intel_pstate/no_turbo")
	if err != nil || strings.TrimSpace(string(noTurbo)) != "1" {
		return errors.New("A11 capability requires Intel turbo to be disabled")
	}
	temperaturePaths, err := filepath.Glob("/sys/class/thermal/thermal_zone*/temp")
	if err != nil || len(temperaturePaths) == 0 {
		return errors.New("A11 capability requires readable temperature sensors")
	}
	for _, path := range temperaturePaths {
		raw, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		temperature, err := strconv.ParseInt(strings.TrimSpace(string(raw)), 10, 64)
		if err != nil || temperature > 80000 {
			return errors.New("A11 capability exceeds the 80 C temperature ceiling")
		}
	}
	if os.Getenv("WAYLAND_DISPLAY") == "" || os.Getenv("XDG_RUNTIME_DIR") == "" {
		return errors.New("A11 capability requires a headed Wayland session")
	}
	return nil
}

func countProcessors(cpuinfo string) int {
	count := 0
	for _, line := range strings.Split(cpuinfo, "\n") {
		if strings.HasPrefix(line, "processor") {
			parts := strings.SplitN(line, ":", 2)
			if len(parts) == 2 {
				if _, err := strconv.Atoi(strings.TrimSpace(parts[1])); err == nil {
					count++
				}
			}
		}
	}
	return count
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

func fail(err error) {
	fmt.Fprintln(os.Stderr, err)
	os.Exit(1)
}
