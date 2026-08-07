//go:build linux && amd64

package nativepublication

import (
	"encoding/binary"
	"errors"
	"syscall"
	"unsafe"

	contract "tetra_language/tools/internal/nativebootstrapcontract"
)

const (
	sysStatx             = 332
	atEmptyPath          = 0x1000
	statxBasicStats      = 0x07ff
	statxMountID         = 0x1000
	requiredStatxMask    = statxBasicStats | statxMountID
	modeTypeMask         = 0xf000
	modeDirectory        = 0x4000
	modeRegular          = 0x8000
	resolutionPolicyP339 = "RESOLVE_BENEATH|RESOLVE_NO_SYMLINKS|RESOLVE_NO_MAGICLINKS|RESOLVE_NO_XDEV"
)

func ObserveDescriptor(fd int, role, expectedType string) (DescriptorIdentity, error) {
	if fd < 0 {
		return DescriptorIdentity{}, errors.New("negative descriptor")
	}
	empty := []byte{0}
	var raw [256]byte
	_, _, errno := syscall.Syscall6(
		sysStatx,
		uintptr(fd),
		uintptr(unsafe.Pointer(&empty[0])),
		atEmptyPath,
		requiredStatxMask,
		uintptr(unsafe.Pointer(&raw[0])),
		0,
	)
	if errno != 0 {
		return DescriptorIdentity{}, errno
	}
	order := binary.LittleEndian
	if order.Uint32(raw[0:4])&requiredStatxMask != requiredStatxMask {
		return DescriptorIdentity{}, errors.New("statx result lacks mandatory mask")
	}
	mode := order.Uint16(raw[28:30])
	fileType := ""
	switch mode & modeTypeMask {
	case modeDirectory:
		fileType = FileTypeDirectory
	case modeRegular:
		fileType = FileTypeRegular
	default:
		return DescriptorIdentity{}, errors.New("descriptor type is not admitted")
	}
	if fileType != expectedType {
		return DescriptorIdentity{}, errors.New("descriptor type differs")
	}
	value := DescriptorIdentity{
		DescriptorRole: role,
		MountID:        order.Uint64(raw[144:152]),
		DeviceMajor:    uint64(order.Uint32(raw[136:140])),
		DeviceMinor:    uint64(order.Uint32(raw[140:144])),
		Inode:          order.Uint64(raw[32:40]),
		FileType:       fileType,
		Mode:           mode & 0x0fff,
		UID:            uint64(order.Uint32(raw[20:24])),
		GID:            uint64(order.Uint32(raw[24:28])),
		NLink:          uint64(order.Uint32(raw[16:20])),
	}
	value.IdentityID = value.ExpectedID()
	if err := value.validate(role, expectedType); err != nil {
		return DescriptorIdentity{}, err
	}
	return value, nil
}

type PublicationRootCapability struct {
	DescriptorIdentity DescriptorIdentity `json:"descriptor_identity"`
	FDNumber           int                `json:"fd_number"`
	Access             string             `json:"access"`
	ResolutionPolicy   string             `json:"resolution_policy"`
	CapabilityID       string             `json:"capability_id"`
}

func (value PublicationRootCapability) ExpectedID() string {
	body := map[string]any{
		"descriptor_identity": value.DescriptorIdentity,
		"fd_number":           value.FDNumber,
		"access":              value.Access,
		"resolution_policy":   value.ResolutionPolicy,
	}
	return contract.ObjectID("tetra.release.publication-root-capability.v2", body)
}

func NewPublicationRootCapability(identity DescriptorIdentity, fd int) (PublicationRootCapability, error) {
	expectedRole := ""
	switch fd {
	case 10:
		expectedRole = RolePublicationRoot
	case 15:
		expectedRole = RoleStagingRoot
	default:
		return PublicationRootCapability{}, errors.New("capability fd is not fixed")
	}
	if err := identity.validate(expectedRole, FileTypeDirectory); err != nil {
		return PublicationRootCapability{}, err
	}
	value := PublicationRootCapability{
		DescriptorIdentity: identity,
		FDNumber:           fd,
		Access:             "READ_WRITE",
		ResolutionPolicy:   resolutionPolicyP339,
	}
	value.CapabilityID = value.ExpectedID()
	return value, nil
}
