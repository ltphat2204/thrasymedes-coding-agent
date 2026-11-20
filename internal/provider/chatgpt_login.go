package provider

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
)

const (
	chatGPTIssuer   = "https://auth.openai.com"
	ChatGPTEndpoint = "https://api.openai.com/v1"
	dynamicClient   = "dynamic_agent_client"
	planScope       = "chatgpt.tokens.use.direct"
)

type Browser func(context.Context, string) error

const ChatGPTUsageURL = "https://chatgpt.com/settings/usage"

var (
	errChatGPTLoginRequired = errors.New("no active ChatGPT connection; run thras accounts login openai")
	errChatGPTIdentity      = errors.New("could not verify the ChatGPT sign-in identity")
	errChatGPTPermission    = errors.New("ChatGPT identity verified but ChatGPT plan permission was not granted; run thras accounts login openai to grant it, or manage usage at " + ChatGPTUsageURL)
)

type ChatGPTLoginOptions struct {
	NewRegistration bool
	AccountID       string
}

func LoginChatGPT(ctx context.Context, transport http.RoundTripper, browser Browser, options ChatGPTLoginOptions) (string, error) {
	workspace, err := os.Getwd()
	if err != nil {
		return "", errChatGPTStore
	}
	dir, err := chatGPTDir(true, workspace)
	if err != nil {
		return "", err
	}
	unlock, err := lockChatGPT(dir)
	if err != nil {
		return "", err
	}
	defer unlock()
	existing, err := readChatGPTConnection(dir)
	if err != nil && !os.IsNotExist(err) {
		return "", err
	}
	selected, err := selectChatGPTRegistration(dir, existing, options)
	if err != nil {
		return "", err
	}
	hostID, err := chatGPTHostID(dir)
	if err != nil {
		return "", err
	}
	var signIn chatGPTSignIn
	if selected != nil {
		signIn = chatGPTSignIn{clientID: selected.ClientID, idTokenHint: selected.IDToken,
			consent: !selected.SignedOut && !selected.HasPlanPermission()}
	}
	grant, err := authorizeChatGPT(ctx, browser, hostID, signIn)
	if err != nil {
		return "", err
	}
	conn, err := exchangeChatGPTGrant(ctx, chatGPTHTTPClient(transport), grant, hostID)
	if err != nil {
		return "", err
	}
	account := conn.AccountID()
	if selected != nil && account != selected.AccountID() {
		return "", errors.New("authorization returned a different ChatGPT identity; original connection unchanged")
	}
	if options.NewRegistration {
		if err := archiveChatGPTRegistration(dir, conn); err != nil {
			return "", err
		}
	} else {
		if existing != nil && account != existing.AccountID() {
			if err := archiveChatGPTRegistration(dir, existing); err != nil {
				return "", err
			}
		}
		if err := saveChatGPTConnection(dir, conn); err != nil {
			return "", err
		}
	}
	if !conn.HasPlanPermission() {
		return account, errChatGPTPermission
	}
	return account, nil
}

func selectChatGPTRegistration(dir string, existing *ChatGPTConnection, options ChatGPTLoginOptions) (*ChatGPTConnection, error) {
	if options.AccountID != "" && (!ValidChatGPTAccountID(options.AccountID) || options.NewRegistration) {
		return nil, errors.New("select a saved ChatGPT account by its account ID or use --new")
	}
	switching := options.NewRegistration || (options.AccountID != "" && (existing == nil || existing.AccountID() != options.AccountID))
	if existing != nil && !existing.SignedOut && !options.NewRegistration {
		_, accessErr := existing.InferenceCredential()
		if switching || (accessErr == nil && time.Now().Add(chatGPTRefreshSkew).Before(existing.expiresAt())) {
			return nil, errors.New("a ChatGPT connection already exists; sign out before replacing it, or use --new to save another account")
		}
	}
	if options.NewRegistration {
		return nil, nil
	}
	if switching {
		return loadChatGPTRegistration(dir, options.AccountID)
	}
	return existing, nil
}

