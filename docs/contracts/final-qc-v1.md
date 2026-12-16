# final-qc v1 (visual-service + orchestrator + video-assembly)

Hợp đồng của bước 20 "QC cuối". Gồm:

- tài liệu `final-qc.json` (schema `"1.0"`), bảng `final_qc_versions` và nhật ký đo `final_qc_measures` ở visual-service;
- route công khai (api-gateway → visual-service, tiền tố `/v1/projects/{id}/final-qc`), route xuất file (`final-qc.json`, `final-qc-report.md`), route nội bộ đọc bản chốt;
- đường đo video cuối: visual-service → orchestrator → video-assembly (`measure_final_video`) → orchestrator → visual-service;
- lượt AI đối chiếu nội dung, vai `final_qc_content`, bước kênh `visual_final_qc`;
- luật mở bước 21.

Thiết kế: [`cr-145-final-qc-design.md`](../../aidlc-docs/construction/plans/cr-145-final-qc-design.md). Mockup: `cr-145-final-qc-ui-mockup.html` (14 mục, 12 claim, −14 LUFS ± 1, 20–30 s, 1080p 30 fps trong mockup là minh hoạ; contract này là bản đúng). Quyết định: [ADR-0067](../../aidlc-docs/decisions/ADR-0067-final-qc-deterministic-gate-measured-by-video-assembly.md), Creator quyết định gate theo [ADR-0073](../../aidlc-docs/decisions/ADR-0073-final-qc-creator-decides-the-gate.md); chủ tài liệu theo [ADR-0063](../../aidlc-docs/decisions/ADR-0063-visual-service-owns-steps-16-21-and-deterministic-shot-builder.md); lưu trữ theo [ADR-0060](../../aidlc-docs/decisions/ADR-0060-versions-table-holds-draft.md); đường thực thi theo [ADR-0061](../../aidlc-docs/decisions/ADR-0061-animatic-video-built-by-video-assembly.md), [ADR-0065](../../aidlc-docs/decisions/ADR-0065-picture-lock-from-approved-shots-built-by-video-assembly.md), [ADR-0066](../../aidlc-docs/decisions/ADR-0066-sound-mix-from-picture-lock-and-licensed-audio-library.md); số đo thô và luật ở visual-service theo [ADR-0064](../../aidlc-docs/decisions/ADR-0064-shot-review-measured-evidence-and-fix-via-step-16.md).

AI **chỉ gợi ý** (claim khoa học so với research-dossier, câu hỏi trung tâm có được trả lời); AI **không tick** mục nào và **không đọc ảnh/video** (chỉ chữ/JSON). Quyền sử dụng asset hình (sổ quyền) **chưa làm**; chỉ giấy phép audio đã chụp trong bản chốt sound-mix được kiểm. Thân và trả về là JSON; lỗi `{"error":"<thông báo tiếng Việt>","code":"<mã>"}`, `code` có thể vắng. Không có event hay outbox của tài liệu (ADR-0060); chỉ lệnh/sự kiện thực thi `measure_final_video` đi qua RabbitMQ.

Mọi ngưỡng ghi "đề xuất" **chưa đo trên video thật**; chúng là biến môi trường của visual-service (`FINAL_QC_*`), siết hay nới sau khi đo.

## Input

| Input | Bước | Nguồn | Phần dùng |
|---|---|---|---|
| `sound-mix.json` | 19 | `sound_mix_versions` bản chốt mới nhất (cùng DB; nội bộ `GET /internal/v1/visual/{id}/sound-mix`, [`sound-mix-v1.md`](sound-mix-v1.md)) | `video_with_final_audio_path` (input mẫu "video hình + tiếng hoàn chỉnh"), `audio_tracks[].license_ref`, `audio_tracks[].license` (ảnh chụp giấy phép), `measurements.clarity[]`, `mix_settings`, `source_versions` |
| `edit-manifest.json` | 18 | `edit_manifest_versions`, **đúng bản sound-mix ghim** (cùng DB) | `narration.script_version`, `narration.lines[]` (mã câu, `start_seconds`), `timeline.clips[]` (`shot_id`, `record_in/out_seconds`, `transition_out`), `render_settings` |
| kịch bản chốt (creative brief, research-dossier, câu chuyện, lời đọc) | 2, 3, 4, 7 | authoring `GET /internal/v1/authoring/{id}/script-versions/latest` ([`script-lock-v1.md`](script-lock-v1.md)); chỉ dùng khi bản mới nhất = bản chuỗi ghim | phần `brief` (`learning_objectives`, `avoid`, `duration_seconds`), `facts` (dữ kiện đang giữ: `ID`, `claim_vi`, `type`, `note`, cộng trường nguồn có trong `content`), `story` (`question` = câu hỏi trung tâm, `payoff` = câu trả lời cốt lõi), `order`, `script:{key}` (`lines[{id, text, facts}]`) |
| platform-spec | — | orchestrator `GET /internal/v1/projects/{id}` (khoá JSON viết hoa kiểu Go vì `domain.Project` không có thẻ `json`: `RenderQuality`, `VideoOutputMode`, `VideoFormatID`, `VideoFormatVersion`) và `GET /internal/v1/formats/{format_id}?version={v}` (`id`, `name`, `version`, `min_seconds`, `max_seconds`) | mục `platform_spec` dưới |

Research-dossier không có phiên bản riêng: dữ kiện là phần `facts` của kịch bản chốt (bản ghim theo chuỗi). Bước Nghiên cứu bị bỏ qua (`facts` rỗng) thì AI vẫn chạy và mọi claim có `verdict: "unsupported"`; máy báo `FQ-RESEARCH-SKIPPED`.

Bản nháp ghim `input_refs = {sound_mix, edit_manifest, shot_review, animation_production, motion_spec, script, platform_spec}`. Chỉ `sound_mix` là bản tự chọn; các số khác chép từ `source_versions` của sound-mix ghim; `platform_spec` là băm của mục `platform_spec` lúc ghim.

### `platform_spec`

Máy dựng mỗi lần đọc toàn màn, không ai sửa ở bước này (đổi ở Cài đặt dự án; ngưỡng âm thanh là biến môi trường):

