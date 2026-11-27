package sessionruntime

import (
	values "thrasymedes/internal/domain/session"
	"thrasymedes/internal/infrastructure/broker"
	"thrasymedes/internal/infrastructure/session"
	"thrasymedes/internal/usecase/lsp"
	core "thrasymedes/internal/usecase/session"
)

// LSPDependencies reuse exact-directory identity and read-only session checks.
// They never enable task tools or write an authorization to the journal.
func LSPDependencies() lsp.Dependencies {
	runtime := Dependencies()
	return lsp.Dependencies{
		ExactWorkspace: runtime.CanonicalExactWorkspace,
		Identify:       runtime.InspectWorkspace,
		InspectSession: func(id string, selected core.WorkspaceIdentity) (values.Header, error) {
			info, err := identityInfo(selected)
			if err != nil {
				return values.Header{}, err
			}
			header, _, err := session.InspectWorkspace(id, info)
			return header, err
		},
		Open: func(path string, header *values.Header, secrets ...string) (lsp.Client, error) {
			if header == nil {
				return broker.Open(path, "", secrets...)
			}
			return broker.OpenForSession(path, "", *header, secrets...)
		},
	}
}
