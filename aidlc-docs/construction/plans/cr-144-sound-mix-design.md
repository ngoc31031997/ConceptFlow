# CR-144 · Bước 19 Âm thanh & mix (sound-mix): design (T2)

Trạng thái: **bản nháp, chờ Creator duyệt** · 2026-12-06 · nhánh tài liệu `docs/cr-141-146-design` (code sẽ ở `feature/cr-144-sound-mix`)
Mockup: [`cr-144-sound-mix-ui-mockup.html`](cr-144-sound-mix-ui-mockup.html) (T1). Contract: [`docs/contracts/sound-mix-v1.md`](../../../docs/contracts/sound-mix-v1.md). Quyết định kiến trúc: [ADR-0066](../../decisions/ADR-0066-sound-mix-from-picture-lock-and-licensed-audio-library.md) (theo [ADR-0063](../../decisions/ADR-0063-visual-service-owns-steps-16-21-and-deterministic-shot-builder.md), [ADR-0060](../../decisions/ADR-0060-versions-table-holds-draft.md), [ADR-0061](../../decisions/ADR-0061-animatic-video-built-by-video-assembly.md), [ADR-0065](../../decisions/ADR-0065-picture-lock-from-approved-shots-built-by-video-assembly.md)).

## 1. Mục tiêu

Bước 19 đặt nhạc nền và hiệu ứng (từ kho audio có giấy phép) dưới lời dẫn chính thức của picture lock, mix ra master audio và video có âm thanh, kiểm bằng máy (lời rõ, clipping, loudness, đồng bộ, giấy phép, thời lượng) và để Creator nghe duyệt rồi chốt cho bước 20.

- **Không có AI.** Mọi thứ tất định: cách mix, ducking, số đo, luật kiểm.
- Nhạc và hiệu ứng **chỉ** từ kho audio do Creator tải lên kèm `license_ref` và nguồn (Creator đã chốt); app không tự tải nhạc ngoài. Sổ quyền sử dụng asset hình chưa làm; bước 19 chỉ kiểm giấy phép audio.
- **video-assembly mix và đo** qua lệnh `mix_audio` đi qua orchestrator, như animatic (ADR-0061) và picture lock (ADR-0065). visual-service giữ tài liệu, kho, máy kiểm.

Luồng màn hình theo mockup: 1 Input → 2 Kho audio (upload) → 3 Track → 4 Thông số và nút Mix → 5 Kết quả kiểm và video nghe thử (thêm nút Duyệt, §12) → 6 Chốt.

Output: `sound-mix.json` ở visual-service (`sound_mix_versions`, `sound_mixes`). File `sound/v{n}/m{m}/final-mix.wav`, `video-with-final-audio.mp4`, `stems/voiceover.wav`, `stems/bed.wav`, `mix-project/mix.json` trên `/shared/{project_id}/`, do video-assembly ghi. Kho `licensed_audio_assets` (visual-db) + file `/shared/audio-library/{asset_id}/source.{ext}` (api-gateway ghi).

## 2. Phụ thuộc và chồng lấn

- **CR-143 (bước 18): chưa code** (design cùng nhánh, N1 đã chốt). Bước 19 đọc bản chốt `edit_manifest_versions` (cùng DB; nội bộ `GET /internal/v1/visual/{id}/edit-manifest`) và dùng `picture_lock_path`, `narration.voiceover_path`, `narration.lines[]`, `timeline.clips[]` (`shot_id`, `record_in/out_seconds`), `timeline.total_seconds`, `build.duration_seconds`, `build.narration_hash`, `render_settings.fps`, `source_versions`. Đã kiểm lại: mọi trường này có trong `edit-manifest-v1.md`. **CR-144 code sau CR-143.** Picture lock mang tiếng dẫn (aac) chỉ để xem; bước 19 **không** dùng âm thanh trong picture lock làm nguồn mix (đúng ghi chú CR-143 §2), mà dùng stem `voiceover-v{n}.wav`.
- **CR-141, CR-142:** không đọc trực tiếp; `SM-CHAIN` so các số trong `source_versions` của edit-manifest với bản chốt mới nhất của `shot_review_versions`, `animation_production_versions`, `motion_spec_versions` (cùng DB) và kịch bản (authoring `script-versions/latest`).
- **CR-145 (bước 20, final-qc):** đọc bản chốt sound-mix: `video_with_final_audio_path` (video hình + tiếng hoàn chỉnh — input mẫu bước 20), `measurements`. 145-T5 "video-assembly: đo kỹ thuật video cuối" **chồng lấn** với phần đo của 144-T5 (cùng hàm loudness/true peak/thời lượng): đề xuất 144-T5 đặt các hàm đo audio ở `adapters/qc/ffmpeg_probe.py` (mở rộng file có sẵn: thêm true peak bằng `ebur128=peak=true`, đo theo cửa sổ) để 145-T5 dùng lại, không viết lần hai. Mục "Audio: voice-over rõ, không clipping" của QC cuối có thể lấy thẳng từ `SM-CLARITY`, `SM-CLIP` của bản chốt — CR-145 quyết.
- **CR-146 (bước 21, delivery):** dùng `audio_tracks[].license` (ảnh chụp giấy phép lúc chốt: `requires_attribution`, `attribution_text`, `license_source`, `license_ref`) để sinh `credits.md`; dùng `mix.stems`, `mix.mix_project_path`, `final_mix_path` cho mục lưu trữ "Archive: audio/" của mẫu. CR-146 đọc ảnh chụp trong bản chốt, **không** đọc kho trực tiếp (kho có thể đổi sau khi chốt). Giấy phép hết hạn sau khi chốt bước 19 nhưng trước khi phát hành: bước 21 nên kiểm lại ngày (đề xuất cho CR-146, câu hỏi Q6).
- **Kho dùng chung `/shared/audio-library/` và `/shared/{id}/music/` hiện có:** thư mục `music/` của api-gateway là nhạc nền một file của luồng cũ (`background_music_path` trong saga render), không có giấy phép, không dùng ở bước 19. Không gộp ở CR này.
- **orchestrator, video-assembly:** thêm một cặp lệnh/sự kiện ngoài saga thứ tư (sau `assemble_animatic`, `render_shot` CR-141, `assemble_picture_lock` CR-143). Cùng file với CR-141/143: `services/orchestrator/internal/adapters/amqp/consumer.go`, `adapters/http/router.go`, `adapters/visual/client.go`, `cmd/orchestrator/main.go`; video-assembly `adapters/messaging/consumer.py` (dispatcher), `main.py`, `adapters/storage/artifact_paths.py`. Chỉ thêm nhánh; merge theo thứ tự CR.
- **api-gateway:** upload kho cần ffprobe; image hiện **không có** (§4). Plan đặt kho ở 144-T3 (visual-service) và gateway ở 144-T7; phần upload của gateway (handler multipart + thêm `ffmpeg` vào `Dockerfile`) nên chuyển hẳn vào 144-T3 hoặc tách task, vì T7 là màn hình — ghi để người chạy plan quyết (task này không sửa `tasks.html`).
- **File dùng chung khi code**: `router.go`, `main.go`, `db.go` của visual-service, `api-gateway/src/server.js`, `api-gateway/Dockerfile`, `web-gui` `App.tsx`, `utils/flow.ts`, `docs/contracts/README.md`, `shared-artifacts.md` (+ test hợp đồng), `aidlc-docs/decisions/README.md`. Không đụng llm-service, tts, authoring.
- **Số ADR:** ADR-0066 (đã kiểm hai lần: số lớn nhất trong `aidlc-docs/decisions/` lúc viết là 0065). CR-145, CR-146 viết song song phải kiểm lại.
- **Dòng bước 18 trong `docs/contracts/README.md`** vẫn ghi "lời dẫn (nguồn **chưa chốt** …)" dù N1 đã chốt: thuộc CR-143, task này không sửa; dòng bước 19 ghi N1.

