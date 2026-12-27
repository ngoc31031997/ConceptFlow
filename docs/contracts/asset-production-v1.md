# asset-production v1 (visual-service + rendering)

Hợp đồng của bước 15 "Sản xuất hình". Gồm:

- tài liệu `asset-production.json` (schema `"1.0"`) và bảng `asset_production_versions` ở visual-service;
- các route công khai (api-gateway → visual-service, tiền tố `/v1/projects/{id}/asset-production`), route xuất file và route nội bộ đọc bản chốt;
- hai route nội bộ mới của rendering: `assets/production-check` và `assets/snapshot`.

Thiết kế: [`cr-140-asset-production-design.md`](../../aidlc-docs/construction/plans/cr-140-asset-production-design.md). Mockup đã chốt: `asset-production-ui-mockup.html`. Quyết định: [ADR-0062](../../aidlc-docs/decisions/ADR-0062-asset-production-checks-only-and-snapshots-files.md); lưu trữ theo [ADR-0060](../../aidlc-docs/decisions/ADR-0060-versions-table-holds-draft.md).

Bước này **không vẽ và không gọi AI**. Thân và trả về là JSON; lỗi có dạng `{"error":"<thông báo tiếng Việt>","code":"<mã>"}`, `code` có thể vắng.

## Input

Bước 15 chỉ chạy khi:

- cả năm input đã chốt;
- bản chốt `animatic-review` mới nhất có `decision = "approve"`;
- motion-spec mà animatic-review đó ghim là bản chốt mới nhất.

| Input | Bước | Nguồn | Phần dùng |
|---|---|---|---|
| `asset-manifest.json` | 12 | `asset_manifest_versions` ([`asset-manifest-v1.md`](asset-manifest-v1.md)) | `assets[]`: `asset_id`, `name`, `type`, `group`, `kind`, `views`, `parts[].name`, `states[].state_id`, `states[].views`, `palette_tokens`, `appearance`, `anchor`, `facing`, `content`, `backdrop_layout`, `render.code_version`; `source_versions.visual_concept` |
| `motion-spec.json` | 13 | `motion_spec_versions` ([`motion-spec-v1.md`](motion-spec-v1.md)) | `shots[].actions[]`: `target_asset_id`, `part`, `to_state`; `source_versions.storyboard` |
| `visual-concept.json` | 8 | `visual_concept_versions`, bản manifest ghim | `color_system.palette[].token` |
| `storyboard.json` | 11 | rendering `GET /internal/v1/visual/{id}/storyboard?version=`, bản motion-spec ghim | `shots[].asset_refs[{asset_id, state}]`, `shots[].composition` (`subject`, `main_object`, `subject_angle`, `main_object_angle`) |
| `animatic-review.json` | 14 | `animatic_review_versions` ([`animatic-review-v1.md`](animatic-review-v1.md)) | `decision`, `source_versions.motion_spec` |

Bản nháp ghim `input_refs = {asset_manifest, motion_spec, visual_concept, storyboard, animatic_review}`.

## Tài liệu `asset-production.json` (schema `"1.0"`)

Tên trường lấy từ mẫu CSV của Creator (`asset_id, file_path, format, layers, used_in, status`). Trường ghi **mở rộng** là thêm ngoài mẫu.

Đầu tài liệu:

| Trường | Kiểu | Ý nghĩa |
|---|---|---|
| `schema_version` | chuỗi | luôn `"1.0"` |
| `project_id` | chuỗi | id dự án |
| `document_id` | chuỗi | `asset-production-v{version}` |
| `status` | chuỗi | `in_progress` ở bản nháp, `locked` ở bản chốt |
| `assets` | mảng | mỗi tài nguyên của manifest một mục, theo thứ tự manifest |
| `version` | số | **mở rộng**; số phiên bản, tăng từ 1 |
| `locked_at` | RFC 3339 hoặc `null` | **mở rộng** |
| `source_versions` | object | **mở rộng**; như `input_refs` |
| `review` | object | **mở rộng**; `{reviewer:"creator", approved_at, comments[{code, asset_id, text}]}`; `comments` là các cảnh báo còn lại lúc chốt |

