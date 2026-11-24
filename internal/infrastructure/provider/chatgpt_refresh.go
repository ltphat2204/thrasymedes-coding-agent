package provider

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"

	"thrasymedes/internal/usecase/agent"
)

const chatGPTRefreshSkew = 30 * time.Second

var errChatGPTAccountChanged = errors.New("session belongs to a different ChatGPT account; reconnect the original account or start a new session")
var errChatGPTReauthorize = errors.New("ChatGPT authorization is no longer renewable; run thras accounts login openai to reconnect the same account")

// PrepareChatGPTConnection makes the current secrets available before a turn
// records its prompt. Each model round rechecks the pin and active credentials.
func PrepareChatGPTConnection(ctx context.Context, workspace, account string, transport http.RoundTripper) (*ChatGPTConnection, error) {
	if err := (cooldown{workspace, chatGPTQuotaScope}).check(); err != nil {
		return nil, err
	}
	conn, unlock, err := acquireChatGPTCredential(ctx, workspace, account, transport)
	if err != nil {
		return nil, err
	}
	unlock()
	return conn, nil
}

// NewPinnedChatGPTModel keeps even an already open conversation bound to the
// same active registration. It cannot cache an access token past sign-out.
func NewPinnedChatGPTModel(model, workspace, account string, transport http.RoundTripper, protect func(...string) ([]string, error)) agent.Provider {
	return pinnedChatGPTModel{model, workspace, account, transport, protect}
}

type pinnedChatGPTModel struct {
	model, workspace, account string
	transport                 http.RoundTripper
	protect                   func(...string) ([]string, error)
}

func (p pinnedChatGPTModel) Stream(ctx context.Context, request agent.ModelRequest, emit func(string) error) (*agent.ModelResponse, error) {
	limit := cooldown{p.workspace, chatGPTQuotaScope}
	if err := limit.check(); err != nil {
		return nil, err
	}
	conn, unlock, err := acquireChatGPTCredential(ctx, p.workspace, p.account, p.transport)
	if err != nil {
		return nil, err
	}
	defer unlock()
	secrets, err := p.protect(conn.Secrets()...)
	if err != nil {
		return nil, err
	}
	transport := chatGPTDispatch{p.transport, unlock}
	model := NewChatGPTResponses(p.model, conn.AccessToken, transport, secrets...)
	model.cooldown = limit
	return model.Stream(ctx, request, emit)
}

// Hold the account lock through dispatch, but not while consuming a stream.
// Logout either precedes a new request or follows one already in flight.
// Neither responses nor catalog follows redirects or retries in the client.
type chatGPTDispatch struct {
	next   http.RoundTripper
	unlock func()
}

func (t chatGPTDispatch) RoundTrip(req *http.Request) (*http.Response, error) {
	defer t.unlock()
	if t.next == nil {
		t.next = http.DefaultTransport
	}
	return t.next.RoundTrip(req)
}

func acquireChatGPTCredential(ctx context.Context, workspace, account string, transport http.RoundTripper) (*ChatGPTConnection, func(), error) {
	dir, err := chatGPTDir(false, workspace)
	if os.IsNotExist(err) {
		return nil, nil, errChatGPTLoginRequired
	}
	if err != nil {
		return nil, nil, err
	}
	release, err := waitChatGPTLock(ctx, dir)
	if err != nil {
		return nil, nil, err
	}
	unlock := sync.OnceFunc(release)
	conn, err := readChatGPTConnection(dir)
	if err == nil && account != "" && conn.AccountID() != account {
		err = errChatGPTAccountChanged
	}
	if err == nil {
		conn, err = refreshChatGPTIfNeeded(ctx, chatGPTHTTPClient(transport), dir, conn)
	}
	if err != nil {
		unlock()
		if os.IsNotExist(err) {
			err = errChatGPTLoginRequired
		}
		return nil, nil, err
	}
	return conn, unlock, nil
}

