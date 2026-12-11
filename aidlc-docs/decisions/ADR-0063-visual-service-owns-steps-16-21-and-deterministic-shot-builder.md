# ADR-0063: visual-service làm chủ tài liệu bước 16–21; bước 16 AI chỉ điền tham số, bộ dựng Remotion tất định render từng shot

## Status
Proposed (chờ Creator duyệt cùng design CR-141). Hướng đã được Creator chốt ngày 06/12/2026 qua `/analyze` của CR-141..146. Thay ghi nhận ngày 05/12/2026 về service chủ của bước 16–21 (xem Context).

## Date
2026-12-06

## Stage
Application Design (CR-141, bước 16 Sản xuất animation; phần chủ tài liệu áp cho CR-141..146)

## Context
Ngày 05/12/2026, khi tách luồng 21 bước, trang backend ghi: mỗi tài liệu một service chủ (13–14 visual-service, 15–17 rendering, 18–19 video-assembly, 20 orchestrator, 21 publisher), mỗi service một bảng `<tài liệu>_versions` và phát event `<tên>.locked` qua outbox; bước 16 và 18 có bảng con (`shot_production`, `edit_timeline`).

Sau đó:

- ADR-0060 (bước 13) chốt bảng `_versions` giữ cả nháp lẫn bản chốt và **không có event**: bước sau so `input_refs` với bản chốt mới nhất.
- ADR-0061 (bước 14) để visual-service làm chủ tài liệu, còn video-assembly chỉ dựng file theo lệnh đi qua orchestrator.
- ADR-0062 (bước 15) đổi chủ bước 15 từ rendering sang visual-service.

Bước 16–21 cần mọi input đã chốt của bước 8–15. Các input đó đều ở visual-db. Nếu chia chủ cho rendering, video-assembly, orchestrator, publisher thì mỗi service phải đọc chéo input qua HTTP, tự làm lại máy kiểm, ghim phiên bản, khoá lạc quan và hàng đợi AI (hiện chỉ visual-service có `ai_runs` cho bước 8–15).

Riêng bước 16: motion-spec (bước 13) đã có loại action, thời điểm, easing, bộ phận, trạng thái đích, nhưng chưa có giá trị đích (đi tới đâu, to bao nhiêu, xoay bao nhiêu). Tài nguyên là component tsx đã chốt ở bước 15. Khung storyboard (bước 11) là spec JSON + PNG, không có tsx khung.

## Options Considered

### Chủ tài liệu bước 16–21
- **O1: visual-service làm chủ mọi tài liệu 16–21**; rendering, video-assembly, publisher chỉ thực thi lệnh và báo kết quả qua orchestrator (như animatic).
  - Strengths: một khuôn lưu trữ (ADR-0060), một nơi có input, máy kiểm, lượt AI, xuất file; service thực thi không cần biết luồng duyệt.
  - Trade-offs: visual-service lớn thêm; mỗi lệnh thực thi thêm một cặp lệnh/sự kiện ở orchestrator.
- **O2: giữ ghi nhận 05/12** (mỗi bước một service chủ, có event).
  - Trade-offs: bốn service phải đọc chéo input, lặp lại máy kiểm và lượt AI; event `.locked` mâu thuẫn ADR-0060.

### Bước 16 dựng shot thế nào
- **A: AI chỉ điền tham số timeline; bộ dựng Remotion tất định** ghép cảnh từ bố cục khung + tsx bước 15 + action + tham số, rồi render mp4 từng shot.
  - Strengths: hình trong video đúng hình đã duyệt; AI không có đường vẽ hay viết code; dựng lại ra cùng video; kiểm được bằng máy.
  - Trade-offs: chỉ làm được những gì bộ dựng biết (không camera, không quay góc, không xương nhân vật, biến dạng chỉ affine); cần thêm context điều khiển `<Part>` vào kit.
- **B: AI viết tsx tự do cho từng shot** (như luồng code cũ).
  - Trade-offs: AI có thể vẽ lại hoặc lệch tài nguyên đã duyệt; không tất định; phải lặp kiểm code.
- **C: A, và mở tsx tự do cho action bộ dựng chưa làm được.**
  - Trade-offs: mang lại mọi rủi ro của B cho đúng những shot khó nhất. Creator không chọn ở CR này.

