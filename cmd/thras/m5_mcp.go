package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"sort"

	"thrasymedes/internal/broker"
	"thrasymedes/internal/guidance"
)

func runMCP(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	usage := func() int {
		fmt.Fprintln(stderr, "usage: thras mcp list | mcp load NAME (--stdio /ABSOLUTE/COMMAND [ARGS...] | --http URL) | mcp revoke NAME")
		return 2
	}
	if len(args) == 0 {
		return usage()
	}
	var config broker.MCPConfig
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
	scope, err := guidance.Workspace("")
	if err == nil {
		var b *broker.MCP
		b, err = broker.OpenMCP(scope, os.Getenv("OPENAI_API_KEY"))
		if err == nil {
			switch args[0] {
			case "list":
				var grants []broker.MCPGrant
				grants, err = b.List()
				if err == nil {
					type summary struct {
						Server string   `json:"server"`
						Tools  []string `json:"tools"`
					}
					rows := make([]summary, 0, len(grants))
					for _, grant := range grants {
						row := summary{Server: grant.Server, Tools: make([]string, 0, len(grant.Tools))}
						for name := range grant.Tools {
							row.Tools = append(row.Tools, name)
						}
						sort.Strings(row.Tools)
						rows = append(rows, row)
					}
					sort.Slice(rows, func(i, j int) bool { return rows[i].Server < rows[j].Server })
					err = json.NewEncoder(stdout).Encode(rows)
				}
			case "load":
				err = b.Load(ctx, args[1], config, terminalApproval(os.Stdin, stderr))
				if err == nil {
					_, err = fmt.Fprintln(stdout, "MCP inventory approved.")
				}
			case "revoke":
				err = b.Revoke(args[1])
				if err == nil {
					_, err = fmt.Fprintln(stdout, "MCP grant revoked.")
				}
			}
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
