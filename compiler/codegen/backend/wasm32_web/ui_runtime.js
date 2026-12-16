function addLine(root, text) {
  const line = document.createElement("div");
  line.textContent = text;
  root.appendChild(line);
}

function parseInit(field) {
  if (field.type === "i32" || field.type === "u8" || field.type === "u16") {
    return Number.parseInt(field.init, 10) || 0;
  }
  if (field.type === "bool") {
    return field.init === "true";
  }
  if (field.type === "str" && field.init.length >= 2) {
    return field.init.slice(1, -1);
  }
  return field.init;
}

function initialState(bundle) {
  const state = {};
  for (const group of (bundle.states || [])) {
    const fields = {};
    for (const field of (group.fields || [])) {
      fields[field.name] = parseInit(field);
    }
    state[group.name] = fields;
  }
  return state;
}

function statePath(path) {
  const parts = String(path || "").split(".");
  if (parts.length !== 2 || parts[0] !== "state") {
    throw new Error("tetra_ui: unsupported state path: " + path);
  }
  return parts[1];
}

function stateForView(state, view) {
  return state[view.state_type] || {};
}

function fieldsForView(bundle, view) {
  const group = (bundle.states || []).find(
      (item) => item.name === view.state_type,
    );
  return group ? (group.fields || []) : [];
}

function firstMutableField(bundle, view) {
  const fields = fieldsForView(bundle, view);
  return fields.find((field) => field.mutable) || null;
}

function coerceFieldValue(field, value) {
  if (!field) {
    return value;
  }
  if (field.type === "i32" || field.type === "u8" || field.type === "u16") {
    return Number.parseInt(value, 10) || 0;
  }
  if (field.type === "bool") {
    return value === true || value === "true" || value === "1";
  }
  return String(value);
}

function parseOperationValue(viewState, value) {
  const text = String(value || "");
  if (text.startsWith("state.")) {
    return viewState[statePath(text)];
  }
  if (text.length >= 2 && text.startsWith("\"") && text.endsWith("\"")) {
    return text.slice(1, -1);
  }
  if (text === "true") {
    return true;
  }
  if (text === "false") {
    return false;
  }
  if (/^-?\d+$/.test(text)) {
    return Number.parseInt(text, 10);
  }
  return value;
}

function applyTetraCommand(state, view, command) {
  const viewState = stateForView(state, view);
  for (const op of (command.operations || [])) {
    const field = statePath(op.target);
    switch (op.kind) {
    case "state_add":
      viewState[field] = (Number(viewState[field]) || 0) + (Number(op.value) || 0);
      break;
    case "state_sub":
      viewState[field] = (Number(viewState[field]) || 0) - (Number(op.value) || 0);
      break;
    case "state_set":
      viewState[field] = parseOperationValue(viewState, op.value);
      break;
    default:
      throw new Error("tetra_ui: unsupported command operation: " + op.kind);
    }
  }
}

function bindingValue(state, view, binding) {
  const source = String(binding.source || "");
  if (source.startsWith("state.")) {
    return String(stateForView(state, view)[statePath(source)]);
  }
  return source;
}

function renderBindings(host, state, view) {
  const previous = host.getAttribute("data-tetra-redraw-count") || "0";
  const redrawCount = (Number.parseInt(previous, 10) || 0) + 1;
  host.setAttribute("data-tetra-redraw-count", String(redrawCount));
  host.setAttribute("data-tetra-redraw", "bindings");
  for (const node of host.querySelectorAll("[data-tetra-binding]")) {
    if (node.getAttribute("data-tetra-view") !== view.name) continue;
    const binding = (view.bindings || []).find(
      (item) => item.name === node.getAttribute("data-tetra-binding"),
    );
    if (binding) {
      node.textContent = "  bind " + binding.name + ": " + binding.type + " = " +
        bindingValue(state, view, binding);
    }
  }
  for (const input of host.querySelectorAll("[data-tetra-input-binding]")) {
    if (input.getAttribute("data-tetra-view") !== view.name) continue;
    const binding = (view.bindings || []).find(
      (item) => item.name === input.getAttribute("data-tetra-input-binding"),
    );
    if (binding) {
      input.value = bindingValue(state, view, binding);
    }
  }
}

function updateStateFromBindingInput(state, view, binding, value) {
  const source = String(binding.source || "");
  if (!source.startsWith("state.")) {
    return;
  }
  const viewState = stateForView(state, view);
  const field = statePath(source);
  if (binding.type === "i32" || binding.type === "u8" || binding.type === "u16") {
    viewState[field] = Number.parseInt(value, 10) || 0;
  } else if (binding.type === "bool") {
    viewState[field] = value === "true";
  } else {
    viewState[field] = String(value);
  }
}

function renderInputControl(host, state, view, binding) {
  if (!(binding.type === "str" || binding.type === "String")) {
    return;
  }
  const input = document.createElement("input");
  input.type = "text";
  input.setAttribute("data-tetra-kind", "input");
  input.setAttribute("data-tetra-event", "input");
  input.setAttribute("data-tetra-input-binding", binding.name);
  input.setAttribute("data-tetra-view", view.name);
  input.value = bindingValue(state, view, binding);
  input.addEventListener("input", () => {
    updateStateFromBindingInput(state, view, binding, input.value);
    renderBindings(host, state, view);
  });
  input.addEventListener("change", () => {
    updateStateFromBindingInput(state, view, binding, input.value);
    renderBindings(host, state, view);
  });
  host.appendChild(input);
}

