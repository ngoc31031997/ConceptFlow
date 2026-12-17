# ADR-0078: Bước 7 rà soát kịch bản chỉ cảnh báo, không chặn chốt

## Status
Accepted (Creator chốt 2026-12-17). Thay điều kiện chốt 1 trong `script-lock-v1.md` (ADR-0044 giữ nguyên các phần khác).

## Date
2026-12-17

## Stage
Application Design (CR-158, bước 7 Rà soát và chốt)

## Context
Ở bước 7, mọi mục rà soát còn `open` đều chặn chốt phiên bản kịch bản. Điều này gồm cả mục máy tự kiểm (thời lượng, cờ, dữ kiện) và mục AI tìm ra, kể cả mục `m-review` "AI chưa rà soát kịch bản này". Muốn chốt khi không cần rà soát, Creator phải bấm "Chấp nhận" từng mục. Creator yêu cầu cho bỏ qua rà soát: rà soát chỉ cảnh báo, không chặn.

## Options Considered
- **A (chọn): điều kiện chốt có loại `blocking`.** Rà soát và AI rà soát là cảnh báo; duyệt lời thoại và duyệt ghi chú bàn giao vẫn chặn. Chốt qua cảnh báo cần hộp xác nhận và được ghi vào ghi chú phiên bản.
  - Strengths: Creator đi tiếp ngay; vẫn thấy rõ mình bỏ qua gì; lịch sử phiên bản giữ dấu vết.
  - Trade-offs: có thể chốt một kịch bản AI chưa đọc.
- **B: nút "Chấp nhận tất cả" cho mục rà soát.**
  - Trade-offs: vẫn là một bước bắt buộc; ghi quyết định "đã chấp nhận" cho mục Creator chưa đọc, sai nghĩa.
- **C: bỏ luôn cả điều kiện duyệt lời thoại và ghi chú bàn giao.**
  - Trade-offs: các bước sau đọc ghi chú bàn giao chưa duyệt; ngoài yêu cầu của Creator.

## Decision
1. `LockCondition` có thêm `blocking`. `can_lock` chỉ xét các dòng chặn.
2. Dòng "Rà soát: không còn mục cần xử lý" và dòng mới "Rà soát bằng AI" (đọc từ mục `m-review`) là cảnh báo. "Lời thoại: mọi beat đã duyệt" và "Ghi chú bàn giao: mọi beat đã duyệt" vẫn chặn.
3. Chốt khi còn cảnh báo: ghi chú phiên bản thêm `· chốt khi còn N mục rà soát chưa xử lý, AI chưa rà soát bản lời thoại này`. Giới hạn 200 ký tự chỉ áp cho phần Creator gõ.
4. Web-gui: dòng cảnh báo ghi "cảnh báo, không chặn chốt"; còn cảnh báo thì nút chốt màu cam và mở hộp xác nhận liệt kê cảnh báo (quy tắc UX 5, 6).

## Rationale
Rà soát giúp Creator thấy lỗi nhưng không phải điều kiện để các bước sau chạy đúng: chúng đọc lời thoại và ghi chú bàn giao, hai thứ vẫn phải duyệt. Giống ADR-0073, máy và AI gợi ý, Creator quyết định; ghi cảnh báo vào lịch sử phiên bản giữ được dấu vết.

## Consequences
- **Positive**: Creator chốt được mà không phải chấp nhận từng mục; chưa cấu hình AI cũng không bị kẹt.
- **Negative / Accepted Trade-offs**: phiên bản có thể chốt khi còn mục rà soát mở; mục mở không được ghi `accepted` trong phần `review` của phiên bản, chỉ ghi trong ghi chú.
- **Follow-ups**: không có.
