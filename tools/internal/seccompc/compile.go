package seccompc

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"sort"
)

type immediateSpec struct {
	Literal       uint32
	Dynamic       bool
	SourceOrdinal uint16
	RowOrdinal    uint16
	FieldOrdinal  uint16
	Part          uint8
	Width         uint8
}

func (value immediateSpec) key() string {
	if !value.Dynamic {
		return fmt.Sprintf("L:%08x", value.Literal)
	}
	return fmt.Sprintf(
		"D:%04x:%04x:%04x:%02x:%02x",
		value.SourceOrdinal, value.RowOrdinal, value.FieldOrdinal, value.Part, value.Width,
	)
}

type target struct {
	node     *semanticNode
	terminal uint32
	isTerm   bool
}

func terminalTarget(action uint32) target {
	return target{terminal: action, isTerm: true}
}

func (value target) key() string {
	if value.isTerm {
		return fmt.Sprintf("T:%08x", value.terminal)
	}
	return fmt.Sprintf("N:%d", value.node.id)
}

func (value target) digest() [32]byte {
	if value.isTerm {
		var raw [5]byte
		raw[0] = 'T'
		binary.BigEndian.PutUint32(raw[1:], value.terminal)
		return sha256.Sum256(raw[:])
	}
	return value.node.digest
}

type semanticNode struct {
	id        uint32
	offset    uint32
	op        uint16
	immediate immediateSpec
	whenTrue  target
	whenFalse target
	digest    [32]byte
	tupleKey  string
}

type dagBuilder struct {
	nextID uint32
	nodes  map[string]*semanticNode
}

func newDAGBuilder() *dagBuilder {
	return &dagBuilder{nodes: make(map[string]*semanticNode)}
}

func (builder *dagBuilder) node(
	offset uint32,
	op uint16,
	immediate immediateSpec,
	whenTrue target,
	whenFalse target,
) target {
	if whenTrue.key() == whenFalse.key() {
		return whenTrue
	}
	tupleKey := fmt.Sprintf(
		"%08x:%04x:%s:%s:%s",
		offset, op, immediate.key(), whenTrue.key(), whenFalse.key(),
	)
	if existing := builder.nodes[tupleKey]; existing != nil {
		return target{node: existing}
	}
	trueDigest := whenTrue.digest()
	falseDigest := whenFalse.digest()
	var preimage bytes.Buffer
	preimage.WriteString("tetra.seccomp.semantic-node.v2\x00")
	_ = binary.Write(&preimage, binary.BigEndian, offset)
	_ = binary.Write(&preimage, binary.BigEndian, op)
	preimage.WriteString(immediate.key())
	preimage.WriteByte(0)
	preimage.Write(trueDigest[:])
	preimage.Write(falseDigest[:])
	node := &semanticNode{
		id: builder.nextID, offset: offset, op: op, immediate: immediate,
		whenTrue: whenTrue, whenFalse: whenFalse,
		digest: sha256.Sum256(preimage.Bytes()), tupleKey: tupleKey,
	}
	builder.nextID++
	builder.nodes[tupleKey] = node
	return target{node: node}
}

type tupleRow struct {
	rule     Rule
	tuple    Tuple
	action   uint32
	tupleJCS []byte
}

type callsiteRowGroup struct {
	callsiteIndex int
	callsiteID    string
	action        uint32
	rows          []tupleRow
}

// Compile validates canonical template bytes, creates all 32 deterministic
// objects, reparses every object, and checks the complete stacked-path cap.
func Compile(raw []byte, options CompileOptions) (*Bundle, error) {
	template, canonical, err := ParseTemplate(raw)
	if err != nil {
		return nil, err
	}
	return CompileTemplate(template, canonical, options)
}

func CompileTemplate(
	template *Template,
	canonical []byte,
	options CompileOptions,
) (*Bundle, error) {
	if err := ValidateTemplate(template); err != nil {
		return nil, err
	}
	recanonical, err := MarshalCanonical(template)
	if err != nil {
		return nil, fmt.Errorf("canonicalize validated template: %w", err)
	}
	if !bytes.Equal(canonical, recanonical) {
		return nil, errors.New("template model does not match canonical input bytes")
	}
	templateSHA := sha256.Sum256(canonical)
	uapiRaw, _ := hex.DecodeString(template.LinuxUAPISHA256)
	var uapiSHA [32]byte
	copy(uapiSHA[:], uapiRaw)
	schemaSHA := options.SchemaSHA256
	if schemaSHA == ([32]byte{}) {
		return nil, errors.New("exact schema SHA-256 is required")
	}

	bundle := &Bundle{
		CanonicalTemplate: append([]byte(nil), canonical...),
		TemplateSHA256:    templateSHA,
		SchemaSHA256:      schemaSHA,
		LinuxUAPISHA256:   uapiSHA,
		Programs:          make([]ProgramArtifact, 0, ProgramCount),
	}
	for _, program := range template.Programs {
		artifact, err := compileProgram(template, program, schemaSHA, templateSHA, uapiSHA)
		if err != nil {
			return nil, fmt.Errorf(
				"compile %s: %w",
				ProgramName(program.Variant, program.Kind),
				err,
			)
		}
		parsed, err := ParseProgramObject(artifact.Object)
		if err != nil {
			return nil, fmt.Errorf("reparse %s: %w", artifact.Name, err)
		}
		if parsed.Header.SemanticIRSHA256 != artifact.SemanticIRSHA256 ||
			sha256.Sum256(parsed.Bytes) != artifact.ObjectSHA256 {
			return nil, fmt.Errorf("object replay identity mismatch for %s", artifact.Name)
		}
		bundle.Programs = append(bundle.Programs, artifact)
	}
	if err := validatePathCap(bundle.Programs); err != nil {
		return nil, err
	}
	bundle.ProjectionSHA256 = bundleProjection(bundle)
	return bundle, nil
}

