# CR-148 — Nháp câu chữ ba prompt AI của bước 11 và bước viết shot

Trạng thái: **Creator đã duyệt (2026-12-12)**, kèm các quyết định Q-A…Q-G ở cuối tài liệu. Chỉ áp đúng nguyên văn này vào seed.

Nguồn: yêu cầu đã chốt [cr-148-asset-spec-detail.md](/Users/hoangbaminhngoc/Documents/Project/ConceptFlow/.claude/worktrees/feature-cr-148-asset-spec-detail/aidlc-docs/inception/requirements/cr-148-asset-spec-detail.md). Seed hiện tại: `services/visual-service/internal/domain/storyboard_prompt_seeds.go`, các hằng `storyboardAssetsVI`, `storyboardAssetDetailVI`, `storyboardUnitVI`. Chưa sửa file seed hay code nào.

Cách đọc:
- **Cũ:** là nguyên văn hiện tại.
- **Mới:** là nguyên văn đề xuất, viết trong khối `diff`. Dòng bắt đầu bằng `+` là dòng thêm mới hoặc đã sửa; dòng bắt đầu bằng dấu cách là giữ nguyên. Hai ký tự đầu dòng (`+ ` hay `  `) KHÔNG thuộc câu chữ của prompt.
- Chỗ nào cần code đổi theo (để đầu vào có dữ liệu mới) được ghi ở dòng «Code đi kèm».

---

## 1. Prompt `storyboard_assets` (lượt khung danh sách tài sản)

### 1.1 Tiêu chí lập tài sản (mục 1)

Cũ:
```text
Liệt kê các tài sản video thật sự cần: thứ nào xuất hiện ở từ hai unit trở lên, hoặc cần giữ nguyên diện mạo suốt video, thì thành tài sản. Không lập tài sản cho thứ chỉ thoáng qua. Mỗi tài sản:
```

Mới:
```diff
+ Liệt kê các tài sản video thật sự cần. Một thứ thành tài sản khi thoả một trong ba điều kiện: xuất hiện ở từ hai unit trở lên; cần giữ nguyên diện mạo suốt video; hoặc là chủ thể hay vật chính của ít nhất một unit, tức thông tin hình bắt buộc của unit đó cần thấy nó. Thứ chỉ thoáng qua, không unit nào cần thấy rõ nó, thì không lập tài sản. Mỗi tài sản:
```

### 1.2 Ba khoá mới `scale`, `anchor`, `facing` (mục 3, 4)

Chèn ngay sau gạch đầu dòng `views`, trước gạch đầu dòng `base_illustration_id`.

Cũ (hai dòng kề chỗ chèn, giữ nguyên):
```text
- views: các góc nhìn tài sản cần có để diễn các unit của nó, ít nhất một, không lặp, CHỈ lấy từ front (chính diện), three_quarter (nghiêng ba phần tư), side (ngang), back (phía sau), top (từ trên xuống). Góc đầu tiên là góc dùng nhiều nhất. Chỉ thêm góc khi có unit thật sự cần thấy tài sản từ góc đó: mỗi góc là thêm một bản vẽ. Phông nền chỉ ghi một góc.
- base_illustration_id: id của MỘT hình trong thư viện ...
```

Mới:
```diff
  - views: các góc nhìn tài sản cần có để diễn các unit của nó, ít nhất một, không lặp, CHỈ lấy từ front (chính diện), three_quarter (nghiêng ba phần tư), side (ngang), back (phía sau), top (từ trên xuống). Góc đầu tiên là góc dùng nhiều nhất. Chỉ thêm góc khi có unit thật sự cần thấy tài sản từ góc đó: mỗi góc là thêm một bản vẽ. Phông nền chỉ ghi một góc.
+ - scale: cỡ tương đối của tài sản so với một tài sản khác, {ref, ratio}.
+   - ref là name của MỘT tài sản khác, CHỈ lấy trong chính danh sách bạn trả về, chép đúng từng ký tự; thường là tài sản hero, hoặc tài sản nó thao tác cùng. Tài sản không lấy chính nó làm ref.
+   - ratio là chiều cao của tài sản này chia cho chiều cao của ref khi cả hai cùng đứng trong một khung: một số dương, nhỏ hơn 1 khi tài sản thấp hơn ref, lớn hơn 1 khi cao hơn.
+   - Tài sản có thao tác với một target thì ref là chính target đó, hoặc cùng ref với target.
+   - Phông nền, và tài sản không so được với thứ gì, ghi ref "" và ratio 0.
+ - anchor: điểm đặt của cả hình, CHỈ một trong: bottom_center (đứng hay nằm trên một mặt), center (lơ lửng, hoặc là hình đồ hoạ), top_center (treo từ trên xuống), left_center (gắn vào một mép hay vách ở bên trái hình), right_center (gắn vào một mép hay vách ở bên phải hình). Tài sản có cha vẫn ghi anchor theo cách chính nó được đặt; điểm gắn vào tài sản cha được viết ở lượt sau, trong các bộ phận cử động. Phông nền: center.
+ - facing: hướng mặt của tài sản ở góc đầu tiên trong views, CHỈ một trong: left (quay sang trái màn hình), right (quay sang phải màn hình), viewer (nhìn thẳng ra người xem), none (không có hướng, ví dụ hình tròn hay ký hiệu đối xứng). Phông nền: none.
  - base_illustration_id: id của MỘT hình trong thư viện ...
```

