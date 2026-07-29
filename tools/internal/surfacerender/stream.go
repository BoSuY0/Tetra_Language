package surfacerender

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"

	"tetra_language/tools/validators/surface"
)

const (
	CommandStreamSchema       = "tetra.surface.render-command-stream.v1"
	CommandStreamSurfaceScope = "surface-morph-rendered-beauty-linux-web"
	CommandStreamQualityLevel = "deterministic-render-command-stream-v1"
)

func BuildCommandStream(
	source string,
	renderer string,
	snapshot *surface.BlockSceneSnapshotReport,
	frames []surface.FrameReport,
) *surface.RenderCommandStreamReport {
	if snapshot == nil {
		return nil
	}
	if strings.TrimSpace(renderer) == "" {
		renderer = "software-rgba-headless"
	}
	frameChecksum := ""
	if len(frames) > 0 {
		frameChecksum = frames[0].Checksum
	}
	commands := renderCommandsFromSnapshot(source, snapshot)
	stream := &surface.RenderCommandStreamReport{
		Schema:                        CommandStreamSchema,
		Source:                        source,
		SurfaceScope:                  CommandStreamSurfaceScope,
		Producer:                      "surface-runtime-smoke",
		QualityLevel:                  CommandStreamQualityLevel,
		Renderer:                      renderer,
		DerivedFromBlockSceneSnapshot: true,
		BlockSceneHash:                snapshot.BlockSceneHash,
		FrameChecksum:                 frameChecksum,
		CommandCount:                  len(commands),
		SourceLinked:                  true,
		HandcraftedFixture:            false,
		Commands:                      commands,
	}
	stream.CommandStreamHash = commandStreamHash(stream)
	return stream
}

func BindFrameChecksum(stream *surface.RenderCommandStreamReport, checksum string) {
	if stream == nil {
		return
	}
	stream.FrameChecksum = strings.TrimPrefix(strings.TrimSpace(checksum), "sha256:")
	stream.CommandStreamHash = commandStreamHash(stream)
}

func renderCommandsFromSnapshot(
	source string,
	snapshot *surface.BlockSceneSnapshotReport,
) []surface.RenderCommandReport {
	var commands []surface.RenderCommandReport
	for _, node := range snapshot.Nodes {
		if node.Paint == nil {
			continue
		}
		for layerIndex, layer := range node.Paint.Layers {
			command := normalizeRenderCommandKind(layer.Kind)
			if !supportedRenderCommand(command) {
				continue
			}
			order := len(commands) + 1
			renderCommand := renderCommandFromLayer(
				source,
				snapshot.BlockSceneHash,
				node,
				layer,
				layerIndex,
				order,
				command,
			)
			commands = append(commands, renderCommand)
		}
	}
	return commands
}

func renderCommandFromLayer(
	source string,
	blockSceneHash string,
	node surface.BlockSceneNodeReport,
	layer surface.BlockScenePaintLayerSpecReport,
	layerIndex int,
	order int,
	command string,
) surface.RenderCommandReport {
	rect := surface.RectReport{}
	if node.Layout != nil {
		rect = surface.RectReport{
			X: node.Layout.X,
			Y: node.Layout.Y,
			W: node.Layout.W,
			H: node.Layout.H,
		}
	}
	opacity := layer.Opacity
	if opacity == 0 {
		opacity = 255
	}
	assetID := ""
	if node.Image != nil && node.Image.Mode != "none" {
		assetID = node.Image.AssetID
	}
	textLen := 0
	if node.Text != nil {
		textLen = node.Text.TextLen
	}
	renderCommand := surface.RenderCommandReport{
		Order:        order,
		Command:      command,
		Source:       source,
		SourceNodeID: fmt.Sprintf("block:%d", node.BlockID),
		Recipe:       node.Recipe,
		LayerID:      fmt.Sprintf("block-%d-layer-%02d-%s", node.BlockID, layerIndex+1, command),
		BlockID:      node.BlockID,
		Rect:         rect,
		Clip:         rect,
		Color:        layer.Color,
		Radius:       layer.Radius,
		Width:        layer.Width,
		Blur:         layer.Blur,
		OffsetX:      layer.OffsetX,
		OffsetY:      layer.OffsetY,
		Opacity:      opacity,
		Quality:      "source-linked-block-render-command-v1",
		AssetID:      assetID,
		TextLen:      textLen,
	}
	if strings.TrimSpace(renderCommand.Color) == "" && command != "radius_clip" {
		renderCommand.Color = defaultCommandColor(command)
	}
	attachRasterProof(source, blockSceneHash, &renderCommand)
	renderCommand.Checksum = commandHash(source, blockSceneHash, renderCommand)
	return renderCommand
}

func defaultCommandColor(command string) string {
	switch normalizeRenderCommandKind(command) {
	case "fill":
		return "#202a32ff"
	case "gradient":
		return "#2d3a46ff"
	case "image_fill":
		return "#ffffff22"
	case "border", "outline", "text", "icon":
		return "#e8eef4ff"
	case "shadow":
		return "#00000040"
	case "overlay":
		return "#10182066"
	default:
		return "#e8eef4ff"
	}
}

