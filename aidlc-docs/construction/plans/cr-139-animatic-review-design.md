# CR-139 · Bước 14 Animatic & duyệt tiền kỳ (animatic-review) — design (T2)

Trạng thái: **bản nháp, chờ Creator duyệt** · 2026-12-05 · nhánh `feature/cr-139-animatic-review`
Mockup đã chốt: `flow-21-steps-ui-mockup.html`, màn bước 14 (hàm `s14`, dữ liệu `ISS`, modal "Xem đề xuất của AI", "Thêm/Sửa vấn đề", xác nhận "Tạo lại giọng tạm"). Contract: [`docs/contracts/animatic-review-v1.md`](../../../docs/contracts/animatic-review-v1.md). Quyết định kiến trúc: [ADR-0061](../../decisions/ADR-0061-animatic-video-built-by-video-assembly.md).

## 1. Mục tiêu

Bước 14 cho Creator xem cả video ở dạng thô trước khi đầu tư sản xuất: khung tĩnh của storyboard nối theo thời lượng và chuyển cảnh của motion-spec, kèm giọng đọc tạm. Creator ghi vấn đề theo shot (tay hoặc nhờ AI rà), rồi quyết định **Duyệt tiền kỳ** hoặc **Cần sửa**. Chỉ khi bản chốt có quyết định "Duyệt" thì bước 15 mới mở.

Luồng màn hình theo mockup: khối 1 Input → khối 2 Animatic (nút "Dựng animatic", "Tạo lại giọng tạm", trình phát, dải shot, thông tin bản dựng) → khối 3 Vấn đề (nút "AI rà animatic", "+ Thêm vấn đề", bảng vấn đề, "Sửa") → khối 4 Máy kiểm → khối 5 Chốt (quyết định + chốt, tải `animatic-review.json`, mở khoá, sang bước 15).

Output: `animatic-review.json`, lưu ở visual-service; file `animatic/animatic-v{n}.mp4` và `animatic/voiceover-temp-v{n}.wav` trên `/shared/{project_id}/`.

## 2. Phụ thuộc và chồng lấn

- **CR-137 (bước 13, motion-spec): chưa giao.** Code của CR-137 nằm trong worktree `feature-cr-137-motion-planning`, chưa commit. Bước 14 đọc `motion_spec_versions` (bản chốt), dùng `ADR-0060` (bảng `_versions` giữ cả bản nháp) và mẫu chạy AI theo hàng đợi của CR-137. **T3–T7 của CR-139 chỉ bắt đầu sau khi CR-137 được `/deliver` vào `main`**; khi đó merge `main` vào nhánh này. Design này viết theo contract `motion-spec-v1.md` của CR-137 như hiện có trong worktree đó; nếu CR-137 đổi contract trước khi giao, phần §4 và §7 phải đối chiếu lại.
- **CR-138 (luồng 21 bước): đã giao** (ADR-0059). Bước 14 hiện là trang "chưa phát triển"; T6 gắn màn mới vào `FLOW_VIEW` bước 14.
- **Chồng lấn file với CR-137:** cả hai sửa `services/visual-service/internal/adapters/http/router.go`, `cmd/visual-service/main.go`, `internal/adapters/postgres/db.go`, `services/api-gateway/src/server.js`, `services/web-gui/src/App.tsx`, `utils/flow.ts`, `services/llm-service/app/library.py`, `modelcatalog.py`, `docs/contracts/README.md`, `ai-runs-v1.md`, `prompt-library-v1.md`, `aidlc-docs/decisions/README.md`. Chỉ thêm dòng, không sửa cùng hàm; merge sau khi CR-137 vào `main` sẽ xử lý. Số ADR: CR-137 dùng ADR-0060, CR-139 dùng ADR-0061.
- **Thay quyết định cũ:** ADR-0039 chọn animatic phát trong trình duyệt, không có file video. Creator chốt (05/12) animatic là file mp4 do video-assembly dựng → ADR-0061 thay phần animatic của ADR-0039 (phần API ảnh tĩnh chung giữ nguyên).
- **Dùng lại, không làm mới:** giọng tạm = giọng sơ bộ từng câu của bước 6 (ADR-0040, `voice_lines` ở authoring, lệnh `synthesize_lines` ở tts), Creator chốt 05/12. **Không** thêm lệnh tts mới; plan T4 ("tts tạo voiceover-temp.wav") đổi thành: video-assembly ghép file giọng từng câu thành `voiceover-temp`.
- **Khác plan ở chỗ lưu vấn đề:** plan ghi bảng con `animatic_issues`. Theo nguyên tắc đã chốt 05/12 ("bảng con chỉ khi worker cập nhật từng dòng"), vấn đề do Creator/AI sửa nên nằm trong `doc JSONB`. Thứ worker cập nhật là **bản dựng animatic** → bảng con `animatic_builds` (§8).
- **Bước sau phụ thuộc vào đây:** CR-140 (bước 15) chỉ mở khi bản chốt `animatic-review` mới nhất có `decision = "approve"`.

