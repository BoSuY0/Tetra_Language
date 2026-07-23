//go:build linux && amd64

package nativepublication

import (
	"errors"
	"syscall"
	"time"

	contract "tetra_language/tools/internal/nativebootstrapcontract"
)

const (
	lockLeaf  = "publication.lock.v1"
	fOFDSetLK = 37
)

func ProvisionLock(publicationMetaFD int) error {
	fd, err := openAtBeneath(
		publicationMetaFD, lockLeaf,
		syscall.O_RDWR|syscall.O_CREAT|syscall.O_EXCL, 0o600,
	)
	if errors.Is(err, syscall.EEXIST) {
		fd, err = openAtBeneath(publicationMetaFD, lockLeaf, syscall.O_RDWR, 0)
	}
	if err != nil {
		return err
	}
	defer syscall.Close(fd)
	lock, err := ObserveDescriptor(fd, RoleLockObject, FileTypeRegular)
	if err != nil {
		return err
	}
	if lock.Mode != 0o600 || lock.NLink != 1 {
		return errors.New("permanent lock identity differs")
	}
	if err := syscall.Fdatasync(fd); err != nil {
		return err
	}
	return syscall.Fsync(publicationMetaFD)
}

type LockIdentity struct {
	Schema                      string `json:"schema"`
	PublicationRootCapabilityID string `json:"publication_root_capability_id"`
	RootMountID                 uint64 `json:"root_mount_id"`
	RootDevice                  uint64 `json:"root_device"`
	RootInode                   uint64 `json:"root_inode"`
	LockName                    string `json:"lock_name"`
	LockDevice                  uint64 `json:"lock_device"`
	LockInode                   uint64 `json:"lock_inode"`
	LockLinkCount               uint64 `json:"lock_link_count"`
	ParentDevice                uint64 `json:"parent_device"`
	ParentInode                 uint64 `json:"parent_inode"`
	RangeStart                  uint64 `json:"range_start"`
	RangeLength                 uint64 `json:"range_length"`
	OwnerUID                    uint64 `json:"owner_uid"`
	Mode                        uint16 `json:"mode"`
	PermanentNoReplace          bool   `json:"permanent_no_replace"`
	LockID                      string `json:"lock_id"`
}

func lockDevice(identity DescriptorIdentity) (uint64, error) {
	value := identity.DeviceMajor<<32 | identity.DeviceMinor
	if value > MaxU53 {
		return 0, errors.New("A8_PRODUCT_LOCK_IDENTITY_MISMATCH: device exceeds U53")
	}
	return value, nil
}

func (value LockIdentity) body() map[string]any {
	return map[string]any{
		"schema":                         value.Schema,
		"publication_root_capability_id": value.PublicationRootCapabilityID,
		"root_mount_id":                  value.RootMountID, "root_device": value.RootDevice,
		"root_inode": value.RootInode, "lock_name": value.LockName,
		"lock_device": value.LockDevice, "lock_inode": value.LockInode,
		"lock_link_count": value.LockLinkCount, "parent_device": value.ParentDevice,
		"parent_inode": value.ParentInode, "range_start": value.RangeStart,
		"range_length": value.RangeLength, "owner_uid": value.OwnerUID,
		"mode": value.Mode, "permanent_no_replace": value.PermanentNoReplace,
	}
}

func (value LockIdentity) ExpectedID() string {
	return contract.ObjectID("tetra.release.a8-product-publication-lock.v2", value.body())
}

type PermanentLock struct {
	FD                int
	PublicationRootFD int
	PublicationMetaFD int
	PublicationRoot   DescriptorIdentity
	LockParent        DescriptorIdentity
	LockObject        DescriptorIdentity
	Identity          LockIdentity
}

