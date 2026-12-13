# CR-148 — Bước 11: danh sách tài sản đủ chi tiết để vẽ và dựng

Trạng thái: yêu cầu đã chốt (2026-12-12, Creator trả lời Q1–Q3 và yêu cầu chia task). Nhánh `feature/cr-148-asset-spec-detail`.

## Vấn đề

Hai lượt AI của bước 11 lập danh sách tài sản: lượt khung (`storyboard_assets`) và lượt chi tiết (`storyboard_asset_detail`, seed ở `services/visual-service/internal/domain/storyboard_prompt_seeds.go`). Danh sách hiện đã đủ thông tin cho chuyển động: loại, hạng, cỡ cảnh gần nhất, thao tác, góc nhìn, trạng thái, bộ phận cử động. Nhưng còn bảy chỗ thiếu khiến hình bị sót, vẽ không ổn định, hoặc khó dựng ở bước 13 và 16.

| # | Chỗ thiếu | Hệ quả hiện nay |
|---|---|---|
| 1 | Chỉ lập tài sản cho thứ xuất hiện ở ≥ 2 unit hoặc cần giữ diện mạo suốt video. | Prompt viết shot chỉ cho đặt tài sản đã duyệt. Thứ không có tài sản chỉ được ghi vào notes. Một vật là chủ thể của đúng một unit sẽ không bao giờ được vẽ. |
| 2 | `portrayal` chỉ hỏi "gợi ra cảm giác gì". Không trường nào tả hình dáng. | Bộ vẽ tự đoán hình khối, bộ phận, chất liệu từ cách vẽ chung của khái niệm. Mỗi lần vẽ lại ra một hình khác. |
| 3 | Không có cỡ tương đối giữa các tài sản. | Bàn tay cầm điện thoại, nhân vật cạnh bàn: máy không biết vật nào to hơn bao nhiêu. |
| 4 | Không có điểm neo và hướng mặt của cả tài sản. | Không biết hình đứng trên mặt đất hay lơ lửng, quay trái hay phải. Bố cục và lật hình ở bước 13 và 16 phải đoán. |
| 5 | Đồ hoạ thông tin và giao diện không có nội dung cụ thể. | Biểu đồ, bảng, màn hình app không có nhãn, số liệu, ô chữ cố định. |
| 6 | Phông nền thiếu cấu trúc. | Không có lớp xa và gần, đường chân trời, vùng trống để đặt nhân vật. |
| 7 | Không ghi trạng thái nào cần ở góc nào. | Số bản vẽ bằng góc nhân trạng thái nhưng không khai báo. Ảnh xem trước chỉ hiện các trạng thái ở góc chính. |

## Đề xuất (Creator xem và sửa)

### Mục 1. Tiêu chí lập tài sản (chỉ sửa prompt lượt khung)
Một thứ thành tài sản khi thoả **một** trong ba điều kiện:
- xuất hiện ở từ hai unit trở lên;
- cần giữ nguyên diện mạo suốt video;
- **là chủ thể hay vật chính của ít nhất một unit**, tức thông tin hình bắt buộc của unit đó cần thấy nó.

Thứ chỉ thoáng qua vẫn không thành tài sản.

### Mục 2. Trường mới `appearance` (lượt chi tiết)
Mô tả hình dáng để vẽ, viết tự do, gồm: hình khối tổng thể và tỉ lệ, các bộ phận chính và vị trí của chúng, chất liệu và bề mặt, các chi tiết nhận dạng. Phải theo cách vẽ đã chốt của khái niệm.
- `portrayal` giữ nghĩa cũ: cảm giác, vai trò.
- Bộ vẽ nhận cả hai trường. Điều kiện để vẽ vẫn là có `portrayal`; thiếu `appearance` chỉ hiện cảnh báo (xem Dữ liệu cũ).

### Mục 3. Trường mới `scale` (lượt khung)
Cỡ tương đối, ghi `{ref, ratio}`:
- `ref` là name của một tài sản khác trong danh sách, thường là tài sản hero hoặc tài sản nó thao tác cùng;
- `ratio` là chiều cao của tài sản này chia cho chiều cao của `ref` (ví dụ 0.15).

Phông nền, và tài sản không so được với thứ gì, để `ref` trống. Máy kiểm tra thêm: tài sản có thao tác với một target thì nên có `scale` so với target đó hoặc so với cùng một `ref`.

### Mục 4. Trường mới `anchor` và `facing` (lượt khung)
- `anchor` là điểm đặt của cả hình, CHỈ lấy trong danh sách: `bottom_center` (đứng trên mặt), `center` (lơ lửng, đồ hoạ), `top_center` (treo), `left_center`, `right_center` (gắn vào mép, cạnh). Tài sản có cha thì điểm gắn vào cha vẫn nằm ở `articulation` như hiện nay.
- `facing` là hướng mặt ở góc chính: `left`, `right`, `viewer` (nhìn thẳng), `none` (không có hướng, ví dụ biểu tượng tròn). Trường này đi vào manifest bước 12 để bước 13 đọc. Lật hình tự động khi dựng nằm ngoài CR này.

