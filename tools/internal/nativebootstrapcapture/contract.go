package nativebootstrapcapture

import (
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

const (
	MaxContractBytes = 16 << 20
	maxSources       = 4096
	maxAggregateSize = uint64(68_719_476_736)
)

type SourceLock struct {
	Schema        string      `json:"schema"`
	SchemaVersion int         `json:"schema_version"`
	Rows          []SourceRow `json:"rows"`
}

type SourceRow struct {
	SourceID                string   `json:"source_id"`
	Kind                    string   `json:"kind"`
	Project                 string   `json:"project"`
	Version                 string   `json:"version"`
	Filename                string   `json:"filename"`
	InitialURL              string   `json:"initial_url"`
	RedirectStatuses        []int    `json:"redirect_statuses"`
	TerminalHost            string   `json:"terminal_host"`
	TerminalNormalizedPath  string   `json:"terminal_normalized_path"`
	ExpectedSize            uint64   `json:"expected_size"`
	SHA256                  string   `json:"sha256"`
	AuthenticationMode      string   `json:"authentication_mode"`
	AuthenticationObjects   []string `json:"authentication_objects"`
	IndexURL                *string  `json:"index_url"`
	SelectedRowSize         *uint64  `json:"selected_row_size"`
	SelectedRowSHA256       *string  `json:"selected_row_sha256"`
	VCSRepository           *string  `json:"vcs_repository"`
	VCSRef                  *string  `json:"vcs_ref"`
	TagObject               *string  `json:"tag_object"`
	PeeledCommit            *string  `json:"peeled_commit"`
	Tree                    *string  `json:"tree"`
	VerificationLevel       string   `json:"verification_level"`
	DirectConsumers         []string `json:"direct_consumers"`
	InvalidationDescendants []string `json:"invalidation_descendants"`
}

type CapabilityReceipt struct {
	Schema               string            `json:"schema"`
	CapabilityID         string            `json:"capability_id"`
	LeaseID              string            `json:"lease_id"`
	AttemptID            string            `json:"attempt_id"`
	Profile              string            `json:"profile"`
	IssuedAt             string            `json:"issued_at"`
	ExpiresAt            string            `json:"expires_at"`
	SingleAttempt        bool              `json:"single_attempt"`
	CredentialNames      []string          `json:"credential_names"`
	AuthorizationClasses []string          `json:"authorization_classes"`
	ReceiptSHA256        string            `json:"receipt_sha256"`
	Fixture              bool              `json:"fixture"`
	Binding              CapabilityBinding `json:"binding"`
}

type CapabilityBinding struct {
	SiteID               string `json:"site_id"`
	ProxyURL             string `json:"proxy_url"`
	DestinationSetSHA256 string `json:"destination_set_sha256"`
}

type AuthenticationMatrix struct {
	Schema string              `json:"schema"`
	Rows   []AuthenticationRow `json:"rows"`
}

type AuthenticationRow struct {
	SourceID     string   `json:"source_id"`
	Mode         string   `json:"mode"`
	ObjectSHA256 []string `json:"object_sha256"`
	Verdict      string   `json:"verdict"`
}

type CaptureReceipt struct {
	Schema                   string           `json:"schema"`
	SiteID                   string           `json:"site_id"`
	LeaseID                  string           `json:"lease_id"`
	AttemptID                string           `json:"attempt_id"`
	CapabilityID             string           `json:"capability_id"`
	CapabilityReceiptSHA256  string           `json:"capability_receipt_sha256"`
	SourceLockSHA256         string           `json:"source_lock_sha256"`
	AuthenticationMatrixHash string           `json:"authentication_matrix_sha256"`
	ProxyOnly                bool             `json:"proxy_only"`
	SingleAttempt            bool             `json:"single_attempt"`
	Fixture                  bool             `json:"fixture"`
	Rows                     []CapturedSource `json:"rows"`
}

type CapturedSource struct {
	SourceID              string `json:"source_id"`
	Bytes                 uint64 `json:"bytes"`
	SHA256                string `json:"sha256"`
	CASPath               string `json:"cas_path"`
	AuthenticationVerdict string `json:"authentication_verdict"`
}

type PairResult struct {
	Schema            string   `json:"schema"`
	Verdict           string   `json:"verdict"`
	PromotionEligible bool     `json:"promotion_eligible"`
	SourceIDs         []string `json:"source_ids"`
	IntelReceiptHash  string   `json:"intel_receipt_sha256"`
	AMDReceiptHash    string   `json:"amd_receipt_sha256"`
}

func LoadStrictJSON(path string, destination any, limit int64) error {
	if err := rejectSymlinkAncestors(filepath.Dir(path)); err != nil {
		return err
	}
	info, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() || info.Mode()&os.ModeSymlink != 0 || info.Size() < 1 || info.Size() > limit {
		return fmt.Errorf("CONTRACT_FILE_IDENTITY_INVALID: %s", path)
	}
	payload, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if err := rejectDuplicateKeys(payload); err != nil {
		return err
	}
	if _, ok := destination.(*SourceLock); ok {
		if err := requireSourceLockShape(payload); err != nil {
			return err
		}
	}
	decoder := json.NewDecoder(bytes.NewReader(payload))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(destination); err != nil {
		return fmt.Errorf("STRICT_JSON_INVALID: %w", err)
	}
	if err := decoder.Decode(new(any)); !errors.Is(err, io.EOF) {
		return fmt.Errorf("STRICT_JSON_TRAILING_DATA")
	}
	return nil
}

func requireSourceLockShape(payload []byte) error {
	var root map[string]json.RawMessage
	if err := json.Unmarshal(payload, &root); err != nil {
		return err
	}
	for _, key := range []string{"schema", "schema_version", "rows"} {
		if _, exists := root[key]; !exists {
			return fmt.Errorf("SOURCE_LOCK_FIELD_OMITTED: %s", key)
		}
	}
	var rows []map[string]json.RawMessage
	if err := json.Unmarshal(root["rows"], &rows); err != nil {
		return fmt.Errorf("SOURCE_LOCK_ROWS_INVALID: %w", err)
	}
	required := []string{
		"source_id", "kind", "project", "version", "filename", "initial_url",
		"redirect_statuses", "terminal_host", "terminal_normalized_path", "expected_size",
		"sha256", "authentication_mode", "authentication_objects", "index_url",
		"selected_row_size", "selected_row_sha256", "vcs_repository", "vcs_ref",
		"tag_object", "peeled_commit", "tree", "verification_level", "direct_consumers",
		"invalidation_descendants",
	}
	for index, row := range rows {
		for _, key := range required {
			if _, exists := row[key]; !exists {
				return fmt.Errorf("SOURCE_ROW_FIELD_OMITTED: %d:%s", index, key)
			}
		}
	}
	return nil
}

func rejectDuplicateKeys(payload []byte) error {
	decoder := json.NewDecoder(bytes.NewReader(payload))
	decoder.UseNumber()
	var walk func() error
	walk = func() error {
		token, err := decoder.Token()
		if err != nil {
			return err
		}
		delimiter, ok := token.(json.Delim)
		if !ok {
			return nil
		}
		switch delimiter {
		case '{':
			seen := map[string]struct{}{}
			for decoder.More() {
				keyToken, err := decoder.Token()
				if err != nil {
					return err
				}
				key, ok := keyToken.(string)
				if !ok {
					return fmt.Errorf("STRICT_JSON_OBJECT_KEY_INVALID")
				}
				if _, exists := seen[key]; exists {
					return fmt.Errorf("STRICT_JSON_DUPLICATE_KEY: %s", key)
				}
				seen[key] = struct{}{}
				if err := walk(); err != nil {
					return err
				}
			}
			_, err = decoder.Token()
			return err
		case '[':
			for decoder.More() {
				if err := walk(); err != nil {
					return err
				}
			}
			_, err = decoder.Token()
			return err
		default:
			return fmt.Errorf("STRICT_JSON_DELIMITER_INVALID")
		}
	}
	if err := walk(); err != nil {
		return err
	}
	if _, err := decoder.Token(); !errors.Is(err, io.EOF) {
		return fmt.Errorf("STRICT_JSON_TRAILING_DATA")
	}
	return nil
}

func isSHA256(value string) bool {
	decoded, err := hex.DecodeString(value)
	return err == nil && len(decoded) == sha256.Size && value == strings.ToLower(value)
}

func ValidateSourceLock(lock SourceLock) error {
	if lock.Schema != "tetra.release.native-bootstrap-source-lock.v2" || lock.SchemaVersion != 2 {
		return fmt.Errorf("SOURCE_LOCK_IDENTITY_MISMATCH")
	}
	if len(lock.Rows) < 1 || len(lock.Rows) > maxSources {
		return fmt.Errorf("SOURCE_LOCK_ROW_COUNT_INVALID")
	}
	seen := map[string]struct{}{}
	var aggregate uint64
	for index, row := range lock.Rows {
		if row.SourceID == "" || row.Kind == "" || row.Project == "" || row.Version == "" || row.Filename == "" {
			return fmt.Errorf("SOURCE_ROW_REQUIRED_FIELD_MISSING: %d", index)
		}
		if _, exists := seen[row.SourceID]; exists {
			return fmt.Errorf("SOURCE_ID_DUPLICATE: %s", row.SourceID)
		}
		seen[row.SourceID] = struct{}{}
		if filepath.Base(row.Filename) != row.Filename || row.Filename == "." || row.Filename == ".." || strings.ContainsAny(row.Filename, "/\\\x00") {
			return fmt.Errorf("SOURCE_FILENAME_INVALID: %s", row.SourceID)
		}
		parsed, err := url.Parse(row.InitialURL)
		if err != nil || parsed.Scheme != "https" || parsed.User != nil || parsed.Fragment != "" {
			return fmt.Errorf("SOURCE_URL_INVALID: %s", row.SourceID)
		}
		if parsed.Hostname() == "" || row.TerminalHost == "" || !strings.HasPrefix(row.TerminalNormalizedPath, "/") {
			return fmt.Errorf("SOURCE_TERMINAL_IDENTITY_INVALID: %s", row.SourceID)
		}
		if row.ExpectedSize < 1 || row.ExpectedSize > maxAggregateSize || aggregate > maxAggregateSize-row.ExpectedSize || !isSHA256(row.SHA256) {
			return fmt.Errorf("SOURCE_CONTENT_IDENTITY_INVALID: %s", row.SourceID)
		}
		aggregate += row.ExpectedSize
		if row.AuthenticationMode == "" || len(row.AuthenticationObjects) == 0 {
			return fmt.Errorf("SOURCE_AUTHENTICATION_ABSENT: %s", row.SourceID)
		}
		if row.VerificationLevel != "UPSTREAM_IDENTITY_VERIFIED" && row.VerificationLevel != "AUDIT_BYTES_VERIFIED" && row.VerificationLevel != "V1_000A_AUTHENTICATED" {
			return fmt.Errorf("SOURCE_VERIFICATION_LEVEL_INVALID: %s", row.SourceID)
		}
		if len(row.DirectConsumers) == 0 || len(row.InvalidationDescendants) == 0 {
			return fmt.Errorf("SOURCE_CAUSAL_CLOSURE_ABSENT: %s", row.SourceID)
		}
		if row.VerificationLevel != "V1_000A_AUTHENTICATED" {
			return fmt.Errorf("SOURCE_NOT_CONSUMABLE: %s", row.SourceID)
		}
		if len(row.RedirectStatuses) > 3 {
			return fmt.Errorf("SOURCE_REDIRECT_LIMIT_EXCEEDED: %s", row.SourceID)
		}
		for _, status := range row.RedirectStatuses {
			if status != 301 && status != 302 && status != 303 && status != 307 && status != 308 {
				return fmt.Errorf("SOURCE_REDIRECT_STATUS_INVALID: %s", row.SourceID)
			}
		}
	}
	return nil
}

// DestinationSetSHA256 binds the ordered literal acquisition preimage used by
// the external lease authority. It intentionally excludes transport
// observations and downstream ownership metadata.
func DestinationSetSHA256(lock SourceLock) string {
	type destinationRow struct {
		SourceID               string   `json:"source_id"`
		Kind                   string   `json:"kind"`
		Project                string   `json:"project"`
		Version                string   `json:"version"`
		Filename               string   `json:"filename"`
		InitialURL             string   `json:"initial_url"`
		RedirectStatuses       []int    `json:"redirect_statuses"`
		TerminalHost           string   `json:"terminal_host"`
		TerminalNormalizedPath string   `json:"terminal_normalized_path"`
		ExpectedSize           uint64   `json:"expected_size"`
		SHA256                 string   `json:"sha256"`
		AuthenticationMode     string   `json:"authentication_mode"`
		AuthenticationObjects  []string `json:"authentication_objects"`
		IndexURL               *string  `json:"index_url"`
		SelectedRowSize        *uint64  `json:"selected_row_size"`
		SelectedRowSHA256      *string  `json:"selected_row_sha256"`
		VCSRepository          *string  `json:"vcs_repository"`
		VCSRef                 *string  `json:"vcs_ref"`
		TagObject              *string  `json:"tag_object"`
		PeeledCommit           *string  `json:"peeled_commit"`
		Tree                   *string  `json:"tree"`
	}
	rows := make([]destinationRow, 0, len(lock.Rows))
	for _, row := range lock.Rows {
		rows = append(rows, destinationRow{
			SourceID: row.SourceID, Kind: row.Kind, Project: row.Project,
			Version: row.Version, Filename: row.Filename, InitialURL: row.InitialURL,
			RedirectStatuses: row.RedirectStatuses, TerminalHost: row.TerminalHost,
			TerminalNormalizedPath: row.TerminalNormalizedPath,
			ExpectedSize:           row.ExpectedSize, SHA256: row.SHA256,
			AuthenticationMode:    row.AuthenticationMode,
			AuthenticationObjects: row.AuthenticationObjects,
			IndexURL:              row.IndexURL, SelectedRowSize: row.SelectedRowSize,
			SelectedRowSHA256: row.SelectedRowSHA256,
			VCSRepository:     row.VCSRepository, VCSRef: row.VCSRef,
			TagObject: row.TagObject, PeeledCommit: row.PeeledCommit, Tree: row.Tree,
		})
	}
	payload, _ := json.Marshal(struct {
		Schema string           `json:"schema"`
		Rows   []destinationRow `json:"rows"`
	}{Schema: "tetra.native-source-acquisition-preimage.v1", Rows: rows})
	sum := sha256.Sum256(payload)
	return hex.EncodeToString(sum[:])
}

// CapabilityReceiptSHA256 is the self-binding digest with receipt_sha256
// replaced by the empty string. The exact containing file is bound separately
// by CaptureReceipt.CapabilityReceiptSHA256.
func CapabilityReceiptSHA256(receipt CapabilityReceipt) string {
	receipt.ReceiptSHA256 = ""
	payload, _ := json.Marshal(receipt)
	sum := sha256.Sum256(append([]byte("tetra.external-capability-receipt.v1\x00"), payload...))
	return hex.EncodeToString(sum[:])
}

func ValidateCapability(receipt CapabilityReceipt, expectedSite, expectedDestinationSet string, now time.Time) error {
	if receipt.Schema != "tetra.external-capability-receipt.v1" || receipt.CapabilityID != "CAP-NATIVE-SOURCE-CAPTURE-V1" {
		return fmt.Errorf("CAPABILITY_IDENTITY_MISMATCH")
	}
	if receipt.Binding.SiteID != expectedSite || receipt.LeaseID == "" || receipt.AttemptID == "" || receipt.Profile != "native-source-capture-v1" {
		return fmt.Errorf("CAPABILITY_PROFILE_MISMATCH")
	}
	if !receipt.SingleAttempt || len(receipt.CredentialNames) != 0 || len(receipt.AuthorizationClasses) != 1 || receipt.AuthorizationClasses[0] != "external-network-read" {
		return fmt.Errorf("CAPABILITY_SCOPE_INVALID")
	}
	proxy, err := url.Parse(receipt.Binding.ProxyURL)
	if err != nil || (proxy.Scheme != "http" && proxy.Scheme != "https") || proxy.Hostname() == "" || proxy.User != nil {
		return fmt.Errorf("CAPABILITY_PROXY_INVALID")
	}
	issued, issueErr := time.Parse(time.RFC3339, receipt.IssuedAt)
	expires, expiryErr := time.Parse(time.RFC3339, receipt.ExpiresAt)
	if issueErr != nil || expiryErr != nil || !expires.After(issued) || (!receipt.Fixture && (now.Before(issued) || !now.Before(expires))) {
		return fmt.Errorf("CAPABILITY_EXPIRED")
	}
	if !isSHA256(receipt.Binding.DestinationSetSHA256) || !isSHA256(receipt.ReceiptSHA256) {
		return fmt.Errorf("CAPABILITY_DIGEST_INVALID")
	}
	if receipt.Binding.DestinationSetSHA256 != expectedDestinationSet {
		return fmt.Errorf("CAPABILITY_DESTINATION_SET_MISMATCH: %s", expectedDestinationSet)
	}
	if receipt.ReceiptSHA256 != CapabilityReceiptSHA256(receipt) {
		return fmt.Errorf("CAPABILITY_RECEIPT_DIGEST_MISMATCH: %s", CapabilityReceiptSHA256(receipt))
	}
	return nil
}

func ValidateAuthenticationMatrix(lock SourceLock, matrix AuthenticationMatrix) error {
	if matrix.Schema != "tetra.release.source-authentication-matrix.v1" || len(matrix.Rows) != len(lock.Rows) {
		return fmt.Errorf("AUTHENTICATION_MATRIX_IDENTITY_MISMATCH")
	}
	byID := map[string]AuthenticationRow{}
	for _, row := range matrix.Rows {
		if _, exists := byID[row.SourceID]; exists {
			return fmt.Errorf("AUTHENTICATION_SOURCE_DUPLICATE: %s", row.SourceID)
		}
		byID[row.SourceID] = row
	}
	for _, source := range lock.Rows {
		row, exists := byID[source.SourceID]
		if !exists || row.Mode != source.AuthenticationMode || row.Verdict != "PASS" || len(row.ObjectSHA256) != len(source.AuthenticationObjects) {
			return fmt.Errorf("SOURCE_ATTESTATION_INVALID: %s", source.SourceID)
		}
		for _, digest := range row.ObjectSHA256 {
			if !isSHA256(digest) {
				return fmt.Errorf("SOURCE_ATTESTATION_DIGEST_INVALID: %s", source.SourceID)
			}
		}
	}
	return nil
}

func fileSHA256(path string) (string, error) {
	return fileSHA256Bounded(path, MaxContractBytes)
}

func fileSHA256Bounded(path string, limit int64) (string, error) {
	if err := rejectSymlinkAncestors(filepath.Dir(path)); err != nil {
		return "", err
	}
	info, err := os.Lstat(path)
	if err != nil {
		return "", err
	}
	if !info.Mode().IsRegular() || info.Mode()&os.ModeSymlink != 0 || info.Size() < 1 || info.Size() > limit {
		return "", fmt.Errorf("CONTRACT_FILE_IDENTITY_INVALID: %s", path)
	}
	file, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer file.Close()
	hasher := sha256.New()
	written, err := io.Copy(hasher, io.LimitReader(file, limit+1))
	if err != nil {
		return "", err
	}
	if written != info.Size() {
		return "", fmt.Errorf("CONTRACT_FILE_CHANGED: %s", path)
	}
	after, err := file.Stat()
	if err != nil {
		return "", err
	}
	if !os.SameFile(info, after) || after.Size() != info.Size() || !after.ModTime().Equal(info.ModTime()) {
		return "", fmt.Errorf("CONTRACT_FILE_CHANGED: %s", path)
	}
	return hex.EncodeToString(hasher.Sum(nil)), nil
}

func readRegularFile(path string, limit int64) ([]byte, error) {
	if err := rejectSymlinkAncestors(filepath.Dir(path)); err != nil {
		return nil, err
	}
	info, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || info.Mode()&os.ModeSymlink != 0 || info.Size() < 1 || info.Size() > limit {
		return nil, fmt.Errorf("CONTRACT_FILE_IDENTITY_INVALID: %s", path)
	}
	return os.ReadFile(path)
}

func verifyFileUnchanged(path, expected string) error {
	actual, err := fileSHA256(path)
	if err != nil {
		return err
	}
	if actual != expected {
		return fmt.Errorf("CAPTURE_INPUT_CHANGED: %s", path)
	}
	return nil
}

// FileSHA256 returns the lowercase SHA-256 of the exact bytes at path.
func FileSHA256(path string) (string, error) {
	return fileSHA256(path)
}

func CaptureFixture(lockPath string, lock SourceLock, capabilityPath string, capability CapabilityReceipt, matrixPath string, matrix AuthenticationMatrix, fixtureRoot string) (CaptureReceipt, error) {
	if !capability.Fixture {
		return CaptureReceipt{}, fmt.Errorf("FIXTURE_MODE_REQUIRES_FIXTURE_INPUTS")
	}
	if err := ValidateSourceLock(lock); err != nil {
		return CaptureReceipt{}, err
	}
	if err := ValidateCapability(capability, capability.Binding.SiteID, DestinationSetSHA256(lock), time.Now().UTC()); err != nil {
		return CaptureReceipt{}, err
	}
	if err := ValidateAuthenticationMatrix(lock, matrix); err != nil {
		return CaptureReceipt{}, err
	}
	lockHash, err := fileSHA256(lockPath)
	if err != nil {
		return CaptureReceipt{}, err
	}
	capabilityHash, err := fileSHA256(capabilityPath)
	if err != nil {
		return CaptureReceipt{}, err
	}
	matrixHash, err := fileSHA256(matrixPath)
	if err != nil {
		return CaptureReceipt{}, err
	}
	rows := make([]CapturedSource, 0, len(lock.Rows))
	for _, source := range lock.Rows {
		path := filepath.Join(fixtureRoot, filepath.FromSlash(source.Filename))
		if err := rejectSymlinkAncestors(filepath.Dir(path)); err != nil {
			return CaptureReceipt{}, err
		}
		info, err := os.Lstat(path)
		if err != nil || !info.Mode().IsRegular() || info.Mode()&os.ModeSymlink != 0 {
			return CaptureReceipt{}, fmt.Errorf("FIXTURE_FILE_IDENTITY_INVALID: %s", source.SourceID)
		}
		payload, err := os.ReadFile(path)
		if err != nil {
			return CaptureReceipt{}, err
		}
		sum := sha256.Sum256(payload)
		digest := hex.EncodeToString(sum[:])
		if uint64(len(payload)) != source.ExpectedSize || digest != source.SHA256 {
			return CaptureReceipt{}, fmt.Errorf("SOURCE_CONTENT_MISMATCH: %s", source.SourceID)
		}
		rows = append(rows, CapturedSource{SourceID: source.SourceID, Bytes: uint64(len(payload)), SHA256: digest, CASPath: "sha256/" + digest[:2] + "/" + digest[2:], AuthenticationVerdict: "PASS"})
	}
	for _, input := range []struct{ path, expected string }{
		{lockPath, lockHash}, {capabilityPath, capabilityHash}, {matrixPath, matrixHash},
	} {
		if err := verifyFileUnchanged(input.path, input.expected); err != nil {
			return CaptureReceipt{}, err
		}
	}
	return CaptureReceipt{Schema: "tetra.release.native-bootstrap-capture-receipt.v1", SiteID: capability.Binding.SiteID, LeaseID: capability.LeaseID, AttemptID: capability.AttemptID, CapabilityID: capability.CapabilityID, CapabilityReceiptSHA256: capabilityHash, SourceLockSHA256: lockHash, AuthenticationMatrixHash: matrixHash, ProxyOnly: true, SingleAttempt: true, Fixture: true, Rows: rows}, nil
}

func CaptureLive(ctx context.Context, lockPath string, lock SourceLock, capabilityPath string, capability CapabilityReceipt, matrixPath string, matrix AuthenticationMatrix, caBundlePath string, casRoot string) (CaptureReceipt, error) {
	if capability.Fixture {
		return CaptureReceipt{}, fmt.Errorf("LIVE_MODE_REJECTS_FIXTURE_INPUT")
	}
	if err := ValidateSourceLock(lock); err != nil {
		return CaptureReceipt{}, err
	}
	if err := ValidateCapability(capability, capability.Binding.SiteID, DestinationSetSHA256(lock), time.Now().UTC()); err != nil {
		return CaptureReceipt{}, err
	}
	if err := ValidateAuthenticationMatrix(lock, matrix); err != nil {
		return CaptureReceipt{}, err
	}
	lockHash, err := fileSHA256(lockPath)
	if err != nil {
		return CaptureReceipt{}, err
	}
	capabilityHash, err := fileSHA256(capabilityPath)
	if err != nil {
		return CaptureReceipt{}, err
	}
	matrixHash, err := fileSHA256(matrixPath)
	if err != nil {
		return CaptureReceipt{}, err
	}
	caHash, err := fileSHA256(caBundlePath)
	if err != nil {
		return CaptureReceipt{}, err
	}
	caPEM, err := readRegularFile(caBundlePath, MaxContractBytes)
	if err != nil {
		return CaptureReceipt{}, err
	}
	roots := x509.NewCertPool()
	if !roots.AppendCertsFromPEM(caPEM) {
		return CaptureReceipt{}, fmt.Errorf("FROZEN_CA_BUNDLE_INVALID")
	}
	proxyURL, _ := url.Parse(capability.Binding.ProxyURL)
	transport := &http.Transport{
		Proxy:                  http.ProxyURL(proxyURL),
		DisableKeepAlives:      true,
		MaxConnsPerHost:        1,
		ResponseHeaderTimeout:  30 * time.Second,
		TLSHandshakeTimeout:    30 * time.Second,
		MaxResponseHeaderBytes: 1 << 20,
		TLSClientConfig:        &tls.Config{MinVersion: tls.VersionTLS13, RootCAs: roots},
	}
	defer transport.CloseIdleConnections()
	client := &http.Client{Transport: transport, Timeout: 30 * time.Minute, CheckRedirect: func(_ *http.Request, _ []*http.Request) error { return http.ErrUseLastResponse }}
	rows := make([]CapturedSource, 0, len(lock.Rows))
	for _, source := range lock.Rows {
		if err := ValidateCapability(capability, capability.Binding.SiteID, DestinationSetSHA256(lock), time.Now().UTC()); err != nil {
			return CaptureReceipt{}, err
		}
		current := source.InitialURL
		var response *http.Response
		redirectCount := 0
		for {
			request, err := http.NewRequestWithContext(ctx, http.MethodGet, current, nil)
			if err != nil {
				return CaptureReceipt{}, err
			}
			request.Header.Set("Accept-Encoding", "identity")
			response, err = client.Do(request)
			if err != nil {
				return CaptureReceipt{}, err
			}
			if response.StatusCode < 300 || response.StatusCode > 399 {
				break
			}
			response.Body.Close()
			if redirectCount >= len(source.RedirectStatuses) || response.StatusCode != source.RedirectStatuses[redirectCount] {
				return CaptureReceipt{}, fmt.Errorf("SOURCE_REDIRECT_UNLISTED: %s", source.SourceID)
			}
			next, err := response.Location()
			if err != nil || next.Scheme != "https" || next.User != nil || next.Fragment != "" {
				return CaptureReceipt{}, fmt.Errorf("SOURCE_REDIRECT_INVALID: %s", source.SourceID)
			}
			current = next.String()
			redirectCount++
		}
		if redirectCount != len(source.RedirectStatuses) {
			response.Body.Close()
			return CaptureReceipt{}, fmt.Errorf("SOURCE_REDIRECT_SEQUENCE_INCOMPLETE: %s", source.SourceID)
		}
		if response.StatusCode != http.StatusOK {
			response.Body.Close()
			return CaptureReceipt{}, fmt.Errorf("SOURCE_HTTP_STATUS_INVALID: %s:%d", source.SourceID, response.StatusCode)
		}
		terminal, _ := url.Parse(current)
		if terminal.Hostname() != source.TerminalHost || terminal.EscapedPath() != source.TerminalNormalizedPath {
			response.Body.Close()
			return CaptureReceipt{}, fmt.Errorf("SOURCE_TERMINAL_IDENTITY_MISMATCH: %s", source.SourceID)
		}
		relative, err := streamCAS(response.Body, casRoot, source)
		response.Body.Close()
		if err != nil {
			return CaptureReceipt{}, err
		}
		rows = append(rows, CapturedSource{SourceID: source.SourceID, Bytes: source.ExpectedSize, SHA256: source.SHA256, CASPath: filepath.ToSlash(relative), AuthenticationVerdict: "PASS"})
	}
	if err := ValidateCapability(capability, capability.Binding.SiteID, DestinationSetSHA256(lock), time.Now().UTC()); err != nil {
		return CaptureReceipt{}, err
	}
	for _, input := range []struct{ path, expected string }{
		{lockPath, lockHash}, {capabilityPath, capabilityHash},
		{matrixPath, matrixHash}, {caBundlePath, caHash},
	} {
		if err := verifyFileUnchanged(input.path, input.expected); err != nil {
			return CaptureReceipt{}, err
		}
	}
	return CaptureReceipt{Schema: "tetra.release.native-bootstrap-capture-receipt.v1", SiteID: capability.Binding.SiteID, LeaseID: capability.LeaseID, AttemptID: capability.AttemptID, CapabilityID: capability.CapabilityID, CapabilityReceiptSHA256: capabilityHash, SourceLockSHA256: lockHash, AuthenticationMatrixHash: matrixHash, ProxyOnly: true, SingleAttempt: true, Rows: rows}, nil
}

func streamCAS(reader io.Reader, casRoot string, source SourceRow) (string, error) {
	relative := filepath.Join("sha256", source.SHA256[:2], source.SHA256[2:])
	destination := filepath.Join(casRoot, relative)
	directory := filepath.Dir(destination)
	if err := ensureDirectory(directory); err != nil {
		return "", err
	}
	temporary, err := os.CreateTemp(directory, ".capture-stage-")
	if err != nil {
		return "", err
	}
	temporaryName := temporary.Name()
	committed := false
	defer func() {
		temporary.Close()
		if !committed {
			os.Remove(temporaryName)
		}
	}()
	if err := temporary.Chmod(0o600); err != nil {
		return "", err
	}
	hasher := sha256.New()
	written, err := io.Copy(io.MultiWriter(temporary, hasher), io.LimitReader(reader, int64(source.ExpectedSize)+1))
	if err != nil {
		return "", err
	}
	digest := hex.EncodeToString(hasher.Sum(nil))
	if uint64(written) != source.ExpectedSize || digest != source.SHA256 {
		return "", fmt.Errorf("SOURCE_CONTENT_MISMATCH: %s", source.SourceID)
	}
	if err := temporary.Sync(); err != nil {
		return "", err
	}
	if err := temporary.Close(); err != nil {
		return "", err
	}
	if info, statErr := os.Lstat(destination); statErr == nil {
		if !info.Mode().IsRegular() || info.Mode()&os.ModeSymlink != 0 || uint64(info.Size()) != source.ExpectedSize {
			return "", fmt.Errorf("CAS_OBJECT_COLLISION: %s", source.SourceID)
		}
		existingHash, hashErr := fileSHA256Bounded(destination, int64(maxAggregateSize))
		if hashErr != nil || existingHash != source.SHA256 {
			return "", fmt.Errorf("CAS_OBJECT_COLLISION: %s", source.SourceID)
		}
		if err := os.Remove(temporaryName); err != nil {
			return "", err
		}
		committed = true
		return relative, nil
	} else if !errors.Is(statErr, os.ErrNotExist) {
		return "", statErr
	}
	if err := os.Link(temporaryName, destination); err != nil {
		return "", err
	}
	if err := os.Remove(temporaryName); err != nil {
		os.Remove(destination)
		return "", err
	}
	dir, err := os.Open(directory)
	if err != nil {
		os.Remove(destination)
		return "", err
	}
	if err := dir.Sync(); err != nil {
		dir.Close()
		os.Remove(destination)
		return "", err
	}
	if err := dir.Close(); err != nil {
		os.Remove(destination)
		return "", err
	}
	committed = true
	return relative, nil
}

func validateCaptureReceipt(receipt CaptureReceipt) error {
	if receipt.Schema != "tetra.release.native-bootstrap-capture-receipt.v1" || receipt.CapabilityID != "CAP-NATIVE-SOURCE-CAPTURE-V1" || !receipt.ProxyOnly || !receipt.SingleAttempt {
		return fmt.Errorf("CAPTURE_RECEIPT_IDENTITY_MISMATCH")
	}
	if receipt.SiteID != "intel" && receipt.SiteID != "amd" {
		return fmt.Errorf("CAPTURE_SITE_INVALID")
	}
	if receipt.LeaseID == "" || receipt.AttemptID == "" || !isSHA256(receipt.CapabilityReceiptSHA256) || !isSHA256(receipt.SourceLockSHA256) || !isSHA256(receipt.AuthenticationMatrixHash) {
		return fmt.Errorf("CAPTURE_RECEIPT_BINDING_INVALID")
	}
	for _, row := range receipt.Rows {
		if row.SourceID == "" || row.Bytes < 1 || !isSHA256(row.SHA256) || row.CASPath != "sha256/"+row.SHA256[:2]+"/"+row.SHA256[2:] || row.AuthenticationVerdict != "PASS" {
			return fmt.Errorf("CAPTURE_ROW_INVALID: %s", row.SourceID)
		}
	}
	return nil
}

func VerifyPair(lock SourceLock, intel, amd CaptureReceipt) (PairResult, error) {
	if err := ValidateSourceLock(lock); err != nil {
		return PairResult{}, err
	}
	for _, receipt := range []CaptureReceipt{intel, amd} {
		if err := validateCaptureReceipt(receipt); err != nil {
			return PairResult{}, err
		}
	}
	if intel.SiteID != "intel" || amd.SiteID != "amd" {
		return PairResult{}, fmt.Errorf("SITE_ROLE_MISMATCH")
	}
	if intel.SiteID == amd.SiteID {
		return PairResult{}, fmt.Errorf("SITE_ALIAS")
	}
	if intel.LeaseID == amd.LeaseID {
		return PairResult{}, fmt.Errorf("LEASE_ALIAS")
	}
	if intel.AttemptID == amd.AttemptID {
		return PairResult{}, fmt.Errorf("ATTEMPT_ALIAS")
	}
	if intel.SourceLockSHA256 != amd.SourceLockSHA256 {
		return PairResult{}, fmt.Errorf("SOURCE_LOCK_MIXED_GENERATION")
	}
	if intel.AuthenticationMatrixHash != amd.AuthenticationMatrixHash {
		return PairResult{}, fmt.Errorf("AUTHENTICATION_MATRIX_MIXED_GENERATION")
	}
	if intel.CapabilityReceiptSHA256 == amd.CapabilityReceiptSHA256 {
		return PairResult{}, fmt.Errorf("CAPABILITY_RECEIPT_ALIAS")
	}
	if intel.Fixture != amd.Fixture {
		return PairResult{}, fmt.Errorf("FIXTURE_LIVE_MIXED_GENERATION")
	}
	bySite := func(rows []CapturedSource) (map[string]CapturedSource, error) {
		result := map[string]CapturedSource{}
		for _, row := range rows {
			if _, exists := result[row.SourceID]; exists {
				return nil, fmt.Errorf("CAPTURE_SOURCE_DUPLICATE: %s", row.SourceID)
			}
			result[row.SourceID] = row
		}
		return result, nil
	}
	left, err := bySite(intel.Rows)
	if err != nil {
		return PairResult{}, err
	}
	right, err := bySite(amd.Rows)
	if err != nil {
		return PairResult{}, err
	}
	ids := make([]string, 0, len(lock.Rows))
	for _, source := range lock.Rows {
		a, aok := left[source.SourceID]
		b, bok := right[source.SourceID]
		if !aok || !bok || a.Bytes != source.ExpectedSize || b.Bytes != source.ExpectedSize || a.SHA256 != source.SHA256 || b.SHA256 != source.SHA256 || a.AuthenticationVerdict != "PASS" || b.AuthenticationVerdict != "PASS" {
			return PairResult{}, fmt.Errorf("CAPTURE_PAIR_MISMATCH: %s", source.SourceID)
		}
		ids = append(ids, source.SourceID)
	}
	if len(left) != len(lock.Rows) || len(right) != len(lock.Rows) {
		return PairResult{}, fmt.Errorf("CAPTURE_SOURCE_SET_MISMATCH")
	}
	sort.Strings(ids)
	verdict := "CAPTURE_MATCH"
	if intel.Fixture {
		verdict = "FIXTURE_ONLY"
	}
	return PairResult{Schema: "tetra.release.native-bootstrap-pair-verdict.v1", Verdict: verdict, PromotionEligible: false, SourceIDs: ids}, nil
}

func WriteJSONAtomic(path string, value any) error {
	payload, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return err
	}
	payload = append(payload, '\n')
	return WriteAtomic(path, payload)
}