### 1.3 Luật «Không viết khoá ...» (mục 2, 5, 6)

Cũ:
```text
- Không viết khoá asset_id, status, group, kind, detail_level, portrayal, must_not_imply, palette_tokens, visual_rule_refs, states, articulation: máy tự cấp, tự tính, hoặc được viết ở lượt sau.
```

Mới:
```diff
+ - Không viết khoá asset_id, status, group, kind, detail_level, portrayal, appearance, must_not_imply, palette_tokens, visual_rule_refs, states, articulation, content, backdrop_layout: máy tự cấp, tự tính, hoặc được viết ở lượt sau.
```

### 1.4 Luật giữ ASCII

Cũ:
```text
- Viết bằng tiếng Việt; concept_id, name, type, parent, tier, closest_view, verb, target, part, góc nhìn, mã unit và id hình giữ nguyên dạng ASCII.
```

Mới:
```diff
+ - Viết bằng tiếng Việt; concept_id, name, type, parent, tier, closest_view, verb, target, part, ref, anchor, facing, góc nhìn, mã unit và id hình giữ nguyên dạng ASCII.
```

### 1.5 Mẫu JSON đầu ra (nguyên dòng mới)

Cũ:
```text
{"assets":[{"same_as":"","concept_id":"...","name":"...","type":"...","parent":"","tier":"support","closest_view":"medium","interactions":[{"verb":"press","target":"...","part":"..."}],"views":["front"],"base_illustration_id":"","units":["VP-001","VP-002"]}]}
```

Mới:
```text
{"assets":[{"same_as":"","concept_id":"...","name":"...","type":"...","parent":"","tier":"support","closest_view":"medium","interactions":[{"verb":"press","target":"...","part":"..."}],"views":["front"],"scale":{"ref":"...","ratio":0.5},"anchor":"bottom_center","facing":"right","base_illustration_id":"","units":["VP-001","VP-002"]}]}
```

Code đi kèm: dòng của mỗi tài sản trong `{{current_assets}}` (`assetFrameText`) thêm `cỡ: <ratio> × <tên ref>` (hoặc «không so»), `neo: <anchor>`, `hướng: <facing>`, để lần chạy lại giữ được giá trị cũ. Tiêu đề mục `## TÀI SẢN HIỆN CÓ (rỗng nếu lập lần đầu)` không đổi.

---

## 2. Prompt `storyboard_asset_detail` (lượt mô tả chi tiết một tài sản)

### 2.1 Tiêu dòng đầu vào tài sản

Cũ:
```text
## TÀI SẢN ĐANG VIẾT (mã, khái niệm, tên, nhóm, type, kind, tài sản cha, hạng, cỡ cảnh gần nhất, thao tác, góc cần có, hình gốc)
```

Mới:
```diff
+ ## TÀI SẢN ĐANG VIẾT (mã, khái niệm, tên, nhóm, type, kind, tài sản cha, hạng, cỡ cảnh gần nhất, thao tác, góc cần có, hình gốc, cỡ tương đối, điểm neo, hướng mặt)
```

Code đi kèm: `assetDetailVars` thêm ba phần cuối dòng `{{asset}}`: `cỡ: <ratio> × <tên ref>` (hoặc «không so»), `neo: <anchor>`, `hướng: <facing>`. `{{current}}` (`currentDetailText`) thêm `appearance`, `content`, `backdrop_layout` và `views` của từng trạng thái.

### 2.2 `portrayal` giữ nghĩa cũ, tách khỏi hình dáng; thêm `appearance` (mục 2)

