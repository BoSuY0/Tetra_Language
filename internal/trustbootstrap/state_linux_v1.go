//go:build linux && amd64

package trustbootstrap

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"syscall"
	"unsafe"
)

const (
	LocatorBytes    = 256
	AnchorFileBytes = 4096
	AnchorSlotBytes = 2048

	linuxOpenat2        = 437
	linuxOPath          = 0x200000
	resolveNoXDev       = 0x01
	resolveNoMagicLinks = 0x02
	resolveNoSymlinks   = 0x04
	resolveBeneath      = 0x08
	requiredResolveMask = resolveNoXDev | resolveNoMagicLinks | resolveNoSymlinks | resolveBeneath
)

type Locator struct {
	Generation              uint64
	ClusterUUID             [16]byte
	PrivacyDomainUUID       [16]byte
	DeploymentUUID          [16]byte
	NodeID                  uint32
	ClusterGenesisJCSSHA256 [32]byte
	PrivacyGenesisJCSSHA256 [32]byte
	ClusterOfflineRootKeyID [32]byte
	PrivacyOfflineRootKeyID [32]byte
}

type AnchorKind uint16

const (
	AnchorCluster AnchorKind = 1
	AnchorPrivacy AnchorKind = 2
)

type AnchorState struct {
	Kind                    AnchorKind
	SlotIndex               uint16
	StateGeneration         uint64
	BootstrapEpoch          uint64
	BootstrapJCSSHA256      [32]byte
	BootstrapEnvelopeSHA256 [32]byte
	PreviousJCSSHA256       [32]byte
	DomainBindingSHA256     [32]byte
}

func ParseCanonicalUUIDv4(value string) ([16]byte, error) {
	var result [16]byte
	if len(value) != 36 || value[8] != '-' || value[13] != '-' ||
		value[18] != '-' || value[23] != '-' {
		return result, errors.New("UUID is not canonical")
	}
	rawIndex := 0
	for index := 0; index < len(value); {
		if value[index] == '-' {
			index++
			continue
		}
		if index+1 >= len(value) {
			return result, errors.New("UUID is truncated")
		}
		high, okHigh := lowerHexNibble(value[index])
		low, okLow := lowerHexNibble(value[index+1])
		if !okHigh || !okLow {
			return result, errors.New("UUID is not lowercase hexadecimal")
		}
		result[rawIndex] = high<<4 | low
		rawIndex++
		index += 2
	}
	if result == ([16]byte{}) || result[6]>>4 != 4 || result[8]>>6 != 2 {
		return [16]byte{}, errors.New("UUID is not nonzero RFC 9562 UUIDv4")
	}
	return result, nil
}

func FormatCanonicalUUID(uuid [16]byte) (string, error) {
	if uuid == ([16]byte{}) || uuid[6]>>4 != 4 || uuid[8]>>6 != 2 {
		return "", errors.New("UUID bytes are not RFC 9562 UUIDv4")
	}
	encoded := hex.EncodeToString(uuid[:])
	return encoded[0:8] + "-" + encoded[8:12] + "-" + encoded[12:16] + "-" +
		encoded[16:20] + "-" + encoded[20:32], nil
}

func lowerHexNibble(value byte) (byte, bool) {
	switch {
	case value >= '0' && value <= '9':
		return value - '0', true
	case value >= 'a' && value <= 'f':
		return value - 'a' + 10, true
	default:
		return 0, false
	}
}

