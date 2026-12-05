# CR-137 · Bước 13 Thiết kế chuyển động (motion-spec) — design (T2)

Trạng thái: **bản nháp, chờ Creator duyệt** · 2026-12-05 · nhánh `feature/cr-137-motion-planning`
Mockup đã chốt: `flow-21-steps-ui-mockup.html`, màn bước 13 (hàm `s13`, dữ liệu `BEATS`, modal "Sửa chuyển động"). Contract: [`docs/contracts/motion-spec-v1.md`](../../../docs/contracts/motion-spec-v1.md).

## 1. Mục tiêu

Bước 13 biến storyboard đã chốt thành kế hoạch chuyển động theo từng shot, đủ để bước 14 dựng animatic và bước 16 viết code Remotion:

- trạng thái đầu và cuối của shot;
- hành động theo thời gian (tài sản, bộ phận, loại, từ giây, đến giây, easing);
- mốc đồng bộ với lời đọc;
- chuyển cảnh sang shot kế tiếp, shot tĩnh, ràng buộc và rủi ro;
- thời lượng shot, ước từ lời đọc.

Luồng trên màn hình theo mockup: khối 1 Input (5 input, phiên bản, đã chốt / thiếu / đã đổi) → khối 2 Chuyển động theo beat (nút chạy AI theo hàng đợi, mỗi beat xem trước rồi áp dụng, "Làm lại kèm ghi chú", timeline shot, nút "Sửa" mở modal) → khối 3 Máy kiểm → khối 4 Chốt (tải `motion-spec.json`, chốt, mở khoá, sang bước 14).

Output: `motion-spec.json`, lưu ở visual-service.

## 2. Phụ thuộc

- **CR-133b (bước 12, asset-manifest): đã giao trên `main`.** Bước 13 đọc `asset_manifest_versions` (parts, states, used_by) để kiểm `MS-ASSET-REF`, `MS-ASSET-PART`, `MS-ASSET-STATE`. Không có bản chốt manifest thì bước 13 không chạy (`409 inputs_missing`).
- **CR-138 (luồng 21 bước): đã giao trên `main`** (ADR-0059). Bước 13 hiện là trang "chưa phát triển"; T6 gắn màn mới vào `FLOW_VIEW` bước 13.
- **Không có thay thế màn cũ.** Theo ADR-0059, mỗi CR con ghi việc dùng lại hay xoá phần cũ: CR-137 không thay màn cũ nào và không xoá gì. `EstimateNarrationDuration` của orchestrator và authoring (140/150 wpm theo ngôn ngữ) **không dùng** ở đây, xem §9.
- **Kiểm chồng lấn (2026-12-05):** `git worktree list` chỉ có `main` và nhánh này; không có nhánh CR/fix nào chưa merge. Không có chồng lấn file, bảng hay contract với CR đang mở.
- **Bước sau phụ thuộc vào đây:** CR-139 (animatic), CR-140, CR-141, CR-142, CR-143 đọc `motion-spec.json` (xem §12).

## 3. Mẫu của Creator

Creator đưa mẫu JSON (05/12/2026). Schema giữ đúng tên trường và cấu trúc của mẫu: `schema_version`, `project_id`, `document_id`, `status` (`in_review` ở bản nháp), `shots[]` với `shot_id`, `is_static`, `duration_seconds`, `start_state`/`end_state` dạng object phẳng khoá → giá trị, `actions[]` (`action_id`, `target_asset_id`, `type`, `description`, `start_time_seconds`, `end_time_seconds`, `easing`), `narration_sync[]` (`script_ref`, `sync_point_seconds`, `purpose`), `transition_out` (`type`, `target_shot_id`), `technical_risks[]`.

Mở rộng ngoài mẫu (contract ghi rõ "mở rộng"): đầu tài liệu `version`, `locked_at`, `source_versions`, `timing`, `review`; shot `beat_id`, `unit_id`, `frame_path`, `script_refs` (máy chép từ storyboard); action `part`, `to_state`; `transition_out.duration_seconds`, `transition_out.sequence_ref`. `script_ref` dùng mã câu thật `b1.2` (`SC-001` của mẫu là dữ liệu minh hoạ).