func compileProgram(
	template *Template,
	program Program,
	schemaSHA [32]byte,
	templateSHA [32]byte,
	uapiSHA [32]byte,
) (ProgramArtifact, error) {
	name := ProgramName(program.Variant, program.Kind)
	_, instructionCap, err := stageKind(program.Kind)
	if err != nil {
		return ProgramArtifact{}, err
	}
	if program.Profile == "UNUSED_KILL_ONLY" {
		instructions := []Instruction{{Code: OpReturn, K: SeccompRetKillProcess}}
		semantic := sha256.Sum256([]byte("tetra.seccomp.unused-kill-only.v2\x00" + name))
		object, err := marshalProgramObject(
			program, schemaSHA, templateSHA, uapiSHA, semantic, instructions, nil,
		)
		if err != nil {
			return ProgramArtifact{}, err
		}
		return ProgramArtifact{
			Name: name, Kind: program.Kind, Variant: program.Variant,
			Profile: program.Profile, TerminalCount: 1,
			SemanticIRSHA256: semantic, ObjectSHA256: sha256.Sum256(object), Object: object,
		}, nil
	}

	builder := newDAGBuilder()
	kill := terminalTarget(SeccompRetKillProcess)
	grouped, err := programRows(template, program)
	if err != nil {
		return ProgramArtifact{}, err
	}
	if len(grouped) == 0 {
		return ProgramArtifact{}, errors.New("program has no semantic rows")
	}
	numbers := make([]uint32, 0, len(grouped))
	groupRoots := make(map[uint32]target, len(grouped))
	for number := range grouped {
		numbers = append(numbers, number)
	}
	sort.Slice(numbers, func(i, j int) bool { return numbers[i] < numbers[j] })
	for _, number := range numbers {
		groupRoots[number] = buildSameNumberGroup(builder, template, grouped[number], kill)
	}
	syscallRoot := buildSyscallTree(builder, numbers, groupRoots, kill)
	x32Root := builder.node(
		0, OpJumpGreaterEqual, immediateSpec{Literal: X32SyscallBit}, kill, syscallRoot,
	)
	root := builder.node(
		4, OpJumpEqual, immediateSpec{Literal: AuditArchX8664}, x32Root, kill,
	)
	ordered, err := topologicalNodes(root)
	if err != nil {
		return ProgramArtifact{}, err
	}
	terminalActions := []uint32{SeccompRetAllow, SeccompRetKillProcess}
	if program.Profile == "HOST_H3_THREE_TERMINAL" {
		terminalActions = append(terminalActions, SeccompRetErrnoEPERM)
	}
	instructions, relocations, err := emitInstructions(ordered, terminalActions)
	if err != nil {
		return ProgramArtifact{}, err
	}
	if uint32(len(instructions)) > instructionCap {
		return ProgramArtifact{}, fmt.Errorf(
			"instruction count %d exceeds %s cap %d",
			len(instructions),
			program.Kind,
			instructionCap,
		)
	}
	semantic, err := semanticIRDigest(name, program, root, ordered)
	if err != nil {
		return ProgramArtifact{}, err
	}
	object, err := marshalProgramObject(
		program, schemaSHA, templateSHA, uapiSHA, semantic, instructions, relocations,
	)
	if err != nil {
		return ProgramArtifact{}, err
	}
	return ProgramArtifact{
		Name: name, Kind: program.Kind, Variant: program.Variant,
		Profile: program.Profile, TerminalCount: uint8(len(terminalActions)),
		SemanticIRSHA256: semantic, ObjectSHA256: sha256.Sum256(object), Object: object,
	}, nil
}

func programRows(template *Template, program Program) (map[uint32][]callsiteRowGroup, error) {
	rules := make(map[string]Rule, len(template.Rules))
	for _, rule := range template.Rules {
		rules[rule.ID] = rule
	}
	byNumberAndCallsite := make(map[uint32]map[string]*callsiteRowGroup)
	for _, member := range program.Members {
		rule := rules[member.RuleID]
		number, _ := parseHex32(rule.SyscallNR)
		action := SeccompRetAllow
		if member.Action == "DENY_EPERM" {
			action = SeccompRetErrnoEPERM
		}
		if byNumberAndCallsite[number] == nil {
			byNumberAndCallsite[number] = make(map[string]*callsiteRowGroup)
		}
		group := byNumberAndCallsite[number][rule.CallsiteID]
		if group == nil {
			group = &callsiteRowGroup{
				callsiteIndex: callsiteIndex(template.Callsites, rule.CallsiteID),
				callsiteID:    rule.CallsiteID,
				action:        action,
			}
			byNumberAndCallsite[number][rule.CallsiteID] = group
		} else if group.action != action {
			return nil, fmt.Errorf("callsite %s has mixed terminal actions", rule.CallsiteID)
		}
		for _, tuple := range rule.Tuples {
			if !containsVariant(tuple.Variants, program.Variant) {
				continue
			}
			encoded, err := MarshalCanonical(tuple)
			if err != nil {
				return nil, err
			}
			group.rows = append(group.rows, tupleRow{
				rule: rule, tuple: tuple, action: action, tupleJCS: encoded,
			})
		}
	}
	grouped := make(map[uint32][]callsiteRowGroup, len(byNumberAndCallsite))
	for number, callsites := range byNumberAndCallsite {
		for _, group := range callsites {
			sort.Slice(group.rows, func(i, j int) bool {
				left, right := group.rows[i], group.rows[j]
				if left.rule.ID != right.rule.ID {
					return left.rule.ID < right.rule.ID
				}
				return bytes.Compare(left.tupleJCS, right.tupleJCS) < 0
			})
			grouped[number] = append(grouped[number], *group)
		}
		sort.Slice(grouped[number], func(i, j int) bool {
			return grouped[number][i].callsiteID < grouped[number][j].callsiteID
		})
	}
	return grouped, nil
}

