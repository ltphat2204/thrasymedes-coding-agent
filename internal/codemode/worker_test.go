package codemode

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"reflect"
	"strings"
	"testing"
	"time"
	"unicode/utf8"
)

func TestMain(m *testing.M) {
	if len(os.Args) >= 2 && os.Args[1] == "codemode-worker" {
		if err := Worker(os.Args[2:]); err != nil {
			os.Exit(1)
		}
		os.Exit(0)
	}
	os.Exit(m.Run())
}

func executable(t *testing.T) string {
	t.Helper()
	if !seatbeltAvailable {
		t.Skip("requires a macOS build with cgo")
	}
	// Optional test-only seam for proving the exact built CLI dispatch, not
	// just the package test helper. Production never reads this environment.
	if path := os.Getenv("THRAS_TEST_WORKER_EXECUTABLE"); path != "" {
		return path
	}
	path, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	return path
}

func TestVerifyIsolation(t *testing.T) {
	path := executable(t)
	// Worker gets no inherited credentials, even if the normal app process has
	// one. Verify fails if the worker sees *any* environment variable.
	t.Setenv("OPENAI_API_KEY", "harmless-probe-fixture")
	if err := Verify(context.Background(), path); err != nil {
		t.Fatalf("real worker verification: %v", err)
	}
}

func TestUnavailableNeverInvokesBroker(t *testing.T) {
	_, err := Execute(context.Background(), "/nonexistent/trusted-executable", `tools.read({path:"fixture"})`, "", func(context.Context, string, json.RawMessage) (json.RawMessage, error) {
		t.Fatal("unverified source invoked broker")
		return nil, nil
	})
	if err == nil {
		t.Fatal("expected verification failure")
	}
}

func TestWorkerNeedsPrivateLaunch(t *testing.T) {
	if err := Worker([]string{"unexpected"}); err == nil {
		t.Fatal("accepted arbitrary worker invocation")
	}
}

func TestRejectAmbientDescriptor(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, executable(t), "codemode-worker")
	cmd.Env = []string{}
	readPipe := func() (*os.File, *os.File) {
		t.Helper()
		r, w, err := os.Pipe()
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { r.Close(); w.Close() })
		return r, w
	}
	workerRead, _ := readPipe()
	parentRead, workerWrite := readPipe()
	ambient, _ := readPipe()
	cmd.ExtraFiles = []*os.File{workerRead, workerWrite, ambient}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer cmd.Wait()
	workerWrite.Close()
	if err := parentRead.SetReadDeadline(time.Now().Add(5 * time.Second)); err != nil {
		t.Fatal(err)
	}
	var msg workerMessage
	if err := (transport{in: parentRead}).receive(&msg); err != nil || msg.Type != failureMessage || !strings.Contains(msg.Error, "unexpected inherited") {
		t.Fatalf("got %+v, %v", msg, err)
	}
}

func TestBrokerIPC(t *testing.T) {
	source := `
if ([typeof process, typeof fetch, typeof require, typeof env, typeof console].some(x => x !== 'undefined')) throw 'ambient API';
if (tools.read.constructor('return typeof process')() !== 'undefined') throw 'host escape';
const read = tools.read({path:"a.cjs"});
if (read.content !== "hello" || !read.truncated) throw 'unexpected read';
const edit = tools.edit({path:"a.cjs"});
if (edit.error !== "denied") throw 'unexpected edit';
if (tools.readCheckLog({run_id:"abc"}).check.status !== "passed") throw 'unexpected check log';
if (!tools.invoke("shell", {command:"true"}).error) throw 'unexpected shell';
text(trace.id);
return {summary:read.content};`
	var calls []string
	replies := []json.RawMessage{
		json.RawMessage(`{"content":"hello","truncated":true}`),
		json.RawMessage(`{"error":"denied"}`),
		json.RawMessage(`{"check":{"status":"passed"}}`),
		json.RawMessage(`{"error":"not available"}`),
	}
	result, err := Execute(context.Background(), executable(t), source, "run-id", func(_ context.Context, name string, args json.RawMessage) (json.RawMessage, error) {
		calls = append(calls, name+":"+string(args))
		i := len(calls) - 1
		if i >= len(replies) {
			return nil, errors.New("unexpected call")
		}
		return replies[i], nil
	})
	if err != nil || result.Summary != "run-id\n{\"summary\":\"hello\"}" || result.Truncated {
		t.Fatalf("got %+v, %v", result, err)
	}
	want := []string{`read_file:{"path":"a.cjs"}`, `edit_file:{"path":"a.cjs"}`, `read_check_log:{"run_id":"abc"}`, `shell:{"command":"true"}`}
	if !reflect.DeepEqual(calls, want) {
		t.Fatalf("got %v, want %v", calls, want)
	}
}

