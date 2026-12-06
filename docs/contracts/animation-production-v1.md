# animation-production v1 (visual-service + orchestrator + rendering)

Hợp đồng của bước 16 "Sản xuất animation". Gồm:

- tài liệu `animation-production.json` (schema `"1.0"`), bảng `animation_production_versions`, bảng con `shot_production` và nhật ký `animation_builds` ở visual-service;
- **timeline JSON** của từng shot: tham số AI (hoặc Creator) điền cho từng action của motion-spec;
- route công khai (api-gateway → visual-service, tiền tố `/v1/projects/{id}/animation-production`), route xuất file, phát file, route nội bộ đọc bản chốt;
- lượt AI theo shot, vai `shot_timeline`, bước kênh `visual_animation`;
- đường render: visual-service → orchestrator → rendering (`render_shot`) → orchestrator → visual-service;
- route nội bộ mới của rendering: `animation/timeline-check`.

Thiết kế: [`cr-141-animation-production-design.md`](../../aidlc-docs/construction/plans/cr-141-animation-production-design.md). Mockup: `cr-141-animation-production-ui-mockup.html` (mã luật và `render_settings` trong mockup là tạm; contract này là bản đúng). Quyết định: [ADR-0063](../../aidlc-docs/decisions/ADR-0063-visual-service-owns-steps-16-21-and-deterministic-shot-builder.md); lưu trữ theo [ADR-0060](../../aidlc-docs/decisions/ADR-0060-versions-table-holds-draft.md); đường thực thi theo [ADR-0061](../../aidlc-docs/decisions/ADR-0061-animatic-video-built-by-video-assembly.md); file tài nguyên theo [ADR-0062](../../aidlc-docs/decisions/ADR-0062-asset-production-checks-only-and-snapshots-files.md).

Bước này **không vẽ và không viết code**. AI chỉ điền tham số; bộ dựng Remotion tất định ghép cảnh và render. Thân và trả về là JSON; lỗi có dạng `{"error":"<thông báo tiếng Việt>","code":"<mã>"}`, `code` có thể vắng. Không có event hay outbox của tài liệu (ADR-0060); chỉ lệnh/sự kiện thực thi `render_shot` đi qua RabbitMQ, như animatic.

## Input

| Input | Bước | Nguồn | Phần dùng |
|---|---|---|---|
| `asset-production.json` | 15 | `asset_production_versions` bản chốt mới nhất ([`asset-production-v1.md`](asset-production-v1.md)) | `assets[]`: `asset_id`, `name`, `file_path`, `version`, `layers`, `states`; `source_versions.motion_spec`, `.asset_manifest`, `.storyboard` |
| `motion-spec.json` | 13 | `motion_spec_versions`, **đúng bản asset-production ghim** ([`motion-spec-v1.md`](motion-spec-v1.md)) | `shots[]`: `shot_id`, `is_static`, `duration_seconds`, `actions[]` (`action_id`, `target_asset_id`, `type`, `description`, `start_time_seconds`, `end_time_seconds`, `easing`, `part`, `to_state`), `start_state`, `end_state`, `beat_id`, `unit_id` |
| `storyboard.json` | 11 | rendering `GET /internal/v1/visual/{id}/storyboard?version=`, **đúng bản motion-spec ghim** ([`storyboard-v1.md`](storyboard-v1.md)) | mỗi shot: `composition` (chủ thể, vật chính, vị trí, góc, `camera_view`), `asset_refs[{asset_id, state}]`, `on_screen_text[]`, `frame_path` |
| kit tham chiếu | — | visual-service, kit của dự án (như `GET /internal/v1/visual/{id}/kit`) | gửi nguyên cho bộ dựng; ghim bằng `kit_hash` |
| cài đặt render | — | orchestrator `GET /internal/v1/projects/{id}`: `render_quality`, `video_output_mode` | `render_settings` (mục dưới) |

Màu nền và màu chữ của khung lấy như bước 11 dựng khung (`BuildFrameSpec` của visual-service, từ các bản bước 8–10 mà storyboard đã ghim).

Bản nháp ghim `input_refs = {asset_production, motion_spec, storyboard, asset_manifest, kit_hash, render_settings}`. `motion_spec`, `storyboard`, `asset_manifest` là bản asset-production đã ghim, không ghim riêng.

### Cổng vào

Bước 16 chạy khi:

- có bản chốt `asset-production` (mọi tài nguyên đã `completed`, vì bước 15 không chốt được khi chưa đủ);
- motion-spec mà bản chốt asset-production đó ghim là bản chốt motion-spec mới nhất;
- dự án xuất video ngang (`video_output_mode = "long"`).

