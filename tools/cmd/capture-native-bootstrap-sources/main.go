package main

import (
	"bufio"
	"bytes"
	"context"
	"crypto"
	"crypto/dsa"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/rsa"
	"crypto/sha1"
	"crypto/sha256"
	_ "crypto/sha512"
	"crypto/tls"
	"crypto/x509"
	"encoding/asn1"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"errors"
	"flag"
	"fmt"
	"hash"
	"io"
	"math/big"
	"mime"
	"net"
	"net/http"
	"net/url"
	"os"
	"path"
	"sort"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
	"unicode/utf8"
	"unsafe"

	"github.com/ProtonMail/go-crypto/openpgp/clearsign"
	openpgppacket "github.com/ProtonMail/go-crypto/openpgp/packet"
	ct "github.com/google/certificate-transparency-go"
	"github.com/google/certificate-transparency-go/ctutil"
	ctx509 "github.com/google/certificate-transparency-go/x509"
	"github.com/google/certificate-transparency-go/x509util"
	"github.com/transparency-dev/merkle/proof"
	"github.com/transparency-dev/merkle/rfc6962"
	"github.com/xi2/xz"
	"golang.org/x/mod/sumdb/note"
	contract "tetra_language/tools/internal/nativebootstrapcontract"
	"tetra_language/tools/internal/v1roadmapexec/canonical"
)

const (
	releaseSchemaPrefix     = "https://tetra-lang.org/schemas/release/"
	decisionID              = "TD-010F-A8-PRODUCT-CAPSULE-V62"
	commandRegistryID       = contract.CommandSourceRegistryV47ID
	commandRowID            = "cba436dc35fc3f0c54c80b426b59e589cdb575a698deccc3934dc4f9e0136f89"
	recipeSchema            = releaseSchemaPrefix + "native-bootstrap-recipe.v48.schema.json"
	v61DecisionID           = "TD-010F-A8-PRODUCT-CAPSULE-V61"
	v61RegistryID           = contract.CommandSourceRegistryV46ID
	v61CommandRowID         = "601fd3963e24b5f2ea0849b9f60ff20cc401013be58d1fc3ee8b314a03c49171"
	v61RecipeSchema         = releaseSchemaPrefix + "native-bootstrap-recipe.v47.schema.json"
	v60DecisionID           = "TD-010F-A8-PRODUCT-CAPSULE-V60"
	v60RegistryID           = contract.CommandSourceRegistryV45ID
	v60CommandRowID         = "5c428191d12b59debdf704d078f4ea66705ddfe51327dda70e0dda6db38935d5"
	v60RecipeSchema         = releaseSchemaPrefix + "native-bootstrap-recipe.v46.schema.json"
	v59DecisionID           = "TD-010F-A8-PRODUCT-CAPSULE-V59"
	v59RegistryID           = contract.CommandSourceRegistryV44ID
	v59CommandRowID         = "ca35d7b94b0e99ffda5a71f9290a9542609f96215ef208031f4793c8f86cbe1b"
	v59RecipeSchema         = releaseSchemaPrefix + "native-bootstrap-recipe.v45.schema.json"
	v58DecisionID           = "TD-010F-A8-PRODUCT-CAPSULE-V58"
	v58RegistryID           = contract.CommandSourceRegistryV43ID
	v58CommandRowID         = "23bbea54af5187a3d4e911fffed28ec0adb12bd7f122da39073b75fa943a994b"
	v58RecipeSchema         = releaseSchemaPrefix + "native-bootstrap-recipe.v44.schema.json"
	v57DecisionID           = "TD-010F-A8-PRODUCT-CAPSULE-V57"
	v57RegistryID           = contract.CommandSourceRegistryV42ID
	v57CommandRowID         = "702f074899708543b576b1afc5236a1b1717cf68cfd1c5c4de889c77d744fe2a"
	v57RecipeSchema         = releaseSchemaPrefix + "native-bootstrap-recipe.v43.schema.json"
	v56DecisionID           = "TD-010F-A8-PRODUCT-CAPSULE-V56"
	v56RegistryID           = contract.CommandSourceRegistryV41ID
	v56CommandRowID         = "176a36bcfbdd8ddd8c8b0b11a619dc7668c2dd715062c2ba54072ca0c46cfedd"
	v56RecipeSchema         = releaseSchemaPrefix + "native-bootstrap-recipe.v42.schema.json"
	v55DecisionID           = "TD-010F-A8-PRODUCT-CAPSULE-V55"
	v55RegistryID           = contract.CommandSourceRegistryV40ID
	v55CommandRowID         = "2c80e56ec31458b3e8593dd04413d6068b7cd04b419dd3b579e6263d5ecd9520"
	v55RecipeSchema         = releaseSchemaPrefix + "native-bootstrap-recipe.v41.schema.json"
	v54DecisionID           = "TD-010F-A8-PRODUCT-CAPSULE-V54"
	v54RegistryID           = contract.CommandSourceRegistryV39ID
	v54CommandRowID         = "5888c247aedf09536c30a0a1f3d7f3a2808cf3fcaa92c081f504144ae5f422c9"
	v54RecipeSchema         = releaseSchemaPrefix + "native-bootstrap-recipe.v40.schema.json"
	v53DecisionID           = "TD-010F-A8-PRODUCT-CAPSULE-V53"
	v53RegistryID           = contract.CommandSourceRegistryV38ID
	v53CommandRowID         = "e03b5f5a659ef528151c18d1777a4ed4a2a51dd8e0ebacc8993db45a057ba5b1"
	v53RecipeSchema         = releaseSchemaPrefix + "native-bootstrap-recipe.v39.schema.json"
	v52DecisionID           = "TD-010F-A8-PRODUCT-CAPSULE-V52"
	v52RegistryID           = contract.CommandSourceRegistryV37ID
	v52CommandRowID         = "15ce887087496c92449681d428fbe7c758f09db6ce5cd24f3ba705894af7a14e"
	v52RecipeSchema         = releaseSchemaPrefix + "native-bootstrap-recipe.v38.schema.json"
	v51DecisionID           = "TD-010F-A8-PRODUCT-CAPSULE-V51"
	v51RegistryID           = contract.CommandSourceRegistryV36ID
	v51CommandRowID         = "cf323a0f1319bfb24c96b23e09fb2cbee58b5ab7ebf153ce8ff6bc3c64828dbe"
	v51RecipeSchema         = releaseSchemaPrefix + "native-bootstrap-recipe.v37.schema.json"
	v50DecisionID           = "TD-010F-A8-PRODUCT-CAPSULE-V50"
	v50RegistryID           = contract.CommandSourceRegistryV35ID
	v50CommandRowID         = "79c04a69f7983f0c4ce899c5801b072bab3266b0eea5220190c619198c6fa8e0"
	v50RecipeSchema         = releaseSchemaPrefix + "native-bootstrap-recipe.v36.schema.json"
	v49DecisionID           = "TD-010F-A8-PRODUCT-CAPSULE-V49"
	v49RegistryID           = contract.CommandSourceRegistryV34ID
	v49CommandRowID         = "382e86ea22ae46d2e3cbf2e08a629ed186b02415de5dce4922be9a75f1f56b29"
	v49RecipeSchema         = releaseSchemaPrefix + "native-bootstrap-recipe.v35.schema.json"
	v48DecisionID           = "TD-010F-A8-PRODUCT-CAPSULE-V48"
	v48RegistryID           = contract.CommandSourceRegistryV33ID
	v48CommandRowID         = "2537f14fd5673f9c087ff8204e8dec97d52dd3fabb1c764f2babca19b5fb490d"
	v48RecipeSchema         = releaseSchemaPrefix + "native-bootstrap-recipe.v34.schema.json"
	v47DecisionID           = "TD-010F-A8-PRODUCT-CAPSULE-V47"
	v47RegistryID           = contract.CommandSourceRegistryV32ID
	v47CommandRowID         = "d436c57f99a9de51a45c92149f5a7e74328bb1efdbe77be45105f40939f75fd9"
	v47RecipeSchema         = releaseSchemaPrefix + "native-bootstrap-recipe.v33.schema.json"
	v46DecisionID           = "TD-010F-A8-PRODUCT-CAPSULE-V46"
	v46RegistryID           = contract.CommandSourceRegistryV31ID
	v46CommandRowID         = "cf5f40cbfd58be658f73e06ca06b84c0a79c8a1bdc326d4347cc34f0e29c0903"
	v46RecipeSchema         = releaseSchemaPrefix + "native-bootstrap-recipe.v32.schema.json"
	v45DecisionID           = "TD-010F-A8-PRODUCT-CAPSULE-V45"
	v45RegistryID           = contract.CommandSourceRegistryV30ID
	v45CommandRowID         = "37820800fbdc1ba5fa51a19bf8ee5f0ceba48d5dd15c3880ca24c504b53da64b"
	v45RecipeSchema         = releaseSchemaPrefix + "native-bootstrap-recipe.v31.schema.json"
	v44DecisionID           = "TD-010F-A8-PRODUCT-CAPSULE-V44"
	v44RegistryID           = contract.CommandSourceRegistryV29ID
	v44CommandRowID         = "85b7affc7fd1b32d9a6106c121fd3700ca8ad128178fb9a1fd88fc33646e2081"
	v44RecipeSchema         = releaseSchemaPrefix + "native-bootstrap-recipe.v30.schema.json"
	v43DecisionID           = "TD-010F-A8-PRODUCT-CAPSULE-V43"
	v43RegistryID           = contract.CommandSourceRegistryV28ID
	v43CommandRowID         = "eae6576b0229d904f36bedfa6071894933cd98b33367effc8f9eba8110a995c1"
	v43RecipeSchema         = releaseSchemaPrefix + "native-bootstrap-recipe.v29.schema.json"
	v42DecisionID           = "TD-010F-A8-PRODUCT-CAPSULE-V42"
	v42RegistryID           = contract.CommandSourceRegistryV27ID
	v42CommandRowID         = "c719f24f17b9a8eef2d04e9be1e57ed829a3b7500cfd731299d9bb4ce031edea"
	v42RecipeSchema         = releaseSchemaPrefix + "native-bootstrap-recipe.v28.schema.json"
	v41DecisionID           = "TD-010F-A8-PRODUCT-CAPSULE-V41"
	v41RegistryID           = contract.CommandSourceRegistryV26ID
	v41CommandRowID         = "3dde449daefd52abd038eacdb86b2744072d2f830d01e2f41d974d19a3b1d315"
	v41RecipeSchema         = releaseSchemaPrefix + "native-bootstrap-recipe.v27.schema.json"
	v40DecisionID           = "TD-010F-A8-PRODUCT-CAPSULE-V40"
	v40RegistryID           = contract.CommandSourceRegistryV25ID
	v40CommandRowID         = "1c904051556256d9ec6bc0e6a423d1b39d1c448a47c4b63a30a39f5290abcb3f"
	v40RecipeSchema         = releaseSchemaPrefix + "native-bootstrap-recipe.v26.schema.json"
	v39DecisionID           = "TD-010F-A8-PRODUCT-CAPSULE-V39"
	v39RegistryID           = contract.CommandSourceRegistryV24ID
	v39CommandRowID         = "724162e67b2870ce0a28aa33d8d9ba380ebc8842354b97631aa41f6e6efc3178"
	v39RecipeSchema         = releaseSchemaPrefix + "native-bootstrap-recipe.v25.schema.json"
	v38DecisionID           = "TD-010F-A8-PRODUCT-CAPSULE-V38"
	v38RegistryID           = contract.CommandSourceRegistryV23ID
	v38CommandRowID         = "8421d3cb9cc3b90d8427e270a3791127f543e2d259fc012d9e88f4ad419a0ce5"
	v38RecipeSchema         = releaseSchemaPrefix + "native-bootstrap-recipe.v24.schema.json"
	v37DecisionID           = "TD-010F-A8-PRODUCT-CAPSULE-V37"
	v37RegistryID           = contract.CommandSourceRegistryV22ID
	v37CommandRowID         = "215b4afbe2f85293e78dc2e1e283a039b356c5931f6148280a26bcbb882ea936"
	v37RecipeSchema         = releaseSchemaPrefix + "native-bootstrap-recipe.v23.schema.json"
	v36DecisionID           = "TD-010F-A8-PRODUCT-CAPSULE-V36"
	v36RegistryID           = contract.CommandSourceRegistryV21ID
	v36CommandRowID         = "921d5d08c680687141a8cf49ed5feb13d369b5c868fb88191ab370eeb79e9a92"
	v36RecipeSchema         = releaseSchemaPrefix + "native-bootstrap-recipe.v22.schema.json"
	v35DecisionID           = "TD-010F-A8-PRODUCT-CAPSULE-V35"
	v35RegistryID           = contract.CommandSourceRegistryV20ID
	v35CommandRowID         = "706d55305806e61e68b52d3369424a230d351047eea62a747086a44a386e8f9b"
	v35RecipeSchema         = releaseSchemaPrefix + "native-bootstrap-recipe.v21.schema.json"
	v34DecisionID           = "TD-010F-A8-PRODUCT-CAPSULE-V34"
	v34RegistryID           = contract.CommandSourceRegistryV19ID
	v34CommandRowID         = "b4fac2adfb49eb86c3c1abb8c3a3fe9bef555e99032d78b595f1703db85f2af4"
	v34RecipeSchema         = releaseSchemaPrefix + "native-bootstrap-recipe.v20.schema.json"
	v33DecisionID           = "TD-010F-A8-PRODUCT-CAPSULE-V33"
	v33RegistryID           = contract.CommandSourceRegistryV18ID
	v33CommandRowID         = "e6878995da3950409586e6ef1101555379fb3870eb597af9a34642534cf7783c"
	v33RecipeSchema         = releaseSchemaPrefix + "native-bootstrap-recipe.v19.schema.json"
	v32DecisionID           = "TD-010F-A8-PRODUCT-CAPSULE-V32"
	v32RegistryID           = contract.CommandSourceRegistryV17ID
	v32CommandRowID         = "958fb2cbe9f934744aeae6187a53e934c68b6423797004e9b6f94f551d5e414d"
	v32RecipeSchema         = releaseSchemaPrefix + "native-bootstrap-recipe.v18.schema.json"
	v31DecisionID           = "TD-010F-A8-PRODUCT-CAPSULE-V31"
	v31RegistryID           = contract.CommandSourceRegistryV16ID
	v31CommandRowID         = "b02d85e65bc7966d74025ba3d686b2febd56b01aae05df0bbbd5e8574c027cbd"
	v31RecipeSchema         = releaseSchemaPrefix + "native-bootstrap-recipe.v17.schema.json"
	v30DecisionID           = "TD-010F-A8-PRODUCT-CAPSULE-V30"
	v30RegistryID           = contract.CommandSourceRegistryV15ID
	v30CommandRowID         = "b59248708d03b4343a154accfb2b15ebf7bc097b65fd6b6990d9e0ab69172462"
	v30RecipeSchema         = releaseSchemaPrefix + "native-bootstrap-recipe.v16.schema.json"
	v29DecisionID           = "TD-010F-A8-PRODUCT-CAPSULE-V29"
	v29RegistryID           = contract.CommandSourceRegistryV14ID
	v29CommandRowID         = "4e1610033cf8c8589f43e3cbc6fcaf51488048ee13cfca1416850960f1c9a5ef"
	v29RecipeSchema         = releaseSchemaPrefix + "native-bootstrap-recipe.v15.schema.json"
	v28DecisionID           = "TD-010F-A8-PRODUCT-CAPSULE-V28"
	v28RegistryID           = contract.CommandSourceRegistryV13ID
	v28CommandRowID         = "42574f1f556b19cabdd3fa23d4fbb6d9d6d5274ac7e5375fde99855508bc707b"
	v28RecipeSchema         = releaseSchemaPrefix + "native-bootstrap-recipe.v14.schema.json"
	v27DecisionID           = "TD-010F-A8-PRODUCT-CAPSULE-V27"
	v27RegistryID           = contract.CommandSourceRegistryV12ID
	v27CommandRowID         = "065ee0e87f71fe1e06dd095132b46e1a71f4993e77ca189d4d355cd09e39a6c3"
	v27RecipeSchema         = releaseSchemaPrefix + "native-bootstrap-recipe.v13.schema.json"
	v26DecisionID           = "TD-010F-A8-PRODUCT-CAPSULE-V26"
	v26RegistryID           = contract.CommandSourceRegistryV11ID
	v26CommandRowID         = "e5db740eecec8cc97ecdd2d9deef837413ea30911a6a345d13f2b9eaddc8e3e3"
	v26RecipeSchema         = releaseSchemaPrefix + "native-bootstrap-recipe.v12.schema.json"
	v25DecisionID           = "TD-010F-A8-PRODUCT-CAPSULE-V25"
	v25RegistryID           = contract.CommandSourceRegistryV10ID
	v25CommandRowID         = "7afeaf233f0b806a917373691beee9d2323d0479ecf144080a1114e1d1aa6072"
	v25RecipeSchema         = releaseSchemaPrefix + "native-bootstrap-recipe.v11.schema.json"
	v24DecisionID           = "TD-010F-A8-PRODUCT-CAPSULE-V24"
	v24RegistryID           = contract.CommandSourceRegistryV9ID
	v24CommandRowID         = "463d1b42db8c0e4d78a5c21a75117b8854a6fddf745064d6fa30e697301fe64d"
	v24RecipeSchema         = releaseSchemaPrefix + "native-bootstrap-recipe.v10.schema.json"
	v23DecisionID           = "TD-010F-A8-PRODUCT-CAPSULE-V23"
	v23RegistryID           = contract.CommandSourceRegistryV8ID
	v23CommandRowID         = "9b0ded5a8b177fbd3b086f5c0384b75be922175cca19080379ad361bcf59fc75"
	v23RecipeSchema         = releaseSchemaPrefix + "native-bootstrap-recipe.v9.schema.json"
	v22DecisionID           = "TD-010F-A8-PRODUCT-CAPSULE-V22"
	v22RegistryID           = contract.CommandSourceRegistryV7ID
	v22CommandRowID         = "957112cbb380597bee0203f6b258c2d2732c6862a6a305a22ed8a46e4b9d3950"
	v22RecipeSchema         = releaseSchemaPrefix + "native-bootstrap-recipe.v8.schema.json"
	v21DecisionID           = "TD-010F-A8-PRODUCT-CAPSULE-V21"
	v21RegistryID           = contract.CommandSourceRegistryV6ID
	v21CommandRowID         = "0338dd6d268f67421ce619c48484fc2a893da29041249ea99a90d830c63dfe84"
	v21RecipeSchema         = releaseSchemaPrefix + "native-bootstrap-recipe.v7.schema.json"
	v20DecisionID           = "TD-010F-A8-PRODUCT-CAPSULE-V20"
	v20RegistryID           = contract.CommandSourceRegistryV5ID
	v20CommandRowID         = "8cbda0f07447fac7b32ef2349c0eb0ddbe88667540a60836feca8740b8bec759"
	v20RecipeSchema         = releaseSchemaPrefix + "native-bootstrap-recipe.v6.schema.json"
	v18DecisionID           = "TD-010F-A8-PRODUCT-CAPSULE-V18"
	v18RegistryID           = contract.CommandSourceRegistryV4ID
	v18CommandRowID         = "f36f33bdc971a9d0fe4db57339c4e8d6c9477095402f700d23fa31d8c9147dfb"
	v18RecipeSchema         = releaseSchemaPrefix + "native-bootstrap-recipe.v5.schema.json"
	v16DecisionID           = "TD-010F-A8-PRODUCT-CAPSULE-V16"
	v16RegistryID           = contract.CommandSourceRegistryV3ID
	v16CommandRowID         = "2e2ee7a8176e24709d1ee0c7e4d222c9d2f1189dca04bec61a571b8181f583ed"
	v16RecipeSchema         = releaseSchemaPrefix + "native-bootstrap-recipe.v4.schema.json"
	legacyDecisionID        = "TD-010F-A8-PRODUCT-CAPSULE-V14"
	legacyRegistryID        = "98e9b73ffa16db58eeebad79f22abbda8bc1f17641d3b31f12b4475e3da35439"
	legacyCommandRowID      = "c42d53e8888a04ac9a100c51162b54777505229193c535678a2e0911a3970d1a"
	legacyRecipeSchema      = releaseSchemaPrefix + "native-bootstrap-recipe.v3.schema.json"
	recipeByteLimit         = 256 << 20
	trustByteLimit          = 16 << 20
	aggregateByteLimit      = uint64(68719476736)
	dynamicPEP740MaxBytes   = uint64(16 << 20)
	markupSafePEP740CoreSHA = "9a5673890f36887ec0f26e7d3875fcdd7f53e96519ab1f0f9556cd7d3f8e911b"
	packagingPEP740CoreSHA  = "bba2287b34d7d9b4f5adce5bb0d8179d53a0d50d9abf17f57f76d82e1eede212"
	frozenCABytes           = 185859
	frozenCASHA256          = "d008b552aa3f17669946adec8aea3e2cec421f6daed602561cd56a28992f6aa5"
	frozenDebianKeyLen      = 55918
	frozenDebianKeySHA      = "506b815cbb32d9b6066b4a2aa524071e071761e7e7f68c3ac74f3061ba852017"
	sourceCaptureUserAgent  = "Tetra-Native-Source-Capture/1.0"
	frozenInReleaseLen      = 151075
	frozenInReleaseSHA      = "77737fa4b34f2693e982cc9ee35736816c35a7778fc2d326cc1bbf5b301fe1aa"
	debianSignerOne         = "4CB50190207B4758A3F73A796ED0E7B82643E131"
	debianSignerTwo         = "4D64FEC119C2029067D6E791F8D2585B8783D481"
	oTmpfile                = 0x410000
	atEmptyPath             = 0x1000
	fGetSeals               = 1034
	fSealSeal               = 0x0001
	fSealShrink             = 0x0002
	fSealGrow               = 0x0004
	fSealWrite              = 0x0008
)

type options struct {
	recipeFD, caBundleFD, keyringFD int
	casRootFD, receiptFD            int
	responseSetFD                   int
	site                            string
}

type recipeModel struct {
	value      map[string]any
	canonical  []byte
	recipeID   string
	decisionID string
	commandRow string
	generation uint64
	registry   map[string]any
	plan       map[string]any
	rules      []map[string]any
	sources    []sourceModel
}

type sourceModel struct {
	value                  map[string]any
	ordinal                int
	sourceID, origin, path string
	terminalHost           string
	terminalPath           string
	expectedBytes          uint64
	expectedSHA256         string
	authenticationMode     string
	authenticationObjects  []map[string]any
}

type capturedObject struct {
	sourceID, objectID, kind string
	relativePath             string
	bytes                    uint64
	sha256                   string
}

type successArtifacts struct {
	casManifest []byte
	responseSet []byte
	receipt     []byte
}

type stagedObject struct {
	capturedObject
	file *os.File
}

type connectionIdentity struct {
	dnsName, selected, peer, tlsVersion, spki string
	cnames, answers                           []string
}

type dnsCapture struct {
	mu      sync.Mutex
	packets [][]byte
}

type dnsCaptureConn struct {
	net.Conn
	capture *dnsCapture
}

type dnsCapturePacketConn struct {
	*dnsCaptureConn
	packet net.PacketConn
}

func (conn *dnsCaptureConn) Read(buffer []byte) (int, error) {
	count, err := conn.Conn.Read(buffer)
	if count > 0 {
		packet := append([]byte(nil), buffer[:count]...)
		if len(packet) >= 2 && int(binary.BigEndian.Uint16(packet[:2])) == len(packet)-2 {
			packet = packet[2:]
		}
		if len(packet) >= 12 {
			conn.capture.mu.Lock()
			conn.capture.packets = append(conn.capture.packets, packet)
			conn.capture.mu.Unlock()
		}
	}
	return count, err
}

func (conn *dnsCapturePacketConn) ReadFrom(buffer []byte) (int, net.Addr, error) {
	count, address, err := conn.packet.ReadFrom(buffer)
	if count > 0 {
		packet := append([]byte(nil), buffer[:count]...)
		if len(packet) >= 12 {
			conn.capture.mu.Lock()
			conn.capture.packets = append(conn.capture.packets, packet)
			conn.capture.mu.Unlock()
		}
	}
	return count, address, err
}

func (conn *dnsCapturePacketConn) WriteTo(buffer []byte, address net.Addr) (int, error) {
	return conn.packet.WriteTo(buffer, address)
}

type classifiedError struct {
	class string
	cause error
}

func (err classifiedError) Error() string { return err.class + ": " + err.cause.Error() }
func (err classifiedError) Unwrap() error { return err.cause }

