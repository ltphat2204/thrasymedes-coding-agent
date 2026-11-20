// Package codemode runs untrusted JavaScript in a verified macOS worker. It
// does not authorize tool calls; all policy and auditing belong to its caller.
package codemode

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"time"
	"unicode/utf8"
)

const (
	probeTimeout = 5 * time.Second
	runTimeout   = 60 * time.Second
)

var ErrCallLimit = errors.New("Code Mode nested call limit exceeded")

// IsolationError means a worker could not be verified before it received source.
type IsolationError struct{ error }

func (e *IsolationError) Unwrap() error { return e.error }

// RejectedCall describes an otherwise valid IPC request rejected by the host
// before it reached the broker. It is returned only for local audit.
type RejectedCall struct {
	Name string
	Args json.RawMessage
}

func (*RejectedCall) Error() string { return ErrCallLimit.Error() }
func (*RejectedCall) Unwrap() error { return ErrCallLimit }

// Result contains the worker's bounded summary (possibly partial on script
// errors). The caller must account for its own receipt in the model byte cap.
type Result struct {
	Summary   string
	Truncated bool
}

// Verify proves the isolation and IPC of the actual worker binary. executable
// must be the trusted application executable, never supplied by a script.
func Verify(ctx context.Context, executable string) error {
	ctx, cancel := context.WithTimeout(ctx, probeTimeout)
	defer cancel()
	worker, err := startVerified(ctx, executable)
	if err != nil {
		return err
	}
	defer worker.close()
	return worker.finish(ctx)
}

// Execute re-verifies every new worker before sending source. invoke must honor
// ctx before applying effects and return promptly when canceled. Returning an
// error stops the script; ordinary tool denials should be structured JSON tool
// results instead, so the script can inspect them without gaining authority.
func Execute(ctx context.Context, executable, source, traceID string, invoke func(context.Context, string, json.RawMessage) (json.RawMessage, error)) (Result, error) {
	if len(source) > MaxSourceBytes || !utf8.ValidString(source) || len(traceID) > 256 {
		return Result{}, errors.New("invalid or oversized Code Mode source or trace ID")
	}
	ctx, cancel := context.WithTimeout(ctx, runTimeout)
	defer cancel()
	worker, err := startVerified(ctx, executable)
	if err != nil {
		if ctx.Err() != nil {
			return Result{}, ctx.Err()
		}
		return Result{}, &IsolationError{err}
	}
	defer worker.close()
	brokerCtx, stopBroker := context.WithCancel(ctx)
	defer stopBroker()
	go func() {
		select {
		case <-worker.done:
			stopBroker() // a dead worker can no longer request an edit
		case <-brokerCtx.Done():
		}
	}()
	if err := worker.send(launchMessage{Type: runMessage, Source: source, TraceID: traceID}); err != nil {
		return Result{}, workerError(ctx, "send source", err)
	}
	calls := 0
	for {
		var msg workerMessage
		if err := worker.receive(&msg); err != nil {
			return Result{}, workerError(ctx, "receive message", err)
		}
		if err := ctx.Err(); err != nil {
			return Result{}, err
		}
		switch msg.Type {
		case callMessage:
			if msg.ID != calls+1 || !validTool(msg.Tool, msg.Args) {
				return Result{}, errors.New("invalid Code Mode tool call")
			}
			if calls == MaxCalls {
				return Result{}, &RejectedCall{Name: msg.Tool, Args: msg.Args}
			}
			calls++
			if invoke == nil {
				return Result{}, errors.New("Code Mode has no Tool Broker")
			}
			reply, err := invoke(brokerCtx, msg.Tool, msg.Args)
			if ctx.Err() != nil {
				return Result{}, ctx.Err()
			}
			if brokerCtx.Err() != nil {
				return Result{}, errors.New("Code Mode worker exited during a nested call")
			}
			if err != nil {
				return Result{}, err
			}
			if len(reply) > maxToolBytes || !validObject(reply) {
				return Result{}, errors.New("invalid or oversized Code Mode broker result")
			}
			if err = worker.send(toolReply{Type: replyMessage, ID: msg.ID, Result: reply}); err != nil {
				return Result{}, workerError(ctx, "send tool result", err)
			}
		case doneMessage:
			if len(msg.Summary) > MaxSummaryBytes || len(msg.Error) > maxScriptErrorBytes {
				return Result{}, errors.New("oversized Code Mode summary")
			}
			if err := worker.finish(ctx); err != nil {
				return Result{}, err
			}
			result := Result{Summary: msg.Summary, Truncated: msg.Truncated}
			if msg.Error != "" {
				return result, errors.New(msg.Error)
			}
			return result, nil
		default:
			return Result{}, errors.New("unexpected Code Mode worker message")
		}
	}
}

