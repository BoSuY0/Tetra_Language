package nativebootstrapcontract

import (
	"bytes"
	"crypto/sha256"
	_ "embed"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"sort"
	"strings"

	"tetra_language/internal/strictjson"
)

const SchemaPrefix = "https://tetra-lang.org/schemas/release/"

type identityRule struct {
	Domain     string   `json:"domain"`
	IDKey      string   `json:"id_key"`
	Required   []string `json:"required"`
	Properties []string `json:"properties"`
	Closed     bool     `json:"closed"`
}

//go:embed identity-registry.json
var identityRegistryBytes []byte

var identityRegistry map[string]identityRule

func init() {
	if err := json.Unmarshal(identityRegistryBytes, &identityRegistry); err != nil || len(identityRegistry) != 118 {
		panic("native bootstrap identity registry is invalid")
	}
}

type Document struct {
	Raw       []byte
	Canonical []byte
	Value     map[string]any
	ObjectID  string
	Schema    string
}

func ValidateAnyDocument(raw []byte, maxBytes int) (Document, error) {
	var header struct {
		Schema string `json:"schema"`
	}
	if err := json.Unmarshal(raw, &header); err != nil || header.Schema == "" {
		return Document{}, errors.New("document schema is absent")
	}
	return ValidateDocument(raw, header.Schema, maxBytes)
}

