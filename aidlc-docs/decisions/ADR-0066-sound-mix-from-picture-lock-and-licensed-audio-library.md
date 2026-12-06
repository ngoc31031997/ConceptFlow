# ADR-0066: Bước 19 mix tất định từ picture lock, stem lời dẫn và kho audio có giấy phép; video-assembly mix và đo, visual-service kiểm

## Status
Proposed (chờ Creator duyệt cùng design CR-144). Nguồn nhạc/hiệu ứng (chỉ kho audio Creator tải lên kèm `license_ref` và nguồn, app không tự tải nhạc ngoài) đã được Creator chốt trước.

## Date
2026-12-06

## Stage
Application Design (CR-144, bước 19 Âm thanh & mix)

## Context
Mẫu Creator (mục 20): input "bản dựng hình, voice-over, nhạc nền, hiệu ứng âm thanh"; công việc "làm sạch lời dẫn, cân bằng nhạc và voice-over, đồng bộ hiệu ứng, kiểm tra clipping và âm lượng"; output `final-mix.wav`, `video-with-final-audio.mp4`; hoàn thành khi "lời dẫn rõ, âm thanh đồng bộ và đáp ứng yêu cầu phát hành".

Theo ADR-0063, `sound-mix` thuộc visual-service (ADR-0060, không event); video-assembly chỉ thực thi và báo qua orchestrator (ADR-0061, ADR-0065). Bước 18 (ADR-0065) cho picture lock và stem `voiceover-v{n}.wav` (N1) cùng mốc từng câu `narration.lines`. Còn phải quyết:

1. Kho audio có giấy phép ở đâu, ai ghi file, đo file lúc tải lên bằng gì.
2. Ducking theo tín hiệu hay theo mốc câu đã biết.
3. "Lời rõ", clipping, loudness, đồng bộ kiểm bằng gì.
4. Mix có cần Creator nghe duyệt.

Đã kiểm: visual-service không mount `/shared` và không có ffmpeg; api-gateway mount `/shared`, đã là nơi ghi mọi file Creator tải lên (`thumbnail/`, `music/`, `channel-assets/`), đã có `clients/mediaProbe.js` gọi ffprobe, nhưng **image `node:20-alpine` không cài ffprobe** (container đang chạy: `ffprobe: not found`); video-assembly có ffmpeg, `LOUDNORM_FILTER` (−14 LUFS, TP −1,5), ducking `sidechaincompress`, và đo LUFS/peak ở `adapters/qc/ffmpeg_probe.py` với ngưỡng trong `QCThresholds`; topology RabbitMQ có sẵn `video_assembly.commands` và `orchestrator.events`.

## Options Considered

### Kho audio
- **K1: bảng `licensed_audio_assets` ở visual-service (dùng chung mọi dự án); api-gateway nhận multipart, đo bằng ffprobe, ghi `/shared/audio-library/{asset_id}/`.**
  - Strengths: giấy phép nằm cùng DB với tài liệu dùng nó (kiểm `SM-LICENSE`, credits bước 21 không gọi chéo); đúng khuôn upload hiện có (gateway ghi, file bị từ chối không chạm `/shared`); đo đồng bộ, Creator thấy lỗi ngay.
  - Trade-offs: phải thêm gói `ffmpeg` vào image api-gateway (image lớn hơn, chưa đo); upload qua hai service (dòng `uploading` khi đứt giữa chừng).
- **K2: như K1 nhưng đo bất đồng bộ ở video-assembly** (lệnh `probe_audio_asset` qua orchestrator).
  - Trade-offs: thêm một cặp lệnh/sự kiện và trạng thái `probing`; Creator chờ mới biết file hỏng; không đổi image gateway.
- **K3: video-assembly làm chủ kho** (bảng ở video-assembly-db).
  - Trade-offs: trái ADR-0063 (service thực thi giữ dữ liệu nghiệp vụ); visual-service phải gọi chéo để kiểm giấy phép; video-assembly không có HTTP.

### Ducking
- **D1: đường bao gain tính từ mốc câu `narration.lines` của edit-manifest, hạ đúng `ducking_db`.**
  - Strengths: tất định, đúng số Creator đặt, dựng lại ra cùng file; mốc câu đã biết chính xác (N1).
  - Trade-offs: không phản ứng với khoảng ngắt bên trong một câu.
- **D2: `sidechaincompress` như `assemble_video` hiện có.**
  - Trade-offs: mức hạ phụ thuộc tín hiệu, không khớp con số trên màn hình.

### Kiểm
- **C1: video-assembly mix rồi đo số thô (loudness, true peak, thời lượng, lệch tiếng-hình, loudness lời và nền trong từng cửa sổ câu từ hai stem); visual-service sinh mã `SM-*` từ số đo theo ngưỡng cấu hình.**
  - Strengths: "lời rõ" thành phép đo theo câu, không dùng AI hay tai giả; cùng cách CR-142 (đo thô ở service có công cụ, luật ở visual-service); ngưỡng đổi được không cần dựng lại.
  - Trade-offs: phải xuất thêm hai stem; ngưỡng chưa đo trên video thật.
