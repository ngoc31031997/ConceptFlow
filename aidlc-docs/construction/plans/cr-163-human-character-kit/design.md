# CR-163 — Thiết kế `<Person>` mới: 3 góc, nhiều dáng, trang phục theo chỗ gắn

Tài liệu thiết kế của T1. T3–T8 làm đúng những gì ghi ở đây; chỗ nào cần chỉnh khi đối chiếu ảnh render
thì ghi lại giá trị cuối trong báo cáo của task đó. Quyết định kiến trúc: [ADR-0082](/Users/hoangbaminhngoc/Documents/Project/ConceptFlow/.claude/worktrees/feature-cr-163-human-character-kit/aidlc-docs/decisions/ADR-0082-human-figure-kit.md).

Hình mẫu đã chốt: [prototype/person.js](/Users/hoangbaminhngoc/Documents/Project/ConceptFlow/.claude/worktrees/feature-cr-163-human-character-kit/aidlc-docs/construction/plans/cr-163-human-character-kit/prototype/person.js)
(`preview.html` lưới dáng × góc, `astro.html` hàng phi hành gia, `single.html` một hình).

Chỉ service `rendering` đổi.

---

## 0. Tóm tắt quyết định

| # | Quyết định |
|---|---|
| D1 | Viết lại `Person` trong file mới `src/conceptflow-mini/person.tsx`; `illustration.tsx` re-export `Person`, `PersonProps`, `PersonPose`, `Wear`… nên mọi `import {Person} from './conceptflow-mini/illustration'` giữ nguyên. |
| D2 | Hình học vẽ theo **đơn vị thân** của hình mẫu (hông ở `(0,0)`, y hướng xuống), đổi sang toạ độ hộp 260×420 bằng một hàm `toBox` duy nhất. `Rig`, `Bone`, `HeldAt`, `reach`, framing bust vẫn chạy trên toạ độ hộp như hôm nay. |
| D3 | **Dáng nghỉ (rest) của mỗi góc = dáng `stand` của hình mẫu ở góc đó.** Nhờ vậy bảng góc khớp góc thẳng (`front`) giữ đúng giá trị `HUMANOID_POSES` hiện có (kit test cũ vẫn đúng), và mỗi góc có bảng riêng tính tương đối với dáng nghỉ của nó. |
| D4 | Bảng dáng theo góc nằm ở `skeleton.tsx` (`HUMANOID_VIEW_POSES`), cạnh `HUMANOID_POSES`; `RigMotion` có thêm `view` (chỉ cho bộ xương `humanoid`). Bộ xương khác không đổi gì. |
| D5 | `L` = tay/chân bên trái màn hình ở góc thẳng = **tay/chân gần** ở góc ba phần tư và nghiêng (người quay mặt sang phải màn hình). Ở hai góc này, động tác một tay (`wave`, `point`, `think`, `reach`) dùng tay gần `L`. |
| D6 | `stretch` (0..1) là phép co giãn theo trục thân (trong xương `hips`), không phải một dáng: dùng được với mọi dáng. |
| D7 | Trang phục: kit chỉ làm sẵn **áo thường** (`outfit` = `shirt` / `coat` / `dress`, như hôm nay). Trang phục khác (phi hành gia, bác sĩ, công nhân, đầu bếp, giáo viên…) AI vẽ bằng `<Wear slot>` con của `<Person>`, từng mảnh theo chỗ gắn; mảnh đi theo xương ở mọi dáng. Không có bộ phi hành gia trong code sản phẩm. |
| D8 | Một nguồn số liệu thân người chung cho TS và Python: `src/conceptflow-mini/person-body.json` (khớp, độ dài xương, bán kính, đường viền thân từng góc). Python đọc nó để sinh bảng toạ độ khớp cho prompt bộ vẽ. |
| D9 | Tài sản dự án loại `human` phải dựng từ `<Person>`; không tự dựng `<Rig skeleton="humanoid">`; không áp số hình con tối thiểu (S4) cho code bọc `<Person>`. Góc `back` và `top` chưa có ở `<Person>`: tài sản `human` khai các góc đó bị báo lỗi H3. |
| D10 | Màu da và tóc là màu tự nhiên (mặc định theo hình mẫu), không ép theo bảng màu dự án; màu trang phục mới thì AI lấy theo bảng màu. |

---

## 1. API

### 1.1 Props của `<Person>`

`PersonProps extends FigureProps` (x, y, size, rotate, flip, scale, opacity, still — như mọi hình của kit).

| Prop | Kiểu | Mặc định | Mới / giữ | Ghi chú |
|---|---|---|---|---|
| `view` | `PersonView` = `'front' \| 'three_quarter' \| 'side'` | `'front'` | **mới** | `three_quarter` và `side` quay mặt sang **phải màn hình**; quay trái dùng `flip` của `Figure`. Đổi `view` là cắt cảnh, không có chuyển tiếp giữa hai góc. |
| `pose` | `PersonPose` (14 dáng cũ + `'float'`) | `'stand'` | giữ + `float` | `walk` vẫn là `stand` + chu kỳ walk. |
| `toPose`, `poseT` | `PersonPose`, số 0..1 | — , 0 | giữ | Trộn hai dáng **trong cùng một góc**. |
| `actions`, `duration` | `RigAction[]`, số khung | — | giữ | Tên dáng trong `actions` tra bảng của `view` hiện tại. |
| `cycle` | `CycleSpec` (`walk` \| `run`) | — | giữ | Ở `three_quarter`/`side` chân bước ra trước/sau (mục 3.3). |
| `reach` | `PersonReach` | — | giữ, nới | `{limb: 'L' \| 'R'; to: P2; amount?; bend?; joints?}`. `joints` **không còn bắt buộc**: thiếu thì kit tự lấy khớp vai–khuỷu–cổ tay ở dáng nghỉ của `view` hiện tại (toạ độ hộp). Có `joints` thì dùng đúng như truyền (cách gọi cũ). |
| `lookAt` | `{to: P2; head?: P2}` | — | giữ, nới | `head` không còn bắt buộc: thiếu thì kit lấy tâm đầu của `view`. |
| `stretch` | số 0..1 | 0 | **mới** | Kéo giãn dọc thân (mục 3.4). Ngoài 0..1 bị kẹp; `NaN` là lỗi dựng. |
| `ground` | boolean | `false` khi `pose` (và `toPose` nếu có) là `float`, còn lại `true` | **mới** | `true`: có `GroundShadow`, `stretch` neo ở đế giày. `false`: không bóng sàn, `stretch` neo ở giữa thân. |
| `framing` | `'full' \| 'bust'` | `'full'` | giữ | bust: hộp 260×234, cắt từ đỉnh đầu − 24 xuống ngực, ở cả 3 góc. |
| `mood` | `Mood` | `'neutral'` | giữ | |
| `age` | `'child' \| 'adult' \| 'elder'` | `'adult'` | giữ | Mục 2.4. |
| `outfit` | `'shirt' \| 'coat' \| 'dress'` | `'shirt'` | giữ | Áo thường làm sẵn; `<Wear replace>` thay từng lớp của nó. |
| `hairStyle` | `'short' \| 'long' \| 'bald' \| 'bun'` | `short` (`bald` khi elder) | giữ | Vẽ đủ 4 kiểu × 3 góc (T3). |
| `glasses` | boolean | `true` khi elder | giữ | |
| `talking` | boolean | `false` | giữ | |
| `skin` | màu | `'#E9B99A'` | giữ, đổi mặc định | Màu tự nhiên. |
| `hair` | màu | `'#2E2440'` (`'#B9B4C7'` khi elder) | giữ, đổi mặc định | Màu tự nhiên (mặc định cũ `#5B2C6F` là tím). |
| `shirt` | màu | `'#2BB6A8'` | giữ | |
| `pants` | màu | `'#2D3E73'` | giữ | |
| `shoe` | màu | `'#2B2140'` | **mới** | Trước đây viết cứng trong code. |
| `children` | `ReactNode` | — | giữ, nới | Các phần tử `<Wear>` là trang phục; phần còn lại là vật cầm, chỉ hiện ở dáng `hold` như hôm nay. |

Hộp giữ nguyên: **260 × 420** (bust **260 × 234**), `size` mặc định 420 (bust 260). Cảnh cũ không xô lệch.

Kiểu xuất thêm từ `illustration.tsx` (re-export từ `person.tsx`): `PersonView`, `PersonSlot`, `PersonReach`,
`WearProps`, `WearBody`, `Wear`, và các hàm hình học cho mảnh trang phục `smoothPath`, `taperPath`,
`puffPoints` (mục 4.6). `PERSON_BODY` (nội dung `person-body.json`) cũng xuất để AI đọc toạ độ khớp nếu cần.

### 1.2 `<Wear>`

