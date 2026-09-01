package nativebootstrapcontract

import (
	"errors"
	"fmt"
)

const (
	ExecutableRecipeV4ID       = "80f1e28f5d6b6257d9702e9373c8182e231b4eeecb1af693239e300313a24483"
	CommandSourceRegistryV3ID  = "d01562feb25701f4bff20dd3cd22a58feef5e47203ba30dee5f966e0041e19bd"
	ExecutableRecipeV5ID       = "f3ec2ce10a21d1e80e1ded9ca3c312f7788a2ff44a436f0d63d43ff90896c35c"
	CommandSourceRegistryV4ID  = "8e64b15157270b3efcafbd865fdd8107252a581f76c29d1eb3c9a1107a53a669"
	ExecutableRecipeV6ID       = "706dbb7013dc21e01ef36f801b244c79f650661416a53853ab0b0023a5c8b0ca"
	CommandSourceRegistryV5ID  = "89a7f7776d18c08a77c80237eb97d6150a107f5af2a7213f54eda590998c8208"
	ExecutableRecipeV7ID       = "9fbf2cf5f48909ffc105a85ed80c8350c97c2b68181635a83c7ff7f52e288f23"
	CommandSourceRegistryV6ID  = "56f93c6d239b9d13799a5e44cd6d716dd3b586a65153e72be501db247b72f8ca"
	ExecutableRecipeV8ID       = "d2771200550f3d1011f737fe7fe568d7c89244884fd03d3f339a6adf4b2ba33f"
	CommandSourceRegistryV7ID  = "c51d1738a1ff8c47c09b1dadc380e48a3f73aece242799b8e6563060f42498a9"
	ExecutableRecipeV9ID       = "dfbe9029adac48d1a9ffba6869d2306b667a6ec23ca8fcb0d18bca2433a8b326"
	CommandSourceRegistryV8ID  = "104b48dc9813648fbef20d27f228bd5e97f317bc1882e4974f0021d0dac167ab"
	ExecutableRecipeV10ID      = "6e6da67d0e61e0510fb95ee4c45be4ff5a922b5280d3f98cfb6baa9d35e3df6c"
	CommandSourceRegistryV9ID  = "a469f0118a80d585229b3bcf7dc294f69a06a6d041ea301cc1147d3c47195221"
	ExecutableRecipeV11ID      = "06ecd9ed439e351cba31d7a2eb52a8360e53918c749ed37f979660bc6a9285ba"
	CommandSourceRegistryV10ID = "8503db739af3ac6c603d572c5f78f20b497c1beb5f8620184d372c2e8de5e578"
	ExecutableRecipeV12ID      = "63469703fba95bda8d0e6112a29a5df140b4358aa516fef80035e496dc44c3e4"
	CommandSourceRegistryV11ID = "eebbe5ef6f43ae1fded6ef834b7a3d2c387d9499e2288433446e1085f1916d71"
	ExecutableRecipeV13ID      = "0c62fd50d7b46c992948aeee405b030070fb59323a01e27846a6126190c93614"
	CommandSourceRegistryV12ID = "80eaf0efb6c410e1c045a08a78d099612285604e0c2ab58ccafb9a5d5fb466f3"
	ExecutableRecipeV14ID      = "7a473e7332b95cbddb8f7d77476d968fb74b0b273f81b249aa2348c5f7dec642"
	CommandSourceRegistryV13ID = "4771be2c933709f591f9ee1cc4c3e8831d375e23c48aff125aca0a394c3ead70"
	ExecutableRecipeV15ID      = "a8fe995d87ed31612a5994482b85a68ca3c4f73595b152bdf8d1aef3336b0bc5"
	CommandSourceRegistryV14ID = "f7971cbcf320fdb428fd26226fa3bcb26c2c756d48129c76192988028f3459fd"
	ExecutableRecipeV16ID      = "63664e0960615d0ec74a267b74712577086df12194567d2acb36e3d893181ace"
	CommandSourceRegistryV15ID = "a7e023facb8fa55625fd466e5dd4d2fee2591f73f32eb8aedb86da332998a62d"
	ExecutableRecipeV17ID      = "babcdaeadd0482f4d425130226930af79a0b7aa86fc4cdc2881a059c9b3ea3eb"
	CommandSourceRegistryV16ID = "cd06506de68b8f6a3b2aa1208d5979db2726b6a4721ae8c465f6547bca696052"
	ExecutableRecipeV18ID      = "ca2cbac1df6185f7cf288a7fc420b50970ea163eb121509cdc77cd4477033d55"
	CommandSourceRegistryV17ID = "7ede2409cc4dee1d5d3163e81b63bc3c3ddb0dc7a13d39d3de08eff2c1793599"
	ExecutableRecipeV19ID      = "6a08c489183bfbf73754a80d5f5cb415078611aaf9ae6281dac9a4835b543930"
	CommandSourceRegistryV18ID = "014d58aabb617ae62ffe375c642702352e7f489ee442786a067942934c13db60"
	ExecutableRecipeV20ID      = "ec165e21038ec1ec5d7a92fd94fd496da98697e6b8c7b5825ca3e7a49c1e7155"
	CommandSourceRegistryV19ID = "ae84bb00d562303c45d5f41dabe52837f89aedf8eb7a994c3c46ce8b673ace61"
	ExecutableRecipeV21ID      = "dbba1aa950093bd716de1c7a7eee1d10917ad34f45e8b0f483f8e87e25b11932"
	CommandSourceRegistryV20ID = "e7b1360c274b4e53da3254f9b4834ed12bc0f6a099c6b7e22c810c15441169dd"
	ExecutableRecipeV22ID      = "ab87f47c551ae3112bcbdc49f0e202806ae2d66b9509a17c83cacd620c929935"
	CommandSourceRegistryV21ID = "06496f8ba11f85b75c4a52286483689a8a8483dc4e672d5b61367cb083198bd3"
	ExecutableRecipeV23ID      = "d18f00d9f77b231445e6e4ede2b9d9c9e9a3f587f01a2c83e5e253ddd3d7cd58"
	CommandSourceRegistryV22ID = "39e8c340b0a68835a62bd4075c8353cd05fc8b776e89e3c2abebeca18819da58"
	ExecutableRecipeV24ID      = "54597967857b7c36f517bdd03d5d84466c4e3807ad3840edef9f8a2047bfa608"
	CommandSourceRegistryV23ID = "43b1282129d3ba157dd4fe076e658275327d550403a2969a62b03795dc7f4bcb"
	ExecutableRecipeV25ID      = "1cf3a66185a15f375455757ecbe3dc1aa9046450aafbad433491ca708cca1339"
	CommandSourceRegistryV24ID = "f10b95027385c23092c8a194775bd57c9dc9094359da5b222d5038f59f546cc0"
	ExecutableRecipeV26ID      = "4bc261a0b41e1b400355b0b2b84ae2672c6114a1346aa86deda1fa3cbaed55c9"
	CommandSourceRegistryV25ID = "312b264c576a2d320bc23b85ea1a37f58585441d059a00b701f5ded99462b7bb"
	ExecutableRecipeV27ID      = "2b6b24f591722efd0cbdf37265aeafcd1a918ea6f7f3de2b9bceea96316fd49d"
	CommandSourceRegistryV26ID = "f43fa7a107105b51a855ae4fa75140f4bca4e11047a606c5d33b121d1aeffcc3"
	ExecutableRecipeV28ID      = "c8e69265b6141ea192aad197b177bd49392b7a3f8219f0d9c1d50fe3b33df8f9"
	CommandSourceRegistryV27ID = "b1842136c57ad3c9d05124a16b27219a751504097c3b213ac3a769c7e5dcc33e"
	ExecutableRecipeV29ID      = "a69aae2e25d3c60e7b3b3eab13fade4b835aa4c604a4c5138c2843c479b59b31"
	CommandSourceRegistryV28ID = "bb77dd1d9ea4f8d65df877fd53489febf82150e2f3281682c4e0fd96342eb7ea"
	ExecutableRecipeV30ID      = "03f258b3c211ea60e421f79cb63ec02415425df097c137189d7f6b5e72e6fe6b"
	CommandSourceRegistryV29ID = "0849067bc9b6b9dfabe0e8befe4eea3a88b48bda3e01247dc9a5cc50154710b8"
	ExecutableRecipeV31ID      = "6433e1c24d28c1f91b8ba95786a94d2d411ce6181d54eb1782f65bbc81cb2294"
	CommandSourceRegistryV30ID = "74120f9ef2457868d1eb76d52c6e806c933d03d258f1ccee1a5c7fd2c4a36a74"
	ExecutableRecipeV32ID      = "8409a506bdad49c569cdcb95cc519a0d14dc4524ccc189a900b639b19dda6e58"
	CommandSourceRegistryV31ID = "942eabeaeba94950aea60362e3dbc6b9405839c230f80ccdaa449f6984892638"
	ExecutableRecipeV33ID      = "a083ae4d75c9dccdba1b598891f547f61fa4164a61e8f3faae32e4d64947a575"
	CommandSourceRegistryV32ID = "1bace7214a1fabe189a6f91563014cfbd639e3714e7e80a3200ce5415918aac2"
	ExecutableRecipeV34ID      = "4f8080f1fb103258debc15c1322d9d8579075725fc0bbcd5c457ba379ee9fa29"
	CommandSourceRegistryV33ID = "a8951a6ef06a6deb0ff67e984b19211e38f6a62f7bbb045c11a60525bb6b8abe"
	ExecutableRecipeV35ID      = "3323fa577a0eb87a8ef4b5a7b6bce6694c7868d2095eacae2d4721719b42a430"
	CommandSourceRegistryV34ID = "18525b77cfc32e7655468b48e13662876e53d3f72eb9e69c02b6f677a7e5ca1c"
	ExecutableRecipeV36ID      = "4bdbdfd32be6adcb09595aed290ccdff633ddd445a97c3959c0e8ed90897924c"
	CommandSourceRegistryV35ID = "4225390969769a5d54131918bd624557decdad62dcf73142e132b1453a74f621"
	ExecutableRecipeV37ID      = "6fce5334445624d2170245e1c128ba65fd17aa957e34de51689d8df0ad6f11a8"
	CommandSourceRegistryV36ID = "fb10b6e7a15673dfd874f4c254ecd47ef028a46b1335bc3eaeb8288141155c23"
	ExecutableRecipeV38ID      = "f709816d572b07eeb8134c192940e7fd3311c73b2af47202d3196d4e3f0699f9"
	CommandSourceRegistryV37ID = "2a887ac4b945b604a7259efcad62ace7db3536bf6af6cf0257a4e3fba954ced5"
	ExecutableRecipeV39ID      = "d97b80f4046955101cc466ea1f86b1a3f6b190a869c9fd5e5a9a64a1626113f2"
	CommandSourceRegistryV38ID = "81a0b789eff0bfc520331dbd068cd10bcc6c42549d9748826a8b2b1248496724"
	ExecutableRecipeV40ID      = "73407b8d6a850d891c48d47b0add7ff6125ce6668d503ba2fcdadc01a4a08b50"
	CommandSourceRegistryV39ID = "d8fc4102de4a981e0ba0d851e03408e50a0bf6511234c8e3af1d6d33a59d4ffc"
	ExecutableRecipeV41ID      = "8afd8426659a4b85a6fba9779f2d7ff04625230f3d1dc3eed40d373d003018e9"
	CommandSourceRegistryV40ID = "db870389b2c04153bc16dfa2f518a800da1548568b32f0582a6fc8451513242e"
	ExecutableRecipeV42ID      = "085cdb4c83d9d686c3f1a23527164c1c6a7ea1776b3f0961ed33a3b2edb42c1a"
	CommandSourceRegistryV41ID = "2b7144470a90739b3a6a8b6902b1ca3c54a0459f6826a74def262cda3b990cac"
	ExecutableRecipeV43ID      = "dd388acaa826e9c04489eff6c8918436d32331263d3bbc41f4c5feffc6caac6d"
	CommandSourceRegistryV42ID = "d0c6bb05d45ef36c29a191ff7e6b217dabee4ea39cf86ba4ec4303c74ca0e861"
	ExecutableRecipeV44ID      = "a5d6c6695bc724818283d225f024bab55c0f88c39634cc3fa6645174546c7cf5"
	CommandSourceRegistryV43ID = "240de6e4f85122c22db755a62fe8f8b3033d130c7342468674ec4372d3def93b"
	ExecutableRecipeV45ID      = "0658b0fbb9b2c2e7972ab47adf6266d3f61df5e72e411d9e85d346edc793b9a7"
	CommandSourceRegistryV44ID = "88e098b7eb466dbc7477231626b646577ffaa45c234d65681988f1d2c508153b"
	ExecutableRecipeV46ID      = "24c179c435447d2ab595852e47248639be226bcf9dd7f4f330ff17746ef8c1e8"
	CommandSourceRegistryV45ID = "61f31b943383ebd5ac2aadaf221a3f17f90684d758a640a36d54ee9803bbf084"
	ExecutableRecipeV47ID      = "fc8af3bba87de1a0b07f91d7729707ccf94563294045bcd58c38ca1c68d40f6c"
	CommandSourceRegistryV46ID = "2175b0751f1291f589d614a78c7b68aa2792a607159d1b4d9dba5871268dc64f"
	ExecutableRecipeV48ID      = "a524d4e9fd83bdaac06afbb020f3fd0c286e5ecee67e4f09eddaaa278c75597f"
	CommandSourceRegistryV47ID = "028b65f126cff88f16091566d2afd2c412e17f8b2206064de5eead9d740757eb"
)

