package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"math/big"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"tetra_language/internal/strictjson"
	"tetra_language/tools/internal/v1roadmapexec/canonical"
)

const (
	draft202012 = "https://json-schema.org/draft/2020-12/schema"

	inputLockPath    = "docs/contracts/surface/a11-environment-profile.v1.json"
	actionTracePath  = "docs/contracts/surface/a11-action-trace.v1.json"
	calibrationPath  = "docs/contracts/surface/a11-calibration-fixture.v1.json"
	inputLockSHA256  = "a3e329035c7fb215df1310d9610e49210c3c94346043a224c0efcc42d424f088"
	actionSHA256     = "ddc4bc69b537ce3c095b0f2baf36bd5f6777fa3f7f2bd23280c26a97c7cefc4f"
	calibrationSHA   = "3b7fd9141d8f1b08afd7b8a866b6ffe494ea7c1d5a669e5171a03250992a0fb2"
	inputSelfSHA256  = "2895209ad9f8df564be1236bd3306a03c8f465ab944ac4c9bcd9c5ecd14a2309"
	capabilityID     = "CAP-A11-N100-HEADED-V1"
	profileID        = "A11-LT1-N100-v1"
	maxFreshness     = 15 * time.Minute
	expectedTraceRun = 30

	externalReceiptSchemaPath   = "docs/contracts/release/external-capability-receipt.v1.schema.json"
	externalReceiptSchemaSHA256 = "19d11a0bb9dfacfdef1fb07542dcda949b09b345299184ea96b6e7dbd6636083"
)

var schemaContracts = []struct {
	Path     string
	ID       string
	SHA256   string
	Required []string
}{
	{
		"docs/contracts/surface/a11-input-lock.v1.schema.json",
		"https://tetra-lang.org/schemas/surface/a11-input-lock.v1.schema.json",
		"5a2682b949160105f9ed745fec42b750905c54f6324ab007fd2d5b3f7165acd4",
		[]string{
			"schema", "profile_id", "status", "decision_authority",
			"target", "self_digest_rule", "self_sha256", "hardware",
			"os_image", "packages", "runtime_files", "forbidden_gpu_files",
			"browser", "electron", "orca", "dataset_inputs", "action_trace",
			"calibration_fixture", "chrome_argv", "argv_substitutions",
			"environment", "cgroup_v2", "calibration", "evidence_schemas",
			"producer", "failure", "change_control",
		},
	},
	{
		"docs/contracts/surface/a11-environment-profile.v1.schema.json",
		"https://tetra-lang.org/schemas/surface/a11-environment-profile.v1.schema.json",
		"25d2020078cfef8bc1effa4400dcca52f81da8807c7058b4751aa56c94fffc7e",
		[]string{
			"schema", "profile_id", "input_lock_sha256", "clean_head",
			"clean_tree_sha256", "machine_identity_sha256", "boot_id_sha256",
			"hardware", "bios_sha256", "microcode_sha256", "dimm_sha256",
			"pci_sha256", "packages", "runtime_file_sha256",
			"browser_executable_sha256", "electron_executable_sha256", "argv",
			"environment", "cgroup", "weston_sha256", "adapter", "vulkan",
			"webgpu", "calibration_report_sha256", "producer_sha256",
			"validator_sha256", "self_sha256",
		},
	},
	{
		"docs/contracts/surface/a11-raw-trace-manifest.v1.schema.json",
		"https://tetra-lang.org/schemas/surface/a11-raw-trace-manifest.v1.schema.json",
		"9e7a41bb8c40b137888c21f18f15cd89a9717261f389de107316634d288a68ee",
		[]string{
			"schema", "profile_sha256", "candidate_sha256",
			"action_trace_sha256", "attempt_count", "ordered_attempt_sha256",
			"producer_sha256", "self_sha256",
		},
	},
	{
		"docs/contracts/surface/a11-web-latency.v1.schema.json",
		"https://tetra-lang.org/schemas/surface/a11-web-latency.v1.schema.json",
		"c556ed6ee99574eacb7115fe57cb89683e7eea82c395cdacc0ccc34f384a8d66",
		[]string{
			"schema", "raw_manifest_sha256", "warmups", "runs", "cold_ns",
			"warm_ns", "input_to_present_ns", "build_ns", "raster_ns",
			"recomputed_metrics", "self_sha256",
		},
	},
	{
		"docs/contracts/surface/a11-soak.v1.schema.json",
		"https://tetra-lang.org/schemas/surface/a11-soak.v1.schema.json",
		"80d9b70e61c6cf112ec51e76308b4bcded6fedc592609fc7391d0bd947e38beb",
		[]string{
			"schema", "raw_manifest_sha256", "duration_seconds",
			"interval_seconds", "ordered_memory_samples", "ordered_cpu_samples",
			"redraw_count", "recomputed_metrics", "self_sha256",
		},
	},
	{
		"docs/contracts/surface/a11-pairs.v2.schema.json",
		"https://tetra-lang.org/schemas/surface/a11-pairs.v2.schema.json",
		"ddf48ce6c796cf91d84e8645fea6583aa470442244c817b07ff3add6f06879d1",
		[]string{
			"schema", "raw_manifest_sha256", "pair_count", "pair_order",
			"candidate_samples", "electron_samples", "blank_samples",
			"ratio_numerators", "ratio_denominators", "self_sha256",
		},
	},
	{
		"docs/contracts/surface/a11-comparison.v1.schema.json",
		"https://tetra-lang.org/schemas/surface/a11-comparison.v1.schema.json",
		"218c1052b3c58bd157a60c540f8bf1b9eadf3a485badbb060312341d250718fa",
		[]string{
			"schema", "pairs_sha256", "steady_ratio", "peak_ratio",
			"idle_cpu_ratio", "recomputed_verdict", "self_sha256",
		},
	},
}

type schemaProjection struct {
	Draft                string   `json:"$schema"`
	ID                   string   `json:"$id"`
	Type                 string   `json:"type"`
	AdditionalProperties bool     `json:"additionalProperties"`
	Required             []string `json:"required"`
}

type inputLockProjection struct {
	Schema      string `json:"schema"`
	ProfileID   string `json:"profile_id"`
	Target      string `json:"target"`
	SelfSHA256  string `json:"self_sha256"`
	ActionTrace struct {
		Path   string `json:"path"`
		Bytes  int    `json:"bytes"`
		SHA256 string `json:"sha256"`
	} `json:"action_trace"`
	CalibrationFixture struct {
		Path             string `json:"path"`
		Bytes            int    `json:"bytes"`
		SHA256           string `json:"sha256"`
		ExpectedMedianNS int64  `json:"expected_median_ns"`
		Runs             int    `json:"runs"`
	} `json:"calibration_fixture"`
	Packages        []namedVersion      `json:"packages"`
	RuntimeFiles    []runtimeFileInput  `json:"runtime_files"`
	ChromeArgv      []string            `json:"chrome_argv"`
	Environment     map[string]string   `json:"environment"`
	EvidenceSchemas map[string][]string `json:"evidence_schemas"`
}

