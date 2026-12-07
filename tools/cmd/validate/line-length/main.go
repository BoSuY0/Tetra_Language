package main

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"tetra_language/internal/strictjson"
	"tetra_language/tools/cmd/validate/line-length/internal/jsonline"
	"tetra_language/tools/cmd/validate/line-length/internal/linelength"
	"unicode/utf8"
)

const (
	baselineSchema          = "tetra.line-length-baseline.v1"
	ignoreNextLineDirective = "// line-length: ignore-next-line"
)

var defaultRoots = []string{
	"compiler",
	"cli",
	"tools",
	"lib",
	"packages",
	"examples",
	"docs",
	"scripts",
	".github",
}

var defaultExtensions = []string{
	".go",
	".tetra",
	".sh",
	".js",
	".mjs",
	".ts",
	".md",
	".yml",
	".yaml",
	".json",
	".toml",
}

var defaultExcludeDirs = []string{
	".git",
	".cache",
	".tetra_cache",
	"graphify-out",
	"node_modules",
	"vendor",
	"reports",
	"dumps",
}

var defaultExcludePaths = []string{
	"docs/baselines",
	"docs/generated",
	"docs/release/production/data",
	"docs/release/v0_3/data",
	"docs/release/v0_4/data",
	"tools/cmd/validate/line-length/baseline.json",
}

var defaultSkipSuffixes = []string{
	".lock",
	".sum",
	".min.js",
	".map",
	".svg",
	".png",
	".jpg",
	".wasm",
	".tar.gz",
	"_report.json",
	"-prompt.md",
}

var (
	urlPattern                      = regexp.MustCompile(`https?://\S+`)
	generatedRoadmapSnapshotPattern = regexp.MustCompile(
		`^docs/contracts/release/v1-roadmap-[a-z0-9-]+\.v[1-9][0-9]*\.json$`,
	)
	checksumPattern = regexp.MustCompile(
		`(?i)\b(?:md5|sha1|sha256|sha512):[0-9a-f]{32,}\b`,
	)
)

type canonicalBlockException struct {
	Path   string
	Marker string
	SHA256 string
}

type digestBoundFileException struct {
	Path   string
	SHA256 string
}

var digestBoundFileExceptions = []digestBoundFileException{
	{
		Path:   "docs/contracts/release/v1-external-capabilities.v1.json",
		SHA256: "dc13b2f33dac986614787f8d6c86e7875d644c7c558089cca4b13ae61c70f203",
	},
	{
		Path:   "docs/contracts/release/v1-roadmap-coverage.v2.json",
		SHA256: "2a8a46b5a88e256c30921e2af97cc41117ecc9364001300131bd7b249438b141",
	},
	{
		Path:   "docs/contracts/release/v1-roadmap-evidence-contracts.v1.json",
		SHA256: "f1d745274d7e385ea886286d1f9ee3ced793d0b69222f97193fc13933bdd4e39",
	},
	{
		Path:   "docs/contracts/release/v1-roadmap-task-graph.v1.json",
		SHA256: "17ce1f213e1a6df7bba5b2d003caceda0f1be17990474e03f68b5adcd427389b",
	},
	{
		Path:   "docs/contracts/release/v1-roadmap-task-io.v1.json",
		SHA256: "dc6c9151b2ef9ecd713b444044aa1336d7138e3df1e0b9cc628d7a2c13229ab0",
	},
	{
		Path:   "docs/contracts/stdlib/stdlib-classification.v1.json",
		SHA256: "95b0eb84c62c9916fa2fdb02303f203d2a289a80fe279e9874be02886f508226",
	},
	{
		Path:   "docs/contracts/surface/a11-calibration-fixture.v1.json",
		SHA256: "3b7fd9141d8f1b08afd7b8a866b6ffe494ea7c1d5a669e5171a03250992a0fb2",
	},
	{
		Path:   "docs/contracts/surface/a11-environment-profile.v1.json",
		SHA256: "a3e329035c7fb215df1310d9610e49210c3c94346043a224c0efcc42d424f088",
	},
	{
		Path:   "docs/schemas/tetra.stdlib.classification.v1.schema.json",
		SHA256: "328be9b6038eabe6497dec9b8f04a405b0a20e3c333538cfc081e7f79135459b",
	},
}

