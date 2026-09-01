package seccompc

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"fmt"
)

func marshalProgramObject(
	program Program,
	schemaSHA [32]byte,
	templateSHA [32]byte,
	uapiSHA [32]byte,
	semanticSHA [32]byte,
	instructions []Instruction,
	relocations []Relocation,
) ([]byte, error) {
	kind, instructionCap, err := stageKind(program.Kind)
	if err != nil {
		return nil, err
	}
	terminalCount := uint32(2)
	if program.Profile == "HOST_H3_THREE_TERMINAL" {
		terminalCount = 3
	} else if program.Profile == "UNUSED_KILL_ONLY" {
		terminalCount = 1
	}
	if uint32(len(instructions)) < terminalCount ||
		(uint32(len(instructions))-terminalCount)%4 != 0 {
		return nil, errors.New("instruction/test-node count formula mismatch")
	}
	testNodes := (uint32(len(instructions)) - terminalCount) / 4
	if len(relocations) > int(testNodes) {
		return nil, errors.New("relocation count exceeds test-node count")
	}
	instructionBytes := encodeInstructions(instructions)
	relocationBytes, err := encodeRelocations(relocations)
	if err != nil {
		return nil, err
	}
	relocationOffset := ObjectHeaderBytes + uint32(len(instructionBytes))
	totalBytes := relocationOffset + uint32(len(relocationBytes))
	if totalBytes > ObjectByteLimit {
		return nil, fmt.Errorf("object is %d bytes, exceeds %d", totalBytes, ObjectByteLimit)
	}
	object := make([]byte, totalBytes)
	copy(object[:8], ObjectMagic[:])
	binary.LittleEndian.PutUint16(object[8:10], ObjectABI)
	object[10] = kind
	object[11] = program.Variant
	binary.LittleEndian.PutUint32(object[12:16], ObjectHeaderBytes)
	binary.LittleEndian.PutUint32(object[16:20], totalBytes)
	binary.LittleEndian.PutUint32(object[20:24], uint32(len(instructions)))
	binary.LittleEndian.PutUint32(object[24:28], testNodes)
	binary.LittleEndian.PutUint32(object[28:32], uint32(len(relocations)))
	binary.LittleEndian.PutUint32(object[32:36], ObjectHeaderBytes)
	binary.LittleEndian.PutUint32(object[36:40], relocationOffset)
	binary.LittleEndian.PutUint32(object[40:44], instructionCap)
	binary.LittleEndian.PutUint32(object[44:48], terminalCount)
	copy(object[48:80], schemaSHA[:])
	copy(object[80:112], templateSHA[:])
	copy(object[112:144], uapiSHA[:])
	copy(object[144:176], semanticSHA[:])
	instructionSHA := sha256.Sum256(instructionBytes)
	relocationSHA := sha256.Sum256(relocationBytes)
	copy(object[176:208], instructionSHA[:])
	copy(object[208:240], relocationSHA[:])
	copy(object[ObjectHeaderBytes:relocationOffset], instructionBytes)
	copy(object[relocationOffset:], relocationBytes)
	if _, err := ParseProgramObject(object); err != nil {
		return nil, fmt.Errorf("serialized object is invalid: %w", err)
	}
	return object, nil
}

func encodeInstructions(instructions []Instruction) []byte {
	raw := make([]byte, len(instructions)*8)
	for index, instruction := range instructions {
		offset := index * 8
		binary.LittleEndian.PutUint16(raw[offset:offset+2], instruction.Code)
		raw[offset+2] = instruction.JT
		raw[offset+3] = instruction.JF
		binary.LittleEndian.PutUint32(raw[offset+4:offset+8], instruction.K)
	}
	return raw
}