func buildSameNumberGroup(
	builder *dagBuilder,
	template *Template,
	groups []callsiteRowGroup,
	failure target,
) target {
	comparisonOrder := exactArgumentComparisonOrder(template, groups)
	continuation := failure
	for index := len(groups) - 1; index >= 0; index-- {
		group := groups[index]
		argumentRoot := buildDirectTupleRows(
			builder,
			template,
			group.rows,
			group.action,
			comparisonOrder,
		)
		continuation = matchDynamicCallsite(
			builder,
			group.callsiteIndex,
			argumentRoot,
			continuation,
		)
	}
	return continuation
}

func buildDirectTupleRows(
	builder *dagBuilder,
	template *Template,
	rows []tupleRow,
	action uint32,
	comparisonOrder []int,
) target {
	allExact := true
	for _, row := range rows {
		for _, domain := range row.tuple.Args {
			if domain.Kind != "EXACT" {
				allExact = false
				break
			}
		}
	}
	if allExact {
		return buildExactTupleRows(
			builder,
			template,
			rows,
			action,
			comparisonOrder,
		)
	}
	continuation := terminalTarget(SeccompRetKillProcess)
	success := terminalTarget(action)
	suffixStart := len(rows[0].tuple.Args)
	for argument := suffixStart - 1; argument >= 0; argument-- {
		common := true
		for row := 1; row < len(rows); row++ {
			if !sameCompiledDomain(
				rows[0].tuple.Args[argument],
				rows[row].tuple.Args[argument],
			) {
				common = false
				break
			}
		}
		if !common {
			break
		}
		suffixStart = argument
	}
	sharedSuccess := success
	for argument := len(rows[0].tuple.Args) - 1; argument >= suffixStart; argument-- {
		sharedSuccess = matchDomain(
			builder,
			uint32(16+8*argument),
			rows[0].tuple.Args[argument],
			template,
			sharedSuccess,
			continuation,
		)
	}
	for rowIndex := len(rows) - 1; rowIndex >= 0; rowIndex-- {
		root := sharedSuccess
		for argument := suffixStart - 1; argument >= 0; argument-- {
			root = matchDomain(
				builder,
				uint32(16+8*argument),
				rows[rowIndex].tuple.Args[argument],
				template,
				root,
				continuation,
			)
		}
		continuation = root
	}
	return continuation
}

type exactComparison struct {
	offset    uint32
	immediate immediateSpec
}

func exactArgumentComparisonOrder(
	template *Template,
	groups []callsiteRowGroup,
) []int {
	comparisons := make([][]exactComparison, 0)
	for _, group := range groups {
		for _, row := range group.rows {
			current := make([]exactComparison, 0, 12)
			for argument, domain := range row.tuple.Args {
				if domain.Kind != "EXACT" {
					return nil
				}
				words := scalarWords(template, domain.Value)
				current = append(
					current,
					exactComparison{offset: uint32(20 + 8*argument), immediate: words.high},
					exactComparison{offset: uint32(16 + 8*argument), immediate: words.low},
				)
			}
			comparisons = append(comparisons, current)
		}
	}
	if len(comparisons) == 0 {
		return nil
	}
	order := make([]int, len(comparisons[0]))
	distinctCounts := make([]int, len(order))
	for index := range order {
		order[index] = index
		values := make(map[string]struct{}, len(comparisons))
		for row := range comparisons {
			values[comparisons[row][index].immediate.key()] = struct{}{}
		}
		distinctCounts[index] = len(values)
	}
	sort.SliceStable(order, func(i, j int) bool {
		left, right := order[i], order[j]
		if distinctCounts[left] != distinctCounts[right] {
			return distinctCounts[left] > distinctCounts[right]
		}
		leftComparison := comparisons[0][left]
		rightComparison := comparisons[0][right]
		leftRank := semanticWordRank(leftComparison.offset)
		rightRank := semanticWordRank(rightComparison.offset)
		if leftRank != rightRank {
			return leftRank < rightRank
		}
		return left < right
	})
	return order
}

