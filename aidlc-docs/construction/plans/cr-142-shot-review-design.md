# CR-142 · Bước 17 Review shot & sửa (shot-review): design (T2)

Trạng thái: **bản nháp, chờ Creator duyệt** · 2026-12-06 · nhánh tài liệu `docs/cr-141-146-design` (code sẽ ở `feature/cr-142-shot-review`)
Mockup: [`cr-142-shot-review-ui-mockup.html`](cr-142-shot-review-ui-mockup.html) (T1). Contract: [`docs/contracts/shot-review-v1.md`](../../../docs/contracts/shot-review-v1.md). Quyết định kiến trúc: [ADR-0064](../../decisions/ADR-0064-shot-review-measured-evidence-and-fix-via-step-16.md) (theo [ADR-0063](../../decisions/ADR-0063-visual-service-owns-steps-16-21-and-deterministic-shot-builder.md), [ADR-0060](../../decisions/ADR-0060-versions-table-holds-draft.md)).

## 1. Mục tiêu

Bước 17 cho Creator xem từng mp4 shot đã chốt ở bước 16, ghi issue (mức, mô tả, cách sửa), gửi shot cần sửa về bước 16, và quyết định shot nào được dựng ở bước 18.

Ba lớp bằng chứng:

1. **Máy đo tất định (không AI):** rendering đo mp4 bằng ffprobe/ffmpeg, trả số liệu thô; visual-service so với timeline/motion-spec/storyboard của shot và sinh issue `source: machine` (luật `RV-M-*`).
2. **Creator xem video**, quyết định Duyệt / Cần sửa / Bị chặn (mặc định Chưa xem), thêm issue tay.
3. **AI gợi ý bằng chữ (tuỳ chọn):** vai `shot_review` nhận motion-spec, timeline JSON và số đo (chữ/JSON), viết issue dễ hiểu + cách sửa; xem trước rồi mới áp dụng; không quyết định duyệt.

AI không đọc ảnh ở CR này; sau này nếu có model đọc ảnh thì thêm lớp 4 mà không đổi schema.

Giới hạn: lỗi thẩm mỹ (như mẫu SR002 "đường chân trời trông như bề mặt cứng"), bố cục, màu chỉ Creator thấy; máy đo và AI đều không thấy.

Không render, không sửa shot ở bước này. Sửa = quay về bước 16 (ADR-0064).

Luồng màn hình theo mockup: 1 Input → 2 Shot (video, số đo, quyết định, chọn shot cho AI; nút AI dưới danh sách) → 3 Issue (bảng = nội dung `shot-review-log.csv`, có issue máy; thêm issue dưới bảng) → 4 Máy kiểm → 5 Chốt (`approval_summary`, tải JSON/CSV, mở khoá, sang bước 18).

Output: `shot-review.json` ở visual-service (`shot_review_versions`), xuất thêm `shot-review-log.csv` đúng mẫu Creator. Không có file trên `/shared`.

## 2. Phụ thuộc và chồng lấn

- **CR-141 (bước 16): chưa code** (design cùng nhánh). Bước 17 đọc bản chốt `animation_production_versions` (cùng DB; nội bộ `GET /internal/v1/visual/{id}/animation-production`), dùng `shots[].render_path`, `version`, `preview_path`, `duration_seconds`, `is_static`, `timeline`, `review_note`, `render_settings`, `source_versions`; phát video qua route phát file của bước 16 (`/v1/projects/{id}/animation/v{n}/shots/{file}`). **CR-142 code sau CR-141.**
  - Chồng lấn giao diện: nút "Sửa ở bước 16" mở màn bước 16 ở shot đó với ghi chú điền sẵn trong hộp "Tạo timeline" (`POST /shots/{shot}/generate {note}` đã có). Cần T9 của CR-141 (hoặc task UI của CR-142) nhận tham số mở shot + ghi chú (đề xuất `?shot=SH-004&from=shot-review`; ghi chú lấy từ `fix_note` của issue qua `GET /v1/projects/{id}/shot-review`). Không đổi backend bước 16.
  - Nếu bước 16 đang chốt, Creator bấm "Mở khoá để sửa" của bước 16 trước (giao diện bước 16 đã có).
  - Rendering: route mới `animation/measure` đặt cạnh `animation/timeline-check` của CR-141 (cùng file adapter); cùng đường `/shared/{id}/animation/`. Bước 16 đã đo `rendered_duration_seconds` từ file (`AN-RENDER-DURATION`); `RV-M-DURATION` đo lại trên chính file bản chốt, nên trùng ý là có chủ đích (bằng chứng độc lập ở bước review).