Cũ:
```text
- portrayal: tài sản này gợi ra cảm giác gì trong video này (tính cách, vai trò, trạng thái), viết tự do, đủ cụ thể để người vẽ hiểu. Phải khớp cách vẽ đã chốt của mục khái niệm.
```

Mới:
```diff
+ - portrayal: tài sản này gợi ra cảm giác gì trong video này (tính cách, vai trò, trạng thái), viết tự do, đủ cụ thể để người vẽ hiểu. Phải khớp cách vẽ đã chốt của mục khái niệm. Không tả hình dáng ở đây: hình dáng viết ở appearance.
+ - appearance: tài sản trông ra sao để vẽ, viết tự do, gồm: hình khối tổng thể và tỉ lệ giữa các phần; các bộ phận chính và vị trí của chúng trên tài sản; chất liệu và bề mặt; các chi tiết giúp nhận ra nó. Tả tài sản ở trạng thái đầu tiên, nhìn từ góc đầu tiên trong góc cần có, khớp điểm neo và hướng mặt của nó; khác biệt của các trạng thái khác nằm ở states. Phải theo đúng cách vẽ đã chốt của mục khái niệm: không thêm chi tiết mà cách vẽ đó lược bỏ.
```

### 2.3 Thêm `views` vào từng trạng thái (mục 7)

Cũ:
```text
- states: các trạng thái nhìn thấy được của tài sản mà các unit ở trên cần, mỗi mục {state_id, description}; ít nhất một.
```
và (giữ nguyên, là dòng đứng trước chỗ chèn):
```text
  - description: một câu tả tài sản trông ra sao ở trạng thái đó, đủ để vẽ: bộ phận nào ở đâu, ra sao, khác gì trạng thái đầu. Không ghi mã unit, mã shot hay lời thoại; không tả tài sản khác hay hiệu ứng là tài sản riêng.
```

Mới:
```diff
+ - states: các trạng thái nhìn thấy được của tài sản mà các unit ở trên cần, mỗi mục {state_id, description, views}; ít nhất một.
    - Trạng thái là dáng tài sản đang có tại một lúc ... (giữ nguyên)
    - state_id: ... (giữ nguyên)
    - description: một câu tả tài sản trông ra sao ở trạng thái đó, đủ để vẽ: bộ phận nào ở đâu, ra sao, khác gì trạng thái đầu. Không ghi mã unit, mã shot hay lời thoại; không tả tài sản khác hay hiệu ứng là tài sản riêng.
+   - views: các góc mà trạng thái này cần được vẽ, CHỈ lấy trong góc cần có của tài sản, chép đúng từng ký tự, không lặp; [] nghĩa là chỉ cần ở góc đầu tiên. Chỉ thêm một góc khi có unit thật sự cần thấy tài sản ở trạng thái này từ góc đó: mỗi cặp góc và trạng thái là thêm một bản vẽ.
+   - Trạng thái đầu tiên luôn được vẽ ở mọi góc cần có, nên views của nó để [].
    - Trạng thái đầu tiên là dáng nghỉ, dùng nhiều nhất; ... (giữ nguyên các dòng còn lại)
```

### 2.4 `articulation` phải có mục cho slot và layer (mục 5, 6)

Cũ (danh sách «Phải có một mục cho:»):
```text
  - mỗi part trong thao tác của tài sản, cùng tên, chép đúng từng ký tự;
  - mỗi bộ phận, lớp hay điểm neo mà yêu cầu mặc định của loại ở trên nêu và có trên tài sản này;
  - mỗi bộ phận đổi chỗ, đổi dáng, hiện ra hay mất đi giữa các trạng thái;
  - điểm gắn vào tài sản cha, khi tài sản có tài sản cha.
```

Mới:
```diff
    - mỗi part trong thao tác của tài sản, cùng tên, chép đúng từng ký tự;
    - mỗi bộ phận, lớp hay điểm neo mà yêu cầu mặc định của loại ở trên nêu và có trên tài sản này;
    - mỗi bộ phận đổi chỗ, đổi dáng, hiện ra hay mất đi giữa các trạng thái;
+   - mỗi slot trong content và mỗi layer trong backdrop_layout, cùng tên, chép đúng từng ký tự;
    - điểm gắn vào tài sản cha, khi tài sản có tài sản cha.
```

### 2.5 Thêm `content` (mục 5, Q1) và `backdrop_layout` (mục 6)

Chèn sau khối `articulation` (sau dòng «Không thêm bộ phận mà loại không đòi ... Chỉ để [] khi không mục nào ở trên áp dụng.»), trước `## LUẬT`.