## 4. Input & phiên bản

| # | Input | Bước | Chủ | Đọc thế nào |
|---|---|---|---|---|
| 1 | `storyboard.json` | 11 | rendering (bản chốt), visual-service đọc qua `GET /internal/v1/visual/{id}/storyboard` | HTTP (rendering) |
| 2 | `asset-manifest.json` | 12 | visual-service | cùng DB |
| 3 | `visual-concept.json` | 8 | visual-service | cùng DB |
| 4 | `visual-sequence.json` | 10 | visual-service | cùng DB |
| 5 | `script-final.json` | 7 | authoring-service | HTTP `script-versions/latest` |

Thêm một input ẩn: kế hoạch hình bước 9, **đúng bản** mà chuỗi hình ghi trong `source_versions.visual_plan`. Nó chỉ dùng để lấy `planned_s` của unit (§9), nên không có ô riêng ở khối Input (mockup có 5 ô); nó vẫn được ghi trong `input_refs.visual_plan` và `source_versions`.

**`input_refs`** (cột JSONB của bản nháp):

```json
{ "storyboard": 3, "asset_manifest": 2, "visual_concept": 1, "visual_sequence": 2, "script": 4, "visual_plan": 2,
  "beats": { "b1": {"hash": "…", "written_at": "…"}, "b2": {"hash": "…", "written_at": "…"} } }
```

**Phát hiện input đã đổi** (tính mỗi lần đọc toàn màn, không tự xoá gì):

- **Cấp input** (chip "có v{n}" của mockup): `input_refs.<input>` khác số bản chốt mới nhất → `state: stale`. Khi đó chạy AI và chốt bị chặn (`inputs_outdated`); sửa tay vẫn làm được. Nút "Dùng v{n}" mở modal "Dùng bản input mới?" (đọc `GET /inputs/impact`: shot thêm, bỏ, đổi thời lượng ước, beat bị ảnh hưởng) rồi gọi `POST /inputs/refresh`.
- **Cấp beat**: `beats.{b}.hash` là hash của mọi thứ beat đó đọc: shot của beat ở storyboard (không tính `frame_path`), tài sản các shot dùng ở manifest (parts, states), các câu của beat, item chuỗi hình của các unit trong beat và unit đầu beat sau, `pace` của beat, `planned_s` các unit. Sau refresh, beat có hash khác → `stale` (lỗi `MS-BEAT-STALE`). Gỡ bằng "Làm lại kèm ghi chú" (chạy lại AI) hoặc `POST /beats/{b}/confirm` (Creator xác nhận vẫn hợp), giống bước 10.
- **Refresh** ghim mọi input vào bản mới nhất, thêm shot mới của storyboard (rỗng, chờ AI), bỏ shot không còn, giữ nguyên mọi trường Creator đã sửa.
- **Thiếu input** (`state: missing`): bước không chạy được; notice "Chưa chạy được: {input} chưa chốt ở bước {n}" kèm nút "Mở bước {n}".

## 5. Schema motion-spec v1

Đầy đủ trong contract. Tóm tắt (đánh dấu * là mở rộng):

```text
motion-spec.json
├─ schema_version "1.0", project_id, document_id "motion-spec-v{n}", status in_review|locked
├─ *version, *locked_at, *source_versions, *review
├─ *timing {total_duration_seconds, total_planned_seconds, units[{unit_id, beat_id, shot_ids, narration_min_s, planned_s, duration_seconds}]}
└─ shots[] (thứ tự storyboard)
    ├─ shot_id, *beat_id, *unit_id, *frame_path, *script_refs        ← máy
    ├─ is_static, duration_seconds                                    ← AI / Creator
    ├─ start_state {khoá: giá trị}, end_state {khoá: giá trị}
    ├─ actions[] {action_id, target_asset_id, type, description, start_time_seconds, end_time_seconds, easing, *part, *to_state}
    ├─ narration_sync[] {script_ref, sync_point_seconds, purpose}
    ├─ transition_out {type cut|fade|dissolve, target_shot_id, *duration_seconds, *sequence_ref} | null
    └─ technical_risks[]
```

