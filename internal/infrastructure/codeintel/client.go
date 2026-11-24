// Package codeintel provides bounded, read-only TypeScript language server queries.
package codeintel

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"syscall"
	"time"
	"unicode"
	"unicode/utf8"

	"thrasymedes/internal/domain/textsafe"
)

const (
	queryTimeout = 12 * time.Second
	maxDocument  = 512 << 10
	maxResult    = 8192
	maxItems     = 100
)

type Operation string

const (
	Definition       Operation = "definition"
	References       Operation = "references"
	Hover            Operation = "hover"
	DocumentSymbols  Operation = "document-symbols"
	WorkspaceSymbols Operation = "workspace-symbols"
	Diagnostics      Operation = "diagnostics"
)

type Request struct {
	Operation       Operation
	Path            string
	Line, Character int
	Query           string
}

type Position struct {
	Line      int `json:"line"`
	Character int `json:"character"`
}

type Range struct {
	Start Position `json:"start"`
	End   Position `json:"end"`
}

type Item struct {
	Path     string `json:"path,omitempty"`
	Range    *Range `json:"range,omitempty"`
	Name     string `json:"name,omitempty"`
	Kind     int    `json:"kind,omitempty"`
	Text     string `json:"text,omitempty"`
	Severity int    `json:"severity,omitempty"`
	Code     string `json:"code,omitempty"`
}

type Result struct {
	Items     []Item `json:"items"`
	Truncated bool   `json:"truncated,omitempty"`
}

var (
	ErrUnavailable = errors.New("TypeScript LSP unavailable: install typescript-language-server on PATH outside the workspace")
	errWorkspace   = errors.New("TypeScript LSP workspace moved or changed identity")
	errPath        = errors.New("TypeScript LSP requires a workspace-relative regular TypeScript or JavaScript file without links")
	errProtocol    = errors.New("TypeScript LSP returned an invalid or oversized protocol message")
)

type Client struct {
	root                      *os.Root
	workspace, launcher, path string
	secrets                   []string
	mu                        sync.Mutex
	closed                    bool
}

// Open resolves an installed launcher but does not start it. Call only after
// invocation-local developer opt-in: the language server is not OS-sandboxed.
func Open(workspace string, secrets ...string) (*Client, error) {
	abs, err := filepath.Abs(workspace)
	if err != nil {
		return nil, errWorkspace
	}
	path, err := filepath.EvalSymlinks(abs)
	if err != nil {
		return nil, errWorkspace
	}
	root, err := os.OpenRoot(path)
	if err != nil {
		return nil, errWorkspace
	}
	launcher, envPath := resolveLauncher(path, os.Getenv("PATH"), secrets)
	if launcher == "" {
		root.Close()
		return nil, ErrUnavailable
	}
	return &Client{root: root, workspace: path, launcher: launcher, path: envPath, secrets: append([]string(nil), secrets...)}, nil
}

// ProtectSecrets adds redaction for credentials rotated after this client opened.
func (c *Client) ProtectSecrets(secrets ...string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.secrets = append(c.secrets[:0], secrets...)
}

func (c *Client) Close() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed {
		return nil
	}
	c.closed = true
	return c.root.Close()
}

// Path lookup discards empty/relative entries and any lexical or resolved
// directory/candidate inside the checkout, including symlinks to local shims.
func resolveLauncher(workspace, rawPath string, secrets []string) (launcher, path string) {
	var directories []string
	seen := map[string]bool{}
	inside := func(path string) bool { return inCheckout(workspace, path) }
	for _, dir := range filepath.SplitList(rawPath) {
		if !filepath.IsAbs(dir) || inside(dir) {
			continue
		}
		resolved, err := filepath.EvalSymlinks(dir)
		if err != nil || inside(resolved) || seen[resolved] || strings.ContainsRune(resolved, ':') || textsafe.ContainsSecret(resolved, secrets...) {
			continue
		}
		if info, err := os.Stat(resolved); err != nil || !info.IsDir() || info.Mode().Perm()&0022 != 0 {
			continue
		}
		seen[resolved] = true
		// The installed launcher typically resolves node with /usr/bin/env.
		// Don't allow an otherwise external PATH entry to redirect that
		// interpreter back to a checkout-controlled executable.
		if node, err := filepath.EvalSymlinks(filepath.Join(resolved, "node")); err == nil && inside(node) {
			continue
		}
		directories = append(directories, resolved)
		if launcher != "" {
			continue
		}
		candidate, err := filepath.EvalSymlinks(filepath.Join(resolved, "typescript-language-server"))
		if err != nil || inside(candidate) || textsafe.ContainsSecret(candidate, secrets...) {
			continue
		}
		if info, err := os.Stat(candidate); err == nil && info.Mode().IsRegular() && info.Mode().Perm()&0111 != 0 && info.Mode().Perm()&0022 == 0 {
			launcher = candidate
		}
	}
	return launcher, strings.Join(directories, string(os.PathListSeparator))
}

