package app

import (
	"thrasymedes/internal/infrastructure/guidance"
	"thrasymedes/internal/infrastructure/projectmemory"
)

// MemoryInput is a developer-reviewed assertion. Provenance is assigned by the store.
type MemoryInput struct {
	ID, Kind, Source, Text string
}

type MemoryRecord = projectmemory.Record

// ForgottenMemory acknowledges deletion without returning the deleted contents.
type ForgottenMemory struct {
	ID    string `json:"id"`
	State string `json:"state"`
}

// Memory commands resolve the workspace from start (the current directory when empty).
func SetMemory(start string, input MemoryInput, update bool) (MemoryRecord, error) {
	workspace, err := guidance.Workspace(start)
	if err != nil {
		return MemoryRecord{}, err
	}
	return projectmemory.Set(workspace, projectmemory.Record{ID: input.ID, Kind: input.Kind, Source: input.Source, Text: input.Text}, update)
}

func ReviewMemory(start, id string) (MemoryRecord, error) {
	workspace, err := guidance.Workspace(start)
	if err != nil {
		return MemoryRecord{}, err
	}
	return projectmemory.Review(workspace, id)
}

func ForgetMemory(start, id string) (ForgottenMemory, error) {
	workspace, err := guidance.Workspace(start)
	if err != nil {
		return ForgottenMemory{}, err
	}
	if _, err := projectmemory.Forget(workspace, id); err != nil {
		return ForgottenMemory{}, err
	}
	return ForgottenMemory{ID: id, State: "forgotten"}, nil
}

func InspectMemory(start, id string) ([]MemoryRecord, error) {
	workspace, err := guidance.Workspace(start)
	if err != nil {
		return nil, err
	}
	return projectmemory.Inspect(workspace, id)
}

func RecallMemory(start, query string) ([]MemoryRecord, error) {
	workspace, err := guidance.Workspace(start)
	if err != nil {
		return nil, err
	}
	return projectmemory.Recall(workspace, query)
}
