package broker

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"unicode/utf8"

	"thrasymedes/internal/agent"
)

const editTool = "edit_file"

const (
	editLimit   = 8192
	reviewLimit = 24 * 1024
)

func editDefinition() agent.Tool {
	return agent.Tool{
		Name: editTool, Description: "Replace an existing regular UTF-8 workspace file with the supplied complete content, subject to explicit approval. Both versions are limited to 8192 bytes and the entire review must fit.",
		Schema: map[string]any{
			"type": "object", "required": []string{"path", "content"}, "additionalProperties": false,
			"properties": map[string]any{
				"path": map[string]any{"type": "string"}, "content": map[string]any{"type": "string"},
			},
		},
	}
}

type edit struct {
	path, before, after string
	file, parent        os.FileInfo
}

func (b *Workspace) prepareEdit(args string) (agent.Action, agent.ToolResult) {
	fail := func(message string) (agent.Action, agent.ToolResult) {
		return agent.Action{}, agent.ToolResult{Error: message}
	}
	fields, err := stringArgs(args, "path", "content")
	if err != nil {
		return fail("invalid edit_file arguments: expected a string path and complete replacement content")
	}
	path, after := fields["path"], fields["content"]
	if !reviewableText(after) {
		return fail("edit_file requires complete UTF-8 text of at most 8192 bytes")
	}
	parent, name, err := b.checkedParent(path)
	if err != nil {
		return fail(err.Error())
	}
	defer parent.Close()
	before, fileInfo, parentInfo, err := readPreimage(parent, name)
	if err != nil {
		return fail(err.Error())
	}
	if b.secret != "" && (strings.Contains(path, b.secret) || strings.Contains(before, b.secret) || strings.Contains(after, b.secret)) {
		return fail("cannot review a file or proposal containing the configured credential")
	}
	if before == after {
		return agent.Action{}, agent.ToolResult{Content: "file already has the requested content; no edit applied"}
	}
	proposal := edit{path: path, before: before, after: after, file: fileInfo, parent: parentInfo}
	review := fmt.Sprintf("\nEdit %s in workspace %s (complete replacement; quoted bytes)\n- %s\n+ %s",
		strconv.QuoteToASCII(path), strconv.QuoteToASCII(b.workspace.Name()), strconv.QuoteToASCII(before), strconv.QuoteToASCII(after))
	if len(review) > reviewLimit {
		return fail("edit review exceeds the display limit; no change applied")
	}
	return agent.Action{Review: review, Run: func(ctx context.Context, start func() error) (agent.ToolResult, error) {
		return b.applyEdit(ctx, proposal, start)
	}}, agent.ToolResult{}
}

func reviewableText(text string) bool {
	return len(text) <= editLimit && utf8.ValidString(text) && !strings.ContainsRune(text, 0)
}

func readPreimage(parent *os.Root, name string) (string, os.FileInfo, os.FileInfo, error) {
	parentInfo, err := parent.Stat(".")
	if err != nil {
		return "", nil, nil, errors.New("could not stat edit directory")
	}
	f, info, err := openRegular(parent, name)
	if err != nil {
		return "", nil, nil, err
	}
	defer f.Close()
	if info.Mode()&(os.ModeSetuid|os.ModeSetgid|os.ModeSticky) != 0 {
		return "", nil, nil, errors.New("edit_file excludes special file permissions")
	}
	data, err := io.ReadAll(io.LimitReader(f, editLimit+1))
	if err != nil || !reviewableText(string(data)) {
		return "", nil, nil, errors.New("edit_file requires a readable UTF-8 file of at most 8192 bytes")
	}
	return string(data), info, parentInfo, nil
}

// Reopen from the selected root, then compare identity, mode and all bytes;
// equal size and timestamps (or an identical replacement) aren't approval.
func (b *Workspace) currentEdit(e edit) *os.Root {
	rootInfo, err := b.workspace.Stat(".")
	if err != nil {
		return nil
	}
	selected, err := os.Lstat(b.workspace.Name())
	if err != nil || !selected.IsDir() || !os.SameFile(selected, rootInfo) {
		return nil
	}
	parent, name, err := b.checkedParent(e.path)
	if err != nil {
		return nil
	}
	before, fileInfo, parentInfo, err := readPreimage(parent, name)
	if err != nil || !os.SameFile(fileInfo, e.file) || !os.SameFile(parentInfo, e.parent) ||
		fileInfo.Mode() != e.file.Mode() || before != e.before {
		parent.Close()
		return nil
	}
	return parent
}

func (b *Workspace) applyEdit(ctx context.Context, e edit, start func() error) (agent.ToolResult, error) {
	fail := func(message string) (agent.ToolResult, error) { return agent.ToolResult{Error: message}, nil }
	const stale = "edit is stale: the reviewed workspace path, identity, mode or contents changed"
	parent := b.currentEdit(e)
	if parent == nil {
		return fail(stale)
	}
	defer parent.Close()
	if ctx.Err() != nil {
		return fail("turn stopped before edit")
	}
	if err := start(); err != nil {
		return agent.ToolResult{}, err
	}
	if ctx.Err() != nil {
		return fail("turn stopped before staging edit")
	}
	temp := ".thras-edit-" + rand.Text()
	f, err := parent.OpenFile(temp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return fail("could not stage the approved edit")
	}
	defer parent.Remove(temp)
	_, writeErr := f.WriteString(e.after)
	modeErr := f.Chmod(e.file.Mode().Perm())
	syncErr := f.Sync()
	closeErr := f.Close()
	if writeErr != nil || modeErr != nil || syncErr != nil || closeErr != nil {
		return fail("could not write the staged edit")
	}
	current := b.currentEdit(e)
	if current == nil {
		return fail(stale)
	}
	defer current.Close()
	if ctx.Err() != nil {
		return fail("turn stopped before publishing edit")
	}
	// Rename publishes in one operation, but is not compare-and-swap. Use
	// both paths from the selected root rather than a possibly moved parent.
	if err := b.workspace.Rename(filepath.Join(filepath.Dir(e.path), temp), e.path); err != nil {
		return fail("could not publish the approved edit")
	}
	return agent.ToolResult{Content: "approved edit applied"}, nil
}
