package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"unicode"

	"tetra_language/tools/internal/gatecontract"
)

const (
	actorCapabilityManifestSchemaV1 = "tetra.actor.capability_manifest.v1"
	actorReleaseContractSchemaV1    = "tetra.actor.release_contract.v1"
)

type actorCapabilityManifest struct {
	Schema                string                       `json:"schema"`
	Profile               string                       `json:"profile"`
	RequiredCapabilities  []requiredCapabilityContract `json:"required_capabilities"`
	RequiredNonclaimTerms []string                     `json:"required_nonclaim_terms"`
	RequiredNonclaims     []string                     `json:"required_nonclaims"`
	ForbiddenClaims       []string                     `json:"forbidden_claims"`
	DocsRefs              []string                     `json:"docs_refs"`
	ValidatorRefs         []manifestRef                `json:"validator_refs"`
	GateRefs              []manifestRef                `json:"gate_refs"`
	ContractRefs          []releaseContractRef         `json:"contract_refs"`
	Capabilities          []actorCapability            `json:"capabilities"`
}

type requiredCapabilityContract struct {
	ID                     string   `json:"id"`
	Status                 string   `json:"status"`
	SupportedTargets       []string `json:"supported_targets"`
	RequiredTransportTerms []string `json:"required_transport_terms,omitempty"`
	ReleaseNoteTerms       []string `json:"release_note_terms,omitempty"`
}

type manifestRef struct {
	ID               string `json:"id"`
	Path             string `json:"path"`
	ClaimCheck       bool   `json:"claim_check,omitempty"`
	ReleaseNoteCheck bool   `json:"release_note_check,omitempty"`
}

type releaseContractRef struct {
	ID               string   `json:"id"`
	Path             string   `json:"path"`
	CapabilityID     string   `json:"capability_id"`
	ClaimCheck       bool     `json:"claim_check,omitempty"`
	NonclaimCheck    bool     `json:"nonclaim_check,omitempty"`
	TargetCheck      bool     `json:"target_check,omitempty"`
	ValidatorCheck   bool     `json:"validator_check,omitempty"`
	RequiredReports  []string `json:"required_reports,omitempty"`
	RequiredGateRefs []string `json:"required_gate_refs,omitempty"`
}

type actorCapability struct {
	ID                    string   `json:"id"`
	Status                string   `json:"status"`
	SupportedTargets      []string `json:"supported_targets"`
	RuntimeBoundary       string   `json:"runtime_boundary,omitempty"`
	Transport             string   `json:"transport,omitempty"`
	Claims                []string `json:"claims"`
	Nonclaims             []string `json:"nonclaims"`
	EvidenceRefs          []string `json:"evidence_refs"`
	ValidatorRefs         []string `json:"validator_refs"`
	DocsRefs              []string `json:"docs_refs"`
	PromotionRequirements []string `json:"promotion_requirements,omitempty"`
}

type actorReleaseContract struct {
	Schema       string   `json:"schema"`
	ID           string   `json:"id"`
	CapabilityID string   `json:"capability_id"`
	Target       string   `json:"target"`
	Scope        string   `json:"scope"`
	Claims       []string `json:"claims"`
	Nonclaims    []string `json:"nonclaims"`
	Validators   []string `json:"validators"`
	Reports      []string `json:"reports"`
	GateRefs     []string `json:"gate_refs"`
}

type actorCapabilityValidationOptions struct {
	ReleaseNotes []string
}

type repeatedStringFlag []string

func (flag *repeatedStringFlag) String() string {
	return strings.Join(*flag, ",")
}

func (flag *repeatedStringFlag) Set(value string) error {
	*flag = append(*flag, value)
	return nil
}

