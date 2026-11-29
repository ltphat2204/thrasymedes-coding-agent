// Package sessionruntime supplies concrete session I/O adapters. It does not
// open a session or run a turn; that orchestration belongs to usecase/session.
package sessionruntime

import (
	"context"
	"errors"
	"net/http"
	"os"
	"syscall"

	"thrasymedes/internal/domain/modelroute"
	values "thrasymedes/internal/domain/session"
	"thrasymedes/internal/infrastructure/broker"
	"thrasymedes/internal/infrastructure/provider"
	"thrasymedes/internal/infrastructure/session"
	"thrasymedes/internal/usecase/agent"
	core "thrasymedes/internal/usecase/session"
)

// Journal maps persisted envelopes to application receipts while reusing the
// existing journal's history/recovery projections. Log is exposed only for the
// explicit app/session_legacy.go bridge; it is not part of the use-case port.
type Journal struct{ *session.Log }

func WrapJournal(log *session.Log) *Journal { return &Journal{log} }
func (j *Journal) Record(task, kind, parent string, data any) (core.Record, error) {
	event, err := j.Log.Record(task, kind, parent, data)
	return core.Record{ID: event.ID, SessionID: event.SessionID, TaskID: event.TaskID, Type: event.Type, Parent: event.Parent, Sequence: event.Sequence, Timestamp: event.Timestamp, Data: append([]byte(nil), event.Data...)}, err
}

// Workspace projects platform-specific directory metadata into an inward value.
type Workspace struct {
	*broker.Workspace
	path string
}

func WrapWorkspace(workspace *broker.Workspace, path string) *Workspace {
	return &Workspace{workspace, path}
}
func (w *Workspace) Identity() (core.WorkspaceIdentity, error) {
	info, err := w.Workspace.Identity()
	if err != nil {
		return core.WorkspaceIdentity{}, err
	}
	return identity(w.path, info)
}
func identity(path string, info os.FileInfo) (core.WorkspaceIdentity, error) {
	device, inode, err := IdentityNumbers(info)
	return core.WorkspaceIdentity{Path: path, Device: device, Inode: inode}, err
}
func inspectWorkspace(path string) (core.WorkspaceIdentity, error) {
	info, err := os.Stat(path)
	if err != nil {
		return core.WorkspaceIdentity{}, err
	}
	return identity(path, info)
}
func identityInfo(selected core.WorkspaceIdentity) (os.FileInfo, error) {
	info, err := os.Stat(selected.Path)
	if err != nil {
		return nil, err
	}
	current, err := identity(selected.Path, info)
	if err != nil || current != selected {
		return nil, errors.New("session workspace differs; use the original workspace directory")
	}
	return info, nil
}

// Dependencies is an adapter bundle, selected explicitly at the composition root.
func Dependencies() core.Dependencies {
	return core.Dependencies{
		Workflow:                WorkflowDependencies(),
		Review:                  ReviewDependencies(),
		Git:                     GitDependencies(),
		ListSavedSessions:       session.ListSavedSessions,
		ReadChildren:            session.InspectChildren,
		InspectWorkspace:        inspectWorkspace,
		CanonicalWorkspace:      CanonicalWorkspace,
		CanonicalExactWorkspace: CanonicalExactWorkspace,
		VerifyWorkspace: func(saved values.Header, path string, selected core.WorkspaceIdentity) error {
			if selected.Path != path {
				return errors.New("session workspace differs; use the original workspace directory")
			}
			info, err := identityInfo(selected)
			if err != nil {
				return err
			}
			return VerifyWorkspace(saved, path, info)
		},
		CreateWorktree: CreateWorktree,
		OpenJournal: func(id string, selected core.WorkspaceIdentity) (core.Journal, error) {
			info, err := identityInfo(selected)
			if err != nil {
				return nil, err
			}
			log, err := session.Open(id, info)
			if err != nil {
				return nil, err
			}
			return WrapJournal(log), nil
		},
		CreateJournal: func(header values.Header, selected core.WorkspaceIdentity) (core.Journal, error) {
			info, err := identityInfo(selected)
			if err != nil {
				return nil, err
			}
			log, err := session.Create(header, info)
			if err != nil {
				return nil, err
			}
			return WrapJournal(log), nil
		},
		OpenWorkspace: func(path, check string, header *values.Header, secrets ...string) (core.Workspace, error) {
			var tools *broker.Workspace
			var err error
			if header == nil {
				tools, err = broker.Open(path, check, secrets...)
			} else {
				tools, err = broker.OpenForSession(path, check, *header, secrets...)
			}
			if err != nil {
				return nil, err
			}
			return WrapWorkspace(tools, path), nil
		},
		AttachJournal: func(tools core.Workspace, log core.Journal) {
			tools.(*Workspace).Workspace.SetSessionLog(log.(*Journal).Log)
		},
		ReadHandoff: func(id string, selected core.WorkspaceIdentity) (values.Handoff, values.Header, error) {
			info, err := identityInfo(selected)
			if err != nil {
				return values.Handoff{}, values.Header{}, err
			}
			return session.ReadHandoff(id, info)
		},
		LoadContextLimits: func(workspace string) ([]core.ContextLimit, error) {
			cfg, err := loadSessionConfig(workspace)
			var result []core.ContextLimit
			if cfg != nil {
				for _, limit := range cfg.ContextLimits {
					result = append(result, core.ContextLimit{Provider: limit.Provider, Endpoint: limit.Endpoint, Account: limit.Account, Model: limit.Model, ContextWindow: limit.ContextWindow, OutputLimit: limit.OutputLimit, SoftPercent: limit.SoftPercent})
				}
			}
			return result, err
		},
		LoadCustomRoutes: func(workspace string) (core.CustomRoutes, error) {
			cfg, err := loadSessionConfig(workspace)
			return customRoutes{cfg.SelectionConfig()}, err
		},
		ReadDefaultRoute: func(workspace string) (core.SaveDefaultRoute, error) {
			save, err := provider.ReadAPIDefault(workspace)
			return save, err
		},
		ReadCustomDefault: provider.ReadCustomDefault,
		ReadPlanDefault: func(workspace string) (core.SavePlanDefault, error) {
			save, err := provider.ReadPlanDefault(workspace)
			return save, err
		},
		InvalidCustomConfig: provider.ErrInvalidCustomConfig,
		LoadPlanConnection:  func(workspace string) (core.PlanConnection, error) { return provider.LoadChatGPTConnection(workspace) },
		PreparePlanConnection: func(ctx context.Context, workspace, account string, transport http.RoundTripper) (core.PlanConnection, error) {
			return provider.PrepareChatGPTConnection(ctx, workspace, account, transport)
		},
		NewOpenAI: func(model, key string, transport http.RoundTripper) agent.Provider {
			return provider.NewOpenAI(model, key, transport)
		},
		NewPlanModel: func(model, workspace, account string, transport http.RoundTripper, protect func(...string) ([]string, error)) agent.Provider {
			return provider.NewPinnedChatGPTModel(model, workspace, account, transport, protect)
		},
		ValidPlanAccount: provider.ValidChatGPTAccountID,
	}
}

