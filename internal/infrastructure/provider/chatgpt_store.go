package provider

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"time"

	"golang.org/x/sys/unix"
)

const (
	chatGPTConnectionFile = "chatgpt.json"
	chatGPTHostFile       = "chatgpt-host"
)

var errChatGPTStore = errors.New("cannot access private ChatGPT credentials; check the thras configuration directory and its permissions")

type chatGPTTokens struct {
	IDToken           string `json:"id_token"`
	AccessToken       string `json:"access_token"`
	RefreshToken      string `json:"refresh_token"`
	TokenType         string `json:"token_type"`
	Scope             string `json:"scope"`
	ExpiresIn         int64  `json:"expires_in"`
	EarliestRefreshAt int64  `json:"earliest_refresh_at,omitempty"`
}

type ChatGPTConnection struct {
	chatGPTTokens
	Issuer    string    `json:"issuer"`
	Subject   string    `json:"subject"`
	ClientID  string    `json:"client_id"`
	HostID    string    `json:"ext_agent_host_id"`
	SavedAt   time.Time `json:"saved_at"`
	SignedOut bool      `json:"signed_out,omitempty"`
}

// AccountID binds the route to a verified subject and registration (workspace),
// not to the current access token. No token or user identifier enters the log.
func (c *ChatGPTConnection) AccountID() string {
	return fmt.Sprintf("%x", sha256.Sum256([]byte("thras/chatgpt/account/v1\x00"+c.Issuer+"\x00"+c.Subject+"\x00"+c.ClientID)))
}

func ValidChatGPTAccountID(s string) bool {
	if len(s) != sha256.Size*2 || s != strings.ToLower(s) {
		return false
	}
	_, err := hex.DecodeString(s)
	return err == nil
}

// Secrets identifies local credential material to exclude from model and tool data.
func (c *ChatGPTConnection) Secrets() []string {
	return []string{c.AccessToken, c.RefreshToken, c.IDToken}
}

func (c *ChatGPTConnection) HasPlanPermission() bool {
	for _, scope := range strings.Fields(c.Scope) {
		if scope == planScope {
			return true
		}
	}
	return false
}

func (c *ChatGPTConnection) RequirePlan() error {
	if c.SignedOut {
		return errChatGPTLoginRequired
	}
	if c.RefreshToken == "" && (c.AccessToken == "" || !strings.EqualFold(c.TokenType, "Bearer") || !time.Now().Before(c.expiresAt())) {
		return errChatGPTReauthorize
	}
	if !c.HasPlanPermission() {
		return errChatGPTPermission
	}
	return nil
}

func (c *ChatGPTConnection) expiresAt() time.Time {
	if c.ExpiresIn <= 0 || c.ExpiresIn > int64((1<<63-1)/time.Second) {
		return time.Time{}
	}
	return c.SavedAt.Add(time.Duration(c.ExpiresIn) * time.Second)
}

func (c *ChatGPTConnection) InferenceCredential() (string, error) {
	if err := c.RequirePlan(); err != nil {
		return "", err
	}
	if c.AccessToken == "" || !strings.EqualFold(c.TokenType, "Bearer") || !time.Now().Before(c.expiresAt()) {
		return "", errors.New("ChatGPT plan authorization expired or is invalid; restore the ChatGPT connection")
	}
	return c.AccessToken, nil
}

// LoadChatGPTConnection is read-only. workspace, when supplied, must be a
// canonical directory path; never attach credentials stored inside it.
func LoadChatGPTConnection(workspace string) (*ChatGPTConnection, error) {
	dir, err := chatGPTDir(false, workspace)
	if os.IsNotExist(err) {
		return nil, errChatGPTLoginRequired
	}
	if err != nil {
		return nil, err
	}
	conn, err := readChatGPTConnection(dir)
	if os.IsNotExist(err) {
		return nil, errChatGPTLoginRequired
	}
	return conn, err
}

func chatGPTDir(create bool, workspace string) (string, error) {
	base, err := os.UserConfigDir()
	if xdg := os.Getenv("XDG_CONFIG_HOME"); filepath.IsAbs(xdg) {
		base, err = xdg, nil
	}
	if err != nil || !filepath.IsAbs(base) {
		return "", errChatGPTStore
	}
	dir := filepath.Join(base, "thras")
	if workspace != "" && !outsideWorkspace(dir, workspace) {
		return "", errors.New("ChatGPT credentials must be outside the workspace; set XDG_CONFIG_HOME")
	}
	if create {
		if err := os.MkdirAll(dir, 0700); err != nil {
			return "", errChatGPTStore
		}
	}
	info, err := os.Lstat(dir)
	if errors.Is(err, os.ErrNotExist) {
		return "", os.ErrNotExist
	}
	if err != nil || !info.IsDir() || info.Mode().Perm()&0077 != 0 || int(info.Sys().(*syscall.Stat_t).Uid) != os.Geteuid() {
		return "", errChatGPTStore
	}
	resolved, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return "", errChatGPTStore
	}
	if workspace != "" && !outsideWorkspace(resolved, workspace) {
		return "", errors.New("ChatGPT credentials must be outside the workspace; set XDG_CONFIG_HOME")
	}
	return resolved, nil
}

