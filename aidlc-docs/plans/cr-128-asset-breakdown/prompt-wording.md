# CR-128: Câu chữ prompt (bản nháp chờ Creator duyệt)

Nguồn thiết kế: [ADR-0057](../../decisions/ADR-0057-asset-breakdown-shot-size-interaction-views.md), [storyboard-v1.md](../../../docs/contracts/storyboard-v1.md).

Bản này chỉ là câu chữ. Chưa sửa seed hay code nào. Sau khi Creator duyệt (hoặc sửa), T5 và T8 chép đúng từng chữ vào seed và code.

Mỗi mục ghi **TRƯỚC** (nguyên văn hiện tại ở HEAD) và **SAU** (câu chữ đề xuất) cho từng đoạn bị đổi. Đoạn không ghi ở đây giữ nguyên. Với prompt dài, chỉ chép đoạn đổi kèm dòng tiêu đề để định vị.

## 0. Quyết định câu chữ chung (cần Creator xác nhận)

| # | Điểm | Đề xuất |
|---|------|---------|
| Q1 | `target` của `interactions` trong reply **pha 1** | ADR-0057 mục 5 cho phép `name` của một tài sản trong cùng reply, hoặc `asset_id` của tài sản được giữ qua `same_as`. Prompt chỉ dạy AI **một** cách: luôn ghi `name` (tài sản giữ qua `same_as` cũng có `name` trong reply), vì tài sản mới chưa có mã và một cách duy nhất ít lỗi hơn. Reply có mã của tài sản được giữ thì vẫn hợp lệ theo ADR. |
| Q2 | Cách viết tên bộ phận (`part`) | Chữ thường tiếng Anh, ASCII, không dấu, nối bằng `_` (ví dụ `thumb`, `lid`). Lý do: cùng một tên đi qua `interactions.part` (pha 1), `articulation.part` (pha 2) và `<Part name="…">` trong code, và bộ kiểm hình so khớp từng ký tự. `pivot` viết tiếng Việt. Ví dụ trong hợp đồng (`"part": "thumb"`, `"pivot": "gốc ngón cái"`) đã theo cách này. |
| Q3 | Tên biến mới của bộ vẽ | **`{{build}}`**, thay `{{tier}}` trong `illustration_drawer.txt`. `FIGURE_VARIABLES` đổi `"tier"` thành `"build"`. Bộ vẽ `backdrop` (`illustration_backdrop_drawer.txt`) không có biến này và không đổi. |
| Q4 | Bộ phận trên nhân vật có `<Rig>` | `<Part>` chỉ chạy bên trong `<Mechanism>` (kit ném lỗi nếu không). Đề xuất: bộ phận cử động của nhân vật vẫn là `<Part>`, đặt trong một `<Mechanism>` nằm bên trong `<Bone>` mang bộ phận đó. Nếu Creator muốn bộ phận trùng xương (ví dụ cả cánh tay) chỉ là `<Bone>` thì bộ kiểm hình của T5 phải nhận cả `<Bone>` cùng tên; câu chữ ở mục 4 cần đổi theo. |
| Q5 | Phông nền (`backdrop`) có nhiều góc | Bộ vẽ nền không có khối yêu cầu dựng nên không dựng nhánh `angle`. Đề xuất thêm vào prompt pha 1 câu: «phông nền chỉ ghi một góc». ADR không có câu này, nên để ở dạng **tuỳ chọn [Q5]** trong mục 1; Creator bỏ hoặc giữ. |
| Q6 | Mức `silhouette` của nhân vật | Câu hiện có của hạng phông ghi «không mặt». Bản nháp giữ nguyên câu này cho mức `silhouette`, kể cả với nhân vật (ví dụ nhân vật C ở rất xa). Creator xác nhận hoặc cho bỏ «không mặt» khi loại là `character`. |

---

## 1. `storyboard_assets` (pha 1), `storyboardAssetsVI`

File: `services/visual-service/internal/domain/storyboard_prompt_seeds.go`

### 1a. Câu mở đầu

TRƯỚC:
```text
Ở lượt này bạn chỉ lập KHUNG DANH SÁCH TÀI SẢN: những nhân vật, vật thể và phông nền sẽ được vẽ MỘT LẦN rồi dùng lại ở nhiều shot.
```
SAU:
```text
Ở lượt này bạn chỉ lập KHUNG DANH SÁCH TÀI SẢN: những nhân vật, vật thể, hình đồ hoạ và phông nền sẽ được vẽ MỘT LẦN rồi dùng lại ở nhiều shot.
```

### 1b. VIỆC CẦN LÀM: các dòng `kind`, `tier`, `base_illustration_id` và các trường mới

