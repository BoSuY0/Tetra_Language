package controlseal

import (
	"bytes"
	"encoding/binary"
)

const (
	ControlSealBootstrapResourceReceiptBytesV1 = 1536
	ControlSealBootstrapObjectExtensionBytesV1 = 80
	ControlSealBootstrapRawObjectCountV1       = 8
)

const (
	ControlSealObjectClassMemfdV1 = uint32(iota + 1)
	ControlSealObjectClassImmutableFileV1
	ControlSealObjectClassBoundProcDirectoryV1
	ControlSealObjectClassUnixSeqpacketEndpointV1
)

// ControlSealBootstrapObjectExtensionV1 is the exact fixed 80-byte class
// input used to derive one bootstrap descriptor identity.
type ControlSealBootstrapObjectExtensionV1 struct {
	Ordinal         uint32
	Class           uint32
	ClassFlags      uint32
	ReservedZero    uint32
	PrimarySHA256   [32]byte
	SecondarySHA256 [32]byte
}

func (extension ControlSealBootstrapObjectExtensionV1) marshalUnchecked() []byte {
	wire := make([]byte, ControlSealBootstrapObjectExtensionBytesV1)
	binary.LittleEndian.PutUint32(wire[0:4], extension.Ordinal)
	binary.LittleEndian.PutUint32(wire[4:8], extension.Class)
	binary.LittleEndian.PutUint32(wire[8:12], extension.ClassFlags)
	binary.LittleEndian.PutUint32(wire[12:16], extension.ReservedZero)
	putControlSealDigestV3(wire, 16, extension.PrimarySHA256)
	putControlSealDigestV3(wire, 48, extension.SecondarySHA256)
	return wire
}

func parseControlSealBootstrapObjectExtensionV1(
	wire []byte,
) ControlSealBootstrapObjectExtensionV1 {
	return ControlSealBootstrapObjectExtensionV1{
		Ordinal:         binary.LittleEndian.Uint32(wire[0:4]),
		Class:           binary.LittleEndian.Uint32(wire[4:8]),
		ClassFlags:      binary.LittleEndian.Uint32(wire[8:12]),
		ReservedZero:    binary.LittleEndian.Uint32(wire[12:16]),
		PrimarySHA256:   controlSealDigestAtV3(wire, 16),
		SecondarySHA256: controlSealDigestAtV3(wire, 48),
	}
}

// CanonicalControlSealBootstrapObjectExtensionsV1 returns the only permitted
// C11 class input for each of the nine descriptor rows.
func CanonicalControlSealBootstrapObjectExtensionsV1(
	procBindingSHA256 [32]byte,
	channelPairSHA256 [32]byte,
	candidateELFSHA256 [32]byte,
	rtmLinkEvidenceSHA256 [32]byte,
	captureContractSHA256 [32]byte,
) [ControlSealDescriptorRowCountV1]ControlSealBootstrapObjectExtensionV1 {
	return [ControlSealDescriptorRowCountV1]ControlSealBootstrapObjectExtensionV1{
		{Ordinal: 0, Class: ControlSealObjectClassMemfdV1},
		{
			Ordinal:       1,
			Class:         ControlSealObjectClassBoundProcDirectoryV1,
			PrimarySHA256: procBindingSHA256,
		},
		{
			Ordinal:       2,
			Class:         ControlSealObjectClassUnixSeqpacketEndpointV1,
			PrimarySHA256: channelPairSHA256,
		},
		{Ordinal: 3, Class: ControlSealObjectClassMemfdV1},
		{
			Ordinal:       4,
			Class:         ControlSealObjectClassImmutableFileV1,
			PrimarySHA256: candidateELFSHA256,
		},
		{
			Ordinal:         5,
			Class:           ControlSealObjectClassImmutableFileV1,
			PrimarySHA256:   rtmLinkEvidenceSHA256,
			SecondarySHA256: captureContractSHA256,
		},
		{Ordinal: 6, Class: ControlSealObjectClassMemfdV1},
		{Ordinal: 7, Class: ControlSealObjectClassMemfdV1},
		{
			Ordinal:       8,
			Class:         ControlSealObjectClassUnixSeqpacketEndpointV1,
			PrimarySHA256: channelPairSHA256,
		},
	}
}

