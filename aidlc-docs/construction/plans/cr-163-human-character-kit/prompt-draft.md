# CR-163 — Bản nháp câu chữ prompt (T2)

**Đã duyệt trước — Creator 2026-12-19.** T7 chép nguyên văn các khối "MỚI" dưới đây vào seed và code; không
sửa chữ. Thiết kế: [design.md](/Users/hoangbaminhngoc/Documents/Project/ConceptFlow/.claude/worktrees/feature-cr-163-human-character-kit/aidlc-docs/construction/plans/cr-163-human-character-kit/design.md) mục 1, 2.5, 4, 5, 6.

Quy ước: khối "CŨ" chép nguyên văn từ file hiện tại (để T7 thay đúng chỗ, mỗi đoạn CŨ xuất hiện đúng một
lần trong file của nó). Khối "MỚI" là chữ cuối. Đây là bản nháp, chưa áp vào file nào.

Bốn biến hướng dẫn mới của bộ vẽ (khai ở `GUIDE_VARIABLES[GUIDE_FIGURE]`, mục 3.5): `{{person_views}}`,
`{{person_poses}}`, `{{person_slots}}` (nối bằng `, ` từ `PERSON_VIEWS`, `PERSON_POSES`, `PERSON_SLOTS` trong
`vocabulary.json`, như `{{moods}}`) và `{{person_body}}` (sinh từ `person-body.json`, dạng ở mục 2.2).

Tóm tắt chỗ đổi:

| # | File | Chỗ |
|---|---|---|
| 1 | `domain/system_prompts/illustration_drawer.txt` | 5 đoạn trong câu "Trước khi trả lời, tự soát…" |
| 2 | `domain/illustration_helpers/illustration_helpers_vi.txt` | mục `<Person>`, `<Wear>`, hàm hình học, `{{person_body}}`, ví dụ (thêm vào nhóm `illustration`) |
| 3.1 | `domain/drawer_prompts.py` | `_KIND_TEXT[KIND_CHARACTER]` |
| 3.2 | `domain/drawer_prompts.py` | `_HUMAN_DETAIL_TEXT` (mới; thay `_DETAIL_TEXT` khi `type_id == "human"`) |
| 3.3 | `domain/drawer_prompts.py` | `_human_type_text` (mới; thay `_type_text` khi `type_id == "human"`) |
| 3.4 | `domain/drawer_prompts.py` | `_ARTICULATION_HEAD_HUMAN` (mới; thay `_ARTICULATION_HEAD` khi `type_id == "human"`) |
| 4 | `domain/illustration.py` | hàng `Person` của `_FIGURES` |

---

## 1. `domain/system_prompts/illustration_drawer.txt` — câu "Trước khi trả lời, tự soát…"

Năm thay thế nhỏ, mỗi đoạn CŨ là chuỗi con duy nhất của file. Phần còn lại của câu giữ nguyên.

### 1a

CŨ:
```
bọc trong Figure; khối chính là <Shape material color>
```
MỚI:
```
bọc trong Figure (hình dựng từ <Person> đã được <Person> tự bọc); khối chính là <Shape material color>
```

### 1b

CŨ:
```
số gradient tự viết và số hình con đúng mức chi tiết ở phần yêu cầu dựng;
```
MỚI:
```
số gradient tự viết và số hình con đúng mức chi tiết ở phần yêu cầu dựng (hình bọc <Person> không tính số hình con, mức chi tiết áp cho mảnh <Wear>);
```

### 1c

CŨ:
```
màu mặc định là màu tự nhiên của vật, màu chính là prop color; nhân vật và con vật dựng trên <Rig> với đủ <Bone> của bộ xương, mắt miệng bằng <Eyes>, <Brows>, <Mouth>;
```
MỚI:
```
màu mặc định là màu tự nhiên của vật, màu chính là prop color (người thì da và tóc là màu tự nhiên, màu trang phục lấy mã hex từ bảng màu); người (tài sản loại human, hay hình là một người) dựng từ <Person> với trang phục bằng <Wear>, không tự vẽ thân, đầu, mặt, không dựng <Rig skeleton="humanoid">; con vật và nhân vật hoá dựng trên <Rig> với đủ <Bone> của bộ xương, mắt miệng bằng <Eyes>, <Brows>, <Mouth>;
```

