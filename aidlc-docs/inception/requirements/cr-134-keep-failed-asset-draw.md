# CR-134 — Giữ lượt vẽ tài sản bị lỗi khi tự áp dụng

Trạng thái: yêu cầu đã duyệt (2026-12-04). Nhánh `feature/cr-134-keep-failed-asset-draw`.

## Vấn đề

Khi extension bật "Tự áp dụng kết quả AI" (CR-131) và Creator dùng "Vẽ tất cả" ở bước 11, lượt vẽ nào có code không đọc được (trạng thái `unreadable`: không có code, sai tên component, lỗi cú pháp, lỗi dựng hình, sai kit) sẽ bị **Bỏ**: `AiRunDialog` tự gọi `skip()`, lượt chạy chuyển sang `cancelled`, rồi hàng đợi chạy tiếp tài sản kế tiếp.

Lỗi vì vậy mất luôn. Khi vào xem sau, Creator không biết tài sản nào hỏng, hỏng vì sao, và cũng không dùng được nút "Gửi lại kèm lỗi".

## Mục tiêu

Khi tự áp dụng, lượt vẽ tài sản bị lỗi đọc kết quả được **giữ lại** (không Bỏ). Hàng đợi vẫn chạy tiếp tài sản kế tiếp. Sau đó Creator thấy tài sản nào có lỗi, mở ra xem lỗi và chọn "Gửi lại kèm lỗi", "Vẽ lại kèm ghi chú" hoặc "Bỏ".

## Quyết định của Creator (2026-12-04)

1. **Phạm vi:** chỉ áp dụng cho lượt vẽ tài sản ở bước 11 (`draw`, `redraw`, `fix`). Các bước khác giữ cách của CR-131 (lỗi thì Bỏ).
2. **Lỗi kênh** (`failed`: extension hoặc model không trả lời) vẫn **Bỏ** như hiện nay. Chỉ lỗi đọc kết quả (`unreadable`) mới được giữ lại.

## Hiện trạng đã kiểm tra

- visual-service lưu lượt chạy trong Postgres. Lượt `unreadable` có `error` và `error_detail` (`{kind, message, line, snippet}`), và vẫn tính là lượt **đang mở** (`AIRun.open()`). Nghĩa là chỉ cần không gọi Bỏ thì lượt lỗi được giữ, **không cần đổi backend hay schema**.
- `StoryboardAssetDrawDialog` đã mở đúng lượt đang mở của tài sản, và đã có khung lỗi với ba nút.
- Lượt mới cùng đường dẫn sẽ huỷ lượt đang mở trước đó (`cancelOpen`), nên lượt lỗi được giữ sẽ tự mất khi Creator vẽ lại tài sản đó.

## Phạm vi thay đổi (chỉ web-gui)

1. **Hộp thoại vẽ tài sản khi tự áp dụng:** lượt vẽ tài sản ở trạng thái `unreadable` không bị Bỏ. Hộp thoại coi như đã xong lượt đó và báo cho hàng đợi "Vẽ tất cả" để mở tài sản kế tiếp. Lượt `failed` vẫn bị Bỏ, còn lượt `ready` vẫn tự áp dụng như cũ.
2. **Thẻ tài sản:** tài sản có lượt vẽ đang mở ở trạng thái `unreadable` hiện nhãn "Lỗi vẽ · chưa xử lý" kèm loại lỗi (ví dụ "Lỗi cú pháp TSX").
3. **Mở lại:** bấm Vẽ lại hoặc Vẽ trên thẻ đó sẽ mở hộp thoại ngay ở lượt lỗi, với khung lỗi và ba nút hiện có. Lượt lỗi chưa lưu gì vào tài sản, nên hình cũ (nếu có) giữ nguyên.
4. **Test:** unit test web-gui (dùng `fakeAiBridge`, AI giả) cho các trường hợp: tự áp dụng + `unreadable` ở vẽ tài sản → không Bỏ, hàng đợi đi tiếp; tự áp dụng + `failed` → vẫn Bỏ; bước khác + `unreadable` → vẫn Bỏ; thẻ hiện nhãn lỗi; mở thẻ thì thấy khung lỗi.

## Ngoài phạm vi

- Đổi backend, schema hoặc hợp đồng.
- Tự gửi lại kèm lỗi: hệ thống vẫn không tự gửi lại, Creator chọn bước tiếp theo.
- Các bước khác ngoài vẽ tài sản ở bước 11.

## Câu hỏi còn mở

Không có.
