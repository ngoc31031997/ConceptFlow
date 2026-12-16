# delivery-manifest v1 (visual-service + orchestrator + video-assembly + publisher)

Hợp đồng của bước 21 "Xuất & bàn giao". Gồm:

- tài liệu `delivery-manifest.json` (schema `"1.0"`), bảng `delivery_manifest_versions`, nhật ký xuất `delivery_exports` và nhật ký đăng `delivery_publishes` ở visual-service;
- route công khai (api-gateway → visual-service, tiền tố `/v1/projects/{id}/delivery`), route xuất file (`delivery-manifest.json`, `delivery-manifest.md`), route phát file gói (api-gateway), route nội bộ;
- đường xuất gói: visual-service → orchestrator → video-assembly (`export_package`) → orchestrator → visual-service;
- đường đăng: visual-service → orchestrator → publisher (`publish_delivery`) → orchestrator → visual-service; publisher đọc bản chốt manifest qua visual-service.

Thiết kế: [`cr-146-delivery-design.md`](../../aidlc-docs/construction/plans/cr-146-delivery-design.md). Mockup: `cr-146-delivery-ui-mockup.html` (Shorts 9:16, "1920×1080 30 fps 26 s", mã `DL-*` và SHA-256 trong mockup là minh hoạ; contract này là bản đúng). Quyết định: [ADR-0068](../../aidlc-docs/decisions/ADR-0068-delivery-package-by-video-assembly-lock-before-publish.md), bước chỉ xuất bản và bàn giao theo [ADR-0076](../../aidlc-docs/decisions/ADR-0076-delivery-publish-only-export-is-the-lock.md); chủ tài liệu theo [ADR-0063](../../aidlc-docs/decisions/ADR-0063-visual-service-owns-steps-16-21-and-deterministic-shot-builder.md); lưu trữ theo [ADR-0060](../../aidlc-docs/decisions/ADR-0060-versions-table-holds-draft.md); đường thực thi theo [ADR-0061](../../aidlc-docs/decisions/ADR-0061-animatic-video-built-by-video-assembly.md), [ADR-0065](../../aidlc-docs/decisions/ADR-0065-picture-lock-from-approved-shots-built-by-video-assembly.md), [ADR-0066](../../aidlc-docs/decisions/ADR-0066-sound-mix-from-picture-lock-and-licensed-audio-library.md), [ADR-0067](../../aidlc-docs/decisions/ADR-0067-final-qc-deterministic-gate-measured-by-video-assembly.md); kênh YouTube theo [ADR-0026](../../aidlc-docs/decisions/ADR-0026-two-tier-oauth-apps-and-accounts.md).

Bước này chỉ xuất bản và bàn giao: máy **không kiểm lại** video hay nội dung (việc đó thuộc bước 20); máy chỉ chặn điều làm gói hay lượt đăng hỏng (§Điều chặn xuất). AI chỉ viết giúp hai thứ, theo luồng chạy AI chung ([`ai-runs-v1.md`](ai-runs-v1.md), bước `visual_delivery`): tiêu đề, mô tả, tag (`POST /metadata/ai`, prompt `delivery_metadata`) và prompt sinh ảnh thumbnail (`POST /thumbnail/prompt`, prompt `thumbnail_design`); chưa lưu gì trước "Áp dụng kết quả". Chữ còn lại do máy dựng từ tài liệu đã chốt (phụ đề, credits, mô tả mặc định) hoặc Creator gõ. Quyền sử dụng asset hình (sổ quyền) **chưa làm**; chỉ credits và giấy phép audio của bước 19. Thân và trả về là JSON; lỗi `{"error":"<thông báo tiếng Việt>","code":"<mã>"}`, `code` có thể vắng. Không có event hay outbox của tài liệu (ADR-0060); chỉ lệnh/sự kiện thực thi `export_package` và `publish_delivery` đi qua RabbitMQ.

Mọi ngưỡng và kích thước ghi "đề xuất" **chưa đo**; chúng là biến môi trường (`DELIVERY_*`), siết hay nới sau khi đo.

## Input

| Input | Bước | Nguồn | Phần dùng |
|---|---|---|---|
| `final-qc.json` | 20 | `final_qc_versions` bản chốt mới nhất (cùng DB; [`final-qc-v1.md`](final-qc-v1.md)) | `video_path` (video đã qua QC), `decision` (`gate`, `text`), `issues[]` `accepted` (ghi chú phát hành), `platform_spec`, `source_versions`; `final-qc-report.md` dựng bằng cùng hàm của bước 20 |
| `sound-mix.json` | 19 | `sound_mix_versions`, **đúng bản final-qc ghim** (cùng DB; [`sound-mix-v1.md`](sound-mix-v1.md)) | `audio_tracks[]` (`track_id`, `type`, `source.file_path`, `license_ref`, `license` = ảnh chụp giấy phép lúc chốt), `final_mix_path`, `mix.stems`, `mix.mix_project_path` |
| `edit-manifest.json` | 18 | `edit_manifest_versions`, **đúng bản sound-mix ghim** ([`edit-manifest-v1.md`](edit-manifest-v1.md)) | `narration` (`voice_id`, `script_version`, `lines[]`: `line_id`, `start_seconds`, `duration_seconds`), `edit_project_path`, `timeline.clips[]` (`shot_id`, `record_in_seconds`, `render_path` của shot), `build.duration_seconds` |
| `animation-production.json` | 16 | **đúng bản chuỗi ghim** ([`animation-production-v1.md`](animation-production-v1.md)) | `source_versions.asset_production` (bản bước 15 cho mục `assets/`) |
| `asset-production.json` | 15 | **đúng bản animation-production ghim** ([`asset-production-v1.md`](asset-production-v1.md)) | `assets[]` (`file_path`, `preview_path`) |
| kịch bản chốt | 2–7 | authoring `GET /internal/v1/authoring/{id}/script-versions/latest` ([`script-lock-v1.md`](script-lock-v1.md)); chỉ dùng khi bản mới nhất = bản chuỗi ghim (ngược lại phụ đề không có chữ và gói không xuất được: `DL-SOURCE-MISSING`) | `story` (`question`, `payoff`) cho metadata mặc định; `brief`, `story`, beat và lời thoại cho prompt `delivery_metadata`; `order`, `script:{key}` (`lines[{id, text}]`) cho phụ đề và `script-final.md`; `brief` cho `script-final.md` |
| cài đặt dự án | — | orchestrator `GET /internal/v1/projects/{id}` (khoá JSON viết hoa kiểu Go: `ContentLanguage`, `RenderQuality`, `VideoFormatID`, `VideoFormatVersion`, `VideoOutputMode`) và `GET /internal/v1/formats/{format_id}?version=` | ngôn ngữ phụ đề; `platform_spec` hiện tại dựng như bước 20 để so với bản QC đã chụp |

Bản nháp ghim `input_refs = {final_qc, sound_mix, edit_manifest, shot_review, animation_production, asset_production, motion_spec, script, platform_spec, content_language}`. Chỉ `final_qc` là bản tự chọn; `sound_mix`…`script`, `platform_spec` chép từ `source_versions` của final-qc ghim; `asset_production` chép từ `source_versions` của animation-production ghim; `content_language` đọc từ orchestrator lúc ghim.

