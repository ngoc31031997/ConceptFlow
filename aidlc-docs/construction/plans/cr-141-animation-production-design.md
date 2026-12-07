# CR-141 · Bước 16 Sản xuất animation (animation-production): design (T2)

Trạng thái: **bản nháp, chờ Creator duyệt** · 2026-12-06 · nhánh tài liệu `docs/cr-141-146-design` (code sẽ ở `feature/cr-141-animation-production`)
Mockup: [`cr-141-animation-production-ui-mockup.html`](cr-141-animation-production-ui-mockup.html) (T1). Contract: [`docs/contracts/animation-production-v1.md`](../../../docs/contracts/animation-production-v1.md). Quyết định kiến trúc: [ADR-0063](../../decisions/ADR-0063-visual-service-owns-steps-16-21-and-deterministic-shot-builder.md).

## 1. Mục tiêu

Bước 16 biến mỗi shot của motion-spec thành một file mp4 bản cuối, rồi chốt danh sách shot đã render cho bước 17 duyệt.

- **AI chỉ điền tham số** cho từng action đã có ở motion-spec (đích, hệ số, góc, tham số biến dạng, kiểu đổi trạng thái). Kết quả là **timeline JSON** của shot. AI không viết code, không vẽ, không sửa tài nguyên.
- **Bộ dựng Remotion tất định** ở rendering ghép cảnh từ: bố cục khung storyboard (bước 11) + file tsx tài nguyên đã chốt (bước 15) + action của motion-spec (bước 13) + tham số timeline, rồi render mp4. Cùng input luôn ra cùng video.
- Chạy theo **hàng đợi từng shot** (như hàng đợi "viết shot cho các unit còn trống" của bước 11 và hàng đợi beat của bước 13), mẫu một nút kênh mặc định, xem trước rồi áp dụng (`/visual/ai-runs`).

Luồng màn hình theo mockup: khối 1 Input → khối 2 Cài đặt render của dự án → khối 3 Shot (hàng đợi AI, bảng shot: xem trước, phiên bản, trạng thái, tài nguyên dùng, lỗi, "Xem timeline", "Sửa ở bước 15/11") → khối 4 Máy kiểm → khối 5 Chốt (tải `animation-production.json`, mở khoá, sang bước 17).

Output: `animation-production.json` lưu ở visual-service (xuất thêm `shot-status.csv` đúng mẫu Creator). File `animation/v{n}/shots/<shot>_v{k}.mp4|.png|.json` nằm trên `/shared/{project_id}/`, do rendering ghi.

## 2. Phụ thuộc và chồng lấn

- **CR-140 (bước 15): đã giao vào `main`** (6b39bdd). Bước 16 đọc `asset_production_versions` bản chốt và file `asset-production/v{p}/<asset_id>.tsx`.
- **CR-137 (13), CR-139 (14): đã giao.** Bước 16 đọc `motion_spec_versions`. Đường lệnh render theo đúng mẫu `animatic.go` của CR-139 (ADR-0061).
- **Thay ghi nhận cũ ngày 05/12** ("mỗi tài liệu một service chủ: 15–17 rendering, 18–19 video-assembly, 20 orchestrator, 21 publisher; outbox `<tên>.locked`"): Creator chốt 06/12 là **visual-service làm chủ mọi tài liệu bước 16–21**, không event; rendering, video-assembly, publisher chỉ thực thi và báo qua orchestrator. ADR-0063 ghi quyết định này cho cả sáu bước. ADR-0062 đã đổi riêng bước 15.
- **Bước 11 không đổi** (quyết định 06/12): khung vẫn là spec JSON + PNG, không lưu tsx khung. Bước 16 dựng lại bố cục từ spec bằng cùng hàm của visual-service (`BuildFrameSpec`) và cùng bảng bố cục của rendering (`host.tsx`).
- **Chồng lấn với CR-142..146** (thiết kế cùng lúc, code tuần tự):
  - **CR-142 (bước 17, shot-review):** đọc `GET /internal/v1/visual/{id}/animation-production`, dùng `shots[].render_path`, `version`, `status`. Giá trị `approved` của mẫu CSV thuộc bước 17; bước 16 không ghi `approved`. Nếu CR-142 muốn đưa ghi chú duyệt ngược về `review_note` của bước 16 thì phải mở khoá bước 16 (không ghi chéo tài liệu). Route trích khung (142-T4) đọc mp4 ở `animation/v{n}/shots/`.
  - **CR-143 (bước 18, edit):** ghép mp4 shot theo `transition_out` của motion-spec và lời dẫn chính thức. Shot ở bước 16 **không có âm thanh và không có chuyển cảnh**; chuyển cảnh là việc của bước 18.
  - **CR-144..146:** không đọc trực tiếp bước 16.
  - **File dùng chung khi code:** `services/visual-service/internal/adapters/http/router.go`, `cmd/visual-service/main.go`, `adapters/postgres/db.go`, `services/api-gateway/src/server.js`, `services/web-gui/src/App.tsx`, `utils/flow.ts`, `services/llm-service` (danh sách khoá kênh, model theo bước), `services/orchestrator/internal/adapters/amqp/consumer.go`, `docs/contracts/README.md`, `ai-runs-v1.md`, `prompt-library-v1.md`, `shared-artifacts.md`, `aidlc-docs/decisions/README.md`. Chỉ thêm dòng; các CR code tuần tự nên merge theo thứ tự.
  - **Số ADR:** CR-141 dùng ADR-0063. Các CR-142..146 viết design song song phải lấy số kế tiếp sau khi kiểm `aidlc-docs/decisions/`.

