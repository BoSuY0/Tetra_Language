package linkcore

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"testing"
)

// p68OrdinaryReferenceV3 is the check ordinaryUnchangedV3 replaces. It hashes
// the complete JSON form of the ordinary result, section bytes included.
type p68OrdinaryReferenceV3 struct {
	hash              [32]byte
	code, rdata, data []byte
}

func captureP68OrdinaryReferenceV3(
	t *testing.T,
	input RuntimeTrustLinkInputV1,
) p68OrdinaryReferenceV3 {
	t.Helper()
	wire, err := json.Marshal(input.OrdinaryResult)
	if err != nil {
		t.Fatal(err)
	}
	return p68OrdinaryReferenceV3{
		hash: sha256.Sum256(wire), code: bytes.Clone(input.Code),
		rdata: bytes.Clone(input.RData), data: bytes.Clone(input.Data),
	}
}

func (reference p68OrdinaryReferenceV3) unchanged(result *Result) bool {
	wire, err := json.Marshal(result)
	return err == nil && sha256.Sum256(wire) == reference.hash &&
		bytes.Equal(result.Text, reference.code) &&
		bytes.Equal(result.RData, reference.rdata) &&
		bytes.Equal(result.Data, reference.data)
}

func p68OrdinaryResultForTestV3() *Result {
	return &Result{
		Text: []byte{0xc3, 0x90, 0x90}, RData: []byte{0x11}, Data: []byte{0x22, 0x23},
		Symbols:      map[string]int{"main": 0},
		RDataSymbols: map[string]int{"table": 0},
		DataSymbols:  map[string]int{},
		RDataRelocs:  []RDataDisp32Reloc{{}},
		RDataAlign:   16, BSSSize: 4096, BSSAlign: 4096,
		ObjectContractTable:   []byte{1, 2, 3},
		CapabilityUnionDigest: [32]byte{7},
		p68OriginLedgerV3:     &p68OriginLedgerV3{},
	}
}

