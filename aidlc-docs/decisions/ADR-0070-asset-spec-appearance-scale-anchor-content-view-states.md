# ADR-0070: Tài sản bước 11 tả hình dáng, cỡ, điểm đặt, nội dung và ma trận góc × trạng thái; thiếu chỉ là cảnh báo

## Status
Proposed (chờ Creator duyệt cùng design CR-148). Yêu cầu Q1–Q3 và nguyên văn prompt (Q-A…Q-G) đã được Creator chốt ngày 12/12/2026.

## Date
2026-12-12

## Stage
Application Design (CR-148)

## Context
Danh sách tài sản bước 11 do hai lượt AI lập: lượt khung (`storyboard_assets`) và lượt chi tiết từng tài sản (`storyboard_asset_detail`). Dữ liệu được lưu ở `project_assets` của rendering (ADR-0051). Danh sách đã đủ cho chuyển động: loại, hạng, cỡ cảnh, thao tác, góc nhìn, trạng thái, bộ phận cử động (ADR-0057). Nhưng còn thiếu những gì bộ vẽ và khâu dựng cần:
- **Hình dáng.** `portrayal` chỉ nói cảm giác, nên mỗi lần vẽ ra một hình khác.
- **Cỡ tương đối** giữa các tài sản.
- **Điểm đặt và hướng mặt**, để bố cục và lật hình ở bước 13, 16.
- **Chữ cố định** của đồ hoạ thông tin và giao diện.
- **Cấu trúc phông nền:** lớp, chân trời, vùng trống.
- **Trạng thái nào vẽ ở góc nào.** Bộ vẽ hiện vẽ mọi trạng thái ở mọi góc, còn ảnh xem trước chỉ hiện các trạng thái ở góc chính.

Ngoài ra, một vật là chủ thể của đúng một unit không bao giờ được lập thành tài sản. Nhiều dự án đã có tài sản vẽ xong và đã qua bước 12, 15. Các dự án đó phải chạy tiếp được.

## Options Considered
### Option A: thêm trường có cấu trúc vào `project_assets`; thiếu chỉ cảnh báo ở mọi dự án
- **Là gì:**
  - Thêm bảy thứ vào tài sản: `appearance`, `scale {ref, ratio}` (`ref` là `asset_id`), `anchor`, `facing`, `content [{slot, text}]` (chỉ nhóm `infographic`/`interface`), `backdrop_layout {layers, horizon, free_zones}` (chỉ phông nền), và `states[].views`.
  - Giá trị sai là lỗi khi ghi. Giá trị thiếu chỉ cảnh báo ở bước 11, 12, 15.
  - Rendering luôn trả `states[].views` tường minh, nên luật dữ liệu cũ chỉ nằm ở một chỗ.
- **Điểm mạnh:**
  - Bộ vẽ, khâu dựng và máy kiểm đọc cùng một nguồn có cấu trúc.
  - Dự án cũ chạy tiếp và tự đủ dần khi chạy lại lượt chi tiết.
- **Đánh đổi:**
  - Thêm sáu cột vào `project_assets`.
  - Hai dịch vụ cùng kiểm giá trị (như các trường hiện có).
  - Thêm năm cảnh báo ở bước 12 và hai ở bước 15.

### Option B: như A nhưng trường mới là bắt buộc (chặn vẽ hoặc chặn chốt)
- **Là gì:** thiếu `appearance`, `anchor`, `facing`… thì không vẽ, hoặc không chốt bước 12, 15.
- **Đánh đổi:**
  - Mọi dự án cũ bị chặn tới khi chạy lại AI cho từng tài sản và vẽ lại.
  - Một tài sản có lý do không có chữ cố định (ví dụ biểu tượng) cũng bị chặn.
  - Creator đã chọn không làm vậy (Q3).

### Option C: viết tất cả vào văn bản tự do (`portrayal`/`appearance`), không thêm cấu trúc
- **Là gì:** cỡ, điểm đặt, chữ, lớp phông và góc của trạng thái chỉ là câu chữ trong mô tả.
- **Đánh đổi:**
  - Máy không kiểm được slot ↔ Part, lớp ↔ articulation, cặp góc × trạng thái hay vùng trống.
  - Bước 13 không đọc được `facing`/`anchor`.
  - Lưới xem trước không biết ô nào cần vẽ.

