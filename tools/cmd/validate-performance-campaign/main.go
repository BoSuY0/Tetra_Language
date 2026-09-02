package main

import (
	"flag"
	"fmt"
	"os"
	"strings"

	"tetra_language/tools/cmd/validate-performance-campaign/actorv1"
	"tetra_language/tools/cmd/validate-performance-campaign/campaignv1"
)

func main() {
	profilePath := flag.String(
		"profile",
		"docs/release/v1_0/perf-profile-linux-x64.v1.json",
		"immutable Linux-x64 performance profile",
	)
	campaignPath := flag.String("campaign", "", "raw campaign JSON")
	fixture := flag.String("fixture", "", "test-only implementation fixture")
	actorProfilePath := flag.String(
		"actor-profile", "", "immutable P20 Actor parity profile",
	)
	receiptPath := flag.String("receipt", "", "validation-only receipt output")
	flag.Parse()
	if flag.NArg() != 0 {
		fmt.Fprintln(os.Stderr, "unexpected positional arguments")
		os.Exit(2)
	}
	if *actorProfilePath != "" {
		if *campaignPath == "" || *fixture != "" || *receiptPath == "" {
			fmt.Fprintln(
				os.Stderr,
				"Actor mode requires --actor-profile FILE --campaign FILE --receipt FILE",
			)
			os.Exit(2)
		}
		runActorCampaign(*actorProfilePath, *campaignPath, *receiptPath)
		return
	}
	if *receiptPath != "" || (*campaignPath == "") == (*fixture == "") {
		fmt.Fprintln(os.Stderr, "use exactly one of --campaign FILE or --fixture memory-red")
		os.Exit(2)
	}
	profile, profileRaw, err := campaignv1.LoadProfile(*profilePath)
	if err != nil {
		fail(err)
	}
	var campaign campaignv1.Campaign
	if *fixture != "" {
		if *fixture != "memory-red" {
			fail(fmt.Errorf("unknown performance campaign fixture %q", *fixture))
		}
		campaign = campaignv1.NewMemoryRedCampaign(profileRaw)
	} else {
		raw, readErr := os.ReadFile(*campaignPath)
		if readErr != nil {
			fail(readErr)
		}
		campaign, err = campaignv1.DecodeCampaign(raw)
		if err != nil {
			fail(err)
		}
	}
	verdict, err := campaignv1.ValidateCampaign(profile, profileRaw, campaign)
	if err != nil {
		fail(err)
	}
	raw, err := campaignv1.MarshalCanonical(verdict)
	if err != nil {
		fail(err)
	}
	if _, err := os.Stdout.Write(raw); err != nil {
		fail(err)
	}
	if *fixture == "" && verdict.Status != "PASS" {
		os.Exit(1)
	}
}

func runActorCampaign(profilePath, campaignPath, receiptPath string) {
	profile, profileRaw, err := actorv1.LoadProfile(profilePath)
	if err != nil {
		fail(err)
	}
	campaignRaw, err := os.ReadFile(campaignPath)
	if err != nil {
		fail(err)
	}
	campaign, err := actorv1.DecodeCampaign(campaignRaw)
	if err != nil {
		fail(err)
	}
	receipt, err := actorv1.ValidateCampaign(profile, profileRaw, campaignRaw, campaign)
	if err != nil {
		fail(err)
	}
	raw, err := actorv1.MarshalCanonical(receipt)
	if err != nil {
		fail(err)
	}
	if err := writeExclusive(receiptPath, raw); err != nil {
		fail(err)
	}
	if _, err := os.Stdout.Write(raw); err != nil {
		fail(err)
	}
	if receipt.Status != "PASS" {
		os.Exit(1)
	}
}

func writeExclusive(path string, raw []byte) error {
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	defer file.Close()
	if _, err := file.Write(raw); err != nil {
		return err
	}
	return file.Sync()
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, strings.TrimSpace(err.Error()))
	os.Exit(1)
}
