# ADR-0072: Chất liệu kể chuyện ở bước 3, chọn góc kể ở bước 4, đọc lại cả bài ở bước 6

## Status
Proposed

## Date
2026-12-15

## Stage
Application Design (CR-151)

## Context
Dự án thật 335da643 (đề tài "số ngẫu nhiên trong lập trình", 11 beat, 538 giây) cho kịch bản đọc như bài giảng và lặp ý, dù lời thoại do một AI chat ngoài rất mạnh viết, nên model không phải nguyên nhân:

- Bước 3 cho 18 dữ kiện đều `type = fact` và đều là định nghĩa hay cơ chế; không sự cố có thật, ví dụ đời thường, con số bất ngờ hay phép ví. Ba nhóm dữ kiện trùng nhau (F01-F03, F04/F06, F13/F18). Các bước sau chỉ được dùng bảng này, nên chỉ còn cách diễn đạt lại định nghĩa.
- Bước 4 chỉ có ba ô và một góc kể; mạch là chuỗi giải thích, tình huống mở bị bỏ từ beat 3, không có đường dây.
- Bước 5 có 7/11 beat giải thích; cao trào là tóm tắt; beat 10 và 11 gần giống nhau.
- Bước 6 nói kết luận ba lần, dùng thuật ngữ cho khán giả "không cần biết lập trình", giọng "Hài hước" không có câu hài, có câu trả lời câu không ai hỏi; mỗi lượt gửi khoảng 24.700 ký tự ngữ cảnh. Các lượt viết từng beat không thấy nhau nên lặp.
- Bước 7 chỉ có sáu nhóm tìm lỗi, không nhóm nào hỏi hấp dẫn, lặp hay thuật ngữ.

## Options Considered

### Chất liệu kể chuyện: tách `use` khỏi `type`, hay mở rộng `type`
- **A (chọn):** thêm trường `use` (`explain`, `case`, `everyday`, `surprising_number`, `analogy`), giữ `type` cho mức chắc chắn. Hai trục độc lập: một sự cố có thật có thể là `fact` hay `hypothesis`. Dữ kiện cũ mặc định `explain`.
- **B:** thêm `case`, `everyday`… vào `type`. Trộn hai câu hỏi (chắc chắn đến đâu, dùng làm gì) vào một trường; mọi nơi đọc `type` (xác minh nguồn, bước sau) phải học thêm giá trị.

### Góc kể: chọn trước mạch, hay để AI tự chọn trong lượt viết mạch
- **A (chọn):** một lượt riêng đề xuất 2-3 góc (góc, tình huống mở, đường dây, lời hứa, bước ngoặt, dữ kiện); Creator chọn hay sửa một; mạch viết từ góc đó. Quyết định sáng tạo quan trọng nhất đến tay Creator trước khi tốn lượt viết mạch; đường dây và lời hứa thành ô lưu, các bước sau đọc được.
- **B:** `story_frame` tự chọn góc như hiện nay. Không có phương án để so, không có đường dây lưu lại.

### Viết lời thoại: từng beat, hay cả bài một lượt
- **A (chọn):** giữ viết từng beat (mỗi lượt dùng ngữ cảnh gọn: dữ kiện của beat, tóm tắt câu chuyện, dàn beat, lời thoại hai beat kề), rồi thêm **một lượt đọc lại cả bài** trả từng thay đổi kèm lý do, có xem trước, Creator áp dụng một phần.
- **B:** viết cả bài một lượt. Lời thoại không có điểm dừng giữa chừng, một lỗi làm hỏng cả bài, bài dài vượt context, và Creator không thấy từng câu đổi vì sao.
- **C:** chỉ siết prompt từng beat. Không chữa được lặp giữa các beat vì mỗi lượt không thấy beat xa.