func main() {
	if err := run(os.Args[1:]); err != nil {
		_, _ = fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(args []string) error {
	o, err := parseOptions(args)
	if err != nil {
		return err
	}
	if err := requireDirectoryFD(o.casRootFD); err != nil {
		return err
	}
	for _, fd := range []int{o.recipeFD, o.caBundleFD, o.keyringFD} {
		if err := requireSealedInputFD(fd); err != nil {
			return err
		}
	}
	if err := requireEmptyOutputFD(o.receiptFD); err != nil {
		return err
	}
	if err := requireEmptyOutputFD(o.responseSetFD); err != nil {
		return err
	}
	raw, err := readFD(o.recipeFD, recipeByteLimit)
	if err != nil {
		return emitFailure(o, nil, nil, nil, classifiedError{"NATIVE_SCHEMA_MISMATCH", err})
	}
	caBundle, err := readFD(o.caBundleFD, trustByteLimit)
	if err != nil {
		return emitFailure(o, raw, nil, nil, classifiedError{"SOURCE_ATTESTATION_INVALID", err})
	}
	keyring, err := readFD(o.keyringFD, trustByteLimit)
	if err != nil {
		return emitFailure(o, raw, caBundle, nil, classifiedError{"SOURCE_ATTESTATION_INVALID", err})
	}
	recipe, err := parseActiveRecipe(raw)
	if err != nil {
		return emitFailure(o, raw, caBundle, keyring, err)
	}
	staged, observations, signature, captureErr := captureAll(context.Background(), o, &recipe, caBundle, keyring)
	if captureErr != nil {
		closeStages(staged)
		return emitFailure(o, raw, caBundle, keyring, captureErr)
	}
	defer closeStages(staged)
	captured := make([]capturedObject, len(staged))
	for index := range staged {
		captured[index] = staged[index].capturedObject
	}
	artifacts, err := buildSuccessArtifacts(recipe, o.site, captured, observations, signature)
	if err != nil {
		return emitFailure(o, raw, caBundle, keyring, classifiedError{"SOURCE_ATTESTATION_INVALID", err})
	}
	installed, err := installCASObjects(o.casRootFD, staged)
	if err != nil {
		return emitFailure(o, raw, caBundle, keyring, classifiedError{"SOURCE_CAPTURE_PUBLICATION_FAILED", err})
	}
	rollback := true
	defer func() {
		if rollback {
			rollbackCASObjects(o.casRootFD, installed)
		}
	}()
	if err := publishBytesAt(o.casRootFD, "source-cas.v1.json", artifacts.casManifest); err != nil {
		return emitFailure(o, raw, caBundle, keyring, classifiedError{"SOURCE_CAPTURE_PUBLICATION_FAILED", err})
	}
	installed = append(installed, "source-cas.v1.json")
	if err := writeOutputFD(o.responseSetFD, artifacts.responseSet); err != nil {
		return emitFailure(o, raw, caBundle, keyring, classifiedError{"SOURCE_CAPTURE_PUBLICATION_FAILED", err})
	}
	if err := writeOutputFD(o.receiptFD, artifacts.receipt); err != nil {
		_ = syscall.Ftruncate(o.responseSetFD, 0)
		_, _ = syscall.Seek(o.responseSetFD, 0, io.SeekStart)
		return emitFailure(o, raw, caBundle, keyring, classifiedError{"SOURCE_CAPTURE_PUBLICATION_FAILED", err})
	}
	rollback = false
	return nil
}

func parseOptions(args []string) (options, error) {
	var o options
	flags := flag.NewFlagSet("capture-native-bootstrap-sources", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	flags.IntVar(&o.recipeFD, "recipe-fd", -1, "")
	flags.IntVar(&o.caBundleFD, "ca-bundle-fd", -1, "")
	flags.IntVar(&o.keyringFD, "keyring-fd", -1, "")
	flags.StringVar(&o.site, "site", "", "")
	flags.IntVar(&o.casRootFD, "cas-root-fd", -1, "")
	flags.IntVar(&o.receiptFD, "receipt-fd", -1, "")
	flags.IntVar(&o.responseSetFD, "response-set-fd", -1, "")
	if err := flags.Parse(args); err != nil || flags.NArg() != 0 {
		return o, errors.New("NATIVE_SCHEMA_MISMATCH: invalid argument grammar")
	}
	if o.recipeFD != 3 || o.caBundleFD != 4 || o.keyringFD != 5 ||
		o.casRootFD != 6 || o.receiptFD != 7 || o.responseSetFD != 8 ||
		(o.site != "HOST_I" && o.site != "HOST_A") {
		return o, errors.New("NATIVE_SCHEMA_MISMATCH: descriptor profile mismatch")
	}
	return o, nil
}

type recipeAuthority struct {
	decisionID, registryID, commandRowID string
	registryDomain, recipeDomain         string
	planDecisionID                       string
	planGeneration                       uint64
	executableTopology                   bool
}

func parseActiveRecipe(raw []byte) (recipeModel, error) {
	recipe, err := parseRecipe(raw)
	if err != nil {
		return recipeModel{}, err
	}
	if recipe.decisionID != decisionID {
		return recipeModel{}, errors.New("NATIVE_SCHEMA_MISMATCH: active recipe successor required")
	}
	return recipe, nil
}

func parseRecipe(raw []byte) (recipeModel, error) {
	canonicalRaw, err := canonicalJSON(raw, recipeByteLimit)
	if err != nil {
		return recipeModel{}, fmt.Errorf("NATIVE_SCHEMA_MISMATCH: %w", err)
	}
	if !bytes.Equal(canonicalRaw, raw) {
		return recipeModel{}, errors.New("NATIVE_SCHEMA_MISMATCH: recipe is not RFC 8785 canonical JSON")
	}
	root, err := decodeObject(raw)
	if err != nil {
		return recipeModel{}, fmt.Errorf("NATIVE_SCHEMA_MISMATCH: %w", err)
	}
	if err := exactKeys(root, strings.Fields("schema decision_id generation command_registry acquisition_plan patch_set deterministic_environment phase_c phase_p rust_chain go_chain command_row_count command_rows test_row_count test_rows lane_row_count lane_rows limits nonclaims recipe_id")); err != nil {
		return recipeModel{}, fmt.Errorf("NATIVE_SCHEMA_MISMATCH: %w", err)
	}
	var authority recipeAuthority
	switch stringValue(root, "schema") {
	case recipeSchema:
		authority = recipeAuthority{
			decisionID: decisionID, registryID: commandRegistryID,
			commandRowID:   commandRowID,
			registryDomain: "tetra.release.native-command-source-registry.v47",
			recipeDomain:   "tetra.release.native-bootstrap-recipe.v48",
			planDecisionID: decisionID, planGeneration: 45,
			executableTopology: true,
		}
	case v61RecipeSchema:
		authority = recipeAuthority{
			decisionID: v61DecisionID, registryID: v61RegistryID,
			commandRowID:   v61CommandRowID,
			registryDomain: "tetra.release.native-command-source-registry.v46",
			recipeDomain:   "tetra.release.native-bootstrap-recipe.v47",
			planDecisionID: v61DecisionID, planGeneration: 44,
			executableTopology: true,
		}
	case v60RecipeSchema:
		authority = recipeAuthority{
			decisionID: v60DecisionID, registryID: v60RegistryID,
			commandRowID:   v60CommandRowID,
			registryDomain: "tetra.release.native-command-source-registry.v45",
			recipeDomain:   "tetra.release.native-bootstrap-recipe.v46",
			planDecisionID: v60DecisionID, planGeneration: 43,
			executableTopology: true,
		}
	case v59RecipeSchema:
		authority = recipeAuthority{
			decisionID: v59DecisionID, registryID: v59RegistryID,
			commandRowID:   v59CommandRowID,
			registryDomain: "tetra.release.native-command-source-registry.v44",
			recipeDomain:   "tetra.release.native-bootstrap-recipe.v45",
			planDecisionID: v59DecisionID, planGeneration: 42,
			executableTopology: true,
		}
	case v58RecipeSchema:
		authority = recipeAuthority{
			decisionID: v58DecisionID, registryID: v58RegistryID,
			commandRowID:   v58CommandRowID,
			registryDomain: "tetra.release.native-command-source-registry.v43",
			recipeDomain:   "tetra.release.native-bootstrap-recipe.v44",
			planDecisionID: v58DecisionID, planGeneration: 41,
			executableTopology: true,
		}
	case v57RecipeSchema:
		authority = recipeAuthority{
			decisionID: v57DecisionID, registryID: v57RegistryID,
			commandRowID:   v57CommandRowID,
			registryDomain: "tetra.release.native-command-source-registry.v42",
			recipeDomain:   "tetra.release.native-bootstrap-recipe.v43",
			planDecisionID: v57DecisionID, planGeneration: 40,
			executableTopology: true,
		}
	case v56RecipeSchema:
		authority = recipeAuthority{
			decisionID: v56DecisionID, registryID: v56RegistryID,
			commandRowID:   v56CommandRowID,
			registryDomain: "tetra.release.native-command-source-registry.v41",
			recipeDomain:   "tetra.release.native-bootstrap-recipe.v42",
			planDecisionID: v56DecisionID, planGeneration: 39,
			executableTopology: true,
		}
	case v55RecipeSchema:
		authority = recipeAuthority{
			decisionID: v55DecisionID, registryID: v55RegistryID,
			commandRowID:   v55CommandRowID,
			registryDomain: "tetra.release.native-command-source-registry.v40",
			recipeDomain:   "tetra.release.native-bootstrap-recipe.v41",
			planDecisionID: v55DecisionID, planGeneration: 38,
			executableTopology: true,
		}
	case v54RecipeSchema:
		authority = recipeAuthority{
			decisionID: v54DecisionID, registryID: v54RegistryID,
			commandRowID:   v54CommandRowID,
			registryDomain: "tetra.release.native-command-source-registry.v39",
			recipeDomain:   "tetra.release.native-bootstrap-recipe.v40",
			planDecisionID: v54DecisionID, planGeneration: 37,
			executableTopology: true,
		}
	case v53RecipeSchema:
		authority = recipeAuthority{
			decisionID: v53DecisionID, registryID: v53RegistryID,
			commandRowID:   v53CommandRowID,
			registryDomain: "tetra.release.native-command-source-registry.v38",
			recipeDomain:   "tetra.release.native-bootstrap-recipe.v39",
			planDecisionID: v53DecisionID, planGeneration: 36,
			executableTopology: true,
		}
	case v52RecipeSchema:
		authority = recipeAuthority{
			decisionID: v52DecisionID, registryID: v52RegistryID,
			commandRowID:   v52CommandRowID,
			registryDomain: "tetra.release.native-command-source-registry.v37",
			recipeDomain:   "tetra.release.native-bootstrap-recipe.v38",
			planDecisionID: v52DecisionID, planGeneration: 35,
			executableTopology: true,
		}
	case v51RecipeSchema:
		authority = recipeAuthority{
			decisionID: v51DecisionID, registryID: v51RegistryID,
			commandRowID:   v51CommandRowID,
			registryDomain: "tetra.release.native-command-source-registry.v36",
			recipeDomain:   "tetra.release.native-bootstrap-recipe.v37",
			planDecisionID: v51DecisionID, planGeneration: 34,
			executableTopology: true,
		}
	case v50RecipeSchema:
		authority = recipeAuthority{
			decisionID: v50DecisionID, registryID: v50RegistryID,
			commandRowID:   v50CommandRowID,
			registryDomain: "tetra.release.native-command-source-registry.v35",
			recipeDomain:   "tetra.release.native-bootstrap-recipe.v36",
			planDecisionID: v50DecisionID, planGeneration: 33,
			executableTopology: true,
		}
	case v49RecipeSchema:
		authority = recipeAuthority{
			decisionID: v49DecisionID, registryID: v49RegistryID,
			commandRowID:   v49CommandRowID,
			registryDomain: "tetra.release.native-command-source-registry.v34",
			recipeDomain:   "tetra.release.native-bootstrap-recipe.v35",
			planDecisionID: v49DecisionID, planGeneration: 32,
			executableTopology: true,
		}
	case v48RecipeSchema:
		authority = recipeAuthority{
			decisionID: v48DecisionID, registryID: v48RegistryID,
			commandRowID:   v48CommandRowID,
			registryDomain: "tetra.release.native-command-source-registry.v33",
			recipeDomain:   "tetra.release.native-bootstrap-recipe.v34",
			planDecisionID: v48DecisionID, planGeneration: 31,
			executableTopology: true,
		}
	case v47RecipeSchema:
		authority = recipeAuthority{
			decisionID: v47DecisionID, registryID: v47RegistryID,
			commandRowID:   v47CommandRowID,
			registryDomain: "tetra.release.native-command-source-registry.v32",
			recipeDomain:   "tetra.release.native-bootstrap-recipe.v33",
			planDecisionID: v47DecisionID, planGeneration: 30,
			executableTopology: true,
		}
	case v46RecipeSchema:
		authority = recipeAuthority{
			decisionID: v46DecisionID, registryID: v46RegistryID,
			commandRowID:   v46CommandRowID,
			registryDomain: "tetra.release.native-command-source-registry.v31",
			recipeDomain:   "tetra.release.native-bootstrap-recipe.v32",
			planDecisionID: v46DecisionID, planGeneration: 29,
			executableTopology: true,
		}
	case v45RecipeSchema:
		authority = recipeAuthority{
			decisionID: v45DecisionID, registryID: v45RegistryID,
			commandRowID:   v45CommandRowID,
			registryDomain: "tetra.release.native-command-source-registry.v30",
			recipeDomain:   "tetra.release.native-bootstrap-recipe.v31",
			planDecisionID: v45DecisionID, planGeneration: 28,
			executableTopology: true,
		}
	case v44RecipeSchema:
		authority = recipeAuthority{
			decisionID: v44DecisionID, registryID: v44RegistryID,
			commandRowID:   v44CommandRowID,
			registryDomain: "tetra.release.native-command-source-registry.v29",
			recipeDomain:   "tetra.release.native-bootstrap-recipe.v30",
			planDecisionID: v44DecisionID, planGeneration: 27,
			executableTopology: true,
		}
	case v43RecipeSchema:
		authority = recipeAuthority{
			decisionID: v43DecisionID, registryID: v43RegistryID,
			commandRowID:   v43CommandRowID,
			registryDomain: "tetra.release.native-command-source-registry.v28",
			recipeDomain:   "tetra.release.native-bootstrap-recipe.v29",
			planDecisionID: v43DecisionID, planGeneration: 26,
			executableTopology: true,
		}
	case v42RecipeSchema:
		authority = recipeAuthority{
			decisionID: v42DecisionID, registryID: v42RegistryID,
			commandRowID:   v42CommandRowID,
			registryDomain: "tetra.release.native-command-source-registry.v27",
			recipeDomain:   "tetra.release.native-bootstrap-recipe.v28",
			planDecisionID: v42DecisionID, planGeneration: 25,
			executableTopology: true,
		}
	case v41RecipeSchema:
		authority = recipeAuthority{
			decisionID: v41DecisionID, registryID: v41RegistryID,
			commandRowID:   v41CommandRowID,
			registryDomain: "tetra.release.native-command-source-registry.v26",
			recipeDomain:   "tetra.release.native-bootstrap-recipe.v27",
			planDecisionID: v41DecisionID, planGeneration: 24,
			executableTopology: true,
		}
	case v40RecipeSchema:
		authority = recipeAuthority{
			decisionID: v40DecisionID, registryID: v40RegistryID,
			commandRowID:   v40CommandRowID,
			registryDomain: "tetra.release.native-command-source-registry.v25",
			recipeDomain:   "tetra.release.native-bootstrap-recipe.v26",
			planDecisionID: v40DecisionID, planGeneration: 23,
			executableTopology: true,
		}
	case v39RecipeSchema:
		authority = recipeAuthority{
			decisionID: v39DecisionID, registryID: v39RegistryID,
			commandRowID:   v39CommandRowID,
			registryDomain: "tetra.release.native-command-source-registry.v24",
			recipeDomain:   "tetra.release.native-bootstrap-recipe.v25",
			planDecisionID: v39DecisionID, planGeneration: 22,
			executableTopology: true,
		}
	case v38RecipeSchema:
		authority = recipeAuthority{
			decisionID: v38DecisionID, registryID: v38RegistryID,
			commandRowID:   v38CommandRowID,
			registryDomain: "tetra.release.native-command-source-registry.v23",
			recipeDomain:   "tetra.release.native-bootstrap-recipe.v24",
			planDecisionID: v38DecisionID, planGeneration: 21,
			executableTopology: true,
		}
	case v37RecipeSchema:
		authority = recipeAuthority{
			decisionID: v37DecisionID, registryID: v37RegistryID,
			commandRowID:   v37CommandRowID,
			registryDomain: "tetra.release.native-command-source-registry.v22",
			recipeDomain:   "tetra.release.native-bootstrap-recipe.v23",
			planDecisionID: v37DecisionID, planGeneration: 20,
			executableTopology: true,
		}
	case v36RecipeSchema:
		authority = recipeAuthority{
			decisionID: v36DecisionID, registryID: v36RegistryID,
			commandRowID:   v36CommandRowID,
			registryDomain: "tetra.release.native-command-source-registry.v21",
			recipeDomain:   "tetra.release.native-bootstrap-recipe.v22",
			planDecisionID: v36DecisionID, planGeneration: 19,
			executableTopology: true,
		}
	case v35RecipeSchema:
		authority = recipeAuthority{
			decisionID: v35DecisionID, registryID: v35RegistryID,
			commandRowID:   v35CommandRowID,
			registryDomain: "tetra.release.native-command-source-registry.v20",
			recipeDomain:   "tetra.release.native-bootstrap-recipe.v21",
			planDecisionID: v35DecisionID, planGeneration: 18,
			executableTopology: true,
		}
	case v34RecipeSchema:
		authority = recipeAuthority{
			decisionID: v34DecisionID, registryID: v34RegistryID,
			commandRowID:   v34CommandRowID,
			registryDomain: "tetra.release.native-command-source-registry.v19",
			recipeDomain:   "tetra.release.native-bootstrap-recipe.v20",
			planDecisionID: v34DecisionID, planGeneration: 17,
			executableTopology: true,
		}
	case v33RecipeSchema:
		authority = recipeAuthority{
			decisionID: v33DecisionID, registryID: v33RegistryID,
			commandRowID:   v33CommandRowID,
			registryDomain: "tetra.release.native-command-source-registry.v18",
			recipeDomain:   "tetra.release.native-bootstrap-recipe.v19",
			planDecisionID: v33DecisionID, planGeneration: 16,
			executableTopology: true,
		}
	case v32RecipeSchema:
		authority = recipeAuthority{
			decisionID: v32DecisionID, registryID: v32RegistryID,
			commandRowID:   v32CommandRowID,
			registryDomain: "tetra.release.native-command-source-registry.v17",
			recipeDomain:   "tetra.release.native-bootstrap-recipe.v18",
			planDecisionID: v32DecisionID, planGeneration: 15,
			executableTopology: true,
		}
	case v31RecipeSchema:
		authority = recipeAuthority{
			decisionID: v31DecisionID, registryID: v31RegistryID,
			commandRowID:   v31CommandRowID,
			registryDomain: "tetra.release.native-command-source-registry.v16",
			recipeDomain:   "tetra.release.native-bootstrap-recipe.v17",
			planDecisionID: v31DecisionID, planGeneration: 14,
			executableTopology: true,
		}
	case v30RecipeSchema:
		authority = recipeAuthority{
			decisionID: v30DecisionID, registryID: v30RegistryID,
			commandRowID:   v30CommandRowID,
			registryDomain: "tetra.release.native-command-source-registry.v15",
			recipeDomain:   "tetra.release.native-bootstrap-recipe.v16",
			planDecisionID: v30DecisionID, planGeneration: 13,
			executableTopology: true,
		}
	case v29RecipeSchema:
		authority = recipeAuthority{
			decisionID: v29DecisionID, registryID: v29RegistryID,
			commandRowID:   v29CommandRowID,
			registryDomain: "tetra.release.native-command-source-registry.v14",
			recipeDomain:   "tetra.release.native-bootstrap-recipe.v15",
			planDecisionID: v29DecisionID, planGeneration: 12,
			executableTopology: true,
		}
	case v28RecipeSchema:
		authority = recipeAuthority{
			decisionID: v28DecisionID, registryID: v28RegistryID,
			commandRowID:   v28CommandRowID,
			registryDomain: "tetra.release.native-command-source-registry.v13",
			recipeDomain:   "tetra.release.native-bootstrap-recipe.v14",
			planDecisionID: v28DecisionID, planGeneration: 11,
			executableTopology: true,
		}
	case v27RecipeSchema:
		authority = recipeAuthority{
			decisionID: v27DecisionID, registryID: v27RegistryID,
			commandRowID:   v27CommandRowID,
			registryDomain: "tetra.release.native-command-source-registry.v12",
			recipeDomain:   "tetra.release.native-bootstrap-recipe.v13",
			planDecisionID: v27DecisionID, planGeneration: 10,
			executableTopology: true,
		}
	case v26RecipeSchema:
		authority = recipeAuthority{
			decisionID: v26DecisionID, registryID: v26RegistryID,
			commandRowID:   v26CommandRowID,
			registryDomain: "tetra.release.native-command-source-registry.v11",
			recipeDomain:   "tetra.release.native-bootstrap-recipe.v12",
			planDecisionID: v26DecisionID, planGeneration: 9,
			executableTopology: true,
		}
	case v25RecipeSchema:
		authority = recipeAuthority{
			decisionID: v25DecisionID, registryID: v25RegistryID,
			commandRowID:   v25CommandRowID,
			registryDomain: "tetra.release.native-command-source-registry.v10",
			recipeDomain:   "tetra.release.native-bootstrap-recipe.v11",
			planDecisionID: v25DecisionID, planGeneration: 8,
			executableTopology: true,
		}
	case v24RecipeSchema:
		authority = recipeAuthority{
			decisionID: v24DecisionID, registryID: v24RegistryID,
			commandRowID:   v24CommandRowID,
			registryDomain: "tetra.release.native-command-source-registry.v9",
			recipeDomain:   "tetra.release.native-bootstrap-recipe.v10",
			planDecisionID: v24DecisionID, planGeneration: 7,
			executableTopology: true,
		}
	case v23RecipeSchema:
		authority = recipeAuthority{
			decisionID: v23DecisionID, registryID: v23RegistryID,
			commandRowID:   v23CommandRowID,
			registryDomain: "tetra.release.native-command-source-registry.v8",
			recipeDomain:   "tetra.release.native-bootstrap-recipe.v9",
			planDecisionID: v23DecisionID, planGeneration: 6,
			executableTopology: true,
		}
	case v22RecipeSchema:
		authority = recipeAuthority{
			decisionID: v22DecisionID, registryID: v22RegistryID,
			commandRowID:   v22CommandRowID,
			registryDomain: "tetra.release.native-command-source-registry.v7",
			recipeDomain:   "tetra.release.native-bootstrap-recipe.v8",
			planDecisionID: v22DecisionID, planGeneration: 5,
			executableTopology: true,
		}
	case v21RecipeSchema:
		authority = recipeAuthority{
			decisionID: v21DecisionID, registryID: v21RegistryID,
			commandRowID:   v21CommandRowID,
			registryDomain: "tetra.release.native-command-source-registry.v6",
			recipeDomain:   "tetra.release.native-bootstrap-recipe.v7",
			planDecisionID: v21DecisionID, planGeneration: 4,
			executableTopology: true,
		}
	case v20RecipeSchema:
		authority = recipeAuthority{
			decisionID: v20DecisionID, registryID: v20RegistryID,
			commandRowID:   v20CommandRowID,
			registryDomain: "tetra.release.native-command-source-registry.v5",
			recipeDomain:   "tetra.release.native-bootstrap-recipe.v6",
			planDecisionID: v20DecisionID, planGeneration: 3,
			executableTopology: true,
		}
	case v18RecipeSchema:
		authority = recipeAuthority{
			decisionID: v18DecisionID, registryID: v18RegistryID,
			commandRowID:   v18CommandRowID,
			registryDomain: "tetra.release.native-command-source-registry.v4",
			recipeDomain:   "tetra.release.native-bootstrap-recipe.v5",
			planDecisionID: v18DecisionID, planGeneration: 2,
			executableTopology: true,
		}
	case v16RecipeSchema:
		authority = recipeAuthority{
			decisionID: v16DecisionID, registryID: v16RegistryID,
			commandRowID:   v16CommandRowID,
			registryDomain: "tetra.release.native-command-source-registry.v3",
			recipeDomain:   "tetra.release.native-bootstrap-recipe.v4",
			planDecisionID: legacyDecisionID, planGeneration: 1,
			executableTopology: true,
		}
	case legacyRecipeSchema:
		authority = recipeAuthority{
			decisionID: legacyDecisionID, registryID: legacyRegistryID,
			commandRowID:   legacyCommandRowID,
			registryDomain: "tetra.release.native-command-source-registry.v1",
			recipeDomain:   "tetra.release.native-bootstrap-recipe.v3",
			planDecisionID: legacyDecisionID, planGeneration: 1,
		}
	default:
		return recipeModel{}, errors.New("NATIVE_SCHEMA_MISMATCH: recipe schema mismatch")
	}
	if stringValue(root, "decision_id") != authority.decisionID {
		return recipeModel{}, errors.New("NATIVE_SCHEMA_MISMATCH: recipe authority mismatch")
	}
	generation, ok := uintValue(root, "generation", 1, 9007199254740991)
	if !ok {
		return recipeModel{}, errors.New("NATIVE_SCHEMA_MISMATCH: generation invalid")
	}
	registry, ok := mapValue(root, "command_registry")
	if !ok || stringValue(registry, "decision_id") != authority.decisionID ||
		stringValue(registry, "registry_id") != authority.registryID ||
		objectID(authority.registryDomain, registry, "registry_id") != authority.registryID {
		return recipeModel{}, errors.New("COMMAND_REGISTRY_MISMATCH: active registry identity")
	}
	registryRows, ok := arrayValue(registry, "rows")
	rowCount, countOK := uintValue(registry, "row_count", 15, 15)
	if !ok || !countOK || rowCount != 15 || len(registryRows) != 15 {
		return recipeModel{}, errors.New("COMMAND_REGISTRY_MISMATCH: row closure")
	}
	row2, ok := registryRows[2].(map[string]any)
	if !ok || stringValue(row2, "row_id") != authority.commandRowID || stringValue(row2, "executable_id") != "capture-native-bootstrap-sources" {
		return recipeModel{}, errors.New("COMMAND_REGISTRY_MISMATCH: row 2 authority")
	}
	plan, ok := mapValue(root, "acquisition_plan")
	if !ok {
		return recipeModel{}, errors.New("SOURCE_ROW_IDENTITY_MISMATCH: acquisition plan absent")
	}
	rawSources, rules, err := validateAcquisitionPlan(
		plan, authority.planDecisionID, authority.planGeneration,
	)
	if err != nil {
		return recipeModel{}, err
	}
	if len(rawSources) == 0 || len(rawSources) > 65535 {
		return recipeModel{}, errors.New("SOURCE_ROW_IDENTITY_MISMATCH: literal source closure cardinality")
	}
	sources := make([]sourceModel, 0, len(rawSources))
	seen := make(map[string]struct{}, len(rawSources))
	for index, rawSource := range rawSources {
		row, ok := rawSource.(map[string]any)
		if !ok {
			return recipeModel{}, errors.New("SOURCE_ROW_IDENTITY_MISMATCH: row is not an object")
		}
		source, err := parseSource(row, index)
		if err != nil {
			return recipeModel{}, err
		}
		if _, exists := seen[source.sourceID]; exists {
			return recipeModel{}, fmt.Errorf("SOURCE_ROW_IDENTITY_MISMATCH: duplicate %s", source.sourceID)
		}
		seen[source.sourceID] = struct{}{}
		sources = append(sources, source)
	}
	if err := validateTerminalRustSource(sources); err != nil {
		return recipeModel{}, fmt.Errorf("RUST_SOURCE_IDENTITY_MISMATCH: %w", err)
	}
	for countKey, rowsKey := range map[string]string{
		"command_row_count": "command_rows", "test_row_count": "test_rows", "lane_row_count": "lane_rows",
	} {
		rows, rowsOK := arrayValue(root, rowsKey)
		count, countOK := uintValue(root, countKey, 0, 4294967295)
		if !rowsOK || !countOK || count != uint64(len(rows)) {
			return recipeModel{}, fmt.Errorf("NATIVE_SCHEMA_MISMATCH: %s cardinality", rowsKey)
		}
	}
	if err := validateRecipeStaticClosure(root, authority, sources, rules); err != nil {
		return recipeModel{}, fmt.Errorf("NATIVE_SCHEMA_MISMATCH: %w", err)
	}
	recipeID := stringValue(root, "recipe_id")
	if !isSHA256(recipeID) || objectID(authority.recipeDomain, root, "recipe_id") != recipeID {
		return recipeModel{}, errors.New("NATIVE_SCHEMA_MISMATCH: recipe identity")
	}
	return recipeModel{
		value: root, canonical: canonicalRaw, recipeID: recipeID,
		decisionID: authority.decisionID, commandRow: authority.commandRowID,
		generation: generation, registry: registry, plan: plan,
		rules: rules, sources: sources,
	}, nil
}

func validateAcquisitionPlan(
	plan map[string]any, expectedDecision string, generation uint64,
) ([]any, []map[string]any, error) {
	if exactKeys(plan, strings.Fields("schema decision_id generation literal_row_count literal_rows ordered_literal_rows_sha256 derivation_rule_count derivation_rules ordered_derivation_rules_sha256 limits nonclaims plan_id")) != nil ||
		stringValue(plan, "schema") != "https://tetra-lang.org/schemas/release/native-bootstrap-acquisition-plan.v1.schema.json" ||
		stringValue(plan, "decision_id") != expectedDecision {
		return nil, nil, errors.New("SOURCE_ROW_IDENTITY_MISMATCH: acquisition plan authority")
	}
	planGeneration, generationOK := uintValue(plan, "generation", generation, generation)
	literals, literalsOK := arrayValue(plan, "literal_rows")
	literalCount, literalCountOK := uintValue(plan, "literal_row_count", 1, 65535)
	if !generationOK || planGeneration != generation || !literalsOK || !literalCountOK || literalCount != uint64(len(literals)) ||
		stringValue(plan, "ordered_literal_rows_sha256") != orderedDigest("tetra.release.native-bootstrap-acquisition-plan.v1.ordered-literal-rows", literals) {
		return nil, nil, errors.New("SOURCE_ROW_IDENTITY_MISMATCH: literal plan closure")
	}
	rawRules, rulesOK := arrayValue(plan, "derivation_rules")
	ruleCount, ruleCountOK := uintValue(plan, "derivation_rule_count", 3, 3)
	expectedKinds := []string{"DEBIAN_SIGNED_DEPENDENCY_CLOSURE_V1", "LIVE_BOOTSTRAP_REACHABLE_SOURCE_CLOSURE_V1", "NORMALIZED_GIT_ARCHIVE_V1"}
	if !rulesOK || !ruleCountOK || ruleCount != 3 || len(rawRules) != 3 ||
		stringValue(plan, "ordered_derivation_rules_sha256") != orderedDigest("tetra.release.native-bootstrap-acquisition-plan.v1.ordered-derivation-rules", rawRules) {
		return nil, nil, errors.New("SOURCE_ROW_IDENTITY_MISMATCH: derivation rule closure")
	}
	rules := make([]map[string]any, 3)
	for index, raw := range rawRules {
		rule, ok := raw.(map[string]any)
		if !ok || exactKeys(rule, strings.Fields("ordinal kind root_source_id_count root_source_ids parameter_count parameters maximum_output_rows direct_consumer_count direct_consumers invalidation_descendant_count invalidation_descendants row_id")) != nil {
			return nil, nil, errors.New("SOURCE_ROW_IDENTITY_MISMATCH: derivation rule shape")
		}
		ordinal, ordinalOK := uintValue(rule, "ordinal", uint64(index), uint64(index))
		roots, rootsOK := arrayValue(rule, "root_source_ids")
		rootCount, rootCountOK := uintValue(rule, "root_source_id_count", 1, 64)
		parameters, parametersOK := arrayValue(rule, "parameters")
		parameterCount, parameterCountOK := uintValue(rule, "parameter_count", 1, 256)
		if !ordinalOK || ordinal != uint64(index) || stringValue(rule, "kind") != expectedKinds[index] ||
			!rootsOK || !rootCountOK || rootCount != uint64(len(roots)) || !validStringValues(roots) ||
			!parametersOK || !parameterCountOK || parameterCount != uint64(len(parameters)) || !validStringValues(parameters) ||
			objectID("tetra.release.source-derivation-rule.v1", rule, "row_id") != stringValue(rule, "row_id") {
			return nil, nil, errors.New("SOURCE_ROW_IDENTITY_MISMATCH: derivation rule identity")
		}
		if err := validateDerivationParameters(
			expectedKinds[index], parameters, roots, expectedDecision,
		); err != nil {
			return nil, nil, fmt.Errorf("SOURCE_ROW_IDENTITY_MISMATCH: %w", err)
		}
		rules[index] = rule
	}
	if objectID("tetra.release.native-bootstrap-acquisition-plan.v1", plan, "plan_id") != stringValue(plan, "plan_id") {
		return nil, nil, errors.New("SOURCE_ROW_IDENTITY_MISMATCH: acquisition plan identity")
	}
	return literals, rules, nil
}

func requiresDebianInReleaseRedirect(decision string) bool {
	switch decision {
	case decisionID, v61DecisionID, v60DecisionID, v59DecisionID, v58DecisionID, v57DecisionID, v56DecisionID, v55DecisionID, v54DecisionID, v53DecisionID, v52DecisionID, v51DecisionID, v50DecisionID, v49DecisionID, v48DecisionID, v47DecisionID, v46DecisionID, v45DecisionID, v44DecisionID, v43DecisionID, v42DecisionID, v41DecisionID, v40DecisionID, v39DecisionID, v38DecisionID, v37DecisionID, v36DecisionID, v35DecisionID, v34DecisionID, v33DecisionID, v32DecisionID, v31DecisionID, v30DecisionID, v29DecisionID,
		v28DecisionID, v27DecisionID, v26DecisionID, v25DecisionID,
		v24DecisionID, v23DecisionID, v22DecisionID, v21DecisionID,
		v20DecisionID, v18DecisionID:
		return true
	default:
		return false
	}
}

func requiresLiveBootstrapArchiveRoot(decision string) bool {
	return decision == decisionID || decision == v61DecisionID || decision == v60DecisionID || decision == v59DecisionID
}

func requiresDebianPackageRedirect(decision string) bool {
	return decision == decisionID || decision == v61DecisionID || decision == v60DecisionID
}

func validateDerivationParameters(
	kind string,
	rawParameters, rawRoots []any,
	expectedDecision string,
) error {
	parameters := make(map[string]string, len(rawParameters))
	for _, raw := range rawParameters {
		value, ok := raw.(string)
		if !ok {
			return errors.New("derivation parameter is not a string")
		}
		parts := strings.SplitN(value, "=", 2)
		if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
			return errors.New("derivation parameter grammar invalid")
		}
		if _, duplicate := parameters[parts[0]]; duplicate {
			return errors.New("derivation parameter duplicated")
		}
		parameters[parts[0]] = parts[1]
	}
	required := map[string][]string{
		"DEBIAN_SIGNED_DEPENDENCY_CLOSURE_V1":        {"binary_all_source_id", "binary_amd64_source_id", "sources_source_id", "snapshot_origin", "snapshot_prefix", "root_packages"},
		"LIVE_BOOTSTRAP_REACHABLE_SOURCE_CLOSURE_V1": {"repository_source_id", "manifest_path", "steps_root", "cut_step", "mirror_origin", "mirror_policy"},
		"NORMALIZED_GIT_ARCHIVE_V1":                  {"repository_source_id", "tag_ref", "tag_object", "tag_target", "commit", "commit_time_unix", "tree", "prefix", "output_source_id", "output_sha256", "project", "version"},
	}[kind]
	if kind == "LIVE_BOOTSTRAP_REACHABLE_SOURCE_CLOSURE_V1" && requiresLiveBootstrapArchiveRoot(expectedDecision) {
		required = append(required, "archive_root")
	}
	if kind == "DEBIAN_SIGNED_DEPENDENCY_CLOSURE_V1" &&
		requiresDebianInReleaseRedirect(expectedDecision) {
		required = append(required, "inrelease_redirect_status", "inrelease_terminal_path")
	}
	if kind == "DEBIAN_SIGNED_DEPENDENCY_CLOSURE_V1" &&
		requiresDebianPackageRedirect(expectedDecision) {
		required = append(required, "package_redirect_policy")
	}
	if len(parameters) != len(required) {
		return errors.New("unknown or omitted derivation parameter")
	}
	for _, key := range required {
		if parameters[key] == "" {
			return fmt.Errorf("derivation parameter absent: %s", key)
		}
	}
	roots := map[string]bool{}
	for _, raw := range rawRoots {
		root, _ := raw.(string)
		roots[root] = true
	}
	for _, key := range []string{"binary_all_source_id", "binary_amd64_source_id", "sources_source_id", "repository_source_id"} {
		if value := parameters[key]; value != "" && !roots[value] {
			return fmt.Errorf("derivation source is not a declared root: %s", value)
		}
	}
	if kind == "DEBIAN_SIGNED_DEPENDENCY_CLOSURE_V1" {
		if parameters["snapshot_origin"] != "https://snapshot.debian.org" || !strings.HasPrefix(parameters["snapshot_prefix"], "/archive/debian/") {
			return errors.New("Debian snapshot authority mismatch")
		}
		inReleaseTerminal := "/file/736a99b8b096598d48c438eb356bd074fecfbf23/" +
			"InRelease"
		if requiresDebianInReleaseRedirect(expectedDecision) &&
			(parameters["inrelease_redirect_status"] != "302" ||
				parameters["inrelease_terminal_path"] != inReleaseTerminal) {
			return errors.New("Debian InRelease redirect authority mismatch")
		}
		if requiresDebianPackageRedirect(expectedDecision) &&
			parameters["package_redirect_policy"] != "EXACT_SNAPSHOT_FILE_SHA1_BASENAME_V1" {
			return errors.New("Debian package redirect authority mismatch")
		}
	}
	if kind == "LIVE_BOOTSTRAP_REACHABLE_SOURCE_CLOSURE_V1" &&
		(parameters["mirror_policy"] != "EXACT_HTTPS_CONTENT_MIRROR_V1" || parameters["mirror_origin"] != "https://live-bootstrap.stikonas.eu") {
		return errors.New("live-bootstrap mirror authority mismatch")
	}
	if kind == "LIVE_BOOTSTRAP_REACHABLE_SOURCE_CLOSURE_V1" && requiresLiveBootstrapArchiveRoot(expectedDecision) &&
		parameters["archive_root"] != liveBootstrapArchiveRoot {
		return errors.New("live-bootstrap archive root authority mismatch")
	}
	if kind == "NORMALIZED_GIT_ARCHIVE_V1" {
		commitTime, err := strconv.ParseInt(parameters["commit_time_unix"], 10, 64)
		if err != nil || commitTime <= 0 || !strings.HasPrefix(parameters["tag_ref"], "refs/tags/") ||
			!isHexWidth(parameters["tag_object"], 40) || !isHexWidth(parameters["tag_target"], 40) ||
			!isHexWidth(parameters["commit"], 40) || !isHexWidth(parameters["tree"], 40) ||
			!isSHA256(parameters["output_sha256"]) || !strings.HasSuffix(parameters["prefix"], "/") {
			return errors.New("normalized Git identity mismatch")
		}
	}
	return nil
}

func validateTerminalRustSource(sources []sourceModel) error {
	var terminal *sourceModel
	for index := range sources {
		if sources[index].sourceID != "SL-RUST-1_97_1" {
			continue
		}
		if terminal != nil {
			return errors.New("multiple terminal Rust rows")
		}
		terminal = &sources[index]
	}
	if terminal == nil {
		return errors.New("terminal Rust row absent")
	}
	row := terminal.value
	selectedSize, selectedSizeOK := uintValue(row, "selected_row_size", 242787896, 242787896)
	redirects, redirectsOK := arrayValue(row, "redirects")
	consumers, consumersOK := arrayValue(row, "direct_consumers")
	descendants, descendantsOK := arrayValue(row, "invalidation_descendants")
	descendantCount, descendantCountOK := uintValue(row, "invalidation_descendant_count", 0, 4294967295)
	if terminal.expectedBytes != 242787896 || terminal.expectedSHA256 != "0ed06fdaffd4722a7702e0b4eebfafc897ab8f513e8e1b247cdd7e5c6df6ded2" ||
		stringValue(row, "kind") != "ARCHIVE" || stringValue(row, "project") != "rust" ||
		stringValue(row, "version") != "1.97.1" || stringValue(row, "filename") != "rustc-1.97.1-src.tar.xz" ||
		terminal.origin != "https://static.rust-lang.org" || terminal.path != "/dist/2026-07-16/rustc-1.97.1-src.tar.xz" ||
		terminal.terminalHost != "static.rust-lang.org" || terminal.terminalPath != "/dist/2026-07-16/rustc-1.97.1-src.tar.xz" ||
		!redirectsOK || len(redirects) != 0 || stringValue(row, "authentication_mode") != "OPENPGP_SIGNED_CHANNEL_MANIFEST_PLUS_SOURCE_SHA256_V1" ||
		stringValue(row, "index_origin") != "https://static.rust-lang.org" || stringValue(row, "index_path") != "/dist/channel-rust-1.97.1.toml" ||
		!selectedSizeOK || selectedSize != 242787896 || stringValue(row, "selected_row_sha256") != terminal.expectedSHA256 ||
		stringValue(row, "vcs_repository") != "https://github.com/rust-lang/rust" || stringValue(row, "vcs_ref") != "refs/tags/1.97.1" ||
		stringValue(row, "tag_object") != "bd3cd8fdf9945e13d317642df03363bfa1b4c30e" ||
		stringValue(row, "peeled_commit") != "8bab26f4f68e0e26f0bb7960be334d5b520ea452" ||
		stringValue(row, "tree") != "80301eeea621f74e1f9eedb2aea738a3c9ffa590" ||
		!consumersOK || len(consumers) != 2 || consumers[0] != "V1-000B" || consumers[1] != "V1-000" ||
		!descendantsOK || !descendantCountOK || descendantCount != uint64(len(descendants)) {
		return errors.New("frozen terminal Rust source row mismatch")
	}
	expectedIDs := []string{"AUTH-RUST-1971-MANIFEST", "AUTH-RUST-1971-SIGNATURE", "AUTH-RUST-RELEASE-KEY", "SL-RUST-1_97_1", "AUTH-RUST-1971-SIDECAR"}
	expectedKinds := []string{"MANIFEST", "SIGNATURE", "KEY", "SOURCE_ARCHIVE", "SIDECAR"}
	expectedPaths := []string{"/dist/channel-rust-1.97.1.toml", "/dist/channel-rust-1.97.1.toml.asc", "/rust-key.gpg.ascii", "/dist/2026-07-16/rustc-1.97.1-src.tar.xz", "/dist/2026-07-16/rustc-1.97.1-src.tar.xz.sha256"}
	expectedBytes := []uint64{845916, 801, 5326, 242787896, 90}
	expectedDigests := []string{
		"03569b1886ceb5c05276b50c8431ab111de944cd6140fe1fa7d821dd8e0f29cf",
		"14553bf89b963f1d1f0a92413b91510ed43f8d50c68fe665763747d815022017",
		"e54b09a439647e006b4831eec9785cbaaf3e07ab371c3a6ee6a68e1bdb9fbc6b",
		terminal.expectedSHA256,
		"42bbd1473d90ff4c54f831ece8e0dae15b7d83c0a5f918a3e274fc780040b503",
	}
	if len(terminal.authenticationObjects) != len(expectedIDs) {
		return errors.New("terminal Rust authentication closure mismatch")
	}
	for index, object := range terminal.authenticationObjects {
		objectBytes, objectBytesOK := uintValue(object, "bytes", expectedBytes[index], expectedBytes[index])
		if !objectBytesOK || objectBytes != expectedBytes[index] || stringValue(object, "object_id") != expectedIDs[index] ||
			stringValue(object, "kind") != expectedKinds[index] || stringValue(object, "origin") != "https://static.rust-lang.org" ||
			stringValue(object, "path") != expectedPaths[index] || stringValue(object, "sha256") != expectedDigests[index] ||
			stringValue(object, "authority_role") != "RUST_RELEASE_AUTHORITY" ||
			stringValue(object, "signer_fingerprint") != "108F66205EAEB0AAA8DD5E1C85AB96E6FA1BE5FE" ||
			stringValue(object, "verification_profile") != "OPENPGP_V1" {
			return fmt.Errorf("terminal Rust authentication object %d mismatch", index)
		}
	}
	return nil
}

func validateRecipeStaticClosure(
	root map[string]any, authority recipeAuthority,
	sources []sourceModel, rules []map[string]any,
) error {
	for _, key := range []string{"phase_c", "phase_p", "go_chain"} {
		values, ok := arrayValue(root, key)
		if !ok || len(values) > 65535 || !validStringValues(values) {
			return fmt.Errorf("%s invalid", key)
		}
	}
	if !validBoundedString(stringValue(root, "deterministic_environment"), 1, 4096) ||
		!validBoundedString(stringValue(root, "rust_chain"), 1, 4096) {
		return errors.New("recipe scalar closure invalid")
	}
	limits, limitsOK := mapValue(root, "limits")
	nonclaims, nonclaimsOK := mapValue(root, "nonclaims")
	patchSet, patchSetOK := mapValue(root, "patch_set")
	if !limitsOK || validateLimitProfile(limits) != nil || !nonclaimsOK || validateNonclaimSet(nonclaims) != nil || !patchSetOK {
		return errors.New("recipe policy object invalid")
	}
	if err := validatePatchSet(patchSet); err != nil {
		return err
	}
	if authority.executableTopology {
		var executableErr error
		switch authority.decisionID {
		case decisionID:
			executableErr = contract.ValidateExecutableRecipeV48(root, projectedSourceLock(sources, rules))
		case v61DecisionID:
			executableErr = contract.ValidateExecutableRecipeV47(root, projectedSourceLock(sources, rules))
		case v60DecisionID:
			executableErr = contract.ValidateExecutableRecipeV46(root, projectedSourceLock(sources, rules))
		case v59DecisionID:
			executableErr = contract.ValidateExecutableRecipeV45(root, projectedSourceLock(sources, rules))
		case v58DecisionID:
			executableErr = contract.ValidateExecutableRecipeV44(root, projectedSourceLock(sources, rules))
		case v57DecisionID:
			executableErr = contract.ValidateExecutableRecipeV43(root, projectedSourceLock(sources, rules))
		case v56DecisionID:
			executableErr = contract.ValidateExecutableRecipeV42(root, projectedSourceLock(sources, rules))
		case v55DecisionID:
			executableErr = contract.ValidateExecutableRecipeV41(root, projectedSourceLock(sources, rules))
		case v54DecisionID:
			executableErr = contract.ValidateExecutableRecipeV40(root, projectedSourceLock(sources, rules))
		case v53DecisionID:
			executableErr = contract.ValidateExecutableRecipeV39(root, projectedSourceLock(sources, rules))
		case v52DecisionID:
			executableErr = contract.ValidateExecutableRecipeV38(root, projectedSourceLock(sources, rules))
		case v51DecisionID:
			executableErr = contract.ValidateExecutableRecipeV37(root, projectedSourceLock(sources, rules))
		case v50DecisionID:
			executableErr = contract.ValidateExecutableRecipeV36(root, projectedSourceLock(sources, rules))
		case v49DecisionID:
			executableErr = contract.ValidateExecutableRecipeV35(root, projectedSourceLock(sources, rules))
		case v48DecisionID:
			executableErr = contract.ValidateExecutableRecipeV34(root, projectedSourceLock(sources, rules))
		case v47DecisionID:
			executableErr = contract.ValidateExecutableRecipeV33(root, projectedSourceLock(sources, rules))
		case v46DecisionID:
			executableErr = contract.ValidateExecutableRecipeV32(root, projectedSourceLock(sources, rules))
		case v45DecisionID:
			executableErr = contract.ValidateExecutableRecipeV31(root, projectedSourceLock(sources, rules))
		case v44DecisionID:
			executableErr = contract.ValidateExecutableRecipeV30(root, projectedSourceLock(sources, rules))
		case v43DecisionID:
			executableErr = contract.ValidateExecutableRecipeV29(root, projectedSourceLock(sources, rules))
		case v42DecisionID:
			executableErr = contract.ValidateExecutableRecipeV28(root, projectedSourceLock(sources, rules))
		case v41DecisionID:
			executableErr = contract.ValidateExecutableRecipeV27(root, projectedSourceLock(sources, rules))
		case v40DecisionID:
			executableErr = contract.ValidateExecutableRecipeV26(root, projectedSourceLock(sources, rules))
		case v39DecisionID:
			executableErr = contract.ValidateExecutableRecipeV25(root, projectedSourceLock(sources, rules))
		case v38DecisionID:
			executableErr = contract.ValidateExecutableRecipeV24(root, projectedSourceLock(sources, rules))
		case v37DecisionID:
			executableErr = contract.ValidateExecutableRecipeV23(root, projectedSourceLock(sources, rules))
		case v36DecisionID:
			executableErr = contract.ValidateExecutableRecipeV22(root, projectedSourceLock(sources, rules))
		case v35DecisionID:
			executableErr = contract.ValidateExecutableRecipeV21(root, projectedSourceLock(sources, rules))
		case v34DecisionID:
			executableErr = contract.ValidateExecutableRecipeV20(root, projectedSourceLock(sources, rules))
		case v33DecisionID:
			executableErr = contract.ValidateExecutableRecipeV19(root, projectedSourceLock(sources, rules))
		case v32DecisionID:
			executableErr = contract.ValidateExecutableRecipeV18(root, projectedSourceLock(sources, rules))
		case v31DecisionID:
			executableErr = contract.ValidateExecutableRecipeV17(root, projectedSourceLock(sources, rules))
		case v30DecisionID:
			executableErr = contract.ValidateExecutableRecipeV16(root, projectedSourceLock(sources, rules))
		case v29DecisionID:
			executableErr = contract.ValidateExecutableRecipeV15(root, projectedSourceLock(sources, rules))
		case v28DecisionID:
			executableErr = contract.ValidateExecutableRecipeV14(root, projectedSourceLock(sources, rules))
		case v27DecisionID:
			executableErr = contract.ValidateExecutableRecipeV13(root, projectedSourceLock(sources, rules))
		case v26DecisionID:
			executableErr = contract.ValidateExecutableRecipeV12(root, projectedSourceLock(sources, rules))
		case v25DecisionID:
			executableErr = contract.ValidateExecutableRecipeV11(root, projectedSourceLock(sources, rules))
		case v24DecisionID:
			executableErr = contract.ValidateExecutableRecipeV10(root, projectedSourceLock(sources, rules))
		case v23DecisionID:
			executableErr = contract.ValidateExecutableRecipeV9(root, projectedSourceLock(sources, rules))
		case v22DecisionID:
			executableErr = contract.ValidateExecutableRecipeV8(root, projectedSourceLock(sources, rules))
		case v21DecisionID:
			executableErr = contract.ValidateExecutableRecipeV7(root, projectedSourceLock(sources, rules))
		case v20DecisionID:
			executableErr = contract.ValidateExecutableRecipeV6(root, projectedSourceLock(sources, rules))
		case v18DecisionID:
			executableErr = contract.ValidateExecutableRecipeV5(root, projectedSourceLock(sources, rules))
		default:
			executableErr = contract.ValidateExecutableRecipeV4(root, projectedSourceLock(sources, rules))
		}
		if executableErr != nil {
			return fmt.Errorf("executable recipe closure: %w", executableErr)
		}
	} else {
		commandRows, _ := arrayValue(root, "command_rows")
		for index, raw := range commandRows {
			row, ok := raw.(map[string]any)
			if !ok || validateRecipeCommandRow(row, index) != nil {
				return errors.New("recipe command row invalid")
			}
		}
		testRows, _ := arrayValue(root, "test_rows")
		for index, raw := range testRows {
			row, ok := raw.(map[string]any)
			if !ok || validateRecipeTestRow(row, index) != nil {
				return errors.New("recipe test row invalid")
			}
		}
	}
	laneRows, _ := arrayValue(root, "lane_rows")
	for index, raw := range laneRows {
		row, ok := raw.(map[string]any)
		if !ok || validateRecipeLaneRow(row, index) != nil {
			return errors.New("recipe lane row invalid")
		}
	}
	return nil
}

func projectedSourceLock(
	sources []sourceModel, rules []map[string]any,
) map[string]any {
	rows := make([]any, 0, len(sources)+len(rules))
	seen := make(map[string]struct{}, len(sources)+len(rules))
	for _, source := range sources {
		rows = append(rows, map[string]any{
			"source_id": source.sourceID,
			"sha256":    source.expectedSHA256,
		})
		seen[source.sourceID] = struct{}{}
	}
	for _, rule := range rules {
		parameters, _ := arrayValue(rule, "parameters")
		values := make(map[string]string, len(parameters))
		for _, raw := range parameters {
			value, _ := raw.(string)
			parts := strings.SplitN(value, "=", 2)
			if len(parts) == 2 {
				values[parts[0]] = parts[1]
			}
		}
		sourceID, digest := values["output_source_id"], values["output_sha256"]
		if sourceID == "" || digest == "" {
			continue
		}
		if _, duplicate := seen[sourceID]; duplicate {
			continue
		}
		rows = append(rows, map[string]any{
			"source_id": sourceID,
			"sha256":    digest,
		})
		seen[sourceID] = struct{}{}
	}
	return map[string]any{"rows": rows}
}

func validateRecipeCommandRow(value map[string]any, index int) error {
	if exactKeys(value, strings.Fields("ordinal stage executable command_source_row argv environment fd_map read_count reads write_count writes instruction_cap wall_seconds rss_bytes pids_max output_bytes failure_class row_id")) != nil {
		return errors.New("command row shape")
	}
	ordinal, ordinalOK := uintValue(value, "ordinal", uint64(index), uint64(index))
	executable, executableOK := mapValue(value, "executable")
	argv, argvOK := arrayValue(value, "argv")
	environment, environmentOK := arrayValue(value, "environment")
	fdMap, fdMapOK := arrayValue(value, "fd_map")
	reads, readsOK := arrayValue(value, "reads")
	writes, writesOK := arrayValue(value, "writes")
	readCount, readCountOK := uintValue(value, "read_count", 0, 4294967295)
	writeCount, writeCountOK := uintValue(value, "write_count", 0, 4294967295)
	if !ordinalOK || ordinal != uint64(index) || !validEnumToken(stringValue(value, "stage")) ||
		!executableOK || validateArtifactBinding(executable) != nil ||
		!validBoundedString(stringValue(value, "command_source_row"), 1, 4096) ||
		!argvOK || len(argv) > 65535 || !validStringValues(argv) ||
		!environmentOK || len(environment) > 65535 || validateEnvironmentRows(environment) != nil ||
		!fdMapOK || len(fdMap) > 65535 || validateFDMapRows(fdMap) != nil ||
		!readsOK || !writesOK || !readCountOK || readCount != uint64(len(reads)) || !writeCountOK || writeCount != uint64(len(writes)) ||
		!validStringValues(reads) || !validStringValues(writes) || !validEnumToken(stringValue(value, "failure_class")) {
		return errors.New("command row closure")
	}
	for _, key := range []string{"instruction_cap", "wall_seconds", "rss_bytes", "pids_max", "output_bytes"} {
		if _, ok := uintValue(value, key, 0, 9007199254740991); !ok {
			return errors.New("command resource scalar")
		}
	}
	return validateRowIdentity(value, "tetra.release.native-recipe-command-row.v2")
}

func validateRecipeTestRow(value map[string]any, index int) error {
	if exactKeys(value, strings.Fields("ordinal test_id owner command_row_id input_count inputs expected_exit expected_output_count expected_outputs failure_class row_id")) != nil {
		return errors.New("test row shape")
	}
	ordinal, ordinalOK := uintValue(value, "ordinal", uint64(index), uint64(index))
	inputs, inputsOK := arrayValue(value, "inputs")
	outputs, outputsOK := arrayValue(value, "expected_outputs")
	inputCount, inputCountOK := uintValue(value, "input_count", 0, 4294967295)
	outputCount, outputCountOK := uintValue(value, "expected_output_count", 0, 4294967295)
	_, exitOK := uintValue(value, "expected_exit", 0, 255)
	if !ordinalOK || ordinal != uint64(index) || !validIdentifier(stringValue(value, "test_id")) ||
		!validEnumToken(stringValue(value, "owner")) || !isSHA256(stringValue(value, "command_row_id")) ||
		!inputsOK || !outputsOK || !inputCountOK || inputCount != uint64(len(inputs)) ||
		!outputCountOK || outputCount != uint64(len(outputs)) || !validStringValues(inputs) || !validStringValues(outputs) ||
		!exitOK || !validEnumToken(stringValue(value, "failure_class")) {
		return errors.New("test row closure")
	}
	return validateRowIdentity(value, "tetra.release.native-recipe-test-row.v2")
}

func validateRecipeLaneRow(value map[string]any, index int) error {
	if exactKeys(value, strings.Fields("ordinal lane_kind source_member_count source_members output_contract direct_consumer_count direct_consumers row_id")) != nil {
		return errors.New("lane row shape")
	}
	ordinal, ordinalOK := uintValue(value, "ordinal", uint64(index), uint64(index))
	members, membersOK := arrayValue(value, "source_members")
	consumers, consumersOK := arrayValue(value, "direct_consumers")
	memberCount, memberCountOK := uintValue(value, "source_member_count", 0, 4294967295)
	consumerCount, consumerCountOK := uintValue(value, "direct_consumer_count", 0, 4294967295)
	if !ordinalOK || ordinal != uint64(index) || !validEnumToken(stringValue(value, "lane_kind")) ||
		!membersOK || !consumersOK || !memberCountOK || memberCount != uint64(len(members)) ||
		!consumerCountOK || consumerCount != uint64(len(consumers)) || !validStringValues(members) || !validStringValues(consumers) ||
		!validBoundedString(stringValue(value, "output_contract"), 1, 4096) {
		return errors.New("lane row closure")
	}
	return validateRowIdentity(value, "tetra.release.native-recipe-lane-row.v2")
}

func validateArtifactBinding(value map[string]any) error {
	if exactKeys(value, strings.Fields("kind path bytes sha256 producer producer_sha256 input_set_id rust_signature binding_id")) != nil ||
		!validEnumToken(stringValue(value, "kind")) || !validRelativePath(stringValue(value, "path")) ||
		!isSHA256(stringValue(value, "sha256")) || !validBoundedString(stringValue(value, "producer"), 1, 4096) ||
		!isSHA256(stringValue(value, "producer_sha256")) || !isSHA256(stringValue(value, "input_set_id")) {
		return errors.New("artifact binding shape")
	}
	if _, ok := uintValue(value, "bytes", 0, 9007199254740991); !ok {
		return errors.New("artifact binding bytes")
	}
	signature, ok := mapValue(value, "rust_signature")
	if !ok || validateAuthenticationObject(signature, -1) != nil {
		return errors.New("artifact signature")
	}
	id := stringValue(value, "binding_id")
	if !isSHA256(id) || objectID("tetra.release.artifact-binding.v1", value, "binding_id") != id {
		return errors.New("artifact binding identity")
	}
	return nil
}

func validateAuthenticationObject(value map[string]any, expectedOrdinal int) error {
	if exactKeys(value, strings.Fields("ordinal object_id kind origin path bytes sha256 authority_role signer_fingerprint verification_profile row_id")) != nil {
		return errors.New("authentication object shape")
	}
	minimum, maximum := uint64(0), uint64(4294967295)
	if expectedOrdinal >= 0 {
		minimum, maximum = uint64(expectedOrdinal), uint64(expectedOrdinal)
	}
	ordinal, ordinalOK := uintValue(value, "ordinal", minimum, maximum)
	_, bytesOK := uintValue(value, "bytes", 0, 9007199254740991)
	if !ordinalOK || (expectedOrdinal >= 0 && ordinal != uint64(expectedOrdinal)) || !bytesOK ||
		!validBoundedString(stringValue(value, "object_id"), 1, 4096) || !validEnumToken(stringValue(value, "kind")) ||
		!validHTTPSOrigin(stringValue(value, "origin")) || !validURLPath(stringValue(value, "path")) ||
		!isSHA256(stringValue(value, "sha256")) || !validEnumToken(stringValue(value, "authority_role")) ||
		!validBoundedString(stringValue(value, "signer_fingerprint"), 0, 4096) || !validEnumToken(stringValue(value, "verification_profile")) {
		return errors.New("authentication object closure")
	}
	return validateRowIdentity(value, "tetra.release.authentication-object.v1")
}

func validateEnvironmentRows(values []any) error {
	for index, raw := range values {
		value, ok := raw.(map[string]any)
		if !ok || exactKeys(value, strings.Fields("ordinal name value row_id")) != nil {
			return errors.New("environment row shape")
		}
		ordinal, ordinalOK := uintValue(value, "ordinal", uint64(index), uint64(index))
		if !ordinalOK || ordinal != uint64(index) || !validBoundedString(stringValue(value, "name"), 1, 4096) ||
			!validBoundedString(stringValue(value, "value"), 1, 4096) || validateRowIdentity(value, "tetra.release.environment-row.v1") != nil {
			return errors.New("environment row identity")
		}
	}
	return nil
}

func validateFDMapRows(values []any) error {
	for _, raw := range values {
		value, ok := raw.(map[string]any)
		if !ok || exactKeys(value, strings.Fields("fd direction object_kind object_id required_seals access_mode row_id")) != nil {
			return errors.New("fd-map row shape")
		}
		seals, sealsOK := arrayValue(value, "required_seals")
		if _, fdOK := uintValue(value, "fd", 0, 65535); !fdOK || !validEnumToken(stringValue(value, "direction")) ||
			!validEnumToken(stringValue(value, "object_kind")) || !isSHA256(stringValue(value, "object_id")) ||
			!sealsOK || !validStringValues(seals) || !validEnumToken(stringValue(value, "access_mode")) ||
			validateRowIdentity(value, "tetra.release.fd-map-row.v1") != nil {
			return errors.New("fd-map row identity")
		}
	}
	return nil
}

func validateRowIdentity(value map[string]any, domain string) error {
	id := stringValue(value, "row_id")
	if !isSHA256(id) || objectID(domain, value, "row_id") != id {
		return errors.New("row identity mismatch")
	}
	return nil
}

func validatePatchSet(value map[string]any) error {
	if exactKeys(value, strings.Fields("schema decision_id patch_count patches ordered_rows_sha256 limits nonclaims patch_set_id")) != nil ||
		stringValue(value, "schema") != "https://tetra-lang.org/schemas/release/native-patch-set.v1.schema.json" ||
		stringValue(value, "decision_id") != "TD-010F-A8-PRODUCT-CAPSULE-V3" {
		return errors.New("patch set authority invalid")
	}
	patches, patchesOK := arrayValue(value, "patches")
	count, countOK := uintValue(value, "patch_count", 3, 3)
	if !patchesOK || !countOK || count != uint64(len(patches)) || len(patches) != 3 {
		return errors.New("patch set cardinality invalid")
	}
	expectedPaths := []string{
		"tools/native-bootstrap/patches/rust/0001-hermetic-vendor-only.patch",
		"tools/native-bootstrap/patches/rust/0002-reproducible-bootstrap-paths.patch",
		"tools/native-bootstrap/patches/rust/0003-causal-stage0-only.patch",
	}
	expectedContracts := []string{
		"reject every dist, Cargo, Git, LLVM, and network acquisition and accept only the sealed vendored closure",
		"remap every source and build path, sort object and archive generation, and remove wall clock, hostname, random, locale, and host-path influence",
		"remove binary-stage0 acquisition and accept only sealed compiler and Cargo fds from the immediately preceding source-built stage",
	}
	for index, rawPatch := range patches {
		patch, ok := rawPatch.(map[string]any)
		if !ok || exactKeys(patch, strings.Fields("ordinal path target_stage bytes sha256 semantic_contract positive_test_count positive_tests negative_test_count negative_tests row_id")) != nil {
			return errors.New("patch row shape invalid")
		}
		ordinal, ordinalOK := uintValue(patch, "ordinal", uint64(index), uint64(index))
		bytesValue, bytesOK := uintValue(patch, "bytes", 1, 9007199254740991)
		positive, positiveOK := arrayValue(patch, "positive_tests")
		negative, negativeOK := arrayValue(patch, "negative_tests")
		positiveCount, positiveCountOK := uintValue(patch, "positive_test_count", 1, 4294967295)
		negativeCount, negativeCountOK := uintValue(patch, "negative_test_count", 1, 4294967295)
		rowID := stringValue(patch, "row_id")
		if !ordinalOK || ordinal != uint64(index) || !bytesOK || bytesValue == 0 || !isSHA256(stringValue(patch, "sha256")) ||
			stringValue(patch, "path") != expectedPaths[index] || stringValue(patch, "semantic_contract") != expectedContracts[index] ||
			!validEnumToken(stringValue(patch, "target_stage")) || !positiveOK || !negativeOK ||
			!positiveCountOK || positiveCount != uint64(len(positive)) || !negativeCountOK || negativeCount != uint64(len(negative)) ||
			!validStringValues(positive) || !validStringValues(negative) || !isSHA256(rowID) ||
			objectID("tetra.release.native-patch-row.v1", patch, "row_id") != rowID {
			return errors.New("patch row identity invalid")
		}
	}
	limits, limitsOK := mapValue(value, "limits")
	nonclaims, nonclaimsOK := mapValue(value, "nonclaims")
	patchSetID := stringValue(value, "patch_set_id")
	if stringValue(value, "ordered_rows_sha256") != orderedDigest("tetra.release.native-patch-set.v1.ordered-rows", patches) ||
		!limitsOK || validateLimitProfile(limits) != nil || !nonclaimsOK || validateNonclaimSet(nonclaims) != nil ||
		!isSHA256(patchSetID) || objectID("tetra.release.native-patch-set.v1", value, "patch_set_id") != patchSetID {
		return errors.New("patch set identity invalid")
	}
	return nil
}

func validateLimitProfile(value map[string]any) error {
	if exactKeys(value, strings.Fields("schema profile_kind cpu_max wall_seconds rss_bytes fd_max pids_max output_bytes log_bytes instruction_cap jobs swap_bytes limits_id")) != nil ||
		stringValue(value, "schema") != "https://tetra-lang.org/schemas/release/limit-profile.v1.schema.json" ||
		!validEnumToken(stringValue(value, "profile_kind")) {
		return errors.New("limit profile shape invalid")
	}
	for _, key := range []string{"cpu_max", "wall_seconds", "rss_bytes", "fd_max", "pids_max", "output_bytes", "log_bytes", "instruction_cap", "jobs", "swap_bytes"} {
		if _, ok := uintValue(value, key, 0, 9007199254740991); !ok {
			return errors.New("limit profile scalar invalid")
		}
	}
	id := stringValue(value, "limits_id")
	if !isSHA256(id) || objectID("tetra.release.limit-profile.v1", value, "limits_id") != id {
		return errors.New("limit profile identity invalid")
	}
	return nil
}

func validateNonclaimSet(value map[string]any) error {
	if exactKeys(value, strings.Fields("schema claim_count claims ordered_claims_sha256 nonclaim_set_id")) != nil ||
		stringValue(value, "schema") != "https://tetra-lang.org/schemas/release/nonclaim-set.v1.schema.json" {
		return errors.New("nonclaim set shape invalid")
	}
	claims, claimsOK := arrayValue(value, "claims")
	count, countOK := uintValue(value, "claim_count", 0, 4294967295)
	id := stringValue(value, "nonclaim_set_id")
	if !claimsOK || len(claims) > 65535 || !countOK || count != uint64(len(claims)) || !validStringValues(claims) ||
		stringValue(value, "ordered_claims_sha256") != orderedDigest("tetra.release.nonclaim-set.v1.ordered-rows", claims) ||
		!isSHA256(id) || objectID("tetra.release.nonclaim-set.v1", value, "nonclaim_set_id") != id {
		return errors.New("nonclaim set identity invalid")
	}
	return nil
}

func validStringValues(values []any) bool {
	for _, value := range values {
		text, ok := value.(string)
		if !ok || !validBoundedString(text, 1, 4096) {
			return false
		}
	}
	return true
}

func validBoundedString(value string, minimum, maximum int) bool {
	return len(value) >= minimum && len(value) <= maximum
}

func validEnumToken(value string) bool {
	if len(value) == 0 || len(value) > 96 || value[0] < 'A' || value[0] > 'Z' {
		return false
	}
	for _, character := range []byte(value[1:]) {
		if (character < 'A' || character > 'Z') && (character < '0' || character > '9') && character != '_' {
			return false
		}
	}
	return true
}

func validIdentifier(value string) bool {
	if len(value) == 0 || len(value) > 96 || !isASCIIAlphanumeric(value[0]) {
		return false
	}
	for _, character := range []byte(value[1:]) {
		if !isASCIIAlphanumeric(character) && character != '_' && character != '.' && character != '-' {
			return false
		}
	}
	return true
}

func isASCIIAlphanumeric(value byte) bool {
	return value >= 'a' && value <= 'z' || value >= 'A' && value <= 'Z' || value >= '0' && value <= '9'
}

func validRelativePath(value string) bool {
	if !validBoundedString(value, 1, 4096) || strings.ContainsRune(value, 0) || path.IsAbs(value) || path.Clean(value) != value || value == "." {
		return false
	}
	for _, component := range strings.Split(value, "/") {
		if component == "" || component == "." || component == ".." {
			return false
		}
	}
	return true
}

func parseSource(row map[string]any, index int) (sourceModel, error) {
	keys := strings.Fields("ordinal source_id kind project version filename initial_origin initial_path redirect_count redirects terminal_host terminal_path expected_size sha256 authentication_mode authentication_object_count authentication_objects index_origin index_path selected_row_size selected_row_sha256 vcs_repository vcs_ref tag_object peeled_commit tree verification_level direct_consumer_count direct_consumers invalidation_descendant_count invalidation_descendants row_id")
	if err := exactKeys(row, keys); err != nil {
		return sourceModel{}, fmt.Errorf("SOURCE_ROW_IDENTITY_MISMATCH: %w", err)
	}
	ordinal, ok := uintValue(row, "ordinal", uint64(index), uint64(index))
	if !ok || ordinal != uint64(index) {
		return sourceModel{}, errors.New("SOURCE_ROW_IDENTITY_MISMATCH: ordinal")
	}
	rowID := stringValue(row, "row_id")
	if !isSHA256(rowID) || objectID("tetra.release.native-bootstrap-source-row.v2", row, "row_id") != rowID {
		return sourceModel{}, errors.New("SOURCE_ROW_IDENTITY_MISMATCH: row ID")
	}
	sourceID := stringValue(row, "source_id")
	origin, initialPath := stringValue(row, "initial_origin"), stringValue(row, "initial_path")
	terminalHost, terminalPath := stringValue(row, "terminal_host"), stringValue(row, "terminal_path")
	parsedOrigin, err := url.Parse(origin)
	if !validIdentifier(sourceID) || !validEnumToken(stringValue(row, "kind")) ||
		!validBoundedString(stringValue(row, "project"), 1, 4096) || !validBoundedString(stringValue(row, "version"), 1, 4096) ||
		!validBoundedString(stringValue(row, "filename"), 1, 4096) || !validEnumToken(stringValue(row, "authentication_mode")) ||
		err != nil || parsedOrigin.Scheme != "https" || parsedOrigin.Host == "" ||
		parsedOrigin.User != nil || parsedOrigin.Path != "" || parsedOrigin.RawQuery != "" || parsedOrigin.Fragment != "" ||
		!validURLPath(initialPath) || canonicalDNSName(terminalHost) != terminalHost || !validURLPath(terminalPath) {
		return sourceModel{}, errors.New("SOURCE_ROW_IDENTITY_MISMATCH: source locator")
	}
	redirects, redirectsOK := arrayValue(row, "redirects")
	redirectCount, redirectCountOK := uintValue(row, "redirect_count", 0, 3)
	if !redirectsOK || !redirectCountOK || redirectCount != uint64(len(redirects)) {
		return sourceModel{}, errors.New("SOURCE_ROW_IDENTITY_MISMATCH: redirect closure")
	}
	for redirectIndex, rawRedirect := range redirects {
		redirect, ok := rawRedirect.(map[string]any)
		if !ok || exactKeys(redirect, strings.Fields("ordinal status source_host destination_host destination_path row_id")) != nil {
			return sourceModel{}, errors.New("SOURCE_ROW_IDENTITY_MISMATCH: redirect shape")
		}
		ordinal, ordinalOK := uintValue(redirect, "ordinal", uint64(redirectIndex), uint64(redirectIndex))
		status, statusOK := uintValue(redirect, "status", 301, 308)
		validStatus := status == 301 || status == 302 || status == 303 || status == 307 || status == 308
		if !ordinalOK || ordinal != uint64(redirectIndex) || !statusOK || !validStatus ||
			stringValue(redirect, "source_host") == "" || stringValue(redirect, "destination_host") == "" ||
			!validURLPath(stringValue(redirect, "destination_path")) ||
			objectID("tetra.release.source-redirect-row.v1", redirect, "row_id") != stringValue(redirect, "row_id") {
			return sourceModel{}, errors.New("SOURCE_ROW_IDENTITY_MISMATCH: redirect identity")
		}
	}
	expectedBytes, bytesOK := uintValue(row, "expected_size", 1, 9007199254740991)
	expectedSHA := stringValue(row, "sha256")
	if !bytesOK || !isSHA256(expectedSHA) || stringValue(row, "verification_level") != "AUDIT_BYTES_VERIFIED" {
		return sourceModel{}, errors.New("SOURCE_ROW_IDENTITY_MISMATCH: content identity")
	}
	selectedSizeNull, selectedDigestNull := row["selected_row_size"] == nil, row["selected_row_sha256"] == nil
	if selectedSizeNull != selectedDigestNull {
		return sourceModel{}, errors.New("SOURCE_ROW_IDENTITY_MISMATCH: mixed selected-row absence")
	}
	if !selectedSizeNull {
		if _, ok := uintValue(row, "selected_row_size", 0, 9007199254740991); !ok || !isSHA256(stringValue(row, "selected_row_sha256")) {
			return sourceModel{}, errors.New("SOURCE_ROW_IDENTITY_MISMATCH: selected-row identity")
		}
	}
	indexOrigin, indexPath := stringValue(row, "index_origin"), stringValue(row, "index_path")
	if (indexOrigin == "") != (indexPath == "") || (indexOrigin != "" && (!validHTTPSOrigin(indexOrigin) || !validURLPath(indexPath))) {
		return sourceModel{}, errors.New("SOURCE_ROW_IDENTITY_MISMATCH: mixed index absence")
	}
	vcsRepository, vcsRef := stringValue(row, "vcs_repository"), stringValue(row, "vcs_ref")
	if (vcsRepository == "") != (vcsRef == "") || (vcsRepository != "" && !validHTTPSLocator(vcsRepository)) {
		return sourceModel{}, errors.New("SOURCE_ROW_IDENTITY_MISMATCH: mixed VCS absence")
	}
	gitValues := []string{stringValue(row, "tag_object"), stringValue(row, "peeled_commit"), stringValue(row, "tree")}
	gitEmpty := gitValues[0] == "" && gitValues[1] == "" && gitValues[2] == ""
	gitComplete := isHexWidth(gitValues[0], 40) && isHexWidth(gitValues[1], 40) && isHexWidth(gitValues[2], 40)
	directCommitComplete := gitValues[0] == "" &&
		isHexWidth(gitValues[1], 40) && isHexWidth(gitValues[2], 40) &&
		vcsRef == gitValues[1] &&
		stringValue(row, "authentication_mode") == "WEBPKI_PLUS_COUNCIL_SHA256_AND_VCS"
	if !gitEmpty && !gitComplete && !directCommitComplete {
		return sourceModel{}, errors.New("SOURCE_ROW_IDENTITY_MISMATCH: mixed Git absence")
	}
	rawObjects, objectsOK := arrayValue(row, "authentication_objects")
	objectCount, countOK := uintValue(row, "authentication_object_count", 1, 65535)
	if !objectsOK || !countOK || objectCount != uint64(len(rawObjects)) {
		return sourceModel{}, errors.New("SOURCE_ROW_IDENTITY_MISMATCH: authentication closure")
	}
	objects := make([]map[string]any, 0, len(rawObjects))
	signedMode := strings.Contains(stringValue(row, "authentication_mode"), "OPENPGP") ||
		strings.Contains(stringValue(row, "authentication_mode"), "SIGNED") ||
		strings.Contains(stringValue(row, "authentication_mode"), "SIGSTORE") ||
		strings.Contains(stringValue(row, "authentication_mode"), "PEP_740")
	for objectIndex, rawObject := range rawObjects {
		object, ok := rawObject.(map[string]any)
		if !ok || validateAuthenticationObject(object, objectIndex) != nil {
			return sourceModel{}, errors.New("SOURCE_ROW_IDENTITY_MISMATCH: authentication object shape")
		}
		objectBytes, _ := uintValue(object, "bytes", 0, 9007199254740991)
		if objectBytes > aggregateByteLimit {
			return sourceModel{}, errors.New("SOURCE_ROW_IDENTITY_MISMATCH: authentication object identity")
		}
		unsignedDebianIndex := stringValue(row, "authentication_mode") == "OPENPGP_THRESHOLD_2_SIGNED_INDEX_V1" &&
			stringValue(object, "kind") == "SOURCE_INDEX"
		if signedMode && stringValue(object, "signer_fingerprint") == "" && !unsignedDebianIndex {
			return sourceModel{}, errors.New("SOURCE_ROW_IDENTITY_MISMATCH: signer identity absent")
		}
		objects = append(objects, object)
	}
	for countKey, rowsKey := range map[string]string{
		"direct_consumer_count": "direct_consumers", "invalidation_descendant_count": "invalidation_descendants",
	} {
		values, valuesOK := arrayValue(row, rowsKey)
		count, countOK := uintValue(row, countKey, 0, 4294967295)
		if !valuesOK || len(values) > 65535 || !countOK || count != uint64(len(values)) {
			return sourceModel{}, errors.New("SOURCE_ROW_IDENTITY_MISMATCH: causal closure cardinality")
		}
		for _, value := range values {
			if text, ok := value.(string); !ok || text == "" {
				return sourceModel{}, errors.New("SOURCE_ROW_IDENTITY_MISMATCH: causal closure value")
			}
		}
	}
	return sourceModel{
		value: row, ordinal: index, sourceID: sourceID, origin: origin, path: initialPath,
		terminalHost: terminalHost, terminalPath: terminalPath,
		expectedBytes: expectedBytes, expectedSHA256: expectedSHA,
		authenticationMode: stringValue(row, "authentication_mode"), authenticationObjects: objects,
	}, nil
}

func isDynamicPEP740Provenance(source sourceModel, object map[string]any) bool {
	if source.authenticationMode != "PEP_740_DSSE_REKOR_FULCIO_CT_STABLE_CORE_V1" {
		return false
	}
	if stringValue(object, "kind") != "PEP_740_PROVENANCE_DYNAMIC_INCLUSION_PROOF" ||
		stringValue(object, "origin") != "https://pypi.org" ||
		mustUint(object, "bytes") != dynamicPEP740MaxBytes ||
		stringValue(object, "verification_profile") != "PEP_740_DSSE_REKOR_FULCIO_CT_STABLE_CORE_V1" {
		return false
	}
	switch source.sourceID {
	case "SL-MARKUPSAFE-3_0_3":
		return source.expectedBytes == 80313 &&
			source.expectedSHA256 == "722695808f4b6457b320fdc131280796bdceb04ab50fe1795cd540799ebe1698" &&
			stringValue(object, "object_id") == "AUTH-MARKUPSAFE-3_0_3-PROVENANCE" &&
			stringValue(object, "path") == "/integrity/MarkupSafe/3.0.3/markupsafe-3.0.3.tar.gz/provenance" &&
			stringValue(object, "sha256") == markupSafePEP740CoreSHA
	case "SL-PACKAGING-26_2":
		return source.expectedBytes == 228134 &&
			source.expectedSHA256 == "ff452ff5a3e828ce110190feff1178bb1f2ea2281fa2075aadb987c2fb221661" &&
			stringValue(object, "object_id") == "AUTH-PACKAGING-26_2-PROVENANCE" &&
			stringValue(object, "path") == "/integrity/packaging/26.2/packaging-26.2.tar.gz/provenance" &&
			stringValue(object, "sha256") == packagingPEP740CoreSHA
	default:
		return false
	}
}

func isDynamicPEP740DownloadTuple(
	sourceID, objectIDValue, kind, origin, urlPath, expectedSHA string,
	expectedBytes uint64,
) bool {
	if kind != "PEP_740_PROVENANCE_DYNAMIC_INCLUSION_PROOF" ||
		origin != "https://pypi.org" || expectedBytes != dynamicPEP740MaxBytes {
		return false
	}
	switch sourceID {
	case "SL-MARKUPSAFE-3_0_3":
		return objectIDValue == "AUTH-MARKUPSAFE-3_0_3-PROVENANCE" &&
			urlPath == "/integrity/MarkupSafe/3.0.3/markupsafe-3.0.3.tar.gz/provenance" &&
			expectedSHA == markupSafePEP740CoreSHA
	case "SL-PACKAGING-26_2":
		return objectIDValue == "AUTH-PACKAGING-26_2-PROVENANCE" &&
			urlPath == "/integrity/packaging/26.2/packaging-26.2.tar.gz/provenance" &&
			expectedSHA == packagingPEP740CoreSHA
	default:
		return false
	}
}

func captureAll(ctx context.Context, o options, recipe *recipeModel, caBundle, keyring []byte) ([]stagedObject, []map[string]any, map[string]any, error) {
	if len(caBundle) != frozenCABytes || digestBytes(caBundle) != frozenCASHA256 {
		return nil, nil, nil, classifiedError{"SOURCE_ATTESTATION_INVALID", errors.New("frozen CA bundle identity mismatch")}
	}
	roots := x509.NewCertPool()
	if !roots.AppendCertsFromPEM(caBundle) {
		return nil, nil, nil, classifiedError{"SOURCE_SIGNATURE_INVALID", errors.New("frozen CA bundle invalid")}
	}
	keyringSum := sha256.Sum256(keyring)
	keyringSHA := hex.EncodeToString(keyringSum[:])
	if len(keyring) != frozenDebianKeyLen || keyringSHA != frozenDebianKeySHA {
		return nil, nil, nil, classifiedError{"SOURCE_SIGNATURE_INVALID", errors.New("frozen Debian keyring identity mismatch")}
	}
	staged := make([]stagedObject, 0)
	observations := make([]map[string]any, 0)
	byDigest := make(map[string]int)
	var aggregate uint64
	var rustSignature map[string]any
	inReleaseTerminal, inReleaseRedirects, err := debianInReleaseRedirect(recipe)
	if err != nil {
		return nil, nil, nil, classifiedError{"SOURCE_ROW_IDENTITY_MISMATCH", err}
	}
	for _, source := range recipe.sources {
		for _, object := range source.authenticationObjects {
			digest := stringValue(object, "sha256")
			expectedBytes, _ := uintValue(object, "bytes", 0, aggregateByteLimit)
			dynamicPEP740 := isDynamicPEP740Provenance(source, object)
			if source.authenticationMode == "GIT_SMART_HTTP_COMMIT_TREE_V1" && digest == source.expectedSHA256 {
				continue
			}
			if existing, ok := byDigest[digest]; ok {
				if staged[existing].bytes != expectedBytes {
					return staged, observations, nil, classifiedError{"SOURCE_ARTIFACT_SIZE_MISMATCH", errors.New("duplicate digest has unequal size")}
				}
				continue
			}
			if aggregate > aggregateByteLimit-expectedBytes {
				return staged, observations, nil, classifiedError{"SOURCE_ARTIFACT_SIZE_MISMATCH", errors.New("aggregate capture limit")}
			}
			var stage stagedObject
			var rows []map[string]any
			var err error
			if kind := stringValue(object, "kind"); kind == "PYPI_SELECTED_ROW_V1" || kind == "GITHUB_RELEASE_ASSET_ROW_V1" {
				stage, rows, err = downloadSelectedAuthenticationRow(ctx, o.casRootFD, roots, source, object)
			} else if digest == keyringSHA && expectedBytes == uint64(len(keyring)) {
				stage, err = stageBytes(o.casRootFD, keyring, source.sourceID, stringValue(object, "object_id"), stringValue(object, "kind"))
			} else {
				var terminalHost, terminalPath string
				var redirectRows []any
				if stringValue(object, "object_id") == "AUTH-DEBIAN-BOOKWORM-INRELEASE" {
					terminalHost, terminalPath = "snapshot.debian.org", inReleaseTerminal
					redirectRows = inReleaseRedirects
				} else if waylandHost, waylandPath, waylandRows, ok := waylandSignatureRedirect(
					recipe.decisionID, source, object,
				); ok {
					terminalHost, terminalPath, redirectRows = waylandHost, waylandPath, waylandRows
				} else if digest == source.expectedSHA256 {
					terminalHost, terminalPath = source.terminalHost, source.terminalPath
					redirectRows = source.value["redirects"].([]any)
				}
				stage, rows, err = downloadExpected(ctx, o.casRootFD, roots, recipe.decisionID, source.sourceID,
					stringValue(object, "object_id"), stringValue(object, "kind"),
					stringValue(object, "origin"), stringValue(object, "path"), terminalHost, terminalPath,
					dynamicPEP740, expectedBytes, digest, redirectRows)
			}
			if err != nil {
				return staged, observations, nil, classifyCaptureError(source, object, err)
			}
			normalizeSourceArchiveStage(source, digest, &stage)
			observations = appendTransportObservations(observations, rows)
			byDigest[digest] = len(staged)
			staged = append(staged, stage)
			if dynamicPEP740 {
				aggregate += stage.bytes
			} else {
				aggregate += expectedBytes
			}
			if stringValue(object, "object_id") == "AUTH-RUST-1971-SIGNATURE" {
				rustSignature = object
			}
		}
		mainIndex, exists := byDigest[source.expectedSHA256]
		if !exists {
			if aggregate > aggregateByteLimit-source.expectedBytes {
				return staged, observations, nil, classifiedError{"SOURCE_ARTIFACT_SIZE_MISMATCH", errors.New("aggregate capture limit")}
			}
			var stage stagedObject
			var rows []map[string]any
			var err error
			if source.authenticationMode == "GIT_SMART_HTTP_COMMIT_TREE_V1" {
				rule, ruleErr := gitDerivationRule(recipe.rules, source.sourceID)
				if ruleErr != nil {
					return staged, observations, nil, classifiedError{"CAPTURE_PLAN_EXPANSION_MISMATCH", ruleErr}
				}
				var raw []byte
				raw, rows, err = acquireGitSmartHTTPArchive(ctx, roots, source, rule)
				if err == nil {
					stage, err = stageBytes(o.casRootFD, raw, source.sourceID, source.sourceID, "SOURCE_ARCHIVE")
				}
			} else {
				stage, rows, err = downloadExpected(ctx, o.casRootFD, roots, recipe.decisionID, source.sourceID,
					source.sourceID, "SOURCE_ARCHIVE", source.origin, source.path,
					source.terminalHost, source.terminalPath, false, source.expectedBytes, source.expectedSHA256, source.value["redirects"].([]any))
			}
			if err != nil {
				return staged, observations, nil, classifyCaptureError(source, nil, err)
			}
			observations = appendTransportObservations(observations, rows)
			mainIndex = len(staged)
			byDigest[source.expectedSHA256] = mainIndex
			staged = append(staged, stage)
			aggregate += source.expectedBytes
		}
		if err := requireSourceArchiveStage(source, staged, byDigest); err != nil {
			return staged, observations, nil, classifiedError{"SOURCE_ARTIFACT_DIGEST_MISMATCH", err}
		}
		staged[mainIndex].sourceID = source.sourceID
		if err := verifyAuthentication(source, staged, byDigest, keyring); err != nil {
			return staged, observations, nil, classifyCaptureError(source, nil, err)
		}
	}
	var derivationErr error
	staged, observations, aggregate, derivationErr = materializeDerivedSources(ctx, o.casRootFD, roots, recipe, staged, observations, byDigest, aggregate)
	if derivationErr != nil {
		return staged, observations, nil, derivationErr
	}
	if rustSignature == nil {
		return staged, observations, nil, classifiedError{"RUST_MANIFEST_SIGNATURE_INVALID", errors.New("terminal Rust signature object absent")}
	}
	return staged, observations, rustSignature, nil
}

func normalizeSourceArchiveStage(source sourceModel, digest string, stage *stagedObject) {
	if digest == source.expectedSHA256 {
		stage.kind = "SOURCE_ARCHIVE"
	}
}

func appendTransportObservations(observations, rows []map[string]any) []map[string]any {
	for _, row := range rows {
		index := json.Number(strconv.Itoa(len(observations)))
		row["ordinal"] = index
		row["attempt"] = index
		row["row_id"] = objectID("tetra.release.transport-observation-row.v1", row, "row_id")
		observations = append(observations, row)
	}
	return observations
}

func waylandSignatureRedirect(
	decision string, source sourceModel, object map[string]any,
) (string, string, []any, bool) {
	const (
		protocolsSignaturePath = "/wayland/wayland-protocols/-/releases/1.49/downloads/wayland-protocols-1.49.tar.xz.sig"
		protocolsFirstPath     = "/-/project/2891/uploads/2eef3050ed35526c58d0d361f7b822b2/wayland-protocols-1.49.tar.xz.sig"
		protocolsTerminalPath  = "/fdo-gitlab-uploads/%40hashed/09/c2/09c2a7bba8d858ad8cdcef6f5376da964432a866098797690c22fd25468a560f/2eef3050ed35526c58d0d361f7b822b2/wayland-protocols-1.49.tar.xz.sig"
		signaturePath          = "/wayland/wayland/-/releases/1.25.0/downloads/wayland-1.25.0.tar.xz.sig"
		firstPath              = "/-/project/121/uploads/3adc293987ec20e30e523a705a8ddeed/wayland-1.25.0.tar.xz.sig"
		terminalPath           = "/fdo-gitlab-uploads/%40hashed/89/aa/89aa1e580023722db67646e8149eb246c748e180e34a1cf679ab0b41a416d904/3adc293987ec20e30e523a705a8ddeed/wayland-1.25.0.tar.xz.sig"
	)
	objectBytes, bytesOK := uintValue(object, "bytes", 566, 566)
	if source.sourceID == "SL-WAYLAND-PROTOCOLS-1_49" &&
		stringValue(object, "object_id") == "SIG-WAYLAND-PROTOCOLS-1_49" &&
		stringValue(object, "kind") == "SIGNATURE" &&
		stringValue(object, "origin") == "https://gitlab.freedesktop.org" &&
		stringValue(object, "path") == protocolsSignaturePath && bytesOK && objectBytes == 566 &&
		stringValue(object, "sha256") == "b7ac08d3dc5ac88f7a29d4031b725f48dccd29d35f790a5f1de9b905d849bf3f" {
		first := map[string]any{
			"ordinal":          json.Number("0"),
			"status":           json.Number("302"),
			"source_host":      "gitlab.freedesktop.org",
			"destination_host": "gitlab.freedesktop.org",
			"destination_path": protocolsFirstPath,
		}
		switch decision {
		case decisionID, v61DecisionID, v60DecisionID, v59DecisionID, v58DecisionID, v57DecisionID, v56DecisionID, v55DecisionID, v54DecisionID, v53DecisionID, v52DecisionID, v51DecisionID:
			return "fsn1.your-objectstorage.com", protocolsTerminalPath, []any{first, map[string]any{
				"ordinal":          json.Number("1"),
				"status":           json.Number("302"),
				"source_host":      "gitlab.freedesktop.org",
				"destination_host": "fsn1.your-objectstorage.com",
				"destination_path": protocolsTerminalPath,
			}}, true
		case v50DecisionID:
			return "gitlab.freedesktop.org", protocolsFirstPath, []any{first}, true
		default:
			return "", "", nil, false
		}
	}
	if source.sourceID != "SL-WAYLAND-1_25" ||
		stringValue(object, "object_id") != "SIG-WAYLAND-1_25" ||
		stringValue(object, "kind") != "SIGNATURE" ||
		stringValue(object, "origin") != "https://gitlab.freedesktop.org" ||
		stringValue(object, "path") != signaturePath || !bytesOK || objectBytes != 566 ||
		stringValue(object, "sha256") != "2a951bebd73ebe55e202cfaecd64c07b2665dc25a00cba7629fda3d7e91c0e6f" {
		return "", "", nil, false
	}
	first := map[string]any{
		"ordinal":          json.Number("0"),
		"status":           json.Number("302"),
		"source_host":      "gitlab.freedesktop.org",
		"destination_host": "gitlab.freedesktop.org",
		"destination_path": firstPath,
	}
	switch decision {
	case decisionID, v61DecisionID, v60DecisionID, v59DecisionID, v58DecisionID, v57DecisionID, v56DecisionID, v55DecisionID, v54DecisionID, v53DecisionID, v52DecisionID, v51DecisionID, v50DecisionID, v49DecisionID, v48DecisionID, v47DecisionID, v46DecisionID, v45DecisionID, v44DecisionID, v43DecisionID:
		return "fsn1.your-objectstorage.com", terminalPath, []any{first, map[string]any{
			"ordinal":          json.Number("1"),
			"status":           json.Number("302"),
			"source_host":      "gitlab.freedesktop.org",
			"destination_host": "fsn1.your-objectstorage.com",
			"destination_path": terminalPath,
		}}, true
	case v42DecisionID:
		return "gitlab.freedesktop.org", firstPath, []any{first}, true
	default:
		return "", "", nil, false
	}
}

func debianInReleaseRedirect(recipe *recipeModel) (string, []any, error) {
	for _, rule := range recipe.rules {
		if stringValue(rule, "kind") != "DEBIAN_SIGNED_DEPENDENCY_CLOSURE_V1" {
			continue
		}
		rawParameters, ok := arrayValue(rule, "parameters")
		if !ok {
			return "", nil, errors.New("Debian derivation parameters absent")
		}
		parameters := make(map[string]string, len(rawParameters))
		for _, raw := range rawParameters {
			value, valueOK := raw.(string)
			name, parameter, found := strings.Cut(value, "=")
			if !valueOK || !found || name == "" || parameter == "" {
				return "", nil, errors.New("Debian derivation parameter invalid")
			}
			parameters[name] = parameter
		}
		terminal := parameters["inrelease_terminal_path"]
		if parameters["inrelease_redirect_status"] != "302" ||
			terminal != "/file/736a99b8b096598d48c438eb356bd074fecfbf23/InRelease" {
			return "", nil, errors.New("Debian InRelease redirect authority absent")
		}
		return terminal, []any{map[string]any{
			"status": json.Number("302"), "source_host": "snapshot.debian.org",
			"destination_host": "snapshot.debian.org", "destination_path": terminal,
		}}, nil
	}
	return "", nil, errors.New("Debian derivation rule absent")
}

func requireSourceArchiveStage(source sourceModel, staged []stagedObject, byDigest map[string]int) error {
	index, ok := byDigest[source.expectedSHA256]
	if !ok || index < 0 || index >= len(staged) {
		return errors.New("source archive stage absent")
	}
	stage := staged[index]
	if stage.sha256 != source.expectedSHA256 || stage.bytes != source.expectedBytes || stage.kind != "SOURCE_ARCHIVE" {
		return errors.New("source archive stage identity mismatch")
	}
	return nil
}

func classifyCaptureError(source sourceModel, object map[string]any, err error) error {
	var classified classifiedError
	if errors.As(err, &classified) {
		return err
	}
	if strings.Contains(err.Error(), "size") {
		return classifiedError{"SOURCE_ARTIFACT_SIZE_MISMATCH", err}
	}
	if strings.Contains(err.Error(), "digest") {
		return classifiedError{"SOURCE_ARTIFACT_DIGEST_MISMATCH", err}
	}
	if strings.HasPrefix(source.sourceID, "SL-RUST-") && (object == nil || strings.Contains(stringValue(object, "kind"), "SIGNATURE")) {
		return classifiedError{"RUST_MANIFEST_SIGNATURE_INVALID", err}
	}
	if strings.Contains(source.authenticationMode, "SIGSTORE") || strings.Contains(source.authenticationMode, "PEP_740") {
		return classifiedError{"SOURCE_ATTESTATION_INVALID", err}
	}
	return classifiedError{"SOURCE_SIGNATURE_INVALID", err}
}

func verifyAuthentication(source sourceModel, staged []stagedObject, byDigest map[string]int, keyring []byte) error {
	for _, object := range source.authenticationObjects {
		index, ok := byDigest[stringValue(object, "sha256")]
		if !ok {
			return errors.New("authentication object missing")
		}
		if isDynamicPEP740Provenance(source, object) {
			if staged[index].bytes == 0 || staged[index].bytes > mustUint(object, "bytes") ||
				staged[index].kind != "PEP_740_PROVENANCE_DYNAMIC_INCLUSION_PROOF" {
				return errors.New("bounded PEP 740 provenance object missing")
			}
			continue
		}
		if staged[index].bytes != mustUint(object, "bytes") {
			return errors.New("authentication object missing")
		}
	}
	mode := source.authenticationMode
	switch {
	case mode == "OPENPGP_THRESHOLD_2_SIGNED_INDEX_V1":
		return verifyDebianSignedIndex(source, staged, byDigest, keyring)
	case strings.Contains(mode, "OPENPGP") || strings.Contains(mode, "SIGNED_CHANNEL_MANIFEST"):
		return verifyOpenPGPProfile(source, staged, byDigest)
	case strings.Contains(mode, "SIGSTORE"), strings.Contains(mode, "PEP_740"):
		return verifyStructuredProvenance(source, staged, byDigest)
	case strings.Contains(mode, "WEBPKI"):
		return verifyWebPKIProfile(source, staged, byDigest)
	case mode == "AUTHENTICATED_DERIVATION_V1":
		for _, object := range source.authenticationObjects {
			if stringValue(object, "kind") != "DERIVATION_ROOT" ||
				stringValue(object, "authority_role") != "AUTHENTICATED_DERIVATION_ROOT" ||
				!strings.HasPrefix(stringValue(object, "signer_fingerprint"), "SOURCE_ROW:") {
				return errors.New("derivation root authentication invalid")
			}
		}
		return nil
	case mode == "GIT_SMART_HTTP_COMMIT_TREE_V1":
		if stringValue(source.value, "vcs_repository") != source.origin+source.path ||
			!strings.HasPrefix(stringValue(source.value, "vcs_ref"), "refs/tags/") ||
			!isHexWidth(stringValue(source.value, "tag_object"), 40) ||
			!isHexWidth(stringValue(source.value, "peeled_commit"), 40) ||
			!isHexWidth(stringValue(source.value, "tree"), 40) {
			return errors.New("Git smart-HTTP source identity invalid")
		}
		return nil
	default:
		return errors.New("authentication mode unsupported")
	}
}

func verifyWebPKIProfile(source sourceModel, staged []stagedObject, byDigest map[string]int) error {
	main, ok := stageByDigest(staged, byDigest, source.expectedSHA256)
	if !ok || main.bytes != source.expectedBytes {
		return errors.New("WebPKI source object mismatch")
	}
	requireVCS, requireSelected, requireDualUpstreamCommit := false, false, false
	switch source.authenticationMode {
	case "WEBPKI_PLUS_COUNCIL_SHA256":
	case "WEBPKI_PLUS_COUNCIL_SHA256_AND_DUAL_UPSTREAM_COMMIT":
		requireDualUpstreamCommit = true
	case "WEBPKI_PLUS_COUNCIL_SHA256_AND_VCS":
		requireVCS = true
	case "WEBPKI_PLUS_COUNCIL_SHA256_AND_ANNOTATED_TAG_RELEASE_ASSET_TREE":
		requireVCS, requireSelected = true, true
	default:
		return errors.New("WebPKI authentication mode unsupported")
	}
	if requireVCS {
		for _, key := range []string{"vcs_repository", "vcs_ref", "peeled_commit", "tree"} {
			if stringValue(source.value, key) == "" {
				return fmt.Errorf("WebPKI VCS identity missing: %s", key)
			}
		}
	}
	if requireDualUpstreamCommit {
		vcsRepository := stringValue(source.value, "vcs_repository")
		commit := stringValue(source.value, "vcs_ref")
		vcsURL, vcsErr := url.Parse(vcsRepository)
		archiveURL, archiveErr := url.Parse(source.origin)
		if vcsErr != nil || archiveErr != nil || !validHTTPSLocator(vcsRepository) ||
			!validHTTPSOrigin(source.origin) ||
			vcsURL.Hostname() == "" || strings.EqualFold(vcsURL.Hostname(), archiveURL.Hostname()) ||
			!isHexWidth(commit, 40) ||
			stringValue(source.value, "tag_object") != "" ||
			stringValue(source.value, "peeled_commit") != "" ||
			stringValue(source.value, "tree") != "" ||
			!strings.HasSuffix(source.path, "/"+commit+".tar.gz") ||
			!strings.HasSuffix(source.terminalPath, "/"+commit) {
			return errors.New("WebPKI dual-upstream commit identity invalid")
		}
	}
	if requireSelected {
		if source.value["selected_row_size"] == nil || source.value["selected_row_sha256"] == nil {
			return errors.New("selected index row identity absent")
		}
	}
	return nil
}

func verifyStructuredProvenance(source sourceModel, staged []stagedObject, byDigest map[string]int) error {
	if strings.Contains(source.authenticationMode, "PEP_740") {
		return verifyPEP740Provenance(source, staged, byDigest)
	}
	if strings.Contains(source.authenticationMode, "SIGSTORE") {
		return verifySigstoreBundle(source, staged, byDigest)
	}
	return errors.New("structured provenance mode unsupported")
}

type sigstoreValidity struct {
	Start string `json:"start"`
	End   string `json:"end"`
}

type sigstorePublicKey struct {
	RawBytes  string           `json:"rawBytes"`
	KeyDetail string           `json:"keyDetails"`
	ValidFor  sigstoreValidity `json:"validFor"`
}

type sigstoreLog struct {
	BaseURL   string            `json:"baseUrl"`
	PublicKey sigstorePublicKey `json:"publicKey"`
	LogID     struct {
		KeyID string `json:"keyId"`
	} `json:"logId"`
}

type sigstoreCertificateAuthority struct {
	CertChain struct {
		Certificates []struct {
			RawBytes string `json:"rawBytes"`
		} `json:"certificates"`
	} `json:"certChain"`
	ValidFor sigstoreValidity `json:"validFor"`
}

type sigstoreTrustedRootDocument struct {
	MediaType              string                         `json:"mediaType"`
	CertificateAuthorities []sigstoreCertificateAuthority `json:"certificateAuthorities"`
	CTLogs                 []sigstoreLog                  `json:"ctlogs"`
	TLogs                  []sigstoreLog                  `json:"tlogs"`
}

type parsedSigstoreLog struct {
	baseURL, keyID string
	publicKey      any
	start, end     time.Time
}

type parsedSigstoreTrust struct {
	document sigstoreTrustedRootDocument
	ctLogs   map[string]parsedSigstoreLog
	tLogs    map[string]parsedSigstoreLog
}

type pep740Identity struct {
	repository, workflow, environment, ref string
}

type sigstoreBundleIdentity struct {
	fulcioSAN, oidcIssuer, serial, validityStart, validityEnd string
	rekorLogID, rekorLogIndex, integratedTime, rekorKind      string
}

func verifySigstoreBundle(source sourceModel, staged []stagedObject, byDigest map[string]int) error {
	var bundleObject, trustObject map[string]any
	identityText := ""
	for _, object := range source.authenticationObjects {
		switch stringValue(object, "kind") {
		case "SIGSTORE_BUNDLE":
			if bundleObject != nil {
				return errors.New("duplicate Sigstore bundle")
			}
			bundleObject = object
			identityText = stringValue(object, "signer_fingerprint")
		case "SIGSTORE_TRUST_ROOT":
			if trustObject != nil {
				return errors.New("duplicate Sigstore trust root")
			}
			trustObject = object
		}
	}
	if bundleObject == nil || trustObject == nil || identityText == "" {
		return errors.New("Sigstore bundle or pinned trust root absent")
	}
	for _, object := range source.authenticationObjects {
		if stringValue(object, "kind") == "SIGSTORE_TRUST_ROOT" {
			continue
		}
		fingerprint := stringValue(object, "signer_fingerprint")
		if fingerprint != "" && fingerprint != identityText {
			return errors.New("Sigstore publisher identity disagreement")
		}
	}
	identity, err := parseSigstoreBundleIdentity(identityText)
	if err != nil {
		return err
	}
	bundleStage, ok := stageByDigest(staged, byDigest, stringValue(bundleObject, "sha256"))
	if !ok {
		return errors.New("Sigstore bundle bytes absent")
	}
	trustStage, ok := stageByDigest(staged, byDigest, stringValue(trustObject, "sha256"))
	if !ok {
		return errors.New("Sigstore trust root bytes absent")
	}
	bundleRaw, err := readStage(bundleStage.file, 16<<20)
	if err != nil {
		return err
	}
	if _, err := canonicalJSON(bundleRaw, 16<<20); err != nil {
		return errors.New("Sigstore bundle JSON invalid")
	}
	trustRaw, err := readStage(trustStage.file, 4<<20)
	if err != nil {
		return err
	}
	trust, err := parseSigstoreTrustedRoot(trustRaw)
	if err != nil {
		return err
	}
	root, err := decodeObject(bundleRaw)
	if err != nil || exactKeys(root, []string{"mediaType", "messageSignature", "verificationMaterial"}) != nil ||
		stringValue(root, "mediaType") != "application/vnd.dev.sigstore.bundle.v0.3+json" {
		return errors.New("Sigstore bundle shape invalid")
	}
	messageSignature, messageOK := mapValue(root, "messageSignature")
	verification, verificationOK := mapValue(root, "verificationMaterial")
	if !messageOK || exactKeys(messageSignature, []string{"messageDigest", "signature"}) != nil || !verificationOK ||
		exactKeys(verification, []string{"certificate", "timestampVerificationData", "tlogEntries"}) != nil {
		return errors.New("Sigstore bundle closure invalid")
	}
	messageDigest, ok := mapValue(messageSignature, "messageDigest")
	if !ok || exactKeys(messageDigest, []string{"algorithm", "digest"}) != nil || stringValue(messageDigest, "algorithm") != "SHA2_256" {
		return errors.New("Sigstore message digest profile invalid")
	}
	digestRaw, err := base64.StdEncoding.Strict().DecodeString(stringValue(messageDigest, "digest"))
	if err != nil || len(digestRaw) != sha256.Size || hex.EncodeToString(digestRaw) != source.expectedSHA256 {
		return errors.New("Sigstore message digest mismatch")
	}
	signature, err := base64.StdEncoding.Strict().DecodeString(stringValue(messageSignature, "signature"))
	if err != nil || len(signature) == 0 {
		return errors.New("Sigstore message signature invalid")
	}
	certificateObject, ok := mapValue(verification, "certificate")
	if !ok || exactKeys(certificateObject, []string{"rawBytes"}) != nil {
		return errors.New("Sigstore certificate shape invalid")
	}
	certificateDER, err := base64.StdEncoding.Strict().DecodeString(stringValue(certificateObject, "rawBytes"))
	if err != nil {
		return errors.New("Sigstore certificate encoding invalid")
	}
	leaf, err := x509.ParseCertificate(certificateDER)
	if err != nil || leaf.IsCA {
		return errors.New("Sigstore leaf certificate invalid")
	}
	entries, ok := arrayValue(verification, "tlogEntries")
	if !ok || len(entries) != 1 {
		return errors.New("Sigstore transparency entry cardinality")
	}
	entry, ok := entries[0].(map[string]any)
	if !ok {
		return errors.New("Sigstore transparency entry invalid")
	}
	if err := verifyFrozenSigstoreEntryIdentity(entry, identity); err != nil {
		return err
	}
	integratedTime, err := verifyRekorTransparencyEntry(entry, trust, func(body map[string]any) error {
		return verifyRekorHashedRekordBody(body, leaf, digestRaw, signature)
	})
	if err != nil {
		return err
	}
	chains, err := verifySigstoreCertificateChain(leaf, trust.document.CertificateAuthorities, integratedTime)
	if err != nil {
		return err
	}
	if !verifyDigestSignature(leaf.PublicKey, digestRaw, signature) {
		return errors.New("Sigstore artifact signature invalid")
	}
	if err := verifySigstoreBundleCertificateIdentity(leaf, identity); err != nil {
		return err
	}
	if err := verifyFulcioSCT(chains, trust.ctLogs); err != nil {
		return err
	}
	return nil
}

func parseSigstoreBundleIdentity(value string) (sigstoreBundleIdentity, error) {
	parts := strings.Split(value, "|")
	if len(parts) != 10 || parts[0] != "SIGSTORE_BUNDLE" {
		return sigstoreBundleIdentity{}, errors.New("Sigstore bundle identity grammar")
	}
	fields := make(map[string]string, 9)
	for _, part := range parts[1:] {
		key, fieldValue, ok := strings.Cut(part, "=")
		if !ok || key == "" || fieldValue == "" || fields[key] != "" {
			return sigstoreBundleIdentity{}, errors.New("Sigstore bundle identity field")
		}
		fields[key] = fieldValue
	}
	required := []string{"fulcio_san", "oidc_issuer", "serial", "validity_start", "validity_end", "rekor_log_id", "rekor_log_index", "integrated_time", "rekor_kind"}
	for _, key := range required {
		if fields[key] == "" {
			return sigstoreBundleIdentity{}, errors.New("Sigstore bundle identity closure")
		}
	}
	if len(fields) != len(required) {
		return sigstoreBundleIdentity{}, errors.New("Sigstore bundle identity unknown field")
	}
	return sigstoreBundleIdentity{
		fulcioSAN: fields["fulcio_san"], oidcIssuer: fields["oidc_issuer"], serial: fields["serial"],
		validityStart: fields["validity_start"], validityEnd: fields["validity_end"], rekorLogID: fields["rekor_log_id"],
		rekorLogIndex: fields["rekor_log_index"], integratedTime: fields["integrated_time"], rekorKind: fields["rekor_kind"],
	}, nil
}

func verifyFrozenSigstoreEntryIdentity(entry map[string]any, identity sigstoreBundleIdentity) error {
	logID, logIDOK := mapValue(entry, "logId")
	kindVersion, kindOK := mapValue(entry, "kindVersion")
	kind, version, splitOK := strings.Cut(identity.rekorKind, "/")
	if !logIDOK || stringValue(logID, "keyId") != identity.rekorLogID || stringValue(entry, "logIndex") != identity.rekorLogIndex ||
		stringValue(entry, "integratedTime") != identity.integratedTime || !kindOK || !splitOK ||
		stringValue(kindVersion, "kind") != kind || stringValue(kindVersion, "version") != version {
		return errors.New("Sigstore frozen Rekor identity mismatch")
	}
	return nil
}

func verifyRekorHashedRekordBody(body map[string]any, leaf *x509.Certificate, digestRaw, signature []byte) error {
	if exactKeys(body, []string{"apiVersion", "kind", "spec"}) != nil || stringValue(body, "apiVersion") != "0.0.1" || stringValue(body, "kind") != "hashedrekord" {
		return errors.New("Rekor hashedrekord body shape invalid")
	}
	spec, ok := mapValue(body, "spec")
	if !ok || exactKeys(spec, []string{"data", "signature"}) != nil {
		return errors.New("Rekor hashedrekord spec invalid")
	}
	data, dataOK := mapValue(spec, "data")
	signatureObject, signatureOK := mapValue(spec, "signature")
	hashObject, hashOK := mapValue(data, "hash")
	publicKeyObject, publicKeyOK := mapValue(signatureObject, "publicKey")
	if !dataOK || !signatureOK || !hashOK || !publicKeyOK || exactKeys(hashObject, []string{"algorithm", "value"}) != nil ||
		exactKeys(signatureObject, []string{"content", "publicKey"}) != nil || exactKeys(publicKeyObject, []string{"content"}) != nil ||
		stringValue(hashObject, "algorithm") != "sha256" || stringValue(hashObject, "value") != hex.EncodeToString(digestRaw) ||
		stringValue(signatureObject, "content") != base64.StdEncoding.EncodeToString(signature) {
		return errors.New("Rekor hashedrekord binding mismatch")
	}
	verifierPEM, err := base64.StdEncoding.Strict().DecodeString(stringValue(publicKeyObject, "content"))
	if err != nil {
		return errors.New("Rekor hashedrekord public key encoding invalid")
	}
	block, rest := pem.Decode(verifierPEM)
	if block == nil || len(bytes.TrimSpace(rest)) != 0 {
		return errors.New("Rekor hashedrekord certificate invalid")
	}
	certificate, err := x509.ParseCertificate(block.Bytes)
	if err != nil || !bytes.Equal(certificate.Raw, leaf.Raw) {
		return errors.New("Rekor hashedrekord certificate mismatch")
	}
	return nil
}

func verifyDigestSignature(publicKey any, digest, signature []byte) bool {
	switch key := publicKey.(type) {
	case *ecdsa.PublicKey:
		return ecdsa.VerifyASN1(key, digest, signature)
	case *rsa.PublicKey:
		return rsa.VerifyPKCS1v15(key, crypto.SHA256, digest, signature) == nil || rsa.VerifyPSS(key, crypto.SHA256, digest, signature, nil) == nil
	case ed25519.PublicKey:
		return ed25519.Verify(key, digest, signature)
	default:
		return false
	}
}

func verifySigstoreBundleCertificateIdentity(leaf *x509.Certificate, identity sigstoreBundleIdentity) error {
	if strings.ToUpper(leaf.SerialNumber.Text(16)) != identity.serial || leaf.NotBefore.UTC().Format(time.RFC3339) != identity.validityStart ||
		leaf.NotAfter.UTC().Format(time.RFC3339) != identity.validityEnd {
		return errors.New("Sigstore certificate serial or validity mismatch")
	}
	foundSAN := false
	for _, email := range leaf.EmailAddresses {
		if email == identity.fulcioSAN {
			foundSAN = true
		}
	}
	if !foundSAN {
		return errors.New("Sigstore Fulcio SAN mismatch")
	}
	issuer, err := certificateExtensionStringFlexible(leaf, "1.3.6.1.4.1.57264.1.1")
	if err != nil || issuer != identity.oidcIssuer {
		return errors.New("Sigstore OIDC issuer mismatch")
	}
	return nil
}

func verifyPEP740Provenance(source sourceModel, staged []stagedObject, byDigest map[string]int) error {
	var provenanceObject, trustObject map[string]any
	identityText := ""
	for _, object := range source.authenticationObjects {
		switch stringValue(object, "kind") {
		case "PEP_740_PROVENANCE", "PEP_740_PROVENANCE_DYNAMIC_INCLUSION_PROOF":
			if provenanceObject != nil {
				return errors.New("duplicate PEP 740 provenance object")
			}
			provenanceObject = object
			identityText = stringValue(object, "signer_fingerprint")
		case "SIGSTORE_TRUST_ROOT":
			if trustObject != nil {
				return errors.New("duplicate Sigstore trust root")
			}
			trustObject = object
		}
	}
	if provenanceObject == nil || trustObject == nil || identityText == "" {
		return errors.New("PEP 740 provenance or pinned trust root absent")
	}
	for _, object := range source.authenticationObjects {
		if stringValue(object, "kind") == "SIGSTORE_TRUST_ROOT" {
			continue
		}
		fingerprint := stringValue(object, "signer_fingerprint")
		if fingerprint != "" && fingerprint != identityText {
			return errors.New("PEP 740 publisher identity disagreement")
		}
	}
	identity, err := parsePEP740Identity(identityText)
	if err != nil {
		return err
	}
	provenanceStage, ok := stageByDigest(staged, byDigest, stringValue(provenanceObject, "sha256"))
	if !ok {
		return errors.New("PEP 740 provenance bytes absent")
	}
	trustStage, ok := stageByDigest(staged, byDigest, stringValue(trustObject, "sha256"))
	if !ok {
		return errors.New("Sigstore trust root bytes absent")
	}
	provenanceRaw, err := readStage(provenanceStage.file, 16<<20)
	if err != nil {
		return err
	}
	if _, err := canonicalJSON(provenanceRaw, 16<<20); err != nil {
		return errors.New("PEP 740 provenance JSON invalid")
	}
	if stringValue(provenanceObject, "kind") == "PEP_740_PROVENANCE_DYNAMIC_INCLUSION_PROOF" {
		if !isDynamicPEP740Provenance(source, provenanceObject) {
			return errors.New("bounded PEP 740 provenance authority mismatch")
		}
		stableCore, err := pep740StableCoreSHA256(provenanceRaw)
		if err != nil || stableCore != stringValue(provenanceObject, "sha256") {
			return errors.New("PEP 740 stable core digest mismatch")
		}
	}
	trustRaw, err := readStage(trustStage.file, 4<<20)
	if err != nil {
		return err
	}
	trust, err := parseSigstoreTrustedRoot(trustRaw)
	if err != nil {
		return err
	}
	root, err := decodeObject(provenanceRaw)
	if err != nil || exactKeys(root, []string{"attestation_bundles", "version"}) != nil || jsonInteger(root["version"]) != 1 {
		return errors.New("PEP 740 provenance envelope invalid")
	}
	bundles, ok := arrayValue(root, "attestation_bundles")
	if !ok || len(bundles) != 1 {
		return errors.New("PEP 740 attestation bundle cardinality")
	}
	bundle, ok := bundles[0].(map[string]any)
	if !ok || exactKeys(bundle, []string{"attestations", "publisher"}) != nil {
		return errors.New("PEP 740 attestation bundle shape")
	}
	publisher, ok := mapValue(bundle, "publisher")
	if !ok || exactKeys(publisher, []string{"environment", "kind", "repository", "workflow"}) != nil ||
		stringValue(publisher, "kind") != "GitHub" || stringValue(publisher, "repository") != identity.repository ||
		stringValue(publisher, "workflow") != identity.workflow || stringValue(publisher, "environment") != identity.environment {
		return errors.New("PEP 740 publisher identity mismatch")
	}
	attestations, ok := arrayValue(bundle, "attestations")
	if !ok || len(attestations) != 1 {
		return errors.New("PEP 740 attestation cardinality")
	}
	attestation, ok := attestations[0].(map[string]any)
	if !ok || exactKeys(attestation, []string{"envelope", "verification_material", "version"}) != nil || jsonInteger(attestation["version"]) != 1 {
		return errors.New("PEP 740 attestation shape")
	}
	envelope, envelopeOK := mapValue(attestation, "envelope")
	verification, verificationOK := mapValue(attestation, "verification_material")
	if !envelopeOK || exactKeys(envelope, []string{"signature", "statement"}) != nil || !verificationOK ||
		exactKeys(verification, []string{"certificate", "transparency_entries"}) != nil {
		return errors.New("PEP 740 verification material shape")
	}
	statement, err := base64.StdEncoding.Strict().DecodeString(stringValue(envelope, "statement"))
	if err != nil || len(statement) == 0 {
		return errors.New("PEP 740 statement encoding invalid")
	}
	signature, err := base64.StdEncoding.Strict().DecodeString(stringValue(envelope, "signature"))
	if err != nil || len(signature) == 0 {
		return errors.New("PEP 740 signature encoding invalid")
	}
	if err := verifyPEP740Subject(statement, stringValue(source.value, "filename"), source.expectedSHA256); err != nil {
		return err
	}
	certificateDER, err := base64.StdEncoding.Strict().DecodeString(stringValue(verification, "certificate"))
	if err != nil {
		return errors.New("PEP 740 certificate encoding invalid")
	}
	leaf, err := x509.ParseCertificate(certificateDER)
	if err != nil || leaf.IsCA {
		return errors.New("PEP 740 leaf certificate invalid")
	}
	entries, ok := arrayValue(verification, "transparency_entries")
	if !ok || len(entries) != 1 {
		return errors.New("PEP 740 transparency entry cardinality")
	}
	entry, ok := entries[0].(map[string]any)
	if !ok {
		return errors.New("PEP 740 transparency entry invalid")
	}
	integratedTime, err := verifyRekorTransparencyEntry(entry, trust, func(body map[string]any) error {
		return verifyRekorDSSEBody(body, leaf, statement, signature)
	})
	if err != nil {
		return err
	}
	chains, err := verifySigstoreCertificateChain(leaf, trust.document.CertificateAuthorities, integratedTime)
	if err != nil {
		return err
	}
	if !verifyPublicSignature(leaf.PublicKey, dssePAE("application/vnd.in-toto+json", statement), signature) {
		return errors.New("PEP 740 DSSE signature invalid")
	}
	if err := verifyPEP740CertificateIdentity(leaf, identity); err != nil {
		return err
	}
	if err := verifyFulcioSCT(chains, trust.ctLogs); err != nil {
		return err
	}
	return nil
}

func pep740StableCoreSHA256(raw []byte) (string, error) {
	root, err := decodeObject(raw)
	if err != nil {
		return "", errors.New("PEP 740 stable core envelope invalid")
	}
	bundles, ok := arrayValue(root, "attestation_bundles")
	if !ok || len(bundles) != 1 {
		return "", errors.New("PEP 740 stable core bundle cardinality")
	}
	bundle, ok := bundles[0].(map[string]any)
	if !ok {
		return "", errors.New("PEP 740 stable core bundle invalid")
	}
	attestations, ok := arrayValue(bundle, "attestations")
	if !ok || len(attestations) != 1 {
		return "", errors.New("PEP 740 stable core attestation cardinality")
	}
	attestation, ok := attestations[0].(map[string]any)
	if !ok {
		return "", errors.New("PEP 740 stable core attestation invalid")
	}
	verification, ok := mapValue(attestation, "verification_material")
	if !ok {
		return "", errors.New("PEP 740 stable core verification material absent")
	}
	entries, ok := arrayValue(verification, "transparency_entries")
	if !ok || len(entries) != 1 {
		return "", errors.New("PEP 740 stable core transparency cardinality")
	}
	entry, ok := entries[0].(map[string]any)
	if !ok {
		return "", errors.New("PEP 740 stable core transparency entry invalid")
	}
	if _, ok := entry["inclusionProof"]; !ok {
		return "", errors.New("PEP 740 stable core inclusion proof absent")
	}
	delete(entry, "inclusionProof")
	core, err := canonicalValue(root)
	if err != nil {
		return "", errors.New("PEP 740 stable core canonicalization invalid")
	}
	return digestBytes(core), nil
}

func parsePEP740Identity(value string) (pep740Identity, error) {
	parts := strings.Split(value, "|")
	if len(parts) != 5 || parts[0] != "PEP740_GITHUB" {
		return pep740Identity{}, errors.New("PEP 740 publisher identity grammar")
	}
	fields := make(map[string]string, 4)
	for _, part := range parts[1:] {
		key, fieldValue, ok := strings.Cut(part, "=")
		if !ok || key == "" || fieldValue == "" || fields[key] != "" {
			return pep740Identity{}, errors.New("PEP 740 publisher identity field")
		}
		fields[key] = fieldValue
	}
	if len(fields) != 4 || fields["repository"] == "" || fields["workflow"] == "" || fields["environment"] == "" || fields["ref"] == "" {
		return pep740Identity{}, errors.New("PEP 740 publisher identity closure")
	}
	return pep740Identity{repository: fields["repository"], workflow: fields["workflow"], environment: fields["environment"], ref: fields["ref"]}, nil
}

func parseSigstoreTrustedRoot(raw []byte) (parsedSigstoreTrust, error) {
	if _, err := canonicalJSON(raw, 4<<20); err != nil {
		return parsedSigstoreTrust{}, errors.New("Sigstore trust root JSON invalid")
	}
	var document sigstoreTrustedRootDocument
	decoder := json.NewDecoder(bytes.NewReader(raw))
	if err := decoder.Decode(&document); err != nil {
		return parsedSigstoreTrust{}, errors.New("Sigstore trust root shape invalid")
	}
	if document.MediaType != "application/vnd.dev.sigstore.trustedroot+json;version=0.1" ||
		len(document.CertificateAuthorities) == 0 || len(document.CTLogs) == 0 || len(document.TLogs) == 0 {
		return parsedSigstoreTrust{}, errors.New("Sigstore trust root closure invalid")
	}
	result := parsedSigstoreTrust{document: document, ctLogs: make(map[string]parsedSigstoreLog), tLogs: make(map[string]parsedSigstoreLog)}
	parseLogs := func(rows []sigstoreLog, destination map[string]parsedSigstoreLog) error {
		for _, row := range rows {
			keyDER, err := base64.StdEncoding.Strict().DecodeString(row.PublicKey.RawBytes)
			if err != nil {
				return errors.New("Sigstore log public key encoding invalid")
			}
			publicKey, err := x509.ParsePKIXPublicKey(keyDER)
			if err != nil {
				return errors.New("Sigstore log public key invalid")
			}
			keyIDRaw, err := base64.StdEncoding.Strict().DecodeString(row.LogID.KeyID)
			if err != nil || len(keyIDRaw) != sha256.Size {
				return errors.New("Sigstore log ID invalid")
			}
			var expectedKeyID []byte
			switch key := publicKey.(type) {
			case *ecdsa.PublicKey:
				keyHash := sha256.Sum256(keyDER)
				expectedKeyID = keyHash[:]
			case ed25519.PublicKey:
				parsedURL, parseErr := url.Parse(row.BaseURL)
				if parseErr != nil || parsedURL.Hostname() == "" {
					return errors.New("Sigstore Ed25519 log URL invalid")
				}
				keyHash := sha256.Sum256(append(append([]byte(parsedURL.Hostname()+"\n"), byte(1)), key...))
				expectedKeyID = keyHash[:]
			default:
				return errors.New("Sigstore log public key type unsupported")
			}
			if !bytes.Equal(expectedKeyID, keyIDRaw) {
				return errors.New("Sigstore log ID does not bind public key")
			}
			start, end, err := parseValidity(row.PublicKey.ValidFor)
			if err != nil || destination[row.LogID.KeyID].keyID != "" {
				return errors.New("Sigstore log validity or uniqueness invalid")
			}
			destination[row.LogID.KeyID] = parsedSigstoreLog{baseURL: row.BaseURL, keyID: row.LogID.KeyID, publicKey: publicKey, start: start, end: end}
		}
		return nil
	}
	if err := parseLogs(document.CTLogs, result.ctLogs); err != nil {
		return parsedSigstoreTrust{}, err
	}
	if err := parseLogs(document.TLogs, result.tLogs); err != nil {
		return parsedSigstoreTrust{}, err
	}
	return result, nil
}

func parseValidity(value sigstoreValidity) (time.Time, time.Time, error) {
	start, err := time.Parse(time.RFC3339Nano, value.Start)
	if err != nil {
		return time.Time{}, time.Time{}, err
	}
	var end time.Time
	if value.End != "" {
		end, err = time.Parse(time.RFC3339Nano, value.End)
		if err != nil || !end.After(start) {
			return time.Time{}, time.Time{}, errors.New("invalid validity end")
		}
	}
	return start, end, nil
}

func jsonInteger(value any) int64 {
	switch item := value.(type) {
	case json.Number:
		result, _ := item.Int64()
		return result
	case float64:
		return int64(item)
	case int:
		return int64(item)
	default:
		return -1
	}
}

func verifyPEP740Subject(statement []byte, filename, expectedDigest string) error {
	root, err := decodeObject(statement)
	if err != nil || exactKeys(root, []string{"_type", "predicate", "predicateType", "subject"}) != nil ||
		stringValue(root, "_type") != "https://in-toto.io/Statement/v1" {
		return errors.New("PEP 740 in-toto statement invalid")
	}
	subjects, ok := arrayValue(root, "subject")
	if !ok || len(subjects) != 1 {
		return errors.New("PEP 740 subject cardinality")
	}
	subject, ok := subjects[0].(map[string]any)
	if !ok || exactKeys(subject, []string{"digest", "name"}) != nil || stringValue(subject, "name") != filename {
		return errors.New("PEP 740 subject filename mismatch")
	}
	digest, ok := mapValue(subject, "digest")
	if !ok || exactKeys(digest, []string{"sha256"}) != nil || stringValue(digest, "sha256") != expectedDigest {
		return errors.New("PEP 740 subject digest mismatch")
	}
	if !validBoundedString(stringValue(root, "predicateType"), 1, 4096) {
		return errors.New("PEP 740 predicate type invalid")
	}
	return nil
}

func verifyRekorTransparencyEntry(entry map[string]any, trust parsedSigstoreTrust, verifyBody func(map[string]any) error) (time.Time, error) {
	if exactKeys(entry, []string{"canonicalizedBody", "inclusionPromise", "inclusionProof", "integratedTime", "kindVersion", "logId", "logIndex"}) != nil {
		return time.Time{}, errors.New("Rekor transparency entry shape invalid")
	}
	kindVersion, kindOK := mapValue(entry, "kindVersion")
	logIDObject, logIDOK := mapValue(entry, "logId")
	inclusionPromise, promiseOK := mapValue(entry, "inclusionPromise")
	inclusionProof, proofOK := mapValue(entry, "inclusionProof")
	if !kindOK || exactKeys(kindVersion, []string{"kind", "version"}) != nil || !validBoundedString(stringValue(kindVersion, "kind"), 1, 96) || !validBoundedString(stringValue(kindVersion, "version"), 1, 32) ||
		!logIDOK || exactKeys(logIDObject, []string{"keyId"}) != nil || !promiseOK || exactKeys(inclusionPromise, []string{"signedEntryTimestamp"}) != nil ||
		!proofOK || exactKeys(inclusionProof, []string{"checkpoint", "hashes", "logIndex", "rootHash", "treeSize"}) != nil {
		return time.Time{}, errors.New("Rekor transparency entry closure invalid")
	}
	logID := stringValue(logIDObject, "keyId")
	trustedLog, ok := trust.tLogs[logID]
	if !ok {
		return time.Time{}, errors.New("Rekor log ID is not pinned")
	}
	integratedSeconds, err := parseUnsignedDecimal(stringValue(entry, "integratedTime"))
	if err != nil || integratedSeconds > uint64(^uint64(0)>>1) {
		return time.Time{}, errors.New("Rekor integrated time invalid")
	}
	integratedTime := time.Unix(int64(integratedSeconds), 0).UTC()
	if integratedTime.Before(trustedLog.start) || (!trustedLog.end.IsZero() && integratedTime.After(trustedLog.end)) {
		return time.Time{}, errors.New("Rekor key outside pinned validity")
	}
	logIndex, err := parseUnsignedDecimal(stringValue(entry, "logIndex"))
	if err != nil {
		return time.Time{}, errors.New("Rekor log index invalid")
	}
	bodyRaw, err := base64.StdEncoding.Strict().DecodeString(stringValue(entry, "canonicalizedBody"))
	if err != nil || len(bodyRaw) == 0 {
		return time.Time{}, errors.New("Rekor canonical body encoding invalid")
	}
	canonicalBody, err := canonicalJSON(bodyRaw, 4<<20)
	if err != nil || !bytes.Equal(canonicalBody, bodyRaw) {
		return time.Time{}, errors.New("Rekor body is not canonical JSON")
	}
	body, err := decodeObject(bodyRaw)
	if err != nil {
		return time.Time{}, errors.New("Rekor body invalid")
	}
	if err := verifyBody(body); err != nil {
		return time.Time{}, err
	}
	logIDRaw, _ := base64.StdEncoding.Strict().DecodeString(logID)
	payload := map[string]any{
		"body": stringValue(entry, "canonicalizedBody"), "integratedTime": integratedSeconds, "logIndex": logIndex,
		"logID": hex.EncodeToString(logIDRaw),
	}
	payloadRaw, err := canonicalValue(payload)
	if err != nil {
		return time.Time{}, err
	}
	setSignature, err := base64.StdEncoding.Strict().DecodeString(stringValue(inclusionPromise, "signedEntryTimestamp"))
	if err != nil || !verifyPublicSignature(trustedLog.publicKey, payloadRaw, setSignature) {
		return time.Time{}, errors.New("Rekor signed entry timestamp invalid")
	}
	proofIndex, err := parseUnsignedDecimal(stringValue(inclusionProof, "logIndex"))
	if err != nil {
		return time.Time{}, errors.New("Rekor inclusion proof index invalid")
	}
	treeSize, err := parseUnsignedDecimal(stringValue(inclusionProof, "treeSize"))
	if err != nil || treeSize == 0 || proofIndex >= treeSize {
		return time.Time{}, errors.New("Rekor inclusion proof tree bounds invalid")
	}
	rootHash, err := base64.StdEncoding.Strict().DecodeString(stringValue(inclusionProof, "rootHash"))
	if err != nil || len(rootHash) != sha256.Size {
		return time.Time{}, errors.New("Rekor inclusion root invalid")
	}
	hashValues, ok := arrayValue(inclusionProof, "hashes")
	if !ok || len(hashValues) > 64 {
		return time.Time{}, errors.New("Rekor inclusion hashes invalid")
	}
	hashes := make([][]byte, len(hashValues))
	for index, rawHash := range hashValues {
		value, ok := rawHash.(string)
		if !ok {
			return time.Time{}, errors.New("Rekor inclusion hash type invalid")
		}
		hashes[index], err = base64.StdEncoding.Strict().DecodeString(value)
		if err != nil || len(hashes[index]) != sha256.Size {
			return time.Time{}, errors.New("Rekor inclusion hash invalid")
		}
	}
	leafHash := rfc6962.DefaultHasher.HashLeaf(bodyRaw)
	if err := proof.VerifyInclusion(rfc6962.DefaultHasher, proofIndex, treeSize, leafHash, hashes, rootHash); err != nil {
		return time.Time{}, errors.New("Rekor inclusion proof invalid")
	}
	checkpoint, ok := mapValue(inclusionProof, "checkpoint")
	if !ok || exactKeys(checkpoint, []string{"envelope"}) != nil || verifyRekorCheckpoint(stringValue(checkpoint, "envelope"), trustedLog, treeSize, rootHash) != nil {
		return time.Time{}, errors.New("Rekor checkpoint invalid")
	}
	return integratedTime, nil
}

func verifyRekorDSSEBody(body map[string]any, leaf *x509.Certificate, statement, signature []byte) error {
	if exactKeys(body, []string{"apiVersion", "kind", "spec"}) != nil || stringValue(body, "apiVersion") != "0.0.1" || stringValue(body, "kind") != "dsse" {
		return errors.New("Rekor DSSE body shape invalid")
	}
	spec, ok := mapValue(body, "spec")
	if !ok || exactKeys(spec, []string{"envelopeHash", "payloadHash", "signatures"}) != nil {
		return errors.New("Rekor DSSE spec invalid")
	}
	payloadHash, payloadOK := mapValue(spec, "payloadHash")
	envelopeHash, envelopeOK := mapValue(spec, "envelopeHash")
	if !payloadOK || !envelopeOK || exactKeys(payloadHash, []string{"algorithm", "value"}) != nil || exactKeys(envelopeHash, []string{"algorithm", "value"}) != nil ||
		stringValue(payloadHash, "algorithm") != "sha256" || stringValue(envelopeHash, "algorithm") != "sha256" {
		return errors.New("Rekor DSSE hash profile invalid")
	}
	payloadDigest := sha256.Sum256(statement)
	if stringValue(payloadHash, "value") != hex.EncodeToString(payloadDigest[:]) {
		return errors.New("Rekor DSSE payload hash mismatch")
	}
	// Rekor hashes the exact original DSSE envelope serialization. PEP 740
	// retains the statement and signature but intentionally does not retain
	// those original serialization bytes. The authenticated Rekor body still
	// binds the payload hash, exact signature, and exact verifier certificate.
	if !isSHA256(stringValue(envelopeHash, "value")) {
		return errors.New("Rekor DSSE envelope hash invalid")
	}
	signatures, ok := arrayValue(spec, "signatures")
	if !ok || len(signatures) != 1 {
		return errors.New("Rekor DSSE signature cardinality")
	}
	row, ok := signatures[0].(map[string]any)
	if !ok || exactKeys(row, []string{"signature", "verifier"}) != nil || stringValue(row, "signature") != base64.StdEncoding.EncodeToString(signature) {
		return errors.New("Rekor DSSE signature binding mismatch")
	}
	verifierPEM, err := base64.StdEncoding.Strict().DecodeString(stringValue(row, "verifier"))
	if err != nil {
		return errors.New("Rekor DSSE verifier encoding invalid")
	}
	block, rest := pem.Decode(verifierPEM)
	if block == nil || len(bytes.TrimSpace(rest)) != 0 {
		return errors.New("Rekor DSSE verifier certificate invalid")
	}
	certificate, err := x509.ParseCertificate(block.Bytes)
	if err != nil || !bytes.Equal(certificate.Raw, leaf.Raw) {
		return errors.New("Rekor DSSE verifier certificate mismatch")
	}
	return nil
}

func parseUnsignedDecimal(value string) (uint64, error) {
	if value == "" || (len(value) > 1 && value[0] == '0') {
		return 0, errors.New("noncanonical decimal")
	}
	return strconv.ParseUint(value, 10, 63)
}

type rekorNoteVerifier struct {
	name      string
	keyHash   uint32
	publicKey any
}

func (verifier rekorNoteVerifier) Name() string    { return verifier.name }
func (verifier rekorNoteVerifier) KeyHash() uint32 { return verifier.keyHash }
func (verifier rekorNoteVerifier) Verify(message, signature []byte) bool {
	return verifyPublicSignature(verifier.publicKey, message, signature)
}

func verifyRekorCheckpoint(envelope string, trustedLog parsedSigstoreLog, treeSize uint64, rootHash []byte) error {
	parsedURL, err := url.Parse(trustedLog.baseURL)
	if err != nil || parsedURL.Hostname() == "" {
		return errors.New("Rekor base URL invalid")
	}
	name := parsedURL.Hostname()
	keyDER, err := x509.MarshalPKIXPublicKey(trustedLog.publicKey)
	if err != nil {
		return err
	}
	keyHashRaw := sha256.Sum256(keyDER)
	verifier := rekorNoteVerifier{name: name, keyHash: binary.BigEndian.Uint32(keyHashRaw[:4]), publicKey: trustedLog.publicKey}
	opened, err := note.Open([]byte(envelope), note.VerifierList(verifier))
	if err != nil || len(opened.Sigs) != 1 || len(opened.UnverifiedSigs) != 0 {
		return errors.New("Rekor checkpoint signature invalid")
	}
	lines := strings.Split(strings.TrimSuffix(opened.Text, "\n"), "\n")
	if len(lines) != 3 {
		return errors.New("Rekor checkpoint text invalid")
	}
	checkpointSize, err := parseUnsignedDecimal(lines[1])
	checkpointRoot, decodeErr := base64.StdEncoding.Strict().DecodeString(lines[2])
	if err != nil || decodeErr != nil || checkpointSize != treeSize || !bytes.Equal(checkpointRoot, rootHash) || !strings.HasPrefix(lines[0], name+" - ") {
		return errors.New("Rekor checkpoint root mismatch")
	}
	return nil
}

func verifySigstoreCertificateChain(leaf *x509.Certificate, authorities []sigstoreCertificateAuthority, verificationTime time.Time) ([][]*x509.Certificate, error) {
	roots := x509.NewCertPool()
	intermediates := x509.NewCertPool()
	for _, authority := range authorities {
		start, end, err := parseValidity(authority.ValidFor)
		if err != nil || verificationTime.Before(start) || (!end.IsZero() && verificationTime.After(end)) {
			continue
		}
		chain := make([]*x509.Certificate, 0, len(authority.CertChain.Certificates))
		for _, encoded := range authority.CertChain.Certificates {
			raw, err := base64.StdEncoding.Strict().DecodeString(encoded.RawBytes)
			if err != nil {
				return nil, errors.New("Fulcio trust certificate encoding invalid")
			}
			certificate, err := x509.ParseCertificate(raw)
			if err != nil || !certificate.IsCA {
				return nil, errors.New("Fulcio trust certificate invalid")
			}
			chain = append(chain, certificate)
		}
		if len(chain) == 0 {
			continue
		}
		root := chain[len(chain)-1]
		if !bytes.Equal(root.RawIssuer, root.RawSubject) || root.CheckSignatureFrom(root) != nil {
			return nil, errors.New("Fulcio root is not self-signed")
		}
		roots.AddCert(root)
		for _, intermediate := range chain[:len(chain)-1] {
			intermediates.AddCert(intermediate)
		}
	}
	if len(roots.Subjects()) == 0 {
		return nil, errors.New("Fulcio trust root unavailable at integrated time")
	}
	chains, err := leaf.Verify(x509.VerifyOptions{
		Roots: roots, Intermediates: intermediates, CurrentTime: verificationTime,
		KeyUsages: []x509.ExtKeyUsage{x509.ExtKeyUsageCodeSigning},
	})
	if err != nil {
		return nil, errors.New("Fulcio certificate chain invalid")
	}
	return chains, nil
}

func verifyPEP740CertificateIdentity(leaf *x509.Certificate, identity pep740Identity) error {
	expected := map[string]string{
		"1.3.6.1.4.1.57264.1.8":  "https://token.actions.githubusercontent.com",
		"1.3.6.1.4.1.57264.1.12": "https://github.com/" + identity.repository,
		"1.3.6.1.4.1.57264.1.14": identity.ref,
		"1.3.6.1.4.1.57264.1.18": "https://github.com/" + identity.repository + "/.github/workflows/" + identity.workflow + "@" + identity.ref,
	}
	for oid, expectedValue := range expected {
		actual, err := certificateExtensionString(leaf, oid)
		if err != nil || actual != expectedValue {
			return fmt.Errorf("PEP 740 certificate identity mismatch at %s", oid)
		}
	}
	expectedURI := expected["1.3.6.1.4.1.57264.1.18"]
	for _, uri := range leaf.URIs {
		if uri.String() == expectedURI {
			return nil
		}
	}
	return errors.New("PEP 740 certificate SAN mismatch")
}

func certificateExtensionString(certificate *x509.Certificate, oidText string) (string, error) {
	var expectedOID asn1.ObjectIdentifier
	for _, component := range strings.Split(oidText, ".") {
		value, err := strconv.Atoi(component)
		if err != nil {
			return "", err
		}
		expectedOID = append(expectedOID, value)
	}
	for _, extension := range certificate.Extensions {
		if !extension.Id.Equal(expectedOID) {
			continue
		}
		var result string
		if _, err := asn1.Unmarshal(extension.Value, &result); err != nil {
			return "", err
		}
		return result, nil
	}
	return "", errors.New("certificate extension absent")
}

func certificateExtensionStringFlexible(certificate *x509.Certificate, oidText string) (string, error) {
	value, err := certificateExtensionString(certificate, oidText)
	if err == nil {
		return value, nil
	}
	var expectedOID asn1.ObjectIdentifier
	for _, component := range strings.Split(oidText, ".") {
		parsed, parseErr := strconv.Atoi(component)
		if parseErr != nil {
			return "", parseErr
		}
		expectedOID = append(expectedOID, parsed)
	}
	for _, extension := range certificate.Extensions {
		if extension.Id.Equal(expectedOID) && len(extension.Value) != 0 && utf8.Valid(extension.Value) {
			return string(extension.Value), nil
		}
	}
	return "", errors.New("certificate extension absent")
}

func verifyFulcioSCT(chains [][]*x509.Certificate, logs map[string]parsedSigstoreLog) error {
	if len(chains) == 0 || len(chains[0]) < 2 {
		return errors.New("Fulcio SCT chain incomplete")
	}
	scts, err := x509util.ParseSCTsFromCertificate(chains[0][0].Raw)
	if err != nil || len(scts) == 0 {
		return errors.New("Fulcio SCT absent")
	}
	for _, sct := range scts {
		logID := base64.StdEncoding.EncodeToString(sct.LogID.KeyID[:])
		trustedLog, ok := logs[logID]
		if !ok {
			continue
		}
		sctTime := time.UnixMilli(int64(sct.Timestamp)).UTC()
		if sctTime.Before(trustedLog.start) || (!trustedLog.end.IsZero() && sctTime.After(trustedLog.end)) {
			continue
		}
		for _, chain := range chains {
			ctChain := make([]*ctx509.Certificate, 0, len(chain))
			validChain := true
			for _, certificate := range chain {
				parsed, parseErr := ctx509.ParseCertificates(certificate.Raw)
				if parseErr != nil || len(parsed) != 1 {
					validChain = false
					break
				}
				ctChain = append(ctChain, parsed[0])
			}
			if validChain && ctutil.VerifySCT(trustedLog.publicKey, ctChain, (*ct.SignedCertificateTimestamp)(sct), true) == nil {
				return nil
			}
		}
	}
	return errors.New("Fulcio CT inclusion invalid")
}

func verifyPublicSignature(publicKey any, message, signature []byte) bool {
	sum := sha256.Sum256(message)
	switch key := publicKey.(type) {
	case *ecdsa.PublicKey:
		return ecdsa.VerifyASN1(key, sum[:], signature)
	case *rsa.PublicKey:
		return rsa.VerifyPKCS1v15(key, crypto.SHA256, sum[:], signature) == nil ||
			rsa.VerifyPSS(key, crypto.SHA256, sum[:], signature, nil) == nil
	case ed25519.PublicKey:
		return ed25519.Verify(key, message, signature)
	default:
		return false
	}
}

func httpTerminalIdentityMismatchError(
	sourceID, objectIDValue string,
	redirectOrdinal, expectedRedirectCount, statusCode int,
	requestURL *url.URL,
) error {
	return fmt.Errorf(
		"HTTP terminal identity mismatch: source_id=%s object_id=%s "+
			"redirect_ordinal=%d expected_redirect_count=%d status=%d terminal=%s",
		sourceID, objectIDValue, redirectOrdinal, expectedRedirectCount, statusCode,
		sanitizedHTTPURLIdentity(requestURL),
	)
}

func sanitizedHTTPURLIdentity(value *url.URL) string {
	if value == nil {
		return "<absent>"
	}
	return value.Scheme + "://" + value.Host + value.EscapedPath()
}

func httpUnlistedRedirectError(
	sourceID, objectIDValue string,
	redirectOrdinal, expectedRedirectCount, statusCode int,
	requestURL, destinationURL *url.URL,
) error {
	return fmt.Errorf(
		"HTTP unlisted redirect: source_id=%s object_id=%s "+
			"redirect_ordinal=%d expected_redirect_count=%d status=%d source=%s destination=%s",
		sourceID, objectIDValue, redirectOrdinal, expectedRedirectCount, statusCode,
		sanitizedHTTPURLIdentity(requestURL), sanitizedHTTPURLIdentity(destinationURL),
	)
}

func httpListedRedirectMismatchError(
	sourceID, objectIDValue string,
	redirectOrdinal, expectedRedirectCount, statusCode int,
	requestURL, destinationURL *url.URL,
	expected map[string]any,
) error {
	return httpListedRedirectMismatchErrorForDecision(
		decisionID, sourceID, objectIDValue, redirectOrdinal, expectedRedirectCount,
		statusCode, requestURL, destinationURL, expected,
	)
}

func httpListedRedirectMismatchErrorForDecision(
	authorityDecisionID, sourceID, objectIDValue string,
	redirectOrdinal, expectedRedirectCount, statusCode int,
	requestURL, destinationURL *url.URL,
	expected map[string]any,
) error {
	queryShape := describeRedirectQueryForDecision(authorityDecisionID, destinationURL)
	signatureQueryDiagnostic := waylandSignatureResponseOverrideQueryDiagnostic(
		sourceID, objectIDValue, redirectOrdinal, expectedRedirectCount, statusCode,
		requestURL, destinationURL,
	)
	return fmt.Errorf(
		"HTTP listed redirect identity mismatch: source_id=%s object_id=%s "+
			"redirect_ordinal=%d expected_redirect_count=%d status=%d "+
			"source=%s destination=%s expected_status=%d expected_source_host=%s "+
			"expected_destination_host=%s expected_destination_path=%s "+
			"destination_userinfo_present=%t destination_fragment_present=%t "+
			"destination_query_present=%t destination_query_profile=%s "+
			"destination_query_pair_count=%d destination_query_key_count=%d "+
			"destination_query_key_set_sha256=%s%s",
		sourceID, objectIDValue, redirectOrdinal, expectedRedirectCount, statusCode,
		sanitizedHTTPURLIdentity(requestURL), sanitizedHTTPURLIdentity(destinationURL),
		mustUint(expected, "status"), stringValue(expected, "source_host"),
		stringValue(expected, "destination_host"), stringValue(expected, "destination_path"),
		destinationURL != nil && destinationURL.User != nil,
		destinationURL != nil && destinationURL.Fragment != "",
		queryShape.present, queryShape.profile, queryShape.pairCount,
		queryShape.keyCount, queryShape.keySetSHA256, signatureQueryDiagnostic,
	)
}

type redirectQueryShape struct {
	present      bool
	profile      string
	pairCount    int
	keyCount     int
	keySetSHA256 string
}

const (
	waylandArchiveObjectStoragePath = "/fdo-gitlab-uploads/%40hashed/89/aa/" +
		"89aa1e580023722db67646e8149eb246c748e180e34a1cf679ab0b41a416d904/" +
		"188c2b7990519dc7c24e3a474a18d3a0/wayland-1.25.0.tar.xz"
	waylandSignatureUploadPath = "/-/project/121/uploads/" +
		"3adc293987ec20e30e523a705a8ddeed/wayland-1.25.0.tar.xz.sig"
	waylandSignatureObjectStoragePath = "/fdo-gitlab-uploads/%40hashed/89/aa/" +
		"89aa1e580023722db67646e8149eb246c748e180e34a1cf679ab0b41a416d904/" +
		"3adc293987ec20e30e523a705a8ddeed/wayland-1.25.0.tar.xz.sig"
	waylandProtocolsUploadPath = "/-/project/2891/uploads/" +
		"7ed597f0cad076a17fe36f8860596f8c/wayland-protocols-1.49.tar.xz"
	waylandProtocolsObjectStoragePath = "/fdo-gitlab-uploads/%40hashed/09/c2/" +
		"09c2a7bba8d858ad8cdcef6f5376da964432a866098797690c22fd25468a560f/" +
		"7ed597f0cad076a17fe36f8860596f8c/wayland-protocols-1.49.tar.xz"
	waylandProtocolsSignatureUploadPath = "/-/project/2891/uploads/" +
		"2eef3050ed35526c58d0d361f7b822b2/wayland-protocols-1.49.tar.xz.sig"
	waylandProtocolsSignatureObjectStoragePath = "/fdo-gitlab-uploads/%40hashed/09/c2/" +
		"09c2a7bba8d858ad8cdcef6f5376da964432a866098797690c22fd25468a560f/" +
		"2eef3050ed35526c58d0d361f7b822b2/wayland-protocols-1.49.tar.xz.sig"
)

func describeRedirectQuery(destinationURL *url.URL) redirectQueryShape {
	return describeRedirectQueryForDecision(decisionID, destinationURL)
}

func describeRedirectQueryForDecision(
	authorityDecisionID string, destinationURL *url.URL,
) redirectQueryShape {
	if destinationURL == nil || destinationURL.RawQuery == "" {
		return redirectQueryShape{profile: "ABSENT", keySetSHA256: "ABSENT"}
	}
	pairs := strings.Split(destinationURL.RawQuery, "&")
	values, err := url.ParseQuery(destinationURL.RawQuery)
	if err != nil {
		return redirectQueryShape{
			present: true, profile: "MALFORMED", pairCount: len(pairs),
			keySetSHA256: "UNAVAILABLE",
		}
	}
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	profile := "OTHER"
	if (authorityDecisionID == decisionID || authorityDecisionID == v61DecisionID || authorityDecisionID == v60DecisionID || authorityDecisionID == v59DecisionID || authorityDecisionID == v58DecisionID || authorityDecisionID == v57DecisionID || authorityDecisionID == v56DecisionID || authorityDecisionID == v55DecisionID || authorityDecisionID == v54DecisionID || authorityDecisionID == v53DecisionID || authorityDecisionID == v52DecisionID || authorityDecisionID == v51DecisionID || authorityDecisionID == v50DecisionID || authorityDecisionID == v49DecisionID) &&
		destinationURL.EscapedPath() == waylandProtocolsObjectStoragePath &&
		validAWSSigV4ResponseOverrideQueryForFilename(
			values, pairs, "wayland-protocols-1.49.tar.xz",
		) {
		profile = "AWS_SIGV4_WAYLAND_PROTOCOLS_RESPONSE_OVERRIDES_V1"
	} else if (authorityDecisionID == decisionID || authorityDecisionID == v61DecisionID || authorityDecisionID == v60DecisionID || authorityDecisionID == v59DecisionID || authorityDecisionID == v58DecisionID || authorityDecisionID == v57DecisionID || authorityDecisionID == v56DecisionID || authorityDecisionID == v55DecisionID || authorityDecisionID == v54DecisionID || authorityDecisionID == v53DecisionID) &&
		destinationURL.EscapedPath() == waylandProtocolsSignatureObjectStoragePath &&
		validAWSSigV4ResponseOverrideQueryForFilenameAndContentType(
			values, pairs, "wayland-protocols-1.49.tar.xz.sig", "application/pgp-signature",
		) {
		profile = "AWS_SIGV4_WAYLAND_PROTOCOLS_SIGNATURE_RESPONSE_OVERRIDES_V1"
	} else if destinationURL.EscapedPath() == waylandSignatureObjectStoragePath &&
		validAWSSigV4SignatureResponseOverrideQuery(
			values, pairs, authorityDecisionID == decisionID || authorityDecisionID == v61DecisionID || authorityDecisionID == v60DecisionID || authorityDecisionID == v59DecisionID || authorityDecisionID == v58DecisionID || authorityDecisionID == v57DecisionID || authorityDecisionID == v56DecisionID || authorityDecisionID == v55DecisionID || authorityDecisionID == v54DecisionID || authorityDecisionID == v53DecisionID || authorityDecisionID == v52DecisionID || authorityDecisionID == v51DecisionID || authorityDecisionID == v50DecisionID || authorityDecisionID == v49DecisionID || authorityDecisionID == v48DecisionID || authorityDecisionID == v47DecisionID || authorityDecisionID == v46DecisionID,
		) {
		profile = "AWS_SIGV4_SIGNATURE_RESPONSE_OVERRIDES_V1"
	} else if validAWSSigV4ResponseOverrideQuery(values, pairs) {
		profile = "AWS_SIGV4_RESPONSE_OVERRIDES_V1"
	} else if validAWSSigV4Query(values, pairs) {
		profile = "AWS_SIGV4_V1"
	}
	return redirectQueryShape{
		present: true, profile: profile, pairCount: len(pairs), keyCount: len(keys),
		keySetSHA256: digestBytes([]byte(strings.Join(keys, "\n"))),
	}
}

func validAWSSigV4Query(values url.Values, pairs []string) bool {
	expectedKeys := []string{
		"X-Amz-Algorithm", "X-Amz-Credential", "X-Amz-Date",
		"X-Amz-Expires", "X-Amz-Signature", "X-Amz-SignedHeaders",
	}
	return validExactQueryKeys(values, pairs, expectedKeys) && validAWSSigV4Fields(values)
}

func validAWSSigV4ResponseOverrideQuery(values url.Values, pairs []string) bool {
	return validAWSSigV4ResponseOverrideQueryForFilename(
		values, pairs, "wayland-1.25.0.tar.xz",
	)
}

func validAWSSigV4SignatureResponseOverrideQuery(
	values url.Values, pairs []string, allowPGPSignature bool,
) bool {
	return validAWSSigV4ResponseOverrideQueryForFilenameAndContentType(
		values, pairs, "wayland-1.25.0.tar.xz.sig", "application/octet-stream",
	) || allowPGPSignature && validAWSSigV4ResponseOverrideQueryForFilenameAndContentType(
		values, pairs, "wayland-1.25.0.tar.xz.sig", "application/pgp-signature",
	)
}

func validAWSSigV4ResponseOverrideQueryForFilename(
	values url.Values, pairs []string, expectedFilename string,
) bool {
	return validAWSSigV4ResponseOverrideQueryForFilenameAndContentType(
		values, pairs, expectedFilename, "",
	)
}

func validAWSSigV4ResponseOverrideQueryForFilenameAndContentType(
	values url.Values, pairs []string, expectedFilename, expectedContentType string,
) bool {
	expectedKeys := []string{
		"X-Amz-Algorithm", "X-Amz-Credential", "X-Amz-Date",
		"X-Amz-Expires", "X-Amz-Signature", "X-Amz-SignedHeaders",
		"response-content-disposition", "response-content-type",
	}
	return validExactQueryKeys(values, pairs, expectedKeys) && validAWSSigV4Fields(values) &&
		validWaylandResponseContentDisposition(
			values.Get("response-content-disposition"), expectedFilename,
		) &&
		func() bool {
			if expectedContentType != "" {
				return values.Get("response-content-type") == expectedContentType
			}
			return validWaylandResponseContentType(values.Get("response-content-type"))
		}()
}

func validExactQueryKeys(values url.Values, pairs, expectedKeys []string) bool {
	if len(pairs) != len(expectedKeys) || len(values) != len(expectedKeys) {
		return false
	}
	expected := make(map[string]struct{}, len(expectedKeys))
	for _, key := range expectedKeys {
		expected[key] = struct{}{}
	}
	seen := make(map[string]struct{}, len(pairs))
	for _, pair := range pairs {
		key, rawValue, ok := strings.Cut(pair, "=")
		if !ok || key == "" || rawValue == "" {
			return false
		}
		if _, ok := expected[key]; !ok {
			return false
		}
		if _, duplicate := seen[key]; duplicate {
			return false
		}
		seen[key] = struct{}{}
	}
	for _, key := range expectedKeys {
		if len(values[key]) != 1 || values.Get(key) == "" {
			return false
		}
	}
	return true
}

func validAWSSigV4Fields(values url.Values) bool {
	if values.Get("X-Amz-Algorithm") != "AWS4-HMAC-SHA256" ||
		values.Get("X-Amz-SignedHeaders") != "host" {
		return false
	}
	amzDate := values.Get("X-Amz-Date")
	if len(amzDate) != len("20060102T150405Z") {
		return false
	}
	if _, err := time.Parse("20060102T150405Z", amzDate); err != nil {
		return false
	}
	expires, err := strconv.ParseUint(values.Get("X-Amz-Expires"), 10, 32)
	if err != nil || expires == 0 || expires > 604800 {
		return false
	}
	signature := values.Get("X-Amz-Signature")
	if !isHexWidth(signature, 64) || signature != strings.ToLower(signature) {
		return false
	}
	credential := strings.Split(values.Get("X-Amz-Credential"), "/")
	if len(credential) != 5 || len(credential[0]) < 16 || len(credential[0]) > 128 ||
		credential[1] != amzDate[:8] || !validAWSSigV4Token(credential[0], false) ||
		!validAWSSigV4Token(credential[2], true) || credential[3] != "s3" ||
		credential[4] != "aws4_request" {
		return false
	}
	return true
}

func validWaylandResponseContentDisposition(value, expectedFilename string) bool {
	if value == "" || len(value) > 256 || strings.ContainsAny(value, "\r\n") {
		return false
	}
	disposition, parameters, err := mime.ParseMediaType(value)
	if err != nil || !strings.EqualFold(disposition, "attachment") || len(parameters) > 1 {
		return false
	}
	filename, hasFilename := parameters["filename"]
	return len(parameters) == 0 || hasFilename && filename == expectedFilename
}

func validWaylandResponseContentType(value string) bool {
	if value == "" || len(value) > 128 || strings.ContainsAny(value, "\r\n") {
		return false
	}
	mediaType, parameters, err := mime.ParseMediaType(value)
	if err != nil || len(parameters) != 0 {
		return false
	}
	return mediaType == "application/octet-stream" || mediaType == "application/x-xz"
}

func waylandSignatureResponseOverrideQueryDiagnostic(
	sourceID, objectIDValue string,
	redirectOrdinal, expectedRedirectCount, statusCode int,
	requestURL, destinationURL *url.URL,
) string {
	if redirectOrdinal != 1 || expectedRedirectCount != 2 || statusCode != http.StatusFound ||
		requestURL == nil || requestURL.Hostname() != "gitlab.freedesktop.org" ||
		destinationURL == nil || destinationURL.Hostname() != "fsn1.your-objectstorage.com" {
		return ""
	}
	waylandSignature := sourceID == "SL-WAYLAND-1_25" &&
		objectIDValue == "SIG-WAYLAND-1_25" &&
		requestURL.EscapedPath() == waylandSignatureUploadPath &&
		destinationURL.EscapedPath() == waylandSignatureObjectStoragePath
	protocolsSignature := sourceID == "SL-WAYLAND-PROTOCOLS-1_49" &&
		objectIDValue == "SIG-WAYLAND-PROTOCOLS-1_49" &&
		requestURL.EscapedPath() == waylandProtocolsSignatureUploadPath &&
		destinationURL.EscapedPath() == waylandProtocolsSignatureObjectStoragePath
	if !waylandSignature && !protocolsSignature {
		return ""
	}
	values, err := url.ParseQuery(destinationURL.RawQuery)
	if err != nil {
		return " destination_query_exact_key_set=false" +
			" destination_query_base_sigv4_profile=MALFORMED" +
			" destination_query_content_disposition_profile=MALFORMED" +
			" destination_query_content_type_profile=MALFORMED"
	}
	pairs := strings.Split(destinationURL.RawQuery, "&")
	expectedKeys := []string{
		"X-Amz-Algorithm", "X-Amz-Credential", "X-Amz-Date",
		"X-Amz-Expires", "X-Amz-Signature", "X-Amz-SignedHeaders",
		"response-content-disposition", "response-content-type",
	}
	baseProfile := "INVALID"
	if validAWSSigV4Fields(values) {
		baseProfile = "VALID"
	}
	return fmt.Sprintf(
		" destination_query_exact_key_set=%t"+
			" destination_query_base_sigv4_profile=%s"+
			" destination_query_content_disposition_profile=%s"+
			" destination_query_content_type_profile=%s",
		validExactQueryKeys(values, pairs, expectedKeys), baseProfile,
		waylandResponseContentDispositionProfile(
			values.Get("response-content-disposition"),
		),
		waylandResponseContentTypeProfile(values.Get("response-content-type")),
	)
}

func waylandResponseContentDispositionProfile(value string) string {
	if value == "" {
		return "ABSENT"
	}
	if len(value) > 256 {
		return "TOO_LONG"
	}
	if strings.ContainsAny(value, "\r\n") {
		return "CONTROL_CHARACTER"
	}
	disposition, parameters, err := mime.ParseMediaType(value)
	if err != nil {
		return "MALFORMED"
	}
	if !strings.EqualFold(disposition, "attachment") {
		return "NON_ATTACHMENT"
	}
	if len(parameters) == 0 {
		return "ATTACHMENT_NO_FILENAME"
	}
	filename, hasFilename := parameters["filename"]
	if len(parameters) != 1 || !hasFilename {
		return "ATTACHMENT_OTHER_PARAMETERS"
	}
	switch filename {
	case "wayland-1.25.0.tar.xz.sig":
		return "ATTACHMENT_SIGNATURE_FILENAME"
	case "wayland-1.25.0.tar.xz":
		return "ATTACHMENT_ARCHIVE_FILENAME"
	case "wayland-protocols-1.49.tar.xz.sig":
		return "ATTACHMENT_PROTOCOLS_SIGNATURE_FILENAME"
	case "wayland-protocols-1.49.tar.xz":
		return "ATTACHMENT_PROTOCOLS_ARCHIVE_FILENAME"
	default:
		return "ATTACHMENT_OTHER_FILENAME"
	}
}

func waylandResponseContentTypeProfile(value string) string {
	if value == "" {
		return "ABSENT"
	}
	if len(value) > 128 {
		return "TOO_LONG"
	}
	if strings.ContainsAny(value, "\r\n") {
		return "CONTROL_CHARACTER"
	}
	mediaType, parameters, err := mime.ParseMediaType(value)
	if err != nil {
		return "MALFORMED"
	}
	if len(parameters) != 0 {
		return "PARAMETERS_PRESENT"
	}
	switch mediaType {
	case "application/octet-stream":
		return "APPLICATION_OCTET_STREAM"
	case "application/x-xz":
		return "APPLICATION_X_XZ"
	case "application/pgp-signature":
		return "APPLICATION_PGP_SIGNATURE"
	default:
		return "OTHER"
	}
}

func validAWSSigV4Token(value string, allowHyphen bool) bool {
	if value == "" || len(value) > 128 {
		return false
	}
	for _, current := range value {
		if current >= 'a' && current <= 'z' || current >= 'A' && current <= 'Z' ||
			current >= '0' && current <= '9' || allowHyphen && current == '-' {
			continue
		}
		return false
	}
	return true
}

func validWaylandObjectStorageRedirectQuery(
	sourceID string, requestURL, location *url.URL, status int,
	expected map[string]any,
) bool {
	return validWaylandObjectStorageRedirectQueryForDecision(
		decisionID, sourceID, requestURL, location, status, expected,
	)
}

func validWaylandObjectStorageRedirectQueryForDecision(
	authorityDecisionID, sourceID string,
	requestURL, location *url.URL, status int,
	expected map[string]any,
) bool {
	if requestURL == nil || location == nil ||
		status != http.StatusFound || requestURL.Hostname() != "gitlab.freedesktop.org" ||
		location.Hostname() != "fsn1.your-objectstorage.com" ||
		stringValue(expected, "source_host") != requestURL.Hostname() ||
		stringValue(expected, "destination_host") != location.Hostname() ||
		stringValue(expected, "destination_path") != location.EscapedPath() {
		return false
	}
	profile := describeRedirectQueryForDecision(authorityDecisionID, location).profile
	if sourceID == "SL-WAYLAND-PROTOCOLS-1_49" {
		archiveQuery := (authorityDecisionID == decisionID || authorityDecisionID == v61DecisionID || authorityDecisionID == v60DecisionID || authorityDecisionID == v59DecisionID || authorityDecisionID == v58DecisionID || authorityDecisionID == v57DecisionID || authorityDecisionID == v56DecisionID || authorityDecisionID == v55DecisionID || authorityDecisionID == v54DecisionID || authorityDecisionID == v53DecisionID || authorityDecisionID == v52DecisionID || authorityDecisionID == v51DecisionID || authorityDecisionID == v50DecisionID || authorityDecisionID == v49DecisionID) &&
			requestURL.EscapedPath() == waylandProtocolsUploadPath &&
			location.EscapedPath() == waylandProtocolsObjectStoragePath &&
			profile == "AWS_SIGV4_WAYLAND_PROTOCOLS_RESPONSE_OVERRIDES_V1"
		signatureQuery := (authorityDecisionID == decisionID || authorityDecisionID == v61DecisionID || authorityDecisionID == v60DecisionID || authorityDecisionID == v59DecisionID || authorityDecisionID == v58DecisionID || authorityDecisionID == v57DecisionID || authorityDecisionID == v56DecisionID || authorityDecisionID == v55DecisionID || authorityDecisionID == v54DecisionID || authorityDecisionID == v53DecisionID) &&
			requestURL.EscapedPath() == waylandProtocolsSignatureUploadPath &&
			location.EscapedPath() == waylandProtocolsSignatureObjectStoragePath &&
			profile == "AWS_SIGV4_WAYLAND_PROTOCOLS_SIGNATURE_RESPONSE_OVERRIDES_V1"
		return archiveQuery || signatureQuery
	}
	if sourceID != "SL-WAYLAND-1_25" {
		return false
	}
	switch location.EscapedPath() {
	case waylandArchiveObjectStoragePath:
		return profile == "AWS_SIGV4_V1" || profile == "AWS_SIGV4_RESPONSE_OVERRIDES_V1"
	case waylandSignatureObjectStoragePath:
		return requestURL.EscapedPath() == waylandSignatureUploadPath &&
			profile == "AWS_SIGV4_SIGNATURE_RESPONSE_OVERRIDES_V1"
	default:
		return false
	}
}

func applySourceCaptureHTTPHeaders(request *http.Request) {
	request.Header.Set("Accept-Encoding", "identity")
	request.Header.Set("User-Agent", sourceCaptureUserAgent)
}

func dssePAE(payloadType string, payload []byte) []byte {
	return []byte("DSSEv1 " + strconv.Itoa(len(payloadType)) + " " + payloadType + " " + strconv.Itoa(len(payload)) + " " + string(payload))
}

func downloadExpected(ctx context.Context, rootFD int, roots *x509.CertPool, authorityDecisionID, sourceID, objectIDValue, kind, origin, urlPath, terminalHost, terminalPath string, boundedComplete bool, expectedBytes uint64, expectedSHA string, redirects []any) (stagedObject, []map[string]any, error) {
	stage, rows, _, _, err := downloadExpectedWithRedirectPolicy(
		ctx, rootFD, roots, authorityDecisionID, sourceID, objectIDValue, kind,
		origin, urlPath, terminalHost, terminalPath, boundedComplete,
		expectedBytes, expectedSHA, redirects, false,
	)
	return stage, rows, err
}

func downloadDerivedDebianSnapshotExpected(
	ctx context.Context, rootFD int, roots *x509.CertPool,
	authorityDecisionID, sourceID, origin, urlPath string,
	expectedBytes uint64, expectedSHA string,
) (stagedObject, []map[string]any, []any, string, error) {
	if authorityDecisionID != decisionID && authorityDecisionID != v61DecisionID && authorityDecisionID != v60DecisionID {
		return stagedObject{}, nil, nil, "", errors.New("derived Debian redirect policy authority mismatch")
	}
	stage, rows, redirects, terminalPath, err := downloadExpectedWithRedirectPolicy(
		ctx, rootFD, roots, authorityDecisionID, sourceID, sourceID, "SOURCE_ARCHIVE",
		origin, urlPath, "snapshot.debian.org", urlPath, false,
		expectedBytes, expectedSHA, nil, true,
	)
	return stage, rows, redirects, terminalPath, err
}

func downloadExpectedWithRedirectPolicy(
	ctx context.Context, rootFD int, roots *x509.CertPool,
	authorityDecisionID, sourceID, objectIDValue, kind, origin, urlPath,
	terminalHost, terminalPath string, boundedComplete bool,
	expectedBytes uint64, expectedSHA string, redirects []any,
	allowDerivedDebianSnapshotRedirect bool,
) (stagedObject, []map[string]any, []any, string, error) {
	currentOrigin, currentPath := origin, urlPath
	realizedRedirects := append([]any(nil), redirects...)
	rows := make([]map[string]any, 0, len(realizedRedirects)+2)
	for redirectOrdinal := 0; ; redirectOrdinal++ {
		identity := &connectionIdentity{}
		transport := &http.Transport{
			Proxy: nil, DisableKeepAlives: true, ForceAttemptHTTP2: false,
			TLSNextProto:          map[string]func(string, *tls.Conn) http.RoundTripper{},
			ResponseHeaderTimeout: 30 * time.Second, TLSHandshakeTimeout: 30 * time.Second,
			MaxResponseHeaderBytes: 1 << 20,
			DialTLSContext: func(dialCtx context.Context, network, address string) (net.Conn, error) {
				return dialTLSOnce(dialCtx, network, address, roots, identity)
			},
		}
		client := &http.Client{Transport: transport, CheckRedirect: func(_ *http.Request, _ []*http.Request) error { return http.ErrUseLastResponse }}
		request, err := http.NewRequestWithContext(ctx, http.MethodGet, currentOrigin+currentPath, nil)
		if err != nil {
			return stagedObject{}, rows, realizedRedirects, terminalPath, err
		}
		applySourceCaptureHTTPHeaders(request)
		response, err := client.Do(request)
		if err != nil {
			transport.CloseIdleConnections()
			return stagedObject{}, rows, realizedRedirects, terminalPath, err
		}
		isRedirect := response.StatusCode >= 300 && response.StatusCode <= 399
		if isRedirect {
			body, readErr := io.ReadAll(io.LimitReader(response.Body, 65537))
			_ = response.Body.Close()
			transport.CloseIdleConnections()
			if readErr != nil || len(body) > 65536 {
				return stagedObject{}, rows, realizedRedirects, terminalPath, errors.New("redirect body size limit")
			}
			rows = append(rows, observationRow(sourceID, redirectOrdinal, identity, response.StatusCode, uint64(len(body)), digestBytes(body)))
			location, locationErr := response.Location()
			if locationErr == nil {
				location = request.URL.ResolveReference(location)
			}
			if redirectOrdinal >= len(realizedRedirects) && allowDerivedDebianSnapshotRedirect &&
				redirectOrdinal == 0 && len(realizedRedirects) == 0 &&
				validateDerivedDebianSnapshotRedirect(request.URL, location, response.StatusCode) {
				redirect := map[string]any{
					"ordinal": json.Number("0"), "status": json.Number("302"),
					"source_host": "snapshot.debian.org", "destination_host": "snapshot.debian.org",
					"destination_path": location.EscapedPath(),
				}
				redirect["row_id"] = objectID("tetra.release.source-redirect-row.v1", redirect, "row_id")
				realizedRedirects = append(realizedRedirects, redirect)
				terminalHost, terminalPath = location.Hostname(), location.EscapedPath()
			}
			if redirectOrdinal >= len(realizedRedirects) {
				if locationErr != nil {
					location = nil
				}
				return stagedObject{}, rows, realizedRedirects, terminalPath, httpUnlistedRedirectError(
					sourceID, objectIDValue, redirectOrdinal, len(realizedRedirects),
					response.StatusCode, request.URL, location,
				)
			}
			expected, ok := realizedRedirects[redirectOrdinal].(map[string]any)
			if !ok || locationErr != nil {
				return stagedObject{}, rows, realizedRedirects, terminalPath, errors.New("redirect identity mismatch")
			}
			if validateRedirectIdentityForDecision(
				authorityDecisionID, sourceID, request.URL, location,
				response.StatusCode, expected,
			) != nil {
				return stagedObject{}, rows, realizedRedirects, terminalPath, httpListedRedirectMismatchErrorForDecision(
					authorityDecisionID, sourceID, objectIDValue, redirectOrdinal, len(realizedRedirects),
					response.StatusCode, request.URL, location, expected,
				)
			}
			currentOrigin, currentPath = location.Scheme+"://"+location.Host, location.EscapedPath()
			if location.RawQuery != "" {
				currentPath += "?" + location.RawQuery
			}
			continue
		}
		if redirectOrdinal != len(realizedRedirects) || response.StatusCode != http.StatusOK {
			_ = response.Body.Close()
			transport.CloseIdleConnections()
			return stagedObject{}, rows, realizedRedirects, terminalPath, httpTerminalIdentityMismatchError(
				sourceID, objectIDValue, redirectOrdinal, len(realizedRedirects), response.StatusCode, request.URL,
			)
		}
		if terminalHost != "" && (request.URL.Hostname() != terminalHost || request.URL.EscapedPath() != terminalPath) {
			_ = response.Body.Close()
			transport.CloseIdleConnections()
			return stagedObject{}, rows, realizedRedirects, terminalPath, errors.New("terminal source identity mismatch")
		}
		var stage stagedObject
		if boundedComplete && (authorityDecisionID == decisionID || authorityDecisionID == v61DecisionID || authorityDecisionID == v60DecisionID || authorityDecisionID == v59DecisionID) &&
			isDynamicPEP740DownloadTuple(
				sourceID, objectIDValue, kind, origin, urlPath, expectedSHA, expectedBytes,
			) {
			stage, err = stageReaderBounded(
				rootFD, response.Body, sourceID, objectIDValue, kind, expectedBytes,
			)
		} else {
			stage, err = stageReader(
				rootFD, response.Body, sourceID, objectIDValue, kind, expectedBytes, expectedSHA,
			)
		}
		_ = response.Body.Close()
		transport.CloseIdleConnections()
		if err != nil {
			return stagedObject{}, rows, realizedRedirects, terminalPath, err
		}
		rows = append(rows, observationRow(sourceID, redirectOrdinal, identity, response.StatusCode, stage.bytes, stage.sha256))
		return stage, rows, realizedRedirects, terminalPath, nil
	}
}

func validateDerivedDebianSnapshotRedirect(
	requestURL, location *url.URL, statusCode int,
) bool {
	if statusCode != http.StatusFound || requestURL == nil || location == nil ||
		requestURL.Scheme != "https" || requestURL.Host != "snapshot.debian.org" ||
		!strings.HasPrefix(requestURL.EscapedPath(), "/archive/debian/") ||
		location.Scheme != "https" || location.Host != "snapshot.debian.org" ||
		location.User != nil || location.RawQuery != "" || location.Fragment != "" {
		return false
	}
	parts := strings.Split(strings.TrimPrefix(location.Path, "/"), "/")
	if len(parts) != 3 || parts[0] != "file" ||
		!isHexWidth(parts[1], 40) || parts[1] != strings.ToLower(parts[1]) ||
		parts[2] != path.Base(requestURL.Path) || parts[2] == "." || parts[2] == "/" {
		return false
	}
	escaped := location.EscapedPath()
	return strings.HasPrefix(escaped, "/file/"+parts[1]+"/") &&
		!strings.Contains(strings.TrimPrefix(escaped, "/file/"+parts[1]+"/"), "/")
}

func downloadSelectedAuthenticationRow(ctx context.Context, rootFD int, roots *x509.CertPool, source sourceModel, object map[string]any) (stagedObject, []map[string]any, error) {
	identity := &connectionIdentity{}
	transport := &http.Transport{
		Proxy: nil, DisableKeepAlives: true, ForceAttemptHTTP2: false,
		TLSNextProto: map[string]func(string, *tls.Conn) http.RoundTripper{}, ResponseHeaderTimeout: 30 * time.Second,
		TLSHandshakeTimeout: 30 * time.Second, MaxResponseHeaderBytes: 1 << 20,
		DialTLSContext: func(dialCtx context.Context, network, address string) (net.Conn, error) {
			return dialTLSOnce(dialCtx, network, address, roots, identity)
		},
	}
	defer transport.CloseIdleConnections()
	origin, urlPath := stringValue(object, "origin"), stringValue(object, "path")
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, origin+urlPath, nil)
	if err != nil {
		return stagedObject{}, nil, err
	}
	applySourceCaptureHTTPHeaders(request)
	request.Header.Set("Accept", "application/json")
	client := &http.Client{Transport: transport, CheckRedirect: func(_ *http.Request, _ []*http.Request) error { return http.ErrUseLastResponse }}
	response, err := client.Do(request)
	if err != nil {
		return stagedObject{}, nil, err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK || request.URL.Scheme != "https" || request.URL.Hostname() != hostFromOrigin(origin) || request.URL.EscapedPath() != urlPath {
		return stagedObject{}, nil, errors.New("selected-row API terminal identity mismatch")
	}
	raw, err := io.ReadAll(io.LimitReader(response.Body, 16<<20+1))
	if err != nil || len(raw) > 16<<20 {
		return stagedObject{}, nil, errors.New("selected-row API response byte limit")
	}
	selected, err := deriveSelectedAuthenticationRow(source, object, raw)
	if err != nil {
		return stagedObject{}, nil, err
	}
	stage, err := stageBytes(rootFD, selected, source.sourceID, stringValue(object, "object_id"), stringValue(object, "kind"))
	if err != nil {
		return stagedObject{}, nil, err
	}
	row := observationRow(source.sourceID, 0, identity, response.StatusCode, uint64(len(raw)), digestBytes(raw))
	return stage, []map[string]any{row}, nil
}

var githubReleaseAssetRedirects = map[string]string{
	"SL-CMAKE-4_3_4":  "/github-production-release-asset/537699/24e5649f-3e31-4ebf-acd5-0fc89cedfe78",
	"SL-MESON-1_11_2": "/github-production-release-asset/19784232/d340b87f-f1d7-4b71-a583-97d14241a1dd",
	"SL-LIBFFI-3_7_1": "/github-production-release-asset/321154/ba67c7b1-b3a0-43a0-95e6-5df5e8a8a4cf",
	"SL-PCRE2-10_47":  "/github-production-release-asset/398251321/87c8a789-7142-45f7-bc0d-54789f44820f",
	"SL-LLVM-22_1_8":  "/github-production-release-asset/75821432/b02c4600-de28-4c0d-b8b9-1f470bd76abe",
}

func validateRedirectIdentity(sourceID string, requestURL, location *url.URL, status int, expected map[string]any) error {
	return validateRedirectIdentityForDecision(
		decisionID, sourceID, requestURL, location, status, expected,
	)
}

func validateRedirectIdentityForDecision(
	authorityDecisionID, sourceID string,
	requestURL, location *url.URL, status int,
	expected map[string]any,
) error {
	if requestURL == nil || location == nil || location.Scheme != "https" || location.User != nil || location.Fragment != "" ||
		int(mustUint(expected, "status")) != status || stringValue(expected, "source_host") != requestURL.Hostname() ||
		stringValue(expected, "destination_host") != location.Hostname() || stringValue(expected, "destination_path") != location.EscapedPath() {
		return errors.New("redirect identity mismatch")
	}
	if location.RawQuery == "" {
		return nil
	}
	if validWaylandObjectStorageRedirectQueryForDecision(
		authorityDecisionID, sourceID, requestURL, location, status, expected,
	) {
		return nil
	}
	allowedPath, allowed := githubReleaseAssetRedirects[sourceID]
	if !allowed || status != http.StatusFound || requestURL.Hostname() != "github.com" ||
		location.Hostname() != "release-assets.githubusercontent.com" || location.EscapedPath() != allowedPath {
		return errors.New("redirect query outside frozen release-asset tuple")
	}
	return nil
}

func downloadDigestBounded(ctx context.Context, rootFD int, roots *x509.CertPool, sourceID, origin, urlPath, terminalHost, expectedSHA string) (stagedObject, []map[string]any, error) {
	identity := &connectionIdentity{}
	transport := &http.Transport{
		Proxy: nil, DisableKeepAlives: true, ForceAttemptHTTP2: false,
		TLSNextProto:          map[string]func(string, *tls.Conn) http.RoundTripper{},
		ResponseHeaderTimeout: 30 * time.Second, TLSHandshakeTimeout: 30 * time.Second,
		MaxResponseHeaderBytes: 1 << 20,
		DialTLSContext: func(dialCtx context.Context, network, address string) (net.Conn, error) {
			return dialTLSOnce(dialCtx, network, address, roots, identity)
		},
	}
	defer transport.CloseIdleConnections()
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, origin+urlPath, nil)
	if err != nil {
		return stagedObject{}, nil, err
	}
	applySourceCaptureHTTPHeaders(request)
	client := &http.Client{
		Transport:     transport,
		CheckRedirect: func(_ *http.Request, _ []*http.Request) error { return http.ErrUseLastResponse },
	}
	response, err := client.Do(request)
	if err != nil {
		return stagedObject{}, nil, err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK || request.URL.Hostname() != terminalHost || request.URL.EscapedPath() != urlPath {
		return stagedObject{}, nil, errors.New("derived HTTP terminal identity mismatch")
	}
	stage, err := stageReaderDigestBounded(rootFD, response.Body, sourceID, sourceID, "SOURCE_ARCHIVE", expectedSHA)
	if err != nil {
		return stagedObject{}, nil, err
	}
	return stage, []map[string]any{observationRow(sourceID, 0, identity, response.StatusCode, stage.bytes, stage.sha256)}, nil
}

func resolveDNSOnce(ctx context.Context, host string, dial func(context.Context, string, string) (net.Conn, error)) ([]string, []string, error) {
	capture := &dnsCapture{}
	resolver := &net.Resolver{
		PreferGo:     true,
		StrictErrors: true,
		Dial: func(dialContext context.Context, network, address string) (net.Conn, error) {
			connection, err := dial(dialContext, network, address)
			if err != nil {
				return nil, err
			}
			wrapped := &dnsCaptureConn{Conn: connection, capture: capture}
			if packet, ok := connection.(net.PacketConn); ok {
				return &dnsCapturePacketConn{dnsCaptureConn: wrapped, packet: packet}, nil
			}
			return wrapped, nil
		},
	}
	resolved, err := resolver.LookupIPAddr(ctx, host)
	if err != nil {
		return nil, nil, err
	}
	capture.mu.Lock()
	packets := make([][]byte, len(capture.packets))
	for index, packet := range capture.packets {
		packets[index] = append([]byte(nil), packet...)
	}
	capture.mu.Unlock()
	cnames, answers, err := parseCapturedDNS(host, packets)
	if err != nil {
		return nil, nil, err
	}
	lookupAnswers := make([]string, 0, len(resolved))
	for _, address := range resolved {
		text, ok := canonicalGlobalIP(address.IP)
		if !ok {
			return nil, nil, fmt.Errorf("DNS answer is not global unicast: %s", address.IP)
		}
		lookupAnswers = append(lookupAnswers, text)
	}
	lookupAnswers = sortedUniqueAddresses(lookupAnswers)
	if len(lookupAnswers) != len(answers) {
		return nil, nil, errors.New("captured DNS answer set differs from resolver result")
	}
	for index := range answers {
		if answers[index] != lookupAnswers[index] {
			return nil, nil, errors.New("captured DNS answer set differs from resolver result")
		}
	}
	return cnames, answers, nil
}

func parseCapturedDNS(host string, packets [][]byte) ([]string, []string, error) {
	aliases := make(map[string]string)
	addresses := make(map[string][]string)
	if len(packets) == 0 {
		return nil, nil, errors.New("DNS response capture absent")
	}
	for _, packet := range packets {
		if err := collectDNSAnswers(packet, aliases, addresses); err != nil {
			return nil, nil, err
		}
	}
	current := canonicalDNSName(host)
	if current == "" {
		return nil, nil, errors.New("DNS input name invalid")
	}
	chain := make([]string, 0)
	visited := map[string]struct{}{current: {}}
	for {
		next, ok := aliases[current]
		if !ok {
			break
		}
		if _, duplicate := visited[next]; duplicate || len(chain) >= 64 {
			return nil, nil, errors.New("DNS CNAME chain invalid")
		}
		visited[next] = struct{}{}
		chain = append(chain, next)
		current = next
	}
	answerSet := sortedUniqueAddresses(addresses[current])
	if len(answerSet) == 0 || len(answerSet) > 64 {
		return nil, nil, errors.New("DNS answer cardinality invalid")
	}
	for _, answer := range answerSet {
		if _, ok := canonicalGlobalIP(net.ParseIP(answer)); !ok {
			return nil, nil, fmt.Errorf("DNS answer is not global unicast: %s", answer)
		}
	}
	return chain, answerSet, nil
}

func collectDNSAnswers(packet []byte, aliases map[string]string, addresses map[string][]string) error {
	if len(packet) < 12 || packet[2]&0x80 == 0 || packet[3]&0x0f != 0 {
		return errors.New("DNS response header invalid")
	}
	questionCount := int(binary.BigEndian.Uint16(packet[4:6]))
	answerCount := int(binary.BigEndian.Uint16(packet[6:8]))
	offset := 12
	for index := 0; index < questionCount; index++ {
		_, next, err := decodeDNSName(packet, offset)
		if err != nil || next+4 > len(packet) {
			return errors.New("DNS question invalid")
		}
		offset = next + 4
	}
	for index := 0; index < answerCount; index++ {
		owner, next, err := decodeDNSName(packet, offset)
		if err != nil || next+10 > len(packet) {
			return errors.New("DNS answer owner invalid")
		}
		recordType := binary.BigEndian.Uint16(packet[next : next+2])
		recordClass := binary.BigEndian.Uint16(packet[next+2 : next+4])
		length := int(binary.BigEndian.Uint16(packet[next+8 : next+10]))
		dataOffset := next + 10
		if recordClass != 1 || length < 0 || dataOffset+length > len(packet) {
			return errors.New("DNS answer body invalid")
		}
		switch recordType {
		case 1:
			if length != net.IPv4len {
				return errors.New("DNS A width invalid")
			}
			addresses[owner] = append(addresses[owner], net.IP(packet[dataOffset:dataOffset+length]).String())
		case 28:
			if length != net.IPv6len {
				return errors.New("DNS AAAA width invalid")
			}
			addresses[owner] = append(addresses[owner], net.IP(packet[dataOffset:dataOffset+length]).String())
		case 5:
			target, targetEnd, targetErr := decodeDNSName(packet, dataOffset)
			if targetErr != nil || targetEnd != dataOffset+length {
				return errors.New("DNS CNAME body invalid")
			}
			if existing, exists := aliases[owner]; exists && existing != target {
				return errors.New("DNS CNAME owner has conflicting targets")
			}
			aliases[owner] = target
		}
		offset = dataOffset + length
	}
	return nil
}

func decodeDNSName(packet []byte, offset int) (string, int, error) {
	labels := make([]string, 0)
	next := -1
	visited := make(map[int]struct{})
	for steps := 0; steps < 128; steps++ {
		if offset < 0 || offset >= len(packet) {
			return "", 0, errors.New("DNS name truncated")
		}
		if _, exists := visited[offset]; exists {
			return "", 0, errors.New("DNS compression loop")
		}
		visited[offset] = struct{}{}
		length := int(packet[offset])
		switch {
		case length&0xc0 == 0xc0:
			if offset+1 >= len(packet) {
				return "", 0, errors.New("DNS compression pointer truncated")
			}
			if next < 0 {
				next = offset + 2
			}
			offset = ((length & 0x3f) << 8) | int(packet[offset+1])
		case length == 0:
			if next < 0 {
				next = offset + 1
			}
			name := canonicalDNSName(strings.Join(labels, "."))
			if name == "" {
				return "", 0, errors.New("DNS canonical name invalid")
			}
			return name, next, nil
		case length > 63 || length&0xc0 != 0 || offset+1+length > len(packet):
			return "", 0, errors.New("DNS label invalid")
		default:
			labels = append(labels, string(packet[offset+1:offset+1+length]))
			offset += 1 + length
		}
	}
	return "", 0, errors.New("DNS name indirection limit")
}

func canonicalDNSName(value string) string {
	value = strings.ToLower(strings.TrimSuffix(value, "."))
	if len(value) == 0 || len(value) > 253 {
		return ""
	}
	for _, label := range strings.Split(value, ".") {
		if len(label) == 0 || len(label) > 63 || label[0] == '-' || label[len(label)-1] == '-' {
			return ""
		}
		for _, character := range []byte(label) {
			if (character < 'a' || character > 'z') && (character < '0' || character > '9') && character != '-' {
				return ""
			}
		}
	}
	return value
}

func canonicalGlobalIP(ip net.IP) (string, bool) {
	if ip == nil || !ip.IsGlobalUnicast() || ip.IsPrivate() || ip.IsLoopback() || ip.IsLinkLocalUnicast() || ip.IsUnspecified() {
		return "", false
	}
	if value := ip.To4(); value != nil {
		return value.String(), true
	}
	value := ip.To16()
	if value == nil {
		return "", false
	}
	return value.String(), true
}

func sortedUniqueAddresses(values []string) []string {
	unique := make(map[string]net.IP)
	for _, value := range values {
		ip := net.ParseIP(value)
		if ip == nil {
			continue
		}
		if ip4 := ip.To4(); ip4 != nil {
			unique[ip4.String()] = append(net.IP(nil), ip4...)
		} else if ip16 := ip.To16(); ip16 != nil {
			unique[ip16.String()] = append(net.IP(nil), ip16...)
		}
	}
	result := make([]string, 0, len(unique))
	for value := range unique {
		result = append(result, value)
	}
	sort.Slice(result, func(left, right int) bool {
		leftIP, rightIP := unique[result[left]], unique[result[right]]
		left4, right4 := leftIP.To4(), rightIP.To4()
		if (left4 != nil) != (right4 != nil) {
			return left4 != nil
		}
		if left4 != nil {
			leftIP, rightIP = left4, right4
		}
		return bytes.Compare(leftIP, rightIP) < 0
	})
	return result
}

func dialTLSOnce(ctx context.Context, network, address string, roots *x509.CertPool, identity *connectionIdentity) (net.Conn, error) {
	host, port, err := net.SplitHostPort(address)
	if err != nil {
		return nil, err
	}
	dialer := &net.Dialer{Timeout: 30 * time.Second}
	cnames, answers, err := resolveDNSOnce(ctx, host, dialer.DialContext)
	if err != nil {
		return nil, err
	}
	selected := answers[0]
	raw, err := (&net.Dialer{Timeout: 30 * time.Second}).DialContext(ctx, network, net.JoinHostPort(selected, port))
	if err != nil {
		return nil, err
	}
	minimum, maximum := tlsVersionBounds(host)
	tlsConn := tls.Client(raw, &tls.Config{MinVersion: minimum, MaxVersion: maximum, RootCAs: roots, ServerName: host})
	if err := tlsConn.HandshakeContext(ctx); err != nil {
		_ = raw.Close()
		return nil, err
	}
	peerHost, _, err := net.SplitHostPort(tlsConn.RemoteAddr().String())
	if err != nil || peerHost != selected {
		_ = tlsConn.Close()
		return nil, errors.New("selected and peer address differ")
	}
	state := tlsConn.ConnectionState()
	if !validTLSState(host, state) || len(state.PeerCertificates) == 0 {
		_ = tlsConn.Close()
		return nil, errors.New("TLS peer identity or cipher policy invalid")
	}
	spki := sha256.Sum256(state.PeerCertificates[0].RawSubjectPublicKeyInfo)
	identity.dnsName, identity.selected, identity.peer = host, selected, peerHost
	identity.tlsVersion, identity.spki = tlsVersionName(state.Version), hex.EncodeToString(spki[:])
	identity.cnames, identity.answers = cnames, answers
	return tlsConn, nil
}

func tlsVersionBounds(host string) (uint16, uint16) {
	if host == "cdn.kernel.org" {
		return tls.VersionTLS12, tls.VersionTLS13
	}
	return tls.VersionTLS13, tls.VersionTLS13
}

func validTLSState(host string, state tls.ConnectionState) bool {
	if state.Version == tls.VersionTLS13 {
		return true
	}
	if host != "cdn.kernel.org" || state.Version != tls.VersionTLS12 {
		return false
	}
	switch state.CipherSuite {
	case tls.TLS_ECDHE_RSA_WITH_AES_128_GCM_SHA256,
		tls.TLS_ECDHE_RSA_WITH_AES_256_GCM_SHA384,
		tls.TLS_ECDHE_RSA_WITH_CHACHA20_POLY1305_SHA256,
		tls.TLS_ECDHE_ECDSA_WITH_AES_128_GCM_SHA256,
		tls.TLS_ECDHE_ECDSA_WITH_AES_256_GCM_SHA384,
		tls.TLS_ECDHE_ECDSA_WITH_CHACHA20_POLY1305_SHA256:
		return true
	default:
		return false
	}
}

func tlsVersionName(version uint16) string {
	if version == tls.VersionTLS12 {
		return "TLS1_2"
	}
	if version == tls.VersionTLS13 {
		return "TLS1_3"
	}
	return "UNKNOWN"
}

func observationRow(sourceID string, redirectOrdinal int, identity *connectionIdentity, status int, size uint64, digest string) map[string]any {
	cnames := make([]any, len(identity.cnames))
	for index, value := range identity.cnames {
		cnames[index] = value
	}
	answers := make([]any, len(identity.answers))
	for index, value := range identity.answers {
		answers[index] = value
	}
	return map[string]any{
		"ordinal": 0, "source_id": sourceID, "attempt": redirectOrdinal,
		"dns_name": identity.dnsName, "cname_count": len(cnames), "cnames": cnames,
		"answer_count": len(answers), "answers": answers, "selected_address": identity.selected,
		"peer_address": identity.peer, "tls_version": identity.tlsVersion,
		"tls_peer_spki_sha256": identity.spki, "http_status": status,
		"redirect_ordinal": redirectOrdinal, "received_bytes": size, "received_sha256": digest,
	}
}

func stageBytes(rootFD int, raw []byte, sourceID, objectIDValue, kind string) (stagedObject, error) {
	return stageReader(rootFD, bytes.NewReader(raw), sourceID, objectIDValue, kind, uint64(len(raw)), digestBytes(raw))
}

func stageReader(rootFD int, reader io.Reader, sourceID, objectIDValue, kind string, expectedBytes uint64, expectedSHA string) (stagedObject, error) {
	fd, err := syscall.Openat(rootFD, ".", oTmpfile|syscall.O_RDWR|syscall.O_CLOEXEC, 0o600)
	if err != nil {
		return stagedObject{}, err
	}
	file := os.NewFile(uintptr(fd), "capture-stage")
	committed := false
	defer func() {
		if !committed {
			_ = file.Close()
		}
	}()
	hasher := sha256.New()
	written, err := io.Copy(io.MultiWriter(file, hasher), io.LimitReader(reader, int64(expectedBytes)+1))
	if err != nil {
		return stagedObject{}, err
	}
	digest := hex.EncodeToString(hasher.Sum(nil))
	if uint64(written) != expectedBytes {
		return stagedObject{}, fmt.Errorf(
			"source artifact size mismatch: source_id=%s object_id=%s expected_bytes=%d received_bytes=%d received_sha256=%s",
			sourceID, objectIDValue, expectedBytes, written, digest,
		)
	}
	if digest != expectedSHA {
		return stagedObject{}, errors.New("source artifact digest mismatch")
	}
	if err := file.Sync(); err != nil {
		return stagedObject{}, err
	}
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		return stagedObject{}, err
	}
	rehash := sha256.New()
	rechecked, err := io.Copy(rehash, io.LimitReader(file, int64(expectedBytes)+1))
	if err != nil || uint64(rechecked) != expectedBytes || hex.EncodeToString(rehash.Sum(nil)) != expectedSHA {
		return stagedObject{}, errors.New("staged source reread mismatch")
	}
	committed = true
	return stagedObject{capturedObject: capturedObject{
		sourceID: sourceID, objectID: objectIDValue, kind: kind,
		relativePath: "sha256/" + digest[:2] + "/" + digest,
		bytes:        expectedBytes, sha256: digest,
	}, file: file}, nil
}

func stageReaderBounded(rootFD int, reader io.Reader, sourceID, objectIDValue, kind string, maximumBytes uint64) (stagedObject, error) {
	if maximumBytes == 0 || maximumBytes > aggregateByteLimit {
		return stagedObject{}, errors.New("bounded source artifact limit invalid")
	}
	fd, err := syscall.Openat(rootFD, ".", oTmpfile|syscall.O_RDWR|syscall.O_CLOEXEC, 0o600)
	if err != nil {
		return stagedObject{}, err
	}
	file := os.NewFile(uintptr(fd), "capture-bounded-stage")
	committed := false
	defer func() {
		if !committed {
			_ = file.Close()
		}
	}()
	hasher := sha256.New()
	written, err := io.Copy(io.MultiWriter(file, hasher), io.LimitReader(reader, int64(maximumBytes)+1))
	if err != nil {
		return stagedObject{}, err
	}
	if written <= 0 {
		return stagedObject{}, errors.New("bounded source artifact is empty")
	}
	if uint64(written) > maximumBytes {
		return stagedObject{}, fmt.Errorf(
			"source artifact exceeds bounded size: source_id=%s object_id=%s maximum_bytes=%d",
			sourceID, objectIDValue, maximumBytes,
		)
	}
	digest := hex.EncodeToString(hasher.Sum(nil))
	if err := file.Sync(); err != nil {
		return stagedObject{}, err
	}
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		return stagedObject{}, err
	}
	rehash := sha256.New()
	rechecked, err := io.Copy(rehash, io.LimitReader(file, written+1))
	if err != nil || rechecked != written || hex.EncodeToString(rehash.Sum(nil)) != digest {
		return stagedObject{}, errors.New("bounded staged source reread mismatch")
	}
	committed = true
	return stagedObject{capturedObject: capturedObject{
		sourceID: sourceID, objectID: objectIDValue, kind: kind,
		relativePath: "sha256/" + digest[:2] + "/" + digest,
		bytes:        uint64(written), sha256: digest,
	}, file: file}, nil
}

