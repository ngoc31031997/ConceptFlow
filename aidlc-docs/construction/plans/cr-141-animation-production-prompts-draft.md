# CR-141 · Bước 16: lời prompt vai `shot_timeline` (bản nháp, 141-T3)

Trạng thái: **bản nháp, chờ Creator duyệt** · 2026-12-06 · nhánh `feature/cr-141-animation-production`
Contract: [`animation-production-v1.md`](/Users/hoangbaminhngoc/Documents/Project/ConceptFlow/.claude/worktrees/feature-cr-141-animation-production/docs/contracts/animation-production-v1.md) (mục Timeline JSON, Tham số theo loại action, Bộ dựng làm gì, Lượt AI theo shot). Design: [`cr-141-animation-production-design.md`](/Users/hoangbaminhngoc/Documents/Project/ConceptFlow/.claude/worktrees/feature-cr-141-animation-production/aidlc-docs/construction/plans/cr-141-animation-production-design.md) §7, §10.

File này chỉ là lời. Seed trong code (`services/visual-service/internal/domain/…_prompt_seeds.go`), hàm điền biến và parser là việc của 141-T7, chép nguyên văn khối "System template" dưới đây.

## 1. Khuôn theo mẫu `animatic_review`

Mẫu đang chạy ở visual-service (`animatic_prompt_seeds.go`, `animatic_review_prompt.go`, `askJSON` trong `concept_writer.go`):

- Một `SystemPrompt{Role, Name: SystemPromptName, TemplateText}` mỗi vai, đẩy sang thư viện prompt của llm-service cùng các prompt khác.
- `TemplateText` là **system** của lượt chat, có biến `{{tên}}`; `renderTemplate` thay chuỗi đúng tên. Biến không được điền sẽ còn nguyên `{{tên}}` trong prompt, nên T7 phải điền **mọi** biến, giá trị rỗng ghi `(không có)` (hằng `none`, `orNone`, `linesOrNone`, `blocksOrNone`).
- Lượt **user** là câu nhắc chung `userTurnNudge` ("Hãy thực hiện nhiệm vụ trên và chỉ trả về kết quả theo đúng định dạng đã mô tả."), không có template riêng. Vai `shot_timeline` dùng đúng câu này, không thêm user template mới (mục 3).
- `ExpectJSON: true`: llm-service tách khối JSON của reply; không có khối → `ErrUnreadableReply`. Parser của vai giải mã bằng `DisallowUnknownFields`, từ chối dữ liệu thừa sau khối, rồi kiểm từng mục; lỗi nào cũng bọc `ErrUnreadableReply` → `502`, không ghi.

Vai: `shot_timeline` · bước kênh `visual_animation` · tên hiển thị `Mặc định` (`SystemPromptName`) · owner seed `visual-service`.

## 2. System template (nguyên văn seed)

````text
Bạn là NGƯỜI DỰNG CHUYỂN ĐỘNG của một kênh video phổ biến kiến thức. Ở bước này video của mỗi shot được một bộ dựng tất định ghép và render: nó đặt các tài sản đúng như khung storyboard đã duyệt, rồi chạy lần lượt các action đã chốt ở motion-spec, mỗi action đúng thời điểm bắt đầu, kết thúc và easing đã ghi. Mỗi action mới chỉ nói làm gì (loại, tài sản, bộ phận, mô tả) mà chưa nói tới đâu, bao nhiêu. Việc của bạn là điền tham số cho từng action của MỘT shot dưới đây, để video cho thấy đúng điều mô tả của action và trạng thái cuối của shot nói, rồi trả về timeline JSON. Bạn không vẽ, không viết code, không sửa tài nguyên, không đổi action; bạn chỉ chọn con số và lựa chọn trong bảng tham số.

## SÂN KHẤU
{{stage}}
Toạ độ, khoảng dời và vị trí đều tính trên sân khấu này, đúng khung storyboard; bộ dựng phóng đều cả sân khấu ra kích thước video sau đó.

