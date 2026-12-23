package econet

import (
	"encoding/binary"
	"fmt"
	"slices"
	"strings"

	"tetra_language/compiler/driver"
	f "tetra_language/compiler/frontend/syntax"
)

// Methods are addressed by name, not declaration order. Never reuse an existing
// ordinal when a compatible revision inserts a new method.
type method struct {
	id                  int
	fn                  *f.FuncDecl
	words, args, guards []string
	bounds              []string
}

func methods(file *f.FileAST) ([]method, error) {
	var out []method
	for _, fn := range file.Funcs {
		if fn.Service == "" {
			continue
		}
		if fn.ReturnType.Name != "Int" || fn.HasThrows {
			return nil, fmt.Errorf("%s: transport needs a nonthrowing Int reply", fn.Name)
		}
		var id uint32 = 2166136261
		for _, b := range []byte(file.Module + "." + fn.Name) {
			id = (id ^ uint32(b)) * 16777619
		}
		m := method{fn: fn, id: int(id & 0x7fffffff)}
		if m.id == 0 || slices.ContainsFunc(out, func(old method) bool { return m.id == old.id }) {
			return nil, fmt.Errorf("reserved or duplicate method tag: %s", fn.Name)
		}
		add := func(path string) string {
			m.words = append(m.words, path)
			return fmt.Sprintf("mesh.word(frame, %d)", len(m.words)+3)
		}
		for _, p := range fn.Params {
			if p.Default != nil || p.Ownership != "" || p.Type.Kind != f.TypeRefNamed {
				return nil, fmt.Errorf("%s: expected a value parameter", p.Name)
			}
			if p.Type.Name == "Int" {
				value := add(p.Name)
				// Every method shares one dispatch function, where a local name is unique.
				local := fmt.Sprintf("value%d_%d", len(out)+1, len(m.words))
				m.guards = append(m.guards, "let "+local+" = "+value)
				for _, b := range p.Type.Where {
					n := fmt.Sprint(b.Magnitude)
					if b.Negative {
						n = "-" + n
					}
					m.bounds = append(m.bounds, local+" "+b.Op+" "+n)
				}
				m.args = append(m.args, local)
				continue
			}
			var fields []string
			for _, s := range file.Structs {
				if !s.Public || s.Name != p.Type.Name {
					continue
				}
				for _, field := range s.Fields {
					if !field.Public || field.Type.Name != "Int" {
						return nil, fmt.Errorf("%s.%s: expected public Int", s.Name, field.Name)
					}
					fields = append(fields, field.Name+": "+add(p.Name+"."+field.Name))
				}
			}
			if len(fields) == 0 {
				return nil, fmt.Errorf("%s: unsupported wire type", p.Type.Name)
			}
			m.args = append(m.args, "app."+p.Type.Name+"("+strings.Join(fields, ", ")+")")
		}
		if len(m.words) > 12 {
			return nil, fmt.Errorf("%s: wire frame exceeds 12 words", fn.Name)
		}
		out = append(out, m)
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("%s: no service endpoints", file.Module)
	}
	return out, nil
}

func (m method) frame(args []int32) ([64]byte, error) {
	var buf [64]byte
	if len(args) != len(m.words) {
		return buf, fmt.Errorf("expected %d words", len(m.words))
	}
	be := binary.BigEndian
	be.PutUint32(buf[:], 0x544d5301)
	be.PutUint32(buf[4:], uint32(m.id))
	be.PutUint32(buf[8:], uint32(len(args)))
	for i, n := range args {
		be.PutUint32(buf[16+4*i:], uint32(n))
	}
	return buf, nil
}

func (im *Image) modifiers(name, uses string) string {
	limit, ok := im.Budgets[name]
	if name == "" {
		for _, v := range im.Budgets {
			if !ok || v > limit {
				ok, limit = true, v
			}
		}
	}
	if ok {
		return fmt.Sprintf("uses %s, budget\nbudget(%d):\n", uses, limit)
	}
	return "uses " + uses + ":\n"
}

