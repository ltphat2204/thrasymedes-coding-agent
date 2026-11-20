# Thrasymedes

Thrasymedes helps developers complete and verify coding tasks in a local workspace.

## Language

**Session**:
The record of a developer's conversation with Thrasymedes and the actions taken in one workspace. A session can span multiple turns and CLI invocations.

**Turn**:
One user instruction and the agent activity in response to it, ending in a reply, a stop, or a failure.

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

**Custom route pool**:
A legacy configuration of compatible custom routes for automatic assignment. `round_robin` pools are unsupported; select a provider or endpoint and model directly. Existing sessions retain their pinned concrete route.

**Live model catalog**:
The models a service lists for the selected provider account and endpoint. A listing does not confirm that a model supports Thrasymedes' tools.