TRƯỚC:
```text
- kind: figure (nhân vật, vật thể) hoặc backdrop (phông nền).
- tier: hero (thứ video nói về, vẽ chi tiết nhất), support (vai nhỏ) hoặc background (cảnh nền, vẽ đơn giản). Hạng tính theo vai của tài sản TRONG VIDEO NÀY, không theo bản chất của vật.
- base_illustration_id: id của MỘT hình trong thư viện nếu hình đó thật sự làm nền tốt cho tài sản: loại của hình gốc phải trùng kind của tài sản (figure với figure, backdrop với backdrop) và tên, thẻ của hình hợp với thứ tài sản thể hiện; không có hình hợp thì "". CHỈ dùng id có trong thư viện.
- units: các mã unit mà tài sản xuất hiện, theo thứ tự; CHỈ dùng mã có trong kế hoạch hình.
```
SAU:
```text
- kind: loại của tài sản, một trong bốn giá trị:
  - character: nhân vật hoặc con vật diễn bằng cả thân, có tư thế và nét mặt (thường là mục loại nhân vật trong ngôn ngữ hình ảnh).
  - prop: vật có hình khối được nhìn, được dùng hoặc tự vận hành: đồ vật, dụng cụ, máy móc, công trình, cây cỏ, hay một phần cơ thể đứng riêng trong khung mà không diễn như một nhân vật.
  - graphic: ký hiệu mang thông tin, không có vật thật ngoài đời tương ứng: biểu tượng, mũi tên, sơ đồ, biểu đồ, hình gán cho một khái niệm trừu tượng.
  - backdrop: phông nền, không gian nằm phía sau các hình khác và phủ cả khung.
  Phân vân giữa hai loại thì hỏi: ngoài đời nó là gì? Sinh vật đang diễn là character; vật có khối là prop; thông tin vẽ thành ký hiệu là graphic; nơi chốn phía sau là backdrop.
- tier: hạng của tài sản theo vai TRONG VIDEO NÀY, không theo bản chất của vật; ghi một trong hero, support, background. Tên gọi theo loại: nhân vật A/B/C, đạo cụ hero/phụ/trang trí, graphic chính/phụ/phụ trợ, nền chính/phụ/xa.
  - hero: thứ video nói về.
  - support: vai nhỏ, đi kèm thứ video nói về.
  - background: chỉ làm cảnh hay trang trí.
  Hạng chỉ quyết định tài sản to bao nhiêu trong khung; vẽ kỹ đến đâu còn do cỡ cảnh gần nhất ở dưới.
- closest_view: cỡ cảnh gần nhất mà tài sản sẽ xuất hiện, tính theo phần màn hình tài sản chiếm ở shot gần nhất mà các unit của nó cần:
  - extreme_close: một bộ phận của tài sản lấp khung;
  - close: cả tài sản lấp gần hết khung;
  - medium: khoảng nửa khung;
  - wide: nhỏ trong cảnh;
  - extreme_wide: rất nhỏ hoặc ở xa.
  Chọn đúng mức các unit cần: gần hơn mức cần thì tốn công vẽ, xa hơn thì hình thiếu chi tiết khi được quay gần.
- interactions: các thao tác tài sản này CHỦ ĐỘNG làm trong các unit của nó, mỗi mục {verb, target, part}; không thao tác gì thì [].
  - verb CHỈ là một trong: grip (nắm trọn), pinch (kẹp giữa hai đầu), press (ấn), turn (vặn, xoay), insert (cắm, đưa vào), lift (nhấc lên), pull (kéo), push (đẩy), open (mở), close (đóng), point (chỉ vào), carry (mang đi).
  - target là name của tài sản bị thao tác, CHỈ lấy trong chính danh sách bạn trả về, chép đúng từng ký tự; thao tác không nhằm vào tài sản nào thì "".
  - part là tên bộ phận của tài sản này làm thao tác: chữ thường tiếng Anh không dấu, nối bằng gạch dưới (ví dụ thumb, lid). Cùng một bộ phận thì luôn cùng một tên.
  Tài sản bị thao tác không ghi ngược lại thao tác đó.
- views: các góc nhìn tài sản cần có để diễn các unit của nó, ít nhất một, không lặp, CHỈ lấy từ front (chính diện), three_quarter (nghiêng ba phần tư), side (ngang), back (phía sau), top (từ trên xuống). Góc đầu tiên là góc dùng nhiều nhất. Chỉ thêm góc khi có unit thật sự cần thấy tài sản từ góc đó: mỗi góc là thêm một bản vẽ.[Q5: Phông nền chỉ ghi một góc.]
- base_illustration_id: id của MỘT hình trong thư viện nếu hình đó thật sự làm nền tốt cho tài sản: loại của hình gốc phải hợp với kind của tài sản (backdrop với backdrop; character, prop, graphic với figure) và tên, thẻ của hình hợp với thứ tài sản thể hiện; không có hình hợp thì "". CHỈ dùng id có trong thư viện.
- units: các mã unit mà tài sản xuất hiện, theo thứ tự; CHỈ dùng mã có trong kế hoạch hình.
```
(Dòng `concept_id`, `name`, `same_as` giữ nguyên. Thứ tự dòng mới khớp thứ tự khoá trong mẫu JSON.)

