# CR-149 · Bước 13 viết luôn tham số chuyển động, bước 16 chỉ kiểm và render — design (T3)

Trạng thái: **chờ Creator duyệt** · 2026-12-13 · nhánh `feature/cr-149-motion-params-at-step-13`

Đầu vào đã chốt:
- Yêu cầu: [`cr-149-motion-params-at-step-13.md`](../../inception/requirements/cr-149-motion-params-at-step-13.md) (FR-1…FR-6).
- Câu trả lời của Creator: [`cr-149-requirement-questions.md`](../../inception/requirements/cr-149-requirement-questions.md) (Q1–Q6).
- Lời prompt `motion_spec_beat` có tham số: task T1 (soạn riêng, Creator duyệt nguyên văn trước khi sửa seed). Không có mockup (Creator bỏ task mockup); màn 13, 16 làm theo §3.3, §7, §8.3, §8.4 và `docs/ux-ui-design-rules.md`.

Contract cập nhật: [`motion-spec-v1.md`](../../../docs/contracts/motion-spec-v1.md), [`animation-production-v1.md`](../../../docs/contracts/animation-production-v1.md). Quyết định: [ADR-0071](../../decisions/ADR-0071-motion-params-written-at-step-13.md).

**Có hai câu hỏi mở phải trả lời trước khi code (§12).** O1 chặn FR-6: rendering `timeline-check` hiện chỉ nhận file tài sản của bước 15, mà ở bước 13 bước 15 chưa chạy. Design dưới viết theo phương án đề xuất của O1.

## 1. Mục tiêu

- Lượt AI theo beat của bước 13 (`motion_spec_beat`), và lượt sửa một shot, viết trọn hành động: ý đồ, thời gian, `params` của từng action và chỗ đặt các tài sản mà khung chưa đặt (`extra_placements`) (Q1).
- Các luật dựng của bước 16 chạy ở bước 13, trước khi chốt, bằng đúng code của bước 16 (FR-3).
- Bước 16 nhận tham số từ motion-spec. Shot đủ tham số và không lỗi là `timeline_ready` ngay, không cần AI. AI bước 16 chỉ còn cho shot thiếu tham số hay có lỗi (Q2, Q4). Áp dụng AI không tự render (Q5).

## 2. Phụ thuộc và chồng lấn

Không có nhánh CR hay fix nào khác đang mở (2026-12-13), nên không phụ thuộc, không chồng lấn. CR này chạm visual-service (bước 13, 16), web-gui (màn 13, 16) và seed prompt `motion_spec_beat`. Nếu Creator chọn O1-A (đề xuất) thì chạm thêm rendering, ở route `timeline-check`.

## 3. Schema motion-spec `"1.1"` (FR-1)

### 3.1 Trường mới

| Nơi | Trường | Kiểu | Ai ghi | Luật |
|---|---|---|---|---|
| `shots[].actions[]` | `params` | object | AI / Creator | Đúng bảng tham số của bước 16 theo `type` và `part` (`ValidateTrackParams` trong `domain/animation_production.go`: cùng khoá, khoảng, mặc định). `{}` nghĩa là **chưa có tham số**. Mọi loại action đều cần ít nhất một khoá, nên `{}` không bao giờ là một bộ tham số hợp lệ |
| `shots[]` | `extra_placements` | mảng `{asset_id, position, angle, state}` | AI / Creator | Đúng luật bước 16 (`ValidateTimeline`): `asset_id` không trống; `position` thuộc từ vựng khung `ShotPositions`; `angle` trống hoặc thuộc `views` của tài sản; `state` trống hoặc thuộc `states` của tài sản. Ở bước 13, `views` và `states` lấy từ asset-manifest đang ghim (bước 12); ở bước 16 lấy từ asset-production. Tài sản không có trong `asset_refs` và vị trí đã có tài sản không phải lỗi hình dạng: máy kiểm báo |

