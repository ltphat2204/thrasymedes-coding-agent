// Package broker validates and executes workspace tool requests.
package broker

import (
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"thrasymedes/internal/domain/textsafe"
	"thrasymedes/internal/infrastructure/codeintel"
	"thrasymedes/internal/infrastructure/session"
	"thrasymedes/internal/usecase/agent"
)

const readLimit = 8192

const readTool = "read_file"

type Workspace struct {
	parentPolicy   *Workspace
	writePaths     map[string]bool
	writerLease    bool
	childBudget    *int
	workspace      *os.Root
	secrets        []string
	check          projectCheck
	log            *session.Log
	codeExecutable string
	lsp            *codeintel.Client
	managed        *session.Header
	gitBacked      bool
	editBoundary   func(path, digest string) bool
	pinnedReview   bool
	hooks          agent.Hooks
	docs           *docsFetcher
	mcp            *MCP
}

func Open(workspace, checkConfig string, secrets ...string) (*Workspace, error) {
	return openWorkspace(workspace, checkConfig, nil, secrets...)
}

// OpenForSession is the only broker entry point that can open a managed worktree.
func OpenForSession(workspace, checkConfig string, saved session.Header, secrets ...string) (*Workspace, error) {
	return openWorkspace(workspace, checkConfig, &saved, secrets...)
}

func openWorkspace(workspace, checkConfig string, saved *session.Header, secrets ...string) (*Workspace, error) {
	check, err := parseCheck(workspace, checkConfig, secrets)
	if err != nil {
		return nil, err
	}
	for _, part := range strings.Split(filepath.ToSlash(workspace), "/") {
		if gitName(part) {
			return nil, errors.New("Git metadata cannot be used as a workspace")
		}
	}
	root, err := os.OpenRoot(workspace)
	if err != nil {
		return nil, errors.New("could not open the workspace")
	}
	var managed *session.Header
	if saved != nil {
		if err := session.VerifyWorkspace(root, *saved); err != nil {
			root.Close()
			return nil, err
		}
		if saved.WorkspaceMode == session.WorkspaceWorktree {
			registration := *saved.ManagedWorktree
			saved.ManagedWorktree = &registration
			managed = saved
		}
	}
	if (managed == nil && unsupportedGit(root)) || hasGitAncestor(workspace) {
		root.Close()
		return nil, errors.New("select a plain workspace or conventional Git checkout, not Git metadata or a linked checkout")
	}
	return &Workspace{workspace: root, secrets: secrets, check: check, managed: managed, gitBacked: managed != nil || (saved != nil && saved.GitBacked) || gitMetadataPresent(root)}, nil
}

func (b *Workspace) Close() error {
	if b.lsp != nil {
		return errors.Join(b.lsp.Close(), b.workspace.Close())
	}
	return b.workspace.Close()
}

// SetEditBoundary installs the current task's pre-approval safety check.
func (b *Workspace) SetEditBoundary(boundary func(path, digest string) bool) {
	b.editBoundary = boundary
}

func (b *Workspace) Identity() (os.FileInfo, error) { return b.workspace.Stat(".") }

func (b *Workspace) Tools() []agent.Tool {
	tools := []agent.Tool{{
		Name: readTool, Description: "Read up to 8192 bytes from a regular UTF-8 file at a workspace-relative path. Git metadata and links are excluded.",
		Schema: map[string]any{
			"type": "object", "required": []string{"path"}, "additionalProperties": false,
			"properties": map[string]any{"path": map[string]any{"type": "string"}},
		},
	}, editDefinition(), directoryDefinition()}
	if b.log != nil {
		tools = append(tools, evidenceDefinition())
	}
	if b.HasProjectChecks() {
		tools = append(tools, b.CheckDefinition())
	}
	if b.codeExecutable != "" {
		tools = append(tools, codeDefinition())
	}
	if b.lsp != nil {
		tools = append(tools, lspTools()...)
	}
	if b.docs != nil {
		tools = append(tools, docsDefinition())
	}
	if b.mcp != nil {
		tools = append(tools, b.mcp.Tools()...)
	}
	return slices.DeleteFunc(tools, func(tool agent.Tool) bool { return b.toolRefusal(tool.Name, false) != "" })
}

