# ADR-0073: Bước 20 QC cuối: máy chỉ đề xuất gate, Creator quyết định cuối

## Status
Accepted (Creator chốt 2026-12-15). Thay mục 4 (G1) của ADR-0067; các mục khác của ADR-0067 giữ nguyên.

## Date
2026-12-15

## Stage
Application Design (CR-152, bước 20 QC cuối)

## Context
ADR-0067 chọn G1: máy tính gate theo luật cố định (`finalQCGateOf`), `POST /lock {gate}` phải bằng gate máy tính, chỉ chốt được `pass`/`pass_with_notes`, và lỗi máy kiểm, mục `pending`, issue `major`/`critical` còn mở đều chặn chốt. Trên video thật, máy báo những lỗi mà Creator thấy chấp nhận được (ví dụ `FQ-CODEC` vì `pix_fmt yuvj420p`), và Creator không có cách nào đi tiếp ngoài sửa ngược về bước trước. Creator yêu cầu: máy chỉ gợi ý, người dùng là người quyết định cuối.

Creator đã chốt ba điểm (2026-12-15):
1. Creator chọn tự do `pass` / `pass_with_notes` / `fail`, kể cả khi còn lỗi mở hay lỗi máy; bước 21 mở theo lựa chọn đó.
2. Chọn khác đề xuất của máy chỉ cần hộp xác nhận, không bắt ghi lý do.
3. Không chặn trong các trường hợp máy để `hold` (input cũ, đo hỏng, mục bắt buộc chưa đánh dấu).

## Options Considered
- **G2a: Creator chọn gate tự do; máy đề xuất (`machine_gate`) được giữ trong bản chốt.**
  - Strengths: đúng yêu cầu; vẫn truy được máy đã nói gì (report, bước 21); một route, một trường mới.
  - Trade-offs: gate không còn chặn theo luật; QC có thể "Đạt" khi còn lỗi mở.
- **G2b: giữ gate tất định nhưng cho chấp nhận cả lỗi `major`/`critical` kèm ghi chú và bỏ chặn lỗi máy.**
  - Trade-offs: Creator vẫn không chọn được "Không đạt" hay "Đạt" khi máy đang `hold`; vẫn phải đi qua từng issue.

## Decision
1. **G2a.** `finalQCGateOf` chỉ là đề xuất. Bản nháp có `decision.gate` = `decision.machine_gate` = đề xuất. `POST /lock {gate, note}` nhận `pass`, `pass_with_notes`, `fail` (khác → `400`); bản chốt ghi `decision.gate` = quyết định của Creator, `decision.machine_gate` = đề xuất. Khác nhau thì dòng `Decision` (và `final-qc-report.md`) ghi `"{QUYẾT ĐỊNH} — Creator chốt khác đề xuất của máy. Máy: {câu của máy}"`. Bản chốt cũ không có `machine_gate` được hiểu là `gate` chính là đề xuất.
2. **Chặn chốt chỉ còn:** không có bản nháp; lượt đo hay lượt AI đối chiếu đang chạy (kết quả sẽ không còn bản nháp để ghi, chờ vài giây). Mọi lỗi, mục `pending`, issue mở, input cũ, đo hỏng không chặn.
3. **"Không có thay đổi"** so cả nội dung lẫn gate: mở khoá rồi chỉ đổi quyết định vẫn chốt được. Màn trả `unchanged_gate` để web-gui khoá nút khi chọn lại đúng gate đã chốt.
4. **Bước 21** mở theo `decision.gate` của Creator (`FinalQCGate` không đổi luật); Creator chốt `fail` thì bước 21 vẫn khoá. Luật "sound-mix hay chuỗi có bản chốt mới hơn bản đã QC thì bước 21 khoá lại" giữ nguyên, vì nó nói video đã đổi sau QC, không phải quyết định của Creator. Bước 21 thêm cảnh báo `DL-QC-OVERRIDDEN` khi QC chốt khác đề xuất, liệt kê issue còn mở.
5. **Web-gui:** khối 5 cho chọn radio khi đang là bản nháp, mặc định theo đề xuất (không chọn sẵn khi máy `hold`); chip "Máy đề xuất: …"; bản chốt hiện cả "Creator chốt: …". Chốt khác đề xuất thì hộp chốt (đã là hộp xác nhận) hiện đề xuất của máy và danh sách issue mở, lỗi, mục chưa xong bị bỏ qua.

## Rationale
Creator là người chịu trách nhiệm phát hành và hiểu ngữ cảnh mà luật máy không thấy (một codec "lạ" vẫn phát được trên nền tảng đích, một khung đen là chủ ý). Giữ `machine_gate` trong bản chốt và cảnh báo ở bước 21 giữ được dấu vết: ai đọc gói bàn giao vẫn biết QC đã đi ngược đề xuất của máy ở đâu. Hai trường hợp còn chặn không phải phán quyết mà là tranh chấp kỹ thuật: chốt khi đang đo hay AI đang chạy làm mất kết quả của lượt đó.

## Consequences
- **Positive**: Creator không bị kẹt ở bước 20 bởi báo động giả; quyết định và đề xuất cùng nằm trong `final-qc.json`, report và bước 21.
- **Negative / Accepted Trade-offs**: có thể phát hành video còn lỗi máy kiểm (Creator đã chấp nhận); `pass_with_notes` có thể không có issue `accepted` nào (Release status khi đó dùng câu mặc định); `409 gate_mismatch` không còn.
- **Follow-ups**: không có.

## Related
- Contract: `docs/contracts/final-qc-v1.md`, `docs/contracts/delivery-manifest-v1.md` (`DL-QC-OVERRIDDEN`).
- ADR-0067 (mục 4 được thay), ADR-0068 (bước 21).
