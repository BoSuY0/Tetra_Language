package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"

	"tetra_language/tools/internal/nativebootstrapcapture"
)

const contractLimit = int64(nativebootstrapcapture.MaxContractBytes)

func run(args []string, stdout, stderr io.Writer) error {
	flags := flag.NewFlagSet("verify-native-bootstrap-capture", flag.ContinueOnError)
	flags.SetOutput(stderr)
	lockPath := flags.String("source-lock", "", "source lock JSON")
	intelPath := flags.String("intel", "", "Intel capture receipt JSON")
	amdPath := flags.String("amd", "", "AMD capture receipt JSON")
	outPath := flags.String("out", "", "pair verdict output")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if *lockPath == "" || *intelPath == "" || *amdPath == "" || *outPath == "" {
		return fmt.Errorf("VERIFY_REQUIRED_PATH_MISSING")
	}
	var lock nativebootstrapcapture.SourceLock
	if err := nativebootstrapcapture.LoadStrictJSON(*lockPath, &lock, contractLimit); err != nil {
		return err
	}
	var intel, amd nativebootstrapcapture.CaptureReceipt
	if err := nativebootstrapcapture.LoadStrictJSON(*intelPath, &intel, contractLimit); err != nil {
		return err
	}
	if err := nativebootstrapcapture.LoadStrictJSON(*amdPath, &amd, contractLimit); err != nil {
		return err
	}
	lockHash, err := nativebootstrapcapture.FileSHA256(*lockPath)
	if err != nil {
		return err
	}
	if intel.SourceLockSHA256 != lockHash || amd.SourceLockSHA256 != lockHash {
		return fmt.Errorf("SOURCE_LOCK_RECEIPT_MISMATCH")
	}
	result, err := nativebootstrapcapture.VerifyPair(lock, intel, amd)
	if err != nil {
		return err
	}
	result.IntelReceiptHash, err = nativebootstrapcapture.FileSHA256(*intelPath)
	if err != nil {
		return err
	}
	result.AMDReceiptHash, err = nativebootstrapcapture.FileSHA256(*amdPath)
	if err != nil {
		return err
	}
	if err := nativebootstrapcapture.WriteJSONAtomic(*outPath, result); err != nil {
		return err
	}
	return json.NewEncoder(stdout).Encode(result)
}

func main() {
	if err := run(os.Args[1:], os.Stdout, os.Stderr); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