func inCheckout(root, path string) bool {
	rel, err := filepath.Rel(root, filepath.Clean(path))
	if err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(os.PathSeparator)) {
		return true
	}
	// A case-insensitive filesystem may give the same directory a different
	// spelling; don't let that alias become a trusted PATH entry.
	info, err := os.Stat(root)
	if err != nil {
		return false
	}
	for path = filepath.Clean(path); ; path = filepath.Dir(path) {
		if candidate, err := os.Stat(path); err == nil && os.SameFile(info, candidate) {
			return true
		}
		if filepath.Dir(path) == path {
			return false
		}
	}
}

func (c *Client) selected() bool {
	p, err := filepath.EvalSymlinks(c.workspace)
	if err != nil || p != c.workspace {
		return false
	}
	a, err := c.root.Stat(".")
	if err != nil {
		return false
	}
	b, err := os.Stat(c.workspace)
	return err == nil && os.SameFile(a, b)
}

// Query uses a fresh protocol session over a current disk snapshot. In
// particular TSLS push diagnostics may omit a version, so reusing a server
// across edits would allow an earlier notification to look current.
func (c *Client) Query(ctx context.Context, request Request) (Result, error) {
	if !c.mu.TryLock() {
		return Result{}, errors.New("TypeScript LSP is busy")
	}
	defer c.mu.Unlock()
	if c.closed || !c.selected() {
		return Result{}, errWorkspace
	}
	ctx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()
	result, err := c.query(ctx, request)
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return Result{}, errors.New("TypeScript LSP query timed out")
	}
	if ctx.Err() != nil {
		return Result{}, errors.New("TypeScript LSP query cancelled")
	}
	if !c.selected() {
		return Result{}, errWorkspace
	}
	return result, err
}

func (c *Client) query(ctx context.Context, request Request) (Result, error) {
	var docs []document
	var truncated bool
	switch request.Operation {
	case Definition, References, Hover, DocumentSymbols, Diagnostics:
		if textsafe.ContainsSecret(request.Path, c.secrets...) {
			return Result{}, errPath
		}
		doc, err := c.document(request.Path)
		if err != nil {
			return Result{}, err
		}
		if request.Operation == Definition || request.Operation == References || request.Operation == Hover {
			if !validPosition(doc.text, request.Line, request.Character) {
				return Result{}, errors.New("TypeScript LSP position must be a zero-based UTF-16 position within the file")
			}
		}
		docs = []document{doc}
	case WorkspaceSymbols:
		if len(request.Query) > 256 || !utf8.ValidString(request.Query) || strings.IndexFunc(request.Query, func(r rune) bool { return !unicode.IsPrint(r) }) >= 0 || textsafe.ContainsSecret(request.Query, c.secrets...) {
			return Result{}, errors.New("invalid TypeScript LSP workspace symbol query")
		}
		docs, truncated = c.seedDocuments(ctx)
	default:
		return Result{}, errors.New("unknown TypeScript LSP operation")
	}
	if ctx.Err() != nil {
		return Result{}, ctx.Err()
	}
	if !c.selected() {
		return Result{}, errWorkspace
	}
	launcher, err := filepath.EvalSymlinks(c.launcher)
	if err != nil || launcher != c.launcher || inCheckout(c.workspace, launcher) || textsafe.ContainsSecret(launcher, c.secrets...) || textsafe.ContainsSecret(c.path, c.secrets...) {
		return Result{}, ErrUnavailable
	}
	p, err := startTransport(ctx, c.workspace, launcher, c.path)
	if err != nil {
		return Result{}, err
	}
	defer p.close()
	rootURI := fileURI(c.workspace)
	params := map[string]any{
		"processId": os.Getpid(), "rootUri": rootURI, "rootPath": c.workspace,
		"workspaceFolders": []map[string]string{{"uri": rootURI, "name": filepath.Base(c.workspace)}},
		"capabilities": map[string]any{
			"general": map[string]any{"positionEncodings": []string{"utf-16"}},
			"textDocument": map[string]any{
				"documentSymbol":     map[string]any{"hierarchicalDocumentSymbolSupport": true},
				"publishDiagnostics": map[string]any{"versionSupport": true},
			},
		},
		"initializationOptions": map[string]any{"disableAutomaticTypingAcquisition": true, "tsserver": map[string]string{"useSyntaxServer": "never"}},
	}
	if err := p.send(ctx, 1, "initialize", params); err != nil {
		return Result{}, err
	}
	init, err := p.response(ctx, 1)
	if err != nil {
		return Result{}, err
	}
	var capabilities struct {
		Capabilities *struct {
			PositionEncoding       string                      `json:"positionEncoding"`
			ExecuteCommandProvider struct{ Commands []string } `json:"executeCommandProvider"`
		} `json:"capabilities"`
	}
	if json.Unmarshal(init, &capabilities) != nil || capabilities.Capabilities == nil || (capabilities.Capabilities.PositionEncoding != "" && capabilities.Capabilities.PositionEncoding != "utf-16") {
		return Result{}, errProtocol
	}
	if err := p.send(ctx, 0, "initialized", struct{}{}); err != nil {
		return Result{}, err
	}
	for _, doc := range docs {
		if err := p.send(ctx, 0, "textDocument/didOpen", map[string]any{"textDocument": map[string]any{
			"uri": doc.uri, "languageId": doc.language, "version": 1, "text": doc.text,
		}}); err != nil {
			return Result{}, err
		}
	}
	result := Result{Items: []Item{}, Truncated: truncated}
	if request.Operation == Diagnostics && !slices.Contains(capabilities.Capabilities.ExecuteCommandProvider.Commands, diagnosticCommand) {
		return Result{}, errors.New("TypeScript LSP diagnostics unavailable: server has no synchronous diagnostics bridge")
	}
	// TSLS can answer immediately after didOpen while its configured project
	// is still loading, yielding empty or local-only results. A publication
	// confirms it has processed opens; it does not prove analysis completed.
	if err := p.awaitOpenedDocuments(ctx, docs); err != nil {
		return Result{}, err
	}
	if request.Operation == Diagnostics {
		err = c.diagnostics(ctx, p, docs[0], &result)
	} else {
		err = c.navigation(ctx, p, request, docs, &result)
	}
	if err != nil {
		return Result{}, err
	}
	return result, nil
}

