# sound-mix v1 (visual-service + api-gateway + orchestrator + video-assembly)

Hợp đồng của bước 19 "Âm thanh & mix". Gồm:

- kho audio có giấy phép: bảng `licensed_audio_assets` ở visual-service, file ở `/shared/audio-library/` do api-gateway ghi, route upload/sửa/xoá;
- tài liệu `sound-mix.json` (schema `"1.0"`), bảng `sound_mix_versions` và nhật ký `sound_mixes` ở visual-service;
- route công khai (api-gateway → visual-service, tiền tố `/v1/projects/{id}/sound-mix`), route xuất file, phát file, route nội bộ đọc bản chốt;
- đường mix: visual-service → orchestrator → video-assembly (`mix_audio`) → orchestrator → visual-service.

Thiết kế: [`cr-144-sound-mix-design.md`](../../aidlc-docs/construction/plans/cr-144-sound-mix-design.md). Mockup: `cr-144-sound-mix-ui-mockup.html` (mã `SM-*` và các ngưỡng 12 LU / −1 dBTP / 40 ms trong mockup là minh hoạ; contract này là bản đúng). Quyết định: [ADR-0066](../../aidlc-docs/decisions/ADR-0066-sound-mix-from-picture-lock-and-licensed-audio-library.md); chủ tài liệu theo [ADR-0063](../../aidlc-docs/decisions/ADR-0063-visual-service-owns-steps-16-21-and-deterministic-shot-builder.md); lưu trữ theo [ADR-0060](../../aidlc-docs/decisions/ADR-0060-versions-table-holds-draft.md); đường thực thi theo [ADR-0061](../../aidlc-docs/decisions/ADR-0061-animatic-video-built-by-video-assembly.md) và [ADR-0065](../../aidlc-docs/decisions/ADR-0065-picture-lock-from-approved-shots-built-by-video-assembly.md).

Bước này **không có AI**. Nhạc và hiệu ứng **chỉ** lấy từ kho audio do Creator tải lên kèm `license_ref` và nguồn; app **không tự tải nhạc ngoài**. Lời dẫn là stem `voiceover-v{n}.wav` của bước 18 (N1, giọng từng câu của bước 6). Thân và trả về là JSON (trừ upload là multipart); lỗi `{"error":"<thông báo tiếng Việt>","code":"<mã>"}`, `code` có thể vắng. Không có event hay outbox của tài liệu (ADR-0060); chỉ lệnh/sự kiện thực thi `mix_audio` đi qua RabbitMQ, như animatic và picture lock.

Mọi ngưỡng ghi "đề xuất" trong contract này **chưa đo trên video thật**; chúng là biến môi trường của visual-service (`SOUND_MIX_*`), đặt mặc định như dưới, siết hay nới sau khi đo (cùng cách `QCThresholds` của video-assembly).

## Input

| Input | Bước | Nguồn | Phần dùng |
|---|---|---|---|
| `edit-manifest.json` | 18 | `edit_manifest_versions` bản chốt mới nhất (cùng DB; nội bộ là `GET /internal/v1/visual/{id}/edit-manifest`, [`edit-manifest-v1.md`](edit-manifest-v1.md)) | `picture_lock_path` (bản dựng hình), `narration.voiceover_path` (voice-over), `narration.lines[]` (cửa sổ lời đọc cho ducking và luật lời rõ), `timeline.clips[]` (`shot_id`, `record_in_seconds`, `record_out_seconds`), `timeline.total_seconds`, `build.duration_seconds`, `render_settings.fps`, `source_versions` |
| kho audio có giấy phép | 19 | `licensed_audio_assets` (cùng DB) | file nhạc nền và hiệu ứng, `license_ref`, nguồn, hạn, điều kiện |

Bản nháp ghim `input_refs = {edit_manifest, shot_review, animation_production, motion_spec, script}`. Chỉ `edit_manifest` là bản tự chọn; các số khác chép từ `source_versions` của edit-manifest ghim để so chuỗi.

### Cổng vào

Bước 19 chạy khi có bản chốt `edit-manifest`. Không có → `409 inputs_missing` ("edit-manifest.json chưa chốt ở bước 18"), ô input hiện "Chưa chạy được" kèm nút "Mở bước 18". Kho audio vẫn xem, tải lên và sửa được khi cổng đóng (kho không thuộc dự án).

### Phát hiện input đã đổi

- edit-manifest có bản chốt mới hơn bản ghim → ô `stale`, `SM-INPUT-STALE`, nút "Dùng v{m}" (`POST /inputs/refresh`). Bản mix cũ giữ nguyên tới khi có bản mới `ready`, nhưng thành `SM-MIX-STALE` sau refresh.
- shot-review, animation-production, motion-spec hay kịch bản có bản chốt mới hơn bản mà edit-manifest ghim → `SM-CHAIN`, nút "Mở bước {n}" (bước 18 và các bước giữa phải chốt lại trước).
- Track, thông số mix đổi sau lần mix → `mix_hash` khác → `SM-MIX-STALE`.
- Sửa giấy phép trong kho **không** làm mix cũ (giấy phép không nằm trong âm thanh); `SM-LICENSE` đọc kho mỗi lần kiểm.

## Kho audio có giấy phép

### Bảng `licensed_audio_assets` (visual-db)

Kho dùng chung mọi dự án (giấy phép thuộc Creator/kênh, không thuộc một video). Một dòng một file; file không bao giờ bị thay (tải file khác = dòng mới).

