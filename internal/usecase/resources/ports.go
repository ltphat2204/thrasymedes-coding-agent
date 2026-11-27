// Package resources orchestrates advisory guidance, preferences and explicit
// project memory operations through consumer-owned I/O ports.
package resources

import (
	"thrasymedes/internal/domain/guidance"
	"thrasymedes/internal/domain/memory"
	values "thrasymedes/internal/domain/session"
	"time"
)

// GuidanceSources returns trusted, parsed data, not precomputed policy.
// Both session opens and resource management consume these same sources.
type GuidanceSources interface {
	LoadInstructionSources(workspace string) ([]guidance.InstructionSource, error)
	LoadPreferences(workspace string) ([]guidance.Preference, error)
	LoadTaskPreferences(path string) ([]guidance.Preference, error)
	SelectedSkill(workspace, name string) (string, error)
}

type SkillReader interface {
	DiscoverSkills(workspace string) (guidance.Skills, error)
	ReadSkill(workspace, name, reference string) (string, error)
}

// MemoryReader returns stored assertions with adapter-verified source freshness.
// Ranking, bounded recall and model-facing evidence policy remain inward.
type MemoryReader interface {
	Inspect(workspace, id string) ([]memory.Record, error)
}
type MemoryStore interface {
	MemoryReader
	Set(workspace string, record memory.Record, update bool) (memory.Record, error)
	Review(workspace, id string) (memory.Record, error)
	Forget(workspace, id string) error
}

// RecordedPreferenceTask is the latest task-start projection. An empty TaskID
// means no task was started; a nil Evaluation on a started task means legacy.
type RecordedPreferenceTask struct {
	TaskID      string
	Preferences values.TaskPreferences
}

// Dependencies are specific capabilities; no implicit production defaults.
// Workspace discovers an enclosing workspace (unlike standalone workspace tools).
// History inspects and verifies identity without provider or writer acquisition.
type Dependencies struct {
	Workspace       func(start string) (string, error)
	Sources         GuidanceSources
	Skills          SkillReader
	EditPreferences func(workspace, layer, path string) error
	History         func(workspace, id string) (RecordedPreferenceTask, error)
	Memory          MemoryStore
	CheckTimeout    time.Duration
}
