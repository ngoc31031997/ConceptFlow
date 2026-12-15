# edit-manifest v1 (visual-service + orchestrator + video-assembly)

Hợp đồng của bước 18 "Dựng & compositing". Gồm:

- tài liệu `edit-manifest.json` (schema `"1.0"`), bảng `edit_manifest_versions`, bảng con `edit_timeline` và nhật ký `edit_builds` ở visual-service;
- route công khai (api-gateway → visual-service, tiền tố `/v1/projects/{id}/edit-manifest`), route xuất file, phát file, route nội bộ đọc bản chốt;
- đường dựng picture lock: visual-service → orchestrator → video-assembly (`assemble_picture_lock`) → orchestrator → visual-service.

Thiết kế: [`cr-143-edit-manifest-design.md`](../../aidlc-docs/construction/plans/cr-143-edit-manifest-design.md). Mockup: `cr-143-edit-manifest-ui-mockup.html` (mã `ED-*` của máy kiểm trong mockup là tạm; contract này là bản đúng). Quyết định: [ADR-0065](../../aidlc-docs/decisions/ADR-0065-picture-lock-from-approved-shots-built-by-video-assembly.md); chủ tài liệu theo [ADR-0063](../../aidlc-docs/decisions/ADR-0063-visual-service-owns-steps-16-21-and-deterministic-shot-builder.md); lưu trữ theo [ADR-0060](../../aidlc-docs/decisions/ADR-0060-versions-table-holds-draft.md); đường thực thi theo [ADR-0061](../../aidlc-docs/decisions/ADR-0061-animatic-video-built-by-video-assembly.md).

Bước này **không có AI, không render shot, không sửa shot**. Máy dựng timeline tất định từ các bản đã chốt; Creator chỉ đổi chuyển cảnh, dựng, xem, duyệt và chốt. Thân và trả về là JSON; lỗi `{"error":"<thông báo tiếng Việt>","code":"<mã>"}`, `code` có thể vắng. Không có event hay outbox của tài liệu (ADR-0060); chỉ lệnh/sự kiện thực thi `assemble_picture_lock` đi qua RabbitMQ, như animatic.

> **Nguồn lời dẫn chính thức: N1, đã chốt (2026-12-06, Creator).** Lời dẫn là giọng từng câu của bước 6 (`voice-lines/ensure` với bản kịch bản motion-spec ghim), cùng file animatic bước 14 dùng, nên mốc câu khớp tuyệt đối với animatic. Loại N2 (lượt TTS bản cuối riêng: lệch nhịp đã duyệt) và N3 (upload thu âm: không có mốc câu). Chi tiết: design §6, ADR-0065. Giới hạn mỗi câu một bản đọc của `voice_lines` áp cho bước này; bước 19 lấy stem `voiceover-v{n}.wav` từ đây.

## Input

| Input | Bước | Nguồn | Phần dùng |
|---|---|---|---|
| `shot-review.json` | 17 | `shot_review_versions` bản chốt mới nhất (cùng DB; nội bộ là `GET /internal/v1/visual/{id}/shot-review`, [`shot-review-v1.md`](shot-review-v1.md)) | `approval_summary.approved_shots`; `source_versions.animation_production` |
| `animation-production.json` | 16 | `animation_production_versions`, **đúng bản shot-review ghim** ([`animation-production-v1.md`](animation-production-v1.md)) | `shots[]`: `shot_id`, `render_path`, `version`, `duration_seconds`, `rendered_duration_seconds`; `render_settings`; `source_versions.motion_spec` |
| `motion-spec.json` | 13 | `motion_spec_versions`, **đúng bản animation-production ghim** ([`motion-spec-v1.md`](motion-spec-v1.md)) | thứ tự `shots[]`, `duration_seconds`, `transition_out`, `script_refs`, `narration_sync`; `source_versions.script` |
| `script-final.json` | 7 | authoring, **đúng bản motion-spec ghim**; bản mới nhất qua `GET /internal/v1/authoring/{id}/script-versions/latest` (chỉ để so chuỗi) | mã câu (N1) |
| lời dẫn (N1) | 6 | authoring `POST /internal/v1/authoring/{id}/voice-lines/ensure` với `script_version` = bản motion-spec ghim ([`animatic-review-v1.md`](animatic-review-v1.md)) | mỗi câu: `audio_path`, `duration_seconds`, `state`; `voice_id` |