func EncodeLocator(locator Locator) ([]byte, error) {
	if locator.Generation != 1 || locator.NodeID == 0 ||
		locator.ClusterUUID == ([16]byte{}) ||
		locator.PrivacyDomainUUID == ([16]byte{}) ||
		locator.DeploymentUUID == ([16]byte{}) {
		return nil, errors.New("locator identity mismatch")
	}
	for _, uuid := range [][16]byte{
		locator.ClusterUUID, locator.PrivacyDomainUUID, locator.DeploymentUUID,
	} {
		if uuid[6]>>4 != 4 || uuid[8]>>6 != 2 {
			return nil, errors.New("locator UUID profile mismatch")
		}
	}
	raw := make([]byte, LocatorBytes)
	copy(raw[0:8], []byte("T4LOC001"))
	putU16(raw[8:10], 1)
	putU16(raw[10:12], LocatorBytes)
	putU64(raw[16:24], locator.Generation)
	copy(raw[24:40], locator.ClusterUUID[:])
	copy(raw[40:56], locator.PrivacyDomainUUID[:])
	copy(raw[56:72], locator.DeploymentUUID[:])
	putU32(raw[72:76], locator.NodeID)
	copy(raw[80:112], locator.ClusterGenesisJCSSHA256[:])
	copy(raw[112:144], locator.PrivacyGenesisJCSSHA256[:])
	copy(raw[144:176], locator.ClusterOfflineRootKeyID[:])
	copy(raw[176:208], locator.PrivacyOfflineRootKeyID[:])
	digest := sha256.New()
	digest.Write([]byte("tetra.trust-locator.v1\x00"))
	digest.Write(raw)
	copy(raw[224:256], digest.Sum(nil))
	return raw, nil
}

func DecodeLocator(raw []byte) (Locator, error) {
	if len(raw) != LocatorBytes || !bytes.Equal(raw[0:8], []byte("T4LOC001")) ||
		readU16(raw[8:10]) != 1 || readU16(raw[10:12]) != LocatorBytes ||
		readU32(raw[12:16]) != 0 || readU32(raw[76:80]) != 0 ||
		!allZero(raw[208:224]) {
		return Locator{}, errors.New("locator ABI mismatch")
	}
	copyForDigest := append([]byte(nil), raw...)
	for index := 224; index < 256; index++ {
		copyForDigest[index] = 0
	}
	digest := sha256.New()
	digest.Write([]byte("tetra.trust-locator.v1\x00"))
	digest.Write(copyForDigest)
	if !bytes.Equal(raw[224:256], digest.Sum(nil)) {
		return Locator{}, errors.New("locator digest mismatch")
	}
	var locator Locator
	locator.Generation = readU64(raw[16:24])
	copy(locator.ClusterUUID[:], raw[24:40])
	copy(locator.PrivacyDomainUUID[:], raw[40:56])
	copy(locator.DeploymentUUID[:], raw[56:72])
	locator.NodeID = readU32(raw[72:76])
	copy(locator.ClusterGenesisJCSSHA256[:], raw[80:112])
	copy(locator.PrivacyGenesisJCSSHA256[:], raw[112:144])
	copy(locator.ClusterOfflineRootKeyID[:], raw[144:176])
	copy(locator.PrivacyOfflineRootKeyID[:], raw[176:208])
	reencoded, err := EncodeLocator(locator)
	if err != nil || !bytes.Equal(reencoded, raw) {
		return Locator{}, errors.New("locator canonical encoding mismatch")
	}
	return locator, nil
}

func EncodeAnchorSlot(state AnchorState) ([]byte, error) {
	if (state.Kind != AnchorCluster && state.Kind != AnchorPrivacy) ||
		state.SlotIndex > 1 || state.StateGeneration == 0 || state.BootstrapEpoch == 0 {
		return nil, errors.New("anchor state identity mismatch")
	}
	raw := make([]byte, AnchorSlotBytes)
	copy(raw[0:8], []byte("T4ANCH01"))
	putU16(raw[8:10], 1)
	putU16(raw[10:12], AnchorSlotBytes)
	putU16(raw[12:14], uint16(state.Kind))
	putU16(raw[14:16], state.SlotIndex)
	putU64(raw[16:24], state.StateGeneration)
	putU64(raw[24:32], state.BootstrapEpoch)
	copy(raw[32:64], state.BootstrapJCSSHA256[:])
	copy(raw[64:96], state.BootstrapEnvelopeSHA256[:])
	copy(raw[96:128], state.PreviousJCSSHA256[:])
	copy(raw[128:160], state.DomainBindingSHA256[:])
	digest := sha256.New()
	digest.Write([]byte("tetra.trust-anchor-state-slot.v1\x00"))
	digest.Write(raw)
	copy(raw[2016:2048], digest.Sum(nil))
	return raw, nil
}

