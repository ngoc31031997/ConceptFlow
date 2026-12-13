# CR-148 · Bước 11: danh sách tài sản đủ chi tiết để vẽ và dựng — design (T3)

Trạng thái: **Creator đã duyệt** (2026-12-12, theo đủ 8 đề xuất ở §10) · 2026-12-12 · nhánh `feature/cr-148-asset-spec-detail`

Đầu vào đã chốt:
- Yêu cầu: [`cr-148-asset-spec-detail.md`](../../inception/requirements/cr-148-asset-spec-detail.md) (7 mục, Q1–Q3).
- Nguyên văn prompt đã duyệt và quyết định Q-A…Q-G: [`cr-148-prompt-draft.md`](cr-148-prompt-draft.md).
- Mockup UI đã chốt: [`cr-148-asset-spec-ui-mockup.html`](cr-148-asset-spec-ui-mockup.html).

Contract cập nhật: [`storyboard-v1.md`](../../../docs/contracts/storyboard-v1.md), [`asset-manifest-v1.md`](../../../docs/contracts/asset-manifest-v1.md), [`asset-production-v1.md`](../../../docs/contracts/asset-production-v1.md). Quyết định: [ADR-0070](../../decisions/ADR-0070-asset-spec-appearance-scale-anchor-content-view-states.md).

## 1. Mục tiêu

Tài sản bước 11 có thêm bảy thứ để vẽ ổn định và dựng được ở bước 13, 16: tiêu chí lập tài sản (chỉ prompt), `appearance`, `scale`, `anchor`, `facing`, `content`, `backdrop_layout`, và ma trận góc × trạng thái (`states[].views`) kèm lưới xem trước. Theo Q3, **thiếu trường mới chỉ là cảnh báo** ở bước 11, 12 và 15, ở mọi dự án. Giá trị **sai** (ngoài danh sách đóng, sai dạng, trỏ tới tài sản không có) vẫn là lỗi chặn khi ghi, như các trường hiện có.

## 2. Phụ thuộc và chồng lấn

- Nhánh fix `fix/shot-render-queue-progress` (cùng sửa `illustration_previewer.py`) **đã vào `main`** (b4d6cc8). Nhánh CR này tách từ 8763e31, nên T5 phải merge `main` trước khi sửa previewer.
- Không CR nào khác đang mở.
- Bước 13 (motion-spec) đọc manifest bước 12; CR này chỉ **thêm** trường vào manifest. Lật hình tự động theo `facing` nằm ngoài CR (mục 4 của yêu cầu).

## 3. Schema các trường mới

Tất cả nằm ở `project_assets` của rendering (chủ dữ liệu tài sản, ADR-0051). Cột mới thêm bằng bootstrap `ALTER TABLE project_assets ADD COLUMN IF NOT EXISTS …` trong `adapters/persistence/db.py`, cùng cách các cột CR-133a. Không có migration dữ liệu: hàng cũ đọc ra giá trị mặc định.

| Trường (JSON) | Kiểu | Giá trị cho phép | Cột rendering | Mặc định dữ liệu cũ | Ai ghi |
|---|---|---|---|---|---|
| `appearance` | chuỗi | tự do; cắt khoảng trắng | `appearance TEXT NOT NULL DEFAULT ''` | `""` | lượt chi tiết; Creator |
| `scale` | `{ref, ratio}` | `ref` = `asset_id` của **tài sản khác** cùng dự án, hoặc `""`; `ratio` số thực hữu hạn `> 0` khi có `ref`, đúng `0` khi `ref` là `""` | `scale_ref TEXT NOT NULL DEFAULT ''`, `scale_ratio DOUBLE PRECISION NOT NULL DEFAULT 0` | `{"ref":"","ratio":0}` | lượt khung (visual-service đổi tên → mã); Creator |
| `anchor` | chuỗi | `bottom_center`, `center`, `top_center`, `left_center`, `right_center`, hoặc `""` (chưa có) | `anchor TEXT NOT NULL DEFAULT ''` | `""`; phông nền: `center` | lượt khung; Creator |
| `facing` | chuỗi | `left`, `right`, `viewer`, `none`, hoặc `""` (chưa có) | `facing TEXT NOT NULL DEFAULT ''` | `""`; phông nền: `none` | lượt khung; Creator |
| `content` | mảng `{slot, text}` | chỉ tài sản nhóm `infographic` hoặc `interface` (Q-C, gồm cả `control`, `icon`, `result_badge`); nhóm khác và tài sản chưa có loại: `[]`. `slot` snake_case ascii (`^[a-z][a-z0-9]*(_[a-z0-9]+)*$`), không trùng trong tài sản; `text` không trống | `content JSONB NOT NULL DEFAULT '[]'` | `[]` | lượt chi tiết; Creator |
| `backdrop_layout` | object hoặc `null` | chỉ tài sản `kind = backdrop` (type `backdrop`); tài sản khác: `null`. `layers`: mảng `{layer, description}` ≥ 1 mục, thứ tự xa → gần, `layer` snake_case ascii không trùng, `description` không trống; `horizon` ∈ `high`, `middle`, `low`, `none`; `free_zones` ⊆ lưới 3×3 (`upper_left`, `upper_center`, `upper_right`, `center_left`, `center`, `center_right`, `lower_left`, `lower_center`, `lower_right`), không trùng | `backdrop_layout JSONB` (cho phép `NULL`, mặc định `NULL`) | `null` | lượt chi tiết; Creator |
| `states[].views` | mảng chuỗi | ⊆ `views` của tài sản, không trùng | nằm trong cột `states` JSONB có sẵn (không cột mới) | xem §3.2 | lượt chi tiết; Creator |

