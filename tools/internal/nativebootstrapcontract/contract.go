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
	Domain string `json:"domain"`
	IDKey  string `json:"id_key"`
}

//go:embed identity-registry.json
var identityRegistryBytes []byte

var identityRegistry map[string]identityRule

func init() {
	if err := json.Unmarshal(identityRegistryBytes, &identityRegistry); err != nil || len(identityRegistry) != 92 {
		panic("native bootstrap identity registry is invalid")
	}
}

type Document struct {
	Raw       []byte
	Canonical []byte
	Value     map[string]any
	ObjectID  string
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
	return Document{Raw: append([]byte(nil), raw...), Canonical: canonical, Value: value, ObjectID: id}, nil
}

func validateIdentityTree(value any, path string) error {
	switch current := value.(type) {
	case map[string]any:
		if schema, ok := current["schema"].(string); ok {
			if rule, known := identityRegistry[schema]; known {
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

func cloneMap(value map[string]any) map[string]any {
	copy := make(map[string]any, len(value))
	for key, child := range value {
		copy[key] = child
	}
	return copy
}

func Canonical(value any) []byte {
	raw, err := json.Marshal(value)
	if err != nil {
		panic(err)
	}
	return raw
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
