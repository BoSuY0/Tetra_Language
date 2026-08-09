package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"

	"tetra_language/tools/internal/roadmapschemastore"
)

const (
	currentManifest    = "docs/contracts/release/v1-roadmap-current-schema-store.v1.json"
	historicalManifest = "docs/contracts/release/archive/" +
		"v1-roadmap-historical-schema-store.v5.json"
	currentManifestSHA = "6817b33bdeeb4317c364e9840c7971bd" +
		"ae888319ae496f4f7d0ec982893b9920"
	currentStoreID = "f96246c658109a00a08ccd3b613d11e9" +
		"0b5454b88000565f8c37bc1c2121d56b"
	historicalManifestSHA = "44f988e355237f7d04a70a11f8830e0" +
		"7364206097c0b46ad949b4165401e9f58"
	historicalStoreID = "4a82ab250300192196681efeef374a9a7" +
		"f93759dcf47514af691904922fd5e2b"
	historicalControllerSourceSetID = "d3cce29219032dcfefe1812d8079121e" +
		"e98270440c4ee29ab69116b90dba8bf6"
	historicalEntrypointSHA = "ae3b4df53a7ab3a4ff6ce1cff34316a" +
		"4816f1772099b05ebac95d562838dd646"
)

type replayReceipt struct {
	Schema            string `json:"schema"`
	CurrentStoreID    string `json:"current_store_id"`
	HistoricalStoreID string `json:"historical_store_id"`
	Result            string `json:"result"`
}

func run(rootPath string) error {
	root, err := os.Open(rootPath)
	if err != nil {
		return fmt.Errorf("open repository root: %w", err)
	}
	defer root.Close()
	info, err := root.Stat()
	if err != nil || !info.IsDir() {
		return fmt.Errorf("repository root is not a directory")
	}
	currentRaw, err := os.ReadFile(filepath.Join(rootPath, currentManifest))
	if err != nil {
		return fmt.Errorf("read current manifest: %w", err)
	}
	historicalRaw, err := os.ReadFile(filepath.Join(rootPath, historicalManifest))
	if err != nil {
		return fmt.Errorf("read historical manifest: %w", err)
	}
	current, err := roadmapschemastore.NewCurrentV2(
		root, currentRaw, roadmapschemastore.CurrentV2Authority{
			ManifestSHA256: currentManifestSHA,
			StoreID:        currentStoreID,
		},
	)
	if err != nil {
		return fmt.Errorf("replay CurrentV2: %w", err)
	}
	defer current.Close()
	historical, err := roadmapschemastore.NewHistoricalV1(
		root, historicalRaw, roadmapschemastore.HistoricalV1Authority{
			ManifestSHA256:        historicalManifestSHA,
			StoreID:               historicalStoreID,
			ControllerSourceSetID: historicalControllerSourceSetID,
			EntrypointSHA256:      historicalEntrypointSHA,
		},
	)
	if err != nil {
		return fmt.Errorf("replay HistoricalV1: %w", err)
	}
	defer historical.Close()
	receipt := replayReceipt{
		Schema:            "tetra.roadmap.schema-closure-replay.v2",
		CurrentStoreID:    current.StoreID(),
		HistoricalStoreID: historical.StoreID(),
		Result:            "PASS",
	}
	encoder := json.NewEncoder(os.Stdout)
	encoder.SetEscapeHTML(false)
	if err := encoder.Encode(receipt); err != nil {
		return fmt.Errorf("write replay receipt: %w", err)
	}
	return nil
}

func main() {
	root := flag.String("root", ".", "repository root")
	flag.Parse()
	if flag.NArg() != 0 {
		fmt.Fprintln(os.Stderr, "replay failed: positional arguments are forbidden")
		os.Exit(2)
	}
	if err := run(*root); err != nil {
		fmt.Fprintf(os.Stderr, "replay failed: %v\n", err)
		os.Exit(1)
	}
}