type externalReceipt struct {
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

type namedVersion struct {
	Name    string `json:"name"`
	Version string `json:"version"`
}

type runtimeFileInput struct {
	Path string `json:"path"`
}

type capturedEnvironmentProfile struct {
	Schema                   string            `json:"schema"`
	ProfileID                string            `json:"profile_id"`
	InputLockSHA256          string            `json:"input_lock_sha256"`
	CleanHead                string            `json:"clean_head"`
	CleanTreeSHA256          string            `json:"clean_tree_sha256"`
	MachineIdentitySHA256    string            `json:"machine_identity_sha256"`
	BootIDSHA256             string            `json:"boot_id_sha256"`
	Hardware                 capturedHardware  `json:"hardware"`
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
	Cgroup                   capturedCgroup    `json:"cgroup"`
	WestonSHA256             string            `json:"weston_sha256"`
	Adapter                  capturedAdapter   `json:"adapter"`
	Vulkan                   capturedVulkan    `json:"vulkan"`
	WebGPU                   capturedWebGPU    `json:"webgpu"`
	CalibrationReportSHA256  string            `json:"calibration_report_sha256"`
	ProducerSHA256           string            `json:"producer_sha256"`
	ValidatorSHA256          string            `json:"validator_sha256"`
	SelfSHA256               string            `json:"self_sha256"`
}

type capturedHardware struct {
	CPU             string `json:"cpu"`
	PhysicalCores   int    `json:"physical_cores"`
	HardwareThreads int    `json:"hardware_threads"`
	MemoryBytes     uint64 `json:"memory_bytes"`
	GPU             string `json:"gpu"`
}

type capturedCgroup struct {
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

type capturedAdapter struct {
	Name     string `json:"name"`
	Type     string `json:"type"`
	Headed   bool   `json:"headed"`
	Software bool   `json:"software"`
}

type capturedVulkan struct {
	Available    bool   `json:"available"`
	DeviceSHA256 string `json:"device_sha256"`
}

type capturedWebGPU struct {
	Available        bool `json:"available"`
	SoftwareFallback bool `json:"software_fallback"`
}

type capturePlanProjection struct {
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

type calibrationReportProjection struct {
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

type blankAttemptProjection struct {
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

type blankBaselineProjection struct {
	Schema                             string                   `json:"schema"`
	ProfileID                          string                   `json:"profile_id"`
	LeaseID                            string                   `json:"lease_id"`
	AttemptID                          string                   `json:"attempt_id"`
	WarmupSeconds                      int                      `json:"warmup_seconds"`
	SampleIntervalSeconds              int                      `json:"sample_interval_seconds"`
	SamplesPerAttempt                  int                      `json:"samples_per_attempt"`
	Attempts                           []blankAttemptProjection `json:"attempts"`
	SteadyP95Bytes                     uint64                   `json:"steady_p95_bytes"`
	PeakP95Bytes                       uint64                   `json:"peak_p95_bytes"`
	SteadyLimitBytes                   uint64                   `json:"steady_limit_bytes"`
	PeakLimitBytes                     uint64                   `json:"peak_limit_bytes"`
	CapturedAt                         string                   `json:"captured_at"`
	ExternalCapabilityEvidenceEligible bool                     `json:"external_capability_evidence_eligible"`
	SelfSHA256                         string                   `json:"self_sha256"`
}

type probeCandidate struct {
	Schema   string          `json:"schema"`
	Receipt  externalReceipt `json:"receipt"`
	LeaseID  string          `json:"lease_id"`
	Hardware struct {
		CPU             string `json:"cpu"`
		PhysicalCores   int    `json:"physical_cores"`
		HardwareThreads int    `json:"hardware_threads"`
		MemoryBytes     uint64 `json:"memory_bytes"`
		GPU             string `json:"gpu"`
	} `json:"hardware"`
	HeadedGPU struct {
		Headed   bool   `json:"headed"`
		Software bool   `json:"software"`
		Adapter  string `json:"adapter"`
		Vulkan   bool   `json:"vulkan"`
		WebGPU   bool   `json:"webgpu"`
	} `json:"headed_gpu"`
	Cgroup struct {
		Version          int    `json:"version"`
		AncestryVerified bool   `json:"ancestry_verified"`
		CPUSet           string `json:"cpuset_cpus"`
		CPUMax           string `json:"cpu_max"`
		MemoryMax        uint64 `json:"memory_max"`
		MemoryHigh       uint64 `json:"memory_high"`
		MemorySwapMax    uint64 `json:"memory_swap_max"`
		PidsMax          uint64 `json:"pids_max"`
	} `json:"cgroup"`
	Calibration struct {
		SampleCount int64 `json:"sample_count"`
		MedianNS    int64 `json:"median_ns"`
		CVPPM       int64 `json:"population_cv_ppm"`
	} `json:"calibration"`
	Warmups    int    `json:"warmups"`
	TraceRuns  int    `json:"trace_runs"`
	CapturedAt string `json:"captured_at"`
}

type diagnosticError struct {
	Code string
	Text string
}

func (e *diagnosticError) Error() string {
	return e.Code + ": " + e.Text
}

type negativeFixture struct {
	Schema             string `json:"schema"`
	Category           string `json:"category"`
	Mutation           string `json:"mutation"`
	ExpectedDiagnostic string `json:"expected_diagnostic"`
}

type negativeReport struct {
	Schema                             string   `json:"schema"`
	Status                             string   `json:"status"`
	RejectedCategories                 []string `json:"rejected_categories"`
	ExternalCapabilityEvidenceEligible bool     `json:"external_capability_evidence_eligible"`
	Nonclaims                          []string `json:"nonclaims"`
}

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(argv []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("validate-surface-a11-capability", flag.ContinueOnError)
	flags.SetOutput(stderr)
	root := flags.String("root", ".", "repository root")
	negativeFixtures := flags.String("negative-fixtures", "", "negative fixture directory")
	out := flags.String("out", "", "negative fixture report path")
	selfTest := flags.Bool("self-test", false, "validate the complete local probe contract")
	candidatePath := flags.String("candidate", "", "real external probe candidate")
	receiptPath := flags.String("receipt", "", "real external capture directory")
	profilePath := flags.String("profile", "", "A11 static input lock")
	if err := flags.Parse(argv); err != nil || flags.NArg() != 0 {
		return 2
	}
	selected := 0
	for _, active := range []bool{
		*negativeFixtures != "",
		*selfTest,
		*candidatePath != "",
		*receiptPath != "",
	} {
		if active {
			selected++
		}
	}
	if selected != 1 ||
		(*negativeFixtures != "" && *out == "") ||
		(*receiptPath != "" && *profilePath == "") ||
		(*receiptPath == "" && *profilePath != "") {
		fmt.Fprintln(
			stderr,
			"select exactly one of --negative-fixtures DIR --out FILE, --self-test, --candidate FILE, or --receipt DIR --profile FILE",
		)
		return 2
	}
	absoluteRoot, err := filepath.Abs(*root)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	if *negativeFixtures != "" {
		report, err := validateNegativeFixtures(absoluteRoot, *negativeFixtures)
		if err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		if err := writeExclusiveJSON(*out, report); err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		fmt.Fprintln(stdout, "A11_NEGATIVE_FIXTURES_VALID")
		return 0
	}
	if *selfTest {
		for _, check := range []func(string) error{
			validateStaticInputs,
			validateExternalReceiptSchema,
			validateSchemaDocuments,
			validateSchemaSemantics,
			validateProducerSeparation,
		} {
			if err := check(absoluteRoot); err != nil {
				fmt.Fprintln(stderr, err)
				return 1
			}
		}
		fixtureDir := filepath.Join(
			absoluteRoot,
			"tools/cmd/validate-surface-a11-capability/testdata",
		)
		if _, err := validateNegativeFixtures(absoluteRoot, fixtureDir); err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		fmt.Fprintln(stdout, "A11_SELF_TEST_VALID")
		return 0
	}
	if *receiptPath != "" {
		if err := validateReceiptDirectory(
			absoluteRoot,
			*receiptPath,
			*profilePath,
			time.Now().UTC(),
		); err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		fmt.Fprintln(stdout, "A11_CAPABILITY_VALID")
		return 0
	}
	raw, err := os.ReadFile(*candidatePath)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	var candidate probeCandidate
	if err := strictjson.Decode(raw, &candidate, strictjson.DefaultLimits()); err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	if err := validateProbeCandidate(candidate, time.Now().UTC()); err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	fmt.Fprintln(stdout, "A11_CAPABILITY_VALID")
	return 0
}

func validateStaticInputs(root string) error {
	lockRaw, err := readGolden(root, inputLockPath, inputLockSHA256)
	if err != nil {
		return err
	}
	actionRaw, err := readGolden(root, actionTracePath, actionSHA256)
	if err != nil {
		return err
	}
	calibrationRaw, err := readGolden(root, calibrationPath, calibrationSHA)
	if err != nil {
		return err
	}
	var lock inputLockProjection
	if err := strictjson.DecodeExtensible(
		lockRaw, &lock, strictjson.DefaultLimits(),
	); err != nil {
		return err
	}
	if lock.Schema != "tetra.surface.a11-input-lock.v1" ||
		lock.ProfileID != profileID ||
		lock.Target != "linux-x64" ||
		lock.SelfSHA256 != inputSelfSHA256 {
		return errors.New("A11 static input lock identity mismatch")
	}
	if err := validateExactSelfDigest(lockRaw, lock.SelfSHA256); err != nil {
		return err
	}
	if lock.ActionTrace.Path != actionTracePath ||
		lock.ActionTrace.Bytes != len(actionRaw) ||
		lock.ActionTrace.SHA256 != actionSHA256 {
		return errors.New("A11 action trace binding mismatch")
	}
	if lock.CalibrationFixture.Path != calibrationPath ||
		lock.CalibrationFixture.Bytes != len(calibrationRaw) ||
		lock.CalibrationFixture.SHA256 != calibrationSHA ||
		lock.CalibrationFixture.ExpectedMedianNS != 100000000 ||
		lock.CalibrationFixture.Runs != 21 ||
		len(lock.ChromeArgv) != 23 {
		return errors.New("A11 calibration fixture binding mismatch")
	}
	for _, contract := range schemaContracts[1:] {
		schemaName := schemaNameForPath(contract.Path)
		if !sameStrings(lock.EvidenceSchemas[schemaName], contract.Required) {
			return fmt.Errorf("A11 evidence field list mismatch: %s", schemaName)
		}
	}
	return nil
}

func validateSchemaDocuments(root string) error {
	for _, contract := range schemaContracts {
		raw, err := readGolden(root, contract.Path, contract.SHA256)
		if err != nil {
			return err
		}
		var schema schemaProjection
		if err := strictjson.DecodeExtensible(
			raw, &schema, strictjson.DefaultLimits(),
		); err != nil {
			return err
		}
		if schema.Draft != draft202012 ||
			schema.ID != contract.ID ||
			schema.Type != "object" ||
			schema.AdditionalProperties ||
			!sameStrings(schema.Required, contract.Required) {
			return fmt.Errorf("A11 schema closure mismatch: %s", contract.Path)
		}
	}
	return nil
}

func validateExternalReceiptSchema(root string) error {
	raw, err := readGolden(
		root,
		externalReceiptSchemaPath,
		externalReceiptSchemaSHA256,
	)
	if err != nil {
		return err
	}
	var schema schemaProjection
	if err := strictjson.DecodeExtensible(
		raw,
		&schema,
		strictjson.DefaultLimits(),
	); err != nil {
		return err
	}
	required := []string{
		"schema", "capability_id", "lease_id", "attempt_id", "profile",
		"issued_at", "expires_at", "single_attempt", "credential_names",
		"authorization_classes", "receipt_sha256", "fixture", "binding",
	}
	if schema.Draft != draft202012 ||
		schema.ID != "https://tetra-lang.org/schemas/release/external-capability-receipt.v1.schema.json" ||
		schema.Type != "object" ||
		schema.AdditionalProperties ||
		!sameStrings(schema.Required, required) {
		return errors.New("external capability receipt schema mismatch")
	}
	return nil
}

func validateSchemaSemantics(root string) error {
	type cardinality struct {
		Const    int `json:"const"`
		MinItems int `json:"minItems"`
		MaxItems int `json:"maxItems"`
	}
	var input struct {
		Properties struct {
			ChromeArgv cardinality `json:"chrome_argv"`
		} `json:"properties"`
	}
	if err := decodeExtensibleSchema(
		root,
		"docs/contracts/surface/a11-input-lock.v1.schema.json",
		&input,
	); err != nil {
		return err
	}
	var environment struct {
		Properties struct {
			Argv cardinality `json:"argv"`
		} `json:"properties"`
	}
	if err := decodeExtensibleSchema(
		root,
		"docs/contracts/surface/a11-environment-profile.v1.schema.json",
		&environment,
	); err != nil {
		return err
	}
	var rawManifest struct {
		Properties struct {
			AttemptCount         cardinality `json:"attempt_count"`
			OrderedAttemptSHA256 cardinality `json:"ordered_attempt_sha256"`
		} `json:"properties"`
	}
	if err := decodeExtensibleSchema(
		root,
		"docs/contracts/surface/a11-raw-trace-manifest.v1.schema.json",
		&rawManifest,
	); err != nil {
		return err
	}
	var latency struct {
		Properties struct {
			Warmups          cardinality `json:"warmups"`
			Runs             cardinality `json:"runs"`
			RecomputedMetric struct {
				Properties struct {
					P95Index cardinality `json:"nearest_rank_p95_index"`
				} `json:"properties"`
			} `json:"recomputed_metrics"`
		} `json:"properties"`
		Defs struct {
			Samples cardinality `json:"samples30"`
		} `json:"$defs"`
	}
	if err := decodeExtensibleSchema(
		root,
		"docs/contracts/surface/a11-web-latency.v1.schema.json",
		&latency,
	); err != nil {
		return err
	}
	var soak struct {
		Properties struct {
			Duration cardinality `json:"duration_seconds"`
			Interval cardinality `json:"interval_seconds"`
			Redraw   cardinality `json:"redraw_count"`
		} `json:"properties"`
		Defs struct {
			Samples cardinality `json:"samples1801"`
		} `json:"$defs"`
	}
	if err := decodeExtensibleSchema(
		root,
		"docs/contracts/surface/a11-soak.v1.schema.json",
		&soak,
	); err != nil {
		return err
	}
	var pairs struct {
		Properties struct {
			PairCount    cardinality `json:"pair_count"`
			PairOrder    cardinality `json:"pair_order"`
			BlankSamples cardinality `json:"blank_samples"`
		} `json:"properties"`
		Defs struct {
			Samples     cardinality `json:"samples30"`
			Nonnegative cardinality `json:"nonnegative30"`
			Positive    cardinality `json:"positive30"`
		} `json:"$defs"`
	}
	if err := decodeExtensibleSchema(
		root,
		"docs/contracts/surface/a11-pairs.v2.schema.json",
		&pairs,
	); err != nil {
		return err
	}
	if input.Properties.ChromeArgv.MinItems != 23 ||
		input.Properties.ChromeArgv.MaxItems != 23 ||
		environment.Properties.Argv.MinItems != 23 ||
		environment.Properties.Argv.MaxItems != 23 ||
		rawManifest.Properties.AttemptCount.Const != 33 ||
		rawManifest.Properties.OrderedAttemptSHA256.MinItems != 33 ||
		rawManifest.Properties.OrderedAttemptSHA256.MaxItems != 33 ||
		latency.Properties.Warmups.Const != 3 ||
		latency.Properties.Runs.Const != 30 ||
		latency.Properties.RecomputedMetric.Properties.P95Index.Const != 29 ||
		latency.Defs.Samples.MinItems != 30 ||
		latency.Defs.Samples.MaxItems != 30 ||
		soak.Properties.Duration.Const != 1800 ||
		soak.Properties.Interval.Const != 1 ||
		soak.Properties.Redraw.Const != 0 ||
		soak.Defs.Samples.MinItems != 1801 ||
		soak.Defs.Samples.MaxItems != 1801 ||
		pairs.Properties.PairCount.Const != 30 ||
		pairs.Properties.PairOrder.MinItems != 30 ||
		pairs.Properties.PairOrder.MaxItems != 30 ||
		pairs.Properties.BlankSamples.MinItems != 30 ||
		pairs.Properties.BlankSamples.MaxItems != 30 ||
		pairs.Defs.Samples.MinItems != 30 ||
		pairs.Defs.Nonnegative.MinItems != 30 ||
		pairs.Defs.Positive.MinItems != 30 {
		return errors.New("A11 schema measurement cardinality mismatch")
	}
	for _, contract := range schemaContracts {
		raw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(contract.Path)))
		if err != nil {
			return err
		}
		var schema map[string]any
		if err := strictjson.DecodeUseNumber(
			raw,
			&schema,
			strictjson.DefaultLimits(),
		); err != nil {
			return err
		}
		if err := validateLocalSchemaRefs(schema, schema); err != nil {
			return fmt.Errorf("%s: %w", contract.Path, err)
		}
	}
	return nil
}

func decodeExtensibleSchema(root, relative string, value any) error {
	raw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(relative)))
	if err != nil {
		return err
	}
	return strictjson.DecodeExtensible(raw, value, strictjson.DefaultLimits())
}

func validateLocalSchemaRefs(root map[string]any, value any) error {
	switch current := value.(type) {
	case map[string]any:
		for key, child := range current {
			if key == "$ref" {
				reference, ok := child.(string)
				if !ok || !strings.HasPrefix(reference, "#/$defs/") {
					return fmt.Errorf("unsupported schema reference %v", child)
				}
				name := strings.TrimPrefix(reference, "#/$defs/")
				definitions, ok := root["$defs"].(map[string]any)
				if !ok {
					return errors.New("schema reference has no $defs object")
				}
				if _, ok := definitions[name]; !ok {
					return fmt.Errorf("unresolved schema reference %s", reference)
				}
			}
			if err := validateLocalSchemaRefs(root, child); err != nil {
				return err
			}
		}
	case []any:
		for _, child := range current {
			if err := validateLocalSchemaRefs(root, child); err != nil {
				return err
			}
		}
	}
	return nil
}

func validateProducerSeparation(root string) error {
	paths := []string{
		"tools/cmd/capture-surface-a11-capability/main.go",
		"tools/cmd/perf-env-capture/main.go",
		"tools/cmd/validate-surface-a11-capability/main.go",
	}
	digests := map[string]string{}
	for _, path := range paths {
		raw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(path)))
		if err != nil {
			return err
		}
		digest := sha256Hex(raw)
		if prior, exists := digests[digest]; exists {
			return fmt.Errorf("A11 producer/validator source alias: %s and %s", prior, path)
		}
		digests[digest] = path
	}
	return nil
}

