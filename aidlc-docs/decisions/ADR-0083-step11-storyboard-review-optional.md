# ADR-0083: Bước 11 AI rà soát storyboard là tuỳ chọn, chỉ cảnh báo

## Status
Accepted (Creator yêu cầu 2026-12-20). Thay điều kiện "đã rà soát mọi beat có shot và không còn vấn đề mở" trong `storyboard-v1.md`; các phần khác của hợp đồng bước 11 giữ nguyên.

## Date
2026-12-20

## Stage
Application Design (CR-164, bước 11 Storyboard)

## Context
Ở bước 11, storyboard chỉ chốt được khi AI đã rà soát ít nhất một lần, mọi beat có shot đã được rà và mọi vấn đề AI tìm ra đã được xử lý. Bước 7, 8, 9, 10 (ADR-0078 đến ADR-0081) đã chuyển AI rà soát thành tuỳ chọn; Creator muốn bước 11 giống vậy.

## Options Considered
- **A (chọn): giống bước 8, 9, 10.** "Chưa rà soát", "chưa rà soát beat …" và "còn vấn đề rà soát mở" chuyển từ `blockers` sang `warnings`; chốt qua cảnh báo có hộp chốt liệt kê cảnh báo, nút cam, và ghi chú phiên bản ghi lại.
  - Strengths: bước 7 đến 11 xử lý AI rà soát cùng một cách; Creator chốt được mà không chạy AI và vẫn thấy rõ mình bỏ qua gì.
  - Trade-offs: có thể chốt một storyboard AI chưa đọc.
- **B: chỉ bỏ bắt buộc chạy AI; vấn đề AI đã tìm ra vẫn chặn.**
  - Trade-offs: khác các bước trước; đã chạy AI thì lại phải xử lý từng vấn đề mới chốt được.

## Decision
1. `domain.StoryboardLockBlockers` không còn xét phần rà soát; `domain.StoryboardLockWarnings` trả "AI chưa rà soát storyboard này." (chưa có lượt nào) hoặc "AI chưa rà soát beat b2, …" (còn beat có shot chưa rà), và "Còn N vấn đề rà soát chưa xử lý.". `StoryboardScreen` có thêm `warnings[]`; `can_lock` chỉ xét `blockers`.
2. Bước 10 lệch, tài sản chưa duyệt, unit chưa có shot, shot chưa duyệt, khung cũ hoặc chưa vẽ, máy kiểm chặn và cảnh báo máy chưa chấp nhận vẫn chặn.
3. Chốt khi còn cảnh báo: ghi chú phiên bản thêm `· chốt khi còn N vấn đề rà soát chưa xử lý, AI chưa rà soát storyboard này` (hoặc `beat …`). Giới hạn 200 ký tự chỉ áp cho phần Creator gõ. Vấn đề còn mở vẫn nằm trong `review.comments` của tài liệu.
4. Web-gui: tiêu chí "Máy kiểm đạt hoặc đã chấp nhận" tách riêng và vẫn chặn; "Đã rà soát bằng AI" và "Không còn vấn đề AI chưa xử lý" ghi "cảnh báo, không chặn chốt". Còn cảnh báo thì nút chốt màu cam và hộp chốt liệt kê cảnh báo (quy tắc UX 5, 6).

## Rationale
Thiết kế tài nguyên và các bước sau đọc tài sản, shot đã duyệt và khung còn mới; AI rà soát giúp Creator thấy lỗi nhưng không phải điều kiện để chúng chạy đúng. Giống ADR-0073, ADR-0078 đến ADR-0081: máy và AI gợi ý, Creator quyết định.

## Consequences
- **Positive**: Creator chốt được không cần AI; chưa cấu hình AI cũng không bị kẹt ở bước 11.
- **Negative / Accepted Trade-offs**: phiên bản có thể chốt khi AI chưa đọc hoặc còn vấn đề mở; điều đó chỉ ghi trong ghi chú phiên bản và phần rà soát của tài liệu.
