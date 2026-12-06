# CR-143 · Bước 18 Dựng & compositing (edit-manifest): design (T2)

Trạng thái: **bản nháp, chờ Creator duyệt; nguồn lời dẫn chính thức đã chốt N1 (§6)** · 2026-12-06 · nhánh tài liệu `docs/cr-141-146-design` (code sẽ ở `feature/cr-143-edit-manifest`)
Mockup: [`cr-143-edit-manifest-ui-mockup.html`](cr-143-edit-manifest-ui-mockup.html) (T1). Contract: [`docs/contracts/edit-manifest-v1.md`](../../../docs/contracts/edit-manifest-v1.md). Quyết định kiến trúc: [ADR-0065](../../decisions/ADR-0065-picture-lock-from-approved-shots-built-by-video-assembly.md) (theo [ADR-0063](../../decisions/ADR-0063-visual-service-owns-steps-16-21-and-deterministic-shot-builder.md), [ADR-0060](../../decisions/ADR-0060-versions-table-holds-draft.md), [ADR-0061](../../decisions/ADR-0061-animatic-video-built-by-video-assembly.md)).

## 1. Mục tiêu

Bước 18 ghép mọi shot đã duyệt ở bước 17 thành một video liền mạch (picture lock), đồng bộ lời dẫn, để Creator xem, duyệt và chốt cho bước 19 mix âm thanh.

- **Máy dựng timeline tất định** từ các bản đã chốt: thứ tự và thời lượng shot theo motion-spec (đúng nhịp đã duyệt ở animatic bước 14), file mp4 theo animation-production (bước 16), chỉ shot có trong `approved_shots` của shot-review (bước 17).
- Creator chỉ đổi **chuyển cảnh** (kiểu, thời lượng) từng ranh giới, dựng, xem, duyệt, chốt. Không có AI, không đổi thứ tự, không cắt shot ở v1 (§8).
- **video-assembly dựng** picture lock qua lệnh `assemble_picture_lock` đi qua orchestrator, như animatic (ADR-0061).

Luồng màn hình theo mockup: 1 Input → 2 Lời dẫn → 3 Timeline (chuyển cảnh) → 4 Picture lock (nút dựng, video, duyệt) → 5 Máy kiểm → 6 Chốt (tải JSON, mở khoá, sang bước 19).

Output: `edit-manifest.json` ở visual-service (`edit_manifest_versions`, `edit_timeline`, `edit_builds`). File `edit/v{n}/b{b}/picture-lock-v{n}.mp4`, `voiceover-v{n}.wav`, `edit-project/timeline.json` trên `/shared/{project_id}/`, do video-assembly ghi.

## 2. Phụ thuộc và chồng lấn

- **CR-141 (bước 16) và CR-142 (bước 17): chưa code** (design cùng nhánh). Bước 18 đọc bản chốt `shot_review_versions` (cùng DB; nội bộ `GET /internal/v1/visual/{id}/shot-review`), dùng `approval_summary.approved_shots`, `source_versions.animation_production`; rồi đọc đúng bản `animation_production_versions` đó (`shots[].render_path`, `version`, `duration_seconds`, `render_settings`, `source_versions.motion_spec`). **CR-143 code sau CR-141 và CR-142.** File mp4 shot ở `/shared/{id}/animation/v{n}/shots/` (rendering ghi, không đổi).
- **CR-142 Q5** ("bước 18 bỏ qua shot không duyệt hay chặn"): CR-143 chốt **chặn** (`ED-NOT-APPROVED`, §5). `RV-NONE-APPROVED` của bước 17 giữ là cảnh báo; bước 18 là nơi chặn. Thông điệp `RV-NOT-APPROVED` hiện ghi "bước 18 sẽ không nhận" nên đổi thành "bước 18 chưa dựng được tới khi shot được duyệt" (file của CR-142, task này không sửa). CR-142 đang được sửa song song (ADR-0064 đổi tên thành `…-measured-evidence-…`); bước 18 chỉ dùng `approval_summary.approved_shots` và `source_versions.animation_production`, đã kiểm lại vẫn còn trong contract bước 17.
- **CR-139 (bước 14): đã giao.** Dùng lại: hàm đặt câu lời dẫn theo `script_refs`/`narration_sync` (đang nằm trong kế hoạch dựng animatic của visual-service) — T3 tách thành hàm domain dùng chung, không chép; cách căn giữa chuyển cảnh của `ffmpeg_animatic.py`; route `voice-lines/ensure` của authoring (nguồn lời dẫn N1, đã chốt, §6).
- **CR-144 (bước 19, sound-mix):** đọc `GET /internal/v1/visual/{id}/edit-manifest`, dùng `picture_lock_path`, `narration.voiceover_path` (stem lời dẫn riêng để mix), `timeline` (thời điểm clip cho hiệu ứng). Phần `narration` theo N1 (đã chốt, §6): stem `voiceover-v{n}.wav` ghép từ giọng từng câu của bước 6; CR-144 lấy stem lời dẫn từ đây (CR-144 chưa có tài liệu thiết kế, mới có mockup). CR-144 không nên coi âm thanh trong `picture-lock` là nguồn mix (chỉ là tiếng dẫn để xem).
- **CR-145, CR-146:** không đọc trực tiếp bước 18 (đi qua bước 19), trừ `edit-project/` được liệt kê trong gói lưu trữ của delivery-manifest (mẫu Creator "Archive: edit-project/"), CR-146 đọc `edit_project_path`.
- **orchestrator, video-assembly:** thêm một cặp lệnh/sự kiện thứ ba ngoài saga (sau `assemble_animatic`, `render_shot` của CR-141). Cùng file với CR-141: `services/orchestrator/internal/adapters/amqp/consumer.go`, `adapters/http/router.go`, `adapters/visual/client.go`, `cmd/orchestrator/main.go`. Chỉ thêm nhánh; merge theo thứ tự CR.
- **File dùng chung khi code** (như CR-141 §2): `router.go`, `main.go`, `db.go` của visual-service, `api-gateway/src/server.js`, `web-gui` `App.tsx`, `utils/flow.ts`, `docs/contracts/README.md`, `shared-artifacts.md` (+ test hợp đồng), `aidlc-docs/decisions/README.md`. Không đụng llm-service (bước 18 không có AI).
- **Số ADR:** ADR-0065 (đã kiểm: số lớn nhất trong `aidlc-docs/decisions/` lúc viết là 0064). CR-144..146 viết song song phải kiểm lại.
- **Ghi nhận cũ 05/12** "18–19 video-assembly làm chủ tài liệu, outbox `<tên>.locked`, bảng con `edit_timeline`": theo ADR-0063, tài liệu ở visual-service, không event; `edit_timeline` giữ tên, nằm ở visual-db.

