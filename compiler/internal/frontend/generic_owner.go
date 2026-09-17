package frontend

import "strings"

// Type-owner arguments precede the member: Result<M>.case(...). They are
// distinct from function arguments in Namespace.function<M>(...).
func (p *parser) tryParseGenericOwnerMember(
	parts []string, pos Position,
) (*TypeRef, string, bool, error) {
	args, matched, err := p.tryParseTypeArgsBefore(TokenDot)
	if !matched || err != nil {
		return nil, "", matched, err
	}
	if _, err := p.expect(TokenDot); err != nil {
		return nil, "", true, err
	}
	member, err := p.expectPathPart()
	if err != nil {
		return nil, "", true, err
	}
	return &TypeRef{
		At: pos, Kind: TypeRefNamed, Name: strings.Join(parts, "."), TypeArgs: args,
	}, member.lit, true, nil
}

func genericOwnerField(owner *TypeRef, member string) *FieldAccessExpr {
	return &FieldAccessExpr{
		At: owner.At, Base: buildFieldAccess(strings.Split(owner.Name, "."), owner.At),
		Field: member, TypeOwner: owner,
	}
}

func (p *parser) tryParseGenericOwnerValue(
	parts []string, pos Position,
) (Expr, bool, error) {
	owner, member, matched, err := p.tryParseGenericOwnerMember(parts, pos)
	if !matched || err != nil {
		return nil, matched, err
	}
	callArgs, hasCallArgs, err := p.tryParseCallTypeArgs()
	if err != nil {
		return nil, true, err
	}
	var value Expr = genericOwnerField(owner, member)
	if p.cur.typ == TokenLParen {
		if err := p.next(); err != nil {
			return nil, true, err
		}
		args, labels, err := p.parseCallArgs()
		if err != nil {
			return nil, true, err
		}
		value = &CallExpr{
			At: pos, Name: owner.Name + "." + member, TypeOwner: owner,
			TypeArgs: callArgs, Args: args, ArgLabels: labels,
		}
	} else if hasCallArgs {
		return nil, true, diagnosticErrorf(pos, "generic function arguments require a call")
	}
	value, err = p.parsePostfix(value)
	return value, true, err
}
