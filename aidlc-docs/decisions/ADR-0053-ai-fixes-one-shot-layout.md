# ADR-0053: AI sửa bố cục của một shot

**Trạng thái:** Proposed · **Ngày:** 2026-11-29

## Bối cảnh

Shot của bước 11 có thể hỏng ở hai chỗ: dựng khung lỗi (`frame.error`) hoặc bố cục vi phạm máy kiểm (`m-shot-*`, ví dụ chủ thể và vật chính cùng một vị trí, tài sản đặt trong khung mà không nằm trong `asset_refs`). Creator muốn một nút để AI sửa đúng phần bố cục đó. Viết lại shot bằng lượt viết unit (`/units/{vp}/generate`) là không được: lượt đó gửi cả unit, có thể đổi lời lẽ của kịch bản và ghi đè các trường Creator đã sửa.

## Quyết định

1. **Chỉ gửi phần cần cho việc sửa bố cục.** Đầu vào của lượt là shot hiện tại, lỗi khung đã lưu, vấn đề máy kiểm của shot, các tài sản đã duyệt và từ vựng đóng của vị trí và góc máy. Không gửi kịch bản, các unit khác, chi tiết tài sản hay bảng màu. Prompt nhờ vậy ngắn, và AI không có lý do viết lại nghĩa của kịch bản.
2. **Chỉ hai trường được ghi.** Reply phải là `{"composition", "asset_refs"}` và được đọc chặt: khoá lạ, `composition` ngoài từ vựng đóng hoặc có chủ thể và vật chính cùng vị trí, `asset_refs` có mục không phải tài sản đã duyệt, hay tài sản được đặt trong `composition` mà thiếu ở `asset_refs` đều bị từ chối `502` và không ghi gì. Lời thoại, `script_refs`, `shot_purpose`, `action_summary`, `on_screen_text`, `notes` và mọi trường Creator đã sửa không bao giờ đi qua lượt này, nên không thể bị đổi.
3. **Xem trước bằng chữ, không vẽ.** Điểm dừng xem trước trả `{before, after}` của hai trường trên. Creator đọc được thay đổi ngay, không tốn một lần gọi rendering, không có ảnh thử để lỗi, và không ghi gì cho tới khi áp dụng. Khung được vẽ sau khi Creator đã đồng ý với bố cục.
4. **Áp dụng lưu rồi dựng lại khung đúng một lần.** Khi áp dụng, shot được lưu (về `pending`, như mọi lần sửa shot) rồi khung được dựng lại một lần. Nếu rendering từ chối, lỗi nằm ở `frame.error` của shot và lần ghi shot vẫn giữ; không có ảnh giả.
5. **Không tự thử lại.** Reply hỏng thì lượt chuyển `unreadable` và dừng. Creator tự chọn chạy lại hoặc bỏ lượt, cùng nguyên tắc với các lượt AI khác của bước 11 ([ADR-0052](ADR-0052-ai-runs-preview-before-apply.md)).

## Hệ quả

- Một vai AI mới, `storyboard_shot_fix`, chạy qua lượt chạy có xem trước. Không đổi máy kiểm và không đổi cách dựng khung.
- Shot đổi bố cục thì phải được duyệt lại; áp dụng luôn đưa shot về `pending`.
- Nếu Creator sửa shot giữa lúc xem trước và lúc áp dụng, câu trả lời có thể không còn khớp. Theo ADR-0052, áp dụng khi đó bị từ chối, lượt về `unreadable` và không có gì được ghi.