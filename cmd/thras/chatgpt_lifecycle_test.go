package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"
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

const rotatedAccess = "scripted-plan-rotated-access-private"
const rotatedRefresh = "scripted-plan-rotated-refresh-private"

func TestChatGPTRevokedRefreshRequiresSameAccountReauthorization(t *testing.T) {
	c := newCLI(t)
	var exchanges atomic.Int32
	revoked := planServer(t, "short-access", nil, func(w http.ResponseWriter, r *http.Request) {
		exchanges.Add(1)
		w.WriteHeader(http.StatusBadRequest)
		fmt.Fprintf(w, `{"error":"refresh_token_invalidated","error_description":%q}`, planRefresh)
	})
	loginPlan(t, c, revoked.URL)
	for range 2 {
		out, err := c.chatGPT(revoked.URL, "", testKey, "models", "list", "--provider", "chatgpt").CombinedOutput()
		if err == nil || !strings.Contains(string(out), "accounts login openai") || strings.Contains(string(out), planRefresh) {
			t.Fatalf("revoked connection did not stop safely: %s (%v)", out, err)
		}
	}
	if exchanges.Load() != 1 {
		t.Fatal("a revoked refresh token was sent again")
	}
	other := planServer(t, "different-subject", nil)
	out, err := c.chatGPT(other.URL, "returning", "", "accounts", "login", "openai").CombinedOutput()
	if err == nil || !strings.Contains(string(out), "different ChatGPT identity") {
		t.Fatalf("returning authorization did not reject the different subject: %s (%v)", out, err)
	}
	restored := planServer(t, "", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/responses" || r.Header.Get("Authorization") != "Bearer "+planAccess {
			t.Error("restored authorization did not use the original plan")
		}
		planReply(w)
	})
	out, err = c.chatGPT(restored.URL, "returning", "", "accounts", "login", "openai").CombinedOutput()
	if err != nil || !strings.Contains(string(out), "Using ChatGPT plan") {
		t.Fatalf("could not restore the original registration: %s (%v)", out, err)
	}
	startPinnedPlan(t, c, restored.URL)
}

func TestChatGPTConcurrentCatalogAndInferenceShareRotatingRefresh(t *testing.T) {
	c := newCLI(t)
	var exchanges, requests atomic.Int32
	server := planServer(t, "short-access", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+rotatedAccess {
			t.Error("request did not use the refreshed ChatGPT credential")
		}
		requests.Add(1)
		switch r.URL.Path {
		case "/v1/models":
			fmt.Fprint(w, `{"models":[{"visibility":"list","slug":"scripted-new","display_name":"`+rotatedRefresh+`"}]}`)
		case "/v1/responses":
			planReply(w)
		default:
			t.Error("refresh switched endpoint")
		}
	}, func(w http.ResponseWriter, r *http.Request) {
		if exchanges.Add(1) != 1 || r.Method != "POST" || r.Form.Get("client_id") != "oaiapp_scripted" || r.Form.Get("refresh_token") != planRefresh || r.Form.Get("resource") != "https://api.openai.com/v1" || r.Form.Has("scope") || r.Header.Get("Authorization") != "" {
			t.Error("refresh did not use the single issued client and rotating token")
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		time.Sleep(200 * time.Millisecond)
		fmt.Fprintf(w, `{"access_token":%q,"refresh_token":%q,"token_type":"Bearer","expires_in":3600}`, rotatedAccess, rotatedRefresh)
	})
	loginPlan(t, c, server.URL)
	time.Sleep(time.Second)
	results := make(chan error, 2)
	for _, args := range [][]string{{"models", "list", "--provider", "chatgpt"}, {"run", "--provider", "chatgpt", "--model", "pinned-plan-model", "question"}} {
		go func() {
			out, err := c.chatGPT(server.URL, "", testKey, args...).CombinedOutput()
			if err != nil || strings.Contains(string(out), rotatedAccess) || strings.Contains(string(out), rotatedRefresh) {
				results <- fmt.Errorf("plan operation failed or leaked credentials: %s (%v)", out, err)
				return
			}
			results <- nil
		}()
	}
	for range 2 {
		if err := <-results; err != nil {
			t.Error(err)
		}
	}
	if exchanges.Load() != 1 || requests.Load() != 2 {
		t.Fatal("concurrent operations did not both proceed with one refresh")
	}
}
