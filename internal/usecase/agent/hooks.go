package agent

// Hooks observe outcomes without receiving arguments, results, or authority to
// decide whether to run anything. Callbacks run inline and should return promptly.
type Hooks struct {
	OnSessionStart     func(SessionObservation)
	BeforeModelRequest func(ModelObservation)
	BeforeTool         func(ToolObservation)
	AfterTool          func(ToolObservation)
	BeforeCompaction   func(CompactionObservation)
	AfterCompaction    func(CompactionObservation)
	OnSessionEnd       func(SessionObservation)
}

type SessionObservation struct {
	ID      string
	Resumed bool
}
type ModelObservation struct{ ToolCount int }
type ToolObservation struct {
	Name, Status string
	Nested       bool
}
type CompactionObservation struct {
	Manual bool
	Status string
}

func Observe[T any](callback func(T), observation T) {
	if callback == nil {
		return
	}
	defer func() { _ = recover() }()
	callback(observation)
}