- **CR-143 (bước 18, edit):** đọc `GET /internal/v1/visual/{id}/shot-review`, chỉ dựng `approval_summary.approved_shots`, lấy mp4 từ `shots[].render_path`; ghim `source_versions.shot_review`. Thay đổi của bản này (thêm `source: machine`, trường `rule`, `shots[].measure`) chỉ là thêm trường mở rộng, không đổi phần CR-143 đọc. Shot không duyệt thì bước 18 bỏ hay chặn: **CR-143 quyết** (câu hỏi Q5).
- **CR-139 (bước 14):** mẫu cho vai AI (`animatic_review`, chỉ đọc chữ), issue có `source`, xem trước rồi áp dụng, lọc issue bằng `/visual/ai-runs/{rid}/reply`.
- **llm-service:** không đổi `/v1/chat`. Chỉ thêm khoá bước `visual_shot_review` vào danh sách bước. CR-141 cũng thêm khoá `visual_animation` vào cùng danh sách → chỉ thêm dòng, merge theo thứ tự.
- **File dùng chung khi code** (như CR-141 §2): `router.go`, `main.go`, `db.go` của visual-service, `api-gateway/src/server.js`, `web-gui` `App.tsx`, `utils/flow.ts`, `llm-service` (`modelcatalog.py`, `library.py`), `docs/contracts/README.md`, `ai-runs-v1.md`, `prompt-library-v1.md`, `aidlc-docs/decisions/README.md`.
- **Số ADR:** ADR-0064 (đã kiểm: số lớn nhất trong `aidlc-docs/decisions/` lúc viết là 0063). CR-143..146 viết song song phải kiểm lại.

## 3. Mẫu của Creator

`docs/document/animation_pipeline_realistic_io_example.md` §18 "Shot review & fixes": `shot-review-log.csv` gồm `issue_id, shot_id, severity, issue, action, status`; giá trị mẫu `severity` ∈ `critical, major, minor`, `status` ∈ `open, closed`. "Hoàn thành khi: không còn lỗi nghiêm trọng chưa xử lý và shot được duyệt để ghép dựng." Schema:

- giữ đúng sáu tên trường của issue; CSV xuất đúng sáu cột;
- thêm `approval_summary` (theo yêu cầu plan) chứa `approved_shots` cho bước 18;
- `issue_id` dạng `SR-001` (mẫu `SR001`), `shot_id` dạng `SH-001` (mẫu `SH003`), theo cách đặt mã của app;
- **mở rộng** ghi rõ trong contract: `status` thêm `fixing`; issue thêm `source` (`creator`, `machine`, `ai`), `rule`, `fix_note`, `render_version`, `created_at`, `closed_at`, `history`; đầu tài liệu thêm `shots[]` (quyết định và số đo từng shot), `version`, `locked_at`, `source_versions`.

## 4. Input, phiên bản, phát hiện đổi