```ts
interface WearProps {
  slot: PersonSlot;            // chỗ gắn (mục 4.1)
  view?: PersonView;           // chỉ dùng ở góc này; bỏ trống = mọi góc
  side?: 'L' | 'R';            // chỉ chỗ gắn ở tay chân; bỏ trống = cả hai bên
  layer?: 'under' | 'over';    // vẽ ngay dưới / ngay trên lớp làm sẵn của chỗ gắn; mặc định 'over'
  replace?: boolean;           // ẩn lớp làm sẵn của chỗ gắn (ở góc và bên mà mảnh này áp dụng)
  children: React.ReactNode | ((b: WearBody) => React.ReactNode);
}
```

Chi tiết ở mục 4.

---

## 2. Khung toạ độ theo góc

### 2.1 Đơn vị thân và đổi sang hộp

- Mọi số hình học trong `person-body.json` và trong mảnh `<Wear>` là **đơn vị thân** của hình mẫu: gốc
  `(0,0)` ở giữa hông, x sang phải màn hình, y hướng xuống. Ở `three_quarter` và `side`, +x là hướng mặt.
- Đổi sang hộp: `toBox([x, y]) = [130 + K·x, FLOOR − K·(SOLE − y)]`, bán kính nhân `K`.
  - `FLOOR = 410` (sàn của hộp, chỗ `GroundShadow` như hôm nay).
  - `SOLE` = y đơn vị thân của đế giày ở dáng đứng (hình mẫu ≈ 189: mắt cá 170 + elip giày).
  - `TOP` = y của đỉnh tóc (hình mẫu ≈ −270).
  - `K = (FLOOR − 40) / (SOLE − TOP)` ≈ 0,806, để đỉnh đầu người lớn nằm ở y ≈ 40 như hôm nay.
  - T3 đo `SOLE`, `TOP` từ hình đã chuyển và ghi vào `person-body.json`; `K` tính từ đó, không viết tay.
- `Rig` dùng `height={420}` như cũ: `lower`/`lift` vẫn là phần của chiều cao hộp.
- Kit vẽ mọi khối bằng `toBox` lúc dựng (pivot của `<Bone>`, toạ độ `<Shape>`). Mảnh `<Wear>` do AI vẽ thì
  viết bằng đơn vị thân; `Person` bọc mảnh trong `<g transform>` đổi sang hộp (mục 4.3).

### 2.2 Khớp ở dáng nghỉ (đơn vị thân, từ `VIEW` của hình mẫu)

Tên trong hình mẫu → tên trong kit: `shN → shoulderL`, `shF → shoulderR`, `hipN → hipL`, `hipF → hipR`.

| Khớp | front | three_quarter | side |
|---|---|---|---|
| `neck` | (0, −148) | (5, −148) | (0, −148) |
| `head` (tâm đầu) | (0, −210) | (7, −210) | (5, −210) |
| `shoulderL` (gần) | (−46, −134) | (−38, −134) | (−2, −134) |
| `shoulderR` (xa) | (46, −134) | (34, −137) | (4, −137) |
| `hipL` (gần) | (−21, −10) | (−16, −10) | (1, −10) |
| `hipR` (xa) | (21, −10) | (17, −10) | (−4, −10) |
| `root` (pivot xương `hips`) | (0, −60) | (0, −60) | (0, −60) |
| `waist` (pivot xương `spine`) | (0, −40) | (2, −40) | (0, −40) |
| tay/chân xa vẽ sau thân | không (cả hai bên cùng gần) | có (`R` tối hơn) | có (`R` tối hơn) |

Dáng nghỉ của tay chân (góc tuyệt đối theo quy ước của hình mẫu: 0 = chỉ xuống, +90 = chỉ sang phải
màn hình; `[xương trên, xương dưới]`), lấy từ `POSE.stand` của hình mẫu:

| | front | three_quarter | side |
|---|---|---|---|
| tay `L` | [−9, −4] | [−8, 0] | [5, 22] |
| tay `R` | [9, 4] | [8, 14] | [−9, −4] |
| chân `L` | [−2, 0] | [−3, 0] | [3, 0] |
| chân `R` | [2, 0] | [4, 1] | [−3, −1] |

Khuỷu, cổ tay, gối, mắt cá ở dáng nghỉ = khớp trên + độ dài xương theo hướng đó (như hàm `arm()`/`leg()` của hình mẫu).

### 2.3 Kích thước (đơn vị thân, người lớn)

| | giá trị |
|---|---|
| độ dài xương | `upperArm` 68, `foreArm` 60, `thigh` 96, `shin` 84 |
| bán kính (đầu trên → đầu dưới) | `upperArm` 13 → 11,5; `foreArm` 11,5 → 10; `thigh` 19 → 14,5; `shin` 14,5 → 12 |
| bàn tay | elip 12 × 10 tâm cách cổ tay 9 theo hướng cẳng tay; ngón cái elip 5 × 7 lệch 9 sang bên ngón cái |
| giày | front: elip 15 × 11 tâm cách mắt cá 8, lệch ra ngoài 3; three_quarter/side: elip 21 × 10,5 tâm cách mắt cá 6 xuống và 9 về hướng mặt, đế tối hơn |
| đầu | elip trứng rx 41, ry 47 (side: mặt nghiêng vẽ theo đường riêng của hình mẫu), cổ capsule r 12 cao 26 |
| thân, quần, cổ áo | các đa giác `torso`, `pants`, `collar` của `VIEW[view]`, làm trơn bằng catmull-rom (`smooth` của hình mẫu) |

Quy ước góc của hình mẫu (0 = xuống, dương = ngược chiều kim đồng hồ trên màn hình, tuyệt đối) **khác**
quy ước của `Rig` (độ, dương = thuận chiều kim đồng hồ, tương đối với xương cha và với dáng nghỉ). Đổi:
`rig_trên = −(proto_trên − nghỉ_trên)`, `rig_dưới = −((proto_dưới − proto_trên) − (nghỉ_dưới − nghỉ_trên))`.
Góc `head` và `tilt` của hình mẫu dùng `rotate()` của SVG nên cùng chiều với `Rig`: `rig_head = head`,
`rig_hips = tilt`.

### 2.4 Tuổi

- `adult`: số liệu trên.
- `child`: thân (`torso`, `pants`) × 0,78 theo chiều dọc quanh `waist`, độ dài và bán kính tay chân × 0,78,
  đầu × 1,08; đế giày vẫn ở `FLOOR`, nên đỉnh đầu thấp hơn người lớn (≈ y 90). Đây là giá trị khởi đầu, T3
  chỉnh khi so ảnh và ghi giá trị cuối vào `person-body.json` (`ages.child`).
- `elder`: hình người lớn, tóc xám, `bald` và kính mặc định như hôm nay.

### 2.5 `person-body.json`

```json
{
  "units": "body",
  "floor": 410, "sole": 189, "top": -270,
  "lengths": {"upperArm": 68, "foreArm": 60, "thigh": 96, "shin": 84},
  "radii": {"upperArm": [13, 11.5], "foreArm": [11.5, 10], "thigh": [19, 14.5], "shin": [14.5, 12]},
  "head": {"rx": 41, "ry": 47},
  "ages": {"child": {"torso": 0.78, "limbs": 0.78, "head": 1.08}},
  "views": {
    "front": {
      "joints": {"neck": [0, -148], "head": [0, -210], "shoulderL": [-46, -134], "shoulderR": [46, -134],
                 "hipL": [-21, -10], "hipR": [21, -10], "root": [0, -60], "waist": [0, -40]},
      "rest": {"armL": [-9, -4], "armR": [9, 4], "legL": [-2, 0], "legR": [2, 0]},
      "torso": [[-14, -160], "…"], "pants": [[-40, -42], "…"], "collar": [[-15, -160], [0, -138], [15, -160]],
      "farBehind": false
    },
    "three_quarter": {"…": "…"},
    "side": {"…": "…"}
  }
}
```

Số `sole`, `top` ở trên là của hình mẫu; T3 ghi số đo thật. `person.tsx` import JSON này; Python đọc nó qua
`domain.kits.load_person_body()` (T6) để sinh biến `{{person_body}}` của hướng dẫn bộ vẽ (T7).

---

## 3. Dáng theo góc

### 3.1 Cách cắm vào `Rig`

- `skeleton.tsx`:
  - `HUMANOID_POSES` giữ nguyên giá trị (là bảng của `front`), thêm `float`.
  - Thêm `HUMANOID_VIEW_POSES: Record<PersonView, Record<HumanoidPose, PoseDef>>` với
    `front: HUMANOID_POSES`. `POSES.humanoid` vẫn là `HUMANOID_POSES`.
  - `RigMotion.view?: PersonView`. `poseOf(skeleton, name, view)`: với `humanoid` tra
    `HUMANOID_VIEW_POSES[view ?? 'front']`; bộ xương khác mà có `view` là lỗi dựng
    ("view chỉ dùng cho bộ xương humanoid"). `poseAt`, `blend`, `solveRig` chuyền `view` xuống.
  - `cycleAngles(skeleton, cycle, seconds, view?)`: `humanoid` + `front` giữ công thức hiện có; `three_quarter`,
    `side` dùng công thức mục 3.3.
  - Dáng trôi có chuyển động nhẹ khi không `still`: cộng `hips ±2°`, `armL/armR ±4°`, `thighL/thighR ±3°`,
    chu kỳ 3 giây, lệch pha nhau; tắt khi `still`.