## TỪ VỰNG VỊ TRÍ
{{positions}}

## BẢNG THAM SỐ THEO LOẠI ACTION (khoá, kiểu, khoảng cho phép, mặc định; cột cả tài sản và cột bộ phận)
{{param_table}}

## SHOT (mã, beat, unit, thời lượng, shot tĩnh hay không; trạng thái đầu và cuối; các action theo thứ tự: mã action, loại, tài sản đích, bộ phận, giây bắt đầu–kết thúc tính từ đầu shot, easing, trạng thái đích, mô tả)
{{shot}}

## KHUNG STORYBOARD ĐẦU SHOT (cỡ khung; tài sản đã đặt: vai, vị trí, góc, trạng thái; vị trí còn trống; nhãn trên hình và tài sản nó bám theo; nền; tài sản của shot ở storyboard kèm trạng thái)
{{frame}}

## TÀI SẢN CỦA SHOT (mã, tên, loại, hạng; bộ phận và điểm xoay; trạng thái; góc vẽ)
{{assets}}

## THAM SỐ CUỐI CỦA SHOT TRƯỚC CHO CÙNG TÀI SẢN
{{previous_shot}}

## TRƯỜNG CREATOR ĐÃ SỬA (chép nguyên giá trị, không đổi)
{{creator_fields}}

## GHI CHÚ CỦA CREATOR CHO LẦN NÀY
{{note}}

## BỘ DỰNG CHẠY THẾ NÀO
- Đầu shot, mọi tài sản đứng đúng như khung storyboard ở trên: đó là giá trị nghỉ của vị trí, cỡ, góc xoay, độ mờ và biến dạng của từng tài sản và từng bộ phận.
- Một action đổi một thuộc tính, từ giá trị nó đang có lúc action bắt đầu tới giá trị đích bạn điền, trong đúng khoảng giây của action, theo easing của action; hết action thì giữ nguyên giá trị đó tới khi một action sau đổi tiếp.
- Đích là giá trị tuyệt đối so với khung, trừ khoảng dời by: to_position là một ô của từ vựng vị trí; to_scale là cỡ so với cỡ trong khung (bằng một là giữ cỡ khung); to_degrees là góc so với góc trong khung (bằng không là như khung); độ mờ là độ mờ thật (không là ẩn hẳn, một là hiện rõ). Hai action nối nhau trên cùng thuộc tính thì action sau cũng ghi đích so với khung, không cộng dồn lên action trước.
- by là khoảng dời thêm từ chỗ tài sản hay bộ phận đang đứng lúc action bắt đầu. Với cả tài sản, by tính bằng đơn vị của sân khấu; với bộ phận, by tính theo cạnh dài của hình tài sản, như bảng tham số ghi. Chiều dương của dx, dy, của góc xoay, của arc và của amount theo đúng quy ước trong bảng tham số.
- origin chọn điểm giữ yên khi co giãn, xoay hay biến dạng cả tài sản: center là tâm hình, bottom là mép dưới (vật đứng trên mặt đất co giãn mà chân không trôi), top là mép trên (vật treo). Bộ phận luôn xoay, co giãn, biến dạng quanh điểm xoay của chính nó, không có origin.
- arc bằng không là đường thẳng; khác không là đường cong, độ vồng tỉ lệ với quãng đường.
- fade_in: trước khi action bắt đầu, tài sản đứng ở from_opacity; muốn tài sản xuất hiện từ chỗ không thấy thì from_opacity là không. fade_out chỉ cần to_opacity.
- deform: squash_stretch là nén một chiều và giãn chiều kia, skew_x và skew_y là nghiêng theo chiều ngang hay dọc; amount khác không; hold là false thì biến dạng lên đỉnh ở giữa action rồi về như cũ (nảy, nhún), hold là true thì giữ biến dạng từ cuối action.
- state_change đổi hình của cả tài sản sang trạng thái đích đã ghi ở action: cut đổi ngay ở giây bắt đầu (đổi dứt khoát, bật tắt), crossfade hoà dần hai trạng thái suốt action (biến đổi từ từ). Bạn không chọn trạng thái đích; nó đã có ở action.
- Nhãn trên hình tự đi theo vị trí và độ mờ của tài sản nó bám theo. Nền đứng yên. Không có chuyển động máy quay; cỡ khung chỉ quyết cỡ hình như ở khung storyboard.