func stageReaderDigestBounded(rootFD int, reader io.Reader, sourceID, objectIDValue, kind, expectedSHA string) (stagedObject, error) {
	fd, err := syscall.Openat(rootFD, ".", oTmpfile|syscall.O_RDWR|syscall.O_CLOEXEC, 0o600)
	if err != nil {
		return stagedObject{}, err
	}
	file := os.NewFile(uintptr(fd), "capture-derived-stage")
	committed := false
	defer func() {
		if !committed {
			_ = file.Close()
		}
	}()
	hasher := sha256.New()
	written, err := io.Copy(io.MultiWriter(file, hasher), io.LimitReader(reader, int64(aggregateByteLimit)+1))
	if err != nil || written < 0 || uint64(written) > aggregateByteLimit {
		return stagedObject{}, errors.New("derived source artifact size limit")
	}
	digest := hex.EncodeToString(hasher.Sum(nil))
	if digest != expectedSHA {
		return stagedObject{}, errors.New("derived source artifact digest mismatch")
	}
	if err := file.Sync(); err != nil {
		return stagedObject{}, err
	}
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		return stagedObject{}, err
	}
	committed = true
	return stagedObject{
		capturedObject: capturedObject{
			sourceID: sourceID, objectID: objectIDValue, kind: kind,
			relativePath: "sha256/" + digest[:2] + "/" + digest,
			bytes:        uint64(written), sha256: digest,
		},
		file: file,
	}, nil
}