var executableRecipeStages = map[string]map[string]struct{}{
	"PHASE_C": stageSet(
		"SEED_A_DEBIAN_SIGNED_CLOSURE",
		"SEED_B_LIVE_BOOTSTRAP_TO_GCC_10_5_0",
		"CONVERGE_GCC_16_1_BINUTILS_2_46_1_GLIBC_2_43",
	),
	"NATIVE": stageSet(
		"LINUX_HEADERS", "MATH_LIBS", "BINUTILS_BOOTSTRAP",
		"GCC_BOOTSTRAP", "GCC_STAGE_COMPARE", "GLIBC",
		"FINAL_BINUTILS_GCC", "HOST_BUILD_TOOLS", "QEMU_TCG",
		"INSTALL_DECLARED_OUTPUTS",
	),
	"RUST": stageSet(
		"MRUSTC_0_12_0", "RUST_1_90_0", "RUST_1_91_1",
		"RUST_1_92_0", "RUST_1_93_1", "RUST_1_94_1",
		"RUST_1_95_0", "RUST_1_96_0", "RUST_1_97_1",
	),
	"GO": stageSet(
		"GO_1_4_MAINTAINED", "GO_1_17_13", "GO_1_20_14",
		"GO_1_22_12", "GO_1_24_6", "GO_1_26_5",
	),
	"LANE": stageSet(
		"LANE_GO_RELEASE_TOOLS", "LANE_TETRA_NATIVE",
		"LANE_LINUX_TRACE_KERNEL_NATIVE", "LANE_SURFACE_HOST_NATIVE",
		"LANE_ACTOR_BROKER_NATIVE",
	),
}

