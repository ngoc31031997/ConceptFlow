# Beat sheet: API của bước 5 (`/v1`)

Bước Beat sheet (authoring-service) chia câu chuyện đã duyệt thành các beat, giữ thứ tự và thời lượng của chúng, theo hai giai đoạn: **bộ khung** (code dựng từ câu chuyện, không gọi AI: chức năng và dữ kiện của từng beat, Creator duyệt) rồi **nội dung** (AI viết từng beat một, theo thứ tự, từ bộ khung đã duyệt). Mọi đường dẫn nằm dưới `/v1` (ADR-0008) qua api-gateway; chỉ thêm trường thì giữ `/v1`. Mã tương ứng: `services/authoring-service/internal/domain/beat.go` và `beat_sheet_store.go` (kiểu, đọc câu trả lời AI, kiểm cấu trúc), `internal/application/beat_*.go`, `internal/adapters/http/beat.go`, `internal/adapters/postgres/beat_sheet_repository.go`.

## Bảng `project_beat_sheet` và `project_beat`

`project_beat_sheet` giữ phần chung của cả bảng, một dòng một dự án; `project_beat` giữ các beat, mỗi beat một dòng. Khi đổi cả bảng (dựng bộ khung, AI viết cả bảng, đổi thứ tự), một giao dịch ghi lại sheet và mọi beat. Bước này không dùng bảng `review_units` và không đi qua API đơn vị chung `/units/…`.

`project_beat_sheet`:

| Cột | Kiểu | Ý nghĩa |
|---|---|---|
| `project_id` | text, khoá | |
| `next_seq` | int | số của khoá kế tiếp (`b1`, `b2`…; khoá bền, không dùng lại, đổi thứ tự không đổi khoá) |
| `skeleton_approved` | bool | bộ khung đã duyệt chưa |
| `rebalanced` | int | số beat bị cân lại thời lượng ở lần viết nội dung gần nhất |
| `updated_at` | timestamptz | |

`project_beat` (xoá theo `project_beat_sheet`; tối đa 20 beat mỗi dự án):

| Cột | Kiểu | Ý nghĩa |
|---|---|---|
| `project_id`, `beat_key` | text, khoá | khoá bền của beat (`b1`…) |
| `position` | int, duy nhất theo dự án | thứ tự video chạy, từ 1 |
| `fn`, `title`, `goal`, `content`, `next`, `step` | text | nội dung beat |
| `facts` | text[] | mã dữ kiện beat dùng |
| `viewer_question` | text | câu hỏi người xem mang sang beat sau, tối đa 300 ký tự; mặc định rỗng (beat cũ và Payoff cuối); Creator sửa được và vào `creator_fields` khi Creator viết |
| `dur` | int | số giây (5 đến 600) |
| `status` | text | `pending` hoặc `approved` |
| `creator_fields` | text[] | các trường Creator đã viết |
| `redo_count` | int | |
| `story_hash` | text | băm câu chuyện lúc AI viết beat |
| `updated_at` | timestamptz | |

`step` là dòng của câu chuyện mà beat dựng từ đó (rỗng với beat Creator tự thêm); beat của bộ khung chưa có `goal` và `content`. `status` là `pending` hoặc `approved`; `creator_fields` là các trường Creator đã viết, AI giữ khi viết lại. `story_hash` là băm của câu chuyện lúc AI viết beat: khác băm của câu chuyện đã duyệt hiện nay thì `stale = true` ở `GET /beats`. `fn` là một trong `Hook`, `Đặt vấn đề`, `Giải thích cơ chế`, `Cao trào`, `Mở rộng hệ quả`, `Payoff`; `dur` là số giây (5 đến 600). Bước xong khi có beat và mọi beat đã duyệt (`status` của màn).

Bước Viết kịch bản ghi `input_ref = beat:<key>` và băm md5 của tám trường nội dung (`fn`, `title`, `goal`, `content`, `facts`, `dur`, `next`, `step`; không tính trạng thái duyệt), cộng `viewer_question` **chỉ khi không rỗng** (lời thoại của beat cũ không thành "cũ" khi nâng cấp) vào mỗi đơn vị lời thoại; lời thoại viết từ một beat mà nội dung đã đổi hiện là cũ.

