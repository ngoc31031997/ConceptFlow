# CR-130 — Thiết kế: huỷ lượt AI đang chạy

Trạng thái: thiết kế, chờ Creator duyệt (2026-12-04). Yêu cầu: [cr-130-cancel-running-ai.md](cr-130-cancel-running-ai.md). Quyết định: [ADR-0058](../../decisions/ADR-0058-cancel-running-ai-work.md). Hợp đồng: [`ai-runs-v1.md`](../../../docs/contracts/ai-runs-v1.md).

## visual-service

| Phần | Thay đổi |
|---|---|
| `application/running.go` (mới, tách từ `concept_desk.go`) | Sổ dùng chung: `start(ctx, scope, projectID, keys...) (ctx, finish)`, `has`, `holder` (trả mục đang giữ), `list(projectID)`, `cancelKey`, `cancelRun(runID)`, chờ `finish` có giới hạn. |
| 4 desk + `main` | Nhận sổ dùng chung; 19 chỗ `running.start` dùng ctx trả về và `defer finish()`. |
| Lỗi đang bận | `domain.UnitRunningError{Scope, Key, RunID, StartedAt}`, `Is(ErrUnitRunning)`; các chỗ trả `ErrUnitRunning` trả lỗi này qua `holder`. |
| `AIRuns` | Đặt `run_id` vào ctx khi phát lại request; `capture` dùng ctx huỷ được và đăng ký `run_id → cancel`; `Cancel` gọi hàm huỷ, `cancelRun` trên sổ, trả `stopped`. |
| HTTP | `GET /visual/running`, `POST /visual/running/{scope}/{key}/cancel`; `409 unit_running` có `running`; `context.Canceled` → `409 run_cancelled`. |
| Cấu hình | `RUN_CANCEL_WAIT_SECONDS` (mặc định `10`). |

## api-gateway

Thêm hai route chuyển thẳng tới visual-service: `GET /v1/projects/:id/visual/running` và `POST /v1/projects/:id/visual/running/:scope/:key/cancel` (gateway khai báo từng route, không chuyển tiếp theo tiền tố).

## web-gui

Theo `docs/ux-ui-design-rules.md`:

- **Hộp thoại chạy AI** (`AiRunDialog.tsx`): lượt `running` có nút **Dừng lượt này** (thay cho "Bỏ lượt này" khi đang chạy), đặt cạnh nút chạy ở chân hộp thoại. Bấm xong, hộp thoại báo "Đã dừng" hoặc "Lượt chưa dừng sau 10 giây, thử lại" theo `stopped`. Đóng hộp thoại vẫn không huỷ.
- **Lỗi đang bận**: khi bước trả `409 unit_running`, ô lỗi (banner trong hộp thoại, quy tắc 4 giữ inline) ghi "Đang có lượt AI khác chạy phần này từ HH:MM" kèm nút **Dừng lượt đó**. Lượt có `run_id` gọi `/ai-runs/{rid}/cancel`, không có gọi `/running/{scope}/{key}/cancel`. Dừng xong, Creator bấm Chạy AI lại; không tự chạy lại.
- Không cần hộp xác nhận theo quy tắc 5: dừng lượt không xoá dữ liệu đã lưu, không đẩy bước sau về làm lại.
- Banner hiện/ẩn dùng `.reveal`/`.revealOut` có sẵn.

## Kiểm thử

- Go: sổ (bật/tắt, huỷ theo khoá và theo `run_id`, chờ có giới hạn, `defer` tắt cờ khi lỗi); `AIRuns.Cancel` dừng `capture` đang chờ (LLM giả chặn tới khi ctx huỷ) và lượt giữ `cancelled`; HTTP `409 unit_running` và route huỷ.
- Web: test component cho nút Dừng và banner đang bận.
- AI luôn giả trong test, không gọi Hive hay Ollama.
- Kiểm tay trên stack: llm-service có dừng gọi provider khi visual-service ngắt kết nối không; báo kết quả.

## Dịch vụ rebuild

`visual-service`, `api-gateway`, `web-gui`.

## Phụ thuộc

Độc lập (không có nhánh nào chưa merge, kiểm 2026-12-04).
