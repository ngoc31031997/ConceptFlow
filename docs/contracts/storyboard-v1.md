# storyboard v1 (rendering)

Hợp đồng nội bộ của bước 11 (Storyboard) ở rendering. Mô tả phần **Tài sản**, **Khung** và **Bản chốt**; các phần còn lại được bổ sung khi các route đó có. Mã: `services/rendering/` (`domain/storyboard.py`, `application/storyboard.py`, `adapters/http/storyboard.py`, `adapters/persistence/storyboard_repository.py`, `adapters/storage/storyboard_files.py`, `domain/project_asset.py`, `application/project_assets.py`, `adapters/http/project_assets.py`, `adapters/persistence/project_asset_repository.py`, `adapters/storage/project_asset_files.py`). Thiết kế: [cr-117-storyboard-design.md](../../aidlc-docs/construction/plans/cr-117-storyboard-design.md) §2.1, §3; [ADR-0051](../../aidlc-docs/decisions/ADR-0051-storyboard-split-visual-service-and-rendering.md). Bộ vẽ AI và thư viện hình: [`illustration-library-v1.md`](illustration-library-v1.md).

Chỉ visual-service gọi (mạng `backend`), không qua api-gateway. Thân JSON; lỗi `{"error":"<thông báo>"}`; thân hỏng → `400 {"error":"invalid JSON body"}`.

## Tài sản (`ProjectAsset`)

```json
{ "project_id": "…", "asset_id": "AST-SPACE-001", "concept_id": "C1", "name": "Space",
  "kind": "character|prop|graphic|backdrop", "group": "character|prop|…", "type": "human|…",
  "parent_asset_id": "", "visual_rule_refs": ["color_system.palette"], "states": [{"state_id": "idle", "description": "…"}],
  "tier": "hero|support|background",
  "closest_view": "extreme_close|close|medium|wide|extreme_wide",
  "interactions": [{"verb": "grip", "target": "AST-CUP-001", "part": "thumb"}],
  "views": ["front", "three_quarter"], "articulation": [{"part": "thumb", "pivot": "gốc ngón cái"}],
  "detail_level": "rich|medium|silhouette", "portrayal": "…",
  "must_not_imply": [], "palette_tokens": [], "expressions": [], "base_illustration_id": "",
  "units": ["VP-001"], "has_detail": false, "code": "…", "version": 0, "preview_path": "", "status": "planned|drawn|approved",
  "to_library": true, "library_folder_id": "", "library_illustration_id": "",
  "warnings": [{"message","line"}], "created_at": "RFC3339", "updated_at": "RFC3339" }
```

- `asset_id` do máy cấp: `AST-<TÊN>-<nnn>` với `<TÊN>` là `name` viết hoa, `nnn` từ bộ đếm theo `(project_id, TÊN)`; xoá tài sản không làm số được cấp lại (cùng tên lần sau là `-002`, …).
- `name` là component được export: PascalCase, 2–41 ký tự chữ/số. `concept_id` bắt buộc. `portrayal` có thể trống khi tài sản mới chỉ có phần khung (xem "Chi tiết"). `base_illustration_id` (tuỳ chọn) là `illustrations.id` của thư viện, phải cùng loại bộ vẽ với `kind` (`backdrop` ↔ `backdrop`; `character`, `prop`, `graphic` ↔ `figure`); nếu hình đó có code thì làm Hình mẫu cho AI chỉnh.
- **Loại, hạng, cỡ cảnh, thao tác, góc** (quyết định: [ADR-0057](../../aidlc-docs/decisions/ADR-0057-asset-breakdown-shot-size-interaction-views.md)):
  - `kind` ∈ `character`, `prop`, `graphic`, `backdrop`. Bộ vẽ chọn theo `kind`: `backdrop` → bộ vẽ `backdrop`, ba loại còn lại → bộ vẽ `figure`; thư viện hình chỉ giữ `figure` và `backdrop`.
  - `group` và `type`: nhóm và loại chi tiết, mã lấy từ danh mục [`asset-types-v1.md`](asset-types-v1.md). Trống ở tài sản cũ (chưa có loại). Khi `type` có giá trị thì `kind` và `group` do máy lấy từ loại (`kind` gửi lên bị ghi đè); `group` gửi lên mà không khớp loại → `400`; `type` ngoài danh mục → `400`; `group` khác rỗng mà `type` rỗng → `400`. Loại cần bộ phận cử động (`needs_articulation`) khi vẽ phải có `articulation` (xem `asset_no_articulation` dưới).
  - `parent_asset_id`: mã tài sản cha mà tài sản này gắn vào (ví dụ một bộ phận gắn vào thân). Trống = không có. Phải đúng dạng mã tài sản, không trỏ tới chính nó; rendering không kiểm cha có thật trong dự án hay có vòng lặp, việc đó là của visual-service (`m-asset-spec`).
  - `visual_rule_refs`: mảng các mục của quy tắc thể hiện (tài liệu Ngôn ngữ hình ảnh) mà tài sản theo; cắt khoảng trắng, bỏ mục trống và trùng, giữ thứ tự. Rendering không kiểm mục có trong quy tắc hay không, việc đó là của visual-service (`m-asset-spec`).
  - `states`: mảng `{state_id, description}`, các trạng thái cần vẽ. `state_id` là snake_case ascii (`^[a-z][a-z0-9]*(_[a-z0-9]+)*$`), không lặp trong một tài sản; `description` không trống. Sai → `400`. Trống = tài sản vẽ một dạng duy nhất như trước. Trạng thái đầu của mảng là trạng thái mặc định khi một placement không nêu `state`.
  - `tier` ∈ `hero`, `support`, `background`, chỉ quyết định cỡ hình trong khung (bảng `CAMERA_SCALE` của `host.tsx`). Nhãn theo loại chỉ để hiển thị: nhân vật A/B/C, đạo cụ hero/phụ/trang trí, graphic chính/phụ/phụ trợ, nền chính/phụ/xa.
  - `closest_view` ∈ `extreme_close` (một bộ phận của tài sản lấp khung), `close` (cả tài sản lấp gần hết khung), `medium` (khoảng nửa khung), `wide` (nhỏ trong cảnh), `extreme_wide` (rất nhỏ hoặc ở xa).
  - `detail_level` ∈ `rich`, `medium`, `silhouette` do **máy tính** và trả về, người gọi không gửi (gửi thì bị bỏ qua): mức cao hơn giữa mức theo hạng (`hero` → `rich`, `support` → `medium`, `background` → `silhouette`) và mức theo cỡ cảnh (`extreme_close`, `close` → `rich`; `medium`, `wide` → `medium`; `extreme_wide` → `silhouette`). Mức này dùng cho hướng dẫn bộ vẽ, luật kiểm hình, dòng hạng trong mô tả vẽ và `detail_level` của hình vào thư viện; `extreme_close` thêm yêu cầu chi tiết bề mặt cho bộ phận được cận.
  - `interactions` là mảng `{verb, target, part}`: `verb` ∈ `grip`, `pinch`, `press`, `turn`, `insert`, `lift`, `pull`, `push`, `open`, `close`, `point`, `carry`; `target` là `asset_id` của một tài sản cùng dự án hoặc `""` (tên tài sản chỉ được dùng trong reply pha 1 của visual-service, và được đổi thành `asset_id` trước khi gửi rendering); `part` là tên bộ phận thực hiện thao tác (chuỗi không trống).
  - `articulation` là mảng `{part, pivot}` (chuỗi không trống), mỗi mục là một bộ phận cử động; bộ vẽ dựng một `<Part>` cho từng mục.
  - `views` ⊆ `front`, `three_quarter`, `side`, `back`, `top`; không rỗng, không trùng. Component của tài sản nhận prop `angle` nhận một giá trị trong `views` (không dùng tên `view`, trùng `view` `outside|cutaway|exploded` của `<Mechanism>`).
  - Cột mới của `project_assets` (bootstrap `ALTER TABLE … ADD COLUMN IF NOT EXISTS`): `closest_view`, `interactions` JSONB, `views` `TEXT[]`, `articulation` JSONB.
  - Cột mới làm giàu tài sản (cùng cách bootstrap): `"group"` `TEXT NOT NULL DEFAULT ''`, `type` `TEXT NOT NULL DEFAULT ''`, `parent_asset_id` `TEXT NOT NULL DEFAULT ''`, `visual_rule_refs` `TEXT[] NOT NULL DEFAULT '{}'`, `states` JSONB `NOT NULL DEFAULT '[]'`. Tài sản cũ đọc ra với các trường này rỗng, không chuyển đổi.
