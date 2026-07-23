// Package nativepublication implements the bounded, pure state portions of
// the Native V15 / P339 local publication transaction.
package nativepublication

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"

	contract "tetra_language/tools/internal/nativebootstrapcontract"
)

const MaxU53 uint64 = 9007199254740991

const (
	RolePublicationRoot = "PUBLICATION_ROOT"
	RoleStagingRoot     = "STAGING_ROOT"
	RoleLockParent      = "LOCK_PARENT"
	RoleLockObject      = "LOCK_OBJECT"
	FileTypeDirectory   = "DIRECTORY"
	FileTypeRegular     = "REGULAR_FILE"
)

type AttemptPreimage struct {
	PublicationRootCapabilityID string
	StagingRootCapabilityID     string
	CapsuleID                   string
	BindingID                   string
	PublisherIdentityID         string
	Ordinal                     uint64
}

func raw32(value string) ([]byte, error) {
	if len(value) != 64 || value != strings.ToLower(value) {
		return nil, errors.New("identity is not canonical lowercase hex")
	}
	raw, err := hex.DecodeString(value)
	if err != nil || len(raw) != 32 {
		return nil, errors.New("identity is not raw32")
	}
	return raw, nil
}

func AttemptID(value AttemptPreimage) (string, error) {
	if value.Ordinal == 0 || value.Ordinal > MaxU53 {
		return "", errors.New("attempt ordinal is outside positive U53")
	}
	preimage := []byte("tetra.release.a8-product-publication-attempt.v2\x00")
	for _, item := range []string{
		value.PublicationRootCapabilityID, value.StagingRootCapabilityID,
		value.CapsuleID, value.BindingID, value.PublisherIdentityID,
	} {
		raw, err := raw32(item)
		if err != nil {
			return "", err
		}
		preimage = append(preimage, raw...)
	}
	ordinal := make([]byte, 8)
	binary.BigEndian.PutUint64(ordinal, value.Ordinal)
	preimage = append(preimage, ordinal...)
	sum := sha256.Sum256(preimage)
	return hex.EncodeToString(sum[:]), nil
}

type Paths struct {
	IndexLeaf       string
	ActiveRelative  string
	JournalRelative string
	ArchiveLeaf     string
	ArchiveRelative string
}

func AttemptPaths(ordinal uint64, attemptID string) (Paths, error) {
	if ordinal == 0 || ordinal > MaxU53 {
		return Paths{}, errors.New("attempt ordinal is outside positive U53")
	}
	if _, err := raw32(attemptID); err != nil {
		return Paths{}, err
	}
	ordinal16 := fmt.Sprintf("%016d", ordinal)
	active := ".tetra-a8/attempts/" + attemptID
	archiveLeaf := ordinal16 + "-" + attemptID
	return Paths{
		IndexLeaf:       ordinal16 + ".v2.json",
		ActiveRelative:  active,
		JournalRelative: active + "/journal",
		ArchiveLeaf:     archiveLeaf,
		ArchiveRelative: ".tetra-a8/archive/" + archiveLeaf,
	}, nil
}

type DescriptorIdentity struct {
	DescriptorRole string `json:"descriptor_role"`
	MountID        uint64 `json:"mount_id"`
	DeviceMajor    uint64 `json:"device_major"`
	DeviceMinor    uint64 `json:"device_minor"`
	Inode          uint64 `json:"inode"`
	FileType       string `json:"file_type"`
	Mode           uint16 `json:"mode"`
	UID            uint64 `json:"uid"`
	GID            uint64 `json:"gid"`
	NLink          uint64 `json:"nlink"`
	IdentityID     string `json:"identity_id"`
}

func (value DescriptorIdentity) ExpectedID() string {
	body := map[string]any{
		"descriptor_role": value.DescriptorRole,
		"mount_id":        value.MountID, "device_major": value.DeviceMajor,
		"device_minor": value.DeviceMinor, "inode": value.Inode,
		"file_type": value.FileType, "mode": value.Mode, "uid": value.UID,
		"gid": value.GID, "nlink": value.NLink,
	}
	return contract.ObjectID("tetra.release.descriptor-identity.v2", body)
}

func (value DescriptorIdentity) validate(role, fileType string) error {
	if value.DescriptorRole != role || value.FileType != fileType {
		return errors.New("descriptor role or type mismatch")
	}
	for _, item := range []uint64{
		value.MountID, value.DeviceMajor, value.DeviceMinor, value.Inode,
		value.UID, value.GID, value.NLink,
	} {
		if item > MaxU53 {
			return errors.New("descriptor scalar exceeds U53")
		}
	}
	if value.MountID == 0 {
		return errors.New("descriptor mount ID is zero")
	}
	if value.Inode == 0 {
		return errors.New("descriptor inode is zero")
	}
	if value.NLink == 0 {
		return errors.New("descriptor link count is zero")
	}
	if value.IdentityID != value.ExpectedID() {
		return errors.New("descriptor identity digest mismatch")
	}
	if fileType == FileTypeRegular && value.NLink != 1 {
		return errors.New("lock object link count differs")
	}
	return nil
}

type DescriptorSet struct {
	PublicationRoot DescriptorIdentity
	StagingRoot     DescriptorIdentity
	LockParent      DescriptorIdentity
	LockObject      DescriptorIdentity
}

func descriptorKey(value DescriptorIdentity) string {
	return fmt.Sprintf("%d:%d:%d", value.DeviceMajor, value.DeviceMinor, value.Inode)
}