## 3. Mẫu của Creator

`docs/document/animation_pipeline_realistic_io_example.md` mục 19 "Editing & compositing": input "Shot đã duyệt, voice-over chính thức, thứ tự shot"; công việc "Ghép SH001 → … → SH005; đồng bộ lời dẫn; điều chỉnh nhịp, chuyển cảnh và lớp đồ hoạ"; output `edit-project/`, `picture-lock-v1.mp4`; hoàn thành khi "hình ảnh chạy liên tục và cấu trúc dựng được duyệt". Mẫu không có JSON hay CSV, nên:

| Mẫu | Schema | Ghi chú |
|---|---|---|
| `picture-lock-v1.mp4` | `picture_lock_path` = `edit/v{n}/b{b}/picture-lock-v{n}.mp4` | tên file giữ đúng mẫu (`v{n}` = phiên bản tài liệu); thêm thư mục `b{b}` (số bản dựng) để không ghi đè giữa các lần dựng của cùng bản nháp |
| `edit-project/` | `edit_project_path` = `edit/v{n}/b{b}/edit-project/` | thư mục có `timeline.json` = đúng lệnh dựng (dựng lại được), như `<shot>_v{k}.json` của bước 16 |
| thứ tự shot | `timeline.clips[]` | |
| chuyển cảnh | `clips[].transition_out` | |
| voice-over chính thức | `narration` | **mở rộng**, nguồn N1 đã chốt (§6) |
| "cấu trúc dựng được duyệt" | `approval {approved_by, approved_at, build_no, note}` | |
| "điều chỉnh nhịp" | — | không có ở v1: nhịp đã chốt ở bước 13–14 (§8) |
| "lớp đồ hoạ" | — | không có ở v1: nhãn/chữ trên hình đã nằm trong shot (bước 16); phụ đề thuộc bước 21 |

Mở rộng ghi rõ trong contract: `narration`, `build`, `version`, `locked_at`, `source_versions`, `render_settings`, và trường của clip (`render_version`, `approved`, `source_in/out`, `record_in/out`).

## 4. Input, phiên bản, phát hiện đổi

| # | Input | Bước | Chủ | Đọc thế nào | Dùng để |
|---|---|---|---|---|---|
| 1 | `shot-review.json` | 17 | visual-service | cùng DB, bản chốt mới nhất | `approved_shots`, cổng vào |
| 2 | `animation-production.json` | 16 | visual-service | cùng DB, **bản shot-review ghim** | `render_path`, `version`, `render_settings` |
| 3 | `motion-spec.json` | 13 | visual-service | cùng DB, **bản animation-production ghim** | thứ tự, `duration_seconds`, `transition_out`, `script_refs`, `narration_sync` |
| 4 | `script-final.json` | 7 | authoring | **bản motion-spec ghim** (`source_versions.script`); `GET …/script-versions/latest` chỉ để so chuỗi | mã câu lời dẫn |
| 5 | lời dẫn | 6 | authoring (N1, đã chốt §6) | `voice-lines/ensure` với bản kịch bản motion-spec ghim | file và thời lượng từng câu |

**`input_refs`**: `{"shot_review": 1, "animation_production": 1, "motion_spec": 2, "script": 4, "render_settings": "1080p60"}`. Chỉ `shot_review` là chọn; các số khác chép từ chuỗi đã ghim. Bước 18 không tự nhảy bản animation-production hay motion-spec: shot đã được duyệt trên đúng bản đó.

Không cần `visual-sequence.json` (mockup có): thứ tự shot của motion-spec đã theo storyboard, storyboard theo visual-sequence, và chuỗi đó đã được duyệt ở animatic.

Phát hiện đổi (không xoá gì):

- shot-review có bản chốt mới hơn → ô `stale`, `ED-INPUT-STALE`, nút "Dùng v{m}". Refresh dựng lại `edit_timeline` (clip mới, file render mới, thời lượng mới) và giữ chuyển cảnh Creator sửa khi hai clip nó nối vẫn liền nhau (`keep_transitions`, ô chọn trong hộp xác nhận của mockup). `approval` về `null`; bản dựng cũ thành `ED-BUILD-STALE`.
- animation-production / motion-spec / kịch bản có bản chốt mới hơn bản mà chuỗi ghim → `ED-CHAIN` (bước 17, 16 hay 13 phải chốt lại trước), nút "Mở bước {n}".
- Lời dẫn đổi (đọc lại câu, đổi giọng) → `narration_hash` khác → `ED-BUILD-STALE` ("lời dẫn").
- Không có bản chốt shot-review → cổng vào đóng.

## 5. Cổng vào và shot không được duyệt

- Cổng: có bản chốt shot-review (`409 inputs_missing`). web-gui mở rail bước 18 khi bước 17 có `can_continue`.
- **Shot không duyệt: chặn** (đã chốt hướng). Timeline luôn có **mọi** shot của animation-production ghim; clip không có trong `approved_shots` có `approved = false`, máy kiểm `ED-NOT-APPROVED` (lỗi) chặn dựng và chốt. Lý do:
  - bỏ shot sẽ dời mọi shot sau, làm lệch mốc lời dẫn (`narration_sync`) và bỏ mất câu đọc trong shot đó; video không còn là nhịp đã duyệt ở animatic;
  - dùng khung storyboard thay shot sẽ cho ra "picture lock" có hình chưa sản xuất, trái nghĩa "lock" và mẫu ("shot đã duyệt");
  - mẫu: "Input: Shot đã duyệt".
