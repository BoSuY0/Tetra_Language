package surfacehost

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"

	"tetra_language/internal/surfaceipc"
)

const (
	ProtocolName        = "tetra.surface.host-ipc.v1"
	Magic        uint32 = 0x31534854

	requestHeaderSize  = 32
	responseHeaderSize = 36
	eventPayloadSize   = 36
	maxFrameBytes      = surfaceipc.MaxFrameBytes
)

var (
	ErrBadMagic      = errors.New("bad Tetra Surface host IPC magic")
	ErrFrameTooLarge = errors.New("Surface host IPC payload exceeds frame limit")
	ErrInvalidRecord = errors.New("invalid Surface host IPC record")
)

type Op uint32

const (
	OpOpen Op = iota + 1
	OpClose
	OpBeginFrame
	OpPresentRGBA
	OpPollEventInto
	OpPollEventTextInto
	OpClipboardWriteText
	OpClipboardReadText
	OpPollCompositionInto
	OpNowMS
	OpRequestRedraw
)

type Request struct {
	Op        Op
	RequestID uint32
	Handle    uint32
	Width     int32
	Height    int32
	Stride    int32
	Payload   []byte
}

type Response struct {
	Op        Op
	RequestID uint32
	Status    int32
	Value0    int32
	Value1    int32
	Value2    int32
	Value3    int32
	Payload   []byte
}

type Event struct {
	Kind        int32
	X           int32
	Y           int32
	Button      int32
	Key         int32
	Width       int32
	Height      int32
	TimestampMS int32
	TextLen     int32
}

func WriteRequest(w io.Writer, req Request) error {
	if len(req.Payload) > maxFrameBytes {
		return ErrFrameTooLarge
	}
	header := make([]byte, requestHeaderSize)
	binary.LittleEndian.PutUint32(header[0:4], Magic)
	binary.LittleEndian.PutUint32(header[4:8], uint32(req.Op))
	binary.LittleEndian.PutUint32(header[8:12], req.RequestID)
	binary.LittleEndian.PutUint32(header[12:16], req.Handle)
	binary.LittleEndian.PutUint32(header[16:20], uint32(req.Width))
	binary.LittleEndian.PutUint32(header[20:24], uint32(req.Height))
	binary.LittleEndian.PutUint32(header[24:28], uint32(req.Stride))
	binary.LittleEndian.PutUint32(header[28:32], uint32(len(req.Payload)))
	if err := writeRecords(w, header); err != nil {
		return err
	}
	return writeRecords(w, req.Payload)
}

func ReadRequest(r io.Reader) (Request, error) {
	header := make([]byte, requestHeaderSize)
	if err := readRecords(r, header); err != nil {
		return Request{}, err
	}
	if got := binary.LittleEndian.Uint32(header[0:4]); got != Magic {
		return Request{}, fmt.Errorf("%w: request got 0x%08x", ErrBadMagic, got)
	}
	payloadLen := binary.LittleEndian.Uint32(header[28:32])
	payload, err := readPayload(r, payloadLen)
	if err != nil {
		return Request{}, err
	}
	return Request{
		Op:        Op(binary.LittleEndian.Uint32(header[4:8])),
		RequestID: binary.LittleEndian.Uint32(header[8:12]),
		Handle:    binary.LittleEndian.Uint32(header[12:16]),
		Width:     int32(binary.LittleEndian.Uint32(header[16:20])),
		Height:    int32(binary.LittleEndian.Uint32(header[20:24])),
		Stride:    int32(binary.LittleEndian.Uint32(header[24:28])),
		Payload:   payload,
	}, nil
}

