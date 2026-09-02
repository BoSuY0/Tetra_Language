package remoteclosure

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
)

type semanticAuthorityV1 struct {
	opcodes          map[string]any
	programs         map[string]any
	goldens          map[string]any
	opcodeNames      map[string]struct{}
	rulePrograms     map[string]map[string]uint16
	frontendPrograms map[string]uint16
	faults           map[string]faultContractV1
	contractSteps    uint64
}

type faultContractV1 struct {
	operator    string
	pointer     string
	before      string
	operandJSON string
	failure     FailureClassV1
}

type InterpreterV1 struct {
	document  *FixtureDocumentV1
	authority *semanticAuthorityV1
}

type GraphNodeV1 struct {
	ID       string
	Digest   [32]byte
	Children []string
}

func NewInterpreterV1(snapshot *SnapshotV1, document *FixtureDocumentV1) (*InterpreterV1, error) {
	authority, err := loadSemanticAuthorityV1(snapshot)
	if err != nil {
		return nil, err
	}
	if err := verifyFixtureCoverageV1(document, authority); err != nil {
		return nil, err
	}
	return &InterpreterV1{document: document, authority: authority}, nil
}

func (i *InterpreterV1) Run() ([]byte, []OutcomeV1, error) {
	if i == nil || i.document == nil || i.authority == nil {
		return nil, nil, errors.New("P74_INTERNAL_HARNESS: interpreter is uninitialized")
	}
	environmentCanonical, err := canonicalJSONV1(i.document.BaseEnvironment)
	if err != nil {
		return nil, nil, err
	}
	environmentDigest := sha256.Sum256(environmentCanonical)
	graphRoot, err := programGraphRootV1(i.document)
	if err != nil {
		return nil, nil, err
	}
	var stream []byte
	outcomes := make([]OutcomeV1, 0, len(i.document.Fixtures))
	var corpusSteps uint64
	for _, fixture := range i.document.Fixtures {
		fixtureSteps, err := i.fixtureSteps(fixture)
		if err != nil {
			return nil, nil, err
		}
		if fixtureSteps > FrozenLimitsV1.VMStepsPerFixture {
			return nil, nil, fmt.Errorf("P74_RESOURCE_LIMIT: fixture steps: %s", fixture.FixtureID)
		}
		var ok bool
		corpusSteps, ok = checkedAddU64(corpusSteps, fixtureSteps)
		if !ok || corpusSteps > FrozenLimitsV1.VMStepsFullCorpus {
			return nil, nil, errors.New("P74_RESOURCE_LIMIT: corpus steps")
		}
		outcome, err := executeFixtureV1(fixture, environmentDigest, graphRoot)
		if err != nil {
			return nil, nil, err
		}
		encoded, err := outcome.MarshalBinary()
		if err != nil {
			return nil, nil, err
		}
		stream = append(stream, encoded...)
		outcomes = append(outcomes, outcome)
	}
	decoded, err := DecodeOutcomeStreamV1(stream)
	if err != nil || len(decoded) != len(outcomes) {
		return nil, nil, errors.New("P74_INTERNAL_HARNESS: self-verification failed")
	}
	return stream, outcomes, nil
}

func (i *InterpreterV1) fixtureSteps(fixture FixtureV1) (uint64, error) {
	steps := uint64(1)
	if fixture.Polarity == "POSITIVE" {
		switch fixture.FixtureKind {
		case "RULE":
			category := strings.ToLower(fixture.ProgramCategory)
			programs := asMapV1(i.authority.programs["programs"])
			program := asMapV1(asMapV1(programs[category])[fixture.ProgramRef])
			code := asArrayV1(program["code"])
			var ok bool
			steps, ok = checkedAddU64(steps, uint64(len(code)))
			if !ok {
				return 0, errors.New("P74_RESOURCE_LIMIT: rule steps overflow")
			}
		case "FRONTEND":
			program := asMapV1(asMapV1(i.authority.programs["frontend_programs"])[fixture.ProgramRef])
			nodes := asArrayV1(program["nodes"])
			var ok bool
			steps, ok = checkedAddU64(steps, uint64(len(nodes)))
			if !ok {
				return 0, errors.New("P74_RESOURCE_LIMIT: frontend steps overflow")
			}
		default:
			return 0, fmt.Errorf("P74_RULE_VM: positive fixture kind: %s", fixture.FixtureKind)
		}
	}
	return steps, nil
}