func validateControlSealBootstrapObjectExtensionV1(
	extension ControlSealBootstrapObjectExtensionV1,
) error {
	if extension.Ordinal >= ControlSealDescriptorRowCountV1 ||
		extension.Class < ControlSealObjectClassMemfdV1 ||
		extension.Class > ControlSealObjectClassUnixSeqpacketEndpointV1 ||
		extension.ClassFlags != 0 || extension.ReservedZero != 0 {
		return failure("CSE3002", "bootstrap object extension scalar mismatch")
	}
	return nil
}

// ControlSealBootstrapObjectIdentityDigestV1 derives one descriptor identity
// from the exact row with its identity slot cleared and its fixed C11 class
// extension.
func ControlSealBootstrapObjectIdentityDigestV1(
	attemptBindingSHA256 [32]byte,
	executionGenerationID [32]byte,
	row ControlSealBootstrapDescriptorRowV1,
	extension ControlSealBootstrapObjectExtensionV1,
) ([32]byte, error) {
	if err := requireControlSealDigestsV3(
		"CSE3002", attemptBindingSHA256, executionGenerationID,
	); err != nil {
		return [32]byte{}, err
	}
	if err := validateControlSealBootstrapObjectExtensionV1(extension); err != nil {
		return [32]byte{}, err
	}
	if extension.Ordinal != row.Ordinal {
		return [32]byte{}, failure(
			"CSE3002", "bootstrap object extension ordinal differs from row",
		)
	}
	row.ObjectIdentitySHA256 = [32]byte{}
	rowWire := row.marshalUnchecked()
	var classRaw [4]byte
	var flagsRaw [4]byte
	binary.LittleEndian.PutUint32(classRaw[:], extension.Class)
	binary.LittleEndian.PutUint32(flagsRaw[:], extension.ClassFlags)
	return controlSealDigestV3(
		"tetra.control-seal.bootstrap-object-identity.v1\x00",
		attemptBindingSHA256[:],
		executionGenerationID[:],
		rowWire,
		classRaw[:],
		flagsRaw[:],
		extension.PrimarySHA256[:],
		extension.SecondarySHA256[:],
	), nil
}

// ControlSealBootstrapResourceReceiptV1 preserves every C11 input that an
// independent L7 validator needs to replay the exact bootstrap envelope.
type ControlSealBootstrapResourceReceiptV1 struct {
	AttemptBindingSHA256                [32]byte
	ExecutionGenerationID               [32]byte
	CaptureReadyAcceptedSHA256          [32]byte
	BootstrapEnvelopeSHA256             [32]byte
	DescriptorTableSHA256               [32]byte
	ProcBindingSHA256                   [32]byte
	ProcTransferChannelPairSHA256       [32]byte
	ControllerIdentitySHA256            [32]byte
	CandidateIdentitySHA256             [32]byte
	ReadyAcceptedSentMonotonicNS        uint64
	ResourceCreationStartedMonotonicNS  uint64
	EnvelopeFrozenMonotonicNS           uint64
	PreReadySensitiveObjectCount        uint32
	PreReadySensitiveRightCount         uint32
	ControllerPID                       uint32
	ControllerTID                       uint32
	CandidateTGID                       uint32
	ReservedZero                        uint32
	CandidateStarttime                  uint64
	ProcFSMagic                         uint64
	ProcMountNamespaceDev               uint64
	ProcMountNamespaceIno               uint64
	ProcDirectoryStDev                  uint64
	ProcDirectoryStIno                  uint64
	ProcDirectoryStMode                 uint32
	ProcDirectoryStUID                  uint32
	ProcDirectoryStGID                  uint32
	ProcDirectoryStNlink                uint32
	CandidateSocketCookie               uint64
	WorkerSocketCookie                  uint64
	CandidateSocketStDev                uint64
	CandidateSocketStIno                uint64
	WorkerSocketStDev                   uint64
	WorkerSocketStIno                   uint64
	SocketDomain                        uint32
	SocketType                          uint32
	SocketProtocol                      uint32
	CandidatePasscred                   uint32
	WorkerPasscred                      uint32
	ClassFlags                          uint32
	OrderedRawObjectCreationMonotonicNS [ControlSealBootstrapRawObjectCountV1]uint64
	ObjectExtensions                    [ControlSealDescriptorRowCountV1]ControlSealBootstrapObjectExtensionV1
}

