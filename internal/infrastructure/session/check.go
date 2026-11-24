package session

import (
	"encoding/json"
	"errors"
	"sort"
	"strconv"
	"strings"

	"thrasymedes/internal/usecase/agent"
)

// NPMCheck is the reviewed command identity persisted at session creation.
type NPMCheck struct {
	Name       string   `json:"name"`
	Argv       []string `json:"argv"`
	Definition string   `json:"definition"`
}

// CheckOutputLimit is the maximum shared stdout/stderr byte budget.
const CheckOutputLimit = 8192

// CompletedCheckLog returns only a recorded direct check result from this
// session. The tool.started event ID is the run ID; matching its durable
// completion rules out denied, incomplete, foreign, and nested actions.
func (l *Log) CompletedCheckLog(runID string) (agent.ToolResult, error) {
	unavailable := errors.New("no completed project check log for that run ID in this session")
	sessionID, seq, ok := strings.Cut(runID, ":")
	if !ok || sessionID != l.ID {
		return agent.ToolResult{}, unavailable
	}
	n, err := strconv.ParseUint(seq, 10, 64)
	if err != nil || n == 0 || runID != l.eventID(n) {
		return agent.ToolResult{}, unavailable
	}
	i := sort.Search(len(l.events), func(i int) bool { return l.events[i].Sequence >= n })
	if i == len(l.events) {
		return agent.ToolResult{}, unavailable
	}
	start := l.events[i]
	var call agent.Call
	if start.ID != runID || start.Type != "tool.started" || json.Unmarshal(start.Data, &call) != nil || call.Name != "run_project_check" {
		return agent.ToolResult{}, unavailable
	}
	for _, e := range l.events[i+1:] {
		if e.TaskID != start.TaskID {
			break
		}
		if e.Parent == runID && e.Type == "tool.completed" {
			var message agent.Message
			if json.Unmarshal(e.Data, &message) != nil || message.Role != "tool" || message.CallID != call.ID ||
				message.Result == nil || message.Result.Check == nil || message.Result.Check.RunID != runID ||
				len(message.Result.Content) > CheckOutputLimit {
				break
			}
			switch message.Result.Check.Status {
			case "passed", "failed", "timed_out", "cancelled", "output_drain_failed":
				return *message.Result, nil
			}
			break
		}
	}
	return agent.ToolResult{}, unavailable
}
