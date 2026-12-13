# CR-148 — Nháp câu chữ gửi bộ vẽ AI và prompt đề xuất bước 12 (T5a)

Trạng thái: Creator đã duyệt (2026-12-12), kèm các quyết định ở mục «Quyết định của Creator» cuối tài liệu.

Nguồn: design đã duyệt [cr-148-design.md](/Users/hoangbaminhngoc/Documents/Project/ConceptFlow/.claude/worktrees/feature-cr-148-asset-spec-detail/aidlc-docs/construction/plans/cr-148-design.md) (§5.1, §5.2, §10.4, §10.5), prompt bước 11 đã duyệt [cr-148-prompt-draft.md](/Users/hoangbaminhngoc/Documents/Project/ConceptFlow/.claude/worktrees/feature-cr-148-asset-spec-detail/aidlc-docs/construction/plans/cr-148-prompt-draft.md), yêu cầu [cr-148-asset-spec-detail.md](/Users/hoangbaminhngoc/Documents/Project/ConceptFlow/.claude/worktrees/feature-cr-148-asset-spec-detail/aidlc-docs/inception/requirements/cr-148-asset-spec-detail.md).

Chỗ áp (chưa sửa file nào):
- Phần A: `describe_for_drawing` trong `services/rendering/domain/project_asset.py` (mô tả gửi bộ vẽ ở lượt người dùng, sau chữ `Vẽ hình: `). «Cũ» lấy từ `HEAD`.
- Phần B: `_states_text` và `build_instruction` trong `services/rendering/domain/drawer_prompts.py` (khối `{{build}}` của prompt hệ thống `illustration_drawer`), kèm đề xuất sửa một câu tự soát trong hai seed `services/rendering/domain/system_prompts/illustration_drawer.txt` và `illustration_backdrop_drawer.txt`.
- Phần C: hằng `assetManifestProposalsVI` trong `services/visual-service/internal/domain/asset_manifest_prompt_seeds.go` (vai `asset_manifest_proposals`).

Cách đọc (giống bản nháp đã duyệt):
- **Cũ:** nguyên văn hiện tại. Với chữ do code ghép, là chuỗi trong code, `{…}` là chỗ code điền.
- **Mới:** nguyên văn đề xuất trong khối `diff`. Dòng bắt đầu bằng `+` là dòng thêm mới hoặc đã sửa; dòng bắt đầu bằng dấu cách là giữ nguyên. Hai ký tự đầu dòng (`+ ` hay `  `) KHÔNG thuộc câu chữ.
- **Code đi kèm:** chỗ code phải đổi để câu chữ có dữ liệu.

---

## A. Mô tả tài sản gửi bộ vẽ (`describe_for_drawing`)

### A.1 Thứ tự các dòng và dòng mới

Cũ (chuỗi trong code, theo thứ tự ghép; mỗi phần tử là một dòng, nối bằng `\n`):
```text
{portrayal}
Không được gợi ra: {must_not_imply nối "; "}.
Chỉ dùng các màu của bảng màu dự án: {palette_tokens nối ", "}.
Cần các biểu cảm/tư thế: {expressions nối ", "}.
Loại: {KIND_LABELS[kind]} ({kind}).
Hạng trong video: {TIER_LABELS[kind][tier]} ({tier}); hạng quyết định cỡ hình trong khung.
Cỡ cảnh gần nhất: {nhãn} ({closest_view}): {định nghĩa}.
Mức chi tiết khi vẽ: {DETAIL_LABELS[detail]} ({detail}).
Thao tác hình này làm: {thao tác nối "; "}.
Bộ phận cử động: {part} (điểm xoay: {pivot}); ….
Góc cần có: {view} ({ANGLE_LABELS[view]}), ….
```