Không qua cổng → `409` (`inputs_missing`, `chain_outdated`, `output_mode_unsupported`), ô input hiện "Chưa chạy được: … ở bước {n}" kèm nút "Mở bước {n}".

### `render_settings`

Máy tính từ dự án, không ai sửa ở bước này (đổi ở Cài đặt dự án):

| `render_quality` | `width` × `height` | `fps` |
|---|---|---|
| `480p15` | 854 × 480 | 15 |
| `720p30` | 1280 × 720 | 30 |
| `1080p60` | 1920 × 1080 | 60 |
| `4k60` | 3840 × 2160 | 60 |

`render_settings = {quality, width, height, fps, container: "mp4", codec: "h264"}`. Giá trị lạ → bước không chạy (`502`, "orchestrator trả cài đặt render lạ").

## Timeline JSON (một shot)

AI hay Creator chỉ ghi hai thứ: `tracks[].params` và `extra_placements[]`. Mọi trường khác chép từ motion-spec và storyboard đã ghim.

```json
{"shot_id":"SH-002",
 "extra_placements":[{"asset_id":"AST-LABEL-001","position":"upper_right","angle":"front","state":""}],
 "tracks":[{"action_id":"ACT-003","params":{"transition":"crossfade"}},
           {"action_id":"ACT-004","params":{"from_opacity":0,"to_opacity":1}}]}
```

- `tracks`: đúng một mục cho mỗi action của shot trong motion-spec; shot `is_static` có `tracks: []`.
- `extra_placements`: tài sản có trong `asset_refs` của shot, bị action nhắm tới, nhưng khung storyboard không đặt (khung chỉ đặt chủ thể và vật chính). `position` trong từ vựng đóng của khung (`upper_left` … `full`) và chưa có tài sản nào ở đó; `angle` trong `views` của tài sản (trống = góc đầu); `state` là `state_id` của tài sản (trống = trạng thái của `asset_refs`, rồi trạng thái đầu). Tài sản đặt thêm có hạng `support`.

### Tham số theo loại action

Toạ độ tính trên **sân khấu 1280 × 720** (đúng khung storyboard), rồi cả sân khấu được phóng đều sang `width × height`.

| `type` | Cả tài sản (`part = ""`) | Bộ phận (`part ≠ ""`) |
|---|---|---|
| `translate` | đúng một trong hai: `to_position` (từ vựng khung, thêm `off_left`, `off_right`, `off_top`, `off_bottom`: ngay ngoài mép tương ứng) hoặc `by: {dx, dy}` (px sân khấu, `|dx|` ≤ 1280, `|dy|` ≤ 720); tuỳ chọn `arc` ∈ [−0,5; 0,5], mặc định 0 (đường thẳng; khác 0 là cung, độ cao = `arc` × quãng đường, dấu là phía) | chỉ `by: {dx, dy}`, tính theo cạnh dài của hình, mỗi số ∈ [−1; 1] |
| `scale` | `to_scale` ∈ [0,05; 8] (1 = cỡ trong khung); tuỳ chọn `origin` ∈ `center`, `top`, `bottom` (mặc định `center`) | `to_scale` ∈ [0,1; 4], quanh `pivot` của Part |
| `rotate` | `to_degrees` ∈ [−720; 720] (0 = như trong khung); `origin` như trên | `to_degrees` ∈ [−720; 720], quanh `pivot` của Part |
| `fade_in` | `from_opacity`, `to_opacity` ∈ [0; 1], `from_opacity` < `to_opacity` | như cột trái, độ mờ của Part |
| `fade_out` | `to_opacity` ∈ [0; 1] | như cột trái |
| `deform` | `mode` ∈ `squash_stretch`, `skew_x`, `skew_y`; `amount` ∈ [−0,5; 0,5], khác 0; `origin` như trên; `hold` (bool): `false` = đỉnh ở giữa action rồi về như cũ, `true` = giữ biến dạng từ cuối action | như cột trái, quanh `pivot` của Part |
| `state_change` | `transition` ∈ `cut` (đổi ngay ở `start_time_seconds`), `crossfade` (hoà hai trạng thái suốt action) | không hỗ trợ (`AN-UNSUPPORTED`) |

Khoá lạ, thiếu khoá bắt buộc, sai kiểu, ngoài khoảng → không phải mục máy kiểm: `PUT` trả `400`, reply AI bị từ chối (`502`).

### Bộ dựng làm gì (tất định)

