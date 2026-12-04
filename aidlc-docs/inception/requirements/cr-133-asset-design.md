# CR-133 — Bước 12 Asset Design (asset-manifest)

Trạng thái: yêu cầu đã duyệt (2026-12-04). Nhánh `feature/cr-133-asset-design`.

## Vấn đề

Sau bước 11 Storyboard, dự án đã có danh sách tài sản (`project_assets` của rendering) và các shot đã trỏ tới chúng. Nhưng chưa có tài liệu nào nói rõ cho khâu dựng chuyển động biết những điều sau:

- mỗi tài sản thuộc loại gì;
- tài sản theo những quy tắc nào của visual-concept;
- tài sản được dùng ở shot nào;
- tài sản cần tách những lớp nào, xoay quanh điểm nào, và có những trạng thái nào.

## Quyết định của Creator (2026-12-04)

1. Giữ mô hình hình vẽ hiện có: tài sản là code React (kit) kèm ảnh PNG xem trước. Bước này không xuất file `.svg`.
2. JSON mẫu trong yêu cầu ban đầu chỉ là minh hoạ. Cấu trúc thật phải phân tích từ dữ liệu đang có. **Bộ `type` cần làm giàu thêm.**
3. Manifest lưu ở **visual-service** (cạnh `visual_plan_versions`). Rendering vẫn giữ `project_assets`.

## Input (đã đủ)

| Input | Nơi lưu |
|---|---|
| visual-concept bản chốt | visual-service `visual_concept_versions` |
| visual-plan bản chốt | visual-service `visual_plan_versions` |
| storyboard bản chốt (`assets[]`, `shots[].asset_refs`) | rendering `storyboard_versions` |
| tài sản (loại, hạng, góc nhìn, bộ phận cử động, `expressions`, `palette_tokens`, `must_not_imply`) | rendering `project_assets` |

## Phân tích dữ liệu thật (dự án PRNG, 24 tài sản)

| Quan sát | Hệ quả cho bước 12 |
|---|---|
| `kind` chỉ có 4 giá trị. 20/24 tài sản là `prop`, gộp chung cỗ máy (PRNGMachine), bộ phận gắn vào máy (StateBox, QRNGBox), biểu tượng khái niệm (LooksRandom), biểu đồ (UniformChart) và mũi tên (ReproArrow). | `kind` hiện có là loại dành cho bộ vẽ, quá thô để dùng cho dựng chuyển động. Cần một trường `type` chi tiết hơn. |
| `articulation` (bộ phận cử động và điểm xoay) **rỗng ở cả 24 tài sản**. | Thông tin lớp tách và điểm neo trên thực tế chưa có. Bước 12 phải sinh mới, không chỉ chép lại. |
| `expressions` đã chứa mô tả trạng thái, nhưng là câu dài gắn với từng cảnh. Có câu lẫn cả hành động, và có câu kèm mã VP-xxx. Ví dụ SeedKey có 8 câu, StatisticalSieve có 11. | Đây là nguồn cho `states`. Cần rút gọn thành các trạng thái ngắn, dùng lại được, và tách hành động (đã có ở `interactions`) ra khỏi trạng thái. |
| Một số tài sản là bộ phận của tài sản khác: StateBox và HiddenParams thuộc máy, QRNGBox gắn vào TRNGTube. | Cần `parent_asset_id` để biết tài sản con được ghép vào đâu. |
| Hiệu ứng (vết nứt, đường nhiễu `teal_noise`, mũi tên `rust_warning`) đang bị viết lẫn vào trạng thái của tài sản khác. | Cần loại `effect` để có thể tách hiệu ứng thành tài sản riêng (xem câu hỏi Q3). |
| `palette_tokens` và `must_not_imply` đã có sẵn. | Đưa thẳng vào manifest, cộng với `visual_rule_refs`. |

## Đề xuất bộ `type`: 2 tầng, 9 nhóm, 38 loại

Mỗi tài sản có `group` (nhóm) và `type` (loại). Mỗi `type` ứng với đúng một `kind` của bộ vẽ, nên máy kiểm tra được hai trường này có khớp nhau không.

`type` không chỉ là nhãn. Mỗi loại mang sẵn **yêu cầu chuyển động mặc định** (cột cuối). Máy dùng các yêu cầu này để nhắc AI và để kiểm tra khi rà soát. Ví dụ, tài sản loại `device` mà không khai bộ phận chạy nào thì máy báo một phát hiện.

