"use strict";

const palette = document.getElementById("palette");
const command = document.getElementById("command");

function setPalette(open) {
  palette.hidden = !open;
  command.setAttribute("aria-expanded", String(open));
  document.documentElement.dataset.paletteOpen = String(open);
}

command.addEventListener("click", () => setPalette(palette.hidden));
document.addEventListener("keydown", (event) => {
  document.documentElement.dataset.lastKey = `${event.key}|${event.ctrlKey}|${event.metaKey}`;
  if (event.ctrlKey && event.key.toLowerCase() === "p") {
    event.preventDefault();
    setPalette(true);
  }
  if (event.key === "Escape") setPalette(false);
});

document.documentElement.dataset.tetraReady = "true";
document.documentElement.dataset.paletteOpen = "false";
document.documentElement.dataset.lastKey = "";
