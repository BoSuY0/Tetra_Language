//go:build linux && amd64

package nativepublication

import (
	"os"
	"path/filepath"
	"testing"
)

func TestObserveDescriptorUsesKernelMountIdentity(t *testing.T) {
	root := t.TempDir()
	publication := filepath.Join(root, "publication")
	staging := filepath.Join(root, "staging")
	lockParent := filepath.Join(publication, ".tetra-a8")
	for _, path := range []string{publication, staging, lockParent} {
		if err := os.MkdirAll(path, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	lockPath := filepath.Join(lockParent, "publication.lock.v1")
	if err := os.WriteFile(lockPath, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	open := func(path string, flags int) *os.File {
		file, err := os.OpenFile(path, flags, 0)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { file.Close() })
		return file
	}
	pubFile, stageFile := open(publication, os.O_RDONLY), open(staging, os.O_RDONLY)
	parentFile, lockFile := open(lockParent, os.O_RDONLY), open(lockPath, os.O_RDWR)
	pub, err := ObserveDescriptor(int(pubFile.Fd()), RolePublicationRoot, FileTypeDirectory)
	if err != nil {
		t.Fatal(err)
	}
	stage, err := ObserveDescriptor(int(stageFile.Fd()), RoleStagingRoot, FileTypeDirectory)
	if err != nil {
		t.Fatal(err)
	}
	parent, err := ObserveDescriptor(int(parentFile.Fd()), RoleLockParent, FileTypeDirectory)
	if err != nil {
		t.Fatal(err)
	}
	lock, err := ObserveDescriptor(int(lockFile.Fd()), RoleLockObject, FileTypeRegular)
	if err != nil {
		t.Fatal(err)
	}
	set := DescriptorSet{
		PublicationRoot: pub, StagingRoot: stage, LockParent: parent, LockObject: lock,
	}
	if err := set.Validate(); err != nil {
		t.Fatal(err)
	}
	if pub.MountID == 0 || pub.IdentityID != pub.ExpectedID() {
		t.Fatalf("invalid statx identity: %+v", pub)
	}
}

func TestPublicationCapabilityBindsFixedRoleFD(t *testing.T) {
	identity := DescriptorIdentity{
		DescriptorRole: RolePublicationRoot, MountID: 1, DeviceMajor: 8,
		DeviceMinor: 1, Inode: 2, FileType: FileTypeDirectory, Mode: 0o700,
		UID: 1, GID: 1, NLink: 2,
	}
	identity.IdentityID = identity.ExpectedID()
	capability, err := NewPublicationRootCapability(identity, 10)
	if err != nil {
		t.Fatal(err)
	}
	if capability.CapabilityID != capability.ExpectedID() {
		t.Fatal("capability identity differs")
	}
	if _, err := NewPublicationRootCapability(identity, 15); err == nil {
		t.Fatal("publication role accepted staging fd")
	}
}