## 3. Mẫu của Creator

`docs/document/animation_pipeline_realistic_io_example.md` mục 20 "Sound design & mixing". Mẫu không có JSON, nên:

| Mẫu | Schema | Ghi chú |
|---|---|---|
| input "bản dựng hình" | `picture_lock_path` | chép từ edit-manifest ghim |
| input "voice-over" | `audio_tracks[type=voiceover]` | stem `voiceover-v{n}.wav` của bước 18 (N1) |
| input "nhạc nền", "hiệu ứng âm thanh" | `audio_tracks[type=music\|sfx]` | từ kho audio có giấy phép |
| output `final-mix.wav` | `final_mix_path` = `sound/v{n}/m{m}/final-mix.wav` | tên file giữ đúng mẫu; thư mục `m{m}` (số lần mix) để không ghi đè |
| output `video-with-final-audio.mp4` | `video_with_final_audio_path` = `sound/v{n}/m{m}/video-with-final-audio.mp4` | như trên |
| "làm sạch lời dẫn" | `mix_settings.voice_highpass_hz` | **mở rộng**; TTS không có tạp âm nên v1 chỉ lọc thông cao, không khử ồn |
| "cân bằng nhạc và voice-over" | `gain_db`, `ducking`, `mix_settings.ducking_*` | |
| "đồng bộ hiệu ứng" | `start_seconds`, `anchor` | `anchor` **mở rộng** |
| "kiểm tra clipping và âm lượng" | `SM-CLIP`, `SM-LOUDNESS` + `measurements` | |
| "lời dẫn rõ" | `SM-CLARITY`, `SM-VOICE-SILENT` + `measurements.clarity[]` | |
| "âm thanh đồng bộ" | `SM-SYNC`, `SM-DURATION` | |
| "đáp ứng yêu cầu phát hành" | `SM-LOUDNESS`, `SM-CLIP`, `SM-LICENSE` | thông số hình phát hành thuộc bước 20 |

Mở rộng ghi rõ trong contract: `mix_settings`, `measurements`, `mix`, `approval`, `version`, `locked_at`, `source_versions`, và trường track `fade_*`, `loop`, `anchor`, `license`. Trường theo mockup (task): `audio_tracks` có loại, nguồn, gain, thời điểm, `license_ref`.

## 4. Kho audio có giấy phép

### 4.1 Đã kiểm gì

- visual-service **không mount** `/shared` (`docker-compose.yml`), image Go không có ffmpeg.
- api-gateway mount `/shared`, đã ghi mọi file Creator tải lên (`musicUploadHandler.js`: multer bộ nhớ, 20 MB, mp3/wav/ogg/m4a; `channelAssetUploadHandler.js`: đo ffprobe trên file tạm trước khi ghi vào `/shared`, "a rejected file is never written to the shared volume").
- `api-gateway/src/clients/mediaProbe.js` gọi `ffprobe`, nhưng `Dockerfile` (`node:20-alpine`) không cài ffmpeg và `docker exec api-gateway which ffprobe` → `ffprobe: not found`. **Hệ quả ngoài phạm vi:** upload intro/outro của `channel-assets` hiện chắc chắn lỗi ở bước đo (chưa chạy thử, chỉ suy từ code + container); báo để Creator biết.
- video-assembly có ffmpeg/ffprobe nhưng không có HTTP.