| Trường | Nguồn | Giá trị |
|---|---|---|
| `platform` | cố định | `"youtube"` (publisher hiện chỉ đăng YouTube) |
| `render_quality` | orchestrator `RenderQuality` | `480p15`, `720p30`, `1080p60`, `4k60` |
| `width`, `height`, `fps` | bảng của `animation-production-v1.md` §`render_settings` (cùng bảng `QUALITY_FRAME_SIZE`/`QUALITY_FRAME_RATE` của video-assembly) | ví dụ 1920 × 1080, 60 |
| `output_mode` | orchestrator `VideoOutputMode` | `long` (bước 16 chỉ dựng `long`) |
| `container`, `video_codec`, `pix_fmt`, `audio_codec`, `audio_sample_rate`, `faststart` | cố định theo đường dựng bước 18–19 | `mp4`, `h264`, `yuv420p`, `aac`, `48000`, `true` |
| `format_id`, `format_version`, `format_name`, `min_seconds`, `max_seconds` | orchestrator `VideoFormatID`, `VideoFormatVersion` (`0` = mới nhất; `""` = định dạng mặc định), `GET /internal/v1/formats/…` | khoảng thời lượng của định dạng video |
| `loudness_target_lufs`, `loudness_tolerance_lu` | `FINAL_QC_LOUDNESS_TARGET_LUFS` (đề xuất −14), `FINAL_QC_LOUDNESS_TOLERANCE_LU` (đề xuất 1,5) | cùng mặc định `QC_LOUDNESS_TARGET_LUFS`/`QC_LOUDNESS_TOLERANCE_LU` của video-assembly; chưa đo |
| `true_peak_max_dbtp` | `FINAL_QC_TRUE_PEAK_MAX_DBTP` (đề xuất −1,0) | cùng mặc định `true_peak_max_dbtp` của sound-mix; chưa đo trên aac |

Giá trị lạ (`RenderQuality` ngoài bảng, định dạng không có) → bước không đo được (`502`, "orchestrator trả cài đặt dự án lạ"). Bitrate **không** có trong platform-spec v1 (không có nguồn chuẩn trong hệ thống); video-assembly vẫn đo để hiển thị.

### Cổng vào

Bước 20 chạy khi có bản chốt `sound-mix`. Không có → `409 inputs_missing` ("sound-mix.json chưa chốt ở bước 19"), ô input hiện "Chưa chạy được" kèm nút "Mở bước 19". Nút AI, nút Đo và mọi ô tick bị khoá.

### Phát hiện input đã đổi

- sound-mix có bản chốt mới hơn bản ghim → ô `stale`, `FQ-INPUT-STALE`, nút "Dùng v{m}" (`POST /inputs/refresh`). Refresh: ghim bản mới và chuỗi của nó, gửi lượt đo mới, mọi mục Creator/AI về `pending` (ghi chú giữ), issue `accepted` về `open` (ghi chú giữ), issue máy được tính lại sau khi đo; gợi ý AI giữ nhưng thành `FQ-AI-STALE` nếu `input_hash` khác.
- edit-manifest, shot-review, animation-production, motion-spec hay kịch bản có bản chốt mới hơn bản mà sound-mix ghim → `FQ-CHAIN`, nút "Mở bước {n}".
- platform-spec hiện tại khác bản ghim (Creator đổi chất lượng render hay định dạng) → `FQ-SPEC-STALE`, nút "Dùng thông số mới" (`POST /inputs/refresh`, không cần đo lại vì số đo là thô).
- Lượt đo mới nhất không phải của `video_path` đang ghim → `FQ-MEASURE-STALE`.

## Tài liệu `final-qc.json` (schema `"1.0"`)

Mẫu Creator (mục 21 "Final quality control"): input "video hình + tiếng hoàn chỉnh, creative brief, QC checklist"; output `final-qc-report.md` gồm bốn nhóm `Content`, `Picture`, `Audio`, `Technical`, mỗi mục một dòng `- [x]`/`- [ ]`, và dòng `Decision:`; hoàn thành khi "tất cả mục bắt buộc đều đạt và lỗi đã được sửa, xác nhận". Chuyển sang JSON: bốn nhóm thành `checklist.content|picture|audio|technical` (tên nhóm của mẫu, viết thường), `[x]` thành `checked`, dòng `Decision` thành `decision`. Trường ghi **mở rộng** là thêm ngoài mẫu.

Đầu tài liệu:

| Trường | Kiểu | Ý nghĩa |
|---|---|---|
| `schema_version` | chuỗi | luôn `"1.0"` |
| `project_id` | chuỗi | |
| `document_id` | chuỗi | `final-qc-v{version}` |
| `status` | chuỗi | `in_progress` ở bản nháp, `locked` ở bản chốt |
| `video_path` | chuỗi | input mẫu "video hình + tiếng hoàn chỉnh": `video_with_final_audio_path` của sound-mix ghim (tính từ `/shared/{project_id}/`) |
| `checklist` | object | `{content:[…], picture:[…], audio:[…], technical:[…]}`; mục §Danh mục |
| `issues` | mảng | **mở rộng** (mẫu nói "lỗi đã được sửa, xác nhận"); xem dưới |
| `decision` | object | dòng `Decision` của mẫu: `{gate, text, note, decided_by, decided_at}` |
| `content_review` | object hoặc `null` | **mở rộng**; gợi ý AI đã áp dụng (§Lượt AI) |
| `platform_spec` | object | **mở rộng**; mục trên, chụp lúc chốt |
| `measurements` | object hoặc `null` | **mở rộng**; số đo thô của lượt đo hiện tại (§Đường đo) cộng `measure_no`, `measured_at` |
| `version` | số | **mở rộng** |
| `locked_at` | RFC 3339 hoặc `null` | **mở rộng** |
| `source_versions` | object | **mở rộng**; như `input_refs` |

Mỗi mục `checklist.<nhóm>[]`:

| Trường | Kiểu | Ai ghi | Ý nghĩa |
|---|---|---|---|
| `item_id` | chuỗi | máy | mã cố định ở §Danh mục |
| `text` | chuỗi | máy | câu của mục (câu mẫu Creator khi mẫu có) |
| `required` | bool | máy | mục bắt buộc |
| `kind` | chuỗi | máy | `machine` (máy kiểm, không tick được; Creator bấm chấp nhận khi `fail`, ADR-0074, ADR-0075), `ai` (AI gợi ý, Creator tick), `creator` (Creator tick) |
| `checked` | bool | máy | `[x]` của mẫu: `true` khi `result` ∈ `pass`, `accepted` |
| `result` | chuỗi | máy / Creator | `pending`, `pass`, `fail`, `accepted` (`fail` mà mọi issue nối với mục đều `accepted`, ít nhất một; hoặc mục máy không sinh issue (T-04) mà Creator đã chấp nhận đúng câu báo lỗi hiện tại); mục máy do máy tính, mục `ai`/`creator` do Creator đặt `pending`/`pass`/`fail` |
| `rule_code` | chuỗi hoặc `null` | máy | mã luật của mục máy (§Máy kiểm) |
| `measured` | object hoặc `null` | máy | **mở rộng**; số đo dùng cho mục (ví dụ `{"width":1920,"height":1080}`) |
| `expected` | object hoặc `null` | máy | **mở rộng**; giá trị yêu cầu (ví dụ từ `platform_spec`) |
| `evidence` | object hoặc `null` | máy | **mở rộng**; dữ liệu cho Creator xem trước khi tick (C-01: câu hỏi và câu trả lời cốt lõi; A-01: `clarity` của sound-mix; P-03: danh sách chuyển cảnh) |
| `message` | chuỗi | máy | thông điệp tiếng Việt của luật (rỗng khi đạt) |
| `issue_ids` | mảng | máy / Creator | issue nối với mục |
| `note` | chuỗi | Creator | ghi chú khi tick |
| `checked_by`, `checked_at` | chuỗi, RFC 3339 hoặc `null` | máy | `"creator"` hoặc `"machine"` |