// Compare directory identities, not path spelling: case aliases and symlinks
// must not let a workspace control provider configuration or state.
func outsideWorkspace(path, workspace string) bool {
	ws, err := os.Stat(workspace)
	if err != nil {
		return false
	}
	// A link controlled by the workspace is untrusted even when its target
	// resolves outside it. Check both the path used and the resolved path.
	for candidate := path; ; candidate = filepath.Dir(candidate) {
		info, err := os.Stat(candidate)
		if (err == nil && os.SameFile(info, ws)) || (err != nil && !errors.Is(err, os.ErrNotExist)) {
			return false
		}
		if filepath.Dir(candidate) == candidate {
			break
		}
	}
	for {
		resolved, err := filepath.EvalSymlinks(path)
		if err == nil {
			for ; ; resolved = filepath.Dir(resolved) {
				info, err := os.Stat(resolved)
				if err != nil || os.SameFile(info, ws) {
					return false
				}
				if filepath.Dir(resolved) == resolved {
					return true
				}
			}
		}
		parent := filepath.Dir(path)
		if !errors.Is(err, os.ErrNotExist) || parent == path {
			return false
		}
		path = parent
	}
}

func readPrivateProviderFile(dir, name string) ([]byte, error) {
	fd, err := unix.Open(filepath.Join(dir, name), unix.O_RDONLY|unix.O_NOFOLLOW|unix.O_NONBLOCK|unix.O_CLOEXEC, 0)
	if err != nil {
		return nil, err
	}
	f := os.NewFile(uintptr(fd), name)
	defer f.Close()
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Mode().Perm() != 0600 || int(info.Sys().(*syscall.Stat_t).Uid) != os.Geteuid() {
		return nil, errChatGPTStore
	}
	b, err := io.ReadAll(io.LimitReader(f, maxResponseBytes+1))
	if err != nil || len(b) > maxResponseBytes {
		return nil, errChatGPTStore
	}
	return b, nil
}

func readChatGPTConnection(dir string) (*ChatGPTConnection, error) {
	return readChatGPTRegistration(dir, chatGPTConnectionFile)
}

func readChatGPTRegistration(dir, name string) (*ChatGPTConnection, error) {
	b, err := readPrivateProviderFile(dir, name)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, err
		}
		return nil, errChatGPTStore
	}
	var c ChatGPTConnection
	if json.Unmarshal(b, &c) != nil || c.Issuer != chatGPTIssuer || c.Subject == "" || c.ClientID == "" || c.ClientID == dynamicClient || c.HostID == "" {
		return nil, errChatGPTStore
	}
	host, err := readPrivateProviderFile(dir, chatGPTHostFile)
	if err != nil || c.HostID != string(host) {
		return nil, errChatGPTStore
	}
	return &c, nil
}

func archiveChatGPTRegistration(dir string, conn *ChatGPTConnection) error {
	if conn == nil || !ValidChatGPTAccountID(conn.AccountID()) {
		return errChatGPTStore
	}
	return writeChatGPTRegistration(dir, "chatgpt-account-"+conn.AccountID()+".json", conn)
}

func loadChatGPTRegistration(dir, account string) (*ChatGPTConnection, error) {
	if !ValidChatGPTAccountID(account) {
		return nil, errors.New("invalid ChatGPT account ID")
	}
	conn, err := readChatGPTRegistration(dir, "chatgpt-account-"+account+".json")
	if os.IsNotExist(err) {
		return nil, errors.New("saved ChatGPT account not found; use an ID shown by thras accounts list openai")
	}
	if err != nil || conn.AccountID() != account {
		return nil, errChatGPTStore
	}
	return conn, nil
}

func ListChatGPTRegistrations() ([]string, string, error) {
	workspace, err := os.Getwd()
	if err != nil {
		return nil, "", errChatGPTStore
	}
	dir, err := chatGPTDir(false, workspace)
	if os.IsNotExist(err) {
		return nil, "", nil
	}
	if err != nil {
		return nil, "", err
	}
	active, err := readChatGPTConnection(dir)
	if err != nil && !os.IsNotExist(err) {
		return nil, "", err
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, "", errChatGPTStore
	}
	ids := make(map[string]bool)
	if active != nil {
		ids[active.AccountID()] = true
	}
	for _, entry := range entries {
		name := entry.Name()
		if !strings.HasPrefix(name, "chatgpt-account-") || !strings.HasSuffix(name, ".json") {
			continue
		}
		id := strings.TrimSuffix(strings.TrimPrefix(name, "chatgpt-account-"), ".json")
		conn, err := loadChatGPTRegistration(dir, id)
		if err != nil {
			return nil, "", err
		}
		ids[conn.AccountID()] = true
	}
	result := make([]string, 0, len(ids))
	for id := range ids {
		result = append(result, id)
	}
	slices.Sort(result)
	if active == nil || active.SignedOut {
		return result, "", nil
	}
	return result, active.AccountID(), nil
}