- Bố cục đầu shot = bố cục khung storyboard: cùng bảng `POSITIONS`, `CAMERA_SCALE`, đo hộp hình như `host.tsx` (`StoryboardFrame`). `extra_placements` thêm vào cùng cách.
- Component tài nguyên import từ **file bước 15** `/shared/{id}/asset-production/v{p}/<asset_id>.tsx`, không bao giờ từ code đang sửa ở bước 11. `angle`, `state` truyền qua prop như khung.
- Mỗi thuộc tính (vị trí, cỡ, góc, độ mờ, biến dạng) của mỗi (tài sản, bộ phận) có giá trị nghỉ là giá trị trong khung. Một action nội suy từ giá trị lúc nó bắt đầu tới đích trong `[start_time_seconds, end_time_seconds]`, rồi giữ. Trước khi `fade_in` bắt đầu, tài sản ở `from_opacity`.
- `easing`: `linear` → tuyến tính; `ease-in`, `ease-out`, `ease-in-out` → `Easing.in/out/inOut(Easing.cubic)` của Remotion.
- Biến đổi cả tài sản bọc ngoài component (không cần component tự nhận `rotate`, `scale`, `opacity`). Biến đổi bộ phận đi qua context mới của kit mà `<Part name>` đọc; Part có action trong shot thì bỏ chuyển động tự chạy (`motion`) của nó suốt shot.
- `state_change` `crossfade`: hai bản của tài sản (trạng thái cũ, mới) cùng biến đổi, đổi độ mờ ngược nhau.
- Nhãn (`on_screen_text`) đi theo vị trí và độ mờ của tài sản `target`; không xoay, không co giãn, không biến dạng.
- Nền (backdrop) đứng yên; `camera_view` chỉ quyết cỡ hình như khung; không có chuyển động máy quay.
- Số khung = `round(duration_seconds × fps)`. Không âm thanh.

## Tài liệu `animation-production.json` (schema `"1.0"`)

Tên trường của shot lấy từ mẫu CSV `shot-status.csv` của Creator (`shot_id, asset_ids, render_path, status, review_note`). Trường ghi **mở rộng** là thêm ngoài mẫu.

Đầu tài liệu:

| Trường | Kiểu | Ý nghĩa |
|---|---|---|
| `schema_version` | chuỗi | luôn `"1.0"` |
| `project_id` | chuỗi | id dự án |
| `document_id` | chuỗi | `animation-production-v{version}` |
| `status` | chuỗi | `in_progress` ở bản nháp, `locked` ở bản chốt |
| `shots` | mảng | mỗi shot của motion-spec một mục, đúng thứ tự |
| `version` | số | **mở rộng** |
| `locked_at` | RFC 3339 hoặc `null` | **mở rộng** |
| `source_versions` | object | **mở rộng**; như `input_refs` |
| `render_settings` | object | **mở rộng**; mục trên |
| `review` | object | **mở rộng**; `{reviewer:"creator", approved_at, comments[{code, shot_id, text}]}`; `comments` là cảnh báo còn lại lúc chốt |

Mỗi phần tử `shots[]`:

| Trường | Kiểu | Ai ghi | Ý nghĩa |
|---|---|---|---|
| `shot_id` | chuỗi | máy | `SH-nnn` |
| `asset_ids` | mảng chuỗi | máy | tài sản bộ dựng import cho shot (khung + đặt thêm + đích action), theo thứ tự đặt; sau render lấy từ `used_assets` của bản render. CSV ghép bằng `;` |
| `render_path` | chuỗi | máy | `animation/v{n}/shots/<shot_id>_v{k}.mp4` (tính từ `/shared/{project_id}/`); `""` khi chưa có bản render dùng được |
| `status` | chuỗi | máy | `not_started`, `timeline_ready`, `rendering`, `ready_for_review`, `needs_fix` (luật dưới). `approved` của mẫu là việc của bước 17, bước 16 không ghi |
| `review_note` | chuỗi | Creator | ghi chú của Creator cho shot |
| `version` | số | máy | **mở rộng**; `k` của bản render (đếm theo shot trong dự án, không cấp lại); `0` khi chưa render |
| `preview_path` | chuỗi | máy | **mở rộng**; ảnh khung cuối `animation/v{n}/shots/<shot_id>_v{k}.png` |
| `source_project` | chuỗi | máy | **mở rộng**; toàn bộ input của lần render `animation/v{n}/shots/<shot_id>_v{k}.json` (dựng lại được) |
| `is_static`, `duration_seconds` | | máy | **mở rộng**; chép từ motion-spec |
| `rendered_duration_seconds` | số | máy | **mở rộng**; đo từ file |
| `used_assets` | mảng | máy | **mở rộng**; `[{asset_id, version}]` bộ dựng thật sự import |
| `timeline` | object | AI / Creator (`params`, `extra_placements`); máy (phần còn lại) | **mở rộng**; `{extra_placements[], tracks[{action_id, target_asset_id, part, type, start_time_seconds, end_time_seconds, easing, to_state, params}]}` |
| `error` | chuỗi | máy | **mở rộng**; lỗi render gần nhất, `""` khi không có |