## 3. Mẫu của Creator

`animation_pipeline_realistic_io_example.md` §17 "Animation production" có mẫu `shot-status.csv`: `shot_id, asset_ids, render_path, status, review_note`. Schema giữ đúng năm tên này:

- `asset_ids` là mảng (CSV ghép bằng `;`).
- `render_path` trỏ file thật của app: `animation/v{n}/shots/SH-001_v2.mp4` (tính từ `/shared/{project_id}/`), thay `shots/SH001_v03.mp4` của mẫu. Hậu tố `_v{k}` giữ ý của mẫu (phiên bản shot).
- `status` giữ `ready_for_review` và `needs_fix` của mẫu, thêm `not_started`, `timeline_ready`, `rendering` cho các trạng thái trước khi có video. `approved` của mẫu là kết quả bước 17.

Trường thêm ngoài mẫu (`version`, `preview_path`, `source_project`, `is_static`, `duration_seconds`, `rendered_duration_seconds`, `used_assets`, `timeline`, `error`) và đầu tài liệu (`version`, `locked_at`, `source_versions`, `render_settings`, `review`) được ghi **mở rộng** trong contract. Bảng con `shot_production` của plan có cột `preview`, `errors`, `used_asset_ids`; trong tài liệu chúng là `preview_path`, `error`, `used_assets` (kèm phiên bản) cho cùng khuôn với bước 15.

Route `GET /v1/projects/{id}/documents/shot-status.csv` xuất đúng 5 cột của mẫu.

## 4. Input & phiên bản

| # | Input | Bước | Chủ | Đọc thế nào | Dùng để |
|---|---|---|---|---|---|
| 1 | `asset-production.json` | 15 | visual-service | cùng DB, bản chốt mới nhất | `file_path` tsx, `name`, `version`, `layers`, `states`; cổng vào |
| 2 | `motion-spec.json` | 13 | visual-service | cùng DB, **bản asset-production ghim** | shot, thời lượng, action |
| 3 | `storyboard.json` | 11 | rendering | HTTP `GET /internal/v1/visual/{id}/storyboard?version=` **bản motion-spec ghim** | bố cục khung (vị trí, góc, trạng thái, `camera_view`, nhãn, nền) |
| 4 | kit tham chiếu | — | visual-service | kit của dự án | gửi cho bộ dựng; ghim `kit_hash` |
| 5 | cài đặt render | — | orchestrator | HTTP `GET /internal/v1/projects/{id}` (khoá `RenderQuality`, `VideoOutputMode`, xem G3) | `render_settings`, cổng 16:9 |

Bước 8–10 không là ô input riêng: màu nền và màu chữ của khung lấy từ đúng các bản mà storyboard ghim, như bước 11 dựng khung.

**`input_refs`**: `{"asset_production": 1, "motion_spec": 2, "storyboard": 3, "asset_manifest": 2, "kit_hash": "3f9c…", "render_settings": "1080p60"}`.

Chuỗi ghim đi một chiều: asset-production → motion-spec nó ghim → storyboard motion-spec ghim. Bước 16 không tự nhảy bản motion-spec hay storyboard: shot và tài nguyên đã được duyệt cùng nhau ở bước 14–15.

**Phát hiện input đã đổi** (không xoá gì):

- asset-production có bản chốt mới hơn, kit đổi băm, hoặc `render_quality` đổi → ô input `stale`, `AN-INPUT-STALE`, nút "Dùng bản mới" (`POST /inputs/refresh`). Refresh ghim bản mới, thêm/bỏ dòng shot theo motion-spec mới, giữ timeline và bản render của shot còn lại. Shot nào có `input_hash` đổi thì `AN-TIMELINE-STALE`; shot nào chỉ đổi `render_hash` (kit, cài đặt) thì `AN-NOT-RENDERED` ("bản render cũ").
- motion-spec có bản chốt mới hơn bản asset-production ghim → `AN-CHAIN`, nút "Mở bước 14" (phải duyệt lại animatic rồi chốt lại bước 15). Refresh bị chặn (`409 chain_outdated`).
- Chưa có bản chốt asset-production → bước không chạy ("Chưa chạy được: asset-production.json chưa chốt ở bước 15").

## 5. Cổng vào

