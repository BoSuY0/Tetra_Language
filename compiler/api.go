// Package compiler provides the stable compiler API.
// The driver owns compilation and tooling.
package compiler

import (
	"context"
	"regexp"
	"tetra_language/compiler/driver"
	"tetra_language/compiler/driver/buildreports"
	"tetra_language/compiler/frontend/module"
	"tetra_language/compiler/frontend/syntax"
	"tetra_language/compiler/ir/rangeproof"
	"tetra_language/compiler/link/format/elf"
	"tetra_language/compiler/link/format/macho"
	"tetra_language/compiler/link/format/pe"
	"tetra_language/compiler/sema/semantics"
)

type EmitMode = driver.EmitMode

const EmitExe = driver.EmitExe
const EmitObject = driver.EmitObject
const EmitLibrary = driver.EmitLibrary
const EmitNativeObject = driver.EmitNativeObject
const EmitBinary = driver.EmitBinary
const EmitStaticLib = driver.EmitStaticLib
const EmitSharedLib = driver.EmitSharedLib

type RuntimeMode = driver.RuntimeMode

const RuntimeAuto = driver.RuntimeAuto
const RuntimeSelfHost = driver.RuntimeSelfHost
const RuntimeBuiltin = driver.RuntimeBuiltin

type BuildOptions = driver.BuildOptions
type OptimizationLevel = driver.OptimizationLevel

const OptimizeNone = driver.OptimizeNone
const OptimizeBasic = driver.OptimizeBasic
const OptimizeRelease = driver.OptimizeRelease
const OptimizeAggressive = driver.OptimizeAggressive
const OptimizeSize = driver.OptimizeSize

type MemoryRuntimePolicy = driver.MemoryRuntimePolicy

const MemoryRuntimeAuto = driver.MemoryRuntimeAuto
const MemoryRuntimeLegacy = driver.MemoryRuntimeLegacy
const MemoryRuntimeV2 = driver.MemoryRuntimeV2
const MemoryRuntimeNone = driver.MemoryRuntimeNone

type BuildStats = driver.BuildStats
type ABICheck = driver.ABICheck

func RunTargetABIChecks(targetName string) ([]ABICheck, error) {
	return driver.RunTargetABIChecks(targetName)
}

type ABIVerificationReport = driver.ABIVerificationReport
type ABIVerificationTargetRow = driver.ABIVerificationTargetRow
type ABIVerificationTaskRow = driver.ABIVerificationTaskRow

func BuildP21ABIVerificationReport() ABIVerificationReport {
	return driver.BuildP21ABIVerificationReport()
}

func ValidateP21ABIVerificationReport(report ABIVerificationReport) error {
	return driver.ValidateP21ABIVerificationReport(report)
}

type AtomicStressCheck = driver.AtomicStressCheck

func RunTargetAtomicStressChecks(targetName string) ([]AtomicStressCheck, error) {
	return driver.RunTargetAtomicStressChecks(targetName)
}

type CompatibilityStabilityV1ID = driver.CompatibilityStabilityV1ID

const CompatibilityStableDiagnosticCodes = driver.CompatibilityStableDiagnosticCodes
const CompatibilityVersionedReportSchemas = driver.CompatibilityVersionedReportSchemas
const CompatibilityManifestChecks = driver.CompatibilityManifestChecks
const CompatibilityBreakingChangeMigrationGuide = driver.CompatibilityBreakingChangeMigrationGuide
const CompatibilityDeprecationPolicy = driver.CompatibilityDeprecationPolicy

type CompatibilityStabilityV1Report = driver.CompatibilityStabilityV1Report
type CompatibilityStabilityV1Row = driver.CompatibilityStabilityV1Row
type CompatibilityStabilityArtifact = driver.CompatibilityStabilityArtifact
type CompatibilityStabilityV1Witness = driver.CompatibilityStabilityV1Witness

func BuildP24CompatibilityStabilityV1Report() (CompatibilityStabilityV1Report, error) {
	return driver.BuildP24CompatibilityStabilityV1Report()
}

func ValidateP24CompatibilityStabilityV1Report(report CompatibilityStabilityV1Report) error {
	return driver.ValidateP24CompatibilityStabilityV1Report(report)
}

type FeatureSurfaceAuditCategory = driver.FeatureSurfaceAuditCategory

const FeatureSurfaceFirstClassCallables = driver.FeatureSurfaceFirstClassCallables
const FeatureSurfaceClosures = driver.FeatureSurfaceClosures
const FeatureSurfaceProtocolsTraitObjects = driver.FeatureSurfaceProtocolsTraitObjects
const FeatureSurfaceRuntimeGenerics = driver.FeatureSurfaceRuntimeGenerics
const FeatureSurfaceAdvancedEnumsPatternMatching = driver.FeatureSurfaceAdvancedEnumsPatternMatching
const FeatureSurfaceAsyncTypedErrors = driver.FeatureSurfaceAsyncTypedErrors
const FeatureSurfaceStructuredConcurrency = driver.FeatureSurfaceStructuredConcurrency
const FeatureSurfaceModulesPackages = driver.FeatureSurfaceModulesPackages
const FeatureSurfaceMacrosMetaprogramming = driver.FeatureSurfaceMacrosMetaprogramming
const FeatureSurfaceUISurface = driver.FeatureSurfaceUISurface
const FeatureSurfaceEcoCapsules = driver.FeatureSurfaceEcoCapsules

