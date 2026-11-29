//go:build darwin || linux

package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"os/signal"
	"regexp"
	"strings"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	provideradapter "thrasymedes/internal/infrastructure/provider"
	"thrasymedes/internal/infrastructure/resourceadapter"
	"thrasymedes/internal/presentation/tui"
	management "thrasymedes/internal/usecase/provider"
)

// This subprocess invokes the production TUI entrypoint. Only the outbound
// account/browser ports are replaced; no test switch exists in production.
func TestTUIAccountsProcess(t *testing.T) {
	if len(os.Args) < 3 || os.Args[1] != "-test.run=^TestTUIAccountsProcess$" || os.Args[2] != "--" {
		return
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	deps := applicationDependencies()
	r := resourceadapter.Dependencies()
	deps.Guidance, deps.Memory, deps.CheckTimeout = r.Sources, r.Memory, r.CheckTimeout
	var accounts management.Accounts = fakeTUIAccounts{server: os.Getenv("THRAS_TEST_ACCOUNTS"), drain: os.Getenv("THRAS_TEST_ACCOUNT_DRAIN") == "yes"}
	var transport http.RoundTripper = scriptedTransport(os.Getenv("THRAS_TEST_SERVER"))
	if target := os.Getenv("THRAS_TEST_ACCOUNT_SWAP"); target != "" {
		transport = chatGPTScript(os.Getenv("THRAS_TEST_SERVER"))
		accounts = swappingTUIAccounts{Accounts: provideradapter.Management(transport, scriptedBrowser, deps).Accounts, target: target}
	}
	os.Exit(tui.Run(ctx, os.Args[4:], os.Stdout, os.Stderr, transport, deps,
		tui.Options{Management: management.Management{Accounts: accounts}}))
}

// Force the external-identity-change race after the TUI's last precheck and
// immediately before the real credential-locked logout implementation.
type swappingTUIAccounts struct {
	management.Accounts
	target string
}

func (a swappingTUIAccounts) Logout(ctx context.Context, expected string) (management.ChatGPTLogout, error) {
	if err := a.Accounts.Select(a.target); err != nil {
		return management.ChatGPTLogout{}, err
	}
	return a.Accounts.Logout(ctx, expected)
}

type fakeTUIAccounts struct {
	server string
	drain  bool
}
type accountReply struct {
	Account string
	Error   string
	Logout  management.ChatGPTLogout
}

func (a fakeTUIAccounts) request(ctx context.Context, path string) (accountReply, error) {
	req, _ := http.NewRequestWithContext(ctx, http.MethodPost, a.server+path, nil)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return accountReply{}, err
	}
	defer res.Body.Close()
	var reply accountReply
	if err := json.NewDecoder(res.Body).Decode(&reply); err != nil {
		return reply, err
	}
	if reply.Error != "" {
		return reply, errors.New(reply.Error)
	}
	return reply, nil
}
func (a fakeTUIAccounts) Login(ctx context.Context, _ management.ChatGPTLoginOptions) (string, error) {
	// The browser is deterministic and never opens a real URL or an OS browser.
	browser := func(ctx context.Context, _ string) (accountReply, error) { return a.request(ctx, "/browser") }
	r, err := browser(ctx, "https://fake.invalid/authorize?secret=oauth-secret-sentinel")
	if err != nil && a.drain {
		// Model an adapter which must drain browser/callback resources even
		// after cancellation; only the test server can release this barrier.
		_, _ = a.request(context.Background(), "/drain")
	}
	return r.Account, err
}
func (a fakeTUIAccounts) Logout(ctx context.Context, _ string) (management.ChatGPTLogout, error) {
	r, err := a.request(ctx, "/logout")
	return r.Logout, err
}
func (a fakeTUIAccounts) Registrations() ([]string, string, error) {
	r, err := a.request(context.Background(), "/registrations")
	return []string{r.Account}, r.Account, err
}
func (a fakeTUIAccounts) Select(string) error    { return errors.New("unexpected account selection") }
func (a fakeTUIAccounts) ValidID(id string) bool { return id != "" }