Như contract §Cổng vào. Cổng của bước 15 (animatic "Duyệt") đã được kiểm khi chốt bước 15, nên bước 16 chỉ kiểm bản chốt asset-production và chuỗi motion-spec. web-gui mở rail bước 16 khi có bản chốt asset-production (cùng cách CR-139 mở bước 15–21 theo `can_continue`; T9 kiểm lại).

## 6. Cài đặt render

`render_quality` của dự án hiện chỉ là nhãn: orchestrator lưu, rendering nhận trong `render_scenes` nhưng **chưa ánh xạ sang kích thước hay fps** (đã kiểm `services/rendering`: không có bảng ánh xạ; composition tự đặt kích thước). Bước 16 đặt bảng ánh xạ đầu tiên (contract §`render_settings`): 480p15 → 854×480@15, 720p30 → 1280×720@30, 1080p60 → 1920×1080@60, 4k60 → 3840×2160@60; h264, mp4. Bảng nằm ở visual-service (người lập kế hoạch render), gửi số cụ thể trong lệnh; rendering không tự suy.

Dự án `short` (dọc 9:16) bị chặn (`AN-ASPECT`): khung storyboard luôn 1280×720, phóng sang khung dọc sẽ cắt hoặc để trống mà không ai duyệt bố cục đó.

## 7. Timeline JSON và bộ dựng

### 7.1 Đã đọc gì

- `motion-spec-v1.md`: action có `type` (7 loại), `start/end_time_seconds`, `easing`, `part`, `to_state`, chưa có giá trị đích. `start_state`/`end_state` là khoá → giá trị tự do, không mang mã tài sản.
- `host.tsx` (`StoryboardFrame`): bố cục khung đặt từng hình vào ô `POSITIONS` của sân khấu 1280×720, cỡ theo hạng và `CAMERA_SCALE[camera_view]`, đo hộp thật của hình trước khi đặt; component nhận `x, y, size, angle, state` và các prop riêng. Nền vẽ trong `Scene`. Nhãn đặt theo hộp của tài sản `target`.
- `scene.tsx`: `Scene` (lớp nền theo chiều sâu, camera có parallax), `Camera`, `useCamera`; camera chỉ có điểm đầu/cuối.
- `rig.tsx`, `skeleton.tsx`: tư thế nhân vật (`Rig` → `Bone`) do **chính code tài nguyên** đặt (prop của `<Rig>`), bên ngoài không điều khiển được. `<Part name>` trong `<Mechanism>` có chuyển động tự chạy theo thời gian (`motion` = rotate/hinge/slide) quanh `pivot`; cũng không có đường điều khiển từ ngoài. Bộ phận của manifest (`articulation`) luôn là `<Part name>` (luật P1 của bộ kiểm hình, hướng dẫn bộ vẽ).
- `illustration.tsx`: `FigureProps` có `rotate`, `scale`, `opacity`, `flip`, nhưng tài nguyên AI vẽ không bắt buộc chuyển các prop này vào `<Figure>`.

### 7.2 Quyết định

- **Tham số chỉ ở `params`**, theo bảng trong contract. Thời điểm và easing lấy nguyên từ motion-spec đã chốt; AI không đổi. (Mockup ghi "AI điền thời điểm, easing" là sai so với quyết định 06/12; xem §16.)
- **Biến đổi cả tài sản** bọc ngoài component (lớp `div` có `transform`, `opacity` quanh tâm hộp đã đo), nên chạy với mọi tài nguyên, không phụ thuộc component có nhận `rotate`/`scale` hay không.
- **Biến đổi bộ phận** cần thêm vào kit một context mà `<Part>` đọc theo `name` (xoay, dời, co giãn, độ mờ, nghiêng quanh `pivot` của chính Part). Đây là đổi **kit** (`skeleton.tsx`) do rendering giữ, không phải mở tsx tự do: tài nguyên không đổi một dòng nào, bộ dựng chỉ cấp giá trị. Part có action trong shot thì bỏ `motion` tự chạy cả shot để không đánh nhau với action.
- **`state_change`**: `cut` đổi prop `state` ở `start_time_seconds`; `crossfade` vẽ hai bản (cũ, mới) cùng biến đổi, đổi độ mờ ngược nhau. Không có nội suy giữa hai nhánh vẽ.
- **Tài sản không có trong khung**: khung chỉ đặt chủ thể và vật chính (`BuildFrameSpec`), còn action có thể nhắm mọi tài sản trong `asset_refs` (mẫu Creator SH005 dùng ba tài sản). Timeline cho đặt thêm tài sản đó ở một ô trống của từ vựng khung (`extra_placements`), hạng `support`, kèm cảnh báo `AN-EXTRA-PLACEMENT` để Creator thấy bố cục khác khung đã duyệt. Thiếu vị trí → `AN-PLACEMENT`.
- **Sân khấu 1280×720 rồi phóng đều** sang `render_settings`: khung đầu shot trùng khung storyboard đã duyệt; nhãn giữ `min_px` theo tỉ lệ.
- **Nhãn** đi theo vị trí và độ mờ của tài sản, không xoay hay co để luôn đọc được.

