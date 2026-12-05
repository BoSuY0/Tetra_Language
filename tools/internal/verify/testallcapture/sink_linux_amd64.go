//go:build linux && amd64

package testallcapture

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"regexp"
	"strings"
	"sync"
	"syscall"

	"tetra_language/internal/strictjson"
	"tetra_language/tools/internal/nativepublication"
	"tetra_language/tools/internal/verify/testallplan"
)

const (
	IndexName = "final-index.json"
	planName  = "plan.json"
)

var (
	ErrConflict = errors.New("conflicting original evidence")
	ErrSealed   = errors.New("original evidence index is sealed")

	digestPattern  = regexp.MustCompile(`^[a-f0-9]{64}$`)
	objectPattern  = regexp.MustCompile(`^(?:[a-f0-9]{40}|[a-f0-9]{64})$`)
	attemptPattern = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9._-]{0,127}$`)
)

type Binding struct {
	testallplan.Identity
	PlanSHA256     string `json:"plan_sha256"`
	ContractSHA256 string `json:"contract_sha256"`
	Target         string `json:"target"`
}

type Sink struct {
	mu                  sync.Mutex
	root                *os.Root
	directory           *os.File
	binding             Binding
	plan                testallplan.NestedPlan
	expected            map[string]testallplan.Obligation
	wrappers            map[string]observation
	primary             observation
	conflicts           map[string]bool
	final               []byte
	published           bool
	goBundle            *canonicalGoOriginals
	goLeaves            map[string]canonicalGoLeaf
	nativeABI           *retainedNativeABI
	nativeValidation    *nativeValidationOriginals
	cgoOriginals        *cgoOriginals
	unsupportedFamilies []string
}

type unit struct {
	Family      string `json:"family_id,omitempty"`
	ID          string `json:"id"`
	Target      string `json:"target"`
	ResultMode  string `json:"result_mode"`
	Disposition string `json:"disposition"`
}

type original struct {
	Name     string `json:"name,omitempty"`
	SHA256   string `json:"sha256,omitempty"`
	StoredAs string `json:"stored_as,omitempty"`
	Missing  string `json:"missing,omitempty"`
}

type indexedUnit struct {
	unit
	ExitCode  *int                `json:"exit_code,omitempty"`
	Action    string              `json:"terminal_action,omitempty"`
	Terminal  original            `json:"terminal"`
	Log       *original           `json:"log,omitempty"`
	Smoke     *original           `json:"smoke,omitempty"`
	Conflict  bool                `json:"conflict,omitempty"`
	NativeABI *nativeABIOriginals `json:"native_x64_abi,omitempty"`
}

type finalIndex struct {
	Schema string `json:"schema"`
	Binding
	PlanFile         string                     `json:"plan_file"`
	Units            []indexedUnit              `json:"units"`
	PrimaryFailure   indexedUnit                `json:"primary_failure"`
	InventoryGaps    []string                   `json:"inventory_gaps,omitempty"`
	CanonicalGo      *canonicalGoOriginals      `json:"canonical_go,omitempty"`
	NativeValidation *nativeValidationOriginals `json:"native_validation,omitempty"`
	CGOOriginals     *cgoOriginals              `json:"cgo_originals,omitempty"`
}

func Create(owner *os.Root, binding Binding, planBytes []byte) (*Sink, error) {
	return create(owner, binding, planBytes, 1)
}

func CreateWithCanonicalGo(owner *os.Root, binding Binding, planBytes []byte) (*Sink, error) {
	return create(owner, binding, planBytes, 2)
}

func CreateWithNativeX64ABI(owner *os.Root, binding Binding, planBytes []byte) (*Sink, error) {
	return create(owner, binding, planBytes, 3)
}

func CreateWithCombinedOriginals(owner *os.Root, binding Binding, planBytes []byte) (*Sink, error) {
	return create(owner, binding, planBytes, 4)
}

func CreateWithCGOOriginals(owner *os.Root, binding Binding, planBytes []byte) (*Sink, error) {
	return create(owner, binding, planBytes, 5)
}

func create(owner *os.Root, binding Binding, planBytes []byte, version int) (*Sink, error) {
	var plan testallplan.NestedPlan
	if owner == nil {
		return nil, errors.New("an open owner storage root is required")
	}
	if err := strictjson.Decode(planBytes, &plan, strictjson.DefaultLimits()); err != nil {
		return nil, fmt.Errorf("decode pinned plan: %w", err)
	}
	if binding.PlanSHA256 != digest(planBytes) || binding.Identity != plan.Identity ||
		binding.Target != testallplan.FullPlatform || plan.Platform != binding.Target ||
		binding.ContractSHA256 != plan.ContractSHA256 || !digestPattern.MatchString(
		binding.ContractSHA256) ||
		!objectPattern.MatchString(binding.CandidateSHA) || !objectPattern.MatchString(
		binding.CandidateTree) ||
		len(binding.CandidateSHA) != len(binding.CandidateTree) || !attemptPattern.MatchString(
		binding.AttemptID) ||
		plan.Schema != testallplan.SchemaV3 || plan.Profile != testallplan.FullProfile ||
		plan.Mode != "full" || !plan.HasFullStepIDs() {
		return nil, errors.New("plan does not match the pinned full Linux attempt")
	}
	expected := make(map[string]testallplan.Obligation)
	for _, obligation := range testallplan.FullObligations() {
		expected[obligation.ID] = obligation
	}
	inv := plan.NestedInventory
	if inv.Schema != testallplan.NestedInventorySchema || inv.Profile != plan.Profile ||
		inv.Platform != plan.Platform || !objectPattern.MatchString(inv.ApprovedCommit) ||
		!objectPattern.MatchString(inv.ApprovedTree) || len(inv.ApprovedCommit) != len(inv.ApprovedTree) {
		return nil, errors.New("nested inventory does not match the pinned profile")
	}
	families := make(map[string]bool)
	var unsupportedFamilies []string
	for _, family := range inv.Families {
		if version >= 4 && attemptPattern.MatchString(family.ID) && !families[family.ID] &&
			family.ID != nativeABIFamily && family.ID != testallplan.GoRosterFamily && family.ID !=
			"merge.cgo-refusals" &&
			family.ParentStep == "" && family.Protocol == "" && family.Coverage == "" &&
			family.RevisionSHA256 == "" && family.SnapshotSHA256 == "" && len(family.Inputs) == 0 &&
			len(family.Environment) == 0 && len(family.Required) == 0 && len(family.Pending) == 0 {
			families[family.ID] = true
			unsupportedFamilies = append(unsupportedFamilies, "unsupported empty family "+family.ID)
			continue
		}
		revision, err := family.Digest()
		if err != nil || family.RevisionSHA256 != revision || !attemptPattern.MatchString(family.ID) ||
			families[family.ID] || expected[family.ParentStep].ID == "" || len(family.Required) == 0 {
			return nil, fmt.Errorf("invalid planned family %q", family.ID)
		}
		families[family.ID] = true
		ids := make(map[string]bool)
		for _, id := range family.Pending {
			ids[id] = true
		}
		for _, child := range family.Required {
			if child.ID == "" || strings.TrimSpace(child.ID) != child.ID || ids[child.ID] ||
				!attemptPattern.MatchString(child.Target) || child.ResultMode == "" {
				return nil, fmt.Errorf("invalid planned child %q/%q", family.ID, child.ID)
			}
			ids[child.ID] = true
		}
	}

	var cgo *cgoOriginals
	if version == 5 {
		cgo = plannedCGOOriginals(inv.Families)
		if cgo == nil {
			return nil, errors.New("exact cgo original group is outside the pinned plan")
		}
	}
	var nativeABI *retainedNativeABI
	if version >= 3 {
		for _, family := range inv.Families {
			if family.ID != nativeABIFamily || family.Protocol != "native-suites-only.v1" ||
				family.ParentStep != "repo test script" {
				continue
			}
			for _, child := range family.Required {
				if child.ID == nativeABIID && child.Target == testallplan.FullPlatform &&
					child.ResultMode == testallplan.ChildNativeReport && child.Artifact == "x64-abi.json" {
					nativeABI = newRetainedNativeABI(family.RevisionSHA256)
				}
			}
		}
		if nativeABI == nil {
			return nil, errors.New("exact native x64 ABI original is outside the pinned plan")
		}
	}
	parent, err := owner.Open(".")
	if err != nil {
		return nil, err
	}
	defer parent.Close()
	info, err := parent.Stat()
	if err != nil {
		return nil, err
	}
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok || !info.IsDir() || info.Mode().Perm() != 0o700 || stat.Uid != uint32(os.Geteuid()) {
		return nil, errors.New("storage root must be an owner-controlled mode 0700 directory")
	}
	if err := owner.Mkdir(binding.AttemptID, 0o700); err != nil {
		return nil, fmt.Errorf("claim private attempt: %w", err)
	}
	root, err := owner.OpenRoot(binding.AttemptID)
	if err != nil {
		return nil, err
	}
	dir, err := root.Open(".")
	if err != nil {
		root.Close()
		return nil, err
	}
	s := &Sink{root: root, directory: dir, binding: binding, plan: plan, expected: expected,
		wrappers: make(map[string]observation), conflicts: make(map[string]bool), nativeABI: nativeABI,
		unsupportedFamilies: unsupportedFamilies, cgoOriginals: cgo}
	if version == 2 || version >= 4 {
		s.goBundle = &canonicalGoOriginals{
			Observation: original{Name: CanonicalGoObservationName,
				Missing: "canonical-go-original-not-delivered"},
			Stream: original{Name: CanonicalGoStreamName, Missing: "canonical-go-original-not-delivered"},
		}
		s.goLeaves = make(map[string]canonicalGoLeaf)
	}
	if version >= 4 {
		s.nativeValidation = newNativeValidationOriginals(nativeABI.originals.RevisionSHA256)
	}
	if err := s.install(planName, planBytes); err != nil {
		s.Close()
		return nil, err
	}
	if err := parent.Sync(); err != nil {
		s.Close()
		return nil, err
	}
	return s, nil
}

func (s *Sink) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.directory == nil {
		return nil
	}
	err := errors.Join(s.directory.Close(), s.root.Close())
	s.directory = nil
	return err
}

func digest(raw []byte) string {
	return fmt.Sprintf("%x", sha256.Sum256(raw))
}

func readOriginal(root *os.Root, name string) ([]byte, error) {
	info, err := root.Lstat(name)
	if err != nil {
		return nil, err
	}
	limit := int64(strictjson.DefaultLimits().MaxInputBytes)
	if !info.Mode().IsRegular() || info.Size() > limit {
		return nil, errors.New("original is not a bounded regular file")
	}
	file, err := root.Open(name)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	opened, err := file.Stat()
	if err != nil || !os.SameFile(info, opened) {
		return nil, errors.New("original changed before read")
	}
	raw, err := io.ReadAll(io.LimitReader(file, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(raw)) != info.Size() {
		return nil, errors.New("original changed during read")
	}
	return raw, nil
}

func (s *Sink) install(name string, raw []byte) error {
	if len(raw) > 0 {
		result, err := nativepublication.InstallImmutable(int(s.directory.Fd()), name, raw, 0o400)
		if errors.Is(err, nativepublication.ErrImmutableConflict) {
			return fmt.Errorf("%w: %s", ErrConflict, name)
		}
		if err != nil {
			return err
		}
		if result == nativepublication.InstallEqual {
			return s.directory.Sync()
		}
		return nil
	}
	f, err := s.root.OpenFile(name, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o400)
	if errors.Is(err, os.ErrExist) {
		existing, err := readOriginal(s.root, name)
		if err != nil || len(existing) != 0 {
			return fmt.Errorf("%w: %s", ErrConflict, name)
		}
		return s.directory.Sync()
	}
	if err != nil {
		return err
	}
	if err := errors.Join(f.Sync(), f.Close()); err != nil {
		return err
	}
	return s.directory.Sync()
}

func (s *Sink) Seal() (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.directory == nil {
		return "", os.ErrClosed
	}
	if s.published {
		raw, err := readOriginal(s.root, IndexName)
		if err != nil || digest(raw) != digest(s.final) {
			return "", errors.New("sealed index bytes are unavailable or different")
		}
		return digest(raw), nil
	}
	raw, err := readOriginal(s.root, planName)
	if err != nil || digest(raw) != s.binding.PlanSHA256 {
		return "", errors.New("retained plan bytes are unavailable or different")
	}
	raw, err = json.Marshal(s.index())
	if err != nil {
		return "", err
	}
	current := append(raw, '\n')
	if s.final != nil && !bytes.Equal(s.final, current) {
		return "", errors.New("retained evidence changed since the first seal attempt")
	}
	s.final = current
	if err := s.install(IndexName, s.final); err != nil {
		return "", err
	}
	s.published = true
	return digest(s.final), nil
}