Bản nháp ghim `input_refs = {shot_review, animation_production, motion_spec, script, render_settings}`. Chỉ `shot_review` là bản tự chọn; các số khác chép từ chuỗi đã ghim (shot-review → animation-production → motion-spec → script) để so. `render_settings` là `quality` của animation-production ghim (ví dụ `"1080p60"`).

### Cổng vào

Bước 18 chạy khi có bản chốt `shot-review`. Không có → `409 inputs_missing` ("shot-review.json chưa chốt ở bước 17"), ô input hiện "Chưa chạy được" kèm nút "Mở bước 17".

Có cổng vào nhưng còn shot chưa duyệt thì bước vẫn mở (Creator thấy timeline), nhưng máy kiểm báo `ED-NOT-APPROVED` (lỗi), chặn dựng và chốt. Bước 18 **không bỏ qua** shot chưa duyệt và **không dùng hình thay**.

### Phát hiện input đã đổi

- shot-review có bản chốt mới hơn bản ghim → ô `stale`, `ED-INPUT-STALE`, nút "Dùng v{m}" (`POST /inputs/refresh`).
- animation-production, motion-spec hay kịch bản có bản chốt mới hơn bản mà chuỗi ghim → `ED-CHAIN`, nút "Mở bước {n}" (bước đó và các bước giữa phải chốt lại).
- Lời dẫn đổi (câu được đọc lại, đổi giọng) → `narration_hash` khác bản dựng → `ED-BUILD-STALE`.

## Tài liệu `edit-manifest.json` (schema `"1.0"`)

Mẫu Creator (bước "Editing & compositing") chỉ có output `edit-project/` và `picture-lock-v1.mp4`, input "shot đã duyệt, voice-over chính thức, thứ tự shot" và điều kiện "hình ảnh chạy liên tục và cấu trúc dựng được duyệt". Hai output thành hai trường `edit_project_path`, `picture_lock_path` trỏ file thật; thứ tự shot là `timeline.clips[]`; "cấu trúc dựng được duyệt" là `approval`. Trường ghi **mở rộng** là thêm ngoài mẫu.

Đầu tài liệu:

| Trường | Kiểu | Ý nghĩa |
|---|---|---|
| `schema_version` | chuỗi | luôn `"1.0"` |
| `project_id` | chuỗi | id dự án |
| `document_id` | chuỗi | `edit-manifest-v{version}` |
| `status` | chuỗi | `in_progress` ở bản nháp, `locked` ở bản chốt |
| `picture_lock_path` | chuỗi | output mẫu `picture-lock-v1.mp4`: `edit/v{n}/b{b}/picture-lock-v{n}.mp4` (tính từ `/shared/{project_id}/`); `""` khi chưa dựng |
| `edit_project_path` | chuỗi | output mẫu `edit-project/`: `edit/v{n}/b{b}/edit-project/` (thư mục, có `timeline.json` = đúng lệnh dựng); `""` khi chưa dựng |
| `timeline` | object | thứ tự shot (input mẫu) và chuyển cảnh, xem dưới |
| `approval` | object hoặc `null` | "cấu trúc dựng được duyệt": `{approved_by:"creator", approved_at, build_no, note}`; `build_no` là bản dựng Creator đã xem và duyệt |
| `narration` | object | **mở rộng**; nguồn N1 (đã chốt); xem §Lời dẫn |
| `build` | object hoặc `null` | **mở rộng**; bản dựng mà `picture_lock_path` trỏ tới: `{build_no, built_at, duration_seconds, timeline_hash, narration_hash, voiceover_path, note}` |
| `version` | số | **mở rộng** |
| `locked_at` | RFC 3339 hoặc `null` | **mở rộng** |
| `source_versions` | object | **mở rộng**; như `input_refs` |
| `render_settings` | object | **mở rộng**; chép từ animation-production ghim `{quality, width, height, fps, container, codec}` |

`timeline`:

| Trường | Kiểu | Ý nghĩa |
|---|---|---|
| `total_seconds` | số | tổng `duration_seconds` của mọi clip |
| `clips` | mảng | một clip mỗi shot của animation-production ghim, **đúng thứ tự motion-spec** |

Mỗi phần tử `clips[]`:

| Trường | Kiểu | Ai ghi | Ý nghĩa |
|---|---|---|---|
| `position` | số | máy | 1, 2, … |
| `shot_id` | chuỗi | máy | `SH-nnn` |
| `render_path` | chuỗi | máy | chép từ animation-production ghim, ví dụ `animation/v1/shots/SH-001_v2.mp4` |
| `render_version` | số | máy | `version` (`k`) của shot ở animation-production ghim |
| `approved` | bool | máy | shot có trong `approved_shots` của shot-review ghim |
| `duration_seconds` | số | máy | `duration_seconds` của shot ở motion-spec |
| `source_in_seconds`, `source_out_seconds` | số | máy | đoạn dùng của mp4 shot: `0` và `duration_seconds` (v1 không cắt) |
| `record_in_seconds`, `record_out_seconds` | số | máy | vị trí trên timeline: tổng thời lượng các clip trước, cộng `duration_seconds` |
| `transition_out` | object hoặc `null` | máy (mặc định từ motion-spec) / Creator | `{type, duration_seconds, target_shot_id, source}`; `type` ∈ `cut`, `fade`, `dissolve`; `cut` có `0` s; `source` ∈ `motion_spec`, `creator`; `null` ở clip cuối |

### Thời điểm chuyển cảnh

- `cut`: đổi hình ngay ở `record_out_seconds` của clip trước.
- `fade`/`dissolve` dài `d`: hoà hình **căn giữa ranh giới** hai clip, từ `record_out − d/2` tới `record_out + d/2`, như animatic (bước 14). Vì shot của bước 16 render đúng `duration_seconds` (không có khung dư hai đầu), clip trước giữ khung cuối thêm `d/2` và clip sau giữ khung đầu thêm `d/2` trong lúc hoà. Mọi clip bắt đầu đúng ở `record_in_seconds`; tổng thời lượng không đổi; mốc lời dẫn không dời.
- `0 < d ≤` `duration_seconds` của cả hai clip mà nó nối.

### Lời dẫn (`narration`, N1 — đã chốt)

| Trường | Kiểu | Ý nghĩa |
|---|---|---|
| `source` | chuỗi | `script_voice_lines` (N1) |
| `voice_id` | chuỗi | giọng dự án lúc đọc |
| `script_version` | số | bản kịch bản motion-spec ghim |
| `voiceover_path` | chuỗi | `edit/v{n}/b{b}/voiceover-v{n}.wav` (wav 48 kHz mono, dài đúng timeline); `""` khi chưa dựng; bước 19 dùng file này |
| `lines` | mảng | `[{line_id, shot_id, audio_path, start_seconds, duration_seconds}]`, theo thứ tự đọc |

Đặt câu (tất định, cùng luật với animatic): câu theo thứ tự `script_refs` của các clip, mỗi câu một lần (câu thuộc hai shot đặt ở shot đầu). Câu có trong `narration_sync` của shot bắt đầu ở `record_in_seconds(shot) + sync_point_seconds`; câu không có mốc bắt đầu khi câu trước đọc xong, nhưng không sớm hơn `record_in_seconds(shot)`. Visual-service dùng chung hàm đặt câu với bước 14.

Ví dụ (dữ liệu minh hoạ):

```json
{"schema_version":"1.0","project_id":"black-hole-001","document_id":"edit-manifest-v1","status":"locked","version":1,
 "locked_at":"2026-12-06T11:05:00Z",
 "source_versions":{"shot_review":1,"animation_production":1,"motion_spec":2,"script":4,"render_settings":"1080p60"},
 "render_settings":{"quality":"1080p60","width":1920,"height":1080,"fps":60,"container":"mp4","codec":"h264"},
 "picture_lock_path":"edit/v1/b3/picture-lock-v1.mp4","edit_project_path":"edit/v1/b3/edit-project/",
 "timeline":{"total_seconds":12.0,"clips":[
   {"position":1,"shot_id":"SH-001","render_path":"animation/v1/shots/SH-001_v2.mp4","render_version":2,"approved":true,"duration_seconds":5.0,
    "source_in_seconds":0,"source_out_seconds":5.0,"record_in_seconds":0,"record_out_seconds":5.0,
    "transition_out":{"type":"fade","duration_seconds":0.5,"target_shot_id":"SH-002","source":"motion_spec"}},
   {"position":2,"shot_id":"SH-002","render_path":"animation/v1/shots/SH-002_v1.mp4","render_version":1,"approved":true,"duration_seconds":7.0,
    "source_in_seconds":0,"source_out_seconds":7.0,"record_in_seconds":5.0,"record_out_seconds":12.0,"transition_out":null}]},
 "narration":{"source":"script_voice_lines","voice_id":"vi-VN-HoaiMyNeural","script_version":4,"voiceover_path":"edit/v1/b3/voiceover-v1.wav",
   "lines":[{"line_id":"b1.1","shot_id":"SH-001","audio_path":"audio/b1-1_3f2a9c0d1e2b.wav","start_seconds":0.5,"duration_seconds":3.2}]},
 "build":{"build_no":3,"built_at":"2026-12-06T10:42:00Z","duration_seconds":12.0,"timeline_hash":"9b1e…","narration_hash":"c07d…","voiceover_path":"edit/v1/b3/voiceover-v1.wav","note":""},
 "approval":{"approved_by":"creator","approved_at":"2026-12-06T10:50:00Z","build_no":3,"note":""}}
```

