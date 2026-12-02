# CR-127 · T2 — Câu chữ AI sẽ đọc (ĐÃ DUYỆT 2026-12-02)

Chưa sửa file prompt, seed hay code nào. Mọi giá trị liệt kê bên dưới đã đối chiếu với code TS:
`skeleton.tsx` (Mood, SkeletonName, CycleName, PartMotion, MechanismView), `illustration.tsx` (PersonPose, framing, age, outfit, hairStyle, mood của Germ, time của Window, kind của Mark), `skeletons.json` (xương), `rig.tsx`, `shader.tsx`, `backdrops.tsx`.
Không có con số cứng hay ví dụ theo chủ đề trong câu chữ gửi cho AI (các con số xuất hiện chỉ ở bảng đối chiếu của tài liệu này).

---

## (a) Mẫu hướng dẫn mới (lưu trong DB, điền biến khi vẽ)

### a1. Hướng dẫn hình (illustration_helpers_vi.txt)

Chỉ ba chỗ đổi. Các chỗ còn lại giữ nguyên từng chữ.

**Đổi 1 — dòng `type Mood`**

Hiện tại:
```
- type Mood — 'neutral' | 'happy' | 'sad' | 'worried' | 'surprised' | 'pain' | 'angry'.
```
Mới:
```
- type Mood — CHỈ một trong các giá trị: {{moods}}. Giá trị khác là lỗi dựng.
```

**Đổi 2 — dòng `<Shape …>` (bỏ danh sách 13 vật liệu)**

Hiện tại:
```
... theo nguồn sáng của cảnh. material: matte, glossy, metal, glass, skin, fur, fabric, wood, stone, organic, leaf, liquid, emissive. Tuỳ chọn: depth ...
```
Mới:
```
... theo nguồn sáng của cảnh. material — CHỈ dùng đúng một tên trong danh sách dưới đây, tên khác (kể cả tên đồng nghĩa, tiếng Việt, tên tự đặt) là lỗi dựng. Chọn vật liệu gần nhất với vật; chất liệu cụ thể hơn được phân biệt bằng color, không bằng tên mới:
{{materials}}
Tuỳ chọn: depth ...
```

**Đổi 3 — dòng `<Rig …>` và `<Mechanism …>`**

Hiện tại:
```
- <Rig skeleton="…" height={..} mood={..} still={..}> + <Bone name="…" pivot={[x, y]}> — bộ xương cho nhân vật và con vật: humanoid, quadruped, bird, fish, insect, worm; xương lồng nhau theo cây của bộ xương, thiếu xương bắt buộc là lỗi.
...
- <Mechanism view> + <Part name pivot motion speed angle offset inside casing explode> — máy móc: motion 'rotate' | 'hinge' | 'slide' | 'none'.
```
Mới:
```
- <Rig skeleton="…" height={..} mood={..} still={..}> + <Bone name="…" pivot={[x, y]}> — bộ xương cho nhân vật và con vật. skeleton CHỈ là một trong các bộ xương dưới đây; name của <Bone> CHỈ là tên xương của đúng bộ xương đó; xương lồng nhau đúng theo cây (xương con nằm trong xương cha ghi sau chữ "gắn vào"); thiếu xương bắt buộc, thừa xương hay sai tên là lỗi dựng:
{{skeletons}}
...
- <Mechanism view="…"> + <Part name pivot motion speed angle offset inside casing explode> — máy móc. view CHỈ là một trong: {{mechanism_views}}. motion của <Part> CHỈ là một trong: {{part_motions}}. Góc nhìn (trước, ngang, trên) KHÔNG phải view: tự vẽ hình theo góc đó. inside và casing là cờ đúng/sai: viết trần `inside` hoặc inside={true}, KHÔNG viết inside="…".
```

(Dòng Rig bỏ danh sách tên bộ xương viết tay; danh sách nay do `{{skeletons}}` sinh ra.)

(Dòng Mechanism: hai câu cuối, về góc nhìn và cờ `inside`/`casing`, được Creator duyệt bổ sung ngày 2026-12-02, sau khi AI viết `view="front"` và `inside="casing"`. Bản tạm trên nhánh `fix/mechanism-helper-props` đã đưa câu tương tự vào `illustration_helpers_vi.txt` trên `main`, nên dòng "Hiện tại" trên `main` có thể đã khác dòng ghi ở trên; T6 vẫn seed đúng dòng "Mới" này. Trước khi chạy T6, merge `main` vào nhánh CR-127 để T6 xoá thư mục `illustration_helpers/` mà không bị xung đột modify/delete.)