func OpenLock(publicationRootFD, publicationMetaFD int) (*PermanentLock, error) {
	root, err := ObserveDescriptor(
		publicationRootFD, RolePublicationRoot, FileTypeDirectory,
	)
	if err != nil {
		return nil, err
	}
	parent, err := ObserveDescriptor(
		publicationMetaFD, RoleLockParent, FileTypeDirectory,
	)
	if err != nil {
		return nil, err
	}
	fd, err := openAtBeneath(publicationMetaFD, lockLeaf, syscall.O_RDWR, 0)
	if err != nil {
		return nil, err
	}
	lock, err := ObserveDescriptor(fd, RoleLockObject, FileTypeRegular)
	if err != nil {
		syscall.Close(fd)
		return nil, err
	}
	if root.MountID != parent.MountID || root.MountID != lock.MountID ||
		descriptorKey(root) == descriptorKey(parent) ||
		descriptorKey(root) == descriptorKey(lock) ||
		descriptorKey(parent) == descriptorKey(lock) ||
		lock.Mode != 0o600 || lock.NLink != 1 {
		syscall.Close(fd)
		return nil, errors.New("A8_PRODUCT_LOCK_IDENTITY_MISMATCH")
	}
	capability, err := NewPublicationRootCapability(root, 10)
	if err != nil {
		syscall.Close(fd)
		return nil, err
	}
	rootDevice, err := lockDevice(root)
	if err != nil {
		syscall.Close(fd)
		return nil, err
	}
	parentDevice, err := lockDevice(parent)
	if err != nil {
		syscall.Close(fd)
		return nil, err
	}
	lockObjectDevice, err := lockDevice(lock)
	if err != nil {
		syscall.Close(fd)
		return nil, err
	}
	identity := LockIdentity{
		Schema:                      "https://tetra-lang.org/schemas/release/a8-product-publication-lock.v2.schema.json",
		PublicationRootCapabilityID: capability.CapabilityID,
		RootMountID:                 root.MountID, RootDevice: rootDevice, RootInode: root.Inode,
		LockName: lockLeaf, LockDevice: lockObjectDevice, LockInode: lock.Inode,
		LockLinkCount: lock.NLink, ParentDevice: parentDevice, ParentInode: parent.Inode,
		RangeStart: 0, RangeLength: 0, OwnerUID: lock.UID, Mode: 0o600,
		PermanentNoReplace: true,
	}
	identity.LockID = identity.ExpectedID()
	return &PermanentLock{
		FD: fd, PublicationRootFD: publicationRootFD,
		PublicationMetaFD: publicationMetaFD, PublicationRoot: root,
		LockParent: parent, LockObject: lock, Identity: identity,
	}, nil
}

func (lock *PermanentLock) Close() {
	if lock != nil && lock.FD >= 0 {
		_ = syscall.Close(lock.FD)
		lock.FD = -1
	}
}

func (lock *PermanentLock) Revalidate() error {
	current, err := OpenLock(lock.PublicationRootFD, lock.PublicationMetaFD)
	if err != nil {
		return err
	}
	defer current.Close()
	if current.Identity != lock.Identity ||
		current.PublicationRoot != lock.PublicationRoot ||
		current.LockParent != lock.LockParent ||
		current.LockObject != lock.LockObject {
		return errors.New("A8_PRODUCT_LOCK_IDENTITY_MISMATCH")
	}
	return nil
}

func (lock *PermanentLock) Acquire(timeout time.Duration) (func() error, error) {
	if lock == nil || lock.FD < 0 || timeout <= 0 {
		return nil, errors.New("lock acquisition input differs")
	}
	flock := syscall.Flock_t{
		Type: syscall.F_WRLCK, Whence: 0, Start: 0, Len: 0,
	}
	deadline := time.Now().Add(timeout)
	for {
		err := syscall.FcntlFlock(uintptr(lock.FD), fOFDSetLK, &flock)
		if err == nil {
			released := false
			return func() error {
				if released {
					return errors.New("lock released twice")
				}
				released = true
				unlock := syscall.Flock_t{
					Type: syscall.F_UNLCK, Whence: 0, Start: 0, Len: 0,
				}
				return syscall.FcntlFlock(uintptr(lock.FD), fOFDSetLK, &unlock)
			}, nil
		}
		if !errors.Is(err, syscall.EAGAIN) && !errors.Is(err, syscall.EACCES) {
			return nil, err
		}
		if !time.Now().Before(deadline) {
			return nil, errors.New("A8_PRODUCT_LOCK_TIMEOUT")
		}
		time.Sleep(time.Millisecond)
	}
}
