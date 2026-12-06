# CR-145 · Bước 20 QC cuối (final-qc): design (T2)

Trạng thái: **bản nháp, chờ Creator duyệt** · 2026-12-06 · nhánh tài liệu `docs/cr-141-146-design` (code sẽ ở `feature/cr-145-final-qc`)
Mockup: [`cr-145-final-qc-ui-mockup.html`](cr-145-final-qc-ui-mockup.html) (T1). Contract: [`docs/contracts/final-qc-v1.md`](../../../docs/contracts/final-qc-v1.md). Quyết định kiến trúc: [ADR-0067](../../decisions/ADR-0067-final-qc-deterministic-gate-measured-by-video-assembly.md) (theo [ADR-0063](../../decisions/ADR-0063-visual-service-owns-steps-16-21-and-deterministic-shot-builder.md), [ADR-0060](../../decisions/ADR-0060-versions-table-holds-draft.md), [ADR-0061](../../decisions/ADR-0061-animatic-video-built-by-video-assembly.md), [ADR-0064](../../decisions/ADR-0064-shot-review-measured-evidence-and-fix-via-step-16.md), [ADR-0066](../../decisions/ADR-0066-sound-mix-from-picture-lock-and-licensed-audio-library.md)).

## 1. Mục tiêu

Bước 20 kiểm video cuối (hình + tiếng của bước 19) theo một danh mục cố định bốn nhóm Content / Picture / Audio / Technical, ghi lỗi, và ra quyết định `pass` / `pass_with_notes` / `fail`. Bước 21 chỉ mở khi bản chốt là `pass` hoặc `pass_with_notes`.

- **Máy đo** mọi thứ đo được trên chính file phát hành (thông số luồng, loudness, true peak, khung đen, tiếng khớp hình), so với platform-spec lấy từ dự án; giấy phép audio so với ảnh chụp trong bản chốt sound-mix.
- **AI chỉ gợi ý** đối chiếu claim khoa học trong lời đọc với research-dossier và việc câu hỏi trung tâm có được trả lời. AI không tick, không đọc ảnh/video (chỉ chữ/JSON).
- **Creator tick** mục nội dung, hình và "voice-over rõ"; ghi lỗi; chấp nhận lỗi `minor` kèm ghi chú.
- **Gate do máy suy ra** từ kết quả mục và lỗi; Creator xác nhận khi chốt.
- **Chưa làm:** sổ quyền sử dụng asset hình (ngoài giấy phép audio bước 19); máy luôn báo `FQ-RIGHTS-NOT-COVERED` để không ai tưởng đã kiểm.

Luồng màn hình theo mockup: 1 Input → 2 Đối chiếu nội dung (nút AI sau input) → 3 Danh mục kiểm 4 nhóm → 4 Vấn đề → 5 Quyết định và khoá bước 21 → 6 Chốt.

Output: `final-qc.json` ở visual-service (`final_qc_versions`, `final_qc_measures`), xuất thêm `final-qc-report.md` đúng khuôn mẫu Creator. Bước này không ghi file vào `/shared`.

## 2. Phụ thuộc và chồng lấn

- **CR-144 (bước 19): chưa code** (design cùng nhánh). Bước 20 đọc bản chốt `sound_mix_versions` (cùng DB; nội bộ `GET /internal/v1/visual/{id}/sound-mix`): `video_with_final_audio_path`, `audio_tracks[].license_ref` và `.license` (ảnh chụp lúc chốt), `measurements.clarity[]`, `source_versions`. Đã kiểm: mọi trường có trong `sound-mix-v1.md`. **CR-145 code sau CR-144.**
- **Hàm đo dùng chung với 144-T5:** CR-144 đặt true peak (`ebur128=peak=true`) ở `services/video-assembly/adapters/qc/ffmpeg_probe.py`. 145-T5 dùng lại hàm đó, mở rộng `probe_publish_attributes` (thêm `codec_name`, `profile`, luồng tiếng, `start_time`, `bit_rate`, `has_audio`) và thêm `detect_black_segments`. Không viết hàm đo lần hai. `qc_rules.py` **không** được gọi (luật ở visual-service như CR-144 §9); chỉ giá trị mặc định và dung sai được dùng lại (−14 LUFS, 1,5 LU, fps ± 0,5, bảng `QUALITY_FRAME_SIZE`). Nếu 144-T5 chưa merge khi 145-T5 chạy thì 145-T5 phải chờ (sửa cùng file).
- **CR-143 (bước 18):** đọc bản edit-manifest mà sound-mix ghim (cùng DB) để lấy `narration.script_version`, `narration.lines[]`, `timeline.clips[]` (`transition_out`, mốc shot).
- **CR-142, CR-141:** không đọc trực tiếp; `FQ-CHAIN` so số trong `source_versions` của sound-mix với bản chốt mới nhất. Ngưỡng khung đen dùng đúng tham số `RV-M-BLACK` của CR-142 (0,1 s, `pix_th` 0,10) để hai bước không mâu thuẫn.
- **CR-141, lệch đã phát hiện:** `animation-production-v1.md` ghi đọc `render_quality`, `video_output_mode` từ `GET /internal/v1/projects/{id}`, nhưng route này trả `domain.Project` **không có thẻ `json`**, nên khoá thật là `RenderQuality`, `VideoOutputMode` (Go không khớp `render_quality` với `RenderQuality` vì khác dấu gạch dưới). Task code của CR-141 phải đọc đúng khoá; contract CR-141 không thuộc task này nên không sửa — báo để người chạy plan xử lý.
- **CR-146 (bước 21):** gọi `FinalQCGate` (cùng DB) ở cổng vào, trả `409 final_qc_not_passed` khi đóng; đưa `final-qc-report.md` vào gói "Archive" của mẫu bàn giao; dùng `decision`, `issues` (`accepted`) cho ghi chú phát hành. Mockup bước 21 cần nêu: mở khoá QC đã chốt thì bước 21 khoá lại và gói đã xuất thành cũ (mockup bước 20 đã có câu này). Hạn giấy phép: bước 20 kiểm lại lúc chốt (`FQ-LICENSE`, `FQ-LICENSE-SOON`); câu hỏi Q6 của CR-144 (bước 21 có kiểm lại lúc đăng không) vẫn là của CR-146.
- **orchestrator, video-assembly:** thêm cặp lệnh/sự kiện ngoài saga thứ năm (`measure_final_video`) cùng file với CR-141/143/144: orchestrator `internal/adapters/amqp/consumer.go`, `adapters/http/router.go`, `adapters/visual/client.go`, `cmd/orchestrator/main.go`; video-assembly `adapters/messaging/consumer.py`, `main.py`. Chỉ thêm nhánh; merge theo thứ tự CR.
- **Route QC cũ của orchestrator** (`GET /v1/projects/{id}/qc-report`, QC của saga `assemble_video` cũ dùng `qc_rules.evaluate_all`): không dùng lại, không đổi. Bước 20 là tài liệu khác của visual-service.
- **web-gui:** `utils/flow.ts`, `context/ProjectFlowContext.tsx`, `App.tsx` cũng được CR-141..144 và CR-146 sửa (mỗi bước thêm một cờ chuỗi). Chỉ thêm.
- **File dùng chung khi code:** `router.go`, `main.go`, `db.go` của visual-service, `api-gateway/src/server.js`, `docs/contracts/README.md`, `aidlc-docs/decisions/README.md`. Không đụng authoring, llm-service (trừ seed prompt qua route có sẵn), tts, rendering.
- **Số ADR:** ADR-0067 (đã kiểm: số lớn nhất trong `aidlc-docs/decisions/` lúc viết là 0066; không worktree nào khác có 0067). CR-146 viết song song phải dùng 0068 hoặc kiểm lại.

