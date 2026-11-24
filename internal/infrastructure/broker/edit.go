package broker

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"unicode/utf8"

	"thrasymedes/internal/domain/textsafe"
	"thrasymedes/internal/infrastructure/session"
	"thrasymedes/internal/usecase/agent"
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

func (b *Workspace) prepareEdit(args string) (agent.PreparedAction, agent.ToolResult) {
	fail := func(message string) (agent.PreparedAction, agent.ToolResult) {
		return agent.PreparedAction{}, agent.ToolResult{Error: message}
	}
	fields, err := stringArgs(args, "path", "content")
	if err != nil {
		return fail("invalid edit_file arguments: expected a string path and complete replacement content")
	}
	path, after := fields["path"], fields["content"]
	if b.parentPolicy != nil && (!b.writerLease || !b.writePaths[path]) {
		return fail("edit denied: file is outside delegated write scope")
	}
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
	if textsafe.ContainsSecret(path, b.secrets...) || textsafe.ContainsSecret(before, b.secrets...) || textsafe.ContainsSecret(after, b.secrets...) {
		return fail("cannot review a file or proposal containing the configured credential")
	}
	if before == after {
		return agent.PreparedAction{}, agent.ToolResult{Content: "file already has the requested content; no edit applied"}
	}
	proposal := edit{path: path, before: before, after: after, file: fileInfo, parent: parentInfo}
	review := fmt.Sprintf("\nEdit %s in workspace %s (complete replacement; quoted bytes)\n- %s\n+ %s",
		strconv.QuoteToASCII(path), strconv.QuoteToASCII(b.workspace.Name()), strconv.QuoteToASCII(before), strconv.QuoteToASCII(after))
	if len(review) > reviewLimit {
		return fail("edit review exceeds the display limit; no change applied")
	}
	if b.editBoundary != nil {
		digest := fmt.Sprintf("%x", sha256.Sum256([]byte(review)))
		if b.editBoundary(path, digest) {
			if b.parentPolicy != nil {
				return fail("sensitive edit denied: use the parent's workflow safety gate")
			}
			return agent.PreparedAction{Paused: true}, agent.ToolResult{Error: "edit paused by the workflow safety boundary; no file was changed"}
		}
	}
	title := "Edit file"
	if b.parentPolicy != nil {
		title = "Delegated edit by " + b.log.ID
		review = "\n" + title + review
	}
	return agent.PreparedAction{Title: title, Review: review, Lock: b.lockMutations, Run: func(ctx context.Context, start func() (string, error)) (agent.ToolResult, error) {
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
	if !b.workspaceStillSelected() {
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

// MatchesReviewedEdit verifies that the live file still has the reviewed postimage.
func (b *Workspace) MatchesReviewedEdit(e session.Transition) bool {
	if !b.workspaceStillSelected() {
		return false
	}
	parent, name, err := b.checkedParent(e.Path)
	if err != nil {
		return false
	}
	defer parent.Close()
	content, info, parentInfo, err := readPreimage(parent, name)
	return err == nil && session.IdentifyFile(parentInfo) == e.Parent && session.Snapshot(content, info.Mode().Perm(), info) == e.After
}

const staleEdit = "edit is stale: the reviewed workspace path, identity, mode or contents changed"

func (b *Workspace) applyEdit(ctx context.Context, e edit, start func() (string, error)) (agent.ToolResult, error) {
	parent := b.currentEdit(e)
	if parent == nil {
		return agent.ToolResult{Error: staleEdit}, nil
	}
	defer parent.Close()
	staged, err := b.stagedBaseline(ctx, e.path)
	if err != nil {
		return agent.ToolResult{Error: err.Error()}, nil
	}
	if ctx.Err() != nil {
		return agent.ToolResult{Error: "turn stopped before edit"}, nil
	}
	id, err := start()
	if err != nil {
		return agent.ToolResult{}, err
	}
	problem, err := b.publish(ctx, parent, e, e.file.Mode().Perm(), func(change session.Transition) error {
		change.Staged = staged
		if b.log == nil {
			return errors.New("approved edit requires a private session journal")
		}
		return b.log.RecordEdit(id, change)
	})
	if problem != "" || err != nil {
		return agent.ToolResult{Error: problem}, err
	}
	return agent.ToolResult{Content: "approved edit applied"}, nil
}

// A refusal guarantees no publication; a persistence error after rename leaves
// the durable intent unresolved. The caller holds the workspace mutation lock.
func (b *Workspace) publish(ctx context.Context, parent *os.Root, e edit, mode os.FileMode, intent func(session.Transition) error) (refusal string, persistence error) {
	if ctx.Err() != nil {
		return "stopped before staging edit", nil
	}
	temp := ".thras-edit-" + rand.Text()
	f, err := parent.OpenFile(temp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return "could not stage the approved edit", nil
	}
	defer parent.Remove(temp)
	_, writeErr := f.WriteString(e.after)
	modeErr := f.Chmod(mode)
	syncErr := f.Sync()
	info, statErr := f.Stat()
	closeErr := f.Close()
	if writeErr != nil || modeErr != nil || syncErr != nil || statErr != nil || closeErr != nil {
		return "could not write the staged edit", nil
	}
	change := session.Transition{Path: e.path, Parent: session.IdentifyFile(e.parent),
		Before: session.Snapshot(e.before, e.file.Mode().Perm(), e.file), After: session.Snapshot(e.after, mode, info)}
	if err := intent(change); err != nil {
		return "", err
	}
	dir, err := parent.Open(".")
	if err != nil {
		return "could not open directory for edit publication", nil
	}
	defer dir.Close()
	current := b.currentEdit(e)
	if current == nil {
		return staleEdit, nil
	}
	defer current.Close()
	contents, staged, _, err := readPreimage(current, temp)
	if err != nil || !os.SameFile(staged, info) || staged.Mode().Perm() != mode || contents != e.after {
		return "staged edit was replaced or modified", nil
	}
	if ctx.Err() != nil {
		return "stopped before publishing edit", nil
	}
	// Rename is atomic, but not compare-and-swap against external processes.
	if err := b.workspace.Rename(filepath.Join(filepath.Dir(e.path), temp), e.path); err != nil {
		return "could not publish the approved edit", nil
	}
	if dir.Sync() != nil {
		return "", errors.New("could not sync the workspace directory; edit outcome is unknown")
	}
	return "", nil
}