func SelectChatGPTRegistration(account string) error {
	if !ValidChatGPTAccountID(account) {
		return errors.New("invalid ChatGPT account ID")
	}
	workspace, err := os.Getwd()
	if err != nil {
		return errChatGPTStore
	}
	dir, err := chatGPTDir(false, workspace)
	if err != nil {
		return err
	}
	unlock, err := lockChatGPT(dir)
	if err != nil {
		return err
	}
	defer unlock()
	current, err := readChatGPTConnection(dir)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	if current != nil && current.AccountID() == account && !current.SignedOut {
		return nil
	}
	target, err := loadChatGPTRegistration(dir, account)
	if err != nil {
		return err
	}
	if target.SignedOut || target.AccessToken == "" && target.RefreshToken == "" {
		return errors.New("saved ChatGPT account is signed out; run thras accounts login openai --account ACCOUNT_ID")
	}
	if current != nil && !current.SignedOut {
		if err := archiveChatGPTRegistration(dir, current); err != nil {
			return err
		}
	}
	return saveChatGPTConnection(dir, target)
}

func saveChatGPTConnection(dir string, conn *ChatGPTConnection) error {
	return writeChatGPTRegistration(dir, chatGPTConnectionFile, conn)
}

func writeChatGPTRegistration(dir, name string, conn *ChatGPTConnection) error {
	b, err := json.Marshal(conn)
	if err != nil {
		return errChatGPTStore
	}
	return writePrivateProviderFile(dir, name, b)
}

func writePrivateProviderFile(dir, name string, b []byte) error {
	f, err := os.CreateTemp(dir, ".provider-*")
	if err != nil {
		return errChatGPTStore
	}
	defer os.Remove(f.Name())
	if _, err := f.Write(b); err != nil || f.Sync() != nil {
		_ = f.Close()
		return errChatGPTStore
	}
	if f.Close() != nil || os.Rename(f.Name(), filepath.Join(dir, name)) != nil {
		return errChatGPTStore
	}
	return nil
}

func chatGPTHostID(dir string) (string, error) {
	b, err := readPrivateProviderFile(dir, chatGPTHostFile)
	if err == nil {
		if len(b) != len("urn:uuid:00000000-0000-0000-0000-000000000000") || !strings.HasPrefix(string(b), "urn:uuid:") {
			return "", errChatGPTStore
		}
		return string(b), nil
	}
	if !os.IsNotExist(err) {
		return "", errChatGPTStore
	}
	var id [16]byte
	rand.Read(id[:])
	id[6] = (id[6] & 0x0f) | 0x40
	id[8] = (id[8] & 0x3f) | 0x80
	host := fmt.Sprintf("urn:uuid:%x-%x-%x-%x-%x", id[0:4], id[4:6], id[6:8], id[8:10], id[10:])
	return host, writePrivateProviderFile(dir, chatGPTHostFile, []byte(host))
}

var errChatGPTBusy = errors.New("another thras process is updating the ChatGPT connection; try again shortly")

func waitChatGPTLock(ctx context.Context, dir string) (func(), error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	ticker := time.NewTicker(20 * time.Millisecond)
	defer ticker.Stop()
	for {
		if ctx.Err() != nil {
			return nil, errChatGPTBusy
		}
		unlock, err := lockChatGPT(dir)
		if !errors.Is(err, errChatGPTBusy) {
			return unlock, err
		}
		select {
		case <-ctx.Done():
			return nil, errChatGPTBusy
		case <-ticker.C:
		}
	}
}

func lockChatGPT(dir string) (func(), error) {
	fd, err := unix.Open(filepath.Join(dir, "chatgpt.lock"), unix.O_CREAT|unix.O_NOFOLLOW|unix.O_CLOEXEC|unix.O_RDWR, 0600)
	if err != nil {
		return nil, errChatGPTStore
	}
	if err := unix.Flock(fd, unix.LOCK_EX|unix.LOCK_NB); err != nil {
		_ = unix.Close(fd)
		if errors.Is(err, unix.EWOULDBLOCK) || errors.Is(err, unix.EINTR) {
			return nil, errChatGPTBusy
		}
		return nil, errChatGPTStore
	}
	return func() { _ = unix.Close(fd) }, nil
}
