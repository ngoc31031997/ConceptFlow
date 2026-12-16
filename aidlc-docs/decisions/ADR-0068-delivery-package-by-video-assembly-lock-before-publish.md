# ADR-0068: Bước 21 Xuất & bàn giao: video-assembly ghi gói từ video QC đúng byte; chốt manifest trước, publisher chỉ đăng bản chốt và tự kiểm SHA-256

## Status
Proposed (chờ Creator duyệt cùng design CR-146). Hai điều đã được Creator chốt trước: visual-service làm chủ mọi tài liệu bước 16–21 (ADR-0063, ADR-0060); bước 21 chỉ mở khi final-qc là `pass`/`pass_with_notes` (ADR-0067). Sổ quyền sử dụng asset hình chưa làm; chỉ credits và giấy phép audio. Phần máy kiểm, duyệt metadata, chốt tay và mở khoá được thay bởi [ADR-0076](ADR-0076-delivery-publish-only-export-is-the-lock.md).

## Date
2026-12-06

## Stage
Application Design (CR-146, bước 21 Xuất & bàn giao)

## Context
Mẫu Creator (mục 22): input "video đã qua QC, yêu cầu kỹ thuật, danh sách file bàn giao"; output `delivery-manifest.md` với khối `Final master` (`final-video.mp4`), `Captions` (`subtitles/vi-VN.srt`), `Publishing` (`thumbnail.png`, `video-description.md`, `credits.md`), `Archive` (`edit-project/`, `audio/`, `assets/`, `script-final.md`, `final-qc-report.md`), `Release status: Approved after final QC.`; hoàn thành khi "file xuất mở/phát được, thông số đúng và gói bàn giao đầy đủ". Plan thêm: bản theo nền tảng, checksum SHA-256, gói archive, metadata đã duyệt, credits kèm giấy phép audio; publisher đọc bản chốt manifest; chặn khi final-qc chưa đạt.

Đã kiểm trong code:

- **visual-service không mount `/shared`, không có ffmpeg; video-assembly không có HTTP** (chỉ consumer RabbitMQ), có ffmpeg, đã ghi thumbnail (`_write_thumbnail_candidate`: khung 25 %, 1280×720) và SRT (`srt_file.py`). Dispatcher của video-assembly bỏ âm thầm lệnh của dự án có lệnh huỷ saga (`REGISTRY.is_cancelled`).
- **Publisher hôm nay không đọc gì**: orchestrator dựng payload `publish_video` (đường dẫn, tiêu đề, mô tả, tag, thumbnail, phụ đề) từ `domain.Project`, chỉ khi `projects.status = ready_to_publish` (do saga `assemble_video` cũ đặt). Publisher kiểm file tồn tại rồi đăng bằng OAuth hai tầng (ADR-0026); không có registry huỷ; không có thư viện HTTP client.
- `infra/rabbitmq/definitions.json` đã có `commands.direct` → `video_assembly.commands`, `publisher.commands`; sự kiện về `orchestrator.events`; DLQ đủ.
- Web-gui: `/projects/:id/result`, `/projects/:id/publish` hiện chuyển hướng (`CurrentStepRedirect`); `ResultPage.tsx`, `PublishPage.tsx` không còn được route.
- `video_formats` không có thông số nền tảng; publisher chỉ đăng YouTube; bước 16 chỉ dựng 16:9 `long`.

## Options Considered

### Ai ghi gói
- **W1: video-assembly qua lệnh `export_package` (visual-service → orchestrator → video-assembly → sự kiện → visual-service)**; visual-service dựng nội dung chữ và kế hoạch, video-assembly link/chép, cắt thumbnail, băm, zip, đổi tên thư mục nguyên tử.
  - Strengths: đúng khuôn ADR-0061/0065/0066/0067; service có ffmpeg và quyền ghi `/shared` làm việc file; chữ dựng một nơi nên `export_hash` tính trên đúng nội dung ghi.
  - Trade-offs: thêm lệnh ngoài saga; xuất vài GB giữ consumer video-assembly vài phút.
