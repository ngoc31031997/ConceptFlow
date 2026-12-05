# ADR-0061: Animatic là file mp4 do video-assembly dựng, giọng tạm dùng giọng từng câu của bước 6

## Status
Proposed (chờ Creator duyệt cùng design CR-139). Thay phần animatic (AD-5) của [ADR-0039](ADR-0039-shared-still-api-and-browser-animatic.md); phần API ảnh tĩnh chung của ADR-0039 giữ nguyên.

## Date
2026-12-05

## Stage
Application Design (CR-139)

## Context
ADR-0039 chọn phát animatic trong trình duyệt, không dựng file video, vì animatic khi đó chỉ để chốt nhịp và bị sửa nhiều lần. Luồng 21 bước (ADR-0059) đặt bước 14 "Animatic & duyệt tiền kỳ" là cổng duyệt cả gói tiền kỳ: output `animatic-review.json` phải trỏ một file animatic thật (`animatic_path`) để tải, xem lại và giữ cùng bản chốt. Mockup đã chốt 05/12 hiện `animatic-v1.mp4`. Bước 14 cũng cần giọng đọc tạm; bước 6 đã có giọng từng câu qua orchestrator và tts (ADR-0040).

## Options Considered
### Option A: video-assembly dựng mp4 từ khung tĩnh + file giọng từng câu
- What it is: visual-service (chủ bước 14) tính kế hoạch dựng; orchestrator chuyển lệnh `assemble_animatic` ngoài saga; video-assembly dùng ffmpeg ghép khung, chuyển cảnh và giọng.
- Strengths: file thật, khớp mockup và output; dùng lại ffmpeg, outbox và hàng đợi của video-assembly; visual-service không cần RabbitMQ.
- Trade-offs: thêm một cặp lệnh/sự kiện và một route ở orchestrator; mỗi lần sửa phải dựng lại cả video.

### Option B: giữ ADR-0039, phát trong trình duyệt
- Strengths: không job mới; sửa là thấy ngay.
- Trade-offs: không có file để trỏ `animatic_path`, không giữ được đúng bản Creator đã duyệt.

### Option C: rendering dựng animatic bằng Remotion
- Trade-offs: render Remotion nặng hơn nhiều cho khung tĩnh; rendering không phải chủ việc ghép video.

### Giọng tạm
- A1: dùng giọng từng câu của bước 6 (`voice_lines`, `synthesize_lines`), thêm route `voice-lines/ensure` ở authoring; video-assembly ghép thành `voiceover-temp`.
- A2: lệnh tts mới đọc cả bài một lần.

## Decision
Option A cho animatic; A1 cho giọng tạm (Creator chốt 05/12/2026).

## Rationale
Bước 14 là cổng duyệt, nên bản Creator duyệt phải là một file cố định. Dựng ở video-assembly dùng lại đúng công cụ ghép video đang có và giữ đường lệnh qua orchestrator như giọng sơ bộ. Giọng từng câu đã có cache theo chữ và giọng, nên dựng lại animatic không đọc lại câu không đổi, và giọng tạm luôn khớp kịch bản.

## Consequences
- **Positive**: `animatic_path` trỏ file thật; tts không đổi; bản dựng nào cũng truy được input (motion-spec, storyboard, script, hash giọng).
- **Negative / Accepted Trade-offs**: orchestrator có thêm một luồng lệnh ngoài saga; mỗi chỉnh sửa cần dựng lại (480p, khung tĩnh, nên nhanh); `voice_lines` chỉ giữ một bản đọc mỗi câu, nên khi kịch bản đang mở khoá và sửa chữ, bước 6 và bước 14 có thể đọc đè nhau (design CR-139 §6).
