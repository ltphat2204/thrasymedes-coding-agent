# Own the Go coding harness

Thrasymedes owns its agent loop, context policy, tool dispatch, and session events in Go. This gives the harness control over permissions, recovery, and observable tool behavior while reusing standard libraries for integrations. Embedding another agent or invoking its CLI would delegate those semantics to a separate runtime.

[Source proposal](../spec/0001-go-coding-harness/rfc.md)
