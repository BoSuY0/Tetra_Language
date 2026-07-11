package lower

import (
	"fmt"

	"tetra_language/compiler/internal/callabi"
	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/physicalabi"
	"tetra_language/compiler/internal/releasecontract"
	"tetra_language/compiler/internal/semantics"
)

type linuxX64OwnerTokenLoweringABI struct {
	contract callabi.LinuxX64CallABIV2
}

func physicalParamSlots(logical int, abi *linuxX64OwnerTokenLoweringABI) int {
	if abi == nil {
		return logical
	}
	return abi.contract.PhysicalParamSlots
}

func physicalCallABIDigest(abi *linuxX64OwnerTokenLoweringABI) string {
	if abi == nil {
		return ""
	}
	return abi.contract.Digest
}

func deriveLinuxX64OwnerTokenLoweringABI(
	name string,
	sig semantics.FuncSig,
	types map[string]*semantics.TypeInfo,
	descriptors []releasecontract.ReleaseDescriptorV1,
	target string,
	enabled bool,
) (*linuxX64OwnerTokenLoweringABI, error) {
	if target != "linux-x64" || !enabled {
		return nil, nil
	}
	abi, err := physicalabi.DeriveLinuxX64FunctionWithReleaseDescriptors(
		name,
		sig,
		types,
		descriptors,
	)
	if err != nil {
		return nil, err
	}
	if abi == nil {
		return nil, nil
	}
	if abi.Transport != callabi.LinuxX64ReturnRegistersV2 {
		return nil, fmt.Errorf(
			"lower: function %q owner-token ABI requires unsupported sret transport",
			name,
		)
	}
	return &linuxX64OwnerTokenLoweringABI{contract: *abi}, nil
}

func shiftCheckedFuncLocalsForHiddenOwnerTokens(
	fn semantics.CheckedFunc,
	hidden int,
) semantics.CheckedFunc {
	if hidden <= 0 {
		return fn
	}
	locals := make(map[string]semantics.LocalInfo, len(fn.Locals))
	for name, local := range fn.Locals {
		if local.Base >= fn.ParamSlots {
			local.Base += hidden
		}
		locals[name] = local
	}
	fn.Locals = locals
	fn.LocalSlots += hidden
	return fn
}

func (l *lowerer) installLinuxX64ParamOwnerTokens(
	fn semantics.CheckedFunc,
	abi *linuxX64OwnerTokenLoweringABI,
) error {
	if abi == nil {
		return nil
	}
	for _, token := range abi.contract.ParamTokenSlots {
		if token.Lane.Site != callabi.OwnerTokenLaneSiteParamV1 {
			return fmt.Errorf(
				"lower: function %q inout owner-token transport is not yet supported",
				fn.Name,
			)
		}
		if token.Lane.Kind != callabi.OwnerTokenLaneAuthorityV1 ||
			token.Lane.LeafPath != "" {
			return fmt.Errorf(
				("lower: function %q composite owner-token/drop-state " +
					"transport is not yet materialized"),
				fn.Name,
			)
		}
		index := token.Lane.ParamIndex
		if index < 0 || index >= len(fn.Decl.Params) {
			return fmt.Errorf("lower: function %q owner-token parameter index is invalid", fn.Name)
		}
		l.islandSliceOwnerTokens[fn.Decl.Params[index].Name] = token.Slot
	}
	return nil
}

func (l *lowerer) emitLinuxX64CallOwnerTokens(
	call *frontend.CallExpr,
	abi *linuxX64OwnerTokenLoweringABI,
) error {
	if abi == nil {
		return nil
	}
	for _, token := range abi.contract.ParamTokenSlots {
		index := token.Lane.ParamIndex
		if token.Lane.Site != callabi.OwnerTokenLaneSiteParamV1 ||
			token.Lane.Kind != callabi.OwnerTokenLaneAuthorityV1 ||
			token.Lane.LeafPath != "" ||
			index < 0 || index >= len(call.Args) {
			return fmt.Errorf(
				"%s: unsupported physical owner-token input for %q",
				frontend.FormatPos(call.At),
				call.Name,
			)
		}
		local, ok := l.islandSliceOwnerTokenForExpr(call.Args[index])
		if !ok {
			return fmt.Errorf(
				"%s: cannot resolve physical owner token for argument %d of %q",
				frontend.FormatPos(call.Args[index].Pos()),
				index,
				call.Name,
			)
		}
		l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: local, Pos: call.At})
	}
	return nil
}

func (l *lowerer) captureLinuxX64CallResultOwnerToken(
	call *frontend.CallExpr,
	abi *linuxX64OwnerTokenLoweringABI,
) error {
	return l.captureLinuxX64CallResultOwnerTokenTo(call, abi, 0, false)
}

func (l *lowerer) captureLinuxX64CallResultOwnerTokenTo(
	call *frontend.CallExpr,
	abi *linuxX64OwnerTokenLoweringABI,
	tokenLocal int,
	hasTokenLocal bool,
) error {
	if abi == nil {
		if hasTokenLocal {
			return fmt.Errorf(
				"%s: canonical owned result requires physical owner-token ABI",
				frontend.FormatPos(call.At),
			)
		}
		return nil
	}
	resultTokens := 0
	for _, slot := range abi.contract.ResultSlots {
		if slot.Kind == callabi.LinuxX64SlotResultTokenV2 {
			resultTokens++
		}
	}
	if resultTokens == 0 {
		return nil
	}
	if resultTokens != 1 || len(abi.contract.ResultSlots) == 0 ||
		abi.contract.ResultSlots[len(abi.contract.ResultSlots)-1].Kind !=
			callabi.LinuxX64SlotResultTokenV2 {
		return fmt.Errorf(
			"%s: unsupported physical owner-token result layout for %q",
			frontend.FormatPos(call.At),
			call.Name,
		)
	}
	local := tokenLocal
	if !hasTokenLocal {
		local = l.allocScratchSlots(1)
	}
	l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: local, Pos: call.At})
	l.callResultOwnerTokens[call] = local
	return nil
}

func (l *lowerer) emitLinuxX64ReturnOwnerToken(
	expr frontend.Expr,
	pos frontend.Position,
) error {
	if l.physicalOwnerTokenABI == nil {
		return nil
	}
	resultTokens := 0
	for _, slot := range l.physicalOwnerTokenABI.contract.ResultSlots {
		if slot.Kind == callabi.LinuxX64SlotResultTokenV2 {
			resultTokens++
		}
	}
	if resultTokens == 0 {
		return nil
	}
	if resultTokens != 1 {
		return fmt.Errorf(
			"%s: multiple owner-token results are not yet supported",
			frontend.FormatPos(pos),
		)
	}
	local, ok := l.islandSliceOwnerTokenForExpr(expr)
	if !ok {
		return fmt.Errorf(
			"%s: cannot resolve physical owner token for returned value",
			frontend.FormatPos(pos),
		)
	}
	l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: local, Pos: pos})
	return nil
}
