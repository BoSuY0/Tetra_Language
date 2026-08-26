package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"tetra_language/internal/strictjson"
)

const (
	toolchainLockSchema = "https://tetra-lang.org/schemas/release/toolchain-lock.v2.schema.json"
	actorLaneKind       = "ACTOR_BROKER_NATIVE"
)

type environmentRow struct {
	Ordinal int    `json:"ordinal"`
	Name    string `json:"name"`
	Value   string `json:"value"`
}

type toolchainLane struct {
	Ordinal                     int              `json:"ordinal"`
	LaneKind                    string           `json:"lane_kind"`
	CapsuleGeneration           uint64           `json:"capsule_generation"`
	CapsuleMemberCount          int              `json:"capsule_member_count"`
	CapsuleMembers              []string         `json:"capsule_members"`
	ProductMaterializerCount    int              `json:"product_materializer_count"`
	ProductMaterializers        []string         `json:"product_materializers"`
	DirectConsumerCount         int              `json:"direct_consumer_count"`
	DirectConsumers             []string         `json:"direct_consumers"`
	ByteProducer                string           `json:"byte_producer"`
	SourceInputCount            int              `json:"source_input_count"`
	SourceInputs                []string         `json:"source_inputs"`
	SemanticInputCount          int              `json:"semantic_input_count"`
	SemanticInputs              []string         `json:"semantic_inputs"`
	Argv                        []string         `json:"argv"`
	Environment                 []environmentRow `json:"environment"`
	NetworkPolicy               string           `json:"network_policy"`
	OutputCount                 int              `json:"output_count"`
	Outputs                     []string         `json:"outputs"`
	RelinkContract              string           `json:"relink_contract"`
	InvalidationDescendantCount int              `json:"invalidation_descendant_count"`
	InvalidationDescendants     []string         `json:"invalidation_descendants"`
	RowID                       string           `json:"row_id"`
}

type substrateLimits struct {
	ArenaBytes                uint64 `json:"arena_bytes"`
	DomainRows                uint32 `json:"domain_rows"`
	DescriptorRows            uint32 `json:"descriptor_rows"`
	ControlRingCells          uint32 `json:"control_ring_cells"`
	WorkRingCells             uint32 `json:"work_ring_cells"`
	ResultRingCells           uint32 `json:"result_ring_cells"`
	ReservedResultCredit      bool   `json:"reserved_result_credit"`
	WorkerMaximum             uint32 `json:"worker_maximum"`
	WorkerStackBytes          uint64 `json:"worker_stack_bytes"`
	WorkerShadowBytes         uint64 `json:"worker_shadow_bytes"`
	PostReadyGrowth           bool   `json:"post_ready_growth"`
	SeccompCompilerProjection string `json:"seccomp_compiler_projection_sha256"`
	BrokerCBPFEncoder         bool   `json:"broker_cbpf_encoder"`
}

type buildObservation struct {
	Ordinal      int    `json:"ordinal"`
	RootAlias    string `json:"root_alias"`
	OutputSHA256 string `json:"output_sha256"`
	StdoutSHA256 string `json:"stdout_sha256"`
	StderrSHA256 string `json:"stderr_sha256"`
	ExitCode     int    `json:"exit_code"`
}

type rehearsalReceipt struct {
	Schema            string             `json:"schema"`
	TaskID            string             `json:"task_id"`
	ClaimScope        string             `json:"claim_scope"`
	ToolchainLock     string             `json:"toolchain_lock_sha256"`
	LaneRowID         string             `json:"lane_row_id"`
	NetworkPolicy     string             `json:"network_policy"`
	CleanRootCount    int                `json:"clean_root_count"`
	Observations      []buildObservation `json:"observations"`
	OutputsEqual      bool               `json:"outputs_equal"`
	Limits            substrateLimits    `json:"limits"`
	Status            string             `json:"status"`
	Promotable        bool               `json:"promotable"`
	Authority         string             `json:"authority"`
	ResidualNonclaims []string           `json:"residual_nonclaims"`
}

