# CR-140 · Bước 15 Sản xuất hình (asset-production): design (T2)

Trạng thái: **bản nháp, chờ Creator duyệt** · 2026-12-06 · nhánh `feature/cr-140-asset-production`
Mockup đã chốt: [`asset-production-ui-mockup.html`](asset-production-ui-mockup.html) (T1, a5ccb8e). Contract: [`docs/contracts/asset-production-v1.md`](../../../docs/contracts/asset-production-v1.md). Quyết định kiến trúc: [ADR-0062](../../decisions/ADR-0062-asset-production-checks-only-and-snapshots-files.md).

## 1. Mục tiêu

Bước 15 xác nhận từng tài nguyên của manifest đã sẵn sàng cho animation, rồi chốt một bộ file cố định cho bước 16. Bước này **không vẽ** (Creator chốt 06/12). Máy kiểm code hiện tại của tài nguyên. Creator xem hình rồi bấm **Hoàn tất** cho từng tài nguyên. Tài nguyên chưa đạt thì về bước 11 vẽ lại, sau đó chốt lại 11 → 14.

Luồng màn hình theo mockup: khối 1 Input → khối 2 Tài nguyên ("Kiểm lại code", lọc, thẻ tài nguyên với ba ô kiểm, Xem / Hoàn tất… / Bỏ hoàn tất / Sửa ở bước 11) → khối 3 Máy kiểm → khối 4 Chốt (tải `asset-production.json`, mở khoá, sang bước 16).

Output: `asset-production.json` lưu ở visual-service. Bộ file `asset-production/v{n}/<asset_id>.tsx` và `.png` nằm trên `/shared/{project_id}/`, do rendering ghi lúc chốt.

## 2. Phụ thuộc và chồng lấn

- **CR-137 (13), CR-138 (flow 21 bước), CR-139 (14): đã giao vào `main`.** Nhánh này tách từ `main` 219cda2.
- **CR-133b (12, asset-manifest): đã giao.** Bước 15 đọc `asset_manifest_versions` bản chốt.
- **Cổng vào:** bước 15 chạy khi bản chốt `animatic-review` mới nhất có `decision = "approve"` và motion-spec nó ghim là bản chốt mới nhất (design CR-139 §11). web-gui đã khoá bước 15–21 trên rail tới khi có bản duyệt (CR-139). CR-140 chỉ thêm việc kiểm ở backend.
- **Khác plan (`tasks.html`), theo quyết định 06/12:**
  - Bỏ "vẽ lại / hoàn thiện" ở bước 15 và mọi lượt AI. Bước 15 **không có prompt** và không dùng `ai_runs`.
  - Trang backend 05/12 ghi rendering làm chủ bước 15 với bảng `asset_production` mỗi asset một dòng. Creator đổi thành: **visual-service làm chủ** tài liệu, máy kiểm và việc chốt. Rendering chỉ kiểm code và ghi file khi chốt. Không có bảng con, vì không worker nào cập nhật từng dòng.
  - Plan T3 ghi "phát event `<tên>.locked` qua outbox". ADR-0060 (CR-137) đã chốt là **không có event** cho các tài liệu `_versions`: bước sau so `input_refs` với bản chốt mới nhất mỗi lần đọc. Bước 15 theo ADR-0060. Bước 16 (rendering) đọc `GET /internal/v1/visual/{id}/asset-production`.
- **Chồng lấn file với CR đang mở:** không có CR nào đang mở (CR-137, CR-139 đã giao). CR-141 (bước 16) sẽ đọc contract này.
- **Đổi màn bước 11 (web-gui):** "Sửa ở bước 11" mở màn storyboard ở đúng tài sản và điền sẵn ghi chú vào modal "Vẽ lại kèm ghi chú" có sẵn ở đó (§9).

## 3. Mẫu của Creator

`animation_pipeline_realistic_io_example.md` §16 có mẫu CSV "manifest cập nhật": `asset_id, file_path, format, layers, used_in, status`. Schema giữ đúng các tên này, với hai khác biệt:

- `layers` là mảng tên Part (CSV ghép bằng `;`).
- `status` dùng giá trị của mockup đã chốt (`not_started`, `needs_fix`, `completed`) thay cho `approved` của mẫu.