### 1d

CŨ:
```
hình cần nhiều góc thì có prop angle và một nhánh vẽ cho từng góc trong yêu cầu dựng;
```
MỚI:
```
hình cần nhiều góc thì có prop angle và một nhánh vẽ cho từng góc trong yêu cầu dựng (với <Person>: truyền view={angle}; mảnh <Wear> khác nhau theo góc thì ghi view hay dùng con dạng hàm đọc b);
```

### 1e

CŨ:
```
material, skeleton, tên xương, mood, view, motion chỉ dùng đúng tên trong danh sách linh kiện
```
MỚI:
```
material, skeleton, tên xương, mood, view, motion, pose, slot, layer chỉ dùng đúng tên trong danh sách linh kiện
```

---

## 2. `domain/illustration_helpers/illustration_helpers_vi.txt`

File hiện **không có** mục `<Person>` (chỉ thư viện hình có). Thêm khối MỚI dưới đây vào nhóm
`Từ './conceptflow-mini/illustration':`, ngay sau dòng `- Hằng màu: INK (…), WHITE, SHADE (…), BLUSH.` và
trước dòng trống rồi `Từ './conceptflow-mini/material':`.

CŨ (neo để chèn, giữ nguyên dòng này):
```
- Hằng màu: INK (#3A1F4B, nét và mắt), WHITE, SHADE (đen dùng cho bóng với opacity thấp), BLUSH.
```

MỚI: khối ở mục 2.1 ngay dưới (chèn nguyên văn ngay sau dòng neo trên).

### 2.1 Khối MỚI để chèn (chép nguyên văn)