func encodeRelocations(relocations []Relocation) ([]byte, error) {
	raw := make([]byte, len(relocations)*32)
	seen := make(map[uint32]struct{}, len(relocations))
	for index, relocation := range relocations {
		if relocation.Width != 4 || relocation.Part > 2 ||
			relocation.ExpectedPlaceholder != 0xd3adb33f^relocation.InstructionIndex {
			return nil, fmt.Errorf("relocation %d shape mismatch", index)
		}
		if _, duplicate := seen[relocation.InstructionIndex]; duplicate {
			return nil, fmt.Errorf("duplicate relocation target %d", relocation.InstructionIndex)
		}
		seen[relocation.InstructionIndex] = struct{}{}
		offset := index * 32
		binary.LittleEndian.PutUint32(raw[offset:offset+4], relocation.InstructionIndex)
		binary.LittleEndian.PutUint16(raw[offset+4:offset+6], relocation.SourceOrdinal)
		binary.LittleEndian.PutUint16(raw[offset+6:offset+8], relocation.RowOrdinal)
		binary.LittleEndian.PutUint16(raw[offset+8:offset+10], relocation.FieldOrdinal)
		raw[offset+10] = relocation.Part
		raw[offset+11] = relocation.Width
		binary.LittleEndian.PutUint32(raw[offset+12:offset+16], relocation.ExpectedPlaceholder)
	}
	return raw, nil
}

// ParseProgramObject performs the independent second pass over the closed
// object layout. It validates topology and reachability before returning a
// detached object.
func ParseProgramObject(raw []byte) (*ProgramObject, error) {
	if len(raw) < int(ObjectHeaderBytes) || len(raw) > int(ObjectByteLimit) {
		return nil, errors.New("object byte bound violated")
	}
	if !bytes.Equal(raw[:8], ObjectMagic[:]) || binary.LittleEndian.Uint16(raw[8:10]) != ObjectABI {
		return nil, errors.New("object magic or ABI mismatch")
	}
	header := ObjectHeader{
		Kind: raw[10], Variant: raw[11],
		TotalBytes:          binary.LittleEndian.Uint32(raw[16:20]),
		InstructionCount:    binary.LittleEndian.Uint32(raw[20:24]),
		TestNodeCount:       binary.LittleEndian.Uint32(raw[24:28]),
		RelocationCount:     binary.LittleEndian.Uint32(raw[28:32]),
		InstructionOffset:   binary.LittleEndian.Uint32(raw[32:36]),
		RelocationOffset:    binary.LittleEndian.Uint32(raw[36:40]),
		StageInstructionCap: binary.LittleEndian.Uint32(raw[40:44]),
		TerminalCount:       binary.LittleEndian.Uint32(raw[44:48]),
	}
	if binary.LittleEndian.Uint32(raw[12:16]) != ObjectHeaderBytes ||
		header.TotalBytes != uint32(len(raw)) || header.InstructionOffset != ObjectHeaderBytes ||
		header.RelocationOffset != ObjectHeaderBytes+header.InstructionCount*8 ||
		header.TotalBytes != header.RelocationOffset+header.RelocationCount*32 {
		return nil, errors.New("object header arithmetic mismatch")
	}
	if !allZero(raw[240:256]) {
		return nil, errors.New("object header reserved bytes are nonzero")
	}
	copy(header.SchemaSHA256[:], raw[48:80])
	copy(header.PolicyTemplateSHA256[:], raw[80:112])
	copy(header.LinuxUAPISHA256[:], raw[112:144])
	copy(header.SemanticIRSHA256[:], raw[144:176])
	copy(header.PlaceholderInstructionSHA256[:], raw[176:208])
	copy(header.RelocationTableSHA256[:], raw[208:240])

	kindName, expectedCap, err := kindNameAndCap(header.Kind)
	if err != nil {
		return nil, err
	}
	if header.StageInstructionCap != expectedCap || header.InstructionCount > expectedCap {
		return nil, errors.New("object stage cap mismatch")
	}
	if header.Kind < 4 {
		if header.Variant < 1 || header.Variant > 7 {
			return nil, errors.New("C object variant is outside 1..7")
		}
	} else if header.Variant != 0 {
		return nil, errors.New("Host object variant is not zero")
	}
	expectedTerminals := uint32(2)
	if kindName == "H3" {
		expectedTerminals = 3
	}
	if (header.Variant == 5 && kindName == "W2") ||
		(header.Variant == 6 && kindName == "R2") ||
		(header.Variant == 7 && kindName == "W2") {
		expectedTerminals = 1
	}
	if header.TerminalCount != expectedTerminals ||
		header.InstructionCount != 4*header.TestNodeCount+header.TerminalCount ||
		header.RelocationCount > header.TestNodeCount {
		return nil, errors.New("object terminal/test-node formula mismatch")
	}
	instructionRaw := raw[header.InstructionOffset:header.RelocationOffset]
	relocationRaw := raw[header.RelocationOffset:]
	if sha256.Sum256(instructionRaw) != header.PlaceholderInstructionSHA256 ||
		sha256.Sum256(relocationRaw) != header.RelocationTableSHA256 {
		return nil, errors.New("object table digest mismatch")
	}
	instructions := decodeInstructions(instructionRaw)
	relocations, err := decodeRelocations(relocationRaw, instructions, header.TestNodeCount)
	if err != nil {
		return nil, err
	}
	if err := validateInstructionTopology(instructions, header.TestNodeCount, header.TerminalCount); err != nil {
		return nil, err
	}
	return &ProgramObject{
		Header:       header,
		Instructions: instructions,
		Relocations:  relocations,
		Bytes:        append([]byte(nil), raw...),
	}, nil
}