Trường thêm ngoài mẫu (`name`, `type`, `version`, `preview_path`, `states`, `checks`, `completion`) cần cho mockup hoặc máy kiểm, và được ghi **mở rộng** trong contract. `format` luôn là `"tsx"`: tài nguyên của app là component React vẽ SVG, không phải file `.svg`.

## 4. Input & phiên bản

| # | Input | Bước | Chủ | Đọc thế nào | Dùng để |
|---|---|---|---|---|---|
| 1 | `asset-manifest.json` | 12 | visual-service | cùng DB, `asset_manifest_versions` bản chốt | danh sách tài nguyên, `parts`, `states`, `palette_tokens`, `render.code_version`, `used_by` |
| 2 | `motion-spec.json` | 13 | visual-service | cùng DB, `motion_spec_versions` bản chốt | Part và state mà action cần (`part`, `to_state`), shot dùng tài sản (`target_asset_id`) |
| 3 | `visual-concept.json` | 8 | visual-service | cùng DB, bản mà manifest ghim (`source_versions.visual_concept`) | token màu của `color_system.palette` |
| 4 | `storyboard.json` | 11 | rendering | HTTP `GET /internal/v1/visual/{id}/storyboard?version=` bản mà motion-spec ghim (`source_versions.storyboard`) | state mà khung dùng (`asset_refs[].state`), shot dùng tài sản |
| 5 | `animatic-review.json` | 14 | visual-service | cùng DB, bản chốt mới nhất | cổng: `decision = approve` |

Code thật của tài nguyên không phải tài liệu đã chốt. Mỗi lần đọc toàn màn, visual-service hỏi rendering (§6).

**`input_refs`** (JSONB của bản nháp): `{"asset_manifest": 2, "motion_spec": 2, "visual_concept": 1, "storyboard": 3, "animatic_review": 1}`.

Visual-concept và storyboard không ghim riêng: bước 15 dùng đúng bản mà manifest và motion-spec đã ghim, giống cách bước 14 làm. Ô input của chúng hiện bản đó. Nếu bước trước có bản chốt mới hơn, ô hiện chip "có v{n}" và thông báo phải chốt lại bước 12 hoặc 13.

**Phát hiện input đã đổi** (không xoá gì):

- Manifest, motion-spec hoặc animatic-review có bản chốt mới hơn bản đang ghim → ô input `stale`, nút "Dùng v{n}" (`POST /inputs/refresh`). Nút này ghim bản mới; tài nguyên rời manifest bị bỏ khỏi bản nháp; Hoàn tất của tài nguyên còn lại giữ nguyên (§7 quyết định nó còn hợp lệ hay không).
- Thiếu input, hoặc animatic mới nhất là "Cần sửa" → bước không chạy. Thông báo "Chưa chạy được: … ở bước {n}" kèm nút "Mở bước {n}".

## 5. Schema asset-production v1

```text
asset-production.json
├─ schema_version "1.0", project_id, document_id "asset-production-v{n}", status in_progress|locked
├─ *version, *locked_at, *source_versions {asset_manifest, motion_spec, visual_concept, storyboard, animatic_review}
├─ assets[]                      (theo thứ tự manifest)
│   ├─ asset_id, *name, *type
│   ├─ file_path        "asset-production/v2/AST-BH-001.tsx"   ← chỉ có ở bản chốt; "" ở bản nháp
│   ├─ *preview_path    "asset-production/v2/AST-BH-001.png"   ← như trên
│   ├─ format           "tsx"
│   ├─ *version         phiên bản code ở rendering đã kiểm và chép
│   ├─ layers[]         tên Part (manifest `parts[].name`)
│   ├─ *states[]        state_id (manifest)
│   ├─ used_in[]        shot (storyboard ∪ motion-spec), theo thứ tự shot
│   ├─ status           not_started|needs_fix|completed
│   ├─ *checks          {visual_concept, layer_structure, animation_ready}: passed|failed|pending
│   └─ *completion      {version, completed_at, note} | null
└─ *review              {reviewer:"creator", approved_at, comments[{code, asset_id, text}]}
```

- `status` do máy tính:
  - `completed` khi có `completion` với `completion.version` = `version` hiện tại và không có lỗi máy kiểm của tài nguyên.
  - `needs_fix` khi tài nguyên có lỗi máy kiểm.
  - `not_started` trong các trường hợp còn lại, kể cả khi đã hoàn tất ở một phiên bản cũ.
