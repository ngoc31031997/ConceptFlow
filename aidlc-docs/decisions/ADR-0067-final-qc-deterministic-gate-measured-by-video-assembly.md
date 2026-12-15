# ADR-0067: Bước 20 QC cuối: danh mục cố định và gate tất định ở visual-service; video-assembly đo video cuối qua lệnh; AI chỉ gợi ý đối chiếu nội dung

## Status
Proposed (chờ Creator duyệt cùng design CR-145). Hai điều đã được Creator chốt trước: AI chỉ gợi ý, không tick hộ và không đọc ảnh (chỉ chữ/JSON); sổ quyền sử dụng asset hình chưa làm ở CR này, chỉ kiểm giấy phép audio của bước 19. Mục 4 (gate tất định G1) được thay bởi ADR-0073: máy chỉ đề xuất, Creator quyết định gate.

## Date
2026-12-06

## Stage
Application Design (CR-145, bước 20 QC cuối)

## Context
Mẫu Creator (mục 21): input "video hình + tiếng hoàn chỉnh, creative brief, QC checklist"; output `final-qc-report.md` gồm bốn nhóm `Content`, `Picture`, `Audio`, `Technical` với `[x]`/`[ ]` và dòng `Decision` ("HOLD cho đến khi hoàn tất các mục chưa đánh dấu"); hoàn thành khi "tất cả mục bắt buộc đều đạt và lỗi đã được sửa, xác nhận". Plan yêu cầu gate `pass` / `pass_with_notes` / `fail`, và bước 21 chỉ mở khi gate là `pass` hoặc `pass_with_notes`.

Theo ADR-0063, `final-qc` thuộc visual-service (ADR-0060, không event). Đã kiểm trong code:

- **video-assembly không có HTTP** (không có server web trong service); mọi việc của nó đi qua lệnh RabbitMQ. Nó có `adapters/qc/ffmpeg_probe.py` (LUFS, peak, độ phân giải, fps, pix_fmt, +faststart) và `domain/qc_rules.py` (luật + `QCThresholds`, bảng `QUALITY_FRAME_SIZE`/`QUALITY_FRAME_RATE`). visual-service không mount `/shared`, không có ffmpeg.
- **`video_formats` của orchestrator chỉ có `name`, `min_seconds`, `max_seconds`, `beats`** (hình dạng nội dung của video), không có độ phân giải, fps hay bitrate. Độ phân giải và fps đến từ `RenderQuality` của dự án. Hai route nội bộ đã có: `GET /internal/v1/projects/{id}` (trả `domain.Project` không có thẻ `json`, nên khoá là `RenderQuality`, `VideoFormatID`, `VideoFormatVersion`, `VideoOutputMode`) và `GET /internal/v1/formats/{format_id}?version=` (`min_seconds`, `max_seconds`).
- Bản chốt sound-mix có `video_with_final_audio_path`, ảnh chụp giấy phép từng track và số đo lúc mix (đo trên `final-mix.wav`, chưa đo luồng aac trong mp4, chưa có codec, khung đen).
- Research-dossier, creative brief, câu hỏi trung tâm (`story.question`) và lời đọc (kèm mã dữ kiện từng câu) nằm trong kịch bản chốt mà visual-service đã đọc qua `GET /internal/v1/authoring/{id}/script-versions/latest`.
- Web-gui mở từng bước theo bước trước đã chốt (`screenStatus` trong `utils/flow.ts`, đọc ở `ProjectFlowContext`); bước 15–21 còn bị khoá theo bước 14 (`closedByPreproductionGate`).

## Options Considered

### Đo video cuối
- **M1: lệnh `measure_final_video` visual-service → orchestrator → video-assembly → sự kiện → orchestrator → visual-service**, số đo thô, luật ở visual-service.
  - Strengths: đúng khuôn ADR-0061/0065/0066; đo đúng file sẽ xuất (kể cả luồng aac); dùng lại `ffmpeg_probe.py`; video dài vài phút không bị timeout HTTP.
  - Trade-offs: thêm một cặp lệnh/sự kiện ngoài saga và trạng thái đang đo; Creator chờ (đề xuất tối đa 15 phút, chưa đo).