## 3. Mẫu của Creator

`docs/document/animation_pipeline_realistic_io_example.md` mục 21 "Final quality control":

| Mẫu | Schema | Ghi chú |
|---|---|---|
| input "video hình + tiếng hoàn chỉnh" | `video_path` | `video_with_final_audio_path` của sound-mix ghim |
| input "creative brief" | `evidence` của C-01, input AI | phần `brief` và `story` của kịch bản chốt (câu hỏi trung tâm nằm ở `story.question`, không ở brief) |
| input "QC checklist" | danh mục cố định §5 | |
| `Content:` / `Picture:` / `Audio:` / `Technical:` | `checklist.content|picture|audio|technical` | tên nhóm của mẫu, viết thường |
| `- [x]` / `- [ ]` | `checked` (+ `result` chi tiết) | `checked = result ∈ {pass, accepted}` |
| "Câu hỏi trung tâm được trả lời" | `C-01` | |
| "Các claim khoa học đã được đối chiếu với nguồn" | `C-02` | |
| "Không có khung đen ngoài chủ ý" | `P-01` | |
| "Kiểm tra chuyển cảnh ở SH005" | `P-03` "Kiểm tra chuyển cảnh" | tổng quát hoá; danh sách chuyển cảnh thật trong `evidence` |
| "Voice-over rõ" | `A-01` | |
| "Không clipping nghe thấy" | `A-02` | |
| "Xác nhận độ phân giải/frame rate theo nền tảng" | `T-01`, `T-02` | tách hai mục để mỗi mục một số đo |
| `Decision: HOLD …` | `decision.gate = hold`, `decision.text` | `hold` là trạng thái bản nháp |
| "lỗi đã được sửa, xác nhận" | `issues[]` | **mở rộng** |
| output `final-qc-report.md` | `GET …/documents/final-qc-report.md` | đúng khuôn, thêm khối `Notes:` khi có lỗi chấp nhận |

Mở rộng ghi rõ trong contract: `issues`, `content_review`, `platform_spec`, `measurements`, `version`, `locked_at`, `source_versions`; trường mục `kind`, `result`, `rule_code`, `measured`, `expected`, `evidence`, `message`, `issue_ids`, `note`, `checked_by/at`; mục `C-03`, `P-02`, `A-03`, `A-04`, `T-03`, `T-04` (từ mockup) và `A-05` (thêm).

## 4. Input, phiên bản, phát hiện đổi

| # | Input | Bước | Chủ | Đọc thế nào | Dùng để |
|---|---|---|---|---|---|
| 1 | `sound-mix.json` | 19 | visual-service | cùng DB, bản chốt mới nhất | video cuối, giấy phép, clarity, chuỗi |
| 2 | `edit-manifest.json` | 18 | visual-service | cùng DB, đúng bản sound-mix ghim | câu lời dẫn, mốc shot, chuyển cảnh |
| 3 | kịch bản chốt (brief, facts, story, lời đọc) | 2–7 | authoring | `GET /internal/v1/authoring/{id}/script-versions/latest`; chỉ dùng khi bản mới nhất = bản chuỗi ghim (ngược lại đã là `FQ-CHAIN`) | C-01, C-02, C-03, AI |
| 4 | platform-spec | — | orchestrator | `GET /internal/v1/projects/{id}` + `GET /internal/v1/formats/{format_id}?version=` | T-01…T-04 |
| 5 | số đo video cuối | 20 | video-assembly | lệnh `measure_final_video` (§7) | mục máy |

**`input_refs`**: `{"sound_mix": 1, "edit_manifest": 1, "shot_review": 1, "animation_production": 1, "motion_spec": 2, "script": 4, "platform_spec": "<băm>"}`. Chỉ `sound_mix` là chọn; số khác chép từ `source_versions` của sound-mix ghim.

Mockup có ô `approved-final-video.mp4`, `sound-mix.json`, `script-final.json`, `research-dossier.json v2`, `platform-spec`: gộp video vào ô sound-mix (cùng một bản chốt); research-dossier không có phiên bản riêng (là phần `facts` của kịch bản chốt), nên ô "Kịch bản chốt v{n}" nêu cả số câu và số dữ kiện.

Phát hiện đổi (không xoá gì):

