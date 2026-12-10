# ADR-0069: Azure đỡ phía sau cho giọng Edge

## Status
Accepted

## Date
2026-12-10

## Stage
Low-Level Design (TTS Service)

## Context

Edge TTS từ chối request liên tục (`No audio was received`): đọc 96 câu mất khoảng nửa giờ, nhiều câu phải tới lần thử thứ ba, thứ tư và vẫn có câu hỏng. Azure AI Speech phát đúng các giọng đó và đã được cấu hình trong stack. ADR-0025 chỉ có chiều Azure lỗi thì lùi về Edge.

## Decision

- Khi Azure được cấu hình, câu mà Edge không đọc được sẽ do **cùng giọng đó trên Azure** đọc. Edge chỉ được thử 2 lần thay vì 4.
- Giọng `azure:` giữ nguyên hành vi của ADR-0025; nó lỗi và Edge cũng lỗi thì không quay lại Azure.
- Các câu kịch bản được đọc song song, mặc định 4 câu một lúc (`TTS_LINE_CONCURRENCY`, 1–4).

Creator chọn phương án này ngày 2026-12-10.

## Consequences

- Chọn giọng Edge không còn đảm bảo là không dùng tới Azure: phần Azure đọc thay được tính vào hạn mức (500.000 ký tự/tháng ở gói F0, bị tính tiền ở gói trả phí). Mỗi lần chuyển đều ghi log và được đếm trong `tts_usage.json`.
- Áp dụng cho mọi lần đọc bằng Edge, gồm cả bước giọng đọc của pipeline render.
- File giọng Azure đọc thay được cache dưới giọng Edge đã chọn: âm thanh là cùng một giọng neural.

## Related
- ADR-0024 (edge-tts), ADR-0025 (Azure và Edge là hai lựa chọn giọng).
