package command

import (
	"bytes"
	"os"
	"strings"
	"testing"
)

func TestDirectNamedGoOriginalLocalRoundtrip(t *testing.T) {
	const (
		pkg   = "example.test/local/number"
		name  = "TestNumber"
		start = "{\"Action\":\"start\",\"Package\":\"" + pkg + "\"}\n" +
			"{\"Action\":\"run\",\"Package\":\"" + pkg + "\",\"Test\":\"" + name + "\"}\n"
		line = "{\"Action\":\"fail\",\"Package\":\"" + pkg + "\",\"Test\":\"" + name + "\"}\n"
		end  = "{\"Action\":\"fail\",\"Package\":\"" + pkg + "\"}\n"
	)
	scope := directNamedGoScope{
		Attempt: "local-storage-fixture", Candidate: strings.Repeat("a", 40), Tree: strings.Repeat("b",
			40),
		Package: "./number", ImportPath: pkg, Test: name, Cwd: "/fixture/subject",
		SelectedTool: directNamedGoBytes([]byte("inert selected tool identity")),
		Argv: [8]string{"/fixture/tool/go", "test", "-json", "-count=1", "-p=1", "-run",
			"^TestNumber$", "./number"},
		GoEnvironment: directNamedGoSettings{
			GOOS: "linux", GOARCH: "amd64", GOAMD64: "v1", CGOEnabled: "0", GOToolchain: "local",
			GOENV: "off", GOPROXY: "off", GOSUMDB: "off", GOTelemetry: "off", GOWORK: "off",
		},
	}
	capture := directNamedGoCapture{
		Stdout: []byte(start + line + end), Stderr: []byte("local diagnostic\n"),
		StdoutComplete: true, StderrComplete: true,
		Wait: directNamedGoWait{Normal: true, ExitCode: 1},
	}
	dir := t.TempDir()
	if err := os.Chmod(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	parent, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer parent.Close()
	pin, err := writeDirectNamedGoOriginal(parent, scope, capture)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := writeDirectNamedGoOriginal(parent, scope, capture); err == nil {
		t.Fatal("the existing original accepted a second write")
	}
	raw, err := parent.ReadFile(directNamedGoDirectory + "/" + directNamedGoReceiptName)
	if err != nil || directNamedGoBytes(raw) != pin {
		t.Fatalf("committed receipt differs from its size and digest: %v", err)
	}
	got, err := readDirectNamedGoOriginal(parent, scope, directNamedGoBytes(raw))
	if err != nil {
		t.Fatal(err)
	}
	terminal := got.Receipt.Terminal
	if !bytes.Equal(got.Stdout, capture.Stdout) || !bytes.Equal(got.Stderr, capture.Stderr) ||
		got.Receipt.Wait != capture.Wait || terminal == nil || terminal.Action != "fail" ||
		terminal.Package != pkg || terminal.Test != name || terminal.Offset != int64(len(start)) ||
		terminal.Pin != directNamedGoBytes([]byte(line)) || !bytes.Equal(terminal.Raw, []byte(line)) {
		t.Fatal("readback changed split bytes, parent wait or named span")
	}
	t.Logf("receipt=%+v stdout=%+v stderr=%+v named=%+v recorded_wait=%+v",
		pin, got.Receipt.Stdout, got.Receipt.Stderr, terminal.Pin, got.Receipt.Wait)
}