## 3. Mẫu của Creator

Không có mẫu JSON riêng của bước 14 trong repo hay DB (đã kiểm 05/12: `docs/document/*` chỉ có bản `.md`; không DB nào có dữ liệu animatic). Schema dưới đây **dựng từ mockup đã chốt** và mô tả trong `tasks.html` (Creator chốt cách này 05/12). Tên trường theo kiểu các mẫu bước khác (`schema_version`, `project_id`, `document_id`, `status`), các trường của mockup giữ nghĩa: mã `ANI-nnn`, `severity`, `category`, `shot_ids`, `description`, `recommended_action`, `status`, quyết định `approve`/`revise`, `approval`. **Creator duyệt tên trường ở đây.**

## 4. Input & phiên bản

| # | Input | Bước | Chủ | Đọc thế nào | Dùng để |
|---|---|---|---|---|---|
| 1 | `motion-spec.json` | 13 | visual-service | cùng DB, `motion_spec_versions` bản chốt | thứ tự shot, `duration_seconds`, `transition_out`, `narration_sync`, `frame_path`, `script_refs`, `timing.total_planned_seconds` |
| 2 | `storyboard.json` | 11 | rendering | HTTP `GET /internal/v1/visual/{id}/storyboard` | khung tĩnh của shot (đúng bản motion-spec đã ghim: `source_versions.storyboard`), mô tả shot cho AI rà |
| 3 | `script-final.json` | 7 | authoring | HTTP `script-versions/latest` | chữ từng câu (AI rà, giọng tạm) |
| 4 | `visual-concept.json` | 8 | visual-service | cùng DB | chỉ cho AI rà (ngôn ngữ hình, nhịp) |
| 5 | `voiceover-temp.wav` | 14 | bước này | §6 | ô thứ năm của mockup: trạng thái giọng tạm (đủ câu / thiếu câu / đang đọc) |

Storyboard và script không ghim riêng: bước 14 dùng **đúng bản mà motion-spec đã ghim** (`source_versions.storyboard`, `source_versions.script`). Ô input của chúng hiện bản đó; nếu bước trước đã có bản chốt mới hơn thì chip "có v{n}" và thông báo "chốt lại motion-spec ở bước 13" (bước 14 không tự nhảy bản storyboard/script vì shot và thời lượng đến từ motion-spec).

**`input_refs`** (JSONB của bản nháp): `{"motion_spec": 2, "storyboard": 3, "script": 4, "visual_concept": 1}`.

**Phát hiện input đã đổi** (tính mỗi lần đọc toàn màn, không xoá gì):

- motion-spec hoặc visual-concept có bản chốt mới hơn bản ghim → ô input `stale`, nút "Dùng v{n}" (`POST /inputs/refresh`): ghim bản mới, giữ nguyên vấn đề và quyết định; vấn đề trỏ shot không còn thì máy kiểm báo `AR-SHOT-REF`.
- Bản dựng animatic mới nhất không khớp input đang ghim hoặc giọng đã đổi → lỗi `AR-STALE` ("dựng lại").
- Thiếu input (motion-spec chưa chốt): bước không chạy; notice "Chưa chạy được: motion-spec.json chưa chốt ở bước 13" + nút "Mở bước 13".

## 5. Schema animatic-review v1

