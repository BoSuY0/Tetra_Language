package t4iface

import (
	"fmt"
	"sort"
	"strings"

	"tetra_language/compiler/internal/releasecontract"
)

type interfaceReleaseRef struct {
	scope        string
	ref          releasecontract.ReleaseDescriptorRefV1
	genericArity int
	public       bool
}

func validateInterfaceReleaseContract(report InterfaceFunctionContractsV1) error {
	if report.ReleaseABI != releasecontract.ReleaseABIV1 {
		return fmt.Errorf(
			"interface contract release ABI %q, want %q",
			report.ReleaseABI,
			releasecontract.ReleaseABIV1,
		)
	}
	if report.ReleaseDescriptorPool == nil {
		return fmt.Errorf("interface contract v3 requires release descriptor pool")
	}
	pool := releasecontract.CanonicalReleaseDescriptorPoolV1(
		*report.ReleaseDescriptorPool,
	)
	if err := releasecontract.ValidateReleaseDescriptorPoolV1(pool); err != nil {
		return fmt.Errorf("interface release descriptor pool: %w", err)
	}
	byID := make(map[string]releasecontract.ReleaseDescriptorV1,
		len(pool.Descriptors))
	for _, descriptor := range pool.Descriptors {
		byID[descriptor.ID] = descriptor
	}
	actorPoolBound := false
	for _, fn := range report.Functions {
		if fn.Contract.ActorTask == nil ||
			fn.Contract.ActorTask.StateDescriptor == nil {
			continue
		}
		state := fn.Contract.ActorTask.StateDescriptor
		if state.ReleasePoolDigest != pool.Digest {
			return fmt.Errorf(
				"interface Actor state %s release pool binding mismatch",
				fn.Name,
			)
		}
		if state.SendableRegistryDigest == "" {
			return fmt.Errorf(
				"interface Actor state %s has no Sendable registry binding",
				fn.Name,
			)
		}
		actorPoolBound = true
	}
	refs := interfaceReleaseRefs(report.Functions)
	reachable := map[string]struct{}{}
	for _, item := range refs {
		if err := validateInterfaceReleaseRef(item); err != nil {
			return err
		}
		if item.ref.Kind != releasecontract.DescriptorRefConcrete {
			continue
		}
		if _, exists := byID[item.ref.DescriptorID]; !exists {
			return fmt.Errorf(
				"interface release ref %s names missing concrete descriptor %q",
				item.scope,
				item.ref.DescriptorID,
			)
		}
		if err := validateAndAddInterfaceReleaseDescriptors(
			item,
			item.ref.DescriptorID,
			byID,
			reachable,
			item.public,
		); err != nil {
			return err
		}
	}
	if actorPoolBound {
		for id := range byID {
			reachable[id] = struct{}{}
		}
	}
	unused := make([]string, 0)
	for id := range byID {
		if _, exists := reachable[id]; !exists {
			unused = append(unused, id)
		}
	}
	sort.Strings(unused)
	if len(unused) > 0 {
		return fmt.Errorf(
			"interface release descriptor pool contains unused descriptor %q",
			unused[0],
		)
	}
	return nil
}

func interfaceReleaseRefs(
	functions []InterfaceFunctionContractV1,
) []interfaceReleaseRef {
	refs := make([]interfaceReleaseRef, 0)
	for _, fn := range functions {
		publicClosure := fn.Contract.Public || fn.Contract.Generic
		for i, param := range fn.Contract.Params {
			if param.ReleaseDescriptor == nil {
				continue
			}
			refs = append(refs, interfaceReleaseRef{
				scope:        fmt.Sprintf("%s:param[%d]", fn.Name, i),
				ref:          *param.ReleaseDescriptor,
				genericArity: fn.Contract.GenericArity,
				public:       publicClosure,
			})
		}
		if fn.Contract.Result.ReleaseDescriptor != nil {
			refs = append(refs, interfaceReleaseRef{
				scope:        fn.Name + ":result",
				ref:          *fn.Contract.Result.ReleaseDescriptor,
				genericArity: fn.Contract.GenericArity,
				public:       publicClosure,
			})
		}
		if fn.Contract.Throws != nil &&
			fn.Contract.Throws.ReleaseDescriptor != nil {
			refs = append(refs, interfaceReleaseRef{
				scope:        fn.Name + ":throws",
				ref:          *fn.Contract.Throws.ReleaseDescriptor,
				genericArity: fn.Contract.GenericArity,
				public:       publicClosure,
			})
		}
		if fn.Contract.ActorTask != nil &&
			fn.Contract.ActorTask.StateDescriptor != nil {
			state := fn.Contract.ActorTask.StateDescriptor
			refs = append(refs, interfaceReleaseRef{
				scope: fn.Name + ":actor-state",
				ref: releasecontract.ReleaseDescriptorRefV1{
					Kind:         releasecontract.DescriptorRefConcrete,
					DescriptorID: state.ReleaseDescriptorID,
				},
				public: true,
			})
		}
	}
	sort.SliceStable(refs, func(i, j int) bool {
		return refs[i].scope < refs[j].scope
	})
	return refs
}