var canonicalBlockExceptions = []canonicalBlockException{
	{
		Path:   "docs/architecture/scalar_abi_v1.md",
		Marker: "schema=tetra.scalar.source-semantics.v1",
		SHA256: "79ab41ce479e9dc327ebcfbc28d9e662c769df9235ad7abfb24af09caa05db91",
	},
	{
		Path:   "docs/architecture/scalar_abi_v1.md",
		Marker: "schema=tetra.scalar.physical-abi.v1",
		SHA256: "8c09f3e9c978a9e70062e87b96ac27c4e52fb69c1dd216489ceabd926ea91a78",
	},
	{
		Path:   "docs/architecture/scalar_abi_v1.md",
		Marker: "schema=tetra.actor.task-result-header.v1",
		SHA256: "253942511df345b84f07d1b5972f92309911db8405fc8a748a413c56c6e88c32",
	},
	{
		Path:   "docs/architecture/execution_kernel_v1.md",
		Marker: "tetra.exec.provider.v1",
		SHA256: "e2d69892a1f9e6142e5de7ae5329fc8c36f8cdb312a0c26ca9a457efed97d6c2",
	},
	{
		Path:   "docs/architecture/execution_kernel_v1.md",
		Marker: "tetra.exec.native-io-provider.v1",
		SHA256: "651f2055478dd0bf365a886b299b4a914260eb64284daa7ecf7b73f363fc7008",
	},
	{
		Path:   "docs/architecture/execution_kernel_v1.md",
		Marker: "tetra.exec.dispatch-consumer.v1",
		SHA256: "6df70829c0427e4458e64a671d4f251b05692d3b9a7eb7116a6ae78604093edc",
	},
	{
		Path:   "docs/architecture/execution_kernel_v1.md",
		Marker: "tetra.exec.layout.v1",
		SHA256: "2ee089155ff6a42c4db42448b72a87c928b61f195d8ea9cf54e72570424ca55d",
	},
	{
		Path:   "docs/architecture/execution_kernel_v1.md",
		Marker: "tetra.exec.physical-abi.v1",
		SHA256: "2c7a565cd2efc4fd7989767fd456af2337f784bac03204f508826162eb5f9e71",
	},
	{
		Path:   "docs/architecture/execution_kernel_v1.md",
		Marker: "tetra.exec.contract.v1",
		SHA256: "946eebd6e1033ebae63479ea8b55980f784e33b765bc9c73013ac2a5a885086b",
	},
	{
		Path:   "docs/architecture/execution_kernel_v1.md",
		Marker: "tetra.exec.blocking-io-descriptor.v1",
		SHA256: "b1546d3042ac825adb88ff193266b70c756acc7f195f8f119993f2dc48c29c0d",
	},
	{
		Path:   "docs/architecture/execution_kernel_v1.md",
		Marker: "tetra.exec.reactor-descriptor.v1",
		SHA256: "f7f99118d5c3614121486da01a70424c2f22f655665e48e11982b0d960835c14",
	},
	{
		Path:   "docs/architecture/execution_kernel_memrt_binding_v1.md",
		Marker: "schema=tetra.memrt.remote-route-layout.v1",
		SHA256: "0750d9199a6a2974b5ed52236cee8a1b574127b5c1e4bca65e1246543ac77966",
	},
	{
		Path:   "docs/architecture/execution_kernel_memrt_binding_v1.md",
		Marker: "schema=tetra.memrt.allocator-authority-layout.v1",
		SHA256: "3f46e1fb72349c13eea40e51e8b09e10ab56ec4b794410fc8fb2370555f4017e",
	},
	{
		Path:   "docs/architecture/execution_kernel_memrt_binding_v1.md",
		Marker: "schema=tetra.memrt.process-root-layout.v2",
		SHA256: "ec8c57e9d532913b4426d5386fa45c8499e29aac18114864fab6f525b9365584",
	},
	{
		Path:   "docs/architecture/execution_kernel_memrt_binding_v1.md",
		Marker: "schema=tetra.memrt.kernel-extension.symbol-contract.v1",
		SHA256: "14f6952cb7b97a595d39ff02d2ad5bd7f227c06f8e2759ab39253a00483992c4",
	},
	{
		Path:   "docs/architecture/execution_kernel_memrt_binding_v1.md",
		Marker: "schema=tetra.memrt.kernel-extension.provider-contract.v1",
		SHA256: "4b941d30bee12a838dde47aa4da05943270f619cafd1c7e30e55324a51c01e14",
	},
	{
		Path:   "docs/architecture/execution_kernel_memrt_binding_v1.md",
		Marker: "tetra.memrt.kernel-extension.physical-abi.v1",
		SHA256: "5bbe4d2fdf659bc69b6c6b8eb140331337684d82fd0676d88554cf388ec4e76d",
	},
	{
		Path:   "docs/architecture/actor_runtime_v1.md",
		Marker: "schema=tetra.actor.runtime.physical-abi.v1",
		SHA256: "176dc742f34fb5ac6150cfd9f34021dead5a7ef54c17cf41a8031af0def7707f",
	},
	{
		Path:   "docs/architecture/actor_runtime_v1.md",
		Marker: "tetra.actor.activation-descriptor.v1",
		SHA256: "2e106eb6312326d155f77a8b6521c913c2db4c50cc7ab745447c078a85bc8141",
	},
	{
		Path:   "docs/architecture/actor_language_api_v1.md",
		Marker: "schema=tetra.actor.language.source-api.v1",
		SHA256: "41a92b122d118dfb77808868159fdd0efa464aa38f06ecd6e7be342530b4c1a6",
	},
	{
		Path:   "docs/architecture/actor_language_api_v1.md",
		Marker: "schema=tetra.actor.language.physical-abi.v1",
		SHA256: "2be57218718a7801af0328b6af4484aa93a03ee174c528e1a805107022437e14",
	},
	{
		Path:   "docs/architecture/actor_wire_v1.md",
		Marker: "schema=tetra.actor.wire.physical-abi.v1",
		SHA256: "e6fd495625cc8ea41ccc2baa635019936651981b98795ca59901d26d21af45f7",
	},
	{
		Path:   "docs/architecture/actor_relations_supervision_v1.md",
		Marker: "schema=tetra.actor.relations-supervision.physical-abi.v1",
		SHA256: "51e4281feb8693d89f815c33f13edd7a54365d3766acfbdad05e8ffbd733af54",
	},
	{
		Path:   "docs/architecture/supervisor_factory_registry_v1.md",
		Marker: "schema=tetra.supervisor.factory-registry.v1",
		SHA256: "7fc36d7c0fbc42ba9dd335760ea7874f719ccb1aee4345dc1d104cd5377a0795",
	},
	{
		Path:   "docs/architecture/actor_distribution_v1.md",
		Marker: "schema=tetra.actor.distribution.physical-abi.v1",
		SHA256: "9c0d03b529a0910f81f95b4b9a02961a60f5e757661a124636d540f1908de0a3",
	},
	{
		Path:   "docs/architecture/surface_execution_and_evidence_v1.md",
		Marker: "tetra.surface.descriptor.v1",
		SHA256: "0e5a57c458bb4ecfefb31a7ef70946d54e08f1da0664150723bb76985e5ad85c",
	},
	{
		Path:   "docs/architecture/surface_execution_and_evidence_v1.md",
		Marker: "tetra.exec.program-dispatch-registry.v1",
		SHA256: "7fb8e9a017b72b23aae8a7270dd821fee6667efe24738671866779b33238f3dc",
	},
	{
		Path:   "docs/architecture/surface_execution_and_evidence_v1.md",
		Marker: "tetra.surface.gpu-program-semantic.v1|id=1",
		SHA256: "184fead88ce80e78793d9902e7a6d81fbbb72f4d22c6c6a81176c7e3a3919c32",
	},
	{
		Path:   "docs/architecture/surface_execution_and_evidence_v1.md",
		Marker: "tetra.surface.gpu-program-semantic.v1|id=2",
		SHA256: "ad733b625ad20e97eec53a51e7fd1d6a85e7287e71984d0996d0cd7f011af905",
	},
	{
		Path:   "docs/architecture/surface_execution_and_evidence_v1.md",
		Marker: "tetra.surface.gpu-program-semantic.v1|id=3",
		SHA256: "c64b04541e93a67e4fc8459101f67f626ef4d38e316f02b2f1a06f67fd533ca4",
	},
	{
		Path:   "docs/architecture/surface_execution_and_evidence_v1.md",
		Marker: "tetra.surface.gpu-microop-registry.v1",
		SHA256: "4ed2851db2f909e42c93faab01def977130fb7b248c8110d54dd8378fcee2d9d",
	},
	{
		Path:   "docs/architecture/surface_web_host_v1.md",
		Marker: "tetra.surface.web-handoff.v1",
		SHA256: "edd6eacbfb676497e9b4bd0de91200d741aa26c67928c6d8f84f9a8c42f85051",
	},
	{
		Path:   "docs/architecture/surface_display_list_v1.md",
		Marker: "tetra.surface.display-list.v1",
		SHA256: "5a8e87a89361fb5f80901c7608c90eeb29a6a63fb651b962ed37ff2d5fc1066c",
	},
	{
		Path:   "docs/architecture/surface_text_editing_v1.md",
		Marker: "tetra.surface.text-editing.v1",
		SHA256: "c8cfa3e92afc38cb34b3ffaaa5856c4c758e3eeec90be70babf4152501009f88",
	},
	{
		Path:   "docs/architecture/surface_web_semantic_mirror_v1.md",
		Marker: "schema=tetra.surface.web-semantic-mirror.v1",
		SHA256: "27257ee98b0f0172c71959f39a3a90b4e5e5196964de1c1447b6ed40142b9b0a",
	},
	{
		Path:   "docs/architecture/trust_bootstrap_v1.md",
		Marker: "schema=tetra.actor.node-tls-credential-profile.v1",
		SHA256: "63da7d45f0c0552f8851868fe6ae09615b96d5fc1e579b4036f21e2d286f0bbd",
	},
}

