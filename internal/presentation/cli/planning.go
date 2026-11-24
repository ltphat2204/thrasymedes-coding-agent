package cli

import (
	"context"
	"net/http"

	"thrasymedes/internal/app"
)

func resumePlannedTickets(ctx context.Context, s *app.Session, gate app.Gate, output presentation, nonInteractive bool, key string, transport http.RoundTripper) int {
	if output.format != "text" {
		return output.fail("planning", s.ID(), "resume ticket workflows with --output text")
	}
	result, err := s.ResumePlannedTickets(ctx, gate, ticketWorkflowOptions(output, nonInteractive, key, transport))
	if err != nil && result.RunID == "" {
		return output.fail("planning", s.ID(), err.Error())
	}
	return renderTicketWorkflow(output, key, result, err)
}