| # | Input | Bước | Chủ | Đọc thế nào | Dùng để |
|---|---|---|---|---|---|
| 1 | `animation-production.json` | 16 | visual-service | cùng DB, bản chốt mới nhất | danh sách shot, mp4, `version` render, `timeline`, `render_settings`, cổng vào |
| 2 | `motion-spec.json` | 13 | visual-service | cùng DB, **bản animation-production ghim** | lịch action cho máy đo; prompt AI |
| 3 | `storyboard.json` | 11 | rendering | HTTP `GET /internal/v1/visual/{id}/storyboard?version=` **bản animation-production ghim** | `on_screen_text` cho luật thời gian đọc; bố cục cho AI (chữ) |
| 4 | `visual-concept.json` | 8 | visual-service | cùng DB, **bản storyboard ghim** | bảng màu, ngôn ngữ hình cho AI (chữ) |
| 5 | số đo mp4 | — | rendering | HTTP `POST /internal/v1/projects/{id}/animation/measure` | luật `RV-M-*`; lưu ở `shots[].measure` |

**`input_refs`**: `{"animation_production": 1, "motion_spec": 2, "storyboard": 3, "visual_concept": 1, "asset_production": 1}`. Chỉ `animation_production` là chọn; các số khác chép từ chuỗi đã ghim để so.

Phát hiện đổi (không xoá gì):

- animation-production có bản chốt mới hơn → ô `stale`, `RV-INPUT-STALE`, nút "Dùng v{m}". Refresh: shot có `render_version` khác → `pending`, đo lại, issue giữ nguyên (kể cả `fixing`) + `history` `rendered` (và `measured` cho issue máy); shot khác giữ quyết định và số đo; shot mới thêm `pending` và đo; shot bị bỏ thì issue của nó thành `RV-SHOT-REF` (Creator đóng hoặc xoá).
- asset-production hay motion-spec có bản chốt mới hơn bản animation-production ghim → `RV-CHAIN` (bước 16 phải chốt lại).
- Không có bản chốt animation-production → cổng vào đóng.

## 5. Cổng vào

Có bản chốt animation-production (`409 inputs_missing` nếu không). Bước 16 chỉ chốt được khi mọi shot đã render khớp (`AN-NOT-RENDERED`), nên bước 17 không tự kiểm lại render. web-gui mở rail bước 17 khi có bản chốt bước 16.

## 6. Máy đo và AI chữ (đã kiểm code)

Đã đọc: `services/llm-service/app/provider.py` (`ChatRequest` chỉ có `user`, `system`; tin nhắn `content` là chuỗi), `services/llm-service/app/modelcatalog.py` (không cờ ảnh), `services/visual-service/internal/adapters/llm/client.go` (gửi `system`, `user` tới `/v1/chat`), `services/visual-service/internal/domain/animatic_prompt_seeds.go` (bước 14 đọc animatic dưới dạng chữ theo giây), `services/rendering/Dockerfile` (có ffmpeg). Kết luận: không có đường gửi ảnh cho model; Creator quyết định không thêm ở CR này.

Chốt (ADR-0064):

1. rendering có route đồng bộ `animation/measure`: `ffprobe` (thời lượng, kích thước, fps, luồng hình/tiếng) + một lượt `ffmpeg` với `blackdetect`, `freezedetect`; trả số liệu thô, không phán quyết, không ghi file.
2. visual-service áp tám luật `RV-M-*` (contract §Máy đo): `NO-VIDEO`, `DURATION`, `FORMAT`, `AUDIO`, `BLACK`, `FREEZE` (đứng yên trong lúc track phải chạy), `ACTION-TIMING` (track lệch lịch action motion-spec, hay kết thúc sau cuối file), `TEXT-TIME` (nhãn `on_screen_text` hiện ngắn hơn thời gian đọc tối thiểu). Mỗi vi phạm thành một issue `source: machine`, `rule` = mã luật; không trùng khi đã có issue chưa đóng cùng shot + luật; máy không tự đóng issue.
3. **Ngưỡng là đề xuất, chưa đo** trên render thật (bảng ở contract); đặt ở cấu hình visual-service.
4. Đo khi refresh gặp render chưa đo, và khi Creator bấm "Đo lại" (`POST /shots/{shot}/measure`). Rendering lỗi → shot có `measure_error`, vẫn review tay được.
5. AI (`shot_review`): prompt chữ/JSON gồm shot ở motion-spec, `timeline` của shot, `on_screen_text` và bố cục storyboard, bảng màu visual-concept, số đo + issue máy, issue đã có, `review_note` bước 16, ghi chú Creator. Reply `{shot_id, issues:[{severity, issue, action}]}`; xem trước rồi áp dụng. Không có trường ảnh ở `/v1/chat`; mọi kênh (`api`, `extension`, `manual`) chạy như vai chữ khác.
6. Giao diện nói rõ: "Máy đo và AI không thấy hình; lỗi thẩm mỹ, bố cục, màu do anh ghi tay."

