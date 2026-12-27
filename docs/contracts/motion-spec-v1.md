# motion-spec v1 (visual-service)

Hợp đồng của bước 13 "Thiết kế chuyển động" ở visual-service: tài liệu `motion-spec.json` (schema `"1.1"`), bảng `motion_spec_versions`, các route công khai (api-gateway → visual-service, tiền tố `/v1/projects/{id}/motion-spec`), route xuất file, route nội bộ đọc bản chốt và lượt AI theo beat. Thiết kế: [`cr-137-motion-planning-design.md`](../../aidlc-docs/construction/plans/cr-137-motion-planning-design.md). Mockup đã chốt: `flow-21-steps-ui-mockup.html`, màn bước 13. Lưu trữ: [ADR-0060](../../aidlc-docs/decisions/ADR-0060-versions-table-holds-draft.md). Tham số chuyển động viết ở bước này: [ADR-0071](../../aidlc-docs/decisions/ADR-0071-motion-params-written-at-step-13.md), thiết kế [`cr-149-motion-params-design.md`](../../aidlc-docs/construction/plans/cr-149-motion-params-design.md).

Thân JSON; lỗi `{"error":"<thông báo tiếng Việt>","code":"<mã>"}`, `code` có thể vắng.

## Input

Bước 13 chỉ chạy khi cả năm input đã chốt. Bản nháp ghim số phiên bản của từng input trong `input_refs`; mọi input đọc ở bản đã ghim, trừ kịch bản (xem "Giới hạn").

| Input | Bước | Nguồn | Phần dùng |
|---|---|---|---|
| `storyboard.json` | 11 | rendering, `GET /internal/v1/visual/{id}/storyboard` ([`storyboard-v1.md`](storyboard-v1.md)) | `shots[]` theo thứ tự: `shot_id`, `unit_id`, `beat_id`, `script_refs`, `frame_path`, `asset_refs[{asset_id, state}]`, `composition` (chủ thể, vật chính, vị trí, góc, `camera_view`), `on_screen_text[]`; `assets[]`: `asset_id`, `kind` |
| `asset-manifest.json` | 12 | `asset_manifest_versions` ([`asset-manifest-v1.md`](asset-manifest-v1.md)) | `assets[]`: `asset_id`, `kind`, `views`, `parts[{name}]`, `states[{state_id}]` |
| `visual-concept.json` | 8 | `visual_concept_versions` | `motion_language.pace` (vào hash của beat) |
| `visual-sequence.json` | 10 | `visual_sequence_versions` | `sequence[]` (vào hash của beat); `source_versions.visual_plan` |
| `script-final.json` | 7 | authoring-service `GET /internal/v1/authoring/{id}/script-versions/latest` | mã câu `b{k}.{n}` và thứ tự câu |

Kế hoạch hình (bước 9) không là input riêng: bước 13 đọc đúng bản `visual_plan` mà bản chốt chuỗi hình ghi trong `source_versions`, để lấy `duration.narration_min_s` và `duration.planned_s` của từng unit.

## Tài liệu `motion-spec.json` (schema `"1.1"`)

Dựng từ mẫu của Creator. Trường của mẫu giữ đúng tên và cấu trúc; trường ghi **mở rộng** là thêm ngoài mẫu, cần cho mockup hoặc máy kiểm.

Đầu tài liệu:

| Trường | Kiểu | Ý nghĩa |
|---|---|---|
| `schema_version` | chuỗi | `"1.1"`; bản chốt cũ giữ `"1.0"` (mục "Đọc bản 1.0") |
| `project_id` | chuỗi | id dự án |
| `document_id` | chuỗi | `motion-spec-v{version}` |
| `status` | chuỗi | `in_review` ở bản nháp, `locked` ở bản chốt |
| `shots` | mảng | mỗi shot của storyboard một mục, đúng thứ tự storyboard |
| `version` | số | **mở rộng**; số phiên bản, tăng từ 1 |
| `locked_at` | RFC 3339 hoặc `null` | **mở rộng**; lúc chốt |
| `source_versions` | object | **mở rộng**; `{storyboard, asset_manifest, visual_concept, visual_sequence, script, visual_plan}` |
| `timing` | object | **mở rộng**; xem dưới |
| `review` | object | **mở rộng**; `{reviewer:"creator", approved_at, comments[{code, shot_id, text}]}`; `comments` là cảnh báo còn lại lúc chốt |

`timing` (máy tính, không ai sửa): `total_duration_seconds` (tổng `duration_seconds` mọi shot), `total_planned_seconds` (tổng `planned_s` mọi unit), `units[]`: `{unit_id, beat_id, shot_ids[], narration_min_s, planned_s, duration_seconds}` (`duration_seconds` là tổng của các shot của unit).

Mỗi phần tử của `shots[]`:

| Trường | Kiểu | Ai ghi | Ý nghĩa |
|---|---|---|---|
| `shot_id` | chuỗi | máy | `SH-nnn` |
| `is_static` | bool | AI / Creator | shot tĩnh: không có `actions` |
| `duration_seconds` | số | AI / Creator | thời lượng shot, > 0. Unit chỉ có một shot: máy đề xuất sẵn `planned_s` của unit khi tạo shot |
| `start_state` | object phẳng | AI / Creator | khoá → giá trị (chuỗi, số, bool), ví dụ `{"astronaut_position":"far","black_hole_scale":1.0}`; khoá snake_case ascii |
| `actions` | mảng `Action` | AI / Creator | hành động theo thời gian; rỗng khi `is_static` |
| `end_state` | object phẳng | AI / Creator | như `start_state` |
| `narration_sync` | mảng | AI / Creator | `{script_ref, sync_point_seconds, purpose}`: câu `script_ref` (mã thật `b1.2`) bắt đầu đọc ở giây `sync_point_seconds` tính từ đầu shot; `purpose` là chữ |
| `transition_out` | object hoặc `null` | AI / Creator chọn `type`, `duration_seconds`; máy ghi `target_shot_id`, `sequence_ref` | `{type, target_shot_id}` cộng mở rộng `duration_seconds`, `sequence_ref`; `null` ở shot cuối video |
| `technical_risks` | mảng chuỗi | AI / Creator | rủi ro cho bước 14–16 |
| `extra_placements` | mảng `ExtraPlacement` | AI / Creator | **mở rộng**; tài sản có trong `asset_refs` của shot, bị action nhắm tới, mà khung storyboard không đặt (khung chỉ đặt chủ thể và vật chính); `[]` khi không có. Luật như bước 16 (mục "Tham số chuyển động") |
| `beat_id`, `unit_id`, `frame_path`, `script_refs` | | máy | **mở rộng**; chép từ storyboard đã ghim |

`Action`: `action_id` (`ACT-nnn`, máy cấp từ bộ đếm của dự án, không cấp lại), `target_asset_id`, `type` ∈ `translate, scale, rotate, fade_in, fade_out, deform, state_change`, `description`, `start_time_seconds`, `end_time_seconds` (giây từ đầu shot), `easing` ∈ `linear, ease-in, ease-out, ease-in-out`; **mở rộng**: `part` (bộ phận trong `parts[].name` của tài sản, `""` = cả tài sản), `to_state` (chỉ với `state_change`: `state_id` đích; loại khác là `""`), `params` (object tham số của action theo bảng của bước 16; `{}` = chưa có tham số; mục "Tham số chuyển động").

`transition_out`: `type` ∈ `cut, fade, dissolve`; `target_shot_id` là shot kế tiếp; **mở rộng** `duration_seconds` (`0` với `cut`, > 0 với `fade`/`dissolve`) và `sequence_ref` (khi shot kế tiếp thuộc unit khác: `unit_id` của unit đó; cùng unit: `""`). Máy tự ghi `target_shot_id` và `sequence_ref` theo thứ tự shot mỗi lần đọc hay lưu bản nháp (kể cả bản xem trước của AI), và bỏ `transition_out` của shot cuối; giá trị AI hay Creator gửi cho hai trường này bị ghi đè.

Ví dụ (dữ liệu minh hoạ):

```json
{"schema_version":"1.1","project_id":"black-hole-001","document_id":"motion-spec-v1","status":"in_review","version":1,"locked_at":null,
 "source_versions":{"storyboard":3,"asset_manifest":2,"visual_concept":1,"visual_sequence":2,"script":4,"visual_plan":2},
 "timing":{"total_duration_seconds":5.0,"total_planned_seconds":5.0,"units":[{"unit_id":"VP-001","beat_id":"b1","shot_ids":["SH-001"],"narration_min_s":4.2,"planned_s":5.0,"duration_seconds":5.0}]},
 "shots":[{"shot_id":"SH-001","beat_id":"b1","unit_id":"VP-001","frame_path":"storyboard/v3/SH-001.png","script_refs":["b1.1"],
   "is_static":false,"duration_seconds":5.0,"start_state":{"astronaut_position":"far","black_hole_scale":1.0},
   "actions":[{"action_id":"ACT-001","target_asset_id":"AST-ASTRONAUT-001","type":"translate","description":"Nhân vật di chuyển về phía hố đen.","start_time_seconds":0.0,"end_time_seconds":4.5,"easing":"linear","part":"","to_state":"","params":{"to_position":"center","arc":0}},
              {"action_id":"ACT-002","target_asset_id":"AST-LABEL-001","type":"fade_in","description":"Nhãn hiện ra.","start_time_seconds":3.0,"end_time_seconds":4.0,"easing":"ease-out","part":"","to_state":"","params":{"from_opacity":0,"to_opacity":1}}],
   "extra_placements":[{"asset_id":"AST-LABEL-001","position":"upper_right","angle":"","state":""}],
   "end_state":{"astronaut_position":"closer","black_hole_scale":1.3},
   "narration_sync":[{"script_ref":"b1.1","sync_point_seconds":0.5,"purpose":"Bắt đầu chuyển động tiếp cận."}],
   "transition_out":{"type":"cut","target_shot_id":"SH-002","duration_seconds":0,"sequence_ref":""},"technical_risks":[]}],
 "review":{"reviewer":"creator","approved_at":null,"comments":[]}}
```

