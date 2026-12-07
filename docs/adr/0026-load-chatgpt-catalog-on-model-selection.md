# Load the signed-in ChatGPT catalog on entering model selection

Status: accepted · Revision: 2 · Implementation: integrated at `529c26d`; [offline verification and limits](../../.scratch/chatgpt-model-picker/evidence/03-integrated-picker.md), no standalone/live or milestone signoff

For initial setup and `/provider`, entering model selection for the signed-in ChatGPT connection automatically loads its live account-scoped catalog and presents a keyboard picker instead of hidden Model ID entry. Empty/error states offer Retry and Back, not manual fallback. OpenAI API-key and custom-endpoint model entry remain unchanged.

This narrowly supersedes [ADR 0025](0025-separate-tui-setup-defaults-from-session-authority.md)'s no-startup-provider-request rule: local route assessment stays local, but entering ChatGPT model selection permits catalog discovery and ordinary same-registration renewal. Requiring another explicit fetch action avoids automatic network access but keeps an unnecessary step in the signed-in selection flow; hidden manual entry avoids discovery yet requires model knowledge and appears broken. The user chose automatic discovery. Mere provider-view opening/highlighting and valid saved/explicit route startup still do not fetch.

Discovery is not inference, a capability probe, account switching, default publication or session creation. Results remain bound to account/endpoint and are invalidated on drift. Initial completion and later save/open actions retain their separate consent and authority boundaries.

[PRD-0002](../spec/0002-chatgpt-model-picker/prd.md) · [MC acceptance](../spec/0002-chatgpt-model-picker/ats.md) · [M9.1](../milestones/0013-tui-startup-and-saved-default-routes.md). No live activity, release or milestone pass follows from this decision.
