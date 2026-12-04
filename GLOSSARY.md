# Thrasymedes

Thrasymedes helps developers complete and verify coding tasks in a local workspace.

## Language

**Session**:
The record of a conversation with Thrasymedes and the actions taken in one workspace. A developer's session can span multiple turns and CLI invocations.

**Child session**:
A fresh session that carries out a bounded part of a parent session's coding task in the same workspace. It has its own conversation and action record.

**Writer lease**:
Exclusive write ownership for a Thrasymedes run in one workspace. It prevents competing Thrasymedes writes but does not approve any edit or control changes made outside Thrasymedes.

**Turn**:
One user instruction and the agent activity in response to it, ending in a reply, a stop, or a failure.

**Task attempt**:
One execution of an evaluation case from a pinned starting state. A task attempt can span multiple turns or sessions.

**Locked holdout**:
Evaluation cases whose final inputs and grading criteria are frozen before tuning and withheld from development. They are reserved for milestone evaluation.

**Diagnostic benchmark**:
A bounded evaluation used to identify weaknesses, make targeted changes, and verify their effects. Completing its report does not imply that the CLI has cleared its required verification.

**Internal TUI acceptance**:
Maintainer verification that real tasks can finish through the TUI and that the CLI's permissions, approvals and recovery semantics still apply. It does not require external participants.

**Developer pilot**:
A limited, opt-in evaluation of real developer work after internal acceptance. The TUI is the primary interface; the CLI remains available for support.

**Matched regression**:
A comparison of two pinned builds on the same evaluation cases, with materially comparable workspace and tool access and the same evaluation rules. Identical tool names are not required.

**Fixture qualification**:
Evidence that an evaluation case has valid grading criteria and an executable route under its declared conditions. A scripted qualification does not establish independent model success.

**Signoff preflight**:
The readiness assessment of frozen evaluation inputs, comparable execution conditions, isolation and required evidence before a milestone evaluation. A passing preflight makes the evaluation eligible for separate authorization; it is not a milestone pass.

**Evaluation custodian**:
The role responsible for private evaluation inputs, their provenance, grading criteria and retained evidence. Its disclosures preserve the separation between evaluation and product tuning.

**Neutral starting point**:
Ordinary project information that gives both builds a way to begin an evaluation case without identifying the repair or listing the files that need to change.

**Compaction boundary**:
A point between model requests where no tool call is awaiting an outcome. It can occur within a turn.

**Compaction checkpoint**:
An accepted summary and the exchanges it replaces in the model's view. A compaction checkpoint is not a workspace checkpoint.

**Direct mode**:
A session works in the developer's existing checkout, which may already contain user changes.

**Managed worktree**:
A separate checkout assigned to a session on a task branch. It starts without the developer's uncommitted changes and is not a sandbox.

**Agent-only change**:
A change attributable to a completed, authorized agent edit, including an approved edit made through Code Mode. User edits, project-check side effects, and unknown tool outcomes are not agent-only changes.

**Workspace checkpoint**:
A record of a completed, authorized edit and the before-and-after state needed to determine whether it can be undone. One checkpoint covers one file edit, not a whole turn or Code Mode script.

**Session auto-write**:
An explicit authorization when starting a session for the main agent to make eligible direct file edits without per-edit approval. It does not authorize commands or Git actions and does not carry over on resume.

**Handoff**:
A durable record of a completed work unit's decisions, recorded verification evidence, and next work that a developer can carry into a fresh session in the same workspace. It does not transfer approvals.

**Adaptive workflow**:
Thrasymedes' default selection of engineering phases for a coding task. A direct change can skip optional phases without waiving approval requirements.

**Execution posture**:
The level of safety and verification appropriate to the task's risk, separate from which engineering phases it needs.

**Ticket**:
A verifiable slice of a coding task with its own acceptance criteria and, when committed, its own Git commit. A ticket is ready only when its dependencies have cleared their gates.

**Fresh review**:
An independent assessment of pinned changes against the specification and project standards in a new read-only session. The reviewer receives verification evidence, not the implementer's conversation.

**Human gate**:
A recorded decision only a developer can make before a workflow advances or a proposed Git action can run. Leaving and reopening the task does not resolve the decision.

**Git proposal**:
One specific commit, push, or pull request action presented for developer approval. Approval applies only to the reviewed action and content, and does not authorize another action.

**Trusted disposable workspace**:
A workspace whose code the developer trusts to run with their privileges and whose contents can be discarded without losing work they need to keep.

**Tool Broker**:
The authority that evaluates and executes tool requests within the developer's permissions.

**Code Mode**:
A way for Thrasymedes to request several tool actions in one script and return a summary with a reference to the individual outcomes.

**Nested tool call**:
A request made by a Code Mode script. The Tool Broker evaluates it separately from the request to run the script.

**Project check**:
A command that verifies a property of the project, such as whether its tests pass. Thrasymedes can discover it from the project or the developer can configure it explicitly; running it requires approval.

**Unknown tool outcome**:
A tool action recorded as started but without a recorded result. It is not evidence of success, failure, or rollback.

**Provider account**:
The identity Thrasymedes uses to access a model service. It is distinct from the limit or budget that pays for its requests.

**Active ChatGPT account**:
The ChatGPT account the developer has explicitly selected for plan-backed requests. It is distinct from the account pinned to an existing session.

**Model route**:
The combination of a service endpoint, provider account, and model selected for a session. The same model name on another account or endpoint is a different route.

**Default model route**:
The developer's explicitly saved model route for new sessions without an invocation override. Changing it does not change the route pinned to an existing session.
_Avoid_: Last-used model, remembered login

**Connection setup**:
The developer's selection of a model route and provision of its local access prerequisites before starting a new session. Completing setup does not establish that the provider accepts the credentials or supports the selected model and tools.

**Setup draft**:
The provisional connection and model choices in connection setup. A setup draft, including a locally suggested connection, is not a saved default model route or a session pin.

**Local input ceiling**:
The maximum input Thrasymedes will submit on a model route whose limits are not known. It is not a claim about what the service accepts.

**Custom route pool**:
A legacy configuration of compatible custom routes for automatic assignment. `round_robin` pools are unsupported; select a provider or endpoint and model directly. Existing sessions retain their pinned concrete route.

**Live model catalog**:
The models a service lists for the selected provider account and endpoint. A listing does not confirm that a model supports Thrasymedes' tools.
