package provider

import (
	"encoding/json"
	"errors"
	"io"
	"strings"

	"thrasymedes/internal/agent"
	"thrasymedes/internal/textsafe"
)

const (
	maxChatCalls     = 12
	maxChatArguments = 64 << 10 // accommodates escaped broker edit content
)

var invalidChatStream = errors.New("custom endpoint returned an invalid Chat Completions stream; no pending tools were run")

// Chat uses the same function envelope for declarations and completed calls;
// declarations carry parameters, while calls carry encoded arguments.
type chatFunction struct {
	Name        string         `json:"name"`
	Description string         `json:"description,omitempty"`
	Parameters  map[string]any `json:"parameters,omitempty"`
	Arguments   string         `json:"arguments,omitempty"`
}

type chatFunctionEntry struct {
	ID       string       `json:"id,omitempty"`
	Type     string       `json:"type"`
	Function chatFunction `json:"function"`
}

type chatCallDelta struct {
	Index    *int         `json:"index"`
	ID       string       `json:"id"`
	Type     string       `json:"type"`
	Function chatFunction `json:"function"`
}

type pendingChatCall struct {
	id, kind, name string
	arguments      strings.Builder
}

type pendingChatCalls []*pendingChatCall

func (calls *pendingChatCalls) add(delta chatCallDelta) error {
	if delta.Index == nil || *delta.Index < 0 || *delta.Index >= maxChatCalls {
		return invalidChatStream
	}
	i := *delta.Index
	for len(*calls) <= i {
		*calls = append(*calls, nil)
	}
	if (*calls)[i] == nil {
		(*calls)[i] = &pendingChatCall{}
	}
	call := (*calls)[i]
	retain := func(prior *string, next string) bool {
		if next == "" {
			return true
		}
		if *prior != "" && *prior != next {
			return false
		}
		*prior = next
		return true
	}
	if len(delta.ID) > 128 || len(delta.Function.Name) > 128 || (delta.Type != "" && delta.Type != "function") ||
		!retain(&call.id, delta.ID) || !retain(&call.kind, delta.Type) || !retain(&call.name, delta.Function.Name) ||
		len(delta.Function.Arguments) > maxChatArguments-call.arguments.Len() {
		return invalidChatStream
	}
	call.arguments.WriteString(delta.Function.Arguments)
	return nil
}

func (calls pendingChatCalls) complete(p *CustomChat, priorCalls map[string]bool) ([]agent.Item, error) {
	items := make([]agent.Item, 0, len(calls))
	ids := make(map[string]bool, len(calls))
	for _, call := range calls {
		if call == nil || call.kind != "function" || !customName.MatchString(call.id) || !customName.MatchString(call.name) || ids[call.id] {
			return nil, invalidChatStream
		}
		if priorCalls[call.id] {
			return nil, errors.New("custom endpoint repeated a tool call ID; no pending tools were run")
		}
		args := call.arguments.String()
		if !json.Valid([]byte(args)) {
			return nil, invalidChatStream
		}
		if p.unsafeChatCall(call.id, call.name, args) {
			return nil, errors.New("custom endpoint returned a credential in a tool call; no pending tools were run")
		}
		ids[call.id] = true
		items = append(items, agent.Item{Call: &agent.Call{ID: call.id, Name: call.name, Arguments: args}})
	}
	return items, nil
}

func (p *CustomChat) unsafeChatCall(id, name, args string) bool {
	key := p.route.credential
	if textsafe.ContainsSecret(id, key) || textsafe.ContainsSecret(name, key) || textsafe.ContainsSecret(args, key) {
		return true
	}
	if !strings.Contains(args, `\`) {
		return false
	}
	// Inspect decoded keys and values, including overwritten duplicate keys.
	decoder := json.NewDecoder(strings.NewReader(args))
	decoder.UseNumber()
	for {
		token, err := decoder.Token()
		if err != nil {
			return err != io.EOF
		}
		if text, ok := token.(string); ok && textsafe.ContainsSecret(text, key) {
			return true
		}
	}
}
