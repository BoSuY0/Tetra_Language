package semantics

import (
	"crypto/sha256"
	"fmt"
	"reflect"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/runtimeabi"
	semanticsmodel "tetra_language/compiler/internal/semantics/model"
	"tetra_language/compiler/internal/semantics/policy"
)

type surfaceTextTemplateCallV1 struct {
	functionIndex int
	call          *frontend.CallExpr
	template      semanticsmodel.SurfacePrivacyTemplateV1
}

func populateSurfaceTextPrivacyTemplatesV1(checked *CheckedProgram) error {
	if checked == nil {
		return fmt.Errorf("Surface Text privacy template collection has no checked program")
	}
	checked.SurfacePrivacyTemplatesV1 = nil
	calls := make([]surfaceTextTemplateCallV1, 0)
	for functionIndex := range checked.Funcs {
		function := &checked.Funcs[functionIndex]
		function.SurfaceTextTemplateOrdinalsV1 = nil
		if function.Decl == nil {
			continue
		}
		callerSignature, ok := checked.FuncSigs[function.Name]
		if !ok || callerSignature.Privacy == nil {
			continue
		}
		functionDigest, err := semanticsmodel.FunctionContractDigest(
			function.Name,
			callerSignature,
		)
		if err != nil {
			return fmt.Errorf("Surface Text caller %q contract: %w", function.Name, err)
		}
		callIndex := 0
		err = visitClosureExprsV7(reflect.ValueOf(function.Decl.Body), func(
			expression frontend.Expr,
		) (frontend.Expr, error) {
			call, ok := expression.(*frontend.CallExpr)
			if !ok {
				return expression, nil
			}
			certificate, signature, ok := surfaceTextCallCertificateV1(
				call,
				function,
				checked.FuncSigs,
			)
			if !ok {
				return expression, nil
			}
			identity := fmt.Sprintf(
				"%s|%s|%s|%d",
				function.Name,
				frontend.FormatPos(call.At),
				certificate.Function,
				callIndex,
			)
			callIndex++
			template, err := buildSurfaceTextCallTemplateV1(
				identity,
				functionDigest,
				*callerSignature.Privacy,
				signature,
				*certificate,
			)
			if err != nil {
				return expression, fmt.Errorf(
					"%s: Surface Text privacy template for %q: %w",
					frontend.FormatPos(call.At),
					certificate.Function,
					err,
				)
			}
			calls = append(calls, surfaceTextTemplateCallV1{
				functionIndex: functionIndex,
				call:          call,
				template:      template,
			})
			return expression, nil
		})
		if err != nil {
			return err
		}
	}
	if len(calls) == 0 {
		return nil
	}
	templates := make([]semanticsmodel.SurfacePrivacyTemplateV1, len(calls))
	for index := range calls {
		templates[index] = calls[index].template
	}
	canonical, err := semanticsmodel.FinalizeSurfacePrivacyTemplatesV1(templates)
	if err != nil {
		return err
	}
	ordinalByDigest := make(map[[32]byte]uint32, len(canonical))
	for _, template := range canonical {
		ordinalByDigest[template.TemplateDigest] = template.Ordinal
	}
	for _, item := range calls {
		ordinal, ok := ordinalByDigest[item.template.TemplateDigest]
		if !ok {
			return fmt.Errorf("Surface Text privacy template lost its canonical ordinal")
		}
		function := &checked.Funcs[item.functionIndex]
		if function.SurfaceTextTemplateOrdinalsV1 == nil {
			function.SurfaceTextTemplateOrdinalsV1 = make(map[*frontend.CallExpr]uint32)
		}
		function.SurfaceTextTemplateOrdinalsV1[item.call] = ordinal
	}
	checked.SurfacePrivacyTemplatesV1 = canonical
	return nil
}

func surfaceTextCallCertificateV1(
	call *frontend.CallExpr,
	function *CheckedFunc,
	signatures map[string]FuncSig,
) (*runtimeabi.SurfaceTextIntrinsicCertificateV1, FuncSig, bool) {
	// The zero signature is declared, not built, so FuncSig construction stays
	// in function_contract_builders.go.
	var missing FuncSig
	if call == nil || function == nil {
		return nil, missing, false
	}
	name := call.Name
	if resolved, err := resolveCheckedCallName(
		call.Name,
		signatures,
		function.Module,
		function.Imports,
		call.At,
	); err == nil {
		name = resolved
	}
	signature, ok := signatures[name]
	if !ok || signature.SurfaceTextIntrinsicV1 == nil {
		return nil, missing, false
	}
	return signature.SurfaceTextIntrinsicV1, signature, true
}

func buildSurfaceTextCallTemplateV1(
	identity string,
	functionDigest string,
	callerPrivacy semanticsmodel.FunctionPrivacySummaryV1,
	calleeSignature FuncSig,
	certificate runtimeabi.SurfaceTextIntrinsicCertificateV1,
) (semanticsmodel.SurfacePrivacyTemplateV1, error) {
	calleePrivacy, err := semanticsmodel.CanonicalFunctionPrivacySummaryV1(
		certificate.Function,
		calleeSignature,
	)
	if err != nil {
		return semanticsmodel.SurfacePrivacyTemplateV1{}, err
	}
	values := make([]semanticsmodel.SurfacePrivacyValueV1, 0, len(certificate.Params)+1)
	roles := make([]string, 0, len(certificate.Params)+1)
	incoming, err := semanticsmodel.SurfacePrivacyValueFromContractV1(
		callerPrivacy.ObservableEffects,
	)
	if err != nil {
		return semanticsmodel.SurfacePrivacyTemplateV1{}, err
	}
	values = append(values, incoming)
	roles = append(roles, "incoming-context")
	if len(calleePrivacy.Parameters) != len(certificate.Params) {
		return semanticsmodel.SurfacePrivacyTemplateV1{}, fmt.Errorf(
			"intrinsic privacy parameter count %d does not match certificate count %d",
			len(calleePrivacy.Parameters),
			len(certificate.Params),
		)
	}
	for index, span := range certificate.Params {
		value, err := semanticsmodel.SurfacePrivacyValueFromContractV1(
			calleePrivacy.Parameters[index],
		)
		if err != nil {
			return semanticsmodel.SurfacePrivacyTemplateV1{}, err
		}
		values = append(values, value)
		roles = append(roles, fmt.Sprintf(
			"argument:%d:%s:%s",
			index,
			span.Name,
			span.Ownership,
		))
	}
	locationDigest := sha256.Sum256(
		append([]byte("tetra.surface-text.callsite-location.v1\x00"), []byte(identity)...),
	)
	return semanticsmodel.BuildSurfacePrivacyTemplateV1(
		semanticsmodel.SurfacePrivacyTemplateRequestV1{
			Values: values,
			JoinBinding: semanticsmodel.SurfacePrivacyJoinBindingV1{
				FunctionContractDigest:     functionDigest,
				PrivacySummaryDigest:       callerPrivacy.Digest,
				ActualValueRoles:           roles,
				CallsiteIdentity:           identity,
				IntrinsicCertificateDigest: certificate.Digest,
			},
			ProvenanceKind:       semanticsmodel.SurfacePrivacyProvenanceJoinV1,
			ProvenanceDepth:      2,
			SourceLocationDigest: locationDigest,
			SinkPolicyDigest:     policy.PrivacySinkPolicyDigestBytesV1(),
		},
	)
}
