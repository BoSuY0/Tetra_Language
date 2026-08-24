package runtimeobjecttrustvalidate

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"tetra_language/compiler/internal/runtimeobjecttrust"
	"tetra_language/internal/strictjson"
)

func validateInventoryV1(
	raw []byte,
	repositoryRoot string,
) (inventoryV1, runtimeobjecttrust.EmbeddedBundleV1, error) {
	var inventory inventoryV1
	if len(raw) == 0 || len(raw) > 32<<20 {
		return inventory, runtimeobjecttrust.EmbeddedBundleV1{}, fmt.Errorf(
			"RTM2001 inventory extent is invalid",
		)
	}
	if err := strictjson.Decode(raw, &inventory, strictjson.DefaultLimits()); err != nil {
		return inventory, runtimeobjecttrust.EmbeddedBundleV1{}, fmt.Errorf(
			"RTM2002 inventory strict decode: %w",
			err,
		)
	}
	var generic any
	if err := strictjson.DecodeUseNumber(raw, &generic, strictjson.DefaultLimits()); err != nil {
		return inventory, runtimeobjecttrust.EmbeddedBundleV1{}, fmt.Errorf(
			"RTM2002 inventory canonical decode: %w",
			err,
		)
	}
	canonical, err := json.Marshal(generic)
	if err != nil {
		return inventory, runtimeobjecttrust.EmbeddedBundleV1{}, fmt.Errorf(
			"RTM2002 inventory canonical marshal: %w",
			err,
		)
	}
	canonical = append(canonical, '\n')
	if !bytes.Equal(raw, canonical) {
		return inventory, runtimeobjecttrust.EmbeddedBundleV1{}, fmt.Errorf(
			"RTM2002 inventory is not canonical JSON",
		)
	}

	bundle, err := runtimeobjecttrust.EmbeddedBundleForTargetV1(runtimeobjecttrust.TargetLinuxX64)
	if err != nil {
		return inventory, runtimeobjecttrust.EmbeddedBundleV1{}, err
	}
	if inventory.Schema != "tetra.runtime-object-trust-manifest.inventory.v1" ||
		inventory.Target != "linux-x64" || inventory.TargetID != 1 ||
		inventory.ManifestBytes != len(bundle.ManifestBytes) ||
		inventory.SiteCount != len(bundle.Manifest.Sites) ||
		len(inventory.Entries) != 4 || len(inventory.Declarations) != 4 ||
		len(inventory.DenialManifests) != 4 {
		return inventory, bundle, fmt.Errorf("RTM2003 inventory header or cardinality mismatch")
	}
	if err := requireDigestStringV1(inventory.ManifestSHA256, bundle.ManifestDigest, "manifest"); err != nil {
		return inventory, bundle, err
	}
	for _, component := range []struct {
		name string
		got  string
		want [32]byte
	}{
		{"toolchain contract", inventory.ToolchainContractSHA256, bundle.Manifest.ToolchainContractDigest},
		{"RTM architecture contract", inventory.RTMArchitectureContractSHA256, bundle.Manifest.ArchitectureContractDigest},
		{"object-contract registry schema", inventory.ObjectContractRegistrySchemaSHA256, bundle.Manifest.ObjectContractRegistrySchemaDigest},
		{"producer set", inventory.ProducerSetSHA256, bundle.Manifest.ProducerSetDigest},
	} {
		if err := requireDigestStringV1(component.got, component.want, component.name); err != nil {
			return inventory, bundle, err
		}
	}
	for index := range inventory.Entries {
		if err := validateInventoryEntryV1(index, inventory.Entries[index], bundle.Manifest.Entries[index]); err != nil {
			return inventory, bundle, err
		}
		if err := validateInventoryDeclarationV1(
			index,
			inventory.Declarations[index],
			bundle.Declarations[index],
			bundle.Manifest.Entries[index],
		); err != nil {
			return inventory, bundle, err
		}
	}
	for index, target := range []runtimeobjecttrust.TargetIDV1{
		runtimeobjecttrust.TargetMacOSX64,
		runtimeobjecttrust.TargetWindowsX64,
		runtimeobjecttrust.TargetWasm32WASI,
		runtimeobjecttrust.TargetWasm32Web,
	} {
		denial := inventory.DenialManifests[index]
		denialBundle, bundleErr := runtimeobjecttrust.EmbeddedBundleForTargetV1(target)
		if bundleErr != nil {
			return inventory, bundle, bundleErr
		}
		if denial.Target != runtimeobjecttrust.TargetNameV1(target) ||
			denial.TargetID != int(target) || denial.ManifestBytes != 192 ||
			denial.EntryCount != 0 || denial.SiteCount != 0 ||
			len(denialBundle.ManifestBytes) != 192 {
			return inventory, bundle, fmt.Errorf(
				"RTM2004 denial inventory mismatch for target %d",
				target,
			)
		}
		if err := requireDigestStringV1(denial.ManifestSHA256, denialBundle.ManifestDigest, "denial manifest"); err != nil {
			return inventory, bundle, err
		}
	}
	if inventory.Generator.Name != "generate-runtime-object-trust-manifest" ||
		inventory.Generator.SemanticVersion != "1.0.0" ||
		inventory.Generator.Command != "go run ./tools/cmd/generate-runtime-object-trust-manifest --target linux-x64 --out-go compiler/internal/runtimeobjecttrust/generated_linux_x64_v1.go --inventory docs/contracts/runtime/runtime-object-trust-manifest.v1.json" ||
		inventory.Generator.ProducerSetSHA256 != inventory.ProducerSetSHA256 {
		return inventory, bundle, fmt.Errorf("RTM2005 generator identity mismatch")
	}
	if digest, digestErr := parseDigestStringV1(inventory.Generator.SourceSHA256); digestErr != nil ||
		digest == ([32]byte{}) {
		return inventory, bundle, fmt.Errorf("RTM2005 generator source digest is invalid")
	}
	if err := validateInventoryInputsV1(repositoryRoot, inventory.Inputs); err != nil {
		return inventory, bundle, err
	}
	return inventory, bundle, nil
}

