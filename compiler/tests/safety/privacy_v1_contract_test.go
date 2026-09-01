package compiler_test

import (
	"reflect"
	"strings"
	"testing"

	compiler "tetra_language/compiler"
	semanticsmodel "tetra_language/compiler/internal/semantics/model"
)

func TestPrivacyV1ConsentTokenIsConsumedAtConsentCallBoundary(t *testing.T) {
	err := checkPrivacyV1Program(`
func authorize(token: consent.token) -> Int
uses privacy
privacy
consent(token):
  return 1

func main() -> Int
uses privacy
privacy:
  let token: consent.token = core.consent_token()
  let first: Int = authorize(token)
  return first + authorize(token)
`)
	if err == nil || !strings.Contains(err.Error(), "cannot use consumed value 'token'") {
		t.Fatalf("error = %v, want move-only consent token diagnostic", err)
	}
}

func TestPrivacyV1ConsentTokenCannotEnterAsyncStorage(t *testing.T) {
	err := checkPrivacyV1Program(`
async func hold(token: consent.token) -> Int
uses privacy
privacy
consent(token):
  return 1

func main() -> Int:
  return 0
`)
	if err == nil || !strings.Contains(
		err.Error(),
		"consent token 'consent.token' cannot be stored in async function 'hold'",
	) {
		t.Fatalf("error = %v, want async token-storage diagnostic", err)
	}
}

func TestPrivacyV1ConsentTokenMovePropagatesThroughLocalAggregates(t *testing.T) {
	err := checkPrivacyV1Program(`
repr(C) struct ConsentBox:
  token: consent.token

func main() -> Int
uses privacy
privacy:
  let token: consent.token = core.consent_token()
  let first: ConsentBox = ConsentBox(token: token)
  let second: ConsentBox = ConsentBox(token: token)
  return 0
`)
	if err == nil || !strings.Contains(err.Error(), "cannot use consumed value 'token'") {
		t.Fatalf("error = %v, want aggregate token move diagnostic", err)
	}
}

func TestPrivacyV1AggregateConsentTokenParameterRequiresConsume(t *testing.T) {
	err := checkPrivacyV1Program(`
repr(C) struct ConsentBox:
  token: consent.token

func inspect(box: ConsentBox) -> Int:
  return 0

func main() -> Int:
  return 0
`)
	if err == nil || !strings.Contains(
		err.Error(),
		"parameter 'box' containing consent.token requires consume ownership",
	) {
		t.Fatalf("error = %v, want aggregate token consume diagnostic", err)
	}
}

func TestPrivacyV1ConsentTokenCannotEnterPersistentStorage(t *testing.T) {
	tests := []struct {
		name     string
		source   string
		wantText string
	}{
		{
			name: "global aggregate",
			source: `
repr(C) struct ConsentBox:
  token: consent.token

var leaked: ConsentBox

func main() -> Int:
  return 0
`,
			wantText: "global 'leaked' has unsupported type 'ConsentBox'",
		},
		{
			name: "actor state",
			source: `
actor Worker:
  var token: consent.token = core.consent_token()

  func run() -> Int:
    return 0

func main() -> Int:
  return 0
`,
			wantText: "actor state field 'token' type 'consent.token' is not supported",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := checkPrivacyV1File(tt.source)
			if err == nil || !strings.Contains(err.Error(), tt.wantText) {
				t.Fatalf("error = %v, want %q", err, tt.wantText)
			}
		})
	}
}

func TestPrivacyV1ConsentTokenCannotEnterTypedActorMessage(t *testing.T) {
	err := checkPrivacyV1Program(`
enum Message:
  case reveal(consent.token)

func main() -> Int
uses actors, privacy
privacy:
  let token: consent.token = core.consent_token()
  return core.send_typed(core.self(), Message.reveal(token))
`)
	if err == nil || !strings.Contains(
		err.Error(),
		"runtime system messages cannot be sent through the ordinary actor mailbox",
	) {
		t.Fatalf("error = %v, want non-sendable consent token diagnostic", err)
	}
}