- Kit test: mỗi tên trong `PERSON_POSES` (trừ `walk`) có trong bảng của cả 3 góc, và ngược lại.
- `Person` đặt `motion.view = view`. `reach` và `lookAt` tính trên khớp của `view` đó.

### 3.2 Bảng dáng × góc

Góc `Rig`: độ, dương = thuận chiều kim đồng hồ trên màn hình, tương đối với xương cha và với dáng nghỉ của
góc đó. Ở `three_quarter`/`side` (mặt quay phải): tay chân **âm = ra trước** (về hướng mặt), dương = ra sau;
`spine`/`hips` dương = đổ người về trước; `head` dương = cúi, âm = ngẩng. Ô trống = 0.

Cột `front` là `HUMANOID_POSES` hiện có (không đổi góc). Cột `three_quarter` và `side` là giá trị khởi đầu
do thiết kế đặt: T4 render lưới, được chỉnh mỗi góc tối đa ±15° cho đúng dáng và ghi giá trị cuối trong báo
cáo; đổi nhiều hơn thì dừng hỏi. `lower` ghi "tính" nghĩa là T4 tính từ hình học sao cho mông chạm ghế
(`sit`) hay đế giày chạm sàn (`crouch`), không đoán.

| pose | front | three_quarter | side |
|---|---|---|---|
| `stand` | {} | {} | {} |
| `sit` | thighL −8, thighR 8, shinL 8, shinR −8; lower 0.28 (bảng chung) → **lower 0.1328, foreshorten 0.72** (bảng `front` của Person) | thighL −70, shinL 70, thighR −66, shinR 66, armL −20, foreArmL −35, armR −15, foreArmR −35; **lower 0.112** | thighL −88, shinL 88, thighR −84, shinR 84, armL −25, foreArmL −35, armR −20, foreArmR −35; **lower 0.1552** |
| `wave` | armR −150, foreArmR −15, head 4 | armL **160**, foreArmL 15, head −4 | armL **−150**, foreArmL **−5**, head −4 |
| `point` | armR −85, foreArmR 0, head −3 | armL −95, foreArmL −5, head −3 | armL −88, foreArmL 0, head −3 |
| `think` | armR −35, foreArmR −125, head 6 | armL −30, foreArmL −125, head 6 | armL −20, foreArmL −135, head 6 |
| `cheer` | armL 160, armR −160, foreArmL −10, foreArmR 10, head −4 | armL 150, foreArmL −10, armR −150, foreArmR 10, head −6 | armL **−150**, foreArmL **5**, armR −155, foreArmR −10, head −8 |
| `ouch` | armL 40, armR −40, foreArmL −105, foreArmR 105, spine 8, head 10 | spine 8, head 10, armL −30, foreArmL −100, armR −25, foreArmR −100, thighL −8, shinL 12 | spine 12, head 10, armL −35, foreArmL −95, armR −30, foreArmR −95, thighL −12, shinL 18, thighR −6, shinR 12 |
| `shrug` | armL 35, armR −35, foreArmL −50, foreArmR 50, head 5 | armL 30, foreArmL −55, armR −25, foreArmR 55, head 5 | armL 8, foreArmL −75, armR 5, foreArmR −75, spine −2, head −6 |
| `hold` | armL 25, armR −25, foreArmL −70, foreArmR 70 | armL −30, foreArmL −60, armR −15, foreArmR −60 | armL −25, foreArmL −65, armR −20, foreArmR −65 |
| `reach` | armR −100, foreArmR −10, spine −4 | armL −105, foreArmL −10, spine 5 | armL −110, foreArmL −10, spine 8 |
| `crouch` | thighL 60, thighR −60, shinL −100, shinR 100, spine 6; lower 0.2 (bảng chung) → **lower 0.1318** (bảng `front` của Person) | thighL −80, shinL 110, thighR −70, shinR 105, spine 15, head −8, armL −40, foreArmL −20, armR −30, foreArmR −20; **lower 0.1452** | thighL −105, shinL 125, thighR −95, shinR 120, spine 22, head −12, armL −50, foreArmL −20, armR −40, foreArmR −20; **lower 0.1955** |
| `jump` | armL 140, armR −140, thighL 20, thighR −20, shinL −35, shinR 35; lift 0.14 | armL 140, armR −140, thighL −35, shinL 60, shinR 40; lift 0.14 | armL **−140**, foreArmL **5**, armR −145, foreArmR −10, thighL −45, shinL 70, thighR −5, shinR 45; lift 0.14 |
| `lookUp` | head −16, spine −3 | head −16, spine −3 | head −16, spine −3 |
| `walk` | `stand` + cycle walk | `stand` + cycle walk | `stand` + cycle walk |
| `float` | hips −5, head −6, armL 95, foreArmL 39, armR −91, foreArmR −33, thighL 18, shinL −24, thighR −10, shinR −48 | hips 9, head 6, armL 104, foreArmL 42, armR −100, foreArmR −24, thighL 23, shinL −35, thighR −16, shinR −51 | hips 26, head −14, armL −131, foreArmL 49, armR 139, foreArmR −25, thighL −29, shinL 53, thighR 15, shinR 54 |

Hàng `float` đổi đúng từ `POSE.float` của hình mẫu theo công thức mục 2.3 (không phải giá trị khởi đầu: T4
giữ nguyên, chỉ đổi nếu ảnh render lệch hình mẫu và ghi lại lý do). Ví dụ `side`, tay `L`: hình mẫu
[136, 104], nghỉ [5, 22] → trên −(136 − 5) = −131; dưới −((104 − 136) − (22 − 5)) = 49.

`front` của các dáng cũ có thể phải chỉnh `lower`/`lift` (không chỉnh góc) vì hình học mới khác; T4 ghi lại.
`sit` vẽ ghế đẩu theo vị trí hông mới ở cả 3 góc (ở `side` ghế nhìn ngang).

**Giá trị cuối (T4, đo trên ảnh render và bằng kit test).** Số in đậm ở bảng trên là số T4 đổi; mọi góc đổi
nằm trong ±15° so với giá trị khởi đầu: `three_quarter wave armL` +15; `side wave armL` +15, `foreArmL` +15;
`side cheer armL` +15, `foreArmL` +15; `side jump armL` +15, `foreArmL` +15. Lý do: ở góc nghiêng tay `L`
nghỉ đã gập khuỷu 17° (`rest.armL` [5, 22]) nên các giá trị khởi đầu đưa cẳng tay ngửa ra sau đầu và tay
che mặt; ở ba phần tư `wave` 145 đưa tay ra sau lưng. Với giới hạn ±15°, tay gần giơ cao ở `side cheer`/`jump`
vẫn che một phần má (tay gần ở trước mặt khi nhìn nghiêng); muốn đẩy tay ra trước hơn phải vượt ±15°.
- `lower` của `sit`/`crouch` đo bằng hình học (đế giày thấp nhất chạm sàn y 410), kit test
  `person_poses.test.mjs` giữ sai số ≤ 1,5 đơn vị hộp ở cả 3 góc, người lớn và trẻ em.
- `HUMANOID_POSES` (bảng chung cho mọi `Rig` humanoid khác) **không đổi** giá trị nào, chỉ thêm `float`;
  `HUMANOID_VIEW_POSES.front` = `HUMANOID_POSES` cùng góc, chỉ `sit` và `crouch` có `lower` riêng đo trên chân
  của Person. `sit` ở góc thẳng không ngồi được nếu chỉ hạ hông (chân thẳng xuyên sàn), nên `PoseDef` có
  thêm `foreshorten` (0..1, đùi chĩa về người xem): Person vẽ đùi ngắn lại theo phần đó (`sit` góc thẳng 0,72).
- Trẻ em: `lower` đo trên chân người lớn; Person nhấc hình lên `lower · 420 · (1 − limbs)` để chân ngắn
  vẫn chạm sàn.
- Trong hộp ở `stretch = 0` (đo): `jump` ra trên hộp tới `lift`; `float` (đúng hình mẫu) đưa bàn tay (`front`
  ≈ 7) và bàn chân xa (`side` ≈ 12) ra ngoài cạnh hộp; `point`/`reach` góc thẳng (góc giữ từ `HUMANOID_POSES`)
  đưa bàn tay ra cạnh phải ≈ 17 / 1 đơn vị hộp. Kit test cho phép đúng các phần đó.
- Dáng trôi: `PoseDef.drift` (biên độ hips 2°, tay 4°, đùi 3°, chu kỳ 3 s, lệch pha theo thứ tự xương),
  trộn như góc khi chuyển dáng, tắt khi `still`.
- `lookAt` ở `three_quarter`/`side`: đầu gật xuống / ngẩng lên theo độ cao của điểm (ở góc thẳng vẫn nghiêng
  đầu về phía điểm như cũ), giới hạn 30°.