### 1c. LUẬT

TRƯỚC:
```text
- Không viết khoá asset_id, status, portrayal, must_not_imply, palette_tokens, expressions: máy tự cấp, hoặc được viết ở lượt sau.
- Viết bằng tiếng Việt; concept_id, name, kind, tier, mã unit và id hình giữ nguyên dạng ASCII như đầu vào.
```
SAU:
```text
- Không viết khoá asset_id, status, detail_level, portrayal, must_not_imply, palette_tokens, expressions, articulation: máy tự cấp, tự tính, hoặc được viết ở lượt sau.
- Viết bằng tiếng Việt; concept_id, name, kind, tier, closest_view, verb, target, part, góc nhìn, mã unit và id hình giữ nguyên dạng ASCII.
```

### 1d. ĐẦU RA (mẫu JSON)

TRƯỚC:
```text
{"assets":[{"same_as":"","concept_id":"...","name":"...","kind":"figure","tier":"support","base_illustration_id":"","units":["VP-001","VP-002"]}]}
```
SAU:
```text
{"assets":[{"same_as":"","concept_id":"...","name":"...","kind":"prop","tier":"support","closest_view":"medium","interactions":[{"verb":"press","target":"...","part":"..."}],"views":["front"],"base_illustration_id":"","units":["VP-001","VP-002"]}]}
```

Ghi chú cho T7: danh sách `{{current_assets}}` (dòng `assetFrameText`) nên in thêm `closest_view`, `views` và `interactions` với `target` là **tên** tài sản đích (theo Q1), để AI giữ hay sửa đúng giá trị đang có.

---

## 2. `storyboard_asset_detail` (pha 2), `storyboardAssetDetailVI`

File: `services/visual-service/internal/domain/storyboard_prompt_seeds.go`

### 2a. Tiêu đề khối tài sản đang viết

TRƯỚC:
```text
## TÀI SẢN ĐANG VIẾT (mã, khái niệm, tên, loại, hạng, hình gốc)
{{asset}}
```
SAU:
```text
## TÀI SẢN ĐANG VIẾT (mã, khái niệm, tên, loại, hạng, cỡ cảnh gần nhất, thao tác, góc cần có, hình gốc)
{{asset}}
```
Ghi chú cho T7: dòng `{{asset}}` in đúng các cột theo thứ tự này; thao tác in dạng `verb target bằng part` (target là tên tài sản), nhiều thao tác cách nhau bằng `; `, không có thì `(không có)`.

### 2b. VIỆC CẦN LÀM: `expressions` và trường mới `articulation`

TRƯỚC:
```text
- expressions: các biểu cảm hoặc tư thế tài sản cần có để diễn ra các unit ở trên; không cần thì [].
```
SAU:
```text
- expressions: các biểu cảm hoặc tư thế tài sản cần có để diễn ra các unit ở trên. Mỗi thao tác của tài sản cần ít nhất một tư thế, tả rõ bộ phận làm thao tác đang ở đâu và ra sao; unit cho thấy cả quá trình thì thêm tư thế trước và sau thao tác. Không cần thì [].
- articulation: các bộ phận cử động của tài sản, mỗi mục {part, pivot}. part là tên bộ phận; pivot là điểm xoay hay điểm gắn của bộ phận đó trên tài sản, tả bằng lời (ví dụ «gốc ngón cái», «bản lề nắp»). Mỗi part trong thao tác của tài sản phải có một mục cùng tên, chép đúng từng ký tự. Chỉ thêm bộ phận khác khi unit cần thấy nó cử động. Không có bộ phận cử động thì [].
```

### 2c. LUẬT

TRƯỚC:
```text
- Chỉ dựa vào đầu vào ở trên; không trái cách vẽ và điều không được gợi ý đã chốt.
- Không đổi mã, khái niệm, tên, loại, hạng hay hình gốc của tài sản.
- Các trường Creator đã sửa tay giữ nguyên giá trị đang có, trừ khi ghi chú của Creator yêu cầu đổi.
- Viết bằng tiếng Việt; token màu giữ nguyên dạng ASCII như đầu vào.
```
SAU:
```text
- Chỉ dựa vào đầu vào ở trên; không trái cách vẽ và điều không được gợi ý đã chốt.
- Khi cách vẽ đã chốt làm mất một bộ phận mà thao tác của tài sản cần (ví dụ cách vẽ gộp nhiều phần thành một khối trong khi tài sản phải kẹp hay vặn bằng một phần trong đó), không bỏ thao tác và không phá cách vẽ: ghi rõ bộ phận tối thiểu cần tách ra (ví dụ ngón cái tách khỏi khối ngón) vào articulation và expressions, và tả nó vẫn theo đúng phong cách đã chốt.
- Không đổi mã, khái niệm, tên, loại, hạng, cỡ cảnh gần nhất, thao tác, góc cần có hay hình gốc của tài sản.
- Các trường Creator đã sửa tay giữ nguyên giá trị đang có, trừ khi ghi chú của Creator yêu cầu đổi.
- Viết bằng tiếng Việt; token màu và tên bộ phận (part) giữ nguyên dạng ASCII như đầu vào.
```