func accountProcess(server string) func(*exec.Cmd) {
	return func(cmd *exec.Cmd) {
		cmd.Args[1] = "-test.run=^TestTUIAccountsProcess$"
		cmd.Env = append(cmd.Env, "THRAS_TEST_ACCOUNTS="+server)
	}
}
func accountJSON(w http.ResponseWriter, reply accountReply) { _ = json.NewEncoder(w).Encode(reply) }
func accountSession(t *testing.T, c cliFixture, p *terminal) (string, string) {
	t.Helper()
	screen := p.see("Session:")
	match := regexp.MustCompile(`Session: ([a-f0-9]{32})`).FindStringSubmatch(screen)
	if len(match) != 2 {
		t.Fatalf("missing session identity: %s", screen)
	}
	_, data := c.session(match[1])
	return match[1], data
}
func assertAccountJournalUnchanged(t *testing.T, c cliFixture, id, before string) {
	t.Helper()
	_, after := c.session(id)
	if after != before {
		t.Fatal("account command changed pinned route/journal or created a chat task")
	}
}
func assertNoAccountSecrets(t *testing.T, p *terminal) {
	t.Helper()
	p.mu.Lock()
	raw := p.raw.String()
	p.mu.Unlock()
	for _, secret := range []string{"oauth-secret-sentinel", "adapter-secret-sentinel", testKey} {
		if strings.Contains(raw, secret) {
			t.Fatalf("secret exposed in terminal: %s", secret)
		}
	}
}

func TestTUIAccountLogoutConsentCannotDisconnectIdentitySwappedAtOperation(t *testing.T) {
	c := newCLI(t)
	var remote atomic.Int32
	revoke := func(w http.ResponseWriter, r *http.Request) {
		remote.Add(1)
		switch r.URL.Path {
		case "/.well-known/openid-configuration":
			_, _ = w.Write([]byte(`{"revocation_endpoint":"https://auth.openai.com/api/accounts/oauth/revoke"}`))
		case "/api/accounts/oauth/revoke":
			w.WriteHeader(http.StatusOK)
		default:
			t.Errorf("unexpected model request: %s", r.URL.Path)
		}
	}
	first := planServer(t, "", revoke)
	loginPlan(t, c, first.URL)
	listed := expectExit(t, c.chatGPT(first.URL, "", "", "accounts", "list", "openai"), 0)
	firstID := strings.Fields(string(listed))[0]
	second := planServer(t, "different-subject", revoke)
	created := expectExit(t, c.chatGPT(second.URL, "", "", "accounts", "login", "openai", "--new"), 0)
	secondID := regexp.MustCompile(`[a-f0-9]{64}`).FindString(string(created))
	if secondID == "" || secondID == firstID {
		t.Fatal("fixture lacks two distinct identities")
	}
	p := startTUI(t, c, second.URL, accountProcess(second.URL), func(cmd *exec.Cmd) {
		cmd.Env = append(cmd.Env, "THRAS_TEST_ACCOUNT_SWAP="+secondID)
	})
	id, before := accountSession(t, c, p)
	p.keys("/logout\r")
	p.seeFlow(firstID)
	p.keys("y")
	p.see("Logout refused: active account changed")
	p.keys("\x04")
	p.restored(0)
	listed = expectExit(t, c.chatGPT(second.URL, "", "", "accounts", "list", "openai"), 0)
	if !strings.Contains(string(listed), secondID+" (active)") || remote.Load() != 0 {
		t.Fatalf("stale consent disconnected a different identity: remote=%d accounts=%s", remote.Load(), listed)
	}
	assertAccountJournalUnchanged(t, c, id, before)
}

