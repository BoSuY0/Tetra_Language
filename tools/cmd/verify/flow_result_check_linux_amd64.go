package main

import "tetra_language/tools/internal/verify/flowresult"

const flowResultFindings = flowresult.Findings

type flowResultLocation = flowresult.Location
type flowResultObservation = flowresult.Observation

func checkFlowResult(projection flowDataProjection, manifestBytes []byte,
	observation flowResultObservation) (flowresult.Checked, error) {
	return flowresult.Check(projection, manifestBytes, observation)
}
