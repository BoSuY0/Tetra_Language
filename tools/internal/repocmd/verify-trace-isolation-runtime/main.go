package command

import (
	"flag"
	"fmt"
	"os"
	"time"
)

func main() {
	var rawRoot string
	var independent bool
	var prepare bool
	var extractSerial bool
	var publishStage string
	var repository string
	var qemu string
	var qemuOpened string
	var capabilityReceipt string
	var buildReceipt string
	var overlay string
	var combinedInitramfs string
	var verifier string
	var serial string
	var output string

	flag.StringVar(&rawRoot, "raw", "", "raw V1-041V evidence root")
	flag.BoolVar(&independent, "independent", false, "independently recompute every runtime claim")
	flag.BoolVar(
		&prepare,
		"prepare-authority",
		false,
		"validate authority and write raw authority.json",
	)
	flag.BoolVar(
		&extractSerial,
		"extract-serial",
		false,
		"extract one canonical guest boot document",
	)
	flag.StringVar(
		&publishStage,
		"publish-stage",
		"",
		"verify, sync, and publish a raw evidence directory without replacement",
	)
	flag.StringVar(&repository, "repo", "", "repository root (auto-detected when empty)")
	flag.StringVar(&qemu, "qemu", "", "absolute opened QEMU executable path")
	flag.StringVar(
		&qemuOpened,
		"qemu-opened",
		"",
		"already-open QEMU descriptor path used only by the capture producer",
	)
	flag.StringVar(&capabilityReceipt, "capability-receipt", "", "external capability receipt")
	flag.StringVar(&buildReceipt, "build-receipt", "", "V1-041T build receipt")
	flag.StringVar(&overlay, "runtime-overlay", "", "V1-041V runtime overlay cpio")
	flag.StringVar(&combinedInitramfs, "combined-initramfs", "", "base plus runtime overlay cpio")
	flag.StringVar(
		&verifier,
		"verifier",
		"",
		"independent verifier executable copied into raw evidence",
	)
	flag.StringVar(&serial, "serial", "", "captured QEMU serial transcript")
	flag.StringVar(&output, "out", "", "create-once output path")
	flag.Parse()

	if flag.NArg() != 0 {
		fatalRuntime("ARGUMENT_INVALID", "unexpected positional argument")
	}
	modes := 0
	if independent {
		modes++
	}
	if prepare {
		modes++
	}
	if extractSerial {
		modes++
	}
	if publishStage != "" {
		modes++
	}
	if modes != 1 {
		fatalRuntime("ARGUMENT_INVALID", "select exactly one operation")
	}

	var err error
	switch {
	case independent:
		if rawRoot == "" || prepare || extractSerial || repository != "" ||
			qemu != "" || qemuOpened != "" || capabilityReceipt != "" || buildReceipt != "" ||
			overlay != "" || combinedInitramfs != "" || verifier != "" || serial != "" || output != "" || publishStage != "" {
			fatalRuntime("ARGUMENT_INVALID", "--independent requires only --raw")
		}
		err = verifyRawRoot(rawRoot)
		if err == nil {
			fmt.Fprintln(os.Stdout, "TETRA_TRACE_ISOLATION_RUNTIME_VALID")
		}
	case prepare:
		if rawRoot != "" || independent || extractSerial || serial != "" || publishStage != "" ||
			qemu == "" || capabilityReceipt == "" || buildReceipt == "" ||
			overlay == "" || combinedInitramfs == "" || verifier == "" || output == "" {
			fatalRuntime("ARGUMENT_INVALID", "incomplete --prepare-authority arguments")
		}
		err = prepareAuthority(authorityOptions{
			Repository:        repository,
			QEMU:              qemu,
			QEMUOpened:        qemuOpened,
			CapabilityReceipt: capabilityReceipt,
			BuildReceipt:      buildReceipt,
			Overlay:           overlay,
			CombinedInitramfs: combinedInitramfs,
			Verifier:          verifier,
			Output:            output,
			Now:               time.Now().UTC(),
		})
	case extractSerial:
		if rawRoot != "" || independent || prepare || repository != "" || publishStage != "" ||
			qemu != "" || qemuOpened != "" || capabilityReceipt != "" || buildReceipt != "" ||
			overlay != "" || combinedInitramfs != "" || verifier != "" || serial == "" || output == "" {
			fatalRuntime("ARGUMENT_INVALID", "--extract-serial requires --serial and --out")
		}
		err = extractSerialBoot(serial, output)
	case publishStage != "":
		if rawRoot != "" || independent || prepare || extractSerial || repository != "" ||
			qemu != "" || qemuOpened != "" || capabilityReceipt != "" || buildReceipt != "" || overlay != "" ||
			combinedInitramfs != "" || verifier != "" || serial != "" || output == "" {
			fatalRuntime(
				"ARGUMENT_INVALID",
				"--publish-stage requires only --publish-stage and --out",
			)
		}
		if err = verifyRawRoot(publishStage); err == nil {
			err = publishRuntimeDirectory(publishStage, output)
		}
	}
	if err != nil {
		if coded, ok := err.(*runtimeError); ok {
			fatalRuntime(coded.Code, coded.Detail)
		}
		fatalRuntime("TRACE_RUNTIME_INVALID", err.Error())
	}
}

func fatalRuntime(code, detail string) {
	fmt.Fprintf(os.Stderr, "%s: %s\n", code, detail)
	os.Exit(1)
}

// Main runs this tool with the selected command arguments.
func Main() { main() }
