package surface2performance

import (
	"bytes"
	"encoding/binary"
	"io"
	"strings"
	"testing"
)

func TestInteractiveActionChannelRoundTripsExactStepAndReceipt(t *testing.T) {
	step := actionTraceStep{Sequence: 3, Kind: "text", Target: "editor", Value: "Привіт 👋"}
	var command bytes.Buffer
	if err := writeInteractiveActionCommand(&command, step); err != nil {
		t.Fatal(err)
	}
	decoded, err := readInteractiveActionCommand(&command)
	if err != nil {
		t.Fatal(err)
	}
	if decoded != step {
		t.Fatalf("decoded action command = %#v, want %#v", decoded, step)
	}

	wantReceipt := targetActionWireReceipt{
		Sequence:              step.Sequence,
		Completion:            "presented",
		Generation:            7,
		TargetMonotonicMicros: 123456,
	}
	var receipt bytes.Buffer
	if err := writeInteractiveActionReceipt(&receipt, wantReceipt); err != nil {
		t.Fatal(err)
	}
	decodedReceipt, err := readInteractiveActionReceipt(&receipt)
	if err != nil {
		t.Fatal(err)
	}
	if decodedReceipt != wantReceipt {
		t.Fatalf("decoded action receipt = %#v, want %#v", decodedReceipt, wantReceipt)
	}
}

func TestInteractiveActionChannelRejectsMalformedFrames(t *testing.T) {
	step := actionTraceStep{Sequence: 3, Kind: "key", Target: "editor", Value: "ctrl+p"}
	var validCommand bytes.Buffer
	if err := writeInteractiveActionCommand(&validCommand, step); err != nil {
		t.Fatal(err)
	}
	commandBytes := validCommand.Bytes()
	commandCases := map[string]func([]byte){
		"magic":    func(raw []byte) { binary.LittleEndian.PutUint32(raw[0:4], 0) },
		"version":  func(raw []byte) { binary.LittleEndian.PutUint32(raw[4:8], 2) },
		"reserved": func(raw []byte) { binary.LittleEndian.PutUint32(raw[24:28], 1) },
		"length":   func(raw []byte) { binary.LittleEndian.PutUint32(raw[20:24], maxInteractiveActionValueBytes+1) },
	}
	for name, mutate := range commandCases {
		t.Run("command "+name, func(t *testing.T) {
			raw := append([]byte(nil), commandBytes...)
			mutate(raw)
			if _, err := readInteractiveActionCommand(bytes.NewReader(raw)); err == nil {
				t.Fatal("malformed action command was accepted")
			}
		})
	}

	validReceipt := targetActionWireReceipt{Sequence: 2, Completion: "ready", Generation: 1, TargetMonotonicMicros: 10, Driver: "test-target-v1"}
	var receipt bytes.Buffer
	if err := writeInteractiveActionReceipt(&receipt, validReceipt); err != nil {
		t.Fatal(err)
	}
	receiptBytes := receipt.Bytes()
	receiptCases := map[string]func([]byte){
		"magic":      func(raw []byte) { binary.LittleEndian.PutUint32(raw[0:4], 0) },
		"completion": func(raw []byte) { binary.LittleEndian.PutUint32(raw[12:16], 99) },
		"generation": func(raw []byte) { binary.LittleEndian.PutUint64(raw[16:24], 0) },
		"reserved":   func(raw []byte) { binary.LittleEndian.PutUint32(raw[36:40], 1) },
	}
	for name, mutate := range receiptCases {
		t.Run("receipt "+name, func(t *testing.T) {
			raw := append([]byte(nil), receiptBytes...)
			mutate(raw)
			if _, err := readInteractiveActionReceipt(bytes.NewReader(raw)); err == nil {
				t.Fatal("malformed action receipt was accepted")
			}
		})
	}
}

func TestDriveInteractiveActionTraceRequiresSequentialTargetReceipts(t *testing.T) {
	trace := testInteractiveActionTrace()
	commandsReader, commandsWriter := io.Pipe()
	receiptsReader, receiptsWriter := io.Pipe()
	targetDone := make(chan error, 1)
	go func() {
		defer commandsReader.Close()
		defer receiptsWriter.Close()
		if err := writeInteractiveActionReceipt(receiptsWriter, targetActionWireReceipt{
			Sequence: 2, Completion: "ready", Generation: 1, TargetMonotonicMicros: 100,
			Driver: "test-target-action-channel-v1",
		}); err != nil {
			targetDone <- err
			return
		}
		for index := 2; index < len(trace.Steps); index++ {
			step, err := readInteractiveActionCommand(commandsReader)
			if err != nil {
				targetDone <- err
				return
			}
			if step != trace.Steps[index] {
				targetDone <- io.ErrUnexpectedEOF
				return
			}
			completion := "presented"
			generation := uint64(index)
			if step.Kind == "close" {
				completion = "closed"
				generation--
			}
			if err := writeInteractiveActionReceipt(receiptsWriter, targetActionWireReceipt{
				Sequence: step.Sequence, Completion: completion, Generation: generation,
				TargetMonotonicMicros: uint64(100 + step.Sequence*10),
			}); err != nil {
				targetDone <- err
				return
			}
		}
		targetDone <- nil
	}()

	ack, err := driveInteractiveActionTrace(commandsWriter, receiptsReader, trace, strings.Repeat("a", 64))
	_ = commandsWriter.Close()
	_ = receiptsReader.Close()
	if err != nil {
		t.Fatal(err)
	}
	if err := <-targetDone; err != nil {
		t.Fatal(err)
	}
	if ack.Schema != targetActionAckSchemaV2 || ack.CompletedSteps != len(trace.Steps) ||
		ack.Driver != "test-target-action-channel-v1" || len(ack.Receipts) != len(trace.Steps)-1 ||
		ack.Receipts[1].ValueSHA256 != shaBytes([]byte("ctrl+p")) {
		t.Fatalf("interactive target acknowledgement = %#v", ack)
	}
}

func TestDriveInteractiveActionTraceRejectsOutOfOrderReceipt(t *testing.T) {
	trace := testInteractiveActionTrace()
	var receipt bytes.Buffer
	if err := writeInteractiveActionReceipt(&receipt, targetActionWireReceipt{
		Sequence: 3, Completion: "ready", Generation: 1, TargetMonotonicMicros: 10,
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := driveInteractiveActionTrace(io.Discard, &receipt, trace, strings.Repeat("a", 64)); err == nil {
		t.Fatal("out-of-order interactive target receipt was accepted")
	}
}