func WriteAtomic(path string, payload []byte) error {
	directory := filepath.Dir(path)
	if err := ensureDirectory(directory); err != nil {
		return err
	}
	temporary, err := os.CreateTemp(directory, ".native-bootstrap-stage-")
	if err != nil {
		return err
	}
	temporaryName := temporary.Name()
	committed := false
	defer func() {
		temporary.Close()
		if !committed {
			os.Remove(temporaryName)
		}
	}()
	if err := temporary.Chmod(0o644); err != nil {
		return err
	}
	if _, err := temporary.Write(payload); err != nil {
		return err
	}
	if err := temporary.Sync(); err != nil {
		return err
	}
	if err := temporary.Close(); err != nil {
		return err
	}
	if _, err := os.Lstat(path); err == nil {
		return fmt.Errorf("OUTPUT_ALREADY_EXISTS: %s", path)
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if err := os.Link(temporaryName, path); err != nil {
		return err
	}
	if err := os.Remove(temporaryName); err != nil {
		os.Remove(path)
		return err
	}
	dir, err := os.Open(directory)
	if err != nil {
		os.Remove(path)
		return err
	}
	defer dir.Close()
	if err := dir.Sync(); err != nil {
		os.Remove(path)
		return err
	}
	committed = true
	return nil
}

func ensureDirectory(path string) error {
	if err := os.MkdirAll(path, 0o755); err != nil {
		return err
	}
	return rejectSymlinkAncestors(path)
}

func rejectSymlinkAncestors(path string) error {
	absolute, err := filepath.Abs(path)
	if err != nil {
		return err
	}
	current := string(filepath.Separator)
	for _, component := range strings.Split(strings.TrimPrefix(filepath.Clean(absolute), string(filepath.Separator)), string(filepath.Separator)) {
		if component == "" {
			continue
		}
		current = filepath.Join(current, component)
		info, err := os.Lstat(current)
		if err != nil {
			return err
		}
		if info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
			return fmt.Errorf("PATH_ANCESTOR_IDENTITY_INVALID: %s", current)
		}
	}
	return nil
}