type physicalLineRange struct {
	First int
	Last  int
}

type lineConfig struct {
	Max                  int
	Roots                []string
	Extensions           map[string]bool
	ExcludeDirs          map[string]bool
	ExcludePaths         []string
	SkipSuffixes         []string
	IgnoreMarkdownFences bool
	Strict               bool
	Authority            *authorityLineBindings
}

type lineBaselineFile struct {
	Schema     string              `json:"schema"`
	Max        int                 `json:"max"`
	Allowances []baselineAllowance `json:"allowances"`
}

type baselineAllowance struct {
	Path     string `json:"path"`
	LineHash string `json:"line_hash"`
	Length   int    `json:"length"`
	Reason   string `json:"reason"`
}

type lineViolation struct {
	Path     string `json:"path"`
	Line     int    `json:"line"`
	Length   int    `json:"length"`
	Max      int    `json:"max"`
	LineHash string `json:"line_hash"`
}

type authorityLineStreamScanner struct {
	rel           string
	cfg           lineConfig
	line          []byte
	lineNumber    int
	manualIgnores int
	violations    []lineViolation
	violationOver bool
}

func newAuthorityLineStreamScanner(
	rel string,
	cfg lineConfig,
) *authorityLineStreamScanner {
	return &authorityLineStreamScanner{rel: rel, cfg: cfg}
}