Mỗi phần tử `issues[]`:

| Trường | Kiểu | Ai ghi | Ý nghĩa |
|---|---|---|---|
| `issue_id` | chuỗi | máy | `QC-ISSUE-nnn`, đếm trong tài liệu, không cấp lại |
| `group` | chuỗi | Creator / máy | `content`, `picture`, `audio`, `technical` |
| `item_id` | chuỗi hoặc `null` | Creator / máy | mục bị ảnh hưởng |
| `severity` | chuỗi | Creator / máy | `critical`, `major`, `minor` (cùng thang `shot-review-v1.md`) |
| `issue` | chuỗi | Creator / máy | mô tả, không rỗng |
| `action` | chuỗi | Creator / máy | cách sửa |
| `fix_step` | số hoặc `null` | Creator / máy | bước phải mở để sửa (`7`, `13`, `16`–`19`); nút "Mở bước {n}" |
| `at_seconds` | số hoặc `null` | Creator / máy | thời điểm trong video cuối; `shot_id` tính từ timeline edit-manifest ghim |
| `shot_id` | chuỗi hoặc `null` | máy | |
| `source` | chuỗi | máy | `machine` (sinh từ luật đo) hoặc `creator` |
| `rule_code` | chuỗi hoặc `null` | máy | luật sinh ra issue máy |
| `status` | chuỗi | Creator / máy | `open`, `resolved`, `accepted` |
| `note` | chuỗi | Creator | ghi chú cũ nếu có; chấp nhận không ghi chú và xoá ghi chú cũ, ở mọi mức (ADR-0074, ADR-0075) |
| `created_at`, `updated_at` | RFC 3339 | máy | |

`decision`:

| Trường | Ý nghĩa |
|---|---|
| `gate` | ở bản nháp: đề xuất của máy theo §Luật gate, `hold` (dòng "HOLD" của mẫu, còn mục chưa xong), `pass`, `pass_with_notes` hoặc `fail`; ở bản chốt: **quyết định của Creator**, `pass`, `pass_with_notes` hoặc `fail` (ADR-0073) |
| `machine_gate` | đề xuất của máy (§Luật gate), giữ nguyên lúc chốt; ở bản nháp bằng `gate`. Bản chốt trước ADR-0073 không có trường này: khi đó `gate` chính là đề xuất của máy |
| `text` | câu `Decision:` của mẫu, máy viết: `"HOLD cho đến khi hoàn tất các mục chưa đánh dấu."` / `"PASS — mọi mục bắt buộc đạt, không còn lỗi mở."` / `"PASS WITH NOTES — đạt, kèm {k} lỗi được chấp nhận: {ids}."` / `"FAIL — {k} lỗi còn mở: {ids}."`. Creator chốt khác đề xuất thì thành `"{PASS\|PASS WITH NOTES\|FAIL} — Creator chốt khác đề xuất của máy. Máy: {câu của máy}"` |
| `note` | ghi chú của Creator lúc chốt |
| `decided_by`, `decided_at` | `"creator"`, lúc chốt; `null` ở bản nháp |

Ví dụ (dữ liệu minh hoạ, rút gọn):

```json
{"schema_version":"1.0","project_id":"black-hole-001","document_id":"final-qc-v1","status":"locked","version":1,
 "locked_at":"2026-12-06T09:10:00Z",
 "source_versions":{"sound_mix":1,"edit_manifest":1,"shot_review":1,"animation_production":1,"motion_spec":2,"script":4,"platform_spec":"5b0e…"},
 "video_path":"sound/v1/m2/video-with-final-audio.mp4",
 "platform_spec":{"platform":"youtube","render_quality":"1080p60","width":1920,"height":1080,"fps":60,"output_mode":"long",
   "container":"mp4","video_codec":"h264","pix_fmt":"yuv420p","audio_codec":"aac","audio_sample_rate":48000,"faststart":true,
   "format_id":"quick_explainer_3min","format_version":1,"format_name":"Giải thích nhanh — 3 đến 5 phút","min_seconds":180,"max_seconds":300,
   "loudness_target_lufs":-14,"loudness_tolerance_lu":1.5,"true_peak_max_dbtp":-1.0},
 "checklist":{
  "content":[
   {"item_id":"C-01","text":"Câu hỏi trung tâm được trả lời","required":true,"kind":"ai","checked":true,"result":"pass","rule_code":null,"measured":null,"expected":null,
    "evidence":{"question":"Chuyện gì xảy ra nếu ta rơi vào hố đen?","payoff":"…"},"message":"","issue_ids":[],"note":"","checked_by":"creator","checked_at":"2026-12-06T09:02:00Z"},
   {"item_id":"C-03","text":"Lời đọc khớp kịch bản đã chốt","required":true,"kind":"machine","checked":true,"result":"pass","rule_code":"FQ-NARRATION",
    "measured":{"script_version":4,"lines":24},"expected":{"script_version":4,"lines":24},"evidence":null,"message":"","issue_ids":[],"note":"","checked_by":"machine","checked_at":"2026-12-06T08:40:00Z"}],
  "picture":[
   {"item_id":"P-03","text":"Kiểm tra chuyển cảnh","required":true,"kind":"creator","checked":true,"result":"accepted","rule_code":null,"measured":null,"expected":null,
    "evidence":{"transitions":[{"from":"SH-004","to":"SH-005","type":"dissolve","at_seconds":19.0,"duration_seconds":0.5}]},"message":"","issue_ids":["QC-ISSUE-002"],"note":"","checked_by":"creator","checked_at":"2026-12-06T09:05:00Z"}],
  "audio":[
   {"item_id":"A-02","text":"Không clipping nghe thấy","required":true,"kind":"machine","checked":true,"result":"pass","rule_code":"FQ-TRUE-PEAK",
    "measured":{"true_peak_dbtp":-1.3},"expected":{"true_peak_max_dbtp":-1.0},"evidence":null,"message":"","issue_ids":[],"note":"","checked_by":"machine","checked_at":"2026-12-06T08:40:00Z"}],
  "technical":[
   {"item_id":"T-01","text":"Độ phân giải theo nền tảng","required":true,"kind":"machine","checked":true,"result":"pass","rule_code":"FQ-RESOLUTION",
    "measured":{"width":1920,"height":1080},"expected":{"width":1920,"height":1080},"evidence":null,"message":"","issue_ids":[],"note":"","checked_by":"machine","checked_at":"2026-12-06T08:40:00Z"}]},
 "issues":[
  {"issue_id":"QC-ISSUE-002","group":"picture","item_id":"P-03","severity":"minor","issue":"SH-005 giật nhẹ khi chuyển cảnh ở 00:19.","action":"Kéo dài dissolve ở bước 18.",
   "fix_step":18,"at_seconds":19.0,"shot_id":"SH-005","source":"creator","rule_code":null,"status":"accepted",
   "note":"Chuyển cảnh còn giật nhẹ, chấp nhận cho bản đầu; sửa ở lần cập nhật sau.","created_at":"2026-12-06T09:04:00Z","updated_at":"2026-12-06T09:06:00Z"}],
 "decision":{"gate":"pass_with_notes","machine_gate":"pass_with_notes","text":"PASS WITH NOTES — đạt, kèm 1 lỗi được chấp nhận: QC-ISSUE-002.","note":"","decided_by":"creator","decided_at":"2026-12-06T09:10:00Z"},
 "content_review":{"run_id":"…","script_version":4,"input_hash":"a1c3…","applied_at":"2026-12-05T15:48:00Z",
   "central_question":{"question":"Chuyện gì xảy ra nếu ta rơi vào hố đen?","verdict":"answered","line_ids":["b5.2","b6.1"],"reason":"…"},
   "claims":[{"claim_id":"CL-04","line_ids":["b2.3"],"text":"Hố đen khối lượng sao nặng khoảng 10 lần Mặt Trời.","fact_ids":[],"verdict":"check","reason":"Không dữ kiện nào nêu “10 lần”; F02 nêu “5 đến 15 lần”."}],
   "counts":{"match":11,"check":1,"unsupported":0}},
 "measurements":{"measure_no":1,"measured_at":"2026-12-06T08:40:00Z",
   "format":{"format_name":"mov,mp4,m4a,3gp,3g2,mj2","duration_seconds":240.0,"size_bytes":61234567,"bit_rate":2041152,"faststart":true,"has_video":true,"has_audio":true},
   "video":{"codec_name":"h264","profile":"High","pix_fmt":"yuv420p","width":1920,"height":1080,"frame_rate":60.0,"duration_seconds":240.0,"start_time":0.0},
   "audio":{"codec_name":"aac","sample_rate":48000,"channels":2,"duration_seconds":240.0,"start_time":0.0},
   "loudness":{"integrated_lufs":-14.2,"true_peak_dbtp":-1.3,"loudness_range_lu":6.1},
   "black_segments":[]}}
```