func main() {
	manifestPath := flag.String(
		"manifest",
		"",
		"path to tetra.actor.capability_manifest.v1 JSON manifest",
	)
	root := flag.String("root", ".", "repository root used to resolve manifest refs")
	var releaseNotes repeatedStringFlag
	flag.Var(
		&releaseNotes,
		"release-notes",
		"release notes file to validate against the actor capability manifest",
	)
	flag.Parse()
	if *manifestPath == "" {
		fmt.Fprintln(os.Stderr, "error: --manifest is required")
		os.Exit(2)
	}
	options := actorCapabilityValidationOptions{ReleaseNotes: []string(releaseNotes)}
	if err := validateActorCapabilitiesManifestFileWithOptions(
		*manifestPath,
		*root,
		options,
	); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func validateActorCapabilitiesManifestFile(path, root string) error {
	return validateActorCapabilitiesManifestFileWithOptions(
		path,
		root,
		actorCapabilityValidationOptions{},
	)
}

func validateActorCapabilitiesManifestFileWithOptions(
	path string,
	root string,
	options actorCapabilityValidationOptions,
) error {
	raw, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	return validateActorCapabilitiesManifest(raw, root, options)
}

func validateActorCapabilitiesManifest(
	raw []byte,
	root string,
	options actorCapabilityValidationOptions,
) error {
	var manifest actorCapabilityManifest
	if err := decodeStrictActorCapabilities(raw, &manifest); err != nil {
		return err
	}
	var issues []string
	if manifest.Schema != actorCapabilityManifestSchemaV1 {
		issues = append(issues, fmt.Sprintf(
			"schema is %q, want %q",
			manifest.Schema,
			actorCapabilityManifestSchemaV1,
		))
	}
	if strings.TrimSpace(manifest.Profile) == "" {
		issues = append(issues, "profile is required")
	}
	if len(manifest.RequiredNonclaimTerms) == 0 {
		issues = append(issues, "required_nonclaim_terms is required")
	}
	issues = append(issues, validateRequiredCapabilityContracts(
		manifest.RequiredCapabilities,
	)...)
	issues = append(issues, validateRequiredTerms(
		"required_nonclaims",
		manifest.RequiredNonclaims,
		manifest.RequiredNonclaimTerms,
	)...)
	issues = append(issues, validateForbiddenClaimsCatalog(manifest.ForbiddenClaims)...)
	issues = append(issues, validateRequiredTerms(
		"forbidden_claims",
		manifest.ForbiddenClaims,
		manifest.RequiredNonclaimTerms,
	)...)

	validatorIDs := map[string]bool{}
	for _, ref := range manifest.ValidatorRefs {
		validatorIDs[ref.ID] = true
	}
	issues = append(issues, validateRefs(root, "docs_refs", stringRefs(manifest.DocsRefs))...)
	issues = append(issues, validateRefs(root, "validator_refs", manifest.ValidatorRefs)...)
	issues = append(issues, validateRefs(root, "gate_refs", manifest.GateRefs)...)
	issues = append(issues, validateContractRefs(root, manifest.ContractRefs)...)
	issues = append(issues, validateDocsCarryRequiredNonclaims(
		root,
		manifest.DocsRefs,
		manifest.RequiredNonclaims,
		manifest.RequiredNonclaimTerms,
		manifest.ForbiddenClaims,
	)...)
	issues = append(issues, validateSelectedGateRefsCarryRequiredNonclaims(
		root,
		manifest.GateRefs,
		manifest.RequiredNonclaims,
		manifest.RequiredNonclaimTerms,
		manifest.ForbiddenClaims,
	)...)
	issues = append(issues, validateReleaseNoteCheckRefs(root, manifest.GateRefs)...)
	issues = append(issues, validateReleaseNotes(root, options.ReleaseNotes, manifest)...)
	issues = append(issues, validateCapabilities(
		root,
		manifest.Capabilities,
		manifest.ForbiddenClaims,
		validatorIDs,
		manifest.RequiredCapabilities,
	)...)
	issues = append(issues, validateReleaseContracts(root, manifest, validatorIDs)...)
	if len(issues) > 0 {
		return errors.New(strings.Join(issues, "; "))
	}
	return nil
}

func decodeStrictActorCapabilities(raw []byte, out any) error {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(out); err != nil {
		return err
	}
	if err := decoder.Decode(&struct{}{}); err != io.EOF {
		if err != nil {
			return err
		}
		return errors.New("multiple JSON values")
	}
	return nil
}

func validateForbiddenClaimsCatalog(claims []string) []string {
	if len(claims) == 0 {
		return []string{"forbidden_claims is required"}
	}
	return nil
}

func validateRequiredCapabilityContracts(required []requiredCapabilityContract) []string {
	if len(required) == 0 {
		return []string{"required_capabilities is required"}
	}
	var issues []string
	seen := map[string]bool{}
	for _, req := range required {
		if strings.TrimSpace(req.ID) == "" {
			issues = append(issues, "required_capabilities id is required")
		}
		if seen[req.ID] {
			issues = append(issues, fmt.Sprintf("duplicate required capability %s", req.ID))
		}
		seen[req.ID] = true
		switch req.Status {
		case "current_scoped", "blocked":
		default:
			issues = append(issues, fmt.Sprintf(
				"required capability %s status is %q, want current_scoped or blocked",
				req.ID,
				req.Status,
			))
		}
		if req.SupportedTargets == nil {
			issues = append(issues, fmt.Sprintf(
				"required capability %s supported_targets is required",
				req.ID,
			))
		}
		if hasDuplicateStrings(req.SupportedTargets) {
			issues = append(issues, fmt.Sprintf(
				"required capability %s supported_targets contains duplicates",
				req.ID,
			))
		}
	}
	return issues
}

func validateRequiredTerms(label string, values []string, terms []string) []string {
	if len(values) == 0 {
		return []string{label + " is required"}
	}
	joined := normalizeActorText(strings.Join(values, "\n"))
	var issues []string
	for _, term := range terms {
		if !strings.Contains(joined, normalizeActorText(term)) {
			issues = append(issues, fmt.Sprintf("%s missing required nonclaim term %q", label, term))
		}
	}
	return issues
}

func validateRefs(root, label string, refs []manifestRef) []string {
	if len(refs) == 0 {
		return []string{label + " is required"}
	}
	var issues []string
	seen := map[string]bool{}
	for _, ref := range refs {
		if strings.TrimSpace(ref.ID) == "" {
			issues = append(issues, label+" id is required")
		}
		path := strings.TrimSpace(ref.Path)
		if path == "" {
			issues = append(issues, label+" path is required")
			continue
		}
		if seen[path] {
			issues = append(issues, fmt.Sprintf("%s duplicate path %s", label, path))
		}
		seen[path] = true
		if err := validateRelativeSlashPath(path); err != nil {
			issues = append(issues, fmt.Sprintf("%s %s: %v", label, path, err))
			continue
		}
		if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(path))); err != nil {
			issues = append(issues, fmt.Sprintf("%s %s: %v", label, path, err))
		}
	}
	return issues
}