### 2d. ĐẦU RA (mẫu JSON)

TRƯỚC:
```text
{"detail":{"portrayal":"...","must_not_imply":["..."],"palette_tokens":["..."],"expressions":["..."]}}
```
SAU:
```text
{"detail":{"portrayal":"...","must_not_imply":["..."],"palette_tokens":["..."],"expressions":["..."],"articulation":[{"part":"...","pivot":"..."}]}}
```

---

## 3. Prompt viết shot của bước 11

Ba prompt có trường `composition` nên cùng đổi: `storyboard_unit` (`storyboardUnitVI`, viết shot), `storyboard_shot_fix` (`storyboardShotFixVI`) và `storyboard_finding_fix` (`storyboardFindingFixVI`). Hai prompt sửa cần đổi vì góc sai là lỗi cứng do máy kiểm chặn, và lượt sửa bố cục là cách AI sửa lỗi đó; mẫu JSON của chúng thiếu hai khoá góc thì reply bỏ mất góc đang có. File: `services/visual-service/internal/domain/storyboard_prompt_seeds.go`. `storyboard_review` không đổi.

### 3a. `storyboard_unit`: tiêu đề danh sách tài sản

TRƯỚC:
```text
## TÀI SẢN ĐÃ DUYỆT (mã, tên, loại, hạng, mô tả, biểu cảm)
{{assets}}
```
SAU:
```text
## TÀI SẢN ĐÃ DUYỆT (mã, tên, loại, hạng, cỡ cảnh gần nhất, góc có sẵn, mô tả, biểu cảm)
{{assets}}
```
Ghi chú cho T7: `assetsLinesText` in thêm `cỡ gần nhất: <closest_view>` và `góc: <views cách nhau bằng dấu phẩy>` ngay sau hạng; dòng «Tài sản khác» cuối danh sách in thêm `góc: …` để AI không chọn góc sai khi đưa tài sản đó vào.

### 3b. `storyboard_unit`: VIỆC CẦN LÀM, dòng `composition`

TRƯỚC:
```text
- composition: subject là tài sản hoặc đối tượng chính của khung (ưu tiên mã tài sản); subject_position là vị trí của nó; main_object là vật chính còn lại nếu có, không có thì ""; main_object_position là vị trí của vật đó, không có thì ""; camera_view là góc máy. subject_position, main_object_position và camera_view CHỈ lấy từ các danh sách được phép ở trên.
- Ba trường subject_position, main_object_position và camera_view dùng ba danh sách riêng, không lấy giá trị của danh sách này điền sang trường khác. Tên một vị trí không bao giờ là góc máy: khung chia đôi màn hình thì vị trí lấy từ danh sách vị trí, còn camera_view là comparison.
```
SAU:
```text
- composition: subject là tài sản hoặc đối tượng chính của khung (ưu tiên mã tài sản); subject_position là vị trí của nó; subject_angle là góc nhìn của nó; main_object là vật chính còn lại nếu có, không có thì ""; main_object_position là vị trí của vật đó, không có thì ""; main_object_angle là góc nhìn của vật đó, không có thì ""; camera_view là góc máy. subject_position, main_object_position và camera_view CHỈ lấy từ các danh sách được phép ở trên.
- subject_angle và main_object_angle CHỈ lấy trong góc có sẵn của chính tài sản đó, chép đúng từng ký tự; chọn góc cho người xem thấy rõ điều shot kể. Đối tượng không phải tài sản thì góc của nó là "". Góc không có trong góc có sẵn của tài sản thì khung không dựng được.
- Ba trường subject_position, main_object_position và camera_view dùng ba danh sách riêng, không lấy giá trị của danh sách này điền sang trường khác. Tên một vị trí không bao giờ là góc máy: khung chia đôi màn hình thì vị trí lấy từ danh sách vị trí, còn camera_view là comparison. Góc nhìn của tài sản (front, side…) cũng không phải góc máy.
- Không đưa tài sản vào gần hơn cỡ cảnh gần nhất của nó: tài sản chỉ được vẽ đủ chi tiết tới mức đó (extreme_close: một bộ phận lấp khung; close: cả tài sản lấp gần hết khung; medium: khoảng nửa khung; wide: nhỏ trong cảnh; extreme_wide: rất nhỏ hoặc ở xa). Đây là phần màn hình tài sản chiếm, không phải camera_view; ở cùng góc máy, tài sản hạng cao chiếm nhiều khung hơn tài sản hạng thấp. Khung thật sự cần thấy tài sản gần hơn mức đó thì vẫn viết, và ghi điều đó vào notes để Creator quyết định.
```