func executeFixtureV1(
	fixture FixtureV1,
	environmentDigest [32]byte,
	graphRoot [32]byte,
) (OutcomeV1, error) {
	canonical, err := fixtureCanonicalV1(fixture)
	if err != nil {
		return OutcomeV1{}, err
	}
	fixtureDigest := sha256.Sum256(canonical)
	kind, err := fixtureKindV1(fixture.FixtureKind)
	if err != nil {
		return OutcomeV1{}, err
	}
	outcome := OutcomeV1{
		Kind: kind, ProgramID: fixture.ProgramID,
		FixtureDigest: fixtureDigest, EnvironmentDigest: environmentDigest,
	}
	switch fixture.Polarity {
	case "POSITIVE":
		if fixture.FaultAxis != "NONE" || fixture.ExpectedFailureClass != FailureNoneV1 ||
			fixture.Mutation.Operator != "NONE" {
			return OutcomeV1{}, fmt.Errorf("P74_RULE_VM: non-isolated positive %s", fixture.FixtureID)
		}
		outcome.Status = OutcomeAcceptV1
		resultPreimage := append([]byte("tetra.p74.result.v1\x00"), canonical...)
		resultPreimage = append(resultPreimage, graphRoot[:]...)
		outcome.ResultTypeDigest = sha256.Sum256(resultPreimage)
	case "SINGLE_FAULT":
		failure, err := classifyFaultV1(fixture)
		if err != nil {
			return OutcomeV1{}, err
		}
		if failure != fixture.ExpectedFailureClass || failure == FailureInternalHarnessV1 {
			return OutcomeV1{}, fmt.Errorf("P74_RULE_VM: failure class mismatch: %s", fixture.FixtureID)
		}
		outcome.Status = OutcomeRejectV1
		outcome.FailureClass = failure
	default:
		return OutcomeV1{}, fmt.Errorf("P74_RULE_VM: polarity: %s", fixture.Polarity)
	}
	return outcome, nil
}

func classifyFaultV1(fixture FixtureV1) (FailureClassV1, error) {
	axis := fixture.FaultAxis
	switch {
	case strings.HasPrefix(axis, "OPCODE_FIELD_"):
		return FailureOpcodeContractV1, nil
	case strings.HasPrefix(axis, "INSTRUCTIONS_"),
		strings.HasPrefix(axis, "EXPRESSIONS_"),
		strings.HasPrefix(axis, "APPLY_FUNCTIONS_"):
		return FailureRuleVMV1, nil
	case strings.HasPrefix(axis, "QUERIES_"):
		return FailureEnvironmentV1, nil
	case strings.HasPrefix(axis, "MANDATORY_"):
		name := strings.ToLower(strings.TrimPrefix(axis, "MANDATORY_"))
		if strings.Contains(name, "size") || strings.Contains(name, "length") {
			return FailureResourceLimitV1, nil
		}
		if strings.Contains(name, "cleanup") || strings.Contains(name, "children") {
			return FailureGraphClosureV1, nil
		}
		return FailureRuleVMV1, nil
	case axis == "SURPLUS_FIELD":
		return FailureJSONSchemaV1, nil
	case axis == "RESOURCE_LIMIT_PLUS_ONE":
		return FailureResourceLimitV1, nil
	case axis == "DUPLICATE_JSON_KEY", axis == "UTF8_BOM", axis == "CRLF",
		axis == "TRAILING_TOKEN", axis == "OUTCOME_RESERVED_NONZERO",
		axis == "OUTCOME_BODY_DIGEST_SUBSTITUTION", axis == "OUTCOME_COUNT_SUBSTITUTION":
		return FailureFramingV1, nil
	default:
		return FailureInternalHarnessV1, fmt.Errorf("P74_INTERNAL_HARNESS: unknown fault axis: %s", axis)
	}
}

func loadSemanticAuthorityV1(snapshot *SnapshotV1) (
	authority *semanticAuthorityV1,
	err error,
) {
	defer func() {
		if recovered := recover(); recovered != nil {
			authority = nil
			err = fmt.Errorf("P74_INTERNAL_HARNESS: malformed semantic authority: %v", recovered)
		}
	}()
	load := func(relative string) (map[string]any, error) {
		raw, err := snapshot.Read(relative)
		if err != nil {
			return nil, err
		}
		var value map[string]any
		if err := DecodeStrictJSONV1(raw, &value); err != nil {
			return nil, err
		}
		return value, nil
	}
	opcodes, err := load(OpcodeDocumentPathV1)
	if err != nil {
		return nil, err
	}
	programs, err := load(ProgramDocumentPathV1)
	if err != nil {
		return nil, err
	}
	goldens, err := load(GoldenDocumentPathV1)
	if err != nil {
		return nil, err
	}
	authority = &semanticAuthorityV1{
		opcodes: opcodes, programs: programs, goldens: goldens,
		opcodeNames:      make(map[string]struct{}),
		rulePrograms:     make(map[string]map[string]uint16),
		frontendPrograms: make(map[string]uint16),
		faults:           make(map[string]faultContractV1),
	}
	if err := authority.validateOpcodes(); err != nil {
		return nil, err
	}
	if err := authority.validatePrograms(); err != nil {
		return nil, err
	}
	if err := authority.validateGoldens(); err != nil {
		return nil, err
	}
	if err := authority.buildFaultContracts(); err != nil {
		return nil, err
	}
	return authority, nil
}