func validateRelativeSlashPath(path string) error {
	if filepath.IsAbs(path) || strings.Contains(path, "\\") || strings.Contains(path, "..") {
		return errors.New("must be a relative slash path without parent traversal")
	}
	return nil
}

func validateContractRefs(root string, refs []releaseContractRef) []string {
	if len(refs) == 0 {
		return []string{"contract_refs is required"}
	}
	var issues []string
	seen := map[string]bool{}
	for _, ref := range refs {
		if strings.TrimSpace(ref.ID) == "" {
			issues = append(issues, "contract_refs id is required")
		}
		if strings.TrimSpace(ref.CapabilityID) == "" {
			issues = append(issues, fmt.Sprintf("contract_refs %s capability_id is required", ref.ID))
		}
		path := strings.TrimSpace(ref.Path)
		if path == "" {
			issues = append(issues, fmt.Sprintf("contract_refs %s path is required", ref.ID))
			continue
		}
		if seen[path] {
			issues = append(issues, fmt.Sprintf("contract_refs duplicate path %s", path))
		}
		seen[path] = true
		if err := validateRelativeSlashPath(path); err != nil {
			issues = append(issues, fmt.Sprintf("contract_refs %s: %v", path, err))
			continue
		}
		if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(path))); err != nil {
			issues = append(issues, fmt.Sprintf("contract_refs %s: %v", path, err))
		}
	}
	return issues
}

func validateDocsCarryRequiredNonclaims(
	root string,
	refs []string,
	requiredNonclaims []string,
	terms []string,
	forbiddenClaims []string,
) []string {
	var issues []string
	for _, ref := range refs {
		raw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(ref)))
		if err != nil {
			issues = append(issues, fmt.Sprintf("%s: %v", ref, err))
			continue
		}
		issues = append(issues, validateActorTextClaims(
			ref,
			string(raw),
			requiredNonclaims,
			terms,
			forbiddenClaims,
		)...)
	}
	return issues
}

func validateSelectedGateRefsCarryRequiredNonclaims(
	root string,
	refs []manifestRef,
	requiredNonclaims []string,
	terms []string,
	forbiddenClaims []string,
) []string {
	var issues []string
	for _, ref := range refs {
		if !ref.ClaimCheck {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(ref.Path)))
		if err != nil {
			issues = append(issues, fmt.Sprintf("%s: %v", ref.Path, err))
			continue
		}
		if ref.ReleaseNoteCheck {
			issues = append(issues, validateActorTextClaimTerms(
				ref.Path,
				string(raw),
				terms,
				requiredNonclaims,
				forbiddenClaims,
			)...)
			continue
		}
		issues = append(issues, validateActorTextClaims(
			ref.Path,
			string(raw),
			requiredNonclaims,
			terms,
			forbiddenClaims,
		)...)
	}
	return issues
}

func validateReleaseNoteCheckRefs(root string, refs []manifestRef) []string {
	var issues []string
	for _, ref := range refs {
		if !ref.ReleaseNoteCheck {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(ref.Path)))
		if err != nil {
			continue
		}
		if !strings.Contains(string(raw), "--release-notes") {
			issues = append(issues, fmt.Sprintf(
				"%s is marked release_note_check but does not run "+
					"validate-actor-capabilities --release-notes",
				ref.Path,
			))
		}
	}
	return issues
}

