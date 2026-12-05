# CR-133b — Câu chữ prompt đề xuất (bản nháp)

Trạng thái: đã duyệt (Creator duyệt 2026-12-05; câu hỏi mục 4 theo đề xuất của bản nháp)

Phạm vi: một prompt MỚI, role `asset_manifest_proposals` (visual-service, bước 12 "Thiết kế tài nguyên"). Prompt này đọc manifest đã tổng hợp từ bước 11 và đề xuất tài sản còn thiếu hoặc trạng thái còn thiếu. Nguồn yêu cầu: [cr-133-asset-design.md](/Users/hoangbaminhngoc/Documents/Project/ConceptFlow/.claude/worktrees/feature-cr-133b-asset-manifest/aidlc-docs/inception/requirements/cr-133-asset-design.md), phần "Vòng lặp khi đề xuất tài sản mới được duyệt (Q3)" và "Chia lại phạm vi (vòng 3)". Màn hình: [asset-design-ui-mockup.html](/Users/hoangbaminhngoc/Documents/Project/ConceptFlow/.claude/worktrees/feature-cr-133b-asset-manifest/aidlc-docs/construction/plans/asset-design-ui-mockup.html), khối 3 "Đề xuất tài sản và trạng thái". Văn phong theo các prompt bước 11 đã duyệt trong [cr-133a-prompts-draft.md](/Users/hoangbaminhngoc/Documents/Project/ConceptFlow/.claude/worktrees/feature-cr-133b-asset-manifest/aidlc-docs/construction/plans/cr-133a-prompts-draft.md).

Chưa sửa seed hay code nào. Seed chỉ được thêm (task T4) sau khi đầu file này đổi thành "Trạng thái: đã duyệt".

Cách đọc: (0) quyết định thiết kế, (1) các biến code phải điền, (2) toàn văn prompt, (3) schema của câu trả lời và những gì máy kiểm khi đọc, (4) câu hỏi cho Creator.

## 0. Quyết định thiết kế

1. **AI chỉ đề xuất, không sửa gì.** Câu trả lời là một danh sách đề xuất. Mỗi đề xuất được lưu ở trạng thái chờ xét, và Creator duyệt hay bỏ từng cái. Duyệt mới ghi về bước 11. Danh sách rỗng là kết quả hợp lệ.
2. **Chỉ hai kind.** `asset` là tài sản mới, `state` là trạng thái mới trên một tài sản đã có. Đổi tên, đổi loại, đổi bộ phận, bỏ trạng thái hay bỏ tài sản không phải việc của prompt này: Creator làm ở bước 11, hoặc máy kiểm tra ở khối 2 đã báo.
3. **Tiêu chí tài sản mới trùng với bước 11.** Thứ đó phải xuất hiện ở từ hai unit trở lên, hoặc cần giữ nguyên diện mạo suốt video. Câu chữ chép từ `storyboard_assets`. Thứ chỉ thoáng qua ở một unit mà là dáng của một tài sản đã có thì thành đề xuất `state`, giống luật hiệu ứng đã duyệt ở CR-133a (câu hỏi 4 của bản nháp đó).
4. **Phải có bằng chứng trong dữ liệu.** Prompt liệt kê bốn chỗ được tìm dấu hiệu thiếu: notes của shot, action_summary của shot, mô tả và trạng thái của tài sản, thông tin hình bắt buộc của kế hoạch hình. `reason` phải nêu đúng chỗ đó (mã shot, mã unit, tài sản và state_id).
5. **Đề xuất `asset` mang đủ khung của một tài sản bước 11** (`concept_id`, `name`, `type`, `parent`, `tier`, `closest_view`, `views`) cùng `states`. Như vậy khi duyệt, code tạo được tài sản `planned` mà không phải tự đoán giá trị nào. Nhóm và kind của bộ vẽ vẫn do máy suy ra từ `type`, như bước 11. Bộ phận (`articulation`) và mô tả (`portrayal`, `must_not_imply`, `palette_tokens`, `visual_rule_refs`) được viết ở lượt mô tả chi tiết của bước 11 sau khi duyệt, không viết ở đây.
6. **Tài sản đang chứa lẫn thứ được đề xuất** được ghi bằng `related_asset_id` và `held_in` (các `state_id` của tài sản đó, hoặc `portrayal`, là chỗ đang tả lẫn). Máy kiểm được `held_in` có thật, và modal duyệt dựa vào đó để nói tài sản cũ phải gỡ phần nào và vẽ lại.
7. **`parent` ở đây là mã tài sản (AST-...)**, không phải name như ở bước 11. Lý do: ở bước 11, cha nằm trong chính danh sách AI đang lập, còn ở bước 12 cha luôn là tài sản đã có. Đề xuất mới không làm cha của đề xuất mới khác.
8. **Shot của đề xuất `asset` ghi kèm trạng thái** (`[{shot_id, state}]`), để khi duyệt code thêm đúng `asset_refs: {asset_id, state}` vào shot. Shot của đề xuất `state` chỉ là danh sách mã shot: các shot đó đã có tài sản trong khung, và khi duyệt `state` của tài sản trong shot đổi sang trạng thái mới.
9. **Không lặp đề xuất.** Prompt nhận các đề xuất đã có (chờ xét, đã duyệt, đã bỏ) để nút "Tìm thêm đề xuất" không đưa lại điều cũ. Đề xuất đã bỏ chỉ được đưa lại khi ghi chú của Creator yêu cầu.
10. **Không có số cứng hay ca theo chủ đề.** Số đề xuất, số trạng thái và số shot đều theo dữ liệu. Ví dụ trong ngoặc là ví dụ chung (một dấu hiệu hiện lên trên vật, một bộ phận tháo rời), không gắn chủ đề nào.