func ValidateDocument(raw []byte, expectedSchema string, maxBytes int) (Document, error) {
	if len(raw) == 0 || len(raw) > maxBytes {
		return Document{}, errors.New("document byte limit mismatch")
	}
	limits := strictjson.DefaultLimits()
	limits.MaxInputBytes = maxBytes
	limits.MaxArrayItems = 1_000_000
	limits.MaxObjectKeys = 200_000
	limits.MaxValues = 8_000_000
	limits.MaxStringBytes = 32 << 20
	if err := strictjson.Validate(raw, limits); err != nil {
		return Document{}, err
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	var value map[string]any
	if err := decoder.Decode(&value); err != nil {
		return Document{}, err
	}
	if token, err := decoder.Token(); err == nil || !errors.Is(err, io.EOF) || token != nil {
		return Document{}, errors.New("document contains trailing data")
	}
	schema, ok := value["schema"].(string)
	if !ok || schema != expectedSchema {
		return Document{}, errors.New("document schema mismatch")
	}
	canonical := Canonical(value)
	if !bytes.Equal(raw, canonical) {
		return Document{}, errors.New("document is not canonical JCS")
	}
	if err := validateIdentityTree(value, "$"); err != nil {
		return Document{}, err
	}
	rule, ok := identityRegistry[schema]
	if !ok {
		return Document{}, errors.New("document schema has no identity rule")
	}
	id, ok := value[rule.IDKey].(string)
	if !ok || !IsSHA256(id) {
		return Document{}, errors.New("document object ID is absent")
	}
	return Document{Raw: append([]byte(nil), raw...), Canonical: canonical, Value: value, ObjectID: id, Schema: schema}, nil
}

func validateIdentityTree(value any, path string) error {
	switch current := value.(type) {
	case map[string]any:
		if schema, ok := current["schema"].(string); ok {
			if rule, known := identityRegistry[schema]; known {
				if err := validateClosedKeys(current, rule); err != nil {
					return fmt.Errorf("%s: %w", path, err)
				}
				observed, ok := current[rule.IDKey].(string)
				if !ok || !IsSHA256(observed) {
					return fmt.Errorf("%s: %s absent", path, rule.IDKey)
				}
				copy := cloneMap(current)
				delete(copy, rule.IDKey)
				if expected := ObjectID(rule.Domain, copy); observed != expected {
					return fmt.Errorf("%s: %s identity mismatch", path, rule.IDKey)
				}
			}
		}
		keys := make([]string, 0, len(current))
		for key := range current {
			keys = append(keys, key)
		}
		sort.Strings(keys)
		for _, key := range keys {
			if err := validateIdentityTree(current[key], path+"/"+key); err != nil {
				return err
			}
		}
	case []any:
		for index, child := range current {
			if err := validateIdentityTree(child, fmt.Sprintf("%s/%d", path, index)); err != nil {
				return err
			}
		}
	}
	return nil
}

func validateClosedKeys(value map[string]any, rule identityRule) error {
	for _, key := range rule.Required {
		if _, ok := value[key]; !ok {
			return fmt.Errorf("required field %s is absent", key)
		}
	}
	if rule.Closed {
		allowed := make(map[string]struct{}, len(rule.Properties))
		for _, key := range rule.Properties {
			allowed[key] = struct{}{}
		}
		for key := range value {
			if _, ok := allowed[key]; !ok {
				return fmt.Errorf("additional field %s is present", key)
			}
		}
	}
	return nil
}

func cloneMap(value map[string]any) map[string]any {
	copy := make(map[string]any, len(value))
	for key, child := range value {
		copy[key] = child
	}
	return copy
}

func Canonical(value any) []byte {
	var output bytes.Buffer
	encoder := json.NewEncoder(&output)
	encoder.SetEscapeHTML(false)
	err := encoder.Encode(value)
	if err != nil {
		panic(err)
	}
	return bytes.TrimSuffix(output.Bytes(), []byte{'\n'})
}

func ObjectID(domain string, body map[string]any) string {
	return framedDigest(domain, Canonical(body))
}

func Identity(domain string, value map[string]any, key string) string {
	copy := cloneMap(value)
	delete(copy, key)
	return ObjectID(domain, copy)
}

func OrderedDigest(domain string, value any) string {
	return framedDigest(domain, Canonical(value))
}

func framedDigest(domain string, payload []byte) string {
	framed := make([]byte, 0, len(domain)+9+len(payload))
	framed = append(framed, domain...)
	framed = append(framed, 0)
	length := make([]byte, 8)
	binary.BigEndian.PutUint64(length, uint64(len(payload)))
	framed = append(framed, length...)
	framed = append(framed, payload...)
	return SHA256(framed)
}

func SHA256(raw []byte) string {
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

func IsSHA256(value string) bool {
	if len(value) != 64 || value != strings.ToLower(value) {
		return false
	}
	_, err := hex.DecodeString(value)
	return err == nil
}

func ReadFD(fd, maxBytes int) ([]byte, error) {
	file := os.NewFile(uintptr(fd), fmt.Sprintf("fd-%d", fd))
	if file == nil {
		return nil, errors.New("invalid descriptor")
	}
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		return nil, err
	}
	raw, err := io.ReadAll(io.LimitReader(file, int64(maxBytes)+1))
	if err != nil {
		return nil, err
	}
	if len(raw) == 0 || len(raw) > maxBytes {
		return nil, errors.New("descriptor byte limit mismatch")
	}
	return raw, nil
}

func RequireNewFD(fd int) error {
	file := os.NewFile(uintptr(fd), fmt.Sprintf("fd-%d", fd))
	if file == nil {
		return errors.New("invalid output descriptor")
	}
	info, err := file.Stat()
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() || info.Size() != 0 {
		return errors.New("output descriptor is not a new regular file")
	}
	return nil
}

func WriteNewFD(fd int, data []byte) error {
	if err := RequireNewFD(fd); err != nil {
		return err
	}
	file := os.NewFile(uintptr(fd), fmt.Sprintf("fd-%d", fd))
	if _, err := file.Write(data); err != nil {
		return err
	}
	return file.Sync()
}

func LimitProfile(kind string, outputBytes int) map[string]any {
	body := map[string]any{
		"schema": SchemaPrefix + "limit-profile.v1.schema.json", "profile_kind": kind,
		"cpu_max": 1, "wall_seconds": 7200, "rss_bytes": 2147483648,
		"fd_max": 64, "pids_max": 16, "output_bytes": outputBytes,
		"log_bytes": 65536, "instruction_cap": 0, "jobs": 1, "swap_bytes": 0,
	}
	body["limits_id"] = ObjectID("tetra.release.limit-profile.v1", body)
	return body
}

func NonclaimSet(claims []string) map[string]any {
	claims = append([]string(nil), claims...)
	sort.Strings(claims)
	for index := 1; index < len(claims); index++ {
		if claims[index] == claims[index-1] {
			panic("duplicate nonclaim")
		}
	}
	body := map[string]any{
		"schema":      SchemaPrefix + "nonclaim-set.v1.schema.json",
		"claim_count": len(claims), "claims": claims,
		"ordered_claims_sha256": OrderedDigest("tetra.release.nonclaim-set.v1.ordered-rows", claims),
	}
	body["nonclaim_set_id"] = ObjectID("tetra.release.nonclaim-set.v1", body)
	return body
}

func String(value map[string]any, key string) (string, error) {
	result, ok := value[key].(string)
	if !ok || result == "" {
		return "", fmt.Errorf("%s is not a nonempty string", key)
	}
	return result, nil
}

func Integer(value map[string]any, key string) (int, error) {
	number, ok := value[key].(json.Number)
	if !ok {
		return 0, fmt.Errorf("%s is not an integer", key)
	}
	integer, err := number.Int64()
	if err != nil || integer < 0 || integer > 9007199254740991 {
		return 0, fmt.Errorf("%s is outside U53", key)
	}
	return int(integer), nil
}

func Array(value map[string]any, key string) ([]any, error) {
	result, ok := value[key].([]any)
	if !ok {
		return nil, fmt.Errorf("%s is not an array", key)
	}
	return result, nil
}

func Object(value map[string]any, key string) (map[string]any, error) {
	result, ok := value[key].(map[string]any)
	if !ok {
		return nil, fmt.Errorf("%s is not an object", key)
	}
	return result, nil
}

func VerifyCount(value map[string]any, countKey, rowsKey string, expected int) error {
	count, err := Integer(value, countKey)
	if err != nil {
		return err
	}
	rows, err := Array(value, rowsKey)
	if err != nil {
		return err
	}
	if count != len(rows) || (expected >= 0 && count != expected) {
		return fmt.Errorf("%s/%s cardinality mismatch", countKey, rowsKey)
	}
	return nil
}

func VerifyOrderedDigest(value map[string]any, rowsKey, digestKey, domain string) error {
	rows, err := Array(value, rowsKey)
	if err != nil {
		return err
	}
	observed, err := String(value, digestKey)
	if err != nil {
		return err
	}
	if observed != OrderedDigest(domain, rows) {
		return fmt.Errorf("%s mismatch", digestKey)
	}
	return nil
}

func ExecutableSHA256() string {
	raw, err := os.ReadFile("/proc/self/exe")
	if err != nil {
		return SHA256(nil)
	}
	return SHA256(raw)
}

func FindRustSignature(value any) (map[string]any, error) {
	var matches []map[string]any
	var walk func(any)
	walk = func(current any) {
		switch typed := current.(type) {
		case map[string]any:
			if typed["kind"] == "SIGNATURE" && typed["object_id"] == "AUTH-RUST-1971-SIGNATURE" {
				required := []string{"ordinal", "object_id", "kind", "origin", "path", "bytes", "sha256", "authority_role", "signer_fingerprint", "verification_profile", "row_id"}
				if hasExactKeys(typed, required) && typed["row_id"] == Identity("tetra.release.authentication-object.v1", typed, "row_id") {
					matches = append(matches, typed)
				}
			}
			for _, child := range typed {
				walk(child)
			}
		case []any:
			for _, child := range typed {
				walk(child)
			}
		}
	}
	walk(value)
	if len(matches) == 0 {
		return nil, errors.New("terminal Rust signature is absent")
	}
	first := Canonical(matches[0])
	for _, match := range matches[1:] {
		if !bytes.Equal(first, Canonical(match)) {
			return nil, errors.New("terminal Rust signature is inconsistent")
		}
	}
	return matches[0], nil
}

func hasExactKeys(value map[string]any, keys []string) bool {
	if len(value) != len(keys) {
		return false
	}
	for _, key := range keys {
		if _, ok := value[key]; !ok {
			return false
		}
	}
	return true
}

func ObjectBinding(document Document, objectKind, path string, rustSignature map[string]any) map[string]any {
	body := map[string]any{
		"object_kind":    objectKind,
		"schema":         SchemaPrefix + "object-binding.v1.schema.json",
		"object_id":      document.ObjectID,
		"path":           path,
		"bytes":          len(document.Raw),
		"sha256":         SHA256(document.Raw),
		"rust_signature": rustSignature,
	}
	body["binding_id"] = ObjectID("tetra.release.object-binding.v1", body)
	return body
}

func DeriveRecipeV2(recipeV3, sourceLock map[string]any) (map[string]any, error) {
	if recipeV3["schema"] != SchemaPrefix+"native-bootstrap-recipe.v3.schema.json" ||
		sourceLock["schema"] != SchemaPrefix+"native-bootstrap-source-lock.v2.schema.json" {
		return nil, errors.New("recipe derivation input schema mismatch")
	}
	rows, err := Array(sourceLock, "rows")
	if err != nil || len(rows) == 0 {
		return nil, errors.New("source lock active rows are absent")
	}
	result := cloneMap(recipeV3)
	delete(result, "recipe_id")
	delete(result, "acquisition_plan")
	result["schema"] = SchemaPrefix + "native-bootstrap-recipe.v2.schema.json"
	result["source_rows"] = rows
	result["recipe_id"] = ObjectID("tetra.release.native-bootstrap-recipe.v2", result)
	return result, nil
}

func FailureReceipt(decisionID, producer, commandRowID, failureClass, inputSetID, message string) map[string]any {
	if !IsSHA256(inputSetID) {
		inputSetID = SHA256([]byte(inputSetID))
	}
	diagnostic := Canonical(map[string]any{"failure": failureClass, "message": message})
	body := map[string]any{
		"schema":      SchemaPrefix + "failure-receipt.v1.schema.json",
		"decision_id": decisionID, "producer": producer,
		"producer_sha256": ExecutableSHA256(), "command_row_id": commandRowID,
		"attempt_id": SHA256(diagnostic), "failure_class": failureClass,
		"exit_status": 1, "input_set_id": inputSetID,
		"diagnostic_bytes": len(diagnostic), "diagnostic_sha256": SHA256(diagnostic),
		"publication_state": "NO_PUBLICATION",
		"limits":            LimitProfile("NATIVE_VALIDATION_FAILURE_V1", 1048576),
		"nonclaims":         NonclaimSet([]string{"NO_ACCEPTING_ARTIFACT", "NO_EXTERNAL_PUBLICATION"}),
	}
	body["receipt_id"] = ObjectID("tetra.release.failure-receipt.v1", body)
	return body
}
