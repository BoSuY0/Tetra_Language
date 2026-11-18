package explain

import (
	"sort"

	"tetra_language/tools/internal/verify/maps"
)

// RecordedReach binds a proofs-lane coverage map to the image it describes.
type RecordedReach struct {
	Image string
	Reach maps.Reachability
}

// RecordedMap adapts the proofs lane's exported map API. Entries reported as
// reaching a function can include uninstrumented functions, which the proofs
// lane conservatively treats as reached. They are candidates, not proof of a hit.
type RecordedMap struct {
	Image   string
	Sources maps.Sources
	Tests   map[string]RecordedReach
}

func (m RecordedMap) functions(subject string) ([]string, bool) {
	if m.Image == "" || m.Sources.Digest == "" || len(m.Sources.Files) == 0 {
		return nil, false
	}
	if file, ok := m.Sources.Files[subject]; ok {
		var functions []string
		for _, fn := range file.Functions {
			functions = append(functions, fn.ID)
		}
		return functions, true
	}
	for _, file := range m.Sources.Files {
		for _, fn := range file.Functions {
			if fn.ID == subject {
				return []string{fn.ID}, true
			}
		}
	}
	return nil, false
}

func (m RecordedMap) valid(test string, record RecordedReach) bool {
	return record.Image == m.Image && record.Reach.Image == m.Image &&
		record.Reach.TestID == test && record.Reach.Complete &&
		record.Reach.SourceDigest == m.Sources.Digest && record.Reach.Reached != nil
}

func (m RecordedMap) TestsFor(subject string) ([]string, bool, error) {
	functions, known := m.functions(subject)
	if !known || len(m.Tests) == 0 {
		return nil, false, nil
	}
	var tests []string
	valid := false
	for id, record := range m.Tests {
		if !m.valid(id, record) {
			continue
		}
		valid = true
		for _, function := range functions {
			if !maps.Unreached(m.Sources, record.Reach, []string{function}) {
				tests = append(tests, id)
				break
			}
		}
	}
	sort.Strings(tests)
	return tests, valid, nil
}

func (m RecordedMap) ReachedBy(test, function string) (bool, bool, error) {
	functions, known := m.functions(function)
	record, ok := m.Tests[test]
	if !known || !ok || !m.valid(test, record) {
		return false, false, nil
	}
	for _, fn := range functions {
		if !maps.Unreached(m.Sources, record.Reach, []string{fn}) {
			return true, true, nil
		}
	}
	return false, true, nil
}
