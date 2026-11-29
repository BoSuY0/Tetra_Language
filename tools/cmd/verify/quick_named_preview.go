package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
)

type quickNamedPreview struct {
	Schema                string      `json:"schema"`
	Advisory              bool        `json:"advisory"`
	Status                string      `json:"status"`
	Base                  string      `json:"base,omitempty"`
	Head                  string      `json:"head,omitempty"`
	BaseTree              string      `json:"base_tree,omitempty"`
	HeadTree              string      `json:"head_tree,omitempty"`
	ContractSHA256        string      `json:"contract_sha256,omitempty"`
	Admission             string      `json:"admission"`
	Execution             string      `json:"execution"`
	RequiredCheckEligible bool        `json:"required_check_eligible"`
	Core                  []quickUnit `json:"mandatory_core_outstanding"`
	Broad                 string      `json:"retained_broad_check"`
	Unchecked             string      `json:"unchecked"`
	Planned               []string    `json:"planned_tests"`
	Reasons               []string    `json:"reasons,omitempty"`
}

func planQuickNamed(root string, args []string, out, diagnostic io.Writer) int {
	flags := flag.NewFlagSet("plan-quick-named", flag.ContinueOnError)
	flags.SetOutput(diagnostic)
	base := flags.String("base", "", "trusted comparison base ref")
	head := flags.String("head", "", "candidate ref checked out without local changes")
	if err := flags.Parse(args); err != nil || *base == "" || *head == "" || flags.NArg() != 0 {
		fmt.Fprintln(diagnostic, "usage: verify plan-quick-named --base REF --head REF")
		return 4
	}
	plan, tests, err := planQuickRun(context.Background(), root, *base, *head)
	preview := quickNamedPreview{
		Schema: "tetra.verify.advisory-quick-named-preview.v1", Advisory: true,
		Status: "broader_required", Base: plan.Base, Head: plan.Head,
		BaseTree: plan.BaseTree, HeadTree: plan.HeadTree, ContractSHA256: plan.ContractSHA256,
		Admission: "not_checked", Execution: "not_executed",
		Core: append([]quickUnit{}, plan.Core...), Broad: quickProfile + "/" + quickBroadCheck,
		Unchecked: quickRunUnchecked, Planned: []string{},
	}
	if err != nil {
		preview.Reasons = []string{err.Error()}
	} else {
		preview.Status = "source_selected"
		for _, test := range tests {
			preview.Planned = append(preview.Planned, test.ID())
		}
	}
	encoder := json.NewEncoder(out)
	encoder.SetIndent("", "  ")
	if err := encoder.Encode(preview); err != nil {
		fmt.Fprintln(diagnostic, "write named quick preview:", err)
		return 2
	}
	if preview.Status == "broader_required" {
		return 4
	}
	return 0
}