Mới (toàn bộ là câu thêm):
```diff
+ - content: CHỈ với tài sản thuộc nhóm infographic (Đồ hoạ thông tin) hoặc interface (Giao diện); tài sản nhóm khác ghi []. Là các chữ, số hay công thức nằm cố định trên chính hình, mỗi mục {slot, text}:
+   - slot: tên ô hay phần tử mang chữ đó: chữ thường tiếng Anh không dấu, nối bằng gạch dưới, không trùng nhau trong tài sản (ví dụ axis_x, bar_1, cell_3).
+   - text: đúng chữ, số hay công thức hiện ở ô đó.
+   - Chỉ ghi chữ là một phần của chính hình: số trên trục, nhãn cột, ô trong bảng, chữ trên màn hình giao diện. Chú thích và tiêu đề cho cả khung không ghi ở đây: chúng là chữ trên màn hình của shot.
+   - Dữ kiện CHỈ lấy từ dữ kiện của mục khái niệm đã chốt và lời thoại của các unit ở trên; không tự bịa số, nhãn hay đơn vị. Ô cần một số mà đầu vào không có thì không ghi ô đó.
+   - Nhãn đã có trong kế hoạch hình của unit ở trên thì không ghi vào content: shot sẽ đặt nhãn đó lên hình.
+   - Mỗi slot cũng là một mục trong articulation, cùng tên, để khâu dựng cho nó hiện ra riêng.
+ - backdrop_layout: CHỈ với tài sản có type backdrop; tài sản khác ghi null. Gồm:
+   - layers: các lớp của phông theo thứ tự từ xa đến gần, mỗi mục {layer, description}, ít nhất một. layer là tên lớp, CHỈ lấy trong sky (trời), far (xa), mid (giữa), near (gần), không trùng nhau; description là một câu tả lớp đó có gì. Mỗi layer cũng là một mục trong articulation, cùng tên, để khâu dựng làm chuyển động theo chiều sâu.
+   - horizon: vị trí đường chân trời hay mép mặt sàn trong khung, CHỈ một trong: high (cao), middle (giữa), low (thấp), none (không có, ví dụ phông trừu tượng hay nhìn từ trên xuống).
+   - free_zones: các vùng của khung mà phông để trống cho tài sản khác đứng vào, CHỈ lấy trong upper_left, upper_center, upper_right, center_left, center, center_right, lower_left, lower_center, lower_right, không lặp. Chọn theo chỗ các unit ở trên cần đặt nhân vật, vật hay hình đồ hoạ; vùng trống không có chi tiết làm rối mắt. Không vùng nào để trống thì [].
```

### 2.6 Luật «Không đổi ...»

Cũ:
```text
- Không đổi mã, khái niệm, tên, nhóm, type, tài sản cha, hạng, cỡ cảnh gần nhất, thao tác, góc cần có hay hình gốc của tài sản.
```

Mới:
```diff
+ - Không đổi mã, khái niệm, tên, nhóm, type, tài sản cha, hạng, cỡ cảnh gần nhất, thao tác, góc cần có, hình gốc, cỡ tương đối, điểm neo hay hướng mặt của tài sản.
```

### 2.7 Luật giữ ASCII

Cũ:
```text
- Viết bằng tiếng Việt; token màu, mã ref, state_id và tên bộ phận (part) giữ nguyên dạng ASCII như đầu vào.
```

Mới:
```diff
+ - Viết bằng tiếng Việt; token màu, mã ref, state_id, tên bộ phận (part), góc nhìn, slot, layer, horizon và vùng trống giữ nguyên dạng ASCII như đầu vào. text của content viết đúng như chữ hiện trên hình.
```

### 2.8 Mẫu JSON đầu ra (nguyên dòng mới)

Cũ:
```text
{"detail":{"portrayal":"...","must_not_imply":["..."],"palette_tokens":["..."],"visual_rule_refs":["..."],"states":[{"state_id":"...","description":"..."}],"articulation":[{"part":"...","pivot":"..."}]}}
```

Mới:
```text
{"detail":{"portrayal":"...","appearance":"...","must_not_imply":["..."],"palette_tokens":["..."],"visual_rule_refs":["..."],"states":[{"state_id":"...","description":"...","views":[]}],"articulation":[{"part":"...","pivot":"..."}],"content":[{"slot":"...","text":"..."}],"backdrop_layout":{"layers":[{"layer":"...","description":"..."}],"horizon":"middle","free_zones":["..."]}}}
```

