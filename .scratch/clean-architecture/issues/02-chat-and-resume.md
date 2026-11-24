# 02: Chat và resume qua cùng API session

**What to build:** Dùng chung API session và turn cho `chat` và `resume`, với vòng lặp nhập và render ở presentation.

**Blocked by:** [01 Mở session và chạy turn qua core dùng chung](01-shared-session-turn.md)

**Status:** ready-for-agent

[Spec](../spec.md)

- [ ] Chat giữ luồng nhập và output hiện có.
- [ ] Resume đọc journal cũ và giữ model route đã pin.
- [ ] Recovery báo unknown tool outcome và không chạy lại thao tác đã áp dụng.