## Máy kiểm

Chạy mỗi lần đọc toàn màn và mỗi lần ghi. Mục `{code, level, shot_id, line_id, text}`; `level` ∈ `error`, `pending` (việc còn dở, chặn chốt), `warning`. Lỗi và `pending` chặn chốt; cảnh báo không chặn. Số viết kiểu Việt (dấu phẩy). Cột "Chặn dựng" là các mã làm `POST /build` trả `409 checks_failed`.

| Mã | Mức | Chặn dựng | Luật | Thông điệp |
|---|---|---|---|---|
| `ED-INPUT-STALE` | lỗi | có | `shot_review` ghim = bản chốt mới nhất | "shot-review.json đã chốt v{m}, bước này đang dùng v{n}. Bấm “Dùng v{m}”." |
| `ED-CHAIN` | lỗi | có | animation-production mà shot-review ghim, motion-spec mà animation-production ghim, kịch bản mà motion-spec ghim đều là bản chốt mới nhất của chúng | "animation-production.json đã chốt v{m}, shot-review v{n} duyệt trên v{k}. Mở bước 17, dùng bản mới rồi chốt lại." / "motion-spec.json đã chốt v{m}, animation-production v{n} render theo v{k}. Mở bước 16, render lại rồi chốt lại." / "script-final.json đã chốt v{m}, motion-spec v{n} theo v{k}. Mở bước 13 và chốt lại chuỗi bước 13–17." |
| `ED-NOT-APPROVED` | lỗi | có | mọi clip có `approved = true` | "{shots} chưa được duyệt ở bước 17 (shot-review v{n}); picture lock chỉ ghép shot đã duyệt. Duyệt ở bước 17, hoặc sửa ở bước 16 rồi duyệt." |
| `ED-TRANSITION` | lỗi | có | clip không cuối có `transition_out`, clip cuối không có; `cut` 0 s; `fade`/`dissolve` > 0 s và không dài hơn clip nào nó nối | "{shot} · thiếu chuyển cảnh sang {next}." / "{shot} · {type} {d} s dài hơn {shot2} ({d2} s)." / "{shot} · cut không có thời lượng." |
| `ED-NARRATION-MISSING` | lỗi | có | mọi câu của `script_refs` có giọng `ready` đúng chữ và giọng (N1) | "Lời dẫn còn thiếu {k}/{N} câu: {ids}. Bấm “Đọc câu còn thiếu”." / "Lời dẫn đang đọc {k}/{N} câu." |
| `ED-NARRATION-OUT` | lỗi | có | mọi câu bắt đầu trước khi timeline hết và đọc xong không quá `total_seconds` | "{line} bắt đầu ở {t} s, timeline chỉ dài {T} s." / "{line} đọc tới {e} s, timeline hết ở {T} s; lời bị cắt." |
| `ED-NO-BUILD` | chưa xong | — | bản nháp có bản dựng `ready` | "Chưa dựng picture lock. Bấm “Dựng picture lock”." |
| `ED-BUILD-FAILED` | lỗi | — | bản dựng mới nhất của bản nháp không `failed` | "Bản dựng b{b} lỗi: {lỗi}." |
| `ED-BUILD-STALE` | lỗi | — | bản dựng `ready` mới nhất có `timeline_hash` và `narration_hash` bằng hiện tại | "Picture lock b{b} dựng từ timeline cũ ({phần} đã đổi). Dựng lại." (`{phần}` ∈ "chuyển cảnh", "shot", "lời dẫn", "cài đặt render") |
| `ED-DURATION` | lỗi | — | `|duration_seconds của file − total_seconds|` ≤ 1 / `fps` | "Picture lock b{b} dài {a} s, timeline {t} s, lệch hơn một khung hình." |
| `ED-NOT-REVIEWED` | chưa xong | — | `approval.build_no` = bản dựng `ready` hợp lệ hiện tại | "Chưa duyệt picture lock b{b}. Xem video rồi bấm “Duyệt”." |
| `ED-TRANSITION-EDITED` | cảnh báo | — | — (báo mỗi chuyển cảnh `source = creator` khác motion-spec) | "{shot} → {next}: {type} {d} s, motion-spec v{n} ghi {type0} {d0} s." |
| `ED-VO-OVERLAP` | cảnh báo | — | câu không bắt đầu trước khi câu trước đọc xong | "{shot} · {line2} bắt đầu {t} s, {line1} còn đọc tới {e} s." |
| `ED-VO-OVERRUN` | cảnh báo | — | lời của shot đọc xong trước khi shot hết | "{shot} · lời đọc tới {e} s, shot hết ở {d} s." |
| `ED-FREEZE` | cảnh báo | — | — (báo mỗi `fade`/`dissolve`) | "{shot} → {next}: {type} {d} s giữ khung cuối {shot} và khung đầu {next} mỗi bên {d/2} s." |

