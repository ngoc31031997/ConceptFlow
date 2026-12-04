# CR-131 — Thiết kế: tự áp dụng kết quả AI

Trạng thái: thiết kế đã duyệt (2026-12-04). Yêu cầu: [cr-131-auto-apply-ai-run.md](cr-131-auto-apply-ai-run.md).

Không đổi backend, không thêm ADR: chỉ thêm một trường vào hợp đồng bridge và đổi hành vi của một component.

## 1. Extension (`tools/ai-bridge-extension/`, 2.6.3 → 2.7.0)

- `providers.js`: thêm `AUTO_APPLY_KEY = "autoApply"` (boolean, mặc định `false`), đặt cạnh `BACKGROUND_KEY`.
- Trang Cài đặt (`options.html/js`): thêm ô "Tự áp dụng kết quả AI (không cần bấm Áp dụng)" ngay dưới ô tab nền, lưu và báo lại theo đúng cách của ô tab nền.
- `bridge.js`:
  - `pong` có thêm `auto_apply: boolean`.
  - Lắng nghe `chrome.storage.onChanged`. Khi `autoApply` hoặc `defaultProvider` đổi thì gửi lại `pong`, để trang đang mở nhận cài đặt mới mà không phải tải lại.
- Test: thêm test cho `auto_apply` trong `pong` (`protocol.test.js` / bridge) và cho việc đọc giá trị mặc định.

## 2. Hợp đồng `docs/contracts/ai-bridge-v2.md`

Dòng `pong` có thêm trường `auto_apply` (bản ≥ 2.7.0). Extension cũ không gửi trường này thì trang coi là tắt. Ngoài ra, extension cũng gửi lại `pong` khi cài đặt đổi.

## 3. web-gui

- `useAiBridge`: `AiBridge` có thêm `autoApply: boolean`, đọc theo `msg.auto_apply === true`.
- `AiRunDialog` là nơi duy nhất gọi `applyAiRun` (đã kiểm tra), nên chỉ cần sửa ở đây. Thêm một effect chạy khi `open && bridge.autoApply && current && current.channel !== "manual" && !busy`, và mỗi lượt (`current.id`) chỉ chạy một lần, có `useRef` chặn chạy lặp:
  - `status === "ready"`: gọi `apply()` có sẵn. Hàm này áp dụng, gọi `onApplied`, rồi `onSettled` (hàng đợi mở lượt kế tiếp) hoặc `onClose`. Nếu áp dụng lỗi thì bỏ qua lượt đó, không lưu gì, rồi đi tiếp sang lượt kế tiếp (`onSettled`/`onClose`), như một lượt lỗi.
  - `status === "unreadable" | "failed"`: gọi `cancelAiRun` để lượt chuyển sang `cancelled` (không để lại lượt lỗi đang mở), không áp dụng gì, rồi `onSettled` hoặc `onClose`.
  - Chỉ xét lượt **đổi trạng thái trong lúc hộp thoại mở**. Mở lại hộp thoại cho một lượt đã `ready` từ trước thì **cũng tự áp dụng** (Creator đồng ý).
- Kênh thủ công không bao giờ tự áp dụng.
- Test (`vitest` + `fakeAiBridge`):
  - Bật cài đặt + lượt `ready` → tự áp dụng rồi gọi `onSettled`.
  - Lượt `unreadable` → huỷ, không áp dụng, rồi gọi `onSettled`.
  - Áp dụng bị server từ chối → không lưu gì, vẫn gọi `onSettled`.
  - Tắt cài đặt → giữ nút như hôm nay.
  - Kênh thủ công → không tự áp dụng.

## 4. Build và kiểm tra

Rebuild `web-gui` bằng `scripts/worktree.sh rebuild web-gui`. Extension: Creator bấm Reload và sẽ thấy bản 2.7.0.
