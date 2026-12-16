function createDefaultSurfaceHostV2Options(options) {
  const documentRef = globalThis.document;
  const root = options && options.surfaceRoot || (documentRef && documentRef.body);
  if (!documentRef || typeof documentRef.createElement !== "function" || !root ||
      typeof root.appendChild !== "function") return null;
  return {
    lifecycleTarget: options && options.lifecycleTarget || globalThis,
    clipboard: options && options.clipboard || null,
    storage: options && options.storage || null,
    settingsSink: options && options.settingsSink || null,
    frameTimingSink: options && options.frameTimingSink || null,
    frameMetricsSink: options && options.frameMetricsSink || null,
    profileSink: options && options.profileSink || null,
    diagnosticSink: options && options.diagnosticSink || null,
    gpuStateSink: options && options.gpuStateSink || null,
    enableWebGPU: !(options && options.enableWebGPU === false),
    synchronousPresent: Boolean(options && options.synchronousPresent),
    onPresent: options && options.onPresent || null,
    removeCanvasOnDestroy: true,
    createCanvas(spec, handle) {
      const canvas = documentRef.createElement("canvas");
      canvas.setAttribute("data-tetra-surface-window", String(handle | 0));
      canvas.tabIndex = 0;
      if (canvas.style) {
        canvas.style.width = options && options.fitSurfaceRoot === false
          ? spec.width26_6 / 64 + "px" : "100%";
        canvas.style.height = options && options.fitSurfaceRoot === false
          ? spec.height26_6 / 64 + "px" : "100%";
        canvas.style.display = "block";
      }
      root.appendChild(canvas);
      return canvas;
    },
    onApplicationStep(status) {
      if (options && typeof options.onApplicationStep === "function")
        options.onApplicationStep(status | 0);
    },
    accessibilitySink(handle, generation, payload) {
      if (options && typeof options.accessibilitySink === "function")
        options.accessibilitySink(handle | 0, generation | 0, payload);
    },
  };
}