```
- <Person view pose stretch ground mood age outfit hairStyle framing glasses talking skin hair shirt pants shoe {...fig}> — NGƯỜI dựng sẵn của kit: thân, đầu, mặt, tóc, tay chân, áo thường, ba góc, nhiều dáng. BẮT BUỘC dùng cho mọi hình là một người (tài sản loại human); KHÔNG tự vẽ thân, đầu, mặt, tay chân và KHÔNG dựng <Rig skeleton="humanoid">. <Person> tự bọc <Figure>, tự vẽ mặt và chớp mắt (không dùng <Eyes>, <Brows>, <Mouth> cho nó), nhận ...fig: FigureProps. Hộp 260 × 420 (framing="bust": 260 × 234). Việc của bạn là chọn tham số theo mô tả tài sản, mô tả trạng thái và mã hex của bảng màu, rồi vẽ trang phục bằng <Wear>:
  - view — CHỈ một trong: {{person_views}} (mặc định "front"). "three_quarter" và "side" quay mặt sang PHẢI màn hình, muốn quay trái thì dùng flip của fig. Hình có prop angle thì truyền view={angle}.
  - pose — CHỈ một trong: {{person_poses}} (mặc định "stand"). "float" là người trôi trong không gian, mặc định không có bóng sàn. toPose + poseT (0..1) trộn sang dáng khác trong cùng một góc; không có chuyển tiếp giữa hai góc.
  - stretch — số 0..1, kéo giãn người dọc theo trục thân, dùng được với mọi dáng. Muốn kéo theo một hướng trong cảnh thì xoay cả hình bằng rotate.
  - ground — true: có bóng sàn, chân đứng trên sàn; false: không bóng sàn. Mặc định false khi pose là "float", còn lại true.
  - mood — một trong: {{moods}}; age — "child"|"adult"|"elder"; outfit — "shirt"|"coat"|"dress"; hairStyle — "short"|"long"|"bald"|"bun"; framing — "full"|"bust"; glasses, talking — bật/tắt.
  - skin, hair — màu tự nhiên của người, không ép theo bảng màu. shirt, pants, shoe — màu áo, quần, giày thường: lấy mã hex từ bảng màu.
  - Khi cần: cycle={{name: "walk"|"run"}}, actions + duration (chuỗi dáng theo frame), reach={{limb: "L"|"R", to: [x, y]}} (một tay với tới điểm), lookAt={{to: [x, y]}} (đầu nhìn theo điểm). Chỉ dùng khi mô tả yêu cầu cần chuyển động đó.
  - Con của <Person>: các <Wear> là trang phục; phần tử khác là vật cầm, chỉ hiện ở pose="hold".
- <Wear slot view side layer replace> — MỘT mảnh trang phục của <Person>. PHẢI là con trực tiếp của <Person>. Kit gắn mảnh vào đúng xương của chỗ gắn nên mảnh đi theo mọi dáng và mọi góc; bạn không tự xoay, không tự làm tối bên xa, không tự tính bóng. Con là phần tử, hoặc hàm (b) => phần tử nhận số liệu của chỗ gắn. Chỉ vẽ phần khác áo thường; áo thường (outfit) kit đã có.
  - slot — CHỈ một trong: {{person_slots}}. Ở thân: head, hair, back, torso, hips, hipHem (vạt dưới, chỉ viết con dạng hàm). Ở tay chân: upperArm, foreArm, wrist, hand, thigh, shin, foot.
  - view — chỉ vẽ ở góc này (một trong: {{person_views}}); bỏ trống là mọi góc. side — "L"|"R", chỉ cho chỗ gắn ở tay chân; bỏ trống là cả hai bên. "L" là bên trái màn hình ở góc "front", là bên GẦN người xem ở "three_quarter" và "side"; "R" là bên xa (kit tự làm tối).
  - layer — "under" (ngay dưới lớp làm sẵn của chỗ gắn) hoặc "over" (ngay trên, mặc định). replace — ẩn lớp làm sẵn của chỗ gắn (ở đúng góc và bên mảnh áp dụng) để thay bằng mảnh của bạn: ví dụ mũ thì <Wear slot="hair" replace> vừa ẩn tóc vừa giữ mặt.
  - Khung toạ độ của mảnh, viết đúng khung này (không dùng toạ độ hộp 260 × 420):
    - head, hair, back, torso, hips, hipHem: ĐƠN VỊ THÂN của góc ở dáng nghỉ, gốc (0, 0) ở giữa hông, x sang phải màn hình, y hướng xuống; ở "three_quarter" và "side" +x là hướng mặt. Mảnh tự xoay theo đầu, thân, hông khi đổi dáng. Số đo lấy từ bảng thân người bên dưới hay từ b.
    - upperArm, foreArm, thigh, shin: KHUNG XƯƠNG — gốc ở khớp trên của xương (vai, khuỷu, hông, gối), +y chạy dọc xương tới khớp dưới (dài b.length), +x là bên phải màn hình khi xương thẳng xuống. Một mảnh dùng được cho mọi góc và mọi dáng.
    - wrist, hand: KHUNG CỔ TAY — gốc ở cổ tay, +y theo hướng cẳng tay đi ra (bàn tay ở +y, đồng hồ đeo tay ở −y); b.thumb (1 hay −1) là phía +x hay −x của ngón cái.
    - foot: KHUNG MẮT CÁ — gốc ở mắt cá, +y theo hướng cẳng chân; ở "three_quarter" và "side" +x là hướng mũi giày; ở "front" mũi giày hướng về người xem, b.outward (1 hay −1) là phía ngoài.
  - b (WearBody): view, age, slot, side ("L"|"R"|null), far (bên xa); chỗ gắn ở thân: joints (neck, head, shoulderL, shoulderR, hipL, hipR, root, waist — mỗi khớp là [x, y]), torso, pants, collar (mảng điểm [x, y] của đường viền), headSize ({rx, ry}); chỗ gắn ở tay chân: length (độ dài xương), r1, r2 (bán kính thân trần ở đầu trên, đầu dưới xương), thumb, outward; hipHem: hem ({waistL, waistR, kneeL, kneeR}, theo dáng hiện tại). Mảnh đổi theo góc thì đọc b (joints, torso…) hay ghi view, đừng dùng một hình cố định cho mọi góc.
  - Thứ tự vẽ do kit lo (từ sau ra trước: back, tóc sau, thân, hips, chân, hipHem, tay, mặt, tóc trước, rồi mảnh over); layer chỉ chọn trước hay sau lớp làm sẵn của CHÍNH chỗ gắn đó.
  - Luật: side chỉ dùng cho chỗ gắn ở tay chân. Chỗ gắn nào đã có mảnh riêng cho một góc (ghi view) thì mọi góc của hình phải có mảnh của chỗ gắn đó (một mảnh cho đúng góc, hoặc một mảnh không ghi view). Bộ phận cơ thể (đầu, thân, tay, chân, mắt, miệng) do <Person> lo, không viết <Part> cho chúng; chỉ mảnh trang phục có cử động riêng mới là <Part>, đặt trong <Mechanism> bên trong mảnh <Wear> đó.
- smoothPath(points, tension?): string, taperPath(a, b, r1, r2): string, puffPoints(points, k, centre): [x, y][] (cũng import từ './conceptflow-mini/illustration') — hàm hình học thuần cho mảnh <Wear>, trả về chuỗi hay mảng dùng làm d của <Shape>: smoothPath nối các điểm thành đường cong kín mượt; taperPath vẽ thân thuôn từ điểm a tới điểm b, bán kính r1 rồi r2; puffPoints phóng các điểm ra khỏi một tâm với hệ số k (áo phồng hơn thân). Ví dụ vẽ phần tay áo theo khung xương: <Shape material="fabric" color={…} d={taperPath([0, 0], [0, b.length], b.r1 + 4, b.r2 + 4)} />.
- Thân người (đơn vị thân; dùng để đặt mảnh <Wear> ở chỗ gắn thân, trong code lấy cùng số này từ b):
{{person_body}}
- Ví dụ <Person> có trang phục (hình một người thợ đội mũ, mặc áo ghi lê; angle và state do component nhận; mã hex lấy từ bảng màu):
  const VEST = '#E8A33D'; const CAP = '#E4572E';
  <Person {...fig} view={angle} pose={look.pose} mood={look.mood} shirt={SHIRT} pants={PANTS}>
    <Wear slot="torso">
      {(b) => <Shape material="fabric" color={VEST} d={smoothPath(puffPoints(b.torso, 1.06, [b.joints.neck[0], b.joints.root[1]]))} />}
    </Wear>
    <Wear slot="hair" replace>
      {(b) => <Shape material="plastic" color={CAP} ellipse={{cx: b.joints.head[0], cy: b.joints.head[1] - b.headSize.ry * 0.7, rx: b.headSize.rx * 1.05, ry: b.headSize.ry * 0.42}} />}
    </Wear>
  </Person>
  Mảnh dùng b.joints và b.headSize nên tự đúng ở cả ba góc; chỉ có nhánh state/view riêng khi mảnh thật sự khác hình.
```