func validateReleaseNotes(root string, paths []string, manifest actorCapabilityManifest) []string {
	var issues []string
	for _, path := range paths {
		if err := validateRelativeSlashPath(path); err != nil && !filepath.IsAbs(path) {
			issues = append(issues, fmt.Sprintf("release notes %s: %v", path, err))
			continue
		}
		raw, err := os.ReadFile(resolveMaybeRelativePath(root, path))
		if err != nil {
			issues = append(issues, fmt.Sprintf("release notes %s: %v", path, err))
			continue
		}
		issues = append(issues, validateActorTextClaimTerms(
			"release notes "+path,
			string(raw),
			manifest.RequiredNonclaimTerms,
			manifest.RequiredNonclaims,
			manifest.ForbiddenClaims,
		)...)
		text := normalizeActorText(string(raw))
		for _, req := range manifest.RequiredCapabilities {
			for _, term := range req.ReleaseNoteTerms {
				if !strings.Contains(text, normalizeActorText(term)) {
					issues = append(issues, fmt.Sprintf(
						"release notes %s missing required actor release note term %q",
						path,
						term,
					))
				}
			}
		}
	}
	return issues
}

func resolveMaybeRelativePath(root, path string) string {
	if filepath.IsAbs(path) {
		return path
	}
	return filepath.Join(root, filepath.FromSlash(path))
}

func validateActorTextClaims(
	label string,
	text string,
	requiredNonclaims []string,
	terms []string,
	forbiddenClaims []string,
) []string {
	var issues []string
	normalized := normalizeActorText(text)
	for _, phrase := range requiredNonclaims {
		if !strings.Contains(normalized, normalizeActorText(phrase)) {
			issues = append(issues, fmt.Sprintf("%s missing required nonclaim phrase %q", label, phrase))
		}
	}
	issues = append(issues, validateActorTextClaimTerms(
		label,
		text,
		terms,
		requiredNonclaims,
		forbiddenClaims,
	)...)
	return issues
}

func validateActorTextClaimTerms(
	label string,
	text string,
	terms []string,
	allowedNonclaims []string,
	forbiddenClaims []string,
) []string {
	var issues []string
	normalized := normalizeActorText(text)
	for _, term := range terms {
		if !strings.Contains(normalized, normalizeActorText(term)) {
			issues = append(issues, fmt.Sprintf("%s missing required nonclaim term %q", label, term))
		}
	}
	issues = append(issues, validateNoForbiddenActorPromotions(
		label,
		text,
		allowedNonclaims,
		forbiddenClaims,
	)...)
	return issues
}

func validateNoForbiddenActorPromotions(
	label string,
	text string,
	allowedNonclaims []string,
	forbiddenClaims []string,
) []string {
	var issues []string
	for _, chunk := range splitActorClaimText(text) {
		normalized := normalizeActorText(chunk)
		for _, allowed := range allowedNonclaims {
			normalized = strings.ReplaceAll(normalized, normalizeActorText(allowed), " ")
		}
		normalized = normalizeActorText(normalized)
		if normalized == "" || actorTextIsNonclaimContext(normalized) {
			continue
		}
		for _, forbidden := range forbiddenClaims {
			forbiddenText := normalizeActorText(forbidden)
			if forbiddenText == "" {
				continue
			}
			if strings.Contains(normalized, forbiddenText) {
				issues = append(issues, fmt.Sprintf("%s forbidden actor promotion claim %q", label, forbidden))
			}
		}
	}
	return issues
}

func splitActorClaimText(text string) []string {
	chunks := strings.FieldsFunc(text, func(r rune) bool {
		switch r {
		case '.', ';', '!', '?':
			return true
		default:
			return false
		}
	})
	if len(chunks) == 0 {
		return []string{text}
	}
	return chunks
}

func actorTextIsNonclaimContext(normalized string) bool {
	if strings.HasPrefix(normalized, "no ") || strings.Contains(normalized, " no ") {
		return true
	}
	for _, marker := range []string{
		"does not claim",
		"do not claim",
		"does not provide",
		"not claim",
		"not claimed",
		"must not claim",
		"without claiming",
	} {
		if strings.Contains(normalized, marker) {
			return true
		}
	}
	return false
}

func validateCapabilities(
	root string,
	capabilities []actorCapability,
	forbiddenClaims []string,
	validatorIDs map[string]bool,
	required []requiredCapabilityContract,
) []string {
	if len(capabilities) == 0 {
		return []string{"capabilities is required"}
	}
	requiredByID := map[string]requiredCapabilityContract{}
	for _, req := range required {
		requiredByID[req.ID] = req
	}
	var issues []string
	byID := map[string]actorCapability{}
	for _, cap := range capabilities {
		id := strings.TrimSpace(cap.ID)
		if id == "" {
			issues = append(issues, "capability id is required")
			continue
		}
		if _, ok := byID[id]; ok {
			issues = append(issues, fmt.Sprintf("duplicate capability %s", id))
		}
		byID[id] = cap
		issues = append(issues, validateCapability(root, cap, forbiddenClaims, validatorIDs)...)
	}
	for _, req := range required {
		cap, ok := byID[req.ID]
		if !ok {
			issues = append(issues, fmt.Sprintf("missing required capability %s", req.ID))
			continue
		}
		issues = append(issues, validateCapabilityContract(cap, req)...)
	}
	return issues
}

