package semantics

import (
	"slices"
	"strconv"
	"strings"

	"tetra_language/compiler/frontend/module"
	frontend "tetra_language/compiler/frontend/syntax"
)

func checkCapsuleDeclarations(source, active *module.World) (map[string]*module.Capsule, error) {
	if source.Capsule == nil {
		return nil, nil
	}
	scopes := make(map[string]*module.Capsule)
	for _, f := range active.Files {
		c := source.CapsuleFor(f.Path)
		if c == nil {
			continue
		}
		scopes[f.Module] = c
		if c.Foreign {
			continue
		}
		ctx := effectContext{capsule: c}
		if len(f.GlobalAssembly) > 0 {
			return nil, ctx.requireForeign(frontend.Position{File: f.Path, Line: 1, Col: 1}, "assembly")
		}
		for _, fn := range f.Funcs {
			if fn.Extern != "" {
				return nil, ctx.requireForeign(fn.Pos, "extern")
			}
		}
		for _, g := range f.Globals {
			if g.Extern != "" {
				return nil, ctx.requireForeign(g.At, "extern")
			}
		}
	}
	return scopes, nil
}

func (ctx *effectContext) requireForeign(pos frontend.Position, op string) error {
	if ctx == nil || ctx.capsule == nil || ctx.capsule.Foreign {
		return nil
	}
	return effectDiagnosticf(pos, "%s: %s requires root delegation ffi.allow(%q)",
		ctx.capsule.ID, op, ctx.capsule.ID)
}

func (ctx *effectContext) requireScope(call *frontend.CallExpr, name string) error {
	if ctx == nil || ctx.capsule == nil {
		return nil
	}
	grant := func(op, target string) error {
		if slices.Contains(ctx.capsule.Grants, op) {
			return nil
		}
		if target == "" {
			return effectDiagnosticf(call.At, "%s: cannot prove %s scope; use a literal target",
				ctx.capsule.ID, op)
		}
		request := op + "(" + strconv.Quote(target) + ")"
		if !module.Covers(ctx.capsule.Grants, request) {
			return effectDiagnosticf(call.At, "%s: missing Capsule permission %s",
				ctx.capsule.ID, request)
		}
		return nil
	}
	literal := func(i int) string {
		if i < len(call.Args) {
			if lit, ok := call.Args[i].(*frontend.StringLitExpr); ok {
				return string(lit.Value)
			}
		}
		return ""
	}
	switch name {
	case "core.fs_exists", "lib.core.filesystem.exists", "lib.core.fs.exists", "lib.core.fs.open",
		"lib.core.fs.read_file", "lib.core.fs.read_to_string", "lib.core.fs.map_read_only",
		"lib.core.fs.open_dir":
		return grant("fs.read", literal(0))
	case "lib.core.fs.write_file", "lib.core.fs.create", "lib.core.fs.create_dir_all",
		"lib.core.fs.remove_file":
		return grant("fs.write", literal(0))
	case "lib.core.fs.copy", "lib.core.fs.rename":
		source := "fs.read"
		if name == "lib.core.fs.rename" {
			source = "fs.write"
		}
		if err := grant(source, literal(0)); err != nil {
			return err
		}
		return grant("fs.write", literal(1))
	case "lib.core.fs.open_at", "lib.core.fs.open_options":
		// A directory descriptor or arbitrary flags cannot prove a subpath.
		if err := grant("fs.read", ""); err != nil {
			return err
		}
		return grant("fs.write", "")
	case "lib.core.os.environment.env", "lib.core.os.environment.read":
		return grant("env.read", literal(0))
	case "lib.core.os.environment.set", "lib.core.os.environment.set_env",
		"lib.core.os.environment.unset":
		return grant("env.write", literal(0))
	case "core.net_connect_tcp4_loopback", "lib.core.net.connect_tcp4_loopback":
		return grant("net.connect", staticEndpoint("127.0.0.1", call.Args, 1))
	case "lib.core.net.resolver.resolve":
		return grant("net.connect", staticEndpoint(literal(0), call.Args, 1))
	case "lib.core.net.resolver.resolve_bytes":
		return grant("net.connect", "")
	case "lib.core.net.socket.tcp_connect", "lib.core.http.session.connect",
		"lib.core.http.session.connect_tls", "lib.core.http.transport.dial",
		"lib.core.http.transport.dial_tls", "lib.core.net.socket.udp_send_to":
		index := 0
		if name == "lib.core.net.socket.udp_send_to" {
			index = 1
		}
		if len(call.Args) > index {
			if addr, ok := call.Args[index].(*frontend.CallExpr); ok {
				switch addr.Name {
				case "lib.core.net.socket.loopback4":
					return grant("net.connect", staticEndpoint("127.0.0.1", addr.Args, 0))
				case "lib.core.net.socket.loopback6":
					return grant("net.connect", staticEndpoint("[::1]", addr.Args, 0))
				}
			}
		}
		return grant("net.connect", "")
	case "lib.core.net.socket.unix_connect":
		return grant("fs.write", literal(0))
	}
	if strings.HasPrefix(name, "core.syscall") || strings.HasPrefix(name, "lib.sys.") {
		return ctx.requireForeign(call.At, "syscall")
	}
	return nil
}

func staticEndpoint(host string, args []frontend.Expr, index int) string {
	if host != "" && index < len(args) {
		if port, ok := args[index].(*frontend.NumberExpr); ok {
			return host + ":" + strconv.FormatUint(port.Literal.MagnitudeU64, 10)
		}
	}
	return ""
}