func stageSet(values ...string) map[string]struct{} {
	result := make(map[string]struct{}, len(values))
	for _, value := range values {
		result[value] = struct{}{}
	}
	return result
}

// ValidateExecutableRecipeV4 verifies the immutable topology against the
// current source lock. It deliberately does not claim that runtime artifact
// bindings or external host capabilities already exist.
func ValidateExecutableRecipeV4(recipe, sourceLock map[string]any) error {
	return validateExecutableRecipe(
		recipe, sourceLock, "native-bootstrap-recipe.v4.schema.json",
		ExecutableRecipeV4ID, CommandSourceRegistryV3ID,
	)
}

// ValidateExecutableRecipeV5 verifies the Native V18 source-capture repair
// while preserving the executable topology checks introduced by V16.
func ValidateExecutableRecipeV5(recipe, sourceLock map[string]any) error {
	return validateExecutableRecipe(
		recipe, sourceLock, "native-bootstrap-recipe.v5.schema.json",
		ExecutableRecipeV5ID, CommandSourceRegistryV4ID,
	)
}

// ValidateExecutableRecipeV6 verifies the Native V20 live-bootstrap identity
// repair while preserving the executable topology checks introduced by V16.
func ValidateExecutableRecipeV6(recipe, sourceLock map[string]any) error {
	return validateExecutableRecipe(
		recipe, sourceLock, "native-bootstrap-recipe.v6.schema.json",
		ExecutableRecipeV6ID, CommandSourceRegistryV5ID,
	)
}

// ValidateExecutableRecipeV7 verifies the Native V21 glibc smart-HTTP mirror
// repair while preserving the pinned VCS and executable topology checks.
func ValidateExecutableRecipeV7(recipe, sourceLock map[string]any) error {
	return validateExecutableRecipe(
		recipe, sourceLock, "native-bootstrap-recipe.v7.schema.json",
		ExecutableRecipeV7ID, CommandSourceRegistryV6ID,
	)
}

// ValidateExecutableRecipeV8 verifies the Native V22 complete glibc mirror
// repair while preserving the pinned VCS and executable topology checks.
func ValidateExecutableRecipeV8(recipe, sourceLock map[string]any) error {
	return validateExecutableRecipe(
		recipe, sourceLock, "native-bootstrap-recipe.v8.schema.json",
		ExecutableRecipeV8ID, CommandSourceRegistryV7ID,
	)
}