func decodeAnchorSlot(raw []byte, expected AnchorKind, expectedIndex uint16) (AnchorState, error) {
	if len(raw) != AnchorSlotBytes || !bytes.Equal(raw[0:8], []byte("T4ANCH01")) ||
		readU16(raw[8:10]) != 1 || readU16(raw[10:12]) != AnchorSlotBytes ||
		AnchorKind(readU16(raw[12:14])) != expected ||
		readU16(raw[14:16]) != expectedIndex || readU32(raw[160:164]) != 0 ||
		!allZero(raw[164:2016]) {
		return AnchorState{}, errors.New("anchor slot ABI mismatch")
	}
	copyForDigest := append([]byte(nil), raw...)
	for index := 2016; index < 2048; index++ {
		copyForDigest[index] = 0
	}
	digest := sha256.New()
	digest.Write([]byte("tetra.trust-anchor-state-slot.v1\x00"))
	digest.Write(copyForDigest)
	if !bytes.Equal(raw[2016:2048], digest.Sum(nil)) {
		return AnchorState{}, errors.New("anchor slot digest mismatch")
	}
	state := AnchorState{
		Kind: expected, SlotIndex: expectedIndex,
		StateGeneration: readU64(raw[16:24]),
		BootstrapEpoch:  readU64(raw[24:32]),
	}
	copy(state.BootstrapJCSSHA256[:], raw[32:64])
	copy(state.BootstrapEnvelopeSHA256[:], raw[64:96])
	copy(state.PreviousJCSSHA256[:], raw[96:128])
	copy(state.DomainBindingSHA256[:], raw[128:160])
	if state.StateGeneration == 0 || state.BootstrapEpoch == 0 {
		return AnchorState{}, errors.New("anchor slot generation is zero")
	}
	return state, nil
}

func SelectAnchorState(raw []byte, kind AnchorKind) (AnchorState, error) {
	if len(raw) != AnchorFileBytes || (kind != AnchorCluster && kind != AnchorPrivacy) {
		return AnchorState{}, errors.New("anchor state file ABI mismatch")
	}
	first, firstErr := decodeAnchorSlot(raw[:AnchorSlotBytes], kind, 0)
	second, secondErr := decodeAnchorSlot(raw[AnchorSlotBytes:], kind, 1)
	if firstErr != nil && secondErr != nil {
		return AnchorState{}, errors.New("anchor state is unprovisioned")
	}
	if firstErr == nil && secondErr == nil {
		if first.StateGeneration == second.StateGeneration {
			return AnchorState{}, errors.New("equal-generation anchor equivocation")
		}
		if second.StateGeneration > first.StateGeneration {
			return second, nil
		}
		return first, nil
	}
	if firstErr == nil {
		return first, nil
	}
	return second, nil
}

type CrashPoint uint8

const (
	CrashBeforeStateWrite CrashPoint = iota
	CrashAfterStateWrite
	CrashAfterStateSync
	CrashAfterBootstrapRename
	CrashAfterDirectorySync
)

type RecoveryClassification string

const (
	RecoveryOldValid             RecoveryClassification = "OLD_VALID"
	RecoveryStateAheadFailClosed RecoveryClassification = "STATE_AHEAD_FAIL_CLOSED"
	RecoveryNewValid             RecoveryClassification = "NEW_VALID"
)

func SimulateProvisionTransaction(point CrashPoint) (RecoveryClassification, error) {
	switch point {
	case CrashBeforeStateWrite, CrashAfterStateWrite:
		return RecoveryOldValid, nil
	case CrashAfterStateSync:
		return RecoveryStateAheadFailClosed, nil
	case CrashAfterBootstrapRename, CrashAfterDirectorySync:
		return RecoveryNewValid, nil
	default:
		return "", fmt.Errorf("unknown crash point %d", point)
	}
}