## Tham số chuyển động

`actions[].params` và `shots[].extra_placements` theo đúng luật của timeline bước 16 ([`animation-production-v1.md`](animation-production-v1.md), mục "Tham số theo loại action"): cùng sân khấu 1280 × 720, cùng từ vựng vị trí, cùng khoá, khoảng và mặc định cho từng `type` và từng cột (cả tài sản `part = ""`, hay bộ phận). visual-service kiểm bằng cùng một hàm cho cả hai bước. Bước 16 chép hai trường này vào timeline của shot khi làm mới input.

- `params: {}` nghĩa là action chưa có tham số. Mọi loại action đều cần ít nhất một khoá, nên `{}` không bao giờ là bộ tham số hợp lệ.
- `ExtraPlacement` = `{asset_id, position | attach_to, angle, state}`: `asset_id` không trống; đúng một trong `position` (thuộc từ vựng khung, `upper_left` … `full`) và `attach_to`; `angle` là `""` (góc đầu) hoặc thuộc `views` của tài sản ở asset-manifest đang ghim; `state` là `""` (trạng thái của `asset_refs`, rồi trạng thái đầu) hoặc thuộc `states` của tài sản. Tài sản đặt thêm dựng ở hạng `support`. Vị trí đã có tài sản, hay tài sản không có trong `asset_refs`, không phải lỗi hình dạng mà là mục máy kiểm `MS-POSITION-TAKEN`. Mục đặt thêm có **đúng một** trong `position` và `attach_to` = `{asset_id, part, side}` (khoá lạ, hay `side` ngoài `on, above, below, left, right` → reply bị từ chối như lỗi hình dạng). `attach_to` gắn tài sản vào một tài sản khác của shot (khung, hoặc mục đặt thêm có `position`): `part` là bộ phận của đích (`""` = cả tài sản), `side` là chỗ tài sản gắn nằm so với đích. Tài sản gắn đi theo cả đích suốt shot (ma trận và độ mờ của đích), không theo cử động riêng của bộ phận. Đích không có trong shot, đích lại gắn vào tài sản khác (không nối chuỗi), hay `part` không có ở đích → `MS-ATTACH`. Bộ phận không vẽ ra lúc dựng → `MS-ATTACH-PART` (xem bảng máy kiểm). Quyết định: [ADR-0084](../../aidlc-docs/decisions/ADR-0084-shot-staging-measured-overlap-attach-and-no-own-background.md).
- Đổi `type` hay `part` của một action đã có (cùng `action_id`) mà gửi lại đúng `params` đang lưu thì `params` của action thành `{}`. Gửi `params` mới cùng lúc thì chúng được kiểm theo loại mới.

### Đọc bản 1.0

Bản chốt viết trước schema `"1.1"` giữ `schema_version: "1.0"` trong DB và không bị chuyển đổi. Khi đọc (màn, route nội bộ, xuất file, bước sau), mọi action có `params: {}` và mọi shot có `extra_placements: []`. `/unlock` từ một bản `"1.0"` tạo bản nháp `"1.1"` với hai trường rỗng như vậy. Action thiếu tham số được bước 16 điền bằng lượt AI theo shot như trước.

## Thời lượng

Bước 13 không tính tốc độ đọc. Nó dùng thẳng kết quả bước 9 theo unit: `narration_min_s` và `planned_s` của unit trong bản kế hoạch hình mà chuỗi hình đã chốt dựa vào. Không có ước lượng theo shot.

- Unit có đúng một shot: shot đó được đề xuất `duration_seconds = planned_s` khi máy tạo shot.
- Unit có nhiều shot: `duration_seconds` để `0` cho tới khi AI hoặc Creator đặt.
- Kiểm theo unit: tổng `duration_seconds` của các shot của unit ≥ `narration_min_s` (lỗi), so với `planned_s` (cảnh báo).

## Máy kiểm

Chạy mỗi lần đọc toàn màn và mỗi lần lưu. Lỗi chặn chốt; cảnh báo không chặn và được ghi vào `review.comments` khi chốt. Mỗi mục: `{code, level, shot_id, beat_id, unit_id, text}`; `level` ∈ `error`, `warning`. Số trong thông điệp viết kiểu Việt (dấu phẩy). Shot chưa được viết (không `actions`, không `is_static`, và beat của nó chưa có hash trong `input_refs.beats`) chỉ báo `MS-COVERAGE`. Shot đã viết (beat đã áp dụng AI hoặc Creator đã sửa) mà không `actions`, không `is_static` báo `MS-STATIC`.