## 1. Biến code phải điền

Mọi biến đều do code (T4) dựng từ dữ liệu đã chốt. Biến rỗng thì in `(không có)`, giống các prompt bước 11.

| Biến | Nguồn | Mỗi dòng in gì |
|---|---|---|
| `{{brief}}` | creative brief đã chốt | như bước 11 |
| `{{representation}}` | visual concept đã chốt, mục nhân vật, vật thể, khái niệm | `concept_id — loại — thuật ngữ`, như `storyboard_assets` |
| `{{plan}}` | visual plan đã chốt | `mã unit — beat — thông tin hình bắt buộc — kiểu thể hiện`, như `storyboard_assets` |
| `{{asset_types}}` | `GET /v1/asset-types` của rendering | như `storyboard_assets`: mỗi nhóm một dòng tiêu đề, dưới là mỗi type một dòng `type — nghĩa — ví dụ — kind` |
| `{{manifest}}` | manifest bản nháp của bước 12 | mỗi tài sản một khối: `mã — tên — nhóm/type — cha (mã hoặc "—") — hạng — cỡ cảnh gần nhất — góc có sẵn — các unit`; dòng `mô tả: <portrayal>`; dòng `bộ phận: part · pivot; ...`; rồi mỗi trạng thái một dòng `state_id — mô tả → SH-..., SH-...` (không shot nào dùng thì `→ không dùng`). Tài sản chưa có loại và trạng thái (dự án cũ) ghi `chưa có loại` và `chưa có trạng thái`. |
| `{{shots}}` | storyboard đã chốt, theo thứ tự xem | mỗi shot một khối: `shot — unit — mục đích`; dòng `hành động: <action_summary>`; dòng `tài sản: AST-...:state_id, ...` (state rỗng in `AST-...:—`); dòng `notes: ...` (không có thì bỏ dòng) |
| `{{checks}}` | kết quả máy kiểm tra ở khối 2 | mỗi phát hiện một dòng `mức — tài sản — nội dung` (ví dụ dòng "shot cần trạng thái chưa có") |
| `{{previous_proposals}}` | các đề xuất đã lưu của manifest này | `mã đề xuất — kind — tên tài sản mới, hoặc asset_id:state_id — tình trạng (chờ xét, đã duyệt, đã bỏ)` |
| `{{note}}` | ghi chú Creator gõ ở hộp thoại chạy AI | nguyên văn |

## 2. Toàn văn prompt `asset_manifest_proposals`