func (record ControlSealBootstrapResourceReceiptV1) validateScalars() error {
	if err := requireControlSealDigestsV3(
		"CSE3002",
		record.AttemptBindingSHA256,
		record.ExecutionGenerationID,
		record.CaptureReadyAcceptedSHA256,
		record.BootstrapEnvelopeSHA256,
		record.DescriptorTableSHA256,
		record.ProcBindingSHA256,
		record.ProcTransferChannelPairSHA256,
		record.ControllerIdentitySHA256,
		record.CandidateIdentitySHA256,
	); err != nil {
		return err
	}
	if record.ReadyAcceptedSentMonotonicNS == 0 ||
		record.ResourceCreationStartedMonotonicNS <= record.ReadyAcceptedSentMonotonicNS ||
		record.EnvelopeFrozenMonotonicNS == 0 ||
		record.PreReadySensitiveObjectCount != 0 ||
		record.PreReadySensitiveRightCount != 0 || record.ReservedZero != 0 ||
		record.ControllerPID == 0 || record.ControllerTID == 0 ||
		record.CandidateTGID == 0 || record.CandidateStarttime == 0 ||
		record.ProcFSMagic != 0x9fa0 || record.ProcMountNamespaceDev == 0 ||
		record.ProcMountNamespaceIno == 0 || record.ProcDirectoryStDev == 0 ||
		record.ProcDirectoryStIno == 0 ||
		record.ProcDirectoryStMode&0o170000 != 0o040000 ||
		record.ProcDirectoryStNlink == 0 ||
		record.CandidateSocketCookie == 0 || record.WorkerSocketCookie == 0 ||
		record.CandidateSocketCookie == record.WorkerSocketCookie ||
		record.CandidateSocketStDev == 0 || record.CandidateSocketStIno == 0 ||
		record.WorkerSocketStDev == 0 || record.WorkerSocketStIno == 0 ||
		record.SocketDomain != 1 || record.SocketType != 5 ||
		record.SocketProtocol != 0 || record.CandidatePasscred != 1 ||
		record.WorkerPasscred != 1 || record.ClassFlags != 0 {
		return failure("CSE3002", "bootstrap resource receipt scalar mismatch")
	}
	creation := record.OrderedRawObjectCreationMonotonicNS
	if creation[0] < record.ResourceCreationStartedMonotonicNS ||
		creation[2] != creation[3] || creation[len(creation)-1] > record.EnvelopeFrozenMonotonicNS {
		return failure("CSE3002", "bootstrap resource creation boundary mismatch")
	}
	for index := 1; index < len(creation); index++ {
		if creation[index] < creation[index-1] {
			return failure("CSE3002", "bootstrap resource creation order drifted")
		}
	}
	for index, extension := range record.ObjectExtensions {
		if extension.Ordinal != uint32(index) {
			return failure("CSE3002", "bootstrap object extension order drifted")
		}
		if err := validateControlSealBootstrapObjectExtensionV1(extension); err != nil {
			return err
		}
	}
	zero := [32]byte{}
	wantClasses := [...]uint32{1, 3, 4, 1, 2, 2, 1, 1, 4}
	for index, extension := range record.ObjectExtensions {
		if extension.Class != wantClasses[index] {
			return failure("CSE3002", "bootstrap object extension class drifted")
		}
		switch index {
		case 0, 3, 6, 7:
			if extension.PrimarySHA256 != zero || extension.SecondarySHA256 != zero {
				return failure("CSE3002", "memfd extension is not zero")
			}
		case 1:
			if extension.PrimarySHA256 != record.ProcBindingSHA256 ||
				extension.SecondarySHA256 != zero {
				return failure("CSE3002", "proc extension drifted")
			}
		case 2, 8:
			if extension.PrimarySHA256 != record.ProcTransferChannelPairSHA256 ||
				extension.SecondarySHA256 != zero {
				return failure("CSE3002", "channel extension drifted")
			}
		case 4:
			if digestIsZero(extension.PrimarySHA256) || extension.SecondarySHA256 != zero {
				return failure("CSE3002", "candidate ELF extension drifted")
			}
		case 5:
			if digestIsZero(extension.PrimarySHA256) || digestIsZero(extension.SecondarySHA256) {
				return failure("CSE3002", "link-evidence extension drifted")
			}
		}
	}
	return nil
}

