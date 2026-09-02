package runtimeobjecttrust

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"unicode/utf8"

	"tetra_language/compiler/internal/format/tobj"
)

const (
	ClosedTargetNamespaceLocalV1       uint32 = 1
	ClosedTargetNamespaceOtherRoleV1   uint32 = 2
	ClosedTargetNamespaceSynthesizedV1 uint32 = 3

	ClosedTargetUseCallV1 uint32 = 1
	ClosedTargetUseDataV1 uint32 = 4

	DeclarationMaxBytesV1 = 11866
)

const declarationDomainV1 = "tetra.runtime-object.trust-declaration.v1\n"

type RuntimeTrustDeclarationV1 struct {
	Role             RoleV1
	Profile          ProfileV1
	Target           TargetIDV1
	GeneratorVersion uint32
	RequirementBits  uint64
	ObjectTableImage []byte
	ClosedTargets    []ClosedTargetV1
}

func MarshalDeclarationV1(declaration RuntimeTrustDeclarationV1) ([]byte, error) {
	if err := ValidateDeclarationV1(declaration); err != nil {
		return nil, err
	}
	targetBytes, err := MarshalClosedTargetsV1(declaration.Role, declaration.ClosedTargets)
	if err != nil {
		return nil, err
	}
	raw := make(
		[]byte,
		0,
		len(declarationDomainV1)+28+len(declaration.ObjectTableImage)+4+len(targetBytes),
	)
	raw = append(raw, declarationDomainV1...)
	raw = binary.LittleEndian.AppendUint32(raw, uint32(declaration.Role))
	raw = binary.LittleEndian.AppendUint32(raw, uint32(declaration.Profile))
	raw = binary.LittleEndian.AppendUint32(raw, uint32(declaration.Target))
	raw = binary.LittleEndian.AppendUint32(raw, declaration.GeneratorVersion)
	raw = binary.LittleEndian.AppendUint64(raw, declaration.RequirementBits)
	raw = binary.LittleEndian.AppendUint32(raw, uint32(len(declaration.ObjectTableImage)))
	raw = append(raw, declaration.ObjectTableImage...)
	raw = binary.LittleEndian.AppendUint32(raw, uint32(len(declaration.ClosedTargets)))
	raw = append(raw, targetBytes...)
	if len(raw) > DeclarationMaxBytesV1 {
		return nil, declarationErrorV1("byte extent %d exceeds %d", len(raw), DeclarationMaxBytesV1)
	}
	return raw, nil
}