func buildExactTupleRows(
	builder *dagBuilder,
	template *Template,
	rows []tupleRow,
	action uint32,
	comparisonOrder []int,
) target {
	comparisons := make([][]exactComparison, len(rows))
	for rowIndex, row := range rows {
		comparisons[rowIndex] = make([]exactComparison, 0, 12)
		for argument, domain := range row.tuple.Args {
			words := scalarWords(template, domain.Value)
			comparisons[rowIndex] = append(
				comparisons[rowIndex],
				exactComparison{offset: uint32(20 + 8*argument), immediate: words.high},
				exactComparison{offset: uint32(16 + 8*argument), immediate: words.low},
			)
		}
		if len(comparisonOrder) == len(comparisons[rowIndex]) {
			ordered := make([]exactComparison, len(comparisonOrder))
			for index, sourceIndex := range comparisonOrder {
				ordered[index] = comparisons[rowIndex][sourceIndex]
			}
			comparisons[rowIndex] = ordered
		}
	}
	prefixEnd := 0
	for prefixEnd < len(comparisons[0]) &&
		allExactComparisonsEqual(comparisons, prefixEnd) {
		prefixEnd++
	}
	suffixStart := len(comparisons[0])
	for suffixStart > prefixEnd &&
		allExactComparisonsEqual(comparisons, suffixStart-1) {
		suffixStart--
	}
	failure := terminalTarget(SeccompRetKillProcess)
	sharedSuccess := terminalTarget(action)
	for index := len(comparisons[0]) - 1; index >= suffixStart; index-- {
		comparison := comparisons[0][index]
		sharedSuccess = builder.node(
			comparison.offset,
			OpJumpEqual,
			comparison.immediate,
			sharedSuccess,
			failure,
		)
	}
	continuation := sharedSuccess
	if prefixEnd < suffixStart {
		continuation = buildExactComparisonGroups(
			builder,
			comparisons,
			prefixEnd,
			suffixStart,
			sharedSuccess,
			failure,
		)
	}
	for index := prefixEnd - 1; index >= 0; index-- {
		comparison := comparisons[0][index]
		continuation = builder.node(
			comparison.offset,
			OpJumpEqual,
			comparison.immediate,
			continuation,
			failure,
		)
	}
	return continuation
}

type exactComparisonGroup struct {
	rows []int
}

func buildExactComparisonGroups(
	builder *dagBuilder,
	comparisons [][]exactComparison,
	prefixEnd int,
	suffixStart int,
	success target,
	failure target,
) target {
	groups := make([]exactComparisonGroup, 0, len(comparisons))
	byTail := make(map[string]int, len(comparisons))
	for row := range comparisons {
		var key bytes.Buffer
		for index := prefixEnd + 1; index < suffixStart; index++ {
			comparison := comparisons[row][index]
			fmt.Fprintf(
				&key,
				"%08x:%s\x00",
				comparison.offset,
				comparison.immediate.key(),
			)
		}
		keyText := key.String()
		groupIndex, exists := byTail[keyText]
		if !exists {
			groupIndex = len(groups)
			byTail[keyText] = groupIndex
			groups = append(groups, exactComparisonGroup{})
		}
		groups[groupIndex].rows = append(groups[groupIndex].rows, row)
	}
	continuation := failure
	for groupIndex := len(groups) - 1; groupIndex >= 0; groupIndex-- {
		group := groups[groupIndex]
		groupSuccess := success
		firstRow := group.rows[0]
		for index := suffixStart - 1; index > prefixEnd; index-- {
			comparison := comparisons[firstRow][index]
			groupSuccess = builder.node(
				comparison.offset,
				OpJumpEqual,
				comparison.immediate,
				groupSuccess,
				continuation,
			)
		}
		groupRoot := continuation
		for rowIndex := len(group.rows) - 1; rowIndex >= 0; rowIndex-- {
			comparison := comparisons[group.rows[rowIndex]][prefixEnd]
			groupRoot = builder.node(
				comparison.offset,
				OpJumpEqual,
				comparison.immediate,
				groupSuccess,
				groupRoot,
			)
		}
		continuation = groupRoot
	}
	return continuation
}

func allExactComparisonsEqual(comparisons [][]exactComparison, index int) bool {
	want := comparisons[0][index]
	for row := 1; row < len(comparisons); row++ {
		current := comparisons[row][index]
		if current.offset != want.offset ||
			current.immediate.key() != want.immediate.key() {
			return false
		}
	}
	return true
}

func sameCompiledDomain(left, right Domain) bool {
	leftRaw, leftErr := MarshalCanonical(left)
	rightRaw, rightErr := MarshalCanonical(right)
	return leftErr == nil && rightErr == nil && bytes.Equal(leftRaw, rightRaw)
}

func buildSyscallTree(
	builder *dagBuilder,
	numbers []uint32,
	groups map[uint32]target,
	failure target,
) target {
	if len(numbers) == 0 {
		return failure
	}
	middle := (len(numbers) - 1) / 2
	number := numbers[middle]
	left := buildSyscallTree(builder, numbers[:middle], groups, failure)
	right := buildSyscallTree(builder, numbers[middle+1:], groups, failure)
	branch := builder.node(0, OpJumpGreater, immediateSpec{Literal: number}, right, left)
	return builder.node(0, OpJumpEqual, immediateSpec{Literal: number}, groups[number], branch)
}

