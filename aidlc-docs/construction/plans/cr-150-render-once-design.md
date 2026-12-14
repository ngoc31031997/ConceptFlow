# CR-150 · Thiết kế — bước 11 dựng ảnh tài sản một lần

**Trạng thái:** chờ Creator duyệt · **Hợp đồng:** [storyboard-v1.md](../../../docs/contracts/storyboard-v1.md) · **ADR:** không cần (tối ưu cục bộ trong rendering, hình dạng hợp đồng không đổi)

## 1. Vấn đề

Một lượt vẽ tài sản ở bước 11 dựng ảnh tới 3 lần, mỗi lần ra cả PNG lẫn GIF:

- **GIF thừa.** `InProcessIllustrationRenderer` (`services/rendering/adapters/rendering/library_renderer.py`) gọi `PreviewIllustrationUseCase.run` với `gif=True` cố định. Tài sản dự án đi qua `IllustrationLibrary.render` nên cũng dựng GIF, trong khi `project_assets.draw_apply` chỉ lưu PNG và `draw-check` không trả GIF. GIF xem trước gồm 60 khung lấy mỗi 3 khung (20 khung), và với lưới góc × trạng thái, mỗi khung vẽ mọi ô. Đây là phần tốn nhất và không ai dùng.
- **Dựng lại cùng code.** Luồng xem trước của `ai-runs` (visual-service) gọi `draw-check`; khi Creator áp dụng, visual-service gọi `draw-check` lại rồi `draw-apply`. Cùng một code được kiểm và dựng ba lần: 3 lượt dựng PNG + GIF cho một lượt vẽ.

## 2. Quyết định 1 — tắt GIF cho tài sản dự án

Tham số `gif` đi suốt đường dựng:

`IllustrationRendererPort.render` → `InProcessIllustrationRenderer.render` → `IllustrationLibrary.render` → `PreviewIllustrationUseCase.run`.

- `IllustrationDrawer.check_code` (tài sản dự án) truyền `gif=False`.
- Đường thư viện hình (vẽ, vẽ lại, dựng lại ảnh, nhập backup) giữ `gif=True`. Thư viện hình vẫn có GIF.

## 3. Quyết định 2 — rendering giữ tạm kết quả đã dựng

`PreviewIllustrationUseCase` có một bộ giữ tạm trong bộ nhớ tiến trình rendering:

- **Khoá:** sha256 của JSON chuẩn hoá gồm `kit`, bộ vật liệu đã dùng để dựng, `name`, `code`, `props`, `gif`, `kind`, `detail`, `views`, `parts`, `states`, `type_id`, `slots`, `cells`.
- **Giá trị:** chỉ kết quả `ok` được giữ.
- **Giới hạn:** tối đa **64 mục** (LRU), mỗi mục sống **30 phút**.
- **Bộ vật liệu** đọc một lần ở đầu lượt và dùng cho cả kiểm style, khoá và lượt dựng, để khoá và kết quả cùng nói về một bộ vật liệu.
- **Không vào khoá:** skeleton và từ vựng, vì nạp lúc khởi động.
- **Khởi động lại rendering** làm mất bộ giữ tạm. Điều này an toàn: mất bộ giữ tạm chỉ dẫn tới dựng lại, không đổi kết quả.

**Vì sao không phải để bên gọi "tin" kết quả:** bộ giữ tạm nằm ở server và khoá theo nội dung. Bên gọi (visual-service, web-gui) không gửi kết quả nào lên; `draw-apply` vẫn kiểm và dựng lại theo nghĩa của hợp đồng, chỉ được phép lấy kết quả từ chính bộ giữ tạm khi khoá khớp.

## 4. Kết quả mong đợi

Một lượt vẽ có xem trước còn **1 lần dựng PNG** (lượt `draw-check` lúc xem trước). Hai lượt sau (`draw-check` lại, `draw-apply`) trùng khoá nên dùng lại. Không có GIF cho tài sản dự án.

## 5. Ngoài phạm vi

- Remotion Player trong trình duyệt.
- Vòng tự sửa lỗi ở bước 11 (vẫn không có vòng tự sửa ở luồng tài sản).
- Pool nhiều bộ dựng xem trước.
- Render shot ở bước 16.