func TestTUIAccountProductionCompositionUsesExistingOfflineBrowserFlow(t *testing.T) {
	c := newCLI(t)
	// Existing OAuth fixture: allowlisted HTTP destinations are redirected to
	// this local server, and scriptedBrowser supplies the verified callback.
	// HOME/config/state are disposable; no OS browser or real account is used.
	server := planServer(t, "", nil)
	p := startTUI(t, c, server.URL, func(cmd *exec.Cmd) {
		cmd.Args[1] = "-test.run=^TestChatGPTCLIProcess$"
		cmd.Env = append(cmd.Env, "THRAS_SCRIPTED_CONSENT=")
	})
	id, before := accountSession(t, c, p)
	p.keys("/login\r")
	p.see("ChatGPT sign-in succeeded")
	p.see("ChatGPT account ID:")
	p.keys("\x04")
	p.restored(0)
	assertAccountJournalUnchanged(t, c, id, before)
	assertNoAccountSecrets(t, p)
	p.mu.Lock()
	raw := p.raw.String()
	p.mu.Unlock()
	if strings.Contains(raw, planAccess) || strings.Contains(raw, planRefresh) {
		t.Fatal("OAuth fixture tokens exposed in terminal")
	}
}

func TestTUIAccountLogoutIdentifiesConfirmsAndSeparatesLocalFromRemote(t *testing.T) {
	c := newCLI(t)
	var logout, inference atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/registrations":
			accountJSON(w, accountReply{Account: "chatgpt-explicit-identity"})
		case "/logout":
			logout.Add(1)
			accountJSON(w, accountReply{Logout: management.ChatGPTLogout{HadConnection: true}})
		default:
			inference.Add(1)
			t.Errorf("unexpected request: %s", r.URL.Path)
		}
	}))
	t.Cleanup(server.Close)
	p := startTUI(t, c, server.URL, accountProcess(server.URL))
	id, before := accountSession(t, c, p)
	p.keys("/logout\r")
	p.see("Disconnect active ChatGPT account?")
	p.see("chatgpt-explicit-identity")
	p.keys("\r") // Enter is not consent.
	p.keys("n")
	p.see("Logout cancelled; no account change")
	if logout.Load() != 0 {
		t.Fatal("cancellation or Enter disconnected account")
	}
	p.keys("\x1b")
	p.see("Route: openai")
	p.keys("/logout\r")
	p.see("Disconnect active ChatGPT account?")
	p.keys("y")
	p.see("ChatGPT disconnected locally")
	p.seeFlow("Remote revocation not confirmed")
	p.keys("\x1b")
	p.see("Route: openai")
	p.keys("\x04")
	p.restored(0)
	assertAccountJournalUnchanged(t, c, id, before)
	if logout.Load() != 1 || inference.Load() != 0 {
		t.Fatalf("logout=%d inference=%d", logout.Load(), inference.Load())
	}
	assertNoAccountSecrets(t, p)
}

func TestTUIAccountLogoutOutcomesAndIdentityRevalidation(t *testing.T) {
	for _, scenario := range []struct {
		name, initial, changed, adapterError, want string
		revoked                                    bool
		wantCalls                                  int32
	}{
		{name: "confirmed", initial: "reviewed-account", changed: "reviewed-account", revoked: true, want: "Remote revocation confirmed", wantCalls: 1},
		{name: "local-error", initial: "reviewed-account", changed: "reviewed-account", adapterError: "adapter-secret-sentinel", want: "local disconnection not confirmed", wantCalls: 1},
		{name: "identity-changed", initial: "reviewed-account", changed: "different-account", want: "Logout refused: active account changed"},
		{name: "already-disconnected", want: "No active ChatGPT connection"},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			c := newCLI(t)
			var registrations, logout atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case "/registrations":
					account := scenario.initial
					if registrations.Add(1) > 1 {
						account = scenario.changed
					}
					accountJSON(w, accountReply{Account: account})
				case "/logout":
					logout.Add(1)
					accountJSON(w, accountReply{Error: scenario.adapterError, Logout: management.ChatGPTLogout{HadConnection: scenario.adapterError == "", RevocationConfirmed: scenario.revoked}})
				default:
					t.Errorf("unexpected request: %s", r.URL.Path)
				}
			}))
			t.Cleanup(server.Close)
			p := startTUI(t, c, server.URL, accountProcess(server.URL))
			id, before := accountSession(t, c, p)
			p.keys("/logout\r")
			if scenario.initial != "" {
				p.see("Disconnect active ChatGPT account?")
				p.see("reviewed-account")
				p.keys("y")
			}
			p.seeFlow(scenario.want)
			p.keys("\x04")
			p.restored(0)
			if logout.Load() != scenario.wantCalls {
				t.Fatalf("logout effects: %d, want %d", logout.Load(), scenario.wantCalls)
			}
			assertAccountJournalUnchanged(t, c, id, before)
			assertNoAccountSecrets(t, p)
		})
	}
}

