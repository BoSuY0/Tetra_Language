package slot

import (
	"context"
	"fmt"
	"math"
	"math/big"
	"os"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
)

const minimumMetadataHeadroom = uint64(1 << 30)

// MetadataHeadroomCheck can run retention before refusing an image creation.
type MetadataHeadroomCheck func(context.Context, string) error

type metadataHeadroomKey struct{}

// WithMetadataHeadroomCheck supplies a retention-aware check to nested captures.
func WithMetadataHeadroomCheck(ctx context.Context, check MetadataHeadroomCheck) context.Context {
	if check == nil {
		return ctx
	}
	return context.WithValue(ctx, metadataHeadroomKey{}, check)
}

// CheckMetadataHeadroom uses the caller's retention-aware check when provided.
func CheckMetadataHeadroom(ctx context.Context, path string, check MetadataHeadroomCheck) error {
	if check == nil {
		check, _ = ctx.Value(metadataHeadroomKey{}).(MetadataHeadroomCheck)
	}
	if check != nil {
		return check(ctx, path)
	}
	return RequireMetadataHeadroom(ctx, path)
}

// MetadataHeadroomError refuses creation before Btrfs metadata is exhausted.
type MetadataHeadroomError struct{ Bytes uint64 }

func (e *MetadataHeadroomError) Error() string {
	return fmt.Sprintf("Btrfs metadata headroom is %.2f GiB, below 1 GiB; "+
		"remove finished verify images or obsolete mutation and replay artifacts "+
		"after confirming their processes have stopped", float64(e.Bytes)/(1<<30))
}

// RequireMetadataHeadroom warns and continues if the filesystem or its df
// output cannot be measured. A measured shortage is a refusal.
func RequireMetadataHeadroom(ctx context.Context, path string) error {
	headroom, measured, err := MetadataHeadroom(ctx, path)
	if err != nil || !measured {
		return err
	}
	if headroom < minimumMetadataHeadroom {
		return &MetadataHeadroomError{Bytes: headroom}
	}
	return nil
}

// MetadataHeadroom reports whether a trustworthy measurement was available.
func MetadataHeadroom(ctx context.Context, path string) (uint64, bool, error) {
	if err := ctx.Err(); err != nil {
		return 0, false, err
	}
	isBtrfs, err := IsBtrfs(path)
	if err != nil {
		fmt.Fprintf(os.Stderr, "metadata headroom warning: cannot measure Btrfs metadata at %s: %v\n",
			path, err)
		return 0, false, nil
	}
	if !isBtrfs {
		fmt.Fprintf(os.Stderr, "metadata headroom warning: %s is not on Btrfs\n", path)
		return 0, false, nil
	}
	cmd := exec.CommandContext(ctx, "btrfs", "filesystem", "df", path)
	cmd.Env = append(os.Environ(), "LC_ALL=C")
	output, err := cmd.Output()
	if ctx.Err() != nil {
		return 0, false, ctx.Err()
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "metadata headroom warning: btrfs filesystem df %s: %v\n", path, err)
		return 0, false, nil
	}
	usage := exec.CommandContext(ctx, "btrfs", "filesystem", "usage", "-b", path)
	usage.Env = append(os.Environ(), "LC_ALL=C")
	usageOutput, usageErr := usage.Output()
	if ctx.Err() != nil {
		return 0, false, ctx.Err()
	}
	if usageErr != nil {
		usageOutput = nil // An unavailable unallocated figure contributes zero.
	}
	headroom, err := parseMetadataHeadroom(string(output), string(usageOutput))
	if err != nil {
		fmt.Fprintf(os.Stderr, "metadata headroom warning: %v\n", err)
		return 0, false, nil
	}
	return headroom, true, nil
}

var metadataLine = regexp.MustCompile(`^(Metadata|GlobalReserve),[^:]+:\s*` +
	`total=([0-9.]+)([A-Za-z]+),\s*used=([0-9.]+)([A-Za-z]+)`)

func parseMetadataHeadroom(output, usage string) (uint64, error) {
	var total, used, reserve uint64
	metadataSeen, reserveSeen := false, false
	for _, line := range strings.Split(output, "\n") {
		match := metadataLine.FindStringSubmatch(line)
		if match == nil {
			continue
		}
		all, err := metadataAmount(match[2], match[3], false)
		if err != nil {
			return 0, err
		}
		spent, err := metadataAmount(match[4], match[5], true)
		if err != nil || spent > all {
			return 0, fmt.Errorf("invalid Btrfs metadata usage")
		}
		switch match[1] {
		case "Metadata":
			if all > math.MaxUint64-total || spent > math.MaxUint64-used {
				return 0, fmt.Errorf("Btrfs metadata totals overflow")
			}
			total, used, metadataSeen = total+all, used+spent, true
		case "GlobalReserve":
			if reserveSeen {
				return 0, fmt.Errorf("multiple Btrfs global reserves")
			}
			// Round the reserve up so a rounded df value cannot inflate headroom.
			reserve, err = metadataAmount(match[2], match[3], true)
			if err != nil {
				return 0, err
			}
			reserveSeen = true
		}
	}
	if !metadataSeen || !reserveSeen || used > total {
		return 0, fmt.Errorf("cannot parse Btrfs metadata and global reserve")
	}
	free := total - used
	additional := metadataUnallocated(usage)
	if additional > math.MaxUint64-free {
		free = math.MaxUint64
	} else {
		free += additional
	}
	if free <= reserve {
		return 0, nil
	}
	return free - reserve, nil
}

// metadataUnallocated conservatively ignores missing, ambiguous or invalid usage output.
func metadataUnallocated(output string) uint64 {
	var unallocated, ratio string
	var unallocatedSeen, ratioSeen bool
	for _, line := range strings.Split(output, "\n") {
		parts := strings.SplitN(strings.TrimSpace(line), ":", 2)
		if len(parts) != 2 {
			continue
		}
		switch parts[0] {
		case "Device unallocated":
			if unallocatedSeen {
				return 0
			}
			unallocatedSeen = true
			unallocated = strings.TrimSpace(parts[1])
		case "Metadata ratio":
			if ratioSeen {
				return 0
			}
			ratioSeen = true
			ratio = strings.TrimSpace(parts[1])
		}
	}
	bytes, err := strconv.ParseUint(unallocated, 10, 64)
	if err != nil || !metadataRatio.MatchString(ratio) {
		return 0
	}
	r, ok := new(big.Rat).SetString(ratio)
	if !ok || r.Sign() <= 0 {
		return 0
	}
	amount := new(big.Int).Mul(new(big.Int).SetUint64(bytes), r.Denom())
	amount.Quo(amount, r.Num())
	if !amount.IsUint64() {
		return math.MaxUint64
	}
	return amount.Uint64()
}

var metadataRatio = regexp.MustCompile(`^[0-9]+(?:\.[0-9]+)?$`)

func metadataAmount(number, unit string, roundUp bool) (uint64, error) {
	units := map[string]float64{"B": 1, "KiB": 1 << 10, "MiB": 1 << 20,
		"GiB": 1 << 30, "TiB": 1 << 40, "PiB": 1 << 50}
	multiplier, ok := units[unit]
	value, err := strconv.ParseFloat(number, 64)
	value *= multiplier
	if err != nil || !ok || math.IsNaN(value) || math.IsInf(value, 0) ||
		value < 0 || value >= math.MaxUint64 {
		return 0, fmt.Errorf("invalid Btrfs metadata amount %s%s", number, unit)
	}
	if roundUp {
		value = math.Ceil(value)
	} else {
		value = math.Floor(value)
	}
	return uint64(value), nil
}
