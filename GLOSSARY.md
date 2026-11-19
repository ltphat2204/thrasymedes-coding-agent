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

**Project check**:
A developer-configured command that verifies a property of the project, such as whether its tests pass.

**Unknown tool outcome**:
A tool action recorded as started but without a recorded result. It is not evidence of success, failure, or rollback.

**Provider account**:
The identity Thrasymedes uses to access a model service. It is distinct from the limit or budget that pays for its requests.

**Model route**:
The combination of a service endpoint, provider account, and model selected for a session. The same model name on another account or endpoint is a different route.

**Custom route pool**:
A set of compatible custom model routes authorized to share new session workload. A pool does not combine subscription allowances or change an existing session's route.

**Live model catalog**:
The models a service lists for the selected provider account and endpoint. A listing does not confirm that a model supports Thrasymedes' tools.