### 3.3 Chu kỳ ở `three_quarter` và `side`

Với `turns = seconds / period`, `s = sin(2π·turns)`, `k = amount`; hệ số góc ba phần tư `f = 0.85`, nghiêng `f = 1`:

| xương | walk | run |
|---|---|---|
| `thighL` | −24·k·f·s | −42·k·f·s |
| `thighR` | +24·k·f·s | +42·k·f·s |
| `shinL` | 34·k·f·max(0, −sin(2π(turns + 0.25))) | 70·k·f·max(0, −sin(2π(turns + 0.25))) |
| `shinR` | 34·k·f·max(0, sin(2π(turns + 0.25))) | 70·k·f·max(0, sin(2π(turns + 0.25))) |
| `armL` | +18·k·f·s | +38·k·f·s |
| `armR` | −18·k·f·s | −38·k·f·s |
| `foreArmL`, `foreArmR` | 0 | −50·k (cẳng tay gập ra trước) |
| `spine` | 2·k·sin(4π·turns) | 8·k (đổ về trước) + 3·k·sin(4π·turns) |

Ràng buộc T4 phải giữ: gối chỉ gập về sau (`shin` ≥ 0 so với đùi ở hai góc này), tay đánh ngược pha với
chân cùng bên, bàn chân ra trước lúc đùi ra trước. Pha của `shin` được phép chỉnh để bước trông tự nhiên.

**T4 chỉnh pha:** công thức trên gập gối của chân đang chống (đùi đang lùi về sau). Bản cuối đảo dấu:
`shinL = k_gối·max(0, sin(2π(turns + 0.25)))`, `shinR = k_gối·max(0, −sin(2π(turns + 0.25)))`, nên gối gập ở
chân đang vung ra trước và thẳng ở chân đang chống (kit test kiểm điều này).
`front` giữ công thức hiện có.

### 3.4 `stretch`

- `sx = 1 − 0.28·stretch`, `sy = 1 + 0.38·stretch` (ở 1 đúng như `[0.72, 1.38]` của hình mẫu).
- Áp **trong** xương `hips`, nên co giãn theo trục thân: người trôi nghiêng thì giãn theo chiều thân của
  họ. Muốn giãn theo một hướng trong cảnh (ví dụ hướng về hố đen) thì xoay cả hình bằng `rotate`.
- Điểm neo: `ground` = `true` → đế giày (người cao lên, chân vẫn trên sàn); `false` → `root` (giữa thân).
- Hình có thể ra ngoài hộp theo chiều dọc tối đa ≈ 19 % chiều cao mỗi đầu khi `stretch = 1`, như `jump`
  đã ra ngoài hộp hôm nay. Kit test "trong hộp" của T4 chạy với `stretch = 0`.
- `HeldAt` (dáng `hold`) và `reach` tính qua cùng phép biến đổi, nên vật cầm vẫn ở giữa hai tay.
- T4: điểm neo khi `ground` là đế giày trong khung của chính hình (`410 − lower·420·limbs`), nên người ngồi
  hay ngồi xổm giãn từ đế giày đang chạm sàn.

### 3.5 `HeldAt`, `reach`, `lookAt` ở mọi góc

- Điểm giữa hai bàn tay tính qua chuỗi đầy đủ: `foreArm` → `arm` → `spine` → `stretch` → `hips` →
  `lower`/`lift`/`squash` → `figurePoint` (T4: `stretch` nằm trong xương `hips` như mục 3.4, nên đứng trước
  `hips` trong chuỗi). Hàm `posePerson` của `person.tsx` là chuỗi duy nhất cho vật cầm, ghế đẩu và kit test.
- T4: `reach` đưa điểm đích ngược qua chuỗi (`lower` → `hips` → `stretch` → `spine`) về khung của tay lúc nghỉ
  rồi mới giải IK, nên cổ tay chạm điểm ở mọi dáng và góc khi không giãn; khi giãn, cánh tay giãn theo thân
  nên cổ tay lệch một chút.
- `reach` không có `joints`: kit đưa `{root: shoulder, mid: elbow, tip: wrist}` ở dáng nghỉ của `view`, toạ độ hộp.
- `lookAt` không có `head`: kit đưa tâm đầu của `view`, toạ độ hộp.

---

## 4. Trang phục và chỗ gắn

### 4.1 Chỗ gắn

| `slot` | Xương mang | Lớp làm sẵn (áo thường) | Khung toạ độ của mảnh | Đổi theo góc |
|---|---|---|---|---|
| `head` | `head` | cổ, tai, mặt, mắt, mũi, miệng, má | đơn vị thân của góc (tâm đầu ở `joints.head`) | có |
| `hair` | `head` | tóc sau (dưới thân) + tóc trước | như `head` | có |
| `back` | `spine` | không có | đơn vị thân của góc | có |
| `torso` | `spine` | áo (`shirt` / `coat` / `dress` phần trên) + cổ áo | đơn vị thân của góc | có |
| `hips` | `hips` | khối quần quanh hông (đường viền `pants`) + thắt lưng | đơn vị thân của góc | có |
| `hipHem` | `hips` | vạt `dress`, vạt `coat`; `shirt` thì không có | đơn vị thân, **chỉ dạng hàm** (dùng `b.hem` theo khung hình hiện tại) | có (qua `b.hem`) |
| `upperArm` | `armL` / `armR` | tay áo trên | khung xương | không |
| `foreArm` | `foreArmL` / `foreArmR` | tay áo dưới + cổ tay áo | khung xương | không |
| `wrist` | `foreArmL` / `foreArmR` | không có | khung cổ tay | không |
| `hand` | `foreArmL` / `foreArmR` | bàn tay (da) + ngón cái | khung cổ tay | không |
| `thigh` | `thighL` / `thighR` | ống quần trên | khung xương | không |
| `shin` | `shinL` / `shinR` | ống quần dưới | khung xương | không |
| `foot` | `shinL` / `shinR` | giày | khung mắt cá | có |

Danh sách trong `vocabulary.ts`:
`PERSON_SLOTS = ['head','hair','back','torso','hips','hipHem','upperArm','foreArm','wrist','hand','thigh','shin','foot']`,
`PERSON_LIMB_SLOTS = ['upperArm','foreArm','wrist','hand','thigh','shin','foot']` (nhận `side`),
`PERSON_VIEW_SLOTS = ['head','hair','back','torso','hips','foot']` (hình đổi theo góc).

`hair` và `hips` thêm vào danh sách ban đầu của Creator: `hair` để mũ, mũ trùm, mũ bảo hiểm ẩn tóc mà vẫn
giữ mặt; `hips` vì khối quần quanh hông không nằm trên đùi hay thân, bộ đồ liền (phi hành gia, công nhân)
phải thay được nó. Tên `hipHem` viết camelCase thay cho "hip-hem" để là tên prop hợp lệ.

### 4.2 Khung toạ độ của mảnh

- **Đơn vị thân của góc** (`head`, `hair`, `back`, `torso`, `hips`, `hipHem`): như mục 2.1, ở dáng nghỉ.
  Kit đặt mảnh vào đúng xương nên mảnh xoay theo `head`/`spine`/`hips` khi đổi dáng.
- **Khung xương** (`upperArm`, `foreArm`, `thigh`, `shin`): gốc ở khớp trên của xương (vai, khuỷu, hông,
  gối), +y dọc xương tới khớp dưới (dài `b.length`), +x là bên phải màn hình khi xương thẳng xuống. Cùng
  một mảnh dùng được cho mọi góc và mọi dáng.
- **Khung cổ tay** (`wrist`, `hand`): gốc ở cổ tay, +y theo hướng cẳng tay đi ra (bàn tay ở +y, đồng hồ ở
  −y). `b.thumb` (+1 hay −1) là phía +x hay −x của ngón cái ở góc và bên đó.
- **Khung mắt cá** (`foot`): gốc ở mắt cá, +y theo hướng cẳng chân; ở `three_quarter`/`side` +x là hướng
  mũi giày (hướng mặt); ở `front` mũi giày hướng về người xem, `b.outward` (+1 / −1) là phía ngoài.

### 4.3 Cách kit đặt mảnh

`Person` gom các phần tử `<Wear>` trong `children` (đi qua mảng và Fragment, bỏ `null`/`false`), lọc theo
`view` của nó, rồi với mỗi lớp trong thứ tự vẽ (4.4):

1. vẽ các mảnh `layer="under"` của chỗ gắn;
2. vẽ lớp làm sẵn, trừ khi có mảnh `replace` cho đúng góc và bên đó;
3. vẽ các mảnh `layer="over"` (mặc định).

Mảnh được bọc `<g transform>` đổi từ khung của nó sang toạ độ hộp (`toBox`, rồi xoay theo hướng nghỉ của
xương với khung xương), đặt bên trong `<Bone>` mang nó. Mảnh tay chân không có `side` được vẽ hai lần, mỗi
bên một lần, với `b.side` tương ứng.