- sound-mix có bản chốt mới hơn → `FQ-INPUT-STALE`, nút "Dùng v{m}". Refresh: gửi lượt đo mới; mục Creator/AI về `pending` (ghi chú giữ); issue `accepted` về `open` (ghi chú giữ, Creator chấp nhận lại nếu vẫn đúng); issue máy tính lại sau khi đo; `content_review` giữ, thành `FQ-AI-STALE` nếu kịch bản đổi. Đúng hộp xác nhận "Dùng v2" của mockup.
- Chuỗi phía trên đổi → `FQ-CHAIN` ("Mở bước {n}").
- Platform-spec đổi (Creator đổi chất lượng render hay định dạng) → `FQ-SPEC-STALE`, nút "Dùng thông số mới"; số đo thô không cần đo lại, chỉ tính lại luật.
- Không có bản chốt sound-mix → cổng đóng (`409 inputs_missing`).

## 5. Danh mục và ngưỡng

Mockup có 14 mục; chốt **15 mục** (thêm `A-05` âm thanh khớp hình vì số đo có sẵn trong cùng lượt đo và lệch tiếng-hình là lỗi phát hành thật). Thứ tự và ID theo dòng của mẫu Creator, nên khác mockup ở nhóm Audio (§13).

| Mã | Câu | Loại | Bắt buộc | Kiểm bằng | Ngưỡng | Nguồn ngưỡng |
|---|---|---|---|---|---|---|
| C-01 | Câu hỏi trung tâm được trả lời | ai | có | Creator tick; gợi ý AI | — | — |
| C-02 | Các claim khoa học đã được đối chiếu với nguồn | ai | có | Creator tick; gợi ý AI | — | — |
| C-03 | Lời đọc khớp kịch bản đã chốt | máy | có | `FQ-NARRATION`: bản kịch bản, đủ câu, đúng thứ tự | khớp tuyệt đối | dữ liệu chuỗi |
| P-01 | Không có khung đen ngoài chủ ý | máy | có | `FQ-BLACK` (`blackdetect`) | đoạn ≥ 0,1 s, `pix_th` 0,10 | **đề xuất, chưa đo**; cùng `RV-M-BLACK` (CR-142) |
| P-02 | Hình đúng ngôn ngữ hình ảnh đã chốt, không lỗi hiển thị | creator | có | Creator tick | — | — |
| P-03 | Kiểm tra chuyển cảnh | creator | có | Creator tick; `evidence.transitions` | — | — |
| A-01 | Voice-over rõ | creator | có | Creator tick; `evidence.clarity` từ sound-mix | — | bước 19 đã chặn < 6 LU |
| A-02 | Không clipping nghe thấy | máy | có | `FQ-TRUE-PEAK` trên luồng aac | ≤ −1,0 dBTP | **đề xuất, chưa đo**; `FINAL_QC_TRUE_PEAK_MAX_DBTP`, cùng mặc định sound-mix |
| A-03 | Độ to đúng mục tiêu nền tảng | máy | có | `FQ-LOUDNESS` | −14 LUFS ± 1,5 LU | **đề xuất, chưa đo**; `FINAL_QC_LOUDNESS_*`, cùng mặc định `QCThresholds` và `LOUDNORM_FILTER` hiện có; không có trường loudness theo nền tảng trong hệ thống |
| A-04 | Giấy phép nhạc và hiệu ứng còn hiệu lực | máy | có | `FQ-LICENSE` trên ảnh chụp giấy phép | hạn ≥ hôm nay; cảnh báo 30 ngày | `FINAL_QC_LICENSE_WARN_DAYS` đề xuất |
| A-05 | Âm thanh khớp hình | máy | có | `FQ-AV-SYNC` | lệch ≤ 0,02 s; thời lượng ≤ 1/fps | **đề xuất, chưa đo**; cùng `SOUND_MIX_AV_OFFSET_TOLERANCE_SECONDS` |
| T-01 | Độ phân giải theo nền tảng | máy | có | `FQ-RESOLUTION` | bằng `width × height` của `RenderQuality` | **platform-spec** (dự án) |
| T-02 | Frame rate theo nền tảng | máy | có | `FQ-FPS` | ± 0,5 fps của `RenderQuality` | **platform-spec**; dung sai của `check_publish_attributes` |
| T-03 | Codec và định dạng file theo nền tảng | máy | có | `FQ-CODEC` | h264, yuv420p, aac 48 kHz, mp4 +faststart | cố định theo đường dựng bước 18–19; `QC_REQUIRED_PIX_FMT`, `QC_REQUIRE_FASTSTART` hiện có |
| T-04 | Thời lượng nằm trong khoảng của định dạng video | máy | không | `FQ-DURATION-RANGE` (cảnh báo) | `min_seconds`–`max_seconds` | **platform-spec** (`video_formats`) |

Mockup ghi "26,0 s · cho phép 20 đến 30 s" và "1080p 30 fps": minh hoạ. Định dạng có sẵn là phút (`quick_explainer_3min` 180–300 s, `visual_first_7min` 360–480 s, `case_study_essay_8min` 420–560 s), chất lượng mặc định `1080p60`. T-04 để không bắt buộc vì video thử ngắn sẽ luôn trượt và `video_formats` là hình dạng nội dung, không phải luật của nền tảng.

"Mục tiêu −14 LUFS của YouTube" là con số thường được nêu, **chưa xác minh** từ tài liệu chính thức trong task này; nó trùng mặc định hiện có của hệ thống nên giữ làm đề xuất.

## 6. Platform-spec

### 6.1 Đã kiểm gì

