package model

import (
	"fmt"
	"strings"

	"tetra_language/compiler/internal/actorsendable"
	"tetra_language/compiler/internal/releasecontract"
)

const (
	ActorSendableRegistrySchemaV1   = actorsendable.ActorSendableRegistrySchemaV1
	ActorSendableMaxDepthV1         = actorsendable.ActorSendableMaxDepthV1
	ActorSendableMaxItemsV1         = actorsendable.ActorSendableMaxItemsV1
	ActorSendableMaxEncodedBytesV1  = actorsendable.ActorSendableMaxEncodedBytesV1
	EActorSendableV1                = actorsendable.EActorSendableV1
	ActorSendableKindScalarV1       = actorsendable.ActorSendableKindScalarV1
	ActorSendableKindStructV1       = actorsendable.ActorSendableKindStructV1
	ActorSendableKindEnumV1         = actorsendable.ActorSendableKindEnumV1
	ActorSendableKindOptionalV1     = actorsendable.ActorSendableKindOptionalV1
	ActorSendableKindArrayV1        = actorsendable.ActorSendableKindArrayV1
	ActorSendableKindStringV1       = actorsendable.ActorSendableKindStringV1
	ActorSendableKindSliceV1        = actorsendable.ActorSendableKindSliceV1
	ActorSendableKindIslandV1       = actorsendable.ActorSendableKindIslandV1
	ActorSendableTransferCopyV1     = actorsendable.ActorSendableTransferCopyV1
	ActorSendableTransferMoveV1     = actorsendable.ActorSendableTransferMoveV1
	ActorSendableDirectDropActionV1 = actorsendable.ActorSendableDirectDropActionV1
)

type ActorSendableFieldV1 = actorsendable.ActorSendableFieldV1
type ActorSendableTypeDescriptorV1 = actorsendable.ActorSendableTypeDescriptorV1
type ActorSendableRegistryV1 = actorsendable.ActorSendableRegistryV1
type ActorSendableRootV1 = actorsendable.ActorSendableRootV1
type ActorSendableRootProofV1 = actorsendable.ActorSendableRootProofV1
type ActorSendableDiagnosticV1 = actorsendable.ActorSendableDiagnosticV1

func actorSendableErrorV1(path, reason string) error {
	return &ActorSendableDiagnosticV1{
		Code: EActorSendableV1, Path: canonicalActorSendablePathV1(path), Reason: reason,
	}
}

func canonicalActorSendablePathV1(path string) string {
	path = strings.TrimSpace(path)
	if path == "" || path == "$" {
		return "$"
	}
	if strings.HasPrefix(path, "$.") || strings.HasPrefix(path, "$[") {
		return path
	}
	return "$." + strings.TrimPrefix(path, ".")
}

func appendActorSendableFieldPathV1(base, field string) string {
	if base == "" || base == "$" {
		return "$." + field
	}
	return base + "." + field
}

func FormatActorSendableDigestV1(digest [32]byte) string {
	return actorsendable.FormatActorSendableDigestV1(digest)
}

func CloneActorSendableRegistryV1(
	registry ActorSendableRegistryV1,
) ActorSendableRegistryV1 {
	return actorsendable.CloneActorSendableRegistryV1(registry)
}

func FinalizeActorSendableTypeDescriptorV1(
	descriptor ActorSendableTypeDescriptorV1,
) (ActorSendableTypeDescriptorV1, error) {
	return actorsendable.FinalizeActorSendableTypeDescriptorV1(descriptor)
}

func ActorSendableSerializerDigestV1(
	descriptor ActorSendableTypeDescriptorV1,
) string {
	return actorsendable.ActorSendableSerializerDigestV1(descriptor)
}

func ActorSendableTypeDescriptorDigestV1(
	descriptor ActorSendableTypeDescriptorV1,
) (string, error) {
	return actorsendable.ActorSendableTypeDescriptorDigestV1(descriptor)
}

func FinalizeActorSendableRegistryV1(
	types []ActorSendableTypeDescriptorV1,
	releasePoolDigest string,
) (ActorSendableRegistryV1, error) {
	return actorsendable.FinalizeActorSendableRegistryV1(types, releasePoolDigest)
}

func ActorSendableRegistryDigestV1(
	registry ActorSendableRegistryV1,
) (string, error) {
	return actorsendable.ActorSendableRegistryDigestV1(registry)
}

func ValidateActorSendableRegistryV1(registry ActorSendableRegistryV1) error {
	return actorsendable.ValidateActorSendableRegistryV1(registry)
}

func ValidateActorSendableRegistryWithPoolV1(
	registry ActorSendableRegistryV1,
	pool releasecontract.ReleaseDescriptorPoolV1,
) error {
	return actorsendable.ValidateActorSendableRegistryWithPoolV1(registry, pool)
}