func validateReceiptDirectory(
	root string,
	directory string,
	profilePath string,
	now time.Time,
) error {
	if !filepath.IsAbs(directory) {
		directory = filepath.Join(root, directory)
	}
	if !filepath.IsAbs(profilePath) {
		profilePath = filepath.Join(root, profilePath)
	}
	lockRaw, err := os.ReadFile(profilePath)
	if err != nil {
		return err
	}
	if sha256Hex(lockRaw) != inputLockSHA256 {
		return errors.New("A11 receipt profile differs from the frozen input lock")
	}
	var lock inputLockProjection
	if err := strictjson.DecodeExtensible(
		lockRaw,
		&lock,
		strictjson.DefaultLimits(),
	); err != nil {
		return err
	}
	if err := validateCaptureDirectoryShape(directory); err != nil {
		return err
	}

	var receipt externalReceipt
	receiptRaw, err := os.ReadFile(
		filepath.Join(directory, "capability-receipt.json"),
	)
	if err != nil {
		return err
	}
	if err := strictjson.DecodeUseNumber(
		receiptRaw,
		&receipt,
		strictjson.DefaultLimits(),
	); err != nil {
		return err
	}
	if err := validateExternalReceipt(receipt, now); err != nil {
		return err
	}
	if sha256Hex(receiptRaw) == strings.Repeat("0", 64) {
		return errors.New("A11 receipt bytes have an invalid digest")
	}

	var plan capturePlanProjection
	if _, err := decodeStrictFile(
		filepath.Join(directory, "capture-plan.json"),
		&plan,
	); err != nil {
		return err
	}
	if plan.Schema != "tetra.surface.a11-capability-capture-plan.v1" ||
		plan.CapabilityID != capabilityID ||
		plan.LeaseID != receipt.LeaseID ||
		plan.AttemptID != receipt.AttemptID ||
		plan.ProfileID != profileID ||
		plan.CalibrationRuns != 21 ||
		plan.BlankRuns != 30 ||
		!plan.Headed ||
		plan.EnvironmentProfile != "environment-profile.json" ||
		plan.CalibrationReport != "calibration-report.json" ||
		plan.BlankBaselines != "blank-baselines.json" ||
		plan.ExternalCapabilityEvidenceEligible {
		return errors.New("A11 capture plan mismatch")
	}

	calibrationPath := filepath.Join(directory, plan.CalibrationReport)
	var calibration calibrationReportProjection
	calibrationRaw, err := decodeStrictFile(calibrationPath, &calibration)
	if err != nil {
		return err
	}
	if err := validateCalibrationReport(calibration); err != nil {
		return err
	}
	if err := validateObservedThermalState(calibration); err != nil {
		return err
	}

	var blank blankBaselineProjection
	if _, err := decodeStrictFile(
		filepath.Join(directory, plan.BlankBaselines),
		&blank,
	); err != nil {
		return err
	}
	if err := validateBlankBaselines(blank, receipt, directory, now); err != nil {
		return err
	}

	var environment capturedEnvironmentProfile
	if _, err := decodeStrictFile(
		filepath.Join(directory, plan.EnvironmentProfile),
		&environment,
	); err != nil {
		return err
	}
	if environment.CalibrationReportSHA256 != sha256Hex(calibrationRaw) {
		return errors.New("A11 calibration report digest mismatch")
	}
	if err := validateCapturedEnvironment(root, lockRaw, lock, environment); err != nil {
		return err
	}
	return nil
}

