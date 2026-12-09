package runtimeabi

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"reflect"
	"regexp"
	"strings"
)

// This catalog proves a bounded content transformation. It is not a provider,
// runtime source, object permit, release manifest, or activation capability.
const (
	ActorTaskMemoryIdentityCatalogSchemaV2 = "tetra.actor-task.memory-identity-catalog.v2"
	ActorTaskMemoryIdentityProofScopeV2    = "identity-only-unselected-native-origin-unproved"
	ActorTaskMemoryCurrentEntryDigestHexV2 = "6fd4c6b2483d0f02353291bdf6b1b8a7795224cafac97590a417fb" +
		"ebcc6416b4"
	ActorTaskMemoryV63SourceSHA256V2 = "5f5262dc5d10a20429c7625838821178afbfc7969e63119284aa53b9ce1" +
		"480f6"
	ActorTaskMemoryV103SourceSHA256V2 = "e9a5bd4f5757641e5d0d61cc2930f62a3438fa885586c57afde21520746" +
		"3421e"
)

type ActorTaskMemoryIdentityIDV2 uint32

// The order is part of the catalog contract and is topological. Extra,
// duplicate, missing and reordered inputs are rejected rather than normalized.
const (
	ActorTaskMemoryBaseV2 ActorTaskMemoryIdentityIDV2 = iota + 1
	ActorTaskMemoryWireV2
	ActorTaskMemoryScopeV2
	ActorTaskMemoryFactoryV2
	ActorTaskMemoryRelationsV2
	ActorTaskMemoryDistributionV2
	ActorTaskMemoryProgramRegistryV2
	ActorTaskMemoryTerminalCoreV2
	ActorTaskMemoryTerminalScopeV2
	ActorTaskMemoryTerminalRelationsV2
	ActorTaskMemoryTerminalKernelScopeV2
	ActorTaskMemoryTerminalFactoryV2
	ActorTaskMemoryIntegratedV2
	ActorTaskMemoryIdentityCountV2 = 13
)

type ActorTaskMemoryIdentitySourceV2 struct {
	ID               ActorTaskMemoryIdentityIDV2
	AuthoredPreimage string
}

type ActorTaskMemoryIdentitySourceSpecV2 struct {
	ID               ActorTaskMemoryIdentityIDV2
	Schema           string
	SourcePath       string
	SourceEntryID    string
	AuthoredSHA256   string
	V63SHA256        string
	ParentSHA256     string
	PreimageBytes    int
	DigestTokenCount int
}

// Offsets refer to the exact LF-terminated authored preimage. Every stage has
// equal length: the schema suffix changes one byte, and a digest stays 64 hex
// bytes. The closed slot list is checked before any replacement is applied.
type ActorTaskMemoryIdentityTransformV2 struct {
	Offset            int
	Authored          string
	V63               string
	Parent            string
	Successor         string
	CanonicalAuthored string
	V63Rule           string
	SuccessorRule     string
}

type ActorTaskMemoryIdentityLeafV2 struct {
	Source            ActorTaskMemoryIdentitySourceSpecV2
	SuccessorSchema   string
	AuthoredPreimage  string
	V63Preimage       string
	ParentPreimage    string
	SuccessorPreimage string
	SuccessorDigest   [32]byte
	Transforms        []ActorTaskMemoryIdentityTransformV2
	V63SourceSHA256   string
	V103SourceSHA256  string
	ProofScope        string
}

type ActorTaskMemoryIdentityCatalogV2 struct {
	sources [ActorTaskMemoryIdentityCountV2]ActorTaskMemoryIdentitySourceV2
	leaves  [ActorTaskMemoryIdentityCountV2]ActorTaskMemoryIdentityLeafV2
	digest  [32]byte
}

type actorTaskIdentitySlotV2 struct{ offset, rule int }
type actorTaskIdentitySpecV2 struct {
	ActorTaskMemoryIdentitySourceSpecV2
	slots []actorTaskIdentitySlotV2
}
type actorTaskIdentityRuleV2 struct {
	authored, v63, parent string
	canonical, kind       string
}

var actorTaskDigestTokenV2 = regexp.MustCompile(`\b[0-9a-f]{64}\b`)

func ActorTaskMemoryIdentitySourcesV2() []ActorTaskMemoryIdentitySourceSpecV2 {
	result := make([]ActorTaskMemoryIdentitySourceSpecV2, len(actorTaskIdentitySpecsV2))
	for i, spec := range actorTaskIdentitySpecsV2 {
		result[i] = spec.ActorTaskMemoryIdentitySourceSpecV2
	}
	return result
}