## Danh mục (cố định ở v1)

Mã giữ thứ tự dòng của mẫu Creator; mục mẫu có tên dự án ("chuyển cảnh ở SH005") được tổng quát hoá và mang danh sách cụ thể trong `evidence`.

| Mã | Nhóm | Câu | Loại | Bắt buộc | Căn cứ |
|---|---|---|---|---|---|
| `C-01` | content | Câu hỏi trung tâm được trả lời | `ai` | có | mẫu; `evidence` = `story.question`, `story.payoff`, `brief.learning_objectives`; gợi ý `content_review.central_question` |
| `C-02` | content | Các claim khoa học đã được đối chiếu với nguồn | `ai` | có | mẫu; gợi ý `content_review.claims[]` |
| `C-03` | content | Lời đọc khớp kịch bản đã chốt | `machine` | có | `FQ-NARRATION` |
| `P-01` | picture | Không có khung đen ngoài chủ ý | `machine` | có | mẫu; `FQ-BLACK` |
| `P-02` | picture | Hình đúng ngôn ngữ hình ảnh đã chốt, không lỗi hiển thị | `creator` | có | mockup |
| `P-03` | picture | Kiểm tra chuyển cảnh | `creator` | có | mẫu; `evidence.transitions` = mọi `fade`/`dissolve` của timeline edit-manifest ghim kèm thời điểm |
| `A-01` | audio | Voice-over rõ | `creator` | có | mẫu; `evidence.clarity` = `measurements.clarity` của sound-mix ghim (câu có `diff_lu` thấp nhất trước) |
| `A-02` | audio | Không clipping nghe thấy | `machine` | có | mẫu; `FQ-TRUE-PEAK` |
| `A-03` | audio | Độ to đúng mục tiêu nền tảng | `machine` | có | mockup; `FQ-LOUDNESS` |
| `A-04` | audio | Giấy phép nhạc và hiệu ứng còn hiệu lực | `machine` | có | mockup; `FQ-LICENSE` |
| `A-05` | audio | Âm thanh khớp hình | `machine` | có | **mở rộng**; `FQ-AV-SYNC` |
| `T-01` | technical | Độ phân giải theo nền tảng | `machine` | có | mẫu ("độ phân giải/frame rate theo nền tảng"); `FQ-RESOLUTION` |
| `T-02` | technical | Frame rate theo nền tảng | `machine` | có | mẫu; `FQ-FPS` |
| `T-03` | technical | Codec và định dạng file theo nền tảng | `machine` | có | mockup; `FQ-CODEC` |
| `T-04` | technical | Thời lượng nằm trong khoảng của định dạng video | `machine` | không | mockup; `FQ-DURATION-RANGE` (chỉ cảnh báo) |

Không có mục Creator tự thêm vào danh mục ở v1; điều Creator thấy ngoài danh mục ghi thành issue.

## Máy kiểm

Chạy mỗi lần đọc toàn màn và mỗi lần ghi. Mục `{code, level, item_id, issue_id, at_seconds, text}`; `level` ∈ `error`, `pending` (việc còn dở, chặn chốt), `warning`. Lỗi và `pending` chặn chốt; cảnh báo không chặn. Số viết kiểu Việt (dấu phẩy). Mục máy đọc `measurements` của lượt đo `ready` mới nhất cho `video_path` đang ghim; thiếu số đo không bao giờ coi là đạt (mục về `pending`, kèm `FQ-MEASURE-MISSING`).

### Luật của mục máy

Mục máy `fail` sinh (hoặc giữ) một issue `source: machine` theo khoá `(item_id, rule_code)` với mức và bước sửa dưới; đo lại mà đạt thì issue đó thành `resolved` (máy ghi). Creator không sửa chữ, mức hay trạng thái `resolved` của issue máy; chấp nhận được ở mọi mức bằng một lần bấm, không ghi chú (ADR-0074, ADR-0075), và issue `accepted` về `open` khi đo lại ra câu báo lỗi hay mức khác.

Mục máy không có mức (T-04) không sinh issue. Creator chấp nhận nó qua `POST /items/T-04/accept`: bản nháp lưu `items["T-04"] = {result: "accepted", note: "", checked_at, accepted_message}`, và mục chỉ đọc là `accepted` khi đo lại vẫn ra đúng câu `accepted_message`.

