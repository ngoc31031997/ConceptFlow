# CR-137 · Câu chữ prompt soạn chuyển động theo beat

Trạng thái: **bản cuối** (Creator bỏ bước duyệt câu chữ, 05/12/2026). Task T5 thêm seed đúng nguyên văn mục 3.

Phạm vi: một prompt MỚI, role `motion_spec_beat` (visual-service, bước 13 "Thiết kế chuyển động"), chạy trên bước kênh `visual_motion` của llm-service. Mỗi lượt soạn chuyển động cho các shot của MỘT beat; lượt đi qua `/v1/projects/{id}/visual/ai-runs` (xem trước rồi áp dụng). Nguồn: [design](/Users/hoangbaminhngoc/Documents/Project/ConceptFlow/.claude/worktrees/feature-cr-137-motion-planning/aidlc-docs/construction/plans/cr-137-motion-planning-design.md) §9, §10 và mục "Trả lời (05/12/2026)"; [contract motion-spec-v1](/Users/hoangbaminhngoc/Documents/Project/ConceptFlow/.claude/worktrees/feature-cr-137-motion-planning/docs/contracts/motion-spec-v1.md), mục "Máy kiểm" và "Lượt AI theo beat"; code T4: [motion_spec.go](/Users/hoangbaminhngoc/Documents/Project/ConceptFlow/.claude/worktrees/feature-cr-137-motion-planning/services/visual-service/internal/domain/motion_spec.go) (`MotionProposal`, `MergeProposal`, `ValidateShotShape`), [motion_checks.go](/Users/hoangbaminhngoc/Documents/Project/ConceptFlow/.claude/worktrees/feature-cr-137-motion-planning/services/visual-service/internal/domain/motion_checks.go), [motion_inputs.go](/Users/hoangbaminhngoc/Documents/Project/ConceptFlow/.claude/worktrees/feature-cr-137-motion-planning/services/visual-service/internal/domain/motion_inputs.go), [motion_spec_desk.go](/Users/hoangbaminhngoc/Documents/Project/ConceptFlow/.claude/worktrees/feature-cr-137-motion-planning/services/visual-service/internal/application/motion_spec_desk.go) (`PreviewBeat`, `ApplyBeat`, `mergeBeat`). Văn phong và cấu trúc theo các seed bước 10–12 (`sequence_prompt_seeds.go`, `storyboard_prompt_seeds.go`, `asset_manifest_prompt_seeds.go`).

Cách đọc: (0) quyết định thiết kế, (1) cách gọi model, (2) biến code phải điền, (3) toàn văn prompt, (4) schema câu trả lời và những gì máy từ chối khi đọc, (5) luật kiểm mà prompt phòng trước, (6) ghi chú cho T5.

## 0. Quyết định thiết kế