| Mã | Mức | Luật | Thông điệp |
|---|---|---|---|
| `MS-INPUT-STALE` | lỗi | mỗi input đang ghim bằng bản chốt mới nhất | "{file} đã có v{m}, bước này đang dùng v{n}. Bấm “Dùng v{m}” rồi chạy lại phần bị ảnh hưởng." |
| `MS-BEAT-STALE` | lỗi | hash input của beat bằng hash lúc viết | "Beat {b} viết từ input cũ. Làm lại hoặc xác nhận vẫn hợp." |
| `MS-COVERAGE` | lỗi | mọi shot của storyboard có trong `shots` và có chuyển động; không shot thừa | "{shot} của storyboard v{n} chưa có chuyển động." / "{shot} không còn trong storyboard v{n}." |
| `MS-DURATION-VALUE` | lỗi | `duration_seconds` > 0 | "{shot} · thời lượng phải lớn hơn 0 s." |
| `MS-NARRATION-FIT` | lỗi | theo unit: tổng `duration_seconds` ≥ `narration_min_s` | "{unit} · các shot dài {d} s, ngắn hơn lời đọc tối thiểu {n} s." |
| `MS-TIME-RANGE` | lỗi | mọi action: `start_time_seconds` < `end_time_seconds` ≤ `duration_seconds` | "{shot} · {act} kết thúc {e} s, vượt thời lượng {d} s." / "{shot} · {act} bắt đầu {s} s, không trước lúc kết thúc {e} s." |
| `MS-STATIC` | lỗi | `is_static` ⇒ không action; không tĩnh ⇒ ít nhất một action | "{shot} · shot tĩnh không được có hành động." / "{shot} · chưa có hành động; đánh dấu shot tĩnh nếu cố ý." |
| `MS-ASSET-REF` | lỗi | `target_asset_id` có trong asset-manifest và trong `asset_refs` của shot ở storyboard | "{shot} · {act} dùng {asset}, không có trong asset-manifest v{n}." / "{shot} · {act} dùng {asset}, không có trong shot ở storyboard v{n}. Bấm “Sửa” để đổi sang asset của shot hoặc bỏ hành động này." |
| `MS-ASSET-PART` | lỗi | `part` khác `""` có trong `parts[].name` | "{shot} · {act} cử động bộ phận “{part}”, {asset} không có bộ phận này." |
| `MS-ASSET-STATE` | lỗi | `to_state` của `state_change` có trong `states` của tài sản | "{shot} · {act} “{state}” không có trong state của {asset}." |
| `MS-SCRIPT-REF` | lỗi | `script_ref` có trong script-final và thuộc `script_refs` của shot | "{shot} · {line} không có trong script-final v{n}." / "{shot} · {line} không thuộc lời đọc của shot ({script_refs})." |
| `MS-SYNC-RANGE` | lỗi | `sync_point_seconds` < `duration_seconds` | "{shot} · mốc {line} @ {t} s nằm ngoài thời lượng {d} s." |
| `MS-SYNC-ORDER` | lỗi | mốc theo thời gian tăng dần đúng thứ tự câu | "{shot} · {line2} @ {t2} s đứng trước {line1} @ {t1} s, sai thứ tự lời đọc." |
| `MS-TRANSITION` | lỗi | shot không cuối có `transition_out`; `duration_seconds` của chuyển cảnh ≤ của shot (đích và `sequence_ref` do máy ghi, không kiểm) | "{shot} · thiếu chuyển cảnh sang {y}. Bấm “Sửa” để chọn kiểu chuyển cảnh." / "{shot} · chuyển cảnh {t} s dài hơn shot {d} s." |
| `MS-PARAMS` | lỗi | action không có tham số do AI viết sai (mục trong `param_issues`, xem "Lượt AI theo beat") | "{shot} · {act} ({type}): AI ghi tham số sai ({lý do}), chưa có tham số. Sửa tay hoặc bấm “AI sửa shot”." |
| `MS-UNSUPPORTED` | lỗi | bộ dựng làm được action: không nhắm nền (backdrop); `state_change` không nhắm bộ phận | "{shot} · {act}: bộ dựng chưa làm được hành động trên nền {asset}. Đổi đích hoặc bỏ hành động." / "{shot} · {act}: bộ dựng chưa đổi trạng thái riêng một bộ phận (“{part}”). Đổi sang cả tài sản hoặc bỏ hành động." |
| `MS-OVERLAP` | lỗi | hai action không cùng đổi một thuộc tính của cùng (tài sản, bộ phận) trong thời gian chồng nhau | "{shot} · {act1} và {act2} cùng đổi {thuộc tính} của {asset}{ / “{part}”} trong {s}–{e} s." |
| `MS-PLACEMENT` | lỗi | đích của action (không phải nền) có trong khung hoặc trong `extra_placements`; chỉ xét shot mà mọi action đã có tham số | "{shot} · {act} dùng {asset}, khung storyboard không đặt tài sản này. Thêm chỗ đặt cho nó, hoặc đặt nó vào bố cục ở bước 11." |
| `MS-POSITION-TAKEN` | lỗi | vị trí đặt thêm chưa có tài sản; tài sản đặt thêm có trong `asset_refs` của shot; chỉ xét shot mà mọi action đã có tham số | "{shot} · {asset} đặt ở “{position}”, vị trí này đã có {asset2}." / "{shot} · {asset} không có trong shot ở storyboard v{n}." |
| `MS-ATTACH` | lỗi | `attach_to` có đích trong shot (khung hoặc đặt thêm có `position`), đích không gắn vào tài sản khác, `part` = `""` hoặc có trong bộ phận của đích (tài sản `human`: trong danh sách từ bộ phận của người) | "{shot} · {asset} gắn vào {target}, nhưng shot không đặt {target}. Gắn vào tài sản có trong khung, hoặc đặt nó vào một vị trí." / "{shot} · {asset} gắn vào {target}, mà {target} cũng đang gắn vào tài sản khác. Gắn thẳng vào tài sản được đặt trong khung." / "{shot} · {asset} gắn vào bộ phận “{part}” của {target}, nhưng {target} không có bộ phận này. Chọn một bộ phận của nó hoặc để trống để gắn vào cả tài sản." |
| `MS-ATTACH-PART` | lỗi | lượt dựng shot (`param_issues` khoá `build:<shot_id>`, còn hợp lệ khi hash shot khớp) báo bộ phận của đích không vẽ ra | thông điệp tiếng Việt nêu tài sản gắn, đích và bộ phận |
| `MS-PLACEMENT-OVERLAP` | lỗi | cùng lượt dựng: mục đặt thêm không gắn (`position`) che tài sản khác ở đầu shot quá 0,25 (cặp: phần giao chia cho hộp nhỏ hơn; tổng: phần hộp của nó bị các tài sản khác che). Chỉ ghi từ lượt AI và dán áp dụng; sửa tay không gọi rendering, bước 16 vẫn bắt | thông điệp tiếng Việt nêu hai tài sản và tỷ lệ che |
| `MS-DURATION` | cảnh báo | theo unit và tổng: tổng `duration_seconds` khác `planned_s` từ 0,1 s | "{unit} · các shot dài {a} s, kế hoạch hình {b} s." / "Tổng {a} s, kế hoạch hình {b} s (lệch {p} %)." |
| `MS-CONTINUITY` | cảnh báo | khoá có ở `end_state` của shot và `start_state` của shot kế tiếp nhưng khác giá trị | "{shot1} → {shot2} · {key} kết thúc ở “{v1}” nhưng bắt đầu ở “{v2}”." |
| `MS-PARAMS` | cảnh báo | action của shot không tĩnh có `params: {}` mà không có mục trong `param_issues` (thêm tay, đổi loại hay bộ phận, bản mở lại từ `"1.0"`) | "{shot} · {act} ({type}) chưa có tham số; bước 16 sẽ cần AI hoặc Creator điền." |
| `MS-OUT-OF-FRAME` | cảnh báo | tâm tài sản sau `translate` cả tài sản nằm trong sân khấu (trừ đích `off_*`); chỉ xét shot mà mọi action đã có tham số | "{shot} · {act}: tâm {asset} kết thúc ngoài khung ({x}, {y})." |
| `MS-STATE-SAME` | cảnh báo | `to_state` khác trạng thái tài sản lúc action bắt đầu (trạng thái của khung, của `extra_placements`, của `asset_refs`, rồi trạng thái đầu ở asset-manifest) | "{shot} · {act} đổi {asset} sang “{state}”, nhưng nó đang ở trạng thái này." |