| Mã | Mục | Mức issue | Sửa ở | Luật | Thông điệp |
|---|---|---|---|---|---|
| `FQ-NARRATION` | C-03 | major | 18 | `narration.script_version` của edit-manifest ghim = bản kịch bản chuỗi ghim; tập `narration.lines[].line_id` = mọi `lines[].id` của các phần `script:{key}` theo `order`; thứ tự theo `start_seconds` đúng thứ tự kịch bản | "Lời dẫn dựng theo kịch bản v{a}, kịch bản chốt là v{b}." / "Lời dẫn thiếu {k}/{N} câu của kịch bản: {ids}." / "Lời dẫn có câu không thuộc kịch bản v{b}: {ids}." / "Câu {id} đọc ở {t} s, sai thứ tự kịch bản (sau {id2})." |
| `FQ-BLACK` | P-01 | minor | 17 | không đoạn đen ≥ `FINAL_QC_BLACK_MIN_SECONDS` (đề xuất 0,1 s = `RV-M-BLACK`) theo `blackdetect` `pix_th` 0,10 | "Khung đen {a}–{b} s ở {shot}. Nếu là chủ ý (cảnh tối), chấp nhận kèm ghi chú; nếu không, mở bước 17." |
| `FQ-TRUE-PEAK` | A-02 | major | 19 | `loudness.true_peak_dbtp ≤ platform_spec.true_peak_max_dbtp` | "True peak {p} dBTP vượt trần {max} dBTP; tiếng có thể méo. Hạ trần true peak ở bước 19 rồi mix lại." |
| `FQ-LOUDNESS` | A-03 | minor | 19 | `|integrated_lufs − loudness_target_lufs| ≤ loudness_tolerance_lu` | "Độ to {l} LUFS, mục tiêu {t} LUFS (± {tol} LU). Sửa đích loudness ở bước 19 rồi mix lại." |
| `FQ-LICENSE` | A-04 | critical (thiếu/hết hạn), major (thiếu câu ghi công) | 19 | mọi track `music`/`sfx` của sound-mix ghim: `license_ref`, `license.license_source` khác rỗng; `license.expires_on` rỗng hoặc ≥ hôm nay (giờ `Asia/Ho_Chi_Minh`); `requires_attribution` thì `attribution_text` khác rỗng | "{track} · chưa có mã giấy phép." / "{track} · giấy phép {license_ref} đã hết hạn {dd/mm/yyyy}." / "{track} · cần ghi công nhưng chưa có câu ghi công." |
| `FQ-AV-SYNC` | A-05 | major | 19 | `format.has_audio = true`; `|audio.start_time − video.start_time| ≤ FINAL_QC_AV_OFFSET_TOLERANCE_SECONDS` (đề xuất 0,02 s = `SOUND_MIX_AV_OFFSET_TOLERANCE_SECONDS`); `|audio.duration_seconds − video.duration_seconds| ≤ 1/fps` | "Video không có tiếng." / "Tiếng lệch hình {x} ms (ngưỡng {y} ms)." / "Tiếng dài {a} s, hình {v} s." |
| `FQ-RESOLUTION` | T-01 | major | 16 | `video.width × video.height` = `platform_spec.width × height` | "Video {w}×{h}, nền tảng cần {W}×{H} ({q}). Cài đặt dự án đã đổi sau khi render: render lại từ bước 16 hoặc đặt lại chất lượng {q0}." |
| `FQ-FPS` | T-02 | major | 16 | `|video.frame_rate − platform_spec.fps| ≤ 0,5` (cùng dung sai `check_publish_attributes`) | "Video {f} fps, nền tảng cần {F} fps ({q})." |
| `FQ-CODEC` | T-03 | major | 18 khi lỗi hình (`codec_name`, `pix_fmt`; bước 19 chép nguyên luồng hình của bước 18), còn lại 19 | `video.codec_name = h264`, `pix_fmt = yuv420p`, `audio.codec_name = aac`, `audio.sample_rate = 48000`, `format.format_name` chứa `mp4`, `format.faststart = true` | "Hình mã {c}, cần h264." / "pix_fmt {p}, cần yuv420p; nhiều nền tảng không phát được." / "Tiếng mã {c} {sr} Hz, cần aac 48000 Hz." / "File thiếu +faststart; video không phát được ngay khi tải." |
| `FQ-DURATION-RANGE` | T-04 | — (cảnh báo, không issue) | — | `min_seconds ≤ format.duration_seconds ≤ max_seconds` | "Video dài {d}, định dạng “{name}” cho phép {a}–{b}." |

### Luật của bước

| Mã | Mức | Luật | Thông điệp |
|---|---|---|---|
| `FQ-INPUT-STALE` | lỗi | `sound_mix` ghim = bản chốt mới nhất | "sound-mix.json đã chốt v{m}, QC đang dùng v{n}. Bấm “Dùng v{m}”." |
| `FQ-CHAIN` | lỗi | các số trong `source_versions` của sound-mix ghim = bản chốt mới nhất | "{file} đã chốt v{m}, sound-mix v{n} dựng theo v{k}. Mở bước {s} và chốt lại tới bước 19." (`{s}` = bước ngay sau tài liệu đã đổi: edit-manifest → 19, shot-review → 18, animation-production → 17, motion-spec → 16, kịch bản → 13) |
| `FQ-SPEC-STALE` | lỗi | băm `platform_spec` hiện tại = `input_refs.platform_spec` | "Cài đặt dự án đã đổi ({field}: {a} → {b}). Bấm “Dùng thông số mới”." |
| `FQ-NO-MEASURE` | chưa xong | có lượt đo `ready` cho `video_path` ghim | "Chưa đo video cuối. Bấm “Đo”." / "Đang đo video cuối." |
| `FQ-MEASURE-FAILED` | lỗi | lượt đo mới nhất không `failed` | "Lượt đo #{m} lỗi: {lỗi}. Bấm “Đo lại”." |
| `FQ-MEASURE-STALE` | lỗi | lượt đo `ready` mới nhất đo đúng `video_path` ghim | "Số đo là của {path_cũ}; video cuối đã đổi. Bấm “Đo lại”." |
| `FQ-MEASURE-MISSING` | lỗi | lượt đo `ready` có đủ trường mà các mục máy cần | "Lượt đo #{m} thiếu {fields}; mục {items} chưa kiểm được. Bấm “Đo lại”." |
| `FQ-ITEM-PENDING` | chưa xong | mọi mục bắt buộc có `result` khác `pending` | "{item} chưa tick." (mục `ai` chưa có gợi ý thêm "Có thể chạy AI đối chiếu trước.") |
| `FQ-ITEM-NO-ISSUE` | lỗi | mục `ai`/`creator` `fail` có ít nhất một issue nối | "{item} không đạt nhưng chưa ghi vấn đề. Thêm vấn đề để biết sửa ở đâu." |
| `FQ-ITEM-RECHECK` | chưa xong | mục `fail` mà mọi issue nối đã `resolved` | "{item}: vấn đề đã xử lý; xem lại video và tick lại." |
| `FQ-ISSUE-OPEN` | lỗi | không issue `open` | "{issue} ({severity}) còn mở: {issue_text}." |
| `FQ-ISSUE-INVALID` | lỗi | issue có `issue` khác rỗng (issue `accepted` không cần `note`, ADR-0075) | "{issue} thiếu mô tả." |
| `FQ-AI-NOT-RUN` | cảnh báo | — (báo khi `content_review = null`) | "Chưa chạy AI đối chiếu nội dung; C-01, C-02 đang tick không có gợi ý." |
| `FQ-AI-STALE` | cảnh báo | — (`content_review.input_hash` khác băm input AI hiện tại) | "Gợi ý AI là của kịch bản v{a}; nên chạy lại." |
| `FQ-AI-CHECK` | cảnh báo | — (báo khi C-02 `pass` mà còn claim `check`/`unsupported`) | "Còn {k} claim AI đánh “cần xem”: {ids}. Anh đã tick C-02; kiểm lại nếu chưa đọc." |
| `FQ-RESEARCH-SKIPPED` | cảnh báo | — (phần `facts` rỗng) | "Bước Nghiên cứu đã bỏ qua; không có dữ kiện để đối chiếu claim." |
| `FQ-LICENSE-SOON` | cảnh báo | — (`expires_on` trong `FINAL_QC_LICENSE_WARN_DAYS` ngày tới, đề xuất 30) | "{track} · giấy phép {license_ref} hết hạn {dd/mm/yyyy}; phát hành sau ngày này có thể vi phạm." |
| `FQ-ATTRIBUTION` | cảnh báo | — (mỗi track `requires_attribution`) | "{track} cần ghi công: “{attribution_text}”. Bước 21 đưa vào credits." |
| `FQ-RIGHTS-NOT-COVERED` | cảnh báo | — (luôn báo ở v1) | "Quyền sử dụng tài nguyên hình (sổ quyền) chưa được kiểm ở bước này; chỉ giấy phép audio của bước 19 được kiểm." |

