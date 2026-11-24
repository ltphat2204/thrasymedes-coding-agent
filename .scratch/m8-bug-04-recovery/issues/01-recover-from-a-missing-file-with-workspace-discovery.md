# 01: Recover from a missing file with bounded workspace discovery

**What to build:** An ordinary parent coding session can recover from a missing file by listing the selected workspace, finding the source, and proposing an edit through the existing approval flow. See the [recovery spec](../spec.md) and [M8-AC-01](../../../docs/spec/0001-go-coding-harness/ats.md#m8--level-1-internal-pre-pilot-benchmark-and-core-stabilization).

**Blocked by:** None (can start immediately).

**Status:** ready-for-agent

- [ ] Write a production CLI regression with a scripted provider and record it failing before the fix. From a missing-file read, the provider uses names returned by the Tool Broker to find and read the relevant file; the prompt does not supply the target path.
- [ ] In ordinary parent coding sessions, in both Git-backed and plain workspaces, list the root or a clean relative directory without approval. Return only immediate workspace-relative paths and entry kinds. A valid missing-file read points to discovery without relaxing file-read validation.
- [ ] Verify the listing refuses or excludes absolute paths, traversal, hidden entries and directories, Git metadata and aliases, links, special files, unsafe names, and paths with known credential values. Verify the 256-entry scan cap plus overflow check and the 8 KiB result cap, with truncation reported when either cap is reached and the result may be incomplete.
- [ ] Verify listing is not advertised or dispatched in child sessions, pinned reviews, or Code Mode, including explicitly named requests. Discovery neither modifies the workspace nor widens read, edit, check, or Git authority.
- [ ] Drive the existing edit prompt after discovery. On approval, only permitted source changes and the independent oracle passes; on denial, the pinned workspace is unchanged and the original repair oracle still rejects it. Keep existing confinement and approval regressions green.
- [ ] Verify the locked holdout was sealed before any benchmark-driven tuning without inspecting holdout cases. Use offline evidence only; leave the original BUG-04 attempt and the remaining live slots untouched.