- Kiểu `ExtraPlacement` chuyển từ `animation_production.go` sang file dùng chung `domain/shot_staging.go` (§5). `MotionShot` và `ShotTimeline` cùng dùng kiểu này.
- `MotionAction.Params map[string]any` (`json:"params"`). `MotionShot.ExtraPlacements []ExtraPlacement` (`json:"extra_placements"`).
- `MotionShot.Normalize` đổi `Params == nil` thành `{}` và `ExtraPlacements == nil` thành `[]`. Tài liệu không bao giờ chứa `null` ở hai chỗ này.

### 3.2 Đọc bản `"1.0"` (FR-1, Q4)

- `MotionSchemaVersion = "1.1"`. Bản nháp mới, và bản nháp mở lại từ một bản chốt `"1.0"` (`/unlock`), mang `"1.1"`.
- Dòng `locked` cũ không bị sửa, giữ `schema_version: "1.0"`. Đọc ra (route nội bộ, xuất file, bước 14–16) thì qua `Normalize`: mọi action có `params: {}`, mọi shot có `extra_placements: []`. Không chuyển đổi dữ liệu trong DB.
- Mọi bên đọc motion-spec đều ở visual-service và giải mã vào cùng struct Go. Bên đọc nào không dùng hai trường mới (bước 14 animatic, bước 15 asset-production, 17–21) thì không đổi.

### 3.3 Trường Creator ở bước 13 (FR-2)

- `MotionShotFields` thêm `extra_placements`. Đường dẫn Creator: `SH-001.extra_placements`. `PUT /shots/{shot}` nhận trường này.
- `params` nằm trong action, nên sửa `params` là sửa trường `actions` (đường dẫn `SH-001.actions`), như mọi thuộc tính khác của action. Lý do: action đã là đơn vị Creator sửa ở bước 13 (gửi cả danh sách), và lượt sửa một shot đã ghi đè được trường Creator. Không thêm đường dẫn riêng cho từng action ở bước 13.
- `PUT` kiểm `params` khác `{}` bằng `ValidateTrackParams`, và kiểm `extra_placements` theo §3.1. Sai thì trả `400` như mọi lỗi hình dạng. Luật nới của Q6 chỉ áp dụng cho reply của AI, không cho Creator.
- **Đổi loại hay bộ phận bỏ `params` (FR-2).** Trong `ApplyShotEdit`, xét mỗi action gửi lên có `action_id` đã có. Nếu `type` hay `part` khác bản đang lưu, và `params` gửi lên bằng đúng `params` đang lưu (Creator chỉ đổi loại hay bộ phận), thì `params` của action thành `{}`. Nếu Creator gửi `params` mới cùng lúc thì chúng được kiểm theo loại mới. Luật nằm ở server, nên web-gui hay client khác đều không giữ được tham số không còn hợp loại.
- `ChangedShotFields` so cả `params` (nằm trong `actions`) và `extra_placements`, nên lượt sửa một shot báo đúng `creator_replaced`.

### 3.4 Lỗi tham số của AI lưu ở đâu (Q6)

Bảng `motion_spec_versions` thêm cột `param_issues JSONB NOT NULL DEFAULT '{}'` (bootstrap `ADD COLUMN IF NOT EXISTS`). Dạng: `{"ACT-012": "to_scale = 12 ngoài khoảng [0,05; 8]"}`, với `action_id` → lý do AI viết sai.

- Ghi khi áp dụng một lượt AI (theo beat hoặc sửa một shot) có action bị bỏ `params` (§4).
- Mỗi lần ghi bản nháp, bỏ những mục có action không còn trong tài liệu hoặc đã có `params` khác `{}`.
- `/unlock` tạo bản nháp với `{}`, vì bản chốt không bao giờ có mục (MS-PARAMS mức lỗi chặn chốt).
- Không đặt lý do vào chính tài liệu: tài liệu chốt và hợp đồng `PUT` giữ sạch. Lý do chỉ cần cho bản nháp.

## 4. Đọc reply bước 13 (FR-2, Q6)

`ParseMotionReply` (`domain/motion_reply.go`):

