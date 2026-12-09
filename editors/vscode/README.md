<p align="center">
  <img src="icon.svg" alt="Tetra Language logo" width="96">
</p>

# Tetra for VS Code

Install the extension dependencies with `npm install` in this directory. Open this directory
in VS Code and run the **Launch Tetra extension** configuration to start an Extension
Development Host. In that host, open a Tetra project with a trusted workspace.

Set `tetra.executable` if `tetra` is absent from `PATH`. The extension starts `tetra lsp --stdio`.
Format Document uses `tetra fmt` for a saved file and the language server for an unsaved buffer.

On Linux x86-64, install CodeLLDB or the Microsoft C/C++ extension. Run **Tetra: Debug Project
with CodeLLDB** or **Tetra: Debug Project with C/C++** from the command palette. The command
builds the current capsule with `-g` and starts the chosen debug adapter.
