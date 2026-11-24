# 01: Mở session và chạy turn qua core dùng chung

**What to build:** Chạy `thras run` qua ranh giới domain, use case, infrastructure và CLI presentation. Cho phép caller độc lập với terminal chạy cùng luồng.

**Blocked by:** None (can start immediately)

**Status:** ready-for-agent

[Spec](../spec.md)

- [ ] CLI giữ flags, mặc định, exit code và output text/JSON/JSONL.
- [ ] Caller độc lập nhận stream qua sự kiện có kiểu, trả lời approval và hủy turn qua context.
- [ ] Luồng đi qua provider, Tool Broker và journal. Điểm vào `codemode-worker` vẫn hoạt động.