### Ranh giới chữ: trong tài sản hay ở `on_screen_text` của shot
- **C1 (chọn, Q1):**
  - Chỉ chữ là một phần của chính hình (số trên trục, ô trong bảng, nhãn cột, chữ trên màn hình giao diện) nằm trong `content` của tài sản.
  - Chú thích và tiêu đề của khung vẫn là `on_screen_text` của shot (ADR-0055).
  - Nhãn đã có trong kế hoạch hình của unit thì không ghi vào `content` (Q-D), để không vẽ hai lần.
- **C2:** mọi chữ trên đồ hoạ đều ở `on_screen_text`. Đánh đổi: chữ không đi theo hình khi vẽ lại hay khi dựng chuyển động từng phần.
- **C3:** mọi chữ đều ở tài sản. Đánh đổi: tiêu đề, chú thích đổi theo shot phải vẽ lại tài sản.

### Dữ liệu cũ của ma trận góc × trạng thái
- **D1 (chọn, Q-B):**
  - Tài sản mà không trạng thái nào có `views` được coi là mọi trạng thái ở mọi góc, đúng hành vi bộ vẽ hiện nay.
  - Rendering điền danh sách tường minh khi đọc và luôn ghi khoá `views` khi lưu.
  - Đọc rồi ghi lại một tài sản cũ vì vậy không đổi hành vi.
- **D2:** `views` rỗng luôn nghĩa là chỉ góc chính, kể cả tài sản cũ. Đánh đổi: shot cũ chọn góc phụ bị đẩy sang ghi chú hàng loạt.

## Decision
- Chọn Option A với C1 và D1.
- Trạng thái đầu luôn có ở mọi góc của tài sản (Q-A).
- Phông nền thiếu `anchor`/`facing` lấy `center`/`none`.
- `scale.ref` lưu `asset_id`. visual-service đổi tên → mã như `parent` và `target`. Không xoá được tài sản đang là `scale.ref` của tài sản khác (`409 asset_in_use`).
- Ảnh xem trước tài sản có trạng thái là lưới: hàng = trạng thái, cột = góc. Mọi ô được khai đều được vẽ (Q2).
- Kiểm cặp góc × trạng thái trong code là kiểm tĩnh, cùng cách nhận nhánh của G1/G2.
- Thiếu trường mới chỉ là cảnh báo, ở mọi dự án (Q3).

## Rationale
- Thông tin có cấu trúc là thứ duy nhất máy kiểm và bước sau đọc được. Văn bản tự do chỉ giúp bộ vẽ.
- Giữ "thiếu = cảnh báo" để không chặn dự án đang chạy. Giữ "sai = lỗi" để dữ liệu trong DB luôn đúng dạng, như các trường của ADR-0057.
- Đặt luật dữ liệu cũ của ma trận ở rendering (nơi giữ dữ liệu), nên visual-service, web-gui và các tài liệu chốt chỉ thấy danh sách tường minh.

## Consequences
- **Tích cực:**
  - Bộ vẽ nhận hình dáng, cỡ, điểm đặt, chữ cố định và bố cục phông.
  - Slot của `content` thành `<Part>` bắt buộc, nên khâu dựng làm chữ hiện ra từng phần được.
  - Bước 13 đọc được `facing`, `anchor`, `scale` từ manifest.
  - Lưới xem trước cho Creator thấy đủ mọi ô được khai.
  - Dự án cũ chạy tiếp, không phải chuyển đổi dữ liệu.
- **Tiêu cực / chấp nhận:**
  - `project_assets` thêm cột `appearance`, `scale_ref`, `scale_ratio`, `anchor`, `facing`, `content`, `backdrop_layout`.
  - `storyboard.json` lên schema `"2.1"`, `asset-manifest.json` lên `"1.1"`.
  - Tài sản cũ nhiều góc và nhiều trạng thái có lưới xem trước lớn hơn ở lần vẽ lại sau.
  - Kiểm tĩnh không chứng minh có nhánh riêng cho từng cặp góc × trạng thái; bằng chứng là lưới xem trước.
  - Bộ vẽ nền chỉ tách bốn lớp `sky`, `far`, `mid`, `near`. Lớp có tên khác chỉ được cảnh báo.
  - Câu chữ mới gửi bộ vẽ cần Creator duyệt trước khi code.