Mới:
```diff
  {portrayal}
+ Hình dáng: {appearance}
  Không được gợi ra: {must_not_imply nối "; "}.
  Chỉ dùng các màu của bảng màu dự án: {palette_tokens nối ", "}.
  Cần các biểu cảm/tư thế: {expressions nối ", "}.
  Loại: {KIND_LABELS[kind]} ({kind}).
  Hạng trong video: {TIER_LABELS[kind][tier]} ({tier}); hạng quyết định cỡ hình trong khung.
  Cỡ cảnh gần nhất: {nhãn} ({closest_view}): {định nghĩa}.
  Mức chi tiết khi vẽ: {DETAIL_LABELS[detail]} ({detail}).
+ Cỡ tương đối: cao bằng {ratio} lần {tên tài sản ref}. Khâu dựng dùng số này để đặt cỡ hình trong khung; khi vẽ, giữ cho phần nào chạm hay khớp với {tên tài sản ref} có tỉ lệ hợp với cỡ đó.
+ Điểm đặt của cả hình: {nhãn anchor} ({anchor}).
+ Hướng mặt ở góc {views[0]} ({ANGLE_LABELS[views[0]]}): {nhãn facing} ({facing}).
  Thao tác hình này làm: {thao tác nối "; "}.
  Bộ phận cử động: {part} (điểm xoay: {pivot}); ….
+ Chữ cố định trên hình, chép đúng từng ký tự; mỗi ô là một phần tách riêng, ghi ở đoạn Ô CHỮ của yêu cầu dựng. Ngoài các ô này, hình không có chữ nào khác:
+ - {slot}: «{text}»
+ - {slot}: «{text}»
+ Bố cục phông, các lớp từ xa đến gần; mỗi lớp vẽ trong nhánh layer cùng tên, lớp không có trong danh sách thì nhánh đó trả null:
+ - {layer} ({nhãn layer}): {description}
+ - {layer} ({nhãn layer}): {description}
+ Đường chân trời hay mép mặt sàn: {nhãn horizon} ({horizon}).
+ Vùng để trống cho tài sản khác đứng vào, không vẽ chi tiết rối mắt ở đó: {nhãn zone} ({zone}), {nhãn zone} ({zone}), ….
  Góc cần có: {view} ({ANGLE_LABELS[view]}), ….
```

Luật bỏ dòng (dòng nào không có dữ liệu thì bỏ, như design §5.1):
- `Hình dáng`: bỏ khi `appearance` trống.
- `Cỡ tương đối`: bỏ khi `scale.ref` là `""`. Khi `ref` khác `""` mà không có trong `asset_names` (tài sản đã xoá), ghi đúng dòng `Cỡ tương đối: không so với tài sản nào.` (design §5.1, không ném lỗi).
- `Điểm đặt`: bỏ khi `anchor` trống. `Hướng mặt`: bỏ khi `facing` trống.
- Khối `Chữ cố định`: chỉ khi `content` khác rỗng; mỗi ô một dòng `- `, theo thứ tự lưu.
- Ba dòng bố cục phông: chỉ khi `backdrop_layout` khác `null`. Dòng `Đường chân trời` luôn có khi có bố cục. Dòng `Vùng để trống` bỏ khi `free_zones` rỗng (khi đó luật mặc định «giữa khung để trống cho nhân vật» của seed bộ vẽ nền vẫn áp).

### A.2 Nhãn của các giá trị (chuỗi mới trong code)

Nhãn ngắn ở đầu mỗi mục khớp nhãn của mockup; phần sau dấu `—` nói cho bộ vẽ biết phải vẽ ra sao.

`anchor`:
```text
bottom_center → đáy giữa — hình đứng hay nằm trên một mặt; phần chạm mặt nằm sát mép dưới của hình, ở giữa theo chiều ngang
center        → giữa — hình lơ lửng, hoặc là hình đồ hoạ; điểm đặt là tâm của hình
top_center    → đỉnh giữa — hình treo từ trên xuống; chỗ treo nằm sát mép trên của hình, ở giữa theo chiều ngang
left_center   → cạnh trái — hình gắn vào một mép hay vách ở bên trái; chỗ gắn nằm sát mép trái của hình, ở giữa theo chiều dọc
right_center  → cạnh phải — hình gắn vào một mép hay vách ở bên phải; chỗ gắn nằm sát mép phải của hình, ở giữa theo chiều dọc
```

`facing`:
```text
left   → quay sang trái màn hình
right  → quay sang phải màn hình
viewer → nhìn thẳng ra người xem
none   → không có hướng
```

`layer`:
```text
sky  → trời
far  → xa
mid  → giữa
near → gần
```

`horizon`:
```text
high   → cao, ở phần trên khung
middle → giữa, ngang giữa khung
low    → thấp, ở phần dưới khung
none   → không có
```

