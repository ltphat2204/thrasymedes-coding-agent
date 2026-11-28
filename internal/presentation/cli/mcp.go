package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"

	"thrasymedes/internal/app"
)

func runMCP(ctx context.Context, args []string, stdout, stderr io.Writer, deps app.MCPDependencies) int {
	usage := func() int {
		fmt.Fprintln(stderr, "usage: thras mcp list | mcp load NAME (--stdio /ABSOLUTE/COMMAND [ARGS...] | --http URL) | mcp revoke NAME")
		return 2
	}
	if len(args) == 0 {
		return usage()
	}
	var config app.MCPConfig
	switch args[0] {
	case "list":
		if len(args) != 1 {
			return usage()
		}
	case "revoke":
		if len(args) != 2 {
			return usage()
		}
	case "load":
		if len(args) < 4 {
			return usage()
		}
		switch args[2] {
		case "--stdio":
			config.Command = args[3:]
		case "--http":
			if len(args) != 4 {
				return usage()
			}
			config.URL = args[3]
		default:
			return usage()
		}
	default:
		return usage()
	}
	key := os.Getenv("OPENAI_API_KEY")
	var err error
	switch args[0] {
	case "list":
		var rows []app.MCPInventory
		rows, err = app.ListMCP("", key, deps)
		if err == nil {
			err = json.NewEncoder(stdout).Encode(rows)
		}
	case "load":
		err = app.LoadMCP(ctx, "", key, args[1], config, terminalApproval(os.Stdin, stderr), deps)
		if err == nil {
			_, err = fmt.Fprintln(stdout, "MCP inventory approved.")
		}
	case "revoke":
		err = app.RevokeMCP("", key, args[1], deps)
		if err == nil {
			_, err = fmt.Fprintln(stdout, "MCP grant revoked.")
		}
	}
	if errors.Is(err, os.ErrNotExist) {
		err = errors.New("MCP grant not found")
	}
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	return 0
}