- `services/orchestrator/internal/adapters/postgres/db.go`: bảng `video_formats (format_id, version, name, min_seconds, max_seconds, beats, updated_at)`; `projects.video_format_id`, `projects.video_format_version`. **Không có** độ phân giải, fps, bitrate, codec, loudness.
- `project_repository.go`: `GetVideoFormat(formatID, version)` (`""` → `DefaultVideoFormatID`, `version ≤ 0` → mới nhất), `ListVideoFormats`, `SaveVideoFormat`.
- `adapters/http/router.go`: `GET /internal/v1/projects/{project_id}` (`handleInternalGetProject` ghi thẳng `domain.Project`) và `GET /internal/v1/formats/{format_id}?version=` (`handleInternalGetFormat`, `domain.VideoFormat` có thẻ `json`: `id`, `name`, `version`, `min_seconds`, `max_seconds`, `beats`).
- `domain/project.go`: `RenderQuality` (`480p15`, `720p30`, `1080p60`, `4k60`, mặc định `1080p60`), `VideoOutputMode` (`long`, `short`). `Project` không có thẻ `json` → khoá JSON là tên field Go. authoring-service đọc route này bằng struct riêng cùng tên field (`internal/adapters/orchestrator/client.go`).

### 6.2 Quyết định (ADR-0067 P1)

Không thêm route ở orchestrator. visual-service dựng `platform_spec` (bảng trong contract) từ hai route có sẵn + bảng kích thước/fps (cùng bảng bước 16) + thông số cố định của đường dựng + biến môi trường. Route mới chỉ đáng làm khi có dữ liệu mới (trường nền tảng, bitrate, loudness theo nền tảng) — câu hỏi Q2.

Phần việc còn lại ở orchestrator cho 145-T4 (§16): route + chuyển lệnh/sự kiện đo (§7) và một test ghim các khoá JSON `RenderQuality`, `VideoOutputMode`, `VideoFormatID`, `VideoFormatVersion` của `GET /internal/v1/projects/{id}` (đổi tên field Go hiện sẽ gãy bên đọc mà không báo).

## 7. Đường đo

### 7.1 Chọn gì và vì sao

- video-assembly **không có HTTP** (không có framework web trong service; chỉ consumer RabbitMQ) — "route đo" của plan 145-T5 không làm được nếu không thêm server web vào service. visual-service không mount `/shared`, không có ffmpeg.
- Đo video 3–9 phút (giải mã toàn bộ để tìm khung đen, `ebur128` true peak) mất cỡ chục giây tới vài phút (chưa đo) → không hợp với request HTTP đồng bộ.
- Vì vậy: lệnh `measure_final_video` qua orchestrator, như `assemble_animatic`, `assemble_picture_lock`, `mix_audio` (ADR-0067 M1). Số đo của sound-mix không đủ (đo trên wav, thiếu codec, pix_fmt, +faststart, khung đen).

### 7.2 Luồng

```text
web-gui ─ POST /v1/projects/{id}/final-qc/inputs/refresh | /measure ─▶ visual-service
visual-service: ghi final_qc_measures(pending)
visual-service ─ POST /internal/v1/projects/{id}/final-qc-measure {measure_no, plan} ─▶ orchestrator
orchestrator ─ measure_final_video (commands.direct / video_assembly) ─▶ video-assembly
video-assembly: ffprobe + ffmpeg, không ghi file
video-assembly ─ final_video_measured | final_video_measure_failed (outbox) ─▶ orchestrator
orchestrator ─ POST /internal/v1/visual/{id}/final-qc/measures/{m}/result ─▶ visual-service
```

Nơi cần sửa (chỉ thêm, theo mẫu sound-mix):

- **video-assembly** (145-T5): `adapters/qc/ffmpeg_probe.py` mở rộng (thông số luồng hình + tiếng, `bit_rate`, `has_audio`; `detect_black_segments` bằng `blackdetect=d=…:pix_th=…:pic_th=…`; dùng true peak của 144-T5); `adapters/messaging/final_qc_measure.py` (handler inbox/outbox như `AssembleAnimaticCommandHandler`, kiểm `video_path` dưới `/shared/{id}/sound/`); đăng ký `measure_final_video` trong dispatcher; không ghi file nên không đổi `purge_project_artifacts`.
- **orchestrator** (145-T4): `application/final_qc_measure.go` (`Dispatch`, `HandleEvent`, `FailUndelivered`, cổng gọi visual-service); route `POST /internal/v1/projects/{project_id}/final-qc-measure`; nhánh sự kiện ngoài saga và nhánh DLQ; client `…/final-qc/measures/{m}/result`.
- **Huỷ saga nuốt lệnh** (rủi ro đã ghi ở CR-143, CR-144): `measure_final_video` phải nằm trong danh sách lệnh ngoài saga mà dispatcher không bỏ âm thầm; bị bỏ thì phát `final_video_measure_failed`.
- `infra/rabbitmq/definitions.json`: không đổi (đã kiểm ở CR-144: `commands.direct`/`video_assembly` → `video_assembly.commands`, sự kiện về `orchestrator.events`, có DLQ).

Một lượt đo mỗi bản nháp tại một thời điểm (`409 measure_running`); "Huỷ đo" chỉ đánh `cancelled`; `FINAL_QC_MEASURE_TIMEOUT` đề xuất 15 phút (chưa đo); refresh sang video mới tự gửi lượt đo.

## 8. Lượt AI `final_qc_content`

- Vai `final_qc_content`, bước kênh `visual_final_qc` (thêm vào danh sách khoá kênh của llm-service `ai-channel` và `step-models`, như `visual_shot_review` của CR-142), qua `/visual/ai-runs` (xem trước rồi áp dụng, ADR-0052; mẫu chạy một nút theo kênh mặc định như mọi bước).
- Một lượt cho cả video. Mockup có tiến độ "7/12 claim": v1 không chia theo claim; màn chỉ hiện "đang chạy". Với kịch bản 8–9 phút (~100+ câu), prompt và câu trả lời dài; nếu thực tế bị cắt thì chia theo beat (câu hỏi Q5).
- Input (chỉ chữ/JSON): `story.question`, `story.payoff`, `brief.learning_objectives`, `brief.avoid`, mọi câu lời đọc (`id`, `text`, `facts`) theo `order`, dữ kiện đang giữ, ghi chú Creator. Câu có `facts` khác rỗng là claim ứng viên (kịch bản bước 6 bắt mọi khẳng định khoa học ghi mã dữ kiện); AI còn được yêu cầu chỉ ra câu khẳng định mà không có mã (`unsupported`).
- Reply và kiểm: contract §Lượt AI. Áp dụng ghi `content_review`, **không đổi** `result` của C-01, C-02.
- Bước Nghiên cứu bị bỏ qua: AI vẫn chạy; mọi claim `unsupported`; `FQ-RESEARCH-SKIPPED`.
- Lời prompt: 145-T3 soạn, Creator duyệt trước khi seed (theo quy tắc duyệt prompt hệ thống).
- Model: cột `project_visual.final_qc_model`.

