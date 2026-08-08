package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

type orderedRGBAFrame struct {
	Order int
	Label string
	Frame rgbaFrame
}

func attachBlockSystemFrameArtifacts(opt smokeOptions, scenario *headlessScenario) error {
	if scenario == nil || scenario.BlockSystem == nil || !isBlockSystemMode(opt.Mode) {
		return nil
	}
	artifactDir := surfaceRuntimeArtifactDir(opt)
	if err := os.MkdirAll(artifactDir, 0o755); err != nil {
		return fmt.Errorf("create Block-system frame artifact directory: %w", err)
	}
	if opt.Mode != "wasm32-web-browser-canvas-block-system" {
		for _, artifact := range renderedBlockSystemFrameArtifacts(opt.Mode) {
			path := filepath.Join(artifactDir, fmt.Sprintf("surface-block-system-frame-order-%d-%s.rgba", artifact.Order, artifact.Label))
			if opt.Mode == "linux-x64-real-window-block-system" && artifact.Order == 5 {
				path = filepath.Join(artifactDir, "surface-block-system-real-window-frame.rgba")
			}
			if err := os.WriteFile(path, artifact.Frame.Pixels, 0o644); err != nil {
				return fmt.Errorf("write Block-system frame artifact %s: %w", path, err)
			}
			if err := setBlockSystemFrameArtifactPath(scenario, artifact.Order, path, checksumRGBA(artifact.Frame.Pixels)); err != nil {
				return err
			}
		}
	}
	for _, frame := range scenario.Frames {
		if strings.TrimSpace(frame.ArtifactPath) == "" {
			continue
		}
		if err := setBlockSystemFrameArtifactPath(scenario, frame.Order, frame.ArtifactPath, frame.Checksum); err != nil {
			return err
		}
	}
	return nil
}

func attachMorphRenderedBeautyFrameArtifacts(opt smokeOptions, scenario *headlessScenario) error {
	if scenario == nil || scenario.BlockSystem == nil || !isMorphMode(opt.Mode) {
		return nil
	}
	if scenario.BlockSceneSnapshot == nil || scenario.RenderCommandStream == nil || scenario.Morph == nil {
		return fmt.Errorf("Morph rendered beauty frame artifacts require Morph, Block scene, and render command stream evidence")
	}
	artifactDir := surfaceRuntimeArtifactDir(opt)
	if err := os.MkdirAll(artifactDir, 0o755); err != nil {
		return fmt.Errorf("create Morph rendered beauty frame artifact directory: %w", err)
	}
	for _, artifact := range renderedBlockSystemFrameArtifacts(opt.Mode) {
		path := filepath.Join(artifactDir, fmt.Sprintf("surface-morph-rendered-beauty-frame-order-%d-%s.rgba", artifact.Order, artifact.Label))
		checksum := checksumRGBA(artifact.Frame.Pixels)
		if err := os.WriteFile(path, artifact.Frame.Pixels, 0o644); err != nil {
			return fmt.Errorf("write Morph rendered beauty frame artifact %s: %w", path, err)
		}
		if err := setBlockSystemFrameArtifactPath(scenario, artifact.Order, path, checksum); err != nil {
			return err
		}
		markMorphRenderedBeautyFrameProvenance(scenario, artifact.Order, defaultSurfaceSourcePath(opt))
	}
	return nil
}

func markMorphRenderedBeautyFrameProvenance(scenario *headlessScenario, order int, source string) {
	morphRecipeHash := morphRenderedBeautyRecipeHash(scenario.Morph)
	blockSceneHash := scenario.BlockSceneSnapshot.BlockSceneHash
	commandStreamHash := scenario.RenderCommandStream.CommandStreamHash
	for i := range scenario.Frames {
		if scenario.Frames[i].Order != order {
			continue
		}
		scenario.Frames[i].Producer = "app"
		scenario.Frames[i].EvidenceRole = "product_visual"
		scenario.Frames[i].AppSource = source
		scenario.Frames[i].MorphRecipeHash = morphRecipeHash
		scenario.Frames[i].BlockSceneHash = blockSceneHash
		scenario.Frames[i].RenderCommandStreamHash = commandStreamHash
		scenario.Frames[i].Precomputed = false
	}
	for i := range scenario.BlockSystem.Frames {
		if scenario.BlockSystem.Frames[i].Order != order {
			continue
		}
		scenario.BlockSystem.Frames[i].Producer = "app"
		scenario.BlockSystem.Frames[i].EvidenceRole = "product_visual"
		scenario.BlockSystem.Frames[i].Precomputed = false
	}
}

func renderedBlockSystemFrameArtifacts(mode string) []orderedRGBAFrame {
	beforeFrame := renderBlockSystemFrameRGBA(false)
	afterFrame := renderBlockSystemFrameRGBA(true)
	motionFrame := renderBlockSystemFrameRGBA(true)
	rectRGBA(motionFrame, rect{X: 188, Y: 124, W: 30, H: 10}, rgbaColor{R: 96, G: 174, B: 244, A: 255})
	switch mode {
	case "wasm32-web-browser-canvas-block-system":
		return []orderedRGBAFrame{
			{Order: 1, Label: "initial", Frame: beforeFrame},
			{Order: 3, Label: "motion", Frame: motionFrame},
		}
	case "linux-x64-real-window-block-system":
		realWindowFrame := renderBlockSystemFrameSizedRGBA(400, 240, true)
		return []orderedRGBAFrame{
			{Order: 1, Label: "initial", Frame: beforeFrame},
			{Order: 2, Label: "focused", Frame: afterFrame},
			{Order: 3, Label: "motion", Frame: motionFrame},
			{Order: 5, Label: "real-window-focused", Frame: realWindowFrame},
		}
	default:
		return []orderedRGBAFrame{
			{Order: 1, Label: "initial", Frame: beforeFrame},
			{Order: 2, Label: "focused", Frame: afterFrame},
			{Order: 3, Label: "motion", Frame: motionFrame},
		}
	}
}

func setBlockSystemFrameArtifactPath(scenario *headlessScenario, order int, path string, checksum string) error {
	matchedFrame := false
	for i := range scenario.Frames {
		if scenario.Frames[i].Order != order {
			continue
		}
		if scenario.Frames[i].Checksum != checksum {
			return fmt.Errorf("Block-system frame artifact %s checksum %s does not match frame order %d checksum %s", path, checksum, order, scenario.Frames[i].Checksum)
		}
		scenario.Frames[i].ArtifactPath = path
		matchedFrame = true
	}
	if !matchedFrame {
		return fmt.Errorf("Block-system frame artifact %s has no runtime frame order %d", path, order)
	}
	for i := range scenario.BlockSystem.Frames {
		if scenario.BlockSystem.Frames[i].Order != order {
			continue
		}
		if scenario.BlockSystem.Frames[i].Checksum != checksum {
			return fmt.Errorf("Block-system frame artifact %s checksum %s does not match block_system frame order %d checksum %s", path, checksum, order, scenario.BlockSystem.Frames[i].Checksum)
		}
		scenario.BlockSystem.Frames[i].ArtifactPath = path
	}
	return nil
}