Ghi chú cài đặt (T5):
- Mỗi mảnh nằm trong `<g data-cf-wear={slot} data-cf-side={side}>` (kit test đọc thuộc tính này).
- `Shape` trong mảnh không ghi `unit` thì bóng và viền sáng tính theo cỡ khối của chỗ gắn, theo đơn vị
  thân, như khối của kit: thân 104, đầu/tóc 82, tay chân 50, cổ tay/bàn tay/bàn chân 24 (nhân tỉ lệ tuổi).
  Hướng sáng được xoay theo khung xương lúc nghỉ, nên mảnh tay chân nhận sáng cùng phía với thân.
- Con không phải `<Wear>` vẫn là vật cầm; `<Wear>` lồng trong một phần tử khác (vd. `<g>`) là lỗi dựng
  "`<Wear>` phải là con trực tiếp của `<Person>`" ngay cả khi không ở dáng `hold`.

**Tay chân xa** (`R` ở `three_quarter`/`side`): kit bọc lớp làm sẵn và mảnh `<Wear>` của bên đó trong cùng
một bộ lọc tối của kit (`feComponentTransfer`, độ dốc ≈ 0.82, tương đương `shade(−0.18)` của hình mẫu). AI
không tự làm tối; S1 (không tự viết `<filter>`) vẫn áp cho code của AI, không áp cho kit.

Lỗi dựng (thông báo tiếng Việt, như các lỗi kit khác):
- `<Wear>` render ngoài `<Person>` (component `Wear` tự chạy, không có context của `Person`) → lỗi
  "`<Wear>` phải là con trực tiếp của `<Person>`".
- `side` ở chỗ gắn không thuộc `PERSON_LIMB_SLOTS`; `slot`/`view`/`layer` ngoài danh sách → lỗi.
- `hipHem` với con không phải hàm → lỗi (vạt phải đi theo đùi ở khung hình hiện tại).

### 4.4 Thứ tự vẽ

Một xương có thể được render nhiều lần (cùng `name`, cùng cha) để xen lớp của nó giữa lớp của xương khác;
`Bone` hôm nay đã cho phép điều này, T3 thêm kit test để nó tiếp tục được phép.

**front** (cả hai bên cùng gần):
1. `back` (spine)
2. `head` under, `hair` under, tóc sau (head)
3. `torso` (spine)
4. `hips` (hips)
5. chân `R` rồi `L`: `thigh`, `shin`, `foot`
6. `hipHem`
7. tay `R` rồi `L`: `upperArm`, `foreArm`, `wrist`, `hand`
8. cổ, mặt, tai, nét mặt (`head`), tóc trước (`hair`), `hair` over, `head` over
9. cổ áo (thuộc lớp `torso`, vẽ sau đầu như hình mẫu)

**three_quarter, side** (tay chân `R` là bên xa):
1. tay `R` (tối): `upperArm`, `foreArm`, `wrist`, `hand`
2. chân `R` (tối): `thigh`, `shin`, `foot`
3. `back`
4. `head` under, `hair` under, tóc sau
5. `torso`
6. `hips`
7. chân `L`: `thigh`, `shin`, `foot`
8. `hipHem`
9. mặt, nét mặt, tóc trước, `hair` over, `head` over
10. cổ áo
11. tay `L`: `upperArm`, `foreArm`, `wrist`, `hand`

Chi tiết cài đặt (T5):
- Lớp `torso`: mảnh `under`/`over` vẽ ngay dưới/trên thân áo ở bước 3 (dưới đầu); cổ áo ở bước sau đầu là
  một phần của lớp làm sẵn, `replace` ẩn cả cổ áo. Thứ cần nằm đè lên cổ (vòng cổ bộ đồ) thì vẽ ở `head` over.
- Lớp `head` làm sẵn gồm cả tai sau đầu (góc thẳng) và kính; `head` under vẽ trước tai sau đầu,
  `hair` under trước tóc sau.
- Tay: tay áo dưới làm sẵn vẫn nằm dưới tay áo trên (khuỷu là đầu tay áo trên); `foreArm` under vẽ trước
  nó, còn cổ tay áo, `foreArm` over, `wrist`, `hand` vẽ sau `upperArm`. Chân: ống quần dưới và giày làm sẵn
  nằm dưới đùi; `shin` under, `foot` under vẽ trước chúng; `shin` over, `foot` over vẽ sau `thigh`.
  Nên khi mọi lớp bị thay, thứ tự mảnh là `upperArm`, `foreArm`, `wrist`, `hand` / `thigh`, `shin`, `foot`.
- Vạt `coat` và váy `dress` làm sẵn cũng đi theo đùi (`hemFollowingThighs`): điểm càng thấp càng theo góc
  đùi, từ ngang gối trở xuống theo hẳn; góc thẳng mỗi bên theo đùi bên đó, góc nghiêng phía trước vạt theo
  đùi đưa ra trước hơn, phía sau theo đùi lùi hơn. Đùi ở 0° thì hình y như trước.

Cây `<Bone>` vẫn đúng `skeletons.json` (`hips` gốc; `spine`, `thighL/R` con của `hips`; `head`, `armL/R`
con của `spine`…). Để xen lớp, `spine` và `head` được render nhiều lần trong `hips`, ví dụ ở `side`:
`hips{ spine{armR…}, thighR…, spine{back, head{tóc sau}, torso}, hipsLayer, thighL…, hipHem, spine{head{mặt, tóc trước}, cổ áo, armL…} }`.
`stretch` là một `<g>` bọc mọi thứ ngay trong `hips`.

### 4.5 `WearBody` — số liệu kit đưa cho con dạng hàm

```ts
interface WearBody {
  view: PersonView;
  age: PersonAge;
  slot: PersonSlot;
  side: 'L' | 'R' | null;        // null với chỗ gắn ở thân
  far: boolean;                  // bên xa (kit đã làm tối)
  // chỗ gắn ở thân — đơn vị thân của góc, dáng nghỉ, đã tính tuổi
  joints: Record<'neck' | 'head' | 'shoulderL' | 'shoulderR' | 'hipL' | 'hipR' | 'root' | 'waist', P2>;
  torso: P2[]; pants: P2[]; collar: P2[];
  headSize: {rx: number; ry: number};
  // chỗ gắn ở tay chân — khung xương
  length: number;                // độ dài xương (wrist/hand: độ dài cẳng tay; foot: độ dài cẳng chân)
  r1: number; r2: number;        // bán kính thân trần ở đầu trên, đầu dưới của xương
  thumb: 1 | -1;                 // wrist, hand
  outward: 1 | -1;               // foot ở front
  // hipHem — khung hình hiện tại, toạ độ của xương hips, đã theo dáng
  hem?: {waistL: P2; waistR: P2; kneeL: P2; kneeR: P2};
}
```

Giá trị T5 chốt: ở chỗ gắn thân `length`, `r1`, `r2` = 0, `thumb` = `outward` = 1; `thumb` chỉ có nghĩa ở
4 chỗ gắn tay (chân: 1); `outward` = −1 với `L`, +1 với `R` ở mọi góc. `hem.waistL`/`waistR` = hai đầu
trái/phải màn hình của đường viền `pants` ở độ cao `waist` (góc nghiêng: phía lưng / phía bụng); `kneeL`/
`kneeR` = gối sau khi xoay đùi (kể cả đùi rút ngắn khi `sit` góc thẳng). `WearHem` là tên kiểu của `hem`.

Bảng `joints`, độ dài và bán kính cũng nằm trong prompt bộ vẽ (biến `{{person_body}}`, sinh từ
`person-body.json`) để AI biết trước số mà không phải đoán.

### 4.6 Hàm hình học cho mảnh (xuất từ `illustration`)

- `smoothPath(points: P2[], tension = 1): string` — đường kín catmull-rom (hàm `smooth` của hình mẫu).
- `taperPath(a: P2, b: P2, r1: number, r2: number): string` — capsule thuôn (hàm `capsule` của hình mẫu).
- `puffPoints(points: P2[], k: number, centre: P2): P2[]` — phóng các điểm quanh một tâm (hàm `puff`).

Đều trả chuỗi/mảng thuần, dùng làm `d` của `<Shape>`; không tự tô bóng.

### 4.7 Ví dụ: tài sản dự án kiểu FallingPerson với bộ phi hành gia do AI vẽ

Tài sản loại `human`, góc `front | three_quarter | side`, trạng thái `free_fall`, `horizon_crossing`,
`inside_horizon`, `tidal_stretch`, `tidal_extreme`. Đây là code AI phải viết được; T6 dùng nó làm ca
"qua máy kiểm", T8 render thử nó (không lưu vào dự án thật). Phi hành gia chỉ có ở ví dụ và kit test (T5),
không có trong kit.

