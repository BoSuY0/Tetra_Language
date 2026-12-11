package spirv

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"os/exec"
	"unicode/utf8"
)

// VerifyWithTool runs SPIRV-Tools when it is available. The boolean reports availability.
func VerifyWithTool(ctx context.Context, data []byte) (bool, error) {
	path, err := exec.LookPath("spirv-val")
	if errors.Is(err, exec.ErrNotFound) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	cmd := exec.CommandContext(ctx, path, "--target-env", "vulkan1.1", "-")
	cmd.Stdin = bytes.NewReader(data)
	if output, err := cmd.CombinedOutput(); err != nil {
		return true, fmt.Errorf("spirv-val: %w: %s", err, output)
	}
	return true, nil
}

// Verify checks the structure of modules in the emitted SPIR-V 1.3 subset.
// It rejects unknown instructions. Use SPIRV-Tools for full semantic validation.
func Verify(data []byte) error {
	if len(data) < 20 || len(data)%4 != 0 {
		return fmt.Errorf("invalid SPIR-V byte length")
	}
	words := make([]uint32, len(data)/4)
	for i := range words {
		words[i] = binary.LittleEndian.Uint32(data[4*i:])
	}
	if words[0] != magic || words[1] != version || words[3] < 2 || words[4] != 0 {
		return fmt.Errorf("invalid SPIR-V header")
	}
	v := verifier{bound: words[3], defs: make(map[uint32]idKind)}
	for offset := 5; offset < len(words); {
		op := uint16(words[offset])
		n := int(words[offset] >> 16)
		if n == 0 || n > len(words)-offset {
			return fmt.Errorf("invalid SPIR-V instruction length at word %d", offset)
		}
		if err := v.instruction(op, words[offset+1:offset+n]); err != nil {
			return fmt.Errorf("SPIR-V word %d, opcode %d: %w", offset, op, err)
		}
		offset += n
	}
	return v.finish()
}

type idKind uint8

const (
	anyID idKind = iota
	typeID
	functionID
	globalID
	importID
	labelID
	valueID
)

type reference struct {
	id   uint32
	kind idKind
}

type verifier struct {
	bound, entry, fn, model, mode, modeEntry uint32
	defs                                     map[uint32]idKind
	refs                                     []reference
	order                                    int
	refErr                                   error
	shader, derivative, memory, ended        bool
	open, terminated, merge, phi, fwidth     bool
}

func (v *verifier) require(id uint32, kind idKind) {
	if v.order >= 6 && kind != labelID && v.refErr == nil {
		if _, exists := v.defs[id]; !exists {
			v.refErr = fmt.Errorf("id %d must be defined before use", id)
		}
	}
	v.refs = append(v.refs, reference{id: id, kind: kind})
}

func (v *verifier) define(id uint32, kind idKind) error {
	if _, exists := v.defs[id]; exists || id == 0 || id >= v.bound {
		return fmt.Errorf("invalid or duplicate definition id %d", id)
	}
	v.defs[id] = kind
	return nil
}

func (v *verifier) finish() error {
	if !v.shader || !v.memory || !v.ended || v.entry != v.fn {
		return fmt.Errorf("incomplete shader module")
	}
	if v.modeEntry != 0 && v.modeEntry != v.entry ||
		v.model == modelVertex && v.mode != 0 ||
		v.model == modelFragment && v.mode != modeOriginUpperLeft ||
		v.model == modelCompute && v.mode != modeLocalSize ||
		v.fwidth && (!v.derivative || v.model != modelFragment) {
		return fmt.Errorf("invalid execution mode or shader capability")
	}
	for _, ref := range v.refs {
		got, ok := v.defs[ref.id]
		if !ok || ref.kind != anyID && got != ref.kind &&
			!(ref.kind == valueID && got == globalID) {
			return fmt.Errorf("undefined or incorrectly used id %d", ref.id)
		}
	}
	return nil
}

