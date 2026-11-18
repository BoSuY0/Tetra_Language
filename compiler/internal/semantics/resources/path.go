package resources

import (
	"fmt"
	"strconv"
	"strings"
)

type Path string

// pathComponentsOnStack is how many components an operation parses into a
// buffer on its own stack. A longer path still parses; its components move to
// the heap.
const pathComponentsOnStack = 8

func Root(name string) (Path, error) {
	var buffer [pathComponentsOnStack]string
	components, err := appendPathComponents(buffer[:0], name, false)
	if err != nil {
		return "", err
	}
	if len(components) != 1 {
		return "", fmt.Errorf("ownership path root %q must be a single segment", name)
	}
	return Path(name), nil
}

func ParsePath(raw string) (Path, error) {
	var buffer [pathComponentsOnStack]string
	if _, err := appendPathComponents(buffer[:0], raw, false); err != nil {
		return "", err
	}
	return Path(raw), nil
}

func (p Path) String() string {
	return string(p)
}

func (p Path) Field(name string) Path {
	if p == "" {
		return Path(name)
	}
	return Path(string(p) + "." + name)
}

func (p Path) EnumPayload(ordinal int32, index int) Path {
	return p.Field(fmt.Sprintf("$case%d", ordinal)).
		Field(fmt.Sprintf("payload%d", index))
}

func (p Path) Element() Path {
	return p.Field("$elem")
}

func (p Path) Parent() (Path, bool) {
	var buffer [pathComponentsOnStack]string
	components, err := appendPathComponents(buffer[:0], string(p), true)
	if err != nil || len(components) <= 1 {
		return "", false
	}
	return pathFromComponents(components[:len(components)-1]), true
}

// IsAncestorOf reports whether both paths are well formed and the components
// of p are the first components of other, which has more. A scope that ends
// asks this of every tracked path for every local it held, and nearly all of
// those paths are under another root, so that case is ruled on first, from
// the first bytes of the two paths.
func (p Path) IsAncestorOf(other Path) bool {
	return mayBeAncestorByFirstBytes(string(p), string(other)) && p.walksAsAncestorOf(other)
}

// mayBeAncestorByFirstBytes is false only when the first component of prefix
// cannot match the first component of a longer path, or one of the two is
// empty.
//
// Two first components that match are the same text, unless one of them is
// the "[_]" wildcard or both are enum cases, which may write one ordinal in
// two ways. A wildcard begins with '[' and an enum case with '$'. The text
// before the first dot of prefix is the start of its first component, because
// a dot inside a bracket ends nothing. A longer path that begins with the same
// component has a dot where that text ends: the dot prefix has there, or the
// dot before its own second component.
func mayBeAncestorByFirstBytes(prefix string, path string) bool {
	if prefix == "" || path == "" {
		return false
	}
	if prefix[0] == '[' || path[0] == '[' {
		return true
	}
	if prefix[0] != path[0] {
		return false
	}
	if prefix[0] == '$' {
		return true
	}
	head := prefix
	if dot := strings.IndexByte(prefix, '.'); dot >= 0 {
		head = prefix[:dot]
	}
	return len(path) > len(head) && path[len(head)] == '.' && path[:len(head)] == head
}

// walksAsAncestorOf is IsAncestorOf in full. It walks the two paths side by
// side and stops at the first component that differs.
func (p Path) walksAsAncestorOf(other Path) bool {
	prefix, path := pathWalk{raw: string(p)}, pathWalk{raw: string(other)}
	for {
		want, state := prefix.step()
		if state == pathWalkMalformed {
			return false
		}
		if state == pathWalkEnd {
			break
		}
		got, state := path.step()
		if state != pathWalkStep || !want.matches(got) {
			return false
		}
	}
	// The other path has to go on, and be well formed to its end.
	longer := false
	for {
		_, state := path.step()
		if state != pathWalkStep {
			return state == pathWalkEnd && longer
		}
		longer = true
	}
}

func (p Path) IsDescendantOf(other Path) bool {
	return other.IsAncestorOf(p)
}

func (p Path) Aliases(other Path) bool {
	if p == other {
		return true
	}
	return p.IsAncestorOf(other) || p.IsDescendantOf(other)
}

func (p Path) RelativeTo(root Path) (Path, bool) {
	if root == "" {
		return p, true
	}
	var pathBuffer, rootBuffer [pathComponentsOnStack]string
	pathComponents, rootComponents, ok := parsedPathPair(pathBuffer[:0], p, rootBuffer[:0], root)
	if !ok || len(rootComponents) > len(pathComponents) ||
		!componentsPrefix(rootComponents, pathComponents) {
		return "", false
	}
	if len(rootComponents) == len(pathComponents) {
		return "", true
	}
	return pathFromComponents(pathComponents[len(rootComponents):]), true
}

func JoinPath(root Path, leaf Path) Path {
	if root == "" {
		return leaf
	}
	if leaf == "" {
		return root
	}
	return Path(string(root) + "." + string(leaf))
}

// parsedPathPair parses both paths, each into the buffer given before it.
func parsedPathPair(
	leftBuffer []string,
	left Path,
	rightBuffer []string,
	right Path,
) ([]string, []string, bool) {
	leftComponents, err := appendPathComponents(leftBuffer, string(left), true)
	if err != nil {
		return nil, nil, false
	}
	rightComponents, err := appendPathComponents(rightBuffer, string(right), true)
	if err != nil {
		return nil, nil, false
	}
	return leftComponents, rightComponents, true
}