func refreshChatGPTIfNeeded(ctx context.Context, client *http.Client, dir string, conn *ChatGPTConnection) (*ChatGPTConnection, error) {
	if err := conn.RequirePlan(); err != nil {
		return nil, err
	}
	now := time.Now()
	_, accessErr := conn.InferenceCredential()
	if accessErr == nil && (now.Add(chatGPTRefreshSkew).Before(conn.expiresAt()) || now.Unix() < conn.EarliestRefreshAt) {
		return conn, nil
	}
	if conn.RefreshToken == "" {
		if accessErr == nil {
			return conn, nil
		}
		return nil, errChatGPTReauthorize
	}
	if now.Unix() < conn.EarliestRefreshAt {
		return nil, errors.New("ChatGPT plan authorization expired before renewal is allowed; retry later or run thras accounts login openai")
	}
	form := url.Values{
		"grant_type": {"refresh_token"}, "client_id": {conn.ClientID},
		"refresh_token": {conn.RefreshToken}, "resource": {ChatGPTEndpoint},
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, chatGPTIssuer+"/api/accounts/oauth/token", strings.NewReader(form.Encode()))
	if err != nil {
		return nil, errChatGPTReauthorize
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	res, err := client.Do(req)
	if err != nil {
		return nil, errors.New("ChatGPT credential refresh could not reach OpenAI; check connectivity and try again")
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, handleChatGPTRefreshFailure(res, dir, conn)
	}
	var replacement struct {
		chatGPTTokens
		Scope json.RawMessage `json:"scope"`
	}
	if json.NewDecoder(res.Body).Decode(&replacement) != nil || replacement.RefreshToken == "" {
		return nil, abandonChatGPTRenewal(dir, conn, errChatGPTReauthorize)
	}
	next := *conn
	next.chatGPTTokens = replacement.chatGPTTokens
	next.SavedAt = time.Now().UTC()
	if replacement.Scope == nil {
		next.Scope = conn.Scope // omitted means the original grant is unchanged
	} else if json.Unmarshal(replacement.Scope, &next.Scope) != nil {
		return nil, abandonChatGPTRenewal(dir, conn, errChatGPTReauthorize)
	}
	if next.IDToken == "" {
		// An OAuth refresh response need not include an ID token. The grant
		// is bound to the saved client and refresh token; retain its hint.
		next.IDToken = conn.IDToken
	} else {
		id, err := verifyChatGPTIdentity(ctx, client, next.ClientID, next.IDToken, next.AccessToken)
		if err != nil || id.Subject != conn.Subject {
			return nil, abandonChatGPTRenewal(dir, conn, errors.New("ChatGPT refresh identity could not be verified as the original account; run thras accounts login openai"))
		}
	}
	if err := saveChatGPTConnection(dir, &next); err != nil {
		return nil, err
	}
	if _, err := next.InferenceCredential(); err != nil {
		return nil, err
	}
	return &next, nil
}

func handleChatGPTRefreshFailure(res *http.Response, dir string, conn *ChatGPTConnection) error {
	// Infrastructure failures do not prove a token is revoked, even if the
	// body resembles an OAuth error. Never print arbitrary provider bodies.
	if res.StatusCode == http.StatusBadRequest || res.StatusCode == http.StatusUnauthorized {
		var failure struct {
			Code string `json:"error"`
		}
		if json.NewDecoder(res.Body).Decode(&failure) == nil {
			switch failure.Code {
			case "invalid_grant", "invalid_refresh_token", "token_expired", "refresh_token_expired", "refresh_token_invalidated", "refresh_token_reused":
				return abandonChatGPTRenewal(dir, conn, errChatGPTReauthorize)
			case "invalid_client":
				return errors.New("ChatGPT refresh rejected the issued client; check the client registration and reconnect the account")
			}
		}
	}
	return fmt.Errorf("ChatGPT credential refresh failed (HTTP %d); try again later", res.StatusCode)
}

func abandonChatGPTRenewal(dir string, conn *ChatGPTConnection, reason error) error {
	// Keep the verified registration and its ID hint for explicit reauth, but
	// never send the unusable access/refresh pair again.
	conn.AccessToken, conn.RefreshToken = "", ""
	if err := saveChatGPTConnection(dir, conn); err != nil {
		return err
	}
	return reason
}
