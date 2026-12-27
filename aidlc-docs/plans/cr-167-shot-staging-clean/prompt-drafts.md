# CR-167 — Bản nháp lời nhắc (prompt) chờ Creator duyệt

Chưa sửa seed nào. Mỗi mục ghi vị trí, nguyên văn TRƯỚC và SAU. Số dòng là gần đúng trên nhánh hiện tại. Không có số cố định hay ví dụ riêng theo chủ đề trong chữ mới.

---

## 1. Bước 11 và bộ vẽ: tài sản không vẽ thẻ nền

Ba chỗ cùng một luật: tài sản không phải phông nền không bao giờ vẽ vùng nền, thẻ, bảng hay khung phủ cả hộp của nó; chỗ trống để trong suốt cho phông của shot lộ ra.

### 1.1 Danh sách tài sản: `storyboardAssetsVI` (`services/visual-service/internal/domain/storyboard_prompt_seeds.go`, mục LUẬT, sau dòng ~118)

TRƯỚC (không có dòng này; chèn ngay sau dòng «- Một dấu hiệu nhìn thấy được hiện lên, đổi hay mất đi trên một tài sản khác, … không viết nó lẫn vào tài sản kia.»):

```
(không có)
```

SAU (thêm một dòng LUẬT):

```
- Chỉ tài sản có type backdrop mới là nền. Mọi tài sản khác chỉ gồm chính vật hay hình của nó, nằm trên phông của shot: không lập tài sản chỉ để làm thẻ nền, bảng nền hay khung bao quanh một tài sản khác.
```

Và sửa gạch đầu dòng «Thông tin vẽ thành ký hiệu…» trong mục `type`:

TRƯỚC:

```
  - Thông tin vẽ thành ký hiệu, không có vật thật ngoài đời tương ứng: nhóm Khái niệm, Đồ hoạ thông tin, Giao diện hay Dẫn hướng.
```

SAU:

```
  - Thông tin vẽ thành ký hiệu, không có vật thật ngoài đời tương ứng: nhóm Khái niệm, Đồ hoạ thông tin, Giao diện hay Dẫn hướng. Các hình này nằm trên phông của shot, nên chỉ gồm nội dung của chúng, không kèm nền riêng.
```

### 1.2 Mô tả chi tiết: `storyboardAssetDetailVI` (cùng file, mục `appearance`, dòng ~370)

TRƯỚC (cuối bullet `appearance`):

```
Phải theo đúng cách vẽ đã chốt của mục khái niệm: không thêm chi tiết mà cách vẽ đó lược bỏ.
```

SAU:

```
Phải theo đúng cách vẽ đã chốt của mục khái niệm: không thêm chi tiết mà cách vẽ đó lược bỏ. Tài sản có type khác backdrop không được tả vùng nền, thẻ, bảng hay khung phủ cả hộp của nó: tả đúng vật hay nội dung của hình, phần còn lại của hộp để trống trong suốt cho phông của shot lộ ra. Đồ hoạ so sánh, bản đồ và hình khái niệm chỉ tả nội dung (các nhóm, nhãn, đường chia mảnh); hình có màn hình hay bảng là chính vật (ví dụ type screen_ui) thì được tả mặt màn hình hay mặt bảng, vì đó là vật thật chứ không phải nền.
```

Và thêm vào mục LUẬT của `storyboardAssetDetailVI` (sau dòng «- Khi cách vẽ đã chốt làm mất một bộ phận …», dòng ~400):

TRƯỚC:

```
(không có)
```

SAU:

```
- Tài sản có type khác backdrop: không viết trong portrayal, appearance, states, content hay articulation bất cứ vùng nền, thẻ, bảng hay khung nào phủ cả hộp của tài sản; vùng không thuộc vật hay nội dung của hình thì để trống.
```

### 1.3 Bản mô tả đưa cho bộ vẽ và khối yêu cầu dựng (code Python của dịch vụ rendering, không phải seed Go)

Chỗ vẽ nằm trong `services/rendering/domain/drawer_prompts.py`: `_KIND_TEXT` (dòng ~85) và `build_instruction` (dòng ~175) ghép các đoạn yêu cầu dựng; bản mô tả do `describe_for_drawing` ở `services/rendering/domain/project_asset.py` (dòng ~742). Đề xuất thêm một hằng đoạn dựng mới `_NO_BACKGROUND_TEXT`, thêm vào `paragraphs` của `build_instruction` với mọi tài sản `kind` khác backdrop và khác thư viện độc lập (đã có `build.kind` rỗng thì không thêm), ngay sau đoạn `_KIND_TEXT`.