### Cổng vào

Bước 21 mở khi `FinalQCGate` (domain visual-service, [`final-qc-v1.md`](final-qc-v1.md) §Mở bước 21) mở: bản chốt final-qc mới nhất là `pass`/`pass_with_notes`, không có bản nháp final-qc, sound-mix và chuỗi không có bản chốt mới hơn.

- Cổng đóng → mọi route ghi, route AI, route đăng và route nội bộ `release` trả `409 final_qc_not_passed` kèm `reason` (`not_locked`, `reopened`, `stale_sound_mix`, `stale_chain`) và thông điệp `DL-GATE`. `GET /` vẫn trả toàn màn với `can_run: false`, `run_blocker`; màn hiện lý do kèm nút "Mở bước 20".
- Gói và bản bàn giao đã có được **giữ** (không xoá file, không sửa dòng chốt) nhưng không đăng được tới khi cổng mở lại.

### Final-qc mới hơn

final-qc có bản chốt mới hơn bản ghim (QC chạy lại sau khi sửa) → `newer_final_qc` > 0, màn hiện nút "Dùng v{m}" (`POST /inputs/refresh`). Refresh ghim bản mới và chuỗi của nó (mở bản nháp kế tiếp trước nếu chỉ có bản bàn giao), giữ metadata, dòng ghi công thêm và chữ phụ đề đã sửa theo `line_id` (bỏ câu không còn), khung thumbnail về mặc định nếu video đổi; gói phải xuất lại. Không bắt buộc: bản đang có vẫn xuất và đăng được (cổng vào vẫn mở khi bước 20 đã chốt bản mới). Chuỗi phía trên đổi thì `FinalQCGate` đóng (`stale_sound_mix`/`stale_chain`).

## Tài liệu `delivery-manifest.json` (schema `"1.0"`)

Mẫu Creator (mục 22 "Export & delivery"): input "video đã qua QC, yêu cầu kỹ thuật, danh sách file bàn giao"; output `delivery-manifest.md` gồm khối `Final master` (`final-video.mp4`), `Captions` (`subtitles/vi-VN.srt`), `Publishing` (`thumbnail.png`, `video-description.md`, `credits.md`), `Archive` (`edit-project/`, `audio/`, `assets/`, `script-final.md`, `final-qc-report.md`) và dòng `Release status: Approved after final QC.`; hoàn thành khi "file xuất mở/phát được, thông số đúng và gói bàn giao đầy đủ". Chuyển sang JSON: mỗi khối thành một trường snake_case (`final_master`, `captions`, `publishing`, `archive`, `release_status`), mỗi dòng file thành object có `path` trỏ **file thật** (tính từ `/shared/{project_id}/`), tên file giữ đúng mẫu. Trường ghi **mở rộng** là thêm ngoài mẫu.

Mỗi lượt xuất ghi vào thư mục riêng `delivery/v{n}/e{e}/` (`n` = phiên bản manifest, `e` = số lượt xuất của dự án). Cây file:

```text
delivery/v{n}/e{e}/
├─ final-video.mp4                     ← Final master (bản QC đã đo, cùng byte)
├─ subtitles/vi-VN.srt                 ← Captions (tên theo ngôn ngữ dự án)
├─ publishing/thumbnail.png            ← Publishing (thumbnail.jpg khi png vượt giới hạn, §Thumbnail)
├─ publishing/video-description.md
├─ publishing/credits.md
├─ archive/edit-project/               ← Archive: timeline.json + shots/ (render shot timeline dùng)
├─ archive/audio/                      final-mix.wav, stems/, mix-project/, library/, licenses.json
├─ archive/assets/                     <asset_id>.tsx, <asset_id>.png của bước 15
├─ archive/script-final.md
├─ archive/final-qc-report.md
├─ checksums.sha256                    mở rộng: SHA-256 của mọi file trên
└─ {project_id}-delivery-v{n}.zip      mở rộng: cả cây trên (trừ chính nó), khi `package.zip = true`
```

Đầu tài liệu:

| Trường | Kiểu | Ý nghĩa |
|---|---|---|
| `schema_version` | chuỗi | luôn `"1.0"` |
| `project_id` | chuỗi | |
| `document_id` | chuỗi | `delivery-manifest-v{version}` |
| `status` | chuỗi | `in_progress` ở bản nháp, `locked` ở bản chốt |
| `final_master` | object | khối `Final master`; §File |
| `captions` | mảng | khối `Captions`; mỗi phần tử một file phụ đề (v1: đúng một) |
| `publishing` | object | khối `Publishing`: `{thumbnail, video_description, credits}`, mỗi trường một §File |
| `archive` | object | khối `Archive`: `{edit_project, audio, assets, script_final, final_qc_report}`; thư mục là §Thư mục, file là §File |
| `release_status` | object | dòng `Release status`; §Release status |
| `platform_outputs` | mảng | **mở rộng**: bản theo nền tảng; §Nền tảng |
| `metadata` | object | **mở rộng**: tiêu đề, mô tả, tag đã duyệt (nguồn của `video-description.md` và của lượt đăng); §Metadata |
| `credits` | object | **mở rộng**: dòng credits và giấy phép audio (nguồn của `credits.md`); §Credits |
| `package` | object hoặc `null` | **mở rộng**: lượt xuất mà các `path` trỏ tới; §Gói |
| `files` | mảng | **mở rộng**: mọi file của gói `{path, sha256, size_bytes, role}` (đúng nội dung `checksums.sha256`) |
| `version` | số | **mở rộng** |
| `locked_at` | RFC 3339 hoặc `null` | **mở rộng** |
| `source_versions` | object | **mở rộng**; như `input_refs` |

Bản nháp chưa xuất: mọi `path` là `""`, `sha256` là `""`, `size_bytes` là `0`, `package` là `null`.

### File (`final_master`, `captions[]`, `publishing.*`, `archive.script_final`, `archive.final_qc_report`)

| Trường | Ý nghĩa |
|---|---|
| `path` | file thật trong gói, tính từ `/shared/{project_id}/` |
| `sha256`, `size_bytes` | do video-assembly tính trên file đã ghi |
| `source` | **mở rộng**: nguồn dựng (`{kind, path?, version?, …}` theo từng file dưới) |

Riêng từng file:

- `final_master`: `source = {kind:"final_qc", final_qc_version, path}` (`path` = `video_path` của final-qc); thêm **mở rộng** `container`, `video_codec`, `width`, `height`, `fps`, `audio_codec`, `audio_sample_rate`, `duration_seconds` chép từ `platform_spec` và `measurements` của final-qc ghim (không đo lại; byte giống hệt được kiểm bằng `DL-MASTER-IDENTICAL`).
- `captions[]`: `language` (`vi-VN`, `en-US`, §Phụ đề), `format: "srt"`, `cue_count`, `source = {kind:"narration", edit_manifest_version, script_version, edited_line_ids}`.
- `publishing.thumbnail`: `width`, `height`, `format` (`png`/`jpeg`), `source = {kind:"frame", at_seconds, shot_id}` hoặc `{kind:"upload", path}`.
- `publishing.video_description`, `publishing.credits`: `source = {kind:"metadata"}` / `{kind:"credits"}`.
- `archive.script_final`: `source = {kind:"script", script_version}`. `archive.final_qc_report`: `source = {kind:"final_qc", final_qc_version}`.

