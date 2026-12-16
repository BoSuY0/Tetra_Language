package wasm32_web

import (
	_ "embed"
	"strings"
)

// The seed and native compiler use the same browser dispatch implementation.
//
//go:embed ui_runtime.js
var uiRuntime string

func UIModule(uiJSONFile string) []byte {
	if uiJSONFile == "" {
		uiJSONFile = "app.ui.json"
	}
	name := escapeJSLiteral(uiJSONFile)
	header := "const TETRA_UI_URL = new URL(\"" + name + "\", import.meta.url);\n\n"
	return []byte(header + uiRuntime)
}

func UIHTMLPage(
	wasmFileName string,
	loaderFileName string,
	uiModuleFileName string,
) []byte {
	if wasmFileName == "" {
		wasmFileName = "app.wasm"
	}
	if loaderFileName == "" {
		loaderFileName = "app.mjs"
	}
	if uiModuleFileName == "" {
		uiModuleFileName = "app.ui.web.mjs"
	}
	wasmFileName = escapeJSLiteral(wasmFileName)
	loaderFileName = escapeJSLiteral(loaderFileName)
	uiModuleFileName = escapeJSLiteral(uiModuleFileName)
	html := strings.Join([]string{
		"<!doctype html>",
		"<html lang=\"en\">",
		"<head>",
		"  <meta charset=\"utf-8\">",
		"  <meta name=\"viewport\" content=\"width=device-width, initial-scale=1\">",
		"  <title>Tetra UI Preview</title>",
		"</head>",
		"<body>",
		"  <main id=\"app\">Loading...</main>",
		"  <script type=\"module\">",
		"    import { runTetra } from \"./" + loaderFileName + "\";",
		"    import { mountTetraUI } from \"./" + uiModuleFileName + "\";",
		"    const root = document.getElementById(\"app\");",
		"    try {",
		"      await mountTetraUI(root);",
		"      const exitCode = await runTetra(new URL(\"./" + wasmFileName + "\", import.meta.url), { surfaceRoot: root });",
		"      const done = document.createElement(\"div\");",
		"      done.textContent = \"tetra_main exit=\" + (exitCode | 0);",
		"      root.appendChild(done);",
		"    } catch (err) {",
		"      root.textContent = String(err);",
		"    }",
		"  </script>",
		"</body>",
		"</html>",
	}, "\n")
	return []byte(html + "\n")
}

func SurfaceHTMLPage(wasmFileName string, loaderFileName string) []byte {
	if wasmFileName == "" {
		wasmFileName = "app.wasm"
	}
	if loaderFileName == "" {
		loaderFileName = "app.mjs"
	}
	wasmFileName = escapeJSLiteral(wasmFileName)
	loaderFileName = escapeJSLiteral(loaderFileName)
	html := strings.Join([]string{
		"<!doctype html>",
		"<html lang=\"en\">",
		"<head>",
		"  <meta charset=\"utf-8\">",
		"  <meta name=\"viewport\" content=\"width=device-width, initial-scale=1\">",
		"  <title>Tetra Surface</title>",
		"  <style>",
		"    html,body,#tetra-surface-root{margin:0;width:100%;height:100%;overflow:hidden}",
		"    body{background:#131520;color:#efeffb;font:16px system-ui}",
		"  </style>",
		"</head>",
		"<body>",
		"  <main id=\"tetra-surface-root\" aria-label=\"Tetra Surface\"></main>",
		"  <script type=\"module\">",
		"    import { runTetra } from \"./" + loaderFileName + "\";",
		"    const root = document.getElementById(\"tetra-surface-root\");",
		"    try {",
		"      const url = new URL(\"./" + wasmFileName + "\", import.meta.url);",
		"      const options = { surfaceRoot: root, surfaceWeb: { fillRoot: true } };",
		"      const status = await runTetra(url, options);",
		"      if ((status | 0) !== 0) throw new Error(\"tetra_main exit=\" + (status | 0));",
		"    } catch (error) {",
		"      root.textContent = String(error);",
		"      root.setAttribute(\"role\", \"alert\");",
		"    }",
		"  </script>",
		"</body>",
		"</html>",
	}, "\n")
	return []byte(html + "\n")
}