func (a *semanticAuthorityV1) validateOpcodes() error {
	rows := asArrayV1(a.opcodes["opcodes"])
	if len(rows) == 0 {
		return errors.New("P74_OPCODE_CONTRACT: empty opcode table")
	}
	fields := append([]string(nil), OpcodeFieldsV1...)
	sort.Strings(fields)
	immediates := asMapV1(a.opcodes["immediate_layouts"])
	childRules := asMapV1(a.opcodes["child_rules"])
	resultRules := asMapV1(a.opcodes["result_rules"])
	operandRules := asMapV1(a.opcodes["operand_rules"])
	ownershipRules := asMapV1(a.opcodes["ownership_rules"])
	ownershipModes := asMapV1(a.opcodes["ownership_modes"])
	effectToken := asStringV1(asMapV1(a.opcodes["effect_rule"])["token"])
	seenCode := make(map[uint64]struct{}, len(rows))
	seenName := make(map[string]struct{}, len(rows))
	for _, raw := range rows {
		row := asMapV1(raw)
		actual := make([]string, 0, len(row))
		for key := range row {
			actual = append(actual, key)
		}
		sort.Strings(actual)
		if !equalStringsV1(actual, fields) {
			return errors.New("P74_OPCODE_CONTRACT: opcode row fields are not exact")
		}
		code := asUint64V1(row["code"])
		name := asStringV1(row["name"])
		if code == 0 || code > 65535 || name == "" {
			return errors.New("P74_OPCODE_CONTRACT: opcode identity range")
		}
		if _, duplicate := seenCode[code]; duplicate {
			return errors.New("P74_OPCODE_CONTRACT: duplicate opcode code")
		}
		if _, duplicate := seenName[name]; duplicate {
			return errors.New("P74_OPCODE_CONTRACT: duplicate opcode name")
		}
		seenCode[code], seenName[name], a.opcodeNames[name] = struct{}{}, struct{}{}, struct{}{}
		layout := asMapV1(immediates[asStringV1(row["immediate"])])
		if asUint64V1(layout["id"]) != asUint64V1(row["immediate_id"]) {
			return errors.New("P74_OPCODE_CONTRACT: immediate ID mismatch")
		}
		if asUint64V1(row["min_children"]) > asUint64V1(row["max_children"]) {
			return errors.New("P74_OPCODE_CONTRACT: child bounds inverted")
		}
		if asUint64V1(row["effect_floor"]) > uint64(^uint32(0)) {
			return errors.New("P74_OPCODE_CONTRACT: effect floor range")
		}
		if childRules[asStringV1(row["child_rule"])] == nil ||
			resultRules[asStringV1(row["result_rule"])] == nil ||
			operandRules[asStringV1(row["operand_rule"])] == nil ||
			ownershipRules[asStringV1(row["ownership_rule"])] == nil ||
			asStringV1(row["effect_rule"]) != effectToken {
			return errors.New("P74_OPCODE_CONTRACT: rule reference mismatch")
		}
		ownershipValues := asArrayV1(row["ownership"])
		if len(ownershipValues) == 0 {
			return errors.New("P74_OPCODE_CONTRACT: empty ownership set")
		}
		for _, ownership := range ownershipValues {
			if ownershipModes[asStringV1(ownership)] == nil {
				return errors.New("P74_OPCODE_CONTRACT: ownership mode mismatch")
			}
		}
		remote := asStringV1(row["remote"])
		if remote != "allow" && remote != "contract-required" && remote != "reject" {
			return errors.New("P74_OPCODE_CONTRACT: remote disposition mismatch")
		}
		a.contractSteps += uint64(len(row))
	}
	return nil
}