1. **Một lượt một beat, đúng các shot của beat.** Câu trả lời có đúng tập `shot_id` của beat, mỗi shot một lần (`mergeBeat` từ chối thiếu, thừa hay trùng). AI không thêm, bỏ hay đổi thứ tự shot, không đổi tài sản trong khung, không sửa lời thoại.
2. **Thời lượng theo unit của bước 9, không tính tốc độ đọc.** Prompt chỉ đưa `narration_min_s` và `planned_s` của từng unit. Luật: unit một shot dài đúng `planned_s`; unit nhiều shot chia `planned_s` theo phần lời thoại và việc mỗi shot phải cho thấy, tổng bằng `planned_s`; không bao giờ dưới `narration_min_s`. Không có số cứng nào trong prompt (không tỉ lệ, không phần trăm, không tốc độ).
3. **Trạng thái phẳng có quy ước khoá.** `start_state`/`end_state` là khoá → giá trị như mẫu của Creator. Prompt đặt dạng khoá `<tài sản>_<thuộc tính>` (tên tài sản đổi sang snake_case) và bắt dùng lại đúng khoá ở mọi shot, để `MS-CONTINUITY` so được. Khoá `<tài sản>_state` lấy giá trị là một `state_id` của tài sản đó. Đây là hướng dẫn, máy không kiểm (contract: "không kiểm được trên trạng thái phẳng").
4. **Liền mạch qua ranh giới beat.** Prompt nhận chuyển động **đã lưu** của shot cuối beat trước (`{{prev_shot}}`) và shot đầu beat sau (`{{next_shot}}`: mã, unit, chuyển cảnh của chuỗi hình, trạng thái đầu nếu đã có). Shot đầu beat sau là đầu vào bắt buộc: không có nó thì AI không ghi được `transition_out.target_shot_id` và `sequence_ref` của shot cuối beat (`MS-TRANSITION`).
5. **Thiếu thì ghi rủi ro, không bịa.** Cần tài sản ngoài khung, bộ phận hay trạng thái chưa có → AI không tự đặt mã, ghi vào `technical_risks`. Khớp luật của các bước 11–12 ("không tự đặt state_id mới").
6. **Trường Creator đã sửa được chép lại.** `MergeProposal` vẫn giữ trường trong `creator_fields` dù AI viết gì; prompt bắt AI chép lại đúng giá trị đó để các trường AI viết khớp với chúng (ví dụ thời gian hành động nằm trong thời lượng Creator đặt), như các seed bước 8–12.
7. **Không ví dụ theo chủ đề.** Ví dụ trong ngoặc là loại chung (vị trí, tỉ lệ, độ mờ, góc xoay, bộ phận cần tách riêng). Số trong mẫu JSON (`0`) chỉ giữ chỗ.

## 1. Cách gọi model

Theo `askJSON` của visual-service (giống bước 8–12):