## 9. Lỗi, chấp nhận kèm ghi chú, luật gate

- Mục máy `fail` → issue máy (khoá `(item_id, rule_code)`, mức và bước sửa cố định theo luật). Đo lại đạt → issue đó `resolved` do máy. Creator không sửa issue máy; chỉ chấp nhận khi `minor` (`FQ-BLACK` cho cảnh tối chủ ý, `FQ-LOUDNESS`).
- Mục `ai`/`creator`: Creator đặt `pass` hoặc `fail`; `fail` phải có ít nhất một issue nối (tạo cùng request được).
- Issue Creator: `critical`/`major`/`minor`, `fix_step` (nút "Mở bước {n}"), `at_seconds` (tua video cuối tới đó; `shot_id` tính từ timeline). Mockup có cột "Người sửa" (`audio_editor`, `animator`): bỏ — một Creator làm mọi bước, `fix_step` đủ để biết mở đâu.
- Chấp nhận kèm ghi chú: chỉ `minor`, ghi chú bắt buộc. Mục `fail` mà mọi issue nối đều `accepted` → `result = accepted`, `checked = true`.
- Luật gate: contract §Luật gate. Tóm tắt: input/đo chưa hợp lệ → `hold`; còn lỗi mở → `fail`; còn mục chưa xong → `hold`; có lỗi chấp nhận → `pass_with_notes`; còn lại `pass`. Mockup "Đạt kèm ghi chú" chưa mô phỏng luồng chọn: luồng thật là Creator chấp nhận từng lỗi `minor`, gate tự thành `pass_with_notes`, radio chỉ bật đúng gate máy tính, "Chốt QC" gửi gate đó (`gate_mismatch` nếu lệch).
- Không chốt được `fail`/`hold`. Mẫu Creator chỉ có "HOLD" cho bản chưa xong; báo cáo `fail` vẫn xuất được dạng nháp (`?draft=true`) để gửi người khác xem.

## 10. Chặn bước 21

Đã kiểm `services/web-gui/src/utils/flow.ts` và `context/ProjectFlowContext.tsx`:

- `ProjectFlowContext.load` đọc từng bước theo chuỗi; bước sau chỉ đọc khi bước trước đã xong (`animaticDone = motionDone ? getAnimaticReview(...).then(v => v.can_continue) : false`, `productionDone = animaticDone ? getAssetProduction(...).then(v => v.locked_version > 0) : false`).
- `screenStatus(view, …)` trả `pending` (đóng trên thanh bước) khi bước trước chưa xong; `closedByPreproductionGate` khoá mọi bước > 14 tới khi bước 14 duyệt.

Cách làm (145-T8): thêm `finalQcPassed = soundMixDone ? getFinalQc(id).then(v => v.can_continue) : false` vào chuỗi; `screen: "final-qc"` cho bước 20 (`pending` khi `!soundMixLocked`, `done` khi `finalQcPassed`) và `screen: "delivery"` cho bước 21 (`pending` khi `!finalQcPassed`). `can_continue` tính bằng `FinalQCGate` (contract §Mở bước 21): bản chốt mới nhất `pass`/`pass_with_notes`, không có bản nháp mở khoá, sound-mix và chuỗi không mới hơn. Cờ `soundMixLocked` và `screen` của bước 16–19 do CR-141..144 thêm; nếu chưa có khi 145-T8 chạy thì T8 dừng và báo, không tự thêm cờ của CR khác.

Server: bước 21 (CR-146) gọi cùng `FinalQCGate` ở cổng vào. Khoá rail chỉ là giao diện; chặn thật ở server.

Mở khoá QC: bước 21 khoá lại tới lần chốt sau (theo mockup "Bước 21 bị khoá lại cho tới khi v2 được chốt"). Đây là khác biệt cố ý với bước 13–19 (bước sau vẫn dùng bản chốt cũ): mở khoá QC nghĩa là Creator đã thấy vấn đề, xuất tiếp bản cũ là phát hành thứ đã bị nghi.

## 11. Schema, lưu trữ, API

Theo contract. Tóm tắt:

```text
final-qc.json
├─ schema_version "1.0", project_id, document_id "final-qc-v{n}", status in_progress|locked
├─ video_path                                      ← input mẫu "video hình + tiếng hoàn chỉnh"
├─ checklist {content[], picture[], audio[], technical[]}   ← bốn nhóm của mẫu
│    item {item_id, text, required, kind, checked ([x]), result, *rule_code, *measured, *expected, *evidence, *message, *issue_ids, *note, *checked_by/at}
├─ *issues [{issue_id QC-ISSUE-nnn, group, item_id, severity, issue, action, fix_step, at_seconds, shot_id, source, rule_code, status open|resolved|accepted, note}]
├─ decision {gate hold|pass|pass_with_notes|fail, text, note, decided_by, decided_at}   ← dòng Decision của mẫu
├─ *content_review {central_question, claims[], counts, script_version, input_hash}
├─ *platform_spec, *measurements
└─ *version, *locked_at, *source_versions
```

- **`final_qc_versions`** (ADR-0060): kết quả mục, issue, `content_review` nằm trong `doc` của bản nháp; không bảng con (số đo về cho cả bản).
- **`final_qc_measures`**: nhật ký đo.
- Route: contract §Route công khai, §Route nội bộ. Không event, không outbox của tài liệu.

