# ADR-0058: Dừng được lệnh AI đang chạy ở visual-service

**Trạng thái:** Proposed · **Ngày:** 2026-12-04

## Bối cảnh

visual-service giữ cờ "đang chạy" cho mỗi phần việc AI (`runningSet`, trong bộ nhớ của tiến trình, ADR-0047). Mỗi desk (concept, plan, sequence, storyboard) có một `runningSet` riêng. Một lệnh bật cờ, gọi llm-service hay rendering, rồi tắt cờ khi xong. Lệnh khác cùng phần việc gặp cờ thì trả `409 "AI đang viết phần này"`.

Hôm nay không có gì dừng được lệnh đó:

- lượt kênh `api` gọi model ở goroutine nền với `context.WithoutCancel`;
- `POST /ai-runs/{rid}/cancel` chỉ ghi `cancelled` vào DB;
- lỗi `409` không nói ai giữ cờ.

Lệnh treo hay chậm thì Creator chỉ có cách restart visual-service, mất mọi lượt của mọi video.

## Quyết định

1. **Một sổ lệnh đang chạy dùng chung cho cả service.** `runningSet` thành một đối tượng duy nhất, tạo ở `main` và truyền vào mọi desk. Mỗi mục có khoá `{scope, key}` (`scope` ∈ `concept|plan|sequence|storyboard`, `key` như hôm nay), `run_id` (rỗng khi lệnh không đi qua lượt chạy), `started_at` và một `context.CancelFunc`.
2. **Bật cờ trả về context huỷ được.** `start(ctx, scope, projectID, keys...)` trả `(ctx, finish)`. Lệnh chạy bằng `ctx` đó, và mọi chỗ gọi dùng `defer finish()`, để cờ luôn được tắt, kể cả khi lỗi hay panic. `run_id` đọc từ context: `AIRuns` đặt id của lượt vào context trước khi phát lại request của bước.
3. **Lượt `api` dừng được.** `capture` chạy với `context.WithCancel(context.WithoutCancel(ctx))`. `AIRuns` giữ bảng `run_id → CancelFunc` của các lượt đang chạy nền. `Cancel` ghi `cancelled`, gọi hàm huỷ của lượt, và huỷ mọi mục trong sổ có cùng `run_id`.
4. **Huỷ theo phần việc.** `POST /v1/projects/{id}/visual/running/{scope}/{key}/cancel` huỷ mục đó, dù có `run_id` hay không. `GET /v1/projects/{id}/visual/running` liệt kê các mục đang chạy của video.
5. **Huỷ chờ lệnh dừng thật, có giới hạn.** Sau khi gọi hàm huỷ, server chờ `finish` chạy, tối đa `RUN_CANCEL_WAIT_SECONDS` (mặc định 10 giây, cấu hình bằng biến môi trường), rồi trả `{stopped: true|false}`. `false` nghĩa là lệnh chưa nhả cờ trong thời gian chờ. Server báo đúng như vậy, không xoá cờ bằng tay, vì xoá cờ khi lệnh vẫn chạy sẽ cho hai lệnh cùng ghi một phần việc.
6. **Lượt đã huỷ không lưu gì.** Kết quả về sau lúc huỷ bị bỏ: `capture` không ghi đè `cancelled` (như hôm nay), lệnh bị huỷ không ghi vào bước. Lệnh đồng bộ bị huỷ trả `409` mã `run_cancelled`.
7. **Lỗi đang bận có cấu trúc.** `ErrUnitRunning` thành lỗi mang `{scope, key, run_id, started_at}` (`errors.Is(err, domain.ErrUnitRunning)` vẫn đúng). HTTP trả `409 {"error":"AI đang viết phần này","code":"unit_running","running":{scope,key,run_id,started_at}}`.
8. **Đóng hộp thoại không huỷ, không có tự huỷ theo thời gian.** Huỷ luôn do Creator bấm.

## Hệ quả

- 19 chỗ gọi `running.start` đổi chữ ký; desk nhận sổ dùng chung thay vì tự tạo.
- Huỷ ở visual-service ngắt kết nối HTTP tới llm-service và rendering. llm-service có xử lý `CancelledError` để dừng gọi provider; việc nó dừng khi bên gọi ngắt kết nối sẽ được kiểm khi viết code. rendering `draw-check` dựng xong hình xem trước rồi mới bỏ (không tốn tiền model). Cả hai không đổi trong ADR này.
- Sổ vẫn trong bộ nhớ: restart visual-service vẫn xoá mọi cờ, lượt `running` chuyển `failed` như hôm nay.
- Hợp đồng: [`ai-runs-v1.md`](../../docs/contracts/ai-runs-v1.md). Liên quan: [ADR-0047](ADR-0047-external-ai-through-the-chat-gate.md).
