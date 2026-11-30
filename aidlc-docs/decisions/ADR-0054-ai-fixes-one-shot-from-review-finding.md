# ADR-0054: AI sửa một shot theo một vấn đề rà soát

**Trạng thái:** Proposed · **Ngày:** 2026-11-30

## Bối cảnh

Rà soát storyboard (bước 11, `storyboard_review`) chỉ đưa cho Creator câu sửa `fix` một câu cho từng vấn đề. Nhiều vấn đề của shot nằm ở trường có cấu trúc (`composition`, `on_screen_text`, `asset_refs`) hoặc cần sửa nhiều trường cùng lúc. Ví dụ SH-003 tả AST-OBSERVER-001 khác với SH-002: phải sửa `shot_purpose`, `composition` và `action_summary` của SH-003 cho khớp. Hiện Creator chỉ sửa tay hoặc chấp nhận kèm lý do.

[ADR-0053](ADR-0053-ai-fixes-one-shot-layout.md) đã có lượt AI sửa bố cục, nhưng chỉ cho vấn đề máy kiểm (`m-shot-*`) và chỉ ghi `composition` và `asset_refs`. Vấn đề rà soát là vấn đề biên tập, phạm vi rộng hơn, nên cần một lượt riêng. Viết lại shot bằng lượt viết unit (`/units/{vp}/generate`) vẫn không được, vì lượt đó gửi cả unit và ghi đè trường Creator đã sửa.

## Quyết định

1. **Năm trường được ghi.** Lượt AI đọc và ghi đúng `shot_purpose`, `composition`, `action_summary`, `on_screen_text`, `asset_refs`. Đây là các trường nội dung mà một vấn đề biên tập có thể trỏ tới. Trường khác giữ nguyên, với lý do riêng:
   - `shot_id`: mã định danh do dự án cấp, đổi sẽ làm gãy vấn đề, khung và liên kết đang trỏ tới shot.
   - `script_refs`: liên kết với kịch bản đã chốt; đổi nó làm lệch ánh xạ shot với câu thoại và beat.
   - `notes`: ghi chú của Creator, không phải nội dung do AI viết.
   - `status`: trạng thái do ứng dụng quản lý; chỉ lượt áp dụng mới đưa shot về `pending`.
2. **Reply đọc chặt.** Reply phải có đúng năm khoá trên, không khoá lạ, và kiểm bằng `checkShotLayout` như ADR-0053 (vị trí và góc máy trong từ vựng đóng, chủ thể và vật chính khác vị trí, tài sản đặt trong khung phải nằm trong `asset_refs`, mọi `asset_refs` phải là tài sản đã duyệt). Sai thì reply bị từ chối `502`, không ghi gì.
3. **Trường Creator đã sửa không bị ghi đè.** Trường nào nằm trong `creator_fields` của shot được giữ nguyên; bản xem trước liệt kê chúng trong `creator_kept` để Creator thấy lượt đã bỏ qua gì.
4. **Vấn đề biên tập chỉ đi qua lượt này khi trỏ tới shot.** Vấn đề của tài sản (`AST-xxx`) và của unit (`VP-xxx`) giữ nguyên «Áp dụng gợi ý» và «Chấp nhận kèm lý do». Lượt này chỉ mở cho vấn đề có `unit_key` là một shot (`SH-xxx`) đang tồn tại; vấn đề khác trả `400`.
5. **Xem trước trước khi ghi.** Điểm dừng xem trước trả `{before, after}` của những trường có đổi, không ghi và không gọi rendering. Lượt chạy đi theo mẫu một nút + kênh mặc định + xem trước của [ADR-0052](ADR-0052-ai-runs-preview-before-apply.md), giống ADR-0053.
6. **Áp dụng bị từ chối khi shot đã đổi.** Lúc áp dụng, nếu shot đã khác so với lúc xem trước, lượt trả `409 shot_changed_since_preview` và không ghi gì. Creator chạy lại lượt để xem bản mới. Lý do: bản xem trước chỉ đúng với shot tại thời điểm nó được tạo; ghi đè lên một shot đã đổi sẽ làm mất chỉnh sửa vừa rồi của Creator mà họ chưa thấy.
7. **Dựng lại khung đúng một lần, khi cần.** Sau khi áp dụng, shot về `pending` và vấn đề chuyển `fixed`. Nếu `composition`, `asset_refs` hoặc `on_screen_text` đổi, khung được dựng lại một lần. Các trường còn lại không đổi hình khung nên không kích hoạt dựng lại. Lượt rà soát sau sẽ xét lại vấn đề.
8. **Guard trước khi gọi model.** AI sẵn sàng; vấn đề tồn tại (không → `404 unknown_finding`) và đang `open`, và `unit_key` là shot tồn tại (không, hoặc vấn đề đã đóng → `400 finding not applicable`); danh sách tài sản đã duyệt (không → `409 asset_list_not_approved`); unit không đang chạy lượt khác (→ `409`). Mọi guard chạy trước lần gọi model, nên lỗi không tốn lượt AI.
9. **Không tự thử lại.** Reply hỏng thì lượt chuyển `unreadable` và dừng; Creator tự chọn chạy lại hoặc bỏ lượt, cùng nguyên tắc với các lượt AI khác của bước 11.

## Hệ quả

- Vai AI mới `storyboard_finding_fix` (hằng `PromptRoleStoryboardFindingFix`), có prompt seed riêng trong visual-service.
- Route `POST /v1/projects/{id}/storyboard/findings/{finding}/ai-fix`, thân `{"note": "..."}`, qua middleware AI bên ngoài như route sửa shot; api-gateway chỉ proxy đường dẫn này. Trả toàn màn `StoryboardScreen`. Xem [`storyboard-v1.md`](../../docs/contracts/storyboard-v1.md).
- Xem trước trả `{finding_id, shot_id, before, after, changed, creator_kept}`.
- Không đổi máy kiểm, không đổi cách dựng khung, không đổi cách áp dụng vấn đề tài sản và unit.
- Quan hệ với ADR-0053: ADR này **mở rộng về mặt nội dung** và **không thay thế** ADR-0053. Lượt sửa bố cục của máy kiểm (`storyboard_shot_fix`, hai trường) vẫn như ADR-0053. Lượt mới (`storyboard_finding_fix`, năm trường) dùng cùng cơ chế chặn, xem trước và từ chối khi shot đã đổi.