### Luật gate (tất định): đề xuất của máy

Máy chỉ đề xuất (`machine_gate`); Creator là người quyết định cuối và chốt được bất kỳ `pass`, `pass_with_notes`, `fail` nào, kể cả khác đề xuất (ADR-0073). Đề xuất tính theo thứ tự, dừng ở dòng đầu tiên đúng:

1. Có lỗi ở `FQ-INPUT-STALE`, `FQ-CHAIN`, `FQ-SPEC-STALE`, `FQ-MEASURE-FAILED`, `FQ-MEASURE-STALE`, hoặc chưa có lượt đo `ready` → `hold` (chưa quyết định được trên input này).
2. Có issue `open` (mọi mức), hoặc `FQ-ITEM-NO-ISSUE`, hoặc `FQ-ISSUE-INVALID` → `fail`.
3. Có mục bắt buộc `pending` (kể cả mục máy thiếu số đo) hoặc `FQ-ITEM-RECHECK` → `hold`.
4. Có issue `accepted` → `pass_with_notes`.
5. Còn lại → `pass`.

Mục không bắt buộc (T-04) không vào gate. Máy đề xuất "Đạt kèm ghi chú" khi mọi lỗi còn lại đã được Creator chấp nhận, ở mức nào cũng vậy (ADR-0074, ADR-0075); Creator vẫn chốt "Đạt" hay "Đạt kèm ghi chú" khi còn issue mở.

Điều kiện chốt (`blockers[]`): có bản nháp; không lượt đo hay lượt AI đang chạy (kết quả của chúng sẽ không còn bản nháp để ghi). Lỗi máy kiểm, mục `pending`, issue còn mở, input cũ, đo hỏng và đề xuất `hold`/`fail` **không** chặn chốt. `gate` trong thân `POST /lock` ∈ `pass`, `pass_with_notes`, `fail` (khác → `400`). Bản sắp chốt giống bản chốt trước ở cả nội dung (`video_path`, `input_refs`, kết quả mục, `issues`) lẫn `gate` → `409 nothing_changed`; màn cho biết trước bằng `unchanged_gate`. Ngày hết hạn giấy phép kiểm lại **lúc chốt**. Web-gui hỏi xác nhận khi `gate` khác đề xuất của máy, liệt kê issue mở, lỗi và mục chưa xong bị bỏ qua.

### Mở bước 21

Bước 21 mở khi (`FinalQCGate` trong domain visual-service, dùng chung cho màn bước 20, cổng vào của CR-146 và `can_continue`):

- có bản chốt `final-qc`, bản chốt mới nhất có `decision.gate` (quyết định của Creator) ∈ `pass`, `pass_with_notes`; Creator chốt `fail` thì bước 21 vẫn khoá;
- không có bản nháp `final-qc` (mở khoá để sửa thì bước 21 khoá lại tới lần chốt sau);
- `source_versions.sound_mix` của bản chốt = bản chốt sound-mix mới nhất, và chuỗi của nó không có bản chốt mới hơn.

Không đạt → `reason` ∈ `not_locked`, `reopened`, `stale_sound_mix`, `stale_chain`. Web-gui khoá bước 21 trên thanh bước theo `can_continue` của `GET /` (như bước 15 theo bước 14); bước 21 tự chặn ở server bằng cùng hàm (`409 final_qc_not_passed`, việc của CR-146).

## Đường đo

```text
visual-service ─ POST /internal/v1/projects/{id}/final-qc-measure {measure_no, plan} ─▶ orchestrator
orchestrator ─ measure_final_video (commands.direct / video_assembly → video_assembly.commands) ─▶ video-assembly
video-assembly: ffprobe + ffmpeg (ebur128 peak=true, blackdetect) trên video cuối, không ghi file
video-assembly ─ final_video_measured | final_video_measure_failed (outbox → orchestrator.events) ─▶ orchestrator
orchestrator ─ POST /internal/v1/visual/{id}/final-qc/measures/{m}/result ─▶ visual-service
```

Lệnh `measure_final_video` (exchange `commands.direct`, routing key `video_assembly`, queue có sẵn `video_assembly.commands`), envelope như `assemble_animatic`; `payload`:

```json
{"event_type":"measure_final_video","measure_no":1,
 "video_path":"/shared/{id}/sound/v1/m2/video-with-final-audio.mp4",
 "black":{"min_seconds":0.1,"pixel_threshold":0.10,"picture_threshold":0.98}}
```

video-assembly kiểm `video_path` nằm dưới `/shared/{project_id}/sound/` và tồn tại (sai → `final_video_measure_failed` kèm lý do), rồi đo, dùng lại `adapters/qc/ffmpeg_probe.py` (`probe_publish_attributes` mở rộng thêm `codec_name`, `profile`, luồng tiếng, `start_time`, `bit_rate`; true peak `ebur128=peak=true` theo CR-144; thêm `detect_black_segments`). Số đo thô, **không phán quyết** (`qc_rules.py` không được gọi; luật ở visual-service). Phép đo hỏng → trường vắng, không ghi số giả. Không ghi file vào `/shared`.

`measurements` (mọi trường có thể vắng): `format{format_name, duration_seconds, size_bytes, bit_rate, faststart, has_video, has_audio}`, `video{codec_name, profile, pix_fmt, width, height, frame_rate, duration_seconds, start_time}` (`frame_rate` từ `r_frame_rate`), `audio{codec_name, sample_rate, channels, duration_seconds, start_time}` (`has_audio: false` = file không có luồng tiếng; `has_audio` vắng = không đọc được), `loudness{integrated_lufs, true_peak_dbtp, loudness_range_lu}`, `black_segments[{start_seconds, end_seconds}]` (mảng rỗng = đã đo, không có đoạn đen; vắng = không đo được).

