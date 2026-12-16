function createSurfaceDevLifecycleTarget() {
  const listeners = new Map();
  return {
    addEventListener(name, listener) { listeners.set(name, listener); },
    removeEventListener(name, listener) {
      if (listeners.get(name) === listener) listeners.delete(name);
    },
    close() {
      const pagehide = listeners.get("pagehide");
      listeners.clear();
      if (typeof pagehide === "function") pagehide({ timeStamp: 0 });
    },
  };
}

function validateSurfaceDevManifest(manifest) {
  if (!manifest || manifest.schema !== "tetra.wasm-web-generation.v1" ||
      typeof manifest.generation_sha256 !== "string" ||
      !/^[0-9a-f]{64}$/.test(manifest.generation_sha256) ||
      !manifest.app || typeof manifest.app.file !== "string" || !manifest.app.file ||
      typeof manifest.app.sha256 !== "string" || !/^[0-9a-f]{64}$/.test(manifest.app.sha256) ||
      !Number.isInteger(manifest.app.bytes) || manifest.app.bytes <= 0 ||
      !Number.isInteger(manifest.surface_state_slots) || manifest.surface_state_slots <= 0 ||
      typeof manifest.surface_state_schema_sha256 !== "string" ||
      !/^[0-9a-f]{64}$/.test(manifest.surface_state_schema_sha256))
    throw new Error("tetra Surface dev: invalid generation manifest");
  return manifest;
}

async function verifiedSurfaceDevAppBytes(moduleURL, manifest) {
  const response = await fetch(moduleURL, { cache: "no-store" });
  if (!response.ok) throw new Error("tetra Surface dev: app fetch failed: " + response.status);
  const bytes = await response.arrayBuffer();
  if (bytes.byteLength !== manifest.app.bytes)
    throw new Error("tetra Surface dev: app byte length mismatch");
  const digest = await sha256Hex(bytes);
  if (digest !== manifest.app.sha256) throw new Error("tetra Surface dev: app SHA-256 mismatch");
  return bytes;
}

function surfaceDevNowMS() {
  return globalThis.performance && typeof globalThis.performance.now === "function"
    ? globalThis.performance.now() : Date.now();
}

async function instantiateSurfaceDevGeneration(moduleURL,
    manifest, options, root, lifecycleTarget, requireFirstPresent) {
  const startedMS = surfaceDevNowMS();
  const generation = validateSurfaceDevManifest(manifest);
  let firstPresentResolved = false;
  let resolveFirstPresent = null;
  let firstPresentTimer = 0;
  const firstPresent = new Promise((resolve) => { resolveFirstPresent = resolve; });
  const previousOnPresent = options && options.onPresent;
  const generationOptions = { ...(options || {}), surfaceRoot: root, lifecycleTarget,
    synchronousPresent: requireFirstPresent,
    onPresent(handle) {
      if (typeof previousOnPresent === "function") previousOnPresent(handle | 0);
      if (!firstPresentResolved) { firstPresentResolved = true; resolveFirstPresent(); }
    },
  };
  const surfaceHostV2 = createDefaultSurfaceHostV2Options(generationOptions);
  const textRuntimeURL = generationOptions.textRuntimeURL || null;
  const verifiedBytes = await verifiedSurfaceDevAppBytes(moduleURL, generation);
  const { instance } = await instantiateTetra(
    moduleURL, textRuntimeURL, null, surfaceHostV2, verifiedBytes);
  const instantiatedMS = surfaceDevNowMS();
  const tetraMain = instance.exports.tetra_main;
  if (typeof tetraMain !== "function")
    throw new Error("tetra Surface dev: candidate missing tetra_main");
  const status = tetraMain() | 0;
  if (status !== 0) throw new Error("tetra Surface dev: candidate startup failed: " + status);
  if (requireFirstPresent) {
    const configuredTimeout = Number(options && options.firstPresentTimeoutMS || 2000);
    const timeoutMS = Number.isFinite(configuredTimeout)
      ? Math.max(50, Math.min(10000, configuredTimeout)) : 2000;
    try {
      await Promise.race([firstPresent, new Promise((_, reject) => {
        firstPresentTimer = globalThis.setTimeout(() =>
          reject(new Error("tetra Surface dev: candidate first present timed out")), timeoutMS);
      })]);
    } finally { if (firstPresentTimer) globalThis.clearTimeout(firstPresentTimer); }
  }
  const presentedMS = surfaceDevNowMS();
  return { instance, manifest: generation, lifecycleTarget, timings: {
    instantiateMS: instantiatedMS - startedMS,
    startupAndFirstFrameMS: presentedMS - instantiatedMS,
  } };
}