### 4.2 Quyết định (ADR-0066 K1)

- Bảng `licensed_audio_assets` ở visual-db, **dùng chung mọi dự án** (giấy phép thuộc Creator/kênh). Xoá mềm (`deleted_at`) để bản chốt cũ vẫn truy được id.
- api-gateway nhận `POST /v1/audio-library` (multipart), đo bằng ffprobe trên file tạm, gọi visual-service đăng ký dòng (`uploading`), chép vào `/shared/audio-library/{asset_id}/source.{ext}`, báo `stored` (`ready`). Thứ tự và xử lý lỗi ở contract §Kho audio. Image api-gateway **thêm `ffmpeg`** (`apk add --no-cache ffmpeg`); kích thước tăng thêm chưa đo.
- Định dạng: wav, mp3, flac (mockup). Giới hạn đề xuất (biến môi trường, chưa đo): `AUDIO_LIBRARY_MAX_BYTES` 200 MB (wav 48 kHz stereo 24 bit 10 phút ≈ 173 MB), `AUDIO_LIBRARY_MAX_SECONDS` 1800. Dùng `multer.diskStorage` (không giữ 200 MB trong bộ nhớ gateway; giới hạn bộ nhớ container gateway chưa kiểm).
- Tình trạng: `usable` / `missing_license` / `expired` / `uploading`, tính mỗi lần đọc; hết hạn theo ngày `Asia/Ho_Chi_Minh`. Chỉ `usable` chọn được làm track mới; track đã có mà file thành `expired` → `SM-LICENSE` (lỗi).
- Sửa giấy phép (`PUT`, khoá lạc quan `revision`) **không** làm mix cũ (mockup có ghi "cần mix lại": bỏ).
- Xoá: bị chặn nếu bản chốt nào dùng (`audio_in_use_locked`); bản nháp dùng thì cần `confirm=true`, track bị bỏ khỏi các bản nháp đó (kể cả dự án khác, có danh sách trong hộp xác nhận). File mồ côi khi gateway xoá lỗi được báo (`file_left`), không im lặng.
- Lúc chốt sound-mix, giấy phép của mỗi track được **chụp** vào `audio_tracks[].license`; sửa kho sau đó không đổi bản chốt.
- `shared-artifacts.md`: phải thêm `/shared/audio-library/{asset_id}/source.{ext}` (chủ ghi api-gateway, không thuộc dự án, không purge theo dự án) và `/shared/{project_id}/sound/` (video-assembly) + test hợp đồng — việc của task code, task này không sửa file đó.

Phương án đo bất đồng bộ ở video-assembly (K2) giữ được image gateway nhưng thêm một cặp lệnh/sự kiện và trạng thái `probing`; câu hỏi Q1.

## 5. Input, phiên bản, phát hiện đổi

| # | Input | Bước | Chủ | Đọc thế nào | Dùng để |
|---|---|---|---|---|---|
| 1 | `edit-manifest.json` | 18 | visual-service | cùng DB, bản chốt mới nhất | picture lock, stem lời dẫn, mốc câu, mốc shot, thời lượng, cổng vào |
| 2 | kho audio | 19 | visual-service | cùng DB | file nhạc/hiệu ứng, giấy phép |
| 3 | chuỗi 17/16/13/7 | — | visual-service, authoring | cùng DB; kịch bản qua `script-versions/latest` | chỉ để so (`SM-CHAIN`) |

**`input_refs`**: `{"edit_manifest": 1, "shot_review": 1, "animation_production": 1, "motion_spec": 2, "script": 4}`. Chỉ `edit_manifest` là chọn; các số khác chép từ `source_versions` của edit-manifest ghim.

Mockup có thêm `voiceover.wav` (bước 16), `script-final.json` (bước 7), `picture-lock-v1.mp4` (bước 18) thành ô riêng: bỏ — stem lời dẫn và picture lock nằm trong edit-manifest (cùng một bản chốt, không thể lệch nhau); mã câu đã có trong `narration.lines`.

Phát hiện đổi (không xoá gì):

- edit-manifest có bản chốt mới hơn → `SM-INPUT-STALE`, nút "Dùng v{m}". Refresh: thay `source` + `duration_seconds` của track lời dẫn; tính lại `start_seconds` của track có `anchor` theo `record_in_seconds` mới; track không neo giữ giây tuyệt đối và hiện `SM-TIMING-REVIEW` khi `timeline_hash` đổi, tới khi Creator lưu lại; track vượt độ dài mới → `SM-TRACK-TRIM`; `approval` về `null`; bản mix cũ → `SM-MIX-STALE` ("picture lock"/"lời dẫn"). Hộp xác nhận "Dùng bản mới" của mockup liệt kê đúng các ảnh hưởng này.
- Chuỗi phía trên đổi → `SM-CHAIN` ("Mở bước 18").
- Không có bản chốt edit-manifest → cổng đóng (`409 inputs_missing`); kho vẫn dùng được.

## 6. Track, ducking, đồng bộ

