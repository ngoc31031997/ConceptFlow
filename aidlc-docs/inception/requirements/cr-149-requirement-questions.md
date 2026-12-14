# CR-149 — Câu hỏi yêu cầu

Yêu cầu: [`cr-149-motion-params-at-step-13.md`](cr-149-motion-params-at-step-13.md). Ghi lựa chọn sau `[Answer]:`, hoặc trả lời trong chat theo số câu (ví dụ "Q1 A, Q2 A, …"). Phương án có "(đề xuất)" là phương án tôi khuyên.

## Question 1
Gộp theo cách nào?

A) Gộp vào bước 13 (đề xuất) — lượt AI theo beat của bước 13 trả luôn tham số và chỗ đặt thêm; bước 16 vào là đủ timeline.
   - ✅ Strengths: bỏ gần hết lượt AI của bước 16 (129 lượt ở dự án hiện tại); lỗi dựng thấy trước khi chốt bước 13; một người viết (AI) giữ cùng ý đồ cho cả mô tả và con số.
   - ⚠️ Trade-offs: prompt bước 13 dài thêm khoảng 6–9 nghìn ký tự mỗi beat; reply mỗi beat dài hơn nên dễ hỏng hơn (xem Q6).

B) Giữ bước 13 như cũ, bước 16 chạy AI theo beat thay vì theo shot — một lượt điền tham số cho mọi shot của một beat.
   - ✅ Strengths: không đụng bước 13 và tài liệu motion-spec; số lượt bước 16 giảm từ khoảng 71 xuống khoảng 11.
   - ⚠️ Trade-offs: vẫn hai lượt AI cho cùng một hành động; lỗi dựng vẫn chỉ thấy ở bước 16, sửa lại phải quay về 13 rồi chốt lại 14, 15.

X) Other (please describe after [Answer]: tag below)

[Answer]: A — gộp vào bước 13 (Creator, 2026-12-13)

## Question 2
Ở bước 16, Creator còn sửa tham số được không?

A) Sửa được, nhưng là ghi đè tại chỗ (đề xuất) — tham số đến từ bước 13 hiện nhãn «từ bước 13»; Creator sửa tay ở bước 16 thì thành trường của Creator ở bước 16, motion-spec không đổi. Nút AI ở bước 16 chỉ còn «AI sửa shot lỗi».
   - ✅ Strengths: chỉnh nhanh một con số khi xem video mà không phải mở lại và chốt lại 13 → 14 → 15.
   - ⚠️ Trade-offs: con số trong motion-spec và trong video có thể khác nhau; tài liệu animation-production là nơi ghi con số thật.

B) Chỉ đọc ở bước 16 — mọi sửa tham số làm ở bước 13.
   - ✅ Strengths: một nguồn duy nhất cho tham số.
   - ⚠️ Trade-offs: chỉnh một con số phải mở lại bước 13 rồi chốt lại 14 và 15; chậm cho việc tinh chỉnh khi xem render.

X) Other (please describe after [Answer]: tag below)

[Answer]: A — sửa tại chỗ ở bước 16, AI bước 16 chỉ còn «AI sửa shot lỗi» (Creator, 2026-12-13)

## Question 3
Xem trước lượt AI ở bước 13 có ảnh không?

A) Không ảnh, chỉ máy kiểm — xem trước như hiện nay (bảng hành động và mục máy kiểm).
   - ✅ Strengths: xem trước nhanh, không thêm việc cho bộ dựng.
   - ⚠️ Trade-offs: chỉ thấy con số; sai về hình (đi lệch, đè lên chủ thể) chỉ phát hiện khi render ở bước 16.

B) 💡 Ảnh khung cuối từng shot trong xem trước (đề xuất) — dựng một ảnh khung cuối mỗi shot của beat bằng route `timeline-check` sẵn có (1280×720, không ghi gì), như bước 16 đang làm cho từng shot.
   - ✅ Strengths: thấy ngay tài sản dừng ở đâu trước khi áp dụng; dùng lại đúng bộ dựng của render.
   - ⚠️ Trade-offs: xem trước một beat chậm thêm vài giây mỗi shot (đo ở bước 16: ảnh xem trước vài giây một ảnh); bộ dựng ảnh xem trước dùng chung hàng với vẽ tài sản và khung storyboard.