### 7.3 Bộ dựng KHÔNG biểu đạt được (giới hạn) và đề xuất

| Không làm được | Vì sao | Ở CR này | Đề xuất (CR sau, cần Creator chốt) |
|---|---|---|---|
| Chuyển động máy quay (đẩy, kéo, lia) | motion-spec không có loại action cho camera; `Scene` có sẵn camera | không có; `camera_view` chỉ quyết cỡ | thêm loại `camera` vào motion-spec v2, tham số `from/to {x, y, zoom}` của `useCamera` |
| Quay người sang góc khác (front → side) | mỗi góc là một nhánh vẽ; không có loại action đổi góc | không có | loại `turn` dùng `cut`/`crossfade` như `state_change` |
| Tư thế xương nhân vật (`Rig`/`Bone`) | tư thế do code tài nguyên đặt | chỉ điều khiển được Part của manifest | context điều khiển `Bone` tương tự Part (đổi kit) |
| Biến dạng không affine (uốn, nắn hình, morph) | bộ dựng chỉ có ma trận affine | `deform` = co dãn/nghiêng | — (cần vẽ thêm trạng thái ở bước 11) |
| Action trên nền (backdrop) | nền vẽ theo lớp `Scene`, dời nền là chuyển động máy quay | `AN-UNSUPPORTED` | như dòng camera |
| `state_change` của một bộ phận | `state` là prop của cả component | `AN-UNSUPPORTED` | — |
| Gắn vật vào tay (vật đi theo bộ phận) | không có quan hệ cha–con giữa hai tài sản | không có | loại `attach` (đích là `asset_id` + Part) |
| Đọc `start_state`/`end_state` | khoá tự do, không mang mã tài sản | bỏ qua; AI đọc để chọn tham số | — |
| Tắt chuyển động tự chạy của tài nguyên (thở, chớp mắt) | tuỳ tài nguyên có nhận `still` (luật S20 chỉ là cảnh báo) | giữ nguyên | — |
| Video dọc | storyboard chỉ có khung ngang | `AN-ASPECT` | bố cục khung dọc ở bước 11 |

Không có lối thoát "AI viết tsx cho phần còn thiếu" ở CR này (quyết định 06/12).

## 8. Schema animation-production v1

```text
animation-production.json
├─ schema_version "1.0", project_id, document_id "animation-production-v{n}", status in_progress|locked
├─ *version, *locked_at, *source_versions, *render_settings {quality, width, height, fps, container, codec}
├─ shots[]                         (thứ tự motion-spec)
│   ├─ shot_id, asset_ids[], render_path, status, review_note        ← mẫu Creator
│   ├─ *version (k), *preview_path, *source_project
│   ├─ *is_static, *duration_seconds, *rendered_duration_seconds, *used_assets[{asset_id, version}]
│   ├─ *timeline {extra_placements[], tracks[{action_id, target_asset_id, part, type,
│   │             start_time_seconds, end_time_seconds, easing, to_state, params}]}
│   └─ *error
└─ *review {reviewer:"creator", approved_at, comments[{code, shot_id, text}]}
```

Luật `status` ở contract.

## 9. Lưu trữ (visual-db)

- `animation_production_versions` theo ADR-0060. Bản nháp `doc` chỉ giữ `render_settings`; phần shot nằm ở bảng con. Bản chốt giữ tài liệu đầy đủ (dựng từ bảng con lúc chốt).
- **`shot_production` (bảng con)**: một dòng mỗi shot mỗi phiên bản. Lý do có bảng con (đúng nguyên tắc 05/12 "bảng con chỉ khi worker cập nhật từng dòng"): kết quả render về bất đồng bộ cho từng shot, trong lúc Creator có thể đang sửa shot khác. Ghi kết quả vào `doc JSONB` sẽ làm tăng `revision` của cả bản nháp và đá các lượt sửa khác (`draft_changed`). Mỗi dòng có `revision` riêng.
- **`animation_builds`**: nhật ký mỗi lần render (như `animatic_builds`), để route kết quả tìm đúng việc theo `build_no`, và để truy lại mọi lần render kể cả lần hỏng.
- Dòng của phiên bản đã chốt không sửa. Chốt dựng `doc` đầy đủ từ dòng con trong một giao dịch, rồi đổi `status`. Mở khoá chép dòng con sang phiên bản mới.
- Cột `project_visual.animation_model`.

## 10. Lượt AI `shot_timeline` (hàng đợi theo shot)

