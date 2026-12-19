# ADR-0080: Bước 10 AI rà soát chuỗi hình là tuỳ chọn, chỉ cảnh báo

## Status
Accepted (Creator yêu cầu 2026-12-19). Thay điều kiện "đã rà soát ít nhất một lần và không còn vấn đề mở" trong `visual-sequence-v1.md`; các phần khác của hợp đồng bước 10 giữ nguyên.

## Date
2026-12-19

## Stage
Application Design (CR-160, bước 10 Chuỗi hình)

## Context
Ở bước 10, chuỗi hình chỉ chốt được khi AI đã rà soát ít nhất một lần và mọi vấn đề AI tìm ra đã được xử lý. Bước 7 (ADR-0078) và bước 9 (ADR-0079) đã chuyển AI rà soát thành tuỳ chọn; Creator muốn bước 10 giống vậy.

## Options Considered
- **A (chọn): giống bước 9.** "Chưa rà soát" và "còn vấn đề rà soát mở" chuyển từ `blockers` sang `warnings`; chốt qua cảnh báo có hộp chốt liệt kê cảnh báo, nút cam, và ghi chú phiên bản ghi lại.
  - Strengths: bước 7, 9, 10 xử lý AI rà soát cùng một cách; Creator chốt được mà không chạy AI và vẫn thấy rõ mình bỏ qua gì.
  - Trade-offs: có thể chốt một chuỗi AI chưa đọc.
- **B: chỉ bỏ bắt buộc chạy AI; vấn đề AI đã tìm ra vẫn chặn.**
  - Trade-offs: khác bước 7 và 9; đã chạy AI thì lại phải xử lý từng vấn đề mới chốt được.

## Decision
1. `SequenceState` có thêm `warnings[]`: "AI chưa rà soát chuỗi hình." và "Còn N vấn đề rà soát chưa xử lý.". `can_lock` chỉ xét `blockers`.
2. Kế hoạch lệch phiên bản, motif, độ phủ, item chưa duyệt hoặc còn `problems`, beat stale, máy kiểm chưa đạt và chưa chấp nhận vẫn chặn.
3. Chốt khi còn cảnh báo: ghi chú phiên bản thêm `· chốt khi còn N vấn đề rà soát chưa xử lý, AI chưa rà soát chuỗi này`. Giới hạn 200 ký tự chỉ áp cho phần Creator gõ. Vấn đề còn mở vẫn nằm trong phần rà soát của tài liệu.
4. Web-gui: tiêu chí "Đã rà soát bằng AI" và "Không còn vấn đề AI chưa xử lý" ghi "cảnh báo, không chặn chốt"; tiêu chí máy kiểm tách riêng và vẫn chặn. Còn cảnh báo thì nút chốt màu cam và hộp chốt liệt kê cảnh báo (quy tắc UX 5, 6).

## Rationale
Storyboard và các bước sau đọc item đã duyệt và máy kiểm đã qua; AI rà soát giúp Creator thấy lỗi nhưng không phải điều kiện để chúng chạy đúng. Giống ADR-0073, ADR-0078 và ADR-0079: máy và AI gợi ý, Creator quyết định.

## Consequences
- **Positive**: Creator chốt được không cần AI; chưa cấu hình AI cũng không bị kẹt ở bước 10.
- **Negative / Accepted Trade-offs**: phiên bản có thể chốt khi AI chưa đọc hoặc còn vấn đề mở; điều đó chỉ ghi trong ghi chú phiên bản và phần rà soát của tài liệu.
- **Follow-ups**: bước 8 Ngôn ngữ hình ảnh vẫn chặn chốt khi còn vấn đề rà soát mở.
