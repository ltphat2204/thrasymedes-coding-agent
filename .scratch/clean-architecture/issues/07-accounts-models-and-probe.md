# 07: Accounts, model catalog và probe

**What to build:** Cung cấp các thao tác quản lý account, liệt kê model và probe qua use case.

**Blocked by:** [01 Mở session và chạy turn qua core dùng chung](01-shared-session-turn.md)

**Status:** ready-for-agent

[Spec](../spec.md)

**Implementation:** partial — management/probe API đã có; concrete provider và credential/config storage vẫn được gọi từ app.

- [ ] Giữ cách chọn account, endpoint và model route, cùng output và lỗi CLI hiện tại.
- [ ] Kiểm thử các luồng bằng transport xác định, gồm route hợp lệ và lỗi provider.

## Hiện trạng và phần còn lại

- **Đã có:** [provider management](../../../internal/app/provider_management.go) và [probe](../../../internal/app/probe.go) dùng chung; transport/browser được truyền từ caller. Probe kiểm tra synthetic tool request mà không thực thi tool.
- **Còn thiếu:** đặt management/catalog/probe orchestration sau consumer-owned ports cho provider services và config/credential storage, nối với route ports từ 01. App vẫn gọi concrete `infrastructure/provider` và model constructors; chỉ inject HTTP transport chưa đủ dependency inversion. Giữ account selection, pinned endpoint/model, refresh và no-fallback behavior; không thêm provider mới.
- **Kiểm chứng cần rerun:** `TestStandaloneCustomCatalogAndProbe` trong [management API tests](../../../internal/app/provider_management_test.go); [custom endpoint/catalog/probe](../../../cmd/thras/custom_test.go), [ChatGPT account/catalog](../../../cmd/thras/chatgpt_test.go) và [registration/refresh/logout](../../../cmd/thras/chatgpt_lifecycle_test.go) process regressions. Dùng deterministic transport, gồm HTTP/provider failures và route không hợp lệ; chưa có kết quả rerun cho nhóm này trong baseline reconciliation.