Điều kiện chốt (`blockers[]`): có bản nháp; qua cổng vào; không mục `error` hay `pending`; không bản dựng đang chạy; khác bản chốt trước (so `picture_lock_path`, `input_refs`, `timeline.clips[].transition_out`).

## Bảng (visual-db)

`edit_manifest_versions` (ADR-0060): `project_id TEXT, version INTEGER` (khoá chính), `status TEXT` (`draft`/`locked`), `doc JSONB` (bản nháp: `{approval}`; bản chốt: tài liệu đầy đủ), `input_refs JSONB`, `revision INTEGER`, `note TEXT`, `created_at, updated_at, locked_at TIMESTAMPTZ`, `locked_by TEXT`. Chỉ mục duy nhất một phần `(project_id) WHERE status = 'draft'`. Dòng `locked` không sửa.

`edit_timeline` (bảng con; một dòng mỗi clip của mỗi phiên bản): `project_id TEXT, version INTEGER, shot_id TEXT` (khoá chính; `(project_id, version)` tham chiếu `edit_manifest_versions`), `position INTEGER`, `render_path TEXT`, `render_version INTEGER`, `duration_seconds DOUBLE PRECISION`, `source_in_seconds, source_out_seconds, record_in_seconds, record_out_seconds DOUBLE PRECISION`, `transition_type TEXT NULL` (`cut`, `fade`, `dissolve`; `NULL` ở clip cuối), `transition_seconds DOUBLE PRECISION`, `transition_source TEXT` (`motion_spec`, `creator`), `clip_hash TEXT`, `built_build_no INTEGER NULL`, `built_clip_hash TEXT` (clip này trong bản dựng `ready` mới nhất), `revision INTEGER` (chỉ tăng khi Creator ghi), `updated_at TIMESTAMPTZ`. Chỉ ghi dòng của phiên bản đang `draft`. Route kết quả dựng ghi `built_build_no`, `built_clip_hash` cho từng dòng, không tăng `revision`.

`edit_builds` (nhật ký dựng): `project_id TEXT, build_no INTEGER` (khoá chính, đếm theo dự án), `version INTEGER`, `status TEXT` (`pending`, `running`, `ready`, `failed`, `cancelled`), `plan JSONB` (lệnh đã gửi), `timeline_hash, narration_hash TEXT`, `picture_lock_path, edit_project_path, voiceover_path TEXT`, `duration_seconds DOUBLE PRECISION`, `note TEXT`, `error TEXT`, `requested_at, finished_at TIMESTAMPTZ`.

