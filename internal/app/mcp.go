package app

import (
	"context"

	"thrasymedes/internal/usecase/agent"
	"thrasymedes/internal/usecase/mcp"
)

type MCPConfig = mcp.Config
type MCPInventory = mcp.Row
type MCPDependencies = mcp.Dependencies

func ListMCP(start, openAIKey string, d MCPDependencies) ([]MCPInventory, error) {
	return mcp.List(start, openAIKey, d)
}

// LoadMCP reviews the exact discovered connection/inventory before saving it.
// A nil callback grants no approval. Load never invokes individual MCP tools.
func LoadMCP(ctx context.Context, start, openAIKey, name string, config MCPConfig, approve agent.Approve, d MCPDependencies) error {
	return mcp.Load(ctx, start, openAIKey, name, config, approve, d)
}

func RevokeMCP(start, openAIKey, name string, d MCPDependencies) error {
	return mcp.Revoke(start, openAIKey, name, d)
}
