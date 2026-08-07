//go:build linux && amd64

package nativepublication

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"syscall"

	contract "tetra_language/tools/internal/nativebootstrapcontract"
)

const attemptIndexSchema = "https://tetra-lang.org/schemas/release/a8-product-attempt-index-row.v2.schema.json"

var (
	indexLeafPattern   = regexp.MustCompile(`^([0-9]{16})\.v2\.json$`)
	journalLeafPattern = regexp.MustCompile(`^([0-9]{16})\.([A-Z][A-Z0-9_]{0,95})\.v2\.json$`)
)

type AttemptIndexRow struct {
	Schema                      string `json:"schema"`
	AttemptOrdinal              uint64 `json:"attempt_ordinal"`
	AttemptID                   string `json:"attempt_id"`
	PublicationRootCapabilityID string `json:"publication_root_capability_id"`
	StagingRootCapabilityID     string `json:"staging_root_capability_id"`
	CapsuleID                   string `json:"capsule_id"`
	BindingID                   string `json:"binding_id"`
	PublisherIdentityID         string `json:"publisher_identity_id"`
	StagingRelative             string `json:"staging_relative"`
	JournalRelative             string `json:"journal_relative"`
	InitialState                State  `json:"initial_state"`
	RowID                       string `json:"row_id"`
}

func (value AttemptIndexRow) body() map[string]any {
	return map[string]any{
		"schema": value.Schema, "attempt_ordinal": value.AttemptOrdinal,
		"attempt_id":                     value.AttemptID,
		"publication_root_capability_id": value.PublicationRootCapabilityID,
		"staging_root_capability_id":     value.StagingRootCapabilityID,
		"capsule_id":                     value.CapsuleID, "binding_id": value.BindingID,
		"publisher_identity_id": value.PublisherIdentityID,
		"staging_relative":      value.StagingRelative,
		"journal_relative":      value.JournalRelative,
		"initial_state":         value.InitialState,
	}
}

func (value AttemptIndexRow) ExpectedID() string {
	return contract.ObjectID("tetra.release.a8-product-attempt-index-row.v2", value.body())
}

func (value AttemptIndexRow) canonical() []byte {
	body := value.body()
	body["row_id"] = value.RowID
	return contract.Canonical(body)
}

func (value AttemptIndexRow) validate() error {
	if value.Schema != attemptIndexSchema || value.InitialState != StateAttemptIndexed ||
		value.RowID != value.ExpectedID() {
		return errors.New("attempt index identity differs")
	}
	paths, err := AttemptPaths(value.AttemptOrdinal, value.AttemptID)
	if err != nil {
		return err
	}
	if value.StagingRelative != paths.ActiveRelative ||
		value.JournalRelative != paths.JournalRelative {
		return errors.New("attempt index paths differ")
	}
	return nil
}

type ReserveInput struct {
	PublicationRoot     PublicationRootCapability
	StagingRoot         PublicationRootCapability
	CapsuleID           string
	BindingID           string
	PublisherIdentityID string
}

func (value ReserveInput) validate() error {
	if value.PublicationRoot.FDNumber != 10 ||
		value.PublicationRoot.DescriptorIdentity.DescriptorRole != RolePublicationRoot ||
		value.PublicationRoot.CapabilityID != value.PublicationRoot.ExpectedID() ||
		value.StagingRoot.FDNumber != 15 ||
		value.StagingRoot.DescriptorIdentity.DescriptorRole != RoleStagingRoot ||
		value.StagingRoot.CapabilityID != value.StagingRoot.ExpectedID() {
		return errors.New("attempt capabilities differ")
	}
	if value.PublicationRoot.DescriptorIdentity.MountID !=
		value.StagingRoot.DescriptorIdentity.MountID ||
		descriptorKey(value.PublicationRoot.DescriptorIdentity) ==
			descriptorKey(value.StagingRoot.DescriptorIdentity) {
		return errors.New("attempt roots differ")
	}
	for _, id := range []string{value.CapsuleID, value.BindingID, value.PublisherIdentityID} {
		if _, err := raw32(id); err != nil {
			return err
		}
	}
	return nil
}

type Attempt struct {
	Index     AttemptIndexRow
	ActiveFD  int
	JournalFD int
}

func (attempt *Attempt) Close() {
	if attempt.JournalFD >= 0 {
		_ = syscall.Close(attempt.JournalFD)
		attempt.JournalFD = -1
	}
	if attempt.ActiveFD >= 0 {
		_ = syscall.Close(attempt.ActiveFD)
		attempt.ActiveFD = -1
	}
}

func listNames(parentFD int) ([]string, error) {
	fd, err := syscall.Openat(
		parentFD, ".", syscall.O_RDONLY|syscall.O_DIRECTORY|syscall.O_CLOEXEC, 0,
	)
	if err != nil {
		return nil, err
	}
	file := os.NewFile(uintptr(fd), "descriptor-enumeration")
	if file == nil {
		syscall.Close(fd)
		return nil, errors.New("directory descriptor is invalid")
	}
	defer file.Close()
	entries, err := file.ReadDir(-1)
	if err != nil {
		return nil, err
	}
	names := make([]string, len(entries))
	for index, entry := range entries {
		names[index] = entry.Name()
	}
	sort.Slice(names, func(i, j int) bool { return names[i] < names[j] })
	return names, nil
}