// ValidateExecutableRecipeV9 verifies the Native V23 response-drain repair
// while preserving the pinned VCS and executable topology checks.
func ValidateExecutableRecipeV9(recipe, sourceLock map[string]any) error {
	return validateExecutableRecipe(
		recipe, sourceLock, "native-bootstrap-recipe.v9.schema.json",
		ExecutableRecipeV9ID, CommandSourceRegistryV8ID,
	)
}

// ValidateExecutableRecipeV10 verifies the Native V24 GNU keyring identity
// repair while preserving the pinned VCS and executable topology checks.
func ValidateExecutableRecipeV10(recipe, sourceLock map[string]any) error {
	return validateExecutableRecipe(
		recipe, sourceLock, "native-bootstrap-recipe.v10.schema.json",
		ExecutableRecipeV10ID, CommandSourceRegistryV9ID,
	)
}

// ValidateExecutableRecipeV11 verifies the Native V25 exact GCC legacy
// signature policy while preserving the pinned VCS and executable topology.
func ValidateExecutableRecipeV11(recipe, sourceLock map[string]any) error {
	return validateExecutableRecipe(
		recipe, sourceLock, "native-bootstrap-recipe.v11.schema.json",
		ExecutableRecipeV11ID, CommandSourceRegistryV10ID,
	)
}

// ValidateExecutableRecipeV12 verifies the Native V26 signer-entity authority
// scope while preserving the pinned VCS and executable topology.
func ValidateExecutableRecipeV12(recipe, sourceLock map[string]any) error {
	return validateExecutableRecipe(
		recipe, sourceLock, "native-bootstrap-recipe.v12.schema.json",
		ExecutableRecipeV12ID, CommandSourceRegistryV11ID,
	)
}

// ValidateExecutableRecipeV13 verifies the Native V27 primary-authority
// signing-subkey scope while preserving the pinned VCS and executable topology.
func ValidateExecutableRecipeV13(recipe, sourceLock map[string]any) error {
	return validateExecutableRecipe(
		recipe, sourceLock, "native-bootstrap-recipe.v13.schema.json",
		ExecutableRecipeV13ID, CommandSourceRegistryV12ID,
	)
}

// ValidateExecutableRecipeV14 verifies the Native V28 certify-only primary
// authority repair while preserving the pinned VCS and executable topology.
func ValidateExecutableRecipeV14(recipe, sourceLock map[string]any) error {
	return validateExecutableRecipe(
		recipe, sourceLock, "native-bootstrap-recipe.v14.schema.json",
		ExecutableRecipeV14ID, CommandSourceRegistryV13ID,
	)
}

// ValidateExecutableRecipeV15 verifies the Native V29 exact GMP and MPC
// post-expiry primary policy while preserving the executable topology.
func ValidateExecutableRecipeV15(recipe, sourceLock map[string]any) error {
	return validateExecutableRecipe(
		recipe, sourceLock, "native-bootstrap-recipe.v15.schema.json",
		ExecutableRecipeV15ID, CommandSourceRegistryV14ID,
	)
}

// ValidateExecutableRecipeV16 verifies the Native V30 query-free HTTP
// terminal diagnostic authority while preserving the V29 acquisition plan.
func ValidateExecutableRecipeV16(recipe, sourceLock map[string]any) error {
	return validateExecutableRecipe(
		recipe, sourceLock, "native-bootstrap-recipe.v16.schema.json",
		ExecutableRecipeV16ID, CommandSourceRegistryV15ID,
	)
}

// ValidateExecutableRecipeV17 verifies the Native V31 exact HTTP user-agent
// authority while preserving the V30 acquisition and terminal policies.
func ValidateExecutableRecipeV17(recipe, sourceLock map[string]any) error {
	return validateExecutableRecipe(
		recipe, sourceLock, "native-bootstrap-recipe.v17.schema.json",
		ExecutableRecipeV17ID, CommandSourceRegistryV16ID,
	)
}

// ValidateExecutableRecipeV18 verifies the Native V32 MRustC VCS-identity
// authority while preserving the V31 HTTP and executable topology policies.
func ValidateExecutableRecipeV18(recipe, sourceLock map[string]any) error {
	return validateExecutableRecipe(
		recipe, sourceLock, "native-bootstrap-recipe.v18.schema.json",
		ExecutableRecipeV18ID, CommandSourceRegistryV17ID,
	)
}

// ValidateExecutableRecipeV19 verifies the Native V33 GNU mirror authority
// while preserving the V32 source identities and executable topology.
func ValidateExecutableRecipeV19(recipe, sourceLock map[string]any) error {
	return validateExecutableRecipe(
		recipe, sourceLock, "native-bootstrap-recipe.v19.schema.json",
		ExecutableRecipeV19ID, CommandSourceRegistryV18ID,
	)
}

// ValidateExecutableRecipeV20 verifies the Native V34 secondary GNU mirror
// authority while preserving the V33 source identities and executable topology.
func ValidateExecutableRecipeV20(recipe, sourceLock map[string]any) error {
	return validateExecutableRecipe(
		recipe, sourceLock, "native-bootstrap-recipe.v20.schema.json",
		ExecutableRecipeV20ID, CommandSourceRegistryV19ID,
	)
}

// ValidateExecutableRecipeV21 verifies the Native V35 exact later-Go redirect
// authority while preserving the V34 source identities and executable topology.
func ValidateExecutableRecipeV21(recipe, sourceLock map[string]any) error {
	return validateExecutableRecipe(
		recipe, sourceLock, "native-bootstrap-recipe.v21.schema.json",
		ExecutableRecipeV21ID, CommandSourceRegistryV20ID,
	)
}