func validateReleaseContracts(
	root string,
	manifest actorCapabilityManifest,
	validatorIDs map[string]bool,
) []string {
	if len(manifest.ContractRefs) == 0 {
		return []string{"contract_refs is required"}
	}
	capabilitiesByID := map[string]actorCapability{}
	for _, cap := range manifest.Capabilities {
		capabilitiesByID[cap.ID] = cap
	}
	gatePaths := map[string]bool{}
	for _, ref := range manifest.GateRefs {
		gatePaths[ref.Path] = true
	}
	var issues []string
	for _, ref := range manifest.ContractRefs {
		raw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(ref.Path)))
		if err != nil {
			issues = append(issues, fmt.Sprintf("contract %s: %v", ref.Path, err))
			continue
		}
		issues = append(issues, validateReleaseContractRaw(
			ref,
			raw,
			manifest,
			capabilitiesByID,
			validatorIDs,
			gatePaths,
		)...)
	}
	return issues
}

func validateReleaseContractRaw(
	ref releaseContractRef,
	raw []byte,
	manifest actorCapabilityManifest,
	capabilitiesByID map[string]actorCapability,
	validatorIDs map[string]bool,
	gatePaths map[string]bool,
) []string {
	var header struct {
		Schema string `json:"schema"`
	}
	if err := json.Unmarshal(raw, &header); err != nil {
		return []string{fmt.Sprintf("contract %s: %v", ref.Path, err)}
	}
	switch header.Schema {
	case actorReleaseContractSchemaV1:
		var contract actorReleaseContract
		if err := decodeStrictActorCapabilities(raw, &contract); err != nil {
			return []string{fmt.Sprintf("contract %s: %v", ref.Path, err)}
		}
		return validateReleaseContract(
			ref,
			contract,
			capabilitiesByID,
			validatorIDs,
			gatePaths,
			manifest.ForbiddenClaims,
		)
	case gatecontract.SchemaV1:
		contract, err := gatecontract.Decode(raw)
		if err != nil {
			return []string{fmt.Sprintf("contract %s: %v", ref.Path, err)}
		}
		return validateGateReleaseContract(
			ref,
			contract,
			capabilitiesByID,
			validatorIDs,
			gatePaths,
			manifest.RequiredNonclaimTerms,
			manifest.ForbiddenClaims,
		)
	case "":
		return []string{fmt.Sprintf("contract %s schema is required", ref.Path)}
	default:
		return []string{fmt.Sprintf(
			"contract %s schema is %q, want %s or %s",
			ref.Path,
			header.Schema,
			actorReleaseContractSchemaV1,
			gatecontract.SchemaV1,
		)}
	}
}

func validateReleaseContract(
	ref releaseContractRef,
	contract actorReleaseContract,
	capabilitiesByID map[string]actorCapability,
	validatorIDs map[string]bool,
	gatePaths map[string]bool,
	forbiddenClaims []string,
) []string {
	var issues []string
	capability, ok := capabilitiesByID[ref.CapabilityID]
	issues = append(issues, validateReleaseContractIdentity(ref, contract, ok)...)
	if !ok {
		return issues
	}
	if ref.TargetCheck {
		issues = append(issues, validateReleaseContractTarget(ref, contract, capability)...)
	}
	if ref.ClaimCheck {
		issues = append(issues, validateReleaseContractClaims(
			ref,
			contract,
			capability,
			forbiddenClaims,
		)...)
	}
	if ref.NonclaimCheck {
		issues = append(issues, validateReleaseContractNonclaims(ref, contract, capability)...)
	}
	if ref.ValidatorCheck {
		issues = append(issues, validateReleaseContractValidators(
			ref,
			contract,
			capability,
			validatorIDs,
		)...)
	}
	issues = append(issues, validateReleaseContractReportRefs(ref, contract, gatePaths)...)
	return issues
}

func validateReleaseContractIdentity(
	ref releaseContractRef,
	contract actorReleaseContract,
	capabilityFound bool,
) []string {
	var issues []string
	if contract.Schema != actorReleaseContractSchemaV1 {
		issues = append(issues, fmt.Sprintf(
			"contract %s schema is %q, want %s",
			ref.Path,
			contract.Schema,
			actorReleaseContractSchemaV1,
		))
	}
	if contract.CapabilityID != ref.CapabilityID {
		issues = append(issues, fmt.Sprintf(
			"contract %s capability_id = %q, want %q",
			ref.Path,
			contract.CapabilityID,
			ref.CapabilityID,
		))
	}
	if !capabilityFound {
		issues = append(issues, fmt.Sprintf(
			"contract %s capability %s not found in manifest",
			ref.Path,
			ref.CapabilityID,
		))
	}
	return issues
}

