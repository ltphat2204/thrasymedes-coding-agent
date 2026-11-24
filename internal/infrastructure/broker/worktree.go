package broker

import (
	"os"

	"thrasymedes/internal/infrastructure/session"
)

// Only the exact verified root may contain a gitfile. Keep the ordinary
// guard for every descendant and keep .git excluded at every depth.
func (b *Workspace) unsupportedPathRoot(root *os.Root) bool {
	if b.managed != nil {
		if info, err := root.Stat("."); err == nil {
			if selected, err := b.Identity(); err == nil && os.SameFile(info, selected) {
				return session.VerifyWorktree(b.workspace, *b.managed) != nil
			}
		}
	}
	return unsupportedGit(root)
}
