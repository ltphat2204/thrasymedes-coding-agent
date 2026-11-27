package sessionruntime

import (
	"errors"
	core "thrasymedes/internal/usecase/session"
)

// BindDelegation connects a coherent adapter pair. Policy and lease lifetime
// are selected inward; secure paths and physical enforcement stay in broker.
func (w *Workspace) BindDelegation(parent core.Workspace, paths []string, budget *int) error {
	p, ok := parent.(*Workspace)
	if !ok {
		return errors.New("incompatible workspace scope adapter")
	}
	return w.Workspace.RestrictDelegation(p.Workspace, paths, budget)
}
