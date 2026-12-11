package lsp

import (
	"context"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"sync"
	"time"

	"tetra_language/compiler"
)

// WorkspaceResolver maps editor buffers to physical source graphs without fetching packages.
type WorkspaceResolver func(context.Context, []string, map[string][]byte) WorkspaceSources

type WorkspaceSources struct {
	Files            []compiler.LSPEditorFile
	Options          map[string]compiler.WorldOptions
	EditableCapsules map[string]CapsuleDocument
}

type CapsuleDocument struct {
	Path string
	Text string
}

type lspWorkspaceView struct {
	resolve  WorkspaceResolver
	ctx      context.Context
	once     sync.Once
	roots    []string
	docs     map[string]lspOpenDocument
	index    *compiler.LSPIndex
	analysis map[string]compiler.LSPAnalysis
	capsules map[string]CapsuleDocument
	uri      map[string]string
}

type lspBackground struct {
	resolve WorkspaceResolver
	mu      sync.Mutex
	out     io.Writer
	roots   []string
	view    *lspWorkspaceView
	cancel  context.CancelFunc
	timer   *time.Timer
	queue   chan struct{}
	jobs    sync.WaitGroup
	active  map[string]context.CancelFunc
	closed  bool
}

func newLSPBackground(out io.Writer, resolve WorkspaceResolver) *lspBackground {
	return &lspBackground{
		out: out, resolve: resolve, queue: make(chan struct{}, 1),
		active: map[string]context.CancelFunc{},
	}
}

func (bg *lspBackground) replace(docs map[string]lspOpenDocument) {
	bg.mu.Lock()
	defer bg.mu.Unlock()
	if bg.timer != nil {
		bg.timer.Stop()
	}
	if bg.cancel != nil {
		bg.cancel()
	}
	ctx, cancel := context.WithCancel(context.Background())
	view := &lspWorkspaceView{ctx: ctx, resolve: bg.resolve, roots: append([]string(nil), bg.roots...),
		docs: make(map[string]lspOpenDocument, len(docs))}
	for uri, doc := range docs {
		view.docs[uri] = doc
	}
	bg.view, bg.cancel = view, cancel
	bg.timer = time.AfterFunc(100*time.Millisecond, func() { bg.publish(view) })
}

func (bg *lspBackground) load(view *lspWorkspaceView) {
	view.once.Do(func() {
		select {
		case <-view.ctx.Done():
			return
		case bg.queue <- struct{}{}:
			defer func() { <-bg.queue }()
		}
		view.build()
	})
}

func (bg *lspBackground) publish(view *lspWorkspaceView) {
	bg.mu.Lock()
	if bg.closed || bg.view != view {
		bg.mu.Unlock()
		return
	}
	bg.jobs.Add(1)
	bg.mu.Unlock()
	defer bg.jobs.Done()
	bg.load(view)
	bg.mu.Lock()
	defer bg.mu.Unlock()
	if bg.closed || bg.view != view || view.ctx.Err() != nil {
		return
	}
	for uri, doc := range view.docs {
		params := map[string]any{
			"uri": uri, "diagnostics": lspDiagnostics(view.analysis[uri].Diagnostics, doc.Text),
		}
		if doc.Version != nil {
			params["version"] = *doc.Version
		}
		_ = writeLSPNotification(bg.out, "textDocument/publishDiagnostics", params)
	}
}

