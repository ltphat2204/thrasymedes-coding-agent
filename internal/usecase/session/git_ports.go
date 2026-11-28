package session

import (
	"context"
	"errors"
	values "thrasymedes/internal/domain/session"
)

// GitDependencies contains Git I/O, not proposal execution or gate policy.
// Publication is a consumer-owned transaction: callbacks execute synchronously
// under the adapter's index lock, with ref locks retained through publication.
type GitDependencies struct {
	InspectGates func(string, WorkspaceIdentity) (values.Header, []Gate, error)
	LockMutation func(context.Context, WorkspaceIdentity) (func(), error)
	Commit       func(string) CommitRepository
	Push         func(context.Context, string, values.Header) (PushRepository, error)
	HasCheckout  func(string) bool
}

type CommitCheckout struct {
	Workspace string              `json:"workspace"`
	GitDir    string              `json:"git_dir"`
	CommonDir string              `json:"common_dir"`
	GitID     values.FileIdentity `json:"git_dir_identity"`
	CommonID  values.FileIdentity `json:"common_dir_identity"`
	ObjectsID values.FileIdentity `json:"objects_identity"`
	Base      string              `json:"base_commit"`
	Branch    string              `json:"branch,omitempty"`
	Index     string              `json:"index_sha256"`
}

type CommitEdit struct {
	Path   string
	Before values.FileState
	After  values.FileState
	Parent values.FileIdentity
	Stage  string
}

func (e CommitEdit) Mode() string {
	if e.After.Mode&0100 != 0 {
		return "100755"
	}
	return "100644"
}

type CommitRepository interface {
	Inspect(context.Context) (CommitCheckout, error)
	ValidateEdits(context.Context, CommitCheckout, []CommitEdit) error
	Candidate(context.Context, CommitCheckout, []CommitEdit) (CommitCandidate, error)
	ReadCommit(context.Context, string) (string, error)
	IsAncestor(context.Context, string, string) error
}

type CommitCandidate interface {
	Close() error
	Tree() string
	VerifyFiles() error
	// WithLock acquires and stages the index before invoking the policy callback.
	// No repository objects, refs or live index are written before that callback.
	WithLock(context.Context, func() error, func(CommitTransaction) error) error
}
type CommitTransaction interface {
	// Prepare writes exact reviewed objects and prepares/locks HEAD and its ref.
	Prepare(context.Context, string) (string, error)
	// Publish attempts the ref then index update. Uncertain/partial effects must
	// wrap ErrCommitPublicationUnknown and must never produce a finished failure.
	Publish(context.Context) error
}

var ErrCommitPublicationUnknown = errors.New("commit outcome unknown")

type OutgoingCommit struct {
	Commit  string `json:"commit"`
	Receipt string `json:"commit_gate"`
}
type PushAction struct {
	Target       string           `json:"target"`
	Branch       string           `json:"branch"`
	SourceBranch string           `json:"source_ref"`
	Head         string           `json:"head"`
	Base         string           `json:"remote_base"`
	Outgoing     []OutgoingCommit `json:"outgoing"`
}

// PushRepository owns one isolated snapshot and its transport. Outgoing returns
// history facts; receipt eligibility and exact action comparison stay inward.
type PushRepository interface {
	Close() error
	Snapshot(context.Context, string) (PushAction, error)
	Observe(context.Context, string, string) (string, error)
	IsAncestor(context.Context, string, string) (bool, error)
	Outgoing(context.Context, string, string) ([]string, error)
	Publish(context.Context, PushAction) error
}