| Cột | Kiểu | Ý nghĩa |
|---|---|---|
| `asset_id` | `TEXT` khoá chính | `AUDLIB-nnnn`, đếm tăng, không cấp lại |
| `kind` | `TEXT` | `music` hoặc `sfx` |
| `title` | `TEXT` | tên hiển thị (mặc định tên file gốc) |
| `file_path` | `TEXT` | tính từ `/shared/`: `audio-library/{asset_id}/source.{ext}` |
| `original_name` | `TEXT` | tên file Creator tải lên |
| `format` | `TEXT` | `wav`, `mp3`, `flac` |
| `codec` | `TEXT` | ffprobe `codec_name` (`pcm_s16le`, `pcm_s24le`, `pcm_f32le`, `mp3`, `flac`) |
| `size_bytes` | `BIGINT` | |
| `sha256` | `TEXT` | băm nội dung, dùng trong `mix_hash` |
| `duration_seconds` | `DOUBLE PRECISION` | đo bằng ffprobe lúc tải lên |
| `sample_rate`, `channels` | `INTEGER` | đo bằng ffprobe |
| `license_ref` | `TEXT` | mã giấy phép Creator nhập (ví dụ `LIC-001`, số hoá đơn, mã giấy phép của nhà cung cấp); `''` = chưa có |
| `license_source` | `TEXT` | nguồn (Artlist, YouTube Audio Library, Creator tự thu…); `''` = chưa có |
| `license_url` | `TEXT` | **mở rộng**, tuỳ chọn: link trang giấy phép |
| `expires_on` | `DATE NULL` | `NULL` = không hạn |
| `conditions` | `TEXT` | điều kiện sử dụng, chữ tự do |
| `requires_attribution` | `BOOLEAN` | có phải ghi công |
| `attribution_text` | `TEXT` | câu ghi công (CR-146 đưa vào credits) |
| `state` | `TEXT` | `uploading` (đã có dòng, file chưa vào chỗ), `ready` |
| `revision` | `INTEGER` | khoá lạc quan khi sửa giấy phép |
| `created_at`, `updated_at` | `TIMESTAMPTZ` | |
| `deleted_at` | `TIMESTAMPTZ NULL` | xoá mềm: dòng giữ lại để truy về, file bị xoá |

Tình trạng hiển thị (`status`, tính mỗi lần đọc, không lưu): `uploading`; `missing_license` (`license_ref` hoặc `license_source` rỗng); `expired` (`expires_on` < hôm nay theo giờ `Asia/Ho_Chi_Minh`); `usable`. Chỉ `usable` chọn được làm track mới.

### File `/shared/audio-library/`

- `/shared/audio-library/{asset_id}/source.{ext}`; chủ ghi **api-gateway** (như `thumbnail/`, `music/`, file upload gốc của `channel-assets/`); video-assembly chỉ đọc lúc mix.
- Không thuộc dự án nào: xoá dự án **không** xoá kho. Xoá một file trong kho chỉ qua `DELETE /v1/audio-library/{asset_id}`.
- `docs/contracts/shared-artifacts.md` và `tests/contracts/test_shared_artifacts_contract.py` phải thêm dòng này khi code (task code của api-gateway; contract này không sửa file đó).

### Route kho (công khai, api-gateway)

| Method | Đường dẫn | Thân | Thành công | Lỗi |
|---|---|---|---|---|
| GET | `/v1/audio-library` | `?kind=music\|sfx`, `?usable=true` | `200 {assets:[…]}`: mọi cột trên (trừ `deleted_at`) cộng `status`, `file_url`, `used_by: [{project_id, version, status}]` | |
| POST | `/v1/audio-library` | multipart: `file` (bắt buộc), `kind`, `title`, `license_ref`, `license_source`, `license_url`, `expires_on` (`YYYY-MM-DD` hoặc rỗng), `conditions`, `requires_attribution`, `attribution_text` | `201` dòng mới | `400` thiếu file, thiếu `license_ref` hoặc `license_source`, `kind` lạ, ngày sai; `413` file quá lớn; `415` định dạng không nhận; `422` ffprobe không đọc được / không có luồng audio / thời lượng ngoài giới hạn; `502` visual-service không trả lời (file tạm bị xoá) |
| PUT | `/v1/audio-library/{asset_id}` | JSON: `title`, mọi trường giấy phép (thay toàn bộ), `revision` | `200` dòng | `400` (kể cả thiếu `title`, `license_ref`, `license_source`); `404`; `409 asset_changed` (`revision` khác) |
| DELETE | `/v1/audio-library/{asset_id}` | `?confirm=true` khi bản nháp đang dùng | `200 {removed_from_drafts:[{project_id, version, track_ids}]}` | `404`; `409 audio_in_use_locked` (kèm `used_by` các bản chốt); `409 audio_in_use_draft` (chưa `confirm`, kèm danh sách) |
| GET | `/v1/audio-library/{asset_id}/file` | — | file, có Range | `404` |

Upload (api-gateway, theo mẫu `musicUploadHandler`/`channelAssetUploadHandler`):

1. multer bộ nhớ đệm đĩa tạm (không phải `/shared`), giới hạn `AUDIO_LIBRARY_MAX_BYTES` (đề xuất 200 MB: wav 48 kHz stereo 24 bit dài 10 phút ≈ 173 MB; chưa đo bộ nhớ của gateway, nên dùng `multer.diskStorage` thay `memoryStorage`).
2. Đuôi và MIME: `.wav` (`audio/wav`, `audio/x-wav`, `audio/wave`), `.mp3` (`audio/mpeg`), `.flac` (`audio/flac`, `audio/x-flac`). Khác → `415` "Chỉ nhận wav, mp3, flac.".
3. ffprobe file tạm: phải có luồng audio, `codec_name` thuộc danh sách trên, `0,1 s ≤ duration ≤ AUDIO_LIBRARY_MAX_SECONDS` (đề xuất 1800 s). Sai → `422`, file tạm bị xoá, **không ghi gì vào `/shared`**.
4. Gọi visual-service `POST /internal/v1/audio-library` (siêu dữ liệu + số đo + `sha256`) → `{asset_id, file_path}`, dòng `state = uploading`.
5. Chép file tạm vào `/shared/audio-library/{asset_id}/.source.{ext}.tmp`, đổi tên thành `source.{ext}`; gọi `POST /internal/v1/audio-library/{asset_id}/stored` → `state = ready`. Container và codec ffprobe đọc được phải khớp đuôi file (`422`).
6. Lỗi ở bước 5: gateway xoá file tạm, gọi `DELETE /internal/v1/audio-library/{asset_id}?abort=true` (xoá dòng `uploading`) và trả `500`. Dòng `uploading` quá 1 giờ (gateway chết giữa chừng) hiện trong kho với nút xoá.

**api-gateway hiện không có ffprobe** (đã kiểm trong container đang chạy: `ffprobe: not found`; `Dockerfile` là `node:20-alpine` không cài `ffmpeg`). Task code của api-gateway phải thêm gói `ffmpeg` vào image. Xem design §4.