## 7. Luồng "sửa"

1. Creator thêm issue (hoặc áp dụng issue AI, hoặc dùng issue máy) cho shot, đặt quyết định "Cần sửa"/"Bị chặn".
2. "Sửa ở bước 16": chọn issue (`open`/`fixing` của shot), ghi chú điền sẵn từ "Issue → Cách sửa" → `POST /shots/{shot}/fix` → issue `fixing`, `fix_note` lưu, `history` `fix_requested`. Trả `{fix:{step:16, shot_id, note}}`; web-gui mở bước 16 ở shot đó, hộp "Tạo timeline" điền sẵn ghi chú.
3. Bước 16: mở khoá (nếu đang chốt) → sửa timeline hoặc chạy AI → render lại → chốt lại (v{m}).
4. Bước 17: `RV-INPUT-STALE` → "Dùng v{m}" → shot có render mới về `pending` và được đo lại; issue vẫn `fixing`; issue máy có `history` `measured` ghi luật còn hay hết; cảnh báo `RV-FIX-RENDERED` nhắc xem lại.
5. Creator xem bản mới: lỗi hết → "Đã xử lý" (`closed`); chưa hết → giữ `fixing` hoặc "Mở lại" (`open`) rồi gửi lại. Mọi bước ghi vào `history` (có `render_version`), không xoá; mở khoá chép nguyên sang bản sau.

Lỗi gốc ở bước 11/13/15 (không phải timeline): Creator ghi trong `action`; bước 17 không có nút riêng (câu hỏi Q3). Bước 16 tự có `fix_step` cho các lỗi đó.

## 8. Quyết định mockup để lại (đã chốt theo plan)

- Trạng thái issue `fixing` và cột `source` (Creator/Máy/AI) là **mở rộng** ngoài CSV mẫu; CSV vẫn xuất cột `status` với giá trị thật (`fixing`).
- Luật chốt: chặn khi còn issue critical/major `open` hoặc `fixing` (`RV-BLOCKING-OPEN`, áp cho mọi nguồn, kể cả issue máy); mọi shot phải có quyết định (`RV-UNREVIEWED`, như mockup); **không** bắt mọi shot phải Duyệt; shot Cần sửa/Bị chặn không vào `approved_shots`, chỉ cảnh báo (`RV-NOT-APPROVED`).
- "Duyệt" bị từ chối khi shot còn issue critical/major chưa đóng (`409 shot_has_blocking_issue`; giao diện khoá nút). Issue chặn thêm sau khi đã duyệt → `RV-APPROVE-BLOCKED` (lỗi), quyết định không tự đổi. Issue máy báo sai (ngưỡng chưa chuẩn): Creator đóng ("Đã xử lý") kèm ghi chú.
- Khi shot có render mới (refresh sang bản chốt bước 16 mới), quyết định về "Chưa xem"; issue giữ "đang sửa" tới khi Creator bấm "Đã xử lý".

## 9. Schema, lưu trữ, API