TRƯỚC (`_KIND_TEXT[KIND_GRAPHIC]`):

```
    KIND_GRAPHIC: "LOẠI: ĐỒ HOẠ (graphic) — ký hiệu mang thông tin: vẽ phẳng, cạnh, góc và tỉ lệ chính xác "
                  "như sơ đồ, đọc được ngay ở cỡ nhỏ; không mặt, không bộ xương.",
```

SAU:

```
    KIND_GRAPHIC: "LOẠI: ĐỒ HOẠ (graphic) — ký hiệu mang thông tin: vẽ phẳng, cạnh, góc và tỉ lệ chính xác "
                  "như sơ đồ, đọc được ngay ở cỡ nhỏ; không mặt, không bộ xương; chỉ vẽ nội dung của hình "
                  "(các nhóm, nhãn, đường chia mảnh mỏng), không vẽ nền, thẻ hay khung phủ cả hộp.",
```

Đoạn mới (BEFORE: chưa có):

```
_NO_BACKGROUND_TEXT = (
    "KHÔNG VẼ NỀN — hình này sẽ nằm trên phông của shot, nên chỉ vẽ chính vật hay nội dung của nó. Không "
    "vẽ vùng nền, thẻ, bảng hay khung phủ cả hộp của hình, không tô màu nền cho cả khung vẽ; mọi chỗ không "
    "thuộc vật hay nội dung phải để trong suốt để phông của shot lộ ra. Đồ hoạ so sánh, bản đồ và hình "
    "khái niệm chỉ vẽ các nhóm, nhãn và đường chia mảnh mỏng. Hình mà bản thân vật có mặt màn hình hay mặt "
    "bảng (ví dụ giao diện) thì vẽ mặt đó vì nó là vật, nhưng không thêm nền hay khung ngoài vật.")
```

Lưu ý: `drawer_prompts.py` là code của rendering, đang có thay đổi chưa commit của nhánh này; người sửa code cần phối hợp với T-tương ứng, bản nháp này chỉ đề xuất chữ.

---

## 2. Bước 13: `motionSpecBeatVI` (`services/visual-service/internal/domain/motion_prompt_seeds.go`, mục `extra_placements`, dòng ~109-114, và dòng mẫu JSON ~141)

### 2.1 Khối `extra_placements`

TRƯỚC:

```
- extra_placements: khung storyboard chỉ đặt chủ thể và vật chính. Với mỗi tài sản là target_asset_id của một hành động của shot mà khung chưa đặt, có trong tài sản:trạng thái của shot và không là nền, thêm đúng một mục:
  - asset_id: chép đúng mã tài sản.
  - position: một ô khung của từ vựng vị trí (không dùng ô off_), đang còn trống (trong ô còn trống của khung, không trùng ô của mục đặt thêm khác), hợp với description của hành động.
  - angle: một góc vẽ của tài sản đó; để chuỗi rỗng để dùng góc đầu tiên.
  - state: một trạng thái của tài sản đó; để chuỗi rỗng để dùng trạng thái ghi cho tài sản trong tài sản:trạng thái của shot (không có thì trạng thái đầu). Chỉ ghi khác khi description cần tài sản bắt đầu ở trạng thái khác.
  Không đặt thêm tài sản khung đã đặt, tài sản không là đích của hành động nào, tài sản nền, hay tài sản không có trong tài sản:trạng thái của shot. Không có gì cần đặt thêm thì extra_placements là [].
```

SAU:

```
- extra_placements: khung storyboard chỉ đặt chủ thể và vật chính. Với mỗi tài sản là target_asset_id của một hành động của shot mà khung chưa đặt, có trong tài sản:trạng thái của shot và không là nền, thêm đúng một mục. Mỗi mục có asset_id, angle, state, và đúng MỘT trong hai cách đặt: position hoặc attach_to, không ghi cả hai.
  - asset_id: chép đúng mã tài sản.
  - position: đặt tài sản ở một ô khung của từ vựng vị trí (không dùng ô off_), đang còn trống (trong ô còn trống của khung, không trùng ô của mục đặt thêm khác), hợp với description của hành động. Dùng cho tài sản đứng riêng trong khung.
  - attach_to: đặt tài sản gắn vào một tài sản khác của shot, {asset_id, part, side}. Dùng cho mũi tên, tín hiệu, hiệu ứng, vùng sáng hay dấu nhấn mà description nói là tác động lên, hay chỉ vào, một bộ phận của tài sản khác. Tài sản gắn đi theo chuyển động của CẢ tài sản đích (dời, to nhỏ, xoay, mờ) nhưng không theo chuyển động riêng của bộ phận đó.
    - asset_id: mã tài sản đích, chép đúng từng ký tự. Đích phải đã có mặt trong shot: là tài sản khung đã đặt, hoặc một mục extra_placements khác của shot được đặt bằng position. Đích không được là tài sản đang gắn vào tài sản khác, không gắn nối tiếp nhiều tầng.
    - part: tên bộ phận của tài sản đích, chép đúng từng ký tự từ dòng «bộ phận» của tài sản đó trong danh sách tài sản của shot; khi đích là nhân vật người thì dùng từ chỉ bộ phận cơ thể (ví dụ đầu, tay, chân viết theo từ vựng tiếng Anh không dấu của bộ phận cơ thể); để chuỗi rỗng nếu gắn vào cả tài sản.
    - side: phía của tài sản gắn so với đích, CHỈ một trong on (đè lên đúng chỗ), above (phía trên), below (phía dưới), left (bên trái), right (bên phải).
  - angle: một góc vẽ của tài sản đó; để chuỗi rỗng để dùng góc đầu tiên.
  - state: một trạng thái của tài sản đó; để chuỗi rỗng để dùng trạng thái ghi cho tài sản trong tài sản:trạng thái của shot (không có thì trạng thái đầu). Chỉ ghi khác khi description cần tài sản bắt đầu ở trạng thái khác.
  Không đặt thêm tài sản khung đã đặt, tài sản không là đích của hành động nào, tài sản nền, hay tài sản không có trong tài sản:trạng thái của shot. Không đặt thêm tài sản vẽ lại điều khung đã cho thấy (cùng vật hay cùng nội dung với một thứ đã có trong khung): nếu khung đã có thì dùng hành động trên tài sản trong khung. Không đặt một tài sản phủ cả cảnh hay cả bảng, thẻ, khung lên trên khung: tài sản đặt thêm chỉ là vật hay hình riêng nhỏ hơn khung. Không có gì cần đặt thêm thì extra_placements là [].
```

### 2.2 Dòng mẫu JSON (cuối prompt, dòng ~141)

TRƯỚC (đoạn trong mẫu):

```
"extra_placements":[{"asset_id":"AST-...","position":"...","angle":"","state":""}],"end_state"
```

SAU:

```
"extra_placements":[{"asset_id":"AST-...","position":"...","angle":"","state":""},{"asset_id":"AST-...","attach_to":{"asset_id":"AST-...","part":"...","side":"above"},"angle":"","state":""}],"end_state"
```

Và câu đầu mục ĐẦU RA (dòng ~139), nơi nói về mẫu, thêm một câu nói rõ hai dạng. Câu hiện có chứa «Mẫu có một shot chuyển đ…» (cắt): thêm vào cuối đoạn mô tả mẫu:

SAU (câu thêm):

```
Mỗi mục của extra_placements có đúng một trong position hoặc attach_to (mẫu cho thấy cả hai dạng chỉ để chỉ hình dạng; không ghi cả hai ở cùng một mục).
```

### 2.3 Dòng cùng bản tin ở mục hành động (dòng ~94)

TRƯỚC:

```
Tài sản có trong danh sách đó mà khung chưa đặt vẫn dùng được: đặt nó trong extra_placements của shot.
```

SAU:

```
Tài sản có trong danh sách đó mà khung chưa đặt vẫn dùng được: đặt nó trong extra_placements của shot (bằng position, hoặc attach_to nếu nó tác động lên một bộ phận của tài sản khác).
```

---

## 3. Bước 16: `shotTimelineVI` (`services/visual-service/internal/domain/animation_production_prompt_seeds.go`, mục 4, dòng ~77-82; mẫu JSON dòng ~94-95)


### 3.1 Mục 4

TRƯỚC:

```
4. extra_placements: khung storyboard chỉ đặt chủ thể và vật chính. Với mỗi tài sản là đích của một action mà khung không đặt, và có trong danh sách tài sản của shot ở storyboard, thêm đúng một mục:
   - asset_id: chép đúng mã tài sản.
   - position: một ô của từ vựng vị trí khung (không dùng ô off_), đang còn trống (không trùng ô của tài sản đã đặt, không trùng ô của mục đặt thêm khác), hợp với mô tả action.
   - angle: một góc vẽ của tài sản đó; để chuỗi rỗng để dùng góc đầu tiên.
   - state: một trạng thái của tài sản đó; để chuỗi rỗng để dùng trạng thái mà storyboard ghi cho tài sản trong shot (không có thì trạng thái đầu). Chỉ ghi khác khi mô tả cần tài sản bắt đầu ở trạng thái khác.
   Không đặt thêm tài sản đã có trong khung, tài sản không là đích của action nào, hay tài sản không có trong danh sách tài sản của shot ở storyboard. Không có gì cần đặt thêm thì extra_placements rỗng.
```