func validateInventoryEntryV1(
	index int,
	got inventoryEntryV1,
	want runtimeobjecttrust.ManifestEntryV1,
) error {
	if got.Role != int(want.Role) || got.Profile != int(want.Profile) ||
		got.TargetID != int(want.Target) || got.ObjectFormatID != 8 ||
		got.ModuleNameBytes != len(want.Module) || got.Module != want.Module ||
		got.GeneratorVersion != want.GeneratorVersion || got.TransformVersion != want.TransformVersion ||
		got.Flags != 0 || got.CodeBytes != want.CodeBytes || got.RDataBytes != want.RDataBytes ||
		got.DataBytes != want.DataBytes || got.ObjectTableImageBytes != want.ObjectTableImageBytes ||
		got.OrdinaryRelocCount != want.OrdinaryRelocCount ||
		got.PrivilegedSiteFirst != want.PrivilegedSiteFirst ||
		got.PrivilegedSiteCount != want.PrivilegedSiteCount ||
		got.AllowedTargetCount != want.AllowedTargetCount ||
		got.RequirementBits != fmt.Sprintf("0x%016x", want.RequirementBits) ||
		got.PreinjectionWireBytes != want.PreinjectionWireBytes ||
		got.CanonicalRelocBytes != want.CanonicalRelocBytes ||
		got.EvidenceStopSyscallOffset != want.EvidenceStopSyscallOffset {
		return fmt.Errorf("RTM2006 inventory entry %d scalar mismatch", index)
	}
	for _, digest := range []struct {
		name string
		got  string
		want [32]byte
	}{
		{"code", got.CodeSHA256, want.CodeDigest},
		{"RData", got.RDataSHA256, want.RDataDigest},
		{"Data", got.DataSHA256, want.DataDigest},
		{"object table", got.ObjectTableImageSHA256, want.ObjectTableImageDigest},
		{"ordinary relocations", got.OrdinaryRelocSHA256, want.OrdinaryRelocDigest},
		{"privileged sites", got.PrivilegedSiteSHA256, want.PrivilegedSiteDigest},
		{"preinjection wire", got.PreinjectionWireSHA256, want.PreinjectionWireDigest},
		{"allowed targets", got.AllowedTargetSetSHA256, want.AllowedTargetSetDigest},
		{"declaration", got.DeclarationSHA256, want.DeclarationDigest},
	} {
		if err := requireDigestStringV1(digest.got, digest.want, fmt.Sprintf("entry %d %s", index, digest.name)); err != nil {
			return err
		}
	}
	return nil
}

