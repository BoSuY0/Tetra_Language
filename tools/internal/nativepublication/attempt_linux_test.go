//go:build linux && amd64

package nativepublication

import (
	"os"
	"strings"
	"syscall"
	"testing"
)

func TestReserveAttemptUsesContiguousImmutableIndexAndOrdinalZeroWAL(t *testing.T) {
	publication, staging, layout := testLayout(t)
	pubIdentity, err := ObserveDescriptor(int(publication.Fd()), RolePublicationRoot, FileTypeDirectory)
	if err != nil {
		t.Fatal(err)
	}
	stageIdentity, err := ObserveDescriptor(int(staging.Fd()), RoleStagingRoot, FileTypeDirectory)
	if err != nil {
		t.Fatal(err)
	}
	pubCapability, err := NewPublicationRootCapability(pubIdentity, 10)
	if err != nil {
		t.Fatal(err)
	}
	stageCapability, err := NewPublicationRootCapability(stageIdentity, 15)
	if err != nil {
		t.Fatal(err)
	}
	input := ReserveInput{
		PublicationRoot: pubCapability, StagingRoot: stageCapability,
		CapsuleID: strings.Repeat("a", 64), BindingID: strings.Repeat("b", 64),
		PublisherIdentityID: strings.Repeat("c", 64),
	}
	first, err := ReserveAttempt(layout, input)
	if err != nil {
		t.Fatal(err)
	}
	defer first.Close()
	if first.Index.AttemptOrdinal != 1 || first.Index.RowID != first.Index.ExpectedID() {
		t.Fatalf("first index differs: %+v", first.Index)
	}
	records, err := LoadJournal(first.JournalFD)
	if err != nil {
		t.Fatal(err)
	}
	if len(records) != 1 || records[0].Entry.State != StateAttemptIndexed {
		t.Fatalf("initial journal differs: %+v", records)
	}
	first.Close()
	second, err := ReserveAttempt(layout, input)
	if err != nil {
		t.Fatal(err)
	}
	defer second.Close()
	if second.Index.AttemptOrdinal != 2 || second.Index.AttemptID == first.Index.AttemptID {
		t.Fatalf("second index differs: %+v", second.Index)
	}
}

func TestReserveAttemptRejectsIndexGapInsteadOfReusingOrdinal(t *testing.T) {
	_, _, layout := testLayout(t)
	input := ReserveInput{
		PublicationRoot: testCapability(t, RolePublicationRoot, 10, 1),
		StagingRoot:     testCapability(t, RoleStagingRoot, 15, 2),
		CapsuleID:       strings.Repeat("a", 64), BindingID: strings.Repeat("b", 64),
		PublisherIdentityID: strings.Repeat("c", 64),
	}
	first, err := ReserveAttempt(layout, input)
	if err != nil {
		t.Fatal(err)
	}
	first.Close()
	second, err := ReserveAttempt(layout, input)
	if err != nil {
		t.Fatal(err)
	}
	second.Close()
	if err := syscall.Unlinkat(layout.AttemptIndexFD, "0000000000000001.v2.json"); err != nil {
		t.Fatal(err)
	}
	if _, err := ReserveAttempt(layout, input); err == nil {
		t.Fatal("index gap was reused")
	}
}

func testLayout(t *testing.T) (*os.File, *os.File, *Layout) {
	t.Helper()
	base := t.TempDir()
	publicationPath, stagingPath := base+"/publication", base+"/staging"
	if err := os.Mkdir(publicationPath, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(stagingPath, 0o700); err != nil {
		t.Fatal(err)
	}
	publication, err := os.Open(publicationPath)
	if err != nil {
		t.Fatal(err)
	}
	staging, err := os.Open(stagingPath)
	if err != nil {
		publication.Close()
		t.Fatal(err)
	}
	layout, err := OpenLayout(int(publication.Fd()), int(staging.Fd()))
	if err != nil {
		publication.Close()
		staging.Close()
		t.Fatal(err)
	}
	t.Cleanup(func() {
		layout.Close()
		publication.Close()
		staging.Close()
	})
	return publication, staging, &layout
}

func testCapability(t *testing.T, role string, fd int, inode uint64) PublicationRootCapability {
	t.Helper()
	value := DescriptorIdentity{
		DescriptorRole: role, MountID: 1, DeviceMajor: 8, DeviceMinor: 1,
		Inode: inode, FileType: FileTypeDirectory, Mode: 0o700,
		UID: 1, GID: 1, NLink: 2,
	}
	value.IdentityID = value.ExpectedID()
	result, err := NewPublicationRootCapability(value, fd)
	if err != nil {
		t.Fatal(err)
	}
	return result
}