`clip_hash` = băm của (`shot_id`, `render_path`, `source_in_seconds`, `source_out_seconds`, `record_in_seconds`, `transition_type`, `transition_seconds`). `timeline_hash` = băm của các `clip_hash` theo thứ tự và `render_settings`. `narration_hash` = băm của `voice_id` và `(line_id, audio_path, start_seconds)` theo thứ tự.

Xoá dự án xoá mọi dòng của ba bảng.

## Route công khai (`/v1/projects/{id}/edit-manifest`)

Mọi route ghi trả toàn màn như `GET /`. Route ghi dòng clip nhận `revision` của dòng đó; khác → `409 draft_changed`.

| Method | Đường dẫn | Thân | Thành công | Lỗi |
|---|---|---|---|---|
| GET | `/` | — | `200` toàn màn | `502` authoring không trả lời |
| POST | `/inputs/refresh` | `{keep_transitions}` (mặc định `true`) | `200`; chưa có bản nào thì tạo bản nháp v1; ghim shot-review chốt mới nhất và chuỗi của nó; dựng lại dòng `edit_timeline` theo motion-spec ghim (thêm/bỏ clip, cập nhật `render_path`, thời lượng, vị trí); chuyển cảnh `source = creator` giữ nguyên khi `keep_transitions` và hai clip nó nối vẫn liền nhau, còn lại lấy lại từ motion-spec; `approval` về `null` | `409 inputs_missing`, `edit_locked`, `build_running` |
| PUT | `/clips/{shot}/transition` | `{type, duration_seconds, revision}` | `200`; `transition_source = creator` | `400` giá trị lạ, clip cuối; `404`; `409 edit_locked`, `edit_no_draft`, `build_running`, `draft_changed` |
| POST | `/clips/{shot}/transition/reset` | `{revision}` | `200`; lấy lại `transition_out` của motion-spec ghim | `404`; `409` như trên |
| POST | `/narration` | `{force}` | `200`; (N1) gọi `voice-lines/ensure` cho mọi câu của `script_refs` với bản kịch bản motion-spec ghim; `force` đọc lại mọi câu | `409 edit_no_draft`, `edit_locked`; `502` authoring; `503` chưa nối đường đọc giọng |
| POST | `/build` | `{note}` | `200`; thêm dòng `edit_builds` `pending`, gửi orchestrator | `409 checks_failed` (kèm `checks[]` các mã chặn dựng), `build_running`, `edit_locked`, `edit_no_draft`; `502` orchestrator (bản dựng ghi `failed`) |
| POST | `/builds/{n}/cancel` | — | `200`; bản dựng `pending`/`running` → `cancelled`; kết quả về sau bị bỏ | `404`; `409 build_finished` |
| PUT | `/approval` | `{build_no, note}` hoặc `{build_no: null}` (bỏ duyệt) | `200`; ghi `approval` vào `doc` của bản nháp | `400`; `404` bản dựng lạ; `409 build_not_current` (bản dựng không phải bản `ready` hợp lệ mới nhất), `edit_locked`, `edit_no_draft`, `draft_changed` |
| POST | `/lock` | `{note}` | `200`; dựng tài liệu đầy đủ từ `edit_timeline`, bản dựng hiện tại, `approval` | `409 checks_failed` (kèm `blockers[]`), `nothing_changed`, `edit_no_draft` |
| POST | `/unlock` | — | `200`; bản nháp `version + 1`, chép dòng `edit_timeline` (kể cả chuyển cảnh Creator sửa); `approval` về `null`; phải dựng lại (bản dựng chỉ tính trong phiên bản của nó) | `409 edit_draft_exists`, `edit_not_locked` |
| GET | `/versions/{n}` | — | `200 {version, status, note, locked_at, input_refs, document}` | `400`; `404` |