Mỗi phần tử của `assets[]`:

| Trường | Kiểu | Ai ghi | Ý nghĩa |
|---|---|---|---|
| `asset_id` | chuỗi | máy | `AST-…` |
| `name`, `type` | chuỗi | máy | **mở rộng**; tên component, loại (manifest) |
| `file_path` | chuỗi | máy | `asset-production/v{n}/<asset_id>.tsx` (tính từ `/shared/{project_id}/`); `""` ở bản nháp |
| `preview_path` | chuỗi | máy | **mở rộng**; `asset-production/v{n}/<asset_id>.png`; `""` ở bản nháp |
| `format` | chuỗi | máy | luôn `"tsx"` |
| `version` | số | máy | **mở rộng**; phiên bản code ở rendering đã kiểm (và đã chép, ở bản chốt) |
| `layers` | mảng chuỗi | máy | tên Part (manifest) |
| `states` | mảng chuỗi | máy | **mở rộng**; `state_id` (manifest) |
| `used_in` | mảng chuỗi | máy | shot dùng tài nguyên (storyboard ∪ motion-spec), theo thứ tự shot |
| `status` | chuỗi | máy | `not_started`, `needs_fix`, `completed` (luật ở dưới) |
| `checks` | object | máy | **mở rộng**; `{visual_concept, layer_structure, animation_ready}`, mỗi ô ∈ `passed`, `failed`, `pending` |
| `completion` | object hoặc `null` | Creator | **mở rộng**; `{version, completed_at, note}` |

Luật của `status`:

- `completed`: `completion.version` = `version` và tài nguyên không có lỗi máy kiểm.
- `needs_fix`: tài nguyên có lỗi máy kiểm.
- `not_started`: các trường hợp còn lại.

Luật của `checks`:

- `visual_concept`: `failed` khi có `AP-STYLE`/`AP-PALETTE`; `passed` khi không có hai lỗi đó và `status = completed`; còn lại `pending`.
- `layer_structure`: `failed` khi có `AP-PART`; `pending` khi chưa có code; còn lại `passed`.
- `animation_ready`: `failed` khi có `AP-STATE`, `AP-VERSION` hoặc `AP-MISSING`; còn lại `passed`.

Ví dụ (dữ liệu minh hoạ):

```json
{"schema_version":"1.0","project_id":"black-hole-001","document_id":"asset-production-v1","status":"locked","version":1,
 "locked_at":"2026-12-06T10:00:00Z",
 "source_versions":{"asset_manifest":2,"motion_spec":2,"visual_concept":1,"storyboard":3,"animatic_review":1},
 "assets":[{"asset_id":"AST-OBS-001","name":"Observer","type":"human_figure",
   "file_path":"asset-production/v1/AST-OBS-001.tsx","preview_path":"asset-production/v1/AST-OBS-001.png",
   "format":"tsx","version":2,"layers":["body","arm_left"],"states":["idle"],"used_in":["SH-002","SH-005"],
   "status":"completed","checks":{"visual_concept":"passed","layer_structure":"passed","animation_ready":"passed"},
   "completion":{"version":2,"completed_at":"2026-12-06T09:58:00Z","note":""}}],
 "review":{"reviewer":"creator","approved_at":"2026-12-06T10:00:00Z","comments":[]}}
```

## Máy kiểm

Máy kiểm chạy mỗi lần đọc toàn màn. Mỗi mục có dạng `{code, level, asset_id, text}`, với `level` ∈ `error`, `warning`. Lỗi chặn chốt; cảnh báo không chặn, không làm hỏng ô `checks` và không chặn `completed`. Số viết kiểu Việt.