Luật của `status` (theo thứ tự):

1. `rendering`: bản render mới nhất của shot đang `pending` hoặc `running` (chưa quá hạn).
2. `needs_fix`: shot có lỗi máy kiểm (trừ `AN-NOT-RENDERED`), hoặc bản render mới nhất `failed`.
3. `ready_for_review`: bản render `ready` mới nhất có `render_hash` bằng `render_hash` hiện tại.
4. `timeline_ready`: shot tĩnh, hoặc mọi action đã có tham số.
5. `not_started`: còn lại.

Ví dụ (dữ liệu minh hoạ):

```json
{"schema_version":"1.0","project_id":"black-hole-001","document_id":"animation-production-v1","status":"locked","version":1,
 "locked_at":"2026-12-06T10:40:00Z",
 "source_versions":{"asset_production":1,"motion_spec":2,"storyboard":3,"asset_manifest":2,"kit_hash":"3f9c…","render_settings":"1080p60"},
 "render_settings":{"quality":"1080p60","width":1920,"height":1080,"fps":60,"container":"mp4","codec":"h264"},
 "shots":[{"shot_id":"SH-001","asset_ids":["AST-ASTRONAUT-001","AST-BH-001"],
   "render_path":"animation/v1/shots/SH-001_v2.mp4","status":"ready_for_review","review_note":"",
   "version":2,"preview_path":"animation/v1/shots/SH-001_v2.png","source_project":"animation/v1/shots/SH-001_v2.json",
   "is_static":false,"duration_seconds":5.0,"rendered_duration_seconds":5.0,
   "used_assets":[{"asset_id":"AST-ASTRONAUT-001","version":1},{"asset_id":"AST-BH-001","version":1}],
   "timeline":{"extra_placements":[],"tracks":[
     {"action_id":"ACT-001","target_asset_id":"AST-ASTRONAUT-001","part":"","type":"translate","start_time_seconds":0,"end_time_seconds":4.5,"easing":"linear","to_state":"","params":{"to_position":"center","arc":0}},
     {"action_id":"ACT-002","target_asset_id":"AST-BH-001","part":"","type":"scale","start_time_seconds":0.5,"end_time_seconds":5,"easing":"ease-in-out","to_state":"","params":{"to_scale":1.3,"origin":"center"}}]},
   "error":""}],
 "review":{"reviewer":"creator","approved_at":"2026-12-06T10:40:00Z","comments":[]}}
```

### Xuất CSV đúng mẫu Creator

`GET /v1/projects/{id}/documents/shot-status.csv` (cùng `?version=`, `?draft=true` như JSON): đúng 5 cột `shot_id,asset_ids,render_path,status,review_note`, `asset_ids` ghép bằng `;`.

## Máy kiểm

Chạy mỗi lần đọc toàn màn và mỗi lần ghi. Mục `{code, level, shot_id, action_id, text}`; `level` ∈ `error`, `warning`. Lỗi chặn chốt; cảnh báo không chặn và vào `review.comments` khi chốt. Số viết kiểu Việt (dấu phẩy).

