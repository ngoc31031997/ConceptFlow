# animatic-review v1 (visual-service)

Hợp đồng của bước 14 "Animatic & duyệt tiền kỳ" ở visual-service: tài liệu `animatic-review.json` (schema `"1.0"`), bảng `animatic_review_versions` và `animatic_builds`, route công khai (api-gateway → visual-service, tiền tố `/v1/projects/{id}/animatic-review`), route xuất và phát file, đường dựng animatic (visual-service → orchestrator → video-assembly) và route mới ở authoring-service cho giọng tạm. Thiết kế: [`cr-139-animatic-review-design.md`](../../aidlc-docs/construction/plans/cr-139-animatic-review-design.md). Quyết định: [ADR-0061](../../aidlc-docs/decisions/ADR-0061-animatic-video-built-by-video-assembly.md). Lưu trữ theo ADR-0060.

Thân JSON; lỗi `{"error":"<thông báo tiếng Việt>","code":"<mã>"}`, `code` có thể vắng.

## Input

| Input | Bước | Nguồn | Phần dùng |
|---|---|---|---|
| `motion-spec.json` | 13 | `motion_spec_versions` bản chốt ([`motion-spec-v1.md`](motion-spec-v1.md)) | `shots[]`: `shot_id`, `duration_seconds`, `transition_out`, `narration_sync`, `frame_path`, `script_refs`, `actions`, `start_state`, `end_state`; `timing.total_planned_seconds`; `source_versions.storyboard`, `.script` |
| `storyboard.json` | 11 | rendering `GET /internal/v1/visual/{id}/storyboard`, bản motion-spec đã ghim | mô tả shot (cho AI rà) |
| `script-final.json` | 7 | authoring `GET /internal/v1/authoring/{id}/script-versions/latest` | chữ câu `b{k}.{n}` |
| `visual-concept.json` | 8 | `visual_concept_versions` | nhịp, ngôn ngữ hình (cho AI rà) |
| `voiceover-temp.wav` | 14 | giọng từng câu ở authoring (`voice-lines/ensure`) | trạng thái đủ/thiếu câu |

## Tài liệu `animatic-review.json` (schema `"1.0"`)

Dựng từ mockup đã chốt (không có mẫu JSON riêng của Creator cho bước này). Trường ghi **mở rộng** là trường máy cần thêm.

| Trường | Kiểu | Ý nghĩa |
|---|---|---|
| `schema_version` | chuỗi | `"1.0"` |
| `project_id` | chuỗi | id dự án |
| `document_id` | chuỗi | `animatic-review-v{version}` |
| `status` | chuỗi | `in_review` (nháp), `locked` |
| `animatic` | object hoặc `null` | bản dựng đang dùng, xem dưới; `null` khi chưa dựng |
| `issues` | mảng | vấn đề, xem dưới |
| `decision` | `approve`, `revise` hoặc `null` | quyết định duyệt tiền kỳ |
| `approval` | object hoặc `null` | `{approved_by:"creator", approved_at, note}`; có khi chốt |
| `version` | số | **mở rộng** |
| `locked_at` | RFC 3339 hoặc `null` | **mở rộng** |
| `source_versions` | object | **mở rộng**; `{motion_spec, storyboard, script, visual_concept}` |

`animatic`: `animatic_path` (đường dẫn dưới `/shared/{project_id}/`, ví dụ `animatic/animatic-v3.mp4`), `voiceover_temp_path` (`animatic/voiceover-temp-v3.wav`), `duration_seconds` (đo từ file), `target_duration_seconds` (`timing.total_planned_seconds` của motion-spec), `built_at`, `summary` (AI/Creator); **mở rộng** `build_no`, `voice_id`, `shots[] {shot_id, start_seconds, end_seconds}`.

Mỗi phần tử `issues[]`: `issue_id` (`ANI-nnn`, máy cấp, không cấp lại), `severity` ∈ `major, minor`, `category` ∈ `clarity, pacing, transition, duration, audio_sync, missing_visual`, `shot_ids[]` (≥ 1), `description`, `recommended_action`, `status` ∈ `open, resolved`; **mở rộng** `source` ∈ `ai, creator`, `fix_step` ∈ `7, 11, 12, 13` hoặc `null`.

Ví dụ (dữ liệu minh hoạ):

