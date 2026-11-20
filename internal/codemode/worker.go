package codemode

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"runtime/debug"
	"strings"
	"time"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/dop251/goja"
)

const maxScriptErrorBytes = 1024

// Worker is the private subprocess entry point. The executable must dispatch
// this before any normal CLI configuration, authentication, or log handling.
// It never evaluates source until it has confined itself and made all probes.
func Worker(args []string) error {
	if len(args) != 0 || !seatbeltAvailable {
		return errors.New("Code Mode worker requires a verified private launch")
	}
	in, out := os.NewFile(3, "broker-in"), os.NewFile(4, "broker-out")
	if in == nil || out == nil {
		return errors.New("Code Mode worker requires inherited broker pipes")
	}
	defer in.Close()
	defer out.Close()
	if !isPipe(in) || !isPipe(out) {
		return errors.New("Code Mode worker requires inherited broker pipes")
	}
	t := transport{in: in, out: out}
	fail := func(err error) error {
		_ = t.send(workerMessage{Type: failureMessage, Error: err.Error()})
		return err
	}
	if len(os.Environ()) != 0 {
		return fail(errors.New("Code Mode worker inherited an ambient environment"))
	}
	if err := verifyDescriptors(); err != nil {
		return fail(err)
	}
	if err := confine(); err != nil {
		return fail(err)
	}
	var probe launchMessage
	if err := t.receive(&probe); err != nil {
		return err
	}
	if probe.Type != probeMessage {
		return fail(errors.New("Code Mode worker did not receive an isolation challenge"))
	}
	if err := proveDenials(probe); err != nil {
		return fail(err)
	}
	if err := t.send(workerMessage{Type: probeReplyMessage, Nonce: probe.Nonce}); err != nil {
		return err
	}
	var run launchMessage
	if err := t.receive(&run); errors.Is(err, io.EOF) {
		return nil // verification without execution
	} else if err != nil {
		return err
	}
	if run.Type != runMessage || len(run.Source) > MaxSourceBytes || len(run.TraceID) > 256 {
		return errors.New("invalid Code Mode script message")
	}

	// The host enforces the deadline, including approval waits. The worker
	// also limits its own lifetime if the host process disappears mid-script.
	watchdog := time.AfterFunc(runTimeout, func() { os.Exit(124) })
	defer watchdog.Stop()
	// A soft Go heap target helps bound transient memory pressure. This is
	// not a hard memory limit.
	debug.SetMemoryLimit(64 << 20)
	result, err := runScript(t, run)
	if err != nil {
		return err
	}
	return t.send(result)
}

func isPipe(f *os.File) bool {
	info, err := f.Stat()
	return err == nil && info.Mode()&os.ModeNamedPipe != 0
}

type asyncContext struct{ resumed bool }

func (*asyncContext) Grab() any     { return nil }
func (a *asyncContext) Resumed(any) { a.resumed = true }
func (a *asyncContext) Exited()     { a.resumed = false }

// workerAbort escapes JS entirely: transport failures are not guest-catchable.
type workerAbort struct{ err error }