| Mã | Mức | Luật | Thông điệp |
|---|---|---|---|
| `AP-INPUT-STALE` | lỗi | input đang ghim = bản chốt mới nhất | "{file} đã có v{m}, bước này đang dùng v{n}. Bấm “Dùng v{m}”." |
| `AP-MISSING` | lỗi | tài sản có ở rendering và có code | "{asset} không còn ở bước 11." / "{asset} chưa có code." |
| `AP-VERSION` | lỗi | phiên bản rendering = `render.code_version`, tài sản `approved` | "{asset} · đang là v{a}, asset-manifest v{m} chốt ở v{b}. Chốt lại bước 12 (rồi 13, 14)." / "{asset} · đã sửa ở bước 11, chưa duyệt lại." |
| `AP-STYLE` | lỗi | không có lỗi luật style | "{asset} · {lỗi}." |
| `AP-PALETTE` | lỗi | `palette_tokens` ⊆ bảng màu visual-concept | "{asset} · màu “{token}” không có trong bảng màu visual-concept v{n}." |
| `AP-PART` | lỗi | code có mọi Part của manifest | "{asset} · code thiếu Part “{part}”." (kèm " (manifest có; {act} ở {shot} cần)" khi có action dùng) |
| `AP-STATE` | lỗi | code có mọi state mà manifest, motion-spec, storyboard dùng | "{asset} · code thiếu state “{state}” ({shot} dùng)." |
| `AP-NOT-DONE` | lỗi | mọi tài nguyên `completed` | "{k} tài nguyên chưa hoàn tất: {3 mã đầu}{ và k−3 tài nguyên khác}." |
| `AP-UNUSED` | cảnh báo | `used_in` không rỗng | "{asset} có trong manifest nhưng không shot nào của motion-spec dùng." |
| `AP-SPEC` | cảnh báo | manifest có đủ `appearance` (khi có chi tiết), `anchor`, `facing`, `content` (nhóm `infographic`/`interface`), `backdrop_layout` (phông nền); cùng luật `spec_missing` của bước 12 | "{asset} · thiếu {trường, …}; chạy lại AI chi tiết ở bước 11 hoặc sửa tay." |
| `AP-VIEW-STATE` | cảnh báo | code có mọi ô góc × trạng thái mà `states[].views` của manifest khai (`pairs_missing` của rendering), và mỗi shot của storyboard dùng `state` ở góc mà trạng thái đó có (góc: `subject_angle` với subject, `main_object_angle` với main_object, góc đầu với tài sản khác) | "{asset} · code thiếu trạng thái “{state}” ở góc {view}." / "{asset} · {shot} dùng trạng thái “{state}” ở góc {view}, trạng thái này không khai ở góc đó." |
| `AP-OWN-BACKGROUND` | cảnh báo | tài sản không phải `backdrop`, `own_background` = true (`coverage` ≥ 0,9); không chặn chốt. Hướng sửa: bước 11 | "{asset} tự tô nền hay khung phủ {p}% hộp của nó: trong shot nó sẽ hiện như một tấm thẻ dán lên phông. Vẽ lại ở bước 11, chỉ vẽ chính vật hay nội dung." |

Điều kiện chốt (`blockers[]`):

- có bản nháp;
- đủ input và qua cổng animatic;
- không có lỗi máy kiểm;
- khác bản chốt trước.

## Bảng `asset_production_versions` (visual-db)

| Cột | Kiểu | Ý nghĩa |
|---|---|---|
| `project_id`, `version` | `TEXT`, `INTEGER` | khoá chính |
| `status` | `TEXT` | `draft` hoặc `locked` |
| `doc` | `JSONB` | bản nháp: chỉ `assets[{asset_id, completion}]`; bản chốt: tài liệu đầy đủ |
| `input_refs` | `JSONB` | như `source_versions` |
| `revision` | `INTEGER` | tăng mỗi lần ghi bản nháp |
| `note` | `TEXT` | ghi chú lúc chốt |
| `created_at`, `updated_at`, `locked_at` | `TIMESTAMPTZ` | `locked_at` là NULL ở bản nháp |
| `locked_by` | `TEXT` | `creator` |