Quy ước đã chọn: tài sản không phải backdrop ghi `"backdrop_layout":null` (không dùng object rỗng); tài sản ngoài hai nhóm ghi `"content":[]`. Bộ đọc reply nên nhận cả `null`, `{}` và thiếu khoá là «không có», để không vỡ khi model lệch nhẹ.

---

## 3. Prompt `storyboard_unit` (viết shot của một unit, mục 7 và mục 6)

### 3.1 Tiêu đề khối tài sản

Cũ:
```text
## TÀI SẢN ĐÃ DUYỆT (mã, tên, loại, hạng, cỡ cảnh gần nhất, góc có sẵn, mô tả, trạng thái có sẵn)
```

Mới:
```diff
+ ## TÀI SẢN ĐÃ DUYỆT (mã, tên, loại, hạng, cỡ cảnh gần nhất, góc có sẵn, mô tả, trạng thái có sẵn kèm các góc có trạng thái đó, vùng trống của phông nền)
```

Code đi kèm: `statesLineText` ghi mỗi trạng thái thành `state_id — mô tả (góc: front, side)`, với góc luôn viết rõ (trạng thái có `views` rỗng ghi góc đầu tiên của tài sản, cộng mọi góc nếu Q-A được duyệt cho trạng thái đầu tiên); `assetsLinesText` thêm `vùng trống: ...` cho tài sản backdrop. Không đưa chữ «[] nghĩa là góc chính» vào prompt shot, để model đọc thẳng danh sách góc.

### 3.2 Luật vị trí khi có phông nền có vùng trống (mục 6)

Chèn ngay sau gạch đầu dòng «Ba trường subject_position, main_object_position và camera_view dùng ba danh sách riêng ...».

Mới (câu thêm):
```diff
+ - Khung có một phông nền trong asset_refs mà phông đó có vùng trống thì đặt subject và main_object vào các vùng trống đó khi được. Đặt ở vị trí khác thì ghi vào notes: vật nào, đặt ở đâu, vì sao không vào vùng trống. Khung chia đôi màn hình không phải theo luật này.
```

### 3.3 Trạng thái phải có ở góc đã chọn (mục 7)

Cũ:
```text
  - state là trạng thái của tài sản trong khung này, CHỈ lấy state_id trong trạng thái có sẵn của chính tài sản đó, chép đúng từng ký tự; chọn trạng thái khớp điều action_summary tả. Tài sản chưa có trạng thái có sẵn nào thì state là "".
  - Mỗi tài sản chỉ có một trạng thái trong một khung: khung tả một thay đổi thì chọn trạng thái người xem cần thấy nhất để hiểu shot.
  - Khung cần tài sản ở một trạng thái chưa có thì chọn trạng thái có sẵn gần nhất, và ghi vào notes: tài sản nào, cần trạng thái gì, đang dùng trạng thái nào thay. Không tự đặt state_id mới.
```

Mới:
```diff
    - state là trạng thái của tài sản trong khung này, CHỈ lấy state_id trong trạng thái có sẵn của chính tài sản đó, chép đúng từng ký tự; chọn trạng thái khớp điều action_summary tả. Tài sản chưa có trạng thái có sẵn nào thì state là "".
+   - Trạng thái phải có ở góc mà khung chọn cho tài sản đó: subject_angle với subject, main_object_angle với main_object, góc đầu tiên của tài sản với các tài sản khác trong khung.
    - Mỗi tài sản chỉ có một trạng thái trong một khung: khung tả một thay đổi thì chọn trạng thái người xem cần thấy nhất để hiểu shot.
+   - Khung cần tài sản ở một trạng thái chưa có, hoặc trạng thái đó không có ở góc đã chọn, thì chọn trạng thái có sẵn gần nhất ở góc đó, và ghi vào notes: tài sản nào, cần trạng thái gì ở góc nào, đang dùng trạng thái nào thay. Không tự đặt state_id mới.
```

### 3.4 Mẫu JSON đầu ra

Không đổi.

---

## Quyết định của Creator (2026-12-12)