func closeStages(stages []stagedObject) {
	for _, stage := range stages {
		if stage.file != nil {
			_ = stage.file.Close()
		}
	}
}

func digestBytes(raw []byte) string {
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

func mustUint(value map[string]any, key string) uint64 {
	result, _ := uintValue(value, key, 0, 9007199254740991)
	return result
}

func verifyOpenPGPProfile(source sourceModel, staged []stagedObject, byDigest map[string]int) error {
	var dataObject map[string]any
	signatureObjects := make([]map[string]any, 0)
	var pinnedKeyring bytes.Buffer
	pinnedKeyCount := 0
	for _, object := range source.authenticationObjects {
		kind := stringValue(object, "kind")
		if strings.Contains(kind, "SIGNATURE") {
			signatureObjects = append(signatureObjects, object)
		}
		if strings.Contains(kind, "KEY") && !strings.Contains(kind, "SIGSTORE") {
			pinnedKeyCount++
			stage, ok := stageByDigest(staged, byDigest, stringValue(object, "sha256"))
			if !ok {
				return errors.New("pinned OpenPGP key object absent")
			}
			raw, err := readStage(stage.file, trustByteLimit)
			if err != nil {
				return err
			}
			_, _ = pinnedKeyring.Write(raw)
		}
		if strings.Contains(source.authenticationMode, "SIGNED_CHANNEL_MANIFEST") && strings.Contains(kind, "MANIFEST") {
			dataObject = object
		}
	}
	if dataObject == nil {
		for _, object := range source.authenticationObjects {
			if stringValue(object, "sha256") == source.expectedSHA256 {
				dataObject = object
				break
			}
		}
	}
	if len(signatureObjects) == 0 || dataObject == nil || pinnedKeyCount != 1 || pinnedKeyring.Len() == 0 {
		return errors.New("detached signature or signed object absent")
	}
	dataStage, dataOK := stageByDigest(staged, byDigest, stringValue(dataObject, "sha256"))
	if !dataOK {
		return errors.New("detached signature bytes absent")
	}
	signers := make(map[string]struct{}, len(signatureObjects))
	for _, signatureObject := range signatureObjects {
		signatureStage, signatureOK := stageByDigest(staged, byDigest, stringValue(signatureObject, "sha256"))
		fingerprint := stringValue(signatureObject, "signer_fingerprint")
		if !signatureOK || fingerprint == "" {
			return errors.New("detached signature bytes absent")
		}
		if err := verifyDetachedOpenPGPSource(
			source, dataObject, signatureObject, dataStage.file, signatureStage.file,
			pinnedKeyring.Bytes(), fingerprint,
		); err != nil {
			return fmt.Errorf("source_id=%s: %w", source.sourceID, err)
		}
		signers[fingerprint] = struct{}{}
	}
	if strings.Contains(source.authenticationMode, "THRESHOLD_2") && len(signers) < 2 {
		return errors.New("OpenPGP threshold requires two distinct signers")
	}
	if strings.Contains(source.authenticationMode, "SIGNED_CHANNEL_MANIFEST") {
		manifest, err := readStage(dataStage.file, 2<<20)
		if err != nil || !bytes.Contains(manifest, []byte(source.expectedSHA256)) || !bytes.Contains(manifest, []byte(source.value["filename"].(string))) {
			return errors.New("signed channel manifest omits source identity")
		}
		for _, object := range source.authenticationObjects {
			if strings.Contains(stringValue(object, "kind"), "SIDECAR") {
				stage, ok := stageByDigest(staged, byDigest, stringValue(object, "sha256"))
				if !ok {
					return errors.New("source digest sidecar absent")
				}
				sidecar, err := readStage(stage.file, 4096)
				if err != nil || !bytes.Contains(sidecar, []byte(source.expectedSHA256)) || !bytes.Contains(sidecar, []byte(source.value["filename"].(string))) {
					return errors.New("source digest sidecar mismatch")
				}
			}
		}
	}
	return nil
}

func openPGPSignedPayloadBytes(source sourceModel, dataObject map[string]any) (int64, error) {
	if source.authenticationMode == "OPENPGP_SIGNED_CHANNEL_MANIFEST_PLUS_SOURCE_SHA256_V1" &&
		stringValue(dataObject, "kind") == "MANIFEST" {
		objectBytes, ok := uintValue(dataObject, "bytes", 1, aggregateByteLimit)
		if !ok {
			return 0, errors.New("signed channel manifest byte authority is invalid")
		}
		return int64(objectBytes), nil
	}
	return int64(source.expectedBytes), nil
}

func verifyDetachedOpenPGPSource(source sourceModel, dataObject, signatureObject map[string]any, data, signature *os.File, keyring []byte, requiredFingerprint string) error {
	signatureRaw, err := readStage(signature, 1<<20)
	if err != nil {
		return err
	}
	readerFactory := func() (io.Reader, error) {
		if _, err := data.Seek(0, io.SeekStart); err != nil {
			return nil, err
		}
		return data, nil
	}
	expectedSignedBytes, err := openPGPSignedPayloadBytes(source, dataObject)
	if err != nil {
		return err
	}
	if source.authenticationMode == "OPENPGP_DETACHED_XZ_TAR_KERNEL_V1" {
		if source.sourceID != "SL-LINUX-6_18_38" || source.expectedBytes != 154507736 ||
			source.expectedSHA256 != "ac26e508abd56e9f8b89872b6e10c49fc823bcc70d8068a5d8504c1a7c4ff045" ||
			stringValue(signatureObject, "sha256") != "8a6f5151734c4a4838890c1bb806f66e920343fec0290e54f1ecb781ca04a007" ||
			requiredFingerprint != "647F28654894E3BD457199BE38DBBDC86092693E" {
			return errors.New("Linux XZ signature tuple mismatch")
		}
		expectedSignedBytes = 1609891840
		readerFactory = func() (io.Reader, error) {
			if _, err := data.Seek(0, io.SeekStart); err != nil {
				return nil, err
			}
			reader, err := xz.NewReader(data, 1<<30)
			if err != nil {
				return nil, errors.New("Linux source is not the frozen XZ stream")
			}
			return reader, nil
		}
	}
	return verifyDetachedOpenPGPReader(readerFactory, expectedSignedBytes, signatureRaw, keyring, requiredFingerprint, func(parsed pgpSignature) openPGPAuthorityPolicy {
		allowBinutilsPostExpiry := allowExactBinutilsPostExpirySubkey(
			source, signatureObject, parsed,
		)
		allowGNULegacyPostExpiry := allowExactGNULegacyPostExpiryPrimary(
			source, signatureObject, parsed,
		)
		return openPGPAuthorityPolicy{
			validateAuthority: true,
			allowPrimaryKeyExpiry: allowQEMUPostExpiry(
				source, signatureObject, parsed.creationTime,
			) || allowBinutilsPostExpiry || allowGNULegacyPostExpiry,
			allowSigningSubkeyExpiry: allowBinutilsPostExpiry,
			allowSHA1: allowLegacyGCCSHA1Signature(
				source, signatureObject, parsed,
			),
		}
	})
}

func allowQEMUPostExpiry(source sourceModel, signatureObject map[string]any, creationTime time.Time) bool {
	return source.sourceID == "SL-QEMU-11_0_2" &&
		source.expectedSHA256 == "3745f6ea88e2e87fe0dc838b2b1d4e0a770bf48e01a1d5a186842a1fff76ccf5" &&
		source.authenticationMode == "OPENPGP_DETACHED_EXACT_POST_EXPIRY_V1" &&
		stringValue(signatureObject, "sha256") == "90930d077385f63676da944f9e849767eca75a25657425d7bdae968af7aaf811" &&
		stringValue(signatureObject, "signer_fingerprint") == "CEACC9E15534EBABB82D3FA03353C9CEF108B584" &&
		creationTime.Equal(time.Unix(1782519246, 0).UTC())
}

func allowLegacyGCCSHA1Signature(
	source sourceModel,
	signatureObject map[string]any,
	parsed pgpSignature,
) bool {
	const (
		archiveSHA256   = "50efb4d94c3397aff3b0d61a5abd748b4dd31d9d3f2ab7be05b171d36a510f79"
		signatureSHA256 = "33a851c045ea2ef6f580d82b2abfb1dc75d8b270727800028ca5f40c3b4a4246"
		fingerprint     = "D3A93CAD751C2AF4F8C7AD516C35B99309B5FA62"
		issuerKeyID     = "6C35B99309B5FA62"
	)
	return source.sourceID == "SL-GCC-16_1" &&
		source.expectedBytes == 102456900 &&
		source.expectedSHA256 == archiveSHA256 &&
		source.authenticationMode == "OPENPGP_DETACHED_EXACT_SHA1_LEGACY_V1" &&
		mustUint(signatureObject, "bytes") == 543 &&
		stringValue(signatureObject, "sha256") == signatureSHA256 &&
		stringValue(signatureObject, "signer_fingerprint") == fingerprint &&
		parsed.typeID == 0 && parsed.publicAlgorithm == 1 && parsed.hashAlgorithm == 2 &&
		parsed.creationTime.Equal(time.Unix(1777541050, 0).UTC()) &&
		parsed.issuerKeyID == issuerKeyID &&
		(parsed.issuerFingerprint == "" || parsed.issuerFingerprint == fingerprint)
}

func allowExactGNULegacyPostExpiryPrimary(
	source sourceModel,
	signatureObject map[string]any,
	parsed pgpSignature,
) bool {
	const (
		mode               = "OPENPGP_DETACHED_EXACT_POST_EXPIRY_PRIMARY_V1"
		gmpArchiveSHA256   = "a3c2b80201b89e68616f4ad30bc66aee4927c3ce50e33929ca819d5c43538898"
		gmpSignatureSHA256 = "94def8c1a731854de684689126046ec93589147abd4cd0025f12d741d323aa82"
		gmpPrimary         = "343C2FF0FBEE5EC2EDBEF399F3599FF828C67298"
		mpcArchiveSHA256   = "ab642492f5cf882b74aa0cb730cd410a81edcdbec895183ce930e706c1c759b8"
		mpcSignatureSHA256 = "1e34f97870c82ba4ba3e96e3f134906e3d1a43b88ed52061bf1b44f3b6ed1991"
		mpcPrimary         = "AD17A21EF8AED8F1CC02DBD9F7D5C9BF765C61E3"
	)
	if source.authenticationMode != mode || parsed.typeID != 0 {
		return false
	}
	switch source.sourceID {
	case "SL-GMP-6_3":
		return source.expectedBytes == 2094196 &&
			source.expectedSHA256 == gmpArchiveSHA256 &&
			mustUint(signatureObject, "bytes") == 374 &&
			stringValue(signatureObject, "sha256") == gmpSignatureSHA256 &&
			stringValue(signatureObject, "signer_fingerprint") == gmpPrimary &&
			parsed.publicAlgorithm == 1 && parsed.hashAlgorithm == 10 &&
			parsed.creationTime.Equal(time.Unix(1690719513, 0).UTC()) &&
			parsed.issuerKeyID == "F3599FF828C67298" &&
			parsed.issuerFingerprint == gmpPrimary
	case "SL-MPC-1_3_1":
		return source.expectedBytes == 773573 &&
			source.expectedSHA256 == mpcArchiveSHA256 &&
			mustUint(signatureObject, "bytes") == 119 &&
			stringValue(signatureObject, "sha256") == mpcSignatureSHA256 &&
			stringValue(signatureObject, "signer_fingerprint") == mpcPrimary &&
			parsed.publicAlgorithm == 17 && parsed.hashAlgorithm == 8 &&
			parsed.creationTime.Equal(time.Unix(1671098382, 0).UTC()) &&
			parsed.issuerKeyID == "F7D5C9BF765C61E3" &&
			parsed.issuerFingerprint == mpcPrimary
	default:
		return false
	}
}

func allowExactBinutilsPostExpirySubkey(
	source sourceModel,
	signatureObject map[string]any,
	parsed pgpSignature,
) bool {
	const (
		archiveSHA256     = "e127a709cba24c76de8936cb7083dd768f28cd37eb010492e2f19b71eb1294e4"
		signatureSHA256   = "43d12006876d390ea1644cfecfad56fc71871b884dcc4826a0af1a101f677d30"
		primary           = "5EF3A41171BB77E6110ED2D01F3D03348DB1A3E2"
		issuerFingerprint = "25A6BB88DD9B764C6B5541C2738409F520DF9190"
		issuerKeyID       = "738409F520DF9190"
	)
	return source.sourceID == "SL-BINUTILS-2_46_1" &&
		source.expectedBytes == 28636456 &&
		source.expectedSHA256 == archiveSHA256 &&
		source.authenticationMode == "OPENPGP_DETACHED_EXACT_POST_EXPIRY_SUBKEY_V1" &&
		mustUint(signatureObject, "bytes") == 395 &&
		stringValue(signatureObject, "sha256") == signatureSHA256 &&
		stringValue(signatureObject, "signer_fingerprint") == primary &&
		parsed.typeID == 0 && parsed.publicAlgorithm == 22 && parsed.hashAlgorithm == 10 &&
		parsed.creationTime.Equal(time.Unix(1780958567, 0).UTC()) &&
		parsed.issuerKeyID == issuerKeyID && parsed.issuerFingerprint == issuerFingerprint
}

func stageByDigest(staged []stagedObject, byDigest map[string]int, digest string) (stagedObject, bool) {
	index, ok := byDigest[digest]
	if !ok || index < 0 || index >= len(staged) {
		return stagedObject{}, false
	}
	return staged[index], true
}

func readStage(file *os.File, limit int64) ([]byte, error) {
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		return nil, err
	}
	raw, err := io.ReadAll(io.LimitReader(file, limit+1))
	if err != nil || int64(len(raw)) > limit {
		return nil, errors.New("staged object byte limit")
	}
	return raw, nil
}

