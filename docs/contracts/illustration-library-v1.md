# illustration-library v1

Thư viện hình minh hoạ do rendering giữ (CR-116, [ADR-0050](../../aidlc-docs/decisions/ADR-0050-rendering-owns-illustrations-kit-is-reference-data.md)): thư mục, hình, duyệt, Hình mẫu, xem trước, bộ vẽ AI, sao lưu. Mã: `services/rendering/` (`domain/illustration.py`, `application/illustration_*.py`, `adapters/http/illustrations.py`, `adapters/persistence/illustration_repository.py`). Hình vẽ theo bộ thông số (kit) của một **phong cách tham chiếu** (`ref_id`, ví dụ `R12`) ở visual-service.

Thiết kế: [cr-116-visuals-to-rendering-design.md](../../aidlc-docs/construction/plans/cr-116-visuals-to-rendering-design.md) §3–§4. Prompt: [`prompt-library-v1.md`](prompt-library-v1.md).

## Quy ước chung

- api-gateway chuyển nguyên request và response tới rendering (`RENDERING_URL`, mạng `backend`).
- Thân yêu cầu và trả về là JSON, trừ ảnh (`image/png`, `image/gif`) và file sao lưu (`application/zip`). Thân không phải JSON, hoặc trường sai kiểu → `400 {"error":"invalid JSON body"}`. Trường lạ bị bỏ.
- Lỗi: `{"error":"<thông báo tiếng Việt cho Creator>"}`. Code hình bị bộ dựng từ chối: `422 {"error","diagnostics":[{"message","line"}]}` (`line` có thể `null`).
- Hình dựng theo `ref_id`: rendering lấy kit bằng `GET /internal/v1/reference-styles/{ref_id}/kit` của visual-service mỗi lần dựng rồi gọi use case xem trước trong cùng tiến trình (cùng hàng đợi một-yêu-cầu-một-lúc với `POST /v1/illustrations/preview`). `ref_id` trống → `400`; phong cách không có → `404`; phong cách chưa có kit → `409`; visual-service hoặc bộ dựng không chạy được → `503`.
- Hình lưu `ref_id` của lần vẽ đầu và giữ nguyên khi sửa. Hình có sẵn của kit (`builtin`) không có `ref_id`: muốn dựng ảnh (xem lần đầu, `rerender`) phải gửi `?ref_id=`.

## Hình (`Illustration`)

```json
{ "id": "…", "kind": "figure|backdrop", "name": "SchoolBus", "title": "", "folder_id": "phuong-tien",
  "tags": [], "description": "", "usage": "", "code": "…",
  "ref_id": "R12", "detail_level": "rich|medium|silhouette", "builtin": false, "exemplar": false,
  "source_id": "…", "home_folder_id": "…", "warnings": [{"message","line"}],
  "status": "draft|approved", "version": 1, "has_preview": true, "created_at": "RFC3339", "updated_at": "RFC3339" }
```

`code`, `source_id`, `home_folder_id` bỏ khỏi JSON khi trống (hình có sẵn không có `code`). `name` là component được export: PascalCase, 2–41 ký tự chữ/số, duy nhất toàn thư viện. `folder_id` là slug chữ thường không dấu. Thẻ được cắt khoảng trắng, hạ chữ thường, bỏ trùng.

- `detail_level` là mức chi tiết mà bộ kiểm tra tĩnh dùng (số hình con, số gradient tự viết) và là đoạn mức chi tiết của khối `{{build}}` trong prompt bộ vẽ; hình thư viện vẽ độc lập chỉ có đoạn này. Hình của tài sản dự án còn được kiểm một `<Part>` cho mỗi mục `articulation` (luật P1) và, khi `views` có nhiều góc, prop `angle` xử lý đủ các góc (luật G1); xem [storyboard-v1.md](storyboard-v1.md).
- **Hình có sẵn** (`builtin`, id `builtin-<Tên>`): 34 hình và 6 nền của kit, nạp lại mỗi lần khởi động; **Hình mẫu** (`exemplar`): hình AI học theo, ở thư mục `hinh-mau`, tối đa 5. Cả hai chỉ đọc: sửa/vẽ lại/duyệt/xoá → `403`.
- Đổi `code` hoặc `name` của một hình → về `draft`, `version` + 1, dựng lại ảnh. Chỉ đổi thư mục/tiêu đề/thẻ/mô tả thì giữ trạng thái và không dựng.
- Thư mục `hinh-mau` không nhận hình bằng tay (tạo/sửa/vẽ vào đó → `422`).

