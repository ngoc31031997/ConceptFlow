# CR-125 — Câu chữ prompt đã được Creator duyệt (2026-11-30)

Cập nhật 2026-11-30: Creator chọn target chỉ là subject hoặc main_object của khung (hai vật duy nhất được vẽ).

Chép đúng từng chữ. Không thêm ví dụ cụ thể (Creator yêu cầu prompt nêu nguyên tắc, không ví dụ chủ đề).

## Bước 10 — kế hoạch hình (`visual-service/internal/domain/plan_prompt_seeds.go`)

### Chia unit — thay dòng `- on_screen_text: chữ sẽ hiện trên hình, ngắn; …`

```
- on_screen_text: các nhãn chữ thuộc về chính thế giới trong hình, dùng để người xem nhận ra một vật, một nơi hay một bộ phận là gì khi hình dáng một mình chưa nói đủ. Viết theo bốn bước:
  - Khi nào cần: chỉ thêm nhãn khi hình vẽ có thể bị hiểu sai hoặc hiểu mơ hồ (nhiều thứ trông giống nhau, hình được giản lược đến mức mất dấu hiệu nhận biết, một khái niệm trừu tượng được gán cho một hình cụ thể) VÀ việc nhận ra đúng vật đó cần cho mục tiêu truyền đạt của unit. Vật đã rõ nhờ hình dáng thì không gắn nhãn.
  - Viết gì: đúng cái tên mà người xem sẽ đọc được trên vật ngoài đời hoặc trên một sơ đồ quen thuộc (biển hiệu, chữ in trên thân, thẻ tên, chú thích bộ phận, đơn vị đo). Một đến ba từ, không thành câu, không dấu câu cuối. Gọi tên theo bảng thuật ngữ; ngôn ngữ của nhãn theo cách vật đó thực sự được ghi trong bối cảnh của video.
  - Mỗi nhãn gọi tên đúng một vật đã có trong essential_visual_info của unit. Một vật tối đa một nhãn; cả unit chỉ vài nhãn, đủ để không nhầm, không phủ kín hình.
  - Không bao giờ: chép, tóm tắt hay diễn lại lời thoại (lời thoại đã thành giọng đọc và phụ đề); viết tiêu đề, khẩu hiệu, lời bình hay câu giải thích; dùng cách gọi nằm trong cột «tránh» của bảng thuật ngữ hay trong danh sách cách thể hiện không được dùng.
  Không cần nhãn nào thì [].
```

### Review — dòng clarity: thay vế «chữ trên hình quá nhiều so với thời gian giữ hình» bằng

```
nhãn chữ chép, tóm tắt lời thoại hoặc là câu bình luận thay vì tên một vật; nhãn gắn cho vật vốn đã rõ nhờ hình dáng; vật dễ nhầm và cần cho mục tiêu truyền đạt nhưng thiếu nhãn; nhãn quá dài hoặc quá nhiều so với thời gian giữ hình
```
Dòng consistency giữ vế «chữ trên hình lệch bảng thuật ngữ».

## Bước 11 — storyboard (`visual-service/internal/domain/storyboard_prompt_seeds.go`)

### Viết shot — thay dòng `- on_screen_text: các dòng chữ hiện trên màn hình; …`

```
- on_screen_text: nhãn chữ vẽ trên vật trong khung, mỗi nhãn có text, target và style.
  - text CHỈ lấy từ nhãn trong kế hoạch hình đã chốt của unit, chép đúng; không thêm nhãn mới, không đổi chữ.
  - target là mã tài sản đang được vẽ trong khung, tức composition.subject hoặc composition.main_object, chính là vật mà nhãn gọi tên. Nhãn sẽ được vẽ lên hoặc sát vật đó như một phần của vật, nên vật phải đủ lớn trong khung để chữ đạt cỡ tối thiểu theo luật chữ trên màn hình ở trên.
  - style là cách nhãn hiện trong hình, chọn theo cách chính vật đó mang chữ ngoài đời: sign khi vật thường có biển gắn lên (công trình, nơi chốn, quầy, cổng); print khi chữ in hay sơn thẳng trên thân vật (phương tiện, vỏ thiết bị, bao bì, đồ vật có tên trên mặt); callout khi vật ngoài đời không mang chữ (bộ phận, chất, sinh vật, khái niệm được gán hình) hoặc vật quá nhỏ để chứa chữ đủ cỡ, khi đó chữ đặt cạnh vật với đường chỉ vào vật.
  - Một nhãn của kế hoạch chỉ xuất hiện ở shot nào thật sự có vật đó trong khung. Vật không có tài sản tương ứng thì không gắn nhãn và ghi điều đó vào notes.
  - Không bao giờ là lời thoại, phụ đề hay chú thích chung cho cả khung. Không có nhãn thì [].
```
Mẫu JSON: `"on_screen_text":[{"text":"...","target":"...","style":"..."}]`.

### Review shot — dòng clarity: thay vế đầu «chữ trên màn hình dài, khó đọc hoặc che hình» bằng

```
nhãn chữ là lời thoại, câu bình luận hay chú thích chung thay vì tên một vật; nhãn gắn sai vật hoặc gắn vào vật quá nhỏ để đọc; kiểu nhãn không hợp với cách vật mang chữ, hoặc chữ in trên vật quá nhỏ để đọc; nhãn che mất phần quan trọng của vật; vật dễ nhầm có nhãn trong kế hoạch hình nhưng shot bỏ sót
```
(phần còn lại của dòng giữ nguyên). Trong dòng «do máy kiểm», thay «số dòng chữ và» bằng «nhãn chữ có target là subject hoặc main_object của khung, style của nhãn hợp lệ và».

### AI sửa shot theo vấn đề rà soát
Giữ năm trường. Thêm luật:
```
- on_screen_text giữ dạng {text, target, style}; chỉ sửa target, style hoặc bỏ nhãn, không đặt chữ mới ngoài nhãn của kế hoạch hình.
```
Mẫu JSON: `"on_screen_text":[{"text":"...","target":"...","style":"..."}]`.