- `motionReplyAction` thêm `Params json.RawMessage` (`json:"params"`). `motionReplyShot` thêm `ExtraPlacements []ExtraPlacement` (`json:"extra_placements"`). Vẫn giải mã chặt (`DisallowUnknownFields`) cho mọi khoá **ngoài** nội dung của `params`.
- Mỗi action có `params` đọc riêng: thiếu khoá `params`, `null`, không phải object JSON, `{}`, khoá lạ, sai kiểu, ngoài khoảng (`ValidateTrackParams` theo `type` và `part` của chính action đó) → action nhận `params: {}`, và lý do (chữ lỗi của `ValidateTrackParams`, hoặc "AI không ghi params" hay "params không phải object") vào `ParamIssues` của proposal. Reply **không** bị từ chối.
- Mọi lỗi khác vẫn từ chối cả reply (`502`, không ghi), như hiện nay. Đó là: khoá lạ ở mọi cấp ngoài `params`, có `action_id`, sai kiểu, `type`/`easing` ngoài danh sách, `extra_placements` sai hình dạng (thiếu `asset_id`, `position` ngoài từ vựng, `angle`/`state` không có ở tài sản theo asset-manifest đang ghim), tập `shot_id` sai.
- `type` sai thì cả reply đã bị từ chối, nên không có trường hợp kiểm `params` với một `type` không hợp lệ.
- `MotionProposal` thêm `ExtraPlacements` và `ParamIssues map[int]string` (chỉ số action → lý do). `MergeProposal` đổi khoá thành `action_id` mới sau khi cấp số.
- Ghép: `extra_placements` là một trường như các trường khác. Trường Creator thì giữ (lượt theo beat), lượt sửa một shot thì ghi đè. `params` đi theo `actions`: `actions` là trường Creator thì cả action lẫn `params` giữ nguyên.

## 5. Máy kiểm bước 13 dùng chung code bước 16 (FR-3)

### 5.1 Hàm dùng chung `domain/shot_staging.go`

Các luật dựng của bước 16 hiện nằm trên `shotScene` (`shotChecks`, `positionChecks`, `overlapChecks`, `outOfFrameChecks`, `stateSameChecks`, `startPositions`, `startState` trong `animation_production.go`). Chúng chuyển sang một kiểu trung lập, không biết bước nào gọi:

```go
// ShotStaging is one shot as the shot builder will stage it.
type ShotStaging struct {
    Shot            MotionShot            // actions, durations
    Layout          ShotLayout            // ShotFrameLayout of the storyboard frame
    Kinds           map[string]string     // asset kind (backdrop …) from the storyboard assets
    Refs            []AssetRef            // asset_refs of the storyboard shot
    States          map[string][]string   // state ids per asset (manifest at 13, asset-production at 16)
    Params          func(actionID string) map[string]any // nil = no params
    ExtraPlacements []ExtraPlacement
}

type StagingRule string // overlap, unsupported_backdrop, unsupported_part_state, placement,
                        // position_taken, not_in_shot, out_of_frame, state_same

type StagingFinding struct {
    Rule     StagingRule
    Level    string // error | warning, the same for both steps
    ActionID string
    Facts    StagingFacts // asset, other asset, part, position, x, y, from–to seconds, state, first action
}

func StagingFindings(st ShotStaging) []StagingFinding
```

- Mỗi bước đổi `StagingFinding` thành mục máy kiểm của mình (mã, chữ). Bước 16: `animationStagingCheck` → `AN-*`, giữ nguyên chữ của hợp đồng bước 16. Bước 13: `motionStagingCheck` → `MS-*` (§5.2). Logic luật chỉ có một bản; chữ là việc của từng bước, vì cách sửa khác nhau ("Sửa action ở bước 13" so với "Đổi đích hoặc bỏ hành động").
- Mức lỗi hay cảnh báo nằm trong `StagingFinding`, nên hai bước luôn cùng mức (FR-3).
- `ValidateTrackParams` và `ValidateTimeline` giữ nguyên chỗ, bước 13 gọi thẳng. Bước 13 dựng một `ShotTimeline` từ `params` của action và `extra_placements` của shot, rồi gọi `ValidateTimeline(shot, tl, manifestViews, manifestStates)` khi `PUT`.
- Test của bước 16 (`animation_production_test.go`) phải xanh mà không sửa kỳ vọng. Đó là bằng chứng việc tách hàm không đổi hành vi bước 16.

