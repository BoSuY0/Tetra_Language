package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"tetra_language/internal/strictjson"
	"tetra_language/tools/internal/v1roadmapexec/canonical"
)

const (
	capabilityID  = "CAP-NATIVE-SOURCE-CAPTURE-V1"
	profileID     = "native-source-capture-v1"
	networkPolicy = "DIRECT_ANONYMOUS_HTTPS_NO_PROXY_V1"

	recipePath              = "docs/release/v1_0/native-bootstrap-recipe.v48.json"
	recipeSHA256            = "d1e6077ed5f360d49da35ebf315d5bf570b03da591c4654f71763f24174978d4"
	recipeID                = "a524d4e9fd83bdaac06afbb020f3fd0c286e5ecee67e4f09eddaaa278c75597f"
	registryID              = "028b65f126cff88f16091566d2afd2c412e17f8b2206064de5eead9d740757eb"
	destinationSetSHA256    = "7c216c0496852d08141eb0f28fcaf23623fcac5bd05ee136a554c018a05062d5"
	v61RecipePath           = "docs/release/v1_0/native-bootstrap-recipe.v47.json"
	v61RecipeSHA256         = "cbeafb7e31a9264ec37c9730fb3328851d83a67a292dad26c70bb96419c17fa1"
	v61RegistryID           = "2175b0751f1291f589d614a78c7b68aa2792a607159d1b4d9dba5871268dc64f"
	v61DestinationSetSHA256 = "b3f300a83d9349c0cccff3a8150a0fa0afcea3eb16f5e9bc7d2d936f3bc7e270"
	v60RecipePath           = "docs/release/v1_0/native-bootstrap-recipe.v46.json"
	v60RecipeSHA256         = "a706ec39af6a62ba7ef094d974340c80dedd62d983c6e4cc8fa64e405f3bced5"
	v60RegistryID           = "61f31b943383ebd5ac2aadaf221a3f17f90684d758a640a36d54ee9803bbf084"
	v60DestinationSetSHA256 = "03b5cf1849bab0b8d8d6c8c78c34d24e7c51753e3b352766a966bf15b4f3e7b4"
	v59RecipePath           = "docs/release/v1_0/native-bootstrap-recipe.v45.json"
	v59RecipeSHA256         = "ff6cb34a2221fadfff19bf15408d0be99388121906c3009174941f8599bfe930"
	v59RegistryID           = "88e098b7eb466dbc7477231626b646577ffaa45c234d65681988f1d2c508153b"
	v59DestinationSetSHA256 = "fcc6ee233f416c97947488b395a78e17fa57626986d81b50f5da49a4cd6592bf"
	v58RecipePath           = "docs/release/v1_0/native-bootstrap-recipe.v44.json"
	v58RecipeSHA256         = "b3e3e2490c768901d1090d71424996dd04ce6c768e0319e10b4b2f40b8eafe09"
	v58RegistryID           = "240de6e4f85122c22db755a62fe8f8b3033d130c7342468674ec4372d3def93b"
	v58DestinationSetSHA256 = "ce3d7b1d69a4d577c0d481b73fd47d009911408da4c6caa271556403049179aa"
	v57RecipePath           = "docs/release/v1_0/native-bootstrap-recipe.v43.json"
	v57RecipeSHA256         = "6b575fc236b48b48be951fe62fd49ab10ebf658acb36b15d3b0476d9b8b1e181"
	v57RegistryID           = "d0c6bb05d45ef36c29a191ff7e6b217dabee4ea39cf86ba4ec4303c74ca0e861"
	v57DestinationSetSHA256 = "12722eaf1473e231b3e955bff8434607e4d3019298827218bb2a0a7e7aa4458a"
	v56RecipePath           = "docs/release/v1_0/native-bootstrap-recipe.v42.json"
	v56RecipeSHA256         = "b03626f33e8d1c832590db7fdc350f19762c718f601548c6ecd3dfd244bd69cf"
	v56RegistryID           = "2b7144470a90739b3a6a8b6902b1ca3c54a0459f6826a74def262cda3b990cac"
	v56DestinationSetSHA256 = "ce795ddde8bdf1c8837b7b99788c537109b1ff5ae7119ffccbcfbd7bcdda69d8"
	v55RecipePath           = "docs/release/v1_0/native-bootstrap-recipe.v41.json"
	v55RecipeSHA256         = "01143b6bfa1644d03835b48b1d51d518499f6066f1acca9748378666a4d489b9"
	v55RegistryID           = "db870389b2c04153bc16dfa2f518a800da1548568b32f0582a6fc8451513242e"
	v55DestinationSetSHA256 = "047e0353979b5efc2921d4846b5a15f25b0659c20c85dfab2086f1a06c489cfa"
	v54RecipePath           = "docs/release/v1_0/native-bootstrap-recipe.v40.json"
	v54RecipeSHA256         = "bfeaf10377eee0c4d56b46aa9852c658ed3e90c1ce9f452b0ab7f121df75f5a4"
	v54RegistryID           = "d8fc4102de4a981e0ba0d851e03408e50a0bf6511234c8e3af1d6d33a59d4ffc"
	v54DestinationSetSHA256 = "5bdb0a09d4711f05213510610a2968fe2c69313fec9a37f99b2e109011b9adfe"
	v53RecipePath           = "docs/release/v1_0/native-bootstrap-recipe.v39.json"
	v53RecipeSHA256         = "699897d04d200f838e00b5244ec455c5c3e142dfdb23bdad560aed20977f5a82"
	v53RegistryID           = "81a0b789eff0bfc520331dbd068cd10bcc6c42549d9748826a8b2b1248496724"
	v53DestinationSetSHA256 = "707611930b833f2866dd2306043f2dc8550d755544944ea1b4ad47f95117ac74"
	v52RecipePath           = "docs/release/v1_0/native-bootstrap-recipe.v38.json"
	v52RecipeSHA256         = "ae80def04caf92e61b508ff71b21d585fcd6921bbdf2891f29b4f9156548d0c8"
	v52RegistryID           = "2a887ac4b945b604a7259efcad62ace7db3536bf6af6cf0257a4e3fba954ced5"
	v52DestinationSetSHA256 = "c2fa0eee9c047551c5430338d396ed4af590537730a567201acf8f2bc430f210"
	v51RecipePath           = "docs/release/v1_0/native-bootstrap-recipe.v37.json"
	v51RecipeSHA256         = "f9c7dfa11b41c6f46a159d59b49f993b115abf6ea38486f56af789821d32747c"
	v51RegistryID           = "fb10b6e7a15673dfd874f4c254ecd47ef028a46b1335bc3eaeb8288141155c23"
	v51DestinationSetSHA256 = "a12462450bbb593fbd5d93933e94dd6ffad54ad5660c8b8d1c3d7d2fe55ceebe"
	v50RecipePath           = "docs/release/v1_0/native-bootstrap-recipe.v36.json"
	v50RecipeSHA256         = "a9e4081ecb3dad302eb0f9e8e793ce9cf0319bde9236776007240a695d04d460"
	v50RegistryID           = "4225390969769a5d54131918bd624557decdad62dcf73142e132b1453a74f621"
	v50DestinationSetSHA256 = "975927469d7c28333a30b60da59906a8148254cf6e1c82fc9f7c6a352595eb8f"
	v49RecipePath           = "docs/release/v1_0/native-bootstrap-recipe.v35.json"
	v49RecipeSHA256         = "f656104260c47375b51c5f846681f8d39bb362d1b38d42e1f7a5d9908f3742b9"
	v49RegistryID           = "18525b77cfc32e7655468b48e13662876e53d3f72eb9e69c02b6f677a7e5ca1c"
	v49DestinationSetSHA256 = "58a40b48b770c46751d7c95705bf5f74ed93cb39931b4a5dd86df43a11ca5812"
	v48RecipePath           = "docs/release/v1_0/native-bootstrap-recipe.v34.json"
	v48RecipeSHA256         = "b64e05e6a4f473bca770f4a31df32ae0466b35467224e2206e863467f0a0299b"
	v48RegistryID           = "a8951a6ef06a6deb0ff67e984b19211e38f6a62f7bbb045c11a60525bb6b8abe"
	v48DestinationSetSHA256 = "cc05e335e38430cb412ce21833e6b704420d2f4e304ce93123da3f1f009b2108"
	v47RecipePath           = "docs/release/v1_0/native-bootstrap-recipe.v33.json"
	v47RecipeSHA256         = "0e6c6a173d87e18c3bf3f0ec16516bbeaa2da406a2030682b57464436480aa57"
	v47RegistryID           = "1bace7214a1fabe189a6f91563014cfbd639e3714e7e80a3200ce5415918aac2"
	v47DestinationSetSHA256 = "a5938c3af7d6534ed5680ad75b83548815e34dbcf2097cc6fc1d769f97a04322"
	v46RecipePath           = "docs/release/v1_0/native-bootstrap-recipe.v32.json"
	v46RecipeSHA256         = "361857d9d5bdef0379086f79f917dfee9b7a4da0ee14a9dbbe60a5eb85b00eff"
	v46RegistryID           = "942eabeaeba94950aea60362e3dbc6b9405839c230f80ccdaa449f6984892638"
	v46DestinationSetSHA256 = "63fad95257548adcac6545ee150bc9207c7bc5159ebf91206588d8e4ec338282"
	v45RecipePath           = "docs/release/v1_0/native-bootstrap-recipe.v31.json"
	v45RecipeSHA256         = "5b7e5d3c0d715fad1ab1bbc0b142988c5610bd43d378a9baacd3473768c5ca82"
	v45RegistryID           = "74120f9ef2457868d1eb76d52c6e806c933d03d258f1ccee1a5c7fd2c4a36a74"
	v45DestinationSetSHA256 = "baf22e57b64cd1a32a773801f9d09e71c16c67e397fd2e32a8f4e44e0a88cf7e"
	v44RecipePath           = "docs/release/v1_0/native-bootstrap-recipe.v30.json"
	v44RecipeSHA256         = "e7387afe909bc7672ad4f4c25554d03100e9608f7c343518eda2957caaa56e55"
	v44RegistryID           = "0849067bc9b6b9dfabe0e8befe4eea3a88b48bda3e01247dc9a5cc50154710b8"
	v44DestinationSetSHA256 = "0527d555cb3323f979218229985f9e9dd19f00fa88921bcdd71c1e60f1877bfb"
	v43RecipePath           = "docs/release/v1_0/native-bootstrap-recipe.v29.json"
	v43RecipeSHA256         = "e8764a31c525344f113a95ad375dcff319fadc0828e5f2479b5eb5023f635651"
	v43RegistryID           = "bb77dd1d9ea4f8d65df877fd53489febf82150e2f3281682c4e0fd96342eb7ea"
	v43DestinationSetSHA256 = "990f6cb9ffffa2625f77a68dab3e82110e02ba1e85c77e94cd92ce3687fee029"
	v42RecipePath           = "docs/release/v1_0/native-bootstrap-recipe.v28.json"
	v42RecipeSHA256         = "d2a88cb3004bb7678b5a579ffa4c90f5a1c2324cad1e0e1f4e8f6209dd4a1421"
	v42RegistryID           = "b1842136c57ad3c9d05124a16b27219a751504097c3b213ac3a769c7e5dcc33e"
	v42DestinationSetSHA256 = "cd9f7ec268d5c95cf275025da69c16256f4e64e8222e2a5af89bad8d6313c749"
	v41RecipePath           = "docs/release/v1_0/native-bootstrap-recipe.v27.json"
	v41RecipeSHA256         = "7cfffd323c6b4c0e931ea77188f1b6cbaf5f3f597ea89600027309b77b64caa4"
	v41RegistryID           = "f43fa7a107105b51a855ae4fa75140f4bca4e11047a606c5d33b121d1aeffcc3"
	v41DestinationSetSHA256 = "59576f8dcb5cb08e36e7b5f8a7eef7db09074a78d458e8fde5d79d8de290fa2d"
	v40RecipePath           = "docs/release/v1_0/native-bootstrap-recipe.v26.json"
	v40RecipeSHA256         = "cad95d61c58ad7789f2b0c84065031f66fcaa8447c83978faa72144895eadafe"
	v40RegistryID           = "312b264c576a2d320bc23b85ea1a37f58585441d059a00b701f5ded99462b7bb"
	v40DestinationSetSHA256 = "7d740c7f917e5267440ed62dfcd3b0e11047f92dcb49997482433d73ed4e9f1b"
	v39RecipePath           = "docs/release/v1_0/native-bootstrap-recipe.v25.json"
	v39RecipeSHA256         = "a6eb2592d0cb9d2f0cb801ba93399d7a62a8ae0d8947c816c784a2aec9f70127"
	v39RegistryID           = "f10b95027385c23092c8a194775bd57c9dc9094359da5b222d5038f59f546cc0"
	v39DestinationSetSHA256 = "99aacbfabf782d1830dd1783c3813101197fe6f66d666fce0bf914ff5a3ca98a"
	v38RecipePath           = "docs/release/v1_0/native-bootstrap-recipe.v24.json"
	v38RecipeSHA256         = "892e410ae7981357801d771351f85a135915de3d6401e2dfcd47a82192fb73a8"
	v38RegistryID           = "43b1282129d3ba157dd4fe076e658275327d550403a2969a62b03795dc7f4bcb"
	v38DestinationSetSHA256 = "da1a88fb866013e00a3999550ff4cdb9549ab36b7b15de0ff60f7d8544a14e36"
	v37RecipePath           = "docs/release/v1_0/native-bootstrap-recipe.v23.json"
	v37RecipeSHA256         = "7073ea83c45c1e0104bf7bba341008baad655d6535c1afc44befb29aba9bf406"
	v37RegistryID           = "39e8c340b0a68835a62bd4075c8353cd05fc8b776e89e3c2abebeca18819da58"
	v37DestinationSetSHA256 = "95b9d943861f4510d64cff66b1f7e1f418a15861f46569679d9faef008e2a207"
	v36RecipePath           = "docs/release/v1_0/native-bootstrap-recipe.v22.json"
	v36RecipeSHA256         = "0cc9de3588f77e680b839ec3cd9ec79626030da8bce0ea3e67294e86b543a7b6"
	v36RegistryID           = "06496f8ba11f85b75c4a52286483689a8a8483dc4e672d5b61367cb083198bd3"
	v36DestinationSetSHA256 = "333cbe4a713c8d2dff1d2e6e0399bab9c7487afe1a80786a6ea2453ffe26c011"
	v35RecipePath           = "docs/release/v1_0/native-bootstrap-recipe.v21.json"
	v35RecipeSHA256         = "5e8455a128504b2c1425f24a8797674a7250c23cf2f53aeb560cc6cfafc380d1"
	v35RegistryID           = "e7b1360c274b4e53da3254f9b4834ed12bc0f6a099c6b7e22c810c15441169dd"
	v35DestinationSetSHA256 = "f1cc4fa2b73737dd5a63157697312c7d598bbf8c43bfc424a8266a80015931c9"
	v34RecipePath           = "docs/release/v1_0/native-bootstrap-recipe.v20.json"
	v34RecipeSHA256         = "933955411c6a964fbdf1318c897e4a857a0cbe8ef29751c41b638f823d944f7e"
	v34RegistryID           = "ae84bb00d562303c45d5f41dabe52837f89aedf8eb7a994c3c46ce8b673ace61"
	v34DestinationSetSHA256 = "cb78c1c8d4ab5fc3e8fcbe1494e8b964ff58e1b28e96712fa5665fc790a66253"
	v31RecipePath           = "docs/release/v1_0/native-bootstrap-recipe.v17.json"
	v31RecipeSHA256         = "e6c94c07b421bca1663b49342f2e4dede52e785938b06889637346a72550f1fd"
	v31RegistryID           = "cd06506de68b8f6a3b2aa1208d5979db2726b6a4721ae8c465f6547bca696052"
	v31DestinationSetSHA256 = "0fbf84bcce26b4a665fbf5038f6808be64b93c15fca73fc2b8e3047e1bb8b073"
	caBundlePath            = "tools/roadmapexec/capsule/ca/ca-bundle.pem"
	caBundleSHA256          = "d008b552aa3f17669946adec8aea3e2cec421f6daed602561cd56a28992f6aa5"
	caBundleBytes           = 185859
	keyringSHA256           = "506b815cbb32d9b6066b4a2aa524071e071761e7e7f68c3ac74f3061ba852017"
	keyringBytes            = 55918

	intelOutput      = "reports/v1_0/provenance/native-toolchain-v62/source-intel"
	amdOutput        = "reports/v1_0/provenance/native-toolchain-v62/source-amd"
	v61IntelOutput   = "reports/v1_0/provenance/native-toolchain-v61/source-intel"
	v61AMDOutput     = "reports/v1_0/provenance/native-toolchain-v61/source-amd"
	v60IntelOutput   = "reports/v1_0/provenance/native-toolchain-v60/source-intel"
	v60AMDOutput     = "reports/v1_0/provenance/native-toolchain-v60/source-amd"
	v59IntelOutput   = "reports/v1_0/provenance/native-toolchain-v59/source-intel"
	v59AMDOutput     = "reports/v1_0/provenance/native-toolchain-v59/source-amd"
	v58IntelOutput   = "reports/v1_0/provenance/native-toolchain-v58/source-intel"
	v58AMDOutput     = "reports/v1_0/provenance/native-toolchain-v58/source-amd"
	v57IntelOutput   = "reports/v1_0/provenance/native-toolchain-v57/source-intel"
	v57AMDOutput     = "reports/v1_0/provenance/native-toolchain-v57/source-amd"
	v56IntelOutput   = "reports/v1_0/provenance/native-toolchain-v56/source-intel"
	v56AMDOutput     = "reports/v1_0/provenance/native-toolchain-v56/source-amd"
	v55IntelOutput   = "reports/v1_0/provenance/native-toolchain-v55/source-intel"
	v55AMDOutput     = "reports/v1_0/provenance/native-toolchain-v55/source-amd"
	v54IntelOutput   = "reports/v1_0/provenance/native-toolchain-v54/source-intel"
	v54AMDOutput     = "reports/v1_0/provenance/native-toolchain-v54/source-amd"
	v53IntelOutput   = "reports/v1_0/provenance/native-toolchain-v53/source-intel"
	v53AMDOutput     = "reports/v1_0/provenance/native-toolchain-v53/source-amd"
	v52IntelOutput   = "reports/v1_0/provenance/native-toolchain-v52/source-intel"
	v52AMDOutput     = "reports/v1_0/provenance/native-toolchain-v52/source-amd"
	v51IntelOutput   = "reports/v1_0/provenance/native-toolchain-v51/source-intel"
	v51AMDOutput     = "reports/v1_0/provenance/native-toolchain-v51/source-amd"
	v50IntelOutput   = "reports/v1_0/provenance/native-toolchain-v50/source-intel"
	v50AMDOutput     = "reports/v1_0/provenance/native-toolchain-v50/source-amd"
	v49IntelOutput   = "reports/v1_0/provenance/native-toolchain-v49/source-intel"
	v49AMDOutput     = "reports/v1_0/provenance/native-toolchain-v49/source-amd"
	v48IntelOutput   = "reports/v1_0/provenance/native-toolchain-v48/source-intel"
	v48AMDOutput     = "reports/v1_0/provenance/native-toolchain-v48/source-amd"
	v47IntelOutput   = "reports/v1_0/provenance/native-toolchain-v47/source-intel"
	v47AMDOutput     = "reports/v1_0/provenance/native-toolchain-v47/source-amd"
	v46IntelOutput   = "reports/v1_0/provenance/native-toolchain-v46/source-intel"
	v46AMDOutput     = "reports/v1_0/provenance/native-toolchain-v46/source-amd"
	v45IntelOutput   = "reports/v1_0/provenance/native-toolchain-v45/source-intel"
	v45AMDOutput     = "reports/v1_0/provenance/native-toolchain-v45/source-amd"
	v44IntelOutput   = "reports/v1_0/provenance/native-toolchain-v44/source-intel"
	v44AMDOutput     = "reports/v1_0/provenance/native-toolchain-v44/source-amd"
	v43IntelOutput   = "reports/v1_0/provenance/native-toolchain-v43/source-intel"
	v43AMDOutput     = "reports/v1_0/provenance/native-toolchain-v43/source-amd"
	v42IntelOutput   = "reports/v1_0/provenance/native-toolchain-v42/source-intel"
	v42AMDOutput     = "reports/v1_0/provenance/native-toolchain-v42/source-amd"
	v41IntelOutput   = "reports/v1_0/provenance/native-toolchain-v41/source-intel"
	v41AMDOutput     = "reports/v1_0/provenance/native-toolchain-v41/source-amd"
	v40IntelOutput   = "reports/v1_0/provenance/native-toolchain-v40/source-intel"
	v40AMDOutput     = "reports/v1_0/provenance/native-toolchain-v40/source-amd"
	v39IntelOutput   = "reports/v1_0/provenance/native-toolchain-v39/source-intel"
	v39AMDOutput     = "reports/v1_0/provenance/native-toolchain-v39/source-amd"
	v38IntelOutput   = "reports/v1_0/provenance/native-toolchain-v38/source-intel"
	v38AMDOutput     = "reports/v1_0/provenance/native-toolchain-v38/source-amd"
	v37IntelOutput   = "reports/v1_0/provenance/native-toolchain-v37/source-intel"
	v37AMDOutput     = "reports/v1_0/provenance/native-toolchain-v37/source-amd"
	v36IntelOutput   = "reports/v1_0/provenance/native-toolchain-v36/source-intel"
	v36AMDOutput     = "reports/v1_0/provenance/native-toolchain-v36/source-amd"
	v35IntelOutput   = "reports/v1_0/provenance/native-toolchain-v35/source-intel"
	v35AMDOutput     = "reports/v1_0/provenance/native-toolchain-v35/source-amd"
	v34IntelOutput   = "reports/v1_0/provenance/native-toolchain-v34/source-intel"
	v34AMDOutput     = "reports/v1_0/provenance/native-toolchain-v34/source-amd"
	v31IntelOutput   = "reports/v1_0/provenance/native-toolchain-v31/source-intel"
	v31AMDOutput     = "reports/v1_0/provenance/native-toolchain-v31/source-amd"
	sourceLockOutput = "docs/release/v1_0/native-bootstrap-source-lock.v2.json"

	maxReceiptBytes     = 1 << 20
	maxInputBytes       = 16 << 20
	sysMemfdCreateAMD64 = 319
	mfdCloexec          = 0x0001
	mfdAllowSealing     = 0x0002
	fAddSeals           = 1033
	fGetSeals           = 1034
	fSealSeal           = 0x0001
	fSealShrink         = 0x0002
	fSealGrow           = 0x0004
	fSealWrite          = 0x0008
)

