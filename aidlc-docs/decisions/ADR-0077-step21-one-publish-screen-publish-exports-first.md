# ADR-0077: Bước 21 là một màn "Đăng lên YouTube"; bấm Đăng thì xuất gói trước rồi đăng

## Status
Accepted (Creator chốt 2026-12-16). Thay mục 5 "Màn hình" của [ADR-0076](ADR-0076-delivery-publish-only-export-is-the-lock.md). Các mục 1–4 của ADR-0076 giữ nguyên: điều chặn xuất, xuất là chốt, sửa sau khi bàn giao, AI viết metadata và prompt thumbnail.

## Date
2026-12-16

## Stage
Application Design (CR-157, bước 21 Đăng lên YouTube)

## Context
Theo ADR-0076, màn bước 21 có ba khối theo việc: Nội dung đăng, Gói bàn giao và Đăng YouTube. Khi dùng, Creator thấy màn vẫn rối: khối Gói bàn giao có bảng file kèm SHA-256 và lịch sử phiên bản, các ô chọn đầu ra, nút báo cáo QC cuối, ô credits thêm. Creator cũng không biết phải xuất gói trước khi đăng; nếu bấm Đăng khi chưa xuất, màn chỉ báo lỗi. Creator chốt (2026-12-16):
- bước 21 là một màn "Đăng lên YouTube" gọn, giống màn đăng cũ;
- màn gồm: video bên trái; bên phải theo thứ tự Kênh → AI viết giúp → Tiêu đề, Mô tả, Tag → Thumbnail (prompt AI kèm nút sao chép, tải ảnh lên, chọn khung từ video) → Phụ đề (gập lại, vẫn sửa được từng dòng) → Hiển thị và lịch đăng → Đăng (một lần xác nhận) → liên kết nhỏ "Tải gói về máy (zip)";
- bấm Đăng khi gói chưa xuất hoặc đã sửa sau lần xuất thì máy tự xuất gói rồi đăng;
- nút AI gộp chạy hai prompt có sẵn nối tiếp nhau trên giao diện (metadata, rồi prompt thumbnail); prompt không đổi.

Bỏ khỏi giao diện: bảng file của gói (SHA, lịch sử phiên bản), ô chọn đầu ra, khối Gói bàn giao riêng, nút báo cáo QC cuối, ô credits thêm. Credits tự sinh từ giấy phép nhạc vẫn được nối vào mô tả.

## Options Considered
Về cách đăng khi gói chưa xuất:
- **Nối xuất rồi đăng ở phía server (đã chọn).** Visual-service ghi một lượt đăng "chờ xuất" (`awaits_export`); khi lượt xuất khoá được bản nháp thành bản bàn giao thì mới gửi lệnh tới orchestrator. Một lần bấm, một lượt ghi nhận.
  - Strengths: đóng tab giữa chừng không để lại gói đã xuất mà chưa đăng; trạng thái đọc từ server, mọi màn đều thấy cùng một việc đang chờ.
  - Trade-offs: visual-service giữ thêm một trạng thái chờ và phải xử lý mọi đường kết thúc (lỗi xuất, huỷ, hết thời hạn).
- **Nối xuất rồi đăng ở phía giao diện (bị loại).** Giao diện gọi xuất, rồi khi xuất xong gọi đăng.
  - Trade-offs: đóng tab giữa chừng thì gói được xuất nhưng không bao giờ đăng; không có lượt đăng nào được ghi lại cho việc đang dở.

Về hai nút AI:
- **Giữ hai prompt có sẵn, nối tiếp trên giao diện (đã chọn).** Không đổi nội dung prompt; nút AI gộp chạy `metadata` rồi `thumbnail`, mỗi bước có xem trước và áp dụng theo ADR-0052.
  - Strengths: không đổi wording prompt đã duyệt, không phải seed lại.
  - Trade-offs: hai lượt AI chạy nối tiếp, lâu hơn một lượt; nếu bước thứ hai lỗi thì bước thứ nhất đã xem trước vẫn còn.
- **Một prompt gộp mới (bị loại).** Creator từ chối vì cần viết lại wording và phải duyệt lại.

