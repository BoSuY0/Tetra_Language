package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"tetra_language/tools/validators/surface"
)

func collectSurfaceClaimEvidence(files []string, gitHead string) surfaceClaimEvidence {
	var evidence surfaceClaimEvidence
	for _, path := range files {
		if !strings.Contains(filepath.ToSlash(path), "/reports/") {
			continue
		}
		raw, err := os.ReadFile(path)
		if err != nil || !utf8.Valid(raw) {
			continue
		}
		lower := strings.ToLower(string(raw))
		if hasTargetHostProductionEvidence(lower, "windows") {
			evidence.WindowsProductionTargetHost = true
		}
		if hasTargetHostProductionEvidence(lower, "macos") {
			evidence.MacOSProductionTargetHost = true
		}
		if report, ok := morphRenderedBeautyClaimReport(raw); ok && report.GitHead == gitHead &&
			report.GitCommit == gitHead {
			evidence.MorphRenderedBeautySameHead = true
			if report.ProductClaim && report.FinalSignoff {
				evidence.MorphRenderedBeautyProduct = true
			}
		}
		if hasStrictNativeSurfaceHostEvidence(raw) {
			evidence.NativeSurfaceHostStrict = true
		}
	}
	return evidence
}

func morphRenderedBeautyClaimReport(raw []byte) (surface.MorphRenderedBeautyReport, bool) {
	var meta struct {
		Schema string `json:"schema"`
	}
	if err := json.Unmarshal(raw, &meta); err != nil {
		return surface.MorphRenderedBeautyReport{}, false
	}
	if meta.Schema != surface.MorphRenderedBeautyReportSchemaV1 {
		return surface.MorphRenderedBeautyReport{}, false
	}
	var report surface.MorphRenderedBeautyReport
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&report); err != nil {
		return surface.MorphRenderedBeautyReport{}, false
	}
	if err := surface.ValidateMorphRenderedBeautyReportValue(report); err != nil {
		return surface.MorphRenderedBeautyReport{}, false
	}
	return report, true
}

func hasTargetHostProductionEvidence(lower string, target string) bool {
	return strings.Contains(lower, target) &&
		strings.Contains(lower, "real_window") &&
		strings.Contains(lower, "true") &&
		strings.Contains(lower, "production_claim") &&
		strings.Contains(lower, "true")
}

func hasStrictNativeSurfaceHostEvidence(raw []byte) bool {
	var report struct {
		Schema       string `json:"schema"`
		Target       string `json:"target"`
		Runtime      string `json:"runtime"`
		HostEvidence struct {
			Level                     string `json:"level"`
			Backend                   string `json:"backend"`
			Framebuffer               bool   `json:"framebuffer"`
			RealWindow                bool   `json:"real_window"`
			NativeInput               bool   `json:"native_input"`
			UserFacingPlatformWidgets bool   `json:"user_facing_platform_widgets"`
		} `json:"host_evidence"`
		NativeSurfaceHost *surface.NativeSurfaceHostReport `json:"native_surface_host"`
	}
	if err := json.Unmarshal(raw, &report); err != nil {
		return false
	}
	evidence := report.NativeSurfaceHost
	if report.Schema != surface.SchemaV1 || evidence == nil {
		return false
	}
	return report.Target == "linux-x64" &&
		report.Runtime == "surface-linux-x64" &&
		report.HostEvidence.Level == surface.NativeSurfaceHostLevelLinuxX64 &&
		report.HostEvidence.Backend == surface.NativeSurfaceHostBackendWayland &&
		report.HostEvidence.Framebuffer &&
		report.HostEvidence.RealWindow &&
		report.HostEvidence.NativeInput &&
		!report.HostEvidence.UserFacingPlatformWidgets &&
		evidence.Schema == surface.NativeSurfaceHostSchemaV1 &&
		evidence.Host == "wayland" &&
		evidence.Protocol == surface.NativeSurfaceHostProtocolV1 &&
		evidence.AppProcessKind == "compiled-linux-x64-tetra-app" &&
		evidence.HostProcessKind == "tetra-surface-host-wayland" &&
		evidence.AppPID > 0 &&
		evidence.HostPID > 0 &&
		evidence.AppPID != evidence.HostPID &&
		evidence.SurfaceOpenFromApp &&
		evidence.PollEventFromHost &&
		evidence.PresentFromAppRGBA &&
		evidence.AppLoopObserved &&
		evidence.RealWindow &&
		evidence.RealCloseEvent &&
		evidence.RealPointerEventCount > 0 &&
		evidence.RealKeyEventCount > 0 &&
		evidence.PresentedFrameCount >= 2 &&
		!evidence.PreRenderedFrameSource &&
		evidence.DeliveryPath == "compiled-tetra-app-to-wayland-surface"
}