| Phần | Nội dung |
|---|---|
| system | toàn văn mục 3 sau khi `renderTemplate` điền các biến mục 2 |
| user | `userTurnNudge` có sẵn: "Hãy thực hiện nhiệm vụ trên và chỉ trả về kết quả theo đúng định dạng đã mô tả." |
| role / step | `motion_spec_beat` / `visual_motion` |
| `ExpectJSON` | `true`; llm-service tách khối ` ```json ` |

## 2. Biến code phải điền

Mọi biến do T5 dựng từ các input đã ghim của bản nháp (`MotionSources`) và bản nháp hiện tại. Biến rỗng in `(không có)` (hằng `none`); `{{current}}` rỗng in `(chưa có)`. Giây in dạng số thập phân dấu chấm, bỏ số 0 thừa (`strconv.FormatFloat(v, 'f', -1, 64)`), để khớp cách AI phải ghi trong JSON.

| Biến | Nguồn | Mỗi dòng in gì |
|---|---|---|
| `{{motion_language}}` | `Concept.MotionLanguage` (visual-concept đã ghim) | `nguyên tắc: …`, `chuyển cảnh ưa dùng: …`, `tránh: …`, `chuyển động nhân vật: …`, `ví dụ: …`; mục rỗng thì bỏ dòng |
| `{{pace}}` | `MotionLanguage.Pace` có `beat_keys` chứa beat | mỗi mục một dòng `pace` |
| `{{lines}}` | `Lines` (script-final), các câu có `BeatOfLine(id) == beat`, thứ tự kịch bản | `b1.2 — <nội dung>` |
| `{{units}}` | `Plan.Units` của beat theo thứ tự kế hoạch, cùng `Sequence.Sequence` của unit đó | dòng 1: `VP-001 — narration_min_s 4.2 — planned_s 5 — shot SH-001, SH-002`; dòng 2: `chuỗi hình: <purpose_in_flow> · nhịp <name> (<tempo>): <description> · chuyển cảnh từ unit trước: <type>: <description>` (`transition_from_previous` null → `chuyển cảnh từ unit trước: unit đầu video`) |
| `{{assets}}` | tài sản có trong `asset_refs` của các shot của beat, tra ở `Manifest` (asset-manifest đã ghim), theo thứ tự xuất hiện | mỗi tài sản một khối: `AST-… — <name> — <group>/<type>`; `bộ phận: <name> · <pivot>; …` (không có → `bộ phận: (không có)`); `trạng thái: <state_id> — <description>; …` (không có → `trạng thái: (không có)`) |
| `{{shots}}` | `Storyboard.Shots` của beat theo thứ tự, cùng shot tương ứng trong bản nháp | mỗi shot một khối: `SH-001 — VP-001 — câu b1.1, b1.2 — mục đích: <shot_purpose>`; `bố cục: <subject> @ <subject_position> (<subject_angle>) · <main_object> @ <main_object_position> (<main_object_angle>) · góc máy <camera_view>` (phần rỗng thì bỏ); `hành động trong khung: <action_summary>`; `tài sản: AST-…:<state>, …` (state rỗng in `AST-…:—`); `notes: …` (không có thì bỏ dòng); `thời lượng hiện có: <duration_seconds>` (0 → `chưa đặt`) |
| `{{prev_shot}}` | shot liền trước shot đầu beat trong bản nháp | `SH-… — VP-… — thời lượng <d>`; `trạng thái cuối: <end_state dạng JSON>`; `hành động: <ACT-…> <type> <target_asset_id>[.<part>] <start>–<end>: <description>; …`; `chuyển cảnh ra: <type> <duration_seconds>`. Shot chưa có chuyển động → `SH-… — VP-… — chưa có chuyển động`. Beat đầu video → `(không có)` |
| `{{next_shot}}` | shot liền sau shot cuối beat (storyboard và bản nháp), cùng item chuỗi hình của unit của nó | `SH-… — VP-…`; `chuyển cảnh từ unit trước (chuỗi hình): <type>: <description>`; `trạng thái đầu: <start_state dạng JSON>` hoặc `trạng thái đầu: chưa có chuyển động`. Beat cuối video → `không có (beat cuối video)` |
| `{{current}}` | các shot của beat trong bản nháp, khi beat đã có hash trong `input_refs.beats` hoặc một shot đã có chuyển động | JSON `{"shots":[…]}` gồm `shot_id` và tám trường AI/Creator (kể cả `action_id` đã cấp); không có → `(chưa có)` |
| `{{creator_fields}}` | `creator_fields` của bản nháp, lọc theo shot của beat | `SH-001.duration_seconds, SH-002.actions, …` |
| `{{note}}` | thân `{note}` của `POST …/beats/{beat}/generate` | nguyên văn (`orNone`) |

## 3. Toàn văn prompt `motion_spec_beat`

````text
Bạn là ĐẠO DIỄN CHUYỂN ĐỘNG của một kênh video phổ biến kiến thức. Storyboard đã chốt: mỗi shot là một khung hình đã vẽ, nói rõ tài sản nào ở đâu, ở trạng thái nào và xảy ra điều gì. Ở bước này bạn viết KẾ HOẠCH CHUYỂN ĐỘNG cho các shot: shot dài bao lâu, bắt đầu và kết thúc ở trạng thái nào, tài sản nào cử động ra sao theo từng giây, câu thoại nào bắt đầu được đọc ở giây nào, và chuyển sang shot kế tiếp thế nào. Lượt này bạn chỉ viết cho các shot của MỘT beat. Bạn không thêm, bỏ hay đổi thứ tự shot, không đổi tài sản trong khung, không sửa lời thoại. Bước sau dựng animatic và viết code animation đúng theo kế hoạch này, nên mọi con số phải dựng được đúng như bạn ghi.

## NGÔN NGỮ HÌNH ẢNH ĐÃ CHỐT: NGÔN NGỮ CHUYỂN ĐỘNG (nguyên tắc, chuyển cảnh ưa dùng, điều tránh, chuyển động nhân vật, ví dụ)
{{motion_language}}

## NHỊP CỦA BEAT (theo ngôn ngữ chuyển động đã chốt)
{{pace}}

## LỜI THOẠI CỦA BEAT THEO THỨ TỰ (mã câu, nội dung)
{{lines}}

## CÁC UNIT CỦA BEAT THEO THỨ TỰ (mã unit, narration_min_s, planned_s, các shot; chuỗi hình: vai trò trong mạch, nhịp, chuyển cảnh từ unit trước)
{{units}}

## TÀI SẢN TRONG CÁC SHOT CỦA BEAT (mã, tên, loại, bộ phận · điểm xoay, trạng thái: state_id — mô tả)
{{assets}}

## CÁC SHOT CỦA BEAT THEO THỨ TỰ XEM (shot, unit, câu phủ, mục đích, bố cục, hành động trong khung, tài sản:trạng thái trong khung, notes, thời lượng hiện có)
{{shots}}

## SHOT LIỀN TRƯỚC BEAT (chuyển động đã lưu)
{{prev_shot}}

## SHOT LIỀN SAU BEAT (mã, unit, chuyển cảnh từ unit trước của chuỗi hình, trạng thái đầu nếu đã có)
{{next_shot}}

## CHUYỂN ĐỘNG HIỆN CÓ CỦA CÁC SHOT (rỗng nếu viết lần đầu)
{{current}}

## TRƯỜNG CREATOR ĐÃ SỬA TAY (giữ nguyên)
{{creator_fields}}

## GHI CHÚ CỦA CREATOR CHO LẦN VIẾT NÀY
{{note}}

## VIỆC CẦN LÀM
Viết đúng một mục cho mỗi shot của beat, theo đúng thứ tự xem ở trên. Mỗi mục:
- shot_id: mã shot, chép đúng từng ký tự.
- duration_seconds: thời lượng shot tính bằng giây, lớn hơn 0.
  - Thời lượng tính theo unit. Unit chỉ có một shot: shot đó dài đúng planned_s của unit. Unit có nhiều shot: chia planned_s của unit cho các shot theo phần lời thoại mỗi shot phủ và việc mỗi shot phải cho thấy, sao cho tổng thời lượng các shot của unit bằng planned_s.
  - Tổng thời lượng các shot của một unit không bao giờ nhỏ hơn narration_min_s của unit: ngắn hơn thì lời thoại không đọc kịp.
  - Chỉ lệch khỏi planned_s khi ghi chú của Creator yêu cầu, và vẫn không dưới narration_min_s.
- is_static: true khi shot cố ý đứng yên suốt thời lượng; khi đó actions là []. false thì actions có ít nhất một hành động. Chỉ để shot tĩnh khi việc đứng yên giúp người xem (để đọc, để ngấm một ý), không phải vì thiếu ý.
- start_state và end_state: điều người xem thấy lúc shot bắt đầu và lúc shot kết thúc, dạng object phẳng khoá → giá trị.
  - Khoá là chữ thường tiếng Anh không dấu, bắt đầu bằng một chữ cái, chỉ gồm chữ, số và gạch dưới. Đặt theo dạng <tài sản>_<thuộc tính>: <tài sản> là tên tài sản đổi sang chữ thường nối gạch dưới, <thuộc tính> là điều đang mô tả (vị trí, tỉ lệ, độ mờ, góc xoay, trạng thái…). Một điều chỉ có một khoá, và dùng đúng khoá đó ở mọi shot.
  - Giá trị là chuỗi, số hoặc true/false; không dùng object, mảng hay null. Số dùng cho đại lượng đo được (tỉ lệ, độ mờ, góc xoay); chuỗi cho vị trí và trạng thái. Khoá <tài sản>_state lấy giá trị là một state_id của chính tài sản đó.
  - Chỉ ghi những điều chuyển động của shot dùng tới hoặc làm thay đổi. end_state là kết quả của start_state sau mọi hành động của shot.
  - Khung storyboard là hình chốt của shot: vị trí và trạng thái tài sản mà khung tả phải xuất hiện trong shot.
- actions: các hành động theo thời gian, theo thứ tự bắt đầu. Mỗi hành động:
  - target_asset_id: mã tài sản, CHỈ lấy trong tài sản:trạng thái trong khung của CHÍNH shot này, chép đúng từng ký tự. Shot cần một tài sản không có trong khung thì không thêm: ghi điều đó vào technical_risks.
  - part: tên một bộ phận trong bộ phận của chính tài sản đó, chép đúng từng ký tự, khi chỉ bộ phận đó cử động; "" khi cả tài sản cử động. Tài sản không có bộ phận nào thì part luôn là "". Cần cử động một bộ phận chưa có thì cử động cả tài sản hoặc bỏ hành động, và ghi điều đó vào technical_risks.
  - type: CHỈ một trong translate (dời chỗ), scale (to nhỏ), rotate (xoay quanh điểm xoay), fade_in (hiện dần), fade_out (mờ dần), deform (biến dạng hình), state_change (chuyển sang một trạng thái khác của tài sản).
  - to_state: với state_change là state_id đích, CHỈ lấy trong trạng thái của chính tài sản đó, chép đúng từng ký tự. Mọi type khác: "". Cần một trạng thái chưa có thì không tự đặt state_id: chọn trạng thái có sẵn gần nhất và ghi điều đó vào technical_risks.
  - description: hành động làm gì và để người xem thấy điều gì, một câu.
  - start_time_seconds và end_time_seconds: giây tính từ đầu shot; start_time_seconds từ 0 trở lên và nhỏ hơn end_time_seconds; end_time_seconds không vượt duration_seconds của shot. state_change cũng có khoảng thời gian, là lúc tài sản chuyển trạng thái.
  - easing: CHỈ một trong linear, ease-in, ease-out, ease-in-out; chọn theo nhịp của beat và của unit.
- narration_sync: các mốc lời thoại của shot, mỗi mốc {script_ref, sync_point_seconds, purpose}, theo thứ tự thời gian.
  - script_ref CHỈ lấy trong câu phủ của chính shot này, chép đúng từng ký tự; mỗi câu nhiều nhất một mốc.
  - sync_point_seconds: giây tính từ đầu shot mà câu đó bắt đầu được đọc; từ 0 trở lên và NHỎ HƠN duration_seconds của shot.
  - Câu đứng trước trong lời thoại có mốc sớm hơn; không hai mốc cùng một giây.
  - purpose: mốc này để làm gì cho hình (hành động nào khớp với câu nào), một câu.
  - Hành động quan trọng khớp với câu nói về nó: hình cho thấy điều lời thoại đang nói, không đi trước quá xa, không trễ.
- transition_out: cách shot chuyển sang shot kế tiếp, {type, target_shot_id, duration_seconds, sequence_ref}.
  - target_shot_id: mã shot liền sau theo thứ tự xem: shot kế tiếp trong beat, hoặc với shot cuối beat là shot liền sau beat ở trên. Shot cuối beat mà ở trên ghi không có shot liền sau (beat cuối video) thì transition_out là null.
  - type: CHỈ một trong cut, fade, dissolve. Qua ranh giới unit thì theo chuyển cảnh từ unit trước của unit kế tiếp trong chuỗi hình (chọn type gần nghĩa nhất); trong cùng unit thì chọn theo nhịp. Không dùng chuyển cảnh mà ngôn ngữ chuyển động bảo tránh.
  - duration_seconds: 0 với cut; lớn hơn 0 với fade và dissolve, và không dài hơn duration_seconds của shot.
  - sequence_ref: khi shot kế tiếp thuộc unit khác, ghi mã unit của shot kế tiếp; cùng unit thì "".
- technical_risks: điều bước dựng animatic, sản xuất hình hay viết code animation cần lưu ý ở shot này (bộ phận cần tách riêng, trạng thái còn thiếu, tài sản cần mà không có trong khung, hành động chồng nhau khó dựng…), mỗi điều một câu; không có thì [].

## LUẬT
- Chỉ dựa vào đầu vào ở trên; không viết cho shot ngoài beat, không thêm hay bỏ shot.
- Liền mạch: một khoá có trong end_state của shot trước và start_state của shot sau phải cùng giá trị. Luật này áp dụng giữa các shot trong beat, giữa shot liền trước beat và shot đầu beat, và giữa shot cuối beat và shot liền sau beat khi nó đã có trạng thái đầu. Chỉ để khác khi chuyển cảnh cố ý đặt lại điều đó (đổi khung, đổi cỡ cảnh); máy sẽ báo để Creator xem.
- Chuyển động theo ngôn ngữ chuyển động đã chốt và nhịp của beat; không dùng điều ngôn ngữ chuyển động bảo tránh. Mỗi hành động phải giúp người xem hiểu điều lời thoại đang nói; không thêm chuyển động cho có.
- Mọi hành động phải dựng được bằng code từ tài sản đã vẽ: chỉ dời, to nhỏ, xoay, hiện, mờ, biến dạng, hoặc đổi sang một trạng thái đã có của tài sản có trong khung.
- Các trường Creator đã sửa tay giữ nguyên giá trị đang có (chép lại đúng như trong chuyển động hiện có), trừ khi ghi chú của Creator yêu cầu đổi; các trường còn lại phải khớp với chúng (thời gian hành động và mốc lời thoại nằm trong thời lượng Creator đã đặt).
- Không viết các khoá action_id, beat_id, unit_id, frame_path, script_refs: máy tự cấp và tự chép từ storyboard.
- Viết description, purpose và technical_risks bằng tiếng Việt; mã shot, mã unit, mã câu, mã tài sản, tên bộ phận, state_id, khoá trạng thái, type và easing giữ nguyên dạng ASCII như đầu vào.

## ĐẦU RA
Trả về DUY NHẤT một khối ```json theo mẫu, không thêm chữ nào khác, không thêm hay bớt khoá. Mảng shots có đúng các shot của beat, mỗi shot một lần, theo thứ tự xem. Mẫu có một shot chuyển động và một shot tĩnh là shot cuối video; số shot, số hành động, số mốc và các khoá trạng thái của bạn theo dữ liệu, số 0 trong mẫu chỉ giữ chỗ. Số viết dạng số JSON (dấu chấm thập phân), không ghi đơn vị. Trong nội dung KHÔNG dùng dấu nháy kép thẳng ("): dùng dấu « » hoặc nháy đơn, và không xuống dòng giữa một ô. Trước khi trả, kiểm tra mọi dấu { và [ đều đã được đóng.
{"shots":[{"shot_id":"SH-001","is_static":false,"duration_seconds":0,"start_state":{"asset_position":"..."},"actions":[{"target_asset_id":"AST-...","type":"translate","description":"...","start_time_seconds":0,"end_time_seconds":0,"easing":"ease-in-out","part":"","to_state":""}],"end_state":{"asset_position":"..."},"narration_sync":[{"script_ref":"b1.1","sync_point_seconds":0,"purpose":"..."}],"transition_out":{"type":"cut","target_shot_id":"SH-002","duration_seconds":0,"sequence_ref":""},"technical_risks":[]},{"shot_id":"SH-002","is_static":true,"duration_seconds":0,"start_state":{"asset_position":"..."},"actions":[],"end_state":{"asset_position":"..."},"narration_sync":[],"transition_out":null,"technical_risks":[]}]}
````

Ghi chú cho seed (T5): trong Go, khối ` ```json ` viết như các seed bước 10–12 (`` ` + "```json" + ` ``). Hằng `motionSpecBeatVI` trong `domain/motion_prompt_seeds.go`, role `PromptRoleMotionSpecBeat = "motion_spec_beat"`, đăng ký cùng các prompt khác của visual-service.

## 4. Schema câu trả lời và những gì máy từ chối khi đọc

### 4.1 Schema

Đúng hình dạng reply ở contract ("Lượt AI theo beat") và `domain.MotionProposal`:

```json
{
  "shots": [
    {
      "shot_id": "SH-… (đúng tập shot của beat, mỗi shot một lần)",
      "is_static": "bool",
      "duration_seconds": "số ≥ 0 (máy kiểm > 0)",
      "start_state": {"snake_case_key": "chuỗi | số | bool"},
      "actions": [
        {
          "target_asset_id": "AST-…",
          "type": "translate | scale | rotate | fade_in | fade_out | deform | state_change",
          "description": "một câu",
          "start_time_seconds": "số ≥ 0",
          "end_time_seconds": "số ≥ 0",
          "easing": "linear | ease-in | ease-out | ease-in-out",
          "part": "tên bộ phận | \"\"",
          "to_state": "state_id khi state_change, \"\" với type khác"
        }
      ],
      "end_state": {"snake_case_key": "chuỗi | số | bool"},
      "narration_sync": [{"script_ref": "b{k}.{n}", "sync_point_seconds": "số ≥ 0", "purpose": "một câu"}],
      "transition_out": {"type": "cut | fade | dissolve", "target_shot_id": "SH-…", "duration_seconds": "0 với cut, > 0 với fade/dissolve", "sequence_ref": "VP-… | \"\""},
      "technical_risks": ["một câu"]
    }
  ]
}
```

`transition_out` là `null` ở shot cuối video. Không có khoá nào khác (`action_id`, `beat_id`, `unit_id`, `frame_path`, `script_refs` do máy ghi).

### 4.2 Từ chối cả câu trả lời (lượt `unreadable`, `502`, không ghi gì)

Theo contract và code T4 (`mergeBeat`, `MergeProposal`, `ValidateShotShape`); T5 đọc chặt bằng `strictDecode` (không nhận khoá lạ):

- khoá lạ ở bất kỳ cấp nào, sai kiểu;
- tập `shot_id` khác các shot của beat, thiếu hay trùng shot;
- action có `action_id`;
- `type`, `easing`, `transition_out.type` ngoài danh sách;
- số âm (`duration_seconds`, thời gian action, `sync_point_seconds`, thời lượng chuyển cảnh);
- `to_state` khác `""` ở type khác `state_change`; `state_change` thiếu `to_state`;
- action thiếu `target_asset_id`, mốc thiếu `script_ref`, `transition_out` thiếu `target_shot_id`;
- `cut` có thời lượng khác 0; `fade`/`dissolve` thời lượng 0;
- khoá trạng thái không khớp `^[a-z][a-z0-9_]*$`; giá trị trạng thái không phải chuỗi, số hay bool.

Mọi vi phạm khác (mục 5) không làm hỏng câu trả lời: bản xem trước giữ nó và máy kiểm của beat hiện ra để Creator sửa (design D5).

## 5. Luật kiểm mà prompt phòng trước

| Mã | Mức | Câu trong prompt phòng nó |
|---|---|---|
| `MS-DURATION-VALUE` | lỗi | duration_seconds "lớn hơn 0" |
| `MS-NARRATION-FIT` | lỗi | "Tổng thời lượng các shot của một unit không bao giờ nhỏ hơn narration_min_s" (cả khi Creator ghi chú đổi thời lượng) |
| `MS-DURATION` | cảnh báo | unit một shot "dài đúng planned_s"; unit nhiều shot "tổng … bằng planned_s"; chỉ lệch khi ghi chú yêu cầu. Tổng video khớp vì mọi unit khớp |
| `MS-TIME-RANGE` | lỗi | "start_time_seconds từ 0 trở lên và nhỏ hơn end_time_seconds; end_time_seconds không vượt duration_seconds"; state_change cũng có khoảng thời gian |
| `MS-STATIC` | lỗi | is_static true ⇒ actions []; false ⇒ ít nhất một hành động |
| `MS-ASSET-REF` | lỗi | target_asset_id "CHỈ lấy trong tài sản:trạng thái trong khung của CHÍNH shot này"; `{{assets}}` chỉ in tài sản của manifest có trong khung các shot của beat |
| `MS-ASSET-PART` | lỗi | part "trong bộ phận của chính tài sản đó"; tài sản không có bộ phận → "" |
| `MS-ASSET-STATE` | lỗi | to_state "CHỈ lấy trong trạng thái của chính tài sản đó"; không tự đặt state_id |
| `MS-SCRIPT-REF` | lỗi | script_ref "CHỈ lấy trong câu phủ của chính shot này"; `{{lines}}` in mã câu thật của script-final đã ghim |
| `MS-SYNC-RANGE` | lỗi | sync_point_seconds "NHỎ HƠN duration_seconds" |
| `MS-SYNC-ORDER` | lỗi | "Câu đứng trước trong lời thoại có mốc sớm hơn; không hai mốc cùng một giây"; "mỗi câu nhiều nhất một mốc" |
| `MS-TRANSITION` | lỗi | target_shot_id là shot liền sau (cả qua ranh giới beat nhờ `{{next_shot}}`); null ở shot cuối video; sequence_ref = unit kế tiếp khi khác unit, "" khi cùng unit; thời lượng chuyển cảnh không dài hơn shot |
| `MS-CONTINUITY` | cảnh báo | luật "Liền mạch", quy ước một điều một khoá dùng ở mọi shot, `{{prev_shot}}` và trạng thái đầu trong `{{next_shot}}` |
| `MS-COVERAGE` | lỗi | mỗi shot của beat một mục; shot nào cũng có actions hoặc is_static |

Không do prompt phòng: `MS-INPUT-STALE` (lượt AI bị chặn khi input cũ, `409 inputs_outdated`), `MS-BEAT-STALE` (áp dụng ghi hash input hiện tại của beat).

## 6. Ghi chú cho T5

1. **Hash của beat không phủ hết đầu vào của prompt.** `BeatHash` ([motion_inputs.go](/Users/hoangbaminhngoc/Documents/Project/ConceptFlow/.claude/worktrees/feature-cr-137-motion-planning/services/visual-service/internal/domain/motion_inputs.go)) gồm shot storyboard, `parts[].name` và `states[].state_id` của tài sản, câu của beat, item chuỗi hình, `pace` và thời lượng unit. Prompt còn đọc `motion_language` ngoài `pace` (nguyên tắc, chuyển cảnh ưa dùng, điều tránh…), `pivot` của bộ phận và mô tả của trạng thái. Sau "Dùng v{n}", một thay đổi chỉ ở những phần đó không làm beat `stale`. Không sai lệch giữa design, contract và code (design §4 định nghĩa hash đúng như code); chỉ là phạm vi phát hiện hẹp hơn đầu vào. Nếu muốn beat `stale` cả khi chúng đổi, thêm chúng vào `BeatHash` (sửa design §4 và contract).
2. **`action_id` rỗng.** Contract ghi "có `action_id` → 502"; `MergeProposal` chỉ từ chối `action_id` khác rỗng, nên `"action_id":""` lọt qua nếu T5 giải mã vào `MotionProposal`. Prompt bảo không viết khoá này; nếu muốn từ chối cả khoá rỗng, T5 giải mã action vào một kiểu không có trường `action_id` để `strictDecode` báo khoá lạ.
3. **`{{next_shot}}`** là biến cần thêm so với danh sách đầu vào ở contract ("Lượt AI theo beat"): nó cần để AI ghi đúng `transition_out` của shot cuối beat. Nó đọc bản nháp (trạng thái đầu của shot beat sau, nếu đã có), không vào hash.
