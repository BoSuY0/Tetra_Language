package frontend

// Flow preserves source lines but inserts closing braces before dedented code.
// Keep those inserted bytes out of lexer positions used by ASTs and diagnostics.
type flowSourceLocations struct {
	file           string
	linePrefixes   []int
	closingSources []Position
	lastSource     Position
	eof            Position
}

func (s *flowSourceLocations) position(line, column int, eof bool) Position {
	if s == nil || len(s.linePrefixes) == 0 {
		return Position{}
	}
	if eof {
		return s.eof
	}
	if line > len(s.linePrefixes) {
		return s.lastSource
	}
	prefix := s.linePrefixes[line-1]
	if column <= prefix {
		return s.closingSources[line-1]
	}
	return Position{File: s.file, Line: line, Col: column - prefix}
}