```text
animatic-review.json
├─ schema_version "1.0", project_id, document_id "animatic-review-v{n}", status in_review|locked
├─ *version, *locked_at, *source_versions {motion_spec, storyboard, script, visual_concept}
├─ animatic                       ← máy (bản dựng) + AI/Creator (summary)
│   ├─ animatic_path              "animatic/animatic-v3.mp4" (dưới /shared/{project_id}/)
│   ├─ voiceover_temp_path        "animatic/voiceover-temp-v3.wav"
│   ├─ duration_seconds           thời lượng file thật (ffprobe)
│   ├─ target_duration_seconds    motion-spec timing.total_planned_seconds
│   ├─ built_at, *build_no
│   ├─ *voice_id
│   ├─ *shots[] {shot_id, start_seconds, end_seconds}   ← dải shot / nhảy tới shot
│   └─ summary                    tóm tắt mạch (AI viết khi rà, Creator sửa)
├─ issues[]
│   ├─ issue_id "ANI-nnn" (máy cấp, không cấp lại)
│   ├─ severity  major|minor
│   ├─ category  clarity|pacing|transition|duration|audio_sync|missing_visual
│   ├─ shot_ids[]
│   ├─ description, recommended_action
│   ├─ status    open|resolved
│   ├─ *source   ai|creator
│   └─ *fix_step 7|11|12|13|null    ← nút "Mở bước {n} ở {shot}"
├─ decision     approve|revise|null
└─ approval     {approved_by "creator", approved_at, note} | null
```

- `category` lấy từ việc chính của bước trong `animation_video_production_pipeline.md` §15: dễ hiểu, nhịp kể, chuyển cảnh, thời lượng, đoạn hình chưa đủ thông tin, cộng `audio_sync` của mockup.
- `severity`: `major` = chặn duyệt (ảnh hưởng hiểu nội dung hoặc cấu trúc); `minor` = sửa được ở sản xuất. Mockup chỉ có hai mức; không thêm `critical`.
- `approval` chỉ có khi chốt; `approved_at` là lúc chốt, `decision` ghi cả khi "Cần sửa" (ghi lại lần duyệt không đạt).

## 6. Giọng tạm (dùng giọng bước 6)

1. Từ motion-spec đã ghim, máy lấy danh sách câu theo thứ tự: mọi `script_refs` của các shot.
2. Nút "Tạo lại giọng tạm" / lần đầu vào màn: visual-service hỏi authoring `POST /internal/v1/authoring/{id}/voice-lines/ensure` `{script_version, line_ids, force, report_only}` (**route mới**): với mỗi câu, so file giọng hiện có với chữ của câu ở bản kịch bản đó và giọng của dự án (`audioIsCurrent`). Câu chưa có / khác chữ / khác giọng / hỏng → đặt `pending` và gọi orchestrator `draft-voice` như bước 6. Trả `{voice_id, lines:[{line_id, state, audio_path, duration_seconds, error}]}`.
3. Ô input "voiceover-temp.wav": `đủ N/N câu` / `đang đọc k/N` / `thiếu k câu` (`state` ≠ `ready`). Màn hình đọc trạng thái này bằng `ensure` với `report_only` (không gửi lệnh đọc khi chỉ mở màn). "Dựng animatic" bị chặn (`voice_not_ready`) khi còn câu chưa `ready`.
4. "Tạo lại giọng tạm" (modal xác nhận, mockup): gọi `ensure` với `{force:true}` → đọc lại mọi câu (cache tts vẫn dùng lại file cũ nếu chữ và giọng không đổi, ADR-0040). Đổi giọng ở bước 6 làm `audioIsCurrent` sai → câu tự về `pending` ở lần `ensure` sau.

**Giới hạn đã biết:** `voice_lines` giữ một bản đọc mỗi câu (theo mã câu). Nếu Creator mở khoá bước 7 và sửa chữ câu, lần `ensure` ở bước 14 (vẫn ghim bản chốt cũ) sẽ đọc lại chữ cũ, và bước 6 thấy câu đó "chưa có giọng". Chuyện này chỉ xảy ra khi kịch bản đang mở khoá; khi kịch bản chốt lại, motion-spec báo input đổi và cả chuỗi theo bản mới.

## 7. Dựng animatic (visual-service → orchestrator → video-assembly)

