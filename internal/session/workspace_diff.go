package session

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"sort"
	"strconv"
	"strings"
	"unicode"
)

// WriteWorkspaceDiff attributes only uninterrupted recorded transitions. Live
// contents cannot turn an edit into an attributed change (or vice versa).
func WriteWorkspaceDiff(ctx context.Context, w io.Writer, checkpoints []Checkpoint) error {
	type pathChanges struct {
		first, last Transition
		status      string
	}
	paths := make(map[string]pathChanges)
	for _, cp := range checkpoints {
		p := paths[cp.Path]
		switch cp.Status {
		case "unknown", "undo unknown":
			p.status = "unknown outcome"
		case "completed":
			if p.first.Path == "" {
				p.first = cp.Edit
			} else if p.status == "" && (p.last.After != cp.Edit.Before || p.last.Parent != cp.Edit.Parent) {
				p.status = "ambiguous intervening changes"
			}
			p.last = cp.Edit
		default:
			continue
		}
		paths[cp.Path] = p
	}
	names := make([]string, 0, len(paths))
	for path := range paths {
		names = append(names, path)
	}
	sort.Strings(names)
	for _, path := range names {
		p := paths[path]
		if p.status != "" {
			if _, err := fmt.Fprintf(w, "%q: %s; excluded from agent-only diff\n", path, p.status); err != nil {
				return err
			}
		} else if p.first.Before.Bytes != p.last.After.Bytes {
			if err := writePatch(ctx, w, path, p.first.Before.Bytes, p.last.After.Bytes); err != nil {
				return err
			}
		}
	}
	return nil
}

func writePatch(ctx context.Context, w io.Writer, path, before, after string) error {
	var readers []*os.File
	var writers []*os.File
	for range 2 {
		r, s, err := os.Pipe()
		if err != nil {
			return err
		}
		defer r.Close()
		defer s.Close()
		readers = append(readers, r)
		writers = append(writers, s)
	}
	label := func(prefix string) string {
		name := prefix + path
		if strings.ContainsAny(name, " \t\"\\") || strings.IndexFunc(name, func(r rune) bool { return !unicode.IsPrint(r) }) >= 0 {
			return strconv.QuoteToASCII(name)
		}
		return name
	}
	// Context-free hunks do not display surrounding dirty baseline lines.
	cmd := exec.CommandContext(ctx, "/usr/bin/diff", "-a", "-U", "0", "-L", label("a/"), "-L", label("b/"), "/dev/fd/3", "/dev/fd/4")
	cmd.Env = []string{"LC_ALL=C"}
	cmd.ExtraFiles = readers
	var diff bytes.Buffer
	cmd.Stdout = &diff
	if err := cmd.Start(); err != nil {
		return errors.New("could not start the local diff utility")
	}
	for i, s := range []string{before, after} {
		_ = readers[i].Close()
		go func() { _, _ = io.WriteString(writers[i], s); _ = writers[i].Close() }()
	}
	if err := cmd.Wait(); err != nil {
		var exit *exec.ExitError
		if !errors.As(err, &exit) || exit.ExitCode() != 1 {
			return errors.New("could not render the agent-only diff")
		}
	}
	// Keep ordinary patch text intact without interpreting workspace terminal control sequences.
	safe := strings.Map(func(r rune) rune {
		if r != '\n' && r != '\t' && !unicode.IsPrint(r) {
			return '�'
		}
		return r
	}, diff.String())
	_, err := io.WriteString(w, safe)
	return err
}