### 3c. `storyboard_unit`: LUẬT, dòng ngôn ngữ

TRƯỚC:
```text
- Viết bằng tiếng Việt; mã câu, mã tài sản, vị trí và góc máy giữ nguyên dạng ASCII như đầu vào.
```
SAU:
```text
- Viết bằng tiếng Việt; mã câu, mã tài sản, vị trí, góc nhìn và góc máy giữ nguyên dạng ASCII như đầu vào.
```

### 3d. `storyboard_unit`: ĐẦU RA (mẫu JSON)

TRƯỚC:
```text
{"shots":[{"script_refs":["..."],"shot_purpose":"...","composition":{"subject":"...","subject_position":"...","main_object":"","main_object_position":"","camera_view":"..."},"action_summary":"...","on_screen_text":[{"text":"...","target":"...","style":"..."}],"asset_refs":["..."],"notes":[]}]}
```
SAU:
```text
{"shots":[{"script_refs":["..."],"shot_purpose":"...","composition":{"subject":"...","subject_position":"...","subject_angle":"...","main_object":"","main_object_position":"","main_object_angle":"","camera_view":"..."},"action_summary":"...","on_screen_text":[{"text":"...","target":"...","style":"..."}],"asset_refs":["..."],"notes":[]}]}
```

### 3e. `storyboard_shot_fix`

Tiêu đề `## TÀI SẢN ĐÃ DUYỆT` không có ngoặc liệt kê cột, giữ nguyên (danh sách dùng chung `unitAssetsText` nên có góc theo ghi chú 3a).

VIỆC CẦN LÀM, TRƯỚC:
```text
- composition: subject, subject_position, main_object, main_object_position, camera_view. Giữ nguyên những giá trị không liên quan đến lỗi; chỉ đổi những gì cần đổi để hết lỗi. main_object và main_object_position cùng để trống ("") khi khung không có vật chính.
```
SAU:
```text
- composition: subject, subject_position, subject_angle, main_object, main_object_position, main_object_angle, camera_view. Giữ nguyên những giá trị không liên quan đến lỗi; chỉ đổi những gì cần đổi để hết lỗi. main_object, main_object_position và main_object_angle cùng để trống ("") khi khung không có vật chính.
```

LUẬT, TRƯỚC:
```text
- subject_position, main_object_position và camera_view CHỈ lấy từ các danh sách được phép ở trên, chép đúng từng ký tự.
```
SAU:
```text
- subject_position, main_object_position và camera_view CHỈ lấy từ các danh sách được phép ở trên, chép đúng từng ký tự.
- subject_angle và main_object_angle CHỈ lấy trong góc có sẵn của chính tài sản đó; đối tượng không phải tài sản thì "". Đổi tài sản trong bố cục thì chọn lại góc trong góc có sẵn của tài sản mới.
```

ĐẦU RA, TRƯỚC:
```text
{"composition":{"subject":"...","subject_position":"...","main_object":"","main_object_position":"","camera_view":"..."},"asset_refs":["..."]}
```
SAU:
```text
{"composition":{"subject":"...","subject_position":"...","subject_angle":"...","main_object":"","main_object_position":"","main_object_angle":"","camera_view":"..."},"asset_refs":["..."]}
```

### 3f. `storyboard_finding_fix`

LUẬT, TRƯỚC:
```text
- subject_position, main_object_position, camera_view CHỈ lấy từ các danh sách được phép, chép đúng từng ký tự; hai đối tượng không cùng một vị trí.
```
SAU:
```text
- subject_position, main_object_position, camera_view CHỈ lấy từ các danh sách được phép, chép đúng từng ký tự; hai đối tượng không cùng một vị trí.
- subject_angle và main_object_angle CHỈ lấy trong góc có sẵn của chính tài sản đó; đối tượng không phải tài sản thì "".
```

ĐẦU RA, TRƯỚC:
```text
{"shot_purpose":"...","composition":{"subject":"...","subject_position":"...","main_object":"","main_object_position":"","camera_view":"..."},"action_summary":"...","on_screen_text":[{"text":"...","target":"...","style":"..."}],"asset_refs":["..."]}
```
SAU:
```text
{"shot_purpose":"...","composition":{"subject":"...","subject_position":"...","subject_angle":"...","main_object":"","main_object_position":"","main_object_angle":"","camera_view":"..."},"action_summary":"...","on_screen_text":[{"text":"...","target":"...","style":"..."}],"asset_refs":["..."]}
```

---

## 4. Bộ vẽ hình (`illustration_drawer`): template và khối `{{build}}`

