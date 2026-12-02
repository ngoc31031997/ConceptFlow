# ADR-0056: Hồ sơ vật liệu và hướng dẫn bộ vẽ lưu ở rendering-db

**Trạng thái:** Proposed · **Ngày:** 2026-12-02

## Bối cảnh

`<Shape material="paper">` do AI vẽ bị `tsc` từ chối (TS2322) vì `MaterialName` chỉ có 13 tên. `material.tsx` mã cứng cách mỗi tên được vẽ: `THIN_MATERIALS` (skin, leaf, organic), `GLOSSY_MATERIALS` (glossy, metal, glass đọc `kit.specular[...]`), `TEXTURE_FREQUENCY` (fur .7, fabric .9, wood .04, stone .25, organic .18, leaf .3, đọc `kit.texture[...]`) và nhánh riêng của `emissive`. Muốn thêm vật liệu phải sửa code, build lại ảnh Remotion, và sửa tay câu chữ hướng dẫn trong `illustration_helpers/*.txt`.

Lược đồ kit (`KitTokens`) chặt và có bốn bản: `kits.ts` (TS), `services/rendering/domain/kit.py`, `services/visual-service/internal/domain/reference_kit.go`, `services/web-gui/src/components/reference/kitForm.ts`. Kit đã lưu theo phong cách tham chiếu sẽ hỏng nếu thêm trường.

## Quyết định

1. **Hồ sơ vật liệu mượn kênh có sẵn của kit, không đổi lược đồ kit.** Mỗi vật liệu chọn `specular_channel` (none|glossy|metal|glass) và `texture_channel` (none|fur|fabric|wood|stone|organic|leaf), cùng hệ số `specular_scale`, `texture_scale` (0..2), `grain_frequency` (0.005..2), cờ `thin`, `emissive`. Giá trị thật lấy từ `kit.specular[kênh]` và `kit.texture[kênh]` của phong cách đang dùng, nhân hệ số. Thêm `softness` (0..1, mặc định 0) cho khói, mây, sương: `> 0` thì mép nhoè theo `kit.glowBlur` nhân cỡ hình, hình trong hơn, viền sáng và bóng lõi yếu đi theo tỉ lệ; `0` cho cây SVG y như khi chưa có trường này. Hồ sơ gốc lưu trước khi có `softness` được đọc là 0, nên luật "hàng chưa sửa theo bản gốc mới" vẫn đúng với hàng cũ. Lý do không mở rộng kit: thêm trường vào bốn bản lược đồ làm kit đã lưu không còn hợp lệ, buộc migrate dữ liệu của visual-service và sửa form phong cách; trong khi 32 vật liệu chỉ là tổ hợp của những kênh đã có. Vật liệu cần hiệu ứng vẽ mới vẫn là việc của code.
2. **rendering tự đọc bảng `materials` và đưa vào mọi lần dựng như input prop `materials`, cạnh `kit`.** Các nơi truyền `kit` cho Remotion (`layout_checker.py`, `remotion_renderer.py`, `illustration_previewer.py` cho cả preview và still, `application/stills.py`, `application/storyboard.py`) cùng lấy `materials` từ một hàm duy nhất. Lý do rendering tự tiêm: kit đến từ visual-service, nhưng bảng vật liệu thuộc rendering; để người gọi (llm-service, visual-service, RabbitMQ `render_scenes`) mang vật liệu theo sẽ đổi hợp đồng của cả ba và dễ có nơi quên. Sửa hồ sơ ở UI có hiệu lực ở lần dựng sau mà không build lại Remotion.
3. **`MaterialName` thành `string`.** Tên kiểu được giữ vì `services/llm-service/app/pipeline/merger.py` import nó. Hết ràng buộc kiểu, nên lỗi do hai lớp bắt: luật kiểm tĩnh trước khi dựng (với hình và với code shot) và `<Shape>` ném lỗi tiếng Việt kèm danh sách tên hợp lệ khi gặp tên không có trong `materials`. Không bao giờ rơi âm thầm về `matte`.
4. **Mood, PersonPose, skeleton/bones, view của Mechanism, motion của Part giữ trong code**, vì mỗi giá trị có code vẽ riêng. Mỗi danh sách có một nguồn duy nhất trong code; câu hướng dẫn cho AI (`{{skeletons}}`, `{{moods}}`, `{{mechanism_views}}`, `{{part_motions}}`) và thông báo lỗi của luật kiểm tĩnh đều sinh từ nguồn đó. Test chống lệch so nguồn với `kits.ts`/`skeleton.tsx` thật.
5. **Tên vật liệu bất biến.** `name` là khoá, slug `a-z` 2–24 ký tự, không đổi sau khi tạo (code hình đã lưu tham chiếu tên). Muốn đổi tên thì tạo mới, chuyển, xoá cái cũ.
6. **Xoá vật liệu đang dùng bị chặn bằng `409`.** Đang dùng nghĩa là `code` của `illustrations` hoặc `project_assets` có `material="x"` / `material='x'` đúng chữ. Vật liệu hệ thống không xoá được (`403`), chỉ khôi phục.
7. **Hướng dẫn bộ vẽ lưu ở bảng `drawer_guides` của rendering-db**, không ở thư viện prompt của llm-service. Khoá `kind` = `figure` | `backdrop`. `system_text` làm mới mỗi lần khởi động từ file seed; `template_text` đặt khi chưa có, và khi bản gốc đổi thì hàng có `template_text` bằng `system_text` cũ (Creator chưa sửa) nhận bản gốc mới, còn hàng Creator đã sửa giữ nguyên (cùng tinh thần với vật liệu hệ thống). Biến `{{tên}}` (tên `[a-z_]+`) được thay lúc ghép prompt; chuỗi `{{` khác (JSX `{{x: 1}}`) giữ nguyên.
   - `figure`: `{{materials}}`, `{{skeletons}}`, `{{moods}}`, `{{mechanism_views}}`, `{{part_motions}}`; bắt buộc có `{{materials}}`.
   - `backdrop`: không có biến nào. `backdrop_helpers_vi.txt` chỉ dùng SVG thô, không dùng `<Shape>` hay vật liệu, nên không có gì để tiêm. Biến lạ → `400`.
