package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"

	"thrasymedes/internal/app"
	"thrasymedes/internal/infrastructure/resourceadapter"
	"thrasymedes/internal/infrastructure/sessionruntime"
	"thrasymedes/internal/usecase/agent"
)

func TestM5SessionHooksObserveModelAndCompaction(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	var order []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		readRequest(t, r)
		answer(w, "complete", nil)
	}))
	defer server.Close()
	dependencies := sessionruntime.Dependencies()
	resources := resourceadapter.Dependencies()
	dependencies.Guidance, dependencies.Memory, dependencies.CheckTimeout = resources.Sources, resources.Memory, resources.CheckTimeout
	s, err := app.Open(t.Context(), app.Config{Dependencies: dependencies, Workspace: t.TempDir(), Model: "gpt-4.1-mini", OpenAIKey: testKey, Transport: scriptedTransport(server.URL), Hooks: agent.Hooks{
		OnSessionStart: func(event agent.SessionObservation) {
			order = append(order, "start")
			if event.ID == "" {
				t.Error("session hook did not identify the session")
			}
		},
		BeforeModelRequest: func(agent.ModelObservation) { order = append(order, "model"); panic("failed observer") },
		BeforeCompaction: func(event agent.CompactionObservation) {
			if event.Manual {
				order = append(order, "compact")
			}
		},
		AfterCompaction: func(event agent.CompactionObservation) {
			if event.Manual {
				order = append(order, event.Status)
			}
		},
		OnSessionEnd: func(agent.SessionObservation) { order = append(order, "end") },
	}})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	_, outcome, err := s.Turn(context.Background(), "Answer once", nil, nil)
	if err != nil || outcome.Status != "completed" {
		t.Fatalf("turn %v: %v", outcome, err)
	}
	if _, err := s.Compact(context.Background()); err != nil {
		t.Fatal(err)
	}
	s.Close()
	if want := []string{"start", "model", "compact", "unchanged", "end"}; !reflect.DeepEqual(order, want) {
		t.Fatalf("got %v, want %v", order, want)
	}
}