### Thư mục (`archive.edit_project`, `archive.audio`, `archive.assets`)

`{path, file_count, size_bytes, source}`; từng file nằm trong `files[]`.

- `edit_project`: `path` `…/archive/edit-project/`; `source = {kind:"edit_manifest", edit_manifest_version, path}` (`edit_project_path`). Gồm `timeline.json` của bước 18 và `shots/<shot_id>_v{k}.mp4` (mọi `render_path` trong timeline). `timeline.json` giữ nguyên đường dẫn tuyệt đối gốc (không viết lại).
- `audio`: `path` `…/archive/audio/`; `source = {kind:"sound_mix", sound_mix_version}`. Gồm `final-mix.wav`, `stems/voiceover.wav`, `stems/bed.wav`, `mix-project/mix.json`, `library/<asset_id>.<ext>` (file kho của mọi track nhạc/hiệu ứng) và `licenses.json` (mảng `{track_id, type, asset_id, license_ref, license}` chép từ bản chốt sound-mix).
- `assets`: `path` `…/archive/assets/`; `source = {kind:"asset_production", asset_production_version}`. Gồm `<asset_id>.tsx` và `<asset_id>.png` của `asset-production/v{p}/`.

### Release status

| Trường | Ý nghĩa |
|---|---|
| `status` | `pending` (bản nháp), `approved_after_final_qc` (bản chốt) |
| `text` | câu của mẫu, máy viết: `"Approved after final QC."` (gate `pass`) / `"Approved after final QC with notes: {ids}."` (gate `pass_with_notes`) / `"Pending: not locked."` (bản nháp) |
| `final_qc_version`, `final_qc_gate` | **mở rộng**: bản QC đã dùng và gate của nó |
| `accepted_issues` | **mở rộng**: `[{issue_id, severity, issue, note}]` các lỗi `accepted` của final-qc ghim; `note` rỗng khi chấp nhận không ghi chú (ADR-0075) |
| `approved_by`, `approved_at` | **mở rộng**: `"creator"`, lúc chốt; `null` ở bản nháp |

### Nền tảng (`platform_outputs[]`, mở rộng)

Danh mục cố định trong domain visual-service (không bảng DB). v1 có một mục:

| `output_id` | `platform` | `transform` | Ghi chú |
|---|---|---|---|
| `youtube` | `youtube` | `none` | trỏ đúng file `final_master` (cùng `path`, `sha256`): bản QC đã đo đạt platform-spec YouTube của dự án, mã lại sẽ cho file QC chưa đo |

Phần tử: `{output_id, platform, transform, path, sha256, size_bytes, selected}`. `transform` khác `none` (cắt/mã lại theo nền tảng) **chưa có ở v1**; thêm mục mới cần luật đo riêng (xem design §Câu hỏi mở). `selected` là Creator chọn đưa vào gói; master luôn có.

### Metadata (mở rộng)

| Trường | Ai ghi | Ý nghĩa |
|---|---|---|
| `title` | Creator | mặc định `story.question` của kịch bản ghim |
| `description` | Creator | mặc định `story.question` + dòng trống + `story.payoff` |
| `tags` | Creator | mảng chuỗi; mặc định rỗng |
| `language` | máy | `content_language` ghim (`vi`, `en`) |
| `append_credits` | Creator | mặc định `true`: `video-description.md` và mô tả đăng có thêm khối credits ở cuối |

`title`, `description`, `tags` cũng ghi được bằng AI (`POST /metadata/ai`): áp dụng kết quả ghi đúng ba trường này như một lần sửa của Creator. Không có bước duyệt metadata.

`video-description.md` (máy viết, tất định): dòng `# {title}`, dòng trống, `{description}`, nếu `append_credits` thì dòng trống + nội dung `credits.md` (bỏ dòng tiêu đề), rồi dòng trống + `Tags: {tags nối ", "}` khi có tag. Mô tả gửi YouTube là đúng phần giữa dòng tiêu đề và dòng `Tags:` (gọi là `description_final`).

### Credits (mở rộng)

`{lines[], audio_licenses[], extra_lines[]}`:

- `audio_licenses[]`: mỗi track `music`/`sfx` của bản chốt sound-mix ghim: `{track_id, type, title, license_ref, license_source, license_url, expires_on, conditions, requires_attribution, attribution_text}` (chép ảnh chụp `license`, không đọc kho).
- `lines[]` (máy dựng, theo thứ tự `track_id`): `requires_attribution` → đúng `attribution_text`; ngược lại `"{Nhạc|Hiệu ứng}: {title} · {license_ref} · {license_source}"`. Thêm một dòng `"Giọng đọc: giọng tổng hợp {voice_id}"` từ `narration.voice_id` của edit-manifest ghim.
- `extra_lines[]`: Creator thêm (tối đa `DELIVERY_CREDITS_MAX_EXTRA_LINES`, đề xuất 20). Creator **không** sửa hay xoá dòng máy.

`credits.md` (máy viết): dòng `# Credits`, dòng trống, mỗi phần tử `lines` rồi `extra_lines` thành một dòng `- {dòng}`.

### Gói (`package`, mở rộng)

`{export_no, exported_at, dir, checksums_path, checksums_sha256, zip_path, zip_sha256, zip_size_bytes, total_size_bytes, file_count, verified, export_hash}`. `zip_*` rỗng khi Creator tắt zip. `verified` = video-assembly đã đọc lại mọi file sau khi ghi và băm khớp. `export_hash` §Bảng.

### `checksums.sha256`

Định dạng `sha256sum`: mỗi dòng `<64 hex thường>  <đường dẫn tương đối tính từ thư mục lượt xuất>`, sắp theo đường dẫn, kết thúc `\n`. Có mọi file của gói trừ chính nó và file zip (zip chứa `checksums.sha256`; băm của zip chỉ nằm trong manifest). Kiểm được bằng `sha256sum -c checksums.sha256` trong thư mục lượt xuất.

### Phụ đề