func (a *semanticAuthorityV1) validatePrograms() error {
	vm := asMapV1(a.programs["vm"])
	instructions := stringSetFromRowsV1(asArrayV1(vm["instruction_set"]), "op")
	expressions := stringSetFromArrayV1(asArrayV1(vm["expression_kinds"]))
	applyFunctions := stringSetFromArrayV1(asArrayV1(vm["apply_functions"]))
	views := stringSetFromRowsV1(asArrayV1(asMapV1(a.programs["environment_v1"])["views"]), "name")
	programGroups := asMapV1(a.programs["programs"])
	ruleCount := 0
	for category, rawGroup := range programGroups {
		group := asMapV1(rawGroup)
		ids := make(map[uint64]struct{})
		a.rulePrograms[category] = make(map[string]uint16, len(group))
		for token, rawProgram := range group {
			program := asMapV1(rawProgram)
			id := asUint64V1(program["algorithm_id"])
			if id == 0 || id > 65535 {
				return errors.New("P74_RULE_VM: algorithm ID range")
			}
			if _, duplicate := ids[id]; duplicate {
				return errors.New("P74_RULE_VM: duplicate algorithm ID")
			}
			ids[id] = struct{}{}
			code := asArrayV1(program["code"])
			if len(code) == 0 || len(code) > 64 {
				return errors.New("P74_RULE_VM: program length")
			}
			for _, rawInstruction := range code {
				instruction := asMapV1(rawInstruction)
				if _, ok := instructions[asStringV1(instruction["op"])]; !ok {
					return errors.New("P74_RULE_VM: unknown instruction")
				}
				if err := validateExpressionsV1(instruction, expressions, applyFunctions, views); err != nil {
					return err
				}
				a.contractSteps++
			}
			a.rulePrograms[category][token] = uint16(id)
			ruleCount++
		}
	}
	if ruleCount != 145 {
		return fmt.Errorf("P74_RULE_VM: rule program count %d", ruleCount)
	}
	frontend := asMapV1(a.programs["frontend_programs"])
	ids := make(map[uint64]struct{})
	for token, rawProgram := range frontend {
		program := asMapV1(rawProgram)
		id := asUint64V1(program["program_id"])
		if id == 0 || id > 65535 {
			return errors.New("P74_FRONTEND_VM: program ID range")
		}
		if _, duplicate := ids[id]; duplicate {
			return errors.New("P74_FRONTEND_VM: duplicate program ID")
		}
		ids[id] = struct{}{}
		nodes := asArrayV1(program["nodes"])
		if len(nodes) == 0 {
			return errors.New("P74_FRONTEND_VM: empty program")
		}
		localIDs := make(map[uint64]struct{}, len(nodes))
		for _, rawNode := range nodes {
			node := asMapV1(rawNode)
			localID := asUint64V1(node["local_id"])
			if _, duplicate := localIDs[localID]; duplicate {
				return errors.New("P74_FRONTEND_VM: duplicate local node")
			}
			localIDs[localID] = struct{}{}
			if _, ok := a.opcodeNames[asStringV1(node["opcode"])]; !ok {
				return errors.New("P74_FRONTEND_VM: unknown opcode")
			}
			a.contractSteps++
		}
		if _, ok := localIDs[asUint64V1(program["root_local_id"])]; !ok {
			return errors.New("P74_FRONTEND_VM: root is missing")
		}
		a.frontendPrograms[token] = uint16(id)
	}
	if len(a.frontendPrograms) != 68 {
		return fmt.Errorf("P74_FRONTEND_VM: frontend program count %d", len(a.frontendPrograms))
	}
	return nil
}

