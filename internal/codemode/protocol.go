package codemode

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
)

const (
	MaxSourceBytes  = 32 << 10
	maxToolBytes    = 128 << 10
	maxFrameBytes   = 512 << 10 // also accommodates JSON escaping in source/summary
	MaxSummaryBytes = 8 << 10
	MaxCalls        = 25
)

// The only transport is a pair of private anonymous pipes inherited across
// exec. Each endpoint enforces length before allocating and enforces message
// order independently. No guest value is decoded into a native Go interface.
type transport struct {
	in  io.Reader
	out io.Writer
}

func (t transport) send(msg any) error {
	b, err := json.Marshal(msg)
	if err != nil {
		return err
	}
	if len(b) > maxFrameBytes {
		return errors.New("Code Mode IPC frame too large")
	}
	var header [4]byte
	binary.BigEndian.PutUint32(header[:], uint32(len(b)))
	if err = writeFull(t.out, header[:]); err != nil {
		return err
	}
	return writeFull(t.out, b)
}

func writeFull(w io.Writer, b []byte) error {
	n, err := w.Write(b)
	if err == nil && n != len(b) {
		return io.ErrShortWrite
	}
	return err
}

func (t transport) receive(msg any) error {
	var header [4]byte
	if _, err := io.ReadFull(t.in, header[:]); err != nil {
		return err
	}
	n := binary.BigEndian.Uint32(header[:])
	if n == 0 || n > maxFrameBytes {
		return errors.New("invalid Code Mode IPC frame length")
	}
	b := make([]byte, n)
	if _, err := io.ReadFull(t.in, b); err != nil {
		return err
	}
	d := json.NewDecoder(bytes.NewReader(b))
	d.DisallowUnknownFields()
	if err := d.Decode(msg); err != nil {
		return fmt.Errorf("invalid Code Mode IPC frame: %w", err)
	}
	if d.Decode(new(json.RawMessage)) != io.EOF {
		return errors.New("unexpected trailing data in Code Mode IPC frame")
	}
	return nil
}

const (
	probeMessage      = "probe"
	probeReplyMessage = "probe.ok"
	failureMessage    = "probe.failed"
	runMessage        = "script.run"
	callMessage       = "tool.invoke"
	replyMessage      = "tool.result"
	doneMessage       = "script.done"
)

type launchMessage struct {
	Type    string `json:"type"`
	Nonce   string `json:"nonce,omitempty"`
	Fixture string `json:"fixture,omitempty"`
	Port    int    `json:"port,omitempty"`
	Source  string `json:"source,omitempty"`
	TraceID string `json:"trace_id,omitempty"`
}

type workerMessage struct {
	Type      string          `json:"type"`
	Nonce     string          `json:"nonce,omitempty"`
	ID        int             `json:"id,omitempty"`
	Tool      string          `json:"tool,omitempty"`
	Args      json.RawMessage `json:"args,omitempty"`
	Summary   string          `json:"summary,omitempty"`
	Truncated bool            `json:"truncated,omitempty"`
	Error     string          `json:"error,omitempty"`
}

type toolReply struct {
	Type   string          `json:"type"`
	ID     int             `json:"id"`
	Result json.RawMessage `json:"result"`
}

func validObject(b json.RawMessage) bool {
	v := bytes.TrimSpace(b)
	return len(v) > 0 && v[0] == '{' && json.Valid(v)
}

func validTool(name string, args json.RawMessage) bool {
	return len(name) > 0 && len(name) <= 128 && len(args) <= maxToolBytes && validObject(args)
}