func validateInterfaceReleaseRef(
	item interfaceReleaseRef,
) error {
	ref := item.ref
	switch ref.Kind {
	case releasecontract.DescriptorRefConcrete:
		if ref.TypeParamIndex != nil {
			return fmt.Errorf(
				"interface release ref %s concrete ref has type_param_index",
				item.scope,
			)
		}
		if !validReleaseDescriptorID(ref.DescriptorID) {
			return fmt.Errorf(
				"interface release ref %s has invalid concrete descriptor %q",
				item.scope,
				ref.DescriptorID,
			)
		}
	case releasecontract.DescriptorRefTypeParam:
		if item.genericArity <= 0 {
			return fmt.Errorf(
				"interface release ref %s type-param ref requires generic function",
				item.scope,
			)
		}
		if ref.DescriptorID != "" {
			return fmt.Errorf(
				"interface release ref %s type-param ref has descriptor_id",
				item.scope,
			)
		}
		if ref.TypeParamIndex == nil || *ref.TypeParamIndex < 0 {
			return fmt.Errorf(
				"interface release ref %s has invalid type_param_index",
				item.scope,
			)
		}
		if *ref.TypeParamIndex >= item.genericArity {
			return fmt.Errorf(
				"interface release ref %s type_param_index %d is outside generic arity %d",
				item.scope,
				*ref.TypeParamIndex,
				item.genericArity,
			)
		}
	default:
		return fmt.Errorf(
			"interface release ref %s has unknown kind %q",
			item.scope,
			ref.Kind,
		)
	}
	return nil
}

func validReleaseDescriptorID(id string) bool {
	if !strings.HasPrefix(id, releasecontract.ReleaseDescriptorDigestPrefix) {
		return false
	}
	hexPart := strings.TrimPrefix(
		id,
		releasecontract.ReleaseDescriptorDigestPrefix,
	)
	if len(hexPart) != 64 {
		return false
	}
	for _, char := range hexPart {
		if (char < '0' || char > '9') &&
			(char < 'a' || char > 'f') &&
			(char < 'A' || char > 'F') {
			return false
		}
	}
	return true
}

func validateAndAddInterfaceReleaseDescriptors(
	root interfaceReleaseRef,
	descriptorID string,
	byID map[string]releasecontract.ReleaseDescriptorV1,
	reachable map[string]struct{},
	addToPublicClosure bool,
) error {
	seen := map[string]struct{}{}
	var visit func(string, string) error
	visit = func(id, path string) error {
		if _, exists := seen[id]; exists {
			return nil
		}
		seen[id] = struct{}{}
		if addToPublicClosure {
			reachable[id] = struct{}{}
		}
		children := append(
			[]releasecontract.ReleaseChildV1(nil),
			byID[id].Children...,
		)
		sort.SliceStable(children, func(i, j int) bool {
			if children[i].DescriptorID != children[j].DescriptorID {
				return children[i].DescriptorID < children[j].DescriptorID
			}
			return children[i].Path < children[j].Path
		})
		for _, child := range children {
			childPath := releasecontract.AppendReleasePathSegmentV1(
				path,
				child.Path,
			)
			if child.TypeParamIndex != nil {
				if root.genericArity <= 0 {
					return fmt.Errorf(
						"interface release ref %s child %q type-param ref requires generic function",
						root.scope,
						childPath,
					)
				}
				if *child.TypeParamIndex >= root.genericArity {
					return fmt.Errorf(
						"interface release ref %s child %q type_param_index %d is outside generic arity %d",
						root.scope,
						childPath,
						*child.TypeParamIndex,
						root.genericArity,
					)
				}
				continue
			}
			if err := visit(child.DescriptorID, childPath); err != nil {
				return err
			}
		}
		return nil
	}
	return visit(descriptorID, "")
}
