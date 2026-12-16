// Package surfaceweb provides the browser runtime embedded in wasm32-web loaders.
package surfaceweb

import _ "embed"

//go:embed present.js
var presentSource string

//go:embed render_graph.js
var graphSource string

//go:embed atlas.js
var atlasSource string

//go:embed batch.js
var batchSource string

//go:embed semantics.js
var semanticsSource string

//go:embed host.js
var hostSource string

func BridgeSource() string {
	return presentSource + "\n" + graphSource + "\n" + atlasSource + "\n" +
		batchSource + "\n" + semanticsSource + "\n" + hostSource
}