func componentsPrefix(prefix []string, path []string) bool {
	if len(prefix) == 0 || len(prefix) > len(path) {
		return false
	}
	for i := range prefix {
		if !pathComponentsMatch(prefix[i], path[i]) {
			return false
		}
	}
	return true
}

func pathComponentsMatch(left string, right string) bool {
	return left == right || left == "[_]" || right == "[_]"
}

// pathWalk gives the components of a path one at a time without storing them:
// the components appendPathComponents lists when it allows a synthetic root.
type pathWalk struct {
	raw string
	// next is where the next part starts. It is past the end of raw once no
	// part is left.
	next int
}

// pathStep is one component of a walked path. An enum case component, which a
// component list holds as "$case3.payload2", is its ordinal and its payload
// segment.
type pathStep struct {
	text     string
	ordinal  int
	enumCase bool
}

type pathWalkState uint8

const (
	pathWalkStep pathWalkState = iota
	pathWalkEnd
	pathWalkMalformed
)

// matches is pathComponentsMatch for two walked components. A payload segment
// is never "[_]", so the wildcard test needs no look at enumCase.
func (s pathStep) matches(other pathStep) bool {
	return s == other || s.text == "[_]" || other.text == "[_]"
}

// step gives the next component, or says that the path has ended or that it is
// one appendPathComponents refuses.
func (w *pathWalk) step() (pathStep, pathWalkState) {
	part, ok := w.part()
	if !ok {
		return pathStep{}, pathWalkEnd
	}
	if part == "" {
		return pathStep{}, pathWalkMalformed
	}
	if part[0] != '$' || part == "$elem" {
		return pathStep{text: part}, pathWalkStep
	}
	ordinal, ok := parseSyntheticIndex(part, "$case")
	if !ok {
		return pathStep{}, pathWalkMalformed
	}
	payload, ok := w.part()
	if !ok {
		return pathStep{}, pathWalkMalformed
	}
	if _, ok := parseSyntheticIndex(payload, "payload"); !ok {
		return pathStep{}, pathWalkMalformed
	}
	return pathStep{text: payload, ordinal: ordinal, enumCase: true}, pathWalkStep
}

// part gives the next piece appendPathParts would list: the text up to the
// next dot that stands outside every bracket.
func (w *pathWalk) part() (string, bool) {
	if w.next > len(w.raw) {
		return "", false
	}
	start, end, depth := w.next, w.next, 0
scan:
	for ; end < len(w.raw); end++ {
		switch w.raw[end] {
		case '.':
			if depth == 0 {
				break scan
			}
		case '[':
			depth++
		case ']':
			if depth > 0 {
				depth--
			}
		}
	}
	w.next = end + 1
	return w.raw[start:end], true
}

func pathFromComponents(components []string) Path {
	return Path(strings.Join(components, "."))
}

// appendPathComponents appends the components of raw to components. A refused
// path gives no components.
func appendPathComponents(
	components []string,
	raw string,
	allowSyntheticRoot bool,
) ([]string, error) {
	if raw == "" {
		return nil, fmt.Errorf("ownership path is empty")
	}
	var buffer [pathComponentsOnStack]string
	parts := appendPathParts(buffer[:0], raw)
	for i := 0; i < len(parts); i++ {
		part := parts[i]
		if part == "" {
			return nil, fmt.Errorf("ownership path %q contains an empty segment", raw)
		}
		if i == 0 && strings.HasPrefix(part, "$") && !allowSyntheticRoot {
			return nil, fmt.Errorf("ownership path root %q must not be synthetic", raw)
		}
		switch {
		case part == "$elem":
			components = append(components, part)
		case strings.HasPrefix(part, "$case"):
			ordinal, ok := parseSyntheticIndex(part, "$case")
			if !ok {
				return nil, fmt.Errorf(
					"ownership path %q has malformed enum case segment %q",
					raw,
					part,
				)
			}
			if i+1 >= len(parts) {
				return nil, fmt.Errorf(
					"ownership path %q enum case segment lacks payload",
					raw,
				)
			}
			payload := parts[i+1]
			if _, ok := parseSyntheticIndex(payload, "payload"); !ok {
				return nil, fmt.Errorf(
					"ownership path %q has malformed enum payload segment %q",
					raw,
					payload,
				)
			}
			components = append(components, fmt.Sprintf("$case%d.%s", ordinal, payload))
			i++
		case strings.HasPrefix(part, "$"):
			return nil, fmt.Errorf(
				"ownership path %q has malformed synthetic segment %q",
				raw,
				part,
			)
		default:
			components = append(components, part)
		}
	}
	return components, nil
}

// appendPathParts appends to parts the pieces of raw between the dots that
// stand outside every bracket.
func appendPathParts(parts []string, raw string) []string {
	start := 0
	depth := 0
	for i := 0; i <= len(raw); i++ {
		if i == len(raw) || (raw[i] == '.' && depth == 0) {
			parts = append(parts, raw[start:i])
			start = i + 1
			continue
		}
		switch raw[i] {
		case '[':
			depth++
		case ']':
			if depth > 0 {
				depth--
			}
		}
	}
	return parts
}

func parseSyntheticIndex(segment string, prefix string) (int, bool) {
	if !strings.HasPrefix(segment, prefix) {
		return 0, false
	}
	raw := strings.TrimPrefix(segment, prefix)
	if raw == "" {
		return 0, false
	}
	value, err := strconv.Atoi(raw)
	if err != nil || value < 0 {
		return 0, false
	}
	return value, true
}