- Muốn bỏ hẳn một shot khỏi phim: xoá ở bước 11/13 rồi chốt lại chuỗi (không làm ở bước 18).

## 6. Lời dẫn chính thức — **đã chốt N1**

**Quyết định (2026-12-06, Creator): N1 — lời dẫn chính thức là giọng từng câu của bước 6**: gọi `voice-lines/ensure` với bản kịch bản mà motion-spec ghim; cùng file mà animatic bước 14 đang dùng, nên mốc thời gian câu khớp tuyệt đối với animatic đã duyệt.

- Lý do chọn N1: khớp animatic tuyệt đối (cùng file, cùng thời lượng câu, nhịp đã duyệt giữ nguyên); ít việc nhất (dùng lại route, cache và hàm đặt câu có sẵn).
- Loại N2 (lượt TTS bản cuối riêng): thời lượng câu khác bản đã duyệt → tràn shot hay khoảng lặng, cần luật xử lý tràn, thêm lệnh tts và cặp lệnh orchestrator mới; chưa có yêu cầu.
- Loại N3 (Creator tải lên thu âm): không có mốc câu (một file liền) hoặc phải upload từng câu, nhịp phụ thuộc người đọc, thêm route upload/kiểm định dạng/lưu file; chưa có yêu cầu.

Hệ quả đã biết:

- (a) Nhãn **"giọng tạm"** ở bước 14 phải đổi thành **"giọng đọc"** (chỉ chữ giao diện) — việc của task UI CR-143 (143-T6). ADR-0061 giữ nguyên như lịch sử; ADR-0065 ghi rằng cách gọi đó được điều chỉnh.
- (b) Giới hạn `voice_lines` **mỗi câu chỉ giữ một bản đọc** (CR-139 §6) áp cho cả bước 18 (xem §14).
- (c) CR-144 (bước 19) lấy stem `voiceover-v{n}.wav` từ bản chốt của bước 18 (`narration.voiceover_path`). CR-144 hiện mới có mockup, chưa có tài liệu thiết kế để đối chiếu.

Phần dưới (6.1, 6.2) giữ lại cách đã kiểm và so sánh dẫn tới quyết định.

### 6.1 Đã kiểm gì

- `services/tts` (`application/synthesize_lines.py`, `synthesize_speech*.py`, engine `azure`, `edge`, `google` qua `routing_engine.py`): hai kiểu đọc — (a) **giọng từng câu** `synthesize_lines` → `/shared/{id}/audio/{line}_{cache_key}.wav`, khoá theo chữ + giọng dự án (ADR-0040); (b) **TTS theo cảnh của luồng cũ** (saga render, `/shared/{id}/audio/{scene}_{voice}_{hash}.wav`) gắn với storyboard cũ của authoring, không gắn với `script_refs`/shot của luồng 21 bước.
- authoring-service: `voice_lines` một bản đọc mỗi câu; route `voice-lines/ensure` (`internal/adapters/http/script.go`) đọc đúng chữ của một bản kịch bản đã chốt.
- Bước 14 (CR-139, ADR-0061) dùng (a) và gọi nó là **"giọng tạm"**; file ghép `animatic/voiceover-temp-v{n}.wav`.
- Yêu cầu CR-072, câu 7, Creator chọn **B**: "Chạy TTS sớm … **bằng giọng chính thức**. Câu nào không đổi thì bước sau dùng lại file đã có" (FR-9); ADR-0040: "bước TTS của saga dùng lại file đã có".
- Mockup bước 18 (T1) và plan: "nguồn chưa quyết; bước 18 **không tự lấy giọng tạm**"; tên `voiceover-final.wav` chỉ là tên mẫu (ghi nhận lúc kiểm, trước khi chốt N1).
- Không có upload lời dẫn thu âm, không có lệnh TTS "bản cuối" riêng, không có thư mục `/shared/{id}/…` nào cho lời dẫn chính thức.

Kết luận: **không có nguồn lời dẫn chính thức nào được xác minh rõ.** Nguồn (a) là ứng viên có căn cứ (CR-072 Q7 B) nhưng mâu thuẫn với nhãn "giọng tạm" của ADR-0061 và ghi chú của mockup. Đây là quyết định đổi hành vi, nên design không tự chọn; Creator đã chọn N1 (đầu §6).

### 6.2 Phương án

| | N1: giọng từng câu của bản kịch bản đã chốt (**đã chọn**) | N2: lượt TTS "bản cuối" riêng | N3: Creator tải lên file thu âm |
|---|---|---|---|
| Là gì | Gọi `voice-lines/ensure` với bản kịch bản motion-spec ghim; video-assembly ghép file từng câu thành `voiceover-v{n}.wav` như animatic | Lệnh tts mới (giọng/engine/chất lượng khác, ví dụ Azure neural + SSML chỉnh nhịp), file riêng dưới `edit/` hay `audio/final/` | Upload một (hoặc mỗi câu một) file wav do người đọc |
| Căn cứ | CR-072 Q7 B, ADR-0040 | — (chưa có yêu cầu) | — (chưa có yêu cầu) |
| Đồng bộ thời lượng shot | khớp tuyệt đối với animatic đã duyệt (cùng file) | lệch: thời lượng câu khác giọng tạm, shot đã chốt ở bước 13 → tràn shot hay khoảng lặng (nhược điểm Creator đã nêu ở Q7 C) | một file liền: không có mốc câu, cần căn tay hay căn tự động (không có công cụ); mỗi câu một file: như N1 nhưng phải upload từng câu |
| Việc thêm | ít nhất: dùng lại route, cache, hàm đặt câu | tts lệnh mới, orchestrator cặp lệnh mới, authoring/visual lưu bản cuối | route upload, kiểm định dạng, lưu file, phát hiện file đổi |
| Hệ quả | "giọng tạm" ở bước 14 thực chất là giọng chính thức; sửa nhãn ở bước 14 (chỉ chữ giao diện); giới hạn `voice_lines` một bản mỗi câu (CR-139 §6) áp cả cho bước 18 | nhịp đã duyệt có thể sai; cần luật xử lý tràn | nhịp phụ thuộc người đọc; CR-144 nhận stem khác hình dạng |

