# asset-manifest v1 (visual-service)

Hợp đồng của bước 12 "Thiết kế tài nguyên" (asset manifest) ở visual-service. Gồm tài liệu khoá `asset-manifest.json` (schema `"1.0"`), các route công khai (api-gateway → visual-service, tiền tố `/v1/projects/{id}/asset-manifest`), và route nội bộ đọc bản khoá. Mã: `services/visual-service/` (`internal/domain/asset_manifest.go`, `internal/domain/asset_proposal.go`, `internal/application/asset_manifest_desk.go`, `internal/application/asset_proposal_desk.go`, `internal/adapters/http/asset_manifest.go`, `internal/adapters/http/asset_proposals.go`). Gateway: `services/api-gateway/src/routes/visualAssetManifest.js`. Mã kiểm code tài sản của rendering: [`storyboard-v1.md`](storyboard-v1.md), mục Tài sản.

Thân JSON; lỗi `{"error":"<thông báo>","code":"<mã>"}`, `code` có thể vắng. Các route đọc bản chốt của bước 8, 9 và 11 qua visual-service.

## Tài liệu khoá (`asset-manifest.json`, schema `"1.0"`)

Đầu tài liệu:

| Trường | Kiểu | Ý nghĩa |
|---|---|---|
| `schema_version` | chuỗi | luôn `"1.0"` (hằng `ManifestSchemaVersion`) |
| `project_id` | chuỗi | id dự án |
| `document_id` | chuỗi | `asset-manifest-v{version}` |
| `status` | chuỗi | `"locked"` cho bản đã chốt |
| `version` | số | số phiên bản, tăng từ 1 |
| `locked_at` | thời điểm RFC 3339 | lúc chốt |
| `source_versions` | object | bản chốt đã đọc: `{visual_concept, visual_plan, storyboard}` (số phiên bản) |
| `assets` | mảng | các tài sản, xem dưới |
| `review` | object | `{reviewer:"creator", approved_at, comments[]}`; `comments` là các cảnh báo đã chấp nhận, kèm lý do |

Mỗi phần tử của `assets[]`:

| Trường | Kiểu | Ý nghĩa |
|---|---|---|
| `asset_id` | chuỗi | id tài sản (`AST-…`) |
| `concept_id` | chuỗi | id khái niệm của bước 8 |
| `name` | chuỗi | tên component bắt buộc khi vẽ |
| `group` | chuỗi | nhóm trong danh mục loại tài sản (`asset-types-v1.md`); `""` khi không có loại |
| `type` | chuỗi | loại trong danh mục; `""` khi không có loại |
| `kind` | chuỗi | loại hình ảnh của tài sản |
| `tier` | chuỗi | hạng: `hero`, `support`, `background` |
| `parent_asset_id` | chuỗi | tài sản cha (`""` nếu không có) |
| `visual_rule_refs` | mảng chuỗi | id luật vẽ của bước 8 mà tài sản dùng |
| `palette_tokens` | mảng chuỗi | token màu của kit |
| `must_not_imply` | mảng chuỗi | điều tài sản không được gợi ý |
| `parts` | mảng `{name, pivot}` | bộ phận cử động và điểm xoay (`pivot`) |
| `states` | mảng `{state_id, description, used_by_shots}` | trạng thái; `used_by_shots` là các shot dùng trạng thái này |
| `used_by` | mảng `{shot_id, unit_id, state}` | shot nào dùng tài sản, ở trạng thái nào (`state` trống = trạng thái đầu) |
| `render` | object `{format, code_version, status}` | `format` là `"tsx-kit"`; `code_version` là số phiên bản code vẽ; `status` là `ok`, `has_errors`, `not_drawn` hoặc `missing` (chưa có tài sản rendering) |

Ví dụ rút gọn:

```json
{
  "schema_version": "1.0",
  "project_id": "PRJ-…",
  "document_id": "asset-manifest-v2",
  "status": "locked",
  "version": 2,
  "locked_at": "2026-12-01T09:30:00Z",
  "source_versions": {"visual_concept": 1, "visual_plan": 2, "storyboard": 3},
  "assets": [{
    "asset_id": "AST-HERO-001", "concept_id": "C-1", "name": "Planet",
    "group": "…", "type": "…", "kind": "…", "tier": "hero", "parent_asset_id": "",
    "visual_rule_refs": ["R-1"], "palette_tokens": ["accent"], "must_not_imply": ["…"],
    "parts": [{"name": "ring", "pivot": "center"}],
    "states": [{"state_id": "dim", "description": "…", "used_by_shots": ["SH-001"]}],
    "used_by": [{"shot_id": "SH-001", "unit_id": "VP-001", "state": "dim"}],
    "render": {"format": "tsx-kit", "code_version": 3, "status": "ok"}
  }],
  "review": {"reviewer": "creator", "approved_at": "2026-12-01T09:30:00Z", "comments": []}
}
```

## Trạng thái của bước (`GET …/asset-manifest`)

`rebuild`, `accept` và `lock` trả `200` với cùng một object trạng thái `ManifestState`:

| Trường | Ý nghĩa |
|---|---|
| `sources` | bản chốt đang đọc `{visual_concept, visual_plan, storyboard}` |
| `built`, `built_from` | đã dựng hay chưa, và dựng từ nguồn nào |
| `stale`, `stale_sources` | có nguồn được chốt lại sau khi dựng; `stale_sources` nêu từng nguồn với bản cũ và mới |
| `assets[]` | tài sản của bản nháp: trường của `assets[]` ở trên, cộng `code` (kết quả kiểm code của rendering: `{asset_id, status, parts:{found,required}, states:{found,required}, errors[]}`, hoặc `null`) và `findings[]` |
| `findings[]` | cảnh báo và lỗi chặn, mỗi mục `{id, check, level, asset_id, text, label, accepted, why}`; `level` là `blocking` hoặc `warning`; `check` là `code_incomplete`, `drawing_not_approved`, `shot_state_missing`, `state_unused`, `asset_unused`, `ref_missing` hoặc `no_type_or_states` |
| `blocking_count`, `warning_count`, `accepted_count` | số đếm |
| `blockers[]` | lý do chưa thể chốt |
| `can_lock` | có chốt được không |
| `versions[]` | các bản đã chốt (xem `GET …/versions/{n}`) |
| `locked_version` | bản đã chốt mới nhất (`0` nếu chưa có) |

## Route công khai

Thân và trả về đều JSON. Gateway chuyển thẳng tới visual-service; chỉ `proposals/generate` đi qua client không có timeout và chuyển header `X-External-AI`.

| Route | Thân | Thành công | Lỗi |
|---|---|---|---|
| `GET …/asset-manifest` | — | `200` trạng thái | — |
| `POST …/asset-manifest/rebuild` | — | `200` trạng thái sau khi dựng lại bản nháp từ các bản chốt | `409 storyboard_not_locked` khi bước 11 chưa chốt |
| `POST …/asset-manifest/findings/{finding}/accept` | — | `200` trạng thái (cảnh báo đã nhận) | `404` khi không có cảnh báo `{finding}`; `409 finding_blocking` khi là lỗi chặn (phải sửa ở bước 11); `409 manifest_not_built` khi chưa dựng |
| `POST …/asset-manifest/findings/accept-all` | — | `200` trạng thái (mọi cảnh báo đã nhận; lỗi chặn giữ nguyên) | `409 manifest_not_built` khi chưa dựng |
| `POST …/asset-manifest/lock` | `{"note": "…"}` | `200` trạng thái; bản mới được ghi vào `versions[]` | `409 manifest_not_built` khi chưa dựng; `409 finding_blocking` khi còn lỗi chặn; `409 storyboard_not_locked`; `409` (không kèm `code`) khi chưa đủ điều kiện chốt hoặc không có thay đổi so với bản đã chốt |
| `GET …/asset-manifest/versions/{n}` | — | `200 {"version","concept_version","plan_version","storyboard_version","document","note","locked_at"}`; `document` là tài liệu khoá của bản `n` | `400` khi `n` không phải số nguyên dương; `404` (không kèm `code`) khi không có bản `n` |
| `GET …/asset-manifest/proposals` | — | `200` xem dưới | — |
| `POST …/asset-manifest/proposals/generate` | `{"note": "…"}` | `200` danh sách đề xuất (sau khi AI trả lời) | `409 manifest_stale` khi bản manifest cũ hoặc bước 11 đã mở lại; lỗi chung của tuyến AI: `502` khi model lỗi hoặc trả về không đọc được (xem [`ai-runs-v1.md`](ai-runs-v1.md)) |
| `GET …/asset-manifest/proposals/{proposal}/impact` | — | `200 {"proposal_id","assets":[{asset_id,name,action,why}],"shots_to_draft":[{shot_id,unit_id,change}],"storyboard_reopened":true,"storyboard_version","manifest_stale"}`; `action` là `draw` (tài sản mới) hoặc `redraw` (tài sản có sẵn) | `404` (không kèm `code`) khi không có đề xuất `{proposal}` |
| `POST …/asset-manifest/proposals/{proposal}/drop` | — | `200` danh sách đề xuất (đề xuất thành `dropped`) | `404` khi không có đề xuất; `409 proposal_not_pending` khi đã được xét |
| `POST …/asset-manifest/proposals/{proposal}/approve` | — | `200` danh sách đề xuất (đề xuất thành `approved`; bước 11 được mở lại để chốt lại) | `404` khi không có đề xuất; `409 proposal_not_pending`; `409 proposal_outdated` khi bước 11 đã đổi nên đề xuất không còn khớp |