type toolchainLock struct {
	Schema        string          `json:"schema"`
	SchemaVersion int             `json:"schema_version"`
	DecisionID    string          `json:"decision_id"`
	LaneCount     int             `json:"lane_count"`
	Lanes         []toolchainLane `json:"lanes"`
	LockID        string          `json:"lock_id"`
}

type buildOptions struct {
	Lock        string
	Phase       string
	Network     string
	DoubleClean bool
	Out         string
	PublishRoot string
}

var finalOutputNames = []string{
	"tetra-actor-broker",
	"actor-broker-selected-objects.json",
	"actor-broker-link.map",
	"actor-broker-relink.json",
	"actor-broker-source-offer.json",
	"tetra-actor-broker-relink-v1.tar.gz",
}

type finalOutputObservation struct {
	Ordinal int    `json:"ordinal"`
	Path    string `json:"path"`
	Mode    uint32 `json:"mode"`
	Bytes   int64  `json:"bytes"`
	SHA256  string `json:"sha256"`
}

type finalMaterializationReceipt struct {
	Schema            string                   `json:"schema"`
	TaskID            string                   `json:"task_id"`
	ClaimScope        string                   `json:"claim_scope"`
	ToolchainLock     string                   `json:"toolchain_lock_sha256"`
	LaneRowID         string                   `json:"lane_row_id"`
	NetworkPolicy     string                   `json:"network_policy"`
	CleanRootCount    int                      `json:"clean_root_count"`
	Outputs           []finalOutputObservation `json:"outputs"`
	OutputsEqual      bool                     `json:"outputs_equal"`
	Status            string                   `json:"status"`
	Promotable        bool                     `json:"promotable"`
	Authority         string                   `json:"authority"`
	ResidualNonclaims []string                 `json:"residual_nonclaims"`
}

func substrateContract() substrateLimits {
	return substrateLimits{
		ArenaBytes:                268435456,
		DomainRows:                2306,
		DescriptorRows:            64489,
		ControlRingCells:          1024,
		WorkRingCells:             256,
		ResultRingCells:           256,
		ReservedResultCredit:      true,
		WorkerMaximum:             4,
		WorkerStackBytes:          2097152,
		WorkerShadowBytes:         2097152,
		PostReadyGrowth:           false,
		SeccompCompilerProjection: "a0c48b544c05279546c8cc17b50cec1e789acfb2ce21038949f6b8f7bbfc943f",
		BrokerCBPFEncoder:         false,
	}
}

func parseToolchainLock(raw []byte) (toolchainLane, error) {
	var lock toolchainLock
	if err := strictjson.DecodeExtensible(raw, &lock, strictjson.DefaultLimits()); err != nil {
		return toolchainLane{}, fmt.Errorf("decode ToolchainLockV2: %w", err)
	}
	if lock.Schema != toolchainLockSchema || lock.SchemaVersion != 2 ||
		lock.LaneCount != 5 || len(lock.Lanes) != 5 || !hexDigest(lock.LockID) {
		return toolchainLane{}, errors.New("ToolchainLockV2 identity or lane count mismatch")
	}
	wantOrder := []string{
		"GO_RELEASE_TOOLS",
		"TETRA_NATIVE",
		"LINUX_TRACE_KERNEL_NATIVE",
		"SURFACE_HOST_NATIVE",
		actorLaneKind,
	}
	for index := range lock.Lanes {
		lane := &lock.Lanes[index]
		if err := validateLaneCounts(lane, index, wantOrder[index]); err != nil {
			return toolchainLane{}, err
		}
	}
	lane := lock.Lanes[4]
	if lane.NetworkPolicy != "NO_SOCKET" {
		return toolchainLane{}, errors.New("ACTOR_BROKER_NATIVE must use NO_SOCKET")
	}
	if lane.ProductMaterializerCount != 1 ||
		lane.ProductMaterializers[0] != "V1-069C" {
		return toolchainLane{}, errors.New("ACTOR_BROKER_NATIVE must bind V1-069C")
	}
	if lane.ByteProducer == "" || len(lane.Argv) == 0 || lane.RelinkContract == "" {
		return toolchainLane{}, errors.New("ACTOR_BROKER_NATIVE producer closure is incomplete")
	}
	return lane, nil
}