// ValidateExecutableRecipeV22 verifies the Native V36 unlisted-redirect
// diagnostic authority while preserving every V35 acquisition identity.
func ValidateExecutableRecipeV22(recipe, sourceLock map[string]any) error {
	return validateExecutableRecipe(
		recipe, sourceLock, "native-bootstrap-recipe.v22.schema.json",
		ExecutableRecipeV22ID, CommandSourceRegistryV21ID,
	)
}

// ValidateExecutableRecipeV23 verifies the Native V37 exact Wayland redirect
// authority while preserving every other V36 acquisition identity.
func ValidateExecutableRecipeV23(recipe, sourceLock map[string]any) error {
	return validateExecutableRecipe(
		recipe, sourceLock, "native-bootstrap-recipe.v23.schema.json",
		ExecutableRecipeV23ID, CommandSourceRegistryV22ID,
	)
}

// ValidateExecutableRecipeV24 verifies the Native V38 exact second Wayland
// redirect authority while preserving every other V37 acquisition identity.
func ValidateExecutableRecipeV24(recipe, sourceLock map[string]any) error {
	return validateExecutableRecipe(
		recipe, sourceLock, "native-bootstrap-recipe.v24.schema.json",
		ExecutableRecipeV24ID, CommandSourceRegistryV23ID,
	)
}

// ValidateExecutableRecipeV25 verifies the Native V39 listed-redirect mismatch
// diagnostic authority while preserving every V38 acquisition identity.
func ValidateExecutableRecipeV25(recipe, sourceLock map[string]any) error {
	return validateExecutableRecipe(
		recipe, sourceLock, "native-bootstrap-recipe.v25.schema.json",
		ExecutableRecipeV25ID, CommandSourceRegistryV24ID,
	)
}

// ValidateExecutableRecipeV26 verifies the Native V40 exact Wayland AWS SigV4
// redirect-query authority while preserving every V39 acquisition tuple.
func ValidateExecutableRecipeV26(recipe, sourceLock map[string]any) error {
	return validateExecutableRecipe(
		recipe, sourceLock, "native-bootstrap-recipe.v26.schema.json",
		ExecutableRecipeV26ID, CommandSourceRegistryV25ID,
	)
}

// ValidateExecutableRecipeV27 verifies the Native V41 exact Wayland AWS SigV4
// response-override query repair while preserving the executable topology.
func ValidateExecutableRecipeV27(recipe, sourceLock map[string]any) error {
	return validateExecutableRecipe(
		recipe, sourceLock, "native-bootstrap-recipe.v27.schema.json",
		ExecutableRecipeV27ID, CommandSourceRegistryV26ID,
	)
}

// ValidateExecutableRecipeV28 verifies the Native V42 exact Wayland
// detached-signature redirect repair while preserving the executable topology.
func ValidateExecutableRecipeV28(recipe, sourceLock map[string]any) error {
	return validateExecutableRecipe(
		recipe, sourceLock, "native-bootstrap-recipe.v28.schema.json",
		ExecutableRecipeV28ID, CommandSourceRegistryV27ID,
	)
}

// ValidateExecutableRecipeV29 verifies the Native V43 exact second Wayland
// detached-signature redirect repair while preserving the executable topology.
func ValidateExecutableRecipeV29(recipe, sourceLock map[string]any) error {
	return validateExecutableRecipe(
		recipe, sourceLock, "native-bootstrap-recipe.v29.schema.json",
		ExecutableRecipeV29ID, CommandSourceRegistryV28ID,
	)
}

// ValidateExecutableRecipeV30 verifies the Native V44 exact Wayland
// detached-signature response-override repair while preserving the topology.
func ValidateExecutableRecipeV30(recipe, sourceLock map[string]any) error {
	return validateExecutableRecipe(
		recipe, sourceLock, "native-bootstrap-recipe.v30.schema.json",
		ExecutableRecipeV30ID, CommandSourceRegistryV29ID,
	)
}

// ValidateExecutableRecipeV31 verifies the Native V45 sanitized Wayland
// signature response-profile diagnostic while preserving the exact topology.
func ValidateExecutableRecipeV31(recipe, sourceLock map[string]any) error {
	return validateExecutableRecipe(
		recipe, sourceLock, "native-bootstrap-recipe.v31.schema.json",
		ExecutableRecipeV31ID, CommandSourceRegistryV30ID,
	)
}

// ValidateExecutableRecipeV32 verifies the Native V46 exact Wayland
// signature application/pgp-signature repair while preserving the topology.
func ValidateExecutableRecipeV32(recipe, sourceLock map[string]any) error {
	return validateExecutableRecipe(
		recipe, sourceLock, "native-bootstrap-recipe.v32.schema.json",
		ExecutableRecipeV32ID, CommandSourceRegistryV31ID,
	)
}

// ValidateExecutableRecipeV33 verifies the Native V47 exact Wayland
// protocols archive redirect while preserving the executable topology.
func ValidateExecutableRecipeV33(recipe, sourceLock map[string]any) error {
	return validateExecutableRecipe(
		recipe, sourceLock, "native-bootstrap-recipe.v33.schema.json",
		ExecutableRecipeV33ID, CommandSourceRegistryV32ID,
	)
}

// ValidateExecutableRecipeV34 verifies the Native V48 exact second Wayland
// protocols archive redirect while preserving the executable topology.
func ValidateExecutableRecipeV34(recipe, sourceLock map[string]any) error {
	return validateExecutableRecipe(
		recipe, sourceLock, "native-bootstrap-recipe.v34.schema.json",
		ExecutableRecipeV34ID, CommandSourceRegistryV33ID,
	)
}

// ValidateExecutableRecipeV35 verifies the Native V49 exact Wayland protocols
// signed-query authority while preserving the executable topology.
func ValidateExecutableRecipeV35(recipe, sourceLock map[string]any) error {
	return validateExecutableRecipe(
		recipe, sourceLock, "native-bootstrap-recipe.v35.schema.json",
		ExecutableRecipeV35ID, CommandSourceRegistryV34ID,
	)
}