func validateCaptureDirectoryShape(directory string) error {
	entries, err := os.ReadDir(directory)
	if err != nil {
		return err
	}
	expected := map[string]bool{
		"blank-baselines.json":     true,
		"calibration-report.json":  true,
		"capability-receipt.json":  true,
		"capture-plan.json":        true,
		"environment-profile.json": true,
	}
	for attempt := 1; attempt <= 30; attempt++ {
		expected[fmt.Sprintf("blank-%02d.stderr", attempt)] = true
	}
	if len(entries) != len(expected) {
		return errors.New("A11 capture directory cardinality mismatch")
	}
	for _, entry := range entries {
		if !expected[entry.Name()] ||
			entry.IsDir() ||
			entry.Type()&os.ModeSymlink != 0 {
			return fmt.Errorf("unexpected A11 capture entry: %s", entry.Name())
		}
	}
	return nil
}

func validateExternalReceipt(value externalReceipt, now time.Time) error {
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
		return diag("A11_RECEIPT_FIXTURE", "receipt identity or non-fixture contract failed")
	}
	issued, err := time.Parse(time.RFC3339, value.IssuedAt)
	if err != nil {
		return diag("A11_LEASE_MISMATCH", "invalid receipt issue time")
	}
	expires, err := time.Parse(time.RFC3339, value.ExpiresAt)
	if err != nil ||
		now.Before(issued) ||
		!now.Before(expires) ||
		!expires.After(issued) {
		return diag("A11_LEASE_MISMATCH", "lease identity, freshness, or validity mismatch")
	}
	want := value.ReceiptSHA256
	value.ReceiptSHA256 = ""
	compact, err := json.Marshal(value)
	if err != nil {
		return err
	}
	digest := sha256Hex(append(
		[]byte("tetra.external-capability-receipt.v1\x00"),
		compact...,
	))
	if want != digest {
		return diag("A11_RECEIPT_FIXTURE", "receipt digest mismatch")
	}
	return nil
}