`free_zones`:
```text
upper_left → trên-trái      upper_center → trên-giữa      upper_right → trên-phải
center_left → giữa-trái     center → giữa                 center_right → giữa-phải
lower_left → dưới-trái      lower_center → dưới-giữa      lower_right → dưới-phải
```

### A.3 Ví dụ ghép ra (để Creator đọc thử; tên và số là minh hoạ)

Tài sản biểu đồ:
```text
Cột cao nhất là điểm nhấn, gợi ra sự chênh lệch rõ.
Hình dáng: khung chữ nhật dẹt, trục ngang ở đáy, bốn cột đứng cách đều, cột thứ ba cao gấp đôi các cột khác.
…
Mức chi tiết khi vẽ: Vừa (medium).
Cỡ tương đối: cao bằng 0.6 lần Presenter. Khâu dựng dùng số này để đặt cỡ hình trong khung; khi vẽ, giữ cho phần nào chạm hay khớp với Presenter có tỉ lệ hợp với cỡ đó.
Điểm đặt của cả hình: giữa — hình lơ lửng, hoặc là hình đồ hoạ; điểm đặt là tâm của hình (center).
Hướng mặt ở góc front (chính diện): không có hướng (none).
Bộ phận cử động: bar_1 (điểm xoay: đáy cột); axis_x (điểm xoay: giữa trục).
Chữ cố định trên hình, chép đúng từng ký tự; mỗi ô là một phần tách riêng, ghi ở đoạn Ô CHỮ của yêu cầu dựng. Ngoài các ô này, hình không có chữ nào khác:
- axis_x: «2019 2020 2021 2022»
- bar_1: «12%»
Góc cần có: front (chính diện).
```

Phông nền:
```text
Một xưởng nhỏ yên tĩnh, ánh sáng chiều ấm.
Hình dáng: …
Điểm đặt của cả hình: giữa — hình lơ lửng, hoặc là hình đồ hoạ; điểm đặt là tâm của hình (center).
Hướng mặt ở góc front (chính diện): không có hướng (none).
Bố cục phông, các lớp từ xa đến gần; mỗi lớp vẽ trong nhánh layer cùng tên, lớp không có trong danh sách thì nhánh đó trả null:
- sky (trời): trời chiều nhạt qua ô cửa sổ lớn.
- mid (giữa): tường gạch và giá dụng cụ.
- near (gần): mép bàn gỗ ở góc dưới bên trái.
Đường chân trời hay mép mặt sàn: thấp, ở phần dưới khung (low).
Vùng để trống cho tài sản khác đứng vào, không vẽ chi tiết rối mắt ở đó: giữa (center), giữa-phải (center_right).
Góc cần có: front (chính diện).
```

Code đi kèm (T5):
- `describe_for_drawing`: thêm các dòng trên đúng thứ tự; docstring nêu thêm hình dáng, cỡ tương đối, điểm đặt, hướng mặt, chữ cố định, bố cục phông. `ratio` in bằng `f"{ratio:g}"` (dấu chấm thập phân, như dữ liệu).
- Bốn bảng nhãn mới (`ANCHOR_LABELS`, `FACING_LABELS`, `HORIZON_LABELS`, `FREE_ZONE_LABELS`, cộng `LAYER_LABELS`) đặt cạnh `ANGLE_LABELS`; đây là nhãn của prompt, không thay nhãn của web-gui.
- Dòng `Điểm đặt` và `Hướng mặt` tách hai dòng (design §5.1 viết chung một dòng ngăn bằng `;`), để bỏ riêng từng dòng khi thiếu một trường. Bố cục phông và chữ cố định viết mỗi mục một dòng `- ` thay vì nối `;` như design, cho bộ vẽ đọc rõ hơn. Nội dung không đổi so với design.
- `views` của từng trạng thái KHÔNG đi vào mô tả: ma trận góc × trạng thái nằm ở khối `{{build}}` (phần B), đúng design §5.2. Phông nền không có trạng thái nên không mất gì khi bộ vẽ nền không có `{{build}}`.

---

## B. Khối `{{build}}` gửi bộ vẽ hình