- Thời gian là giây từ đầu shot. `action_id` máy cấp từ `next_action_seq`, không cấp lại.

## 6. Lưu trữ

Bảng `motion_spec_versions` giữ cả bản nháp và bản chốt ([ADR-0060](../../decisions/ADR-0060-versions-table-holds-draft.md)). Schema áp lúc khởi động trong `internal/adapters/postgres/db.go`:

```sql
CREATE TABLE IF NOT EXISTS motion_spec_versions (
    project_id TEXT NOT NULL, version INTEGER NOT NULL,
    status TEXT NOT NULL CHECK (status IN ('draft','locked')),
    doc JSONB NOT NULL, input_refs JSONB NOT NULL,
    creator_fields JSONB NOT NULL DEFAULT '[]', next_action_seq INTEGER NOT NULL DEFAULT 1,
    revision INTEGER NOT NULL DEFAULT 0, note TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(), updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    locked_at TIMESTAMPTZ NULL, locked_by TEXT NOT NULL DEFAULT '',
    PRIMARY KEY (project_id, version));
CREATE UNIQUE INDEX IF NOT EXISTS motion_spec_one_draft ON motion_spec_versions (project_id) WHERE status = 'draft';
ALTER TABLE project_visual ADD COLUMN IF NOT EXISTS motion_model TEXT NOT NULL DEFAULT '';
```

- Ghi bản nháp có điều kiện `revision` (khoá lạc quan); lệch → `409 draft_changed`.
- Chốt: một câu lệnh đổi dòng nháp thành `locked` (điền `doc.status`, `doc.locked_at`, `review`). Mở khoá: chép bản chốt mới nhất thành dòng `draft` `version + 1`.
- Không outbox, không event: bước 14 cũng ở visual-service và so `input_refs` khi đọc.
- Xoá dự án xoá thêm bảng này.

## 7. API

Đầy đủ (thân, trả về, mã lỗi) trong contract. Bảng gắn route với chỗ trên mockup:

| Route | Nơi dùng trên màn |
|---|---|
| `GET /v1/projects/{id}/motion-spec` | toàn màn (input, beat, shot, máy kiểm, chốt) |
| `GET …/inputs/impact` · `POST …/inputs/refresh` | nút "Dùng v{n}" → modal "Dùng bản input mới?" |
| `POST …/beats/{beat}/generate` (qua `/visual/ai-runs`) | "Soạn chuyển động · N beat" (hàng đợi) và "Làm lại kèm ghi chú" |
| `POST …/beats/{beat}/confirm` | beat stale: "Vẫn hợp" |
| `PUT …/shots/{shot}` | modal "Sửa chuyển động SH-xxx" (thời lượng, shot tĩnh, chuyển cảnh ra, bảng hành động, "+ Thêm hành động", mốc lời đọc, trạng thái đầu/cuối, ràng buộc, rủi ro) |
| `POST …/lock` · `POST …/unlock` | "Chốt motion-spec" · "Mở khoá để sửa" |
| `GET …/versions/{n}` | lịch sử bản chốt |
| `GET /v1/projects/{id}/documents/motion-spec.json` | "Tải motion-spec.json" |
| `PUT …/model` | chọn model của bước |
| `GET /internal/v1/visual/{id}/motion-spec` | bước 14 trở đi |
| `POST /v1/projects/{id}/visual/ai-runs/{rid}/cancel` | nút "Huỷ" ở thanh "Đang chạy · 2/5" |

api-gateway thêm `src/routes/visualMotionSpec.js` (chuyển thẳng; route `generate` đi qua client không timeout và chuyển header `X-External-AI`, như `visualAssetManifest.js`) và route `/v1/projects/{id}/documents/motion-spec.json`.