// BoundProcDirectoryDigestV1 recomputes the exact C11 row-1 binding.
func (record ControlSealBootstrapResourceReceiptV1) BoundProcDirectoryDigestV1(
	row ControlSealBootstrapDescriptorRowV1,
) ([32]byte, error) {
	if digestIsZero(record.AttemptBindingSHA256) ||
		digestIsZero(record.ExecutionGenerationID) ||
		digestIsZero(record.CandidateIdentitySHA256) ||
		record.CandidateTGID == 0 || record.CandidateStarttime == 0 ||
		record.ProcFSMagic != 0x9fa0 || record.ProcMountNamespaceDev == 0 ||
		record.ProcMountNamespaceIno == 0 || row.Ordinal != 1 ||
		row.StDev != record.ProcDirectoryStDev || row.StIno != record.ProcDirectoryStIno ||
		row.StMode != record.ProcDirectoryStMode || row.StUID != record.ProcDirectoryStUID ||
		row.StGID != record.ProcDirectoryStGID || row.StNlink != record.ProcDirectoryStNlink {
		return [32]byte{}, failure("CSE3002", "bound proc-directory inputs drifted")
	}
	row.ObjectIdentitySHA256 = [32]byte{}
	var tgidRaw [4]byte
	var starttimeRaw [8]byte
	var procMagicRaw [8]byte
	var namespaceDevRaw [8]byte
	var namespaceInoRaw [8]byte
	binary.LittleEndian.PutUint32(tgidRaw[:], record.CandidateTGID)
	binary.LittleEndian.PutUint64(starttimeRaw[:], record.CandidateStarttime)
	binary.LittleEndian.PutUint64(procMagicRaw[:], record.ProcFSMagic)
	binary.LittleEndian.PutUint64(namespaceDevRaw[:], record.ProcMountNamespaceDev)
	binary.LittleEndian.PutUint64(namespaceInoRaw[:], record.ProcMountNamespaceIno)
	return controlSealDigestV3(
		"tetra.control-seal.bound-proc-directory.v1\x00",
		record.AttemptBindingSHA256[:],
		record.ExecutionGenerationID[:],
		record.CandidateIdentitySHA256[:],
		tgidRaw[:],
		starttimeRaw[:],
		procMagicRaw[:],
		namespaceDevRaw[:],
		namespaceInoRaw[:],
		row.marshalUnchecked(),
	), nil
}