Xoá (`DELETE`): gateway gọi visual-service `DELETE /internal/v1/audio-library/{asset_id}` (`?confirm=true` chuyển tiếp). visual-service: có bản chốt `sound_mix_versions` nào dùng → `409 audio_in_use_locked`; có bản nháp dùng mà không `confirm` → `409 audio_in_use_draft`; nếu `confirm`, bỏ các track đó khỏi mọi bản nháp (tăng `revision`, `approval` về `null`), đánh `deleted_at`, trả `file_path`. Gateway xoá thư mục `/shared/audio-library/{asset_id}/`; xoá file lỗi → ghi log lỗi và trả `200` kèm `file_left: true` (dòng đã xoá mềm, file mồ côi được báo, không im lặng).

"Đang dùng" = `doc->'audio_tracks'` của dòng `sound_mix_versions` có phần tử `source.asset_id` bằng id đó (chỉ mục GIN trên `doc`).

### Route kho (nội bộ, visual-service; chỉ api-gateway gọi)

- `POST /internal/v1/audio-library` → `201 {asset_id, file_path}`; `400` trường sai.
- `POST /internal/v1/audio-library/{asset_id}/stored` → `200` dòng (gateway trả lại cho `201` của upload); `404`; `409` không ở `uploading`.
- `DELETE /internal/v1/audio-library/{asset_id}` (`?confirm=true`, `?abort=true` chỉ cho dòng `uploading`) → `200 {file_path, removed_from_drafts}`; `404`; `409` như trên.
- `PUT`, `GET` của kho đi qua gateway như route proxy thường (`/v1/audio-library…` → visual-service), trừ `POST` (gateway tự xử lý multipart) và `GET …/file` (gateway đọc thẳng `/shared`).

## Tài liệu `sound-mix.json` (schema `"1.0"`)

Mẫu Creator (mục 20 "Sound design & mixing"): input "bản dựng hình, voice-over, nhạc nền, hiệu ứng âm thanh"; công việc "làm sạch lời dẫn, cân bằng nhạc và voice-over, đồng bộ hiệu ứng, kiểm tra clipping và âm lượng"; output `final-mix.wav`, `video-with-final-audio.mp4`; hoàn thành khi "lời dẫn rõ, âm thanh đồng bộ và đáp ứng yêu cầu phát hành". Mẫu không có JSON: hai output thành hai trường `final_mix_path`, `video_with_final_audio_path` trỏ file thật, tên file giữ đúng mẫu; input thành `picture_lock_path` và `audio_tracks[]`. Trường ghi **mở rộng** là thêm ngoài mẫu.

Đầu tài liệu:

| Trường | Kiểu | Ý nghĩa |
|---|---|---|
| `schema_version` | chuỗi | luôn `"1.0"` |
| `project_id` | chuỗi | |
| `document_id` | chuỗi | `sound-mix-v{version}` |
| `status` | chuỗi | `in_progress` ở bản nháp, `locked` ở bản chốt |
| `final_mix_path` | chuỗi | output mẫu `final-mix.wav`: `sound/v{n}/m{m}/final-mix.wav` (tính từ `/shared/{project_id}/`); `""` khi chưa mix |
| `video_with_final_audio_path` | chuỗi | output mẫu `video-with-final-audio.mp4`: `sound/v{n}/m{m}/video-with-final-audio.mp4`; `""` khi chưa mix |
| `picture_lock_path` | chuỗi | input mẫu "bản dựng hình": chép từ edit-manifest ghim (`edit/v{k}/b{b}/picture-lock-v{k}.mp4`) |
| `audio_tracks` | mảng | input mẫu "voice-over, nhạc nền, hiệu ứng âm thanh"; xem dưới |
| `mix_settings` | object | **mở rộng**; xem dưới |
| `measurements` | object hoặc `null` | **mở rộng**; số đo của bản mix mà `final_mix_path` trỏ tới (video-assembly đo) |
| `mix` | object hoặc `null` | **mở rộng**; `{mix_no, mixed_at, mix_hash, mix_project_path, stems:{voiceover, bed}, note}` |
| `approval` | object hoặc `null` | **mở rộng** ("hoàn thành khi lời dẫn rõ…" do tai Creator xác nhận): `{approved_by:"creator", approved_at, mix_no, note}` |
| `version` | số | **mở rộng** |
| `locked_at` | RFC 3339 hoặc `null` | **mở rộng** |
| `source_versions` | object | **mở rộng**; như `input_refs` |

Mỗi phần tử `audio_tracks[]`:

| Trường | Kiểu | Ai ghi | Ý nghĩa |
|---|---|---|---|
| `track_id` | chuỗi | máy | `AUD-VO-001`, `AUD-MUS-nnn`, `AUD-SFX-nnn`; đếm theo loại trong tài liệu, không cấp lại trong một phiên bản |
| `type` | chuỗi | máy | `voiceover`, `music`, `sfx` |
| `source` | object | máy | `voiceover`: `{kind:"edit_manifest", edit_manifest_version, file_path}` (`file_path` = `narration.voiceover_path`); `music`/`sfx`: `{kind:"audio_library", asset_id, file_path, sha256}` (`file_path` tính từ `/shared/`) |
| `start_seconds` | số | Creator / máy | thời điểm track bắt đầu trên timeline của picture lock; `voiceover` luôn `0` |
| `source_in_seconds` | số | Creator | điểm bắt đầu lấy trong file; `voiceover` luôn `0` |
| `duration_seconds` | số | Creator / máy | độ dài dùng; `voiceover` = `timeline.total_seconds` |
| `gain_db` | số | Creator | `−60 ≤ gain ≤ +12`; mặc định: `voiceover` 0, `music` −18, `sfx` −12 (đề xuất) |
| `fade_in_seconds`, `fade_out_seconds` | số | Creator | **mở rộng**; ≥ 0, tổng ≤ `duration_seconds`; mặc định `music` 1,0 / 2,0, khác 0 |
| `loop` | bool | Creator | **mở rộng**; chỉ `music`: lặp file khi `duration_seconds` dài hơn phần còn lại của file |
| `ducking` | bool | Creator | chỉ `music` (mockup); bật thì hạ `mix_settings.ducking_db` trong cửa sổ lời đọc |
| `anchor` | object hoặc `null` | Creator | **mở rộng**, `sfx`/`music`: `{shot_id, offset_seconds}`; khi có, `start_seconds = record_in_seconds(shot) + offset_seconds` do máy tính, nên track đi theo shot khi timeline đổi ("đồng bộ hiệu ứng") |
| `license_ref` | chuỗi | máy | chép từ kho; `""` ở `voiceover` (giọng TTS nội bộ) |
| `license` | object hoặc `null` | máy | **mở rộng**; ảnh chụp giấy phép **lúc chốt**: `{license_source, license_url, expires_on, conditions, requires_attribution, attribution_text, title}`; bản nháp để `null` (đọc kho trực tiếp) |

