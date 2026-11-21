package broker

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

func resolveMCPConfig(cfg MCPConfig) (MCPConfig, error) {
	switch {
	case len(cfg.Command) > 0 && cfg.URL == "":
		if !filepath.IsAbs(cfg.Command[0]) {
			return MCPConfig{}, errors.New("MCP stdio command must be an absolute executable path")
		}
		executable, err := filepath.EvalSymlinks(cfg.Command[0])
		if err != nil {
			return MCPConfig{}, errors.New("could not resolve MCP executable")
		}
		info, err := os.Stat(executable)
		if err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0111 == 0 {
			return MCPConfig{}, errors.New("MCP command is not an executable file")
		}
		command := append([]string{executable}, cfg.Command[1:]...)
		for _, arg := range command {
			if strings.ContainsRune(arg, 0) {
				return MCPConfig{}, errors.New("MCP command contains a NUL")
			}
		}
		return MCPConfig{Command: command}, nil
	case len(cfg.Command) == 0 && cfg.URL != "":
		u, err := url.Parse(cfg.URL)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" || u.User != nil || u.Fragment != "" || u.Opaque != "" {
			return MCPConfig{}, errors.New("MCP URL must be HTTP(S), without userinfo or a fragment")
		}
		return MCPConfig{URL: u.String()}, nil
	default:
		return MCPConfig{}, errors.New("select exactly one MCP transport")
	}
}

func (b *MCP) connect(ctx context.Context, cfg MCPConfig) (*sdk.ClientSession, func(), error) {
	if ctx.Err() != nil {
		return nil, nil, errors.New("MCP connection cancelled or timed out")
	}
	resolved, err := resolveMCPConfig(cfg)
	if err != nil || !sameMCPConfig(cfg, resolved) {
		return nil, nil, errors.New("MCP connection configuration changed; review the server again")
	}
	raw, err := json.Marshal(resolved)
	if err != nil || len(raw) > mcpMaxStore || b.containsSecret(string(raw)) {
		return nil, nil, errors.New("MCP connection configuration exceeds limits or contains a protected credential")
	}
	var transport sdk.Transport
	var cleanup func()
	if cfg.URL != "" {
		ht := &http.Transport{MaxResponseHeaderBytes: 32 << 10}
		hc := &http.Client{Transport: mcpHTTPTransport{ht}, Timeout: mcpTimeout, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
		transport = &sdk.StreamableClientTransport{Endpoint: cfg.URL, HTTPClient: hc, DisableStandaloneSSE: true, MaxRetries: -1, MaxEventSize: mcpMaxWire}
		cleanup = ht.CloseIdleConnections
	} else {
		transport, cleanup, err = mcpProcess(ctx, cfg.Command)
		if err != nil {
			return nil, nil, errors.New("could not start MCP executable")
		}
	}
	client := sdk.NewClient(&sdk.Implementation{Name: "thrasymedes", Version: "1"}, nil)
	session, err := client.Connect(ctx, transport, nil)
	if err != nil {
		cleanup()
		return nil, nil, errors.New("MCP initialization failed or timed out")
	}
	return session, func() { _ = session.Close(); cleanup() }, nil
}

type mcpHTTPTransport struct{ rt http.RoundTripper }

func (t mcpHTTPTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	if req.Method == http.MethodDelete {
		// The SDK uses a context detached from the call for session teardown.
		// It only needs response headers; bound this best-effort cleanup too.
		ctx, cancel := context.WithTimeout(req.Context(), 250*time.Millisecond)
		defer cancel()
		req = req.Clone(ctx)
	}
	res, err := t.rt.RoundTrip(req)
	if err == nil {
		res.Body = &mcpHTTPBody{ReadCloser: res.Body, remaining: mcpMaxWire}
	}
	return res, err
}

type mcpHTTPBody struct {
	io.ReadCloser
	remaining int
}

func (b *mcpHTTPBody) Read(p []byte) (int, error) {
	if b.remaining <= 0 {
		return 0, errors.New("MCP response exceeds transport limit")
	}
	n, err := b.ReadCloser.Read(p[:min(len(p), b.remaining)])
	b.remaining -= n
	return n, err
}

// Use the SDK's bounded stdio framing with explicit process ownership. Do not
// inherit provider credentials, SSH agents, proxies, or workspace PATH/cwd.
func mcpProcess(ctx context.Context, argv []string) (sdk.Transport, func(), error) {
	cmd := exec.Command(argv[0], argv[1:]...)
	cmd.Env = []string{"PATH=/usr/bin:/bin", "LANG=C"}
	cmd.Dir = "/"
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, nil, err
	}
	stdin, err := cmd.StdinPipe()
	if err != nil {
		stdout.Close()
		return nil, nil, err
	}
	if err := cmd.Start(); err != nil {
		stdout.Close()
		stdin.Close()
		return nil, nil, err
	}
	stop := context.AfterFunc(ctx, func() { _ = stdin.Close(); _ = stdout.Close() })
	cleanup := func() {
		stop()
		_ = stdin.Close()
		_ = stdout.Close()
		// Signal the process group before reaping the leader so forked children
		// do not retain inherited pipes or remain running after the invocation.
		_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGTERM)
		timer := time.NewTimer(100 * time.Millisecond)
		defer timer.Stop()
		select {
		case <-timer.C:
		case <-ctx.Done():
		}
		_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		_ = cmd.Wait()
	}
	return &sdk.IOTransport{Reader: stdout, Writer: stdin, MaxLineLength: mcpMaxWire}, cleanup, nil
}
