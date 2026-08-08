package main

import (
	"tetra_language/tools/internal/surfacerender"
)

func attachRenderCommandStreamForScenario(source string, scenario *headlessScenario) {
	if scenario == nil || scenario.BlockSceneSnapshot == nil {
		return
	}
	scenario.RenderCommandStream = surfacerender.BuildCommandStream(
		source,
		"software-rgba-headless",
		scenario.BlockSceneSnapshot,
		scenario.Frames,
	)
}