func (set DescriptorSet) Validate() error {
	items := []struct {
		value    DescriptorIdentity
		role     string
		fileType string
	}{
		{set.PublicationRoot, RolePublicationRoot, FileTypeDirectory},
		{set.StagingRoot, RoleStagingRoot, FileTypeDirectory},
		{set.LockParent, RoleLockParent, FileTypeDirectory},
		{set.LockObject, RoleLockObject, FileTypeRegular},
	}
	mount := set.PublicationRoot.MountID
	seen := map[string]bool{}
	for _, item := range items {
		if err := item.value.validate(item.role, item.fileType); err != nil {
			return err
		}
		if item.value.MountID != mount {
			return errors.New("descriptor mount mismatch")
		}
		key := descriptorKey(item.value)
		if seen[key] {
			return errors.New("descriptor alias")
		}
		seen[key] = true
	}
	return nil
}

type LastStateClass string

const (
	LastNone       LastStateClass = "NONE"
	LastNonArchive LastStateClass = "NONARCHIVE"
	LastIntent     LastStateClass = "INTENT"
	LastArchived   LastStateClass = "ARCHIVED"
)

type ReconcileClass string

const (
	ClassIndexOnly          ReconcileClass = "INDEX_ONLY"
	ClassActiveEmptyJournal ReconcileClass = "ACTIVE_EMPTY_JOURNAL"
	ClassActiveWAL          ReconcileClass = "ACTIVE_WAL"
	ClassArchiveActiveOnly  ReconcileClass = "ARCHIVE_IN_PROGRESS_ACTIVE_ONLY"
	ClassArchiveArchiveOnly ReconcileClass = "ARCHIVE_IN_PROGRESS_ARCHIVE_ONLY"
	ClassTerminalArchive    ReconcileClass = "TERMINAL_ARCHIVE"
)

func ClassifyPresence(indexed, active, archived bool, last LastStateClass) (ReconcileClass, bool) {
	switch {
	case indexed && !active && !archived && last == LastNone:
		return ClassIndexOnly, true
	case indexed && active && !archived && last == LastNone:
		return ClassActiveEmptyJournal, true
	case indexed && active && !archived && last == LastNonArchive:
		return ClassActiveWAL, true
	case indexed && active && !archived && last == LastIntent:
		return ClassArchiveActiveOnly, true
	case indexed && !active && archived && last == LastIntent:
		return ClassArchiveArchiveOnly, true
	case indexed && !active && archived && last == LastArchived:
		return ClassTerminalArchive, true
	default:
		return "", false
	}
}

type State string

const (
	StateAttemptIndexed            State = "ATTEMPT_INDEXED"
	StatePreflightValidated        State = "PREFLIGHT_VALIDATED"
	StateGenerationReserved        State = "GENERATION_RESERVED"
	StateClaimInstalled            State = "CLAIM_INSTALLED"
	StateImmutablePointerInstalled State = "IMMUTABLE_POINTER_INSTALLED"
	StateCurrentInstallIntent      State = "CURRENT_INSTALL_INTENT"
	StateCurrentCommitted          State = "CURRENT_COMMITTED"
	StateEqualReplayClassified     State = "EQUAL_REPLAY_CLASSIFIED"
	StateUnequalConflictClassified State = "UNEQUAL_CONFLICT_CLASSIFIED"
	StateFailedPrecommit           State = "FAILED_PRECOMMIT"
	StateReceiptPrepared           State = "RECEIPT_PREPARED"
	StateReceiptInstalled          State = "RECEIPT_INSTALLED"
	StateReceiptDurable            State = "RECEIPT_DURABLE"
	StateAttemptArchiveIntent      State = "ATTEMPT_ARCHIVE_INTENT"
	StateAttemptArchived           State = "ATTEMPT_ARCHIVED"
)

var directTransitions = map[[2]State]bool{
	{StateAttemptIndexed, StatePreflightValidated}:              true,
	{StatePreflightValidated, StateGenerationReserved}:          true,
	{StateGenerationReserved, StateClaimInstalled}:              true,
	{StateClaimInstalled, StateImmutablePointerInstalled}:       true,
	{StateImmutablePointerInstalled, StateCurrentInstallIntent}: true,
	{StateCurrentInstallIntent, StateCurrentCommitted}:          true,
	{StatePreflightValidated, StateEqualReplayClassified}:       true,
	{StatePreflightValidated, StateUnequalConflictClassified}:   true,
	{StateCurrentCommitted, StateReceiptPrepared}:               true,
	{StateEqualReplayClassified, StateReceiptPrepared}:          true,
	{StateUnequalConflictClassified, StateReceiptPrepared}:      true,
	{StateFailedPrecommit, StateReceiptPrepared}:                true,
	{StateReceiptPrepared, StateReceiptInstalled}:               true,
	{StateReceiptInstalled, StateReceiptDurable}:                true,
	{StateReceiptDurable, StateAttemptArchiveIntent}:            true,
	{StateAttemptArchiveIntent, StateAttemptArchived}:           true,
}

func CanTransition(from, to State) bool {
	if directTransitions[[2]State{from, to}] {
		return true
	}
	if to != StateFailedPrecommit {
		return false
	}
	switch from {
	case StateAttemptIndexed, StatePreflightValidated, StateGenerationReserved,
		StateClaimInstalled, StateImmutablePointerInstalled, StateCurrentInstallIntent:
		return true
	default:
		return false
	}
}
