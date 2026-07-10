package t4iface

import (
	"bytes"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"

	"tetra_language/compiler/internal/semantics/model"
)

const (
	InterfaceContractsSchemaV1   = "tetra.interface.function-contracts.v1"
	InterfaceContractsSchemaV2   = "tetra.interface.function-contracts.v2"
	LegacyContractBlockBeginV1   = "// tetra-interface-contracts-v1-begin"
	LegacyContractBlockEndV1     = "// tetra-interface-contracts-v1-end"
	ContractBlockBegin           = "// tetra-interface-contracts-v2-begin"
	ContractBlockEnd             = "// tetra-interface-contracts-v2-end"
	ContractBlockLineLength      = 76
	MaxDecodedContractBlockBytes = 4 * 1024 * 1024
)

var ErrContractBlockMissing = errors.New("missing function-contract block")

type InterfaceFunctionContractsV1 struct {
	Schema    string                        `json:"schema"`
	Module    string                        `json:"module"`
	Functions []InterfaceFunctionContractV1 `json:"functions"`
}

type InterfaceFunctionContractV1 struct {
	Name     string                   `json:"name"`
	Digest   string                   `json:"digest"`
	Contract model.FunctionContractV1 `json:"contract"`
}

func EncodeInterfaceContractBlock(report InterfaceFunctionContractsV1) ([]byte, error) {
	report = canonicalInterfaceContractReport(report)
	if err := ValidateInterfaceContractBlock(report); err != nil {
		return nil, err
	}
	payload, err := json.Marshal(report)
	if err != nil {
		return nil, err
	}
	encoded := base64.RawURLEncoding.EncodeToString(payload)
	var out bytes.Buffer
	out.WriteString(ContractBlockBegin)
	out.WriteByte('\n')
	for len(encoded) > ContractBlockLineLength {
		out.WriteString("// ")
		out.WriteString(encoded[:ContractBlockLineLength])
		out.WriteByte('\n')
		encoded = encoded[ContractBlockLineLength:]
	}
	if encoded != "" {
		out.WriteString("// ")
		out.WriteString(encoded)
		out.WriteByte('\n')
	}
	out.WriteString(ContractBlockEnd)
	out.WriteByte('\n')
	return out.Bytes(), nil
}

func DecodeInterfaceContractBlock(raw []byte) (InterfaceFunctionContractsV1, error) {
	payload, err := extractInterfaceContractPayload(raw)
	if err != nil {
		return InterfaceFunctionContractsV1{}, err
	}
	decoded, err := base64.RawURLEncoding.DecodeString(payload)
	if err != nil {
		return InterfaceFunctionContractsV1{}, fmt.Errorf(
			"invalid interface contract block base64: %w",
			err,
		)
	}
	if len(decoded) > MaxDecodedContractBlockBytes {
		return InterfaceFunctionContractsV1{}, fmt.Errorf(
			"decoded interface contract block exceeds %d bytes",
			MaxDecodedContractBlockBytes,
		)
	}
	var report InterfaceFunctionContractsV1
	if err := json.Unmarshal(decoded, &report); err != nil {
		return InterfaceFunctionContractsV1{}, fmt.Errorf(
			"decode interface contract JSON: %w",
			err,
		)
	}
	if err := ValidateInterfaceContractBlock(report); err != nil {
		return InterfaceFunctionContractsV1{}, err
	}
	report = canonicalInterfaceContractReport(report)
	return report, nil
}