- Route `POST /shots/{shot}/generate {note}` qua `/visual/ai-runs`, cờ `{scope: "animation", key: shot_id}`, bước kênh mới `visual_animation` (thêm vào danh sách khoá kênh và model theo bước ở llm-service), prompt vai `shot_timeline` do visual-service seed (owner `visual-service`) sau khi Creator duyệt lời (141-T3).
- Hàng đợi chạy ở web-gui như hàng "viết shot cho các unit còn trống": theo thứ tự shot, mỗi shot một lượt có xem trước. Shot sau đọc tham số **đã lưu** của shot trước (để nối tiếp vị trí/cỡ của cùng tài sản), nên lượt kế chỉ mở khi lượt trước đã áp dụng hoặc bỏ. Phạm vi: shot chưa xong / tất cả / chỉ shot lỗi (mockup).
- `stopForPreview` đặt sau khi đọc reply và gọi `timeline-check` của rendering (chỉ đọc, dựng một ảnh khung cuối), trước mọi lần ghi. Xem trước hiện bảng tham số và ảnh.
- Áp dụng: ghi timeline (giữ tham số Creator đã sửa, liệt kê ở `creator_kept`), cập nhật `input_hash`, rồi tạo bản render nếu shot không có lỗi chặn render.
- Luật cấm trong parser: reply chỉ có `shot_id`, `extra_placements`, `tracks[{action_id, params}]`; mọi khoá khác (code, tsx, svg, mô tả hình…) → reply bị từ chối. AI không có đường nào gửi hình.

## 11. Đường render

```text
visual-service ──POST /internal/v1/projects/{id}/shot-render {build_no, plan}──▶ orchestrator
orchestrator ──render_shot (commands.direct / rendering → rendering.commands)──▶ rendering
rendering ──shot_rendered | shot_render_failed (outbox → events.direct / orchestrator → orchestrator.events)──▶ orchestrator
orchestrator ──POST /internal/v1/visual/{id}/animation/builds/{n}/result──▶ visual-service
```

Nơi cần sửa (mọi thay đổi là thêm, theo mẫu animatic):

- **orchestrator** (141-T8): `application/shot_render.go` (như `animatic.go`: `Dispatch`, `HandleEvent`, `FailUndelivered`, `IsShotRenderEvent`, cổng `ShotRenderVisualPort.SaveShotRenderResult`), route `POST /internal/v1/projects/{project_id}/shot-render` trong `adapters/http/router.go` (`WithShotRender`), nhánh trong `adapters/amqp/consumer.go` cho sự kiện (`handleOutOfSagaDelivery`) và cho DLQ của `render_shot` (`handleDLQDelivery`), client HTTP gọi visual-service, nối trong `cmd`.
- **rendering** (141-T4, T5): `RenderingCommandDispatcher` thêm `"render_shot"`; handler mới (inbox/outbox như `RenderScriptCommandHandler`, chạy qua `asyncio.to_thread`); bộ dựng `ShotScene` trong `remotion_project` (composition mới, bố cục dùng chung với `StoryboardFrame` — tách các bảng/ hàm bố cục của `host.tsx` thành module dùng chung để hai bên không lệch); context Part trong `skeleton.tsx`; route `POST /internal/v1/projects/{id}/animation/timeline-check`; ghi file tạm rồi đổi tên; route xoá dự án xoá thêm `/shared/{id}/animation`.
- **infra/rabbitmq/definitions.json: không cần đổi.** `render_shot` dùng queue `rendering.commands`, DLQ `rendering.commands.dlq` và `orchestrator.events` sẵn có (đã kiểm topology).
- **Huỷ bước:** dispatcher của rendering bỏ lệnh khi dự án có lệnh huỷ bước saga (`REGISTRY.is_cancelled`). `render_shot` không thuộc saga: T5 phải loại nó khỏi phép bỏ này, hoặc khi bỏ thì phát `shot_render_failed`; không bao giờ im lặng.
- **api-gateway** (141-T9): route `/v1/projects/{id}/animation-production…`, `/documents/animation-production.json`, `/documents/shot-status.csv`, phát file `/v1/projects/{id}/animation/v{n}/shots/{file}`.
- **`shared-artifacts.md`** + test hợp đồng của nó: thêm `/shared/{id}/animation/` (rendering ghi). T5 làm; CR này không sửa file đó.

Một shot chỉ có một bản render đang chạy (`build_running`); nhiều shot xếp hàng trong `rendering.commands` và chạy lần lượt (dispatcher của rendering xử lý từng lệnh). Bản render quá `ANIMATION_BUILD_TIMEOUT` (biến môi trường của visual-service, mặc định 30 phút; giả định, T6 đo lại với 1080p60) chưa có kết quả thì hiện `failed` và cho render lại; kết quả về muộn chỉ ghi vào `animation_builds`.

File: `/shared/{id}/animation/v{n}/shots/<shot_id>_v{k}.mp4`, `.png` (khung cuối), `.json` (đúng payload). `n` = phiên bản tài liệu lúc yêu cầu render; `k` = phiên bản shot, tăng theo shot trong cả dự án, không cấp lại, nên không bao giờ ghi đè. Shot giữ nguyên qua mở khoá vẫn trỏ file của thư mục phiên bản cũ.

## 12. Máy kiểm (tất định) và test case

Bảng luật, mức và thông điệp ở contract. Mỗi luật có ít nhất các test case sau (141-T6, domain test, không gọi AI):

