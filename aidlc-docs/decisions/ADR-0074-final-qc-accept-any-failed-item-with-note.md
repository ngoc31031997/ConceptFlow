# ADR-0074: Bước 20 QC cuối: Creator chấp nhận kèm ghi chú mọi mục và mọi lỗi

## Status
Accepted (Creator chốt 2026-12-15); ghi chú bắt buộc (mục 2 phần Context, ghi chú trong Decision 1, 2, 6) được ADR-0075 thay: chấp nhận một lần bấm, không ghi chú. Sửa luật "chỉ lỗi `minor` được chấp nhận kèm ghi chú" của ADR-0067 và `final-qc-v1`; ADR-0073 giữ nguyên.

## Date
2026-12-15

## Stage
Application Design (CR-153, bước 20 QC cuối)

## Context
Sau ADR-0073 Creator chốt được gate khác đề xuất của máy, nhưng trên danh sách kiểm, mục máy kiểm bị ✕ (ví dụ T-03 `pix_fmt yuvj420p`, mức `major`; T-04 thời lượng, không bắt buộc) không có cách nào để Creator ghi "đã xem, chấp nhận": chỉ issue `minor` được chấp nhận kèm ghi chú, và T-04 không sinh issue. Đếm "x/y đạt" của nhóm và đề xuất gate vì thế không phản ánh điều Creator đã quyết.

Creator đã chốt (2026-12-15):
1. Chấp nhận kèm ghi chú được ở mọi mức (`critical`, `major`, `minor`), cho cả issue máy lẫn issue Creator.
2. Ghi chú bắt buộc.
3. T-04 (mục máy không sinh issue) cũng chấp nhận được.

## Options Considered
- **A1: dùng lại issue `accepted`, bỏ điều kiện `minor`; mục máy không sinh issue lưu chấp nhận ở `items` của bản nháp.**
  - Strengths: mục `accepted` vẫn là "mục `fail` mà mọi issue nối với nó đều `accepted`"; gate, report, bước 21 đọc `accepted` như cũ; thêm ít trạng thái.
  - Trade-offs: hai nơi lưu chấp nhận (issue cho mục có luật sinh issue, `items` cho T-04); route mới theo mục để web-gui không phải biết nơi nào.
- **A2: chấp nhận theo mục ở `items` cho mọi mục máy, tách khỏi issue.**
  - Trade-offs: issue máy còn `open` khi mục đã chấp nhận, nên gate và bước 21 phải đọc thêm `items`; hai sự thật cho một quyết định.

## Decision
1. **A1.** `POST /items/{item_id}/accept {note, revision}` cho mục máy đang `fail`: mọi issue máy còn `open` nối với mục thành `accepted` với ghi chú đó; mục máy không có luật sinh issue (T-04) ghi `items[item_id] = {result: "accepted", note, checked_at, accepted_message}`. `POST /items/{item_id}/unaccept {revision}` làm ngược lại (issue về `open`, xoá mục khỏi `items`). Mục không phải máy → `400`; mục máy không đang `fail` → `409 item_not_failed`; ghi chú rỗng → `400`.
2. **Bỏ điều kiện `minor`** ở `POST /issues/{id}/accept`, ở `FQ-ISSUE-INVALID` và ở `PUT /issues/{id}`; `409 issue_not_minor` không còn. Ghi chú vẫn bắt buộc.
3. **Hết hiệu lực:** đo lại mà câu báo lỗi hay mức của issue máy đổi thì issue về `open`; T-04 chỉ đọc là `accepted` khi câu báo lỗi lúc chấp nhận (`accepted_message`) bằng câu hiện tại. Video đổi thì mọi chấp nhận về như cũ (luật `inputs/refresh` sẵn có).
4. **Đề xuất gate:** issue `accepted` ở mức nào cũng cho `pass_with_notes` khi không còn gì mở; câu `Decision` thành `"PASS WITH NOTES — đạt, kèm {k} lỗi được chấp nhận: {ids}."`. T-04 vẫn không vào gate.
5. **Report:** khối `Notes:` liệt kê thêm mục máy chấp nhận không qua issue: `- {item_id}: {câu báo lỗi} — {ghi chú}`.
6. **Web-gui:** mục máy `fail` có nút "Chấp nhận…" mở hộp có số đo, yêu cầu, lý do của máy và ô ghi chú bắt buộc; mục máy `accepted` có "Bỏ chấp nhận". Khối Vấn đề cho "Chấp nhận kèm ghi chú" ở mọi mức.

## Rationale
Creator là người chịu trách nhiệm phát hành (ADR-0073); chấp nhận từng mục ghi lại lý do ngay tại chỗ máy báo, nên report và gói bàn giao nói được vì sao một lỗi được bỏ qua, điều mà chỉ chốt gate khác đề xuất không nói. Giữ issue làm nơi lưu chính giúp gate, report và bước 21 không phải đổi cách đọc.

## Consequences
- **Positive**: mục máy bị ✕ có đường đi tiếp rõ ràng, có ghi chú; đếm "x/y đạt" và đề xuất gate theo đúng quyết định của Creator.
- **Negative / Accepted Trade-offs**: máy có thể đề xuất `pass_with_notes` khi còn lỗi `critical` đã được chấp nhận (ví dụ giấy phép audio A-04); T-04 lưu chấp nhận ở `items` thay vì issue.
- **Follow-ups**: không có.

## Related
- Contract: `docs/contracts/final-qc-v1.md`.
- ADR-0067 (luật `minor` được sửa), ADR-0073.
