package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"maps"

	"tetra_language/tools/internal/verify/testallplan"
	"tetra_language/tools/internal/verify/unicodefacts"
)

type bidiCharacterExpectedScope struct {
	Profile              string             `json:"profile"`
	RosterSHA256         string             `json:"roster_sha256"`
	FamilyRevisionSHA256 string             `json:"family_revision_sha256"`
	CaseID               string             `json:"case_id"`
	Scope                unicodefacts.Scope `json:"scope"`
}

type bidiCharacterCustody struct {
	ExpectedSHA256 string               `json:"expected_sha256"`
	Binding        unicodefacts.Binding `json:"binding"`
}

func reconcileBidiCharacter(root string, args []string, out, diagnostic io.Writer) int {
	flags := flag.NewFlagSet("reconcile-bidi-character", flag.ContinueOnError)
	flags.SetOutput(diagnostic)
	approved := flags.String("approved", "", "exact approved source commit")
	rosterPath := flags.String("roster", "", "externally selected 23-batch roster file")
	rosterPin := flags.String("roster-sha256", "", "independently expected roster SHA-256")
	expectedPath := flags.String("expected", "", "independently expected attempt and case file")
	expectedPin := flags.String("expected-sha256", "", "independently expected scope file SHA-256")
	bindingPath := flags.String("binding", "", "separately supplied original-receipt custody file")
	bindingPin := flags.String("binding-sha256", "", "independently expected custody file SHA-256")
	dir := flags.String("receipts", "", "absolute private directory holding the original receipt")
	if err := flags.Parse(args); err == flag.ErrHelp {
		return 0
	} else if err != nil || flags.NArg() != 0 || !fullObjectID.MatchString(*approved) ||
		*rosterPath == "" || *expectedPath == "" || *bindingPath == "" || *dir == "" ||
		!goRosterDigest.MatchString(*rosterPin) || !goRosterDigest.MatchString(*expectedPin) ||
		!goRosterDigest.MatchString(*bindingPin) {
		fmt.Fprintln(diagnostic, "BidiCharacter reconciliation requires all input files and pins")
		return 4
	}
	ctx := context.Background()
	result, err := reconcileBidiCharacterFiles(ctx, root, *approved, *rosterPath, *rosterPin,
		*expectedPath, *expectedPin, *bindingPath, *bindingPin, *dir)
	if err != nil {
		fmt.Fprintln(diagnostic, "BidiCharacter reconciliation unavailable:", err)
		return 2
	}
	report := struct {
		Result      unicodefacts.Result `json:"local_result"`
		Unavailable []string            `json:"unavailable"`
	}{result, []string{
		"other BidiCharacter batches", "BidiCharacter ranges and default samples",
		"LineBreak batches", "native Unicode rejection calls",
		"runtime attestation and protected admission",
	}}
	if err := json.NewEncoder(out).Encode(report); err != nil {
		fmt.Fprintln(diagnostic, "write BidiCharacter reconciliation:", err)
		return 2
	}
	switch result.Outcome {
	case unicodefacts.LocalMatch:
		return 0
	case unicodefacts.LocalMismatch:
		return 1
	default:
		return 2
	}
}

func reconcileBidiCharacterFiles(ctx context.Context, root, approved, rosterPath, rosterPin,
	expectedPath, expectedPin, bindingPath, bindingPin, dir string,
) (unicodefacts.Result, error) {
	var expected bidiCharacterExpectedScope
	err := readPinnedGoRosterJSON(expectedPath, expectedPin, "BidiCharacter expected scope", &expected)
	if err != nil {
		return unicodefacts.Result{}, err
	}
	var custody bidiCharacterCustody
	err = readPinnedGoRosterJSON(bindingPath, bindingPin, "BidiCharacter receipt custody", &custody)
	if err != nil {
		return unicodefacts.Result{}, err
	}
	scope := expected.Scope
	c := unicodefacts.Case{Subject: "bidi", ID: expected.CaseID}
	if expected.Profile != testallplan.ExhaustiveUnicodeProfile ||
		expected.RosterSHA256 != rosterPin ||
		scope.Kind != unicodefacts.WholeFileScope || scope.Target != unicodefacts.Target ||
		custody.ExpectedSHA256 != expectedPin ||
		custody.Binding.Scope != scope || custody.Binding.Case != c {
		return unicodefacts.Result{}, fmt.Errorf("BidiCharacter custody does not match expected scope")
	}
	approvedTree, _, err := fullCommitTree(ctx, root, approved)
	if err != nil {
		return unicodefacts.Result{}, err
	}
	inventory, err := readNestedInventory(
		ctx, root, approved, approvedTree, expected.Profile, scope.Target,
	)
	if err != nil {
		return unicodefacts.Result{}, err
	}
	selection := bidiCharacterReleaseInventory{NestedInventory: inventory}
	err = addApprovedBidiCharacterRoster(ctx, root, rosterPath, rosterPin, &selection)
	if err != nil {
		return unicodefacts.Result{}, err
	}
	family, roster := selection.Families[1], selection.BidiCharacterExpectations
	switches := map[string]string{unicodeSwitch: scope.Exhaustive,
		"TETRA_BIDI_CASE_START": scope.BidiStart, "TETRA_BIDI_CASE_END": scope.BidiEnd}
	if expected.FamilyRevisionSHA256 != family.RevisionSHA256 ||
		!maps.Equal(family.Environment, switches) ||
		!fullObjectID.MatchString(scope.CandidateSHA) || !fullObjectID.MatchString(scope.CandidateTree) ||
		!goRosterDigest.MatchString(scope.SourceRevisionSHA256) ||
		!goRosterDigest.MatchString(scope.EnvironmentSHA256) {
		return unicodefacts.Result{}, fmt.Errorf("expected attempt differs from selected family scope")
	}
	commit, err := gitRead(
		ctx, root, nil, "rev-parse", "--verify", "--end-of-options", scope.CandidateSHA+"^{commit}",
	)
	if err != nil || string(commit) != scope.CandidateSHA+"\n" {
		return unicodefacts.Result{}, fmt.Errorf("expected BidiCharacter candidate commit is unavailable")
	}
	tree, err := gitRead(
		ctx, root, nil, "rev-parse", "--verify", "--end-of-options", scope.CandidateSHA+"^{tree}",
	)
	if err != nil || string(tree) != scope.CandidateTree+"\n" {
		return unicodefacts.Result{}, fmt.Errorf("expected BidiCharacter candidate tree does not match")
	}
	err = requireNestedRevisions(ctx, root, scope.CandidateTree, selection.NestedInventory)
	if err != nil {
		return unicodefacts.Result{}, err
	}
	for _, batch := range roster.Batches {
		if batch.CaseID != c.ID {
			continue
		}
		e := unicodefacts.Expectation{
			Case: c, Mode: roster.Mode, FixturePath: roster.FixturePath,
			Fixture: roster.Fixture, Checker: roster.Checker, Frame: batch.Frame, Status: batch.Status,
		}
		results, err := unicodefacts.Reconcile(dir, scope, []unicodefacts.Expectation{e},
			[]unicodefacts.Binding{custody.Binding})
		if err != nil {
			return unicodefacts.Result{}, err
		}
		return results[0], nil
	}
	return unicodefacts.Result{}, fmt.Errorf("case is not a pinned normal BidiCharacter batch")
}