Phông nền mặc định `anchor = center`, `facing = none`.

### Mục 5. Trường mới `content` cho đồ hoạ thông tin và giao diện (lượt chi tiết)
Áp dụng cho type thuộc nhóm Đồ hoạ thông tin và Giao diện (chart, flowchart, gauge, data_strip, formula, timeline, map, table, screen_ui). Là danh sách `{slot, text}`:
- `slot` là tên ô hay phần tử: chữ thường tiếng Anh không dấu, ví dụ `bar_1`, `axis_x`, `cell_3`;
- `text` là nhãn, số hay công thức nằm cố định trên hình.

Mỗi `slot` cũng là một phần tách riêng trong `articulation` để khâu dựng làm nó hiện ra từng phần. Dữ kiện phải lấy từ mục khái niệm đã chốt và lời thoại của các unit, không tự bịa số.

> **Q1 — đã chốt:** chỉ chữ là một phần của chính hình (số trên trục, ô trong bảng, nhãn cột) nằm trong tài sản. Chú thích và tiêu đề vẫn là `on_screen_text` của shot.

### Mục 6. Trường mới `backdrop_layout` cho phông nền (lượt chi tiết, chỉ type `backdrop`)
Gồm ba phần:
- `layers`: danh sách `{layer, description}` theo thứ tự xa đến gần (`far`, `mid`, `near`). Mỗi lớp là một phần tách để làm parallax.
- `horizon`: vị trí đường chân trời hay mặt sàn: `high`, `middle`, `low`, `none`.
- `free_zones`: vùng để trống cho tài sản khác đứng vào, CHỈ lấy trong danh sách vị trí của bố cục shot (lưới 3×3: `upper_left` … `center` … `lower_right`).

Máy kiểm tra: mỗi `layer` phải có trong `articulation`, và các vị trí đặt subject trong shot dùng phông này nên rơi vào `free_zones` (cảnh báo, không chặn).

### Mục 7. Ma trận góc × trạng thái
- Trạng thái thêm trường `views`: các góc mà trạng thái đó cần, CHỈ lấy trong `views` của tài sản. Để trống nghĩa là chỉ cần ở góc chính.
- Máy kiểm tra code có đủ từng cặp góc × trạng thái được khai.
- Ảnh xem trước vẽ lưới: hàng là trạng thái, cột là góc, chỉ các ô được khai.
- Prompt viết shot: `asset_refs.state` phải là trạng thái có ở góc mà shot chọn. Không có thì chọn trạng thái gần nhất và ghi notes, như quy tắc hiện nay.

> **Q2 — đã chốt:** vẽ đủ mọi ô góc × trạng thái được khai, không giới hạn.

## Dữ liệu cũ
Theo cách đã làm ở CR-133a, dự án cũ giữ hành vi cũ: tài sản thiếu trường mới vẫn vẽ được và vẫn qua bước 12, 15. Ở đó chỉ hiện **cảnh báo** thiếu. Khi chạy lại AI lượt chi tiết, các trường mới sẽ được điền.

> **Q3 — đã chốt:** thiếu trường mới chỉ là cảnh báo, ở mọi dự án; không chặn vẽ, không chặn bước 12 và 15.

## Phạm vi ảnh hưởng (ước tính, chốt ở bước thiết kế)

| Service | Thay đổi |
|---|---|
| visual-service | Hai prompt seed `storyboard_assets` và `storyboard_asset_detail`, prompt `storyboard_unit` (mục 7), cách đọc reply, cách ghi tài sản. Bổ sung trường vào manifest bước 12 và kiểm tra bước 15. |
| rendering | Cột mới của `project_assets` (migration), `describe_for_drawing` đưa trường mới cho bộ vẽ, kiểm tra code (góc × trạng thái, layer, slot), lưới xem trước. |
| web-gui | Hộp sửa tài sản và thẻ chi tiết ở bước 11 hiện và sửa được trường mới, lưới xem trước. Theo luật UI-first, **làm mockup và chờ Creator chốt trước khi code**. |
| api-gateway | Chỉ chuyển tiếp, khả năng không đổi. |

## Kiểm tra trùng
- Nhánh đang mở `fix/shot-render-queue-progress` sửa `services/rendering/adapters/rendering/illustration_previewer.py`. Mục 7 (lưới xem trước) có thể đụng cùng file. Nên chờ nhánh fix đó deliver trước khi code phần này.
- Không CR nào khác đang mở.

## Thứ tự làm đề xuất
1. Duyệt yêu cầu này (trả lời Q1–Q3).
2. Nháp nguyên văn câu chữ prompt mới cho cả ba prompt, chờ Creator duyệt.
3. Mockup UI bước 11, chờ chốt.
4. Thiết kế, contract, ADR.
5. Creator chạy `/analyze` để chia task, rồi `/run-tasks`.