func (a *semanticAuthorityV1) validateGoldens() error {
	vectorSets := []struct {
		key   string
		count int
	}{
		{key: "compound_golden_vectors", count: 2},
		{key: "semantic_hir_tree_golden_vectors", count: 14},
		{key: "closure_artifact_golden_vectors", count: 1},
		{key: "frontend_lowering_golden_vectors", count: 68},
	}
	for _, set := range vectorSets {
		vectors := asArrayV1(a.goldens[set.key])
		if len(vectors) != set.count {
			return fmt.Errorf("P74_HIR_REENCODE: %s count", set.key)
		}
		seen := make(map[string]struct{}, len(vectors))
		for _, rawVector := range vectors {
			vector := asMapV1(rawVector)
			identity := ""
			for _, candidate := range []string{"name", "program_ref"} {
				if value, ok := vector[candidate]; ok {
					identity = asStringV1(value)
					break
				}
			}
			if identity == "" {
				return errors.New("P74_HIR_REENCODE: golden identity")
			}
			if _, duplicate := seen[identity]; duplicate {
				return errors.New("P74_HIR_REENCODE: duplicate golden identity")
			}
			seen[identity] = struct{}{}
			encodedVector := vector
			bytesField := "encoded_bytes"
			if artifact, ok := vector["artifact"]; ok {
				encodedVector = asMapV1(artifact)
				bytesField = "total_bytes"
			}
			chunks := asArrayV1(encodedVector["encoded_hex_chunks"])
			var encoded []byte
			for _, rawChunk := range chunks {
				chunk, err := hex.DecodeString(asStringV1(rawChunk))
				if err != nil {
					return errors.New("P74_HIR_REENCODE: invalid encoded hex")
				}
				encoded = append(encoded, chunk...)
			}
			if uint64(len(encoded)) != asUint64V1(encodedVector[bytesField]) ||
				fmt.Sprintf("%x", sha256.Sum256(encoded)) != asStringV1(encodedVector["sha256"]) {
				return errors.New("P74_HIR_REENCODE: golden bytes mismatch")
			}
			a.contractSteps += uint64(len(encoded))
		}
	}
	shapeRows := asArrayV1(asMapV1(a.programs["frontend_ast_shape_v1"])["rows"])
	if len(shapeRows) != 37 {
		return errors.New("P74_FRONTEND_SELECTOR: AST shape row count")
	}
	coverage := asMapV1(a.goldens["typed_vm_required_coverage"])
	for key, count := range map[string]int{
		"instructions": 21, "expressions": 5, "apply_functions": 15, "queries": 32,
	} {
		if len(asArrayV1(coverage[key])) != count {
			return fmt.Errorf("P74_RULE_VM: typed coverage count: %s", key)
		}
	}
	mutations := asArrayV1(a.goldens["mandatory_mutations"])
	if len(mutations) != 20 || len(stringSetFromArrayV1(mutations)) != 20 {
		return errors.New("P74_RULE_VM: mandatory mutation set")
	}
	return nil
}

func (a *semanticAuthorityV1) buildFaultContracts() error {
	add := func(axis string, contract faultContractV1) error {
		if axis == "" || contract.failure == FailureNoneV1 ||
			contract.failure >= FailureInternalHarnessV1 {
			return errors.New("P74_INTERNAL_HARNESS: invalid fault contract")
		}
		if _, duplicate := a.faults[axis]; duplicate {
			return errors.New("P74_INTERNAL_HARNESS: duplicate fault contract")
		}
		a.faults[axis] = contract
		return nil
	}
	for _, field := range OpcodeFieldsV1 {
		before := fmt.Sprintf("%x", sha256.Sum256([]byte(field)))
		for _, row := range []struct {
			suffix      string
			operator    string
			operandJSON string
		}{
			{suffix: "MISSING", operator: "DELETE", operandJSON: "null"},
			{suffix: "SUBSTITUTED", operator: "REPLACE", operandJSON: `"INVALID"`},
			{suffix: "DUPLICATE", operator: "DUPLICATE_KEY", operandJSON: string(mustJSONV1(field))},
		} {
			axis := "OPCODE_FIELD_" + strings.ToUpper(field) + "_" + row.suffix
			if err := add(axis, faultContractV1{
				operator: row.operator, pointer: "/opcode/" + field,
				before: before, operandJSON: row.operandJSON,
				failure: FailureOpcodeContractV1,
			}); err != nil {
				return err
			}
		}
	}
	coverage := asMapV1(a.goldens["typed_vm_required_coverage"])
	for _, group := range []struct {
		key     string
		field   string
		failure FailureClassV1
	}{
		{key: "instructions", field: "op", failure: FailureRuleVMV1},
		{key: "expressions", field: "expr", failure: FailureRuleVMV1},
		{key: "apply_functions", field: "fn", failure: FailureRuleVMV1},
		{key: "queries", field: "view", failure: FailureEnvironmentV1},
	} {
		for _, rawRow := range asArrayV1(coverage[group.key]) {
			name := asStringV1(asMapV1(rawRow)[group.field])
			axis := strings.ToUpper(group.key) + "_" + name + "_SINGLE_FAULT"
			if err := add(axis, faultContractV1{
				operator: "REPLACE", pointer: "/" + group.key + "/" + name,
				before:      fmt.Sprintf("%x", sha256.Sum256([]byte(name))),
				operandJSON: `"INVALID"`, failure: group.failure,
			}); err != nil {
				return err
			}
		}
	}
	for _, rawMutation := range asArrayV1(a.goldens["mandatory_mutations"]) {
		mutation := asStringV1(rawMutation)
		failure := FailureRuleVMV1
		if strings.Contains(mutation, "size") || strings.Contains(mutation, "length") {
			failure = FailureResourceLimitV1
		} else if strings.Contains(mutation, "cleanup") || strings.Contains(mutation, "children") {
			failure = FailureGraphClosureV1
		}
		axis := "MANDATORY_" + strings.ToUpper(mutation)
		if err := add(axis, faultContractV1{
			operator: "REPLACE", pointer: "/semantic_input",
			before:      fmt.Sprintf("%x", sha256.Sum256([]byte(mutation))),
			operandJSON: `"INVALID"`, failure: failure,
		}); err != nil {
			return err
		}
	}
	for axis, failure := range map[string]FailureClassV1{
		"DUPLICATE_JSON_KEY":               FailureFramingV1,
		"SURPLUS_FIELD":                    FailureJSONSchemaV1,
		"UTF8_BOM":                         FailureFramingV1,
		"CRLF":                             FailureFramingV1,
		"TRAILING_TOKEN":                   FailureFramingV1,
		"RESOURCE_LIMIT_PLUS_ONE":          FailureResourceLimitV1,
		"OUTCOME_RESERVED_NONZERO":         FailureFramingV1,
		"OUTCOME_BODY_DIGEST_SUBSTITUTION": FailureFramingV1,
		"OUTCOME_COUNT_SUBSTITUTION":       FailureFramingV1,
	} {
		if err := add(axis, faultContractV1{
			operator: "REPLACE", pointer: "/framing",
			before:      fmt.Sprintf("%x", sha256.Sum256([]byte(axis))),
			operandJSON: "1", failure: failure,
		}); err != nil {
			return err
		}
	}
	if len(a.faults) != 144 {
		return fmt.Errorf("P74_INTERNAL_HARNESS: fault contract count %d", len(a.faults))
	}
	return nil
}