func ParseDeclarationV1(raw []byte) (RuntimeTrustDeclarationV1, error) {
	if len(raw) > DeclarationMaxBytesV1 || len(raw) < len(declarationDomainV1)+32 {
		return RuntimeTrustDeclarationV1{}, declarationErrorV1(
			"byte extent %d is out of range",
			len(raw),
		)
	}
	if !bytes.HasPrefix(raw, []byte(declarationDomainV1)) {
		return RuntimeTrustDeclarationV1{}, declarationErrorV1("domain mismatch")
	}
	offset := len(declarationDomainV1)
	read32 := func() (uint32, error) {
		if offset+4 > len(raw) {
			return 0, declarationErrorV1("truncated scalar")
		}
		value := binary.LittleEndian.Uint32(raw[offset : offset+4])
		offset += 4
		return value, nil
	}
	read64 := func() (uint64, error) {
		if offset+8 > len(raw) {
			return 0, declarationErrorV1("truncated scalar")
		}
		value := binary.LittleEndian.Uint64(raw[offset : offset+8])
		offset += 8
		return value, nil
	}
	role, err := read32()
	if err != nil {
		return RuntimeTrustDeclarationV1{}, err
	}
	profile, err := read32()
	if err != nil {
		return RuntimeTrustDeclarationV1{}, err
	}
	target, err := read32()
	if err != nil {
		return RuntimeTrustDeclarationV1{}, err
	}
	generator, err := read32()
	if err != nil {
		return RuntimeTrustDeclarationV1{}, err
	}
	requirements, err := read64()
	if err != nil {
		return RuntimeTrustDeclarationV1{}, err
	}
	tableBytes, err := read32()
	if err != nil {
		return RuntimeTrustDeclarationV1{}, err
	}
	if tableBytes < 16 || tableBytes > 2576 ||
		uint64(offset)+uint64(tableBytes)+4 > uint64(len(raw)) {
		return RuntimeTrustDeclarationV1{}, declarationErrorV1(
			"object table image extent is invalid",
		)
	}
	table := append([]byte(nil), raw[offset:offset+int(tableBytes)]...)
	offset += int(tableBytes)
	targetCount, err := read32()
	if err != nil {
		return RuntimeTrustDeclarationV1{}, err
	}
	if targetCount > 64 || uint64(offset)+uint64(targetCount)*144 != uint64(len(raw)) {
		return RuntimeTrustDeclarationV1{}, declarationErrorV1("closed-target extent is invalid")
	}
	targets := make([]ClosedTargetV1, targetCount)
	for index := range targets {
		row, rowErr := parseClosedTargetV1(raw[offset : offset+144])
		if rowErr != nil {
			return RuntimeTrustDeclarationV1{}, declarationErrorV1(
				"closed target %d: %v",
				index,
				rowErr,
			)
		}
		targets[index] = row
		offset += 144
	}
	declaration := RuntimeTrustDeclarationV1{
		Role:             RoleV1(role),
		Profile:          ProfileV1(profile),
		Target:           TargetIDV1(target),
		GeneratorVersion: generator,
		RequirementBits:  requirements,
		ObjectTableImage: table,
		ClosedTargets:    targets,
	}
	if err := ValidateDeclarationV1(declaration); err != nil {
		return RuntimeTrustDeclarationV1{}, err
	}
	return declaration, nil
}

func ValidateDeclarationV1(declaration RuntimeTrustDeclarationV1) error {
	if declaration.Target != TargetLinuxX64 {
		return declarationErrorV1("target %d is not the positive v1 target", declaration.Target)
	}
	if declaration.Role != RoleMemrtProvider && declaration.Role != RoleLifecycleCoordinator {
		return declarationErrorV1("role %d is invalid", declaration.Role)
	}
	if declaration.Profile != ProfileStandalone && declaration.Profile != ProfileKernelCombined {
		return declarationErrorV1("profile %d is invalid", declaration.Profile)
	}
	if declaration.GeneratorVersion == 0 {
		return declarationErrorV1("generator version is zero")
	}
	if declaration.RequirementBits&^uint64((1<<18)-1) != 0 {
		return declarationErrorV1("unknown requirement bits %#x", declaration.RequirementBits)
	}
	profile, err := tobj.ParseObjectContractTableBytesV1(
		TargetNameV1(declaration.Target),
		declaration.ObjectTableImage,
	)
	if err != nil {
		return declarationErrorV1("object table image: %v", err)
	}
	if uint64(profile.Requirements) != declaration.RequirementBits {
		return declarationErrorV1("requirement bits disagree with object table image")
	}
	if err := ValidateClosedTargetsV1(declaration.Role, declaration.ClosedTargets); err != nil {
		return err
	}
	return nil
}

func DeclarationDigestV1(declaration RuntimeTrustDeclarationV1) ([32]byte, error) {
	raw, err := MarshalDeclarationV1(declaration)
	if err != nil {
		return [32]byte{}, err
	}
	return sha256.Sum256(raw), nil
}

