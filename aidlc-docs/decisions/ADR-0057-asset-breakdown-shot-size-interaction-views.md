# ADR-0057: Bảng phân rã tài sản: loại, hạng, cỡ cảnh gần nhất, thao tác, bộ phận cử động, góc nhìn

**Trạng thái:** Proposed · **Ngày:** 2026-12-02

## Bối cảnh

Một bàn tay là vai phụ (`support`) nhưng được quay cận cảnh và cầm nắm một vật; bộ vẽ lại vẽ nó thành một cái găng liền khối, vì mọi quyết định về mức chi tiết đang đi theo một trường duy nhất là `tier` (hạng của tài sản trong video). Hôm nay `tier` quyết định cùng lúc:

- cỡ hình trong khung (bảng `CAMERA_SCALE` ở `services/rendering/remotion_project/src/illustration-preview/host.tsx`);
- câu hướng dẫn mức chi tiết gửi bộ vẽ;
- luật kiểm hình (hình `hero` phải có đủ lớp chi tiết, hình `background` được phép giản lược);
- dòng hạng trong mô tả gửi bộ vẽ;
- `detail_level` của hình khi vào thư viện.

Hạng nói tài sản quan trọng đến đâu trong cả video; nó không nói tài sản được nhìn gần đến đâu, được thao tác ra sao, có bộ phận nào cử động, hay phải thấy từ những góc nào. Bảng phân rã tài sản của studio ghi đủ các mục đó. `kind` chỉ có `figure|backdrop` nên nhân vật, đạo cụ và đồ hoạ không phân biệt được; tài sản chỉ có một ảnh xem trước nên không kiểm được việc vẽ đủ góc.

## Quyết định

1. **`kind` ∈ `character|prop|graphic|backdrop`.** Ở rendering, `kind` ánh xạ sang bộ vẽ: `backdrop` → bộ vẽ `backdrop`, ba loại còn lại → bộ vẽ `figure` (cùng hướng dẫn bộ vẽ `figure` của ADR-0056). Thư viện hình giữ nguyên hai loại `figure` và `backdrop`; hình từ tài sản vào thư viện mang loại đã ánh xạ.
2. **`tier` giữ `hero|support|background` và chỉ còn quyết định cỡ hình trong khung** (`CAMERA_SCALE` ở `host.tsx`). Nhãn hiển thị theo loại: nhân vật A/B/C; đạo cụ hero/phụ/trang trí; graphic chính/phụ/phụ trợ; nền chính/phụ/xa. Nhãn chỉ là cách gọi ở giao diện và prompt; giá trị lưu vẫn là `hero|support|background`.
3. **`closest_view` ∈ `extreme_close|close|medium|wide|extreme_wide`**: cỡ cảnh gần nhất mà tài sản sẽ xuất hiện, tính theo diện tích tài sản chiếm màn hình:
   - `extreme_close`: một bộ phận của tài sản lấp khung;
   - `close`: cả tài sản lấp gần hết khung;
   - `medium`: khoảng nửa khung;
   - `wide`: nhỏ trong cảnh;
   - `extreme_wide`: rất nhỏ hoặc ở xa.