func TestTUIAccountLogoutEscapeDoesNotDisconnect(t *testing.T) {
	c := newCLI(t)
	var logout atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/registrations" {
			logout.Add(1)
		}
		accountJSON(w, accountReply{Account: "escape-keeps-this-account"})
	}))
	t.Cleanup(server.Close)
	p := startTUI(t, c, server.URL, accountProcess(server.URL))
	id, before := accountSession(t, c, p)
	p.keys("/logout\r")
	p.see("escape-keeps-this-account")
	p.keys("\x1b")
	p.see("Route: openai")
	p.keys("\x04")
	p.restored(0)
	if logout.Load() != 0 {
		t.Fatal("Esc changed account")
	}
	assertAccountJournalUnchanged(t, c, id, before)
}

func TestTUIAccountLoginErrorsNeverExposeAdapterSecrets(t *testing.T) {
	for _, account := range []string{"", "registration-saved-before-error"} {
		t.Run(account, func(t *testing.T) {
			c := newCLI(t)
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != "/browser" {
					t.Errorf("unexpected request: %s", r.URL.Path)
				}
				accountJSON(w, accountReply{Account: account, Error: "adapter-secret-sentinel https://fake.invalid/?secret=oauth-secret-sentinel\x1b]52;c;leak\a"})
			}))
			t.Cleanup(server.Close)
			p := startTUI(t, c, server.URL, accountProcess(server.URL))
			p.keys("/login\r")
			p.see("ChatGPT sign-in failed")
			if account != "" {
				p.see(account)
			}
			p.keys("\x04")
			p.restored(0)
			assertNoAccountSecrets(t, p)
		})
	}
}

func TestTUIAccountLoginCancellationStaysResponsiveAndJoinsOnExit(t *testing.T) {
	for _, key := range []string{"escape", "ctrl-d", "sigterm"} {
		t.Run(key, func(t *testing.T) {
			c := newCLI(t)
			started, cancelled := make(chan struct{}), make(chan struct{})
			var browser atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != "/browser" {
					t.Errorf("unexpected request: %s", r.URL.Path)
					return
				}
				browser.Add(1)
				close(started)
				<-r.Context().Done()
				close(cancelled)
			}))
			t.Cleanup(server.Close)
			p := startTUI(t, c, server.URL, accountProcess(server.URL))
			p.keys("/login\r")
			p.see("Waiting for ChatGPT browser sign-in")
			select {
			case <-started:
			case <-time.After(5 * time.Second):
				t.Fatal("browser never started")
			}
			switch key {
			case "escape":
				p.keys("\x1b")
				p.see("ChatGPT sign-in cancelled")
				p.keys("\x1b")
				p.see("Session:")
				p.keys("/help\r")
				p.see("Local commands")
				p.keys("\x04")
			case "ctrl-d":
				p.keys("\x04")
			case "sigterm":
				if err := p.cmd.Process.Signal(syscall.SIGTERM); err != nil {
					t.Fatal(err)
				}
			}
			p.restored(0)
			select {
			case <-cancelled:
			case <-time.After(5 * time.Second):
				t.Fatal("browser cancellation did not drain")
			}
			if browser.Load() != 1 {
				t.Fatalf("browser operations=%d", browser.Load())
			}
			assertNoAccountSecrets(t, p)
		})
	}
}

