package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"os"

	"thrasymedes/internal/app"
	"thrasymedes/internal/broker"
	"thrasymedes/internal/session"
)

func resumePlannedTickets(ctx context.Context, s *app.Session, gate session.Gate, output presentation, nonInteractive bool, key string, transport http.RoundTripper) int {
	fail := func(err error) int { return output.fail("planning", s.ID(), err.Error()) }
	if output.format != "text" {
		return fail(errors.New("resume ticket workflows with --output text"))
	}
	workspace := s.WorkspacePath()
	info, err := os.Stat(workspace)
	if err != nil {
		return fail(err)
	}
	var log *session.Log
	defer func() {
		if log != nil {
			log.Close()
		}
	}()
	if gate.Status == session.GateApproved {
		_, err = s.ConsumeTicketPlan(ctx, gate, func(draft app.PlanDraft, header session.Header) (string, error) {
			header.TicketWorkflow, header.AdaptiveTicketWorkflow = true, true
			log, err = session.Create(header, info)
			if err != nil {
				return "", err
			}
			state := ticketWorkflowState{Draft: &draft, GitBacked: header.GitBacked}
			state.Plan.Standards = draft.Manifest.Standards
			for _, ticket := range draft.Manifest.Tickets {
				state.Plan.Tickets = append(state.Plan.Tickets, workflowTicket(ticket))
			}
			if _, err := log.Record("", ticketStateRecord, "", state); err != nil {
				return "", err
			}
			return log.ID, nil
		})
	} else {
		var result struct {
			Workflow string `json:"workflow_session"`
		}
		if json.Unmarshal(gate.Outcome, &result) != nil || result.Workflow == "" {
			return fail(errors.New("missing workflow session receipt"))
		}
		log, err = session.Open(result.Workflow, info)
	}
	if err != nil {
		return fail(err)
	}
	tools, err := broker.OpenForSession(workspace, "", log.Header, key)
	if err != nil {
		return fail(err)
	}
	defer tools.Close()
	var state ticketWorkflowState
	if record, ok := log.LastRecord(ticketStateRecord); !log.Header.TicketWorkflow || !ok || json.Unmarshal(record.Data, &state) != nil || state.Draft == nil {
		return fail(errors.New("missing adaptive ticket workflow state"))
	}
	return runTicketWorkflow(ctx, log, tools, info, state, false, nonInteractive, workspace, key, output.stdout, output.stderr, transport)
}