type child struct {
	transport
	process  *os.Process
	from, to *os.File
	done     chan struct{}
	waitErr  error
}

func startChild(ctx context.Context, executable string) (*child, error) {
	path, err := filepath.Abs(executable)
	if err != nil || executable == "" {
		return nil, errors.New("Code Mode requires a trusted executable path")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	workerRead, parentWrite, err := os.Pipe()
	if err != nil {
		return nil, err
	}
	defer workerRead.Close()
	parentRead, workerWrite, err := os.Pipe()
	if err != nil {
		parentWrite.Close()
		return nil, err
	}
	defer workerWrite.Close()
	process, err := startWorker(path, workerRead, workerWrite)
	if err != nil {
		parentRead.Close()
		parentWrite.Close()
		return nil, err
	}
	w := &child{transport: transport{in: parentRead, out: parentWrite}, process: process, from: parentRead, to: parentWrite, done: make(chan struct{})}
	stop := context.AfterFunc(ctx, func() { _ = process.Kill() })
	go func() {
		state, err := process.Wait()
		stop()
		if err == nil && !state.Success() {
			err = &exec.ExitError{ProcessState: state}
		}
		w.waitErr = err
		close(w.done)
	}()
	return w, nil
}

func (w *child) finish(ctx context.Context) error {
	w.to.Close()
	w.from.Close()
	<-w.done
	if w.waitErr != nil {
		return workerError(ctx, "wait", w.waitErr)
	}
	return ctx.Err()
}

func (w *child) close() {
	w.to.Close()
	w.from.Close()
	_ = w.process.Kill()
	<-w.done
}

func workerError(ctx context.Context, stage string, err error) error {
	if e := ctx.Err(); e != nil {
		return e
	}
	return fmt.Errorf("Code Mode worker %s: %w", stage, err)
}

func startVerified(ctx context.Context, executable string) (*child, error) {
	if !seatbeltAvailable {
		return nil, errors.New("Code Mode requires a macOS build with cgo Seatbelt support")
	}
	// Use an existing readable file and a live loopback endpoint. Testing a
	// missing file or a closed port would not distinguish denial from absence.
	dir, err := os.MkdirTemp("", "thras-codemode-")
	if err != nil {
		return nil, errors.New("could not create the Code Mode isolation probe fixture; check the temporary directory")
	}
	defer os.RemoveAll(dir)
	nonce := rand.Text()
	if err := os.WriteFile(filepath.Join(dir, "readable"), []byte(nonce), 0600); err != nil {
		return nil, errors.New("could not write the Code Mode isolation probe fixture")
	}
	listener, err := net.ListenTCP("tcp4", &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		return nil, fmt.Errorf("listen for Code Mode isolation probe: %w", err)
	}
	defer listener.Close()
	worker, err := startChild(ctx, executable)
	if err != nil {
		return nil, workerError(ctx, "start", err)
	}
	verified := false
	defer func() {
		if !verified {
			worker.close()
		}
	}()
	// Bound the handshake separately from the script's execution budget.
	deadline := time.Now().Add(probeTimeout)
	if err := worker.from.SetReadDeadline(deadline); err != nil {
		return nil, workerError(ctx, "set probe read deadline", err)
	}
	if err := worker.to.SetWriteDeadline(deadline); err != nil {
		return nil, workerError(ctx, "set probe write deadline", err)
	}
	if err := worker.send(launchMessage{Type: probeMessage, Nonce: nonce, Fixture: dir, Port: listener.Addr().(*net.TCPAddr).Port}); err != nil {
		return nil, workerError(ctx, "send isolation probe", err)
	}
	var reply workerMessage
	if err := worker.receive(&reply); err != nil {
		return nil, workerError(ctx, "verify isolation", err)
	}
	if reply.Type == failureMessage && reply.Error != "" && len(reply.Error) <= maxScriptErrorBytes {
		return nil, fmt.Errorf("Code Mode isolation verification failed: %s", reply.Error)
	}
	if reply.Type != probeReplyMessage || reply.Nonce != nonce {
		return nil, errors.New("Code Mode isolation verification failed: invalid IPC challenge response")
	}
	if err := worker.from.SetReadDeadline(time.Time{}); err != nil {
		return nil, err
	}
	if err := worker.to.SetWriteDeadline(time.Time{}); err != nil {
		return nil, err
	}
	verified = true
	return worker, nil
}
