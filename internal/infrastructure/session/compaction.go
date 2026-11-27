package session

import (
	"context"
	"thrasymedes/internal/usecase/agent"
	core "thrasymedes/internal/usecase/session"
)

const compactionStarted = "compaction.started"
const compactionCheckpoint = "compaction.checkpoint"

type CompactionSummary = core.CompactionSummary
type CompactionEvidence = core.CompactionEvidence
type CompactionCheckpoint = core.CompactionCheckpoint
type CompactionOptions = core.CompactionOptions
type CompactionResult = core.CompactionResult

func (l *Log) CompactionCheckpoints() ([]CompactionCheckpoint, error) {
	return l.EvidenceView().CompactionCheckpoints()
}
func (l *Log) ContextHistory() ([]agent.Message, map[string]bool, error) {
	return l.EvidenceView().ContextHistory()
}
func (l *Log) Compact(ctx context.Context, model agent.Provider, request agent.ModelRequest, opts CompactionOptions) (CompactionResult, error) {
	return l.EvidenceView().Compact(ctx, model, request, opts)
}