`mix_settings`:

| Trường | Mặc định | Giới hạn | Ý nghĩa |
|---|---|---|---|
| `sample_rate` | 48000 | 48000, 44100 | của `final-mix.wav`; mp4 luôn 48000 (aac) |
| `channels` | 2 | 1, 2 | |
| `loudness_target_lufs` | −14 | −24 … −9 | đích loudness tích hợp của master (như `LOUDNORM_FILTER` hiện có) |
| `true_peak_max_dbtp` | −1,0 | −3 … −0,1 | trần true peak của master |
| `ducking_db` | −8 | −24 … 0 | mức hạ nhạc trong lúc đọc |
| `ducking_attack_seconds`, `ducking_release_seconds` | 0,2 / 0,4 | 0 … 2 | **mở rộng**; độ dốc hạ/nâng nhạc |
| `voice_highpass_hz` | 80 | 0 (tắt) … 200 | **mở rộng**; "làm sạch lời dẫn": lọc thông cao cho voice-over (TTS không có tạp âm nền nên v1 không khử ồn) |

Ví dụ (dữ liệu minh hoạ):

```json
{"schema_version":"1.0","project_id":"black-hole-001","document_id":"sound-mix-v1","status":"locked","version":1,
 "locked_at":"2026-12-06T14:10:00Z",
 "source_versions":{"edit_manifest":1,"shot_review":1,"animation_production":1,"motion_spec":2,"script":4},
 "picture_lock_path":"edit/v1/b3/picture-lock-v1.mp4",
 "final_mix_path":"sound/v1/m2/final-mix.wav","video_with_final_audio_path":"sound/v1/m2/video-with-final-audio.mp4",
 "audio_tracks":[
  {"track_id":"AUD-VO-001","type":"voiceover","source":{"kind":"edit_manifest","edit_manifest_version":1,"file_path":"edit/v1/b3/voiceover-v1.wav"},
   "start_seconds":0,"source_in_seconds":0,"duration_seconds":12.0,"gain_db":0,"fade_in_seconds":0,"fade_out_seconds":0,"loop":false,"ducking":false,"anchor":null,"license_ref":"","license":null},
  {"track_id":"AUD-MUS-001","type":"music","source":{"kind":"audio_library","asset_id":"AUDLIB-0001","file_path":"audio-library/AUDLIB-0001/source.wav","sha256":"5e1c…"},
   "start_seconds":0,"source_in_seconds":0,"duration_seconds":12.0,"gain_db":-18,"fade_in_seconds":1.0,"fade_out_seconds":2.0,"loop":false,"ducking":true,"anchor":null,
   "license_ref":"LIC-001","license":{"title":"music-theme","license_source":"Artlist","license_url":"","expires_on":null,"conditions":"ghi công trong mô tả","requires_attribution":true,"attribution_text":"Music: Theme — Artlist"}},
  {"track_id":"AUD-SFX-001","type":"sfx","source":{"kind":"audio_library","asset_id":"AUDLIB-0003","file_path":"audio-library/AUDLIB-0003/source.wav","sha256":"a90b…"},
   "start_seconds":5.0,"source_in_seconds":0,"duration_seconds":1.2,"gain_db":-12,"fade_in_seconds":0,"fade_out_seconds":0,"loop":false,"ducking":false,
   "anchor":{"shot_id":"SH-002","offset_seconds":0},"license_ref":"LIC-004","license":{"title":"sfx-rumble","license_source":"Creator tự thu","license_url":"","expires_on":null,"conditions":"","requires_attribution":false,"attribution_text":""}}],
 "mix_settings":{"sample_rate":48000,"channels":2,"loudness_target_lufs":-14,"true_peak_max_dbtp":-1.0,"ducking_db":-8,"ducking_attack_seconds":0.2,"ducking_release_seconds":0.4,"voice_highpass_hz":80},
 "measurements":{"final_mix_duration_seconds":12.0,"video_duration_seconds":12.0,"video_audio_duration_seconds":12.0,"picture_lock_duration_seconds":12.0,
   "integrated_lufs":-14.1,"true_peak_dbtp":-1.4,"loudness_range_lu":6.2,"av_offset_seconds":0.0,"sample_rate":48000,"channels":2,
   "clarity":[{"line_id":"b1.1","start_seconds":0.5,"end_seconds":3.7,"voice_lufs":-16.0,"bed_lufs":-31.5,"diff_lu":15.5}]},
 "mix":{"mix_no":2,"mixed_at":"2026-12-06T13:58:00Z","mix_hash":"77aa…","mix_project_path":"sound/v1/m2/mix-project/",
   "stems":{"voiceover":"sound/v1/m2/stems/voiceover.wav","bed":"sound/v1/m2/stems/bed.wav"},"note":""},
 "approval":{"approved_by":"creator","approved_at":"2026-12-06T14:05:00Z","mix_no":2,"note":""}}
```

### Cách mix (tất định)

1. Voice-over: file stem của bước 18, lọc thông cao `voice_highpass_hz`, nhân `gain_db`.
2. Mỗi track nhạc/hiệu ứng: cắt `[source_in; source_in + duration)` (lặp file nếu `loop`), chuyển về `sample_rate`/`channels`, fade in/out, nhân `gain_db`, đặt ở `start_seconds`; phần vượt `timeline.total_seconds` bị cắt.
3. Ducking: track `music` có `ducking = true` nhân thêm đường bao hạ `ducking_db` trong mọi cửa sổ `[start_seconds; start_seconds + duration_seconds]` của `narration.lines[]` (edit-manifest ghim), dốc `attack` trước khi câu bắt đầu và `release` sau khi câu hết; hai cửa sổ cách nhau ít hơn `attack + release` thì gộp. Đường bao tính từ mốc câu đã biết, **không** dùng `sidechaincompress` (phụ thuộc tín hiệu), nên dựng lại ra cùng kết quả và mức hạ đúng số Creator đặt.
4. `stems/voiceover.wav` = bước 1; `stems/bed.wav` = tổng bước 2–3; master trước chuẩn hoá = voiceover + bed (cộng thẳng, `amix normalize=0`).
5. Chuẩn hoá loudness hai lượt (`loudnorm` đo rồi áp `linear=true`) tới `loudness_target_lufs`, `TP = true_peak_max_dbtp`; ghi `final-mix.wav` (PCM 24 bit, đúng `timeline.total_seconds`).
6. `video-with-final-audio.mp4` = luồng hình của picture lock chép nguyên (`-c:v copy`) + `final-mix.wav` mã hoá aac 48 kHz 256 kb/s, `+faststart`; không giữ tiếng dẫn của picture lock.

