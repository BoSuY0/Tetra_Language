package nativepublication

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"strings"
	"testing"
)

func TestAttemptIDUsesExactRaw32Framing(t *testing.T) {
	input := AttemptPreimage{
		PublicationRootCapabilityID: strings.Repeat("1a", 32),
		StagingRootCapabilityID:     strings.Repeat("2b", 32),
		CapsuleID:                   strings.Repeat("3c", 32),
		BindingID:                   strings.Repeat("4d", 32),
		PublisherIdentityID:         strings.Repeat("5e", 32),
		Ordinal:                     42,
	}
	got, err := AttemptID(input)
	if err != nil {
		t.Fatal(err)
	}
	preimage := append([]byte("tetra.release.a8-product-publication-attempt.v2\x00"), mustRaw32(t, input.PublicationRootCapabilityID)...)
	preimage = append(preimage, mustRaw32(t, input.StagingRootCapabilityID)...)
	preimage = append(preimage, mustRaw32(t, input.CapsuleID)...)
	preimage = append(preimage, mustRaw32(t, input.BindingID)...)
	preimage = append(preimage, mustRaw32(t, input.PublisherIdentityID)...)
	ordinal := make([]byte, 8)
	binary.BigEndian.PutUint64(ordinal, input.Ordinal)
	preimage = append(preimage, ordinal...)
	sum := sha256.Sum256(preimage)
	if got != hex.EncodeToString(sum[:]) {
		t.Fatalf("attempt ID differs: %s", got)
	}
	input.CapsuleID = strings.ToUpper(input.CapsuleID)
	if _, err := AttemptID(input); err == nil {
		t.Fatal("uppercase raw32 accepted")
	}
}

func mustRaw32(t *testing.T, value string) []byte {
	t.Helper()
	raw, err := hex.DecodeString(value)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func TestOrdinalAndAttemptPathsAreCanonical(t *testing.T) {
	attempt := strings.Repeat("a", 64)
	paths, err := AttemptPaths(7, attempt)
	if err != nil {
		t.Fatal(err)
	}
	if paths.IndexLeaf != "0000000000000007.v2.json" {
		t.Fatalf("index leaf: %s", paths.IndexLeaf)
	}
	if paths.ActiveRelative != ".tetra-a8/attempts/"+attempt ||
		paths.JournalRelative != ".tetra-a8/attempts/"+attempt+"/journal" ||
		paths.ArchiveLeaf != "0000000000000007-"+attempt ||
		paths.ArchiveRelative != ".tetra-a8/archive/0000000000000007-"+attempt {
		t.Fatalf("paths differ: %+v", paths)
	}
	for _, ordinal := range []uint64{0, MaxU53 + 1} {
		if _, err := AttemptPaths(ordinal, attempt); err == nil {
			t.Fatalf("ordinal %d accepted", ordinal)
		}
	}
}

func TestDescriptorSetRequiresFourStableSameMountNonaliases(t *testing.T) {
	base := func(role, fileType string, inode uint64, mode uint16, links uint64) DescriptorIdentity {
		value := DescriptorIdentity{
			DescriptorRole: role, MountID: 9, DeviceMajor: 8, DeviceMinor: 1,
			Inode: inode, FileType: fileType, Mode: mode, UID: 1000, GID: 1000,
			NLink: links,
		}
		value.IdentityID = value.ExpectedID()
		return value
	}
	set := DescriptorSet{
		PublicationRoot: base(RolePublicationRoot, FileTypeDirectory, 10, 0o755, 2),
		StagingRoot:     base(RoleStagingRoot, FileTypeDirectory, 11, 0o700, 2),
		LockParent:      base(RoleLockParent, FileTypeDirectory, 12, 0o700, 2),
		LockObject:      base(RoleLockObject, FileTypeRegular, 13, 0o600, 1),
	}
	if err := set.Validate(); err != nil {
		t.Fatal(err)
	}
	mutated := set
	mutated.StagingRoot.Inode = set.PublicationRoot.Inode
	mutated.StagingRoot.IdentityID = mutated.StagingRoot.ExpectedID()
	if err := mutated.Validate(); err == nil {
		t.Fatal("root alias accepted")
	}
	mutated = set
	mutated.LockObject.MountID++
	mutated.LockObject.IdentityID = mutated.LockObject.ExpectedID()
	if err := mutated.Validate(); err == nil {
		t.Fatal("mount drift accepted")
	}
}

func TestReconciliationTruthTableIsTotalAndDisjoint(t *testing.T) {
	lastStates := []LastStateClass{LastNone, LastNonArchive, LastIntent, LastArchived}
	valid := map[ReconcileClass]bool{
		ClassIndexOnly: true, ClassActiveEmptyJournal: true, ClassActiveWAL: true,
		ClassArchiveActiveOnly: true, ClassArchiveArchiveOnly: true,
		ClassTerminalArchive: true,
	}
	accepted := 0
	for mask := 0; mask < 8; mask++ {
		for _, last := range lastStates {
			class, ok := ClassifyPresence(
				mask&4 != 0, mask&2 != 0, mask&1 != 0, last,
			)
			if ok {
				accepted++
				if !valid[class] {
					t.Fatalf("unknown accepted class %q", class)
				}
			} else if class != "" {
				t.Fatalf("invalid tuple returned class %q", class)
			}
		}
	}
	if accepted != 6 {
		t.Fatalf("accepted %d tuples, want 6", accepted)
	}
}

func TestWALTransitionGrammarIsExact(t *testing.T) {
	valid := [][2]State{
		{StateAttemptIndexed, StatePreflightValidated},
		{StatePreflightValidated, StateGenerationReserved},
		{StateGenerationReserved, StateClaimInstalled},
		{StateClaimInstalled, StateImmutablePointerInstalled},
		{StateImmutablePointerInstalled, StateCurrentInstallIntent},
		{StateCurrentInstallIntent, StateCurrentCommitted},
		{StatePreflightValidated, StateEqualReplayClassified},
		{StatePreflightValidated, StateUnequalConflictClassified},
		{StateCurrentCommitted, StateReceiptPrepared},
		{StateEqualReplayClassified, StateReceiptPrepared},
		{StateUnequalConflictClassified, StateReceiptPrepared},
		{StateFailedPrecommit, StateReceiptPrepared},
		{StateReceiptPrepared, StateReceiptInstalled},
		{StateReceiptInstalled, StateReceiptDurable},
		{StateReceiptDurable, StateAttemptArchiveIntent},
		{StateAttemptArchiveIntent, StateAttemptArchived},
	}
	for _, pair := range valid {
		if !CanTransition(pair[0], pair[1]) {
			t.Fatalf("valid transition rejected: %s -> %s", pair[0], pair[1])
		}
	}
	for _, from := range []State{
		StateAttemptIndexed, StatePreflightValidated, StateGenerationReserved,
		StateClaimInstalled, StateImmutablePointerInstalled, StateCurrentInstallIntent,
	} {
		if !CanTransition(from, StateFailedPrecommit) {
			t.Fatalf("precommit failure rejected from %s", from)
		}
	}
	for _, pair := range [][2]State{
		{StateAttemptIndexed, StateCurrentCommitted},
		{StateCurrentCommitted, StateFailedPrecommit},
		{StateReceiptDurable, StateReceiptPrepared},
		{StateAttemptArchived, StateAttemptArchived},
	} {
		if CanTransition(pair[0], pair[1]) {
			t.Fatalf("illegal transition accepted: %s -> %s", pair[0], pair[1])
		}
	}
}