type pgpPacket struct {
	tag  int
	body []byte
}

type pgpPublicKey struct {
	fingerprint string
	keyID       string
	algorithm   byte
	rsa         *rsa.PublicKey
	dsa         *dsa.PublicKey
	ed25519     ed25519.PublicKey
}

type pgpSignature struct {
	typeID, publicAlgorithm, hashAlgorithm byte
	hashedPrefix                           []byte
	left                                   []byte
	issuerFingerprint, issuerKeyID         string
	creationTime                           time.Time
	signatureLifetime                      *uint32
	rsa                                    []byte
	dsaR, dsaS                             *big.Int
	edR, edS                               []byte
}

type pgpAuthoritySubkey struct {
	key         *openpgppacket.PublicKey
	bindings    []*openpgppacket.Signature
	revocations []*openpgppacket.Signature
}

type pgpAuthorityEntity struct {
	primary     *openpgppacket.PublicKey
	certs       []*openpgppacket.Signature
	revocations []*openpgppacket.Signature
	subkeys     []*pgpAuthoritySubkey
}

type openPGPAuthorityPolicy struct {
	validateAuthority        bool
	allowPrimaryKeyExpiry    bool
	allowSigningSubkeyExpiry bool
	allowSHA1                bool
}

func validateOpenPGPAuthority(keyring []byte, requiredFingerprint string, detached pgpSignature) error {
	return validateOpenPGPAuthorityWithPolicy(keyring, requiredFingerprint, detached, openPGPAuthorityPolicy{validateAuthority: true})
}