func proxy(im *Image, port int) (string, error) {
	file := im.File
	list, err := methods(file)
	if err != nil {
		return "", err
	}
	var b strings.Builder
	fmt.Fprintf(&b, "module %s\n\n", file.Module)
	b.WriteString("import lib.core.econet.mesh as mesh\nimport lib.core.wire as wire\n\n")
	for _, s := range file.Structs {
		if s.Public {
			b.WriteString(driver.RecordContract(s) + "\n")
		}
	}
	for _, m := range list {
		fn := *m.fn
		fn.Uses = nil
		fn.SemanticClauses = nil
		fmt.Fprintf(&b, "pub %s\n%s", driver.MethodContract(&fn), im.modifiers(fn.Name, "io, link"))
		b.WriteString("    var packet = wire.allocate(64)\n")
		for i, w := range m.words {
			fmt.Fprintf(&b, "    mesh.put(packet, %d, %s)\n", i+4, w)
		}
		fmt.Fprintf(&b, "    let response = mesh.call(packet, \"%s.mesh\\x00\", %d, %d, %d)\n",
			file.Module, port, m.id, len(m.words))
		b.WriteString("    wire.close(packet)\n    return response\n\n")
	}
	return b.String(), nil
}

func server(im *Image, port int, callers []string, local bool) (string, error) {
	file := im.File
	list, err := methods(file)
	if err != nil {
		return "", err
	}
	var b strings.Builder
	fmt.Fprintf(&b, "module mesh_host\n\nimport %s as app\n", file.Module)
	if local {
		b.WriteString("import lib.core.econet.channel as mesh\n\n")
		b.WriteString("import lib.sys.linux as linux\n\n")
		b.WriteString("func dispatch(frame: borrow []u8) -> mesh.Reply\n")
		b.WriteString(im.modifiers("", "io"))
	} else {
		b.WriteString(`import lib.core.econet.mesh as mesh
import lib.core.net.socket as net
import lib.core.tls as tls
import lib.core.wire as wire

func dispatch(frame: inout wire.Buffer) -> Bool
`)
		b.WriteString(im.modifiers("", "io, link"))
	}
	b.WriteString(`    let method = mesh.word(frame, 1)
    let words = mesh.word(frame, 2)
    if mesh.word(frame, 3) != 0:
        return false
    if method == 0 && words == 0:
        return mesh.result(frame, 0)
`)
	for _, m := range list {
		fmt.Fprintf(&b, "    if method == %d && words == %d:\n", m.id, len(m.words))
		for _, guard := range m.guards {
			fmt.Fprintf(&b, "        %s\n", guard)
		}
		pad := "        "
		if len(m.bounds) > 0 {
			fmt.Fprintf(&b, "        if %s:\n", strings.Join(m.bounds, " && "))
			pad += "    "
		}
		fmt.Fprintf(&b, "%sreturn mesh.result(frame, app.%s(%s))\n",
			pad, m.fn.Name, strings.Join(m.args, ", "))
	}
	b.WriteString("    return false\n\n")
	if local {
		body := strings.NewReplacer("return false", "return mesh.reject()",
			"mesh.result(frame, ", "mesh.result(").Replace(b.String())
		b.Reset()
		b.WriteString(body)
		b.WriteString("func main() -> Int\n" + im.modifiers("", "alloc, io, islands, mem"))
		b.WriteString(`    while true:
        island(128) as arena:
            var frame: []u8 = core.island_make_u8(arena, 64)
            unsafe:
                if linux.read(0i64, frame.ptr as *mut u8, 64usize) != 64i64:
                    return 0
            let reply = dispatch(frame)
            frame[15] = reply.status as u8
            frame[16] = (reply.value >> 24) as u8
            frame[17] = (reply.value >> 16) as u8
            frame[18] = (reply.value >> 8) as u8
            frame[19] = reply.value as u8
            unsafe:
                if linux.write(1i64, frame.ptr as *const u8, 64usize) != 64i64:
                    return 1
    return 0
`)
		return b.String(), nil
	}
	b.WriteString(`func allowed(session: borrow tls.Stream) -> Bool
uses link:
    if tls.peer_dns_is(session, "control.mesh"):
        return true
`)
	for _, id := range callers {
		fmt.Fprintf(&b, "    if tls.peer_dns_is(session, \"%s.mesh\"):\n        return true\n", id)
	}
	fmt.Fprintf(&b, `    return false

func main() -> Int
%s    var ctx = mesh.identity(true)
    if ctx.status != 0:
        return 11
    var listener = net.tcp_listen(net.loopback4(%d), 8, 0)
    if net.local_port(listener) != %d:
        return 12
    var frame = wire.allocate(64)
    if frame.status != 0:
        return 13
    while true:
        var socket = net.accept(listener)
        let fd = net.descriptor(socket)
        if fd < 0:
            return 14
        if mesh.deadline(fd, frame):
            var session = tls.accept(ctx, fd)
            if allowed(session) && mesh.receive(session, frame) && dispatch(frame):
                mesh.reply(session, frame)
            tls.close(session)
        net.close(socket)
    return 0
`, im.modifiers("", "io, link"), port, port)
	return b.String(), nil
}