- `checks` (ba ô của thẻ):
  - `visual_concept`: `failed` khi có `AP-STYLE` hoặc `AP-PALETTE`; `passed` khi không có hai lỗi đó **và** `status = completed`; còn lại `pending`.
  - `layer_structure`: `failed` khi có `AP-PART`, không thì `passed`. `pending` khi chưa có code.
  - `animation_ready`: `failed` khi có `AP-STATE`, `AP-VERSION` hoặc `AP-MISSING`, không thì `passed`.
- `review.comments` là các cảnh báo còn lại lúc chốt (như motion-spec).

## 6. Kiểm code ở rendering (route nội bộ mới)

`POST /internal/v1/projects/{id}/assets/production-check`

- Thân: `{"assets":[{"asset_id","parts":["arm_left",…],"states":["scale_up",…]}]}`.
- visual-service gửi `parts` = mọi `parts[].name` của manifest; `states` = state của manifest ∪ `to_state` mà motion-spec dùng ∪ `asset_refs[].state` mà storyboard dùng (khác rỗng).
- Rendering không gọi model và không ghi gì. Với mỗi tài sản nó trả `{asset_id, found, version, asset_status, code_status, style_errors[], parts_missing[], states_missing[]}`:
  - `found`: tài sản có trong `project_assets` hay không.
  - `asset_status`: `planned`, `drawn` hoặc `approved`.
  - `code_status`: `not_drawn`, `ok` hoặc `has_errors`, theo `check_style` như `code-check`.
  - `style_errors`: thông báo của luật style.
  - `parts_missing`: Part không có `<Part name>` trong code, đọc bằng cùng regex của `code-check`.
  - `states_missing`: state không xuất hiện dạng chuỗi trong code, cùng cách của `code-check`.
- Route `code-check` cũ trả số đếm theo `articulation` của chính tài sản. Bước 15 cần tên phần thiếu và đối chiếu với manifest + motion-spec, nên có route riêng. Phần đọc dùng chung hàm với `code-check`.

## 7. Hoàn tất, Bỏ hoàn tất

- `POST /assets/{aid}/complete` `{version, note}` ghi `completion = {version, completed_at, note}` vào bản nháp. Điều kiện:
  - `version` bằng phiên bản rendering vừa đọc; khác → `409 asset_changed` (tài sản vừa được vẽ lại).
  - Tài sản không có lỗi máy kiểm (`AP-MISSING`, `AP-VERSION`, `AP-STYLE`, `AP-PALETTE`, `AP-PART`, `AP-STATE`); có lỗi → `409 asset_has_errors`.
  - Không có bản nháp → `409 production_no_draft`; đã chốt mà chưa mở khoá → `409 production_locked`.
- `POST /assets/{aid}/uncomplete` xoá `completion`.
- Hoàn tất gắn với **phiên bản**. Vẽ lại ở bước 11 làm phiên bản tăng, nên tài nguyên tự về `not_started`; `completion` cũ vẫn lưu để hiện "đã hoàn tất ở v{n}". Không cần event hay việc dọn.
- Không có lượt chạy nền: "Kiểm lại code" chỉ đọc lại toàn màn (`GET /`).

## 8. Máy kiểm (tất định)

Máy kiểm chạy mỗi lần đọc toàn màn. Mỗi mục có dạng `{code, level, asset_id, text}`; số trong thông điệp viết kiểu Việt.