**Đã chốt N1** (2026-12-06, Creator). Contract viết theo N1.

### 6.3 N1: đồng bộ với thời lượng shot

- Danh sách câu: mọi `script_refs` của clip, theo thứ tự clip, mỗi câu một lần (câu thuộc hai shot đặt ở shot đầu).
- Đặt câu: cùng luật animatic (CR-139 §7): có mốc `narration_sync` thì bắt đầu ở `record_in(shot) + sync_point_seconds`; không có mốc thì bắt đầu khi câu trước đọc xong, không sớm hơn `record_in(shot)`. Vì chuyển cảnh căn giữa ranh giới và tổng thời lượng không đổi (§7), mọi `record_in` trùng thời điểm shot bắt đầu ở animatic → mốc câu trùng animatic.
- Chồng tiếng / đọc tràn shot: cảnh báo `ED-VO-OVERLAP`, `ED-VO-OVERRUN` (như bước 14). Câu đọc quá hết phim hay bắt đầu sau khi hết: lỗi `ED-NARRATION-OUT` (lời bị cắt là lỗi thật ở bản cuối).
- Trạng thái giọng: màn đọc bằng `ensure` `report_only`; nút "Đọc câu còn thiếu" = `POST /narration`; còn câu chưa `ready` → `ED-NARRATION-MISSING` (chặn dựng).
- Picture lock mang tiếng dẫn (aac) để Creator duyệt; `voiceover-v{n}.wav` là stem riêng cho bước 19.

## 7. Timeline và chuyển cảnh

- Clip = shot của animation-production ghim, thứ tự motion-spec. `duration_seconds` = của motion-spec (bước 16 đã kiểm mp4 lệch ≤ 1 khung, `AN-RENDER-DURATION`). `source_in = 0`, `source_out = duration_seconds`; `record_in(k)` = tổng thời lượng clip trước. Tổng = tổng thời lượng motion-spec = thời lượng animatic.
- Chuyển cảnh mặc định = `transition_out` của motion-spec ghim. Creator đổi được kiểu và thời lượng ở bước 18 (`source = creator`, cảnh báo `ED-TRANSITION-EDITED`); "Đặt lại" lấy lại motion-spec. Luật hợp lệ như `MS-TRANSITION` cộng điều kiện của animatic (không dài hơn clip sau).
- **Xác nhận giả định của mockup ("fade/dissolve nằm trong 0,5 s cuối shot trước, tổng không đổi"): sai hai điểm, đã sửa.**
  1. Thời lượng không cố định 0,5 s: lấy `transition_out.duration_seconds` của motion-spec (> 0, ≤ shot).
  2. Đặt trong `d` cuối của shot trước mà giữ tổng thời lượng thì shot sau phải bắt đầu sớm `d` (rút ngắn phim) hoặc kéo dài `d` (không có hình). Chốt: **căn giữa ranh giới, như animatic**: hoà từ `record_out − d/2` tới `record_out + d/2`; shot bước 16 render đúng `duration_seconds` không có khung dư, nên clip trước giữ khung cuối thêm `d/2` và clip sau giữ khung đầu thêm `d/2` (ffmpeg `tpad` clone, đã dùng ở `ffmpeg_assembler.py`). Tổng không đổi, mốc lời dẫn không dời, khớp animatic đã duyệt. Đổi lại: trong lúc hoà có `d/2` khung đứng mỗi bên (cảnh báo thông tin `ED-FREEZE`). Hướng khác (render thêm khung dư ở bước 16) đổi CR-141 → câu hỏi Q5.
- `cut`: nối thẳng (`concat`).

## 8. Không làm ở v1 (và vì sao)

| Không làm | Vì sao | Đường khác |
|---|---|---|
| Đổi thứ tự shot (mockup có ↑↓) | phá `transition_out.target_shot_id`, mốc lời dẫn, nhịp đã duyệt ở animatic | đổi ở bước 11/13 |
| Cắt in/out của clip | đổi thời lượng → lệch lời dẫn và tổng đã duyệt | đổi `duration_seconds` ở bước 13 → render lại ở 16 |
| Bỏ shot | như §5 | xoá ở bước 11/13 |
| Lớp đồ hoạ thêm (title, lower-third) | chưa có yêu cầu; chữ trên hình đã ở shot | CR sau |
| Phụ đề | thuộc bước 21 (mẫu: `subtitles/vi-VN.srt`) | CR-146 |
| Nhạc, hiệu ứng | bước 19 | CR-144 |
| AI | không có việc cần đoán: mọi thứ tất định | — |

Trường `source_in/out_seconds` vẫn có trong schema (mẫu "in/out" của bảng con) để mở rộng sau mà không đổi hình dạng.

## 9. Đường dựng picture lock

```text
web-gui ─ POST /v1/projects/{id}/edit-manifest/build ─▶ visual-service
visual-service: kiểm mã chặn dựng, tính kế hoạch (tất định), ghi edit_builds(pending)
visual-service ─ POST /internal/v1/projects/{id}/picture-lock {build_no, plan} ─▶ orchestrator
orchestrator ─ assemble_picture_lock (commands.direct / video_assembly → video_assembly.commands) ─▶ video-assembly
video-assembly: ffmpeg → /shared/{id}/edit/v{n}/b{b}/{picture-lock-v{n}.mp4, voiceover-v{n}.wav, edit-project/timeline.json}
video-assembly ─ picture_lock_assembled | picture_lock_assembly_failed (outbox → orchestrator.events) ─▶ orchestrator
orchestrator ─ POST /internal/v1/visual/{id}/edit/builds/{n}/result ─▶ visual-service
```