// ProcTransferChannelPairDigestV1 recomputes the exact C11 direct socketpair
// binding from kernel-observed endpoint facts.
func (record ControlSealBootstrapResourceReceiptV1) ProcTransferChannelPairDigestV1() ([32]byte, error) {
	if digestIsZero(record.AttemptBindingSHA256) ||
		digestIsZero(record.ExecutionGenerationID) ||
		record.CandidateSocketCookie == 0 || record.WorkerSocketCookie == 0 ||
		record.CandidateSocketCookie == record.WorkerSocketCookie ||
		record.CandidateSocketStDev == 0 || record.CandidateSocketStIno == 0 ||
		record.WorkerSocketStDev == 0 || record.WorkerSocketStIno == 0 ||
		record.SocketDomain != 1 || record.SocketType != 5 || record.SocketProtocol != 0 ||
		record.CandidatePasscred != 1 || record.WorkerPasscred != 1 ||
		record.ControllerPID == 0 || record.ControllerTID == 0 {
		return [32]byte{}, failure("CSE3002", "proc channel-pair inputs drifted")
	}
	var scalars [72]byte
	binary.LittleEndian.PutUint64(scalars[0:8], record.CandidateSocketCookie)
	binary.LittleEndian.PutUint64(scalars[8:16], record.WorkerSocketCookie)
	binary.LittleEndian.PutUint64(scalars[16:24], record.CandidateSocketStDev)
	binary.LittleEndian.PutUint64(scalars[24:32], record.CandidateSocketStIno)
	binary.LittleEndian.PutUint64(scalars[32:40], record.WorkerSocketStDev)
	binary.LittleEndian.PutUint64(scalars[40:48], record.WorkerSocketStIno)
	binary.LittleEndian.PutUint32(scalars[48:52], record.SocketDomain)
	binary.LittleEndian.PutUint32(scalars[52:56], record.SocketType)
	binary.LittleEndian.PutUint32(scalars[56:60], record.SocketProtocol)
	binary.LittleEndian.PutUint32(scalars[60:64], record.CandidatePasscred)
	binary.LittleEndian.PutUint32(scalars[64:68], record.WorkerPasscred)
	binary.LittleEndian.PutUint32(scalars[68:72], record.ControllerPID)
	var tidRaw [4]byte
	binary.LittleEndian.PutUint32(tidRaw[:], record.ControllerTID)
	return controlSealDigestV3(
		"tetra.control-seal.proc-channel-pair.v1\x00",
		record.AttemptBindingSHA256[:],
		record.ExecutionGenerationID[:],
		scalars[:],
		tidRaw[:],
	), nil
}

func (record ControlSealBootstrapResourceReceiptV1) MarshalBinary() ([]byte, error) {
	if err := record.validateScalars(); err != nil {
		return nil, err
	}
	wire := make([]byte, ControlSealBootstrapResourceReceiptBytesV1)
	copy(wire[0:8], "T4CSRES1")
	binary.LittleEndian.PutUint32(wire[8:12], 1)
	binary.LittleEndian.PutUint32(wire[12:16], ControlSealBootstrapResourceReceiptBytesV1)
	binary.LittleEndian.PutUint32(wire[16:20], 63)
	binary.LittleEndian.PutUint32(wire[20:24], ControlSealDescriptorRowCountV1)
	binary.LittleEndian.PutUint32(wire[24:28], ControlSealBootstrapRawObjectCountV1)
	binary.LittleEndian.PutUint32(wire[28:32], ControlSealDescriptorRowCountV1)
	for _, item := range []struct {
		offset int
		value  [32]byte
	}{
		{32, record.AttemptBindingSHA256},
		{64, record.ExecutionGenerationID},
		{96, record.CaptureReadyAcceptedSHA256},
		{128, record.BootstrapEnvelopeSHA256},
		{160, record.DescriptorTableSHA256},
		{192, record.ProcBindingSHA256},
		{224, record.ProcTransferChannelPairSHA256},
		{256, record.ControllerIdentitySHA256},
		{288, record.CandidateIdentitySHA256},
	} {
		putControlSealDigestV3(wire, item.offset, item.value)
	}
	for _, item := range []struct {
		offset int
		value  uint64
	}{
		{320, record.ReadyAcceptedSentMonotonicNS},
		{328, record.ResourceCreationStartedMonotonicNS},
		{336, record.EnvelopeFrozenMonotonicNS},
		{368, record.CandidateStarttime},
		{376, record.ProcFSMagic},
		{384, record.ProcMountNamespaceDev},
		{392, record.ProcMountNamespaceIno},
		{400, record.ProcDirectoryStDev},
		{408, record.ProcDirectoryStIno},
		{432, record.CandidateSocketCookie},
		{440, record.WorkerSocketCookie},
		{448, record.CandidateSocketStDev},
		{456, record.CandidateSocketStIno},
		{464, record.WorkerSocketStDev},
		{472, record.WorkerSocketStIno},
	} {
		binary.LittleEndian.PutUint64(wire[item.offset:item.offset+8], item.value)
	}
	for _, item := range []struct {
		offset int
		value  uint32
	}{
		{344, record.PreReadySensitiveObjectCount},
		{348, record.PreReadySensitiveRightCount},
		{352, record.ControllerPID},
		{356, record.ControllerTID},
		{360, record.CandidateTGID},
		{364, record.ReservedZero},
		{416, record.ProcDirectoryStMode},
		{420, record.ProcDirectoryStUID},
		{424, record.ProcDirectoryStGID},
		{428, record.ProcDirectoryStNlink},
		{480, record.SocketDomain},
		{484, record.SocketType},
		{488, record.SocketProtocol},
		{492, record.CandidatePasscred},
		{496, record.WorkerPasscred},
		{500, record.ClassFlags},
	} {
		binary.LittleEndian.PutUint32(wire[item.offset:item.offset+4], item.value)
	}
	for index, value := range record.OrderedRawObjectCreationMonotonicNS {
		binary.LittleEndian.PutUint64(wire[504+index*8:512+index*8], value)
	}
	for index, extension := range record.ObjectExtensions {
		copy(
			wire[568+index*ControlSealBootstrapObjectExtensionBytesV1:568+(index+1)*ControlSealBootstrapObjectExtensionBytesV1],
			extension.marshalUnchecked(),
		)
	}
	return wire, nil
}