func (scanner *authorityLineStreamScanner) write(raw []byte) error {
	if scanner == nil || scanner.cfg.Authority == nil {
		return fmt.Errorf("authority line streaming scanner is not configured")
	}
	for len(raw) > 0 {
		newline := bytes.IndexByte(raw, '\n')
		if newline < 0 {
			return scanner.appendLine(raw)
		}
		if err := scanner.appendLine(raw[:newline]); err != nil {
			return err
		}
		if err := scanner.finishLine(); err != nil {
			return err
		}
		raw = raw[newline+1:]
	}
	return nil
}

func (scanner *authorityLineStreamScanner) appendLine(raw []byte) error {
	if len(raw) > maxAuthorityLinePhysicalLineBytes-len(scanner.line) {
		return fmt.Errorf(
			"authority line physical line bytes exceed limit: %s",
			scanner.rel,
		)
	}
	required := len(scanner.line) + len(raw)
	if required > cap(scanner.line) {
		capacity := cap(scanner.line) * 2
		if capacity < maxAuthorityLineStreamChunkBytes {
			capacity = maxAuthorityLineStreamChunkBytes
		}
		if capacity < required {
			capacity = required
		}
		if capacity > maxAuthorityLinePhysicalLineBytes {
			capacity = maxAuthorityLinePhysicalLineBytes
		}
		next := make([]byte, len(scanner.line), capacity)
		copy(next, scanner.line)
		scanner.line = next
	}
	scanner.line = append(scanner.line, raw...)
	return nil
}

func (scanner *authorityLineStreamScanner) finishLine() error {
	if scanner.lineNumber >= maxAuthorityLineNumber {
		return fmt.Errorf("authority line number exceeds limit: %s", scanner.rel)
	}
	scanner.lineNumber++
	line := scanner.line
	if len(line) > 0 && line[len(line)-1] == '\r' {
		line = line[:len(line)-1]
	}
	if !utf8.Valid(line) {
		return fmt.Errorf(
			"authority line input is not valid UTF-8: %s:%d",
			scanner.rel,
			scanner.lineNumber,
		)
	}
	visible := utf8.RuneCount(line)
	if visible > maxAuthorityLineVisible {
		return fmt.Errorf(
			"authority line visible code points exceed limit: %s:%d",
			scanner.rel,
			scanner.lineNumber,
		)
	}
	if bytes.Equal(bytes.TrimSpace(line), []byte(ignoreNextLineDirective)) {
		scanner.manualIgnores++
	} else if visible > scanner.cfg.Max {
		if bytes.Contains(line, []byte("line-length: ignore")) {
			scanner.manualIgnores++
			scanner.addViolation(line, visible)
		} else if scanner.cfg.Authority.exactFixtures.OwnsLine(
			scanner.rel,
			scanner.lineNumber,
		) {
			scanner.addViolation(line, visible)
		} else if !scanner.cfg.Authority.allowsLine(
			scanner.rel,
			scanner.lineNumber,
			line,
			visible,
		) {
			scanner.addViolation(line, visible)
		}
	}
	if scanner.violationOver &&
		!scanner.cfg.Authority.hasWholeFileCandidate(scanner.rel) {
		return fmt.Errorf(
			"authority line violation count exceeds limit: %s",
			scanner.rel,
		)
	}
	scanner.line = scanner.line[:0]
	return nil
}

func (scanner *authorityLineStreamScanner) addViolation(line []byte, visible int) {
	if len(scanner.violations) >= maxAuthorityLineRetainedViolations {
		scanner.violationOver = true
		return
	}
	scanner.violations = append(scanner.violations, lineViolation{
		Path: scanner.rel, Line: scanner.lineNumber, Length: visible,
		Max: scanner.cfg.Max, LineHash: hashLineBytes(line),
	})
}

func (scanner *authorityLineStreamScanner) finish(
	digest string,
) ([]lineViolation, int, error) {
	if scanner == nil || scanner.cfg.Authority == nil {
		return nil, 0, fmt.Errorf("authority line streaming scanner is not configured")
	}
	if len(scanner.line) > 0 {
		if err := scanner.finishLine(); err != nil {
			return nil, 0, err
		}
	}
	if scanner.cfg.Authority.wholeFileDigest(scanner.rel, digest) {
		return nil, 0, nil
	}
	if scanner.violationOver {
		return nil, 0, fmt.Errorf(
			"authority line violation count exceeds limit: %s",
			scanner.rel,
		)
	}
	return scanner.violations, scanner.manualIgnores, nil
}

type lineReport struct {
	OK                 bool            `json:"ok"`
	Max                int             `json:"max"`
	ManualIgnores      int             `json:"manual_ignores"`
	BaselineAllowances int             `json:"baseline_allowances,omitempty"`
	Violations         []lineViolation `json:"violations"`
}

type repeatedFlag []string

func main() {
	os.Exit(runLineLength(os.Args[1:], os.Stdout, os.Stderr, "."))
}

