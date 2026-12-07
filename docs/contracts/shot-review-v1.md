# shot-review v1 (visual-service + rendering)

Hợp đồng của bước 17 "Review shot & sửa". Gồm:

- tài liệu `shot-review.json` (schema `"1.0"`) và bảng `shot_review_versions` ở visual-service; xuất `shot-review-log.csv` đúng mẫu Creator;
- route công khai (api-gateway → visual-service, tiền tố `/v1/projects/{id}/shot-review`), route xuất file, route nội bộ đọc bản chốt;
- **máy đo** tất định: route nội bộ mới của rendering `animation/measure` đo mp4 của shot bằng ffprobe/ffmpeg, trả số liệu thô; visual-service so với timeline và motion-spec của shot, sinh issue `source: machine` (luật `RV-M-*`);
- lượt AI theo shot (tuỳ chọn), vai `shot_review`, bước kênh `visual_shot_review`; AI chỉ nhận **chữ/JSON** (motion-spec, timeline của shot, kết quả máy đo), không nhận ảnh.

AI không đọc ảnh ở contract này; sau này nếu có model đọc ảnh thì thêm lớp 4 mà không đổi schema (issue vẫn `source: ai`). Lỗi thẩm mỹ (ví dụ mẫu SR002 "đường chân trời trông như bề mặt cứng") chỉ Creator thấy khi xem video.

Thiết kế: [`cr-142-shot-review-design.md`](../../aidlc-docs/construction/plans/cr-142-shot-review-design.md). Mockup: `cr-142-shot-review-ui-mockup.html` (mã `SR-*` của máy kiểm trong mockup là tạm; contract này là bản đúng). Quyết định: [ADR-0064](../../aidlc-docs/decisions/ADR-0064-shot-review-measured-evidence-and-fix-via-step-16.md); chủ tài liệu theo [ADR-0063](../../aidlc-docs/decisions/ADR-0063-visual-service-owns-steps-16-21-and-deterministic-shot-builder.md); lưu trữ theo [ADR-0060](../../aidlc-docs/decisions/ADR-0060-versions-table-holds-draft.md).

Bước này **không render và không sửa shot**. Sửa một shot là việc của bước 16 (mở khoá, sửa, render lại, chốt lại); bước 17 chỉ ghi issue, theo dõi trạng thái và quyết định duyệt. Không ghi chéo tài liệu bước 16. Thân và trả về là JSON; lỗi `{"error":"<thông báo tiếng Việt>","code":"<mã>"}`, `code` có thể vắng. Không có event hay outbox (ADR-0060).

## Input

| Input | Bước | Nguồn | Phần dùng |
|---|---|---|---|
| `animation-production.json` | 16 | `animation_production_versions` bản chốt mới nhất (cùng DB; nội bộ là `GET /internal/v1/visual/{id}/animation-production`, [`animation-production-v1.md`](animation-production-v1.md)) | `shots[]`: `shot_id`, `render_path`, `version`, `preview_path`, `duration_seconds`, `rendered_duration_seconds`, `is_static`, `timeline`, `review_note`; `render_settings`; `source_versions` |
| `motion-spec.json` | 13 | `motion_spec_versions`, **đúng bản animation-production ghim** (`source_versions.motion_spec`) | mỗi shot: `actions[]` (`action_id`, `target_asset_id`, `type`, `description`, `start_time_seconds`, `end_time_seconds`, `part`, `to_state`), `start_state`, `end_state` |
| `storyboard.json` | 11 | rendering `GET /internal/v1/visual/{id}/storyboard?version=`, **đúng bản animation-production ghim** | mỗi shot: `composition`, `asset_refs`, `on_screen_text[]` (`text`, `target`, `style`) |
| `visual-concept.json` | 8 | `visual_concept_versions`, **đúng bản storyboard ghim** | bảng màu, ngôn ngữ hình (chữ, cho AI viết issue dễ hiểu); `representation_rules.typography.labels.min_px` (cỡ chữ tối thiểu của nhãn) |
| số đo mp4 | — | rendering `POST /internal/v1/projects/{id}/animation/measure` từ `render_path` | số liệu thô cho luật `RV-M-*`; lưu vào `shots[].measure` của bản nháp |