type FeatureSurfaceAuditReport = driver.FeatureSurfaceAuditReport
type FeatureSurfaceAuditRow = driver.FeatureSurfaceAuditRow

func BuildP22FeatureSurfaceAudit() FeatureSurfaceAuditReport {
	return driver.BuildP22FeatureSurfaceAudit()
}

func ValidateP22FeatureSurfaceAudit(report FeatureSurfaceAuditReport) error {
	return driver.ValidateP22FeatureSurfaceAudit(report)
}

type FirstClassCallableCoverageID = driver.FirstClassCallableCoverageID

const FirstClassCallableFnPtrFastPath = driver.FirstClassCallableFnPtrFastPath
const FirstClassCallableFatHandle = driver.FirstClassCallableFatHandle
const FirstClassCallableCaptureSafetyClassifier = driver.FirstClassCallableCaptureSafetyClassifier
const FirstClassCallableMutableCaptureDiagnostics = driver.FirstClassCallableMutableCaptureDiagnostics
const FirstClassCallableResourceThreadDiagnostics = driver.FirstClassCallableResourceThreadDiagnostics
const FirstClassCallableFixedABIWidth = driver.FirstClassCallableFixedABIWidth
const FirstClassCallableInterfaceMetadata = driver.FirstClassCallableInterfaceMetadata
const FirstClassCallableStorageCallbackPaths = driver.FirstClassCallableStorageCallbackPaths

type FirstClassCallableCoverageReport = driver.FirstClassCallableCoverageReport
type FirstClassCallableCoverageRow = driver.FirstClassCallableCoverageRow
type FirstClassCallableABIWitness = driver.FirstClassCallableABIWitness

func BuildP22FirstClassCallableCoverage() (FirstClassCallableCoverageReport, error) {
	return driver.BuildP22FirstClassCallableCoverage()
}

func ValidateP22FirstClassCallableCoverage(report FirstClassCallableCoverageReport) error {
	return driver.ValidateP22FirstClassCallableCoverage(report)
}

type FormalCoreV1ID = driver.FormalCoreV1ID

const FormalCoreV1Values = driver.FormalCoreV1Values
const FormalCoreV1BorrowsOwnedCopy = driver.FormalCoreV1BorrowsOwnedCopy
const FormalCoreV1ProvenanceRegions = driver.FormalCoreV1ProvenanceRegions
const FormalCoreV1BoundsProofIDSemantics = driver.FormalCoreV1BoundsProofIDSemantics
const FormalCoreV1AllocationLengthContract = driver.FormalCoreV1AllocationLengthContract
const FormalCoreV1AllocationIntentLowering = driver.FormalCoreV1AllocationIntentLowering
const FormalCoreV1RawPointerBoundsMetadata = driver.FormalCoreV1RawPointerBoundsMetadata
const FormalCoreV1CheckEliminationValidity = driver.FormalCoreV1CheckEliminationValidity

type FormalCoreV1Report = driver.FormalCoreV1Report
type FormalCoreV1Row = driver.FormalCoreV1Row
type FormalCoreV1Witness = driver.FormalCoreV1Witness

func BuildP23FormalCoreV1Report() (FormalCoreV1Report, error) {
	return driver.BuildP23FormalCoreV1Report()
}

func ValidateP23FormalCoreV1Report(report FormalCoreV1Report) error {
	return driver.ValidateP23FormalCoreV1Report(report)
}

type FuzzPropertyDifferentialID = driver.FuzzPropertyDifferentialID

const FuzzPropertyDifferentialParserCheckerGeneratedPrograms = driver.FuzzPropertyDifferentialParserCheckerGeneratedPrograms
const FuzzPropertyDifferentialPLIRLoweringVerifierPipeline = driver.FuzzPropertyDifferentialPLIRLoweringVerifierPipeline
const FuzzPropertyDifferentialBackendMatrixExpansion = driver.FuzzPropertyDifferentialBackendMatrixExpansion
const FuzzPropertyDifferentialNativeBackendBoundary = driver.FuzzPropertyDifferentialNativeBackendBoundary
const FuzzPropertyDifferentialRuntimeAllocatorProperties = driver.FuzzPropertyDifferentialRuntimeAllocatorProperties
const FuzzPropertyDifferentialActorTransferStressBoundary = driver.FuzzPropertyDifferentialActorTransferStressBoundary
const FuzzPropertyDifferentialFuzzNightlySummaryGate = driver.FuzzPropertyDifferentialFuzzNightlySummaryGate
const FuzzPropertyDifferentialReducerFailureArtifacts = driver.FuzzPropertyDifferentialReducerFailureArtifacts

type FuzzPropertyDifferentialReport = driver.FuzzPropertyDifferentialReport
type FuzzPropertyDifferentialRow = driver.FuzzPropertyDifferentialRow
type FuzzPropertyDifferentialWitness = driver.FuzzPropertyDifferentialWitness

