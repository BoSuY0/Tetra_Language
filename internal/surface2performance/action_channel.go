package surface2performance

import (
	"encoding/binary"
	"errors"
	"io"
)

const interactiveActionCommandMagic = uint32(0x41325354)
const interactiveActionReceiptMagic = uint32(0x52325354)
const interactiveActionChannelVersion = uint32(1)
const interactiveActionCommandHeaderBytes = 28
const interactiveActionReceiptHeaderBytes = 40
const maxInteractiveActionValueBytes = 4096
const maxInteractiveActionTargetBytes = 160
const maxInteractiveActionDriverBytes = 160

type targetActionWireReceipt struct {
	Sequence              int
	Completion            string
	Generation            uint64
	TargetMonotonicMicros uint64
	Driver                string
}

func interactiveActionKindCode(kind string) uint32 {
	switch kind {
	case "focus":
		return 1
	case "key":
		return 2
	case "text":
		return 3
	case "composition":
		return 4
	case "close":
		return 5
	default:
		return 0
	}
}

func interactiveActionKind(code uint32) string {
	switch code {
	case 1:
		return "focus"
	case 2:
		return "key"
	case 3:
		return "text"
	case 4:
		return "composition"
	case 5:
		return "close"
	default:
		return ""
	}
}

func interactiveActionCompletionCode(completion string) uint32 {
	switch completion {
	case "ready":
		return 1
	case "presented":
		return 2
	case "closed":
		return 3
	default:
		return 0
	}
}

func interactiveActionCompletion(code uint32) string {
	switch code {
	case 1:
		return "ready"
	case 2:
		return "presented"
	case 3:
		return "closed"
	default:
		return ""
	}
}

func writeInteractiveActionCommand(writer io.Writer, step actionTraceStep) error {
	kind := interactiveActionKindCode(step.Kind)
	if writer == nil || step.Sequence < 3 || kind == 0 || !validPerformanceIdentity(step.Target) ||
		len(step.Target) > maxInteractiveActionTargetBytes || len(step.Value) > maxInteractiveActionValueBytes {
		return errors.New("invalid interactive action command")
	}
	header := make([]byte, interactiveActionCommandHeaderBytes)
	binary.LittleEndian.PutUint32(header[0:4], interactiveActionCommandMagic)
	binary.LittleEndian.PutUint32(header[4:8], interactiveActionChannelVersion)
	binary.LittleEndian.PutUint32(header[8:12], uint32(step.Sequence))
	binary.LittleEndian.PutUint32(header[12:16], kind)
	binary.LittleEndian.PutUint32(header[16:20], uint32(len(step.Target)))
	binary.LittleEndian.PutUint32(header[20:24], uint32(len(step.Value)))
	if err := writeInteractiveActionBytes(writer, header); err != nil {
		return err
	}
	if err := writeInteractiveActionBytes(writer, []byte(step.Target)); err != nil {
		return err
	}
	return writeInteractiveActionBytes(writer, []byte(step.Value))
}

func readInteractiveActionCommand(reader io.Reader) (actionTraceStep, error) {
	if reader == nil {
		return actionTraceStep{}, errors.New("missing interactive action command reader")
	}
	header := make([]byte, interactiveActionCommandHeaderBytes)
	if _, err := io.ReadFull(reader, header); err != nil {
		return actionTraceStep{}, err
	}
	sequence := binary.LittleEndian.Uint32(header[8:12])
	kind := interactiveActionKind(binary.LittleEndian.Uint32(header[12:16]))
	targetBytes := binary.LittleEndian.Uint32(header[16:20])
	valueBytes := binary.LittleEndian.Uint32(header[20:24])
	if binary.LittleEndian.Uint32(header[0:4]) != interactiveActionCommandMagic ||
		binary.LittleEndian.Uint32(header[4:8]) != interactiveActionChannelVersion || sequence < 3 || sequence > maxActionTraceSteps || kind == "" ||
		targetBytes == 0 || targetBytes > maxInteractiveActionTargetBytes || valueBytes > maxInteractiveActionValueBytes ||
		binary.LittleEndian.Uint32(header[24:28]) != 0 {
		return actionTraceStep{}, errors.New("invalid interactive action command frame")
	}
	payload := make([]byte, int(targetBytes+valueBytes))
	if _, err := io.ReadFull(reader, payload); err != nil {
		return actionTraceStep{}, err
	}
	step := actionTraceStep{
		Sequence: int(sequence),
		Kind:     kind,
		Target:   string(payload[:targetBytes]),
		Value:    string(payload[targetBytes:]),
	}
	if !validPerformanceIdentity(step.Target) {
		return actionTraceStep{}, errors.New("invalid interactive action command target")
	}
	return step, nil
}

