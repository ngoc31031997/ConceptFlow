# CR-151: Kịch bản hay hơn ở bước 1-7

Thiết kế: [cr-151-script-quality-design.md](../../construction/plans/cr-151-script-quality-design.md). Quyết định: [ADR-0072](../../decisions/ADR-0072-script-quality-story-material-and-polish.md). Việc chia nhỏ: [tasks.html](tasks.html).

## Vấn đề

Kịch bản dựng ra đọc như bài giảng và lặp ý. Dự án thật 335da643 (đề tài "số ngẫu nhiên trong lập trình", 11 beat, 538 giây) được viết bởi một AI chat ngoài rất mạnh, nên model không phải nguyên nhân. Nguyên nhân nằm ở nguyên liệu và cách các bước nối nhau.

## Chẩn đoán

- **Bước 3 Nghiên cứu.** 6 câu hỏi đều thuộc loại "cơ chế nào / vì sao / khác nhau ra sao / hệ quả ở mức khái niệm". 18 dữ kiện đều `type = fact`, đều là định nghĩa hay cơ chế; không có sự cố có thật, ví dụ đời thường, con số gây bất ngờ, ngộ nhận hay phép ví. Có dữ kiện trùng: F01, F02, F03 ("cùng seed thì cùng dãy số"); F04 và F06 ("PRNG là thuật toán, TRNG đo hiện tượng vật lý"); F13 và F18 ("mọi chất lượng ngẫu nhiên nằm ở một seed"). Bước 4 đến 6 bắt mọi khẳng định phải có trong bảng dữ kiện, nên kịch bản chỉ còn cách diễn đạt lại định nghĩa.
- **Bước 4 Câu chuyện.** Chỉ có 3 ô (`central_question`, `core_answer`, `narrative_arc`), một góc kể, không có phương án khác. Mạch kể là một chuỗi giải thích; tình huống game/mật khẩu ở hook bị bỏ từ beat 3; không có hình ảnh hay phép ví xuyên suốt.
- **Bước 5 Beat.** 7 trong 11 beat là "Giải thích cơ chế". "Cao trào" (beat 10) chỉ là tóm tắt. Beat 10 và 11 nói gần giống nhau.
- **Bước 6 Kịch bản.** Kết luận bị nói ba lần (beat 10 và 11; câu "bộ sinh có quy luật vẫn qua được bài kiểm tra phân bố đều" xuất hiện ở beat 6, 10, 11). Thuật ngữ (PRNG/TRNG/QRNG, NIST SP 800-22, SHA-1, PCG, entropy) cho khán giả mà brief ghi "không cần biết lập trình". Giọng brief là "Hài hước" nhưng không có câu nào hài. Câu như "Câu hỏi hay đấy:" và "Đúng vậy," trả lời câu hỏi không ai hỏi. Nhiều câu chép nguyên văn dữ kiện. Mỗi lượt viết một beat gửi khoảng 24.700 ký tự ngữ cảnh.
- **Bước 7 Rà soát.** Sáu nhóm (độ chính xác, nghiên cứu, thời lượng, logic, dễ hiểu sai, sản xuất) đều tìm lỗi. Không nhóm nào hỏi kịch bản có hấp dẫn, có lặp, có khó hiểu với khán giả mục tiêu không.

## Sáu thay đổi (P1 đến P6) và nguyên nhân chúng chữa

| | Thay đổi | Nguyên nhân trong chẩn đoán |
|---|---|---|
| P1 | Dữ kiện có trường `use` (`explain` mặc định, `case`, `everyday`, `surprising_number`, `analogy`) tách khỏi `type`; câu hỏi nghiên cứu tìm cả chất liệu kể chuyện; máy đánh dấu dữ kiện có thể trùng, Creator gộp bằng cờ `keep` | Bước 3: toàn dữ kiện kiểu định nghĩa; F01-F03, F04/F06, F13/F18 trùng; các bước sau chỉ được dùng bảng này |
| P2 | Bước 4: AI đề xuất 2-3 góc kể (góc, tình huống mở, đường dây, lời hứa, bước ngoặt, dữ kiện); Creator chọn hay sửa một góc; rồi mới viết mạch. Câu chuyện có `angle`, `promise`, `through_line`, `angle_options` | Bước 4: một góc, không phương án, hook bị bỏ giữa chừng, không có đường dây |
| P3 | Beat có `viewer_question` (câu người xem mang sang beat sau); luật: không quá 2 beat giải thích liền nhau mà thiếu ví dụ hay sự cố; cao trào là bước ngoặt, không tóm tắt; chỉ một beat nói câu trả lời cốt lõi | Bước 5: 7/11 beat giải thích; cao trào là tóm tắt; beat 10 và 11 giống nhau |
| P4 | Luật viết (kể lại dữ kiện thành lời nói; thuật ngữ theo khán giả của brief; giọng của brief là bắt buộc; không trả lời câu không ai hỏi; không nhắc lại kết luận đã nói) và ngữ cảnh gọn (chỉ dữ kiện của beat, tóm tắt câu chuyện kèm đường dây, dàn beat, lời thoại hai beat kề) | Bước 6: thuật ngữ, giọng, câu thừa, chép dữ kiện, 24.700 ký tự mỗi lượt |
| P5 | Rà soát thêm ba nhóm `engagement`, `repetition`, `jargon`; máy kiểm câu lặp giữa các beat, không gọi AI | Bước 7: chỉ tìm lỗi; kết luận nói 3 lần mà không nhóm nào bắt |
| P6 | "Đọc lại cả bài" ở bước 6: một lượt AI qua cả bài trả từng thay đổi kèm lý do; xem trước, Creator áp dụng một phần; không đổi câu Creator viết, không đổi mã dữ kiện của câu | Bước 6: các câu viết từng beat không thấy nhau nên lặp và lệch giọng; cần một lượt nhìn cả bài |

Ngoài phạm vi: hướng dẫn giọng riêng của kênh, hình ảnh (bước 8 trở đi), đo thời gian model thật.

## Các điểm mở

Xem mục 13 của file thiết kế.