var allSeals = uintptr(fSealSeal | fSealShrink | fSealGrow | fSealWrite)

type capabilityBinding struct {
	SiteID                 string `json:"site_id"`
	IndependenceDomain     string `json:"independence_domain"`
	DestinationSetSHA256   string `json:"destination_set_sha256"`
	RecipeID               string `json:"recipe_id"`
	CommandRegistryID      string `json:"command_registry_id"`
	NetworkPolicy          string `json:"network_policy"`
	CredentialAbsenceProof string `json:"credential_absence_proof"`
	RepositoryAbsenceProof string `json:"repository_absence_proof"`
	SingleDNSResolution    bool   `json:"single_dns_resolution"`
}

type capabilityReceipt struct {
	Schema               string            `json:"schema"`
	CapabilityID         string            `json:"capability_id"`
	LeaseID              string            `json:"lease_id"`
	AttemptID            string            `json:"attempt_id"`
	Profile              string            `json:"profile"`
	IssuedAt             string            `json:"issued_at"`
	ExpiresAt            string            `json:"expires_at"`
	SingleAttempt        bool              `json:"single_attempt"`
	CredentialNames      []string          `json:"credential_names"`
	AuthorizationClasses []string          `json:"authorization_classes"`
	ReceiptSHA256        string            `json:"receipt_sha256"`
	Fixture              bool              `json:"fixture"`
	Binding              capabilityBinding `json:"binding"`
}