func loadIndexRows(parentFD int) ([]AttemptIndexRow, error) {
	names, err := listNames(parentFD)
	if err != nil {
		return nil, err
	}
	rows := make([]AttemptIndexRow, len(names))
	for index, name := range names {
		match := indexLeafPattern.FindStringSubmatch(name)
		if match == nil {
			return nil, errors.New("attempt index leaf is malformed")
		}
		ordinal, err := strconv.ParseUint(match[1], 10, 64)
		if err != nil || ordinal != uint64(index+1) {
			return nil, errors.New("attempt index contains a gap")
		}
		raw, err := readInstalled(parentFD, name, 1<<20)
		if err != nil {
			return nil, err
		}
		if _, err := contract.ValidateDocument(raw, attemptIndexSchema, 1<<20); err != nil {
			return nil, err
		}
		if err := json.Unmarshal(raw, &rows[index]); err != nil {
			return nil, err
		}
		if rows[index].AttemptOrdinal != ordinal {
			return nil, errors.New("attempt index name/ordinal differs")
		}
		if err := rows[index].validate(); err != nil {
			return nil, err
		}
	}
	return rows, nil
}

func ReserveAttempt(layout *Layout, input ReserveInput) (Attempt, error) {
	result := Attempt{ActiveFD: -1, JournalFD: -1}
	if layout == nil {
		return result, errors.New("attempt layout is absent")
	}
	if err := input.validate(); err != nil {
		return result, err
	}
	rows, err := loadIndexRows(layout.AttemptIndexFD)
	if err != nil {
		return result, err
	}
	if len(rows) >= int(MaxU53) {
		return result, errors.New("A8_PRODUCT_GENERATION_EXHAUSTED")
	}
	ordinal := uint64(len(rows) + 1)
	attemptID, err := AttemptID(AttemptPreimage{
		PublicationRootCapabilityID: input.PublicationRoot.CapabilityID,
		StagingRootCapabilityID:     input.StagingRoot.CapabilityID,
		CapsuleID:                   input.CapsuleID, BindingID: input.BindingID,
		PublisherIdentityID: input.PublisherIdentityID, Ordinal: ordinal,
	})
	if err != nil {
		return result, err
	}
	paths, err := AttemptPaths(ordinal, attemptID)
	if err != nil {
		return result, err
	}
	row := AttemptIndexRow{
		Schema: attemptIndexSchema, AttemptOrdinal: ordinal, AttemptID: attemptID,
		PublicationRootCapabilityID: input.PublicationRoot.CapabilityID,
		StagingRootCapabilityID:     input.StagingRoot.CapabilityID,
		CapsuleID:                   input.CapsuleID, BindingID: input.BindingID,
		PublisherIdentityID: input.PublisherIdentityID,
		StagingRelative:     paths.ActiveRelative, JournalRelative: paths.JournalRelative,
		InitialState: StateAttemptIndexed,
	}
	row.RowID = row.ExpectedID()
	if err := ProbeUnnamedInstall(layout.AttemptIndexFD); err != nil {
		return result, err
	}
	if err := ProbeUnnamedInstall(layout.AttemptsFD); err != nil {
		return result, err
	}
	if install, err := InstallImmutable(
		layout.AttemptIndexFD, paths.IndexLeaf, row.canonical(), 0o600,
	); err != nil || (install != InstallCreated && install != InstallEqual) {
		return result, fmt.Errorf("attempt index install: %w", err)
	}
	result.Index = row
	result.ActiveFD, err = ensureDirectory(layout.AttemptsFD, attemptID)
	if err != nil {
		result.Close()
		return result, err
	}
	result.JournalFD, err = ensureDirectory(result.ActiveFD, "journal")
	if err != nil {
		result.Close()
		return result, err
	}
	entry, raw, err := NewJournalEntry(
		attemptID, 0, StateAttemptIndexed, nil,
		input.PublicationRoot.DescriptorIdentity.IdentityID,
		input.StagingRoot.DescriptorIdentity.IdentityID,
		map[string]any{"attempt_index": indexMap(row)},
	)
	if err != nil {
		result.Close()
		return result, err
	}
	leaf, _ := JournalLeaf(0, StateAttemptIndexed)
	if _, err := InstallImmutable(result.JournalFD, leaf, raw, 0o600); err != nil {
		result.Close()
		return result, err
	}
	_ = entry
	return result, nil
}

func indexMap(value AttemptIndexRow) map[string]any {
	body := value.body()
	body["row_id"] = value.RowID
	return body
}

func LoadJournal(journalFD int) ([]JournalRecord, error) {
	names, err := listNames(journalFD)
	if err != nil {
		return nil, err
	}
	if len(names) == 0 {
		return nil, nil
	}
	records := make([]JournalRecord, len(names))
	for index, name := range names {
		match := journalLeafPattern.FindStringSubmatch(name)
		if match == nil {
			return nil, errors.New("journal leaf is malformed")
		}
		ordinal, err := strconv.ParseUint(match[1], 10, 32)
		state := State(match[2])
		if err != nil || ordinal != uint64(index) || !knownState(state) {
			return nil, errors.New("journal leaf order differs")
		}
		raw, err := readInstalled(journalFD, name, 16<<20)
		if err != nil {
			return nil, err
		}
		if _, err := contract.ValidateDocument(raw, journalSchema, 16<<20); err != nil {
			return nil, err
		}
		var entry JournalEntry
		decoder := json.NewDecoder(bytes.NewReader(raw))
		decoder.UseNumber()
		if err := decoder.Decode(&entry); err != nil {
			return nil, err
		}
		if entry.Ordinal != uint32(ordinal) || entry.State != state {
			return nil, errors.New("journal name/content differs")
		}
		records[index] = JournalRecord{Entry: entry, Raw: raw}
	}
	if err := ValidateJournalChain(records); err != nil {
		return nil, err
	}
	return records, nil
}

func validateIndexName(name string) bool {
	return indexLeafPattern.MatchString(name) && !strings.ContainsRune(name, 0)
}