func writeInteractiveActionReceipt(writer io.Writer, receipt targetActionWireReceipt) error {
	completion := interactiveActionCompletionCode(receipt.Completion)
	if writer == nil || receipt.Sequence < 2 || receipt.Sequence > maxActionTraceSteps || completion == 0 ||
		receipt.Generation == 0 || receipt.TargetMonotonicMicros == 0 || len(receipt.Driver) > maxInteractiveActionDriverBytes ||
		(receipt.Sequence == 2 && (!validPerformanceIdentity(receipt.Driver) || len(receipt.Driver) == 0)) ||
		(receipt.Sequence != 2 && receipt.Driver != "") {
		return errors.New("invalid interactive action receipt")
	}
	header := make([]byte, interactiveActionReceiptHeaderBytes)
	binary.LittleEndian.PutUint32(header[0:4], interactiveActionReceiptMagic)
	binary.LittleEndian.PutUint32(header[4:8], interactiveActionChannelVersion)
	binary.LittleEndian.PutUint32(header[8:12], uint32(receipt.Sequence))
	binary.LittleEndian.PutUint32(header[12:16], completion)
	binary.LittleEndian.PutUint64(header[16:24], receipt.Generation)
	binary.LittleEndian.PutUint64(header[24:32], receipt.TargetMonotonicMicros)
	binary.LittleEndian.PutUint32(header[32:36], uint32(len(receipt.Driver)))
	if err := writeInteractiveActionBytes(writer, header); err != nil {
		return err
	}
	return writeInteractiveActionBytes(writer, []byte(receipt.Driver))
}

func readInteractiveActionReceipt(reader io.Reader) (targetActionWireReceipt, error) {
	if reader == nil {
		return targetActionWireReceipt{}, errors.New("missing interactive action receipt reader")
	}
	header := make([]byte, interactiveActionReceiptHeaderBytes)
	if _, err := io.ReadFull(reader, header); err != nil {
		return targetActionWireReceipt{}, err
	}
	sequence := binary.LittleEndian.Uint32(header[8:12])
	completion := interactiveActionCompletion(binary.LittleEndian.Uint32(header[12:16]))
	generation := binary.LittleEndian.Uint64(header[16:24])
	monotonicMicros := binary.LittleEndian.Uint64(header[24:32])
	driverBytes := binary.LittleEndian.Uint32(header[32:36])
	if binary.LittleEndian.Uint32(header[0:4]) != interactiveActionReceiptMagic ||
		binary.LittleEndian.Uint32(header[4:8]) != interactiveActionChannelVersion || sequence < 2 || sequence > maxActionTraceSteps ||
		completion == "" || generation == 0 || monotonicMicros == 0 || driverBytes > maxInteractiveActionDriverBytes ||
		binary.LittleEndian.Uint32(header[36:40]) != 0 {
		return targetActionWireReceipt{}, errors.New("invalid interactive action receipt frame")
	}
	driver := make([]byte, int(driverBytes))
	if _, err := io.ReadFull(reader, driver); err != nil {
		return targetActionWireReceipt{}, err
	}
	receipt := targetActionWireReceipt{
		Sequence:              int(sequence),
		Completion:            completion,
		Generation:            generation,
		TargetMonotonicMicros: monotonicMicros,
		Driver:                string(driver),
	}
	if (receipt.Sequence == 2 && (!validPerformanceIdentity(receipt.Driver) || receipt.Driver == "")) ||
		(receipt.Sequence != 2 && receipt.Driver != "") {
		return targetActionWireReceipt{}, errors.New("invalid interactive action receipt driver")
	}
	return receipt, nil
}

func driveInteractiveActionTrace(commandWriter io.Writer, receiptReader io.Reader, trace actionTrace, traceSHA string) (targetActionAcknowledgement, error) {
	if !validRawSHA256(traceSHA) || len(trace.Steps) < 3 {
		return targetActionAcknowledgement{}, errors.New("invalid interactive action trace channel identity")
	}
	ack := targetActionAcknowledgement{
		Schema:            targetActionAckSchemaV2,
		ActionTraceSHA256: traceSHA,
		WorkloadID:        trace.WorkloadID,
		CompletedSteps:    len(trace.Steps),
		Receipts:          make([]targetActionReceipt, 0, len(trace.Steps)-1),
	}
	for index := 1; index < len(trace.Steps); index++ {
		step := trace.Steps[index]
		if index > 1 {
			if err := writeInteractiveActionCommand(commandWriter, step); err != nil {
				return targetActionAcknowledgement{}, err
			}
		}
		wireReceipt, err := readInteractiveActionReceipt(receiptReader)
		if err != nil {
			return targetActionAcknowledgement{}, err
		}
		if wireReceipt.Sequence != step.Sequence || (index == 1 && wireReceipt.Completion != "ready") ||
			(index > 1 && step.Kind != "close" && wireReceipt.Completion != "presented") ||
			(step.Kind == "close" && wireReceipt.Completion != "closed") {
			return targetActionAcknowledgement{}, errors.New("interactive action target receipt is out of order")
		}
		if index == 1 {
			ack.Driver = wireReceipt.Driver
		}
		ack.Receipts = append(ack.Receipts, targetActionReceipt{
			Sequence:              step.Sequence,
			Kind:                  step.Kind,
			Target:                step.Target,
			ValueSHA256:           shaBytes([]byte(step.Value)),
			Completion:            wireReceipt.Completion,
			Generation:            wireReceipt.Generation,
			TargetMonotonicMicros: wireReceipt.TargetMonotonicMicros,
		})
	}
	workload := rawPerformanceWorkload{WorkloadID: trace.WorkloadID, Phase: "interaction", ActionTraceSHA256: traceSHA}
	if err := validateInteractiveTargetAcknowledgement(trace, workload, &ack); err != nil {
		return targetActionAcknowledgement{}, err
	}
	return ack, nil
}

func writeInteractiveActionBytes(writer io.Writer, raw []byte) error {
	for len(raw) > 0 {
		written, err := writer.Write(raw)
		if err != nil {
			return err
		}
		if written <= 0 || written > len(raw) {
			return io.ErrShortWrite
		}
		raw = raw[written:]
	}
	return nil
}
