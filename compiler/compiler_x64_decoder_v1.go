package compiler

// The tetra CLI and every tool built on this package run the P68 instruction
// witnesses and the closed-Island final-image observations. Their x86-64
// decoder lives outside the RTM v1 source closures and is registered here.
import _ "tetra_language/compiler/internal/backend/x64decode/xarchdecoder"