## Máy kiểm

Chạy mỗi lần đọc toàn màn và mỗi lần ghi. Mục `{code, level, track_id, line_id, at_seconds, text}`; `level` ∈ `error`, `pending` (việc còn dở, chặn chốt), `warning`. Lỗi và `pending` chặn chốt; cảnh báo không chặn. Số viết kiểu Việt (dấu phẩy). Cột "Chặn mix" là các mã làm `POST /mix` trả `409 checks_failed`. Mã đo (`SM-CLIP`, `SM-LOUDNESS`, `SM-CLARITY`, `SM-VOICE-SILENT`, `SM-DURATION`, `SM-SYNC` phần b) đọc `measurements` của bản mix `ready` mới nhất; thiếu số đo không bao giờ coi là đạt (`SM-MEASURE-MISSING`).

| Mã | Mức | Chặn mix | Luật | Thông điệp |
|---|---|---|---|---|
| `SM-INPUT-STALE` | lỗi | có | `edit_manifest` ghim = bản chốt mới nhất | "edit-manifest.json đã chốt v{m}, bước này đang dùng v{n}. Bấm “Dùng v{m}”." |
| `SM-CHAIN` | lỗi | có | shot-review, animation-production, motion-spec, kịch bản mà edit-manifest ghim đều là bản chốt mới nhất | "{file} đã chốt v{m}, edit-manifest v{n} dựng theo v{k}. Mở bước 18 và chốt lại picture lock." |
| `SM-VOICE-MISSING` | lỗi | có | edit-manifest ghim có `narration.voiceover_path` khác rỗng; bản nháp có đúng một track `voiceover` trỏ tới nó | "edit-manifest v{n} không có stem lời dẫn; mở bước 18, dựng lại picture lock rồi chốt." / "Thiếu track lời dẫn AUD-VO-001. Bấm “Dùng v{n}” để tạo lại." |
| `SM-TRACK` | lỗi | có | giá trị track hợp lệ (xem dưới) | "{track} · bắt đầu {t} s nằm ngoài picture lock (0–{T} s)." / "{track} · đoạn lấy {a}–{b} s vượt độ dài file {d} s." / "{track} · gain {g} dB ngoài khoảng −60 … +12 dB." / "{track} · fade vào + fade ra ({f} s) dài hơn track ({d} s)." / "{track} · loại {type} không khớp file kho ({kind})." / "{track} · ducking chỉ dùng cho nhạc." |
| `SM-LICENSE` | lỗi | có | mọi track `music`/`sfx`: file kho tồn tại, `state = ready`, không xoá; `license_ref` và `license_source` khác rỗng; `expires_on` rỗng hoặc ≥ hôm nay | "{track} · {file} chưa có mã giấy phép (license_ref). Sửa giấy phép trong kho hoặc xoá track." / "{track} · {file} thiếu nguồn giấy phép." / "{track} · giấy phép {license_ref} đã hết hạn {dd/mm/yyyy}." / "{track} · file {asset_id} không còn trong kho." |
| `SM-SYNC` | lỗi | có (a) | (a) track có `anchor` trỏ shot có trong timeline ghim; (b) sau mix: `|av_offset_seconds|` ≤ `SOUND_MIX_AV_OFFSET_TOLERANCE_SECONDS` (đề xuất 0,02 s, chưa đo) | "{track} · neo vào {shot} nhưng {shot} không còn trong picture lock v{n}. Chọn shot khác hoặc bỏ neo." / "Âm thanh lệch hình {x} ms trong video-with-final-audio.mp4 (ngưỡng {y} ms). Mix lại." |
| `SM-NO-MIX` | chưa xong | — | bản nháp có bản mix `ready` | "Chưa mix. Bấm “Mix”." |
| `SM-MIX-FAILED` | lỗi | — | bản mix mới nhất của bản nháp không `failed` | "Bản mix m{m} lỗi: {lỗi}." |
| `SM-MIX-STALE` | lỗi | — | bản mix `ready` mới nhất có `mix_hash` = hiện tại | "Bản mix m{m} dựng từ dữ liệu cũ ({phần} đã đổi). Mix lại." (`{phần}` ∈ "picture lock", "lời dẫn", "track", "thông số mix") |
| `SM-MEASURE-MISSING` | lỗi | — | bản mix `ready` có đủ số đo `final_mix_duration_seconds`, `video_duration_seconds`, `video_audio_duration_seconds`, `integrated_lufs`, `true_peak_dbtp`, `av_offset_seconds`, `clarity` | "Bản mix m{m} thiếu số đo {fields}; chưa kiểm được. Mix lại." |
| `SM-CLIP` | lỗi | — | `true_peak_dbtp ≤ true_peak_max_dbtp` | "True peak {p} dBTP vượt trần {max} dBTP; âm thanh có thể méo. Hạ gain track to nhất hoặc hạ loudness đích." |
| `SM-LOUDNESS` | lỗi | — | `|integrated_lufs − loudness_target_lufs| ≤ SOUND_MIX_LOUDNESS_TOLERANCE_LU` (đề xuất 1,5 LU = `QC_LOUDNESS_TOLERANCE_LU` hiện có, chưa đo trên mix hai lượt) | "Loudness {l} LUFS, đích {t} LUFS (± {tol} LU)." |
| `SM-CLARITY` | lỗi / cảnh báo | — | mỗi câu trong `measurements.clarity`: `diff_lu ≥ SOUND_MIX_CLARITY_ERROR_LU` (đề xuất 6 LU) là không lỗi, `≥ SOUND_MIX_CLARITY_WARN_LU` (đề xuất 10 LU) là không cảnh báo; cả hai chưa đo | lỗi: "{line} ({a}–{b} s): lời đọc chỉ cao hơn nhạc và hiệu ứng {d} LU (tối thiểu {e} LU); lời dẫn khó nghe. Hạ gain hoặc bật ducking." / cảnh báo: "{line} ({a}–{b} s): lời đọc cao hơn nền {d} LU (khuyến nghị {w} LU)." |
| `SM-VOICE-SILENT` | lỗi | — | mỗi câu trong `measurements.clarity` dài từ 0,4 s phải có `voice_lufs` (`null` = lời đọc dưới −70 LUFS, không nghe thấy); câu ngắn hơn 0,4 s không đo được, bỏ qua | "{line} ({a}–{b} s): không nghe thấy lời đọc trong bản mix. Kiểm gain track lời dẫn và stem lời dẫn của bước 18, rồi mix lại." |
| `SM-DURATION` | lỗi | — | `|final_mix_duration − picture_lock_duration|`, `|video_audio_duration − video_duration|`, `|video_duration − picture_lock_duration|` đều ≤ 1 / `fps` | "final-mix.wav dài {a} s, picture lock {p} s, lệch hơn một khung hình." / "Âm thanh trong video dài {a} s, hình {v} s." |
| `SM-NOT-REVIEWED` | chưa xong | — | `approval.mix_no` = bản mix `ready` hợp lệ hiện tại | "Chưa nghe duyệt bản mix m{m}. Nghe video rồi bấm “Duyệt”." |
| `SM-TRACK-TRIM` | cảnh báo | — | — (báo track có `start + duration` > `total_seconds`) | "{track} · kéo tới {e} s, picture lock hết ở {T} s; phần thừa bị cắt." |
| `SM-TIMING-REVIEW` | cảnh báo | — | — (sau refresh sang edit-manifest có timeline khác, báo mỗi track `music`/`sfx` không có `anchor` cho tới khi Creator lưu lại track) | "{track} · đặt ở {t} s theo picture lock v{k}; timeline đã đổi ở v{n}. Kiểm lại thời điểm hoặc neo vào shot." |
| `SM-LICENSE-SOON` | cảnh báo | — | — (`expires_on` trong `SOUND_MIX_LICENSE_WARN_DAYS` ngày tới, đề xuất 30) | "{track} · giấy phép {license_ref} hết hạn {dd/mm/yyyy}; video phát sau ngày này có thể vi phạm." |
| `SM-ATTRIBUTION` | cảnh báo | — | — (báo mỗi track có `requires_attribution`) | "{track} · {file} yêu cầu ghi công: “{attribution_text}”. Bước 21 đưa vào credits." |