func validateLaneCounts(lane *toolchainLane, ordinal int, kind string) error {
	if lane.Ordinal != ordinal || lane.LaneKind != kind ||
		lane.CapsuleMemberCount != len(lane.CapsuleMembers) ||
		lane.ProductMaterializerCount != len(lane.ProductMaterializers) ||
		lane.DirectConsumerCount != len(lane.DirectConsumers) ||
		lane.SourceInputCount != len(lane.SourceInputs) ||
		lane.SemanticInputCount != len(lane.SemanticInputs) ||
		lane.OutputCount != len(lane.Outputs) ||
		lane.InvalidationDescendantCount != len(lane.InvalidationDescendants) ||
		!hexDigest(lane.RowID) {
		return fmt.Errorf("ToolchainLockV2 lane %d is not closed", ordinal)
	}
	for index, row := range lane.Environment {
		if row.Ordinal != index || row.Name == "" || strings.Contains(row.Name, "=") {
			return fmt.Errorf("ToolchainLockV2 lane %d environment is not closed", ordinal)
		}
	}
	return nil
}

func run(args []string) error {
	o, err := parseOptions(args)
	if err != nil {
		return err
	}
	raw, err := os.ReadFile(o.Lock)
	if err != nil {
		return fmt.Errorf("read toolchain lock: %w", err)
	}
	lane, err := parseToolchainLock(raw)
	if err != nil {
		return err
	}
	repo, err := findRepositoryRoot()
	if err != nil {
		return err
	}
	switch o.Phase {
	case "substrate":
		return rehearse(repo, o.Out, raw, lane)
	case "final":
		return materializeFinal(repo, o.Out, o.PublishRoot, raw, lane)
	default:
		return errors.New("unsupported broker build phase")
	}
}