func ValidateClosedTargetsV1(role RoleV1, rows []ClosedTargetV1) error {
	if role != RoleMemrtProvider && role != RoleLifecycleCoordinator {
		return closedTargetErrorV1("role %d is invalid", role)
	}
	if len(rows) > 64 {
		return closedTargetErrorV1("target count %d exceeds 64", len(rows))
	}
	for index, row := range rows {
		if row.Namespace < ClosedTargetNamespaceLocalV1 ||
			row.Namespace > ClosedTargetNamespaceSynthesizedV1 {
			return closedTargetErrorV1("row %d namespace %d is invalid", index, row.Namespace)
		}
		if role == RoleMemrtProvider && row.Namespace != ClosedTargetNamespaceLocalV1 {
			return closedTargetErrorV1("provider row %d is not local", index)
		}
		if !utf8.ValidString(row.Name) || len(row.Name) == 0 || len(row.Name) > 63 ||
			bytes.IndexByte([]byte(row.Name), 0) >= 0 {
			return closedTargetErrorV1("row %d has invalid name bytes", index)
		}
		if tobj.IsLifecycleReservedSymbolV1(row.Name) {
			return closedTargetErrorV1("row %d names reserved lifecycle target %q", index, row.Name)
		}
		switch row.RelocKindMask {
		case 1:
			if row.UseMask != ClosedTargetUseCallV1 || row.ContractDigest == ([32]byte{}) ||
				row.CallABIDigest == ([32]byte{}) {
				return closedTargetErrorV1("row %d has invalid call contract", index)
			}
		case 1 << 6, 1 << 7:
			if row.UseMask != ClosedTargetUseDataV1 || row.CallABIDigest != ([32]byte{}) {
				return closedTargetErrorV1("row %d has invalid data contract", index)
			}
			if row.ContractDigest == ([32]byte{}) && row.Namespace != ClosedTargetNamespaceLocalV1 {
				return closedTargetErrorV1("row %d has zero nonlocal data contract", index)
			}
		default:
			return closedTargetErrorV1(
				"row %d relocation mask %#x is invalid",
				index,
				row.RelocKindMask,
			)
		}
		if index != 0 && compareClosedTargetsV1(rows[index-1], row) >= 0 {
			return closedTargetErrorV1("rows are not strictly sorted at %d", index)
		}
	}
	return nil
}

func MarshalClosedTargetsV1(role RoleV1, rows []ClosedTargetV1) ([]byte, error) {
	if err := ValidateClosedTargetsV1(role, rows); err != nil {
		return nil, err
	}
	raw := make([]byte, len(rows)*144)
	for index, row := range rows {
		encoded := raw[index*144 : (index+1)*144]
		binary.LittleEndian.PutUint32(encoded[0:4], row.Namespace)
		binary.LittleEndian.PutUint32(encoded[4:8], row.RelocKindMask)
		binary.LittleEndian.PutUint32(encoded[8:12], uint32(len(row.Name)))
		binary.LittleEndian.PutUint32(encoded[12:16], row.UseMask)
		copy(encoded[16:80], row.Name)
		copy(encoded[80:112], row.ContractDigest[:])
		copy(encoded[112:144], row.CallABIDigest[:])
	}
	return raw, nil
}

func ClosedTargetSetDigestCheckedV1(role RoleV1, rows []ClosedTargetV1) ([32]byte, error) {
	raw, err := MarshalClosedTargetsV1(role, rows)
	if err != nil {
		return [32]byte{}, err
	}
	preimage := make([]byte, 0, len("tetra.runtime-object.closed-targets.v1\n")+4+len(raw))
	preimage = append(preimage, "tetra.runtime-object.closed-targets.v1\n"...)
	preimage = binary.LittleEndian.AppendUint32(preimage, uint32(len(rows)))
	preimage = append(preimage, raw...)
	return sha256.Sum256(preimage), nil
}