Đã kiểm: `BACKDROP_VARIABLES` không có `build` (`drawer_prompts.py`), và `_system_prompt` của `illustration_drawer.py` từ chối mọi biến ngoài danh sách. Vì vậy bộ vẽ nền chỉ nhận bố cục phông qua mô tả (phần A), đúng design §5.2. Khối `{{build}}` dưới đây chỉ là của bộ vẽ hình (`illustration_drawer`).

### B.1 Đoạn TRẠNG THÁI: danh sách cặp góc × trạng thái

Cũ (`_states_text`, nhánh nhiều trạng thái):
```text
TRẠNG THÁI — component nhận prop state với các giá trị {values} (mặc định "{first}") và vẽ một nhánh riêng cho từng trạng thái:
- {state_id} — {description}
…
Mọi nhánh là cùng một vật: cùng hộp vw × vh, cùng tỉ lệ, cùng màu, phần không đổi giữ đúng chỗ; chỉ đổi điều mô tả của trạng thái nói. Mỗi <Part> và <Bone> có trong mọi nhánh với cùng name: bộ phận bị che hay chưa hiện ở một trạng thái thì không vẽ phần đó, nhưng <Part> của nó vẫn có trong nhánh với cùng name. state và angle là hai prop độc lập: mỗi góc nhìn có đủ mọi trạng thái. Trạng thái chỉ đổi theo prop state, không đổi theo frame.
```

Mới, khi ma trận **đủ** (mọi trạng thái có ở mọi góc: dữ liệu cũ, tài sản một góc, hay khai đủ mọi ô): giữ nguyên văn như Cũ.

Mới, khi ma trận **không đủ** (tài sản có từ hai góc và có ít nhất một cặp không khai):
```diff
  TRẠNG THÁI — component nhận prop state với các giá trị {values} (mặc định "{first}") và vẽ một nhánh riêng cho từng trạng thái:
  - {state_id} — {description}
  …
+ Mọi nhánh là cùng một vật: cùng hộp vw × vh, cùng tỉ lệ, cùng màu, phần không đổi giữ đúng chỗ; chỉ đổi điều mô tả của trạng thái nói. Mỗi <Part> và <Bone> có trong mọi nhánh với cùng name: bộ phận bị che hay chưa hiện ở một trạng thái thì không vẽ phần đó, nhưng <Part> của nó vẫn có trong nhánh với cùng name. state và angle là hai prop độc lập. Chỉ cần vẽ các cặp góc và trạng thái dưới đây, mỗi góc một dòng:
+ - {view}: {state_id}, {state_id}
+ - {view}: {state_id}
+ Cặp góc và trạng thái không có trong danh sách thì vẽ trạng thái "{first}" ở góc đó, không ném lỗi. Trạng thái chỉ đổi theo prop state, không đổi theo frame.
```

Ví dụ ghép ra (minh hoạ): tài sản có góc `front`, `side`, trạng thái `idle`, `pressing`, trong đó `pressing` chỉ khai ở `front`:
```text
… state và angle là hai prop độc lập. Chỉ cần vẽ các cặp góc và trạng thái dưới đây, mỗi góc một dòng:
- front: idle, pressing
- side: idle
Cặp góc và trạng thái không có trong danh sách thì vẽ trạng thái "idle" ở góc đó, không ném lỗi. Trạng thái chỉ đổi theo prop state, không đổi theo frame.
```

Nhánh một trạng thái (`len(states) == 1`): không đổi. Trạng thái đầu luôn có ở mọi góc (Q-A), nên một trạng thái luôn là ma trận đủ.

Đoạn GÓC NHÌN (`_views_text`): không đổi. Nó vẫn đúng: mỗi góc có một nhánh, vì trạng thái đầu có ở mọi góc.

Code đi kèm (T5):
- `DrawingBuild.cells` (design §5.2), tính từ `states[].views` tường minh; `build_for_asset` điền nó.
- `_states_text(states, views, cells)`: dòng mỗi góc theo thứ tự `views`, trong dòng theo thứ tự `states`. «Đủ» là `len(cells) == len(views) × len(states)`.
- Câu «Cặp … không có trong danh sách thì vẽ trạng thái đầu» khớp prompt viết shot đã duyệt («chọn trạng thái có sẵn gần nhất ở góc đó») và lưới xem trước (ô không khai để trống, không dựng).

### B.2 Đoạn mới Ô CHỮ (slot của `content` là `<Part>` bắt buộc)