Toàn màn (`GET /`): `inputs[]` (`{input, file, step, version, latest_version, state}`; `input` ∈ `shot_review`, `animation_production`, `motion_spec`, `script`; `state` ∈ `locked`, `missing`, `stale`), `narration_state` (N1: `{state: ready|reading|missing, lines_ready, lines_total, voice_id, lines[]}`; đọc bằng `ensure` `report_only`, không gửi lệnh đọc khi chỉ mở màn), `can_run`, `run_blocker`, `status` (`empty`, `draft`, `locked`), `version`, `revision`, `render_settings`, `document` (tài liệu dựng từ bản nháp như lúc chốt), `clips[]` (phần tử `clips[]` của tài liệu cộng `revision`, `video_url`, `built` ∈ `none`, `current`, `changed`, `motion_spec_transition`), `build` (`{build_no, status, error, note, requested_at, finished_at, picture_lock_url, voiceover_url, duration_seconds}` của bản dựng mới nhất của bản nháp, hoặc `null`; quá `EDIT_BUILD_TIMEOUT` chưa có kết quả thì hiện `failed`), `checks[]`, `error_count`, `pending_count`, `warning_count`, `blockers[]`, `can_build`, `can_lock`, `can_continue` (có bản chốt), `locked_version`, `locked_at`, `versions[]` (`{version, note, locked_at, picture_lock_path}`).

### Xuất và phát file

- `GET /v1/projects/{id}/documents/edit-manifest.json`: bản chốt mới nhất (`attachment`); `?version={n}`; `?draft=true` bản nháp dựng như lúc chốt. `404` khi không có.
- `GET /v1/projects/{id}/edit/v{n}/b{b}/{file}` (api-gateway, đọc thẳng `/shared/{id}/edit/`): chỉ `picture-lock-v{n}.mp4`, `voiceover-v{n}.wav`, `edit-project/timeline.json`; có Range; tên khác `400`, không có `404`.
- Video shot phát qua route của bước 16 (`/v1/projects/{id}/animation/v{n}/shots/{file}`).

## Route nội bộ

### visual-service

- `GET /internal/v1/visual/{project_id}/edit-manifest`: tài liệu chốt mới nhất; `?version={n}`. `404` khi chưa chốt. Bước 19 dùng `picture_lock_path`, `narration.voiceover_path`, `timeline`; so `source_versions.edit_manifest` của mình với bản chốt mới nhất; không có event.
- `POST /internal/v1/visual/{project_id}/edit/builds/{n}/result` (orchestrator gọi): `{status:"ready"|"failed", video_path, voice_path, project_path, duration_seconds, error}` → `204`. Đường dẫn tuyệt đối dưới `/shared/{project_id}/edit/`; lưu phần tương đối. Build không có → `404`; đã có kết quả hay đã `cancelled` → `409 build_finished` (orchestrator không thử lại). `ready` thiếu đường dẫn hay thời lượng → `400`. `ready` ghi `built_build_no`, `built_clip_hash` vào các dòng `edit_timeline` của phiên bản build chỉ khi phiên bản đó còn `draft`; không thì chỉ ghi vào `edit_builds`.

### orchestrator: `POST /internal/v1/projects/{project_id}/picture-lock`

visual-service gọi `{build_no, plan}` → `202`. Như animatic: gửi lệnh ngoài saga, chờ sự kiện rồi gọi route `result`; lệnh dead-letter hoặc sự kiện không ghi được sau số lần thử → gọi `result` với `failed`. Thiếu `build_no`/`plan` → `400`.

Lệnh `assemble_picture_lock` (exchange `commands.direct`, routing key `video_assembly`, queue có sẵn `video_assembly.commands`), envelope như `assemble_animatic` (`event_type` ở cấp trên cùng); `payload`:

```json
{"event_type":"assemble_picture_lock","build_no":3,
 "output":{"dir":"/shared/{id}/edit/v1/b3","video_name":"picture-lock-v1.mp4","voice_name":"voiceover-v1.wav",
   "width":1920,"height":1080,"fps":60},
 "clips":[{"shot_id":"SH-001","video_path":"/shared/{id}/animation/v1/shots/SH-001_v2.mp4",
   "source_in_seconds":0,"source_out_seconds":5.0,"record_in_seconds":0,
   "transition_out":{"type":"fade","duration_seconds":0.5}},
  {"shot_id":"SH-002","video_path":"/shared/{id}/animation/v1/shots/SH-002_v1.mp4",
   "source_in_seconds":0,"source_out_seconds":7.0,"record_in_seconds":5.0,"transition_out":null}],
 "narration":{"lines":[{"line_id":"b1.1","audio_path":"/shared/{id}/audio/b1-1_3f2a9c0d1e2b.wav","start_seconds":0.5}]}}
```

video-assembly kiểm, rồi mới dựng (kế hoạch sai → `picture_lock_assembly_failed` kèm lý do, không tự sửa):

