package proof

import (
	"errors"
	"fmt"
	"strings"
)

type TransitionKind string

const (
	TransitionPreserved   TransitionKind = "preserved"
	TransitionRefined     TransitionKind = "refined"
	TransitionInvalidated TransitionKind = "invalidated"
	TransitionNew         TransitionKind = "new"
	TransitionRechecked   TransitionKind = "rechecked"
)

type Transition struct {
	Fact           string         `json:"fact"`
	Kind           TransitionKind `json:"kind"`
	BeforeProofIDs []string       `json:"before_proof_ids,omitempty"`
	AfterProofIDs  []string       `json:"after_proof_ids,omitempty"`
	Recheck        string         `json:"recheck,omitempty"`
	Reason         string         `json:"reason"`
}

func CopyTransitions(in []Transition) []Transition {
	out := make([]Transition, len(in))
	for i, transition := range in {
		out[i] = transition
		out[i].BeforeProofIDs = append([]string(nil), transition.BeforeProofIDs...)
		out[i].AfterProofIDs = append([]string(nil), transition.AfterProofIDs...)
	}
	return out
}

func ValidateTransitions(required []string, preserved []string, refined []string, invalidated []string, newFacts []string, requiresRecheck []string, transitions []Transition) error {
	var issues []string
	requiredSet := stringSet(required)
	preservedSet := stringSet(preserved)
	refinedSet := stringSet(refined)
	invalidatedSet := stringSet(invalidated)
	newSet := stringSet(newFacts)
	recheckSet := stringSet(requiresRecheck)

	for fact := range requiredSet {
		if invalidatedSet[fact] && !recheckSet[fact] {
			issues = append(issues, fmt.Sprintf("consumes invalidated fact %q without recheck", fact))
			continue
		}
		if !preservedSet[fact] && !refinedSet[fact] && !newSet[fact] && !recheckSet[fact] {
			issues = append(issues, fmt.Sprintf("required fact %q requires recheck or proof transition", fact))
		}
	}

	transitionByFact := map[string][]Transition{}
	for i, transition := range transitions {
		prefix := fmt.Sprintf("proof transition %d", i)
		fact := strings.TrimSpace(transition.Fact)
		if fact == "" {
			issues = append(issues, prefix+": missing fact")
			continue
		}
		if strings.TrimSpace(transition.Reason) == "" {
			issues = append(issues, prefix+": missing reason")
		}
		if !preservedSet[fact] && !refinedSet[fact] && !invalidatedSet[fact] && !newSet[fact] && !recheckSet[fact] {
			issues = append(issues, fmt.Sprintf("%s: unknown proof transition fact %q", prefix, fact))
		}
		switch transition.Kind {
		case TransitionPreserved:
			if !preservedSet[fact] {
				issues = append(issues, fmt.Sprintf("%s: fact %q is not listed in preserved_facts", prefix, fact))
			}
			if len(transition.BeforeProofIDs) == 0 || len(transition.AfterProofIDs) == 0 {
				issues = append(issues, prefix+": preserved fact requires before and after proof ids")
			}
		case TransitionRefined:
			if !refinedSet[fact] {
				issues = append(issues, fmt.Sprintf("%s: fact %q is not listed in refined_facts", prefix, fact))
			}
			if len(transition.BeforeProofIDs) == 0 || len(transition.AfterProofIDs) == 0 {
				issues = append(issues, prefix+": refined fact requires before and after proof ids")
			}
		case TransitionInvalidated:
			if !invalidatedSet[fact] {
				issues = append(issues, fmt.Sprintf("%s: fact %q is not listed in invalidated_facts", prefix, fact))
			}
		case TransitionNew:
			if !newSet[fact] {
				issues = append(issues, fmt.Sprintf("%s: fact %q is not listed in new_facts", prefix, fact))
			}
			if len(transition.AfterProofIDs) == 0 {
				issues = append(issues, prefix+": new fact requires after proof ids")
			}
		case TransitionRechecked:
			if !recheckSet[fact] {
				issues = append(issues, fmt.Sprintf("%s: fact %q is not listed in requires_recheck", prefix, fact))
			}
			if strings.TrimSpace(transition.Recheck) == "" || len(transition.AfterProofIDs) == 0 {
				issues = append(issues, prefix+": rechecked fact requires recheck and after proof ids")
			}
		default:
			issues = append(issues, fmt.Sprintf("%s: unknown transition kind %q", prefix, transition.Kind))
		}
		if strings.TrimSpace(transition.Recheck) != "" {
			recheckSet[fact] = true
		}
		transitionByFact[fact] = append(transitionByFact[fact], transition)
	}

	requireTransitions("preserved", preservedSet, transitionByFact, hasTransitionKind(TransitionPreserved), &issues)
	requireTransitions("refined", refinedSet, transitionByFact, hasTransitionKind(TransitionRefined), &issues)
	requireTransitions("invalidated", invalidatedSet, transitionByFact, hasTransitionKind(TransitionInvalidated), &issues)
	requireTransitions("new", newSet, transitionByFact, hasTransitionKind(TransitionNew), &issues)
	for fact := range recheckSet {
		if !hasRecheckTransition(transitionByFact[fact]) {
			issues = append(issues, fmt.Sprintf("requires_recheck fact %q missing recheck proof transition", fact))
		}
	}

	if len(issues) > 0 {
		return errors.New(strings.Join(issues, "; "))
	}
	return nil
}

func stringSet(values []string) map[string]bool {
	out := map[string]bool{}
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value != "" {
			out[value] = true
		}
	}
	return out
}

func hasTransitionKind(kind TransitionKind) func(Transition) bool {
	return func(transition Transition) bool {
		return transition.Kind == kind
	}
}

func requireTransitions(name string, facts map[string]bool, transitions map[string][]Transition, ok func(Transition) bool, issues *[]string) {
	for fact := range facts {
		found := false
		for _, transition := range transitions[fact] {
			if ok(transition) {
				found = true
				break
			}
		}
		if !found {
			*issues = append(*issues, fmt.Sprintf("%s fact %q missing proof transition", name, fact))
		}
	}
}

func hasRecheckTransition(transitions []Transition) bool {
	for _, transition := range transitions {
		if strings.TrimSpace(transition.Recheck) != "" || transition.Kind == TransitionRechecked {
			return true
		}
	}
	return false
}