| Mã | Mức | Luật | Thông điệp |
|---|---|---|---|
| `AN-INPUT-STALE` | lỗi | input ghim = bản mới nhất (asset-production, kit, cài đặt render) | "{file} đã có v{m}, bước này đang dùng v{n}. Bấm “Dùng v{m}”." / "Kit tham chiếu đã đổi sau khi bước này ghim. Bấm “Dùng bản mới” rồi render lại." / "Cài đặt render đã đổi ({cũ} → {mới}). Bấm “Dùng bản mới” rồi render lại." |
| `AN-CHAIN` | lỗi | motion-spec mà asset-production ghim = bản chốt motion-spec mới nhất | "motion-spec.json đã có v{m}, asset-production v{p} chốt theo v{n}. Duyệt lại bước 14 rồi chốt lại bước 15." |
| `AN-ASPECT` | lỗi | `video_output_mode = long` | "Dự án xuất video dọc; bước 16 hiện chỉ dựng được khung ngang 16:9 của storyboard." |
| `AN-PARAMS` | lỗi | mọi action của shot không tĩnh có `params` | "{shot} · {act} ({type}) chưa có tham số. Bấm “Tạo timeline” hoặc “Sửa”." |
| `AN-TIMELINE-STALE` | lỗi | `input_hash` lúc viết timeline = `input_hash` hiện tại | "{shot} · timeline viết khi {phần} khác bây giờ. Tạo lại hoặc xác nhận vẫn hợp." (`{phần}` ∈ "action ở bước 13", "khung ở bước 11", "tài nguyên ở bước 15") |
| `AN-UNSUPPORTED` | lỗi | bộ dựng làm được action | "{shot} · {act}: bộ dựng chưa làm được hành động trên nền {asset}. Sửa action ở bước 13." / "{shot} · {act}: bộ dựng chưa đổi trạng thái riêng một bộ phận (“{part}”). Sửa action ở bước 13." |
| `AN-PLACEMENT` | lỗi | đích của action có trong khung hoặc trong `extra_placements` | "{shot} · {act} dùng {asset}, khung storyboard không đặt tài sản này. Thêm vị trí cho nó trong timeline, hoặc đặt nó vào bố cục ở bước 11." |
| `AN-POSITION-TAKEN` | lỗi | vị trí đặt thêm chưa có tài sản; tài sản đặt thêm có trong `asset_refs` của shot | "{shot} · {asset} đặt ở “{position}”, vị trí này đã có {asset2}." / "{shot} · {asset} không có trong shot ở storyboard v{n}." |
| `AN-OVERLAP` | lỗi | hai action không cùng đổi một thuộc tính của cùng (tài sản, bộ phận) trong thời gian chồng nhau | "{shot} · {act1} và {act2} cùng đổi {thuộc tính} của {asset}{ / “{part}”} trong {s}–{e} s." |
| `AN-NOT-RENDERED` | lỗi | shot có bản render `ready` khớp `render_hash` hiện tại | "{shot} chưa render." / "{shot} · bản render v{k} cũ hơn timeline hoặc cài đặt hiện tại. Bấm “Render lại”." |
| `AN-RENDER-FAILED` | lỗi | bản render mới nhất không `failed` | "{shot} · render v{k} lỗi: {lỗi}." |
| `AN-RENDER-DURATION` | lỗi | `|rendered_duration_seconds − duration_seconds|` ≤ 1 / `fps` | "{shot} · mp4 dài {a} s, motion-spec {b} s, lệch hơn một khung hình." |
| `AN-EXTRA-PLACEMENT` | cảnh báo | — (báo mỗi tài sản đặt thêm) | "{shot} · {asset} không có trong khung storyboard; timeline đặt nó ở “{position}”." |
| `AN-OUT-OF-FRAME` | cảnh báo | tâm tài sản sau `translate` nằm trong sân khấu (trừ đích `off_*`) | "{shot} · {act}: tâm {asset} kết thúc ngoài khung ({x}, {y})." |
| `AN-STATE-SAME` | cảnh báo | `to_state` khác trạng thái tài sản lúc action bắt đầu | "{shot} · {act} đổi {asset} sang “{state}”, nhưng nó đang ở trạng thái này." |

Điều kiện chốt (`blockers[]`): có bản nháp; qua cổng vào; không lỗi máy kiểm; không bản render hay lượt AI đang chạy; khác bản chốt trước (so `shots[].version`, `review_note`, `input_refs`).

## Bảng (visual-db)

`animation_production_versions` (ADR-0060): `project_id TEXT, version INTEGER` (khoá chính), `status TEXT` (`draft`/`locked`), `doc JSONB` (bản nháp: `{render_settings}`; bản chốt: tài liệu đầy đủ), `input_refs JSONB`, `revision INTEGER`, `note TEXT`, `created_at, updated_at, locked_at TIMESTAMPTZ`, `locked_by TEXT`. Chỉ mục duy nhất một phần `(project_id) WHERE status = 'draft'`. Dòng `locked` không sửa.

`shot_production` (bảng con; một dòng mỗi shot của mỗi phiên bản): `project_id TEXT, version INTEGER, shot_id TEXT` (khoá chính; `(project_id, version)` tham chiếu `animation_production_versions`), `position INTEGER` (thứ tự), `timeline JSONB` (`{extra_placements, tracks[{action_id, params}]}`), `creator_fields JSONB` (`["ACT-003.params", "extra_placements", "review_note"]`), `input_hash TEXT` (lúc timeline được viết hoặc xác nhận), `written_at TIMESTAMPTZ`, `review_note TEXT`, `build_no INTEGER NULL` (bản render mới nhất), `render_status TEXT` (`none`, `pending`, `running`, `ready`, `failed`), `render_hash TEXT`, `shot_version INTEGER`, `render_path, preview_path, source_project TEXT`, `rendered_duration_seconds DOUBLE PRECISION`, `used_assets JSONB`, `render_error TEXT`, `revision INTEGER`, `updated_at TIMESTAMPTZ`. Chỉ ghi dòng của phiên bản đang `draft`. Dòng của phiên bản `locked` không sửa.

