# asset-manifest v1 (visual-service)

Hợp đồng của bước 12 "Thiết kế tài nguyên" (asset manifest) ở visual-service. Gồm tài liệu khoá `asset-manifest.json` (schema `"1.1"`), các route công khai (api-gateway → visual-service, tiền tố `/v1/projects/{id}/asset-manifest`), và route nội bộ đọc bản khoá. Mã: `services/visual-service/` (`internal/domain/asset_manifest.go`, `internal/domain/asset_proposal.go`, `internal/application/asset_manifest_desk.go`, `internal/application/asset_proposal_desk.go`, `internal/adapters/http/asset_manifest.go`, `internal/adapters/http/asset_proposals.go`). Gateway: `services/api-gateway/src/routes/visualAssetManifest.js`. Mã kiểm code tài sản của rendering: [`storyboard-v1.md`](storyboard-v1.md), mục Tài sản.

Thân JSON; lỗi `{"error":"<thông báo>","code":"<mã>"}`, `code` có thể vắng. Các route đọc bản chốt của bước 8, 9 và 11 qua visual-service.

## Tài liệu khoá (`asset-manifest.json`, schema `"1.1"`)

Đầu tài liệu:

| Trường | Kiểu | Ý nghĩa |
|---|---|---|
| `schema_version` | chuỗi | `"1.1"` cho bản chốt mới (hằng `ManifestSchemaVersion`); bản chốt cũ là `"1.0"` |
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
| `views` | mảng chuỗi | các góc nhìn của tài sản; góc đầu là góc chính |
| `appearance` | chuỗi | hình dáng để vẽ; `""` khi chưa có |
| `scale` | object `{ref, ratio}` | cỡ tương đối: `ref` là `asset_id` của tài sản so sánh, `ratio` là chiều cao tài sản này chia chiều cao của `ref`; `{"ref":"","ratio":0}` = không so |
| `anchor` | chuỗi | điểm đặt của cả hình: `bottom_center`, `center`, `top_center`, `left_center`, `right_center`; `""` khi chưa có |
| `facing` | chuỗi | hướng mặt ở góc đầu của `views`: `left`, `right`, `viewer`, `none`; `""` khi chưa có |
| `content` | mảng `{slot, text}` | chữ cố định trên hình (nhóm `infographic`, `interface`); mỗi `slot` là một Part cùng tên; `[]` ở tài sản khác |
| `backdrop_layout` | object hoặc `null` | chỉ phông nền: `{layers:[{layer, description}], horizon, free_zones}`; `layers` theo thứ tự xa → gần, `horizon` ∈ `high`, `middle`, `low`, `none`, `free_zones` là vị trí lưới 3×3 để trống cho tài sản khác |
| `parts` | mảng `{name, pivot}` | bộ phận cử động và điểm xoay (`pivot`) |
| `states` | mảng `{state_id, description, views, used_by_shots}` | trạng thái; `views` là các góc mà trạng thái được vẽ (tường minh; trạng thái đầu có mọi góc); `used_by_shots` là các shot dùng trạng thái này |
| `used_by` | mảng `{shot_id, unit_id, state}` | shot nào dùng tài sản, ở trạng thái nào (`state` trống = trạng thái đầu) |
| `render` | object `{format, code_version, status}` | `format` là `"tsx-kit"`; `code_version` là số phiên bản code vẽ; `status` là `ok`, `has_errors`, `not_drawn` hoặc `missing` (chưa có tài sản rendering) |

Đọc bản `"1.0"`: các trường `views`, `appearance`, `scale`, `anchor`, `facing`, `content`, `backdrop_layout` thiếu đọc thành rỗng (`[]`, `""`, `{"ref":"","ratio":0}`, `null`); trạng thái không có `views` có ở mọi góc của tài sản.

Ví dụ rút gọn:

```json
{
  "schema_version": "1.1",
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
    "views": ["front", "side"], "appearance": "…",
    "scale": {"ref": "AST-HAND-001", "ratio": 3.5}, "anchor": "center", "facing": "none",
    "content": [], "backdrop_layout": null,
    "parts": [{"name": "ring", "pivot": "center"}],
    "states": [{"state_id": "dim", "description": "…", "views": ["front", "side"], "used_by_shots": ["SH-001"]}],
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
| `assets[]` | tài sản của bản nháp: trường của `assets[]` ở trên, cộng `code` (kết quả kiểm code của rendering: `{asset_id, status, parts:{found,required}, states:{found,required}, pairs:{found,required}, pairs_missing[{view,state}], layers_missing[], errors[]}`, hoặc `null`) và `findings[]` |
| `findings[]` | cảnh báo và lỗi chặn, mỗi mục `{id, check, level, asset_id, text, label, accepted, why}`; `level` là `blocking` hoặc `warning`; `check` là `code_incomplete`, `drawing_not_approved`, `shot_state_missing`, `state_unused`, `asset_unused`, `ref_missing`, `no_type_or_states`, `spec_missing`, `scale_not_comparable`, `outside_free_zone`, `parts_mismatch` hoặc `view_state_missing` (xem "Máy kiểm" dưới) |
| `blocking_count`, `warning_count`, `accepted_count` | số đếm |
| `blockers[]` | lý do chưa thể chốt |
| `can_lock` | có chốt được không |
| `versions[]` | các bản đã chốt (xem `GET …/versions/{n}`) |
| `locked_version` | bản đã chốt mới nhất (`0` nếu chưa có) |

## Máy kiểm

Mức `blocking` chặn chốt và phải sửa ở bước 11. Mức `warning` được chấp nhận kèm lý do.

| `check` | Mức | Khi nào |
|---|---|---|
| `drawing_not_approved` | blocking | hình chưa vẽ hay chưa duyệt |
| `code_incomplete` | blocking | code thiếu bộ phận (gồm `slot` của `content`) hay nhánh trạng thái, hoặc có lỗi luật vẽ |
| `no_type_or_states` | warning | tài sản chưa có loại (và trạng thái) |
| `asset_unused`, `state_unused` | warning | không shot nào dùng tài sản / trạng thái |
| `ref_missing` | warning | tài sản cha hay mục quy tắc không có thật |
| `shot_state_missing` | warning | shot cần trạng thái chưa có, hoặc ghi chú về trạng thái |
| `spec_missing` | warning | thiếu `appearance` (khi đã có chi tiết), `anchor`, `facing`, `content` (nhóm `infographic`/`interface` mà rỗng) hay `backdrop_layout` (phông nền mà `null`); một mục cho mỗi tài sản, nêu các trường thiếu |
| `scale_not_comparable` | warning | tài sản có thao tác với `target` T mà `scale.ref` không phải T, cũng không trùng `scale.ref` (khác `""`) của T |
| `outside_free_zone` | warning | shot có phông nền với `free_zones` khác rỗng mà vị trí `subject` hay `main_object` ngoài `free_zones`; khung chia đôi (`split_left`, `split_right`) được miễn; một mục cho mỗi shot |
| `parts_mismatch` | warning | `slot` của `content` hay `layer` của `backdrop_layout` không có mục `parts` cùng tên; `layer` ngoài `sky`, `far`, `mid`, `near` (bộ vẽ nền chỉ tách bốn lớp này); lớp có trong `layers_missing` của kiểm code |
| `view_state_missing` | warning | shot dùng `state` ở một góc mà trạng thái đó không có trong `views` của nó (góc: `subject_angle` với subject, `main_object_angle` với main_object, góc đầu của tài sản với tài sản khác; trống = góc đầu), hoặc code thiếu một ô được khai (`pairs_missing`) |

Thiếu các trường mô tả (`spec_missing`) không bao giờ chặn chốt, ở mọi dự án ([ADR-0070](../../aidlc-docs/decisions/ADR-0070-asset-spec-appearance-scale-anchor-content-view-states.md)).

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