- Nguồn: `narration.lines[]` của edit-manifest ghim (mốc `start_seconds`, `duration_seconds`) + chữ câu cùng `line_id` trong `script:{key}` của kịch bản ghim (lời dẫn đọc đúng chữ kịch bản, N1). Không có giờ từ voice-lines riêng: edit-manifest đã chứa mốc câu đặt trên timeline cuối.
- Một câu một cue: `start = start_seconds`, `end = start_seconds + duration_seconds`. Chữ ngắt dòng ở ranh giới từ, tối đa `DELIVERY_SRT_LINE_CHARS` (đề xuất 42) ký tự mỗi dòng, tối đa 2 dòng một cue; câu dài hơn được chia thành nhiều cue liên tiếp ở ranh giới từ gần điểm chia đều nhất, thời gian chia theo tỷ lệ số ký tự (tất định).
- Creator sửa chữ một câu (`PUT /captions/{line_id}`, không sửa giờ) → `edited_line_ids`; cue của câu ghi `edited: true`.
- Tên file `subtitles/{language}.srt`; `language` = bảng `vi → vi-VN`, `en → en-US` (mẫu dùng `vi-VN`); ngôn ngữ khác → `DL-LANGUAGE`. Lượt đăng gửi `caption_language` là mã chính (`vi`, `en`) như luồng publish hiện có.
- Nội dung SRT do visual-service dựng (cùng định dạng `srt_file.py` của video-assembly: `HH:MM:SS,mmm`, UTF-8) và gửi nguyên văn trong lệnh xuất.

### Thumbnail

- Nguồn `frame` (mặc định): khung của **video master** ở `at_seconds` (mặc định `0,25 × thời lượng`, cùng vị trí `THUMBNAIL_POSITION_FRACTION` hiện có của video-assembly); Creator chọn shot (đặt `at_seconds` = giữa shot) hoặc nhập giây. `shot_id` tính từ timeline edit-manifest ghim.
- Nguồn `upload`: ảnh Creator tải qua route có sẵn `POST /v1/projects/{id}/thumbnail` (api-gateway, ghi `/shared/{id}/thumbnail/thumbnail.(jpg|png)`, tối đa 2 MB); `path` phải nằm dưới `/shared/{id}/thumbnail/`. Lượt xuất **chép** ảnh vào gói, nên tải ảnh khác sau đó không đổi gói đã xuất.
- Prompt sinh ảnh: AI viết (`POST /thumbnail/prompt`, prompt `thumbnail_design`) từ tiêu đề, mô tả đang có, ngôn ngữ hình đã chốt ở bước 8 (bảng màu và luật hình) và khán giả của kịch bản; áp dụng kết quả lưu prompt vào `project_visual.delivery_thumbnail_prompt` (thay prompt cũ), không đổi bản nháp hay bản bàn giao. Creator dán prompt vào công cụ tạo ảnh rồi tải ảnh lên như nguồn `upload`.
- Xuất: `scale` + `crop` về `DELIVERY_THUMBNAIL_WIDTH × HEIGHT` (1280 × 720, cùng `THUMBNAIL_WIDTH/HEIGHT` hiện có), ghi `thumbnail.png`; nếu png lớn hơn `DELIVERY_THUMBNAIL_MAX_BYTES` (đề xuất 2 MB, cùng giới hạn upload hiện có; giới hạn YouTube chưa xác minh trong task này) thì ghi `thumbnail.jpg` (`-q:v 3` như `auto.jpg`) thay thế; vẫn vượt → lượt xuất lỗi.

## Điều chặn xuất

Máy không kiểm lại video, phụ đề, giấy phép hay gói đã xuất để cảnh báo; chỉ liệt kê điều làm gói không dựng được hay YouTube không nhận. Mỗi mục `{code, fix_step, text}` (`fix_step` là bước sửa, `null` khi sửa ngay ở bước 21) nằm trong `export_blockers[]` của toàn màn; còn mục nào thì `POST /export` trả `409 checks_failed` kèm `checks[]`. Số viết kiểu Việt (dấu phẩy).

| Mã | Sửa ở | Luật | Thông điệp |
|---|---|---|---|
| `DL-GATE` | bước 20 | `FinalQCGate` mở | "QC cuối chưa mở bước 21: {lý do}. Mở bước 20." (`{lý do}`: `not_locked` "final-qc.json chưa chốt"; `reopened` "final-qc đang mở khoá để sửa"; `stale_sound_mix` "sound-mix đã chốt bản mới sau QC"; `stale_chain` "bước 13–18 có bản chốt mới sau QC") |
| `DL-LANGUAGE` | — | `content_language` ∈ bảng §Phụ đề | "Ngôn ngữ dự án “{lang}” chưa có mã phụ đề; chỉ hỗ trợ vi, en." |
| `DL-SOURCE-MISSING` | — | tài liệu chốt có đủ nguồn của gói (video QC, dự án dựng, mix, stem, kịch bản chốt ghim đọc được và là bản mới nhất) | "Tài liệu chốt thiếu {phần}; không dựng được gói bàn giao." |
| `DL-META-TITLE` | bước 21 | `title` sau cắt khoảng trắng dài 1–`DELIVERY_TITLE_MAX_CHARS` (100); không chứa `<`, `>` | "Tiêu đề trống." / "Tiêu đề {k} ký tự, YouTube nhận tối đa {max}." / "Tiêu đề chứa ký tự < hoặc >; YouTube không nhận." |
| `DL-META-DESC` | bước 21 | `description_final` ≤ `DELIVERY_DESCRIPTION_MAX_CHARS` (5000); không chứa `<`, `>` | "Mô tả (kèm credits) {k} ký tự, YouTube nhận tối đa {max}." / "Mô tả chứa ký tự < hoặc >; YouTube không nhận." |
| `DL-META-TAGS` | bước 21 | mỗi tag khác rỗng, không chứa `,`; tổng độ dài các tag ≤ `DELIVERY_TAGS_MAX_CHARS` (500) | "Tag thứ {i} trống." / "Tag “{t}” chứa dấu phẩy." / "Tổng tag {k} ký tự, YouTube nhận tối đa {max}." |

Gói không trọn vẹn: khi video-assembly báo `ready`, visual-service đọc kết quả trước khi ghi; thiếu file của kế hoạch (hay file không có băm 64 hex, `size_bytes` ≤ 0), thiếu zip khi có chọn zip, `verified = false`, thiếu `checksums.sha256`, hay `final-video.mp4` khác byte với video đã qua QC thì lượt xuất được ghi `failed` với lỗi "Gói không trọn vẹn: {lý do}" và không thành bản bàn giao.

Gói đã cũ: `package_stale` của toàn màn nói lượt `ready` mới nhất xuất từ dữ liệu nào đã đổi ("Gói #{e} xuất từ dữ liệu cũ ({phần} đã đổi). Xuất lại gói.", `{phần}` ∈ "final-qc", "metadata", "credits", "phụ đề", "thumbnail", "lựa chọn nền tảng/zip"); không chặn gì, chỉ báo.

Xuất là chốt: lượt xuất `ready` trọn vẹn **tự ghi** bản nháp thành bản bàn giao (dòng `locked`, `release_status.status = approved_after_final_qc`) ngay khi kết quả về; không có nút chốt hay bước duyệt. Nếu việc ghi đó lỗi (ví dụ cổng vừa đóng), lượt xuất vẫn được giữ, route `result` trả lỗi và màn hiện `can_lock: true` để Creator bấm "Ghi bản bàn giao" (`POST /lock`).

## Bảng (visual-db)

