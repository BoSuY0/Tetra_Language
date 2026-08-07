"use strict";

const { app, BrowserWindow, Menu } = require("electron");
const { writeTargetReadyAck } = require("./action_ack");
const { createInteractiveActionChannel } = require("./action_channel");

Menu.setApplicationMenu(null);

function keyInput(value) {
  const parts = value.toLowerCase().split("+");
  const key = parts.pop();
  const modifiers = parts.map((part) => part === "ctrl" ? "control" : part);
  if (!key || modifiers.some((modifier) => !["control", "shift", "alt", "meta"].includes(modifier))) {
    throw new Error("unsupported Electron Studio action key");
  }
  return { keyCode: key === "escape" ? "Escape" : key.length === 1 ? key.toUpperCase() : key, modifiers };
}

async function rendererState(window) {
  return window.webContents.executeJavaScript(
    '({ready: document.documentElement.dataset.tetraReady === "true", paletteOpen: document.documentElement.dataset.paletteOpen === "true", active: document.activeElement && document.activeElement.dataset.tetraTarget || "", lastKey: document.documentElement.dataset.lastKey || ""})',
    true,
  );
}

async function awaitRendererFrame(window) {
  return window.webContents.executeJavaScript(
    'new Promise((resolve) => requestAnimationFrame(() => requestAnimationFrame(() => resolve({ready: document.documentElement.dataset.tetraReady === "true", paletteOpen: document.documentElement.dataset.paletteOpen === "true", active: document.activeElement && document.activeElement.dataset.tetraTarget || "", lastKey: document.documentElement.dataset.lastKey || ""}))))',
    true,
  );
}

function startInteractiveActions(window, channel) {
  let generation = 1n;
  channel.sendReady(generation, "electron-main-renderer-action-channel-v1");
  channel.start(async (command) => {
    if (command.kind === "close") {
      if (command.target !== "studio" || command.value !== "") throw new Error("invalid Electron Studio close action");
      setImmediate(() => window.close());
      return { completion: "closed", generation };
    }
    if (command.kind === "focus") {
      const selector = command.target === "editor" ? '[data-tetra-target="editor"]' : command.target === "command-palette" ? '[data-tetra-target="command-palette"]' : "";
      if (!selector || command.value !== "") throw new Error("invalid Electron Studio focus action");
      window.focus();
      window.webContents.focus();
      await window.webContents.executeJavaScript(`document.querySelector(${JSON.stringify(selector)}).focus()`, true);
      const state = await awaitRendererFrame(window);
      if (state.active !== command.target) throw new Error("Electron Studio focus action had no observable effect");
      generation++;
      return { completion: "presented", generation };
    }
    if (command.kind !== "key" || (command.value.toLowerCase() !== "ctrl+p" && command.value.toLowerCase() !== "escape")) {
      throw new Error("unsupported Electron Studio interactive action");
    }
    const before = await rendererState(window);
    const input = keyInput(command.value);
    window.webContents.sendInputEvent({ type: "keyDown", keyCode: input.keyCode, modifiers: input.modifiers });
    window.webContents.sendInputEvent({ type: "keyUp", keyCode: input.keyCode, modifiers: input.modifiers });
    const after = await awaitRendererFrame(window);
    if (!after.ready || (command.value.toLowerCase() === "ctrl+p" && before.paletteOpen === after.paletteOpen) ||
        (command.value.toLowerCase() === "escape" && after.paletteOpen)) {
      throw new Error(`Electron Studio key action had no observable frame effect: ${JSON.stringify({before, after, input})}`);
    }
    generation++;
    return { completion: "presented", generation };
  }, (error) => {
    console.error(error);
    app.exit(1);
  });
}

function createWindow() {
  const channel = createInteractiveActionChannel(process.env);
  let rendererLoaded = false;
  let showReady = false;
  let interactiveStarted = false;
  const window = new BrowserWindow({
    width: 1280,
    height: 800,
    useContentSize: true,
    frame: false,
    resizable: false,
    show: false,
    backgroundColor: "#1b222d",
    webPreferences: {
      nodeIntegration: false,
      contextIsolation: true,
      sandbox: true,
      webSecurity: true,
    },
  });
  const maybeStartInteractiveActions = async () => {
    if (!channel || !rendererLoaded || !showReady || interactiveStarted) return;
    interactiveStarted = true;
    window.show();
    window.focus();
    window.webContents.focus();
    const state = await awaitRendererFrame(window);
    if (!state.ready) throw new Error("Electron Studio visible renderer did not become ready");
    startInteractiveActions(window, channel);
  };
  window.webContents.once("did-finish-load", async () => {
    const rendererReady = await window.webContents.executeJavaScript(
      'document.documentElement.dataset.tetraReady === "true"',
      true,
    );
    if (!rendererReady) throw new Error("Electron Studio renderer did not become ready");
    rendererLoaded = true;
    if (channel) await maybeStartInteractiveActions();
    else writeTargetReadyAck(process.env);
  });
  window.once("ready-to-show", async () => {
    showReady = true;
    window.show();
    if (channel) await maybeStartInteractiveActions();
  });
  window.loadFile("index.html");
}

app.whenReady().then(createWindow);
app.on("window-all-closed", () => app.quit());