type captureOptions struct {
	Site, CapabilityReceipt, Keyring, OutputRoot string
}

type pairOptions struct {
	IntelRoot, AMDRoot string
}

type executionReceipt struct {
	Schema                  string `json:"schema"`
	Site                    string `json:"site"`
	CapabilityReceiptSHA256 string `json:"capability_receipt_sha256"`
	CaptureExecutableSHA256 string `json:"capture_executable_sha256"`
	RecipeSHA256            string `json:"recipe_sha256"`
	CABundleSHA256          string `json:"ca_bundle_sha256"`
	KeyringSHA256           string `json:"keyring_sha256"`
	CaptureReceiptSHA256    string `json:"capture_receipt_sha256"`
	ResponseSetSHA256       string `json:"response_set_sha256"`
	ExecutionID             string `json:"execution_id"`
}

type pairReceipt struct {
	Schema                       string `json:"schema"`
	IntelCapabilityReceiptSHA256 string `json:"intel_capability_receipt_sha256"`
	AMDCapabilityReceiptSHA256   string `json:"amd_capability_receipt_sha256"`
	IntelIndependenceDomain      string `json:"intel_independence_domain"`
	AMDIndependenceDomain        string `json:"amd_independence_domain"`
	IntelLeaseID                 string `json:"intel_lease_id"`
	AMDLeaseID                   string `json:"amd_lease_id"`
	IntelAttemptID               string `json:"intel_attempt_id"`
	AMDAttemptID                 string `json:"amd_attempt_id"`
	VerificationExecutableSHA256 string `json:"verification_executable_sha256"`
	SourceLockSHA256             string `json:"source_lock_sha256"`
	AuthenticationMatrixSHA256   string `json:"authentication_matrix_sha256"`
	TrustedRootSHA256            string `json:"trusted_root_sha256"`
	VerificationReceiptSHA256    string `json:"verification_receipt_sha256"`
	PairID                       string `json:"pair_id"`
}