```json
{"schema_version":"1.0","project_id":"black-hole-001","document_id":"animatic-review-v1","status":"in_review","version":1,"locked_at":null,
 "source_versions":{"motion_spec":2,"storyboard":3,"script":4,"visual_concept":1},
 "animatic":{"animatic_path":"animatic/animatic-v1.mp4","voiceover_temp_path":"animatic/voiceover-temp-v1.wav","duration_seconds":26.0,"target_duration_seconds":25.0,
   "built_at":"2026-12-05T13:58:00Z","build_no":1,"voice_id":"vi-VN-HoaiMyNeural",
   "shots":[{"shot_id":"SH-001","start_seconds":0,"end_seconds":5},{"shot_id":"SH-002","start_seconds":5,"end_seconds":12}],
   "summary":"Mạch nội dung rõ, cần điều chỉnh nhịp đoạn so sánh hai góc nhìn."},
 "issues":[{"issue_id":"ANI-001","severity":"major","category":"clarity","shot_ids":["SH-002"],"description":"Hai góc nhìn xuất hiện quá nhanh.",
   "recommended_action":"Tăng thời gian giữ và bổ sung nhãn.","status":"open","source":"ai","fix_step":13}],
 "decision":"revise","approval":null}
```

## Máy kiểm

Chạy mỗi lần đọc toàn màn và mỗi lần ghi. Mục `{code, level, issue_id, shot_id, text}`; `level` ∈ `error`, `warning`.

| Mã | Mức | Luật |
|---|---|---|
| `AR-INPUT-STALE` | lỗi | input ghim = bản chốt mới nhất |
| `AR-NO-ANIMATIC` | lỗi | có bản dựng `ready` |
| `AR-STALE` | lỗi | bản dựng mới nhất khớp `input_refs` và `voice_hash` hiện tại |
| `AR-SHOT-REF` | lỗi | `shot_ids` có trong motion-spec đã ghim |
| `AR-OPEN-MAJOR` | lỗi khi `decision = approve` | không còn `major` đang `open` |
| `AR-DECISION` | lỗi | có `decision` |
| `AR-REVISE-EMPTY` | lỗi | `decision = revise` ⇒ ít nhất một vấn đề `open` |
| `AR-DURATION` | cảnh báo | `|duration_seconds − target_duration_seconds|` ≥ 0,1 s |
| `AR-VOICE-OVERLAP` | cảnh báo | câu bắt đầu trước khi câu trước đọc xong |
| `AR-VOICE-OVERRUN` | cảnh báo | lời của shot đọc quá hết shot |

Thông điệp: xem design §10. Điều kiện chốt (`blockers[]`): có bản nháp; motion-spec đã chốt; không lỗi; không bản dựng/lượt AI đang chạy; khác bản chốt trước.

## Bảng (visual-db)

`animatic_review_versions`: `project_id TEXT, version INTEGER` (khoá chính), `status TEXT` (`draft`/`locked`), `doc JSONB`, `input_refs JSONB` (`{motion_spec, storyboard, script, visual_concept}`), `next_issue_seq INTEGER`, `revision INTEGER`, `note TEXT`, `created_at, updated_at, locked_at TIMESTAMPTZ`, `locked_by TEXT`. Chỉ mục duy nhất một phần `(project_id) WHERE status = 'draft'`. Dòng `locked` không sửa.

`animatic_builds`: `project_id TEXT, build_no INTEGER` (khoá chính), `status TEXT` (`pending`, `running`, `ready`, `failed`), `plan JSONB`, `input_refs JSONB` (`{motion_spec, storyboard, script, voice_hash}`), `animatic_path, voiceover_temp_path TEXT`, `duration_seconds DOUBLE PRECISION`, `error TEXT`, `requested_at, finished_at TIMESTAMPTZ`.

Cột `project_visual.animatic_review_model` (`''` = mặc định của bước `visual_animatic`). Xoá dự án xoá mọi dòng của cả hai bảng.

## Route công khai (`/v1/projects/{id}/animatic-review`)

Mọi route ghi trả toàn màn như `GET /`.