Sự kiện (outbox của video-assembly, `orchestrator.events`): `{event_type:"final_video_measured", measure_no, measurements}` hoặc `{event_type:"final_video_measure_failed", measure_no, error_message}`. Thiếu `measure_no` → bỏ lệnh. Lệnh không thuộc saga: bị bỏ do lệnh huỷ bước saga (`REGISTRY.is_cancelled`, `CancelAwareOutbox`) thì phải phát `final_video_measure_failed`, không im lặng.

Orchestrator `POST /internal/v1/projects/{project_id}/final-qc-measure` `{measure_no, plan}` → `202`; thiếu trường → `400`. Như animatic, picture lock, sound-mix: gửi lệnh ngoài saga, chờ sự kiện rồi gọi route `result`; lệnh dead-letter hay sự kiện không ghi được sau số lần thử → gọi `result` với `failed`.

`infra/rabbitmq/definitions.json`: không đổi.

## Lượt AI đối chiếu nội dung

- Vai `final_qc_content`, bước kênh `visual_final_qc`, qua `/v1/projects/{id}/visual/ai-runs` ([`ai-runs-v1.md`](ai-runs-v1.md)); route bước `POST /v1/projects/{id}/final-qc/content/review` `{note}`; cờ đang chạy `{scope: "final_qc_content", key: "content"}`. Một lượt cho cả video (không theo claim; mockup "7/12 claim" là minh hoạ). Mọi kênh (`api`, `extension`, `manual`) chạy được; lượt là tuỳ chọn.
- Chặn khi `FQ-INPUT-STALE` hay `FQ-CHAIN` (`409 inputs_outdated`), bản chốt (`409 final_qc_locked`), không bản nháp (`409 final_qc_no_draft`).
- Prompt nhận (chỉ chữ/JSON): `story.question`, `story.payoff`, `brief.learning_objectives`, `brief.avoid`; mọi câu lời đọc theo `order` (`id`, `text`, `facts`); dữ kiện đang giữ (`ID`, `claim_vi`, `type`, `note` và trường nguồn có trong phần `facts`); ghi chú của Creator. Lời prompt do Creator duyệt (145-T3).
- Reply:

```json
{"central_question":{"verdict":"answered","line_ids":["b5.2"],"reason":"…"},
 "claims":[{"claim_id":"CL-01","line_ids":["b1.2"],"text":"…","fact_ids":["F03"],"verdict":"match","reason":""}]}
```

`verdict` của câu hỏi ∈ `answered`, `partial`, `not_answered`; của claim ∈ `match` (khớp dữ kiện), `check` (lệch hoặc không chắc), `unsupported` (không có dữ kiện). Khoá lạ, `verdict` lạ, `line_id` hay `fact_id` không có trong input, `text` rỗng, `claim_id` trùng, `match` mà `fact_ids` rỗng → lượt `unreadable` (`502`), không ghi. `claims: []` hợp lệ.
- Xem trước: `{central_question, claims[], counts, script_version, input_hash, revision}`. Áp dụng: ghi `content_review` vào bản nháp (thay bản cũ), **không đổi `result` của C-01, C-02**; `revision` đã đổi → `409 draft_changed_since_preview`.
- `input_hash` = băm của các phần `brief`, `facts`, `story`, `order`, `script:{key}` (theo `sha` của kịch bản) và ghi chú.

## Bảng (visual-db)

`final_qc_versions` (ADR-0060): `project_id TEXT, version INTEGER` (khoá chính), `status TEXT` (`draft`/`locked`), `doc JSONB` (bản nháp: `{items:{<item_id>:{result, note, checked_at}}, issues, content_review, next_issue_seq}`; bản chốt: tài liệu đầy đủ), `input_refs JSONB`, `revision INTEGER`, `note TEXT`, `created_at, updated_at, locked_at TIMESTAMPTZ`, `locked_by TEXT`. Chỉ mục duy nhất một phần `(project_id) WHERE status = 'draft'`. Dòng `locked` không sửa. Không bảng con: kết quả đo về cho cả bản.

`final_qc_measures` (nhật ký đo): `project_id TEXT, measure_no INTEGER` (khoá chính, đếm theo dự án), `version INTEGER`, `status TEXT` (`pending`, `running`, `ready`, `failed`, `cancelled`), `video_path TEXT`, `plan JSONB`, `measurements JSONB`, `error TEXT`, `requested_at, finished_at TIMESTAMPTZ`.

Cột `project_visual.final_qc_model` (`''` = mặc định của bước `visual_final_qc`).

Xoá dự án xoá mọi dòng hai bảng; bước này không ghi file nên không có gì ở `/shared` để xoá.

## Route công khai (`/v1/projects/{id}/final-qc`)

Mọi route ghi trả toàn màn như `GET /`. Route ghi bản nháp nhận `revision`; khác → `409 draft_changed`.

| Method | Đường dẫn | Thân | Thành công | Lỗi |
|---|---|---|---|---|
| GET | `/` | — | `200` toàn màn | `502` orchestrator, authoring |
| POST | `/inputs/refresh` | `{}` | `200`; chưa có bản nào thì tạo bản nháp v1; ghim sound-mix chốt mới nhất, chuỗi, platform-spec; video đổi thì gửi lượt đo mới; mục Creator/AI về `pending`, issue `accepted` về `open` khi video đổi | `409 inputs_missing`, `final_qc_locked`, `measure_running`; `502` |
| POST | `/measure` | `{}` | `200`; thêm dòng `final_qc_measures` `pending`, gửi orchestrator | `409 measure_running`, `final_qc_locked`, `final_qc_no_draft`, `inputs_outdated`; `502` orchestrator (lượt đo ghi `failed`) |
| POST | `/measures/{m}/cancel` | — | `200`; `pending`/`running` → `cancelled`, kết quả về sau bị bỏ | `404`; `409 measure_finished` |
| PUT | `/items/{item_id}` | `{result: "pending"\|"pass"\|"fail", note, issue?: {severity, issue, action, fix_step, at_seconds}, revision}` | `200`; `fail` kèm `issue` thì tạo issue nối với mục | `400` mục máy, giá trị lạ; `404`; `409 final_qc_locked`, `final_qc_no_draft`, `draft_changed`, `inputs_outdated` |
| POST | `/issues` | `{group, item_id?, severity, issue, action, fix_step?, at_seconds?, revision}` | `201` | `400`; `409` như trên |
| PUT | `/issues/{issue_id}` | trường Creator ghi được, `status: "open"\|"resolved"`, `revision` | `200` | `400` (issue máy: chỉ được đặt lại `open` từ `accepted`); `404`; `409` như trên |
| POST | `/issues/{issue_id}/accept` | `{revision}` | `200`; `status = accepted` (mọi mức), `note` về rỗng | `400` thân có khoá lạ (kể cả `note`); `404`; `409` như trên |
| POST | `/items/{item_id}/accept` | `{revision}` | `200`; mục máy đang `fail`: mọi issue máy `open` nối với mục thành `accepted`, không ghi chú; mục máy không sinh issue (T-04) lưu chấp nhận ở `items` | `400` thân có khoá lạ (kể cả `note`), mục không phải máy; `404`; `409 item_not_failed`, như trên |
| POST | `/items/{item_id}/unaccept` | `{revision}` | `200`; issue máy `accepted` nối với mục về `open`; T-04 bỏ chấp nhận | `400` mục không phải máy; `404`; `409 item_not_accepted`, như trên |
| DELETE | `/issues/{issue_id}` | `{revision}` | `200`; bỏ khỏi `issue_ids` của mục | `400` issue máy; `404`; `409` như trên |
| POST | `/content/review` | `{note}` | lượt AI (qua `/visual/ai-runs`, xem trước rồi áp dụng) | `409 inputs_outdated`, `final_qc_locked`, `final_qc_no_draft`, `unit_running`, `draft_changed_since_preview`, `run_cancelled`; `502` |
| PUT | `/model` | `{model}` | `200`; `''` = mặc định | `400` |
| POST | `/lock` | `{gate, note}`; `gate` ∈ `pass`, `pass_with_notes`, `fail` là quyết định của Creator | `200`; dựng tài liệu đầy đủ, `decision.gate` = quyết định, `decision.machine_gate` = đề xuất của máy, ghi `decided_by`, `decided_at` | `400` gate khác ba giá trị trên; `409 checks_failed` (kèm `blockers[]`: lượt đo hay AI đang chạy), `nothing_changed`, `final_qc_no_draft` |
| POST | `/unlock` | — | `200`; bản nháp `version + 1`, chép kết quả mục, issue, `content_review`; bước 21 khoá lại | `409 final_qc_draft_exists`, `final_qc_not_locked` |
| GET | `/versions/{n}` | — | `200 {version, status, note, locked_at, input_refs, document}` | `400`; `404` |

