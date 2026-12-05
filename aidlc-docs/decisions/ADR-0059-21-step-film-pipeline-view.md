# ADR-0059: Luồng nhìn 21 bước theo quy trình làm phim; màn cũ rời khỏi luồng, backend cũ giữ lại để dùng lại

## Status
Accepted

## Date
2026-12-05

## Stage
Application Design (CR-138, luồng 21 bước)

## Context
ADR-0042 chốt luồng 21 bước nhìn thấy với Tiền kỳ chia hai nhóm, nhưng phần đánh số của các bước từ 13 trở đi vẫn theo luồng cũ: Hình minh hoạ, Code, Validate, Review, Render, Dựng, Merge + QC, Kết quả, Publish. Luồng cũ có 23 bước nhìn thấy, nên bước 13 đến 23 không khớp với quy trình làm phim mà Creator đã chốt trên mockup CR-138 (Thiết kế chuyển động, Animatic & duyệt tiền kỳ, Sản xuất hình, Sản xuất animation, Review shot & sửa, Dựng & compositing, Âm thanh & mix, QC cuối, Xuất & bàn giao).

Server vẫn chạy 13 bước (`flow_step`, `run_state`, `domain.FlowStateFor`, saga, DB). Phần nhìn thấy cho Creator là một lớp riêng, định nghĩa ở `FLOW_VIEW` trong web-gui. ADR-0042 đã tách hai tầng này và giữ nguyên. ADR này chỉ thay phần đánh số nhìn của ADR-0042.

Các màn cũ (Code, Validate, Review, Render từng cảnh, Dựng, Merge + QC, Kết quả, Publish) đã được thay bằng quy trình mới trong các CR con. Backend cũ (saga orchestrator, code Remotion, TTS, render, merge, publish) vẫn còn và có thể được các CR sau tham chiếu hoặc dùng lại.

## Options Considered
### Option A: Giữ màn cũ và gắn chúng vào các bước mới
- What it is: mỗi màn cũ (Code, Validate, Review, Render, Merge + QC, Kết quả, Publish) được gắn vào một bước trong luồng 21 bước, để không màn nào rời flow.
- Strengths: không mất màn nào trên UI; dự án đang ở bước chạy nào cũng đi tiếp được ngay.
- Trade-offs: quy trình nhìn thấy bị kéo theo cấu trúc cũ; tên và chỗ duyệt của bước mới phải vừa với màn không còn đúng mục đích; mỗi CR sau phải gỡ dần phần gắn ghép.

### Option B: Giữ màn cũ trong một menu riêng, ngoài luồng 21 bước
- What it is: luồng 21 bước chỉ có màn mới; màn cũ mở từ một mục menu "Công cụ cũ".
- Strengths: không mất màn cũ; luồng chính sạch.
- Trade-offs: Creator vẫn thấy hai cách làm việc song song; dễ có người dùng nhầm màn cũ với quy trình mới; menu phải được bảo trì cho đến khi xoá.

### Option C: Gỡ màn cũ khỏi luồng, giữ backend để tái sử dụng
- What it is: không bước nào của luồng 21 bước trỏ tới màn cũ; route cũ chuyển về bước hiện tại của dự án; code màn cũ và toàn bộ backend cũ vẫn nằm trong repo; mỗi CR con quyết định tái sử dụng hay xoá phần nó thay thế.
- Strengths: luồng nhìn thấy khớp mockup đã chốt; mỗi CR con có quyền quyết định rõ ràng với phần cũ nó thay; backend không phải viết lại.
- Trade-offs: dự án đang ở bước chạy 5–13 không đi tiếp được trên UI cho tới khi CR-141, CR-143 và CR-146 làm xong màn mới; còn code màn cũ chưa dùng cho đến lúc đó.

## Decision
C, do Creator chọn.

- Luồng nhìn thấy có 21 bước theo bảng trong `aidlc-docs/construction/plans/cr-138-flow-21-steps-design.md`: 1–11 giữ nguyên, 12 Thiết kế tài nguyên, 13–21 là các bước của quy trình làm phim. Nhóm trên thanh bước: Tiền kỳ · Nội dung 1–7, Tiền kỳ · Hình ảnh 8–14, Sản xuất 15–18, Hậu kỳ 19–21.
- Bước 13–21 hiện trang "chưa phát triển", kèm tên file output của bước, cho tới khi CR tương ứng làm màn.
- Màn cũ không gắn vào bước nào. Route của chúng vẫn còn trong code nhưng không có nút nào trong flow dẫn tới. Mở bằng link cũ thì chuyển về bước hiện tại của dự án. Link `/projects/:id/coming/:n` với n từ 13 đến 21 mở đúng bước đó; n bằng 22 hoặc 23 chuyển về bước hiện tại.
- Backend cũ giữ nguyên, không migration, không đổi contract, `FlowStepsTotal = 13` giữ nguyên. Mỗi CR con ghi trong design của nó việc tái sử dụng hay xoá phần cũ nó thay thế.
- Quyết định bộ mỹ thuật duyệt hai lượt của ADR-0034 vẫn giữ như ADR-0042.

## Rationale
Creator muốn luồng nhìn thấy khớp quy trình làm phim và mockup đã chốt, không muốn hai cách làm việc song song (Option B) hay gắn màn cũ vào các bước không còn đúng mục đích (Option A). Giữ backend và code màn cũ để các CR sau có chỗ tham chiếu, thay vì làm lại từ đầu. Mỗi CR con xoá đúng phần nó thay thế, nên việc dọn dẹp có chủ và có ghi chú.

## Consequences
- **Positive**: luồng nhìn thấy khớp mockup; mỗi CR con có một bước và một trang riêng; màn cũ không còn xuất hiện trong luồng; backend cũ không bị mất.
- **Negative / Accepted Trade-offs**:
  - Dự án đang ở bước chạy 5–13 (đang code, render, merge hoặc publish) không đi tiếp được trên UI. Thanh bước hiện dự án đã qua bước 12 và đang ở bước 13, là bước sớm nhất chưa có màn. Dự án này chờ CR-141, CR-143 và CR-146. Creator đã chấp nhận.
  - Server vẫn chạy tiếp được các saga đã khởi động (ví dụ TTS và render sau Review), nhưng không còn nút trên UI để bắt đầu tạo video, nên dự án mới không tới được các bước đó.
  - Code màn cũ và backend cũ còn trong repo, tạm thời không được dùng trên UI, cho tới khi CR thay thế xoá hoặc tái sử dụng chúng.
- **Follow-ups**: mỗi CR con (CR-137 đến CR-146) ghi trong design của nó việc tái sử dụng hay xoá phần cũ nó thay thế.

## Related
- Supersedes: phần đánh số nhìn của ADR-0042 (bước 13 trở đi). Hai tầng (13 bước chạy ở server, các bước nhìn thấy ở web-gui) và phần Tiền kỳ chia hai nhóm của ADR-0042 giữ nguyên.
- Design artifact: `aidlc-docs/construction/plans/cr-138-flow-21-steps-design.md`.
- Mockup đã chốt: `flow-21-steps-ui-mockup.html` (CR-138).
