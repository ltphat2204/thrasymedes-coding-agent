// Package codeintel defines bounded read-only language-intelligence values.
package codeintel

type Operation string

const (
	Definition       Operation = "definition"
	References       Operation = "references"
	Hover            Operation = "hover"
	DocumentSymbols  Operation = "document-symbols"
	WorkspaceSymbols Operation = "workspace-symbols"
	Diagnostics      Operation = "diagnostics"
)

type Request struct {
	Operation       Operation
	Path            string
	Line, Character int
	Query           string
}

type Position struct {
	Line      int `json:"line"`
	Character int `json:"character"`
}

type Range struct {
	Start Position `json:"start"`
	End   Position `json:"end"`
}

type Item struct {
	Path     string `json:"path,omitempty"`
	Range    *Range `json:"range,omitempty"`
	Name     string `json:"name,omitempty"`
	Kind     int    `json:"kind,omitempty"`
	Text     string `json:"text,omitempty"`
	Severity int    `json:"severity,omitempty"`
	Code     string `json:"code,omitempty"`
}

type Result struct {
	Items     []Item `json:"items"`
	Truncated bool   `json:"truncated,omitempty"`
}