- **Lời dẫn**: một track `AUD-VO-001` máy tạo, không xoá, không dời (`start 0`, dài đúng timeline); Creator chỉ đổi `gain_db`. Giọng TTS nội bộ không cần `license_ref` (mockup); điều khoản dùng giọng của nhà cung cấp TTS (Azure/Edge/Google) thuộc sổ quyền, chưa làm (Q5).
- **Nhạc/hiệu ứng**: thêm từ kho (`usable`); `type` = `kind` của file. Creator đặt `start_seconds` (hoặc `anchor {shot_id, offset_seconds}`), đoạn lấy trong file, gain, fade, `loop` (nhạc), `ducking` (nhạc).
- **Đồng bộ hiệu ứng (anchor)**: mockup nói "lệch so với mốc đồng bộ của motion-spec ≤ 40 ms". Motion-spec v1 không có mốc âm thanh, và thời điểm track do máy đặt chính xác (không có sai số để đo), nên "đồng bộ" ở v1 là: (a) hiệu ứng neo theo shot đi theo shot khi timeline đổi và lỗi khi shot không còn; (b) đo lệch luồng tiếng – luồng hình trong mp4 cuối. Mốc âm thanh theo action (ví dụ "whoosh khi vật bay vào") cần trường mới ở motion-spec — đề xuất cho motion-spec v2, câu hỏi Q4.
- **Ducking (ADR-0066 D1)**: đường bao gain từ mốc câu `narration.lines`, hạ đúng `ducking_db`, dốc `attack`/`release`, gộp các câu sát nhau. Không dùng `sidechaincompress` như `assemble_video` (mức hạ phụ thuộc tín hiệu, không khớp số trên màn).

## 7. Đường mix

```text
web-gui ─ POST /v1/projects/{id}/sound-mix/mix ─▶ visual-service
visual-service: kiểm mã chặn mix, tính kế hoạch (tất định), ghi sound_mixes(pending)
visual-service ─ POST /internal/v1/projects/{id}/sound-mix {mix_no, plan} ─▶ orchestrator
orchestrator ─ mix_audio (commands.direct / video_assembly → video_assembly.commands) ─▶ video-assembly
video-assembly: ffmpeg mix + đo → /shared/{id}/sound/v{n}/m{m}/{final-mix.wav, video-with-final-audio.mp4, stems/, mix-project/mix.json}
video-assembly ─ audio_mixed | audio_mix_failed (outbox → orchestrator.events) ─▶ orchestrator
orchestrator ─ POST /internal/v1/visual/{id}/sound/mixes/{m}/result ─▶ visual-service
```

Nơi cần sửa (mọi thay đổi là thêm, theo mẫu animatic/picture lock; đã đọc `services/video-assembly/adapters/messaging/consumer.py` (dispatcher, dòng `REGISTRY.is_cancelled`), `adapters/assembly/ffmpeg_assembler.py` (`DUCKING_FILTER`, `LOUDNORM_FILTER`, `amix normalize=0`), `adapters/qc/ffmpeg_probe.py`, `domain/qc_rules.py`, `main.py`; orchestrator theo CR-143 §9):

- **video-assembly** (144-T5): `domain/sound_mix.py` (đọc và kiểm kế hoạch, tính đường bao ducking — hàm thuần); `adapters/assembly/ffmpeg_sound_mix.py` (đồ thị lọc: `highpass`, `atrim`/`aloop`, `afade`, `volume`, `adelay`, đường bao ducking bằng `volume` theo biểu thức thời gian, `amix normalize=0`, hai lượt `loudnorm linear=true`; mux `-c:v copy` + aac 256 kb/s + `+faststart`; thư mục tạm → đổi tên); đo ở `adapters/qc/ffmpeg_probe.py` (thêm true peak `ebur128=peak=true`, loudness theo cửa sổ trên stem, `start_time` hai luồng); `adapters/messaging/sound_mix.py` (handler inbox/outbox như `AssembleAnimaticCommandHandler`); đăng ký `mix_audio`; `purge_project_artifacts` xoá `/shared/{id}/sound/`.
- **orchestrator** (144-T6): `application/sound_mix.go` (`Dispatch`, `HandleEvent`, `FailUndelivered`, `IsSoundMixEvent`, cổng `SoundMixVisualPort.SaveSoundMixResult`); route `POST /internal/v1/projects/{project_id}/sound-mix`; nhánh sự kiện ngoài saga và nhánh DLQ cho `mix_audio`; client gọi `…/sound/mixes/{m}/result`.
- **Huỷ bước saga (rủi ro đã ghi ở CR-143):** dispatcher của video-assembly bỏ mọi lệnh của dự án có lệnh huỷ (`REGISTRY.is_cancelled`, đã đọc: chỉ `ack` và log, không sự kiện) và `CancelAwareOutbox` bỏ sự kiện của lệnh bị huỷ. Với `mix_audio` (ngoài saga) bản mix sẽ treo tới `SOUND_MIX_TIMEOUT`. T5 phải loại `mix_audio` khỏi phép bỏ này, hoặc khi bỏ thì phát `audio_mix_failed`; không bao giờ im lặng. Nên làm một lần chung cho `assemble_animatic`, `assemble_picture_lock`, `mix_audio` (danh sách lệnh ngoài saga trong dispatcher) — đề xuất cho task code đầu tiên chạm dispatcher (143-T4).
- **infra/rabbitmq/definitions.json: không cần đổi.** Đã kiểm: `commands.direct` routing key `video_assembly` → `video_assembly.commands` (TTL 24 h, DLX `dlx.direct` → `video_assembly.commands.dlq`); `events.direct` routing key `orchestrator` → `orchestrator.events` (DLQ `orchestrator.events.dlq`).
- **api-gateway** (144-T3/T7): upload/xoá/phát kho (§4), proxy `/v1/audio-library…` và `/v1/projects/{id}/sound-mix…`, `/documents/sound-mix.json`, phát file `/v1/projects/{id}/sound/v{n}/m{m}/{file}`; `Dockerfile` thêm `ffmpeg`.