| Mã | Test case |
|---|---|
| `AN-INPUT-STALE` | (a) ghim asset-production v1, có v2 → lỗi nêu "asset-production.json đã có v2"; (b) `kit_hash` khác kit hiện tại → lỗi thông điệp kit; (c) `render_quality` 1080p60 → 720p30 → lỗi thông điệp cài đặt "1080p60 → 720p30"; (d) mọi thứ khớp → không có mục |
| `AN-CHAIN` | asset-production ghim motion-spec v2, motion-spec chốt v3 → lỗi; ghim đúng bản mới nhất → không có |
| `AN-ASPECT` | `video_output_mode = short` → lỗi và `can_run = false`; `long` → không có |
| `AN-PARAMS` | shot không tĩnh, một action thiếu `params` → lỗi nêu `ACT-…` và loại; shot tĩnh không track → không có |
| `AN-TIMELINE-STALE` | đổi `end_time_seconds` của action ở motion-spec mới → lỗi phần "action ở bước 13"; đổi vị trí chủ thể ở storyboard mới → "khung ở bước 11"; đổi `version` tài sản ở asset-production mới → "tài nguyên ở bước 15"; sau `confirm` → hết lỗi; chỉ đổi `description` → không lỗi |
| `AN-UNSUPPORTED` | action nhắm tài sản `backdrop` → lỗi nền; `state_change` có `part` → lỗi bộ phận; `translate` của Part → không lỗi |
| `AN-PLACEMENT` | action nhắm tài sản trong `asset_refs` nhưng không phải chủ thể/vật chính, không có `extra_placements` → lỗi; thêm `extra_placements` → hết lỗi, có `AN-EXTRA-PLACEMENT` |
| `AN-POSITION-TAKEN` | đặt thêm ở ô của chủ thể → lỗi nêu chủ thể; đặt thêm tài sản không có trong `asset_refs` → lỗi thứ hai |
| `AN-OVERLAP` | hai `translate` cùng tài sản 0–3 s và 2–4 s → lỗi "trong 2–3 s"; `translate` và `rotate` chồng nhau → không lỗi; hai `rotate` trên hai Part khác nhau → không lỗi; nối đuôi 0–2 và 2–4 → không lỗi |
| `AN-NOT-RENDERED` | chưa có bản render → "chưa render"; bản `ready` có `render_hash` cũ (đổi tham số) → "bản render v{k} cũ"; khớp → không có |
| `AN-RENDER-FAILED` | bản mới nhất `failed` kèm lỗi → lỗi chứa đúng chuỗi lỗi; bản mới nhất `ready` sau một bản hỏng → không có |
| `AN-RENDER-DURATION` | 60 fps, motion-spec 5,0 s, file 5,02 s → lỗi; 5,01 s → không (≤ 1/60 s) |
| `AN-EXTRA-PLACEMENT` | mỗi tài sản đặt thêm một cảnh báo; không chặn chốt |
| `AN-OUT-OF-FRAME` | `by.dx` đưa tâm ra ngoài 1280 → cảnh báo; `to_position = off_right` → không có |
| `AN-STATE-SAME` | khung đặt tài sản ở `idle`, `state_change` sang `idle` → cảnh báo; sang `scale_up` → không có |

Thêm test cho luật `status` (năm trường hợp, đúng thứ tự ưu tiên) và cho điều kiện chốt (đang có bản render chạy → `blockers` có mục; không đổi gì so với bản chốt trước → `nothing_changed`).

Kiểm sai hình dạng (khoá lạ, thiếu khoá, ngoài khoảng, `to_position` lẫn `by`) là `400`/`502`, test ở parser.

## 13. API (tóm tắt, chi tiết ở contract)

Tiền tố `/v1/projects/{id}/animation-production`: `GET /`, `POST /inputs/refresh`, `PUT /model`, `POST /shots/{shot}/generate`, `PUT /shots/{shot}/timeline`, `POST /shots/{shot}/confirm`, `POST /shots/{shot}/render`, `POST /render`, `POST /lock`, `POST /unlock`, `GET /versions/{n}`. Xuất: `documents/animation-production.json`, `documents/shot-status.csv`. Phát file: `/v1/projects/{id}/animation/v{n}/shots/{file}`. Nội bộ: `GET /internal/v1/visual/{id}/animation-production`, `POST /internal/v1/visual/{id}/animation/builds/{n}/result`; orchestrator `POST /internal/v1/projects/{id}/shot-render`; rendering `POST /internal/v1/projects/{id}/animation/timeline-check`.

## 14. Chốt và mở khoá

- `POST /lock {note}`: đọc toàn màn mới, kiểm điều kiện chốt; dựng tài liệu đầy đủ từ `shot_production`; ghi bản chốt. Không có snapshot file: mp4 đã cố định từ lúc render (tên có `_v{k}`, không ghi đè).
- `POST /unlock`: bản nháp `version + 1` chép dòng shot (timeline, ghi chú, bản render đang trỏ). Bước 17 vẫn dùng bản chốt cũ tới lần chốt sau.
- Xoá dự án: xoá dòng ba bảng; rendering xoá `/shared/{id}/animation`.

