package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"regexp"

	"tetra_language/tools/internal/v1roadmapexec/canonical"
)

const (
	textLockDomain   = "tetra.surface.text-semantic-input-lock.v1"
	textLockMaxBytes = 4 << 20
)

var (
	textSHA256Pattern = regexp.MustCompile(`^[0-9a-f]{64}$`)
	textGitPattern    = regexp.MustCompile(`^[0-9a-f]{40}$`)
)

func main() {
	var lockPath string
	var printExpected bool
	flag.StringVar(&lockPath, "lock", "", "path to the canonical text semantic input lock")
	flag.BoolVar(&printExpected, "print-expected", false, "print the frozen canonical TD-007-T lock")
	flag.Parse()

	if printExpected {
		raw, err := canonicalTextSemanticInputLock(expectedTextSemanticInputLock())
		if err != nil {
			textFail(err)
		}
		if _, err := os.Stdout.Write(raw); err != nil {
			textFail(err)
		}
		return
	}
	if lockPath == "" {
		fmt.Fprintln(os.Stderr, "validate-text-semantic-input-lock: --lock is required")
		os.Exit(2)
	}
	raw, err := os.ReadFile(lockPath)
	if err != nil {
		textFail(fmt.Errorf("read lock: %w", err))
	}
	if err := validateTextSemanticInputLock(raw); err != nil {
		textFail(err)
	}
	var lock map[string]any
	if err := decodeTextLock(raw, &lock); err != nil {
		textFail(err)
	}
	fmt.Println(lock["lock_id"])
}

func textFail(err error) {
	fmt.Fprintf(os.Stderr, "validate-text-semantic-input-lock: %v\n", err)
	os.Exit(1)
}

func validateTextSemanticInputLock(raw []byte) error {
	if err := validateExpectedTextIdentities(); err != nil {
		return fmt.Errorf("frozen authority definition: %w", err)
	}
	if len(raw) == 0 || len(raw) > textLockMaxBytes {
		return errors.New("lock byte limit mismatch")
	}
	canonicalRaw, err := canonical.CanonicalizeBounded(raw, textLockMaxBytes)
	if err != nil {
		return fmt.Errorf("canonical JSON: %w", err)
	}
	if !bytes.Equal(raw, canonicalRaw) {
		return errors.New("lock is not exact RFC 8785 canonical JSON")
	}
	var observed map[string]any
	if err := decodeTextLock(raw, &observed); err != nil {
		return fmt.Errorf("decode lock: %w", err)
	}
	if err := verifyTextLockID(observed); err != nil {
		return err
	}
	expectedRaw, err := canonicalTextSemanticInputLock(expectedTextSemanticInputLock())
	if err != nil {
		return err
	}
	if !bytes.Equal(raw, expectedRaw) {
		return errors.New("lock canonical bytes differ from the frozen authority")
	}
	return nil
}