func BuildP23FuzzPropertyDifferentialReport() (FuzzPropertyDifferentialReport, error) {
	return driver.BuildP23FuzzPropertyDifferentialReport()
}

func ValidateP23FuzzPropertyDifferentialReport(report FuzzPropertyDifferentialReport) error {
	return driver.ValidateP23FuzzPropertyDifferentialReport(report)
}

type FuzzCheck = driver.FuzzCheck

func RunTargetFuzzChecks(targetName string) ([]FuzzCheck, error) {
	return driver.RunTargetFuzzChecks(targetName)
}

const MemoryFuzzOracleSchemaV1 = driver.MemoryFuzzOracleSchemaV1
const MemoryFuzzOracleScopeMPC15 = driver.MemoryFuzzOracleScopeMPC15

type MemoryFuzzOracleCategory = driver.MemoryFuzzOracleCategory

const MemoryFuzzOracleCheckerRejectExpected = driver.MemoryFuzzOracleCheckerRejectExpected
const MemoryFuzzOracleRuntimeTrapExpected = driver.MemoryFuzzOracleRuntimeTrapExpected
const MemoryFuzzOracleReferenceOutputExpected = driver.MemoryFuzzOracleReferenceOutputExpected
const MemoryFuzzOracleCompilerCrashBug = driver.MemoryFuzzOracleCompilerCrashBug
const MemoryFuzzOracleMiscompileBug = driver.MemoryFuzzOracleMiscompileBug
const MemoryFuzzOracleUnsafeUnknownOptimizedAsSafeBug = driver.MemoryFuzzOracleUnsafeUnknownOptimizedAsSafeBug
const MemoryFuzzOracleReportValidationFailureBug = driver.MemoryFuzzOracleReportValidationFailureBug

type MemoryFuzzOracleResult = driver.MemoryFuzzOracleResult

const MemoryFuzzOraclePass = driver.MemoryFuzzOraclePass
const MemoryFuzzOracleFail = driver.MemoryFuzzOracleFail
const MemoryFuzzOracleBug = driver.MemoryFuzzOracleBug

type MemoryFuzzTier = driver.MemoryFuzzTier

const MemoryFuzzTier1ShortCI = driver.MemoryFuzzTier1ShortCI
const MemoryFuzzTier2Nightly = driver.MemoryFuzzTier2Nightly
const MemoryFuzzTier3ReleaseFocused = driver.MemoryFuzzTier3ReleaseFocused

type MemoryFuzzInvariantID = driver.MemoryFuzzInvariantID

const MemoryFuzzInvariantNoSafeMetadataMutation = driver.MemoryFuzzInvariantNoSafeMetadataMutation
const MemoryFuzzInvariantNoBorrowedEscape = driver.MemoryFuzzInvariantNoBorrowedEscape
const MemoryFuzzInvariantNoUnsafeUnknownToSafeKnown = driver.MemoryFuzzInvariantNoUnsafeUnknownToSafeKnown
const MemoryFuzzInvariantNoBoundsRemovalWithoutProofID = driver.MemoryFuzzInvariantNoBoundsRemovalWithoutProofID
const MemoryFuzzInvariantNoStackRegionStorageWhenEscaped = driver.MemoryFuzzInvariantNoStackRegionStorageWhenEscaped
const MemoryFuzzInvariantReportsValidateAgainstFactGraph = driver.MemoryFuzzInvariantReportsValidateAgainstFactGraph
const MemoryFuzzInvariantReportsPreserveMemoryCostModel = driver.MemoryFuzzInvariantReportsPreserveMemoryCostModel

type MemoryFuzzGeneratorSurfaceTier = driver.MemoryFuzzGeneratorSurfaceTier

const MemoryFuzzGeneratorTier1SupportedNow = driver.MemoryFuzzGeneratorTier1SupportedNow
const MemoryFuzzGeneratorTier2SupportedNarrow = driver.MemoryFuzzGeneratorTier2SupportedNarrow
const MemoryFuzzGeneratorTier3ConservativeRejected = driver.MemoryFuzzGeneratorTier3ConservativeRejected
const MemoryFuzzGeneratorTier4Future = driver.MemoryFuzzGeneratorTier4Future

type MemoryFuzzRequirementID = driver.MemoryFuzzRequirementID

const MemoryFuzzRequirementTier1V0V11Coverage = driver.MemoryFuzzRequirementTier1V0V11Coverage
const MemoryFuzzRequirementCrashMiscompileArtifacts = driver.MemoryFuzzRequirementCrashMiscompileArtifacts
const MemoryFuzzRequirementBlockingMemoryFailures = driver.MemoryFuzzRequirementBlockingMemoryFailures
const MemoryFuzzRequirementTier2NightlySeedTriage = driver.MemoryFuzzRequirementTier2NightlySeedTriage
const MemoryFuzzRequirementTier3ReleasePassOrClassify = driver.MemoryFuzzRequirementTier3ReleasePassOrClassify

type MemoryFuzzBlockingCaseID = driver.MemoryFuzzBlockingCaseID