func main() {
	if err := run(os.Args[1:], time.Now().UTC()); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(args []string, now time.Time) error {
	if len(args) == 0 {
		return usageError()
	}
	switch args[0] {
	case "capture-site":
		options, err := parseCaptureOptions(args[1:])
		if err != nil {
			return err
		}
		return captureSite(options, now)
	case "verify-pair":
		options, err := parsePairOptions(args[1:])
		if err != nil {
			return err
		}
		return verifyPair(options, now)
	default:
		return usageError()
	}
}

func usageError() error {
	return errors.New(
		"usage: run-native-bootstrap-source-capture capture-site " +
			"--site HOST_I|HOST_A --capability-receipt PATH --keyring PATH " +
			"--output-root PATH | verify-pair --intel-root PATH --amd-root PATH",
	)
}

func parseCaptureOptions(args []string) (captureOptions, error) {
	if len(args) != 8 || args[0] != "--site" || args[2] != "--capability-receipt" ||
		args[4] != "--keyring" || args[6] != "--output-root" {
		return captureOptions{}, usageError()
	}
	value := captureOptions{
		Site: args[1], CapabilityReceipt: args[3], Keyring: args[5], OutputRoot: args[7],
	}
	if value.Site != "HOST_I" && value.Site != "HOST_A" {
		return captureOptions{}, errors.New("CAPABILITY_PROFILE_MISMATCH: site is invalid")
	}
	return value, nil
}

func parsePairOptions(args []string) (pairOptions, error) {
	if len(args) != 4 || args[0] != "--intel-root" || args[2] != "--amd-root" {
		return pairOptions{}, usageError()
	}
	return pairOptions{IntelRoot: args[1], AMDRoot: args[3]}, nil
}

func captureSite(options captureOptions, now time.Time) error {
	repo, err := repositoryRoot()
	if err != nil {
		return err
	}
	expectedOutput := intelOutput
	if options.Site == "HOST_A" {
		expectedOutput = amdOutput
	}
	outputRoot, err := exactRepositoryPath(repo, options.OutputRoot, expectedOutput)
	if err != nil {
		return err
	}
	receiptRaw, receipt, err := loadCapabilityReceipt(
		options.CapabilityReceipt, options.Site, now, true,
	)
	if err != nil {
		return err
	}
	recipe, err := readExactRepositoryInput(repo, recipePath, recipeSHA256, -1)
	if err != nil {
		return err
	}
	caBundle, err := readExactRepositoryInput(repo, caBundlePath, caBundleSHA256, caBundleBytes)
	if err != nil {
		return err
	}
	keyring, err := readExactExternalInput(options.Keyring, keyringSHA256, keyringBytes)
	if err != nil {
		return err
	}
	if err := requireAbsent(outputRoot); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(outputRoot), 0o755); err != nil {
		return err
	}
	if err := os.Mkdir(outputRoot, 0o700); err != nil {
		return err
	}
	casRoot := filepath.Join(outputRoot, "cas")
	if err := os.Mkdir(casRoot, 0o700); err != nil {
		return err
	}
	capabilityPath := filepath.Join(outputRoot, "capability-receipt.v1.json")
	if err := writeExclusive(capabilityPath, receiptRaw, 0o600); err != nil {
		return err
	}
	binary, binarySHA, cleanup, err := buildTool(repo, "./tools/cmd/capture-native-bootstrap-sources")
	if err != nil {
		return err
	}
	defer cleanup()
	capturePath := filepath.Join(outputRoot, "capture-receipt.v2.json")
	responsePath := filepath.Join(outputRoot, "http-response-set.v1.json")
	if err := executeCapture(
		binary, options.Site, recipe, caBundle, keyring, casRoot, capturePath, responsePath,
	); err != nil {
		return err
	}
	captureSHA, err := digestRegularFile(capturePath)
	if err != nil {
		return err
	}
	responseSHA, err := digestRegularFile(responsePath)
	if err != nil {
		return err
	}
	execution := executionReceipt{
		Schema: "tetra.v1.native-source-capture-execution.v1", Site: options.Site,
		CapabilityReceiptSHA256: digestBytes(receiptRaw), CaptureExecutableSHA256: binarySHA,
		RecipeSHA256: recipeSHA256, CABundleSHA256: caBundleSHA256, KeyringSHA256: keyringSHA256,
		CaptureReceiptSHA256: captureSHA, ResponseSetSHA256: responseSHA,
	}
	execution.ExecutionID, err = identity(
		"tetra.v1.native-source-capture-execution.v1", execution, "execution_id",
	)
	if err != nil {
		return err
	}
	if err := writeCanonicalExclusive(
		filepath.Join(outputRoot, "capture-execution.v1.json"), execution,
	); err != nil {
		return err
	}
	return writeCanonicalStdout(map[string]any{
		"schema": "tetra.v1.native-source-capture-run-result.v1", "site": options.Site,
		"lease_id": receipt.LeaseID, "execution_id": execution.ExecutionID, "status": "PASS",
	})
}

