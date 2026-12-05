# CR-138 · Luồng 21 bước — bảng đổi bước (T1)

Trạng thái: **chờ Creator duyệt bản v2** · 2026-12-05 · mockup đã chốt: `flow-21-steps-ui-mockup.html`

## 1. Quyết định của Creator (2026-12-05)

- Bước 13–21 làm hoàn toàn theo flow mới. Các màn cũ (Hình minh hoạ, Code, Validate, Review, Render từng cảnh, Dựng, Merge + QC, Kết quả, Publish) **không gắn vào bước nào** của flow 21 bước.
- **Backend cũ giữ nguyên** (saga orchestrator, code Remotion, TTS, render, merge, publish) để các CR mới tham chiếu và dùng lại. CR nào thay phần cũ nào thì tự quyết dùng lại hay xoá phần đó, và ghi rõ trong design của nó.

## 2. Hai tầng của luồng

ADR-0042 chia luồng làm hai tầng:

- **13 bước chạy** ở server: `flow_step` + `run_state`, `domain.FlowStateFor`, saga, event, DB. CR-138 **không đổi** tầng này: không migration, không đổi contract, `FlowStepsTotal = 13` giữ nguyên.
- **Các bước Creator thấy** (`FLOW_VIEW` trong `services/web-gui/src/utils/flow.ts`). CR-138 đổi tầng này từ 23 thành 21 bước.

## 3. Bảng bước mới

| Bước mới (21) | Màn | `server` | Trước đây |
|---|---|---|---|
| 1–11 | giữ nguyên | giữ nguyên `[1] [2] [] [] [] [3] [] [] [] [] [4]` | 1–11 |
| 12 Thiết kế tài nguyên | CR-133b | `[]` | 12 |
| 13 Thiết kế chuyển động | chưa phát triển → CR-137 | `[]` | 13 |
| 14 Animatic & duyệt tiền kỳ | chưa phát triển → CR-139 | `[]` | 14 |
| 15 Sản xuất hình | chưa phát triển → CR-140 | `[]` | 15 Hình minh hoạ (đã ẩn sẵn) |
| 16 Sản xuất animation | chưa phát triển → CR-141 | `[]` | 16–19 Code, Validate, Review, Render |
| 17 Review shot & sửa | chưa phát triển → CR-142 | `[]` | 20 Dựng |
| 18 Dựng & compositing | chưa phát triển → CR-143 | `[]` | 21 Merge + QC |
| 19 Âm thanh & mix | chưa phát triển → CR-144 | `[]` | — |
| 20 QC cuối | chưa phát triển → CR-145 | `[]` | — |
| 21 Xuất & bàn giao | chưa phát triển → CR-146 | `[]` | 22 Kết quả, 23 Publish |

Nhóm trên thanh bước: Tiền kỳ · Nội dung 1–7, Tiền kỳ · Hình ảnh 8–14, Sản xuất 15–18, Hậu kỳ 19–21.

Nội dung trang "chưa phát triển" của từng bước lấy từ mockup: dòng "Bước này:" là mục tiêu của bước, kèm tên file output (ví dụ `motion-spec.json`).

## 4. Hệ quả cho dự án và màn cũ

- **Bước chạy 5–13 không còn bước nhìn nào.** Dự án đang đứng ở đó (đang code, render, merge, publish):
  - thanh bước hiện nó đã qua bước 12, và đang ở bước sớm nhất chưa có màn, tức bước 13;
  - không đi tiếp được trên UI cho tới khi CR-141/143/146 làm màn mới. Creator đã chấp nhận điều này.
- **Route của màn cũ vẫn còn trong code**, nhưng không có nút nào trong flow dẫn tới, và mở bằng link cũ thì chuyển về bước hiện tại của dự án. Cụ thể:
  - các route mở bước chạy 5–13 qua `flowRoute`/`previewRoute`;
  - `RenderPage`, `ValidatePage`, `ResultPage`, `PublishPage` và màn Review/Code tương ứng. T3 liệt kê chính xác các route này trước khi sửa.

  Như vậy code màn cũ vẫn còn để các CR sau tham chiếu. Mỗi CR xoá màn cũ mà nó thay thế.
- Server vẫn tự chạy tiếp được, ví dụ saga TTS và render sau Review. Nhưng không còn nút "bắt đầu tạo video" trên UI, nên không dự án mới nào tới được đó.
- Link cũ `/projects/:id/coming/:n`:
  - n từ 13 đến 21: mở trang chưa phát triển của bước mới mang số đó;
  - n = 22 hoặc 23: chuyển về bước hiện tại của dự án, thay cho chuyển về `/` như hôm nay.

## 5. Chỗ phải sửa (T3/T4)

- **web-gui:**
  - `utils/flow.ts`: `FLOW_VIEW` 21 mục với `server: []` từ bước 13; nhóm và ghi chú mới. `viewStepOf(step)` trả `undefined` cho bước chạy 5–13; mọi chỗ gọi nó phải xử lý trường hợp đó (StepRail, AppShell, useStepNav, FlowMapPage, nhãn sự kiện).
  - `ComingStepPage`: hiện tên file output; chuyển link cũ như ở §4.
  - Các nút "sang bước tiếp" ở bước 12 trỏ tới trang chưa phát triển của bước 13.
  - Các comment "23 bước"; test `flow.test.ts`, `StepRail`.
- **authoring / orchestrator:** không đổi số bước. T4 grep tên bước nhìn cũ (`"Merge + QC"`, `"Kết quả"`, `"23"`) trong hai service:
  - nếu có chỗ hiện cho Creator thì sửa nhãn;
  - nếu không có thì T4 xong mà không đổi code, và báo cáo ghi rõ điều đó.
- **ADR-0059 · Luồng nhìn 21 bước theo quy trình làm phim:** thay phần đánh số nhìn của ADR-0042; ghi quyết định ẩn màn cũ và giữ backend cũ để dùng lại.