Bản nháp ghim `input_refs = {animation_production, motion_spec, storyboard, visual_concept, asset_production}`. Chỉ `animation_production` là bản tự chọn; bốn số còn lại là số bản animation-production (và storyboard) đã ghim, chép vào để so chuỗi.

### Cổng vào

Bước 17 chạy khi có bản chốt `animation-production`. Không có → `409 inputs_missing` ("animation-production.json chưa chốt ở bước 16"), ô input hiện "Chưa chạy được" kèm nút "Mở bước 16".

### Phát hiện input đã đổi

- animation-production có bản chốt mới hơn bản ghim → ô `stale`, `RV-INPUT-STALE`, nút "Dùng v{m}" (`POST /inputs/refresh`).
- asset-production hay motion-spec có bản chốt mới hơn bản animation-production ghim (bước 16 chưa chốt lại theo chúng) → `RV-CHAIN`, nút "Mở bước 16".

## Tài liệu `shot-review.json` (schema `"1.0"`)

Tên trường của issue lấy từ mẫu `shot-review-log.csv` của Creator (`issue_id, shot_id, severity, issue, action, status`), cộng `approval_summary`. Trường ghi **mở rộng** là thêm ngoài mẫu.

Đầu tài liệu:

| Trường | Kiểu | Ý nghĩa |
|---|---|---|
| `schema_version` | chuỗi | luôn `"1.0"` |
| `project_id` | chuỗi | id dự án |
| `document_id` | chuỗi | `shot-review-v{version}` |
| `status` | chuỗi | `in_review` ở bản nháp, `locked` ở bản chốt |
| `issues` | mảng | issue, xem dưới (đúng thứ tự cấp mã) |
| `approval_summary` | object hoặc `null` | xem dưới; bản nháp tính lại mỗi lần đọc, bản chốt giữ cố định |
| `shots` | mảng | **mở rộng**; quyết định từng shot, xem dưới |
| `version` | số | **mở rộng** |
| `locked_at` | RFC 3339 hoặc `null` | **mở rộng** |
| `source_versions` | object | **mở rộng**; như `input_refs` |

Mỗi phần tử `issues[]`:

| Trường | Kiểu | Ai ghi | Ý nghĩa |
|---|---|---|---|
| `issue_id` | chuỗi | máy | `SR-nnn`, đếm theo dự án, không cấp lại (mẫu viết `SR001`; dấu gạch theo cách đặt mã của app như `SH-001`, `ANI-001`) |
| `shot_id` | chuỗi | Creator / AI | `SH-nnn`, có trong animation-production ghim |
| `severity` | chuỗi | Creator / AI | `critical`, `major`, `minor` |
| `issue` | chuỗi | Creator / AI | mô tả lỗi thấy được, không rỗng |
| `action` | chuỗi | Creator / AI | cách sửa; có thể rỗng khi đang soạn (máy kiểm báo lỗi) |
| `status` | chuỗi | máy theo thao tác Creator | `open`, `closed` (mẫu) và **mở rộng** `fixing` (đã gửi sang bước 16, chờ bản render mới) |
| `source` | chuỗi | máy | **mở rộng**; `creator`, `machine` hoặc `ai` |
| `rule` | chuỗi | máy | **mở rộng**; mã luật `RV-M-*` khi `source: machine`, `""` khi khác |
| `fix_note` | chuỗi | Creator | **mở rộng**; ghi chú lần gửi sang bước 16 gần nhất, `""` khi chưa gửi |
| `render_version` | số | máy | **mở rộng**; `k` của bản render shot lúc tạo issue |
| `created_at`, `closed_at` | RFC 3339 / `null` | máy | **mở rộng** |
| `history` | mảng | máy | **mở rộng**; `[{at, event, by, render_version, note}]`, `event` ∈ `created`, `edited`, `fix_requested`, `rendered`, `measured`, `closed`, `reopened` (`measured`: lần đo trên render mới, `note` ghi luật còn hay hết); không xoá, chép sang bản sau khi mở khoá |

