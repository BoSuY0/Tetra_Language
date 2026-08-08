// Provenance-only Electron entry fixture. It is not performance or visual
// equivalence evidence for Tetra Studio.
const { app } = require("electron");

app.whenReady().then(() => app.quit());