**Hàng chờ và huỷ mix:** như bước 18 — một bản nháp một bản mix `pending`/`running` (`409 mix_running`); khi đang mix, track và thông số khoá; bản cũ giữ tới khi bản mới `ready`; `SOUND_MIX_TIMEOUT` đề xuất 20 phút (chưa đo); "Huỷ mix" chỉ đánh `cancelled`, không dừng ffmpeg; mockup có thanh tiến độ "bước 3/5 · 58 %" — v1 không có tiến độ theo phần trăm (video-assembly không báo tiến độ cho lệnh ngoài saga), màn chỉ hiện "đang mix".

## 8. Schema, lưu trữ, API

Theo contract. Tóm tắt:

```text
sound-mix.json
├─ schema_version "1.0", project_id, document_id "sound-mix-v{n}", status in_progress|locked
├─ final_mix_path, video_with_final_audio_path                     ← output mẫu
├─ picture_lock_path                                               ← input mẫu "bản dựng hình"
├─ audio_tracks[{track_id, type voiceover|music|sfx, source{kind, asset_id|edit_manifest_version, file_path, sha256},
│                start_seconds, source_in_seconds, duration_seconds, gain_db, *fade_in/out_seconds, *loop,
│                ducking, *anchor{shot_id, offset_seconds}, license_ref, *license{…}}]
├─ *mix_settings {sample_rate, channels, loudness_target_lufs, true_peak_max_dbtp, ducking_db, …, voice_highpass_hz}
├─ *measurements {durations, integrated_lufs, true_peak_dbtp, loudness_range_lu, av_offset_seconds, clarity[]}
├─ *mix {mix_no, mixed_at, mix_hash, mix_project_path, stems{voiceover, bed}}
├─ *approval {approved_by, approved_at, mix_no, note}
└─ *version, *locked_at, *source_versions
```

- **`sound_mix_versions`** (ADR-0060): track nằm trong `doc` của bản nháp; **không bảng con** — kết quả mix về cho cả bản, không theo từng track (luật ADR-0063). Chỉ mục GIN trên `doc` để tìm file kho đang dùng.
- **`sound_mixes`**: nhật ký mỗi lần mix (như `edit_builds`), giữ `plan`, `mix_hash`, đường dẫn, `measurements`.
- **`licensed_audio_assets`** + đếm `audio_library_seq`.
- Route: contract §Route công khai, §Route kho, §Route nội bộ.

## 9. Máy kiểm: ngưỡng đề xuất (chưa đo)

| Ngưỡng | Đề xuất | Căn cứ | Biến |
|---|---|---|---|
| Lời/nền lỗi | < 6 LU | nền chỉ thấp hơn lời ~2 lần độ to cảm nhận: lời bị lấn rõ | `SOUND_MIX_CLARITY_ERROR_LU` |
| Lời/nền cảnh báo | < 10 LU | mockup minh hoạ 12 LU; chọn 10 để bớt báo động giả lúc đầu (cùng tinh thần `QCThresholds`: nới trước, siết sau) | `SOUND_MIX_CLARITY_WARN_LU` |
| True peak | ≤ `true_peak_max_dbtp`, mặc định −1,0 dBTP | mockup; `LOUDNORM_FILTER` hiện đặt TP −1,5 nên −1,0 còn 0,5 dB dư | trong `mix_settings` |
| Loudness | −14 LUFS ± 1,5 LU | `LOUDNORM_FILTER` −14 và `QC_LOUDNESS_TOLERANCE_LU` 1,5 hiện có; mockup ghi ± 1 | đích trong `mix_settings`; `SOUND_MIX_LOUDNESS_TOLERANCE_LU` |
| Lệch tiếng-hình | ≤ 0,02 s | dưới ngưỡng cảm nhận thường nêu (~45 ms tiếng sớm); mux `-c:v copy` nên lệch thật chỉ do container | `SOUND_MIX_AV_OFFSET_TOLERANCE_SECONDS` |
| Thời lượng | ≤ 1/`fps` | như `ED-DURATION` | — |
| Giấy phép sắp hết | 30 ngày | — | `SOUND_MIX_LICENSE_WARN_DAYS` |
| Số track tối đa | 32 | giới hạn đầu vào ffmpeg hợp lý | `SOUND_MIX_MAX_TRACKS` |

Mockup ghi "ngưỡng là cấu hình của dự án": v1 là biến môi trường của visual-service (cấu hình toàn app), trừ đích loudness và trần true peak nằm trong `mix_settings` của từng tài liệu. Cấu hình theo dự án: câu hỏi Q3.

`qc_rules.py` không được gọi từ visual-service (Python, khác service); bước 19 dùng lại **số đo** (cách đo `loudnorm`/`astats` của `ffmpeg_probe.py`, đổi sang true peak) và **giá trị mặc định** (−14 LUFS, 1,5 LU), còn luật viết lại trong domain Go của visual-service theo khuôn máy kiểm bước 13–21. Khác biệt cố ý: `qc_rules` im lặng khi thiếu số đo ("cổng hỏng không thành cổng khoá"); ở bước 19 thiếu số đo là `SM-MEASURE-MISSING` (lỗi), vì chốt một bản mix chưa kiểm được là báo đạt giả.

## 10. Test case (mô tả)

Domain visual-service (dữ liệu giả, không gọi service thật):

