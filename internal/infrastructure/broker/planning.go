package broker

import (
	"context"
	"thrasymedes/internal/usecase/toolbroker"
)

func (b *Workspace) PlanningReader() *toolbroker.PlanningReader {
	return toolbroker.NewPlanningReader(b)
}
func (b *Workspace) CheckPlanningInputs(inputs map[string]string) error {
	return toolbroker.CheckPlanningInputs(b, inputs)
}
func (b *Workspace) PlanningRevision(ctx context.Context) (string, error) {
	if !b.GitBacked() {
		return "", nil
	}
	rev, err := b.inspectGit(ctx, 256, nil, []string{"rev-parse", "--verify", "HEAD"})
	return string(rev), err
}