type openHow struct {
	Flags   uint64
	Mode    uint64
	Resolve uint64
}

func OpenOrCreateSystemTrustDirectory() (int, error) {
	rootFD, err := syscall.Open("/", linuxOPath|syscall.O_DIRECTORY|syscall.O_CLOEXEC, 0)
	if err != nil {
		return -1, err
	}
	current := rootFD
	owned := []int{rootFD}
	closeOwned := func() {
		for _, fd := range owned {
			syscall.Close(fd)
		}
	}
	for _, component := range []string{"etc", "tetra", "v1", "trust"} {
		next, openErr := openat2(current, component, linuxOPath|syscall.O_DIRECTORY|syscall.O_CLOEXEC, 0)
		if errors.Is(openErr, syscall.ENOENT) && component != "etc" {
			if mkdirErr := syscall.Mkdirat(current, component, 0755); mkdirErr != nil &&
				!errors.Is(mkdirErr, syscall.EEXIST) {
				closeOwned()
				return -1, mkdirErr
			}
			next, openErr = openat2(current, component, linuxOPath|syscall.O_DIRECTORY|syscall.O_CLOEXEC, 0)
		}
		if openErr != nil {
			closeOwned()
			return -1, openErr
		}
		if err := validateRootOwnedDirectory(rootFD, next); err != nil {
			syscall.Close(next)
			closeOwned()
			return -1, err
		}
		owned = append(owned, next)
		current = next
	}
	for _, fd := range owned[:len(owned)-1] {
		syscall.Close(fd)
	}
	return current, nil
}

func OpenSystemTrustDirectory() (int, error) {
	rootFD, err := syscall.Open("/", linuxOPath|syscall.O_DIRECTORY|syscall.O_CLOEXEC, 0)
	if err != nil {
		return -1, err
	}
	trustFD, err := openat2(
		rootFD, "etc/tetra/v1/trust",
		linuxOPath|syscall.O_DIRECTORY|syscall.O_CLOEXEC, 0,
	)
	if err == nil {
		err = validateRootOwnedDirectory(rootFD, trustFD)
	}
	syscall.Close(rootFD)
	if err != nil {
		if trustFD >= 0 {
			syscall.Close(trustFD)
		}
		return -1, err
	}
	return trustFD, nil
}

func OpenOrCreateTrustDomainDirectory(trustFD int, kind string, uuid string) (int, error) {
	if kind != "cluster" && kind != "privacy" {
		return -1, errors.New("unknown trust domain kind")
	}
	if _, err := ParseCanonicalUUIDv4(uuid); err != nil {
		return -1, err
	}
	current := trustFD
	owned := []int{}
	for _, component := range []string{kind, uuid} {
		next, err := openat2(current, component, linuxOPath|syscall.O_DIRECTORY|syscall.O_CLOEXEC, 0)
		if errors.Is(err, syscall.ENOENT) {
			if mkdirErr := syscall.Mkdirat(current, component, 0755); mkdirErr != nil &&
				!errors.Is(mkdirErr, syscall.EEXIST) {
				for _, fd := range owned {
					syscall.Close(fd)
				}
				return -1, mkdirErr
			}
			next, err = openat2(current, component, linuxOPath|syscall.O_DIRECTORY|syscall.O_CLOEXEC, 0)
		}
		if err != nil {
			for _, fd := range owned {
				syscall.Close(fd)
			}
			return -1, err
		}
		if err := validateRootOwnedDirectory(trustFD, next); err != nil {
			syscall.Close(next)
			for _, fd := range owned {
				syscall.Close(fd)
			}
			return -1, err
		}
		owned = append(owned, next)
		current = next
	}
	if len(owned) == 2 {
		syscall.Close(owned[0])
	}
	return current, nil
}

