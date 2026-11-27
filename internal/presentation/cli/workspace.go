package cli

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strconv"

	"thrasymedes/internal/app"
)

const lspTrustNotice = "LSP opt-in trusts the TypeScript toolchain; it is not OS-sandboxed."

func workspaceCommand(ctx context.Context, cmd string, args []string, stdout, stderr io.Writer, deps app.WorkspaceDependencies, lsp app.LSPDependencies) int {
	invalid := func() int { fmt.Fprintln(stderr, usage); return 2 }
	fail := func(err error) int { fmt.Fprintln(stderr, err); return 1 }
	flags := flag.NewFlagSet(cmd, flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	var id, checkpoint string
	var enable bool
	if cmd == "undo" {
		flags.StringVar(&checkpoint, "checkpoint", "", "workspace checkpoint ID")
	} else {
		flags.StringVar(&id, "session", "", "owning session ID")
	}
	if cmd == "lsp" {
		flags.BoolVar(&enable, "enable-lsp", false, "trust the installed TypeScript server")
	}
	if cmd == "git" || cmd == "checkpoint" {
		sub := "status"
		if cmd == "checkpoint" {
			sub = "list"
		}
		if len(args) == 0 || args[0] != sub {
			return invalid()
		}
		args = args[1:]
	}
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			fmt.Fprintln(stdout, usage)
			return 0
		}
		return invalid()
	}
	var request app.LSPRequest
	var err error
	if cmd == "lsp" {
		request, err = parseLSPRequest(flags.Args())
		if err != nil {
			fmt.Fprintln(stderr, err)
			return 2
		}
		if !enable {
			return fail(errors.New("LSP is disabled; pass --enable-lsp for this invocation"))
		}
	} else if flags.NArg() != 0 {
		return invalid()
	}
	if (cmd == "undo" && checkpoint == "") || ((cmd == "checkpoint" || cmd == "diff") && id == "") {
		return invalid()
	}
	workspace := app.WorkspaceRequest{SessionID: id, OpenAIKey: os.Getenv("OPENAI_API_KEY")}
	encoder := json.NewEncoder(stdout)
	encoder.SetIndent("", "  ")
	switch cmd {
	case "project":
		var project app.Project
		project, err = app.DiscoverProject(workspace, deps)
		if err == nil {
			err = encoder.Encode(project)
		}
	case "git":
		var status string
		status, err = app.WorkspaceGitStatus(ctx, workspace, deps)
		if err == nil {
			_, err = io.WriteString(stdout, status)
		}
	case "diff":
		err = app.WriteWorkspaceDiff(ctx, workspace, stdout, deps)
	case "checkpoint":
		var checkpoints []app.WorkspaceCheckpoint
		checkpoints, err = app.ListWorkspaceCheckpoints(workspace, deps)
		if err == nil {
			err = encoder.Encode(checkpoints)
		}
	case "undo":
		err = app.UndoWorkspaceCheckpoint(ctx, app.UndoWorkspaceRequest{CheckpointID: checkpoint, OpenAIKey: workspace.OpenAIKey}, deps)
		if err == nil {
			_, err = fmt.Fprintf(stdout, "Restored checkpoint %s\n", checkpoint)
		}
	case "lsp":
		var result app.LSPResult
		result, err = app.QueryWorkspaceLSP(ctx, workspace, request, enable, func() { fmt.Fprintln(stderr, lspTrustNotice) }, lsp)
		if err == nil {
			err = encoder.Encode(result)
		}
	}
	if err != nil {
		return fail(err)
	}
	return 0
}

func parseLSPRequest(args []string) (app.LSPRequest, error) {
	usage := errors.New("LSP operations: definition|references|hover PATH LINE CHARACTER (zero-based UTF-16); document-symbols|diagnostics PATH; workspace-symbols QUERY")
	if len(args) == 0 {
		return app.LSPRequest{}, usage
	}
	r := app.LSPRequest{Operation: app.LSPOperation(args[0])}
	switch r.Operation {
	case app.LSPDefinition, app.LSPReferences, app.LSPHover:
		if len(args) != 4 {
			return r, usage
		}
		line, err1 := strconv.Atoi(args[2])
		character, err2 := strconv.Atoi(args[3])
		if err1 != nil || err2 != nil || line < 0 || character < 0 {
			return r, usage
		}
		r.Path, r.Line, r.Character = args[1], line, character
	case app.LSPDiagnostics, app.LSPDocumentSymbols:
		if len(args) != 2 {
			return r, usage
		}
		r.Path = args[1]
	case app.LSPWorkspaceSymbols:
		if len(args) != 2 {
			return r, usage
		}
		r.Query = args[1]
	default:
		return r, usage
	}
	return r, nil
}