`MS-UNSUPPORTED`, `MS-OVERLAP`, `MS-PLACEMENT`, `MS-POSITION-TAKEN`, `MS-OUT-OF-FRAME`, `MS-STATE-SAME` là các luật `AN-UNSUPPORTED`, `AN-OVERLAP`, `AN-PLACEMENT`, `AN-POSITION-TAKEN`, `AN-OUT-OF-FRAME`, `AN-STATE-SAME` của bước 16, cùng code và cùng mức; chỉ chữ hướng dẫn sửa khác. Bố cục đầu shot là bố cục khung storyboard đã ghim, như bước 16. Ba luật đặt chỗ và ra khung chỉ xét shot đủ tham số, để shot của bản mở lại từ `"1.0"` (chưa có `extra_placements`) đi bước 16 như trước.

**Không kiểm được trên trạng thái phẳng.** `start_state`/`end_state` là khoá → giá trị tự do, không mang mã tài sản hay `state_id`. Vì vậy không có luật đối chiếu state của trạng thái đầu/cuối với asset-manifest, và không có luật so trạng thái đầu shot với state mà khung storyboard đã vẽ (`asset_refs[].state`). `MS-ASSET-STATE` chỉ kiểm `to_state` của action `state_change`. `MS-CONTINUITY` chỉ so giá trị của cùng một khoá, không biết nghĩa của khoá.

**Giới hạn của `MS-SCRIPT-REF`.** authoring-service chỉ trả bản kịch bản chốt mới nhất. Khi bản nháp ghim một bản kịch bản cũ hơn, máy kiểm mã câu theo bản mới nhất; lúc đó `MS-INPUT-STALE` đã báo lỗi và chặn chạy AI và chốt cho tới khi "Dùng bản mới".