Ghi chú cho T7 về khối trên:
- `{{person_views}}`, `{{person_poses}}`, `{{person_slots}}`, `{{person_body}}` nằm đúng chỗ như trên; mọi
  `{{` khác trong khối (`cycle={{name: …}}`, `reach={{limb: …}}`, `lookAt={{to: …}}`, `ellipse={{cx: …}}`) có dấu
  hai chấm nên `_PLACEHOLDER_RE` (`\{\{([a-z][a-z0-9_]*)\}\}`) không coi là biến.
- `{{moods}}` đã có sẵn trong `GUIDE_VARIABLES`.
- Giá trị `age`, `outfit`, `hairStyle`, `framing` viết cứng như hàng `Person` của thư viện hôm nay (xem mục
  Câu hỏi mở 4).
- Ví dụ cuối chưa được render thử; T8 nên dựng ví dụ này trong kit test hay render một lần để chắc mũ nằm trên
  đầu ở cả ba góc (xem Câu hỏi mở 3).

### 2.2 Dạng đề nghị của `{{person_body}}` (cho T6/T7 sinh từ `person-body.json`, không phải câu chữ để chép)

Ngắn gọn, mỗi dòng một góc, không giải thích (phần giải thích đã có ở trên), số lấy nguyên từ JSON:

```
  độ dài xương: upperArm <n>, foreArm <n>, thigh <n>, shin <n>; bán kính đầu trên → đầu dưới: upperArm <n> → <n>, foreArm <n> → <n>, thigh <n> → <n>, shin <n> → <n>; đầu rx <n> ry <n>; sàn y <sole>, đỉnh tóc y <top>
  front: neck [x, y], head [x, y], shoulderL [x, y], shoulderR [x, y], hipL [x, y], hipR [x, y], root [x, y], waist [x, y]
  three_quarter: (cùng các khớp)
  side: (cùng các khớp)
```

Mỗi dòng góc thụt hai khoảng trắng như dòng đầu. Đường viền `torso`, `pants`, `collar` không đưa vào bảng
(dài, AI đọc từ `b.torso`, `b.pants`, `b.collar`); mục Rủi ro 7 của design.md (prompt dài) là lý do.

---

## 3. `domain/drawer_prompts.py`

### 3.1 `_KIND_TEXT[KIND_CHARACTER]`

CŨ:
```python
    KIND_CHARACTER: "LOẠI: NHÂN VẬT (character) — dựng trên <Rig> với đủ <Bone> của một bộ xương trong danh "
                    "sách linh kiện; biểu cảm theo mood và các tư thế mô tả yêu cầu.",
```
MỚI:
```python
    KIND_CHARACTER: "LOẠI: NHÂN VẬT (character) — người dựng từ <Person> của kit, trang phục khác áo thường vẽ "
                    "bằng <Wear> (xem LOẠI CHI TIẾT human); con vật và nhân vật hoá dựng trên <Rig> với đủ "
                    "<Bone> của một bộ xương trong danh sách linh kiện; biểu cảm theo mood và các tư thế mô "
                    "tả yêu cầu.",
```

### 3.2 Mức chi tiết khi `type_id == "human"`

Thêm hằng mới ngay sau `_DETAIL_TEXT`. `build_instruction` dùng `_HUMAN_DETAIL_TEXT[build.detail]` thay cho
`_DETAIL_TEXT[build.detail]` khi `build.type_id == "human"`. Số gradient giữ khớp `MAX_GRADIENTS` như
`_DETAIL_TEXT` (8, 4, không).

MỚI:
```python
#: Đoạn 1 khi tài sản là người: thân người do `<Person>` lo nên không tính số hình con; mức chi tiết áp cho
#: các mảnh `<Wear>`.
_HUMAN_DETAIL_TEXT = {
    DetailLevel.RICH: "MỨC CHI TIẾT: KỸ (rich) — hình được xem gần hoặc là thứ video nói về: thân người do "
                      "<Person> lo, không tính số hình con; vẽ kỹ trang phục bằng <Wear>, mỗi chỗ gắn cần "
                      "đổi là một mảnh nhiều khối, nếp, viền, phụ kiện; gradient tự viết tối đa 8.",
    DetailLevel.MEDIUM: "MỨC CHI TIẾT: VỪA (medium) — thân người do <Person> lo, không tính số hình con; "
                        "trang phục bằng vài mảnh <Wear> ở các chỗ gắn chính, đủ để nhận ra ngay; gradient "
                        "tự viết tối đa 4.",
    DetailLevel.SILHOUETTE: "MỨC CHI TIẾT: GIẢN LƯỢC (silhouette) — hình chỉ thấy nhỏ hoặc ở xa: thân người "
                            "do <Person> lo, không tính số hình con; áo thường hoặc ít mảnh <Wear> đơn giản, "
                            "mỗi mảnh một vật liệu; không gradient tự viết.",
}
```

