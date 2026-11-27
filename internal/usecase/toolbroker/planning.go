package toolbroker

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"thrasymedes/internal/usecase/agent"
)

// PlanningArtifacts grants bounded artifact reads, never ambient dispatch.
type PlanningArtifacts interface {
	Tools() []agent.Tool
	PinReviewArtifact(string) agent.ToolResult
}
type PlanningReader struct {
	workspace PlanningArtifacts
	inputs    map[string]string
}

func NewPlanningReader(workspace PlanningArtifacts) *PlanningReader {
	return &PlanningReader{workspace: workspace, inputs: make(map[string]string)}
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
		fields, err := StringArgs(call.Arguments, "path")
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
func CheckPlanningInputs(workspace interface{ PinReviewArtifact(string) agent.ToolResult }, inputs map[string]string) error {
	for path, digest := range inputs {
		result := workspace.PinReviewArtifact(path)
		if result.Error != "" || fmt.Sprintf("%x", sha256.Sum256([]byte(result.Content))) != digest {
			return errors.New("planning input changed: " + path)
		}
	}
	return nil
}