Nơi cần sửa (mọi thay đổi là thêm, theo mẫu animatic; đã đọc `services/orchestrator/internal/application/animatic.go`, `adapters/amqp/consumer.go` (dòng nhánh `IsAnimaticEvent` và DLQ `CommandAssembleAnimatic`), `adapters/http/router.go` (`handleInternalAnimatic`), `adapters/visual/client.go`, `cmd/orchestrator/main.go`; `services/video-assembly/domain/animatic.py`, `adapters/assembly/ffmpeg_animatic.py`, `adapters/messaging/animatic.py`, `adapters/messaging/consumer.py`, `adapters/storage/artifact_paths.py`, `main.py`):

- **orchestrator** (143-T5): `application/picture_lock.go` (`Dispatch`, `HandleEvent`, `FailUndelivered`, `IsPictureLockEvent`, cổng `PictureLockVisualPort.SavePictureLockResult`); route `POST /internal/v1/projects/{project_id}/picture-lock` (`WithPictureLock`); nhánh sự kiện trong `handleOutOfSagaDelivery` và nhánh DLQ cho `assemble_picture_lock`; client gọi `…/edit/builds/{n}/result`; nối trong `cmd`.
- **video-assembly** (143-T4): `domain/picture_lock.py` (đọc và kiểm kế hoạch, như `parse_animatic_plan`); `adapters/assembly/ffmpeg_picture_lock.py` (trim, `fps`, `tpad`, `xfade`/`concat` căn giữa, track lời dẫn như `voice_args`, mux, kiểm kích thước/fps clip bằng ffprobe, thư mục tạm → đổi tên); `adapters/messaging/picture_lock.py` (handler inbox/outbox như `AssembleAnimaticCommandHandler`); đăng ký `assemble_picture_lock` trong dispatcher và `main.py`; `purge_project_artifacts` xoá `/shared/{id}/edit/`; `shared-artifacts.md` + test hợp đồng thêm dòng `edit/`.
- **Huỷ bước saga:** dispatcher của video-assembly bỏ lệnh khi dự án có lệnh huỷ (`REGISTRY.is_cancelled`) và `CancelAwareOutbox` bỏ sự kiện của lệnh bị huỷ — với lệnh ngoài saga thì bản dựng treo tới hết hạn. T4 phải loại `assemble_picture_lock` khỏi phép bỏ này, hoặc khi bỏ thì phát `picture_lock_assembly_failed`; không bao giờ im lặng. (Cùng rủi ro này đang có với `assemble_animatic`; ngoài phạm vi CR-143, ghi để Creator biết.)
- **infra/rabbitmq/definitions.json: không cần đổi.** Đã kiểm: exchange `commands.direct` có binding routing key `video_assembly` → queue `video_assembly.commands` (DLQ `video_assembly.commands.dlq`), sự kiện về `orchestrator.events` (DLQ `orchestrator.events.dlq`). Plan 143-T4 liệt kê file này; T4 không phải sửa.
- **api-gateway** (143-T6): route `/v1/projects/{id}/edit-manifest…`, `/documents/edit-manifest.json`, phát file `/v1/projects/{id}/edit/v{n}/b{b}/{file}`.

**Kế hoạch dựng** (visual-service tính, video-assembly làm đúng): kích thước và `fps` = `render_settings` của animation-production ghim (mọi shot đã render theo cài đặt này, `AN-NOT-RENDERED` bảo đảm); h264 yuv420p, aac; wav 48 kHz mono. Giá trị nén (CRF, preset) là hằng của video-assembly, đặt ở T4 (đề xuất CRF 18, không phải mức nén 28 của animatic).

**Hàng chờ và huỷ dựng:**

- Một bản nháp chỉ có một bản dựng `pending`/`running` (`409 build_running`); khi đang dựng, timeline và chuyển cảnh khoá (mockup). Bản cũ giữ nguyên tới khi bản mới `ready`.
- Bản dựng quá `EDIT_BUILD_TIMEOUT` (biến môi trường visual-service, đề xuất 30 phút) chưa có kết quả thì hiện `failed` và cho dựng lại; kết quả về muộn chỉ ghi vào `edit_builds`.
- "Huỷ" (mockup) = `POST /builds/{n}/cancel`: đánh `cancelled`, mở lại nút dựng; kết quả về sau → `409 build_finished`, bỏ. **v1 không dừng ffmpeg đang chạy** (không có lệnh huỷ theo bản dựng; `control.fanout` của orchestrator huỷ theo dự án và thời điểm, dành cho bước saga). Lần dựng sau xếp hàng sau lệnh cũ ở `video_assembly.commands` (worker xử lý từng lệnh). Câu hỏi Q6.
- File: thư mục `edit/v{n}/b{b}/` mỗi bản dựng một thư mục, không ghi đè; giữ tới khi xoá dự án (để tải bản đã chốt). Chốt không chép file.

## 10. Schema, lưu trữ, API

Theo contract. Tóm tắt:

```text
edit-manifest.json
├─ schema_version "1.0", project_id, document_id "edit-manifest-v{n}", status in_progress|locked
├─ picture_lock_path, edit_project_path                                    ← output mẫu
├─ timeline {total_seconds, clips[{position, shot_id, render_path, render_version, approved,
│            duration_seconds, source_in/out_seconds, record_in/out_seconds,
│            transition_out{type, duration_seconds, target_shot_id, source}}]}   ← thứ tự shot, chuyển cảnh
├─ approval {approved_by, approved_at, build_no, note}                       ← "cấu trúc dựng được duyệt"
├─ *narration {source, voice_id, script_version, voiceover_path, lines[]}    ← nguồn N1 (§6)
└─ *build, *version, *locked_at, *source_versions, *render_settings
```