Template: `services/rendering/domain/system_prompts/illustration_drawer.txt` (seed của prompt hệ thống vai `illustration_drawer` ở llm-service; rendering điền biến mỗi lần vẽ). Đoạn `{{helpers}}` là hướng dẫn bộ vẽ ở bảng `drawer_guides` của rendering-db (CR-127, ADR-0056), **không đổi** ở CR này. Khối `{{build}}` do `domain/drawer_prompts.py` dựng, thay `_TIER_TEXT`/`_TIER_SUPPORT_TEXT`/`tier_instruction`.

### 4a. Template: tiêu đề và biến

TRƯỚC:
```text
## HẠNG CỦA HÌNH NÀY TRONG VIDEO

{{tier}}
```
SAU:
```text
## YÊU CẦU DỰNG HÌNH NÀY

{{build}}
```

### 4b. Template: câu tự soát cuối file

TRƯỚC:
```text
Trước khi trả lời, tự soát: bọc trong Figure; khối chính là <Shape material color> (kit tính bóng, viền sáng, vân theo ánh sáng của cảnh — bạn KHÔNG tự tô bóng); không pattern/chữ/ảnh, không tự viết <filter> hay bộ lọc fe*; gradient tự viết tối đa theo hạng (chính 8, phụ 4, phông 0); khối không viền; góc bo tròn; số hình con đúng khoảng của hạng; màu mặc định là màu tự nhiên của vật, màu chính là prop color; nhân vật và con vật dựng trên <Rig> với đủ <Bone> của bộ xương, mắt miệng bằng <Eyes>, <Brows>, <Mouth>; máy móc hạng chính dựng trên <Mechanism> với <Part>; chỉ có mặt khi mô tả yêu cầu vật có mặt/cảm xúc (đồ vật, công trình, thiên nhiên mặc định không mặt); chuyển động nhỏ theo frame nếu là vật sống và tắt được bằng still; mọi nét nằm trong hộp vw × vh; dòng CÁCH GỌI liệt kê đủ giá trị của mọi prop kiểu liệt kê; material, skeleton, tên xương, mood, view, motion chỉ dùng đúng tên trong danh sách linh kiện.
```
SAU:
```text
Trước khi trả lời, tự soát: bọc trong Figure; khối chính là <Shape material color> (kit tính bóng, viền sáng, vân theo ánh sáng của cảnh — bạn KHÔNG tự tô bóng); không pattern/chữ/ảnh, không tự viết <filter> hay bộ lọc fe*; số gradient tự viết và số hình con đúng mức chi tiết ở phần yêu cầu dựng; khối không viền; góc bo tròn; màu mặc định là màu tự nhiên của vật, màu chính là prop color; nhân vật và con vật dựng trên <Rig> với đủ <Bone> của bộ xương, mắt miệng bằng <Eyes>, <Brows>, <Mouth>; máy móc vẽ kỹ dựng trên <Mechanism> với <Part>; mỗi bộ phận cử động trong yêu cầu dựng là một <Part> đúng tên nằm trong <Mechanism>; hình cần nhiều góc thì có prop angle và một nhánh vẽ cho từng góc trong yêu cầu dựng; chỉ có mặt khi mô tả yêu cầu vật có mặt/cảm xúc (đồ vật, công trình, thiên nhiên mặc định không mặt); chuyển động nhỏ theo frame nếu là vật sống và tắt được bằng still; mọi nét nằm trong hộp vw × vh; dòng CÁCH GỌI liệt kê đủ giá trị của mọi prop kiểu liệt kê; material, skeleton, tên xương, mood, view, motion chỉ dùng đúng tên trong danh sách linh kiện (angle là góc nhìn của hình, không phải view của <Mechanism>).
```

### 4c. Khối `{{build}}`: cách ghép

Biến mới: **`{{build}}`**. Nơi dùng: `illustration_drawer.txt` (mục 4a), `FIGURE_VARIABLES` trong `domain/drawer_prompts.py`, điền ở `application/illustration_drawer.py` (`_system_prompt`, chỗ đang gán `values["tier"]`).

Khối gồm các đoạn dưới đây, theo thứ tự, cách nhau bằng một dòng trống. Đoạn nào không có dữ liệu thì bỏ.

| Đoạn | Khi nào có | Dữ liệu |
|------|-----------|---------|
| 1. Mức chi tiết | luôn có | `detail_level` của tài sản (rendering tính); hình thư viện không gắn tài sản dùng mức chi tiết của yêu cầu vẽ như hiện nay |
| 2. Loại | hình của tài sản (`character`, `prop`, `graphic`) | `kind` |
| 3. Bộ phận cử động | `articulation` không rỗng | `articulation` |
| 4. Góc nhìn | hình của tài sản | `views` |
| 5. Chi tiết bề mặt | `closest_view` là `extreme_close` | `closest_view` |

Hình thư viện vẽ độc lập (không gắn tài sản) chỉ có đoạn 1, nên hành vi của nó giữ như trước (chỉ đổi câu chữ).