func decodeInstructions(raw []byte) []Instruction {
	instructions := make([]Instruction, len(raw)/8)
	for index := range instructions {
		offset := index * 8
		instructions[index] = Instruction{
			Code: binary.LittleEndian.Uint16(raw[offset : offset+2]),
			JT:   raw[offset+2], JF: raw[offset+3],
			K: binary.LittleEndian.Uint32(raw[offset+4 : offset+8]),
		}
	}
	return instructions
}

func decodeRelocations(
	raw []byte,
	instructions []Instruction,
	testNodes uint32,
) ([]Relocation, error) {
	relocations := make([]Relocation, len(raw)/32)
	seen := make(map[uint32]struct{}, len(relocations))
	var priorInstructionIndex uint32
	for index := range relocations {
		offset := index * 32
		if !allZero(raw[offset+16 : offset+32]) {
			return nil, fmt.Errorf("relocation %d reserved bytes are nonzero", index)
		}
		row := Relocation{
			InstructionIndex: binary.LittleEndian.Uint32(raw[offset : offset+4]),
			SourceOrdinal:    binary.LittleEndian.Uint16(raw[offset+4 : offset+6]),
			RowOrdinal:       binary.LittleEndian.Uint16(raw[offset+6 : offset+8]),
			FieldOrdinal:     binary.LittleEndian.Uint16(raw[offset+8 : offset+10]),
			Part:             raw[offset+10], Width: raw[offset+11],
			ExpectedPlaceholder: binary.LittleEndian.Uint32(raw[offset+12 : offset+16]),
		}
		if row.InstructionIndex >= testNodes*4 || row.InstructionIndex%4 != 1 ||
			row.Width != 4 || row.Part > 2 ||
			row.ExpectedPlaceholder != 0xd3adb33f^row.InstructionIndex ||
			instructions[row.InstructionIndex].K != row.ExpectedPlaceholder {
			return nil, fmt.Errorf("relocation %d target/placeholder mismatch", index)
		}
		if index > 0 && row.InstructionIndex <= priorInstructionIndex {
			return nil, fmt.Errorf("relocation %d is not in strict instruction order", index)
		}
		priorInstructionIndex = row.InstructionIndex
		opcode := instructions[row.InstructionIndex].Code
		if opcode != OpJumpEqual && opcode != OpJumpGreater && opcode != OpJumpGreaterEqual {
			return nil, fmt.Errorf("relocation %d does not target a comparison", index)
		}
		if _, duplicate := seen[row.InstructionIndex]; duplicate {
			return nil, fmt.Errorf("duplicate relocation target %d", row.InstructionIndex)
		}
		seen[row.InstructionIndex] = struct{}{}
		relocations[index] = row
	}
	return relocations, nil
}