C) Nút «Xem khung cuối» trên từng shot, không dựng sẵn trong xem trước.
   - ✅ Strengths: chỉ dựng khi Creator cần.
   - ⚠️ Trade-offs: phải bấm từng shot; dễ bỏ qua.

X) Other (please describe after [Answer]: tag below)

[Answer]: B — ảnh khung cuối mỗi shot trong xem trước (Creator, 2026-12-13)

## Question 4
Dự án đã chốt motion-spec không có tham số (như dự án 335da643) thì sao?

A) Giữ hành vi cũ cho phần thiếu (đề xuất) — hành động chưa có tham số vẫn được AI bước 16 điền theo shot như hiện nay; không chuyển đổi dữ liệu.
   - ✅ Strengths: dự án đang ở bước 16 chạy tiếp, không phải làm lại 13 → 15.
   - ⚠️ Trade-offs: giữ lại cả đường AI theo shot ở bước 16 (code không gọn đi).

B) Bắt buộc làm lại bước 13 — bước 16 báo lỗi khi motion-spec chưa có tham số.
   - ✅ Strengths: chỉ còn một đường, code gọn.
   - ⚠️ Trade-offs: dự án hiện tại phải mở lại bước 13, chạy AI lại mọi beat, rồi chốt lại 14 và 15.

X) Other (please describe after [Answer]: tag below)

[Answer]: A — giữ cách cũ cho hành động thiếu tham số (Creator, 2026-12-13)

## Question 5
Render ở bước 16 bắt đầu thế nào?

A) Nút «Render các shot sẵn sàng» (đề xuất) — áp dụng lượt AI hay sửa tay chỉ lưu timeline; Creator bấm một nút để gửi render mọi shot đủ tham số, không lỗi, chưa có bản render khớp.
   - ✅ Strengths: không còn bản render bị huỷ vì AI chạy lại (53 bản ở dự án hiện tại); Creator chủ động lúc nào render cả loạt.
   - ⚠️ Trade-offs: thêm một lần bấm.

B) Tự render khi làm mới input và khi áp dụng AI — như hiện nay, mở rộng cho tham số từ bước 13.
   - ✅ Strengths: không phải bấm gì.
   - ⚠️ Trade-offs: mỗi lần làm mới hay sửa là một loạt render; dễ chồng render cũ, tốn CPU.

X) Other (please describe after [Answer]: tag below)

[Answer]: A — nút «Render các shot sẵn sàng» (Creator, 2026-12-13)

## Question 6
Reply AI bước 13 có một tham số sai (ngoài khoảng, sai khoá) thì sao?

A) Từ chối cả reply của beat — như luật đọc chặt hiện nay của mọi lượt AI.
   - ✅ Strengths: nhất quán với mọi bước; không lưu gì sai.
   - ⚠️ Trade-offs: một con số sai làm mất cả beat (5–7 shot), phải chạy lại.

B) 💡 Chỉ bỏ tham số của hành động đó (đề xuất) — reply sai hình dạng ở phần khác vẫn bị từ chối như cũ; riêng `params` sai thì hành động đó được lưu với tham số rỗng, máy kiểm báo lỗi «chưa có tham số» kèm lý do AI sai, chặn chốt cho tới khi sửa tay hay chạy «AI sửa shot».
   - ✅ Strengths: không mất cả beat vì một con số; lỗi hiện rõ, không bị bỏ qua.
   - ⚠️ Trade-offs: thêm một luật đọc riêng cho `params`, khác các trường khác.

X) Other (please describe after [Answer]: tag below)

[Answer]: B — chỉ bỏ tham số sai, máy kiểm báo lỗi (Creator, 2026-12-13)
