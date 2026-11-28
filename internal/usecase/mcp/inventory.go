// Package mcp owns explicit inventory consent, not model tool execution.
// Reviewed grants permit calls without additional per-call prompts; runtime
// revalidation and direct/nested execution remain on the prepared-action path.
package mcp

import (
	"context"
	"errors"
	"fmt"
	"sort"

	values "thrasymedes/internal/domain/mcp"
	"thrasymedes/internal/usecase/agent"
)

type Config = values.Config
type Grant = values.Grant

// Review is prepared by the adapter after bounded discovery, resolution and
// credential/control-character checks. Inventory describes this exact Grant,
// not a later rediscovery or model-selected connection.
type Review struct {
	Workspace string
	Inventory string
	Grant     Grant
}

type Inventory interface {
	Discover(context.Context, string, Config) (Review, error)
	Save(Grant) error
	List() ([]Grant, error)
	Revoke(string) error
}

type Dependencies struct {
	// Open discovers the enclosing user-selected workspace, unlike standalone LSP.
	Open func(start, redactionKey string) (Inventory, error)
}

func (d Dependencies) open(start, key string) (Inventory, error) {
	if d.Open == nil {
		return nil, errors.New("MCP inventory dependencies are required")
	}
	return d.Open(start, key)
}

type Row struct {
	Server string   `json:"server"`
	Tools  []string `json:"tools"`
}

func List(start, key string, d Dependencies) ([]Row, error) {
	inventory, err := d.open(start, key)
	if err != nil {
		return nil, err
	}
	grants, err := inventory.List()
	if err != nil {
		return nil, err
	}
	rows := make([]Row, 0, len(grants))
	for _, grant := range grants {
		row := Row{Server: grant.Server, Tools: make([]string, 0, len(grant.Tools))}
		for name := range grant.Tools {
			row.Tools = append(row.Tools, name)
		}
		sort.Strings(row.Tools)
		rows = append(rows, row)
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i].Server < rows[j].Server })
	return rows, nil
}

func Load(ctx context.Context, start, key, name string, cfg Config, approve agent.Approve, d Dependencies) error {
	inventory, err := d.open(start, key)
	if err != nil {
		return err
	}
	return ReviewInventory(ctx, inventory, name, cfg, approve)
}

// ReviewInventory authorizes only discovery until approval covers the exact
// resolved connection and inventory. Denial/cancellation must never save a grant.
func ReviewInventory(ctx context.Context, inventory Inventory, name string, cfg Config, approve agent.Approve) error {
	if !values.ValidServerName(name) {
		return errors.New("invalid MCP server name")
	}
	if approve == nil {
		return errors.New(agent.ApprovalUnavailable)
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	review, err := inventory.Discover(ctx, name, cfg)
	if err != nil {
		return err
	}
	prompt := fmt.Sprintf("Approve this external MCP server and tool inventory for workspace %q?\nReviewed tools may receive model-supplied data without further prompts. Stdio servers run as your user, outside the workspace broker sandbox.\n%s", review.Workspace, review.Inventory)
	if err := ctx.Err(); err != nil {
		return err
	}
	if approve(ctx, prompt) != agent.Approved || ctx.Err() != nil {
		return errors.New("MCP inventory approval not granted")
	}
	return inventory.Save(review.Grant)
}

func Revoke(start, key, name string, d Dependencies) error {
	inventory, err := d.open(start, key)
	if err != nil {
		return err
	}
	return inventory.Revoke(name)
}