func BuildActorTaskMemoryIdentityCatalogV2(
	sources []ActorTaskMemoryIdentitySourceV2,
) (*ActorTaskMemoryIdentityCatalogV2, error) {
	if len(sources) != ActorTaskMemoryIdentityCountV2 ||
		ActorStaticABIEntryArchitectureSHA256V1 != ActorTaskMemoryCurrentEntryDigestHexV2 ||
		MemoryRuntimeActorOwnerContractDigestV1Hex != actorTaskIdentitySpecsV2[12].ParentSHA256 {
		return nil, fmt.Errorf("Actor identity v2: exact current parent or thirteen sources absent")
	}
	catalog := &ActorTaskMemoryIdentityCatalogV2{}
	for i, spec := range actorTaskIdentitySpecsV2 {
		if sources[i].ID != spec.ID {
			return nil, fmt.Errorf("Actor identity v2: source %d is not exact ordered ID %d", i, spec.ID)
		}
		leaf, err := actorTaskProjectParentV2(spec, sources[i].AuthoredPreimage)
		if err != nil {
			return nil, err
		}
		leaf.SuccessorSchema = strings.TrimSuffix(spec.Schema, ".v1") + ".v2"
		if leaf.SuccessorSchema == spec.Schema || !strings.HasSuffix(spec.Schema, ".v1") {
			return nil, fmt.Errorf("Actor identity v2: invalid predecessor schema")
		}
		successor := []byte(leaf.ParentPreimage)
		copy(successor, "schema="+leaf.SuccessorSchema+"\n")
		for j := range leaf.Transforms {
			step := &leaf.Transforms[j]
			step.Successor = step.Parent
			step.SuccessorRule = "unchanged-parent"
			if step.Parent == actorTaskIdentityRulesV2[5].parent {
				step.Successor = ActorTaskMemoryCurrentEntryDigestHexV2
				step.SuccessorRule = "current-kind31"
			}
			for k, dependency := range actorTaskIdentitySpecsV2 {
				if step.Parent != dependency.ParentSHA256 {
					continue
				}
				if k >= i || catalog.leaves[k].SuccessorDigest == ([32]byte{}) {
					return nil, fmt.Errorf("Actor identity v2: unordered or cyclic dependency")
				}
				step.Successor = hex.EncodeToString(catalog.leaves[k].SuccessorDigest[:])
				step.SuccessorRule = fmt.Sprintf("successor-leaf-%d", dependency.ID)
			}
			copy(successor[step.Offset:step.Offset+64], step.Successor)
		}
		leaf.SuccessorPreimage = string(successor)
		leaf.SuccessorDigest = sha256.Sum256(successor)
		if leaf.SuccessorDigest == sha256.Sum256([]byte(leaf.ParentPreimage)) {
			return nil, fmt.Errorf("Actor identity v2: successor reuses predecessor identity")
		}
		catalog.sources[i] = sources[i]
		catalog.leaves[i] = leaf
	}
	var err error
	catalog.digest, err = actorTaskContentDigestV2(
		ActorTaskMemoryIdentityCatalogSchemaV2,
		catalog.leaves,
	)
	if err != nil {
		return nil, err
	}
	return catalog, nil
}

func (catalog *ActorTaskMemoryIdentityCatalogV2) VerifyV2() error {
	if catalog == nil {
		return fmt.Errorf("Actor identity v2: catalog absent")
	}
	replayed, err := BuildActorTaskMemoryIdentityCatalogV2(catalog.sources[:])
	if err != nil {
		return err
	}
	if catalog.digest != replayed.digest || !reflect.DeepEqual(catalog.leaves, replayed.leaves) {
		return fmt.Errorf("Actor identity v2: retained transformation differs from exact replay")
	}
	return nil
}

func (catalog *ActorTaskMemoryIdentityCatalogV2) DigestV2() [32]byte {
	if catalog == nil {
		return [32]byte{}
	}
	return catalog.digest
}

func (catalog *ActorTaskMemoryIdentityCatalogV2) LeafV2(
	id ActorTaskMemoryIdentityIDV2,
) (ActorTaskMemoryIdentityLeafV2, bool) {
	if catalog == nil || id < 1 || id > ActorTaskMemoryIdentityCountV2 {
		return ActorTaskMemoryIdentityLeafV2{}, false
	}
	leaf := catalog.leaves[id-1]
	leaf.Transforms = append([]ActorTaskMemoryIdentityTransformV2(nil), leaf.Transforms...)
	return leaf, true
}