`delivery_manifest_versions` (ADR-0060): `project_id TEXT, version INTEGER` (khoá chính), `status TEXT` (`draft`/`locked`), `doc JSONB` (bản nháp: `{metadata, extra_credit_lines, caption_edits:{<line_id>: text}, thumbnail:{kind, at_seconds, path}, platform_outputs:{<output_id>: selected}, zip}`; bản chốt: tài liệu đầy đủ), `input_refs JSONB`, `revision INTEGER`, `note TEXT`, `created_at, updated_at, locked_at TIMESTAMPTZ`, `locked_by TEXT`. Chỉ mục duy nhất một phần `(project_id) WHERE status = 'draft'`. Dòng `locked` không sửa.

`delivery_exports` (nhật ký xuất): `project_id TEXT, export_no INTEGER` (khoá chính, đếm theo dự án), `version INTEGER`, `status TEXT` (`pending`, `running`, `ready`, `failed`, `cancelled`), `plan JSONB` (lệnh đã gửi, kể cả nội dung file chữ), `export_hash TEXT`, `dir TEXT`, `result JSONB` (danh sách file, băm, zip, thumbnail, `source_sha256`, `verified`), `error TEXT`, `requested_at, finished_at TIMESTAMPTZ`.

`export_hash` = băm của (`input_refs`, nội dung SRT, `video-description.md`, `credits.md`, `script-final.md`, `final-qc-report.md`, `licenses.json`, nguồn thumbnail `{kind, at_seconds | path}` (với `upload`: cả thời điểm Creator chọn ảnh), tập `platform_outputs` đã chọn, `zip`).

`project_visual.delivery_thumbnail_prompt TEXT` (mặc định `''`): prompt sinh ảnh thumbnail AI viết gần nhất cho video; là công cụ hỗ trợ, không thuộc phiên bản bàn giao nào.

`delivery_publishes` (nhật ký đăng): `project_id TEXT, publish_no INTEGER` (khoá chính), `manifest_version INTEGER`, `output_id TEXT`, `channel_id TEXT` (`''` = kênh mặc định), `visibility TEXT`, `publish_at TEXT`, `status TEXT` (`pending`, `running`, `published`, `failed`, `cancelled`), `youtube_video_url TEXT`, `caption_status TEXT`, `error TEXT`, `requested_at, finished_at TIMESTAMPTZ`. Dòng không bao giờ xoá khi mở bản nháp mới (hồ sơ đã đăng gì, từ bản nào).

Xoá dự án: visual-service xoá dòng ba bảng (cùng đường xoá dự án của các bước 16–20); video-assembly xoá `/shared/{project_id}/delivery/` trong `purge_project_artifacts` (xem §Xoá dự án).

## Route công khai (`/v1/projects/{id}/delivery`)

Mọi route ghi trả toàn màn như `GET /`. Route ghi bản nháp nhận `revision`; khác → `409 draft_changed`. Mọi route trừ `GET /`, `GET /versions/{n}` trả `409 final_qc_not_passed` khi cổng đóng.

Sửa khi chỉ có bản bàn giao: route sửa (`/metadata`, `/metadata/ai` khi áp dụng, `/credits`, `/captions/{line_id}`, `/thumbnail`, `/outputs`, `/inputs/refresh`) tự mở bản nháp `version + 1` từ bản bàn giao mới nhất (chép metadata, dòng ghi công thêm, sửa phụ đề, thumbnail, lựa chọn) rồi ghi vào đó; `revision` khi ấy không so. Bản bàn giao cũ, gói và lượt đăng của nó giữ nguyên; đăng chờ tới khi bản mới được xuất. Đang có lượt xuất chạy → `409 export_running`; đang có lượt đăng chưa xong → `409 publish_running`.

| Method | Đường dẫn | Thân | Thành công | Lỗi |
|---|---|---|---|---|
| GET | `/` | — | `200` toàn màn | `502` orchestrator, authoring |
| POST | `/inputs/refresh` | `{}` | `200`; chưa có bản nào thì tạo bản nháp v1 (metadata mặc định, thumbnail `frame` 25 %, `youtube` chọn, `zip: true`); ghim final-qc chốt mới nhất, chuỗi, `content_language` | `409 final_qc_not_passed`, `export_running`, `publish_running`; `502` |
| PUT | `/metadata` | `{title, description, tags, append_credits, revision}` (một phần) | `200` | `400` kiểu sai; `409 delivery_no_draft`, `draft_changed`, `export_running`, `publish_running` |
| POST | `/metadata/ai` | `{note}` | `200`; luồng chạy AI (header `X-External-AI`, [`ai-runs-v1.md`](ai-runs-v1.md)): xem trước `{title, description, tags}`, áp dụng ghi ba trường vào bản nháp | `400` thân sai, model lạ; `409 final_qc_not_passed`, `delivery_no_draft`, `unit_running` (AI đang viết phần đó; `scope = delivery`, `key` ∈ `metadata`, `thumbnail`); `502` trả lời AI đọc không được, model lỗi, thiếu prompt |
| POST | `/thumbnail/prompt` | `{note}` | `200`; luồng chạy AI: xem trước `{prompt}`, áp dụng lưu `thumbnail_prompt` | như trên |
| PUT | `/credits` | `{extra_lines, revision}` | `200` | `400` quá số dòng, dòng rỗng; `409` như `/metadata` |
| PUT | `/captions/{line_id}` | `{text, revision}`; `text: null` bỏ sửa | `200` | `400` chữ rỗng; `404` câu lạ; `409` như trên |
| PUT | `/thumbnail` | `{kind:"frame", at_seconds \| shot_id}` hoặc `{kind:"upload", path}`, `revision` | `200` | `400` khung ngoài video, ảnh ngoài dự án; `404` shot lạ; `409` như trên |
| PUT | `/outputs` | `{platform_outputs:{youtube:bool}, zip:bool, revision}` | `200` | `400` mục lạ; `409` như trên |
| POST | `/export` | `{}` | `200`; thêm dòng `delivery_exports` `pending`, gửi orchestrator; gói trọn vẹn về thì bản nháp thành bản bàn giao (§Điều chặn xuất) | `409 checks_failed` (kèm `checks[]`), `export_running`, `delivery_no_draft`, `final_qc_not_passed`; `502` orchestrator (lượt ghi `failed`) |
| POST | `/exports/{e}/cancel` | — | `200`; `pending`/`running` → `cancelled`, kết quả về sau bị bỏ (v1 không dừng ffmpeg) | `404`; `409 export_finished` |
| POST | `/lock` | `{note}` | `200`; chỉ để ghi một lượt xuất `ready` của bản nháp mà lúc về chưa ghi được thành bản bàn giao (`can_lock`) | `409 nothing_exported` (không có lượt `ready` khớp bản nháp), `delivery_no_draft`, `export_running`, `final_qc_not_passed` |
| POST | `/publish` | `{output_id:"youtube", channel_id?, visibility, publish_at?, confirm_republish?}` | `200`. Không có bản nháp: thêm dòng `delivery_publishes` `pending` gắn bản chốt **mới nhất**, gửi orchestrator ngay. Có bản nháp (đã chốt hoặc chưa, có thay đổi chưa xuất): chọn `output_id` trong bản nháp (giữ zip), bắt đầu xuất bản nháp nếu chưa có lượt xuất đang chạy, ghi dòng `pending` với `awaits_export: true` gắn version của bản nháp; **chưa gửi orchestrator** (xem §Đăng khi chưa xuất) | `400` `visibility` ∉ `public`/`unlisted`/`private`, `publish_at` khi không `private`, `output_id` lạ hoặc không chọn; `409 checks_failed` (kèm `checks[]`, khi còn điều chặn xuất lúc bắt đầu xuất), `delivery_not_locked` (không có bản nháp và chưa có gói bàn giao), `delivery_unexported` (không có bản nháp và bản chốt có thay đổi chưa xuất), `final_qc_not_passed`, `publish_running` (lượt đăng chưa xong, kể cả lượt đang chờ xuất), `export_running` (khi bắt đầu xuất mà xuất đang chạy không cho phép), `draft_changed`, `republish_not_confirmed` (đã có lượt `published` mà thiếu `confirm_republish: true`); `502` orchestrator (lượt ghi `failed`) hoặc khi không gửi được lệnh xuất gói (không ghi lượt đăng nào) |
| POST | `/publishes/{p}/cancel` | — | `200`; chỉ `pending` → `cancelled` (lượt đã tới publisher không huỷ được: upload YouTube không rút lại); lượt đang chờ xuất (`awaits_export`) cũng huỷ được, lượt xuất vẫn chạy và vẫn khoá bản | `404`; `409 publish_finished`, `publish_in_progress` |
| GET | `/versions/{n}` | — | `200 {version, status, note, locked_at, input_refs, document, publications[]}` | `400`; `404` |

