package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
)

func loginPlan(t *testing.T, c cliFixture, server string) {
	t.Helper()
	if out, err := c.chatGPT(server, "", "", "accounts", "login", "openai").CombinedOutput(); err != nil {
		t.Fatalf("login fixture failed: %s (%v)", out, err)
	}
}

func startPinnedPlan(t *testing.T, c cliFixture, server string) string {
	t.Helper()
	out, err := c.chatGPT(server, "", "", "run", "--provider", "chatgpt", "--model", "pinned-plan-model", "--output", "jsonl", "original question").Output()
	if err != nil {
		t.Fatalf("start fixture failed: %s (%v)", out, err)
	}
	return records(t, string(out))[0]["session_id"].(string)
}

func planReply(w http.ResponseWriter) {
	complete(w, []obj{{"type": "message", "role": "assistant", "content": []obj{{"type": "output_text", "text": "Pinned plan reply"}}}}, nil)
}

func TestChatGPTResumeInfersSavedRouteWithoutConsultingCatalog(t *testing.T) {
	c := newCLI(t)
	var requests atomic.Int32
	server := planServer(t, "", func(w http.ResponseWriter, r *http.Request) {
		var body obj
		if r.URL.Path != "/v1/responses" || r.Header.Get("Authorization") != "Bearer "+planAccess || json.NewDecoder(r.Body).Decode(&body) != nil || body["model"] != "pinned-plan-model" {
			t.Error("request did not use the saved plan route and model")
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		if requests.Add(1) == 2 && !strings.Contains(fmt.Sprint(body["input"]), "original question") {
			t.Error("resume did not restore local history")
		}
		planReply(w)
	})
	loginPlan(t, c, server.URL)
	id := startPinnedPlan(t, c, server.URL)
	cmd := c.chatGPT(server.URL, "", testKey, "resume", "--output", "jsonl", id)
	cmd.Stdin = strings.NewReader("follow-up\n")
	out, err := cmd.CombinedOutput()
	if err != nil || requests.Load() != 2 || !strings.Contains(string(out), "model: pinned-plan-model") || !strings.Contains(string(out), "Pinned plan reply") {
		t.Fatalf("resume did not select the saved plan route: %s (%v)", out, err)
	}
	_, persisted := c.session(id)
	if strings.Contains(persisted, planAccess) || strings.Contains(persisted, planRefresh) || strings.Contains(persisted, "scripted-subject") {
		t.Fatal("session persisted private ChatGPT data")
	}
}