func actorTaskProjectParentV2(
	spec actorTaskIdentitySpecV2,
	authored string,
) (ActorTaskMemoryIdentityLeafV2, error) {
	if len(authored) != spec.PreimageBytes || !strings.HasSuffix(authored, "\n") ||
		strings.ContainsAny(authored, "\r\x00") || actorTaskHexV2(authored) != spec.AuthoredSHA256 {
		return ActorTaskMemoryIdentityLeafV2{}, fmt.Errorf(
			"Actor identity v2: source %s is not the exact authored LF preimage",
			spec.Schema,
		)
	}
	prefix := "schema=" + spec.Schema + "\n"
	if spec.Schema == "tetra.exec.contract.v1" {
		prefix = spec.Schema + "\n"
	}
	if !strings.HasPrefix(authored, prefix) {
		return ActorTaskMemoryIdentityLeafV2{}, fmt.Errorf("Actor identity v2: source schema differs")
	}
	matches := actorTaskDigestTokenV2.FindAllStringIndex(authored, -1)
	if len(matches) != spec.DigestTokenCount {
		return ActorTaskMemoryIdentityLeafV2{}, fmt.Errorf(
			"Actor identity v2: digest token cardinality differs",
		)
	}
	v63, parent := []byte(authored), []byte(authored)
	leaf := ActorTaskMemoryIdentityLeafV2{
		Source: spec.ActorTaskMemoryIdentitySourceSpecV2, AuthoredPreimage: authored,
		V63SourceSHA256:  ActorTaskMemoryV63SourceSHA256V2,
		V103SourceSHA256: ActorTaskMemoryV103SourceSHA256V2,
		ProofScope:       ActorTaskMemoryIdentityProofScopeV2,
	}
	slot := 0
	for _, match := range matches {
		token := authored[match[0]:match[1]]
		ruleIndex := -1
		for i, rule := range actorTaskIdentityRulesV2 {
			if token == rule.authored {
				ruleIndex = i
				break
			}
		}
		if ruleIndex < 0 {
			continue
		}
		if slot >= len(spec.slots) || spec.slots[slot] != (actorTaskIdentitySlotV2{match[0], ruleIndex}) {
			return ActorTaskMemoryIdentityLeafV2{}, fmt.Errorf(
				"Actor identity v2: unapproved token slot at %d",
				match[0],
			)
		}
		rule := actorTaskIdentityRulesV2[ruleIndex]
		copy(v63[match[0]:match[1]], rule.v63)
		copy(parent[match[0]:match[1]], rule.parent)
		leaf.Transforms = append(leaf.Transforms, ActorTaskMemoryIdentityTransformV2{
			Offset: match[0], Authored: token, V63: rule.v63, Parent: rule.parent,
			Successor: rule.parent, CanonicalAuthored: rule.canonical,
			V63Rule: rule.kind, SuccessorRule: "unchanged-parent",
		})
		slot++
	}
	if slot != len(spec.slots) || actorTaskHexV2(string(v63)) != spec.V63SHA256 ||
		actorTaskHexV2(string(parent)) != spec.ParentSHA256 {
		return ActorTaskMemoryIdentityLeafV2{}, fmt.Errorf(
			"Actor identity v2: V63/current-parent replay differs",
		)
	}
	leaf.V63Preimage, leaf.ParentPreimage = string(v63), string(parent)
	leaf.SuccessorSchema, leaf.SuccessorPreimage = spec.Schema, string(parent)
	leaf.SuccessorDigest = sha256.Sum256(parent)
	return leaf, nil
}

func actorTaskHexV2(value string) string {
	digest := sha256.Sum256([]byte(value))
	return hex.EncodeToString(digest[:])
}

func actorTaskContentDigestV2(schema string, value any) ([32]byte, error) {
	wire, err := json.Marshal(value)
	if err != nil {
		return [32]byte{}, err
	}
	return sha256.Sum256(append([]byte(schema+"\x00"), wire...)), nil
}

