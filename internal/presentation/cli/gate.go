package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"strings"

	"thrasymedes/internal/app"
	core "thrasymedes/internal/usecase/session"
)

func gateCommand(args []string, stdout, stderr io.Writer, dependencies core.Dependencies) int {
	var kind, fingerprint, decision string
	switch {
	case len(args) == 2 && args[0] == "show":
	case len(args) == 4 && (args[0] == "approve" || args[0] == "reject"):
		decision, kind, fingerprint = args[0], args[2], args[3]
	default:
		fmt.Fprintln(stderr, "Usage: thras gate show ID | thras gate approve|reject ID ACTION FINGERPRINT")
		return 2
	}
	gate, err := app.WorkspaceGate(".", args[1], kind, fingerprint, decision, dependencies)
	if err == nil {
		enc := json.NewEncoder(stdout)
		enc.SetIndent("", "  ")
		err = enc.Encode(gate)
	}
	if err != nil {
		fmt.Fprintln(stderr, terminalText(err.Error()))
		return 1
	}
	return 0
}

func (p presentation) alignment(gate app.Gate) int {
	var err error
	if p.format == "text" {
		_, err = fmt.Fprintf(p.stdout, "%s %s; action %s; fingerprint %s\n%s\n",
			gate.Status, gate.ID, gate.Kind, gate.Fingerprint, terminalText(string(gate.Action)))
	} else {
		sessionID, _, _ := strings.Cut(gate.ID, ":")
		err = json.NewEncoder(p.stdout).Encode(struct {
			SessionID string `json:"session_id"`
			Type      string `json:"type"`
			app.Gate
		}{sessionID, "gate.status", gate})
	}
	if err != nil {
		return p.fail("output", "", "could not report alignment status")
	}
	if gate.Status == app.GatePending {
		return 3
	}
	return 1
}