export async function createTetraDevSession(moduleURL, manifest, options = null) {
  const documentRef = globalThis.document;
  const root = options && options.surfaceRoot || (documentRef && documentRef.body);
  if (!documentRef || typeof documentRef.createElement !== "function" || !root ||
      typeof root.appendChild !== "function" || typeof root.replaceChildren !== "function")
    throw new Error("tetra Surface dev: transactional presentation root is required");
  let activeLifecycle = createSurfaceDevLifecycleTarget();
  let active;
  let closed = false;
  try {
    active = await instantiateSurfaceDevGeneration(
      moduleURL, manifest, options, root, activeLifecycle, false);
  } catch (error) {
    activeLifecycle.close();
    throw error;
  }
  return {
    get instance() { return active.instance; },
    get manifest() { return active.manifest; },
    async reload(candidateURL, candidateManifest, candidateOptions = null) {
      const next = validateSurfaceDevManifest(candidateManifest);
      if (closed) throw new Error("tetra Surface dev: closed session");
      const current = active;
      if (next.surface_state_slots !== active.manifest.surface_state_slots ||
          next.surface_state_schema_sha256 !== active.manifest.surface_state_schema_sha256)
        throw new Error("tetra Surface dev: surface state schema mismatch");
      const candidateRoot = documentRef.createElement("div");
      const candidateLifecycle = createSurfaceDevLifecycleTarget();
      try {
        const merged = { ...(options || {}), ...(candidateOptions || {}) };
        const candidate = await instantiateSurfaceDevGeneration(
          candidateURL, next, merged, candidateRoot, candidateLifecycle, true);
        if (closed || active !== current) throw new Error("tetra Surface dev: stale candidate");
        const candidateChildren = Array.from(candidateRoot.children || []);
        if (candidateChildren.length === 0)
          throw new Error("tetra Surface dev: candidate produced no presentation resources");
        root.replaceChildren(...candidateChildren);
        activeLifecycle.close();
        activeLifecycle = candidateLifecycle;
        active = candidate;
        return { status: "committed", generation: next.generation_sha256,
          firstFramePresented: true, timings: candidate.timings };
      } catch (error) {
        candidateLifecycle.close();
        throw error;
      }
    },
    close() {
      if (closed) return;
      closed = true;
      activeLifecycle.close();
    },
  };
}

function surfaceDevArtifactURL(manifestURL, file, generation) {
  const url = new URL(file, manifestURL);
  url.searchParams.set("generation", generation);
  return url;
}

export async function watchTetraDevGenerations(manifestURL, options = null) {
  const resolvedManifestURL = manifestURL instanceof URL
    ? manifestURL : new URL(manifestURL, import.meta.url);
  const readManifest = async () => {
    const response = await fetch(resolvedManifestURL, { cache: "no-store" });
    if (!response.ok)
      throw new Error("tetra Surface dev: manifest fetch failed: " + response.status);
    return validateSurfaceDevManifest(await response.json());
  };
  const generationOptions = (manifest) => ({ ...(options || {}),
    textRuntimeURL: manifest.text_runtime ? surfaceDevArtifactURL(
      resolvedManifestURL, manifest.text_runtime.file, manifest.generation_sha256) : null,
  });
  let activeManifest = await readManifest();
  const initialURL = surfaceDevArtifactURL(
    resolvedManifestURL, activeManifest.app.file, activeManifest.generation_sha256);
  const session = await createTetraDevSession(
    initialURL, activeManifest, generationOptions(activeManifest));
  const interval = Math.max(50, Math.min(5000, Number(options && options.pollIntervalMS || 100)));
  let closed = false, timer = 0;
  const schedule = () => { if (!closed) timer = globalThis.setTimeout(poll, interval); };
  const poll = async () => {
    try {
      const next = await readManifest();
      if (next.generation_sha256 !== activeManifest.generation_sha256) {
        const candidateURL = surfaceDevArtifactURL(
          resolvedManifestURL, next.app.file, next.generation_sha256);
        const result = await session.reload(candidateURL, next, generationOptions(next));
        activeManifest = next;
        if (options && typeof options.onReload === "function") options.onReload(result);
      }
    } catch (error) {
      if (options && typeof options.onError === "function") options.onError(error);
    } finally { schedule(); }
  };
  schedule();
  return { session, close() {
    if (closed) return;
    closed = true;
    if (timer) globalThis.clearTimeout(timer);
    session.close();
  } };
}
