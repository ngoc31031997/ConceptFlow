# ADR-0084: Bố cục shot đo hộp thật, tài sản đặt thêm gắn được vào bộ phận, tài sản tự vẽ nền chỉ cảnh báo

## Status
Accepted (CR-167, kế hoạch `aidlc-docs/plans/cr-167-shot-staging-clean/tasks.html`). Thay cách kiểm chỗ đặt tài sản đặt thêm theo tên ô lưới ở `motion-spec-v1.md` và `animation-production-v1.md` (`MS-POSITION-TAKEN`, `AN-POSITION-TAKEN` vẫn giữ cho `position`); `spec_hash` của khung không đổi.

## Date
2026-12-27

## Stage
Application Design (CR-167, bước 11 Storyboard, 13 Chuyển động, 15 Sản xuất hình, 16 Dàn cảnh)

## Context
SH-023 của dự án 8e612ddb lộ ra bốn lỗi cùng lúc:
- Tài sản dạng cặp so sánh tự tô nền nên hiện trên phông như một thẻ dán đè lên khung.
- Bước 13 đặt thêm tài sản theo tên ô lưới (`position`), nên tài sản đặt thêm vẫn đè lên hình trong khung dù không trùng ô.
- Mũi tên lực không gắn được vào thân người, nên trôi lẻ loi khi người di chuyển.
- Hai nhãn callout chồng lên nhau.

Tên ô lưới không cho biết hình có chồng hay không, vì kích thước thật của hình chỉ biết khi vẽ. Gắn tài sản vào bộ phận cần đo hộp bộ phận trong trình duyệt dựng hình, không đoán từ dữ liệu.

## Options Considered
- **A (chọn): đo hộp thật ở đầu shot, cho phép `attach_to`, cảnh báo tài sản tự vẽ nền.**
  - Strengths: lỗi chồng lấn được phát hiện bằng đúng hình sẽ vẽ ra; tài sản gắn đi theo đích đúng cách; máy kiểm và AI dùng chung một nguồn đo.
  - Trade-offs: bước 13 và 16 cần gọi rendering để biết có chồng không; Creator sửa tay ở bước 13 không được đo (xem Consequences).
- **B: chỉ siết prompt bước 13 và bỏ `position`.**
  - Trade-offs: AI vẫn đặt sai; không có máy kiểm nào bắt được lỗi.
- **C: tự vẽ nền bị chặn ở bước 11.**
  - Trade-offs: nhiều tài sản hợp lệ (cặp so sánh, bản đồ) có nền riêng; chặn sẽ làm chậm vẽ và không đúng với vật thật.