8. **Phía viết shot (storyboard):** phần CÁCH GỌI liệt kê giá trị cho phép sinh từ cùng nguồn; mục có sẵn của kit vào danh mục; luật kiểm tĩnh tiếng Việt chạy cho cả code hình lẫn code shot, báo giá trị sai kèm danh sách hợp lệ.
9. **Hình cũ không migrate.** Hình dùng tên không còn hợp lệ sẽ bị luật kiểm tĩnh từ chối ở lần dựng sau; Creator sửa trên giao diện.

## Hệ quả

- Không đổi hợp đồng của llm-service, visual-service, RabbitMQ; api-gateway chuyển nguyên route mới.
- Thêm hai bảng `CREATE TABLE IF NOT EXISTS` ở `adapters/persistence/db.py` (ADR-0013): `materials`, `drawer_guides`.
- Creator làm hỏng được hướng dẫn của AI bằng cách sửa văn bản; có `system_text` và nút khôi phục, và hai luật (biến lạ, thiếu `{{materials}}`) chặn lỗi hiển nhiên khi lưu.
- Sửa `material.tsx` để đọc kênh từ hồ sơ thay cho ba hằng mã cứng; 13 vật liệu cũ phải cho ra hình giống trước (hồ sơ hệ thống tái hiện đúng giá trị cũ).
- Kim loại cụ thể (vàng, đồng thau…) không có tên riêng: dùng `metal` với màu.
- Chi tiết route, JSON và mã lỗi: [`illustration-library-v1.md`](../../docs/contracts/illustration-library-v1.md). Yêu cầu: [cr-127-material-catalog.md](../inception/requirements/cr-127-material-catalog.md). Liên quan: [ADR-0050](ADR-0050-rendering-owns-illustrations-kit-is-reference-data.md).