- **`edit_manifest_versions`** (ADR-0060). Bản nháp `doc` chỉ giữ `approval`; phần clip ở bảng con; bản chốt giữ tài liệu đầy đủ.
- **`edit_timeline`** (bảng con, một dòng mỗi clip mỗi phiên bản). Lý do (đúng luật ADR-0063 "bảng con chỉ khi worker cập nhật từng dòng"): kết quả dựng về bất đồng bộ và ghi trạng thái dựng **từng clip** (`built_build_no`, `built_clip_hash` → cột "đã dựng / đổi sau lần dựng" của mockup) trong lúc Creator có thể đang sửa chuyển cảnh của clip khác; mỗi dòng có `revision` riêng (chỉ tăng khi Creator ghi), nên kết quả dựng không đá lượt sửa (`draft_changed`).
- **`edit_builds`**: nhật ký mỗi lần dựng (như `animatic_builds`), để route kết quả tìm đúng việc và truy lại mọi lần dựng.
- Bản dựng chỉ tính trong phiên bản tài liệu của nó (`edit_builds.version`), nên tên `picture-lock-v{n}` luôn khớp `document_id`.
- Route công khai (`/v1/projects/{id}/edit-manifest`): `GET /`, `POST /inputs/refresh`, `PUT /clips/{shot}/transition`, `POST /clips/{shot}/transition/reset`, `POST /narration` (N1), `POST /build`, `POST /builds/{n}/cancel`, `PUT /approval`, `POST /lock`, `POST /unlock`, `GET /versions/{n}`. Xuất `documents/edit-manifest.json`. Phát file `/v1/projects/{id}/edit/v{n}/b{b}/{file}`. Nội bộ: visual-service `GET /internal/v1/visual/{id}/edit-manifest`, `POST /internal/v1/visual/{id}/edit/builds/{n}/result`; orchestrator `POST /internal/v1/projects/{id}/picture-lock`.

## 11. Máy kiểm và test case

Mã, mức, luật, thông điệp ở contract §Máy kiểm. Test (domain, dữ liệu giả, không gọi service thật):

| Mã | Đạt | Không đạt |
|---|---|---|
| `ED-INPUT-STALE` | ghim shot-review v1, chốt mới nhất v1 | bước 17 chốt v2 → lỗi, thông điệp có "v2" và "Dùng v2" |
| `ED-CHAIN` | chuỗi ghim = mới nhất | (a) animation-production chốt v2 sau khi shot-review v1 duyệt v1 → lỗi "Mở bước 17"; (b) motion-spec chốt v3, animation-production ghim v2 → "Mở bước 16"; (c) kịch bản chốt v5, motion-spec ghim v4 → "Mở bước 13" |
| `ED-NOT-APPROVED` | mọi shot trong `approved_shots` | SH-003 `revise` ở bước 17 → lỗi nêu SH-003; `POST /build` → `409 checks_failed` |
| `ED-TRANSITION` | cut 0 s; fade 0,5 s giữa shot 5 s và 7 s; clip cuối `null` | clip giữa thiếu chuyển cảnh; fade 6 s sang shot 5 s; cut 0,3 s; clip cuối có chuyển cảnh (dữ liệu dựng tay) |
| `ED-NARRATION-MISSING` | mọi câu `ready` | một câu `none` → lỗi nêu mã câu; một câu `running` → thông điệp "đang đọc" |
| `ED-NARRATION-OUT` | câu cuối đọc xong ở 11,8 s, tổng 12 s | câu bắt đầu 12,0 s → lỗi thứ nhất; câu cuối đọc tới 12,4 s → lỗi "bị cắt" |
| `ED-NO-BUILD` | có bản `ready` của phiên bản nháp | chưa dựng; chỉ có bản `ready` của phiên bản trước (sau mở khoá) → chưa xong |
| `ED-BUILD-FAILED` | bản mới nhất `ready` sau một bản hỏng | bản mới nhất `failed` kèm lỗi → lỗi chứa đúng chuỗi lỗi |
| `ED-BUILD-STALE` | hash khớp | đổi chuyển cảnh sau khi dựng → "chuyển cảnh"; refresh đổi file render SH-002 → "shot"; câu đọc lại (file khác) → "lời dẫn" |
| `ED-DURATION` | 60 fps, timeline 12,0 s, file 12,01 s | file 12,05 s → lỗi |
| `ED-NOT-REVIEWED` | `approval.build_no` = bản hiện tại | chưa duyệt; duyệt b2 rồi dựng b3 → chưa xong nêu "b3" |
| `ED-TRANSITION-EDITED` | chuyển cảnh `source = motion_spec` | Creator đổi fade 0,5 → dissolve 1,0 → cảnh báo nêu cả hai |
| `ED-VO-OVERLAP` | câu sau bắt đầu sau câu trước | mốc `narration_sync` sớm hơn lúc câu trước hết → cảnh báo |
| `ED-VO-OVERRUN` | lời shot hết trong shot | lời SH-001 đọc tới 5,4 s, shot hết 5,0 s → cảnh báo |
| `ED-FREEZE` | toàn cut → không có | mỗi fade/dissolve một cảnh báo nêu `d/2` |

Test khác: tính `record_in/out` và tổng; refresh giữ/bỏ chuyển cảnh Creator (`keep_transitions`, hai clip không còn liền nhau thì bỏ); đặt câu trùng kết quả của bước 14 với cùng input (dùng chung hàm); `PUT /approval` với bản không hiện tại → `409 build_not_current`; `cancel` rồi kết quả về → `409 build_finished`; route kết quả ghi `built_*` chỉ khi phiên bản còn `draft`, không tăng `revision` dòng; chốt khi không đổi → `nothing_changed`; mở khoá chép chuyển cảnh, `approval` về `null`.