func validateOpenPGPAuthorityWithPolicy(keyring []byte, requiredFingerprint string, detached pgpSignature, policy openPGPAuthorityPolicy) error {
	_, err := resolveOpenPGPAuthoritySigningFingerprint(keyring, requiredFingerprint, detached, policy)
	return err
}

func resolveOpenPGPAuthoritySigningFingerprint(
	keyring []byte,
	requiredFingerprint string,
	detached pgpSignature,
	policy openPGPAuthorityPolicy,
) (string, error) {
	if detached.creationTime.IsZero() {
		return "", errors.New("OpenPGP signature creation time absent")
	}
	if detached.signatureLifetime != nil && *detached.signatureLifetime == 0 {
		return "", errors.New("OpenPGP signature lifetime invalid")
	}
	requiredFingerprint = strings.ToUpper(strings.ReplaceAll(requiredFingerprint, " ", ""))
	if !isHexWidth(strings.ToLower(requiredFingerprint), 40) {
		return "", errors.New("OpenPGP required fingerprint invalid")
	}
	entities, err := parseOpenPGPAuthorities(dearmorPGP(keyring), requiredFingerprint)
	if err != nil {
		return "", err
	}
	for _, entity := range entities {
		primaryFingerprint := strings.ToUpper(hex.EncodeToString(entity.primary.Fingerprint[:]))
		if primaryFingerprint == requiredFingerprint && openPGPKeyMatchesDetached(entity.primary, detached) {
			if err := validateOpenPGPKeyAt(
				entity.primary, entity.certs, entity.revocations, detached.creationTime,
				policy.allowPrimaryKeyExpiry, true,
			); err != nil {
				return "", err
			}
			return primaryFingerprint, nil
		}
		for _, subkey := range entity.subkeys {
			fingerprint := strings.ToUpper(hex.EncodeToString(subkey.key.Fingerprint[:]))
			if (primaryFingerprint != requiredFingerprint && fingerprint != requiredFingerprint) ||
				!openPGPKeyMatchesDetached(subkey.key, detached) {
				continue
			}
			if err := validateOpenPGPKeyAt(
				entity.primary, entity.certs, entity.revocations,
				detached.creationTime, policy.allowPrimaryKeyExpiry, false,
			); err != nil {
				return "", err
			}
			binding := latestOpenPGPSignature(subkey.bindings, detached.creationTime)
			if binding == nil || binding.CreationTime.Before(subkey.key.CreationTime) ||
				(!policy.allowSigningSubkeyExpiry && subkey.key.KeyExpired(binding, detached.creationTime)) {
				return "", errors.New("OpenPGP subkey binding invalid at signing time")
			}
			if binding.FlagsValid && !binding.FlagSign {
				return "", errors.New("OpenPGP subkey is not signing-capable")
			}
			if openPGPRevokedAt(subkey.revocations, detached.creationTime) {
				return "", errors.New("OpenPGP subkey revoked at signing time")
			}
			return fingerprint, nil
		}
	}
	return "", errors.New("OpenPGP signer fingerprint mismatch")
}