| Method | Đường dẫn | Thân | Thành công | Lỗi |
|---|---|---|---|---|
| GET | `/` | — | `200` toàn màn | `502` rendering/authoring không trả lời |
| POST | `/inputs/refresh` | — | `200`; không có bản nào thì tạo bản nháp v1; ghim input vào bản chốt mới nhất | `409 inputs_missing`, `review_locked` |
| POST | `/voice` | `{force}` | `200`; gọi `voice-lines/ensure` (đọc câu còn thiếu; `force` đọc lại mọi câu) | `409 review_no_draft`, `review_locked`; `502` authoring; `503` chưa nối đường đọc giọng |
| POST | `/build` | — | `200`; thêm dòng `animatic_builds` `pending`, gửi orchestrator | `409 inputs_missing`, `inputs_outdated`, `voice_not_ready`, `frames_missing`, `build_running`, `review_locked`, `review_no_draft`; `502` orchestrator |
| PUT | `/summary` | `{summary}` | `200` | `409 review_locked`, `review_no_draft`, `no_animatic` |
| POST | `/issues` | `{severity, category, shot_ids, description, recommended_action, fix_step}` | `200`; cấp `ANI-nnn`, `source: creator`, `status: open` | `400`; `409 review_locked`, `review_no_draft` |
| PUT | `/issues/{issue}` | các trường trên + `status` (`open`, `resolved`) | `200`; `issue_id` và `source` giữ nguyên | `400`; `404`; `409` như trên |
| DELETE | `/issues/{issue}` | — | `200` | `404`; `409` như trên |
| POST | `/review` | `{note}` | `200`; lượt AI (qua `/visual/ai-runs`: xem trước rồi áp dụng). Xem trước: `{summary, issues[{…, unknown_shots[]}], revision, build_no}`. Áp dụng thêm **mọi** vấn đề trong câu trả lời (mở, `source: ai`) và thay `summary`; giao diện bỏ mục Creator không chọn bằng cách gửi lại câu trả lời đã lọc qua `/visual/ai-runs/{rid}/reply` trước khi áp dụng | `409 inputs_outdated`, `animatic_stale`, `no_animatic`, `unit_running`, `draft_changed_since_preview`, `run_cancelled`, `review_locked`; `502` |
| PUT | `/decision` | `{decision}`: `approve`, `revise` hoặc `null` (xoá) | `200` | `400`; `409 review_locked`, `review_no_draft` |
| POST | `/lock` | `{note}` | `200` | `409 checks_failed` (kèm `blockers[]`), `nothing_changed`, `review_no_draft` |
| POST | `/unlock` | — | `200`; bản nháp `version + 1` chép từ bản chốt mới nhất, `decision` và `approval` về `null` | `409 review_draft_exists`, `review_not_locked` |
| GET | `/versions/{n}` | — | `200 {version, status, note, locked_at, input_refs, document}` | `400`; `404` |
| PUT | `/model` | `{model}` | `200` | `400` |

Toàn màn: `inputs[]` (`{input, file, step, version, latest_version, state}`; `input` ∈ `motion_spec`, `storyboard`, `script`, `visual_concept`, `voiceover_temp`; `state` ∈ `locked`, `missing`, `stale`; ô `voiceover_temp` có `state` ∈ `ready`, `reading`, `missing` và thêm `lines_ready`, `lines_total`, `voice_id`), `can_build`, `build_blocker`, `build` (bản dựng mới nhất: `{build_no, status, error, requested_at, finished_at}`; quá 10 phút chưa có kết quả thì hiện `failed`), `status` (`empty`, `draft`, `locked`), `version`, `revision`, `document`, `checks[]`, `error_count`, `warning_count`, `blockers[]`, `can_lock`, `can_continue` (bản chốt mới nhất có `decision = approve`), `review_running`, `locked_version`, `locked_at`, `versions[]` (`{version, note, locked_at, decision}`; `decision` chỉ có ở bản mới nhất), `model`, `default_model`, `models[]`. Đọc toàn màn chỉ hỏi authoring trạng thái giọng (`report_only`), không gửi lệnh đọc.

### Xuất và phát file

- `GET /v1/projects/{id}/documents/animatic-review.json`: bản chốt mới nhất (`attachment`); `?version={n}`; `?draft=true`. `404` khi không có.
- `GET /v1/projects/{id}/animatic/{file}` (api-gateway, đọc thẳng `/shared/{id}/animatic/`): chỉ tên `animatic-v{n}.mp4` hoặc `voiceover-temp-v{n}.wav`; có Range; tên khác `400`, không có `404`.

## Route nội bộ

- `GET /internal/v1/visual/{project_id}/animatic-review`: bản chốt mới nhất; `?version={n}`; `404` khi chưa chốt. Bước 15 dùng `decision`.
- `POST /internal/v1/visual/{project_id}/animatic/builds/{n}/result` (orchestrator gọi): `{status:"ready"|"failed", animatic_path, voiceover_temp_path, duration_seconds, error}` → `204`. Đường dẫn tuyệt đối dưới `/shared/{project_id}/`; tài liệu lưu phần tương đối. Build không có → `404`; đã có kết quả → `409 build_finished` (orchestrator coi cả hai là không còn gì để ghi, không thử lại). `ready` thiếu đường dẫn hoặc thời lượng → `400`. Bản `ready` thành `animatic` của bản nháp (giữ `summary`); không có bản nháp thì chỉ ghi vào build.

## Giọng tạm: authoring-service (route mới)

