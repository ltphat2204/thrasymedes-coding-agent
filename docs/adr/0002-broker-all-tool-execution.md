# Broker direct and programmatic tool execution

Direct calls and nested Code Mode calls share one policy and execution broker. Code Mode runs guest scripts in a separate Go worker with capability-detected OS isolation and explicit restrictions where isolation is limited, since a script interpreter alone cannot enforce host access boundaries.

[Source proposal](../spec/0001-go-coding-harness/rfc.md) · [ADR-0009: M2 isolation and fallback policy](0009-require-verified-isolation-for-code-mode.md)