// Each slot index names a closed authored -> V63 -> V103-parent transition.
// Alias canonical identities remain explicit; they are not equality aliases.
var actorTaskIdentityRulesV2 = [...]actorTaskIdentityRuleV2{
	{
		"0a8f824b968890c1940997f07e946b55d5dfe5d6fe4a7cf4e44cb927bee60c51",
		"799907b9c19a18d5d442f9bbe2702afe2372d55dfe9c98f6a71185a92818cf31",
		"eba69d5caaf6f081e8f59a818847be64f2988f8143366b9456666faec7e724b0",
		"",
		"cascade",
	},
	{
		"16c0c2948fb7d6516c199d191320ed2968419c5c559d4329462202ca42cc9ba7",
		"c846939b1700003f0730eeb9baf1a4db15ebaefa5050eaba4da3519523a26997",
		"c846939b1700003f0730eeb9baf1a4db15ebaefa5050eaba4da3519523a26997",
		"",
		"seed",
	},
	{
		"19949f8745317b4f996512c92198aa2b98c4260d51a1e9991927869877de5607",
		"c846939b1700003f0730eeb9baf1a4db15ebaefa5050eaba4da3519523a26997",
		"c846939b1700003f0730eeb9baf1a4db15ebaefa5050eaba4da3519523a26997",
		"",
		"seed",
	},
	{
		"1e7c3311b2e6ae01d2c091178ce67f1926c12d6cba0e43010b3b231b8b1776d6",
		"e4c96c549e46bbf59a11aa6b1dc043b6975c836cbea7608aa1bb320958c76260",
		"e4c96c549e46bbf59a11aa6b1dc043b6975c836cbea7608aa1bb320958c76260",
		"c0af2b45eb58f91707dfda21e31ccaa0f128fad658b0a2e3e3b585d0dfb6aa33",
		"legacy-alias",
	},
	{
		"240a50c24537d12d0b975704415ab860afb6bedddedbb1dcf945728dcf256597",
		"a2e08ad10360a80e0e8a70a32f5d3a02e32ec577036fd17a13e0d002bc7a80fd",
		"b485da1ebfb162613f8667a4ddb3662783291a5a51c97918f1b3557517d0633b",
		"d5b0dca3d8dbf32a4bb9514adf1fb0c8f1115f02eba964b2103ad349b4db5a66",
		"legacy-alias",
	},
	{
		"3779b2d5506eec219ac5930b2e6c765efc60d8d56fd6589c12c429b58e32c7d6",
		"e54f5bbbe295b85a038be1785324a869b55d45b3141c6ceae9d675e85034c95e",
		"e54f5bbbe295b85a038be1785324a869b55d45b3141c6ceae9d675e85034c95e",
		"",
		"seed",
	},
	{
		"377b5544bbb6d24e6ff783af57a438a0f72bd1795239c4cffea7d0d2bb5f03af",
		"605110d7ae26d41787b439bdd8df62e41d66cc9df482970a61139d20758fecfa",
		"605110d7ae26d41787b439bdd8df62e41d66cc9df482970a61139d20758fecfa",
		"",
		"cascade",
	},
	{
		"3fe03a53c2a723b5325b3a06b3ec963880cbd613974702bff9a159e406e8d42f",
		"2dc4ba34e8a91e8ee9bd3776a72e08577696ee5cee88ed25447a65a57ec044d8",
		"2dc4ba34e8a91e8ee9bd3776a72e08577696ee5cee88ed25447a65a57ec044d8",
		"c5551d50ec52a00dc65061a69325e450d9b17918bd66bd817996b3818919396d",
		"legacy-alias",
	},
	{
		"445b80b3222433a66280f3a30b8530d9c6209d9dd1e685acd69b891e92c20dd9",
		"2884fb9ef341881805f908f955fb5c7107dc6b38d1e9b50ce061591fb65cf9a9",
		"dca325ef41add01cc916a662b6ae50f7ceca1cc97993ac8d0b01466c2a6d9ff8",
		"",
		"cascade",
	},
	{
		"4dd6dbdbb541c4b03dc9564b06e65d8ef080c8510350637fbd56cac39b5643fc",
		"605110d7ae26d41787b439bdd8df62e41d66cc9df482970a61139d20758fecfa",
		"605110d7ae26d41787b439bdd8df62e41d66cc9df482970a61139d20758fecfa",
		"377b5544bbb6d24e6ff783af57a438a0f72bd1795239c4cffea7d0d2bb5f03af",
		"legacy-alias",
	},
	{
		"58fe0a00e80baf84fb7b0cc4f50921321503a9b7d121c98611ad78c3c4b4b109",
		"b09a3bf59ada83c5637203ffdf2ce57c7a6a7e95720850d156d4269d7541e136",
		"9dccbce10806628db20111380ab7e425e67cdfa80c9df67c9b357195cbafbe06",
		"8ff9f22028681c83e0d140c18ad15fa505b896076856b9069c424d55acca64dc",
		"legacy-alias",
	},
	{
		"5ffd186a6b202c7de1b7792b340dfbabcc556d929c7a5b7d712f6f2b81f03461",
		"ff1955e100fcdfecafe53c6154d6aa0cddadf400c2cc32ab6056c5d2beea4927",
		"ff1955e100fcdfecafe53c6154d6aa0cddadf400c2cc32ab6056c5d2beea4927",
		"",
		"seed",
	},
	{
		"61ea9f8bd140ec2d5f10ddda82f087f9b74f853338fcd38d1f390b1518fb5e30",
		"f260351010a4f36f0718448eed8aaa60fa98767a3e3d666bdd4bc96862630363",
		"f260351010a4f36f0718448eed8aaa60fa98767a3e3d666bdd4bc96862630363",
		"",
		"seed",
	},
	{
		"65f45aa3bda51a9df3daa76d398e729e71acdab78cb5e35aa32c49986a09405c",
		"605110d7ae26d41787b439bdd8df62e41d66cc9df482970a61139d20758fecfa",
		"605110d7ae26d41787b439bdd8df62e41d66cc9df482970a61139d20758fecfa",
		"377b5544bbb6d24e6ff783af57a438a0f72bd1795239c4cffea7d0d2bb5f03af",
		"legacy-alias",
	},
	{
		"70716c0b6f3a6f646e5e0471961a7240d34730108bdc909f1174c805e2295952",
		"8732b91f5bdbbeb2bb5ed82ae86d5355139fc76729b5d0713bcd7dde0b834b4a",
		"8732b91f5bdbbeb2bb5ed82ae86d5355139fc76729b5d0713bcd7dde0b834b4a",
		"",
		"seed",
	},
	{
		"878db85fd3656e80a0897caab6d6f5ead19f6ff4580d351fba5f8e34e1cdf4cf",
		"6353d7d351ad72e2d3c3311867f9fa66576feb880d777c402aa116b155a91aa2",
		"6353d7d351ad72e2d3c3311867f9fa66576feb880d777c402aa116b155a91aa2",
		"1ef6d8dda30c488d5e88339bba8268368f541f5add95f67d6d86d71f503cd9f0",
		"legacy-alias",
	},
	{
		"8a1912413d9fce0891630563e9777f5439818bc8b681f190740f780743493361",
		"8cb9cb7e3db7c95286d85394043827449295ad893c4e0961bf97160ea5c04414",
		"8cb9cb7e3db7c95286d85394043827449295ad893c4e0961bf97160ea5c04414",
		"",
		"cascade",
	},
	{
		"8acc2776af02eb2a294ae9527de82b3cffee54ffd103c5bfef84894e24794384",
		"6353d7d351ad72e2d3c3311867f9fa66576feb880d777c402aa116b155a91aa2",
		"6353d7d351ad72e2d3c3311867f9fa66576feb880d777c402aa116b155a91aa2",
		"1ef6d8dda30c488d5e88339bba8268368f541f5add95f67d6d86d71f503cd9f0",
		"legacy-alias",
	},
	{
		"91990a71b1b9e50dcf6327ce5bd2e8372b8980236913d4b4af4cf0babc4ea54c",
		"e4c96c549e46bbf59a11aa6b1dc043b6975c836cbea7608aa1bb320958c76260",
		"e4c96c549e46bbf59a11aa6b1dc043b6975c836cbea7608aa1bb320958c76260",
		"c0af2b45eb58f91707dfda21e31ccaa0f128fad658b0a2e3e3b585d0dfb6aa33",
		"legacy-alias",
	},
	{
		"a6c7b94180961bcdc1662f8f9c547084ec0a1bc5da6874de6f1f1aedfef89dce",
		"0932b646eb3446b2d0ed257ff6177a000b4ebccb75337f6b1cfd0fea4ae7c8a3",
		"bb8ead4c9036c121a9231eb5565199833694f4def74503682fde760d48d88fcb",
		"",
		"cascade",
	},
	{
		"b20981d996e1cae64c91e0fdb9a17f7aadcb07addae7e01eccc4990eaee9075e",
		"b20981d996e1cae64c91e0fdb9a17f7aadcb07addae7e01eccc4990eaee9075e",
		"a3528d2dd68563f9976dc4e3c297a1fda5a92e360363bf220c5e1ba337877064",
		"",
		"v103-callabi",
	},
	{
		"b2b37268d87a8bc0f9af0cf1624420a40edca650b3b8038e45f7f4ec38b590d9",
		"b4cb3583d3293f9aea64528901734c39b9130dc00f06fd96a6054890a20b0e39",
		"b4cb3583d3293f9aea64528901734c39b9130dc00f06fd96a6054890a20b0e39",
		"",
		"cascade",
	},
	{
		"b5ce0e2a76a2020b7ef1dd0dd55e3e8291f8e69ed6649ba0923b09fc3ea6076c",
		"a41a813644264ad00487c940b8d0cb986c4db6a6cf188de3eefba12745668404",
		"6d239efbef9d415891093bd568ff370e085fad59c5600d73d0f002cb3e0ca50f",
		"39bb0d75e6a7b5ae7f2df6a373fc0ede999636e15186af2698d55522f15bbc37",
		"legacy-alias",
	},
	{
		"bbe8a09823bb2b0d4588099fd72329bf375210347451774498629809eeace462",
		"09bf882f9b35f6001fa138e33b21ab9754c8fd8f11ce827e20e6d47ade253736",
		"202fe4dbeafe1daa895b06502d60461673892ed1df6229a06533e330dbd5eb89",
		"3a887690bf41c20123d46afec8f1dfdf10dc9885705dbbe63a28d6233d077c7d",
		"legacy-alias",
	},
	{
		"be7df5a9f43b62dedec1eaadd0dd0f3d0af7c027dbe2f47b3ea5d666cfc019d3",
		"2911bd27be13c5ab40a0d7240aec8221af5bdec5fd90e9b1a9da555d85bcee44",
		"2911bd27be13c5ab40a0d7240aec8221af5bdec5fd90e9b1a9da555d85bcee44",
		"",
		"seed",
	},
	{
		"c071fee43c2ad3d082c319495ef56fbb22222d54b557f3da78b01dbed09a9c84",
		"55e6b472fdee3235568d09e4cc49a81e44d65a26fa574a03e0131fcb614d6aa0",
		"35d765e5a211f2403f5d5faa228d50046abfb907b90dac0834e908720519c184",
		"",
		"cascade",
	},
	{
		"c1841aee2c1ab03cfb9e1af55e57f3bef112595e056a305bac62dcad8edfd698",
		"7388830e6fa9f9604bf27fcd935db87bb25f2e93cbc1f536717709b7d8a05c61",
		"7388830e6fa9f9604bf27fcd935db87bb25f2e93cbc1f536717709b7d8a05c61",
		"",
		"seed",
	},
	{
		"c5551d50ec52a00dc65061a69325e450d9b17918bd66bd817996b3818919396d",
		"2dc4ba34e8a91e8ee9bd3776a72e08577696ee5cee88ed25447a65a57ec044d8",
		"2dc4ba34e8a91e8ee9bd3776a72e08577696ee5cee88ed25447a65a57ec044d8",
		"",
		"cascade",
	},
	{
		"cb0820dcc35ca7e9dac240c189bdcf65296c137bcf2091bd97593e49636a021b",
		"591668f1d210e217c10f75cf769453a8b49746b8eceb10d17fc1d10831dcd4aa",
		"591668f1d210e217c10f75cf769453a8b49746b8eceb10d17fc1d10831dcd4aa",
		"",
		"seed",
	},
	{
		"e42ccc00bace28fe844ccff407c4bf6605845f7e457dc1977e3c4d28636662b2",
		"c1320254029143649b2d599b046028b17dd0174f969feb0ed423bd9d633cf6fd",
		"c1320254029143649b2d599b046028b17dd0174f969feb0ed423bd9d633cf6fd",
		"",
		"seed",
	},
	{
		"ef171655c76f3b48ba906cf541c6d622bf7b6ee18c2a1d4a41f8235e5c4e9227",
		"2b3b4e11ee3b719c7a039099bdc1018d6a2e29d4ac20e7811aa632d3b48eb852",
		"699cafaf2e6b6fa3333e303a04c9f8445b1c962783aae49c458481359012dc6e",
		"",
		"cascade",
	},
	{
		"f6cf13a0bfaa446e13209be0f9312269723dd025b1cf4cc77a17e9a20bcf16ee",
		"2f6799bd477f351a531f97122f9869141313a87db690dd0ed9e73e201cf7aee4",
		"d08d4b6dd5703688d5cbab63c721aa956e4170962c97146d2365d6d0aa227a8c",
		"",
		"cascade",
	},
}