func validateReleaseContractTarget(
	ref releaseContractRef,
	contract actorReleaseContract,
	capability actorCapability,
) []string {
	var issues []string
	if !stringInSet(contract.Target, capability.SupportedTargets) {
		issues = append(issues, fmt.Sprintf(
			"contract %s target = %q, want one of %v",
			ref.Path,
			contract.Target,
			capability.SupportedTargets,
		))
	}
	if contract.Scope != "" && contract.Scope != contract.Target {
		issues = append(issues, fmt.Sprintf(
			"contract %s scope = %q, want target %q",
			ref.Path,
			contract.Scope,
			contract.Target,
		))
	}
	return issues
}

func validateReleaseContractClaims(
	ref releaseContractRef,
	contract actorReleaseContract,
	capability actorCapability,
	forbiddenClaims []string,
) []string {
	var issues []string
	for _, claim := range contract.Claims {
		if !normalizedStringInSet(claim, capability.Claims) {
			issues = append(issues, fmt.Sprintf(
				"contract %s claim %q is not declared by capability %s",
				ref.Path,
				claim,
				capability.ID,
			))
		}
	}
	issues = append(issues, validateNoForbiddenActorPromotions(
		"contract "+ref.Path,
		strings.Join(contract.Claims, "\n"),
		capability.Nonclaims,
		forbiddenClaims,
	)...)
	return issues
}

func validateReleaseContractNonclaims(
	ref releaseContractRef,
	contract actorReleaseContract,
	capability actorCapability,
) []string {
	var issues []string
	for _, nonclaim := range capability.Nonclaims {
		if !normalizedStringInSet(nonclaim, contract.Nonclaims) {
			issues = append(issues, fmt.Sprintf(
				"contract %s missing capability nonclaim %q",
				ref.Path,
				nonclaim,
			))
		}
	}
	return issues
}

func validateReleaseContractValidators(
	ref releaseContractRef,
	contract actorReleaseContract,
	capability actorCapability,
	validatorIDs map[string]bool,
) []string {
	var issues []string
	for _, validator := range contract.Validators {
		if !validatorIDs[validator] {
			issues = append(issues, fmt.Sprintf(
				"contract %s validator %s is not declared in validator_refs",
				ref.Path,
				validator,
			))
		}
	}
	for _, validator := range capability.ValidatorRefs {
		if !stringInSet(validator, contract.Validators) {
			issues = append(issues, fmt.Sprintf(
				"contract %s missing capability validator %s",
				ref.Path,
				validator,
			))
		}
	}
	return issues
}

func validateReleaseContractReportRefs(
	ref releaseContractRef,
	contract actorReleaseContract,
	gatePaths map[string]bool,
) []string {
	var issues []string
	for _, report := range ref.RequiredReports {
		if !stringInSet(report, contract.Reports) {
			issues = append(issues, fmt.Sprintf(
				"contract %s missing required report %s",
				ref.Path,
				report,
			))
		}
	}
	for _, gateRef := range ref.RequiredGateRefs {
		if !stringInSet(gateRef, contract.GateRefs) {
			issues = append(issues, fmt.Sprintf(
				"contract %s missing required gate_ref %s",
				ref.Path,
				gateRef,
			))
		}
		if !gatePaths[gateRef] {
			issues = append(issues, fmt.Sprintf(
				"contract %s required gate_ref %s is not declared in manifest gate_refs",
				ref.Path,
				gateRef,
			))
		}
	}
	return issues
}

func validateGateReleaseContract(
	ref releaseContractRef,
	contract gatecontract.Contract,
	capabilitiesByID map[string]actorCapability,
	validatorIDs map[string]bool,
	gatePaths map[string]bool,
	requiredNonclaimTerms []string,
	forbiddenClaims []string,
) []string {
	var issues []string
	capability, ok := capabilitiesByID[ref.CapabilityID]
	if !ok {
		issues = append(issues, fmt.Sprintf(
			"contract %s capability %s not found in manifest",
			ref.Path,
			ref.CapabilityID,
		))
		return issues
	}
	if ref.TargetCheck && !scopeMatchesSupportedTarget(contract.Scope, capability.SupportedTargets) {
		issues = append(issues, fmt.Sprintf(
			"contract %s scope = %q, want one of targets %v",
			ref.Path,
			contract.Scope,
			capability.SupportedTargets,
		))
	}
	claimStatements := gateContractClaimStatements(contract.Claims)
	if ref.ClaimCheck {
		for _, claim := range capability.Claims {
			if !normalizedTextInAny(claim, claimStatements) {
				issues = append(issues, fmt.Sprintf(
					"contract %s missing capability claim %q",
					ref.Path,
					claim,
				))
			}
		}
		issues = append(issues, validateNoForbiddenActorPromotions(
			"contract "+ref.Path,
			strings.Join(claimStatements, "\n"),
			capability.Nonclaims,
			forbiddenClaims,
		)...)
	}
	if ref.NonclaimCheck {
		issues = append(issues, validateActorTextClaimTerms(
			"contract "+ref.Path,
			strings.Join(gateContractNonclaimStatements(contract.Nonclaims), "\n"),
			requiredNonclaimTerms,
			capability.Nonclaims,
			forbiddenClaims,
		)...)
	}
	if ref.ValidatorCheck && !gateContractHasCapabilityValidator(contract, capability, validatorIDs) {
		issues = append(issues, fmt.Sprintf(
			"contract %s missing a manifest-declared validator for capability %s",
			ref.Path,
			capability.ID,
		))
	}
	reportPaths := gateContractReportPaths(contract.RequiredReports)
	for _, report := range ref.RequiredReports {
		if !reportPaths[report] {
			issues = append(issues, fmt.Sprintf(
				"contract %s missing required report %s",
				ref.Path,
				report,
			))
		}
	}
	for _, gateRef := range ref.RequiredGateRefs {
		if !gateContractUsesGateRef(contract, gateRef) {
			issues = append(issues, fmt.Sprintf(
				"contract %s missing required gate_ref %s",
				ref.Path,
				gateRef,
			))
		}
		if !gatePaths[gateRef] {
			issues = append(issues, fmt.Sprintf(
				"contract %s required gate_ref %s is not declared in manifest gate_refs",
				ref.Path,
				gateRef,
			))
		}
	}
	return issues
}