func matchDynamicCallsite(builder *dagBuilder, index int, success, failure target) target {
	ordinal := CallsiteOrdinalBase + uint16(index)
	low := immediateSpec{Dynamic: true, SourceOrdinal: ordinal, Part: 0, Width: 4}
	high := immediateSpec{Dynamic: true, SourceOrdinal: ordinal, Part: 1, Width: 4}
	lowNode := builder.node(8, OpJumpEqual, low, success, failure)
	return builder.node(12, OpJumpEqual, high, lowNode, failure)
}

func matchDomain(
	builder *dagBuilder,
	offset uint32,
	domain Domain,
	template *Template,
	success target,
	failure target,
) target {
	switch domain.Kind {
	case "EXACT":
		return matchEqual64(builder, offset, scalarWords(template, domain.Value), success, failure)
	case "UNSIGNED_RANGE":
		upper := matchLessEqual64(
			builder,
			offset,
			scalarWords(template, domain.Hi),
			success,
			failure,
		)
		return matchGreaterEqual64(
			builder,
			offset,
			scalarWords(template, domain.Lo),
			upper,
			failure,
		)
	case "UNSIGNED_SET":
		return matchSet64(builder, offset, domain.Values, template, success, failure)
	default:
		panic("validated domain kind changed")
	}
}

type scalarWordPair struct {
	low  immediateSpec
	high immediateSpec
}

type boolAlgebra struct {
	builder *dagBuilder
	apply   map[string]target
	negate  map[string]target
	action  map[string]target
}

func newBoolAlgebra(builder *dagBuilder) *boolAlgebra {
	return &boolAlgebra{
		builder: builder,
		apply:   make(map[string]target),
		negate:  make(map[string]target),
		action:  make(map[string]target),
	}
}

func (algebra *boolAlgebra) tuple(template *Template, tuple Tuple) target {
	result := terminalTarget(SeccompRetAllow)
	for argument := 0; argument < 6; argument++ {
		result = algebra.and(
			result,
			algebra.domain(template, uint32(16+8*argument), tuple.Args[argument]),
		)
	}
	return result
}

func (algebra *boolAlgebra) domain(template *Template, offset uint32, domain Domain) target {
	switch domain.Kind {
	case "EXACT":
		return algebra.equal64(offset, scalarWords(template, domain.Value))
	case "UNSIGNED_RANGE":
		lower := algebra.greaterEqual64(offset, scalarWords(template, domain.Lo))
		upper := algebra.lessEqual64(offset, scalarWords(template, domain.Hi))
		return algebra.and(lower, upper)
	case "UNSIGNED_SET":
		result := terminalTarget(SeccompRetKillProcess)
		for _, value := range domain.Values {
			result = algebra.or(result, algebra.equal64(offset, scalarWords(template, value)))
		}
		return result
	default:
		panic("validated domain kind changed")
	}
}

func (algebra *boolAlgebra) equal64(offset uint32, value scalarWordPair) target {
	high := algebra.atom(offset+4, OpJumpEqual, value.high)
	low := algebra.atom(offset, OpJumpEqual, value.low)
	return algebra.and(high, low)
}

func (algebra *boolAlgebra) greaterEqual64(offset uint32, value scalarWordPair) target {
	highGreater := algebra.atom(offset+4, OpJumpGreater, value.high)
	highEqual := algebra.atom(offset+4, OpJumpEqual, value.high)
	lowGreaterEqual := algebra.atom(offset, OpJumpGreaterEqual, value.low)
	return algebra.or(highGreater, algebra.and(highEqual, lowGreaterEqual))
}

func (algebra *boolAlgebra) lessEqual64(offset uint32, value scalarWordPair) target {
	highLess := algebra.not(algebra.atom(offset+4, OpJumpGreaterEqual, value.high))
	highEqual := algebra.atom(offset+4, OpJumpEqual, value.high)
	lowLessEqual := algebra.not(algebra.atom(offset, OpJumpGreater, value.low))
	return algebra.or(highLess, algebra.and(highEqual, lowLessEqual))
}

func (algebra *boolAlgebra) atom(offset uint32, op uint16, immediate immediateSpec) target {
	return algebra.builder.node(
		offset,
		op,
		immediate,
		terminalTarget(SeccompRetAllow),
		terminalTarget(SeccompRetKillProcess),
	)
}

func (algebra *boolAlgebra) and(left, right target) target {
	return algebra.applyBinary("AND", left, right)
}

func (algebra *boolAlgebra) or(left, right target) target {
	return algebra.applyBinary("OR", left, right)
}

func (algebra *boolAlgebra) applyBinary(operation string, left, right target) target {
	if left.key() == right.key() {
		return left
	}
	if left.isTerm && right.isTerm {
		leftValue := left.terminal == SeccompRetAllow
		rightValue := right.terminal == SeccompRetAllow
		if (operation == "AND" && leftValue && rightValue) ||
			(operation == "OR" && (leftValue || rightValue)) {
			return terminalTarget(SeccompRetAllow)
		}
		return terminalTarget(SeccompRetKillProcess)
	}
	if operation == "AND" {
		if isBoolTerminal(left, false) || isBoolTerminal(right, false) {
			return terminalTarget(SeccompRetKillProcess)
		}
		if isBoolTerminal(left, true) {
			return right
		}
		if isBoolTerminal(right, true) {
			return left
		}
	} else {
		if isBoolTerminal(left, true) || isBoolTerminal(right, true) {
			return terminalTarget(SeccompRetAllow)
		}
		if isBoolTerminal(left, false) {
			return right
		}
		if isBoolTerminal(right, false) {
			return left
		}
	}
	leftKey, rightKey := left.key(), right.key()
	if rightKey < leftKey {
		left, right = right, left
		leftKey, rightKey = rightKey, leftKey
	}
	memoKey := operation + ":" + leftKey + ":" + rightKey
	if result, ok := algebra.apply[memoKey]; ok {
		return result
	}
	variable := left.node
	if right.node != nil && semanticVariableLess(right.node, variable) {
		variable = right.node
	}
	variableKey := semanticVariableKey(variable)
	leftTrue, leftFalse := boolCofactors(left, variableKey)
	rightTrue, rightFalse := boolCofactors(right, variableKey)
	result := algebra.builder.node(
		variable.offset,
		variable.op,
		variable.immediate,
		algebra.applyBinary(operation, leftTrue, rightTrue),
		algebra.applyBinary(operation, leftFalse, rightFalse),
	)
	algebra.apply[memoKey] = result
	return result
}