## 15. Service và việc theo task

| Task | Service | Việc |
|---|---|---|
| T3 | — | soạn lời prompt `shot_timeline` (biến: shot, khung, tài sản, bảng tham số, shot trước, ghi chú), chờ Creator duyệt |
| T4 | rendering | composition `ShotScene`, tách bố cục dùng chung với `StoryboardFrame`, context Part trong kit, nội suy và easing, `state_change`, `timeline-check`, test mỗi loại action + ảnh khung |
| T5 | rendering | handler `render_shot`, ghi file tạm → đổi tên, sự kiện kết quả, loại `render_shot` khỏi phép huỷ saga, xoá thư mục khi xoá dự án, `shared-artifacts.md` |
| T6 | visual-service | ba bảng, domain + máy kiểm, desk (refresh, timeline, confirm, render, chốt, mở khoá), HTTP, route nội bộ, xuất JSON/CSV, đọc cài đặt dự án ở orchestrator |
| T7 | visual-service, llm-service | lượt AI `shot_timeline`, parser, seed prompt; khoá kênh `visual_animation` |
| T8 | orchestrator | `shot_render.go`, route, consumer, DLQ, client gọi visual-service |
| T9 | api-gateway, web-gui | màn bước 16 theo mockup (đã sửa theo §16), route gateway, phát file |

## 16. Đối chiếu mockup (T1) và chỗ phải sửa khi code T9

| Mockup | Contract | Sửa |
|---|---|---|
| Input có `script-final.json` (7) và `voiceover.wav` (16, "giọng chính thức") | shot render không âm thanh; lời dẫn chính thức ghép ở bước 18 (CR-143) | bỏ hai ô; thêm ô `kit`, `render_settings` (câu hỏi Q1) |
| "AI chỉ điền thời điểm, easing và tham số" | thời điểm, easing lấy từ motion-spec đã chốt; AI chỉ điền `params` | sửa câu chữ; bảng "Xem timeline" thêm cột tham số |
| `render_settings` có `format`, `codec`, kích thước cố định | `{quality, width, height, fps, container, codec}` tính từ `render_quality` | đổi tên trường |
| `AN-ASSET` (tsx không dựng được), `AN-STATE` (thiếu state) | bước 15 đã chặn (`AP-PART`, `AP-STATE`); lỗi còn lại thành `AN-RENDER-FAILED` với thông điệp của rendering | dùng mã contract; "Sửa ở bước 15/11" dựa vào `fix_step` |
| `AN-DURATION` cảnh báo, ngưỡng 0,25 s | `AN-RENDER-DURATION` lỗi, ngưỡng một khung hình | bộ dựng tất định nên lệch là lỗi thật |
| `AN-TIMING`, `AN-FPS` (mục "Đạt") | thời điểm đã kiểm ở bước 13 (`MS-TIME-RANGE`); fps lấy từ lệnh | bỏ |
| Tên file `SH-001-v001.mp4` | `SH-001_v1.mp4` | đổi |
| Nút "Dựng lại shot" | `generate` (AI lại) hoặc `render` (chỉ render lại) | tách hai nút; câu hỏi Q4 |

## 17. Rủi ro

- **Bố cục shot lệch khung storyboard:** nếu `ShotScene` không dùng đúng hàm bố cục của `StoryboardFrame`, khung đầu shot sẽ khác khung Creator đã duyệt. Giảm: tách module dùng chung; test so khung 0 của shot với PNG storyboard (cùng input).
- **Đo hộp hình mỗi khung:** `StoryboardFrame` đo bằng `delayRender` một lần. `ShotScene` đo một lần ở khung 0 rồi giữ; tài nguyên đổi kích thước theo state (crossfade) có thể lệch tâm. T4 kiểm.
- **Context Part là đổi kit:** đụng `skeleton.tsx` mà mọi hình dùng. Context vắng thì hành vi phải y như cũ; T4 chạy lại test kit và ảnh thư viện.
- **Tài nguyên tự chạy chuyển động** (`Part motion`, thở, chớp) vẫn chạy khi không có action; có thể khác ý shot tĩnh. Ghi giới hạn; không tắt bừa.
- **Thời gian render:** 1080p60 nặng hơn animatic nhiều; mọi shot đi chung queue `rendering.commands` với `render_scenes` của saga cũ. Hàng dài có thể chạm `ANIMATION_BUILD_TIMEOUT`. Giảm: đo ở T5, chỉnh mặc định; kết quả muộn vẫn được ghi vào nhật ký.
- **Huỷ saga nuốt lệnh `render_shot`** (§11) nếu T5 quên: bản render treo tới hết hạn.
- **Tài liệu không có file tạm thừa:** render hỏng giữa chừng để lại thư mục tạm; T5 dọn thư mục tạm khi lỗi.
- **Chuỗi chốt lại dài:** sửa một tài nguyên phải chốt lại 11 → 15 rồi render lại shot bị ảnh hưởng (đã chấp nhận ở ADR-0062).