func validateInstructionTopology(
	instructions []Instruction,
	testNodes, terminalCount uint32,
) error {
	if terminalCount == 1 {
		if testNodes != 0 || len(instructions) != 1 ||
			instructions[0] != (Instruction{Code: OpReturn, K: SeccompRetKillProcess}) {
			return errors.New("unused leaf is not one KILL terminal")
		}
		return nil
	}
	terminalStart := testNodes * 4
	for node := uint32(0); node < testNodes; node++ {
		pc := node * 4
		load := instructions[pc]
		comparison := instructions[pc+1]
		trueJump := instructions[pc+2]
		falseJump := instructions[pc+3]
		if load.Code != OpLoadAbsoluteWord || load.JT != 0 || load.JF != 0 || !validLoadOffset(load.K) ||
			(comparison.Code != OpJumpEqual && comparison.Code != OpJumpGreater && comparison.Code != OpJumpGreaterEqual) ||
			comparison.JT != 0 || comparison.JF != 1 ||
			trueJump.Code != OpJumpAlways || trueJump.JT != 0 || trueJump.JF != 0 ||
			falseJump.Code != OpJumpAlways || falseJump.JT != 0 ||
			falseJump.JF != 0 {
			return fmt.Errorf("test node %d has a forbidden instruction shape", node)
		}
		trueTarget := pc + 3 + trueJump.K
		falseTarget := pc + 4 + falseJump.K
		if !validForwardTarget(trueTarget, pc, terminalStart, uint32(len(instructions))) ||
			!validForwardTarget(falseTarget, pc, terminalStart, uint32(len(instructions))) {
			return fmt.Errorf("test node %d has an invalid forward target", node)
		}
	}
	want := []uint32{SeccompRetAllow, SeccompRetKillProcess}
	if terminalCount == 3 {
		want = append(want, SeccompRetErrnoEPERM)
	}
	for index, action := range want {
		instruction := instructions[int(terminalStart)+index]
		if instruction != (Instruction{Code: OpReturn, K: action}) {
			return errors.New("terminal order or action mismatch")
		}
	}
	reachable := make(map[uint32]bool, len(instructions))
	stack := []uint32{0}
	for len(stack) > 0 {
		pc := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if reachable[pc] {
			continue
		}
		reachable[pc] = true
		if pc >= terminalStart {
			continue
		}
		trueTarget := pc + 3 + instructions[pc+2].K
		falseTarget := pc + 4 + instructions[pc+3].K
		stack = append(stack, trueTarget, falseTarget)
	}
	for node := uint32(0); node < testNodes; node++ {
		if !reachable[node*4] {
			return fmt.Errorf("test node %d is unreachable", node)
		}
	}
	for terminal := uint32(0); terminal < terminalCount; terminal++ {
		if !reachable[terminalStart+terminal] {
			return fmt.Errorf("terminal %d is unreachable", terminal)
		}
	}
	return nil
}

func validLoadOffset(offset uint32) bool {
	if offset == 0 || offset == 4 || offset == 8 || offset == 12 {
		return true
	}
	return offset >= 16 && offset <= 60 && offset%4 == 0
}

func validForwardTarget(target, pc, terminalStart, instructionCount uint32) bool {
	if target <= pc+3 || target >= instructionCount {
		return false
	}
	return (target < terminalStart && target%4 == 0) || target >= terminalStart
}

func kindNameAndCap(kind uint8) (string, uint32, error) {
	names := []string{"B0", "C1", "W2", "R2", "H0", "H1", "H2", "H3"}
	if int(kind) >= len(names) {
		return "", 0, fmt.Errorf("object kind %d is invalid", kind)
	}
	_, cap, _ := stageKind(names[kind])
	return names[kind], cap, nil
}

func allZero(raw []byte) bool {
	for _, value := range raw {
		if value != 0 {
			return false
		}
	}
	return true
}

// MaterializeProgram applies immediate-only relocations from a fixed resolved
// value registry and returns exact sock_filter bytes. It never edits object
// bytes, jumps, terminals, lengths, or topology.
func MaterializeProgram(raw []byte, values ResolutionValues) ([]byte, [32]byte, error) {
	object, err := ParseProgramObject(raw)
	if err != nil {
		return nil, [32]byte{}, err
	}
	instructions := append([]Instruction(nil), object.Instructions...)
	for _, relocation := range object.Relocations {
		value, err := relocationValue(relocation, values)
		if err != nil {
			return nil, [32]byte{}, err
		}
		if instructions[relocation.InstructionIndex].K != relocation.ExpectedPlaceholder {
			return nil, [32]byte{}, errors.New(
				"relocation placeholder changed before materialization",
			)
		}
		instructions[relocation.InstructionIndex].K = value
	}
	if err := validateInstructionTopology(instructions, object.Header.TestNodeCount, object.Header.TerminalCount); err != nil {
		return nil, [32]byte{}, fmt.Errorf("materialized topology: %w", err)
	}
	program := encodeInstructions(instructions)
	return program, sha256.Sum256(program), nil
}