Theo contract: tài liệu `shot-review.json` schema `"1.0"`; bảng `shot_review_versions` (ADR-0060, `next_issue_seq` như `animatic_review_versions`; không bảng con vì không worker nào ghi từng dòng; số đo nằm trong `doc` ở `shots[].measure`); cột `project_visual.shot_review_model`. Route công khai `/v1/projects/{id}/shot-review`: `GET /`, `POST /inputs/refresh`, `PUT /model`, `PUT /shots/{shot}/decision`, `POST /shots/{shot}/measure`, `POST /shots/{shot}/review` (AI), `POST /shots/{shot}/fix`, `POST /issues`, `PUT /issues/{issue}`, `POST /issues/{issue}/close`, `POST /issues/{issue}/reopen`, `DELETE /issues/{issue}`, `POST /lock`, `POST /unlock`, `GET /versions/{n}`. Xuất: `documents/shot-review.json`, `documents/shot-review-log.csv`. Nội bộ: visual-service `GET /internal/v1/visual/{id}/shot-review`; rendering `POST /internal/v1/projects/{id}/animation/measure`.

Vai AI `shot_review`, bước kênh `visual_shot_review`, cờ đang chạy `{scope:"shot_review", key: shot_id}`, hàng đợi theo shot như bước 16. Seed prompt ở `services/visual-service/internal/domain/` (như `animatic_prompt_seeds.go`); lời prompt phải đưa Creator duyệt trước (task soạn lời riêng).

## 10. Máy kiểm, máy đo và test case

Mã, mức, thông điệp ở contract §Máy kiểm (luật của tài liệu, `RV-*`) và §Máy đo (luật sinh issue, `RV-M-*`). Test (mô tả; dữ liệu giả, AI giả):

| Mã | Đạt | Không đạt |
|---|---|---|
| `RV-INPUT-STALE` | ghim v1, chốt mới nhất v1 | ghim v1, bước 16 chốt v2 → lỗi, thông điệp có "v2" |
| `RV-CHAIN` | asset-production ghim = mới nhất | asset-production chốt v2 sau khi bước 16 chốt theo v1 → lỗi |
| `RV-SHOT-REF` | issue SH-004, shot có | refresh sang bản bỏ SH-004 → lỗi ở issue đó |
| `RV-NO-ACTION` | `action` có chữ; issue đã đóng có `action` rỗng | issue `open` `action` = "  " → lỗi |
| `RV-APPROVE-BLOCKED` | shot duyệt, issue major đã đóng | shot duyệt rồi thêm issue critical → lỗi |
| `RV-RENDER-CHANGED` | `reviewed_render_version` = `render_version` | bản sau mở khoá có quyết định trên v1, ghim render v2 (dữ liệu dựng tay) → lỗi |
| `RV-UNREVIEWED` | mọi shot ≠ `pending` | một shot `pending` → chưa xong, chặn chốt |
| `RV-BLOCKING-OPEN` | chỉ còn minor mở | một major `fixing` (kể cả issue máy) → chưa xong, chặn chốt |
| `RV-FIX-RENDERED` | issue `fixing`, render như lúc gửi | refresh đổi render shot → cảnh báo |
| `RV-MINOR-OPEN` | shot duyệt, không minor mở | shot duyệt, minor `open` → cảnh báo, chốt được |
| `RV-NOT-APPROVED` | mọi shot duyệt | SH-004 `revise` → cảnh báo; chốt được; `approved_shots` không có SH-004 |
| `RV-NO-ISSUE` | shot `blocked` có issue mở | shot `revise`, không issue → cảnh báo |
| `RV-NONE-APPROVED` | ≥ 1 shot duyệt | mọi shot `revise` → cảnh báo |
| `RV-M-NO-VIDEO` | `has_video: true` | số đo giả `has_video: false` → issue critical |
| `RV-M-DURATION` | 5,000 s ở lịch 5,0 s, 60 fps | 5,200 s → issue major |
| `RV-M-FORMAT` | 1920×1080 60 fps như `render_settings` | 1280×720 → issue major |
| `RV-M-AUDIO` | `has_audio: false` | `has_audio: true` → issue minor |
| `RV-M-BLACK` | không đoạn đen | đoạn đen 0–0,5 s → issue major |
| `RV-M-FREEZE` | đứng yên 1,5 s ngoài mọi track; shot tĩnh đứng yên cả shot | đứng yên 1,0–2,5 s trong track ACT-002 → issue major |
| `RV-M-ACTION-TIMING` | track = lịch motion-spec | track kết thúc 4,2 s, lịch 3,5 s → issue major; track kết thúc sau cuối file → issue |
| `RV-M-TEXT-TIME` | nhãn 3 từ hiện 2,0 s | nhãn 6 từ hiện 1,2 s → issue minor |

