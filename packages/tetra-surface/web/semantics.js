// Surface semantic packets carry explicit names and state, never editable text.
const webSurfaceRoles = new Map([
  [2, "group"], [5, "tablist"], [7, "button"], [8, "textbox"], [9, "button"],
  [10, "menu"], [11, "dialog"], [12, "progressbar"], [13, "status"], [17, "alert"],
  [18, "tab"], [19, "checkbox"], [20, "switch"], [21, "radiogroup"], [22, "radio"],
  [23, "slider"], [24, "slider"], [25, "separator"], [26, "listbox"], [27, "option"],
  [28, "menuitem"], [29, "button"], [30, "button"], [31, "button"], [32, "heading"],
  [33, "button"],
]);
const webSurfaceGroups = new Set([2, 5, 10, 11, 21, 26]);
let webSurfaceTreeID = 0;

function webSurfaceReadTree(bytes, focus) {
  webSurfaceCheck(bytes.length <= 8192, "semantics byte limit");
  const data = new DataView(bytes.buffer, bytes.byteOffset, bytes.length);
  const nodes = new Map();
  const word = offset => data.getInt32(offset, true);
  let at = 0;
  while (at < bytes.length) {
    webSurfaceCheck(nodes.size < 128 && at + 32 <= bytes.length, "semantics record limit");
    const id = word(at), role = word(at + 4), parent = word(at + 8), state = word(at + 12);
    const value = word(at + 16), min = word(at + 20), max = word(at + 24), len = word(at + 28);
    const extra = state >>> 1;
    at += 32;
    webSurfaceCheck(id > 0 && !nodes.has(id) && webSurfaceRoles.has(role) &&
      (parent === 0 || webSurfaceGroups.has(nodes.get(parent)?.role)) &&
      len > 0 && len + extra <= bytes.length - at,
      "semantics descriptor");
    if ([12, 23, 25].includes(role)) {
      webSurfaceCheck(min <= value && value <= max, "semantics value bounds");
    }
    if (role === 24) {
      webSurfaceCheck(min >= 0 && min <= value && value <= 100, "semantics range");
    }
    if (role === 27 && max) {
      webSurfaceCheck(value > 0 && value <= max, "semantics option position");
    }
    const label = webSurfaceDecode.decode(bytes.subarray(at, at + len));
    at += len;
    const valueText = extra ? webSurfaceDecode.decode(bytes.subarray(at, at + extra)) : "";
    webSurfaceCheck(!label.includes("\0") && !valueText.includes("\0"), "semantics label");
    const selected = !!(state & 1);
    nodes.set(id, { id, role, parent, selected, value, min, max, label, valueText });
    at += extra;
  }
  webSurfaceCheck(focus === 0 || nodes.has(focus), "semantics focus");
  return nodes;
}

function webSurfaceAria(element, name, value) {
  const key = "aria-" + name;
  if (value == null) element.removeAttribute(key);
  else if (element.getAttribute(key) !== String(value)) element.setAttribute(key, String(value));
}

function webSurfaceSetNode(element, info) {
  const { role, selected, value, min, max, label } = info;
  if (role === 13 || role === 17) {
    if (element.textContent !== label) element.textContent = label;
  } else webSurfaceAria(element, "label", label);
  if (role === 11) webSurfaceAria(element, "modal", true);
  if (role === 32) webSurfaceAria(element, "level", 1);
  if (role === 33) webSurfaceAria(element, "disabled", true);
  if (role === 18 || role === 27) webSurfaceAria(element, "selected", selected);
  if (role === 27 && max) {
    webSurfaceAria(element, "posinset", value);
    webSurfaceAria(element, "setsize", max);
  }
  if ([19, 20, 22].includes(role)) webSurfaceAria(element, "checked", selected);
  if (role === 29) webSurfaceAria(element, "pressed", selected);
  if ([9, 30, 31].includes(role)) webSurfaceAria(element, "expanded", selected);
  if (role === 9 || role === 31) {
    webSurfaceAria(element, "haspopup", role === 9 ? "listbox" : "menu");
  }
  if (role === 25) webSurfaceAria(element, "orientation", "vertical");
  if ([12, 23, 24, 25].includes(role)) {
    webSurfaceAria(element, "valuemin", role === 24 ? 0 : min);
    webSurfaceAria(element, "valuemax", role === 24 ? 100 : max);
    webSurfaceAria(element, "valuenow", value);
    const fallback = role === 24 ? min + "–" + value + "%" : null;
    webSurfaceAria(element, "valuetext", info.valueText || fallback);
  }
}

class WebSurfaceSemantics {
  constructor(window) {
    this.window = window;
    const { canvas } = window;
    this.elements = new Map();
    this.root = canvas.ownerDocument.createElement("div");
    this.root.id = "tetra-access-" + (++webSurfaceTreeID);
    this.root.style.cssText = "position:fixed;top:0;left:0;width:1px;height:1px;" +
      "clip-path:inset(50%);overflow:hidden;white-space:nowrap;pointer-events:none";
    canvas.parentNode.insertBefore(this.root, canvas.nextSibling);
    this.previous = ["role", "aria-owns", "aria-activedescendant"]
      .map(key => [key, canvas.getAttribute(key)]);
    const dispatch = (event, activate) => {
      const id = Number(event.target.dataset?.surfaceAction);
      if (!id || this.elements.get(id) !== event.target) return;
      window.canvas.focus({ preventScroll: true });
      window.event(16, [id, activate]);
    };
    this.root.addEventListener("focusin", event => dispatch(event, 0));
    this.root.addEventListener("click", event => dispatch(event, 1));
  }

  update(nodes, focus) {
    const { canvas } = this.window;
    canvas.setAttribute("role", "application");
    webSurfaceAria(canvas, "owns", this.root.id);
    this.focus = focus;
    for (const [id, element] of this.elements) {
      if (nodes.get(id)?.role !== element.surfaceRole) {
        element.remove();
        this.elements.delete(id);
      }
    }
    const order = new Map();
    this.active = null;
    for (const info of nodes.values()) {
      const { id, role, parent } = info;
      const container = parent === 0 ? this.root : this.elements.get(parent);
      let element = this.elements.get(id);
      if (!element) {
        element = canvas.ownerDocument.createElement("div");
        element.id = this.root.id + "-" + id;
        element.surfaceRole = role;
        element.setAttribute("role", webSurfaceRoles.get(role));
        if (![2, 5, 10, 11, 12, 13, 17, 21, 32, 33].includes(role)) {
          element.tabIndex = -1;
          element.dataset.surfaceAction = String(id);
        }
        this.elements.set(id, element);
      }
      const index = order.get(parent) || 0;
      if (container.children[index] !== element) {
        container.insertBefore(element, container.children[index] || null);
      }
      order.set(parent, index + 1);
      webSurfaceSetNode(element, info);
      if (id === focus || (role === 27 && parent === focus && info.selected)) {
        this.active = element.id;
      }
    }
    this.syncEditor();
  }

  syncEditor() {
    const { canvas, input } = this.window;
    for (const [id, element] of this.elements) {
      if (element.surfaceRole !== 8) continue;
      const editing = id === this.focus && !input.hidden;
      webSurfaceAria(element, "hidden", editing ? true : null);
      if (editing) webSurfaceAria(input, "label", element.getAttribute("aria-label"));
    }
    webSurfaceAria(canvas, "activedescendant", input.hidden ? this.active : null);
  }

  close() {
    this.root.remove();
    this.elements.clear();
    for (const [key, value] of this.previous) {
      if (value == null) this.window.canvas.removeAttribute(key);
      else this.window.canvas.setAttribute(key, value);
    }
  }
}