- **Chi tiết.** Tài sản có hai phần: phần **khung** (`concept_id`, `name`, `kind`, `tier`, `closest_view`, `interactions`, `views`, `base_illustration_id`, `units`) do lượt AI thứ nhất lập, và phần **chi tiết** (`portrayal`, `must_not_imply`, `palette_tokens`, `expressions`, `articulation`) do lượt AI thứ hai viết riêng từng tài sản; `expressions` phải liệt kê đủ tư thế mà mỗi thao tác của `interactions` cần. `has_detail` do máy tính: `true` khi `portrayal` (cắt khoảng trắng) không trống; không có cột riêng. `units` là danh sách mã unit kế hoạch hình (`VP-…`) mà tài sản xuất hiện, `TEXT[] NOT NULL DEFAULT '{}'` ở cột `project_assets.units` (bootstrap `ALTER TABLE … ADD COLUMN IF NOT EXISTS`); rendering cắt khoảng trắng, bỏ mục trống và mục trùng, giữ thứ tự, và không kiểm mã unit có trong kế hoạch (việc của visual-service).
- Trạng thái: `planned` → `drawn` (sau `draw-apply`, `version` tăng 1, có `code`, `preview_path`) → `approved`. Sửa `name`, `kind`, `tier`, `closest_view`, `interactions`, `views`, `portrayal`, `must_not_imply`, `palette_tokens`, `expressions`, `articulation`, `base_illustration_id` hay `units` của tài sản `drawn`/`approved` đưa nó về `planned` (code, version, ảnh giữ nguyên tới lần vẽ lại). Sửa `concept_id`, `to_library`, `library_folder_id` không đổi trạng thái.
- Ảnh xem trước: `/shared/{project_id}/storyboard/assets/{asset_id}/v{n}.png`, ghi file tạm rồi đổi tên; chỉ giữ ảnh phiên bản hiện tại. Ảnh là **bảng turnaround**: mỗi góc trong `views` một ô có nhãn tên góc, xếp theo thứ tự `views`; tài sản chỉ có một góc thì là ảnh đơn như cũ.

## Route (`/internal/v1/projects/{project_id}/assets`)

| Route | Việc | Thành công |
|---|---|---|
| `GET …/assets` | liệt kê, cũ trước | `200 {"assets":[…]}` |
| `POST …/assets` | lập tài sản (`planned`); thân: `concept_id, name, kind, group, type, parent_asset_id, visual_rule_refs, states, tier, closest_view, interactions, views, portrayal, must_not_imply, palette_tokens, expressions, articulation, base_illustration_id, units, to_library, library_folder_id`; `closest_view` thiếu → mặc định theo hạng (`hero` → `close`, `support` → `medium`, `background` → `wide`), `views` thiếu → `["front"]`, `interactions` và `articulation` thiếu → `[]`; `400` khi `kind` hay `closest_view` ngoài từ vựng, `verb` lạ, `target` không phải `asset_id` của tài sản cùng dự án (và khác `""`), `part` trống, `view` lạ, `views` rỗng hay trùng, `pivot` trống; `type`/`group`/`parent_asset_id`/`states` sai theo luật ở mục Tài sản | `201` tài sản |
| `GET …/assets/code-check` | kiểm code đang lưu của mọi tài sản theo luật style (bộ phận, góc nhìn, trạng thái, loại); không vẽ lại, không gọi model, không ghi gì | `200 {"assets":[{asset_id,status,parts:{found,required},states:{found,required},errors}]}`; `status` là `not_drawn` (chưa có code), `ok` hoặc `has_errors`; nền không có bộ phận và trạng thái nên `required` là 0 |
| `GET …/assets/{aid}` | đọc một tài sản | `200` |
| `GET …/assets/{aid}/preview` | PNG xem trước hiện tại (`image/png`, `Cache-Control: private, no-cache`); `404` khi chưa vẽ; đường dẫn ảnh phải nằm trong `/shared`, ngoài đó bị từ chối | `200` |
| `PUT …/assets/{aid}` | sửa (cùng thân với tạo, thay toàn bộ các trường đó) | `200` |
| `DELETE …/assets/{aid}` | xoá hàng và ảnh; hình đã vào thư viện được giữ | `204` |
| `POST …/assets/{aid}/draw-prompt` | dựng prompt vẽ, **không gọi model, không ghi gì**; thân xem mục "Vẽ tài sản"; `409 {"error","code":"asset_no_detail"}` khi vẽ lần đầu mà chưa có chi tiết (`portrayal` trống); `409 {"error","code":"asset_no_articulation"}` khi loại của tài sản cần bộ phận cử động mà `articulation` trống | `200 {"system","user"}` |
| `POST …/assets/{aid}/draw-check` | đọc câu trả lời của AI, kiểm và dựng thử ra PNG, **không ghi gì**; thân `{kit, ref_id, reply}` | `200 {"code","png_base64","warnings"}`; lỗi code `422` có lỗi có cấu trúc |
| `POST …/assets/{aid}/draw-apply` | kiểm và dựng lại `code`, lưu ảnh xem trước, tăng `version`, tài sản về `drawn`; thân `{kit, ref_id, code}` | `200` tài sản `drawn` |
| `POST …/assets/{aid}/approve` | duyệt tài sản đã vẽ; thân `{project_name?, ref_id?}` | `200` tài sản `approved` |
| `POST …/assets/approve-drawn` | duyệt mọi tài sản `drawn`; thân `{project_name?}` | `200` toàn màn |
| `POST …/assets/{aid}/unapprove` | về `drawn`; không xoá hình thư viện | `200` |