// ValidateExecutableRecipeV36 verifies the Native V50 exact first Wayland
// protocols signature redirect while preserving the executable topology.
func ValidateExecutableRecipeV36(recipe, sourceLock map[string]any) error {
	return validateExecutableRecipe(
		recipe, sourceLock, "native-bootstrap-recipe.v36.schema.json",
		ExecutableRecipeV36ID, CommandSourceRegistryV35ID,
	)
}

// ValidateExecutableRecipeV37 verifies the Native V51 exact second Wayland
// protocols signature redirect while preserving the executable topology.
func ValidateExecutableRecipeV37(recipe, sourceLock map[string]any) error {
	return validateExecutableRecipe(
		recipe, sourceLock, "native-bootstrap-recipe.v37.schema.json",
		ExecutableRecipeV37ID, CommandSourceRegistryV36ID,
	)
}

// ValidateExecutableRecipeV38 verifies the Native V52 sanitized diagnostic
// successor while preserving the executable topology.
func ValidateExecutableRecipeV38(recipe, sourceLock map[string]any) error {
	return validateExecutableRecipe(
		recipe, sourceLock, "native-bootstrap-recipe.v38.schema.json",
		ExecutableRecipeV38ID, CommandSourceRegistryV37ID,
	)
}

// ValidateExecutableRecipeV39 verifies the Native V53 exact protocols
// signature response-override successor while preserving the topology.
func ValidateExecutableRecipeV39(recipe, sourceLock map[string]any) error {
	return validateExecutableRecipe(
		recipe, sourceLock, "native-bootstrap-recipe.v39.schema.json",
		ExecutableRecipeV39ID, CommandSourceRegistryV38ID,
	)
}

// ValidateExecutableRecipeV40 verifies the Native V54 sanitized artifact-size
// diagnostic successor while preserving the executable topology.
func ValidateExecutableRecipeV40(recipe, sourceLock map[string]any) error {
	return validateExecutableRecipe(
		recipe, sourceLock, "native-bootstrap-recipe.v40.schema.json",
		ExecutableRecipeV40ID, CommandSourceRegistryV39ID,
	)
}

// ValidateExecutableRecipeV41 verifies the Native V55 sanitized received-digest
// diagnostic successor while preserving the executable topology.
func ValidateExecutableRecipeV41(recipe, sourceLock map[string]any) error {
	return validateExecutableRecipe(
		recipe, sourceLock, "native-bootstrap-recipe.v41.schema.json",
		ExecutableRecipeV41ID, CommandSourceRegistryV40ID,
	)
}

// ValidateExecutableRecipeV42 verifies the Native V56 exact MarkupSafe
// provenance byte-and-digest authority repair and executable topology.
func ValidateExecutableRecipeV42(recipe, sourceLock map[string]any) error {
	return validateExecutableRecipe(
		recipe, sourceLock, "native-bootstrap-recipe.v42.schema.json",
		ExecutableRecipeV42ID, CommandSourceRegistryV41ID,
	)
}

// ValidateExecutableRecipeV43 verifies the Native V57 bounded complete PEP
// 740 provenance profile and executable topology.
func ValidateExecutableRecipeV43(recipe, sourceLock map[string]any) error {
	return validateExecutableRecipe(
		recipe, sourceLock, "native-bootstrap-recipe.v43.schema.json",
		ExecutableRecipeV43ID, CommandSourceRegistryV42ID,
	)
}

// ValidateExecutableRecipeV44 verifies the Native V58 bounded complete
// packaging PEP 740 provenance profile and executable topology.
func ValidateExecutableRecipeV44(recipe, sourceLock map[string]any) error {
	return validateExecutableRecipe(
		recipe, sourceLock, "native-bootstrap-recipe.v44.schema.json",
		ExecutableRecipeV44ID, CommandSourceRegistryV43ID,
	)
}

// ValidateExecutableRecipeV45 verifies the Native V59 exact live-bootstrap
// archive-root binding and executable topology.
func ValidateExecutableRecipeV45(recipe, sourceLock map[string]any) error {
	return validateExecutableRecipe(
		recipe, sourceLock, "native-bootstrap-recipe.v45.schema.json",
		ExecutableRecipeV45ID, CommandSourceRegistryV44ID,
	)
}

// ValidateExecutableRecipeV46 verifies the Native V60 bounded derived Debian
// snapshot redirect profile and executable topology.
func ValidateExecutableRecipeV46(recipe, sourceLock map[string]any) error {
	return validateExecutableRecipe(
		recipe, sourceLock, "native-bootstrap-recipe.v46.schema.json",
		ExecutableRecipeV46ID, CommandSourceRegistryV45ID,
	)
}

// ValidateExecutableRecipeV47 verifies the Native V61 per-descriptor derived
// Debian transport proof and content-deduplication topology.
func ValidateExecutableRecipeV47(recipe, sourceLock map[string]any) error {
	return validateExecutableRecipe(
		recipe, sourceLock, "native-bootstrap-recipe.v47.schema.json",
		ExecutableRecipeV47ID, CommandSourceRegistryV46ID,
	)
}

// ValidateExecutableRecipeV48 verifies the Native V62 canonical transport
// observation number successor and executable topology.
func ValidateExecutableRecipeV48(recipe, sourceLock map[string]any) error {
	return validateExecutableRecipe(
		recipe, sourceLock, "native-bootstrap-recipe.v48.schema.json",
		ExecutableRecipeV48ID, CommandSourceRegistryV47ID,
	)
}