// Authorization and catalog requests never follow redirects. Tests substitute
// a transport, not a configurable production destination.
func chatGPTHTTPClient(transport http.RoundTripper) *http.Client {
	if transport == nil {
		transport = http.DefaultTransport
	}
	return &http.Client{Transport: boundedTransport{transport}, Timeout: 30 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
}

func exchangeChatGPTGrant(ctx context.Context, client *http.Client, grant chatGPTGrant, hostID string) (*ChatGPTConnection, error) {
	form := url.Values{
		"grant_type": {"authorization_code"}, "code": {grant.code}, "client_id": {grant.clientID},
		"code_verifier": {grant.verifier}, "redirect_uri": {grant.redirect}, "resource": {ChatGPTEndpoint},
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, chatGPTIssuer+"/api/accounts/oauth/token", strings.NewReader(form.Encode()))
	if err != nil {
		return nil, errors.New("could not prepare the ChatGPT authorization exchange")
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	res, err := client.Do(req)
	if err != nil {
		return nil, errors.New("ChatGPT authorization exchange failed; check connectivity and sign in again")
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, errors.New("ChatGPT authorization exchange was rejected; sign in again")
	}
	conn := &ChatGPTConnection{Issuer: chatGPTIssuer, ClientID: grant.clientID, HostID: hostID, SavedAt: time.Now().UTC()}
	if json.NewDecoder(res.Body).Decode(&conn.chatGPTTokens) != nil || conn.IDToken == "" {
		return nil, errChatGPTIdentity
	}
	id, err := verifyChatGPTIdentity(ctx, client, grant.clientID, conn.IDToken, conn.AccessToken)
	if err != nil || subtle.ConstantTimeCompare([]byte(id.Nonce), []byte(grant.nonce)) != 1 {
		return nil, errChatGPTIdentity
	}
	conn.Subject = id.Subject
	if conn.HasPlanPermission() {
		if _, err := conn.InferenceCredential(); err != nil {
			return nil, err
		}
	}
	return conn, nil
}

func verifyChatGPTIdentity(ctx context.Context, client *http.Client, clientID, token, access string) (*oidc.IDToken, error) {
	keys := oidc.NewRemoteKeySet(oidc.ClientContext(ctx, client), chatGPTIssuer+"/.well-known/jwks.json")
	verifier := oidc.NewVerifier(chatGPTIssuer, keys, &oidc.Config{ClientID: clientID, SupportedSigningAlgs: []string{oidc.RS256}})
	id, err := verifier.Verify(ctx, token)
	if err != nil || id.Subject == "" || id.IssuedAt.IsZero() || (id.AccessTokenHash != "" && id.VerifyAccessToken(access) != nil) {
		return nil, errChatGPTIdentity
	}
	return id, nil
}

type chatGPTGrant struct {
	code, clientID, verifier, redirect, nonce string
}

func randomURLToken() string {
	var b [32]byte
	rand.Read(b[:])
	return base64.RawURLEncoding.EncodeToString(b[:])
}

type chatGPTSignIn struct {
	clientID, idTokenHint string
	consent               bool
}

func authorizeChatGPT(ctx context.Context, browser Browser, hostID string, signIn chatGPTSignIn) (chatGPTGrant, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return chatGPTGrant{}, errors.New("could not listen for the ChatGPT browser callback")
	}
	defer listener.Close()
	state, nonce, verifier := randomURLToken(), randomURLToken(), randomURLToken()
	challenge := sha256.Sum256([]byte(verifier))
	redirect := "http://" + listener.Addr().String() + "/auth/callback"
	type result struct {
		grant chatGPTGrant
		err   error
	}
	pending := make(chan result, 1)
	// A one-use loopback launch URL keeps the retained ID token out of the
	// OS browser launcher's arguments. Only OpenAI receives the hint.
	launchPath := "/auth/start/" + randomURLToken()
	launch := make(chan string, 1)
	server := &http.Server{ReadHeaderTimeout: 5 * time.Second, WriteTimeout: 5 * time.Second, MaxHeaderBytes: 16 << 10, Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.Host != listener.Addr().String() {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Referrer-Policy", "no-referrer")
		if r.URL.Path == launchPath {
			select {
			case target := <-launch:
				w.Header().Set("Location", target)
				w.WriteHeader(http.StatusFound)
			default:
				http.NotFound(w, r)
			}
			return
		}
		if r.URL.Path != "/auth/callback" {
			http.NotFound(w, r)
			return
		}
		q := r.URL.Query()
		issued := q.Get("client_id")
		res := result{}
		switch {
		case len(q["state"]) != 1 || subtle.ConstantTimeCompare([]byte(q.Get("state")), []byte(state)) != 1:
			res.err = errors.New("invalid ChatGPT callback state; sign in again")
		case q.Has("error"):
			res.err = errors.New("ChatGPT authorization was not granted")
		case len(q["code"]) != 1 || q.Get("code") == "" || len(q["client_id"]) > 1 ||
			(signIn.clientID == "" && (issued == "" || issued == dynamicClient)):
			res.err = errors.New("ChatGPT registration callback was incomplete")
		case signIn.clientID != "" && q.Has("client_id") && issued != signIn.clientID:
			res.err = errors.New("ChatGPT callback changed the selected client registration")
		default:
			if signIn.clientID != "" {
				issued = signIn.clientID
			}
			res.grant = chatGPTGrant{code: q.Get("code"), clientID: issued, verifier: verifier, redirect: redirect, nonce: nonce}
		}
		fmt.Fprintln(w, "Return to Thrasymedes to see the sign-in result.")
		if f, ok := w.(http.Flusher); ok {
			f.Flush()
		}
		select {
		case pending <- res:
		default:
		}
	})}
	defer server.Close()
	go func() { _ = server.Serve(listener) }()
	q := url.Values{
		"ext_agent_host_id": {hostID},
		"response_type":     {"code"}, "redirect_uri": {redirect}, "resource": {ChatGPTEndpoint},
		"scope": {"openid profile email offline_access resource.invoke " + planScope},
		"state": {state}, "nonce": {nonce}, "code_challenge_method": {"S256"},
		"code_challenge": {base64.RawURLEncoding.EncodeToString(challenge[:])},
	}
	if signIn.clientID == "" {
		q.Set("client_id", dynamicClient)
		q.Set("agent_name_hint", "Thrasymedes")
	} else {
		q.Set("client_id", signIn.clientID)
		if signIn.idTokenHint != "" {
			q.Set("id_token_hint", signIn.idTokenHint)
		}
		if signIn.consent {
			q.Set("prompt", "consent")
		}
	}
	address := chatGPTIssuer + "/api/accounts/authorize?" + q.Encode()
	if signIn.idTokenHint != "" {
		launch <- address
		address = "http://" + listener.Addr().String() + launchPath
	}
	if err := browser(ctx, address); err != nil {
		return chatGPTGrant{}, errors.New("could not open the ChatGPT sign-in browser")
	}
	select {
	case res := <-pending:
		return res.grant, res.err
	case <-ctx.Done():
		return chatGPTGrant{}, errors.New("ChatGPT sign-in was interrupted or timed out")
	}
}