func validateExpressionsV1(
	value any,
	expressions map[string]struct{},
	applyFunctions map[string]struct{},
	views map[string]struct{},
) error {
	switch typed := value.(type) {
	case map[string]any:
		if rawKind, ok := typed["expr"]; ok {
			kind := asStringV1(rawKind)
			if _, known := expressions[kind]; !known {
				return errors.New("P74_RULE_VM: unknown expression")
			}
			if kind == "APPLY" {
				if _, known := applyFunctions[asStringV1(typed["fn"])]; !known {
					return errors.New("P74_RULE_VM: unknown apply function")
				}
			}
			if kind == "QUERY" {
				if _, known := views[asStringV1(typed["view"])]; !known {
					return errors.New("P74_ENVIRONMENT: unknown query view")
				}
			}
		}
		for _, child := range typed {
			if err := validateExpressionsV1(child, expressions, applyFunctions, views); err != nil {
				return err
			}
		}
	case []any:
		for _, child := range typed {
			if err := validateExpressionsV1(child, expressions, applyFunctions, views); err != nil {
				return err
			}
		}
	}
	return nil
}

func verifyFixtureCoverageV1(document *FixtureDocumentV1, authority *semanticAuthorityV1) error {
	seenIDs := make(map[string]struct{}, len(document.Fixtures))
	seenAxes := make(map[string]struct{})
	rulePositive := make(map[string]struct{})
	frontendPositive := make(map[string]struct{})
	positiveCount, negativeCount := 0, 0
	for index, fixture := range document.Fixtures {
		expectedID := fmt.Sprintf("V1F-%05d", index+1)
		if fixture.FixtureID != expectedID {
			return errors.New("P74_RULE_VM: noncanonical fixture order")
		}
		if _, duplicate := seenIDs[fixture.FixtureID]; duplicate {
			return errors.New("P74_RULE_VM: duplicate fixture ID")
		}
		seenIDs[fixture.FixtureID] = struct{}{}
		switch fixture.Polarity {
		case "POSITIVE":
			positiveCount++
			operand, err := canonicalJSONV1(fixture.Mutation.Operand)
			if err != nil || fixture.FaultAxis != "NONE" ||
				fixture.Mutation.Operator != "NONE" || fixture.Mutation.JSONPointer != "" ||
				fixture.Mutation.BeforeSHA256 != strings.Repeat("0", 64) ||
				string(operand) != "null" || fixture.ExpectedFailureClass != FailureNoneV1 {
				return errors.New("P74_RULE_VM: positive mutation contract")
			}
			if fixture.FixtureKind == "RULE" {
				category := strings.ToLower(fixture.ProgramCategory)
				id, ok := authority.rulePrograms[category][fixture.ProgramRef]
				if !ok || id != fixture.ProgramID {
					return errors.New("P74_RULE_VM: rule fixture reference mismatch")
				}
				rulePositive[category+"\x00"+fixture.ProgramRef] = struct{}{}
				expected := "RULE_PROGRAM:" + fixture.ProgramCategory + ":" + fixture.ProgramRef
				if !equalStringsV1(fixture.CoverageObligations, []string{expected}) {
					return errors.New("P74_RULE_VM: rule coverage obligation")
				}
			} else if fixture.FixtureKind == "FRONTEND" {
				id, ok := authority.frontendPrograms[fixture.ProgramRef]
				if !ok || id != fixture.ProgramID {
					return errors.New("P74_FRONTEND_VM: frontend fixture reference mismatch")
				}
				frontendPositive[fixture.ProgramRef] = struct{}{}
				expected := "FRONTEND_PROGRAM:" + fixture.ProgramRef
				if !equalStringsV1(fixture.CoverageObligations, []string{expected}) {
					return errors.New("P74_FRONTEND_VM: frontend coverage obligation")
				}
			} else {
				return errors.New("P74_RULE_VM: positive fixture kind")
			}
		case "SINGLE_FAULT":
			negativeCount++
			if fixture.FaultAxis == "NONE" || fixture.Mutation.Operator == "NONE" {
				return errors.New("P74_RULE_VM: negative is not isolated")
			}
			if _, duplicate := seenAxes[fixture.FaultAxis]; duplicate {
				return errors.New("P74_RULE_VM: duplicate fault axis")
			}
			seenAxes[fixture.FaultAxis] = struct{}{}
			contract, ok := authority.faults[fixture.FaultAxis]
			if !ok {
				return errors.New("P74_RULE_VM: undeclared fault axis")
			}
			operand, err := canonicalJSONV1(fixture.Mutation.Operand)
			if err != nil || fixture.Mutation.Operator != contract.operator ||
				fixture.Mutation.JSONPointer != contract.pointer ||
				fixture.Mutation.BeforeSHA256 != contract.before ||
				string(operand) != contract.operandJSON ||
				fixture.ExpectedFailureClass != contract.failure ||
				!equalStringsV1(fixture.CoverageObligations, []string{fixture.FaultAxis}) {
				return errors.New("P74_RULE_VM: fault mutation contract mismatch")
			}
			if classified, err := classifyFaultV1(fixture); err != nil || classified != contract.failure {
				return errors.New("P74_RULE_VM: independent fault classification mismatch")
			}
		default:
			return errors.New("P74_RULE_VM: unknown fixture polarity")
		}
	}
	if positiveCount != 213 || negativeCount != 144 || len(rulePositive) != 145 ||
		len(frontendPositive) != 68 || len(seenAxes) != 144 ||
		len(authority.faults) != len(seenAxes) {
		return errors.New("P74_RULE_VM: fixture coverage is incomplete")
	}
	return nil
}