## Route

| Route | Việc | Trả về / lỗi |
|---|---|---|
| `GET /v1/illustration-folders` | | `{"folders":[{id,name,description,position,is_system}]}` |
| `POST /v1/admin/illustration-folders` | `{id,name,description}` | `201` thư mục; `400` id/tên sai; `409` id đã dùng |
| `DELETE /v1/admin/illustration-folders/{id}` | chỉ thư mục rỗng của Creator | `204`; `403` thư mục hệ thống; `404`; `409` còn hình |
| `GET /v1/illustration-style[?ref_id=]` | Hình mẫu và mô tả phong cách | `{"exemplar_ids":[…],"max_exemplars":5,"style":null\|{id,name,summary,drawing,layout}}`; `404` khi `ref_id` không có |
| `GET /v1/illustrations?folder=&q=&status=` | `q` khớp tên, tiêu đề, thẻ, mô tả | `{"illustrations":[…]}`, hình có sẵn trước, rồi theo thư mục và tiêu đề |
| `GET /v1/illustrations/{id}` | | hình; `404` |
| `GET /v1/illustrations/{id}/preview.png`, `preview.gif` `[?ref_id=]` | ảnh đã lưu; chưa có cho phiên bản hiện tại thì dựng rồi lưu | `Cache-Control: private, max-age=86400`; `404` nếu không có ảnh loại đó |
| `POST /v1/illustration-tries` | `{name,code,kind,detail_level,ref_id}`; dựng thử, không lưu | `{"png":b64,"gif":b64,"warnings":[…]}`; `422` kèm `diagnostics` |
| `POST /v1/admin/illustrations` | `{name,title,folder_id,tags,description,usage,code,kind,detail_level,ref_id}`; dựng trước khi lưu | `201` hình `draft` `version 1`; `422`/`404` thư mục/`409` tên trùng/`400` |
| `PUT /v1/admin/illustrations/{id}` | như trên; `code`, `folder_id`, `name` trống giữ giá trị cũ (`title` trống lấy theo `name`); `kind`, `detail_level`, `ref_id` đã chốt ở lần vẽ đầu, `ref_id` chỉ nhận khi hình chưa có phong cách và `code` đổi | `200` hình |
| `POST /v1/admin/illustrations/{id}/status` | `{status:"draft"\|"approved"}` | `200` hình; `400` trạng thái lạ; `403` |
| `POST /v1/admin/illustrations/{id}/rerender[?ref_id=]` | dựng lại ảnh phiên bản hiện tại | `{"png":b64,"gif":b64}` |
| `DELETE /v1/admin/illustrations/{id}` | xoá hàng và thư mục ảnh | `204`; `403`; `404` |
| `POST /v1/admin/illustrations/{id}/exemplar` | sao hình đã duyệt (không phải hình có sẵn) vào `hinh-mau` dưới tên `<Tên>Mau` (rồi `Mau2`…) | `201` bản sao; `409` đã có bản mẫu / đủ 5; `422` hình chưa duyệt hoặc là hình có sẵn |
| `DELETE /v1/admin/illustrations/{id}/exemplar` | bản sao bị xoá (`204`); hình mẫu gốc về `home_folder_id` (`200` hình) | `409` không phải Hình mẫu |
| `POST /v1/admin/illustrations/draw` | `{description,folder_id,name,model,kind,detail_level,ref_id}` | `201` hình `draft`; xem mục Bộ vẽ AI |
| `POST /v1/admin/illustrations/{id}/redraw` | `{note,model,ref_id}`; giữ tên, ra phiên bản `draft` mới | `200` hình |
| `GET /v1/admin/illustrations/export` | cả thư viện thành ZIP | `application/zip`, `Content-Disposition: attachment; filename="conceptflow-thu-vien-hinh-YYYYMMDD-HHMM.zip"`, `no-store` |
| `POST /v1/admin/illustrations/import[?on_conflict=skip\|replace][&ref_id=]` | thân là ZIP thô, tối đa 256 MB | `200` báo cáo; `400` file không hợp lệ/`on_conflict` lạ/thân trống; `413` quá lớn |