func checkPrivacyV1File(source string) error {
	file, err := compiler.ParseFile([]byte(source), "privacy_storage_v1.tetra")
	if err != nil {
		return err
	}
	_, err = compiler.CheckWorldOpt(&compiler.World{
		EntryModule: file.Module,
		Files:       []*compiler.FileAST{file},
		ByModule:    map[string]*compiler.FileAST{file.Module: file},
	}, compiler.CheckOptions{RequireMain: true})
	return err
}

func checkPrivacyV1Program(source string) error {
	program, err := compiler.Parse([]byte(source))
	if err != nil {
		return err
	}
	_, err = compiler.Check(program)
	return err
}

func TestPrivacyV1CheckerBindsParameterFlowIntoFunctionSummary(t *testing.T) {
	file, err := compiler.ParseFile([]byte(`
func identity(value: Int) -> Int
uses privacy
privacy:
  return value

func reveal(token: consent.token, value: secret.i32) -> Int
uses privacy
privacy
consent(token):
  let raw: Int = core.secret_unseal_i32(value, token)
  return identity(raw)
`), "privacy_summary.tetra")
	if err != nil {
		t.Fatalf("ParseFile: %v", err)
	}
	world := &compiler.World{
		Files:    []*compiler.FileAST{file},
		ByModule: map[string]*compiler.FileAST{"": file},
	}
	checked, err := compiler.CheckWorldOpt(world, compiler.CheckOptions{RequireMain: false})
	if err != nil {
		t.Fatalf("CheckWorldOpt: %v", err)
	}
	summary := checked.FuncSigs["identity"].Privacy
	if summary == nil {
		t.Fatal("identity has no digest-bound privacy summary")
	}
	if !reflect.DeepEqual(summary.Result.ParameterSources, []int{0}) {
		t.Fatalf("identity result parameter sources = %#v, want [0]", summary.Result.ParameterSources)
	}
	if summary.Digest == "" || summary.PurposeRegistrySHA256 == "" || summary.SinkPolicySHA256 == "" {
		t.Fatalf("identity privacy authority is incomplete: %#v", summary)
	}
}

func TestPrivacyV1CheckerBindsImplicitContainerAsyncAndThrowFlows(t *testing.T) {
	file, err := compiler.ParseFile([]byte(`
repr(C) struct Box:
  value: Int

enum FlowError:
  case value(Int)

func choose(condition: Int) -> Int
uses privacy
privacy:
  if condition == 0:
    return 10
  else:
    return 20

func wrap(value: Int) -> Box
uses privacy
privacy:
  return Box(value: value)

async func later(value: Int) -> Int
uses privacy
privacy:
  return value

func fail(value: Int) -> Int throws FlowError
uses privacy
privacy:
  throw FlowError.value(value)
`), "privacy_flow_summary.tetra")
	if err != nil {
		t.Fatalf("ParseFile: %v", err)
	}
	checked, err := compiler.CheckWorldOpt(&compiler.World{
		Files:    []*compiler.FileAST{file},
		ByModule: map[string]*compiler.FileAST{"": file},
	}, compiler.CheckOptions{RequireMain: false})
	if err != nil {
		t.Fatalf("CheckWorldOpt: %v", err)
	}
	choose := checked.FuncSigs["choose"].Privacy
	if choose == nil || !reflect.DeepEqual(choose.Result.ParameterSources, []int{0}) ||
		!containsPrivacyV1Flag(choose.Result.Flags, "IMPLICIT_FLOW") {
		t.Fatalf("choose privacy summary = %#v", choose)
	}
	for _, name := range []string{"wrap", "later"} {
		summary := checked.FuncSigs[name].Privacy
		if summary == nil || !reflect.DeepEqual(summary.Result.ParameterSources, []int{0}) {
			t.Fatalf("%s privacy summary = %#v", name, summary)
		}
	}
	fail := checked.FuncSigs["fail"].Privacy
	if fail == nil || !reflect.DeepEqual(fail.Throws.ParameterSources, []int{0}) {
		t.Fatalf("fail privacy summary = %#v", fail)
	}
}