func fileURI(path string) string {
	return (&url.URL{Scheme: "file", Path: filepath.ToSlash(path)}).String()
}

type document struct{ uri, language, text string }

func language(path string) string {
	switch filepath.Ext(path) {
	case ".ts", ".mts", ".cts":
		return "typescript"
	case ".tsx":
		return "typescriptreact"
	case ".js", ".mjs", ".cjs":
		return "javascript"
	case ".jsx":
		return "javascriptreact"
	}
	return ""
}

func validPath(path string) bool {
	if path == "." || len(path) > 4096 || !fs.ValidPath(path) || !filepath.IsLocal(path) || strings.ContainsAny(path, "\\:") || strings.IndexFunc(path, func(r rune) bool { return !unicode.IsPrint(r) }) >= 0 {
		return false
	}
	for _, part := range strings.Split(path, "/") {
		name := strings.TrimRight(part, ". ")
		if strings.TrimSpace(part) != part || strings.EqualFold(name, ".git") || strings.EqualFold(name, "git~1") {
			return false
		}
	}
	return true
}

func (c *Client) regular(path string) (*os.File, error) {
	if !validPath(path) {
		return nil, errPath
	}
	parts := strings.Split(path, "/")
	var prefix string
	var info os.FileInfo
	for i, part := range parts {
		prefix = filepath.Join(prefix, part)
		var err error
		info, err = c.root.Lstat(prefix)
		if err != nil || (i < len(parts)-1 && !info.IsDir()) {
			return nil, errPath
		}
		if git, err := c.root.Lstat(filepath.Join(filepath.Dir(prefix), ".git")); err == nil && os.SameFile(info, git) {
			return nil, errPath
		}
	}
	if !info.Mode().IsRegular() {
		return nil, errPath
	}
	f, err := c.root.OpenFile(path, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, errPath
	}
	opened, err := f.Stat()
	if err != nil || !opened.Mode().IsRegular() || !os.SameFile(info, opened) || opened.Sys().(*syscall.Stat_t).Nlink != 1 {
		f.Close()
		return nil, errPath
	}
	return f, nil
}

func (c *Client) document(path string) (document, error) {
	lang := language(path)
	if lang == "" || textsafe.ContainsSecret(path, c.secrets...) {
		return document{}, errPath
	}
	f, err := c.regular(path)
	if err != nil {
		return document{}, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, maxDocument+1))
	if err != nil || len(data) > maxDocument || !utf8.Valid(data) || strings.ContainsRune(string(data), 0) {
		return document{}, errors.New("TypeScript LSP requires a UTF-8 text file no larger than 512 KiB")
	}
	if textsafe.ContainsSecret(string(data), c.secrets...) {
		return document{}, errors.New("TypeScript LSP cannot send a document containing a configured credential")
	}
	return document{fileURI(filepath.Join(c.workspace, path)), lang, string(data)}, nil
}

func validPosition(text string, line, character int) bool {
	if line < 0 || character < 0 {
		return false
	}
	for i := 0; i < line; i++ {
		end := strings.IndexAny(text, "\r\n")
		if end < 0 {
			return false
		}
		if text[end] == '\r' && end+1 < len(text) && text[end+1] == '\n' {
			end++
		}
		text = text[end+1:]
	}
	if end := strings.IndexAny(text, "\r\n"); end >= 0 {
		text = text[:end]
	}
	n := 0
	for _, r := range text {
		if n == character {
			return true
		}
		n++
		if r > 0xffff {
			n++
		}
		if n > character {
			return false
		}
	}
	return n == character
}