- **W2: api-gateway ghi gói** (đã mount `/shared`, đã ghi upload). Trade-offs: không có ffmpeg trong image (CR-144 đã phải thêm cho ffprobe); băm/zip vài GB trong tiến trình Node phục vụ HTTP.
- **W3: visual-service mount `/shared`.** Trade-offs: phá ranh giới đã chọn ở ADR-0063 (visual-service chỉ giữ tài liệu).

### Master và bản theo nền tảng
- **M1: master = cùng byte video QC (hard link, fallback chép); `youtube` trỏ cùng file; không mã lại ở v1.**
  - Strengths: phát hành đúng file QC bước 20 đã đo; không tốn đĩa cho master.
  - Trade-offs: chưa có bản dọc hay nền tảng khác.
- **M2: mã lại theo từng nền tảng (YouTube 1080p, Shorts 9:16) như mockup.** Trade-offs: file phát hành không phải file QC đo; cắt dọc 16:9 làm mất nội dung ngoài khung an toàn mà không bước nào kiểm.

### Thứ tự chốt và đăng
- **O1: chốt manifest trước, chỉ đăng bản chốt.** Strengths: thứ đã đăng có hồ sơ bất biến; bên đăng có băm cố định để kiểm. Trade-offs: thêm một bấm "Chốt" trước "Đăng".
- **O2: đăng trước, chốt sau (thứ tự mockup).** Trade-offs: bản nháp có thể đổi sau khi đăng; video công khai không rút lại được mà hồ sơ không nói đúng nó.

### Publisher lấy input
- **P1: lệnh `publish_delivery` chỉ mang `{publish_no, manifest_version, output_id, channel_id, visibility, publish_at}`; publisher gọi `GET /internal/v1/visual/{id}/delivery-manifest/release`, visual-service kiểm lại `FinalQCGate`, bản chốt mới nhất, platform-spec, giấy phép ngay lúc gọi; publisher băm file so với manifest rồi gọi `PublishVideoUseCase` hiện có.**
  - Strengths: đúng yêu cầu "publisher đọc bản chốt"; kiểm ở chỗ cuối cùng trước khi tải lên; không đụng saga cũ.
  - Trade-offs: publisher thêm phụ thuộc HTTP vào visual-service và client HTTP.
- **P2: orchestrator đọc manifest và nhét đường dẫn/chữ vào payload như `publish_video`.** Trade-offs: bên đăng tin payload; QC mở lại hay giấy phép hết hạn giữa lúc gửi và lúc đăng không bị bắt.
- **P3: dùng lại saga publish cũ.** Trade-offs: cần `ready_to_publish` của luồng cũ; đổi `projects.status` làm `FlowStateFor` ánh xạ sai bước.

### AI
- **A1: không AI ở bước 21**; phụ đề từ lời dẫn edit-manifest + chữ kịch bản, credits từ ảnh chụp giấy phép sound-mix, metadata mặc định từ kịch bản, Creator sửa và duyệt.
- **A2: dùng lại `suggest-metadata` cũ.** Trade-offs: đọc `script_content` của luồng cũ, không theo mẫu chạy AI một nút có xem trước.