video-assembly (ffmpeg giả cho đồ thị lọc, một test ffmpeg thật nhỏ): kế hoạch sai mỗi luật → `picture_lock_assembly_failed` nêu lý do; `output.dir` đã có → lỗi; clip khác kích thước/fps → lỗi; đồ thị lọc có `tpad` `d/2` hai bên và `xfade offset = record_out − d/2`; hai clip thật 1 s + 1 s, fade 0,5 s → file dài 2,0 s ± 1 khung; lỗi ffmpeg → sự kiện lỗi, thư mục tạm bị xoá; bị bỏ do huỷ saga → vẫn có sự kiện lỗi.

## 12. Chốt và mở khoá

- `POST /lock {note}`: đọc toàn màn mới, kiểm điều kiện chốt; dựng tài liệu đầy đủ từ `edit_timeline`, bản dựng hiện tại (`build`, `picture_lock_path`, `edit_project_path`, `narration.voiceover_path`) và `approval`; đổi `status`. Không chép file (mockup "chép ra edit/v1/" bỏ: file đã cố định ở `edit/v{n}/b{b}/`).
- `POST /unlock`: bản nháp `version + 1`, chép dòng `edit_timeline`; `approval` về `null`; phải dựng lại. Bước 19 dùng bản chốt cũ tới lần chốt sau.
- Xoá dự án: xoá dòng ba bảng; video-assembly xoá `/shared/{id}/edit/`.

## 13. Service và việc (gợi ý cho tasks)

| Task | Service | Việc |
|---|---|---|
| T3 | visual-service | ba bảng, domain + máy kiểm, tách hàm đặt câu dùng chung với bước 14, desk (refresh, chuyển cảnh, lời dẫn, dựng, huỷ, duyệt, chốt, mở khoá), HTTP, nội bộ, xuất JSON |
| T4 | video-assembly | `assemble_picture_lock`: domain kiểm kế hoạch, ffmpeg, handler, không bị nuốt khi huỷ saga, purge `edit/`, `shared-artifacts.md` |
| T5 | orchestrator | `picture_lock.go`, route, consumer, DLQ, client |
| T6 | api-gateway, web-gui | màn bước 18 theo mockup (sửa theo §15), route gateway, phát file; đổi nhãn "giọng tạm" ở màn bước 14 thành "giọng đọc" (§6, N1) |

Phần lời dẫn của mọi task theo N1 (đã chốt, §6).

## 14. Rủi ro

- **Khung đứng trong chuyển cảnh:** `d/2` khung đứng mỗi bên có thể thấy rõ khi shot đang chuyển động nhanh ở đầu/cuối; với `d` lớn (> 1 s) rõ hơn. Cảnh báo `ED-FREEZE`; giải pháp gốc là khung dư từ bước 16 (Q5).
- **Thời gian và dung lượng:** dựng lại cả phim mỗi lần (mã hoá lại để xfade), 1080p60/4k60 có thể nhiều phút; mỗi bản dựng giữ một file đầy đủ tới khi xoá dự án. Timeout ffmpeg của video-assembly (animatic: 600 s) phải đặt riêng và đo ở T4.
- **Lệnh huỷ saga nuốt lệnh** (§9) nếu T4 quên.
- **Huỷ không dừng ffmpeg:** bản dựng mới chờ sau bản đã huỷ.
- **`voice_lines` một bản đọc mỗi câu (N1, áp cho cả bước 18):** khi kịch bản mở khoá và sửa chữ, đọc lại ở bước 6 làm `narration_hash` đổi → `ED-BUILD-STALE`; bản chốt cũ vẫn trỏ file cũ (file tts không bị xoá vì tên theo hash chữ + giọng).
- **Clip khác kích thước/fps** (bản render cũ giữ qua mở khoá bước 16 với cài đặt cũ): bước 16 chặn chốt bằng `AN-NOT-RENDERED` (render_hash có `render_settings`); video-assembly vẫn kiểm lại và báo lỗi thay vì co giãn.
- **Thư mục `animatic/` hiện không được purge** khi xoá dự án (`purge_project_artifacts` chỉ xoá `video/final.*`): quan sát khi đọc code, ngoài phạm vi; `edit/` phải được thêm vào purge ở T4.

## 15. Đối chiếu mockup (T1) và chỗ phải sửa khi code UI