Mỗi phần tử `shots[]` (**mở rộng**, mỗi shot của animation-production ghim một mục, đúng thứ tự):

| Trường | Kiểu | Ai ghi | Ý nghĩa |
|---|---|---|---|
| `shot_id` | chuỗi | máy | |
| `render_path` | chuỗi | máy | chép từ animation-production ghim |
| `render_version` | số | máy | `version` (`k`) của shot ở animation-production ghim |
| `decision` | chuỗi | Creator | `pending` (Chưa xem), `approve` (Duyệt), `revise` (Cần sửa), `blocked` (Bị chặn) |
| `reviewed_render_version` | số hoặc `null` | máy | `render_version` lúc Creator chọn quyết định; `null` khi `pending` |
| `note` | chuỗi | Creator | ghi chú quyết định |
| `decided_at` | RFC 3339 / `null` | máy | |
| `measure` | object hoặc `null` | máy | số đo lần gần nhất: `{render_version, measured_at, duration_seconds, fps, width, height, has_video, has_audio, black_segments[{start,end}], freeze_segments[{start,end}]}`; `null` khi chưa đo hoặc đo lỗi |
| `measure_error` | chuỗi | máy | `""` khi đo được; thông báo khi rendering trả lỗi (shot vẫn review tay được) |

`approval_summary`:

| Trường | Kiểu | Ý nghĩa |
|---|---|---|
| `approved_shots` | mảng chuỗi | shot `decision = approve`, theo thứ tự shot; bước 18 chỉ nhận các shot này |
| `decision_counts` | object | `{approve, revise, blocked, pending}` |
| `open_issue_counts` | object | `{critical, major, minor}` của issue `open` hoặc `fixing` |
| `approved_by` | chuỗi / `null` | `creator` khi chốt |
| `approved_at` | RFC 3339 / `null` | lúc chốt |
| `note` | chuỗi | ghi chú lúc chốt |

Ví dụ (dữ liệu minh hoạ):

```json
{"schema_version":"1.0","project_id":"black-hole-001","document_id":"shot-review-v1","status":"locked","version":1,
 "locked_at":"2026-12-06T10:12:00Z",
 "source_versions":{"animation_production":1,"motion_spec":2,"storyboard":3,"visual_concept":1,"asset_production":1},
 "shots":[{"shot_id":"SH-001","render_path":"animation/v1/shots/SH-001_v2.mp4","render_version":2,"decision":"approve","reviewed_render_version":2,"note":"","decided_at":"2026-12-06T10:05:00Z"},
          {"shot_id":"SH-004","render_path":"animation/v1/shots/SH-004_v1.mp4","render_version":1,"decision":"revise","reviewed_render_version":1,"note":"","decided_at":"2026-12-06T10:07:00Z"}],
 "issues":[{"issue_id":"SR-001","shot_id":"SH-004","severity":"minor","issue":"Phi hành gia bị cắt mép ở khung cuối.","action":"Lùi vị trí cuối vào trong.","status":"open",
   "source":"ai","fix_note":"","render_version":1,"created_at":"2026-12-06T10:06:00Z","closed_at":null,
   "history":[{"at":"2026-12-06T10:06:00Z","event":"created","by":"ai","render_version":1,"note":""}]}],
 "approval_summary":{"approved_shots":["SH-001"],"decision_counts":{"approve":1,"revise":1,"blocked":0,"pending":0},
   "open_issue_counts":{"critical":0,"major":0,"minor":1},"approved_by":"creator","approved_at":"2026-12-06T10:12:00Z","note":""}}
```

### Xuất CSV đúng mẫu Creator

`GET /v1/projects/{id}/documents/shot-review-log.csv` (cùng `?version=`, `?draft=true` như JSON): đúng 6 cột `issue_id,shot_id,severity,issue,action,status`, mỗi issue một dòng theo thứ tự mã. `status` xuất đúng giá trị (`open`, `fixing`, `closed`). Không có cột `approval_summary` (chỉ có trong JSON).