`POST /internal/v1/authoring/{project_id}/voice-lines/ensure` `{script_version, line_ids[], force, report_only}` → `200 {voice_id, lines:[{line_id, state, audio_path, duration_seconds, error}]}`. Câu chưa có file, khác chữ ở bản `script_version`, khác giọng dự án, hỏng, hoặc `force` → đặt `pending` (chữ của bản `script_version`) và gọi `draft-voice` của orchestrator như `script/speak`; câu đang chờ hoặc vừa gửi thì giữ. `report_only` không gửi gì, chỉ báo (câu chưa có bản đọc đúng chữ và giọng là `none`). `script_version` không có → `404`; `line_ids` rỗng hoặc có mã không có trong bản đó → `400`; chưa nối đường đọc giọng → `503`. `state` ∈ `none, pending, running, ready, failed`.

## Dựng animatic: orchestrator và video-assembly

`POST /internal/v1/projects/{project_id}/animatic` (visual-service → orchestrator) `{build_no, plan}` → `202`. Orchestrator gửi lệnh ngoài saga, chờ sự kiện rồi gọi route `result` của visual-service; lệnh không tới được video-assembly → gọi `result` với `failed`.

Lệnh `assemble_animatic` (queue `video_assembly.commands`), envelope như `assemble_video`; `payload`:

```json
{"event_type":"assemble_animatic","build_no":3,
 "output":{"video_path":"/shared/{id}/animatic/animatic-v3.mp4","voice_path":"/shared/{id}/animatic/voiceover-temp-v3.wav","height":480,"fps":30},
 "shots":[{"shot_id":"SH-001","frame_path":"/shared/{id}/storyboard/…/SH-001.png","start_seconds":0,"duration_seconds":5,
   "transition_out":{"type":"cut","duration_seconds":0}}],
 "lines":[{"line_id":"b1.1","shot_id":"SH-001","audio_path":"/shared/{id}/audio/b1-1_….wav","start_seconds":0.5,"duration_seconds":3.2}],
 "labels":true}
```

`lines[].shot_id`, `lines[].duration_seconds` để máy kiểm và AI đọc; video-assembly không dùng. video-assembly kiểm mọi đường dẫn nằm trong `/shared/{project_id}/`, mọi file tồn tại, shot liên tục (`start_seconds` = tổng thời lượng trước), chuyển cảnh đúng (shot cuối không có, `fade`/`dissolve` không dài hơn hai shot nó nối), câu bắt đầu trong animatic, rồi dựng. Kế hoạch sai → `animatic_assembly_failed` kèm lý do; thiếu `build_no` → bỏ lệnh (không có bản dựng để báo). Sự kiện (outbox, `orchestrator.events`): `{event_type:"animatic_assembled", build_no, video_path, voice_path, duration_seconds}` hoặc `{event_type:"animatic_assembly_failed", build_no, error_message}`. Lệnh bị dead-letter chỉ làm hỏng bản dựng đó, không chạm saga.

## Bảng mã lỗi HTTP

| HTTP | `code` | Khi nào |
|---|---|---|
| `400` | — | thân hỏng; trường lạ; giá trị ngoài danh sách; số phiên bản sai |
| `404` | — | vấn đề, phiên bản, bản dựng lạ; chưa chốt (nội bộ, xuất file) |
| `409` | `inputs_missing` | motion-spec chưa chốt ("motion-spec.json chưa chốt ở bước 13") |
| `409` | `inputs_outdated` | input có bản chốt mới hơn bản đang ghim |
| `409` | `voice_not_ready` | còn câu chưa có giọng tạm |
| `409` | `frames_missing` | shot chưa có khung storyboard (thông báo liệt kê shot) |
| `409` | `build_running` | đang có bản dựng chưa xong |
| `409` | `no_animatic`, `animatic_stale` | rà AI hay sửa tóm tắt khi chưa có bản dựng / bản dựng cũ |
| `409` | `review_locked`, `review_no_draft`, `review_draft_exists`, `review_not_locked` | sai trạng thái bản nháp/chốt |
| `409` | `unit_running`, `draft_changed_since_preview`, `run_cancelled` | lượt AI |
| `409` | `draft_changed` | bản nháp vừa được ghi ở request khác |
| `409` | `build_finished` | kết quả thứ hai cho một bản dựng (route nội bộ) |
| `409` | `checks_failed`, `nothing_changed` | chốt |
| `502` | — | AI trả lời không dùng được; authoring không trả lời về giọng; orchestrator không nhận lệnh dựng (bản dựng ghi `failed`); service khác không trả lời |
| `503` | — | chưa nối đường đọc giọng |