SAU:

```
4. extra_placements: khung storyboard chỉ đặt chủ thể và vật chính. Với mỗi tài sản là đích của một action mà khung không đặt, và có trong danh sách tài sản của shot ở storyboard, thêm đúng một mục. Mỗi mục có asset_id, angle, state, và đúng MỘT trong hai cách đặt: position hoặc attach_to, không ghi cả hai.
   - asset_id: chép đúng mã tài sản.
   - position: đặt tài sản ở một ô của từ vựng vị trí khung (không dùng ô off_), đang còn trống (không trùng ô của tài sản đã đặt, không trùng ô của mục đặt thêm khác), hợp với mô tả action. Dùng cho tài sản đứng riêng trong khung.
   - attach_to: đặt tài sản gắn vào một tài sản khác của shot, {asset_id, part, side}. Dùng cho mũi tên, tín hiệu, hiệu ứng, vùng sáng hay dấu nhấn mà mô tả action nói là tác động lên, hay chỉ vào, một bộ phận của tài sản khác. Tài sản gắn đi theo chuyển động của CẢ tài sản đích nhưng không theo chuyển động riêng của bộ phận đó.
     - asset_id: mã tài sản đích, chép đúng từng ký tự. Đích phải đã có mặt trong shot: là tài sản khung đã đặt, hoặc một mục extra_placements khác được đặt bằng position. Đích không được là tài sản đang gắn vào tài sản khác, không gắn nối tiếp nhiều tầng.
     - part: tên bộ phận của tài sản đích, chép đúng từng ký tự từ dòng «bộ phận» của tài sản đó; khi đích là nhân vật người thì dùng từ chỉ bộ phận cơ thể; để chuỗi rỗng nếu gắn vào cả tài sản.
     - side: phía của tài sản gắn so với đích, CHỈ một trong on, above, below, left, right.
   - angle: một góc vẽ của tài sản đó; để chuỗi rỗng để dùng góc đầu tiên.
   - state: một trạng thái của tài sản đó; để chuỗi rỗng để dùng trạng thái mà storyboard ghi cho tài sản trong shot (không có thì trạng thái đầu). Chỉ ghi khác khi mô tả cần tài sản bắt đầu ở trạng thái khác.
   Không đặt thêm tài sản đã có trong khung, tài sản không là đích của action nào, hay tài sản không có trong danh sách tài sản của shot ở storyboard. Không đặt thêm tài sản vẽ lại điều khung đã cho thấy, và không đặt một tài sản phủ cả cảnh hay cả bảng, thẻ, khung lên trên khung. Không có gì cần đặt thêm thì extra_placements rỗng.
```

### 3.2 Mục 5 (Creator đã sửa) giữ nguyên chữ; chỉ đoạn ĐẦU RA (dòng ~94) thêm một câu

TRƯỚC (đoạn):

```
mẫu có một mục mỗi mảng chỉ để chỉ hình dạng, "..." là chỗ bạn điền.
```

SAU:

```
mẫu có một mục mỗi mảng chỉ để chỉ hình dạng (riêng extra_placements có hai mục, một mục dùng position và một mục dùng attach_to; mỗi mục thật chỉ có MỘT trong hai), "..." là chỗ bạn điền.
```

### 3.3 Dòng mẫu JSON (dòng ~95)

TRƯỚC:

```
{"shot_id":"...","extra_placements":[{"asset_id":"...","position":"...","angle":"","state":""}],"tracks":[{"action_id":"...","params":{"...":"..."}}]}
```

SAU:

```
{"shot_id":"...","extra_placements":[{"asset_id":"...","position":"...","angle":"","state":""},{"asset_id":"...","attach_to":{"asset_id":"...","part":"...","side":"above"},"angle":"","state":""}],"tracks":[{"action_id":"...","params":{"...":"..."}}]}
```

### 3.4 Prompt sửa shot của bước 13