- Q-A: giữ câu «Trạng thái đầu tiên luôn được vẽ ở mọi góc cần có».
- Q-B: tài sản chưa có trạng thái nào có `views` (dữ liệu cũ) thì code coi mọi trạng thái có ở mọi góc.
- Q-C: `content` áp dụng theo nhóm infographic và interface (gồm cả control, icon, result_badge).
- Q-D: thêm câu «Nhãn đã có trong kế hoạch hình của unit ở trên thì không ghi vào content». Code đi kèm: `{{units}}` của lượt chi tiết đưa thêm các nhãn của kế hoạch hình của từng unit; tiêu đề mục đổi thành `## CÁC UNIT CÓ TÀI SẢN NÀY (mã, beat, thông tin hình bắt buộc, cách thể hiện, nhãn của kế hoạch hình, lời thoại)`.
- Q-E: tài sản khác subject và main_object trong khung dùng góc đầu tiên của chúng.
- Q-F: ô cần số mà đầu vào không có thì bỏ ô đó.
- Tên lớp phông (quyết định khi duyệt thiết kế T3): CHỈ sky, far, mid, near; đã sửa câu ở 2.5.
- Q-G: khung chia đôi màn hình được miễn luật vùng trống (đã thêm câu ở 3.2).

## Câu hỏi đã nêu (đã trả lời ở trên)

- **Q-A. Trạng thái đầu tiên có ở mọi góc không?** Yêu cầu nói `views` rỗng = chỉ cần ở góc chính. Nhưng bộ vẽ hiện dựng mọi góc trong `views` của tài sản (bảng turnaround), tức mỗi góc đã có một bản vẽ ở dáng nghỉ. Nháp đề xuất câu «Trạng thái đầu tiên luôn được vẽ ở mọi góc cần có, nên views của nó để []». Nếu không có câu này, một góc chỉ có trong `views` của tài sản mà không trạng thái nào khai sẽ không dùng được ở prompt shot. Creator chọn: giữ câu đề xuất, hay bắt AI khai rõ góc cho cả trạng thái đầu?
- **Q-B. Dự án cũ (trạng thái chưa có `views`).** Theo Q3, dữ liệu cũ vẫn chạy. Nhưng nếu prompt shot đọc «trạng thái cũ chỉ có ở góc chính», các shot cũ chọn góc phụ sẽ bị đẩy sang ghi notes nhiều. Đề xuất: khi CẢ tài sản chưa có trạng thái nào có `views` (dữ liệu cũ), code ghi các trạng thái đó là có ở mọi góc như hành vi hiện nay; tài sản đã chạy lại lượt chi tiết thì theo ma trận mới. Cần Creator chốt.
- **Q-C. Nhóm Giao diện gồm cả control, icon, result_badge.** Yêu cầu mục 5 liệt kê type: chart, flowchart, gauge, data_strip, formula, timeline, map, table, screen_ui (chỉ screen_ui của nhóm Giao diện). Bộ loại thật có thêm `control`, `icon`, `result_badge` trong nhóm `interface`. Nháp viết theo nhóm (như giao việc), nên ba type này cũng có `content`. Nếu chỉ muốn đúng chín type thì đổi câu thành «CHỈ với tài sản có type chart, flowchart, gauge, data_strip, formula, timeline, map, table hoặc screen_ui».
- **Q-D. Nhãn trong kế hoạch hình trùng với `content`.** Prompt shot đặt nhãn của kế hoạch hình lên vật (`on_screen_text`, style print/callout). Một nhãn cột của biểu đồ có thể vừa là nhãn kế hoạch (shot vẽ) vừa nằm trong `content` của tài sản (bộ vẽ vẽ), thành vẽ hai lần. Lượt chi tiết hiện không thấy nhãn kế hoạch của unit. Có nên đưa nhãn kế hoạch vào `{{units}}` và thêm câu «Nhãn đã có trong kế hoạch hình của unit thì không ghi vào content» không, hay để máy kiểm tra cảnh báo trùng?
- **Q-E. Góc của tài sản phụ trong khung.** Shot chỉ có góc cho subject và main_object. Nháp coi các tài sản khác trong `asset_refs` ở góc đầu tiên của chúng (đúng với cách dựng hiện nay nếu khâu dựng không chọn góc khác). Cần xác nhận ở bước thiết kế.
- **Q-F. «Ô cần một số mà đầu vào không có thì không ghi ô đó».** Câu này chặn bịa số nhưng có thể để biểu đồ thiếu số trên trục. Phương án khác: ghi ô đó với text "" để bộ vẽ vẽ ô trống. Nháp chọn bỏ ô; Creator có muốn ô trống không?
- **Q-G. `free_zones` không gồm split_left, split_right, full.** Theo yêu cầu, chỉ lấy lưới 3×3. Khung chia đôi (split) đặt subject vào split_left/right sẽ luôn «ngoài vùng trống» và phải ghi notes. Có muốn luật 3.2 miễn ghi notes cho khung chia đôi không?
