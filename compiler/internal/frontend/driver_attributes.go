package frontend

import (
	"strconv"
	"strings"
)

type DriverAttributes struct {
	Section, LinkName, Inline         string
	Align                             uint32
	Naked, NoMangle, Used, Weak, Cold bool
	Interrupt                         bool
}

func (d DriverAttributes) SymbolName(fallback string) string {
	if d.LinkName != "" {
		return d.LinkName
	}
	return fallback
}

func (d DriverAttributes) NeedsELFLayout() bool {
	d.Inline = ""
	return d != (DriverAttributes{})
}

func (p *parser) parseDriverAttribute(name token, out *DriverAttributes) error {
	switch name.lit {
	case "naked":
		out.Naked = true
	case "no_mangle":
		out.NoMangle = true
	case "used":
		out.Used = true
	case "weak":
		out.Weak = true
	case "cold":
		out.Cold = true
	case "interrupt":
		out.Interrupt = true
	case "section", "link_name", "align", "inline":
		if _, err := p.expect(TokenLParen); err != nil {
			return err
		}
		switch name.lit {
		case "section", "link_name":
			t, err := p.expect(TokenString)
			if err != nil {
				return err
			}
			value := string(t.str)
			if value == "" || strings.ContainsAny(value, "\x00\r\n") {
				return diagnosticErrorf(t.pos, "invalid @%s name", name.lit)
			}
			if name.lit == "link_name" {
				out.LinkName = value
			} else {
				if !strings.HasPrefix(value, ".") || strings.ContainsAny(value, " \t,") {
					return diagnosticErrorf(t.pos, "invalid ELF section name")
				}
				out.Section = value
			}
		case "align":
			t, err := p.expect(TokenNumber)
			if err != nil {
				return err
			}
			n, err := strconv.ParseUint(t.lit, 10, 32)
			if err != nil || n == 0 || n > 1<<20 || n&(n-1) != 0 {
				return diagnosticErrorf(t.pos, "@align requires a power of two up to 1048576")
			}
			out.Align = uint32(n)
		case "inline":
			t, err := p.expect(TokenIdent)
			if err != nil {
				return err
			}
			if t.lit != "always" && t.lit != "never" {
				return diagnosticErrorf(t.pos, "@inline requires always or never")
			}
			out.Inline = t.lit
		}
		_, err := p.expect(TokenRParen)
		return err
	default:
		return diagnosticErrorf(name.pos, "unknown attribute '@%s'", name.lit)
	}
	return nil
}