Quyết định đặt tên cột: `scale` là một khái niệm `{ref, ratio}` nên tách hai cột vô hướng (`scale_ref`, `scale_ratio`) để so sánh và kiểm bằng SQL đơn giản; `content` và `backdrop_layout` là cấu trúc nên dùng JSONB như `interactions`, `articulation`, `states`.

### 3.1 `scale.ref` lưu là `asset_id`

Giống `parent` và `interactions[].target`:
- Reply lượt khung ghi `scale.ref` là **tên** (`name`) một tài sản khác trong chính danh sách reply (tên phải duy nhất trong reply) hoặc `asset_id` của tài sản được giữ qua `same_as`. visual-service đổi tên → mã bằng hàm cùng kiểu `ResolveParent` sau khi mọi tài sản đã có mã (vòng `pending` của `applyAssetDrafts`).
- Rendering và mọi tài liệu sau (storyboard, manifest) chỉ thấy `asset_id`.
- Prompt nhận lại tên: `assetFrameText` và `{{asset}}` in `cỡ: <ratio> × <tên ref>`.

Tài sản đang là `scale.ref` của tài sản khác:
- Creator xoá → `409 asset_in_use`, thông báo nêu các tài sản có cỡ so với nó (cùng cách đang chặn xoá tài sản mà shot dùng). Không tự xoá `scale` của tài sản khác.
- Lượt khung bỏ mất nó trong khi một tài sản được giữ có `scale` do Creator ghi trỏ tới nó → reply không dùng được (như luật "bỏ mất tài sản đang được shot dùng").

### 3.2 Ma trận góc × trạng thái và dữ liệu cũ

Nghĩa của `states[].views` (Q-A, Q-B):
- Trạng thái **đầu tiên** luôn có ở **mọi** góc trong `views` của tài sản. Giá trị gửi lên cho trạng thái đầu bị bỏ qua.
- Trạng thái khác: `views` rỗng (hoặc thiếu) = chỉ góc đầu tiên của tài sản.
- **Dữ liệu cũ:** tài sản mà **không** trạng thái nào trong cột `states` có khoá `views` (hàng ghi trước CR này) → mọi trạng thái có ở mọi góc. Đây đúng là hành vi bộ vẽ hiện nay ("mỗi góc nhìn có đủ mọi trạng thái").

Cách rendering giữ điều này, để không dịch vụ nào phải lặp lại luật dữ liệu cũ:
- **Đọc** (`project_asset_repository._to_asset`): hàng cũ (không trạng thái nào có khoá `views`) được điền `views` = mọi góc cho từng trạng thái.
- **Ghi** (`normalize_asset`): trạng thái đầu → mọi góc của tài sản; trạng thái khác có `views` rỗng → `[views[0]]`; còn lại giữ thứ tự gửi lên. Cột `states` luôn được ghi có khoá `views` tường minh.
- **Trả về:** `states[].views` luôn là danh sách **tường minh, không rỗng**, đúng các góc mà trạng thái đó được vẽ.

Hệ quả:
- Đọc rồi ghi lại một tài sản cũ (visual-service luôn PUT toàn bộ thân) giữ nguyên hành vi.
- Mọi bên đọc (visual-service, web-gui, manifest) chỉ dùng danh sách tường minh.
- Trong Go, `AssetState.Views` rỗng chỉ còn xuất hiện ở bản chốt storyboard `"2.0"` cũ: bên đọc coi là mọi góc (cùng luật dữ liệu cũ).

Đổi `views` của tài sản:
- Creator bỏ một góc mà một trạng thái đang dùng → `400` ở rendering và visual-service. UI của mockup tự bỏ góc đó khỏi các trạng thái trước khi gửi.
- Lượt khung đổi `views` của tài sản đã có → visual-service bỏ khỏi `states[].views` các góc không còn trong `views` mới trước khi PUT (trạng thái còn lại rỗng thì về góc đầu). Tài sản về chờ duyệt như mọi lần lượt khung đổi tài sản.