func runLineLength(args []string, stdout, stderr io.Writer, cwd string) int {
	for _, argument := range args {
		name := strings.SplitN(argument, "=", 2)[0]
		switch name {
		case "-h", "--help", "--baseline-schema", "--changed-from",
			"--check-baseline-update", "--convert-baseline", "--explain":
			return linelength.Run(args, stdout, stderr, cwd)
		}
	}
	return runAuthorityLineLength(args, stdout, stderr, cwd)
}

func runAuthorityLineLength(args []string, stdout, stderr io.Writer, cwd string) int {
	flags := flag.NewFlagSet("validate-line-length", flag.ContinueOnError)
	flags.SetOutput(stderr)

	var roots repeatedFlag
	flags.Var(&roots, "root", "root to scan; repeatable")
	rootsCSV := flags.String("roots", "", "comma-separated roots to scan")
	maxFlag := flags.Int("max", 100, "maximum visible characters per line")
	extensionsFlag := flags.String(
		"extensions",
		strings.Join(defaultExtensions, ","),
		"comma-separated extensions to scan",
	)
	baselinePath := flags.String("baseline", "", "optional baseline JSON")
	writeBaselinePath := flags.String("write-baseline", "", "write baseline JSON")
	formatFlag := flags.String("format", "text", "output format: text or json")
	strict := flags.Bool("strict", false, "reject all baseline allowances")
	ratchet := flags.Bool("ratchet", false, "require a baseline and reject new debt")

	if err := flags.Parse(args); err != nil {
		return 2
	}
	if *maxFlag < 1 {
		fmt.Fprintln(stderr, "error: --max must be positive")
		return 2
	}
	if *formatFlag != "text" && *formatFlag != "json" {
		fmt.Fprintln(stderr, "error: --format must be text or json")
		return 2
	}
	if *ratchet && *baselinePath == "" {
		fmt.Fprintln(stderr, "error: --ratchet requires --baseline")
		return 2
	}
	if *strict && *writeBaselinePath != "" {
		fmt.Fprintln(stderr, "error: strict mode forbids writing a baseline")
		return 2
	}

	selectedRoots := append([]string(nil), roots...)
	selectedRoots = append(selectedRoots, splitCSV(*rootsCSV)...)
	if len(selectedRoots) == 0 {
		selectedRoots = append([]string(nil), defaultRoots...)
	}

	cfg := lineConfig{
		Max:                  *maxFlag,
		Roots:                normalizePaths(selectedRoots),
		Extensions:           extensionSet(splitCSV(*extensionsFlag)),
		ExcludeDirs:          stringSet(defaultExcludeDirs),
		ExcludePaths:         normalizePaths(defaultExcludePaths),
		SkipSuffixes:         append([]string(nil), defaultSkipSuffixes...),
		IgnoreMarkdownFences: !*strict,
		Strict:               *strict,
	}
	if len(cfg.Roots) == 0 {
		fmt.Fprintln(stderr, "error: --root must name at least one root")
		return 2
	}
	if len(cfg.Extensions) == 0 {
		fmt.Fprintln(stderr, "error: --extensions must not be empty")
		return 2
	}
	var baseline *lineBaselineFile
	if *baselinePath != "" {
		loaded, err := readBaseline(*baselinePath)
		if err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		baseline = &loaded
		if *strict && len(loaded.Allowances) > 0 {
			fmt.Fprintln(stderr, "strict mode does not allow baseline allowances")
			return 1
		}
	}
	if cfg.Strict {
		authority, err := loadAuthorityLineBindings(cwd, cfg)
		if err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		cfg.Authority = authority
		defer authority.Close()
	}

	violations, manualIgnores, err := scanLineLengths(cwd, cfg)
	if cfg.Strict && cfg.Authority != nil {
		if authorityLineTestAfterScan != nil {
			authorityLineTestAfterScan()
		}
		if verifyErr := cfg.Authority.verifyFinal(cfg); verifyErr != nil {
			fmt.Fprintln(stderr, verifyErr)
			return 1
		}
	}
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	if cfg.Strict && cfg.Authority != nil && manualIgnores > 0 {
		fmt.Fprintln(stderr, "strict authority mode forbids manual line-length ignores")
		return 1
	}

	if *writeBaselinePath != "" {
		built := buildBaseline(cfg, violations)
		if err := writeBaseline(*writeBaselinePath, built); err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		fmt.Fprintf(
			stdout,
			"wrote line length baseline: %s (%d allowances)\n",
			*writeBaselinePath,
			len(built.Allowances),
		)
		fmt.Fprintf(stdout, "manual ignores: %d\n", manualIgnores)
		return 0
	}

	activeViolations := violations
	if baseline != nil && !*strict {
		activeViolations = violationsAboveBaseline(violations, baseline)
	}

	report := lineReport{
		OK:                 len(activeViolations) == 0,
		Max:                cfg.Max,
		ManualIgnores:      manualIgnores,
		Violations:         activeViolations,
		BaselineAllowances: baselineAllowanceCount(baseline),
	}
	if cfg.Strict && cfg.Authority != nil {
		if verifyErr := cfg.Authority.verifyVerdict(cfg); verifyErr != nil {
			fmt.Fprintln(stderr, verifyErr)
			return 1
		}
	}
	if *formatFlag == "json" {
		writeJSONReport(stdout, report)
		if report.OK {
			return 0
		}
		return 1
	}
	if report.OK {
		fmt.Fprintln(stdout, "line length OK")
		fmt.Fprintf(stdout, "manual ignores: %d\n", manualIgnores)
		return 0
	}
	printViolations(stderr, activeViolations, baseline != nil && !*strict)
	fmt.Fprintf(stderr, "manual ignores: %d\n", manualIgnores)
	return 1
}