Toàn màn (`GET /`): `inputs[]` (`{input, file, step, version, latest_version, state}`; `input` ∈ `sound_mix`, `edit_manifest`, `shot_review`, `animation_production`, `motion_spec`, `script`, `platform_spec`; `state` ∈ `locked`, `missing`, `stale`), `can_run`, `run_blocker`, `status` (`empty`, `draft`, `locked`), `version`, `revision`, `video` (`{path, url, duration_seconds}`; `url` là route phát file của bước 19), `platform_spec`, `document` (tài liệu dựng từ bản nháp như lúc chốt, kể cả đề xuất của máy ở `decision.gate` và `decision.machine_gate`), `measure` (`{measure_no, status, error, requested_at, finished_at}` của lượt đo mới nhất, hoặc `null`; quá `FINAL_QC_MEASURE_TIMEOUT` (đề xuất 15 phút) chưa có kết quả thì hiện `failed`), `content_running` (bool), `checks[]`, `error_count`, `pending_count`, `warning_count`, `blockers[]`, `gate` (đề xuất của máy ở bản nháp, quyết định của Creator ở bản chốt; chuỗi rỗng `""` khi `status` là `empty`), `unchanged_gate` (gate của bản chốt mới nhất khi bản nháp giống nó ở mọi thứ trừ gate, chốt lại gate này là `nothing_changed`; `""` khi khác), `can_lock`, `can_continue` (bước 21 mở, §Mở bước 21), `continue_blocker` (`reason` khi không mở), `locked_version`, `locked_at`, `locked_gate`, `versions[]` (`{version, gate, machine_gate, note, locked_at}`), `model`, `default_model`, `models[]`, `channel`.

### Xuất file

- `GET /v1/projects/{id}/documents/final-qc.json`: bản chốt mới nhất (`attachment`); `?version={n}`; `?draft=true` bản nháp dựng như lúc chốt. `404` khi không có.
- `GET /v1/projects/{id}/documents/final-qc-report.md`: cùng tham số; đúng khuôn mẫu Creator: dòng `# Final QC Report`, bốn khối `Content:`, `Picture:`, `Audio:`, `Technical:` (mỗi mục `- [x] {text}` hoặc `- [ ] {text}`), dòng `Decision: {HOLD|PASS|PASS WITH NOTES|FAIL} …` (`decision.text`); **mở rộng**: khối `Notes:` liệt kê issue `accepted` (`- {issue_id} ({severity}): {issue}`) và mục máy chấp nhận không qua issue (`- {item_id}: {câu báo lỗi}`) khi có; dòng có ghi chú (bản cũ) thêm ` — {note}`. Bước 21 đưa file này vào gói lưu trữ ("Archive: final-qc-report.md" của mẫu bàn giao).
- Video cuối phát qua route của bước 19 (`/v1/projects/{id}/sound/v{n}/m{m}/video-with-final-audio.mp4`); bước 20 không thêm route phát file.

## Route nội bộ

### visual-service

- `GET /internal/v1/visual/{project_id}/final-qc`: tài liệu chốt mới nhất; `?version={n}`. `404` khi chưa chốt. Bước 21 dùng `decision`, `video_path`, `issues` (`accepted`), `source_versions`; cổng mở bước 21 tính bằng `FinalQCGate` (cùng DB), không suy từ riêng route này. Không có event.
- `POST /internal/v1/visual/{project_id}/final-qc/measures/{m}/result` (orchestrator gọi): `{status:"ready"|"failed", measurements, error}` → `204`. Lượt đo không có → `404`; đã có kết quả hay đã `cancelled` → `409 measure_finished` (orchestrator không thử lại). `ready` thiếu trường thì **vẫn nhận**; máy kiểm báo `FQ-MEASURE-MISSING`.

## Bảng mã lỗi HTTP

| HTTP | `code` | Khi nào |
|---|---|---|
| `400` | — | thân hỏng; trường lạ; tick mục máy; chấp nhận hay bỏ chấp nhận mục không phải máy; sửa/xoá issue máy; chấp nhận không ghi chú; số phiên bản sai |
| `404` | — | mục, issue, lượt đo, phiên bản lạ; chưa chốt (nội bộ, xuất file) |
| `409` | `inputs_missing` | chưa có bản chốt sound-mix ("sound-mix.json chưa chốt ở bước 19") |
| `409` | `inputs_outdated` | sound-mix hay chuỗi có bản chốt mới hơn bản ghim (chặn đo, tick, AI) |
| `409` | `final_qc_locked`, `final_qc_no_draft`, `final_qc_draft_exists`, `final_qc_not_locked` | sai trạng thái bản nháp/chốt |
| `409` | `measure_running`, `measure_finished` | đang có lượt đo; huỷ hay ghi kết quả cho lượt đã xong |
| `409` | `item_not_failed`, `item_not_accepted` | chấp nhận mục máy không đang `fail`; bỏ chấp nhận mục chưa được chấp nhận |
| `409` | `draft_changed`, `draft_changed_since_preview` | bản nháp vừa được ghi ở request khác |
| `409` | `unit_running`, `run_cancelled` | lượt AI |
| `409` | `checks_failed`, `nothing_changed` | chốt |
| `409` | `final_qc_not_passed` | (CR-146) bước 21 khi `FinalQCGate` đóng |
| `502` | — | AI trả lời không dùng được; orchestrator, authoring hay llm-service không trả lời; orchestrator trả cài đặt dự án lạ |