Chèn giữa đoạn BỘ PHẬN CỬ ĐỘNG và đoạn TRẠNG THÁI; chỉ khi tài sản có `content`.

Cũ: không có.

Mới:
```diff
+ Ô CHỮ — hình mang chữ cố định ở các ô dưới đây; chữ của từng ô ghi trong mô tả, chép đúng từng ký tự. Mỗi ô là MỘT <Part name="…"> riêng, name chép đúng từng ký tự, nằm trong một <Mechanism>, pivot đặt ở giữa ô; ô đã có trong BỘ PHẬN CỬ ĐỘNG là chính <Part> đó, không vẽ thêm lần nữa. Chữ vẽ bằng <text> bên trong <Part> của ô, đủ lớn để đọc được ở cỡ cảnh gần nhất, cùng màu và nét với hình. Đây là chữ duy nhất được có trên hình:
+ - {slot}
+ - {slot}
```

Code đi kèm (T5):
- `DrawingBuild` mang tên các slot (design §5.2: phần bắt buộc = tên `articulation` ∪ `slot`); `parts` trả hợp của hai danh sách, giữ thứ tự, không trùng; bộ kiểm P1 dùng `parts`.
- `build_instruction` thêm đoạn này sau đoạn articulation; docstring liệt kê thêm «ô chữ».
- Bộ kiểm style đang cảnh báo `<text>` theo S1 (`WARN_TAGS` trong `illustration_style.py`). Với tài sản có `content`, `<text>` là đúng yêu cầu: xem câu hỏi 1.

### B.3 Đề xuất sửa kèm: câu tự soát của hai seed bộ vẽ (để không trái câu mới)

Hai câu tự soát hiện có trái với câu mới. Đây là seed prompt hệ thống của rendering, ngoài phạm vi ba prompt của T5a, nên chỉ áp khi Creator duyệt (câu hỏi 1, 2).

`illustration_drawer.txt`, đoạn «Trước khi trả lời, tự soát»:

Cũ (đoạn trích):
```text
không pattern/chữ/ảnh, không tự viết <filter> hay bộ lọc fe*;
```
và
```text
yêu cầu dựng có đoạn TRẠNG THÁI thì có prop state nhận đúng các state_id đã cho, mặc định là trạng thái đầu, và một nhánh vẽ cho từng trạng thái;
```

Mới:
```diff
+ không pattern/ảnh, không chữ trừ các ô của đoạn Ô CHỮ trong yêu cầu dựng (mỗi ô là một <Part> đúng tên), không tự viết <filter> hay bộ lọc fe*;
```
và
```diff
+ yêu cầu dựng có đoạn TRẠNG THÁI thì có prop state nhận đúng các state_id đã cho, mặc định là trạng thái đầu, và một nhánh vẽ cho từng trạng thái; đoạn đó có danh sách cặp góc và trạng thái thì vẽ đúng các cặp đó, cặp khác vẽ trạng thái đầu;
```

`illustration_backdrop_drawer.txt`, đoạn «Trước khi trả lời, tự soát»:

Cũ (đoạn trích):
```text
giữa khung để trống cho nhân vật;
```

Mới:
```diff
+ giữa khung để trống cho nhân vật, hoặc, khi mô tả ghi vùng để trống, để trống đúng các vùng đó; mô tả ghi bố cục phông thì mỗi lớp vẽ đúng điều mô tả của lớp đó;
```

Code đi kèm: sửa hai file seed; rendering đẩy seed sang llm-service lúc khởi động, nên rebuild và restart rendering, rồi kiểm ở llm-db không có prompt Creator đang bật đè lên hai vai `illustration_drawer`, `illustration_backdrop_drawer`.

---

## C. Prompt đề xuất bước 12 (`asset_manifest_proposals`)

Đầu vào mà prompt thấy: manifest liệt kê tài sản theo **mã** (`AST-...`) và tên; `parent` của đề xuất đã ghi bằng mã lấy trong manifest. Vì vậy `scale.ref` ở đây là **mã một tài sản trong manifest**, không phải tên trong chính danh sách như ở bước 11. Không cho ref trỏ tới một đề xuất khác: đề xuất được duyệt hay bỏ riêng lẻ, nên ref tới đề xuất có thể mất. Đề xuất không có khoá `interactions`, nên câu «thao tác với một target» của bước 11 được viết lại theo action_summary của các shot.