func parseOpenPGPAuthorities(
	raw []byte,
	requiredFingerprint string,
) ([]*pgpAuthorityEntity, error) {
	selected, entityCount, err := selectOpenPGPAuthorityEntity(raw, requiredFingerprint)
	if err != nil {
		return nil, err
	}
	if entityCount == 0 {
		return nil, errors.New("OpenPGP authority key absent")
	}
	if len(selected) == 0 {
		return nil, nil
	}
	reader := openpgppacket.NewReader(bytes.NewReader(selected))
	entities := make([]*pgpAuthorityEntity, 0)
	var current *pgpAuthorityEntity
	var currentUser *openpgppacket.UserId
	var currentSubkey *pgpAuthoritySubkey
	for {
		value, err := reader.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("OpenPGP authority packet invalid: %w", err)
		}
		switch packet := value.(type) {
		case *openpgppacket.PublicKey:
			currentUser = nil
			if !packet.IsSubkey {
				current = &pgpAuthorityEntity{primary: packet}
				entities = append(entities, current)
				currentSubkey = nil
				continue
			}
			if current == nil {
				return nil, errors.New("OpenPGP subkey without primary key")
			}
			currentSubkey = &pgpAuthoritySubkey{key: packet}
			current.subkeys = append(current.subkeys, currentSubkey)
		case *openpgppacket.UserId:
			if current == nil {
				return nil, errors.New("OpenPGP user ID without primary key")
			}
			currentUser, currentSubkey = packet, nil
		case *openpgppacket.Signature:
			if current == nil {
				return nil, errors.New("OpenPGP authority signature without key")
			}
			switch packet.SigType {
			case openpgppacket.SigTypeGenericCert, openpgppacket.SigTypePersonaCert,
				openpgppacket.SigTypeCasualCert, openpgppacket.SigTypePositiveCert:
				if currentUser != nil && current.primary.VerifyUserIdSignature(currentUser.Id, current.primary, packet) == nil {
					current.certs = append(current.certs, packet)
				}
			case openpgppacket.SigTypeKeyRevocation:
				if current.primary.VerifyRevocationSignature(packet) != nil {
					return nil, errors.New("OpenPGP key revocation signature invalid")
				}
				current.revocations = append(current.revocations, packet)
			case openpgppacket.SigTypeSubkeyBinding:
				if currentSubkey == nil || current.primary.VerifyKeySignature(currentSubkey.key, packet) != nil {
					return nil, errors.New("OpenPGP subkey binding signature invalid")
				}
				currentSubkey.bindings = append(currentSubkey.bindings, packet)
			case openpgppacket.SigTypeSubkeyRevocation:
				if currentSubkey == nil || current.primary.VerifyKeySignature(currentSubkey.key, packet) != nil {
					return nil, errors.New("OpenPGP subkey revocation signature invalid")
				}
				currentSubkey.revocations = append(currentSubkey.revocations, packet)
			}
		}
	}
	return entities, nil
}

func selectOpenPGPAuthorityEntity(raw []byte, requiredFingerprint string) ([]byte, int, error) {
	const publicKeyPacketTag = 6

	reader := openpgppacket.NewOpaqueReader(bytes.NewReader(raw))
	var current []*openpgppacket.OpaquePacket
	var selected []byte
	entityCount := 0
	flush := func() error {
		if len(current) == 0 {
			return nil
		}
		entityCount++
		matches := false
		for _, opaque := range current {
			parsed, err := opaque.Parse()
			if err != nil {
				continue
			}
			key, ok := parsed.(*openpgppacket.PublicKey)
			if !ok {
				continue
			}
			fingerprint := strings.ToUpper(hex.EncodeToString(key.Fingerprint[:]))
			if fingerprint == requiredFingerprint {
				matches = true
				break
			}
		}
		if !matches {
			return nil
		}
		if selected != nil {
			return errors.New("OpenPGP authority fingerprint is ambiguous")
		}
		var serialized bytes.Buffer
		for _, opaque := range current {
			if err := opaque.Serialize(&serialized); err != nil {
				return fmt.Errorf("OpenPGP authority packet serialization failed: %w", err)
			}
		}
		selected = serialized.Bytes()
		return nil
	}
	for {
		opaque, err := reader.Next()
		if errors.Is(err, io.EOF) {
			if err := flush(); err != nil {
				return nil, 0, err
			}
			break
		}
		if err != nil {
			return nil, 0, fmt.Errorf("OpenPGP authority packet invalid: %w", err)
		}
		if opaque.Tag == publicKeyPacketTag {
			if err := flush(); err != nil {
				return nil, 0, err
			}
			current = current[:0]
		}
		if current != nil || opaque.Tag == publicKeyPacketTag {
			current = append(current, opaque)
		}
	}
	return selected, entityCount, nil
}

func validateOpenPGPKeyAt(
	key *openpgppacket.PublicKey,
	certs, revocations []*openpgppacket.Signature,
	signingTime time.Time,
	allowExpiry bool,
	requireSigningCapability bool,
) error {
	if signingTime.Before(key.CreationTime) {
		return errors.New("OpenPGP signature predates signing key")
	}
	cert := latestOpenPGPSignature(certs, signingTime)
	if cert == nil || !allowExpiry && key.KeyExpired(cert, signingTime) {
		return errors.New("OpenPGP primary key certification invalid at signing time")
	}
	if requireSigningCapability && cert.FlagsValid && !cert.FlagSign {
		return errors.New("OpenPGP primary key is not signing-capable")
	}
	if openPGPRevokedAt(revocations, signingTime) {
		return errors.New("OpenPGP primary key revoked at signing time")
	}
	return nil
}

func latestOpenPGPSignature(signatures []*openpgppacket.Signature, at time.Time) *openpgppacket.Signature {
	var latest *openpgppacket.Signature
	for _, signature := range signatures {
		if signature.CreationTime.After(at) || latest != nil && !signature.CreationTime.After(latest.CreationTime) {
			continue
		}
		latest = signature
	}
	return latest
}

func openPGPRevokedAt(revocations []*openpgppacket.Signature, at time.Time) bool {
	for _, revocation := range revocations {
		if !revocation.CreationTime.After(at) {
			return true
		}
	}
	return false
}

func openPGPKeyMatchesDetached(key *openpgppacket.PublicKey, detached pgpSignature) bool {
	if detached.issuerKeyID != "" && fmt.Sprintf("%016X", key.KeyId) != detached.issuerKeyID {
		return false
	}
	if detached.issuerFingerprint != "" && strings.ToUpper(hex.EncodeToString(key.Fingerprint[:])) != detached.issuerFingerprint {
		return false
	}
	return true
}

func verifyDetachedOpenPGP(data, signature *os.File, keyring []byte, requiredFingerprint string) error {
	signatureRaw, err := readStage(signature, 1<<20)
	if err != nil {
		return err
	}
	stat, err := data.Stat()
	if err != nil {
		return err
	}
	return verifyDetachedOpenPGPReader(func() (io.Reader, error) {
		if _, err := data.Seek(0, io.SeekStart); err != nil {
			return nil, err
		}
		return data, nil
	}, stat.Size(), signatureRaw, keyring, requiredFingerprint, func(pgpSignature) openPGPAuthorityPolicy {
		return openPGPAuthorityPolicy{validateAuthority: true}
	})
}

func verifyDetachedOpenPGPBytes(dataRaw, signatureRaw, keyring []byte, requiredFingerprint string) error {
	return verifyDetachedOpenPGPBytesWithPolicy(dataRaw, signatureRaw, keyring, requiredFingerprint, true)
}

func verifyDetachedOpenPGPBytesWithPolicy(dataRaw, signatureRaw, keyring []byte, requiredFingerprint string, validateAuthority bool) error {
	return verifyDetachedOpenPGPReader(func() (io.Reader, error) {
		return bytes.NewReader(dataRaw), nil
	}, int64(len(dataRaw)), signatureRaw, keyring, requiredFingerprint, func(pgpSignature) openPGPAuthorityPolicy {
		return openPGPAuthorityPolicy{validateAuthority: validateAuthority}
	})
}

func verifyDetachedOpenPGPReader(readerFactory func() (io.Reader, error), expectedBytes int64, signatureRaw, keyring []byte, requiredFingerprint string, policyForSignature func(pgpSignature) openPGPAuthorityPolicy) error {
	signaturePackets, err := parsePGPPackets(dearmorPGP(signatureRaw))
	if err != nil {
		return err
	}
	var lastErr error
	for _, packet := range signaturePackets {
		if packet.tag != 2 {
			continue
		}
		parsedSignature, parseErr := parsePGPSignature(packet.body)
		if parseErr != nil {
			lastErr = parseErr
			continue
		}
		policy := policyForSignature(parsedSignature)
		if parsedSignature.hashAlgorithm == 2 && !policy.allowSHA1 {
			lastErr = errors.New("OpenPGP SHA-1 signature forbidden")
			continue
		}
		signingFingerprint := strings.ToUpper(strings.ReplaceAll(requiredFingerprint, " ", ""))
		if policy.validateAuthority {
			var authorityErr error
			signingFingerprint, authorityErr = resolveOpenPGPAuthoritySigningFingerprint(
				keyring, requiredFingerprint, parsedSignature, policy,
			)
			if authorityErr != nil {
				lastErr = authorityErr
				continue
			}
		}
		reader, readerErr := readerFactory()
		if readerErr != nil {
			return readerErr
		}
		verifyErr := verifyParsedOpenPGPReader(
			reader, expectedBytes, keyring, signingFingerprint, parsedSignature,
		)
		if verifyErr != nil {
			lastErr = verifyErr
			continue
		}
		return nil
	}
	if lastErr != nil {
		return lastErr
	}
	return errors.New("OpenPGP signature packet absent")
}

func verifyParsedOpenPGP(dataRaw, keyring []byte, requiredFingerprint string, parsedSignature pgpSignature) error {
	return verifyParsedOpenPGPReader(bytes.NewReader(dataRaw), int64(len(dataRaw)), keyring, requiredFingerprint, parsedSignature)
}

func verifyParsedOpenPGPReader(data io.Reader, expectedBytes int64, keyring []byte, requiredFingerprint string, parsedSignature pgpSignature) error {
	keyPackets, err := parsePGPPackets(dearmorPGP(keyring))
	if err != nil {
		return err
	}
	keys := make([]pgpPublicKey, 0)
	for _, packet := range keyPackets {
		if packet.tag != 6 && packet.tag != 14 {
			continue
		}
		key, keyErr := parsePGPPublicKey(packet.body)
		if keyErr == nil {
			keys = append(keys, key)
		}
	}
	if len(keys) == 0 {
		return errors.New("OpenPGP public key absent")
	}
	requiredFingerprint = strings.ToUpper(strings.ReplaceAll(requiredFingerprint, " ", ""))
	var selected *pgpPublicKey
	for index := range keys {
		key := &keys[index]
		if requiredFingerprint != "" && key.fingerprint != requiredFingerprint {
			continue
		}
		if parsedSignature.issuerFingerprint != "" && key.fingerprint != parsedSignature.issuerFingerprint {
			continue
		}
		if parsedSignature.issuerKeyID != "" && key.keyID != parsedSignature.issuerKeyID {
			continue
		}
		selected = key
		break
	}
	if selected == nil {
		return errors.New("OpenPGP signer fingerprint mismatch")
	}
	hashID, hasher, err := pgpHasher(parsedSignature.hashAlgorithm)
	if err != nil {
		return err
	}
	limited := &io.LimitedReader{R: data, N: expectedBytes + 1}
	if parsedSignature.typeID == 0x01 {
		if err := hashCanonicalText(hasher, limited); err != nil {
			return err
		}
	} else if parsedSignature.typeID == 0x00 {
		if _, err := io.Copy(hasher, limited); err != nil {
			return err
		}
	} else {
		return errors.New("OpenPGP signature type unsupported")
	}
	consumed := expectedBytes + 1 - limited.N
	if consumed != expectedBytes {
		return fmt.Errorf(
			"OpenPGP signed payload size mismatch: consumed=%d expected=%d",
			consumed, expectedBytes,
		)
	}
	_, _ = hasher.Write(parsedSignature.hashedPrefix)
	_, _ = hasher.Write([]byte{0x04, 0xff, byte(len(parsedSignature.hashedPrefix) >> 24), byte(len(parsedSignature.hashedPrefix) >> 16), byte(len(parsedSignature.hashedPrefix) >> 8), byte(len(parsedSignature.hashedPrefix))})
	digest := hasher.Sum(nil)
	if len(parsedSignature.left) != 2 || !bytes.Equal(digest[:2], parsedSignature.left) {
		return errors.New("OpenPGP hash prefix mismatch")
	}
	switch parsedSignature.publicAlgorithm {
	case 1, 2, 3:
		if selected.rsa == nil {
			return errors.New("OpenPGP RSA key mismatch")
		}
		signatureBytes := make([]byte, (selected.rsa.N.BitLen()+7)/8)
		if len(parsedSignature.rsa) > len(signatureBytes) {
			return errors.New("OpenPGP RSA signature width")
		}
		copy(signatureBytes[len(signatureBytes)-len(parsedSignature.rsa):], parsedSignature.rsa)
		if err := rsa.VerifyPKCS1v15(selected.rsa, hashID, digest, signatureBytes); err != nil {
			return errors.New("OpenPGP RSA signature invalid")
		}
	case 17:
		if selected.dsa == nil || parsedSignature.dsaR == nil || parsedSignature.dsaS == nil || !dsa.Verify(selected.dsa, digest, parsedSignature.dsaR, parsedSignature.dsaS) {
			return errors.New("OpenPGP DSA signature invalid")
		}
	case 22:
		if len(selected.ed25519) != ed25519.PublicKeySize || len(parsedSignature.edR) != 32 || len(parsedSignature.edS) != 32 ||
			!ed25519.Verify(selected.ed25519, digest, append(append([]byte(nil), parsedSignature.edR...), parsedSignature.edS...)) {
			return errors.New("OpenPGP Ed25519 signature invalid")
		}
	default:
		return errors.New("OpenPGP public-key algorithm unsupported")
	}
	return nil
}

func verifyDebianSignedIndex(source sourceModel, staged []stagedObject, byDigest map[string]int, keyring []byte) error {
	var inRelease []byte
	indexCount := 0
	inReleaseCount := 0
	keyringCount := 0
	expectedSigners := debianSignerOne + "+" + debianSignerTwo
	if len(source.authenticationObjects) != 3 {
		return errors.New("Debian signed-index authentication closure cardinality")
	}
	for _, object := range source.authenticationObjects {
		stage, ok := stageByDigest(staged, byDigest, stringValue(object, "sha256"))
		if !ok || stage.bytes != mustUint(object, "bytes") {
			return errors.New("Debian authentication object absent")
		}
		switch stringValue(object, "kind") {
		case "SOURCE_INDEX":
			indexCount++
			if stage.bytes != source.expectedBytes || stage.sha256 != source.expectedSHA256 || stringValue(object, "signer_fingerprint") != "" {
				return errors.New("Debian source-index authentication object mismatch")
			}
		case "SIGNED_INDEX":
			inReleaseCount++
			if stage.bytes != frozenInReleaseLen || stage.sha256 != frozenInReleaseSHA ||
				stringValue(object, "object_id") != "AUTH-DEBIAN-BOOKWORM-INRELEASE" ||
				stringValue(object, "signer_fingerprint") != expectedSigners {
				return errors.New("Debian InRelease identity mismatch")
			}
			if inRelease == nil {
				var err error
				inRelease, err = readStage(stage.file, 2<<20)
				if err != nil {
					return err
				}
			}
		case "KEYRING":
			keyringCount++
			if stage.bytes != frozenDebianKeyLen || stage.sha256 != frozenDebianKeySHA ||
				stringValue(object, "object_id") != "AUTH-DEBIAN-ARCHIVE-KEYRING" ||
				stringValue(object, "signer_fingerprint") != expectedSigners {
				return errors.New("Debian keyring identity mismatch")
			}
		default:
			return errors.New("Debian signed-index authentication object kind invalid")
		}
	}
	if indexCount != 1 || inReleaseCount != 1 || keyringCount != 1 || len(inRelease) == 0 ||
		len(keyring) != frozenDebianKeyLen || digestBytes(keyring) != frozenDebianKeySHA ||
		len(source.authenticationObjects) != 3 {
		return errors.New("Debian signed-index threshold closure invalid")
	}
	block, _ := clearsign.Decode(inRelease)
	if block == nil || block.ArmoredSignature == nil {
		return errors.New("Debian InRelease clearsign envelope invalid")
	}
	signatureRaw, err := io.ReadAll(io.LimitReader(block.ArmoredSignature.Body, 1<<20))
	if err != nil {
		return err
	}
	for _, fingerprint := range []string{debianSignerOne, debianSignerTwo} {
		if err := verifyDetachedOpenPGPBytesWithPolicy(block.Bytes, signatureRaw, keyring, fingerprint, false); err != nil {
			return err
		}
	}
	const signedRoot = "/archive/debian/20260715T000000Z/dists/bookworm/"
	logicalPath, ok := strings.CutPrefix(source.path, signedRoot)
	if !ok || logicalPath == "" || strings.HasPrefix(logicalPath, "/") {
		return errors.New("Debian source path outside signed snapshot root")
	}
	if !signedIndexContainsSHA256Tuple(block.Bytes, source.expectedSHA256, source.expectedBytes, logicalPath) {
		return errors.New("Debian signed index omits source identity")
	}
	return nil
}

func signedIndexContainsSHA256Tuple(signed []byte, digest string, size uint64, path string) bool {
	inSHA256 := false
	matches := 0
	for _, line := range strings.Split(string(signed), "\n") {
		line = strings.TrimSuffix(line, "\r")
		if line == "SHA256:" {
			inSHA256 = true
			continue
		}
		if inSHA256 && line != "" && line[0] != ' ' {
			inSHA256 = false
		}
		if !inSHA256 {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) == 3 && fields[0] == digest && fields[1] == strconv.FormatUint(size, 10) && fields[2] == path {
			matches++
		}
	}
	return matches == 1
}

func dearmorPGP(raw []byte) []byte {
	text := string(raw)
	begin := strings.Index(text, "-----BEGIN PGP ")
	if begin < 0 {
		return raw
	}
	lines := strings.Split(text[begin:], "\n")
	inBody := false
	var encoded strings.Builder
	for _, line := range lines[1:] {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "-----END PGP ") {
			break
		}
		if !inBody {
			if line == "" {
				inBody = true
			}
			continue
		}
		if line == "" || strings.HasPrefix(line, "=") {
			continue
		}
		encoded.WriteString(line)
	}
	decoded, err := base64.StdEncoding.DecodeString(encoded.String())
	if err != nil {
		return nil
	}
	return decoded
}