func verifyPair(options pairOptions, now time.Time) error {
	repo, err := repositoryRoot()
	if err != nil {
		return err
	}
	intelRoot, err := exactRepositoryPath(repo, options.IntelRoot, intelOutput)
	if err != nil {
		return err
	}
	amdRoot, err := exactRepositoryPath(repo, options.AMDRoot, amdOutput)
	if err != nil {
		return err
	}
	intelRaw, intel, err := loadCapabilityReceipt(
		filepath.Join(intelRoot, "capability-receipt.v1.json"), "HOST_I", now, false,
	)
	if err != nil {
		return err
	}
	amdRaw, amd, err := loadCapabilityReceipt(
		filepath.Join(amdRoot, "capability-receipt.v1.json"), "HOST_A", now, false,
	)
	if err != nil {
		return err
	}
	if err := validatePairIndependence(intel, amd); err != nil {
		return err
	}
	recipe, err := readExactRepositoryInput(repo, recipePath, recipeSHA256, -1)
	if err != nil {
		return err
	}
	binary, binarySHA, cleanup, err := buildTool(repo, "./tools/cmd/verify-native-bootstrap-capture")
	if err != nil {
		return err
	}
	defer cleanup()
	sourceLock, err := exactRepositoryPath(repo, sourceLockOutput, sourceLockOutput)
	if err != nil {
		return err
	}
	if err := requireAbsent(sourceLock); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(sourceLock), 0o755); err != nil {
		return err
	}
	pairRoot := filepath.Join(intelRoot, "pair-verification")
	if err := os.Mkdir(pairRoot, 0o700); err != nil {
		return err
	}
	authenticationMatrix := filepath.Join(pairRoot, "source-authentication-matrix.v1.json")
	trustedRoot := filepath.Join(pairRoot, "sigstore-trusted-root.v1.json")
	verificationReceipt := filepath.Join(pairRoot, "validation-report.v1.json")
	if err := executeVerifier(
		binary,
		filepath.Join(intelRoot, "capture-receipt.v2.json"),
		filepath.Join(amdRoot, "capture-receipt.v2.json"),
		recipe,
		filepath.Join(intelRoot, "cas"),
		filepath.Join(amdRoot, "cas"),
		sourceLock,
		authenticationMatrix,
		trustedRoot,
		verificationReceipt,
	); err != nil {
		return err
	}
	pair := pairReceipt{
		Schema:                       "tetra.v1.native-source-capture-capability-pair.v1",
		IntelCapabilityReceiptSHA256: digestBytes(intelRaw),
		AMDCapabilityReceiptSHA256:   digestBytes(amdRaw),
		IntelIndependenceDomain:      intel.Binding.IndependenceDomain,
		AMDIndependenceDomain:        amd.Binding.IndependenceDomain,
		IntelLeaseID:                 intel.LeaseID,
		AMDLeaseID:                   amd.LeaseID,
		IntelAttemptID:               intel.AttemptID,
		AMDAttemptID:                 amd.AttemptID,
		VerificationExecutableSHA256: binarySHA,
	}
	for path, target := range map[string]*string{
		sourceLock:           &pair.SourceLockSHA256,
		authenticationMatrix: &pair.AuthenticationMatrixSHA256,
		trustedRoot:          &pair.TrustedRootSHA256,
		verificationReceipt:  &pair.VerificationReceiptSHA256,
	} {
		*target, err = digestRegularFile(path)
		if err != nil {
			return err
		}
	}
	pair.PairID, err = identity("tetra.v1.native-source-capture-capability-pair.v1", pair, "pair_id")
	if err != nil {
		return err
	}
	if err := writeCanonicalExclusive(
		filepath.Join(pairRoot, "capability-pair.v1.json"), pair,
	); err != nil {
		return err
	}
	return writeCanonicalStdout(map[string]any{
		"schema": "tetra.v1.native-source-capture-pair-result.v1", "pair_id": pair.PairID,
		"source_lock_sha256": pair.SourceLockSHA256, "status": "PASS",
	})
}