const MemoryFuzzBlockingUnsafeUnknownOptimizedAsSafe = driver.MemoryFuzzBlockingUnsafeUnknownOptimizedAsSafe
const MemoryFuzzBlockingBoundsCheckWithoutProofID = driver.MemoryFuzzBlockingBoundsCheckWithoutProofID
const MemoryFuzzBlockingTrustedStorageUnderEscape = driver.MemoryFuzzBlockingTrustedStorageUnderEscape
const MemoryFuzzBlockingReportValidationFailure = driver.MemoryFuzzBlockingReportValidationFailure

type MemoryFuzzObservation = driver.MemoryFuzzObservation
type MemoryFuzzOracleReport = driver.MemoryFuzzOracleReport
type MemoryFuzzRequirementRow = driver.MemoryFuzzRequirementRow
type MemoryFuzzSliceCoverageRow = driver.MemoryFuzzSliceCoverageRow
type MemoryFuzzOracleRow = driver.MemoryFuzzOracleRow
type MemoryFuzzInvariantRow = driver.MemoryFuzzInvariantRow
type MemoryFuzzGeneratorSurfaceRow = driver.MemoryFuzzGeneratorSurfaceRow
type MemoryFuzzBlockingCaseRow = driver.MemoryFuzzBlockingCaseRow
type MemoryFuzzTierPolicyRow = driver.MemoryFuzzTierPolicyRow
type MemoryFuzzArtifact = driver.MemoryFuzzArtifact

func ClassifyMemoryFuzzOracleObservation(
	category MemoryFuzzOracleCategory,
	obs MemoryFuzzObservation,
) MemoryFuzzOracleResult {
	return driver.ClassifyMemoryFuzzOracleObservation(category, obs)
}

func BuildMemoryFuzzOracleReport() (MemoryFuzzOracleReport, error) {
	return driver.BuildMemoryFuzzOracleReport()
}

func ValidateMemoryFuzzOracleReport(report MemoryFuzzOracleReport) error {
	return driver.ValidateMemoryFuzzOracleReport(report)
}

type ProtocolTraitObjectDecisionID = driver.ProtocolTraitObjectDecisionID

const ProtocolTraitStaticConformanceFastPath = driver.ProtocolTraitStaticConformanceFastPath
const ProtocolTraitStaticProtocolBoundGenerics = driver.ProtocolTraitStaticProtocolBoundGenerics
const ProtocolTraitRuntimeExistentialDecision = driver.ProtocolTraitRuntimeExistentialDecision
const ProtocolTraitExplicitDynamicDispatchGate = driver.ProtocolTraitExplicitDynamicDispatchGate
const ProtocolTraitSpecializationStaticAbstraction = driver.ProtocolTraitSpecializationStaticAbstraction
const ProtocolTraitWitnessTableBoundary = driver.ProtocolTraitWitnessTableBoundary
const ProtocolTraitTraitObjectBoundary = driver.ProtocolTraitTraitObjectBoundary
const ProtocolTraitRegistryDocsAlignment = driver.ProtocolTraitRegistryDocsAlignment

type ProtocolTraitObjectDecisionReport = driver.ProtocolTraitObjectDecisionReport
type ProtocolTraitObjectDecisionRow = driver.ProtocolTraitObjectDecisionRow
type ProtocolTraitObjectWitness = driver.ProtocolTraitObjectWitness

func BuildP22ProtocolTraitObjectDecision() (ProtocolTraitObjectDecisionReport, error) {
	return driver.BuildP22ProtocolTraitObjectDecision()
}

func ValidateP22ProtocolTraitObjectDecision(report ProtocolTraitObjectDecisionReport) error {
	return driver.ValidateP22ProtocolTraitObjectDecision(report)
}

type RuntimeHardeningV1ID = driver.RuntimeHardeningV1ID

const RuntimeHardeningDeterministicTraps = driver.RuntimeHardeningDeterministicTraps
const RuntimeHardeningOOMPolicy = driver.RuntimeHardeningOOMPolicy
const RuntimeHardeningStackOverflowGuard = driver.RuntimeHardeningStackOverflowGuard
const RuntimeHardeningIntegerOverflowSemantics = driver.RuntimeHardeningIntegerOverflowSemantics
const RuntimeHardeningAllocatorCorruptionInstrumentation = driver.RuntimeHardeningAllocatorCorruptionInstrumentation
const RuntimeHardeningRegionUseAfterFreeInstrumentation = driver.RuntimeHardeningRegionUseAfterFreeInstrumentation
const RuntimeHardeningActorMailboxOverflowPolicy = driver.RuntimeHardeningActorMailboxOverflowPolicy
const RuntimeHardeningNetworkParserLimits = driver.RuntimeHardeningNetworkParserLimits

type RuntimeHardeningV1Report = driver.RuntimeHardeningV1Report
type RuntimeHardeningV1Row = driver.RuntimeHardeningV1Row
type RuntimeHardeningArtifact = driver.RuntimeHardeningArtifact
type RuntimeHardeningV1Witness = driver.RuntimeHardeningV1Witness

func BuildP24RuntimeHardeningV1Report() (RuntimeHardeningV1Report, error) {
	return driver.BuildP24RuntimeHardeningV1Report()
}