func (b *Workspace) read(args string, suggestDiscovery bool) agent.ToolResult {
	fail := func(err string) agent.ToolResult { return agent.ToolResult{Error: err} }
	fields, err := stringArgs(args, "path")
	if err != nil {
		return fail("invalid read_file arguments: expected one string path")
	}
	return b.readText(fields["path"], false, suggestDiscovery)
}

// PinReviewArtifact is used by the harness before any reviewer tool calls.
// Do not silently redact or truncate an artifact that will be fingerprinted.
func (b *Workspace) PinReviewArtifact(path string) agent.ToolResult {
	return b.readText(path, true, false)
}

func (b *Workspace) RestrictToPinnedReview() { b.pinnedReview = true }

func (b *Workspace) readText(path string, pin, suggestDiscovery bool) agent.ToolResult {
	fail := func(err string) agent.ToolResult { return agent.ToolResult{Error: err} }
	pathError := func(err error) agent.ToolResult {
		if err == missingWorkspacePath && suggestDiscovery {
			return fail("workspace path is not accessible; use list_directory to find the source")
		}
		return fail(err.Error())
	}
	parent, name, err := b.checkedParent(path)
	if err != nil {
		return pathError(err)
	}
	defer parent.Close()
	f, _, err := openRegular(parent, name)
	if err != nil {
		return pathError(err)
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, readLimit+1))
	if err != nil {
		return fail("could not read workspace file")
	}
	truncated := len(data) > readLimit
	if truncated {
		data = data[:readLimit]
		// A partial rune at the read limit is not a binary-file error.
		for n := len(data) - 1; n >= max(0, len(data)-utf8.UTFMax+1); n-- {
			if utf8.RuneStart(data[n]) {
				if !utf8.FullRune(data[n:]) {
					data = data[:n]
				}
				break
			}
		}
	}
	if !utf8.Valid(data) || strings.IndexByte(string(data), 0) >= 0 {
		return fail("read_file requires a UTF-8 text file")
	}
	if pin {
		if truncated || textsafe.ContainsSecret(path, b.secrets...) || textsafe.ContainsSecret(string(data), b.secrets...) {
			return fail("review artifact is too large or contains private credential data")
		}
		return agent.ToolResult{Content: string(data)}
	}
	content, capped := textsafe.CapUTF8(textsafe.Redact(string(data), b.secrets...), readLimit)
	return agent.ToolResult{Content: content, Truncated: truncated || capped}
}

// Decode only the declared string fields, without accepting duplicates, null,
// trailing data, or encoding/json's substitutions for malformed Unicode.
func stringArgs(args string, names ...string) (map[string]string, error) {
	invalid := errors.New("invalid tool arguments")
	if !utf8.ValidString(args) {
		return nil, invalid
	}
	d := json.NewDecoder(strings.NewReader(args))
	if token, err := d.Token(); err != nil || token != json.Delim('{') {
		return nil, invalid
	}
	fields := make(map[string]string, len(names))
	for range names {
		key, err := d.Token()
		name, ok := key.(string)
		if err != nil || !ok || !slices.Contains(names, name) {
			return nil, invalid
		}
		if _, exists := fields[name]; exists {
			return nil, invalid
		}
		token, err := d.Token()
		value, ok := token.(string)
		if err != nil || !ok || strings.ContainsRune(value, utf8.RuneError) {
			return nil, invalid
		}
		fields[name] = value
	}
	if token, err := d.Token(); err != nil || token != json.Delim('}') {
		return nil, invalid
	}
	if _, err := d.Token(); err != io.EOF {
		return nil, invalid
	}
	return fields, nil
}

func validPath(path string) bool {
	if path == "." || len(path) > 4096 || !fs.ValidPath(path) || !filepath.IsLocal(path) ||
		strings.ContainsAny(path, "\\:") || strings.IndexFunc(path, func(r rune) bool { return !unicode.IsPrint(r) }) >= 0 {
		return false
	}
	for _, part := range strings.Split(path, "/") {
		if strings.TrimSpace(part) != part {
			return false
		}
	}
	return true
}