4. **Mức chi tiết khi vẽ = mức cao hơn giữa mức theo hạng và mức theo cỡ cảnh.** `DetailLevel` (`rich|medium|silhouette`) hiện có được giữ. Theo hạng: `hero` → `rich`, `support` → `medium`, `background` → `silhouette`. Theo cỡ cảnh: `extreme_close`, `close` → `rich`; `medium`, `wide` → `medium`; `extreme_wide` → `silhouette`. Với `extreme_close`, mô tả gửi bộ vẽ thêm yêu cầu chi tiết bề mặt cho bộ phận được cận (vân, nếp, mép, ốc vít…). Rendering **tính** `detail_level` từ hai trường này, trả trong tài sản và dùng nó cho câu hướng dẫn bộ vẽ, luật kiểm hình, dòng trong mô tả và `detail_level` của hình khi vào thư viện; người gọi không gửi.
5. **`interactions` là mảng `{verb, target, part}`.** `verb` ∈ `grip|pinch|press|turn|insert|lift|pull|push|open|close|point|carry`; `target` là `asset_id` của một tài sản cùng dự án, hoặc `""` khi thao tác không nhằm vào tài sản nào (giá trị lưu ở rendering luôn là một trong hai); trong reply pha 1, AI được ghi `target` là tên (`name`) của một tài sản khác trong cùng danh sách reply hoặc `asset_id` của một tài sản được giữ qua `same_as`, và visual-service đổi tên thành `asset_id` sau khi cấp mã; `part` là tên bộ phận của tài sản thực hiện thao tác (ví dụ ngón cái). Đây là thao tác mà tài sản **chủ động làm**; tài sản bị thao tác không cần ghi ngược lại.
6. **`articulation` là mảng `{part, pivot}`** do pha 2 (chi tiết tài sản) viết: mỗi mục là một bộ phận cử động và điểm xoay của nó. Bộ vẽ dựng một `<Part>` cho từng mục.
7. **`views` ⊆ `front|three_quarter|side|back|top`**, không rỗng, không trùng. Component của tài sản nhận prop `angle` nhận một trong các giá trị đó; không dùng tên `view` vì trùng `view` `outside|cutaway|exploded` của `<Mechanism>`. Bộ vẽ dựng nhánh riêng cho từng góc trong `views`. Ảnh xem trước tài sản là **bảng turnaround**: mỗi góc một ô có nhãn; tài sản chỉ có một góc thì giữ ảnh đơn như cũ.
8. **Composition của shot có `subject_angle` và `main_object_angle`** (góc của chủ thể và vật chính), mặc định là góc đầu tiên trong `views` của tài sản. Góc không nằm trong `views` của tài sản là **lỗi cứng** (`400` ở ghi shot, `502` ở reply AI, máy kiểm chặn ở duyệt shot).
9. **Cảnh báo mềm, không chặn**, khi shot đưa tài sản vào gần hơn `closest_view` của nó, so theo **bậc cỡ cảnh**, không theo diện tích. Thứ tự bậc: `extreme_wide` < `wide` < `medium` < `close` < `extreme_close`. Bậc của shot lấy từ `camera_view`: `wide` → `wide`, `medium` → `medium`, `close` → `close`, `comparison` tính như `medium`. Hạng chỉnh bậc: `hero` giữ bậc của shot; `support` và `background` lùi ra xa một bậc (`close` → `medium`, `medium` → `wide`, `wide` → `extreme_wide`). Bậc thu được gần hơn `closest_view` của tài sản thì có cảnh báo: chi tiết đã vẽ có thể không đủ. visual-service tính cảnh báo này khi kiểm shot; nó hiện ở danh sách vấn đề của shot, không chặn duyệt shot hay chốt; Creator quyết định đổi cỡ cảnh hay nâng `closest_view` của tài sản. `CAMERA_SCALE` vẫn chỉ quyết định cỡ hình trong khung.
10. **Xung đột với phong cách đã chốt ở Ngôn ngữ hình ảnh** (ví dụ phong cách ghi "không ngón chi tiết" trong khi tài sản cầm nắm): pha 2 giữ phong cách, nhưng ghi ra bộ phận tối thiểu mà thao tác cần (ví dụ ngón cái tách khỏi khối ngón) trong `articulation` và `expressions`. Không bỏ thao tác, không phá phong cách.
11. **Dữ liệu cũ** được chuyển bằng một script backfill, không vẽ lại: `backdrop` giữ nguyên; `figure` thành `prop`, rồi script đổi sang `character` cho tài sản có `concept_id` thuộc danh sách nhân vật của Ngôn ngữ hình ảnh; `closest_view` theo hạng (`hero` → `close`, `support` → `medium`, `background` → `wide`); `interactions` và `articulation` rỗng; `views` là `["front"]`. `status`, `code`, `version` giữ nguyên.

**Phân chia hai pha.** Phần khung (pha 1, vai `storyboard_assets`) lập: `concept_id`, `name`, `kind`, `tier`, `closest_view`, `interactions`, `views`, `base_illustration_id`, `units`. Phần chi tiết (pha 2, vai `storyboard_asset_detail`) viết: `portrayal`, `must_not_imply`, `palette_tokens`, `expressions` (phải liệt kê đủ tư thế mà mỗi thao tác trong `interactions` cần) và `articulation`.

## Hệ quả

- Lượt vẽ dài hơn (nhiều góc, nhiều `<Part>`) và dễ vượt giới hạn số hình con của bộ vẽ khi tài sản có nhiều góc; cần theo dõi và, nếu vượt, giảm `views` hay tách tài sản.
- `kind` đổi giá trị ở nhiều nơi: rendering (miền, kiểm đầu vào, ánh xạ bộ vẽ), visual-service (reply AI, ghi, máy kiểm), web-gui (form, nhãn theo loại), prompt; dữ liệu cũ cần script backfill chạy một lần.
- Bốn prompt đổi câu chữ (`storyboard_assets`, `storyboard_asset_detail`, `storyboard_unit`, và hướng dẫn bộ vẽ `figure`); theo quy tắc của dự án, Creator phải duyệt câu chữ trước khi sửa seed.
- Tài sản sửa `closest_view`, `interactions`, `views` hay `articulation` về `planned` vì bản vẽ cũ không còn khớp.
- Chi tiết trường, route và mã lỗi: [`storyboard-v1.md`](../../docs/contracts/storyboard-v1.md). Liên quan: [ADR-0051](ADR-0051-storyboard-split-visual-service-and-rendering.md), [ADR-0055](ADR-0055-on-screen-text-as-object-labels.md), [ADR-0056](ADR-0056-material-profiles-and-drawer-guides-in-rendering-db.md).
