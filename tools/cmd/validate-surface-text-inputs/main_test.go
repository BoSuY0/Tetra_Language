package main

import "testing"

func TestValidatorPinsActiveTextProfileDigest(t *testing.T) {
	const (
		predecessor = "32eb15790579ccdf007deaabe7dd14327d79d5280650ea753a19ea3c7f40f09c"
		active      = "e8f4b5e4a01b474e1cd6a7c264a3dd5bc0bd7af54e0ccf25ea5e4851b29fbda0"
	)
	if textProfileSHA != active {
		t.Fatalf("validator text profile digest = %s, want V63 %s", textProfileSHA, active)
	}
	if textProfileSHA == predecessor {
		t.Fatal("validator accepts the predecessor text profile digest")
	}
}
