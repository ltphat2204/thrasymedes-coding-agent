package main

import (
	"bytes"
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"math/big"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestChatGPTCLIProcess(t *testing.T) {
	if len(os.Args) < 3 || os.Args[1] != "-test.run=^TestChatGPTCLIProcess$" || os.Args[2] != "--" {
		return
	}
	os.Exit(entrypointWithBrowser(os.Args[3:], os.Stdout, os.Stderr, chatGPTScript(os.Getenv("THRAS_TEST_SERVER")), scriptedBrowser))
}

func (c cliFixture) chatGPT(server, mode, key string, args ...string) *exec.Cmd {
	cmd := c.cmd(server, args...)
	cmd.Args[1] = "-test.run=^TestChatGPTCLIProcess$"
	cmd.Env = append(cmd.Env, "THRAS_SCRIPTED_CONSENT="+mode, "OPENAI_API_KEY="+key, "XDG_CONFIG_HOME="+filepath.Join(c.home, "config"))
	return cmd
}

func scriptedBrowser(ctx context.Context, address string) error {
	auth, err := url.Parse(address)
	mode := os.Getenv("THRAS_SCRIPTED_CONSENT")
	if mode == "reconsent" || mode == "returning" {
		if err != nil || auth.Scheme != "http" || auth.Hostname() != "127.0.0.1" || !strings.HasPrefix(auth.Path, "/auth/start/") || auth.RawQuery != "" {
			return fmt.Errorf("ID hint is not protected from the browser launcher")
		}
		client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
		req, _ := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
		res, err := client.Do(req)
		if err != nil {
			return err
		}
		res.Body.Close()
		if res.StatusCode != http.StatusFound || res.Header.Get("Referrer-Policy") != "no-referrer" {
			return fmt.Errorf("wrong browser launch redirect")
		}
		auth, err = url.Parse(res.Header.Get("Location"))
		if err != nil {
			return err
		}
	}
	if err != nil || auth.Scheme != "https" || auth.Host != "auth.openai.com" || auth.Path != "/api/accounts/authorize" {
		return fmt.Errorf("wrong authorization destination")
	}
	q := auth.Query()
	callback, err := url.Parse(q.Get("redirect_uri"))
	if err != nil || callback.Scheme != "http" || callback.Hostname() != "127.0.0.1" || callback.Path != "/auth/callback" {
		return fmt.Errorf("wrong callback destination")
	}
	if !strings.HasPrefix(q.Get("ext_agent_host_id"), "urn:uuid:") || q.Get("response_type") != "code" || q.Get("code_challenge_method") != "S256" || q.Get("resource") != "https://api.openai.com/v1" || q.Get("scope") != planPermission || q.Get("nonce") == "" {
		return fmt.Errorf("wrong authorization parameters")
	}
	if mode == "reconsent" || mode == "returning" || mode == "signed-out-returning" {
		if q.Get("client_id") != "oaiapp_scripted" || (q.Get("prompt") == "consent") != (mode == "reconsent") || q.Has("agent_name_hint") || q.Has("id_token_hint") != (mode != "signed-out-returning") {
			return fmt.Errorf("wrong returning authorization parameters")
		}
	} else if q.Get("client_id") != "dynamic_agent_client" || q.Get("agent_name_hint") != "Thrasymedes" || q.Has("prompt") {
		return fmt.Errorf("wrong initial registration parameters")
	}
	state := q.Get("state")
	if mode == "bad-state" {
		state = "wrong-state"
	}
	// The opaque fixture code carries public request parameters so the token
	// server can independently verify PKCE and bind the nonce and callback.
	q.Del("id_token_hint")
	code := base64.RawURLEncoding.EncodeToString([]byte(q.Encode()))
	result := url.Values{"state": {state}, "code": {code}, "scope": {"chatgpt.tokens.use.direct"}}
	if mode != "reconsent" && mode != "returning" && mode != "signed-out-returning" {
		result.Set("client_id", "oaiapp_scripted")
	}
	callback.RawQuery = result.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, callback.String(), nil)
	if err != nil {
		return err
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	return res.Body.Close()
}

type chatGPTScript string

func (s chatGPTScript) RoundTrip(req *http.Request) (*http.Response, error) {
	host, path := req.URL.Host, req.URL.Path
	if s == "" || req.URL.Scheme != "https" || !(host == "auth.openai.com" && (path == "/api/accounts/oauth/token" || path == "/.well-known/jwks.json" || path == "/.well-known/openid-configuration" || path == "/api/accounts/oauth/revoke") || host == "api.openai.com" && (path == "/v1/models" || path == "/v1/responses")) {
		return nil, fmt.Errorf("unexpected scripted OpenAI destination")
	}
	local, err := http.NewRequestWithContext(req.Context(), req.Method, string(s)+req.URL.RequestURI(), req.Body)
	if err != nil {
		return nil, err
	}
	local.Header = req.Header.Clone()
	return http.DefaultTransport.RoundTrip(local)
}

const planAccess = "scripted-plan-access-private"
const planRefresh = "scripted-plan-refresh-private"
const planPermission = "openid profile email offline_access resource.invoke chatgpt.tokens.use.direct"

func planServer(t *testing.T, mode string, inference http.HandlerFunc, refresh ...http.HandlerFunc) *httptest.Server {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/accounts/oauth/token":
			if err := r.ParseForm(); err != nil {
				t.Error(err)
			}
			if r.Form.Get("grant_type") == "refresh_token" && len(refresh) > 0 {
				refresh[0](w, r)
				return
			}
			code, err := base64.RawURLEncoding.DecodeString(r.Form.Get("code"))
			auth, queryErr := url.ParseQuery(string(code))
			challenge := sha256.Sum256([]byte(r.Form.Get("code_verifier")))
			if err != nil || queryErr != nil || r.Method != "POST" || !strings.HasPrefix(r.Header.Get("Content-Type"), "application/x-www-form-urlencoded") || r.Form.Get("grant_type") != "authorization_code" || r.Form.Get("client_id") != "oaiapp_scripted" || auth.Get("redirect_uri") != r.Form.Get("redirect_uri") || r.Form.Get("resource") != "https://api.openai.com/v1" || base64.RawURLEncoding.EncodeToString(challenge[:]) != auth.Get("code_challenge") || r.Form.Has("client_secret") || r.Header.Get("Authorization") != "" {
				t.Error("invalid public-client code exchange")
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			claims := obj{"iss": "https://auth.openai.com", "aud": "oaiapp_scripted", "sub": "scripted-subject", "nonce": auth.Get("nonce"), "exp": time.Now().Add(time.Hour).Unix(), "iat": time.Now().Unix()}
			scopes := planPermission
			access, refresh := planAccess, planRefresh
			switch mode {
			case "missing-scope":
				scopes = "openid profile email offline_access resource.invoke"
			case "wrong-issuer":
				claims["iss"] = "https://example.invalid"
			case "wrong-audience":
				claims["aud"] = "oaiapp_other"
			case "different-subject", "near-expiry-other":
				claims["sub"] = "scripted-other-subject"
				access, refresh = "other-"+planAccess, "other-"+planRefresh
			case "bad-nonce":
				claims["nonce"] = "invalid-nonce"
			case "expired":
				claims["exp"] = time.Now().Add(-time.Hour).Unix()
			}
			b, _ := json.Marshal(claims)
			unsigned := base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"RS256","kid":"scripted-key"}`)) + "." + base64.RawURLEncoding.EncodeToString(b)
			hash := sha256.Sum256([]byte(unsigned))
			signature, err := rsa.SignPKCS1v15(rand.Reader, key, crypto.SHA256, hash[:])
			if err != nil {
				t.Error(err)
			}
			if mode == "bad-signature" {
				signature[0] ^= 1
			}
			tokens := obj{"access_token": access, "refresh_token": refresh, "token_type": "Bearer", "expires_in": 3600, "scope": scopes, "id_token": unsigned + "." + base64.RawURLEncoding.EncodeToString(signature)}
			switch mode {
			case "short-access", "near-expiry-other":
				tokens["expires_in"] = 1
			case "expiring-session":
				tokens["expires_in"] = 3
				tokens["earliest_refresh_at"] = time.Now().Add(3 * time.Second).Unix()
			}
			_ = json.NewEncoder(w).Encode(tokens)
		case "/.well-known/jwks.json":
			if r.Method != "GET" || r.Header.Get("Authorization") != "" {
				t.Error("unexpected JWKS request")
			}
			_ = json.NewEncoder(w).Encode(obj{"keys": []obj{{"kty": "RSA", "alg": "RS256", "use": "sig", "kid": "scripted-key", "n": base64.RawURLEncoding.EncodeToString(key.N.Bytes()), "e": base64.RawURLEncoding.EncodeToString(big.NewInt(int64(key.E)).Bytes())}}})
		default:
			if inference == nil {
				t.Error("login unexpectedly called a model endpoint")
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			inference(w, r)
		}
	}))
	t.Cleanup(server.Close)
	return server
}

func TestChatGPTLoginStoresVerifiedConnectionPrivately(t *testing.T) {
	c := newCLI(t)
	server := planServer(t, "", nil)
	out, err := c.chatGPT(server.URL, "", "", "accounts", "login", "openai").CombinedOutput()
	if err != nil || !strings.Contains(string(out), "Using ChatGPT plan") || strings.Contains(string(out), planAccess) || strings.Contains(string(out), planRefresh) {
		t.Fatalf("expected redacted login success: %s (%v)", out, err)
	}
	var protected bool
	_ = filepath.WalkDir(c.home, func(path string, entry os.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		b, err := os.ReadFile(path)
		if err == nil && strings.Contains(string(b), planAccess) && strings.Contains(string(b), planRefresh) {
			info, err := entry.Info()
			if err != nil || info.Mode().Perm() != 0600 || !strings.Contains(string(b), "scripted-subject") || !strings.Contains(string(b), "oaiapp_scripted") {
				t.Error("credential record is not protected or not bound to the verified registration")
			}
			protected = true
		}
		return err
	})
	if !protected {
		t.Fatal("no private credential record was saved")
	}
}

func TestChatGPTModelListIsFreshAndDoesNotInfer(t *testing.T) {
	c := newCLI(t)
	var catalogs atomic.Int32
	server := planServer(t, "", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/models" || r.Method != "GET" || r.Header.Get("Authorization") != "Bearer "+planAccess || r.Header.Get("OpenAI-Organization") != "" || r.Header.Get("OpenAI-Project") != "" {
			t.Error("model listing used an unexpected route or credential")
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		switch catalogs.Add(1) {
		case 1:
			fmt.Fprint(w, `{"models":[{"visibility":"list","slug":"scripted-one","display_name":"First Model"},{"visibility":"hidden","slug":"hidden-model"},{"slug":"unlisted-model"}]}`)
		case 2:
			fmt.Fprint(w, `{"models":[{"visibility":"list","slug":"scripted-two","display_name":"Second Model"}]}`)
		default:
			w.WriteHeader(http.StatusBadGateway)
			fmt.Fprint(w, planAccess)
		}
	})
	if out, err := c.chatGPT(server.URL, "", "", "accounts", "login", "openai").CombinedOutput(); err != nil {
		t.Fatalf("login fixture failed: %s (%v)", out, err)
	}
	for i, want := range []string{"scripted-one\tFirst Model\n", "scripted-two\tSecond Model\n"} {
		out, err := c.chatGPT(server.URL, "", testKey, "models", "list", "--provider", "chatgpt").Output()
		if err != nil || string(out) != want {
			t.Fatalf("catalog %d: got %q (%v), want %q", i+1, out, err, want)
		}
	}
	cmd := c.chatGPT(server.URL, "", testKey, "models", "list", "--provider", "chatgpt")
	out, err := cmd.CombinedOutput()
	if err == nil || !strings.Contains(string(out), "catalog") || strings.Contains(string(out), "scripted-two") || strings.Contains(string(out), planAccess) || catalogs.Load() != 3 {
		t.Fatalf("listing failure not explicit or used fallback: %s (%v)", out, err)
	}
}

func TestChatGPTRunUsesSelectedModelWithoutAnAPIKey(t *testing.T) {
	c := newCLI(t)
	server := planServer(t, "", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/responses" || r.Method != "POST" || r.Header.Get("Authorization") != "Bearer "+planAccess || r.Header.Get("Content-Type") != "application/json" || r.Header.Get("OpenAI-Organization") != "" || r.Header.Get("OpenAI-Project") != "" || r.Header.Get("OpenAI-Beta") != "" {
			t.Error("inference did not use the documented request destination or headers")
		}
		var body obj
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Error(err)
		}
		if body["model"] != "scripted-chosen" || body["store"] != false || body["stream"] != true || body["instructions"] == nil {
			t.Errorf("wrong preview contract: %v", body)
		}
		input, ok := body["input"].([]any)
		if !ok || len(input) != 1 || input[0].(obj)["role"] != "user" || input[0].(obj)["content"] != "A question [REDACTED] [REDACTED]" {
			t.Error("plan input must be a local history array with no credential")
		}
		for _, field := range strings.Fields("background conversation max_output_tokens max_tool_calls metadata moderation multi_agent prompt prompt_cache_retention safety_identifier temperature top_logprobs top_p truncation user previous_response_id") {
			if _, present := body[field]; present {
				t.Errorf("unsupported preview field: %s", field)
			}
		}
		tools, ok := body["tools"].([]any)
		if !ok || len(tools) != 1 || tools[0].(obj)["type"] != "namespace" || tools[0].(obj)["name"] != "thras" {
			t.Error("broker tools must be namespaced on the plan route")
		}
		w.Header().Set("X-Request-ID", planAccess)
		sse(w, "response.output_text.delta", obj{"delta": "Plan reply " + planAccess[:10]})
		sse(w, "response.output_text.delta", obj{"delta": planAccess[10:] + " " + planRefresh[:10]})
		sse(w, "response.output_text.delta", obj{"delta": planRefresh[10:]})
		complete(w, []obj{{"type": "message", "role": "assistant", "content": []obj{{"type": "output_text", "text": "Plan reply " + planAccess + " " + planRefresh}}}}, nil)
	})
	if out, err := c.chatGPT(server.URL, "", "", "accounts", "login", "openai").CombinedOutput(); err != nil {
		t.Fatalf("login fixture failed: %s (%v)", out, err)
	}
	cmd := c.chatGPT(server.URL, "", "", "run", "--provider", "chatgpt", "--model", "scripted-chosen", "--output", "jsonl", "A question "+planAccess+" "+planRefresh)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil || !strings.Contains(string(out), "Plan reply") || !strings.Contains(stderr.String(), "Using ChatGPT plan") || !strings.Contains(stderr.String(), "https://chatgpt.com/settings/usage") {
		t.Fatalf("plan stream did not finish or show billing path: %s %s (%v)", out, stderr.String(), err)
	}
	events := records(t, string(out))
	_, persisted := c.session(events[0]["session_id"].(string))
	stored := records(t, persisted)[0]["data"].(obj)
	if stored["provider"] != "chatgpt" || stored["endpoint"] != "https://api.openai.com/v1" || stored["model"] != "scripted-chosen" || stored["account"] == nil || stored["account"] == "" {
		t.Fatal("session did not pin the selected account, endpoint and model")
	}
	for _, surface := range []string{string(out), stderr.String(), persisted} {
		if strings.Contains(surface, planAccess) || strings.Contains(surface, planRefresh) || strings.Contains(surface, "scripted-subject") {
			t.Fatal("private information escaped into CLI output or session data")
		}
	}
}

func TestChatGPTPreviewFailureNeverFallsBackToAmbientAPIKey(t *testing.T) {
	c := newCLI(t)
	var calls atomic.Int32
	server := planServer(t, "", func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if r.URL.Path != "/v1/responses" || r.Header.Get("Authorization") != "Bearer "+planAccess {
			t.Error("failed plan request switched route or credential")
		}
		w.Header().Set("X-Request-ID", "req_scripted_preview_failure")
		w.WriteHeader(http.StatusServiceUnavailable)
		_ = json.NewEncoder(w).Encode(obj{"detail": "sensitive provider detail " + planAccess})
	})
	if out, err := c.chatGPT(server.URL, "", "", "accounts", "login", "openai").CombinedOutput(); err != nil {
		t.Fatalf("login fixture failed: %s (%v)", out, err)
	}
	cmd := c.chatGPT(server.URL, "", testKey, "run", "--provider", "chatgpt", "--model", "scripted-chosen", "--output", "jsonl", "question")
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err == nil || calls.Load() != 1 || !strings.Contains(stderr.String(), "preview") || !strings.Contains(stderr.String(), "HTTP 503") || !strings.Contains(string(out), "req_scripted_preview_failure") || strings.Contains(string(out)+stderr.String(), planAccess) || strings.Contains(string(out)+stderr.String(), "sensitive provider detail") {
		t.Fatalf("preview failure did not stop on the plan route or lost safe diagnostics: %s %s (%v)", out, stderr.String(), err)
	}
}

func TestChatGPTRejectsUnverifiedIdentity(t *testing.T) {
	for _, mode := range []string{"bad-signature", "wrong-issuer", "wrong-audience", "bad-nonce", "expired"} {
		t.Run(mode, func(t *testing.T) {
			c := newCLI(t)
			server := planServer(t, mode, nil)
			out, err := c.chatGPT(server.URL, "", "", "accounts", "login", "openai").CombinedOutput()
			if err == nil || !strings.Contains(string(out), "could not verify") || strings.Contains(string(out), planAccess) || strings.Contains(string(out), planRefresh) {
				t.Fatalf("unverified identity selected: %s (%v)", out, err)
			}
			out, err = c.chatGPT(server.URL, "", "", "models", "list", "--provider", "chatgpt").CombinedOutput()
			if err == nil || !strings.Contains(string(out), "no active ChatGPT connection") {
				t.Fatalf("unverified sign-in did not leave the connection empty: %s (%v)", out, err)
			}
		})
	}
}

func TestChatGPTMissingPlanPermissionRequiresExplicitConsentForSameAccount(t *testing.T) {
	c := newCLI(t)
	disabled := planServer(t, "missing-scope", nil)
	out, err := c.chatGPT(disabled.URL, "", "", "accounts", "login", "openai").CombinedOutput()
	if err == nil || !strings.Contains(string(out), "identity verified but ChatGPT plan permission was not granted") {
		t.Fatalf("identity and plan consent were not distinguished: %s (%v)", out, err)
	}
	for _, args := range [][]string{{"models", "list", "--provider", "chatgpt"}, {"run", "--provider", "chatgpt", "--model", "scripted-model", "question"}} {
		out, err = c.chatGPT(disabled.URL, "", testKey, args...).CombinedOutput()
		if err == nil || !strings.Contains(string(out), "plan permission was not granted") {
			t.Fatalf("plan-disabled connection could be used or was not locally saved: %s (%v)", out, err)
		}
	}
	different := planServer(t, "different-subject", nil)
	out, err = c.chatGPT(different.URL, "reconsent", "", "accounts", "login", "openai").CombinedOutput()
	if err == nil || !strings.Contains(string(out), "different ChatGPT identity") {
		t.Fatalf("re-consent must not replace the original identity: %s (%v)", out, err)
	}
	enabled := planServer(t, "", nil)
	out, err = c.chatGPT(enabled.URL, "reconsent", "", "accounts", "login", "openai").CombinedOutput()
	if err != nil || !strings.Contains(string(out), "Using ChatGPT plan") || strings.Contains(string(out), planAccess) || strings.Contains(string(out), planRefresh) {
		t.Fatalf("explicit consent failed: %s (%v)", out, err)
	}
	out, err = c.chatGPT(enabled.URL, "reconsent", "", "accounts", "login", "openai").CombinedOutput()
	if err == nil || !strings.Contains(string(out), "sign out before replacing") {
		t.Fatalf("active account should not be replaced: %s (%v)", out, err)
	}
}

func TestChatGPTLoginRefusesCredentialStorageInsideWorkspace(t *testing.T) {
	for _, alias := range []bool{false, true} {
		c := newCLI(t)
		inside := c.workspace
		if alias {
			inside = filepath.Join(c.home, "workspace-alias")
			if err := os.Symlink(c.workspace, inside); err != nil {
				t.Fatal(err)
			}
		}
		cmd := c.chatGPT("", "bad-state", "", "accounts", "login", "openai")
		cmd.Env = append(cmd.Env, "XDG_CONFIG_HOME="+filepath.Join(inside, "config"))
		out, err := cmd.CombinedOutput()
		if err == nil || !strings.Contains(string(out), "outside the workspace") {
			t.Fatalf("workspace storage not refused: %s (%v)", out, err)
		}
		if _, err := os.Stat(filepath.Join(c.workspace, "config")); !os.IsNotExist(err) {
			t.Fatal("sign-in created provider state inside the workspace")
		}
	}
}

func TestChatGPTLoginRejectsInvalidCallbackState(t *testing.T) {
	c := newCLI(t)
	out, err := c.chatGPT("", "bad-state", "", "accounts", "login", "openai").CombinedOutput()
	if err == nil || !strings.Contains(string(out), "callback state") || strings.Contains(string(out), "scripted-code") {
		t.Fatalf("expected a redacted state rejection, got %s (%v)", out, err)
	}
}
