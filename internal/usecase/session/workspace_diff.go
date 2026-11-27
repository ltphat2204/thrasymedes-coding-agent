package session

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"sort"
	"strings"
	"unicode"

	values "thrasymedes/internal/domain/session"
)

// PatchRenderer renders only the two supplied journal snapshots, never the live
// working tree or index. The adapter uses context-free hunks (-U0).
type PatchRenderer func(context.Context, io.Writer, string, string, string) error

// WriteCheckpointDiff attributes only uninterrupted recorded transitions. Live
// contents cannot turn an edit into an attributed change (or vice versa).
func WriteCheckpointDiff(ctx context.Context, w io.Writer, checkpoints []values.Checkpoint, render PatchRenderer, terminalSafe bool) error {
	if render == nil {
		return errors.New("workspace patch renderer is required")
	}
	paths := values.WorkspaceChanges(checkpoints)
	names := make([]string, 0, len(paths))
	for path := range paths {
		names = append(names, path)
	}
	sort.Strings(names)
	for _, path := range names {
		p := paths[path]
		if p.Problem != "" {
			if _, err := fmt.Fprintf(w, "%q: %s; excluded from agent-only diff\n", path, p.Problem); err != nil {
				return err
			}
		} else if before, after := p.First.Edit.Before.Bytes, p.Latest.Edit.After.Bytes; before != after {
			if !terminalSafe {
				if err := render(ctx, w, path, before, after); err != nil {
					return err
				}
				continue
			}
			var patch bytes.Buffer
			if err := render(ctx, &patch, path, before, after); err != nil {
				return err
			}
			safe := strings.Map(func(r rune) rune {
				if r != '\n' && r != '\t' && !unicode.IsPrint(r) {
					return '�'
				}
				return r
			}, patch.String())
			if _, err := io.WriteString(w, safe); err != nil {
				return err
			}
		}
	}
	return nil
}