## Máy đo (lớp 1, không AI)

Chạy tự động khi một shot có render chưa đo (lúc `POST /inputs/refresh` tạo hoặc đổi mục `shots[]`), và khi Creator bấm "Đo lại" (`POST /shots/{shot}/measure`). Đo tuần tự từng shot, đồng bộ với request.

1. visual-service gọi rendering `animation/measure` với `render_path`; ghi số đo vào `shots[].measure`.
2. visual-service so số đo với `duration_seconds`, `render_settings` của animation-production ghim, `timeline.tracks` của shot, action của motion-spec và `on_screen_text` của storyboard, theo bảng luật dưới. Không phán đoán thẩm mỹ.
3. Mỗi luật vi phạm thành **một issue** `source: machine`, `rule: RV-M-*`, `status: open`; `issue` và `action` là câu mẫu của luật (Creator sửa được như issue khác). Đã có issue `open`/`fixing` cùng `shot_id` + `rule` thì không thêm issue mới, chỉ thêm `history` `measured`. Luật không còn vi phạm trên render mới thì issue cũ giữ trạng thái, thêm `history` `measured` ghi "máy đo không còn thấy"; Creator bấm "Đã xử lý". Máy không tự đóng issue.

Luật (ngưỡng là **đề xuất, chưa đo** trên render thật; đặt ở cấu hình visual-service, đổi ngưỡng không đổi schema):

| Mã luật | Mức issue | So gì | Ngưỡng đề xuất | `issue` mẫu |
|---|---|---|---|---|
| `RV-M-NO-VIDEO` | critical | `has_video` | phải `true` | "{shot}: file không có hình." |
| `RV-M-DURATION` | major | `measure.duration_seconds` với `duration_seconds` của motion-spec | lệch ≤ 1 / `fps` | "{shot}: mp4 dài {a} s, lịch {b} s." |
| `RV-M-FORMAT` | major | `width`, `height`, `fps` với `render_settings` | bằng nhau | "{shot}: mp4 {w}×{h} {fps} fps, cài đặt {W}×{H} {FPS} fps." |
| `RV-M-AUDIO` | minor | `has_audio` | `false` (shot bước 16 không âm thanh) | "{shot}: mp4 có tiếng, shot không được có tiếng." |
| `RV-M-BLACK` | major | `black_segments` | không đoạn đen ≥ 0,1 s (`blackdetect`, `pix_th` 0,10) | "{shot}: khung đen {start}–{end} s." |
| `RV-M-FREEZE` | major; chỉ báo khi đoạn đứng yên chồng lên khoảng chạy của một track (đoạn ngoài mọi track không thành issue) | `freeze_segments` với `[start_time_seconds; end_time_seconds]` của `timeline.tracks` | không đoạn đứng yên ≥ 1,0 s (`freezedetect`, `noise` −60 dB) trong lúc có action; shot `is_static` bỏ luật | "{shot}: hình đứng yên {start}–{end} s trong lúc {act} phải chạy." |
| `RV-M-ACTION-TIMING` | major | mỗi track với action cùng `action_id` ở motion-spec; `end_time_seconds` của track với `measure.duration_seconds` | lệch ≤ 1 / `fps` ở đầu và cuối; track không kết thúc sau cuối file | "{shot}: {act} kết thúc ở {a} s, lịch {b} s." |
| `RV-M-TEXT-TIME` | minor | mỗi nhãn `on_screen_text`: thời gian nhãn hiện (khoảng tài sản `target` hiện theo timeline, cắt theo `measure.duration_seconds`) với thời gian đọc tối thiểu | ≥ max(1,5 s; số từ ÷ 3 từ/giây) | "{shot}: nhãn “{text}” hiện {a} s, cần ít nhất {b} s để đọc." |

Ghi chú:

- `RV-M-TEXT-TIME` chỉ đo **thời gian** hiện. Cỡ chữ `min_px` (từ visual-concept `representation_rules.typography.labels.min_px`) do bộ dựng bước 16 đảm bảo theo tỉ lệ phóng sân khấu; máy đo không đọc pixel nên không kiểm cỡ chữ thật.
- Khoảng tài sản hiện lấy từ track của `target` (ẩn/hiện, độ mờ) trong timeline; không có track đổi độ mờ thì coi như hiện cả shot.
- Máy đo không thấy lỗi thẩm mỹ, bố cục hay màu; những lỗi đó Creator ghi tay.

## Máy kiểm

Chạy mỗi lần đọc toàn màn và mỗi lần ghi. Mục `{code, level, shot_id, issue_id, text}`; `level` ∈ `error`, `pending` (việc review còn dở, chặn chốt), `warning`. Lỗi và `pending` chặn chốt; cảnh báo không chặn.

| Mã | Mức | Luật | Thông điệp |
|---|---|---|---|
| `RV-INPUT-STALE` | lỗi | `animation_production` ghim = bản chốt mới nhất | "animation-production.json đã chốt v{m}, bước này đang dùng v{n}. Bấm “Dùng v{m}”." |
| `RV-CHAIN` | lỗi | asset-production và motion-spec mà animation-production ghim là bản chốt mới nhất của chúng | "{file} đã chốt v{m}, animation-production v{n} render theo v{k}. Mở bước 16, dùng bản mới, render lại rồi chốt lại." |
| `RV-SHOT-REF` | lỗi | `shot_id` của issue có trong animation-production ghim | "{issue} gắn với {shot}, shot này không có trong animation-production v{n}." |
| `RV-NO-ACTION` | lỗi | issue chưa đóng có `action` không rỗng | "{issue} ({shot}) chưa có cách sửa." |
| `RV-APPROVE-BLOCKED` | lỗi | shot `approve` không có issue `critical`/`major` đang `open` hay `fixing` | "{shot} “Duyệt” nhưng còn {issue} ({severity}) chưa đóng." |
| `RV-RENDER-CHANGED` | lỗi | shot có quyết định thì `reviewed_render_version` = `render_version` | "{shot} được quyết định trên render v{a}, đang có render v{b}. Xem lại bản mới." |
| `RV-UNREVIEWED` | chưa xong | mọi shot có quyết định (khác `pending`) | "{shots} chưa có quyết định." |
| `RV-BLOCKING-OPEN` | chưa xong | không còn issue `critical`/`major` đang `open` hay `fixing` | "{n} issue critical/major chưa đóng: {ids}." |
| `RV-FIX-RENDERED` | cảnh báo | — (báo mỗi issue `fixing` mà shot đã có render mới hơn lần gửi sửa) | "{shot} đã có render v{k}; xem lại rồi bấm “Đã xử lý” cho {issue}." |
| `RV-MINOR-OPEN` | cảnh báo | shot `approve` không có issue `minor` chưa đóng | "{shot} đã duyệt, còn {ids} (minor) chưa đóng." |
| `RV-NOT-APPROVED` | cảnh báo | — (báo khi có shot `revise`/`blocked`) | "{shots} không vào approved_shots; bước 18 sẽ không nhận." |
| `RV-NO-ISSUE` | cảnh báo | shot `revise`/`blocked` có ít nhất một issue chưa đóng | "{shot} “{Cần sửa|Bị chặn}” nhưng không có issue nào chưa đóng giải thích." |
| `RV-NONE-APPROVED` | cảnh báo | `approved_shots` không rỗng | "Chưa có shot nào được duyệt; bước 18 không có gì để dựng." |

Điều kiện chốt (`blockers[]`): có bản nháp; qua cổng vào; không mục `error` hay `pending`; không lượt AI đang chạy; khác bản chốt trước (so `shots[].decision`, `reviewed_render_version`, `note`, `issues`, `input_refs`).

Không bắt mọi shot phải "Duyệt": shot `revise`/`blocked` vẫn chốt được, chỉ không vào `approved_shots` (`RV-NOT-APPROVED`).

## Bảng (visual-db)