Sửa, làm lại, duyệt từng beat: `PUT /v1/projects/{id}/beats/{key}` với `{"fields":{…}}` gồm một hay nhiều trong `title`, `goal`, `content`, `next` (chữ), `fn`, `dur` (số giây, chuỗi số), `facts` (`"F01, F02"`, mã dữ kiện đang giữ), `viewer_question` (chữ); `POST …/beats/{key}/redo` (AI viết riêng beat đó, đọc các beat còn lại và ngân sách thời lượng; dùng cả cho beat của bộ khung chưa có nội dung; chức năng và dữ kiện giữ nguyên, phần chữ Creator đã viết được thả ra, thời lượng Creator đã đặt giữ; cần bộ khung đã duyệt, và nếu đó là beat cuối chưa viết thì tổng thời lượng được đưa vào mục tiêu); `POST …/beats/{key}/approve` (cần có mục tiêu) và `…/unapprove`; `GET …/beats/{key}/impact` (lời thoại đã viết cho beat). Mỗi lệnh trả toàn bộ state như `GET /beats`. Trường nào đổi giá trị thì thành của Creator (`mine`) và AI giữ khi viết lại cả bảng; beat sửa xong về chờ duyệt.

## Đường dẫn

| Phương thức | Đường dẫn | Việc |
|---|---|---|
| GET | `/v1/projects/{id}/beats` | Toàn màn: `status`, `story_approved`, `phase` (`empty`, `skeleton`, `content`), `unwritten` (số beat chưa có nội dung), `rebalanced`, `beats[]` (kèm `viewer_question`, `status`, `mine[]`, `stale`, `only_must[]`: dữ kiện bắt buộc chỉ beat này giữ, `no_fact`: beat không phải Hook mà không có dữ kiện), `facts[]` (dữ kiện nghiên cứu đang giữ), `input` (`{topic, brief, brief_approved, story}`: đề tài, brief đã duyệt và câu chuyện đã duyệt đúng như prompt nhận, để Creator xem trước khi gọi AI; rỗng khi câu chuyện chưa duyệt), `checks[]` (`{ok,text}`, chỉ cảnh báo; ở giai đoạn bộ khung: beat đầu là Hook, beat cuối là Payoff, dữ kiện bắt buộc; ở giai đoạn nội dung: tổng thời lượng, hook ≤ 20 s, dữ kiện bắt buộc, mục tiêu, beat cuối là Payoff, không quá hai beat `Giải thích cơ chế` liền nhau mà không dữ kiện nào có `use` khác `explain`, `Cao trào` không giống `Payoff`, chỉ một beat chứa câu trả lời cốt lõi), `total_seconds`, `target_label` |
| POST | `/v1/projects/{id}/beats/skeleton` | Dựng (hay dựng lại) bộ khung từ câu chuyện đã duyệt, không gọi AI: một Hook (từ `question`), mỗi dòng của `chain` một beat mang dữ kiện của dòng đó, một Payoff (từ `payoff`). Thay các beat đang có; bộ khung dựng ra chưa duyệt; trả state. `409` khi bộ khung đã duyệt và bảng còn beat (xoá hết beat thì cờ duyệt được xoá, dựng lại được) |
| POST | `/v1/projects/{id}/beats/skeleton/approve` | Duyệt bộ khung (chức năng và dữ kiện của các beat); từ đó AI mới viết nội dung. `400` khi chưa có beat; trả state |
| POST | `/v1/projects/{id}/beats/generate` | AI viết nội dung của các beat, mỗi beat một lượt gọi theo thứ tự, body `{"note":"","only_unwritten":false}` tuỳ chọn (`only_unwritten:true` chỉ viết các beat chưa có nội dung, beat đã viết giữ nguyên); trả state. Mỗi lượt thấy bộ khung, các beat đã viết và ngân sách thời lượng; chức năng và dữ kiện giữ như đã duyệt, phần Creator đã viết giữ giá trị. Khi không còn beat nào chưa viết, code đưa tổng thời lượng vào khoảng mục tiêu (co giãn theo tỉ lệ, làm tròn 5 giây, Hook ≤ 20 giây; thời lượng Creator đã đặt và beat đã duyệt giữ nguyên; ghi số beat đã đổi vào `rebalanced`). Chỉ lưu khi mọi beat đã viết xong; mọi beat về chờ duyệt. `409` khi bộ khung chưa duyệt |
| POST | `/v1/projects/{id}/beats` | Thêm beat sau `after` (`""` khi bảng trống), body `{"after":"b1","blank":false,"note":""}`; `blank:true` thêm beat trống, không cần AI; trả state |
| PUT | `/v1/projects/{id}/beats/order` | Đổi thứ tự, body `{"order":["b2","b1"]}` nêu mỗi beat đúng một lần; trả state |
| DELETE | `/v1/projects/{id}/beats/{key}` | Xoá beat; trả state |

