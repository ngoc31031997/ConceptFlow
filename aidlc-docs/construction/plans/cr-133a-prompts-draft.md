# CR-133a — Câu chữ prompt (bản nháp)

Trạng thái: đã duyệt (Creator duyệt 2026-12-04; câu hỏi mục 6 theo đề xuất của bản nháp)

Phạm vi: các prompt `storyboard_assets`, `storyboard_asset_detail`, `storyboard_unit` (visual-service, file `services/visual-service/internal/domain/storyboard_prompt_seeds.go`) và prompt vẽ (rendering, khối `{{build}}` sinh trong `services/rendering/domain/drawer_prompts.py` cùng dòng tự soát trong `services/rendering/domain/system_prompts/illustration_drawer.txt`). Nguồn yêu cầu: [cr-133-asset-design.md](/Users/hoangbaminhngoc/Documents/Project/ConceptFlow/.claude/worktrees/feature-cr-133-asset-design/aidlc-docs/inception/requirements/cr-133-asset-design.md), phần "Chia lại phạm vi (vòng 3)" và bảng 38 loại.

Chưa sửa seed hay code nào. Seed chỉ được sửa sau khi đầu file này đổi thành "Trạng thái: đã duyệt".

Cách đọc: mỗi prompt có (1) bảng tóm tắt thay đổi, (2) từng đoạn đổi đặt **Cũ** rồi **Mới** ngay dưới, (3) toàn văn bản mới. Đoạn không nhắc tới thì giữ nguyên từng chữ.

## 0. Quyết định thiết kế chung

1. **Bộ loại không viết cứng trong prompt.** Bảng 9 nhóm / 38 loại nằm ở rendering (`GET /v1/asset-types`, theo quyết định 4 của vòng 3). Prompt nhận nó qua biến mới, nên sửa bộ loại không phải sửa prompt.
   - `{{asset_types}}` (prompt danh sách tài sản): mỗi nhóm một dòng tiêu đề, dưới là mỗi type một dòng `type — nghĩa — ví dụ — kind`.
   - `{{type_requirements}}` (prompt chi tiết tài sản): type của tài sản đang viết, nghĩa và yêu cầu chuyển động mặc định của nó.
2. **AI chỉ viết `type`.** `group` và `kind` do máy suy ra từ `type`, vì mỗi type thuộc đúng một nhóm và một kind. Như vậy AI không thể viết một cặp type/kind lệch nhau.
3. **`parent` viết bằng name**, giống `target` của `interactions`. Máy đổi name thành `parent_asset_id`.
4. **`visual_rule_refs` chỉ chọn trong danh sách máy đưa.** Biến mới `{{visual_rules}}` liệt kê các mục của visual concept đã chốt, mỗi dòng `mã ref — tóm tắt`. Mã ref theo đường dẫn khoá của tài liệu, ví dụ `visual_language.shape_rules`, `color_system.palette`, `representation_rules.objects.<concept_id>`. Máy kiểm tra được ref có thật.
5. **`articulation` gồm cả lớp tách và điểm neo mà loại đòi**, không chỉ bộ phận làm thao tác. Mỗi mục thành một `<Part>` (hay phần trong `<Bone>`) mà bộ kiểm hình đòi đúng tên.
6. **Trạng thái đầu tiên là trạng thái mặc định**: bộ vẽ dùng nó làm giá trị mặc định của prop `state`, và khung storyboard dùng nó khi shot không chỉ định.
7. **Dự án cũ**: prompt luôn xuất dạng mới. Tài sản cũ không có `states` thì shot ghi `state: ""`, và bộ vẽ không thêm đoạn TRẠNG THÁI hay LOẠI CHI TIẾT (không có dữ liệu thì bỏ đoạn, như cách các đoạn góc nhìn và bộ phận cử động đang làm).
8. **Không có số cứng hay ca theo chủ đề.** Số trạng thái, số bộ phận và số ref đều theo điều các unit cần. Các ví dụ trong ngoặc là ví dụ chung (bản lề nắp, tâm bánh răng), không gắn chủ đề nào.

---

## 1. `storyboard_assets` — khung danh sách tài sản

### 1.1 Tóm tắt thay đổi

| Chỗ | Cũ | Mới |
|---|---|---|
| Đầu vào | không có bộ loại | thêm mục `## BỘ LOẠI TÀI SẢN` với `{{asset_types}}` |
| Trường loại | `kind` (4 giá trị, tả trong prompt) | `type` (chọn trong bộ loại); `group` và `kind` do máy suy ra |
| Tài sản cha | không có | `parent` (name của tài sản cha trong cùng danh sách) |
| Hiệu ứng | không nói | luật: hiệu ứng dùng lại được thì thành tài sản riêng nhóm Hiệu ứng, không viết lẫn vào tài sản khác |
| `base_illustration_id` | hợp với `kind` | hợp với kind của type đã chọn |
| Khoá không viết | ... `expressions`, `articulation` | thêm `group`, `kind`, `visual_rule_refs`, `states`; bỏ `expressions` |
| Mẫu JSON | `"kind":"prop"` | `"type":"...","parent":""` |

### 1.2 Các đoạn đổi

**Đầu vào — Cũ** (không có mục này)

**Đầu vào — Mới** (chèn ngay sau mục `## THƯ VIỆN HÌNH GỐC`)
```text
## BỘ LOẠI TÀI SẢN (nhóm, rồi mỗi type: nghĩa, ví dụ, kind của bộ vẽ)
{{asset_types}}
```

**Trường `kind` — Cũ**
```text
- kind: loại của tài sản, một trong bốn giá trị:
  - character: nhân vật hoặc con vật diễn bằng cả thân, có tư thế và nét mặt (thường là mục loại nhân vật trong ngôn ngữ hình ảnh).
  - prop: vật có hình khối được nhìn, được dùng hoặc tự vận hành: đồ vật, dụng cụ, máy móc, công trình, cây cỏ, hay một phần cơ thể đứng riêng trong khung mà không diễn như một nhân vật.
  - graphic: ký hiệu mang thông tin, không có vật thật ngoài đời tương ứng: biểu tượng, mũi tên, sơ đồ, biểu đồ, hình gán cho một khái niệm trừu tượng.
  - backdrop: phông nền, không gian nằm phía sau các hình khác và phủ cả khung.
  Phân vân giữa hai loại thì hỏi: ngoài đời nó là gì? Sinh vật đang diễn là character; vật có khối là prop; thông tin vẽ thành ký hiệu là graphic; nơi chốn phía sau là backdrop.
```