Chữ trên màn hình (`on_screen_text`) do shot lo, nên không thành tài sản.

| Nhóm | type | Nghĩa | Ví dụ (PRNG hoặc chung) | kind | Yêu cầu chuyển động mặc định |
|---|---|---|---|---|---|
| **Nhân vật** | `human` | người toàn thân | nhà khoa học dẫn chuyện | character | xương (đầu, thân, tay, chân), biểu cảm, góc nhìn |
| | `creature` | động vật, sinh vật | con mèo của Schrödinger | character | xương theo cơ thể loài |
| | `mascot` | nhân vật hoá một vật hay khái niệm | hạt electron có mặt | character | thân, mặt và biểu cảm, 1–2 chi |
| | `hand` | bàn tay hay một phần cơ thể làm thao tác | UserHand, AttackHand | character | các ngón, điểm cầm, tư thế cho mỗi thao tác |
| **Đạo cụ** | `device` | máy, thiết bị có cơ chế bên trong | PRNGMachine, PCGMachine, TRNGTube, StatisticalSieve, SystemClock | prop | bộ phận chạy (bánh răng, nắp, cửa ra), trạng thái bật/tắt/chạy |
| | `component` | bộ phận gắn vào tài sản khác (có `parent_asset_id`) | StateBox, HiddenParams, QRNGBox | prop | điểm gắn vào tài sản cha, trạng thái riêng |
| | `tool` | vật cầm tay để làm việc | kính lúp, tua vít | prop | điểm cầm, đầu tác động |
| | `everyday_object` | vật thường ngày | TrueRandomDice, đồng xu | prop | trạng thái theo vật (mặt xúc xắc, sấp/ngửa) |
| | `container` | vật chứa | bình, hộp, ống nghiệm | prop | lớp nội dung bên trong (mức đầy), nắp |
| | `vehicle` | phương tiện | tàu vũ trụ, xe | prop | bánh hay động cơ, hướng di chuyển |
| | `metaphor_object` | vật thật dùng làm ẩn dụ cho khái niệm | SeedKey (seed), SecurityLock (bảo mật) | prop | trạng thái mang nghĩa (cắm/rút, khoá/mở/nứt) |
| **Bối cảnh** | `backdrop` | phông nền kín khung | LaboratoryBackdrop | backdrop | các lớp sâu (xa, giữa, gần) |
| | `set_piece` | vật dựng cố định trong cảnh, có đồ đặt lên | SimulationTable, bàn thí nghiệm, cửa | prop | mặt đặt đồ (điểm neo cho vật khác) |
| | `foreground_overlay` | lớp phía trước che một phần khung | khung cửa sổ, lá cây | graphic | vị trí mép, độ trong |
| **Tự nhiên & khoa học** | `celestial_body` | thiên thể | hố đen, hành tinh, sao | prop | tâm quay, đĩa hay vành, quỹ đạo |
| | `particle` | hạt, nguyên tử, phân tử | hạt lượng tử, electron | prop | tâm, trạng thái (kích thích, va chạm) |
| | `organism` | tế bào, vi sinh vật, cơ quan | tế bào, virus | prop | màng hay thân, bộ phận trong |
| | `phenomenon` | hiện tượng không có thân rắn | sóng, từ trường, dòng chảy, tia sáng | graphic | hướng lan, biên độ, nhịp |
| **Khái niệm** | `concept_symbol` | biểu tượng trừu tượng cho một khái niệm | CoreSecurityPrinciple, LooksRandom, SeedSpace | graphic | trạng thái mang nghĩa (nguyên vẹn/nứt, thu nhỏ) |
| | `comparison_pair` | cặp hình đặt cạnh nhau để so sánh | PRNG và TRNG đứng cạnh nhau | graphic | hai nửa tách lớp, vạch chia |
| **Đồ hoạ thông tin** | `chart` | biểu đồ cột, đường, tròn | UniformChart | graphic | từng cột hay đường là một lớp, trạng thái theo giá trị |
| | `flowchart` | sơ đồ khối, sơ đồ quy trình | DeterministicFlow | graphic | từng ô là một lớp, thứ tự hiện |
| | `gauge` | thang đo, đồng hồ, mức | EntropyGauge | graphic | kim hay mức là lớp chạy, các mốc giá trị |
| | `data_strip` | băng số, dãy ô dữ liệu | PeriodicPattern, băng số đầu ra | graphic | từng ô là một lớp, trạng thái từng ô |
| | `formula` | công thức, phương trình | `xₙ₊₁ = (a·xₙ + c) mod m` | graphic | từng vế là một lớp, thứ tự hiện |
| | `timeline` | trục thời gian | lịch sử thuật toán | graphic | trục, các mốc |
| | `map` | bản đồ, sơ đồ không gian | bản đồ mạng | graphic | vùng, điểm |
| | `table` | bảng dữ liệu | bảng kết quả mô phỏng | graphic | từng hàng là một lớp |
| **Giao diện** | `screen_ui` | màn hình, giao diện phần mềm | cửa sổ terminal | graphic | vùng nội dung thay được |
| | `control` | núm, nút, công tắc, thanh trượt | núm vặn tham số của bộ sàng | prop | phần chạy và điểm xoay, các nấc |
| | `icon` | biểu tượng nhỏ, phẳng | dấu tích, dấu hỏi | graphic | ít trạng thái |
| | `result_badge` | ô kết quả, nhãn trạng thái gắn trên vật | ô «đậu/trượt» | graphic | trạng thái theo giá trị |
| **Dẫn hướng** | `arrow` | mũi tên chỉ hướng hay nối | ReproArrow, StateRecoveryArrow | graphic | điểm đầu, điểm cuối, đường vẽ dần |
| | `connector_line` | đường nối, đường dóng | đường dóng `ink_graphite` | graphic | hai đầu neo vào tài sản khác |
| | `highlight` | khoanh, gạch chân, vùng sáng | khoanh ô số kế tiếp | graphic | khung bao, vẽ dần |
| **Hiệu ứng** | `impact_fx` | vết nứt, va chạm, vỡ | vết nứt `rust_warning` trên ổ khoá | graphic | điểm khởi, vẽ dần |
| | `signal_fx` | tín hiệu, nhiễu, sóng đo | đường nhiễu `teal_noise` trong ống | graphic | hình đổi mỗi lần đo |
| | `particle_fx` | bụi, tia, đám hạt trang trí | tia lửa | graphic | số hạt, hướng bay |
| | `light_fx` | ánh sáng, phát quang, vệt chạy | vệt sáng khi máy chạy | graphic | cường độ, vùng sáng |