func ValidateInterfaceContractBlock(
	report InterfaceFunctionContractsV1,
	expectedModule ...string,
) error {
	if report.Schema != InterfaceContractsSchemaV2 {
		return fmt.Errorf("interface contract schema %q, want %q",
			report.Schema,
			InterfaceContractsSchemaV2,
		)
	}
	if strings.TrimSpace(report.Module) == "" {
		return fmt.Errorf("interface contract module is empty")
	}
	if len(expectedModule) > 0 && expectedModule[0] != "" &&
		report.Module != expectedModule[0] {
		return fmt.Errorf("interface contract module %q does not match %q",
			report.Module,
			expectedModule[0],
		)
	}
	seen := map[string]struct{}{}
	for _, fn := range report.Functions {
		if strings.TrimSpace(fn.Name) == "" {
			return fmt.Errorf("interface contract function name is empty")
		}
		if _, ok := seen[fn.Name]; ok {
			return fmt.Errorf("duplicate interface contract function %q", fn.Name)
		}
		seen[fn.Name] = struct{}{}
		if err := validateDigestFormat(fn.Digest); err != nil {
			return err
		}
		if fn.Contract.Name != fn.Name {
			return fmt.Errorf("interface contract entry %q embeds contract for %q",
				fn.Name,
				fn.Contract.Name,
			)
		}
		if fn.Contract.Digest != fn.Digest {
			return fmt.Errorf(
				"interface contract %q digest field %q, contract digest %q",
				fn.Name,
				fn.Digest,
				fn.Contract.Digest,
			)
		}
		if err := model.ValidateFunctionContractV1(fn.Contract); err != nil {
			return fmt.Errorf("interface contract %q: %w", fn.Name, err)
		}
	}
	return nil
}

func HasInterfaceContractBlock(raw []byte) bool {
	return bytes.Contains(raw, []byte(ContractBlockBegin)) ||
		bytes.Contains(raw, []byte(ContractBlockEnd)) ||
		bytes.Contains(raw, []byte(LegacyContractBlockBeginV1)) ||
		bytes.Contains(raw, []byte(LegacyContractBlockEndV1))
}

func canonicalInterfaceContractReport(
	report InterfaceFunctionContractsV1,
) InterfaceFunctionContractsV1 {
	out := InterfaceFunctionContractsV1{
		Schema:    report.Schema,
		Module:    report.Module,
		Functions: append([]InterfaceFunctionContractV1(nil), report.Functions...),
	}
	sort.SliceStable(out.Functions, func(i, j int) bool {
		return out.Functions[i].Name < out.Functions[j].Name
	})
	return out
}

func extractInterfaceContractPayload(raw []byte) (string, error) {
	text := string(raw)
	if strings.Contains(text, LegacyContractBlockBeginV1) ||
		strings.Contains(text, LegacyContractBlockEndV1) {
		return "", fmt.Errorf(
			"interface contract block schema v1 is stale; regenerate for v2",
		)
	}
	beginCount := strings.Count(text, ContractBlockBegin)
	endCount := strings.Count(text, ContractBlockEnd)
	if beginCount == 0 && endCount == 0 {
		return "", ErrContractBlockMissing
	}
	if beginCount != 1 || endCount != 1 {
		return "", fmt.Errorf("duplicate or malformed interface contract block")
	}
	begin := strings.Index(text, ContractBlockBegin)
	end := strings.Index(text, ContractBlockEnd)
	if begin < 0 || end < 0 || end < begin {
		return "", fmt.Errorf("malformed interface contract block")
	}
	body := text[begin+len(ContractBlockBegin) : end]
	var payload strings.Builder
	for _, line := range strings.Split(body, "\n") {
		line = strings.TrimSpace(strings.TrimSuffix(line, "\r"))
		if line == "" {
			continue
		}
		if !strings.HasPrefix(line, "// ") {
			return "", fmt.Errorf("interface contract block line must be a comment")
		}
		chunk := strings.TrimPrefix(line, "// ")
		if len(chunk) > ContractBlockLineLength {
			return "", fmt.Errorf("interface contract block line length %d exceeds %d",
				len(chunk),
				ContractBlockLineLength,
			)
		}
		payload.WriteString(chunk)
	}
	if payload.Len() == 0 {
		return "", fmt.Errorf("interface contract block payload is empty")
	}
	return payload.String(), nil
}

func validateDigestFormat(digest string) error {
	if !strings.HasPrefix(digest, "sha256:") || len(digest) != len("sha256:")+64 {
		return fmt.Errorf("invalid interface contract digest %q", digest)
	}
	if _, err := hex.DecodeString(strings.TrimPrefix(digest, "sha256:")); err != nil {
		return fmt.Errorf("invalid interface contract digest %q: %w", digest, err)
	}
	return nil
}