## 12. Test case (mô tả)

Domain visual-service (dữ liệu giả, không gọi service thật):

| Mã | Đạt | Không đạt |
|---|---|---|
| `FQ-INPUT-STALE` | ghim sound-mix v1 = chốt mới nhất | bước 19 chốt v2 → lỗi, thông điệp có "v2", gate `hold` |
| `FQ-CHAIN` | mọi số trong `source_versions` = mới nhất | edit-manifest chốt v2, sound-mix ghim v1 dựng theo v1 → lỗi "… Mở bước 19 …" (`{s}` = bước ngay sau tài liệu đã đổi); shot-review chốt v2 → "Mở bước 18" |
| `FQ-SPEC-STALE` | `RenderQuality` không đổi | đổi `1080p60` → `4k60` sau khi ghim → lỗi nêu "chất lượng render: 1080p60 → 4k60" |
| `FQ-NO-MEASURE` | có lượt đo `ready` | chưa đo → `pending`; đang đo → "Đang đo" |
| `FQ-MEASURE-FAILED` | lượt mới nhất `ready` sau một lượt lỗi | lượt mới nhất `failed` → thông điệp chứa đúng lỗi |
| `FQ-MEASURE-STALE` | `video_path` lượt đo = ghim | refresh sang m3, lượt đo còn của m2 → lỗi |
| `FQ-MEASURE-MISSING` | đủ trường | thiếu `loudness.true_peak_dbtp` → A-02 `pending`, lỗi nêu A-02; **không** có A-02 đạt giả |
| `FQ-NARRATION` | kịch bản v4, 24/24 câu, đúng thứ tự | `script_version` 3; thiếu `b2.3`; thừa `b9.9`; `b3.1` đọc trước `b2.4` |
| `FQ-BLACK` | `black_segments: []` | đoạn 12,0–12,4 s → issue `minor` nêu shot chứa 12,0 s; chấp nhận kèm ghi chú → `accepted` |
| `FQ-TRUE-PEAK` | −1,3 dBTP, trần −1,0 | −0,4 → issue `major`; chấp nhận → `409 issue_not_minor` |
| `FQ-LOUDNESS` | −14,2 LUFS | −16,0 → issue `minor` |
| `FQ-LICENSE` | `LIC-001`, nguồn, không hạn | thiếu `license_ref`; hạn 2026-12-01 kiểm 2026-12-06 → `critical`; cần ghi công mà rỗng → `major`; hạn hết đúng hôm chốt → `checks_failed` |
| `FQ-AV-SYNC` | `start_time` 0/0, 240,00/240,01 s ở 60 fps | `has_audio: false`; lệch 0,05 s; tiếng 239,5 s |
| `FQ-RESOLUTION` | 1920×1080, spec 1080p60 | 1280×720 → issue `major` nêu "1280×720" và "1920×1080 (1080p60)", `fix_step` 16 |
| `FQ-FPS` | 59,94 → lệch 0,06 ≤ 0,5 đạt | 30 fps, spec 60 → issue |
| `FQ-CODEC` | h264/yuv420p/aac 48000/faststart | `hevc`; `yuv444p`; `opus`; `faststart: false` → mỗi trường một thông điệp |
| `FQ-DURATION-RANGE` | 240 s trong 180–300 | 26 s → cảnh báo, gate không đổi |
| `FQ-ITEM-PENDING` | mọi mục bắt buộc đã tick | P-02 `pending` → gate `hold` |
| `FQ-ITEM-NO-ISSUE` | P-03 `fail` kèm issue | P-03 `fail` không issue → gate `fail` |
| `FQ-ITEM-RECHECK` | Creator tick lại `pass` | P-03 `fail`, issue `resolved` → `pending` |
| `FQ-ISSUE-OPEN` | không issue mở | một issue `minor` `open` → gate `fail` |
| `FQ-ISSUE-INVALID` | `accepted` có ghi chú | `accepted` ghi chú rỗng (dữ liệu dựng tay) → lỗi |
| `FQ-AI-*` | gợi ý cùng `input_hash` | chưa chạy → cảnh báo; kịch bản đổi → `FQ-AI-STALE`; C-02 `pass` còn `CL-04 check` → `FQ-AI-CHECK` |

Luật gate (bảng quyết định): mọi mục đạt, không issue → `pass`; thêm một issue `minor` `accepted` → `pass_with_notes`, `decision.text` nêu id; issue `major` `open` → `fail`; vừa `FQ-INPUT-STALE` vừa có issue mở → `hold` (dòng 1 trước dòng 2); mục `pending` và issue `open` → `fail` (dòng 2 trước dòng 3); `POST /lock {gate:"pass"}` khi máy tính `pass_with_notes` → `409 gate_mismatch`; chốt `fail` → `409 checks_failed`.

`FinalQCGate`: chốt `pass` → mở; chốt `pass` rồi `unlock` → `reopened`; sound-mix chốt v2 sau QC → `stale_sound_mix`; chưa chốt → `not_locked`.

Khác: refresh đưa mục Creator về `pending` và `accepted` về `open`, giữ ghi chú; refresh khi chỉ platform-spec đổi không gửi lượt đo; áp dụng lượt AI không đổi `result` C-01/C-02; reply AI có `fact_id` lạ → `unreadable`; `match` với `fact_ids` rỗng → `unreadable`; `cancel` rồi kết quả về → `409 measure_finished`; `final-qc-report.md` khớp từng dòng mẫu (`# Final QC Report`, `Content:`, `- [x] …`, `Decision: …`), khối `Notes:` chỉ khi có `accepted`; bản chốt chụp `platform_spec`.

orchestrator (dữ liệu giả): lệnh đúng envelope; sự kiện `final_video_measured` gọi `result`; dead-letter → `result` `failed`; `GET /internal/v1/projects/{id}` vẫn có khoá `RenderQuality`, `VideoOutputMode`, `VideoFormatID`, `VideoFormatVersion`.

