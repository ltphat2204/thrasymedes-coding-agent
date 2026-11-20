package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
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

func TestChatGPTRegistrationsRequireExplicitSelectionAndIsolateCredentials(t *testing.T) {
	c := newCLI(t)
	var catalogCredential string
	server := planServer(t, "", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v1/models" {
			catalogCredential = r.Header.Get("Authorization")
			fmt.Fprint(w, `{"models":[{"visibility":"list","slug":"first-account-model"}]}`)
			return
		}
		planReply(w)
	})
	loginPlan(t, c, server.URL)
	firstOut, err := c.chatGPT(server.URL, "", "", "accounts", "list", "openai").CombinedOutput()
	if err != nil {
		t.Fatal(err)
	}
	firstID := strings.Fields(strings.TrimSpace(string(firstOut)))[0]
	other := planServer(t, "different-subject", func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/models":
			if r.Header.Get("Authorization") != "Bearer other-"+planAccess {
				t.Error("second catalog used the wrong account")
			}
			fmt.Fprint(w, `{"models":[{"visibility":"list","slug":"second-account-model"}]}`)
		case "/v1/responses":
			var body obj
			if r.Header.Get("Authorization") != "Bearer other-"+planAccess || json.NewDecoder(r.Body).Decode(&body) != nil || body["model"] != "second-account-model" {
				t.Error("inference did not use the explicitly selected account and model")
			}
			planReply(w)
		default:
			t.Errorf("unexpected second-account request: %s", r.URL.Path)
		}
	})
	secondOut, err := c.chatGPT(other.URL, "", "", "accounts", "login", "openai", "--new").CombinedOutput()
	if err != nil {
		t.Fatalf("save second registration: %s (%v)", secondOut, err)
	}
	var secondID string
	for _, field := range strings.Fields(string(secondOut)) {
		if len(field) == 64 {
			secondID = field
			break
		}
	}
	if firstID == secondID {
		t.Fatal("distinct ChatGPT identities received the same account ID")
	}
	listed, err := c.chatGPT(server.URL, "", "", "accounts", "list", "openai").CombinedOutput()
	if err != nil || !strings.Contains(string(listed), firstID+" (active)") || !strings.Contains(string(listed), secondID) {
		t.Fatalf("saving a registration changed the active account: %s (%v)", listed, err)
	}
	if out, err := c.chatGPT(server.URL, "", "", "accounts", "use", "openai", "--account", secondID).CombinedOutput(); err != nil {
		t.Fatalf("explicit account selection failed: %s (%v)", out, err)
	}
	catalog, err := c.chatGPT(other.URL, "", "", "models", "list", "--provider", "chatgpt").CombinedOutput()
	if err != nil || !strings.Contains(string(catalog), "second-account-model") || strings.Contains(string(catalog), "first-account-model") {
		t.Fatalf("active account catalog was not isolated: %s (%v)", catalog, err)
	}
	if out, err := c.chatGPT(other.URL, "", "", "run", "--provider", "chatgpt", "--model", "second-account-model", "question").CombinedOutput(); err != nil || !strings.Contains(string(out), "Pinned plan reply") {
		t.Fatalf("selected second account could not serve inference: %s (%v)", out, err)
	}
	listed, err = c.chatGPT(server.URL, "", "", "accounts", "list", "openai").CombinedOutput()
	if err != nil || !strings.Contains(string(listed), secondID+" (active)") {
		t.Fatalf("explicit selection did not activate the requested account: %s (%v)", listed, err)
	}
	if out, err := c.chatGPT(server.URL, "", "", "accounts", "use", "openai", "--account", firstID).CombinedOutput(); err != nil {
		t.Fatalf("switching back to first account failed: %s (%v)", out, err)
	}
	if out, err := c.chatGPT(server.URL, "", "", "models", "list", "--provider", "chatgpt").CombinedOutput(); err != nil || !strings.Contains(string(out), "first-account-model") || catalogCredential != "Bearer "+planAccess {
		t.Fatalf("catalog did not use the selected account: %s (%v), credential=%q", out, err, catalogCredential)
	}
	if out, err := c.chatGPT(server.URL, "", "", "accounts", "logout", "openai").CombinedOutput(); err != nil {
		t.Fatalf("selected account sign-out failed: %s (%v)", out, err)
	}
	listed, err = c.chatGPT(server.URL, "", "", "accounts", "list", "openai").CombinedOutput()
	if err != nil || strings.Contains(string(listed), "(active)") || !strings.Contains(string(listed), firstID) || !strings.Contains(string(listed), secondID) {
		t.Fatalf("sign-out affected another registration or activated it automatically: %s (%v)", listed, err)
	}
	archived, err := os.ReadFile(filepath.Join(c.home, "config", "thras", "chatgpt-account-"+firstID+".json"))
	if err != nil || bytes.Contains(archived, []byte(planAccess)) || bytes.Contains(archived, []byte(planRefresh)) {
		t.Fatalf("signed-out account archive retained credentials: %v", err)
	}
	if out, err := c.chatGPT(server.URL, "", "", "accounts", "use", "openai", "--account", firstID).CombinedOutput(); err == nil || !strings.Contains(string(out), "signed out") {
		t.Fatalf("signed-out credentials remained available in an archive: %s (%v)", out, err)
	}
	if out, err := c.chatGPT(other.URL, "", "", "accounts", "use", "openai", "--account", secondID).CombinedOutput(); err != nil {
		t.Fatalf("other registration was damaged by selected-account sign-out: %s (%v)", out, err)
	}
	if out, err := c.chatGPT(other.URL, "", "", "models", "list", "--provider", "chatgpt").CombinedOutput(); err != nil || !strings.Contains(string(out), "second-account-model") {
		t.Fatalf("other account could not be selected after sign-out: %s (%v)", out, err)
	}
}