func scopeMatchesSupportedTarget(scope string, targets []string) bool {
	normalizedScope := normalizeActorText(scope)
	for _, target := range targets {
		normalizedTarget := normalizeActorText(target)
		if normalizedTarget != "" && strings.Contains(normalizedScope, normalizedTarget) {
			return true
		}
	}
	return false
}

func gateContractClaimStatements(claims []gatecontract.Claim) []string {
	statements := make([]string, 0, len(claims))
	for _, claim := range claims {
		statements = append(statements, claim.Statement)
	}
	return statements
}

func gateContractNonclaimStatements(nonclaims []gatecontract.Nonclaim) []string {
	statements := make([]string, 0, len(nonclaims))
	for _, nonclaim := range nonclaims {
		statements = append(statements, nonclaim.Statement)
	}
	return statements
}

func normalizedTextInAny(value string, candidates []string) bool {
	normalized := normalizeActorText(value)
	if normalized == "" {
		return false
	}
	for _, candidate := range candidates {
		normalizedCandidate := normalizeActorText(candidate)
		if normalizedCandidate == normalized ||
			strings.Contains(normalizedCandidate, normalized) ||
			strings.Contains(normalized, normalizedCandidate) {
			return true
		}
	}
	return false
}

func gateContractHasCapabilityValidator(
	contract gatecontract.Contract,
	cap actorCapability,
	validatorIDs map[string]bool,
) bool {
	contractValidatorIDs := map[string]bool{}
	for _, validator := range contract.Validators {
		contractValidatorIDs[validator.ID] = true
	}
	for _, report := range contract.RequiredReports {
		contractValidatorIDs[report.Validator] = true
	}
	for _, step := range contract.Steps {
		for _, validatorRef := range step.ValidatorRefs {
			contractValidatorIDs[validatorRef] = true
		}
	}
	for _, validatorRef := range cap.ValidatorRefs {
		if validatorIDs[validatorRef] && contractValidatorIDs[validatorRef] {
			return true
		}
	}
	return len(cap.ValidatorRefs) == 0
}

func gateContractReportPaths(reports []gatecontract.RequiredReport) map[string]bool {
	paths := map[string]bool{}
	for _, report := range reports {
		paths[report.Path] = true
	}
	return paths
}

func gateContractUsesGateRef(contract gatecontract.Contract, gateRef string) bool {
	if contract.Entrypoint == gateRef {
		return true
	}
	for _, step := range contract.Steps {
		if strings.Contains(step.Command, gateRef) {
			return true
		}
	}
	return false
}

