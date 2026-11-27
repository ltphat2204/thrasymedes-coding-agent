# 10: Resources, preferences và memory

**What to build:** Đưa các thao tác cấu hình và project memory qua API chung.

**Blocked by:** [01 Mở session và chạy turn qua core dùng chung](01-shared-session-turn.md)

**Status:** ready-for-agent

[Spec](../spec.md)

**Implementation:** partial — resources/preferences/memory API đã có; resolution/storage và data contracts còn infrastructure-bound.

- [ ] Resources và preferences giữ thứ tự ưu tiên, scope và hành vi CLI hiện có.
- [ ] Memory giữ provenance và đọc được dữ liệu cũ.

## Hiện trạng và phần còn lại

- **Đã có:** [resources/preferences](../../../internal/app/resources.go), [historical preferences](../../../internal/app/guidance.go) và [memory lifecycle](../../../internal/app/memory.go) được CLI gọi qua API chung.
- **Còn thiếu:** chuyển resolution và storage I/O của guidance/session/project memory vào adapters được inject qua consumer-owned ports. Thay các public infrastructure aliases (`Instructions`, `Skills`, `PreferenceSnapshot`, `PreferenceHistory`, `MemoryRecord`) bằng inward-facing contracts. Giữ precedence, scope, provenance, explicit lifecycle và khả năng đọc records cũ; memory không trở thành nguồn cấp approval.
- **Kiểm chứng cần rerun:** [guidance/trust/preferences](../../../cmd/thras/guidance_test.go), [historical preferences](../../../cmd/thras/preferences_history_test.go), và [memory provenance/lifecycle/approval isolation](../../../cmd/thras/memory_test.go). Đây là existing regression targets; audit chưa rerun nhóm này.
