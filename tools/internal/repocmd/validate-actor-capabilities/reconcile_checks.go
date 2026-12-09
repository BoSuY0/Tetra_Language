package command

import (
	"fmt"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

var (
	reconcileRowsText = regexp.MustCompile(
		`Generate actor-report-registry\.v1\.json as exactly ([a-z]+) frozen ordered rows:` +
			`(.*?)\s+Row ([0-9]+) is ([A-Z_]+) and ([A-Z_]+); every other row keeps its ` +
			`([a-z-]+) role\.`,
	)
	reconcileRowItem   = regexp.MustCompile(`([0-9]+):(reports/[A-Za-z0-9_./-]+\.json)`)
	reconcileCountText = regexp.MustCompile(
		`ACTOR-P00\.\.P([0-9]+), ([a-z]+) mandatory capabilities, ([a-z]+) final reports ` +
			`plus ([a-z]+) typed P15 intermediate reports`,
	)
	reconcileTerminalRuleText = regexp.MustCompile(
		`[Rr]ow ([0-9]+) is ([A-Za-z0-9_.-]+\.json) from (V1-[0-9]+[A-Z]*) with role ` +
			`([A-Z_]+) and class ([A-Z_]+)\. Validate matching actual 0x1f outcomes from ` +
			`((?:V1-[0-9]+[A-Z]*, )*V1-[0-9]+[A-Z]*,? and V1-[0-9]+[A-Z]*)[.;]`,
	)
	reconcileTaskIDText  = regexp.MustCompile(`V1-[0-9]+[A-Z]*`)
	reconcileNumberWords = map[string]int{
		"one": 1, "two": 2, "three": 3, "four": 4, "five": 5, "six": 6, "seven": 7,
		"eight": 8, "nine": 9, "ten": 10, "eleven": 11, "twelve": 12, "thirteen": 13,
		"fourteen": 14, "fifteen": 15, "sixteen": 16, "seventeen": 17,
		"eighteen": 18, "nineteen": 19, "twenty": 20,
	}
)

func (ctx *reconcileContext) run() {
	ctx.indexSources()
	if !ctx.deriveExpectation() {
		return
	}
	ctx.checkDigestBindings()
	ctx.checkTaskRegistry()
	ctx.checkPrograms()
	ctx.checkCapabilities()
	ctx.checkFinalReports()
	ctx.checkIntermediateReports()
	ctx.checkReportRegistry()
	ctx.checkReconciledContracts()
}

func (ctx *reconcileContext) indexSources() {
	ctx.graphByID = map[string]*reconcileGraphTask{}
	ctx.readers = map[string][]string{}
	for index := range ctx.graph.Tasks {
		task := &ctx.graph.Tasks[index]
		ctx.graphByID[task.ID] = task
		for _, file := range task.AuthoredTaskDetail.Files {
			locator := file
			if colon := strings.Index(file, ":"); colon >= 0 {
				locator = file[colon+1:]
			}
			ctx.readers[locator] = append(ctx.readers[locator], task.ID)
		}
	}
	ctx.regByID = map[string]*actorRegistryTask{}
	for index := range ctx.tasks.Tasks {
		task := &ctx.tasks.Tasks[index]
		if _, seen := ctx.regByID[task.ID]; !seen && task.ID != "" {
			ctx.regByID[task.ID] = task
		}
	}
	ctx.cmdOwner = map[string]string{}
	ctx.edges = map[string][]string{}
	for _, task := range ctx.taskIO.Tasks {
		for _, command := range task.Commands {
			ctx.cmdOwner[command.ID] = task.TaskID
		}
		for _, edge := range task.CommandOutputEdges {
			ctx.edges[edge.Locator] = append(ctx.edges[edge.Locator], edge.ProducerCommandID)
		}
	}
}

// deriveExpectation reads the frozen row list, the terminal rule and the
// reconciliation counts from the graph governance task text.
func (ctx *reconcileContext) deriveExpectation() bool {
	if ctx.taskIO.Generation != ctx.graph.Generation || ctx.graph.Generation == "" {
		ctx.issues.add(
			reconGraphAuthority,
			"task I/O generation %q does not match graph generation %q",
			ctx.taskIO.Generation,
			ctx.graph.Generation,
		)
	}
	var governance []*reconcileGraphTask
	for index := range ctx.graph.Tasks {
		if ctx.graph.Tasks[index].Lane == actorGovernanceLane {
			governance = append(governance, &ctx.graph.Tasks[index])
		}
	}
	if len(governance) != 1 {
		ctx.issues.add(
			reconGraphAuthority,
			"graph has %d %s tasks, want 1",
			len(governance),
			actorGovernanceLane,
		)
		return false
	}
	ctx.govTask = governance[0]
	text := strings.Join(ctx.govTask.AuthoredTaskDetail.Implement, "\n")
	rows := reconcileRowsText.FindStringSubmatch(text)
	counts := reconcileCountText.FindStringSubmatch(text)
	if rows == nil || counts == nil {
		ctx.issues.add(
			reconGraphAuthority,
			"graph task %s implement text does not name the report rows and counts",
			ctx.govTask.ID,
		)
		return false
	}
	ok := ctx.deriveRows(rows)
	ok = ctx.deriveCounts(counts) && ok
	return ctx.deriveTerminalRule() && ok
}

// deriveTerminalRule reads the terminal owner and the real full-mask tasks
// from the one graph task that states how the terminal row may be promoted.
func (ctx *reconcileContext) deriveTerminalRule() bool {
	var found []*reconcileGraphTask
	var match []string
	for index := range ctx.graph.Tasks {
		task := &ctx.graph.Tasks[index]
		text := strings.Join(task.AuthoredTaskDetail.Implement, "\n")
		if groups := reconcileTerminalRuleText.FindStringSubmatch(text); groups != nil {
			found = append(found, task)
			match = groups
		}
	}
	if len(found) != 1 {
		ctx.issues.add(
			reconGraphAuthority,
			"graph has %d tasks naming the terminal row full-mask promotion rule, want 1",
			len(found),
		)
		return false
	}
	terminal, _ := strconv.Atoi(match[1])
	locator := ""
	if ctx.expect.TerminalIndex >= 1 && ctx.expect.TerminalIndex <= len(ctx.expect.RowLocators) {
		locator = ctx.expect.RowLocators[ctx.expect.TerminalIndex-1]
	}
	if terminal != ctx.expect.TerminalIndex || path.Base(locator) != match[2] ||
		match[4] != ctx.expect.TerminalRole || match[5] != ctx.expect.TerminalClass {
		ctx.issues.add(
			reconGraphAuthority,
			"graph task %s names terminal row %d %s %s/%s, %s freezes row %d %s %s/%s",
			found[0].ID,
			terminal,
			match[2],
			match[4],
			match[5],
			ctx.govTask.ID,
			ctx.expect.TerminalIndex,
			path.Base(locator),
			ctx.expect.TerminalRole,
			ctx.expect.TerminalClass,
		)
		return false
	}
	ctx.expect.TerminalRuleTaskID = found[0].ID
	ctx.expect.TerminalOwner = match[3]
	ctx.expect.FullMaskTasks = reconcileTaskIDText.FindAllString(match[6], -1)
	return true
}

func (ctx *reconcileContext) deriveRows(rows []string) bool {
	want, known := reconcileNumberWords[rows[1]]
	items := reconcileRowItem.FindAllStringSubmatch(rows[2], -1)
	ok := known && want == len(items)
	for index, item := range items {
		if number, _ := strconv.Atoi(item[1]); number != index+1 {
			ok = false
		}
		ctx.expect.RowLocators = append(ctx.expect.RowLocators, item[2])
	}
	terminal, _ := strconv.Atoi(rows[3])
	ctx.expect.TerminalIndex = terminal
	ctx.expect.TerminalRole = rows[4]
	ctx.expect.TerminalClass = rows[5]
	ctx.expect.OtherRole = strings.ToUpper(strings.ReplaceAll(rows[6], "-", "_"))
	if !ok {
		ctx.issues.add(
			reconGraphAuthority,
			"graph row text names %q rows but lists %d consecutive rows",
			rows[1],
			len(items),
		)
		return false
	}
	if terminal < 1 || terminal > len(items) ||
		!strings.Contains(path.Base(items[terminal-1][2]), "terminal-proof") {
		ctx.issues.add(
			reconGraphAuthority,
			"graph terminal row %d does not name a terminal proof",
			terminal,
		)
		return false
	}
	return true
}

func (ctx *reconcileContext) deriveCounts(counts []string) bool {
	last, err := strconv.Atoi(counts[1])
	ctx.expect.ProgramCount = last + 1
	values := []*int{
		&ctx.expect.CapabilityCount,
		&ctx.expect.FinalReportCount,
		&ctx.expect.IntermediateCount,
	}
	ok := err == nil
	for index, target := range values {
		value, known := reconcileNumberWords[counts[index+2]]
		ok = ok && known
		*target = value
	}
	if !ok {
		ctx.issues.add(reconGraphAuthority, "graph count text %q is not parseable", counts[0])
	}
	return ok
}

func (ctx *reconcileContext) checkDigestBindings() {
	var bound []reconcileBoundSource
	authority := ctx.reports.RowSetAuthority
	bound = append(bound, authority.ArchitectureSources...)
	bound = append(bound, authority.EvidenceContracts, authority.TaskGraph, authority.TaskIO)
	for _, key := range sortedKeys(ctx.tasks.Authority) {
		bound = append(bound, ctx.tasks.Authority[key])
	}
	bound = append(bound, ctx.tasks.SourceBindings...)
	contracts := ctx.tasks.ReconciledContracts
	for _, decision := range []struct{ locator, sha string }{
		{contracts.ActorReferenceABI.AuthorityLocator, contracts.ActorReferenceABI.AuthoritySHA256},
		{contracts.Distribution.AuthorityLocator, contracts.Distribution.AuthoritySHA256},
		{
			contracts.RelationsAndSupervision.AuthorityLocator,
			contracts.RelationsAndSupervision.AuthoritySHA256,
		},
		{contracts.TextAuthority.AuthorityLocator, contracts.TextAuthority.AuthoritySHA256},
	} {
		bound = append(bound, reconcileBoundSource{Locator: decision.locator, SHA256: decision.sha})
	}
	for _, source := range bound {
		ctx.checkBoundSource(source)
	}
	for _, locator := range contracts.NumericalLimits.AuthorityLocators {
		if _, err := ctx.readLocator(locator); err != nil {
			ctx.issues.add(reconDigestBinding, "numerical limit authority %s: %v", locator, err)
		}
	}
}

func (ctx *reconcileContext) checkBoundSource(source reconcileBoundSource) {
	raw, err := ctx.readLocator(source.Locator)
	if err != nil {
		ctx.issues.add(reconDigestBinding, "bound source %q: %v", source.Locator, err)
		return
	}
	if got := sha256Hex(raw); got != source.SHA256 {
		ctx.issues.add(
			reconDigestBinding,
			"bound source %s sha256 is %s, registry pins %s",
			source.Locator,
			got,
			source.SHA256,
		)
	}
}

func (ctx *reconcileContext) readLocator(locator string) ([]byte, error) {
	if locator == "" {
		return nil, fmt.Errorf("empty locator")
	}
	if err := validateRelativeSlashPath(locator); err != nil {
		return nil, err
	}
	return os.ReadFile(filepath.Join(ctx.root, filepath.FromSlash(locator)))
}

func (ctx *reconcileContext) checkTaskRegistry() {
	registry := ctx.tasks
	if registry.Schema != actorTaskRegistrySchemaV1 {
		ctx.issues.add(reconTaskHeader, "task registry schema is %q", registry.Schema)
	}
	if registry.Target != ctx.manifest.ReleaseTarget.Primary {
		ctx.issues.add(
			reconTaskHeader,
			"task registry target %q does not match manifest primary target %q",
			registry.Target,
			ctx.manifest.ReleaseTarget.Primary,
		)
	}
	if registry.TaskCount != len(registry.Tasks) {
		ctx.issues.add(
			reconTaskHeader,
			"task_count is %d but %d task rows are listed",
			registry.TaskCount,
			len(registry.Tasks),
		)
	}
	if registry.GovernanceTaskID != ctx.govTask.ID || registry.GovernanceTaskCount != 1 {
		ctx.issues.add(
			reconTaskHeader,
			"governance task is %q (count %d), graph %s lane names %s",
			registry.GovernanceTaskID,
			registry.GovernanceTaskCount,
			actorGovernanceLane,
			ctx.govTask.ID,
		)
	}
	if !equalStrings(registry.DecisionIDs, ctx.govTask.Decisions) {
		ctx.issues.add(
			reconTaskHeader,
			"decision_ids %v do not match graph %s decisions %v",
			registry.DecisionIDs,
			ctx.govTask.ID,
			ctx.govTask.Decisions,
		)
	}
	seen := map[string]int{}
	for index := range registry.Tasks {
		task := &registry.Tasks[index]
		seen[task.ID]++
		if seen[task.ID] == 2 {
			ctx.issues.add(reconTaskDuplicate, "task registry lists task %s more than once", task.ID)
		}
		if seen[task.ID] == 1 {
			ctx.checkRegistryTask(index, task)
		}
	}
	for _, id := range ctx.actorLaneTaskIDs() {
		if seen[id] == 0 {
			ctx.issues.add(
				reconTaskMissing,
				"graph Actor lane task %s (lane %s) has no task registry row",
				id,
				ctx.graphByID[id].Lane,
			)
		}
	}
}

func (ctx *reconcileContext) checkRegistryTask(index int, task *actorRegistryTask) {
	if task.ID == "" {
		ctx.issues.add(reconTaskFieldMissing, "task row %d has no id", index+1)
		return
	}
	for _, field := range []struct{ name, value string }{
		{"owner_task_id", task.OwnerTaskID},
		{"evidence_producer_command_id", task.EvidenceProducerCommandID},
		{"implementation_producer_command_id", task.ImplementationProducerCommandID},
		{"validator_command_id", task.ValidatorCommandID},
		{"evidence_schema_id", task.EvidenceSchemaID},
		{"evidence_contract_id", task.EvidenceContractID},
		{"program_id", task.ProgramID},
	} {
		if strings.TrimSpace(field.value) == "" {
			ctx.issues.add(reconTaskFieldMissing, "task %s is missing %s", task.ID, field.name)
		}
	}
	if task.OwnerTaskID != "" && task.OwnerTaskID != task.ID {
		ctx.issues.add(
			reconTaskFieldMissing,
			"task %s owner_task_id is %s, want the task itself",
			task.ID,
			task.OwnerTaskID,
		)
	}
	if len(task.EvidenceOutputLocators) == 0 {
		ctx.issues.add(reconTaskFieldMissing, "task %s has no evidence output", task.ID)
	}
	graphTask := ctx.graphByID[task.ID]
	if graphTask == nil {
		ctx.issues.add(reconTaskUnknown, "task %s is not a graph task", task.ID)
		return
	}
	ctx.checkTaskGraphDrift(task, graphTask)
	ctx.checkTaskCommands(task)
}

func (ctx *reconcileContext) checkTaskGraphDrift(
	task *actorRegistryTask,
	graphTask *reconcileGraphTask,
) {
	drift := func(field string, got, want any) {
		ctx.issues.add(
			reconTaskGraphDrift,
			"task %s %s is %v, graph has %v",
			task.ID,
			field,
			got,
			want,
		)
	}
	if task.Title != graphTask.Title {
		drift("title", task.Title, graphTask.Title)
	}
	if task.EvidenceContractID != graphTask.EvidenceContractID {
		drift("evidence_contract_id", task.EvidenceContractID, graphTask.EvidenceContractID)
	}
	key := actorSchedulerKey{
		ExecutionEpoch: graphTask.ExecutionEpoch,
		LaneRank:       graphTask.LaneRank,
		UnifiedBarrier: graphTask.UnifiedBarrier,
	}
	if task.SchedulerKey != key {
		drift("scheduler_key", task.SchedulerKey, key)
	}
	var next []string
	for _, edge := range graphTask.NextTasks {
		next = append(next, edge.Task)
	}
	wantNext, _ := sortedUnique(next)
	gotNext, unique := sortedUnique(task.DAGConsumerTaskIDs)
	if !unique || !equalStrings(gotNext, wantNext) {
		drift("dag_consumer_task_ids", task.DAGConsumerTaskIDs, wantNext)
	}
	artifact := graphTask.AuthoredTaskDetail.Artifact
	if artifact != "" && !containsString(task.EvidenceOutputLocators, artifact) {
		drift("evidence_output_locators", task.EvidenceOutputLocators, artifact)
	}
}

func (ctx *reconcileContext) checkTaskCommands(task *actorRegistryTask) {
	for _, command := range []string{
		task.EvidenceProducerCommandID,
		task.ImplementationProducerCommandID,
		task.ValidatorCommandID,
	} {
		if command != "" && ctx.cmdOwner[command] != task.ID {
			ctx.issues.add(
				reconTaskCommand,
				"task %s command %s is not a task I/O command of %s",
				task.ID,
				command,
				task.ID,
			)
		}
	}
	for _, locator := range task.EvidenceOutputLocators {
		producers := ctx.edges[locator]
		if len(producers) == 0 {
			ctx.issues.add(
				reconTaskCommand,
				"task %s output %s has no task I/O producer",
				task.ID,
				locator,
			)
		}
		for _, producer := range producers {
			if ctx.cmdOwner[producer] != task.ID {
				ctx.issues.add(
					reconTaskCommand,
					"task %s output %s is produced by %s of another task",
					task.ID,
					locator,
					producer,
				)
			}
		}
		if owners := ctx.registryProducers(locator); len(owners) != 1 {
			ctx.issues.add(
				reconReportProducer,
				"output %s has registry producers %v, want exactly one",
				locator,
				owners,
			)
		}
	}
}

func (ctx *reconcileContext) registryProducers(locator string) []string {
	var owners []string
	for _, task := range ctx.tasks.Tasks {
		if containsString(task.EvidenceOutputLocators, locator) {
			owners = append(owners, task.ID)
		}
	}
	return owners
}

func (ctx *reconcileContext) checkPrograms() {
	registry := ctx.tasks
	if registry.ProgramCount != len(registry.Programs) ||
		len(registry.Programs) != ctx.expect.ProgramCount {
		ctx.issues.add(
			reconProgram,
			"program_count %d with %d programs, graph names ACTOR-P00..P%02d",
			registry.ProgramCount,
			len(registry.Programs),
			ctx.expect.ProgramCount-1,
		)
	}
	listed := map[string]string{}
	total := 0
	for index, program := range registry.Programs {
		if want := fmt.Sprintf("ACTOR-P%02d", index); program.ID != want {
			ctx.issues.add(reconProgram, "program %d is %s, want %s", index+1, program.ID, want)
		}
		for _, id := range program.RoadmapTaskIDs {
			total++
			if previous, seen := listed[id]; seen {
				ctx.issues.add(reconProgram, "task %s is in %s and %s", id, previous, program.ID)
				continue
			}
			listed[id] = program.ID
			task := ctx.regByID[id]
			if task == nil {
				ctx.issues.add(reconProgram, "program %s names unknown task %s", program.ID, id)
			} else if task.ProgramID != program.ID {
				ctx.issues.add(
					reconProgram,
					"task %s program_id is %s, %s lists it",
					id,
					task.ProgramID,
					program.ID,
				)
			}
		}
	}
	if registry.ProgramTaskCount != total {
		ctx.issues.add(
			reconProgram,
			"program_task_count is %d, programs list %d tasks",
			registry.ProgramTaskCount,
			total,
		)
	}
	for _, task := range registry.Tasks {
		_, inProgram := listed[task.ID]
		governance := task.ID == ctx.govTask.ID
		if governance && (inProgram || task.ProgramID != actorGovernanceProgramID) {
			ctx.issues.add(reconProgram, "governance task %s must be only in %s",
				task.ID, actorGovernanceProgramID)
		}
		if !governance && !inProgram {
			ctx.issues.add(reconProgram, "task %s is in no ACTOR program", task.ID)
		}
	}
}

func (ctx *reconcileContext) checkCapabilities() {
	registry := ctx.tasks
	required := ctx.manifest.RequiredV1Capabilities
	if registry.MandatoryCapabilityCount != len(registry.MandatoryCapabilities) ||
		len(registry.MandatoryCapabilities) != ctx.expect.CapabilityCount ||
		len(required) != ctx.expect.CapabilityCount {
		ctx.issues.add(
			reconCapability,
			"mandatory capabilities: count %d, rows %d, manifest %d, graph names %d",
			registry.MandatoryCapabilityCount,
			len(registry.MandatoryCapabilities),
			len(required),
			ctx.expect.CapabilityCount,
		)
	}
	manifestCaps := map[string]actorCapability{}
	for _, capability := range ctx.manifest.Capabilities {
		manifestCaps[capability.ID] = capability
	}
	requiredContracts := map[string]bool{}
	for _, capability := range ctx.manifest.RequiredCapabilities {
		requiredContracts[capability.ID] = true
	}
	seen := map[string]bool{}
	for index, capability := range registry.MandatoryCapabilities {
		want := ""
		if index < len(required) {
			want = required[index]
		}
		if seen[capability.ID] {
			ctx.issues.add(reconCapability, "capability %s is listed twice", capability.ID)
		}
		seen[capability.ID] = true
		if capability.ID != want {
			code := reconCapability
			if _, known := manifestCaps[capability.ID]; known &&
				!containsString(required, capability.ID) {
				code = reconCapabilitySubst
			}
			ctx.issues.add(code, "mandatory capability %d is %s, manifest requires %q",
				index+1, capability.ID, want)
		}
		manifestCap, known := manifestCaps[capability.ID]
		if !known || !requiredContracts[capability.ID] {
			ctx.issues.add(
				reconCapability,
				"capability %s is not a manifest capability with a required contract",
				capability.ID,
			)
		}
		ctx.checkCapabilityStatus(capability, manifestCap)
		ctx.checkReportProducer("capability "+capability.ID, actorRegistryReport{
			DAGConsumerTaskIDs: capability.DAGConsumerTaskIDs,
			Locator:            capability.ReportLocator,
			OwnerTaskID:        capability.OwnerTaskID,
			ProducerCommandID:  capability.ProducerCommandID,
			SchemaID:           capability.SchemaID,
			ValidatorCommandID: capability.ValidatorCommandID,
		})
	}
	for _, id := range required {
		if !seen[id] {
			ctx.issues.add(reconCapability, "manifest capability %s has no registry row", id)
		}
	}
}

func (ctx *reconcileContext) checkCapabilityStatus(
	capability actorMandatoryCapability,
	manifestCap actorCapability,
) {
	if !containsString(ctx.manifest.RequiredFinalReports, path.Base(capability.ReportLocator)) {
		ctx.issues.add(
			reconCapabilitySubst,
			"capability %s report %s is not a required final report",
			capability.ID,
			capability.ReportLocator,
		)
	}
	if capability.Status == actorBlockedCapabilityStatus {
		return
	}
	if manifestCap.Status == "blocked" {
		ctx.issues.add(
			reconCapability,
			"capability %s status %s but the manifest keeps it blocked",
			capability.ID,
			capability.Status,
		)
	}
	if _, err := ctx.readLocator(capability.ReportLocator); err != nil {
		ctx.issues.add(
			reconCapability,
			"capability %s status %s without owner evidence %s",
			capability.ID,
			capability.Status,
			capability.ReportLocator,
		)
	}
}

func (ctx *reconcileContext) checkFinalReports() {
	registry := ctx.tasks
	required := ctx.manifest.RequiredFinalReports
	if registry.FinalReportCount != len(registry.RequiredFinalReports) ||
		len(required) != ctx.expect.FinalReportCount ||
		len(registry.RequiredFinalReports) != ctx.expect.FinalReportCount {
		ctx.issues.add(
			reconReportHeader,
			"final reports: count %d, rows %d, manifest %d, graph names %d",
			registry.FinalReportCount,
			len(registry.RequiredFinalReports),
			len(required),
			ctx.expect.FinalReportCount,
		)
	}
	for index, report := range registry.RequiredFinalReports {
		ctx.checkReportSequence("final report", "ACTOR-FINAL-REPORT-%02d", index, report)
		if index >= len(required) || path.Base(report.Locator) != required[index] ||
			!strings.HasPrefix(report.Locator, "reports/") {
			ctx.issues.add(
				reconRowSubstituted,
				"final report %d %s is not manifest final report %d",
				index+1,
				report.Locator,
				index+1,
			)
		}
		ctx.checkReportProducer("final report "+report.ID, report)
	}
}

func (ctx *reconcileContext) checkIntermediateReports() {
	registry := ctx.tasks
	if registry.P15ReportCount != len(registry.P15Reports) ||
		len(registry.P15Reports) != ctx.expect.IntermediateCount {
		ctx.issues.add(
			reconReportHeader,
			"typed P15 intermediate reports: count %d, rows %d, graph names %d",
			registry.P15ReportCount,
			len(registry.P15Reports),
			ctx.expect.IntermediateCount,
		)
	}
	for index, report := range registry.P15Reports {
		ctx.checkReportSequence(
			"intermediate report",
			"ACTOR-P15-INTERMEDIATE-%02d",
			index,
			report,
		)
		ctx.checkReportProducer("intermediate report "+report.ID, report)
	}
}

func (ctx *reconcileContext) checkReportSequence(
	label, idFormat string,
	index int,
	report actorRegistryReport,
) {
	if want := fmt.Sprintf(idFormat, index+1); report.ID != want || report.Index != index+1 {
		ctx.issues.add(
			reconRowSequence,
			"%s %d has id %s index %d, want %s index %d",
			label,
			index+1,
			report.ID,
			report.Index,
			want,
			index+1,
		)
	}
}

// checkReportProducer binds a report to exactly one owner task, its task I/O
// producer command, its validator and schema, and the graph readers of it.
func (ctx *reconcileContext) checkReportProducer(label string, report actorRegistryReport) {
	for _, field := range []struct{ name, value string }{
		{"owner_task_id", report.OwnerTaskID},
		{"producer_command_id", report.ProducerCommandID},
		{"validator_command_id", report.ValidatorCommandID},
		{"schema_id", report.SchemaID},
		{"locator", report.Locator},
	} {
		if strings.TrimSpace(field.value) == "" {
			ctx.issues.add(reconTaskFieldMissing, "%s is missing %s", label, field.name)
		}
	}
	owner := ctx.regByID[report.OwnerTaskID]
	if owner == nil {
		ctx.issues.add(
			reconReportProducer,
			"%s owner %q is not a task registry task",
			label,
			report.OwnerTaskID,
		)
		return
	}
	producers := ctx.registryProducers(report.Locator)
	if len(producers) != 1 || producers[0] != owner.ID {
		ctx.issues.add(
			reconReportProducer,
			"%s %s has registry producers %v, want only owner %s",
			label,
			report.Locator,
			producers,
			owner.ID,
		)
	}
	edges := ctx.edges[report.Locator]
	if len(edges) != 1 || edges[0] != report.ProducerCommandID ||
		ctx.cmdOwner[report.ProducerCommandID] != owner.ID {
		ctx.issues.add(
			reconReportProducer,
			"%s producer %s does not match task I/O producers %v of owner %s",
			label,
			report.ProducerCommandID,
			edges,
			owner.ID,
		)
	}
	if report.ValidatorCommandID != owner.ValidatorCommandID ||
		report.SchemaID != owner.EvidenceSchemaID {
		ctx.issues.add(
			reconReportProducer,
			"%s validator/schema %s/%s differ from owner %s %s/%s",
			label,
			report.ValidatorCommandID,
			report.SchemaID,
			owner.ID,
			owner.ValidatorCommandID,
			owner.EvidenceSchemaID,
		)
	}
	var readers []string
	for _, reader := range ctx.readers[report.Locator] {
		if reader != owner.ID {
			readers = append(readers, reader)
		}
	}
	want, _ := sortedUnique(readers)
	got, unique := sortedUnique(report.DAGConsumerTaskIDs)
	if !unique || !equalStrings(got, want) {
		ctx.issues.add(
			reconReportProducer,
			"%s DAG consumers %v, graph readers are %v",
			label,
			report.DAGConsumerTaskIDs,
			want,
		)
	}
}

func (ctx *reconcileContext) checkReconciledContracts() {
	contracts := ctx.tasks.ReconciledContracts
	abi := contracts.ActorReferenceABI
	if abi.SlotCount != 2 || abi.SizeBytes != 16 || abi.LegacyOneSlotAccepted == nil ||
		*abi.LegacyOneSlotAccepted {
		ctx.issues.add(
			reconReconciledContract,
			"actor reference ABI must be the two-slot 16-byte identity without one-slot "+
				"fallback (slot_count %d, size_bytes %d)",
			abi.SlotCount,
			abi.SizeBytes,
		)
	}
	limits := contracts.NumericalLimits
	if limits.BlankOrInferredValuesAccepted == nil || *limits.BlankOrInferredValuesAccepted ||
		len(limits.AuthorityLocators) == 0 {
		ctx.issues.add(
			reconReconciledContract,
			"numerical limits must name authorities and refuse blank or inferred values",
		)
	}
	for _, decision := range []string{
		abi.DecisionID,
		contracts.Distribution.DecisionID,
		contracts.RelationsAndSupervision.DecisionID,
		contracts.TextAuthority.DecisionID,
		limits.DecisionFamily,
	} {
		if !containsString(ctx.tasks.DecisionIDs, decision) {
			ctx.issues.add(
				reconReconciledContract,
				"reconciled decision %q is not a governance decision",
				decision,
			)
		}
	}
}

func containsString(values []string, want string) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}
	return false
}

func sortedKeys[V any](values map[string]V) []string {
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}
