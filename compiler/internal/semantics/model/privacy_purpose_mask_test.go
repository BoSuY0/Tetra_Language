package model

import (
	"encoding/hex"
	"strings"
	"testing"
)

func privacyPurposeMasksForTestV1() []string {
	zero := strings.Repeat("0", 64)
	masks := []string{zero, PrivacyAllProductionPurposesV1}
	// Every digit that may be set, with every value it may take.
	for index := 10; index < 16; index++ {
		for _, digit := range "0123456789abcdef" {
			masks = append(masks, zero[:index]+string(digit)+zero[index+1:])
		}
	}
	return masks
}

// The direct digit check accepts exactly the masks the full check accepts.
// Every byte value is tried at every position of a valid mask.
func TestValidPrivacyPurposeMaskV1AcceptsWhatTheFullCheckAccepts(t *testing.T) {
	for _, mask := range privacyPurposeMasksForTestV1() {
		if !validPrivacyPurposeMaskV1(mask) || privacyPurposeMaskErrorV1(mask) != nil {
			t.Fatalf("valid mask %q is refused: %v", mask, privacyPurposeMaskErrorV1(mask))
		}
	}
	refused := 0
	for _, base := range []string{strings.Repeat("0", 64), PrivacyAllProductionPurposesV1} {
		for index := 0; index < len(base); index++ {
			for value := 0; value < 256; value++ {
				mask := base[:index] + string([]byte{byte(value)}) + base[index+1:]
				want := privacyPurposeMaskErrorV1(mask) == nil
				if got := validPrivacyPurposeMaskV1(mask); got != want {
					t.Fatalf("mask %q: the digit check says %v, the full check says %v",
						mask, got, want)
				}
				if !want {
					refused++
				}
			}
		}
	}
	if refused == 0 {
		t.Fatal("the sweep refused no mask")
	}
	for name, mask := range map[string]string{
		"empty":            "",
		"one digit short":  strings.Repeat("0", 63),
		"one digit long":   strings.Repeat("0", 65),
		"two masks":        strings.Repeat("0", 128),
		"lower-case rune":  "é" + strings.Repeat("0", 62),
		"upper-case rune":  "É" + strings.Repeat("0", 62),
		"cut rune":         strings.Repeat("0", 63) + "\xc3",
		"spaces":           strings.Repeat(" ", 64),
		"sign":             "+" + strings.Repeat("0", 63),
		"prefix":           "0x" + strings.Repeat("0", 62),
		"underscore":       "0_" + strings.Repeat("0", 62),
		"every bit":        strings.Repeat("f", 64),
		"first spare bit":  "0000000001" + strings.Repeat("0", 54),
		"second word":      strings.Repeat("0", 16) + "1" + strings.Repeat("0", 47),
		"last digit":       strings.Repeat("0", 63) + "1",
		"upper-case digit": strings.Repeat("0", 15) + "A" + strings.Repeat("0", 48),
	} {
		if validPrivacyPurposeMaskV1(mask) || privacyPurposeMaskErrorV1(mask) == nil {
			t.Fatalf("%s: mask %q is accepted", name, mask)
		}
	}
}

// A refused mask gets the full check's own message.
func TestValidatePrivacyPurposeMaskV1KeepsTheThreeMessages(t *testing.T) {
	for _, test := range []struct {
		mask string
		want string
	}{
		{
			strings.Repeat("0", 63),
			`purpose mask "` + strings.Repeat("0", 63) + `" is not lowercase 256-bit hex`,
		},
		{
			strings.Repeat("0", 15) + "A" + strings.Repeat("0", 48),
			`purpose mask "` + strings.Repeat("0", 15) + "A" + strings.Repeat("0", 48) +
				`" is not lowercase 256-bit hex`,
		},
		{
			strings.Repeat("0", 15) + "g" + strings.Repeat("0", 48),
			`purpose mask "` + strings.Repeat("0", 15) + "g" + strings.Repeat("0", 48) +
				`" is invalid`,
		},
		{
			"0000000001" + strings.Repeat("0", 54),
			`purpose mask "0000000001` + strings.Repeat("0", 54) + `" sets a reserved bit`,
		},
		{
			strings.Repeat("0", 63) + "1",
			`purpose mask "` + strings.Repeat("0", 63) + `1" sets a reserved bit`,
		},
	} {
		err := validatePrivacyPurposeMaskV1(test.mask)
		if err == nil || err.Error() != test.want {
			t.Fatalf("mask %q: error = %v, want %q", test.mask, err, test.want)
		}
		if full := privacyPurposeMaskErrorV1(test.mask); full == nil || full.Error() != test.want {
			t.Fatalf("mask %q: the full check gives %v, want %q", test.mask, full, test.want)
		}
	}
	for _, mask := range privacyPurposeMasksForTestV1() {
		if err := validatePrivacyPurposeMaskV1(mask); err != nil {
			t.Fatalf("valid mask %q: %v", mask, err)
		}
	}
}

// intersectPrivacyMasksThroughBytesForTestV1 decodes both masks, joins
// the bytes and encodes the result.
func intersectPrivacyMasksThroughBytesForTestV1(t *testing.T, left, right string) string {
	t.Helper()
	leftBytes, leftErr := hex.DecodeString(left)
	rightBytes, rightErr := hex.DecodeString(right)
	if leftErr != nil || rightErr != nil || len(leftBytes) != len(rightBytes) {
		t.Fatalf("fixture masks %q and %q do not decode", left, right)
	}
	for index := range leftBytes {
		leftBytes[index] &= rightBytes[index]
	}
	return hex.EncodeToString(leftBytes)
}

func TestIntersectPrivacyPurposeMasksV1AnswersLikeTheByteIntersection(t *testing.T) {
	masks := privacyPurposeMasksForTestV1()
	for _, left := range masks {
		for _, right := range masks {
			got, err := IntersectPrivacyPurposeMasksV1(left, right)
			want := intersectPrivacyMasksThroughBytesForTestV1(t, left, right)
			if err != nil || got != want {
				t.Fatalf("%q and %q = %q, %v; want %q", left, right, got, err, want)
			}
			if err := validatePrivacyPurposeMaskV1(got); err != nil {
				t.Fatalf("%q and %q give an invalid mask: %v", left, right, err)
			}
		}
	}

	// A refused side gets its own message, and the left side is ruled on first.
	valid := PrivacyAllProductionPurposesV1
	short := strings.Repeat("0", 63)
	reserved := strings.Repeat("0", 63) + "1"
	for _, test := range []struct {
		name        string
		left, right string
		want        error
	}{
		{"left refused", short, valid, privacyPurposeMaskErrorV1(short)},
		{"right refused", valid, reserved, privacyPurposeMaskErrorV1(reserved)},
		{"both refused", short, reserved, privacyPurposeMaskErrorV1(short)},
		{"the same refused mask", reserved, reserved, privacyPurposeMaskErrorV1(reserved)},
	} {
		got, err := IntersectPrivacyPurposeMasksV1(test.left, test.right)
		if got != "" || err == nil || test.want == nil || err.Error() != test.want.Error() {
			t.Fatalf("%s: got %q, %v; want %v", test.name, got, err, test.want)
		}
	}
}
