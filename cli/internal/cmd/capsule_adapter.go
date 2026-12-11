package cmd

import "tetra_language/cli/internal/cmd/capsule"

type capsuleManifest = capsule.Manifest
type capsuleDependency = capsule.Dependency
type capsuleArtifact = capsule.Artifact

const capsuleManifestSchemaV1 = capsule.Schema

var cleanProjectRelPath = capsule.CleanRelativePath
var parseCapsule = capsule.Read
var parseCapsuleContents = capsule.Parse
var capsuleSectionHeader = capsule.SectionHeader
var parseCapsuleDependency = capsule.ParseDependency
var parseCapsuleDepsLine = capsule.ParseDependencyLine
var splitCapsuleFields = capsule.SplitFields
var validateCapsuleGraph = capsule.ValidateGraph
var validateCapsulePolicy = capsule.ValidatePolicy
var normalizeCapsulePermission = capsule.NormalizePermission
var coversCapsulePermission = capsule.Covers
var normalizeCapsuleEffect = capsule.NormalizeEffect
var normalizeCapsuleTarget = capsule.NormalizeTarget
var parseCapsuleString = capsule.ParseString
var parseCapsuleBareOrQuoted = capsule.ParseBareOrQuoted
var isSupportedCapsuleTarget = capsule.SupportedTarget
var normalizeCapsuleArtifactKind = capsule.NormalizeArtifactKind
var cleanCapsuleArtifactPath = capsule.CleanArtifactPath
var validateCapsuleArtifactExtension = capsule.ValidateArtifactExtension
var isCapsuleSemver = capsule.ValidVersion