`shot_review_versions` (ADR-0060): `project_id TEXT, version INTEGER` (khoá chính), `status TEXT` (`draft`/`locked`), `doc JSONB` (bản nháp: `{shots, issues}`; bản chốt: tài liệu đầy đủ), `input_refs JSONB`, `next_issue_seq INTEGER`, `revision INTEGER`, `note TEXT`, `created_at, updated_at, locked_at TIMESTAMPTZ`, `locked_by TEXT`. Chỉ mục duy nhất một phần `(project_id) WHERE status = 'draft'`. Dòng `locked` không sửa. Không bảng con (không worker nào ghi từng dòng).

Cột `project_visual.shot_review_model` (`''` = mặc định của bước `visual_shot_review`). Xoá dự án xoá mọi dòng của bảng.

## Route công khai (`/v1/projects/{id}/shot-review`)

Mọi route ghi nhận `revision` (`{…, revision}`) khi ghi bản nháp và trả toàn màn như `GET /`; `revision` khác → `409 draft_changed`.

| Method | Đường dẫn | Thân | Thành công | Lỗi |
|---|---|---|---|---|
| GET | `/` | — | `200` toàn màn (không gọi máy đo) | `502` rendering không trả lời (đọc storyboard) |
| POST | `/inputs/refresh` | — | `200`; chưa có bản nào thì tạo bản nháp v1 (mọi shot `pending`); ghim animation-production chốt mới nhất; thêm/bỏ mục `shots[]`; shot có `render_version` hay `render_path` khác bản đang ghim về `pending` (`reviewed_render_version` giữ), mọi issue của shot đó giữ nguyên trạng thái và thêm `history` `rendered`; shot khác giữ quyết định; shot có render chưa đo thì đo (§Máy đo) | `409 inputs_missing`, `review_locked`, `unit_running` |
| PUT | `/model` | `{model}` | `200`; `''` = mặc định | `400` |
| PUT | `/shots/{shot}/decision` | `{decision, note, revision}` | `200`; ghi `reviewed_render_version`, `decided_at` | `400` giá trị lạ; `404`; `409 shot_has_blocking_issue` (`approve` khi còn issue critical/major chưa đóng), `review_locked`, `review_no_draft`, `draft_changed` |
| POST | `/shots/{shot}/measure` | `{revision}` | `200`; đo lại mp4 của shot, ghi `measure`, thêm issue máy hoặc `history` theo §Máy đo. Rendering lỗi → `200`, `measure: null`, `measure_error` có thông báo | `404`; `409 review_locked`, `review_no_draft`, `draft_changed` |
| POST | `/shots/{shot}/review` | `{note}` | `200`; lượt AI của shot (qua `/visual/ai-runs`, xem trước rồi áp dụng). Áp dụng thêm mọi issue trong câu trả lời (`open`, `source: ai`); giao diện bỏ issue Creator không chọn bằng cách gửi lại câu trả lời đã lọc qua `/visual/ai-runs/{rid}/reply`. Không đổi quyết định, không đụng issue đã có | `404`; `409 inputs_outdated`, `review_locked`, `review_no_draft`, `unit_running`, `draft_changed_since_preview`, `run_cancelled`; `502` |
| POST | `/issues` | `{shot_id, severity, issue, action, revision}` | `200`; cấp `SR-nnn`, `source: creator`, `status: open` | `400`; `409 review_locked`, `review_no_draft`, `draft_changed` |
| PUT | `/issues/{issue}` | `{shot_id?, severity?, issue?, action?, revision}` | `200`; `issue_id`, `source`, `status` giữ; thêm `history` `edited` | `400`; `404`; `409` như trên |
| POST | `/issues/{issue}/close` | `{note, revision}` | `200`; `open`/`fixing` → `closed` ("Đã xử lý") | `404`; `409 issue_closed`, như trên |
| POST | `/issues/{issue}/reopen` | `{note, revision}` | `200`; `closed`/`fixing` → `open` | `404`; `409 issue_open`, như trên |
| DELETE | `/issues/{issue}` | — | `200`; chỉ issue `open` chưa từng `fix_requested` (issue máy cũng xoá được; lần đo sau thấy lại thì sinh lại) | `404`; `409 issue_has_history`, như trên |
| POST | `/shots/{shot}/fix` | `{issue_ids[], note, revision}` | `200 {state, fix:{step:16, shot_id, note}}`; issue chọn (`open` hoặc `fixing`, cùng shot) → `fixing`, ghi `fix_note`, thêm `history` `fix_requested`. Không ghi gì vào bước 16 | `400` danh sách rỗng, issue khác shot hay đã đóng; `404`; `409 review_locked`, `review_no_draft`, `draft_changed` |
| POST | `/lock` | `{note}` | `200`; ghi `approval_summary` (`approved_by: creator`, `approved_at`, `note`) | `409 checks_failed` (kèm `blockers[]`), `nothing_changed`, `review_no_draft` |
| POST | `/unlock` | — | `200`; bản nháp `version + 1` chép `shots`, `issues` (kể cả `history`); `approval_summary` tính lại | `409 review_draft_exists`, `review_not_locked` |
| GET | `/versions/{n}` | — | `200 {version, status, note, locked_at, input_refs, document}` | `400`; `404` |