Chỉ mục duy nhất một phần `(project_id) WHERE status = 'draft'`. Dòng `locked` không bao giờ sửa. Xoá dự án xoá mọi dòng của dự án.

## Route công khai (`/v1/projects/{id}/asset-production`)

Mọi route ghi đều trả toàn màn như `GET /`.

| Method | Đường dẫn | Thân | Thành công | Lỗi |
|---|---|---|---|---|
| GET | `/` | — | `200` toàn màn (đọc lại code ở rendering) | `502` rendering không trả lời |
| POST | `/inputs/refresh` | — | `200`; chưa có bản nào thì tạo bản nháp v1; ghim input vào các bản chốt mới nhất; giữ `completion` của tài nguyên còn trong manifest | `409 inputs_missing`, `animatic_not_approved`, `production_locked` |
| POST | `/assets/{aid}/complete` | `{version, note}` | `200` | `404` tài nguyên lạ; `409 asset_changed`, `asset_has_errors`, `production_locked`, `production_no_draft`, `draft_changed` |
| POST | `/assets/{aid}/uncomplete` | — | `200` | `404`; `409 production_locked`, `production_no_draft` |
| GET | `/assets/{aid}/preview` | — | `200 image/png`, ảnh hiện tại ở rendering | `404` |
| GET | `/assets/{aid}/code` | — | `200 {asset_id, version, code}` | `404` |
| POST | `/lock` | `{note}` | `200` | `409 checks_failed` (kèm `blockers[]`), `nothing_changed`, `production_no_draft`, `asset_changed` (từ snapshot; kèm `assets[]`) |
| POST | `/unlock` | — | `200`; bản nháp `version + 1` giữ `completion` | `409 production_draft_exists`, `production_not_locked` |
| GET | `/versions/{n}` | — | `200 {version, status, note, locked_at, input_refs, document}` | `400`; `404` |

Toàn màn (`GET /`) gồm:

- `inputs[]`: mỗi mục `{input, file, step, version, latest_version, state}`, với `state` ∈ `locked`, `missing`, `stale`.
- `can_run`, `run_blocker`.
- `status`: `empty`, `draft` hoặc `locked`.
- `version`, `revision`.
- `assets[]`: phần tử của `assets[]` ở trên, cộng `checks_items[]` (mục máy kiểm của tài nguyên), `preview_url`, `fix_step` (`11` hoặc `12`: nơi nút "Sửa ở bước …" dẫn tới).
- `completed_count`, `total`.
- `checks[]`, `error_count`, `warning_count`, `blockers[]`, `can_lock`.
- `locked_version`, `locked_at`, `versions[]`.

### Xuất file

`GET /v1/projects/{id}/documents/asset-production.json` trả bản chốt mới nhất, kèm `Content-Disposition: attachment; filename="asset-production.json"`.

- `?version={n}`: bản chốt `n`.
- `?draft=true`: bản nháp hiện tại, đã dựng đầy đủ phần máy.
- Không có bản nào → `404`.

## Route nội bộ

### visual-service

`GET /internal/v1/visual/{project_id}/asset-production`: tài liệu chốt mới nhất; `?version={n}` cho bản cũ hơn. Chưa chốt → `404`. Không có event (ADR-0060): bước 16 so `source_versions.asset_production` của mình với bản chốt mới nhất.

### rendering: `POST /internal/v1/projects/{project_id}/assets/production-check`

Kiểm code đang lưu, không gọi model, không ghi gì.