func TestTUIAccountCancellationPendingBlocksTurnsSwitchingAndExitUntilJoined(t *testing.T) {
	c := newCLI(t)
	draining, release := make(chan struct{}), make(chan struct{})
	var browser, unexpected atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/browser":
			browser.Add(1)
			<-r.Context().Done()
		case "/drain":
			close(draining)
			select {
			case <-release:
				accountJSON(w, accountReply{})
			case <-r.Context().Done():
			}
		default:
			unexpected.Add(1)
			accountJSON(w, accountReply{})
		}
	}))
	t.Cleanup(server.Close)
	p := startTUI(t, c, server.URL, accountProcess(server.URL), func(cmd *exec.Cmd) {
		cmd.Env = append(cmd.Env, "THRAS_TEST_ACCOUNT_DRAIN=yes")
	})
	id, before := accountSession(t, c, p)
	p.keys("/login\r")
	p.see("Waiting for ChatGPT browser sign-in")
	p.keys("\x1b")
	select {
	case <-draining:
	case <-time.After(5 * time.Second):
		t.Fatal("adapter not draining")
	}
	p.see("account cancellation pending")
	p.keys("not a model prompt\r")
	p.see("Account operation still active; draft was not submitted")
	p.keys("/sessions\r")
	p.see("/sessions is available only while idle")
	p.keys("/login\r")
	p.see("/login is available only while idle")
	p.keys("/logout\r")
	p.see("/logout is available only while idle")
	p.keys("\x04")
	p.see("account cancellation pending · joining before exit")
	select {
	case <-p.processDone:
		t.Fatal("exited before account adapter joined")
	default:
	}
	close(release)
	p.restored(0)
	if browser.Load() != 1 || unexpected.Load() != 0 {
		t.Fatalf("browser=%d unexpected effects=%d", browser.Load(), unexpected.Load())
	}
	assertAccountJournalUnchanged(t, c, id, before)
}

func TestTUIAccountCommandsRefuseDuringActiveTurn(t *testing.T) {
	c := newCLI(t)
	var accountOps, inference atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/responses" {
			accountOps.Add(1)
			accountJSON(w, accountReply{Account: "must-not-be-used"})
			return
		}
		readRequest(t, r)
		inference.Add(1)
		sse(w, "response.output_text.delta", obj{"delta": "active account-refusal sentinel"})
		<-r.Context().Done()
	}))
	t.Cleanup(server.Close)
	p := startTUI(t, c, server.URL, accountProcess(server.URL))
	p.keys("start active turn\r")
	p.see("active account-refusal sentinel")
	p.keys("/login\r")
	p.see("/login is available only while idle")
	p.keys("/logout\r")
	p.see("/logout is available only while idle")
	p.keys("\x13")
	p.see("task.finished: stopped")
	p.keys("\x04")
	p.restored(0)
	if accountOps.Load() != 0 || inference.Load() != 1 {
		t.Fatalf("account ops=%d inference=%d", accountOps.Load(), inference.Load())
	}
	assertNoAccountSecrets(t, p)
}

func TestTUIAccountLoginBrowserWaitingAndSuccessNeverSubmitsChat(t *testing.T) {
	c := newCLI(t)
	release := make(chan struct{})
	var browser, inference atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/browser":
			browser.Add(1)
			select {
			case <-release:
				accountJSON(w, accountReply{Account: "chatgpt-offline-account"})
			case <-r.Context().Done():
			}
		default:
			inference.Add(1)
			t.Errorf("unexpected request: %s", r.URL.Path)
		}
	}))
	t.Cleanup(server.Close)
	p := startTUI(t, c, server.URL, accountProcess(server.URL))
	id, before := accountSession(t, c, p)
	p.keys("/login\r")
	p.see("Waiting for ChatGPT browser sign-in")
	close(release)
	p.see("ChatGPT sign-in succeeded")
	p.see("chatgpt-offline-account")
	p.keys("\x1b")
	p.see("Session:")
	p.keys("\x04")
	p.restored(0)
	assertAccountJournalUnchanged(t, c, id, before)
	if browser.Load() != 1 || inference.Load() != 0 {
		t.Fatalf("browser=%d inference=%d", browser.Load(), inference.Load())
	}
	assertNoAccountSecrets(t, p)
}