Modal sửa shot gửi cả shot trong một `PUT` (không sửa từng trường riêng), vì các trường phụ thuộc nhau (thời lượng ↔ thời gian action ↔ mốc lời đọc). Notice của modal "Lưu sẽ đánh dấu animatic (bước 14) là input đã đổi nếu motion-spec đã chốt" ứng với việc đang ở bản nháp sau khi mở khoá.

## 8. Luật kiểm

Bảng đủ (mã, mức, luật, thông điệp) ở contract, mục "Máy kiểm". Tóm tắt: lỗi `MS-INPUT-STALE`, `MS-BEAT-STALE`, `MS-COVERAGE`, `MS-DURATION-VALUE`, `MS-NARRATION-FIT` (theo unit), `MS-TIME-RANGE`, `MS-STATIC`, `MS-ASSET-REF`, `MS-ASSET-PART`, `MS-ASSET-STATE` (chỉ `to_state` của `state_change`), `MS-SCRIPT-REF`, `MS-SYNC-RANGE`, `MS-SYNC-ORDER`, `MS-TRANSITION`; cảnh báo `MS-DURATION` (unit và tổng so `planned_s`, từ 0,1 s), `MS-CONTINUITY` (cùng khoá ở `end_state` shot trước và `start_state` shot sau khác giá trị).

Không làm được trên trạng thái phẳng (ghi ở contract): đối chiếu state của trạng thái đầu/cuối với asset-manifest, và so trạng thái đầu shot với state khung storyboard đã vẽ (luật `MS-FRAME-STATE` bị bỏ).

`MS-SCRIPT-REF` kiểm theo bản kịch bản chốt mới nhất vì authoring-service không trả bản cũ; khi bản ghim cũ hơn, `MS-INPUT-STALE` đã chặn.

Điều kiện chốt (`blockers[]`): có bản nháp; đủ 5 input; không lỗi; không beat đang chạy AI; khác bản chốt trước.

## 9. Thời lượng

Bước 13 không tính tốc độ đọc. Nó dùng thẳng kết quả đã chốt của bước 9, theo unit: `duration.narration_min_s` và `duration.planned_s` trong bản kế hoạch hình mà chuỗi hình ghi ở `source_versions.visual_plan`.

- Bước 9 không có số theo shot (shot sinh ở bước 11, một unit có thể có nhiều shot), nên không có ước lượng theo shot.
- Unit có đúng một shot: máy đề xuất `duration_seconds = planned_s` khi tạo shot.
- `MS-NARRATION-FIT` (lỗi): tổng `duration_seconds` của các shot của unit ≥ `narration_min_s`.
- `MS-DURATION` (cảnh báo): tổng của unit, và tổng cả video, khác `planned_s` từ 0,1 s.

## 10. Chạy AI theo beat

**Service chạy:** visual-service, không phải authoring-service. `tasks.html` T3/T5 ghi "authoring-service / llm-service", nhưng trong code hiện tại bước 8–12 đều chạy AI ở visual-service: prompt seed nằm ở visual-service (`internal/domain/*_prompt_seeds.go`, ví dụ `storyboard_prompt_seeds.go`) và được đẩy vào thư viện prompt của llm-service (`PUT /internal/v1/prompts/system`); lượt chạy có xem trước ở `/v1/projects/{id}/visual/ai-runs` (ADR-0052); model gọi ở llm-service `/v1/chat`. Bước 13 theo đúng mẫu đó (D3). Đề nghị sửa T3/T5 trong `tasks.html` cho khớp (Q6).

**Thành phần:**

| Chỗ | Việc |
|---|---|
| visual-service `domain/motion_prompt_seeds.go` | vai `motion_spec_beat` (câu chữ do T3 soạn và Creator duyệt trước khi sửa seed) |
| visual-service `application/motion_writer.go` | dựng prompt của một beat, gọi llm-service, đọc chặt reply, ghép trường Creator, `stopForPreview`, lưu |
| visual-service `running.go` | scope mới `motion`, khoá = `beat_id` (ADR-0058) |
| llm-service `app/library.py`, `app/modelcatalog.py` | thêm bước kênh `visual_motion` vào `CHANNEL_STEPS` và danh mục model của bước |
| web-gui | `AiRunsProvider({step: "visual_motion", service: "visual"})`; hàng đợi beat theo mẫu `ShotsRunQueue` (CR-123); `AiRunDialog` với `autoChannel`, `onSettled`; `ChannelButton` có ▾ chọn kênh |