func ValidateActorSendableRootV1(
	registry ActorSendableRegistryV1,
	rootDigest string,
	encodedBytes int,
) (ActorSendableRootProofV1, error) {
	return actorsendable.ValidateActorSendableRootV1(registry, rootDigest, encodedBytes)
}

func BuildActorSendableRegistryV1(
	types map[string]*TypeInfo,
	roots []ActorSendableRootV1,
	releasePoolDigest string,
	releaseDescriptorIDs map[string]string,
) (ActorSendableRegistryV1, error) {
	rowsByName := make(map[string]ActorSendableTypeDescriptorV1)
	visiting := make(map[string]bool)
	var build func(string, string) (ActorSendableTypeDescriptorV1, error)
	build = func(typeName, path string) (ActorSendableTypeDescriptorV1, error) {
		if row, ok := rowsByName[typeName]; ok {
			return row, nil
		}
		if visiting[typeName] {
			// The diagnostic names one canonical path: the field that closes
			// the cycle. The reason names the type, never a second path.
			return ActorSendableTypeDescriptorV1{},
				actorSendableErrorV1(path, "cyclic type descriptor for "+typeName)
		}
		info := types[typeName]
		if info == nil {
			return ActorSendableTypeDescriptorV1{}, actorSendableErrorV1(
				path,
				"semantic type descriptor is missing",
			)
		}
		visiting[typeName] = true
		defer delete(visiting, typeName)
		row := ActorSendableTypeDescriptorV1{
			TypeName:       typeName,
			Slots:          info.SlotCount,
			LocalTransfer:  ActorSendableTransferCopyV1,
			WireCopy:       true,
			RemoteCopySafe: true,
		}
		if row.Slots <= 0 {
			row.Slots = 1
		}
		switch info.Kind {
		case TypeI32, TypeI64, TypeU8, TypeU16, TypeBool, TypeU32:
			row.Kind = ActorSendableKindScalarV1
			row.LocalTransfer = ActorSendableTransferCopyV1
		case TypeStruct:
			row.Kind = ActorSendableKindStructV1
			for _, field := range info.Fields {
				childPath := appendActorSendableFieldPathV1(path, field.Name)
				child, err := build(field.TypeName, childPath)
				if err != nil {
					return ActorSendableTypeDescriptorV1{}, err
				}
				row.Fields = append(row.Fields, ActorSendableFieldV1{
					Name: field.Name, TypeDigest: child.TypeDigest,
					OffsetSlots: field.Offset, Slots: field.SlotCount,
				})
				if child.LocalTransfer == ActorSendableTransferMoveV1 {
					row.LocalTransfer = ActorSendableTransferMoveV1
				}
				row.WireCopy = row.WireCopy && child.WireCopy
				row.RemoteCopySafe = row.RemoteCopySafe && child.RemoteCopySafe
			}
		case TypeArray:
			if info.ArrayLen <= 0 {
				return ActorSendableTypeDescriptorV1{}, actorSendableErrorV1(path, "array bound is not finite")
			}
			// A finite array element is named by its first index, the same
			// form the root walk uses for repeat-expanded items.
			child, err := build(
				info.ElemType,
				appendActorSendableFieldPathV1(path, "item")+"[0]",
			)
			if err != nil {
				return ActorSendableTypeDescriptorV1{}, err
			}
			row.Kind = ActorSendableKindArrayV1
			row.LocalTransfer = child.LocalTransfer
			row.Fields = []ActorSendableFieldV1{{
				Name: "item", TypeDigest: child.TypeDigest, OffsetSlots: 0,
				Slots: child.Slots, Repeat: info.ArrayLen,
			}}
			row.WireCopy = child.WireCopy
			row.RemoteCopySafe = child.RemoteCopySafe
		case TypeOptional:
			child, err := build(info.ElemType, appendActorSendableFieldPathV1(path, "some"))
			if err != nil {
				return ActorSendableTypeDescriptorV1{}, err
			}
			row.Kind = ActorSendableKindOptionalV1
			row.LocalTransfer = child.LocalTransfer
			row.Fields = []ActorSendableFieldV1{{
				Name: "some", TypeDigest: child.TypeDigest, OffsetSlots: 1, Slots: child.Slots,
			}}
			row.WireCopy = child.WireCopy
			row.RemoteCopySafe = child.RemoteCopySafe
		case TypeEnum:
			row.Kind = ActorSendableKindEnumV1
			for caseIndex, enumCase := range info.EnumCases {
				offset := 1
				for payloadIndex, payloadType := range enumCase.PayloadTypes {
					name := fmt.Sprintf("$case%d.payload%d", caseIndex, payloadIndex)
					child, err := build(payloadType, appendActorSendableFieldPathV1(path, name))
					if err != nil {
						return ActorSendableTypeDescriptorV1{}, err
					}
					row.Fields = append(row.Fields, ActorSendableFieldV1{
						Name: name, TypeDigest: child.TypeDigest,
						OffsetSlots: offset, Slots: child.Slots,
					})
					if child.LocalTransfer == ActorSendableTransferMoveV1 {
						row.LocalTransfer = ActorSendableTransferMoveV1
					}
					offset += child.Slots
					row.WireCopy = row.WireCopy && child.WireCopy
					row.RemoteCopySafe = row.RemoteCopySafe && child.RemoteCopySafe
				}
			}
		case TypeStr:
			row.Kind = ActorSendableKindStringV1
			row.LocalTransfer = ActorSendableTransferMoveV1
		case TypeSlice:
			child, err := build(
				info.ElemType,
				appendActorSendableFieldPathV1(path, "item"),
			)
			if err != nil {
				return ActorSendableTypeDescriptorV1{}, err
			}
			row.Kind = ActorSendableKindSliceV1
			row.LocalTransfer = ActorSendableTransferMoveV1
			row.Fields = []ActorSendableFieldV1{{
				Name: "item", TypeDigest: child.TypeDigest, OffsetSlots: 0,
				Slots: child.Slots,
			}}
			row.WireCopy = child.WireCopy
			row.RemoteCopySafe = child.RemoteCopySafe
		case TypeIsland:
			row.Kind = ActorSendableKindIslandV1
			row.LocalTransfer = ActorSendableTransferMoveV1
			row.WireCopy = false
			row.RemoteCopySafe = false
		default:
			return ActorSendableTypeDescriptorV1{},
				actorSendableErrorV1(path, "forbidden Actor state type "+typeName)
		}
		if info.Opaque || info.RuntimeOwned || info.Affine || info.Kind == TypeActor ||
			info.Kind == TypePtr || info.Kind == TypeCap || info.Kind == TypeOpaque {
			return ActorSendableTypeDescriptorV1{},
				actorSendableErrorV1(path, "forbidden Actor state ownership for "+typeName)
		}
		typeDigest, err := ActorStateTypeDigestV1(typeName, types)
		if err != nil {
			return ActorSendableTypeDescriptorV1{}, actorSendableErrorV1(path, err.Error())
		}
		row.TypeDigest = typeDigest
		if row.LocalTransfer == ActorSendableTransferMoveV1 &&
			releaseDescriptorIDs != nil {
			row.ReleaseDescriptorID = strings.TrimSpace(releaseDescriptorIDs[typeName])
			if row.ReleaseDescriptorID == "" {
				return ActorSendableTypeDescriptorV1{}, actorSendableErrorV1(
					path,
					"ownership closure is missing its generated release descriptor",
				)
			}
		} else if row.LocalTransfer == ActorSendableTransferCopyV1 &&
			releaseDescriptorIDs[typeName] != "" {
			return ActorSendableTypeDescriptorV1{}, actorSendableErrorV1(
				path,
				"scalar-only COPY type cannot bind a release descriptor",
			)
		}
		row, err = FinalizeActorSendableTypeDescriptorV1(row)
		if err != nil {
			return ActorSendableTypeDescriptorV1{}, err
		}
		rowsByName[typeName] = row
		return row, nil
	}
	rootRows := make([]ActorSendableTypeDescriptorV1, 0, len(roots))
	for _, root := range roots {
		path := canonicalActorSendablePathV1(root.Path)
		row, err := build(root.TypeName, path)
		if err != nil {
			return ActorSendableRegistryV1{}, err
		}
		rootRows = append(rootRows, row)
	}
	rows := make([]ActorSendableTypeDescriptorV1, 0, len(rowsByName))
	for _, row := range rowsByName {
		rows = append(rows, row)
	}
	registry, err := FinalizeActorSendableRegistryV1(rows, releasePoolDigest)
	if err != nil {
		return ActorSendableRegistryV1{}, err
	}
	for index, root := range roots {
		encodedBytes := rootRows[index].Slots * 8
		if _, err := ValidateActorSendableRootV1(
			registry,
			rootRows[index].TypeDigest,
			encodedBytes,
		); err != nil {
			if diagnostic, ok := err.(*ActorSendableDiagnosticV1); ok {
				diagnostic.Path = prefixActorSendablePathV1(root.Path, diagnostic.Path)
			}
			return ActorSendableRegistryV1{}, err
		}
	}
	return registry, nil
}

func prefixActorSendablePathV1(root, nested string) string {
	root = canonicalActorSendablePathV1(root)
	if nested == "" || nested == "$" {
		return root
	}
	return root + strings.TrimPrefix(nested, "$")
}