func (v *verifier) instruction(op uint16, a []uint32) error {
	order := instructionOrder(op)
	if order < v.order || v.ended {
		return fmt.Errorf("incorrect instruction order")
	}
	v.order = order
	var err error
	switch order {
	case 6:
		err = v.declaration(op, a)
	case 7:
		err = v.function(op, a)
	default:
		err = v.metadata(op, a)
	}
	if err == nil {
		err = v.refErr
	}
	return err
}

func instructionOrder(op uint16) int {
	switch op {
	case opCapability:
		return 0
	case opExtInstImport:
		return 1
	case opMemoryModel:
		return 2
	case opEntryPoint:
		return 3
	case opExecutionMode:
		return 4
	case opDecorate, opMemberDecorate:
		return 5
	case opTypeVoid, opTypeBool, opTypeInt, opTypeFloat, opTypeVector, opTypeMatrix,
		opTypeImage, opTypeSampler, opTypeSampledImage, opTypeRuntimeArray, opTypeStruct,
		opTypePointer, opTypeFunction, opConstantTrue, opConstantFalse, opConstant,
		opConstantComposite, opConstantNull, opVariable:
		return 6
	default:
		return 7
	}
}

func (v *verifier) metadata(op uint16, a []uint32) error {
	switch op {
	case opCapability:
		if len(a) == 1 {
			switch a[0] {
			case capShader:
				if !v.shader {
					v.shader = true
					return nil
				}
			case capDerivativeControl:
				if !v.derivative {
					v.derivative = true
					return nil
				}
			}
		}
	case opExtInstImport:
		if len(a) >= 2 {
			n, name := wordString(a[1:])
			if name == "GLSL.std.450" && n == len(a)-1 {
				return v.define(a[0], importID)
			}
		}
	case opMemoryModel:
		if len(a) == 2 && !v.memory && a[0] == 0 && a[1] == 1 {
			v.memory = true
			return nil
		}
	case opEntryPoint:
		if len(a) >= 3 && v.entry == 0 && a[1] != 0 &&
			(a[0] == modelVertex || a[0] == modelFragment || a[0] == modelCompute) {
			if n, name := wordString(a[2:]); name != "" {
				v.model, v.entry = a[0], a[1]
				v.require(v.entry, functionID)
				for _, id := range a[2+n:] {
					v.require(id, globalID)
				}
				return nil
			}
		}
	case opExecutionMode:
		if len(a) >= 2 && v.modeEntry == 0 && a[0] != 0 &&
			(len(a) == 2 && a[1] == modeOriginUpperLeft ||
				len(a) == 5 && a[1] == modeLocalSize && a[2] != 0 && a[3] != 0 && a[4] != 0) {
			v.modeEntry, v.mode = a[0], a[1]
			return nil
		}
	case opDecorate, opMemberDecorate:
		member := op == opMemberDecorate
		at := 1
		if member {
			at++
		}
		if len(a) > at && len(a)-at-1 == decorationArity(a[at], member) {
			kind := anyID
			if member {
				kind = typeID
			}
			v.require(a[0], kind)
			return nil
		}
	}
	return fmt.Errorf("invalid module declaration")
}

func decorationArity(dec uint32, member bool) int {
	if member {
		switch dec {
		case decColMajor, decNonWritable:
			return 0
		case decMatrixStride, decOffset:
			return 1
		}
	} else {
		switch dec {
		case decBlock, decFlat:
			return 0
		case decArrayStride, decBuiltin, decLocation, decBinding, decDescriptorSet:
			return 1
		}
	}
	return -1
}

func wordString(words []uint32) (int, string) {
	var text []byte
	for i, word := range words {
		for j := 0; j < 4; j++ {
			b := byte(word)
			word >>= 8
			if b == 0 {
				if word == 0 && utf8.Valid(text) {
					return i + 1, string(text)
				}
				return 0, ""
			}
			text = append(text, b)
		}
	}
	return 0, ""
}