**Luồng một beat** (mẫu CR-119 một nút, kênh mặc định, xem trước rồi áp dụng):

1. Web-gui mở lượt `POST /visual/ai-runs {label, method: POST, path: /v1/projects/{id}/motion-spec/beats/{b}/generate, body: {note}, channel}`.
2. Kênh `api`: model gọi nền đúng một lần, lượt `running` → `ready`. Kênh extension / dán tay: `waiting` → `reply` → `ready`.
3. Reply đọc chặt (contract, "Lượt AI theo beat"); hỏng hình dạng → lượt `unreadable`, không tự thử lại. Vi phạm luật kiểm không làm hỏng reply: nó hiện ở máy kiểm của bản xem trước.
4. Xem trước: modal "Xem đề xuất của AI · B2" như mockup: mỗi shot một dòng chọn được (thời lượng, hành động, trạng thái cuối, chuyển cảnh), kèm máy kiểm của beat và `creator_kept`.
5. Áp dụng: lưu shot của beat, lấy hash input của beat; shot đã đổi sau xem trước → `409 shot_changed_since_preview`.

**Hàng đợi** ("Soạn chuyển động · N beat"): các beat chưa có chuyển động hoặc `stale`, theo thứ tự beat. Mỗi beat một lượt; beat sau mở khi lượt trước `applied` hoặc `cancelled`, vì prompt beat sau đọc chuyển động **đã lưu** của shot cuối beat trước (giữ liền mạch `end_state` → `start_state` và chuyển cảnh qua ranh giới beat). Thanh "Đang chạy · 2/5" đếm ở web-gui. "Huỷ" gọi `/visual/ai-runs/{rid}/cancel`: lệnh gọi model bị dừng thật, kết quả về sau bị bỏ, beat giữ dữ liệu cũ, hàng dừng. Đóng hộp thoại dừng hàng, không huỷ lượt đang chạy (như ADR-0058). Không beat nào bị treo: cờ `running` nhả khi lượt kết thúc, bị huỷ, hay service khởi động lại (lượt `running` → `failed`).

**"Làm lại kèm ghi chú"**: một lượt cho đúng beat đó, thân `{note}`; bản đang có giữ tới khi áp dụng.

**Ngoài lượt chạy**: không có route "soạn mọi beat" chạy nền ở server; mọi lượt đi qua lượt chạy có xem trước.

## 11. Sự kiện

Không có event khi chốt. Bước 13 chưa có bên nhận ở service khác; bước 14 cũng ở visual-service và biết motion-spec đã đổi bằng cách so `input_refs` với bản chốt mới nhất. Không thêm RabbitMQ, outbox hay bộ chuyển vào visual-service.

## 12. Ảnh hưởng bước 14+

| Bước | Dùng gì của motion-spec | Khi motion-spec chốt lại |
|---|---|---|
| 14 Animatic (CR-139, visual-service) | `duration_seconds` để ghép khung storyboard theo timeline; `narration_sync` để đặt giọng tạm; `transition_out` giữa khung; `action_id` trong vấn đề animatic | input "motion-spec.json" của bước 14 hiện "có v{n}" (mockup `AR-STALE`); vấn đề về nhịp có nút "Mở bước 13 ở SH-xxx" |
| 15 Sản xuất hình (CR-140, rendering) | `to_state`, `part`, `target_asset_id`: state và bộ phận tài sản phải có trước khi animate | so `input_refs` |
| 16 Sản xuất animation (CR-141, rendering) | toàn bộ `actions`, `start_state`/`end_state`, `duration_seconds` (kiểm `AN-DURATION`: preview lệch > 0,25 s so với motion-spec) | so `input_refs` |
| 17 Review shot (CR-142) | so render với `actions`, `duration_seconds`, `technical_risks` | so `input_refs` |
| 18 Dựng (CR-143) | thứ tự shot và `transition_out` để dựng timeline | so `input_refs` |

