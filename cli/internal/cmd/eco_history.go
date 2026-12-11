package cmd

import (
	"context"
	"flag"
	"fmt"
	"io"
	"path/filepath"
	"strings"
	"time"

	"tetra_language/cli/internal/cmd/materialize"
	"tetra_language/cli/internal/econet"
)

func (cli cliInvocation) historyCommand(op string, args []string, out io.Writer) error {
	flags := flag.NewFlagSet("eco "+op, flag.ContinueOnError)
	flags.SetOutput(out)
	root := flags.String("root", ".", "Capsule directory")
	var message, trust string
	var resolved bool
	switch op {
	case "commit":
		flags.StringVar(&message, "m", "", "commit message")
	case "merge":
		flags.BoolVar(&resolved, "resolved", false, "seal the resolved source tree")
	case "push", "mirror", "pull":
		flags.StringVar(&trust, "trust-signer", "", "sha256:public key digest")
	}
	if err := flags.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return nil
		}
		return err
	}
	args = flags.Args()
	dir, err := filepath.Abs(cli.path(*root))
	if err != nil {
		return err
	}
	if _, err := parseCapsule(filepath.Join(dir, "Capsule.t4")); err != nil {
		return err
	}
	key, err := materialize.SigningKey("")
	if err != nil {
		return err
	}
	h, err := econet.OpenHistory(dir, key)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	switch op {
	case "commit":
		if len(args) != 0 || message == "" {
			return fmt.Errorf("usage: tetra eco commit -m MESSAGE")
		}
		image, err := cli.compileImage(ctx, dir, key)
		if err != nil {
			return err
		}
		id, err := h.Commit(image, message, "")
		if err != nil {
			return err
		}
		fmt.Fprintln(out, id, image.Contract.Pin())
	case "branch":
		if len(args) < 1 || len(args) > 2 {
			return fmt.Errorf("expected NAME [BASE]")
		}
		var base string
		if len(args) == 2 {
			base = args[1]
		}
		if err := h.Branch(args[0], base); err != nil {
			return err
		}
		fmt.Fprintln(out, args[0], h.Head())
	case "log":
		if len(args) > 1 {
			return fmt.Errorf("expected at most one revision")
		}
		if len(args) == 0 {
			args = []string{"HEAD"}
		}
		return h.Log(args[0], out)
	case "diff":
		if len(args) != 2 {
			return fmt.Errorf("expected two revisions")
		}
		a, err := h.Read(args[0])
		if err != nil {
			return err
		}
		b, err := h.Read(args[1])
		if err != nil {
			return err
		}
		lines, reject := econet.Diff(a.Contract, b.Contract)
		fmt.Fprintln(out, strings.Join(lines, "\n"))
		if reject {
			return fmt.Errorf("incompatible revision")
		}
	case "merge":
		if len(args) != 1 {
			return fmt.Errorf("expected one revision")
		}
		var resolution *econet.Image
		if resolved {
			resolution, err = cli.compileImage(ctx, dir, key)
			if err != nil {
				return err
			}
		}
		id, err := h.Merge(args[0], resolution)
		if err != nil {
			return err
		}
		fmt.Fprintln(out, id)
	case "push", "pull", "mirror":
		if len(args) != 1 {
			return fmt.Errorf("expected a pack path or endpoint")
		}
		remote := args[0]
		if !strings.Contains(remote, "://") {
			remote = cli.path(remote)
		}
		if err := h.Sync(ctx, op, remote, trust); err != nil {
			return err
		}
		fmt.Fprintln(out, h.Head())
	}
	return nil
}