Luật của `SM-TRACK`: `0 ≤ start_seconds < total_seconds`; `duration_seconds > 0`; `source_in_seconds ≥ 0`; `source_in + duration ≤ duration` của file kho (trừ `music` có `loop`); `−60 ≤ gain_db ≤ 12`; `fade_in, fade_out ≥ 0` và tổng ≤ `duration_seconds`; `type` khớp `kind` của file kho; `ducking` chỉ ở `music`; `voiceover`: đúng một, `start = 0`, `source_in = 0`, `duration = total_seconds`, không `anchor`; tối đa `SOUND_MIX_MAX_TRACKS` (đề xuất 32) track.

Điều kiện chốt (`blockers[]`): có bản nháp; qua cổng vào; không mục `error` hay `pending`; không bản mix đang chạy; khác bản chốt trước (so `final_mix_path`, `input_refs`, `audio_tracks`, `mix_settings`). Ngày hết hạn giấy phép được kiểm lại **lúc chốt**.

## Bảng (visual-db)

`sound_mix_versions` (ADR-0060): `project_id TEXT, version INTEGER` (khoá chính), `status TEXT` (`draft`/`locked`), `doc JSONB` (bản nháp: `{audio_tracks, mix_settings, approval, next_track_seq}`; bản chốt: tài liệu đầy đủ), `input_refs JSONB`, `revision INTEGER`, `note TEXT`, `created_at, updated_at, locked_at TIMESTAMPTZ`, `locked_by TEXT`. Chỉ mục duy nhất một phần `(project_id) WHERE status = 'draft'`; chỉ mục GIN `jsonb_path_ops` trên `doc` (tìm track dùng một file kho). Dòng `locked` không sửa. Không có bảng con: kết quả mix về cho cả bản, không theo từng track (ADR-0063).

`sound_mixes` (nhật ký mix): `project_id TEXT, mix_no INTEGER` (khoá chính, đếm theo dự án), `version INTEGER`, `status TEXT` (`pending`, `running`, `ready`, `failed`, `cancelled`), `plan JSONB` (lệnh đã gửi), `mix_hash TEXT`, `final_mix_path, video_path, mix_project_path, voice_stem_path, bed_stem_path TEXT`, `measurements JSONB`, `note TEXT`, `error TEXT`, `requested_at, finished_at TIMESTAMPTZ`.

`mix_hash` = băm của (`picture_lock_path`, `narration_hash` của edit-manifest ghim, mỗi track theo thứ tự `track_id`: `type`, `source.file_path`, `source.sha256`, `start_seconds`, `source_in_seconds`, `duration_seconds`, `gain_db`, `fade_in_seconds`, `fade_out_seconds`, `loop`, `ducking`; `mix_settings`). Không có trường giấy phép.

`licensed_audio_assets`: như §Kho audio. Bảng đếm `audio_library_seq` (một dòng) cấp `AUDLIB-nnnn`.

Xoá dự án xoá mọi dòng của `sound_mix_versions`, `sound_mixes`; **không** đụng `licensed_audio_assets`.

## Route công khai (`/v1/projects/{id}/sound-mix`)

Mọi route ghi trả toàn màn như `GET /`. Route ghi bản nháp nhận `revision` của bản nháp; khác → `409 draft_changed`.

