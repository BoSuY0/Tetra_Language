package runproc

import (
	"flag"
	"io"
	"tetra_language/cli/internal/cmd/build"
	todex "tetra_language/cli/internal/cmd/materialize"
)

// Flags contains one parsed run command line.
type Flags struct {
	Set                *flag.FlagSet
	Target             *string
	Out                *string
	SurfaceHost        *string
	SurfaceHostReport  *string
	IslandsDebug       *bool
	DeterministicClock *bool
	MailboxBytes       *int
	MailboxDepth       *int
	ActorLimit         *int
	ActorWorkers       *int
	RuntimeMode        *string
	RuntimeObject      *string
	Jobs               *int
	Allocator          *string
	Diagnostics        *string
	DebugInfo          *bool
	Watch              *bool
	Adaptive           *bool
	TrustSigner        *string
	Sandbox            *string
	OptimizationFlags  build.OptimizationFlags
	ProgramArgs        []string
	LinkObjects        build.MultiFlag
}

func ParseFlags(
	args []string,
	stderr io.Writer,
	targetHelp string,
) (*Flags, int) {
	options := new(Flags)
	fs := flag.NewFlagSet("run", flag.ContinueOnError)
	fs.SetOutput(stderr)
	options.Target = fs.String(
		"target",
		"",
		"target triple ("+targetHelp+"); defaults to Capsule.t4 first target, then host",
	)
	options.Out = fs.String("o", "", "output path")
	options.SurfaceHost = fs.String(
		"surface-host",
		"",
		"removed Surface 1 IPC sidecar option (always rejected)",
	)
	options.SurfaceHostReport = fs.String(
		"surface-host-report",
		"",
		"removed Surface 1 sidecar report option (always rejected)",
	)
	options.IslandsDebug = fs.Bool("islands-debug", false, "enable islands debug runtime checks")
	options.DeterministicClock = fs.Bool(
		"deterministic-clock",
		false,
		"use virtual actor time for tests",
	)
	options.MailboxBytes = fs.Int("actor-mailbox-bytes", 0, "Linux actor mailbox budget in bytes")
	options.MailboxDepth = fs.Int(
		"actor-mailbox-depth",
		0,
		"maximum messages in each Linux actor mailbox",
	)
	options.ActorLimit = fs.Int("actor-limit", 0, "maximum Linux actor slots including main")
	options.ActorWorkers = fs.Int("actor-workers", 0, "Linux actor workers including main")
	options.RuntimeMode = fs.String("runtime", "auto", "actors runtime: auto, selfhost, or builtin")
	options.RuntimeObject = fs.String("runtime-object", "", "actors runtime object override")
	options.Jobs = fs.Int("jobs", 1, "parallel module build jobs")
	options.Allocator = fs.String("allocator", "", "allocator: global or arena")
	options.Diagnostics = fs.String("diagnostics", "text", "diagnostics format: text, json, or toon")
	options.OptimizationFlags = build.AddOptimizationFlags(fs)
	options.DebugInfo = fs.Bool("g", false, "include DWARF debug information")
	options.Watch = fs.Bool("watch", false, "rebuild and restart changed TSIR functions")
	options.Adaptive = fs.Bool("adaptive-opt", false, "collect a profile and rebuild Todex at -O3")
	options.TrustSigner = fs.String("trust-signer", "", "pin a foreign Todex signer fingerprint")
	options.Sandbox = fs.String("sandbox", "auto", "Todex syscall sandbox: auto, on, or off")
	args, options.ProgramArgs = SplitArgs(args)
	if len(args) > 0 && todex.IsTodex(args[0]) {
		args = todex.InputFirst(args)
	}
	fs.Var(&options.LinkObjects, "link-object", "extra TOBJ object to link")
	if err := fs.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return nil, 0
		}
		return nil, 2
	}
	options.Set = fs
	return options, 0
}