Mọi lỗi không nêu: `400` với thông báo của luật bị vi phạm. Lỗi không lường trước: `500 {"error"}` và ghi log.

## Bộ vẽ AI

- Tối đa 3 lượt gọi model (`MAX_DRAW_ATTEMPTS`). Mỗi lượt qua llm-service `POST /v1/chat` (`role` = role prompt, `step="illustrations"`, `phase="attempt_N"`, `temperature` 0.5, `max_tokens` = `ILLUSTRATION_MAX_OUTPUT_TOKENS`); không có `model` trong yêu cầu thì lấy model mặc định của bước `illustrations`.
- Câu trả lời đúng khuôn `TÊN / TÊN HIỂN THỊ / THẺ / MÔ TẢ / CÁCH GỌI` và một khối ```` ```tsx ````; sai khuôn hoặc code bị bộ dựng từ chối thì lượt sau gửi lại câu hỏi gốc kèm code lần trước và lỗi có số dòng. Qua 3 lượt vẫn hỏng → `422` (có `diagnostics` nếu lượt cuối là lỗi code) với thông báo bắt đầu "AI vẽ 3 lần vẫn chưa qua kiểm tra".
- Prompt hệ thống đọc từ llm-service mỗi lần vẽ: `illustration_drawer` (hình) hoặc `illustration_backdrop_drawer` (nền). Hình tham chiếu nối vào prompt: Hình mẫu (cho hình, cũ nhất trước) rồi tối đa 2 hình đã duyệt cùng loại và cùng thư mục.
- Redraw giữ tên component; AI đổi tên → lỗi và không lưu.
- Lỗi model (HTTP): `502` key bị từ chối / hết số dư / hết hạn mức token / rỗng / kết quả không dùng được / llm-service hoặc nhà cung cấp lỗi; `429` bị giới hạn tốc độ; `504` quá giờ; `503` chưa cấu hình `HIVE_API_KEY`, llm-service chưa có prompt của role, bộ vẽ tắt.

## Vật liệu (`Material`)

Bộ vật liệu của `<Shape material="…">` lưu ở `rendering-db` (CR-127, [ADR-0056](../../aidlc-docs/decisions/ADR-0056-material-profiles-and-drawer-guides-in-rendering-db.md)): 32 vật liệu hệ thống nạp mỗi lần khởi động (chỉ thêm hàng còn thiếu, không đè hàng đã sửa), cộng vật liệu của Creator. Hồ sơ mượn kênh có sẵn của kit (`kit.specular[…]`, `kit.texture[…]`), không đổi lược đồ kit.

```json
{ "name": "paper", "label": "Giấy", "group": "material",
  "ai_description": "Giấy, bìa mỏng, sách, thư, tờ rơi, nhãn dán.",
  "specular_channel": "none|glossy|metal|glass", "specular_scale": 0.0,
  "texture_channel": "none|fur|fabric|wood|stone|organic|leaf", "texture_scale": 0.4,
  "grain_frequency": 0.3, "thin": false, "emissive": false, "softness": 0.0,
  "position": 14, "is_system": true, "is_modified": false,
  "created_at": "RFC3339", "updated_at": "RFC3339" }