`animation_builds` (nhật ký render): `project_id TEXT, build_no INTEGER` (khoá chính, đếm theo dự án), `version INTEGER`, `shot_id TEXT`, `shot_version INTEGER` (`k`, = lớn nhất của shot trong dự án + 1), `render_hash TEXT`, `request JSONB` (lệnh đã gửi), `status TEXT` (`pending`, `running`, `ready`, `failed`), `render_path, preview_path, source_project TEXT`, `duration_seconds DOUBLE PRECISION`, `used_assets JSONB`, `error TEXT`, `requested_at, finished_at TIMESTAMPTZ`.

Cột `project_visual.animation_model` (`''` = mặc định của bước `visual_animation`). Xoá dự án xoá mọi dòng của ba bảng.

`input_hash` của shot = băm của: action của shot ở motion-spec (trừ `description`), spec khung (vị trí, góc, trạng thái, `camera_view`, nhãn, nền), `version` các tài sản trong shot ở asset-production. `render_hash` = băm của `input_hash`, `timeline` (kể cả `extra_placements`), `render_settings`, `kit_hash`.

## Route công khai (`/v1/projects/{id}/animation-production`)

Mọi route ghi trả toàn màn như `GET /`.

| Method | Đường dẫn | Thân | Thành công | Lỗi |
|---|---|---|---|---|
| GET | `/` | — | `200` toàn màn | `502` orchestrator/rendering không trả lời |
| POST | `/inputs/refresh` | — | `200`; chưa có bản nào thì tạo bản nháp v1; ghim input mới nhất; thêm/bỏ dòng `shot_production` theo motion-spec; giữ timeline, ghi chú, bản render của shot còn lại | `409 inputs_missing`, `chain_outdated`, `output_mode_unsupported`, `animation_locked`, `build_running` |
| PUT | `/model` | `{model}` | `200`; `''` = mặc định | `400` |
| POST | `/shots/{shot}/generate` | `{note}` | `200`; lượt AI của shot (qua `/visual/ai-runs`, xem trước rồi áp dụng). Áp dụng ghi timeline, `input_hash`, rồi tạo một bản render như `/shots/{shot}/render` nếu shot không có lỗi chặn render (có lỗi thì chỉ lưu, shot về `needs_fix`) | `404`; `409 inputs_missing`, `inputs_outdated`, `animation_locked`, `animation_no_draft`, `unit_running`, `build_running`, `shot_changed_since_preview`, `run_cancelled`; `502` |
| PUT | `/shots/{shot}/timeline` | `{fields:{tracks?, extra_placements?, review_note?}}` | `200`; trường gửi lên thay toàn bộ và thành của Creator | `404`; `400` sai hình dạng; `409 animation_locked`, `animation_no_draft`, `unit_running`, `build_running`, `draft_changed` |
| POST | `/shots/{shot}/confirm` | — | `200`; timeline lấy `input_hash` hiện tại | `404`; `409 timeline_incomplete`, `animation_locked`, `animation_no_draft` |
| POST | `/shots/{shot}/render` | — | `200`; thêm dòng `animation_builds` `pending`, gửi orchestrator | `404`; `409 timeline_incomplete`, `checks_failed` (shot có lỗi chặn render: `AN-TIMELINE-STALE`, `AN-UNSUPPORTED`, `AN-PLACEMENT`, `AN-POSITION-TAKEN`, `AN-OVERLAP`; kèm `checks[]`), `build_running`, `inputs_outdated`, `animation_locked`, `animation_no_draft`; `502` orchestrator (bản render ghi `failed`) |
| POST | `/render` | `{shots:[shot_id]}` | `200`; như trên cho từng shot; shot không render được nằm trong `skipped[{shot_id, code}]` | `400` danh sách rỗng hay shot lạ; `409` như trên ở mức bản nháp |
| POST | `/lock` | `{note}` | `200` | `409 checks_failed` (kèm `blockers[]`), `nothing_changed`, `animation_no_draft` |
| POST | `/unlock` | — | `200`; bản nháp `version + 1`, chép dòng `shot_production` (timeline, ghi chú, bản render) | `409 animation_draft_exists`, `animation_not_locked` |
| GET | `/versions/{n}` | — | `200 {version, status, note, locked_at, input_refs, document}` | `400`; `404` |