Sai hình dạng (khoá lạ, sai kiểu, giá trị ngoài danh sách, `to_state` ở loại khác `state_change`, `state_change` thiếu `to_state`, số âm, `cut` có thời lượng, `fade`/`dissolve` không thời lượng, khoá trạng thái không snake_case, giá trị trạng thái không phải chuỗi/số/bool, `params` khác `{}` sai bảng tham số, `extra_placements` sai luật hình dạng) không là mục máy kiểm: `PUT` trả `400`, reply AI bị từ chối. Ngoại lệ duy nhất là `params` trong reply AI: xem "Lượt AI theo beat".

Điều kiện chốt (`blockers[]`): có bản nháp; đủ 5 input đã chốt; không lỗi máy kiểm; không beat nào đang chạy AI; khác bản chốt trước.

## Bảng `motion_spec_versions` (visual-db)

| Cột | Kiểu | Ý nghĩa |
|---|---|---|
| `project_id`, `version` | `TEXT`, `INTEGER` | khoá chính |
| `status` | `TEXT` | `draft` hoặc `locked` |
| `doc` | `JSONB` | tài liệu `motion-spec.json` |
| `input_refs` | `JSONB` | `{storyboard, asset_manifest, visual_concept, visual_sequence, script, visual_plan, beats:{"b1":{hash, written_at}}}` |
| `creator_fields` | `JSONB` | đường dẫn trường Creator đã sửa (`SH-001.duration_seconds`) |
| `next_action_seq` | `INTEGER` | số `ACT-nnn` kế tiếp |
| `param_issues` | `JSONB` | `{"ACT-012": "<lý do>"}`: action mà AI ghi `params` sai, lý do bằng chữ; mặc định `{}`. Mỗi lần ghi bản nháp bỏ mục có action không còn hoặc đã có `params` khác `{}`. `/unlock` tạo `{}` |
| `revision` | `INTEGER` | tăng mỗi lần ghi bản nháp |
| `note` | `TEXT` | ghi chú lúc chốt |
| `created_at`, `updated_at`, `locked_at` | `TIMESTAMPTZ` | `locked_at` NULL ở bản nháp |
| `locked_by` | `TEXT` | `creator` |

Chỉ mục duy nhất một phần `(project_id) WHERE status = 'draft'`: tối đa một bản nháp. Dòng `locked` không sửa. Cột `project_visual.motion_model` (`''` = mặc định của bước `visual_motion`). Xoá dự án xoá mọi dòng của dự án.

## Route công khai (`/v1/projects/{id}/motion-spec`)

Mọi route ghi trả toàn màn như `GET /`.

| Method | Đường dẫn | Thân | Thành công | Lỗi |
|---|---|---|---|---|
| GET | `/` | — | `200` toàn màn | `502` rendering/authoring không trả lời |
| GET | `/inputs/impact` | — | `200 {changes:[{input, from, to}], beats:[beat_id], shots_added[], shots_removed[], units_retimed:[{unit_id, from_planned_s, to_planned_s, from_narration_min_s, to_narration_min_s}]}` | `409 motion_no_draft` |
| POST | `/inputs/refresh` | — | `200`; không có bản nào thì tạo bản nháp v1; ghim mọi input vào bản chốt mới nhất, thêm/bỏ shot theo storyboard, chép lại trường máy; dữ liệu AI/Creator giữ | `409 inputs_missing`, `motion_locked` |
| PUT | `/model` | `{model}` | `200`; `''` = mặc định của bước | `400` model lạ |
| POST | `/beats/{beat}/generate` | `{note}` | `200`; lượt AI của beat (chạy qua `/visual/ai-runs`: xem trước rồi áp dụng) | `404` beat lạ; `409 inputs_missing`, `inputs_outdated`, `motion_locked`, `motion_no_draft`, `unit_running`, `shot_changed_since_preview`, `run_cancelled`; `502` |
| POST | `/beats/{beat}/confirm` | — | `200`; beat lấy hash hiện tại | `404` beat lạ; `409 beat_has_no_motion`, `motion_locked`, `motion_no_draft` |
| PUT | `/shots/{shot}` | `{fields:{<trường>: <giá trị>}}` | `200`; trường gửi lên thay toàn bộ và thành của Creator; action không có `action_id` được cấp số; `params` khác `{}` kiểm theo bảng tham số, đổi `type`/`part` mà giữ `params` cũ thì `params` thành `{}` | `404`; `400` sai hình dạng (kể cả `params`, `extra_placements`); `409 motion_locked`, `motion_no_draft`, `unit_running`, `draft_changed` |
| POST | `/lock` | `{note}` | `200` | `409 checks_failed` (kèm `blockers[]`), `nothing_changed`, `motion_no_draft` |
| POST | `/unlock` | — | `200`; bản nháp `version + 1` chép từ bản chốt mới nhất | `409 motion_draft_exists`, `motion_not_locked` |
| GET | `/versions/{n}` | — | `200 {version, status, note, locked_at, input_refs, document}` | `400`; `404` |

