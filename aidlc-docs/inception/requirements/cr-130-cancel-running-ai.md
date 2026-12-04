# CR-130 — Huỷ lượt AI đang chạy

Trạng thái: yêu cầu, chờ Creator duyệt (2026-12-04). Nhánh `feature/cr-130-cancel-running-ai`.

## Vấn đề

Khi bấm Chạy AI (ví dụ Vẽ một tài sản ở Storyboard), visual-service có thể trả "AI đang viết phần này" (`ErrUnitRunning`). Cờ "đang chạy" là `runningSet` trong bộ nhớ của visual-service (ADR-0047), chỉ được xoá khi lệnh đang giữ nó chạy xong. Creator không có cách nào dừng lệnh đó:

- `POST .../visual/ai-runs/{rid}/cancel` chỉ ghi `cancelled` vào DB, lệnh vẫn chạy và vẫn giữ cờ.
- Lượt kênh API gọi model trong nền bằng `context.WithoutCancel`, không có gì dừng được.
- Lỗi đang bận không nói lượt nào đang giữ cờ, nên UI không có gì để huỷ.
- Cách duy nhất hiện nay là restart visual-service, việc này dừng mọi lượt của mọi video.

## Mục tiêu

Creator huỷ được một lượt AI đang chạy ở bất kỳ bước nào. Lệnh bị dừng thật, cờ được xoá ngay, và Creator chạy lại được luôn.

## Quyết định của Creator (2026-12-04)

1. Phạm vi là **mọi bước AI** dùng `runningSet`, không chỉ phần vẽ tài sản.
2. Lượt bị huỷ **không lưu gì**, kể cả khi model trả lời ngay sau lúc huỷ.
3. **Chỉ huỷ bằng tay**, không tự huỷ lệnh chạy quá lâu. Lệnh gọi model đã có timeout riêng.
4. Đóng hộp thoại vẫn **không** huỷ lượt chạy (giữ đúng dòng chữ hiện có).

## Phạm vi

- `runningSet` lưu thêm cho mỗi phần việc: `run_id` (nếu có), thời điểm bắt đầu và một hàm huỷ. Mọi chỗ giữ cờ (19 chỗ gọi `running.start`) chạy dưới context huỷ được và xoá cờ bằng `defer`.
- Lượt kênh API chạy nền với context huỷ được, vẫn tách khỏi request HTTP. `AIRuns.Cancel` đổi trạng thái trong DB và dừng lệnh của lượt đó.
- Endpoint huỷ theo phần việc cho lệnh không gắn với lượt nào, ví dụ `POST /v1/projects/{id}/visual/running/{key}/cancel`.
- Lỗi đang bận trả 409 có cấu trúc `{key, run_id, started_at}`, thông điệp tiếng Việt không đổi.
- Kết quả về sau khi đã huỷ bị bỏ, không ghi đè trạng thái `cancelled` và không lưu vào bước.
- Web: nút **Huỷ** trong hộp thoại chạy AI khi lượt đang chạy; banner lỗi đang bận hiện "Đang có lượt chạy từ HH:MM" kèm nút **Huỷ lượt đó**.
- Cập nhật hợp đồng visual-service trong `docs/contracts/` và ADR mới (bổ sung cho ADR-0047).

## Ngoài phạm vi

- Huỷ ở phía llm-service và rendering-service: visual-service ngắt kết nối HTTP, cờ được xoá ngay. Nếu hai service đó không tự dừng khi bên gọi ngắt kết nối, việc thừa có thể chạy tiếp ở đó; thiết kế sẽ kiểm tra và báo, không sửa trong CR này trừ khi Creator đồng ý mở rộng.
- Không tự huỷ theo thời gian, không đổi kênh Extension/thủ công (lượt chờ trả lời không giữ cờ).
- Các service khác ngoài visual-service không dùng `runningSet`.

## Phụ thuộc

Đã kiểm tra 2026-12-04: không có nhánh nào chưa merge vào `main` → **độc lập**. Liên quan nhưng đã giao: CR-119 (mẫu chạy AI một nút, xem trước trước khi áp dụng); CR-130 bổ sung nút huỷ vào mẫu đó.

## Câu hỏi còn mở

Không. Bước tiếp theo sau khi duyệt: thiết kế (ADR, hợp đồng, màn hình theo `docs/ux-ui-design-rules.md`).
