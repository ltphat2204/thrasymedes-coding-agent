package sessionruntime

import (
	values "thrasymedes/internal/domain/session"
	"thrasymedes/internal/infrastructure/session"
	"thrasymedes/internal/usecase/delegation"
	core "thrasymedes/internal/usecase/session"
)

// DelegationDependencies selects only read-side capabilities. Reuse session
// identity verification, including managed-worktree registration checks.
func DelegationDependencies() delegation.Dependencies {
	identity := Dependencies()
	return delegation.Dependencies{
		CanonicalWorkspace: identity.CanonicalWorkspace,
		InspectWorkspace:   identity.InspectWorkspace,
		VerifyWorkspace:    identity.VerifyWorkspace,
		Inspect: func(id string, selected core.WorkspaceIdentity) (values.Header, delegation.Report, error) {
			info, err := identityInfo(selected)
			if err != nil {
				return values.Header{}, delegation.Report{}, err
			}
			return session.InspectDelegationStatus(id, info)
		},
	}
}