func expectedTextSemanticInputLock() map[string]any {
	lock := map[string]any{
		"schema":      textLockDomain,
		"version":     1,
		"decision_id": "TD-010",
		"authority": map[string]any{
			"decision_id":               "TD-007-T",
			"path":                      "docs/architecture/surface_text_editing_v1.md",
			"bytes":                     266907,
			"sha256":                    "ddbbd42ed4fa31f0cfb80d48778a2d4bd89f011aeba9f36a75ba8b2254cd4322",
			"canonical_preimage_bytes":  76356,
			"canonical_preimage_sha256": "32eb15790579ccdf007deaabe7dd14327d79d5280650ea753a19ea3c7f40f09c",
		},
		"unicode": map[string]any{
			"version":          "17.0.0",
			"acquisition_root": "https://www.unicode.org/Public/17.0.0/ucd/",
			"manifest_format": "relative_path_pipe_decimal_bytes_pipe_" +
				"lowercase_sha256_lf_sorted_bytewise",
			"manifest_bytes":  1704,
			"manifest_sha256": "32fbfc76a7d2b564e4da2612d5d4e4b3c7051a662d2389bb13130c36e71247e4",
			"normalization_policy": "raw_exact_bytes_no_newline_encoding_" +
				"comment_or_archive_transformation",
			"redirect_origin_policy":   "https_only_unicode.org",
			"runtime_authority_policy": "generated_tables_plus_complete_manifest_no_OS_or_ICU_tables",
			"files": []any{
				textByteIdentity(
					"ArabicShaping.txt",
					41441,
					"39afa01e680e27d0fd10b67a9b27be13fbaa3d0efecfb5be45991de9a0d267d0",
				),
				textByteIdentity(
					"BidiBrackets.txt",
					8891,
					"dadbaf38a0d0246e5b805bf8725cb81b7c621f93d030595635f5ba2c2f179428",
				),
				textByteIdentity(
					"BidiCharacterTest.txt",
					6880771,
					"a3e6e905ab5afbe318a96df5401d0372a04cd73ef139ab5e3cf0ae241c255488",
				),
				textByteIdentity(
					"BidiMirroring.txt",
					26827,
					"a2f16fb873ab4fcdf3221cb1a8a85a134ddd6ed03603181823ff5206af3741ce",
				),
				textByteIdentity(
					"BidiTest.txt",
					7959988,
					"888bdfc8090652272d1f859cdb00ae659e2dc6c26740be61ef1d03998a687620",
				),
				textByteIdentity(
					"DerivedCoreProperties.txt",
					1134783,
					"24c7fed1195c482faaefd5c1e7eb821c5ee1fb6de07ecdbaa64b56a99da22c08",
				),
				textByteIdentity(
					"LineBreak.txt",
					263180,
					"e6a18fa91f8f6a6f8e534b1d3f128c21ada45bfe152eb6b1bcc5e15fd8ac92e6",
				),
				textByteIdentity(
					"PropertyValueAliases.txt",
					81858,
					"64e9a5f76f7a1e8b5a47d6a1f9a26522a251208f5276bdfa1559dac7cf2e827a",
				),
				textByteIdentity(
					"ScriptExtensions.txt",
					20707,
					"ec2107e58825a1586acee8e0911ce18260394ac8b87e535ca325f1ccbeb06bc6",
				),
				textByteIdentity(
					"Scripts.txt",
					192460,
					"9f5e50d3abaee7d6ce09480f325c706f485ae3240912527e651954d2d6b035bf",
				),
				textByteIdentity(
					"UnicodeData.txt",
					2198209,
					"2e1efc1dcb59c575eedf5ccae60f95229f706ee6d031835247d843c11d96470c",
				),
				textByteIdentity(
					"auxiliary/GraphemeBreakProperty.txt",
					99377,
					"d6b51d1d2ae5c33b451b7ed994b48f1f4dc62b2272a5831e7fd418514a6bae89",
				),
				textByteIdentity(
					"auxiliary/GraphemeBreakTest.txt",
					126570,
					"e2d134d2c52919bace503ebb6a551c1855fe1a1faec18478c78fff254a1793ec",
				),
				textByteIdentity(
					"auxiliary/LineBreakTest.txt",
					3166819,
					"e69884e0dde6a8724873f885d68c52dc14518abf9ae4ca9e2283b8773db3b752",
				),
				textByteIdentity(
					"auxiliary/WordBreakProperty.txt",
					114445,
					"72274cac1e6b919507db35655c3e175aa27274668a1ece95c28d2069f2ad9852",
				),
				textByteIdentity(
					"auxiliary/WordBreakTest.txt",
					322136,
					"1de23a75f37904abc7d206239ee8d34f8fdf0fb4ab32a7174dfbabbde25419b2",
				),
				textByteIdentity(
					"emoji/emoji-data.txt",
					107324,
					"2cb2bb9455cda83e8481541ecf5b6dfda66a3bb89efa3fa7c5297eccf607b72b",
				),
				textByteIdentity(
					"extracted/DerivedBidiClass.txt",
					173433,
					"4867b4b7f0731ed1bfcd34cc6251211ff1542541fce0734b6fbda139ee80b3a4",
				),
			},
		},
		"font": map[string]any{
			"package": map[string]any{
				"name":    "fonts-dejavu-core",
				"version": "2.37-8",
				"url": "https://archive.ubuntu.com/ubuntu/pool/main/f/" +
					"fonts-dejavu/fonts-dejavu-core_2.37-8_all.deb",
				"bytes":  835172,
				"sha256": "40049660c194f3b8a2541fc7369efebb10e9f94bdac836a2f38fafedd10fa73a",
			},
			"runtime_font": map[string]any{
				"name":         "DejaVuSans.ttf",
				"archive_path": "data.tar.zst:./usr/share/fonts/truetype/dejavu/DejaVuSans.ttf",
				"bytes":        759720,
				"sha256":       "ae7b7855e115a5966d8b1b3f80f254ccc117ec86f9965e202ee2940453837280",
			},
			"tables": []any{
				textByteIdentity(
					"GDEF",
					658,
					"0a7017ecf3ae8bff4441bd6aea721fb435602240707b48592756424817f13e9b",
				),
				textByteIdentity(
					"GSUB",
					5598,
					"f795122722ca922dbbd0fd2589ba5b29f3dea94d1b9c7548ea296aca156fe05c",
				),
				textByteIdentity(
					"GPOS",
					40586,
					"0c7e4d2914e5fa09454e6fbfadb8c9f249309495563be80c94223a306a892c1b",
				),
				textByteIdentity(
					"kern",
					16380,
					"93682eebd3413472a4275629d6dc80afdc4d1f752756fde7fe6c079d365124e2",
				),
			},
			"layout_profile": map[string]any{
				"descriptor": "tetra.opentype.dejavusans-layout-profile.v1",
				"rows":       14,
				"bytes":      2890,
				"sha256":     "62750cbd03b88d85f9551387f1bd5795ec554c0b12750f9385210fc8fde0d592",
			},
			"policy": "exact_packaged_bytes_only_no_discovery_no_fallback",
		},
		"opentype": map[string]any{
			"version":            "1.9.1",
			"transport":          "Microsoft Learn text/markdown; charset=utf-8 raw HTTP 200 bytes",
			"source_url_prefix":  "https://learn.microsoft.com/en-us/typography/opentype/spec/",
			"source_path_prefix": "typographydocs/opentype/spec/",
			"manifest": map[string]any{
				"name":             "tetra.opentype.source-lock.v1",
				"bytes":            1682,
				"sha256":           "0fea69f80664e053570b163901edccc46123cedd76b64338e0bfed0b63dada58",
				"page_count":       14,
				"page_bytes_total": 512012,
			},
			"pages": []any{
				textOpenTypePage(
					"chapter2.md",
					110217,
					"a72a874601db25ab30bc076220558587fcb199c615465e7112eb056386f95967",
					"54f34ea45cd132f2739b100b600b6f2cac540708",
				),
				textOpenTypePage(
					"cmap.md",
					41492,
					"4e0df7a6f100e6f26835affb24f5dea173c1dc7eafbe6359407a83bf5f847643",
					"810414e13e39f68adfb5f12d525e6b50c850fbbc",
				),
				textOpenTypePage(
					"gdef.md",
					31721,
					"77201aafd9ba5ddd06b17d964aef7e18637a997a30b2b347f39babd1ea8b3266",
					"810414e13e39f68adfb5f12d525e6b50c850fbbc",
				),
				textOpenTypePage(
					"glyf.md",
					28350,
					"f4e1b3fa054dde5c59d2cc278643615deb9e52209d96451269b14741803fffad",
					"810414e13e39f68adfb5f12d525e6b50c850fbbc",
				),
				textOpenTypePage(
					"gpos.md",
					119141,
					"589f3e161a9e181ea3e5feaa9e2619c0aa2f320612d0601accfd14a6ed348db8",
					"810414e13e39f68adfb5f12d525e6b50c850fbbc",
				),
				textOpenTypePage(
					"gsub.md",
					71378,
					"7ff410c9ab44b5b4b0dc92de46c964803e0a5354a3e45db7acce7af6aed804f6",
					"810414e13e39f68adfb5f12d525e6b50c850fbbc",
				),
				textOpenTypePage(
					"head.md",
					9559,
					"3d5aa6d1d1d010f1bef646904333d609e30923a60a976ad1d19e1c0f2900f8a1",
					"810414e13e39f68adfb5f12d525e6b50c850fbbc",
				),
				textOpenTypePage(
					"hhea.md",
					5074,
					"aaee9b633ca70d3251641bf8dbb3024846fc18d8d0a298b7c9e9abcb9d528949",
					"810414e13e39f68adfb5f12d525e6b50c850fbbc",
				),
				textOpenTypePage(
					"hmtx.md",
					6982,
					"3742d19a6ba88c8019fda9e6f713acbcb9bce9873b98c51c939f4e218b9f9156",
					"810414e13e39f68adfb5f12d525e6b50c850fbbc",
				),
				textOpenTypePage(
					"kern.md",
					10325,
					"2e5b9921c556c806f314e1a03ed0d05ac5f36bf7b81fe9d5e637f35bca8b2747",
					"810414e13e39f68adfb5f12d525e6b50c850fbbc",
				),
				textOpenTypePage(
					"loca.md",
					3368,
					"88653773c55306070b22b39ac4efd834a979273cbd405115f735b7e60c878adb",
					"810414e13e39f68adfb5f12d525e6b50c850fbbc",
				),
				textOpenTypePage(
					"maxp.md",
					3725,
					"0d1a5137ceb08db95e383301c754f3e29e6424eba4ad206f42970281b21af2e6",
					"7a06e1def6e2f40e43dc8897e5372614bcc413f6",
				),
				textOpenTypePage(
					"otff.md",
					31465,
					"41922e16d5ddc92d2287f72b9a25af7103bb71a1659df9f544efdf496271b411",
					"9fd3f7b24062807b6359a7d0b9b8c9ebef16677c",
				),
				textOpenTypePage(
					"recom.md",
					39215,
					"f75b5d06616a747182382e8269e57324bf0786e6b4d3138824574d3911edcc5f",
					"810414e13e39f68adfb5f12d525e6b50c850fbbc",
				),
			},
		},
		"offline_oracles": []any{
			map[string]any{
				"name": "HarfBuzz", "tag": "14.2.1",
				"tag_object":           "77a832110d40b0179636f5be8f8781f8299d7e50",
				"commit":               "56feae4035bdd48f62ba2b8d8c16232d4d89b3a4",
				"request":              "https://github.com/harfbuzz/harfbuzz/archive/refs/tags/14.2.1.tar.gz",
				"redirect_count":       1,
				"redirect_destination": "https://codeload.github.com/harfbuzz/harfbuzz/tar.gz/refs/tags/14.2.1",
				"bytes":                37415150,
				"sha256": "3c2a9006a7e1bf58737e557014d7882c554c628fb" +
					"379a9f00008f5ea53dbbdfb",
				"entries": 3888, "prefix": "harfbuzz-14.2.1/", "role": "OFFLINE_GOLDEN_ONLY",
			},
			map[string]any{
				"name": "FreeType", "tag": "VER-2-14-3",
				"tag_object": "c740f0fda4274d6ffd2e5b64a25b06ef69803a07",
				"commit":     "0a0221a1347e2f1e07c395263540026e9a0aa7c7",
				"request": "https://gitlab.freedesktop.org/freetype/freetype/-/archive/" +
					"0a0221a1347e2f1e07c395263540026e9a0aa7c7/" +
					"freetype-0a0221a1347e2f1e07c395263540026e9a0aa7c7.tar.gz",
				"redirect_count":       0,
				"redirect_destination": "",
				"bytes":                2517889,
				"sha256": "11cd478953fc1d382f20a233b8e2aed6c31b47cbf" +
					"0568c4bdb3334bcc1550698",
				"entries": 818,
				"prefix":  "freetype-0a0221a1347e2f1e07c395263540026e9a0aa7c7/",
				"role":    "OFFLINE_GOLDEN_ONLY",
			},
		},
		"platform_protocols": map[string]any{
			"wayland": map[string]any{
				"version": "1.49", "commit": "ee78491a237eaff9389a0ccf8680521d074407d3",
				"path":  "unstable/text-input/text-input-unstable-v3.xml",
				"bytes": 28120, "sha256": "160815cda13c285a30df1971d8f0a5b3aac07071537df59916d2f748b18e4f59",
			},
			"linux_ime": map[string]any{
				"profile": "A11-TEXT-SWAY19-v1", "capability": "CAP-A11-TEXT-SWAY19-V1",
				"sway": map[string]any{
					"version": "1.9", "commit": "1a3cfc50c15124c2be18c025e609112ee15de4aa",
					"archive_bytes":  5582007,
					"archive_sha256": "1cb514c03c3b12f96ee57c9b69616c7aa7503c38dc3112d055e0566b65780f3c",
					"source": textByteIdentity(
						"sway/server.c",
						14440,
						"62dc0320adab0bca2c1f8a87151455c429955d9b190610f46b5eaf0914f6c366",
					),
				},
				"wlroots": map[string]any{
					"version": "0.17.1", "commit": "3f2aced8c6fd00b0b71da24c790850af2004052b",
					"archive_bytes":  608140,
					"archive_sha256": "299b3f25fd244718b09c3441cb44a4b1b0600d948ca1b9484efd645873902957",
					"source": textByteIdentity(
						"types/wlr_text_input_v3.c",
						11529,
						"839d55ff3fec63d1db3c914091579c57dda0ac5d21977de416b9cfbe6b2cbaaa",
					),
				},
			},
			"web": map[string]any{
				"revision": "de324390a56499051e76cb17d38b7daa4cc2c5ec",
				"spec": map[string]any{
					"path": "index.html", "bytes": 71999,
					"sha256": "913ec72b6d5b5fb73236e4b27e69c96a11de46927b3aa7a0407672789f717a56",
					"url": "https://raw.githubusercontent.com/w3c/edit-context/" +
						"de324390a56499051e76cb17d38b7daa4cc2c5ec/index.html",
				},
				"rejected_stale_source": textByteIdentity(
					"editcontext.webidl",
					2354,
					"1bc427a7a03789d67defbc5b1c3e2a2ef2e6dcb021c22aa0817e76d9cc39bd4c",
				),
				"chromium": map[string]any{
					"tag": "148.0.7778.97", "commit": "6b3fa66a923a9442c8ab0bc71b4b41ff24528d3b",
					"sources": []any{
						textByteIdentity(
							"edit_context.idl",
							1522,
							"60ddbc698a9d12873d019eed64d93bceb313d43d759b3411473e4f221eaebae3",
						),
						textByteIdentity(
							"edit_context.cc",
							38772,
							"e588da0efc79bc3a03976d9e68197a2422a24d04104f48d620632316882cf60f",
						),
						textByteIdentity(
							"edit_context.h",
							15687,
							"4157ed1b93db4414755cb1e5aed3b537645fc835ab47bb425f0162f536462acc",
						),
						textByteIdentity(
							"html_element.idl",
							4605,
							"6c941329d64a8ebff6661344f2cbf3d6acc86a9632816e69b47bda77ebde5610",
						),
					},
				},
				"browser": map[string]any{
					"product": "Chrome for Testing", "version": "148.0.7778.97",
					"revision":                 1610480,
					"linux_x64_archive_sha256": "8a760543807c67d3836d530cc4bc2e39c93e217f1629ec6ea311415fdfa21a75",
				},
			},
		},
	}
	lock["lock_id"] = textLockID(lock)
	return lock
}