func (f *repeatedFlag) String() string {
	if f == nil {
		return ""
	}
	return strings.Join(*f, ",")
}

func (f *repeatedFlag) Set(value string) error {
	*f = append(*f, splitCSV(value)...)
	return nil
}

func scanLineLengths(cwd string, cfg lineConfig) ([]lineViolation, int, error) {
	var violations []lineViolation
	manualIgnores := 0
	if cfg.Authority != nil {
		violations = append(violations, cfg.Authority.inventory.Violations...)
		manualIgnores = cfg.Authority.inventory.ManualIgnores
		sortViolations(violations)
		return violations, manualIgnores, nil
	}
	for _, root := range cfg.Roots {
		rootAbs := filepath.Join(cwd, filepath.FromSlash(root))
		if _, err := os.Stat(rootAbs); err != nil {
			return nil, 0, fmt.Errorf("scan root %s: %w", root, err)
		}
		err := filepath.WalkDir(
			rootAbs,
			func(path string, entry fs.DirEntry, walkErr error) error {
				if walkErr != nil {
					return walkErr
				}
				rel, err := filepath.Rel(cwd, path)
				if err != nil {
					return err
				}
				rel = normalizeRelativePath(rel)
				if entry.IsDir() {
					if shouldSkipDir(rel, entry.Name(), cfg) {
						return filepath.SkipDir
					}
					return nil
				}
				if shouldSkipPath(rel, cfg) {
					return nil
				}
				if !isMaintainedFile(rel, cfg) {
					return nil
				}
				fileViolations, fileIgnores, err := scanFile(path, rel, cfg)
				if err != nil {
					return err
				}
				manualIgnores += fileIgnores
				violations = append(violations, fileViolations...)
				return nil
			},
		)
		if err != nil {
			return nil, 0, err
		}
	}
	sortViolations(violations)
	return violations, manualIgnores, nil
}

func scanFile(path, rel string, cfg lineConfig) ([]lineViolation, int, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, 0, err
	}
	return scanFileRaw(raw, rel, cfg)
}

func scanFileRaw(raw []byte, rel string, cfg lineConfig) (
	[]lineViolation,
	int,
	error,
) {
	fileExcepted := false
	if cfg.Authority != nil {
		fileExcepted = cfg.Authority.wholeFile(rel, raw)
	} else {
		validJSONDocument, _ := jsonline.ClassifyDocument(raw, rel)
		fileExcepted = digestBoundWholeFileRaw(raw, rel) || validJSONDocument
	}
	if fileExcepted {
		return nil, 0, nil
	}
	var canonicalRanges []physicalLineRange
	if cfg.Authority == nil {
		canonicalRanges = canonicalBlockLineRangesRaw(raw, rel)
	}

	var violations []lineViolation
	manualIgnores := 0
	inFence := false
	scanner := bufio.NewScanner(bytes.NewReader(raw))
	scanner.Buffer(make([]byte, 64*1024), maxAuthorityLinePhysicalLineBytes)
	lineNumber := 0
	ignoreNextLine := false
	for scanner.Scan() {
		lineNumber++
		line := strings.TrimSuffix(scanner.Text(), "\r")
		length := utf8.RuneCountInString(line)
		framed := append([]byte(scanner.Text()), '\n')
		ignoreCurrentLine := ignoreNextLine && cfg.Authority == nil
		ignoreNextLine = false
		if isIgnoreNextLineDirective(line) {
			manualIgnores++
			ignoreNextLine = cfg.Authority == nil
		} else if !ignoreCurrentLine && length > cfg.Max {
			if strings.Contains(line, "line-length: ignore") {
				manualIgnores++
				if cfg.Authority != nil {
					violations = append(violations, lineViolation{
						Path: rel, Line: lineNumber, Length: length,
						Max: cfg.Max, LineHash: hashLine(line),
					})
				}
			} else if cfg.Authority != nil {
				if !cfg.Authority.allows(rel, lineNumber, framed, length) {
					violations = append(violations, lineViolation{
						Path: rel, Line: lineNumber, Length: length,
						Max: cfg.Max, LineHash: hashLine(line),
					})
				}
			} else if !canonicalRangesContain(canonicalRanges, lineNumber) &&
				!isAutomaticException(line, rel, inFence, cfg) {
				violations = append(violations, lineViolation{
					Path:     rel,
					Line:     lineNumber,
					Length:   length,
					Max:      cfg.Max,
					LineHash: hashLine(line),
				})
			}
		}
		if isFenceMarker(line) {
			inFence = !inFence
		}
	}
	if err := scanner.Err(); err != nil {
		return nil, 0, fmt.Errorf("scan %s: %w", rel, err)
	}
	return violations, manualIgnores, nil
}