func parseOptions(args []string) (buildOptions, error) {
	flags := flag.NewFlagSet("build-actor-broker", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	var o buildOptions
	flags.StringVar(&o.Lock, "lock", "", "")
	flags.StringVar(&o.Phase, "phase", "", "")
	flags.StringVar(&o.Network, "network", "", "")
	flags.BoolVar(&o.DoubleClean, "double-clean", false, "")
	flags.StringVar(&o.Out, "out", "", "")
	flags.StringVar(&o.PublishRoot, "publish-root", "", "")
	if err := flags.Parse(args); err != nil || flags.NArg() != 0 {
		return o, errors.New("invalid build-actor-broker argument grammar")
	}
	if o.Lock == "" || o.Network != "deny" || !o.DoubleClean ||
		o.Out == "" || !filepath.IsAbs(o.Out) {
		return o, errors.New("build requires lock, network deny, double-clean, and absolute out")
	}
	switch o.Phase {
	case "substrate":
		if o.PublishRoot != "" {
			return o, errors.New("substrate does not accept publish-root")
		}
	case "final":
		if o.PublishRoot == "" {
			return o, errors.New("final requires publish-root")
		}
	default:
		return o, errors.New("phase must be substrate or final")
	}
	return o, nil
}

func rehearse(repo, out string, lockRaw []byte, lane toolchainLane) error {
	if err := os.Mkdir(out, 0o700); err != nil {
		return fmt.Errorf("create private rehearsal root: %w", err)
	}
	removeOnFailure := true
	defer func() {
		if removeOnFailure {
			_ = os.RemoveAll(out)
		}
	}()
	observations := make([]buildObservation, 0, 2)
	for ordinal, alias := range []string{"root-a", "root-b"} {
		observation, _, err := runCleanRoot(
			repo,
			out,
			alias,
			ordinal,
			"substrate",
			lane,
		)
		if err != nil {
			return err
		}
		observations = append(observations, observation)
	}
	if observations[0].OutputSHA256 != observations[1].OutputSHA256 {
		return errors.New("two clean roots produced different substrate bytes")
	}
	lockSum := sha256.Sum256(lockRaw)
	receipt := rehearsalReceipt{
		Schema:         "tetra.actors.broker-native-substrate-rehearsal.v1",
		TaskID:         "V1-069C",
		ClaimScope:     "SUBSTRATE_REHEARSAL_ONLY",
		ToolchainLock:  hex.EncodeToString(lockSum[:]),
		LaneRowID:      lane.RowID,
		NetworkPolicy:  lane.NetworkPolicy,
		CleanRootCount: 2,
		Observations:   observations,
		OutputsEqual:   true,
		Limits:         substrateContract(),
		Status:         "PASS",
		Promotable:     false,
		Authority:      "NONAUTHORITY_FOR_V1_104",
		ResidualNonclaims: []string{
			"NO_FINAL_BROKER_ELF",
			"NO_NETWORK_SEMANTICS",
			"NO_EXTERNAL_PUBLICATION",
		},
	}
	encoded, err := json.MarshalIndent(receipt, "", "  ")
	if err != nil {
		return err
	}
	encoded = append(encoded, '\n')
	path := filepath.Join(out, "broker-native-substrate-rehearsal.json")
	if err := os.WriteFile(path, encoded, 0o600); err != nil {
		return err
	}
	removeOnFailure = false
	return nil
}

func materializeFinal(
	repo string,
	out string,
	publishRoot string,
	lockRaw []byte,
	lane toolchainLane,
) error {
	if err := validateFinalLane(lane); err != nil {
		return err
	}
	if !filepath.IsAbs(publishRoot) {
		publishRoot = filepath.Join(repo, publishRoot)
	}
	publishRoot = filepath.Clean(publishRoot)
	wantPublishRoot := filepath.Join(repo, "reports", "v1_0", "actors")
	if publishRoot != wantPublishRoot {
		return errors.New("final publish-root must be reports/v1_0/actors")
	}
	if err := os.Mkdir(out, 0o700); err != nil {
		return fmt.Errorf("create private final root: %w", err)
	}
	removeOnFailure := true
	defer func() {
		if removeOnFailure {
			_ = os.RemoveAll(out)
		}
	}()

	rootOutputs := make([]string, 0, 2)
	for ordinal, alias := range []string{"root-a", "root-b"} {
		_, outputRoot, err := runCleanRoot(
			repo,
			out,
			alias,
			ordinal,
			"final",
			lane,
		)
		if err != nil {
			return err
		}
		rootOutputs = append(rootOutputs, outputRoot)
	}
	left, err := observeFinalOutputs(rootOutputs[0])
	if err != nil {
		return err
	}
	right, err := observeFinalOutputs(rootOutputs[1])
	if err != nil {
		return err
	}
	if !equalFinalOutputs(left, right) {
		return errors.New("two clean roots produced different final broker artifacts")
	}
	lockSum := sha256.Sum256(lockRaw)
	receipt := finalMaterializationReceipt{
		Schema:         "tetra.actors.broker-final-materialization.v1",
		TaskID:         "V1-074",
		ClaimScope:     "FINAL_MATERIALIZATION",
		ToolchainLock:  hex.EncodeToString(lockSum[:]),
		LaneRowID:      lane.RowID,
		NetworkPolicy:  lane.NetworkPolicy,
		CleanRootCount: 2,
		Outputs:        left,
		OutputsEqual:   true,
		Status:         "PASS",
		Promotable:     false,
		Authority:      "NONAUTHORITY_FOR_V1_104",
		ResidualNonclaims: []string{
			"NO_INDEPENDENT_RELINK_REPLAY",
			"NO_EXTERNAL_PUBLICATION",
		},
	}
	encoded, err := json.MarshalIndent(receipt, "", "  ")
	if err != nil {
		return err
	}
	encoded = append(encoded, '\n')
	if err := os.WriteFile(
		filepath.Join(out, "broker-final-materialization.json"),
		encoded,
		0o600,
	); err != nil {
		return err
	}
	if err := publishFinalOutputs(rootOutputs[0], publishRoot, left); err != nil {
		return err
	}
	removeOnFailure = false
	return nil
}

func validateFinalLane(lane toolchainLane) error {
	if lane.RelinkContract != "ACTOR_BROKER_RELINK_V1" {
		return errors.New("ACTOR_BROKER_NATIVE final relink contract differs")
	}
	if !equalStrings(lane.Outputs, finalOutputNames) {
		return errors.New("ACTOR_BROKER_NATIVE final output contract differs")
	}
	if !containsString(lane.DirectConsumers, "V1-074") {
		return errors.New("ACTOR_BROKER_NATIVE final consumer V1-074 is absent")
	}
	phaseBound := containsString(lane.Argv, "${TETRA_PRODUCT_PHASE}")
	for _, row := range lane.Environment {
		phaseBound = phaseBound || row.Value == "${TETRA_PRODUCT_PHASE}"
	}
	if !phaseBound {
		return errors.New("ACTOR_BROKER_NATIVE producer does not bind product phase")
	}
	return nil
}

func observeFinalOutputs(root string) ([]finalOutputObservation, error) {
	seen := map[string]bool{}
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if path == root {
			return nil
		}
		relative, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		relative = filepath.ToSlash(relative)
		if strings.Contains(relative, "/") || entry.IsDir() ||
			entry.Type()&os.ModeSymlink != 0 || !entry.Type().IsRegular() {
			return fmt.Errorf("final broker output is not a root regular file: %s", relative)
		}
		if seen[relative] {
			return fmt.Errorf("duplicate final broker output: %s", relative)
		}
		seen[relative] = true
		return nil
	})
	if err != nil {
		return nil, err
	}
	if len(seen) != len(finalOutputNames) {
		return nil, errors.New("final broker output count differs")
	}
	observations := make([]finalOutputObservation, 0, len(finalOutputNames))
	for ordinal, name := range finalOutputNames {
		if !seen[name] {
			return nil, fmt.Errorf("final broker output is absent: %s", name)
		}
		path := filepath.Join(root, name)
		info, err := os.Stat(path)
		if err != nil {
			return nil, err
		}
		digest, err := hashFile(path)
		if err != nil {
			return nil, err
		}
		observations = append(observations, finalOutputObservation{
			Ordinal: ordinal,
			Path:    name,
			Mode:    uint32(info.Mode().Perm()),
			Bytes:   info.Size(),
			SHA256:  digest,
		})
	}
	return observations, nil
}