- **M2: gọi đồng bộ route đo của rendering (`/animation/measure`, CR-142).**
  - Trade-offs: rendering là miền shot, không phải video cuối; đo cả video 7–9 phút (giải mã để tìm khung đen) trong một request HTTP dễ quá thời gian chờ; plan đặt việc đo ở video-assembly.
- **M3: chỉ dùng số đo của sound-mix và edit-manifest.**
  - Trade-offs: thiếu codec, pix_fmt, +faststart, khung đen; true peak đo trên wav chứ không trên aac thật; QC không đo chính file phát hành.

### Nơi đặt luật
- **L1: luật `FQ-*` viết trong domain Go của visual-service, `qc_rules.py` chỉ góp giá trị mặc định và dung sai** (như CR-142, CR-144).
- **L2: video-assembly chạy `qc_rules.evaluate_all` và trả phán quyết.**
  - Trade-offs: luật ở service thực thi; mức và thông điệp không theo khuôn máy kiểm bước 13–21; `qc_rules` im lặng khi thiếu số đo, trái luật "thiếu số đo không bao giờ là đạt".

### Platform-spec
- **P1: visual-service dựng platform-spec từ hai route có sẵn của orchestrator** (`RenderQuality` → kích thước/fps theo bảng có sẵn; `VideoFormatID/Version` → khoảng thời lượng) cộng thông số cố định của đường dựng (h264, yuv420p, aac 48 kHz, mp4 +faststart) và ngưỡng âm thanh là biến môi trường.
  - Strengths: không thêm route ở orchestrator; cùng nguồn với `render_settings` bước 16.
  - Trade-offs: phụ thuộc khoá JSON viết hoa kiểu Go của `domain.Project` (đổi tên field là gãy bên đọc mà không báo).
- **P2: route mới `GET /internal/v1/projects/{id}/platform-spec`** trả object snake_case.
  - Trade-offs: thêm code orchestrator mà không thêm dữ liệu (bitrate, loudness theo nền tảng không có ở đâu); có thể làm khi có trường nền tảng thật.

### Gate
- **G1: máy tính gate theo luật cố định; Creator chỉ xác nhận khi chốt** (`POST /lock {gate}` phải bằng gate máy tính). `pass_with_notes` chỉ khi mọi lỗi còn lại là `minor` đã được chấp nhận kèm ghi chú.
- **G2: Creator tự chọn gate** (radio tự do).
  - Trade-offs: chọn "Đạt" khi còn lỗi mở là được; gate không còn ý nghĩa chặn.

### Chặn bước 21
- **B1: một hàm `FinalQCGate` trong domain visual-service** (bản chốt mới nhất `pass`/`pass_with_notes`, không có bản nháp mở khoá, sound-mix và chuỗi không có bản chốt mới hơn) dùng cho `can_continue` (web-gui khoá thanh bước) và cổng vào của bước 21 ở server.
- **B2: chỉ khoá ở web-gui.** Trade-offs: gọi thẳng API vẫn xuất được video chưa qua QC.

## Decision
1. **M1 + L1.** video-assembly đo bằng `ffprobe`/`ffmpeg` (thông số luồng hình và tiếng, `ebur128=peak=true`, `blackdetect`), dùng lại `adapters/qc/ffmpeg_probe.py`, trả số thô, không ghi file; luật `FQ-*` ở visual-service; thiếu số đo là `pending`/lỗi, không bao giờ là đạt. Lệnh bị bỏ do huỷ saga phải phát `final_video_measure_failed`.
2. **P1.** Không thêm route platform-spec ở orchestrator; bitrate chỉ đo để hiển thị.
3. **Danh mục cố định 15 mục** (theo dòng của mẫu Creator, cộng mục mockup và `A-05` âm thanh khớp hình): mục máy (`C-03`, `P-01`, `A-02`–`A-05`, `T-01`–`T-04`) không tick được; mục `ai` (`C-01`, `C-02`) và `creator` (`P-02`, `P-03`, `A-01`) do Creator tick. `T-04` (thời lượng theo định dạng) không bắt buộc.
4. **G1.** Thứ tự luật gate: input/đo chưa hợp lệ → `hold`; còn issue `open` hoặc mục `fail` chưa ghi vấn đề → `fail`; còn mục bắt buộc chưa xong → `hold`; có issue `accepted` → `pass_with_notes`; còn lại `pass`. Chỉ `minor` được chấp nhận kèm ghi chú (bắt buộc). Chỉ chốt được `pass` và `pass_with_notes`. `hold` là dòng "HOLD" của mẫu, chỉ ở bản nháp.
5. **B1.** Mở khoá QC đã chốt thì bước 21 khoá lại tới lần chốt sau (khác bước 13–19, nơi bước sau vẫn dùng bản chốt cũ), vì QC là cổng phát hành.
6. AI vai `final_qc_content`, kênh `visual_final_qc`, một lượt cho cả video, chỉ nhận chữ/JSON (câu hỏi trung tâm, câu trả lời cốt lõi, mục tiêu học tập, lời đọc kèm mã dữ kiện, dữ kiện đang giữ); trả gợi ý `match`/`check`/`unsupported` cho từng claim và `answered`/`partial`/`not_answered` cho câu hỏi trung tâm; áp dụng không đổi kết quả mục nào.
7. Lưu trữ: `final_qc_versions` (ADR-0060), nhật ký `final_qc_measures`; không event, không outbox của tài liệu. Xuất `final-qc.json` và `final-qc-report.md` đúng khuôn mẫu.