func (algebra *boolAlgebra) not(value target) target {
	if value.isTerm {
		if value.terminal == SeccompRetAllow {
			return terminalTarget(SeccompRetKillProcess)
		}
		return terminalTarget(SeccompRetAllow)
	}
	if result, ok := algebra.negate[value.key()]; ok {
		return result
	}
	result := algebra.builder.node(
		value.node.offset,
		value.node.op,
		value.node.immediate,
		algebra.not(value.node.whenTrue),
		algebra.not(value.node.whenFalse),
	)
	algebra.negate[value.key()] = result
	return result
}

func (algebra *boolAlgebra) withAction(value target, action uint32) target {
	if value.isTerm {
		if value.terminal == SeccompRetAllow {
			return terminalTarget(action)
		}
		return terminalTarget(SeccompRetKillProcess)
	}
	key := fmt.Sprintf("%08x:%s", action, value.key())
	if result, ok := algebra.action[key]; ok {
		return result
	}
	result := algebra.builder.node(
		value.node.offset,
		value.node.op,
		value.node.immediate,
		algebra.withAction(value.node.whenTrue, action),
		algebra.withAction(value.node.whenFalse, action),
	)
	algebra.action[key] = result
	return result
}

func isBoolTerminal(value target, truth bool) bool {
	if !value.isTerm {
		return false
	}
	if truth {
		return value.terminal == SeccompRetAllow
	}
	return value.terminal == SeccompRetKillProcess
}

func boolCofactors(value target, variableKey string) (target, target) {
	if !value.isTerm && semanticVariableKey(value.node) == variableKey {
		return value.node.whenTrue, value.node.whenFalse
	}
	return value, value
}

func semanticVariableLess(left, right *semanticNode) bool {
	if right == nil {
		return true
	}
	return semanticVariableKey(left) < semanticVariableKey(right)
}

func semanticVariableKey(node *semanticNode) string {
	return fmt.Sprintf("%03d:%04x:%s", semanticWordRank(node.offset), node.op, node.immediate.key())
}

func semanticWordRank(offset uint32) uint32 {
	switch offset {
	case 4:
		return 0
	case 0:
		return 1
	case 12:
		return 2
	case 8:
		return 3
	}
	if offset >= 16 && offset <= 60 {
		argument := (offset - 16) / 8
		if (offset-16)%8 == 4 {
			return 4 + argument*2
		}
		return 5 + argument*2
	}
	return 1000 + offset
}

func scalarWords(template *Template, scalar Scalar) scalarWordPair {
	if scalar.Kind == "LITERAL" {
		value, _ := parseHex64(scalar.Value)
		return scalarWordPair{
			low:  immediateSpec{Literal: uint32(value)},
			high: immediateSpec{Literal: uint32(value >> 32)},
		}
	}
	sourceIndex := sourceIndex(template.Sources, scalar.SourceID)
	field := template.Sources[sourceIndex].Fields[scalar.FieldOrdinal]
	if field.Width == 32 {
		return scalarWordPair{
			low: immediateSpec{
				Dynamic: true, SourceOrdinal: uint16(sourceIndex),
				RowOrdinal: scalar.RowOrdinal, FieldOrdinal: scalar.FieldOrdinal,
				Part: 2, Width: 4,
			},
			high: immediateSpec{Literal: 0},
		}
	}
	return scalarWordPair{
		low: immediateSpec{
			Dynamic: true, SourceOrdinal: uint16(sourceIndex),
			RowOrdinal: scalar.RowOrdinal, FieldOrdinal: scalar.FieldOrdinal,
			Part: 0, Width: 4,
		},
		high: immediateSpec{
			Dynamic: true, SourceOrdinal: uint16(sourceIndex),
			RowOrdinal: scalar.RowOrdinal, FieldOrdinal: scalar.FieldOrdinal,
			Part: 1, Width: 4,
		},
	}
}

func matchEqual64(
	builder *dagBuilder,
	offset uint32,
	value scalarWordPair,
	success, failure target,
) target {
	low := builder.node(offset, OpJumpEqual, value.low, success, failure)
	return builder.node(offset+4, OpJumpEqual, value.high, low, failure)
}

func matchGreaterEqual64(
	builder *dagBuilder,
	offset uint32,
	value scalarWordPair,
	success, failure target,
) target {
	low := builder.node(offset, OpJumpGreaterEqual, value.low, success, failure)
	equalHigh := builder.node(offset+4, OpJumpEqual, value.high, low, failure)
	return builder.node(offset+4, OpJumpGreater, value.high, success, equalHigh)
}