### 3.3 Đoạn LOẠI CHI TIẾT khi `type_id == "human"`

`_type_text(found)` đầu hàm: nếu `found.type_id == "human"` thì trả `_human_type_text(found)`. Hàm mới (chữ là
nội dung cần chép; cách tách hàm do T7 quyết):

```python
def _human_type_text(found: AssetType) -> str:
    """Đoạn loại chi tiết của người: dựng từ `<Person>`, trang phục bằng `<Wear>`, bộ phận cơ thể do kit lo."""
    return (
        "LOẠI CHI TIẾT: human — người. Khâu dựng chuyển động sẽ điều khiển hình theo yêu cầu của loại này: "
        f"{found.layer_hints}. Dựng hình CHỈ từ <Person> của kit (xem danh sách linh kiện): không tự dựng "
        "<Rig skeleton=\"humanoid\">, không tự vẽ thân, đầu, mặt, tay chân. Chọn view (nối từ prop angle: "
        "view={angle}), pose, stretch, mood, age, outfit, hairStyle, glasses và màu skin, hair, shirt, pants, "
        "shoe theo mô tả tài sản, mô tả từng trạng thái và mã hex của bảng màu; mỗi trạng thái là một nhánh "
        "đổi các tham số đó (và mảnh <Wear> nếu trạng thái đổi trang phục). Phần trang phục khác áo thường "
        "vẽ bằng <Wear slot …> là con trực tiếp của <Person>, mỗi mảnh ở đúng chỗ gắn và đúng khung toạ độ "
        "của chỗ gắn đó; mảnh khác nhau theo góc thì ghi view hay dùng con dạng hàm đọc b. Chỗ gắn nào đã có "
        "mảnh riêng cho một góc thì mọi góc của hình đều phải có mảnh của chỗ gắn đó. Bộ phận cơ thể (đầu, "
        "thân, tay, chân, mắt, miệng) do <Person> lo, không viết <Part> cho chúng; chỉ mảnh trang phục có "
        "cử động riêng mới là <Part> trong <Mechanism> bên trong mảnh <Wear>.")
```

### 3.4 Đoạn BỘ PHẬN CỬ ĐỘNG khi `type_id == "human"`

Thêm hằng mới ngay sau `_ARTICULATION_HEAD`; `build_instruction` dùng nó thay `_ARTICULATION_HEAD` khi
`build.type_id == "human"` (danh sách `- {part} — điểm xoay: {pivot}` giữ nguyên).

MỚI:
```python
_ARTICULATION_HEAD_HUMAN = (
    "BỘ PHẬN CỬ ĐỘNG — bộ phận nào dưới đây là bộ phận cơ thể (đầu, thân, tay, chân, bàn tay, bàn chân…) "
    "thì do <Person> lo qua pose, KHÔNG viết <Part> cho nó. Bộ phận còn lại (mảnh trang phục hay phụ kiện "
    "cử động) là MỘT <Part name=\"…\"> riêng, name chép đúng từng ký tự, pivot đặt tại điểm xoay ghi kèm "
    "theo khung toạ độ của mảnh <Wear> mang nó, nằm trong một <Mechanism> đặt bên trong mảnh <Wear> đó "
    "(không đặt <Mechanism> trong <Bone>). Vẽ mỗi bộ phận tách khỏi khối bên cạnh đủ để thấy nó cử động; "
    "mọi phần khác giữ đúng phong cách:")
```

### 3.5 Biến hướng dẫn mới (code, không phải câu chữ)