```

`system_profile` (jsonb, hồ sơ gốc để khôi phục) chỉ có ở bảng, không trả ra API.

Luật kiểm tra (vi phạm → `400 {"error":"<tiếng Việt>"}`):

| Trường | Luật |
|---|---|
| `name` | slug `^[a-z]{2,24}$`, khoá, bất biến, duy nhất. `POST` bắt buộc; `PUT` nếu có trong thân phải bằng tên trên đường dẫn, khác thì `400` |
| `label` | chuỗi không rỗng, tối đa 60 ký tự |
| `group` | `surface` \| `metal` \| `transparent` \| `living` \| `material` \| `nature` \| `light` |
| `ai_description` | chuỗi không rỗng, tối đa 400 ký tự; tiếng Việt, kể vật thật dùng vật liệu này; được chèn vào `{{materials}}` |
| `specular_channel` | `none` \| `glossy` \| `metal` \| `glass` |
| `specular_scale` | số 0..2 (kênh `none` thì bỏ qua, vẫn lưu) |
| `texture_channel` | `none` \| `fur` \| `fabric` \| `wood` \| `stone` \| `organic` \| `leaf` |
| `texture_scale` | số 0..2 |
| `grain_frequency` | số 0.005..2 |
| `thin`, `emissive` | bool |
| `softness` | số 0..1, **không bắt buộc** ở `POST`/`PUT`: thiếu thì là `0` (cả `PUT`, vì `PUT` thay cả hồ sơ). `0` = mép sắc, vẽ y như vật đặc; `> 0` = mép nhoè (độ nhoè theo `kit.glowBlur` và cỡ hình), hình trong hơn, viền sáng và bóng lõi yếu đi theo tỉ lệ. Vật liệu hệ thống: `smoke` = 0.8, còn lại 0. Luôn có trong Material trả về |
| `position` | số nguyên ≥ 0; `POST` bỏ trống thì lấy lớn nhất + 1 |

`is_system`, `is_modified`, `created_at`, `updated_at` do server tính, trường gửi lên bị bỏ. `is_modified` = hàng hệ thống có hồ sơ khác `system_profile` (kể cả `softness`); `reset` đặt lại cả `softness`. `system_profile` lưu trước khi có `softness` không có khoá này và được đọc là `0`, nên hàng Creator chưa sửa vẫn được coi là chưa sửa và lần khởi động sau nhận `softness` của bản đang phát hành; hàng đã sửa giữ nguyên.

| Route | Việc | Trả về / lỗi |
|---|---|---|
| `GET /v1/materials` | theo `position` rồi `name` | `{"materials":[Material…]}` |
| `POST /v1/admin/materials` | Material (không cần `position`) | `201` Material; `400`; `409` `{"error":"Tên vật liệu đã có"}` |
| `PUT /v1/admin/materials/{name}` | Material đầy đủ (thay cả hồ sơ) | `200` Material; `400`; `404` |
| `DELETE /v1/admin/materials/{name}` | chỉ vật liệu của Creator và không còn dùng | `204`; `403` vật liệu hệ thống; `404`; `409` `{"error","used_by":[{"id","name"}]}` |
| `POST /v1/admin/materials/{name}/reset` | đặt lại hồ sơ về `system_profile` (giữ `position`) | `200` Material; `403` không phải vật liệu hệ thống; `404` |

`used_by` liệt kê hình (`illustrations`) và tài sản (`project_assets`) có `code` đặt prop `material` bằng chữ `name`: `material="name"`, `material='name'`, `material={'name'}`/`{"name"}`, hay `name` ở một nhánh của toán tử ba ngôi (`material={on ? 'name' : 'glass'}`); giá trị động (biến, template string) không tính. Bộ đọc prop này là của luật giá trị `[V1]` bên dưới. `id`/`name` là id và tên hiển thị của hàng, tối đa 50 mục.

Lúc dựng: rendering đọc bảng này rồi đưa vào input prop `materials` (mảng `Material` ở trên, bỏ `ai_description`; `softness` luôn có, thiếu hoặc ngoài 0..1 thì lượt dựng báo lỗi) cạnh `kit`, **ở mọi lần dựng** (xem trước, ảnh khung, layout check, `render_scenes`), nên người gọi (llm-service, visual-service, RabbitMQ) không đổi hợp đồng. `<Shape>` gặp tên không có trong `materials` ném lỗi tiếng Việt kèm danh sách tên hợp lệ; không rơi về `matte`. Luật kiểm tĩnh `[V1]` (hình và code shot, chạy trước tsc) báo `422` `diagnostics` cùng nội dung, kèm số dòng và danh sách hợp lệ, ví dụ `[V1] <Shape> material "xyz" không có (có: matte, glossy, …)`. Prop được kiểm: `material` của Shape (bảng này), `skeleton` của Rig, `name` của Bone (theo bộ xương của `<Rig>` bao nó), `mood` của Rig/Eyes/Brows/Mouth/Person/Tooth, `pose`/`toPose`/`age`/`outfit`/`hairStyle`/`framing` của Person, `view` của Mechanism/Airplane, `motion` của Part, `cycle.name` của Rig, `pose` của ReachingHand, `shader` của ShaderLayer, `layer` của các nền `…Backdrop`. Chỉ giá trị chữ bị kiểm (`p="x"`, `p={'x'}`, hai nhánh chuỗi của `a ? 'x' : 'y'`); giá trị động để tsc và lúc dựng lo. Ở `POST /v1/check/remotion` lỗi này là `diagnostics` với `rule: "V1"`, và lượt kiểm dừng ở đó; không đọc được bảng vật liệu thì vật liệu không được kiểm và `warnings` nói rõ.

## Hướng dẫn bộ vẽ (`DrawerGuide`)

Câu chữ hướng dẫn linh kiện chèn vào chỗ `{{helpers}}` của prompt bộ vẽ. Lưu ở `rendering-db` (không ở thư viện prompt của llm-service).

```json
{ "kind": "figure|backdrop", "template_text": "…", "system_text": "…",
  "is_default": true, "variables": ["materials","skeletons","moods","mechanism_views","part_motions"] }