func validateCalibrationReport(value calibrationReportProjection) error {
	if value.Schema != "tetra.surface.a11-calibration-report.v1" ||
		value.ProfileID != profileID ||
		value.Clock != "CLOCK_MONOTONIC" ||
		len(value.CPUAffinity) != 1 ||
		value.CPUAffinity[0] != 0 ||
		len(value.SamplesNS) != 21 ||
		len(value.ThermalThrottleBefore) == 0 ||
		!sameUint64Map(value.ThermalThrottleBefore, value.ThermalThrottleAfter) ||
		value.MaxTemperatureMillicelsius <= 0 ||
		value.MaxTemperatureMillicelsius > 80000 {
		return diag("A11_CALIBRATION", "calibration report identity mismatch")
	}
	sorted := append([]int64(nil), value.SamplesNS...)
	sort.Slice(sorted, func(left, right int) bool { return sorted[left] < sorted[right] })
	median := sorted[len(sorted)/2]
	for _, sample := range value.SamplesNS {
		if sample <= 0 {
			return diag("A11_CALIBRATION", "calibration sample is not positive")
		}
	}
	cvPPM, withinCVLimit := recomputeCalibrationCVPPM(value.SamplesNS)
	if value.MedianNS != median ||
		value.PopulationCV != cvPPM ||
		median < 95000000 ||
		median > 105000000 ||
		!withinCVLimit {
		return diag("A11_CALIBRATION", "calibration median or population CV mismatch")
	}
	return nil
}

