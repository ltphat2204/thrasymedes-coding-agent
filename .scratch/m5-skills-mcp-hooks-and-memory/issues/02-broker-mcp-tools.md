# 02: Broker MCP tools

**Status:** resolved

**Blocked by:** None. Configuration and approval rules are recorded in [ADR-0012](../../../docs/adr/0012-pin-mcp-approval-to-reviewed-tools.md).

- [x] Connect to explicitly configured stdio and HTTP servers using the official MCP Go SDK. Server configuration, start/connect, and tool authority are separate; workspace content must not grant any of them.
- [x] Discover tool definitions without bulk prompt injection. Persist one approval for the displayed server configuration and inventory across sessions. Reapproval is required after command/URL changes; block new or changed tools while allowing unchanged covered tools without reprompting. Namespace tools, validate input, apply broker risk and approval rules, and persist bounded outcomes. Define cancellation, timeouts and process cleanup.
- [x] Test both transports with controlled servers. Verify denial before effects, missing or malformed tools, scoped/limited results, cancellation, and no credential forwarding outside the authorized connection.

[Parent spec](../spec.md) · [FSD: MCP](../../../docs/spec/0001-go-coding-harness/fsd.md#mcp)