### 3.3 Mặc định của phông nền

Theo mục 4 của yêu cầu: tài sản `kind = backdrop` có `anchor` trống → `center`, `facing` trống → `none`. Mặc định này được áp ở `ProjectAsset.__post_init__`, cùng chỗ với `closest_view` theo hạng. Vì vậy phông nền cũ không bị cảnh báo thiếu hai trường này.

### 3.4 Trường vẽ (đổi thì tài sản về `planned`)

`DRAWING_FIELDS` thêm `appearance`, `scale_ref`, `scale_ratio`, `anchor`, `facing`, `content`, `backdrop_layout`. `states` đã có sẵn trong danh sách, nên đổi `states[].views` cũng làm hình về `planned`. Khớp hộp "Ảnh hưởng khi lưu" của mockup.

### 3.5 Trường Creator sửa tay

visual-service, `assetInputFields` thêm `appearance`, `scale`, `anchor`, `facing`, `content`, `backdrop_layout`; `views` của trạng thái đi theo `states`. Trường Creator đã ghi được lượt AI giữ nguyên:
- Lượt khung: `scale`, `anchor`, `facing` vào `reviseAsset`; `scale.ref` đổi tên → mã trong `resolved`, cùng chỗ với `parent`.
- Lượt chi tiết: `detailFields` thêm `appearance`, `content`, `backdrop_layout`.

`AssetInput` (Go) mang đủ trường mới, **không `omitempty`**, vì PUT của rendering thay toàn bộ thân. Thiếu một trường sẽ xoá nó.

## 4. Kiểm: lỗi chặn và cảnh báo

### 4.1 Lỗi chặn khi ghi (4xx)

Áp ở cả rendering (`normalize_asset` và `ProjectAssets._check_*`, trả `400`) lẫn visual-service (`checkAssetInput` cho sửa tay, trả `400`; bộ đọc reply AI, trả `502` và không ghi gì). Hai lớp kiểm này giống cách các trường hiện có đang làm.

| Luật | rendering | visual-service sửa tay | reply AI |
|---|---|---|---|
| `anchor`, `facing` ngoài danh sách (khác `""`) | 400 | 400 | 502 |
| `scale`: `ref` khác `""` mà `ratio ≤ 0` hay không hữu hạn; `ref` `""` mà `ratio ≠ 0`; `ref` sai dạng mã; `ref` là chính nó; `ref` không phải tài sản khác của dự án | 400 | 400 | 502 (reply: `ref` không phải tên một tài sản khác trong reply hay mã tài sản được giữ, tên trùng nhiều tài sản, hoặc là chính nó) |
| `content` khác `[]` ở tài sản ngoài nhóm `infographic`/`interface` (kể cả tài sản chưa có loại); `slot` sai dạng hay trùng; `text` trống | 400 | 400 | 502 |
| `backdrop_layout` khác `null` ở tài sản không phải `backdrop`; `layers` rỗng; `layer` sai dạng hay trùng; `description` trống; `horizon`, `free_zones` ngoài danh sách; `free_zones` trùng | 400 | 400 | 502 |
| `states[].views` có góc ngoài `views` của tài sản, ngoài từ vựng góc, hoặc trùng | 400 | 400 | 502 |
| reply chi tiết: một `slot` hay `layer` không có mục `articulation` cùng tên (prompt §2.4 bắt buộc, cùng cách luật "part của thao tác phải có trong articulation" đang chặn reply) | — | — | 502 |
| scale của Creator trỏ tới tài sản bị xoá (§3.1) | — | 409 `asset_in_use` | 502 (lượt khung bỏ mất nó) |

Reply AI **thiếu** khoá mới đọc thành giá trị rỗng, không lỗi: thiếu `scale` → `{"",0}`, thiếu `anchor`/`facing`/`appearance` → `""`, thiếu `content` → `[]`, thiếu `views` của trạng thái → `[]`. `backdrop_layout` nhận `null`, `{}` hay thiếu khoá đều là "không có"; visual-service gửi `null` sang rendering. Rendering chỉ nhận `null` hoặc object có `layers` ≥ 1 mục. Nhờ vậy reply theo prompt cũ vẫn áp dụng được (T6, tiêu chí nghiệm thu).

### 4.2 Cảnh báo (không chặn vẽ, không chặn chốt bước 12, 15)

Một hàm Go duy nhất `domain.AssetSpecMissing(asset)` trả danh sách trường thiếu. Bước 11 (thẻ chi tiết), bước 12 và bước 15 cùng dùng hàm này:
- `appearance` trống (chỉ khi tài sản đã có chi tiết);
- `anchor` trống;
- `facing` trống;
- `content` rỗng ở tài sản nhóm `infographic`/`interface`;
- `backdrop_layout` là `null` ở phông nền.