func runScript(t transport, run launchMessage) (result workerMessage, err error) {
	defer func() {
		if p := recover(); p != nil {
			if abort, ok := p.(workerAbort); ok {
				err = abort.err
				return
			}
			panic(p)
		}
	}()
	vm := goja.New()
	vm.SetMaxCallStackSize(256)
	async := &asyncContext{}
	vm.SetAsyncContextTracker(async)
	// Capture only JS intrinsics. Do not use vm.ToValue on a Go struct, map,
	// slice, error, or tool response: those would expose reflective objects.
	jsonObj := vm.Get("JSON").ToObject(vm)
	parse, _ := goja.AssertFunction(jsonObj.Get("parse"))
	stringify, _ := goja.AssertFunction(jsonObj.Get("stringify"))
	strict := goja.Undefined()
	tools := vm.NewObject()
	trace := vm.NewObject()
	if err := tools.SetPrototype(nil); err != nil {
		return result, err
	}
	if err := trace.SetPrototype(nil); err != nil {
		return result, err
	}
	if err := trace.Set("id", vm.ToValue(run.TraceID)); err != nil {
		return result, err
	}
	calls := 0
	invoke := func(name string, arg goja.Value) goja.Value {
		if async.resumed {
			panic(vm.NewTypeError("Code Mode tools must be called synchronously"))
		}
		if goja.IsUndefined(arg) {
			arg = vm.NewObject()
			if err := arg.(*goja.Object).SetPrototype(nil); err != nil {
				panic(workerAbort{err})
			}
		}
		encoded, err := stringify(strict, arg)
		if err != nil {
			panic(err)
		}
		s, ok := encoded.(goja.String)
		if !ok || s.Length() > maxToolBytes {
			panic(vm.NewTypeError("invalid or oversized Code Mode tool arguments"))
		}
		args := json.RawMessage(s.String())
		if !validTool(name, args) {
			panic(vm.NewTypeError("Code Mode tool requires a bounded name and JSON object arguments"))
		}
		calls++
		if err := t.send(workerMessage{Type: callMessage, ID: calls, Tool: name, Args: args}); err != nil {
			panic(workerAbort{err})
		}
		var reply toolReply
		if err := t.receive(&reply); err != nil {
			panic(workerAbort{err})
		}
		if reply.Type != replyMessage || reply.ID != calls || len(reply.Result) > maxToolBytes || !validObject(reply.Result) {
			panic(workerAbort{errors.New("invalid Code Mode broker response")})
		}
		value, err := parse(strict, vm.ToValue(string(reply.Result)))
		if err != nil {
			panic(workerAbort{err})
		}
		return value
	}
	if err := tools.Set("invoke", func(call goja.FunctionCall) goja.Value {
		name, ok := call.Argument(0).(goja.String)
		if !ok || name.Length() > 128 {
			panic(vm.NewTypeError("Code Mode tool name must be a bounded string"))
		}
		return invoke(name.String(), call.Argument(1))
	}); err != nil {
		return result, err
	}
	for alias, toolName := range map[string]string{"read": "read_file", "edit": "edit_file", "readCheckLog": "read_check_log"} {
		if err := tools.Set(alias, func(call goja.FunctionCall) goja.Value {
			return invoke(toolName, call.Argument(0))
		}); err != nil {
			return result, err
		}
	}
	var summary summaryBuffer
	emit := func(value goja.Value) error {
		if summary.truncated || goja.IsUndefined(value) || async.resumed {
			return nil
		}
		s, ok := value.(goja.String)
		if !ok {
			encoded, err := stringify(strict, value)
			if err != nil {
				return err
			}
			s, ok = encoded.(goja.String)
			if !ok {
				return nil // JSON.stringify returns undefined for unrepresentable values.
			}
		}
		summary.add(s)
		return nil
	}
	if err := vm.Set("text", func(call goja.FunctionCall) goja.Value {
		for _, arg := range call.Arguments {
			if err := emit(arg); err != nil {
				panic(err)
			}
		}
		return goja.Undefined()
	}); err != nil {
		return result, err
	}
	if err := vm.Set("tools", tools); err != nil {
		return result, err
	}
	if err := vm.Set("trace", trace); err != nil {
		return result, err
	}
	// The intrinsic constructor parses source as a function body, not as part
	// of a concatenated program that guest syntax could escape.
	fn, scriptErr := vm.New(vm.Get("Function"), vm.ToValue("\"use strict\";\n"+run.Source))
	if scriptErr == nil {
		call, _ := goja.AssertFunction(fn)
		var value goja.Value
		value, scriptErr = call(strict)
		if scriptErr == nil {
			scriptErr = emit(value)
		}
	}
	msg := workerMessage{Type: doneMessage, Summary: summary.out.String(), Truncated: summary.truncated}
	if scriptErr != nil {
		msg.Error = scriptError(scriptErr)
	}
	return msg, nil
}

func scriptError(err error) string {
	var exception *goja.Exception
	if errors.As(err, &exception) {
		// Do not call a guest object's String method when reporting errors; it
		// can invoke tools, allocate arbitrary memory, or run indefinitely.
		if s, ok := exception.Value().(goja.String); ok && s.Length() <= 200 {
			return fmt.Sprintf("Code Mode JavaScript threw: %s", s.String())
		}
	}
	return "Code Mode JavaScript failed (invalid script or runtime exception)"
}

type summaryBuffer struct {
	out       strings.Builder
	truncated bool
}

func (s *summaryBuffer) add(value goja.String) {
	if value.Length() == 0 || s.truncated {
		return
	}
	start := s.out.Len()
	for i := 0; i < value.Length(); i++ {
		r := rune(value.CharAt(i))
		if utf16.IsSurrogate(r) && i+1 < value.Length() {
			if pair := utf16.DecodeRune(r, rune(value.CharAt(i+1))); pair != utf8.RuneError {
				r = pair
				i++
			}
		}
		if !utf8.ValidRune(r) {
			r = utf8.RuneError
		}
		need := utf8.RuneLen(r)
		if s.out.Len() == start && start > 0 {
			need++ // separate text() calls and a returned result by newlines
		}
		if s.out.Len()+need > MaxSummaryBytes {
			s.truncated = true
			return
		}
		if s.out.Len() == start && start > 0 {
			s.out.WriteByte('\n')
		}
		s.out.WriteRune(r)
	}
}
