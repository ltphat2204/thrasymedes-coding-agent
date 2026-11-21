# ADR-0012: Pin MCP approval to reviewed tools

Status: Accepted · Version: 1.0

## Context

Asking on every MCP tool call interrupts routine coding. Trusting a server indefinitely would let a later inventory change silently expand its authority.

## Decision

An explicit user-authorized install or first load permits startup/connection and discovery, not tool calls. Show the resolved server configuration and discovered tool definitions for one approval, persisted across sessions. Changes to the command or URL require fresh approval; additions and changed definitions are blocked pending review without disabling unchanged covered tools. Repository content and server metadata cannot grant approval. The Tool Broker still validates and enforces policy on every call. Without a matching grant, do not invoke the tool.

## Consequences

The harness must retain and compare the reviewed scope and allow revocation. This avoids routine reprompting without granting authority to a changing inventory.

See [FSD](../spec/0001-go-coding-harness/fsd.md#mcp), [M5](../milestones/0006-skills-mcp-hooks-and-memory.md), and [ADR-0002](0002-broker-all-tool-execution.md).
