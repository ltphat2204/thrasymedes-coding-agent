package codeintel

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"syscall"
	"unicode/utf8"
)

const (
	maxFrame    = 1 << 20
	maxTraffic  = 8 << 20
	maxMessages = 256
)

var errServer = errors.New("TypeScript LSP unavailable: the server stopped or its stdio failed")

type transport struct {
	input, output    *os.File
	reader           *bufio.Reader
	stop, stopped    chan struct{}
	incoming, frames int
}

func startTransport(ctx context.Context, workspace, launcher, path string) (*transport, error) {
	in, w, err := os.Pipe()
	if err != nil {
		return nil, errServer
	}
	defer in.Close()
	r, out, err := os.Pipe()
	if err != nil {
		w.Close()
		return nil, errServer
	}
	defer out.Close()
	cmd := exec.Command(launcher, "--stdio")
	cmd.Dir = workspace
	// Do not inherit provider variables, HOME, NODE_OPTIONS, or npm settings.
	cmd.Env = []string{"PATH=" + path}
	cmd.Stdin, cmd.Stdout = in, out
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if ctx.Err() != nil || cmd.Start() != nil {
		w.Close()
		r.Close()
		return nil, errServer
	}
	p := &transport{input: w, output: r, reader: bufio.NewReader(r), stop: make(chan struct{}), stopped: make(chan struct{})}
	go func() {
		defer close(p.stopped)
		select {
		case <-ctx.Done():
		case <-p.stop:
		}
		// Always terminate the whole process group, even if a worker inherited
		// stdio or the launcher exited. No code waits for shutdown from the server.
		_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		_ = w.Close()
		_ = r.Close()
		_ = cmd.Wait()
	}()
	return p, nil
}

func (p *transport) close() {
	close(p.stop)
	<-p.stopped
}

func (p *transport) send(ctx context.Context, id int, method string, params any) error {
	message := map[string]any{"jsonrpc": "2.0", "method": method, "params": params}
	if id != 0 {
		message["id"] = id
	}
	return p.write(ctx, message)
}

func (p *transport) write(ctx context.Context, message any) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	body, err := json.Marshal(message)
	// JSON escaping can expand a file snapshot by up to six times.
	if err != nil || len(body) > 6*maxDocument+4096 {
		return errProtocol
	}
	if _, err := fmt.Fprintf(p.input, "Content-Length: %d\r\n\r\n", len(body)); err != nil {
		return errServer
	}
	if _, err := p.input.Write(body); err != nil {
		return errServer
	}
	return nil
}

type message struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params"`
	Result  json.RawMessage `json:"result"`
	Error   json.RawMessage `json:"error"`
}

func (p *transport) receive(ctx context.Context) (message, error) {
	m, err := p.read(ctx)
	if err != nil || m.Method == "" || len(m.ID) == 0 {
		return m, err
	}
	var idString string
	var idNumber int64
	if string(m.ID) == "null" || (json.Unmarshal(m.ID, &idString) != nil && json.Unmarshal(m.ID, &idNumber) != nil) {
		return message{}, errProtocol
	}
	// No workspace/applyEdit, workspace/executeCommand, configuration,
	// capability registration or other server-initiated actions.
	return m, p.write(ctx, map[string]any{"jsonrpc": "2.0", "id": m.ID, "error": map[string]any{"code": -32601, "message": "Method not supported"}})
}

func (p *transport) awaitOpenedDocuments(ctx context.Context, docs []document) error {
	pending := make(map[string]bool, len(docs))
	for _, doc := range docs {
		pending[doc.uri] = true
	}
	for len(pending) != 0 {
		m, err := p.receive(ctx)
		if err != nil {
			return err
		}
		if m.Method != "textDocument/publishDiagnostics" || len(m.ID) != 0 {
			continue
		}
		var params struct {
			URI     string
			Version *int
		}
		if json.Unmarshal(m.Params, &params) != nil {
			return errProtocol
		}
		if params.Version != nil && *params.Version != 1 {
			continue
		}
		delete(pending, params.URI)
	}
	return nil
}

func (p *transport) response(ctx context.Context, id int) (json.RawMessage, error) {
	for {
		m, err := p.receive(ctx)
		if err != nil {
			return nil, err
		}
		if m.Method != "" {
			continue
		}
		if string(m.ID) != strconv.Itoa(id) || (len(m.Result) == 0) == (len(m.Error) == 0) {
			return nil, errProtocol
		}
		if len(m.Error) != 0 {
			return nil, errors.New("TypeScript LSP could not complete the request")
		}
		return m.Result, nil
	}
}

func (p *transport) read(ctx context.Context) (message, error) {
	var value message
	if ctx.Err() != nil {
		return value, ctx.Err()
	}
	if p.frames >= maxMessages {
		return value, errProtocol
	}
	p.frames++
	length, headerBytes := -1, 0
	for {
		line, err := p.reader.ReadSlice('\n')
		if err == bufio.ErrBufferFull {
			return value, errProtocol
		}
		if err != nil {
			return value, errServer
		}
		headerBytes += len(line)
		if headerBytes > 4096 || !strings.HasSuffix(string(line), "\r\n") {
			return value, errProtocol
		}
		if string(line) == "\r\n" {
			break
		}
		name, field, ok := strings.Cut(string(line[:len(line)-2]), ":")
		if !ok {
			return value, errProtocol
		}
		if strings.EqualFold(name, "Content-Length") {
			if length >= 0 {
				return value, errProtocol
			}
			n, err := strconv.Atoi(strings.TrimSpace(field))
			if err != nil || n <= 0 || n > maxFrame || p.incoming+n > maxTraffic {
				return value, errProtocol
			}
			length = n
		}
	}
	if length < 0 {
		return value, errProtocol
	}
	p.incoming += length
	body := make([]byte, length)
	if _, err := io.ReadFull(p.reader, body); err != nil {
		return value, errServer
	}
	if !utf8.Valid(body) || json.Unmarshal(body, &value) != nil || value.JSONRPC != "2.0" || (len(value.ID) == 0 && value.Method == "") {
		return value, errProtocol
	}
	return value, nil
}