### a2. Hướng dẫn nền (backdrop_helpers_vi.txt)

Không đổi. File này không có danh sách giá trị viết tay nào ngoài khung ví dụ (`layer: 'sky' | 'far' | 'mid' | 'near'` nằm ngay trong khung code mẫu, đúng với `BackdropLayer`), và nền không dùng `<Shape>`, `<Rig>`, `<Mechanism>` nên không cần `{{materials}}`, `{{skeletons}}`, ... Nếu Creator muốn thêm biến cho lớp (`{{backdrop_layers}}`), đó là một biến thứ sáu ngoài kế hoạch; tôi KHÔNG đề xuất.

### a3. Câu cấm chung cho cả hai (đã nằm trong đổi 2 và 3, không thêm câu riêng)

---

## (b) Mỗi biến được sinh thành văn bản thế nào

### `{{materials}}` — từ bảng vật liệu trong DB, nhóm theo `group`, thứ tự nhóm cố định, trong nhóm theo thứ tự hiển thị

Mỗi dòng: `<tên nhóm>: <name> (<ai_description>), ...`. Vật liệu có `ai_description` rỗng chỉ hiện tên. Mẫu:
```
  bề mặt: matte (mờ), glossy (bóng), plastic (nhựa), rubber (cao su), ceramic (sứ, gốm men)
  kim loại: metal (vàng, đồng, thép, bạc đều là metal, phân biệt bằng color)
  trong suốt: glass (kính), ice (băng), crystal (pha lê, đá quý), liquid (nước, chất lỏng)
  sinh vật: skin (da người, da vật), fur (lông thú), feather (lông vũ), scales (vảy), bone (xương, ngà, vỏ ốc), organic (thịt, mô, quả), leaf (lá, cánh hoa)
  vật liệu: fabric (vải), leather (da thuộc), paper (giấy, sách, bản đồ), cardboard (bìa các-tông), wood (gỗ), stone (đá), clay (đất nung, gốm mộc), concrete (bê tông), brick (gạch)
  tự nhiên: sand (cát), soil (đất), snow (tuyết), smoke (khói, mây, sương)
  phát sáng: emissive (đèn, màn hình, mặt trời), fire (lửa, than hồng)
```
Nhóm rỗng thì không in dòng. Tên nhóm tiếng Việt lấy từ bảng ở mục (c).

### `{{skeletons}}` — từ `skeletons.json`, mỗi bộ xương một dòng, xương theo thứ tự trong file; xương gốc ghi "gốc", xương khác ghi "gắn vào <cha>"

Mẫu (rút gọn hai bộ, các bộ còn lại sinh cùng cách):
```
  humanoid: hips (gốc), spine (gắn vào hips), head (gắn vào spine), armL (gắn vào spine), foreArmL (gắn vào armL), armR (gắn vào spine), foreArmR (gắn vào armR), thighL (gắn vào hips), shinL (gắn vào thighL), thighR (gắn vào hips), shinR (gắn vào thighR)
  fish: body (gốc), head (gắn vào body), tail (gắn vào body), finTop (gắn vào body), finL (gắn vào body), finR (gắn vào body)
```
Đủ sáu bộ: humanoid, quadruped, bird, fish, insect, worm.

### `{{moods}}` — từ `Mood` trong `skeleton.tsx`, nối bằng dấu phẩy
```
neutral, happy, sad, worried, surprised, pain, angry
```

### `{{mechanism_views}}` — từ `MechanismView`
```
outside, cutaway, exploded
```

### `{{part_motions}}` — từ `PartMotion`
```
rotate, hinge, slide, none
```

Quy ước chung: giá trị viết trần, phân cách `, `. Câu chữ bao quanh (mẫu a1) đã nói rõ "CHỈ". Nếu một biến không sinh được (file/bảng lỗi), việc vẽ dừng với lỗi tiếng Việt, không thay bằng danh sách cũ.

---

## (c) Vật liệu: nhóm, label, ai_description (tiếng Việt)

`name` là tên AI phải viết trong code. `label` hiện ở trang Cài đặt · Vật liệu. `ai_description` được ghép vào `{{materials}}` trong ngoặc.