func CanonicalOrdinaryRelocationsV1(
	object *tobj.Object,
	role RoleV1,
	targets []ClosedTargetV1,
) ([]OrdinaryRelocationRowV1, error) {
	if object == nil {
		return nil, closedTargetErrorV1("ordinary relocation object is nil")
	}
	if err := ValidateClosedTargetsV1(role, targets); err != nil {
		return nil, err
	}
	if len(object.Relocs) > 65536 {
		return nil, closedTargetErrorV1("ordinary relocation count exceeds 65536")
	}
	rows := make([]OrdinaryRelocationRowV1, len(object.Relocs))
	for index, relocation := range object.Relocs {
		var kindMask, useMask uint32
		switch relocation.Kind {
		case tobj.RelocCallRel32:
			kindMask, useMask = 1, ClosedTargetUseCallV1
		case tobj.RelocRDataDisp32:
			kindMask, useMask = 1<<6, ClosedTargetUseDataV1
		case tobj.RelocDataDisp32:
			kindMask, useMask = 1<<7, ClosedTargetUseDataV1
		default:
			return nil, closedTargetErrorV1(
				"relocation %d kind %d is not trusted-unit ordinary",
				index,
				relocation.Kind,
			)
		}
		if relocation.Name == "" {
			return nil, closedTargetErrorV1("relocation %d has an empty target name", index)
		}
		if uint64(relocation.At)+4 > uint64(len(object.Code)) {
			return nil, closedTargetErrorV1("relocation %d patch is outside Code", index)
		}
		for previous := 0; previous < index; previous++ {
			left := uint64(object.Relocs[previous].At)
			right := uint64(relocation.At)
			if left < right+4 && right < left+4 {
				return nil, closedTargetErrorV1("relocations %d and %d overlap", previous, index)
			}
		}
		matched := -1
		for targetIndex, target := range targets {
			if target.Name == relocation.Name && target.RelocKindMask == kindMask &&
				target.UseMask == useMask {
				if matched != -1 {
					return nil, closedTargetErrorV1(
						"relocation %d target %q is ambiguous",
						index,
						relocation.Name,
					)
				}
				matched = targetIndex
			}
		}
		if matched == -1 {
			return nil, closedTargetErrorV1(
				"relocation %d target %q is not declared",
				index,
				relocation.Name,
			)
		}
		rows[index] = OrdinaryRelocationRowV1{
			SourceSection:    uint32(SourceSectionCodeV1),
			Kind:             uint32(relocation.Kind),
			PatchOffset:      uint64(relocation.At),
			PatchWidth:       4,
			TargetNamespace:  targets[matched].Namespace,
			TargetNameDigest: sha256.Sum256([]byte(relocation.Name)),
			TargetOffset:     uint64(relocation.Addend),
		}
	}
	return rows, nil
}

func parseClosedTargetV1(raw []byte) (ClosedTargetV1, error) {
	if len(raw) != 144 {
		return ClosedTargetV1{}, fmt.Errorf("row extent %d, want 144", len(raw))
	}
	nameBytes := binary.LittleEndian.Uint32(raw[8:12])
	if nameBytes == 0 || nameBytes > 63 || !allZeroV1(raw[16+nameBytes:80]) {
		return ClosedTargetV1{}, fmt.Errorf("name extent or padding is invalid")
	}
	row := ClosedTargetV1{
		Namespace:     binary.LittleEndian.Uint32(raw[0:4]),
		RelocKindMask: binary.LittleEndian.Uint32(raw[4:8]),
		Name:          string(raw[16 : 16+nameBytes]),
		UseMask:       binary.LittleEndian.Uint32(raw[12:16]),
	}
	copy(row.ContractDigest[:], raw[80:112])
	copy(row.CallABIDigest[:], raw[112:144])
	return row, nil
}

func compareClosedTargetsV1(left, right ClosedTargetV1) int {
	if left.Namespace < right.Namespace {
		return -1
	}
	if left.Namespace > right.Namespace {
		return 1
	}
	if order := bytes.Compare([]byte(left.Name), []byte(right.Name)); order != 0 {
		return order
	}
	if left.UseMask < right.UseMask {
		return -1
	}
	if left.UseMask > right.UseMask {
		return 1
	}
	if left.RelocKindMask < right.RelocKindMask {
		return -1
	}
	if left.RelocKindMask > right.RelocKindMask {
		return 1
	}
	return 0
}

func declarationErrorV1(format string, arguments ...any) error {
	return fmt.Errorf("RTM1015 declaration_or_union_mismatch: "+format, arguments...)
}

func closedTargetErrorV1(format string, arguments ...any) error {
	return fmt.Errorf("RTM1016 closed_target_violation: "+format, arguments...)
}