```tsx
import React from 'react';
import {
  Person, Wear, puffPoints, shadeOf, smoothPath, taperPath,
  type FigureProps, type Mood, type PersonPose, type PersonView,
} from './conceptflow-mini/illustration';
import {Shape} from './conceptflow-mini/material';

type State = 'free_fall' | 'horizon_crossing' | 'inside_horizon' | 'tidal_stretch' | 'tidal_extreme';

const SUIT = '#F2F5FA';
const TRIM = '#91A8C4';
const PACK = '#C9D3E2';
const VISOR = '#63DCEB';
const BOOT = '#5E7896';
const GOLD = '#F4C66A';
/** How far the suit stands out from the body, in body units. */
const PAD = 5;

/** Pose, stretch along the body and face of each state. */
const STATES: Record<State, {pose: PersonPose; stretch: number; mood: Mood}> = {
  'free_fall': {pose: 'float', stretch: 0, mood: 'neutral'},
  'horizon_crossing': {pose: 'float', stretch: 0, mood: 'surprised'},
  'inside_horizon': {pose: 'float', stretch: 0.2, mood: 'worried'},
  'tidal_stretch': {pose: 'cheer', stretch: 0.6, mood: 'pain'},
  'tidal_extreme': {pose: 'cheer', stretch: 1, mood: 'pain'},
};

/** Backpack [x, y, w, h] in body units per view; drawn behind the torso. */
const PACK_BOX: Record<PersonView, [number, number, number, number]> = {
  'front': [-58, -168, 116, 118],
  'three_quarter': [-70, -166, 66, 118],
  'side': [-66, -164, 44, 116],
};
/** Chest panel [x, y, w, h] in body units per view. */
const PANEL: Record<PersonView, [number, number, number, number]> = {
  'front': [-20, -118, 40, 28],
  'three_quarter': [-2, -118, 30, 28],
  'side': [8, -118, 14, 26],
};

/** An astronaut falling toward a black hole, built on the kit's Person; the suit is drawn per slot. */
export function FallingPerson({
  angle = 'front',
  state = 'free_fall',
  ...fig
}: FigureProps & {angle?: 'front' | 'three_quarter' | 'side'; state?: State}) {
  const look = STATES[state] ?? STATES['free_fall'];
  return (
    <Person
      {...fig}
      view={angle}
      pose={look.pose}
      stretch={look.stretch}
      mood={look.mood}
      ground={false}
      skin="#E9B99A"
      hair="#2E2440"
      shirt={SUIT}
      pants={SUIT}
      shoe={BOOT}
    >
      <Wear slot="back">
        {(b) => {
          const [x, y, w, h] = PACK_BOX[b.view];
          return <Shape material="plastic" color={PACK} rect={{x, y, w, h}} />;
        }}
      </Wear>
      <Wear slot="torso" replace>
        {(b) => {
          const [x, y, w, h] = PANEL[b.view];
          return (
            <>
              <Shape material="fabric" color={SUIT} d={smoothPath(puffPoints(b.torso, 1.1, [b.joints.neck[0], -70]))} />
              <Shape material="plastic" color={PACK} rect={{x, y, w, h}} />
              <Shape material="rubber" color={TRIM} ellipse={{cx: b.joints.neck[0] + (b.view === 'front' ? 0 : 4), cy: b.joints.neck[1] - 6, rx: b.view === 'side' ? 30 : 40, ry: 13}} />
            </>
          );
        }}
      </Wear>
      <Wear slot="hips" replace>
        {(b) => <Shape material="fabric" color={SUIT} d={smoothPath(puffPoints(b.pants, 1.1, [0, -10]))} />}
      </Wear>
      <Wear slot="upperArm" replace>
        {(b) => <Shape material="fabric" color={SUIT} d={taperPath([0, 0], [0, b.length], b.r1 + PAD, b.r2 + PAD)} />}
      </Wear>
      <Wear slot="foreArm" replace>
        {(b) => (
          <>
            <Shape material="fabric" color={SUIT} d={taperPath([0, 0], [0, b.length], b.r1 + PAD, b.r2 + PAD)} />
            <Shape material="rubber" color={TRIM} d={taperPath([0, -3], [0, 3], b.r1 + PAD + 1, b.r1 + PAD + 1)} />
            <Shape material="rubber" color={TRIM} d={taperPath([0, b.length - 7], [0, b.length - 1], b.r2 + PAD + 1, b.r2 + PAD + 1)} />
          </>
        )}
      </Wear>
      <Wear slot="wrist" side="L">
        {(b) => (
          <>
            <Shape material="metal" color={shadeOf(GOLD, -0.3)} d={taperPath([0, -16], [0, -11], b.r2 + PAD + 1, b.r2 + PAD + 1)} />
            <Shape material="metal" color={GOLD} ellipse={{cx: b.thumb * (4 + PAD), cy: -13.5, rx: 6.5, ry: 6.5}} />
            <Shape material="glass" color={SUIT} ellipse={{cx: b.thumb * (4 + PAD), cy: -13.5, rx: 4.2, ry: 4.2}} />
          </>
        )}
      </Wear>
      <Wear slot="hand" replace>
        {(b) => (
          <>
            <Shape material="rubber" color={shadeOf(TRIM, -0.06)} ellipse={{cx: b.thumb * 10.6, cy: 7, rx: 8.3, ry: 5.9}} />
            <Shape material="rubber" color={TRIM} ellipse={{cx: 0, cy: 10.6, rx: 11.8, ry: 14.2}} />
          </>
        )}
      </Wear>
      <Wear slot="thigh" replace>
        {(b) => <Shape material="fabric" color={SUIT} d={taperPath([0, 0], [0, b.length], b.r1 + PAD, b.r2 + PAD)} />}
      </Wear>
      <Wear slot="shin" replace>
        {(b) => (
          <>
            <Shape material="fabric" color={SUIT} d={taperPath([0, 0], [0, b.length], b.r1 + PAD, b.r2 + PAD)} />
            <Shape material="rubber" color={TRIM} d={taperPath([0, -3], [0, 3], b.r1 + PAD, b.r1 + PAD)} />
          </>
        )}
      </Wear>
      <Wear slot="foot" view="front" replace>
        {(b) => <Shape material="rubber" color={BOOT} ellipse={{cx: b.outward * 3, cy: 9.8, rx: 18.3, ry: 13.4}} />}
      </Wear>
      <Wear slot="foot" view="three_quarter" replace>
        {() => <Shape material="rubber" color={BOOT} ellipse={{cx: 9, cy: 7.3, rx: 25.6, ry: 12.8}} />}
      </Wear>
      <Wear slot="foot" view="side" replace>
        {() => <Shape material="rubber" color={BOOT} ellipse={{cx: 9, cy: 7.3, rx: 25.6, ry: 12.8}} />}
      </Wear>
      <Wear slot="head" layer="under">
        {(b) => <Shape material="glass" color={shadeOf(VISOR, -0.75)} opacity={0.55} ellipse={{cx: b.joints.head[0] + (b.view === 'front' ? 0 : 4), cy: b.joints.head[1] - 2, rx: 64, ry: 64}} />}
      </Wear>
      <Wear slot="head">
        {(b) => (
          <>
            <Shape material="glass" color={VISOR} opacity={0.14} ellipse={{cx: b.joints.head[0] + (b.view === 'front' ? 0 : 4), cy: b.joints.head[1] - 2, rx: 64, ry: 64}} />
            <Shape material="rubber" color={SUIT} ellipse={{cx: b.joints.neck[0], cy: b.joints.neck[1] - 4, rx: b.view === 'side' ? 34 : 44, ry: 10}} />
          </>
        )}
      </Wear>
    </Person>
  );
}
```

Ghi chú về ví dụ:
- `view={angle}` chuyền góc của tài sản vào `Person`: G1 coi đủ 3 góc (mục 5.2).
- Mã trạng thái viết thành chuỗi có nháy (`'free_fall': …`) để G2 nhận ra từng nhánh.
- Đồng hồ chỉ ở cổ tay gần (`side="L"`); ở `front` `L` là tay bên trái màn hình.
- Số đo găng tay, ủng lấy từ hình mẫu (× 1,18 và × 1,22); T5 dựng đúng bộ này trong kit test để so với
  `astro.html`. Ví dụ chỉ dùng prop sẵn có của `Shape` (`material`, `color`, `d`/`ellipse`/`rect`, `opacity`).
- Khung cổ tay có +y dọc cẳng tay, nên bàn tay (12 dọc × 10 ngang) là `rx` 11,8, `ry` 14,2 và ngón cái
  (7 ngang × 5 dọc) là `rx` 8,3, `ry` 5,9 (T5 sửa: bản đầu ghi đảo `rx`/`ry`). Ngón cái của kit nghiêng
  30°; ví dụ vẽ không nghiêng cho gọn, muốn nghiêng thì bọc trong `<g transform="rotate(…)">`.
- T5 đã kiểm: ví dụ qua `tscheck.mjs` không lỗi và render đủ lưới 3 góc × 5 trạng thái qua
  `illustration_preview.mjs`. Bản đầy đủ giống hình mẫu hơn (viền mũ, vệt sáng, đèn ở bảng ngực, đai lưng)
  nằm ở `kit_tests/fixtures/astronaut.tsx`.

---