- **C2: dùng lại `qc_rules.py` trong video-assembly.**
  - Trade-offs: luật nằm ở service thực thi; thông điệp và mức không theo khuôn máy kiểm bước 13–21.

### Duyệt bằng tai
- **R1: Creator phải duyệt đúng bản mix hiện tại (`approval.mix_no`) trước khi chốt**, như bước 18.
- **R2: chỉ máy kiểm.** Trade-offs: số đo không bắt được mọi lỗi nghe (nhạc lạc tông, hiệu ứng sai chỗ).

## Decision
1. **K1.** `licensed_audio_assets` ở visual-db, dùng chung mọi dự án, xoá mềm; file `/shared/audio-library/{asset_id}/source.{ext}` do api-gateway ghi sau khi ffprobe đạt; chỉ wav, mp3, flac; giới hạn kích thước và thời lượng là biến môi trường. File `usable` (có `license_ref`, nguồn, chưa hết hạn) mới chọn được làm track. Xoá bị chặn khi bản chốt nào dùng; bản nháp dùng thì phải xác nhận và track bị bỏ khỏi bản nháp. Lúc chốt, giấy phép được chụp vào tài liệu. Image api-gateway thêm `ffmpeg`.
2. **D1** cho ducking.
3. **C1**: máy kiểm `SM-*` ở visual-service; ngưỡng đề xuất (lời/nền 10 LU cảnh báo, 6 LU lỗi; true peak −1 dBTP do Creator đặt; loudness −14 ± 1,5 LU; lệch tiếng-hình 0,02 s; thời lượng một khung) là biến môi trường `SOUND_MIX_*`, **chưa đo**. Thiếu số đo không bao giờ coi là đạt.
4. **R1.**
5. Mix: visual-service tính kế hoạch → orchestrator `POST /internal/v1/projects/{id}/sound-mix` → video-assembly `mix_audio` (queue có sẵn) → `audio_mixed` / `audio_mix_failed` → visual-service `…/sound/mixes/{m}/result`. Mỗi lần mix một thư mục `/shared/{id}/sound/v{n}/m{m}/` (`final-mix.wav`, `video-with-final-audio.mp4` chép nguyên luồng hình của picture lock, `stems/`, `mix-project/mix.json`), không ghi đè; chốt không chép file. Bảng `sound_mix_versions` (track nằm trong `doc`, không bảng con vì kết quả mix về cho cả bản), nhật ký `sound_mixes`; không event, không outbox của tài liệu. `mix_audio` bị bỏ do lệnh huỷ saga phải phát `audio_mix_failed`.

## Rationale
Giấy phép là điều kiện chốt và là nguồn của credits bước 21; để nó cạnh tài liệu dùng nó bỏ được đọc chéo, đúng hướng ADR-0063. Đo file ngay lúc tải lên theo đúng khuôn upload đang có của gateway cho Creator phản hồi tức thì và giữ file hỏng khỏi `/shared`. Mốc câu đã chính xác nhờ N1, nên ducking và luật lời rõ tính theo câu là tất định và giải thích được bằng số. Tách đo (video-assembly) khỏi luật (visual-service) giống bước 17 và để ngưỡng siết dần sau khi đo mà không đổi service thực thi.

## Consequences
- **Positive**: mix tất định, dựng lại ra cùng file; mỗi track truy được về file kho và giấy phép đã chụp; "lời rõ" có bằng chứng theo từng câu; không đổi topology RabbitMQ; hình của picture lock không bị mã hoá lại.
- **Negative / Accepted Trade-offs**: image api-gateway lớn thêm vì ffmpeg; ngưỡng chưa đo có thể báo động giả lúc đầu; ducking không theo khoảng ngắt trong câu; mỗi lần mix giữ một bộ file tới khi xoá dự án; "Huỷ mix" ở v1 chỉ bỏ kết quả; kho dùng chung nên xoá một file có thể bỏ track ở bản nháp của dự án khác (có xác nhận); sổ quyền sử dụng asset hình (ngoài audio) chưa có.
- **Follow-ups**: thêm `/shared/audio-library/` (api-gateway) và `/shared/{id}/sound/` (video-assembly) vào `docs/contracts/shared-artifacts.md` + test hợp đồng khi code; thêm `sound/` vào `purge_project_artifacts`; đo ngưỡng trên vài video thật rồi chốt mặc định; kiểm lại upload intro/outro của `channel-assets` (đang gọi ffprobe trong gateway không có ffprobe).

## Related
- Contract: `docs/contracts/sound-mix-v1.md`.
- Design: `aidlc-docs/construction/plans/cr-144-sound-mix-design.md`.
- ADR-0060, ADR-0061, ADR-0063, ADR-0064, ADR-0065.