### 4d. Đoạn 1: mức chi tiết (thay `_TIER_TEXT`, `_TIER_SUPPORT_TEXT`)

TRƯỚC:
```text
HẠNG CHÍNH (hero): hình này là vật hoặc nhân vật mà video nói về — vẽ kỹ, 80–400 hình con, chia bộ phận (<Part>, <Bone>).
```
```text
HẠNG PHỤ (support): hình này có vai nhỏ — 20–80 hình con, đủ để nhận ra ngay, vài bộ phận chuyển động.
```
```text
HẠNG PHÔNG (background): hình này chỉ là vật xa hoặc trang trí — 3–15 hình con, một khối rõ dáng, một vật liệu, không mặt.
```
SAU (khoảng số hình con và số gradient giữ đúng `SHAPE_RANGE` và `MAX_GRADIENTS` của `illustration_style.py`):
```text
MỨC CHI TIẾT: KỸ (rich) — hình được xem gần hoặc là thứ video nói về: vẽ kỹ, 80–400 hình con, chia bộ phận (<Part> trong <Mechanism>, hoặc <Bone> trong <Rig>); gradient tự viết tối đa 8.
```
```text
MỨC CHI TIẾT: VỪA (medium) — 20–80 hình con, đủ để nhận ra ngay, vài bộ phận chuyển động; gradient tự viết tối đa 4.
```
```text
MỨC CHI TIẾT: GIẢN LƯỢC (silhouette) — hình chỉ thấy nhỏ hoặc ở xa: 3–15 hình con, một khối rõ dáng, một vật liệu, không mặt; không gradient tự viết.
```
(Câu «không mặt» của mức giản lược: xem Q6.)

### 4e. Đoạn 2: hướng dẫn theo loại (mới)

`character`:
```text
LOẠI: NHÂN VẬT (character) — dựng trên <Rig> với đủ <Bone> của một bộ xương trong danh sách linh kiện; biểu cảm theo mood và các tư thế mô tả yêu cầu.
```
`prop`:
```text
LOẠI: ĐẠO CỤ (prop) — vật có khối: mỗi khối là <Shape> với material gần nhất chất liệu thật của vật; vật có bộ phận chạy hay cử động thì dựng trên <Mechanism> với một <Part> cho mỗi bộ phận; không mặt trừ khi mô tả yêu cầu.
```
`graphic`:
```text
LOẠI: ĐỒ HOẠ (graphic) — ký hiệu mang thông tin: vẽ phẳng, cạnh, góc và tỉ lệ chính xác như sơ đồ, đọc được ngay ở cỡ nhỏ; không mặt, không bộ xương.
```
`backdrop`: không có đoạn này. Tài sản `backdrop` vẽ bằng bộ vẽ nền (`illustration_backdrop_drawer.txt`), giữ như cũ.

### 4f. Đoạn 3: bộ phận cử động (mới)

Dòng đầu, rồi mỗi mục `articulation` một dòng `- <part> — điểm xoay: <pivot>`:
```text
BỘ PHẬN CỬ ĐỘNG — mỗi bộ phận dưới đây là MỘT <Part name="…"> riêng, name chép đúng từng ký tự, pivot đặt tại điểm xoay ghi kèm, nằm trong một <Mechanism>; với nhân vật, đặt <Mechanism> bên trong <Bone> mang bộ phận đó. Vẽ mỗi bộ phận tách khỏi khối bên cạnh đủ để thấy nó cử động, kể cả khi phong cách gộp các khối; mọi phần khác giữ đúng phong cách:
- thumb — điểm xoay: gốc ngón cái
```
(Dòng `- thumb — …` là ví dụ dữ liệu, code sinh từ `articulation`.)

### 4g. Đoạn 4: góc nhìn (mới)

Một góc (`views` có một phần tử):
```text
GÓC NHÌN: vẽ hình nhìn từ <góc> (<tên góc>).
```
Nhiều góc:
```text
GÓC NHÌN — component nhận prop angle với các giá trị "<góc 1>"|"<góc 2>"|… (mặc định "<góc 1>") và vẽ một nhánh riêng cho từng góc: <góc 1> (<tên góc 1>), <góc 2> (<tên góc 2>), …. Mọi nhánh là cùng một vật: cùng tỉ lệ, cùng màu, cùng tên bộ phận; chỉ đổi hướng nhìn. Bộ phận bị che ở một góc thì không vẽ phần bị che, nhưng <Part> của nó vẫn có trong nhánh đó với cùng name.
```
Tên góc: `front` chính diện, `three_quarter` nghiêng ba phần tư, `side` ngang, `back` phía sau, `top` từ trên xuống.

### 4h. Đoạn 5: chi tiết bề mặt khi cận đặc tả (mới)