Đi theo đường của giọng sơ bộ (ADR-0040): visual-service không nói RabbitMQ; orchestrator chuyển lệnh ngoài saga.

```text
web-gui ─ POST /v1/projects/{id}/animatic-review/build ─▶ visual-service
visual-service: kiểm điều kiện, tính kế hoạch dựng (tất định, dưới), ghi animatic_builds(status=pending)
visual-service ─ POST /internal/v1/projects/{id}/animatic ─▶ orchestrator  {build_no, plan}
orchestrator ─ assemble_animatic (video_assembly.commands) ─▶ video-assembly
video-assembly: ffmpeg → /shared/{id}/animatic/animatic-v{n}.mp4 + voiceover-temp-v{n}.wav
video-assembly ─ animatic_assembled | animatic_assembly_failed (orchestrator.events, outbox) ─▶ orchestrator
orchestrator ─ POST /internal/v1/visual/{id}/animatic/builds/{n}/result ─▶ visual-service
```

**Kế hoạch dựng** (visual-service tính, video-assembly làm đúng, không tự suy):

- Shot theo thứ tự motion-spec; `start_seconds(k)` = tổng `duration_seconds` các shot trước. Tổng = `timing.total_duration_seconds`.
- Mỗi shot là khung tĩnh `frame_path` (file thật của storyboard trên `/shared`), giữ `duration_seconds`. Không có khung (shot chưa vẽ) → không dựng, `frames_missing`.
- Chuyển cảnh `cut` = nối thẳng; `fade`/`dissolve` dài `d` = hoà hình giữa hai khung, căn **giữa** ranh giới (bắt đầu ở `start(k+1) − d/2`), nên tổng thời lượng không đổi.
- Giọng: câu theo thứ tự `script_refs` của các shot, mỗi câu một lần (câu thuộc hai shot đặt ở shot đầu). Câu có trong `narration_sync` của shot bắt đầu ở `start(shot) + sync_point_seconds`; câu không có mốc bắt đầu khi câu trước đọc xong, nhưng không sớm hơn `start(shot)`. Câu có mốc sớm hơn lúc câu trước đọc xong vẫn đặt đúng mốc (chồng tiếng) và máy kiểm cảnh báo `AR-VOICE-OVERLAP`. Câu rơi sau khi animatic hết → không dựng (`400`, nêu câu).
- Chữ đè lên hình: `shot_id` và mã câu đang đọc ở góc dưới trái (để ghi vấn đề theo shot khi xem).
- Thông số: cao 480 px, rộng theo tỉ lệ khung (chẵn), 30 fps, h264 + aac; giọng tạm ra wav 48 kHz mono. Đây là bản xem nhịp, không phải bản cuối (pipeline §15 "Lưu ý").

Kết quả trả về: `{build_no, status, animatic_path, voiceover_temp_path, duration_seconds, error}`. visual-service ghi vào `animatic_builds`, rồi (nếu `ready`) chép vào `doc.animatic` của bản nháp. Mỗi lần dựng là một `build_no` mới; file cũ giữ cho tới khi xoá dự án (để "Tải" bản đã chốt vẫn được).

Dựng đang chạy quá 10 phút không có kết quả → coi là hỏng ở lần đọc màn kế tiếp (`build_timeout`), cho dựng lại.

## 8. Lưu trữ (visual-db)

**`animatic_review_versions`** (theo ADR-0060, như `motion_spec_versions`): `project_id, version, status draft|locked, doc JSONB, input_refs JSONB, next_issue_seq, revision, note, created_at, updated_at, locked_at, locked_by`. Chỉ mục duy nhất một phần một bản nháp mỗi dự án. Cột `project_visual.animatic_review_model`.

**`animatic_builds`** (worker cập nhật từng dòng): `project_id, build_no, status pending|running|ready|failed, plan JSONB, input_refs JSONB (motion_spec, storyboard, script, voice_hash, voice_id), animatic_path, voiceover_temp_path, duration_seconds, error, requested_at, finished_at`. Khoá `(project_id, build_no)`. `voice_hash` = hash của (`line_id`, `audio_path`) các câu dùng trong bản dựng — đổi giọng hay đọc lại câu là đổi hash.