Khi rà soát, máy đưa ra một phát hiện nếu `type` không khớp `kind`. Tài sản đã vẽ đổi `type` (cùng `kind`) thì không phải vẽ lại.

## Cấu trúc manifest đề xuất (mỗi tài sản)

```json
{
  "asset_id": "AST-PRNGMACHINE-003", "concept_id": "prng", "name": "PRNGMachine",
  "group": "prop", "type": "device", "kind": "prop", "tier": "hero", "closest_view": "close", "views": ["front"],
  "parent_asset_id": "",
  "used_by": [{"shot_id": "SH-012", "unit_id": "VP-024"}],
  "visual_rule_refs": ["representation_rules.objects.prng", "color_system", "visual_language.shape_rules"],
  "palette_tokens": ["steel_gear", "brass_seed"], "must_not_imply": ["..."],
  "animation_requirements": {
    "layers": [{"layer_id": "body", "moves": false}, {"layer_id": "gears", "moves": true, "parent": "body"}],
    "anchor_points": [{"id": "gear_center", "layer": "gears", "at": "center"}],
    "states": [{"state_id": "idle_empty_lock", "description": "đứng yên, ổ khoá trống", "used_by_shots": ["SH-012"]}],
    "interactions": [{"verb": "insert", "target": "AST-SEEDKEY-001", "part": "lock_slot"}]
  },
  "render": {"format": "tsx-kit", "code_version": 4, "preview_path": "...", "status": "approved"},
  "status": "draft", "review_notes": []
}
```

Toàn bộ tài liệu dùng phần đầu giống các bước khác: `schema_version`, `project_id`, `document_id`, `status`, `version`, `locked_at`, và `source_versions` (ghi phiên bản của concept, plan và storyboard đã dùng).

## Luồng (theo khuôn bước 8–11)

1. **Lập khung:** máy dựng khung manifest từ `project_assets` và storyboard đã chốt (không gọi AI). Các trường `used_by`, `palette_tokens` và `render` được điền sẵn.
2. **Chạy AI:** dùng nút chạy kênh mặc định, có màn xem trước rồi mới áp dụng. AI điền `group`/`type`, `parent_asset_id`, `visual_rule_refs`, `layers`, `anchor_points` và `states`.
3. **Rà soát:** mỗi tài sản là một mục trong `review_units`. Máy kiểm tra, ví dụ:
   - `type` phải khớp `kind`;
   - mọi ref phải trỏ tới mục có thật;
   - điểm neo phải thuộc một lớp có thật;
   - mỗi trạng thái phải được ít nhất một shot dùng;
   - `parent_asset_id` phải là tài sản có thật.