| Mã | Đạt | Không đạt |
|---|---|---|
| `SM-INPUT-STALE` | ghim edit-manifest v1 = chốt mới nhất | bước 18 chốt v2 → lỗi, thông điệp có "v2" và "Dùng v2" |
| `SM-CHAIN` | mọi số trong `source_versions` = mới nhất | shot-review chốt v2, edit-manifest ghim v1 → lỗi "Mở bước 18" |
| `SM-VOICE-MISSING` | có stem, có `AUD-VO-001` | edit-manifest `voiceover_path = ""` → lỗi thứ nhất; xoá track lời dẫn bằng dữ liệu dựng tay → lỗi thứ hai |
| `SM-TRACK` | nhạc 0–12 s, gain −18, fade 1+2 s | bắt đầu 12,0 s khi timeline 12 s; `source_in 50 + duration 20` với file 60 s, không `loop`; gain +15; fade 1+1 cho track 1,5 s; ducking ở sfx; sfx trỏ file `music`; track lời dẫn `start 1` |
| `SM-LICENSE` | `license_ref` + nguồn, không hạn | thiếu `license_ref`; thiếu nguồn; `expires_on` 2026-12-01 kiểm ngày 2026-12-06; file `deleted_at` / `uploading` |
| `SM-SYNC` | sfx neo SH-002 còn trong timeline; `av_offset 0,0` | refresh sang timeline không còn SH-002 → lỗi chặn mix; `av_offset 0,05` → lỗi |
| `SM-NO-MIX` | có bản `ready` của phiên bản nháp | chưa mix; chỉ có bản `ready` của phiên bản trước |
| `SM-MIX-FAILED` | bản mới nhất `ready` sau một bản lỗi | bản mới nhất `failed` → thông điệp chứa đúng lỗi |
| `SM-MIX-STALE` | hash khớp | đổi gain sau mix → "track"; đổi `ducking_db` → "thông số mix"; refresh edit-manifest → "picture lock"; sửa giấy phép → **vẫn đạt** |
| `SM-MEASURE-MISSING` | đủ số đo | kết quả `ready` thiếu `true_peak_dbtp` → lỗi, không có `SM-CLIP` đạt giả |
| `SM-CLIP` | −1,3 dBTP, trần −1,0 | −0,2 dBTP → lỗi nêu −0,2 và −1 |
| `SM-LOUDNESS` | −14,2 LUFS | −16,0 LUFS → lỗi |
| `SM-CLARITY` | mọi câu ≥ 10 LU; nền im (`diff null`) | 8 LU → cảnh báo; 4 LU → lỗi nêu mã câu và khoảng giây |
| `SM-VOICE-SILENT` | mọi câu từ 0,4 s có `voice_lufs`; nền im; câu ngắn hơn 0,4 s | câu từ 0,4 s có `voice_lufs: null` → lỗi nêu mã câu và khoảng giây, chặn chốt |
| `SM-DURATION` | 60 fps, wav 12,00 s, picture lock 12,00 s | wav 12,05 s → lỗi |
| `SM-NOT-REVIEWED` | `approval.mix_no` = bản hiện tại | chưa duyệt; duyệt m2 rồi mix m3 → nêu "m3" |
| `SM-TRACK-TRIM` | nhạc hết trong timeline | nhạc 0–15 s, timeline 12 s → cảnh báo |
| `SM-TIMING-REVIEW` | refresh không đổi `timeline_hash` | timeline đổi → cảnh báo mỗi track không neo; lưu track → hết |
| `SM-LICENSE-SOON` | hạn sau 60 ngày | hạn sau 10 ngày → cảnh báo |
| `SM-ATTRIBUTION` | không yêu cầu | yêu cầu ghi công → cảnh báo kèm câu ghi công |

Test khác: tính đường bao ducking (gộp câu sát nhau; dốc attack/release; không có câu → không hạ); `mix_hash` không gồm trường giấy phép; refresh tính lại `start` của track neo; `POST /tracks` với file `expired` → `409 asset_not_usable`; xoá file kho dùng ở bản chốt → `409 audio_in_use_locked`, ở bản nháp không `confirm` → `409 audio_in_use_draft`, có `confirm` → track bị bỏ, `revision` tăng, `approval` về `null`; chốt chụp giấy phép, sửa kho sau đó không đổi bản chốt; chốt khi giấy phép vừa hết hạn trong ngày → `checks_failed`; `cancel` rồi kết quả về → `409 mix_finished`; mở khoá bỏ `license` ảnh chụp, `approval` về `null`.

api-gateway (ffprobe giả): đuôi `.ogg` → `415`; file không có luồng audio → `422`, không có gì dưới `/shared/audio-library/`; visual-service trả `502` → file tạm bị xoá; ghi file lỗi → gọi `abort`; quá `AUDIO_LIBRARY_MAX_BYTES` → `413`.

video-assembly (ffmpeg giả cho đồ thị lọc, một test ffmpeg thật nhỏ): kế hoạch sai mỗi luật → `audio_mix_failed` nêu lý do; `output.dir` đã có → lỗi; đường dẫn track ngoài `/shared/audio-library/` → lỗi; đồ thị lọc có `highpass=f=80`, `adelay` đúng ms, `amix normalize=0`, đường bao ducking đúng cửa sổ; file thật: lời 2 s + nhạc 2 s → `final-mix.wav` dài 2,0 s ± 1 khung, video `-c:v copy` giữ nguyên số khung picture lock, loudness trong ± 1,5 LU của đích; phép đo hỏng → trường vắng (không số giả); lỗi ffmpeg → sự kiện lỗi, thư mục tạm bị xoá; bị bỏ do huỷ saga → vẫn có `audio_mix_failed`.

## 11. Chốt và mở khoá