func relocationValue(relocation Relocation, values ResolutionValues) (uint32, error) {
	var value uint64
	if relocation.SourceOrdinal >= CallsiteOrdinalBase {
		index := int(relocation.SourceOrdinal - CallsiteOrdinalBase)
		if index >= len(values.Callsites) || relocation.RowOrdinal != 0 ||
			relocation.FieldOrdinal != 0 {
			return 0, errors.New("callsite relocation ordinal mismatch")
		}
		value = values.Callsites[index]
	} else {
		source := int(relocation.SourceOrdinal)
		row := int(relocation.RowOrdinal)
		field := int(relocation.FieldOrdinal)
		if source >= len(values.Sources) || row >= len(values.Sources[source]) ||
			field >= len(values.Sources[source][row]) {
			return 0, errors.New("source relocation ordinal mismatch")
		}
		value = values.Sources[source][row][field]
	}
	switch relocation.Part {
	case 0, 2:
		if relocation.Part == 2 && value > 0xffffffff {
			return 0, errors.New("FULL32 relocation value exceeds u32")
		}
		return uint32(value), nil
	case 1:
		return uint32(value >> 32), nil
	default:
		return 0, errors.New("unknown relocation part")
	}
}

// EvaluateProgram executes the closed cBPF subset over one seccomp_data value.
// It is used for deterministic compiler-side differential tests; the Python
// oracle is authored separately and remains the independent byte authority.
func EvaluateProgram(program []byte, data SeccompData) (uint32, error) {
	if len(program) == 0 || len(program)%8 != 0 || len(program) > int(ObjectByteLimit) {
		return 0, errors.New("program byte shape mismatch")
	}
	instructions := decodeInstructions(program)
	pc := uint32(0)
	var accumulator uint32
	for steps := 0; steps <= len(instructions); steps++ {
		if pc >= uint32(len(instructions)) {
			return 0, errors.New("program counter escaped")
		}
		instruction := instructions[pc]
		switch instruction.Code {
		case OpLoadAbsoluteWord:
			value, err := seccompWord(data, instruction.K)
			if err != nil {
				return 0, err
			}
			accumulator = value
			pc++
		case OpJumpEqual, OpJumpGreater, OpJumpGreaterEqual:
			match := false
			switch instruction.Code {
			case OpJumpEqual:
				match = accumulator == instruction.K
			case OpJumpGreater:
				match = accumulator > instruction.K
			case OpJumpGreaterEqual:
				match = accumulator >= instruction.K
			}
			if match {
				pc += uint32(instruction.JT) + 1
			} else {
				pc += uint32(instruction.JF) + 1
			}
		case OpJumpAlways:
			pc += instruction.K + 1
		case OpReturn:
			return instruction.K, nil
		default:
			return 0, fmt.Errorf("forbidden opcode %#x", instruction.Code)
		}
	}
	return 0, errors.New("program did not terminate within instruction bound")
}

func seccompWord(data SeccompData, offset uint32) (uint32, error) {
	switch offset {
	case 0:
		return data.NR, nil
	case 4:
		return data.Arch, nil
	case 8:
		return uint32(data.IP), nil
	case 12:
		return uint32(data.IP >> 32), nil
	}
	if offset >= 16 && offset <= 60 && offset%4 == 0 {
		argument := (offset - 16) / 8
		if argument >= 6 {
			return 0, errors.New("argument offset is outside seccomp_data")
		}
		value := data.Args[argument]
		if (offset-16)%8 == 0 {
			return uint32(value), nil
		}
		return uint32(value >> 32), nil
	}
	return 0, fmt.Errorf("unsupported seccomp_data offset %d", offset)
}