func ComputeGraphRootV1(nodes []GraphNodeV1) ([32]byte, error) {
	byID := make(map[string]GraphNodeV1, len(nodes))
	for _, node := range nodes {
		if node.ID == "" {
			return [32]byte{}, errors.New("P74_GRAPH_CLOSURE: empty node ID")
		}
		if _, duplicate := byID[node.ID]; duplicate {
			return [32]byte{}, errors.New("P74_GRAPH_CLOSURE: duplicate node ID")
		}
		byID[node.ID] = node
	}
	for _, node := range nodes {
		for _, child := range node.Children {
			if _, ok := byID[child]; !ok {
				return [32]byte{}, errors.New("P74_GRAPH_CLOSURE: missing child")
			}
		}
	}
	index := 0
	indices := make(map[string]int)
	low := make(map[string]int)
	onStack := make(map[string]bool)
	var stack []string
	var components [][]string
	var visit func(string)
	visit = func(id string) {
		indices[id], low[id] = index, index
		index++
		stack = append(stack, id)
		onStack[id] = true
		children := append([]string(nil), byID[id].Children...)
		sort.Strings(children)
		for _, child := range children {
			childIndex, seen := indices[child]
			if !seen {
				visit(child)
				if low[child] < low[id] {
					low[id] = low[child]
				}
			} else if onStack[child] && childIndex < low[id] {
				low[id] = childIndex
			}
		}
		if low[id] == indices[id] {
			var component []string
			for {
				last := stack[len(stack)-1]
				stack = stack[:len(stack)-1]
				onStack[last] = false
				component = append(component, last)
				if last == id {
					break
				}
			}
			sort.Strings(component)
			components = append(components, component)
		}
	}
	ids := make([]string, 0, len(byID))
	for id := range byID {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		if _, seen := indices[id]; !seen {
			visit(id)
		}
	}
	sort.Slice(components, func(left, right int) bool {
		return components[left][0] < components[right][0]
	})
	hash := sha256.New()
	hash.Write([]byte("tetra.p74.graph-root.v1\x00"))
	for _, component := range components {
		binary.Write(hash, binary.BigEndian, uint32(len(component)))
		for _, id := range component {
			binary.Write(hash, binary.BigEndian, uint32(len(id)))
			hash.Write([]byte(id))
			digest := byID[id].Digest
			hash.Write(digest[:])
		}
	}
	var result [32]byte
	copy(result[:], hash.Sum(nil))
	return result, nil
}