// The ordinary result is retained in each of the states below and then changed
// in each of the ways below. The new check must answer what the complete hash
// answers every time.
func TestP68OrdinaryUnchangedV3AnswersWhatTheCompleteHashAnswers(t *testing.T) {
	captures := map[string]func(*Result) RuntimeTrustLinkInputV1{
		"input is the ordinary sections": func(result *Result) RuntimeTrustLinkInputV1 {
			return RuntimeTrustLinkInputV1{
				Code: result.Text, RData: result.RData, Data: result.Data,
			}
		},
		"input is a copy of the ordinary sections": func(result *Result) RuntimeTrustLinkInputV1 {
			return RuntimeTrustLinkInputV1{
				Code:  bytes.Clone(result.Text),
				RData: bytes.Clone(result.RData), Data: bytes.Clone(result.Data),
			}
		},
		"nil and empty sections": func(result *Result) RuntimeTrustLinkInputV1 {
			result.Text, result.RData, result.Data = []byte{}, nil, []byte{}
			return RuntimeTrustLinkInputV1{Code: nil, RData: []byte{}, Data: []byte{}}
		},
		"input code differs": func(result *Result) RuntimeTrustLinkInputV1 {
			return RuntimeTrustLinkInputV1{
				Code: []byte{0xc3, 0x90, 0x91}, RData: result.RData, Data: result.Data,
			}
		},
		"input data is longer": func(result *Result) RuntimeTrustLinkInputV1 {
			return RuntimeTrustLinkInputV1{
				Code: result.Text, RData: result.RData, Data: []byte{0x22, 0x23, 0x24},
			}
		},
		"input rdata is absent": func(result *Result) RuntimeTrustLinkInputV1 {
			return RuntimeTrustLinkInputV1{Code: result.Text, Data: result.Data}
		},
	}
	toggleNil := func(section []byte) []byte {
		if section == nil {
			return []byte{}
		}
		if len(section) == 0 {
			return nil
		}
		return section
	}
	changes := map[string]func(*Result, RuntimeTrustLinkInputV1){
		"nothing": func(*Result, RuntimeTrustLinkInputV1) {},
		"equal copies of the sections": func(result *Result, _ RuntimeTrustLinkInputV1) {
			result.Text = bytes.Clone(result.Text)
			result.RData = bytes.Clone(result.RData)
			result.Data = bytes.Clone(result.Data)
		},
		"sections replaced by the input": func(result *Result, input RuntimeTrustLinkInputV1) {
			result.Text, result.RData, result.Data = input.Code, input.RData, input.Data
		},
		"code replaced by the input": func(result *Result, input RuntimeTrustLinkInputV1) {
			result.Text = input.Code
		},
		"code byte": func(result *Result, _ RuntimeTrustLinkInputV1) {
			result.Text = append(bytes.Clone(result.Text), 0)
			result.Text[0] ^= 1
			result.Text = result.Text[:len(result.Text)-1]
		},
		"rdata grows": func(result *Result, _ RuntimeTrustLinkInputV1) {
			result.RData = append(bytes.Clone(result.RData), 0)
		},
		"data dropped": func(result *Result, _ RuntimeTrustLinkInputV1) {
			result.Data = nil
		},
		"empty section becomes nil or back": func(result *Result, _ RuntimeTrustLinkInputV1) {
			result.Text = toggleNil(result.Text)
			result.RData = toggleNil(result.RData)
			result.Data = toggleNil(result.Data)
		},
		"symbol moved": func(result *Result, _ RuntimeTrustLinkInputV1) {
			result.Symbols["main"] = 1
		},
		"symbol added": func(result *Result, _ RuntimeTrustLinkInputV1) {
			result.DataSymbols["extra"] = 0
		},
		"empty symbol map becomes nil": func(result *Result, _ RuntimeTrustLinkInputV1) {
			result.DataSymbols = nil
		},
		"relocation added": func(result *Result, _ RuntimeTrustLinkInputV1) {
			result.RDataRelocs = append(result.RDataRelocs, RDataDisp32Reloc{})
		},
		"relocation list appears": func(result *Result, _ RuntimeTrustLinkInputV1) {
			result.BSSRelocs = []BSSDisp32Reloc{}
		},
		"NOBITS size": func(result *Result, _ RuntimeTrustLinkInputV1) {
			result.BSSSize++
		},
		"contract table": func(result *Result, _ RuntimeTrustLinkInputV1) {
			result.ObjectContractTable = []byte{1, 2, 4}
		},
		"capability digest": func(result *Result, _ RuntimeTrustLinkInputV1) {
			result.CapabilityUnionDigest[31] ^= 1
		},
		"entry offset": func(result *Result, _ RuntimeTrustLinkInputV1) {
			result.EntryOffset = 1
		},
		"unexported state": func(result *Result, _ RuntimeTrustLinkInputV1) {
			result.hasPrivateMemrtRoot = true
		},
	}
	answers := make(map[bool]int)
	for captureName, capture := range captures {
		for changeName, change := range changes {
			result := p68OrdinaryResultForTestV3()
			input := capture(result)
			input.OrdinaryResult = result
			input.EntryStubPatches = &RuntimeTrustEntryStubPatchesV1{}
			reference := captureP68OrdinaryReferenceV3(t, input)
			origin, err := captureP68FinalRXOriginV3(&RuntimeTrustPlanV1{}, input)
			if err != nil || origin == nil {
				t.Fatalf("%s: capture = %v, %v", captureName, origin, err)
			}
			change(result, input)
			want := reference.unchanged(result)
			if got := origin.ordinaryUnchangedV3(result); got != want {
				t.Fatalf("%s, then %s: ordinaryUnchangedV3 = %v, the complete hash answers %v",
					captureName, changeName, got, want)
			}
			answers[want]++
		}
	}
	if answers[true] < 6 || answers[false] < 60 {
		t.Fatalf("the cases reached %d accepted and %d rejected states",
			answers[true], answers[false])
	}
}

func TestP68OrdinaryMetadataHashV3LeavesTheResultAndItsSectionsAlone(t *testing.T) {
	result := p68OrdinaryResultForTestV3()
	text, rdata, data := result.Text, result.RData, result.Data
	before, err := json.Marshal(result)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p68OrdinaryMetadataHashV3(result); err != nil {
		t.Fatal(err)
	}
	after, err := json.Marshal(result)
	if err != nil || !bytes.Equal(before, after) ||
		&result.Text[0] != &text[0] || &result.RData[0] != &rdata[0] ||
		&result.Data[0] != &data[0] {
		t.Fatalf("hashing the metadata changed the result: %v", err)
	}
}
