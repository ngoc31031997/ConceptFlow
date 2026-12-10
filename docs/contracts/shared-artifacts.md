# Hợp đồng volume `shared_artifacts`

Nguồn sự thật cho cây thư mục và **service nào ghi thư mục nào** (CR-040 FR114).
Mỗi service vẫn giữ helper đường dẫn riêng trong `adapters/storage/artifact_paths.py`;
`tests/contracts/test_shared_artifacts_contract.py` kiểm tra các helper đó khớp với tài liệu này.

Mount tại `/shared` (`/shared:ro` với publisher).

## Cây thư mục

| Đường dẫn | Chủ ghi | Ghi chú |
|---|---|---|
| `/shared/{project_id}/audio/{scene}_{voice}_{hash}.wav` | tts | |
| `/shared/{project_id}/audio/{line}_{cache_key}.wav` | tts | giọng từng câu của kịch bản (`b1-2` là câu `b1.2`, dấu chấm đổi thành gạch ngang); `cache_key` là 12 ký tự đầu của sha256 (giọng, chữ), nên cùng chữ và giọng thì dùng lại file; api-gateway phát qua `/v1/projects/{id}/audio/{file}` |
| `/shared/{project_id}/video/rendered.mp4` | rendering | video câm |
| `/shared/{project_id}/video/timing.json` | rendering | sidecar thời gian |
| `/shared/{project_id}/video/final.mp4` | video-assembly | |
| `/shared/{project_id}/video/final.srt` | video-assembly | |
| `/shared/{project_id}/asset-production/v{n}/{asset_id}.tsx`, `.png` | rendering | bộ file chốt của bước Sản xuất hình; ghi trọn vào thư mục tạm rồi đổi tên; xoá cùng project (`DELETE /internal/v1/projects/{id}/storyboard`) |
| `/shared/{project_id}/animation/v{n}/shots/{shot_id}_v{k}.mp4`, `.png`, `.json` | rendering | bản render một shot của bước Sản xuất animation (video, khung cuối, payload nguồn); không ghi đè file đã có; xoá cùng project (`DELETE /internal/v1/projects/{id}/storyboard`); đường dẫn trả về visual-service qua orchestrator ([`animation-production-v1.md`](animation-production-v1.md)) |
| `/shared/{project_id}/edit/v{n}/b{b}/picture-lock-v{n}.mp4`, `voiceover-v{n}.wav`, `edit-project/timeline.json` | video-assembly | một bản dựng picture lock của bước Dựng & compositing (`v{n}` = phiên bản edit-manifest, `b{b}` = số bản dựng); lệnh `assemble_picture_lock`; ghi trọn vào thư mục tạm cạnh `b{b}/` rồi đổi tên, không ghi đè thư mục đã có; giữ tới khi xoá dự án (`purge_project_artifacts` xoá cả `edit/`); api-gateway phát qua `/v1/projects/{id}/edit/v{n}/b{b}/{file}` ([`edit-manifest-v1.md`](edit-manifest-v1.md)) |
| `/shared/{project_id}/sound/v{n}/m{m}/final-mix.wav`, `video-with-final-audio.mp4`, `stems/voiceover.wav`, `stems/bed.wav`, `mix-project/mix.json` | video-assembly | một bản mix của bước Âm thanh & mix (`v{n}` = phiên bản sound-mix, `m{m}` = số bản mix); lệnh `mix_audio`; ghi trọn vào thư mục tạm cạnh `m{m}/` rồi đổi tên, không ghi đè thư mục đã có; giữ tới khi xoá dự án (`purge_project_artifacts` xoá cả `sound/`); api-gateway phát qua `/v1/projects/{id}/sound/v{n}/m{m}/{file}` ([`sound-mix-v1.md`](sound-mix-v1.md)) |
| `/shared/{project_id}/delivery/v{n}/e{e}/final-video.mp4`, `subtitles/{language}.srt`, `publishing/…`, `archive/…`, `checksums.sha256`, `{project_id}-delivery-v{n}.zip` | video-assembly | một lượt xuất gói bàn giao của bước Xuất & bàn giao (`v{n}` = phiên bản delivery-manifest, `e{e}` = số lượt xuất); lệnh `export_package`; master và file lưu trữ là hard link tới file nguồn (không được thì chép), không mã lại; ghi trọn vào thư mục tạm `.e{e}.tmp/` cạnh `e{e}/` rồi đổi tên, không ghi đè thư mục đã có; giữ tới khi xoá dự án (`purge_project_artifacts` xoá cả `delivery/`, kể cả thư mục tạm còn sót); api-gateway phát qua `/v1/projects/{id}/delivery/v{n}/e{e}/{path}` ([`delivery-manifest-v1.md`](delivery-manifest-v1.md)) |
| `/shared/audio-library/{asset_id}/source.{ext}` | api-gateway | kho audio có giấy phép dùng chung mọi dự án (`wav`, `mp3`, `flac`); không thuộc project nào nên xoá project không đụng tới; ghi file tạm rồi đổi tên; chỉ xoá qua `DELETE /v1/audio-library/{asset_id}`; api-gateway phát qua `/v1/audio-library/{asset_id}/file`; video-assembly chỉ đọc ([`sound-mix-v1.md`](sound-mix-v1.md)) |
| `/shared/{project_id}/thumbnail/` | api-gateway | upload của Creator |
| `/shared/{project_id}/music/` | api-gateway | upload của Creator |
| `/shared/channel-assets/{kind}/{quality}/normalized.mp4`, `with_music_v{n}.mp4` | video-assembly | không thuộc project nào |
| `/shared/channel-assets/{kind}/…` (file upload gốc) | api-gateway | không thuộc project nào |
| `/shared/illustrations/{id}/v{version}.png`, `v{version}.gif` | rendering | ảnh xem trước của một hình trong thư viện hình minh hoạ (`illustrations.id`); chỉ giữ phiên bản hiện tại, ghi file tạm rồi đổi tên; xoá hình thì xoá cả thư mục; api-gateway phát qua `GET /v1/illustrations/{id}/preview.png|.gif` ([`illustration-library-v1.md`](illustration-library-v1.md)) |
| `/shared/stills/{hash}.png` | rendering | ảnh mẫu của ngôn ngữ hình, tên theo hash nội dung; `POST /v1/stills/prune` dọn ảnh không còn ai trỏ tới; api-gateway phát qua `/v1/stills/{file}` |

Publisher chỉ đọc.

## Xoá project

Không service nào được xoá thư mục của service khác, và không ai xoá cả `/shared/{project_id}`.
Orchestrator điều phối saga xoá (`DELETE /v1/projects/{id}` → 202):

1. Từ chối 409 nếu project có bước đang chạy (`IsInFlight`); nếu không, đặt `deleting`.
2. Gửi `purge_project_artifacts` tới `tts`, `rendering`, `video_assembly`. Mỗi service chỉ xoá các đường dẫn
   **của mình** trong bảng trên (rồi `rmdir` thư mục cha nếu đã rỗng), rồi trả `artifacts_purged`
   (hoặc `purge_failed`). Lệnh idempotent.
3. api-gateway xoá `thumbnail/` và `music/` của chính nó khi nhận 202.
4. Khi cả ba service đã trả `artifacts_purged`, orchestrator xoá dòng project. Nếu một service lỗi,
   project ở lại `deleting`; gọi DELETE lần nữa để phát lại lệnh.

Lý do thứ tự: không có bước nào chạy khi project đã `deleting`, nên không có worker nào có thể
ghi lại file sau khi dọn.