// Ambiguity blocks default resolution, not explicit selections, pinned
// resumes or access to the unrelated settings needed by those paths.
func loadSessionConfig(workspace string) (*provider.CustomConfig, error) {
	cfg, err := provider.LoadCustomConfig(workspace)
	if errors.Is(err, modelroute.ErrAmbiguousDefault) {
		err = nil
	}
	return cfg, err
}

// Pure alias/account/pinned selection is owned by modelroute. This adapter
// maps its selected values and binds only the concrete transport constructor.
type customRoutes struct{ config *modelroute.Config }

func (c customRoutes) HasDefaultRoute() bool {
	return c.config != nil && c.config.DefaultCount() != 0
}
func binding(route modelroute.Route) core.RouteBinding {
	return core.RouteBinding{Endpoint: route.EndpointIdentity(), Account: route.Account, Model: route.Model, Secret: route.Credential, NewModel: func(workspace string, transport http.RoundTripper) agent.Provider {
		return provider.AdaptCustomRoute(route).ChatModel(workspace, transport)
	}}
}
func (c customRoutes) ResolveRoute(model string, explicit bool) (core.RouteSelection, bool, error) {
	selection, found, err := c.config.ResolveRoute(model, explicit)
	return core.RouteSelection{PlanModel: selection.PlanModel, PlanAccount: selection.PlanAccount, APIModel: selection.APIModel, Route: binding(selection.Route)}, found, err
}
func (c customRoutes) ResolveEndpointRoute(endpoint, model string) (core.RouteBinding, error) {
	route, err := c.config.ResolveEndpointRoute(endpoint, model)
	return binding(route), err
}
func (c customRoutes) ResolvePinnedRoute(account, endpoint, model string) (core.RouteBinding, error) {
	route, err := c.config.ResolvePinnedRoute(account, endpoint, model)
	return binding(route), err
}

func (c customRoutes) CustomSetupEndpoints() []string { return c.config.CustomSetupEndpoints() }
func (c customRoutes) CustomSetupAccount(endpoint string) (modelroute.CustomSetupChoice, error) {
	return c.config.CustomSetupAccount(endpoint)
}

func IdentityNumbers(info os.FileInfo) (device, inode uint64, err error) {
	st, ok := info.Sys().(*syscall.Stat_t)
	if !ok || !info.IsDir() {
		return 0, 0, errors.New("could not identify the workspace directory")
	}
	return uint64(st.Dev), uint64(st.Ino), nil
}
func VerifyWorkspace(saved values.Header, workspace string, identity os.FileInfo) error {
	device, inode, err := IdentityNumbers(identity)
	if err != nil || workspace != saved.Workspace || device != saved.Device || inode != saved.Inode {
		return errors.New("session workspace differs; use the original workspace directory")
	}
	if headerMode(saved) == session.WorkspaceDirect && saved.ManagedWorktree == nil {
		return nil
	}
	root, err := os.OpenRoot(workspace)
	if err != nil {
		return errors.New("could not open the original session workspace")
	}
	defer root.Close()
	return session.VerifyWorkspace(root, saved)
}
