package semantics

import (
	"fmt"
	"tetra_language/compiler/frontend/syntax"
)

func (s *regionState) exprRegionTree(expr frontend.Expr) (map[string]int, bool) {
	if s == nil || expr == nil {
		return nil, false
	}
	tree, ok := s.exprRegionTrees[expr]
	if !ok {
		return nil, false
	}
	return copyRegionTree(tree), true
}

func (s *regionState) pushDeferCaptureFrame() {
	if s == nil {
		return
	}
	s.deferCaptureFrames = append(
		s.deferCaptureFrames,
		make(map[string]frontend.Position),
	)
	s.deferredDropFrames = append(
		s.deferredDropFrames,
		make(map[int]deferredDropReservation),
	)
}

func (s *regionState) popDeferCaptureFrame() {
	if s == nil || len(s.deferCaptureFrames) == 0 {
		return
	}
	if len(s.deferredDropFrames) > 0 {
		index := len(s.deferredDropFrames) - 1
		for id, reservation := range s.deferredDropFrames[index] {
			delete(s.pendingDeferredDrops, id)
			s.finalizedResources[id] = resourceFinalization{
				state: "dropped",
				pos:   reservation.pos,
			}
			s.markOwnedRegionSlicesConsumedByOwner(
				reservation.ownerPath,
				reservation.pos,
			)
		}
		s.deferredDropFrames = s.deferredDropFrames[:index]
	}
	s.deferCaptureFrames = s.deferCaptureFrames[:len(s.deferCaptureFrames)-1]
}

func (s *regionState) registerDeferCaptures(captures map[string]frontend.Position) {
	if s == nil || len(captures) == 0 || len(s.deferCaptureFrames) == 0 {
		return
	}
	frame := s.deferCaptureFrames[len(s.deferCaptureFrames)-1]
	if frame == nil {
		frame = make(map[string]frontend.Position)
		s.deferCaptureFrames[len(s.deferCaptureFrames)-1] = frame
	}
	for name, pos := range captures {
		if _, exists := frame[name]; !exists {
			frame[name] = pos
		}
	}
}

func (s *regionState) checkPendingDeferCaptures(pos frontend.Position) error {
	if s == nil || (len(s.consumedVars) == 0 && len(s.consumedResources) == 0) ||
		len(s.deferCaptureFrames) == 0 {
		return nil
	}
	for i := len(s.deferCaptureFrames) - 1; i >= 0; i-- {
		for name, capturedAt := range s.deferCaptureFrames[i] {
			consumedAt, consumed := s.deferredCaptureConsumedAt(name)
			if !consumed {
				continue
			}
			if pos.Line == 0 {
				pos = consumedAt
			}
			return fmt.Errorf(
				"%s: defer cleanup captures value '%s' at %s, but it was consumed at %s before cleanup ran",
				frontend.FormatPos(pos),
				name,
				frontend.FormatPos(capturedAt),
				frontend.FormatPos(consumedAt),
			)
		}
	}
	return nil
}

func (s *regionState) deferredCaptureConsumedAt(name string) (frontend.Position, bool) {
	if s == nil || name == "" {
		return frontend.Position{}, false
	}
	queryName := name
	if source, ok := s.ownershipAliasSource(name); ok {
		queryName = source
	}
	if consumedAt, consumed := s.consumedAt(queryName); consumed {
		return consumedAt, true
	}
	for consumedName, consumedAt := range s.consumedVars {
		reportName := consumedName
		if source, ok := s.ownershipAliasSource(consumedName); ok {
			reportName = source
		}
		if reportName == queryName || ownershipPathPrefix(queryName, reportName) {
			return consumedAt, true
		}
	}
	for resourceName, resourceID := range s.resourceVars {
		consumedAt, consumed := s.consumedResources[resourceID]
		if !consumed {
			continue
		}
		reportName := resourceName
		if source, ok := s.ownershipAliasSource(resourceName); ok {
			reportName = source
		}
		if reportName == queryName || ownershipPathPrefix(queryName, reportName) {
			return consumedAt, true
		}
	}
	return frontend.Position{}, false
}