## Decision
**O1 cho cả bước 16–21** và **A cho bước 16** (Creator chốt 06/12/2026).

- visual-service làm chủ tài liệu `animation-production` (16), `shot-review` (17), `edit-manifest` (18), `sound-mix` (19), `final-qc` (20), `delivery-manifest` (21). Mỗi tài liệu theo ADR-0060: bảng `<tài liệu>_versions` (`doc JSONB`, `input_refs`, `status` draft/locked, `revision`, tối đa một nháp), **không event, không outbox** của tài liệu. Bảng con chỉ khi một worker cập nhật từng dòng (bước 16: `shot_production`, vì kết quả render về từng shot).
- rendering (16, 17), video-assembly (18, 19, 21), publisher (21) chỉ thực thi lệnh và báo kết quả; lệnh đi visual-service → orchestrator (route nội bộ) → service thực thi qua RabbitMQ → sự kiện về orchestrator → route `…/builds/{n}/result` của visual-service (ADR-0061). Orchestrator không giữ tài liệu của bước 20; bước 20 là tài liệu của visual-service.
- **Ghi nhận ngày 05/12 về chủ tài liệu và event `<tên>.locked` của bước 16–21 không còn hiệu lực.** Bảng `shot_production` và `edit_timeline` của ghi nhận đó, nếu có, nằm ở visual-db.
- Bước 16: AI (vai `shot_timeline`, kênh `visual_animation`, hàng đợi theo shot, xem trước rồi áp dụng) chỉ điền `params` cho từng action và vị trí cho tài sản khung chưa đặt. Bộ dựng `ShotScene` của rendering render mp4 từng shot qua lệnh `render_shot`, import tsx từ `/shared/{id}/asset-production/v{p}/`. Loại action bộ dựng chưa làm được bị máy kiểm chặn (`AN-UNSUPPORTED`) và ghi thành đề xuất cho motion-spec v2; không có lối tsx tự do.
- Ghi nhận ngày 11/12/2026: rendering chạy hai bộ dựng cảnh, mỗi bộ một tiến trình Node, mỗi bộ một hàng đợi một việc một lúc. Bộ xem trước làm các lần dựng ngắn (xem trước hình, khung storyboard, ảnh kiểm timeline của shot); bộ video chỉ làm `render_shot`. Một video shot dựng mất vài phút, nên nếu dùng chung một bộ thì ảnh xem trước của lượt AI bước 16 phải chờ video của shot trước render xong. Cái giá là thêm một tiến trình Node trong lúc render video.

## Rationale
Visual-service đã giữ mọi input đã chốt và đã có khuôn lưu trữ, máy kiểm, lượt AI có xem trước; dồn tài liệu về đó bỏ được đọc chéo và lặp lại logic, và giữ đúng ADR-0060 (không event). Tách "quyết định" (visual-service) khỏi "thực thi" (service có công cụ) đã chạy tốt ở animatic. Với bước 16, animatic đã được duyệt trên đúng các tài nguyên này, nên video cuối phải dùng đúng các file đó; chỉ một bộ dựng tất định bảo đảm được điều này.

## Consequences
- **Positive**: một khuôn cho bước 13–21; service thực thi nhỏ và không cần biết luồng duyệt; mp4 từng shot truy được về timeline, tài nguyên, cài đặt (`<shot>_v{k}.json`); AI không thể đổi hình.
- **Negative / Accepted Trade-offs**: visual-service lớn dần; orchestrator thêm một luồng lệnh ngoài saga cho mỗi loại thực thi (`render_shot`, rồi các lệnh của bước 17–21); bước 16 chưa có camera, đổi góc, xương nhân vật, gắn vật, video dọc; kit thêm context điều khiển `<Part>`.
- **Follow-ups**: CR-142..146 viết design theo ADR này; đề xuất loại action `camera`, `turn`, `attach` cho motion-spec v2 (cần Creator quyết); thêm `/shared/{id}/animation/` vào `docs/contracts/shared-artifacts.md` khi code.

## Related
- Contract: `docs/contracts/animation-production-v1.md`.
- Design: `aidlc-docs/construction/plans/cr-141-animation-production-design.md`.
- ADR-0060, ADR-0061, ADR-0062.