## Decision
1. **Nhãn không chồng nhau (rendering).** Khung storyboard và shot xếp mọi nhãn trong một lượt (`placeLabels`). Callout thử các phía theo chỗ trống và lấy phía đầu tiên không chồng nhãn đã đặt, không chồng hộp tài sản khác, và đường dẫn không cắt nhãn khác; không phía nào sạch thì lấy phía chồng ít nhất. `sign` và `print` chỉ dời theo chiều dọc. `spec_hash` và khoá cache khung không đổi: khung cũ giữ nhãn cũ đến khi vẽ lại.
2. **Chồng lấn đo bằng hộp thật (rendering, visual-service).** Ở đầu shot, mục đặt thêm không gắn (`position`) bị kiểm với mọi tài sản khác của shot. Báo `placement_overlap` khi phần giao chia cho hộp nhỏ hơn > `OVERLAP_SHARE` (0,25) với một tài sản, hoặc khi tổng phần hộp của nó bị các tài sản khác che > 0,25. Khung storyboard với nhau không bị kiểm. Visual-service ghi lỗi này thành `MS-PLACEMENT-OVERLAP` ở bước 13 (lỗi chặn, lưu trong `param_issues` theo khoá `build:<shot_id>`, còn hợp lệ khi hash của shot khớp) và `AN-PLACEMENT-OVERLAP` ở bước 16 (hướng sửa bước 13, chặn render khi input còn bằng lúc render lỗi).
3. **`attach_to` ở bước 13 (motion-spec và timeline).** Mục đặt thêm có đúng một trong `position` hoặc `attach_to: {asset_id, part, side}`; `side` ∈ `on`, `above`, `below`, `left`, `right`; `part` = `""` là cả tài sản. Đích phải có trong shot (khung hoặc mục đặt thêm có `position`), đích không được gắn tiếp vào tài sản khác (không nối chuỗi), và `part` phải có ở đích. Tài sản gắn đi theo cả đích (ma trận và độ mờ của đích), không theo cử động riêng của bộ phận. Bộ dựng đo hộp bộ phận lúc đầu shot; cỡ theo `ratio` (`scale.ratio` của tài sản gắn khi `scale.ref` là đích, không thì 0) hoặc theo cạnh dài bộ phận. Bộ phận không vẽ ra → `attach_part_missing`, ghi thành `MS-ATTACH-PART` (bước 13) và `AN-ATTACH-PART` (bước 16, hướng sửa bước 13). Lỗi cấu trúc của đích (không có trong shot, nối chuỗi, bộ phận không có trong manifest) là `MS-ATTACH` và `AN-ATTACH` (hướng sửa: bước 13).
4. **Khung đầu trong xem trước bước 13.** Xem trước có `first_png_base64` (khung ở giây 0) và `still_png_base64` (khung cuối). Khung đầu không dựng được thì không dựng khung cuối.
5. **Tài sản tự vẽ nền là cảnh báo, không chặn.** Rendering dựng ảnh nền trong suốt và đo `coverage` là tỷ lệ điểm kín trong hộp alpha; `own_background` là true khi không phải `backdrop` và `coverage` ≥ 0,9. Cảnh báo đi vào `warnings` của `draw-check` (bước 11) và mục `AP-OWN-BACKGROUND` (bước 15, cảnh báo, không chặn chốt). Bước 15 gửi `kit` trong `production-check` để đo; không có `kit` thì `own_background` và `coverage` là `null`.
6. **Prompt.** Bước 11 (danh sách, chi tiết tài sản, brief vẽ và bộ vẽ) cấm tự tô nền hay khung cho tài sản không phải phông; bước 13 và 16 mô tả `position` hoặc `attach_to`, cấm mục đặt thêm vẽ lại thứ khung đã có hay tấm cảnh toàn màn; tài sản loại `human` có thêm dòng «chỗ gắn được» lấy từ danh sách từ bộ phận.

## Rationale
Đo bằng hộp thật thay cho tên ô lưới cho máy kiểm và AI cùng một căn cứ, nên lỗi chồng lấn bắt được đúng lúc. `attach_to` đi theo cả đích vì một mũi tên gắn vào thân người phải đi cùng thân người. Không nối chuỗi để một đích luôn là tài sản trong khung, không phải một mũi tên khác. Tự vẽ nền là cảnh báo vì một số tài sản hợp lệ có nền riêng (cặp so sánh, bản đồ); Creator quyết định, theo cùng nguyên tắc ADR-0073 và ADR-0078 đến ADR-0083: máy gợi ý, Creator quyết định. Không đổi `spec_hash` để không buộc vẽ lại mọi khung khi chỉ đổi cách đặt nhãn.

## Consequences
- **Positive**: lỗi chồng lấn và gắn sai bộ phận được báo trước khi render; mũi tên bám theo đúng người; nhãn không đè nhau.
- **Negative / Accepted Trade-offs**:
  - Dự án đang có phải vẽ lại tài sản dạng thẻ ở bước 11 (cảnh báo `AP-OWN-BACKGROUND` ở bước 15 chỉ nhắc, không tự sửa).
  - Shot bị đánh dấu `placement_overlap` hay `attach_part_missing` phải chạy lại bước 13 (AI sửa hoặc sửa tay). Khung cũ giữ nhãn cũ đến khi vẽ lại.
  - Sửa tay `extra_placements` ở bước 13 không gọi rendering, nên chồng lấn không được đo ở bước 13; bước 16 vẫn bắt lỗi đó khi dựng.
  - Lượt AI xem trước và áp dụng dán (paste) là hai đường duy nhất ghi `build:<shot_id>` ở bước 13.