func equalFinalOutputs(left, right []finalOutputObservation) bool {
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

func publishFinalOutputs(
	sourceRoot string,
	publishRoot string,
	observations []finalOutputObservation,
) error {
	if err := os.MkdirAll(publishRoot, 0o755); err != nil {
		return err
	}
	for _, observation := range observations {
		if _, err := os.Lstat(filepath.Join(publishRoot, observation.Path)); err == nil {
			return fmt.Errorf("final broker output already exists: %s", observation.Path)
		} else if !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	stage, err := os.MkdirTemp(publishRoot, ".actor-broker-final-stage-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(stage)
	for _, observation := range observations {
		if err := copyFinalOutput(
			filepath.Join(sourceRoot, observation.Path),
			filepath.Join(stage, observation.Path),
			fs.FileMode(observation.Mode),
		); err != nil {
			return err
		}
	}
	published := make([]string, 0, len(observations))
	defer func() {
		for _, path := range published {
			_ = os.Remove(path)
		}
	}()
	for _, observation := range observations {
		source := filepath.Join(stage, observation.Path)
		destination := filepath.Join(publishRoot, observation.Path)
		if err := os.Link(source, destination); err != nil {
			return err
		}
		published = append(published, destination)
	}
	for _, observation := range observations {
		path := filepath.Join(publishRoot, observation.Path)
		digest, err := hashFile(path)
		info, statErr := os.Stat(path)
		if err != nil || statErr != nil || digest != observation.SHA256 ||
			info.Size() != observation.Bytes ||
			uint32(info.Mode().Perm()) != observation.Mode {
			return fmt.Errorf("published final broker output differs: %s", observation.Path)
		}
	}
	if err := syncDirectory(publishRoot); err != nil {
		return err
	}
	published = nil
	return nil
}

func copyFinalOutput(source, destination string, mode fs.FileMode) error {
	input, err := os.Open(source)
	if err != nil {
		return err
	}
	defer input.Close()
	output, err := os.OpenFile(destination, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	removeOnFailure := true
	defer func() {
		_ = output.Close()
		if removeOnFailure {
			_ = os.Remove(destination)
		}
	}()
	if _, err := io.Copy(output, input); err != nil {
		return err
	}
	if err := output.Chmod(mode); err != nil {
		return err
	}
	if err := output.Sync(); err != nil {
		return err
	}
	if err := output.Close(); err != nil {
		return err
	}
	removeOnFailure = false
	return nil
}

func hashFile(path string) (string, error) {
	file, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer file.Close()
	hash := sha256.New()
	if _, err := io.Copy(hash, file); err != nil {
		return "", err
	}
	return hex.EncodeToString(hash.Sum(nil)), nil
}

func syncDirectory(path string) error {
	directory, err := os.Open(path)
	if err != nil {
		return err
	}
	defer directory.Close()
	return directory.Sync()
}

func equalStrings(left, right []string) bool {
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

func containsString(values []string, want string) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}
	return false
}

func runCleanRoot(
	repo string,
	outer string,
	alias string,
	ordinal int,
	phase string,
	lane toolchainLane,
) (buildObservation, string, error) {
	root := filepath.Join(outer, alias)
	buildRoot := filepath.Join(root, "build")
	outputRoot := filepath.Join(root, "output")
	cargoHome := filepath.Join(root, "cargo-home")
	for _, path := range []string{buildRoot, outputRoot, cargoHome} {
		if err := os.MkdirAll(path, 0o700); err != nil {
			return buildObservation{}, "", err
		}
	}
	replacements := map[string]string{
		"${TETRA_REPOSITORY_ROOT}": repo,
		"${TETRA_SOURCE_ROOT}":     filepath.Join(repo, "compiler/internal/actorbroker"),
		"${TETRA_BUILD_ROOT}":      buildRoot,
		"${TETRA_OUTPUT_ROOT}":     outputRoot,
		"${TETRA_CARGO_HOME}":      cargoHome,
		"${TETRA_NETWORK}":         "deny",
		"${TETRA_JOBS}":            "1",
		"${TETRA_PRODUCT_PHASE}":   phase,
	}
	argv, err := expandAll(lane.Argv, replacements)
	if err != nil || len(argv) == 0 || !filepath.IsAbs(argv[0]) {
		return buildObservation{}, "", errors.New("locked producer argv is not absolute and closed")
	}
	environment := make([]string, 0, len(lane.Environment)+6)
	seen := map[string]bool{}
	for _, row := range lane.Environment {
		values, expandErr := expandAll([]string{row.Value}, replacements)
		if expandErr != nil || seen[row.Name] {
			return buildObservation{}, "", errors.New("locked producer environment is not closed")
		}
		seen[row.Name] = true
		environment = append(environment, row.Name+"="+values[0])
	}
	for _, pair := range []string{
		"CARGO_HOME=" + cargoHome,
		"CARGO_NET_OFFLINE=true",
		"LC_ALL=C",
		"SOURCE_DATE_EPOCH=0",
		"TZ=UTC",
	} {
		name := strings.SplitN(pair, "=", 2)[0]
		if !seen[name] {
			environment = append(environment, pair)
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 48*time.Hour)
	defer cancel()
	command := exec.CommandContext(ctx, argv[0], argv[1:]...)
	command.Dir = buildRoot
	command.Env = environment
	var stdout, stderr bytes.Buffer
	command.Stdout = &stdout
	command.Stderr = &stderr
	err = command.Run()
	exitCode := 0
	if err != nil {
		var exitError *exec.ExitError
		if errors.As(err, &exitError) {
			exitCode = exitError.ExitCode()
		} else {
			exitCode = -1
		}
	}
	if writeErr := writeBuildStreams(root, stdout.Bytes(), stderr.Bytes()); writeErr != nil {
		return buildObservation{}, "", writeErr
	}
	if err != nil || exitCode != 0 {
		return buildObservation{}, "", fmt.Errorf(
			"locked broker producer failed in %s with exit %d: %w",
			alias,
			exitCode,
			err,
		)
	}
	outputDigest, err := digestTree(outputRoot)
	if err != nil {
		return buildObservation{}, "", err
	}
	return buildObservation{
		Ordinal:      ordinal,
		RootAlias:    alias,
		OutputSHA256: outputDigest,
		StdoutSHA256: sha256Hex(stdout.Bytes()),
		StderrSHA256: sha256Hex(stderr.Bytes()),
		ExitCode:     exitCode,
	}, outputRoot, nil
}

func expandAll(values []string, replacements map[string]string) ([]string, error) {
	result := make([]string, len(values))
	for index, value := range values {
		for old, replacement := range replacements {
			value = strings.ReplaceAll(value, old, replacement)
		}
		if strings.Contains(value, "${") || strings.ContainsAny(value, "\n\x00") {
			return nil, errors.New("unresolved or unsafe locked value")
		}
		result[index] = value
	}
	return result, nil
}

func writeBuildStreams(root string, stdout, stderr []byte) error {
	if len(stdout) > 1<<30 || len(stderr) > 1<<30 {
		return errors.New("broker build stream exceeds one GiB")
	}
	if err := os.WriteFile(filepath.Join(root, "stdout.log"), stdout, 0o600); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(root, "stderr.log"), stderr, 0o600)
}

func digestTree(root string) (string, error) {
	var paths []string
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if path == root {
			return nil
		}
		if entry.Type()&os.ModeSymlink != 0 {
			return errors.New("broker build output contains a symlink")
		}
		if entry.Type().IsRegular() {
			relative, err := filepath.Rel(root, path)
			if err != nil {
				return err
			}
			paths = append(paths, filepath.ToSlash(relative))
		}
		return nil
	})
	if err != nil {
		return "", err
	}
	if len(paths) == 0 {
		return "", errors.New("broker build produced no output")
	}
	sort.Strings(paths)
	hash := sha256.New()
	for _, relative := range paths {
		raw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(relative)))
		if err != nil {
			return "", err
		}
		fmt.Fprintf(hash, "%d:%s:%d:", len(relative), relative, len(raw))
		hash.Write(raw)
	}
	return hex.EncodeToString(hash.Sum(nil)), nil
}

func findRepositoryRoot() (string, error) {
	current, err := os.Getwd()
	if err != nil {
		return "", err
	}
	for {
		if _, err := os.Stat(filepath.Join(current, "go.mod")); err == nil {
			return current, nil
		}
		parent := filepath.Dir(current)
		if parent == current {
			return "", errors.New("repository root not found")
		}
		current = parent
	}
}

func hexDigest(value string) bool {
	if len(value) != 64 {
		return false
	}
	_, err := hex.DecodeString(value)
	return err == nil
}

func sha256Hex(raw []byte) string {
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	if requestedPhase(os.Args[1:]) == "final" {
		fmt.Fprintln(os.Stdout, "ACTOR_BROKER_FINAL_MATERIALIZATION_PASS")
		return
	}
	fmt.Fprintln(os.Stdout, "ACTOR_BROKER_SUBSTRATE_REHEARSAL_PASS")
}

func requestedPhase(args []string) string {
	for index := 0; index+1 < len(args); index++ {
		if args[index] == "--phase" {
			return args[index+1]
		}
	}
	return ""
}