video-assembly (ffprobe/ffmpeg giả cho phân tích chuỗi; một test ffmpeg thật nhỏ): `video_path` ngoài `/shared/{id}/sound/` → `final_video_measure_failed`; file thật 2 s 1280×720 30 fps h264/aac có 0,5 s đen ở giữa → đúng kích thước, fps, codec, `black_segments` một đoạn ± 1 khung, `has_audio: true`; file không tiếng → `has_audio: false`; phép đo hỏng → trường vắng; bị bỏ do huỷ saga → vẫn có `final_video_measure_failed`.

## 13. Đối chiếu mockup (T1) và chỗ phải sửa khi code UI

| Mockup | Contract | Sửa |
|---|---|---|
| 14 mục; A-01 loudness, A-03 voice-over | 15 mục; thứ tự mẫu: A-01 voice-over rõ, A-02 clipping, A-03 loudness, A-04 giấy phép, A-05 âm thanh khớp hình (mới) | đổi mã, thêm A-05 |
| C-01 "creator" | C-01 `ai` (AI gợi ý câu hỏi trung tâm, Creator tick) | đổi chip "AI gợi ý"; hiện câu hỏi + câu trả lời cốt lõi + gợi ý |
| C-03 "Lời đọc khớp script-final.json v4 · 24/24 câu" | `FQ-NARRATION`: bản kịch bản + đủ câu + thứ tự (không nghe audio) | giữ chữ, thêm thông điệp lỗi |
| P-03 "Chuyển cảnh ở SH-005 mượt" | "Kiểm tra chuyển cảnh" + danh sách chuyển cảnh thật | đổi chữ, thêm danh sách có nút tua |
| "Xem nhanh 480p SH-005" | không có bản 480p; tua video cuối tới `at_seconds` | đổi nút thành "Xem ở {mm:ss}" |
| A-01 "−14 LUFS · mục tiêu −14 ±1" | ± 1,5 LU (biến môi trường) | sửa số |
| A-02 "đỉnh 0,0 dBFS · clipping từ 23,1 s" | true peak toàn file (dBTP), không có thời điểm clipping | bỏ "từ 23,1 s" |
| A-04 "credits đủ" | chỉ kiểm câu ghi công có khi cần; credits là bước 21 | đổi chữ |
| T-01 "1920×1080 · cần 1920×1080", T-02 "30 fps", T-04 "20 đến 30 s" | theo `RenderQuality` (mặc định 1080p60) và `video_formats` (phút) | số từ `platform_spec` |
| Input `approved-final-video.mp4`, `research-dossier.json v2` | video nằm trong sound-mix; dữ kiện nằm trong kịch bản chốt | gộp ô |
| Input platform-spec "YouTube 1080p 30 fps" | `platform: youtube`, chất lượng và định dạng của dự án | sửa chữ |
| Tiến độ AI "7/12 claim · 58 %" | một lượt, không tiến độ theo claim | chỉ "Đang chạy" |
| Cột "Người sửa" (`audio_editor`, `animator`) | `fix_step` | bỏ cột, nút "Mở bước {n}" |
| Radio gate bật/tắt theo trạng thái | gate máy tính; radio chỉ bật đúng gate; "Chốt" gửi gate | như contract |
| "Đạt kèm ghi chú" chỉ là trạng thái demo | luồng: chấp nhận từng lỗi `minor` → gate tự đổi | thêm hiển thị gate đổi sau "Chấp nhận" |
| Issue QC-ISSUE-001 "đã xử lý" do Creator | issue máy chỉ `resolved` khi đo lại đạt | nút "Đánh dấu đã xử lý" chỉ ở issue Creator |
| Không có nút "Đo"/"Đo lại" | `POST /measure`, trạng thái đo | thêm ở khối 3 |
| — | `FQ-SPEC-STALE`, `FQ-MEASURE-*`, `FQ-ITEM-*`, `FQ-ISSUE-*`, `FQ-AI-*`, `FQ-RESEARCH-SKIPPED`, `FQ-LICENSE-SOON`, `FQ-ATTRIBUTION`, `FQ-RIGHTS-NOT-COVERED` | thêm danh sách kiểm |
| "Tải final-qc.json" | thêm "Tải final-qc-report.md" | thêm nút |

## 14. Rủi ro

- **Khung đen ở cảnh vũ trụ tối:** `blackdetect` `pix_th` 0,10 có thể bắt nền tối là "đen"; đã để `minor` để Creator chấp nhận kèm ghi chú, nhưng nếu báo quá nhiều thì phải nới `FINAL_QC_BLACK_*` sau khi đo.
- **True peak tăng sau mã hoá aac:** bước 19 đạt −1,0 dBTP trên wav nhưng aac có thể vượt; khi đó A-02 trượt và Creator phải hạ trần ở bước 19 rồi mix lại (vòng lặp dài). Đo trên vài video thật trước khi siết.
- **Khoá JSON của `domain.Project`:** visual-service phụ thuộc tên field Go; đổi tên ở orchestrator gãy âm thầm (đề xuất test ghim ở 145-T4).
- **Lệnh huỷ saga nuốt `measure_final_video`** nếu T5 quên (cùng rủi ro bốn lệnh ngoài saga khác).
- **Lượt AI dài** với kịch bản 100+ câu: câu trả lời có thể bị cắt → `unreadable`; xem Q5.
- **Gợi ý AI sai** (đánh `match` cho claim lệch): Creator vẫn phải đọc; `FQ-AI-CHECK` chỉ nhắc claim AI đã đánh "cần xem".
- **C-03 không nghe audio:** chỉ kiểm dữ liệu chuỗi (bản kịch bản, mã câu, thứ tự); câu đọc sai chữ sẽ không bị bắt nếu bước 6/18 sai (giả định G3).
- **Mở khoá QC khoá bước 21:** khác hành vi các bước trước; Creator có thể bất ngờ — hộp xác nhận "Mở khoá" phải nói rõ.
- **Thời gian đo:** video dài + `blackdetect` toàn bộ; timeout ffmpeg của video-assembly (`DEFAULT_QC_TIMEOUT_SECONDS` 600) có thể không đủ cho video 4K dài; đo ở T5.

