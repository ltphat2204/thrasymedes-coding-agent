package broker

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"

	"thrasymedes/internal/usecase/agent"
)

// PlanningReader has no ambient tool authority. In particular it never calls
// the general dispatcher (including hooks, Code Mode, MCP or checks).
type PlanningReader struct {
	workspace *Workspace
	inputs    map[string]string
}

func (b *Workspace) PlanningReader() *PlanningReader {
	return &PlanningReader{b, make(map[string]string)}
}

func (p *PlanningReader) Tools() []agent.Tool {
	for _, tool := range p.workspace.Tools() {
		if tool.Name == readTool {
			return []agent.Tool{tool}
		}
	}
	return nil
}

func (p *PlanningReader) Invoke(ctx context.Context, call agent.Call, parent string, _ agent.Approve, emit agent.Emit) (agent.Message, bool, error) {
	result := agent.ToolResult{Error: "planning only permits read_file"}
	if call.Name == readTool {
		fields, err := stringArgs(call.Arguments, "path")
		if err != nil {
			result.Error = "invalid read_file arguments"
		} else {
			result = p.Pin(fields["path"])
		}
	}
	return agent.ExecutePreparedAction(ctx, call, parent, nil, emit, agent.PreparedAction{}, result)
}

func (p *PlanningReader) Pin(path string) agent.ToolResult {
	result := p.workspace.PinReviewArtifact(path)
	if result.Error == "" {
		digest := fmt.Sprintf("%x", sha256.Sum256([]byte(result.Content)))
		if previous, seen := p.inputs[path]; seen && previous != digest {
			return agent.ToolResult{Error: "planning input changed during drafting"}
		}
		p.inputs[path] = digest
	}
	return result
}

func (p *PlanningReader) Inputs() map[string]string { return p.inputs }

func (b *Workspace) CheckPlanningInputs(inputs map[string]string) error {
	for path, digest := range inputs {
		result := b.PinReviewArtifact(path)
		if result.Error != "" || fmt.Sprintf("%x", sha256.Sum256([]byte(result.Content))) != digest {
			return errors.New("planning input changed: " + path)
		}
	}
	return nil
}

func (b *Workspace) PlanningRevision(ctx context.Context) (string, error) {
	if !b.GitBacked() {
		return "", nil
	}
	rev, err := b.inspectGit(ctx, 256, nil, []string{"rev-parse", "--verify", "HEAD"})
	return string(rev), err
}