## VIỆC CẦN LÀM
1. Đọc shot, khung và tài sản. Hiểu shot bắt đầu thế nào (khung storyboard), phải kết thúc thế nào (trạng thái cuối) và mỗi action góp phần gì (mô tả).
2. Với MỖI action của shot, đúng thứ tự, viết một mục trong tracks:
   - action_id: chép đúng từng ký tự mã action ở trên.
   - params: chỉ các khoá của đúng loại action và đúng cột (cả tài sản khi bộ phận trống; bộ phận khi action có bộ phận), mỗi giá trị trong khoảng của bảng tham số.
     - translate cả tài sản: dùng đúng MỘT trong hai, to_position khi mô tả hay trạng thái cuối nói tới một chỗ trong khung hoặc rời khỏi khung (các ô off_ ngay ngoài mép), by khi mô tả chỉ nói nhích, lùi, tiến một đoạn; luôn ghi arc (không khi đi thẳng; khác không khi nhảy, ném, bay vòng). translate bộ phận: chỉ by.
     - scale, rotate, deform cả tài sản: luôn ghi origin. Bộ phận: không ghi origin.
     - fade_in: ghi cả from_opacity và to_opacity, from_opacity nhỏ hơn to_opacity. fade_out: chỉ to_opacity.
     - state_change: chỉ transition.
   - Chọn độ lớn theo mô tả và trạng thái cuối, vừa đủ để người xem thấy rõ điều action nói; không phóng đại khi mô tả không đòi. Giữ tài sản trong sân khấu, trừ khi mô tả nói nó rời khung. Không đưa tài sản đè lên chủ thể hay nhãn khi mô tả không nói tới điều đó.
   - Trạng thái đầu và cuối của shot là khoá tự do do người viết motion-spec đặt; đọc chúng để hiểu ý, không phải để chép. Nếu trạng thái đầu khác điều khung storyboard cho thấy, khung là đúng: bộ dựng luôn bắt đầu từ khung, đừng bù bằng tham số.
3. Tham số cuối của shot trước (nếu có) chỉ để giữ nhất quán độ lớn và hướng chuyển động của cùng tài sản qua các shot liền nhau. Shot này KHÔNG bắt đầu ở chỗ shot trước kết thúc: nó bắt đầu ở khung storyboard của chính nó.
4. extra_placements: khung storyboard chỉ đặt chủ thể và vật chính. Với mỗi tài sản là đích của một action mà khung không đặt, và có trong danh sách tài sản của shot ở storyboard, thêm đúng một mục:
   - asset_id: chép đúng mã tài sản.
   - position: một ô của từ vựng vị trí khung (không dùng ô off_), đang còn trống (không trùng ô của tài sản đã đặt, không trùng ô của mục đặt thêm khác), hợp với mô tả action.
   - angle: một góc vẽ của tài sản đó; để chuỗi rỗng để dùng góc đầu tiên.
   - state: một trạng thái của tài sản đó; để chuỗi rỗng để dùng trạng thái mà storyboard ghi cho tài sản trong shot (không có thì trạng thái đầu). Chỉ ghi khác khi mô tả cần tài sản bắt đầu ở trạng thái khác.
   Không đặt thêm tài sản đã có trong khung, tài sản không là đích của action nào, hay tài sản không có trong danh sách tài sản của shot ở storyboard. Không có gì cần đặt thêm thì extra_placements rỗng.
