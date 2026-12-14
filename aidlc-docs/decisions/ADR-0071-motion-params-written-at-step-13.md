# ADR-0071: Tham số chuyển động viết ở bước 13; bước 16 chép, kiểm và render, AI bước 16 chỉ cho shot thiếu hay lỗi

## Status
Accepted (Creator duyệt ngày 14/12/2026). O1: `timeline-check` nhận tài sản `source: "storyboard"` vẽ từ code bước 11; O2: `MS-PARAMS` cho action thiếu tham số mà AI không viết sai là cảnh báo. Xem design §12.

## Date
2026-12-13

## Stage
Application Design (CR-149)

## Context
Hiện nay AI viết một hành động chuyển động qua hai lượt, ở hai bước:
- **Bước 13** (`motion_spec_beat`, mỗi beat một lượt) viết ý đồ, đích, bộ phận, thời gian, easing và mô tả bằng lời.
- **Bước 16** (`shot_timeline`, mỗi shot một lượt) đổi mô tả đó thành tham số số học, và đặt các tài sản mà khung storyboard không đặt (ADR-0063).

Dự án 335da643 tốn 129 lượt AI ở bước 16 chỉ cho việc đổi lời thành số. Mỗi lần áp dụng lại tự gửi render, nên 53 bản render bị huỷ vì AI chạy lại cùng shot. Lỗi dựng (hai action chồng nhau, đích chưa đặt, vị trí đã có tài sản) chỉ thấy ở bước 16. Muốn sửa thì phải mở lại bước 13 rồi chốt lại 14, 15. Lượt bước 13 đã có đủ đầu vào để chọn tham số: bố cục khung, bộ phận, trạng thái, trạng thái đầu và cuối.

## Options Considered
### Option A: bước 13 viết luôn tham số (chọn, Q1)
- **Là gì:**
  - motion-spec lên `"1.1"`: `actions[].params` theo đúng bảng tham số của bước 16, và `shots[].extra_placements`.
  - Lượt theo beat và lượt sửa một shot trả cả hai trường.
  - Máy kiểm bước 13 chạy các luật dựng của bước 16 bằng cùng code.
  - Bước 16 chép tham số khi làm mới input.
- **Điểm mạnh:**
  - Một người viết (AI) giữ cùng ý đồ cho cả lời lẫn số.
  - Bỏ gần hết lượt AI bước 16.
  - Lỗi dựng thấy trước khi chốt bước 13.
- **Đánh đổi:**
  - Prompt và reply bước 13 dài hơn, nên reply dễ hỏng hơn. Luật đọc riêng cho `params` (Q6) bù lại.
  - Bước 16 giữ đường AI cũ cho dự án cũ (Q4).

### Option B: giữ bước 13, bước 16 chạy AI theo beat
- **Là gì:** một lượt bước 16 điền tham số cho mọi shot của một beat.
- **Đánh đổi:** vẫn hai lượt AI cho cùng một hành động. Lỗi dựng vẫn chỉ thấy ở bước 16. Creator không chọn.

### Lưu tham số ở bước 16: chép một lần hay đọc thẳng motion-spec
- **C1 (chọn):**
  - Làm mới input chép `params` và `extra_placements` của motion-spec vào dòng `shot_production`, trừ trường Creator của bước 16 (Q2: sửa tại chỗ được).
  - Nguồn (`motion_spec`, `creator`, `ai`) suy ra bằng cách so giá trị, không lưu thêm.
  - Đường dựng payload, `render_hash` và tài liệu `animation-production.json` không đổi: timeline vẫn là nơi ghi con số thật.
- **C2:** bước 16 đọc thẳng `params` của motion-spec mỗi lần dựng; dòng `shot_production` chỉ giữ phần Creator ghi đè. Đánh đổi: hai nguồn cho cùng một track ở mọi chỗ đọc (máy kiểm, payload, tài liệu, CSV), dễ lệch nhau.

### Reply bước 13 có `params` sai
- **D1 (chọn, Q6):**
  - Chỉ bỏ `params` của action đó (lưu `{}`). Lý do ghi vào cột `param_issues` của bản nháp.
  - `MS-PARAMS` mức lỗi chặn chốt tới khi Creator sửa tay hay chạy "AI sửa shot".
  - Mọi lỗi hình dạng khác vẫn từ chối cả reply.