func ParseControlSealBootstrapResourceReceiptV1(
	wire []byte,
) (ControlSealBootstrapResourceReceiptV1, error) {
	if len(wire) != ControlSealBootstrapResourceReceiptBytesV1 ||
		string(wire[0:8]) != "T4CSRES1" ||
		binary.LittleEndian.Uint32(wire[8:12]) != 1 ||
		binary.LittleEndian.Uint32(wire[12:16]) != ControlSealBootstrapResourceReceiptBytesV1 ||
		binary.LittleEndian.Uint32(wire[16:20]) != 63 ||
		binary.LittleEndian.Uint32(wire[20:24]) != ControlSealDescriptorRowCountV1 ||
		binary.LittleEndian.Uint32(wire[24:28]) != ControlSealBootstrapRawObjectCountV1 ||
		binary.LittleEndian.Uint32(wire[28:32]) != ControlSealDescriptorRowCountV1 ||
		!allZero(wire[1288:1536]) {
		return ControlSealBootstrapResourceReceiptV1{}, failure(
			"CSE3002", "bootstrap resource receipt fixed bytes mismatch",
		)
	}
	record := ControlSealBootstrapResourceReceiptV1{
		AttemptBindingSHA256:               controlSealDigestAtV3(wire, 32),
		ExecutionGenerationID:              controlSealDigestAtV3(wire, 64),
		CaptureReadyAcceptedSHA256:         controlSealDigestAtV3(wire, 96),
		BootstrapEnvelopeSHA256:            controlSealDigestAtV3(wire, 128),
		DescriptorTableSHA256:              controlSealDigestAtV3(wire, 160),
		ProcBindingSHA256:                  controlSealDigestAtV3(wire, 192),
		ProcTransferChannelPairSHA256:      controlSealDigestAtV3(wire, 224),
		ControllerIdentitySHA256:           controlSealDigestAtV3(wire, 256),
		CandidateIdentitySHA256:            controlSealDigestAtV3(wire, 288),
		ReadyAcceptedSentMonotonicNS:       binary.LittleEndian.Uint64(wire[320:328]),
		ResourceCreationStartedMonotonicNS: binary.LittleEndian.Uint64(wire[328:336]),
		EnvelopeFrozenMonotonicNS:          binary.LittleEndian.Uint64(wire[336:344]),
		PreReadySensitiveObjectCount:       binary.LittleEndian.Uint32(wire[344:348]),
		PreReadySensitiveRightCount:        binary.LittleEndian.Uint32(wire[348:352]),
		ControllerPID:                      binary.LittleEndian.Uint32(wire[352:356]),
		ControllerTID:                      binary.LittleEndian.Uint32(wire[356:360]),
		CandidateTGID:                      binary.LittleEndian.Uint32(wire[360:364]),
		ReservedZero:                       binary.LittleEndian.Uint32(wire[364:368]),
		CandidateStarttime:                 binary.LittleEndian.Uint64(wire[368:376]),
		ProcFSMagic:                        binary.LittleEndian.Uint64(wire[376:384]),
		ProcMountNamespaceDev:              binary.LittleEndian.Uint64(wire[384:392]),
		ProcMountNamespaceIno:              binary.LittleEndian.Uint64(wire[392:400]),
		ProcDirectoryStDev:                 binary.LittleEndian.Uint64(wire[400:408]),
		ProcDirectoryStIno:                 binary.LittleEndian.Uint64(wire[408:416]),
		ProcDirectoryStMode:                binary.LittleEndian.Uint32(wire[416:420]),
		ProcDirectoryStUID:                 binary.LittleEndian.Uint32(wire[420:424]),
		ProcDirectoryStGID:                 binary.LittleEndian.Uint32(wire[424:428]),
		ProcDirectoryStNlink:               binary.LittleEndian.Uint32(wire[428:432]),
		CandidateSocketCookie:              binary.LittleEndian.Uint64(wire[432:440]),
		WorkerSocketCookie:                 binary.LittleEndian.Uint64(wire[440:448]),
		CandidateSocketStDev:               binary.LittleEndian.Uint64(wire[448:456]),
		CandidateSocketStIno:               binary.LittleEndian.Uint64(wire[456:464]),
		WorkerSocketStDev:                  binary.LittleEndian.Uint64(wire[464:472]),
		WorkerSocketStIno:                  binary.LittleEndian.Uint64(wire[472:480]),
		SocketDomain:                       binary.LittleEndian.Uint32(wire[480:484]),
		SocketType:                         binary.LittleEndian.Uint32(wire[484:488]),
		SocketProtocol:                     binary.LittleEndian.Uint32(wire[488:492]),
		CandidatePasscred:                  binary.LittleEndian.Uint32(wire[492:496]),
		WorkerPasscred:                     binary.LittleEndian.Uint32(wire[496:500]),
		ClassFlags:                         binary.LittleEndian.Uint32(wire[500:504]),
	}
	for index := range record.OrderedRawObjectCreationMonotonicNS {
		record.OrderedRawObjectCreationMonotonicNS[index] =
			binary.LittleEndian.Uint64(wire[504+index*8 : 512+index*8])
	}
	for index := range record.ObjectExtensions {
		record.ObjectExtensions[index] = parseControlSealBootstrapObjectExtensionV1(
			wire[568+index*ControlSealBootstrapObjectExtensionBytesV1 : 568+(index+1)*ControlSealBootstrapObjectExtensionBytesV1],
		)
	}
	canonical, err := record.MarshalBinary()
	if err != nil {
		return ControlSealBootstrapResourceReceiptV1{}, err
	}
	if !bytes.Equal(wire, canonical) {
		return ControlSealBootstrapResourceReceiptV1{}, failure(
			"CSE3002", "bootstrap resource receipt is not canonical",
		)
	}
	return record, nil
}