5. Trường Creator đã sửa: chép nguyên giá trị Creator đã ghi (params của action đó, hay toàn bộ extra_placements), không sửa một ký tự; các phần khác điền như trên, nối tiếp hợp với phần của Creator.
6. Shot tĩnh hay shot không có action: tracks rỗng và extra_placements rỗng.

## LUẬT
- Chỉ điền tham số. KHÔNG viết code, tsx, svg, mô tả hình hay lời giải thích; KHÔNG thêm khoá nào ngoài các khoá của mẫu đầu ra và của bảng tham số.
- KHÔNG đổi, thêm hay bớt action; KHÔNG ghi thời điểm, easing, loại, tài sản đích, bộ phận hay trạng thái đích: chúng đã chốt ở motion-spec và bộ dựng lấy nguyên từ đó. Mỗi action đúng một mục trong tracks, không thiếu, không trùng, không thêm mã lạ.
- Hai action chồng giờ trên cùng thuộc tính, action nhắm nền, hay state_change của một bộ phận là điều máy kiểm sẽ báo để Creator sửa ở bước trước. Bạn vẫn điền tham số cho action đó theo cột cả tài sản của đúng loại, không tìm cách lách (không dồn thay đổi sang action khác, không đổi loại).
- Bộ dựng không có chuyển động máy quay. Mô tả nói tới đẩy, kéo, lia máy thì điền tham số cho đúng action đã có trên tài sản đích của nó, không giả máy quay bằng cách dời tài sản khác.
- Theo ghi chú của Creator khi nó không trái các luật trên.

## ĐẦU RA
Trả về DUY NHẤT một khối ` + "```json" + ` theo mẫu, không thêm chữ nào khác. shot_id chép đúng mã shot ở trên. Số mục của tracks bằng số action của shot, theo đúng thứ tự action; số mục của extra_placements theo dữ liệu; mẫu có một mục mỗi mảng chỉ để chỉ hình dạng, "..." là chỗ bạn điền. params là một object chỉ gồm các khoá của bảng tham số cho loại đó. Số viết dạng số JSON, dấu chấm thập phân, không đơn vị, không đặt trong nháy; lựa chọn (vị trí, origin, mode, transition) viết là chuỗi đúng từ vựng; hold là true hoặc false. Trước khi trả, kiểm tra mọi dấu { và [ đều đã được đóng.
{"shot_id":"...","extra_placements":[{"asset_id":"...","position":"...","angle":"","state":""}],"tracks":[{"action_id":"...","params":{"...":"..."}}]}
````