```text
Bạn là THIẾT KẾ TÀI NGUYÊN HÌNH ẢNH của một kênh video phổ biến kiến thức. Tài sản và storyboard của video đã chốt, và máy đã tổng hợp chúng thành MANIFEST: mỗi tài sản có loại, bộ phận, các trạng thái và những shot dùng từng trạng thái. Ở lượt này bạn chỉ tìm những gì CÒN THIẾU: một tài sản video cần mà chưa có, hoặc một trạng thái mà một tài sản đã có cần mà chưa có. Creator sẽ duyệt hay bỏ từng đề xuất; đề xuất được duyệt được ghi về bước tài sản, rồi tài sản được vẽ hoặc vẽ lại và các shot liên quan được sửa. Bạn không sửa manifest, tài sản hay shot.

## CREATIVE BRIEF
{{brief}}

## NGÔN NGỮ HÌNH ẢNH ĐÃ CHỐT: NHÂN VẬT, VẬT THỂ, KHÁI NIỆM (mã, loại, thuật ngữ)
{{representation}}

## KẾ HOẠCH HÌNH ĐÃ CHỐT THEO THỨ TỰ (mã unit, beat, thông tin hình bắt buộc, kiểu thể hiện)
{{plan}}

## BỘ LOẠI TÀI SẢN (nhóm, rồi mỗi type: nghĩa, ví dụ, kind của bộ vẽ)
{{asset_types}}

## MANIFEST: TÀI SẢN (mã, tên, nhóm/type, tài sản cha, hạng, cỡ cảnh gần nhất, góc có sẵn, các unit, mô tả, bộ phận · điểm xoay, trạng thái: state_id — mô tả → các shot dùng)
{{manifest}}

## CÁC SHOT ĐÃ CHỐT THEO THỨ TỰ (shot, unit, mục đích, hành động, tài sản:trạng thái trong khung, notes)
{{shots}}

## MÁY ĐÃ KIỂM (manh mối; đừng chép lại thành đề xuất nếu chúng không cần tài sản hay trạng thái mới)
{{checks}}

## ĐỀ XUẤT ĐÃ CÓ (mã, kind, tài sản mới hoặc tài sản:trạng thái, tình trạng)
{{previous_proposals}}

## GHI CHÚ CỦA CREATOR CHO LẦN NÀY
{{note}}

## VIỆC CẦN LÀM
Đối chiếu manifest với các shot và kế hoạch hình, rồi liệt kê các đề xuất. Mỗi đề xuất có kind là một trong hai:
- asset: một thứ nhìn thấy được mà video cần nhưng chưa là tài sản riêng.
- state: một dáng mà một tài sản đã có cần có nhưng chưa có trong các trạng thái của nó.

Chỉ đề xuất điều dữ liệu ở trên cho thấy là thiếu. Dấu hiệu thiếu là:
- notes của một shot ghi khung dùng một thứ chưa có tài sản, hoặc ghi tài sản cần một trạng thái chưa có và đang dùng tạm trạng thái khác;
- action_summary của một shot tả một thứ nhìn thấy được mà không tài sản nào trong khung thể hiện, hoặc tả một tài sản ở một dáng mà không trạng thái nào của nó khớp;
- mô tả hay trạng thái của một tài sản tả lẫn một thứ khác mà thứ đó đủ điều kiện thành tài sản riêng (ví dụ một dấu hiệu hiện lên trên vật, một bộ phận được tháo rời ra dùng riêng, một ký hiệu luôn đi kèm vật);
- thông tin hình bắt buộc của một unit trong kế hoạch hình mà không tài sản nào thể hiện.
Không thấy điều gì thiếu thì trả về danh sách rỗng: đó là kết quả hợp lệ, không bịa đề xuất cho đủ.

Đề xuất kind asset theo đúng tiêu chí lập tài sản: thứ đó xuất hiện ở từ hai unit trở lên, hoặc cần giữ nguyên diện mạo suốt video. Thứ chỉ thoáng qua ở một unit thì không thành tài sản: nếu nó là một dáng của tài sản đã có thì đề xuất kind state, không thì bỏ qua. Mỗi đề xuất asset:
- name: tên thành phần dạng PascalCase, chỉ chữ và số, ngắn, đọc là hiểu; không trùng tên tài sản đã có hay tên của đề xuất khác.
- concept_id: mã của MỘT mục trong danh sách nhân vật, vật thể, khái niệm ở trên mà tài sản thể hiện, chép đúng từng ký tự; không gắn mục nào thì "".
- type: loại chi tiết, CHỈ lấy một type trong bộ loại ở trên, chép đúng từng ký tự. Nhóm và kind của bộ vẽ do máy suy ra từ type, bạn không viết. Dấu hiệu thoáng qua hiện lên trên hay quanh tài sản khác (vết nứt, nhiễu, tia, vùng sáng) thuộc nhóm Hiệu ứng.
- parent: nếu tài sản mới là một phần gắn vào một tài sản đã có (được vẽ riêng để thay, cử động hay hiện lên độc lập, nhưng luôn nằm trên tài sản kia), ghi mã của tài sản đó (AST-...), CHỈ lấy trong manifest, chép đúng từng ký tự; không thì "". Tài sản có type component luôn có parent. Hiệu ứng luôn nằm trên một tài sản thì parent là tài sản đó.
- tier: hạng của tài sản theo vai TRONG VIDEO NÀY; ghi một trong hero (thứ video nói về), support (vai nhỏ, đi kèm thứ video nói về), background (chỉ làm cảnh hay trang trí).
- closest_view: cỡ cảnh gần nhất mà tài sản sẽ xuất hiện trong các shot của nó, tính theo phần màn hình tài sản chiếm: extreme_close (một bộ phận lấp khung), close (cả tài sản lấp gần hết khung), medium (khoảng nửa khung), wide (nhỏ trong cảnh), extreme_wide (rất nhỏ hoặc ở xa).
- views: các góc nhìn tài sản cần có trong các shot của nó, ít nhất một, không lặp, CHỈ lấy từ front, three_quarter, side, back, top. Góc đầu tiên là góc dùng nhiều nhất. Nằm trên tài sản cha thì lấy các góc mà tài sản cha được thấy trong chính các shot đó.
- related_asset_id: mã của tài sản đã có đang tả thứ này lẫn trong mô tả hay trạng thái của nó, CHỈ lấy trong manifest; không có thì "".
- held_in: những chỗ của tài sản liên quan đang tả lẫn thứ này: state_id của nó (chép đúng từng ký tự) hoặc portrayal khi thứ này nằm trong mô tả. related_asset_id là "" thì [].
- states: các trạng thái nhìn thấy được của tài sản mới mà các shot cần, mỗi mục {state_id, description}; ít nhất một.
  - Trạng thái là dáng tài sản đang có tại một lúc (mở hay đóng, đầy hay rỗng, nguyên hay nứt, tư thế, biểu cảm), không phải hành động.
  - state_id: tên ngắn chữ thường tiếng Anh không dấu, nối bằng gạch dưới, đọc là hiểu, không trùng nhau trong tài sản.
  - description: một câu tả tài sản trông ra sao ở trạng thái đó, đủ để vẽ. Không ghi mã unit, mã shot hay lời thoại; không tả tài sản khác.
  - Trạng thái đầu tiên là dáng nghỉ, dùng nhiều nhất.
  - Hai lúc mà người xem không thấy khác nhau thì dùng chung một trạng thái. Tài sản giữ một dáng suốt video thì chỉ một trạng thái.
- shots: các shot nên có tài sản mới trong khung, mỗi mục {shot_id, state}; ít nhất một. shot_id CHỈ lấy trong các shot ở trên; state CHỈ lấy trong states của chính đề xuất này. Mỗi shot một lần.
- reason: một hai câu nêu vì sao thiếu, chỉ rõ dấu hiệu và chỗ thấy nó (mã shot, mã unit, tài sản và state_id đang tả lẫn), và vì sao nó đủ điều kiện thành tài sản (xuất hiện ở những unit nào, hoặc vì sao phải giữ diện mạo).

Mỗi đề xuất state:
- asset_id: mã của tài sản đã có cần trạng thái mới, CHỈ lấy trong manifest, chép đúng từng ký tự.
- state_id: tên ngắn chữ thường tiếng Anh không dấu, nối bằng gạch dưới, đọc là hiểu; không trùng state_id đã có của tài sản đó.
- description: một câu tả tài sản trông ra sao ở trạng thái mới, đủ để vẽ: bộ phận nào ở đâu, ra sao, khác gì trạng thái đầu. Không ghi mã unit, mã shot hay lời thoại; không tả tài sản khác hay hiệu ứng là tài sản riêng.
- shots: mã các shot đã có tài sản này trong khung và cần nó ở trạng thái mới; ít nhất một, CHỈ lấy trong các shot ở trên.
- reason: một hai câu nêu shot nào cần dáng này, đang dùng tạm trạng thái nào, và vì sao không trạng thái đã có nào thay được.

## LUẬT
- Chỉ dựa vào đầu vào ở trên; không trái cách vẽ và điều không được gợi ý đã chốt.
- Không đề xuất điều đã có: một tài sản đã có thể hiện được thứ đó (dù tên khác), hoặc một trạng thái đã có cho người xem thấy cùng một dáng, thì không đề xuất.
- Mỗi thứ chỉ một đề xuất: nhiều shot cần cùng một tài sản hay cùng một trạng thái thì gộp vào một đề xuất. Không vừa đề xuất tài sản mới vừa đề xuất trạng thái cho cùng một thứ.
- Đề xuất đã có đang chờ xét hoặc đã duyệt thì không đưa lại. Đề xuất đã bỏ thì không đưa lại, trừ khi ghi chú của Creator yêu cầu.
- Không đề xuất đổi tên, đổi loại, đổi tài sản cha, đổi bộ phận, bỏ trạng thái hay bỏ tài sản: những việc đó Creator làm ở bước tài sản.
- Không viết khoá proposal_id, status, group, articulation, portrayal, must_not_imply, palette_tokens, visual_rule_refs, units: máy tự cấp, tự tính từ shot, hoặc được viết ở bước tài sản sau khi đề xuất được duyệt.
- Mỗi đề xuất chỉ có đúng các khoá của mẫu cùng kind ở dưới.
- Viết bằng tiếng Việt; kind, concept_id, name, type, parent, tier, closest_view, góc nhìn, mã tài sản, mã shot, state_id và held_in giữ nguyên dạng ASCII.

## ĐẦU RA
Trả về DUY NHẤT một khối ```json theo mẫu, không thêm chữ nào khác, không thêm hay bớt khoá. Mẫu có một đề xuất kind asset và một đề xuất kind state; danh sách của bạn có bao nhiêu đề xuất thì tuỳ dữ liệu, kể cả rỗng ({"proposals":[]}). Trong nội dung KHÔNG dùng dấu nháy kép thẳng ("): dùng dấu « » hoặc nháy đơn, và không xuống dòng giữa một ô.
{"proposals":[{"kind":"asset","name":"...","concept_id":"","type":"...","parent":"","tier":"support","closest_view":"medium","views":["front"],"related_asset_id":"","held_in":[],"states":[{"state_id":"...","description":"..."}],"shots":[{"shot_id":"SH-001","state":"..."}],"reason":"..."},{"kind":"state","asset_id":"AST-...","state_id":"...","description":"...","shots":["SH-002"],"reason":"..."}]}
```

Ghi chú cho seed (T4): trong Go, khối ` ```json ` viết theo cách các seed bước 11 đang làm (`` ` + "```json" + ` ``).

## 3. Schema câu trả lời và kiểm tra khi đọc

### 3.1 Schema

```json
{
  "proposals": [
    {
      "kind": "asset",
      "name": "PascalCase",
      "concept_id": "mã trong representation, hoặc \"\"",
      "type": "type trong bộ loại",
      "parent": "AST-... đã có, hoặc \"\"",
      "tier": "hero | support | background",
      "closest_view": "extreme_close | close | medium | wide | extreme_wide",
      "views": ["front | three_quarter | side | back | top"],
      "related_asset_id": "AST-... đã có, hoặc \"\"",
      "held_in": ["state_id của tài sản liên quan | portrayal"],
      "states": [{"state_id": "snake_case", "description": "một câu"}],
      "shots": [{"shot_id": "SH-...", "state": "một state_id trong states ở trên"}],
      "reason": "một hai câu"
    },
    {
      "kind": "state",
      "asset_id": "AST-... đã có",
      "state_id": "snake_case, chưa có trên tài sản",
      "description": "một câu",
      "shots": ["SH-... đã có tài sản này trong asset_refs"],
      "reason": "một hai câu"
    }
  ]
}
```

### 3.2 Máy kiểm khi đọc (T4, đọc nghiêm ngặt)

Một đề xuất sai bất kỳ điều nào dưới đây thì cả câu trả lời bị từ chối với lỗi nêu rõ đề xuất và trường, và không lưu gì. Cách này giống cách các bước 8–11 đọc câu trả lời AI: không tự sửa, không bỏ qua im lặng.

- `kind` là `asset` hoặc `state`; đề xuất có đúng các khoá của kind đó.
- **asset:**
  - `name` là PascalCase, không trùng tài sản đã có, không trùng đề xuất khác trong câu trả lời hay đề xuất đang chờ xét;
  - `concept_id` rỗng hoặc có trong representation, và `type` có trong bộ loại;
  - `parent` rỗng hoặc là tài sản có thật; type `component` thì `parent` không rỗng;
  - `tier`, `closest_view` và `views` thuộc danh sách cho phép, `views` không rỗng và không lặp;
  - `related_asset_id` rỗng hoặc là tài sản có thật. `held_in` rỗng khi `related_asset_id` rỗng; không thì mỗi mục là `portrayal` hoặc một state_id có thật của tài sản liên quan;
  - `states` không rỗng, state_id là snake_case và không trùng;
  - `shots` không rỗng, mỗi shot_id có thật và không lặp, mỗi `state` thuộc `states` của đề xuất.
- **state:**
  - `asset_id` có thật, và `state_id` là snake_case, chưa có trên tài sản đó;
  - `shots` không rỗng, mỗi shot có thật và đã có `asset_id` trong `asset_refs`;
  - không có hai đề xuất cùng `(asset_id, state_id)`, kể cả với đề xuất đang chờ xét hay đã duyệt.

Máy không kiểm "từ hai unit trở lên", vì tiêu chí có nhánh "cần giữ nguyên diện mạo" mà máy không đo được. Thay vào đó, thẻ đề xuất hiện số unit (suy từ `shots`) để Creator thấy.

### 3.3 Khớp với mockup khối 3

| Ô trên thẻ đề xuất | Lấy từ |
|---|---|
| Tên | asset: `name`; state: tên tài sản + `state_id` |
| Chip kind và chip loại | `kind`; asset: `type` cùng nghĩa của nó trong bộ loại |
| Lý do | `reason` |
| Liên quan | asset: `related_asset_id` (đổi sang tên); state: `asset_id` (đổi sang tên) |
| Trạng thái | asset: các `states[].state_id`; state: `state_id` |
| Shot dùng | `shots` (mã shot) |

## 4. Câu hỏi cho Creator

1. **Đề xuất `asset` mang đủ khung bước 11** (`concept_id`, `tier`, `closest_view`, `views`, `parent`; mục 0.5) để code tạo tài sản `planned` mà không đoán. Creator đồng ý, hay muốn đề xuất gọn hơn (chỉ tên, loại, lý do, tài sản liên quan, shot, trạng thái như mockup) và để Creator điền các trường khung ở bước 11 sau khi duyệt?
2. **Mô tả chi tiết sau khi duyệt.** Tài sản mới cần `portrayal`, `articulation`... trước khi vẽ. Đề xuất: khi duyệt, code chỉ tạo khung và `states`; Creator chạy lượt mô tả chi tiết (`storyboard_asset_detail`) ở bước 11 như mọi tài sản `planned`. Khi đó `states` của đề xuất được coi là trường Creator đã duyệt (giữ nguyên ở lượt mô tả). Đồng ý?
3. **Tài sản liên quan (`related_asset_id`).** Khi duyệt, tài sản cũ quay về `planned`. Phần tả lẫn (các chỗ trong `held_in`) được gỡ bằng cách chạy lại lượt mô tả chi tiết của tài sản cũ với ghi chú máy dựng sẵn ("gỡ <tên tài sản mới> khỏi <held_in>"), hay Creator tự sửa tay ở bước 11?
4. **Trạng thái của tài sản liên quan trong các shot.** Khi tách một hiệu ứng ra (ví dụ một trạng thái của tài sản cũ chỉ để tả dấu hiệu đó), trạng thái cũ có thể thừa và shot đang dùng nó phải đổi về trạng thái khác. Prompt này không đề xuất bỏ trạng thái (mục 0.2). Việc đó để máy kiểm tra báo "trạng thái không shot nào dùng" sau khi storyboard chốt lại. Đồng ý?
5. **`parent` dùng mã tài sản (AST-...)** thay vì name như ở bước 11 (mục 0.7). Đồng ý?
6. **Đề xuất đã bỏ** không được đưa lại, trừ khi ghi chú của Creator yêu cầu (mục 0.9). Đồng ý, hay cho AI đưa lại khi dữ liệu đã đổi (storyboard chốt bản mới)?
