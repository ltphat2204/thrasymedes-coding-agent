package domain

type Decision string

const (
	Approved    Decision = "approved"
	Denied      Decision = "denied"
	Unavailable Decision = "unavailable"
	Cancelled   Decision = "cancelled"
)

type Outcome struct {
	Status string `json:"status"`
	Text   string `json:"text"`
	Error  string `json:"error,omitempty"`
}
