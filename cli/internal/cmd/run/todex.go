package runproc

import (
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	todex "tetra_language/cli/internal/cmd/materialize"
	native "tetra_language/compiler/driver/materialize"
	"tetra_language/compiler/ir/tsir"
	"tetra_language/compiler/opt/optlevel"
	ctarget "tetra_language/compiler/target"
)

type TodexOptions struct {
	WorkDir, Target, TrustSigner, Sandbox string
	Level                                 optlevel.Level
	Adaptive                              bool
	Args                                  []string
}

func (f *Flags) ValidateTodex() error {
	var err error
	f.Set.Visit(func(f *flag.Flag) {
		switch f.Name {
		case "target", "diagnostics", "O0", "O1", "O2", "O3",
			"watch", "adaptive-opt", "trust-signer", "sandbox":
		default:
			if err == nil {
				err = fmt.Errorf("Todex run does not accept --%s", f.Name)
			}
		}
	})
	return err
}

func RunTodex(path string, opt TodexOptions, stdout, stderr io.Writer) int {
	b, raw, err := todex.Open(path)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	sandbox, err := authorize(b, opt, stderr)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	builder, err := hostBuilder(opt, sandbox, stderr)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 2
	}
	cache, err := openCache(b, builder, opt.Level == optlevel.O1 && !opt.Adaptive)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	run, err := cache.prepare(b, raw, builder, opt.Adaptive)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	fmt.Fprintln(stderr, run.message)
	code := Native(run.path, opt.WorkDir, stdout, stderr, opt.Args...)
	if run.record != "" {
		if err := cache.startAdaptive(run.record); err != nil {
			os.RemoveAll(run.record)
			fmt.Fprintf(stderr, "Todex adaptive optimization: %v\n", err)
		}
	}
	return code
}

func authorize(b *tsir.Bundle, opt TodexOptions, stderr io.Writer) (bool, error) {
	signer, err := todex.LocalSigner()
	local := err == nil && signer == b.Signer()
	fingerprint := fmt.Sprintf("%x", b.Signer())
	p := b.Program()
	if !local {
		var grants []string
		if p.Allow&tsir.IO != 0 {
			grants = append(grants, "io (write to stdout)")
		}
		if p.Allow&tsir.Surface != 0 {
			grants = append(grants, "surface (window and input)")
		}
		if p.Allow&tsir.SurfaceLibrary != 0 {
			grants = append(grants, "link (bundled Surface and UI providers)")
		}
		allow := strings.Join(grants, ", ")
		if allow == "" {
			allow = "none"
		}
		fmt.Fprintf(stderr, "Todex permission card\n  signer: sha256:%s\n  allow: %s\n",
			fingerprint, allow)
		if strings.TrimPrefix(opt.TrustSigner, "sha256:") != fingerprint {
			return false, fmt.Errorf("Todex: signer is not trusted; pin it with --trust-signer")
		}
	}
	if opt.TrustSigner != "" && strings.TrimPrefix(opt.TrustSigner, "sha256:") != fingerprint {
		return false, fmt.Errorf("Todex: supplied signer pin does not match")
	}
	switch opt.Sandbox {
	case "", "auto":
	case "off":
		if !local {
			return false, fmt.Errorf("Todex: a foreign signer requires the sandbox")
		}
	case "on":
		return true, nil
	default:
		return false, fmt.Errorf("Todex: --sandbox must be auto, on, or off")
	}
	return !local, nil
}

func hostBuilder(opt TodexOptions, sandbox bool, stderr io.Writer) (*native.Builder, error) {
	host, ok := ctarget.Host()
	if !ok {
		return nil, fmt.Errorf("Todex: no native host target")
	}
	if opt.Target != "" {
		t, err := ctarget.Parse(opt.Target)
		if err != nil || t.Triple != host.Triple {
			return nil, fmt.Errorf("Todex: run requires host target %s; use materialize to cross-build",
				host.Triple)
		}
	}
	level := opt.Level
	if level == "" {
		level = optlevel.O1
	}
	if opt.Adaptive && (host.Triple != "linux-x64" || level != optlevel.O1 || sandbox) {
		return nil, fmt.Errorf("Todex: --adaptive-opt requires unsandboxed Linux x64 and -O1")
	}
	cfg := native.Options{Target: host.Triple, Optimization: level, Render: "none", Sandbox: sandbox}
	if host.Triple == "linux-x64" {
		cfg.CPU = "native"
		builder, err := native.Prepare(cfg)
		if err == nil || opt.Adaptive {
			return builder, err
		}
		fmt.Fprintf(stderr, "Todex: native CPU selection unavailable: %v; using baseline\n", err)
		cfg.CPU = "baseline"
	}
	return native.Prepare(cfg)
}
