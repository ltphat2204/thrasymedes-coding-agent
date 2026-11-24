//go:build darwin && cgo

package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"thrasymedes/internal/infrastructure/session"
)

func TestM6NestedSensitiveEditCannotSkipGate(t *testing.T) {
	c := newCLI(t)
	c.file("credentials/config.txt", "old\n")
	c.file("other.txt", "untouched\n")
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body := readRequest(t, r)
		if calls.Add(1) != 1 || !offeredCode(t, body) {
			t.Error("expected one Code Mode request before the gate")
		}
		complete(w, []obj{scriptCall("nested-sensitive", obj{"source": `tools.edit({path:"credentials/config.txt",content:"new\n"}); return tools.edit({path:"other.txt",content:"second\n"});`})}, nil)
	}))
	defer server.Close()
	out := expectExit(t, c.cmd(server.URL, "run", "--output", "json", "--workflow", "direct", "--non-interactive", "Update a setting"), 3)
	var gate session.Gate
	if err := json.Unmarshal(out, &gate); err != nil || gate.Kind != "sensitive_edit" || gate.Status != session.GatePending {
		t.Fatalf("nested tool escaped the safety boundary: %s (%v)", out, err)
	}
	id, _, _ := strings.Cut(gate.ID, ":")
	expectExit(t, c.cmd("", "gate", "reject", gate.ID, gate.Kind, gate.Fingerprint), 0)
	expectExit(t, c.cmd(server.URL, "resume", "--non-interactive", id), 1)
	if calls.Load() != 1 {
		t.Fatal("rejected nested gate contacted the provider")
	}
	c.content("credentials/config.txt", "old\n")
	c.content("other.txt", "untouched\n")
}