func validateInventoryDeclarationV1(
	index int,
	got inventoryDeclarationV1,
	want runtimeobjecttrust.RuntimeTrustDeclarationV1,
	entry runtimeobjecttrust.ManifestEntryV1,
) error {
	raw, err := runtimeobjecttrust.MarshalDeclarationV1(want)
	if err != nil {
		return err
	}
	if got.EntryIndex != index ||
		got.RequirementBits != fmt.Sprintf("0x%016x", want.RequirementBits) ||
		got.DeclarationSHA256 != digestStringV1(sha256.Sum256(raw)) ||
		got.ObjectTableImageSHA256 != digestStringV1(sha256.Sum256(want.ObjectTableImage)) ||
		got.DeclarationSHA256 != digestStringV1(entry.DeclarationDigest) {
		return fmt.Errorf("RTM2007 inventory declaration %d identity mismatch", index)
	}
	if len(want.ObjectTableImage) < 16 || (len(want.ObjectTableImage)-16)%40 != 0 {
		return fmt.Errorf("RTM2007 embedded declaration %d table extent mismatch", index)
	}
	rowCount := int(binary.LittleEndian.Uint32(want.ObjectTableImage[0:4]))
	if rowCount != len(got.ObjectContractRows) || rowCount != (len(want.ObjectTableImage)-16)/40 ||
		binary.LittleEndian.Uint32(want.ObjectTableImage[4:8]) != 0 ||
		binary.LittleEndian.Uint64(want.ObjectTableImage[8:16]) != want.RequirementBits {
		return fmt.Errorf("RTM2007 inventory declaration %d table mismatch", index)
	}
	for rowIndex, row := range got.ObjectContractRows {
		offset := 16 + rowIndex*40
		var digest [32]byte
		copy(digest[:], want.ObjectTableImage[offset+8:offset+40])
		if row.Kind != binary.LittleEndian.Uint32(want.ObjectTableImage[offset:offset+4]) ||
			row.Flags != binary.LittleEndian.Uint32(want.ObjectTableImage[offset+4:offset+8]) ||
			row.Digest != digestStringV1(digest) {
			return fmt.Errorf("RTM2007 inventory declaration %d row %d mismatch", index, rowIndex)
		}
	}
	if len(got.ClosedTargets) != len(want.ClosedTargets) {
		return fmt.Errorf("RTM2007 inventory declaration %d closed-target count mismatch", index)
	}
	for targetIndex, target := range want.ClosedTargets {
		row := got.ClosedTargets[targetIndex]
		if row.Namespace != target.Namespace || row.RelocKindMask != target.RelocKindMask ||
			row.Name != target.Name || row.UseMask != target.UseMask ||
			row.ContractSHA256 != digestStringV1(target.ContractDigest) ||
			row.CallABISHA256 != digestStringV1(target.CallABIDigest) {
			return fmt.Errorf(
				"RTM2007 inventory declaration %d closed target %d mismatch",
				index,
				targetIndex,
			)
		}
	}
	return nil
}

func validateInventoryInputsV1(root string, inputs []EvidenceInputV1) error {
	if len(inputs) == 0 || len(inputs) > 4096 {
		return fmt.Errorf("RTM2008 inventory input count is invalid")
	}
	previous := ""
	for index, input := range inputs {
		if input.Class != "Existing" || input.Path == "" || len(input.Path) > 240 ||
			filepath.IsAbs(input.Path) || strings.Contains(input.Path, "\\") {
			return fmt.Errorf("RTM2008 inventory input %d is invalid", index)
		}
		clean := filepath.ToSlash(filepath.Clean(input.Path))
		if clean != input.Path || clean == "." || clean == ".." ||
			strings.HasPrefix(clean, "../") ||
			(index != 0 && bytes.Compare([]byte(previous), []byte(input.Path)) >= 0) {
			return fmt.Errorf("RTM2008 inventory input %d path/order is invalid", index)
		}
		want, err := parseDigestStringV1(input.SHA256)
		if err != nil {
			return fmt.Errorf("RTM2008 inventory input %d digest: %w", index, err)
		}
		if root != "" {
			absolute := filepath.Join(root, filepath.FromSlash(input.Path))
			relative, relErr := filepath.Rel(root, absolute)
			if relErr != nil || relative == ".." ||
				strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
				return fmt.Errorf("RTM2008 inventory input %d escapes repository", index)
			}
			raw, readErr := os.ReadFile(absolute)
			if readErr != nil || sha256.Sum256(raw) != want {
				return fmt.Errorf("RTM2008 inventory input %d current source mismatch", index)
			}
		}
		previous = input.Path
	}
	return nil
}

func parseDigestStringV1(value string) ([32]byte, error) {
	var digest [32]byte
	if len(value) != len("sha256:")+64 || !strings.HasPrefix(value, "sha256:") ||
		value != strings.ToLower(value) {
		return digest, fmt.Errorf("invalid lowercase prefixed SHA-256")
	}
	raw, err := hex.DecodeString(value[len("sha256:"):])
	if err != nil || len(raw) != len(digest) {
		return digest, fmt.Errorf("invalid lowercase prefixed SHA-256")
	}
	copy(digest[:], raw)
	return digest, nil
}

func requireDigestStringV1(value string, want [32]byte, name string) error {
	got, err := parseDigestStringV1(value)
	if err != nil || got != want {
		return fmt.Errorf("RTM2009 %s digest mismatch", name)
	}
	return nil
}

func digestStringV1(value [32]byte) string {
	return "sha256:" + hex.EncodeToString(value[:])
}

func sortedEvidenceInputsV1(inputs []EvidenceInputV1) ([]EvidenceInputV1, error) {
	output := append([]EvidenceInputV1(nil), inputs...)
	sort.Slice(output, func(i, j int) bool {
		return bytes.Compare([]byte(output[i].Path), []byte(output[j].Path)) < 0
	})
	for index, input := range output {
		if input.Path == "" || len(input.Path) > 240 ||
			(input.Class != "Existing" && input.Class != "New" && input.Class != "Generated" && input.Class != "External") {
			return nil, fmt.Errorf("RTM2010 evidence input %d is invalid", index)
		}
		if _, err := parseDigestStringV1(input.SHA256); err != nil {
			return nil, fmt.Errorf("RTM2010 evidence input %d digest is invalid", index)
		}
		if index > 0 && output[index-1].Path == input.Path {
			return nil, fmt.Errorf("RTM2010 duplicate evidence input %q", input.Path)
		}
	}
	return output, nil
}
