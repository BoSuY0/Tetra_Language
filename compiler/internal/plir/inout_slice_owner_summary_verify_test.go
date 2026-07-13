package plir

import (
	"strings"
	"testing"

	"tetra_language/compiler/internal/semantics"
)

func TestVerifyFunctionAcceptsCanonicalInoutSliceOwnerSummary(t *testing.T) {
	fn := validInoutSliceOwnerSummaryFunction(t)

	if err := VerifyFunction(fn); err != nil {
		t.Fatalf("VerifyFunction rejected canonical inout slice owner summary: %v", err)
	}
}

func TestVerifyFunctionRejectsMalformedInoutSliceOwnerSummary(t *testing.T) {
	tests := []struct {
		name      string
		mutate    func(*FunctionSummary)
		wantError string
	}{
		{
			name: "negative destination parameter",
			mutate: func(summary *FunctionSummary) {
				summary.InoutSliceOwnerSummary[-1] = summary.InoutSliceOwnerSummary[1]
				delete(summary.InoutSliceOwnerSummary, 1)
			},
			wantError: "invalid destination parameter -1",
		},
		{
			name: "destination parameter past end",
			mutate: func(summary *FunctionSummary) {
				summary.InoutSliceOwnerSummary[2] = summary.InoutSliceOwnerSummary[1]
				delete(summary.InoutSliceOwnerSummary, 1)
			},
			wantError: "invalid destination parameter 2",
		},
		{
			name: "destination is not inout",
			mutate: func(summary *FunctionSummary) {
				summary.ParamOwnership[1] = "borrow"
			},
			wantError: "destination parameter 1 is not inout",
		},
		{
			name: "invalid negative source parameter",
			mutate: func(summary *FunctionSummary) {
				summary.InoutSliceOwnerSummary[1]["payload"][0].ParamIndex = -3
			},
			wantError: "invalid source parameter -3",
		},
		{
			name: "source parameter past end",
			mutate: func(summary *FunctionSummary) {
				summary.InoutSliceOwnerSummary[1]["payload"][0].ParamIndex = 2
			},
			wantError: "invalid source parameter 2",
		},
		{
			name: "none marker carries path",
			mutate: func(summary *FunctionSummary) {
				summary.InoutSliceOwnerSummary[1]["payload"][0] = ResourceProvenance{
					ParamIndex: semantics.SummaryParamNone,
					ParamPath:  "source",
				}
			},
			wantError: "marker source cannot have path",
		},
		{
			name: "unknown marker carries path",
			mutate: func(summary *FunctionSummary) {
				summary.InoutSliceOwnerSummary[1]["payload"][0] = ResourceProvenance{
					ParamIndex: semantics.SummaryParamUnknown,
					ParamPath:  "source",
				}
			},
			wantError: "marker source cannot have path",
		},
		{
			name: "noncanonical destination leaf path",
			mutate: func(summary *FunctionSummary) {
				provenance := summary.InoutSliceOwnerSummary[1]["payload"]
				delete(summary.InoutSliceOwnerSummary[1], "payload")
				summary.InoutSliceOwnerSummary[1]["bad..leaf"] = provenance
			},
			wantError: `non-canonical path "bad..leaf"`,
		},
		{
			name: "noncanonical source path",
			mutate: func(summary *FunctionSummary) {
				summary.InoutSliceOwnerSummary[1]["payload"][0] = ResourceProvenance{
					ParamIndex: 0,
					ParamPath:  ".source",
				}
			},
			wantError: `non-canonical path ".source"`,
		},
		{
			name: "duplicate provenance",
			mutate: func(summary *FunctionSummary) {
				provenance := summary.InoutSliceOwnerSummary[1]["payload"][0]
				summary.InoutSliceOwnerSummary[1]["payload"] = append(
					summary.InoutSliceOwnerSummary[1]["payload"],
					provenance,
				)
			},
			wantError: "contains duplicate provenance",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fn := validInoutSliceOwnerSummaryFunction(t)
			tt.mutate(fn.Summary)

			err := VerifyFunction(fn)
			if err == nil || !strings.Contains(err.Error(), tt.wantError) {
				t.Fatalf(
					"VerifyFunction error = %v, want containing %q",
					err,
					tt.wantError,
				)
			}
		})
	}
}

func validInoutSliceOwnerSummaryFunction(t *testing.T) Function {
	t.Helper()
	summary, err := FunctionSummaryFromFuncSig("store", semantics.FuncSig{
		ParamNames:          []string{"source", "destination"},
		ParamTypes:          []string{"[]u8", "[]u8"},
		ParamOwnership:      []string{"consume", "inout"},
		ReturnType:          "i32",
		ReturnRegionParam:   semantics.SummaryParamNone,
		ReturnResourceParam: semantics.SummaryParamNone,
		InoutSliceOwnerSummary: map[int]semantics.ReturnResourceSummary{
			1: {
				"payload": {
					{ParamIndex: 0, ParamPath: "source.bytes"},
					{ParamIndex: semantics.SummaryParamNone},
					{ParamIndex: semantics.SummaryParamUnknown},
				},
			},
		},
	})
	if err != nil {
		t.Fatalf("FunctionSummaryFromFuncSig: %v", err)
	}
	return Function{
		Name:    "store",
		Module:  "pkg",
		Summary: summary,
	}
}