- `POST /lock {note}`: kiểm điều kiện chốt (kể cả ngày hết hạn giấy phép hôm nay), dựng tài liệu đầy đủ từ bản nháp, bản mix hiện tại (`final_mix_path`, `video_with_final_audio_path`, `measurements`, `mix`), `approval`; chụp giấy phép vào track. Không chép file (mockup "tạo bản cố định … cùng final-mix.wav và video-with-final-audio.mp4": file đã cố định ở `sound/v{n}/m{m}/`).
- `POST /unlock`: bản nháp `version + 1`, chép track (bỏ ảnh chụp giấy phép) và thông số; `approval` về `null`; phải mix lại. Bước 20 dùng bản chốt cũ tới lần chốt sau.
- Xoá dự án: xoá dòng `sound_mix_versions`, `sound_mixes`; video-assembly xoá `/shared/{id}/sound/`; kho không bị đụng.

## 12. Đối chiếu mockup (T1) và chỗ phải sửa khi code UI

| Mockup | Contract | Sửa |
|---|---|---|
| Input `voiceover.wav` "Bước 16", `script-final.json`, `picture-lock-v1.mp4` là ô riêng | chỉ `edit-manifest.json` (chứa picture lock + stem lời dẫn); chuỗi lệch là `SM-CHAIN` | bỏ ba ô; ô edit-manifest nêu picture lock và stem |
| Track lời đọc `audio/voiceover.wav`, nguồn "Bước 16 · giọng đọc chính thức" | `edit/v{n}/b{b}/voiceover-v{n}.wav`, nguồn "Bước 18 · stem lời dẫn (giọng bước 6)" | sửa chữ |
| File kho `audio/music-theme.wav` | `audio-library/AUDLIB-0001/source.wav` + `title` | đổi |
| Output `audio/final-mix.wav`, `renders/video-with-final-audio.mp4` | `sound/v{n}/m{m}/final-mix.wav`, `…/video-with-final-audio.mp4` | đổi |
| "Sửa giấy phép … đánh dấu mix lại" | giấy phép không làm mix cũ | bỏ dòng ảnh hưởng "cần mix lại" |
| "Xoá khỏi kho": track đang dùng bị bỏ | thêm: bị chặn khi bản chốt dùng; nêu dự án khác bị ảnh hưởng | thêm câu chữ |
| Ngưỡng 12 LU / −1 dBTP / 40 ms; "cấu hình của dự án" | 10/6 LU, −1 dBTP (Creator đặt), 0,02 s lệch tiếng-hình; biến môi trường toàn app | sửa câu chữ; ngưỡng đọc từ `GET /` |
| `SM-SYNC` "lệch mốc SC-004 ở SH-003 120 ms … dời về 5,0 s" | track neo theo shot (máy đặt đúng); `SM-SYNC` = neo mất shot / lệch tiếng-hình | thêm ô "Neo vào shot" trong hộp Sửa track; sửa thông điệp |
| `SM-CLARITY` cảnh báo theo đoạn | theo từng câu, lỗi < 6 LU, cảnh báo < 10 LU | sửa |
| `SM-LOUDNESS`, `SM-DURATION` chỉ hiện "Đạt" | là luật thật, có thể lỗi | như contract |
| — | thêm `SM-INPUT-STALE`, `SM-CHAIN`, `SM-VOICE-MISSING`, `SM-TRACK`, `SM-NO-MIX`, `SM-MIX-FAILED`, `SM-MIX-STALE`, `SM-MEASURE-MISSING`, `SM-NOT-REVIEWED`, `SM-TRACK-TRIM`, `SM-TIMING-REVIEW`, `SM-LICENSE-SOON`, `SM-ATTRIBUTION` | thêm |
| Không có nút Duyệt | `PUT /approval` (R1); chốt cần duyệt đúng bản mix | thêm nút "Duyệt bản mix" ở khối 5 |
| Thanh tiến độ "bước 3/5 · 58 %" | không có tiến độ phần trăm (v1) | chỉ "Đang mix" |
| "Huỷ mix" | đánh `cancelled`, không dừng ffmpeg | thêm câu "video-assembly có thể vẫn chạy nốt" |
| Upload: wav, mp3, flac; trường license_ref, nguồn, hết hạn, điều kiện | thêm `title`, `license_url`, `requires_attribution`, `attribution_text`; giới hạn 200 MB / 30 phút | thêm ô |
| Thông số: sample rate, kênh, loudness, true peak, ducking | thêm `attack`, `release`, `voice_highpass_hz` (khối "nâng cao") | thêm |
| Track: bắt đầu, gain, ducking, file | thêm đoạn lấy (`source_in`, `duration`), fade, `loop`, neo shot | thêm |

## 13. Rủi ro