## 5. Máy kiểm (Python, T6)

### 5.1 Từ vựng (`vocabulary.ts` → `vocabulary.json`)

Thêm: `PERSON_VIEWS = ['front','three_quarter','side']`, `'float'` vào cuối `PERSON_POSES`,
`PERSON_SLOTS`, `PERSON_LIMB_SLOTS`, `PERSON_VIEW_SLOTS` (mục 4.1), `PERSON_SIDES = ['L','R']`,
`WEAR_LAYERS = ['under','over']`. Thêm cả vào `VOCABULARY`. `npm run vocabulary` sinh lại JSON; kit test
`vocabulary.test.mjs` đã bắt lệch.

`vocabulary_rules.py` (luật V1), thêm vào `VALUE_PROPS`:
`("Person","view") → PERSON_VIEWS`, `("Wear","slot") → PERSON_SLOTS`, `("Wear","view") → PERSON_VIEWS`,
`("Wear","side") → PERSON_SIDES`, `("Wear","layer") → WEAR_LAYERS`; thêm vào `OBJECT_KEY_PROPS`:
`("Person","cycle") → ("name","CYCLE_NAMES")`.

`kits.py`: `load_person_body(project_dir)` đọc `person-body.json`, hỏng/thiếu thì báo lỗi cấu hình như
`load_vocabulary` (không có số dự phòng).

### 5.2 Luật mới và luật đổi (`illustration_style.py`)

"Code bọc `<Person>`" = mã có thẻ `<Person`.

| Mã | Mức | Điều kiện | Thông báo (ý) |
|---|---|---|---|
| **H1** | lỗi | `type_id == "human"`, hình (không phải nền), không có `<Person` | tài sản loại người phải dựng từ `<Person>` của kit; trang phục vẽ bằng `<Wear>` |
| **H2** | lỗi | `type_id == "human"` và có `<Rig` với `skeleton="humanoid"` | không tự dựng người bằng `<Rig skeleton="humanoid">`; dùng `<Person>` |
| **H3** | lỗi | `type_id == "human"` và `views` có góc ngoài `PERSON_VIEWS` (`back`, `top`) | `<Person>` chưa vẽ được góc …; bỏ góc đó ở bước 11 |
| **W1** | lỗi | `<Wear` nằm ngoài khoảng `<Person …>…</Person>` | `<Wear>` phải là con trực tiếp của `<Person>` |
| **W2** | lỗi | `<Wear>` có `side` chữ cố định và `slot` chữ cố định không thuộc `PERSON_LIMB_SLOTS` | `side` chỉ dùng cho chỗ gắn ở tay chân |
| **W3** | lỗi | có tài sản `views`; một `slot` có ít nhất một `<Wear>` mang `view` chữ cố định, mà một góc của tài sản (thuộc `PERSON_VIEWS`) không có `<Wear>` nào của slot đó với `view` ấy, cũng không có `<Wear>` nào của slot đó không ghi `view` | chỗ gắn … thiếu mảnh cho góc … |
| **W4** | cảnh báo | tài sản có ≥ 2 góc; `<Wear>` của slot thuộc `PERSON_VIEW_SLOTS`, không ghi `view`, con không phải hàm | mảnh … dùng cùng một hình cho mọi góc; vẽ theo góc (`view` hay con dạng hàm đọc `b`) |

Luật cũ đổi:

| Mã | Đổi |
|---|---|
| S16 | `<Person` cũng tính là đã bọc `Figure` (`Person` tự dựng `Figure`). |
| S4 | Không áp cho code bọc `<Person>` (số hình con do kit quyết). |
| S12 | Không áp cho code bọc `<Person>` (màu đi qua `skin`, `hair`, `shirt`, `pants`, `shoe` và màu mảnh `Wear`). |
| T1 | `<Person` tính là đã chia bộ phận. |
| G1 | Có `<Person … view={angle} …>` thì các góc thuộc `PERSON_VIEWS` coi như đã có nhánh; vẫn đòi prop `angle` ở chữ ký. Góc khác (`back`, `top`) vẫn đòi chuỗi như cũ (với `human` thì H3 báo trước). |
| P2 | Với `human`, `<Person` thoả "có bộ phận cử động" (xương của `Person`). Loại khác giữ nguyên. |
| P1 | Code bọc `<Person>`: bộ phận cử động là **bộ phận cơ thể** thì `Person` đã lo, không đòi `<Part>`; bộ phận khác (mảnh trang phục cử động: kính mũ lật, nắp ba lô) vẫn đòi `<Part name>` (trong `<Mechanism>` bên trong mảnh `<Wear>`). Bộ phận cơ thể: tên viết thường, tách theo `_`, `-`, khoảng trắng, bỏ các từ chỉ bên (`left`, `right`, `l`, `r`, `near`, `far`, `trai`, `phai`), mọi từ còn lại thuộc `PERSON_BODY_WORDS` = `head, neck, face, eye, eyes, brow, brows, mouth, jaw, torso, body, chest, spine, hip, hips, arm, arms, upper, fore, forearm, elbow, wrist, hand, hands, finger, fingers, leg, legs, thigh, knee, shin, ankle, foot, feet` (hằng Python trong `illustration_style.py`). |
| R1, V1, G2, S1, S22… | Không đổi. |

`application/project_assets.py` (`_asset_parts_and_states`, `_code_check_row`, `CodeReading`) dùng cùng
quy tắc P1 ở trên để đếm "bộ phận cần có/đã có" của tài sản bọc `<Person>`, nếu không màn bước 11/16 sẽ
báo thiếu bộ phận cơ thể. Hàm phân loại bộ phận cơ thể đặt ở `illustration_style.py`, hai nơi cùng gọi.

Test (T6): mỗi luật mới một ca đỏ và một ca xanh; ví dụ FallingPerson ở 4.7 qua hết (không lỗi, không cảnh
báo W4); FallingPerson kiểu cũ (tự dựng `<Rig skeleton="humanoid">`) bị H1 + H2; ca hồi quy cho mọi luật cũ.

---

## 6. Chỗ prompt phải đổi (T2 soạn câu chữ, T7 áp)

Chỉ ghi chỗ và ý; câu chữ do T2 soạn, Creator duyệt.

1. `domain/system_prompts/illustration_drawer.txt`, câu "Trước khi trả lời, tự soát…":
   - tách "nhân vật và con vật dựng trên `<Rig>`…": **người** (tài sản loại `human`, hay hình là một
     người) dựng từ `<Person>`, trang phục bằng `<Wear>`, không tự vẽ thân, đầu, mặt, không `<Rig humanoid>`;
     con vật và nhân vật hoá vẫn dựng trên `<Rig>`;
   - "số hình con đúng mức chi tiết" không áp cho hình bọc `<Person>`;
   - "hình cần nhiều góc thì có prop angle và một nhánh vẽ cho từng góc": với `<Person>` thì chuyền
     `view={angle}`, mảnh `<Wear>` khác nhau theo góc thì ghi `view` hay dùng con dạng hàm;
   - da, tóc màu tự nhiên; màu trang phục từ bảng màu.
2. `domain/illustration_helpers/illustration_helpers_vi.txt`, nhóm `'./conceptflow-mini/illustration'`:
   thêm mục `<Person>` (props mục 1.1, `view`, `pose` = `{{person_poses}}`, `stretch`, `ground`, màu tự
   nhiên), mục `<Wear>` (slot `{{person_slots}}`, `view` `{{person_views}}`, `side`, `layer`, `replace`,
   con dạng hàm và `WearBody`, khung toạ độ mục 4.2, thứ tự vẽ rút gọn), các hàm `smoothPath`,
   `taperPath`, `puffPoints`, và bảng `{{person_body}}` (khớp từng góc, độ dài, bán kính). Một ví dụ
   ngắn trung tính (không phải hố đen, không phải phi hành gia).
3. `domain/drawer_prompts.py`:
   - `_KIND_TEXT[KIND_CHARACTER]`: tách người (dựng từ `<Person>`) với con vật / nhân vật hoá (`<Rig>`).
   - `_DETAIL_TEXT`: thêm ý "hình bọc `<Person>` không tính số hình con; mức chi tiết áp cho mảnh trang
     phục" (hoặc một đoạn riêng khi `type_id == "human"`), giữ khớp với S4 mới.
   - `_type_text` khi `type_id == "human"`: đoạn riêng thay câu "phần có tên trong BỘ PHẬN CỬ ĐỘNG là
     `<Part>`": bộ phận cơ thể do `Person` lo, chỉ mảnh trang phục cử động mới là `<Part>`.
   - `_ARTICULATION_HEAD` với `human`: như trên (không đặt `<Mechanism>` trong `<Bone>` của người).
   - `GUIDE_VARIABLES[GUIDE_FIGURE]` thêm `person_poses`, `person_views`, `person_slots`, `person_body`;
     `VOCABULARY_VARIABLES` thêm ba biến đầu; `person_body` sinh từ `load_person_body()`.