func validatePairIndependence(intel, amd capabilityReceipt) error {
	if intel.Binding.SiteID != "HOST_I" || amd.Binding.SiteID != "HOST_A" ||
		intel.LeaseID == amd.LeaseID || intel.AttemptID == amd.AttemptID ||
		intel.Binding.IndependenceDomain == amd.Binding.IndependenceDomain {
		return errors.New("SOURCE_CAPTURE_SITES_NOT_INDEPENDENT")
	}
	return nil
}

func loadCapabilityReceipt(
	path, site string,
	now time.Time,
	requireCurrent bool,
) ([]byte, capabilityReceipt, error) {
	raw, err := readBoundedRegular(path, maxReceiptBytes)
	if err != nil {
		return nil, capabilityReceipt{}, fmt.Errorf("CAPABILITY_ABSENT: %w", err)
	}
	if len(raw) < 2 || raw[len(raw)-1] != '\n' || raw[len(raw)-2] == '\n' {
		return nil, capabilityReceipt{}, errors.New(
			"CAPABILITY_PROFILE_MISMATCH: receipt transport is not canonical",
		)
	}
	canonicalRaw, err := canonical.CanonicalizeBounded(raw[:len(raw)-1], maxReceiptBytes)
	if err != nil || !bytes.Equal(canonicalRaw, raw[:len(raw)-1]) {
		return nil, capabilityReceipt{}, errors.New(
			"CAPABILITY_PROFILE_MISMATCH: receipt JSON is not canonical",
		)
	}
	var top map[string]json.RawMessage
	if err := strictjson.Decode(canonicalRaw, &top, receiptJSONLimits()); err != nil ||
		!exactKeys(top, []string{
			"schema", "capability_id", "lease_id", "attempt_id", "profile", "issued_at", "expires_at",
			"single_attempt", "credential_names", "authorization_classes", "receipt_sha256",
			"fixture", "binding",
		}) {
		return nil, capabilityReceipt{}, errors.New(
			"CAPABILITY_PROFILE_MISMATCH: receipt fields are invalid",
		)
	}
	var binding map[string]json.RawMessage
	if err := strictjson.Decode(top["binding"], &binding, receiptJSONLimits()); err != nil ||
		!exactKeys(binding, []string{
			"site_id", "independence_domain", "destination_set_sha256", "recipe_id",
			"command_registry_id",
			"network_policy", "credential_absence_proof", "repository_absence_proof",
			"single_dns_resolution",
		}) {
		return nil, capabilityReceipt{}, errors.New(
			"CAPABILITY_PROFILE_MISMATCH: receipt binding fields are invalid",
		)
	}
	var receipt capabilityReceipt
	if err := strictjson.Decode(canonicalRaw, &receipt, receiptJSONLimits()); err != nil {
		return nil, capabilityReceipt{}, errors.New(
			"CAPABILITY_PROFILE_MISMATCH: receipt shape is invalid",
		)
	}
	issued, issuedErr := time.Parse(time.RFC3339, receipt.IssuedAt)
	expires, expiresErr := time.Parse(time.RFC3339, receipt.ExpiresAt)
	if issuedErr != nil || expiresErr != nil || !expires.After(issued) ||
		(requireCurrent && (now.Before(issued) || !now.Before(expires))) {
		return nil, capabilityReceipt{}, errors.New("CAPABILITY_EXPIRED")
	}
	if receipt.Schema != "tetra.external-capability-receipt.v1" ||
		receipt.CapabilityID != capabilityID || receipt.Profile != profileID ||
		receipt.Binding.SiteID != site || receipt.LeaseID == "" || receipt.AttemptID == "" ||
		receipt.Fixture || !receipt.SingleAttempt || len(receipt.CredentialNames) != 0 ||
		len(receipt.AuthorizationClasses) != 1 ||
		receipt.AuthorizationClasses[0] != "external-network-read" ||
		receipt.Binding.IndependenceDomain == "" ||
		receipt.Binding.DestinationSetSHA256 != destinationSetSHA256 ||
		receipt.Binding.RecipeID != recipeID || receipt.Binding.CommandRegistryID != registryID ||
		receipt.Binding.NetworkPolicy != networkPolicy || !receipt.Binding.SingleDNSResolution ||
		!isSHA256(receipt.Binding.CredentialAbsenceProof) ||
		!isSHA256(receipt.Binding.RepositoryAbsenceProof) {
		return nil, capabilityReceipt{}, errors.New("CAPABILITY_PROFILE_MISMATCH")
	}
	want, err := capabilityReceiptIdentity(receipt)
	if err != nil || receipt.ReceiptSHA256 != want {
		return nil, capabilityReceipt{}, errors.New(
			"CAPABILITY_PROFILE_MISMATCH: receipt digest is invalid",
		)
	}
	return raw, receipt, nil
}

