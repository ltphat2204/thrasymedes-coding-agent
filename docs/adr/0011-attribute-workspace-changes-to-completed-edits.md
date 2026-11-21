# Attribute workspace changes to completed edits

A dirty checkout can contain user, agent, and project-check changes in the same file. Journal each approved broker edit separately and review only completed, attributable changes rather than the live Git diff; when edits cannot be reliably separated, report ambiguity. Direct undo is an explicit restore of a matching postimage, not a reset, and an interrupted edit or restore remains unknown even when its expected bytes are present.

[M4 milestone](../milestones/0005-code-intelligence-and-workspace.md) · [Workspace behavior](../spec/0001-go-coding-harness/fsd.md#142-workspace-selection-adr-0004)