func (record ControlSealBootstrapResourceReceiptV1) DigestV1() ([32]byte, error) {
	wire, err := record.MarshalBinary()
	if err != nil {
		return [32]byte{}, err
	}
	return controlSealDigestV3(
		"tetra.control-seal.bootstrap-resource-receipt.v1\x00", wire,
	), nil
}

// ValidateControlSealBootstrapResourceClosureV1 independently replays the
// proc binding, channel pair, nine fixed extensions, all object identities,
// descriptor table, and unchanged 2,048-byte envelope.
func ValidateControlSealBootstrapResourceClosureV1(
	receipt ControlSealBootstrapResourceReceiptV1,
	envelope ControlSealBootstrapCapabilityEnvelopeV1,
	candidateELFSHA256 [32]byte,
	rtmLinkEvidenceSHA256 [32]byte,
) error {
	if err := receipt.validateScalars(); err != nil {
		return err
	}
	if err := envelope.validate(); err != nil {
		return err
	}
	if receipt.AttemptBindingSHA256 != envelope.AttemptBindingSHA256 ||
		receipt.ExecutionGenerationID != envelope.ExecutionGenerationID ||
		receipt.ControllerIdentitySHA256 != envelope.ControllerIdentitySHA256 ||
		receipt.CandidateIdentitySHA256 != envelope.CandidateIdentitySHA256 ||
		receipt.DescriptorTableSHA256 != envelope.DescriptorTableSHA256 ||
		receipt.ControllerPID != envelope.ControllerPID ||
		receipt.ControllerTID != envelope.ControllerTID ||
		receipt.ProcDirectoryStDev != envelope.Rows[1].StDev ||
		receipt.ProcDirectoryStIno != envelope.Rows[1].StIno ||
		receipt.ProcDirectoryStMode != envelope.Rows[1].StMode ||
		receipt.ProcDirectoryStUID != envelope.Rows[1].StUID ||
		receipt.ProcDirectoryStGID != envelope.Rows[1].StGID ||
		receipt.ProcDirectoryStNlink != envelope.Rows[1].StNlink ||
		receipt.CandidateSocketStDev != envelope.Rows[2].StDev ||
		receipt.CandidateSocketStIno != envelope.Rows[2].StIno ||
		receipt.WorkerSocketStDev != envelope.Rows[8].StDev ||
		receipt.WorkerSocketStIno != envelope.Rows[8].StIno {
		return failure("CSE3002", "bootstrap resource receipt differs from envelope")
	}
	procBinding, err := receipt.BoundProcDirectoryDigestV1(envelope.Rows[1])
	if err != nil || procBinding != receipt.ProcBindingSHA256 {
		return failure("CSE3002", "bound proc-directory digest mismatch")
	}
	channelPair, err := receipt.ProcTransferChannelPairDigestV1()
	if err != nil || channelPair != receipt.ProcTransferChannelPairSHA256 {
		return failure("CSE3002", "proc channel-pair digest mismatch")
	}
	wantExtensions := CanonicalControlSealBootstrapObjectExtensionsV1(
		procBinding,
		channelPair,
		candidateELFSHA256,
		rtmLinkEvidenceSHA256,
		envelope.CaptureContractSHA256,
	)
	if receipt.ObjectExtensions != wantExtensions {
		return failure("CSE3002", "bootstrap object extension closure mismatch")
	}
	for index, row := range envelope.Rows {
		identity, identityErr := ControlSealBootstrapObjectIdentityDigestV1(
			envelope.AttemptBindingSHA256,
			envelope.ExecutionGenerationID,
			row,
			receipt.ObjectExtensions[index],
		)
		if identityErr != nil || identity != row.ObjectIdentitySHA256 {
			return failure("CSE3002", "bootstrap object identity %d mismatch", index)
		}
	}
	if envelope.DescriptorTableDigestV1() != receipt.DescriptorTableSHA256 {
		return failure("CSE3002", "bootstrap descriptor table replay mismatch")
	}
	envelopeSHA256, err := envelope.DigestV1()
	if err != nil || envelopeSHA256 != receipt.BootstrapEnvelopeSHA256 {
		return failure("CSE3002", "bootstrap envelope replay mismatch")
	}
	return nil
}
