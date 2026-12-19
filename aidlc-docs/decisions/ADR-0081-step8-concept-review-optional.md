# ADR-0081: Bước 8 AI rà soát ngôn ngữ hình ảnh là tuỳ chọn, chỉ cảnh báo

## Status
Accepted (Creator yêu cầu 2026-12-19). Thay điều kiện "không còn vấn đề `open`" trong `visual-concept-v1.md`; các phần khác của hợp đồng bước 8 giữ nguyên.

## Date
2026-12-19

## Stage
Application Design (CR-161, bước 8 Ngôn ngữ hình ảnh)

## Context
Ở bước 8, bộ quy tắc hình chỉ chốt được khi mọi vấn đề AI rà soát tìm ra đã được xử lý; chạy AI rà soát thì không bắt buộc. Bước 7 (ADR-0078), bước 9 (ADR-0079) và bước 10 (ADR-0080) đã chuyển AI rà soát thành tuỳ chọn, chỉ cảnh báo. Creator muốn bước 8 giống vậy.

## Options Considered
- **A (chọn): giống bước 9, 10.** "Còn vấn đề rà soát mở" chuyển từ `blockers` sang `warnings`, và thêm cảnh báo "AI chưa rà soát" như hai bước kia; chốt qua cảnh báo có hộp chốt liệt kê cảnh báo, nút cam, và ghi chú phiên bản ghi lại.
  - Strengths: bước 7 tới 10 xử lý AI rà soát cùng một cách; Creator thấy rõ mình chốt khi AI chưa đọc.
  - Trade-offs: có thể chốt một bộ quy tắc còn vấn đề AI đã chỉ ra.
- **B: chỉ bỏ chặn vấn đề mở, không thêm cảnh báo "AI chưa rà soát".**
  - Trade-offs: khác bước 9, 10; chốt khi AI chưa đọc không để lại dấu vết trong lịch sử phiên bản.

## Decision
1. `ConceptState` có thêm `warnings[]`: "AI chưa rà soát ngôn ngữ hình ảnh." và "Còn N vấn đề rà soát chưa xử lý.". `can_lock` chỉ xét `blockers`.
2. Duyệt đủ 8 phần không stale, máy kiểm chưa đạt và chưa chấp nhận, không kiểm được font của phần 5, không có thay đổi so với bản chốt vẫn chặn.
3. Chốt khi còn cảnh báo: ghi chú phiên bản thêm `· chốt khi còn N vấn đề rà soát chưa xử lý, AI chưa rà soát bộ quy tắc này`. Giới hạn 200 ký tự chỉ áp cho phần Creator gõ. Vấn đề còn mở vẫn nằm trong `review.comments` của tài liệu với `decision: "open"`.
4. 5 tiêu chí hoàn thành (`criteria[]`) giữ nguyên: đó là tiêu chí nội dung để Creator xem, chưa bao giờ quyết định `can_lock`.
5. Web-gui: chữ gợi ý và dòng trạng thái nói rõ rà soát là tuỳ chọn; còn cảnh báo thì nút chốt màu cam và hộp chốt liệt kê cảnh báo (quy tắc UX 5, 6).

## Rationale
Các bước hình ảnh sau đọc các phần đã duyệt và máy kiểm đã qua; AI rà soát giúp Creator thấy lỗi nhưng không phải điều kiện để chúng chạy đúng. Giống ADR-0073, ADR-0078, ADR-0079 và ADR-0080: máy và AI gợi ý, Creator quyết định.

## Consequences
- **Positive**: Creator chốt được không cần xử lý hết vấn đề AI; bước 7 tới 10 cùng một cách.
- **Negative / Accepted Trade-offs**: phiên bản có thể chốt khi AI chưa đọc hoặc còn vấn đề mở; điều đó chỉ ghi trong ghi chú phiên bản và trong `review.comments`.
- **Follow-ups**: không có.