func ValidateP24RuntimeHardeningV1Report(report RuntimeHardeningV1Report) error {
	return driver.ValidateP24RuntimeHardeningV1Report(report)
}

type SecurityReviewGateV1ID = driver.SecurityReviewGateV1ID

const SecurityReviewUnsafeAPISurface = driver.SecurityReviewUnsafeAPISurface
const SecurityReviewCapabilitySurface = driver.SecurityReviewCapabilitySurface
const SecurityReviewMemoryAllocator = driver.SecurityReviewMemoryAllocator
const SecurityReviewNetworkRuntime = driver.SecurityReviewNetworkRuntime
const SecurityReviewActorRuntime = driver.SecurityReviewActorRuntime
const SecurityReviewDBProtocol = driver.SecurityReviewDBProtocol
const SecurityReviewPackageEcoSystem = driver.SecurityReviewPackageEcoSystem
const SecurityReviewBuildScripts = driver.SecurityReviewBuildScripts
const SecurityReviewSupplyChain = driver.SecurityReviewSupplyChain
const SecurityReviewArtifactSet = driver.SecurityReviewArtifactSet

type SecurityReviewGateV1Report = driver.SecurityReviewGateV1Report
type SecurityReviewGateV1Row = driver.SecurityReviewGateV1Row
type SecurityReviewArtifact = driver.SecurityReviewArtifact
type SecurityReviewGateV1Witness = driver.SecurityReviewGateV1Witness

func BuildP24SecurityReviewGateV1Report() (SecurityReviewGateV1Report, error) {
	return driver.BuildP24SecurityReviewGateV1Report()
}

func ValidateP24SecurityReviewGateV1Report(report SecurityReviewGateV1Report) error {
	return driver.ValidateP24SecurityReviewGateV1Report(report)
}

type SelfHostingGateV1ID = driver.SelfHostingGateV1ID

const SelfHostingGateSubsetDefinition = driver.SelfHostingGateSubsetDefinition
const SelfHostingGateSmallComponentCompile = driver.SelfHostingGateSmallComponentCompile
const SelfHostingGateOutputComparison = driver.SelfHostingGateOutputComparison
const SelfHostingGateRegisterBackend = driver.SelfHostingGateRegisterBackend
const SelfHostingGateOptimizerValidation = driver.SelfHostingGateOptimizerValidation
const SelfHostingGateAllocatorRuntime = driver.SelfHostingGateAllocatorRuntime
const SelfHostingGateStdlibSufficiency = driver.SelfHostingGateStdlibSufficiency
const SelfHostingGateDeterministicBootstrap = driver.SelfHostingGateDeterministicBootstrap
const SelfHostingGateCrossPlatformBootstrap = driver.SelfHostingGateCrossPlatformBootstrap
const SelfHostingGateNoSelfHostingClaim = driver.SelfHostingGateNoSelfHostingClaim

type SelfHostingGateV1Report = driver.SelfHostingGateV1Report
type SelfHostingGateV1Row = driver.SelfHostingGateV1Row
type SelfHostingGateV1Witness = driver.SelfHostingGateV1Witness

func BuildP23SelfHostingGateV1Report() (SelfHostingGateV1Report, error) {
	return driver.BuildP23SelfHostingGateV1Report()
}

func ValidateP23SelfHostingGateV1Report(report SelfHostingGateV1Report) error {
	return driver.ValidateP23SelfHostingGateV1Report(report)
}

type TranslationValidationV2ID = driver.TranslationValidationV2ID

const TranslationValidationV2RegisteredPasses = driver.TranslationValidationV2RegisteredPasses
const TranslationValidationV2SymbolicScalar = driver.TranslationValidationV2SymbolicScalar
const TranslationValidationV2MemoryEquivalence = driver.TranslationValidationV2MemoryEquivalence
const TranslationValidationV2BoundsProofPreservation = driver.TranslationValidationV2BoundsProofPreservation
const TranslationValidationV2AllocationPlanPreservation = driver.TranslationValidationV2AllocationPlanPreservation
const TranslationValidationV2MachineCheckableHashes = driver.TranslationValidationV2MachineCheckableHashes

type TranslationValidationV2Report = driver.TranslationValidationV2Report
type TranslationValidationV2Row = driver.TranslationValidationV2Row
type TranslationValidationV2Witness = driver.TranslationValidationV2Witness

func BuildP23TranslationValidationV2() (TranslationValidationV2Report, error) {
	return driver.BuildP23TranslationValidationV2()
}

func ValidateP23TranslationValidationV2(report TranslationValidationV2Report) error {
	return driver.ValidateP23TranslationValidationV2(report)
}

type Program = driver.Program
type FileAST = driver.FileAST
type CheckedProgram = driver.CheckedProgram

func ProveModule(p *CheckedProgram, module string) (int, error) {
	return rangeproof.ProveModule(p, module)
}