Toàn màn (`GET /`): `inputs[]` (`{input, file, step, version, latest_version, state}`; `input` ∈ `asset_production`, `motion_spec`, `storyboard`, `kit`, `render_settings`; `state` ∈ `locked`, `missing`, `stale`), `can_run`, `run_blocker`, `render_settings`, `status` (`empty`, `draft`, `locked`), `version`, `revision`, `shots[]` (phần tử `shots[]` của tài liệu cộng `creator_fields[]`, `checks[]`, `build` (`{build_no, status, requested_at, finished_at}` hoặc `null`; quá `ANIMATION_BUILD_TIMEOUT` chưa có kết quả thì hiện `failed`), `video_url`, `preview_url`, `fix_step` (`11`, `13`, `15` hoặc `null`)), `rendered_count`, `total`, `checks[]`, `error_count`, `warning_count`, `blockers[]`, `can_lock`, `locked_version`, `locked_at`, `versions[]`, `model`, `default_model`, `models[]`.

### Xuất và phát file

- `GET /v1/projects/{id}/documents/animation-production.json`: bản chốt mới nhất (`attachment`); `?version={n}`; `?draft=true` bản nháp đã dựng đủ phần máy. `404` khi không có.
- `GET /v1/projects/{id}/documents/shot-status.csv`: như trên, dạng CSV của Creator.
- `GET /v1/projects/{id}/animation/v{n}/shots/{file}` (api-gateway, đọc thẳng `/shared/{id}/animation/`): chỉ tên `SH-\d{3}_v\d+\.(mp4|png)`; có Range; tên khác `400`, không có `404`.

## Lượt AI theo shot

- Vai `shot_timeline`, bước kênh `visual_animation`, qua `/v1/projects/{id}/visual/ai-runs` ([`ai-runs-v1.md`](ai-runs-v1.md)); cờ đang chạy `{scope: "animation", key: shot_id}`.
- Web-gui chạy hàng đợi: mỗi shot (theo phạm vi Creator chọn: chưa xong / tất cả / chỉ shot lỗi) một lượt, theo thứ tự shot; lượt kế chỉ mở khi lượt trước `applied` hoặc `cancelled`; đóng hộp thoại thì dừng hàng.
- Prompt nhận: shot (action đầy đủ kèm `description`, `start_state`, `end_state`, thời lượng), bố cục khung (vị trí, góc, trạng thái, `camera_view`, nhãn), tài sản của shot (tên, loại, bộ phận, trạng thái), từ vựng vị trí, bảng tham số theo loại, tham số cuối của shot trước (cùng tài sản), trường Creator đã sửa, ghi chú. Lời prompt do Creator duyệt (task soạn lời riêng).
- Reply: `{"shot_id":"SH-002","extra_placements":[…],"tracks":[{"action_id":"ACT-003","params":{…}}]}`. Khoá lạ ở bất kỳ cấp nào (kể cả code, tsx, svg), tập `action_id` khác action của shot, tham số sai hình dạng hay ngoài khoảng → `502`, không ghi. Vi phạm luật máy kiểm giữ lại và hiện ở máy kiểm.
- Xem trước: `{shot_id, timeline, checks, creator_kept, still_png_base64, revision}`; `still_png_base64` là khung cuối shot do rendering `timeline-check` dựng (không ghi gì). Áp dụng ghi timeline và `input_hash`, rồi tạo bản render; `revision` của dòng shot đã đổi sau xem trước → `409 shot_changed_since_preview`.

## Route nội bộ

### visual-service

- `GET /internal/v1/visual/{project_id}/animation-production`: tài liệu chốt mới nhất; `?version={n}`. `404` khi chưa chốt. Bước 17 so `source_versions.animation_production` của mình với bản chốt mới nhất; không có event.
- `POST /internal/v1/visual/{project_id}/animation/builds/{n}/result` (orchestrator gọi): `{status:"ready"|"failed", video_path, poster_path, source_path, duration_seconds, used_assets:[{asset_id, version}], error}` → `204`. Đường dẫn tuyệt đối dưới `/shared/{project_id}/animation/`; lưu phần tương đối. Build không có → `404`; đã có kết quả → `409 build_finished` (orchestrator không thử lại). `ready` thiếu đường dẫn hay thời lượng → `400`. Kết quả chép vào dòng `shot_production` chỉ khi dòng đó thuộc bản nháp và `build_no` của dòng = `n`; không thì chỉ ghi vào `animation_builds`.

### orchestrator: `POST /internal/v1/projects/{project_id}/shot-render`

visual-service gọi `{build_no, plan}` → `202`. Như animatic: gửi lệnh ngoài saga, chờ sự kiện rồi gọi route `result`; lệnh dead-letter hoặc sự kiện không ghi được sau số lần thử → gọi `result` với `failed`. Thiếu `build_no`/`plan` → `400`.