- **Lệnh huỷ saga nuốt `mix_audio`** (§7) nếu T5 quên; cùng rủi ro với `assemble_animatic` hiện có và `assemble_picture_lock` (CR-143).
- **ffmpeg trong image api-gateway:** image lớn hơn, build lâu hơn (chưa đo); nếu Creator không muốn, đổi sang K2 (Q1). Upload intro/outro hiện có nhiều khả năng đang lỗi vì thiếu ffprobe (§4.1).
- **Upload lớn qua gateway:** 200 MB qua Express/multer; giới hạn bộ nhớ container gateway và timeout proxy chưa kiểm; dùng `diskStorage`.
- **Ngưỡng chưa đo:** `SM-CLARITY` có thể báo động giả (đo loudness momentary trong câu ngắn < 1 s dao động mạnh); câu ngắn hơn 0,4 s không đủ một cửa sổ momentary — đề xuất bỏ qua câu < 0,4 s và báo trong `clarity[]` (`diff_lu: null`, `note: "câu quá ngắn"`), cần kiểm khi code.
- **Loudnorm hai lượt `linear=true`:** khi đích loudness cần tăng nhiều mà true peak đã sát trần, ffmpeg tự chuyển sang chế độ động (không còn tuyến tính) → hiệu lời/nền đo trên stem trước chuẩn hoá có thể khác chút sau chuẩn hoá; `SM-CLIP`/`SM-LOUDNESS` vẫn đo trên master thật.
- **Kho dùng chung:** xoá một file bỏ track ở bản nháp dự án khác; có xác nhận và danh sách.
- **Giấy phép hết hạn sau khi chốt:** bản chốt không tự đổi; bước 21 nên kiểm lại (Q6).
- **Dung lượng:** mỗi lần mix giữ wav 24 bit + mp4 + hai stem tới khi xoá dự án.
- **Thời gian mix:** chép luồng hình nên nhanh hơn dựng hình; hai lượt loudnorm + đo theo câu đọc audio nhiều lần; timeout ffmpeg của video-assembly đặt riêng và đo ở T5.

## 14. Giả định chưa xác minh và câu hỏi mở

Giả định (task code phải kiểm, sai thì báo lại):

- **G1.** Stem `voiceover-v{n}.wav` của bước 18 là wav 48 kHz mono dài đúng `timeline.total_seconds` và `narration.lines[].start_seconds/duration_seconds` khớp vị trí câu trong stem (theo contract CR-143; chưa code).
- **G2.** Picture lock mp4 có `start_time` luồng hình 0 và mux `-c:v copy` + audio mới không làm lệch (chưa chạy thử).
- **G3.** ffmpeg của image video-assembly (Debian `python:3.12-slim` + `ffmpeg`) có `ebur128` với `peak=true`, `loudnorm` hai lượt, `aloop`, `afade`, `adelay`; tốc độ chưa đo.
- **G4.** `apk add ffmpeg` trên `node:20-alpine` cho ffprobe dùng được trong gateway (chưa build thử).
- **G5.** Mọi ngưỡng ở §9, `SOUND_MIX_TIMEOUT` 20 phút, `AUDIO_LIBRARY_MAX_BYTES` 200 MB, `AUDIO_LIBRARY_MAX_SECONDS` 1800, aac 256 kb/s, mặc định gain nhạc −18 / sfx −12 là đề xuất, chưa đo.
- **G6.** Cách đo "lời rõ" (trung bình năng lượng loudness momentary trên từng stem trong cửa sổ câu) đại diện được độ dễ nghe; chưa đối chiếu với tai Creator trên video thật.

Câu hỏi mở cho Creator:

- **Q1.** Đo file lúc tải lên bằng ffprobe trong api-gateway (thêm ffmpeg vào image — đề xuất, K1) hay đo bất đồng bộ ở video-assembly (K2: không đổi image, thêm một cặp lệnh, Creator chờ mới biết file hỏng)?
- **Q2.** Kho audio dùng chung mọi dự án (đề xuất) hay riêng từng dự án?
- **Q3.** Ngưỡng kiểm là cấu hình toàn app (biến môi trường, đề xuất v1) hay theo từng dự án như mockup ghi?
- **Q4.** Mốc âm thanh theo action ("hiệu ứng khi vật bay vào") cần trường mới ở motion-spec (v2); v1 chỉ neo hiệu ứng theo shot + offset — đồng ý?
- **Q5.** Lời dẫn TTS không cần `license_ref` (mockup); điều khoản dùng giọng của nhà cung cấp TTS ghi ở sổ quyền sau — đồng ý?
- **Q6.** Bước 21 có kiểm lại hạn giấy phép lúc xuất/đăng không (đề xuất có; quyết ở CR-146)?
- **Q7.** Bắt Creator nghe duyệt đúng bản mix trước khi chốt (R1, đề xuất; mockup chưa có nút Duyệt)?

## 15. Quyết định thiết kế

| # | Quyết định | Lý do |
|---|---|---|
| D1 | visual-service làm chủ `sound-mix` và kho; `sound_mix_versions` (track trong `doc`) + nhật ký `sound_mixes`; không event | ADR-0063, ADR-0060; kết quả mix về cho cả bản |
| D2 | input duy nhất là bản chốt edit-manifest (picture lock + stem lời dẫn + mốc câu) | một bản chốt, không thể lệch nhau |
| D3 | kho `licensed_audio_assets` dùng chung, api-gateway nhận và đo file, ghi `/shared/audio-library/` | đúng khuôn upload; visual-service không mount `/shared` |
| D4 | chỉ file `usable` thành track; giấy phép chụp vào bản chốt; xoá bị chặn khi bản chốt dùng | Creator chốt: chỉ kho có giấy phép; credits bước 21 cần dữ liệu cố định |
| D5 | ducking theo mốc câu, mức hạ đúng số Creator đặt | tất định, giải thích được |
| D6 | video-assembly mix + đo số thô; visual-service sinh `SM-*` theo ngưỡng cấu hình; thiếu số đo là lỗi | như CR-142; không báo đạt giả |
| D7 | video cuối chép nguyên luồng hình picture lock | hình đã duyệt ở bước 18 không bị mã hoá lại |
| D8 | Creator nghe duyệt đúng bản mix trước khi chốt | "lời dẫn rõ" cuối cùng là việc của tai |
| D9 | lệnh `mix_audio` qua queue có sẵn; không bị nuốt khi huỷ saga | ADR-0061/0065; không đổi topology |
