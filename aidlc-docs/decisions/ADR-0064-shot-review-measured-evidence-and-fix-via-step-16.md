# ADR-0064: bước 17 review shot bằng máy đo mp4 và AI chữ, sửa shot bằng cách quay về bước 16

## Status
Proposed (chờ Creator duyệt cùng design CR-142).

## Date
2026-12-06

## Stage
Application Design (CR-142, bước 17 Review shot & sửa)

## Context
Bước 17 duyệt mp4 từng shot do bước 16 render (ADR-0063). Tài liệu `shot-review` thuộc visual-service theo ADR-0063 và lưu theo ADR-0060 (bảng `shot_review_versions`, không event).

Hai câu hỏi chưa có lời đáp ở các ADR trước:

1. **Lấy bằng chứng gì về shot đã render.** Đã đọc code: llm-service `POST /v1/chat` chỉ nhận chữ (`ChatRequest.user`, `system`; `provider.py` gửi `{"role":"user","content": <chuỗi>}`); danh mục model (`modelcatalog.py`) không có cờ đọc ảnh; extension AI Bridge không gửi ảnh. Không model nào trong danh mục đã được xác minh đọc ảnh. Creator quyết định: AI không đọc ảnh ở CR này.
2. **"Sửa" là gì.** Tài liệu bước 16 đã chốt không sửa được (ADR-0060); bước 17 không được ghi chéo vào tài liệu của bước khác.

## Options Considered

### Bằng chứng về shot
- **E1: ba lớp. (1) máy đo tất định: rendering đo mp4 bằng ffprobe/ffmpeg (thời lượng, kích thước, fps, có hình/tiếng, đoạn đen, đoạn đứng yên), trả số liệu thô; visual-service so với timeline, motion-spec, storyboard và sinh issue `source: machine`. (2) Creator xem video, quyết định, thêm issue tay. (3) AI tuỳ chọn, chỉ đọc chữ/JSON (motion-spec, timeline, số đo), viết issue dễ hiểu và cách sửa.**
  - Strengths: không đổi llm-service, không phụ thuộc model đọc ảnh; số đo lặp lại được và kiểm thử được; AI có số liệu thật để nói thay vì đoán.
  - Trade-offs: máy và AI không thấy lỗi thẩm mỹ (bố cục, màu, "trông như bề mặt cứng"): chỉ Creator thấy. Ngưỡng đo là đề xuất, chưa đo trên render thật.
- **E2: AI đọc khung trích (ảnh).**
  - Trade-offs: phải thêm `images` vào `/v1/chat`, cờ `vision` vào danh mục, xử lý kênh không gửi được ảnh; chưa có model nào được xác minh. Creator đã bỏ hướng này ở CR này.
- **E3: chỉ Creator xem, không máy đo.**
  - Trade-offs: lỗi đo được (lệch thời lượng, khung đen, hình đứng yên, chữ hiện quá ngắn) dễ sót khi xem bằng mắt.

### Sửa shot
- **F1: issue → Creator gửi sang bước 16 (issue thành `fixing`, ghi chú điền sẵn) → bước 16 mở khoá, sửa, render lại, chốt lại → bước 17 thấy bản chốt mới, "Dùng v{m}", shot có render mới về "Chưa xem" và được đo lại, issue giữ `fixing` tới khi Creator bấm "Đã xử lý".**
  - Strengths: không ghi chéo tài liệu; lịch sử issue giữ trong `history`; Creator quyết khi nào lỗi hết.
  - Trade-offs: mỗi vòng sửa phải chốt lại bước 16; ghi chú đi qua giao diện (tham số khi mở bước 16), không lưu ở bước 16.
- **F2: bước 17 gọi render lại trực tiếp** (ghi vào `shot_production`).
  - Trade-offs: phá ADR-0060 (bước 17 ghi vào bản của bước 16), mp4 mới không qua máy kiểm và chốt của bước 16.

## Decision
**E1 và F1.**

- rendering có route nội bộ đồng bộ `POST /internal/v1/projects/{id}/animation/measure` (ffprobe + ffmpeg `blackdetect`, `freezedetect`), trả số liệu thô, không phán quyết, không ghi file.
- visual-service áp luật `RV-M-*` của contract lên số đo và sinh issue `source: machine` (trường `rule` ghi mã luật) trong cùng bảng issue; không thêm issue trùng khi đã có issue chưa đóng cùng shot và luật; không tự đóng issue. Ngưỡng nằm ở cấu hình visual-service, là đề xuất chưa đo.
- Vai AI `shot_review` (bước kênh `visual_shot_review`) chỉ nhận chữ/JSON, reply `{shot_id, issues:[{severity, issue, action}]}`, xem trước rồi áp dụng; chỉ thêm issue, không đổi quyết định duyệt. llm-service không đổi. AI không đọc ảnh ở CR này; sau này nếu có model đọc ảnh thì thêm lớp 4 mà không đổi schema.
- Sửa theo F1. Luật chốt: không còn issue critical/major `open` hay `fixing`; mọi shot có quyết định; **không** bắt mọi shot phải "Duyệt": shot "Cần sửa"/"Bị chặn" chỉ không vào `approval_summary.approved_shots` (cảnh báo). Bước 18 chỉ nhận `approved_shots`.

## Rationale
Số đo từ chính file mp4 cho bằng chứng mà máy kiểm bước 16 (kiểm timeline trước khi render) không có, mà không cần model đọc ảnh chưa xác minh. Creator vẫn là người duy nhất phán xét thẩm mỹ. F1 giữ mỗi tài liệu một chủ, một bản chốt bất biến (ADR-0060) và cho Creator lịch sử đầy đủ của mỗi lỗi qua các vòng render.

## Consequences
- **Positive**: không đổi llm-service hay extension; issue máy lặp lại được, test được bằng mp4 nhỏ; AI mọi kênh chạy được; bước 17 dùng được hoàn toàn bằng tay.
- **Negative / Accepted Trade-offs**: lỗi thẩm mỹ, bố cục, màu chỉ Creator thấy (ví dụ mẫu SR002 "đường chân trời trông như bề mặt cứng"); ngưỡng đo có thể báo sai tới khi chỉnh theo render thật; cỡ chữ thật không đo (chỉ thời gian hiện); mỗi vòng sửa phải chốt lại bước 16.
- **Follow-ups**: chỉnh ngưỡng `RV-M-*` sau khi đo trên render thật; lớp 4 (AI đọc ảnh) khi có model được xác minh; bước 16 nhận tham số mở shot và ghi chú điền sẵn ở giao diện (CR-141 T9).

## Related
- Contract: `docs/contracts/shot-review-v1.md`.
- Design: `aidlc-docs/construction/plans/cr-142-shot-review-design.md`.
- ADR-0060, ADR-0061, ADR-0063.