### C.1 Tiêu đề mục MANIFEST

Cũ:
```text
## MANIFEST: TÀI SẢN (mã, tên, nhóm/type, tài sản cha, hạng, cỡ cảnh gần nhất, góc có sẵn, các unit, mô tả, bộ phận · điểm xoay, trạng thái: state_id — mô tả → các shot dùng)
```

Mới:
```diff
+ ## MANIFEST: TÀI SẢN (mã, tên, nhóm/type, tài sản cha, hạng, cỡ cảnh gần nhất, góc có sẵn, các unit, cỡ tương đối, điểm neo, hướng mặt, mô tả, bộ phận · điểm xoay, trạng thái: state_id — mô tả → các shot dùng)
```

Code đi kèm (T7): `manifestBlocksText` (`internal/application/asset_proposal_prompt.go`), dòng đầu của mỗi tài sản thêm sau `unit: …`: ` — cỡ: <ratio> × <mã ref>` (hoặc `cỡ: không so` khi ref trống) ` — neo: <anchor> — hướng: <facing>`, trống thì `orNone`. Cần `ManifestAsset` đã có `scale`, `anchor`, `facing` (design §6.4).

### C.2 Ba khoá mới của đề xuất kind asset

Chèn ngay sau gạch đầu dòng `views`, trước gạch đầu dòng `related_asset_id`.

Cũ (hai dòng kề chỗ chèn, giữ nguyên):
```text
- views: các góc nhìn tài sản cần có trong các shot của nó, ít nhất một, không lặp, CHỈ lấy từ front, three_quarter, side, back, top. Góc đầu tiên là góc dùng nhiều nhất. Nằm trên tài sản cha thì lấy các góc mà tài sản cha được thấy trong chính các shot đó.
- related_asset_id: mã của tài sản đã có đang tả thứ này lẫn trong mô tả hay trạng thái của nó, CHỈ lấy trong manifest; không có thì "".
```

Mới:
```diff
  - views: các góc nhìn tài sản cần có trong các shot của nó, ít nhất một, không lặp, CHỈ lấy từ front, three_quarter, side, back, top. Góc đầu tiên là góc dùng nhiều nhất. Nằm trên tài sản cha thì lấy các góc mà tài sản cha được thấy trong chính các shot đó.
+ - scale: cỡ tương đối của tài sản mới so với một tài sản đã có, {ref, ratio}.
+   - ref là mã của MỘT tài sản trong manifest (AST-...), chép đúng từng ký tự; thường là tài sản hero, hoặc tài sản mà tài sản mới thao tác cùng trong các shot của nó.
+   - ratio là chiều cao của tài sản mới chia cho chiều cao của ref khi cả hai cùng đứng trong một khung: một số dương, nhỏ hơn 1 khi tài sản mới thấp hơn ref, lớn hơn 1 khi cao hơn.
+   - action_summary của các shot tả tài sản mới thao tác với một tài sản đã có thì ref là chính tài sản đó, hoặc cùng ref với tài sản đó (cỡ tương đối của nó ghi trong manifest).
+   - Phông nền, và tài sản không so được với thứ gì, ghi ref "" và ratio 0.
+ - anchor: điểm đặt của cả hình, CHỈ một trong: bottom_center (đứng hay nằm trên một mặt), center (lơ lửng, hoặc là hình đồ hoạ), top_center (treo từ trên xuống), left_center (gắn vào một mép hay vách ở bên trái hình), right_center (gắn vào một mép hay vách ở bên phải hình). Tài sản có cha vẫn ghi anchor theo cách chính nó được đặt; điểm gắn vào tài sản cha được viết ở bước tài sản sau khi đề xuất được duyệt, trong các bộ phận cử động. Phông nền: center.
+ - facing: hướng mặt của tài sản ở góc đầu tiên trong views, CHỈ một trong: left (quay sang trái màn hình), right (quay sang phải màn hình), viewer (nhìn thẳng ra người xem), none (không có hướng, ví dụ hình tròn hay ký hiệu đối xứng). Phông nền: none.
  - related_asset_id: mã của tài sản đã có đang tả thứ này lẫn trong mô tả hay trạng thái của nó, CHỈ lấy trong manifest; không có thì "".
```

