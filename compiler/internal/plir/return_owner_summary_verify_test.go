package plir

import (
	"strings"
	"testing"

	"tetra_language/compiler/internal/semantics"
)

func TestVerifyFunctionAcceptsCanonicalReturnOwnerSummary(t *testing.T) {
	fn := validReturnOwnerSummaryFunction(t)
	if err := VerifyFunction(fn); err != nil {
		t.Fatalf("VerifyFunction rejected canonical return owner summary: %v", err)
	}
}

func TestVerifyFunctionRejectsMalformedReturnOwnerSummary(t *testing.T) {
	tests := []struct {
		name      string
		mutate    func(*FunctionSummary)
		wantError string
	}{
		{
			name: "source past end",
			mutate: func(summary *FunctionSummary) {
				summary.ReturnOwnerSummary["left"][0].ParamIndex = 1
			},
			wantError: "invalid source parameter 1",
		},
		{
			name: "unknown marker",
			mutate: func(summary *FunctionSummary) {
				summary.ReturnOwnerSummary["left"][0] = ResourceProvenance{
					ParamIndex: semantics.SummaryParamUnknown,
				}
			},
			wantError: "invalid source parameter -2",
		},
		{
			name: "none marker",
			mutate: func(summary *FunctionSummary) {
				summary.ReturnOwnerSummary["left"][0].ParamIndex =
					semantics.SummaryParamNone
			},
			wantError: "invalid source parameter -1",
		},
		{
			name: "noncanonical result leaf",
			mutate: func(summary *FunctionSummary) {
				value := summary.ReturnOwnerSummary["left"]
				delete(summary.ReturnOwnerSummary, "left")
				summary.ReturnOwnerSummary["bad..left"] = value
			},
			wantError: `non-canonical path "bad..left"`,
		},
		{
			name: "duplicate provenance",
			mutate: func(summary *FunctionSummary) {
				value := summary.ReturnOwnerSummary["left"][0]
				summary.ReturnOwnerSummary["left"] = append(
					summary.ReturnOwnerSummary["left"],
					value,
				)
			},
			wantError: "contains duplicate provenance",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fn := validReturnOwnerSummaryFunction(t)
			tt.mutate(fn.Summary)
			err := VerifyFunction(fn)
			if err == nil || !strings.Contains(err.Error(), tt.wantError) {
				t.Fatalf("VerifyFunction error = %v, want containing %q", err, tt.wantError)
			}
		})
	}
}

func validReturnOwnerSummaryFunction(t *testing.T) Function {
	t.Helper()
	summary, err := FunctionSummaryFromFuncSig("swap", semantics.FuncSig{
		ParamNames:          []string{"pair"},
		ParamTypes:          []string{"Pair"},
		ParamOwnership:      []string{"borrow"},
		ReturnType:          "Pair",
		ReturnRegionParam:   semantics.SummaryParamNone,
		ReturnResourceParam: semantics.SummaryParamNone,
		ReturnOwnerSummary: semantics.ReturnResourceSummary{
			"left":  {{ParamIndex: 0, ParamPath: "right"}},
			"right": {{ParamIndex: 0, ParamPath: "left"}},
		},
	})
	if err != nil {
		t.Fatalf("FunctionSummaryFromFuncSig: %v", err)
	}
	return Function{
		Name:    "swap",
		Module:  "pkg",
		Summary: summary,
	}
}