### Dữ kiện trùng và câu lặp: máy, hay AI
- **A (chọn):** máy kiểm bằng chuẩn hoá chữ và độ trùng tiếng (ngưỡng ở design mục 2 và 3), không gọi AI. Kết quả lặp lại được, không tốn lượt, và đặt được vào "máy đã kiểm" để AI rà soát không báo lại. Máy chỉ **đánh dấu**: dữ kiện trùng do Creator gộp bằng cờ `keep` đã có; câu lặp là mục rà soát Creator sửa hay chấp nhận.
- **B:** nhờ AI tìm trùng. Tốn lượt, kết quả đổi theo lần chạy, và không bắt được cặp xa nhau trong bài dài một cách đáng tin.
- Giới hạn của A: chỉ bắt lặp gần nguyên văn; lặp **ý** bằng chữ khác để AI báo ở nhóm `repetition`.

### Áp dụng "Đọc lại cả bài"
- **A (chọn):** server áp dụng đúng các `line_ids` Creator chọn, đọc lại preview của lượt chạy và kiểm lại từng câu so với chữ hiện tại. Không bao giờ đổi câu Creator viết (cờ `mine` theo từng câu) hay mã dữ kiện của câu.
- **B:** áp dụng tất cả hay không gì cả qua `/ai-runs/{rid}/apply`. Creator phải bỏ cả đề xuất vì một thay đổi họ không muốn.

## Decision
- Chọn A ở cả năm mục.
- Thêm trường (đều additive, dữ kiện cũ đọc ra mặc định): dữ kiện `use`; câu chuyện `angle`, `angle_hook`, `angle_turn`, `promise`, `through_line`, `angle_options`; beat `viewer_question`; câu lời thoại `mine`. Chọn hay sửa góc là sửa ô của câu chuyện: về `pending` khi băm đổi, beat viết từ câu chuyện cũ hiện "cũ". Băm chỉ gồm trường mới khi chúng không rỗng, nên dự án cũ không đổi băm.
- Thêm hai vai prompt `story_angles` và `script_polish`; đổi chữ `research_questions`, `research_prompt`, `story_frame`, `beat_sheet`, `script_writer`, `script_review`.
- Thêm ba nhóm rà soát `engagement`, `repetition`, `jargon`.
- Route mới: `POST /story/angles`, `POST /story/angle`, `POST /script/polish`, `POST /script/polish/apply`. Chi tiết: [design](../construction/plans/cr-151-script-quality-design.md) và các hợp đồng `research-v1`, `story-structure-v1`, `beat-sheet-v1`, `script-v1`, `script-lock-v1`.
- Phiên bản chốt: các trường mới chỉ thêm vào `story`, `facts`, `beat:{k}` khi có giá trị; visual-service đọc theo khoá nên không đổi.

## Consequences
- Creator có thêm hai việc nhỏ (chọn góc ở bước 4, đọc lại cả bài ở bước 6), mỗi việc kèm một lượt AI mới; đổi lại bỏ phần lớn lặp và cho Creator quyết định sáng tạo trước khi tốn lượt viết.
- Mỗi lượt viết beat gọn hơn nhiều (bỏ phần lớn 24.700 ký tự), nhưng bài chỉ được nhìn tổng thể ở lượt đọc lại; chất lượng cuối phụ thuộc lượt đó.
- "Đọc lại cả bài" cần cả bài vừa context của model; bài rất dài báo lỗi rõ thay vì cắt, và cần cách chia nhóm sau nếu gặp.
- `mine` theo từng câu phải được ghi ở mọi đường sửa tay lời thoại; dữ kiện cũ coi mọi câu của beat có `creator_fields = ["lines"]` là của Creator, nên chức năng đó ít tác dụng với dự án cũ đã sửa tay.
- Ngưỡng máy kiểm là giá trị khởi đầu; sai ngưỡng làm bắt thừa (Creator bỏ qua huy hiệu) hay sót (AI nhóm `repetition` bù một phần).
- Prompt seed đổi nên phải xây lại authoring-service để seeder upsert, và kiểm không có prompt Creator đang bật đè.