func TestNamedChatGPTDefaultRouteUsesTheFixedPlanEndpointAndPinsModel(t *testing.T) {
	c := newCLI(t)
	var requests atomic.Int32
	server := planServer(t, "", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/responses" || r.Header.Get("Authorization") != "Bearer "+planAccess {
			t.Error("named route did not use the active plan at the fixed origin")
		}
		var body obj
		if json.NewDecoder(r.Body).Decode(&body) != nil || body["model"] != "pinned-plan-model" {
			t.Error("named route did not use the configured model")
		}
		requests.Add(1)
		planReply(w)
	})
	loginPlan(t, c, server.URL)
	config := `schema: thras.config/v1
model: {default_route: primary}
providers:
  openai-main: {kind: openai-responses, base_url: 'https://api.openai.com/v1'}
accounts:
  chatgpt: {endpoint: openai-main, credential: 'chatgpt-plan:active'}
routes:
  primary: {account: chatgpt, model: pinned-plan-model}
`
	writeConfig := func(data string) {
		path := filepath.Join(c.home, ".config", "thras")
		if err := os.MkdirAll(path, 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(path, "config.yaml"), []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	writeConfig(config)
	out := expectExit(t, c.chatGPT(server.URL, "", testKey, "run", "--output", "jsonl", "start"), 0)
	id := finishedSession(t, out, "Pinned plan reply")
	writeConfig(strings.Replace(config, "https://api.openai.com/v1", server.URL, 1))
	if out, err := c.chatGPT(server.URL, "", testKey, "run", "--model", "primary", "start").CombinedOutput(); err == nil || requests.Load() != 1 {
		t.Fatalf("untrusted plan endpoint accepted or caused fallback: %v\n%s", err, out)
	}
	cmd := c.chatGPT(server.URL, "", testKey, "resume", id)
	cmd.Stdin = strings.NewReader("continue\n")
	if out, err := cmd.CombinedOutput(); err != nil || requests.Load() != 2 {
		t.Fatalf("resume did not keep the stored plan route: %v\n%s", err, out)
	}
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

func TestChatGPTResumeRejectsDifferentExplicitOrPersistedRoute(t *testing.T) {
	c := newCLI(t)
	server := planServer(t, "", func(w http.ResponseWriter, r *http.Request) { planReply(w) })
	loginPlan(t, c, server.URL)
	id := startPinnedPlan(t, c, server.URL)
	for _, flags := range [][]string{{"--provider", "openai"}, {"--model", "other-model"}} {
		args := append(append([]string{"resume"}, flags...), id)
		assertResumeRefused(t, c.chatGPT("", "", testKey, args...), "model route differs")
	}
	_, persisted := c.session(id)
	broken := strings.Replace(persisted, `"endpoint":"https://api.openai.com/v1"`, `"endpoint":"https://another.example/v1"`, 1)
	if broken == persisted {
		t.Fatal("test fixture did not replace the persisted endpoint")
	}
	if err := os.WriteFile(c.logPath(id), []byte(broken), 0600); err != nil {
		t.Fatal(err)
	}
	assertResumeRefused(t, c.chatGPT("", "", testKey, "resume", id), "model route differs")
	if data, err := os.ReadFile(c.logPath(id)); err != nil || string(data) != broken {
		t.Fatal("refused route change appended to the session")
	}
}

func TestChatGPTResumeRefreshKeepsTheSavedPin(t *testing.T) {
	c := newCLI(t)
	c.file("note.txt", "earlier tool output: "+rotatedRefresh)
	var requests, exchanges atomic.Int32
	server := planServer(t, "expiring-session", func(w http.ResponseWriter, r *http.Request) {
		want := planAccess
		n := requests.Add(1)
		if n == 3 {
			want = rotatedAccess
		}
		var body obj
		if r.URL.Path != "/v1/responses" || r.Header.Get("Authorization") != "Bearer "+want || json.NewDecoder(r.Body).Decode(&body) != nil || body["model"] != "pinned-plan-model" {
			t.Error("refresh did not keep the saved endpoint, account and model")
		}
		input := fmt.Sprint(body["input"])
		switch n {
		case 1:
			complete(w, []obj{planTool(toolCall("safe-history-read", "read_file", `{"path":"note.txt"}`))}, nil)
			return
		case 2:
			cut := len(rotatedAccess) / 2
			complete(w, []obj{{"type": "message", "role": "assistant", "content": []obj{
				{"type": "output_text", "text": "Pinned plan reply; earlier assistant data: " + rotatedAccess[:cut]},
				{"type": "refusal", "refusal": rotatedAccess[cut:]},
			}}}, nil)
			return
		}
		if strings.Contains(input, rotatedAccess) || strings.Contains(input, rotatedRefresh) || !strings.Contains(input, "earlier assistant data: [REDACTED]") ||
			!strings.Contains(input, "earlier tool output: [REDACTED]") || strings.Count(input, "call_id:safe-history-read") != 2 {
			t.Error("historical assistant text, refusal, and tool output were not safely correlated and re-sanitized after refresh")
		}
		planReply(w)
	}, func(w http.ResponseWriter, r *http.Request) {
		if exchanges.Add(1) != 1 || r.Form.Get("refresh_token") != planRefresh || r.Form.Get("client_id") != "oaiapp_scripted" {
			t.Error("unexpected refresh token or registration")
		}
		fmt.Fprintf(w, `{"access_token":%q,"refresh_token":%q,"token_type":"Bearer","expires_in":3600}`, rotatedAccess, rotatedRefresh)
	})
	loginPlan(t, c, server.URL)
	id := startPinnedPlan(t, c, server.URL)
	_, before := c.session(id)
	time.Sleep(3 * time.Second)
	cmd := c.chatGPT(server.URL, "", testKey, "resume", id)
	cmd.Stdin = strings.NewReader("resume with rotation " + rotatedAccess + " " + rotatedRefresh + "\n")
	out, err := cmd.CombinedOutput()
	if err != nil || !strings.Contains(string(out), "Pinned plan reply") || requests.Load() != 3 || exchanges.Load() != 1 {
		t.Fatalf("expired session did not resume after one refresh: %s (%v)", out, err)
	}
	_, after := c.session(id)
	if !strings.HasPrefix(after, before) || strings.Contains(strings.TrimPrefix(after, before)+string(out), rotatedAccess) || strings.Contains(strings.TrimPrefix(after, before)+string(out), rotatedRefresh) {
		t.Fatal("refresh changed the saved route/history or newly exposed credentials")
	}
}

func TestChatGPTResumeRejectsEncodedCredentialInHistoricalCallAfterRefresh(t *testing.T) {
	c := newCLI(t)
	c.file(rotatedAccess, "inert fixture content")
	var requests, exchanges atomic.Int32
	server := planServer(t, "expiring-session", func(w http.ResponseWriter, r *http.Request) {
		switch requests.Add(1) {
		case 1:
			arguments := `{"path":"\u0073` + rotatedAccess[1:] + `"}`
			complete(w, []obj{planTool(toolCall("historical-read", "read_file", arguments))}, nil)
		case 2:
			planReply(w)
		default:
			t.Error("unsafe historical call reached inference after refresh")
			w.WriteHeader(http.StatusBadRequest)
		}
	}, func(w http.ResponseWriter, r *http.Request) {
		exchanges.Add(1)
		fmt.Fprintf(w, `{"access_token":%q,"refresh_token":%q,"token_type":"Bearer","expires_in":3600}`, rotatedAccess, rotatedRefresh)
	})
	loginPlan(t, c, server.URL)
	id := startPinnedPlan(t, c, server.URL)
	_, before := c.session(id)
	if !strings.Contains(before, "historical-read") || !strings.Contains(before, "inert fixture content") {
		t.Fatal("the original call/result pair was not persisted")
	}
	time.Sleep(3 * time.Second)
	cmd := c.chatGPT(server.URL, "", testKey, "resume", id)
	cmd.Stdin = strings.NewReader("continue after rotation\n")
	out, err := cmd.CombinedOutput()
	if err == nil || requests.Load() != 2 || exchanges.Load() != 1 || !strings.Contains(string(out), "unsafe tool call in OpenAI continuation history") || strings.Contains(string(out), rotatedAccess) {
		t.Fatalf("encoded historical credential was not rejected safely: %v\n%s", err, out)
	}
}

func TestChatGPTResumeRejectsAnotherActiveIdentityBeforeRefreshOrInference(t *testing.T) {
	c := newCLI(t)
	var requests atomic.Int32
	original := planServer(t, "", func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/.well-known/openid-configuration":
			fmt.Fprint(w, `{"revocation_endpoint":"https://auth.openai.com/api/accounts/oauth/revoke"}`)
		case "/api/accounts/oauth/revoke":
		case "/v1/responses":
			if r.Header.Get("Authorization") != "Bearer "+planAccess {
				t.Error("original account used a replacement credential")
			}
			requests.Add(1)
			planReply(w)
		default:
			t.Error("unexpected credential request")
		}
	})
	loginPlan(t, c, original.URL)
	id := startPinnedPlan(t, c, original.URL)
	events, before := c.session(id)
	account := events[0]["data"].(obj)["account"].(string)
	logout := func(server string) {
		t.Helper()
		if out, err := c.chatGPT(server, "", "", "accounts", "logout", "openai").CombinedOutput(); err != nil {
			t.Fatalf("logout failed: %s (%v)", out, err)
		}
	}
	logout(original.URL)
	other := planServer(t, "near-expiry-other", func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/.well-known/openid-configuration":
			fmt.Fprint(w, `{"revocation_endpoint":"https://auth.openai.com/api/accounts/oauth/revoke"}`)
		case "/api/accounts/oauth/revoke":
		default:
			t.Error("resume sent a model request using the other account")
		}
	}, func(w http.ResponseWriter, r *http.Request) {
		t.Error("resume tried to refresh the other account")
		w.WriteHeader(http.StatusBadRequest)
	})
	out, err := c.chatGPT(other.URL, "", "", "accounts", "login", "openai", "--new").CombinedOutput()
	if err != nil || !strings.Contains(string(out), "registration saved") {
		t.Fatalf("could not save another registration without switching accounts: %s (%v)", out, err)
	}
	var otherAccount string
	for _, field := range strings.Fields(string(out)) {
		if len(field) == 64 {
			otherAccount = field
			break
		}
	}
	if otherAccount == "" {
		t.Fatalf("missing saved account ID: %s", out)
	}
	if out, err := c.chatGPT(other.URL, "", "", "accounts", "use", "openai", "--account", otherAccount).CombinedOutput(); err != nil {
		t.Fatalf("explicit switch to the other account failed: %s (%v)", out, err)
	}
	cmd := c.chatGPT(other.URL, "", testKey, "resume", id)
	cmd.Stdin = strings.NewReader("do not send this\n")
	out, err = cmd.CombinedOutput()
	if err == nil || !strings.Contains(string(out), "different ChatGPT account") || !strings.Contains(string(out), "original account") || !strings.Contains(string(out), "accounts use openai --account") {
		t.Fatalf("different account refusal was not actionable: %s (%v)", out, err)
	}
	_, after := c.session(id)
	if before != after {
		t.Fatal("refused resume changed the session")
	}
	logout(other.URL)
	out, err = c.chatGPT(original.URL, "signed-out-returning", "", "accounts", "login", "openai", "--account", account).CombinedOutput()
	if err != nil || !strings.Contains(string(out), "Using ChatGPT plan") {
		t.Fatalf("original registration could not be reused: %s (%v)", out, err)
	}
	cmd = c.chatGPT(original.URL, "", testKey, "resume")
	cmd.Stdin = strings.NewReader("now resume\n")
	if out, err := cmd.CombinedOutput(); err != nil || requests.Load() != 2 || !strings.Contains(string(out), "Pinned plan reply") {
		t.Fatalf("original account could not resume its latest session: %s (%v)", out, err)
	}
}