- **D2:** từ chối cả reply như mọi lượt AI. Đánh đổi: một con số sai làm mất cả beat.

### Render ở bước 16
- **E1 (chọn, Q5):** áp dụng lượt AI chỉ lưu timeline. Render chỉ bắt đầu từ nút «Render N shot» (`POST /render`).
- **E2:** tự render khi áp dụng, như trước. Đánh đổi: render chồng lên nhau và bị huỷ khi AI chạy lại.

## Decision
- Chọn Option A, với C1, D1 và E1.
- Luật dựng chỉ có một bản: `StagingFindings` trên `ShotStaging` (`domain/shot_staging.go`). Bước 13 đổi kết quả thành mã `MS-*`, bước 16 thành mã `AN-*`, cùng mức. Hình dạng tham số dùng thẳng `ValidateTrackParams` và `ValidateTimeline`. Chữ của prompt dùng `shot_timeline_vocabulary.go`.
- Bản chốt `"1.0"` đọc ra với `params: {}` và `extra_placements: []`, không chuyển đổi. Hành động thiếu tham số đi đường AI theo shot cũ ở bước 16 (Q4).
- Đổi `type` hay `part` của action bỏ `params` của nó (luật ở server).
- `ShotInputHash` gồm `params` và `extra_placements` (chỉ khi khác rỗng). Hash của shot không tham số vì vậy giữ nguyên khi triển khai.
- Shot có timeline toàn bộ từ motion-spec nhận `input_hash` hiện tại khi làm mới, nên là `timeline_ready` ngay.
- AI bước 16 trả `409 shot_has_no_errors` cho shot đủ tham số và không lỗi. Khi chỉ điền chỗ thiếu, nó giữ tham số từ bước 13.
- Xem trước lượt AI bước 13 có ảnh khung cuối mỗi shot, qua `timeline-check` của rendering (Q3), với phần payload dựng chung với bước 16. Rendering không trả lời thì lượt báo `502`, không có ảnh giả. Áp dụng không dựng lại ảnh. Ở bước 13 chưa có file bước 15, nên phương án đề xuất (O1-A) là `timeline-check` đọc code tài sản bước 11 khi mục tài sản mang `source: "storyboard"`.

## Rationale
- Tham số là phần cuối của cùng một ý đồ. Người viết ý đồ (lượt bước 13) đã có mọi đầu vào cần. Tách sang bước khác chỉ thêm lượt AI và thêm chỗ lệch.
- Kiểm ở bước 13 bằng đúng code bước 16, để "qua bước 13" nghĩa là "bước 16 dựng được", không có hai bộ luật lệch nhau.
- Chép một lần (C1) giữ mọi chỗ đọc ở bước 16 như cũ. Thay đổi chỉ nằm ở chỗ ghi.
- Luật nới cho `params` (D1) giới hạn trong đúng phần dễ sai nhất của reply dài, mà không làm mềm luật đọc chặt của mọi trường khác.

## Consequences
- **Tích cực:**
  - Shot bình thường ở bước 16 không cần AI. Vào bước là timeline đủ, chỉ còn kiểm và render.
  - Lỗi dựng hiện ở bước 13, trước khi chốt 13 → 14 → 15.
  - Không còn render bị huỷ vì AI áp dụng lại.
  - Dự án cũ chạy tiếp, không chuyển đổi.
- **Tiêu cực / chấp nhận:**
  - motion-spec lên `"1.1"`. `motion_spec_versions` thêm cột `param_issues`.
  - Prompt `motion_spec_beat` dài thêm. Lời mới cần Creator duyệt trước khi sửa seed.
  - Xem trước một beat chậm thêm vài giây mỗi shot, và dùng chung hàng ảnh của rendering. Rendering không chạy thì lượt AI bước 13 không xem trước được.
  - Bước 16 giữ hai đường (tham số từ bước 13, và AI theo shot cho dự án cũ).
  - Con số trong motion-spec và trong video có thể khác nhau khi Creator sửa tại chỗ ở bước 16 (Q2). `animation-production.json` là nơi ghi con số thật.
  - Theo O1-A, rendering `timeline-check` nhận thêm một dạng mục tài sản. Ảnh bước 13 vẽ từ code bước 11 hiện tại, có thể khác bản sẽ chốt ở bước 15.