## Decision
1. **Một màn "Đăng lên YouTube"** theo thứ tự Creator chốt ở Context. Bỏ khỏi màn: bảng file gói, lịch sử phiên bản, ô chọn đầu ra, khối Gói bàn giao riêng, nút báo cáo QC cuối, ô credits thêm. Liên kết "Tải gói về máy (zip)" nằm dưới nút Đăng.
2. **Bấm Đăng khi có bản nháp** (`POST /v1/projects/{id}/delivery/publish`):
   - áp dụng cùng quy tắc như trước: một lượt chưa xong thì `409 publish_running`; đã đăng thì cần `confirm_republish` (`republish_not_confirmed`);
   - chọn đầu ra `youtube` trong bản nháp và giữ nguyên zip;
   - khi còn điều chặn xuất thì `409 checks_failed` (kèm `checks[]`) và không ghi gì;
   - nếu chưa có lượt xuất đang chạy cho bản nháp thì bắt đầu xuất; nếu lượt xuất đang chạy thì không xuất lại;
   - ghi một lượt đăng `pending` với `awaits_export = true` cho bản nháp; **chưa gửi gì tới orchestrator**.
   - Lượt xuất gửi lỗi (`502`) thì không ghi lượt đăng nào.
3. **Khi lượt xuất khoá được bản nháp thành bản bàn giao**, các lượt đăng đang chờ của bản đó được gửi tới orchestrator đúng một lần (cờ `awaits_export` xoá nguyên tử). Orchestrator từ chối thì lượt ghi `failed` với "Không gửi được lệnh đăng: …".
4. **Kết thúc của lượt chờ khi xuất không thành:**
   - lượt xuất `failed` (kể cả "Gói không trọn vẹn") hoặc khoá bản bàn giao lỗi: lượt đăng chờ `failed` với "Xuất gói lỗi: <lý do>";
   - huỷ lượt xuất: lượt đăng chờ `cancelled` với "Đã huỷ lượt xuất gói nên không đăng";
   - lượt xuất không khoá được bản trong thời hạn `DELIVERY_EXPORT_TIMEOUT`: lượt đăng chờ `failed` với "Xuất gói không xong trong thời hạn".
   - Mọi lần đọc trạng thái màn đều xét lại các lượt đang chờ, nên không lượt nào treo mãi.
5. **Trạng thái màn** (`GET /`): `can_publish` đúng khi có bản nháp, cổng QC mở, không còn điều chặn xuất, không có lượt xuất hay lượt đăng đang chạy. Khi `can_publish` đúng và có bản nháp thì `needs_export = true`: bấm Đăng sẽ xuất trước. Nếu không đăng được thì `publish_blocker` ghi lý do bằng tiếng Việt.
6. **Nút AI gộp** trên giao diện chạy `POST /metadata/ai` rồi `POST /thumbnail/prompt`, mỗi bước có xem trước và áp dụng riêng theo ADR-0052. Prompt `delivery_metadata` và `thumbnail_design` không đổi.

## Rationale
Lỗi lớn nhất của cách cũ là phụ thuộc vào Creator nhớ xuất trước khi đăng. Đưa việc nối xuất và đăng về server làm một hành động của Creator thành một lượt ghi có thể kiểm tra được: khi đóng tab, gói đã xuất hoặc lượt đăng đang chờ đều còn trong DB và hiện đúng trạng thái. Giữ hai prompt có sẵn giữ nguyên wording đã được duyệt, nên thay đổi chỉ nằm ở giao diện và ở luồng server. Màn gọn theo đúng thứ tự Creator làm khi đăng video.

## Consequences
- **Positive**: một màn, một nút Đăng; đóng tab không làm mất việc đăng; mọi lỗi xuất hay đăng đều có lý do ghi trong lượt đăng.
- **Negative / Accepted Trade-offs**:
  - visual-service có thêm trạng thái `awaits_export` và phải xử lý các đường kết thúc của lượt chờ;
  - lượt đăng chờ xuất có thể kết thúc `failed` hoặc `cancelled` sau khi Creator đã bấm Đăng, nên màn phải hiện lý do;
  - bấm Đăng không còn trả `409 delivery_unexported` hay `delivery_not_locked` khi có bản nháp; thay vào đó máy xuất trước.
- **Follow-ups**: không có.

## Related
- Contracts: `docs/contracts/delivery-manifest-v1.md`, `docs/contracts/ai-runs-v1.md`.
- ADR-0076 (mục 5 được thay bởi ADR này), ADR-0068, ADR-0067, ADR-0052, ADR-0063.