So với câu đã duyệt ở bước 11 (§1.2 của bản nháp đã duyệt): `anchor`, `facing` giữ nguyên văn, chỉ đổi «được viết ở lượt sau» thành «được viết ở bước tài sản sau khi đề xuất được duyệt» (cùng cách nói của luật «Không viết khoá» của prompt này). `scale`: `ref` là mã trong manifest thay vì name trong danh sách trả về; bỏ câu «Tài sản không lấy chính nó làm ref» vì tài sản mới chưa có mã; câu target viết theo action_summary.

### C.3 Luật «Không viết khoá ...»

Cũ:
```text
- Không viết khoá proposal_id, status, group, articulation, portrayal, must_not_imply, palette_tokens, visual_rule_refs, units: máy tự cấp, tự tính từ shot, hoặc được viết ở bước tài sản sau khi đề xuất được duyệt.
```

Mới:
```diff
+ - Không viết khoá proposal_id, status, group, articulation, portrayal, appearance, must_not_imply, palette_tokens, visual_rule_refs, content, backdrop_layout, units: máy tự cấp, tự tính từ shot, hoặc được viết ở bước tài sản sau khi đề xuất được duyệt.
```

### C.4 Luật giữ ASCII

Cũ:
```text
- Viết bằng tiếng Việt; kind, concept_id, name, type, parent, tier, closest_view, góc nhìn, mã tài sản, mã shot, state_id và held_in giữ nguyên dạng ASCII.
```

Mới:
```diff
+ - Viết bằng tiếng Việt; kind, concept_id, name, type, parent, tier, closest_view, ref, anchor, facing, góc nhìn, mã tài sản, mã shot, state_id và held_in giữ nguyên dạng ASCII.
```

### C.5 Mẫu JSON đầu ra (nguyên dòng mới)

Cũ:
```text
{"proposals":[{"kind":"asset","name":"...","concept_id":"","type":"...","parent":"","tier":"support","closest_view":"medium","views":["front"],"related_asset_id":"","held_in":[],"states":[{"state_id":"...","description":"..."}],"shots":[{"shot_id":"SH-001","state":"..."}],"reason":"..."},{"kind":"state","asset_id":"AST-...","state_id":"...","description":"...","shots":["SH-002"],"reason":"..."}]}
```

Mới:
```text
{"proposals":[{"kind":"asset","name":"...","concept_id":"","type":"...","parent":"","tier":"support","closest_view":"medium","views":["front"],"scale":{"ref":"AST-...","ratio":0.5},"anchor":"bottom_center","facing":"right","related_asset_id":"","held_in":[],"states":[{"state_id":"...","description":"..."}],"shots":[{"shot_id":"SH-001","state":"..."}],"reason":"..."},{"kind":"state","asset_id":"AST-...","state_id":"...","description":"...","shots":["SH-002"],"reason":"..."}]}
```

Đề xuất kind state: không đổi.

Code đi kèm (T7):
- `internal/domain/asset_proposal.go`: `assetProposalKeys` đang đòi **đúng** bộ khoá (`exactKeys` báo cả thiếu lẫn thừa). Thêm `scale`, `anchor`, `facing` vào danh sách được nhận nhưng **không bắt buộc**: reply thiếu ba khoá này đọc thành `{"",0}`, `""`, `""` (cùng luật «thiếu khoá mới là rỗng» của design §4.1), để đề xuất đã lưu và reply theo prompt cũ vẫn đọc được.
- `assetProposalReply`, `AssetProposal` thêm `Scale {Ref, Ratio}`, `Anchor`, `Facing`. Kiểm (reply hỏng → 502 như các khoá khác): `anchor`, `facing` ngoài danh sách; `scale.ref` không có trong manifest; `ratio` sai luật (`ref` khác `""` mà `ratio ≤ 0`, `ref` `""` mà `ratio ≠ 0`).
- `createAsset` (`internal/application/asset_proposal_desk.go`) đưa ba trường vào `AssetInput` (ref đã là mã, không cần đổi tên → mã).
- web-gui bước 12: thẻ đề xuất hiện ba trường (T8).
- Design §6.4 ghi «không đổi prompt đề xuất»; quyết định §10.5 thay câu đó. T7 cần cập nhật danh sách file.

