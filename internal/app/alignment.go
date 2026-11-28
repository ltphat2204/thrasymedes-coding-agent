package app

import core "thrasymedes/internal/usecase/session"

const AlignmentGate = core.AlignmentGate

type AlignmentWait = core.AlignmentWait

func WorkspaceGate(workspace, id, kind, fingerprint, decision string, deps core.Dependencies) (core.Gate, error) {
	return core.WorkspaceGate(workspace, id, kind, fingerprint, decision, deps)
}