Toàn màn (`GET /`): `gate` (`{open, reason, final_qc_version, final_qc_gate}`), `can_run`, `run_blocker`, `status` (`empty`, `draft`, `locked` = chỉ có bản bàn giao), `version`, `revision`, `final_qc_version` (bản final-qc của bản trên màn), `newer_final_qc` (bản chốt mới hơn, `0` khi không có), `video` (`{path, url, duration_seconds}` của video QC; `url` là route phát file bước 19), `document` (bản nháp dựng như lúc ghi, hoặc bản bàn giao), `captions_preview` (`{language, cues:[{index, line_id, start_seconds, end_seconds, text, edited}]}`, có cả khi chỉ có bản bàn giao), `shots[]` (`{shot_id, record_in_seconds, record_out_seconds}` để chọn khung), `export` (`{export_no, status, error, requested_at, finished_at, files_url_base}` của lượt mới nhất, hoặc `null`; quá `DELIVERY_EXPORT_TIMEOUT` (đề xuất 30 phút, chưa đo) chưa có kết quả thì hiện `failed`), `export_blockers[]` (§Điều chặn xuất), `package_stale`, `can_export`, `can_lock`, `can_publish`, `needs_export`, `publish_blocker`, `locked_version`, `locked_at`, `versions[]` (`{version, note, locked_at, final_qc_version, published_urls}`), `publications[]` (`{publish_no, manifest_version, output_id, channel_id, visibility, status, youtube_video_url, caption_status, error, requested_at, finished_at, awaits_export}`, mới nhất trước), `thumbnail_prompt`, `metadata_running`, `thumbnail_running` (AI đang viết phần đó), `limits`.

### Xuất và phát file

- `GET /v1/projects/{id}/documents/delivery-manifest.json`: bản chốt mới nhất (`attachment`); `?version={n}`; `?draft=true` bản nháp dựng như lúc chốt. Thêm **mở rộng** `publications[]` đọc từ `delivery_publishes` lúc xuất file (dòng chốt không đổi). `404` khi không có.
- `GET /v1/projects/{id}/documents/delivery-manifest.md`: cùng tham số; đúng khuôn mẫu Creator: dòng `# Delivery Manifest`, khối `Final master:`, `Captions:`, `Publishing:`, `Archive:` mỗi dòng `- {đường dẫn tương đối trong lượt xuất}` (thư mục kết thúc `/`), dòng `Release status: {release_status.text}`; **mở rộng**: khối `Checksums:` (`- {sha256}  {path}` cho file ngoài `archive/`) và `Published:` khi có lượt đăng.
- `GET /v1/projects/{id}/delivery/v{n}/e{e}/{path…}` (api-gateway, đọc thẳng `/shared/{id}/delivery/`, có Range): chỉ đường dẫn có trong `files[]` của lượt đó hoặc file zip, `checksums.sha256`; chuẩn hoá đường dẫn, `..` hay ký tự lạ → `400`; không có `404`. Gateway hỏi visual-service danh sách file của lượt (`GET /internal/v1/visual/{id}/delivery/exports/{e}/files` → `{files:[{path, size_bytes}], zip_path, checksums_path}`; đề xuất) hoặc kiểm theo mẫu tên cố định (chọn khi code, design Q9).

## Đường xuất gói

```text
visual-service ─ POST /internal/v1/projects/{id}/delivery-export {export_no, plan} ─▶ orchestrator
orchestrator ─ export_package (commands.direct / video_assembly → video_assembly.commands) ─▶ video-assembly
video-assembly: link/chép, ffmpeg thumbnail, ghi file chữ, băm, zip; thư mục tạm rồi đổi tên
video-assembly ─ package_exported | package_export_failed (outbox → orchestrator.events) ─▶ orchestrator
orchestrator ─ POST /internal/v1/visual/{id}/delivery/exports/{e}/result ─▶ visual-service
```

Lệnh `export_package` (envelope như `assemble_animatic`, `event_type` ở cấp trên cùng); `payload`:

```json
{"event_type":"export_package","export_no":3,
 "output":{"dir":"/shared/{id}/delivery/v1/e3","zip_name":"black-hole-001-delivery-v1.zip","zip":true},
 "master":{"from":"/shared/{id}/sound/v1/m2/video-with-final-audio.mp4","to":"final-video.mp4"},
 "thumbnail":{"kind":"frame","at_seconds":60.0,"width":1280,"height":720,"max_bytes":2097152,"to_dir":"publishing"},
 "copies":[
  {"from":"/shared/{id}/edit/v1/b3/edit-project/timeline.json","to":"archive/edit-project/timeline.json"},
  {"from":"/shared/{id}/animation/v1/shots/SH-001_v2.mp4","to":"archive/edit-project/shots/SH-001_v2.mp4"},
  {"from":"/shared/{id}/sound/v1/m2/final-mix.wav","to":"archive/audio/final-mix.wav"},
  {"from":"/shared/{id}/sound/v1/m2/stems/voiceover.wav","to":"archive/audio/stems/voiceover.wav"},
  {"from":"/shared/{id}/sound/v1/m2/stems/bed.wav","to":"archive/audio/stems/bed.wav"},
  {"from":"/shared/{id}/sound/v1/m2/mix-project/mix.json","to":"archive/audio/mix-project/mix.json"},
  {"from":"/shared/audio-library/AUDLIB-0001/source.wav","to":"archive/audio/library/AUDLIB-0001.wav"},
  {"from":"/shared/{id}/asset-production/v1/AST-ASTRONAUT-001.tsx","to":"archive/assets/AST-ASTRONAUT-001.tsx"}],
 "texts":[
  {"to":"subtitles/vi-VN.srt","content":"1\n00:00:00,500 --> 00:00:03,700\n…\n"},
  {"to":"publishing/video-description.md","content":"# …"},
  {"to":"publishing/credits.md","content":"# Credits\n\n- …\n"},
  {"to":"archive/audio/licenses.json","content":"[…]"},
  {"to":"archive/script-final.md","content":"# …"},
  {"to":"archive/final-qc-report.md","content":"# Final QC Report\n…"}]}
```

