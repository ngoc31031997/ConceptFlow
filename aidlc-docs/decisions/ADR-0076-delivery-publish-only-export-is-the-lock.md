# ADR-0076: Bước 21 chỉ xuất bản và bàn giao: không máy kiểm, xuất gói là chốt, AI viết metadata và prompt thumbnail

## Status
Accepted (Creator chốt 2026-12-16). Mục 5 "Màn hình" được thay bởi [ADR-0077](ADR-0077-step21-one-publish-screen-publish-exports-first.md). Thay phần máy kiểm, duyệt metadata, chốt tay và mở khoá của ADR-0068. Phần còn lại của ADR-0068 giữ nguyên: video-assembly ghi gói từ video QC đúng byte, publisher chỉ đăng bản bàn giao và tự kiểm SHA-256, cổng `FinalQCGate` của ADR-0067.

## Date
2026-12-16

## Stage
Application Design (CR-155, bước 21 Xuất & bàn giao)

## Context
Theo ADR-0068, màn bước 21 có khối Input, khối Máy kiểm với khoảng 30 mã `DL-*`, nút "Duyệt metadata", nút chốt `delivery-manifest` riêng và nút mở khoá. Mọi kiểm này chặn xuất, chốt hoặc đăng. Khi dùng, Creator thấy màn lộn xộn và thấy bước này làm lại việc của bước 20: video, phụ đề và giấy phép đã được QC cuối xem xét. Creator chốt (2026-12-16):
- bước này chỉ để xuất bản và bàn giao, không kiểm gì nữa;
- xuất gói là chốt luôn;
- màn gồm ba khối theo việc: Nội dung đăng, Gói bàn giao, Đăng YouTube.

Creator cũng yêu cầu lấy lại hai việc AI từng có ở màn đăng cũ: viết tiêu đề, mô tả, tag, và viết prompt sinh ảnh thumbnail.

## Options Considered
- **Bỏ khối kiểm, giữ chặn tối thiểu ở server.** Server chỉ chặn điều làm gói không dựng được hoặc YouTube không nhận.
  - Strengths: màn gọn; lỗi YouTube hiện trước khi xuất chứ không phải sau một lượt đăng hỏng.
  - Trade-offs: không còn cảnh báo giấy phép sắp hết hạn hay phụ đề đọc nhanh ở bước này.
- **Bỏ hết kiểm, cả ở server.** Chỉ còn cổng QC.
  - Trade-offs: gói xuất được với tiêu đề rỗng hoặc quá dài; lỗi chỉ hiện khi YouTube từ chối lượt đăng.
- **Chỉ ẩn khối kiểm trên giao diện.**
  - Trade-offs: server vẫn chặn mà màn không nói vì sao.

Về chốt:
- **Xuất là chốt.** Gói trọn vẹn tự thành bản bàn giao.
- **Giữ nút chốt riêng.** Thêm một bước mà Creator không cần, vì gói đã xuất chính là thứ được bàn giao.

## Decision
1. **Điều chặn xuất** thay cho máy kiểm. Chỉ còn các mã:
   - `DL-GATE`: cổng QC bước 20 đóng.
   - `DL-LANGUAGE`: ngôn ngữ dự án không có mã phụ đề.
   - `DL-SOURCE-MISSING`: tài liệu chốt thiếu nguồn của gói.
   - `DL-META-TITLE`, `DL-META-DESC`, `DL-META-TAGS`: giới hạn và ký tự YouTube không nhận.

   Toàn màn trả `export_blockers[]` với mỗi mục `{code, fix_step, text}`, và `POST /export` trả `409 checks_failed` khi còn mục nào. Bỏ: `approval` của metadata, `POST /metadata/approve`, các mã cảnh báo (giấy phép, phụ đề, thumbnail, gói, input đã đổi), `delivery_stale`, `license_expired`.
2. **Xuất là chốt.** Khi video-assembly báo `ready`, visual-service kiểm gói trọn vẹn:
   - đủ file của kế hoạch, có băm, có zip khi chọn, `verified`, có `checksums.sha256`;
   - `final-video.mp4` khớp byte với video QC.

   Thiếu một điều thì lượt xuất được ghi `failed` ("Gói không trọn vẹn: …"). Đủ thì bản nháp tự ghi thành bản bàn giao (`release_status.status = approved_after_final_qc`). Nếu việc tự ghi lỗi (ví dụ cổng vừa đóng), lượt xuất vẫn giữ, màn hiện `can_lock`, và `POST /lock` chỉ còn để ghi lại. `POST /lock` không có lượt `ready` khớp bản nháp thì trả `409 nothing_exported`.
3. **Sửa sau khi bàn giao** tự mở bản nháp `version + 1` từ bản bàn giao mới nhất. Bỏ `POST /unlock`. Đăng chờ tới khi bản nháp được xuất (`409 delivery_unexported`). Đang xuất hoặc đang đăng thì không sửa được.
4. **AI** đi qua lượt chạy có xem trước (ADR-0052), kênh `visual_delivery`, `scope = delivery`:
   - `POST /metadata/ai`: prompt `delivery_metadata` từ brief, story, beat, lời thoại; áp dụng ghi `title`, `description`, `tags` vào bản nháp.
   - `POST /thumbnail/prompt`: prompt `thumbnail_design` từ metadata, ngôn ngữ hình bước 8 và khán giả; áp dụng lưu `project_visual.delivery_thumbnail_prompt`. Prompt không thuộc phiên bản bàn giao nào.

   Hai prompt là prompt hệ thống owner `visual`, seed như mọi prompt của visual-service.
5. **Màn hình** gồm: video đã qua QC (kèm lý do cổng đóng và nút "Dùng v{m}" khi có final-qc mới hơn), rồi Nội dung đăng (hai nút AI, metadata, credits, phụ đề, thumbnail), Gói bàn giao (lựa chọn, bảng file gọn, điều chặn xuất kèm nút mở bước sửa, nút xuất), và Đăng YouTube.

## Rationale
Bước 20 là chỗ Creator quyết định video có phát hành được không (ADR-0073). Kiểm lại ở bước 21 chỉ làm chậm và làm rối. Những gì còn chặn đều là điều khiến lượt xuất hoặc lượt đăng hỏng thật, và đều sửa được ngay. Gói đã xuất trọn vẹn chính là thứ được bàn giao, nên một nút chốt riêng không thêm thông tin nào.

## Consequences
- **Positive**: màn gọn theo ba việc; xuất xong là đăng được; AI giúp viết metadata và prompt thumbnail mà không lưu gì trước "Áp dụng kết quả".
- **Negative / Accepted Trade-offs**:
  - Không còn cảnh báo giấy phép sắp hết hạn, phụ đề đọc nhanh, khung thumbnail ngoài video đã chốt ở bước này.
  - Thay đổi thiết lập dự án sau khi chốt không còn chặn lượt đăng.
- **Follow-ups**: không có.

## Related
- Contracts: `docs/contracts/delivery-manifest-v1.md`, `docs/contracts/ai-runs-v1.md`.
- ADR-0068 (phần được thay), ADR-0067, ADR-0073, ADR-0052, ADR-0063.
- ADR-0077 (thay mục 5 "Màn hình").