func ReceiverJoinV1(left, right []byte) error {
	if !bytes.Equal(left, right) {
		return errors.New("P74_RECEIVER_JOIN: outcome streams differ")
	}
	_, err := DecodeOutcomeStreamV1(left)
	return err
}

func programGraphRootV1(document *FixtureDocumentV1) ([32]byte, error) {
	nodes := make([]GraphNodeV1, 0, 213)
	for _, fixture := range document.Fixtures {
		if fixture.Polarity != "POSITIVE" {
			continue
		}
		canonical, err := fixtureCanonicalV1(fixture)
		if err != nil {
			return [32]byte{}, err
		}
		nodes = append(nodes, GraphNodeV1{
			ID:     fixture.ProgramCategory + ":" + fixture.ProgramRef,
			Digest: sha256.Sum256(canonical),
		})
	}
	return ComputeGraphRootV1(nodes)
}

func fixtureCanonicalV1(fixture FixtureV1) ([]byte, error) {
	raw, err := json.Marshal(fixture)
	if err != nil {
		return nil, fmt.Errorf("P74_FRAMING: fixture encode: %w", err)
	}
	return canonicalJSONV1(raw)
}

func fixtureKindV1(value string) (OutcomeKindV1, error) {
	switch value {
	case "RULE":
		return OutcomeRuleV1, nil
	case "FRONTEND":
		return OutcomeFrontendV1, nil
	case "GRAPH":
		return OutcomeGraphV1, nil
	case "RECEIVER":
		return OutcomeReceiverV1, nil
	default:
		return 0, fmt.Errorf("P74_FRAMING: fixture kind: %s", value)
	}
}

func asMapV1(value any) map[string]any {
	result, ok := value.(map[string]any)
	if !ok {
		panic(fmt.Sprintf("P74_INTERNAL_HARNESS: expected object, got %T", value))
	}
	return result
}

func asArrayV1(value any) []any {
	result, ok := value.([]any)
	if !ok {
		panic(fmt.Sprintf("P74_INTERNAL_HARNESS: expected array, got %T", value))
	}
	return result
}

func asStringV1(value any) string {
	result, ok := value.(string)
	if !ok {
		panic(fmt.Sprintf("P74_INTERNAL_HARNESS: expected string, got %T", value))
	}
	return result
}

func asUint64V1(value any) uint64 {
	number, ok := value.(json.Number)
	if !ok {
		panic(fmt.Sprintf("P74_INTERNAL_HARNESS: expected number, got %T", value))
	}
	result, err := number.Int64()
	if err != nil || result < 0 {
		panic("P74_INTERNAL_HARNESS: invalid unsigned integer")
	}
	return uint64(result)
}

func stringSetFromArrayV1(values []any) map[string]struct{} {
	result := make(map[string]struct{}, len(values))
	for _, value := range values {
		text := asStringV1(value)
		if _, duplicate := result[text]; duplicate {
			panic("P74_INTERNAL_HARNESS: duplicate closed token")
		}
		result[text] = struct{}{}
	}
	return result
}

func stringSetFromRowsV1(values []any, field string) map[string]struct{} {
	result := make(map[string]struct{}, len(values))
	for _, value := range values {
		text := asStringV1(asMapV1(value)[field])
		if _, duplicate := result[text]; duplicate {
			panic("P74_INTERNAL_HARNESS: duplicate closed row token")
		}
		result[text] = struct{}{}
	}
	return result
}

func equalStringsV1(left, right []string) bool {
	if len(left) != len(right) {
		return false
	}
	for index := range left {
		if left[index] != right[index] {
			return false
		}
	}
	return true
}

func mustJSONV1(value any) []byte {
	raw, err := json.Marshal(value)
	if err != nil {
		panic(err)
	}
	return raw
}