(`thumbnail` nguồn `upload`: `{"kind":"upload","from":"/shared/{id}/thumbnail/thumbnail.png",…}`.)

video-assembly kiểm, rồi mới ghi (sai → `package_export_failed` kèm lý do, không tự sửa):

- `output.dir` nằm dưới `/shared/{project_id}/delivery/` và **chưa tồn tại**; `master.from`, `copies[].from`, `thumbnail.from` nằm trong `/shared/{project_id}/` (riêng `copies[].from` được phép dưới `/shared/audio-library/`) và tồn tại; mọi `to` là đường dẫn tương đối không chứa `..`, không trùng nhau; `texts[].content` là UTF-8;
- dung lượng trống của `/shared` ≥ `DELIVERY_MIN_FREE_FACTOR` (đề xuất 1,2, chưa đo) × (tổng kích thước nguồn, nhân 2 khi `zip`) → không thì "Không đủ dung lượng: cần {a}, còn {b}.".

Ghi (mọi file vào thư mục tạm `…/.e{e}.tmp/` cạnh `output.dir`, rồi đổi tên cả thư mục; lỗi thì xoá thư mục tạm):

1. `master` và `copies`: **hard link** (`os.link`) khi cùng hệ thống file, không được thì chép; băm `master.from` (`source_sha256`) và file đích.
2. `thumbnail`: `frame` → `ffmpeg -ss {at} -i {master} -frames:v 1 -vf scale=…:force_original_aspect_ratio=increase,crop=…` ra png; `upload` → cùng bộ lọc trên ảnh; quá `max_bytes` → jpg `-q:v 3`; vẫn quá → lỗi.
3. `texts`: ghi nguyên văn.
4. Băm SHA-256 mọi file, ghi `checksums.sha256` (§`checksums.sha256`); đọc lại và băm lần hai mọi file (`verified`).
5. `zip`: `ZIP_STORED` (video, wav đã nén hoặc nén kém; không tốn CPU), ZIP64, gồm mọi file của cây (kể cả `checksums.sha256`), đường dẫn trong zip tương đối với thư mục lượt xuất; băm zip.

Sự kiện (outbox của video-assembly, `orchestrator.events`): `{event_type:"package_exported", export_no, dir, files:[{path, sha256, size_bytes}], checksums_path, zip:{path, sha256, size_bytes}|null, thumbnail:{path, width, height, format, size_bytes}, source_sha256, verified}` (đường dẫn tuyệt đối) hoặc `{event_type:"package_export_failed", export_no, error_message}`. Thiếu `export_no` → bỏ lệnh. Lệnh không thuộc saga: bị bỏ do lệnh huỷ bước saga (`REGISTRY.is_cancelled`, `CancelAwareOutbox`) thì phải phát `package_export_failed`, không im lặng.

Orchestrator `POST /internal/v1/projects/{project_id}/delivery-export` `{export_no, plan}` → `202`; thiếu trường → `400`. Như animatic, picture lock, sound-mix, đo QC: gửi lệnh ngoài saga, chờ sự kiện rồi gọi route `result`; lệnh dead-letter hay sự kiện không ghi được sau số lần thử → gọi `result` với `failed`.

`infra/rabbitmq/definitions.json`: không đổi (binding `commands.direct` / `video_assembly` → `video_assembly.commands`, `commands.direct` / `publisher` → `publisher.commands`, sự kiện về `orchestrator.events`, DLQ có sẵn cho cả hai hàng).

## Đường đăng

```text
web-gui ─ POST /v1/projects/{id}/delivery/publish ─▶ visual-service (kiểm cổng, bản bàn giao)
visual-service ─ POST /internal/v1/projects/{id}/delivery-publish {publish_no, manifest_version, output_id, channel_id, visibility, publish_at} ─▶ orchestrator
orchestrator ─ publish_delivery (commands.direct / publisher → publisher.commands) ─▶ publisher
publisher ─ GET /internal/v1/visual/{id}/delivery-manifest/release?version={n}&output={output_id} ─▶ visual-service
publisher: kiểm file + SHA-256, đăng bằng OAuth YouTube hiện có
publisher ─ delivery_published | delivery_publish_failed (outbox → orchestrator.events) ─▶ orchestrator
orchestrator ─ POST /internal/v1/visual/{id}/delivery/publishes/{p}/result ─▶ visual-service
```

Lệnh `publish_delivery` `payload`: `{"event_type":"publish_delivery","publish_no":1,"manifest_version":1,"output_id":"youtube","channel_id":"UC…","visibility":"public","publish_at":null}` (`channel_id` vắng = kênh mặc định, như `publish_video`). Không có đường dẫn file hay chữ trong lệnh: publisher lấy mọi thứ từ bản chốt.

Publisher (zero-trust, như `PublishVideoUseCase._validate`):

1. Gọi route `release` (dưới); `409`/`404` → `delivery_publish_failed` với `error` của visual-service (thông điệp tiếng Việt), không đăng.
2. Kiểm `video_path`, `thumbnail_path`, `caption_path` tồn tại dưới `/shared/{project_id}/delivery/`; băm SHA-256 từng file, so `*_sha256`; lệch → `delivery_publish_failed` "File {path} khác SHA-256 trong delivery-manifest v{n}; không đăng.".
3. Dựng `PublishRequest` (title, description, tags, visibility, publish_at, thumbnail_path, channel_id, caption_path, caption_language) và gọi đúng `PublishVideoUseCase.publish` hiện có (OAuth, `MissingCredentialError` khi kênh không kết nối, `caption_status`).
4. Outbox: `{event_type:"delivery_published", publish_no, youtube_video_url, caption_status}` hoặc `{event_type:"delivery_publish_failed", publish_no, error_message}`. Thiếu `publish_no` → bỏ lệnh.

Lệnh `publish_video` cũ (saga publish, `POST /v1/sagas/publish`) **giữ nguyên**; publisher chọn handler theo `event_type` của envelope (`publish_video` hoặc thiếu → handler cũ).

Orchestrator `POST /internal/v1/projects/{project_id}/delivery-publish` → `202`; thiếu `publish_no`/`manifest_version`/`output_id`/`visibility` → `400`. Gửi lệnh ngoài saga (không đổi `projects.status`), chờ sự kiện rồi gọi route `result`; dead-letter hay sự kiện không ghi được → `result` với `failed`. Ghi thêm `YoutubeVideoURL`, `CaptionStatus` lên dự án khi `delivery_published` (để danh sách video hiện link) — đề xuất, design §Câu hỏi mở Q6.

