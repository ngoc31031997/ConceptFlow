# CR-127 — Vật liệu và hướng dẫn bộ vẽ lưu trong database

Trạng thái: thiết kế, chờ Creator duyệt (2026-12-02). Quyết định kiến trúc: [ADR-0056](../../decisions/ADR-0056-material-profiles-and-drawer-guides-in-rendering-db.md). Hợp đồng: [`illustration-library-v1.md`](../../../docs/contracts/illustration-library-v1.md).

## Vấn đề

AI vẽ hình minh hoạ viết `<Shape material="paper">`. `MaterialName` trong `services/rendering/remotion_project/src/conceptflow-mini/kits.ts` chỉ có 13 tên (matte, glossy, metal, glass, skin, fur, fabric, wood, stone, organic, leaf, liquid, emissive), nên `tsc` từ chối (TS2322) và hình không dựng được. Bộ vật liệu quá hẹp so với vật thật cần vẽ (giấy, nhựa, bê tông, tuyết…). Câu chữ hướng dẫn linh kiện của bộ vẽ cũng nằm cứng trong file `.txt`, Creator không sửa được khi AI cứ dùng sai.

## Mục tiêu

1. Mở rộng bộ vật liệu từ 13 lên 32.
2. Lưu hồ sơ từng vật liệu và câu chữ hướng dẫn linh kiện của bộ vẽ trong `rendering-db`; sửa được ở trang **Cài đặt · Vật liệu**.
3. Những danh sách còn nằm trong code (mood, dáng người, bộ xương, view của Mechanism, motion của Part…) có hướng dẫn cho AI tự sinh từ một nguồn duy nhất trong code, kèm test chống lệch và luật kiểm tĩnh.
4. Lỗi dùng sai giá trị (hình lẫn shot) báo tiếng Việt kèm danh sách giá trị hợp lệ, không âm thầm rơi về `matte`.

## Quyết định của Creator

- Trang riêng `/settings/materials` (Cài đặt · Vật liệu), đồng thời chứa trình sửa câu chữ hướng dẫn bộ vẽ.
- Câu chữ hướng dẫn lưu ở bảng riêng của `rendering-db`, không ở thư viện prompt của llm-service.
- 32 vật liệu hệ thống đều sửa được, có nút **Khôi phục mặc định**.
- Phía viết shot (storyboard) nằm trong phạm vi: phần CÁCH GỌI liệt kê giá trị cho phép, các mục có sẵn của kit trong danh mục, và luật kiểm tĩnh tiếng Việt trên code shot.
- Mood, PersonPose, skeleton/bones, view của Mechanism, motion của Part, shader… giữ trong code (mỗi giá trị có code vẽ riêng).
- 19 vật liệu mới: paper, cardboard, plastic, rubber, leather, ceramic, clay, concrete, brick, sand, soil, snow, ice, crystal, smoke, fire, feather, scales, bone. Kim loại (vàng, đồng thau, thép, bạc) đều dùng `metal`, phân biệt bằng màu.

## Phạm vi

- Bảng `materials` và `drawer_guides` ở `rendering-db`, nạp 32 vật liệu hệ thống và hai văn bản hướng dẫn mặc định lúc khởi động.
- API quản lý vật liệu và hướng dẫn (xem hợp đồng), qua api-gateway không đổi.
- rendering đọc bảng vật liệu và truyền `materials` cùng `kit` vào Remotion ở mọi lần dựng.
- Hồ sơ vật liệu mượn kênh có sẵn của kit (specular, texture), không đổi lược đồ kit.
- `<Shape>` ném lỗi tiếng Việt kèm danh sách tên hợp lệ khi gặp vật liệu lạ; luật kiểm tĩnh bắt trước khi dựng.
- Trang web Cài đặt · Vật liệu: danh sách, thêm, sửa, xoá, khôi phục; sửa hai văn bản hướng dẫn (hình, nền) với biến cho phép.
- Test chống lệch giữa danh sách trong code và hướng dẫn sinh ra.

## Ngoài phạm vi

- Vật liệu cần một hiệu ứng vẽ mới (shader, bề mặt khác hẳn) vẫn phải viết code; Creator chỉ tạo được vật liệu bằng cách phối kênh specular/texture có sẵn.
- Mood, dáng, bộ xương, view, motion không sửa được từ giao diện; thêm giá trị mới là việc của code.
- Dữ liệu hình cũ không migrate: hình đã lưu dùng tên vật liệu sai hoặc cũ, Creator tự sửa trên giao diện.
- Không đổi lược đồ kit (4 nơi: TS, Python, Go, web), không đổi hợp đồng của llm-service, visual-service hay message `render_scenes` của RabbitMQ.
- Không đổi tên vật liệu sau khi tạo; không có trang đa ngôn ngữ cho nhãn.

## Hình dạng dữ liệu và route

Chốt trong ADR-0056 và `docs/contracts/illustration-library-v1.md` (mục Vật liệu, Hướng dẫn bộ vẽ). Các task code theo đúng hai tài liệu đó, không tự suy diễn.

## Tiêu chí hoàn thành

- 32 vật liệu dựng được, không lỗi `tsc`; `<Shape material="paper">` qua.
- Sửa hồ sơ một vật liệu ở UI thì lần dựng sau thấy đổi, không cần build lại Remotion.
- Dùng tên vật liệu lạ: hình bị từ chối với lỗi tiếng Việt có danh sách hợp lệ.
- Xoá vật liệu đang dùng trả `409` kèm danh sách hình/tài sản dùng nó.
