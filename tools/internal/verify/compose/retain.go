package compose

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"tetra_language/tools/internal/verify/ledger"
	"tetra_language/tools/internal/verify/slot"
)

// Retain makes a read-only Btrfs snapshot for a failed run. Writable scratch is
// recreated and only receipt-bound exceptions are copied into it. On error, the
// destination is left in place for the caller to inspect and clean up safely.
func Retain(ctx context.Context, source, dest string, r ledger.Receipt, m slot.Manifest,
	checks ...slot.MetadataHeadroomCheck) error {
	release, err := Pin(source)
	if err != nil {
		return err
	}
	defer release()
	return RetainPinned(ctx, source, dest, r, m, checks...)
}

// RetainPinned is for a caller already holding the core runner's exclusive
// slot lease. It avoids a release/reacquire gap before artifact retention.
func RetainPinned(ctx context.Context, source, dest string, r ledger.Receipt,
	m slot.Manifest, checks ...slot.MetadataHeadroomCheck) error {
	if r.Status != "failed" {
		return fmt.Errorf("only a failed run needs a failure artifact")
	}
	return retainPinned(ctx, source, dest, r, m, checks)
}

// RetainGreenPinned preserves a passing image before its slot is recycled.
func RetainGreenPinned(ctx context.Context, source, dest string, r ledger.Receipt,
	m slot.Manifest, checks ...slot.MetadataHeadroomCheck) error {
	if r.Status != "passed" {
		return fmt.Errorf("a passed receipt is required for a green image")
	}
	return retainPinned(ctx, source, dest, r, m, checks)
}

// VerifyGreenSourcePinned checks a passing quick image without archiving it.
// The caller must hold the slot lease throughout the check.
func VerifyGreenSourcePinned(
	ctx context.Context, source string, r ledger.Receipt, m slot.Manifest,
) error {
	if r.Status != "passed" || !r.Sealed || r.CaptureLevel != slot.Quick {
		return fmt.Errorf("a passed, sealed quick image is required")
	}
	return verifyRetentionSource(ctx, source, r, m, nil)
}

// RetainCandidatePinned preserves an incomplete input image for composition.
// It does not turn that image into a passing result.
func RetainCandidatePinned(ctx context.Context, source, dest string, r ledger.Receipt,
	m slot.Manifest, checks ...slot.MetadataHeadroomCheck) error {
	if r.Status != "incomplete" || !r.Sealed {
		return fmt.Errorf("a sealed incomplete receipt is required for a candidate image")
	}
	return retainPinned(ctx, source, dest, r, m, checks)
}

func retainPinned(ctx context.Context, source, dest string, r ledger.Receipt,
	m slot.Manifest, checks []slot.MetadataHeadroomCheck) error {
	check, err := metadataCheck(checks)
	if err != nil {
		return err
	}
	if _, err := os.Lstat(dest); err == nil {
		return fmt.Errorf("artifact destination already exists")
	} else if !os.IsNotExist(err) {
		return err
	}
	return verifyRetentionSource(ctx, source, r, m, func(scratch []string) error {
		if err := os.MkdirAll(filepath.Dir(dest), 0o700); err != nil {
			return err
		}
		if err := slot.CheckMetadataHeadroom(ctx, filepath.Dir(dest), check); err != nil {
			return err
		}
		if err := btrfs(ctx, "subvolume", "snapshot", source, dest); err != nil {
			return err
		}
		if err := recreateScratch(
			ctx, source, dest, scratch, m.WritableInputExceptions, check,
		); err != nil {
			return err
		}
		if err := btrfs(ctx, "property", "set", "-ts", dest, "ro", "true"); err != nil {
			return err
		}
		return VerifyImage(ctx, dest, r, m)
	})
}

func verifyRetentionSource(ctx context.Context, source string, r ledger.Receipt, m slot.Manifest,
	archive func(scratch []string) error,
) error {
	if err := VerifyImage(ctx, source, r, m); err != nil {
		return err
	}
	scratch, err := validateScratch(m)
	if err != nil {
		return err
	}
	if archive != nil {
		if err := archive(scratch); err != nil {
			return err
		}
	}
	return slot.CheckExceptions(source, r.Exceptions)
}

func btrfs(ctx context.Context, args ...string) error {
	cmd := exec.CommandContext(ctx, "btrfs", args...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("btrfs %s: %w: %s", strings.Join(args, " "), err,
			strings.TrimSpace(string(out)))
	}
	return nil
}