func recomputeCalibrationCVPPM(samples []int64) (int64, bool) {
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

func sameUint64Map(left, right map[string]uint64) bool {
	if len(left) != len(right) {
		return false
	}
	for key, value := range left {
		if right[key] != value {
			return false
		}
	}
	return true
}

func validateObservedThermalState(value calibrationReportProjection) error {
	paths, err := filepath.Glob(
		"/sys/devices/system/cpu/cpu[0-9]*/thermal_throttle/*throttle_count",
	)
	if err != nil || len(paths) == 0 {
		return diag("A11_CALIBRATION", "thermal throttle counters are unavailable")
	}
	observed := make(map[string]uint64, len(paths))
	for _, path := range paths {
		raw, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		count, err := strconv.ParseUint(strings.TrimSpace(string(raw)), 10, 64)
		if err != nil {
			return err
		}
		observed[path] = count
	}
	if !sameUint64Map(observed, value.ThermalThrottleAfter) {
		return diag("A11_CALIBRATION", "thermal throttle state changed after calibration")
	}
	temperaturePaths, err := filepath.Glob("/sys/class/thermal/thermal_zone*/temp")
	if err != nil || len(temperaturePaths) == 0 {
		return diag("A11_CALIBRATION", "temperature sensors are unavailable")
	}
	for _, path := range temperaturePaths {
		raw, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		temperature, err := strconv.ParseInt(strings.TrimSpace(string(raw)), 10, 64)
		if err != nil || temperature > 80000 {
			return diag("A11_CALIBRATION", "temperature exceeds 80 C")
		}
	}
	return nil
}

func validateBlankBaselines(
	value blankBaselineProjection,
	receipt externalReceipt,
	directory string,
	now time.Time,
) error {
	if value.Schema != "tetra.surface.a11-blank-baselines.v1" ||
		value.ProfileID != profileID ||
		value.LeaseID != receipt.LeaseID ||
		value.AttemptID != receipt.AttemptID ||
		value.WarmupSeconds != 10 ||
		value.SampleIntervalSeconds != 1 ||
		value.SamplesPerAttempt != 600 ||
		len(value.Attempts) != 30 ||
		value.SteadyLimitBytes != 728*1024*1024 ||
		value.PeakLimitBytes != 960*1024*1024 ||
		value.ExternalCapabilityEvidenceEligible {
		return diag("A11_SAMPLE_COUNT", "blank baseline report shape mismatch")
	}
	capturedAt, err := time.Parse(time.RFC3339, value.CapturedAt)
	if err != nil ||
		capturedAt.After(now) ||
		now.Sub(capturedAt) > maxFreshness {
		return diag("A11_FRESHNESS", "blank baseline report is stale")
	}
	wantSelf := value.SelfSHA256
	value.SelfSHA256 = strings.Repeat("0", 64)
	compact, err := canonicalJSON(value)
	if err != nil {
		return err
	}
	if wantSelf != sha256Hex(compact) {
		return errors.New("A11 blank baseline self digest mismatch")
	}
	steady := make([]uint64, len(value.Attempts))
	peak := make([]uint64, len(value.Attempts))
	for index, attempt := range value.Attempts {
		if attempt.Attempt != index+1 ||
			attempt.ChromeProduct != "Chrome/148.0.7778.97" ||
			!strings.Contains(strings.ToLower(
				attempt.GPUVendor+" "+attempt.GPUDevice+" "+attempt.GPUDriver,
			), "intel") ||
			!strings.Contains(strings.ToLower(attempt.VulkanStatus), "enabled") ||
			!strings.Contains(strings.ToLower(attempt.WebGPUStatus), "enabled") ||
			attempt.SoftwareRendering ||
			!strings.HasPrefix(attempt.CgroupPath, "/") ||
			attempt.ProcessCount < 1 ||
			len(attempt.MemorySamplesBytes) != 600 ||
			!attempt.AncestryVerified ||
			attempt.UnexpectedReplacement ||
			attempt.StderrBytes < 0 ||
			attempt.StderrBytes > 16<<20 ||
			!isSHA256(attempt.StderrSHA256) {
			return diag("A11_SAMPLE_COUNT", "blank baseline attempt mismatch")
		}
		steady[index] = nearestRankUint64(attempt.MemorySamplesBytes, 50, 100)
		peak[index] = attempt.PeakMemoryBytes
		if attempt.SteadyMemoryBytes != steady[index] {
			return errors.New("A11 blank steady median mismatch")
		}
		logDigest, err := fileSHA256(filepath.Join(
			directory,
			fmt.Sprintf("blank-%02d.stderr", index+1),
		))
		logInfo, statErr := os.Stat(filepath.Join(
			directory,
			fmt.Sprintf("blank-%02d.stderr", index+1),
		))
		if err != nil ||
			statErr != nil ||
			logInfo.Size() != attempt.StderrBytes ||
			logDigest != attempt.StderrSHA256 {
			return fmt.Errorf("A11 blank stderr digest mismatch: attempt %d", index+1)
		}
	}
	steadyP95 := nearestRankUint64(steady, 95, 100)
	peakP95 := nearestRankUint64(peak, 95, 100)
	if value.SteadyP95Bytes != steadyP95 ||
		value.PeakP95Bytes != peakP95 {
		return errors.New("A11 blank p95 recomputation mismatch")
	}
	if steadyP95 > value.SteadyLimitBytes ||
		peakP95 > value.PeakLimitBytes {
		return errors.New("A11 blank browser memory limit exceeded")
	}
	return nil
}

func validateCapturedEnvironment(
	root string,
	lockRaw []byte,
	lock inputLockProjection,
	value capturedEnvironmentProfile,
) error {
	if value.Schema != "tetra.surface.environment-profile.v1" ||
		value.ProfileID != profileID ||
		value.InputLockSHA256 != sha256Hex(lockRaw) {
		return errors.New("A11 captured environment identity mismatch")
	}
	wantSelf := value.SelfSHA256
	value.SelfSHA256 = strings.Repeat("0", 64)
	compact, err := canonicalJSON(value)
	if err != nil {
		return err
	}
	if wantSelf != sha256Hex(compact) {
		return errors.New("A11 environment profile self digest mismatch")
	}
	if !isSHA1(value.CleanHead) ||
		!allSHA256(
			value.CleanTreeSHA256,
			value.MachineIdentitySHA256,
			value.BootIDSHA256,
			value.BIOSSHA256,
			value.MicrocodeSHA256,
			value.DIMMSHA256,
			value.PCISHA256,
			value.BrowserExecutableSHA256,
			value.ElectronExecutableSHA256,
			value.WestonSHA256,
			value.Vulkan.DeviceSHA256,
			value.CalibrationReportSHA256,
			value.ProducerSHA256,
			value.ValidatorSHA256,
			wantSelf,
		) {
		return errors.New("A11 environment profile contains an invalid digest")
	}
	if value.Hardware != (capturedHardware{
		CPU:             "Intel N100",
		PhysicalCores:   4,
		HardwareThreads: 4,
		MemoryBytes:     17179869184,
		GPU:             "Intel UHD integrated",
	}) {
		return diag("A11_HARDWARE_PROFILE", "captured hardware mismatch")
	}
	if value.Cgroup.Version != 2 ||
		!value.Cgroup.AncestryVerified ||
		value.Cgroup.CPUSet != "0-3" ||
		value.Cgroup.CPUMax != "max 100000" ||
		value.Cgroup.MemoryMax != 4294967296 ||
		value.Cgroup.MemoryHigh != 4294967296 ||
		value.Cgroup.MemorySwapMax != 0 ||
		value.Cgroup.PidsMax != 512 {
		return diag("A11_CGROUP_ANCESTRY", "captured cgroup mismatch")
	}
	if value.Adapter != (capturedAdapter{
		Name: "Intel UHD integrated", Type: "integrated-gpu",
		Headed: true, Software: false,
	}) ||
		!value.Vulkan.Available ||
		!value.WebGPU.Available ||
		value.WebGPU.SoftwareFallback {
		return diag("A11_HEADED_GPU", "captured headed GPU mismatch")
	}
	if !sameNamedVersions(value.Packages, lock.Packages) ||
		len(value.RuntimeFileSHA256) != len(lock.RuntimeFiles) {
		return errors.New("A11 package or runtime-file cardinality mismatch")
	}
	for _, pkg := range lock.Packages {
		raw, err := exec.Command(
			"/usr/bin/dpkg-query",
			"-W",
			"-f=${Version}",
			pkg.Name,
		).Output()
		if err != nil || strings.TrimSpace(string(raw)) != pkg.Version {
			return fmt.Errorf("A11 observed package drift: %s", pkg.Name)
		}
	}
	for _, runtimeFile := range lock.RuntimeFiles {
		digest, exists := value.RuntimeFileSHA256[runtimeFile.Path]
		if !exists || !isSHA256(digest) {
			return fmt.Errorf("A11 runtime-file digest missing: %s", runtimeFile.Path)
		}
		observed, err := fileSHA256(runtimeFile.Path)
		if err != nil || observed != digest {
			return fmt.Errorf("A11 runtime-file drift: %s", runtimeFile.Path)
		}
	}
	if err := validateCapturedArgv(lock.ChromeArgv, value); err != nil {
		return err
	}
	if len(value.Environment) != 5 ||
		value.Environment["LC_ALL"] != "C.UTF-8" ||
		value.Environment["TZ"] != "UTC" ||
		!filepath.IsAbs(value.Environment["XDG_RUNTIME_DIR"]) ||
		value.Environment["WAYLAND_DISPLAY"] == "" ||
		value.Environment["DBUS_SESSION_BUS_ADDRESS"] == "" {
		return errors.New("A11 captured environment variables mismatch")
	}
	if err := validateObservedIdentity(root, value); err != nil {
		return err
	}
	return nil
}

func validateCapturedArgv(
	frozen []string,
	value capturedEnvironmentProfile,
) error {
	if len(frozen) != 23 || len(value.Argv) != len(frozen) {
		return errors.New("A11 Chrome argv count mismatch")
	}
	chrome := value.Argv[0]
	if !filepath.IsAbs(chrome) {
		return errors.New("A11 Chrome executable is not absolute")
	}
	chromeDigest, err := fileSHA256(chrome)
	if err != nil || chromeDigest != value.BrowserExecutableSHA256 {
		return errors.New("A11 Chrome executable digest mismatch")
	}
	profileDir := ""
	port := ""
	for _, argument := range value.Argv {
		if strings.HasPrefix(argument, "--user-data-dir=") {
			profileDir = strings.TrimPrefix(argument, "--user-data-dir=")
		}
		if strings.HasPrefix(argument, "http://127.0.0.1:") &&
			strings.HasSuffix(argument, "/index.html") {
			port = strings.TrimSuffix(
				strings.TrimPrefix(argument, "http://127.0.0.1:"),
				"/index.html",
			)
		}
	}
	portNumber, err := strconv.Atoi(port)
	if !filepath.IsAbs(profileDir) || err != nil || portNumber < 1 || portNumber > 65535 {
		return errors.New("A11 Chrome argv substitutions mismatch")
	}
	for index, expected := range frozen {
		expected = strings.ReplaceAll(expected, "${CHROME_EXE}", chrome)
		expected = strings.ReplaceAll(expected, "${ATTEMPT_PROFILE_DIR}", profileDir)
		expected = strings.ReplaceAll(expected, "${LOOPBACK_PORT}", port)
		if value.Argv[index] != expected {
			return fmt.Errorf("A11 Chrome argv mismatch at index %d", index)
		}
	}
	electron := os.Getenv("ELECTRON_EXE")
	electronDigest, err := fileSHA256(electron)
	if !filepath.IsAbs(electron) ||
		err != nil ||
		electronDigest != value.ElectronExecutableSHA256 {
		return errors.New("A11 Electron executable digest mismatch")
	}
	return nil
}

func validateObservedIdentity(root string, value capturedEnvironmentProfile) error {
	if err := validateObservedHardwareAndCgroup(value); err != nil {
		return err
	}
	status, err := exec.Command(
		"/usr/bin/git",
		"-C",
		root,
		"status",
		"--porcelain=v1",
		"--untracked-files=all",
	).Output()
	if err != nil || len(status) != 0 {
		return errors.New("A11 validation requires a clean source tree")
	}
	head, err := exec.Command("/usr/bin/git", "-C", root, "rev-parse", "HEAD").Output()
	if err != nil || strings.TrimSpace(string(head)) != value.CleanHead {
		return errors.New("A11 clean HEAD mismatch")
	}
	index, err := exec.Command("/usr/bin/git", "-C", root, "ls-files", "-s").Output()
	if err != nil || sha256Hex(index) != value.CleanTreeSHA256 {
		return errors.New("A11 clean tree digest mismatch")
	}
	producerSHA, err := fileSHA256(
		filepath.Join(root, "tools/cmd/perf-env-capture/main.go"),
	)
	if err != nil || producerSHA != value.ProducerSHA256 {
		return errors.New("A11 environment producer identity mismatch")
	}
	validatorSHA, err := fileSHA256(
		filepath.Join(root, "tools/cmd/validate-surface-a11-capability/main.go"),
	)
	if err != nil || validatorSHA != value.ValidatorSHA256 ||
		validatorSHA == producerSHA {
		return errors.New("A11 independent validator identity mismatch")
	}
	observed := map[string]string{
		"machine":   hashObservedFiles("/etc/machine-id"),
		"boot":      hashObservedFiles("/proc/sys/kernel/random/boot_id"),
		"bios":      hashObservedFiles("/sys/class/dmi/id/bios_version", "/sys/class/dmi/id/bios_date"),
		"microcode": hashObservedMicrocode(),
		"dimm":      hashObservedDIMMIdentity(),
		"pci":       hashObservedFiles("/sys/bus/pci/devices"),
		"weston":    hashObservedFiles("/usr/bin/weston"),
		"vulkan":    hashObservedGPUIdentity(),
	}
	expected := map[string]string{
		"machine":   value.MachineIdentitySHA256,
		"boot":      value.BootIDSHA256,
		"bios":      value.BIOSSHA256,
		"microcode": value.MicrocodeSHA256,
		"dimm":      value.DIMMSHA256,
		"pci":       value.PCISHA256,
		"weston":    value.WestonSHA256,
		"vulkan":    value.Vulkan.DeviceSHA256,
	}
	for name, digest := range observed {
		if digest != expected[name] {
			return fmt.Errorf("A11 observed %s identity drift", name)
		}
	}
	return nil
}

func validateObservedHardwareAndCgroup(value capturedEnvironmentProfile) error {
	cpuRaw, err := os.ReadFile("/proc/cpuinfo")
	if err != nil {
		return err
	}
	cpuText := string(cpuRaw)
	if !strings.Contains(cpuText, "Intel(R) N100") &&
		!strings.Contains(cpuText, "Intel N100") {
		return diag("A11_HARDWARE_PROFILE", "observed CPU is not Intel N100")
	}
	threads := 0
	for _, line := range strings.Split(cpuText, "\n") {
		if strings.HasPrefix(line, "processor") {
			threads++
		}
	}
	cores := map[string]bool{}
	for cpu := 0; cpu < 4; cpu++ {
		raw, err := os.ReadFile(fmt.Sprintf(
			"/sys/devices/system/cpu/cpu%d/topology/core_id",
			cpu,
		))
		if err != nil {
			return err
		}
		cores[strings.TrimSpace(string(raw))] = true
	}
	blockRaw, err := os.ReadFile("/sys/devices/system/memory/block_size_bytes")
	if err != nil {
		return err
	}
	blockSize, err := strconv.ParseUint(strings.TrimSpace(string(blockRaw)), 16, 64)
	if err != nil {
		return err
	}
	blocks, err := filepath.Glob("/sys/devices/system/memory/memory[0-9]*")
	if err != nil {
		return err
	}
	if threads != value.Hardware.HardwareThreads ||
		len(cores) != value.Hardware.PhysicalCores ||
		blockSize*uint64(len(blocks)) != value.Hardware.MemoryBytes {
		return diag("A11_HARDWARE_PROFILE", "observed CPU or memory topology drift")
	}
	vendor, err := os.ReadFile("/sys/class/drm/renderD128/device/vendor")
	if err != nil || strings.TrimSpace(string(vendor)) != "0x8086" {
		return diag("A11_HEADED_GPU", "observed GPU vendor drift")
	}
	cgroupRaw, err := os.ReadFile("/proc/self/cgroup")
	if err != nil {
		return err
	}
	line := strings.TrimSpace(string(cgroupRaw))
	if !strings.HasPrefix(line, "0::/") {
		return diag("A11_CGROUP_ANCESTRY", "validator is outside cgroup v2")
	}
	path := strings.TrimPrefix(line, "0::")
	if path != value.Cgroup.Path {
		return diag("A11_CGROUP_ANCESTRY", "validator cgroup path drift")
	}
	base := filepath.Join("/sys/fs/cgroup", filepath.Clean(path))
	expected := map[string]string{
		"cpuset.cpus.effective": value.Cgroup.CPUSet,
		"cpu.max":               value.Cgroup.CPUMax,
		"memory.max":            strconv.FormatUint(value.Cgroup.MemoryMax, 10),
		"memory.high":           strconv.FormatUint(value.Cgroup.MemoryHigh, 10),
		"memory.swap.max":       strconv.FormatUint(value.Cgroup.MemorySwapMax, 10),
		"pids.max":              strconv.FormatUint(value.Cgroup.PidsMax, 10),
	}
	for name, want := range expected {
		raw, err := os.ReadFile(filepath.Join(base, name))
		if err != nil || strings.TrimSpace(string(raw)) != want {
			return diag("A11_CGROUP_ANCESTRY", "observed cgroup limit drift")
		}
	}
	return nil
}

func decodeStrictFile(path string, value any) ([]byte, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	if err := strictjson.Decode(raw, value, strictjson.DefaultLimits()); err != nil {
		return nil, err
	}
	return raw, nil
}

func nearestRankUint64(values []uint64, numerator, denominator int) uint64 {
	sorted := append([]uint64(nil), values...)
	sort.Slice(sorted, func(left, right int) bool { return sorted[left] < sorted[right] })
	rank := (len(sorted)*numerator + denominator - 1) / denominator
	return sorted[rank-1]
}

func sameNamedVersions(left, right []namedVersion) bool {
	if len(left) != len(right) {
		return false
	}
	for index := range left {
		if left[index] != right[index] {
			return false
		}
	}
	return true
}

func isSHA1(value string) bool {
	return isLowerHex(value, 40)
}

func isSHA256(value string) bool {
	return isLowerHex(value, 64)
}

func allSHA256(values ...string) bool {
	for _, value := range values {
		if !isSHA256(value) {
			return false
		}
	}
	return true
}

func isLowerHex(value string, length int) bool {
	if len(value) != length {
		return false
	}
	_, err := hex.DecodeString(value)
	return err == nil && value == strings.ToLower(value)
}

func fileSHA256(path string) (string, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	return sha256Hex(raw), nil
}

func hashObservedFiles(paths ...string) string {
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

func hashObservedMicrocode() string {
	paths, _ := filepath.Glob(
		"/sys/devices/system/cpu/cpu[0-9]*/microcode/version",
	)
	sort.Strings(paths)
	return hashObservedFiles(paths...)
}

func hashObservedDIMMIdentity() string {
	paths, _ := filepath.Glob("/sys/firmware/dmi/entries/17-*/raw")
	sort.Strings(paths)
	if len(paths) == 0 {
		return hashObservedFiles("/sys/devices/system/memory/block_size_bytes")
	}
	return hashObservedFiles(paths...)
}

func hashObservedGPUIdentity() string {
	return hashObservedFiles(
		"/sys/class/drm/renderD128/device/vendor",
		"/sys/class/drm/renderD128/device/device",
		"/sys/class/drm/renderD128/device/revision",
	)
}

func validateProbeCandidate(candidate probeCandidate, now time.Time) error {
	if candidate.Schema != "tetra.surface.a11-capability-probe.v1" {
		return diag("A11_RECEIPT_FIXTURE", "receipt identity or non-fixture contract failed")
	}
	if err := validateExternalReceipt(candidate.Receipt, now); err != nil {
		return err
	}
	if candidate.LeaseID == "" ||
		candidate.LeaseID != candidate.Receipt.LeaseID ||
		candidate.Receipt.AttemptID == "" {
		return diag("A11_LEASE_MISMATCH", "lease identity or validity mismatch")
	}
	if candidate.Hardware.CPU != "Intel N100" ||
		candidate.Hardware.PhysicalCores != 4 ||
		candidate.Hardware.HardwareThreads != 4 ||
		candidate.Hardware.MemoryBytes != 17179869184 ||
		candidate.Hardware.GPU != "Intel UHD integrated" {
		return diag("A11_HARDWARE_PROFILE", "hardware differs from the frozen N100 profile")
	}
	if !candidate.HeadedGPU.Headed ||
		candidate.HeadedGPU.Software ||
		candidate.HeadedGPU.Adapter != "Intel UHD integrated" ||
		!candidate.HeadedGPU.Vulkan ||
		!candidate.HeadedGPU.WebGPU {
		return diag("A11_HEADED_GPU", "headed hardware GPU contract failed")
	}
	if candidate.Cgroup.Version != 2 ||
		!candidate.Cgroup.AncestryVerified ||
		candidate.Cgroup.CPUSet != "0-3" ||
		candidate.Cgroup.CPUMax != "max 100000" ||
		candidate.Cgroup.MemoryMax != 4294967296 ||
		candidate.Cgroup.MemoryHigh != 4294967296 ||
		candidate.Cgroup.MemorySwapMax != 0 ||
		candidate.Cgroup.PidsMax != 512 {
		return diag("A11_CGROUP_ANCESTRY", "cgroup v2 ancestry or limits mismatch")
	}
	if candidate.Calibration.SampleCount != 21 ||
		candidate.Calibration.MedianNS < 95000000 ||
		candidate.Calibration.MedianNS > 105000000 ||
		candidate.Calibration.CVPPM > 30000 {
		return diag("A11_CALIBRATION", "calibration count, median, or CV mismatch")
	}
	if candidate.Warmups != 3 || candidate.TraceRuns != expectedTraceRun {
		return diag("A11_SAMPLE_COUNT", "A11 requires three warmups and 30 traces")
	}
	captured, err := time.Parse(time.RFC3339, candidate.CapturedAt)
	if err != nil ||
		captured.After(now) ||
		now.Sub(captured) > maxFreshness {
		return diag("A11_FRESHNESS", "capture is outside the 15-minute window")
	}
	return nil
}

func validateNegativeFixtures(root, directory string) (negativeReport, error) {
	if err := validateStaticInputs(root); err != nil {
		return negativeReport{}, err
	}
	entries, err := os.ReadDir(directory)
	if err != nil {
		return negativeReport{}, err
	}
	expected := map[string]string{
		"calibration.json":     "calibration",
		"cgroup-ancestry.json": "cgroup-ancestry",
		"freshness.json":       "freshness",
		"hardware.json":        "hardware",
		"headed-gpu.json":      "headed-gpu",
		"lease.json":           "lease",
		"receipt.json":         "receipt",
		"sample-count.json":    "sample-count",
	}
	if len(entries) != len(expected) {
		return negativeReport{}, errors.New("A11 negative fixture cardinality mismatch")
	}
	now := time.Date(2026, 7, 30, 12, 0, 0, 0, time.UTC)
	var rejected []string
	for _, entry := range entries {
		category, known := expected[entry.Name()]
		if !known || entry.IsDir() {
			return negativeReport{}, fmt.Errorf("unknown A11 negative fixture: %s", entry.Name())
		}
		raw, err := os.ReadFile(filepath.Join(directory, entry.Name()))
		if err != nil {
			return negativeReport{}, err
		}
		var fixture negativeFixture
		if err := strictjson.Decode(raw, &fixture, strictjson.DefaultLimits()); err != nil {
			return negativeReport{}, err
		}
		if fixture.Schema != "tetra.surface.a11-negative-fixture.v1" ||
			fixture.Category != category {
			return negativeReport{}, fmt.Errorf("A11 fixture identity mismatch: %s", entry.Name())
		}
		candidate := validProbeCandidate(now)
		if err := applyMutation(&candidate, fixture.Mutation, now); err != nil {
			return negativeReport{}, err
		}
		got := validateProbeCandidate(candidate, now)
		var diagnostic *diagnosticError
		if !errors.As(got, &diagnostic) || diagnostic.Code != fixture.ExpectedDiagnostic {
			return negativeReport{}, fmt.Errorf(
				"A11 fixture %s diagnostic = %v, want %s",
				entry.Name(),
				got,
				fixture.ExpectedDiagnostic,
			)
		}
		rejected = append(rejected, category)
	}
	sort.Strings(rejected)
	return negativeReport{
		Schema:                             "tetra.surface.a11-negative-fixture-report.v1",
		Status:                             "PASS",
		RejectedCategories:                 rejected,
		ExternalCapabilityEvidenceEligible: false,
		Nonclaims: []string{
			"No fixture proves Intel N100 availability.",
			"No fixture is an external capability receipt.",
			"No browser samples are synthesized by this validator.",
		},
	}, nil
}

func validProbeCandidate(now time.Time) probeCandidate {
	var candidate probeCandidate
	candidate.Schema = "tetra.surface.a11-capability-probe.v1"
	candidate.Receipt = externalReceipt{
		Schema:               "tetra.external-capability-receipt.v1",
		CapabilityID:         capabilityID,
		LeaseID:              "negative-vector-lease",
		AttemptID:            "negative-vector-attempt",
		Profile:              profileID,
		IssuedAt:             now.Add(-time.Minute).Format(time.RFC3339),
		ExpiresAt:            now.Add(time.Minute).Format(time.RFC3339),
		SingleAttempt:        true,
		CredentialNames:      []string{"TETRA_A11_CAPABILITY_LEASE"},
		AuthorizationClasses: []string{"external-compute-lease"},
		ReceiptSHA256:        "",
		Fixture:              false,
		Binding:              map[string]any{"profile_id": profileID},
	}
	receiptForDigest := candidate.Receipt
	compact, err := json.Marshal(receiptForDigest)
	if err != nil {
		panic(err)
	}
	candidate.Receipt.ReceiptSHA256 = sha256Hex(append(
		[]byte("tetra.external-capability-receipt.v1\x00"),
		compact...,
	))
	candidate.LeaseID = candidate.Receipt.LeaseID
	candidate.Hardware.CPU = "Intel N100"
	candidate.Hardware.PhysicalCores = 4
	candidate.Hardware.HardwareThreads = 4
	candidate.Hardware.MemoryBytes = 17179869184
	candidate.Hardware.GPU = "Intel UHD integrated"
	candidate.HeadedGPU.Headed = true
	candidate.HeadedGPU.Software = false
	candidate.HeadedGPU.Adapter = "Intel UHD integrated"
	candidate.HeadedGPU.Vulkan = true
	candidate.HeadedGPU.WebGPU = true
	candidate.Cgroup.Version = 2
	candidate.Cgroup.AncestryVerified = true
	candidate.Cgroup.CPUSet = "0-3"
	candidate.Cgroup.CPUMax = "max 100000"
	candidate.Cgroup.MemoryMax = 4294967296
	candidate.Cgroup.MemoryHigh = 4294967296
	candidate.Cgroup.MemorySwapMax = 0
	candidate.Cgroup.PidsMax = 512
	candidate.Calibration.SampleCount = 21
	candidate.Calibration.MedianNS = 100000000
	candidate.Calibration.CVPPM = 0
	candidate.Warmups = 3
	candidate.TraceRuns = 30
	candidate.CapturedAt = now.Add(-time.Minute).Format(time.RFC3339)
	return candidate
}

func applyMutation(candidate *probeCandidate, mutation string, now time.Time) error {
	switch mutation {
	case "fixture_receipt":
		candidate.Receipt.Fixture = true
	case "lease_id_mismatch":
		candidate.LeaseID = "different-lease"
	case "cpu_substitute":
		candidate.Hardware.CPU = "Intel Core i9-14900HX"
	case "software_adapter":
		candidate.HeadedGPU.Software = true
	case "unverified_cgroup_ancestry":
		candidate.Cgroup.AncestryVerified = false
	case "calibration_median_out_of_range":
		candidate.Calibration.MedianNS = 105000001
	case "trace_count_29":
		candidate.TraceRuns = 29
	case "capture_stale":
		candidate.CapturedAt = now.Add(-maxFreshness - time.Second).Format(time.RFC3339)
	default:
		return fmt.Errorf("unknown A11 fixture mutation: %s", mutation)
	}
	return nil
}

func readGolden(root, relative, expected string) ([]byte, error) {
	raw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(relative)))
	if err != nil {
		return nil, err
	}
	if err := strictjson.Validate(raw, strictjson.DefaultLimits()); err != nil {
		return nil, err
	}
	if sha256Hex(raw) != expected {
		return nil, fmt.Errorf("A11 golden bytes drift: %s", relative)
	}
	return raw, nil
}

