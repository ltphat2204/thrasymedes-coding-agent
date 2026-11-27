// Package mcpadapter wires explicit inventory management, not agent dispatch.
package mcpadapter

import (
	"thrasymedes/internal/infrastructure/broker"
	"thrasymedes/internal/infrastructure/guidance"
	"thrasymedes/internal/usecase/mcp"
)

func Dependencies() mcp.Dependencies {
	return mcp.Dependencies{Open: func(start, key string) (mcp.Inventory, error) {
		workspace, err := guidance.Workspace(start)
		if err != nil {
			return nil, err
		}
		return broker.OpenMCP(workspace, key)
	}}
}
