package semantics

import "tetra_language/compiler/internal/semantics/model"

type ActorTaskOpaqueTypeContractV1 struct {
	Opaque        bool
	CompilerOwned bool
	Affine        bool
	Sendable      bool
	Invariant     map[string]bool
}

type ActorTaskEnumCaseContractV1 struct {
	Name     string
	Payloads []string
}

type ActorTaskEnumContractV1 struct {
	Cases []ActorTaskEnumCaseContractV1
}

type ActorTaskLanguageContract struct {
	Schema                      string
	Digest                      string
	OpaqueTypes                 map[string]ActorTaskOpaqueTypeContractV1
	Enums                       map[string]ActorTaskEnumContractV1
	TaskScopeErrorParameterized bool
}

func ActorTaskLanguageContractV1() ActorTaskLanguageContract {
	invariant := func(names ...string) map[string]bool {
		out := make(map[string]bool, len(names))
		for _, name := range names {
			out[name] = true
		}
		return out
	}
	return ActorTaskLanguageContract{
		Schema: model.ActorTaskSourceAPISchemaV1,
		Digest: model.ActorTaskSourceAPIDigestV1,
		OpaqueTypes: map[string]ActorTaskOpaqueTypeContractV1{
			"ActorRef<M>": {
				Opaque: true, CompilerOwned: true, Invariant: invariant("M"),
			},
			"ActorEntry<S,M>": {
				Opaque: true, CompilerOwned: true, Invariant: invariant("S", "M"),
			},
			"TaskScope<'scope>": {
				Opaque: true, CompilerOwned: true, Affine: true, Invariant: invariant("'scope"),
			},
			"Task<'scope,E>": {
				Opaque: true, CompilerOwned: true, Affine: true, Invariant: invariant("'scope", "E"),
			},
			"TaskEntry<P,E>": {
				Opaque: true, CompilerOwned: true, Invariant: invariant("P", "E"),
			},
			"Instant": {Opaque: true, CompilerOwned: true},
		},
		Enums: map[string]ActorTaskEnumContractV1{
			"SendResult<M>": {Cases: []ActorTaskEnumCaseContractV1{
				{Name: "sent"},
				{Name: "not_sent", Payloads: []string{"SendFailure", "Int", "M"}},
				{Name: "delivery_indeterminate", Payloads: []string{"M"}},
			}},
			"TaskJoinResult<'scope,E>": {Cases: []ActorTaskEnumCaseContractV1{
				{Name: "completed", Payloads: []string{"TaskResult<E>"}},
				{Name: "transfer_blocked", Payloads: []string{
					"TaskTransferFailure", "Int", "Task<'scope,E>",
				}},
			}},
		},
	}
}