func receiptJSONLimits() strictjson.Limits {
	limits := strictjson.DefaultLimits()
	limits.MaxInputBytes = maxReceiptBytes
	return limits
}

func capabilityReceiptIdentity(receipt capabilityReceipt) (string, error) {
	receipt.ReceiptSHA256 = ""
	raw, err := json.Marshal(receipt)
	if err != nil {
		return "", err
	}
	return digestBytes(append([]byte("tetra.external-capability-receipt.v1\x00"), raw...)), nil
}

func executeCapture(
	binary, site string,
	recipe, caBundle, keyring []byte,
	casRoot, receiptPath, responsePath string,
) error {
	inputs := make([]*os.File, 0, 3)
	for _, item := range []struct {
		name string
		raw  []byte
	}{{"recipe", recipe}, {"ca", caBundle}, {"keyring", keyring}} {
		file, err := sealedMemfd(item.name, item.raw)
		if err != nil {
			closeFiles(inputs)
			return err
		}
		inputs = append(inputs, file)
	}
	defer closeFiles(inputs)
	cas, err := os.Open(casRoot)
	if err != nil {
		return err
	}
	defer cas.Close()
	receipt, err := newWriteOnlyOutput(receiptPath)
	if err != nil {
		return err
	}
	defer receipt.Close()
	response, err := newWriteOnlyOutput(responsePath)
	if err != nil {
		return err
	}
	defer response.Close()
	argv := []string{
		"--recipe-fd=3", "--ca-bundle-fd=4", "--keyring-fd=5", "--site", site,
		"--cas-root-fd=6", "--receipt-fd=7", "--response-set-fd=8",
	}
	return executeIsolated(
		binary, argv, []*os.File{inputs[0], inputs[1], inputs[2], cas, receipt, response},
	)
}

func executeVerifier(
	binary, intelReceipt, amdReceipt string,
	recipe []byte,
	intelCAS, amdCAS, sourceLock, matrix, trustedRoot, receipt string,
) error {
	intelRaw, err := readBoundedRegular(intelReceipt, maxInputBytes)
	if err != nil {
		return err
	}
	amdRaw, err := readBoundedRegular(amdReceipt, maxInputBytes)
	if err != nil {
		return err
	}
	inputs := make([]*os.File, 0, 3)
	for _, item := range []struct {
		name string
		raw  []byte
	}{{"intel-receipt", intelRaw}, {"amd-receipt", amdRaw}, {"recipe", recipe}} {
		file, createErr := sealedMemfd(item.name, item.raw)
		if createErr != nil {
			closeFiles(inputs)
			return createErr
		}
		inputs = append(inputs, file)
	}
	defer closeFiles(inputs)
	intelRoot, err := os.Open(intelCAS)
	if err != nil {
		return err
	}
	defer intelRoot.Close()
	amdRoot, err := os.Open(amdCAS)
	if err != nil {
		return err
	}
	defer amdRoot.Close()
	outputs := make([]*os.File, 0, 4)
	for _, path := range []string{sourceLock, matrix, trustedRoot, receipt} {
		file, openErr := newWriteOnlyOutput(path)
		if openErr != nil {
			closeFiles(outputs)
			return openErr
		}
		outputs = append(outputs, file)
	}
	defer closeFiles(outputs)
	argv := []string{
		"--intel-receipt-fd=3", "--amd-receipt-fd=4", "--recipe-fd=5",
		"--intel-cas-root-fd=6", "--amd-cas-root-fd=7", "--source-lock-fd=8",
		"--authentication-matrix-fd=9", "--trusted-root-fd=10", "--receipt-fd=11",
	}
	return executeIsolated(binary, argv, []*os.File{
		inputs[0], inputs[1], inputs[2], intelRoot, amdRoot,
		outputs[0], outputs[1], outputs[2], outputs[3],
	})
}

func executeIsolated(binary string, argv []string, extra []*os.File) error {
	root, err := os.MkdirTemp(filepath.Dir(binary), "empty-root-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(root)
	command := exec.Command(binary, argv...)
	command.Dir = root
	command.Env = []string{"HOME=/nonexistent", "LANG=C", "LC_ALL=C", "PATH=", "TZ=UTC"}
	command.ExtraFiles = extra
	command.Stdout = os.Stdout
	command.Stderr = os.Stderr
	if err := command.Run(); err != nil {
		return fmt.Errorf("native source-capture child failed: %w", err)
	}
	return nil
}

func buildTool(repo, packagePath string) (string, string, func(), error) {
	goPath, err := exec.LookPath("go")
	if err != nil {
		return "", "", func() {}, err
	}
	cacheRoot := filepath.Join(repo, ".cache")
	if err := os.MkdirAll(cacheRoot, 0o700); err != nil {
		return "", "", func() {}, err
	}
	root, err := os.MkdirTemp(cacheRoot, "v1-000a-source-capture-")
	if err != nil {
		return "", "", func() {}, err
	}
	cleanup := func() { _ = os.RemoveAll(root) }
	goCache := filepath.Join(root, "gocache")
	goTmp := filepath.Join(root, "gotmp")
	if err := os.Mkdir(goCache, 0o700); err != nil {
		cleanup()
		return "", "", func() {}, err
	}
	if err := os.Mkdir(goTmp, 0o700); err != nil {
		cleanup()
		return "", "", func() {}, err
	}
	binary := filepath.Join(root, "tool")
	command := exec.Command(
		goPath, "build", "-trimpath", "-buildvcs=false", "-mod=readonly",
		"-o", binary, packagePath,
	)
	command.Dir = repo
	command.Env = replacedEnvironment(os.Environ(), map[string]string{
		"GOCACHE": goCache, "GOTMPDIR": goTmp, "GOPROXY": "off",
		"GOSUMDB": "off", "CGO_ENABLED": "0",
	})
	var stderr bytes.Buffer
	command.Stderr = &stderr
	if err := command.Run(); err != nil {
		cleanup()
		return "", "", func() {}, fmt.Errorf(
			"build %s: %w: %s", packagePath, err, strings.TrimSpace(stderr.String()),
		)
	}
	digest, err := digestRegularFile(binary)
	if err != nil {
		cleanup()
		return "", "", func() {}, err
	}
	return binary, digest, cleanup, nil
}

func replacedEnvironment(base []string, replacements map[string]string) []string {
	result := make([]string, 0, len(base)+len(replacements))
	for _, row := range base {
		name, _, found := strings.Cut(row, "=")
		if !found {
			continue
		}
		if _, replaced := replacements[name]; !replaced {
			result = append(result, row)
		}
	}
	names := make([]string, 0, len(replacements))
	for name := range replacements {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		result = append(result, name+"="+replacements[name])
	}
	return result
}

func sealedMemfd(name string, raw []byte) (*os.File, error) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		return nil, errors.New("native source capture requires linux/amd64")
	}
	label := append([]byte(name), 0)
	fd, _, errno := syscall.Syscall(
		sysMemfdCreateAMD64,
		uintptr(unsafe.Pointer(&label[0])),
		mfdCloexec|mfdAllowSealing,
		0,
	)
	if errno != 0 {
		return nil, errno
	}
	file := os.NewFile(fd, name)
	if _, err := file.Write(raw); err != nil {
		file.Close()
		return nil, err
	}
	if err := file.Sync(); err != nil {
		file.Close()
		return nil, err
	}
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		file.Close()
		return nil, err
	}
	if _, _, errno := syscall.Syscall(syscall.SYS_FCNTL, file.Fd(), fAddSeals, allSeals); errno != 0 {
		file.Close()
		return nil, errno
	}
	seals, _, errno := syscall.Syscall(syscall.SYS_FCNTL, file.Fd(), fGetSeals, 0)
	if errno != 0 || seals&allSeals != allSeals {
		file.Close()
		return nil, errors.New("sealed input construction failed")
	}
	readOnlyFD, err := syscall.Open(
		fmt.Sprintf("/proc/self/fd/%d", file.Fd()),
		syscall.O_RDONLY|syscall.O_CLOEXEC,
		0,
	)
	if err != nil {
		file.Close()
		return nil, err
	}
	readOnly := os.NewFile(uintptr(readOnlyFD), name)
	if readOnly == nil {
		_ = syscall.Close(readOnlyFD)
		file.Close()
		return nil, errors.New("sealed input read-only reopen failed")
	}
	if err := file.Close(); err != nil {
		readOnly.Close()
		return nil, err
	}
	return readOnly, nil
}