### 5.2 Mục máy kiểm mới của bước 13

Mục máy kiểm bước 13 giữ dạng `{code, level, shot_id, beat_id, unit_id, text}`. Các luật chỉ chạy trên shot đã viết (như các luật hiện có).

| Mã | Mức | Luật (cùng luật bước 16) | Chạy khi |
|---|---|---|---|
| `MS-PARAMS` | lỗi | action có mục trong `param_issues` (AI viết sai, Q6) | mọi shot đã viết |
| `MS-PARAMS` | cảnh báo | action của shot không tĩnh có `params: {}` mà không có mục trong `param_issues` (Creator thêm tay, đổi loại hay bộ phận, bản mở lại từ `"1.0"`): bước 16 sẽ cần AI hoặc Creator điền (Q4). **Xem O2** | mọi shot đã viết |
| `MS-UNSUPPORTED` | lỗi | = `AN-UNSUPPORTED`: action trên nền (backdrop); `state_change` trên bộ phận | mọi shot đã viết |
| `MS-OVERLAP` | lỗi | = `AN-OVERLAP`: hai action đổi cùng thuộc tính của cùng (tài sản, bộ phận) trong thời gian chồng nhau | mọi shot đã viết |
| `MS-STATE-SAME` | cảnh báo | = `AN-STATE-SAME`; trạng thái đầu lấy từ khung, `extra_placements`, `asset_refs`, rồi trạng thái đầu ở asset-manifest | mọi shot đã viết |
| `MS-PLACEMENT` | lỗi | = `AN-PLACEMENT`: đích của action có trong khung hoặc trong `extra_placements` | shot mà mọi action đã có `params` |
| `MS-POSITION-TAKEN` | lỗi | = `AN-POSITION-TAKEN`: vị trí đặt thêm còn trống; tài sản đặt thêm có trong `asset_refs` | shot mà mọi action đã có `params` |
| `MS-OUT-OF-FRAME` | cảnh báo | = `AN-OUT-OF-FRAME`: tâm tài sản sau `translate` nằm trong sân khấu (trừ đích `off_*`) | shot mà mọi action đã có `params` |

Ba luật cuối chỉ chạy trên shot đủ tham số. Shot thiếu tham số (dự án cũ mở lại) chưa có `extra_placements` của bước 13, nên báo `MS-PLACEMENT` lúc đó sẽ chặn chốt mọi dự án cũ, trái Q4. Shot đó đi bước 16 như hiện nay và bước 16 báo `AN-PLACEMENT`.

`AN-EXTRA-PLACEMENT` (cảnh báo, báo mỗi tài sản đặt thêm) không có bản ở bước 13: ở bước 13 chỗ đặt thêm do chính AI hay Creator viết và hiện ngay trên màn. Bước 16 vẫn báo như cũ.

Các mã hiện có (`MS-ASSET-REF`, `MS-ASSET-PART`, `MS-ASSET-STATE`, `MS-TIME-RANGE`…) không đổi.

### 5.3 Lượt sửa một shot

`POST /shots/{shot}/fix` chạy khi shot có mục mức `error`. Vì vậy `MS-PARAMS` lỗi (Q6) và các lỗi dựng mới mở được lượt sửa. Prompt sửa (do server ghép) liệt kê các mục đó như các lỗi hiện có. Reply của lượt sửa đọc theo §4 và trả cả `params` lẫn `extra_placements` (FR-2).

## 6. Prompt `motion_spec_beat` (FR-2)

Lời chính xác là việc của T1 (Creator duyệt nguyên văn trước khi sửa seed, theo bộ nhớ "Review system prompt before edit"). Design chỉ chốt những gì code cung cấp:

- Biến mới, cùng hàm đã sinh chữ cho `shot_timeline` (`shot_timeline_vocabulary.go`), không viết lại: `{{stage}}` = `TimelineStageText()`, `{{positions}}` = `TimelinePositionsText()`, `{{param_table}}` = `TimelineParamTableText()`. Prompt, bộ đọc và bộ dựng vì vậy không lệch nhau.
- `{{shots}}` thêm, cho mỗi shot, các vị trí còn trống của khung (từ vựng `ShotPositions` trừ vị trí của chủ thể và vật chính).
- `{{prev_shot}}` thêm `params` cuối của shot liền trước, như `previous_shot` của `shot_timeline`.
- Phần ĐẦU RA: mỗi action có khoá `params`, mỗi shot có `extra_placements`. Tên trường đúng như §3.1 (`actions[].params`, `shots[].extra_placements {asset_id, position, angle, state}`).
- Seed đổi lời qua seeder của visual-service (owner `visual`). Rebuild visual-service trong cùng lượt, và kiểm không có prompt Creator nào đang đè lên seed (bộ nhớ "Re-seed DB after prompt seed edits").

## 7. Ảnh khung cuối khi xem trước ở bước 13 (FR-6, Q3)

### 7.1 Dựng payload bằng code chung

`BuildShotScene` (`domain/shot_render.go`) tách hai phần:

- `buildShotStage(motionShot, frame DocumentShot, storyboardAssets, concept, kit, timeline)` dựng `ShotScene` trừ `assets`: khung (`ShotFrameLayout`, màu như `BuildFrameSpec`), placement đặt thêm, nhãn và track. Bước 13 và 16 dùng chung phần này.
- Danh sách `assets` là phần khác nhau. Bước 16 giữ `shotAssetFiles` (file bước 15 đã chốt). Bước 13 dùng code tài sản hiện tại của bước 11 (§7.3, O1).

Ở bước 13, timeline là `params` của action và `extra_placements` của shot trong **bản xem trước** (chưa lưu).

### 7.2 Luồng xem trước

Lượt theo beat và lượt sửa một shot, khi dừng ở xem trước:

1. Ghép reply vào bản sao của bản nháp như hiện nay. Chạy máy kiểm.
2. Với mỗi shot trong `shots` của bản xem trước, theo thứ tự (gọi tuần tự, không song song, vì bộ dựng ảnh dùng chung hàng với vẽ tài sản và khung storyboard):
   - shot có action thiếu `params` → `render_errors: [{code:"params_missing", action_id, text}]` do visual-service ghi, không gọi rendering;
   - dự án chưa có kit tham chiếu → `render_errors: [{code:"kit_missing", action_id:"", text}]`, không gọi rendering;
   - còn lại: gọi rendering `POST /internal/v1/projects/{id}/animation/timeline-check` với `still_at_seconds = duration_seconds` (khung cuối; shot tĩnh cũng dựng, ảnh là khung). `errors[]` rỗng và có ảnh → `still_png_base64`. `errors[]` khác rỗng → `render_errors` đúng như rendering trả, không có khoá `still_png_base64`.
3. Rendering không trả lời, trả mã khác `200`, hay không lỗi mà ảnh rỗng → cả lượt trả `502` với lời rõ ("rendering không dựng được ảnh khung cuối của {shot}: …"). Không có bản xem trước, không ảnh giả, không bỏ qua shot. Cách này giống bước 16. Đánh đổi: reply AI của beat không dùng được trong lượt đó; Creator chạy lại khi rendering đã lên.
4. Xem trước trả thêm `stills: [{shot_id, still_png_base64}]` hoặc `[{shot_id, render_errors}]`, mỗi shot của `shots` một mục, đúng thứ tự.
5. **Áp dụng không dựng lại ảnh** và không gọi `timeline-check`. Ảnh chỉ để xem, không lưu ở đâu.

`render_errors` không chặn áp dụng. Lỗi dựng nào máy kiểm thấy được thì đã hiện ở máy kiểm. Lỗi chỉ bộ dựng thấy (ví dụ `part_missing`: code tài sản không có `<Part name>`) chỉ hiện trong xem trước, và sẽ hiện lại ở bước 16.

### 7.3 Tài sản của ảnh xem trước bước 13 (O1)