- mọi đường dẫn nằm trong `/shared/{project_id}/`; `output.dir` nằm dưới `/shared/{project_id}/edit/` và **chưa tồn tại** (không ghi đè);
- mọi file clip và file câu tồn tại; mp4 clip có đúng `width × height` và `fps` của `output`, và dài ít nhất `source_out_seconds − 1/fps`;
- clip liên tục: `record_in_seconds` = tổng `source_out − source_in` các clip trước (sai số 0,01 s);
- chuyển cảnh như §Thời điểm chuyển cảnh (clip cuối không có; `cut` 0 s; `fade`/`dissolve` > 0 s, không dài hơn hai clip nó nối);
- câu bắt đầu trong `[0; tổng)`.

Dựng: mỗi clip cắt `[source_in; source_out)`, chuẩn hoá `fps`, giữ khung cuối/đầu thêm `d/2` cho `fade`/`dissolve` (`tpad` clone), nối bằng `concat` (`cut`) hay `xfade` (`fade`, `dissolve`) căn giữa ranh giới; dựng `voiceover-v{n}.wav` (48 kHz mono, đúng tổng thời lượng) bằng cách đặt từng câu ở `start_seconds` như animatic; ghép thành `picture-lock-v{n}.mp4` (h264 yuv420p, aac); ghi `edit-project/timeline.json` (đúng `payload`). Mọi file ghi vào thư mục tạm cạnh `output.dir` rồi đổi tên cả thư mục vào chỗ; lỗi thì xoá thư mục tạm.

Trong lúc dựng, video-assembly gửi tiến độ lên `progress.fanout` (không bền, không qua outbox; api-gateway chuyển thành SSE `/v1/progress/{project_id}`): `{project_id, step:"picture_lock", status:"in_progress", build_no, phase, render_percent}`. `phase` là lượt ffmpeg đang chạy: `voice` (đặt lời dẫn, 0–5 %) rồi `video` (dựng hình và tiếng, 5–99 % theo vị trí `-progress` của ffmpeg trên tổng thời lượng timeline). `render_percent` là phần trăm của cả bản dựng, mỗi phần trăm gửi một lần, không bao giờ 100: kết thúc là sự kiện kết quả bên dưới. Màn bước 18 chỉ nhận tin có `build_no` của bản đang dựng.

Sự kiện (outbox của video-assembly, `orchestrator.events`): `{event_type:"picture_lock_assembled", build_no, video_path, voice_path, project_path, duration_seconds}` hoặc `{event_type:"picture_lock_assembly_failed", build_no, error_message}`. Thiếu `build_no` → bỏ lệnh. Lệnh `assemble_picture_lock` không thuộc saga: nếu bị bỏ do lệnh huỷ bước saga của dự án thì phải phát `picture_lock_assembly_failed`, không im lặng.

Xoá dự án: visual-service xoá dòng ba bảng; video-assembly xoá `/shared/{project_id}/edit/` trong `purge_project_artifacts`.

## Bảng mã lỗi HTTP (visual-service)

| HTTP | `code` | Khi nào |
|---|---|---|
| `400` | — | thân hỏng; trường lạ; giá trị ngoài danh sách; chuyển cảnh ở clip cuối; số phiên bản sai |
| `404` | — | clip, bản dựng, phiên bản lạ; chưa chốt (nội bộ, xuất file) |
| `409` | `inputs_missing` | chưa có bản chốt shot-review ("shot-review.json chưa chốt ở bước 17") |
| `409` | `edit_locked`, `edit_no_draft`, `edit_draft_exists`, `edit_not_locked` | sai trạng thái bản nháp/chốt |
| `409` | `build_running` | đang có bản dựng `pending`/`running` |
| `409` | `build_finished` | huỷ bản dựng đã xong; kết quả thứ hai hay kết quả của bản đã huỷ (route nội bộ) |
| `409` | `build_not_current` | duyệt một bản dựng không phải bản `ready` hợp lệ mới nhất |
| `409` | `draft_changed` | dòng clip hay bản nháp vừa được ghi ở request khác |
| `409` | `checks_failed`, `nothing_changed` | dựng khi còn mã chặn dựng; chốt |
| `502` | — | authoring hay orchestrator không trả lời; orchestrator không nhận lệnh (bản dựng ghi `failed`) |
| `503` | — | chưa nối đường đọc giọng (N1) |