Toàn màn (`GET /`): `inputs[]` (`{input, file, step, version, latest_version, state}`; `input` ∈ `animation_production`, `motion_spec`, `storyboard`, `visual_concept`; `state` ∈ `locked`, `missing`, `stale`), `can_run`, `run_blocker`, `status` (`empty`, `draft`, `locked`), `version`, `revision`, `document`, `shots[]` (phần tử `shots[]` của tài liệu cộng `duration_seconds`, `is_static`, `video_url` (`/v1/projects/{id}/animation/v{n}/shots/<file>` của bước 16), `preview_url`, `newer_render_version` (có khi animation-production chốt mới hơn đổi shot này, ngược lại `null`), `open_issue_ids[]`, `can_approve`), `checks[]`, `error_count`, `pending_count`, `warning_count`, `blockers[]`, `can_lock`, `can_continue` (có bản chốt và `approved_shots` không rỗng), `review_running[]` (shot đang có lượt AI), `locked_version`, `locked_at`, `versions[]` (`{version, note, locked_at, approved_count}`), `model`, `default_model`, `models[]`, `channel` (kênh `api`/`extension`/`manual` đang áp cho bước `visual_shot_review` theo cài đặt AI của llm-service).

### Xuất file

- `GET /v1/projects/{id}/documents/shot-review.json`: bản chốt mới nhất (`attachment`); `?version={n}`; `?draft=true` bản nháp kèm `approval_summary` tính tại lúc đọc. `404` khi không có.
- `GET /v1/projects/{id}/documents/shot-review-log.csv`: như trên, dạng CSV của Creator.
- Video shot phát qua route của bước 16 (`/v1/projects/{id}/animation/v{n}/shots/{file}`); bước 17 không thêm route phát file.

## Lượt AI theo shot