| Mã | Mức | Luật | Thông điệp |
|---|---|---|---|
| `AP-INPUT-STALE` | lỗi | input đang ghim = bản chốt mới nhất | "{file} đã có v{m}, bước này đang dùng v{n}. Bấm “Dùng v{m}”." |
| `AP-MISSING` | lỗi | tài sản của manifest có ở rendering và có code | "{asset} không còn ở bước 11." / "{asset} chưa có code." |
| `AP-VERSION` | lỗi | phiên bản rendering = `render.code_version` của manifest, và tài sản `approved` | "{asset} · đang là v{a}, asset-manifest v{m} chốt ở v{b}. Chốt lại bước 12 (rồi 13, 14)." / "{asset} · đã sửa ở bước 11, chưa duyệt lại." |
| `AP-STYLE` | lỗi | `style_errors` rỗng | "{asset} · {lỗi của luật style}." |
| `AP-PALETTE` | lỗi | mọi `palette_tokens` có trong `color_system.palette[].token` của visual-concept đã ghim | "{asset} · màu “{token}” không có trong bảng màu visual-concept v{n}." |
| `AP-PART` | lỗi | `parts_missing` rỗng | "{asset} · code thiếu Part “{part}”{ (manifest có; {act} ở {shot} cần)}." |
| `AP-STATE` | lỗi | `states_missing` rỗng | "{asset} · code thiếu state “{state}” ({shot} dùng)." |
| `AP-NOT-DONE` | lỗi | mọi tài sản `completed` | "{k} tài nguyên chưa hoàn tất: {3 mã đầu}{ và k−3 tài nguyên khác}." |
| `AP-UNUSED` | cảnh báo | tài sản có ít nhất một shot trong `used_in` | "{asset} có trong manifest nhưng không shot nào của motion-spec dùng." |

Lỗi chặn chốt; cảnh báo không chặn và được ghi vào `review.comments` khi chốt. Theo ADR-0060, sai hình dạng không phải mục máy kiểm (`400`).

**Ghi chú:** với input nhất quán, `AP-PART` và `AP-STATE` hiếm khi xảy ra:

- Bước 12 không chốt khi code thiếu Part hoặc state (`code_incomplete`).
- Bước 13 chỉ cho dùng Part và state có trong manifest.

Hai luật này vẫn cần, vì code có thể đổi sau khi manifest chốt và manifest không ghi lại tên phần thiếu. Lỗi hay gặp nhất là `AP-VERSION`: tài nguyên được vẽ lại ở bước 11 mà chưa chốt lại 12.

**Điều kiện chốt** (`blockers[]`):

- Có bản nháp.
- Đủ input và qua cổng animatic.
- Không có lỗi máy kiểm.
- Khác bản chốt trước: so `assets[].version`, `completion` và `input_refs`.

## 9. "Sửa ở bước 11"

Nút cam (rule 6: làm các bước sau phải làm lại). Modal xác nhận nêu ảnh hưởng (rule 5). Hai trường hợp:

1. **Code thiếu hoặc sai** (`AP-PART`, `AP-STATE`, `AP-STYLE`, `AP-PALETTE`, `AP-MISSING`): modal có ô ghi chú. Bấm "Mở bước 11" sẽ chuyển sang màn storyboard với `?asset={aid}&redraw_note={ghi chú}`. Màn bước 11 cuộn tới tài sản (`revealElement`) và mở sẵn modal "Vẽ lại kèm ghi chú" có ghi chú đó. Creator tự bấm chạy, theo luồng AI hiện có của bước 11. Bước 15 không gọi API nào.
2. **Chỉ lệch phiên bản** (`AP-VERSION`): không cần vẽ. Nút "Mở bước 12" chuyển sang màn asset-manifest để dựng lại và chốt.

Ảnh hưởng hiện trong modal do server tính từ phụ thuộc đã biết (bước 11 → 12 → 13 → 14 phải chốt lại; bước 14 phải duyệt lại). Tài nguyên đã hoàn tất mà phiên bản không đổi vẫn giữ hoàn tất.

## 10. Chốt và bộ file

`POST /lock {note}` làm theo thứ tự:

1. Đọc toàn màn mới (input + rendering), kiểm điều kiện chốt. Còn lỗi → `409 checks_failed` kèm `blockers[]`.
2. Gọi rendering `POST /internal/v1/projects/{id}/assets/snapshot` `{"version": n, "assets":[{"asset_id","version"}]}`. Rendering:
   - Kiểm từng tài sản vẫn ở đúng `version`. Lệch → `409 asset_changed` kèm danh sách, không ghi gì.
   - Ghi `code` thành `<asset_id>.tsx` và chép ảnh xem trước thành `<asset_id>.png` vào thư mục tạm `asset-production/.v{n}.tmp`, rồi đổi tên thành `asset-production/v{n}/`. Thư mục `v{n}` đã có (một lần chốt trước bị hỏng ở bước 3) thì bị thay.
   - Trả `{"assets":[{"asset_id","file_path","preview_path"}]}`, đường dẫn tính từ `/shared/{id}/`.