## 18. Giả định chưa xác minh và câu hỏi mở

Giả định (T-code phải kiểm, sai thì báo lại trước khi làm tiếp):

- **G1.** Bản chốt `storyboard.json` (rendering `storyboard_versions.document`) giữ đủ `composition` (chủ thể, vật chính, vị trí, góc, `camera_view`), `asset_refs`, `on_screen_text` và `source_versions` của bước 8–10, để visual-service dựng lại `FrameSpec` bằng `BuildFrameSpec`. Đã thấy `BuildFrameSpec` đọc các trường đó từ shot; chưa đọc lược đồ tài liệu chốt.
- **G2.** Đường đọc storyboard của bước sau là `GET /internal/v1/visual/{id}/storyboard?version=` như contract bước 14–15 ghi; chưa đối chiếu với route thật của rendering (`/internal/v1/projects/{id}/storyboard/versions/{n}`).
- **G3.** orchestrator `GET /internal/v1/projects/{id}` trả struct `Project` không có thẻ JSON, nên tên trường có thể là `RenderQuality`, `VideoOutputMode` (chữ hoa) chứ không phải snake_case. **Đã kiểm ở T6:** đúng là `RenderQuality`, `VideoOutputMode` (`services/orchestrator/internal/domain/project.go`, `handleInternalGetProject` ghi thẳng struct); hai cột luôn có giá trị (`DEFAULT '1080p60'`, `DEFAULT 'long'`). visual-service đọc đúng hai khoá này, có test ghim khoá; không cần DTO ở orchestrator.
- **G4.** Hạng (`hero`/`support`) của tài sản trong khung lấy được ở visual-service (dữ liệu tài sản bước 11/12) để gửi trong lệnh; nếu không, rendering tự đọc hạng từ `project_assets` như khi vẽ khung.
- **G5.** File `.tsx` của bước 15 import đúng các module mà host cho phép (`MODULES` của `host.tsx`); rủi ro CR-140 §14 nêu, T4 kiểm trên file thật.
- **G6.** `ANIMATION_BUILD_TIMEOUT` mặc định 30 phút và ngưỡng `AN-RENDER-DURATION` một khung hình là đề xuất, chưa đo.
- **G7.** Bảng ánh xạ `render_quality` → kích thước/fps (§6) là bảng mới; dự án `480p15` render 854×480 (chiều ngang làm tròn chẵn cho h264).

Câu hỏi mở cho Creator:

- **Q1.** Bỏ ô `script-final.json` và `voiceover.wav` khỏi Input của mockup bước 16 (shot không âm thanh, lời dẫn ghép ở bước 18)? Đề xuất: bỏ.
- **Q2.** Cho phép timeline đặt thêm tài sản không có trong khung storyboard (`extra_placements`, có cảnh báo), hay bắt buộc quay về bước 11? Đề xuất: cho phép, vì khung chỉ đặt được hai tài sản mà shot thường cần nhiều hơn.
- **Q3.** Thêm context điều khiển Part vào kit (`skeleton.tsx`) ở CR này để action có `part` chạy được? Không thêm thì mọi action có `part` thành `AN-UNSUPPORTED`. Đề xuất: thêm.
- **Q4.** Áp dụng lượt AI thì tự render ngay (mockup), cộng nút "Render lại" riêng không gọi AI? Đề xuất: có cả hai.
- **Q5.** Dự án video dọc: chặn ở bước 16 (đề xuất), hay render khung ngang có viền?
- **Q6.** Các loại action đề xuất cho motion-spec v2 (`camera`, `turn`, `attach`) có cần mở CR riêng ngay sau CR-146 không?

## 19. Quyết định thiết kế

| # | Quyết định | Lý do |
|---|---|---|
| D1 | visual-service làm chủ tài liệu bước 16 (và 17–21); rendering chỉ render | quyết định 06/12; cùng DB với mọi input; ADR-0063 |
| D2 | AI chỉ điền `params`; thời điểm/easing từ motion-spec | motion-spec đã chốt và đã kiểm thời gian; AI không vẽ |
| D3 | bộ dựng tất định, import tsx bước 15, không tsx tự do | hình trong video là hình đã duyệt; dựng lại ra cùng video |
| D4 | bảng con `shot_production` + nhật ký `animation_builds` | kết quả render về từng shot, không đá `revision` của bản nháp |
| D5 | đường render qua orchestrator, lệnh `render_shot`, queue có sẵn | giống ADR-0061; visual-service không có RabbitMQ |
| D6 | file `_v{k}` không ghi đè, chốt không chép file | mp4 đã cố định từ lúc render |
| D7 | `render_settings` tính từ `render_quality`, chỉ 16:9 | khung storyboard 1280×720 |
| D8 | `AN-RENDER-DURATION` là lỗi | bộ dựng tất định; lệch nghĩa là hỏng và làm lệch bước 18 |
| D9 | xuất thêm `shot-status.csv` đúng 5 cột | Creator đọc đúng mẫu của mình |