func validateExecutableRecipe(
	recipe, sourceLock map[string]any,
	schema string,
	recipeID string,
	registryID string,
) error {
	if recipe["schema"] != SchemaPrefix+schema {
		return errors.New("executable recipe schema mismatch")
	}
	if recipe["recipe_id"] != recipeID {
		return errors.New("executable recipe authority mismatch")
	}
	if err := VerifyCount(recipe, "command_row_count", "command_rows", 33); err != nil {
		return fmt.Errorf("executable recipe command closure: %w", err)
	}
	if err := VerifyCount(recipe, "test_row_count", "test_rows", 5); err != nil {
		return fmt.Errorf("executable recipe test closure: %w", err)
	}
	if hasNonclaim(recipe, "NO_COMPILER_BUILD") {
		return errors.New("executable recipe retains NO_COMPILER_BUILD")
	}
	sourceRows, err := Array(sourceLock, "rows")
	if err != nil {
		return errors.New("source lock rows are absent")
	}
	sourceDigests := make(map[string]string, len(sourceRows))
	for _, raw := range sourceRows {
		row, ok := raw.(map[string]any)
		if !ok {
			return errors.New("source lock row is invalid")
		}
		sourceID, sourceErr := String(row, "source_id")
		digest, digestErr := String(row, "sha256")
		if sourceErr != nil || digestErr != nil || !IsSHA256(digest) {
			return errors.New("source lock row identity is invalid")
		}
		if _, duplicate := sourceDigests[sourceID]; duplicate {
			return errors.New("duplicate source lock member")
		}
		sourceDigests[sourceID] = digest
	}
	registry, err := Object(recipe, "command_registry")
	if err != nil {
		return errors.New("command registry is absent")
	}
	if registry["registry_id"] != registryID {
		return errors.New("command registry authority mismatch")
	}
	registryRows, err := Array(registry, "rows")
	if err != nil {
		return errors.New("command registry rows are absent")
	}
	commandSources := make(map[string]struct{}, len(registryRows))
	for _, raw := range registryRows {
		row, ok := raw.(map[string]any)
		if !ok {
			return errors.New("command registry row is invalid")
		}
		rowID, rowErr := String(row, "row_id")
		if rowErr != nil || !IsSHA256(rowID) {
			return errors.New("command registry row ID is invalid")
		}
		commandSources[rowID] = struct{}{}
	}
	commands, _ := Array(recipe, "command_rows")
	seenRows := make(map[string]map[string]struct{}, len(commands))
	observedStages := make(map[string]map[string]struct{}, len(executableRecipeStages))
	laneRows := make(map[string]map[string]struct{}, 5)
	for index, raw := range commands {
		row, ok := raw.(map[string]any)
		if !ok {
			return errors.New("recipe command row is invalid")
		}
		ordinal, ordinalErr := Integer(row, "ordinal")
		rowID, rowErr := String(row, "row_id")
		phase, phaseErr := String(row, "phase")
		stage, stageErr := String(row, "stage")
		commandSource, sourceErr := String(row, "command_source_row_id")
		if ordinalErr != nil || ordinal != index || rowErr != nil ||
			!IsSHA256(rowID) || phaseErr != nil || stageErr != nil ||
			sourceErr != nil {
			return errors.New("recipe command scalar is invalid")
		}
		if _, duplicate := seenRows[rowID]; duplicate {
			return errors.New("duplicate recipe command row ID")
		}
		if _, current := executableRecipeStages[phase]; !current {
			return errors.New("recipe command phase is invalid")
		}
		if _, current := executableRecipeStages[phase][stage]; !current {
			return fmt.Errorf("required compiler stage is absent or replaced: %s", stage)
		}
		if observedStages[phase] == nil {
			observedStages[phase] = map[string]struct{}{}
		}
		if _, duplicate := observedStages[phase][stage]; duplicate {
			return errors.New("duplicate recipe stage")
		}
		observedStages[phase][stage] = struct{}{}
		if _, current := commandSources[commandSource]; !current {
			return errors.New("stale command source row ID")
		}
		dependencies, dependencyErr := Array(row, "dependencies")
		if dependencyErr != nil {
			return dependencyErr
		}
		if err := verifyArrayCount(row, "dependency_count", len(dependencies)); err != nil {
			return err
		}
		dependencySet := make(map[string]struct{}, len(dependencies))
		for _, dependencyRaw := range dependencies {
			dependency, ok := dependencyRaw.(string)
			if !ok {
				return errors.New("dependency ID is invalid")
			}
			if _, prior := seenRows[dependency]; !prior {
				return errors.New("recipe dependency is missing, stale, or cyclic")
			}
			if _, duplicate := dependencySet[dependency]; duplicate {
				return errors.New("duplicate recipe dependency")
			}
			dependencySet[dependency] = struct{}{}
		}
		outputs, outputErr := validateRecipeOutputs(row)
		if outputErr != nil {
			return outputErr
		}
		if err := validateExecutableReference(
			row["executable"], commandSources, sourceDigests, seenRows,
			dependencySet,
		); err != nil {
			return err
		}
		inputs, inputErr := Array(row, "inputs")
		if inputErr != nil {
			return inputErr
		}
		if err := verifyArrayCount(row, "input_count", len(inputs)); err != nil {
			return err
		}
		for inputIndex, inputRaw := range inputs {
			if err := validateObjectReference(
				inputRaw, inputIndex, sourceDigests, seenRows, dependencySet,
			); err != nil {
				return err
			}
		}
		seenRows[rowID] = outputs
		if phase == "LANE" {
			laneRows[rowID] = outputs
		}
	}
	for phase, expected := range executableRecipeStages {
		if len(observedStages[phase]) != len(expected) {
			return fmt.Errorf("%s compiler topology is incomplete", phase)
		}
	}
	tests, _ := Array(recipe, "test_rows")
	testedLanes := make(map[string]struct{}, len(tests))
	for index, raw := range tests {
		row, ok := raw.(map[string]any)
		if !ok {
			return errors.New("recipe test row is invalid")
		}
		ordinal, ordinalErr := Integer(row, "ordinal")
		commandRowID, commandErr := String(row, "command_row_id")
		if ordinalErr != nil || ordinal != index || commandErr != nil {
			return errors.New("recipe test scalar is invalid")
		}
		if _, lane := laneRows[commandRowID]; !lane {
			return errors.New("recipe test does not bind a lane command")
		}
		if _, duplicate := testedLanes[commandRowID]; duplicate {
			return errors.New("duplicate lane test")
		}
		inputs, inputErr := Array(row, "inputs")
		if inputErr != nil || len(inputs) != 1 || inputs[0] != commandRowID {
			return errors.New("recipe test input does not bind its lane command")
		}
		if err := verifyArrayCount(row, "input_count", len(inputs)); err != nil {
			return err
		}
		expectedOutputs, outputErr := Array(row, "expected_outputs")
		if outputErr != nil {
			return outputErr
		}
		if err := verifyArrayCount(
			row, "expected_output_count", len(expectedOutputs),
		); err != nil {
			return err
		}
		laneOutputs := laneRows[commandRowID]
		if len(expectedOutputs) != len(laneOutputs) {
			return errors.New("recipe test output closure differs from lane outputs")
		}
		for _, outputRaw := range expectedOutputs {
			output, ok := outputRaw.(string)
			if !ok {
				return errors.New("recipe test output is invalid")
			}
			if _, found := laneOutputs[output]; !found {
				return errors.New("recipe test output is not produced by its lane")
			}
		}
		testedLanes[commandRowID] = struct{}{}
	}
	if len(testedLanes) != len(laneRows) {
		return errors.New("lane test closure is incomplete")
	}
	return nil
}