| group (tên nhóm) | name | label | ai_description |
|---|---|---|---|
| bề mặt | matte | Mờ | mờ |
| bề mặt | glossy | Bóng | bóng |
| bề mặt | plastic | Nhựa | nhựa |
| bề mặt | rubber | Cao su | cao su |
| bề mặt | ceramic | Sứ, gốm men | sứ, gốm men |
| kim loại | metal | Kim loại | vàng, đồng, thép, bạc đều là metal, phân biệt bằng color |
| trong suốt | glass | Kính | kính |
| trong suốt | ice | Băng | băng |
| trong suốt | crystal | Pha lê, đá quý | pha lê, đá quý |
| trong suốt | liquid | Chất lỏng | nước, chất lỏng |
| sinh vật | skin | Da | da người, da vật |
| sinh vật | fur | Lông thú | lông thú |
| sinh vật | feather | Lông vũ | lông vũ |
| sinh vật | scales | Vảy | vảy |
| sinh vật | bone | Xương, ngà, vỏ ốc | xương, ngà, vỏ ốc |
| sinh vật | organic | Thịt, mô, quả | thịt, mô, quả |
| sinh vật | leaf | Lá | lá, cánh hoa |
| vật liệu | fabric | Vải | vải |
| vật liệu | leather | Da thuộc | da thuộc |
| vật liệu | paper | Giấy | giấy, sách, bản đồ |
| vật liệu | cardboard | Bìa các-tông | bìa các-tông |
| vật liệu | wood | Gỗ | gỗ |
| vật liệu | stone | Đá | đá |
| vật liệu | clay | Đất nung | đất nung, gốm mộc |
| vật liệu | concrete | Bê tông | bê tông |
| vật liệu | brick | Gạch | gạch |
| tự nhiên | sand | Cát | cát |
| tự nhiên | soil | Đất | đất |
| tự nhiên | snow | Tuyết | tuyết |
| tự nhiên | smoke | Khói, mây, sương | khói, mây, sương |
| phát sáng | emissive | Phát sáng | đèn, màn hình, mặt trời |
| phát sáng | fire | Lửa | lửa, than hồng |

Ghi chú để Creator cân nhắc:
- `metal` là một vật liệu duy nhất cho mọi kim loại, đúng như bản nháp đã duyệt; sự khác nhau vàng/đồng/thép/bạc nằm ở `color`.
- 13 vật liệu hiện có (matte, glossy, metal, glass, skin, fur, fabric, wood, stone, organic, leaf, liquid, emissive) đều còn trong bảng; 19 vật liệu mới: plastic, rubber, ceramic, ice, crystal, feather, scales, bone, leather, paper, cardboard, clay, concrete, brick, sand, soil, snow, smoke, fire.
- Nhóm "vật liệu" trùng chữ với khái niệm chung "vật liệu"; nếu muốn đổi tên nhóm (ví dụ "chế tạo") chỉ cần sửa cột này.

---

## (d) Câu thêm vào hai system prompt: CÁCH GỌI liệt kê giá trị prop kiểu liệt kê

### d1. `illustration_drawer.txt`

Vị trí: trong khối `## CÁCH TRẢ LỜI`, ngay SAU dòng