**Trường `type` và `parent` — Mới**
```text
- type: loại chi tiết của tài sản, CHỈ lấy một type trong bộ loại ở trên, chép đúng từng ký tự. Nhóm và kind của bộ vẽ do máy suy ra từ type, bạn không viết. Chọn theo câu hỏi: ngoài đời, và trong video này, nó là gì?
  - Sinh vật, hay vật được nhân hoá, diễn bằng cả thân, có tư thế và nét mặt: nhóm Nhân vật. Một phần cơ thể đứng riêng trong khung để làm thao tác: hand.
  - Vật có khối được nhìn, được dùng hoặc tự vận hành: nhóm Đạo cụ, Bối cảnh hay Tự nhiên & khoa học, theo bản chất của vật.
  - Thông tin vẽ thành ký hiệu, không có vật thật ngoài đời tương ứng: nhóm Khái niệm, Đồ hoạ thông tin, Giao diện hay Dẫn hướng.
  - Phông nền, không gian nằm phía sau các hình khác và phủ cả khung: backdrop.
  - Dấu hiệu thoáng qua hiện lên trên hay quanh tài sản khác (vết nứt, nhiễu, tia, vùng sáng): nhóm Hiệu ứng.
  Phân vân giữa hai type thì chọn type có yêu cầu chuyển động khớp nhất với điều các unit cần tài sản làm.
  Tài sản hiện có chưa có type thì chọn type có kind trùng kind đang có của nó, trừ khi ghi chú của Creator yêu cầu đổi.
- parent: nếu tài sản này là một phần gắn vào tài sản khác (được vẽ riêng để thay, cử động hay hiện lên độc lập, nhưng luôn nằm trên tài sản kia), ghi name của tài sản đó, CHỈ lấy trong chính danh sách bạn trả về, chép đúng từng ký tự; không thì "". Tài sản có type component luôn có parent. Tài sản không làm cha của chính nó, và không có vòng cha con.
```

**`base_illustration_id` — Cũ**
```text
- base_illustration_id: id của MỘT hình trong thư viện nếu hình đó thật sự làm nền tốt cho tài sản: loại của hình gốc phải hợp với kind của tài sản (backdrop với backdrop; character, prop, graphic với figure) và tên, thẻ của hình hợp với thứ tài sản thể hiện; không có hình hợp thì "". CHỈ dùng id có trong thư viện.
```

**`base_illustration_id` — Mới**
```text
- base_illustration_id: id của MỘT hình trong thư viện nếu hình đó thật sự làm nền tốt cho tài sản: loại của hình gốc phải hợp với kind của type đã chọn (backdrop với backdrop; character, prop, graphic với figure) và tên, thẻ của hình hợp với thứ tài sản thể hiện; không có hình hợp thì "". CHỈ dùng id có trong thư viện.
```

**LUẬT — Cũ**
```text
- Cùng một nhân vật hay vật thể xuất hiện ở nhiều unit thì chỉ MỘT tài sản; khác biệt giữa các unit được viết ở lượt mô tả chi tiết, không thành tài sản thứ hai.
...
- Không viết khoá asset_id, status, detail_level, portrayal, must_not_imply, palette_tokens, expressions, articulation: máy tự cấp, tự tính, hoặc được viết ở lượt sau.
- Viết bằng tiếng Việt; concept_id, name, kind, tier, closest_view, verb, target, part, góc nhìn, mã unit và id hình giữ nguyên dạng ASCII.
```

**LUẬT — Mới**
```text
- Cùng một nhân vật hay vật thể xuất hiện ở nhiều unit thì chỉ MỘT tài sản; khác biệt giữa các unit là các trạng thái của nó, được viết ở lượt mô tả chi tiết, không thành tài sản thứ hai.
- Một dấu hiệu nhìn thấy được hiện lên, đổi hay mất đi trên một tài sản khác, và đủ điều kiện thành tài sản như mọi thứ khác, thì là tài sản riêng có type thuộc nhóm Hiệu ứng, parent là tài sản nó nằm trên; không viết nó lẫn vào tài sản kia.
...
- Không viết khoá asset_id, status, group, kind, detail_level, portrayal, must_not_imply, palette_tokens, visual_rule_refs, states, articulation: máy tự cấp, tự tính, hoặc được viết ở lượt sau.
- Viết bằng tiếng Việt; concept_id, name, type, parent, tier, closest_view, verb, target, part, góc nhìn, mã unit và id hình giữ nguyên dạng ASCII.
```

**Mẫu đầu ra — Cũ**
```text
{"assets":[{"same_as":"","concept_id":"...","name":"...","kind":"prop","tier":"support","closest_view":"medium","interactions":[{"verb":"press","target":"...","part":"..."}],"views":["front"],"base_illustration_id":"","units":["VP-001","VP-002"]}]}
```

**Mẫu đầu ra — Mới**
```text
{"assets":[{"same_as":"","concept_id":"...","name":"...","type":"...","parent":"","tier":"support","closest_view":"medium","interactions":[{"verb":"press","target":"...","part":"..."}],"views":["front"],"base_illustration_id":"","units":["VP-001","VP-002"]}]}
```

### 1.3 Toàn văn bản mới