Xoá dự án xoá mọi dòng của hai bảng; file trong `/shared/{id}/animatic/` đi theo thư mục dự án (ADR-0041).

## 9. AI rà animatic (mẫu CR-119: một nút, xem trước rồi áp dụng)

- Vai `animatic_review`, bước kênh **`visual_animatic`** (mới), qua `/v1/projects/{id}/visual/ai-runs` ([`ai-runs-v1.md`](../../../docs/contracts/ai-runs-v1.md)). Seed prompt ở authoring-service (§T3: nháp cho Creator duyệt trước khi sửa seed).
- AI **không xem video**. Nó đọc: shot theo thứ tự (mô tả storyboard, thời lượng, chuyển cảnh, hành động, `start/end_state`), chữ từng câu và lúc câu được đọc trong bản dựng (từ kế hoạch dựng + `duration_seconds` thật của file giọng), `target_duration_seconds`, ngôn ngữ hình (nhịp), vấn đề đang có (để không lặp), ghi chú của Creator.
- Reply: `{"summary": "...", "issues":[{severity, category, shot_ids, description, recommended_action, fix_step}]}`. Khoá lạ, giá trị ngoài danh sách, `shot_ids` rỗng → `502`, không ghi. `shot_ids` không có trong motion-spec → giữ lại, máy kiểm báo `AR-SHOT-REF`.
- Xem trước (modal "Xem đề xuất của AI"): danh sách đề xuất có ô chọn + summary mới; đề xuất trỏ shot không có được đánh dấu (`unknown_shots`). Áp dụng thêm mọi vấn đề trong câu trả lời (cấp `ANI-nnn`, `source: ai`, `status: open`) và thay `summary`; không sửa hay xoá vấn đề cũ. Ô chọn làm ở giao diện: bỏ mục không chọn (và giữ summary cũ nếu Creator không chọn summary mới) bằng cách gửi lại câu trả lời đã lọc qua `/visual/ai-runs/{rid}/reply` rồi mới áp dụng; API lượt chạy không đổi. Bản nháp đã đổi sau xem trước → `409 draft_changed_since_preview`.
- Chỉ chạy khi có bản dựng `ready` khớp input (không `AR-STALE`), vì AI đọc thời điểm câu của bản dựng.

## 10. Máy kiểm (tất định)

| Mã | Mức | Luật | Thông điệp |
|---|---|---|---|
| `AR-INPUT-STALE` | lỗi | input ghim = bản chốt mới nhất | "{file} đã có v{m}, bước này đang dùng v{n}. Bấm “Dùng v{m}”." |
| `AR-NO-ANIMATIC` | lỗi | có bản dựng `ready` | "Chưa có animatic. Bấm “Dựng animatic”." |
| `AR-STALE` | lỗi | bản dựng mới nhất `ready` khớp `input_refs` và `voice_hash` hiện tại | "Animatic dựng từ motion-spec v{a}, đang có v{b}. Dựng lại." / "Giọng tạm đã đổi sau lần dựng. Dựng lại." |
| `AR-SHOT-REF` | lỗi | mọi `shot_ids` có trong motion-spec đã ghim | "{issue} trỏ {shot} không có trong motion-spec v{n}." |
| `AR-OPEN-MAJOR` | lỗi khi `decision = approve` | không còn vấn đề `major` đang `open` | "{issue} (major) còn mở: không duyệt được, chỉ chọn “Cần sửa”." |
| `AR-DECISION` | lỗi | có `decision` trước khi chốt | "Chọn “Duyệt tiền kỳ” hoặc “Cần sửa” trước khi chốt." |
| `AR-REVISE-EMPTY` | lỗi | `decision = revise` thì có ít nhất một vấn đề `open` | "Chọn “Cần sửa” thì ghi ít nhất một vấn đề đang mở." |
| `AR-DURATION` | cảnh báo | `|duration − target| ≥ 0,1 s` | "Animatic {a} s, mục tiêu {b} s (lệch {p} %)." |
| `AR-VOICE-OVERLAP` | cảnh báo | câu bắt đầu trước khi câu trước đọc xong | "{shot} · {line2} bắt đầu {t} s, {line1} còn đọc tới {e} s." |
| `AR-VOICE-OVERRUN` | cảnh báo | lời của shot đọc quá hết shot (sang shot sau) | "{shot} · lời đọc tới {e} s, shot hết ở {d} s." |

