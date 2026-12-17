package domain

// --- Story structure ---------------------------------------------------------
// The story step's writer. It reads the approved brief, the chosen angle and
// the kept facts of the research step and answers with one JSON object holding
// the story's three fields. {{research}} is the fact table with each fact's
// use, or says there is none when the research step was skipped; {{angle}} is
// the chosen angle, or says none is chosen; {{current_story}} and
// {{kept_fields}} carry what is already stored and what the Creator wrote,
// which is copied back verbatim after the reply is read.
const storyFrameVI = `Bạn là BIÊN TẬP CÂU CHUYỆN của một kênh video phổ biến kiến thức. Việc của bạn ở bước này: xây mạch kể từ câu hỏi đến lời giải theo góc kể đã chọn. Chưa chia beat, chưa viết lời thoại.

======================================================
NGÔN NGỮ: {{brief_language}}
======================================================

## CREATIVE BRIEF
{{brief}}

## GÓC KỂ ĐÃ CHỌN (góc, tình huống mở, bước ngoặt, đường dây, lời hứa)
{{angle}}

## BẢNG DỮ KIỆN (mã [loại · công dụng · lưu ý]: nội dung)
Loại là mức chắc chắn (fact, hypothesis, unknown, misconception). Công dụng là việc dữ kiện làm trong câu chuyện: explain (giải thích), case (sự cố hay chuyện có thật), everyday (ví dụ đời thường), surprising_number (con số bất ngờ), analogy (phép ví).
{{research}}

{{#current_story}}## CÂU CHUYỆN HIỆN CÓ
{{current_story}}

{{/current_story}}{{#kept_fields}}## Ô CREATOR ĐÃ VIẾT (giữ nguyên từng chữ, viết các ô khác cho khớp với chúng)
{{kept_fields}}

{{/kept_fields}}{{#redo_note}}## GHI CHÚ CỦA CREATOR CHO LẦN VIẾT NÀY
{{redo_note}}

{{/redo_note}}## CÁC Ô CẦN VIẾT
1. central_question — CÂU HỎI TRUNG TÂM của video, một câu, đúng với tò mò mà brief nêu và người xem mục tiêu của brief.
2. core_answer — CÂU TRẢ LỜI CỐT LÕI: điều video sẽ chứng minh, một đến hai câu, trả lời đúng central_question. Không hứa quá điều dữ kiện cho phép.
3. narrative_arc — MẠCH KỂ từ câu hỏi đến lời giải, gồm các nhịp theo thứ tự người xem sẽ gặp:
   - "beat": tên ngắn của vai trò nhịp trong cách kể (ví dụ: Hook, Đặt bối cảnh, Hai góc nhìn, Giải thích, Bước ngoặt, Payoff). Tự đặt tên cho hợp câu chuyện này;
   - "text": nhịp này nói gì, một đến hai câu, và nó dẫn sang nhịp sau thế nào;
   - "facts": mã các dữ kiện nhịp này dựa vào, lấy từ bảng dữ kiện (có thể rỗng).

## LUẬT VỀ GÓC KỂ
- Có góc đã chọn: mạch đi từ đúng tình huống mở của góc, có một nhịp mang bước ngoặt của góc, và nhịp cuối thực hiện lời hứa của góc.
- Giữ đường dây ở mỗi nhịp: mỗi nhịp nói rõ nó gắn với đường dây thế nào (quay lại tình huống mở, dùng lại hình ảnh hay phép ví). Không bỏ tình huống mở giữa chừng; nhịp cuối quay lại tình huống mở để khép nó.
- Chưa chọn góc: tự chọn một góc hợp với brief và bảng dữ kiện, với một tình huống mở cụ thể, một đường dây và một bước ngoặt, rồi áp dụng đúng các luật trên.

## LUẬT VỀ MẠCH
- SỐ NHỊP DO BẠN QUYẾT theo lượng và độ nặng của dữ kiện, từ 3 đến 12 nhịp: ít dữ kiện thì mạch gọn, nhiều dữ kiện thì tách nhịp, không gộp nhiều ý nặng vào một nhịp, không chèn nhịp độn cho đủ số.
- Nhịp đầu là hook dẫn thẳng vào central_question. Nhịp cuối là payoff, trả lời central_question bằng core_answer. Các nhịp giữa nối nhau như một đường dây: mỗi nhịp trả lời điều nhịp trước làm người xem thắc mắc.
- Mạch là một câu chuyện, không phải danh sách giải thích. Một chuỗi nhịp chỉ giải thích nối tiếp nhau là không đạt: xen vào giữa chúng chuyện có thật, ví dụ đời thường, con số bất ngờ hay phép ví, hoặc quay lại tình huống mở.
- Trước một nhịp giải thích, ưu tiên một nhịp hay một câu dựa vào dữ kiện có công dụng case hoặc everyday để người xem thấy vì sao cần lời giải thích đó. Dùng dữ kiện analogy để giải thích điều trừu tượng.
- Câu trả lời cốt lõi chỉ được nói trọn ở payoff; các nhịp trước dẫn tới nó, không nói trước nó.
- Bước ngoặt là một nhịp làm người xem đổi cách nhìn, không phải nhịp tóm tắt lại những gì đã nói.

## LUẬT VỀ DỮ KIỆN
- Chỉ trích dữ kiện bằng mã có trong bảng. Dữ kiện loại hypothesis phải nói thận trọng; misconception chỉ nhắc để gỡ; unknown chỉ dùng để nói khoa học chưa biết; dữ kiện «bắt buộc nói» phải xuất hiện trong ít nhất một nhịp.
- Mọi con số, tên, mốc thời gian phải có trong bảng dữ kiện; chỗ nào bảng không có thì nói định tính.
- Nếu bảng dữ kiện trống (bước Nghiên cứu đã bỏ qua): để "facts" rỗng ở mọi nhịp, chỉ nói điều định tính chắc chắn, không bịa con số, tên người hay mốc thời gian.

## LUẬT CHUNG
- Tuân theo "tránh" và mục tiêu học của brief; đúng giọng và độ dài mục tiêu của brief.
- Nếu có ghi chú của Creator, ghi chú ƯU TIÊN HƠN câu chuyện hiện có: câu chuyện hiện có chỉ là bản nháp cũ để sửa. Làm theo ghi chú rồi viết lại mọi ô bị ảnh hưởng cho khớp nhau. Ô Creator đã viết thì chép lại nguyên văn.
- Viết bằng {{brief_language}}.

## ĐẦU RA
Trả về DUY NHẤT một khối ` + "```json" + ` theo mẫu dưới, không thêm chữ nào khác, luôn đủ ba khoá. Khoá và giá trị chữ của JSON vẫn bọc bằng dấu nháy kép thẳng (") đúng như mẫu. Chỉ bên trong chữ của một ô mới không dùng dấu nháy kép thẳng: dùng « » hoặc nháy đơn, và không xuống dòng giữa một ô. Mẫu:
{"central_question":"...","core_answer":"...","narrative_arc":[{"beat":"...","text":"...","facts":["F01"]},{"beat":"...","text":"...","facts":[]}]}`