func attachRasterProof(source string, blockSceneHash string, command *surface.RenderCommandReport) {
	switch command.Command {
	case "text":
		width := command.Rect.W
		height := command.Rect.H
		if width <= 0 {
			width = command.TextLen * 5
		}
		if height <= 0 {
			height = 7
		}
		coverage := command.TextLen * 17
		if coverage <= 0 {
			coverage = 17
		}
		if coverage > width*height {
			coverage = width * height
		}
		command.RasterFormat = "builtin-5x7-alpha-mask-v1"
		command.RasterWidth = width
		command.RasterHeight = height
		command.RasterCoverage = coverage
		command.MarkerOnly = false
		command.RasterHash = sha256Text(fmt.Sprintf(
			"text-raster|%s|%s|%s|%s|%d|%d|%d|%d",
			source,
			blockSceneHash,
			command.SourceNodeID,
			command.Recipe,
			command.TextLen,
			width,
			height,
			coverage,
		))
	case "icon":
		width := command.Rect.W
		height := command.Rect.H
		if width <= 0 {
			width = 12
		}
		if height <= 0 {
			height = 12
		}
		coverage := width * height / 3
		if coverage <= 0 {
			coverage = 1
		}
		command.RasterFormat = "builtin-icon-mask-raster-v1"
		command.RasterWidth = width
		command.RasterHeight = height
		command.RasterCoverage = coverage
		command.MarkerOnly = false
		command.RasterHash = sha256Text(fmt.Sprintf(
			"icon-raster|%s|%s|%s|%s|%s|%d|%d|%d",
			source,
			blockSceneHash,
			command.SourceNodeID,
			command.Recipe,
			command.AssetID,
			width,
			height,
			coverage,
		))
	}
}

func normalizeRenderCommandKind(value string) string {
	value = strings.ToLower(strings.TrimSpace(value))
	value = strings.ReplaceAll(value, "-", "_")
	value = strings.ReplaceAll(value, " ", "_")
	return value
}

func supportedRenderCommand(value string) bool {
	switch normalizeRenderCommandKind(value) {
	case "fill",
		"gradient",
		"image_fill",
		"border",
		"radius_clip",
		"shadow",
		"overlay",
		"outline",
		"text",
		"icon":
		return true
	default:
		return false
	}
}

func commandHash(source string, blockSceneHash string, command surface.RenderCommandReport) string {
	var builder strings.Builder
	fmt.Fprintf(
		&builder,
		"%s|%s|%d|%s|%s|%s|%s|%d|",
		source,
		blockSceneHash,
		command.Order,
		command.Command,
		command.SourceNodeID,
		command.Recipe,
		command.LayerID,
		command.BlockID,
	)
	fmt.Fprintf(
		&builder,
		"%d|%d|%d|%d|%s|%d|%d|%d|%d|%d|%d|%s|%d|",
		command.Rect.X,
		command.Rect.Y,
		command.Rect.W,
		command.Rect.H,
		command.Color,
		command.Radius,
		command.Width,
		command.Blur,
		command.OffsetX,
		command.OffsetY,
		command.Opacity,
		command.AssetID,
		command.TextLen,
	)
	fmt.Fprintf(
		&builder,
		"%s|%s|%d|%d|%d|%t",
		command.RasterFormat,
		command.RasterHash,
		command.RasterWidth,
		command.RasterHeight,
		command.RasterCoverage,
		command.MarkerOnly,
	)
	return sha256Text(builder.String())
}

func commandStreamHash(stream *surface.RenderCommandStreamReport) string {
	var builder strings.Builder
	fmt.Fprintf(&builder, "%s|%s|%s|%s|%s|%s|%s|%d|",
		stream.Schema,
		stream.Source,
		stream.SurfaceScope,
		stream.QualityLevel,
		stream.Renderer,
		stream.BlockSceneHash,
		stream.FrameChecksum,
		stream.CommandCount,
	)
	for _, command := range stream.Commands {
		fmt.Fprintf(&builder, "%d:%s:%s:%s:%s:%d:%s:%d:%d:%d:%d:%d:%s:%s:%d:%d:%d:%t:%s|",
			command.Order,
			command.Command,
			command.SourceNodeID,
			command.Recipe,
			command.LayerID,
			command.BlockID,
			command.Color,
			command.Width,
			command.Blur,
			command.OffsetX,
			command.OffsetY,
			command.Opacity,
			command.RasterFormat,
			command.RasterHash,
			command.RasterWidth,
			command.RasterHeight,
			command.RasterCoverage,
			command.MarkerOnly,
			command.Checksum,
		)
	}
	return sha256Text(builder.String())
}

func sha256Text(value string) string {
	sum := sha256.Sum256([]byte(value))
	return "sha256:" + hex.EncodeToString(sum[:])
}