func matchLessEqual64(
	builder *dagBuilder,
	offset uint32,
	value scalarWordPair,
	success, failure target,
) target {
	lowGreater := builder.node(offset, OpJumpGreater, value.low, failure, success)
	equalHigh := builder.node(offset+4, OpJumpEqual, value.high, lowGreater, success)
	return builder.node(offset+4, OpJumpGreater, value.high, failure, equalHigh)
}

func matchSet64(
	builder *dagBuilder,
	offset uint32,
	values []Scalar,
	template *Template,
	success target,
	failure target,
) target {
	if len(values) == 0 {
		return failure
	}
	middle := (len(values) - 1) / 2
	value := scalarWords(template, values[middle])
	left := matchSet64(builder, offset, values[:middle], template, success, failure)
	right := matchSet64(builder, offset, values[middle+1:], template, success, failure)
	lowGreater := builder.node(offset, OpJumpGreater, value.low, right, left)
	lowEqual := builder.node(offset, OpJumpEqual, value.low, success, lowGreater)
	highGreater := builder.node(offset+4, OpJumpGreater, value.high, right, left)
	return builder.node(offset+4, OpJumpEqual, value.high, lowEqual, highGreater)
}

func topologicalNodes(root target) ([]*semanticNode, error) {
	if root.isTerm {
		return nil, nil
	}
	reachable := make(map[uint32]*semanticNode)
	stack := []*semanticNode{root.node}
	for len(stack) > 0 {
		node := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if _, seen := reachable[node.id]; seen {
			continue
		}
		reachable[node.id] = node
		for _, child := range []target{node.whenTrue, node.whenFalse} {
			if !child.isTerm {
				stack = append(stack, child.node)
			}
		}
	}
	digestTuples := make(map[[32]byte]string, len(reachable))
	for _, node := range reachable {
		if prior, exists := digestTuples[node.digest]; exists && prior != node.tupleKey {
			return nil, errors.New("unequal semantic node tuples have the same SHA-256")
		}
		digestTuples[node.digest] = node.tupleKey
	}
	indegree := make(map[uint32]int, len(reachable))
	for _, node := range reachable {
		for _, child := range []target{node.whenTrue, node.whenFalse} {
			if !child.isTerm && child.node.id != node.id {
				indegree[child.node.id]++
			}
		}
	}
	ready := make([]*semanticNode, 0)
	for id, node := range reachable {
		if indegree[id] == 0 {
			ready = append(ready, node)
		}
	}
	ordered := make([]*semanticNode, 0, len(reachable))
	for len(ready) > 0 {
		sort.Slice(ready, func(i, j int) bool {
			comparison := bytes.Compare(ready[i].digest[:], ready[j].digest[:])
			if comparison != 0 {
				return comparison < 0
			}
			return ready[i].tupleKey < ready[j].tupleKey
		})
		node := ready[0]
		ready = ready[1:]
		ordered = append(ordered, node)
		for _, child := range []target{node.whenTrue, node.whenFalse} {
			if child.isTerm {
				continue
			}
			indegree[child.node.id]--
			if indegree[child.node.id] == 0 {
				ready = append(ready, child.node)
			}
		}
	}
	if len(ordered) != len(reachable) {
		return nil, errors.New("semantic DAG contains a cycle")
	}
	if len(ordered) == 0 || ordered[0] != root.node {
		return nil, errors.New("semantic DAG root is not first")
	}
	return ordered, nil
}

func emitInstructions(
	nodes []*semanticNode,
	terminalActions []uint32,
) ([]Instruction, []Relocation, error) {
	positions := make(map[uint32]uint32, len(nodes))
	for index, node := range nodes {
		positions[node.id] = uint32(index * 4)
	}
	terminalPositions := make(map[uint32]uint32, len(terminalActions))
	terminalStart := uint32(len(nodes) * 4)
	for index, action := range terminalActions {
		terminalPositions[action] = terminalStart + uint32(index)
	}
	instructions := make([]Instruction, 0, len(nodes)*4+len(terminalActions))
	relocations := make([]Relocation, 0)
	for _, node := range nodes {
		pc := uint32(len(instructions))
		immediate := node.immediate.Literal
		if node.immediate.Dynamic {
			instructionIndex := pc + 1
			immediate = 0xd3adb33f ^ instructionIndex
			relocations = append(relocations, Relocation{
				InstructionIndex:    instructionIndex,
				SourceOrdinal:       node.immediate.SourceOrdinal,
				RowOrdinal:          node.immediate.RowOrdinal,
				FieldOrdinal:        node.immediate.FieldOrdinal,
				Part:                node.immediate.Part,
				Width:               node.immediate.Width,
				ExpectedPlaceholder: immediate,
			})
		}
		truePC, err := targetPosition(node.whenTrue, positions, terminalPositions)
		if err != nil {
			return nil, nil, err
		}
		falsePC, err := targetPosition(node.whenFalse, positions, terminalPositions)
		if err != nil {
			return nil, nil, err
		}
		if truePC <= pc+2 || falsePC <= pc+3 {
			return nil, nil, errors.New("semantic DAG emitted a non-forward target")
		}
		instructions = append(instructions,
			Instruction{Code: OpLoadAbsoluteWord, K: node.offset},
			Instruction{Code: node.op, JT: 0, JF: 1, K: immediate},
			Instruction{Code: OpJumpAlways, K: truePC - (pc + 3)},
			Instruction{Code: OpJumpAlways, K: falsePC - (pc + 4)},
		)
	}
	for _, action := range terminalActions {
		instructions = append(instructions, Instruction{Code: OpReturn, K: action})
	}
	return instructions, relocations, nil
}

