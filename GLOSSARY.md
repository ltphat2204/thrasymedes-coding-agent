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