Lệnh `render_shot` (exchange `commands.direct`, routing key `rendering`, queue có sẵn `rendering.commands`), envelope như `render_scenes`; `payload`:

```json
{"event_type":"render_shot","build_no":12,"shot_id":"SH-001","shot_version":2,
 "output":{"dir":"/shared/{id}/animation/v1/shots","name":"SH-001_v2","width":1920,"height":1080,"fps":60,"codec":"h264"},
 "duration_seconds":5.0,"kit":{…},
 "frame":{"background":{"asset_id":"","color":"#0F1B3D"},"camera_view":"wide","text_color":"#FFFFFF",
   "placements":[{"asset_id":"AST-ASTRONAUT-001","role":"subject","position":"lower_left","angle":"front","state":"idle","source":"storyboard"}],
   "on_screen_text":[{"text":"Chân trời sự kiện","min_px":28,"target":"AST-BH-001","style":"callout"}]},
 "assets":[{"asset_id":"AST-ASTRONAUT-001","name":"Astronaut","version":1,"file_path":"/shared/{id}/asset-production/v1/AST-ASTRONAUT-001.tsx"}],
 "tracks":[{"action_id":"ACT-001","target_asset_id":"AST-ASTRONAUT-001","part":"","type":"translate","start_time_seconds":0,"end_time_seconds":4.5,"easing":"linear","to_state":"","params":{"to_position":"center","arc":0}}]}
```

Rendering kiểm: mọi đường dẫn nằm trong `/shared/{project_id}/`; file tài nguyên có; component có export đúng tên; Part mà track nhắm có `<Part name>` trong code; tham số đúng bảng trên. Rồi dựng, ghi `<name>.mp4`, `<name>.png` (khung cuối), `<name>.json` (đúng payload) vào thư mục tạm, đổi tên vào `output.dir`; không ghi đè file đã có (trùng tên → lỗi). Sự kiện (outbox của rendering, `orchestrator.events`): `{event_type:"shot_rendered", build_no, video_path, poster_path, source_path, duration_seconds, used_assets}` hoặc `{event_type:"shot_render_failed", build_no, error_message}`. Thiếu `build_no` → bỏ lệnh. Lệnh `render_shot` không bị huỷ theo lệnh huỷ bước saga của dự án; nếu bị bỏ thì phải phát `shot_render_failed`.

### rendering: `POST /internal/v1/projects/{project_id}/animation/timeline-check`

Thân như `payload` của `render_shot` bỏ `output`, `build_no`, `shot_version`, thêm `still_at_seconds` (mặc định `duration_seconds`). Không ghi gì. `200 {"errors":[{"code","action_id","text"}], "png_base64"}`: `code` ∈ `asset_file_missing`, `component_missing`, `part_missing`, `params_invalid`, `build_failed`; có lỗi thì `png_base64` rỗng. Thân hỏng → `400`. Bộ dựng không chạy được → `503`.

Xoá dự án: visual-service xoá dòng ba bảng; rendering xoá `/shared/{project_id}/animation` cùng route xoá storyboard của dự án (như `asset-production`).

## Bảng mã lỗi HTTP (visual-service)

| HTTP | `code` | Khi nào |
|---|---|---|
| `400` | — | thân hỏng; trường lạ; tham số sai hình dạng hay ngoài khoảng; số phiên bản sai |
| `404` | — | shot, phiên bản, bản render lạ; chưa chốt (nội bộ, xuất file) |
| `409` | `inputs_missing` | chưa có bản chốt asset-production ("asset-production.json chưa chốt ở bước 15") |
| `409` | `chain_outdated` | motion-spec có bản chốt mới hơn bản asset-production ghim |
| `409` | `output_mode_unsupported` | dự án xuất video dọc |
| `409` | `inputs_outdated` | input có bản mới hơn bản đang ghim (chặn AI và render) |
| `409` | `animation_locked`, `animation_no_draft`, `animation_draft_exists`, `animation_not_locked` | sai trạng thái bản nháp/chốt |
| `409` | `timeline_incomplete` | render hay xác nhận khi còn action chưa có tham số |
| `409` | `build_running` | shot đang có bản render chưa xong |
| `409` | `unit_running`, `shot_changed_since_preview`, `run_cancelled` | lượt AI |
| `409` | `draft_changed` | dòng shot vừa được ghi ở request khác |
| `409` | `build_finished` | kết quả thứ hai cho một bản render (route nội bộ) |
| `409` | `checks_failed`, `nothing_changed` | render shot còn lỗi; chốt |
| `502` | — | AI trả lời không dùng được; orchestrator không nhận lệnh (bản render ghi `failed`); rendering hay orchestrator không trả lời; cài đặt render lạ |
