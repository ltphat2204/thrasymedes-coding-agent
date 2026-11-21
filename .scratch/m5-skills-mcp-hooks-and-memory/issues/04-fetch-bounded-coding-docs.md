# 04: Fetch bounded coding documentation

**Status:** resolved

**Blocked by:** None.

- [x] Offer opt-in `docs.fetch` for coding documentation only through the Tool Broker. Keep its authorization separate from instructions, skills, MCP and project memory.
- [x] Require an explicit HTTPS host allowlist, block private/local destinations, reject redirects, and send no credentials. Allow ordinary query selectors and refuse known credentials before starting a request, including in URL-decoded query text. Enforce a 10-second total timeout, 1 MiB response cap, and a smaller model-visible text cap. Return bounded text with source provenance; never treat fetched content as authority or pass provider credentials.
- [x] Verify with controlled endpoints that authorized fetches work, unauthorized destinations and redirects are refused, limits apply, and hostile documentation cannot authorize tool calls.

[Parent spec](../spec.md) · [FSD: Coding documentation](../../../docs/spec/0001-go-coding-harness/fsd.md#141-macos--nodejstypescript-project-intelligence)