Không phải seed: `services/visual-service/internal/application/motion_spec_shot_fix.go` dòng 24 và 31 ghép câu từ code. Câu dòng 31 «Tài sản trong đó mà khung chưa đặt thì đặt trong extra_placements của %s.» không cần sửa chữ: luật hai dạng đã nằm trong seed `motion_spec_beat` (mục 2) mà prompt sửa shot dùng lại. Không có seed nào khác chứa `extra_placements` (đã grep `motion_prompt_seeds.go` và `animation_production_prompt_seeds.go`).

---

## 4. Code dựng prompt in extra_placements cho model

### 4.1 Bước 13: `services/visual-service/internal/application/motion_spec_prompt.go` (dòng ~309-318)

Hiện in mọi mục là `AssetID @ Position (angle, state)`, nên mục `attach_to` (Position rỗng) hiện thành `AST-B @  (…)` và mất thông tin gắn.

TRƯỚC:

```go
extra = append(extra, fmt.Sprintf("%s @ %s (%s, %s)", e.AssetID, e.Position, angle, state))
```

SAU (cách in; chữ nguyên văn):

- mục đặt bằng position, giữ nguyên: `AST-B @ upper_left (góc đầu, trạng thái của shot)`
- mục attach_to có part: `AST-B gắn vào “arm” của AST-A, phía trên (góc đầu, trạng thái của shot)`
- mục attach_to không part (cả tài sản): `AST-B gắn vào cả AST-A, phía trên (góc đầu, trạng thái của shot)`

Nhãn phía (tiếng Việt, từ `side`): on = «đè lên», above = «phía trên», below = «phía dưới», left = «bên trái», right = «bên phải». Với `on`, câu là `AST-B gắn vào “arm” của AST-A, đè lên (…)`. Tên bộ phận in trong dấu “ ” để chép đúng từng ký tự.

### 4.2 Bước 16: `services/visual-service/internal/application/animation_production_prompt.go`

Hai chỗ:

- dòng ~211-213 (`timelinePreviousText`): hiện in `prev.ShotID — đặt thêm — AssetID — <JSON mục>`; JSON đã chứa `attach_to` nên model vẫn đọc được. Đề xuất giữ JSON, chỉ đổi nhãn để nói rõ dạng: `SH-001 — đặt thêm gắn vào AST-A — AST-B — <JSON>` khi có `attach_to`, còn mục position giữ `SH-001 — đặt thêm — AST-B — <JSON>`.
- dòng ~226-227 (`timelineKeptText`): in cả mảng `extra_placements` bằng JSON, đã đủ trường `attach_to`, không cần sửa.

Chỗ in khung của shot đang viết cho bước 16 (nếu có hàm in danh sách extra_placements của shot theo dạng `asset @ position`) dùng cùng dòng định dạng mục 4.1 để hai bước nhất quán; đã grep, trong file này chỉ có hai chỗ ở trên dùng `ExtraPlacements`.

### 4.3 Model có thấy tên bộ phận của đích không

- Bước 13: có. `motion_spec_prompt.go` dòng ~186-199 in cho mỗi tài sản của shot một khối `<mã> — <tên> — <nhóm>/<type>` rồi dòng `bộ phận: <tên bộ phận; …>` (lấy từ `a.Parts`), `trạng thái:`, `góc vẽ:`. Không cần thêm dòng.
- Bước 16: có. `animation_production_prompt.go` dòng ~160-175 in dòng `bộ phận: <part (pivot), …>` từ `a.Articulation`. Không cần thêm dòng.
- Chỗ phải lưu ý: tài sản đích là nhân vật người thì tên bộ phận cơ thể (đầu, tay, chân…) không có trong dòng `bộ phận` (vì do `<Person>` lo, không là `<Part>`). Seed mục 2.1 và 3.1 vì thế nói «dùng từ chỉ bộ phận cơ thể» và model không cần thấy dòng nào mới; từ vựng hợp lệ nằm trong code (`domain/person_body_parts.go`, dòng ~21). Nếu Creator muốn model thấy danh sách từ hợp lệ, cần thêm một dòng cho khối của tài sản người, dạng: `từ chỉ bộ phận cơ thể: head, neck, face, …` (in từ danh sách trong `person_body_parts.go`), nhưng việc này gắn với mục «bớt bộ phận cơ thể khỏi dòng bộ phận của tài sản người» đang chờ riêng, nên CHƯA đưa vào bản nháp này. Xin Creator quyết khi duyệt mục đó.

---

Creator duyệt: ok + thêm dòng «chỗ gắn được (chỉ để gắn, không cử động riêng): …» cho tài sản hình người ở bước 13 và 16, in từ danh sách từ chỉ bộ phận cơ thể trong code (Creator chọn trong chat, 2026-12-21).
