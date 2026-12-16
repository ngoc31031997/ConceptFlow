# ADR-0075: Bước 20 QC cuối: chấp nhận một lần bấm, không ghi chú

## Status
Accepted (Creator chốt 2026-12-16). Thay phần "ghi chú bắt buộc" của ADR-0074; mọi phần khác của ADR-0074 (mọi mức, T-04 lưu ở `items`, hết hiệu lực khi đo lại hay video đổi) giữ nguyên.

## Date
2026-12-16

## Stage
Application Design (CR-154, bước 20 QC cuối)

## Context
ADR-0074 cho Creator chấp nhận mục máy kiểm `fail` và issue ở mọi mức, nhưng mỗi lần chấp nhận mở một hộp thoại bắt viết ghi chú. Khi dùng, Creator thấy hộp thoại và lý do là thừa: chỉ cần bấm "Chấp nhận" là chấp nhận. Creator chốt (2026-12-16): bỏ hộp thoại và ghi chú cho cả nút chấp nhận mục máy kiểm lẫn nút chấp nhận ở danh sách Vấn đề.

## Options Considered
- **B1: bỏ hẳn ghi chú khỏi chấp nhận** (thân route chỉ `{revision}`).
  - Strengths: một đường duy nhất, web-gui và API khớp nhau; không còn luật "accepted cần note" ở `FQ-ISSUE-INVALID`.
  - Trade-offs: report và gói bàn giao không còn nói vì sao một lỗi được bỏ qua.
- **B2: ghi chú tuỳ chọn** (route vẫn nhận `note`, web-gui không gửi).
  - Trade-offs: giữ một trường API không màn hình nào dùng.

## Decision
1. **B1.** `POST /items/{item_id}/accept` và `POST /issues/{issue_id}/accept` nhận `{revision}`; thân có `note` bị từ chối `400` như mọi khoá lạ. Chấp nhận đặt `note` của issue về rỗng (ghi chú của lần chấp nhận trước bị xoá); T-04 lưu `items[item_id] = {result: "accepted", note: "", checked_at, accepted_message}`.
2. `FQ-ISSUE-INVALID` không còn kiểm "issue `accepted` có `note`"; lỗi `ErrFinalQCNoteRequired` bỏ.
3. Report: khối `Notes:` vẫn liệt kê issue `accepted` và mục máy chấp nhận không qua issue; dòng chỉ thêm ` — {note}` khi có ghi chú (bản đã chốt từ trước).
4. Web-gui: nút "Chấp nhận" ở mục máy kiểm `fail` và ở issue `open` gọi route ngay, có trạng thái đang chạy; lỗi hiện tại dòng đó. Nhãn mục `accepted` là "Đã chấp nhận", issue `accepted` là "đã chấp nhận". Gate `pass_with_notes` giữ tên "Đạt kèm ghi chú".

## Rationale
Creator là người chịu trách nhiệm phát hành (ADR-0073) và đã xem số đo, câu báo lỗi ngay trên dòng của mục; hộp thoại thêm một bước mà Creator không cần. Bỏ hẳn trường thay vì để tuỳ chọn giữ API đúng với điều màn hình làm.

## Consequences
- **Positive**: chấp nhận một lần bấm; "Bỏ chấp nhận" vẫn làm ngược lại được.
- **Negative / Accepted Trade-offs**: không còn lý do đi kèm trong final-qc.json, final-qc-report.md và gói bàn giao bước 21; muốn giải thích thì dùng ghi chú lúc chốt gate.
- **Follow-ups**: không có.

## Related
- Contract: `docs/contracts/final-qc-v1.md`.
- ADR-0074 (phần ghi chú bắt buộc được thay), ADR-0073.
