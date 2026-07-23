//go:build linux && amd64

package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"time"

	contract "tetra_language/tools/internal/nativebootstrapcontract"
	publication "tetra_language/tools/internal/nativepublication"
)

type options struct {
	publicationRootFD, qualificationFD, architectureFD, productionFD int
	receiptFD, stagingRootFD, candidateFD, sourceSetFD               int
}

func parseOptions(args []string) (options, error) {
	flags := flag.NewFlagSet("publish-a8-product-binding", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	var value options
	flags.IntVar(&value.publicationRootFD, "publication-root-fd", -1, "")
	flags.IntVar(&value.qualificationFD, "qualification-fd", -1, "")
	flags.IntVar(&value.architectureFD, "architecture-reviews-fd", -1, "")
	flags.IntVar(&value.productionFD, "production-reviews-fd", -1, "")
	flags.IntVar(&value.receiptFD, "receipt-fd", -1, "")
	flags.IntVar(&value.stagingRootFD, "staging-root-fd", -1, "")
	flags.IntVar(&value.candidateFD, "candidate-fd", -1, "")
	flags.IntVar(&value.sourceSetFD, "source-set-fd", -1, "")
	if err := flags.Parse(args); err != nil || flags.NArg() != 0 {
		return value, errors.New("NATIVE_SCHEMA_MISMATCH: invalid argument grammar")
	}
	if value.publicationRootFD != 10 || value.qualificationFD != 11 ||
		value.architectureFD != 12 || value.productionFD != 13 ||
		value.receiptFD != 14 || value.stagingRootFD != 15 ||
		value.candidateFD != 16 || value.sourceSetFD != 17 {
		return value, errors.New("NATIVE_SCHEMA_MISMATCH: descriptor profile mismatch")
	}
	return value, nil
}

func run(args []string) error {
	options, err := parseOptions(args)
	if err != nil {
		return err
	}
	if err := contract.RequireNewFD(options.receiptFD); err != nil {
		return err
	}
	inputs, err := publication.ReadProductInputs(
		options.qualificationFD, options.architectureFD,
		options.productionFD, options.candidateFD, options.sourceSetFD,
	)
	if err != nil {
		return writeFailure(
			options.receiptFD, "NATIVE_SCHEMA_MISMATCH", err,
			contract.SHA256([]byte(err.Error())),
		)
	}
	report, err := publication.ValidateProductInputs(inputs)
	if err != nil {
		class := "NATIVE_SCHEMA_MISMATCH"
		if contains(err.Error(), "A8_PRODUCT_REVIEW_INCOMPLETE") {
			class = "A8_PRODUCT_REVIEW_INCOMPLETE"
		}
		return writeFailure(
			options.receiptFD, class, err, inputs.Candidate.ObjectID,
		)
	}
	_, publishErr := publication.PublishPrepared(publication.PublishRequest{
		PublicationRootFD: options.publicationRootFD,
		StagingRootFD:     options.stagingRootFD,
		Product:           inputs,
		ValidationReport:  report,
		PublisherSHA256:   contract.ExecutableSHA256(),
		LockTimeout:       60 * time.Second,
		ReceiptWriter: func(raw []byte) error {
			return contract.WriteNewFD(options.receiptFD, raw)
		},
	})
	if publishErr == nil || errors.Is(
		publishErr, publication.ErrPublicationConflict,
	) {
		return publishErr
	}
	if contract.RequireNewFD(options.receiptFD) == nil {
		return writeFailure(
			options.receiptFD, classifyPublicationFailure(publishErr),
			publishErr, inputs.Candidate.ObjectID,
		)
	}
	return publishErr
}

func classifyPublicationFailure(err error) string {
	for _, class := range []string{
		"A8_PRODUCT_GENERATION_EXHAUSTED",
		"A8_PRODUCT_LOCK_IDENTITY_MISMATCH",
		"A8_PRODUCT_LOCK_TIMEOUT",
		"A8_PRODUCT_POINTER_STALE",
		"A8_PRODUCT_PUBLICATION_CONFLICT",
		"A8_PRODUCT_PUBLICATION_IO_FAILED",
		"A8_PRODUCT_PUBLICATION_RECOVERY_FAILED",
		"A8_PRODUCT_REVIEW_INCOMPLETE",
		"NATIVE_SCHEMA_MISMATCH",
	} {
		if contains(err.Error(), class) {
			return class
		}
	}
	return "A8_PRODUCT_PUBLICATION_IO_FAILED"
}

func contains(value, fragment string) bool {
	for index := 0; index+len(fragment) <= len(value); index++ {
		if value[index:index+len(fragment)] == fragment {
			return true
		}
	}
	return false
}

func writeFailure(
	fd int, class string, cause error, inputSetID string,
) error {
	receipt := contract.FailureReceipt(
		"TD-010F-A8-PRODUCT-CAPSULE-V3-P339",
		"publish-a8-product-binding",
		"7ecd55cf7d8cefa55960882062cfae6044f84e53a81c7808971fc38ff7747625",
		class, inputSetID, cause.Error(),
	)
	if err := contract.WriteNewFD(fd, contract.Canonical(receipt)); err != nil {
		return fmt.Errorf("%s: %w (failure receipt: %v)", class, cause, err)
	}
	return fmt.Errorf("%s: %w", class, cause)
}

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