func digestBoundWholeFile(path, rel string) (bool, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return false, err
	}
	return digestBoundWholeFileRaw(raw, rel), nil
}

func digestBoundWholeFileRaw(raw []byte, rel string) bool {
	for _, exception := range digestBoundFileExceptions {
		if rel != exception.Path {
			continue
		}
		sum := sha256.Sum256(raw)
		return hex.EncodeToString(sum[:]) == exception.SHA256
	}
	return false
}

func (lineRange physicalLineRange) Contains(line int) bool {
	return lineRange.First > 0 && line >= lineRange.First && line <= lineRange.Last
}

func canonicalBlockLineRanges(path, rel string) ([]physicalLineRange, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return canonicalBlockLineRangesRaw(raw, rel), nil
}

func canonicalBlockLineRangesRaw(raw []byte, rel string) []physicalLineRange {
	var ranges []physicalLineRange
	for _, exception := range canonicalBlockExceptions {
		if rel != exception.Path {
			continue
		}
		lineRange, ok := digestBoundCanonicalRange(raw, rel, exception)
		if ok {
			ranges = append(ranges, lineRange)
		}
	}
	return ranges
}

func canonicalRangesContain(ranges []physicalLineRange, line int) bool {
	for _, lineRange := range ranges {
		if lineRange.Contains(line) {
			return true
		}
	}
	return false
}

func digestBoundCanonicalRange(
	raw []byte,
	rel string,
	exception canonicalBlockException,
) (physicalLineRange, bool) {
	if rel != exception.Path {
		return physicalLineRange{}, false
	}
	marker := []byte(exception.Marker + "\n")
	start := bytes.Index(raw, marker)
	if start < 0 || bytes.Index(raw[start+len(marker):], marker) >= 0 {
		return physicalLineRange{}, false
	}
	relativeEnd := bytes.Index(raw[start:], []byte("\n```\n"))
	if relativeEnd < 0 {
		return physicalLineRange{}, false
	}
	end := start + relativeEnd + 1
	payload := raw[start:end]
	sum := sha256.Sum256(payload)
	if hex.EncodeToString(sum[:]) != exception.SHA256 {
		return physicalLineRange{}, false
	}
	first := bytes.Count(raw[:start], []byte("\n")) + 1
	lineCount := bytes.Count(payload, []byte("\n"))
	if lineCount == 0 {
		return physicalLineRange{}, false
	}
	return physicalLineRange{First: first, Last: first + lineCount - 1}, true
}

func isIgnoreNextLineDirective(line string) bool {
	return strings.TrimSpace(line) == ignoreNextLineDirective
}

func shouldSkipDir(rel, name string, cfg lineConfig) bool {
	if rel == "." || rel == "" {
		return false
	}
	if cfg.ExcludeDirs[name] {
		return true
	}
	return shouldSkipPath(rel, cfg)
}

func shouldSkipPath(rel string, cfg lineConfig) bool {
	for _, excluded := range cfg.ExcludePaths {
		if rel == excluded || strings.HasPrefix(rel, excluded+"/") {
			return true
		}
	}
	return false
}

func isMaintainedFile(rel string, cfg lineConfig) bool {
	if isGeneratedHistoricalMachineSnapshot(rel) {
		if cfg.Authority == nil {
			return false
		}
		if strings.HasSuffix(rel, ".v1.json") {
			return true
		}
		if _, ok := cfg.Authority.wholeFiles[rel]; ok {
			return true
		}
		return cfg.Authority.machineArtifacts != nil &&
			cfg.Authority.machineArtifacts.IsRegisteredPath(rel)
	}
	lower := strings.ToLower(rel)
	for _, suffix := range cfg.SkipSuffixes {
		if strings.HasSuffix(lower, suffix) {
			return false
		}
	}
	return cfg.Extensions[strings.ToLower(filepath.Ext(rel))]
}

func isGeneratedHistoricalMachineSnapshot(rel string) bool {
	return rel == "docs/release/v1_0/rust-repair-corpus.v1.json" ||
		generatedRoadmapSnapshotPattern.MatchString(rel)
}

func isAutomaticException(line, rel string, inFence bool, cfg lineConfig) bool {
	if urlPattern.MatchString(line) {
		return true
	}
	if checksumPattern.MatchString(line) {
		return true
	}
	if isMarkdownTableSeparator(line) {
		return true
	}
	if cfg.IgnoreMarkdownFences && isMarkdownFile(rel) && inFence {
		return true
	}
	return false
}

func isMarkdownFile(rel string) bool {
	return strings.EqualFold(filepath.Ext(rel), ".md")
}

func isFenceMarker(line string) bool {
	trimmed := strings.TrimSpace(line)
	return strings.HasPrefix(trimmed, "```") || strings.HasPrefix(trimmed, "~~~")
}

func isMarkdownTableSeparator(line string) bool {
	trimmed := strings.TrimSpace(line)
	if !strings.Contains(trimmed, "|") || !strings.Contains(trimmed, "-") {
		return false
	}
	withoutAllowed := strings.Map(func(r rune) rune {
		switch r {
		case '|', '-', ':', ' ':
			return -1
		default:
			return r
		}
	}, trimmed)
	return withoutAllowed == ""
}