Số trong thông điệp kiểu Việt (dấu phẩy). Lỗi chặn chốt; cảnh báo không chặn. Khác motion-spec, tài liệu này không có `review.comments`: việc cần sửa đã nằm trong `issues`, nên cảnh báo còn lại lúc chốt chỉ hiện trên màn, không đưa vào JSON xuất.

**Điều kiện chốt** (`blockers[]`): có bản nháp; motion-spec đã chốt; không lỗi máy kiểm; không có bản dựng hay lượt AI đang chạy; khác bản chốt trước.

## 11. Gate sang bước 15

- Route nội bộ `GET /internal/v1/visual/{id}/animatic-review` trả bản chốt mới nhất (`decision`, `approval`).
- Bước 15 (CR-140) chỉ chạy khi bản chốt mới nhất có `decision = "approve"` **và** motion-spec mà nó ghim là bản chốt mới nhất. Mở khoá bước 14 không xoá bản chốt cũ, nhưng bản nháp mới chưa chốt thì bước 15 vẫn đọc bản chốt cũ (nhất quán với các bước khác).
- web-gui: nút "Sang bước 15" chỉ hiện khi chốt với "Duyệt"; chốt với "Cần sửa" hiện notice "Tiền kỳ chưa duyệt. Sửa theo vấn đề rồi mở khoá để duyệt lại." Bước 15 trên `StepRail` khoá tới khi có bản duyệt.

## 12. API công khai (tóm tắt, chi tiết ở contract)

Tiền tố `/v1/projects/{id}/animatic-review`: `GET /` (toàn màn), `POST /inputs/refresh`, `POST /voice` (`{force}`), `POST /build`, `PUT /summary`, `POST /issues`, `PUT /issues/{issue}`, `DELETE /issues/{issue}`, `POST /review` (lượt AI), `PUT /decision`, `POST /lock`, `POST /unlock`, `GET /versions/{n}`, `PUT /model`. Xuất file `GET /v1/projects/{id}/documents/animatic-review.json`. Phát file `GET /v1/projects/{id}/animatic/{file}` (api-gateway, chỉ tên `animatic-v{n}.mp4` / `voiceover-temp-v{n}.wav`, có Range, kiểm nằm trong `/shared/{id}/animatic/`).

## 13. Service và việc theo task

| Task | Service | Việc |
|---|---|---|
| T3 | authoring (seed) | Nháp prompt `animatic_review` → Creator duyệt câu chữ |
| T4 | authoring, orchestrator, video-assembly | `voice-lines/ensure`; relay `POST /internal/v1/projects/{id}/animatic` + lệnh `assemble_animatic`/sự kiện `animatic_assembled`, `animatic_assembly_failed`; ffmpeg dựng mp4 + wav; test |
| T5 | visual-service, llm-service | 2 bảng; domain kế hoạch dựng + máy kiểm; HTTP; lượt AI qua ai-runs; bước kênh `visual_animatic`; test (AI giả) |
| T6 | web-gui, api-gateway | màn `/animatic` theo mockup; route gateway + phát file; `flow.ts`, `App.tsx` |
| T7 | — | rebuild các service đổi, smoke (AI giả, giọng có sẵn), dọn dữ liệu test |

Plan gốc ghi T4 là "tts + video-assembly"; theo §6, tts **không đổi**, thay vào đó authoring và orchestrator có thêm route.

## 14. Rủi ro

- **ffmpeg xfade với nhiều khung**: dựng bằng một filtergraph dài; với > 60 shot có thể chậm. Cách làm: mỗi shot thành clip ngắn rồi nối/xfade theo cặp; thời gian chờ ffmpeg theo `ffmpeg Execution Timeout` hiện có của video-assembly.
- **Khung storyboard chưa vẽ**: chặn dựng (`frames_missing`), liệt kê shot thiếu; không dùng ảnh giả.
- **CR-137 đổi contract trước khi giao**: đối chiếu lại §4, §7 khi merge.
