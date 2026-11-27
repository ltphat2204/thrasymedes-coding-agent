package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"

	"thrasymedes/internal/app"
	core "thrasymedes/internal/usecase/session"
)

func compactSession(ctx context.Context, args []string, stdout, stderr io.Writer, transport http.RoundTripper, dependencies core.Dependencies) int {
	if len(args) != 1 || args[0] == "" {
		fmt.Fprintln(stderr, "Usage: thras compact SESSION_ID")
		return 2
	}
	result, err := app.CompactSession(ctx, app.CompactionRequest{Dependencies: dependencies, SessionID: args[0], OpenAIKey: os.Getenv("OPENAI_API_KEY"),
		ProjectCheck: os.Getenv("THRAS_PROJECT_CHECK"), Transport: transport})
	if errors.Is(err, app.ErrCompactionCanceled) {
		fmt.Fprintln(stderr, "compaction cancelled")
		return 130
	}
	if err != nil {
		fmt.Fprintln(stderr, terminalText(err.Error()))
		return 1
	}
	if result.CheckpointID != "" {
		_, err = fmt.Fprintf(stdout, "Compaction checkpoint: %s (attempts at this boundary: %d)\n", result.CheckpointID, result.Attempts)
	} else {
		_, err = fmt.Fprintf(stdout, "No useful compaction; context unchanged (attempts at this boundary: %d)\n", result.Attempts)
	}
	if err != nil {
		return 1
	}
	return 0
}