func OpenTrustDomainDirectory(trustFD int, kind string, uuid string) (int, error) {
	if kind != "cluster" && kind != "privacy" {
		return -1, errors.New("unknown trust domain kind")
	}
	if _, err := ParseCanonicalUUIDv4(uuid); err != nil {
		return -1, err
	}
	fd, err := openat2(
		trustFD, kind+"/"+uuid,
		linuxOPath|syscall.O_DIRECTORY|syscall.O_CLOEXEC, 0,
	)
	if err != nil {
		return -1, err
	}
	if err := validateRootOwnedDirectory(trustFD, fd); err != nil {
		syscall.Close(fd)
		return -1, err
	}
	return fd, nil
}

func ReadInstalledLocator(trustFD int) (Locator, [32]byte, error) {
	fd, err := openat2(trustFD, "node-locator.v1", syscall.O_RDONLY|syscall.O_CLOEXEC, 0)
	if err != nil {
		return Locator{}, [32]byte{}, err
	}
	defer syscall.Close(fd)
	raw := make([]byte, LocatorBytes)
	if err := readRootOwnedRegularFile(trustFD, fd, raw, 0444); err != nil {
		return Locator{}, [32]byte{}, err
	}
	locator, err := DecodeLocator(raw)
	if err != nil {
		return Locator{}, [32]byte{}, err
	}
	var digest [32]byte
	copy(digest[:], raw[224:256])
	return locator, digest, nil
}

func ReadInstalledDomain(domainFD int, kind AnchorKind) (AnchorState, []byte, error) {
	stateFD, err := openat2(domainFD, "anchor-state.v1", syscall.O_RDONLY|syscall.O_CLOEXEC, 0)
	if err != nil {
		return AnchorState{}, nil, err
	}
	stateRaw := make([]byte, AnchorFileBytes)
	readErr := readRootOwnedRegularFile(domainFD, stateFD, stateRaw, 0600)
	syscall.Close(stateFD)
	if readErr != nil {
		return AnchorState{}, nil, readErr
	}
	state, err := SelectAnchorState(stateRaw, kind)
	if err != nil {
		return AnchorState{}, nil, err
	}
	bootstrapFD, err := openat2(domainFD, "bootstrap.v1", syscall.O_RDONLY|syscall.O_CLOEXEC, 0)
	if err != nil {
		return AnchorState{}, nil, err
	}
	defer syscall.Close(bootstrapFD)
	var stat syscall.Stat_t
	if err := syscall.Fstat(bootstrapFD, &stat); err != nil {
		return AnchorState{}, nil, err
	}
	maximum := int64(ClusterBootstrapMaximumBytes + 136)
	if kind == AnchorPrivacy {
		maximum = PrivacyBootstrapMaximumBytes + 136
	}
	if stat.Size <= 0 || stat.Size > maximum {
		return AnchorState{}, nil, errors.New("installed bootstrap byte bound mismatch")
	}
	envelope := make([]byte, int(stat.Size))
	if err := readRootOwnedRegularFile(domainFD, bootstrapFD, envelope, 0444); err != nil {
		return AnchorState{}, nil, err
	}
	envelopeDigest := sha256.Sum256(envelope)
	if envelopeDigest != state.BootstrapEnvelopeSHA256 {
		return AnchorState{}, nil, errors.New("installed bootstrap is behind anchor state")
	}
	return state, envelope, nil
}

func InstallBootstrapTransaction(domainFD int, envelope []byte, next AnchorState) error {
	if err := validateRootOwnedDirectory(domainFD, domainFD); err != nil {
		return err
	}
	return installBootstrapTransaction(domainFD, envelope, next, true)
}

func InstallBootstrapTransactionForTest(domainFD int, envelope []byte, next AnchorState) error {
	return installBootstrapTransaction(domainFD, envelope, next, false)
}