```text
CẬN ĐẶC TẢ (extreme_close) — sẽ có shot một bộ phận của hình lấp cả khung: vẽ chi tiết bề mặt của các bộ phận được cận (thường là bộ phận làm thao tác): vân, nếp, mép, khe, đường nối, ốc vít… đúng theo vật, bằng khối và nét của phong cách, không bằng pattern hay ảnh.
```

---

## 5. Mô tả vẽ: `describe_for_drawing`

File: `services/rendering/domain/project_asset.py`. Mô tả đi vào lượt người dùng («Vẽ hình: {mô tả}»). Khối `{{build}}` nói **cách dựng**; các dòng này nói **tài sản là gì và làm gì**.

TRƯỚC (đoạn cuối hàm):
```text
Cần các biểu cảm/trạng thái: {expressions, cách nhau bằng ", "}.
Hạng trong video: {tier} ({nhân vật chính của khung, vẽ công phu | hình phụ, vẽ vừa phải | phông, vẽ đơn giản}).
```
SAU (mỗi dòng chỉ có khi có dữ liệu; dòng `portrayal`, «Không được gợi ra», «Chỉ dùng các màu» giữ nguyên và đứng trước):
```text
Cần các biểu cảm/tư thế: {expressions, cách nhau bằng ", "}.
Loại: {nhãn loại} ({kind}).
Hạng trong video: {nhãn hạng theo loại} ({tier}); hạng quyết định cỡ hình trong khung.
Cỡ cảnh gần nhất: {nhãn cỡ cảnh} ({closest_view}): {định nghĩa}.
Mức chi tiết khi vẽ: {nhãn mức} ({detail_level}).
Thao tác hình này làm: {nhãn verb} ({verb}) {name của tài sản đích} bằng {part}; ….
Bộ phận cử động: {part} (điểm xoay: {pivot}); ….
Góc cần có: {góc} ({tên góc}), ….
```

Bảng nhãn:

| Trường | Giá trị → nhãn |
|--------|----------------|
| `kind` | `character` nhân vật · `prop` đạo cụ · `graphic` đồ hoạ · `backdrop` phông nền |
| `tier` theo loại | nhân vật: `hero` nhân vật A, `support` nhân vật B, `background` nhân vật C · đạo cụ: hero, phụ, trang trí · đồ hoạ: graphic chính, graphic phụ, graphic phụ trợ · phông nền: nền chính, nền phụ, nền xa |
| `closest_view` | `extreme_close` cận đặc tả: một bộ phận của hình lấp khung · `close` cận cảnh: cả hình lấp gần hết khung · `medium` trung cảnh: hình chiếm khoảng nửa khung · `wide` toàn cảnh: hình nhỏ trong cảnh · `extreme_wide` viễn cảnh: hình rất nhỏ hoặc ở xa |
| `detail_level` | `rich` kỹ · `medium` vừa · `silhouette` giản lược |
| `verb` | `grip` nắm trọn · `pinch` kẹp · `press` ấn · `turn` vặn · `insert` cắm vào · `lift` nhấc · `pull` kéo · `push` đẩy · `open` mở · `close` đóng · `point` chỉ vào · `carry` mang |
| góc | `front` chính diện · `three_quarter` nghiêng ba phần tư · `side` ngang · `back` phía sau · `top` từ trên xuống |

Thao tác có `target` rỗng thì bỏ phần tên tài sản đích: `{nhãn verb} ({verb}) bằng {part}`. `target` lưu là `asset_id`; mô tả in **tên** (`name`) của tài sản đó, vì AI vẽ không biết mã.

Ví dụ ghép (dữ liệu giả định để minh hoạ, không phải luật):
```text
Loại: đạo cụ (prop).
Hạng trong video: phụ (support); hạng quyết định cỡ hình trong khung.
Cỡ cảnh gần nhất: cận cảnh (close): cả hình lấp gần hết khung.
Mức chi tiết khi vẽ: kỹ (rich).
Thao tác hình này làm: kẹp (pinch) Key bằng thumb.
Bộ phận cử động: thumb (điểm xoay: gốc ngón cái); index_finger (điểm xoay: gốc ngón trỏ).
Góc cần có: front (chính diện), side (ngang).
```

---

## 6. Việc của các task sau khi duyệt

- T5: chép mục 4 và mục 5 đúng từng chữ; đổi biến `tier` thành `build`. Trước khi đổi seed, kiểm llm-service có bản `illustration_drawer` do Creator sửa đang bật hay không: bản đó còn `{{tier}}` thì bộ vẽ sẽ báo «biến code không biết điền»; báo Creator trước khi đổi.
- T8: chép mục 1, 2, 3 vào `storyboard_prompt_seeds.go`; rebuild và khởi động lại service giữ seed để seeder upsert, và kiểm không có prompt Creator đang bật đè lên seed.
- T7: định dạng các dòng tài sản theo các ghi chú ở 1d, 2a, 3a.