Đúng danh sách `missing()` của mockup. `scale` không nằm trong danh sách: `{"",0}` là giá trị hợp lệ ("không so"). Trường hợp cần cỡ được cảnh báo riêng (`scale_not_comparable`).

| Cảnh báo | Bước 11 | Bước 12 (`check`) | Bước 15 (`code`) |
|---|---|---|---|
| Thiếu trường mới | thẻ chi tiết: `assets.items[].spec_missing` | `spec_missing` | `AP-SPEC` |
| Tài sản có thao tác với `target` T mà `scale.ref` không phải T, cũng không trùng `scale.ref` (khác `""`) của T | — | `scale_not_comparable` | — |
| Shot có phông nền với `free_zones` khác rỗng mà vị trí `subject` hay `main_object` ngoài `free_zones`; khung chia đôi (`split_left`/`split_right`) được miễn (Q-G) | — | `outside_free_zone` | — |
| `slot` của `content` hay `layer` của `backdrop_layout` không có mục `articulation` cùng tên; `layer` ngoài `sky`, `far`, `mid`, `near` (bộ vẽ nền chỉ tách bốn lớp đó, xem Câu hỏi mở 1) | — | `parts_mismatch` | — |
| Cặp góc × trạng thái: (a) shot dùng `state` ở một góc mà trạng thái đó không có (góc: `subject_angle` với subject, `main_object_angle` với main_object, góc đầu với tài sản khác, Q-E); (b) code thiếu cặp đã khai (`pairs_missing` của rendering, §6) | — | `view_state_missing` | `AP-VIEW-STATE` |

Quyết định phạm vi: bước 15 chỉ lặp hai cảnh báo gắn với hình và code (thiếu trường, cặp góc × trạng thái). Ba cảnh báo kia là về bố cục và mô tả, đã được Creator xem và chấp nhận ở bước 12. Bước 15 đọc manifest đã chốt, nên lặp lại chỉ thêm nhiễu. Bước 11 không thêm máy kiểm `m-*` mới (Câu hỏi mở 6).

Mọi cảnh báo trên có mức `warning` ở bước 12 (chấp nhận kèm lý do) và `warning` ở bước 15. Không cảnh báo nào làm hỏng ô `checks` của bước 15.

## 5. Tới bộ vẽ (rendering)

### 5.1 `describe_for_drawing`

Mô tả gửi bộ vẽ thêm các dòng sau. Thứ tự: `portrayal` → hình dáng → … như hiện nay → góc cần có. Dòng nào không có dữ liệu thì bỏ.
- `Hình dáng: {appearance}`
- `Cỡ tương đối: cao bằng {ratio} lần {tên tài sản ref}` (tên lấy từ `asset_names` như thao tác). Nếu `ref` không còn trong dự án thì ghi `không so với tài sản nào`, không ném lỗi: thiếu cỡ chỉ là cảnh báo (Q3).
- `Điểm đặt: {nhãn} ({anchor}); hướng mặt ở góc {views[0]}: {nhãn} ({facing})`
- `Chữ cố định trên hình, chép đúng từng ký tự, mỗi ô là một phần tách riêng: {slot}: «{text}»; …`
- Phông nền: `Bố cục phông, các lớp từ xa đến gần, mỗi lớp vẽ trong nhánh layer cùng tên: {layer} — {description}; … Đường chân trời: {nhãn} ({horizon}). Vùng để trống cho tài sản khác (không vẽ chi tiết rối mắt): {free_zones}`. Bộ vẽ nền **không có** khối `{{build}}` (`BACKDROP_VARIABLES`), nên bố cục phông chỉ đi qua mô tả.

Nhãn tiếng Việt của `anchor`, `facing`, `horizon`, `free_zones` lấy theo mockup. Câu chữ cuối cùng gửi AI vẽ là prompt: **phải đưa Creator duyệt trước khi code** (Câu hỏi mở 4).

### 5.2 `build_for_asset` / `DrawingBuild`

- `DrawingBuild` thêm `cells: tuple[tuple[str, str], ...]`: các cặp `(view, state)` được khai, theo thứ tự hàng trạng thái rồi cột góc. Tính từ `states[].views` tường minh (§3.2).
- Phần bắt buộc của hình figure = tên `articulation` ∪ `slot` của `content`; mỗi tên là một `<Part name>` và bộ kiểm P1 đòi đủ. Slot không có trong `articulation` vẫn bắt buộc, với điểm xoay mặc định ở giữa ô. Cảnh báo `parts_mismatch` báo việc slot thiếu mục articulation.
- Khối `{{build}}`:
  - Đoạn TRẠNG THÁI đổi câu "mỗi góc nhìn có đủ mọi trạng thái" thành danh sách cặp được khai, mỗi góc một dòng: `front: idle, pressing`.
  - Cặp **không khai** vẽ trạng thái đầu ở góc đó. Đây là cách prompt shot đã dặn ("chọn trạng thái có sẵn gần nhất ở góc đó"), và trạng thái đầu luôn có ở mọi góc.
  - Ma trận đủ (dữ liệu cũ, hay khai mọi ô) giữ đúng câu hiện nay.
