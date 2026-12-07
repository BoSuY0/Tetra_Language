package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"syscall"
	"tetra_language/cli/internal/actornet"
)

// ---- actor_net.go ----

func runActorNet(args []string, stdout io.Writer, stderr io.Writer) int {
	if len(args) != 0 && args[0] == "node" {
		return runActorNetNode(args[1:], stdout, stderr)
	}
	fs := flag.NewFlagSet("actor-net", flag.ContinueOnError)
	fs.SetOutput(stderr)
	addr := fs.String("addr", "127.0.0.1:0", "TLS address to listen on")
	report := fs.String("report", "", "optional JSON runtime report path")
	tlsCert := fs.String("tls-cert", "", "server certificate chain (PEM)")
	tlsKey := fs.String("tls-key", "", "server private key (PEM)")
	clientCA := fs.String("client-ca", "", "trusted client CA bundle (PEM)")
	clientCRL := fs.String("client-crl", "", "signed client CRL bundle (PEM or DER)")
	if err := fs.Parse(args); err != nil {
		if err == flag.ErrHelp {
			fmt.Fprintln(stdout, "usage: tetra actor-net --tls-cert PATH --tls-key PATH "+
				"--client-ca PATH --client-crl PATH [--addr HOST:PORT] [--report PATH]")
			fmt.Fprintln(stdout, "       tetra actor-net node --help")
			return 0
		}
		return 2
	}
	if fs.NArg() != 0 {
		fmt.Fprintln(stderr, "actor-net does not accept positional arguments")
		return 2
	}

	auth, err := actornet.LoadBrokerTLS(*tlsCert, *tlsKey, *clientCA, *clientCRL)
	if err != nil {
		fmt.Fprintf(stderr, "actor-net: %v\n", err)
		return 2
	}
	broker, err := actornet.NewBroker(actornet.Config{
		Addr:       *addr,
		ReportPath: *report,
		TLS:        auth,
	})
	if err != nil {
		fmt.Fprintf(stderr, "actor-net: %v\n", err)
		return 1
	}
	defer broker.Close()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	fmt.Fprintf(stdout, "Actor network broker listening on %s\n", broker.Addr())
	if err := broker.Serve(ctx); err != nil && !errors.Is(err, context.Canceled) {
		fmt.Fprintf(stderr, "actor-net: %v\n", err)
		return 1
	}
	return 0
}

func runActorNetNode(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("actor-net node", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.Usage = func() {
		fmt.Fprintln(stderr, "usage: tetra actor-net node [flags] -- EXECUTABLE [ARGS...]")
		fs.PrintDefaults()
	}
	address := fs.String("addr", "", "actor broker TLS address")
	cert := fs.String("tls-cert", "", "node certificate chain (PEM)")
	key := fs.String("tls-key", "", "node private key (PEM)")
	ca := fs.String("broker-ca", "", "trusted broker CA bundle (PEM)")
	crl := fs.String("broker-crl", "", "signed broker CRL bundle (PEM or DER)")
	name := fs.String("server-name", "", "name from the broker certificate")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if *address == "" || fs.NArg() == 0 {
		fs.Usage()
		return 2
	}
	node, err := actornet.LoadNodeTLS(*cert, *key, *ca, *crl, *name)
	if err != nil {
		fmt.Fprintf(stderr, "actor node: %v\n", err)
		return 2
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	command := exec.CommandContext(ctx, fs.Arg(0), fs.Args()[1:]...)
	command.Stdin, command.Stdout, command.Stderr = os.Stdin, stdout, stderr
	if err := actornet.RunNode(ctx, node, *address, command); err != nil {
		var exit *exec.ExitError
		if errors.As(err, &exit) && exit.ExitCode() >= 0 {
			return exit.ExitCode()
		}
		fmt.Fprintf(stderr, "actor node: %v\n", err)
		return 1
	}
	return 0
}