Rendering `timeline-check` hiện chỉ nhận `assets[].file_path` dưới `/shared/{id}/asset-production/` (`asset_file_inside_project`, `domain/shot_timeline.py`). Ở bước 13, bước 15 chưa chạy nên những file này chưa có. Yêu cầu ghi "rendering không đổi", và điều đó trái với Q3. **Phương án đề xuất (O1-A):** `timeline-check` nhận thêm một dạng mục tài sản `{asset_id, name, version: 0, source: "storyboard"}`, không có `file_path`. Rendering đọc code tài sản hiện tại của bước 11 từ hồ sơ `project_assets` của chính nó, như khi vẽ khung storyboard. Chỉ `timeline-check` nhận dạng này. `render_shot` vẫn chỉ nhận file bước 15. Payload còn lại, bộ dựng và lệnh `render_shot` không đổi. Hợp đồng đã viết theo O1-A. Nếu Creator chọn khác thì sửa §7 và hai hợp đồng trước khi code.

## 8. Bước 16 nhận tham số từ motion-spec (FR-4, FR-5, Q2, Q4, Q5)

### 8.1 Làm mới input

`Refresh` (tạo v1, hoặc làm mới bản nháp) dựng dòng `shot_production` bằng `shotRowsFor`, thêm phần chép từ motion-spec đã ghim:

- Mỗi action có `params` khác `{}` ở motion-spec: track của action nhận đúng `params` đó, **trừ khi** `ACT-x.params` là trường Creator của dòng bước 16. Track đó thì giữ (Q2: sửa tại chỗ ở bước 16 không bị ghi đè). Params AI bước 16 đã viết cho action này bị thay bằng bản bước 13.
- Action có `params: {}` ở motion-spec: track giữ nguyên (AI hay Creator bước 16 đã viết, hoặc chưa có). Đây là đường cũ của Q4.
- `extra_placements`: là trường Creator của bước 16 thì giữ. Không thì, nếu shot motion-spec "viết ở bước 13" (có ít nhất một action có `params`, hoặc `extra_placements` khác rỗng), dòng nhận đúng `extra_placements` của motion-spec. Ngược lại giữ của dòng (dự án cũ: AI bước 16 đã đặt).
- Dòng mà timeline **toàn bộ** đến từ motion-spec (mọi action có `params` từ motion-spec, không trường Creator, `extra_placements` từ motion-spec) nhận `input_hash` hiện tại và `written_at = now`. Shot không lỗi vì vậy là `timeline_ready` ngay, không cần lượt AI và không `AN-TIMELINE-STALE`. Dòng còn tham số của Creator hay AI bước 16 giữ `input_hash` cũ, nên đổi ở bước 13 vẫn báo `AN-TIMELINE-STALE` cho Creator xem lại phần mình sửa.
- Giá trị chép không bị kiểm lại khi làm mới. Máy kiểm bước 16 chạy trên chúng. Trạng thái không có ở asset-production thì rendering báo `params_invalid` lúc kiểm hay render.

### 8.2 `input_hash`

Phần "action ở bước 13" của `ShotInputHash` thêm `params` của từng action (`omitempty`) và `extra_placements` của shot (chỉ khi khác rỗng). `params` rỗng và `extra_placements` rỗng thì không có trong JSON được băm. Vì vậy hash của mọi shot dự án cũ **không đổi** khi triển khai, và không shot cũ nào bỗng thành `AN-TIMELINE-STALE`. Đổi tham số ở bước 13 làm phần "action ở bước 13" khác, như FR-4 yêu cầu. `render_hash` không đổi cách tính.

### 8.3 Nguồn tham số trên màn

`GET /` thêm cho mỗi shot `param_sources: {"ACT-001": "motion_spec" | "creator" | "ai"}` (chỉ action đã có tham số) và `extra_placements_source` ∈ `motion_spec`, `creator`, `ai`, `""` (rỗng khi không có chỗ đặt thêm). Cách tính, không lưu thêm cột:

- `creator`: đường dẫn là trường Creator của dòng;
- `motion_spec`: bằng đúng giá trị ở motion-spec đã ghim (`reflect.DeepEqual`);
- `ai`: còn lại.