Test khác: đo lại không sinh issue trùng (cùng shot + luật chưa đóng → chỉ thêm `history` `measured`); luật hết vi phạm trên render mới → issue giữ trạng thái, `history` ghi "không còn thấy"; rendering lỗi → `measure_error`, không issue; refresh giữ/đặt lại quyết định và đo shot mới; `fix` đổi trạng thái và `history`; `decision approve` khi còn issue chặn → `409`; reply AI có khoá lạ / `shot_id` khác → `502`; prompt AI không chứa ảnh, có số đo và issue máy; CSV đúng 6 cột; mở khoá chép `history` và `measure`; route `measure` của rendering (đường dẫn ngoài thư mục `400`, file không có `404`, file hỏng `422`, mp4 nhỏ thật có đoạn đen và đoạn đứng yên dựng bằng ffmpeg `lavfi` trong test → số liệu đúng, không ghi file).

## 11. Chốt và mở khoá

- `POST /lock {note}`: đọc toàn màn mới, kiểm điều kiện chốt; dựng tài liệu đầy đủ kèm `approval_summary` (`approved_by: creator`, `approved_at`, `note`). Không có file để chép.
- `POST /unlock`: bản nháp `version + 1` chép `shots` (kể cả `measure`), `issues` (kể cả `history`). Bước 18 vẫn dùng bản chốt cũ tới lần chốt sau.
- Xoá dự án: xoá dòng `shot_review_versions`.

## 12. Service và việc (gợi ý cho tasks)

| Service | Việc |
|---|---|
| — | soạn lời prompt `shot_review` (chữ), chờ Creator duyệt |
| rendering | route `animation/measure` (ffprobe + ffmpeg `blackdetect`/`freezedetect`), test với mp4 dựng trong test |
| llm-service | khoá bước `visual_shot_review` (không đổi `/v1/chat`) |
| visual-service | bảng, domain + máy kiểm + luật máy đo `RV-M-*` (ngưỡng ở cấu hình), desk (refresh, đo, quyết định, issue, fix, chốt, mở khoá), lượt AI + parser + seed, HTTP, nội bộ, xuất JSON/CSV |
| api-gateway, web-gui | màn bước 17 theo mockup (sửa theo §14), route gateway, mở bước 16 với ghi chú |

## 13. Rủi ro

- **Ngưỡng chưa đo:** ngưỡng `RV-M-*` là đề xuất; có thể báo sai (ví dụ shot cố ý đứng yên lâu, nhãn ngắn cố ý) hoặc bỏ sót. Creator đóng issue máy báo sai; chỉnh ngưỡng sau khi đo render thật.
- **Không thấy thẩm mỹ:** máy đo và AI không thấy bố cục, màu, chất liệu; chỉ Creator thấy. Giao diện nói rõ.
- **Khoảng nhãn hiện suy từ timeline, không đo pixel:** nếu bộ dựng bước 16 hiện nhãn khác timeline thì `RV-M-TEXT-TIME` sai. Cỡ chữ thật không đo.
- **Vòng sửa dài:** mỗi lần sửa phải mở khoá → render → chốt bước 16 → refresh bước 17. Đã chấp nhận để giữ ADR-0060.
- **Ghi chú điền sẵn đi qua giao diện:** nếu Creator mở bước 16 bằng đường khác thì không thấy ghi chú; `fix_note` vẫn còn ở bước 17.
- **Đo đồng bộ:** `freezedetect`/`blackdetect` phải giải mã cả file; refresh nhiều shot 1080p60 có thể chậm. Đo khi code, đặt timeout HTTP; nếu chậm thì chia đo theo shot ở giao diện.