type StaticSurfaceAppConvention = driver.StaticSurfaceAppConvention
type IRProgram = driver.IRProgram
type IRFunc = driver.IRFunc
type PLIRProgram = driver.PLIRProgram
type UILoweredBundle = driver.UILoweredBundle
type UIToolkitBundle = driver.UIToolkitBundle
type Object = driver.Object
type Symbol = driver.Symbol
type Reloc = driver.Reloc
type RelocKind = driver.RelocKind
type World = driver.World
type WorldOptions = driver.WorldOptions
type Capsule = module.Capsule

func ScopedPermission(name string) (string, error) {
	return module.ScopedPermission(name)
}

func CoversPermission(grants []string, request string) bool {
	return module.Covers(grants, request)
}

type ModuleRoot = driver.ModuleRoot
type CheckOptions = driver.CheckOptions

const RelocCallRel32 = driver.RelocCallRel32
const RelocIATDisp32 = driver.RelocIATDisp32
const RelocRDataDisp32 = driver.RelocRDataDisp32
const RelocDataDisp32 = driver.RelocDataDisp32
const RelocFuncAddrDisp32 = driver.RelocFuncAddrDisp32
const RelocDataAbs32 = driver.RelocDataAbs32
const RelocFuncAddrAbs32 = driver.RelocFuncAddrAbs32

func Parse(src []byte) (*Program, error) {
	return driver.Parse(src)
}

func ParseFile(src []byte, filename string) (*FileAST, error) {
	return driver.ParseFile(src, filename)
}

func CompileSurfaceSVGPathBlob(src []byte) ([]byte, error) {
	return driver.CompileSurfaceSVGPathBlob(src)
}

func NormalizeFlowForMigration(src []byte, filename string) ([]byte, error) {
	return driver.NormalizeFlowForMigration(src, filename)
}

func LoadWorld(entryPath string) (*World, error) {
	return driver.LoadWorld(entryPath)
}

func LoadWorldOpt(entryPath string, opt WorldOptions) (*World, error) {
	return driver.LoadWorldOpt(entryPath, opt)
}

func Check(prog *Program) (*CheckedProgram, error) {
	return driver.Check(prog)
}

func CheckWorld(world *World) (*CheckedProgram, error) {
	return driver.CheckWorld(world)
}

func CheckWorldOpt(world *World, opt CheckOptions) (*CheckedProgram, error) {
	return driver.CheckWorldOpt(world, opt)
}

func Lower(checked *CheckedProgram) (*IRProgram, error) {
	return driver.Lower(checked)
}

func BuildPLIR(checked *CheckedProgram) (*PLIRProgram, error) {
	return driver.BuildPLIR(checked)
}

func FormatPLIR(prog *PLIRProgram) string {
	return driver.FormatPLIR(prog)
}

func LowerModule(checked *CheckedProgram, module string) ([]IRFunc, error) {
	return driver.LowerModule(checked, module)
}

func LowerModules(checked *CheckedProgram) (map[string][]IRFunc, error) {
	return driver.LowerModules(checked)
}

func LowerUI(checked *CheckedProgram) (*UILoweredBundle, error) {
	return driver.LowerUI(checked)
}

func LowerUIToolkit(bundle *UILoweredBundle) (*UIToolkitBundle, error) {
	return driver.LowerUIToolkit(bundle)
}

func VerifyIRProgram(prog *IRProgram) error {
	return driver.VerifyIRProgram(prog)
}

func VerifyIRFunc(fn IRFunc) error {
	return driver.VerifyIRFunc(fn)
}

func CodegenObjectLinuxX64(funcs []IRFunc) (*Object, error) {
	return driver.CodegenObjectLinuxX64(funcs)
}

func CodegenObjectLinuxX86(funcs []IRFunc) (*Object, error) {
	return driver.CodegenObjectLinuxX86(funcs)
}

func CodegenObjectWindowsX64(funcs []IRFunc) (*Object, error) {
	return driver.CodegenObjectWindowsX64(funcs)
}

func CodegenObjectMacOSX64(funcs []IRFunc) (*Object, error) {
	return driver.CodegenObjectMacOSX64(funcs)
}

func LinkLinuxX64(objects []*Object, mainName string) (*elf.Image, error) {
	return driver.LinkLinuxX64(objects, mainName)
}

func LinkLinuxX32(objects []*Object, mainName string) (*elf.Image, error) {
	return driver.LinkLinuxX32(objects, mainName)
}

func LinkLinuxX86(objects []*Object, mainName string) (*elf.Image, error) {
	return driver.LinkLinuxX86(objects, mainName)
}

func LinkWindowsX64(objects []*Object, mainName string) (*pe.PEImage, error) {
	return driver.LinkWindowsX64(objects, mainName)
}

func LinkMacOSX64(objects []*Object, mainName string) (*macho.MachOImage, error) {
	return driver.LinkMacOSX64(objects, mainName)
}

func WriteELF64LinuxX64(path string, img *elf.Image) error {
	return driver.WriteELF64LinuxX64(path, img)
}

func WriteELF32LinuxX32(path string, img *elf.Image) error {
	return driver.WriteELF32LinuxX32(path, img)
}

func WriteELF32LinuxX86(path string, img *elf.Image) error {
	return driver.WriteELF32LinuxX86(path, img)
}

func WritePE64WindowsX64(path string, img *pe.PEImage) error {
	return driver.WritePE64WindowsX64(path, img)
}