func TestChatGPTLogoutClearsTokensAndStopsAnOpenConversation(t *testing.T) {
	for _, mode := range []string{"success", "transient", "unconfirmed", "off-origin", "redirect"} {
		t.Run(mode, func(t *testing.T) {
			c := newCLI(t)
			var revokes, requests atomic.Int32
			server := planServer(t, "", func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case "/.well-known/openid-configuration":
					if r.Method != "GET" || r.Header.Get("Authorization") != "" {
						t.Error("discovery must not receive credentials")
					}
					host := "auth.openai.com"
					if mode == "off-origin" {
						host = "api.openai.com"
					}
					fmt.Fprintf(w, `{"revocation_endpoint":"https://%s/api/accounts/oauth/revoke"}`, host)
				case "/api/accounts/oauth/revoke":
					if r.ParseForm() != nil || r.Method != "POST" || !strings.HasPrefix(r.Header.Get("Content-Type"), "application/x-www-form-urlencoded") || r.Form.Get("token") != planRefresh || r.Form.Get("token_type_hint") != "refresh_token" || r.Form.Get("client_id") != "oaiapp_scripted" || r.Header.Get("Authorization") != "" {
						t.Error("wrong revocation request")
					}
					n := revokes.Add(1)
					if mode == "unconfirmed" || (mode == "transient" && n == 1) {
						w.WriteHeader(http.StatusServiceUnavailable)
						fmt.Fprint(w, planRefresh)
					} else if mode == "redirect" {
						w.Header().Set("Location", "https://api.openai.com/v1/models")
						w.WriteHeader(http.StatusTemporaryRedirect)
					}
				case "/v1/responses":
					requests.Add(1)
					planReply(w)
				default:
					t.Error("unexpected credential request")
				}
			})
			loginPlan(t, c, server.URL)
			id := startPinnedPlan(t, c, server.URL)
			conversation := c.chatGPT(server.URL, "", testKey, "resume", id)
			stdin, err := conversation.StdinPipe()
			if err != nil {
				t.Fatal(err)
			}
			stderr, err := conversation.StderrPipe()
			if err != nil {
				t.Fatal(err)
			}
			if err := conversation.Start(); err != nil {
				t.Fatal(err)
			}
			defer conversation.Wait()
			defer stdin.Close()
			scan := bufio.NewScanner(stderr)
			for scan.Scan() && !strings.Contains(scan.Text(), "[session_id: ") {
			}
			if !strings.Contains(scan.Text(), id) {
				t.Fatalf("conversation did not open: %s (%v)", scan.Text(), scan.Err())
			}
			out, err := c.chatGPT(server.URL, "", testKey, "accounts", "logout", "openai").CombinedOutput()
			want := "remote revocation confirmed"
			if mode == "unconfirmed" || mode == "off-origin" || mode == "redirect" {
				want = "remote revocation was not confirmed"
			}
			if err != nil || !strings.Contains(string(out), want) || strings.Contains(string(out), planRefresh) {
				t.Fatalf("logout did not report redacted revocation result: %s (%v)", out, err)
			}
			counts := map[string]int32{"success": 1, "transient": 2, "unconfirmed": 3, "off-origin": 0, "redirect": 1}
			if revokes.Load() != counts[mode] {
				t.Fatalf("unexpected revocation attempts: %d", revokes.Load())
			}
			fmt.Fprintln(stdin, "after sign-out")
			stdin.Close()
			var diagnostics bytes.Buffer
			for scan.Scan() {
				fmt.Fprintln(&diagnostics, scan.Text())
			}
			if err := conversation.Wait(); err == nil || requests.Load() != 1 || !strings.Contains(diagnostics.String(), "accounts login openai") {
				t.Fatalf("open conversation sent a request after sign-out: %s (%v)", &diagnostics, err)
			}
			out, err = c.chatGPT(server.URL, "signed-out-returning", "", "accounts", "login", "openai").CombinedOutput()
			if err != nil || !strings.Contains(string(out), "Using ChatGPT plan") {
				t.Fatalf("logout did not clear the ID hint and retain the registration: %s (%v)", out, err)
			}
		})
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