- Vai `shot_review`, bước kênh `visual_shot_review`, qua `/v1/projects/{id}/visual/ai-runs` ([`ai-runs-v1.md`](ai-runs-v1.md)); cờ đang chạy `{scope: "shot_review", key: shot_id}`.
- Web-gui chạy hàng đợi theo shot Creator chọn (mặc định: shot `pending`), theo thứ tự shot; lượt kế chỉ mở khi lượt trước `applied` hoặc `cancelled`; đóng hộp thoại thì dừng hàng.
- Lượt AI là tuỳ chọn; bước 17 dùng được hoàn toàn không có AI.
- Prompt nhận (chỉ chữ/JSON): shot ở motion-spec (action đầy đủ kèm `description`, `start_state`, `end_state`, thời lượng), `timeline` JSON của shot ở animation-production ghim, `on_screen_text` và bố cục khung storyboard, bảng màu và ngôn ngữ hình của visual-concept, `shots[].measure` và các issue `source: machine` của shot, issue đã có của shot (để không lặp), `review_note` của bước 16, ghi chú của Creator; thêm `{{stage}}` (sân khấu) và `{{param_table}}` (khoá, kiểu, khoảng và mặc định của tham số theo loại action) lấy từ cùng từ vựng timeline của bước 16, `{{measure_rules}}` (luật `RV-M-*` với ngưỡng của chính cấu hình máy đo) và cỡ chữ `min_px` của nhãn từ visual-concept `representation_rules.typography.labels.min_px`. Lời prompt do Creator duyệt.
- Việc của AI: viết phát hiện của máy đo thành issue dễ hiểu kèm cách sửa (sửa gì trong timeline bước 16), và chỉ ra chỗ timeline lệch mô tả action. AI không thấy hình; `/v1/chat` dùng như các vai chữ khác, mọi kênh (`api`, `extension`, `manual`) chạy được.
- Reply: `{"shot_id":"SH-004","issues":[{"severity":"major","issue":"…","action":"…"}]}`. Khoá lạ, `shot_id` khác shot của lượt, `severity` lạ, `issue` rỗng → `502`, không ghi. `issues: []` hợp lệ (AI không thấy thêm gì).
- Xem trước: `{shot_id, render_version, issues[], revision}`. Áp dụng: `revision` của bản nháp đã đổi hoặc shot đã có `render_version` khác → `409 draft_changed_since_preview`.

## Route nội bộ

### visual-service

- `GET /internal/v1/visual/{project_id}/shot-review`: tài liệu chốt mới nhất; `?version={n}`. `404` khi chưa chốt. Bước 18 dùng `approval_summary.approved_shots` và `shots[].render_path`, so `source_versions.shot_review` của mình với bản chốt mới nhất; không có event.

### rendering: `POST /internal/v1/projects/{project_id}/animation/measure`

Thân `{video_path}` (`video_path` tuyệt đối, dưới `/shared/{project_id}/animation/`). Đồng bộ, không ghi file, không phán quyết. Chạy `ffprobe` (luồng, thời lượng, kích thước, fps) và một lượt `ffmpeg` với `blackdetect` và `freezedetect` (tham số lọc như bảng luật; đổi là đổi contract).

`200 {"duration_seconds", "fps", "width", "height", "has_video", "has_audio", "video_codec", "black_segments":[{"start","end"}], "freeze_segments":[{"start","end"}]}`; số giây làm tròn 3 chữ số; đoạn chưa kết thúc ở cuối file thì `end` = `duration_seconds`. Đường dẫn ngoài thư mục hay thân hỏng → `400`; file không có → `404`; ffprobe không đọc được file → `422`; ffmpeg không chạy được → `503`.

## Bảng mã lỗi HTTP (visual-service)

| HTTP | `code` | Khi nào |
|---|---|---|
| `400` | — | thân hỏng; trường lạ; giá trị ngoài danh sách; số phiên bản sai; danh sách issue gửi sửa rỗng hay sai shot |
| `404` | — | shot, issue, phiên bản lạ; chưa chốt (nội bộ, xuất file) |
| `409` | `inputs_missing` | chưa có bản chốt animation-production ("animation-production.json chưa chốt ở bước 16") |
| `409` | `inputs_outdated` | animation-production có bản chốt mới hơn bản đang ghim (chặn AI) |
| `409` | `review_locked`, `review_no_draft`, `review_draft_exists`, `review_not_locked` | sai trạng thái bản nháp/chốt |
| `409` | `shot_has_blocking_issue` | chọn "Duyệt" khi shot còn issue critical/major chưa đóng ("{shot} còn {ids} chưa đóng.") |
| `409` | `issue_closed`, `issue_open`, `issue_has_history` | sai trạng thái issue |
| `409` | `unit_running`, `draft_changed_since_preview`, `run_cancelled` | lượt AI |
| `409` | `draft_changed` | bản nháp vừa được ghi ở request khác |
| `409` | `checks_failed`, `nothing_changed` | chốt |
| `502` | — | AI trả lời không dùng được; rendering (đọc storyboard) hay llm-service không trả lời |