func (bg *lspBackground) request(req lspRequest, fn func(*lspWorkspaceView) any) {
	if req.ID == nil {
		return
	}
	bg.mu.Lock()
	defer bg.mu.Unlock()
	if bg.closed {
		return
	}
	key := lspRequestKey(req.ID.JSONValue())
	if old := bg.active[key]; old != nil {
		_ = writeLSPRequestError(bg.out, req, lspErrorInvalidRequest, "request ID is already active")
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	bg.active[key] = cancel
	view := bg.view
	bg.jobs.Add(1)
	go func() {
		defer bg.jobs.Done()
		defer cancel()
		var result any
		if view != nil && ctx.Err() == nil {
			bg.load(view)
			if ctx.Err() == nil && view.ctx.Err() == nil {
				result = fn(view)
			}
		}
		bg.mu.Lock()
		defer bg.mu.Unlock()
		delete(bg.active, key)
		switch {
		case bg.closed:
		case ctx.Err() != nil:
			_ = writeLSPRequestError(bg.out, req, -32800, "request canceled")
		case view != nil && view.ctx.Err() != nil:
			_ = writeLSPRequestError(bg.out, req, -32801, "document changed during analysis")
		default:
			_ = writeLSPResponse(bg.out, req.ID.JSONValue(), result)
		}
	}()
}

func (bg *lspBackground) cancelRequest(id any) {
	bg.mu.Lock()
	defer bg.mu.Unlock()
	if cancel := bg.active[lspRequestKey(id)]; cancel != nil {
		cancel()
	}
}

func (bg *lspBackground) close() {
	bg.mu.Lock()
	bg.closed = true
	if bg.timer != nil {
		bg.timer.Stop()
	}
	if bg.cancel != nil {
		bg.cancel()
	}
	for _, cancel := range bg.active {
		cancel()
	}
	bg.mu.Unlock()
	bg.jobs.Wait()
}

func lspPath(uri string) string {
	u, err := url.Parse(uri)
	if err == nil && u.Scheme == "file" && (u.Host == "" || u.Host == "localhost") &&
		filepath.IsAbs(u.Path) {
		return filepath.Clean(u.Path)
	}
	return uri
}

func (view *lspWorkspaceView) pathURI(path string) string {
	if uri := view.uri[path]; uri != "" {
		return uri
	}
	return (&url.URL{Scheme: "file", Path: path}).String()
}

func (view *lspWorkspaceView) build() {
	view.analysis, view.uri = map[string]compiler.LSPAnalysis{}, map[string]string{}
	overlay := map[string][]byte{}
	for uri, doc := range view.docs {
		path := lspPath(uri)
		view.uri[path] = uri
		overlay[path] = []byte(doc.Text)
	}
	sources := WorkspaceSources{}
	if view.resolve != nil {
		sources = view.resolve(view.ctx, view.roots, overlay)
	} else {
		for path, source := range overlay {
			sources.Files = append(sources.Files, compiler.LSPEditorFile{Path: path, Source: source})
		}
	}
	localTypes := compiler.LSPLocalTypes{}
	view.capsules = sources.EditableCapsules
	indexed := map[string]bool{}
	for _, file := range sources.Files {
		indexed[file.Path] = true
	}
	for uri, doc := range view.docs {
		if view.ctx.Err() != nil {
			return
		}
		path := lspPath(uri)
		if base := filepath.Base(path); base == compiler.CapsuleFileName || base == "Tetra.workspace" ||
			base == compiler.LegacyCapsuleFileName {
			continue
		}
		opt := sources.Options[path]
		opt.Overlay = overlay
		opt.Context = view.ctx
		if !filepath.IsAbs(path) {
			path = uri
		}
		analysis, err := compiler.AnalyzeLSPOverlay([]byte(doc.Text), path, opt)
		if err != nil {
			analysis.Diagnostics = []compiler.Diagnostic{compiler.DiagnosticFromError(err)}
		}
		view.analysis[uri] = analysis
		for _, path := range analysis.ImportedFiles {
			if !indexed[path] && len(sources.Files) < 8192 {
				if file, ok := lspReadOnlySource(path); ok {
					sources.Files = append(sources.Files, file)
					indexed[path] = true
				}
			}
		}
		for scope, types := range analysis.LocalTypes {
			localTypes[scope] = types
		}
	}
	for i := range sources.Files {
		sources.Files[i].Types = localTypes
	}
	view.index = compiler.BuildLSPIndex(view.ctx, sources.Files)
}

func lspReadOnlySource(path string) (compiler.LSPEditorFile, bool) {
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() > 1<<20 {
		return compiler.LSPEditorFile{}, false
	}
	raw, err := os.ReadFile(path)
	return compiler.LSPEditorFile{Path: path, Source: raw, ReadOnly: true}, err == nil
}

func lspRequestKey(id any) string { return fmt.Sprintf("%T:%v", id, id) }