3. visual-service điền `file_path`, `preview_path` và `review`, rồi ghi bản chốt trong một giao dịch.

Nếu bước 3 hỏng, thư mục `v{n}` thừa lại và bị thay ở lần chốt sau cùng số; không có bản chốt nào trỏ tới nó.

Bộ file không bao giờ bị sửa. Bước 16 import component từ đúng các file này, nên vẽ lại ở bước 11 sau khi chốt không làm đổi video. Khi vẽ lại, bước 15 hiện "input đã đổi" qua `AP-VERSION` của bản nháp mới, sau khi các bước 12–14 đã chốt lại.

`POST /unlock` tạo bản nháp `version + 1` chép từ bản chốt: giữ `completion`, xoá `file_path` và `preview_path`.

Xoá dự án: visual-service xoá các dòng `asset_production_versions`. Thư mục `/shared/{id}/asset-production/` đi theo thư mục dự án (ADR-0041); rendering xoá nó trong route xoá storyboard của dự án.

## 11. Lưu trữ (visual-db)

**`asset_production_versions`** (ADR-0060, như `motion_spec_versions`):

- Cột: `project_id, version, status draft|locked, doc JSONB, input_refs JSONB, revision, note, created_at, updated_at, locked_at, locked_by`.
- Chỉ mục duy nhất một phần đảm bảo mỗi dự án có tối đa một bản nháp.
- Bản nháp chỉ lưu phần của Creator trong `doc.assets[].completion`. Phần máy (`version`, `checks`, `status`, `layers`, `used_in`…) được tính lại mỗi lần đọc. Bản chốt lưu cả tài liệu đầy đủ.

Không có bảng con, không cột model (bước không có AI).

## 12. API công khai (tóm tắt, chi tiết ở contract)

Tiền tố `/v1/projects/{id}/asset-production`:

- `GET /`: toàn màn.
- `POST /inputs/refresh`.
- `POST /assets/{aid}/complete`, `POST /assets/{aid}/uncomplete`.
- `GET /assets/{aid}/preview`: ảnh hiện tại, chuyển tiếp rendering.
- `GET /assets/{aid}/code`: code hiện tại, cho modal Xem.
- `POST /lock`, `POST /unlock`, `GET /versions/{n}`.

Xuất file: `GET /v1/projects/{id}/documents/asset-production.json` (`?version=`, `?draft=true`). Nội bộ: `GET /internal/v1/visual/{id}/asset-production`.

## 13. Service và việc theo task

| Task | Service | Việc |
|---|---|---|
| T3 | visual-service, rendering | rendering: `production-check`, `snapshot`, xoá thư mục khi xoá dự án, test. visual-service: bảng, domain (dựng tài liệu, máy kiểm), desk (Hoàn tất, chốt, mở khoá, gọi snapshot), HTTP, route nội bộ, xuất file, test |
| T4 | web-gui, api-gateway | màn `/asset-production` theo mockup thay trang "chưa phát triển" của bước 15; `flow.ts`, `App.tsx`; route gateway; màn bước 11 nhận `?asset=&redraw_note=` |
| T5 | — | rebuild visual-service, rendering, api-gateway, web-gui; smoke (không AI); dọn dữ liệu test |

Plan gốc T3 chỉ ghi visual-service. T3 nay gồm cả rendering, vì hai route mới nhỏ và dùng lại hàm của `code-check`.

## 14. Rủi ro

- **Code tài nguyên import code khác** (ví dụ component dùng chung của kit): file `.tsx` chép ra phải tự đứng được như khi rendering dựng thử. Rendering ghi đúng chuỗi `code` mà bộ dựng đang dùng; nếu bộ dựng còn ghép thêm phần đầu (import của kit), snapshot ghi file **sau** khi ghép, để bước 16 import được ngay. T3 phải kiểm điều này trên bộ dựng thật.
- **Nhiều tài nguyên**: `production-check` chạy `check_style` cho mọi tài sản mỗi lần đọc màn. Với vài chục tài sản thì nhanh, vì không dựng PNG.
- **Bước 11 đổi tài sản trong lúc đang chốt**: snapshot kiểm `version`, nên lệch sẽ thành `409 asset_changed` và Creator đọc lại màn.