func newWriteOnlyOutput(path string) (*os.File, error) {
	return os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
}

func repositoryRoot() (string, error) {
	root, err := os.Getwd()
	if err != nil {
		return "", err
	}
	root, err = filepath.Abs(root)
	if err != nil {
		return "", err
	}
	if _, err := os.Stat(filepath.Join(root, "go.mod")); err != nil {
		return "", errors.New("current directory is not the repository root")
	}
	return root, nil
}

func exactRepositoryPath(repo, supplied, expected string) (string, error) {
	if filepath.ToSlash(filepath.Clean(supplied)) != expected {
		return "", fmt.Errorf("repository locator mismatch: want %s", expected)
	}
	path := filepath.Join(repo, filepath.FromSlash(expected))
	if !within(repo, path) {
		return "", errors.New("repository locator escaped root")
	}
	return path, nil
}

func readExactRepositoryInput(
	repo, relative, expectedSHA string,
	expectedBytes int,
) ([]byte, error) {
	path, err := exactRepositoryPath(repo, relative, relative)
	if err != nil {
		return nil, err
	}
	return readExactInput(path, expectedSHA, expectedBytes)
}

func readExactExternalInput(path, expectedSHA string, expectedBytes int) ([]byte, error) {
	if !filepath.IsAbs(path) {
		return nil, errors.New("external input path must be absolute")
	}
	return readExactInput(filepath.Clean(path), expectedSHA, expectedBytes)
}

func readExactInput(path, expectedSHA string, expectedBytes int) ([]byte, error) {
	raw, err := readBoundedRegular(path, maxInputBytes)
	if err != nil {
		return nil, err
	}
	if (expectedBytes >= 0 && len(raw) != expectedBytes) || digestBytes(raw) != expectedSHA {
		return nil, fmt.Errorf("input identity mismatch: %s", path)
	}
	return raw, nil
}

func readBoundedRegular(path string, limit int64) ([]byte, error) {
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Mode()&os.ModeSymlink != 0 ||
		info.Size() < 1 || info.Size() > limit {
		return nil, errors.New("input is not a bounded regular file")
	}
	return os.ReadFile(path)
}

func requireAbsent(path string) error {
	_, err := os.Lstat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	return fmt.Errorf("output already exists: %s", path)
}

func writeExclusive(path string, raw []byte, mode fs.FileMode) error {
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode)
	if err != nil {
		return err
	}
	_, writeErr := file.Write(raw)
	syncErr := file.Sync()
	closeErr := file.Close()
	if err := errors.Join(writeErr, syncErr, closeErr); err != nil {
		_ = os.Remove(path)
		return err
	}
	return nil
}

func writeCanonicalExclusive(path string, value any) error {
	raw, err := json.Marshal(value)
	if err != nil {
		return err
	}
	jcs, err := canonical.Canonicalize(raw)
	if err != nil {
		return err
	}
	return writeExclusive(path, append(jcs, '\n'), 0o600)
}

func writeCanonicalStdout(value any) error {
	raw, err := json.Marshal(value)
	if err != nil {
		return err
	}
	jcs, err := canonical.Canonicalize(raw)
	if err != nil {
		return err
	}
	_, err = os.Stdout.Write(append(jcs, '\n'))
	return err
}

func identity(domain string, value any, field string) (string, error) {
	raw, err := json.Marshal(value)
	if err != nil {
		return "", err
	}
	var object map[string]any
	if err := strictjson.DecodeUseNumber(raw, &object, strictjson.DefaultLimits()); err != nil {
		return "", err
	}
	object[field] = ""
	raw, err = json.Marshal(object)
	if err != nil {
		return "", err
	}
	jcs, err := canonical.Canonicalize(raw)
	if err != nil {
		return "", err
	}
	return digestBytes(append([]byte(domain+"\x00"), jcs...)), nil
}

func exactKeys(value map[string]json.RawMessage, expected []string) bool {
	if len(value) != len(expected) {
		return false
	}
	want := append([]string(nil), expected...)
	actual := make([]string, 0, len(value))
	for key := range value {
		actual = append(actual, key)
	}
	sort.Strings(want)
	sort.Strings(actual)
	return strings.Join(want, "\x00") == strings.Join(actual, "\x00")
}

func digestRegularFile(path string) (string, error) {
	raw, err := readBoundedRegular(path, 256<<20)
	if err != nil {
		return "", err
	}
	return digestBytes(raw), nil
}

func digestBytes(raw []byte) string {
	digest := sha256.Sum256(raw)
	return hex.EncodeToString(digest[:])
}

func isSHA256(value string) bool {
	if len(value) != 64 {
		return false
	}
	_, err := hex.DecodeString(value)
	return err == nil && value == strings.ToLower(value)
}

func within(root, path string) bool {
	relative, err := filepath.Rel(root, path)
	return err == nil && relative != ".." &&
		!strings.HasPrefix(relative, ".."+string(filepath.Separator))
}

func closeFiles(files []*os.File) {
	for _, file := range files {
		_ = file.Close()
	}
}