```

- `is_default` = `template_text == system_text`. `variables` là các biến cho phép của `kind`, kèm cả khi chưa dùng.
- Biến dạng `{{tên}}` (`[a-z_]+`); mỗi lần vẽ, lúc ghép prompt, thay bằng danh sách sinh từ nguồn duy nhất của nó. Chuỗi `{{` khác (như `{{x: 1}}` của JSX) giữ nguyên.
  - `materials`: từ bảng vật liệu, mỗi nhóm một dòng `<tên nhóm>: name (ai_description), …`; nhóm theo thứ tự cố định (bề mặt, kim loại, trong suốt, sinh vật, vật liệu, tự nhiên, phát sáng), trong nhóm theo `position`; nhóm rỗng không in.
  - `skeletons`: từ `skeletons.json`, mỗi bộ xương một dòng `<bộ xương>: <xương> (gốc), <xương> (gắn vào <cha>), …`, xương theo thứ tự trong file.
  - `moods`, `mechanism_views`, `part_motions`: từ `MOODS`, `MECHANISM_VIEWS`, `PART_MOTIONS` của `vocabulary.json`, nối bằng `, `.
  - Biến không sinh được (bảng vật liệu trống, file hỏng, danh sách thiếu) làm lượt vẽ dừng với lỗi tiếng Việt; không có danh sách dự phòng.
- `figure`: `{{materials}}`, `{{skeletons}}`, `{{moods}}`, `{{mechanism_views}}`, `{{part_motions}}`; bắt buộc có `{{materials}}`.
- `backdrop`: không có biến (nền vẽ SVG thô, không dùng `<Shape>`).
- Gốc: `system_text` lấy từ file seed `domain/illustration_helpers/*.txt` và được làm mới mỗi lần khởi động. `template_text` đặt bằng bản gốc khi hàng chưa có; khi bản gốc đổi, hàng có `template_text` bằng `system_text` cũ (Creator chưa sửa) nhận bản gốc mới, hàng Creator đã sửa giữ nguyên `template_text`.

| Route | Việc | Trả về / lỗi |
|---|---|---|
| `GET /v1/drawer-guides` | | `{"guides":[DrawerGuide…]}` (`figure`, `backdrop`) |
| `PUT /v1/admin/drawer-guides/{kind}` | `{"template_text":"…"}` không rỗng, tối đa 40000 ký tự | `200` DrawerGuide; `400` biến lạ (thông báo nêu biến và danh sách cho phép) hoặc `figure` thiếu `{{materials}}`; `404` `kind` lạ |
| `POST /v1/admin/drawer-guides/{kind}/reset` | `template_text` = `system_text` | `200` DrawerGuide; `404` |

Route đều ở rendering, api-gateway chuyển nguyên.

## Sao lưu

ZIP có `manifest.json` (`format="conceptflow-illustration-library"`, `format_version=1`, `exported_at`, `folders`, `illustrations`) và mỗi hình của Creator (không có hình có sẵn; có Hình mẫu, đánh dấu `exemplar`, `source_name`, `home_folder_id`) gồm `hinh/<thư mục>/<Tên>.tsx`, `.png`, `.gif`. Mỗi mục của `illustrations` mang `name, title, folder_id, tags, description, usage, status, version, created_at, updated_at, kind, detail_level, ref_id, code_file, png_file?, gif_file?`.

Khôi phục: tạo thư mục của Creator còn thiếu; từng hình đi qua bộ dựng với kit của `ref_id` trong file (file cũ không có thì dùng `?ref_id=`, không có cả hai thì hình đó `failed`); ảnh lưu là ảnh dựng lúc này. Trùng tên hình có sẵn/Hình mẫu → `skipped`; trùng tên hình của Creator → `skipped`, hoặc `replaced` (phiên bản + 1, cùng hàng) khi `on_conflict=replace`. Hình mẫu của file không ghi đè hình của Creator; thư mục Hình mẫu đầy thì hình mẫu gốc nhập thành hình thường ở thư mục cũ, bản sao bị bỏ. Báo cáo: `{exported_at, folders_created[], folder_errors[], items:[{name,folder_id,result:"created|replaced|skipped|failed",reason?,diagnostics?}], aborted?, not_processed}`. Bộ dựng/visual-service/database hỏng giữa chừng thì dừng: `aborted` có lý do, `not_processed` là số hình chưa thử, nhập lại cùng file sẽ làm tiếp.

## Dữ liệu

Bảng ở `rendering-db`, tạo bằng `CREATE TABLE IF NOT EXISTS` lúc khởi động (ADR-0013); thư mục hệ thống và 40 hình có sẵn được nạp lại mỗi lần khởi động (hình của Creator đã dùng tên của một hình có sẵn thì giữ tên đó).

- `illustration_folders(id, name, description, position, is_system)`.
- `materials(name PK, label, "group", ai_description, specular_channel, specular_scale, texture_channel, texture_scale, grain_frequency, thin, emissive, softness, position, is_system, system_profile jsonb NULL, created_at, updated_at)`; `system_profile` có ở hàng hệ thống.
- `drawer_guides(kind PK figure|backdrop, template_text, system_text, updated_at)`.
- `illustrations(id, name UNIQUE, title, folder_id → folders, tags text[], description, usage, code, builtin, status, version, kind, detail_level, ref_id, exemplar, source_id → illustrations ON DELETE SET NULL, home_folder_id → folders ON DELETE SET NULL, warnings jsonb, preview_version, preview_png_path, preview_gif_path, created_at, updated_at)`. `has_preview` = có đường dẫn PNG và `preview_version = version`.
- `project_assets` (cũng ở `rendering-db`, cột `code`): được dò khi xoá vật liệu (xem `used_by`).
- Ảnh: `/shared/illustrations/{id}/v{version}.png|.gif` ([`shared-artifacts.md`](shared-artifacts.md)).

## Cấu hình (env của rendering)

`VISUAL_SERVICE_URL`, `LLM_SERVICE_URL`, `LLM_SERVICE_TIMEOUT_SECONDS` (0 = không giới hạn), `ILLUSTRATION_MAX_OUTPUT_TOKENS` (mặc định như `HIVE_MAX_OUTPUT_TOKENS`), `ILLUSTRATIONS_DIR` (mặc định `/shared/illustrations`).

## Khác với thư viện cũ ở authoring-service

- `kit_key` → `ref_id`; thân/phản hồi không còn `kit_key`. `GET /v1/illustration-style` không còn `rules` (luật nằm ở phong cách tham chiếu và prompt), có thêm `style`.
- Bỏ hình theo dự án (`project_illustrations`), bộ lập hình (planner) và ngôn ngữ hình ảnh; vì vậy xoá hình không còn kiểm dự án đang dùng (không còn `409 illustration_in_use`/`503 usage unknown`).
- Ảnh nằm ở file, không ở database. Sao lưu ghi thêm `kind`, `detail_level`, `ref_id` cho mỗi hình.
