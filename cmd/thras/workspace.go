package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"

	"thrasymedes/internal/app"
	"thrasymedes/internal/broker"
	"thrasymedes/internal/codeintel"
	"thrasymedes/internal/projectintel"
	"thrasymedes/internal/session"
)

const lspTrustNotice = "LSP opt-in trusts the TypeScript toolchain; it is not OS-sandboxed."

func workspaceCommand(ctx context.Context, cmd string, args []string, stdout, stderr io.Writer) int {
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
	var request codeintel.Request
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
	if cmd == "undo" {
		if checkpoint == "" {
			return invalid()
		}
		id, err = session.CheckpointOwner(checkpoint)
		if err != nil {
			return fail(err)
		}
	} else if (cmd == "checkpoint" || cmd == "diff") && id == "" {
		return invalid()
	}
	cwd, err := os.Getwd()
	if err == nil {
		cwd, err = filepath.EvalSymlinks(cwd)
	}
	if err != nil {
		return fail(errors.New("could not determine the workspace directory"))
	}
	info, err := os.Stat(cwd)
	if err != nil {
		return fail(errors.New("could not identify the workspace directory"))
	}
	var header session.Header
	var checkpoints []session.Checkpoint
	var log *session.Log
	if cmd == "undo" {
		log, err = session.Open(id, info)
		if err != nil {
			return fail(err)
		}
		defer log.Close()
		header = log.Header
	} else if id != "" {
		header, checkpoints, err = session.InspectWorkspace(id, info)
		if err != nil {
			return fail(err)
		}
	}
	var tools *broker.Workspace
	if id != "" {
		cwd, err = app.SelectWorkspace(header, cwd)
		if err == nil {
			tools, err = broker.OpenForSession(cwd, "", header, os.Getenv("OPENAI_API_KEY"))
		}
	} else {
		tools, err = broker.Open(cwd, "", os.Getenv("OPENAI_API_KEY"))
	}
	if err != nil {
		return fail(err)
	}
	defer tools.Close()
	encoder := json.NewEncoder(stdout)
	encoder.SetIndent("", "  ")
	switch cmd {
	case "project":
		var project projectintel.Project
		project, err = projectintel.Discover(cwd)
		if err == nil {
			err = encoder.Encode(project)
		}
	case "git":
		var status string
		status, err = tools.GitStatus(ctx)
		if err == nil {
			_, err = io.WriteString(stdout, status)
		}
	case "diff":
		err = session.WriteWorkspaceDiff(ctx, stdout, checkpoints)
	case "checkpoint":
		if checkpoints == nil {
			checkpoints = []session.Checkpoint{}
		}
		err = encoder.Encode(checkpoints)
	case "undo":
		err = tools.Undo(ctx, log, checkpoint)
		if err == nil {
			_, err = fmt.Fprintf(stdout, "Restored checkpoint %s\n", checkpoint)
		}
	case "lsp":
		fmt.Fprintln(stderr, lspTrustNotice)
		if err = tools.EnableLSP(); err == nil {
			var result codeintel.Result
			result, err = tools.LSP(ctx, request)
			if err == nil {
				err = encoder.Encode(result)
			}
		}
	}
	if err != nil {
		return fail(err)
	}
	return 0
}

func parseLSPRequest(args []string) (codeintel.Request, error) {
	usage := errors.New("LSP operations: definition|references|hover PATH LINE CHARACTER (zero-based UTF-16); document-symbols|diagnostics PATH; workspace-symbols QUERY")
	if len(args) == 0 {
		return codeintel.Request{}, usage
	}
	r := codeintel.Request{Operation: codeintel.Operation(args[0])}
	switch r.Operation {
	case codeintel.Definition, codeintel.References, codeintel.Hover:
		if len(args) != 4 {
			return r, usage
		}
		line, err1 := strconv.Atoi(args[2])
		character, err2 := strconv.Atoi(args[3])
		if err1 != nil || err2 != nil || line < 0 || character < 0 {
			return r, usage
		}
		r.Path, r.Line, r.Character = args[1], line, character
	case codeintel.Diagnostics, codeintel.DocumentSymbols:
		if len(args) != 2 {
			return r, usage
		}
		r.Path = args[1]
	case codeintel.WorkspaceSymbols:
		if len(args) != 2 {
			return r, usage
		}
		r.Query = args[1]
	default:
		return r, usage
	}
	return r, nil
}