Mở khoá bước 13 không đổi dữ liệu bước sau; bước sau chỉ báo "input đã đổi" khi bước 13 chốt lại.

## 13. Quyết định thiết kế

| # | Quyết định | Lý do |
|---|---|---|
| D1 | visual-service là chủ `motion-spec.json` | Đã chốt 2026-12-05 (bước 13–14 ở visual-service). Bốn trong năm input đã ở đây hoặc đi qua đây (storyboard đọc qua visual-service). |
| D2 | `motion_spec_versions` giữ cả bản nháp và bản chốt, `doc JSONB` nguyên khối | Quy ước đã chốt cho bước 13–21. Bản nháp là một tài liệu (không chia `review_units` theo beat như bước 10–11), vì duyệt ở bước này là một lần chốt cả tài liệu, không duyệt từng beat; trạng thái theo beat chỉ cần hash trong `input_refs.beats`. Một chỉ mục một phần giữ tối đa một bản nháp mỗi dự án. |
| D3 | AI chạy ở visual-service, seed prompt ở visual-service, model ở llm-service | Cùng mẫu bước 8–12 đang chạy; tài liệu, máy kiểm và lượt chạy cùng một service nên xem trước và áp dụng không qua HTTP giữa service. |
| D4 | Mỗi beat một lượt, hàng đợi tuần tự ở web-gui | Mẫu CR-123 đã có; beat sau đọc chuyển động đã lưu của beat trước để giữ liền mạch; prompt nhỏ, lỗi một beat không làm mất beat khác. |
| D5 | Hình dạng sai → từ chối reply; vi phạm luật → giữ và báo ở máy kiểm | Creator thấy và sửa được lỗi nghĩa (vượt thời lượng, state lạ) trong modal; từ chối cả reply vì một con số sẽ bắt chạy lại AI không cần thiết. |
| D6 | Thời lượng dùng thẳng `narration_min_s`/`planned_s` theo unit của bước 9, kiểm theo unit | Không số cứng, không tốc độ đọc riêng; bước 9 không có số theo shot nên không bịa luật chia. |
| D7 | `start_state`/`end_state` là object phẳng như mẫu của Creator | Đúng mẫu; đổi lại không kiểm được state của trạng thái với manifest, chỉ kiểm liền mạch theo khoá. |
| D8 | Mã câu thật `b{k}.{n}` thay `SC-nnn` của mockup | Kịch bản chốt và storyboard đã dùng mã này; thêm mã mới sẽ phải dịch hai chiều. |
| D9 | `sequence_ref` ở chuyển cảnh qua ranh giới unit | Kiểm được tất định "khớp visual-sequence" mà không so chữ tự do (`transition_from_previous.type` của bước 10 là chữ tự do, ví dụ "Match cut"). |
| D10 | Lưu toàn bộ shot trong một `PUT` | Thời lượng, action và mốc lời đọc ràng buộc lẫn nhau; sửa từng trường riêng sẽ có trạng thái trung gian sai. |
| D11 | Không event, không outbox | Chưa có bên nhận ở service khác; bước 14 so `input_refs`. |
| D12 | Xuất file qua `GET /v1/projects/{id}/documents/motion-spec.json` | Nguyên tắc 4 của trang backend 13–21; visual-service không mount `/shared`, nên không ghi file ra volume. |

## 14. Câu hỏi mở cho Creator