## Decision
1. **W1.** Lệnh `export_package` ngoài saga; thư mục mới `delivery/v{n}/e{e}/` mỗi lượt, ghi vào thư mục tạm rồi đổi tên; kiểm đường dẫn nằm trong dự án (hoặc kho audio), thư mục chưa tồn tại, đủ đĩa; SHA-256 tính và đọc lại; `checksums.sha256` theo định dạng `sha256sum`; zip `ZIP_STORED`/ZIP64 tuỳ chọn. Lệnh bị bỏ do huỷ saga phải phát `package_export_failed`.
2. **M1.** Một mục nền tảng `youtube` (`transform: none`) ở v1; `transform` khác cần luật đo riêng khi thêm.
3. **O1.** Đăng chỉ từ bản chốt mới nhất; đăng lại sau `published` cần xác nhận; mở khoá luôn được khi không có lượt đăng đang chạy; lịch sử đăng (`delivery_publishes`) không bao giờ xoá theo mở khoá.
4. **P1.** Lệnh `publish_delivery`, sự kiện `delivery_published`/`delivery_publish_failed`, không đổi `projects.status`; `publish_video` cũ giữ nguyên, publisher chọn handler theo `event_type`.
5. **A1.** Không prompt AI ở CR-146.
6. Cổng vào: `FinalQCGate` ở mọi route ghi, route đăng và route `release` (`409 final_qc_not_passed`); bước 21 tự so platform-spec với bản QC đã chụp (`DL-SPEC-STALE`) và kiểm hạn giấy phép lúc xuất, chốt, đăng.
7. Lưu trữ: `delivery_manifest_versions` (ADR-0060), nhật ký `delivery_exports`, `delivery_publishes`; không event, không outbox của tài liệu. JSON giữ khối của mẫu Creator (`final_master`, `captions`, `publishing`, `archive`, `release_status`), đường dẫn trỏ file thật; xuất thêm `delivery-manifest.md` đúng khuôn mẫu.
8. Web-gui: một trang bước 21 dùng lại component (`VideoPlayer`, `YoutubeChannels`, `ThumbnailUpload`); không route lại `ResultPage`/`PublishPage`.

## Rationale
Điều mẫu Creator đòi ("thông số đúng") chỉ được bảo đảm nếu file phát hành là file QC đã đo, nên master là cùng byte và không có mã lại ở v1. Gói được ghi ở service đã có ffmpeg và quyền ghi `/shared`, qua cùng khuôn lệnh của bốn bước trước, nên không thêm kiểu thực thi mới. Đăng là việc không rút lại được, nên nó phải đi sau một hồ sơ bất biến và bên đăng phải tự kiểm hồ sơ đó ngay trước khi tải lên: QC có thể mở lại, giấy phép có thể hết hạn giữa lúc bấm và lúc lệnh tới. Không có AI vì mọi phần chữ dựng tất định được từ tài liệu đã chốt, và gợi ý AI đúng mẫu là việc riêng.

## Consequences
- **Positive**: gói kiểm được bằng `sha256sum -c`; thứ đã đăng truy về đúng bản manifest, QC, giấy phép; bước 21 chặn ở server cả khi xuất lẫn khi đăng; luồng publish cũ và OAuth không đổi; không đổi topology RabbitMQ.
- **Negative / Accepted Trade-offs**: thêm hai lệnh ngoài saga (lệnh thứ sáu, bảy sau `assemble_animatic`, `render_shot`, `assemble_picture_lock`, `mix_audio`, `measure_final_video`); zip nhân đôi kích thước gói (ước 1–2 GB cho video 9 phút, chưa đo) và lượt cũ giữ lại; xuất lớn chiếm consumer video-assembly vài phút; publisher phụ thuộc HTTP vào visual-service; không có Shorts hay nền tảng khác; giới hạn YouTube (tiêu đề, mô tả, tag, thumbnail) dùng con số thường nêu, chưa xác minh từ tài liệu chính thức; luồng `POST /v1/sagas/publish` cũ vẫn tồn tại cho dự án `ready_to_publish`.
- **Follow-ups**: `export_package` vào danh sách lệnh ngoài saga không bị bỏ âm thầm; `purge_project_artifacts` của video-assembly xoá `delivery/` và `shared-artifacts.md` + test hợp đồng thêm dòng `delivery/`; test ghim khoá `ContentLanguage` của `GET /internal/v1/projects/{id}`; đo kích thước/thời gian xuất trên video thật rồi đặt lại `DELIVERY_*`; quyết định dọn lượt xuất cũ, Shorts, gợi ý AI metadata, chặn saga publish cũ cho dự án 21 bước; thêm ADR-0068 vào `aidlc-docs/decisions/README.md` khi code.

## Related
- Contract: `docs/contracts/delivery-manifest-v1.md`.
- Design: `aidlc-docs/construction/plans/cr-146-delivery-design.md`.
- ADR-0026, ADR-0060, ADR-0061, ADR-0063, ADR-0065, ADR-0066, ADR-0067.