func validateCapability(
	root string,
	cap actorCapability,
	forbiddenClaims []string,
	validatorIDs map[string]bool,
) []string {
	var issues []string
	switch cap.Status {
	case "current_scoped":
		if len(cap.SupportedTargets) == 0 {
			issues = append(issues, fmt.Sprintf(
				"capability %s supported_targets are required for current_scoped",
				cap.ID,
			))
		}
		if len(cap.Claims) == 0 {
			issues = append(issues, fmt.Sprintf(
				"capability %s claims are required for current_scoped",
				cap.ID,
			))
		}
		if len(cap.Nonclaims) == 0 {
			issues = append(issues, fmt.Sprintf(
				"capability %s nonclaims are required for current_scoped",
				cap.ID,
			))
		}
		if len(cap.EvidenceRefs) == 0 {
			issues = append(issues, fmt.Sprintf(
				"capability %s evidence_refs are required for current_scoped",
				cap.ID,
			))
		}
		if len(cap.ValidatorRefs) == 0 {
			issues = append(issues, fmt.Sprintf(
				"capability %s validator_refs are required for current_scoped",
				cap.ID,
			))
		}
		if len(cap.DocsRefs) == 0 {
			issues = append(issues, fmt.Sprintf(
				"capability %s docs_refs are required for current_scoped",
				cap.ID,
			))
		}
	case "blocked":
		if len(cap.Claims) != 0 {
			issues = append(issues, fmt.Sprintf("blocked capability %s must not carry claims", cap.ID))
		}
		if len(cap.PromotionRequirements) == 0 {
			issues = append(issues, fmt.Sprintf(
				"blocked capability %s promotion_requirements are required",
				cap.ID,
			))
		}
	default:
		issues = append(issues, fmt.Sprintf(
			"capability %s status is %q, want current_scoped or blocked",
			cap.ID,
			cap.Status,
		))
	}
	issues = append(issues, validateCapabilityRefs(root, cap)...)
	issues = append(issues, validateCapabilityValidatorRefs(cap, validatorIDs)...)
	issues = append(issues, rejectForbiddenCapabilityClaims(cap, forbiddenClaims)...)
	return issues
}

func validateCapabilityContract(cap actorCapability, req requiredCapabilityContract) []string {
	var issues []string
	if cap.Status != req.Status {
		issues = append(issues, fmt.Sprintf(
			"%s status = %q, want %q",
			cap.ID,
			cap.Status,
			req.Status,
		))
	}
	if !sameStringSet(cap.SupportedTargets, req.SupportedTargets) {
		issues = append(issues, fmt.Sprintf(
			"%s supported_targets = %v, want %v",
			cap.ID,
			cap.SupportedTargets,
			req.SupportedTargets,
		))
	}
	transport := normalizeActorText(cap.Transport)
	for _, term := range req.RequiredTransportTerms {
		if !strings.Contains(transport, normalizeActorText(term)) {
			issues = append(issues, fmt.Sprintf("%s transport missing required term %q", cap.ID, term))
		}
	}
	return issues
}

func validateCapabilityRefs(root string, cap actorCapability) []string {
	var issues []string
	for _, ref := range append(append([]string{}, cap.EvidenceRefs...), cap.DocsRefs...) {
		if err := validateRelativeSlashPath(ref); err != nil {
			issues = append(issues, fmt.Sprintf("capability %s ref %s: %v", cap.ID, ref, err))
			continue
		}
		if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(ref))); err != nil {
			issues = append(issues, fmt.Sprintf("capability %s ref %s: %v", cap.ID, ref, err))
		}
	}
	return issues
}

func validateCapabilityValidatorRefs(
	cap actorCapability,
	validatorIDs map[string]bool,
) []string {
	var issues []string
	for _, ref := range cap.ValidatorRefs {
		if !validatorIDs[ref] {
			issues = append(issues, fmt.Sprintf(
				"capability %s validator_ref %s is not declared in validator_refs",
				cap.ID,
				ref,
			))
		}
	}
	return issues
}

func rejectForbiddenCapabilityClaims(cap actorCapability, forbiddenClaims []string) []string {
	var issues []string
	for _, claim := range cap.Claims {
		normalizedClaim := normalizeActorText(claim)
		for _, forbidden := range forbiddenClaims {
			normalizedForbidden := normalizeActorText(forbidden)
			if normalizedForbidden != "" && strings.Contains(normalizedClaim, normalizedForbidden) {
				issues = append(issues, fmt.Sprintf(
					"capability %s forbidden actor claim %q mentions %q",
					cap.ID,
					claim,
					forbidden,
				))
			}
		}
	}
	return issues
}

func sameStringSet(got, want []string) bool {
	if len(got) != len(want) {
		return false
	}
	seen := map[string]int{}
	for _, value := range got {
		seen[value]++
	}
	for _, value := range want {
		seen[value]--
	}
	for _, count := range seen {
		if count != 0 {
			return false
		}
	}
	return true
}

func hasDuplicateStrings(values []string) bool {
	seen := map[string]bool{}
	for _, value := range values {
		if seen[value] {
			return true
		}
		seen[value] = true
	}
	return false
}

func stringInSet(value string, set []string) bool {
	for _, candidate := range set {
		if value == candidate {
			return true
		}
	}
	return false
}

func normalizedStringInSet(value string, set []string) bool {
	normalized := normalizeActorText(value)
	for _, candidate := range set {
		if normalized == normalizeActorText(candidate) {
			return true
		}
	}
	return false
}

func stringRefs(paths []string) []manifestRef {
	refs := make([]manifestRef, 0, len(paths))
	for _, path := range paths {
		refs = append(refs, manifestRef{ID: path, Path: path})
	}
	return refs
}

func normalizeActorText(text string) string {
	mapped := strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return unicode.ToLower(r)
		}
		return ' '
	}, text)
	return strings.Join(strings.Fields(mapped), " ")
}