| Method | Đường dẫn | Thân | Thành công | Lỗi |
|---|---|---|---|---|
| GET | `/` | — | `200` toàn màn | |
| POST | `/inputs/refresh` | `{}` | `200`; chưa có bản nào thì tạo bản nháp v1 với track `AUD-VO-001` và `mix_settings` mặc định; ghim edit-manifest chốt mới nhất và chuỗi của nó; thay `source` và `duration_seconds` của track lời dẫn; tính lại `start_seconds` của track có `anchor`; đánh dấu `SM-TIMING-REVIEW` cho track không neo khi timeline đổi; `approval` về `null` | `409 inputs_missing`, `sound_locked`, `mix_running` |
| POST | `/tracks` | `{asset_id, start_seconds?, anchor?, source_in_seconds?, duration_seconds?, gain_db?, fade_in_seconds?, fade_out_seconds?, loop?, ducking?, revision}` | `201`; `type` = `kind` của file kho; thiếu `duration_seconds` thì lấy hết file (cắt ở cuối picture lock) | `400`; `404` file kho; `409 asset_not_usable` (file không `usable`), `sound_locked`, `sound_no_draft`, `mix_running`, `draft_changed` |
| PUT | `/tracks/{track_id}` | các trường track Creator ghi được, `revision` | `200` | `400`; `404`; `409` như trên; đổi `source` track lời dẫn → `400` |
| DELETE | `/tracks/{track_id}` | `{revision}` | `200` | `400` track lời dẫn; `404`; `409` như trên |
| PUT | `/settings` | `mix_settings` (một phần), `revision` | `200` | `400` ngoài giới hạn; `409` như trên |
| POST | `/mix` | `{note}` | `200`; thêm dòng `sound_mixes` `pending`, gửi orchestrator | `409 checks_failed` (kèm `checks[]` các mã chặn mix), `mix_running`, `sound_locked`, `sound_no_draft`; `502` orchestrator (bản mix ghi `failed`) |
| POST | `/mixes/{m}/cancel` | — | `200`; bản mix `pending`/`running` → `cancelled`; kết quả về sau bị bỏ (v1 không dừng ffmpeg) | `404`; `409 mix_finished` |
| PUT | `/approval` | `{mix_no, note}` hoặc `{mix_no: null}` | `200` | `400`; `404`; `409 mix_not_current`, `sound_locked`, `sound_no_draft`, `draft_changed` |
| POST | `/lock` | `{note}` | `200`; dựng tài liệu đầy đủ từ bản nháp, bản mix hiện tại, `approval`; chụp giấy phép vào `audio_tracks[].license` | `409 checks_failed` (kèm `blockers[]`), `nothing_changed`, `sound_no_draft` |
| POST | `/unlock` | — | `200`; bản nháp `version + 1`, chép `audio_tracks` (bỏ `license`), `mix_settings`; `approval` về `null`; phải mix lại | `409 sound_draft_exists`, `sound_not_locked` |
| GET | `/versions/{n}` | — | `200 {version, status, note, locked_at, input_refs, document}` | `400`; `404` |

Toàn màn (`GET /`): `inputs[]` (`{input, file, step, version, latest_version, state}`; `input` ∈ `edit_manifest`, `shot_review`, `animation_production`, `motion_spec`, `script`; `state` ∈ `locked`, `missing`, `stale`), `can_run`, `run_blocker`, `status` (`empty`, `draft`, `locked`), `version`, `revision`, `picture_lock` (`{path, url, duration_seconds, fps}`), `narration_lines[]` (cửa sổ lời đọc để vẽ), `tracks[]` (phần tử `audio_tracks` cộng `file_url`, `asset_status`, `end_seconds`), `mix_settings`, `mix` (`{mix_no, status, error, note, requested_at, finished_at, final_mix_url, video_url, measurements}` của bản mix mới nhất của bản nháp, hoặc `null`; quá `SOUND_MIX_TIMEOUT` (đề xuất 20 phút) chưa có kết quả thì hiện `failed`), `document`, `checks[]`, `error_count`, `pending_count`, `warning_count`, `blockers[]`, `can_mix`, `can_lock`, `can_continue` (có bản chốt), `locked_version`, `locked_at`, `versions[]` (`{version, note, locked_at, video_with_final_audio_path}`).

### Xuất và phát file

- `GET /v1/projects/{id}/documents/sound-mix.json`: bản chốt mới nhất (`attachment`); `?version={n}`; `?draft=true` bản nháp dựng như lúc chốt. `404` khi không có.
- `GET /v1/projects/{id}/sound/v{n}/m{m}/{file}` (api-gateway, đọc thẳng `/shared/{id}/sound/`): chỉ `final-mix.wav`, `video-with-final-audio.mp4`, `stems/voiceover.wav`, `stems/bed.wav`, `mix-project/mix.json`; có Range; tên khác `400`, không có `404`.
- Picture lock và stem lời dẫn phát qua route của bước 18 (`/v1/projects/{id}/edit/v{n}/b{b}/{file}`); file kho qua `/v1/audio-library/{asset_id}/file`.

## Route nội bộ

### visual-service

- `GET /internal/v1/visual/{project_id}/sound-mix`: tài liệu chốt mới nhất; `?version={n}`. `404` khi chưa chốt. Bước 20 dùng `video_with_final_audio_path`, `final_mix_path`, `measurements`; bước 21 dùng thêm `audio_tracks[].license` (credits), `mix.mix_project_path`, `mix.stems` (gói lưu trữ "audio/"). Bước sau so `source_versions.sound_mix` của mình với bản chốt mới nhất; không có event.
- `POST /internal/v1/visual/{project_id}/sound/mixes/{m}/result` (orchestrator gọi): `{status:"ready"|"failed", final_mix_path, video_path, project_path, voice_stem_path, bed_stem_path, measurements, error}` → `204`. Đường dẫn tuyệt đối dưới `/shared/{project_id}/sound/`; lưu phần tương đối. Mix không có → `404`; đã có kết quả hay đã `cancelled` → `409 mix_finished` (orchestrator không thử lại). `ready` thiếu đường dẫn → `400`; thiếu số đo thì **vẫn nhận** và máy kiểm báo `SM-MEASURE-MISSING` (không đoán số).

### orchestrator: `POST /internal/v1/projects/{project_id}/sound-mix`

visual-service gọi `{mix_no, plan}` → `202`. Như animatic và picture lock: gửi lệnh ngoài saga, chờ sự kiện rồi gọi route `result`; lệnh dead-letter hoặc sự kiện không ghi được sau số lần thử → gọi `result` với `failed`. Thiếu `mix_no`/`plan` → `400`.

Lệnh `mix_audio` (exchange `commands.direct`, routing key `video_assembly`, queue có sẵn `video_assembly.commands`), envelope như `assemble_animatic` (`event_type` ở cấp trên cùng); `payload`:

```json
{"event_type":"mix_audio","mix_no":2,
 "output":{"dir":"/shared/{id}/sound/v1/m2","mix_name":"final-mix.wav","video_name":"video-with-final-audio.mp4",
   "sample_rate":48000,"channels":2,"loudness_target_lufs":-14,"true_peak_max_dbtp":-1.0},
 "picture_lock":{"video_path":"/shared/{id}/edit/v1/b3/picture-lock-v1.mp4","duration_seconds":12.0,"fps":60},
 "voiceover":{"path":"/shared/{id}/edit/v1/b3/voiceover-v1.wav","gain_db":0,"highpass_hz":80},
 "tracks":[{"track_id":"AUD-MUS-001","type":"music","path":"/shared/audio-library/AUDLIB-0001/source.wav",
   "start_seconds":0,"source_in_seconds":0,"duration_seconds":12.0,"gain_db":-18,"fade_in_seconds":1.0,"fade_out_seconds":2.0,"loop":false,"ducking":true}],
 "ducking":{"db":-8,"attack_seconds":0.2,"release_seconds":0.4},
 "narration_windows":[{"line_id":"b1.1","start_seconds":0.5,"end_seconds":3.7}]}
```

