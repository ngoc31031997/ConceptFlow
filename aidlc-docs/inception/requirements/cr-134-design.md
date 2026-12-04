# CR-134 — Thiết kế: giữ lượt vẽ tài sản bị lỗi khi tự áp dụng

Trạng thái: thiết kế đã duyệt (2026-12-04). Yêu cầu: [cr-134-keep-failed-asset-draw.md](cr-134-keep-failed-asset-draw.md).

Chỉ sửa web-gui. Không đổi backend, schema hoặc hợp đồng.

## 1. `AiRunDialog`: thêm prop `keepUnreadable`

Hiện nay, khi tự áp dụng, effect trong `AiRunDialog` xử lý như sau: `ready` thì gọi `apply(true)`, còn `unreadable` hoặc `failed` thì gọi `skip()` (huỷ lượt, rồi gọi `settle()`).

Prop mới là `keepUnreadable?: boolean`, mặc định tắt. Khi tắt, mọi bước khác chạy như CR-131. Khi bật và lượt ở trạng thái `unreadable`:

- **Có `onSettled`** (hộp thoại do hàng đợi "Vẽ tất cả" mở): **không huỷ** lượt, chỉ gọi `settle()`. Lượt lỗi vẫn mở trên server và hàng đợi mở tài sản kế tiếp.
- **Không có `onSettled`** (Creator tự mở từ thẻ): không làm gì. Hộp thoại hiện khung lỗi với ba nút để Creator chọn.

Trạng thái `failed` vẫn gọi `skip()`. Trường hợp `apply(true)` bị server từ chối cũng vẫn Bỏ như cũ, vì đó không phải lỗi đọc code.

**Vì sao cần nhánh thứ hai:** nếu thiếu nhánh này, khi chế độ tự áp dụng đang bật và Creator mở thẻ để xem lỗi, hộp thoại sẽ tự Bỏ lượt lỗi ngay. Như vậy mất đúng thứ CR này muốn giữ.

`AssetDrawDialog` luôn truyền `keepUnreadable`. Các hộp thoại AI khác không truyền, nên không đổi gì.

## 2. Hàng đợi "Vẽ tất cả"

Không cần đổi gì. Hàng đợi chạy tiếp khi `onSettled` được gọi, và ở mục 1 việc giữ lượt lỗi cũng gọi `onSettled`.

Hệ quả cần biết: tài sản có lượt lỗi vẫn ở trạng thái "Chưa vẽ", nên lần sau bấm "Vẽ tất cả" nó vẫn nằm trong danh sách. Khi đến lượt tài sản đó, hộp thoại thấy lượt đang mở nên **không vẽ lại từ đầu**, mà giữ lỗi rồi đi tiếp (logic hiện có của `AssetDrawDialog`). Nghĩa là "Vẽ tất cả" không xoá lỗi đang chờ Creator xử lý. Muốn thử lại thì Creator mở thẻ và chọn một trong ba nút.

## 3. Thẻ tài sản (`AssetCard`)

Thẻ đọc `ai.runs` của ba đường dẫn `draw`, `redraw`, `fix` của tài sản. Nếu có lượt đang mở ở trạng thái `unreadable`, thẻ hiện một dòng báo màu lỗi, đặt ngay dưới bảng thông tin (cùng chỗ với dòng cảnh báo):

```
┌──────────────────────────────────────┐
│ Lỗi vẽ · Lỗi cú pháp TSX · dòng 12   │
│                         [Xem lỗi]    │
└──────────────────────────────────────┘
```

- Nhãn loại lỗi dùng chung `DRAW_ERROR_LABEL` đang có.
- Nút **Xem lỗi** mở `AssetDrawDialog` ở đúng lượt lỗi. Hộp thoại đã tự chọn lượt đang mở, nên `onDraw` được gọi với `kind` của lượt lỗi.
- Nút Vẽ và Vẽ lại vẫn giữ. Bấm vào cũng mở lượt lỗi, đúng như hiện nay.
- Danh sách lượt chạy được đọc từ server khi trang mở (`listAiRuns`), nên tải lại trang hoặc quay lại sau vẫn thấy lỗi.

Tuân theo `docs/ux-ui-design-rules.md`: rule 4 (việc cần làm mở trong modal) và rule 10 (mọi lượt AI chạy qua hộp thoại chạy AI).

## 4. Test (vitest, `fakeAiBridge`, AI giả)

- `AiRunDialog` khi tự áp dụng, có `keepUnreadable` và có `onSettled`, lượt `unreadable`: không gọi `cancelAiRun`, có gọi `onSettled`.
- Có `keepUnreadable` nhưng không có `onSettled`: không huỷ, khung lỗi hiện ra.
- Có `keepUnreadable`, lượt `failed`: vẫn huỷ, như cũ.
- Không có `keepUnreadable`, lượt `unreadable`: vẫn huỷ, như CR-131.
- `AssetCard` có lượt `unreadable` đang mở: hiện dòng lỗi và nút Xem lỗi, bấm nút thì mở hộp thoại thấy khung lỗi.

Sau khi code xong: chạy test và lint, rebuild `web-gui` bằng `scripts/worktree.sh rebuild web-gui`.

## File thay đổi

- `services/web-gui/src/components/airun/AiRunDialog.tsx`
- `services/web-gui/src/components/storyboard/StoryboardAssetDrawDialog.tsx`
- `services/web-gui/src/components/storyboard/StoryboardAssetSections.tsx` (+ CSS module nếu cần)
- Các file test tương ứng