- Phông nền: không đổi `{{build}}`. Luật B1 (prop `layer`) giữ nguyên.

### 5.3 Kiểm code (code-check, production-check, draw-check)

- **Cặp góc × trạng thái (tĩnh).** Một cặp `(v, s)` được khai là có trong code khi: tài sản chỉ có một góc, hoặc code có chuỗi góc `v`; **và** tài sản chỉ có một trạng thái, hoặc code có chuỗi `s`. Đây cùng cách nhận nhánh của G1/G2 hiện nay.
  - Giới hạn (nói rõ): kiểm tĩnh không chứng minh được có nhánh riêng cho **từng cặp**. Cặp thiếu theo luật này thường đi cùng lỗi G1/G2.
  - Bằng chứng nhìn thấy là lưới xem trước (§5.4): mỗi ô được khai được dựng thật, và ô nào ném lỗi thì `draw-check` trả lỗi `render` như hiện nay. Cách kiểm mạnh hơn: Câu hỏi mở 2.
- **Lớp phông.** Với mỗi `layer` khai trong `backdrop_layout` thuộc `sky`, `far`, `mid`, `near`: code phải có chuỗi tên lớp. Lớp thiếu vào `layers_missing` (cảnh báo).
- `GET …/assets/code-check`, mỗi dòng thêm:
  - `pairs: {found, required}` (`required` = số ô được khai; nền là 0);
  - `pairs_missing: [{view, state}]`;
  - `layers_missing: [layer]`.
  - Số `parts.required` có thêm slot của `content`.
- `POST …/assets/production-check`:
  - mỗi mục thân thêm `pairs: [{view, state}]` (tuỳ chọn; thiếu = không kiểm cặp);
  - mỗi dòng trả thêm `pairs_missing`.
  - visual-service gửi các ô lấy từ `states[].views` của manifest.

### 5.4 Lưới xem trước (hàng = trạng thái, cột = góc)

- Previewer nhận thêm `cells` (cặp được khai). `host.tsx` dựng lưới như sau:
  - **hàng** là trạng thái theo thứ tự `states`, **cột** là góc theo thứ tự `views`;
  - hàng đầu ghi tên góc, cột đầu ghi `state_id`;
  - ô được khai vẽ component với `{angle, state}`, nhãn `state · view`;
  - ô không khai để trống, nhãn "không khai" (mockup khối 2).
- Q2: vẽ **mọi** ô được khai, không giới hạn số ô. Kích thước ảnh = cột nhãn + `len(views)` × ô, hàng nhãn + `len(states)` × (ô + dải nhãn). Kích thước này được tính ở `calculateMetadata`.
- Một trạng thái và một góc: ảnh đơn như cũ. Không có trạng thái: bảng turnaround như cũ (mỗi góc một ô). Phông nền: không đổi (một góc, không trạng thái).
- Dữ liệu cũ (Q-B): mọi ô được khai, nên lưới đủ. Tài sản cũ có nhiều góc **và** nhiều trạng thái sẽ có lưới lớn hơn ảnh hiện nay (hiện chỉ có các trạng thái ở góc chính) **ở lần vẽ lại sau**. Ảnh đã lưu không đổi.
- Cảnh báo `_states_views_warning` ("ảnh chỉ hiện góc chính") của `preview_illustration.py` bị bỏ, vì lưới đã hiện đủ.
- Ảnh này là `preview_path` của tài sản. Bước 15 chép nguyên vào bản chốt.

## 6. visual-service

### 6.1 Đọc reply và ghi tài sản (T6)

- Lượt khung (`assetReply`, `AssetDraft`): thêm `scale {ref, ratio}`, `anchor`, `facing`. Kiểm theo §4.1. `scale.ref` đổi tên → mã cùng vòng với `parent`.
- Lượt chi tiết (`AssetDetail`): thêm `appearance`, `content`, `backdrop_layout`, và `states[].views` (thêm `Views []string` vào `domain.AssetState`). Kiểm theo §4.1 với ngữ cảnh mới: nhóm của tài sản, `views` của tài sản, có phải backdrop không.
- Lượt khung đổi `views` → cắt `states[].views` (§3.2).
- Điểm dừng xem trước: `/assets/generate` trả tài sản có thêm ba khoá khung; `/assets/{aid}/detail` trả thêm `appearance`, `content`, `backdrop_layout` và `views` của từng trạng thái.