video-assembly kiểm, rồi mới mix (kế hoạch sai → `audio_mix_failed` kèm lý do, không tự sửa):

- `output.dir` nằm dưới `/shared/{project_id}/sound/` và **chưa tồn tại**; `picture_lock.video_path`, `voiceover.path` nằm trong `/shared/{project_id}/`; `tracks[].path` nằm trong `/shared/audio-library/`; mọi file tồn tại;
- picture lock có luồng hình; stem lời dẫn dài `duration_seconds` ± 1/`fps`;
- giá trị track theo luật `SM-TRACK`; cửa sổ lời đọc trong `[0; duration_seconds]`.

Mix theo §Cách mix. Đo (ffmpeg/ffprobe, cùng cách `adapters/qc/ffmpeg_probe.py`): thời lượng `final-mix.wav`, thời lượng luồng hình và luồng tiếng của mp4, `av_offset_seconds` = `start_time` luồng tiếng − `start_time` luồng hình; `integrated_lufs`, `true_peak_dbtp`, `loudness_range_lu` của `final-mix.wav` (`ebur128=peak=true`); `clarity[]`: với mỗi cửa sổ lời đọc, loudness của `stems/voiceover.wav` và `stems/bed.wav` trong cửa sổ (trung bình năng lượng của loudness momentary 400 ms, sau `gain`, trước chuẩn hoá; nền dưới −70 LUFS ghi `bed_lufs: null`, `diff_lu: null` = nền im; câu ngắn hơn 0,4 s ghi `voice_lufs`, `bed_lufs`, `diff_lu` đều `null`, `note: "câu quá ngắn"`; lời đọc dưới −70 LUFS ghi `voice_lufs: null`, `diff_lu: null`, `note: "không nghe thấy lời đọc"`; `SM-CLARITY` bỏ qua phần tử có `diff_lu: null`, còn lời không nghe thấy do `SM-VOICE-SILENT` bắt). Phép đo hỏng → trường đó vắng, không ghi số giả. Ghi `mix-project/mix.json` (đúng `payload`). Mọi file ghi vào thư mục tạm cạnh `output.dir` rồi đổi tên cả thư mục vào chỗ; lỗi thì xoá thư mục tạm.

Trong lúc mix, video-assembly gửi tiến độ lên `progress.fanout` (không bền, không qua outbox; api-gateway chuyển thành SSE `/v1/progress/{project_id}`): `{project_id, step:"sound_mix", status:"in_progress", mix_no, phase, render_percent}`. `phase` là lượt đang chạy, mỗi lượt một khoảng phần trăm: `stems` (dựng stem lời đọc và nền, 0–29 %), `loudness` (loudnorm đo, 30–44 %), `master` (loudnorm áp, ghi `final-mix.wav`, 45–64 %), `video` (gắn master vào picture lock, 65–79 %), `measure` (đo kết quả, 80 %). Bốn lượt ffmpeg đi trong khoảng của mình theo vị trí `-progress` trên `picture_lock.duration_seconds`. `render_percent` là phần trăm của cả bản mix, mỗi phần trăm gửi một lần, không bao giờ 100: kết thúc là sự kiện kết quả bên dưới. Màn bước 19 chỉ nhận tin có `mix_no` của bản đang mix.

Sự kiện (outbox của video-assembly, `orchestrator.events`): `{event_type:"audio_mixed", mix_no, final_mix_path, video_path, project_path, voice_stem_path, bed_stem_path, measurements}` hoặc `{event_type:"audio_mix_failed", mix_no, error_message}`. Thiếu `mix_no` → bỏ lệnh. Lệnh `mix_audio` không thuộc saga: nếu bị bỏ do lệnh huỷ bước saga của dự án (`REGISTRY.is_cancelled` trong dispatcher, `CancelAwareOutbox`) thì phải phát `audio_mix_failed`, không im lặng.

`infra/rabbitmq/definitions.json`: không đổi (binding `commands.direct` / `video_assembly` → `video_assembly.commands`, sự kiện về `orchestrator.events`, DLQ có sẵn).

Xoá dự án: visual-service xoá dòng hai bảng; video-assembly xoá `/shared/{project_id}/sound/` trong `purge_project_artifacts`.

## Bảng mã lỗi HTTP

| HTTP | `code` | Khi nào |
|---|---|---|
| `400` | — | thân hỏng; trường lạ; giá trị ngoài giới hạn; sửa/xoá track lời dẫn; số phiên bản sai |
| `404` | — | track, file kho, bản mix, phiên bản lạ; chưa chốt (nội bộ, xuất file) |
| `409` | `inputs_missing` | chưa có bản chốt edit-manifest ("edit-manifest.json chưa chốt ở bước 18") |
| `409` | `sound_locked`, `sound_no_draft`, `sound_draft_exists`, `sound_not_locked` | sai trạng thái bản nháp/chốt |
| `409` | `mix_running` | đang có bản mix `pending`/`running` |
| `409` | `mix_finished` | huỷ bản mix đã xong; kết quả thứ hai hay kết quả của bản đã huỷ (route nội bộ) |
| `409` | `mix_not_current` | duyệt một bản mix không phải bản `ready` hợp lệ mới nhất |
| `409` | `asset_not_usable` | thêm track từ file kho thiếu giấy phép, hết hạn, đang tải lên |
| `409` | `audio_in_use_locked`, `audio_in_use_draft`, `asset_changed` | xoá file kho đang dùng; sửa giấy phép với `revision` cũ |
| `409` | `draft_changed` | bản nháp vừa được ghi ở request khác |
| `409` | `checks_failed`, `nothing_changed` | mix khi còn mã chặn mix; chốt |
| `413`, `415`, `422` | — | upload kho: quá lớn, sai định dạng, ffprobe không đọc được |
| `502` | — | orchestrator hay visual-service không trả lời; orchestrator không nhận lệnh (bản mix ghi `failed`) |
