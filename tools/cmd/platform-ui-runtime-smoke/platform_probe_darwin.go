//go:build darwin

package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
)

func runPlatformWindowProbe(target string) (platformWindowProbeResult, error) {
	if target != "macos-x64" {
		return platformWindowProbeResult{}, fmt.Errorf(
			"macOS platform probe cannot run target %s",
			target,
		)
	}
	tmpDir, err := os.MkdirTemp("", "tetra-platform-ui-appkit-*")
	if err != nil {
		return platformWindowProbeResult{}, err
	}
	defer os.RemoveAll(tmpDir)
	sourcePath := filepath.Join(tmpDir, "probe.swift")
	binPath := filepath.Join(tmpDir, "probe")
	source := ("import AppKit\nimport Darwin\n\nlet app = NSApplication.shared" +
		"\napp.setActivationPolicy(.regular)\n\nfinal class Handler: NS" +
		"Object {\n    var clicked = false\n    weak var title: NSTextF" +
		"ield?\n\n    @objc func save(_ sender: NSButton) {\n        cl" +
		"icked = true\n        title?.stringValue = \"Saved\"\n    }\n}" +
		"\n\nlet rect = NSRect(x: 0, y: 0, width: 320, height: 200)\nle" +
		"t window = NSWindow(contentRect: rect, styleMask: [.titled, .c" +
		"losable], backing: .buffered, defer: false)\nwindow.title = \"" +
		"Tetra UI Runtime Smoke\"\nlet root = NSStackView(frame: NSRect" +
		"(x: 0, y: 0, width: 320, height: 200))\nroot.orientation = .ve" +
		"rtical\nroot.alignment = .leading\nroot.spacing = 8\nroot.edge" +
		"Insets = NSEdgeInsets(top: 12, left: 12, bottom: 12, right: 12" +
		")\nlet title = NSTextField(labelWithString: \"Editing\")\nlet " +
		"input = NSTextField(string: \"tetra\")\nlet list = NSPopUpButt" +
		"on(frame: .zero, pullsDown: false)\nlist.addItems(withTitles: " +
		"[\"item-1\", \"item-2\"])\nlet button = NSButton(title: \"Save" +
		"\", target: nil, action: nil)\nlet handler = Handler()\nhandle" +
		"r.title = title\nbutton.target = handler\nbutton.action = #sel" +
		"ector(Handler.save(_:))\nroot.addArrangedSubview(title)\nroot." +
		"addArrangedSubview(input)\nroot.addArrangedSubview(list)\nroot" +
		".addArrangedSubview(button)\nwindow.contentView = root\nwindow" +
		".layoutIfNeeded()\nwindow.makeKeyAndOrderFront(nil)\ninput.bec" +
		"omeFirstResponder()\ninput.stringValue = \"tetra-ui\"\nlist.se" +
		"lectItem(at: 1)\nlet actionSent = app.sendAction(#selector(Han" +
		"dler.save(_:)), to: handler, from: button)\nvar timerFired = f" +
		"alse\nlet timer = Timer(timeInterval: 0.01, repeats: false) { " +
		"_ in\n    timerFired = true\n    title.stringValue = \"Saved a" +
		"fter timer\"\n    window.contentView?.needsDisplay = true\n}\n" +
		"RunLoop.current.add(timer, forMode: .default)\nlet until = Dat" +
		"e().addingTimeInterval(1.0)\nwhile !timerFired && Date() < unt" +
		"il {\n    if let event = app.nextEvent(matching: .any, until: " +
		"Date().addingTimeInterval(0.01), inMode: .default, dequeue: tr" +
		"ue) {\n        app.sendEvent(event)\n    }\n    RunLoop.curren" +
		"t.run(mode: .default, before: Date().addingTimeInterval(0.01))" +
		"\n}\nif !actionSent || !handler.clicked || !timerFired || inpu" +
		"t.stringValue != \"tetra-ui\" || list.titleOfSelectedItem != " +
		"\"item-2\" {\n    fputs(\"AppKit UI runtime probe did not disp" +
		"atch expected state changes actionSent=\\(actionSent) clicked=" +
		"\\(handler.clicked) timerFired=\\(timerFired) input=\\(input.s" +
		"tringValue) selected=\\(list.titleOfSelectedItem ?? \"nil\")\\" +
		"n\", stderr)\n    exit(1)\n}\nwindow.close()\nprint(\"ok\")\n")
	if err := os.WriteFile(sourcePath, []byte(source), 0o644); err != nil {
		return platformWindowProbeResult{}, err
	}
	if out, err := exec.Command("swiftc", "-o", binPath, sourcePath).CombinedOutput(); err != nil {
		return platformWindowProbeResult{}, fmt.Errorf(
			"swiftc AppKit probe failed: %w: %s",
			err,
			string(out),
		)
	}
	if out, err := exec.Command(binPath).CombinedOutput(); err != nil {
		return platformWindowProbeResult{}, fmt.Errorf(
			"AppKit probe failed: %w: %s",
			err,
			string(out),
		)
	}
	return platformWindowProbeResult{
		API: "cocoa-appkit",
		Markers: []string{
			"platform-window-create:cocoa-appkit",
			"platform-widget-tree:ok",
			"platform-event-dispatch:ok",
			"platform-timer:ok",
			"platform-redraw:ok",
			"platform-window-close:cocoa-appkit",
		},
	}, nil
}