func TestChatGPTRefreshCannotUseAReducedPlanGrant(t *testing.T) {
	c := newCLI(t)
	var exchanges atomic.Int32
	server := planServer(t, "short-access", nil, func(w http.ResponseWriter, r *http.Request) {
		exchanges.Add(1)
		fmt.Fprintf(w, `{"access_token":%q,"refresh_token":%q,"token_type":"Bearer","expires_in":3600,"scope":""}`, rotatedAccess, rotatedRefresh)
	})
	loginPlan(t, c, server.URL)
	for range 2 {
		out, err := c.chatGPT(server.URL, "", testKey, "models", "list", "--provider", "chatgpt").CombinedOutput()
		if err == nil || !strings.Contains(string(out), "plan permission was not granted") || strings.Contains(string(out), rotatedAccess) || strings.Contains(string(out), rotatedRefresh) {
			t.Fatalf("reduced grant did not stop plan requests: %s (%v)", out, err)
		}
	}
	if exchanges.Load() != 1 {
		t.Fatal("refresh did not persist the reduced grant")
	}
}

func TestChatGPTToolProbeRefreshesTheActiveConnection(t *testing.T) {
	c := newCLI(t)
	var exchanges, requests atomic.Int32
	server := planServer(t, "short-access", func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		var body obj
		if r.URL.Path != "/v1/responses" || r.Header.Get("Authorization") != "Bearer "+rotatedAccess || json.NewDecoder(r.Body).Decode(&body) != nil || body["model"] != "scripted-coding" {
			t.Error("probe did not use the refreshed plan credential on the selected route")
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		complete(w, []obj{planTool(toolCall("probe_call", "probe", `{}`))}, nil)
	}, func(w http.ResponseWriter, r *http.Request) {
		exchanges.Add(1)
		if r.Form.Get("refresh_token") != planRefresh || r.Form.Get("client_id") != "oaiapp_scripted" {
			t.Error("probe refreshed a different ChatGPT registration")
		}
		fmt.Fprintf(w, `{"access_token":%q,"refresh_token":%q,"token_type":"Bearer","expires_in":3600}`, rotatedAccess, rotatedRefresh)
	})
	loginPlan(t, c, server.URL)
	out, err := c.chatGPT(server.URL, "", testKey, "models", "probe", "--provider", "chatgpt", "--model", "scripted-coding").CombinedOutput()
	if err != nil || !strings.Contains(string(out), "Tool calling verified") || exchanges.Load() != 1 || requests.Load() != 1 || strings.Contains(string(out), rotatedAccess) || strings.Contains(string(out), rotatedRefresh) {
		t.Fatalf("probe did not complete after one refresh and one inference without leaking credentials: %s (%v), refreshes=%d, requests=%d", out, err, exchanges.Load(), requests.Load())
	}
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