```
CÁCH GỌI: <<Tên prop1 prop2 /> — rộng×cao của hộp>
```
và TRƯỚC dòng "```tsx". Hiện tại hai dòng này liền nhau (dòng CÁCH GỌI rồi tới ```` ```tsx ````). Thêm một dòng:

```
(Prop nào chỉ nhận một số giá trị cố định thì ghi cả giá trị, dạng prop="a"|"b"|"c" — đúng các giá trị mà code của bạn chấp nhận; prop kiểu khác (màu, số, bật/tắt) chỉ ghi tên.)
```

Và trong đoạn "Trước khi trả lời, tự soát:", thêm vào cuối danh sách một mục (trước dấu chấm cuối):
```
; dòng CÁCH GỌI liệt kê đủ giá trị của mọi prop kiểu liệt kê; material, skeleton, tên xương, mood, view, motion chỉ dùng đúng tên trong danh sách linh kiện
```
Đoạn hiện tại kết thúc bằng "...mọi nét nằm trong hộp vw × vh." → mới: "...mọi nét nằm trong hộp vw × vh; dòng CÁCH GỌI liệt kê ... trong danh sách linh kiện."

### d2. `illustration_backdrop_drawer.txt`

Dòng CÁCH GỌI của nền có khuôn cố định (`<Scene backdrop={Tên} backdropProps={{color, ground, light}} /> — kín khung`) và các prop color/ground/light/still đều không phải kiểu liệt kê, nên KHÔNG cần câu liệt kê giá trị. Đề xuất: không sửa file này ở mục (d). (Nếu Creator muốn nền sau này có prop liệt kê, thêm cùng một câu như d1 ngay sau dòng CÁCH GỌI.)

---

## (e) CÁCH GỌI của các hình có sẵn (`_FIGURES` trong services/rendering/domain/illustration.py)

Chỉ các hình có prop kiểu liệt kê. Hình còn lại (Backdrop, Panel, Tooth không kể mood..., Drop, Shield, Heart, Candy, ... ) không đổi. Giá trị lấy từ code TS.

### e1. Person — đổi mô tả và CÁCH GỌI

Giá trị thật: pose có 14 (stand, sit, wave, point, think, cheer, ouch, shrug, walk, hold, reach, crouch, jump, lookUp); mood 7 (kiểu Mood); age 3 (child, adult, elder); outfit 3 (shirt, coat, dress); hairStyle 4 (short, long, bald, bun); framing 2 (full, bust).

Mô tả hiện tại:
```
Người nhìn thẳng, 9 dáng, 7 nét mặt, 3 lứa tuổi, 3 kiểu áo, nói được.
```
Mô tả mới (đếm đúng, không viết con số để khỏi lệch khi code thêm giá trị):
```
Người nhìn thẳng, nhiều dáng, nhiều nét mặt, ba lứa tuổi, nhiều kiểu áo và tóc, có cỡ gần mặt, nói được.
```
Hoặc nếu Creator muốn giữ số: "14 dáng, 7 nét mặt, 3 lứa tuổi, 3 kiểu áo, 4 kiểu tóc". Tôi đề xuất bản không số, theo luật không hard-code.

CÁCH GỌI hiện tại:
```
<Person pose mood age outfit hairStyle talking glasses shirt pants skin hair /> — 260×420
```
Mới:
```
<Person pose="stand"|"sit"|"wave"|"point"|"think"|"cheer"|"ouch"|"shrug"|"walk"|"hold"|"reach"|"crouch"|"jump"|"lookUp" mood="neutral"|"happy"|"sad"|"worried"|"surprised"|"pain"|"angry" age="child"|"adult"|"elder" outfit="shirt"|"coat"|"dress" hairStyle="short"|"long"|"bald"|"bun" framing="full"|"bust" talking glasses shirt pants skin hair /> — 260×420 (framing="bust": 260×234)
```
(Thêm `framing` vì prop có thật trong code nhưng CÁCH GỌI cũ không nhắc; hộp 260×234 lấy từ chú thích code của Person.)

### e2. Tooth — mood

`mood` là kiểu Mood (cùng 7 giá trị).
Hiện tại: `<Tooth decay mood shine face /> — 200×220`
Mới: `<Tooth decay mood="neutral"|"happy"|"sad"|"worried"|"surprised"|"pain"|"angry" shine face /> — 200×220`

### e3. Germ — mood và variant

`mood?: 'evil'|'happy'|'sad'`; `variant` là số nguyên 0 đến 3 (mod 4 trong code).
Hiện tại: `<Germ color mood variant /> — 1:1`
Mới: `<Germ color mood="evil"|"happy"|"sad" variant={0|1|2|3} /> — 1:1`

### e4. Window — đã đúng, giữ nguyên
`<Window time="day"|"night" /> — 220×260`

### e5. Mark — đã đúng, giữ nguyên
`<Mark kind="check"|"cross" /> — 1:1`

### e6. Airplane — đã đúng, giữ nguyên
`<Airplane color view="outside"|"cutaway"|"exploded" /> — chính — 320×120`

### Bảng tóm tắt hình đổi

| hình | đổi gì |
|---|---|
| Person | mô tả (bỏ "9 dáng", sửa theo giá trị thật) + CÁCH GỌI liệt kê pose, mood, age, outfit, hairStyle, framing |
| Tooth | CÁCH GỌI liệt kê mood |
| Germ | CÁCH GỌI liệt kê mood và variant |
| Window, Mark, Airplane | không đổi (đã đúng dạng) |
| 6 nền (_BACKDROPS) | không đổi: không có prop kiểu liệt kê trong CÁCH GỌI |

Các hình còn lại trong `_FIGURES` không có prop kiểu liệt kê nên không đổi (Bubble, Clock, Plant, Toothbrush... chỉ có màu, số, bật/tắt, văn bản).

Mô tả mới của Person vẫn nằm trong `_FIGURES`; mọi sửa ở (e) là sửa code Python (không phải DB), thuộc task áp dụng sau khi duyệt.

---

## Creator duyệt (2026-12-02)

- Duyệt toàn bộ bản nháp.
- Germ: CÁCH GỌI dùng `variant={0|1|2|3}` (JSX hợp lệ).
- Person: dùng mô tả KHÔNG ghi số.
- `{{materials}}` theo mẫu ở mục (b): nhóm theo group, dòng `<tên nhóm>: name (ai_description), …`.
