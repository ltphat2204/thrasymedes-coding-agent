package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"

	"thrasymedes/internal/app"
	"thrasymedes/internal/session"
)

func commitCommand(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	invalid := func() int { fmt.Fprintln(stderr, usage); return 2 }
	if len(args) == 0 {
		return invalid()
	}
	req := app.CommitRequest{Operation: args[0]}
	flags := flag.NewFlagSet("commit "+req.Operation, flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	flags.StringVar(&req.Workspace, "workspace", ".", "original checkout")
	flags.StringVar(&req.SessionID, "session", "", "implementation session")
	switch req.Operation {
	case "propose":
		flags.StringVar(&req.ReviewID, "review", "", "pinned review session")
		flags.StringVar(&req.Message, "message", "", "commit message")
	case "status":
	case "approve", "reject":
		flags.StringVar(&req.Fingerprint, "fingerprint", "", "exact commit proposal fingerprint")
	default:
		return invalid()
	}
	if flags.Parse(args[1:]) != nil || flags.NArg() != 0 || req.SessionID == "" {
		return invalid()
	}
	gate, err := app.CommitProposal(ctx, req)
	if err == nil || gate.Status == session.GateUnknown {
		enc := json.NewEncoder(stdout)
		enc.SetIndent("", "  ")
		if writeErr := enc.Encode(gate); writeErr != nil && err == nil {
			err = writeErr
		}
	}
	if err != nil {
		fmt.Fprintln(stderr, terminalText(err.Error()))
		return 1
	}
	switch gate.Status {
	case session.GatePending:
		return 3
	case session.GateUnknown:
		return 1
	default:
		return 0
	}
}