func installBootstrapTransaction(domainFD int, envelope []byte, next AnchorState, requireRoot bool) error {
	maximum := ClusterBootstrapMaximumBytes + 136
	if next.Kind == AnchorPrivacy {
		maximum = PrivacyBootstrapMaximumBytes + 136
	}
	if len(envelope) == 0 || len(envelope) > maximum {
		return errors.New("bootstrap envelope byte bound exceeded")
	}
	if sha256.Sum256(envelope) != next.BootstrapEnvelopeSHA256 {
		return errors.New("bootstrap envelope digest differs from anchor state")
	}
	slot, err := EncodeAnchorSlot(next)
	if err != nil {
		return err
	}
	stageFD, createdStage, err := prepareStagedBootstrap(domainFD, envelope, requireRoot)
	if err != nil {
		return err
	}
	stagePresent := true
	defer func() {
		syscall.Close(stageFD)
		if stagePresent && createdStage {
			syscall.Unlinkat(domainFD, ".bootstrap.v1.stage")
		}
	}()
	stateFD, err := openat2(
		domainFD, "anchor-state.v1",
		syscall.O_RDWR|syscall.O_CREAT|syscall.O_CLOEXEC|syscall.O_NOFOLLOW,
		0600,
	)
	if err != nil {
		return err
	}
	defer syscall.Close(stateFD)
	var stateStat syscall.Stat_t
	if err := syscall.Fstat(stateFD, &stateStat); err != nil {
		return err
	}
	if stateStat.Mode&syscall.S_IFMT != syscall.S_IFREG || stateStat.Nlink != 1 {
		return errors.New("anchor state is not a single-link regular file")
	}
	if requireRoot {
		var directoryStat syscall.Stat_t
		if err := syscall.Fstat(domainFD, &directoryStat); err != nil {
			return err
		}
		if stateStat.Uid != 0 || stateStat.Gid != 0 ||
			uint32(stateStat.Mode)&0777 != 0600 || stateStat.Dev != directoryStat.Dev {
			return errors.New("anchor state ownership, mode, or device mismatch")
		}
	}
	if stateStat.Size == 0 {
		if err := syscall.Ftruncate(stateFD, AnchorFileBytes); err != nil {
			return err
		}
	} else if stateStat.Size != AnchorFileBytes {
		return errors.New("anchor state file has wrong size")
	}
	stateRaw := make([]byte, AnchorFileBytes)
	if err := preadExact(stateFD, stateRaw, 0); err != nil {
		return err
	}
	current, selectErr := SelectAnchorState(stateRaw, next.Kind)
	stateAlreadyAhead := false
	if selectErr != nil {
		if next.StateGeneration != 1 || next.BootstrapEpoch != 1 ||
			next.SlotIndex != 0 || next.PreviousJCSSHA256 != ([32]byte{}) {
			return errors.New("initial anchor state must be epoch/generation one in slot zero")
		}
	} else {
		if current == next {
			stateAlreadyAhead = true
		} else if current.StateGeneration == ^uint64(0) ||
			next.StateGeneration != current.StateGeneration+1 ||
			next.BootstrapEpoch != current.BootstrapEpoch+1 ||
			next.SlotIndex == current.SlotIndex ||
			next.PreviousJCSSHA256 != current.BootstrapJCSSHA256 ||
			next.DomainBindingSHA256 != current.DomainBindingSHA256 {
			return errors.New("anchor state rotation transition mismatch")
		}
	}
	if err := syscall.Fchmod(stateFD, 0600); err != nil {
		return err
	}
	if !stateAlreadyAhead {
		if err := pwriteAll(stateFD, slot, int64(next.SlotIndex)*AnchorSlotBytes); err != nil {
			return err
		}
		if err := syscall.Fdatasync(stateFD); err != nil {
			return err
		}
	}
	if existingFD, openErr := openat2(
		domainFD, "bootstrap.v1", syscall.O_RDONLY|syscall.O_CLOEXEC, 0,
	); openErr == nil {
		var existingStat syscall.Stat_t
		if err := syscall.Fstat(existingFD, &existingStat); err != nil {
			syscall.Close(existingFD)
			return err
		}
		syscall.Close(existingFD)
		var directoryStat syscall.Stat_t
		if err := syscall.Fstat(domainFD, &directoryStat); err != nil {
			return err
		}
		if existingStat.Mode&syscall.S_IFMT != syscall.S_IFREG ||
			existingStat.Nlink != 1 || existingStat.Dev != directoryStat.Dev ||
			uint32(existingStat.Mode)&0777 != 0444 ||
			(requireRoot && (existingStat.Uid != 0 || existingStat.Gid != 0)) {
			return errors.New("installed bootstrap ownership, mode, type, or device mismatch")
		}
	} else if !errors.Is(openErr, syscall.ENOENT) {
		return openErr
	}
	if err := syscall.Renameat(domainFD, ".bootstrap.v1.stage", domainFD, "bootstrap.v1"); err != nil {
		return err
	}
	stagePresent = false
	if err := syscall.Fsync(domainFD); err != nil {
		return err
	}
	return nil
}