func WriteResponse(w io.Writer, resp Response) error {
	if len(resp.Payload) > maxFrameBytes {
		return ErrFrameTooLarge
	}
	header := make([]byte, responseHeaderSize)
	binary.LittleEndian.PutUint32(header[0:4], Magic)
	binary.LittleEndian.PutUint32(header[4:8], uint32(resp.Op))
	binary.LittleEndian.PutUint32(header[8:12], resp.RequestID)
	binary.LittleEndian.PutUint32(header[12:16], uint32(resp.Status))
	binary.LittleEndian.PutUint32(header[16:20], uint32(resp.Value0))
	binary.LittleEndian.PutUint32(header[20:24], uint32(resp.Value1))
	binary.LittleEndian.PutUint32(header[24:28], uint32(resp.Value2))
	binary.LittleEndian.PutUint32(header[28:32], uint32(resp.Value3))
	binary.LittleEndian.PutUint32(header[32:36], uint32(len(resp.Payload)))
	if err := writeRecords(w, header); err != nil {
		return err
	}
	return writeRecords(w, resp.Payload)
}

func ReadResponse(r io.Reader) (Response, error) {
	header := make([]byte, responseHeaderSize)
	if err := readRecords(r, header); err != nil {
		return Response{}, err
	}
	if got := binary.LittleEndian.Uint32(header[0:4]); got != Magic {
		return Response{}, fmt.Errorf("%w: response got 0x%08x", ErrBadMagic, got)
	}
	payloadLen := binary.LittleEndian.Uint32(header[32:36])
	payload, err := readPayload(r, payloadLen)
	if err != nil {
		return Response{}, err
	}
	return Response{
		Op:        Op(binary.LittleEndian.Uint32(header[4:8])),
		RequestID: binary.LittleEndian.Uint32(header[8:12]),
		Status:    int32(binary.LittleEndian.Uint32(header[12:16])),
		Value0:    int32(binary.LittleEndian.Uint32(header[16:20])),
		Value1:    int32(binary.LittleEndian.Uint32(header[20:24])),
		Value2:    int32(binary.LittleEndian.Uint32(header[24:28])),
		Value3:    int32(binary.LittleEndian.Uint32(header[28:32])),
		Payload:   payload,
	}, nil
}

func readPayload(r io.Reader, payloadLen uint32) ([]byte, error) {
	if payloadLen > maxFrameBytes {
		return nil, ErrFrameTooLarge
	}
	payload := make([]byte, payloadLen)
	if err := readRecords(r, payload); err != nil {
		if errors.Is(err, io.EOF) {
			return nil, io.ErrUnexpectedEOF
		}
		return nil, err
	}
	return payload, nil
}

func readRecords(r io.Reader, data []byte) error {
	conn, packet := r.(*net.UnixConn)
	if !packet {
		_, err := io.ReadFull(r, data)
		return err
	}
	if conn.LocalAddr().Network() != "unixpacket" {
		return ErrInvalidRecord
	}
	for len(data) > 0 {
		size := min(len(data), surfaceipc.RecordBytes)
		if err := readUnixRecord(conn, data[:size]); err != nil {
			return err
		}
		data = data[size:]
	}
	return nil
}

func writeRecords(w io.Writer, data []byte) error {
	if conn, ok := w.(*net.UnixConn); ok && conn.LocalAddr().Network() != "unixpacket" {
		return ErrInvalidRecord
	}
	for len(data) > 0 {
		size := min(len(data), surfaceipc.RecordBytes)
		n, err := w.Write(data[:size])
		if err != nil {
			return err
		}
		if n != size {
			return io.ErrShortWrite
		}
		data = data[size:]
	}
	return nil
}

func EncodeEvent(event Event) []byte {
	payload := make([]byte, eventPayloadSize)
	values := []int32{
		event.Kind,
		event.X,
		event.Y,
		event.Button,
		event.Key,
		event.Width,
		event.Height,
		event.TimestampMS,
		event.TextLen,
	}
	for i, value := range values {
		binary.LittleEndian.PutUint32(payload[i*4:i*4+4], uint32(value))
	}
	return payload
}

func EncodeComposition(slots [4]int32) []byte {
	payload := make([]byte, 16)
	for i, value := range slots {
		binary.LittleEndian.PutUint32(payload[i*4:i*4+4], uint32(value))
	}
	return payload
}
