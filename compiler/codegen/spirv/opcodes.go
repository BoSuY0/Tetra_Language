package spirv

// Opcodes and operands from the SPIR-V 1.3 core and GLSL.std.450 grammars.
const (
	magic   = 0x07230203
	version = 0x00010300

	opExtInstImport          = 11
	opExtInst                = 12
	opMemoryModel            = 14
	opEntryPoint             = 15
	opExecutionMode          = 16
	opCapability             = 17
	opTypeVoid               = 19
	opTypeBool               = 20
	opTypeInt                = 21
	opTypeFloat              = 22
	opTypeVector             = 23
	opTypeMatrix             = 24
	opTypeImage              = 25
	opTypeSampler            = 26
	opTypeSampledImage       = 27
	opTypeRuntimeArray       = 29
	opTypeStruct             = 30
	opTypePointer            = 32
	opTypeFunction           = 33
	opConstantTrue           = 41
	opConstantFalse          = 42
	opConstant               = 43
	opConstantComposite      = 44
	opConstantNull           = 46
	opFunction               = 54
	opFunctionEnd            = 56
	opVariable               = 59
	opLoad                   = 61
	opStore                  = 62
	opAccessChain            = 65
	opArrayLength            = 68
	opDecorate               = 71
	opMemberDecorate         = 72
	opCompositeConstruct     = 80
	opCompositeExtract       = 81
	opSampledImage           = 86
	opImageSampleExplicitLOD = 88
	opConvertFToU            = 109
	opConvertFToS            = 110
	opConvertSToF            = 111
	opConvertUToF            = 112
	opBitcast                = 124
	opSNegate                = 126
	opFNegate                = 127
	opIAdd                   = 128
	opFAdd                   = 129
	opISub                   = 130
	opFSub                   = 131
	opIMul                   = 132
	opFMul                   = 133
	opUDiv                   = 134
	opSDiv                   = 135
	opFDiv                   = 136
	opUMod                   = 137
	opSRem                   = 138
	opVectorTimesMatrix      = 144
	opMatrixTimesVector      = 145
	opMatrixTimesMatrix      = 146
	opDot                    = 148
	opLogicalEqual           = 164
	opLogicalNotEqual        = 165
	opLogicalOr              = 166
	opLogicalAnd             = 167
	opLogicalNot             = 168
	opSelect                 = 169
	opIEqual                 = 170
	opINotEqual              = 171
	opUGreaterThan           = 172
	opSGreaterThan           = 173
	opUGreaterEqual          = 174
	opSGreaterEqual          = 175
	opULessThan              = 176
	opSLessThan              = 177
	opULessEqual             = 178
	opSLessEqual             = 179
	opFOrdEqual              = 180
	opFUnordNotEqual         = 183
	opFOrdLessThan           = 184
	opFOrdGreaterThan        = 186
	opFOrdLessEqual          = 188
	opFOrdGreaterEqual       = 190
	opFwidthFine             = 212
	opPhi                    = 245
	opSelectionMerge         = 247
	opLabel                  = 248
	opBranch                 = 249
	opBranchConditional      = 250
	opReturn                 = 253
	opUnreachable            = 255

	capShader            = 1
	capDerivativeControl = 51

	modelVertex   = 0
	modelFragment = 4
	modelCompute  = 5

	modeOriginUpperLeft = 7
	modeLocalSize       = 17

	classUniformConstant = 0
	classInput           = 1
	classUniform         = 2
	classOutput          = 3
	classPushConstant    = 9
	classStorageBuffer   = 12

	decBlock         = 2
	decColMajor      = 5
	decArrayStride   = 6
	decMatrixStride  = 7
	decBuiltin       = 11
	decFlat          = 14
	decNonWritable   = 24
	decLocation      = 30
	decBinding       = 33
	decDescriptorSet = 34
	decOffset        = 35

	builtinPosition      = 0
	builtinFragCoord     = 15
	builtinGlobalID      = 28
	builtinVertexIndex   = 42
	builtinInstanceIndex = 43

	imageOperandsLOD = 2
)

const (
	glslFAbs       = 4
	glslSin        = 13
	glslCos        = 14
	glslPow        = 26
	glslExp        = 27
	glslSqrt       = 31
	glslFMin       = 37
	glslUMin       = 38
	glslSMin       = 39
	glslFMax       = 40
	glslUMax       = 41
	glslSMax       = 42
	glslFClamp     = 43
	glslUClamp     = 44
	glslSClamp     = 45
	glslFMix       = 46
	glslSmoothStep = 49
	glslLength     = 66
	glslNormalize  = 69
)