func WriteMachO64MacOSX64(path string, img *macho.MachOImage) error {
	return driver.WriteMachO64MacOSX64(path, img)
}

func ReadObject(path string) (*Object, error) {
	return driver.ReadObject(path)
}

func WriteObject(path string, obj *Object) error {
	return driver.WriteObject(path, obj)
}

func BuildFile(inputPath, outputPath, target string) error {
	return driver.BuildFile(inputPath, outputPath, target)
}

func BuildFileWithStats(inputPath, outputPath, target string) (*BuildStats, error) {
	return driver.BuildFileWithStats(inputPath, outputPath, target)
}

func BuildFileWithStatsOpt(
	inputPath, outputPath, target string,
	opt BuildOptions,
) (*BuildStats, error) {
	return driver.BuildFileWithStatsOpt(inputPath, outputPath, target, opt)
}

type Diagnostic = driver.Diagnostic

const DiagnosticCodeParse = driver.DiagnosticCodeParse
const DiagnosticCodeSemantic = driver.DiagnosticCodeSemantic
const DiagnosticCodeSafetyOwnership = driver.DiagnosticCodeSafetyOwnership
const DiagnosticCodeSafetyLifetime = driver.DiagnosticCodeSafetyLifetime
const DiagnosticCodeSafetyEffect = driver.DiagnosticCodeSafetyEffect
const DiagnosticCodeSafetyPrivacy = driver.DiagnosticCodeSafetyPrivacy
const DiagnosticCodeSafetyBudget = driver.DiagnosticCodeSafetyBudget
const DiagnosticCodeIRVerifier = driver.DiagnosticCodeIRVerifier
const DiagnosticCodeLowerUnsupported = driver.DiagnosticCodeLowerUnsupported
const DiagnosticCodeTargetRuntime = driver.DiagnosticCodeTargetRuntime
const DiagnosticCodeFormatter = driver.DiagnosticCodeFormatter
const DiagnosticCodeFormatterCheck = driver.DiagnosticCodeFormatterCheck

type DiagnosticCodeInfo = driver.DiagnosticCodeInfo

func DiagnosticCodeRegistry() map[string]DiagnosticCodeInfo {
	return driver.DiagnosticCodeRegistry()
}

func DiagnosticFromError(err error) Diagnostic {
	return driver.DiagnosticFromError(err)
}

func GenerateAPIDocs(paths []string) ([]byte, error) {
	return driver.GenerateAPIDocs(paths)
}

func GenerateAPIDocsFromSource(src []byte, filename string) ([]byte, error) {
	return driver.GenerateAPIDocsFromSource(src, filename)
}

type FeatureStatus = driver.FeatureStatus

const FeatureStatusCurrent = driver.FeatureStatusCurrent
const FeatureStatusExperimental = driver.FeatureStatusExperimental
const FeatureStatusReleaseCandidate = driver.FeatureStatusReleaseCandidate
const FeatureStatusUnsupported = driver.FeatureStatusUnsupported
const FeatureStatusLegacyCompatibility = driver.FeatureStatusLegacyCompatibility
const FeatureStatusPlanned = driver.FeatureStatusPlanned
const FeatureStatusPostV1 = driver.FeatureStatusPostV1

type FeatureInfo = driver.FeatureInfo
type FullV1FeatureGateCommand = driver.FullV1FeatureGateCommand

func FullV1FeatureGateCommands() []FullV1FeatureGateCommand {
	return driver.FullV1FeatureGateCommands()
}

func FeatureRegistry() []FeatureInfo {
	return driver.FeatureRegistry()
}

func FormatSource(src []byte, filename string) ([]byte, error) {
	return driver.FormatSource(src, filename)
}

type FormatInfo = driver.FormatInfo

const T4SourceExtension = driver.T4SourceExtension
const LegacyTetraSourceExtension = driver.LegacyTetraSourceExtension
const TodexFragmentExtension = driver.TodexFragmentExtension
const T4SeedExtension = driver.T4SeedExtension
const T4InterfaceExtension = driver.T4InterfaceExtension
const T4ProofExtension = driver.T4ProofExtension
const T4ReplayExtension = driver.T4ReplayExtension
const T4QuestExtension = driver.T4QuestExtension
const NeedMapExtension = driver.NeedMapExtension
const CapsuleFileName = driver.CapsuleFileName
const LegacyCapsuleFileName = driver.LegacyCapsuleFileName
const SemanticLockFileName = driver.SemanticLockFileName
const DefaultSourceFileName = driver.DefaultSourceFileName
const LegacySourceFileName = driver.LegacySourceFileName
const DefaultSeedFileName = driver.DefaultSeedFileName
const DefaultNeedMapName = driver.DefaultNeedMapName

func T4Formats() []FormatInfo {
	return driver.T4Formats()
}

func SourceExtensions() []string {
	return driver.SourceExtensions()
}

func IsSourceFile(path string) bool {
	return driver.IsSourceFile(path)
}

func GenerateInterfaceFile(inputPath string) ([]byte, error) {
	return driver.GenerateInterfaceFile(inputPath)
}