func parsePGPPackets(raw []byte) ([]pgpPacket, error) {
	packets := make([]pgpPacket, 0)
	for offset := 0; offset < len(raw); {
		header := raw[offset]
		offset++
		if header&0x80 == 0 {
			return nil, errors.New("OpenPGP packet header invalid")
		}
		tag := 0
		var body []byte
		if header&0x40 != 0 {
			tag = int(header & 0x3f)
			var err error
			body, offset, err = readPGPNewBody(raw, offset)
			if err != nil {
				return nil, err
			}
		} else {
			tag = int((header >> 2) & 0x0f)
			lengthType := header & 0x03
			lengthBytes := 1 << lengthType
			if lengthType == 3 {
				body = append([]byte(nil), raw[offset:]...)
				offset = len(raw)
			} else {
				if offset+lengthBytes > len(raw) {
					return nil, errors.New("OpenPGP packet length truncated")
				}
				length := 0
				for _, value := range raw[offset : offset+lengthBytes] {
					length = length<<8 | int(value)
				}
				offset += lengthBytes
				if length < 0 || offset+length > len(raw) {
					return nil, errors.New("OpenPGP packet body truncated")
				}
				body = append([]byte(nil), raw[offset:offset+length]...)
				offset += length
			}
		}
		packets = append(packets, pgpPacket{tag: tag, body: body})
	}
	return packets, nil
}

func readPGPNewBody(raw []byte, offset int) ([]byte, int, error) {
	result := make([]byte, 0)
	for {
		if offset >= len(raw) {
			return nil, offset, errors.New("OpenPGP new length absent")
		}
		first := raw[offset]
		offset++
		length, partial := 0, false
		switch {
		case first < 192:
			length = int(first)
		case first <= 223:
			if offset >= len(raw) {
				return nil, offset, errors.New("OpenPGP two-octet length truncated")
			}
			length = (int(first)-192)<<8 + int(raw[offset]) + 192
			offset++
		case first == 255:
			if offset+4 > len(raw) {
				return nil, offset, errors.New("OpenPGP five-octet length truncated")
			}
			length = int(binary.BigEndian.Uint32(raw[offset : offset+4]))
			offset += 4
		default:
			length = 1 << (first & 0x1f)
			partial = true
		}
		if length < 0 || offset+length > len(raw) {
			return nil, offset, errors.New("OpenPGP partial body truncated")
		}
		result = append(result, raw[offset:offset+length]...)
		offset += length
		if !partial {
			return result, offset, nil
		}
	}
}

func parsePGPPublicKey(body []byte) (pgpPublicKey, error) {
	if len(body) < 6 || body[0] != 4 || len(body) > 65535 {
		return pgpPublicKey{}, errors.New("OpenPGP v4 public key required")
	}
	fingerprintPreimage := append([]byte{0x99, byte(len(body) >> 8), byte(len(body))}, body...)
	fingerprintBytes := sha1.Sum(fingerprintPreimage)
	fingerprint := strings.ToUpper(hex.EncodeToString(fingerprintBytes[:]))
	key := pgpPublicKey{fingerprint: fingerprint, keyID: fingerprint[len(fingerprint)-16:], algorithm: body[5]}
	offset := 6
	switch body[5] {
	case 1, 2, 3:
		n, next, err := readMPI(body, offset)
		if err != nil {
			return pgpPublicKey{}, err
		}
		e, _, err := readMPI(body, next)
		if err != nil || !e.IsInt64() || e.Int64() < 3 {
			return pgpPublicKey{}, errors.New("OpenPGP RSA exponent invalid")
		}
		key.rsa = &rsa.PublicKey{N: n, E: int(e.Int64())}
	case 17:
		p, next, err := readMPI(body, offset)
		if err != nil {
			return pgpPublicKey{}, err
		}
		q, next, err := readMPI(body, next)
		if err != nil {
			return pgpPublicKey{}, err
		}
		g, next, err := readMPI(body, next)
		if err != nil {
			return pgpPublicKey{}, err
		}
		y, _, err := readMPI(body, next)
		if err != nil {
			return pgpPublicKey{}, err
		}
		key.dsa = &dsa.PublicKey{Parameters: dsa.Parameters{P: p, Q: q, G: g}, Y: y}
	case 22:
		if offset >= len(body) {
			return pgpPublicKey{}, errors.New("OpenPGP Ed25519 OID absent")
		}
		oidLength := int(body[offset])
		offset++
		if oidLength != 9 || offset+oidLength > len(body) || hex.EncodeToString(body[offset:offset+oidLength]) != "2b06010401da470f01" {
			return pgpPublicKey{}, errors.New("OpenPGP Ed25519 curve invalid")
		}
		offset += oidLength
		point, end, err := readMPI(body, offset)
		if err != nil || end != len(body) {
			return pgpPublicKey{}, errors.New("OpenPGP Ed25519 point invalid")
		}
		pointBytes := point.Bytes()
		if len(pointBytes) != 33 || pointBytes[0] != 0x40 {
			return pgpPublicKey{}, errors.New("OpenPGP Ed25519 point encoding invalid")
		}
		key.ed25519 = append(ed25519.PublicKey(nil), pointBytes[1:]...)
	default:
		return pgpPublicKey{}, errors.New("OpenPGP key algorithm unsupported")
	}
	return key, nil
}

func parsePGPSignature(body []byte) (pgpSignature, error) {
	if len(body) < 10 || body[0] != 4 {
		return pgpSignature{}, errors.New("OpenPGP v4 signature required")
	}
	hashedLength := int(binary.BigEndian.Uint16(body[4:6]))
	if 6+hashedLength+2 > len(body) {
		return pgpSignature{}, errors.New("OpenPGP hashed subpackets truncated")
	}
	result := pgpSignature{typeID: body[1], publicAlgorithm: body[2], hashAlgorithm: body[3], hashedPrefix: append([]byte(nil), body[:6+hashedLength]...)}
	if err := parsePGPSubpackets(body[6:6+hashedLength], true, &result); err != nil {
		return pgpSignature{}, err
	}
	offset := 6 + hashedLength
	unhashedLength := int(binary.BigEndian.Uint16(body[offset : offset+2]))
	offset += 2
	if offset+unhashedLength+2 > len(body) {
		return pgpSignature{}, errors.New("OpenPGP unhashed subpackets truncated")
	}
	if err := parsePGPSubpackets(body[offset:offset+unhashedLength], false, &result); err != nil {
		return pgpSignature{}, err
	}
	offset += unhashedLength
	result.left = append([]byte(nil), body[offset:offset+2]...)
	offset += 2
	switch result.publicAlgorithm {
	case 1, 2, 3:
		value, next, err := readMPI(body, offset)
		if err != nil {
			return pgpSignature{}, err
		}
		if next != len(body) {
			return pgpSignature{}, errors.New("OpenPGP RSA signature trailing bytes")
		}
		result.rsa = value.Bytes()
	case 17:
		r, next, err := readMPI(body, offset)
		if err != nil {
			return pgpSignature{}, err
		}
		s, end, err := readMPI(body, next)
		if err != nil {
			return pgpSignature{}, err
		}
		if end != len(body) {
			return pgpSignature{}, errors.New("OpenPGP DSA signature trailing bytes")
		}
		result.dsaR, result.dsaS = r, s
	case 22:
		r, next, err := readMPI(body, offset)
		if err != nil {
			return pgpSignature{}, err
		}
		s, end, err := readMPI(body, next)
		if err != nil || end != len(body) {
			return pgpSignature{}, errors.New("OpenPGP Ed25519 signature invalid")
		}
		if r.BitLen() > 256 || s.BitLen() > 256 {
			return pgpSignature{}, errors.New("OpenPGP Ed25519 signature scalar oversized")
		}
		result.edR, result.edS = r.FillBytes(make([]byte, 32)), s.FillBytes(make([]byte, 32))
	default:
		return pgpSignature{}, errors.New("OpenPGP signature algorithm unsupported")
	}
	if result.creationTime.IsZero() {
		return pgpSignature{}, errors.New("OpenPGP signature creation time absent")
	}
	return result, nil
}

func parsePGPSubpackets(raw []byte, hashed bool, signature *pgpSignature) error {
	for offset := 0; offset < len(raw); {
		length, headerBytes := pgpSubpacketLength(raw[offset:])
		if length < 1 || headerBytes < 1 || offset+headerBytes+length > len(raw) {
			return errors.New("OpenPGP signature subpacket truncated")
		}
		packet := raw[offset+headerBytes : offset+headerBytes+length]
		typeID := packet[0] & 0x7f
		critical := packet[0]&0x80 != 0
		body := packet[1:]
		switch typeID {
		case 2:
			if !hashed || len(body) != 4 || !signature.creationTime.IsZero() {
				return errors.New("OpenPGP signature creation-time subpacket invalid")
			}
			signature.creationTime = time.Unix(int64(binary.BigEndian.Uint32(body)), 0).UTC()
		case 3:
			if !hashed || len(body) != 4 || signature.signatureLifetime != nil {
				return errors.New("OpenPGP signature lifetime subpacket invalid")
			}
			lifetime := binary.BigEndian.Uint32(body)
			signature.signatureLifetime = &lifetime
		case 16:
			if len(body) != 8 {
				return errors.New("OpenPGP issuer key ID subpacket invalid")
			}
			signature.issuerKeyID = strings.ToUpper(hex.EncodeToString(body))
		case 33:
			if len(body) != 21 || body[0] != 4 {
				return errors.New("OpenPGP issuer fingerprint subpacket invalid")
			}
			signature.issuerFingerprint = strings.ToUpper(hex.EncodeToString(body[1:]))
		default:
			if critical && !knownOpenPGPSignatureSubpacket(typeID) {
				return fmt.Errorf("OpenPGP unknown critical signature subpacket: %d", typeID)
			}
		}
		offset += headerBytes + length
	}
	return nil
}

func knownOpenPGPSignatureSubpacket(typeID byte) bool {
	switch typeID {
	case 4, 5, 6, 7, 9, 11, 12, 20, 21, 22, 23, 24, 25, 26, 27, 28, 29, 30, 31, 32, 34, 35, 37, 38:
		return true
	default:
		return false
	}
}

func pgpSubpacketLength(raw []byte) (int, int) {
	if len(raw) == 0 {
		return 0, 0
	}
	if raw[0] < 192 {
		return int(raw[0]), 1
	}
	if raw[0] <= 223 && len(raw) >= 2 {
		return (int(raw[0])-192)<<8 + int(raw[1]) + 192, 2
	}
	if raw[0] == 255 && len(raw) >= 5 {
		return int(binary.BigEndian.Uint32(raw[1:5])), 5
	}
	return 0, 0
}

func readMPI(raw []byte, offset int) (*big.Int, int, error) {
	if offset+2 > len(raw) {
		return nil, offset, errors.New("OpenPGP MPI length truncated")
	}
	bits := int(binary.BigEndian.Uint16(raw[offset : offset+2]))
	bytesCount := (bits + 7) / 8
	offset += 2
	if bits == 0 || offset+bytesCount > len(raw) {
		return nil, offset, errors.New("OpenPGP MPI body truncated")
	}
	value := new(big.Int).SetBytes(raw[offset : offset+bytesCount])
	if value.Sign() == 0 || value.BitLen() > bits || (value.BitLen()+7)/8 != bytesCount {
		return nil, offset, errors.New("OpenPGP MPI noncanonical")
	}
	return value, offset + bytesCount, nil
}

func pgpHasher(algorithm byte) (crypto.Hash, hash.Hash, error) {
	var hashID crypto.Hash
	switch algorithm {
	case 2:
		hashID = crypto.SHA1
	case 8:
		hashID = crypto.SHA256
	case 9:
		hashID = crypto.SHA384
	case 10:
		hashID = crypto.SHA512
	case 11:
		hashID = crypto.SHA224
	default:
		return 0, nil, errors.New("OpenPGP hash algorithm unsupported")
	}
	if !hashID.Available() {
		return 0, nil, errors.New("OpenPGP hash implementation unavailable")
	}
	return hashID, hashID.New(), nil
}

func hashCanonicalText(hasher hash.Hash, reader io.Reader) error {
	buffered := bufio.NewReader(reader)
	for {
		value, err := buffered.ReadByte()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
		if value == '\r' {
			next, peekErr := buffered.Peek(1)
			if peekErr == nil && next[0] == '\n' {
				_, _ = buffered.ReadByte()
			}
			_, _ = hasher.Write([]byte{'\r', '\n'})
			continue
		}
		if value == '\n' {
			_, _ = hasher.Write([]byte{'\r', '\n'})
			continue
		}
		_, _ = hasher.Write([]byte{value})
	}
}

func requireDirectoryFD(fd int) error {
	var stat syscall.Stat_t
	if err := syscall.Fstat(fd, &stat); err != nil || stat.Mode&syscall.S_IFMT != syscall.S_IFDIR {
		return errors.New("CAS_ROOT_IDENTITY_INVALID")
	}
	duplicate, err := syscall.Dup(fd)
	if err != nil {
		return err
	}
	file := os.NewFile(uintptr(duplicate), "cas-root")
	if file == nil {
		_ = syscall.Close(duplicate)
		return errors.New("CAS_ROOT_IDENTITY_INVALID")
	}
	defer file.Close()
	names, err := file.Readdirnames(1)
	if err != nil && !errors.Is(err, io.EOF) {
		return err
	}
	if len(names) != 0 {
		return errors.New("CAS_ROOT_NOT_EMPTY")
	}
	return nil
}

func requireSealedInputFD(fd int) error {
	flags, _, errno := syscall.Syscall(syscall.SYS_FCNTL, uintptr(fd), syscall.F_GETFL, 0)
	if errno != 0 || int(flags)&syscall.O_ACCMODE != syscall.O_RDONLY {
		return errors.New("SEALED_INPUT_ACCESS_INVALID")
	}
	seals, _, errno := syscall.Syscall(syscall.SYS_FCNTL, uintptr(fd), fGetSeals, 0)
	required := uintptr(fSealSeal | fSealShrink | fSealGrow | fSealWrite)
	if errno != 0 || seals&required != required {
		return errors.New("SEALED_INPUT_REQUIRED")
	}
	return nil
}

func requireEmptyOutputFD(fd int) error {
	var stat syscall.Stat_t
	if err := syscall.Fstat(fd, &stat); err != nil || stat.Mode&syscall.S_IFMT != syscall.S_IFREG || stat.Size != 0 {
		return errors.New("OUTPUT_DESCRIPTOR_NOT_NEW")
	}
	flags, _, errno := syscall.Syscall(syscall.SYS_FCNTL, uintptr(fd), syscall.F_GETFL, 0)
	if errno != 0 || int(flags)&syscall.O_ACCMODE != syscall.O_WRONLY {
		return errors.New("OUTPUT_DESCRIPTOR_ACCESS_INVALID")
	}
	return nil
}

func installCASObjects(rootFD int, stages []stagedObject) ([]string, error) {
	if err := mkdirAt(rootFD, "sha256"); err != nil {
		return nil, err
	}
	shaFD, err := syscall.Openat(rootFD, "sha256", syscall.O_RDONLY|syscall.O_DIRECTORY|syscall.O_NOFOLLOW|syscall.O_CLOEXEC, 0)
	if err != nil {
		return nil, err
	}
	defer syscall.Close(shaFD)
	installed := make([]string, 0, len(stages))
	for _, stage := range stages {
		prefix := stage.sha256[:2]
		if err := mkdirAt(shaFD, prefix); err != nil {
			rollbackCASObjects(rootFD, installed)
			return nil, err
		}
		prefixFD, err := syscall.Openat(shaFD, prefix, syscall.O_RDONLY|syscall.O_DIRECTORY|syscall.O_NOFOLLOW|syscall.O_CLOEXEC, 0)
		if err != nil {
			rollbackCASObjects(rootFD, installed)
			return nil, err
		}
		if err := linkAnonymous(int(stage.file.Fd()), prefixFD, stage.sha256); err != nil {
			syscall.Close(prefixFD)
			rollbackCASObjects(rootFD, installed)
			return nil, err
		}
		if err := syscall.Fsync(prefixFD); err != nil {
			_ = syscall.Unlinkat(prefixFD, stage.sha256)
			syscall.Close(prefixFD)
			rollbackCASObjects(rootFD, installed)
			return nil, err
		}
		syscall.Close(prefixFD)
		installed = append(installed, stage.relativePath)
	}
	if err := syscall.Fsync(shaFD); err != nil {
		rollbackCASObjects(rootFD, installed)
		return nil, err
	}
	if err := syscall.Fsync(rootFD); err != nil {
		rollbackCASObjects(rootFD, installed)
		return nil, err
	}
	return installed, nil
}

func mkdirAt(parentFD int, name string) error {
	err := syscall.Mkdirat(parentFD, name, 0o755)
	if err == nil {
		return nil
	}
	if !errors.Is(err, syscall.EEXIST) {
		return err
	}
	fd, openErr := syscall.Openat(parentFD, name, syscall.O_RDONLY|syscall.O_DIRECTORY|syscall.O_NOFOLLOW|syscall.O_CLOEXEC, 0)
	if openErr != nil {
		return openErr
	}
	return syscall.Close(fd)
}

func linkAnonymous(sourceFD, destinationFD int, name string) error {
	empty, err := syscall.BytePtrFromString("")
	if err != nil {
		return err
	}
	target, err := syscall.BytePtrFromString(name)
	if err != nil {
		return err
	}
	_, _, errno := syscall.Syscall6(
		syscall.SYS_LINKAT, uintptr(sourceFD), uintptr(unsafe.Pointer(empty)),
		uintptr(destinationFD), uintptr(unsafe.Pointer(target)), uintptr(atEmptyPath), 0,
	)
	if errno != 0 {
		return errno
	}
	return nil
}

func publishBytesAt(rootFD int, name string, raw []byte) error {
	stage, err := stageBytes(rootFD, raw, "", name, "SOURCE_CAS")
	if err != nil {
		return err
	}
	defer stage.file.Close()
	if err := linkAnonymous(int(stage.file.Fd()), rootFD, name); err != nil {
		return err
	}
	if err := syscall.Fsync(rootFD); err != nil {
		_ = syscall.Unlinkat(rootFD, name)
		return err
	}
	return nil
}

func rollbackCASObjects(rootFD int, installed []string) {
	for index := len(installed) - 1; index >= 0; index-- {
		parts := strings.Split(installed[index], "/")
		if len(parts) == 1 {
			_ = syscall.Unlinkat(rootFD, parts[0])
			continue
		}
		if len(parts) != 3 || parts[0] != "sha256" {
			continue
		}
		shaFD, err := syscall.Openat(rootFD, "sha256", syscall.O_RDONLY|syscall.O_DIRECTORY|syscall.O_NOFOLLOW|syscall.O_CLOEXEC, 0)
		if err != nil {
			continue
		}
		prefixFD, err := syscall.Openat(shaFD, parts[1], syscall.O_RDONLY|syscall.O_DIRECTORY|syscall.O_NOFOLLOW|syscall.O_CLOEXEC, 0)
		if err == nil {
			_ = syscall.Unlinkat(prefixFD, parts[2])
			_ = syscall.Fsync(prefixFD)
			syscall.Close(prefixFD)
		}
		_ = unlinkDirectoryAt(shaFD, parts[1])
		syscall.Close(shaFD)
	}
	cleanupEmptyCASDirectories(rootFD)
	_ = unlinkDirectoryAt(rootFD, "sha256")
	_ = syscall.Fsync(rootFD)
}

func cleanupEmptyCASDirectories(rootFD int) {
	shaFD, err := syscall.Openat(rootFD, "sha256", syscall.O_RDONLY|syscall.O_DIRECTORY|syscall.O_NOFOLLOW|syscall.O_CLOEXEC, 0)
	if err != nil {
		return
	}
	defer syscall.Close(shaFD)
	duplicate, err := syscall.Dup(shaFD)
	if err != nil {
		return
	}
	directory := os.NewFile(uintptr(duplicate), "cas-prefixes")
	if directory == nil {
		_ = syscall.Close(duplicate)
		return
	}
	names, readErr := directory.Readdirnames(-1)
	_ = directory.Close()
	if readErr != nil {
		return
	}
	for _, name := range names {
		if len(name) == 2 && isHexWidth(name, 2) {
			_ = unlinkDirectoryAt(shaFD, name)
		}
	}
	_ = syscall.Fsync(shaFD)
}

func unlinkDirectoryAt(parentFD int, name string) error {
	raw, err := syscall.BytePtrFromString(name)
	if err != nil {
		return err
	}
	const atRemovedir = 0x200
	_, _, errno := syscall.Syscall(syscall.SYS_UNLINKAT, uintptr(parentFD), uintptr(unsafe.Pointer(raw)), atRemovedir)
	if errno != 0 {
		return errno
	}
	return nil
}

func writeOutputFD(fd int, raw []byte) error {
	if err := requireEmptyOutputFD(fd); err != nil {
		return err
	}
	duplicate, duplicateErr := syscall.Dup(fd)
	if duplicateErr != nil {
		return duplicateErr
	}
	file := os.NewFile(uintptr(duplicate), "output")
	if file == nil {
		_ = syscall.Close(duplicate)
		return errors.New("output descriptor unavailable")
	}
	defer file.Close()
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		return err
	}
	if _, err := file.Write(raw); err != nil {
		_ = syscall.Ftruncate(fd, 0)
		return err
	}
	if err := file.Sync(); err != nil {
		_ = syscall.Ftruncate(fd, 0)
		return err
	}
	return nil
}

func emitFailure(o options, recipeRaw, caBundle, keyring []byte, cause error) error {
	if requireEmptyOutputFD(o.receiptFD) != nil {
		return cause
	}
	class := "RUST_SOURCE_IDENTITY_MISMATCH"
	var classified classifiedError
	if errors.As(cause, &classified) {
		class = classified.class
	}
	allowed := map[string]bool{
		"RUST_MANIFEST_SIGNATURE_INVALID": true, "RUST_SOURCE_IDENTITY_MISMATCH": true,
		"SOURCE_ARTIFACT_DIGEST_MISMATCH": true, "SOURCE_ARTIFACT_SIZE_MISMATCH": true,
		"SOURCE_SIGNATURE_INVALID": true, "SOURCE_ATTESTATION_INVALID": true,
		"SOURCE_CAPTURE_PUBLICATION_FAILED": true,
	}
	if !allowed[class] {
		class = "RUST_SOURCE_IDENTITY_MISMATCH"
	}
	diagnostic, _ := canonicalValue(map[string]any{"failure": class, "message": cause.Error()})
	if len(diagnostic) > 65536 {
		diagnostic, _ = canonicalValue(map[string]any{"failure": class, "message": "diagnostic truncated"})
	}
	inputRows := []any{}
	for index, input := range [][]byte{recipeRaw, caBundle, keyring} {
		if input == nil {
			continue
		}
		inputRows = append(inputRows, map[string]any{"ordinal": index, "bytes": len(input), "sha256": digestBytes(input)})
	}
	inputSetID := orderedDigest("tetra.release.capture-input-set.v1.ordered-rows", inputRows)
	producerSHA := selfSHA256()
	attemptID := orderedDigest("tetra.release.capture-attempt.v1.ordered-rows", []any{o.site, inputSetID, producerSHA})
	limits := defaultLimitProfile()
	body := map[string]any{
		"schema":      "https://tetra-lang.org/schemas/release/failure-receipt.v1.schema.json",
		"decision_id": decisionID, "producer": "capture-native-bootstrap-sources",
		"producer_sha256": producerSHA, "command_row_id": commandRowID, "attempt_id": attemptID,
		"failure_class": class, "exit_status": 1, "input_set_id": inputSetID,
		"diagnostic_bytes": len(diagnostic), "diagnostic_sha256": digestBytes(diagnostic),
		"publication_state": "NO_PUBLICATION", "limits": limits, "nonclaims": captureNonclaims(),
	}
	body["receipt_id"] = objectID("tetra.release.failure-receipt.v1", body, "receipt_id")
	raw, err := canonicalValue(body)
	if err == nil {
		err = writeOutputFD(o.receiptFD, raw)
	}
	if err != nil {
		return fmt.Errorf("%w; failure receipt: %v", cause, err)
	}
	return cause
}

func defaultLimitProfile() map[string]any {
	body := map[string]any{
		"schema":       "https://tetra-lang.org/schemas/release/limit-profile.v1.schema.json",
		"profile_kind": "NATIVE_SOURCE_CAPTURE_V1", "cpu_max": 1, "wall_seconds": 3600,
		"rss_bytes": 1073741824, "fd_max": 1024, "pids_max": 64,
		"output_bytes": aggregateByteLimit, "log_bytes": 65536,
		"instruction_cap": 0, "jobs": 1, "swap_bytes": 0,
	}
	body["limits_id"] = objectID("tetra.release.limit-profile.v1", body, "limits_id")
	return body
}

func selfSHA256() string {
	file, err := os.Open("/proc/self/exe")
	if err != nil {
		return strings.Repeat("0", 64)
	}
	defer file.Close()
	hasher := sha256.New()
	if _, err := io.Copy(hasher, file); err != nil {
		return strings.Repeat("0", 64)
	}
	return hex.EncodeToString(hasher.Sum(nil))
}

func canonicalJSON(raw []byte, limit int) ([]byte, error) {
	return canonical.CanonicalizeBounded(raw, limit)
}

func objectID(domain string, value map[string]any, idKey string) string {
	copyValue := make(map[string]any, len(value)-1)
	for key, item := range value {
		if key != idKey {
			copyValue[key] = item
		}
	}
	raw, err := json.Marshal(copyValue)
	if err != nil {
		return ""
	}
	canonicalRaw, err := canonicalJSON(raw, recipeByteLimit)
	if err != nil {
		return ""
	}
	hasher := sha256.New()
	_, _ = io.WriteString(hasher, domain)
	_, _ = hasher.Write([]byte{0})
	var length [8]byte
	binary.BigEndian.PutUint64(length[:], uint64(len(canonicalRaw)))
	_, _ = hasher.Write(length[:])
	_, _ = hasher.Write(canonicalRaw)
	return hex.EncodeToString(hasher.Sum(nil))
}

func orderedDigest(domain string, rows any) string {
	raw, err := json.Marshal(rows)
	if err != nil {
		return ""
	}
	canonicalRaw, err := canonicalJSON(raw, recipeByteLimit)
	if err != nil {
		return ""
	}
	hasher := sha256.New()
	_, _ = io.WriteString(hasher, domain)
	_, _ = hasher.Write([]byte{0})
	var length [8]byte
	binary.BigEndian.PutUint64(length[:], uint64(len(canonicalRaw)))
	_, _ = hasher.Write(length[:])
	_, _ = hasher.Write(canonicalRaw)
	return hex.EncodeToString(hasher.Sum(nil))
}

func buildSuccessArtifacts(recipe recipeModel, site string, captured []capturedObject, observations []map[string]any, rustSignature map[string]any) (successArtifacts, error) {
	if site != "HOST_I" && site != "HOST_A" {
		return successArtifacts{}, errors.New("CAPTURE_SITE_INVALID")
	}
	if len(captured) == 0 || len(captured) > 65535 || len(observations) > 16384 {
		return successArtifacts{}, errors.New("SOURCE_CAPTURE_CARDINALITY_INVALID")
	}
	if objectID("tetra.release.authentication-object.v1", rustSignature, "row_id") != stringValue(rustSignature, "row_id") {
		return successArtifacts{}, errors.New("RUST_MANIFEST_SIGNATURE_INVALID")
	}
	objects := append([]capturedObject(nil), captured...)
	sort.Slice(objects, func(left, right int) bool {
		if objects[left].sha256 != objects[right].sha256 {
			return objects[left].sha256 < objects[right].sha256
		}
		return objects[left].relativePath < objects[right].relativePath
	})
	bindings := make([]any, 0, len(objects))
	bySource := make(map[string]map[string]any, len(recipe.sources))
	digestRows := make([]any, 0, len(objects))
	for index, object := range objects {
		if !isSHA256(object.sha256) || object.relativePath != "sha256/"+object.sha256[:2]+"/"+object.sha256 {
			return successArtifacts{}, errors.New("SOURCE_ARTIFACT_DIGEST_MISMATCH")
		}
		binding := map[string]any{
			"object_kind": object.kind, "schema": "https://tetra-lang.org/schemas/release/object-binding.v1.schema.json",
			"object_id": object.sha256, "path": object.relativePath, "bytes": object.bytes,
			"sha256": object.sha256, "rust_signature": rustSignature,
		}
		binding["binding_id"] = objectID("tetra.release.object-binding.v1", binding, "binding_id")
		bindings = append(bindings, binding)
		for _, source := range recipe.sources {
			if source.expectedSHA256 == object.sha256 {
				bySource[source.sourceID] = binding
			}
		}
		row := map[string]any{
			"ordinal": index, "role": "SOURCE_OBJECT", "path": object.relativePath,
			"bytes": object.bytes, "sha256": object.sha256, "object_id": object.sha256,
		}
		row["row_id"] = objectID("tetra.release.source-digest-row.v1", row, "row_id")
		digestRows = append(digestRows, row)
	}
	if len(bySource) != len(recipe.sources) {
		return successArtifacts{}, errors.New("SOURCE_CAPTURE_SET_MISMATCH")
	}
	limits := recipe.value["limits"]
	nonclaims := captureNonclaims()
	cas := map[string]any{
		"schema": "https://tetra-lang.org/schemas/release/source-cas.v1.schema.json",
		"site":   site, "object_count": len(bindings), "objects": bindings,
		"ordered_objects_sha256": orderedDigest("tetra.release.source-cas.v1.ordered-rows", bindings),
		"limits":                 limits, "nonclaims": nonclaims,
	}
	cas["cas_id"] = objectID("tetra.release.source-cas.v1", cas, "cas_id")
	casRaw, err := canonicalValue(cas)
	if err != nil {
		return successArtifacts{}, err
	}
	casSHA := sha256.Sum256(casRaw)
	casBinding := map[string]any{
		"object_kind": "SOURCE_CAS", "schema": "https://tetra-lang.org/schemas/release/object-binding.v1.schema.json",
		"object_id": cas["cas_id"], "path": "source-cas.v1.json", "bytes": len(casRaw),
		"sha256": hex.EncodeToString(casSHA[:]), "rust_signature": rustSignature,
	}
	casBinding["binding_id"] = objectID("tetra.release.object-binding.v1", casBinding, "binding_id")

	for index, observation := range observations {
		ordinal, ok := uintValue(observation, "ordinal", uint64(index), uint64(index))
		if !ok || ordinal != uint64(index) || objectID("tetra.release.transport-observation-row.v1", observation, "row_id") != stringValue(observation, "row_id") {
			return successArtifacts{}, errors.New("TRANSPORT_OBSERVATION_MISMATCH")
		}
	}
	observationValues := make([]any, len(observations))
	for index, row := range observations {
		observationValues[index] = row
	}
	responseSet := map[string]any{
		"schema": "https://tetra-lang.org/schemas/release/http-response-set.v1.schema.json",
		"site":   site, "row_count": len(observations), "rows": observationValues,
		"ordered_rows_sha256": orderedDigest("tetra.release.http-response-set.v1.ordered-rows", observationValues),
		"limits":              limits, "nonclaims": nonclaims,
	}
	responseSet["response_set_id"] = objectID("tetra.release.http-response-set.v1", responseSet, "response_set_id")
	responseRaw, err := canonicalValue(responseSet)
	if err != nil {
		return successArtifacts{}, err
	}

	captureRows := make([]any, 0, len(recipe.sources))
	candidateRows := make([]any, 0, len(recipe.sources))
	for index, source := range recipe.sources {
		candidateRows = append(candidateRows, source.value)
		row := map[string]any{
			"ordinal": index, "source_lock_row": source.value, "object_binding": bySource[source.sourceID],
			"authentication_result": "PASS", "extraction_manifest": nil,
			"verification_level": "AUDIT_BYTES_VERIFIED",
		}
		row["row_id"] = objectID("tetra.release.capture-source-row.v1", row, "row_id")
		captureRows = append(captureRows, row)
	}
	sourceDigestSet := map[string]any{
		"schema":      "https://tetra-lang.org/schemas/release/source-digest-set.v1.schema.json",
		"decision_id": recipe.decisionID, "rust_signature": rustSignature,
		"row_count": len(digestRows), "rows": digestRows,
		"ordered_rows_sha256": orderedDigest("tetra.release.source-digest-set.v1.ordered-rows", digestRows),
	}
	sourceDigestSet["set_id"] = objectID("tetra.release.source-digest-set.v1", sourceDigestSet, "set_id")
	historicalRows := []any{}
	candidateLock := map[string]any{
		"schema":         "https://tetra-lang.org/schemas/release/native-bootstrap-source-lock.v2.schema.json",
		"schema_version": 2, "decision_id": recipe.decisionID, "generation": recipe.generation,
		"row_count": len(candidateRows), "rows": candidateRows,
		"ordered_rows_sha256":  orderedDigest("tetra.release.native-bootstrap-source-lock.v2.ordered-rows", candidateRows),
		"historical_row_count": 0, "historical_rows": historicalRows,
		"historical_rows_sha256": orderedDigest("tetra.release.native-bootstrap-source-lock.v2.historical-rows", historicalRows),
		"limits":                 recipe.value["limits"], "nonclaims": nonclaims,
	}
	candidateLock["lock_id"] = objectID("tetra.release.native-bootstrap-source-lock.v2", candidateLock, "lock_id")
	receipt := map[string]any{
		"schema":      "https://tetra-lang.org/schemas/release/capture-receipt.v2.schema.json",
		"decision_id": recipe.decisionID, "site": site, "generation": recipe.generation,
		"recipe": recipe.value, "command_registry": recipe.registry,
		"source_row_count": len(captureRows), "source_rows": captureRows,
		"transport_row_count": len(observationValues), "transport_rows": observationValues,
		"response_set_id": responseSet["response_set_id"], "cas_root": casBinding, "candidate_source_lock": candidateLock,
		"rust_signature": rustSignature, "source_digest_set": sourceDigestSet,
		"result": "PASS", "failure": nil, "limits": limits, "nonclaims": nonclaims,
	}
	receipt["receipt_id"] = objectID("tetra.release.capture-receipt.v2", receipt, "receipt_id")
	receiptRaw, err := canonicalValue(receipt)
	if err != nil {
		return successArtifacts{}, err
	}
	return successArtifacts{casManifest: casRaw, responseSet: responseRaw, receipt: receiptRaw}, nil
}

func captureNonclaims() map[string]any {
	claims := []any{"NO_COMPILER_BUILD", "NO_EXTERNAL_PUBLICATION", "NO_HOST_QUALIFICATION", "NO_PRODUCT_QUALIFICATION"}
	body := map[string]any{
		"schema":      "https://tetra-lang.org/schemas/release/nonclaim-set.v1.schema.json",
		"claim_count": len(claims), "claims": claims,
		"ordered_claims_sha256": orderedDigest("tetra.release.nonclaim-set.v1.ordered-rows", claims),
	}
	body["nonclaim_set_id"] = objectID("tetra.release.nonclaim-set.v1", body, "nonclaim_set_id")
	return body
}

func canonicalValue(value any) ([]byte, error) {
	raw, err := json.Marshal(value)
	if err != nil {
		return nil, err
	}
	return canonicalJSON(raw, recipeByteLimit)
}

func readFD(fd, limit int) ([]byte, error) {
	duplicate, err := syscall.Dup(fd)
	if err != nil {
		return nil, err
	}
	file := os.NewFile(uintptr(duplicate), "input")
	if file == nil {
		_ = syscall.Close(duplicate)
		return nil, errors.New("descriptor unavailable")
	}
	defer file.Close()
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		return nil, err
	}
	raw, err := io.ReadAll(io.LimitReader(file, int64(limit)+1))
	if err != nil {
		return nil, err
	}
	if len(raw) == 0 || len(raw) > limit {
		return nil, errors.New("descriptor byte limit")
	}
	return raw, nil
}

func decodeObject(raw []byte) (map[string]any, error) {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	var value map[string]any
	if err := decoder.Decode(&value); err != nil {
		return nil, err
	}
	if err := decoder.Decode(new(any)); !errors.Is(err, io.EOF) {
		return nil, errors.New("trailing JSON data")
	}
	return value, nil
}

func exactKeys(value map[string]any, keys []string) error {
	if len(value) != len(keys) {
		return errors.New("object key cardinality")
	}
	for _, key := range keys {
		if _, ok := value[key]; !ok {
			return fmt.Errorf("missing key %s", key)
		}
	}
	return nil
}

func mapValue(value map[string]any, key string) (map[string]any, bool) {
	result, ok := value[key].(map[string]any)
	return result, ok
}

func arrayValue(value map[string]any, key string) ([]any, bool) {
	result, ok := value[key].([]any)
	return result, ok
}

func stringValue(value map[string]any, key string) string {
	result, _ := value[key].(string)
	return result
}

func uintValue(value map[string]any, key string, minimum, maximum uint64) (uint64, bool) {
	number, ok := value[key].(json.Number)
	if !ok {
		return 0, false
	}
	raw := string(number)
	if raw == "" || (len(raw) > 1 && raw[0] == '0') || strings.ContainsAny(raw, ".eE+-") {
		return 0, false
	}
	parsed, err := strconv.ParseUint(raw, 10, 64)
	return parsed, err == nil && parsed >= minimum && parsed <= maximum
}

func isSHA256(value string) bool {
	decoded, err := hex.DecodeString(value)
	return err == nil && len(decoded) == sha256.Size && value == strings.ToLower(value)
}

func validURLPath(value string) bool {
	return strings.HasPrefix(value, "/") && !strings.ContainsRune(value, 0) &&
		!strings.Contains(value, "?") && !strings.Contains(value, "#") &&
		path.Clean(value) == value && !strings.Contains(value, "/../")
}

func validHTTPSOrigin(value string) bool {
	parsed, err := url.Parse(value)
	return err == nil && parsed.Scheme == "https" && parsed.Host != "" && parsed.User == nil &&
		parsed.Path == "" && parsed.RawQuery == "" && parsed.Fragment == ""
}

func validHTTPSLocator(value string) bool {
	parsed, err := url.Parse(value)
	return err == nil && parsed.Scheme == "https" && parsed.Host != "" && parsed.User == nil && parsed.Fragment == ""
}

func isHexWidth(value string, width int) bool {
	decoded, err := hex.DecodeString(value)
	return err == nil && len(value) == width && len(decoded)*2 == width && value == strings.ToLower(value)
}
