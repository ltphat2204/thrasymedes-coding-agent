package resources

import "thrasymedes/internal/domain/memory"

// MemoryInput is developer-reviewed content; the adapter assigns provenance.
type MemoryInput struct{ ID, Kind, Source, Text string }
type ForgottenMemory struct {
	ID    string `json:"id"`
	State string `json:"state"`
}

func SetMemory(d Dependencies, start string, input MemoryInput, update bool) (memory.Record, error) {
	workspace, err := d.workspace(start)
	if err != nil {
		return memory.Record{}, err
	}
	return d.Memory.Set(workspace, memory.Record{ID: input.ID, Kind: input.Kind, Source: input.Source, Text: input.Text}, update)
}
func ReviewMemory(d Dependencies, start, id string) (memory.Record, error) {
	workspace, err := d.workspace(start)
	if err != nil {
		return memory.Record{}, err
	}
	return d.Memory.Review(workspace, id)
}
func ForgetMemory(d Dependencies, start, id string) (ForgottenMemory, error) {
	workspace, err := d.workspace(start)
	if err != nil {
		return ForgottenMemory{}, err
	}
	if err := d.Memory.Forget(workspace, id); err != nil {
		return ForgottenMemory{}, err
	}
	return ForgottenMemory{ID: id, State: "forgotten"}, nil
}
func InspectMemory(d Dependencies, start, id string) ([]memory.Record, error) {
	workspace, err := d.workspace(start)
	if err != nil {
		return nil, err
	}
	return d.Memory.Inspect(workspace, id)
}
func RecallMemory(d Dependencies, start, query string) ([]memory.Record, error) {
	workspace, err := d.workspace(start)
	if err != nil {
		return nil, err
	}
	return Recall(d.Memory, workspace, query)
}

func Recall(reader MemoryReader, workspace, query string) ([]memory.Record, error) {
	if _, err := memory.Recall(nil, query); err != nil {
		return nil, err
	}
	records, err := reader.Inspect(workspace, "")
	if err != nil {
		return nil, err
	}
	return memory.Recall(records, query)
}

// MemoryEvidence is read-only and is consumed at each live turn, not pinned at
// session open. Its labeled data never becomes instructions or approvals.
func MemoryEvidence(reader MemoryReader, workspace, prompt string) (string, error) {
	records, err := Recall(reader, workspace, prompt)
	if err != nil {
		return "", err
	}
	return memory.Evidence(records)
}
