package app

import (
	"context"
	"sort"

	"thrasymedes/internal/infrastructure/broker"
	"thrasymedes/internal/infrastructure/guidance"
	"thrasymedes/internal/usecase/agent"
)

// MCPConfig describes an explicitly selected connection for inventory discovery.
type MCPConfig struct {
	Command []string
	URL     string
}

// MCPInventory exposes only reviewed names, not connection configuration or schemas.
type MCPInventory struct {
	Server string   `json:"server"`
	Tools  []string `json:"tools"`
}

func openMCP(start, openAIKey string) (*broker.MCP, error) {
	workspace, err := guidance.Workspace(start)
	if err != nil {
		return nil, err
	}
	return broker.OpenMCP(workspace, openAIKey)
}

func ListMCP(start, openAIKey string) ([]MCPInventory, error) {
	mcp, err := openMCP(start, openAIKey)
	if err != nil {
		return nil, err
	}
	grants, err := mcp.List()
	if err != nil {
		return nil, err
	}
	rows := make([]MCPInventory, 0, len(grants))
	for _, grant := range grants {
		row := MCPInventory{Server: grant.Server, Tools: make([]string, 0, len(grant.Tools))}
		for name := range grant.Tools {
			row.Tools = append(row.Tools, name)
		}
		sort.Strings(row.Tools)
		rows = append(rows, row)
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i].Server < rows[j].Server })
	return rows, nil
}

// LoadMCP asks the broker to discover and review the exact inventory. A nil
// callback grants no approval; no individual MCP tools are called during load.
func LoadMCP(ctx context.Context, start, openAIKey, name string, config MCPConfig, approve agent.Approve) error {
	mcp, err := openMCP(start, openAIKey)
	if err != nil {
		return err
	}
	return mcp.Load(ctx, name, broker.MCPConfig(config), approve)
}

func RevokeMCP(start, openAIKey, name string) error {
	mcp, err := openMCP(start, openAIKey)
	if err != nil {
		return err
	}
	return mcp.Revoke(name)
}