func prepareStagedBootstrap(domainFD int, envelope []byte, requireRoot bool) (int, bool, error) {
	fd, err := openat2(
		domainFD, ".bootstrap.v1.stage",
		syscall.O_WRONLY|syscall.O_CREAT|syscall.O_EXCL|syscall.O_CLOEXEC|syscall.O_NOFOLLOW,
		0600,
	)
	if err == nil {
		if err := writeAll(fd, envelope); err != nil {
			syscall.Close(fd)
			syscall.Unlinkat(domainFD, ".bootstrap.v1.stage")
			return -1, true, err
		}
		if err := syscall.Fchmod(fd, 0444); err != nil {
			syscall.Close(fd)
			syscall.Unlinkat(domainFD, ".bootstrap.v1.stage")
			return -1, true, err
		}
		if err := syscall.Fsync(fd); err != nil {
			syscall.Close(fd)
			syscall.Unlinkat(domainFD, ".bootstrap.v1.stage")
			return -1, true, err
		}
		return fd, true, nil
	}
	if !errors.Is(err, syscall.EEXIST) {
		return -1, false, fmt.Errorf("create staged bootstrap: %w", err)
	}
	fd, err = openat2(
		domainFD, ".bootstrap.v1.stage",
		syscall.O_RDONLY|syscall.O_CLOEXEC|syscall.O_NOFOLLOW, 0,
	)
	if err != nil {
		return -1, false, err
	}
	var stat syscall.Stat_t
	if err := syscall.Fstat(fd, &stat); err != nil {
		syscall.Close(fd)
		return -1, false, err
	}
	var directoryStat syscall.Stat_t
	if err := syscall.Fstat(domainFD, &directoryStat); err != nil {
		syscall.Close(fd)
		return -1, false, err
	}
	if stat.Mode&syscall.S_IFMT != syscall.S_IFREG || stat.Nlink != 1 ||
		stat.Dev != directoryStat.Dev || uint32(stat.Mode)&0777 != 0444 ||
		stat.Size != int64(len(envelope)) ||
		(requireRoot && (stat.Uid != 0 || stat.Gid != 0)) {
		syscall.Close(fd)
		return -1, false, errors.New("staged bootstrap recovery file profile mismatch")
	}
	raw := make([]byte, len(envelope))
	if err := preadExact(fd, raw, 0); err != nil || !bytes.Equal(raw, envelope) {
		syscall.Close(fd)
		return -1, false, errors.New("staged bootstrap recovery bytes mismatch")
	}
	return fd, false, nil
}