func TestPrivacyV1CheckerBindsObservableGlobalEffectSummary(t *testing.T) {
	file, err := compiler.ParseFile([]byte(`
var stored: Int = 0

pub func stash(value: Int) -> Int:
  stored = value
  return 0
`), "privacy_observable_summary.tetra")
	if err != nil {
		t.Fatalf("ParseFile: %v", err)
	}
	checked, err := compiler.CheckWorldOpt(&compiler.World{
		Files:    []*compiler.FileAST{file},
		ByModule: map[string]*compiler.FileAST{"": file},
	}, compiler.CheckOptions{RequireMain: false})
	if err != nil {
		t.Fatalf("CheckWorldOpt: %v", err)
	}
	summary := checked.FuncSigs["stash"].Privacy
	if summary == nil || !summary.HasObservableEffects ||
		!reflect.DeepEqual(summary.ObservableEffects.ParameterSources, []int{0}) ||
		summary.ObservableEffects.Class != semanticsmodel.PrivacyClassPublicV1 {
		t.Fatalf("stash privacy summary = %#v", summary)
	}
}

func TestPrivacyV1StandaloneUnknownCallbackClosesObservableSummary(t *testing.T) {
	file, err := compiler.ParseFile([]byte(`
pub func dispatch(callback: fn(Int) -> Int, value: Int) -> Int:
  callback(value)
  return 0
`), "privacy_unknown_observable_summary.tetra")
	if err != nil {
		t.Fatalf("ParseFile: %v", err)
	}
	checked, err := compiler.CheckWorldOpt(&compiler.World{
		Files:    []*compiler.FileAST{file},
		ByModule: map[string]*compiler.FileAST{"": file},
	}, compiler.CheckOptions{RequireMain: false})
	if err != nil {
		t.Fatalf("CheckWorldOpt: %v", err)
	}
	summary := checked.FuncSigs["dispatch"].Privacy
	if summary == nil || !summary.UnknownDispatch || !summary.HasObservableEffects ||
		summary.ObservableEffects.Class != semanticsmodel.PrivacyClassCredentialV1 ||
		summary.ObservableEffects.PurposeMask != semanticsmodel.PrivacyNoPurposesV1 ||
		summary.ObservableEffects.Provenance != semanticsmodel.PrivacyUnknownDispatchProvenanceV1 ||
		len(summary.ObservableEffects.ParameterSources) != 0 {
		t.Fatalf("dispatch privacy summary = %#v", summary)
	}
}

func TestPrivacyV1MissingIndirectSummaryIsCredentialWithEmptyPurposes(t *testing.T) {
	file, err := compiler.ParseFile([]byte(`
func apply(callback: fn(Int) -> Int, value: Int) -> Int:
  return callback(value)
`), "privacy_unknown_dispatch.tetra")
	if err != nil {
		t.Fatalf("ParseFile: %v", err)
	}
	checked, err := compiler.CheckWorldOpt(&compiler.World{
		Files:    []*compiler.FileAST{file},
		ByModule: map[string]*compiler.FileAST{"": file},
	}, compiler.CheckOptions{RequireMain: false})
	if err != nil {
		t.Fatalf("CheckWorldOpt: %v", err)
	}
	summary := checked.FuncSigs["apply"].Privacy
	if summary == nil || summary.Result.Class != semanticsmodel.PrivacyClassCredentialV1 ||
		summary.Result.PurposeMask != semanticsmodel.PrivacyNoPurposesV1 ||
		summary.Result.Provenance != semanticsmodel.PrivacyUnknownDispatchProvenanceV1 ||
		len(summary.Result.ParameterSources) != 0 ||
		!containsPrivacyV1Flag(summary.Result.Flags, "DYNAMIC") {
		t.Fatalf("apply privacy summary = %#v", summary)
	}
}

func containsPrivacyV1Flag(flags []string, want string) bool {
	for _, flag := range flags {
		if flag == want {
			return true
		}
	}
	return false
}
