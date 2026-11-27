package cli

import (
	"context"
	"net/http"

	"thrasymedes/internal/app"
	core "thrasymedes/internal/usecase/session"
)

func resumePlannedTickets(ctx context.Context, s *app.Session, gate app.Gate, output presentation, nonInteractive bool, key string, transport http.RoundTripper, dependencies core.Dependencies) int {
	if output.format != "text" {
		return output.fail("planning", s.ID(), "resume ticket workflows with --output text")
	}
	result, err := s.ResumePlannedTickets(ctx, gate, ticketWorkflowOptions(output, nonInteractive, key, transport, dependencies))
	if err != nil && result.RunID == "" {
		return output.fail("planning", s.ID(), err.Error())
	}
	return renderTicketWorkflow(output, key, result, err)
}