func GenerateInterfaceFromSource(src []byte, filename string) ([]byte, error) {
	return driver.GenerateInterfaceFromSource(src, filename)
}

func GenerateInterfaceSyntaxOnlyForTesting(src []byte, filename string) ([]byte, error) {
	return driver.GenerateInterfaceSyntaxOnlyForTesting(src, filename)
}

func GenerateInterfaceFromCheckedProgram(
	file *frontend.FileAST,
	checked *semantics.CheckedProgram,
) ([]byte, error) {
	return driver.GenerateInterfaceFromCheckedProgram(file, checked)
}

func InterfaceFingerprintFromSource(src []byte, filename string) (string, error) {
	return driver.InterfaceFingerprintFromSource(src, filename)
}

func InterfaceFingerprintFromT4I(raw []byte) (string, error) {
	return driver.InterfaceFingerprintFromT4I(raw)
}

func ValidateInterfaceAgainstSource(src []byte, iface []byte, filename string) error {
	return driver.ValidateInterfaceAgainstSource(src, iface, filename)
}

func InterfaceOutputPath(inputPath string) string {
	return driver.InterfaceOutputPath(inputPath)
}

type LSPSymbol = driver.LSPSymbol
type LSPHover = driver.LSPHover
type LSPAnalysis = driver.LSPAnalysis
type LSPLocalScope = driver.LSPLocalScope
type LSPLocalTypes = driver.LSPLocalTypes

func AnalyzeLSPFile(path string) (LSPAnalysis, error) {
	return driver.AnalyzeLSPFile(path)
}

func AnalyzeLSPSource(src []byte, filename string) LSPAnalysis {
	return driver.AnalyzeLSPSource(src, filename)
}

func AnalyzeLSPDocument(src []byte, filename string) (LSPAnalysis, error) {
	return driver.AnalyzeLSPDocument(src, filename)
}

func AnalyzeLSPOverlay(src []byte, filename string, opt WorldOptions) (LSPAnalysis, error) {
	return driver.AnalyzeLSPOverlay(src, filename, opt)
}

type Manifest = driver.Manifest
type FormatManifest = driver.FormatManifest
type TargetManifest = driver.TargetManifest
type BuiltinManifest = driver.BuiltinManifest
type RuntimeManifest = driver.RuntimeManifest

func GetManifest() (Manifest, error) {
	return driver.GetManifest()
}

type TestRunnerSource = driver.TestRunnerSource
type TestRunnerResult = driver.TestRunnerResult
type TestRunnerFileReport = driver.TestRunnerFileReport
type TestRunnerReport = driver.TestRunnerReport

func TestRunnerSources(src []byte, filename string) ([]TestRunnerSource, error) {
	return driver.TestRunnerSources(src, filename)
}

func NewTestRunnerReport(results []TestRunnerResult) TestRunnerReport {
	return driver.NewTestRunnerReport(results)
}

func NewTestRunnerReportForTarget(results []TestRunnerResult, target string) TestRunnerReport {
	return driver.NewTestRunnerReportForTarget(results, target)
}

func Version() string {
	return driver.Version()
}

type IncrementalBuildSession = driver.IncrementalBuildSession

func NewIncrementalBuildSession() *IncrementalBuildSession {
	return driver.NewIncrementalBuildSession()
}

type MemoryRuntimeSelectionV8 = driver.MemoryRuntimeSelectionV8

func ReplayBuildFileWithAdmission(
	input, output, target string,
	opt BuildOptions,
	hook string,
) error {
	return driver.ReplayBuildFileWithAdmission(input, output, target, opt, hook)
}

func ValidateLayoutReport(report buildreports.LayoutReport) error {
	return driver.ValidateLayoutReport(report)
}

func ValidatePerformanceBlockerReport(report buildreports.PerfReport) error {
	return driver.ValidatePerformanceBlockerReport(report)
}

type SurfaceWebDevBuildSession = driver.SurfaceWebDevBuildSession

func NewSurfaceWebDevBuildSession(
	inputPath, outputPath string,
	opt BuildOptions,
) (*SurfaceWebDevBuildSession, *BuildStats, error) {
	return driver.NewSurfaceWebDevBuildSession(inputPath, outputPath, opt)
}

func SourceDocAt(src []byte, line int) string {
	return driver.SourceDocAt(src, line)
}

type DocExample = driver.DocExample

func DocExamples(paths []string) ([]DocExample, error) {
	return driver.DocExamples(paths)
}

type LSPEditorFile = driver.LSPEditorFile
type LSPEditorRange = driver.LSPEditorRange
type LSPEditorSymbol = driver.LSPEditorSymbol
type LSPEditorHint = driver.LSPEditorHint
type LSPIndex = driver.LSPIndex

func BuildLSPIndex(ctx context.Context, files []LSPEditorFile) *LSPIndex {
	return driver.BuildLSPIndex(ctx, files)
}

func PlanTestFile(
	src []byte,
	filename, fallbackModule string,
	first int,
	filter *regexp.Regexp,
	bench bool,
) (string, []byte, []TestRunnerSource, error) {
	return driver.PlanTestFile(src, filename, fallbackModule, first, filter, bench)
}