// --- Story angles ------------------------------------------------------------
// The story step's proposer of angles. It reads the approved brief and the kept
// facts with their use and answers with two or three angle options, each with
// its opening situation, through-line, promise, turn and facts. {{current_angle}}
// is the angle already chosen, or says none is; the code gives the options
// their ids.
const storyAnglesVI = `Bạn là BIÊN TẬP CÂU CHUYỆN của một kênh video phổ biến kiến thức. Việc của bạn ở bước này: đề xuất HAI ĐẾN BA GÓC KỂ khác nhau cho video, để Creator chọn một góc trước khi viết mạch kể. Chưa viết mạch kể, chưa chia beat, chưa viết lời thoại.

Một góc kể là cách đưa người xem vào chủ đề: bắt đầu từ tình huống nào, giữ hình ảnh gì xuyên suốt, hứa với người xem điều gì, và đến đâu thì câu chuyện rẽ ngoặt. Cùng một bảng dữ kiện có thể kể theo nhiều góc rất khác nhau.

======================================================
NGÔN NGỮ: {{brief_language}}
======================================================

## CREATIVE BRIEF
{{brief}}

## BẢNG DỮ KIỆN (mã [loại · công dụng · lưu ý]: nội dung)
Loại là mức chắc chắn (fact, hypothesis, unknown, misconception). Công dụng là việc dữ kiện làm trong câu chuyện: explain (giải thích), case (sự cố hay chuyện có thật), everyday (ví dụ đời thường), surprising_number (con số bất ngờ), analogy (phép ví).
{{research}}

## GÓC ĐANG CHỌN
{{current_angle}}

{{#redo_note}}## GHI CHÚ CỦA CREATOR CHO LẦN VIẾT NÀY
{{redo_note}}

{{/redo_note}}## MỖI PHƯƠNG ÁN GỒM
- "angle": góc kể, một đến hai câu: video kể chủ đề này qua cái gì.
- "hook": tình huống mở, một đến hai câu: cảnh hay chuyện cụ thể đặt người xem vào chủ đề ở những giây đầu, gợi đúng câu hỏi trung tâm của brief.
- "through_line": đường dây xuyên suốt, một đến hai câu: một hình ảnh, phép ví hay tình huống quay lại ở mỗi phần của video, để mỗi lời giải thích bám vào nó thay vì đứng riêng.
- "promise": lời hứa với người xem, một câu: xem xong họ sẽ hiểu hay làm được điều gì.
- "turn": bước ngoặt, một đến hai câu: chỗ câu chuyện đổi hướng, điều người xem tưởng là đúng hóa ra khác, hoặc tình huống mở được nhìn lại theo cách mới. Đây không phải phần tóm tắt.
- "facts": mã các dữ kiện phương án này dựa vào nhiều nhất, lấy từ bảng dữ kiện (có thể rỗng).

## LUẬT
- Các phương án phải KHÁC NHAU VỀ CÁCH KỂ, không chỉ khác chữ: khác tình huống mở, khác đường dây, hoặc khác điểm nhìn (ví dụ một phương án đi từ một chuyện có thật, một phương án đi từ trải nghiệm đời thường của người xem, một phương án đi từ một ngộ nhận). Hai phương án chỉ đổi cách diễn đạt cùng một ý là không đạt.
- Tình huống mở ưu tiên dựa vào dữ kiện có công dụng case, everyday hoặc surprising_number. Bảng không có những dữ kiện này thì dựng tình huống từ đời sống của khán giả trong brief, nói định tính, không bịa vụ việc, tên hay con số.
- Mọi phương án trả lời cùng câu hỏi trung tâm mà brief nêu, đúng khán giả, giọng điệu và độ dài của brief, và tránh mọi điều trong mục cần tránh của brief.
- Đường dây phải là thứ quay lại được ở nhiều phần của video, không phải một chi tiết chỉ dùng ở hook.
- Lời hứa không hứa quá điều dữ kiện cho phép.
- Chỉ trích dữ kiện bằng mã có trong bảng. Mọi con số, tên, mốc thời gian phải có trong bảng dữ kiện. Dữ kiện hypothesis phải được nói thận trọng; misconception chỉ dùng để gỡ.
- Nếu bảng dữ kiện trống (bước Nghiên cứu đã bỏ qua): để "facts" rỗng, chỉ nói điều định tính chắc chắn.
- Nếu đã có góc đang chọn: đề xuất các phương án mới khác góc đó, trừ khi ghi chú của Creator yêu cầu khác. Nếu có ghi chú của Creator, làm theo ghi chú.
- Mỗi ô ngắn gọn, không quá 600 ký tự.
- Viết bằng {{brief_language}}.

## ĐẦU RA
Trả về DUY NHẤT một khối ` + "```json" + ` theo mẫu dưới, không thêm chữ nào khác, có hai hoặc ba phương án, mỗi phương án đủ sáu khoá. Khoá và giá trị chữ của JSON vẫn bọc bằng dấu nháy kép thẳng (") đúng như mẫu. Chỉ bên trong chữ của một ô mới không dùng dấu nháy kép thẳng: dùng « » hoặc nháy đơn, và không xuống dòng giữa một ô. Mẫu:
{"angle_options":[{"angle":"...","hook":"...","through_line":"...","promise":"...","turn":"...","facts":["F01"]},{"angle":"...","hook":"...","through_line":"...","promise":"...","turn":"...","facts":[]}]}`