func InstallLocatorOnce(trustFD int, locator Locator) ([32]byte, error) {
	if err := validateRootOwnedDirectory(trustFD, trustFD); err != nil {
		return [32]byte{}, err
	}
	raw, err := EncodeLocator(locator)
	if err != nil {
		return [32]byte{}, err
	}
	fd, err := openat2(
		trustFD, ".node-locator.v1.stage",
		syscall.O_WRONLY|syscall.O_CREAT|syscall.O_EXCL|syscall.O_CLOEXEC|syscall.O_NOFOLLOW,
		0600,
	)
	if err != nil {
		return [32]byte{}, err
	}
	stagePresent := true
	defer func() {
		syscall.Close(fd)
		if stagePresent {
			syscall.Unlinkat(trustFD, ".node-locator.v1.stage")
		}
	}()
	if err := writeAll(fd, raw); err != nil {
		return [32]byte{}, err
	}
	if err := syscall.Fchmod(fd, 0444); err != nil {
		return [32]byte{}, err
	}
	if err := syscall.Fsync(fd); err != nil {
		return [32]byte{}, err
	}
	if existingFD, err := openat2(trustFD, "node-locator.v1", syscall.O_RDONLY|syscall.O_CLOEXEC, 0); err == nil {
		syscall.Close(existingFD)
		return [32]byte{}, errors.New("trust locator already exists")
	} else if !errors.Is(err, syscall.ENOENT) {
		return [32]byte{}, err
	}
	if err := syscall.Renameat(trustFD, ".node-locator.v1.stage", trustFD, "node-locator.v1"); err != nil {
		return [32]byte{}, err
	}
	stagePresent = false
	if err := syscall.Fsync(trustFD); err != nil {
		return [32]byte{}, err
	}
	var result [32]byte
	copy(result[:], raw[224:256])
	return result, nil
}

func openat2(directoryFD int, path string, flags int, mode uint32) (int, error) {
	pathPointer, err := syscall.BytePtrFromString(path)
	if err != nil {
		return -1, err
	}
	how := openHow{Flags: uint64(flags), Mode: uint64(mode), Resolve: requiredResolveMask}
	fd, _, errno := syscall.Syscall6(
		linuxOpenat2,
		uintptr(directoryFD),
		uintptr(unsafe.Pointer(pathPointer)),
		uintptr(unsafe.Pointer(&how)),
		unsafe.Sizeof(how),
		0,
		0,
	)
	if errno != 0 {
		return -1, errno
	}
	return int(fd), nil
}

func validateRootOwnedDirectory(rootFD, directoryFD int) error {
	var root, directory syscall.Stat_t
	if err := syscall.Fstat(rootFD, &root); err != nil {
		return err
	}
	if err := syscall.Fstat(directoryFD, &directory); err != nil {
		return err
	}
	if directory.Mode&syscall.S_IFMT != syscall.S_IFDIR ||
		directory.Uid != 0 || directory.Gid != 0 ||
		directory.Mode&0022 != 0 || directory.Dev != root.Dev {
		return errors.New("trust path ownership, mode, or device mismatch")
	}
	return nil
}

func readRootOwnedRegularFile(directoryFD, fd int, output []byte, expectedMode uint32) error {
	var directory, file syscall.Stat_t
	if err := syscall.Fstat(directoryFD, &directory); err != nil {
		return err
	}
	if err := syscall.Fstat(fd, &file); err != nil {
		return err
	}
	if file.Mode&syscall.S_IFMT != syscall.S_IFREG || file.Uid != 0 || file.Gid != 0 ||
		file.Nlink != 1 || file.Dev != directory.Dev ||
		uint32(file.Mode)&0777 != expectedMode || file.Size != int64(len(output)) {
		return errors.New("trust file ownership, mode, type, device, or size mismatch")
	}
	return preadExact(fd, output, 0)
}

func writeAll(fd int, value []byte) error {
	for len(value) > 0 {
		written, err := syscall.Write(fd, value)
		if err != nil {
			return err
		}
		if written == 0 {
			return errors.New("zero-byte write")
		}
		value = value[written:]
	}
	return nil
}

func pwriteAll(fd int, value []byte, offset int64) error {
	for len(value) > 0 {
		written, err := syscall.Pwrite(fd, value, offset)
		if err != nil {
			return err
		}
		if written == 0 {
			return errors.New("zero-byte pwrite")
		}
		offset += int64(written)
		value = value[written:]
	}
	return nil
}

func preadExact(fd int, value []byte, offset int64) error {
	for len(value) > 0 {
		read, err := syscall.Pread(fd, value, offset)
		if err != nil {
			return err
		}
		if read == 0 {
			return errors.New("unexpected end of file")
		}
		offset += int64(read)
		value = value[read:]
	}
	return nil
}

func allZero(raw []byte) bool {
	for _, current := range raw {
		if current != 0 {
			return false
		}
	}
	return true
}