- **Vẽ tài sản** gồm ba bước rời nhau; rendering **không gọi model** cho tài sản (visual-service giữ việc gọi AI qua lượt chạy, xem [`ai-runs-v1.md`](ai-runs-v1.md)). Mọi thân đều có `kit` (bộ thông số vẽ của dự án, kiểm bằng `domain.kit.validate_kit`; thiếu/sai → `400`) và `ref_id` (phong cách tham chiếu bước 8, thiếu → `400`; rendering đọc luật vẽ của nó ở visual-service). Tài sản lạ → `404`.
  - **`draw-prompt`**: thân `{kit, ref_id, note?, redraw?, fix_error?}`. Prompt hệ thống là prompt vẽ đã duyệt của thư viện (luật style, Hình mẫu, tối đa 2 hình đã duyệt cùng loại và cùng thư mục, code hình gốc `base_illustration_id` nếu có), không đổi. Mô tả vẽ ghép từ `portrayal` + `must_not_imply` + `palette_tokens` + `expressions` + `interactions` + `articulation` + `views` + mức chi tiết (`detail_level`); tên component bắt buộc là `name` của tài sản. Ba biến thể theo thân:
    - vẽ lần đầu (mặc định): "Vẽ hình: {mô tả}" kèm tên component bắt buộc; cần `has_detail`, không thì `409` mã `asset_no_detail`;
    - vẽ lại (`redraw: true`): kèm code hiện có của tài sản và `note` (không có `note` thì yêu cầu một phiên bản khác); tài sản chưa có hình → `409`;
    - gửi lại kèm lỗi (`fix_error: {code, error}`): `code` là code hỏng vừa nhận, `error` là lỗi có cấu trúc (dạng bên dưới); prompt chứa code hỏng và lỗi kèm số dòng. Dùng được cho cả lần vẽ đầu và vẽ lại (khi có `redraw: true`, code hiện có của tài sản vẫn là ngữ cảnh).

    Trả `{"system":"…","user":"…"}`. Không ghi gì.
  - **`draw-check`**: thân `{kit, ref_id, reply}`; `reply` là nguyên văn câu trả lời của AI. Rendering rút khối code (```` ```tsx ````), kiểm tên component phải đúng `name` của tài sản, kiểm kit, kiểm luật theo `detail_level` (mỗi mục `articulation` có một `<Part>` cùng tên, mỗi góc trong `views` có nhánh `angle` riêng), rồi dựng thử ra PNG. **Không ghi gì** (không file, không đổi tài sản). Thành công `200 {"code":"…","png_base64":"…","warnings":[{"message","line"}]}`; `code` là code đã rút, dùng cho `draw-apply`. Không tự thử lại, không tự sửa.
  - **`draw-apply`**: thân `{kit, ref_id, code}`. Rendering kiểm và dựng lại `code` (không tin kết quả `draw-check` trước), ghi file xem trước `v{version+1}.png` (file tạm rồi đổi tên), tăng `version`, đặt `status = drawn`, lưu `code`, `preview_path`, `warnings`. Trả `200` tài sản. Code không qua kiểm lại → `422` cùng lỗi có cấu trúc, không ghi gì.
- **Lỗi có cấu trúc** của `draw-check` và `draw-apply`: `422 {"error":"<message>","detail":{"kind","message","line","snippet"}}`. `message` tiếng Việt cho Creator (trùng `error`); `line` là số dòng trong code của AI, `null` khi không gắn được dòng; `snippet` là vài dòng quanh `line` (có số dòng, dòng lỗi đánh dấu `>`), `null` khi `line` là `null` hay không có code. Ví dụ `detail` theo `kind`:

| `kind` | Khi nào | Ví dụ `detail` |
|---|---|---|
| `no_code` | reply không có khối code dùng được | `{"kind":"no_code","message":"Câu trả lời không có khối code tsx.","line":null,"snippet":null}` |
| `wrong_name` | component không mang đúng `name` của tài sản | `{"kind":"wrong_name","message":"AI đặt tên component là Planet — phải giữ tên Space.","line":null,"snippet":null}` |
| `syntax` | code không phân tích được | `{"kind":"syntax","message":"Thiếu dấu đóng thẻ <g>.","line":12,"snippet":"11:   <circle r={4} />\n12: > <g>\n13:   </svg>"}` |
| `render` | bộ dựng từ chối hay lỗi khi chạy dựng | `{"kind":"render","message":"Không dùng được fetch trong hình.","line":7,"snippet":"6:   const d = 1;\n7: > fetch(url);\n8:   return <svg/>;"}` |
| `kit` | code vi phạm kit của dự án (ngoài bộ thông số) | `{"kind":"kit","message":"Màu #ff0000 không thuộc bảng màu của kit.","line":9,"snippet":"8:   <rect\n9: >   fill=\"#ff0000\"\n10:  />"}` |

- **Mã lỗi** của ba route: `400` kit/`ref_id` thiếu hay sai, thân hỏng; `404` tài sản lạ; `409` chưa có chi tiết (`asset_no_detail`, chỉ `draw-prompt` vẽ lần đầu), thiếu bộ phận cử động (`asset_no_articulation`: loại có `needs_articulation` mà `articulation` trống; kiểm ở `draw-prompt` và `draw-apply`, không ở `draw-check`) hay chưa có hình để vẽ lại; `422` lỗi code có cấu trúc (chỉ `draw-check`, `draw-apply`); `500` lỗi không lường trước. Không có `503` vì rendering không gọi model cho tài sản.
- **Không có vòng tự sửa 3 lượt** ở luồng tài sản: một lần `draw-check` hỏng là trả lỗi ngay, Creator quyết định bước kế (gửi lại kèm lỗi, vẽ lại kèm ghi chú, bỏ). Vòng tự sửa tối đa 3 lượt chỉ còn ở Thư viện hình ([`illustration-library-v1.md`](illustration-library-v1.md)).
- **Duyệt**: chưa vẽ → `409`. Nếu `to_library`, rendering tạo hình đã duyệt trong thư mục `library_folder_id` (mặc định thư mục hệ thống "Từ dự án", id `tu-du-an`, tạo khi chưa có; không được là thư mục Hình mẫu) và lưu `library_illustration_id`. Hàm export của hình thư viện là `{name}{8 ký tự chữ-số đầu của project_id}` (tên component phải hợp lệ và duy nhất cả thư viện), tiêu đề `{name}-{8 ký tự đầu}`, mô tả ghi `project_name`. Duyệt lại sau khi vẽ lại cập nhật chính hình đó (phiên bản tăng) nếu nó còn trong thư viện.
- **Xoá**: rendering không biết shot nào dùng tài sản, nên việc từ chối xoá tài sản đang được shot dùng thuộc về visual-service, trước khi gọi `DELETE`.
- Mã lỗi: `404` không có tài sản, thư mục hay hình gốc; `409` sai trạng thái hoặc tên hình thư viện bị trùng; `403` hình thư viện chỉ đọc; `422` code không qua bộ dựng hoặc thư mục Hình mẫu; `503` bộ vẽ/bộ dựng/visual-service không chạy được; lỗi model theo bảng của thư viện hình.

## Khung (`storyboard_shots`)

Bản ghi khung đã vẽ gần nhất của mỗi shot, khoá `(project_id, shot_id)`: `unit_id`, `beat_id`, `frame_path` (tương đối so với `/shared/{project_id}`, `null` khi lần vẽ gần nhất lỗi), `frame_hash` (SHA-256 của PNG, chỉ để tham khảo), `spec_hash` (do người gọi tính), `drawn_at`, `error`. Không giữ nội dung sửa của Creator.

### `POST /internal/v1/projects/{project_id}/storyboard/frames`

Thân (spec của thiết kế §5 kèm mã shot; **không có `scale`**: kích thước từng hình do rendering quyết):

```json
{ "shot_id": "SH-001", "unit_id": "VP-001", "beat_id": "B1", "spec_hash": "<do visual-service tính>",
  "kit": {…}, "size": {"w": 1280, "h": 720},
  "background": {"asset_id": "AST-SPACE-001", "color": "#0F1B3D"},
  "placements": [{"asset_id": "AST-HERO-001", "role": "subject", "position": "lower_left", "angle": "three_quarter", "state": "waving"}],
  "camera_view": "wide", "on_screen_text": [{"text": "Góc nhìn A", "min_px": 28, "target": "AST-001", "style": "sign"}], "text_color": "#FFFFFF" }
```

- `spec_hash` do **người gọi** tính (composition, chữ, tài sản + version, kit, màu nền): chuỗi chữ-số 8–128 ký tự. Rendering không tự băm; dùng nó làm khoá cache, lưu vào `storyboard_shots.spec_hash` và trả lại.
- `background.asset_id` tuỳ chọn (tài sản `backdrop`, không thì `400`); `background.color` bắt buộc (`#RGB`/`#RRGGBB`) và là màu nền khi không có backdrop. `size`, nếu gửi, phải là 1280x720. Cần ≥ 1 placement, mỗi `position` dùng một lần; `role` ∈ `subject`, `main`; `angle` (tuỳ chọn) là góc nhìn của hình, phải nằm trong `views` của tài sản, thiếu thì dùng góc đầu tiên của `views`, góc ngoài `views` → `400`; bộ dựng truyền góc cho component qua prop `angle`; `state` (tuỳ chọn) là `state_id` của một trạng thái của tài sản, snake_case ascii (sai dạng → `400`), thiếu thì lấy trạng thái đầu của tài sản, tài sản không có `states` thì bỏ qua; bộ dựng truyền nó cho component qua prop `state`. Rendering kiểm dạng; việc `state` có trong `states` của tài sản là của visual-service (`m-shot-state`); nhãn chữ (`on_screen_text`) tối đa 6 nhãn; mỗi nhãn có `text`, `min_px` nguyên 1–200, `target` là mã tài sản của một placement của khung, `style` ∈ `sign`, `print`, `callout` (xem [ADR-0055](../../aidlc-docs/decisions/ADR-0055-on-screen-text-as-object-labels.md)). Nhãn có `target` hay `style` sai → `400`.
- **Từ vựng đóng** (kiểm ở cả hai phía, host `host.tsx` dùng cùng bảng): `position` ∈ `upper_left, upper_center, upper_right, center_left, center, center_right, lower_left, lower_center, lower_right, split_left, split_right, full`; `camera_view` ∈ `wide, medium, close, comparison`; `angle` ∈ `front, three_quarter, side, back, top`. Giá trị lạ → `400`.
- `kit` được kiểm bằng `domain.kit.validate_kit` (sai/thiếu → `400`).
- Mỗi tài sản (nền và các hình) phải có và `approved`; code, tên component và **hạng** (`hero`/`support`; `background` tính như `support`) đọc từ `project_assets`, người gọi không gửi. Thiếu hoặc chưa duyệt → `409 {"error", "assets": [{"asset_id","reason"}]}`, không vẽ, không ghi gì.
- **Bố cục**: ô lưới 3x3 của vùng vẽ 1280x720; `split_left`/`split_right` ở 1/4, 3/4 chiều ngang giữa; `full` căn giữa. Bộ dựng đo hộp thật của từng hình rồi cho vừa theo tier và `camera_view`, giữ hình trong khung (lề 24px): không bị cắt. Mỗi nhãn chữ được vẽ tại vị trí của tài sản `target` (trên cạnh trên với `sign`, trên thân với `print`, cạnh vật có đường dẫn với `callout`). Hai hình cùng một cột có thể chồng nhau nếu cùng lớn; chọn vị trí là việc của người gọi.
- **Cache**: cùng `spec_hash` với bản ghi hiện có, `frame_path` còn và file còn → trả bản ghi cũ, `cache_hit: true`, không vẽ lại.
- Vẽ chạy qua cùng hàng đợi một yêu cầu một lúc với xem trước hình; ghi `/shared/{project_id}/storyboard/SH-xxx.png` (file tạm rồi đổi tên). Bộ dựng (Node/Chromium) không chạy được hoặc dựng hỏng → `503 {"error"}`, bản ghi shot ghi `error`, `frame_path = null`; không bao giờ có ảnh giả.
- Thành công `200`: `{project_id, shot_id, unit_id, beat_id, frame_path: "storyboard/SH-001.png", frame_hash, spec_hash, drawn_at, error: "", cache_hit}`.

### `GET /internal/v1/projects/{project_id}/storyboard/frames/{shot_id}`

`200` thân PNG (`image/png`) của khung đã vẽ gần nhất; chưa vẽ, lần vẽ gần nhất lỗi hoặc file mất → `404`.

## Bản chốt (`storyboard_versions`)

Chỉ thêm, không sửa, không xoá (trừ khi xoá cả dự án); khoá `(project_id, version)`: `document` JSONB, `sequence_version` (số bản chốt bước 10 mà bản này dựa vào), `note`, `locked_at`.

| Route | Việc | Thành công |
|---|---|---|
| `POST …/storyboard/versions` | thân `{document, sequence_version, note}` | `201 {project_id, version, sequence_version, note, locked_at, document}` |
| `GET …/storyboard/versions/latest` | bản chốt mới nhất | `200` cùng dạng; `404` khi chưa có |
| `GET …/storyboard/versions/{n}` | một bản chốt | `200`; `404` khi không có |

- `document` là tài liệu `storyboard.json` (thiết kế §7); bắt buộc có `shots` là danh sách ≥ 1 phần tử, mỗi phần tử có `shot_id` dạng `SH-nnn` không lặp (sai → `400`). Rendering không viết lại phần nào khác ngoài `frame_path`.
- Số phiên bản do rendering cấp: lớn nhất đang có cộng một (1 khi chưa có). Số đã bị chiếm (thư mục ảnh hay hàng đã có) → `409`, không ghi đè lên bản chốt cũ.
- Trước khi ghi, mọi shot của `document` phải có file khung đang làm `/shared/{project_id}/storyboard/SH-xxx.png`; thiếu → `409 {"error", "missing_frames": ["SH-002", …]}`, không ghi gì.
- Ghi: sao từng khung sang `/shared/{project_id}/storyboard/v{n}/SH-xxx.png`, đổi `frame_path` của từng shot trong tài liệu thành `storyboard/v{n}/SH-xxx.png`, lưu hàng, rồi ghi `/shared/{project_id}/storyboard/storyboard.json` (tài liệu của bản chốt mới nhất). Ghi hỏng giữa chừng thì dọn thư mục `v{n}` đã sao.
- `frame_path` là đường dẫn tương đối so với `/shared/{project_id}`; không nhúng base64.

## Xoá dự án

`DELETE /internal/v1/projects/{project_id}/storyboard` → `204`. Xoá trong một giao dịch mọi hàng `project_assets`, `project_asset_counters`, `storyboard_shots`, `storyboard_versions` của dự án, rồi xoá thư mục `/shared/{project_id}/storyboard` (khung, bản chốt, ảnh tài sản). Hình đã đưa vào thư viện được giữ. Chạy lại khi không còn gì vẫn `204`.

Mã lỗi chung của khung và bản chốt: `400` thân/giá trị sai; `404` chưa có khung/bản chốt; `409` tài sản chưa dùng được, thiếu khung, số phiên bản đã có; `503` bộ dựng không chạy được.

---

# visual-service: bước 11 Storyboard

Phần trên là hợp đồng của rendering. Phần này là của visual-service (`services/visual-service/`: `domain/storyboard*.go`, `application/storyboard_*.go`, `adapters/http/storyboard.go`, `adapters/rendering/storyboard.go`, `adapters/postgres/storyboard_repository.go`). visual-service đọc bản chốt bước 7–10, giữ shot và duyệt, nhờ rendering giữ tài sản, vẽ khung và giữ bản chốt. Thiết kế §3, §6, §13.

## Điều kiện và lỗi

Mọi route đọc và ghi cần: kịch bản, ngôn ngữ hình ảnh, kế hoạch hình và chuỗi hình đã chốt, không thì `409` với `code` `script_not_locked`, `concept_not_locked`, `plan_not_locked`, `sequence_not_locked`. Lỗi có dạng `{"error":"…","code":"…"}`:

| Mã | `code` | Khi |
|---|---|---|
| 409 | `sequence_outdated` | `lock`: chuỗi hình viết từ bản cũ của kịch bản, ngôn ngữ hình ảnh hay kế hoạch hình |
| 409 | `asset_no_detail` | vẽ tài sản chưa có chi tiết (`portrayal` trống) |
| 409 | `no_kit` | vẽ tài sản: dự án chưa chọn phong cách bước 8 hoặc phong cách chưa có kit |
| 409 | `assets_missing` | viết shot khi video chưa có tài sản nào hoặc còn tài sản chưa duyệt (thông báo kể từng mã và trạng thái) |
| 409 | `asset_in_use` | xoá tài sản mà shot đang dùng (thông báo kể các shot); rendering không được gọi |
| 409 | `last_shot` | xoá shot cuối của một unit |
| 409 | (không) | `lock` chưa đủ điều kiện (thông báo kể mọi lý do), không có thay đổi so với bản đã chốt, duyệt shot còn lỗi máy kiểm, AI đang viết |
| 404 | | không có tài sản, shot, unit, vấn đề, bản chốt |
| 400 | | thân hỏng; trường sửa lạ; `X-External-AI` lạ |
| 502 | | AI trả lời không dùng được (không ghi gì), llm-service hay rendering không trả lời |

Rendering từ chối thì visual-service giữ nguyên mã và lý do (`400`, `404`, `409`, `422`, `503`; `5xx` khác thành `502`), kèm các khoá rendering thêm: `409` với `assets` mang `code` `assets_not_ready`, với `missing_frames` mang `code` `missing_frames`. Lỗi **dựng khung không bao giờ làm hỏng lời gọi ghi shot**: nó nằm ở `frame.error` của shot (xem dưới), không có ảnh giả.

## Route công khai (api-gateway → visual-service), tiền tố `/v1/projects/{id}/storyboard`

Mọi route (trừ `GET /versions/{n}`, `GET /frames/{shot}` và `GET /assets/{aid}/preview`) trả toàn màn như `GET /`.

| | Đường dẫn | Thân | Việc |
|---|---|---|---|
| GET | `/` | | toàn màn |
| PUT | `/model` | `{model}` | model của bước (`""` = mặc định của bước `visual_storyboard`); lạ → `400` |
| POST | `/assets/generate` | `{note}` + `X-External-AI` | **Pha 1**: AI lập **khung** danh sách tài sản, một lượt, vai `storyboard_assets` (đầu vào gọn: kế hoạch hình, mục khái niệm, motif, thư viện hình đã duyệt chỉ id/tên/loại/tag, tài sản hiện có; không có bảng màu). Reply `{"assets":[{same_as, concept_id, name, type, parent, tier, closest_view, interactions, views, base_illustration_id, units}]}` đọc chặt: `type` ngoài danh mục ([`asset-types-v1.md`](asset-types-v1.md)), `tier`, `closest_view`, `verb`, `view` ngoài từ vựng đóng, `parent` là tên một tài sản trong reply hay tài sản đã có (máy đổi thành `parent_asset_id`; tên không khớp thì reply bị từ chối), `views` rỗng hay trùng, `target` của `interactions` không phải tên (`name`) của một tài sản khác trong cùng danh sách reply, `asset_id` của một tài sản được giữ qua `same_as`, hay `""` (tên trùng nhiều tài sản cũng bị từ chối), `part` trống, khoá lạ (kể cả `kind`, `group`, `portrayal`, `palette_tokens`, `visual_rule_refs`, `states`…; `kind` và `group` do máy suy từ `type`), `units` ngoài kế hoạch hay lặp, `concept_id` ngoài quy tắc thể hiện → `502`, rendering không bị gọi. Sau khi cấp mã, `target` ghi bằng tên được đổi thành `asset_id` của tài sản đó; rendering chỉ nhận `asset_id` hay `""`. Giữ tài sản qua `same_as` và các trường Creator đã sửa (kể cả `units`); tài sản mới chưa có chi tiết; tài sản AI bỏ đi bị xoá (không bỏ được tài sản shot đang dùng); tài sản không đổi thì không gửi rendering; chi tiết của tài sản được giữ không bị đụng tới |
| POST | `/assets/{aid}/detail` | `{note}` + `X-External-AI` | **Pha 2**: một lượt AI viết chi tiết của một tài sản, vai `storyboard_asset_detail` (đầu vào gọn: chỉ mục khái niệm của tài sản, bảng màu, các unit trong `units` của tài sản kèm lời thoại, tóm tắt các tài sản khác, chi tiết hiện có, trường Creator, ghi chú). Reply `{"detail":{portrayal, must_not_imply, palette_tokens, visual_rule_refs, states, articulation}}` đọc chặt: khoá lạ ở mọi cấp, thiếu `detail`, `portrayal` trống, `palette_tokens` ngoài bảng màu, mục `articulation` có `part` hay `pivot` trống, mục `states` có `state_id` sai dạng hay lặp hoặc `description` trống → `502`, không ghi gì. `expressions` không còn trong reply: tài sản cũ còn `expressions` giữ nguyên, và khi chưa có `states` thì câu tả biểu cảm đó vẫn đưa vào prompt như trạng thái. Trường chi tiết Creator đã sửa được giữ; không đổi `concept_id`, `name`, `kind`, `tier`, `closest_view`, `interactions`, `views`, `base_illustration_id`, `units`. Khi phong cách đã chốt ở Ngôn ngữ hình ảnh xung đột với thao tác (ví dụ "không ngón chi tiết" mà tài sản `grip`), AI giữ phong cách và ghi bộ phận tối thiểu thao tác cần vào `articulation` và `expressions`. Chi tiết đổi thì tài sản rời danh sách đã duyệt và, nếu đã vẽ, về `planned` ở rendering. Tài sản lạ → `404`; đang chạy → `409` |
| POST | `/assets/detail` | `{note}` | Viết chi tiết cho mọi tài sản chưa có (`has_detail = false`), lần lượt theo thứ tự danh sách, mỗi tài sản một lượt AI và đọc chi tiết của tài sản trước. Chỉ AI của hệ thống (không có `X-External-AI`); web-gui xếp hàng DeepSeek từng tài sản. Lỗi một tài sản dừng lượt (thông báo nêu mã), chi tiết đã viết giữ; không còn tài sản nào thiếu thì không chạy lượt nào |
| POST | `/assets` | `{fields}` | thêm tài sản (`planned`): `concept_id, name, kind, group, type, parent_asset_id, visual_rule_refs, states, tier, closest_view, interactions, views, portrayal, must_not_imply, palette_tokens, expressions, articulation, base_illustration_id, units, to_library, library_folder_id` (luật của `type`, `group`, `parent_asset_id`, `states` như ở [`storyboard-v1.md`](storyboard-v1.md) phần rendering, mục Tài sản; `type` ngoài danh mục hay `group` lệch loại → `400`); `portrayal` có thể trống (AI viết chi tiết sau); `kind`, `closest_view`, `verb`, `view` lạ, `views` rỗng hay trùng, `target` không phải tài sản của dự án → `400` |
| PUT | `/assets/{aid}` | `{fields}` | sửa; các trường ghi là của Creator (AI giữ khi lập lại danh sách); tài sản rời danh sách đã duyệt |
| DELETE | `/assets/{aid}` | | xoá (xem `asset_in_use`) |
| POST | `/assets/{aid}/draw`, `/redraw`, `/fix` | `draw`: `{}`; `redraw`: `{note}`; `fix`: `{code, error, redraw?}` + `X-External-AI` | Một lượt AI vẽ tài sản, chạy qua lượt chạy ([`ai-runs-v1.md`](ai-runs-v1.md)) trên kênh mặc định của bước `visual_storyboard`. Ghép ba route của rendering: `X-External-AI: prompt` → `draw-prompt` (trả `{"external_prompt"}`, không gọi model, không ghi); chế độ `capture` (kênh API: gọi model **đúng một lần**) hay `preview` (extension/dán tay, thân có `external_reply`) → `draw-check`, dừng ở `stopForPreview` với `{code, png_base64, warnings}`, không ghi gì; `paste` (áp dụng) → `draw-check` lại rồi `draw-apply`, trả toàn màn. `fix` là một lượt mới cùng kênh, prompt chứa code hỏng và lỗi có số dòng (`fix_error` của `draw-prompt`); `error` là đối tượng lỗi có cấu trúc. Kit và `ref_id` lấy từ phong cách bước 8. `draw` chưa có chi tiết → `409` mã `asset_no_detail`; `draw`/`redraw`/`fix` khi danh sách tài sản chưa duyệt → `409` mã `asset_list_not_approved` (chặn trước khi gọi rendering); `redraw` khi tài sản chưa có hình → `409`. Reply không dùng được → `422 {"error","detail":{kind,message,line,snippet}}` (lỗi có cấu trúc của rendering, chuyển nguyên); mọi kênh, kể cả API, dừng ở lỗi và **không tự thử lại**. Lỗi API (hết số dư, bị giới hạn tốc độ, reply rỗng) giữ thông báo cũ, lượt `failed`. "Vẽ tất cả" là mỗi tài sản một lượt, lượt kế chỉ mở khi lượt trước đã áp dụng hay bỏ |
| POST | `/assets/{aid}/approve` | tuỳ chọn `{project_name}` | duyệt tài sản đã vẽ ở rendering, gửi kèm `ref_id` và `project_name` (tên dự án, để mô tả hình trong thư viện ghi tên dự án). Không có thân vẫn chạy |
| POST | `/assets/approve-drawn` | tuỳ chọn `{project_name}` | duyệt mọi tài sản đang `drawn` theo thứ tự danh sách, mỗi cái như `/assets/{aid}/approve`. Dừng ở tài sản đầu tiên rendering từ chối và trả lỗi đó; tài sản đã duyệt trước nó giữ `approved`. Không có tài sản `drawn` nào → `409` mã `nothing_to_approve` |
| POST | `/assets/{aid}/unapprove` | | bỏ duyệt |
| GET | `/assets/{aid}/preview` | | PNG bản vẽ hiện tại của tài sản, đọc qua rendering `GET /internal/v1/projects/{pid}/assets/{aid}/preview` (`image/png`, `Cache-Control: private, no-cache`); `404` khi chưa có ảnh |
| POST | `/assets/approve`, `/assets/unapprove` | | duyệt hay mở lại **danh sách** tài sản. Duyệt cần mọi tài sản có chi tiết (thiếu → `409` mã `asset_no_detail`, nêu các mã tài sản). Danh sách đã duyệt mới cho vẽ và vẽ lại tài sản; thêm, sửa, viết lại chi tiết hay lập lại danh sách đưa danh sách về chờ duyệt. Rendering vẫn tự giữ trạng thái `approved` của từng tài sản |
| POST | `/units/{vp}/generate` | `{note}` + `X-External-AI` | một lượt AI viết các shot của unit, vai `storyboard_unit`; ghép bằng `MergeShots` (giữ mã shot và trường Creator; bỏ mất shot Creator đã sửa → `502`), rồi dựng khung từng shot |
| POST | `/units/{vp}/shots/{sid}/fix` | `{note}` + `X-External-AI` | một lượt AI sửa **bố cục** của một shot, vai `storyboard_shot_fix`, chạy qua lượt chạy ([`ai-runs-v1.md`](ai-runs-v1.md)). Đầu vào: shot, lỗi khung đã lưu (`frame.error`), vấn đề máy kiểm của shot, tài sản đã duyệt, từ vựng đóng của vị trí và góc máy. Reply `{"composition":{…},"asset_refs":[…]}` đọc chặt: khoá lạ, `composition` ngoài từ vựng đóng hay có chủ thể và vật chính cùng vị trí, `asset_refs` có mục không phải tài sản đã duyệt, tài sản được đặt trong `composition` mà thiếu ở `asset_refs` → `502`, không ghi gì. Chỉ `composition` và `asset_refs` đổi; mọi trường khác của shot (kể cả trường Creator đã sửa) giữ nguyên. `X-External-AI: prompt` trả `{"external_prompt"}`; `paste` thêm `external_reply`. Xem trước chỉ trả `{before, after}` của hai trường đó, kèm `creator_kept` (tuỳ chọn) liệt kê trường Creator đã sửa mà lượt giữ nguyên; không ghi và không gọi rendering. Áp dụng lưu shot (về `pending`) rồi dựng lại khung đúng một lần; nếu bố cục của shot đã đổi so với lúc xem trước thì từ chối áp dụng, không ghi gì. Lỗi: unit hay shot lạ → `404`; tài sản chưa duyệt → `409` mã `asset_list_not_approved` (trước mọi lần gọi model); đang có lượt chạy → `409`; bố cục shot đã đổi sau khi xem trước → `409` mã `shot_changed_since_preview`. Reply hỏng → lượt `unreadable`, không tự thử lại |
| POST | `/findings/{fid}/ai-fix` | `{note}` + `X-External-AI` | một lượt AI sửa **một shot** theo một vấn đề rà soát (`storyboard_review`) có `unit_key` là shot `SH-xxx`, vai `storyboard_finding_fix`, chạy qua lượt chạy ([`ai-runs-v1.md`](ai-runs-v1.md)). Năm trường được ghi: `shot_purpose`, `composition`, `action_summary`, `on_screen_text`, `asset_refs`; `shot_id`, `script_refs`, `notes`, `status` không đi qua lượt. Trường trong `creator_fields` được giữ và liệt kê ở `creator_kept`. Reply đọc chặt như `/units/{vp}/shots/{sid}/fix` (khoá lạ, `composition` ngoài từ vựng đóng hay chủ thể và vật chính cùng vị trí, mục `asset_refs` không phải tài sản đã duyệt, tài sản trong khung thiếu ở `asset_refs` → `502`, không ghi gì). Mỗi nhãn của `on_screen_text` phải là `{text, target, style}`, `target` là `composition.subject` hoặc `composition.main_object` và có trong `asset_refs` của shot (vật được vẽ trong khung), `style` ∈ `sign|print|callout`; sai → `502`. `X-External-AI: prompt` trả `{"external_prompt"}`; `paste` thêm `external_reply`. Xem trước trả `{finding_id, shot_id, before, after, changed, creator_kept}`, chỉ các trường có đổi; không ghi và không gọi rendering. Áp dụng lưu shot về `pending`, vấn đề về `fixed`, và dựng lại khung đúng một lần khi `composition`, `asset_refs` hoặc `on_screen_text` đổi. Lỗi: vấn đề lạ → `404` mã `unknown_finding`; vấn đề đã đóng hay `unit_key` không phải shot → `400` mã `finding not applicable`; tài sản chưa duyệt → `409` mã `asset_list_not_approved`; unit đang có lượt chạy → `409`; shot đã đổi sau khi xem trước → `409` mã `shot_changed_since_preview`. Reply hỏng → lượt `unreadable`, không tự thử lại. Vấn đề tài sản và unit vẫn dùng `/apply` và `/accept`. Quyết định: [ADR-0054](../../aidlc-docs/decisions/ADR-0054-ai-fixes-one-shot-from-review-finding.md) |
| POST | `/units/{vp}/shots` | `{fields}` | thêm shot cuối unit, mã `SH-nnn` kế tiếp của dự án |
| PUT | `/units/{vp}/shots/{sid}` | `{fields}` | sửa: `script_refs, shot_purpose, composition, action_summary, on_screen_text, asset_refs, notes`; `asset_refs` là mảng `{asset_id, state}` (dạng chuỗi mã cũ vẫn đọc được, thành `{asset_id, state: ""}`); `state` phải là một trạng thái của tài sản (trống = trạng thái đầu), không có thì shot bị từ chối khi lưu, lỗi nêu tài sản và trạng thái; `composition` mang thêm `subject_angle` và `main_object_angle` (∈ `front, three_quarter, side, back, top`; thiếu thì dùng góc đầu tiên trong `views` của tài sản tương ứng); góc không có trong `views` của tài sản → `400` (lỗi cứng, ADR-0057); `on_screen_text` là mảng `{text, target, style}` (`target` là `composition.subject` hoặc `composition.main_object` và có trong `asset_refs`, `style` ∈ `sign|print|callout`), sai hình dạng, `target` hoặc `style` → `400`; về `pending`; dựng lại khung nếu spec đổi. Quyết định: [ADR-0055](../../aidlc-docs/decisions/ADR-0055-on-screen-text-as-object-labels.md) |
| DELETE | `/units/{vp}/shots/{sid}` | | xoá, trừ shot cuối của unit; mã không cấp lại |
| POST | `/units/{vp}/shots/{sid}/frame` | | dựng lại khung từ shot hiện có; khung ra khác thì shot đã duyệt về `pending` (unit mất trạng thái đã duyệt), khung đã mới thì giữ nguyên |
| POST | `/units/{vp}/shots/{sid}/approve`, `/unapprove` | | duyệt cần qua mọi máy kiểm chặn (`m-shot-*`, gồm khung đã vẽ và không cũ, `m-shot-angle`: `subject_angle`/`main_object_angle` có trong `views` của tài sản, và `m-shot-state`: `state` của mỗi `asset_refs` có trong `states` của tài sản, trống là trạng thái đầu) → `409` kèm lý do. **Cảnh báo cỡ cảnh** `m-asset-closest-view` (ADR-0057) do visual-service tính khi kiểm shot và không chặn duyệt shot hay chốt: với chủ thể và vật chính là tài sản được đặt vào khung, bậc của shot lấy từ `camera_view` (`wide`, `medium`, `close`; `comparison` tính như `medium`), hạng `hero` giữ bậc, `support` và `background` lùi ra xa một bậc (`close` → `medium`, `medium` → `wide`, `wide` → `extreme_wide`); bậc thu được gần hơn `closest_view` của tài sản (thứ tự `extreme_wide` < `wide` < `medium` < `close` < `extreme_close`) thì có cảnh báo |
| POST | `/approve-all` | | duyệt mọi shot đang chờ qua được máy kiểm; shot lỗi hay có khung cũ ở lại |
| POST | `/review/{beat}` | `{note}` + `X-External-AI` | một lượt AI rà soát **một beat**, vai `storyboard_review`. Đầu vào chỉ của beat đó: brief, luật bố cục, điều không dùng, kế hoạch hình và chuỗi hình (gọn) của các unit, tài sản shot của beat dùng, các shot kèm lời thoại, shot cuối của beat trước (chỉ để đối chiếu), máy kiểm, vấn đề cũ của beat, ghi chú. Vấn đề trỏ `SH-xxx`, `VP-xxx` hoặc `AST-xxx` có trong beat (shot đối chiếu bị từ chối → `502`). Áp dụng chỉ đổi vấn đề và nhận xét của beat đó; vấn đề có `beat`. Beat lạ → `404`; beat chưa có shot → `409` |
| POST | `/findings/{fid}/apply` | | ghi `fix` vào trường của shot (hay tài sản) vấn đề trỏ tới; vấn đề trỏ unit không áp dụng được (`400`) |
| POST | `/findings/{fid}/accept` | `{why}` | chấp nhận vấn đề hay cảnh báo máy kiểm (`m-asset-unused`, `m-unit-cover`, `m-asset-count`, `m-asset-closest-view`); máy kiểm chặn `m-shot-*` không chấp nhận được |
| POST | `/lock` | `{note}` | dựng tài liệu bằng `BuildStoryboardDocument`, gửi rendering `POST …/storyboard/versions`; không đổi so với bản trước → `409` |
| GET | `/versions/{n}` | | `{project_id, version, sequence_version, note, locked_at, document}` đọc từ rendering; `404` khi không có |
| GET | `/frames/{shot}` | | PNG khung đã vẽ gần nhất, đọc qua rendering (`image/png`, `Cache-Control: private, no-cache`); `404` khi chưa vẽ |

Sáu lượt AI chữ (`/assets/generate`, `/assets/{aid}/detail`, `/units/{vp}/generate`, `/units/{vp}/shots/{sid}/fix`, `/findings/{fid}/ai-fix`, `/review/{beat}`) nhận `X-External-AI: prompt` (trả `{"external_prompt":"…"}`, không gọi model, không ghi gì) hoặc `X-External-AI: paste` (thân thêm `external_reply`, đọc chặt như reply của AI trong): cùng cơ chế bước 8–10, ADR-0047. `/assets/detail` (mọi tài sản chưa có chi tiết) không có chế độ ngoài; web-gui xếp hàng DeepSeek từng tài sản (mỗi mục dựng yêu cầu bằng chế độ mô tả của web-gui, không gửi, extension chạy rồi dán kết quả về như `paste`).


## Lượt chạy AI (ADR-0052)

Sáu lượt AI chữ trên chạy qua lượt chạy có xem trước của visual-service, `/v1/projects/{id}/visual/ai-runs`, theo [`ai-runs-v1.md`](ai-runs-v1.md). Điểm dừng xem trước của từng lượt: `/units/{vp}/generate` → mảng shot đã ghép; `/units/{vp}/shots/{sid}/fix` → `{before, after}` của `composition` và `asset_refs`; `/findings/{fid}/ai-fix` → `{before, after}` của các trường có đổi; `/assets/generate` → mảng tài sản AI lập; `/assets/{aid}/detail` → `{portrayal, must_not_imply, palette_tokens, expressions, articulation}`; `/review/{beat}` → `{findings, notes}`. Nút «Viết shot cho N unit còn trống» ở web-gui là hàng đợi các lượt `/units/{vp}/generate`, mỗi unit một lượt có xem trước, theo thứ tự chuỗi; unit sau đọc shot đã lưu của unit trước. Lượt kế chỉ mở khi lượt trước đã áp dụng hay bỏ; đóng hộp thoại thì dừng hàng. Nút rà soát là hàng đợi cùng dạng trên các lượt `/review/{beat}`: mỗi beat chưa rà soát một lượt (đã rà đủ thì chạy lại mọi beat).

## Toàn màn (`GET /`)

Các khoá: `input` (phiên bản bước 7–10 đang đọc, `outdated`), `kit` (`ref_id`, `missing`, `message`), `assets` (`approved` của danh sách, `approved_count`, `with_detail` và `without_detail` là số tài sản đã và chưa có chi tiết cho thẻ chạy, `items[]`: mỗi tài sản của rendering kèm `units`, `has_detail`, `list_status`, `creator_fields`, `used_by`), `beats[]` → `units[]` (kế hoạch của unit, `lines`, `written`, `approved`, `stale`, `stale_sources`, `shots[]`), `shots_approved`, `shots_total`, `checks[]` (`m-shot-unit`, `m-shot-script`, `m-shot-assets`, `m-shot-enum`, `m-shot-angle`, `m-shot-state`, `m-shot-text`, `m-shot-frame` là máy chặn duyệt; `m-asset-unused`, `m-unit-cover`, `m-asset-count`, `m-asset-closest-view`, `m-asset-spec` là cảnh báo; kèm `accepted`, `why`). `m-asset-spec` kiểm `type` có trong danh mục và khớp `kind`, `parent_asset_id` là tài sản có thật của dự án (không trỏ tới chính nó, không vòng lặp), và mỗi mục của `visual_rule_refs` có trong quy tắc đã chốt; cảnh báo, không chặn duyệt hay chốt, `review`, `blockers` (mỗi loại vấn đề đúng một câu, gộp theo số lượng và tối đa 3 mã đầu, vd "67 unit chưa có shot (VP-001, VP-002, VP-003 và 64 unit khác)"; `checks[].items[]` giữ từng mục lỗi), `can_lock`, `locked_version`, `locked_note`, `locked_at`, `next_version`, `draft` (tài sản, shot đổi so với bản chốt; chỉ tính khi không còn lý do nào khác chặn), `pending_units`, `empty_units`, `model`, `default_model`, `models`.

Mỗi shot: các trường của shot (`shot_id`, `script_refs`, `shot_purpose`, `composition`, `action_summary`, `on_screen_text` là mảng nhãn `{text, target, style}` (ADR-0055; dữ liệu cũ dạng chuỗi đọc thành `[]`), `asset_refs` là mảng `{asset_id, state}`, `notes`, `status`), `unit_id`, `beat_id`, `creator_fields`, `problems[]` (`{check, detail}`), `missing_assets[]` (tài sản shot nêu mà chưa duyệt hay không có) và `frame`: `{drawn, stale, path, error}` (`path` tương đối so với `/shared/{project_id}`).

## Đơn vị `review_units`

| `kind` | `unit_key` | `content` |
|---|---|---|
| `storyboard_assets` | `main` | `{"assets":[{asset_id, status}], "next_seq":1}`: duyệt **danh sách**; chi tiết tài sản ở rendering. `creator_fields`: `AST-…<trường>` |
| `storyboard_unit` | `VP-xxx` | `{"shots":[Shot…], "next_seq":n, "frames":{"SH-001":{frame_path, spec_hash, frame_hash, error}}}`; `creator_fields`: `SH-001.<trường>`; `input_hashes`: `seq`, `plan`, `script`, `assets` |
| `storyboard_review` | `main` | như bước 8–10, thêm `beat` ở mỗi vấn đề, `reviewed_beats` và `beat_notes`. Bản có `rounds > 0` mà không có `reviewed_beats` là bản rà cả storyboard một lượt: mọi beat coi như đã rà |

`review` của toàn màn thêm `beats[]` (`{key, shots, reviewed}`, các beat có shot); `reviewed` chỉ đúng khi mọi beat đó đã rà soát, và chốt đòi điều này.

`frames` là bản ghi khung vẽ gần nhất rendering trả về (`spec_hash` do visual-service tính bằng `SpecHash` rồi gửi sang). Khung cũ (`stale`) khi `spec_hash` đã lưu khác `spec_hash` của shot hiện có (bố cục, chữ, tài sản và version của chúng, kit, màu nền). Dựng khung lỗi: `503` của rendering xoá đường dẫn ảnh (rendering cũng không còn ảnh); từ chối khác (`400`/`409`) giữ ảnh cũ và ghi `error`; không có kit hay không dựng được spec cũng ghi `error`.

## Tài liệu khoá `storyboard.json` (schema 2.0)

`StoryboardDocument` là tài liệu bản chốt bước 11, lưu ở rendering (`storyboard_versions.document`) và đọc qua `GET /internal/v1/visual/{id}/storyboard`. `schema_version` là `"2.0"` cho bản chốt mới; bản khoá trước đó là `"1.0"`.

- Mỗi `assets[]` (`DocumentAsset`) có thêm `group`, `type`, `parent_asset_id`, `visual_rule_refs` (mảng), `states` (mảng `{state_id, description}`), cùng các trường cũ (`asset_id`, `concept_id`, `name`, `kind`, `tier`, `closest_view`, `interactions`, `views`, `articulation`, `detail_level`, `portrayal`, `preview_path`). Tài sản không có loại thì `group`, `type`, `parent_asset_id` là `""`, `visual_rule_refs` và `states` là mảng rỗng.
- Mỗi `shots[].asset_refs` là mảng `{asset_id, state}`. `state` trống nghĩa là trạng thái đầu của tài sản (hoặc tài sản không có trạng thái).
- Đọc bản `"1.0"`: `asset_refs` dạng mảng chuỗi mã (`["AST-…"]`) đọc thành `{asset_id, state: ""}`; `assets` thiếu các trường mới đọc thành rỗng. Bản cũ không bị đổi khi đọc; chỉ bản chốt mới ghi `"2.0"`.
- Bản chốt mới ghi bằng `BuildStoryboardDocument` với `schema_version` `"2.0"` (hằng `StoryboardSchemaVersion`).

## Route nội bộ

`GET /internal/v1/visual/{id}/storyboard`: tài liệu `storyboard.json` của bản chốt mới nhất, lấy từ rendering `GET …/storyboard/versions/latest`. `404` khi chưa chốt.

Cột `project_visual.storyboard_model` (`''` = mặc định của bước `visual_storyboard` ở llm-service). Khi xoá dự án (`DELETE /internal/v1/visual/{id}`) visual-service xoá hàng của mình rồi gọi rendering `DELETE /internal/v1/projects/{id}/storyboard`, cố gắng một lần, lỗi thì ghi log.
