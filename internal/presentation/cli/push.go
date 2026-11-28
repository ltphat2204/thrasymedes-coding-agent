package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"io"

	"thrasymedes/internal/app"
	core "thrasymedes/internal/usecase/session"
)

func pushCommand(ctx context.Context, args []string, stdout, stderr io.Writer, deps core.Dependencies) int {
	var req app.PushRequest
	req.Workspace = "."
	switch {
	case len(args) >= 4 && args[0] == "propose":
		req.Operation, req.SessionID, req.Branch, req.CommitSessions = args[0], args[1], args[2], args[3:]
	case len(args) == 2 && args[0] == "status":
		req.Operation, req.GateID = args[0], args[1]
	case len(args) == 3 && args[0] == "execute":
		req.Operation, req.GateID, req.Fingerprint = args[0], args[1], args[2]
	default:
		fmt.Fprintln(stderr, "Usage: thras push propose SESSION BRANCH COMMIT_SESSION... | thras push status ID | thras push execute ID FINGERPRINT")
		fmt.Fprintln(stderr, "Approve separately with: thras gate approve ID push FINGERPRINT")
		fmt.Fprintln(stderr, "Push uses the exact origin HTTPS GitHub .git URL and THRAS_GITHUB_TOKEN for authentication.")
		return 2
	}
	gate, err := app.PushProposal(ctx, req, deps)
	if gate.ID != "" {
		enc := json.NewEncoder(stdout)
		enc.SetIndent("", "  ")
		if outputErr := enc.Encode(gate); outputErr != nil {
			fmt.Fprintln(stderr, "could not report push status")
			return 1
		}
	}
	if err != nil {
		fmt.Fprintln(stderr, terminalText(err.Error()))
		return 1
	}
	if gate.Status == app.GatePending {
		return 3
	}
	if gate.Status == app.GateUnknown {
		return 1
	}
	return 0
}