Trường sửa được của shot: `duration_seconds, is_static, start_state, actions, end_state, narration_sync, transition_out, technical_risks, extra_placements`. `params` nằm trong `actions`: sửa tham số là gửi lại `actions` (đường dẫn Creator `SH-001.actions`).

Toàn màn (`GET /`): `inputs[]` (`{input, file, step, version, latest_version, state}`; `state` ∈ `locked`, `missing`, `stale`), `can_run`, `run_blocker`, `status` (`empty`, `draft`, `locked`), `version`, `revision`, `beats[]` (`{beat_id, state, shots[]}`; `state` ∈ `empty`, `applied`, `stale`, `running`; shot = phần tử `shots[]` cộng `creator_fields[]`, `checks[]`, `shot_asset_ids[]` (asset của shot trong storyboard đang ghim; rỗng ở bản đã chốt chỉ xem)), `timing`, `checks[]`, `error_count`, `warning_count`, `blockers[]`, `can_lock`, `locked_version`, `locked_at`, `versions[]`. `model` (`''` = mặc định của bước `visual_motion`), `default_model`, `models[]`.

### Xuất file

`GET /v1/projects/{id}/documents/motion-spec.json`: bản chốt mới nhất, `Content-Disposition: attachment; filename="motion-spec.json"`; `?version={n}` bản chốt `n`; `?draft=true` bản nháp hiện tại. `404` khi không có.

## Lượt AI theo beat

- Vai `motion_spec_beat`, bước kênh `visual_motion`, qua `/v1/projects/{id}/visual/ai-runs` ([`ai-runs-v1.md`](ai-runs-v1.md)); cờ đang chạy `{scope: "motion", key: beat_id}`. Route `POST /beats/{beat}/generate` `{note}`.
- Prompt nhận sân khấu, từ vựng vị trí và bảng tham số (`{{stage}}`, `{{positions}}`, `{{param_table}}`, cùng chữ với vai `shot_timeline` của bước 16), các shot của beat (kèm vị trí còn trống của khung), tài sản (parts, states), `narration_min_s`/`planned_s` của các unit trong beat, đề xuất `duration_seconds` của shot một-shot-một-unit, chuyển động đã lưu của shot cuối beat trước (kèm `params` cuối), shot đầu beat sau (`{{next_shot}}`: mã, unit, chuyển cảnh của chuỗi hình, trạng thái đầu nếu đã có; beat cuối video thì không có), trường Creator đã sửa, ghi chú.
- Reply: `{"shots":[{shot_id, is_static, duration_seconds, start_state, actions:[{target_asset_id, type, description, start_time_seconds, end_time_seconds, easing, part, to_state, params}], end_state, narration_sync, transition_out, technical_risks, extra_placements:[{asset_id, position, angle, state}]}]}`. Khoá lạ ở bất kỳ cấp nào ngoài nội dung của `params`, có khoá `action_id` (kể cả rỗng), tập `shot_id` khác các shot của beat, sai hình dạng (kể cả `extra_placements`) → `502`, không ghi. Vi phạm luật máy kiểm giữ lại và hiện ở máy kiểm.
- `params` của từng action đọc riêng: thiếu khoá, `null`, không phải object, `{}`, khoá lạ, sai kiểu hay ngoài khoảng của bảng tham số (theo `type` và `part` của chính action) **không** làm hỏng reply. Action đó nhận `params: {}`, lý do (ví dụ "to_scale = 12 ngoài khoảng [0,05; 8]", "AI không ghi params") vào `param_issues` khi áp dụng, và máy kiểm báo `MS-PARAMS` mức lỗi, chặn chốt tới khi sửa tay hay chạy "AI sửa shot".
- Ghép: trường trong `creator_fields` giữ (`params` đi theo `actions`); action AI viết nhận `ACT-nnn` mới. Xem trước `{beat_id, shots, checks, creator_kept, param_issues, stills, revision}`; `param_issues` như cột cùng tên, chỉ của các shot trong xem trước. Áp dụng ghi các shot, `param_issues` và hash beat; `revision` đã đổi sau xem trước → `409 shot_changed_since_preview`.

### Ảnh khung cuối trong xem trước

`stills` có một mục cho mỗi shot của `shots`, đúng thứ tự: `{shot_id, first_png_base64, still_png_base64}` hoặc `{shot_id, render_errors:[{code, action_id, text}]}` (không bao giờ cả hai, không chuỗi rỗng). `first_png_base64` là khung ở giây 0, `still_png_base64` là khung cuối.

