package x64_test

import (
	"testing"

	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/format/tobj"
)

func TestTOBJEmittedISAWireNamesMatchTypedX64Requirements(t *testing.T) {
	for _, tc := range []struct {
		wire        string
		requirement x64.EmittedISARequirement
	}{
		{tobj.EmittedISARequirementPortable, x64.EmittedISARequirementPortable},
		{tobj.EmittedISARequirementIntelAVX2, x64.EmittedISARequirementIntelAVX2},
		{tobj.EmittedISARequirementIntelAVX512F, x64.EmittedISARequirementIntelAVX512F},
	} {
		if tc.wire != tc.requirement.String() {
			t.Fatalf(
				"TOBJ emitted ISA wire name %q does not match typed requirement %q",
				tc.wire,
				tc.requirement,
			)
		}
	}
}