---

## Câu hỏi mở

1. **Chữ trên hình và luật S1.** Bộ vẽ đang được dặn «không pattern/chữ/ảnh» (câu tự soát của seed `illustration_drawer.txt`), và bộ kiểm style cảnh báo mọi `<text>` theo S1 (luật vẽ của ngôn ngữ hình ảnh đang ghim, lưu ở authoring-service). `content` lại bắt hình mang chữ. Nháp đề xuất: (a) đoạn Ô CHỮ nói rõ đây là chữ duy nhất được có; (b) sửa câu tự soát như B.3; (c) code không cảnh báo S1 cho `<text>` khi tài sản có `content` (hoặc chỉ khi `<text>` nằm trong `<Part>` của một slot). Creator chọn (c) theo cách nào, hay giữ cảnh báo S1 để Creator tự xem? Văn bản luật S1 của ngôn ngữ hình có cần thêm ngoại lệ không (ngoài phạm vi CR, là dữ liệu của Creator)?
2. **Sửa seed bộ vẽ (B.3).** Hai câu tự soát của hai seed rendering không nằm trong ba prompt giao cho T5a, nhưng để nguyên thì trái câu mới (không chữ; giữa khung luôn để trống trong khi `free_zones` có thể không gồm `center`). Creator có duyệt sửa hai câu này trong T5 không?
3. **Phông chữ của ô chữ.** Kit (`conceptflow-mini`) chưa có linh kiện chữ, nên bộ vẽ tự viết `<text>` với phông nó chọn. Có cần chốt một phông chung (ví dụ lấy từ phong cách tham chiếu) không, hay để sau CR này?
4. **Trạng thái do bước 12 đề xuất chưa có góc.** Prompt đề xuất không có `views` cho trạng thái (giao việc chỉ thêm ba khoá). Trạng thái mới từ đề xuất (cả kind asset lẫn kind state) vì vậy chỉ có ở góc đầu (§3.2). Shot dùng trạng thái đó ở góc khác sẽ bị cảnh báo `view_state_missing` cho tới khi Creator khai góc ở bước 11. Có muốn thêm `views` vào trạng thái trong prompt đề xuất (cần duyệt thêm nguyên văn), hay giữ như vậy?
5. **Hướng mặt ở các góc khác.** `facing` chỉ nói hướng ở góc đầu. Nháp không dặn bộ vẽ gì cho các góc còn lại (ví dụ góc side quay về phía nào). Giữ như vậy, hay thêm câu «Ở các góc khác, giữ cùng phía quay khi góc đó còn thấy được hướng»?

---

## Quyết định của Creator (2026-12-12)

1. **S1:** máy không cảnh báo S1 cho `<text>` nằm trong `<Part>` của một slot đã khai trong `content`; `<text>` ở chỗ khác vẫn bị cảnh báo. Văn bản luật S1 của ngôn ngữ hình ảnh (dữ liệu của Creator) không sửa.
2. **B.3:** duyệt sửa hai câu tự soát của hai seed bộ vẽ, làm trong T5.
3. **Phông ô chữ:** dùng phông của video (`useVideoFont`, khâu dựng đang dùng); không thêm hằng số phông mới. Đoạn Ô CHỮ (B.2) thêm câu: «Chữ trong ô dùng phông của video, không tự chọn phông khác.»
4. **`views` cho trạng thái do bước 12 đề xuất:** có. Nguyên văn thêm vào prompt đề xuất (C.2), ngay sau gạch đầu dòng `facing`:
   «- Mỗi trạng thái trong states, và trạng thái của đề xuất kind state, có views: các góc mà trạng thái đó cần trong các shot dùng nó, ít nhất một, không lặp, CHỈ lấy trong views của tài sản.»
   Mẫu JSON (C.5): `"states":[{"state_id":"...","description":"...","views":["front"]}]` và đề xuất kind state thêm `"views":["front"]`. Code T7: khoá `views` của trạng thái được nhận nhưng không bắt buộc; thiếu thì theo luật §3.2.
5. **Hướng mặt ở các góc khác:** có. Mô tả gửi bộ vẽ (A.1) thêm, ngay sau dòng «Hướng mặt ở góc …»: «Ở các góc khác, giữ cùng phía quay khi góc đó còn thấy được hướng.»
