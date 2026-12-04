# CR-131 — Tự áp dụng kết quả AI

Trạng thái: yêu cầu đã duyệt (2026-12-04). Nhánh `feature/cr-131-auto-apply-ai-run`.

## Vấn đề

Mỗi lượt chạy AI (kênh Extension hoặc model của hệ thống) dừng ở màn xem trước. Creator phải bấm "Áp dụng kết quả" thì kết quả mới được lưu. Khi chạy nhiều lượt liền nhau, Creator phải ngồi bấm từng lượt.

## Mục tiêu

Extension có thêm cài đặt **Tự áp dụng kết quả**. Khi bật, lượt chạy nào có kết quả hợp lệ sẽ được áp dụng ngay, rồi chuyển sang việc kế tiếp mà Creator không phải bấm.

## Quyết định của Creator (2026-12-04)

1. Áp dụng cho cả kênh **Extension** và **model của hệ thống**.
2. Chỉ tự áp dụng khi **hộp thoại chạy AI đang mở**. Lượt về sau khi hộp thoại đã đóng thì giữ cách cũ (xem rồi bấm).
3. Không hiện màn xem trước hay thông báo. Kết quả được áp dụng rồi đi tiếp sang việc kế tiếp.
4. Nếu kết quả lỗi hoặc không đọc được: **không áp dụng, không lưu lỗi**, bỏ qua lượt đó và đi tiếp sang việc kế tiếp.

## Phạm vi

- **Extension** (`tools/ai-bridge-extension/`):
  - Trang Cài đặt có thêm ô "Tự áp dụng kết quả". Giá trị lưu trong `chrome.storage.local`, mặc định tắt.
  - Tin `pong` gửi cho trang có thêm `auto_apply` (cập nhật hợp đồng bridge trong `docs/contracts/`).
  - Bản extension đổi `2.6.3` → `2.7.0`.
- **web-gui**:
  - `useAiBridge` đọc `auto_apply`. Khi không có extension thì `auto_apply` là tắt.
  - `AiRunDialog`: khi `auto_apply` bật và lượt chạy đã có kết quả hợp lệ, hộp thoại tự gọi `applyAiRun` rồi xử lý như sau khi bấm "Áp dụng" (gọi `onDone`, hoặc đóng hộp thoại). Nếu kết quả lỗi, hộp thoại đóng mà không áp dụng và không lưu gì.
  - Các màn xem trước riêng (`ScriptRunPreview`, `StoryboardRunPreview`, …) cũng theo cùng quy tắc, nếu chúng có nút áp dụng riêng nằm ngoài `AiRunDialog`.
- Test: unit test cho extension (lưu cài đặt, gửi `pong`) và cho web-gui (tự áp dụng, bỏ qua khi lỗi, không làm gì khi tắt), dùng `fakeAiBridge`.

## Đã xác nhận (2026-12-04)

- **"Next qua kế tiếp"** được hiểu là: áp dụng xong hoặc bỏ qua xong thì hộp thoại đóng (hoặc gọi `onDone`), và hàng đợi extension chạy tiếp mục kế tiếp như bây giờ. **Không** tự bấm Chạy AI cho phần hay bước tiếp theo. Creator: đúng.
- Cài đặt nằm trong extension, nên nếu không cài extension thì model của hệ thống **không** tự áp dụng. Creator: được.

## Ngoài phạm vi

- Tự áp dụng khi hộp thoại đã đóng hoặc khi đang ở bước khác.
- Đổi backend: `applyAiRun` vẫn dùng endpoint hiện có.
