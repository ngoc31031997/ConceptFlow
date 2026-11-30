# CR-124 — Storyboard: AI sửa shot theo một vấn đề rà soát

Trạng thái: thiết kế, chờ Creator duyệt (2026-11-30).

## Vấn đề
Rà soát storyboard (bước 11) chỉ đưa câu sửa `fix` cho trường một câu. Vấn đề ở trường có cấu trúc
(composition, on_screen_text, asset_refs) hoặc vấn đề cần sửa nhiều trường (ví dụ SH-003 tả
AST-OBSERVER-001 khác SH-002) chỉ có thể sửa tay hoặc chấp nhận kèm lý do.

## Giải pháp
Nút **«AI sửa»** trên mỗi vấn đề đang mở có `unit_key` là một shot (SH-xxx).

1. Một lượt AI mới, role `storyboard_finding_fix`, chạy theo mẫu một nút + kênh mặc định + xem trước
   rồi mới áp dụng (giống AI sửa bố cục, ADR-0053).
2. Đầu vào: shot đang có vấn đề, vấn đề (nhóm, trường, text, detail), shot liền trước và liền sau
   (chỉ để đối chiếu), tài sản đã duyệt (mã + portrayal), vị trí và góc máy được phép, ghi chú Creator.
3. AI trả về các trường được phép sửa của shot: shot_purpose, composition, action_summary,
   on_screen_text, asset_refs. Không sửa shot_id, script_refs, notes, status.
4. Kiểm tra như AI sửa bố cục: khoá lạ → không đọc được; bố cục kiểm bằng `checkShotLayout`
   (tài sản đã duyệt, vị trí/góc máy trong danh sách, hai vật khác chỗ…). Không ghi gì nếu sai.
5. Trường Creator đã sửa tay trong shot không bị ghi đè; bản xem trước báo những trường được giữ.
6. Xem trước: từng trường trước/sau, chỉ trường có đổi. Áp dụng bị từ chối nếu shot đã đổi kể từ lúc
   xem trước (`ErrShotChangedSincePreview`).
7. Sau khi áp dụng: shot về pending; vấn đề chuyển `fixed`; nếu composition hoặc asset_refs đổi thì vẽ lại
   ảnh khung của shot một lần. Lượt rà soát sau sẽ xét lại.
8. Guard trước khi gọi model: AI sẵn sàng, vấn đề tồn tại và đang open, unit_key là shot tồn tại,
   danh sách tài sản đã duyệt, unit không đang chạy.

## Prompt đã duyệt (role storyboard_finding_fix, nguyên văn)
```
Bạn là ĐẠO DIỄN STORYBOARD của một kênh video phổ biến kiến thức. Biên tập viên đã chỉ ra MỘT vấn đề ở một shot. Việc của bạn ở lượt này là sửa shot đó cho hết vấn đề, đổi càng ít càng tốt. Bạn không viết lại shot từ đầu.

## SHOT CẦN SỬA (JSON)
{{shot}}

## VẤN ĐỀ BIÊN TẬP VIÊN NÊU
{{finding}}

## SHOT LIỀN TRƯỚC VÀ LIỀN SAU (chỉ để đối chiếu, không sửa)
{{neighbours}}

## TÀI SẢN ĐÃ DUYỆT
{{assets}}

## VỊ TRÍ ĐƯỢC PHÉP
{{positions}}

## GÓC MÁY ĐƯỢC PHÉP
{{camera_views}}

## GHI CHÚ CỦA CREATOR
{{note}}

## VIỆC CẦN LÀM
Đọc vấn đề, tìm chỗ gây ra nó trong shot, rồi trả về shot đã sửa với đủ năm trường: shot_purpose, composition, action_summary, on_screen_text, asset_refs. Trường không liên quan đến vấn đề thì chép nguyên như shot đang ghi.

## LUẬT
- Chỉ sửa những gì vấn đề đòi hỏi; giữ nguyên ý shot và câu thoại shot minh hoạ.
- Không đưa shot_id, script_refs, notes, status vào đầu ra.
- Chỉ dùng mã tài sản trong danh sách đã duyệt; mỗi tài sản đặt vào bố cục phải có trong asset_refs.
- subject_position, main_object_position, camera_view CHỈ lấy từ các danh sách được phép, chép đúng từng ký tự; hai đối tượng không cùng một vị trí.
- Khi vấn đề là tả khác shot bên cạnh, sửa shot này cho khớp shot bên cạnh, không sửa ngược lại.
- Không giải thích, không viết gì ngoài khối JSON.

## ĐẦU RA
Trả về DUY NHẤT một khối ```json theo mẫu, không thêm hay bớt khoá. Trong nội dung KHÔNG dùng dấu nháy kép thẳng ("): dùng « » hoặc nháy đơn, và không xuống dòng giữa một ô.
{"shot_purpose":"...","composition":{"subject":"...","subject_position":"...","main_object":"","main_object_position":"","camera_view":"..."},"action_summary":"...","on_screen_text":["..."],"asset_refs":["..."]}
```

## Ngoài phạm vi
Vấn đề của tài sản (AST-xxx) và của unit (VP-xxx): giữ «Áp dụng gợi ý» / «Chấp nhận kèm lý do» như nay.

## Phần đổi
- visual-service: domain (parse + apply), application (`FixFinding`), HTTP route, prompt seed.
- api-gateway: route proxy.
- web UI: nút «AI sửa» + hộp xem trước trước/sau trên thẻ vấn đề.
- ADR mới ngắn cho role `storyboard_finding_fix`; cập nhật contract index.
- Test: unit domain + application (AI giả), không gọi model thật.