### 6.2 Đầu vào prompt (theo «Code đi kèm» của bản nháp đã duyệt)

| Biến | Hàm | Thêm |
|---|---|---|
| `{{current_assets}}` (lượt khung) | `assetFrameText` | `cỡ: <ratio> × <tên ref>` hoặc `cỡ: không so`, `neo: <anchor>`, `hướng: <facing>` (trống → `(chưa có)`) |
| `{{asset}}` (lượt chi tiết) | `assetDetailVars` | ba phần cuối dòng như trên |
| `{{current}}` (lượt chi tiết) | `currentDetailText` / `assetDetailJSON` | `appearance`, `content`, `backdrop_layout`, `views` của từng trạng thái. Theo nghĩa của prompt: trạng thái đầu ghi `[]`, trạng thái chỉ có góc đầu ghi `[]`, còn lại ghi danh sách tường minh |
| `{{units}}` (lượt chi tiết, Q-D) | `assetUnitsText` | dòng unit (không phải phông nền) thêm `nhãn của kế hoạch hình: <on_screen_text của unit, nối "; ">` hoặc `(không có)`; tiêu đề mục trong seed đổi đúng như Q-D. Không đổi `planUnitBriefLine` dùng chung cho prompt khác: thêm hàm riêng cho lượt chi tiết |
| `{{assets}}` (viết shot) | `statesLineText`, `assetsLinesText` | mỗi trạng thái `state_id — mô tả (góc: front, side)` với danh sách góc tường minh; phông nền thêm `vùng trống: <free_zones>` hoặc `vùng trống: (không có)` |

Seed: áp đúng nguyên văn đã duyệt vào `storyboard_prompt_seeds.go`. Lúc khởi động, visual-service đẩy seed sang llm-service (`pushSystemPrompts`, upsert hàng `system-<role>`). Vì vậy rebuild và restart **visual-service**, rồi kiểm ở `llm-db` rằng không có prompt Creator đang bật đè lên seed của ba vai `storyboard_assets`, `storyboard_asset_detail`, `storyboard_unit`.

### 6.3 Tài liệu chốt bước 11 (`storyboard.json`)

- `DocumentAsset` thêm `appearance`, `scale`, `anchor`, `facing`, `content`, `backdrop_layout`, và `states[].views`.
- `StoryboardSchemaVersion` lên `"2.1"`.
- Đọc bản `"2.0"`/`"1.0"`: trường mới thiếu đọc thành mặc định, `states[].views` rỗng = mọi góc.

### 6.4 Manifest bước 12 (T7)

- `ManifestAsset` thêm:
  - `views` (để đọc được ma trận);
  - `appearance`, `scale {ref, ratio}`, `anchor`, `facing`, `content`, `backdrop_layout`;
  - `states[].views`.
- Bước 13 đọc `facing`, `anchor`, `scale` để bố cục. `ManifestSchemaVersion` lên `"1.1"`.
- `AssetCodeCheck` đọc thêm `pairs`, `pairs_missing`, `layers_missing` từ code-check.
- `ManifestChecks` thêm năm cảnh báo §4.2. `ManifestCheckLabels`:
  - `spec_missing` → "Tài sản thiếu hình dáng, điểm đặt, hướng mặt, nội dung hay bố cục phông";
  - `scale_not_comparable` → "Tài sản thao tác mà không có cỡ so được";
  - `outside_free_zone` → "Chủ thể đặt ngoài vùng trống của phông";
  - `parts_mismatch` → "Ô chữ hay lớp phông không có bộ phận cùng tên";
  - `view_state_missing` → "Thiếu cặp góc × trạng thái".
- Đề xuất bước 12 (`asset_manifest_prompt_seeds.go`): **không đổi** trong CR này. Tài sản lập từ đề xuất chưa có `scale`/`anchor`/`facing` cho tới khi chạy lại lượt khung hay Creator sửa, và được cảnh báo `spec_missing` (Câu hỏi mở 5).

### 6.5 Bước 15 (T7)

- `ProductionCheckRequest` thêm `pairs` (từ `states[].views` của manifest).
- `ProductionCheckResult` thêm `pairs_missing`.
- `asset_production_checks.go` thêm hai mã `warning`:
  - `AP-SPEC`: "{asset} · thiếu {trường, …}; chạy lại AI chi tiết ở bước 11 hoặc sửa tay.";
  - `AP-VIEW-STATE`: "{asset} · code thiếu trạng thái “{state}” ở góc {view}." hoặc "{asset} · {shot} dùng trạng thái “{state}” ở góc {view}, trạng thái này không khai ở góc đó.".
- Hai mã không làm hỏng `checks` và không chặn `completed`.

### 6.6 Toàn màn bước 11