Màn hiện nhãn «từ bước 13» cho `motion_spec` (Q2).

### 8.4 AI bước 16 chỉ cho shot thiếu tham số hay có lỗi (Q2, Q4)

- `POST /shots/{shot}/generate` trả `409 shot_has_no_errors` khi mọi action của shot đã có tham số và shot không có mục `error` nào ngoài `AN-NOT-RENDERED`. Hàng đợi web-gui chỉ còn phạm vi "shot thiếu tham số hoặc có lỗi".
- Giữ khi AI viết: trường Creator luôn giữ như hiện nay. Thêm vào đó, nếu shot không có lỗi nào ngoài `AN-PARAMS`/`AN-NOT-RENDERED` (lượt chỉ để điền chỗ thiếu), tham số nguồn `motion_spec` cũng được giữ. Xem trước trả thêm `motion_kept[]` (đường dẫn `ACT-x.params`, `extra_placements`). Biến `{{creator_fields}}` của prompt `shot_timeline` liệt kê cả các đường dẫn này, nên không đổi lời seed. Shot có lỗi khác thì AI được viết lại cả tham số từ bước 13.
- **Áp dụng không render (Q5, FR-5).** Bỏ `renderAfterApply`. Áp dụng chỉ ghi timeline và `input_hash`. Hợp đồng bỏ các lỗi `502` gắn với việc gửi orchestrator trong route `generate`. Render chỉ bắt đầu bằng `POST /render` (nút «Render N shot» đã có). Web-gui chọn các shot `timeline_ready` không có mục chặn render và không có bản render khớp.
- Xem trước bước 16 vẫn dựng ảnh khung cuối bằng `timeline-check`, như hiện nay.

### 8.5 Dự án cũ (Q4)

Motion-spec `"1.0"` (hay action `params: {}`) đi đường cũ: refresh không chép gì, `AN-PARAMS` như cũ, AI bước 16 điền theo shot. Không chuyển đổi dữ liệu. Dự án 335da643 chạy tiếp ở bước 16 mà không phải mở lại bước 13.

## 9. Ảnh hưởng theo file (cho T4–T8)

| Task | Nơi | Việc |
|---|---|---|
| T4 | `domain/motion_spec.go`, `motion_reply.go`, `motion_checks.go`, `shot_staging.go` (mới), `animation_production.go` | schema 1.1, `Normalize`, `ApplyShotEdit` (bỏ `params` khi đổi loại hay bộ phận), `ParseMotionReply` theo Q6, `ParamIssues`, tách `StagingFindings`, mã MS mới |
| T5 | `application/motion_spec_ai.go`, `motion_spec_shot_fix.go`, `motion_spec_desk.go`, `motion_spec_prompt.go`, `domain/motion_prompt_seeds.go`, `domain/shot_render.go`, `adapters/postgres` (cột `param_issues`) | biến prompt, seed (lời của T1 đã duyệt), `stills` trong xem trước, `PUT` kiểm tham số |
| T6 | `application/animation_production_desk.go`, `animation_production_ai.go`, `domain/animation_production.go` (`ShotInputHash`) | chép tham số khi refresh, `param_sources`, `409 shot_has_no_errors`, `motion_kept`, bỏ render sau áp dụng |
| T7, T8 | web-gui màn 13, 16 | bước 13: sửa `params` từng action, `extra_placements`, mục MS mới, `stills` trong xem trước; bước 16: nhãn nguồn (`param_sources`), sửa tại chỗ, nút AI chỉ cho shot thiếu/lỗi, «Render N shot» |
| **chưa có task** | rendering `timeline-check` | chỉ khi O1-A: nhận `source: "storyboard"`. Plan `tasks.html` chưa có task này |

## 10. Truy vết