## 14. Đối chiếu mockup (T1) và chỗ phải sửa khi code UI

| Mockup | Contract | Sửa |
|---|---|---|
| Mã máy kiểm `SR-OPEN`, `SR-RENDER`, `SR-NO-ACTION`, `SR-UNREVIEWED`, `SR-BLOCKING`, `SR-MINOR-OPEN`, `SR-NOT-APPROVED`, `SR-NO-ISSUE`, `SR-COVERAGE` | `RV-APPROVE-BLOCKED`, `RV-RENDER-CHANGED`, `RV-NO-ACTION`, `RV-UNREVIEWED`, `RV-BLOCKING-OPEN`, `RV-MINOR-OPEN`, `RV-NOT-APPROVED`, `RV-NO-ISSUE`; thêm `RV-INPUT-STALE`, `RV-CHAIN`, `RV-SHOT-REF`, `RV-FIX-RENDERED`, `RV-NONE-APPROVED`; bỏ `SR-COVERAGE` (shot luôn có mục) | đổi mã (tiền tố `RV-` để khỏi lẫn với mã issue `SR-nnn`) |
| Mã issue `SR001` | `SR-001` | đổi |
| Issue chỉ có nguồn Creator/AI | issue `source: machine` kèm `rule` `RV-M-*`, sinh từ máy đo | **thêm**: hiện issue máy trong bảng (nhãn "Máy", mã luật), số đo của shot ở thẻ shot, nút "Đo lại", `measure_error` khi đo lỗi |
| AI nhận khung trích (ảnh) | AI chỉ nhận chữ/JSON (motion-spec, timeline, số đo) | bỏ mọi chỗ nhắc khung/ảnh trong hộp AI và prompt mẫu; câu "AI không thấy hình; lỗi thẩm mỹ do anh ghi tay" |
| Input có `script-final.json` (7) | shot không âm thanh; AI không dùng lời đọc | bỏ ô; prompt mẫu trong mockup bỏ "lời đọc SC-005" |
| Input không có `motion-spec`, `storyboard`, `visual-concept` là bản theo chuỗi | đọc theo bản animation-production/storyboard ghim, không nút "Dùng v2" riêng | ô hiện "theo bước 16" |
| File `renders/shots/SH-004-v001.mp4` | `animation/v{n}/shots/SH-004_v1.mp4` | đổi |
| Reply AI `[{shot_id, severity, issue, action}]` | `{shot_id, issues:[{severity, issue, action}]}` | sửa prompt mẫu |
| Nhãn AI "Chạy AI (Claude)" | kênh/model theo cài đặt | đổi nhãn theo kênh |
| Không có "Mở lại" issue, không có lịch sử issue | `reopen`, `history` | thêm nút "Mở lại", hiện lịch sử khi mở issue |
| Impact "code shot lên bản mới" ở hộp "Sửa ở bước 16" | bước 16 không có code; render lại theo timeline | sửa câu chữ |
| Chốt: chưa có nút khi 0 shot duyệt | `RV-NONE-APPROVED` chỉ cảnh báo | hiện cảnh báo |

## 15. Giả định chưa xác minh và câu hỏi mở

Giả định (task code phải kiểm, sai thì báo lại):