## Rationale
Đo chính file sẽ xuất là điều duy nhất bảo đảm "thông số đúng nền tảng"; số đo của bước 19 lấy trên wav, chưa qua mã hoá aac. Đặt đo ở service đã có ffmpeg và đi qua lệnh như ba bước trước giữ một khuôn thực thi và tránh request HTTP dài. Luật và ngưỡng ở visual-service để siết dần mà không đổi service thực thi, và để mọi bước 13–21 báo lỗi cùng một kiểu. Gate tất định giữ đúng câu "hoàn thành khi tất cả mục bắt buộc đều đạt và lỗi đã được sửa, xác nhận" của mẫu: Creator quyết từng mục và từng lỗi, còn kết luận suy ra từ đó, nên không thể "Đạt" khi còn lỗi mở. Platform-spec lấy từ dữ liệu dự án đang có thay vì bịa một bảng nền tảng mà hệ thống chưa có nguồn.

## Consequences
- **Positive**: QC cuối có bằng chứng đo trên file phát hành; gate giải thích được bằng danh sách mục và lỗi; bước 21 bị chặn cả ở giao diện lẫn server; `final-qc-report.md` đúng khuôn mẫu Creator để đưa vào gói bàn giao; không đổi topology RabbitMQ.
- **Negative / Accepted Trade-offs**: thêm lệnh ngoài saga thứ năm (sau `assemble_animatic`, `render_shot`, `assemble_picture_lock`, `mix_audio`); ngưỡng (−14 LUFS ± 1,5 LU, −1 dBTP, khung đen 0,1 s, lệch tiếng-hình 0,02 s) chưa đo trên video thật và có thể báo động giả, nhất là khung đen ở cảnh vũ trụ tối (Creator chấp nhận kèm ghi chú); platform-spec phụ thuộc khoá JSON viết hoa của `domain.Project`; không có bitrate hay loudness theo từng nền tảng; sổ quyền asset hình chưa có (`FQ-RIGHTS-NOT-COVERED` luôn báo); AI một lượt cho cả kịch bản có thể dài với video 8–9 phút.
- **Follow-ups**: test ở orchestrator ghim các khoá JSON mà visual-service đọc từ `GET /internal/v1/projects/{id}` (và kiểm lại contract CR-141 đang ghi `render_quality` chữ thường); loại `measure_final_video` khỏi phép bỏ lệnh khi huỷ saga (chung với các lệnh ngoài saga khác); đo ngưỡng trên vài video thật; thêm trường nền tảng (YouTube/khác, loudness, bitrate) vào cài đặt dự án nếu Creator cần; CR-146 gọi `FinalQCGate` ở cổng vào và đưa `final-qc-report.md` vào gói lưu trữ; thêm ADR-0067 vào `aidlc-docs/decisions/README.md` khi code.

## Related
- Contract: `docs/contracts/final-qc-v1.md`.
- Design: `aidlc-docs/construction/plans/cr-145-final-qc-design.md`.
- ADR-0060, ADR-0061, ADR-0063, ADR-0064, ADR-0065, ADR-0066.