// These are authored-block pins, not whole-document identities. The V63 and
// current-parent pins are independently replayed from the exact ordered slots.
var actorTaskIdentitySpecsV2 = [...]actorTaskIdentitySpecV2{
	{
		ActorTaskMemoryIdentitySourceSpecV2{
			ActorTaskMemoryBaseV2, "tetra.actor.runtime.base-physical-abi.v1",
			"docs/architecture/actor_runtime_v1.md",
			"d6a3b74c20b7ce2c405edee2e3632deac2801223fb928e0802651965dd4755b2",
			"39bb0d75e6a7b5ae7f2df6a373fc0ede999636e15186af2698d55522f15bbc37",
			"a41a813644264ad00487c940b8d0cb986c4db6a6cf188de3eefba12745668404",
			"6d239efbef9d415891093bd568ff370e085fad59c5600d73d0f002cb3e0ca50f", 30038, 18,
		},
		[]actorTaskIdentitySlotV2{
			{395, 28},
			{483, 5},
			{581, 13},
			{762, 20},
			{855, 26},
			{1150, 11},
			{1350, 7},
			{1548, 18},
			{1644, 21},
			{1748, 2},
		},
	},
	{
		ActorTaskMemoryIdentitySourceSpecV2{
			ActorTaskMemoryWireV2, "tetra.actor.wire.physical-abi.v1",
			"docs/architecture/actor_wire_v1.md",
			"571d78d5713519dad6b3cea3334197b3e2ba52f7b7f6c569a2fd1b49c55d9881",
			"445b80b3222433a66280f3a30b8530d9c6209d9dd1e685acd69b891e92c20dd9",
			"2884fb9ef341881805f908f955fb5c7107dc6b38d1e9b50ce061591fb65cf9a9",
			"dca325ef41add01cc916a662b6ae50f7ceca1cc97993ac8d0b01466c2a6d9ff8", 25908, 3,
		},
		[]actorTaskIdentitySlotV2{{278, 22}},
	},
	{
		ActorTaskMemoryIdentitySourceSpecV2{
			ActorTaskMemoryScopeV2, "tetra.actor.structured-scope.physical-abi.v1",
			"docs/architecture/actor_structured_scope_v1.md",
			"5a280c59ac5ec7b661a3c9c71570e7f0d4db86e04e2b2835272c64943c0e6731",
			"3a887690bf41c20123d46afec8f1dfdf10dc9885705dbbe63a28d6233d077c7d",
			"09bf882f9b35f6001fa138e33b21ab9754c8fd8f11ce827e20e6d47ade253736",
			"202fe4dbeafe1daa895b06502d60461673892ed1df6229a06533e330dbd5eb89", 23263, 13,
		},
		[]actorTaskIdentitySlotV2{
			{288, 28},
			{376, 5},
			{476, 11},
			{567, 22},
			{653, 17},
			{746, 26},
			{932, 7},
			{1036, 2},
			{1201, 24},
		},
	},
	{
		ActorTaskMemoryIdentitySourceSpecV2{
			ActorTaskMemoryFactoryV2, "tetra.supervisor.factory-registry.v1",
			"docs/architecture/supervisor_factory_registry_v1.md",
			"87f488f2ddbe0a30906c3466c532146a6bed587d9bb8e85a0a3ed4a0a2e03a4b",
			"8ff9f22028681c83e0d140c18ad15fa505b896076856b9069c424d55acca64dc",
			"b09a3bf59ada83c5637203ffdf2ce57c7a6a7e95720850d156d4269d7541e136",
			"9dccbce10806628db20111380ab7e425e67cdfa80c9df67c9b357195cbafbe06", 7284, 12,
		},
		[]actorTaskIdentitySlotV2{
			{184, 22},
			{272, 5},
			{372, 11},
			{553, 20},
			{646, 26},
			{839, 7},
			{1037, 18},
			{1141, 2},
			{3824, 20},
		},
	},
	{
		ActorTaskMemoryIdentitySourceSpecV2{
			ActorTaskMemoryRelationsV2, "tetra.actor.relations-supervision.physical-abi.v1",
			"docs/architecture/actor_relations_supervision_v1.md",
			"a777277fde8e94752487f91abb9e0cd2f172144213bbfda7809df167de870bc8",
			"f6cf13a0bfaa446e13209be0f9312269723dd025b1cf4cc77a17e9a20bcf16ee",
			"2f6799bd477f351a531f97122f9869141313a87db690dd0ed9e73e201cf7aee4",
			"d08d4b6dd5703688d5cbab63c721aa956e4170962c97146d2365d6d0aa227a8c", 16030, 3,
		},
		[]actorTaskIdentitySlotV2{{134, 22}, {223, 11}, {486, 10}},
	},
	{
		ActorTaskMemoryIdentitySourceSpecV2{
			ActorTaskMemoryDistributionV2, "tetra.actor.distribution.physical-abi.v1",
			"docs/architecture/actor_distribution_v1.md",
			"d3fc89534378485bddaab3be93f21cafd44a31e6f02215a98dca5a4c20332a24",
			"45d7d2795cf0d0be67ee86f4852180673fc91f8800e2135be5ad9d3e83cadce0",
			"5d8e286ed8f554087e17df0961d736543e05126dda8d370e480b876bb00c7e0f",
			"3a7ea397d275e438246d26bcae7a5708971213bf97334b80c478ccc8a53b921b", 45945, 12,
		},
		[]actorTaskIdentitySlotV2{{125, 22}, {403, 31}, {492, 8}, {582, 9}},
	},
	{
		ActorTaskMemoryIdentitySourceSpecV2{
			ActorTaskMemoryProgramRegistryV2, "tetra.actor-task.program-registry.linux-x64.v1",
			"docs/architecture/actor_task_program_registry_v1.md",
			"c271f548d5a339c64c35f31f5afeedcc602a7a5c840f5b7d18f6e1b0fda01fc0",
			"dd55e740e9109601792e6c3fd7a7d3afb53ed94c484520796b7a4d19b54eb9c3",
			"8665d29a0a7028d6b7ac996c17a1ebc78724620019ff191e557515d57592d71e",
			"1db519935bca8b813f7d0ae3968eda8013bccdbb5f08628806f4320eea114bfc", 4676, 4,
		},
		[]actorTaskIdentitySlotV2{{2463, 5}, {2628, 20}},
	},
	{
		ActorTaskMemoryIdentitySourceSpecV2{
			ActorTaskMemoryTerminalCoreV2, "tetra.actor.terminal-group.core-local.v1",
			"docs/architecture/actor_runtime_integrated_v1.md",
			"c5e65fde1a7e78df9a8f3970dd16d70b85b77a6eb09f70cb8410bb6c58b22077",
			"d5b0dca3d8dbf32a4bb9514adf1fb0c8f1115f02eba964b2103ad349b4db5a66",
			"a2e08ad10360a80e0e8a70a32f5d3a02e32ec577036fd17a13e0d002bc7a80fd",
			"b485da1ebfb162613f8667a4ddb3662783291a5a51c97918f1b3557517d0633b", 4054, 5,
		},
		[]actorTaskIdentitySlotV2{{102, 12}, {193, 22}, {293, 11}, {485, 28}},
	},
	{
		ActorTaskMemoryIdentitySourceSpecV2{
			ActorTaskMemoryTerminalScopeV2, "tetra.actor.terminal-group.structured-scope.v1",
			"docs/architecture/actor_runtime_integrated_v1.md",
			"30c3255fce6c1de1bf82cecdc067bb1ee3b9c45e52e9bd845e1bc9a6faf85ede",
			"0a8f824b968890c1940997f07e946b55d5dfe5d6fe4a7cf4e44cb927bee60c51",
			"799907b9c19a18d5d442f9bbe2702afe2372d55dfe9c98f6a71185a92818cf31",
			"eba69d5caaf6f081e8f59a818847be64f2988f8143366b9456666faec7e724b0", 1342, 2,
		},
		[]actorTaskIdentitySlotV2{{108, 12}, {197, 23}},
	},
	{
		ActorTaskMemoryIdentitySourceSpecV2{
			ActorTaskMemoryTerminalRelationsV2, "tetra.actor.terminal-group.relations-registry.v1",
			"docs/architecture/actor_runtime_integrated_v1.md",
			"e8b3e8a90f983505c0d4df1acbfe9ca0a72d8fc13988884d6a970617f97a80e7",
			"ef171655c76f3b48ba906cf541c6d622bf7b6ee18c2a1d4a41f8235e5c4e9227",
			"2b3b4e11ee3b719c7a039099bdc1018d6a2e29d4ac20e7811aa632d3b48eb852",
			"699cafaf2e6b6fa3333e303a04c9f8445b1c962783aae49c458481359012dc6e", 1997, 2,
		},
		[]actorTaskIdentitySlotV2{{110, 12}, {204, 31}},
	},
	{
		ActorTaskMemoryIdentitySourceSpecV2{
			ActorTaskMemoryTerminalKernelScopeV2, "tetra.actor.terminal-group.kernel-scope-deadline.v1",
			"docs/architecture/actor_runtime_integrated_v1.md",
			"e7151ebd6f84c05cb50cbdbf8898228ed57e719116f7ab86959078006bdd4d4a",
			"a6c7b94180961bcdc1662f8f9c547084ec0a1bc5da6874de6f1f1aedfef89dce",
			"0932b646eb3446b2d0ed257ff6177a000b4ebccb75337f6b1cfd0fea4ae7c8a3",
			"bb8ead4c9036c121a9231eb5565199833694f4def74503682fde760d48d88fcb", 1786, 3,
		},
		[]actorTaskIdentitySlotV2{{113, 12}, {202, 23}, {300, 6}},
	},
	{
		ActorTaskMemoryIdentitySourceSpecV2{
			ActorTaskMemoryTerminalFactoryV2, "tetra.actor.terminal-group.supervision-factory.v1",
			"docs/architecture/actor_runtime_integrated_v1.md",
			"88bf76acf307493c9151f9b129af7a7f79d60b04f765d8891dfbd899b1b1b703",
			"c071fee43c2ad3d082c319495ef56fbb22222d54b557f3da78b01dbed09a9c84",
			"55e6b472fdee3235568d09e4cc49a81e44d65a26fa574a03e0131fcb614d6aa0",
			"35d765e5a211f2403f5d5faa228d50046abfb907b90dac0834e908720519c184", 1440, 3,
		},
		[]actorTaskIdentitySlotV2{{111, 12}, {202, 10}, {296, 31}},
	},
	{
		ActorTaskMemoryIdentitySourceSpecV2{
			ActorTaskMemoryIntegratedV2, "tetra.actor.runtime.integrated.v1",
			"docs/architecture/actor_runtime_integrated_v1.md",
			"88f797a9e5c3451eb5e99c4c8ae981105803fc7c8d8a6ee4f370e086ded99ba2",
			"b6c761cb61a5201f11af220e773386311123b77c2d05512e68e62a6535b85048",
			"a49a971e815989f9881f573f6c41d3535bef8ce230cf0a50ce207c51d034ee06",
			"38ea284a797e1d724fdf0979aeef7248d69eee5df0d8c2b1a7c5de5a88b93510", 9349, 30,
		},
		[]actorTaskIdentitySlotV2{
			{128, 22},
			{228, 11},
			{417, 5},
			{508, 28},
			{603, 23},
			{703, 31},
			{794, 10},
			{877, 8},
			{1271, 6},
			{1361, 20},
			{1551, 14},
			{1643, 3},
			{1843, 27},
			{1939, 21},
			{2148, 1},
			{2246, 12},
			{2338, 4},
			{2436, 0},
			{2542, 30},
			{2642, 16},
			{2742, 19},
			{2849, 25},
		},
	},
}