func hasNonclaim(recipe map[string]any, target string) bool {
	value, err := Object(recipe, "nonclaims")
	if err != nil {
		return false
	}
	claims, err := Array(value, "claims")
	if err != nil {
		return false
	}
	for _, raw := range claims {
		if raw == target {
			return true
		}
	}
	return false
}

func verifyArrayCount(value map[string]any, key string, length int) error {
	count, err := Integer(value, key)
	if err != nil || count != length {
		return fmt.Errorf("%s does not match array cardinality", key)
	}
	return nil
}

func validateRecipeOutputs(row map[string]any) (map[string]struct{}, error) {
	outputs, err := Array(row, "outputs")
	if err != nil || len(outputs) == 0 {
		return nil, errors.New("recipe command outputs are absent")
	}
	if err := verifyArrayCount(row, "output_count", len(outputs)); err != nil {
		return nil, err
	}
	result := make(map[string]struct{}, len(outputs))
	for index, raw := range outputs {
		output, ok := raw.(map[string]any)
		if !ok {
			return nil, errors.New("recipe output reference is invalid")
		}
		ordinal, ordinalErr := Integer(output, "ordinal")
		name, nameErr := String(output, "name")
		if ordinalErr != nil || ordinal != index || nameErr != nil {
			return nil, errors.New("recipe output reference order is invalid")
		}
		if _, duplicate := result[name]; duplicate {
			return nil, errors.New("duplicate recipe output")
		}
		result[name] = struct{}{}
	}
	return result, nil
}

func validateExecutableReference(
	raw any, commandSources map[string]struct{}, sourceDigests map[string]string,
	priorRows map[string]map[string]struct{}, dependencies map[string]struct{},
) error {
	value, ok := raw.(map[string]any)
	if !ok {
		return errors.New("executable reference is invalid")
	}
	kind, err := String(value, "kind")
	if err != nil {
		return err
	}
	switch kind {
	case "G0_COMMAND_SOURCE":
		rowID, ok := value["command_source_row_id"].(string)
		if !ok {
			return errors.New("G0 command source row is absent")
		}
		if _, current := commandSources[rowID]; !current {
			return errors.New("stale G0 executable command row")
		}
	case "SOURCE_LOCK_MEMBER":
		return validateSourceReference(value, sourceDigests)
	case "PRIOR_COMMAND_OUTPUT":
		return validatePriorReference(value, priorRows, dependencies)
	default:
		return errors.New("executable reference kind is invalid")
	}
	return nil
}

func validateObjectReference(
	raw any, ordinal int, sourceDigests map[string]string,
	priorRows map[string]map[string]struct{}, dependencies map[string]struct{},
) error {
	value, ok := raw.(map[string]any)
	if !ok {
		return errors.New("object reference is invalid")
	}
	observed, err := Integer(value, "ordinal")
	if err != nil || observed != ordinal {
		return errors.New("object reference order is invalid")
	}
	kind, err := String(value, "kind")
	if err != nil {
		return err
	}
	switch kind {
	case "SOURCE_LOCK_MEMBER":
		return validateSourceReference(value, sourceDigests)
	case "PRIOR_COMMAND_OUTPUT":
		return validatePriorReference(value, priorRows, dependencies)
	default:
		return errors.New("object reference kind is invalid")
	}
}

func validateSourceReference(value map[string]any, sourceDigests map[string]string) error {
	sourceID, ok := value["source_id"].(string)
	if !ok {
		return errors.New("source reference ID is absent")
	}
	expected, ok := value["expected_sha256"].(string)
	if !ok || !IsSHA256(expected) {
		return errors.New("source reference digest is absent")
	}
	actual, found := sourceDigests[sourceID]
	if !found {
		return fmt.Errorf("source lock member is absent: %s", sourceID)
	}
	if actual != expected {
		return fmt.Errorf("compiler source digest mismatch: %s", sourceID)
	}
	return nil
}

func validatePriorReference(
	value map[string]any, priorRows map[string]map[string]struct{},
	dependencies map[string]struct{},
) error {
	producer, ok := value["producer_row_id"].(string)
	if !ok {
		return errors.New("prior output producer is absent")
	}
	output, ok := value["output_name"].(string)
	if !ok {
		return errors.New("prior output name is absent")
	}
	outputs, found := priorRows[producer]
	if !found {
		return errors.New("prior output producer is missing, stale, or cyclic")
	}
	if _, declared := dependencies[producer]; !declared {
		return errors.New("prior output producer is not a dependency")
	}
	if _, found := outputs[output]; !found {
		return errors.New("prior command output is absent")
	}
	return nil
}
