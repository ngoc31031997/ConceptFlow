# ADR-0055: Chữ trên hình là nhãn gắn vào vật, không phải dải phụ đề

**Trạng thái:** Proposed · **Ngày:** 2026-11-30

## Bối cảnh

Trường `on_screen_text` đi qua ba bước. Bước 9 (kế hoạch hình) và bước 10 (chuỗi hình) giữ nó là một mảng chuỗi cho mỗi unit. Bước 11 (storyboard) đưa nó vào shot và vẽ thành một dải chữ 150px ở đáy khung, giống phụ đề.

Cách vẽ này lặp lại nội dung đã có. Lời kể đã thành giọng đọc và phụ đề (bước 11 của luồng video), nên một dải chữ thứ hai trên khung chỉ chiếm chỗ và tranh với hình. Chữ đúng ra cần ở những chỗ hình có thể bị hiểu nhầm, khi người xem không biết một hình đang vẽ vật nào: nhãn gọi tên vật đó. Nhãn cần nằm cạnh hoặc trên chính vật, nên phải biết vật nào trong khung đang được gọi tên.

## Quyết định

1. **Bước 10 (kế hoạch hình) đề xuất nhãn gọi tên vật.** Trường `on_screen_text` của unit vẫn là `string[]`, mỗi phần tử là một nhãn gọi tên một vật trong hình, không phải lời thoại. Chỉ đề xuất nhãn khi hình có thể bị hiểu nhầm.
2. **Bước 11 (storyboard) gắn mỗi nhãn vào một tài sản của shot.** Mỗi phần tử của `on_screen_text` của shot có dạng `{text, target, style}`:
   - `text`: chữ hiện trên hình.
   - `target`: mã tài sản (`AST-xxx`) của một vật được vẽ trong khung: phải là `composition.subject` hoặc `composition.main_object` **và** có trong `asset_refs` của shot (đúng điều kiện tạo một placement của khung). Tài sản chỉ có trong `asset_refs` mà không đặt vào bố cục thì không nhận nhãn.
   - `style` ∈ `sign` | `print` | `callout`:
     - `sign`: tấm biển gắn ở cạnh trên của vật.
     - `print`: chữ in trên thân vật.
     - `callout`: chữ đặt cạnh vật, có đường dẫn nối tới vật.
3. **Dựng khung vẽ từng nhãn tại vị trí của tài sản đích.** Nhãn được vẽ trên hoặc cạnh vị trí của `target` trong khung; không còn dải chữ cố định ở đáy vùng vẽ.
4. **Dữ liệu cũ không cần migrate.** Các dòng `on_screen_text` lưu dưới dạng chuỗi ở bước 11 được đọc như `[]`. Không chạy migration DB; Creator thêm lại nhãn khi cần.
5. **Nhãn thuộc hash khung.** `spec_hash` tính trên `{text, target, style}` của mọi nhãn, nên đổi nhãn làm khung cũ thành `stale`.
6. **Kiểm nghiêm ngặt khi ghi.** Reply AI có `target` không phải subject hay main_object của khung, hoặc không có trong `asset_refs` của shot, hoặc `style` ngoài ba giá trị trên, bị coi là không đọc được và trả `502`, không ghi gì. Sửa tay (`PUT` shot) với hình dạng, `target` hoặc `style` sai trả `400`. Khi một lượt sửa bố cục làm `target` của nhãn không còn được vẽ, nhãn được giữ nguyên và kiểm tra máy `m-shot-text` báo lỗi để Creator sửa; không âm thầm bỏ nhãn.

## Hệ quả

- Hợp đồng bước 10 giữ nguyên hình dạng `string[]`; chỉ mô tả ý nghĩa đổi. Xem [`visual-plan-v1.md`](../../docs/contracts/visual-plan-v1.md).
- Hợp đồng bước 11 đổi hình dạng của `on_screen_text` shot, quy tắc `target` và `style`, cách vẽ, và bỏ mô tả dải chữ. Xem [`storyboard-v1.md`](../../docs/contracts/storyboard-v1.md).
- Vai AI của bước 11 (`storyboard_unit`, `storyboard_shot_fix`, `storyboard_finding_fix`) dùng khuôn `{text, target, style}` mới trong prompt seed của visual-service.
- Dữ liệu cũ đọc thành `[]`: không mất dữ liệu đang chạy nhưng nhãn cũ không hiện lại; đây là chủ đích.
- Mọi lượt AI bước 11 có trường `on_screen_text` đều phải kiểm `target` và `style` trước khi xem trước.