4. **Duyệt và chốt:** chốt xong ghi vào bảng mới `asset_manifest_versions` (visual-service). Manifest bị đánh dấu cũ (stale) khi concept, plan hoặc storyboard được chốt lại.

## Câu trả lời của Creator (2026-12-04, vòng 1)

- **Q1.** Mở rộng `type` càng sát thực tế càng tốt (đã làm thành 2 tầng, 9 nhóm, 38 loại ở trên; chờ duyệt).
- **Q3.** AI được đề xuất tài sản mới (hiệu ứng hay thứ khác). Creator duyệt từng đề xuất. Đề xuất được duyệt sẽ quay về bước tài sản: thêm tài sản, vẽ, rồi sửa các shot liên quan.
- **Q5.** Không chạy thử trên dự án PRNG.
- **Q6.** Có làm mockup màn hình trước rồi mới code.
- **Q2, Q4.** Creator cần giải thích thêm (xem phần dưới).

## Vòng lặp khi đề xuất tài sản mới được duyệt (Q3)

1. Bước 12 có thêm mục "Đề xuất tài sản mới". Mỗi mục ghi: loại, lý do, các shot nên dùng, và tài sản đang chứa nó lẫn trong mô tả (nếu có).
2. Creator duyệt hoặc bỏ từng đề xuất.
3. Đề xuất được duyệt:
   - thành tài sản `planned` mới trong `project_assets`;
   - các shot liên quan được thêm `asset_refs` và quay về trạng thái nháp;
   - phần mô tả lẫn trong tài sản cũ được gỡ ra, nên tài sản cũ cũng quay về `planned`.
4. Storyboard phải chốt lại thành phiên bản mới. Lúc đó manifest bị đánh dấu cũ (stale) và chạy lại cho các tài sản bị ảnh hưởng.

## Giải thích Q2 — "nằm trong manifest" là nằm ở đâu

Có hai nơi lưu, ở hai service khác nhau:

| Nơi | Service | Chứa gì | Ai đọc |
|---|---|---|---|
| `project_assets` | rendering (DB `rendering`) | tài sản để **vẽ**: mô tả, `kind`, bộ phận cử động, code React, ảnh preview, trạng thái vẽ | bộ vẽ, khung storyboard |
| `review_units` (bản nháp) → `asset_manifest_versions` (bản chốt, JSON) | visual-service (DB `visual`) | tài liệu **thiết kế**: `group`/`type`, refs quy tắc, shot dùng, lớp, điểm neo, trạng thái | khâu dựng chuyển động |

"Chỉ trong manifest" nghĩa là `type` chỉ có ở bảng của visual-service, còn bộ vẽ không biết tới nó.

**Đề xuất mới:** Q3 và Q4 đều phải ghi ngược về `project_assets`, và bộ vẽ cần biết `type` để vẽ đúng kiểu (ví dụ `gauge` khác `concept_symbol`). Vì vậy nên **lưu `group`/`type` ở cả `project_assets`**, với manifest là nơi quyết định. Khi chốt manifest, `type` được đồng bộ sang rendering.

## Giải thích Q4 — lớp tách, điểm neo và trạng thái thực chất là gì

Muốn làm chuyển động thì code của hình phải để khâu dựng điều khiển được từng phần. Bộ kit hiện đã có công cụ cho việc này:

- **Lớp tách** = mỗi bộ phận chạy là một `<Part name="gears">` riêng trong `<Mechanism>`. Với nhân vật, dùng `<Bone>`.
- **Điểm neo** = `pivot` của `<Part>`: bánh răng quay quanh tâm, nắp xoay quanh bản lề.
- **Trạng thái** = một prop của component, ví dụ PRNGMachine có `mode: 'idle' | 'insert' | 'running' | 'detached'`. Khâu dựng đổi prop này để chuyển trạng thái.

Bộ vẽ đã biết làm điều này: nếu `articulation` của tài sản có dữ liệu, prompt bắt nó vẽ đúng từng `<Part>` theo tên và điểm xoay đã cho.

**Vấn đề trong dữ liệu thật:** `articulation` rỗng ở cả 24 tài sản, nên bộ vẽ tự chọn:

- 8 tài sản có `<Part>`, nhưng tên tự đặt, không ai thống nhất;
- 15 tài sản không có `<Part>` nào: không làm chuyển động từng phần được, chỉ di chuyển hay co giãn được cả hình;
- chỉ PRNGMachine có prop trạng thái `mode`. 23 tài sản còn lại không có cách chuyển trạng thái, dù `expressions` mô tả tới 8–11 trạng thái.

**Hai cách xử lý:**

- **A. Chỉ ghi yêu cầu:** manifest ghi lớp, điểm neo và trạng thái nhưng code không đổi. Nhanh, nhưng khâu dựng nhận một hình không khớp với yêu cầu. Thực tế không dùng được.
- **B. Ghi yêu cầu rồi vẽ lại (đề xuất):** khi chốt manifest, lớp và điểm neo ghi ngược vào `articulation`, trạng thái ghi vào một trường mới `states`, và tài sản bị ảnh hưởng quay về `planned` để vẽ lại. Bộ vẽ đã hỗ trợ `<Part>`, nên chỉ cần thêm:
  - prompt yêu cầu prop `state` nhận đúng các `state_id`;
  - máy kiểm tra code có đủ `<Part>` theo tên và đủ trạng thái.

  Việc vẽ lại dùng đúng vòng lặp của Q3, nên không cần CR riêng.

## Quyết định của Creator (2026-12-04, vòng 2)

- **Q1'.** Duyệt bộ 9 nhóm, 38 loại.
- **Q2'.** Lưu `group`/`type` ở cả `project_assets` (rendering) và manifest (visual-service). Manifest là nơi quyết định, và giá trị được đồng bộ sang rendering khi chốt.
- **Q4'.** Chọn cách B: lớp, điểm neo và trạng thái được ghi ngược vào tài sản, rồi tài sản được vẽ lại theo vòng lặp của Q3. Máy kiểm tra code có đủ `<Part>` theo tên và đủ trạng thái.

## Ngoài phạm vi (dự kiến)

- Xuất file `.svg`.
- Motion planning (bước sau).

## Chia lại phạm vi (2026-12-04, vòng 3)

Creator chỉ ra rằng loại, lớp tách, điểm xoay và trạng thái là đầu vào của việc vẽ, nên phải có ở bước 11 trước khi vẽ. Vì vậy CR-133 được tách thành hai CR:

- **CR-133a** (nhánh `feature/cr-133a-asset-spec`): làm giàu tài sản ở bước 11.
  - `group`/`type` (38 loại, `kind` suy ra từ `type`), `parent_asset_id`, `visual_rule_refs`, `articulation` bắt buộc theo loại.
  - `states` (`[{state_id, description}]`) thay cho `expressions`.
  - Bộ vẽ dựng prop `state` với một nhánh cho mỗi trạng thái, và máy kiểm tra code có đủ các nhánh đó.
  - Shot ghi `asset_refs: [{asset_id, state}]`, và khung storyboard truyền `state` vào hình.
- **CR-133b** (làm sau CR-133a): bước 12 rút gọn.
  - Máy tổng hợp manifest từ tài sản và storyboard đã chốt.
  - Máy kiểm tra code khớp lớp và trạng thái, trạng thái nào không shot nào dùng, shot nào cần trạng thái chưa có.
  - AI đề xuất tài sản hoặc trạng thái còn thiếu, Creator duyệt từng đề xuất, đề xuất được duyệt quay về bước 11.
  - Chốt `asset-manifest-v1` vào `asset_manifest_versions`.

Quyết định của Creator cho CR-133a:

1. **Dự án cũ giữ cách cũ.** Tài sản không có `states` vẫn vẽ và dựng khung như hiện nay (không có prop `state`). Không chuyển đổi dữ liệu cũ.
2. **Ảnh xem trước** của tài sản có nhiều trạng thái là một lưới, mỗi trạng thái một ô, vẽ ở góc nhìn chính.
3. **Shot cần một trạng thái tài sản chưa có** thì dùng trạng thái gần nhất và ghi điều thiếu vào `notes`. Rà soát sẽ báo phát hiện để Creator thêm trạng thái rồi vẽ lại tài sản.
4. **Bộ loại và yêu cầu mặc định** nằm ở rendering, phục vụ qua `GET /v1/asset-types`. visual-service đọc endpoint này.
5. **Câu chữ của các prompt** `storyboard_assets`, `storyboard_asset_detail`, `storyboard_unit` và prompt vẽ được đưa Creator duyệt trước khi sửa seed.