- Thân: `{"assets":[{"asset_id":"AST-OBS-001","parts":["body","arm_left"],"states":["idle"],"pairs":[{"view":"front","state":"idle"}]}]}`. `pairs` tuỳ chọn: thiếu thì không kiểm ô. Thân hỏng, `asset_id` sai dạng, hay `view` ngoài từ vựng góc → `400`.
- `kit` tuỳ chọn (kit của dự án, cùng dạng với `draw-check`): có thì rendering đo tự vẽ nền (`own_background`, `coverage`) của mỗi tài sản đã có code; không có thì hai trường đó là `null`.
- `200 {"assets":[{asset_id, found, version, asset_status, code_status, style_errors[], parts_missing[], states_missing[], pairs_missing[], own_background, coverage}]}`:
  - `found = false` khi tài sản không có trong dự án; các trường khác lúc đó rỗng hoặc 0.
  - `code_status` ∈ `not_drawn`, `ok`, `has_errors`; `style_errors` lấy từ `check_style`, cùng luật với `GET …/assets/code-check`.
  - `parts_missing` là Part không có `<Part name>` trong code; `states_missing` là state không xuất hiện dạng chuỗi trong code.
  - `pairs_missing` là các `{view, state}` của `pairs` mà code không có: thiếu chuỗi góc (khi tài sản có từ hai góc) hoặc chuỗi trạng thái (khi có từ hai trạng thái). Đây là kiểm tĩnh, cùng cách nhận nhánh với `check_style`.

  - `own_background` (bool) và `coverage` (số 0–1, tỷ lệ điểm kín trong hộp alpha của ảnh nền trong suốt): tài sản không phải `backdrop` có `own_background` = true khi `coverage` ≥ 0,9 và cả bốn góc hộp đều kín (hình tròn có góc hở nên không bị báo). `backdrop` luôn là false và 0. Chưa đo (thiếu `kit` hay `code_status` ≠ `ok`) thì `null`.

### rendering: `POST /internal/v1/projects/{project_id}/assets/snapshot`

Chép code và ảnh hiện tại ra bộ file của một bản chốt bước 15.

- Thân: `{"version": 2, "assets":[{"asset_id":"AST-OBS-001","version":2}]}`. `version` là số bản chốt asset-production, nguyên dương.
- Rendering kiểm mọi tài sản có thật, đã có code và ảnh, và đang ở đúng `version`. Có mục sai → `409 {"error","code":"asset_changed","assets":[{"asset_id","expected","actual"}]}`, không ghi gì.
- Ghi `<asset_id>.tsx` (đúng chuỗi `code`) và `<asset_id>.png` (chép ảnh xem trước) vào `/shared/{project_id}/asset-production/.v{n}.tmp/`, rồi đổi tên thành `asset-production/v{n}/`. Thư mục `v{n}` đã có thì bị thay.
- `200 {"assets":[{"asset_id","file_path","preview_path"}]}`, đường dẫn tính từ `/shared/{project_id}/`.

Xoá dự án (`DELETE /internal/v1/projects/{project_id}/storyboard`) xoá thêm thư mục `/shared/{project_id}/asset-production`.

## Bảng mã lỗi HTTP (visual-service)

| HTTP | `code` | Khi nào |
|---|---|---|
| `400` | — | thân hỏng, số phiên bản sai |
| `404` | — | tài nguyên, phiên bản lạ; chưa chốt (route nội bộ, xuất file) |
| `409` | `inputs_missing` | một input chưa chốt (thông báo nêu file và bước) |
| `409` | `animatic_not_approved` | bản chốt animatic-review mới nhất không phải "Duyệt", hoặc ghim motion-spec cũ |
| `409` | `production_locked`, `production_no_draft` | ghi khi không có bản nháp |
| `409` | `production_draft_exists`, `production_not_locked` | mở khoá sai lúc |
| `409` | `asset_changed` | phiên bản tài sản đổi so với lúc đọc (Hoàn tất, chốt) |
| `409` | `asset_has_errors` | Hoàn tất tài nguyên còn lỗi máy kiểm |
| `409` | `draft_changed` | bản nháp vừa được ghi ở request khác |
| `409` | `checks_failed`, `nothing_changed` | chốt khi còn lỗi / không khác bản trước |
| `502` | — | rendering không trả lời |
