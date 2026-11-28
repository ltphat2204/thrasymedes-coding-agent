package app

import (
	"context"
	core "thrasymedes/internal/usecase/session"
)

type ReviewReport = core.ReviewReport
type ReviewRequest = core.ReviewRequest

func Review(ctx context.Context, req ReviewRequest) (string, ReviewReport, error) {
	return core.Review(ctx, req)
}
func ShowReview(id string, deps core.Dependencies) (ReviewReport, error) {
	return core.ShowWorkspaceReview("", id, deps)
}
func ShowWorkspaceReview(path, id string, deps core.Dependencies) (ReviewReport, error) {
	return core.ShowWorkspaceReview(path, id, deps)
}