- `assets.items[]` thêm `spec_missing` (danh sách tên trường, §4.2) cho thẻ chi tiết của mockup.
- Các trường mới đi nguyên từ rendering, `states[].views` tường minh.

## 7. web-gui và api-gateway

- **api-gateway:** không đổi. Đã kiểm: `routes/visualStoryboard.js` chuyển tiếp nguyên văn qua `proxyHandler` (gồm `POST/PUT …/assets`, các route AI). Bước 12 (`visualAssetManifest.js`) và bước 15 (`visualAssetProduction.js`) chuyển thẳng theo contract. Không có lọc trường.
- **web-gui** (T8), theo mockup đã chốt, với các điều chỉnh của design:
  - Hàng trạng thái đầu trong hộp sửa: mọi góc được chọn và khoá (Q-A). Mockup minh hoạ trạng thái đầu `idle` chỉ có `front` và để chọn được (Câu hỏi mở 3).
  - Ô góc của trạng thái hiện đúng `states[].views` tường minh từ server. Tài sản cũ vì vậy hiện mọi góc được chọn, đúng hành vi của nó.
  - Không còn lớp nào có mô tả → gửi `backdrop_layout: null`. Đổi nhóm/loại ra khỏi `infographic`/`interface` → gửi `content: []` (không thì 400).
  - Lớp phông có tên ngoài `far`/`mid`/`near` (AI ghi `sky` hay tên khác) phải hiện được, không mất khi lưu (mockup chỉ có ba ô cố định).
  - Cảnh báo thiếu đọc `spec_missing` từ server, không tự tính.
  - Lưới xem trước: ảnh do rendering dựng (§5.4). Số "N ô sẽ vẽ / M ô có thể" tính từ `states[].views`.
  - Xem trước lượt AI (`StoryboardRunPreview`) hiện trường mới của cả lượt khung và lượt chi tiết.
  - Bước 12 (`AssetDesignBlocks.tsx`) hiện trường mới. Nhãn cảnh báo lấy từ `label` của server.

## 8. Ánh xạ vào task và chỗ task còn thiếu

| Task | Phần design | Thiếu / cần sửa trong `tasks.html` |
|---|---|---|
| T4 rendering domain/DB/HTTP | §3, §3.1–3.4, §4.1 (cột rendering) | Thêm: luật đọc dữ liệu cũ của `states[].views` ở repository và luật ghi ở `normalize_asset` (§3.2); mặc định `anchor`/`facing` của phông nền (§3.3); `DRAWING_FIELDS` (§3.4); `backdrop_layout` chỉ nhận `null` hay object có `layers` (§4.1) |
| T5 rendering bộ vẽ, kiểm, lưới | §5 | (1) File thiếu: `remotion_project/src/illustration-preview/host.tsx` (lưới nằm ở đây, không ở `.mjs`), `application/preview_illustration.py`, `application/illustration_drawer.py` (truyền `cells` vào lần dựng thử), `domain/illustration_style.py` (nếu luật cặp/lớp đặt ở đây). (2) Tiêu chí "tài sản không khai views ở trạng thái thì chỉ ở góc chính như cũ" **trái Q-B**: đúng là dữ liệu cũ có mọi trạng thái ở mọi góc; trạng thái mới có `views` rỗng thì chỉ ở góc đầu. (3) Câu chữ mới gửi bộ vẽ (§5.1, §5.2) phải được Creator duyệt trước khi code. (4) Nhánh fix đã vào `main`: merge `main` trước |
| T6 visual-service bước 11 | §3.1, §3.5, §4.1, §6.1–6.3, §6.6 | File thiếu: `domain/storyboard_asset_spec.go` (`AssetState.Views`, `StatesProblem`, `AssetSpecMissing`), `domain/storyboard_document.go` (`DocumentAsset`, schema `"2.1"`), `application/storyboard_actions.go` cho chặn xoá tài sản là `scale.ref` (đã có trong danh sách file, nhưng việc này chưa có trong bước). Thêm `spec_missing` vào toàn màn. Cắt `states[].views` khi lượt khung đổi `views` |
| T7 visual-service bước 12, 15 | §4.2, §6.4, §6.5 | File thiếu: `domain/asset_production_checks.go`, `domain/asset_production.go`, `adapters/rendering/asset_production.go`, `adapters/rendering/storyboard.go` (đọc `pairs`, `layers_missing` của code-check). `ManifestSchemaVersion` `"1.1"`. Bước "cập nhật `asset_manifest_prompt_seeds.go`": design đề xuất **không** làm (Câu hỏi mở 5) |
| T8 web-gui | §7 | Thêm: hàng trạng thái đầu khoá mọi góc; gửi `null`/`[]` đúng luật; giữ lớp phông có tên ngoài mockup; đọc `spec_missing` từ server; kiểm màn bước 15 hiện được hai mã cảnh báo mới (`AP-SPEC`, `AP-VIEW-STATE`) |
| T9 | — | Kiểm thêm: hàng dữ liệu cũ (không có khoá `views`) đọc ra ma trận đủ; seed khớp nguyên văn |