func targetPosition(value target, positions, terminals map[uint32]uint32) (uint32, error) {
	if value.isTerm {
		position, ok := terminals[value.terminal]
		if !ok {
			return 0, fmt.Errorf("semantic DAG targets undeclared terminal %08x", value.terminal)
		}
		return position, nil
	}
	position, ok := positions[value.node.id]
	if !ok {
		return 0, errors.New("semantic DAG target is absent")
	}
	return position, nil
}

func semanticIRDigest(
	name string,
	program Program,
	root target,
	nodes []*semanticNode,
) ([32]byte, error) {
	rootDigest := root.digest()
	projection := struct {
		Schema  string          `json:"schema"`
		Program string          `json:"program"`
		Variant uint8           `json:"variant"`
		Kind    string          `json:"kind"`
		Profile string          `json:"profile"`
		Members []ProgramMember `json:"members"`
		Root    string          `json:"root_sha256"`
		Nodes   []struct {
			Offset uint32 `json:"offset"`
			Op     uint16 `json:"op"`
			K      string `json:"k"`
			True   string `json:"true"`
			False  string `json:"false"`
		} `json:"nodes"`
	}{
		Schema: "tetra.seccomp.semantic-ir.v2", Program: name,
		Variant: program.Variant, Kind: program.Kind, Profile: program.Profile,
		Members: append([]ProgramMember(nil), program.Members...),
		Root:    hex.EncodeToString(rootDigest[:]),
	}
	projection.Nodes = make([]struct {
		Offset uint32 `json:"offset"`
		Op     uint16 `json:"op"`
		K      string `json:"k"`
		True   string `json:"true"`
		False  string `json:"false"`
	}, 0, len(nodes))
	for _, node := range nodes {
		projection.Nodes = append(projection.Nodes, struct {
			Offset uint32 `json:"offset"`
			Op     uint16 `json:"op"`
			K      string `json:"k"`
			True   string `json:"true"`
			False  string `json:"false"`
		}{node.offset, node.op, node.immediate.key(), node.whenTrue.key(), node.whenFalse.key()})
	}
	encoded, err := MarshalCanonical(projection)
	if err != nil {
		return [32]byte{}, err
	}
	return sha256.Sum256(encoded), nil
}

func bundleProjection(bundle *Bundle) [32]byte {
	var preimage bytes.Buffer
	preimage.WriteString("tetra.seccomp.compiler-projection.v2\x00")
	preimage.Write(bundle.SchemaSHA256[:])
	preimage.Write(bundle.TemplateSHA256[:])
	preimage.Write(bundle.LinuxUAPISHA256[:])
	var count [4]byte
	binary.BigEndian.PutUint32(count[:], uint32(len(bundle.Programs)))
	preimage.Write(count[:])
	for _, program := range bundle.Programs {
		preimage.WriteByte(program.Variant)
		kind, _, _ := stageKind(program.Kind)
		preimage.WriteByte(kind)
		preimage.WriteByte(program.TerminalCount)
		preimage.WriteByte(0)
		preimage.Write(program.SemanticIRSHA256[:])
		preimage.Write(program.ObjectSHA256[:])
	}
	return sha256.Sum256(preimage.Bytes())
}

func validatePathCap(programs []ProgramArtifact) error {
	counts := make(map[string]uint32, len(programs))
	for _, artifact := range programs {
		object, err := ParseProgramObject(artifact.Object)
		if err != nil {
			return err
		}
		counts[artifact.Name] = object.Header.InstructionCount
	}
	for variant := uint8(1); variant <= 7; variant++ {
		b0 := counts[ProgramName(variant, "B0")]
		c1 := counts[ProgramName(variant, "C1")]
		w2 := counts[ProgramName(variant, "W2")]
		r2 := counts[ProgramName(variant, "R2")]
		child := w2
		if r2 > child {
			child = r2
		}
		if uint64(b0)+uint64(c1)+uint64(child)+8 > 32_768 {
			return fmt.Errorf("C%d stacked instruction path exceeds 32768", variant)
		}
	}
	if uint64(
		counts["H0"],
	)+uint64(
		counts["H1"],
	)+uint64(
		counts["H2"],
	)+uint64(
		counts["H3"],
	)+12 > 32_768 {
		return errors.New("Host stacked instruction path exceeds 32768")
	}
	return nil
}

func containsVariant(variants []uint8, variant uint8) bool {
	index := sort.Search(len(variants), func(index int) bool { return variants[index] >= variant })
	return index < len(variants) && variants[index] == variant
}

func callsiteIndex(callsites []Callsite, id string) int {
	for index, callsite := range callsites {
		if callsite.ID == id {
			return index
		}
	}
	panic("validated callsite disappeared")
}

func sourceIndex(sources []Source, id string) int {
	for index, source := range sources {
		if source.ID == id {
			return index
		}
	}
	panic("validated source disappeared")
}