## 15. Giả định chưa xác minh và câu hỏi mở

Giả định (task code phải kiểm, sai thì báo lại):

- **G1.** `GET /internal/v1/projects/{id}` trả khoá `RenderQuality`, `VideoOutputMode`, `VideoFormatID`, `VideoFormatVersion` đúng như tên field Go (suy từ code: không có thẻ `json`, không thấy `MarshalJSON`; chưa gọi route thật).
- **G2.** Phần `story` của kịch bản chốt có khoá `question` và `payoff` (`BeatFieldQuestion`, `BeatFieldPayoff` của authoring); phần `facts` có `ID`, `claim_vi`, `type`, `note` (struct `domain.Fact` của visual-service) — các trường nguồn khác (`quote`, `source_title`) có hay không chưa kiểm.
- **G3.** Mỗi câu trong `narration.lines` của edit-manifest được đọc đúng chữ của câu cùng mã trong kịch bản (N1, `voice-lines/ensure` "đúng chữ"); bước 20 không tự kiểm.
- **G4.** Video cuối của bước 19 có `start_time` luồng hình 0 và luồng aac 48 kHz (CR-144 G2); ffmpeg của image video-assembly có `blackdetect` và `ebur128=peak=true` (CR-144 G3).
- **G5.** Mọi ngưỡng ở §5 và `FINAL_QC_MEASURE_TIMEOUT` 15 phút là đề xuất, chưa đo.
- **G6.** Publisher chỉ đăng YouTube (`platform: "youtube"` cố định); chưa kiểm publisher có nền tảng khác.

Câu hỏi mở cho Creator:

- **Q1.** Đồng ý danh mục 15 mục (thêm A-05, đổi thứ tự Audio theo mẫu, C-01 có gợi ý AI, T-04 không bắt buộc)?
- **Q2.** Platform-spec lấy từ cài đặt dự án có sẵn (không route mới, không bitrate, loudness là biến môi trường toàn app — đề xuất) hay thêm trường "nền tảng phát hành" (loudness, bitrate theo nền tảng) vào Cài đặt dự án?
- **Q3.** Gate do máy suy ra, Creator chỉ xác nhận (đề xuất) — đồng ý? Có cần chốt được bản `fail` để lưu hồ sơ không (đề xuất không)?
- **Q4.** Mở khoá QC đã chốt thì bước 21 khoá lại (đề xuất, theo mockup) — đồng ý dù khác bước 13–19?
- **Q5.** AI một lượt cho cả kịch bản (đề xuất v1) hay chia theo beat ngay từ đầu?
- **Q6.** Chỉ lỗi `minor` được "chấp nhận kèm ghi chú" (đề xuất); khung đen và loudness lệch là `minor`, true peak và thông số kỹ thuật là `major`, giấy phép hết hạn là `critical` — đồng ý mức?

## 16. Đề xuất chỉnh task trong plan

Task này không sửa `tasks.html`; người chạy plan quyết:

- **145-T4** ("orchestrator: đọc platform-spec từ video_formats"): `video_formats` không có độ phân giải/fps/bitrate và route đọc đã có, nên **không cần route platform-spec**. Đổi T4 thành: route `POST /internal/v1/projects/{id}/final-qc-measure` + chuyển lệnh `measure_final_video` và sự kiện về visual-service (như 144-T6) + test ghim khoá JSON của `GET /internal/v1/projects/{id}`. Phụ thuộc thêm 144-T6 (cùng file).
- **145-T5** ("route/lệnh đo … bằng qc_rules.py"): video-assembly không có HTTP → chỉ **lệnh**; số đo thô bằng `ffmpeg_probe.py`, **không** gọi luật của `qc_rules.py` (chỉ dùng lại mặc định). Phụ thuộc thêm 144-T5 (cùng file `ffmpeg_probe.py`).
- **145-T6:** thêm `FinalQCGate` (dùng chung với CR-146) và xuất `final-qc-report.md`.
- **145-T7:** thêm khoá kênh `visual_final_qc` vào llm-service (`ai-channel`, `step-models`) nếu danh sách khoá ở llm-service là cố định (kiểm khi code).
- **145-T8:** phụ thuộc cờ chuỗi bước 19 (`soundMixLocked`) của 144-T8.
- **CR-141:** kiểm lại khoá `render_quality` → `RenderQuality` (§2).

## 17. Quyết định thiết kế

| # | Quyết định | Lý do |
|---|---|---|
| D1 | visual-service làm chủ `final-qc`; `final_qc_versions` + nhật ký `final_qc_measures`; không event | ADR-0063, ADR-0060 |
| D2 | input duy nhất tự chọn là bản chốt sound-mix; chuỗi và kịch bản theo bản ghim | một bản chốt, không lệch nhau |
| D3 | đo chính file phát hành bằng lệnh `measure_final_video` qua orchestrator; số thô; luật ở visual-service | video-assembly không có HTTP; đo dài; như CR-142/144 |
| D4 | platform-spec từ cài đặt dự án có sẵn, không route mới | không có dữ liệu nền tảng nào khác để trả |
| D5 | danh mục 15 mục cố định theo mẫu Creator | mẫu là chuẩn; mục máy không tick được |
| D6 | AI chỉ gợi ý (chữ/JSON), không đổi kết quả mục | Creator chốt; không model đọc ảnh |
| D7 | gate tất định; chỉ `minor` được chấp nhận kèm ghi chú; chỉ chốt `pass`/`pass_with_notes` | "mọi mục bắt buộc đạt và lỗi đã được sửa, xác nhận" |
| D8 | bước 21 chặn ở rail và server bằng một hàm `FinalQCGate`; mở khoá QC khoá bước 21 | QC là cổng phát hành |
| D9 | thiếu số đo không bao giờ là đạt; sổ quyền chưa làm luôn được báo | không báo đạt giả |