func validateExactSelfDigest(raw []byte, expected string) error {
	needle := []byte(`"self_sha256": "` + expected + `"`)
	replacement := []byte(`"self_sha256": "` + strings.Repeat("0", 64) + `"`)
	if strings.Count(string(raw), string(needle)) != 1 {
		return errors.New("A11 input lock self digest field is not unique")
	}
	if sha256Hex([]byte(strings.Replace(
		string(raw), string(needle), string(replacement), 1,
	))) != expected {
		return errors.New("A11 input lock self digest mismatch")
	}
	return nil
}

func writeExclusiveJSON(path string, value any) error {
	raw, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return err
	}
	raw = append(raw, '\n')
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	defer file.Close()
	_, err = file.Write(raw)
	return err
}

func sameStrings(left, right []string) bool {
	if len(left) != len(right) {
		return false
	}
	for index := range left {
		if left[index] != right[index] {
			return false
		}
	}
	return true
}

func schemaNameForPath(path string) string {
	switch filepath.Base(path) {
	case "a11-environment-profile.v1.schema.json":
		return "tetra.surface.environment-profile.v1"
	case "a11-raw-trace-manifest.v1.schema.json":
		return "tetra.surface.raw-trace-manifest.v1"
	case "a11-web-latency.v1.schema.json":
		return "tetra.surface.web-latency.v1"
	case "a11-soak.v1.schema.json":
		return "tetra.surface.soak.v1"
	case "a11-pairs.v2.schema.json":
		return "tetra.surface.pairs.v2"
	case "a11-comparison.v1.schema.json":
		return "tetra.surface.comparison.v1"
	default:
		return ""
	}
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

func diag(code, text string) error {
	return &diagnosticError{Code: code, Text: text}
}