- **G1.** ffprobe/ffmpeg trong image rendering đo được mp4 h264 của bước 16: `ffprobe` trả thời lượng, kích thước, fps, luồng; `blackdetect` và `freezedetect` có trong bản ffmpeg đang cài và xuất đoạn qua log đọc được. Đã thấy ffmpeg trong `services/rendering/Dockerfile`; chưa kiểm bản ffmpeg có hai bộ lọc này.
- **G2.** Ngưỡng đề xuất (lệch thời lượng ≤ 1/fps; đen ≥ 0,1 s, `pix_th` 0,10; đứng yên ≥ 1,0 s, `noise` −60 dB; đọc ≥ max(1,5 s; số từ ÷ 3 từ/giây)) chưa đo trên render thật.
- **G3.** Đo đồng bộ cả shot đủ nhanh cho request refresh (timeout đề xuất 60 s mỗi shot), chưa đo.
- **G4.** Bước 16 có route phát file `/v1/projects/{id}/animation/v{n}/shots/{file}` như contract CR-141 (chưa code).
- **G5.** Khoảng tài sản `target` hiện suy được từ `timeline.tracks` (track ẩn/hiện, độ mờ); tên `type` của các track đó theo motion-spec chưa đối chiếu từng giá trị.
- **G6.** Đường đọc storyboard `GET /internal/v1/visual/{id}/storyboard?version=` (như G2 của CR-141, chưa đối chiếu route thật).

Câu hỏi mở cho Creator:

- **Q1.** Giữ luật "mọi shot phải có quyết định" (mockup) cùng "không bắt mọi shot phải Duyệt"? Đề xuất: giữ.
- **Q3.** Issue có gốc ở bước 11/13/15: cần nút "Sửa ở bước {n}" riêng, hay ghi trong `action` là đủ? Đề xuất: ghi trong `action` (bước 16 đã có `fix_step`).
- **Q5.** (với CR-143) Bước 18 bỏ qua shot không duyệt hay chặn dựng khi thiếu shot? `RV-NONE-APPROVED` nên là lỗi thay vì cảnh báo?
- **Q6.** CSV xuất `fixing` nguyên văn, hay gộp về `open` cho đúng hai giá trị của mẫu? Đề xuất: nguyên văn.
- **Q7.** Mức issue máy (`RV-M-FREEZE`, `RV-M-ACTION-TIMING` là major, chặn chốt) có hợp không, hay để mọi issue máy là minor cho tới khi chỉnh ngưỡng? Đề xuất: giữ như bảng; Creator đóng issue báo sai.

## 16. Quyết định thiết kế

| # | Quyết định | Lý do |
|---|---|---|
| D1 | visual-service làm chủ `shot-review`, bảng `shot_review_versions`, không event | ADR-0063, ADR-0060 |
| D2 | ba lớp: máy đo tất định → issue `source: machine`; Creator xem video và quyết; AI chữ tuỳ chọn chỉ gợi ý issue | không có model đọc ảnh đã xác minh; số đo lặp lại được; Creator quyết duyệt (ADR-0064) |
| D3 | rendering đo mp4 (ffprobe/ffmpeg), đồng bộ, trả số thô, không ghi file; visual-service áp luật | rendering có ffmpeg; luật và ngưỡng nằm ở chủ tài liệu |
| D4 | llm-service không đổi `/v1/chat`; AI không đọc ảnh ở CR này, lớp 4 thêm sau không đổi schema | quyết định Creator; tránh đổi contract chung |
| D5 | sửa = quay về bước 16, không ghi chéo; issue `fixing` + `history` | ADR-0060; Creator thấy lịch sử mỗi lỗi |
| D6 | chặn chốt khi còn critical/major chưa đóng (mọi nguồn); không bắt mọi shot Duyệt; chỉ `approved_shots` sang bước 18 | đúng "Hoàn thành khi" của mẫu và quyết định mockup |
| D7 | render mới → quyết định về "Chưa xem", đo lại, issue giữ `fixing`; máy không tự đóng issue | Creator phải xem bản mới trước khi đóng |
| D8 | mã máy kiểm `RV-*`, luật máy đo `RV-M-*`, mã issue `SR-nnn` | tránh lẫn ba loại mã |