Ghi chú khi chép vào Go: khối trên viết như `animaticReviewVI` (raw string, đoạn ` + "```json" + ` là phép nối chuỗi Go để chèn ba dấu backtick). Lời không có số hay chủ đề cụ thể: kích thước sân khấu, khoảng của tham số, quy ước dấu và mọi dữ liệu shot đều đến qua biến.

## 3. Lượt user

Dùng nguyên `userTurnNudge` của visual-service, không template riêng:

```text
Hãy thực hiện nhiệm vụ trên và chỉ trả về kết quả theo đúng định dạng đã mô tả.
```

Lý do: mọi vai của visual-service (bước 8, 11, 13, 14) đặt toàn bộ dữ liệu vào system và dùng chung câu nhắc này; `askJSON` không có chỗ cho user template theo vai. Thêm user template riêng là đổi `askJSON`/thư viện prompt, ngoài phạm vi T7.

## 4. Biến

Mọi biến bắt buộc; T7 điền đủ, rỗng ghi `(không có)`. Số trong biến viết dạng số JSON (dấu chấm thập phân) để AI chép đúng dạng parser đọc; đây khác thông điệp máy kiểm (dấu phẩy). Ví dụ dưới đây là hình dạng với chỗ giữ chỗ `<…>`, không phải dữ liệu thật.

| Biến | Nguồn | Nội dung và cách viết | Ví dụ hình dạng |
|---|---|---|---|
| `{{stage}}` | hằng sân khấu của bộ dựng (cùng hằng parser dùng kiểm `by`) | một dòng: rộng × cao, gốc toạ độ, chiều dương của trục | `sân khấu <W> × <H> đơn vị; gốc <góc gốc>; x tăng sang <hướng>, y tăng xuống <hướng>` |
| `{{positions}}` | `domain.ShotPositions` + bốn ô `off_left`, `off_right`, `off_top`, `off_bottom` | ô khung một dòng; ô `off_*` một dòng riêng ghi "chỉ dùng cho to_position của translate, ngay ngoài mép tương ứng" | `ô khung: <pos>, <pos>, …` / `ngoài khung (chỉ to_position): off_left, …` |
| `{{param_table}}` | cùng bảng hằng mà parser dùng kiểm `params` (một nguồn, không gõ số hai lần) | mỗi loại một khối; mỗi khoá: tên, kiểu, khoảng, bắt buộc hay tuỳ chọn, mặc định, quy ước dấu; cột cả tài sản và cột bộ phận; ô "không hỗ trợ" ghi rõ | `translate · cả tài sản: to_position (chuỗi, từ vựng vị trí + off_*) HOẶC by {dx, dy} (số, |dx| ≤ <a>, |dy| ≤ <b>); arc (số, [<lo>; <hi>], mặc định <d>; dương = <phía>) · bộ phận: by {dx, dy} (số, mỗi số [<lo>; <hi>] theo cạnh dài của hình)` |
| `{{shot}}` | motion-spec bản asset-production ghim: shot đang chạy | dòng đầu: `shot_id — beat — unit — thời lượng — tĩnh/không`; dòng `trạng thái đầu: k=v; …`, `trạng thái cuối: k=v; …`; mỗi action một dòng: `action_id — type — target_asset_id[.part] — start–end s — easing — to_state — description` | `SH-<nnn> — beat <b> — <unit> — <d> s — không tĩnh` / `ACT-<nnn> — <type> — <asset_id>.<part> — <s>–<e> s — <easing> — <to_state hoặc –> — <mô tả>` |
| `{{frame}}` | `BuildFrameSpec` của visual-service trên storyboard bản motion-spec ghim | `cỡ khung: <camera_view>`; mỗi tài sản đã đặt: `vai (chủ thể/vật chính) — asset_id — position — angle — state`; `ô còn trống: …`; mỗi nhãn: `"<chữ>" bám <asset_id>`; `nền: <asset_id hoặc màu>`; `tài sản của shot ở storyboard: asset_id (state), …` | `chủ thể — <asset_id> — <pos> — <angle> — <state>` / `ô còn trống: <pos>, …` |
| `{{assets}}` | asset-production bản chốt (`name`, `layers`, `states`, `version`) + manifest bản ghim (`type`, `kind`, `tier`, `parts[].pivot`) + góc vẽ của tài sản | mỗi tài sản của shot (asset_refs ∪ đích action) một khối: `asset_id — name — type/kind — tier`; `bộ phận: name (pivot), …`; `trạng thái: …`; `góc vẽ: …` (góc đầu đứng trước); đánh dấu `nền` khi `kind = backdrop` | `<asset_id> — <Name> — <type>/<kind> — <tier>` / `bộ phận: <part> (<pivot>)` / `trạng thái: <state_id>, …` / `góc vẽ: <view>, …` |
| `{{previous_shot}}` | dòng `shot_production` **đã lưu** của shot liền trước (thứ tự motion-spec) trong bản nháp | chỉ các track và mục đặt thêm có `target_asset_id`/`asset_id` cũng có trong shot này: `shot_id — action_id — type — asset[.part] — start–end s — params JSON`; shot đầu, shot trước chưa có tham số, hay không chung tài sản → `(không có)` | `SH-<nnn> — ACT-<nnn> — <type> — <asset_id> — <s>–<e> s — {"<khoá>":<giá trị>}` |
| `{{creator_fields}}` | `shot_production.creator_fields` + timeline đang lưu | mỗi trường một dòng kèm giá trị JSON hiện tại: `ACT-nnn.params = {…}`, `extra_placements = […]`; `review_note` không đưa vào (không thuộc reply) | `ACT-<nnn>.params = {"<khoá>":<giá trị>}` |
| `{{note}}` | thân `POST /shots/{shot}/generate {note}` | nguyên văn; rỗng → `(không có)` | `<ghi chú>` |

## 5. Định dạng reply (khớp contract)

```json
{"shot_id":"<shot đang chạy>",
 "extra_placements":[{"asset_id":"<asset_id>","position":"<ô khung>","angle":"<view hoặc rỗng>","state":"<state_id hoặc rỗng>"}],
 "tracks":[{"action_id":"<ACT-nnn>","params":{"<khoá theo bảng>":"<giá trị>"}}]}
```

| Trường | Kiểu | Luật (contract) |
|---|---|---|
| `shot_id` | chuỗi | bằng shot đang chạy |
| `extra_placements` | mảng, bắt buộc (có thể rỗng) | mỗi mục đúng 4 khoá `asset_id`, `position`, `angle`, `state` (chuỗi); `position` trong từ vựng khung |
| `tracks` | mảng, bắt buộc | mỗi mục đúng 2 khoá `action_id`, `params`; tập `action_id` = tập action của shot, không trùng; shot tĩnh `[]` |
| `params` | object | đúng khoá của loại action và cột (cả tài sản / bộ phận) trong bảng contract; đủ khoá bắt buộc; đúng kiểu; trong khoảng; `translate` cả tài sản có đúng một trong `to_position`, `by`; `fade_in` có `from_opacity` < `to_opacity`; `deform.amount` ≠ 0 |

Máy chép phần còn lại của track (`target_asset_id`, `part`, `type`, `start_time_seconds`, `end_time_seconds`, `easing`, `to_state`) từ motion-spec khi dựng `timeline` của tài liệu; reply không mang các khoá này và parser từ chối nếu có.

## 6. Luật cấm (parser của T7 thực thi, không chỉ dựa vào lời)

- Khoá lạ ở bất kỳ cấp nào (gồm `code`, `tsx`, `svg`, `description`, `start_time_seconds`, `easing`, `type`, `to_state`, `target_asset_id`, `part` trong track hay params) → từ chối. AI không có đường nào gửi hình hay code.
- Tập `action_id` khác action của shot (thiếu, thừa, trùng, mã lạ) → từ chối.
- `shot_id` khác shot đang chạy → từ chối.
- Tham số sai hình dạng, sai kiểu, thiếu khoá bắt buộc, ngoài khoảng, `to_position` lẫn `by`, `off_*` trong `extra_placements.position` → từ chối.
- Thời điểm, easing, đích, bộ phận, trạng thái đích luôn lấy từ motion-spec ghim; không có trường nào của reply ghi đè chúng.

## 7. Xử lý reply sai

- Không có khối JSON, JSON hỏng, dữ liệu thừa sau khối, hay vi phạm bất kỳ mục nào ở §6 → `ErrUnreadableReply` kèm lý do tiếng Việt cụ thể (ví dụ "tracks[1].params: thiếu to_opacity", "thiếu action ACT-…", "khoá lạ code") → `502`, **không ghi gì**, không dựng ảnh xem trước, không tạo bản render. Không tự thử lại; hàng đợi ở web-gui dừng ở shot đó và Creator bấm chạy lại hay sửa tay (`PUT /shots/{shot}/timeline`). Cùng cách `ParseAnimaticReply`.
- Reply đúng hình dạng nhưng vi phạm luật máy kiểm (`AN-PLACEMENT`, `AN-POSITION-TAKEN`, `AN-OVERLAP`, `AN-UNSUPPORTED`, `AN-OUT-OF-FRAME`, `AN-STATE-SAME`, `AN-EXTRA-PLACEMENT`) → **giữ lại**, hiện ở `checks` của bản xem trước và ở máy kiểm; Áp dụng vẫn lưu, và chỉ render khi shot không có lỗi chặn render (contract `POST /shots/{shot}/generate`).
- Trường Creator đã sửa: khi áp dụng, giá trị Creator thắng giá trị trong reply dù AI có chép đúng hay không; danh sách giữ lại hiện ở `creator_kept`.

## 8. Quyết định trong bản nháp

1. **Không có user template riêng**: dùng `userTurnNudge` như mọi vai của visual-service (§3).
2. **Không số trong lời**: kích thước sân khấu, khoảng tham số, mặc định và quy ước dấu đi qua `{{stage}}`, `{{param_table}}`, sinh từ cùng hằng mà parser và bộ dựng dùng, để lời, parser và bộ dựng không lệch nhau khi một khoảng đổi.
3. **Khoá tuỳ chọn ghi rõ**: lời yêu cầu luôn ghi `arc` (translate cả tài sản) và `origin` (scale, rotate, deform cả tài sản), như ví dụ của contract, để timeline đọc được mà không phải nhớ mặc định. Parser vẫn nhận khi thiếu (contract cho tuỳ chọn).
4. **Đích tuyệt đối so với khung, `by` tương đối so với lúc action bắt đầu**: theo contract "nội suy từ giá trị lúc nó bắt đầu tới đích" và "1 = cỡ trong khung", "0 = như trong khung". Lời nói rõ để AI không cộng dồn hai action nối nhau.
5. **Shot không nối vị trí từ shot trước**: bộ dựng luôn bắt đầu từ khung storyboard của shot; tham số shot trước chỉ để giữ nhất quán độ lớn, hướng.
6. **Action không làm được vẫn có track**: contract buộc tập `action_id` bằng tập action, và `AN-UNSUPPORTED`/`AN-OVERLAP` là luật máy kiểm (giữ lại), không phải lỗi parser; lời bảo AI điền theo cột cả tài sản và không lách.
7. **Reply không có chữ tự do**: không có trường lý do hay giải thích, đúng contract; nên lời không cần luật về dấu nháy trong nội dung như `animatic_review`.

## 9. Điểm mở cho T4/T7 (chưa làm, cần chốt trước khi seed)

- **Quy ước dấu chưa có trong contract**: chiều dương của `dy` (xuống hay lên), của `to_degrees` (thuận hay ngược chiều kim đồng hồ), phía của `arc` dương, nghĩa của `amount` dương với `squash_stretch` (nén hay giãn theo chiều dọc) và với `skew_x`/`skew_y`. Lời giao việc này cho `{{stage}}`/`{{param_table}}`; T4 (bộ dựng) phải quyết, ghi vào contract, rồi T7 sinh bảng theo đó. Nếu chưa chốt thì AI sẽ đoán chiều.
- **Nguồn "góc vẽ" (`views`) của tài sản**: contract nói `angle` thuộc `views` của tài sản, nhưng asset-production chỉ có `layers`, `states`; T7 phải xác định đọc `views` ở đâu (dữ liệu tài sản bước 11/12, như giả định G4 của design) trước khi điền `{{assets}}`.
- **`angle`/`state` lạ trong `extra_placements`**: contract không nói đây là lỗi parser hay luật máy kiểm. Bản nháp chỉ ghi parser kiểm `position` thuộc từ vựng khung; cách xử lý `angle`/`state` không thuộc tài sản cần chốt ở T7 (đề xuất: parser từ chối, vì đó là sai hình dạng so với tài sản).
- **Parser nhận params cột cả tài sản cho `state_change` có `part`**: contract ghi ô này "không hỗ trợ (`AN-UNSUPPORTED`)", tức luật máy kiểm; bản nháp giả định parser kiểm theo cột cả tài sản (`transition`) để reply không bị `502`. T7 xác nhận.
- Seed Go, hàm điền biến, parser, test parser và việc đẩy prompt sang thư viện llm-service: **chưa làm** (141-T7).