func TestWorkerByteAndCallLimits(t *testing.T) {
	path := executable(t)
	for _, tc := range []struct {
		script string
		bytes  int
		cut    bool
	}{
		{`return 'a'.repeat(8192)`, 8192, false},
		{`text('👍'.repeat(4000)); return 'end'`, 8192, true},
		{`text('a'.repeat(8191)); text('👍')`, 8191, true},
		{`text('a'.repeat(8191)); text('b')`, 8191, true},
		{`return '\uD800'`, 3, false},
	} {
		t.Run(tc.script, func(t *testing.T) {
			got, err := Execute(context.Background(), path, tc.script, "", nil)
			if err != nil || got.Truncated != tc.cut || len(got.Summary) != tc.bytes || !utf8.ValidString(got.Summary) {
				t.Fatalf("got %v, truncated %v, bytes %d", err, got.Truncated, len(got.Summary))
			}
		})
	}
	calls := 0
	_, err := Execute(context.Background(), path, `for(let i=0;i<26;i++) { try {tools.read({})} catch {} }`, "", func(context.Context, string, json.RawMessage) (json.RawMessage, error) {
		calls++
		return json.RawMessage(`{}`), nil
	})
	if !errors.Is(err, ErrCallLimit) || calls != MaxCalls {
		t.Fatalf("got %v after %d calls", err, calls)
	}
}

func TestBrokerFailureStopsScript(t *testing.T) {
	path := executable(t)
	stop := errors.New("failed to persist receipt")
	calls := 0
	_, err := Execute(context.Background(), path, `try {tools.edit({})} catch {} tools.edit({});`, "", func(context.Context, string, json.RawMessage) (json.RawMessage, error) {
		calls++
		return nil, stop
	})
	if !errors.Is(err, stop) || calls != 1 {
		t.Fatalf("got %v after %d calls", err, calls)
	}
}

func TestCancelWorker(t *testing.T) {
	path := executable(t)
	t.Run("worker running", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		_, err := Execute(ctx, path, `tools.read({}); for (;;) {}`, "", func(context.Context, string, json.RawMessage) (json.RawMessage, error) {
			time.AfterFunc(30*time.Millisecond, cancel)
			return json.RawMessage(`{}`), nil
		})
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("got %v", err)
		}
	})
	t.Run("approval pending", func(t *testing.T) {
		// Verification may take longer on a cold machine, so begin cancellation
		// only once the tool callback has actually started waiting.
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		called := false
		_, err := Execute(ctx, path, `tools.edit({});`, "", func(ctx context.Context, _ string, _ json.RawMessage) (json.RawMessage, error) {
			called = true
			time.AfterFunc(10*time.Millisecond, cancel)
			<-ctx.Done()
			return nil, ctx.Err()
		})
		if !called || !errors.Is(err, context.Canceled) {
			t.Fatalf("got callback=%v, %v", called, err)
		}
	})
}

func TestScriptFailureAndNoAsyncBroker(t *testing.T) {
	path := executable(t)
	result, err := Execute(context.Background(), path, `
Promise.resolve().then(()=>tools.edit({}));
text("before");
throw "script stopped";
`, "", func(_ context.Context, name string, _ json.RawMessage) (json.RawMessage, error) {
		return nil, fmt.Errorf("unexpected async tool call %s", name)
	})
	if err == nil || !strings.Contains(err.Error(), "script stopped") || result.Summary != "before" {
		t.Fatalf("got %+v, %v", result, err)
	}
	result, err = Execute(context.Background(), path, `Promise.resolve().then(()=>tools.edit({})); return "sync only";`, "", func(_ context.Context, name string, _ json.RawMessage) (json.RawMessage, error) {
		return nil, fmt.Errorf("unexpected async tool call %s", name)
	})
	if err != nil || result.Summary != "sync only" {
		t.Fatalf("got %+v, %v", result, err)
	}
}

func TestWorkerAbruptExitClosesIPC(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	worker, err := startVerified(ctx, executable(t))
	if err != nil {
		t.Fatal(err)
	}
	defer worker.close()
	if err := worker.send(launchMessage{Type: runMessage, Source: `tools.read({}); for (;;) {}`}); err != nil {
		t.Fatal(err)
	}
	var msg workerMessage
	if err := worker.receive(&msg); err != nil || msg.Type != callMessage {
		t.Fatalf("got %+v, %v", msg, err)
	}
	if err := worker.cmd.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	if err := worker.receive(&msg); err == nil {
		t.Fatal("IPC survived worker termination")
	}
	if err := worker.finish(ctx); err == nil {
		t.Fatal("expected worker process failure")
	}
}

func TestRejectOversizedInboundFrame(t *testing.T) {
	var b [4]byte
	binary.BigEndian.PutUint32(b[:], maxFrameBytes+1)
	tx := transport{in: bytes.NewReader(b[:])}
	var msg workerMessage
	if err := tx.receive(&msg); err == nil || !strings.Contains(err.Error(), "frame length") {
		t.Fatalf("expected length error, got %v", err)
	}
}