## 9. Câu hỏi mở

1. **Tên lớp phông.** Bộ vẽ nền chỉ có bốn lớp `sky`, `far`, `mid`, `near` (`BACKDROP_LAYERS` ở `vocabulary.ts`, luật B1). Prompt đã duyệt cho AI tự đặt tên lớp ("ví dụ far, mid, near"). Mockup chỉ có `far`/`mid`/`near` (không có `sky`). Design hiện nhận mọi tên snake_case và cảnh báo `parts_mismatch` khi tên nằm ngoài bốn lớp. Đề xuất: đổi câu prompt thành "CHỈ lấy trong sky, far, mid, near", rendering chặn tên khác, và mockup thêm `sky`. Việc này đổi nguyên văn đã duyệt nên cần Creator chốt.
2. **Mức kiểm cặp góc × trạng thái.** Kiểm tĩnh (§5.3) không chứng minh có nhánh riêng cho từng cặp; Creator thấy được qua lưới xem trước. Hai cách mạnh hơn:
   - (a) bắt component export một hằng khai ma trận để máy so;
   - (b) cắt từng ô của ảnh lưới và so điểm ảnh với ô trạng thái đầu cùng góc. Cách này cần thêm thư viện ảnh (rendering chưa có Pillow).

   Design chọn kiểm tĩnh. Creator có muốn (a) hay (b) không?
3. **Trạng thái đầu trong mockup.** Mockup cho chọn góc ở trạng thái đầu và minh hoạ `idle` chỉ có `front`. Q-A chốt trạng thái đầu luôn có ở mọi góc. Design theo Q-A: hàng đầu chọn đủ và khoá. Xin xác nhận.
4. **Câu chữ gửi bộ vẽ.** Các dòng mới của `describe_for_drawing` và đoạn TRẠNG THÁI mới của `{{build}}` (danh sách cặp; cặp không khai vẽ trạng thái đầu ở góc đó) là prompt cho AI vẽ, chưa có trong bản nháp đã duyệt. Cần một bản nháp nguyên văn để Creator duyệt trước khi làm T5.
5. **Đề xuất bước 12.** Tài sản lập từ đề xuất bước 12 không có `scale`/`anchor`/`facing` (lượt chi tiết không viết ba trường này). Design: không đổi prompt đề xuất, chỉ cảnh báo `spec_missing`. Có muốn thêm ba khoá vào prompt đề xuất không? Nếu có, cần duyệt nguyên văn.
6. **Cảnh báo ở bước 11.** Shot dùng trạng thái ở góc mà trạng thái đó không khai: design chỉ cảnh báo ở bước 12 và 15. Có muốn thêm một cảnh báo `m-*` (không chặn) ngay ở bước 11 không?
7. **Xoá tài sản là `scale.ref`.** Design chặn xoá (`409 asset_in_use`), không tự xoá `scale` của tài sản khác. Xin xác nhận.
8. **Lưới của tài sản cũ.** Theo Q-B, tài sản cũ nhiều góc và nhiều trạng thái sẽ có lưới đủ ô ở lần vẽ lại sau, tức nhiều ô hơn ảnh hiện nay. Xin xác nhận đây là điều mong muốn.

## 10. Quyết định của Creator (2026-12-12)

1. Tên lớp phông CHỈ lấy trong `sky`, `far`, `mid`, `near`; rendering chặn tên khác (400); UI cho chọn đủ bốn lớp. Câu prompt đã sửa trong bản nháp đã duyệt.
2. Kiểm cặp góc × trạng thái giữ kiểm tĩnh (§5.3); không thêm hằng khai ma trận hay so điểm ảnh.
3. Theo Q-A: hàng trạng thái đầu chọn sẵn mọi góc và khoá ở UI.
4. Câu chữ mới gửi bộ vẽ (§5.1, §5.2) được nháp nguyên văn trong task riêng (T5a) và Creator duyệt trước khi làm T5.
5. Prompt đề xuất bước 12 thêm ba khoá `scale`, `anchor`, `facing`; nguyên văn nháp chung trong T5a, áp ở T7.
6. Không thêm cảnh báo `m-*` ở bước 11; cảnh báo góc × trạng thái chỉ ở bước 12 và 15.
7. Xoá tài sản đang là `scale.ref` của tài sản khác bị chặn (`409 asset_in_use`).
8. Chấp nhận: tài sản cũ có lưới đủ ô ở lần vẽ lại sau (hệ quả Q-B).
