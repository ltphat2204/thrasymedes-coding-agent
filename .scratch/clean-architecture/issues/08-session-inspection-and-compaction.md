# 08: Context, compaction, handoff và trace

**What to build:** Cho CLI và caller khác đọc chứng cứ session và thực hiện compaction hoặc handoff qua API chung.

**Blocked by:** [02 Chat và resume qua cùng API session](02-chat-and-resume.md)

**Status:** ready-for-agent

[Spec](../spec.md)

- [ ] Giữ output context, trace và khả năng đọc dữ liệu đã lưu.
- [ ] Compaction giữ quy tắc compaction boundary và checkpoint. Handoff giữ nội dung và không chuyển approval.
