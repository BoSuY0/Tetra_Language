package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"tetra_language/tools/internal/nativebootstrapcapture"
)

const contractLimit = int64(nativebootstrapcapture.MaxContractBytes)

func run(args []string, stdout, stderr io.Writer) error {
	flags := flag.NewFlagSet("capture-native-bootstrap-sources", flag.ContinueOnError)
	flags.SetOutput(stderr)
	mode := flags.String("mode", "", "capture mode: fixture or live")
	site := flags.String("site", "", "capture site identity")
	lockPath := flags.String("source-lock", "", "source lock JSON")
	capabilityPath := flags.String("capability-receipt", "", "external capability receipt JSON")
	matrixPath := flags.String("authentication-matrix", "", "source authentication matrix JSON")
	fixtureRoot := flags.String("fixture-root", "", "fixture byte root")
	casRoot := flags.String("cas-root", "", "content-addressed storage root")
	caBundle := flags.String("ca-bundle", "", "frozen PEM CA bundle")
	outPath := flags.String("out", "", "capture receipt output")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if *mode != "fixture" && *mode != "live" {
		return fmt.Errorf("CAPTURE_MODE_INVALID")
	}
	if *site != "intel" && *site != "amd" {
		return fmt.Errorf("CAPTURE_SITE_INVALID")
	}
	if *capabilityPath == "" {
		return fmt.Errorf("CAPABILITY_RECEIPT_REQUIRED")
	}
	if *lockPath == "" || *outPath == "" {
		return fmt.Errorf("CAPTURE_REQUIRED_PATH_MISSING")
	}
	if *matrixPath == "" && *mode == "fixture" && *fixtureRoot != "" {
		*matrixPath = filepath.Join(*fixtureRoot, "authentication-matrix.json")
	}
	if *matrixPath == "" {
		return fmt.Errorf("AUTHENTICATION_MATRIX_REQUIRED")
	}

	var lock nativebootstrapcapture.SourceLock
	if err := nativebootstrapcapture.LoadStrictJSON(*lockPath, &lock, contractLimit); err != nil {
		return err
	}
	var capability nativebootstrapcapture.CapabilityReceipt
	if err := nativebootstrapcapture.LoadStrictJSON(*capabilityPath, &capability, contractLimit); err != nil {
		return err
	}
	if err := nativebootstrapcapture.ValidateCapability(
		capability, *site, nativebootstrapcapture.DestinationSetSHA256(lock), time.Now().UTC(),
	); err != nil {
		return err
	}
	var matrix nativebootstrapcapture.AuthenticationMatrix
	if err := nativebootstrapcapture.LoadStrictJSON(*matrixPath, &matrix, contractLimit); err != nil {
		return err
	}

	var receipt nativebootstrapcapture.CaptureReceipt
	var err error
	if *mode == "fixture" {
		if *fixtureRoot == "" {
			return fmt.Errorf("FIXTURE_ROOT_REQUIRED")
		}
		receipt, err = nativebootstrapcapture.CaptureFixture(
			*lockPath, lock, *capabilityPath, capability, *matrixPath, matrix, *fixtureRoot,
		)
	} else {
		if *casRoot == "" || *caBundle == "" {
			return fmt.Errorf("CAS_ROOT_AND_FROZEN_CA_BUNDLE_REQUIRED")
		}
		receipt, err = nativebootstrapcapture.CaptureLive(
			context.Background(), *lockPath, lock, *capabilityPath, capability, *matrixPath, matrix, *caBundle, *casRoot,
		)
	}
	if err != nil {
		return err
	}
	if err := nativebootstrapcapture.WriteJSONAtomic(*outPath, receipt); err != nil {
		return err
	}
	return json.NewEncoder(stdout).Encode(map[string]any{
		"mode": *mode, "output": *outPath, "promotion_eligible": false,
		"site_id": receipt.SiteID, "source_count": len(receipt.Rows), "status": "captured",
	})
}

func main() {
	if err := run(os.Args[1:], os.Stdout, os.Stderr); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
