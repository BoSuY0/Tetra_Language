package runproc

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"

	todex "tetra_language/cli/internal/cmd/materialize"
	native "tetra_language/compiler/driver/materialize"
	"tetra_language/compiler/opt/optlevel"
)

func (c nativeCache) startAdaptive(record string) error {
	if _, err := os.Stat(filepath.Join(record, "profile")); err != nil {
		return err
	}
	self, err := os.Executable()
	if err != nil {
		return err
	}
	log, err := os.OpenFile(filepath.Join(c.dir, "adaptive.log"), os.O_CREATE|os.O_WRONLY|os.O_TRUNC,
		0o600)
	if err != nil {
		return err
	}
	defer log.Close()
	cmd := exec.Command(self, "--todex-adaptive-worker", c.digest, filepath.Base(c.dir))
	cmd.Stdout, cmd.Stderr = log, log
	return detach(cmd)
}

func AdaptiveWorker(args []string, stderr io.Writer) int {
	if len(args) != 2 || !isDigest(args[0]) || !isDigest(args[1]) {
		fmt.Fprintln(stderr, "Todex: invalid adaptive worker identity")
		return 2
	}
	if err := optimizeRecord(args[0], args[1]); err != nil {
		fmt.Fprintf(stderr, "Todex adaptive optimization: %v\n", err)
		return 1
	}
	fmt.Fprintln(stderr, "Todex: published -O3 PGO artifact")
	return 0
}

func optimizeRecord(digest, variant string) error {
	root, err := todex.CacheRoot()
	if err != nil {
		return err
	}
	tune := native.Options{Target: "linux-x64", CPU: "native", Render: "none",
		Optimization: optlevel.O1}
	baseline, err := native.Prepare(tune)
	if err != nil {
		return err
	}
	if variant != baseline.Variant() {
		return fmt.Errorf("adaptive cache entry uses a different host or compiler")
	}
	record := filepath.Join(root, "materialized", digest, variant, "record")
	b, _, err := todex.Open(filepath.Join(record, "app.tdx"))
	if err != nil {
		return err
	}
	if fmt.Sprintf("%x", b.Digest()) != digest {
		return fmt.Errorf("adaptive bundle digest does not match cache entry")
	}
	signer, err := todex.LocalSigner()
	if err != nil || signer != b.Signer() {
		return fmt.Errorf("adaptive bundle needs the local signing key")
	}
	cache, err := openCache(b, baseline, false)
	if err != nil {
		return err
	}
	releaseRecord, err := lockCache(record)
	if err != nil {
		return err
	}
	defer releaseRecord()
	if _, err := os.Stat(filepath.Join(record, "profile")); err != nil {
		return err
	}
	defer os.RemoveAll(record)
	if _, tier := cache.cached(); tier == "pgo" {
		return nil
	}
	tune.Optimization = optlevel.O3
	optimized, err := native.Prepare(tune)
	if err != nil {
		return err
	}
	out, cleanup, err := cache.build(b, optimized,
		native.ProfileOptions{Use: filepath.Join(record, "profile")})
	if err != nil {
		return err
	}
	defer cleanup()
	unlock, err := lockCache(cache.dir)
	if err != nil {
		return err
	}
	defer unlock()
	_, err = cache.publish(out, "pgo")
	return err
}
