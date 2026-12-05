//go:build linux && amd64

package testallcapture

import (
	"errors"
	"os"
	"strings"
)

const nativeValidationReceiptName = "shadow-capture/nested-native-validation.json"

type nativeValidationOriginals struct {
	FamilyID     string                     `json:"family_id"`
	Revision     string                     `json:"family_revision_sha256"`
	Mode         string                     `json:"validator_mode"`
	Storage      string                     `json:"storage_status"`
	LauncherExit *int                       `json:"launcher_exit_code,omitempty"`
	Receipt      original                   `json:"receipt"`
	Payloads     []nativeValidationOriginal `json:"payloads"`
	Gaps         []string                   `json:"gaps"`
}

type nativeValidationOriginal struct {
	ID           string   `json:"id"`
	Payload      original `json:"payload"`
	EarlyReceipt original `json:"early_receipt"`
}

func newNativeValidationOriginals(revision string) *nativeValidationOriginals {
	group := &nativeValidationOriginals{
		FamilyID: nativeABIFamily, Revision: revision, Mode: "suites-only",
		Receipt: original{Name: nativeValidationReceiptName, Missing: "validator-receipt-unavailable"},
		Gaps: []string{"validator-executed-image-unavailable",
			"validator-launcher-identity-unavailable"},
	}
	add := func(id, name, early string) {
		group.Payloads = append(group.Payloads, nativeValidationOriginal{
			ID: id, Payload: original{Name: "shadow-capture/nested-artifacts/" + name,
				Missing: "validator-payload-unavailable"},
			EarlyReceipt: original{Name: "shadow-capture/" + early, Missing: "early-binding-unavailable"},
		})
	}
	add("targets-metadata", "targets.json", "nested-native-targets.json")
	for _, arch := range []string{"x86", "x64", "x32"} {
		for _, suite := range []string{"abi", "atomic-stress", "fuzz"} {
			id := "native/linux-" + arch + "/" + suite
			add(id, arch+"-"+strings.TrimSuffix(suite, "-stress")+".json", "nested-"+strings.ReplaceAll(
				id, "/", "-")+".json")
		}
	}
	return group
}

func (s *Sink) RecordNativeValidationGroup(report *os.Root,
	bindReceipt func([]byte) (int, map[string]string, error),
	bindEarly func(id string, raw []byte, path, sha string) bool,
) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.directory == nil {
		return os.ErrClosed
	}
	if s.final != nil {
		return ErrSealed
	}
	group := s.nativeValidation
	if group == nil || report == nil || bindReceipt == nil || bindEarly == nil {
		return errors.New("native validation original retention not selected or source unavailable")
	}
	if group.Receipt.StoredAs != "" {
		return ErrConflict
	}
	if info, err := report.Lstat("shadow-capture"); err != nil || !info.IsDir() {
		return errors.New("native validation capture directory unavailable")
	}
	raw, err := readOriginal(report, group.Receipt.Name)
	if err != nil {
		return errors.New("native validation receipt unavailable")
	}
	exit, payloads, err := bindReceipt(raw)
	if err != nil || exit < 0 || exit > 255 || len(payloads) != len(group.Payloads) {
		group.Receipt.Missing = "validator-receipt-unbound"
		return errors.New("native validation receipt does not bind the exact attempt and group")
	}
	for _, item := range group.Payloads {
		if !digestPattern.MatchString(payloads[item.ID]) {
			group.Receipt.Missing = "validator-receipt-unbound"
			return errors.New("native validation receipt has an incomplete payload map")
		}
	}
	group.Receipt = retained(group.Receipt.Name, digest(raw))
	group.LauncherExit = &exit
	if err := s.install(group.Receipt.StoredAs, raw); err != nil {
		return err
	}
	info, dirErr := report.Lstat("shadow-capture/nested-artifacts")
	var result error
	for i := range group.Payloads {
		item := &group.Payloads[i]
		want := payloads[item.ID]
		item.Payload.SHA256 = want
		if dirErr == nil && info.IsDir() {
			raw, err := readOriginal(report, item.Payload.Name)
			if err == nil && digest(raw) == want {
				item.Payload = retained(item.Payload.Name, want)
				result = errors.Join(result, s.install(item.Payload.StoredAs, raw))
			} else if err == nil {
				item.Payload.Missing = "validator-payload-digest-mismatch"
			}
		}
		raw, err := readOriginal(report, item.EarlyReceipt.Name)
		if err == nil && bindEarly(item.ID, raw, item.Payload.Name, want) {
			item.EarlyReceipt = retained(item.EarlyReceipt.Name, digest(raw))
			result = errors.Join(result, s.install(item.EarlyReceipt.StoredAs, raw))
		} else if err == nil {
			item.EarlyReceipt.Missing = "early-binding-mismatch"
		}
	}
	return result
}

func (s *Sink) nativeValidationIndex() *nativeValidationOriginals {
	group := *s.nativeValidation
	group.Receipt = s.checkStored(group.Receipt)
	group.Payloads = append([]nativeValidationOriginal(nil), group.Payloads...)
	complete := group.Receipt.StoredAs != ""
	for i := range group.Payloads {
		item := &group.Payloads[i]
		item.Payload, item.EarlyReceipt = s.checkStored(item.Payload), s.checkStored(item.EarlyReceipt)
		complete = complete && item.Payload.StoredAs != "" && item.EarlyReceipt.StoredAs != ""
	}
	group.Storage = "incomplete"
	if complete {
		group.Storage = "retained"
	}
	return &group
}
