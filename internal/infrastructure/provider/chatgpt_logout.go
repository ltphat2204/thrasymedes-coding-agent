package provider

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
)

type ChatGPTLogout struct {
	HadConnection, RevocationConfirmed bool
}

// LogoutChatGPT serializes with credential use and mutation. A failed remote
// operation never prevents local sign-out; only a local store error can do so.
func LogoutChatGPT(ctx context.Context, transport http.RoundTripper) (ChatGPTLogout, error) {
	return LogoutChatGPTAccount(ctx, transport, "")
}

// LogoutChatGPTAccount checks confirmed identity inside the credential mutation
// lock, before either remote revocation or local credential writes. An empty
// account preserves the existing CLI operation on the active connection.
func LogoutChatGPTAccount(ctx context.Context, transport http.RoundTripper, expected string) (ChatGPTLogout, error) {
	workspace, err := os.Getwd()
	if err != nil {
		return ChatGPTLogout{}, errChatGPTStore
	}
	dir, err := chatGPTDir(false, workspace)
	if os.IsNotExist(err) {
		return ChatGPTLogout{}, nil
	}
	if err != nil {
		return ChatGPTLogout{}, err
	}
	unlock, err := waitChatGPTLock(ctx, dir)
	if err != nil {
		return ChatGPTLogout{}, err
	}
	defer unlock()
	conn, err := readChatGPTConnection(dir)
	if os.IsNotExist(err) {
		return ChatGPTLogout{}, nil
	}
	if err != nil {
		return ChatGPTLogout{}, err
	}
	if expected != "" && conn.AccountID() != expected {
		return ChatGPTLogout{}, errChatGPTAccountChanged
	}
	if conn.SignedOut {
		return ChatGPTLogout{}, nil
	}
	confirmed := conn.RefreshToken != "" && revokeChatGPT(ctx, chatGPTHTTPClient(transport), conn)
	conn.chatGPTTokens = chatGPTTokens{}
	conn.SignedOut = true
	conn.SavedAt = time.Time{}
	if err := saveChatGPTConnection(dir, conn); err != nil {
		return ChatGPTLogout{}, err
	}
	if err := archiveChatGPTRegistration(dir, conn); err != nil {
		return ChatGPTLogout{}, err
	}
	return ChatGPTLogout{HadConnection: true, RevocationConfirmed: confirmed}, nil
}

func revokeChatGPT(ctx context.Context, client *http.Client, conn *ChatGPTConnection) bool {
	ctx, cancel := context.WithTimeout(ctx, 7*time.Second)
	defer cancel()
	backoff := 100 * time.Millisecond
	var endpoint string
	for attempt := range 3 {
		tryCtx, stop := context.WithTimeout(ctx, 2*time.Second)
		var success, retry bool
		if endpoint == "" {
			endpoint, retry = chatGPTRevocationEndpoint(tryCtx, client)
		}
		if endpoint != "" {
			success, retry = revokeChatGPTOnce(tryCtx, client, conn, endpoint)
		}
		stop()
		if success || !retry || attempt == 2 {
			return success
		}
		select {
		case <-ctx.Done():
			return false
		case <-time.After(backoff):
			backoff *= 2
		}
	}
	return false
}

func chatGPTRevocationEndpoint(ctx context.Context, client *http.Client) (endpoint string, retry bool) {
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, chatGPTIssuer+"/.well-known/openid-configuration", nil)
	res, err := client.Do(req)
	if err != nil {
		return "", true
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return "", res.StatusCode >= 500
	}
	var discovery struct {
		RevocationEndpoint string `json:"revocation_endpoint"`
	}
	if err := json.NewDecoder(res.Body).Decode(&discovery); err != nil {
		return "", ctx.Err() != nil
	}
	u, err := url.Parse(discovery.RevocationEndpoint)
	issuer, _ := url.Parse(chatGPTIssuer)
	if err != nil || u.Scheme != issuer.Scheme || u.Host != issuer.Host || u.User != nil || u.Opaque != "" || u.Path == "" || u.Fragment != "" || u.RawQuery != "" || u.ForceQuery {
		return "", false
	}
	return u.String(), false
}

func revokeChatGPTOnce(ctx context.Context, client *http.Client, conn *ChatGPTConnection, endpoint string) (success, retry bool) {
	form := url.Values{"token": {conn.RefreshToken}, "token_type_hint": {"refresh_token"}, "client_id": {conn.ClientID}}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return false, false
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	res, err := client.Do(req)
	if err != nil {
		return false, true
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return false, res.StatusCode >= 500
	}
	var b [1]byte
	n, err := io.ReadFull(res.Body, b[:])
	return n == 0 && err == io.EOF, err != nil && err != io.EOF
}
