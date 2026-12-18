# ADR-0079: Bước 9 AI rà soát kế hoạch hình là tuỳ chọn, chỉ cảnh báo

## Status
Accepted (Creator chốt 2026-12-18). Thay điều kiện "đã rà soát ít nhất một lần và không còn vấn đề mở" trong `visual-plan-v1.md` (ADR-0049 giữ nguyên các phần khác).

## Date
2026-12-18

## Stage
Application Design (CR-159, bước 9 Kế hoạch hình)

## Context
Ở bước 9, kế hoạch hình chỉ chốt được khi AI đã rà soát ít nhất một lần và mọi vấn đề AI tìm ra đã được xử lý. Creator muốn AI rà soát là tuỳ chọn, giống bước 7 sau ADR-0078.

## Options Considered
- **A (chọn): giống bước 7.** "Chưa rà soát" và "còn vấn đề rà soát mở" chuyển từ `blockers` sang `warnings`; chốt qua cảnh báo có hộp chốt liệt kê cảnh báo, nút cam, và ghi chú phiên bản ghi lại.
  - Strengths: Creator chốt được mà không chạy AI; vẫn thấy rõ mình bỏ qua gì; lịch sử phiên bản giữ dấu vết.
  - Trade-offs: có thể chốt một kế hoạch AI chưa đọc.
- **B: chỉ bỏ bắt buộc chạy AI; vấn đề AI đã tìm ra vẫn chặn.**
  - Trade-offs: đã chạy AI thì lại phải xử lý từng vấn đề mới chốt được, khác bước 7.
- **C: như A nhưng không có hộp xác nhận.**
  - Trade-offs: dễ chốt nhầm khi chưa thấy cảnh báo; trái quy tắc UX 5, 6.

## Decision
1. `PlanState` có thêm `warnings[]`: "AI chưa rà soát kế hoạch hình." và "Còn N vấn đề rà soát chưa xử lý.". `can_lock` chỉ xét `blockers`.
2. Máy kiểm chưa đạt và chưa chấp nhận, unit chưa duyệt, độ phủ, beat stale, câu hỏi mở vẫn chặn.
3. Chốt khi còn cảnh báo: ghi chú phiên bản thêm `· chốt khi còn N vấn đề rà soát chưa xử lý, AI chưa rà soát kế hoạch này`. Giới hạn 200 ký tự chỉ áp cho phần Creator gõ. Vấn đề còn mở vẫn nằm trong `review.comments` của tài liệu với `decision: "open"`.
4. Web-gui: tiêu chí "Đã rà soát bằng AI" và "Không còn vấn đề AI chưa xử lý" ghi "cảnh báo, không chặn chốt"; tiêu chí máy kiểm tách riêng và vẫn chặn. Còn cảnh báo thì nút chốt màu cam và hộp chốt liệt kê cảnh báo (quy tắc UX 5, 6).

## Rationale
Các bước hình ảnh sau đọc các unit đã duyệt và máy kiểm đã qua; AI rà soát giúp Creator thấy lỗi nhưng không phải điều kiện để chúng chạy đúng. Giống ADR-0073 và ADR-0078: máy và AI gợi ý, Creator quyết định.

## Consequences
- **Positive**: Creator chốt được không cần AI; chưa cấu hình AI cũng không bị kẹt ở bước 9.
- **Negative / Accepted Trade-offs**: phiên bản có thể chốt khi AI chưa đọc hoặc còn vấn đề mở; điều đó chỉ ghi trong ghi chú phiên bản và trong `review.comments`.
- **Follow-ups**: không có.
