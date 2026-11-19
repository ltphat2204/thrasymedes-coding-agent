// Package broker validates and executes workspace tool requests.
package broker

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"unicode/utf8"

	"thrasymedes/internal/agent"
)

const readLimit = 8192

const readTool = "read_file"

type ReadOnly struct {
	workspace *os.Root
	secret    string
}

func Open(workspace, secret string) (*ReadOnly, error) {
	for _, part := range strings.Split(filepath.ToSlash(workspace), "/") {
		if gitName(part) {
			return nil, errors.New("Git metadata cannot be used as a workspace")
		}
	}
	root, err := os.OpenRoot(workspace)
	if err != nil {
		return nil, errors.New("could not open the workspace")
	}
	if isGitDirectory(root) || hasGitAncestor(workspace) {
		root.Close()
		return nil, errors.New("Git metadata cannot be used as a workspace")
	}
	return &ReadOnly{workspace: root, secret: secret}, nil
}

func (b *ReadOnly) Close() error { return b.workspace.Close() }

func (b *ReadOnly) Tools() []agent.Tool {
	return []agent.Tool{{
		Name: readTool, Description: "Read up to 8192 bytes from a regular UTF-8 file at a workspace-relative path. Git metadata and links are excluded.",
		Schema: map[string]any{
			"type": "object", "required": []string{"path"}, "additionalProperties": false,
			"properties": map[string]any{"path": map[string]any{"type": "string"}},
		},
	}}
}

func (b *ReadOnly) Execute(ctx context.Context, call agent.Call) agent.ToolResult {
	fail := func(err string) agent.ToolResult { return agent.ToolResult{Error: err} }
	if ctx.Err() != nil {
		return fail("turn stopped before read")
	}
	if call.Name != readTool {
		return fail("unknown tool; only read_file is available")
	}
	path, err := readPath(call.Arguments)
	if err != nil {
		return fail(err.Error())
	}
	f, err := b.openFile(path)
	if err != nil {
		return fail(err.Error())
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
	content := string(data)
	if b.secret != "" {
		content = strings.ReplaceAll(content, b.secret, "[REDACTED]")
	}
	if len(content) > readLimit {
		content = content[:readLimit]
		for !utf8.ValidString(content) {
			content = content[:len(content)-1]
		}
		truncated = true
	}
	return agent.ToolResult{Content: content, Truncated: truncated}
}

func readPath(args string) (string, error) {
	invalid := errors.New("invalid read_file arguments: expected exactly one string path")
	d := json.NewDecoder(strings.NewReader(args))
	if token, err := d.Token(); err != nil || token != json.Delim('{') {
		return "", invalid
	}
	if token, err := d.Token(); err != nil || token != "path" {
		return "", invalid
	}
	var path string
	if err := d.Decode(&path); err != nil || d.More() {
		return "", invalid
	}
	if token, err := d.Token(); err != nil || token != json.Delim('}') {
		return "", invalid
	}
	if _, err := d.Token(); err != io.EOF {
		return "", invalid
	}
	if path == "." || len(path) > 4096 || !fs.ValidPath(path) || !filepath.IsLocal(path) || strings.ContainsAny(path, "\\:\x00") {
		return "", errors.New("path must be relative to the workspace without traversal")
	}
	return path, nil
}

func gitName(part string) bool {
	name := strings.TrimRight(part, ". ")
	return strings.EqualFold(name, ".git") || strings.EqualFold(name, "git~1")
}

func (b *ReadOnly) openFile(path string) (*os.File, error) {
	root := b.workspace
	defer func() {
		if root != b.workspace {
			root.Close()
		}
	}()
	parts := strings.Split(path, "/")
	for i, part := range parts {
		if gitName(part) {
			return nil, errors.New("Git metadata is excluded from workspace reads")
		}
		info, err := root.Lstat(part)
		if err != nil {
			return nil, errors.New("workspace path is not readable")
		}
		// Match native filesystem aliases as well as the canonical spelling.
		if git, err := root.Lstat(".git"); err == nil && os.SameFile(info, git) {
			return nil, errors.New("Git metadata is excluded from workspace reads")
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return nil, errors.New("symbolic links are excluded from workspace reads")
		}
		if i == len(parts)-1 {
			if !info.Mode().IsRegular() {
				return nil, errors.New("read_file requires a regular file")
			}
			// No follow for the final component; nonblocking open also prevents
			// a file replaced by a FIFO after Lstat from stalling cancellation.
			file, err := root.OpenFile(part, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
			if err != nil {
				return nil, errors.New("could not open workspace file")
			}
			opened, err := file.Stat()
			if err != nil || !os.SameFile(info, opened) || !opened.Mode().IsRegular() || opened.Sys().(*syscall.Stat_t).Nlink != 1 {
				file.Close()
				return nil, errors.New("read_file requires an unchanged regular file without hard links")
			}
			return file, nil
		}
		if !info.IsDir() {
			return nil, errors.New("workspace path must descend through directories")
		}
		child, err := root.OpenRoot(part)
		if err != nil {
			return nil, errors.New("could not open workspace directory")
		}
		opened, err := child.Stat(".")
		if err != nil || !os.SameFile(info, opened) {
			child.Close()
			return nil, errors.New("workspace directory changed during read")
		}
		if root != b.workspace {
			root.Close()
		}
		root = child
		if isGitDirectory(root) {
			return nil, errors.New("Git metadata is excluded from workspace reads")
		}
	}
	return nil, errors.New("workspace file required")
}

// A gitfile can point to a metadata directory with an arbitrary name. Also
// recognize bare repositories and linked-worktree metadata without following
// any gitfile pointers, which may lead outside the workspace.
func isGitDirectory(root *os.Root) bool {
	entry := func(name string, mode fs.FileMode) bool {
		info, err := root.Lstat(name)
		return err == nil && (info.Mode().Type() == mode || info.Mode()&os.ModeSymlink != 0)
	}
	return entry("HEAD", 0) && ((entry("objects", os.ModeDir) && entry("refs", os.ModeDir)) ||
		(entry("commondir", 0) && entry("gitdir", 0)))
}

func hasGitAncestor(workspace string) bool {
	for path := workspace; filepath.Dir(path) != path; {
		path = filepath.Dir(path)
		root, err := os.OpenRoot(path)
		if err != nil {
			continue
		}
		metadata := isGitDirectory(root)
		root.Close()
		if metadata {
			return true
		}
	}
	return false
}