func violationsAboveBaseline(
	violations []lineViolation,
	baseline *lineBaselineFile,
) []lineViolation {
	if baseline == nil {
		return violations
	}
	allowed := map[string]bool{}
	for _, allowance := range baseline.Allowances {
		allowed[baselineKey(allowance.Path, allowance.LineHash)] = true
	}
	var out []lineViolation
	for _, violation := range violations {
		if !allowed[baselineKey(violation.Path, violation.LineHash)] {
			out = append(out, violation)
		}
	}
	return out
}

func buildBaseline(cfg lineConfig, violations []lineViolation) lineBaselineFile {
	allowances := make([]baselineAllowance, 0, len(violations))
	for _, violation := range violations {
		allowances = append(allowances, baselineAllowance{
			Path:     violation.Path,
			LineHash: violation.LineHash,
			Length:   violation.Length,
			Reason:   "existing debt",
		})
	}
	sort.Slice(allowances, func(i, j int) bool {
		if allowances[i].Path != allowances[j].Path {
			return allowances[i].Path < allowances[j].Path
		}
		return allowances[i].LineHash < allowances[j].LineHash
	})
	return lineBaselineFile{
		Schema:     baselineSchema,
		Max:        cfg.Max,
		Allowances: allowances,
	}
}

func readBaseline(path string) (lineBaselineFile, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return lineBaselineFile{}, fmt.Errorf("read baseline: %w", err)
	}
	var baseline lineBaselineFile
	if err := strictjson.DecodeExtensible(raw, &baseline, strictjson.DefaultLimits()); err != nil {
		return lineBaselineFile{}, fmt.Errorf("parse baseline: %w", err)
	}
	if baseline.Schema != baselineSchema {
		return lineBaselineFile{}, fmt.Errorf(
			"baseline schema = %q, want %q",
			baseline.Schema,
			baselineSchema,
		)
	}
	if baseline.Allowances == nil {
		baseline.Allowances = []baselineAllowance{}
	}
	return baseline, nil
}

func writeBaseline(path string, baseline lineBaselineFile) error {
	raw, err := json.MarshalIndent(baseline, "", "  ")
	if err != nil {
		return err
	}
	raw = append(raw, '\n')
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, raw, 0o644)
}

func writeJSONReport(w io.Writer, report lineReport) {
	encoder := json.NewEncoder(w)
	encoder.SetIndent("", "  ")
	_ = encoder.Encode(report)
}

func printViolations(w io.Writer, violations []lineViolation, usingBaseline bool) {
	if usingBaseline {
		fmt.Fprintln(w, "line length violations above baseline:")
	} else {
		fmt.Fprintln(w, "line length violations:")
	}
	for _, violation := range violations {
		fmt.Fprintf(
			w,
			"- %s:%d: line is %d chars, max %d\n",
			violation.Path,
			violation.Line,
			violation.Length,
			violation.Max,
		)
	}
}

func hashLine(line string) string {
	sum := sha256.Sum256([]byte(strings.TrimSuffix(line, "\r")))
	return "sha256:" + hex.EncodeToString(sum[:])
}

func hashLineBytes(line []byte) string {
	sum := sha256.Sum256(bytes.TrimSuffix(line, []byte{'\r'}))
	return "sha256:" + hex.EncodeToString(sum[:])
}

func baselineKey(path, hash string) string {
	return path + "\x00" + hash
}

func baselineAllowanceCount(baseline *lineBaselineFile) int {
	if baseline == nil {
		return 0
	}
	return len(baseline.Allowances)
}

func sortViolations(violations []lineViolation) {
	sort.Slice(violations, func(i, j int) bool {
		if violations[i].Path != violations[j].Path {
			return violations[i].Path < violations[j].Path
		}
		return violations[i].Line < violations[j].Line
	})
}

func splitCSV(raw string) []string {
	var values []string
	for _, part := range strings.Split(raw, ",") {
		trimmed := strings.TrimSpace(part)
		if trimmed != "" {
			values = append(values, trimmed)
		}
	}
	return values
}

func extensionSet(values []string) map[string]bool {
	out := map[string]bool{}
	for _, value := range values {
		ext := strings.ToLower(strings.TrimSpace(value))
		if ext == "" {
			continue
		}
		if !strings.HasPrefix(ext, ".") {
			ext = "." + ext
		}
		out[ext] = true
	}
	return out
}

func stringSet(values []string) map[string]bool {
	out := map[string]bool{}
	for _, value := range values {
		if value != "" {
			out[value] = true
		}
	}
	return out
}

func normalizePaths(values []string) []string {
	var out []string
	for _, value := range values {
		normalized := normalizeRelativePath(value)
		if normalized != "" {
			out = append(out, normalized)
		}
	}
	sort.Strings(out)
	return out
}

func normalizeRelativePath(path string) string {
	normalized := filepath.ToSlash(filepath.Clean(path))
	if normalized == "." {
		return "."
	}
	normalized = strings.TrimPrefix(normalized, "./")
	return strings.Trim(normalized, "/")
}