func textByteIdentity(path string, bytes int, sha string) map[string]any {
	return map[string]any{"path": path, "bytes": bytes, "sha256": sha}
}

func textOpenTypePage(path string, bytes int, sha, commit string) map[string]any {
	return map[string]any{
		"path": path, "bytes": bytes, "sha256": sha, "commit": commit,
		"source_path": "typographydocs/opentype/spec/" + path,
		"url":         "https://learn.microsoft.com/en-us/typography/opentype/spec/" + path[:len(path)-3],
	}
}

func canonicalTextSemanticInputLock(value any) ([]byte, error) {
	raw, err := json.Marshal(value)
	if err != nil {
		return nil, err
	}
	return canonical.CanonicalizeBounded(raw, textLockMaxBytes)
}

func verifyTextLockID(lock map[string]any) error {
	observed, ok := lock["lock_id"].(string)
	if !ok || !textSHA256Pattern.MatchString(observed) {
		return errors.New("lock_id is absent or malformed")
	}
	if observed != textLockID(lock) {
		return errors.New("lock_id mismatch")
	}
	return nil
}

func textLockID(lock map[string]any) string {
	body := make(map[string]any, len(lock))
	for key, value := range lock {
		if key != "lock_id" {
			body[key] = value
		}
	}
	payload, err := canonicalTextSemanticInputLock(body)
	if err != nil {
		panic(err)
	}
	frame := make([]byte, 0, len(textLockDomain)+9+len(payload))
	frame = append(frame, textLockDomain...)
	frame = append(frame, 0)
	var width [8]byte
	binary.BigEndian.PutUint64(width[:], uint64(len(payload)))
	frame = append(frame, width[:]...)
	frame = append(frame, payload...)
	return textSHA256Hex(frame)
}