Lượt AI nhận header `X-Operation-Id` và ghi nhận dưới kind `beat_sheet` (cả bảng) và `beat` (thêm, làm lại một beat), để trang khác theo dõi và huỷ.

## Model AI của bước

Các lượt AI chạy trên model Creator chọn cho bước, lưu theo project ở khoá `beat_sheet` của `PUT /v1/projects/{id}/authoring/models` (đọc lại ở `beat_sheet_model` của `GET …/authoring`); rỗng là model mặc định của máy chủ. Mặc định theo bước đặt ở Cài đặt · Model AI, khoá `beat_sheet`.

## Mã lỗi

| Mã | Khi |
|---|---|
| `400` | Sửa trường lạ, chức năng lạ, thời lượng ngoài khoảng, mã dữ kiện không có, tên trống; duyệt beat không mục tiêu; thứ tự không nêu đủ beat; bảng đã đủ 20 beat; thêm beat không nêu `after` khi bảng đã có beat |
| `404` | Beat không có |
| `409` | Câu chuyện chưa duyệt, bộ khung chưa duyệt khi cần AI viết (cả bảng, thêm hay làm lại một beat), bộ khung đã duyệt khi dựng lại, hoặc project không còn là bản nháp |
| `502` | Câu trả lời của AI cho một beat không đọc được sau hai lần thử (JSON hỏng, thiếu mục tiêu hay nội dung, chức năng lạ, thời lượng ngoài khoảng, trích dữ kiện lạ), hoặc không có cách chia thời lượng cho tổng khớp mục tiêu; không lưu gì |
| `503` | Chưa cấu hình AI |

## Lượt chạy AI (ADR-0052)

Hai lượt AI một beat chạy qua lượt chạy có xem trước của authoring-service, `/v1/projects/{id}/ai-runs`, theo [`ai-runs-v1.md`](ai-runs-v1.md). Điểm dừng xem trước của từng lượt, sau khi câu trả lời đã đọc và ghép với bộ khung và phần Creator viết, trước mọi lần lưu: `POST /beats/{key}/redo` → `{key, beat}`; `POST /beats` (`blank: false`) → `{after, beat}`; `beat` là `{fn, title, goal, content, facts, dur, next, step, viewer_question}` như sẽ lưu (chưa cân lại độ dài cả bảng). `POST /beats/generate` viết nhiều beat liên tiếp, mỗi beat đọc beat vừa viết, nên không đi qua lượt chạy: chạy hàng loạt lưu luôn kết quả, không xem trước; extension xếp mỗi beat chưa có nội dung một mục hàng đợi gọi `/beats/{key}/redo`.

## Câu hỏi người xem và luật cấu trúc

Prompt `beat_sheet` nhận `{{story}}` có thêm góc, đường dây, lời hứa và bước ngoặt (khi câu chuyện có), và `{{facts}}` có cột `use`. Reply của AI cho mỗi beat thêm `viewer_question`; thiếu thì lưu rỗng, không làm hỏng reply. Chỉ thêm trường nên giữ `/v1`; bên đọc cũ bỏ qua `viewer_question`. Thiết kế: [design](../../aidlc-docs/construction/plans/cr-151-script-quality-design.md); quyết định: [ADR-0072](../../aidlc-docs/decisions/ADR-0072-script-quality-story-material-and-polish.md).