## Route nội bộ

### visual-service

- `GET /internal/v1/visual/{project_id}/delivery-manifest`: tài liệu chốt mới nhất; `?version={n}`. `404` khi chưa chốt. Không có event.
- `GET /internal/v1/visual/{project_id}/delivery-manifest/release?version={n}&output={output_id}` (publisher gọi lúc đăng): kiểm lại **ngay lúc gọi** `FinalQCGate` (`409 final_qc_not_passed`), bản `n` là bản bàn giao mới nhất (`409 delivery_not_locked`), không có bản nháp với thay đổi chưa xuất (`409 delivery_unexported`), `output` có trong `platform_outputs` và `selected` (`404`). Đạt → `200 {manifest_version, output_id, video_path, video_sha256, thumbnail_path, thumbnail_sha256, caption_path, caption_sha256, caption_language, title, description, tags}` (đường dẫn tuyệt đối; `description` = `description_final`).
- `POST /internal/v1/visual/{project_id}/delivery/exports/{e}/result` (orchestrator gọi): `{status:"ready"|"failed", dir, files, checksums_path, zip, thumbnail, source_sha256, verified, error}` → `204`. Đường dẫn tuyệt đối dưới `/shared/{project_id}/delivery/`; lưu phần tương đối. Lượt không có → `404`; đã có kết quả hay `cancelled` → `409 export_finished` (orchestrator không thử lại). `ready` thiếu `dir` hay `files` → `400`; gói không trọn vẹn thì ghi `failed` (§Điều chặn xuất) và trả `204`. Gói trọn vẹn được ghi thành bản bàn giao; việc ghi đó lỗi thì trả lỗi (lượt xuất đã ghi `ready`, màn cho ghi tay).
- `POST /internal/v1/visual/{project_id}/delivery/publishes/{p}/result` (orchestrator gọi): `{status:"published"|"failed", youtube_video_url, caption_status, error}` → `204`; `404`; `409 publish_finished`. Lượt `cancelled` mà kết quả `published` về (đã tới publisher) → **vẫn ghi** `published` (video đã công khai, không giấu).

## Xoá dự án

- visual-service: xoá dòng `delivery_manifest_versions`, `delivery_exports`, `delivery_publishes`. Video đã đăng trên YouTube **không** bị xoá (ngoài app).
- video-assembly (chủ ghi `/shared/{project_id}/delivery/`): `purge_project_artifacts` xoá cả thư mục `delivery/` (kể cả `.e{e}.tmp/` còn sót).
- `docs/contracts/shared-artifacts.md` và `tests/contracts/test_shared_artifacts_contract.py` phải thêm dòng `/shared/{project_id}/delivery/v{n}/e{e}/…` (chủ ghi video-assembly, api-gateway phát) khi code (task code video-assembly; contract này không sửa file đó).

## Đăng khi chưa xuất

Quyết định: [ADR-0077](../../aidlc-docs/decisions/ADR-0077-step21-one-publish-screen-publish-exports-first.md) (thay mục 5 của ADR-0076). Bấm "Đăng" trên bản nháp là một lượt ghi duy nhất ở visual-service:

1. Lượt đăng `pending` với `awaits_export = true` gắn version của bản nháp được ghi; `publish_no` mới. Lượt xuất của bản nháp được bắt đầu nếu chưa có lượt nào đang chạy (`export_running` không chặn việc ghi lượt đăng chờ). Lệnh `publish_delivery` **chưa** gửi tới orchestrator.
2. Khi lượt xuất khoá được bản đó thành bản bàn giao (`POST …/exports/{e}/result` đạt), mọi lượt đăng `awaits_export` của version đó được gửi đúng một lần: cờ `awaits_export` được xoá nguyên tử trước khi gửi; orchestrator không nhận thì lượt ghi `failed` với `error` "Không gửi được lệnh đăng: …".
3. Lượt xuất không thành thì lượt chờ kết thúc, không gửi gì:
   - lượt xuất `failed` (kể cả "Gói không trọn vẹn: …") hoặc khoá bản lỗi: `failed`, `error` "Xuất gói lỗi: <lý do>";
   - lượt xuất bị huỷ (`POST …/exports/{e}/cancel`): `cancelled`, `error` "Đã huỷ lượt xuất gói nên không đăng";
   - lượt xuất không khoá được bản trong `DELIVERY_EXPORT_TIMEOUT`: `failed`, `error` "Xuất gói không xong trong thời hạn".
   - Việc xét lại diễn ra ở mỗi lần đọc `GET /` và mỗi lần đăng/xuất, nên lượt chờ không treo mãi.
4. Lượt chờ là lượt chưa xong: chặn lượt đăng mới (`publish_running`), tính vào `can_publish`. Huỷ lượt chờ không huỷ lượt xuất.

Trạng thái màn: `can_publish` đúng khi có bản nháp, cổng QC mở, không có điều chặn xuất, không có lượt xuất hay lượt đăng chưa xong; khi đó `needs_export = true` (đăng sẽ xuất trước). Không đăng được thì `publish_blocker` ghi lý do bằng tiếng Việt. Khi không có bản nháp, `needs_export = false` và luồng đăng bản chốt mới nhất không đổi.

## Bảng mã lỗi HTTP

| HTTP | `code` | Khi nào |
|---|---|---|
| `400` | — | thân hỏng; trường lạ; giá trị ngoài giới hạn; đường dẫn thumbnail ngoài dự án; `visibility`/`publish_at` sai; số phiên bản sai |
| `404` | — | câu, shot, lượt xuất, lượt đăng, phiên bản, nền tảng lạ; chưa chốt (nội bộ, xuất file) |
| `409` | `final_qc_not_passed` | `FinalQCGate` đóng (kèm `reason`) |
| `409` | `delivery_no_draft`, `delivery_draft_exists`, `delivery_not_locked`, `delivery_unexported`, `nothing_exported` | sai trạng thái bản nháp/bản bàn giao; đăng khi còn thay đổi chưa xuất; ghi bản bàn giao khi không có gói |
| `409` | `export_running`, `export_finished` | đang có lượt xuất; huỷ hay ghi kết quả cho lượt đã xong |
| `409` | `publish_running`, `publish_finished`, `publish_in_progress`, `republish_not_confirmed` | lượt đăng |
| `409` | `checks_failed` | đăng khi bản nháp còn điều chặn xuất (kèm `checks[]`); xuất trước khi đăng |
| `502` | — | orchestrator không nhận lệnh xuất hay lệnh đăng (lệnh đăng: lượt ghi `failed`, mục [§Đăng khi chưa xuất](#đăng-khi-chưa-xuất)) |
| `409` | `draft_changed` | bản nháp vừa được ghi ở request khác |
| `409` | `checks_failed` | xuất khi còn điều chặn xuất (kèm `checks[]`) |
| `502` | — | orchestrator hay authoring không trả lời; orchestrator trả cài đặt dự án lạ; orchestrator không nhận lệnh (lượt ghi `failed`) |