func decodeTextLock(raw []byte, target any) error {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	if err := decoder.Decode(target); err != nil {
		return err
	}
	var trailing any
	if err := decoder.Decode(&trailing); err != io.EOF {
		if err == nil {
			return errors.New("JSON has trailing value")
		}
		return err
	}
	return nil
}

func textSHA256Hex(raw []byte) string {
	digest := sha256.Sum256(raw)
	return hex.EncodeToString(digest[:])
}

func validateExpectedTextIdentities() error {
	lock := expectedTextSemanticInputLock()
	if lock["schema"] != textLockDomain || lock["decision_id"] != "TD-010" {
		return errors.New("top-level identity mismatch")
	}
	var walk func(any) error
	walk = func(value any) error {
		switch item := value.(type) {
		case map[string]any:
			for key, child := range item {
				if key == "sha256" ||
					key == "manifest_sha256" ||
					key == "canonical_preimage_sha256" ||
					key == "archive_sha256" ||
					key == "linux_x64_archive_sha256" {
					text, ok := child.(string)
					if !ok || !textSHA256Pattern.MatchString(text) {
						return fmt.Errorf("%s is not a lowercase SHA-256", key)
					}
				}
				if key == "commit" || key == "tag_object" {
					text, ok := child.(string)
					if !ok || !textGitPattern.MatchString(text) {
						return fmt.Errorf("%s is not a full Git object identity", key)
					}
				}
				if key == "revision" {
					if text, ok := child.(string); ok && !textGitPattern.MatchString(text) {
						return errors.New("revision is not a full Git object identity")
					}
				}
				if err := walk(child); err != nil {
					return err
				}
			}
		case []any:
			for _, child := range item {
				if err := walk(child); err != nil {
					return err
				}
			}
		}
		return nil
	}
	return walk(lock)
}
