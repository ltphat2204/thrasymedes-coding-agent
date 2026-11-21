package agent

import (
	"context"
	"errors"
	"strings"
	"testing"
)

type contextProvider func(ModelRequest) (*ModelResponse, error)

func (p contextProvider) Stream(_ context.Context, req ModelRequest, _ func(string) error) (*ModelResponse, error) {
	return p(req)
}

type contextBroker struct{ t *testing.T }

func (b contextBroker) Tools() []Tool { return nil }
func (b contextBroker) Invoke(context.Context, Call, string, Approve, Emit) (Message, bool, error) {
	b.t.Fatal("unexpected tool invocation")
	return Message{}, false, nil
}

func TestTurnContextExhaustionDoesNotSendOversizedProtectedInput(t *testing.T) {
	var receipt map[string]any
	emit := func(kind, parent string, data any) (string, error) {
		if kind == "context.exhausted" {
			receipt = data.(map[string]any)
			if parent != "task" {
				t.Fatalf("wrong receipt parent %s", parent)
			}
		}
		return "event", nil
	}
	outcome := Turn(context.Background(), contextProvider(func(ModelRequest) (*ModelResponse, error) {
		t.Fatal("provider got oversized protected request")
		return nil, nil
	}), contextBroker{t}, nil, nil, strings.Repeat("x", 800), "task", emit, TurnContext{Budget: ContextBudget{InputLimit: 600, Source: "test"}})
	if outcome.Status != "failed" || !strings.Contains(outcome.Error, "CONTEXT_BUDGET_EXHAUSTED") || receipt["attempts"] != 0 || receipt["source"] != "test" {
		t.Fatalf("outcome: %+v; receipt: %+v", outcome, receipt)
	}
}

func TestTurnContextProviderRejectionIsNotRetried(t *testing.T) {
	var calls int
	var kinds []string
	provider := contextProvider(func(req ModelRequest) (*ModelResponse, error) {
		calls++
		if req.MaxOutputTokens != 80 {
			t.Fatalf("wrong output reserve %d", req.MaxOutputTokens)
		}
		return &ModelResponse{ErrorCode: "context_length_exceeded", Message: Message{Role: "assistant", Items: []Item{{Call: &Call{ID: "id", Name: "edit_file"}}}}}, errors.New("rejected")
	})
	emit := func(kind, _ string, data any) (string, error) {
		kinds = append(kinds, kind)
		if response, ok := data.(*ModelResponse); ok && len(response.Message.Items) != 0 {
			t.Fatal("rejected call reached history")
		}
		return "event", nil
	}
	outcome := Turn(context.Background(), provider, contextBroker{t}, nil, nil, "Do work", "task", emit, TurnContext{Budget: ContextBudget{InputLimit: 600, OutputReserve: 80, Source: "test"}})
	if outcome.Status != "failed" || !strings.Contains(outcome.Error, "CONTEXT_BUDGET_EXHAUSTED") || calls != 1 || strings.Join(kinds, ",") != "user.message,model.response,context.exhausted" {
		t.Fatalf("outcome: %+v; calls: %d; events: %v", outcome, calls, kinds)
	}
}