1. **Q1 · Mẫu JSON.** Không tìm thấy mẫu JSON motion-spec anh đưa trong repo; schema dựng từ mockup, mẫu `motion-spec.md` (`docs/document/animation_pipeline_realistic_io_example.md` §14) và `tasks.html`. Anh có mẫu JSON riêng không? Nếu có, gửi để đối tên trường. Nếu không, anh duyệt các trường "suy ra" ở §3 (đặc biệt `start_state`/`end_state` dạng `{description, asset_states, properties}`, `part`, `to_state`, `fade_out`, `constraints`, `transition_out.duration_s`/`sequence_ref`).
2. **Q2 · Mã câu.** Dùng mã câu thật `b1.2` thay `SC-001` của mockup (D8)?
3. **Q3 · Nguồn tốc độ đọc.** Dùng `brief.duration_seconds ÷ tổng chữ` như bước 9 (đề xuất), hay ưu tiên giây thật của giọng nháp bước 6 khi câu đã có file (cần route nội bộ mới ở authoring-service, và bước 9 sẽ ước khác bước 13)?
4. **Q4 · Event và RabbitMQ.** visual-service chưa có RabbitMQ. Làm outbox + bộ chuyển + kết nối AMQP ngay trong CR-137 (đúng quyết định đã chốt), hay chỉ ghi dòng `outbox_events` bây giờ và để bộ chuyển cho CR đầu tiên có bên nhận ở service khác (CR-140/141)? Đề xuất: làm đủ trong CR-137 nếu anh muốn đúng quy ước ngay, nhưng nó thêm một task backend.
5. **Q5 · Tài sản ngoài shot.** `MS-ASSET-REF` là **lỗi** khi action dùng tài sản không có trong `asset_refs` của shot ở storyboard (muốn thêm tài sản thì sửa ở bước 11). Anh muốn lỗi hay chỉ cảnh báo?
6. **Q6 · Sửa tasks.html.** T3 ghi service `authoring-service`, T5 ghi `authoring-service / llm-service`; theo code hiện tại phải là visual-service (seed + chạy) và llm-service (bước kênh `visual_motion`). Đồng ý sửa hai task này?
7. **Q7 · Ngưỡng `MS-DURATION`.** Mockup cảnh báo cả khi lệch 2 %. Đề xuất: cảnh báo mọi lệch từ 0,1 s, không ngưỡng phần trăm. Đồng ý?
8. **Q8 · Lời đọc dài hơn shot.** `MS-NARRATION-FIT` là **lỗi** khi `duration_seconds` < lời đọc ước của shot (giống bước 9: `planned_s` < `narration_min_s` chặn duyệt). Có trường hợp anh muốn lời đọc tràn sang shot sau không? Nếu có, luật này phải thành cảnh báo.
9. **Q9 · ADR.** Thêm visual-service vào RabbitMQ (nếu Q4 chọn làm ngay) và bảng `_versions` giữ cả bản nháp là quyết định kiến trúc mới cho visual-service. Ghi một ADR (ADR-0060) không?

### Trả lời (05/12/2026)

Creator duyệt design và cho chạy hết các task mà không dừng lại hỏi. Sau đó Creator đổi ba quyết định (cùng ngày):

- Q1: dùng mẫu JSON của Creator (§3): giữ tên trường và cấu trúc của mẫu, `start_state`/`end_state` phẳng; trường thêm là mở rộng có ghi rõ trong contract.
- Q2: dùng mã câu thật `b1.2`.
- Q3: không tính tốc độ đọc; dùng kết quả bước 9 theo unit (`narration_min_s`, `planned_s`), kiểm theo unit; unit một shot được đề xuất `planned_s` (§9).
- Q4: không RabbitMQ, không outbox, không event (§11).
- Q5: `MS-ASSET-REF` là lỗi.
- Q6: T3 và T5 chuyển sang visual-service (seed và chạy AI) và llm-service (bước kênh `visual_motion`).
- Q7: `MS-DURATION` cảnh báo khi lệch từ 0,1 s trở lên (so `planned_s`).
- Q8: `MS-NARRATION-FIT` là lỗi, theo unit.
- Q9: ghi ADR-0060, chỉ về bảng `_versions` giữ cả bản nháp.
- `MS-CONTINUITY`: có, là cảnh báo không chặn chốt: khoá có ở `end_state` của shot và `start_state` của shot kế tiếp mà khác giá trị.