function dispatchTetraEvent(host, state, view, event) {
  const command = (view.commands || []).find(
      (item) => item.name === event.command,
    );
  if (!command) {
    throw new Error("tetra_ui: unknown command: " + event.command);
  }
  applyTetraCommand(state, view, command);
  renderBindings(host, state, view);
}

function renderSelectControl(host, state, view, event) {
  addLine(host, "  event " + event.name + " -> " + event.command);
  const select = document.createElement("select");
  select.setAttribute("data-tetra-kind", "list");
  select.setAttribute("data-tetra-event", "select");
  const first = document.createElement("option");
  first.value = "item-1";
  first.textContent = "item-1";
  const second = document.createElement("option");
  second.value = "item-2";
  second.textContent = "item-2";
  select.appendChild(first);
  select.appendChild(second);
  const dispatch = () => dispatchTetraEvent(host, state, view, event);
  select.addEventListener("select", dispatch);
  select.addEventListener("change", dispatch);
  host.appendChild(select);
}

function accessibilityValue(entry) {
  return String(parseOperationValue({}, entry.value));
}

function applyAccessibilityMetadata(host, view) {
  for (const entry of (view.accessibility || [])) {
    const value = accessibilityValue(entry);
    host.setAttribute("data-tetra-accessibility-" + entry.name, value);
    if (entry.name === "role") {
      host.setAttribute("role", value);
    }
    if (entry.name === "label") {
      host.setAttribute("aria-label", value);
    }
  }
}

function styleValue(entry) {
  return String(parseOperationValue({}, entry.value));
}

function applyStyleMetadata(host, view) {
  for (const entry of (view.styles || [])) {
    const value = styleValue(entry);
    host.setAttribute("data-tetra-style-" + entry.name, value);
  }
}

function appendRuntimeControls(host, bundle, state, view) {
  const field = firstMutableField(bundle, view);
  const viewState = stateForView(state, view);
  const input = document.createElement("input");
  input.setAttribute("data-tetra-widget", "input");
  input.setAttribute("aria-label", "Tetra input");
  input.readOnly = !field;
  input.value = field ? String(viewState[field.name]) : "";
  const applyInput = () => {
    if (field) {
      viewState[field.name] = coerceFieldValue(field, input.value);
      renderBindings(host, state, view);
    }
    host.setAttribute("data-tetra-input-value", input.value);
  };
  input.addEventListener("input", applyInput);
  input.addEventListener("change", applyInput);
  host.appendChild(input);
  const select = document.createElement("select");
  select.setAttribute("data-tetra-widget", "list");
  for (const value of ["item-1", "item-2"]) {
    const option = document.createElement("option");
    option.value = value;
    option.textContent = value;
    select.appendChild(option);
  }
  select.addEventListener("change", () => {
    host.setAttribute("data-tetra-selected", select.value);
  });
  host.appendChild(select);
}

export async function mountTetraUI(root = document.body, uiURL = TETRA_UI_URL) {
  const response = await fetch(uiURL);
  if (!response.ok) {
    throw new Error("tetra_ui: failed to fetch metadata: " + response.status);
  }
  const bundle = await response.json();
  if (!bundle || bundle.schema !== "tetra.ui.v0.4.0") {
    throw new Error("tetra_ui: unsupported schema: " + String(bundle && bundle.schema));
  }
  const host = document.createElement("section");
  host.setAttribute("data-tetra-ui", "v1");
  host.setAttribute("data-tetra-widget", "panel");
  host.style.display = "block";
  host.style.minWidth = "320px";
  host.style.minHeight = "96px";
  const state = initialState(bundle);
  addLine(host, "Tetra UI Shell");
  addLine(host, "runtime: web command dispatch");
  for (const view of (bundle.views || [])) {
    applyStyleMetadata(host, view);
    applyAccessibilityMetadata(host, view);
    addLine(host, "view " + view.name + " (state: " + view.state_type + ")");
    for (const binding of (view.bindings || [])) {
      const line = document.createElement("div");
      line.setAttribute("data-tetra-binding", binding.name);
      line.setAttribute("data-tetra-view", view.name);
      line.textContent = "  bind " + binding.name + ": " + binding.type + " = " +
        bindingValue(state, view, binding);
      host.appendChild(line);
      if (fieldsForView(bundle, view).some(
        field => field.mutable && binding.source === "state." + field.name,
      )) {
        renderInputControl(host, state, view, binding);
      }
    }
    appendRuntimeControls(host, bundle, state, view);
    for (const event of (view.events || [])) {
      if (event.name === "select") {
        renderSelectControl(host, state, view, event);
        continue;
      }
      const button = document.createElement("button");
      button.type = "button";
      button.setAttribute("data-tetra-event", event.name);
      button.textContent = "event " + event.name + " -> " + event.command;
      button.addEventListener("click", () => {
        dispatchTetraEvent(host, state, view, event);
      });
      host.appendChild(button);
    }
  }
  root.appendChild(host);
  Promise.resolve().then(() => {
    host.setAttribute("data-tetra-async", "complete");
  });
  setTimeout(() => {
    host.setAttribute("data-tetra-timer", "tick");
    for (const view of (bundle.views || [])) {
      renderBindings(host, state, view);
    }
  }, 10);
  bundle.runtime = { host, state };
  return bundle;
}