- Shot có action `params: {}` → `render_errors` `code: "params_missing"` mỗi action thiếu, do visual-service ghi, không gọi rendering. Dự án chưa có kit tham chiếu (bước 8) → một mục `code: "kit_missing"`, không gọi rendering.
- Shot còn lại (kể cả shot tĩnh) → visual-service gọi rendering `POST /internal/v1/projects/{id}/animation/timeline-check` ([`animation-production-v1.md`](animation-production-v1.md)), từng shot một, hai lần: `still_at_seconds = 0` (khung đầu, `first_png_base64`) rồi `still_at_seconds = duration_seconds` (khung cuối, `still_png_base64`); khung cuối chỉ được hỏi khi khung đầu đã dựng được. Payload dựng bằng cùng bộ dựng với bước 16 từ shot của bản xem trước (`params` của action, `extra_placements`), khung storyboard và ngôn ngữ hình ảnh đang ghim, kit hiện tại; mục `assets[]` là `{asset_id, name, version: 0, source: "storyboard"}` (code tài sản hiện tại ở bước 11), vì bước 15 chưa có file. `errors[]` rỗng → `still_png_base64` (PNG 1280×720 của khung cuối); `errors[]` khác rỗng → `render_errors` đúng như rendering trả. `render_errors` không chặn áp dụng.
- Rendering không trả lời, trả mã khác `200`, hay không lỗi mà ảnh rỗng → cả lượt `502` ("rendering không dựng được ảnh khung cuối của {shot}: …"), không có bản xem trước.
- Áp dụng không gọi `timeline-check` lại và không lưu ảnh.

## Lượt AI sửa một shot

- Route `POST /shots/{shot}/fix` `{note}`, cùng vai `motion_spec_beat`, bước kênh `visual_motion`, chạy qua `/visual/ai-runs`; cờ đang chạy là beat của shot.
- Ghi chú gửi vào prompt do server ghép: mã shot cần sửa, các lỗi máy kiểm (mức `error`) của shot, tài sản của shot trong storyboard, ghi chú của Creator nếu có.
- Chỉ ghép shot được sửa; đề xuất của shot khác trong reply bị bỏ qua. Reply thiếu shot đó → `502`, không ghi. Hash của beat không đổi.
- Lượt sửa ghi đè được mọi trường của shot, kể cả trường trong `creator_fields` (prompt không liệt kê các trường đó của shot). Trường Creator bị đổi giá trị thì bỏ khỏi `creator_fields`; trường không đổi và trường của shot khác giữ nguyên.
- Reply đọc như lượt theo beat, kể cả `params`, `extra_placements` và luật đọc riêng của `params`. Áp dụng bỏ mục `param_issues` cũ của shot rồi ghi mục mới.
- Xem trước (kể cả `stills`) và áp dụng như lượt theo beat, `shots[]` chỉ có shot được sửa; `creator_kept` rỗng, `creator_replaced` (`{shot_id: [trường]}`) là các trường Creator sẽ bị thay.
- `404` shot lạ; `409 shot_has_no_errors` khi shot không còn lỗi, và các mã `409` của lượt theo beat.

## Route nội bộ

`GET /internal/v1/visual/{project_id}/motion-spec`: tài liệu chốt mới nhất; `?version={n}`. `404` khi chưa chốt. Bước sau (14 cũng ở visual-service) biết motion-spec đã đổi bằng cách so `input_refs` với bản chốt mới nhất; không có event.

## Bảng mã lỗi HTTP

| HTTP | `code` | Khi nào |
|---|---|---|
| `400` | — | thân hỏng; trường lạ; sai hình dạng (kể cả `params`, `extra_placements`); số phiên bản sai |
| `404` | — | beat, shot hay phiên bản lạ; chưa chốt (route nội bộ, xuất file) |
| `409` | `inputs_missing` | một input chưa chốt; thông báo nêu file và bước (ví dụ "asset-manifest.json chưa chốt ở bước 12") |
| `409` | `shot_has_no_errors` | gọi AI sửa một shot không còn lỗi máy kiểm |
| `409` | `inputs_outdated` | input có bản chốt mới hơn bản đang ghim (chặn chạy AI; chốt bị chặn qua `MS-INPUT-STALE`) |
| `409` | `motion_locked` | sửa khi không có bản nháp mà đã có bản chốt |
| `409` | `motion_no_draft` | chưa có bản nháp nào |
| `409` | `motion_draft_exists`, `motion_not_locked` | mở khoá sai lúc |
| `409` | `beat_has_no_motion` | xác nhận beat chưa có chuyển động |
| `409` | `unit_running` | beat đang có lượt AI chạy |
| `409` | `draft_changed` | bản nháp vừa được ghi ở request khác |
| `409` | `shot_changed_since_preview` | áp dụng lượt AI khi shot đã đổi |
| `409` | `checks_failed` | chốt khi còn lỗi |
| `409` | `nothing_changed` | chốt không khác bản chốt trước |
| `502` | — | AI trả lời không dùng được (`params` sai không phải lý do: xem "Lượt AI theo beat"); rendering không dựng được ảnh khung cuối khi xem trước; rendering, authoring-service hay llm-service không trả lời |

Xoá dự án (`DELETE /internal/v1/visual/{id}`) xoá mọi dòng `motion_spec_versions` của dự án.
