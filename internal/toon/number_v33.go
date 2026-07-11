package toon

import (
	"math/big"
	"strings"
)

func canonicalNumber(raw string) (string, error) {
	if !validJSONNumber(raw) {
		return "", toonError(CodeInvalidScalar, 0, 0, "invalid JSON number")
	}
	negative := strings.HasPrefix(raw, "-")
	if negative {
		raw = raw[1:]
	}
	exponent := new(big.Int)
	if index := strings.IndexAny(raw, "eE"); index >= 0 {
		if _, ok := exponent.SetString(strings.TrimPrefix(raw[index+1:], "+"), 10); !ok {
			return "", toonError(CodeInvalidScalar, 0, 0, "invalid JSON exponent")
		}
		raw = raw[:index]
	}
	integer, fraction := raw, ""
	if index := strings.IndexByte(raw, '.'); index >= 0 {
		integer, fraction = raw[:index], raw[index+1:]
	}
	digits := integer + fraction
	leading := 0
	for leading < len(digits) && digits[leading] == '0' {
		leading++
	}
	if leading == len(digits) {
		return "0", nil
	}
	digits = digits[leading:]
	for len(digits) > 1 && digits[len(digits)-1] == '0' {
		digits = digits[:len(digits)-1]
	}
	magnitudeBig := new(big.Int).Add(exponent, big.NewInt(int64(len(integer)-leading-1)))
	var out string
	if magnitudeBig.IsInt64() && magnitudeBig.Int64() >= -6 && magnitudeBig.Int64() < 21 {
		magnitude := int(magnitudeBig.Int64())
		decimalPos := magnitude + 1
		switch {
		case decimalPos <= 0:
			out = "0." + strings.Repeat("0", -decimalPos) + digits
		case decimalPos >= len(digits):
			out = digits + strings.Repeat("0", decimalPos-len(digits))
		default:
			out = digits[:decimalPos] + "." + digits[decimalPos:]
		}
		if strings.Contains(out, ".") {
			out = strings.TrimRight(strings.TrimRight(out, "0"), ".")
		}
		if out == "" {
			out = "0"
		}
	} else {
		coefficient := digits[:1]
		if len(digits) > 1 {
			coefficient += "." + strings.TrimRight(digits[1:], "0")
			coefficient = strings.TrimSuffix(coefficient, ".")
		}
		sign := "+"
		if magnitudeBig.Sign() < 0 {
			sign = ""
		}
		out = coefficient + "e" + sign + magnitudeBig.String()
	}
	if negative && out != "0" {
		out = "-" + out
	}
	return out, nil
}