| Mockup | Contract | Sửa |
|---|---|---|
| Input có `visual-sequence.json` ("thứ tự shot") | thứ tự theo motion-spec | bỏ ô |
| Input `motion-spec`, `animation-production` có nút "Dùng v2" riêng | đọc theo chuỗi đã ghim; chỉ `shot_review` chọn được; chuỗi lệch là `ED-CHAIN` ("Mở bước n") | ô hiện "theo bước 17/16" |
| Nút ↑ ↓ đổi thứ tự | không đổi thứ tự (§8) | bỏ |
| "fade/dissolve nằm trong 0,5 s cuối shot trước" | thời lượng theo `transition_out.duration_seconds`; căn giữa ranh giới, giữ khung `d/2` mỗi bên | sửa câu chữ; ô thời lượng chuyển cảnh |
| Chọn chuyển cảnh chỉ kiểu | kiểu + thời lượng, nút "Đặt lại theo motion-spec" | thêm |
| File `renders/shots/SH-001-v001.mp4` | `animation/v1/shots/SH-001_v2.mp4` | đổi |
| `edit/v1/picture-lock-v1.mp4`, `edit-project/timeline.json` | `edit/v1/b3/picture-lock-v1.mp4`, `edit/v1/b3/edit-project/timeline.json` | đổi |
| Chốt "chép timeline, lời dẫn, video ra edit/v1/" | không chép; file cố định theo bản dựng | sửa câu chữ |
| `ED-GAP` | timeline tính liền, không có khoảng trống | bỏ |
| `ED-RENDER` | `ED-BUILD-STALE` (+ `ED-NO-BUILD`, `ED-BUILD-FAILED`, `ED-DURATION`) | đổi mã |
| `ED-VO` (lời ngắn hơn timeline: cảnh báo) | lời ngắn hơn là bình thường; lời bị cắt là lỗi `ED-NARRATION-OUT` | đổi |
| `ED-ORDER` (khớp visual-sequence) | bỏ | bỏ |
| `ED-TRANSITION` (khớp motion-spec) | `ED-TRANSITION` = hợp lệ; khác motion-spec = cảnh báo `ED-TRANSITION-EDITED` | đổi nghĩa |
| — | thêm `ED-INPUT-STALE`, `ED-CHAIN`, `ED-NARRATION-MISSING`, `ED-NOT-REVIEWED`, `ED-VO-OVERLAP`, `ED-VO-OVERRUN`, `ED-FREEZE` | thêm |
| Picture lock 30 fps; xem trước "480p" | `fps`, kích thước theo `render_settings`; phát đúng file | sửa |
| Lời dẫn `voiceover-final.wav`, giọng "Hoài My", "12 câu SC-001…" (là mẫu) | N1: `voiceover-v{n}.wav` ghép từ voice-lines bước 6, giọng theo `voice_id` dự án, mã câu `b{k}.{n}` | sửa theo N1 khi code |
| Trạng thái "Thiếu lời dẫn chính thức" | thiếu = bản kịch bản motion-spec ghim chưa có giọng (đủ câu `ready`), `ED-NARRATION-MISSING`; nút "Đọc câu còn thiếu" | sửa câu chữ theo N1 |
| "Huỷ" khi đang dựng | đánh `cancelled`, không dừng ffmpeg (v1) | thêm câu chữ "video-assembly có thể vẫn chạy nốt" |
| "Duyệt" / "Picture lock đã duyệt" | `PUT /approval` gắn `build_no`; dựng lại thì phải duyệt lại | như mockup |

## 16. Giả định chưa xác minh và câu hỏi mở

Giả định (task code phải kiểm, sai thì báo lại):

- **G1.** mp4 shot của bước 16 là h264, khung hình cố định (CFR), đúng `width × height` và `fps` của `render_settings` (theo contract CR-141; chưa code).
- **G2.** Route `GET /internal/v1/visual/{id}/shot-review` và `…/animation-production` như contract CR-142, CR-141 (chưa code); bước 18 đọc thẳng DB nên chỉ cần đúng lược đồ bảng.
- **G3.** `voice-lines/ensure` trả đúng file của bản kịch bản ghim (route có ở `authoring-service/internal/adapters/http/script.go`; hành vi theo contract CR-139, chưa chạy thử cho bước 18). N1 đã chốt nên giả định này **còn phải kiểm khi code** (T3).
- **G4.** ffmpeg trong image video-assembly (Debian `python:3.12-slim` + `ffmpeg`) có `xfade` và `tpad` (cả hai đang được dùng trong code); chưa đo tốc độ mã hoá lại 1080p60/4k60.
- **G5.** `EDIT_BUILD_TIMEOUT` 30 phút, CRF 18, ngưỡng `ED-DURATION` một khung hình là đề xuất, chưa đo.
- **G6.** Thời lượng shot ở motion-spec (bước 18 dùng) và ở bản render khớp trong một khung (bước 16 chặn `AN-RENDER-DURATION`).

Câu hỏi mở cho Creator:

- **Q2.** Shot không duyệt chặn dựng và chốt (đề xuất, §5), hay cho dựng bản xem có khung storyboard thay cho shot chưa duyệt (không chốt được)?
- **Q3.** Cho Creator đổi chuyển cảnh ở bước 18 (cảnh báo khi khác motion-spec — đề xuất), hay chỉ đổi ở bước 13?
- **Q4.** Bỏ đổi thứ tự và cắt in/out ở bước 18 (đề xuất, §8)?
- **Q5.** Chuyển cảnh căn giữa và giữ khung `d/2` (đề xuất v1), hay mở CR sửa bước 16 để render thêm khung dư hai đầu shot (hoà bằng chuyển động thật)?
- **Q6.** "Huỷ dựng" chỉ bỏ kết quả (v1, đề xuất), hay cần dừng ffmpeg thật (thêm lệnh huỷ theo bản dựng ở orchestrator/video-assembly)?
- **Q7.** Picture lock mang tiếng dẫn để duyệt và xuất thêm stem `voiceover-v{n}.wav` cho bước 19 (đề xuất)?

## 17. Quyết định thiết kế

| # | Quyết định | Lý do |
|---|---|---|
| D1 | visual-service làm chủ `edit-manifest`; bảng `edit_manifest_versions` + con `edit_timeline` + nhật ký `edit_builds`; không event | ADR-0063, ADR-0060; kết quả dựng ghi từng clip |
| D2 | timeline tất định: mọi shot của animation-production ghim, thứ tự và thời lượng motion-spec | giữ đúng nhịp đã duyệt ở animatic |
| D3 | shot không duyệt chặn dựng và chốt | bỏ shot làm lệch lời dẫn; khung thay không phải picture lock |
| D4 | chuyển cảnh mặc định từ `transition_out`, Creator đổi được (cảnh báo); căn giữa ranh giới, giữ khung `d/2` | tổng thời lượng và mốc lời dẫn không đổi, như animatic |
| D5 | video-assembly dựng qua orchestrator, lệnh `assemble_picture_lock`, queue có sẵn | ADR-0061; không đổi topology |
| D6 | mỗi bản dựng một thư mục `edit/v{n}/b{b}/`, không ghi đè, chốt không chép | file đã cố định khi dựng |
| D7 | picture lock cần Creator duyệt đúng bản dựng hiện tại | mẫu: "cấu trúc dựng được duyệt" |
| D8 | lời dẫn chính thức = giọng từng câu bước 6 (N1; Creator chốt 2026-12-06); N2, N3 bị loại | khớp animatic tuyệt đối, ít việc nhất (§6) |