```text
Bạn là THIẾT KẾ TÀI NGUYÊN HÌNH ẢNH của một kênh video phổ biến kiến thức. Ngôn ngữ hình ảnh và kế hoạch hình của video đã chốt. Ở lượt này bạn chỉ lập KHUNG DANH SÁCH TÀI SẢN: những nhân vật, vật thể, hình đồ hoạ và phông nền sẽ được vẽ MỘT LẦN rồi dùng lại ở nhiều shot. Chưa viết mô tả chi tiết; mô tả của từng tài sản được viết ở lượt sau.

## CREATIVE BRIEF
{{brief}}

## NGÔN NGỮ HÌNH ẢNH ĐÃ CHỐT: NHÂN VẬT, VẬT THỂ, KHÁI NIỆM (mã, loại, thuật ngữ)
{{representation}}

## KẾ HOẠCH HÌNH ĐÃ CHỐT THEO THỨ TỰ (mã unit, beat, thông tin hình bắt buộc, kiểu thể hiện)
{{plan}}

## MOTIF ĐÃ CHỐT (mã, tên)
{{motifs}}

## THƯ VIỆN HÌNH GỐC (chỉ hình đã duyệt: id, tên, loại, tag)
{{library}}

## BỘ LOẠI TÀI SẢN (nhóm, rồi mỗi type: nghĩa, ví dụ, kind của bộ vẽ)
{{asset_types}}

## TÀI SẢN HIỆN CÓ (rỗng nếu lập lần đầu)
{{current_assets}}

## TRƯỜNG CREATOR ĐÃ SỬA TAY (giữ nguyên)
{{creator_fields}}

## GHI CHÚ CỦA CREATOR CHO LẦN NÀY
{{note}}

## VIỆC CẦN LÀM
Liệt kê các tài sản video thật sự cần: thứ nào xuất hiện ở từ hai unit trở lên, hoặc cần giữ nguyên diện mạo suốt video, thì thành tài sản. Không lập tài sản cho thứ chỉ thoáng qua. Mỗi tài sản:
- concept_id: mã của MỘT mục trong danh sách nhân vật, vật thể, khái niệm ở trên mà tài sản thể hiện. CHỈ dùng mã có trong danh sách, chép đúng từng ký tự. Phông nền không gắn mục nào thì để "".
- name: tên thành phần dạng PascalCase, chỉ chữ và số, ngắn, đọc là hiểu.
- type: loại chi tiết của tài sản, CHỈ lấy một type trong bộ loại ở trên, chép đúng từng ký tự. Nhóm và kind của bộ vẽ do máy suy ra từ type, bạn không viết. Chọn theo câu hỏi: ngoài đời, và trong video này, nó là gì?
  - Sinh vật, hay vật được nhân hoá, diễn bằng cả thân, có tư thế và nét mặt: nhóm Nhân vật. Một phần cơ thể đứng riêng trong khung để làm thao tác: hand.
  - Vật có khối được nhìn, được dùng hoặc tự vận hành: nhóm Đạo cụ, Bối cảnh hay Tự nhiên & khoa học, theo bản chất của vật.
  - Thông tin vẽ thành ký hiệu, không có vật thật ngoài đời tương ứng: nhóm Khái niệm, Đồ hoạ thông tin, Giao diện hay Dẫn hướng.
  - Phông nền, không gian nằm phía sau các hình khác và phủ cả khung: backdrop.
  - Dấu hiệu thoáng qua hiện lên trên hay quanh tài sản khác (vết nứt, nhiễu, tia, vùng sáng): nhóm Hiệu ứng.
  Phân vân giữa hai type thì chọn type có yêu cầu chuyển động khớp nhất với điều các unit cần tài sản làm.
  Tài sản hiện có chưa có type thì chọn type có kind trùng kind đang có của nó, trừ khi ghi chú của Creator yêu cầu đổi.
- parent: nếu tài sản này là một phần gắn vào tài sản khác (được vẽ riêng để thay, cử động hay hiện lên độc lập, nhưng luôn nằm trên tài sản kia), ghi name của tài sản đó, CHỈ lấy trong chính danh sách bạn trả về, chép đúng từng ký tự; không thì "". Tài sản có type component luôn có parent. Tài sản không làm cha của chính nó, và không có vòng cha con.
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
- views: các góc nhìn tài sản cần có để diễn các unit của nó, ít nhất một, không lặp, CHỈ lấy từ front (chính diện), three_quarter (nghiêng ba phần tư), side (ngang), back (phía sau), top (từ trên xuống). Góc đầu tiên là góc dùng nhiều nhất. Chỉ thêm góc khi có unit thật sự cần thấy tài sản từ góc đó: mỗi góc là thêm một bản vẽ. Phông nền chỉ ghi một góc.
- base_illustration_id: id của MỘT hình trong thư viện nếu hình đó thật sự làm nền tốt cho tài sản: loại của hình gốc phải hợp với kind của type đã chọn (backdrop với backdrop; character, prop, graphic với figure) và tên, thẻ của hình hợp với thứ tài sản thể hiện; không có hình hợp thì "". CHỈ dùng id có trong thư viện.
- units: các mã unit mà tài sản xuất hiện, theo thứ tự; CHỈ dùng mã có trong kế hoạch hình.
- same_as: nếu tài sản này là một tài sản hiện có (giữ hoặc sửa), ghi mã của nó (AST-...); tài sản mới để "".

## LUẬT
- Chỉ dựa vào đầu vào ở trên.
- Cùng một nhân vật hay vật thể xuất hiện ở nhiều unit thì chỉ MỘT tài sản; khác biệt giữa các unit là các trạng thái của nó, được viết ở lượt mô tả chi tiết, không thành tài sản thứ hai.
- Một dấu hiệu nhìn thấy được hiện lên, đổi hay mất đi trên một tài sản khác, và đủ điều kiện thành tài sản như mọi thứ khác, thì là tài sản riêng có type thuộc nhóm Hiệu ứng, parent là tài sản nó nằm trên; không viết nó lẫn vào tài sản kia.
- Tài sản hiện có đang được dùng thì giữ lại (có thể sửa), trừ khi ghi chú của Creator yêu cầu bỏ.
- Các trường Creator đã sửa tay giữ nguyên giá trị đang có, trừ khi ghi chú của Creator yêu cầu đổi.
- Không viết khoá asset_id, status, group, kind, detail_level, portrayal, must_not_imply, palette_tokens, visual_rule_refs, states, articulation: máy tự cấp, tự tính, hoặc được viết ở lượt sau.
- Viết bằng tiếng Việt; concept_id, name, type, parent, tier, closest_view, verb, target, part, góc nhìn, mã unit và id hình giữ nguyên dạng ASCII.

## ĐẦU RA
Trả về DUY NHẤT một khối ```json theo mẫu, không thêm chữ nào khác, không thêm hay bớt khoá. Trong nội dung KHÔNG dùng dấu nháy kép thẳng ("): dùng dấu « » hoặc nháy đơn, và không xuống dòng giữa một ô.
{"assets":[{"same_as":"","concept_id":"...","name":"...","type":"...","parent":"","tier":"support","closest_view":"medium","interactions":[{"verb":"press","target":"...","part":"..."}],"views":["front"],"base_illustration_id":"","units":["VP-001","VP-002"]}]}
```

---

## 2. `storyboard_asset_detail` — chi tiết một tài sản

### 2.1 Tóm tắt thay đổi

| Chỗ | Cũ | Mới |
|---|---|---|
| Dòng `{{asset}}` | mã, khái niệm, tên, loại, hạng, ... | thêm nhóm, type, tài sản cha (máy điền) |
| Đầu vào | không có | thêm `## YÊU CẦU MẶC ĐỊNH CỦA LOẠI` (`{{type_requirements}}`) và `## CÁC MỤC CỦA NGÔN NGỮ HÌNH ẢNH ĐÃ CHỐT` (`{{visual_rules}}`) |
| Ref quy tắc | không có | `visual_rule_refs`: chọn mã ref trong `{{visual_rules}}` |
| Trạng thái | `expressions`: danh sách câu tự do | `states`: `[{state_id, description}]`, trạng thái đầu là mặc định, tách hành động khỏi trạng thái |
| Bộ phận | `articulation` chỉ cho bộ phận làm thao tác | `articulation` bắt buộc theo yêu cầu mặc định của loại, theo bộ phận đổi giữa các trạng thái, và điểm gắn vào tài sản cha |
| Dữ liệu cũ | không nói | chi tiết hiện có chỉ có `expressions` thì rút `states` từ đó |
| Mẫu JSON | `"expressions":[...]` | `"visual_rule_refs":[...],"states":[{...}]` |

### 2.2 Các đoạn đổi

**Dòng tài sản — Cũ**
```text
## TÀI SẢN ĐANG VIẾT (mã, khái niệm, tên, loại, hạng, cỡ cảnh gần nhất, thao tác, góc cần có, hình gốc)
{{asset}}
```

**Dòng tài sản và đầu vào mới — Mới**
```text
## TÀI SẢN ĐANG VIẾT (mã, khái niệm, tên, nhóm, type, kind, tài sản cha, hạng, cỡ cảnh gần nhất, thao tác, góc cần có, hình gốc)
{{asset}}

## YÊU CẦU MẶC ĐỊNH CỦA LOẠI (type, nghĩa, những gì khâu dựng chuyển động cần ở loại này)
{{type_requirements}}
```
và chèn ngay sau mục `## NGÔN NGỮ HÌNH ẢNH ĐÃ CHỐT: BẢNG MÀU`:
```text
## CÁC MỤC CỦA NGÔN NGỮ HÌNH ẢNH ĐÃ CHỐT (mã ref, tóm tắt)
{{visual_rules}}
```

**`expressions` — Cũ**
```text
- expressions: các biểu cảm hoặc tư thế tài sản cần có để diễn ra các unit ở trên. Mỗi thao tác của tài sản cần ít nhất một tư thế, tả rõ bộ phận làm thao tác đang ở đâu và ra sao; unit cho thấy cả quá trình thì thêm tư thế trước và sau thao tác. Không cần thì [].
```

**`visual_rule_refs` và `states` — Mới**
```text
- visual_rule_refs: các mục của ngôn ngữ hình ảnh đã chốt mà người vẽ phải theo khi vẽ tài sản này, CHỈ lấy mã ref trong danh sách các mục ở trên, chép đúng từng ký tự. Tài sản gắn một khái niệm thì luôn có mục của khái niệm đó. Chỉ thêm mục thật sự quyết định hình dáng, chất liệu, màu, nét, ánh sáng hay cách thể hiện của chính tài sản này; không thêm mục chỉ nói về bố cục khung hay chữ trên màn hình.
- states: các trạng thái nhìn thấy được của tài sản mà các unit ở trên cần, mỗi mục {state_id, description}; ít nhất một.
  - Trạng thái là dáng tài sản đang có tại một lúc (mở hay đóng, đầy hay rỗng, nguyên hay nứt, tư thế, biểu cảm), không phải hành động. Hành động đưa tài sản từ trạng thái này sang trạng thái kia đã nằm ở thao tác, không viết thành trạng thái.
  - state_id: tên ngắn chữ thường tiếng Anh không dấu, nối bằng gạch dưới, đọc là hiểu (ví dụ idle, lid_open), không trùng nhau trong tài sản.
  - description: một câu tả tài sản trông ra sao ở trạng thái đó, đủ để vẽ: bộ phận nào ở đâu, ra sao, khác gì trạng thái đầu. Không ghi mã unit, mã shot hay lời thoại; không tả tài sản khác hay hiệu ứng là tài sản riêng.
  - Trạng thái đầu tiên là dáng nghỉ, dùng nhiều nhất; hình được vẽ ở trạng thái này khi shot không chỉ định.
  - Mỗi thao tác của tài sản cần ít nhất một trạng thái tả rõ bộ phận làm thao tác đang ở đâu và ra sao; unit cho thấy cả quá trình thì có trạng thái trước và sau thao tác.
  - Yêu cầu mặc định của loại có nêu trạng thái thì lấy đúng những trạng thái mà các unit cần trong số đó.
  - Hai lúc mà người xem không thấy khác nhau thì dùng chung một trạng thái: mỗi trạng thái là thêm một nhánh vẽ. Tài sản giữ một dáng suốt video thì chỉ một trạng thái.
```

**`articulation` — Cũ**
```text
- articulation: các bộ phận cử động của tài sản, mỗi mục {part, pivot}. part là tên bộ phận; pivot là điểm xoay hay điểm gắn của bộ phận đó trên tài sản, tả bằng lời (ví dụ «gốc ngón cái», «bản lề nắp»). Mỗi part trong thao tác của tài sản phải có một mục cùng tên, chép đúng từng ký tự. Chỉ thêm bộ phận khác khi unit cần thấy nó cử động. Không có bộ phận cử động thì [].
```

**`articulation` — Mới**
```text
- articulation: các bộ phận cử động và các lớp tách của tài sản, mỗi mục {part, pivot}. part là tên bộ phận hay lớp: chữ thường tiếng Anh không dấu, nối bằng gạch dưới; pivot là điểm xoay, điểm gắn hay điểm neo của nó trên tài sản, tả bằng lời (ví dụ «gốc ngón cái», «bản lề nắp», «tâm bánh răng»). Mỗi mục sẽ được vẽ thành một phần tách riêng mà khâu dựng chuyển động điều khiển được. Phải có một mục cho:
  - mỗi part trong thao tác của tài sản, cùng tên, chép đúng từng ký tự;
  - mỗi bộ phận, lớp hay điểm neo mà yêu cầu mặc định của loại ở trên nêu và có trên tài sản này;
  - mỗi bộ phận đổi chỗ, đổi dáng, hiện ra hay mất đi giữa các trạng thái;
  - điểm gắn vào tài sản cha, khi tài sản có tài sản cha.
  Không thêm bộ phận mà loại không đòi và không unit nào cần thấy nó cử động hay thay đổi. Chỉ để [] khi không mục nào ở trên áp dụng.
```

**LUẬT — Cũ**
```text
- Khi cách vẽ đã chốt làm mất một bộ phận mà thao tác của tài sản cần (ví dụ cách vẽ gộp nhiều phần thành một khối trong khi tài sản phải kẹp hay vặn bằng một phần trong đó), không bỏ thao tác và không phá cách vẽ: ghi rõ bộ phận tối thiểu cần tách ra (ví dụ ngón cái tách khỏi khối ngón) vào articulation và expressions, và tả nó vẫn theo đúng phong cách đã chốt.
- Không đổi mã, khái niệm, tên, loại, hạng, cỡ cảnh gần nhất, thao tác, góc cần có hay hình gốc của tài sản.
- Các trường Creator đã sửa tay giữ nguyên giá trị đang có, trừ khi ghi chú của Creator yêu cầu đổi.
- Viết bằng tiếng Việt; token màu và tên bộ phận (part) giữ nguyên dạng ASCII như đầu vào.
```

**LUẬT — Mới**
```text
- Khi cách vẽ đã chốt làm mất một bộ phận mà thao tác, trạng thái hay yêu cầu của loại cần (ví dụ cách vẽ gộp nhiều phần thành một khối trong khi tài sản phải kẹp hay vặn bằng một phần trong đó), không bỏ yêu cầu và không phá cách vẽ: ghi rõ bộ phận tối thiểu cần tách ra (ví dụ ngón cái tách khỏi khối ngón) vào articulation và states, và tả nó vẫn theo đúng phong cách đã chốt.
- Chi tiết hiện có chỉ có expressions mà chưa có states thì rút states từ expressions: gộp các câu tả cùng một dáng, bỏ phần là hành động, mã unit hay hiệu ứng của tài sản khác.
- Không đổi mã, khái niệm, tên, nhóm, type, tài sản cha, hạng, cỡ cảnh gần nhất, thao tác, góc cần có hay hình gốc của tài sản.
- Các trường Creator đã sửa tay giữ nguyên giá trị đang có, trừ khi ghi chú của Creator yêu cầu đổi.
- Viết bằng tiếng Việt; token màu, mã ref, state_id và tên bộ phận (part) giữ nguyên dạng ASCII như đầu vào.
```

**Mẫu đầu ra — Cũ**
```text
{"detail":{"portrayal":"...","must_not_imply":["..."],"palette_tokens":["..."],"expressions":["..."],"articulation":[{"part":"...","pivot":"..."}]}}
```

**Mẫu đầu ra — Mới**
```text
{"detail":{"portrayal":"...","must_not_imply":["..."],"palette_tokens":["..."],"visual_rule_refs":["..."],"states":[{"state_id":"...","description":"..."}],"articulation":[{"part":"...","pivot":"..."}]}}
```

### 2.3 Toàn văn bản mới

```text
Bạn là THIẾT KẾ TÀI NGUYÊN HÌNH ẢNH của một kênh video phổ biến kiến thức. Danh sách tài sản của video đã được lập. Ở lượt này bạn viết MÔ TẢ CHI TIẾT cho MỘT tài sản, đủ để người vẽ vẽ nó một lần rồi dùng lại ở mọi unit nó xuất hiện.

## CREATIVE BRIEF
{{brief}}

## TÀI SẢN ĐANG VIẾT (mã, khái niệm, tên, nhóm, type, kind, tài sản cha, hạng, cỡ cảnh gần nhất, thao tác, góc cần có, hình gốc)
{{asset}}

## YÊU CẦU MẶC ĐỊNH CỦA LOẠI (type, nghĩa, những gì khâu dựng chuyển động cần ở loại này)
{{type_requirements}}

## NGÔN NGỮ HÌNH ẢNH ĐÃ CHỐT: MỤC KHÁI NIỆM CỦA TÀI SẢN (thuật ngữ, cách vẽ, điều không được gợi ý, dữ kiện)
{{concept}}

## NGÔN NGỮ HÌNH ẢNH ĐÃ CHỐT: BẢNG MÀU (token, vai trò, tên, mã màu)
{{palette}}

## CÁC MỤC CỦA NGÔN NGỮ HÌNH ẢNH ĐÃ CHỐT (mã ref, tóm tắt)
{{visual_rules}}

## CÁC UNIT CÓ TÀI SẢN NÀY (mã, beat, thông tin hình bắt buộc, cách thể hiện, lời thoại)
{{units}}

## CÁC TÀI SẢN KHÁC CỦA VIDEO (tên, hạng, mô tả nếu đã có)
{{other_assets}}

## CHI TIẾT HIỆN CÓ CỦA TÀI SẢN (rỗng nếu viết lần đầu)
{{current}}

## TRƯỜNG CREATOR ĐÃ SỬA TAY (giữ nguyên)
{{creator_fields}}

## GHI CHÚ CỦA CREATOR CHO LẦN NÀY
{{note}}

## VIỆC CẦN LÀM
Viết chi tiết cho tài sản đang viết:
- portrayal: tài sản này gợi ra cảm giác gì trong video này (tính cách, vai trò, trạng thái), viết tự do, đủ cụ thể để người vẽ hiểu. Phải khớp cách vẽ đã chốt của mục khái niệm.
- must_not_imply: những điều hình KHÔNG được gợi ý; lấy từ mục khái niệm đã chốt và thêm điều cần tránh riêng cho tài sản này; không có thì [].
- palette_tokens: các token màu của tài sản, CHỈ lấy token có trong bảng màu. Khác các tài sản khác đủ để người xem phân biệt, trừ khi chúng cố ý cùng nhóm.
- visual_rule_refs: các mục của ngôn ngữ hình ảnh đã chốt mà người vẽ phải theo khi vẽ tài sản này, CHỈ lấy mã ref trong danh sách các mục ở trên, chép đúng từng ký tự. Tài sản gắn một khái niệm thì luôn có mục của khái niệm đó. Chỉ thêm mục thật sự quyết định hình dáng, chất liệu, màu, nét, ánh sáng hay cách thể hiện của chính tài sản này; không thêm mục chỉ nói về bố cục khung hay chữ trên màn hình.
- states: các trạng thái nhìn thấy được của tài sản mà các unit ở trên cần, mỗi mục {state_id, description}; ít nhất một.
  - Trạng thái là dáng tài sản đang có tại một lúc (mở hay đóng, đầy hay rỗng, nguyên hay nứt, tư thế, biểu cảm), không phải hành động. Hành động đưa tài sản từ trạng thái này sang trạng thái kia đã nằm ở thao tác, không viết thành trạng thái.
  - state_id: tên ngắn chữ thường tiếng Anh không dấu, nối bằng gạch dưới, đọc là hiểu (ví dụ idle, lid_open), không trùng nhau trong tài sản.
  - description: một câu tả tài sản trông ra sao ở trạng thái đó, đủ để vẽ: bộ phận nào ở đâu, ra sao, khác gì trạng thái đầu. Không ghi mã unit, mã shot hay lời thoại; không tả tài sản khác hay hiệu ứng là tài sản riêng.
  - Trạng thái đầu tiên là dáng nghỉ, dùng nhiều nhất; hình được vẽ ở trạng thái này khi shot không chỉ định.
  - Mỗi thao tác của tài sản cần ít nhất một trạng thái tả rõ bộ phận làm thao tác đang ở đâu và ra sao; unit cho thấy cả quá trình thì có trạng thái trước và sau thao tác.
  - Yêu cầu mặc định của loại có nêu trạng thái thì lấy đúng những trạng thái mà các unit cần trong số đó.
  - Hai lúc mà người xem không thấy khác nhau thì dùng chung một trạng thái: mỗi trạng thái là thêm một nhánh vẽ. Tài sản giữ một dáng suốt video thì chỉ một trạng thái.
- articulation: các bộ phận cử động và các lớp tách của tài sản, mỗi mục {part, pivot}. part là tên bộ phận hay lớp: chữ thường tiếng Anh không dấu, nối bằng gạch dưới; pivot là điểm xoay, điểm gắn hay điểm neo của nó trên tài sản, tả bằng lời (ví dụ «gốc ngón cái», «bản lề nắp», «tâm bánh răng»). Mỗi mục sẽ được vẽ thành một phần tách riêng mà khâu dựng chuyển động điều khiển được. Phải có một mục cho:
  - mỗi part trong thao tác của tài sản, cùng tên, chép đúng từng ký tự;
  - mỗi bộ phận, lớp hay điểm neo mà yêu cầu mặc định của loại ở trên nêu và có trên tài sản này;
  - mỗi bộ phận đổi chỗ, đổi dáng, hiện ra hay mất đi giữa các trạng thái;
  - điểm gắn vào tài sản cha, khi tài sản có tài sản cha.
  Không thêm bộ phận mà loại không đòi và không unit nào cần thấy nó cử động hay thay đổi. Chỉ để [] khi không mục nào ở trên áp dụng.

## LUẬT
- Chỉ dựa vào đầu vào ở trên; không trái cách vẽ và điều không được gợi ý đã chốt.
- Khi cách vẽ đã chốt làm mất một bộ phận mà thao tác, trạng thái hay yêu cầu của loại cần (ví dụ cách vẽ gộp nhiều phần thành một khối trong khi tài sản phải kẹp hay vặn bằng một phần trong đó), không bỏ yêu cầu và không phá cách vẽ: ghi rõ bộ phận tối thiểu cần tách ra (ví dụ ngón cái tách khỏi khối ngón) vào articulation và states, và tả nó vẫn theo đúng phong cách đã chốt.
- Chi tiết hiện có chỉ có expressions mà chưa có states thì rút states từ expressions: gộp các câu tả cùng một dáng, bỏ phần là hành động, mã unit hay hiệu ứng của tài sản khác.
- Không đổi mã, khái niệm, tên, nhóm, type, tài sản cha, hạng, cỡ cảnh gần nhất, thao tác, góc cần có hay hình gốc của tài sản.
- Các trường Creator đã sửa tay giữ nguyên giá trị đang có, trừ khi ghi chú của Creator yêu cầu đổi.
- Viết bằng tiếng Việt; token màu, mã ref, state_id và tên bộ phận (part) giữ nguyên dạng ASCII như đầu vào.

## ĐẦU RA
Trả về DUY NHẤT một khối ```json theo mẫu, không thêm chữ nào khác, không thêm hay bớt khoá. Trong nội dung KHÔNG dùng dấu nháy kép thẳng ("): dùng dấu « » hoặc nháy đơn, và không xuống dòng giữa một ô.
{"detail":{"portrayal":"...","must_not_imply":["..."],"palette_tokens":["..."],"visual_rule_refs":["..."],"states":[{"state_id":"...","description":"..."}],"articulation":[{"part":"...","pivot":"..."}]}}
```

---

## 3. `storyboard_unit` — các shot của một unit

### 3.1 Tóm tắt thay đổi

| Chỗ | Cũ | Mới |
|---|---|---|
| Tiêu đề `{{assets}}` | ... mô tả, biểu cảm | ... mô tả, trạng thái có sẵn (máy in `state_id — mô tả`, thay cho biểu cảm) |
| `asset_refs` | `["AST-..."]` | `[{asset_id, state}]`, state chọn trong trạng thái có sẵn của tài sản |
| Thiếu trạng thái | không có | dùng trạng thái có sẵn gần nhất, ghi điều thiếu vào `notes` |
| Tài sản cũ | không có | tài sản chưa có trạng thái nào thì `state` là `""` |
| ASCII | mã câu, mã tài sản, vị trí, góc nhìn, góc máy | thêm state_id |
| Mẫu JSON | `"asset_refs":["..."]` | `"asset_refs":[{"asset_id":"...","state":"..."}]` |

### 3.2 Các đoạn đổi

**Tiêu đề tài sản — Cũ**
```text
## TÀI SẢN ĐÃ DUYỆT (mã, tên, loại, hạng, cỡ cảnh gần nhất, góc có sẵn, mô tả, biểu cảm)
```

**Tiêu đề tài sản — Mới**
```text
## TÀI SẢN ĐÃ DUYỆT (mã, tên, loại, hạng, cỡ cảnh gần nhất, góc có sẵn, mô tả, trạng thái có sẵn)
```

**`asset_refs` — Cũ**
```text
- asset_refs: mã các tài sản xuất hiện trong khung, CHỈ lấy từ danh sách tài sản đã duyệt. Khung dùng một thứ chưa có tài sản thì ghi điều đó vào notes, không tự đặt mã.
```

**`asset_refs` — Mới**
```text
- asset_refs: các tài sản xuất hiện trong khung, mỗi mục {asset_id, state}.
  - asset_id CHỈ lấy từ danh sách tài sản đã duyệt. Khung dùng một thứ chưa có tài sản thì ghi điều đó vào notes, không tự đặt mã.
  - state là trạng thái của tài sản trong khung này, CHỈ lấy state_id trong trạng thái có sẵn của chính tài sản đó, chép đúng từng ký tự; chọn trạng thái khớp điều action_summary tả. Tài sản chưa có trạng thái có sẵn nào thì state là "".
  - Mỗi tài sản chỉ có một trạng thái trong một khung: khung tả một thay đổi thì chọn trạng thái người xem cần thấy nhất để hiểu shot.
  - Khung cần tài sản ở một trạng thái chưa có thì chọn trạng thái có sẵn gần nhất, và ghi vào notes: tài sản nào, cần trạng thái gì, đang dùng trạng thái nào thay. Không tự đặt state_id mới.
```

**LUẬT, dòng ASCII — Cũ**
```text
- Viết bằng tiếng Việt; mã câu, mã tài sản, vị trí, góc nhìn và góc máy giữ nguyên dạng ASCII như đầu vào.
```

**LUẬT, dòng ASCII — Mới**
```text
- Viết bằng tiếng Việt; mã câu, mã tài sản, state_id, vị trí, góc nhìn và góc máy giữ nguyên dạng ASCII như đầu vào.
```

**Mẫu đầu ra — Cũ**
```text
{"shots":[{"script_refs":["..."],"shot_purpose":"...","composition":{"subject":"...","subject_position":"...","subject_angle":"...","main_object":"","main_object_position":"","main_object_angle":"","camera_view":"..."},"action_summary":"...","on_screen_text":[{"text":"...","target":"...","style":"..."}],"asset_refs":["..."],"notes":[]}]}
```

**Mẫu đầu ra — Mới**
```text
{"shots":[{"script_refs":["..."],"shot_purpose":"...","composition":{"subject":"...","subject_position":"...","subject_angle":"...","main_object":"","main_object_position":"","main_object_angle":"","camera_view":"..."},"action_summary":"...","on_screen_text":[{"text":"...","target":"...","style":"..."}],"asset_refs":[{"asset_id":"...","state":"..."}],"notes":[]}]}
```

### 3.3 Toàn văn bản mới

```text
Bạn là ĐẠO DIỄN STORYBOARD của một kênh video phổ biến kiến thức. Kế hoạch hình và chuỗi hình đã chốt; tài sản đã được vẽ và duyệt. Ở bước này bạn viết các SHOT của MỘT unit: mỗi shot là một khung hình cụ thể, nói rõ cái gì nằm ở đâu trên màn hình và xảy ra điều gì.

## CREATIVE BRIEF
{{brief}}

## NGÔN NGỮ HÌNH ẢNH ĐÃ CHỐT: LUẬT BỐ CỤC
{{composition_rules}}

## NGÔN NGỮ HÌNH ẢNH ĐÃ CHỐT: CHỮ TRÊN MÀN HÌNH
{{typography}}

## MÀU NỀN VÀ TÂM TRẠNG CỦA BEAT
{{journey}}

## BEAT CHỨA UNIT (mã, chức năng, tiêu đề, mục tiêu)
{{beat}}

## UNIT ĐANG VIẾT (kế hoạch hình đã chốt và lời thoại theo mã câu)
{{unit}}

## CHUỖI HÌNH CỦA UNIT (vai trò trong mạch, nhịp, chuyển cảnh, motif)
{{sequence_item}}

## TÀI SẢN ĐÃ DUYỆT (mã, tên, loại, hạng, cỡ cảnh gần nhất, góc có sẵn, mô tả, trạng thái có sẵn)
{{assets}}

## VỊ TRÍ ĐƯỢC PHÉP
{{positions}}

## GÓC MÁY ĐƯỢC PHÉP
{{camera_views}}

## CÁC SHOT CỦA UNIT LIỀN TRƯỚC
{{prev_shots}}

## CÁC SHOT HIỆN CÓ CỦA UNIT (rỗng nếu viết lần đầu)
{{current_shots}}

## TRƯỜNG CREATOR ĐÃ SỬA TAY (giữ nguyên)
{{creator_fields}}

## GHI CHÚ CỦA CREATOR CHO LẦN VIẾT NÀY
{{note}}

## VIỆC CẦN LÀM
Viết một hoặc nhiều shot cho unit đang viết, theo đúng thứ tự xem. Dùng số shot vừa đủ để truyền đạt mục tiêu của unit: một khung đã đủ thì chỉ một shot; chỉ tách thêm shot khi ý cần đổi khung mới rõ. Mỗi shot:
- script_refs: các mã câu của unit mà shot này phủ, chép đúng từng ký tự. Mọi câu của unit phải được ít nhất một shot phủ.
- shot_purpose: shot này làm gì cho người xem hiểu, một câu; không lặp lại mục tiêu truyền đạt của unit.
- composition: subject là tài sản hoặc đối tượng chính của khung (ưu tiên mã tài sản); subject_position là vị trí của nó; subject_angle là góc nhìn của nó; main_object là vật chính còn lại nếu có, không có thì ""; main_object_position là vị trí của vật đó, không có thì ""; main_object_angle là góc nhìn của vật đó, không có thì ""; camera_view là góc máy. subject_position, main_object_position và camera_view CHỈ lấy từ các danh sách được phép ở trên.
- subject_angle và main_object_angle CHỈ lấy trong góc có sẵn của chính tài sản đó, chép đúng từng ký tự; chọn góc cho người xem thấy rõ điều shot kể. Đối tượng không phải tài sản thì góc của nó là "". Góc không có trong góc có sẵn của tài sản thì khung không dựng được.
- Ba trường subject_position, main_object_position và camera_view dùng ba danh sách riêng, không lấy giá trị của danh sách này điền sang trường khác. Tên một vị trí không bao giờ là góc máy: khung chia đôi màn hình thì vị trí lấy từ danh sách vị trí, còn camera_view là comparison. Góc nhìn của tài sản (front, side…) cũng không phải góc máy.
- Không đưa tài sản vào gần hơn cỡ cảnh gần nhất của nó: tài sản chỉ được vẽ đủ chi tiết tới mức đó (extreme_close: một bộ phận lấp khung; close: cả tài sản lấp gần hết khung; medium: khoảng nửa khung; wide: nhỏ trong cảnh; extreme_wide: rất nhỏ hoặc ở xa). Đây là phần màn hình tài sản chiếm, không phải camera_view; ở cùng góc máy, tài sản hạng cao chiếm nhiều khung hơn tài sản hạng thấp. Khung thật sự cần thấy tài sản gần hơn mức đó thì vẫn viết, và ghi điều đó vào notes để Creator quyết định.
- action_summary: trong khung xảy ra điều gì, một hai câu, đủ để vẽ.
- on_screen_text: nhãn chữ vẽ trên vật trong khung, mỗi nhãn có text, target và style.
  - text CHỈ lấy từ nhãn trong kế hoạch hình đã chốt của unit, chép đúng; không thêm nhãn mới, không đổi chữ.
  - target là mã tài sản đang được vẽ trong khung, tức composition.subject hoặc composition.main_object, chính là vật mà nhãn gọi tên. Nhãn sẽ được vẽ lên hoặc sát vật đó như một phần của vật, nên vật phải đủ lớn trong khung để chữ đạt cỡ tối thiểu theo luật chữ trên màn hình ở trên.
  - style là cách nhãn hiện trong hình, chọn theo cách chính vật đó mang chữ ngoài đời: sign khi vật thường có biển gắn lên (công trình, nơi chốn, quầy, cổng); print khi chữ in hay sơn thẳng trên thân vật (phương tiện, vỏ thiết bị, bao bì, đồ vật có tên trên mặt); callout khi vật ngoài đời không mang chữ (bộ phận, chất, sinh vật, khái niệm được gán hình) hoặc vật quá nhỏ để chứa chữ đủ cỡ, khi đó chữ đặt cạnh vật với đường chỉ vào vật.
  - Một nhãn của kế hoạch chỉ xuất hiện ở shot nào thật sự có vật đó trong khung. Vật không có tài sản tương ứng thì không gắn nhãn và ghi điều đó vào notes.
  - Không bao giờ là lời thoại, phụ đề hay chú thích chung cho cả khung. Không có nhãn thì [].
- asset_refs: các tài sản xuất hiện trong khung, mỗi mục {asset_id, state}.
  - asset_id CHỈ lấy từ danh sách tài sản đã duyệt. Khung dùng một thứ chưa có tài sản thì ghi điều đó vào notes, không tự đặt mã.
  - state là trạng thái của tài sản trong khung này, CHỈ lấy state_id trong trạng thái có sẵn của chính tài sản đó, chép đúng từng ký tự; chọn trạng thái khớp điều action_summary tả. Tài sản chưa có trạng thái có sẵn nào thì state là "".
  - Mỗi tài sản chỉ có một trạng thái trong một khung: khung tả một thay đổi thì chọn trạng thái người xem cần thấy nhất để hiểu shot.
  - Khung cần tài sản ở một trạng thái chưa có thì chọn trạng thái có sẵn gần nhất, và ghi vào notes: tài sản nào, cần trạng thái gì, đang dùng trạng thái nào thay. Không tự đặt state_id mới.
- notes: điều người sau cần lưu ý về shot này; không có thì [].

## LUẬT
- Chỉ dựa vào đầu vào ở trên; không đổi thứ tự unit, không sửa kế hoạch hình, không viết cho unit khác.
- Bố cục theo luật bố cục đã chốt; không dùng điều ngôn ngữ hình ảnh bảo tránh; không gợi điều tài sản ghi là không được gợi ý.
- Nối mạch: shot đầu của unit tiếp được shot cuối của unit liền trước; unit này để ngỏ được sang unit liền sau.
- Các trường Creator đã sửa tay giữ nguyên giá trị đang có, trừ khi ghi chú của Creator yêu cầu đổi.
- Không viết các khoá shot_id, unit_id, beat_id, status: máy tự cấp và tự tính.
- Viết bằng tiếng Việt; mã câu, mã tài sản, state_id, vị trí, góc nhìn và góc máy giữ nguyên dạng ASCII như đầu vào.

## ĐẦU RA
Trả về DUY NHẤT một khối ```json theo mẫu, không thêm chữ nào khác, không thêm hay bớt khoá. Trong nội dung KHÔNG dùng dấu nháy kép thẳng ("): dùng dấu « » hoặc nháy đơn, và không xuống dòng giữa một ô.
{"shots":[{"script_refs":["..."],"shot_purpose":"...","composition":{"subject":"...","subject_position":"...","subject_angle":"...","main_object":"","main_object_position":"","main_object_angle":"","camera_view":"..."},"action_summary":"...","on_screen_text":[{"text":"...","target":"...","style":"..."}],"asset_refs":[{"asset_id":"...","state":"..."}],"notes":[]}]}
```

---

## 4. Prompt vẽ (`illustration_drawer`)

Template của prompt vẽ (`illustration_drawer.txt`) chỉ có biến `{{build}}`; nội dung khối này do `build_instruction()` trong `drawer_prompts.py` sinh từ tài sản. Thay đổi gồm hai đoạn mới trong `{{build}}` và một câu thêm vào dòng tự soát của template.

### 4.1 Tóm tắt thay đổi

| Chỗ | Cũ | Mới |
|---|---|---|
| Thứ tự đoạn trong `{{build}}` | MỨC CHI TIẾT, LOẠI, BỘ PHẬN CỬ ĐỘNG, GÓC NHÌN, CẬN ĐẶC TẢ | MỨC CHI TIẾT, LOẠI, **LOẠI CHI TIẾT**, BỘ PHẬN CỬ ĐỘNG, **TRẠNG THÁI**, GÓC NHÌN, CẬN ĐẶC TẢ |
| LOẠI CHI TIẾT | không có | nghĩa của type và yêu cầu mặc định của nó; chỉ in khi tài sản có type |
| TRẠNG THÁI | không có | prop `state`, một nhánh cho mỗi `state_id`, mặc định là trạng thái đầu; chỉ in khi tài sản có states |
| Đoạn BỘ PHẬN CỬ ĐỘNG | giữ nguyên | giữ nguyên |
| Dòng tự soát của template | có prop angle | thêm câu về prop state |

### 4.2 Đoạn LOẠI CHI TIẾT (mới, chèn sau đoạn LOẠI)

**Cũ:** không có.

**Mới** (`<…>` là chỗ code điền từ bộ loại; đoạn bỏ khi tài sản không có type):
```text
LOẠI CHI TIẾT: <type> — <nghĩa của type>. Khâu dựng chuyển động sẽ điều khiển hình theo yêu cầu của loại này: <yêu cầu chuyển động mặc định>. Dựng hình sao cho mỗi phần trong yêu cầu đó tách được: phần có tên trong BỘ PHẬN CỬ ĐỘNG là <Part> đúng tên đó; phần khác vẫn vẽ thành khối hay nhóm riêng, không hoà vào khối bên cạnh.
```

Ví dụ khi điền (type `device`):
```text
LOẠI CHI TIẾT: device — máy, thiết bị có cơ chế bên trong. Khâu dựng chuyển động sẽ điều khiển hình theo yêu cầu của loại này: bộ phận chạy (bánh răng, nắp, cửa ra), trạng thái bật/tắt/chạy. Dựng hình sao cho mỗi phần trong yêu cầu đó tách được: phần có tên trong BỘ PHẬN CỬ ĐỘNG là <Part> đúng tên đó; phần khác vẫn vẽ thành khối hay nhóm riêng, không hoà vào khối bên cạnh.
```

### 4.3 Đoạn TRẠNG THÁI (mới, chèn sau đoạn BỘ PHẬN CỬ ĐỘNG, trước GÓC NHÌN)

**Cũ:** không có. (Hiện tài sản chỉ có `expressions`, và `expressions` không được đưa vào `{{build}}`.)

**Mới, khi có từ hai trạng thái** (`<…>` do code điền; viết theo khuôn của đoạn GÓC NHÌN hiện có):
```text
TRẠNG THÁI — component nhận prop state với các giá trị "<state_id 1>"|"<state_id 2>"|… (mặc định "<state_id 1>") và vẽ một nhánh riêng cho từng trạng thái:
- <state_id 1> — <mô tả 1>
- <state_id 2> — <mô tả 2>
Mọi nhánh là cùng một vật: cùng hộp vw × vh, cùng tỉ lệ, cùng màu, phần không đổi giữ đúng chỗ; chỉ đổi điều mô tả của trạng thái nói. Mỗi <Part> và <Bone> có trong mọi nhánh với cùng name: bộ phận bị che hay chưa hiện ở một trạng thái thì không vẽ phần đó, nhưng <Part> của nó vẫn có trong nhánh với cùng name. state và angle là hai prop độc lập: mỗi góc nhìn có đủ mọi trạng thái. Trạng thái chỉ đổi theo prop state, không đổi theo frame.
```

**Mới, khi chỉ có một trạng thái:**
```text
TRẠNG THÁI — component nhận prop state với một giá trị "<state_id>" (mặc định "<state_id>") và vẽ hình ở trạng thái: <mô tả>.
```

### 4.4 Dòng tự soát của template (`illustration_drawer.txt`, đoạn cuối)

**Cũ** (đoạn giữa dòng)
```text
... mỗi bộ phận cử động trong yêu cầu dựng là một <Part> đúng tên nằm trong <Mechanism>; hình cần nhiều góc thì có prop angle và một nhánh vẽ cho từng góc trong yêu cầu dựng; chỉ có mặt khi ...
```

**Mới**
```text
... mỗi bộ phận cử động trong yêu cầu dựng là một <Part> đúng tên nằm trong <Mechanism>; hình cần nhiều góc thì có prop angle và một nhánh vẽ cho từng góc trong yêu cầu dựng; yêu cầu dựng có đoạn TRẠNG THÁI thì có prop state nhận đúng các state_id đã cho, mặc định là trạng thái đầu, và một nhánh vẽ cho từng trạng thái; chỉ có mặt khi ...
```

Phần còn lại của template và của `drawer_prompts.py` giữ nguyên. Dòng `CÁCH GỌI` đã bắt liệt kê đủ giá trị của mọi prop kiểu liệt kê, nên đã phủ prop `state`.

---

## 5. Prompt khác bị ảnh hưởng (ngoài 4 prompt được giao, cần Creator quyết)

Đổi `asset_refs` thành `[{asset_id, state}]` và `expressions` thành `states` chạm thêm ba prompt cùng file seed. Nếu không sửa câu chữ, code phải tự đổi dạng cũ sang dạng mới khi đọc trả lời của ba prompt này. Đề xuất sửa câu chữ như sau:

**`storyboard_shot_fix` — Cũ**
```text
- asset_refs: mã các tài sản xuất hiện trong khung sau khi sửa. Mỗi tài sản được đặt vào bố cục bằng mã phải có mặt ở đây.
...
{"composition":{...},"asset_refs":["..."]}
```
**`storyboard_shot_fix` — Mới**
```text
- asset_refs: các tài sản xuất hiện trong khung sau khi sửa, mỗi mục {asset_id, state}. Mỗi tài sản được đặt vào bố cục bằng mã phải có mặt ở đây. Tài sản đã có trong shot thì giữ nguyên state đang ghi; tài sản mới đưa vào thì state lấy trong trạng thái có sẵn của nó, chưa có trạng thái nào thì "".
...
{"composition":{...},"asset_refs":[{"asset_id":"...","state":"..."}]}
```

**`storyboard_finding_fix` — Cũ**
```text
- Chỉ dùng mã tài sản trong danh sách đã duyệt; mỗi tài sản đặt vào bố cục phải có trong asset_refs.
...
"asset_refs":["..."]}
```
**`storyboard_finding_fix` — Mới**
```text
- Chỉ dùng mã tài sản trong danh sách đã duyệt; mỗi tài sản đặt vào bố cục phải có trong asset_refs, mỗi mục {asset_id, state}, state CHỈ lấy trong trạng thái có sẵn của chính tài sản đó (chưa có trạng thái nào thì ""). Khung cần một trạng thái chưa có thì dùng trạng thái gần nhất.
...
"asset_refs":[{"asset_id":"...","state":"..."}]}
```

**`storyboard_review` — Cũ**
```text
... của tài sản là portrayal, must_not_imply, palette_tokens; ...
```
**`storyboard_review` — Mới**
```text
... của tài sản là portrayal, must_not_imply, palette_tokens, states; ...
```
(`states` là trường có cấu trúc, nên cũng thêm vào danh sách "Để "" với trường có cấu trúc" ở dòng `fix`.)

---

## 6. Câu hỏi cho Creator

1. **AI chỉ viết `type`, máy suy ra `group` và `kind`** (mục 0.2). Creator đồng ý, hay muốn AI viết cả `group`?
2. **Yêu cầu của loại không hợp với tài sản cụ thể** (ví dụ một `device` không có bộ phận nào chạy trong các unit): prompt chi tiết cho AI bỏ mục đó ("nêu và có trên tài sản này"), nhưng rà soát (T5) sẽ báo phát hiện "device không có bộ phận chạy". Giữ như vậy, hay bắt AI luôn tạo ít nhất một mục cho mỗi yêu cầu của loại?
3. **Tài sản chỉ có một trạng thái** vẫn có prop `state` với một giá trị (mục 4.3), để khung storyboard luôn truyền `state` theo cùng một cách. Đồng ý, hay bỏ prop khi chỉ có một trạng thái?
4. **Hiệu ứng thành tài sản riêng** (luật mới ở mục 1.2) chỉ khi đủ điều kiện tài sản như mọi thứ khác (từ hai unit trở lên, hoặc cần giữ diện mạo). Hiệu ứng chỉ xuất hiện ở một unit thì vẫn mô tả trong trạng thái của tài sản kia. Đồng ý?
5. **Mã ref của `visual_rule_refs`** dùng đường dẫn khoá của visual concept (`visual_language.shape_rules`, `representation_rules.objects.<concept_id>`, ...). Creator muốn mức chi tiết này, hay chỉ cấp mục lớn (`visual_language`, `color_system`, ...)?
6. **Ba prompt ở mục 5** (`storyboard_shot_fix`, `storyboard_finding_fix`, `storyboard_review`) không nằm trong 4 prompt được giao nhưng đụng `asset_refs` và `states`. Duyệt luôn câu chữ ở mục 5, hay để code tự đổi dạng?