4. `domain/illustration.py`, hàng `Person` của `_FIGURES` (mô tả + CÁCH GỌI của thư viện, AI viết shot
   đọc nó): thêm `view`, `float`, `stretch`, `ground`, `shoe`, nhắc `<Wear>`. Đây không có trong danh
   sách của T2/T7 trong `tasks.html`; T2 soạn luôn và T7 áp, cùng lượt duyệt.

Hướng dẫn bộ vẽ đang dùng nằm ở `drawer_guides` (rendering-db) và prompt hệ thống ở llm-db: T7 kiểm không
có bản Creator sửa đang dùng, T8 kiểm bản mới đã vào DB.

---

## 7. Tương thích ngược

| Thứ đang dùng | Sau CR-163 |
|---|---|
| `<Person pose=… mood age outfit hairStyle framing talking glasses shirt pants skin hair still …/>` | Chạy, mặc định `view="front"`; hình đẹp hơn theo hình mẫu, cùng hộp 260×420 (bust 260×234), chân trên sàn y 410, đỉnh đầu y ≈ 40. |
| 14 dáng cũ | Có ở cả 3 góc; ở `front` góc khớp giữ nguyên `HUMANOID_POSES`. |
| `toPose`/`poseT`, `actions`/`duration`, `cycle` | Giữ; tra bảng của `view`. |
| `reach` có `joints` | Giữ nghĩa cũ, nhưng `joints` cũ đo theo hình cũ nên tay có thể lệch vài px; bỏ `joints` để kit tự tính. |
| `lookAt` có `head` | Giữ. |
| `hold` + vật cầm (`children`) | Giữ; vật ở giữa hai tay ở mọi góc, kể cả khi `stretch`. |
| `framing="bust"` | Giữ, ở cả 3 góc. |
| `HUMANOID_POSES`, `POSES.humanoid`, `poseAt('humanoid', …)`, `cycleAngles('humanoid', …)` không `view` | Không đổi giá trị (kit test `rig.test.mjs` giữ nguyên). |
| Bộ xương khác (`quadruped`, `bird`…) | Không đổi. |
| `Eyes`, `Brows`, `Mouth` | Không đổi cách gọi; thêm prop tuỳ chọn `only?: 'L' \| 'R'` cho `Eyes`/`Brows` (vẽ một bên, cho góc nghiêng) và `size` riêng mỗi lần gọi (góc ba phần tư mắt xa nhỏ hơn). |
| 2 tài sản dự án đang dùng `<Person pose=…>` (rendering-db) | Render được (props cũ). Lần kiểm tiếp theo áp luật mới: nếu là loại `human` mà có góc `back`/`top` thì bị H3; nếu dùng `angle` mà không chuyền `view={angle}` thì G1 như cũ. T3 render thử chúng (chỉ đọc, không ghi). |
| Tài sản `human` tự dựng `<Rig skeleton="humanoid">` (như FallingPerson hiện có) | Vẫn render như cũ; lần kiểm tiếp theo bị H1 + H2, màn kiểm code ở bước 11/16 báo lỗi cho tới khi Creator bấm vẽ lại ở bước 11. Không tự vẽ lại. |
| Hình thư viện (rendering-db) và `gallery/index.tsx`, `gallery/language-sample.tsx`, `layout_probe_samples/*.tsx` | Props cũ, render được; vị trí trong hộp giữ. `tests/adapters/test_rig_probe.py` đo tâm `Person` thật: T3 chạy lại, sai số mới thì ghi rõ. |
| Mặc định màu `skin`, `hair` | Đổi sang màu tự nhiên của hình mẫu; ai truyền màu thì giữ màu đó. |
| Giày | Màu mặc định như cũ, giờ đổi được qua `shoe`. |

---

## 8. Rủi ro

1. **Thẩm mỹ khi chuyển sang `<Shape material>`**: bóng và viền sáng do `material.tsx` tính, khác
   `part()` của hình mẫu (bóng lệch, viền cố định). T3 so ảnh; nếu không giống được bằng vật liệu sẵn có thì
   dừng hỏi, không tự thêm cách tô riêng.
2. **Xương render nhiều lần**: `Bone` cho phép nhưng chưa có test; nếu sau này ai chặn, `Person` gãy. T3
   thêm kit test.
3. **Bảng góc ba phần tư / nghiêng là giá trị khởi đầu**: có thể phải chỉnh; giới hạn ±15° và ghi lại.
4. **`stretch` ra ngoài hộp**: kiểm bố cục (layout probe) có thể cảnh báo tràn khung với hình lớn.
5. **H3 chặn tài sản người có góc `back`/`top`**: bước 11 (visual-service, ngoài phạm vi CR) vẫn có thể đề
   xuất góc đó cho người; Creator phải bỏ tay. Nên có CR sau: thêm góc `back` cho `Person`, hoặc bước 11 chỉ
   đề xuất 3 góc cho loại `human`.
6. **P1 nhận bộ phận cơ thể theo từ**: tên bộ phận do AI bước 11 đặt; tên lạ (vd. `torso_twist`) không khớp
   danh sách thì vẫn bị đòi `<Part>`. Thông báo P1 phải nêu rõ tên để Creator sửa hoặc thêm từ.
7. **Prompt dài thêm**: bảng `{{person_body}}` và mục `<Wear>` thêm vài trăm token vào mọi lượt vẽ hình
   (kể cả không phải người). T2 cân nhắc giữ bảng gọn.
8. **AI vẽ mảnh `<Wear>` sai khung** (ví dụ vẽ tay áo bằng toạ độ thân): máy kiểm không bắt được; chỉ thấy
   ở ảnh xem trước. Ví dụ trong prompt và `WearBody` giảm rủi ro này.
9. **Hướng dẫn bộ vẽ Creator đã sửa**: nếu `drawer_guides.figure` khác bản gốc, mục mới không vào; T7 dừng hỏi.

---

## 9. Chia việc

| Task | Làm | Không làm | File |
|---|---|---|---|
| **T3** | `person.tsx` + `person-body.json`; `toBox`; thân, đầu, mặt, tóc 4 kiểu, kính, áo thường 3 kiểu, tay chân, giày ở **3 góc, dáng `stand`**; thứ tự vẽ mục 4.4 (kể cả xương render nhiều lần, bộ lọc tối cho bên xa); `view`, `shoe`, `ground` (bóng sàn); framing bust; tuổi; `Eyes`/`Brows` `only`; re-export từ `illustration.tsx`; `PERSON_VIEWS` trong `vocabulary.ts`; render 3 góc vào `renders/`. | Bảng dáng khác `stand`, chu kỳ, `stretch`, `<Wear>`. | `illustration.tsx`, `person.tsx`, `person-body.json`, `skeleton.tsx` (chỉ `Eyes`/`Brows`), `vocabulary.ts`, `kit_tests/`, `renders/` |
| **T4** | `HUMANOID_VIEW_POSES` (mục 3.2), `RigMotion.view`, chu kỳ 3/4 và nghiêng (3.3), chuyển động trôi, `float` trong `PERSON_POSES`, `stretch` (3.4), chuỗi `HeldAt`/`reach`/`lookAt` (3.5), ghế đẩu theo góc; kit test dáng × góc (không lỗi, trong hộp khi `stretch = 0`, `HeldAt` giữa hai tay); render lưới 15 × 3. | `<Wear>`. | `person.tsx`, `skeleton.tsx`, `vocabulary.ts`, `kit_tests/`, `renders/` |
| **T5** | `<Wear>`, `WearBody`, chỗ gắn mục 4.1–4.5, lỗi dựng 4.3, `smoothPath`/`taperPath`/`puffPoints`; lớp áo thường đi qua cùng cơ chế chỗ gắn (để `replace` ẩn được); `PERSON_SLOTS`, `PERSON_LIMB_SLOTS`, `PERSON_VIEW_SLOTS`, `PERSON_SIDES`, `WEAR_LAYERS` trong `vocabulary.ts`; kit test dựng bộ phi hành gia của ví dụ 4.7 **trong file test**, render `stand` và `float` × 3 góc so với `astro.html`. | Bộ phi hành gia trong code sản phẩm. | `person.tsx`, `vocabulary.ts`, `kit_tests/`, `renders/` |
| **T6** | Mục 5: V1 thêm prop, `load_person_body`, H1–H3, W1–W4, đổi S16/S4/S12/T1/G1/P2/P1, đếm bộ phận ở `project_assets.py`; test. | Câu chữ prompt. | `illustration_style.py`, `vocabulary_rules.py`, `kits.py`, `application/project_assets.py`, tests |
| **T2 / T7** | Mục 6 (T2 soạn, T7 áp + biến hướng dẫn mới + hàng `_FIGURES`). | | như `tasks.html`, thêm `domain/illustration.py` |

Ghi chú cho người điều phối: so với `tasks.html`, T3 cần thêm `skeleton.tsx` (chỉ `Eyes`/`Brows`) và file
mới `person-body.json`; T6 cần thêm `application/project_assets.py`; T7 cần thêm `domain/illustration.py`.