| Yêu cầu | Mục |
|---|---|
| FR-1 `params`, `extra_placements`, schema 1.1, đọc 1.0 | §3.1, §3.2 |
| FR-2 prompt trả tham số; lượt sửa một shot; sửa tay là trường Creator; đổi loại/bộ phận bỏ `params` | §6, §4, §5.3, §3.3 |
| FR-3 kiểm bằng `ValidateTrackParams`/`ValidateTimeline`; luật dựng của bước 16 thành mục máy kiểm bước 13, cùng mức | §3.3, §5.1, §5.2 |
| FR-4 bước 16 nhận tham số; `timeline_ready` không cần AI; `input_hash`/`AN-TIMELINE-STALE`; vai `shot_timeline` còn | §8.1, §8.2, §8.4 |
| FR-5 áp dụng chỉ lưu; render bằng nút | §8.4 |
| FR-6 ảnh khung cuối khi xem trước; lỗi bộ dựng thay ảnh | §7 (O1) |
| Q1 gộp vào bước 13 | §4, §6 |
| Q2 sửa tại chỗ ở bước 16, nhãn «từ bước 13», AI bước 16 chỉ sửa lỗi/điền thiếu | §8.1, §8.3, §8.4 |
| Q3 ảnh khung cuối bằng `timeline-check`, không ghi gì | §7 (O1) |
| Q4 dự án cũ giữ cách cũ | §3.2, §5.2 (MS-PARAMS cảnh báo, luật đặt chỉ trên shot đủ tham số), §8.1, §8.2, §8.5 |
| Q5 render chỉ từ nút | §8.4 |
| Q6 `params` sai chỉ bỏ tham số của action, máy kiểm báo lỗi kèm lý do, chặn chốt | §3.4, §4, §5.2 |

## 11. Kiểm thử (cho T4–T6, T9)

- Domain: đọc reply có `params` sai (khoá lạ, ngoài khoảng, sai kiểu, thiếu, không phải object): reply nhận, action `params: {}`, có lý do. Khoá lạ ngoài `params` hay `extra_placements` sai: từ chối. Bản `"1.0"` đọc ra `params: {}`, `extra_placements: []`. Đổi `type`/`part` bỏ `params`. Mỗi mã MS mới có test riêng. `ShotInputHash` của shot không tham số bằng đúng giá trị trước khi đổi (ghim bằng hằng trong test). Test bước 16 hiện có xanh không sửa kỳ vọng.
- Ứng dụng: xem trước bước 13 có `stills` (rendering giả trong test, theo bộ nhớ "Tests fake the AI"). Rendering lỗi thì `502`. Áp dụng không gọi rendering. Refresh bước 16 chép tham số, giữ trường Creator, giữ tham số AI của action `{}`. `generate` trên shot đủ và không lỗi thì `409`. Áp dụng không gửi render.
- Smoke (T9): dọn dữ liệu test theo CLAUDE.md.

## 12. Câu hỏi mở cho Creator

- **O1 (chặn FR-6).** Ở bước 13, file tài sản bước 15 chưa có, nên `timeline-check` hiện không dựng được ảnh. Chọn:
  - **A (đề xuất):** sửa nhỏ rendering, để `timeline-check` nhận mục tài sản `source: "storyboard"` và đọc code bước 11 hiện tại. `render_shot` không đổi. Cần thêm một task rendering vào plan.
  - **B:** bỏ ảnh ở bước 13 (Q3 = A cũ), chỉ máy kiểm.
  - **C:** chỉ có ảnh khi dự án đã có bản chốt bước 15 (dự án mới không có ảnh ở lượt đầu).
- **O2.** Action thiếu tham số mà không do AI viết sai (Creator thêm tay, đổi loại, dự án cũ mở lại bước 13) là **cảnh báo** `MS-PARAMS` (đề xuất, để không ép dự án cũ điền lại cả 13). Nếu Creator muốn mọi action ở bản 1.1 phải có tham số trước khi chốt, thì đổi thành lỗi. Khi đó mở lại bước 13 ở dự án cũ phải điền mọi shot.

**Creator chốt ngày 14/12/2026:** O1 = **A** (`timeline-check` nhận tài sản `source: "storyboard"`, vẽ từ code bước 11 hiện tại; `render_shot` không đổi; thêm task rendering T10 trước T5). O2 = **cảnh báo**. Nháp prompt T1 được duyệt cùng các đề xuất Q1–Q6 của nháp.