### Danh sách đề xuất (`ProposalsView`)

`GET …/proposals` và các route `generate`, `drop`, `approve` đều trả:

- `proposals[]`: mỗi đề xuất là `AssetProposal` cộng `status_label`, `type_label` và `units[]` (các unit kế hoạch mà shot của đề xuất thuộc về, theo thứ tự shot).
  - `proposal_id`, `kind` (`asset` hoặc `state`), `status` (`pending`, `approved` hoặc `dropped`), `reason`.
  - Đề xuất `asset` có `name`, `concept_id`, `type`, `parent`, `tier`, `closest_view`, `views[]`, `related_asset_id`, `held_in[]` (`portrayal` khi đề xuất nằm trong mục chân dung), `states[]` và `created_asset_id` sau khi duyệt.
  - Đề xuất `state` có `asset_id`, `state_id`, `description` và `shots[]` (mỗi mục `{shot_id, state}`).
- `pending_count`: số đề xuất đang chờ.
- `storyboard_reopened`, `reopened_from`: duyệt đề xuất đã mở lại bước 11 mà chưa chốt lại; `reopened_from` là phiên bản storyboard bị mở lại.
- `detail_notes`: map `asset_id` → ghi chú của máy cho bước chi tiết của bước 11.

Duyệt một đề xuất chỉ ghi khi kế hoạch kiểm được với bước 11 hiện tại; sau khi duyệt, bước 11 phải chốt lại và manifest phải dựng lại.

## Route nội bộ

`GET /internal/v1/visual/{project_id}/asset-manifest`: trả thẳng tài liệu khoá mới nhất (`Content-Type: application/json`) cho bước sau. Lỗi theo bảng chung của visual-service: `404` khi chưa chốt.

Route này không đi qua api-gateway.

## Bảng mã lỗi

| HTTP | `code` | Khi nào |
|---|---|---|
| `400` | — | thân hỏng; số phiên bản sai |
| `404` | — | không có cảnh báo, đề xuất hoặc phiên bản; chưa chốt (route nội bộ) |
| `409` | `storyboard_not_locked` | bước 11 chưa chốt |
| `409` | `manifest_not_built` | chưa dựng manifest |
| `409` | `finding_blocking` | còn lỗi chặn; không chấp nhận được |
| `409` | `manifest_stale` | nguồn đã đổi hoặc bước 11 đã mở lại khi sinh đề xuất |
| `409` | `proposal_not_pending` | đề xuất đã được xét |
| `409` | `proposal_outdated` | bước 11 đã đổi, đề xuất không còn khớp |
| `409` | — | chưa đủ điều kiện chốt; không có thay đổi so với bản đã chốt |
| `502` | — | tuyến AI: model lỗi hoặc trả về không đọc được |
| `500` | — | lỗi không lường trước |