`GUIDE_VARIABLES[GUIDE_FIGURE]` thêm `"person_views", "person_poses", "person_slots", "person_body"`;
`VOCABULARY_VARIABLES` thêm `"person_views": "PERSON_VIEWS", "person_poses": "PERSON_POSES", "person_slots":
"PERSON_SLOTS"`; `person_body` sinh từ `load_person_body()` theo dạng ở mục 2.2.

---

## 4. `domain/illustration.py` — hàng `Person` của `_FIGURES` (thư viện hình, shot-writing đọc)

Hàng là tuple `(tên, tiêu đề, thư mục, thẻ, mô tả, cách gọi)`. Chỉ đổi hai phần tử cuối (mô tả, cách gọi).

CŨ (mô tả):
```
Người nhìn thẳng, nhiều dáng, nhiều nét mặt, ba lứa tuổi, nhiều kiểu áo và tóc, có cỡ gần mặt, nói được.
```
MỚI (mô tả):
```
Người nhìn thẳng, ba phần tư hoặc nghiêng (quay phải; quay trái bằng flip), nhiều dáng kể cả trôi trong không gian, kéo giãn dọc thân, nhiều nét mặt, ba lứa tuổi, nhiều kiểu áo và tóc, trang phục khác áo thường mặc bằng <Wear> theo chỗ gắn, có cỡ gần mặt, nói được.
```

CŨ (cách gọi, chép nguyên văn từ file, trong chuỗi Python các dấu nháy kép đã có `\"`):
```
<Person pose=\"stand\"|\"sit\"|\"wave\"|\"point\"|\"think\"|\"cheer\"|\"ouch\"|\"shrug\"|\"walk\"|\"hold\"|\"reach\"|\"crouch\"|\"jump\"|\"lookUp\" mood=\"neutral\"|\"happy\"|\"sad\"|\"worried\"|\"surprised\"|\"pain\"|\"angry\" age=\"child\"|\"adult\"|\"elder\" outfit=\"shirt\"|\"coat\"|\"dress\" hairStyle=\"short\"|\"long\"|\"bald\"|\"bun\" framing=\"full\"|\"bust\" talking glasses shirt pants skin hair /> — 260×420 (framing=\"bust\": 260×234)
```
MỚI (cách gọi, cùng cách viết `\"` trong chuỗi Python):
```
<Person view=\"front\"|\"three_quarter\"|\"side\" pose=\"stand\"|\"sit\"|\"wave\"|\"point\"|\"think\"|\"cheer\"|\"ouch\"|\"shrug\"|\"walk\"|\"hold\"|\"reach\"|\"crouch\"|\"jump\"|\"lookUp\"|\"float\" stretch ground mood=\"neutral\"|\"happy\"|\"sad\"|\"worried\"|\"surprised\"|\"pain\"|\"angry\" age=\"child\"|\"adult\"|\"elder\" outfit=\"shirt\"|\"coat\"|\"dress\" hairStyle=\"short\"|\"long\"|\"bald\"|\"bun\" framing=\"full\"|\"bust\" talking glasses shirt pants shoe skin hair>…<Wear slot view side layer replace>…</Wear></Person> — 260×420 (framing=\"bust\": 260×234)
```

Ghi chú: `walk` vẫn có trong danh sách (là dáng đứng + chu kỳ bước, như design mục 1.1). Thứ tự giá trị `view`
theo `PERSON_VIEWS`, `pose` theo `PERSON_POSES` với `float` ở cuối.

---

## 5. Máy kiểm nói gì với AI (đối chiếu, không phải đoạn chép)

Các luật của design mục 5.2 và chỗ prompt nói tới chúng, để T7 kiểm không sót:

| Luật | Điều AI phải làm | Câu chữ trong prompt |
|---|---|---|
| H1 | có `<Person` khi loại `human` | 1c, 2.1 (mở đầu mục `<Person>`), 3.3 |
| H2 | không `<Rig skeleton="humanoid">` | 1c, 2.1, 3.3 |
| H3 | không khai góc ngoài 3 góc của `<Person>` | KHÔNG nhắc trong prompt (xem Câu hỏi mở 1) |
| W1 | `<Wear>` là con trực tiếp của `<Person>` | 2.1 (mục `<Wear>`), 3.3 |
| W2 | `side` chỉ ở chỗ gắn tay chân | 2.1 (mục `<Wear>`, ý `side` và mục Luật) |
| W3 | chỗ gắn có mảnh riêng cho một góc thì đủ mọi góc | 2.1 (mục Luật), 3.3 |
| W4 (cảnh báo) | mảnh thuộc `head, hair, back, torso, hips, foot` đổi theo góc, không dùng một hình cho mọi góc | 2.1 (đoạn `b (WearBody)`), 3.3 |
| G1 | `view={angle}` | 1d, 2.1, 3.3 |
| P1/P2 | không `<Part>` cho bộ phận cơ thể | 2.1 (mục Luật), 3.3, 3.4 |
| S4, S12, S16 | miễn số hình con, màu qua `skin hair shirt pants shoe` và màu mảnh, `<Person>` tự bọc `<Figure>` | 1a, 1b, 1c, 3.2 |

---

## 6. Câu hỏi mở (khuyến nghị đi kèm)

1. **H3 không nhắc trong prompt.** Prompt không nói "góc back/top không vẽ được": `{{person_views}}` đã liệt kê
   3 góc, và H3 chặn ở máy kiểm, nơi Creator thấy lỗi và bỏ góc ở bước 11. Khuyến nghị giữ như bản nháp (thêm vào
   chỉ làm prompt dài và nhắc cứng tên góc `back`, `top` sẽ lỗi thời khi có CR thêm góc `back`).
2. **Mức SILHOUETTE bỏ "không mặt".** `<Person>` luôn có mặt, nên câu "không mặt" của `_DETAIL_TEXT` không đặt
   ở bản người. Khuyến nghị giữ như bản nháp.
3. **Ví dụ thợ đội mũ chưa render.** Số `0.7`, `0.42`, `1.06` và việc mũ nằm trên trán (không che mắt) ở cả ba
   góc chưa được kiểm bằng ảnh. Khuyến nghị: T8 dựng ví dụ này trong kit test và render `stand` × 3 góc trước khi
   seed vào DB; nếu mũ lệch, chỉ chỉnh hệ số trong ví dụ (đúng cùng số ở mục 2.1), không đổi chữ khác.
4. **`age`, `outfit`, `hairStyle`, `framing` viết cứng** trong mục `<Person>` (như hàng thư viện hôm nay) thay vì
   biến hướng dẫn riêng, vì design chỉ thêm 4 biến. Khuyến nghị giữ; nếu Creator muốn tránh lệch khi kit thêm giá
   trị thì cần thêm biến và danh sách vào `vocabulary.ts` (đổi code ngoài phạm vi T2).
5. **`drawer_guides.figure` do Creator sửa.** Mục 2.1 chỉ vào được nếu hướng dẫn đang dùng là bản gốc; T7 kiểm
   như design mục 8.9 và dừng hỏi nếu khác. Prompt hệ thống ở 1a–1e nằm trong llm-db: tuân theo ghi chú re-seed
   (build lại chủ sở hữu seed, kiểm không có bản Creator sửa đang dùng).
6. **Độ dài.** Mục 2.1 thêm khoảng 1,0–1,3 nghìn token vào mọi lượt vẽ hình (kể cả hình không phải người), cộng
   `{{person_body}}` khoảng 150 token. Đã giữ bảng thân gọn (mục 2.2). Nếu Creator thấy dài, phần có thể lược mà
   không mất ý chính: dòng `b (WearBody)` khi chưa cần `hipHem`, và dòng `cycle, actions, reach, lookAt`.

Không có điểm nào của design mơ hồ tới mức đổi hành vi; không dừng để hỏi.
